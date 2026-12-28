package model

// IndexNowQueueItem is a URL waiting to be submitted to IndexNow.
type IndexNowQueueItem struct {
	ID            int64  `json:"id"`
	URL           string `json:"url"`
	Attempts      int    `json:"attempts"`
	NextAttemptAt int64  `json:"next_attempt_at"`
	LastError     string `json:"last_error"`
	CreatedAt     int64  `json:"created_at"`
	UpdatedAt     int64  `json:"updated_at"`
}

// IndexNowLog is the most recent submission result for a URL.
type IndexNowLog struct {
	URL         string `json:"url"`
	SubmittedAt int64  `json:"submitted_at"`
	OK          bool   `json:"ok"`
	Error       string `json:"error"`
}
