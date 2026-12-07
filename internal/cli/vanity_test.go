package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bzhzion/noisecrypt/internal/crypt"
	"github.com/bzhzion/noisecrypt/internal/keystore"
)

// keygen -vanity end to end: the file written must hold the identity whose public token
// starts with the prefix, and stdout must carry nothing but the key with -stdout, so a
// redirect still captures exactly one identity.
func TestKeygenVanityWritesTheMatchingIdentity(t *testing.T) {
	env := newTestEnv("")
	keyFile := filepath.Join(t.TempDir(), "id.key")
	env.run(t, "keygen", "-vanity", "Bz", "-out", keyFile, "-no-passphrase")

	stored, err := os.ReadFile(keyFile)
	if err != nil {
		t.Fatal(err)
	}
	priv, err := crypt.ParsePrivateIdentity(string(stored))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(priv.Public.String(), "noisecrypt-public-v2:Bz") {
		t.Fatalf("stored identity does not start with the prefix: %.40s", priv.Public.String())
	}
	if !strings.Contains(env.stderr.String(), "not to trust") {
		t.Error("keygen -vanity did not warn that the prefix proves nothing")
	}

	out := newTestEnv("")
	out.run(t, "keygen", "-vanity", "c", "-vanity-ignore-case", "-stdout")
	lines := strings.Fields(out.stdout.String())
	if len(lines) != 1 {
		t.Fatalf("stdout carries %d fields, want the private identity alone", len(lines))
	}
	id, err := crypt.ParsePrivateIdentity(lines[0])
	if err != nil {
		t.Fatal(err)
	}
	if c := strings.TrimPrefix(id.Public.String(), "noisecrypt-public-v2:")[0]; c != 'c' && c != 'C' {
		t.Fatalf("token starts with %q, wanted c or C", c)
	}
}

func TestKeygenVanityRefusesImpossiblePrefixes(t *testing.T) {
	for _, bad := range []string{"a+b", "a/b", "Breizhzi"} {
		env := newTestEnv("")
		keyFile := filepath.Join(t.TempDir(), "id.key")
		env.runExpectingFailure(t, "keygen", "-vanity", bad, "-out", keyFile, "-no-passphrase")
		for _, p := range []string{keyFile, keystore.PublicPathFor(keyFile)} {
			if _, err := os.Stat(p); err == nil {
				t.Errorf("%q: a refused search still wrote %s", bad, p)
			}
		}
	}
}
