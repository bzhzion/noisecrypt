package crypt

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"filippo.io/edwards25519"
)

// searchDeadline bounds a search made by a test. A broken walk never matches anything, so
// without a deadline it hangs the suite instead of failing it.
func searchDeadline(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// The whole feature rests on one claim: the first 42 characters of the token depend on
// the X25519 key alone. Checked on real identities rather than argued, at both levels,
// because a change of layout that put anything before X25519 would break it silently.
func TestFirst42CharactersAreTheX25519Key(t *testing.T) {
	for _, level := range []Level{Level5, Level3} {
		for range 20 {
			id, err := GenerateIdentityAt(level)
			if err != nil {
				t.Fatal(err)
			}
			body := strings.TrimPrefix(id.Public.String(), level.publicPrefix())
			alone := base64.RawURLEncoding.EncodeToString(id.Public.x25519.Bytes())
			if body[:MaxVanityLength] != alone[:MaxVanityLength] {
				t.Fatalf("%s: token %q does not start with the X25519 key %q", level, body[:50], alone)
			}
		}
	}
}

// The walk computes public keys by point additions; crypto/ecdh computes them by full
// scalar multiplication. They must agree on every step, including across a batch edge,
// or the search would hand out keys whose private half does not match.
func TestVanityWalkAgreesWithECDH(t *testing.T) {
	var start [x25519PrivateKeySize]byte
	if err := fillRandom(start[:]); err != nil {
		t.Fatal(err)
	}
	start[0] &= 248
	start[31] &= 127
	start[31] |= 64
	s, _ := new(edwards25519.Scalar).SetBytesWithClamping(start[:])
	p := new(edwards25519.Point).ScalarBaseMult(s)
	var eightBytes [32]byte
	eightBytes[0] = 8
	eight, _ := new(edwards25519.Scalar).SetCanonicalBytes(eightBytes[:])
	step := new(edwards25519.Point).ScalarBaseMult(eight)
	for k := uint64(0); k < 2*vanityBatch+3; k++ {
		if _, err := confirmX25519(start, k, p.BytesMontgomery()); err != nil {
			t.Fatalf("step %d: %v", k, err)
		}
		p.Add(p, step)
	}
	// And a wrong public key is refused, which is what makes the check worth having.
	if _, err := confirmX25519(start, 1, make([]byte, 32)); err == nil {
		t.Fatal("confirmX25519 accepted a public key that is not the scalar's")
	}
}

func TestAddStepsCarries(t *testing.T) {
	var start [x25519PrivateKeySize]byte
	for i := range 20 {
		start[i] = 0xff
	}
	start[0] = 0xf8
	got := addSteps(start, 1)
	for i := range 20 {
		if got[i] != 0 {
			t.Fatalf("byte %d is %#x after the carry, want 0", i, got[i])
		}
	}
	if got[20] != 1 {
		t.Fatalf("carry did not reach byte 20: %#x", got[20])
	}
	big := addSteps([x25519PrivateKeySize]byte{}, 1<<62)
	// 8 * 2^62 = 2^65: bit 1 of byte 8.
	if big[8] != 2 {
		t.Fatalf("8*2^62 lands in byte 8 as %#x, want 0x02", big[8])
	}
}

func TestVanityIdentityStartsWithThePrefixAndRoundTrips(t *testing.T) {
	for _, level := range []Level{Level5, Level3} {
		pattern, err := ParseVanityPattern("Bz", false)
		if err != nil {
			t.Fatal(err)
		}
		var tries atomic.Uint64
		id, err := GenerateVanityIdentity(searchDeadline(t), level, pattern, 0, &tries)
		if err != nil {
			t.Fatal(err)
		}
		token := id.Public.String()
		if !strings.HasPrefix(token, level.publicPrefix()+"Bz") {
			t.Fatalf("%s: token does not start with the prefix: %s", level, token[:40])
		}
		if id.Public.Level() != level {
			t.Fatalf("asked for %s, got %s", level, id.Public.Level())
		}
		if tries.Load() == 0 {
			t.Error("the try counter never moved")
		}

		// The private half must rebuild exactly the public half that was printed.
		back, err := ParsePrivateIdentity(id.String())
		if err != nil {
			t.Fatal(err)
		}
		if back.Public.String() != token {
			t.Fatalf("%s: the stored private identity does not give back the vanity public identity", level)
		}
		if _, err := ParsePublicIdentity(token); err != nil {
			t.Fatal(err)
		}
	}
}

func TestVanityIgnoreCase(t *testing.T) {
	pattern, err := ParseVanityPattern("Ab", true)
	if err != nil {
		t.Fatal(err)
	}
	if pattern.ExpectedTries() != 32*32 {
		t.Fatalf("two letters, case ignored: expected 1024 tries, got %v", pattern.ExpectedTries())
	}

	// Both cases must actually come out. A search that only ever returned the lower case
	// would pass a check on strings.ToLower and still be wrong. With one letter, twenty
	// draws all in the same case happen once in half a million runs.
	one, _ := ParseVanityPattern("a", true)
	seen := map[byte]bool{}
	for range 20 {
		id, err := GenerateVanityIdentity(searchDeadline(t), Level5, one, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		c := strings.TrimPrefix(id.Public.String(), publicIdentityPrefix5)[0]
		if c != 'a' && c != 'A' {
			t.Fatalf("token starts with %q, wanted a or A", c)
		}
		seen[c] = true
	}
	if !seen['a'] || !seen['A'] {
		t.Fatalf("twenty searches ignoring case gave only %v", seen)
	}
}

// The search draws X25519 keys only. The post-quantum keys must still be fresh for every
// identity, or two vanity identities would share an ML-KEM key.
func TestVanityIdentitiesShareNothingButThePrefix(t *testing.T) {
	pattern, _ := ParseVanityPattern("A", false)
	a, err := GenerateVanityIdentity(searchDeadline(t), Level5, pattern, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, err := GenerateVanityIdentity(searchDeadline(t), Level5, pattern, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(a.Public.kem.Bytes()) == string(b.Public.kem.Bytes()) {
		t.Fatal("two vanity identities share their ML-KEM key")
	}
	if string(a.Public.ed25519) == string(b.Public.ed25519) {
		t.Fatal("two vanity identities share their Ed25519 key")
	}
	if a.mldsaSeed == b.mldsaSeed {
		t.Fatal("two vanity identities share their ML-DSA seed")
	}
}

func TestVanityPatternRefusals(t *testing.T) {
	cases := map[string]string{
		"empty":            "",
		"plus":             "ab+c",
		"slash":            "a/b",
		"padding":          "ab=",
		"space":            "a b",
		"accent":           "é",
		"beyond X25519":    strings.Repeat("A", MaxVanityLength+1),
		"eight characters": "Breizhzi",
	}
	for name, text := range cases {
		if _, err := ParseVanityPattern(text, false); err == nil {
			t.Errorf("%s: %q was accepted", name, text)
		}
	}
	if _, err := ParseVanityPattern("Breizhzi", false); !errors.Is(err, ErrVanityTooHard) {
		t.Errorf("eight characters should be refused as too hard, got %v", err)
	}
	// Seven characters is 2^42 tries: the edge, still accepted.
	if _, err := ParseVanityPattern("Breizhz", false); err != nil {
		t.Errorf("seven characters refused: %v", err)
	}
	for _, ok := range []string{"a", "Z9", "-_", "Gwen"} {
		if _, err := ParseVanityPattern(ok, false); err != nil {
			t.Errorf("%q refused: %v", ok, err)
		}
	}
}

func TestVanitySearchStopsWithItsContext(t *testing.T) {
	pattern, err := ParseVanityPattern("Breizhz", false)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	id, err := GenerateVanityIdentity(ctx, Level5, pattern, 0, nil)
	if id != nil || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected the deadline to end the search, got %v, %v", id, err)
	}
	if time.Since(start) > 5*time.Second {
		t.Fatalf("the search took %s to notice its context", time.Since(start))
	}
}

// BenchmarkVanityTry measures one worker: the rate the estimate in keygen is based on.
func BenchmarkVanityTry(b *testing.B) {
	pattern, _ := ParseVanityPattern("Breizhz", false)
	var tries atomic.Uint64
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		_, _ = searchX25519(ctx, pattern, &tries)
		close(done)
	}()
	b.ResetTimer()
	for tries.Load() < uint64(b.N) {
		time.Sleep(time.Millisecond)
	}
	cancel()
	<-done
}
