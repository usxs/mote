package comments

import (
	"strings"
	"unicode"
)

var coreBlockedNicknames = []string{
	"admin", "administrator", "webmaster", "站长", "管理员", "博主", "官方",
}

var exactBlockedNicknames = []string{
	"root", "moderator", "owner", "mote",
}

// NormalizeNickname folds case, full-width ASCII, zero-width characters and
// whitespace so simple impersonation attempts cannot slip through.
func NormalizeNickname(raw string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(raw) {
		switch {
		case r == '\u200b' || r == '\u200c' || r == '\u200d' || r == '\ufeff':
			continue
		case r == '\u3000' || unicode.IsSpace(r):
			continue
		case r >= '！' && r <= '～':
			r -= 0xfee0
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

// BlockedNicknameSet returns the substring and exact-match blocked name sets.
func BlockedNicknameSet(cfg Config) (core map[string]bool, exact map[string]bool) {
	core = map[string]bool{}
	exact = map[string]bool{}
	for _, term := range coreBlockedNicknames {
		core[NormalizeNickname(term)] = true
	}
	if owner := NormalizeNickname(cfg.OwnerNickname); owner != "" {
		core[owner] = true
	}
	for _, term := range exactBlockedNicknames {
		exact[NormalizeNickname(term)] = true
	}
	fields := strings.FieldsFunc(cfg.BlockedNicknames, func(r rune) bool {
		return r == '\n' || r == '\r' || r == ',' || r == '，' || r == ';' || r == '；'
	})
	for _, term := range fields {
		term = NormalizeNickname(term)
		if term == "" {
			continue
		}
		if core[term] {
			continue
		}
		exact[term] = true
	}
	return core, exact
}

// NicknameBlocked reports whether raw matches the site's blocked nicknames.
func NicknameBlocked(raw string, cfg Config) bool {
	name := NormalizeNickname(raw)
	if name == "" {
		return true
	}
	core, exact := BlockedNicknameSet(cfg)
	for term := range core {
		if strings.Contains(name, term) {
			return true
		}
	}
	return exact[name]
}
