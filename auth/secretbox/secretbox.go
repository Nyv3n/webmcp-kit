package secretbox

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// KeySize is the size of the secret key in bytes.
const KeySize = 32

// Box seals small values with AES-256-GCM. The context string is the additional authenticated data,
// so a value sealed for one purpose cannot be opened for another. It protects values that leave the
// server (cookies) or rest in the database; it is no defence against someone holding the key file.
type Box struct {
	key  []byte
	aead cipher.AEAD
}

// New returns a box for a 32-byte key.
func New(key []byte) (*Box, error) {
	if len(key) != KeySize {
		return nil, fmt.Errorf("secretbox: key has %d bytes, want %d", len(key), KeySize)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{key: bytes.Clone(key), aead: aead}, nil
}

// OpenKeyFile reads the key at path: exactly 32 bytes, or 64 hexadecimal characters (a trailing newline
// is ignored). With create, a missing file is created with 32 random bytes and mode 0600; an existing
// file is never overwritten.
func OpenKeyFile(path string, create bool) (*Box, error) {
	key, err := os.ReadFile(path) //nolint:gosec // G304: the operator names the key file
	switch {
	case errors.Is(err, fs.ErrNotExist) && create:
		key = make([]byte, KeySize)
		if _, err := rand.Read(key); err != nil {
			return nil, err
		}
		if err := writeNew(path, key); err != nil {
			return nil, err
		}
	case err != nil:
		return nil, fmt.Errorf("secretbox: read key file %s: %w", path, err)
	}
	if len(key) != KeySize {
		trimmed := bytes.TrimRight(key, "\r\n")
		dec, derr := hex.DecodeString(string(trimmed))
		if derr != nil || len(dec) != KeySize {
			return nil, fmt.Errorf("secretbox: key file %s must hold exactly 32 bytes or 64 hex characters", path)
		}
		key = dec
	}
	return New(key)
}

func writeNew(path string, key []byte) error {
	// O_EXCL: never replace an existing key, which would make sealed values unreadable.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) //nolint:gosec // G304: operator-named path
	if err != nil {
		return fmt.Errorf("secretbox: create key file: %w", err)
	}
	if _, err := f.Write(key); err != nil {
		_ = f.Close()
		return fmt.Errorf("secretbox: write key file: %w", err)
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// Seal encrypts plaintext bound to context.
func (b *Box) Seal(plaintext []byte, context string) ([]byte, error) {
	n := b.aead.NonceSize()
	nonce := make([]byte, n, n+len(plaintext)+b.aead.Overhead())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return b.aead.Seal(nonce, nonce, plaintext, []byte(context)), nil
}

// Open decrypts a value sealed with the same context; tampered or foreign values fail.
func (b *Box) Open(sealed []byte, context string) ([]byte, error) {
	n := b.aead.NonceSize()
	if len(sealed) < n+b.aead.Overhead() {
		return nil, errors.New("secretbox: sealed value too short")
	}
	out, err := b.aead.Open(nil, sealed[:n], sealed[n:], []byte(context))
	if err != nil {
		return nil, errors.New("secretbox: cannot open sealed value")
	}
	return out, nil
}

// Derive returns a 32-byte sub-key for info (HKDF-SHA256 of the box key), e.g. the CSRF key for
// "webmcp-kit/csrf". The same key and info always give the same sub-key.
func (b *Box) Derive(info string) []byte {
	k, err := hkdf.Key(sha256.New, b.key, nil, info, KeySize)
	if err != nil {
		panic("secretbox: hkdf: " + err.Error()) // only for lengths HKDF cannot produce
	}
	return k
}
