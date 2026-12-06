package server

import (
	"fmt"
	"net/http"
	"strings"
)

const aiPromptTemplate = `# Mote 前端生成提示词

你是前端工程师。请为站点「%s」生成一个由 Mote 同域托管的静态前端（HTML + CSS + 原生 JavaScript，不需要构建工具）。
生成的文件放入仓库的 frontend/ 目录，重新构建二进制后即可由 Mote 直接托管。
所有请求都使用当前站点的同源 API：

- 站点地址：%s
- 站点描述：%s

## 硬性要求

1. 所有数据都来自 API，不要硬编码文章内容。
2. 请求失败、加载中、空列表都要有清晰的状态提示。
3. 移动端优先，响应式布局；支持浅色与深色（prefers-color-scheme）。
4. 使用 History API 做前端路由，页面路径保持：/、/post/{slug}、/page/{slug}、/moments、/nav、/search?q=、/category/{slug}、/tag/{slug}。
5. 导航页的分类默认折叠，展开状态存入 localStorage；每个链接图标按优先级渲染：自定义 icon → 站点 favicon.ico → 名称首字。
6. 通过 /api/v1/posts/{slug} 的 meta.comments_enabled 决定是否展示评论区；提交评论后按审稿状态提示。
7. 不要使用框架或 npm；单个 HTML 引一个 CSS 和一个 JS 即可。
8. 代码里的站点名不要写死，用 window.MOTE_CONFIG；API 一律使用同源 /api/v1，不要写死域名。
9. 可访问性：语义化标签、可见焦点、图片 alt、对比度。

## API 约定

统一响应：{"ok":true,"data":...,"meta":...}；错误：{"ok":false,"error":{"code":"...","message":"..."}}。
完整接口见 %s/api/v1/openapi.yaml 与 %s/api/v1/ai-prompt.md。

## 需要实现的页面

- 首页：文章列表（分页）、分类与标签筛选、站点简介。
- 文章页：Markdown 已渲染为 content_html，直接插入；上一篇/下一篇；相关标签；评论列表与提交表单。
- 瞬间页：时间流，图片网格。
- 独立页面：/page/{slug}。
- 导航页：分类可折叠、图标回退、搜索过滤。
- 搜索页：调用 /api/v1/search?q=。
- 归档页：按年月分组。
- 关于页脚：站点名、ICP、RSS 链接。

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
