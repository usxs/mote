package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/usxs/mote/internal/store"
)

const (
	mobileBindWarning  = "二维码等同于超级管理员凭证，绑定过程会为 App 颁发具有超级管理员权限的个人令牌。不要分享或保存绑定二维码，并妥善保管已绑定设备。"
	mobileAppKeyPrefix = "App · "
	mobileBindNotice   = "请立刻用 Mote App 扫码绑定，此密钥只会显示一次。"
)

type mobileBindPayload struct {
	URL string `json:"url"`
	Key string `json:"key"`
}

type mobileBindResponse struct {
	URL       string        `json:"url"`
	Key       string        `json:"key"`
	APIKey    *store.APIKey `json:"api_key"`
	QRContent string        `json:"qr_content"`
	QRDataURL string        `json:"qr_data_url"`
	Notice    string        `json:"notice"`
	Warning   string        `json:"warning"`
}

// handleMobileBind creates a personal write key for the mobile app and returns
// the exact QR payload. It must be called from a browser session: an existing
// API key is not allowed to mint more credentials.
func (s *Server) handleMobileBind(w http.ResponseWriter, r *http.Request) {
	info := authFrom(r)
	if info == nil || info.Kind != authCookie {
		writeFail(w, http.StatusForbidden, "session_required", "请在浏览器会话中生成移动端绑定二维码")
		return
	}
	st := s.db()
	if st == nil {
		writeFail(w, http.StatusServiceUnavailable, "setup_required", "站点尚未初始化")
		return
	}

	sc, err := s.siteSettings()
	if err != nil {
		writeStoreError(w, err)
		return
	}
	siteURL := strings.TrimRight(strings.TrimSpace(sc.SiteURL), "/")
	if siteURL == "" {
		siteURL = requestBaseURL(r)
	}

	token := "msk_" + randomHex(24)
	prefix := token
	if len(prefix) > 12 {
		prefix = prefix[:12]
	}
	name := mobileAppKeyPrefix + time.Now().Format("2006-01-02 15:04")
	key, err := st.CreateAPIKey(r.Context(), name, prefix, hashToken(token), "write", store.APIKeyKindApp)
	if err != nil {
		writeStoreError(w, err)
		return
	}

	payload := mobileBindPayload{URL: siteURL, Key: token}
	content, err := json.Marshal(payload)
	if err != nil {
		writeFail(w, http.StatusInternalServerError, "qr_failed", "生成绑定信息失败")
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	writeCreated(w, mobileBindResponse{
		URL:       siteURL,
		Key:       token,
		APIKey:    key,
		QRContent: string(content),
		QRDataURL: qrDataURL(string(content), 320),
		Notice:    mobileBindNotice,
		Warning:   mobileBindWarning,
	})
}
