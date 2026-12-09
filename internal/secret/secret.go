// Package secret encrypts the secrets that testgem stores in its database:
// the AI key and the GitHub token.
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
)

// Box encrypts and decrypts with AES-256-GCM.
type Box struct{ aead cipher.AEAD }

// Open makes the box. The key comes from the passphrase (the variable
// TESTGEM_SECRET_KEY). When the passphrase is empty, the key is a file in the
// data folder. testgem makes the file on first start. Keep it: without it,
// the stored secrets cannot be read.
func Open(passphrase, dataDir string) (*Box, error) {
	var key []byte
	if passphrase != "" {
		sum := sha256.Sum256([]byte(passphrase))
		key = sum[:]
	} else {
		path := filepath.Join(dataDir, "secret.key")
		raw, err := os.ReadFile(path)
		switch {
		case err == nil:
			// testgem makes the file with the mode 0600. A copy from a
			// backup can have a wider mode, which each account of the
			// machine can read.
			if st, err := os.Stat(path); err == nil && st.Mode().Perm()&0o077 != 0 {
				if err := os.Chmod(path, 0o600); err != nil {
					slog.Warn("other accounts of this machine can read the key file: testgem cannot change its mode", "file", path, "err", err)
				}
			}
			if key, err = base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw))); err != nil || len(key) != 32 {
				return nil, fmt.Errorf("the key file %s is not valid", path)
			}
		case errors.Is(err, os.ErrNotExist):
			key = make([]byte, 32)
			if _, err := rand.Read(key); err != nil {
				return nil, err
			}
			if err := os.MkdirAll(dataDir, 0o700); err != nil {
				return nil, err
			}
			if err := os.WriteFile(path, []byte(base64.StdEncoding.EncodeToString(key)+"\n"), 0o600); err != nil {
				return nil, err
			}
		default:
			return nil, err
		}
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead: aead}, nil
}

// Seal encrypts. An empty text stays empty.
func (b *Box) Seal(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(b.aead.Seal(nonce, nonce, []byte(plain), nil)), nil
}

// Unseal decrypts what Seal made.
func (b *Box) Unseal(sealed string) (string, error) {
	if sealed == "" {
		return "", nil
	}
	raw, err := base64.StdEncoding.DecodeString(sealed)
	if err != nil || len(raw) < b.aead.NonceSize() {
		return "", errors.New("the stored secret is damaged")
	}
	n := b.aead.NonceSize()
	plain, err := b.aead.Open(nil, raw[:n], raw[n:], nil)
	if err != nil {
		return "", errors.New("the stored secret cannot be read with this server key")
	}
	return string(plain), nil
}
