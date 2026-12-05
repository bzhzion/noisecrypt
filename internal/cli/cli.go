// Package cli implements the NoiseCrypt command line.
//
// Everything the tool can do is reachable from flags and arguments, with no
// interactive prompt in the way. That is a deliberate reaction to prior art in this
// space, where the only entry point was a numbered menu: it made the tool
// impossible to script, impossible to put in a cron job, impossible to run over a
// batch of files, and impossible to test end to end. An interactive mode is a
// convenience layer that may be added on top later; it is not the interface.
//
// The one exception is passphrase entry, which reads from the terminal without
// echo when no other source is given. A passphrase on a command line ends up in the
// shell history and in the process list, where any other user on the machine can
// read it.
package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"

	"github.com/bzhzion/noisecrypt/internal/crypt"
	"strings"
)

// Version is overwritten at build time with the value of the git tag. It is never
// committed with a real version number: the version lives in the tags.
var Version = "dev"

// These two are variables rather than direct calls so a test can drive both branches.
// The real answer to the first depends on the console this process was given, which a
// test cannot arrange for itself, and the second serves until its listener closes, which
// a test cannot wait for.
var (
	launchedByDoubleClick = LaunchedByDoubleClick
	openInterface         = runGUI
)

type command struct {
	name    string
	summary string
	run     func(env *Env, args []string) error
}

// Env carries the process environment a command needs, so tests can drive the CLI
// without touching the real stdout, stderr or terminal.
type Env struct {
	Stdout io.Writer
	Stderr io.Writer
	Stdin  io.Reader

	// ReadPassphrase reads a passphrase without echoing it. Tests replace it.
	ReadPassphrase func(prompt string) ([]byte, error)

	// Interactive says a human is watching a console that will close on its own.
	//
	// Set only when the process was launched with `-pause`, which is to say from the
	// right-click and double-click entries this program writes itself. It is not a guess
	// about the terminal: a hidden console reports itself as a terminal, which is how an
	// earlier heuristic managed to hang a scheduled task.
	//
	// It changes what a failure is allowed to say. "pass -no-passphrase" is sound advice
	// to somebody at a shell and an impossible instruction to somebody who clicked a menu
	// entry: there is nowhere to pass it. So the same code asks again instead.
	Interactive bool
}

// DefaultEnv returns the environment used by the real binary.
func DefaultEnv() *Env {
	return &Env{
		Stdout:         os.Stdout,
		Stderr:         os.Stderr,
		Stdin:          os.Stdin,
		ReadPassphrase: readPassphraseFromTerminal,
	}
}

var commands = []command{
	{"encode", "encrypt a file and carry it as video", runEncode},
	{"decode", "recover a file from a video", runDecode},
	{"keygen", "generate a hybrid X25519 + ML-KEM-1024 identity", runKeygen},
	{"identity", "show the identity on this machine: its public half and fingerprint", runIdentity},
	{"seal", "encrypt a file into a .ncry container, without the video step", runSeal},
	{"open", "decrypt a .ncry container back to the original file", runOpen},
	{"estimate", "report the video cost of encoding a file, before encoding it", runEstimate},
	{"simulate", "measure which re-encoding qualities a profile survives", runSimulate},
	{"gui", "open the graphical interface in your browser", runGUI},
	{"shell", "add or remove the right-click and double-click integration (Windows)", runShell},
	{"profiles", "list the available channel profiles", runProfiles},
	{"version", "print the version", runVersion},
}

// Run dispatches a command line. It returns the process exit code.
func Run(env *Env, args []string) int {
	if len(args) == 0 {
		// Double-clicked in Explorer rather than typed into a shell. Printing usage
		// into a console that closes a tenth of a second later helps nobody, and this
		// binary carries a graphical interface, so the obvious gesture should reach it.
		if launchedByDoubleClick() {
			fmt.Fprintln(env.Stdout, "Opening the NoiseCrypt interface in your browser.")
			fmt.Fprintln(env.Stdout, "This window has to stay open while you use it.")
			fmt.Fprintln(env.Stdout, "\nFor the command line instead, run: noisecrypt -help")
			return runOrFail(env, openInterface, nil)
		}
		usage(env.Stderr)
		return 2
	}

	// A leading -pause is stripped before dispatch, so every command can be asked to
	// hold its window open without each one growing a flag for it. Handled here rather
	// than in the flag sets because it is not about any one command: it is about how the
	// process was launched, and only the shell registration knows that.
	pause := false
	if args[0] == "-pause" {
		pause, args = true, args[1:]
		if len(args) == 0 {
			usage(env.Stderr)
			return 2
		}
	}
	if pause {
		defer pauseBeforeClosing(env)
		// Le meme drapeau qui garde la console ouverte dit aussi qu'un humain la
		// regarde, donc qu'un message renvoyant vers un flag est inutilisable.
		env.Interactive = true
	}

	// Every spelling anyone actually types, rather than the three that happened to get
	// written. `-help` in particular is what Go's own flag package prints in its usage
	// line, so it is the form a Go user is most likely to try, and it exited 2 on
	// "unknown command". A help flag that has to be guessed correctly is not help.
	name := args[0]
	switch name {
	case "-h", "-help", "--help", "help":
		usage(env.Stdout)
		return 0
	case "-v", "-version", "--version":
		fmt.Fprintln(env.Stdout, Version)
		return 0
	}

	for _, c := range commands {
		if c.name != name {
			continue
		}
		err := c.run(env, args[1:])
		if err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return 2
			}
			fmt.Fprintf(env.Stderr, "noisecrypt %s: %v\n", name, err)
			return 1
		}
		return 0
	}

	fmt.Fprintf(env.Stderr, "noisecrypt: unknown command %q\n\n", name)
	usage(env.Stderr)
	return 2
}

