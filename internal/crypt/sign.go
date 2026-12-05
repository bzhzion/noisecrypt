package crypt

import (
	"crypto/ed25519"
	"errors"
	"fmt"

	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
	"github.com/cloudflare/circl/sign/mldsa/mldsa87"
)

// Signature block sizes: one Ed25519 signature followed by one ML-DSA signature, whose
// parameter set follows the level of the signer.
const (
	SignatureSizeLevel3 = ed25519.SignatureSize + mldsa65.SignatureSize
	SignatureSizeLevel5 = ed25519.SignatureSize + mldsa87.SignatureSize
)

// signContext is the domain separator. It goes in ML-DSA's context parameter and is
// prepended to what Ed25519 signs, so a signature made by this tool can never be
// mistaken for, or replayed as, a signature made by anything else using the same key.
//
// Each level has its own, so a signature can never be carried from one level to the
// other even by an implementation that gets the length checks wrong.
const (
	signContext  = "noisecrypt/v1 payload signature"
	signContext5 = "noisecrypt/v2 payload signature"
)

func (l Level) signContext() string {
	if l == Level3 {
		return signContext
	}
	return signContext5
}

var (
	// ErrBadSignature is returned when a signature is present and does not verify.
	ErrBadSignature = errors.New("crypt: signature does not verify")

	// ErrWrongSigner is returned when a container is signed by an identity other than
	// the one the caller required.
	ErrWrongSigner = errors.New("crypt: container is signed by a different identity")
)

// Sign produces a hybrid signature over payload, bound to a recipient.
//
// # Both signatures, always
//
// Ed25519 and ML-DSA are both applied and both must verify. The reasoning mirrors
// the key exchange: Ed25519 is old, well studied and falls to a quantum computer;
// ML-DSA resists quantum attack and is young enough that its security estimates still
// move. Requiring both means an attacker needs to break both.
//
// # Why the recipient is part of what gets signed
//
// Without it, this construction has a real hole known as surreptitious forwarding.
// Alice signs a message and encrypts it to Bob. Bob decrypts it, keeps the still-valid
// signed payload, and re-encrypts it to Charlie. Charlie sees a payload signed by
// Alice, addressed to him, and reasonably concludes Alice wrote to him. She never did.
//
// Binding the recipient's fingerprint into the signature closes it: Charlie's copy
// declares it was meant for Bob, and verification against Charlie's own identity fails.
//
// In passphrase mode there is no recipient to bind, and no recipient to redirect a
// container towards either, so the fingerprint is zero.
func Sign(payload []byte, recipient [FingerprintSize]byte, id *PrivateIdentity) ([]byte, error) {
	if id == nil {
		return nil, errors.New("crypt: signing needs a private identity")
	}

	level := id.Public.level
	ctx := level.signContext()
	msg := signedMessage(ctx, payload, recipient, id.Public.Bytes())

	out := make([]byte, ed25519.SignatureSize, level.SignatureSize())
	copy(out, ed25519.Sign(id.ed25519, msg))
	out = out[:level.SignatureSize()]
	sig := out[ed25519.SignatureSize:]

	// randomized: true asks for the hedged variant, which mixes fresh randomness into
	// the signature. The deterministic variant is also sound, but hedging is the
	// recommended default because it degrades more gracefully if the platform's
	// randomness is poor rather than catastrophically if a nonce ever repeats.
	var err error
	if level == Level3 {
		err = mldsa65.SignTo(id.mldsa65, msg, []byte(ctx), true, sig)
	} else {
		err = mldsa87.SignTo(id.mldsa87, msg, []byte(ctx), true, sig)
	}
	if err != nil {
		return nil, fmt.Errorf("crypt: ML-DSA signing: %w", err)
	}
	return out, nil
}

// Verify checks a hybrid signature against a claimed signer.
//
// It fails if either signature fails. There is deliberately no mode that accepts one
// out of two: a caller who would settle for the classical signature alone has thrown
// away the reason for having the other.
func Verify(payload []byte, recipient [FingerprintSize]byte, signer PublicIdentity, signature []byte) error {
	level := signer.level
	if !level.valid() {
		return fmt.Errorf("%w: signer identity is empty", ErrBadSignature)
	}
	if len(signature) != level.SignatureSize() {
		return fmt.Errorf("%w: signature block is %d bytes, expected %d for a %s signer",
			ErrBadSignature, len(signature), level.SignatureSize(), level)
	}

	ctx := level.signContext()
	msg := signedMessage(ctx, payload, recipient, signer.Bytes())

	if !ed25519.Verify(signer.ed25519, msg, signature[:ed25519.SignatureSize]) {
		return fmt.Errorf("%w: Ed25519 half", ErrBadSignature)
	}
	var ok bool
	if level == Level3 {
		ok = mldsa65.Verify(signer.mldsa65, msg, []byte(ctx), signature[ed25519.SignatureSize:])
	} else {
		ok = mldsa87.Verify(signer.mldsa87, msg, []byte(ctx), signature[ed25519.SignatureSize:])
	}
	if !ok {
		return fmt.Errorf("%w: ML-DSA half", ErrBadSignature)
	}
	return nil
}

// signedMessage builds the exact bytes both algorithms sign.
//
// The domain separator is included here as well as passed to ML-DSA as its context,
// because Ed25519 has no context parameter of its own and would otherwise sign a bare
// payload that another protocol using the same key could also have produced.
//
// # Why the signer's own key is in there
//
// This is not decoration, and it was added because a blunt bit-flipping test found the
// hole. A signed container carries the signer's public identity so the recipient knows
// who to check against, and that identity holds four keys: two for signing and two for
// encryption. Only the signing pair takes part in verification, so without self-binding
// the *encryption* keys inside the claimed identity were covered by nothing at all.
//
// An attacker could therefore swap them and keep the signature valid. The recipient
// would see "signed by Alice", correctly, next to encryption keys belonging to the
// attacker, and a reply composed from that identity would go to the attacker instead of
// to Alice. Binding the whole identity closes it: every byte of it is now signed.
func signedMessage(ctx string, payload []byte, recipient [FingerprintSize]byte, signer []byte) []byte {
	msg := make([]byte, 0, len(ctx)+len(signer)+FingerprintSize+len(payload))
	msg = append(msg, ctx...)
	msg = append(msg, signer...)
	msg = append(msg, recipient[:]...)
	msg = append(msg, payload...)
	return msg
}
