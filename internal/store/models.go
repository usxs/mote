package store

// Content models. JSON field names are part of the public API contract and are
// documented in docs/API.md and api/openapi.yaml.

// Category groups posts.
type Category struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Description string `json:"description"`
	Sort        int    `json:"sort"`
	PostCount   int    `json:"post_count"`
	CreatedAt   int64  `json:"created_at"`
	UpdatedAt   int64  `json:"updated_at"`
}

// Tag is a lightweight post label.
type Tag struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Slug      string `json:"slug"`
	PostCount int    `json:"post_count,omitempty"`
	CreatedAt int64  `json:"created_at,omitempty"`
}

// Post is a long-form article.
type Post struct {
	ID             int64     `json:"id"`
	Slug           string    `json:"slug"`
	Title          string    `json:"title"`
	Excerpt        string    `json:"excerpt"`
	Content        string    `json:"content,omitempty"`
	ContentHTML    string    `json:"content_html,omitempty"`
	Cover          string    `json:"cover"`
	CategoryID     *int64    `json:"category_id"`
	Category       *Category `json:"category,omitempty"`
	Tags           []Tag     `json:"tags"`
	Status         string    `json:"status"`
	Pinned         bool      `json:"pinned"`
	AllowComments  bool      `json:"allow_comments"`
	Hidden         bool      `json:"hidden"`
	Encrypted      bool      `json:"encrypted"`
	EncHint        string    `json:"enc_hint,omitempty"`
	Locked         bool      `json:"locked,omitempty"`
	Views          int64     `json:"views"`
	PublishedAt    int64     `json:"published_at"`
	CreatedAt      int64     `json:"created_at"`
	UpdatedAt      int64     `json:"updated_at"`
	ReadingMinutes int       `json:"reading_minutes,omitempty"`
	DeletedAt      int64     `json:"deleted_at,omitempty"`
	Topics         []Topic   `json:"topics,omitempty"`
	RelatedIDs     []int64   `json:"related_ids,omitempty"`

	// Ciphertext material is never exposed through JSON. It is loaded only for
	// admin unlock and save operations.
	EncSalt string `json:"-"`
	EncIV   string `json:"-"`
	EncTag  string `json:"-"`
	EncData string `json:"-"`
}

// PostInput is the writable shape accepted by admin endpoints.
type PostInput struct {
	Slug          string   `json:"slug"`
	Title         string   `json:"title"`
	Excerpt       string   `json:"excerpt"`
	Content       string   `json:"content"`
	Cover         string   `json:"cover"`
	CategoryID    *int64   `json:"category_id"`
	Tags          []string `json:"tags"`
	Status        string   `json:"status"`
	Pinned        bool     `json:"pinned"`
	AllowComments *bool    `json:"allow_comments"`
	Hidden        bool     `json:"hidden"`
	Encrypted     bool     `json:"encrypted"`
	EncHint       string   `json:"enc_hint"`
	EncPassword   string   `json:"enc_password"`
	PublishedAt   int64    `json:"published_at"`
	TopicIDs      []int64  `json:"topic_ids"`
	RelatedIDs    []int64  `json:"related_ids"`
}

// Topic is a curated series/collection of posts.
type Topic struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Description string `json:"description"`
	Sort        int    `json:"sort"`
	PostCount   int    `json:"post_count,omitempty"`
	CreatedAt   int64  `json:"created_at"`
	UpdatedAt   int64  `json:"updated_at"`
}

// TopicInput is the writable topic shape.
type TopicInput struct {
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Description string `json:"description"`
	Sort        int    `json:"sort"`
}

// ContentRevision stores one history snapshot of a post or page.
type ContentRevision struct {
	ID         int64  `json:"id"`
	TargetType string `json:"target_type"`
	TargetID   int64  `json:"target_id"`
	Title      string `json:"title"`
	Payload    string `json:"-"`
	CreatedAt  int64  `json:"created_at"`
}

