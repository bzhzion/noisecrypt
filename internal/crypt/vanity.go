package crypt

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"

	"filippo.io/edwards25519"
	"filippo.io/edwards25519/field"
)

// A vanity identity is an ordinary identity whose public token starts with a chosen
// text, right after its prefix: `noisecrypt-public-v2:Gwen…`.
//
// # Why only the X25519 key is searched
//
// The token is base64url over X25519, then ML-KEM, then Ed25519, then ML-DSA. The X25519
// key comes first and is 32 bytes, so the first 42 characters of the token (252 bits)
// depend on it alone. The search therefore draws X25519 keys only, and the three other
// keys are drawn once, after a match, exactly as GenerateIdentityAt draws them. Nothing
// about the post-quantum half is weakened or even touched by the search.
//
// # Why consecutive scalars are safe
//
// Each worker starts from 32 bytes of system randomness, clamped, and then adds 8 at each
// step (see searchX25519). The private key that comes out is still one uniformly random
// starting point plus a count nobody else knows; finding it from the public key is the
// same discrete logarithm problem as for any X25519 key.
//
// # What the prefix proves
//
// Nothing. Anyone can grind the same prefix for the same price. The fingerprint, which
// covers all four keys, is what two people compare; a vanity prefix only makes a token
// easy to tell apart from another one at a glance.

// MaxVanityLength is the longest prefix that depends on the X25519 key alone.
const MaxVanityLength = 42

// maxVanityTries refuses a search expected to outlive anyone waiting for it. 2^42 tries
// is weeks on a desktop; a pattern above it is a typo or a misunderstanding.
const maxVanityTries = 1 << 42

const base64URLAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"

// ErrVanityTooHard is returned for a pattern whose expected cost is out of reach.
var ErrVanityTooHard = errors.New("crypt: vanity prefix too long to find in reasonable time")

// VanityPattern is a validated prefix to search for.
type VanityPattern struct {
	text       string
	ignoreCase bool
}

// ParseVanityPattern validates a prefix. It must use the base64url alphabet, since the
// token can contain nothing else, and fit in the part of the token the X25519 key decides.
func ParseVanityPattern(text string, ignoreCase bool) (VanityPattern, error) {
	if text == "" {
		return VanityPattern{}, errors.New("crypt: empty vanity prefix")
	}
	if len(text) > MaxVanityLength {
		return VanityPattern{}, fmt.Errorf("crypt: vanity prefix is %d characters, at most %d are possible",
			len(text), MaxVanityLength)
	}
	for i, r := range text {
		if !strings.ContainsRune(base64URLAlphabet, r) {
			return VanityPattern{}, fmt.Errorf("crypt: %q at position %d cannot appear in a token "+
				"(only A-Z, a-z, 0-9, - and _ can)", r, i+1)
		}
	}
	p := VanityPattern{text: text, ignoreCase: ignoreCase}
	if ignoreCase {
		p.text = strings.ToLower(text)
	}
	if p.ExpectedTries() > maxVanityTries {
		return VanityPattern{}, fmt.Errorf("%w: about %.3g keys to try on average", ErrVanityTooHard, p.ExpectedTries())
	}
	return p, nil
}

// String is the prefix as it was asked for (lower-cased when case is ignored).
func (p VanityPattern) String() string { return p.text }

// ExpectedTries is the average number of keys to draw before a match: 64 per character,
// 32 per letter when case does not matter.
func (p VanityPattern) ExpectedTries() float64 {
	n := 1.0
	for _, r := range p.text {
		isLetter := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
		if p.ignoreCase && isLetter {
			n *= 32
		} else {
			n *= 64
		}
	}
	return n
}

// matches reports whether the base64url encoding of an X25519 public key starts with the
// pattern. enc holds the 43 characters of that encoding; only the first 42 agree with the
// full token, which is why the pattern is capped there.
func (p VanityPattern) matches(enc []byte) bool {
	for i := 0; i < len(p.text); i++ {
		c := enc[i]
		if p.ignoreCase && c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != p.text[i] {
			return false
		}
	}
	return true
}

// GenerateVanityIdentity searches for an identity at level whose public token starts with
// pattern, on workers goroutines (all processors when workers < 1). tries, when not nil,
// is incremented as keys are drawn, so a caller can show progress.
//
// It returns ctx.Err() when the context ends first.
func GenerateVanityIdentity(ctx context.Context, level Level, pattern VanityPattern, workers int,
	tries *atomic.Uint64) (*PrivateIdentity, error) {
	if !level.valid() {
		return nil, fmt.Errorf("crypt: cannot generate an identity at %s", level)
	}
	if pattern.text == "" {
		return nil, errors.New("crypt: vanity pattern not initialised, use ParseVanityPattern")
	}
	if workers < 1 {
		workers = runtime.NumCPU()
	}
	if tries == nil {
		tries = new(atomic.Uint64)
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		once  sync.Once
		found *ecdh.PrivateKey
		fail  error
		wg    sync.WaitGroup
	)
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			k, err := searchX25519(ctx, pattern, tries)
			if k == nil && err == nil {
				return
			}
			once.Do(func() { found, fail = k, err })
			cancel()
		}()
	}
	wg.Wait()

	if fail != nil {
		return nil, fail
	}
	if found == nil {
		return nil, context.Cause(ctx)
	}
	return generateIdentityWith(level, found)
}

