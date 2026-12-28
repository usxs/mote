package comments

import (
	"regexp"
	"strings"
	"time"
)

var commentLinkPattern = regexp.MustCompile(`(?i)(?:https?://|www\.)[^\s<>"']+`)

// ValidateSpam enforces min-fill time, blocked keywords/regex and link count.
func ValidateSpam(cfg Config, req Submission) (string, string, bool) {
	if cfg.CommentMinSeconds > 0 {
		elapsed := time.Now().Unix() - req.StartedAt
		if req.StartedAt <= 0 || elapsed < 0 || elapsed < int64(cfg.CommentMinSeconds) {
			return "rate_limited", "提交过快，请稍后再试", false
		}
	}
	content := strings.ToLower(strings.TrimSpace(req.Content))
	for _, raw := range strings.FieldsFunc(cfg.CommentKeywords, func(r rune) bool {
		return r == '\n' || r == '\r' || r == ',' || r == '，' || r == ';' || r == '；'
	}) {
		rule := strings.TrimSpace(raw)
		if rule == "" {
			continue
		}
		if strings.HasPrefix(strings.ToLower(rule), "re:") {
			re, err := regexp.Compile("(?i)" + strings.TrimSpace(rule[3:]))
			if err == nil && re.MatchString(content) {
				return "blocked_content", "评论包含不允许的内容", false
			}
			continue
		}
		if strings.Contains(content, strings.ToLower(rule)) {
			return "blocked_content", "评论包含不允许的内容", false
		}
	}
	if cfg.CommentMaxLinks > 0 {
		links := len(commentLinkPattern.FindAllStringIndex(content, -1))
		if links > cfg.CommentMaxLinks {
			return "too_many_links", "评论中的链接数量过多", false
		}
	}
	return "", "", true
}
