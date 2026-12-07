# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

Versions live in git tags only. `go.mod` and any embedded version string are
patched by CI at tag time and are never committed with a real version number.

## [Unreleased]

## [0.9.0] - 2026-12-07

### Ajouté

- **Identités « vanité » : `keygen -vanity <préfixe>`**, avec `-vanity-ignore-case` et `-jobs`.
  Le jeton public commence par le texte choisi juste après `noisecrypt-public-v2:`. Seule la clé
  X25519 est cherchée (les 42 premiers caractères du jeton n'en dépendent que d'elle) ; ML-KEM,
  Ed25519 et ML-DSA sont tirées une fois, après la trouvaille, comme pour toute identité, et la
  phrase de passe protège la clé comme d'habitude. La recherche avance par additions de points
  sur la forme d'Edwards avec une inversion partagée par lot de 256 (environ 8 millions de clés
  par seconde sur 6 cœurs, 150 fois plus qu'une génération X25519 par essai), et chaque
  trouvaille est reconstruite par `crypto/ecdh` avant d'être rendue. Au-delà de 2^42 essais en
  moyenne (8 caractères), la recherche est refusée. Le préfixe ne prouve rien : c'est toujours
  l'empreinte qu'on compare, et `keygen` le dit. Nouvelle dépendance :
  `filippo.io/edwards25519`, d'où vient le code d'Edwards de la bibliothèque standard de Go.

### Sécurité

- **Go 1.26.6 vers 1.26.11.** `govulncheck` relevait 9 failles de la bibliothèque standard
  réellement appelées par le code (`net/http`, `crypto/tls`, `crypto/x509`, `net/textproto` :
  GO-2026-6603, 6607, 6608, 6611, 6612, 6613, 6617, 6809, 6859), toutes corrigées en 1.26.9 à
  1.26.11. Les binaires jusqu'à v0.8.0 étaient compilés avec 1.26.6 : mettre à jour. Le workflow
  Security était rouge depuis plusieurs commits ; il ne reste qu'un avis sur
  `golang.org/x/crypto/openpgp`, paquet que NoiseCrypt n'importe pas.

## [0.8.0] - 2026-12-05

### Ajouté

- **Niveau de sécurité 5 par défaut : ML-KEM-1024 et ML-DSA-87.** Toute nouvelle identité
  (`keygen`, interface) est désormais au niveau 5 de NIST, le plus haut, au lieu du niveau 3
  (ML-KEM-768, ML-DSA-65). Motif : les résultats quantiques d'Anthropic sur les réseaux
  euclidiens structurés (30 novembre 2026) et l'avis du Cryptography Incident Review Group, qui
  recommande le niveau le plus haut que l'application supporte. Ces résultats ne menacent aucun
  des deux niveaux, et le niveau 5 n'est pas une parade spécifique (le degré de l'anneau reste
  256) : c'est de la marge, pour quelques kilo-octets par conteneur.
  - **Rien ne casse.** Les identités de niveau 3 restent lues et utilisables, comme destinataires
    et comme signataires ; un conteneur suit le niveau de son destinataire et une signature celui
    de son signataire. Tout fichier déjà produit s'ouvre toujours, prouvé par un fichier témoin
    figé, scellé et signé par v0.7.2 (`internal/container/testdata/v1-level3-signed.bin`).
  - **Format** (`docs/FORMAT.md`) : jetons `noisecrypt-public-v2:` et `noisecrypt-secret-v2:`
    (5653 caractères pour le public), en-tête de mode `3` (1663 octets), bit 1 des drapeaux du
    contenu pour une signature de niveau 5 (4691 octets), libellés `noisecrypt/v2` séparés de
    ceux du niveau 3. Une version antérieure refuse ces formes comme non prises en charge au
    lieu de les mal lire.
  - Pour passer au niveau 5, générer une nouvelle identité et redonner son jeton public. Rien ne
    l'impose.

- **Pacman package** (`pacman.breizhzion.com`, `noisecrypt-bin`) : new `packaging/pacman/noisecrypt-bin/PKGBUILD` and `scripts/preparer-pkgbuild.py`, published through a dedicated forced-command key (`AXOLOTL_PACMAN_KEY`) that can only publish this package. No icon/.desktop entry, noisecrypt being CLI-only.

### Modifié

- `publish-apt.yml` removed: `release.yml`'s `apt` job now calls the reusable workflow shared with hae-app/oyant-desktop/beammeup/magic-osc (`bzhzion/workflows`), which now also publishes every `.deb` found in a release instead of just one (this repo ships both amd64 and arm64 in the same release).

### Corrigé

- Publication apt et pacman : appel de `bzhzion/workflows-public` au lieu du dépôt privé `bzhzion/workflows`. Un dépôt public ne peut pas appeler un workflow réutilisable privé : GitHub refusait tout `release.yml` (« workflow was not found ») et la release ne partait pas.
- `packaging/pacman/noisecrypt-bin/PKGBUILD`: version sorting for pacman, the hyphen is stripped and not replaced with `_` (which sorts after the stable version instead of before for a `beta`/`rc`). Fix proven on `bzhzion/justmakeq`, propagated here.

- **Politique de confidentialité, `noisecrypt.breizhzion.com/privacy`** (anglais puis français),
  demandée par le modérateur winget sur la PR de première soumission (politique 1.5.1 du dépôt
  winget). Écrite d'après une lecture de tout le code et non de mémoire : ce qui est traité, les
  fichiers écrits et leurs droits (identité dans `~/.noisecrypt`, `icacls` sous Windows), les
  fichiers temporaires, les clés de registre de l'intégration à l'explorateur, l'interface locale,
  ce que yt-dlp contacte, ce qu'un conteneur laisse voir en clair, et ce que la désinstallation
  garde (les identités, volontairement). Lien en pied de page et entrée du plan du site.
- **Garde-fou `scripts/verifier-ecritures-disque.py`**, transcrit de BeamMeUp et Hublot : la CI
  (job `privacy`) et la publication winget échouent quand le code écrit un nom que la page ne
  cite pas, ou quand ses points d'écriture, de réseau ou de lancement de programme changent
  (`scripts/ecritures-disque.json`). Un échec dit « relire la page », puis `--maj`. Prouvé rouge
  par deux mutations avant d'être cru.
- Le déploiement du site vérifie que `/privacy` sert bien la politique, en lisant le contenu.

### Modifié

