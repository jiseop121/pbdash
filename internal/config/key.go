package config

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

const superuserKeyEnv = "PBDASH_SUPERUSER_KEY_B64"

func (tx *Tx) loadKey(allowCreate bool) ([]byte, error) {
	if tx.key != nil {
		return tx.key, nil
	}
	if raw := strings.TrimSpace(os.Getenv(superuserKeyEnv)); raw != "" {
		key, err := decodeStoredKey(raw)
		if err != nil {
			return nil, fmt.Errorf("invalid %s: %w", superuserKeyEnv, err)
		}
		tx.key = key
		return key, nil
	}
	if err := tx.read(keyFile, nil); err != nil {
		return nil, err
	}
	if data := tx.original[keyFile]; data != nil {
		key, err := decodeStoredKey(string(data))
		if err != nil {
			return nil, fmt.Errorf("invalid superuser key file: %w", err)
		}
		tx.key = key
		return key, nil
	}
	if !allowCreate || tx.changes == nil {
		return nil, errors.New("missing superuser key")
	}
	key := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return nil, err
	}
	tx.changes[keyFile] = []byte(base64.StdEncoding.EncodeToString(key) + "\n")
	tx.key = key
	return key, nil
}

func decodeStoredKey(raw string) ([]byte, error) {
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("base64 decode failed: %w", err)
	}
	if len(key) != 32 {
		return nil, fmt.Errorf("invalid key length: %d", len(key))
	}
	return key, nil
}

func encryptPassword(key []byte, plain string) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	ciphertext := gcm.Seal(nil, nonce, []byte(plain), nil)
	blob := append(nonce, ciphertext...)
	return base64.StdEncoding.EncodeToString(blob), nil
}

func decryptPassword(key []byte, encoded string) (string, error) {
	blob, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(blob) < gcm.NonceSize() {
		return "", fmt.Errorf("ciphertext too short")
	}
	nonce, ciphertext := blob[:gcm.NonceSize()], blob[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}
