package server_test

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"testing/fstest"
	"time"

	"github.com/usxs/mote/internal/config"
	"github.com/usxs/mote/internal/server"
)

func initializedClient(t *testing.T) (*server.Server, *client) {
	t.Helper()
	t.Setenv("MOTE_DATA_DIR", t.TempDir())
	t.Setenv("MOTE_LISTEN", "127.0.0.1:0")
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	adminFS := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<html>admin</html>")}}
	frontFS := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<html>front</html>")}}
	srv, err := server.New(server.Options{Config: cfg, AdminFS: adminFS, FrontendFS: frontFS})
	if err != nil {
		t.Fatalf("server: %v", err)
	}
	c := &client{t: t, srv: srv}
	if code, resp, _ := c.call(http.MethodPost, "/api/setup/site", "", map[string]string{
		"name": "StarSpace", "frontend_url": "https://starspace.example.com",
		"backend_url": "https://api.starspace.example.com",
	}); code != 200 {
		t.Fatalf("setup site: %d %+v", code, resp.Error)
	}
	if code, resp, _ := c.call(http.MethodPost, "/api/setup/database", "", map[string]string{"driver": "sqlite"}); code != 200 {
		t.Fatalf("setup db: %d %+v", code, resp.Error)
	}
	if code, resp, _ := c.call(http.MethodPost, "/api/setup/admin", "", map[string]string{
		"username": "tester", "password": "very-secret-123",
	}); code != 201 {
		t.Fatalf("setup admin: %d %+v", code, resp.Error)
	}
	if code, resp, _ := c.call(http.MethodPost, "/api/setup/finish", "", nil); code != 200 {
		t.Fatalf("finish: %d %+v", code, resp.Error)
	}
	return srv, c
}

func totpCodeAt(secret string, at time.Time, offset int) string {
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err != nil {
		panic(err)
	}
	counter := uint64(at.Unix()/30) + uint64(offset)
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], counter)
	mac := hmac.New(sha1.New, key)
	mac.Write(buf[:])
	sum := mac.Sum(nil)
	idx := int(sum[len(sum)-1] & 0x0f)
	value := (uint32(sum[idx])&0x7f)<<24 | uint32(sum[idx+1])<<16 | uint32(sum[idx+2])<<8 | uint32(sum[idx+3])
	return fmt.Sprintf("%06d", value%1000000)
}

