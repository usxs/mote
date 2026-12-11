package server

import "testing"

func TestNicknameBlocked(t *testing.T) {
	cfg := SiteConfig{
		OwnerNickname:    "墨主",
		BlockedNicknames: "siteadmin, 官方站",
	}
	blocked := []string{"admin", "Admin", " ADMIN ", "administrator", "webmaster", "站长", "管理员", "博主", "官方", "mote", "墨主", "siteadmin", "官方站", "官方站小编", "ＡＤＭＩＮ", "ad\u200bmin", "ｍｏｔｅ"}
	for _, name := range blocked {
		if !nicknameBlocked(name, cfg) {
			t.Errorf("nicknameBlocked(%q) = false, want true", name)
		}
	}
	allowed := []string{"Alice", "小明", "MoteFan", "墨客", "Ａｌｉｃｅ"}
	for _, name := range allowed {
		if nicknameBlocked(name, cfg) {
			t.Errorf("nicknameBlocked(%q) = true, want false", name)
		}
	}
}

func TestValidVisitorToken(t *testing.T) {
	valid := []string{"0123456789abcdef0123456789abcdef", "0123456789ABCDEF0123456789ABCDEF"}
	for _, token := range valid {
		if !validVisitorToken(token) {
			t.Errorf("validVisitorToken(%q) = false, want true", token)
		}
	}
	for _, token := range []string{"", "short", "0123456789abcdef0123456789abcdeZ"} {
		if validVisitorToken(token) {
			t.Errorf("validVisitorToken(%q) = true, want false", token)
		}
	}
}
