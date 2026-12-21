# 前端模板

Mote 采用单域名同源架构：公开页面、管理后台、API、媒体和 RSS 都由同一个 Go 进程提供。公开站点是服务端渲染的 MPA，默认主题在 `frontend/`，后端通过 `//go:embed all:frontend` 嵌入二进制。

## 公开页面怎么渲染

请求 `/`、`/post/{slug}`、`/archive` 等公开路径时，Go 进程会：

1. 解析路由并加载数据；
2. 生成完整正文 HTML；
3. 注入 `frontend/index.html` 的 `<main id="main">`；
4. 注入 `<title>`、description、canonical、Open Graph、Twitter、JSON-LD；
5. 返回真实 HTTP 状态码。

浏览器拿到的是最终 HTML，不需要再执行 JS 请求页面数据。主题 JS 只做主题切换、菜单、评论、灯箱等交互增强。

## 使用官方主题

什么都不用做。初始化完成后访问 `/` 就是官方主题。

## 自己写主题

主题是静态 HTML/CSS/JS 外壳，放在 `themes/` 或替换 `frontend/` 后重新构建：

```bash
CGO_ENABLED=0 go build -o mote ./cmd/mote
```

最小要求：

- `theme.json`
- `index.html`，包含 `<!--seo:start-->...<!--seo:end-->` 和 `<main id="main">`
- 可选 `error.html`

完整规范见[主题开发](theme-development.md)。

## `config.js`

后端在 `/assets/config.js` 动态生成：

```js
window.MOTE_CONFIG = {
  siteName: "My Site",
  description: "...",
  version: "0.6.0",
  apiTimeout: 8000
};
```

前端读取：

```js
const cfg = window.MOTE_CONFIG || {};
const API = location.origin + "/api/v1";
```

没有 `config.js` 时回退到同源相对路径，因此可以直接用后端托管的前端调试。

## 官方主题约定

- 路由：`/`、`/post/{slug}`、`/page/{slug}`、`/moments`、`/nav`、`/links`、`/search?q=`、`/category/{slug}`、`/tag/{slug}`、`/archive`。
- 导航是普通 `<a href>`，不做全局 History API 拦截；刷新、前进后退由浏览器处理。
- 首屏正文、标题、description、canonical、OG、Twitter、robots 全部以服务端 HTML 为准。
- 404、401、500、503 使用独立 `error.html`，返回真实状态码，不加载 `assets/app.js`。
- 文章内容使用服务端返回的 `content_html`；主题 JS 处理其它字段时使用 `textContent`，评论绝不 `innerHTML`。
- 主题支持「自动（跟随系统）/ 白天 / 黑夜」三态，选择记忆在 localStorage。
- 无框架、无 CDN；字体由二进制自托管（见下方「字体」），不加载外部字体服务。

## 字体

内置字体文件位于 `internal/renderassets/static/fonts/`，通过共享资源路径提供：

- 样式：`/assets/mote/fonts/fonts.css?v=1.0.1`
- 字体文件：`/assets/mote/fonts/files/*.woff2`
- 许可原文：`/assets/mote/fonts/licenses/*.txt`

所有字体均采用 SIL Open Font License 1.1，可免费商用：

- 界面与中文正文：`Noto Sans SC Variable`（思源黑体）、`Inter Variable`
- 中文标题：`Smiley Sans`（得意黑）；英文标题：`Montserrat Variable`
- 阅读衬线：`Noto Serif SC Variable`（思源宋体）、`Playfair Display Variable`

公开前端、管理后台、官网、错误页、订阅结果页和邮件模板共用同一套字体栈。字体使用 `font-display: swap`；带 `v` 查询串的 `fonts.css` 与 `fonts/files/` 为长缓存 `immutable`，不带版本查询的 `fonts.css` 与许可文本为 `no-cache`。自定义主题可以直接复用这些共享资源链接；构建官网时 `scripts/build-www.sh` 会把字体目录复制到 `.www-build/assets/mote/fonts/`。

## 交互 API

页面正文不依赖 API。以下接口只用于增强：

- 评论：`/api/v1/posts/{slug}/comments`
- 解锁：`/api/v1/posts/{slug}/unlock`
- 站点配置：`/api/v1/site`
- 搜索建议：`/api/v1/search?q=`

完整契约见 `GET /api/v1/openapi.yaml`。

## 资源与缓存

- `/assets/*` 由后端设置长缓存；`index.html` 不缓存。
- `error.html` 不缓存。
- 更新前端后重新构建并重启后端；`index.html` 立即生效，`assets/*` 文件名不变时可能命中旧缓存，必要时改文件名或加版本查询串。

## 离线与错误

公开页面由服务端生成，断网或后端不可用时浏览器会显示服务端或 Cloudflare 返回的错误，而不是靠前端快照恢复。交互请求失败时，主题可以提示重试，但不要用旧数据覆盖页面正文。

详见[离线与错误处理](offline.md)。

## 目录结构

```text
frontend/
├── index.html
├── error.html
└── assets/
    ├── app.js
    └── style.css
```

`assets/config.js` 由后端运行时生成，不需要手动创建。
