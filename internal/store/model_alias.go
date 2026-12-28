package store

import "github.com/usxs/mote/internal/model"

// Type aliases keep the domain model package available through store.
type (
	Category             = model.Category
	Tag                  = model.Tag
	Post                 = model.Post
	PostInput            = model.PostInput
	ContentRevision      = model.ContentRevision
	LinkCheckResult      = model.LinkCheckResult
	Redirect             = model.Redirect
	Moment               = model.Moment
	MomentInput          = model.MomentInput
	Page                 = model.Page
	PageInput            = model.PageInput
	NavGroup             = model.NavGroup
	NavItem              = model.NavItem
	NavGroupInput        = model.NavGroupInput
	NavItemInput         = model.NavItemInput
	NavReorder           = model.NavReorder
	Comment              = model.Comment
	CommentInput         = model.CommentInput
	MediaVariant         = model.MediaVariant
	Media                = model.Media
	MediaGroup           = model.MediaGroup
	Admin                = model.Admin
	WebAuthnCredential   = model.WebAuthnCredential
	Session              = model.Session
	APIKey               = model.APIKey
	PageMeta             = model.PageMeta
	ListOptions          = model.ListOptions
	Stats                = model.Stats
	Link                 = model.Link
	PublicLink           = model.PublicLink
	LinkInput            = model.LinkInput
	Monitor              = model.Monitor
	MonitorInput         = model.MonitorInput
	MonitorLog           = model.MonitorLog
	MonitorUptime        = model.MonitorUptime
	InsightTotals        = model.InsightTotals
	MonthCount           = model.MonthCount
	YearCount            = model.YearCount
	NameCount            = model.NameCount
	TopPost              = model.TopPost
	TopCommenter         = model.TopCommenter
	Insights             = model.Insights
	SearchResult         = model.SearchResult
	ArchiveBucket        = model.ArchiveBucket
	NotificationTemplate = model.NotificationTemplate

	Subscriber          = model.Subscriber
	SubscriberFilter    = model.SubscriberFilter
	SubscriberStats     = model.SubscriberStats
	NewsletterCampaign  = model.NewsletterCampaign
	NewsletterDelivery  = model.NewsletterDelivery
	BulkResult          = model.BulkResult
	RecycleItem         = model.RecycleItem
	ContentTarget       = model.ContentTarget
	BulkTargetResult    = model.BulkTargetResult
	WebhookSubscription = model.WebhookSubscription
	WebhookInput        = model.WebhookInput
	WebhookDelivery     = model.WebhookDelivery
	WebhookJob          = model.WebhookJob
	IndexNowQueueItem   = model.IndexNowQueueItem
	IndexNowLog         = model.IndexNowLog
	AdminAccount        = model.AdminAccount
)

const (
	APIKeyKindAPI = model.APIKeyKindAPI
	APIKeyKindApp = model.APIKeyKindApp
)