// pauseBeforeClosing keeps a console open long enough for its contents to be read.
//
// Asked for by an explicit leading `-pause`, and never guessed. Two heuristics were tried
// and both were wrong. Owning the console does distinguish an Explorer launch from a
// typed command, but `Start-Process -WindowStyle Hidden` also gives a program its own
// console, and adding "standard input is a terminal" does not help either: a hidden
// console still reports one. Measured rather than assumed, and the result was a process
// that waited forever for a key nobody could press. A pause that can hang a scheduled
// task is worse than a window that closes too fast.
//
// The registry entries are the only caller, and they are written by this program, so the
// one place that needs the pause is the one place that can simply ask for it.
func pauseBeforeClosing(env *Env) {
	// No standard input means nobody to wait for. Found by a test that built an Env
	// without one and got a nil dereference: the real binary always sets it, which is
	// exactly why nothing else would have caught this.
	if env.Stdin == nil {
		return
	}
	fmt.Fprint(env.Stdout, "\nPress Enter to close this window. ")
	var scratch [1]byte
	_, _ = env.Stdin.Read(scratch[:])
}

// runOrFail reports a command's error the same way the dispatch table does.
func runOrFail(env *Env, run func(*Env, []string) error, args []string) int {
	if err := run(env, args); err != nil {
		fmt.Fprintf(env.Stderr, "noisecrypt: %v\n", err)
		return 1
	}
	return 0
}

func usage(w io.Writer) {
	fmt.Fprintf(w, "noisecrypt %s\n\n", Version)
	fmt.Fprintln(w, "Post-quantum encrypted containers, on their way to becoming video.")
	fmt.Fprintln(w, "\nUsage:\n  noisecrypt <command> [flags]\n\nCommands:")

	width := 0
	for _, c := range commands {
		width = max(width, len(c.name))
	}
	for _, c := range commands {
		fmt.Fprintf(w, "  %-*s  %s\n", width, c.name, c.summary)
	}
	fmt.Fprintln(w, "\nRun 'noisecrypt <command> -h' for the flags of a command.")
	fmt.Fprintln(w, "Add -version for the version, -help for this text.")
	// Said here rather than discovered when a command fails. `encode`, `decode` and
	// `simulate` shell out to FFmpeg; the other seven need nothing installed, and that
	// distinction is invisible from a list of commands.
	fmt.Fprintln(w, "\nencode, decode and simulate need FFmpeg on the system; nothing else does.")
}

// newFlagSet builds a flag set that reports errors through the command's error
// return rather than calling os.Exit, so Run stays testable.
func newFlagSet(env *Env, name, usageLine string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(env.Stderr)
	fs.Usage = func() {
		fmt.Fprintf(env.Stderr, "Usage: noisecrypt %s %s\n\n", name, usageLine)
		fs.PrintDefaults()
	}
	return fs
}

func runVersion(env *Env, args []string) error {
	fs := newFlagSet(env, "version", "")
	if err := fs.Parse(args); err != nil {
		return err
	}
	fmt.Fprintln(env.Stdout, Version)
	return nil
}

// humanBytes formats a byte count for a human reading a terminal. Binary units,
// because that is what the rest of the tool reasons in.
func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit && exp < 4; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTP"[exp])
}

// humanDuration formats a number of seconds the way someone deciding whether to
// wait would want to read it.
func humanDuration(seconds float64) string {
	switch {
	case seconds < 60:
		return fmt.Sprintf("%.0f s", seconds)
	case seconds < 3600:
		return fmt.Sprintf("%d min %02d s", int(seconds)/60, int(seconds)%60)
	default:
		h := int(seconds) / 3600
		m := (int(seconds) % 3600) / 60
		return fmt.Sprintf("%d h %02d min", h, m)
	}
}

func trimNewline(b []byte) []byte {
	return []byte(strings.TrimRight(string(b), "\r\n"))
}

// narrow converts a flag value to a narrower unsigned type, refusing rather than
// truncating.
//
// The naive `uint8(*flag)` silently wraps: -kdf-lanes 260 becomes 4, and the container
// is then sealed at a cost the user did not ask for and has no way to notice. The
// value that ends up in the header is the one the decoder will use, so the mismatch is
// permanent and invisible. Refusing costs one comparison.
func narrow[T ~uint8 | ~uint32](name string, v uint, maxValue uint) (T, error) {
	if v > maxValue {
		return 0, fmt.Errorf("-%s is %d, the maximum is %d", name, v, maxValue)
	}
	return T(v), nil
}

// kdfFromFlags builds the Argon2id parameters, rejecting values that would not
// survive the conversion to the widths the header stores them in.
func kdfFromFlags(timeV, memoryV, lanesV uint) (crypt.KDFParams, error) {
	t, err := narrow[uint32]("kdf-time", timeV, math.MaxUint32)
	if err != nil {
		return crypt.KDFParams{}, err
	}
	m, err := narrow[uint32]("kdf-memory", memoryV, math.MaxUint32)
	if err != nil {
		return crypt.KDFParams{}, err
	}
	l, err := narrow[uint8]("kdf-lanes", lanesV, math.MaxUint8)
	if err != nil {
		return crypt.KDFParams{}, err
	}
	return crypt.KDFParams{Time: t, Memory: m, Lanes: l}, nil
}
