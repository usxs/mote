package webhooks

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/usxs/mote/internal/safehttp"
	"github.com/usxs/mote/internal/server/httpx"
	"github.com/usxs/mote/internal/store"
	"github.com/usxs/mote/internal/version"
	"github.com/usxs/mote/internal/webhook"
)

// Deps are the narrow ports the webhook service needs from the server.
type Deps struct {
	DB        func() *store.Store
	Gate      func() bool
	RetryBase func() time.Duration
	Wake      func()
}

// Service owns webhook CRUD, dispatch, persisted delivery jobs and workers.
type Service struct {
	deps Deps
	wake chan struct{}
}

// New creates a webhook service.
func New(deps Deps) *Service {
	return &Service{deps: deps, wake: make(chan struct{}, webhookWorkerCount*2)}
}

func (s *Service) db() *store.Store {
	if s.deps.DB == nil {
		return nil
	}
	return s.deps.DB()
}

func (s *Service) requireStore(w http.ResponseWriter) *store.Store {
	return httpx.RequireStore(w, s.db())
}

var webhookEventNames = []string{
	"post.published", "post.updated", "post.deleted",
	"page.published", "page.updated", "page.deleted",
	"moment.published", "moment.updated", "moment.deleted",
	"comment.created", "comment.approved", "comment.replied",
	"link.approved", "link.rejected",
	"backup.failed", "backup.recovered",
	"monitor.down", "monitor.up",
	"webhook.test",
}

var webhookPlatforms = map[string]bool{
	"generic": true, "wecom": true, "dingtalk": true, "feishu": true, "telegram": true,
}

func webhookEventAllowed(event string) bool {
	for _, item := range webhookEventNames {
		if item == event {
			return true
		}
	}
	return false
}

func webhookMatches(sub store.WebhookSubscription, event string) bool {
	if !sub.Enabled {
		return false
	}
	for _, candidate := range sub.Events {
		if candidate == event || candidate == "*" {
			return true
		}
	}
	return false
}

type webhookView struct {
	ID        int64    `json:"id"`
	Name      string   `json:"name"`
	Platform  string   `json:"platform"`
	URL       string   `json:"url"`
	ChatID    string   `json:"chat_id"`
	Keyword   string   `json:"keyword"`
	Events    []string `json:"events"`
	Enabled   bool     `json:"enabled"`
	SecretSet bool     `json:"secret_set"`
	TokenSet  bool     `json:"token_set"`
	CreatedAt int64    `json:"created_at"`
	UpdatedAt int64    `json:"updated_at"`
}

func toWebhookView(w store.WebhookSubscription) webhookView {
	events := w.Events
	if events == nil {
		events = []string{}
	}
	return webhookView{
		ID: w.ID, Name: w.Name, Platform: w.Platform, URL: w.URL,
		ChatID: w.ChatID, Keyword: w.Keyword, Events: events, Enabled: w.Enabled,
		SecretSet: strings.TrimSpace(w.Secret) != "", TokenSet: strings.TrimSpace(w.Token) != "",
		CreatedAt: w.CreatedAt, UpdatedAt: w.UpdatedAt,
	}
}

type webhookInputRequest struct {
	Name     string   `json:"name"`
	Platform string   `json:"platform"`
	URL      string   `json:"url"`
	Secret   string   `json:"secret"`
	Token    string   `json:"token"`
	ChatID   string   `json:"chat_id"`
	Keyword  string   `json:"keyword"`
	Events   []string `json:"events"`
	Enabled  *bool    `json:"enabled"`
}

func (s *Service) webhookAllowPrivate() bool {
	st := s.db()
	if st == nil {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(st.Setting("webhook.allow_private", "")), "true")
}

func (s *Service) webhookAllowHTTP() bool {
	st := s.db()
	if st == nil {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(st.Setting("webhook.allow_http", "")), "true")
}

func (s *Service) webhookOptions() safehttp.Options {
	return safehttp.Options{
		AllowPrivate: s.webhookAllowPrivate(),
		AllowHTTP:    s.webhookAllowHTTP(),
		Timeout:      15 * time.Second,
		MaxRedirects: 3,
		MaxBytes:     512,
	}
}

