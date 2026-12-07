package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"github.com/bzhzion/noisecrypt/internal/container"
	"github.com/bzhzion/noisecrypt/internal/crypt"
	"github.com/bzhzion/noisecrypt/internal/keystore"
	"github.com/bzhzion/noisecrypt/internal/profile"
)

// maxInputSize bounds what the tool will read into memory in one go. The pipeline
// above needs the whole payload resident to interleave it across frames, so this is
// a real constraint rather than an arbitrary one.
const maxInputSize = 8 << 30 // 8 GiB

func runKeygen(env *Env, args []string) error {
	fs := newFlagSet(env, "keygen", "[flags]")
	out := fs.String("out", "", "write the identity here instead of the default location")
	stdout := fs.Bool("stdout", false, "print the identity instead of storing it")
	noPassphrase := fs.Bool("no-passphrase", false, "store the identity unprotected (not recommended)")
	force := fs.Bool("force", false, "overwrite the output file if it already exists")
	vanity := fs.String("vanity", "", "search for an identity whose public token starts with this text "+
		"(A-Z, a-z, 0-9, - and _; each character multiplies the search time by 64)")
	vanityIgnoreCase := fs.Bool("vanity-ignore-case", false, "match -vanity in any case (faster)")
	jobs := fs.Int("jobs", 0, "processor cores used by -vanity (default: all)")
	kdfTime := fs.Uint("kdf-time", uint(crypt.DefaultArgonTime), "Argon2id passes")
	kdfMemory := fs.Uint("kdf-memory", uint(crypt.DefaultArgonMemory), "Argon2id memory in KiB")
	kdfLanes := fs.Uint("kdf-lanes", uint(crypt.DefaultArgonLanes), "Argon2id lanes")
	// The same passphrase sources as everywhere else, rather than a prompt of its own.
	// A command that can only be answered by a human at a terminal is a command no
	// script can use and no test can drive, and the mechanism already existed.
	pass := &passphraseSource{confirm: true}
	pass.register(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	kdf, err := kdfFromFlags(*kdfTime, *kdfMemory, *kdfLanes)
	if err != nil {
		return err
	}

	var id *crypt.PrivateIdentity
	if *vanity != "" {
		id, err = generateVanity(env, *vanity, *vanityIgnoreCase, *jobs)
	} else {
		id, err = crypt.GenerateIdentity()
	}
	if err != nil {
		return err
	}

	if *stdout {
		// Printing a private key to a terminal is a footgun, so say so on stderr
		// while the key itself goes to stdout, where a redirect can catch it.
		fmt.Fprintln(env.Stderr, "Private identity follows on standard output. Store it somewhere only you can read.")
		fmt.Fprintln(env.Stdout, id.String())
		fmt.Fprintf(env.Stderr, "\nPublic identity (share this):\n%s\n", id.Public.String())
		return nil
	}

	path := *out
	if path == "" {
		p, err := keystore.DefaultIdentityPath()
		if err != nil {
			return err
		}
		path = p
	}

	// A passphrase by default, and an explicit flag to go without.
	//
	// This is what makes a predictable location defensible. A key kept somewhere
	// everyone knows about is a convenience when what is found there is locked and an
	// invitation when it is not, so the protection has to be the path of least
	// resistance rather than the one you have to remember to ask for.
	stored := id.String()
	protected := false
	if !*noPassphrase {
		p, err := demanderPhrase(env, pass)
		if err != nil {
			return err
		}
		if p == nil {
			// L'utilisateur a explicitement choisi de ne pas proteger, en repondant a
			// une question. Ce chemin n'existe que quand un humain est devant.
			*noPassphrase = true
		}
		defer zero(p)
		if p != nil {
			locked, err := crypt.LockIdentity(id, p, kdf)
			if err != nil {
				return err
			}
			stored, protected = locked, true
		}
	}

	if err := keystore.WriteIdentityFile(path, stored, *force); err != nil {
		return err
	}

	// The public half, written beside the private one. See keystore.go for why: the
	// shareable value used to exist only in this command's output, in a console that
	// closes by itself.
	pub := keystore.PublicPathFor(path)
	if err := keystore.WriteIdentityFile(pub, id.Public.String(), *force); err != nil {
		return fmt.Errorf("the private identity was written to %s but its public half "+
			"could not be: %w", path, err)
	}

	if protected {
		fmt.Fprintf(env.Stdout, "Private identity stored at %s, protected by your passphrase.\n", path)
	} else {
		fmt.Fprintf(env.Stdout, "Private identity stored at %s, UNPROTECTED: anyone who reads that file has it.\n", path)
	}
	fmt.Fprintln(env.Stdout, "Back that file up. Lose it and everything encrypted to it is gone.")

	// Dire qu'une identite creee ailleurs n'est PAS celle que le programme prendra tout
	// seul. Sans ca, quelqu'un qui la cree depuis le menu contextuel d'un dossier croit
	// etre equipe, et `open` continue de chercher celle du profil : une identite inerte
	// qui a l'air installee, ce qui est plus trompeur que pas d'identite du tout.
	if defaut, err := keystore.DefaultIdentityPath(); err == nil && path != defaut {
		fmt.Fprintln(env.Stdout, "\nThis is NOT the identity this machine uses by default.")
		fmt.Fprintf(env.Stdout, "That one lives at %s.\n", defaut)
		// %s entre guillemets et non %q : %q echappe les antislashes, donc affiche un
		// chemin Windows en C:\\Users\\... que personne ne peut recopier tel quel.
		fmt.Fprintf(env.Stdout, "To use this one, pass -identity \"%s\", or move it there.\n", path)
	}

	fmt.Fprintf(env.Stdout, "\nPublic identity written to %s. This is the half you hand out.\n", pub)
	fmt.Fprintf(env.Stdout, "%s\n", id.Public.String())
	fmt.Fprintf(env.Stdout, "\nFingerprint: %s\n", id.Public.Short())
	fmt.Fprintln(env.Stdout, "Read that out to whoever sent you their own, over some other channel")
	fmt.Fprintln(env.Stdout, "than the one the identity travelled on. That is the whole point of it.")
	fmt.Fprintln(env.Stdout, "\nRun 'noisecrypt identity' at any time to see all of this again.")
	return nil
}

// generateVanity runs the vanity search, reporting its progress on standard error.
//
// Progress goes to stderr so that `keygen -stdout -vanity X > key` still captures only the
// key. Ctrl+C stops the search before anything is written, since the identity only goes
// to disk once it is found.
func generateVanity(env *Env, text string, ignoreCase bool, jobs int) (*crypt.PrivateIdentity, error) {
	pattern, err := crypt.ParseVanityPattern(text, ignoreCase)
	if err != nil {
		return nil, err
	}
	if jobs < 1 {
		jobs = runtime.NumCPU()
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	fmt.Fprintf(env.Stderr, "Searching for a token starting with %q on %d cores, "+
		"about %s keys to try on average.\n", pattern, jobs, humanCount(pattern.ExpectedTries()))

	var tries atomic.Uint64
	done := make(chan struct{})
	go func() {
		tick := time.NewTicker(10 * time.Second)
		defer tick.Stop()
		begin := time.Now()
		for {
			select {
			case <-done:
				return
			case <-tick.C:
				n := tries.Load()
				rate := float64(n) / time.Since(begin).Seconds()
				fmt.Fprintf(env.Stderr, "  %s keys tried, %s per second, about %s on average for the whole search\n",
					humanCount(float64(n)), humanCount(rate),
					searchDuration(crypt.VanitySeconds(pattern, rate)))
			}
		}
	}()
	begin := time.Now()
	id, err := crypt.GenerateVanityIdentity(ctx, crypt.DefaultLevel, pattern, jobs, &tries)
	close(done)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return nil, errors.New("vanity search interrupted, nothing was written")
		}
		return nil, err
	}
	fmt.Fprintf(env.Stderr, "Found after %s keys in %s.\n", humanCount(float64(tries.Load())),
		time.Since(begin).Round(time.Second))
	// The one thing a vanity prefix invites people to get wrong.
	fmt.Fprintln(env.Stderr, "The prefix makes the identity easy to recognise, not to trust: anyone can")
	fmt.Fprintln(env.Stderr, "search for the same prefix. Compare the fingerprint, as for any identity.")
	return id, nil
}

