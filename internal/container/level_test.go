package container

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"os"
	"testing"

	"github.com/bzhzion/noisecrypt/internal/crypt"
)

// vectorIdentity3 is the published level 3 test identity (docs/FORMAT.md), the one
// testdata/v1-level3-signed.bin was sealed to and signed by.
func vectorIdentity3(t *testing.T) *crypt.PrivateIdentity {
	t.Helper()
	raw, err := hex.DecodeString("000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f" +
		"202122232425262728292a2b2c2d2e2f303132333435363738393a3b3c3d3e3f" +
		"404142434445464748494a4b4c4d4e4f505152535455565758595a5b5c5d5e5f" +
		"606162636465666768696a6b6c6d6e6f707172737475767778797a7b7c7d7e7f" +
		"808182838485868788898a8b8c8d8e8f909192939495969798999a9b9c9d9e9f")
	if err != nil {
		t.Fatal(err)
	}
	id, err := crypt.ParsePrivateIdentity("noisecrypt-secret-v1:" +
		base64.RawURLEncoding.EncodeToString(raw[:crypt.PrivateIdentitySize]))
	if err != nil {
		t.Fatalf("building the vector identity: %v", err)
	}
	return id
}

// TestV1FixtureStillOpens is the frozen-file guarantee. The fixture was produced by
// v0.7.2, before level 5 existed, by the code then on main: sealed to the level 3
// vector identity and signed by it. Every later build must open it and name its signer.
//
// It is the one test here that does not seal fresh material, on purpose: a fresh
// container only proves this build agrees with itself, not with files already in
// people's hands.
func TestV1FixtureStillOpens(t *testing.T) {
	sealed, err := os.ReadFile("testdata/v1-level3-signed.bin")
	if err != nil {
		t.Fatalf("reading the fixture: %v", err)
	}
	id := vectorIdentity3(t)

	payload, err := crypt.Open(sealed, crypt.OpenOptions{Identity: id})
	if err != nil {
		t.Fatalf("crypt.Open on a v0.7.2 container: %v", err)
	}
	opened, err := Open(payload, id.Public.Fingerprint())
	if err != nil {
		t.Fatalf("container.Open on a v0.7.2 payload: %v", err)
	}
	if want := "sealed by NoiseCrypt v0.7.2, before ML-KEM-1024"; string(opened.Data) != want {
		t.Fatalf("data is %q, expected %q", opened.Data, want)
	}
	if opened.Name != "fixture.txt" {
		t.Fatalf("name is %q", opened.Name)
	}
	if opened.Signer == nil || opened.Signer.Fingerprint() != id.Public.Fingerprint() {
		t.Fatal("the v0.7.2 signature was not reported as made by the vector identity")
	}
	if opened.Signer.Level() != crypt.Level3 {
		t.Fatalf("signer is %s", opened.Signer.Level())
	}
}

func TestSignatureFlagFollowsSignerLevel(t *testing.T) {
	old, err := crypt.GenerateIdentityAt(crypt.Level3)
	if err != nil {
		t.Fatalf("GenerateIdentityAt(3): %v", err)
	}
	cur := identity(t)
	fp := cur.Public.Fingerprint()

	for _, c := range []struct {
		signer *crypt.PrivateIdentity
		flag   byte
	}{
		{old, flagSigned},
		{cur, flagSignedLevel5},
	} {
		packed, err := PackWith(PackOptions{
			Metadata:  Metadata{Name: "n.txt"},
			Signer:    c.signer,
			Recipient: fp,
		}, []byte("body"))
		if err != nil {
			t.Fatalf("PackWith: %v", err)
		}
		if packed[6] != c.flag {
			t.Fatalf("%s signer set flags %#x, expected %#x", c.signer.Public.Level(), packed[6], c.flag)
		}
		got, err := Open(packed, fp)
		if err != nil {
			t.Fatalf("Open with a %s signer: %v", c.signer.Public.Level(), err)
		}
		if got.Signer == nil || got.Signer.Fingerprint() != c.signer.Public.Fingerprint() {
			t.Fatalf("%s signer not reported", c.signer.Public.Level())
		}

		// Relabelling the block as the other level must fail. The signature covers the
		// flags byte, so this is caught by verification as much as by the length.
		forged := bytes.Clone(packed)
		forged[6] = flagSigned ^ flagSignedLevel5 ^ c.flag
		if _, err := Open(forged, fp); err == nil {
			t.Fatalf("%s payload accepted relabelled as the other level", c.signer.Public.Level())
		}

		// Both flags at once is refused as malformed, before any signature work. Asserted
		// on the error kind: the signature would also reject this forgery, so a bare
		// "it failed" could not tell whether the check itself still exists.
		forged[6] = flagSigned | flagSignedLevel5
		if _, err := Open(forged, fp); !errors.Is(err, ErrMalformedPayload) {
			t.Fatalf("%s payload with both flags: expected ErrMalformedPayload, got %v", c.signer.Public.Level(), err)
		}
	}
}