func validateWebhookEndpoint(platform, rawURL, token, chatID string, opts safehttp.Options) error {
	rawURL = strings.TrimSpace(rawURL)
	switch platform {
	case "generic", "wecom", "dingtalk", "feishu":
		if _, err := safehttp.ValidateURL(rawURL, opts); err != nil {
			return errors.New("Webhook 地址无效：仅支持公网 HTTPS 地址")
		}
	case "telegram":
		if strings.TrimSpace(chatID) == "" {
			return errors.New("请填写 Telegram Chat ID")
		}
		if strings.TrimSpace(token) == "" && rawURL == "" {
			return errors.New("请填写 Telegram Bot Token 或自定义地址")
		}
		if rawURL != "" {
			if _, err := safehttp.ValidateURL(rawURL, opts); err != nil {
				return errors.New("Webhook 地址无效：仅支持公网 HTTPS 地址")
			}
		}
	default:
		return errors.New("不支持的 Webhook 平台")
	}
	return nil
}

func normalizeWebhookInput(w http.ResponseWriter, r *http.Request, existing *store.WebhookSubscription, allowPrivate, allowHTTP bool) (store.WebhookInput, bool) {
	var req webhookInputRequest
	if !httpx.DecodeJSON(w, r, &req, 64<<10) {
		return store.WebhookInput{}, false
	}
	in := store.WebhookInput{
		Name:     strings.TrimSpace(req.Name),
		Platform: strings.ToLower(strings.TrimSpace(req.Platform)),
		URL:      strings.TrimSpace(req.URL),
		Secret:   strings.TrimSpace(req.Secret),
		Token:    strings.TrimSpace(req.Token),
		ChatID:   strings.TrimSpace(req.ChatID),
		Keyword:  strings.TrimSpace(req.Keyword),
		Events:   make([]string, 0, len(req.Events)),
	}
	if req.Enabled != nil {
		in.Enabled = *req.Enabled
	} else if existing != nil {
		in.Enabled = existing.Enabled
	} else {
		in.Enabled = true
	}
	if in.Name == "" {
		httpx.WriteFail(w, http.StatusBadRequest, "invalid_name", "请填写名称")
		return store.WebhookInput{}, false
	}
	if len([]rune(in.Name)) > 80 {
		httpx.WriteFail(w, http.StatusBadRequest, "invalid_name", "名称不能超过 80 个字符")
		return store.WebhookInput{}, false
	}
	if !webhookPlatforms[in.Platform] {
		httpx.WriteFail(w, http.StatusBadRequest, "invalid_platform", "不支持的 Webhook 平台")
		return store.WebhookInput{}, false
	}
	if len([]rune(in.Keyword)) > 100 || len(in.ChatID) > 100 {
		httpx.WriteFail(w, http.StatusBadRequest, "invalid_request", "字段长度超出限制")
		return store.WebhookInput{}, false
	}
	seen := map[string]bool{}
	for _, raw := range req.Events {
		event := strings.TrimSpace(raw)
		if event == "" || seen[event] {
			continue
		}
		if !webhookEventAllowed(event) {
			httpx.WriteFail(w, http.StatusBadRequest, "invalid_event", "包含不支持的事件类型")
			return store.WebhookInput{}, false
		}
		seen[event] = true
		in.Events = append(in.Events, event)
	}
	if len(in.Events) == 0 {
		httpx.WriteFail(w, http.StatusBadRequest, "empty_events", "请至少选择一个触发事件")
		return store.WebhookInput{}, false
	}
	if existing != nil {
		if in.Secret == "" {
			in.Secret = existing.Secret
		}
		if in.Token == "" {
			in.Token = existing.Token
		}
		if in.URL == "" && !(in.Platform == "telegram" && in.Token != "") {
			in.URL = existing.URL
		}
	}
	opts := safehttp.Options{AllowPrivate: allowPrivate, AllowHTTP: allowHTTP, Timeout: 15 * time.Second}
	if err := validateWebhookEndpoint(in.Platform, in.URL, in.Token, in.ChatID, opts); err != nil {
		httpx.WriteFail(w, http.StatusBadRequest, "invalid_url", err.Error())
		return store.WebhookInput{}, false
	}
	return in, true
}

