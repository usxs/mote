package newsletter

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/textproto"
	"net/url"
	"strings"
	"time"

	"github.com/usxs/mote/internal/notify"
	"github.com/usxs/mote/internal/store"
)

// permanentDeliveryError reports whether an SMTP error is specific to this
// recipient (for example an unknown mailbox). Transport, timeout, and SMTP
// authentication failures are treated as temporary so the queue pauses
// instead of failing every remaining subscriber.
func permanentDeliveryError(err error) bool {
	if err == nil {
		return false
	}
	var protoErr *textproto.Error
	if errors.As(err, &protoErr) {
		if protoErr.Code >= 530 && protoErr.Code <= 539 || protoErr.Code == 421 {
			return false
		}
		return protoErr.Code >= 500 && protoErr.Code < 600
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) ||
		errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return false
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return false
	}
	lower := strings.ToLower(err.Error())
	if strings.Contains(lower, "connection reset") || strings.Contains(lower, "broken pipe") ||
		strings.Contains(lower, "connection refused") || strings.Contains(lower, "timeout") {
		return false
	}
	return true
}

// WakeWorker ensures the worker lifecycle exists and nudges the newsletter
// worker to process pending deliveries immediately.
func (s *Service) WakeWorker() {
	s.wakeWorker()
}

func sleepContext(ctx context.Context, d time.Duration) {
	if d <= 0 {
		return
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}

// ProcessQueue delivers pending campaign emails sequentially. It stops as soon
// as SMTP is unavailable or no pending deliveries remain, and is safe to call
// after a restart because pending rows are persisted.
func (s *Service) ProcessQueue(ctx context.Context) {
	st := s.db()
	if st == nil {
		return
	}
	// Deliveries left in-flight by a previous crash become failed (manual
	// retry) instead of being resent automatically.
	if n, err := st.RecoverStaleDeliveries(ctx, time.Now().UTC().Add(-10*time.Minute).Unix(), time.Now().UTC().Unix()); err != nil {
		slog.Warn("newsletter recover stale deliveries", "err", err)
	} else if n > 0 {
		slog.Warn("newsletter marked stale in-flight deliveries as failed", "count", n)
	}
	for {
		if ctx.Err() != nil {
			return
		}
		cfg := s.notifyConfig()
		if !notify.SMTPReady(cfg) {
			return
		}
		ids, err := st.ResumeSendingCampaigns(ctx)
		if err != nil {
			slog.Warn("newsletter resume", "err", err)
			return
		}
		if len(ids) == 0 {
			return
		}
		progressed := false
		for _, id := range ids {
			if ctx.Err() != nil {
				return
			}
			if s.processNextDelivery(ctx, st, cfg, id) {
				progressed = true
				sleepContext(ctx, s.delay())
			}
		}
		if !progressed {
			return
		}
	}
}

func (s *Service) processNextDelivery(ctx context.Context, st *store.Store, cfg notify.Config, campaignID int64) bool {
	pending, err := st.PendingDeliveries(ctx, campaignID, 1)
	if err != nil {
		slog.Warn("newsletter pending deliveries", "campaign_id", campaignID, "err", err)
		return false
	}
	if len(pending) == 0 {
		return false
	}
	delivery := pending[0]
	now := time.Now().UTC().Unix()
	claimed, err := st.ClaimDelivery(ctx, delivery.ID, now)
	if err != nil {
		slog.Warn("newsletter claim delivery", "delivery_id", delivery.ID, "err", err)
		return false
	}
	if !claimed {
		return true
	}
	pause := func(msg string) bool {
		if err := st.RequeueDelivery(ctx, delivery.ID, msg, time.Now().UTC().Unix()); err != nil {
			slog.Warn("newsletter requeue delivery", "delivery_id", delivery.ID, "err", err)
		}
		return false
	}
	campaign, err := st.GetCampaign(ctx, campaignID)
	if err != nil {
		return pause("活动记录暂时不可用")
	}
	base := s.baseURL()
	if base == "" {
		return pause("站点地址未配置，无法生成退订链接")
	}
	secret, err := s.Secret(ctx)
	if err != nil {
		return pause("无法生成退订链接")
	}
	subject := cleanSubject(campaign.Subject)
	if subject == "" {
		return pause("邮件主题为空")
	}
	unsubRaw := UnsubscribeToken(secret, delivery.Email)
	unsubURL := base + "/newsletter/unsubscribe?token=" + url.QueryEscape(unsubRaw)
	english := s.english()
	htmlBody := s.campaignHTML(english, subject, campaign.ContentMD, unsubURL)
	textBody := campaign.ContentMD + "\n\n" + unsubURL
	msg := notify.Message{
		To: delivery.Email, Subject: subject, HTML: htmlBody, Text: textBody,
		Headers: map[string]string{
			"List-Unsubscribe":      "<" + unsubURL + ">",
			"List-Unsubscribe-Post": "List-Unsubscribe=One-Click",
		},
	}
	sctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	err = s.sendMail(sctx, cfg, msg)
	cancel()
	now = time.Now().UTC().Unix()
	if err != nil {
		reason := sanitizeError(err, cfg)
		if !permanentDeliveryError(err) {
			slog.Warn("newsletter delivery paused after temporary error", "delivery_id", delivery.ID, "err", reason)
			return pause(reason)
		}
		if mErr := st.MarkDeliveryFailed(ctx, delivery.ID, reason, now); mErr != nil {
			slog.Warn("newsletter mark failed", "delivery_id", delivery.ID, "err", mErr)
		}
		return true
	}
	// Mark sent before moving on. Retry transient database errors; if it still
	// fails, the row stays in-flight and is not resent automatically.
	var markErr error
	for attempt := 0; attempt < 3; attempt++ {
		if markErr = st.MarkDeliverySent(ctx, delivery.ID, now); markErr == nil {
			return true
		}
		sleepContext(ctx, time.Duration(100*(attempt+1))*time.Millisecond)
		if ctx.Err() != nil {
			return false
		}
	}
	slog.Error("newsletter mark sent failed after delivery; pausing queue", "delivery_id", delivery.ID, "err", markErr)
	return false
}
