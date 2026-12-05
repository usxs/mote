# 前端模板

Mote 的后端和前端是分离的：后端只提供 API、管理后台和 RSS 等，公开站点是一个纯静态目录。官方前端在仓库的 `frontend/`，后端会把它嵌入二进制直接托管；也可以打包成 ZIP 部署到 Cloudflare Pages。

## 两种使用方式

### 1. 内置前端（同域）

什么都不用做。初始化完成后访问 `/` 就是官方前端，API 走同源 `/api/v1`。

适合：单机部署、Nginx 反代、不想折腾 Pages。

### 2. Cloudflare Pages（前后端分离）

初始化向导最后一步下载 `mote-frontend.zip`，或调用：

```bash
curl -b cookie.txt -o mote-frontend.zip https://api.example.com/api/setup/frontend.zip
```

ZIP 内容：

```
index.html
snapshot.json       # 离线兜底快照（下载 ZIP 时实时生成）
_redirects          # /* /index.html 200，SPA 回退
_headers            # 静态资源缓存策略
functions/
  _middleware.js    # 转发 sitemap/robots 到后端（apiBase 非空时生成）
assets/
  app.js
  style.css
  config.js         # 由后端生成：window.MOTE_CONFIG = {...}
README.md
```

上传方式：

```bash
unzip mote-frontend.zip -d mote-frontend
npx wrangler pages deploy mote-frontend --project-name mote-blog
```

或在 Cloudflare Dashboard → Workers & Pages → Create → Pages → Upload assets，直接拖入解压后的目录。

### 3. 自己写前端

前端只依赖 HTTP API，任何静态托管都可以（Vercel、Netlify、GitHub Pages、对象存储）。需要处理：

- `GET /api/v1/site` 拿站点名、描述、Logo、每页数量、评论开关。
- `GET /api/v1/posts?page=&limit=`、`/api/v1/posts/{slug}`。
- `GET /api/v1/nav`（折叠 + 图标回退）。
- `GET /api/v1/ai-prompt.md` 获取完整的页面与接口说明，直接交给 AI。

跨域时后端会根据「前端域名/后端域名」自动放行；不在列表里的来源需要在后台设置 `cors_origins`。

## `config.js`

部署包中的 `assets/config.js` 由后端生成：

```js
window.MOTE_CONFIG = {
  apiBase: "https://api.example.com",
  siteName: "My Site",
  description: "...",
  frontendUrl: "https://blog.example.com",
  backendUrl: "https://api.example.com",
  version: "0.4.9",
  apiTimeout: 8000,          // GET 超时（毫秒）
  snapshotUrl: "/snapshot.json"
};
```

前端读取逻辑：

```js
const cfg = window.MOTE_CONFIG || {};
const API = (cfg.apiBase || location.origin).replace(/\/$/, "") + "/api/v1";
```

本地开发没有 `config.js` 时自动回退到同源，因此可以直接用后端托管的前端调试。

## 官方前端约定

- 路由：`/`、`/post/{slug}`、`/page/{slug}`、`/moments`、`/nav`、`/search?q=`、`/category/{slug}`、`/tag/{slug}`、`/archive`、404。
- History API + `popstate`，站内链接拦截，刷新任意路径由 Pages 的 `_redirects` 回退到 `index.html`；`functions/_middleware.js` 只拦截 sitemap/robots。
- 首页 Hero：直接访问或刷新 `/` 显示首屏 Hero；站内点击「首页」或 Logo 进入文章列表。实现仅用当前 `history.state` 标记本次导航意图，不使用持久化 localStorage，后退/前进仍恢复对应视图。
- 瞬间时间线：按 `site.timezone` 的本地日期分组，同一天只在当天最晚一条显示日期，其余显示 `HH:mm`；不会出现重复日期或空节点。
- 客户端路由会同步 `document.title`、description、canonical、Open Graph、Twitter 与 robots meta；由后端直接托管的页面以 SSR 注入为准，Pages 包保留静态通用 meta。
- 文章内容用服务端返回的 `content_html`（本系统渲染，可信）；其它字段一律 `textContent`，评论绝不 `innerHTML`。
- 导航图标：优先 `icon_kind`，图片 `onerror` 回退到 `initial`。
- 主题：跟随 `prefers-color-scheme`，可手动切换并记忆。
- 无框架、无 CDN、无字体文件；CSS 与 JS 都是普通静态文件。

## 资源与缓存

ZIP 的 `_headers` 对 `/assets/*` 设置长缓存，对 `index.html` 不缓存，对 `/snapshot.json` 缓存 5 分钟。更新前端后：

- Pages 重新部署即可；`index.html` 会立即生效，`assets/*` 文件名不变时可能命中旧缓存。
- 如需强刷，改动文件名或加版本查询串（官方模板在构建 ZIP 时未做哈希，简单场景可接受）。

## 离线与断连

API 超过 8 秒未响应、网络断开或返回 5xx 时，前端会先读 localStorage 中最近的成功响应，再回退到同源 `snapshot.json`。首次访问且后端不可用时也能展示快照内容；离线期间每 15 秒自动探测一次 API，恢复后自动重载，详情见[离线与降级](offline.md)。

## 用 AI 重写前端

1. 打开 `https://api.example.com/api/v1/ai-prompt.md`，整段复制。
2. 在提示词末尾补一句你的偏好，例如「用 Astro + Tailwind 实现」「做成暗色杂志风」「只需要首页和文章页」。
3. 让 AI 输出完整项目；接口按 OpenAPI 对齐。
4. 部署到任意静态托管，把生成的 `config.js` 里的 `apiBase` 指向后端。
5. 在后台设置里把前端域名填成新地址（用于 CORS、RSS、sitemap）。

后端不需要改任何代码。若你要发布这套前端给其他人用，欢迎在 Discussions 里分享。

## 目录结构（官方模板）

```
frontend/
├── index.html
├── snapshot.json      # 离线兜底快照
└── assets/
    ├── app.js
    └── style.css
```

后端通过 `//go:embed all:frontend` 嵌入整个目录；新增文件会自动包含在二进制和 ZIP 中（`config.js` 除外，它由 ZIP 生成）。
