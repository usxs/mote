package server

import (
	"strings"
	"time"

	"github.com/usxs/mote/internal/server/authn"
	"github.com/usxs/mote/internal/store"
)

// challengeEntry keeps its historical name for the server package.
type challengeEntry = authn.Entry

// challengeStore is a thin compatibility wrapper over authn.Challenges so
// existing auth/webauthn call sites and the Server.challenges field keep their
// unexported method names. Go forbids declaring methods on a type alias of a
// non-local type, so the wrapper embeds the isolated implementation.
type challengeStore struct {
	*authn.Challenges
	replay *authn.TOTPReplay
}

func newChallengeStore() *challengeStore {
	return &challengeStore{Challenges: authn.NewChallenges(), replay: authn.NewTOTPReplay()}
}

// verifySecondFactorReplaySafe verifies a TOTP or recovery code while enforcing
// one-time use of each TOTP time step. Recovery codes are matched here and
// consumed atomically in the database by the caller.
func (c *challengeStore) verifySecondFactorReplaySafe(admin *store.Admin, code string) (ok bool, usedRecovery bool, updated string) {
	code = strings.TrimSpace(code)
	if code == "" || admin == nil {
		return false, false, ""
	}
	if len(authn.NormalizeNumericCode(code)) == authn.TOTPDigits && admin.TOTPSecret != "" {
		if step, matched := authn.VerifyTOTPStep(admin.TOTPSecret, code, time.Now()); matched {
			if c.replay.Accept(admin.ID, admin.TOTPSecret, step) {
				return true, false, admin.RecoveryCodes
			}
			return false, false, ""
		}
	}
	if next, matched := authn.ConsumeRecoveryCode(admin.RecoveryCodes, code); matched {
		return true, true, next
	}
	return false, false, ""
}

func (c *challengeStore) put(kind string, adminID int64, data []byte, ttl time.Duration) string {
	return c.Challenges.Put(kind, adminID, data, ttl)
}

func (c *challengeStore) putWithName(kind string, adminID int64, name string, data []byte, ttl time.Duration) string {
	return c.Challenges.PutWithName(kind, adminID, name, data, ttl)
}

func (c *challengeStore) get(id, kind string) (*challengeEntry, bool) {
	return c.Challenges.Get(id, kind)
}

func (c *challengeStore) consume(id, kind string) (*challengeEntry, bool) {
	return c.Challenges.Consume(id, kind)
}

func (c *challengeStore) fail(id, kind string, limit int) int {
	return c.Challenges.Fail(id, kind, limit)
}
