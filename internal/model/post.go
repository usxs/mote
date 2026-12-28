package model

import (
	"errors"

	"github.com/usxs/mote/internal/secure"
)

// ErrNotFound is returned when a row does not exist.
var ErrNotFound = errors.New("not found")

// Decrypt returns the plaintext body of an encrypted post. Unencrypted posts
// simply return their stored content.
func (p *Post) Decrypt(password string) (string, error) {
	if p == nil || !p.Encrypted {
		if p == nil {
			return "", ErrNotFound
		}
		return p.Content, nil
	}
	return secure.Decrypt(secure.Payload{Salt: p.EncSalt, IV: p.EncIV, Tag: p.EncTag, Data: p.EncData}, password)
}