func (s *Service) HandleList(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	items, err := st.ListWebhooks(r.Context())
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	views := make([]webhookView, 0, len(items))
	for _, item := range items {
		views = append(views, toWebhookView(item))
	}
	httpx.WriteOK(w, map[string]any{
		"webhooks":      views,
		"events":        webhookEventNames,
		"allow_private": s.webhookAllowPrivate(),
		"allow_http":    s.webhookAllowHTTP(),
	}, nil)
}

func (s *Service) HandleCreate(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	in, ok := normalizeWebhookInput(w, r, nil, s.webhookAllowPrivate(), s.webhookAllowHTTP())
	if !ok {
		return
	}
	item, err := st.CreateWebhook(r.Context(), in)
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	httpx.WriteCreated(w, map[string]any{"webhook": toWebhookView(*item)})
}

func (s *Service) HandleUpdate(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.BadRequest(w, "Webhook ID 无效")
		return
	}
	existing, err := st.GetWebhook(r.Context(), id)
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	in, ok := normalizeWebhookInput(w, r, existing, s.webhookAllowPrivate(), s.webhookAllowHTTP())
	if !ok {
		return
	}
	item, err := st.UpdateWebhook(r.Context(), id, in)
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	httpx.WriteOK(w, map[string]any{"webhook": toWebhookView(*item)}, nil)
}

func (s *Service) HandleDelete(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.BadRequest(w, "Webhook ID 无效")
		return
	}
	if err := st.DeleteWebhook(r.Context(), id); err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	httpx.WriteOK(w, map[string]any{"deleted": true}, nil)
}

func (s *Service) HandleToggle(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.BadRequest(w, "Webhook ID 无效")
		return
	}
	var req struct {
		Enabled *bool `json:"enabled"`
	}
	if !httpx.DecodeJSON(w, r, &req, 4096) {
		return
	}
	if req.Enabled == nil {
		httpx.BadRequest(w, "缺少 enabled 字段")
		return
	}
	item, err := st.SetWebhookEnabled(r.Context(), id, *req.Enabled)
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	httpx.WriteOK(w, map[string]any{"webhook": toWebhookView(*item)}, nil)
}

func (s *Service) HandleDeliveries(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.BadRequest(w, "Webhook ID 无效")
		return
	}
	if _, err := st.GetWebhook(r.Context(), id); err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	items, err := st.ListWebhookDeliveries(r.Context(), id, httpx.QueryInt(r, "limit", 50, 1, 200))
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	httpx.WriteOK(w, map[string]any{"deliveries": items}, nil)
}

func (s *Service) webhookSenderForEndpoint(allowPrivate, allowHTTP bool) *webhook.Sender {
	client := safehttp.NewClient(safehttp.Options{
		AllowPrivate: allowPrivate,
		AllowHTTP:    allowHTTP,
		Timeout:      15 * time.Second,
		MaxRedirects: 3,
		MaxBytes:     512,
	})
	return webhook.NewSender(client, version.Version)
}

func storeWebhookToSender(sub store.WebhookSubscription) webhook.Subscription {
	return webhook.Subscription{
		ID: sub.ID, Name: sub.Name, Platform: webhook.Platform(sub.Platform),
		URL: sub.URL, Secret: sub.Secret, Token: sub.Token,
		ChatID: sub.ChatID, Keyword: sub.Keyword, Events: sub.Events, Enabled: sub.Enabled,
	}
}

func webhookErrorMessage(err error, result webhook.DeliveryResult) string {
	if result.Error != "" {
		return result.Error
	}
	if err != nil {
		return err.Error()
	}
	return ""
}