// LinkCheckResult is one broken-link check finding.
type LinkCheckResult struct {
	ID         int64  `json:"id"`
	TargetType string `json:"target_type"` // internal or external
	URL        string `json:"url"`
	Status     string `json:"status"` // broken or ok
	StatusCode int    `json:"status_code,omitempty"`
	Error      string `json:"error,omitempty"`
	CheckedAt  int64  `json:"checked_at"`
}

// Redirect maps an old site path to a current internal path.
type Redirect struct {
	ID        int64  `json:"id"`
	Source    string `json:"source"`
	Target    string `json:"target"`
	Auto      bool   `json:"auto"`
	Hits      int64  `json:"hits"`
	LastHitAt int64  `json:"last_hit_at"`
	CreatedAt int64  `json:"created_at"`
	UpdatedAt int64  `json:"updated_at"`
}

// Moment is a short, social-style update.
type Moment struct {
	ID                  int64    `json:"id"`
	Content             string   `json:"content,omitempty"`
	ContentHTML         string   `json:"content_html,omitempty"`
	Images              []string `json:"images"`
	Status              string   `json:"status"`
	CreatedAt           int64    `json:"created_at"`
	UpdatedAt           int64    `json:"updated_at"`
	LikeCount           int64    `json:"like_count"`
	CommentCount        int64    `json:"comment_count"`
	PendingCommentCount int64    `json:"pending_comment_count,omitempty"`
	Liked               bool     `json:"liked,omitempty"`
	Pinned              bool     `json:"pinned"`
	Hidden              bool     `json:"hidden"`
	DeletedAt           int64    `json:"deleted_at,omitempty"`
}

// MomentInput is the writable moment shape.
type MomentInput struct {
	Content string   `json:"content"`
	Images  []string `json:"images"`
	Status  string   `json:"status"`
	Pinned  bool     `json:"pinned"`
	Hidden  bool     `json:"hidden"`
}

// Page is a standalone page such as About or Contact.
type Page struct {
	ID          int64  `json:"id"`
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	Content     string `json:"content,omitempty"`
	ContentHTML string `json:"content_html,omitempty"`
	Status      string `json:"status"`
	Pinned      bool   `json:"pinned"`
	Hidden      bool   `json:"hidden"`
	DeletedAt   int64  `json:"deleted_at,omitempty"`
	CreatedAt   int64  `json:"created_at"`
	UpdatedAt   int64  `json:"updated_at"`
}

// PageInput is the writable page shape.
type PageInput struct {
	Slug    string `json:"slug"`
	Title   string `json:"title"`
	Content string `json:"content"`
	Status  string `json:"status"`
	Pinned  bool   `json:"pinned"`
	Hidden  bool   `json:"hidden"`
}

// NavGroup is a collapsible folder on the navigation page.
type NavGroup struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Slug        string    `json:"slug"`
	Description string    `json:"description"`
	Sort        int       `json:"sort"`
	Collapsed   bool      `json:"collapsed"`
	Items       []NavItem `json:"items,omitempty"`
	ItemCount   int       `json:"item_count,omitempty"`
	CreatedAt   int64     `json:"created_at"`
	UpdatedAt   int64     `json:"updated_at"`
}

// NavItem is a link inside a navigation group. Icon resolution happens in the
// API layer: custom icon -> site favicon.ico -> name initial.
type NavItem struct {
	ID          int64  `json:"id"`
	GroupID     int64  `json:"group_id"`
	Name        string `json:"name"`
	URL         string `json:"url"`
	Icon        string `json:"icon"`
	Description string `json:"description"`
	Sort        int    `json:"sort"`
	CreatedAt   int64  `json:"created_at"`
	UpdatedAt   int64  `json:"updated_at"`
}

// NavGroupInput is the writable group shape.
type NavGroupInput struct {
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Description string `json:"description"`
	Sort        int    `json:"sort"`
	Collapsed   bool   `json:"collapsed"`
}

// NavItemInput is the writable item shape.
type NavItemInput struct {
	GroupID     int64  `json:"group_id"`
	Name        string `json:"name"`
	URL         string `json:"url"`
	Icon        string `json:"icon"`
	Description string `json:"description"`
	Sort        int    `json:"sort"`
}

