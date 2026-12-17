package server

import (
	"os"
	"strings"
	"testing"
)

func TestInjectBrandingLogoPlaceholders(t *testing.T) {
	tpl := []byte(`<span id="brand-logo"{{MOTE_BRAND_LOGO_ATTR}}><img src="{{MOTE_BRAND_LOGO_URL}}" alt="{{MOTE_SITE_TITLE}}"></span><span id="brand-mark" aria-hidden="true"{{MOTE_BRAND_MARK_ATTR}}>{{MOTE_SITE_MARK}}</span>`)

	got := string(injectBranding(tpl, SiteConfig{Title: `A & B`}))
	for _, want := range []string{
		`id="brand-logo" hidden><img src="" alt="A &amp; B">`,
		`id="brand-mark" aria-hidden="true">A</span>`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("logo-less branding missing %q: %s", want, got)
		}
	}

	got = string(injectBranding(tpl, SiteConfig{Title: "A", Logo: "/media/logo.png?a=1&b=2"}))
	for _, want := range []string{
		`id="brand-logo"><img src="/media/logo.png?a=1&amp;b=2"`,
		`id="brand-mark" aria-hidden="true" hidden>A</span>`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("logo branding missing %q: %s", want, got)
		}
	}

	got = string(injectBranding(tpl, SiteConfig{Title: "A", Logo: "https://cdn.example.com/logo.png"}))
	if !strings.Contains(got, `src="https://cdn.example.com/logo.png"`) {
		t.Fatalf("absolute logo URL changed: %s", got)
	}
}

func TestIndexFooterBrandingUsesSiteLogo(t *testing.T) {
	tpl, err := os.ReadFile("../../frontend/index.html")
	if err != nil {
		t.Fatal(err)
	}
	got := string(injectBranding(tpl, SiteConfig{Title: "StarSpace", Logo: "/media/logo.png"}))
	for _, want := range []string{
		`class="footer-logo" id="footer-logo">`,
		`id="footer-logo-img" src="/media/logo.png" alt=""`,
		`class="footer-mark" id="footer-mark" aria-hidden="true" hidden>S</span>`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("footer logo branding missing %q", want)
		}
	}
	withoutLogo := string(injectBranding(tpl, SiteConfig{Title: "StarSpace"}))
	for _, want := range []string{
		`class="footer-logo" id="footer-logo" hidden>`,
		`class="footer-mark" id="footer-mark" aria-hidden="true">S</span>`,
	} {
		if !strings.Contains(withoutLogo, want) {
			t.Fatalf("footer fallback branding missing %q", want)
		}
	}
}

func TestSSRHomeHeroUsesSiteTitleDescriptionAndLogo(t *testing.T) {
	got := ssrHomeHero(SiteConfig{
		Title:       `A <B> & C`,
		Description: `D & E`,
		Logo:        "media/logo.png",
	})
	for _, want := range []string{
		`<section class="home-hero" id="home-hero" aria-label="站点介绍">`,
		`class="home-hero-logo home-hero-logo--image" href="#home-posts"`,
		`<img src="/media/logo.png" alt="A &lt;B&gt; &amp; C" decoding="async">`,
		`<h1 class="home-hero-title">A &lt;B&gt; &amp; C</h1>`,
		`<p class="home-hero-tagline">D &amp; E</p>`,
		`<a class="home-hero-scroll" href="#home-posts">向下滚动阅读</a>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("hero missing %q: %s", want, got)
		}
	}

	withoutLogo := ssrHomeHero(SiteConfig{Title: "Mote"})
	if !strings.Contains(withoutLogo, `class="home-hero-logo" href="#home-posts" aria-label="查看文章列表">M</a>`) {
		t.Fatalf("logo-less hero should use the site initial: %s", withoutLogo)
	}
	if strings.Contains(withoutLogo, "home-hero-logo--image") || strings.Contains(withoutLogo, "<img") {
		t.Fatalf("logo-less hero should not render an image: %s", withoutLogo)
	}
}
