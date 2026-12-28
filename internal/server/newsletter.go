package server

import "strings"

// newsletterBrandedHTML wraps newsletter content in the same branded shell
// used by notification emails (site logo without a backing colour, site name,
// description and footer). It stays in the parent package because it composes
// the server's notification templates; the extracted newsletter service
// receives it through Deps.BrandedEmail.
func (s *Server) newsletterBrandedHTML(english bool, subject, inner string) string {
	lang := "zh-CN"
	if english {
		lang = "en"
	}
	values := s.baseTemplateValues()
	if strings.TrimSpace(values["site_url"]) == "" {
		values["site_url"] = strings.TrimRight(s.newsletterBaseURL(), "/")
	}
	values["subject"] = subject
	values["newsletter_body_html"] = inner
	return renderTemplate(emailShellFor(lang, "{{newsletter_body_html}}"), values, true)
}