// vanityBatch is how many candidates share one field inversion.
const vanityBatch = 256

// searchX25519 is one worker. It returns (nil, nil) when the context ends.
//
// A plain X25519 key generation is a full scalar multiplication, about 50 µs. The search
// walks instead: starting from P = [s]B on the Edwards form of the curve, each next
// candidate is P + [8]B, one point addition. The X25519 public key is the Montgomery u of
// that point, u = (Z+Y)/(Z-Y), and the division is shared by a whole batch (Montgomery's
// trick: one inversion for 256 candidates). The step is 8 so the scalar s + 8k stays
// clamped, which is what makes it a valid X25519 private key as it stands.
//
// None of this is trusted: the key that matches is rebuilt from its scalar by crypto/ecdh
// and must give the same public key, or the search fails loudly.
func searchX25519(ctx context.Context, pattern VanityPattern, tries *atomic.Uint64) (*ecdh.PrivateKey, error) {
	var start [x25519PrivateKeySize]byte
	if err := fillRandom(start[:]); err != nil {
		return nil, err
	}
	defer clear(start[:])
	start[0] &= 248
	start[31] &= 127
	start[31] |= 64

	s, err := new(edwards25519.Scalar).SetBytesWithClamping(start[:])
	if err != nil {
		return nil, fmt.Errorf("crypt: vanity start scalar: %w", err)
	}
	p := new(edwards25519.Point).ScalarBaseMult(s)
	var eightBytes [32]byte
	eightBytes[0] = 8
	eight, err := new(edwards25519.Scalar).SetCanonicalBytes(eightBytes[:])
	if err != nil {
		return nil, err
	}
	step := new(edwards25519.Point).ScalarBaseMult(eight)

	var (
		num, den, acc [vanityBatch]field.Element
		inv, u        field.Element
		enc           [43]byte
	)
	for k := uint64(0); ; k += vanityBatch {
		if ctx.Err() != nil {
			return nil, nil
		}
		for i := range vanityBatch {
			_, y, z, _ := p.ExtendedCoordinates()
			num[i].Add(z, y)
			den[i].Subtract(z, y)
			p.Add(p, step)
		}
		acc[0].Set(&den[0])
		for i := 1; i < vanityBatch; i++ {
			acc[i].Multiply(&acc[i-1], &den[i])
		}
		inv.Invert(&acc[vanityBatch-1])
		for i := vanityBatch - 1; i >= 0; i-- {
			// inv is 1/(den[0]..den[i]); times den[0]..den[i-1] it is 1/den[i].
			var one field.Element
			if i > 0 {
				one.Multiply(&inv, &acc[i-1])
				inv.Multiply(&inv, &den[i])
			} else {
				one.Set(&inv)
			}
			u.Multiply(&num[i], &one)
			base64.RawURLEncoding.Encode(enc[:], u.Bytes())
			if pattern.matches(enc[:]) {
				tries.Add(uint64(i) + 1)
				return confirmX25519(start, k+uint64(i), u.Bytes())
			}
		}
		tries.Add(vanityBatch)
	}
}

// confirmX25519 rebuilds the private key start + 8*steps with crypto/ecdh and checks that
// it gives the public key the walk found.
func confirmX25519(start [x25519PrivateKeySize]byte, steps uint64, want []byte) (*ecdh.PrivateKey, error) {
	scalar := addSteps(start, steps)
	defer clear(scalar[:])
	k, err := ecdh.X25519().NewPrivateKey(scalar[:])
	if err != nil {
		return nil, fmt.Errorf("crypt: vanity key: %w", err)
	}
	if !bytes.Equal(k.PublicKey().Bytes(), want) {
		return nil, errors.New("crypt: vanity search found a key that crypto/ecdh does not confirm")
	}
	return k, nil
}

// addSteps returns the little-endian scalar start + 8*steps. Carries beyond byte 31 are
// dropped; they cannot happen for any count a search reaches, and if one did, ecdh would
// clamp the result into another key and confirmX25519 would refuse it.
func addSteps(start [x25519PrivateKeySize]byte, steps uint64) [x25519PrivateKeySize]byte {
	out := start
	var carry uint64
	add := [2]uint64{steps << 3, steps >> 61}
	for i := range out {
		var b uint64
		if i < 16 {
			b = add[i/8] >> (8 * (i % 8)) & 0xff
		}
		sum := uint64(out[i]) + b + carry
		out[i] = byte(sum)
		carry = sum >> 8
	}
	return out
}

// VanitySeconds estimates the average search time at a measured rate, in seconds.
func VanitySeconds(pattern VanityPattern, keysPerSecond float64) float64 {
	if keysPerSecond <= 0 {
		return math.Inf(1)
	}
	return pattern.ExpectedTries() / keysPerSecond
}
