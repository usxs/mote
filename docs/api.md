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
GET /api/v1/posts?page=&limit=&category=&tag=&q=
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
GET /api/v1/openapi.yaml
GET /api/v1/ai-prompt
GET /api/v1/ai-prompt.md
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
curl 'https://www.example.com/api/v1/posts?page=1&limit=10&category=tech&tag=go'
```

返回 `data` 为文章数组（含 `content_html` 摘要与标签），`meta.pagination` 为分页信息。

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
  "website": ""
}
```

- `website` 是 honeypot，正常用户留空；填了会被静默丢弃。
- 是否先审核由站点设置决定，响应 `status` 为 `pending` 或 `approved`。
- 内容 2–2000 字，昵称 1–40 字。

### 搜索与归档

```
GET /api/v1/search?q=tunnel&limit=20
GET /api/v1/archive
```

搜索结果是混合类型（`post`、`page`、`moment`、`nav`），每条带 `url` 可直接跳转。

## 管理接口

需要会话或 Key。所有列表接口支持 `page`/`limit`，部分支持 `status`/`q`。

```
GET    /api/admin/stats
GET    /api/admin/posts            POST   /api/admin/posts
GET    /api/admin/posts/{id}       PUT    /api/admin/posts/{id}
DELETE /api/admin/posts/{id}
POST   /api/admin/posts/{id}/unlock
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
GET/PUT /api/admin/settings
GET    /api/admin/backup
POST   /api/admin/restore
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

`GET /api/admin/backup` 返回附件形式的数据备份 zip。`POST /api/admin/restore` 使用 `multipart/form-data` 上传字段 `file`，服务端校验并暂存后返回 `restart_required: true`；重启进程时才会替换数据库和上传文件。

`GET/PUT /api/admin/auto-backup` 读取或保存自动备份配置与运行状态（密码/密钥不回显，修改时留空保留原值）；`POST /api/admin/auto-backup/test` 使用当前表单配置测试远程连接；`POST /api/admin/auto-backup/run` 使用已保存配置立即执行一次本地上传/备份任务；`GET/DELETE /api/admin/auto-backup/files/{name}` 下载或删除本地备份文件。演示模式下这些接口统一返回 `403 demo_restricted`。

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
  -F file=@cover.png
```

返回 `{id, path:"/media/...webp", thumbnail, variants, ...}`。支持 JPEG/PNG/GIF/WebP/AVIF，最大 25MB；普通位图会转为 320/640/1280/2560 宽 WebP 并丢弃原图，动图 GIF 和 AVIF 保留原文件。

## RSS / Sitemap / Robots

不在 `/api/v1` 下：

```
GET /feed.xml
GET /sitemap.xml
GET /sitemap/{n}.xml
GET /robots.txt
```

绝对链接优先使用后台「SEO 设置 → Canonical 域名」，其次「站点域名」，未配置时使用请求的 Host。sitemap 只收录公开文章、页面、瞬间列表、导航、归档、分类、标签和首页，排除草稿、私密、加密文章；条目超过 2000 个时 `/sitemap.xml` 返回 sitemap index，子地图为 `/sitemap/{n}.xml`。站点私密或关闭索引时 sitemap 返回 404，robots.txt 输出 `Disallow: /`。RSS 与 sitemap 都由同一个 Mote 进程提供。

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
