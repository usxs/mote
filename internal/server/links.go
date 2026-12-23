package server

import (
	"errors"
	"net/http"
	"net/mail"
	"net/url"
	"strings"

	"github.com/usxs/mote/internal/store"
)

const (
	maxLinkName        = 80
	maxLinkDescription = 500
)

// linkInput validates and normalizes a link payload. Public applications are
// forced to pending before this is called.
func (s *Server) linkInput(req store.LinkInput, admin bool) (store.LinkInput, error) {
	req.Name = strings.TrimSpace(req.Name)
	req.URL = strings.TrimSpace(req.URL)
	req.Icon = strings.TrimSpace(req.Icon)
	req.Email = strings.TrimSpace(req.Email)
	req.Description = strings.TrimSpace(req.Description)
	req.Status = strings.ToLower(strings.TrimSpace(req.Status))

	if n := len([]rune(req.Name)); n < 1 || n > maxLinkName {
		return req, errors.New("网站名称需为 1 到 80 个字符")
	}
	if !absoluteHTTPURL(req.URL) {
		return req, errors.New("网站地址必须是完整的 http(s) 链接")
	}
	if len(req.URL) > 500 {
		return req, errors.New("网站地址过长")
	}
	if req.Icon != "" {
		if !absoluteHTTPURL(req.Icon) || len(req.Icon) > 500 {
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

func absoluteHTTPURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	return err == nil && u.Host != "" && (u.Scheme == "http" || u.Scheme == "https")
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

func (s *Server) handlePublicLinks(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		writeFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	st := s.requireStore(w)
	if st == nil {
		return
	}
	links, err := st.PublicLinks(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	sc, _ := s.siteSettings()
	kind, sitekey := sc.captchaMeta()
	meta := map[string]any{
		"captcha_enabled": sc.CommentsCaptcha,
		"captcha_type":    kind,
	}
	if sitekey != "" {
		meta["captcha_sitekey"] = sitekey
	}
	writeOK(w, links, meta)
}

func (s *Server) handlePublicLinkApply(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	st := s.requireStore(w)
	if st == nil {
		return
	}
	sc, _ := s.siteSettings()
	ip := clientIP(r)
	if !s.linkLimiter.allow("link:" + ip) {
		writeFail(w, http.StatusTooManyRequests, "rate_limited", "提交太频繁，请稍后再试")
		return
	}
	var req linkApplication
	if !decodeJSON(w, r, &req, 16<<10) {
		return
	}
	if strings.TrimSpace(req.Website) != "" {
		writeCreated(w, map[string]any{"status": "pending", "message": "已提交，等待站长审核。"})
		return
	}
	if sc.CommentsCaptcha {
		if status, code, message := s.verifyPublicCaptcha(r.Context(), sc, req.captchaFields); status != 0 {
			writeFail(w, status, code, message)
			return
		}
	}
	in, err := s.linkInput(store.LinkInput{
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
			writeFail(w, http.StatusConflict, "link_exists", "该网站已在友链列表中或正在审核")
			return
		}
		writeStoreError(w, err)
		return
	}
	writeCreated(w, map[string]any{
		"status":  link.Status,
		"message": "已提交，等待站长审核。",
	})
}

func (s *Server) handleAdminLinks(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	switch r.Method {
	case http.MethodGet:
		links, err := st.ListLinks(r.Context(), r.URL.Query().Get("status"))
		if err != nil {
			writeStoreError(w, err)
			return
		}
		counts, err := st.LinkCounts(r.Context())
		if err != nil {
			writeStoreError(w, err)
			return
		}
		writeOK(w, map[string]any{"links": links, "counts": counts}, nil)
	case http.MethodPost:
		var req store.LinkInput
		if !decodeJSON(w, r, &req, 16<<10) {
			return
		}
		in, err := s.linkInput(req, true)
		if err != nil {
			s.badRequest(w, err.Error())
			return
		}
		link, err := st.CreateLink(r.Context(), in)
		if err != nil {
			if errors.Is(err, store.ErrDuplicateLink) {
				writeFail(w, http.StatusConflict, "link_exists", "该网站地址已存在")
				return
			}
			writeStoreError(w, err)
			return
		}
		writeCreated(w, link)
	default:
		w.Header().Set("Allow", "GET, POST")
		writeFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
	}
}

func (s *Server) handleAdminLink(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		s.badRequest(w, "ID 无效")
		return
	}
	switch r.Method {
	case http.MethodPut:
		previous, err := st.GetLink(r.Context(), id)
		if err != nil {
			writeStoreError(w, err)
			return
		}
		var req struct {
			store.LinkInput
			Reason string `json:"reason"`
		}
		if !decodeJSON(w, r, &req, 16<<10) {
			return
		}
		in, err := s.linkInput(req.LinkInput, true)
		if err != nil {
			s.badRequest(w, err.Error())
			return
		}
		link, err := st.UpdateLink(r.Context(), id, in)
		if err != nil {
			if errors.Is(err, store.ErrDuplicateLink) {
				writeFail(w, http.StatusConflict, "link_exists", "该网站地址已存在")
				return
			}
			writeStoreError(w, err)
			return
		}
		s.notifyLinkReview(link, previous.Status, link.Status, req.Reason)
		if link.Status != previous.Status && (link.Status == "approved" || link.Status == "rejected") {
			s.dispatchLinkReviewEvent(link, link.Status)
		}
		writeOK(w, link, nil)
	case http.MethodDelete:
		if err := st.DeleteLink(r.Context(), id); err != nil {
			writeStoreError(w, err)
			return
		}
		writeOK(w, map[string]bool{"deleted": true}, nil)
	default:
		w.Header().Set("Allow", "PUT, DELETE")
		writeFail(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
	}
}
