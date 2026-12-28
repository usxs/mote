// Package links owns public friend-link listing/application and admin link
// management handlers. It is an isolated leaf package that depends only on the
// standard library, httpx and store; the server injects narrow port callbacks.
package links

import (
	"context"
	"errors"
	"net/http"
	"net/mail"
	"net/url"
	"strings"

	"github.com/usxs/mote/internal/server/httpx"
	"github.com/usxs/mote/internal/store"
)

const (
	maxLinkName        = 80
	maxLinkDescription = 500
)

// CaptchaMeta is the narrow captcha configuration slice the links handlers need.
type CaptchaMeta struct {
	CaptchaEnabled bool
	CaptchaType    string
	CaptchaSiteKey string
}

// Deps are the narrow ports the links service needs from the composition root.
// DB is fetched dynamically so setup/restore swaps are picked up.
type Deps struct {
	DB                  func() *store.Store
	AllowSubmit         func(ip string) bool
	CaptchaMeta         func() CaptchaMeta
	VerifyCaptcha       func(ctx context.Context, id, code, token string) (status int, errCode, message string)
	ClientIP            func(r *http.Request) string
	NotifyReview        func(link *store.Link, previousStatus, status, reason string)
	DispatchReviewEvent func(link *store.Link, status string)
}

// Service owns the friend-link HTTP handlers.
type Service struct {
	deps Deps
}

// New creates a links service with the given ports.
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

func (s *Service) badRequest(w http.ResponseWriter, message string) {
	httpx.BadRequest(w, message)
}

func (s *Service) captchaMeta() CaptchaMeta {
	if s.deps.CaptchaMeta == nil {
		return CaptchaMeta{}
	}
	return s.deps.CaptchaMeta()
}

func (s *Service) clientIP(r *http.Request) string {
	if s.deps.ClientIP == nil {
		return ""
	}
	return s.deps.ClientIP(r)
}

func (s *Service) allowSubmit(ip string) bool {
	if s.deps.AllowSubmit == nil {
		return true
	}
	return s.deps.AllowSubmit(ip)
}

func (s *Service) verifyCaptcha(ctx context.Context, req captchaFields) (status int, code, message string) {
	if s.deps.VerifyCaptcha == nil {
		return 0, "", ""
	}
	return s.deps.VerifyCaptcha(ctx, req.CaptchaID, req.CaptchaCode, req.CaptchaToken)
}

func (s *Service) notifyReview(link *store.Link, previousStatus, status, reason string) {
	if s.deps.NotifyReview != nil {
		s.deps.NotifyReview(link, previousStatus, status, reason)
	}
}

func (s *Service) dispatchReviewEvent(link *store.Link, status string) {
	if s.deps.DispatchReviewEvent != nil {
		s.deps.DispatchReviewEvent(link, status)
	}
}

// ValidateInput validates and normalizes a link payload. Public applications
// are forced to pending before this is called.
func ValidateInput(req store.LinkInput, admin bool) (store.LinkInput, error) {
	req.Name = strings.TrimSpace(req.Name)
	req.URL = strings.TrimSpace(req.URL)
	req.Icon = strings.TrimSpace(req.Icon)
	req.Email = strings.TrimSpace(req.Email)
	req.Description = strings.TrimSpace(req.Description)
	req.Status = strings.ToLower(strings.TrimSpace(req.Status))

	if n := len([]rune(req.Name)); n < 1 || n > maxLinkName {
		return req, errors.New("网站名称需为 1 到 80 个字符")
	}
	if !AbsoluteHTTPURL(req.URL) {
		return req, errors.New("网站地址必须是完整的 http(s) 链接")
	}
	if len(req.URL) > 500 {
		return req, errors.New("网站地址过长")
	}
	if req.Icon != "" {
		if !AbsoluteHTTPURL(req.Icon) || len(req.Icon) > 500 {
			return req, errors.New("图标地址必须是完整的 http(s) 链接")
		}
	}
	if req.Email != "" {
		if len(req.Email) > 160 {
			return req, errors.New("邮箱地址过长")
		}
		if _, err := mail.ParseAddress(req.Email); err != nil {
			return req, errors.New("邮箱格式不正确")
		}
	}
	if n := len([]rune(req.Description)); n > maxLinkDescription {
		return req, errors.New("描述不能超过 500 个字符")
	}
	if admin && req.Status != "" {
		switch req.Status {
		case "pending", "approved", "rejected":
		default:
			return req, errors.New("无效的友链状态")
		}
	}
	if req.SortOrder < -100000 || req.SortOrder > 100000 {
		return req, errors.New("排序值超出范围")
	}
	return req, nil
}

// AbsoluteHTTPURL reports whether raw is a complete http(s) URL with a host.
func AbsoluteHTTPURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	return err == nil && u.Host != "" && (u.Scheme == "http" || u.Scheme == "https")
}

type captchaFields struct {
	CaptchaID    string `json:"captcha_id"`
	CaptchaCode  string `json:"captcha_answer"`
	CaptchaToken string `json:"captcha_token"`
}