// humanCount renders a large count with a unit: 16.7 million, 1.1 billion.
func humanCount(n float64) string {
	switch {
	case n >= 1e12:
		return fmt.Sprintf("%.1f trillion", n/1e12)
	case n >= 1e9:
		return fmt.Sprintf("%.1f billion", n/1e9)
	case n >= 1e6:
		return fmt.Sprintf("%.1f million", n/1e6)
	case n >= 1e4:
		return fmt.Sprintf("%.0f thousand", n/1e3)
	default:
		return fmt.Sprintf("%.0f", n)
	}
}

// searchDuration extends humanDuration to the days a long vanity search can take.
func searchDuration(s float64) string {
	switch {
	case math.IsInf(s, 1) || math.IsNaN(s) || s > 365*86400:
		return "more than a year"
	case s >= 2*86400:
		return fmt.Sprintf("%.1f days", s/86400)
	default:
		return humanDuration(s)
	}
}

// demanderPhrase obtient la phrase de passe, en redemandant quand un humain est devant.
//
// ⚠️ Le defaut que ceci corrige : un echec renvoyait « pass -no-passphrase to store the
// identity unprotected ». C'est un conseil juste pour quelqu'un a un shell et une
// instruction IMPOSSIBLE A SUIVRE pour quelqu'un qui vient de cliquer « Nouvelle identite »
// dans un menu contextuel : il n'y a nulle part ou passer un flag. Le programme donnait donc
// une consigne que le contexte de son lecteur rendait inapplicable, puis se fermait, et
// l'utilisateur se retrouvait sans identite et sans chemin pour en obtenir une.
//
// Meme famille que le reste : un message ecrit pour l'utilisateur de la ligne de commande,
// servi a quelqu'un qui a clique.
//
// Renvoie nil, nil quand l'utilisateur a choisi, en repondant a une question, de stocker
// l'identite sans protection. Ce n'est pas un echec silencieux : c'est une decision prise
// explicitement, et le seul moyen de la prendre quand on ne peut pas passer de flag.
func demanderPhrase(env *Env, pass *passphraseSource) ([]byte, error) {
	for {
		p, err := pass.resolve(env, "Passphrase to protect this identity: ")
		if err == nil {
			return p, nil
		}
		// Hors mode interactif, ou quand la phrase vient d'une source non humaine
		// (fichier, variable d'environnement), redemander ne servirait a rien : la
		// reponse serait identique. Le message d'origine est alors le bon.
		if !env.Interactive || !pass.fromHuman(env) {
			if errors.Is(err, ErrNoPassphrase) {
				return nil, errors.New("no passphrase supplied; pass -no-passphrase to " +
					"store the identity unprotected")
			}
			return nil, err
		}

		// Pas de compteur d'essais. Un plafond de trois tentatives finit par refuser
		// alors que la personne est devant et veut manifestement une identite : c'est
		// une limite qui ne protege de rien et qui frustre. La sortie est donc une
		// QUESTION plutot qu'un epuisement, et repondre non ramene simplement a la
		// saisie. C'est l'utilisateur qui decide quand arreter, pas un decompte.
		fmt.Fprintf(env.Stderr, "\n%v\n", err)
		reponse, ok := oui(env, "Create the identity WITHOUT any protection? Anyone who "+
			"reads the file then has it. [y/N] ")
		if !ok {
			// Personne au clavier, ou entree fermee. Boucler ici serait une attente
			// infinie sans rien pour l'interrompre.
			return nil, errors.New("no identity created")
		}
		if reponse {
			return nil, nil
		}
		fmt.Fprintln(env.Stdout, "\nRight, a passphrase then.")
	}
}

