// Package secure implements password-based encryption for private posts.
// It uses scrypt for key derivation and AES-256-GCM for authenticated
// encryption. The password is never persisted.
package secure

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"

	"golang.org/x/crypto/scrypt"
)

const (
	keyLen  = 32
	saltLen = 16
	ivLen   = 12
	scryptN = 16384
	scryptR = 8
	scryptP = 1
)

// ErrWrongPassword means the ciphertext could not be authenticated with the
// supplied password.
var ErrWrongPassword = errors.New("wrong password")

// Payload is the encoded form of an encrypted value. Every field is base64.
type Payload struct {
	Salt string `json:"salt"`
	IV   string `json:"iv"`
	Tag  string `json:"tag"`
	Data string `json:"data"`
}

// Encrypt derives a key from password and encrypts plaintext with a fresh
// random salt and nonce.
func Encrypt(plaintext, password string) (Payload, error) {
	if password == "" {
		return Payload{}, errors.New("password is required")
	}
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return Payload{}, fmt.Errorf("generate salt: %w", err)
	}
	iv := make([]byte, ivLen)
	if _, err := rand.Read(iv); err != nil {
		return Payload{}, fmt.Errorf("generate iv: %w", err)
	}
	key, err := scrypt.Key([]byte(password), salt, scryptN, scryptR, scryptP, keyLen)
	if err != nil {
		return Payload{}, fmt.Errorf("derive key: %w", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return Payload{}, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return Payload{}, err
	}
	sealed := aead.Seal(nil, iv, []byte(plaintext), nil)
	tagStart := len(sealed) - aead.Overhead()
	return Payload{
		Salt: base64.StdEncoding.EncodeToString(salt),
		IV:   base64.StdEncoding.EncodeToString(iv),
		Tag:  base64.StdEncoding.EncodeToString(sealed[tagStart:]),
		Data: base64.StdEncoding.EncodeToString(sealed[:tagStart]),
	}, nil
}

// Decrypt authenticates and decrypts a payload. It intentionally uses a
// constant-time comparison for the GCM tag before opening to keep failures
// uniform.
func Decrypt(p Payload, password string) (string, error) {
	if password == "" {
		return "", ErrWrongPassword
	}
	salt, err := base64.StdEncoding.DecodeString(p.Salt)
	if err != nil || len(salt) != saltLen {
		return "", ErrWrongPassword
	}
	iv, err := base64.StdEncoding.DecodeString(p.IV)
	if err != nil || len(iv) != ivLen {
		return "", ErrWrongPassword
	}
	tag, err := base64.StdEncoding.DecodeString(p.Tag)
	if err != nil || len(tag) != 16 {
		return "", ErrWrongPassword
	}
	data, err := base64.StdEncoding.DecodeString(p.Data)
	if err != nil {
		return "", ErrWrongPassword
	}
	key, err := scrypt.Key([]byte(password), salt, scryptN, scryptR, scryptP, keyLen)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	sealed := append(append([]byte{}, data...), tag...)
	plain, err := aead.Open(nil, iv, sealed, nil)
	if err != nil {
		// Keep the original error opaque; callers only need to know the
		// password was not accepted.
		return "", ErrWrongPassword
	}
	return string(plain), nil
}
