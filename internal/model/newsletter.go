package model

// Subscriber is a newsletter subscriber record. Token hashes are never
// exposed over JSON APIs.
type Subscriber struct {
	ID                   int64  `json:"id"`
	Email                string `json:"email"`
	Status               string `json:"status"`
	CreatedAt            int64  `json:"created_at"`
	UpdatedAt            int64  `json:"updated_at"`
	ConfirmedAt          int64  `json:"confirmed_at"`
	UnsubscribedAt       int64  `json:"unsubscribed_at"`
	Source               string `json:"source"`
	ConfirmTokenHash     string `json:"-"`
	UnsubscribeTokenHash string `json:"-"`
	ConfirmExpiresAt     int64  `json:"-"`
}

// SubscriberFilter filters and paginates subscriber listings.
type SubscriberFilter struct {
	Status string
	Query  string
	Limit  int
	Offset int
}

// SubscriberStats summarizes subscriber counts by state.
type SubscriberStats struct {
	Pending      int `json:"pending"`
	Active       int `json:"active"`
	Unsubscribed int `json:"unsubscribed"`
	Total        int `json:"total"`
}

// NewsletterCampaign is a newsletter draft or send.
type NewsletterCampaign struct {
	ID         int64  `json:"id"`
	Subject    string `json:"subject"`
	ContentMD  string `json:"content_md"`
	Status     string `json:"status"`
	CreatedAt  int64  `json:"created_at"`
	UpdatedAt  int64  `json:"updated_at"`
	StartedAt  int64  `json:"started_at"`
	FinishedAt int64  `json:"finished_at"`
	Total      int    `json:"total"`
	Pending    int    `json:"pending"`
	Sent       int    `json:"sent"`
	Failed     int    `json:"failed"`
}

// NewsletterDelivery is one campaign delivery to a subscriber.
type NewsletterDelivery struct {
	ID           int64  `json:"id"`
	CampaignID   int64  `json:"campaign_id"`
	SubscriberID int64  `json:"subscriber_id"`
	Email        string `json:"email"`
	Status       string `json:"status"`
	Attempts     int    `json:"attempts"`
	LastError    string `json:"last_error"`
	CreatedAt    int64  `json:"created_at"`
	UpdatedAt    int64  `json:"updated_at"`
	SentAt       int64  `json:"sent_at"`
}
