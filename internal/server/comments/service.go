// Package comments owns public and admin comment handling for posts and
// moments. It is isolated from the parent server package and receives all
// runtime dependencies through narrow Deps callbacks.
package comments

import (
	"context"
	"net/http"

	"github.com/usxs/mote/internal/server/httpx"
	"github.com/usxs/mote/internal/store"
)

// Config is the narrow slice of site settings comments depend on.
type Config struct {
	OwnerNickname          string
	BlockedNicknames       string
	CommentsEnabled        bool
	MomentsCommentsEnabled bool
	CommentsModeration     bool
	CommentsCaptcha        bool
	CommentMinSeconds      int
	CommentKeywords        string
	CommentMaxLinks        int
	CommentRateLimit       int
	CommentRateBurst       int
}

// Target is the article or moment a comment belongs to.
type Target struct {
	Kind  string
	Title string
	URL   string
}

// CaptchaFields are the visitor-supplied challenge fields on a comment.
type CaptchaFields struct {
	CaptchaID    string `json:"captcha_id"`
	CaptchaCode  string `json:"captcha_answer"`
	CaptchaToken string `json:"captcha_token"`
}

// Submission is the public comment payload.
type Submission struct {
	Name      string `json:"name"`
	Email     string `json:"email"`
	Content   string `json:"content"`
	ParentID  *int64 `json:"parent_id"`
	Website   string `json:"website"`    // honeypot, must stay empty
	StartedAt int64  `json:"started_at"` // unix seconds when the form was rendered
	CaptchaFields
}

// Deps are the narrow ports the comment service needs from the server.
// DB is fetched dynamically so setup/restore swaps are picked up.
type Deps struct {
	DB             func() *store.Store
	Config         func() Config
	CaptchaMeta    func() (kind, sitekey string)
	AllowRate      func(key string) bool
	VerifyCaptcha  func(ctx context.Context, fields CaptchaFields) (status int, code, message string)
	VisitorID      func(w http.ResponseWriter, r *http.Request) string
	ClientIP       func(r *http.Request) string
	TargetFor      func(ctx context.Context, comment *store.Comment) (Target, error)
	NotifyNew      func(comment *store.Comment, target Target)
	NotifyApproved func(comment *store.Comment, target Target)
	Dispatch       func(event string, comment *store.Comment, target Target)
}

// Service owns comment handlers and validation helpers.
type Service struct {
	deps Deps
}

// New creates a comment service.
func New(deps Deps) *Service { return &Service{deps: deps} }

func (s *Service) db() *store.Store {
	if s.deps.DB == nil {
		return nil
	}
	return s.deps.DB()
}

func (s *Service) requireStore(w http.ResponseWriter) *store.Store {
	return httpx.RequireStore(w, s.db())
}

func (s *Service) config() Config {
	if s.deps.Config == nil {
		return Config{}
	}
	return s.deps.Config()
}

func (s *Service) captchaMeta() (kind, sitekey string) {
	if s.deps.CaptchaMeta == nil {
		return "", ""
	}
	return s.deps.CaptchaMeta()
}

func (s *Service) allowRate(key string) bool {
	if s.deps.AllowRate == nil {
		return true
	}
	return s.deps.AllowRate(key)
}

func (s *Service) verifyCaptcha(ctx context.Context, fields CaptchaFields) (int, string, string) {
	if s.deps.VerifyCaptcha == nil {
		return 0, "", ""
	}
	return s.deps.VerifyCaptcha(ctx, fields)
}

func (s *Service) clientIP(r *http.Request) string {
	if s.deps.ClientIP == nil {
		return r.RemoteAddr
	}
	return s.deps.ClientIP(r)
}

func (s *Service) targetFor(ctx context.Context, comment *store.Comment) (Target, error) {
	if s.deps.TargetFor == nil {
		return Target{}, store.ErrNotFound
	}
	return s.deps.TargetFor(ctx, comment)
}

func (s *Service) notifyNew(comment *store.Comment, target Target) {
	if s.deps.NotifyNew != nil {
		s.deps.NotifyNew(comment, target)
	}
}

func (s *Service) notifyApproved(comment *store.Comment, target Target) {
	if s.deps.NotifyApproved != nil {
		s.deps.NotifyApproved(comment, target)
	}
}

func (s *Service) dispatch(event string, comment *store.Comment, target Target) {
	if s.deps.Dispatch != nil {
		s.deps.Dispatch(event, comment, target)
	}
}

func writeForbidden(w http.ResponseWriter, code string) {
	httpx.WriteFail(w, http.StatusForbidden, code, "没有执行该操作的权限")
}

func truncateText(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n])
}
