# 离线与错误处理

Mote 的公开页面是服务端渲染的 MPA。页面正文、标题和状态码都在 HTTP 响应里，不依赖浏览器先请求 API。因此“API 挂了，页面被 JS 替换成加载失败”这种情况不会再发生。

## 请求失败时会发生什么

| 场景 | 响应 |
| --- | --- |
| 文章/页面不存在 | `404`，渲染 `error.html` |
| 私有站点访问公开页 | `401`，渲染 `error.html` |
| 数据库不可用、查询超时 | `503`，渲染 `error.html` |
| 服务端未知错误 | `500`，渲染 `error.html` |
| 请求超时/限流 | `408`、`425`、`429`，渲染 `error.html` |
| Cloudflare Tunnel 断开 | Cloudflare 返回 `502/503/504`，HTML 本身不可用 |

错误页统一带：

- `Cache-Control: no-store`
- `X-Robots-Tag: noindex, nofollow`
- 不加载 `assets/app.js`
- 不请求公开 API

所以搜索结果不会再把“加载失败”当成正常页面收录。

## 主题错误页

主题可以提供 `error.html`，用服务端占位符显示站点名和错误信息：

```html
<p>HTTP {{MOTE_ERROR_CODE}}</p>
<h1>{{MOTE_ERROR_TITLE}}</h1>
<p>{{MOTE_ERROR_MESSAGE}}</p>
```

没有 `error.html` 时使用内置错误页。占位符由服务端 HTML 转义；错误页不要依赖 API。

## 交互请求的本地缓存

页面正文不走 API，但评论、解锁等交互请求仍可能使用 `localStorage` 中最近一次成功响应作为提示，避免重复等待。这只是交互层的降级，不会覆盖服务端返回的正文，也不会把错误页变成 200。

如果主题自己实现交互缓存，应遵守：

- 只缓存成功的 GET；
- 401、403、404 不降级；
- 缓存内容只用于对应组件，不修改 `<title>`、meta 或 `#main`；
- 网络恢复后重新请求并以服务端结果为准。

## 断网与 Cloudflare

如果 HTML 已经加载，断网后点击站内链接会由浏览器显示网络错误；刷新时如果 Cloudflare Tunnel 断开，Cloudflare 会返回自己的 502/503/504 页面。这是单域名同源部署的边界，不应靠前端快照解决。

需要“后端完全离线也能首访”时，应在 Cloudflare 或前置 Nginx 配置静态缓存/备用页，而不是依赖浏览器存储。

## 本地验证

```bash
# 未知文章：404 + noindex
curl -i http://127.0.0.1:8787/post/not-exist

# 私有站点：401 + noindex
curl -i http://127.0.0.1:8787/

# 正常页面：200，正文已经在 HTML 里
curl -s http://127.0.0.1:8787/ | rg -n '<title>|article|post-card'
```

浏览器验证：

1. 关闭 JavaScript，刷新首页和文章页，正文仍然可见。
2. 查看源代码，`<title>`、description、canonical 和正文都存在。
3. 访问不存在的 URL，Network 面板显示 404，页面是 `error.html`。
4. 停掉数据库或后端，公开页返回 503/502，而不是 200 的“加载失败”。
