package server

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"
)

type captchaEntry struct {
	answer  string
	expires time.Time
}

var captchaMu sync.Mutex

func (s *Server) newCaptcha(kind string) (id, question, answer string) {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		buf = []byte(fmt.Sprintf("%d", time.Now().UnixNano()))
	}
	id = hex.EncodeToString(buf)
	randomInt := func(max int64) int64 {
		n, err := rand.Int(rand.Reader, big.NewInt(max))
		if err != nil {
			return time.Now().UnixNano() % max
		}
		return n.Int64()
	}
	switch kind {
	case "numeric":
		answer = fmt.Sprintf("%04d", randomInt(10000))
		question = "请输入验证码：" + answer
	case "alphanumeric":
		const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
		var b strings.Builder
		for i := 0; i < 4; i++ {
			b.WriteByte(alphabet[randomInt(int64(len(alphabet)))])
		}
		answer = b.String()
		question = "请输入验证码：" + answer
	default: // math, and a safe fallback when Turnstile keys are not configured
		a := randomInt(9) + 1
		b := randomInt(9) + 1
		answer = fmt.Sprintf("%d", a+b)
		question = fmt.Sprintf("%d + %d = ?", a, b)
	}
	if s.captchas == nil {
		s.captchas = make(map[string]captchaEntry)
	}
	captchaMu.Lock()
	s.captchas[id] = captchaEntry{answer: answer, expires: time.Now().Add(5 * time.Minute)}
	// Opportunistically evict expired challenges.
	for key, entry := range s.captchas {
		if time.Now().After(entry.expires) {
			delete(s.captchas, key)
		}
	}
	captchaMu.Unlock()
	return id, question, answer
}

func (s *Server) consumeCaptcha(id, answer string) bool {
	id = strings.TrimSpace(id)
	answer = strings.TrimSpace(answer)
	if id == "" || answer == "" {
		return false
	}
	captchaMu.Lock()
	defer captchaMu.Unlock()
	entry, ok := s.captchas[id]
	if !ok || time.Now().After(entry.expires) {
		delete(s.captchas, id)
		return false
	}
	delete(s.captchas, id)
	return strings.EqualFold(strings.TrimSpace(entry.answer), answer)
}

func (s *Server) handlePublicCaptcha(w http.ResponseWriter, r *http.Request) {
	sc, err := s.siteSettings()
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if !sc.CommentsCaptcha {
		writeFail(w, http.StatusNotFound, "captcha_disabled", "验证码未启用")
		return
	}
	kind := sc.CommentsCaptchaType
	if kind == "turnstile" {
		// Keep the public comment flow usable when Turnstile keys are absent.
		kind = "math"
	}
	id, question, _ := s.newCaptcha(kind)
	writeOK(w, map[string]any{"id": id, "question": question, "type": kind}, nil)
}