// NavReorder carries the visual order from the drag-and-drop editor.
type NavReorder struct {
	GroupIDs []int64 `json:"group_ids"`
	ItemIDs  []int64 `json:"item_ids"`
}

// Comment is a public comment or a pending submission. A comment targets
// either a post or a moment; exactly one of PostID/MomentID is set.
type Comment struct {
	ID            int64  `json:"id"`
	PostID        int64  `json:"post_id,omitempty"`
	MomentID      int64  `json:"moment_id,omitempty"`
	TargetType    string `json:"target_type,omitempty"`
	PostTitle     string `json:"post_title,omitempty"`
	PostSlug      string `json:"post_slug,omitempty"`
	MomentPreview string `json:"moment_preview,omitempty"`
	ParentID      *int64 `json:"parent_id"`
	Name          string `json:"name"`
	Email         string `json:"email,omitempty"`
	Content       string `json:"content"`
	Status        string `json:"status"`
	IsOwner       bool   `json:"is_owner"`
	IP            string `json:"ip,omitempty"`
	UserAgent     string `json:"user_agent,omitempty"`
	CreatedAt     int64  `json:"created_at"`
}

// CommentInput is a public submission.
type CommentInput struct {
	PostID   int64  `json:"-"`
	MomentID int64  `json:"-"`
	ParentID *int64 `json:"parent_id"`
	Name     string `json:"name"`
	Email    string `json:"email"`
	Content  string `json:"content"`
}

// Media is an uploaded file.
type MediaVariant struct {
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Path   string `json:"path"`
	Size   int64  `json:"size"`
}

type Media struct {
	ID        int64          `json:"id"`
	Path      string         `json:"path"`
	Filename  string         `json:"filename"`
	MIME      string         `json:"mime"`
	Size      int64          `json:"size"`
	Width     int            `json:"width,omitempty"`
	Height    int            `json:"height,omitempty"`
	Variants  []MediaVariant `json:"variants,omitempty"`
	Thumbnail string         `json:"thumbnail,omitempty"`
	GroupID   int64          `json:"group_id"`
	GroupUUID string         `json:"group_uuid,omitempty"`
	Alt       string         `json:"alt,omitempty"`
	CreatedAt int64          `json:"created_at"`
}

// MediaGroup is a folder-like bucket for uploaded media. UUID doubles as the
// public path segment; the built-in default group uses the reserved value
// "default".
type MediaGroup struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	UUID      string `json:"uuid"`
	IsDefault bool   `json:"is_default"`
	Count     int64  `json:"count"`
	CreatedAt int64  `json:"created_at"`
	UpdatedAt int64  `json:"updated_at"`
}

// Admin is the single-site administrator account.
type Admin struct {
	ID            int64  `json:"id"`
	Username      string `json:"username"`
	PasswordHash  string `json:"-"`
	TOTPSecret    string `json:"-"`
	TOTPEnabled   bool   `json:"totp_enabled"`
	RecoveryCodes string `json:"-"`
	CreatedAt     int64  `json:"created_at"`
	UpdatedAt     int64  `json:"updated_at"`
}

// WebAuthnCredential stores one passkey. Data holds the serialised
// webauthn.Credential (public key, counter, flags) as JSON; CredentialID is the
// base64url raw credential id used for lookups.
type WebAuthnCredential struct {
	ID           int64  `json:"id"`
	AdminID      int64  `json:"-"`
	Name         string `json:"name"`
	CredentialID string `json:"credential_id"`
	Data         string `json:"-"`
	SignCount    int64  `json:"sign_count"`
	CreatedAt    int64  `json:"created_at"`
	LastUsedAt   int64  `json:"last_used_at"`
}

// Session is a browser login session (token hashes only).
type Session struct {
	TokenHash  string `json:"-"`
	AdminID    int64  `json:"-"`
	Name       string `json:"name"`
	IP         string `json:"ip"`
	UserAgent  string `json:"user_agent"`
	CreatedAt  int64  `json:"created_at"`
	LastSeenAt int64  `json:"last_seen_at"`
	ExpiresAt  int64  `json:"expires_at"`
	Current    bool   `json:"current,omitempty"`
}