- **Adresse de l'association : 34 rue Decomberousse, 69100 Villeurbanne** (le siège quitte le 4 rue Isabelle Sadoyan), dans `LICENSE.md`.
- **winget est mis à jour automatiquement à chaque tag**, comme BeamMeUp : le paquet
  `Breizhzion.NoiseCrypt` a été fusionné dans `microsoft/winget-pkgs` le 2026-10-24 en 0.7.2
  (PR #431231), donc `publish-winget.yml` devient appelable par un nouveau job `winget` de
  `release.yml`, seulement sur un push de tag et jamais pour une préversion. Il reste lançable à
  la main, avec un essai à blanc (`dry_run`) qui génère le manifeste sans ouvrir de PR. Un échec
  de `wingetcreate` fait désormais échouer l'étape.
- **Manifestes soumis au schéma 1.28.0**, celui qu'a exigé le modérateur, alors que `wingetcreate`
  (1.12.13) n'écrit que le 1.12.0 : génération sur disque, champ `ManifestVersion` relevé,
  validation contre les schémas JSON officiels, puis `wingetcreate submit`. L'essai à blanc
  parcourt tout sauf la soumission.

## [0.7.2] - 2026-10-09

### Corrigé

- **Site vitrine, mobile : le hero touchait les bords de l'écran.** Son `padding` en raccourci
  remettait les marges latérales à 0 et écrasait celles de `.centre`. Le reste de la page était
  correct ; le correctif de la 0.7.1 (marges globales à 32 px) visait à côté et est retiré.

## [0.7.1] - 2026-10-09

### Modifié

- **`actions/checkout` et `actions/setup-node` passent en v7** dans les workflows : les versions
  posées déclaraient `using: node20`, déprécié et déjà forcé sur Node 24 par GitHub. Les quatre
  changements de rupture de ces majeures ont été lus et confrontés au parc, aucun ne s'y applique,
  et les 11 runners de l'org sont en 2.336.0 ou mieux, au-dessus du minimum 2.327.1 qu'exigent
  `checkout` v5 et `setup-node` v5. Vérifié par un build iOS réel avant propagation.


### Fixed
- **Syncing the `winget-pkgs` fork** is now **blocking**. As a mere warning, the step
  carried on into a `wingetcreate update` that was already doomed, and failed a minute
  later with a message that does not name the cause, sending you to look at the package
  or the token instead. A failure here has a single likely cause, the fork has diverged
  from upstream, and it is repaired by hand. The error message now names it and gives
  the repair. Failure path verified against the live API.

## [0.7.0] - 2026-09-08

### Added

- **`icongen -thumb` writes the tile as a portfolio thumbnail**, so the entry on
  `breizhzion.com` comes from the same matrix as the application icon and the website's
  favicon. The geometry is parameterised by size rather than fixed on the master drawing:
  adding a third drawing for a third use would reopen the divergence just closed.
  - `thumbMarkRatio` is a named constant with the measurement that justifies it. The first
    attempt filled the thumbnail edge to edge; measured on `ombra.png` and `hucheor.png`, the
    mark there occupies about a third of the square, centred, on a flat ground in the
    project's colours. A full-bleed thumbnail among those does not read as a mark, it reads
    as a framing mistake, which is what painteau pointed at.
  - Proved harmless: both `.ico` files and `web/favicon.svg` regenerate byte for byte
    identical after the refactor.

- **A website, `noisecrypt.breizhzion.com`**, in `web/`: presentation and manual, in French,
  deployed to axolotl on a version tag or on demand. Static HTML and CSS behind nginx, the
  same shape as the other showcase sites of this parc, transcribed rather than reinvented.
  - **Encryption first, video second**, deliberately: the video layer is an optional
    transport, not the point of the tool, and a page that leads with it would sell the wrong
    thing.
  - Two frank panels, and they are not decorative scruple. One says plainly that this is
    **not steganography and offers no deniability**; the other says the video channel is
    **slow**, with the real figures. The audience of this project takes real risks, and a
    tool that lets people believe in a protection it does not provide is worse than no tool.
  - Explicitly attached to **Ombra**, BREIZHZION's digital support for activists and exposed
    groups, which is the frame that explains the tool's shape: no account, no server, no
    telemetry.
  - **The version is not written into the page.** It lives in the git tags, is resolved by
    `git describe` and substituted at build time, and the image refuses to build if a
    `{{VERSION}}` placeholder survives. The stylesheet carries a **commit** fingerprint and
    never the version number, which the parc convention forbids in a public cache-buster.
    A guard fails the build if that substitution stops matching, because a `sed` that finds
    nothing still exits 0.
  - The palette is the tool's own, taken from `internal/webui/assets/app.css` rather than
    invented. Somebody downloading from this site should recognise what they open.
  - Fonts self-hosted from `cdn.breizhzion.com`, no third-party request, no cookie, no
    analytics. CSP is one notch tighter than the site it was transcribed from: no
    `unsafe-inline` in `style-src`, because this page has no inline style attribute, checked
    rather than assumed.
  - ⚠️ **Two defects painteau caught by looking at it**, both of which reading the code would
    not have found. The card grid painted its container and let a `gap` draw the separators,
    so the container colour showed through wherever no card covered it: at reading width,
    `auto-fit` gave three columns for four cards and the empty cells became a grey block.
    Borders moved onto the cards. And the manual claimed the profile identity is "created
    once and used by default", which is **false**: nothing creates it for you, verified in
    the code, and the page now opens that section by saying so.

### Fixed

- **The README described the three right-click gestures as they were this morning.** It named
  the folder entry "New NoiseCrypt identity", a label that changed to "Create a NoiseCrypt
  identity here", did not mention the new **Decrypt with NoiseCrypt** verb, and did not say
  that encrypting now seals for the machine's own identity. All three were changed today, and
  the public front door still advertised the old behaviour.
  - It now also says the thing the website had to be corrected on: **create your identity
    first, because nothing creates it for you.**

- **The website's favicon and header logo were not the application's icon.** painteau asked
  why, and the answer is that they were a cell pattern hand-drawn in the HTML, meant to
  evoke the product. **The application's icon is a recognisable N**, built of macro cells
  with its diagonal in the signal colour, so the site was showing a mark that represented
  nothing.
  - `tools/icongen` now also emits the tile as SVG, **from the same matrix** that draws
    `assets/noisecrypt.ico`. One drawing, several outputs: a redesign of the icon takes the
    website's logo with it instead of leaving it behind.
  - The shape matrix and its geometry were extracted so the raster and vector paths cannot
    diverge. **Proved harmless: both `.ico` files regenerate byte for byte identical**, so
    the refactor changed no drawing.
  - Two tests, and the first was proved red by hand-editing the committed SVG: one fails if
    `web/favicon.svg` stops being what the generator produces, the other asserts the mark is
    still an N (both uprights solid, the diagonal present and in the signal colour) rather
    than checking a rendered size, since an accidental flattening into noise would pass any
    size check.
  - ⚠️ **And the first icon update was invisible online**, which is a second defect the first
    one uncovered. `nginx.conf` gives `.svg` a seven-day cache and the favicon is referenced
    under a fixed name, so Cloudflare kept serving the old drawing while the page was
    already the new one (`cf-cache-status: HIT`, age 733 s). The stylesheet was protected by
    a fingerprint and **the icon sitting right beside it was not**: the third time in one day
    that a pattern was fixed in one place and not the others. Both references now carry the
    commit fingerprint, a guard asserts there are exactly two of them, and the edge cache was
    purged for the copy already served.

- **Right-clicking a `.ncry` offered only to re-encrypt it.** Reported by painteau. Two
  causes, and it took both to produce that menu.
  - The decrypt verb **had no label**. It existed, as the file type's default action, but
    Windows then shows it as "Open", a word that does not say the file will be decrypted.
    It now reads "Decrypt with NoiseCrypt" and carries the container icon.
  - The encrypt verb is registered on `*`, so on every file, containers included. It now
    excludes them through `AppliesTo`, because re-encrypting a container into
    `thing.ncry.ncry` is the one thing nobody wants on that menu.
  - Between a mute "Open" and an explicit "Encrypt with NoiseCrypt", the menu genuinely
    looked like it only offered re-encryption. **Neither half alone explains the report**,
    which is why both are fixed.
  - The summary `shell register` and `shell status` print was corrected too: it claimed
    "Right-click any file" and never mentioned decrypting at all. A recap that misdescribes
    the integration it just wrote is the same defect as the rest.
  - `.ncry` now exists as one constant. It was hardcoded in the extension key, and the new
    clause needs the same value: two literals that must agree with nothing linking them.
  - Tests pinned, **and proved red on each of the two defects separately** before being
    kept.
  - ⚠️ **Not verifiable from here**: whether Explorer honours `AppliesTo`. The value is
    written and the mechanism is documented, but the only real test is a right-click, and
    this morning's lesson was exactly that inspecting the registry clicks nothing.

## [0.6.0] - 2026-09-08

### Changed

- **Right-click "encrypt" now seals for this machine's own identity, not under a
  passphrase.** painteau's point, and it makes the two gestures symmetric: double-clicking a
  `.ncry` **already** consults the stored identity for a hybrid container, so encrypting and
  reopening now happen without a single prompt. Sealing under a passphrase meant inventing
  one and retyping it to reopen, for a file usually encrypted for oneself.
  - Falls back to a passphrase when the machine has no identity, **and says so**. The
    silence would have been the real defect: the two containers are not the same thing, one
    opens only with that identity and the other opens anywhere.
  - Announces what it decided on the user's behalf, with the fingerprint and the
    consequence: only somebody holding that identity can open it, and that includes you.
  - Only the **public** half is read, deliberately: it is not encrypted, so nothing asks for
    the passphrase that may protect the private identity. Sealing does not require being
    able to open.
  - **The command line is unchanged.** This rides on a `-to-self` flag that the context menu
    passes, rather than on what a bare `seal` does. Silently changing that would produce
    containers openable on one machine where they used to be openable anywhere, and nobody
    would have been told. A test pins that a bare `seal` still refuses without a passphrase
    even when an identity sits right beside it.

### Fixed

- **Right-click "encrypt", press Enter on the passphrase prompt, and the window announced
  `no passphrase supplied` and closed.** Reported by painteau, reproduced to the character.
  An empty entry now says what is wrong and asks again, on both encrypting and decrypting.
  - **The same defect had been fixed hours earlier, for `keygen` only.** Its
    `demanderPhrase` carries a long comment about exactly this: a message written for
    somebody at a shell, served to somebody who just clicked a context menu, with no way
    to act on it. The two most used verbs of the program kept the fault. **Fixing a pattern
    in one place and not the others is the real lesson here**, and it is the second time
    today: this morning the Start Menu shortcut was found broken because verifying an
    installation through the registry never clicks anything.
  - **Measured before being fixed, through a real console rather than reasoned about.** Two
    causes were possible and they needed opposite fixes: an entry accepted as empty, or a
    read that never waited. The prompt does wait, so it was the former. Without that check
    the fix could have been aimed at the wrong half.
  - `ErrPassphraseTooShort` is now a sentinel, because the length floor was a bare
    `fmt.Errorf` and therefore indistinguishable from a read failure. **That distinction is
    what makes the retry safe**: a read that fails because nobody is there returns
    immediately, since looping there would be an infinite wait with nothing to interrupt
    it, which on an Explorer-launched window is worse than the original defect.
  - `stdinIsTerminal` became a variable so tests can override it. Without that seam the
    retry loop is untestable: it requires a terminal, a test suite never has one, so the
    test would pass without ever exercising the loop and would prove nothing.
  - Five tests, and one of them corrected me: the first version expected two prompts and
    got EOF, because sealing also asks for a **confirmation**. Three prompts, not two.

## [0.5.1] - 2026-09-08

### Fixed

- **The Start Menu shortcut never did what it says.** It is described as "Open the
  NoiseCrypt interface" and passed **no arguments**, so clicking it opened a console,
  printed the help text and closed again: `noisecrypt.exe` with no command exits 2, a usage
  error. It now passes `gui`.
  - Nobody noticed because the tool is used from a terminal, and because verifying an
    installation through the registry does not click the shortcuts. Found while
    investigating why winget's validation pipeline flagged the package.
  - **This is the most plausible cause of the `Validation-Executable-Error`** on winget PR
    #430831: the pipeline installs, then launches the primary executable, and that
    executable returned 2.
  - Verified by building the installer, installing it, and checking that the shortcut
    target now stays alive and serves the interface on `127.0.0.1` with HTTP 200, rather
    than reading the argument off the shortcut and calling it done.

- **The binary's Windows properties said `dev`, and 0.5.0 shipped that way.** Found while
  installing the release on a real machine: `noisecrypt version` correctly reported 0.5.0
  while right-clicking the file showed `dev` as both file version and product version.
  **Same family as the installer's `0.0.0.0`, fixed earlier the same day, one file away**,
  and missed then because only the installer was looked at. Two paths to the same number,
  so two defects and now two checks.
  - The cause is a deliberate tradeoff that stays: the `.syso` resources are **committed**
    so `go build ./cmd/noisecrypt` remains the single command the README promises, and
    `winres/winres.json` carries `dev` because the version lives in git tags and never in
    a committed file. The committed file is right to say `dev`; the release is what has to
    stamp it. It now does, without committing the result.
  - The version is passed explicitly rather than through go-winres' `git-tag` special
    value, which yields a `git describe` string such as `v0.5.0-1-g617dfc8`: the installer
    says `0.5.0`, and two files describing one build must not print different numbers.
  - Checked by a new step, and **the check was proved red on the real case** before being
    kept: a binary built from the committed resource fails it. The runner is Ubuntu and
    cannot query a PE resource, but it does not need to, since `RT_VERSION` stores its
    strings as UTF-16LE. It asserts the presence of the right value rather than the absence
    of `dev`, a word too short to conclude anything from.
  - Both icon groups were verified to survive the regeneration, pixel for pixel, 869
    differing pixels of 1024 between the application tile and the container page. A byte
    comparison of the resource was tried first and discarded as meaningless: changing the
    length of the version string shifts every offset after it, so 10% of the file differs
    for a reason that says nothing about the icons.

- **`latest.json` advertised 0.3.1 on the most-read platform key, and 0.5.0 published that
  way.** Found by checking the served manifest after the release instead of trusting the
  green workflow. It carried **two naming conventions at once**: a current set
  (`windows_x64`, `macos_x64`, `macos_arm64`) correctly at 0.5.0, and an abandoned set
  (`windows_amd64`, `macos-amd64`, `macos-arm64`) frozen at 0.3.1 with download links to
  match. A site reading the first of those would have shown a version two minors old,
  with nothing anywhere reporting a problem.
  - Cause: the step started from the previous manifest and only **overwrote** the keys it
    knows, so keys from a convention this project stopped using in 0.3.1 survived every
    release since. Now built from scratch.
  - **The merge was defending against a hazard that does not exist here.** Its comment
    cited the workflow's `concurrency` guard, but this job is the only writer of the file
    and writes every platform in one pass, checked across all the repository's workflows.
    It preserved no useful key and accumulated only stale ones. A manifest describes the
    current state; it has no history to keep. Same shape as the empty-file-part guard
    removed earlier in this release: a defence written for a case that cannot arise, which
    then causes the fault it was meant to prevent.
  - The live file was repaired by hand with the fixed logic, after backing up the old one
    and verifying that all six URLs it names answer `200` with sizes matching the release
    assets. A manifest pointing at a 404 would be worse than a stale one.
  - Verified against the other three applications sharing `dl.breizhzion.com`: hae,
    beammeup and hublot each carry a single consistent key set, so this was NoiseCrypt's
    alone and not the shared convention's.

## [0.5.0] - 2026-09-07

### Added

- **Decode straight from a URL, when yt-dlp is installed.** `noisecrypt decode -url ...`,
  and the same field in the interface. Recovering a container off a platform meant
  downloading the video by hand first, which is two tools and a downloads folder for
  something the machine can do in one step.
  - **Optional, and never installed on your behalf.** yt-dlp is found if it is there and its
    absence is reported, exactly as FFmpeg already was. Bundling it would end the six-target
    build in one matrix; fetching it at the moment it is needed would give this tool an
    update channel whether it admitted to one or not. Reported separately from FFmpeg,
    because the two absences are not comparable: without FFmpeg the whole panel is dead,
    without yt-dlp one field is missing and a sentence explains why.
  - `-f bv*/b`, the best video stream and no audio. Quality is not a preference here: a
    lower rendition has fewer pixels to a macropixel and below the profile's tolerance the
    file does not come back. Asking for audio would also make yt-dlp merge two streams
    through FFmpeg for a track that gets discarded.
  - `-S res,br`, resolution then bitrate, stated rather than left to yt-dlp's default
    ordering. **It changes the answer, measured on the actual validation video and not
    inferred**: YouTube offered three renditions at 1080x1920, H.264 at 1639k, VP9 at
    470k and AV1 at 409k, and `bv*` alone took the AV1 while the explicit sort takes the
    H.264. **Four times the bitrate at identical resolution**, for one flag. Both probably
    decode, but the wider margin is the one to take, and an ordering that is written down
    cannot change underneath us. Checked with `--simulate --print`, which answers the
    format question without downloading anything.
  - Fixed output basename, so the video's title never reaches a path. A title is
    attacker-supplied text, and a fixed name removes the question rather than answering it
    with an escaping rule.
  - `--no-config` first in the argument list, and load-bearing. Without it yt-dlp reads its
    own configuration files, which can carry any option it accepts including `--exec`: a
    poisoned config in the user's profile would turn pasting an address into running a
    command. Every other fixed argument only means anything behind it.
  - `--` before the address, and an address beginning with a dash refused before that.
    Either alone would do; both are here because the failure is silent.
  - https only, and the host resolved and refused if it lands on a private address,
    including **100.64.0.0/10** which `net.IP.IsPrivate` does not cover and which is this
    parc's entire tailnet. Every resolved address is checked and not the first, since a name
    answering with one public and one loopback address is the shape that defeats a check
    that stops early. Stated plainly in the package documentation: yt-dlp resolves again
    itself and follows its own redirects, so this is defence in depth on a tool whose
    address comes from the person at the machine, not a filter between a stranger and an
    internal network.
  - Bounded by the command line's 8 GiB input ceiling rather than the interface's 512 MiB
    upload limit. Nothing passes through memory on this path, so the reason that limit
    exists does not apply, and applying it anyway would refuse exactly the videos the
    feature is for. Checked again on disk afterwards, because `--max-filesize` works from
    the size a site declares.
  - **Measured, not assumed: yt-dlp's install layout is not FFmpeg's.** FFmpeg's WinGet
    package unpacks an archive, so its binary sits two levels down under a versioned
    directory; yt-dlp ships the executable itself and lands directly in its package
    directory. Reusing the FFmpeg glob with the name changed would have failed in the
    quietest possible way, declaring the field unavailable on a machine that has the tool.
    Neither is shimmed onto `PATH` at all.
  - **A guard was written here for a case that does not exist, and removed.** An empty
    `<input type="file">` does submit a part, so an address with no file chosen looked like
    it might arrive as "both were given". net/http already treats a part with an empty
    filename as an ordinary form value, verified against both the shape a browser sends and
    the shape `mime/multipart` writes. The check could never fire, and a guard that cannot
    fire is worse than none because it looks like the reason something works. The test that
    pins the behaviour stayed.
  - **Verified end to end through a real platform round trip.** 50 KiB of random bytes
    encoded with the `social` profile, uploaded to YouTube, fetched back with
    `decode -url`, and recovered **byte for byte**: 448 frames of 448, none unreadable,
    same SHA256 either side. The address is recorded this time, in the parc documentation
    along with the two from the earlier validation, which turned out never to have been
    lost, only never written down.
  - ⚠️ **One public video answered `403`, and three readings of it were wrong before the
    right one. That sequence is the useful part.** First: "YouTube needs a JavaScript
    runtime", taken from yt-dlp's own warning. Wrong, and the warning only appeared
    because the shell it ran from exports a POSIX `PATH` a Windows executable cannot use,
    with deno installed the whole time. Second: "an old yt-dlp". Also wrong, upgrading
    changed nothing. Third, and this one was mine rather than inherited: "YouTube blocks
    downloads, so the platform validation cannot be replayed". **Wrong too, and the worst
    of the three**, because our own unlisted video downloaded without complaint minutes
    later. Only that one public video refuses. **A failure on one resource says nothing
    about access to the service**: test on the exact resource needed, never on a
    neighbour.

### Changed

- **The search for an external program moved to `internal/tools`.** It lived in
  `internal/video` with FFmpeg's directory list written into it, and a second caller needed
  the same search with a different list. Copying it would have meant two places to fix the
  day a package manager moves something. It now also checks the execute bit on Unix, which
  the FFmpeg-only version did not.

### Fixed

- **The address field shipped at half the width of every other field.** The stylesheet
  enumerates input types rather than styling `input` bare, so that a checkbox is not
  stretched across the column, and `url` was not among them. The failure is silent and
  cosmetic: the field works, it just looks wrong. Caught by measuring the rendered widths in
  a real browser, not by reading the CSS.

- **The installer announced `0.0.0.0` as its file version.** It was hardcoded, so every
  published installer up to and including 0.4.0 reports that in its Windows properties.
  Exactly the kind of number that lies, found while verifying the 0.4.0 release rather than
  by reading the file.
  - Derived from the real version now. The field only accepts a numeric quadruplet while a
    semver version may carry a prerelease suffix, so the `x.y.z` part is kept and completed.
  - If the version does not have that shape it falls back to `0.0.0.0` **rather than
    failing the build**: an installer without a version is annoying, an installer that does
    not build is blocking.
  - Verified on the three shapes: `0.4.1` gives `0.4.1.0`, `1.2.3-beta.4` gives `1.2.3.0`,
    and `dev` falls back. **The fallback was provoked, not assumed.**
  - Takes effect on the next release. 0.4.0's installer keeps `0.0.0.0`, and rebuilding a
    published artefact to change a metadata field is not worth breaking its hash for.

## [0.4.0] - 2026-09-07

**Code identique à 0.3.2.** Publiée uniquement pour que le numéro dise ce que la version
contient : une nouvelle commande, un nouveau fichier écrit à côté du précédent et une
nouvelle route d'API sont une addition de fonctionnalité, donc un incrément mineur, et
0.3.2 les a livrées sous un numéro de correctif.

La cause est notée parce qu'elle se reproduira : le tag avait été posé pour **éprouver un
bout de CI**, et le niveau du numéro a été choisi d'après ce motif immédiat plutôt que
d'après ce que le tag emportait réellement. Ne pas taguer pour tester une chaîne de
publication sans regarder son contenu.

Voir la section 0.3.2 pour le détail de ce qui est livré.

## [0.3.2] - 2026-09-07

⚠️ **Numérotée à tort en correctif.** This release shipped the whole identity feature
below, which is a minor bump by any reading of semantic versioning, and it got a patch
number because the tag was pushed to exercise the APT chaining without anyone looking at
what the tag was carrying. **The same content is re-released as 0.4.0 so the number tells
the truth.** Nothing is rewritten here: 0.3.2 is published, downloadable and referenced in
a winget pull request, and rewriting a served release's history would be worse than the
defect it fixes.

Its sections were also merged below. Each commit had inserted its own `### Fixed` or
`### Changed` at the top of `[Unreleased]` without folding into the previous one, so this
version's notes carried four `Fixed` and three `Changed` headings and opened on a CI fix
while burying the feature in the middle.

### Added

- **The interface manages this machine's identity**, which is what it could not do before.
  - The Identities tab now **states** what exists: the path, whether the private key is
    protected, and the fingerprint. A page that showed an empty field let the user conclude
    they had nothing, while the command line was already using the identity in their
    profile whenever they said nothing. The behaviour was correct and invisible.
  - Above every field that accepts a private identity, a line says what will be used:
    leave it empty and this machine's identity serves, fill it only to use another one
    **for this operation**, and nothing there replaces the machine's own.
  - **Two buttons, deliberately distinct.** `Install on disk` generates an identity **and
    writes it** where the machine looks; `Generate` hands one to the page and writes
    nothing, for a second identity or one that lives on a USB stick. One button called
    "Generate" that wrote nothing was the original defect: the user believed they had
    equipped their machine and the directory stayed empty. **A name that does not say
    whether something was written cannot be understood.**
  - The confirmation **names the exact path** before anything is written. "We are going to
    put a key on disk" without saying where is precisely the information whose absence
    produced the question "it created an identity, but where?"
  - Replacing an existing identity needs a second, explicit confirmation, and the route
    refuses without a `force` flag: it destroys access to everything encrypted to the old
    one, with no recovery. Both refusal paths verified, plus the passphrase floor.
  - This reverses a commented choice: `handleKeygen` said the process "never writes a key to
    disk on its own initiative". The principle is kept where it matters — this is a named
    action, distinct from `Generate`, behind a confirmation that gives the path, on a
    loopback-only server. An interface that cannot do what one comes to it for sends the
    user elsewhere.

- **`noisecrypt identity`**, which shows what is already on this machine: the public
  identity, its fingerprint, and whether the private key is passphrase-protected.
  - This closes the worst defect found so far. The public identity was printed exactly
    once, by `keygen`, into a console that closes on its own, and **no command could ever
    show it again**. The private key was safe and decryption kept working; the user simply
    had no way to tell anyone how to encrypt to them, short of regenerating and losing
    access to everything already sealed to the old identity. The only half meant to be
    shared was write-once.
  - It repairs rather than only reports: when the public file is absent, it is written from
    the private key.

- **`keygen` now writes the public half beside the private one**, `identity.ncrykey` and
  `identity.ncrypub`, the way SSH writes `id_ed25519.pub`.
  - Distinct final extensions rather than `.priv` and `.pub` before a shared one: Windows
    reads only the last segment, so both would be the same file type with one icon and one
    association. **A secret and a thing meant to be published should not look alike.**
  - The extensionless name written by earlier versions is still honoured when it is the one
    present. A rename would have been tidier and would also have been us moving somebody's
    only copy of a private key to satisfy a naming preference.
  - Consequence worth knowing: the public file is **not encrypted**, so the interface can
    state which identity this machine uses, and show its fingerprint, without asking for a
    passphrase first.
  - **No fingerprint file, deliberately.** A fingerprint verifies a public identity by
    being compared over a different channel. Written into the same directory as the key it
    describes it verifies nothing, since whoever can replace one can replace the other in
    the same gesture. It would look like a protection while being none.

### Changed

- `internal/keystore` extracted from `internal/cli`: the interface needs to know where
  identities live, and `cli` already imports `webui`, so reading it from there was an
  import cycle.
  - Two tests failed on the rename and **that was correct behaviour**, they caught it. They
    asserted the literal filename; they now ask `DefaultIdentityPath()` for it, so they
    break when the contract changes rather than when a name does.

- **`publish-apt.yml` is now chained after the build** (`workflow_run`) while remaining a
  **separate** workflow: its own file, its own permissions, and above all a dedicated SSH key
  unrelated to the build's other secrets.
  - ⚠️ It was "manual only", and the consequence on the sibling projects was that **the apt
    repository drifted in silence**: a package stayed at 0.1.0 while its releases went to
    1.0.1 then 1.0.2. Same pattern as winget — **the single manual step in an otherwise
    automated chain is the one that never happens.**
  - The manual trigger protected against little anyway: pushing a tag and dispatching a
    workflow need the **same** write permission, so it prevented accidental runs and not
    malicious ones. The real protection remains the server-side restricted key, unchanged.
  - Two guards, both necessary: `conclusion == 'success'` so a failed build publishes
    nothing, and `startsWith(head_branch, 'v')` so a branch push triggers nothing. Either
    one alone lets a case through.
  - ⚠️ `workflow_run` trap: it only fires if the file is on the default branch, and its
    context is that branch **and not the tag**, so the version comes from the event's
    `head_branch` rather than `github.ref`.

- Manifest keys now follow the estate's shared vocabulary (`windows_x64`, `macos_arm64`)
  rather than Go's build target names (`windows_amd64`, `macos-amd64`). The **filenames**
  keep Go's form: a manifest key that websites read and a build artefact name are two
  different things, and the first release published them mixed.

### Fixed

- **APT publishing is called by the release workflow** (`workflow_call`) rather than
  triggered by an event. The file stays separate, with its own permissions and its own
  dedicated SSH key.
  - ⚠️ **`workflow_run` does not fire.** Proven on the sibling project hublot: three
    attempts, **zero triggered runs**, from a tag and from a branch alike, with names
    matching exactly and the file present on the default branch. Cause not established.
  - `workflow_call` depends on no event to observe: the caller names the callee, so either
    the job is in the run or it is not. Verifiable at a glance.
  - `needs: publish` replaces the old `if`, and ⚠️ `secrets: inherit` is **mandatory**: a
    called workflow receives no secrets at all without it.

- The right-click entry on a folder **now creates the identity in that folder**. It was
  called "New NoiseCrypt identity" and ran `keygen` with no argument, so it wrote to the
  default location and **ignored the folder entirely**. A context menu whose effect does not
  depend on its context.
  - Labelled "Create a NoiseCrypt identity **here**", and the resulting identity states
    plainly that it is **not** the one this machine uses, with the flag needed to use it.
    Without that, someone creating one there believes they are equipped while `open` keeps
    looking in the profile: an inert identity that looks installed, which is worse than none.
  - ⚠️ `%V` and not `%1`. On a verb attached to `Directory\Background\shell`, `%1` is
    **empty**, so the program would receive a truncated path and write the identity
    somewhere unintended with nothing reporting it. The two tokens look alike enough that
    a human re-read does not catch it, so a test asserts both the presence of `%V` and the
    absence of `%1`.
  - The registration summary still advertised the old label. A summary describing a stale
    state is more misleading than silence.

- An announcement in the interface **did not refresh**. The first version set a flag and
  skipped on later calls, so after installing an identity those lines still claimed there
  was none. **An announcement that does not refresh is worse than no announcement**, since
  it describes a bygone state with the authority of the present.

- `MinPassphraseLength` moved into `crypt`. The interface enforces the same floor and could
  not read a constant living in `cli`, since `cli` imports `webui`. Two copies of a policy
  number is one copy too many.

- A path in a message was printed with `%q`, which escapes backslashes and produced a
  Windows path as `C:\Users\...` that nobody could copy.

- **A failure told the user to pass a flag they had no way of passing.** Creating an
  identity with no passphrase answered "pass -no-passphrase to store the identity
  unprotected", which is sound advice at a shell and an **impossible instruction** for
  somebody who just clicked "New identity" in a context menu: there is nowhere to type it.
  - When a human is watching, an empty passphrase now asks **once**: "create it without
    any protection?" Answer yes and it is created unprotected; answer no and it simply asks
    for a passphrase again.
  - **No attempt counter, deliberately.** A three-try ceiling ends up refusing somebody who
    is standing right there and plainly wants an identity: it protects against nothing and
    only frustrates. The exit is a question, not an exhaustion, and the user decides when
    to stop rather than a countdown.
  - The question distinguishes "the answer is no" from "nobody could answer". Not
    cosmetic: the caller loops on a no, so conflating the two would turn a closed input
    into an infinite wait with nothing to interrupt it. Verified by running with input
    closed, which now exits in 0.2 s.
  - The guard on that loop had to be measured, not reasoned: checking only the passphrase
    flags was not enough. With standard input on a pipe, the loop printed "standard input
    is not a terminal" **three times in a row** before giving up. No flag was set and the
    prompt function existed, yet nobody could type. **The condition being retried has to be
    one a human could actually change.**
  - Nothing partial is ever written on any of these paths, verified.

- An error message **echoed the entire private identity** into its output when the call was
  malformed. Locked or not, a private key has no business in a terminal or a log. Truncated.
## [0.3.1] - 2026-09-07

### Added

- **Debian packages, and publishing to the shared APT repository.** `release.yml` now
  builds a `.deb` per architecture from the binaries it already produced, rather than
  compiling a second time, and `publish-apt.yml` pushes them to `apt.breizhzion.com`
  (`apt install noisecrypt`).
  - **Versioning for Linux is delegated to the apt repository and deliberately not
    duplicated on R2**: a reprepro pool keeps every version under its own filename and its
    `Packages` index already pins each SHA256. A versioned copy elsewhere would be a second
    source of truth for the same fact.
  - Manual trigger only, and for one reason beyond the usual: this is the only workflow that
    touches a production machine from a **public** repository.
  - ⚠️ The SSH key is **dedicated and restricted server-side** by a forced command limited
    to a package named `noisecrypt`, with no shell and no file reads. That is what makes a
    key pointing at production acceptable in a public repository's secrets. **Never replace
    it with a general-access key.**
  - **Proved on all three refusal modes before being trusted**, transcribed from the sibling
    project's key: an arbitrary command (`cat /etc/passwd`) runs the forced command instead;
    an interactive shell is refused; and a package named anything other than `noisecrypt` is
    rejected by name. The third had to be tested on the server itself, because the first
    attempt to transfer a fake package here truncated it to 12 bytes and only re-proved the
    "not a valid .deb" branch — a refusal for the wrong reason is not the proof you wanted.

- **Publishing to `dl.breizhzion.com`**, the shared download domain: both installers under
  fixed and immutable versioned names, the bare macOS binaries under fixed names only, and
  a `latest.json` a website can read to show the current version without a redeploy.
  - Linux is **not** mirrored there: the manifest points at the apt repository instead, for
    the same reason as above.
  - ⚠️ Through the **S3 API** rather than `wrangler r2 object`, and not out of preference:
    per-bucket R2 permissions only work over the S3 API, the Cloudflare API requiring an
    account-wide one. This repository is public, so a credential able to write to production
    photo storage or the Portainer backups has no place in it. The token used is scoped to
    the releases bucket alone, and that refusal was **verified** before it was distributed.

### Added
- **`concurrency` on the release workflow**, with `cancel-in-progress: false`.
  - **Preventive, and the comment says so**: today each run publishes to the tag of its own
    version, so an older one finishing last overwrites nothing. The guard is in place
    before the thing it protects, namely the ongoing alignment that will add a manifest and
    a generic-name file shared across versions.
  - A first draft of that comment described the failure as already possible here. It was
    not, and it was corrected before committing: a comment describing a failure that does
    not exist eventually reads as a statement of fact.
  - The defect has happened elsewhere: on a sibling project an older build started 34
    minutes earlier, finished 14 minutes later, and overwrote the newer release.


### Added

- **Submitted to winget.** `Breizhzion.NoiseCrypt`, pull request
  [microsoft/winget-pkgs#430831](https://github.com/microsoft/winget-pkgs/pull/430831),
  **open and awaiting review**. `winget install Breizhzion.NoiseCrypt` does not work until
  it is merged, so it is not being advertised yet.
  - The manifests were written by hand rather than through `wingetcreate new`'s interview,
    which forced two values to be looked up instead of assumed: the hashes, recalculated
    locally and compared against the published `SHA256SUMS`, and the **`ProductCode`, read
    out of the registry after a real installation** (Inno Setup suffixes `_is1` to the
    `AppId`). That value is how winget recognises an already-installed copy, so guessing it
    wrong breaks **upgrading** while leaving installation working, which means it breaks
    silently and only at the next version.
  - The `Documentation` field had to go: schema 1.6.0 does not know it, and the local
    validator said so. Submitting a manifest an upstream validator might reject is worse
    than losing a field.
  - Not verified locally: `winget install --manifest` requires enabling `LocalManifestFiles`
    as administrator, and the winget-pkgs pipeline performs exactly that installation test
    on the pull request, in its own sandbox, before merging.

- **A Microsoft Store workflow, prepared and switched off.** Nothing in it has ever run.
  Publishing needs an application to exist in Partner Center, of type **EXE/MSI** since
  this installer is an Inno Setup executable and not an MSIX, plus one submission completed
  by hand so the listing, screenshots, age rating and privacy declarations exist: the
  workflow only replaces the package URL of an existing draft, it cannot create a listing.
  - Switched off three times, which is not decoration. Manual trigger only, so a tag cannot
    reach it. A preflight step that refuses until the product id and all four credentials
    are present, and **that is the one that travels with the repository**. And
    `gh workflow disable`, GitHub's own mechanism, so it cannot even be dispatched by hand.
    The third is the tidiest and deliberately not the only one: its state lives on GitHub
    rather than in the repository, so a clone does not carry it, exactly like
    `core.hooksPath`. A safeguard a clone loses in silence is not a safeguard.
  - The preflight tests for the literal value `-` as well as for emptiness, because a
    secret set with `gh secret set NAME --body -` holds a hyphen, which is not empty and
    passed every check the last time.
  - ⚠️ Transcribed from the sibling project in this ecosystem along with its hardest-won
    lesson: **`msstore` exits 0 even when a publication is refused.** It reports success at
    the envelope level and puts the real failure in an `Errors` array inside the JSON, so a
    naive step goes green having published nothing, which is what happened there for months
    before anyone noticed. Every call's JSON is parsed and its `Errors` array inspected, and
    `submission status` is asked first because a submission already in flight fails both
    update and publish with two obscure errors instead of one clear one. `submission get`
    returns the **draft**, not what is live; only `status` and `poll` describe the real
    state. The draft is fetched and only its package URL changed rather than rebuilt,
    because Microsoft expects back every field it sent.
  - Written down so nobody diagnoses a fault that is not one: `submission publish`
    *submits*, and Microsoft then runs certification, which is far slower than every other
    channel. At any moment the Store legitimately serves an older version than winget.

### Changed

- **The winget workflow is disabled until the package exists upstream**, and now refuses
  rather than failing obscurely. It can only ever *update* a package that is already in
  `microsoft/winget-pkgs`; until pull request #430831 is merged there is nothing to update,
  and `wingetcreate update` fails with a "package not found" message that reads like a typo
  in the identifier rather than like a missing prerequisite.
  - The preflight queries the upstream manifest path and names the prerequisite if it is
    absent. **Proved in both directions before being trusted**, inside our own publisher
    folder: `Breizhzion/JustMakeQ` answers 200 and would let the job proceed,
    `Breizhzion/NoiseCrypt` answers 404 and stops it. A check that has only ever been
    observed refusing has not been shown to be capable of agreeing.
  - Also disabled through `gh workflow disable`, which is tidier and deliberately not the
    only measure: that state lives on GitHub rather than in the repository, so a clone does
    not carry it, exactly like `core.hooksPath`. Re-enable with
    `gh workflow enable publish-winget.yml` once the package is upstream.

### Fixed

- `.gitattributes` now names `.ico`, `.syso` and `.exe` as binary. `* text=auto` already
  guesses correctly on them, but the cost of saying it is one line and the failure it
  prevents is a checkout quietly rewriting bytes inside a compiled resource, producing an
  executable with a corrupt icon and no error anywhere.

## [0.3.0] - 2026-09-07

### Added

- **A winget publishing workflow**, `Breizhzion.NoiseCrypt`, on **manual trigger only**.
  Publishing opens a pull request against `microsoft/winget-pkgs`, a busy third-party
  repository reviewed by external maintainers, so it must not fire on every tag and least
  of all during a run of test builds.
  - No chained opt-in variable, deliberately. The mechanism used previously in this
    ecosystem (a repository variable set true, consumed, reset false) rested on a token
    that answered 401 **without failing the step**, so the variable stayed stuck at true
    and everything published automatically: precisely what it existed to prevent. A
    workflow that only runs when you run it does not have that failure mode.
  - Both architectures are submitted, with the architecture **stated rather than
    detected**: winget's vocabulary is x64/x86/arm64 and these filenames say `amd64`,
    which it has no reason to recognise. Detection failing there produces no error, it
    produces a manifest with the wrong architecture on it.
  - The fork is resynchronised first, non-blocking: `painteau/winget-pkgs` falls behind
    upstream and `wingetcreate` then fails claiming the fork could not be synced.
  - Signing and publishing credentials are now configured on the repository. The winget
    token was **tested before being trusted** (200, scope `repo`, push access to the
    fork) rather than copied on the assumption that a stored secret is a working one,
    which is the same lesson as the paragraph above. The Azure signing secret was copied,
    never regenerated: resetting it would invalidate it for every other repository that
    shares the same service principal.
  - Still requires one manual `wingetcreate new` submission before `update` has anything
    to update, and no release carries an installer yet, so this workflow is written and
    unexercised.
  - The release workflow was **exercised before any tag**, by a manual run: `publish` is
    gated on `github.ref_type == 'tag'` so it skips, which makes a dispatch a real
    rehearsal of the build, the signing and both architectures while publishing nothing.
    It failed the first time, which is the point of rehearsing.
  - ⚠️ **And the reason it failed is worth writing down: `gh secret set NAME --body -` does
    not read standard input, it sets the secret to the literal string `-`.** All four
    secrets were a single hyphen. Azure answered `AADSTS900023`, "tenant identifier is
    neither a valid DNS name nor a valid external domain", which is exactly what a hyphen
    earns. What makes this one nasty is that GitHub masks secret values in logs, so the
    wrong value printed as `***`, indistinguishable from the right one, and the guard that
    decides whether to sign at all (`secrets.AZURE_CLIENT_SECRET != ''`) was perfectly
    happy: a hyphen is not empty. `gh secret set` reads stdin **only when `--body` is
    absent**.
  - Verified on the artefact a user would actually download, not just on the build log:
    signature `Valid`, signer `CN=Breizhzion, L=Villeurbanne`, issuer the Microsoft
    verified CS authority, timestamp present, then installed and uninstalled cleanly.
    Checking the status alone would not have caught a file signed by the wrong identity,
    because "Valid" does not say **who**.

- **A Windows installer**, built per architecture by the release workflow and signed with
  Azure Trusted Signing.
  - **Per-user, and it never asks for administrator.** Everything the program needs lives
    under the current user: associations in `HKCU\Software\Classes`, identities in the
    user's profile. Requesting elevation it would not use is a bad habit to encourage in
    a program whose whole subject is caution.
  - **It does not write the registry itself.** It calls `noisecrypt shell register` after
    copying files and `shell unregister` before removing them, so there is one
    description of what integration means and somebody using the bare binary gets it from
    the same code. The alternative, an installer script holding its own copy, drifts the
    first time an entry changes.
  - Optional `PATH` entry, added and removed in code rather than with a registry entry.
    ⚠️ The obvious `[Registry]` entry needs `uninsdeletevalue` to clean up after itself,
    and `uninsdeletevalue` deletes the **whole value**: uninstalling would wipe the user's
    entire `PATH`. Verified on the real machine instead of reasoned about: 39 entries
    before, 38 after, and the one removed was ours.
  - **Uninstalling deliberately leaves identities alone.** They are private keys;
    deleting them as a side effect of a routine action would destroy the only means of
    opening every container the user has been sent. Proved by planting one, installing,
    uninstalling, and comparing the hash. The first version of that check reported a pass
    against a directory that had never existed, which is not a pass, it is a vacuous test.
  - ⚠️ Trap hit again, having already been written down in this repository's own tests:
    the right-click key is literally named `*`, and PowerShell's registry provider treats
    it as a wildcard, so `Get-ItemProperty` reported the key missing while it was present.
    `-LiteralPath` is the difference between verifying an installation and inventing a bug.
  - The release workflow signs the **executables first and the installers after**: signing
    only the installer leaves the program it drops on disk unsigned, which is the file
    that actually runs. A verification step then reads the signatures back and fails the
    build if any is not `Valid`, because a signature that failed to attach is invisible,
    the file still exists and still runs and only a user's machine ever notices.
  - When no signing credentials are configured the job emits a loud warning and a note in
    the run summary rather than skipping quietly, for the same reason: an unsigned
    installer is indistinguishable from a signed one until somebody's machine refuses it.

- **A separate icon for `.ncry` files, and the file association that shows it.** The
  executable is a program you launch; a container is a document somebody handed you.
  Shipping one icon for both says those are the same kind of thing, and the container
  icon is the one that matters most: it appears in a download folder, next to files from
  every other application, and it has to say "sealed file" before anything else.
  - The document mark is a folded page carrying the macro-cell grid the codec actually
    draws. **Page in ink, cells in paper**, which is the inverse of real paper and is the
    right way round twice over: it matches the application tile so the two read as one
    product, and it is what survives an unknown background. The light-page version
    depended entirely on its keyline to exist against a light file manager; a dark page
    outlined in paper reads on light, grey and dark alike, which demotes the keyline from
    load-bearing to refinement.
  - Registered as `DefaultIcon` on the ProgID, at **index 1**. Distinct from the `Icon`
    values on the menu verbs, which only decorate the context menu: without
    `DefaultIcon` the files themselves stay blank pages however good those are.
  - ⚠️ Pointing it at index 0 fails **silently**: Windows renders the application tile
    and every container wears the program's face, with nothing anywhere reporting a
    problem. Pinned by a test, and the built executable was checked by extracting both
    icons and comparing them pixel for pixel against the generated references (exact
    match, against a distance of 149/255 to the wrong one). An earlier check used mean
    brightness to tell the two apart, which worked only while one mark was light: the
    inversion above would have made it agree with anything.

### Changed

- **Every icon size now comes from one drawing, reduced, instead of the drawing code
  re-running at each size.** The old way did not hold together: margins and cell sizes
  are integer fractions of the canvas, they round differently at each size, and the
  32-pixel icon came out with nine columns where the 48-pixel one had seven. Two pictures
  of the same thing that were not the same picture.
  - Drawn at 768 pixels, which every required size divides exactly (48, 32, 24, 16, 12,
    6, 3), so each reduction is a whole-number box average needing no resampling and no
    dependency. A size that did not divide it is rejected rather than silently rescaled.
  - The averaging is done on **premultiplied** values. Straight NRGBA averaging looks
    correct and is not: a transparent pixel still carries a colour, here black, so the
    page picked up a dark fringe along the folded corner. Invisible at 256, obvious at 24.
  - The honest cost: 16 pixels is softer than a version drawn natively at 16 would be.
    Coherence across sizes was worth more than crispness at the smallest one.
  - Two defects fixed while looking at it rather than at the code. The pattern started
    below the fold, which is the obvious way to avoid drawing on it and left the top
    third of the page empty, so cells that would touch the fold are now skipped
    individually. And a whole number of rows left a blank band a cell high across the
    foot of the page: the leftover is now split top and bottom, because an asymmetric gap
    inside a symmetric frame reads as a printing fault rather than as a margin.

- **An icon, and Windows metadata.** The executable had neither, so Explorer drew it as a
  generic console program and the context menu entries added above had nothing to show.
  - **The mark is drawn in code**, by `tools/icongen`, not in an editor. It is an N built
    out of macro cells with its diagonal in the interface's accent colour: the same grid
    the codec draws, so the logo is the product rather than a picture of it. It also means
    the mark regenerates at any size with no design tool, no asset pipeline and no
    `node_modules`, and `image/png` in the standard library writes the payloads.
  - Three variants were drawn and compared **at 16 pixels as well as 256**, because the
    places an icon matters most are a taskbar and a context menu. The literal frame, grid
    inside its black border and quiet zone, was the most faithful and collapsed into a
    white smudge at 16; the bare grid read as generic pixel art. The lettered one survives
    small and is recognisable as this product, so it won.
  - The `.syso` resources are **committed** rather than generated at build time, so
    `go build ./cmd/noisecrypt` stays the one command the README promises.
  - The version in that resource says `dev`, matching what a locally built binary reports,
    because a number frozen into a committed file would drift from the tags where the
    version actually lives. CI replaces it at release time.
  - ⚠️ **`FileVersion` and `ProductVersion` are mandatory in the string block.** Omitting
    them makes Windows discard the entire version resource in silence: no error, no
    warning, every field simply blank. Two wrong diagnoses came first, a zero version and
    a shell caching the metadata per path, and both were disproved before the real cause
    was found by diffing against the tool's own template.
  - ⚠️ And the check that nearly passed for the wrong reason:
    `ExtractAssociatedIcon` returns the **default Windows executable icon** when a file
    has none, so "an icon came back" proves nothing. The icon had to be extracted and
    looked at.

- **Right-click to encrypt, double-click to decrypt**, on Windows, plus a right-click on
  the background of a folder for **New NoiseCrypt identity**. Registered by
  `noisecrypt shell register`, removed by `shell unregister`, reported by `shell status`.
  - **The binary owns the registry entries, not an installer.** Every installer script in
    the world writes these keys itself, and would then hold a second copy of knowledge
    that lives in the program: the two drift the first time an entry changes. So the
    installer calls the command, and there is one description of what integration means.
    Someone who downloaded the bare binary gets the same feature with one command.
  - Everything lives under `HKCU\Software\Classes`, so **no administrator and no
    elevation**. Verified before relying on it: `.ncry` is unclaimed in all three places
    that would matter, so the classic registration is honoured. Since Windows 8 an
    extension already owned by an application is protected by a hash under
    `FileExts\<ext>\UserChoice` and a plain ProgID write is ignored, which is what stops
    programs stealing `.pdf` from each other. On this machine VLC owns `.mp4` that way.
  - `shell status` checks that the recorded program still exists, because that failure is
    silent everywhere else: the registry holds an absolute path, so moving the binary
    leaves menu entries that do nothing at all. The register command says so rather than
    letting it be discovered.
  - **A `-pause` flag, and no heuristic.** An Explorer-launched console closes the instant
    the program returns, so the result would be a flash of black. Two heuristics were
    tried and both were wrong: owning the console does tell an Explorer launch from a
    typed command, but `Start-Process -WindowStyle Hidden` also gives a program its own
    console, and adding "standard input is a terminal" does not help because a hidden
    console still reports one. Measured, and the result was a process waiting forever for
    a key nobody could press. **A pause that can hang a scheduled task is worse than a
    window that closes too fast**, so the registry entries simply ask for it.
  - Registry mechanics are tested against a scratch root rather than the real one. A test
    that rewrites the developer's actual file associations is a test somebody disables,
    and then the mechanics go untested.
  - One trap worth keeping: `*` is a literal key name in `Software\Classes\*\shell`, and a
    check written with a wildcard-aware helper reports that key missing when it is
    present. That is exactly how the first manual verification of this feature went.

### Fixed

- `pauseBeforeClosing` dereferenced `Stdin` without checking it, so an `Env` built without
  one panicked. The real binary always sets it, which is precisely why nothing but a test
  would have found it.

## [0.2.0] - 2026-09-06

Everything in this release exists because someone who had never used the tool sat down and
tried to. Their questions found six defects that were invisible from the inside, and the
interface, the documentation and two pieces of the codec are what came out of it.


### Added

- **A graphical interface**, `noisecrypt gui`, which opens a page in your browser and
  serves it from the binary itself. Encrypt, decrypt, carry a file as video, recover one
  from a video, and generate identities, without a command line.
  - **The estimate is a separate button, deliberately.** An encode runs for as long as
    the video is long, with no total to divide by and therefore no honest progress bar,
    so the interface offers to measure the cost before spending it. It measures rather
    than approximates: the container is really sealed, because the overhead depends on
    the mode, the KDF parameters and whether compression helped.
  - A wrong channel is the likeliest mistake this interface allows, and the decoder's own
    error ("no readable frames") does not point at it. The message now quotes both sets
    of dimensions, which is the evidence, and names the two things they can mean.
  - The unreadable-frame count is reported even on success. Redundancy absorbing damage
    silently is the system working, and also exactly what hides a channel getting worse.
  - Missing FFmpeg is reported once when the page loads, rather than by a button that
    fails after a file has been chosen and a passphrase typed.
  - Scratch files are created with `os.CreateTemp` and removed on every path out
    including the failures, with a test that fails if any survive. A handler that returns
    early leaves a copy of the user's video in the temporary directory, which is a
    confidentiality failure rather than untidiness.
  - **Served locally rather than drawn natively**, because every Go toolkit that opens a
    real window links C into the process holding the decrypted private key. A browser is
    C++ too, and far more of it, but it runs in its own process and never sees a key. The
    practical dividend is that the interface cross-compiles to the same six targets as
    the command line, with no C toolchain anywhere.
  - Bound to `127.0.0.1` on a port the operating system picks, never a fixed one, and
    never `:0`, which would put the interface on the network.
  - **Authenticated even though it is local**, because "only local" is not a boundary:
    any page you visit can send requests to `127.0.0.1`, and DNS rebinding can let it
    read the replies. Three checks, each closing something different: the `Host` header
    against rebinding, the `Origin` header against ordinary cross-site requests, and a
    per-run token compared in constant time. Nobody types the token; the binary opens the
    browser with it.
  - Nothing on the page is fetched from anywhere else. A web font would announce, to
    whoever serves it, that this tool is being used.
  - Honours `prefers-reduced-motion`, and every colour pair was measured rather than
    eyeballed: 6.39:1 at the lowest, against the 4.5:1 that WCAG 2.2 AA asks for.

- **The interface can open a protected identity**, which closes the loop the previous
  entry opened: `keygen` writes a locked key by default, and until now the page could not
  read one. The command line and the interface disagreed about what a key file is.
  - The passphrase field appears **only when the identity in front of it is actually
    locked**, rather than sitting there permanently. A box that is usually irrelevant is
    a box people fill in out of habit, and a habit of typing secrets into fields that did
    not need them is the habit worth not teaching.
  - It is disabled as well as hidden. A hidden field still submits, so swapping the
    identity after typing would have sent a passphrase belonging to the previous one.
  - It is offered on private identity fields only. A public identity is never locked, and
    a passphrase box under public data invites a secret where none belongs.
  - Setting a textarea from code fires no `input` event, so loading a key from a file had
    to ask for the check explicitly. Without that, a locked key arriving from a file
    looked unlocked and the field never appeared, which is the exact case it exists for.
  - **A CSS rule was making every hidden file picker visible.** `display: block` on file
    inputs beats the `hidden` attribute, which browsers implement in their own stylesheet,
    so each identity field showed two file choosers where it should show one button. Found
    by looking at the rendered page; no test would have caught it.
  - Five outcomes pinned: locked with no passphrase, with the wrong one, with the right
    one, and a plain identity with and without a stray passphrase.

- **A stored identity can be protected by a passphrase, and there is now a default place
  to keep it**, `~/.noisecrypt/identity`, the same path on all three platforms.
  - The order matters and is the whole design. SSH gets away with a well-known directory
    because `ssh-keygen` asks for a passphrase; a predictable location is a convenience
    when what is found there is locked and an invitation when it is not. So the lock came
    first: taking the directory without the passphrase would have been taking the half
    that costs and leaving the half that pays.
  - **Protected by default**, with `-no-passphrase` to decline, because a protection you
    have to remember to ask for is one most people will not have.
  - The locked form is not a new format. It is the container this tool already builds for
    everything else, holding the identity token as its payload, so the hardening, the
    AEAD and the header all come from code the rest of the program exercises constantly
    rather than from a second implementation written for keys alone.
  - `open` and `decode` consult the stored identity when none is named, which is the
    point of having a location at all.
  - **`0o600` was a lie on Windows**, and this is where that surfaced. The mode only
    controls the read-only attribute there; no access control entry is written, so a key
    file kept whatever it inherited. Measured on a real key before the change:
    `SYSTEM`, `Administrators` and the user, all `FullControl`. The code announced a
    protection it had not applied. Now an explicit owner-only ACL, named by SID rather
    than by `%USERNAME%`, which needs a shell to expand and got the first attempt
    rejected outright.
  - **Two different secrets get two different flags.** A container sealed to an identity
    needs no passphrase of its own while the identity file may well be locked under one,
    and sealing under a passphrase while signing with a locked identity needs both at
    once. One flag serving both would have worked until exactly that command and then
    offered the wrong secret to the wrong thing, so `-identity-passphrase-file` and
    `-identity-passphrase-env` stand beside the existing pair.
  - `keygen` takes those same passphrase sources rather than prompting on its own: a
    command only a human at a terminal can answer is one no script can use and no test
    can drive.
  - Plain identities still read, with or without a passphrase supplied. A tool that
    cannot read what it wrote last week is a tool that eats keys.

- **An identity could be saved to a file and not loaded from one.** The interface
  offered the save button added just above, then insisted you paste the key back by hand
  the next time: open the file, select all, copy. The command line has taken
  `-identity <file>` since the start, so the interface was the awkward one.
  - All eight identity fields now carry a **Load from a file** button, on both routes and
    on both halves of each.
  - Attached to fields **by what they are** rather than by a hand-written list of ids, so
    a field added later is covered without anyone remembering. A list would rot in
    silence, which is what the test pins.
  - The loaded value is trimmed, since the file this page writes ends with a newline and
    a textarea showing a stray blank line looks like a fault the reader goes hunting for.
  - No `accept` filter on the picker: nothing forces an identity to be named `.key`, and
    a filter that hides the file you are looking for is worse than none.
  - Proved end to end rather than by inspection: a container sealed on the command line
    to a generated identity was opened in the interface with that identity loaded from
    its file, without anything being pasted.

- **The page told you to save your private identity and gave you no way to save it.**
  It called losing it unrecoverable, in red, above the key, and then left select-all-and-
  copy by hand as the only route. An instruction an interface does not support is not an
  instruction, it is a reproach.
  - Every key now has a **Copy** button, and the two long ones a **Save to a file**
    button. Both confirm briefly, because a copy with no visible effect leaves you
    pressing the button again to be sure.
  - The saved file is the key and a newline, nothing else, byte for byte what
    `keygen -out` writes. Proved rather than assumed: a file in that exact shape was
    handed to `open -identity` on the real binary and recovered the payload. A header or
    a label for readability would have broken that silently.
  - Clipboard access works because a page served from `127.0.0.1` counts as a secure
    context, the same way https does, with a fallback for a browser that disagrees rather
    than a button that is silently inert.

- **The channel table was showing under every tab**, including "Identities", where it
  invited the reading that a channel is something to do with keys. It only ever concerned
  the dropdown in the video tab, and it now lives inside it: separated by a rule rather
  than boxed, since a box inside a box reads as a separate thing, which is what caused
  the confusion in the first place.

- **The tabs were named after the mechanism instead of the result**, and it misled the
  person who commissioned the tool, which settles the question. "Encrypt" and "Video" read
  as a choice between secure and not, when the video is encrypted by exactly the same
  code and differs only in the wrapper. Someone could reasonably conclude the video route
  skipped the encryption, which is the opposite of the truth.
  - Now "To a file", "From a file" and "To and from video", with one line under the tab
    bar saying that both routes encrypt identically and differ only in what you end up
    holding: a `.ncry`, instant, or an `.mp4`, slow and far larger and only worth it when
    the channel refuses everything else.
  - The line sits under the tab bar rather than inside a panel, because the question is
    about the choice between them and would be invisible from whichever one you are in.
  - Each step names its output too: "Encrypt a file into a .ncry container" rather than
    "Encrypt a file".

- **Double-clicking the binary now opens the interface.** It used to open a black
  console window, print the usage into it, and close before anyone could read a word,
  which is the least useful thing a program carrying a graphical interface could do with
  the most natural gesture there is.
  - Detected rather than guessed: Explorer creates a fresh console and attaches nobody
    else to it, so `GetConsoleProcessList` returns exactly one process. A shell that
    launches the binary is attached to the same console and the count is at least two, so
    typing `noisecrypt` still prints the usage as before.
  - Called through a lazy `kernel32` lookup, since `golang.org/x/sys/windows` does not
    export it and cgo would cost the six-target release matrix.
  - Windows only, and that is not an oversight: on Linux a binary is not something a file
    manager runs, and on macOS a double-click leaves a Terminal open with the output still
    in it, so the problem does not arise. Guessing there would open a browser for someone
    who wanted the usage.

- The help now names its one prerequisite: `encode`, `decode` and `simulate` shell out to
  FFmpeg and the other seven need nothing installed. A list of commands cannot show that,
  so a user met it as an error instead.

- The interface **shows its version**. It previously said "Local instance", which the
  reader already knew, and left someone reporting a problem unable to say which build
  they were looking at.

- The interface now **states what it cannot do** rather than letting a reader conclude
  those things do not exist: `simulate`, the Argon2id parameters, the encoder knobs, and
  reading a passphrase from a file or the environment.

- **Optional digital signatures**, so a container can prove who produced it rather than
  only that somebody knew the recipient's public key. `-sign` when encrypting, `-from`
  or `-require-signature` when decrypting.
  - Hybrid, on the same reasoning as the key exchange: Ed25519 **and** ML-DSA-65
    (FIPS 204), both produced and both required to verify. There is no mode that accepts
    one of the two.
  - **Optional means optional.** A signature that is present must verify, and a failure
    is fatal rather than a warning, because tolerating a broken one would make stripping
    a signature as effective as forging it. A signature that is absent is not an error;
    the tool says plainly that nothing proves the container's origin, and refusing that
    is the caller's decision through `-require-signature`.
  - The signature is made over the **plaintext**, so it travels inside the ciphertext
    and only the recipient learns who sent the container. Putting it outside would tell
    every observer, which contradicts the point of keeping metadata confidential.
  - What is signed includes **the recipient's fingerprint**, closing surreptitious
    forwarding: a recipient cannot re-encrypt a still-valid signed payload to a third
    party and have it verify there.

- Identities now carry four keys instead of two, because encryption keys cannot sign.
  A public identity goes from 1216 to 3200 bytes, so the pasted token grows from about
  1620 to 4288 characters. The private half stays at 160 bytes by storing seeds rather
  than expanded keys.

- **Test vectors in `docs/FORMAT.md`**, which the specification had promised would ship
  "with the first tagged release" and did not. A second implementation can now derive one
  reference identity from a published seed and check its length, its token length and its
  fingerprint against fixed values.
  - **No fixed ciphertext vector, deliberately.** Sealing is randomised, so pinning one
    would mean fixing the nonce prefix and the Argon2id salt, and a format that can be
    made deterministic on request invites an implementation that ships that way by
    accident. Nonce reuse under a stream cipher leaks the exclusive-or of two plaintexts,
    which is a poor trade for a static test file. The guarantee is stated in the
    checkable direction instead: a container from any conforming implementation must
    open.

### Changed

- The licence file is now `LICENSE.md`, matching the other public repositories in this
  family and the canonical `BZ-1.1.md` it is copied from. The text is Markdown, so a name
  without an extension made GitHub serve it as preformatted text with the `#` and `**`
  visible. The name has no bearing on licence detection: GitHub reports BZ-1.1 as "Other"
  either way, since it is not an SPDX-listed licence.

- A profile now reports **what it was measured against** rather than a yes-or-no
  `Verified` flag. Three states: `platform` (a container went up to a real service and
  came back through its rendition ladder), `local` (a real encoder, no platform), and
  `unmeasured`, each with a one-line note behind it.
  - The boolean was understating `archive`. It counted platform round trips only, so
    `archive` read as false, and false next to two profiles reading true says "not tested
    yet". The truth is that `archive` targets channels nobody re-encodes, so it has no
    platform to be carried across, and it *was* measured, locally, up to CRF 23. Two
    states cannot hold three situations: "measured elsewhere" and "not measured" were
    collapsed into the same value, which is precisely the kind of claim this package
    exists to avoid making.

- Minimum Go raised to **1.26.6**. Adding an HTTP server made fifteen standard library
  vulnerabilities *reachable* that had never been reachable before: `net/http.Server`
  pulls a large part of the standard library into the call graph, so govulncheck stopped
  discounting them. Nothing in this repository's own code changed for the worse, and the
  finding was real anyway, which is the scanner earning its place.
  - Recorded because the first attempt got it wrong in an instructive way. The report
    lists a `Fixed in:` version per vulnerability, and the fix is the **maximum** across
    all of them, not the first one you read: a bump to 1.26.1 cleared four of the fifteen
    and the build stayed red. A scanner that reports per-finding requirements needs its
    output aggregated before it is acted on.

### Fixed

- **The three unreadable frames the `social` profile lost on every encode are gone**, and
  the cause was not damage. They failed before any channel was involved: the codec could
  not read a frame it had drawn itself a moment earlier.
  - The clue that made this worth chasing rather than accepting: `social-hd` lost none,
    on the same codec with the same parity, differing only in cell size.
  - The cause is statistical, not geometric. `findEdge` walks quiet zone, then border,
    then stops at the first *mixed* line, and it used to give up the moment it met a line
    more than 70% bright while inside the border. But a first line of data can be almost
    all one level by luck, and "mostly" is a fixed threshold applied to a line one cell
    wide, so its spread depends on how many cells are stacked in it. `social` stacks 62
    cells per column: 44 or more bright out of 62 sits 3.3 standard deviations out, one
    line in two thousand, four edges per frame. `social-hd` stacks 124 and puts the same
    event 4.5 standard deviations out, one in 250,000 — which is exactly why it never
    lost a frame where `social` always lost about three.
  - A uniformly bright first line is now held as a candidate and accepted once mixed
    content confirms it, rather than treated as proof that the border enclosed nothing.
    The guard it provided is kept and tested: brightness running to the far edge, and the
    border-gap-border shape, both still fail.
  - Verified on a real re-encode round trip and not only in memory: 0 of 32 frames
    unreadable at 1920p and at 426p, CRF 26 and 34.

- **`social` was losing seven frames per encode on a channel that loses nothing**, and
  nobody knew because the figure that would have shown it did not exist an hour earlier.
  The new loss counter reported it on its first real use, on a 1344-frame video that had
  never been near a platform.
  - The cause was found by an experiment rather than an argument: decode the same frames
    twice, once letting the geometry find the data area and once handing it the exact
    rectangle that was rendered. Seven discarded became zero, which makes location the
    cause rather than a correlate.
  - Dumping the row statistics of an offending frame settled what two rounds of
    reasoning had got wrong in two different ways. The border reads at **0.97 dark** and
    an unlucky first line of data at **0.75**, and the threshold that separates border
    from data is 0.70, so that line is absorbed into the border and the rectangle ends up
    exactly one cell short on one edge.
  - **Not fixed by moving the threshold.** The two are separable on a frame straight out
    of `Render` and a platform's blur closes the gap; the threshold is low precisely to
    survive the platform. Bounding the dark run by the observed quiet run fails the same
    way, on cropped input.
  - Fixed one level up, where the information exists. Cells are square in a rendered
    frame and a channel only rescales, crops and letterboxes, so a correct rectangle
    measures the same cell size across its width as across its height, and one swallowed
    line breaks that by exactly one cell. `codec.Decoder` knows cols and rows, so it
    offers the two corrected rectangles as **second readings** and lets the CRC pick —
    the arbiter this codec already trusts everywhere else, rather than a new constant.
  - Second readings are flagged, so a guess that does not pay off is not counted as a
    lost frame. A loss counter that moves for reasons unrelated to the channel is worse
    than no counter.
  - Measured end to end on the same video file: **7 discarded before, 0 after**, and both
    profiles still recover the payload byte for byte. Re-verified against real re-encodes
    at 1920p, 854p and 426p, CRF 26 through 42: 0 unreadable everywhere.

- The diagnostics added alongside the fix above **broke the build before they proved
  anything**: two heavyweight tests in one package pushed it past the Windows runner's ten
  minute budget, at 47 seconds locally. Local timings are not CI timings.
  - One was removed outright, being strictly superseded by the other. The survivor now
    uses a small payload and tries seeded payloads until one actually contains the event,
    rather than a large payload that contains it by volume. **Shrinking a random payload
    is how a test quietly stops testing**, so the seed is fixed and the test skips loudly
    if no payload contains the case.
  - Its `social-hd` subtest was dropped: the same event is 4.5 standard deviations out
    there instead of 3.3, so it skipped every single time. A permanent skip costs CI time
    and teaches nothing.
  - Also fixed a measurement bug in the diagnostic itself: `image.Rect` canonicalises its
    arguments, so building a delta with it silently reorders the values and reports the
    wrong edge. It had me describing the defect on the top edge when it was the bottom.

- **The frame-loss figure was quietly optimistic, and it is the one figure meant to
  reveal a channel getting worse.** Two different losses exist and only one was counted:
  frames the geometry could not *locate*, and frames it located and sampled whose shard
  then failed its CRC under every erasure combination the parity allowed. The second were
  dropped at `if !ok { continue }` and counted nowhere, so a video that had genuinely lost
  frames could be reported as losing none, in the command line and in the interface alike.
  - `fec.Stats` now separates `Unparseable`, `Unrepairable` and `OutOfRange`, and both
    surfaces report the total. `Decode` keeps its signature; `DecodeStats` is the new
    entry point, so nothing had to be touched to gain the counter.
  - This corrects a claim made a few entries above, on the interface's unreadable-frame
    count: a mislocated frame does **not** make the error-correcting layer spend parity on
    noise. The per-frame CRC already turns it into an erasure, which is the cheap kind of
    loss. What was actually broken was the reporting, not the correction.

- **`-help` did not work.** Help answered to `-h`, `--help` and `help`, and not to
  `-help`, which is the spelling Go's own flag package prints and therefore the one a Go
  user tries first: it exited 2 on "unknown command". Neither did `-version`, `--version`
  or `-v`. All of them now do. A help flag that has to be guessed correctly is not help.

- **The interface could report a signature but never demand one**, which made it strictly
  weaker than the command line rather than merely smaller. It said who signed a container,
  or that nobody had, and handed the contents over either way, so removing a signature
  worked as well as forging one. Both decrypt forms now carry `requireSignature` and
  `from`, with the five outcomes pinned by tests, including a valid signature by the
  wrong person, which a check on "is it signed" alone waves through.

- **The tab list claimed a keyboard behaviour it did not have.** `role="tab"` tells a
  screen reader the arrow keys move between tabs and that one stop holds them all in the
  page's tab order. Neither was true: four separate stops, arrows inert. Plain buttons
  with no role would have been *more* usable than the pattern half-applied. Now a roving
  tabindex with arrows, Home and End, per the ARIA authoring practices.

- **Steps were spans, so the page had one heading.** No navigation by structure, and the
  video panel holds two sections that had no heading at all.

- **Buttons were styled by their HTML type**, which worked until a form had two of them.
  `button[type="submit"]` outranked `.row button` on specificity and `.action` did not,
  so the two sat at different heights, and the outlined style made the *measuring* button
  look heavier than the *acting* one. Importance is not something an attribute knows:
  buttons now declare it, one filled primary per form.

- **Horizontal scrolling at 320 CSS pixels**, WCAG 1.4.10, caused by the five column
  profiles table. Squeezing it would destroy the comparison it exists for, and the
  criterion exempts content that needs two dimensions, so it scrolls in its own region
  instead. That region is focusable, which is the part usually forgotten: a scroll
  container nobody can focus is one nobody can scroll without a mouse.

- The compression checkbox was 13 px, under the 24 px floor of WCAG 2.2 AA 2.5.8.

- **A tab was being eaten at narrow widths, silently.** The bar was four items across
  inside `overflow: hidden`, which was there so the corner radius would cut the buttons,
  and flex items refuse to shrink below their own text: at 320 CSS pixels the row
  measured 316 px inside a 273 px box and the last tab was clipped away with nothing on
  screen to say so. It now wraps two by two, stated in a breakpoint rather than left to
  emerge from the available width, which had produced a three-plus-one at 480 px with the
  fourth tab stretched alone across its own row. Sideways scrolling was rejected: it
  hides content behind a gesture instead of behind a clip.

- The header committed to two columns at every width, leaving 16 px between the tagline
  and the readout on a phone. It stacks below 34rem.

- **The body copy was set in absolute pixels** while everything around it was in rem, so
  browser zoom scaled the whole interface and left the reading size behind, and a reader
  who raises their default font size instead of zooming got nothing. Found by verifying
  that a zoom test had actually zoomed, rather than trusting that it had.

- Verified by driving a browser at 320, 360, 480, 544, 560, 768 and 1280, and again at
  200 percent text zoom, rather than by reading the stylesheet.

- New `markup_test.go`: labels, tab and panel wiring, headings, keyboard handling and
  button roles, each proved red against the real defect before being kept. One of those
  proofs failed and improved the test: prefixing `ArrowRight` to `XArrowRight` did not
  turn it red, because a substring check accepts that.

- `PublicIdentity.Short`, a grouped 64-bit fingerprint, used wherever a human needs to
  see which identity is involved.

- **The signature did not cover the signer's own encryption keys.** Found by flipping
  every bit of a signed payload rather than by reading the code: byte 53 could be
  changed with the signature still verifying. A signed payload embeds the signer's
  identity, which holds four keys, and only the signing pair takes part in verification,
  so the encryption keys inside it were covered by nothing. An attacker could swap them,
  keep the signature valid, and a recipient composing a reply from that identity would
  encrypt it to the attacker. The signed message now includes the signer's whole
  identity.

- Printing the full 4288 character identity token on every successful decode buried the
  rest of the output. It reports a short fingerprint now.

### Security

- `govulncheck` reports GO-2026-5932 in a module we require: `golang.org/x/crypto/openpgp`
  is unmaintained and unsafe by design. It is **not imported** here, it has no fixed
  version and never will, since the advisory's remedy is to stop using the package.
  Recorded as an accepted risk so a future audit does not re-open it.

### Known limitations

- **A first line of data that happens to be almost all *dark* is still absorbed into the
  border**, and this one produces no error at all. The located rectangle is one cell
  short, the frame yields bytes rather than a gap, and the error-correcting layer spends
  parity on noise where it could have skipped an erasure. Found by a diagnostic that
  compared the located rectangle against the rendered one instead of only counting
  failures, which is the part that had never been looked at.
  - Cost measured rather than guessed: roughly one frame in a few hundred, worth about
    0.4% raw byte errors on a profile that tolerates 2.77%.
  - **Not fixed here, deliberately.** The obvious fix is a thickness ratio, since `Render`
    puts the border at exactly `margin/2`, the same thickness as the quiet zone outside
    it. It works on a frame straight out of `Render` and breaks the case this layer exists
    for: a platform that crops into the quiet zone leaves three lines of quiet against
    fifteen of legitimate border, and the ratio then fires on every frame and returns a
    position that is wrong by design. Trading a once-in-a-few-hundred fluke for a
    systematic failure on cropped input is a bad trade.
  - The fix that would hold is one level up and is not a ratio. The rendered data area has
    a known aspect ratio of cols to rows, a uniform resize preserves it, and swallowing
    one line deviates from it by 1/rows, about 1.6% on `social`. `Locate` cannot check
    that because it is handed only an image, but `Sample` already receives cols and rows,
    so the check belongs there, acting on a measurable inconsistency rather than a guess
    about thickness.
  - Kept as a skipped test carrying the whole diagnosis, so it stays findable rather than
    becoming folklore.

### Measured

- **There is no third, denser social profile**, and that is now a result rather than an
  omission. `social`'s own notes asked for one after it survived far more than it was
  designed for; `social-hd` was that answer, and the search for a further one stopped on
  evidence.
  - Only three things trade for payload, and two are already at their limit. **Amplitude
    collapses**: four levels instead of two failed at 1920p CRF 42 and at nearly every
    rendition below, because amplitude detail is exactly what a compressor removes first.
    **Cell size has a floor near three pixels after the worst downscale**: ten-pixel
    cells died at 426p and below, where they land at 2.2 px, while fifteen land at 3.3 px
    and survive.
  - The third is parity, and it is the one worth reading twice. A local re-encode sweep
    says halving the budget is free: same qualities decode, same ones fail, cliff at
    CRF 34 either way, a third more payload. **It is not free.** A local x264 re-encode
    fails off a cliff, so it never produces the partial damage parity exists for. Priced
    against raw byte error rate instead, the same cut takes tolerance from **2.77% to
    0.68%** — a third more payload for a quarter of the margin.
  - New test `fec.TestParityBuysErrorTolerance` measures the whole range and fails if
    less parity ever stops meaning less tolerance, which would mean the profiles are
    tuned against a knob that does nothing.
  - Worth carrying beyond this repository: **a bench whose failure mode is
    all-or-nothing cannot price redundancy**, because redundancy only pays in the regime
    that bench skips over.

## [0.1.0] - 2026-09-05

First tagged release. The pipeline works end to end and both platform profiles have been
through a real YouTube round trip.

### Added

- Initial project skeleton: Go module, changelog guard hook and workflow, BZ-1.1 licence.
- `internal/crypt`: post-quantum ready encryption layer.
  - Passphrase mode using Argon2id with tunable, header-recorded parameters.
  - Recipient mode using a hybrid X25519 + ML-KEM-768 KEM, both shared secrets
    bound into a single HKDF transcript so the result stays secure as long as
    either primitive holds.
  - STREAM chunked AEAD (XChaCha20-Poly1305) so a lost chunk does not destroy the
    whole message, with chunk index and final-chunk flag bound as associated data
    to prevent truncation, reordering and chunk-splicing.
- `internal/container`: `NCRY1` container. File metadata (name, size, modification
  time) travels inside the encrypted payload; only the parameters the decoder
  physically needs to bootstrap stay in clear.
- `internal/fec`: erasure coding across frames with soft-confidence erasure
  marking, replacing hard-threshold block codes.
- `internal/modem`: macro-cell modulation with soft demodulation, so per-cell
  confidence reaches the decoder instead of being thrown away by a fixed threshold.
- `internal/profile`: two channel profiles selectable on the command line.
  `archive` maximises density for channels we control, `social` maximises
  survivability through platform re-encoding.
- Command line interface: `keygen`, `seal`, `open`, `estimate`, `profiles`, `version`.
  No interactive-only mode, so the tool can be scripted, scheduled and tested.
  Passphrases are read without echo, or from a file, standard input or an environment
  variable. There is deliberately no `--passphrase` flag.
- Continuous integration on Linux, macOS and Windows, plus a cross-compile matrix for
  six targets, all with CGO disabled.
- Security scanning: govulncheck for dependency CVEs against the Go vulnerability
  database, Trivy for the manifest and configuration view, Gitleaks over the full
  history, and CodeQL over our own code. All four also run weekly, because a CVE is
  rarely published on the day of the commit that introduces the dependency.
- Release workflow producing signed-checksum binaries for linux, darwin and windows
  on amd64 and arm64, triggered by a version tag or a manual run, never by a branch
  push. The version is resolved from the git tag and injected at link time, and the
  workflow fails if the built binary does not report it.
- `docs/FORMAT.md`, a normative specification of the container format, including the
  obligations a reader must meet to be safe.

- `internal/modem`: modulation with soft demodulation. Every cell comes back with a
  confidence, the distance from the nearest decision boundary, instead of being
  flattened to a bit by a fixed threshold. Per-frame amplitude calibration recovers
  the crushed black and white levels a video round trip leaves behind.
- `internal/fec`: two-layer erasure coding. An intra-frame code repairs cells so a
  lightly damaged frame still yields a correct shard, and an inter-frame code repairs
  whole dropped frames. Sub-shards are erased in confidence order and validated by
  CRC, never by confidence alone. Frames may arrive out of order, duplicated or
  missing, which is what rate conversion actually does to them.
- `fec.NewLayout` derives the intra-frame granularity rather than taking it as a
  constant, and `Layout.Overhead` derives the redundancy from the layout, so an
  advertised figure cannot drift away from what the code costs.

- `internal/geometry`: frame drawing and registration. A white quiet zone with a
  black border inside it, located by four edge scans, rather than fiducials and a
  homography: a re-encoding pipeline only ever scales, crops and letterboxes, all
  axis-aligned, so solving for eight degrees of freedom when the channel uses four
  is more variance for nothing. Amplitude calibration comes from robust percentiles
  of the cells themselves and costs no frame real estate.
- `internal/video`: FFmpeg plumbing over a raw greyscale pipe, with no temporary PNG
  directory. Frame dimensions are probed on read rather than assumed, because a video
  that has been through a platform comes back at whatever size the platform chose.
- `internal/codec`: the four layers joined into one pipeline, streaming on the encode
  side so a 1 600-frame encode does not hold three gigabytes of images.
- `modem.Whiten`: energy dispersal before modulation. Without it a frame whose bytes
  begin with zeros draws solid black rows that the registration border cannot be told
  apart from, which is not hypothetical: the frame header starts with a version byte
  and a block index of zero, so the first frame of every encode located two rows short.
- Commands `encode`, `decode` and `simulate`. `simulate` re-encodes a produced video
  at a range of qualities and reports which ones still decode, which is what turns the
  profile table from folklore into measurement.
- CI installs FFmpeg on Linux and Windows and sets `NOISECRYPT_REQUIRE_FFMPEG`, so a
  broken install fails the job instead of silently skipping every video test.

- **`social-hd`, a third channel profile, verified against YouTube.** 15 pixel cells
  instead of 30, carrying 567 payload bytes per frame against 123, so 40 MiB becomes
  **41 minutes of video instead of 3 hours 9**.
  - **Platform round trip, 2026-09-05**: a 46 second Short carrying 750 KiB, every
    rendition pulled back and decoded. **All ten recovered the payload byte for byte**,
    1080x1920 down to 144x256 across H.264, VP9 and AV1, with **zero unreadable frames
    anywhere**.
  - Two results worth carrying forward. The simulation was **pessimistic** rather than
    optimistic, which is the safe direction to be wrong in: it predicted failure at 320p,
    and YouTube produces no 320p rendition, so the one geometry this profile dislikes
    never arises there. That weakness is real and is why `social` still exists.
  - And the three frames that were always unreadable under `social` are gone. They came
    from the border detector eating a mostly dark first row of data; halving the cell size
    doubles the cells per row and makes such a row far less likely. The faster profile is
    also the cleaner one, which confirms the earlier diagnosis of those three frames.
  - On YouTube specifically `social-hd` is therefore strictly better: same survival, four
    and a half times the payload, fewer lost frames. `social` remains the answer for a
    platform nobody has measured.
  - The floors were found first by simulation: 30 px holds to 256p, 20 px and 15 px to
    426p, 12 px and 10 px only to 640p.
- **`simulate` now downscales as well as re-compresses** (`-heights`), which closes a hole
  the command used to admit to in its own output: it tested what a platform does to
  quality and not what it does to resolution, and resolution is where the failures are.
  Validated by reproducing the real YouTube result locally.
  - This surfaced a genuinely odd behaviour worth knowing about. 15 px cells **fail** at
    320p and **succeed** at 256p: lower resolution, better outcome. At 320p a cell becomes
    2.5 pixels and straddles a boundary; at 256p it becomes exactly 2 and aligns. The rule
    that falls out is about pixels per cell rather than resolution: above roughly six a
    fractional boundary is absorbed, below about three it is fatal. The comment claiming
    divisibility was always load-bearing has been corrected; real renditions at 608x1080
    and 480x854 put cells on fractional boundaries and decoded perfectly.
- `simulate` takes geometry overrides (`-cell`, `-levels`, `-intra-parity`,
  `-inter-parity`) so a candidate can be measured before it is registered as a profile.
  Tuning a channel by editing a constant, rebuilding and eyeballing the result is how
  unverifiable magic numbers get into a codec; this makes measuring the cheap step and
  committing the consequence. Candidates report themselves as `-candidate` and unverified
  on every line.

### Changed

- Profiles no longer declare their own redundancy. `Redundancy` became a method that
  reads the real layout, and the published figures moved with it: the social profile
  costs 114 percent overhead, not the 40 percent previously advertised. The number
  was aspirational; this one is arithmetic.

- `golang.org/x/crypto` raised from v0.42.0 to v0.56.0, clearing four CVEs Trivy
  reported against `golang.org/x/crypto/ssh`. That package is not imported here, and
  govulncheck was green throughout, which is the expected disagreement between a
  call-graph scanner and a manifest scanner rather than a false alarm to suppress.

### Fixed

- **The intra-frame layout was discarding up to 48 percent of every frame.** Shards must
  all be the same size, so a layout can only address shardCount times shardSize bytes and
  loses the remainder. Choosing the shard count first, as "take 256, the finest
  granularity", maximises the count rather than the utilisation, and the two are not the
  same thing. Found while densifying the social profile: doubling the bits per cell gained
  fifteen percent of payload instead of doubling it, because the extra capacity landed in
  the discarded remainder. `NewLayout` now searches shard sizes and keeps the one that
  wastes least, preferring more shards on a tie. Waste across the four real candidate
  geometries went from 0, 232, 247 and 21 bytes to 0, 0, 0 and 1. Two tests pin both the
  utilisation and the symptom that exposed it.
  - The `social` profile is unaffected, so its verified status still holds. `archive`
    gains slightly: 26 393 payload bytes per frame at 17 percent overhead, up from
    26 108 at 18.

- Argon2id pass count is now bounded on parse. The memory ceiling alone did not close
  the denial of service: a header declaring sixteen million passes hangs a decoder
  just as effectively as one declaring four terabytes of memory. Found because it made
  the test suite take three minutes instead of half a second.

### Security

Findings from the first full audit (2026-09-05). Semgrep over 82 rules reported four
hits, all `math/rand` in test files where the determinism is deliberate; everything
below came from manual review, and all three were verified by experiment before being
called findings.

- **File names from a container could hit Windows device names and alternate data
  streams.** Sanitising covered path traversal but not Windows naming, and all three
  cases made the tool report a successful extraction while doing something else: a
  reserved name (`NUL`, `CON`, `COM1`, with any extension) wrote 33 bytes without error
  and left zero on disk; a colon (`report.txt:cache`) wrote the payload into a hidden
  stream that Explorer shows as an empty file; a trailing dot or space was stripped by
  the filesystem so the file did not have the announced name. Now rejected, on every
  platform, because the machine that seals is not the machine that opens.
- **No minimum passphrase length when sealing.** A one-character passphrase was accepted
  silently, which makes the Argon2id cost irrelevant: a work factor multiplies the price
  of searching a keyspace, it does not create one. A floor of 8 bytes now applies to
  sealing only, never to opening, so containers made elsewhere still open.
- **Silent integer truncation on command line flags.** `uint8(*kdfLanes)` wrapped, so
  `-kdf-lanes 260` became 4 and the container was sealed at a cost the user never asked
  for and could not notice, with the wrong value written permanently into the header.
  The conversion now refuses instead of truncating.

### Measured

- **Real platform round trip, 2026-09-05.** A 45 second Short carrying 160 KiB of
  incompressible payload was uploaded to YouTube unlisted, and every rendition YouTube
  produced was downloaded and decoded. All nine recovered the payload byte for byte:
  1080x1920 in H.264, VP9 and AV1, then 720x1280, 608x1080, 480x854, 360x640, 240x426
  and 144x256. The `social` profile is now marked `Verified`.
  - YouTube cost nothing: the three unreadable frames out of 1344 are the same three
    that failed locally before the upload, so they come from this codec's registration
    rather than from the platform.
  - The profile is heavily overbuilt. Designed for a scaling factor of 8/15, it
    survived 1/7.5, with cells reduced to four pixels and AV1 at a twentieth of the
    source bitrate. A much denser social profile is possible, on measurement.

- Soft demodulation, on the social geometry at a 1.75 percent raw byte error rate:
  30 of 32 frames repaired using confidence, 3 without it.
- Error envelope of the social geometry: 25 percent intra parity carries 123 payload
  bytes per frame at 114 percent overhead and survives up to 2.8 percent raw byte
  errors; 50 percent carries 81 bytes at 225 percent overhead and survives up to 4.3
  percent. Both figures come from a test that will fail if they regress.
- Real H.264, measured by `simulate` on this machine: the `social` profile decoded at
  every quality tested down to CRF 42; `archive` decoded at CRF 18 and 23 and failed
  at 28. Local re-encodes only, so a lower bound on what a platform does.
- Confidence ranks corruption about three and a half times better than chance and
  cannot detect it, which is why the CRC exists. The first version of that test
  demanded eighty percent detection and was simply wrong about what soft decisions
  can do.

### Documentation

- README rewritten for someone who has never heard of carrying data in video: what it
  does, why anyone would want it, and how the codec works explained through the picture
  it actually draws rather than through its internals. Leads with the YouTube result,
  keeps every honest limit (not steganography, no sender authentication, losing the key
  loses the data, using a platform as storage likely breaks its terms), and drops the
  comparisons to other tools, which said more about them than about this one.
- Fixed a contradiction the rewrite exposed: the profile section still claimed neither
  profile had been measured, four sections below the summary announcing that `social` had
  been verified against every YouTube rendition.
