package newsletter

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/usxs/mote/internal/markdown"
	"github.com/usxs/mote/internal/notify"
	"github.com/usxs/mote/internal/server/httpx"
	"github.com/usxs/mote/internal/store"
)

// ---------------- admin: subscribers ----------------

func pageMeta(page, limit, total int) map[string]any {
	totalPages := 0
	if limit > 0 && total > 0 {
		totalPages = (total + limit - 1) / limit
	}
	return map[string]any{"pagination": store.PageMeta{Page: page, Limit: limit, Total: total, TotalPages: totalPages}}
}

// HandleAdminNewsletterSubscribers serves GET /api/admin/newsletter/subscribers.
func (s *Service) HandleAdminNewsletterSubscribers(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	if status != "" && status != "pending" && status != "active" && status != "unsubscribed" {
		httpx.BadRequest(w, "订阅状态无效")
		return
	}
	page := httpx.QueryInt(r, "page", 1, 1, 100000)
	limit := httpx.QueryInt(r, "limit", 20, 1, 100)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	items, total, err := st.ListSubscribers(r.Context(), store.SubscriberFilter{Status: status, Query: q, Limit: limit, Offset: (page - 1) * limit})
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	httpx.WriteOK(w, items, pageMeta(page, limit, total))
}

// HandleAdminNewsletterStats serves GET /api/admin/newsletter/stats.
func (s *Service) HandleAdminNewsletterStats(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	stats, err := st.SubscriberStats(r.Context())
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	cfg := s.notifyConfig()
	httpx.WriteOK(w, map[string]any{
		"subscribers": stats,
		"smtp_ready":  notify.SMTPReady(cfg),
		"site_url":    s.baseURL(),
	}, nil)
}

// CSVSafeCell neutralizes spreadsheet formula prefixes in exported cells.
func CSVSafeCell(v string) string {
	if v == "" {
		return v
	}
	switch v[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + v
	}
	return v
}

