# 前端模板

Mote 采用单域名同源架构：公开页面、管理后台、API、媒体和 RSS 都由同一个 Go 进程提供。官方前端在仓库的 `frontend/`，后端通过 `//go:embed all:frontend` 把它嵌入二进制，访问 `/` 时直接托管。

## 使用官方前端

什么都不用做。初始化完成后访问 `/` 就是官方前端，API 走同源 `/api/v1`，不需要配置跨域。

## 自己写前端

前端只依赖 HTTP API。你可以替换 `frontend/` 目录中的静态文件，然后重新构建二进制：

```bash
CGO_ENABLED=0 go build -o mote ./cmd/mote
```

需要处理的接口：

- `GET /api/v1/site` 拿站点名、描述、Logo、每页数量、评论开关。
- `GET /api/v1/posts?page=&limit=`、`/api/v1/posts/{slug}`。
- `GET /api/v1/nav`（折叠 + 图标回退）。
- `GET /api/v1/ai-prompt.md` 获取完整的页面与接口说明，直接交给 AI。

所有请求都使用同源相对路径（如 `/api/v1/posts`），不要写死域名。Mote 会为公开页面注入 SSR 标题与正文；自定义前端仍可在浏览器启动后接管渲染。

## `config.js`

后端在 `/assets/config.js` 动态生成同源运行时配置：

```js
window.MOTE_CONFIG = {
  siteName: "My Site",
  description: "...",
  version: "0.4.11",
  apiTimeout: 8000,          // GET 超时（毫秒）
  snapshotUrl: "/snapshot.json"
};
```

前端读取逻辑：

```js
const cfg = window.MOTE_CONFIG || {};
const API = location.origin + "/api/v1";
```

本地开发没有 `config.js` 时同样回退到同源，因此可以直接用后端托管的前端调试。

## 官方前端约定

- 路由：`/`、`/post/{slug}`、`/page/{slug}`、`/moments`、`/nav`、`/search?q=`、`/category/{slug}`、`/tag/{slug}`、`/archive`、404。
- History API + `popstate`，站内链接拦截；公开页面刷新时由后端直接返回该页的 SSR 标题、正文和状态码，未命中返回 404。
- 首页 Hero：直接访问或刷新 `/` 显示首屏 Hero；站内点击「首页」或 Logo 进入文章列表。实现仅用当前 `history.state` 标记本次导航意图，不使用持久化 localStorage，后退/前进仍恢复对应视图。
- 瞬间时间线：按 `site.timezone` 的本地日期分组，同一天只在当天最晚一条显示日期，其余显示 `HH:mm`；不会出现重复日期或空节点。
- 客户端路由会同步 `document.title`、description、canonical、Open Graph、Twitter 与 robots meta；首屏以 SSR 注入为准。
- 文章内容用服务端返回的 `content_html`（本系统渲染，可信）；其它字段一律 `textContent`，评论绝不 `innerHTML`。
- 导航图标：优先 `icon_kind`，图片 `onerror` 回退到 `initial`。
- 主题：支持「自动（跟随系统）/ 白天 / 黑夜」三态，选择会记忆在 localStorage；自动模式实时响应 `prefers-color-scheme` 变化。
- 无框架、无 CDN、无字体文件；CSS 与 JS 都是普通静态文件。

## 资源与缓存

- `/assets/*` 由后端设置长缓存；`index.html` 不缓存。
- `/snapshot.json` 缓存 5 分钟。
- 更新前端后重新构建并重启后端即可；`index.html` 立即生效，`assets/*` 文件名不变时可能命中旧缓存，必要时改文件名或加版本查询串。

## 离线与断连

API 超过 8 秒未响应、网络断开或返回 5xx 时，前端会先读 localStorage 中最近的成功响应，再回退到同源 `snapshot.json`。首次访问且后端不可用时也能展示快照内容；离线期间每 15 秒自动探测一次 API，恢复后自动重载，详情见[离线与降级](offline.md)。

## 用 AI 重写前端

1. 打开 `https://www.example.com/api/v1/ai-prompt.md`，整段复制。
2. 在提示词末尾补一句你的偏好，例如「做成暗色杂志风」「只需要首页和文章页」。
3. 让 AI 输出完整静态项目，接口按 OpenAPI 对齐。
4. 用生成的文件替换仓库的 `frontend/`，重新构建并部署 Mote。
5. 不需要配置域名或 CORS；API 始终走当前站点的 `/api/v1`。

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

新增文件会自动包含在二进制中；`assets/config.js` 由后端运行时生成，不需要手动创建。
