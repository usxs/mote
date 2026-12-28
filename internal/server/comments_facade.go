package server

import (
	"context"
	"net/http"

	"github.com/usxs/mote/internal/server/comments"
	"github.com/usxs/mote/internal/store"
)

// publicComment and commentSubmission keep their historical shapes for tests
// and request decoding in the server package.
type publicComment = comments.PublicComment
type commentSubmission = comments.Submission

func commentsConfig(sc SiteConfig) comments.Config {
	return comments.Config{
		OwnerNickname:          sc.OwnerNickname,
		BlockedNicknames:       sc.BlockedNicknames,
		CommentsEnabled:        sc.CommentsEnabled,
		MomentsCommentsEnabled: sc.MomentsCommentsEnabled,
		CommentsModeration:     sc.CommentsModeration,
		CommentsCaptcha:        sc.CommentsCaptcha,
		CommentMinSeconds:      sc.CommentMinSeconds,
		CommentKeywords:        sc.CommentKeywords,
		CommentMaxLinks:        sc.CommentMaxLinks,
		CommentRateLimit:       sc.CommentRateLimit,
		CommentRateBurst:       sc.CommentRateBurst,
	}
}

func commentsTarget(t commentNotifyTarget) comments.Target {
	return comments.Target{Kind: t.Kind, Title: t.Title, URL: t.URL}
}

func (s *Server) commentsService() *comments.Service {
	return comments.New(comments.Deps{
		DB: s.db,
		Config: func() comments.Config {
			sc, _ := s.siteSettings()
			return commentsConfig(sc)
		},
		CaptchaMeta: func() (string, string) {
			sc, _ := s.siteSettings()
			return sc.captchaMeta()
		},
		AllowRate: func(key string) bool {
			sc, _ := s.siteSettings()
			return s.allowCommentRate(sc, key)
		},
		VerifyCaptcha: func(ctx context.Context, fields comments.CaptchaFields) (int, string, string) {
			sc, _ := s.siteSettings()
			return s.verifyPublicCaptcha(ctx, sc, captchaFields{
				CaptchaID:    fields.CaptchaID,
				CaptchaCode:  fields.CaptchaCode,
				CaptchaToken: fields.CaptchaToken,
			})
		},
		VisitorID: s.likeVisitor,
		ClientIP:  clientIP,
		TargetFor: func(ctx context.Context, comment *store.Comment) (comments.Target, error) {
			target, err := s.commentNotifyTargetFor(ctx, comment)
			return commentsTarget(target), err
		},
		NotifyNew: func(comment *store.Comment, target comments.Target) {
			s.notifyNewComment(comment, commentNotifyTarget(target))
		},
		NotifyApproved: func(comment *store.Comment, target comments.Target) {
			s.notifyCommentApproved(comment, commentNotifyTarget(target))
		},
		Dispatch: func(event string, comment *store.Comment, target comments.Target) {
			s.dispatchCommentEvent(event, comment, commentNotifyTarget(target))
		},
	})
}

func normalizeNickname(raw string) string { return comments.NormalizeNickname(raw) }

func blockedNicknameSet(sc SiteConfig) (core, exact map[string]bool) {
	return comments.BlockedNicknameSet(commentsConfig(sc))
}

func nicknameBlocked(raw string, sc SiteConfig) bool {
	return comments.NicknameBlocked(raw, commentsConfig(sc))
}

func validateCommentSpam(sc SiteConfig, req commentSubmission) (string, string, bool) {
	return comments.ValidateSpam(commentsConfig(sc), req)
}

// allowCommentRate applies configurable per-IP comment rate limits.
func (s *Server) allowCommentRate(sc SiteConfig, key string) bool {
	perMinute, burst := float64(sc.CommentRateLimit), float64(sc.CommentRateBurst)
	if perMinute < 1 {
		perMinute = 20
	}
	if burst < 1 {
		burst = 5
	}
	s.commentLimitMu.Lock()
	defer s.commentLimitMu.Unlock()
	if s.commentLimiter == nil || s.commentLimitPerMin != perMinute || s.commentLimitBurst != burst {
		s.commentLimiter = newRateLimiter(perMinute, burst)
		s.commentLimitPerMin, s.commentLimitBurst = perMinute, burst
	}
	return s.commentLimiter.allow(key)
}

func (s *Server) handlePublicComments(w http.ResponseWriter, r *http.Request) {
	s.commentsService().HandlePublicComments(w, r)
}

func (s *Server) handlePublicCommentCreate(w http.ResponseWriter, r *http.Request) {
	s.commentsService().HandlePublicCommentCreate(w, r)
}

func (s *Server) handlePublicMomentComments(w http.ResponseWriter, r *http.Request) {
	s.commentsService().HandlePublicMomentComments(w, r)
}

func (s *Server) handlePublicMomentCommentCreate(w http.ResponseWriter, r *http.Request) {
	s.commentsService().HandlePublicMomentCommentCreate(w, r)
}

func (s *Server) handleAdminListComments(w http.ResponseWriter, r *http.Request) {
	s.commentsService().HandleAdminListComments(w, r)
}

func (s *Server) handleAdminCommentReply(w http.ResponseWriter, r *http.Request) {
	s.commentsService().HandleAdminCommentReply(w, r)
}

func (s *Server) handleAdminMomentComments(w http.ResponseWriter, r *http.Request) {
	s.commentsService().HandleAdminMomentComments(w, r)
}

func (s *Server) handleAdminMomentReply(w http.ResponseWriter, r *http.Request) {
	s.commentsService().HandleAdminMomentReply(w, r)
}

func (s *Server) handleAdminUpdateComment(w http.ResponseWriter, r *http.Request) {
	s.commentsService().HandleAdminUpdateComment(w, r)
}

func (s *Server) handleAdminDeleteComment(w http.ResponseWriter, r *http.Request) {
	s.commentsService().HandleAdminDeleteComment(w, r)
}