// oui pose une question fermee et lit la reponse.
//
// Une question plutot qu'un flag, parce qu'un flag ne se tape pas depuis un menu
// contextuel. Tout ce qui n'est pas un oui franc vaut non : le defaut d'une question dont
// la mauvaise reponse est irreversible doit etre le refus.
//
// Le second retour distingue « la reponse est non » de « personne n'a pu repondre », et
// cette distinction n'est pas cosmetique : l'appelant boucle sur un non, donc confondre
// les deux transformerait une entree fermee en attente infinie que rien ne vient
// interrompre.
func oui(env *Env, question string) (reponse bool, lu bool) {
	if env.Stdin == nil {
		return false, false
	}
	fmt.Fprint(env.Stdout, question)
	ligne, err := bufio.NewReader(env.Stdin).ReadString('\n')
	if err != nil && ligne == "" {
		return false, false
	}
	switch strings.ToLower(strings.TrimSpace(ligne)) {
	case "y", "yes", "o", "oui":
		return true, true
	}
	return false, true
}

// runIdentity shows what is already on this machine.
//
// The command that was missing, and its absence was the real defect: the public identity
// was printed once by keygen and could never be seen again. A user who closed that window
// still had a working private key and no way to tell anyone how to encrypt to them, short
// of regenerating and losing access to everything already sealed to the old identity.
//
// It also repairs the situation rather than only reporting it: when the public file is
// absent, because the identity predates it, it is written from the private key.
func runIdentity(env *Env, args []string) error {
	fs := newFlagSet(env, "identity", "[-identity FILE]")
	which := fs.String("identity", "", "read this identity instead of the default one")
	unlock := &passphraseSource{}
	unlock.registerAs(fs, "identity-passphrase", "the passphrase protecting the identity file")
	if err := fs.Parse(args); err != nil {
		return err
	}

	path := *which
	if path == "" {
		p, err := keystore.DefaultIdentityPath()
		if err != nil {
			return err
		}
		path = p
	}
	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("no identity at %s. Run 'noisecrypt keygen' to create one", path)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	// Lu uniquement pour savoir s'il est protege. `resolveIdentity` attend un CHEMIN ou
	// une identite en ligne, pas le contenu d'un fichier : lui passer le contenu le fait
	// echouer sur « ni une identite privee ni un fichier lisible », ce qui envoie chercher
	// un fichier corrompu la ou l'appel etait simplement mal forme.
	locked := crypt.IsLockedIdentity(strings.TrimSpace(string(raw)))

	id, err := resolveIdentity(env, path, unlock)
	if err != nil {
		return err
	}

	fmt.Fprintf(env.Stdout, "Private identity: %s\n", path)
	if locked {
		fmt.Fprintln(env.Stdout, "  protected by a passphrase.")
	} else {
		fmt.Fprintln(env.Stdout, "  UNPROTECTED: anyone who reads that file has it.")
	}

	pub := keystore.PublicPathFor(path)
	if _, err := os.Stat(pub); err != nil {
		// Ecrite plutot que seulement signalee absente : elle se derive de la privee,
		// donc il n'y a aucune raison de demander a l'utilisateur de la reconstituer.
		if err := keystore.WriteIdentityFile(pub, id.Public.String(), false); err != nil {
			fmt.Fprintf(env.Stderr, "  (could not write %s: %v)\n", pub, err)
		} else {
			fmt.Fprintf(env.Stdout, "\nPublic identity was missing; written to %s.\n", pub)
		}
	} else {
		fmt.Fprintf(env.Stdout, "\nPublic identity: %s\n", pub)
	}

	fmt.Fprintf(env.Stdout, "%s\n", id.Public.String())
	fmt.Fprintf(env.Stdout, "\nFingerprint: %s\n", id.Public.Short())
	fmt.Fprintln(env.Stdout, "Compare that over a channel the identity did not travel on.")
	return nil
}