// API key kinds keep ordinary admin API keys separate from credentials minted
// by mobile app pairing.
const (
	APIKeyKindAPI = "api"
	APIKeyKindApp = "app"
)

// APIKey is a machine credential for the admin API.
type APIKey struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	Prefix         string `json:"prefix"`
	KeyHash        string `json:"-"`
	Scope          string `json:"scope"`
	Kind           string `json:"kind"`
	CreatedAt      int64  `json:"created_at"`
	LastUsedAt     int64  `json:"last_used_at"`
	LastUsedIP     string `json:"last_used_ip"`
	LastUsedDevice string `json:"last_used_device"`
}

// PageMeta is pagination metadata returned with list endpoints.
type PageMeta struct {
	Page       int `json:"page"`
	Limit      int `json:"limit"`
	Total      int `json:"total"`
	TotalPages int `json:"total_pages"`
}

// ListOptions is shared by public and admin list endpoints.
type ListOptions struct {
	Page        int
	Limit       int
	Query       string
	Status      string
	Category    string   // category slug
	Tag         string   // legacy single tag slug
	Tags        []string // tag slugs that must all match (AND)
	Topic       string   // topic slug
	WithContent bool     // include rendered content (feeds, exports)
	DeletedOnly bool     // recycle-bin listing (posts only)
}

// Stats powers the admin dashboard.
type Stats struct {
	Posts           int64 `json:"posts"`
	Drafts          int64 `json:"drafts"`
	Moments         int64 `json:"moments"`
	Pages           int64 `json:"pages"`
	Categories      int64 `json:"categories"`
	Tags            int64 `json:"tags"`
	NavGroups       int64 `json:"nav_groups"`
	NavItems        int64 `json:"nav_items"`
	CommentsPending int64 `json:"comments_pending"`
	Comments        int64 `json:"comments"`
	Media           int64 `json:"media"`
}

// Link is a friendly-link application or published entry. Email is only ever
// returned to administrators.
type Link struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	URL         string `json:"url"`
	Icon        string `json:"icon"`
	Email       string `json:"email,omitempty"`
	Description string `json:"description"`
	Status      string `json:"status"`
	SortOrder   int    `json:"sort_order"`
	CreatedAt   int64  `json:"created_at"`
	UpdatedAt   int64  `json:"updated_at"`
}

// PublicLink is the redacted shape served on the public site.
type PublicLink struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	URL         string `json:"url"`
	Icon        string `json:"icon"`
	Description string `json:"description"`
	SortOrder   int    `json:"sort_order"`
	CreatedAt   int64  `json:"created_at"`
}

// LinkInput is the writable link shape.
type LinkInput struct {
	Name        string `json:"name"`
	URL         string `json:"url"`
	Icon        string `json:"icon"`
	Email       string `json:"email"`
	Description string `json:"description"`
	Status      string `json:"status"`
	SortOrder   int    `json:"sort_order"`
}

// Monitor is one HTTP availability check target.
type Monitor struct {
	ID            int64   `json:"id"`
	Name          string  `json:"name"`
	URL           string  `json:"url"`
	IntervalSec   int     `json:"interval_sec"`
	TimeoutSec    int     `json:"timeout_sec"`
	Enabled       bool    `json:"enabled"`
	LastStatus    int     `json:"last_status"`
	IsUp          bool    `json:"is_up"`
	LastLatencyMS int64   `json:"last_latency_ms"`
	LastCheckedAt int64   `json:"last_checked_at"`
	CreatedAt     int64   `json:"created_at"`
	UpdatedAt     int64   `json:"updated_at"`
	Uptime24h     float64 `json:"uptime_24h"`
	Uptime7d      float64 `json:"uptime_7d"`
	Recent        []int   `json:"recent,omitempty"`
}