func (s *Service) HandleTest(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	id, ok := httpx.PathID(r, "id")
	if !ok {
		httpx.BadRequest(w, "Webhook ID 无效")
		return
	}
	sub, err := st.GetWebhook(r.Context(), id)
	if err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	sender := s.webhookSenderForEndpoint(s.webhookAllowPrivate(), s.webhookAllowHTTP())
	result, sendErr := sender.SendTest(r.Context(), storeWebhookToSender(*sub))
	_ = st.RecordWebhookDelivery(r.Context(), sub.ID, "webhook.test", result.OK,
		result.StatusCode, int(result.DurationMS), maxInt(result.Attempts, 1),
		webhookErrorMessage(sendErr, result))
	if !result.OK {
		httpx.WriteFail(w, http.StatusBadGateway, "webhook_test_failed", "测试发送失败："+webhookErrorMessage(sendErr, result))
		return
	}
	httpx.WriteOK(w, map[string]any{
		"ok": true, "status_code": result.StatusCode, "duration_ms": result.DurationMS,
		"attempts": result.Attempts,
	}, nil)
}

const (
	webhookWorkerCount      = 4
	webhookJobLeaseSeconds  = 120
	webhookMaxAttempts      = 4
	defaultWebhookRetryBase = 30 * time.Second
	webhookPollInterval     = 2 * time.Second
	webhookDeliveryTimeout  = 30 * time.Second

	// Exported defaults for the server's worker lifecycle wiring.
	DefaultWebhookRetryBase = defaultWebhookRetryBase
	WebhookWorkerCount      = webhookWorkerCount
)

// dispatchWebhook persists a delivery job for every matching enabled
// subscription and wakes the workers. Delivery happens asynchronously; the
// caller only pays for the fast local inserts. Event data never includes
// subscription secrets or tokens.
func (s *Service) Dispatch(event string, data map[string]any) {
	if s.deps.Gate != nil && !s.deps.Gate() {
		return
	}
	st := s.db()
	if st == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	subs, err := st.ListWebhooks(ctx)
	if err != nil {
		return
	}
	payload, err := json.Marshal(data)
	if err != nil {
		return
	}
	now := time.Now().Unix()
	queued := false
	for _, sub := range subs {
		if !webhookMatches(sub, event) {
			continue
		}
		if _, err := st.EnqueueWebhookJob(ctx, sub.ID, event, string(payload), now); err != nil {
			slog.Warn("webhook enqueue failed", "event", event, "subscription_id", sub.ID, "err", err)
			continue
		}
		queued = true
	}
	if queued {
		s.Wake()
	}
}

func (s *Service) Wake() {
	if s.wake == nil {
		return
	}
	for i := 0; i < webhookWorkerCount; i++ {
		select {
		case s.wake <- struct{}{}:
		default:
			return
		}
	}
}

func (s *Service) RetryDelay(attempt int) time.Duration {
	var base time.Duration
	if s.deps.RetryBase != nil {
		base = s.deps.RetryBase()
	}
	if base <= 0 {
		base = defaultWebhookRetryBase
	}
	if attempt <= 1 {
		return base
	}
	delay := base
	for i := 1; i < attempt; i++ {
		if delay >= time.Hour {
			return time.Hour
		}
		delay *= 2
	}
	if delay > time.Hour {
		return time.Hour
	}
	return delay
}

func webhookRetryable(result webhook.DeliveryResult, err error) bool {
	if err == nil || result.OK || result.Attempts == 0 {
		return false
	}
	return result.StatusCode == 0 || result.StatusCode == http.StatusTooManyRequests || result.StatusCode >= 500
}

func (s *Service) Drain(ctx context.Context) {
	for {
		if ctx.Err() != nil {
			return
		}
		st := s.db()
		if st == nil {
			return
		}
		job, err := st.ClaimDueWebhookJob(ctx, time.Now().Unix(), webhookJobLeaseSeconds)
		if err != nil {
			if ctx.Err() == nil {
				slog.Warn("webhook claim failed", "err", err)
			}
			return
		}
		if job == nil {
			return
		}
		s.deliverWebhookJob(ctx, st, job)
	}
}