// HandleAdminNewsletterExport serves GET /api/admin/newsletter/subscribers/export.
func (s *Service) HandleAdminNewsletterExport(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	// Read every page before writing headers so a mid-export database error
	// fails cleanly instead of silently returning a truncated CSV as success.
	var rows [][]string
	offset := 0
	const pageSize = 200
	for {
		if err := r.Context().Err(); err != nil {
			return
		}
		items, total, err := st.ListSubscribers(r.Context(), store.SubscriberFilter{Limit: pageSize, Offset: offset})
		if err != nil {
			httpx.WriteStoreError(w, err)
			return
		}
		for _, sub := range items {
			rows = append(rows, []string{
				CSVSafeCell(sub.Email), CSVSafeCell(sub.Status),
				strconv.FormatInt(sub.CreatedAt, 10), strconv.FormatInt(sub.ConfirmedAt, 10),
				strconv.FormatInt(sub.UnsubscribedAt, 10), CSVSafeCell(sub.Source),
			})
		}
		offset += len(items)
		if len(items) == 0 || offset >= total {
			break
		}
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="newsletter-subscribers.csv"`)
	w.Header().Set("Cache-Control", "no-store")
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"email", "status", "created_at", "confirmed_at", "unsubscribed_at", "source"})
	for _, row := range rows {
		_ = cw.Write(row)
	}
	cw.Flush()
}

// HandleAdminDeleteNewsletterSubscriber serves DELETE /api/admin/newsletter/subscribers/{id}.
func (s *Service) HandleAdminDeleteNewsletterSubscriber(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.BadRequest(w, "订阅者 ID 无效")
		return
	}
	if err := st.DeleteSubscriber(r.Context(), id); err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	httpx.WriteOK(w, map[string]any{"deleted": true}, nil)
}

// ---------------- admin: campaigns ----------------

type campaignRequest struct {
	Subject   string `json:"subject"`
	ContentMD string `json:"content_md"`
}

func normalizeCampaignInput(req campaignRequest) (string, string, string) {
	subject := cleanSubject(req.Subject)
	content := strings.ReplaceAll(req.ContentMD, "\r\n", "\n")
	if subject == "" {
		return "", "", "请填写邮件主题"
	}
	if utf8.RuneCountInString(subject) > maxSubject {
		return "", "", "邮件主题不能超过 200 个字符"
	}
	if len(content) > maxContent {
		return "", "", "邮件正文过长"
	}
	return subject, content, ""
}

// HandleAdminListNewsletterCampaigns serves GET /api/admin/newsletter/campaigns.
func (s *Service) HandleAdminListNewsletterCampaigns(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	page := httpx.QueryInt(r, "page", 1, 1, 100000)
	limit := httpx.QueryInt(r, "limit", 20, 1, 100)
	items, total, err := st.ListCampaigns(r.Context(), limit, (page-1)*limit)
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	httpx.WriteOK(w, items, pageMeta(page, limit, total))
}

// HandleAdminCreateNewsletterCampaign serves POST /api/admin/newsletter/campaigns.
func (s *Service) HandleAdminCreateNewsletterCampaign(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	var req campaignRequest
	if !httpx.DecodeJSON(w, r, &req, maxContent+16<<10) {
		return
	}
	subject, content, msg := normalizeCampaignInput(req)
	if msg != "" {
		httpx.BadRequest(w, msg)
		return
	}
	campaign, err := st.CreateCampaign(r.Context(), subject, content, time.Now().UTC().Unix())
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	httpx.WriteCreated(w, campaign)
}

// HandleAdminGetNewsletterCampaign serves GET /api/admin/newsletter/campaigns/{id}.
func (s *Service) HandleAdminGetNewsletterCampaign(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.BadRequest(w, "活动 ID 无效")
		return
	}
	campaign, err := st.GetCampaign(r.Context(), id)
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	httpx.WriteOK(w, campaign, nil)
}

// HandleAdminUpdateNewsletterCampaign serves PUT /api/admin/newsletter/campaigns/{id}.
func (s *Service) HandleAdminUpdateNewsletterCampaign(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.BadRequest(w, "活动 ID 无效")
		return
	}
	var req campaignRequest
	if !httpx.DecodeJSON(w, r, &req, maxContent+16<<10) {
		return
	}
	subject, content, msg := normalizeCampaignInput(req)
	if msg != "" {
		httpx.BadRequest(w, msg)
		return
	}
	campaign, err := st.UpdateCampaign(r.Context(), id, subject, content, time.Now().UTC().Unix())
	if err != nil {
		if errors.Is(err, store.ErrInvalidState) {
			httpx.WriteFail(w, http.StatusConflict, "invalid_state", "只有草稿可以编辑")
			return
		}
		httpx.WriteStoreError(w, err)
		return
	}
	httpx.WriteOK(w, campaign, nil)
}

// HandleAdminDeleteNewsletterCampaign serves DELETE /api/admin/newsletter/campaigns/{id}.
func (s *Service) HandleAdminDeleteNewsletterCampaign(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.BadRequest(w, "活动 ID 无效")
		return
	}
	if err := st.DeleteCampaign(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrInvalidState) {
			httpx.WriteFail(w, http.StatusConflict, "invalid_state", "已开始发送的活动不能删除")
			return
		}
		httpx.WriteStoreError(w, err)
		return
	}
	httpx.WriteOK(w, map[string]any{"deleted": true}, nil)
}

type previewRequest struct {
	Subject   *string `json:"subject"`
	ContentMD *string `json:"content_md"`
}

// HandleAdminPreviewNewsletterCampaign serves POST /api/admin/newsletter/campaigns/{id}/preview.
func (s *Service) HandleAdminPreviewNewsletterCampaign(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.BadRequest(w, "活动 ID 无效")
		return
	}
	campaign, err := st.GetCampaign(r.Context(), id)
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	subject := campaign.Subject
	content := campaign.ContentMD
	body, _ := io.ReadAll(http.MaxBytesReader(w, r.Body, maxContent+16<<10))
	if len(strings.TrimSpace(string(body))) > 0 {
		var req previewRequest
		if err := json.Unmarshal(body, &req); err != nil {
			httpx.BadRequest(w, "JSON 格式无效")
			return
		}
		if req.Subject != nil {
			subject = *req.Subject
		}
		if req.ContentMD != nil {
			content = *req.ContentMD
		}
	}
	subject = cleanSubject(subject)
	if subject == "" {
		subject = s.text("（未填写主题）", "(No subject)")
	}
	base := s.baseURL()
	sampleUnsub := base + "/newsletter/unsubscribe?token=preview"
	htmlBody := s.campaignHTML(s.english(), subject, content, sampleUnsub)
	httpx.WriteOK(w, map[string]any{
		"subject":    subject,
		"html":       markdown.RenderSafe(content),
		"email_html": htmlBody,
	}, nil)
}

type testRequest struct {
	Email string `json:"email"`
}

// HandleAdminTestNewsletterCampaign serves POST /api/admin/newsletter/campaigns/{id}/test.
func (s *Service) HandleAdminTestNewsletterCampaign(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.BadRequest(w, "活动 ID 无效")
		return
	}
	campaign, err := st.GetCampaign(r.Context(), id)
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	var req testRequest
	if !httpx.DecodeJSON(w, r, &req, 16<<10) {
		return
	}
	cfg := s.notifyConfig()
	if !notify.SMTPReady(cfg) {
		httpx.WriteFail(w, http.StatusBadRequest, "smtp_not_configured", "请先在通知设置中配置 SMTP")
		return
	}
	to := strings.TrimSpace(req.Email)
	if to == "" {
		to = strings.TrimSpace(cfg.AdminEmail)
	}
	to, err = normalizeEmail(to)
	if err != nil {
		httpx.BadRequest(w, "请填写有效的测试收件邮箱")
		return
	}
	subject := cleanSubject(campaign.Subject)
	if subject == "" {
		httpx.BadRequest(w, "请先填写邮件主题")
		return
	}
	prefix := s.text("[测试] ", "[Test] ")
	base := s.baseURL()
	if base == "" {
		base = "https://example.invalid"
	}
	htmlBody := s.campaignHTML(s.english(), subject, campaign.ContentMD, base+"/newsletter/unsubscribe")
	sctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	err = s.sendMail(sctx, cfg, notify.Message{To: to, Subject: prefix + subject, HTML: htmlBody, Text: campaign.ContentMD})
	cancel()
	if err != nil {
		httpx.WriteFail(w, http.StatusBadGateway, "send_failed", "测试邮件发送失败："+sanitizeError(err, cfg))
		return
	}
	httpx.WriteOK(w, map[string]any{"sent": true, "to": to}, nil)
}

// HandleAdminSendNewsletterCampaign serves POST /api/admin/newsletter/campaigns/{id}/send.
func (s *Service) HandleAdminSendNewsletterCampaign(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.BadRequest(w, "活动 ID 无效")
		return
	}
	cfg := s.notifyConfig()
	if !notify.SMTPReady(cfg) {
		httpx.WriteFail(w, http.StatusBadRequest, "smtp_not_configured", "请先在通知设置中配置 SMTP")
		return
	}
	if s.baseURL() == "" {
		httpx.BadRequest(w, "请先在站点设置中填写站点地址")
		return
	}
	if _, err := s.Secret(r.Context()); err != nil {
		httpx.WriteFail(w, http.StatusInternalServerError, "internal_error", "服务器处理失败")
		return
	}
	campaign, err := st.StartCampaign(r.Context(), id, time.Now().UTC().Unix())
	if err != nil {
		if errors.Is(err, store.ErrInvalidState) {
			httpx.WriteFail(w, http.StatusConflict, "invalid_state", "活动不是草稿或没有已确认的订阅者")
			return
		}
		httpx.WriteStoreError(w, err)
		return
	}
	s.WakeWorker()
	httpx.WriteOK(w, campaign, nil)
}

// HandleAdminRetryNewsletterCampaign serves POST /api/admin/newsletter/campaigns/{id}/retry.
func (s *Service) HandleAdminRetryNewsletterCampaign(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.BadRequest(w, "活动 ID 无效")
		return
	}
	cfg := s.notifyConfig()
	if !notify.SMTPReady(cfg) {
		httpx.WriteFail(w, http.StatusBadRequest, "smtp_not_configured", "请先在通知设置中配置 SMTP")
		return
	}
	if s.baseURL() == "" {
		httpx.BadRequest(w, "请先在站点设置中填写站点地址")
		return
	}
	requeued, err := st.ResetFailedDeliveries(r.Context(), id, time.Now().UTC().Unix())
	if err != nil {
		if errors.Is(err, store.ErrInvalidState) {
			httpx.WriteFail(w, http.StatusConflict, "invalid_state", "当前活动没有可重试的失败记录")
			return
		}
		httpx.WriteStoreError(w, err)
		return
	}
	if requeued == 0 {
		httpx.WriteFail(w, http.StatusConflict, "invalid_state", "当前活动没有可重试的失败记录")
		return
	}
	s.WakeWorker()
	campaign, err := st.GetCampaign(r.Context(), id)
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	httpx.WriteOK(w, map[string]any{"campaign": campaign, "requeued": requeued}, nil)
}

// HandleAdminNewsletterCampaignDeliveries serves GET /api/admin/newsletter/campaigns/{id}/deliveries.
func (s *Service) HandleAdminNewsletterCampaignDeliveries(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.BadRequest(w, "活动 ID 无效")
		return
	}
	if _, err := st.GetCampaign(r.Context(), id); err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	if status != "" && status != "pending" && status != "sent" && status != "failed" {
		httpx.BadRequest(w, "投递状态无效")
		return
	}
	page := httpx.QueryInt(r, "page", 1, 1, 100000)
	limit := httpx.QueryInt(r, "limit", 20, 1, 100)
	items, total, err := st.CampaignDeliveries(r.Context(), id, status, limit, (page-1)*limit)
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	httpx.WriteOK(w, items, pageMeta(page, limit, total))
}
