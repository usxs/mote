package server

import (
	"strings"
	"testing"

	"github.com/usxs/mote/internal/version"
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

func TestInjectBrandingFillsAssetVersion(t *testing.T) {
	tpl := []byte(`<link rel="stylesheet" href="/assets/mote/fonts/fonts.css?v={{MOTE_ASSET_VERSION}}">`)
	got := string(injectBranding(tpl, SiteConfig{Title: "Mote"}))
	want := `/assets/mote/fonts/fonts.css?v=` + version.Version
	if !strings.Contains(got, want) || strings.Contains(got, "{{MOTE_") {
		t.Fatalf("asset version placeholder not replaced: %s", got)
	}
}

func TestIndexFooterBrandingUsesSiteLogo(t *testing.T) {
	tpl := []byte(`<span class="footer-logo" id="footer-logo"{{MOTE_BRAND_LOGO_ATTR}}><img id="footer-logo-img" src="{{MOTE_BRAND_LOGO_URL}}" alt=""></span><span class="footer-mark" id="footer-mark" aria-hidden="true"{{MOTE_BRAND_MARK_ATTR}}>{{MOTE_SITE_MARK}}</span>`)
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

const testHeroTemplate = `<section class="home-hero" id="home-hero" aria-label="站点介绍">
  <a class="home-hero-logo{{MOTE_HERO_LOGO_CLASS}}" href="#home-posts" aria-label="查看文章列表">{{MOTE_HERO_LOGO_CONTENT}}</a>
  <h1 class="home-hero-title">{{MOTE_SITE_TITLE}}</h1>
  <p class="home-hero-tagline"{{MOTE_SITE_DESCRIPTION_ATTR}}>{{MOTE_SITE_DESCRIPTION}}</p>
  <a class="home-hero-scroll" href="#home-posts">向下滚动阅读</a>
</section>`

func TestSSRHomeHeroUsesSiteTitleDescriptionAndLogo(t *testing.T) {
	got := renderThemeHero([]byte(testHeroTemplate), SiteConfig{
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

	withoutLogo := renderThemeHero([]byte(testHeroTemplate), SiteConfig{Title: "Mote"})
	if !strings.Contains(withoutLogo, `class="home-hero-logo" href="#home-posts" aria-label="查看文章列表">M</a>`) {
		t.Fatalf("logo-less hero should use the site initial: %s", withoutLogo)
	}
	if strings.Contains(withoutLogo, "home-hero-logo--image") || strings.Contains(withoutLogo, "<img") {
		t.Fatalf("logo-less hero should not render an image: %s", withoutLogo)
	}
	if !strings.Contains(withoutLogo, `<p class="home-hero-tagline" hidden></p>`) {
		t.Fatalf("hero without description should hide the tagline: %s", withoutLogo)
	}
}