func (s *Service) deliverWebhookJob(ctx context.Context, st *store.Store, job *store.WebhookJob) {
	release := func() {
		bg, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = st.ReleaseWebhookJob(bg, job.ID)
	}
	complete := func() {
		bg, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = st.CompleteWebhookJob(bg, job.ID)
	}
	recordFailure := func(attempts, durationMS int, statusCode int, message string) {
		bg, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = st.RecordWebhookDelivery(bg, job.SubscriptionID, job.Event, false, statusCode, durationMS, attempts, message)
	}
	finishTerminal := func(attempts int, result webhook.DeliveryResult, sendErr error) {
		bg, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = st.RecordWebhookDelivery(bg, job.SubscriptionID, job.Event, result.OK, result.StatusCode,
			int(result.DurationMS), attempts, webhookErrorMessage(sendErr, result))
		_ = st.CompleteWebhookJob(bg, job.ID)
	}

	if ctx.Err() != nil {
		release()
		return
	}
	sub, err := st.GetWebhook(ctx, job.SubscriptionID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			complete()
		} else if ctx.Err() == nil {
			release()
		}
		return
	}
	if !sub.Enabled || !webhookMatches(*sub, job.Event) {
		complete()
		return
	}
	allowPrivate, allowHTTP := s.webhookAllowPrivate(), s.webhookAllowHTTP()
	opts := safehttp.Options{AllowPrivate: allowPrivate, AllowHTTP: allowHTTP, Timeout: 15 * time.Second, MaxRedirects: 3, MaxBytes: 512}
	if err := validateWebhookEndpoint(sub.Platform, sub.URL, sub.Token, sub.ChatID, opts); err != nil {
		recordFailure(job.Attempts+1, 0, 0, err.Error())
		complete()
		return
	}
	var data any
	if err := json.Unmarshal([]byte(job.Payload), &data); err != nil {
		recordFailure(job.Attempts+1, 0, 0, "Webhook 事件数据无效")
		complete()
		return
	}
	// Each scheduler attempt performs exactly one HTTP request; retries are
	// persisted so they survive restarts and respect exponential backoff.
	sender := s.webhookSenderForEndpoint(allowPrivate, allowHTTP)
	sender.MaxAttempts = 1
	jobCtx, cancel := context.WithTimeout(ctx, webhookDeliveryTimeout)
	result, sendErr := sender.Send(jobCtx, storeWebhookToSender(*sub), job.Event, data)
	cancel()
	if ctx.Err() != nil {
		release()
		return
	}
	attempts := job.Attempts + 1
	if webhookRetryable(result, sendErr) && attempts < webhookMaxAttempts {
		next := time.Now().Add(s.RetryDelay(attempts)).Unix()
		if err := st.RetryWebhookJob(ctx, job.ID, attempts, next, webhookErrorMessage(sendErr, result)); err != nil && ctx.Err() == nil {
			release()
		}
		return
	}
	finishTerminal(attempts, result, sendErr)
}

// Admin endpoint for the advanced SSRF switches. Both default to false.
func (s *Service) HandleSettings(w http.ResponseWriter, r *http.Request) {
	st := s.requireStore(w)
	if st == nil {
		return
	}
	if r.Method == http.MethodGet {
		httpx.WriteOK(w, map[string]any{
			"allow_private": s.webhookAllowPrivate(),
			"allow_http":    s.webhookAllowHTTP(),
			"events":        webhookEventNames,
		}, nil)
		return
	}
	var req struct {
		AllowPrivate bool `json:"allow_private"`
		AllowHTTP    bool `json:"allow_http"`
	}
	if !httpx.DecodeJSON(w, r, &req, 4096) {
		return
	}
	values := map[string]string{
		"webhook.allow_private": strconv.FormatBool(req.AllowPrivate),
		"webhook.allow_http":    strconv.FormatBool(req.AllowHTTP),
	}
	if err := st.SetSettings(r.Context(), values); err != nil {
		httpx.WriteStoreError(w, err)
		return
	}
	httpx.WriteOK(w, map[string]any{"allow_private": req.AllowPrivate, "allow_http": req.AllowHTTP}, nil)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// Run is the worker loop for one generation. The caller resets stale job
// leases before invoking Run and cancels ctx on shutdown.
func (s *Service) Run(ctx context.Context) {
	s.Drain(ctx)
	ticker := time.NewTicker(webhookPollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.wake:
		case <-ticker.C:
		}
		s.Drain(ctx)
	}
}