type linkApplication struct {
	Name        string `json:"name"`
	URL         string `json:"url"`
	Icon        string `json:"icon"`
	Email       string `json:"email"`
	Description string `json:"description"`
	Website     string `json:"website"` // honeypot
	captchaFields
}

func (s *Service) HandlePublicLinks(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		httpx.WriteFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	st := s.requireStore(w)
	if st == nil {
		return
	}
	links, err := st.PublicLinks(r.Context())
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	meta := s.captchaMeta()
	out := map[string]any{
		"captcha_enabled": meta.CaptchaEnabled,
		"captcha_type":    meta.CaptchaType,
	}
	if meta.CaptchaSiteKey != "" {
		out["captcha_sitekey"] = meta.CaptchaSiteKey
	}
	httpx.WriteOK(w, links, out)
}

func (s *Service) HandlePublicLinkApply(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		httpx.WriteFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	st := s.requireStore(w)
	if st == nil {
		return
	}
	meta := s.captchaMeta()
	ip := s.clientIP(r)
	if !s.allowSubmit(ip) {
		httpx.WriteFail(w, http.StatusTooManyRequests, "rate_limited", "提交太频繁，请稍后再试")
		return
	}
	var req linkApplication
	if !httpx.DecodeJSON(w, r, &req, 16<<10) {
		return
	}
	if strings.TrimSpace(req.Website) != "" {
		httpx.WriteCreated(w, map[string]any{"status": "pending", "message": "已提交，等待站长审核。"})
		return
	}
	if meta.CaptchaEnabled {
		if status, code, message := s.verifyCaptcha(r.Context(), req.captchaFields); status != 0 {
			httpx.WriteFail(w, status, code, message)
			return
		}
	}
	in, err := ValidateInput(store.LinkInput{
		Name: req.Name, URL: req.URL, Icon: req.Icon, Email: req.Email, Description: req.Description,
	}, false)
	if err != nil {
		s.badRequest(w, err.Error())
		return
	}
	in.Status = "pending"
	link, err := st.CreateLink(r.Context(), in)
	if err != nil {
		if errors.Is(err, store.ErrDuplicateLink) {
			httpx.WriteFail(w, http.StatusConflict, "link_exists", "该网站已在友链列表中或正在审核")
			return
		}
		httpx.WriteStoreError(w, err)
		return
	}
	httpx.WriteCreated(w, map[string]any{
		"status":  link.Status,
		"message": "已提交，等待站长审核。",
	})
}

func (s *Service) HandleAdminLinks(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	switch r.Method {
	case http.MethodGet:
		links, err := st.ListLinks(r.Context(), r.URL.Query().Get("status"))
		if err != nil {
			httpx.WriteStoreError(w, err)
			return
		}
		counts, err := st.LinkCounts(r.Context())
		if err != nil {
			httpx.WriteStoreError(w, err)
			return
		}
		httpx.WriteOK(w, map[string]any{"links": links, "counts": counts}, nil)
	case http.MethodPost:
		var req store.LinkInput
		if !httpx.DecodeJSON(w, r, &req, 16<<10) {
			return
		}
		in, err := ValidateInput(req, true)
		if err != nil {
			s.badRequest(w, err.Error())
			return
		}
		link, err := st.CreateLink(r.Context(), in)
		if err != nil {
			if errors.Is(err, store.ErrDuplicateLink) {
				httpx.WriteFail(w, http.StatusConflict, "link_exists", "该网站地址已存在")
				return
			}
			httpx.WriteStoreError(w, err)
			return
		}
		httpx.WriteCreated(w, link)
	default:
		w.Header().Set("Allow", "GET, POST")
		httpx.WriteFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
	}
}

func (s *Service) HandleAdminLink(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := httpx.PathID(r, "id")
	if !ok {
		s.badRequest(w, "ID 无效")
		return
	}
	switch r.Method {
	case http.MethodPut:
		previous, err := st.GetLink(r.Context(), id)
		if err != nil {
			httpx.WriteStoreError(w, err)
			return
		}
		var req struct {
			store.LinkInput
			Reason string `json:"reason"`
		}
		if !httpx.DecodeJSON(w, r, &req, 16<<10) {
			return
		}
		in, err := ValidateInput(req.LinkInput, true)
		if err != nil {
			s.badRequest(w, err.Error())
			return
		}
		link, err := st.UpdateLink(r.Context(), id, in)
		if err != nil {
			if errors.Is(err, store.ErrDuplicateLink) {
				httpx.WriteFail(w, http.StatusConflict, "link_exists", "该网站地址已存在")
				return
			}
			httpx.WriteStoreError(w, err)
			return
		}
		s.notifyReview(link, previous.Status, link.Status, req.Reason)
		if link.Status != previous.Status && (link.Status == "approved" || link.Status == "rejected") {
			s.dispatchReviewEvent(link, link.Status)
		}
		httpx.WriteOK(w, link, nil)
	case http.MethodDelete:
		if err := st.DeleteLink(r.Context(), id); err != nil {
			httpx.WriteStoreError(w, err)
			return
		}
		httpx.WriteOK(w, map[string]bool{"deleted": true}, nil)
	default:
		w.Header().Set("Allow", "PUT, DELETE")
		httpx.WriteFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
	}
}