func TestTOTPEnrollmentAndMFALogin(t *testing.T) {
	srv, c := initializedClient(t)

	code, resp, _ := c.call(http.MethodGet, "/api/auth/2fa", "", nil)
	if code != 200 || !jsonContains(resp.Data, `"enabled":false`) {
		t.Fatalf("initial 2fa status: %d %s", code, resp.Data)
	}

	code, resp, _ = c.call(http.MethodPost, "/api/auth/2fa/setup", "", nil)
	if code != 200 {
		t.Fatalf("2fa setup: %d %+v", code, resp.Error)
	}
	var setup struct {
		Secret    string `json:"secret"`
		QRDataURL string `json:"qr_data_url"`
		OTPAuth   string `json:"otpauth_url"`
	}
	if err := json.Unmarshal(resp.Data, &setup); err != nil {
		t.Fatalf("decode setup: %v", err)
	}
	if len(setup.Secret) < 16 || setup.OTPAuth == "" || setup.QRDataURL == "" {
		t.Fatalf("incomplete setup payload: %+v", setup)
	}

	code, resp, _ = c.call(http.MethodPost, "/api/auth/2fa/enable", "", map[string]string{
		"code": totpCodeAt(setup.Secret, time.Now(), 0),
	})
	if code != 200 {
		t.Fatalf("2fa enable: %d %+v", code, resp.Error)
	}
	var enabled struct {
		Enabled       bool     `json:"enabled"`
		RecoveryCodes []string `json:"recovery_codes"`
	}
	if err := json.Unmarshal(resp.Data, &enabled); err != nil {
		t.Fatalf("decode enable: %v", err)
	}
	if !enabled.Enabled || len(enabled.RecoveryCodes) != 10 {
		t.Fatalf("enable payload: %+v", enabled)
	}

	// Password login must now stop at the second factor.
	login := &client{t: t, srv: srv}
	code, resp, _ = login.call(http.MethodPost, "/api/auth/login", "", map[string]string{
		"username": "tester", "password": "very-secret-123",
	})
	if code != 200 {
		t.Fatalf("login step1: %d %+v", code, resp.Error)
	}
	var step1 struct {
		MFARequired bool   `json:"mfa_required"`
		Challenge   string `json:"challenge"`
		Passkeys    bool   `json:"passkeys"`
	}
	if err := json.Unmarshal(resp.Data, &step1); err != nil {
		t.Fatalf("decode step1: %v", err)
	}
	if !step1.MFARequired || step1.Challenge == "" {
		t.Fatalf("expected mfa challenge: %s", resp.Data)
	}
	if login.cookie != nil {
		t.Fatal("session cookie must not be set before the second factor")
	}

	if code, resp, _ := login.call(http.MethodPost, "/api/auth/login/mfa", "", map[string]string{
		"challenge": step1.Challenge, "code": "000000",
	}); code != http.StatusUnauthorized || resp.Error.Code != "invalid_code" {
		t.Fatalf("wrong mfa code: %d %+v", code, resp.Error)
	}

	code, resp, _ = login.call(http.MethodPost, "/api/auth/login/mfa", "", map[string]string{
		"challenge": step1.Challenge, "code": totpCodeAt(setup.Secret, time.Now(), 0),
	})
	if code != 200 || login.cookie == nil {
		t.Fatalf("mfa login: %d %+v", code, resp.Error)
	}
	if code, resp, _ := login.call(http.MethodGet, "/api/auth/me", "", nil); code != 200 || !jsonContains(resp.Data, `"authenticated":true`) {
		t.Fatalf("me after mfa: %d %s", code, resp.Data)
	}

	// A recovery code works once and is then invalidated.
	recovery := &client{t: t, srv: srv}
	_, resp, _ = recovery.call(http.MethodPost, "/api/auth/login", "", map[string]string{
		"username": "tester", "password": "very-secret-123",
	})
	_ = json.Unmarshal(resp.Data, &step1)
	if code, resp, _ := recovery.call(http.MethodPost, "/api/auth/login/mfa", "", map[string]string{
		"challenge": step1.Challenge, "code": enabled.RecoveryCodes[0],
	}); code != 200 {
		t.Fatalf("recovery login: %d %+v", code, resp.Error)
	}

	again := &client{t: t, srv: srv}
	_, resp, _ = again.call(http.MethodPost, "/api/auth/login", "", map[string]string{
		"username": "tester", "password": "very-secret-123",
	})
	_ = json.Unmarshal(resp.Data, &step1)
	if code, resp, _ := again.call(http.MethodPost, "/api/auth/login/mfa", "", map[string]string{
		"challenge": step1.Challenge, "code": enabled.RecoveryCodes[0],
	}); code != http.StatusUnauthorized || resp.Error.Code != "invalid_code" {
		t.Fatalf("reused recovery code: %d %+v", code, resp.Error)
	}

	// Disable with a fresh TOTP code.
	code, resp, _ = login.call(http.MethodPost, "/api/auth/2fa/disable", "", map[string]string{
		"code": totpCodeAt(setup.Secret, time.Now(), 0),
	})
	if code != 200 {
		t.Fatalf("2fa disable: %d %+v", code, resp.Error)
	}
	if code, resp, _ := login.call(http.MethodGet, "/api/auth/2fa", "", nil); code != 200 || !jsonContains(resp.Data, `"enabled":false`) {
		t.Fatalf("status after disable: %d %s", code, resp.Data)
	}
}

func TestPasskeyEndpointsRequireSetup(t *testing.T) {
	_, c := initializedClient(t)

	code, resp, _ := c.call(http.MethodGet, "/api/auth/passkeys", "", nil)
	if code != 200 || string(resp.Data) != "[]" {
		t.Fatalf("passkey list: %d %s", code, resp.Data)
	}
	code, resp, _ = c.call(http.MethodGet, "/api/auth/passkey/available", "", nil)
	if code != 200 || !jsonContains(resp.Data, `"available":false`) {
		t.Fatalf("passkey available: %d %s", code, resp.Data)
	}

	code, resp, _ = c.call(http.MethodPost, "/api/auth/passkeys/register/begin", "", map[string]string{"name": "Test key"})
	if code != 200 {
		t.Fatalf("register begin: %d %+v", code, resp.Error)
	}
	var begin struct {
		ChallengeID string `json:"challenge_id"`
		Options     struct {
			PublicKey struct {
				Challenge string `json:"challenge"`
				RP        struct {
					ID string `json:"id"`
				} `json:"rp"`
			} `json:"publicKey"`
		} `json:"options"`
	}
	if err := json.Unmarshal(resp.Data, &begin); err != nil {
		t.Fatalf("decode begin: %v", err)
	}
	if begin.ChallengeID == "" || begin.Options.PublicKey.Challenge == "" || begin.Options.PublicKey.RP.ID == "" {
		t.Fatalf("incomplete registration options: %s", resp.Data)
	}

	// Discoverable login can start without a username.
	public := &client{t: t, srv: c.srv}
	code, resp, _ = public.call(http.MethodPost, "/api/auth/passkey/login/begin", "http://blog.example.com", map[string]string{})
	if code != 200 {
		t.Fatalf("discoverable login begin: %d %+v", code, resp.Error)
	}
	if !jsonContains(resp.Data, `"challenge_id"`) {
		t.Fatalf("discoverable login payload: %s", resp.Data)
	}
}

func jsonContains(raw json.RawMessage, needle string) bool {
	return len(raw) > 0 && stringContains(string(raw), needle)
}

func stringContains(haystack, needle string) bool {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return true
		}
	}
	return false
}
