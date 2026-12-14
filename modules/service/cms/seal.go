package cms

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"strconv"
)

// Keys are an owner's sealing keys, oldest first, numbered from 1.
type Keys [][]byte

// At returns the key with a number. Zero means the first one.
func (k Keys) At(number int) ([]byte, error) {
	number = max(number, 1)
	if number > len(k) {
		return nil, fmt.Errorf("key %d is not held", number)
	}
	return k[number-1], nil
}

// DeriveKeys works out the first count keys of one collection of documents
// from the owner's seed. An app with keys of its own passes those instead.
func DeriveKeys(seed []byte, collection string, count int) Keys {
	keys := Keys{MAC(seed, "content key", collection)}
	for n := 2; n <= count; n++ {
		keys = append(
			keys, MAC(seed, "content key", collection, strconv.Itoa(n)),
		)
	}
	return keys
}

// MAC is HMAC-SHA256 over the parts, each ended by a zero byte so that parts
// cannot run into each other.
func MAC(key []byte, parts ...string) []byte {
	h := hmac.New(sha256.New, key)
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	return h.Sum(nil)
}

// Seal encrypts with AES-GCM. label ties the result to its place, so that one
// file cannot be passed off as another.
func Seal(key, plain []byte, label string) ([]byte, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("make a nonce: %w", err)
	}
	return gcm.Seal(nonce, nonce, plain, []byte(label)), nil
}

// Unseal opens what Seal made with the same key and label.
func Unseal(key, sealed []byte, label string) ([]byte, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	if len(sealed) < gcm.NonceSize() {
		return nil, errors.New("sealed data is too short")
	}
	return gcm.Open(
		nil, sealed[:gcm.NonceSize()], sealed[gcm.NonceSize():], []byte(label),
	)
}

func newGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("encryption key: %w", err)
	}
	return cipher.NewGCM(block)
}