func runSeal(env *Env, args []string) error {
	fs := newFlagSet(env, "seal", "-in FILE [-out FILE] [-to IDENTITY | passphrase flags]")
	in := fs.String("in", "", "file to encrypt (required)")
	out := fs.String("out", "", "container to write (default: the input name with .ncry appended)")
	to := fs.String("to", "", "recipient public identity, or a file containing one; omit to seal with a passphrase")
	toSelf := fs.Bool("to-self", false, "seal for this machine's own identity, falling back to a passphrase if there is none")
	noCompress := fs.Bool("no-compress", false, "skip compression (use for already-compressed input)")
	signWith := fs.String("sign", "", "sign the container with this private identity, or a file containing one")
	chunk := fs.Uint("chunk-size", uint(crypt.DefaultChunkSize), "plaintext bytes per encrypted chunk")
	kdfTime := fs.Uint("kdf-time", uint(crypt.DefaultArgonTime), "Argon2id passes (passphrase mode)")
	kdfMemory := fs.Uint("kdf-memory", uint(crypt.DefaultArgonMemory), "Argon2id memory in KiB (passphrase mode)")
	kdfLanes := fs.Uint("kdf-lanes", uint(crypt.DefaultArgonLanes), "Argon2id lanes (passphrase mode)")
	force := fs.Bool("force", false, "overwrite the output file if it already exists")
	pass := &passphraseSource{confirm: true}
	pass.register(fs)
	unlock := &passphraseSource{}
	unlock.registerAs(fs, "identity-passphrase", "the passphrase protecting the identity file")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *in == "" {
		fs.Usage()
		return errors.New("-in is required")
	}

	if _, err := narrow[uint32]("chunk-size", *chunk, math.MaxUint32); err != nil {
		return err
	}
	kdf, err := kdfFromFlags(*kdfTime, *kdfMemory, *kdfLanes)
	if err != nil {
		return err
	}

	sealed, plainSize, err := sealFile(env, *in, sealOptions{
		to: *to, toSelf: *toSelf, signWith: *signWith, noCompress: *noCompress, kdf: kdf, unlock: unlock,
	}, pass)
	if err != nil {
		return err
	}

	target := *out
	if target == "" {
		target = *in + ".ncry"
	}
	if err := writeOutput(target, sealed, *force, 0o600); err != nil {
		return err
	}

	fmt.Fprintf(env.Stdout, "Sealed %s (%s) into %s (%s).\n",
		*in, humanBytes(plainSize), target, humanBytes(int64(len(sealed))))
	reportVideoCost(env, plainSize, int64(len(sealed)))
	return nil
}

