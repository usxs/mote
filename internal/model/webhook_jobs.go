package model

// WebhookJob is a persisted outbound delivery task. The worker claims a row
// with a short lease so concurrent workers never deliver the same task.
type WebhookJob struct {
	ID             int64
	SubscriptionID int64
	Event          string
	Payload        string
	Attempts       int
	NextAttemptAt  int64
	LockedUntil    int64
	LastError      string
	CreatedAt      int64
	UpdatedAt      int64
}
