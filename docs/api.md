# API

Mote 的接口分为三组：

| 前缀 | 认证 | 用途 |
| --- | --- | --- |
| `/api/v1` | 无（公开数据） | 站点、文章、评论、导航、搜索、RSS 辅助 |
| `/api/auth` | Cookie / 密码 | 登录、登出、改密、会话、API Key |
| `/api/admin` | 管理员会话或 API Key | 内容管理、设置、媒体、更新检查 |

完整机器可读契约：[`api/openapi.yaml`](https://github.com/usxs/mote/blob/main/api/openapi.yaml)（OpenAPI 3.1）。

## 统一信封

成功：

```json
{ "ok": true, "data": {}, "meta": {} }
```

失败：

```json
{ "ok": false, "error": { "code": "not_found", "message": "资源不存在" } }
```

HTTP 状态码同时表达语义：`400` 参数、`401` 未登录、`403` 无权限/CSRF、`404` 不存在、`409` 冲突、`413` 过大、`429` 限流、`500` 服务器错误、`503` 未初始化。

## 初始化向导接口

未初始化时提供 `/api/setup/*`（设置 `MOTE_SETUP_TOKEN` 时请求头 `X-Setup-Token` 必填，整个向导受限流保护，初始化完成后统一返回 `409 already_initialized` 且 `/setup` 路由退休为 404）：

- `GET /api/setup/status`：当前阶段 `stage`（`site` / `database` / `admin` / `theme` / `done`）、站点/数据库/管理员/主题状态与 `steps`（站点、数据库、管理员、主题）；已有可用主题时主题步骤直接标记完成。
- `POST /api/setup/site`、`POST /api/setup/database/test`、`POST /api/setup/database`：站点与数据库步骤。
- `POST /api/setup/admin`：请求体 `{username, password, defer_completion?}`。**省略 `defer_completion` 时保持旧行为**，创建管理员后立即完成初始化并返回后台 `redirect`；向导使用 `defer_completion: true`，创建并登录管理员后进入主题步骤、暂不初始化。
- `POST /api/setup/theme/official`：仅在 `stage=theme` 时可用，并要求管理员会话（第 3 步创建管理员时下发的会话 Cookie）与同源/CSRF 校验；从固定官方源 `usxs/mote-theme-folio` 的 `folio.zip` 下载并校验安装，不接受任何 URL/仓库参数。正式版 Mote 默认安装与本版本同期的固定主题 Release（构建时注入的 `ThemeVersion`；开发构建回退最新正式 Release），之后由管理员在主题管理页手动更新；无可用启用主题时自动启用，下载/校验失败返回 `502 theme_install_failed` 且不落半成品，可重试。
- `POST /api/setup/theme/upload`：仅在 `stage=theme` 时可用，同样要求管理员会话与同源/CSRF 校验；`multipart/form-data` 字段 `file` 接收本地 `.zip`（上限 30MB，支持离线），沿用主题包 Zip Slip/符号链接/数量/体积校验与原子替换，安装后无启用主题时自动启用。
- `POST /api/setup/complete`：请求体可选 `{skip_theme: true}`，同样要求管理员会话与同源/CSRF 校验。有可用主题时完成初始化并返回 `redirect: "/"`；没有主题时必须显式 `skip_theme: true`，否则 `409 theme_required`，跳过会返回主题管理页地址（默认 `/admin/#/themes`）并提示公开页在安装主题前返回 503。

后台另有 `POST /api/admin/themes/install-official`（管理员会话 + CSRF，演示模式只读禁用），使用同一固定官方源安装官方主题 Mote Folio，默认安装与当前 Mote 版本同期的固定主题 Release（开发构建回退最新正式 Release），空状态与已有主题时均可调用；无启用主题时自动启用，已有启用主题时保持当前启用（返回 `activated=false`、`active`）。无可用主题的公开页面返回 503，按站点语言提示登录管理后台 → 系统 → 主题管理安装官方主题或上传主题包，不暴露自定义 `MOTE_ADMIN_PATH`。

主题更新检查（详见 [更新检查](updates.md#主题更新检查)）：

- `GET /api/admin/themes/updates`：检查所有在 `theme.json` 声明了 `repository` 的已安装主题，比较主题 `version` 与 GitHub 最新正式 Release。返回 `{enabled, states: {<theme-id>: {id, repository, current, latest, has_update, relation, release_url, released_at, checked_at, error}}}`；`current` / `latest` 为不带 `v` 的核心版本号，`relation` 为 `update_available` / `up_to_date` / `ahead` / `no_release` / `unknown`。成功缓存 6 小时、失败 10 分钟、无正式 Release 1 小时，过期后本次 GET 自动刷新；不后台轮询、不修改主题。只需管理员读权限。
- `POST /api/admin/themes/updates/check`：需要管理员会话与 CSRF（读 API Key 不足以调用），忽略缓存强制刷新所有可检查主题并返回相同结构；演示模式只读。
- `POST /api/admin/themes/{id}/update`：仅在管理员确认后由用户手动调用，下载该主题最新正式 Release 并原子替换主题目录（保留主题设置），成功后使该主题更新缓存失效；不会自动覆盖已安装主题。

分页 `meta`：

```json
{ "pagination": { "page": 1, "limit": 10, "total": 42, "total_pages": 5 } }
```

## 认证

### 浏览器会话

```
POST /api/auth/login
Content-Type: application/json

{ "username": "admin", "password": "..." }
```

成功返回 `{admin, expires_at}` 并 `Set-Cookie: mote_session=...; HttpOnly; SameSite=Lax`。之后同源请求自动携带。

**写操作**（POST/PUT/PATCH/DELETE）必须带同源 `Origin` 或 `Referer`；前端同源请求浏览器会自动带。跨域前端只能做只读公开请求，不能代管理员写入。

### API Key

后台「设置 → API Key」创建，明文只显示一次。

```
GET /api/admin/posts
X-API-Key: msk_xxxxxxxx
```

或：

```
Authorization: Bearer msk_xxxxxxxx
```

Key 有 `read` / `write` 两种 scope；`read` 只能访问 GET。Key 本身不落库，只存 SHA-256。

### 登录限流

同一 IP + 用户名 10 次/分钟；评论 20 次/分钟。触发返回 `429 rate_limited`。

## 公开接口

```
GET /api/v1/site
GET /api/v1/snapshot
GET /api/v1/version
GET /api/v1/posts?page=&limit=&category=&tag=&tags=&q=
GET /api/v1/posts/{slug}
POST /api/v1/posts/{slug}/unlock
GET /api/v1/posts/{slug}/comments
POST /api/v1/posts/{slug}/comments
GET /api/v1/categories
GET /api/v1/tags
GET /api/v1/moments
GET /api/v1/pages
GET /api/v1/pages/{slug}
GET /api/v1/nav
GET /api/v1/nav/{slug}
GET /api/v1/menu
GET /api/v1/search?q=&limit=
GET /api/v1/archive
POST /api/v1/newsletter/subscribe
GET  /newsletter/confirm?token=...
POST /api/v1/newsletter/confirm
GET/POST /newsletter/unsubscribe
GET  /api/v1/openapi.yaml
GET  /api/v1/ai-prompt
GET  /api/v1/ai-prompt.md
GET  /<indexnow-key>.txt
```

公开文章只返回 `published` 且发布时间已到的内容；草稿不会泄露。

### 主菜单

`GET /api/v1/menu` 返回当前公开的主菜单（同时包含在 `/api/v1/site` 的 `menu` 字段中）。`items` 按显示顺序排列，`type=system` 的 `key` 由程序固定，`home` 始终是第一个；`children` 为二级菜单，最多两级。站点未初始化时前端会先跳转到 `/setup`。

```json
{ "ok": true, "data": { "items": [
  { "key": "home", "type": "system", "name": "首页", "url": "/", "target": "_self", "hidden": false },
  { "key": "about", "type": "custom", "name": "关于", "url": "/page/about", "target": "_self", "hidden": false, "children": [] }
] } }
```

### 站点导出

```bash
curl https://www.example.com/api/v1/snapshot
```

返回完整公开站点的原始 JSON（**不使用** `{ok,data}` 信封），用于备份、迁移或外部静态消费，不是公开页面的首屏数据源。字段包括 `version`、`generated_at`、`site`、`posts`、`post_details`、`pages`、`page_details`、`moments`、`nav`、`archive`、`categories`、`tags`。加密文章只返回 `locked: true` 和空正文；私有站点访问该接口会得到 401。

### 列表

```bash
curl 'https://www.example.com/api/v1/posts?page=1&limit=10&category=tech&tags=go,sqlite'
```

返回 `data` 为文章数组（含 `content_html` 摘要与标签），`meta.pagination` 为分页信息。

- `tags` 为逗号分隔的标签 slug 列表（最多 20 个，单个不超过 80 字符），多标签按 AND 组合（文章必须同时包含全部所选标签）；`tag` 保留为单标签兼容参数，两者同时提供时合并过滤。
- 前台首页与列表页的侧栏标签支持多选：点击选中、再次点击取消，选择写入 URL；分页与进入文章后返回会保留当前标签组合，离开列表页时清除。

### 详情

```bash
curl https://www.example.com/api/v1/posts/hello-mote
```

`data` 为文章；`meta` 含：

```json
{
  "comments_count": 3
}
```

### 评论

```json
POST /api/v1/posts/{slug}/comments

{
  "name": "Alice",
  "email": "alice@example.com",
  "content": "写得很清楚。",
  "parent_id": null,
  "website": "",
  "started_at": 1760000000,
  "captcha_id": "captcha-id",
  "captcha_answer": "8",
  "captcha_token": "turnstile-token"
}
```

- `started_at` 为打开评论表单时的 Unix 秒时间戳；与站点 `comment_min_seconds` 配合拒绝过快提交；开启最短填写时间时，缺失或为 0、为未来时间或填写过快均返回 429 `rate_limited`。
- 站点开启验证码时必填：算术题/字符验证码使用 `captcha_id` 与 `captcha_answer`；Cloudflare Turnstile 使用 `captcha_token`。评论/瞬间/友链列表接口的 `meta` 会返回当前生效的 `captcha_type`，Turnstile 模式下额外返回 `captcha_sitekey`（不会返回 Secret Key）。
- Cloudflare Turnstile 令牌校验失败返回 400 `invalid_captcha`，校验服务暂时不可用返回 503 `captcha_unavailable`。
- `website` 是 honeypot，正常用户留空；填了会静默返回成功但不入库。
- 是否先审核由站点设置决定，响应 `status` 为 `pending` 或 `approved`。
- 内容 2–2000 字，昵称 1–40 字。屏蔽关键词/正则命中返回 400 `blocked_content`，链接数量超过 `comment_max_links` 返回 400 `too_many_links`；同一 IP 频率超限或快速提交返回 429 `rate_limited`。

### 搜索与归档

```
GET /api/v1/search?q=tunnel&limit=20
GET /api/v1/archive
```

搜索结果是混合类型（`post`、`page`、`moment`、`nav`），每条带 `url` 可直接跳转；软删除到回收站的内容不会出现在公开接口、搜索、RSS 或 Sitemap 中。

### Newsletter 订阅

```bash
curl -X POST https://www.example.com/api/v1/newsletter/subscribe \
  -H 'Content-Type: application/json' \
  -d '{"email":"reader@example.com","website":""}'
```

采用 double opt-in：

- 订阅成功受理后返回通用文案（不暴露邮箱是否已存在）；`website` 是蜜罐字段，填写后返回相同响应但不发信；同一邮箱 60 秒内重复提交不重复发确认邮件。
- 确认邮件中的链接先进入 `GET /newsletter/confirm?token=...` 落地页（不会消费 token），再由页面 `POST /api/v1/newsletter/confirm` 提交 `token`（JSON 或表单）完成确认；token 48 小时后过期（`410 token_expired`），重复使用返回 `400 invalid_token`。
- `GET /newsletter/unsubscribe?token=...` 为退订确认落地页；`POST /newsletter/unsubscribe` 使用邮件中的 token 执行退订。群发邮件带有 `List-Unsubscribe` 与 `List-Unsubscribe-Post` 头。
- 订阅功能需要已配置 SMTP 且站点 URL 为公网地址；否则返回 `503 newsletter_unavailable`。无效邮箱返回 `400 invalid_email`，超限返回 `429 too_many_requests`。
- 仅 `active` 订阅者会被群发；未开启 `site.newsletter_form_enabled` 时官方主题页脚不显示订阅表单。

### IndexNow Key 文件

启用后台 IndexNow 并生成 Key 后，`GET /<key>.txt` 返回纯文本 Key（`text/plain; charset=utf-8`，`Cache-Control: no-store`），路径优先于前台兜底路由；未启用或 Key 非法时回落到普通页面路由。

## 管理接口

需要会话或 Key。所有列表接口支持 `page`/`limit`，部分支持 `status`/`q`。

```
GET    /api/admin/stats
GET    /api/admin/posts            POST   /api/admin/posts
GET    /api/admin/posts/{id}       PUT    /api/admin/posts/{id}
DELETE /api/admin/posts/{id}
POST   /api/admin/posts/{id}/unlock
GET    /api/admin/posts/{id}/revisions
GET    /api/admin/pages/{id}/revisions
GET    /api/admin/revisions/{id}   POST   /api/admin/revisions/{id}/restore
POST   /api/admin/preview
GET/POST/PUT/DELETE /api/admin/categories[...]
GET/POST/PUT/DELETE /api/admin/tags[...]
GET/POST/PUT/DELETE /api/admin/moments[...]
GET/POST/PUT/DELETE /api/admin/pages[...]
GET    /api/admin/nav
POST   /api/admin/nav/groups       PUT/DELETE /api/admin/nav/groups/{id}
POST   /api/admin/nav/items        PUT/DELETE /api/admin/nav/items/{id}
POST   /api/admin/nav/reorder
GET    /api/admin/comments?status= PUT/DELETE /api/admin/comments/{id}
GET/POST/DELETE /api/admin/media[...]
GET/POST /api/admin/media/groups    PUT/DELETE /api/admin/media/groups/{id}
POST   /api/admin/media/move
PATCH  /api/admin/media/{id}/alt
GET    /api/admin/link-checks      POST   /api/admin/link-checks/run
GET/PUT /api/admin/settings
GET    /api/admin/backup             POST   /api/admin/backup
POST   /api/admin/restore            POST   /api/admin/restore/local
POST   /api/admin/restore/url
GET    /api/admin/recycle            POST   /api/admin/recycle/bulk
POST   /api/admin/recycle/clear
GET/POST /api/admin/redirects        GET/PUT/DELETE /api/admin/redirects/{id}
GET    /api/admin/content/export     POST   /api/admin/content/import
GET/POST /api/admin/webhooks[...]    DELETE /api/admin/webhooks/{id}
POST   /api/admin/webhooks/{id}/toggle    POST /api/admin/webhooks/{id}/test
GET    /api/admin/webhooks/{id}/deliveries
GET/PUT /api/admin/webhook-settings
GET/PUT /api/admin/indexnow          POST /api/admin/indexnow/regenerate
POST   /api/admin/indexnow/submit
GET    /api/admin/newsletter/subscribers[/export]
DELETE /api/admin/newsletter/subscribers/{id}
GET    /api/admin/newsletter/stats
GET/POST /api/admin/newsletter/campaigns
GET/PUT/DELETE /api/admin/newsletter/campaigns/{id}
POST   /api/admin/newsletter/campaigns/{id}/{preview,test,send,retry}
GET    /api/admin/newsletter/campaigns/{id}/deliveries
GET    /api/admin/auto-backup         PUT    /api/admin/auto-backup
POST   /api/admin/auto-backup/test    POST   /api/admin/auto-backup/run
GET    /api/admin/auto-backup/files/{name}
DELETE /api/admin/auto-backup/files/{name}
GET/POST/DELETE /api/admin/api-keys[...]
GET    /api/admin/mobile/devices   DELETE /api/admin/mobile/devices/{id}
GET    /api/admin/update           POST /api/admin/update/check
POST   /api/auth/password
GET    /api/auth/sessions          DELETE /api/auth/sessions/{id}
```

`GET /api/admin/backup` 返回未加密的数据备份 zip（兼容旧调用）；`POST /api/admin/backup` 接收 JSON `{password, confirm_password}`（密码可空，空则生成未加密 zip；非空时二次确认必须一致），返回附件形式 zip。**密码只通过 POST 请求体传输，不进入 URL、日志或数据库。**

`POST /api/admin/restore` 使用 `multipart/form-data` 上传字段 `file`（可选 `password`）；`POST /api/admin/restore/local` 接收 JSON `{name, password?}`，恢复后台本地/自动备份文件；`POST /api/admin/restore/url` 接收 JSON `{url, password?}`，仅允许公网 HTTPS 地址并逐跳校验重定向。三者都会先成功创建恢复前快照，再暂存并返回 `{pending, restart_required: true}`，重启进程时替换数据库和上传文件；加密备份使用 scrypt 参数校验与分块 AES-256-GCM 防篡改格式，错误密码或截断包会被拒绝且清理临时文件。

`GET/PUT /api/admin/auto-backup` 读取或保存自动备份配置与运行状态（密码/密钥不回显，修改时留空保留原值）；`POST /api/admin/auto-backup/test` 使用当前表单配置测试远程连接；`POST /api/admin/auto-backup/run` 使用已保存配置立即执行一次本地上传/备份任务；`GET/DELETE /api/admin/auto-backup/files/{name}` 下载或删除本地备份文件。演示模式下备份/恢复与自动备份接口统一返回 `403 demo_restricted`。

### 内容修订、媒体 ALT、链接检查与评论反垃圾

```bash
# 文章修订历史；页面为 /api/admin/pages/{id}/revisions
GET  /api/admin/posts/{id}/revisions
# 查看单个版本正文
GET  /api/admin/revisions/{id}
# 恢复到历史版本；恢复文章请用 POST /api/admin/revisions/{id}/restore（请求体省略）
POST /api/admin/revisions/{id}/restore

PATCH /api/admin/media/{id}/alt       # {"alt":"描述文字"}，最多 200 字符
GET   /api/admin/link-checks          # 最近一次检查结果
POST  /api/admin/link-checks/run      # 立即运行一次检查
```

- 修订：文章与页面保存时自动记录版本（每对象保留最近 30 个不同版本）；列表只返回 `{id,target_type,target_id,title,created_at}`，详情额外返回 `data`（文章含标题/摘要/正文/封面/分类/标签/状态等，页面含标题/正文/状态等）。恢复加密文章返回 400 `encrypted_post`。后台编辑器还会每 60 秒把未保存内容写入浏览器 `localStorage`，刷新后可恢复或丢弃本地草稿。
- 媒体 ALT：`PATCH /api/admin/media/{id}/alt` 接收 `{"alt":"..."}`，服务端 trim 后最多 200 个 Unicode 字符，超出返回 400 `alt_too_long`；媒体列表与上传响应新增可选 `alt` 字段，为空时省略。
- 链接检查：`GET /api/admin/link-checks` 返回结果列表与 `meta {enabled,external,interval_hours,last_run}`；`POST /api/admin/link-checks/run` 同步运行一次（上限 90 秒）并返回 `meta {total,broken}`。检查公开文章/页面内的站内链接（如 `/post/`、`/page/`），开启外链检查后额外检查最多 80 个外链；外链使用 HEAD 请求、5 秒超时、最多 3 次重定向。演示模式只读，写操作/手动运行返回 `403 demo_restricted`。
- 评论反垃圾：请求可带 `started_at`；后台设置新增 `comment_min_seconds`、`comment_keywords`、`comment_max_links`、`comment_rate_limit`、`comment_rate_burst` 与 `link_check_enabled`、`link_check_external`、`link_check_interval_hours`（见 [configuration.md](configuration.md)），其中 `comment_keywords` 最长 4000 字符，`comment_min_seconds`/`comment_max_links` 等越界返回 400。新增错误码 `blocked_content`（400，关键词/正则命中）、`too_many_links`（400）、`alt_too_long`（400）、`encrypted_post`（400）。

### 回收站、跳转与内容导入导出

```bash
# 回收站列表（kind: post/page/moment，省略=全部；q 搜索标题）
GET /api/admin/recycle?kind=&q=&page=&limit=
# 批量操作（最多 100 项；action: restore|purge|pin|unpin|hide|show）
POST /api/admin/recycle/bulk
{"action":"restore","items":[{"kind":"post","id":12},{"kind":"page","id":3}]}
# 清空回收站
POST /api/admin/recycle/clear   {"confirm":true}

# 301 跳转规则（source 站内唯一路径，target 站内路径，不含外链/CRLF）
GET    /api/admin/redirects?q=&page=&limit=
POST   /api/admin/redirects     {"source":"/old-path","target":"/new-path"}
GET    /api/admin/redirects/{id}
PUT    /api/admin/redirects/{id} {"source":"/old-path","target":"/newer-path"}
DELETE /api/admin/redirects/{id}

# 导出 Mote zip（manifest + Markdown + 可逆 frontmatter + 引用媒体）
GET /api/admin/content/export
# 导入 Mote zip 或 WordPress WXR（multipart：file，可选 type=wxr|mote、download_media=1）
POST /api/admin/content/import
```

- 回收站在列表查询中返回 `{items, retention_days}`，`bulk` 返回 `{action, applied, skipped, results}`，`clear` 返回 `{purged, skipped}`。软删除内容保留 slug，所有公开页面/列表/搜索/RSS/Sitemap/计数/上下篇及后台默认列表自动排除；恢复后重新可见并重建搜索索引。保留天数由 `site.recycle_retention_days` 控制（默认 30，`0` 不自动清理）。
- 301 规则支持自动（文章/页面改 slug 生成并合并链、防循环）和人工规则；自动规则不覆盖人工规则。公开跳转仅对 `GET/HEAD` 生效并保留 query string，不处理 `/api`、`/admin`、`/media`、`/assets` 等保留路径；目标被回收站/删除时回落到 404，恢复后自动恢复。规则列表分页由 `meta.pagination` 提供，并返回 `hits` 与 `last_hit_at`。
- 导出默认跳过加密文章并在清单中报告 `skipped_encrypted`；导入 Mote 包限制解压路径穿越、符号链接、zip bomb 与条目数量，slug 冲突默认跳过不覆盖，分类/标签自动建立，引用媒体走现有 WebP 多尺寸处理并更新正文引用。导入 WXR 将 HTML 转为 Markdown（标题/段落/列表/链接/图片/代码/强调/换行/实体，跳过 script/style），不导入用户、评论、菜单或插件；远程媒体默认保留外链，`download_media=1` 时仅下载公网 HTTP(S) 地址并防 SSRF。导入逐项处理并返回 `{manifest, report, counts}`，不触发全量搜索重建。

### Webhook 与 IndexNow

Webhook 事件：`post.published` / `post.updated` / `post.deleted`、`page.published` / `page.updated` / `page.deleted`、`moment.published` / `moment.updated` / `moment.deleted`、`comment.created` / `comment.approved` / `comment.replied`、`link.approved` / `link.rejected`、`backup.failed` / `backup.recovered`、`monitor.down` / `monitor.up`、`webhook.test`。

- `GET /api/admin/webhooks` 返回订阅列表、可用事件和 `allow_private`/`allow_http`；`POST /api/admin/webhooks` 与 `PUT /api/admin/webhooks/{id}` 接收 `{name, platform, url, secret, token, chat_id, keyword, events, enabled}`，密钥/令牌只写不回显，编辑时留空保留。
- 平台值：`generic`（通用 JSON POST）、`wecom`、`dingtalk`、`feishu`、`telegram`；`POST /api/admin/webhooks/{id}/toggle` 接收 `{enabled}`；`POST /api/admin/webhooks/{id}/test` 立即发送测试；`GET /api/admin/webhooks/{id}/deliveries` 返回最近投递记录。
- 通用请求体为 `{event, timestamp, data}`，头部含 `User-Agent: Mote/<version>` 与 `X-Mote-Signature: sha256=<hex>`（HMAC-SHA256 计算 `timestamp+"."+rawBody`）；企微使用 markdown，钉钉支持加签 secret 与关键词，飞书支持签名，Telegram 使用 `sendMessage`。投递任务持久化并在重启后继续重试，超时/错误响应受限制并做有限退避重试；默认仅允许公网 HTTPS，配置 `PUT /api/admin/webhook-settings {allow_private, allow_http}` 可显式开启高级选项，但回环与元数据地址仍被拒绝。
- `GET /api/admin/indexnow` 返回 `{enabled, key, site_url, key_file, ready, log, error?}`；`PUT` 接收 `{enabled}`，`POST /api/admin/indexnow/regenerate` 重新生成 Key，`POST /api/admin/indexnow/submit` 将全部公开 URL 异步排入重推队列。文章/页面首次公开或公开更新时异步入队，300 秒内去重，草稿/隐藏/回收站内容不入队；请求体 `{host, key, keyLocation, urlList}` 分批提交（单批最多 100 URL），失败重试并持久化日志。需要 `site.url` 为合法的公网 `http(s)` 站点域名，localhost 等本机地址不可启用。

### Newsletter 管理

- 订阅者：`GET /api/admin/newsletter/subscribers?status=&q=&page=&limit=` 返回分页列表；`GET /api/admin/newsletter/stats` 返回各状态统计；`GET /api/admin/newsletter/subscribers/export` 返回防 CSV 注入的 CSV；`DELETE /api/admin/newsletter/subscribers/{id}` 删除订阅者。后台写操作在演示模式受限。
- 活动：`GET/POST /api/admin/newsletter/campaigns`、`GET/PUT/DELETE /api/admin/newsletter/campaigns/{id}`（仅草稿可删除）；创建/更新请求体 `{subject, content_md}`（主题 200 字符、正文 256KB 以内）。`preview` 支持 `{subject?, content_md?}` 返回预览 HTML；`test` 接收 `{email}` 发送测试；`send` 仅对 active 订阅者群发并持久化每封投递记录；`retry` 仅重置失败投递，不重发已成功项；`deliveries` 分页查看投递状态。未配置 SMTP 时禁止发送；每封邮件包含绝对确认/退订链接与 `List-Unsubscribe` 头，无追踪像素。
- 后台「互动 → 邮件订阅」页面管理订阅者与群发活动；「设置 → 导入导出」管理内容导出/导入，页脚订阅表单开关位于通知设置。Webhook 通知配置位于「设置 → 通知设置」，IndexNow 配置位于「设置 → SEO 设置」，左侧导航不再提供独立的「集成」分组。
- 模块管理：`links`、`probe`、`monitor`、`stats` 默认开启；`webhooks`、`indexnow`、`newsletter` 默认关闭，需在后台「模块管理」手动开启。关闭模块后对应后台导航/设置区、公开接口与后台接口均不可用（返回 404），后台任务与调度停止，但已有数据保留。订阅表单需同时满足模块开启与 `site.newsletter_form_enabled` 开启。
- Newsletter 确认、退订与群发邮件统一使用通知设置中的品牌化邮件外壳（站点 Logo、站点名、站点描述与页脚版权），活动正文自动嵌入，预览、测试与正式群发展示一致；`List-Unsubscribe` 头与退订链接保持有效。

`/api/admin/api-keys` 只管理普通 API Key（`kind="api"`）；移动端绑定设备（`kind="app"`）通过 `GET /api/admin/mobile/devices` 列出、`DELETE /api/admin/mobile/devices/{id}` 移除，两类记录互不出现在对方的列表中，交叉删除返回 `404 not_found`。`POST /api/admin/mobile/bind` 创建的设备名称为 `App · 日期 时间`。

### 创建文章

```bash
curl -X POST https://www.example.com/api/admin/posts \
  -H "X-API-Key: $MOTE_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "title": "Hello Mote",
    "slug": "hello-mote",
    "content": "# 标题\n\n正文 **Markdown**。",
    "excerpt": "",
    "category_id": 1,
    "tags": ["Go", "自托管"],
    "status": "published",
    "pinned": false,
    "allow_comments": true
  }'
```

- `slug` 可省略，会从标题生成；中文标题会回退为 `post-YYYYMMDD-xx`，建议手填。
- `published_at` 为 Unix 秒，省略时发布即当前时间。
- 正文最大 512KB；标签最多 20 个。
- `hidden: true` 的文章不会出现在公开列表、详情和搜索中。
- `encrypted: true` 的文章需要同时提交 `enc_password`。公开详情只返回
  `locked: true` 和 `enc_hint`，用 `POST /api/v1/posts/{slug}/unlock` 换取正文。

### 上传媒体

```bash
curl -X POST https://www.example.com/api/admin/media \
  -H "X-API-Key: $MOTE_KEY" \
  -F file=@cover.png \
  -F group_id=2
```

`file` 为必填文件字段，`group_id` 可省略（省略时进入默认分组）。返回 `{id, path:"/media/...webp", group_id, group_uuid, thumbnail, variants, ...}`；媒体 URL 始终为平铺的 `/media/<文件名>`，分组只用于后台管理。支持 JPEG/PNG/GIF/WebP/AVIF，最大 25MB；普通位图会转为 320/640/1280/2560 宽 WebP 并丢弃原图，动图 GIF 和 AVIF 保留原文件。

媒体分组与移动：

```bash
# 分组列表 / 新建（uuid 可省略自动生成，默认分组固定为 default）
curl https://www.example.com/api/admin/media/groups -H "X-API-Key: $MOTE_KEY"
curl -X POST https://www.example.com/api/admin/media/groups \
  -H "X-API-Key: $MOTE_KEY" -H 'Content-Type: application/json' \
  -d '{"name":"文章配图","uuid":"123e4567-e89b-42d3-a456-426614174000"}'

# 重命名或删除空分组
curl -X PUT https://www.example.com/api/admin/media/groups/2 \
  -H "X-API-Key: $MOTE_KEY" -H 'Content-Type: application/json' \
  -d '{"name":"新名称"}'
curl -X DELETE https://www.example.com/api/admin/media/groups/2 -H "X-API-Key: $MOTE_KEY"

# 批量移动图片：仅调整媒体分组归属，不改文件路径或站点引用
curl -X POST https://www.example.com/api/admin/media/move \
  -H "X-API-Key: $MOTE_KEY" -H 'Content-Type: application/json' \
  -d '{"ids":[89,90],"group_id":2}'
```

`GET /api/admin/media` 支持 `group_id` 筛选（省略时列出全部分组）、`q`、`page`、`limit`。默认分组可重命名但不可删除，UUID 创建后不可修改；非空分组需先移动图片再删除。所有媒体文件都保存在 `uploads/` 根目录，公开路径统一为 `/media/<文件名>`；移动分组不会移动文件、改变 URL 或重写引用。文件不存在或路径非法返回 404 且不缓存，防盗链仅允许空 `Referer` 或同主机来源。

## RSS / Sitemap / Robots

不在 `/api/v1` 下：

```
GET /feed.xml
GET /sitemap.xml
GET /sitemap/{n}.xml
GET /robots.txt
GET /.well-known/tdmrep.json
```

绝对链接优先使用后台「SEO 设置 → Canonical 域名」，其次「站点域名」，未配置时使用请求的 Host。sitemap 只收录公开文章、页面、瞬间列表、导航、归档、分类、标签和首页，排除草稿、私密、加密文章；条目超过 2000 个时 `/sitemap.xml` 返回 sitemap index，子地图为 `/sitemap/{n}.xml`。robots.txt 还会为 ClaudeBot、Claude-SearchBot、Claude-User、Claude-Agent、anthropic-ai、Claude-Web、claude-code、claude-cli、claude-desktop、claude-mcp 与 anthropicbot 输出 `Disallow: /`；`/.well-known/tdmrep.json` 返回 `[{"location":"/","tdm-reservation":1}]`。站点私密或关闭索引时 sitemap 返回 404，robots.txt 输出 `Disallow: /`。RSS 与 sitemap 都由同一个 Mote 进程提供。

## 版本与更新

```
GET /api/v1/version
```

```json
{
  "ok": true,
  "data": {
    "version": "0.1.0",
    "commit": "abc1234",
    "build_date": "2026-12-02T00:00:00Z",
    "go_version": "go1.27.4"
  }
}
```

## AI 提示词

```
GET /api/v1/ai-prompt.md
```

返回一份可直接粘贴给 AI 的中文提示词，包含页面清单、路由、图标回退、评论、错误处理与部署约束。需要 JSON 版本（含 `openapi_url`）用 `/api/v1/ai-prompt`。
