package model

// WebhookSubscription is an outbound notification target configured by an
// administrator. Secret and Token are never exposed over JSON APIs.
type WebhookSubscription struct {
	ID        int64    `json:"id"`
	Name      string   `json:"name"`
	Platform  string   `json:"platform"`
	URL       string   `json:"url"`
	Secret    string   `json:"-"`
	Token     string   `json:"-"`
	ChatID    string   `json:"chat_id"`
	Keyword   string   `json:"keyword"`
	Events    []string `json:"events"`
	Enabled   bool     `json:"enabled"`
	CreatedAt int64    `json:"created_at"`
	UpdatedAt int64    `json:"updated_at"`
}

// WebhookInput is the writable shape accepted when creating or updating a
// webhook subscription. Empty Secret/Token on update keeps the stored value.
type WebhookInput struct {
	Name     string
	Platform string
	URL      string
	Secret   string
	Token    string
	ChatID   string
	Keyword  string
	Events   []string
	Enabled  bool
}

// WebhookDelivery records one attempt to deliver an event to a webhook.
type WebhookDelivery struct {
	ID             int64  `json:"id"`
	SubscriptionID int64  `json:"subscription_id"`
	Event          string `json:"event"`
	OK             bool   `json:"ok"`
	StatusCode     int    `json:"status_code"`
	DurationMS     int    `json:"duration_ms"`
	Attempts       int    `json:"attempts"`
	Error          string `json:"error"`
	CreatedAt      int64  `json:"created_at"`
}
