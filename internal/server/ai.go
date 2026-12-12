package server

import (
	"fmt"
	"net/http"
	"strings"
)

const aiPromptTemplate = `# Mote 主题生成提示词

你是前端工程师。请为站点「%s」生成一个由 Mote 同域托管的静态主题外壳（HTML + CSS + 原生 JavaScript，不需要构建工具）。
主题只负责布局、样式和交互增强；页面正文、标题、SEO 标签和 HTTP 状态码都由 Mote 服务端生成。

- 站点地址：%s
- 站点描述：%s

## 硬性要求

1. 不要请求 /api/v1/posts 或 /api/v1/pages 来生成首屏正文，也不要用 JS 替换 <main id="main">。
2. index.html 必须包含 <!--seo:start-->...<!--seo:end--> 和唯一的 <main id="main">；服务端会把整页内容注入 main，把 title/meta 注入 seo 区间。
3. 页面是 MPA：站内链接使用普通 <a href>，不要用 History API 接管全局路由，不要拦截所有点击。
4. 可选提供 error.html，使用 {{MOTE_ERROR_CODE}}、{{MOTE_ERROR_TITLE}}、{{MOTE_ERROR_MESSAGE}}、{{MOTE_SITE_TITLE}}、{{MOTE_SITE_MARK}}、{{MOTE_SITE_DESCRIPTION}} 占位符；错误页不要依赖 API。
5. 主题 JS 只做主题切换、移动端菜单、灯箱、代码复制、评论、解锁等增强；评论接口为 /api/v1/posts/{slug}/comments。
6. 移动端优先，响应式布局；支持浅色与深色（prefers-color-scheme）。
7. 不要使用框架或 npm；单个 HTML 引一个 CSS 和一个 JS 即可。
8. 站点名不要写死，用 window.MOTE_CONFIG；API 一律使用同源 /api/v1，不要写死域名。
9. 可访问性：语义化标签、可见焦点、图片 alt、对比度。

## 服务端注入的内容

- 首页：.home-intro、.post-list、.post-card
- 文章：<article class="article-shell" data-post-slug="...">、.article-header、.article-body
- 独立页面：.page-shell
- 瞬间：.moment-list、.moment-item
- 友链：.link-list、.link-card
- 导航：.nav-group、.nav-card
- 归档：.archive-year、.archive-item
- 搜索：.search-form、.search-results
- 状态页：.state-page、.state-code、.state-title、.state-text

请为这些类名提供完整样式。没有注入内容时，main 里可以放一个简短骨架，但它会被服务端整段替换。

## API 约定

统一响应：{"ok":true,"data":...,"meta":...}；错误：{"ok":false,"error":{"code":"...","message":"..."}}。
完整接口见 %s/api/v1/openapi.yaml 与 %s/api/v1/ai-prompt.md。

## 输出

先给文件清单与目录结构，再给每个文件的完整代码。不要省略任何一行。
`

func (s *Server) aiPromptMarkdown(r *http.Request) string {
	sc, _ := s.siteSettings()
	base := s.feedBase(r)
	return fmt.Sprintf(aiPromptTemplate, sc.Title, base, sc.Description, base, base)
}

func (s *Server) handleAIPromptMarkdown(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(s.aiPromptMarkdown(r)))
}

func (s *Server) handleAIPromptJSON(w http.ResponseWriter, r *http.Request) {
	md := s.aiPromptMarkdown(r)
	writeOK(w, map[string]any{
		"prompt":   md,
		"markdown": md,
		"site":     s.mustSitePayload(),
		"api_base": s.feedBase(r),
		"openapi":  strings.TrimRight(s.feedBase(r), "/") + "/api/v1/openapi.yaml",
	}, nil)
}

func (s *Server) mustSitePayload() map[string]any {
	sc, _ := s.siteSettings()
	return map[string]any{"title": sc.Title, "description": sc.Description}
}

func (s *Server) handleOpenAPI(w http.ResponseWriter, r *http.Request) {
	if len(s.openapi) == 0 {
		writeFail(w, http.StatusNotFound, "openapi_unavailable", "OpenAPI 文档未打包进当前构建")
		return
	}
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(s.openapi)
}
