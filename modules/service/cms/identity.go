package cms

import (
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
)

// SeedSize is the length of the one secret an identity grows from.
const SeedSize = 32

// Identity is what a seed gives: a key to sign with and a key to receive with.
type Identity struct {
	sign ed25519.PrivateKey
	box  *ecdh.PrivateKey
}

// NewIdentity derives both keys from the seed.
func NewIdentity(seed []byte) (Identity, error) {
	if len(seed) != SeedSize {
		return Identity{}, fmt.Errorf("a seed has %d bytes", SeedSize)
	}
	box, err := ecdh.X25519().NewPrivateKey(MAC(seed, "box"))
	if err != nil {
		return Identity{}, err
	}
	return Identity{
		sign: ed25519.NewKeyFromSeed(MAC(seed, "sign")), box: box,
	}, nil
}

// Signer is the public signing key in hex.
func (i Identity) Signer() string {
	return hex.EncodeToString(
		i.sign.Public().(ed25519.PublicKey),
	)
}

// BoxKey is the public receiving key in hex.
func (i Identity) BoxKey() string {
	return hex.EncodeToString(
		i.box.PublicKey().Bytes(),
	)
}

// Sign signs a message.
func (i Identity) Sign(
	message []byte,
) []byte {
	return ed25519.Sign(i.sign, message)
}

// Verify checks a signature made by the holder of signer.
func Verify(signer, signature string, message []byte) bool {
	key, err1 := hex.DecodeString(signer)
	sig, err2 := hex.DecodeString(signature)
	return err1 == nil && err2 == nil && len(key) == ed25519.PublicKeySize &&
		ed25519.Verify(key, message, sig)
}

// LockTo encrypts a secret so that only the holder of boxKey opens it.
func LockTo(boxKey string, secret []byte) (string, error) {
	raw, err := hex.DecodeString(boxKey)
	if err != nil {
		return "", fmt.Errorf("receiving key: %w", err)
	}
	theirs, err := ecdh.X25519().NewPublicKey(raw)
	if err != nil {
		return "", fmt.Errorf("receiving key: %w", err)
	}
	once, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return "", err
	}
	shared, err := once.ECDH(theirs)
	if err != nil {
		return "", err
	}
	sealed, err := Seal(MAC(shared, "locked key"), secret, boxKey)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(append(once.PublicKey().Bytes(), sealed...)), nil
}

// Unlock opens a secret locked to this identity.
func (i Identity) Unlock(locked string) ([]byte, error) {
	raw, err := hex.DecodeString(locked)
	if err != nil || len(raw) < 32 {
		return nil, errors.New("not a locked key")
	}
	once, err := ecdh.X25519().NewPublicKey(raw[:32])
	if err != nil {
		return nil, err
	}
	shared, err := i.box.ECDH(once)
	if err != nil {
		return nil, err
	}
	return Unseal(MAC(shared, "locked key"), raw[32:], i.BoxKey())
}