// MonitorInput is the writable monitor shape.
type MonitorInput struct {
	Name        string `json:"name"`
	URL         string `json:"url"`
	IntervalSec int    `json:"interval_sec"`
	TimeoutSec  int    `json:"timeout_sec"`
	Enabled     bool   `json:"enabled"`
}

// MonitorLog is one check result.
type MonitorLog struct {
	ID         int64  `json:"id"`
	MonitorID  int64  `json:"monitor_id"`
	StatusCode int    `json:"status_code"`
	IsUp       bool   `json:"is_up"`
	LatencyMS  int64  `json:"latency_ms"`
	ErrorMsg   string `json:"error_msg"`
	CheckedAt  int64  `json:"checked_at"`
}

// MonitorUptime aggregates availability for the statistics dashboard.
type MonitorUptime struct {
	TotalChecks int64   `json:"total_checks"`
	UpChecks    int64   `json:"up_checks"`
	Uptime      float64 `json:"uptime"`
	AvgLatency  float64 `json:"avg_latency_ms"`
}

// InsightTotals are the headline numbers of the local statistics dashboard.
type InsightTotals struct {
	Posts       int64 `json:"posts"`
	Words       int64 `json:"words"`
	Categories  int64 `json:"categories"`
	Tags        int64 `json:"tags"`
	Comments    int64 `json:"comments"`
	Links       int64 `json:"links"`
	Views       int64 `json:"views"`
	Drafts      int64 `json:"drafts"`
	Media       int64 `json:"media"`
	MonitorUp   int64 `json:"monitor_up"`
	MonitorDown int64 `json:"monitor_down"`
}

// MonthCount is a monthly post count bucket.
type MonthCount struct {
	Month string `json:"month"`
	Count int64  `json:"count"`
}

// YearCount is a yearly post count bucket.
type YearCount struct {
	Year  int   `json:"year"`
	Count int64 `json:"count"`
}

// NameCount is a generic label/count row used by distributions and rankings.
type NameCount struct {
	Name  string `json:"name"`
	Count int64  `json:"count"`
}

// TopPost is an article ranking row.
type TopPost struct {
	ID       int64  `json:"id"`
	Title    string `json:"title"`
	Slug     string `json:"slug"`
	Views    int64  `json:"views"`
	Comments int64  `json:"comments"`
}

// TopCommenter is an active commenter ranking row.
type TopCommenter struct {
	Name  string `json:"name"`
	Count int64  `json:"count"`
}

// Insights aggregates all local statistics for the admin dashboard.
type Insights struct {
	Totals        InsightTotals  `json:"totals"`
	Monthly       []MonthCount   `json:"monthly"`
	Yearly        []YearCount    `json:"yearly"`
	Categories    []NameCount    `json:"categories"`
	Tags          []NameCount    `json:"tags"`
	TopPosts      []TopPost      `json:"top_posts"`
	TopCommented  []TopPost      `json:"top_commented"`
	TopCommenters []TopCommenter `json:"top_commenters"`
	Monitor       MonitorUptime  `json:"monitor"`
}

// SearchResult is a mixed search hit for the public site.
type SearchResult struct {
	Type      string `json:"type"` // post | page | moment | nav
	Title     string `json:"title"`
	Slug      string `json:"slug,omitempty"`
	URL       string `json:"url,omitempty"`
	Excerpt   string `json:"excerpt"`
	Group     string `json:"group,omitempty"`
	CreatedAt int64  `json:"created_at,omitempty"`
}

// ArchiveBucket is a year/month counter for the archive page.
type ArchiveBucket struct {
	Year  int `json:"year"`
	Month int `json:"month"`
	Count int `json:"count"`
}

// NotificationTemplate stores one editable email and Bark notification scene.
type NotificationTemplate struct {
	Scene     string `json:"scene"`
	Subject   string `json:"subject"`
	HTML      string `json:"html"`
	BarkTitle string `json:"bark_title"`
	BarkBody  string `json:"bark_body"`
	BarkGroup string `json:"bark_group"`
	BarkIcon  string `json:"bark_icon"`
	BarkSound string `json:"bark_sound"`
	UpdatedAt int64  `json:"updated_at"`
}