func runOpen(env *Env, args []string) error {
	fs := newFlagSet(env, "open", "-in FILE [-out FILE] [-identity FILE | passphrase flags]")
	in := fs.String("in", "", "container to decrypt (required)")
	out := fs.String("out", "", "file to write (default: the name stored inside the container)")
	identity := fs.String("identity", "", "private identity, or a file containing one")
	from := fs.String("from", "", "require that the container be signed by this public identity")
	requireSig := fs.Bool("require-signature", false, "refuse a container that carries no signature")
	force := fs.Bool("force", false, "overwrite the output file if it already exists")
	pass := &passphraseSource{}
	pass.register(fs)
	unlock := &passphraseSource{}
	unlock.registerAs(fs, "identity-passphrase", "the passphrase protecting the identity file")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *in == "" {
		fs.Usage()
		return errors.New("-in is required")
	}

	sealed, err := readInput(*in)
	if err != nil {
		return err
	}

	opened, err := openSealed(env, sealed, openOptions{
		identity: *identity, from: *from, requireSignature: *requireSig, unlock: unlock,
	}, pass)
	if err != nil {
		return err
	}

	target := *out
	if target == "" {
		// The stored name is already sanitised to a base name by the container
		// layer, so it cannot escape the current directory.
		target = opened.Name
	}
	if err := writeOutput(target, opened.Data, *force, 0o600); err != nil {
		return err
	}

	if !opened.ModTime.IsZero() {
		// Best effort: failing to restore a timestamp is not worth failing the
		// whole extraction over.
		_ = os.Chtimes(target, opened.ModTime, opened.ModTime)
	}

	fmt.Fprintf(env.Stdout, "Recovered %s (%s) from %s.\n",
		target, humanBytes(int64(len(opened.Data))), *in)
	reportSigner(env, opened)
	return nil
}

