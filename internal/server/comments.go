package server

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/usxs/mote/internal/store"
)

const likeVisitorCookie = "mote_like_visitor"

// likeVisitor returns a stable anonymous id for the browser and sets the
// cookie when it is missing. Only the hash is persisted.
func (s *Server) likeVisitor(w http.ResponseWriter, r *http.Request) string {
	if cookie, err := r.Cookie(likeVisitorCookie); err == nil {
		if validVisitorToken(cookie.Value) {
			return hashToken(cookie.Value)
		}
	}
	token := randomHex(16)
	http.SetCookie(w, &http.Cookie{
		Name:     likeVisitorCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   365 * 24 * 60 * 60,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   r.TLS != nil,
	})
	return hashToken(token)
}

func validVisitorToken(token string) bool {
	if len(token) != 32 {
		return false
	}
	for _, r := range token {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') && (r < 'A' || r > 'F') {
			return false
		}
	}
	return true
}

func (s *Server) momentURL(id int64) string {
	sc, _ := s.siteSettings()
	base := strings.TrimRight(sc.SiteURL, "/")
	path := "/moments#moment-" + strconv.FormatInt(id, 10)
	if base == "" {
		return path
	}
	return base + path
}

func momentNotificationTitle(moment *store.Moment) string {
	if moment == nil {
		return "瞬间"
	}
	text := strings.TrimSpace(moment.Content)
	if text == "" {
		text = "图片瞬间"
	}
	return "瞬间：" + truncateRunes(text, 40)
}

// commentNotifyTargetFor resolves the article or moment behind a comment.
func (s *Server) commentNotifyTargetFor(ctx context.Context, comment *store.Comment) (commentNotifyTarget, error) {
	if comment == nil {
		return commentNotifyTarget{}, store.ErrNotFound
	}
	if comment.MomentID != 0 {
		moment, err := s.db().GetMoment(ctx, comment.MomentID)
		if err != nil {
			return commentNotifyTarget{}, err
		}
		return commentNotifyTarget{Kind: "moment", Title: momentNotificationTitle(moment), URL: s.momentURL(moment.ID)}, nil
	}
	post, err := s.db().GetPostByID(ctx, comment.PostID)
	if err != nil {
		return commentNotifyTarget{}, err
	}
	return commentNotifyTarget{Kind: "post", Title: post.Title, URL: s.postURL(post.Slug)}, nil
}