func runEstimate(env *Env, args []string) error {
	fs := newFlagSet(env, "estimate", "-in FILE [-profile NAME]")
	in := fs.String("in", "", "file to measure (required)")
	name := fs.String("profile", "", "report only this profile instead of all of them")
	noCompress := fs.Bool("no-compress", false, "assume compression is skipped")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *in == "" {
		fs.Usage()
		return errors.New("-in is required")
	}

	data, err := readInput(*in)
	if err != nil {
		return err
	}

	// Pack for real rather than guessing at the compression ratio. Guessing is how
	// an estimate ends up wrong by a factor of five on exactly the inputs where
	// being wrong matters, namely already-compressed archives.
	compression := container.CompressionGzip
	if *noCompress {
		compression = container.CompressionNone
	}
	packed, err := container.Pack(container.Metadata{Name: filepath.Base(*in), Compression: compression}, data)
	if err != nil {
		return err
	}

	// Sealing adds the header plus one tag per chunk. Compute it rather than
	// sealing, so estimate never has to ask for a passphrase.
	sealed := int64(len(packed)) + sealOverhead(int64(len(packed)), crypt.DefaultChunkSize)

	profiles := profile.All()
	if *name != "" {
		p, err := profile.Lookup(*name)
		if err != nil {
			return err
		}
		profiles = []profile.Profile{p}
	}

	fmt.Fprintf(env.Stdout, "%s: %s on disk, %s after packing and sealing\n\n",
		*in, humanBytes(int64(len(data))), humanBytes(sealed))

	for _, p := range profiles {
		e := p.Estimate(int64(len(data)), sealed)
		fmt.Fprintf(env.Stdout, "  %-8s %dx%d, %d px cells, %d levels, %.0f%% parity\n",
			p.Name, p.Width, p.Height, p.CellSize, p.Levels, p.Redundancy()*100)
		fmt.Fprintf(env.Stdout, "           %s per frame, %s/s\n",
			humanBytes(int64(p.PayloadBytesPerFrame())), humanBytes(int64(e.BytesPerSec)))
		fmt.Fprintf(env.Stdout, "           %d frames, %s of video at %d fps\n",
			e.Frames, humanDuration(e.Duration), p.FPS)
		fmt.Fprintf(env.Stdout, "           measured: %s (%s)\n",
			p.Evidence, p.EvidenceNote)
		fmt.Fprintln(env.Stdout)
	}

	return nil
}

func runProfiles(env *Env, args []string) error {
	fs := newFlagSet(env, "profiles", "")
	if err := fs.Parse(args); err != nil {
		return err
	}

	for _, p := range profile.All() {
		fmt.Fprintf(env.Stdout, "%s\n  %s\n", p.Name, p.Summary)
		fmt.Fprintf(env.Stdout, "  %dx%d at %d fps, %d px cells, %d levels, %.0f%% parity\n",
			p.Width, p.Height, p.FPS, p.CellSize, p.Levels, p.Redundancy()*100)
		fmt.Fprintf(env.Stdout, "  %s per frame, %s/s\n",
			humanBytes(int64(p.PayloadBytesPerFrame())),
			humanBytes(int64(p.PayloadBytesPerFrame()*p.FPS)))
		fmt.Fprintf(env.Stdout, "  measured: %s (%s)\n\n", p.Evidence, p.EvidenceNote)
	}
	return nil
}

// sealOverhead returns how many bytes sealing adds: the header plus one
// authentication tag and one length prefix per chunk.
func sealOverhead(payload int64, chunkSize int) int64 {
	chunks := (payload + int64(chunkSize) - 1) / int64(chunkSize)
	if chunks == 0 {
		chunks = 1
	}
	// The passphrase header is the smaller of the two; using it keeps the estimate
	// from over-reporting for the common case.
	const headerBytes = 56
	return headerBytes + chunks*int64(4+crypt.TagSize)
}

func reportVideoCost(env *Env, input, sealed int64) {
	fmt.Fprintln(env.Stdout, "\nVideo cost, if encoded:")
	for _, p := range profile.All() {
		e := p.Estimate(input, sealed)
		fmt.Fprintf(env.Stdout, "  %-8s %d frames, %s at %dx%d\n",
			p.Name, e.Frames, humanDuration(e.Duration), p.Width, p.Height)
	}
}

func readInput(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, fmt.Errorf("%s is a directory", path)
	}
	if info.Size() > maxInputSize {
		return nil, fmt.Errorf("%s is %s, above the %s ceiling this build reads into memory",
			path, humanBytes(info.Size()), humanBytes(maxInputSize))
	}
	return os.ReadFile(path)
}

func writeOutput(path string, data []byte, force bool, mode os.FileMode) error {
	flags := os.O_WRONLY | os.O_CREATE | os.O_EXCL
	if force {
		flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	}
	f, err := os.OpenFile(path, flags, mode)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("%s already exists; pass -force to overwrite it", path)
		}
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// resolveRecipient accepts either a public identity token or a path to a file
// containing one, so a caller does not have to care which they have.
// cheminPublicDeLaMachine rend le chemin de la moitie publique de l'identite de ce poste,
// et une erreur disant pourquoi il n'y en a pas.
//
// L'existence est verifiee ici plutot que laissee a resolveRecipient : « pas d'identite sur
// cette machine » doit conduire a un repli sur la phrase de passe, alors qu'un fichier
// present mais illisible ou corrompu est une vraie erreur qu'il faut remonter. Les deux se
// ressemblent si on se contente d'essayer de lire.
func cheminPublicDeLaMachine() (string, error) {
	prive, err := keystore.DefaultIdentityPath()
	if err != nil {
		return "", err
	}
	pub := keystore.PublicPathFor(prive)
	if _, err := os.Stat(pub); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", errors.New("no public identity file beside the stored one")
		}
		return "", err
	}
	return pub, nil
}

func resolveRecipient(s string) (crypt.PublicIdentity, error) {
	if id, err := crypt.ParsePublicIdentity(s); err == nil {
		return id, nil
	}
	b, err := os.ReadFile(s)
	if err != nil {
		return crypt.PublicIdentity{}, fmt.Errorf("%q is neither a public identity nor a readable file", s)
	}
	return crypt.ParsePublicIdentity(strings.TrimSpace(string(b)))
}

// resolveIdentity accepts a private identity token, a path to a file holding one, or
// nothing at all, in which case the default location is consulted.
//
// A stored identity may be locked under a passphrase, so this asks for one when it meets
// that shape and not before: prompting first and discovering afterwards that no
// passphrase was wanted is how people learn to type one at any prompt.
// abrege raccourcit une valeur avant de la citer dans une erreur.
//
// Le message ci-dessous recopiait la valeur entiere, donc une identite privee complete
// quand l'appel etait mal forme. Meme verrouillee, une cle privee n'a rien a faire dans
// une sortie de terminal ou un journal, et un blob de 400 caracteres noie le message qui
// compte.
func abrege(s string) string {
	const max = 40
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}

func resolveIdentity(env *Env, s string, unlock *passphraseSource) (*crypt.PrivateIdentity, error) {
	if s != "" {
		if id, err := crypt.ParsePrivateIdentity(s); err == nil {
			return id, nil
		}
	}

	path := s
	if path == "" {
		p, err := keystore.DefaultIdentityPath()
		if err != nil {
			return nil, err
		}
		path = p
	}

	b, err := os.ReadFile(path)
	if err != nil {
		if s == "" {
			return nil, fmt.Errorf("no identity given and none stored at %s", path)
		}
		return nil, fmt.Errorf("%q is neither a private identity nor a readable file",
			abrege(s))
	}
	stored := strings.TrimSpace(string(b))

	if !crypt.IsLockedIdentity(stored) {
		return crypt.UnlockIdentity(stored, nil)
	}
	if unlock == nil {
		unlock = &passphraseSource{}
	}
	pass, err := unlock.resolve(env, fmt.Sprintf("Passphrase for %s: ", path))
	if err != nil {
		return nil, err
	}
	defer zero(pass)
	return crypt.UnlockIdentity(stored, pass)
}

func zero(b []byte) {
	for i := range b {
		b[i] = 0
	}
}
