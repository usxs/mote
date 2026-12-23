# Mote API 规范（移动端 App）

> 适用代码：当前仓库 `main` 分支（2026-12-16 更新）
> 后端入口：`internal/server`，路由表见 `internal/server/server.go:158`
> 权威性：本文以 Go 代码的实际行为为准。`docs/api.md` 与 `api/openapi.yaml` 仅覆盖部分接口，且存在少量过期描述（见文末“已知差异”）。
> 读者：Mote 移动端 App 开发、移动端 BFF / 网关开发。

---

## 0. 给移动端的结论先行

- **没有 JWT，也没有 access token / refresh token。** 只有两种凭证：
  1. **浏览器会话 Cookie**：`mote_session`，登录后由 `Set-Cookie` 下发，固定 7 天有效，不能续期；
  2. **API Key**：`msk_` 开头，放在 `X-API-Key` 或 `Authorization: Bearer`，默认长期有效，分 `read` / `write` 权限。
- **移动端使用 API Key，首次绑定走后台扫码。** API Key 只能由“已登录的 Cookie 会话”创建。推荐流程：
  后台“系统 → 移动端 App”生成绑定二维码（`POST /api/admin/mobile/bind`）→ Mote App 扫码或手动输入 → `GET /api/auth/me` 校验 `scope == "write"` → 把 `key` 存入系统安全存储（如 Keychain / EncryptedSharedPreferences）→ 之后所有请求只带 `X-API-Key`。
- **数据库 v9 起 API Key 与绑定设备分表管理（同一 `api_keys` 表的 `kind` 字段）：** 普通 API Key `kind="api"`，移动端绑定设备 `kind="app"`。`GET /api/admin/api-keys` 只返回普通 API Key；绑定设备只能通过 `GET /api/admin/mobile/devices` 查看、`DELETE /api/admin/mobile/devices/{id}` 移除。升级到 v9 时会清空所有旧 `api_keys`（包括旧的绑定设备），升级后需在后台重新创建 API Key 并重新用 App 扫码绑定。
- **绑定二维码等同于超级管理员凭证。** 二维码内是长期 write API Key；不要分享、截图或保存，并妥善保管已绑定设备。二维码不设过期时间，撤销绑定需在“移动端 App”页面移除对应设备（或删除对应绑定记录）。
- **没有 Token 刷新接口。** 会话过期后重新登录；API Key 不过期，但可被管理员删除。
- **写接口是“全量替换”语义。** 尤其是 `PUT /api/admin/posts/{id}`：没有传的字段会被清空或重置。移动端必须先 `GET` 详情，在完整对象上修改，再提交完整 `PostInput`。
- **JSON 解码是严格的。** 后端使用 `DisallowUnknownFields()`，请求体多一个未知字段就会返回 `400 invalid_json`。**不要把接口返回的 `Post` 对象原样回传**，要转换成可写 DTO。
- **列表接口大多不返回正文。** 文章列表不返回 `content` / `content_html`，页面列表连后台列表也不返回正文，必须再取详情。
- **图片上传只接受 JPEG/PNG/GIF/WebP/AVIF，不支持 HEIC/HEIF 和 PDF。** iOS 需要先转成 JPEG。
- **移动端缺口**：无一次性/短时效配对码、无稳定的设备 ID、无刷新令牌、无服务端自动保存/冲突检测、部分列表无分页、无 APNs 注册。扫码绑定主流程、“已绑定设备”列表、文章/页面修订历史（手动恢复）与后台本地草稿已实现，见 2.2、2.4、3.12、6.3 与 6.4。

---

## 1. 基础约定

### 1.1 Base URL

假设站点部署在：

```text
https://blog.example.com
```

所有接口路径均以 `/` 开头，直接拼在站点 Origin 后面：

```text
https://blog.example.com/api/v1/posts
https://blog.example.com/api/admin/posts
```

媒体文件返回值形如 `/media/xxxx.webp`（分组仅用于后台管理，不改变文件的公开路径），需要拼上站点 Origin 才能访问：

```text
https://blog.example.com/media/xxxx.webp
https://blog.example.com/media/123e4567-e89b-42d3-a456-426614174000/xxxx.webp
```

> 后台管理界面的路径可以配置（默认 `/admin`），但 **API 路径固定为 `/api/admin` 和 `/api/auth`**，不受后台入口路径影响。

### 1.2 请求头

| Header | 值 | 说明 |
|---|---|---|
| `Accept` | `application/json` | 建议始终带上 |
| `Content-Type` | `application/json; charset=utf-8` | JSON 请求 |
| `Content-Type` | `multipart/form-data; boundary=...` | 上传文件 |
| `X-API-Key` | `msk_xxxxxxxx...` | 推荐鉴权方式 |
| `Authorization` | `Bearer msk_xxxxxxxx...` | 与 `X-API-Key` 二选一，API Key 优先 |
| `X-Mote-Device` | `iPhone17,3 (iOS 26.2)` / `Mote-Android/0.3.6` | 可选；移动端 App 上报设备描述，后台设备列表展示 |

Cookie 方式不需要手动加 Header，使用 `URLSession` 的 `HTTPCookieStorage` 即可。

### 1.3 统一响应包络

成功（HTTP 200，创建为 201）：

```json
{
  "ok": true,
  "data": {},
  "meta": {}
}
```

失败：

```json
{
  "ok": false,
  "error": {
    "code": "invalid_title",
    "message": "请填写文章标题"
  }
}
```

- `data` 可能是对象、数组、字符串或数字。
- `meta` 可选，分页、筛选项、评论开关等放在这里。
- `error.message` 是中文，可直接展示；`error.code` 用于程序判断。
- **创建成功是 HTTP 201**，不是 200。
- 少数端点不遵循包络：`/api/v1/snapshot`、`/snapshot.json`、`/feed.xml`、`/sitemap.xml`、`/media/*` 返回原始内容；模块关闭时返回纯文本 404。iOS 解码前先判断 `Content-Type` 和 HTTP 状态。

### 1.4 时间、ID、空值

| 类型 | 约定 |
|---|---|
| 时间 | **Unix 秒级整数**，如 `1760000000`；不是 ISO 8601 字符串 |
| ID | 正整数 `int64`；路径参数必须是正数，否则 400 |
| 分页 | `page` 从 1 开始；`limit` 有服务端上限 |
| 空字符串 | 多数可写字段会把 `""` 当作清空 |
| `null` | `category_id`、`parent_id` 可为 `null`；`allow_comments` 为 `null` 时表示“保持原值”（仅更新时） |
| 布尔值 | 查询参数接受 `1/true/yes`，但 JSON 请用真正的 `true/false` |

### 1.5 严格 JSON 与字段白名单

后端解码器启用了 `DisallowUnknownFields()`：

- 请求体只能包含 DTO 定义的字段；
- 嵌套对象也不能带未知字段；
- 多余字段 → `400 invalid_json`；
- 类型不匹配（例如把 `published_at` 写成字符串）→ `400 invalid_json`；
- 请求体过大 → `413 body_too_large`。

因此 iOS 不要这样做：

```json
// 错误：把 GET 返回的 Post 整个塞进 PUT
{
  "id": 42,
  "slug": "hello",
  "title": "Hello",
  "content": "...",
  "content_html": "<p>...</p>",
  "tags": [{"id": 1, "name": "Go", "slug": "go"}],
  "views": 12,
  "created_at": 1760000000,
  "updated_at": 1760000000
}
```

`id`、`content_html`、`views`、`created_at`、`updated_at` 都是未知字段，会直接 400。正确做法见 3.2 的 `PostInput`。

### 1.6 分页

有分页的接口统一返回：

```json
{
  "ok": true,
  "data": [],
  "meta": {
    "pagination": {
      "page": 1,
      "limit": 20,
      "total": 137,
      "total_pages": 7
    }
  }
}
```

- `page` 默认 1；
- `limit` 默认值和上限因接口而异，见各接口；
- 查询参数传非法字符串时，服务端会回退到默认值；传数字超出范围时会被夹到边界；
- 不是所有列表都有分页，文末“缺失接口”会列出。

### 1.7 缓存与私有模式

- API 响应通常带 `Cache-Control: no-store`；不要依赖 HTTP 缓存做离线同步。
- 站点开启“私有模式”后，除 `/api/v1/site`、`/api/v1/version`、`/healthz`、`/assets/*` 外，`/api/v1/*`、`/media/*`、feed/sitemap 均返回 `401 private_site`；`/api/auth`、`/api/setup`、`/api/admin` 不受影响。
- 需要离线阅读时使用 `/api/v1/snapshot`（见 4.9）。

---

## 2. 认证

### 2.1 两种凭证对比

| 项目 | 会话 Cookie | API Key |
|---|---|---|
| 凭证 | `mote_session=<随机 token>` | `msk_<48 位 hex>` |
| 下发方式 | 登录响应 `Set-Cookie` | 创建 API Key 的响应体（只显示一次） |
| 传输方式 | 浏览器/URLSession 自动带 Cookie | `X-API-Key` 或 `Authorization: Bearer` |
| 有效期 | 固定 7 天，绝对过期 | 无过期时间，直到被删除 |
| 续期 | **不支持** | 不需要 |
| 权限 | 永远可写 | `read` 或 `write` |
| 创建 API Key | 可以 | **不可以**（`403 session_required`） |
| 修改密码/查看设备 | 可以 | 不可以 |
| 适用场景 | 首次绑定、后台网页 | Mote App 日常请求 |

### 2.2 移动端 App 首次绑定流程（扫码，推荐）

```text
1. 在电脑浏览器登录后台，打开“系统 → 移动端 App”。
2. 点击“生成绑定二维码”（POST /api/admin/mobile/bind）。
   - 后端创建新的 write API Key（kind="app"），并返回一次性展示的明文 key。
   - 二维码内容为 JSON：{"url":"https://blog.example.com","key":"msk_..."}
3. Mote App 扫描二维码，或手动输入站点 URL 与 API Key。
4. App 立即调用 GET /api/auth/me 验证：
   - authenticated == true
   - scope == "write"
5. 校验通过后，把站点 URL 与 API Key 写入系统安全存储。
6. 之后所有 API 请求使用 X-API-Key；每次请求建议携带 X-Mote-Device 设备描述。
```

注意：

- 绑定二维码 **等同于超级管理员凭证**，其中包含长期 write API Key；不要分享、截图或保存二维码，并妥善保管已绑定设备。
- 二维码不会过期；只要对应 API Key 未被删除，扫码即可绑定。每次生成都会创建新的 Key。
- 创建绑定二维码必须使用 Cookie 会话；用 API Key 调该接口会 403 `session_required`。
- 原生 `URLSession` 默认不发送 `Origin` / `Referer`，因此不会触发 CSRF 校验；**不要手动设置错误的 `Origin`**。
- 绑定页同时显示站点 URL 与 API Key，供无摄像头环境或 Xcode 模拟器手动输入。
- 中文警告文案（后台与 App 必须一致）：“二维码等同于超级管理员凭证，绑定过程会为 App 颁发具有超级管理员权限的个人令牌。不要分享或保存绑定二维码，并妥善保管已绑定设备。”

### 2.3 登录

#### `POST /api/auth/login`

请求：

```json
{
  "username": "admin",
  "password": "your-password"
}
```

成功（未开启两步验证）：

```json
{
  "ok": true,
  "data": {
    "admin": {
      "id": 1,
      "username": "admin"
    },
    "modules": {
      "links": true,
      "probe": true,
      "monitor": true,
      "stats": true,
      "webhooks": false,
      "indexnow": false,
      "newsletter": false
    },
    "expires_at": 1760604800
  }
}
```

同时响应头：

```http
Set-Cookie: mote_session=mote_<...>; Path=/; HttpOnly; SameSite=Lax; Expires=...; Max-Age=604800
```

- `expires_at` 是 Unix 秒，约 7 天后。
- HTTPS 下 Cookie 带 `Secure`；HTTP 本地调试不带。
- 登录接口本身也做 CSRF 校验；原生 App 不传 `Origin` 即可通过。

失败：

| HTTP | code | 场景 |
|---|---|---|
| 400 | `invalid_json` | 字段缺失/多余/类型错误 |
| 401 | `invalid_credentials` | 用户名或密码错误 |
| 429 | `rate_limited` | 同一 IP 或 IP+用户名 10 次/分钟 |
| 503 | `setup_required` | 站点尚未初始化 |

#### 两步验证分支

如果管理员开启了 TOTP，登录不会直接下发 Cookie，而是 HTTP 200 返回：

```json
{
  "ok": true,
  "data": {
    "mfa_required": true,
    "challenge": "opaque-challenge-string",
    "methods": ["totp", "recovery_code"],
    "passkeys": true
  }
}
```

- `challenge` 有效期 5 分钟，最多尝试 5 次。
- `passkeys` 表示该账号是否注册了通行密钥；iOS 可选用 WebAuthn，但普通 TOTP 流程不需要。

#### `POST /api/auth/login/mfa`

请求：

```json
{
  "challenge": "opaque-challenge-string",
  "code": "123456"
}
```

`code` 可以是 TOTP 六位码，也可以是恢复码。

成功：

```json
{
  "ok": true,
  "data": {
    "admin": {"id": 1, "username": "admin"},
    "modules": {"links": true, "probe": true, "monitor": true, "stats": true, "webhooks": false, "indexnow": false, "newsletter": false},
    "expires_at": 1760604800,
    "method": "totp"
  }
}
```

使用恢复码时：

```json
{
  "ok": true,
  "data": {
    "admin": {"id": 1, "username": "admin"},
    "modules": {"links": true, "probe": true, "monitor": true, "stats": true, "webhooks": false, "indexnow": false, "newsletter": false},
    "expires_at": 1760604800,
    "method": "recovery_code",
    "recovery_codes_remaining": 7
  }
}
```

失败：

| HTTP | code | 说明 |
|---|---|---|
| 400 | `challenge_expired` | challenge 过期/已使用 |
| 401 | `invalid_code` | 验证码错误，message 里会带剩余次数 |
| 429 | `rate_limited` | 尝试过于频繁 |

### 2.4 使用 API Key

创建普通 API Key（`kind="api"`）：

#### `POST /api/admin/api-keys`

需要 Cookie 会话。

请求：

```json
{
  "name": "CI - 发布脚本",
  "scope": "write"
}
```

成功（HTTP 201）：

```json
{
  "ok": true,
  "data": {
    "api_key": {
      "id": 3,
      "name": "CI - 发布脚本",
      "prefix": "msk_1a2b3c4d",
      "scope": "write",
      "kind": "api",
      "created_at": 1760000000,
      "last_used_at": 0,
      "last_used_ip": "",
      "last_used_device": ""
    },
    "key": "msk_0123456789abcdef0123456789abcdef0123456789abcdef",
    "notice": "请立刻复制保存，此密钥只会显示一次。"
  }
}
```

- `key` 只返回这一次，服务端只存 SHA-256。
- `prefix` 是前 12 个字符，用于列表展示。
- `scope` 只能是 `read` 或 `write`；省略默认 `read`。
- `kind="api"` 表示普通 API Key；移动端绑定设备为 `kind="app"`。

列出普通 API Key（只返回 `kind="api"`，不包含移动端绑定设备）：

#### `GET /api/admin/api-keys`

```json
{
  "ok": true,
  "data": [
    {
      "id": 3,
      "name": "CI - 发布脚本",
      "prefix": "msk_1a2b3c4d",
      "scope": "write",
      "kind": "api",
      "created_at": 1760000000,
      "last_used_at": 1760003600,
      "last_used_ip": "203.0.113.10",
      "last_used_device": "Mote-Android/0.3.6"
    }
  ]
}
```

- 每次通过 API Key 认证成功的请求都会刷新 `last_used_at`，并记录 `last_used_ip` 与 `last_used_device`。
- `last_used_device` 优先取请求头 `X-Mote-Device`（如 `iPhone17,3 (iOS 26.2)`、`Mote-Android/0.3.6`），没有时回退到 `User-Agent`，最长 160 字。
- 旧的 API Key 没有设备信息时，两个字段为空字符串。

删除普通 API Key（只允许删除 `kind="api"`）：

#### `DELETE /api/admin/api-keys/{id}`

```json
{"ok": true, "data": {"deleted": true}}
```

- 目标不存在或属于 `kind="app"` 时返回 404 `not_found`（“API Key 不存在”）。

列出已绑定的移动端设备（只返回 `kind="app"`）：

#### `GET /api/admin/mobile/devices`

返回结构与 `GET /api/admin/api-keys` 相同，元素 `kind` 为 `"app"`，名称形如 `App · 2026-12-16 16:50`。没有设备时返回 `[]`。

移除已绑定的移动端设备（只允许删除 `kind="app"`）：

#### `DELETE /api/admin/mobile/devices/{id}`

```json
{"ok": true, "data": {"deleted": true}}
```

- 目标不存在或属于 `kind="api"` 时返回 404 `not_found`（“绑定设备不存在”）。
- 移除后该设备的 write API Key 立即失效。

> 安全注意：当前后端没有限制 API Key 调用列表/删除接口（只按 `kind` 隔离数据）：`read` key 可以列出普通 API Key 与绑定设备，`write` key 可以删除普通 API Key 与绑定设备。移动端 App 不要依赖或调用这些管理接口；如需收紧，需要后端把这些接口限制为 Cookie 会话。

#### `POST /api/admin/mobile/bind`

生成 Mote App 绑定二维码。需要 Cookie 会话；用 API Key 调用返回 403 `session_required`。

请求：无 body。

成功（HTTP 201）：

```json
{
  "ok": true,
  "data": {
    "url": "https://blog.example.com",
    "key": "msk_0123456789abcdef0123456789abcdef0123456789abcdef",
    "api_key": {
      "id": 4,
      "name": "App · 2026-12-16 16:50",
      "prefix": "msk_1a2b3c4d",
      "scope": "write",
      "kind": "app",
      "created_at": 1765200000,
      "last_used_at": 0,
      "last_used_ip": "",
      "last_used_device": ""
    },
    "qr_content": "{\"url\":\"https://blog.example.com\",\"key\":\"msk_0123456789abcdef0123456789abcdef0123456789abcdef\"}",
    "qr_data_url": "data:image/png;base64,...",
    "notice": "请立刻用 Mote App 扫码绑定，此密钥只会显示一次。",
    "warning": "二维码等同于超级管理员凭证，绑定过程会为 App 颁发具有超级管理员权限的个人令牌。不要分享或保存绑定二维码，并妥善保管已绑定设备。"
  }
}
```

- `url` 优先取站点设置中的 `site_url`；未设置时取当前请求的 Origin。
- `qr_content` 是二维码实际内容，JSON 字符串，字段固定为 `url` 和 `key`。
- `qr_data_url` 为 320px PNG data URL，可直接用于 `<img src>`。
- `key` 只返回这一次，服务端只存 SHA-256；每次调用都会创建新的 write API Key（`kind="app"`）。
- 二维码不会过期；撤销绑定使用 `DELETE /api/admin/mobile/devices/{id}`，不会影响普通 API Key 列表。
- 绑定页必须展示 `warning` 与 `notice` 文案；App 扫码页与站点管理页也必须展示同样的警告。

之后使用：

```http
GET /api/admin/posts HTTP/1.1
Host: blog.example.com
X-API-Key: msk_0123456789abcdef0123456789abcdef0123456789abcdef
Accept: application/json
```

`read` key 调写接口会得到：

```json
{
  "ok": false,
  "error": {
    "code": "read_only_key",
    "message": "该 API Key 只有读取权限"
  }
}
```

### 2.5 会话、过期与“刷新”

- 会话固定 **7 天**，服务端 `TouchSession` 只更新 `last_seen_at`，**不会延长 `expires_at`**。
- 没有 `/refresh`、没有滑动过期、没有 refresh token。
- 会话过期或 Cookie 丢失后，只能重新 `POST /api/auth/login`。
- API Key 不会过期；如果需要“刷新”，实际做法是创建新 key、删除旧 key。
- 服务端不会主动通知 key 被删除。App 收到 `401 unauthorized` 后应提示重新登录/重新绑定。

### 2.6 当前身份

#### `GET /api/auth/me`

这个接口 **不要求登录**，可用于启动时探测：

未登录：

```json
{
  "ok": true,
  "data": {
    "authenticated": false
  }
}
```

Cookie 登录：

```json
{
  "ok": true,
  "data": {
    "authenticated": true,
    "kind": "session",
    "username": "admin",
    "scope": "write",
    "modules": {"links": true, "probe": true, "monitor": true, "stats": true, "webhooks": false, "indexnow": false, "newsletter": false},
    "admin": {"id": 1, "username": "admin"}
  }
}
```

API Key：

```json
{
  "ok": true,
  "data": {
    "authenticated": true,
    "kind": "api_key",
    "username": "API Key: iOS - iPhone 15",
    "scope": "write",
    "modules": {"links": true, "probe": true, "monitor": true, "stats": true, "webhooks": false, "indexnow": false, "newsletter": false}
  }
}
```

- API Key 模式下 `username` 是 `"API Key: <name>"`，不是管理员用户名。
- `admin` 字段只在 Cookie 模式下出现。

### 2.7 登出

#### `POST /api/auth/logout`

```json
{"ok": true, "data": {"logged_out": true}}
```

会删除当前 Cookie 对应的会话并清除 Cookie。API Key 不受影响。

### 2.8 修改密码 / 设备管理（仅 Cookie）

| Method | URL | 请求 | 响应 |
|---|---|---|---|
| `POST` | `/api/auth/password` | `{"current_password":"...","new_password":"..."}` | `{"changed":true}` |
| `GET` | `/api/auth/sessions` | — | 会话数组 |
| `DELETE` | `/api/auth/sessions/{id}` | — | `{"deleted":true}` |

- 新密码至少 8 个字符，且不能超过 128 字节；不满足返回 `400 invalid_request`。

`GET /api/auth/sessions` 返回：

```json
{
  "ok": true,
  "data": [
    {
      "id": "a1b2c3d4e5f6",
      "name": "Safari on macOS",
      "ip": "203.0.113.10",
      "user_agent": "Mozilla/5.0 ...",
      "created_at": 1760000000,
      "last_seen_at": 1760003600,
      "expires_at": 1760604800,
      "current": true
    }
  ]
}
```

- `id` 是完整 token 的前 12 位前缀，不是数据库主键。
- 这三个接口都要求 Cookie 会话；API Key 调用返回 `403 session_required`。

### 2.9 认证相关错误

| HTTP | code | 触发 |
|---|---|---|
| 401 | `unauthorized` | 未带凭证、凭证无效、会话过期 |
| 403 | `read_only_key` | read key 调写接口 |
| 403 | `session_required` | 该操作只允许 Cookie 会话 |
| 403 | `csrf` | Cookie 请求的 Origin/Referer 不合法 |
| 401 | `private_site` | 私有模式下访问公开内容 |
| 403 | `ip_blocked` | IP 被站点封禁 |
| 429 | `rate_limited` | 触发限流 |
| 503 | `setup_required` | 数据库未初始化 |

---

## 3. 管理端接口（需要认证）

除非特别说明，以下接口都要求：

- `read` 权限：GET；
- `write` 权限：POST / PUT / DELETE；
- Cookie 或 API Key 均可（除特别标注“仅 Cookie”的接口）。

### 3.1 站点统计

#### `GET /api/admin/stats`

请求：无参数。

响应：

```json
{
  "ok": true,
  "data": {
    "stats": {
      "posts": 128,
      "drafts": 3,
      "moments": 56,
      "pages": 4,
      "categories": 8,
      "tags": 42,
      "nav_groups": 5,
      "nav_items": 37,
      "comments_pending": 2,
      "comments": 214,
      "media": 89
    },
    "version": {
      "version": "1.4.0",
      "commit": "a1b2c3d",
      "build_date": "2026-12-01T10:00:00Z",
      "display": "v1.4.0",
      "repo": "https://github.com/usxs/mote"
    },
    "system": {
      "version": "1.4.0",
      "commit": "a1b2c3d",
      "build_date": "2026-12-01T10:00:00Z",
      "go_version": "go1.24.0",
      "database": "sqlite",
      "database_summary": "data/mote.db",
      "data_dir": "data",
      "frontend_builtin": true,
      "repo": "https://github.com/usxs/mote",
      "update_enabled": false,
      "server_time": 1760000000,
      "timezone": "Asia/Shanghai"
    }
  }
}
```

字段说明：

- `stats.posts` 只统计 **已发布** 文章；`stats.drafts` 只统计草稿。
- `stats.moments`、`stats.pages` 等是总数，包含草稿。
- `stats.comments_pending` 是待审核评论数。
- `system` 含路径、Go 版本等信息；iOS 展示“关于”页时注意不要泄露到公开分享。
- 只有服务端启用了更新器时，`data.update` 才存在。

#### 扩展统计（可选）

| Method | URL | 说明 |
|---|---|---|
| `GET` | `/api/admin/insights` | 站内聚合：总字数、月度/年度发布量、分类/标签分布、热门文章、评论者、监测可用率 |
| `GET` | `/api/admin/analytics` | Umami 流量：今日/本周/本月 PV/UV、在线人数、趋势、来源；需配置 Umami |

`insights` 响应结构：

```json
{
  "ok": true,
  "data": {
    "insights": {
      "totals": {
        "posts": 128, "words": 240000, "categories": 8, "tags": 42,
        "comments": 214, "links": 12, "views": 98000, "drafts": 3,
        "media": 89, "monitor_up": 30, "monitor_down": 1
      },
      "monthly": [{"month": "2026-11", "count": 8}],
      "yearly": [{"year": 2026, "count": 80}],
      "categories": [{"name": "Go", "count": 20}],
      "tags": [{"name": "SQLite", "count": 12}],
      "top_posts": [{"id": 42, "title": "Hello", "slug": "hello", "views": 1200, "comments": 8}],
      "top_commented": [{"id": 42, "title": "Hello", "slug": "hello", "views": 1200, "comments": 8}],
      "top_commenters": [{"name": "Alice", "count": 12}],
      "monitor": {
        "total_checks": 1000,
        "up_checks": 998,
        "uptime": 99.8,
        "avg_latency_ms": 120
      }
    },
    "monitors": [],
    "uptime_kuma": {"configured": false}
  }
}
```

- `insights`、`analytics` 受 `stats` 模块开关控制；模块关闭时返回纯文本 404。
- `analytics` 未配置 Umami 时返回 `configured:false` 和中文错误信息，不是 500。

---

### 3.2 文章（Posts）

#### 3.2.1 文章对象

`GET /api/admin/posts/{id}` 返回完整对象：

```json
{
  "ok": true,
  "data": {
    "id": 42,
    "slug": "hello-world",
    "title": "Hello World",
    "excerpt": "文章摘要",
    "content": "# 标题\n\n正文 Markdown",
    "content_html": "<h1>标题</h1><p>正文</p>",
    "cover": "/media/cover.webp",
    "category_id": 3,
    "category": {
      "id": 3,
      "name": "Go",
      "slug": "go",
      "description": "",
      "sort": 0,
      "post_count": 12,
      "created_at": 1750000000,
      "updated_at": 1750000000
    },
    "tags": [
      {"id": 1, "name": "Go", "slug": "go"},
      {"id": 2, "name": "SQLite", "slug": "sqlite"}
    ],
    "topics": [
      {"id": 1, "name": "Go 实战", "slug": "go-in-action", "description": "", "sort": 0, "created_at": 1750000000, "updated_at": 1750000000}
    ],
    "status": "published",
    "pinned": false,
    "allow_comments": true,
    "hidden": false,
    "encrypted": false,
    "views": 123,
    "published_at": 1760000000,
    "created_at": 1759000000,
    "updated_at": 1760000000,
    "reading_minutes": 3
  }
}
```

字段说明：

| 字段 | 类型 | 说明 |
|---|---|---|
| `id` | int64 | 主键 |
| `slug` | string | URL 短链接，唯一 |
| `title` | string | 标题 |
| `excerpt` | string | 摘要；为空时服务端从正文自动截取约 180 字 |
| `content` | string | Markdown 原文；列表接口不返回 |
| `content_html` | string | 服务端渲染的 HTML；列表接口不返回 |
| `cover` | string | 封面 URL 或站内路径，可为空 |
| `category_id` | int64? | 分类 ID，可为 `null` |
| `category` | object? | 分类对象，仅详情返回；无分类时省略 |
| `tags` | array | 标签对象数组，永远存在，可为 `[]` |
| `topics` | array? | 所属专题对象数组；无专题时省略 |
| `status` | string | `draft` / `published` |
| `pinned` | bool | 是否置顶 |
| `allow_comments` | bool | 是否允许评论 |
| `hidden` | bool | 是否从公开列表隐藏 |
| `encrypted` | bool | 是否加密 |
| `enc_hint` | string? | 加密提示，仅加密文章有 |
| `locked` | bool? | 加密文章返回 `true`（公开端和管理端都会出现） |
| `views` | int64 | 浏览量 |
| `published_at` | int64 | 发布时间 Unix 秒；草稿可能为 0 |
| `created_at` | int64 | 创建时间 |
| `updated_at` | int64 | 更新时间 |
| `reading_minutes` | int? | 预计阅读分钟数，可能省略 |

> 管理端列表 `GET /api/admin/posts` **不返回** `content` 和 `content_html`；`GET /api/admin/posts/{id}` 才返回。

#### 3.2.2 文章列表

#### `GET /api/admin/posts`

查询参数：

| 参数 | 类型 | 默认 | 说明 |
|---|---|---|---|
| `page` | int | 1 | 页码，最小 1 |
| `limit` | int | 20 | 每页数量，最大 100 |
| `q` | string | — | 标题/摘要/正文的子串搜索，大小写不敏感 |
| `status` | string | — | `draft` 或 `published`；其他值会被忽略 |
| `category` | string | — | 分类 **slug** |
| `tag` | string | — | 标签 **slug**（兼容单标签） |
| `tags` | string | — | 逗号分隔的标签 slug，最多 20 个，按 AND 组合（两参数同时存在时合并过滤） |

> 草稿箱直接使用 `GET /api/admin/posts?status=draft`，不需要额外接口。每次保存自动保留最近 30 个修订版本，可通过 3.12 的修订 API 查看与恢复；后台编辑器另有每 60 秒的浏览器本地草稿（不写入服务端，见 3.12 与 6.4）。

请求示例：

```http
GET /api/admin/posts?page=1&limit=20&status=draft&category=go
```

响应：

```json
{
  "ok": true,
  "data": [
    {
      "id": 43,
      "slug": "draft-post",
      "title": "未发布文章",
      "excerpt": "",
      "cover": "",
      "category_id": null,
      "tags": [],
      "status": "draft",
      "pinned": false,
      "allow_comments": true,
      "hidden": false,
      "encrypted": false,
      "views": 0,
      "published_at": 0,
      "created_at": 1760000000,
      "updated_at": 1760001000
    }
  ],
  "meta": {
    "pagination": {
      "page": 1,
      "limit": 20,
      "total": 1,
      "total_pages": 1
    }
  }
}
```

排序：

- 管理端：`pinned DESC, updated_at DESC, id DESC`；
- 公开端：`pinned DESC, published_at DESC, id DESC`。

#### 3.2.3 文章详情

#### `GET /api/admin/posts/{id}`

响应即 3.2.1 的完整文章对象（包含 `content`、`content_html`）。

错误：

- `400 invalid_request`：ID 非正整数；
- `404 not_found`：文章不存在。

#### 3.2.4 创建文章

#### `POST /api/admin/posts`

请求体是 `PostInput`。完整示例：

```json
{
  "slug": "hello-world",
  "title": "Hello World",
  "excerpt": "",
  "content": "# 标题\n\n正文 Markdown",
  "cover": "",
  "category_id": 3,
  "tags": ["Go", "SQLite"],
  "status": "draft",
  "pinned": false,
  "allow_comments": true,
  "hidden": false,
  "encrypted": false,
  "enc_hint": "",
  "enc_password": "",
  "published_at": 0,
  "topic_ids": [1]
}
```

字段说明：

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `slug` | string | 否 | 为空时按站点策略自动生成；≤120 字符 |
| `title` | string | **是** | 1–200 字符；不能为空 |
| `excerpt` | string | 否 | ≤500 字符 |
| `content` | string | 否 | Markdown，≤512 KB；可以为空 |
| `cover` | string | 否 | `http(s)://...` 或 `/...` 站内路径；只校验格式，不限制长度 |
| `category_id` | int64? | 否 | 分类 ID；不存在会由数据库约束拒绝 |
| `tags` | string[] | 否 | 最多 20 个；服务端实际只保留前 12 个，自动创建不存在的标签 |
| `status` | string | 否 | `draft` / `published`；省略默认 `draft` |
| `pinned` | bool | 否 | 默认 `false` |
| `allow_comments` | bool? | 否 | 省略时创建为 `true`；显式 `false` 关闭 |
| `hidden` | bool | 否 | 默认 `false` |
| `encrypted` | bool | 否 | 默认 `false` |
| `enc_hint` | string | 否 | ≤120 字符，加密提示 |
| `enc_password` | string | 条件 | 加密文章必填；≤200 字节；只写不读 |
| `published_at` | int64 | 否 | Unix 秒；`status=published` 且为 0 时服务端填当前时间 |
| `topic_ids` | int64[] | 否 | 所属专题 ID 列表；不存在的 ID 自动忽略，按输入顺序去重保存 |

行为细节：

- `slug` 为空时，根据站点设置 `slug_strategy`：
  - `title`：标题 slugify；
  - `date`：`YYYYMMDD-<标题 slug>`；
  - `random`：`post-<8 位 hex>`；
  - 冲突时自动追加 `-2`、`-3`……；
- `status=published` 且 `published_at` 为未来时间 → 公开接口在到点前不会返回，相当于“定时发布”；
- 加密文章创建时 `content` 会被加密存储，响应里的 `content` / `content_html` 为空；
- 摘要为空且未加密时，服务端从渲染后的 HTML 截取约 180 字；加密文章则回退到 `enc_hint`。

成功：HTTP 201，`data` 为创建后的完整文章对象。

错误：

| HTTP | code | 说明 |
|---|---|---|
| 400 | `invalid_title` | 标题为空或超过 200 字 |
| 400 | `content_too_large` | 正文超过 512 KB |
| 400 | `invalid_excerpt` | 摘要超过 500 字 |
| 400 | `too_many_tags` | 标签数组超过 20 个 |
| 400 | `invalid_enc_hint` | 加密提示超过 120 字 |
| 400 | `invalid_password` | 口令超过 200 字节 |
| 400 | `invalid_cover` | 封面格式不合法 |
| 400 | `invalid_status` | 状态不是 draft/published |
| 400 | `invalid_slug` | slug 超过 120 字 |
| 400 | `password_required` | `encrypted=true` 但未提供 `enc_password` |
| 400 | `invalid_json` | 未知字段、类型错误 |

#### 3.2.5 更新文章（重点：全量替换）

#### `PUT /api/admin/posts/{id}`

请求体同样是 `PostInput`，但语义是 **替换所有可写字段**，不是 PATCH。

必须遵守：

1. **先 `GET /api/admin/posts/{id}` 取详情**；
2. 把返回的 `Post` 转成 `PostInput`（去掉 `id`、`content_html`、`views`、`created_at`、`updated_at`、`category`、`reading_minutes` 等只读字段；`tags` 从对象数组转成字符串数组）；
3. 在完整 DTO 上修改；
4. 提交完整 DTO。

漏传字段的后果：

| 漏传字段 | 结果 |
|---|---|
| `title` | 400 `invalid_title`（标题必填） |
| `content` | 正文被清空 |
| `excerpt` | 摘要被清空（随后可能自动生成） |
| `cover` | 封面被清空 |
| `category_id` | 分类被设为 `null` |
| `tags` | 所有标签被删除 |
| `status` | 状态被重置为 `draft` |
| `pinned` | 变为 `false` |
| `hidden` | 变为 `false` |
| `encrypted` | 已加密文章会被当作“关闭加密”，缺少 `enc_password` 时 400 `password_required`；更新加密文章必须显式传 `true` |
| `slug` | 保留当前 slug（这是唯一“空字符串保留”的字段） |
| `allow_comments` | 保持当前值（唯一指针字段） |
| `published_at` | 已发布文章保留原发布时间；未发布文章首次发布时填当前时间 |

> `published_at` 显式传非 0 值时按传入值保存，可用于改期/定时；只有传 0 才走上面的保留/当前时间逻辑。

更新示例：

```json
{
  "slug": "hello-world",
  "title": "Hello World（修订）",
  "excerpt": "新的摘要",
  "content": "# 标题\n\n更新后的正文",
  "cover": "/media/cover.webp",
  "category_id": 3,
  "tags": ["Go", "SQLite"],
  "status": "published",
  "pinned": false,
  "allow_comments": true,
  "hidden": false,
  "encrypted": false,
  "enc_hint": "",
  "enc_password": "",
  "published_at": 1760000000
}
```

加密文章更新流程：

- 只改标题/标签等元数据：先 `GET` 详情，再 `POST /api/admin/posts/{id}/unlock` 获取明文 `content`（可选），提交时保持 `encrypted:true`、`content:""`、`enc_password:""`，服务端会保留原密文；
- 要改正文：先解锁拿到明文，修改后提交 `encrypted:true`、`content:"新正文"`、`enc_password:"口令"`，服务端重新加密；
- 要给原本未加密的文章开启加密：提交 `encrypted:true`、非空 `content`、`enc_password:"新口令"`；
- 要关闭加密：提交 `encrypted:false` 且 `enc_password:"原口令"`；不传正文时服务端会解密原密文；
- 对已加密文章提交非空 `content` 但没有 `enc_password` → 400 `password_required`；
- 口令错误 → 403 `wrong_password`。

成功：HTTP 200，`data` 为更新后的完整文章对象。

#### 3.2.6 删除文章

#### `DELETE /api/admin/posts/{id}`

```json
{"ok": true, "data": {"deleted": true}}
```

- 文章关联的标签关系删除；
- 评论通过外键级联删除；
- 不存在 → 404 `not_found`。

#### 3.2.7 管理端解锁加密文章

#### `POST /api/admin/posts/{id}/unlock`

请求：

```json
{"password": "文章口令"}
```

响应：

```json
{
  "ok": true,
  "data": {
    "content": "# 解密后的 Markdown"
  }
}
```

注意：**只返回 `content`，不返回 `content_html`**。需要 HTML 时可调用预览接口。

错误：

- `403 wrong_password`：口令错误；
- `404 not_found`：文章不存在。

> 管理端解锁接口对未加密文章不会报 `not_encrypted`，会直接返回当前 `content`。这与公开端 `POST /api/v1/posts/{slug}/unlock` 不同（公开端会返回 `400 not_encrypted`）。

#### 3.2.8 Markdown 预览

#### `POST /api/admin/preview`

请求：

```json
{"content": "# 标题\n\n正文"}
```

响应：

```json
{
  "ok": true,
  "data": {
    "html": "<h1>标题</h1><p>正文</p>"
  }
}
```

- 仅渲染，不保存；
- 与公开发布使用同一套 Markdown 渲染器；
- 可用于编辑器实时预览。

---

### 3.3 分类（Categories）

#### `GET /api/admin/categories`

返回全部分类，**无分页**：

```json
{
  "ok": true,
  "data": [
    {
      "id": 3,
      "name": "Go",
      "slug": "go",
      "description": "Go 语言相关",
      "sort": 0,
      "post_count": 12,
      "created_at": 1750000000,
      "updated_at": 1750000000
    }
  ]
}
```

#### `POST /api/admin/categories`

请求：

```json
{
  "name": "Go",
  "slug": "go",
  "description": "Go 语言相关",
  "sort": 0
}
```

- `name` 必填，1–60 字符；
- `slug` 为空时自动生成；
- `sort` 是排序权重。

成功：HTTP 201，`data` 为分类对象。

#### `PUT /api/admin/categories/{id}`

请求同上。

- `name` / `slug` 为空时保留原值；
- `description` / `sort` 会被替换；
- 成功返回更新后的分类对象。

#### `DELETE /api/admin/categories/{id}`

```json
{"ok": true, "data": {"deleted": true}}
```

- 删除分类时，关联文章的 `category_id` 会被置为 `NULL`，文章不删除。

---

### 3.4 标签（Tags）

#### `GET /api/admin/tags`

返回全部标签，无分页：

```json
{
  "ok": true,
  "data": [
    {
      "id": 1,
      "name": "Go",
      "slug": "go",
      "post_count": 12
    }
  ]
}
```

#### `POST /api/admin/tags`

```json
{"name": "Go", "slug": "go"}
```

- `name` 必填，1–40 字符；
- `slug` 为空时自动生成。

成功：HTTP 201。

#### `PUT /api/admin/tags/{id}`

请求同上；`name` / `slug` 为空时保留原值。

#### `DELETE /api/admin/tags/{id}`

```json
{"ok": true, "data": {"deleted": true}}
```

- 删除标签会同时删除文章与标签的关联，但不会删除文章。

> 文章保存时如果 `tags` 里出现不存在的标签，服务端会自动创建。独立标签管理主要用于改名、合并前的准备和查看使用次数。

---

### 3.5 瞬间 / 笔记（Moments）

Mote 的“笔记/动态”对应 Moments：短文本 + 图片，没有标题。

#### 3.5.1 对象

```json
{
  "id": 9,
  "content": "今天写完了 API 文档。",
  "content_html": "<p>今天写完了 API 文档。</p>",
  "images": [
    "/media/a.webp",
    "/media/b.webp"
  ],
  "status": "published",
  "created_at": 1760000000,
  "updated_at": 1760000000
}
```

#### `GET /api/admin/moments`

- 无分页参数；
- 返回全部瞬间，按 `created_at DESC`；
- 服务端硬上限 200 条（`LIMIT 200`），不是分页。

响应：

```json
{
  "ok": true,
  "data": [ /* Moment 数组 */ ]
}
```

#### `GET /api/admin/moments/{id}`

返回单个 Moment。

#### `POST /api/admin/moments`

请求：

```json
{
  "content": "今天写完了 API 文档。",
  "images": ["/media/a.webp"],
  "status": "published"
}
```

校验：

| 字段 | 规则 |
|---|---|
| `content` | 可为空；≤2000 字符 |
| `images` | 可为空数组；最多 9 张；每项必须是 `http(s)://` 或 `/...` 站内路径 |
| 整体 | `content` 和 `images` 至少有一个非空 |
| `status` | `draft` / `published`；省略默认 `published` |

错误：

- `400 empty_moment`：文字和图片都为空；
- `400 content_too_large`：文字超过 2000 字；
- `400 too_many_images`：超过 9 张；
- `400 invalid_image`：图片地址不合法；
- `400 invalid_status`：状态非法。

成功：HTTP 201，`data` 为 Moment。

#### `PUT /api/admin/moments/{id}`

请求同上。

- `content` / `images` 全量替换；
- `status` 省略时 **保留当前状态**（与文章不同）；
- 仍要求文字或图片至少一个非空。

#### `DELETE /api/admin/moments/{id}`

```json
{"ok": true, "data": {"deleted": true}}
```

> 公开端只有 `GET /api/v1/moments` 列表，没有单条详情接口。

---

### 3.6 页面（Pages）

用于“关于”“友链”“隐私政策”等独立页面。

#### 3.6.1 对象

```json
{
  "id": 4,
  "slug": "about",
  "title": "关于",
  "content": "# 关于\n\n...",
  "content_html": "<h1>关于</h1>...",
  "status": "published",
  "created_at": 1750000000,
  "updated_at": 1760000000
}
```

#### `GET /api/admin/pages`

- 无分页；
- **列表不返回 `content` / `content_html`**（与文章列表一致）；
- 按 `id ASC` 排序。

#### `GET /api/admin/pages/{id}`

返回完整页面，包含正文。

#### `POST /api/admin/pages`

请求：

```json
{
  "slug": "about",
  "title": "关于",
  "content": "# 关于\n\n...",
  "status": "draft"
}
```

校验：

- `title` 必填，1–120 字符；
- `content` ≤512 KB；
- `status` 只能是 `draft` / `published`；省略默认 `draft`；
- `slug` 为空时自动生成。

成功：HTTP 201。

#### `PUT /api/admin/pages/{id}`

请求同上。

- `content` 全量替换；
- `status` 省略时会被重置为 `draft`（不是保留原值）；
- `slug` 为空时保留当前 slug；
- `title` 必填。

#### `DELETE /api/admin/pages/{id}`

```json
{"ok": true, "data": {"deleted": true}}
```

---

### 3.7 评论管理

#### 3.7.1 管理端评论对象

```json
{
  "id": 88,
  "post_id": 42,
  "post_title": "Hello World",
  "post_slug": "hello-world",
  "parent_id": null,
  "name": "Alice",
  "email": "alice@example.com",
  "content": "写得好。",
  "status": "approved",
  "ip": "203.0.113.10",
  "user_agent": "Mozilla/5.0 ...",
  "created_at": 1760000000
}
```

- `email`、`ip`、`user_agent`、`post_title`、`post_slug` 只在管理端返回；公开端不返回。
- `parent_id` 为 `null` 表示顶级评论。

#### `GET /api/admin/comments`

查询参数：

| 参数 | 默认 | 说明 |
|---|---|---|
| `status` | 空（全部） | `pending` / `approved` / `spam` / `rejected`；非法值返回 400 |
| `page` | 1 | 页码 |
| `limit` | 20 | 最大 100 |

响应：

```json
{
  "ok": true,
  "data": [ /* 评论对象数组 */ ],
  "meta": {
    "pagination": {
      "page": 1,
      "limit": 20,
      "total": 214,
      "total_pages": 11
    }
  }
}
```

#### `PUT /api/admin/comments/{id}`

请求：

```json
{"status": "approved"}
```

`status` 只能是 `pending` / `approved` / `spam` / `rejected`。

响应：

```json
{
  "ok": true,
  "data": {
    "updated": true,
    "status": "approved"
  }
}
```

#### `DELETE /api/admin/comments/{id}`

```json
{"ok": true, "data": {"deleted": true}}
```

当前限制：

- 没有 `GET /api/admin/comments/{id}` 单条详情；
- 没有管理员回复接口（回复只能以访客身份走公开评论接口，且需要审核）；
- 没有批量审核/批量删除；
- 评论列表本身有分页，但公开评论列表没有。

---

### 3.8 图片 / 附件上传（Media）

#### 3.8.1 上传

#### `POST /api/admin/media`

请求：`multipart/form-data`，文件字段名必须是 **`file`**；可选字段 `group_id` 指定目标分组。

```http
POST /api/admin/media HTTP/1.1
X-API-Key: msk_...
Content-Type: multipart/form-data; boundary=----MoteBoundary

------MoteBoundary
Content-Disposition: form-data; name="group_id"

12
------MoteBoundary
Content-Disposition: form-data; name="file"; filename="photo.jpg"
Content-Type: image/jpeg

<binary>
------MoteBoundary--
```

- `group_id` 省略或留空时上传到默认分组；传入不存在或非法的分组返回 `404 group_not_found`。
- 所有分组的媒体文件都平铺保存在 `uploads/` 目录，公开路径统一为 `/media/<文件名>`；分组归属仅保存在数据库（`media.group_id`）中。
- 文件写入磁盘后，媒体记录与 `group_id` 一同保存。

限制：

| 项目 | 值 |
|---|---|
| 单文件大小 | ≤25 MB |
| 请求体上限 | 25 MB + 1 MB |
| 允许的 MIME | `image/jpeg`、`image/png`、`image/gif`、`image/webp`、`image/avif` |
| 不支持 | **HEIC / HEIF**（iOS 默认相册格式，必须先转 JPEG） |
| 其他类型 | 415 `unsupported_type` |

处理逻辑：

- JPEG / PNG / WebP 会转成 WebP，生成宽度 320 / 640 / 1280 / 2560 的变体（只生成小于原图宽度的尺寸；若原图≤2560，则额外保留原图宽度；兜底 2560）；
- 原图不保留；
- 最大变体作为主文件 `path`；
- 最小变体作为 `thumbnail`；
- 动图 GIF、AVIF 保留原文件；静态 GIF 会按普通图片转成 WebP；
- 图片质量为 82。

成功：HTTP 201。

```json
{
  "ok": true,
  "data": {
    "id": 89,
    "path": "/media/0123456789abcdef.webp",
    "filename": "photo.webp",
    "mime": "image/webp",
    "size": 184320,
    "width": 2560,
    "height": 1707,
    "variants": [
      {"width": 320, "height": 213, "path": "/media/0123456789abcdef-320.webp", "size": 8200},
      {"width": 640, "height": 427, "path": "/media/0123456789abcdef-640.webp", "size": 24000},
      {"width": 1280, "height": 853, "path": "/media/0123456789abcdef-1280.webp", "size": 72000},
      {"width": 2560, "height": 1707, "path": "/media/0123456789abcdef.webp", "size": 184320}
    ],
    "thumbnail": "/media/0123456789abcdef-320.webp",
    "group_id": 1,
    "group_uuid": "default",
    "created_at": 1760000000
  }
}
```

字段说明：

- `path` 可直接作为文章 `cover` 或 Markdown 图片地址，文件地址不随分组变化；
- `group_id` 与 `group_uuid` 标识所属分组，仅用于后台管理与筛选；
- `width` / `height` 对 AVIF 可能省略；
- `variants` 可能为空数组（例如 AVIF 或动图 GIF）；
- `thumbnail` 可能省略。

错误：

| HTTP | code | 说明 |
|---|---|---|
| 400 | `upload_failed` | 保存失败 |
| 400 | `invalid_request` | 没有选择文件 |
| 404 | `group_not_found` | 指定分组不存在 |
| 413 | `file_too_large` | 超过 25 MB |
| 415 | `unsupported_type` | MIME 不在白名单 |
| 503 | `setup_required` | 数据库未初始化 |

#### 3.8.2 媒体列表

#### `GET /api/admin/media`

查询参数：

| 参数 | 默认 | 说明 |
|---|---|---|
| `q` | — | 按文件名/路径模糊搜索 |
| `group_id` | — | 只列出指定分组；省略时列出全部分组（兼容旧客户端） |
| `page` | 1 | 页码 |
| `limit` | 30 | 最大 100 |

`group_id` 不是正整数时返回 `400 invalid_group`；分组不存在时返回 `404 not_found`。

媒体对象的 `alt` 字段为可选替代文本，未设置时省略；可用以下接口更新：

```http
PATCH /api/admin/media/{id}/alt
Content-Type: application/json

{"alt": "图片内容描述"}
```

`alt` 会去除首尾空白，最多 200 个 Unicode 字符；超过返回 `400 alt_too_long`。响应 `data` 为更新后的媒体对象，`alt` 为空时省略。演示模式写操作返回 `403 demo_restricted`。

响应：

```json
{
  "ok": true,
  "data": [ /* Media 对象数组（含 group_id / group_uuid） */ ],
  "meta": {
    "pagination": {
      "page": 1,
      "limit": 30,
      "total": 89,
      "total_pages": 3
    }
  }
}
```

排序：`created_at DESC, id DESC`。

#### 3.8.3 媒体分组

分组 UUID 用于后台逻辑标识分组；默认分组的 UUID 固定为保留值 `default`，不能修改。自定义 UUID 统一转为小写，必须符合标准 `8-4-4-4-12` 十六进制格式，创建后不可修改。分组名称去除首尾空白后长度为 1–80 个字符且不可与其他分组重名；默认分组支持重命名但不可删除。

| 方法与路径 | 说明 |
|---|---|
| `GET /api/admin/media/groups` | 列出全部分组（默认分组在前，含各自媒体数量），`data` 为分组数组 |
| `POST /api/admin/media/groups` | 新建分组并返回 HTTP 201；JSON：`name` 必填，`uuid` 可选，留空自动生成 UUID v4 |
| `PUT /api/admin/media/groups/{id}` | 重命名分组；JSON：`name` 必填，可一并提交原 `uuid`，修改 UUID 返回 `400 group_uuid_immutable` |
| `DELETE /api/admin/media/groups/{id}` | 删除空的自定义分组，返回 `{"deleted": true}` |

分组对象字段：`id`、`name`、`uuid`、`is_default`、`count`、`created_at`、`updated_at`。

```json
{
  "ok": true,
  "data": {
    "id": 2,
    "name": "文章配图",
    "uuid": "123e4567-e89b-42d3-a456-426614174000",
    "is_default": false,
    "count": 0,
    "created_at": 1760000000,
    "updated_at": 1760000000
  }
}
```

错误：

| HTTP | code | 说明 |
|---|---|---|
| 400 | `invalid_group_name` | 名称为空或超过 80 个字符 |
| 400 | `invalid_group_uuid` | UUID 格式错误或使用保留值 `default` |
| 400 | `default_group_undeletable` | 试图删除默认分组 |
| 400 | `group_uuid_immutable` | 试图修改已有分组 UUID |
| 404 | `not_found` | 分组不存在 |
| 409 | `group_name_exists` | 分组名称已存在 |
| 409 | `group_uuid_exists` | 分组 UUID 已存在 |
| 409 | `group_not_empty` | 分组内仍有图片，需先移动后再删除 |

#### 3.8.4 批量移动媒体

#### `POST /api/admin/media/move`

把多张图片从原分组调整到目标分组；只更新媒体记录的分组归属，不移动磁盘文件、不改变公开 URL，也不改写文章或设置中的引用：

```json
{
  "ids": [89, 90],
  "group_id": 2
}
```

- `ids`（兼容别名字段 `media_ids`）不可为空，重复 ID 自动去重；
- 目标分组可用 `group_id`（兼容 `target_group_id`）或 `group_uuid` 指定；
- 已在目标分组的图片计入 `skipped`，不更新；
- 数据库事务按批次更新 `media.group_id`，任一步骤失败会整体回滚；
- 媒体 URL 始终保持 `/media/<文件名>`，移动前后地址与文件内容不变。

响应：

```json
{
  "ok": true,
  "data": {
    "moved": 2,
    "skipped": 0,
    "items": [ /* 移动后的 Media 对象 */ ]
  }
}
```

错误：`400`（`invalid_request`、`invalid_group` 等参数错误）、`404 group_not_found`、`404 media_not_found`、`500 move_failed`。

#### 3.8.5 删除媒体

#### `DELETE /api/admin/media/{id}`

```json
{"ok": true, "data": {"deleted": true}}
```

会删除数据库记录和磁盘上的原图及所有变体文件。删除失败返回 500 `delete_failed`。

#### 3.8.6 访问媒体

#### `GET /media/{filename}`

- 媒体路径固定为单段 `/media/<文件名>`；分组只影响后台列表筛选，不出现在 URL 中；文件名不得含路径分隔符、隐藏文件或保留字符；
- 不允许目录列表和路径穿越；仅支持 `GET` / `HEAD`，其余方法返回 `405` 并带 `Allow: GET, HEAD`；
- 私有模式下 `/media/*` 也会被拦截（返回 `401`）；
- 不存在、路径非法或旧的分组式/额外路径段 URL 均返回 404，并带 `Cache-Control: no-store`，避免临时挂载故障被浏览器或 CDN 长期缓存；
- 正常响应带 `Cache-Control: public, max-age=31536000, immutable`、`Cross-Origin-Resource-Policy: same-origin` 与 `Vary: Referer`；
- 防盗链：`Referer` 为空（直接在地址栏打开、普通图片请求）允许访问；存在 `Referer` 时，其主机（含默认端口归一化，协议不参与比较）必须与当前请求主机一致，否则返回 `403 forbidden`。反向代理终止 TLS 时仍按请求到达 Mote 的主机判断。

> 上传接口没有分片/断点续传，也没有直接上传到对象存储的签名 URL。大文件失败后只能重传。

---

### 3.9 导航（Nav）

导航用于“友链/工具/收藏”分组页面。不是核心内容，但移动端可能要展示。

#### `GET /api/admin/nav`

返回分组数组，每组内含 `items`：

```json
{
  "ok": true,
  "data": [
    {
      "id": 1,
      "name": "常用工具",
      "slug": "tools",
      "description": "",
      "sort": 0,
      "collapsed": false,
      "item_count": 2,
      "items": [
        {
          "id": 1,
          "group_id": 1,
          "name": "GitHub",
          "url": "https://github.com",
          "icon": "https://github.com/favicon.ico",
          "favicon": "https://github.com/favicon.ico",
          "initial": "G",
          "icon_kind": "favicon",
          "description": "",
          "sort": 0
        }
      ]
    }
  ]
}
```

#### 分组写接口

| Method | URL | 请求体 |
|---|---|---|
| `POST` | `/api/admin/nav/groups` | `{"name","slug","description","sort","collapsed"}` |
| `PUT` | `/api/admin/nav/groups/{id}` | 同上，字段可选（指针更新） |
| `DELETE` | `/api/admin/nav/groups/{id}` | — |

- 分组 `PUT`：`name` / `slug` 为空字符串时保留原值；`description` 省略会清空；`sort` / `collapsed` 省略保留。

#### 条目写接口

| Method | URL | 请求体 |
|---|---|---|
| `POST` | `/api/admin/nav/items` | `{"group_id","name","url","icon","description","sort"}` |
| `PUT` | `/api/admin/nav/items/{id}` | 同 POST，但 `name` / `url` 必填；`description` / `icon` 按传入值覆盖，省略会清空 |
| `DELETE` | `/api/admin/nav/items/{id}` | — |

#### `POST /api/admin/nav/reorder`

```json
{
  "group_ids": [1, 2, 3],
  "item_ids": [5, 6, 7]
}
```

响应：

```json
{"ok": true, "data": {"reordered": true}}
```

- `group_ids` 最多 500 个，`item_ids` 最多 2000 个；
- 只调整顺序，不增删。

---

### 3.10 设置 / 模块（辅助）

| Method | URL | 说明 |
|---|---|---|
| `GET` | `/api/admin/settings` | `{site: SiteConfig, system: SystemInfo}` |
| `PUT` | `/api/admin/settings` | `{site: SiteConfig}`，全量保存 |
| `GET` | `/api/admin/backup` | 下载数据备份 zip（数据库 + `uploads/`） |
| `POST` | `/api/admin/restore` | `multipart/form-data` 字段 `file`，校验并暂存备份，重启后恢复 |
| `GET` | `/api/admin/auto-backup` | 读取自动备份配置、运行状态、本地备份列表与站点时区 |
| `PUT` | `/api/admin/auto-backup` | 保存自动备份配置（频率、保留份数、远程存储、失败通知）；密钥字段留空保留原值 |
| `POST` | `/api/admin/auto-backup/test` | 使用请求中的表单配置测试远程存储连接，不保存配置 |
| `POST` | `/api/admin/auto-backup/run` | 使用已保存配置立即执行一次备份任务 |
| `GET` | `/api/admin/auto-backup/files/{name}` | 下载本地备份文件（校验文件名，仅允许 `.zip`） |
| `DELETE` | `/api/admin/auto-backup/files/{name}` | 删除本地备份文件 |
| `GET` | `/api/admin/modules` | 模块开关与目录；`links`/`probe`/`monitor`/`stats` 默认开启，`webhooks`/`indexnow`/`newsletter` 默认关闭 |
| `PUT` | `/api/admin/modules` | `{"modules":{"links":true,...}}`；关闭模块后对应后台导航/设置区、公开与后台接口返回 404，后台任务停止但保留数据 |

`GET /api/admin/backup` 返回附件形式的数据备份；`POST /api/admin/restore` 成功后返回 `{"pending": {...}, "restart_required": true}`，进程重启时才会替换数据库和上传文件。

自动备份支持 `interval`（间隔 1–168 小时）、`daily`、`weekly`（周一到周日）计划，按站点时区计算；`keep` 为 0–100（默认 7，0 表示不自动清理）。远程存储类型 `off` / `webdav` / `s3`。接口返回的配置会移除密码、Secret Key 与 Session Token，仅通过 `password_set` / `secret_key_set` / `session_token_set` 表示是否已设置。演示模式下自动备份接口统一返回 `403 demo_restricted`。

iOS 通常不需要写设置；读取 `GET /api/v1/site` 即可获得公开配置。

### 3.11 回收站、跳转、备份恢复、导入导出与扩展功能（v1.0.0）

数据库迁移新增 v12（回收站软删除与 301 跳转表）及 v13（Webhook、IndexNow、Newsletter 表）。以下接口均需后台认证并受 CSRF 保护；演示模式下写操作返回 `403 demo_restricted`。

| Method | URL | 说明 |
|---|---|---|
| `GET` | `/api/admin/recycle?kind=&q=&page=&limit=` | 回收站列表，返回 `{items, retention_days}` 与分页；`kind` 为 `post`/`page`/`moment` |
| `POST` | `/api/admin/recycle/bulk` | `{action, items}`，最多 100 项；`action` 支持 `restore`/`purge`/`pin`/`unpin`/`hide`/`show`；返回 `{action, applied, skipped, results}` |
| `POST` | `/api/admin/recycle/clear` | 清空回收站，`{confirm:true}` |
| `GET` | `/api/admin/redirects?q=&page=&limit=` | 301 规则列表（`data` 数组 + `meta.pagination`） |
| `POST` / `PUT` | `/api/admin/redirects` / `/{id}` | `{source, target}`，仅站内路径；自动规则由文章/页面改 slug 生成并合并链、防循环，不覆盖人工规则 |
| `GET` / `DELETE` | `/api/admin/redirects/{id}` | 规则详情 / 删除 |
| `POST` | `/api/admin/backup` | `{password?, confirm_password?}`，下载可选密码加密的备份 zip；空密码生成旧格式未加密 zip |
| `POST` | `/api/admin/restore` | multipart 字段 `file`（+ 可选 `password`），校验并暂存后返回 `{pending, restart_required:true}` |
| `POST` | `/api/admin/restore/local` | `{name, password?}`，从本地/自动备份恢复 |
| `POST` | `/api/admin/restore/url` | `{url, password?}`，仅公网 HTTPS，逐跳校验重定向并防 SSRF |
| `GET` | `/api/admin/content/export` | 导出 zip（manifest、Markdown、可逆 frontmatter、引用媒体），默认跳过加密文章并在清单报告 |
| `POST` | `/api/admin/content/import` | multipart 字段 `file`，可选 `type=wxr|mote` 与 `download_media=1`；支持 Mote 导出包与 WordPress WXR，返回 `{manifest, report, counts}` |
| `GET/POST` | `/api/admin/webhooks` | 订阅列表（含事件列表与高级开关）/ 创建；请求字段 `{name, platform, url, secret, token, chat_id, keyword, events, enabled}`，密钥只写不回显 |
| `PUT/DELETE` | `/api/admin/webhooks/{id}` | 更新（secret/token 留空保留原值）/ 删除 |
| `POST` | `/api/admin/webhooks/{id}/toggle`、`/test` | 启停 `{enabled}` / 发送测试事件 |
| `GET` | `/api/admin/webhooks/{id}/deliveries` | 最近投递记录（持久化任务重启后继续重试） |
| `GET/PUT` | `/api/admin/webhook-settings` | `{allow_private, allow_http}`，默认仅公网 HTTPS，高级选项需显式开启 |
| `GET/PUT` | `/api/admin/indexnow` | 获取状态 `{enabled,key,site_url,key_file,ready,log,error?}` / 开关 `{enabled}` |
| `POST` | `/api/admin/indexnow/regenerate`、`/submit` | 重新生成 Key / 异步重推全站公开 URL（返回 `{queued,total}`） |
| `GET` | `/api/admin/newsletter/subscribers`、`/stats`、`/export` | 订阅者分页筛选、状态统计、防注入 CSV 导出 |
| `DELETE` | `/api/admin/newsletter/subscribers/{id}` | 删除订阅者 |
| `GET/POST` | `/api/admin/newsletter/campaigns` | 活动列表 / 创建 `{subject, content_md}` |
| `GET/PUT/DELETE` | `/api/admin/newsletter/campaigns/{id}` | 详情 / 更新 / 删除（仅草稿可删除） |
| `POST` | `/api/admin/newsletter/campaigns/{id}/preview`、`/test`、`/send`、`/retry` | 预览、测试邮件、群发 active 订阅者、仅重试失败投递 |
| `GET` | `/api/admin/newsletter/campaigns/{id}/deliveries` | 活动投递记录 |

补充规则：

- 备份密码只在 POST body 中传输，不进入 URL、日志或数据库；加密备份采用 scrypt 参数校验与分块 AES-256-GCM，防篡改/截断，失败清理临时文件；恢复前必须成功创建快照，快照失败不应用恢复。
- 回收站内容保留 slug；公开列表/详情/搜索/RSS/Sitemap/计数/上下篇均排除软删除内容，恢复后重建搜索索引。`site.recycle_retention_days` 默认 30（0=不清理）。
- 301 仅处理 `GET/HEAD` 并保留 query string，不处理 `/api`、`/admin`、`/media`、`/assets` 等保留路径；目标失效（回收站/删除）时返回 404，恢复后自动生效。
- Webhook 支持平台 `generic`/`wecom`/`dingtalk`/`feishu`/`telegram`；通用请求体 `{event, timestamp, data}`，带 `X-Mote-Signature: sha256=<hex>`（对 `timestamp+"."+rawBody` 做 HMAC-SHA256）。事件含内容发布/更新/删除、评论创建/通过/回复、友链通过/拒绝、备份失败/恢复、监测异常/恢复与 `webhook.test`。
- IndexNow Key 为 8–128 位 URL 安全随机串，启用后通过 `GET /<key>.txt` 公开（`no-store`）；文章/页面首次公开或公开更新入队（300 秒去重），草稿/隐藏/回收站内容不入队，分批最多 100 URL。`site.url` 需为合法公网 `http(s)` 地址（保存配置不依赖 DNS 解析）。
- 模块管理：`links`/`probe`/`monitor`/`stats` 默认开启；`webhooks`/`indexnow`/`newsletter` 默认关闭，需手动开启。关闭模块后对应后台导航/设置区、公开接口与后台接口返回 404，后台任务停止但不删除已有数据。Webhook 设置已并入「设置 → 通知设置」，IndexNow 设置已并入「设置 → SEO 设置」，左侧导航不再有独立「集成」分组；Newsletter 管理仍在「互动 → 邮件订阅」。
- Newsletter 邮件（确认、退订、群发）统一使用通知设置的品牌化邮件外壳（站点 Logo、站点名、描述与页脚版权），活动预览/测试/群发一致；`site.newsletter_form_enabled` 需同时开启 `newsletter` 模块才显示页脚订阅表单。
- 前台列表页标签支持多选（点击选中、再次点击反选），多标签按 AND 过滤；`tags` 查询参数为逗号分隔 slug（最多 20 个），选择写入 URL，分页与从文章返回保留，离开列表页清除；无结果时返回 200 空状态页面并提供清除标签筛选。

---

### 3.12 修订、专题、媒体 ALT、链接检查与评论反垃圾（v1.0.0）

数据库迁移 v14 新增修订历史、专题、链接检查表和 `media.alt` 列。以下写操作需后台认证并受 CSRF 保护；演示模式下写操作返回 `403 demo_restricted`，链接检查查询仍可读取。

#### 3.12.1 文章/页面修订历史

| Method | URL | 说明 |
|---|---|---|
| `GET` | `/api/admin/posts/{id}/revisions` | 文章修订列表，`data` 按时间倒序，最多 30 项，仅含 `{id, target_type, target_id, title, created_at}` |
| `GET` | `/api/admin/pages/{id}/revisions` | 页面修订列表，结构同上 |
| `GET` | `/api/admin/revisions/{id}` | 修订详情：`{id, target_type, target_id, title, created_at, data}`；文章 `data` 含 title/excerpt/content/cover/category_id/tags/status/allow_comments/pinned/hidden/enc_hint/topic_ids，页面 `data` 含 title/content/status/pinned/hidden |
| `POST` | `/api/admin/revisions/{id}/restore` | 恢复到该版本（空请求体）；成功返回 `{"restored": true, "post": ...}` 或 `"page": ...`；文章为加密时返回 `400 encrypted_post` |

- 每次创建/更新文章或页面会保存一个内容快照；内容与最近版本相同则跳过，每个对象最多保留最近 30 个不同版本。
- 恢复文章/页面会按当前 slug 规则检查冲突并生成新版本、触发公开页面/搜索联动；文章加密状态不支持从历史版本恢复。
- 后台编辑器每 60 秒把未保存内容存入浏览器 `localStorage`；重新进入编辑器时可恢复或丢弃本地草稿，该草稿不会上传到服务端。

#### 3.12.2 专题

| Method | URL | 说明 |
|---|---|---|
| `GET` | `/api/admin/topics` | 专题列表（`data` 为 Topic 数组） |
| `POST` | `/api/admin/topics` | 新建专题；`TopicInput {name, slug, description, sort}`，HTTP 201 |
| `PUT` / `DELETE` | `/api/admin/topics/{id}` | 更新 / 删除专题；删除不会删除文章，仅解除关联 |
| `GET` | `/api/v1/topics` | 公开专题列表（含文章数） |
| `GET` | `/api/v1/topics/{slug}` | 专题详情与文章分页，`data: {topic, posts}` |

- `name` 去空白后 1–60 字符（空/超长返回 `400 invalid_name`），`description` ≤500 字符（`400 description_too_long`），`sort` 为整数（负数归 0）；`slug` 留空自动生成并保证唯一。文章写入使用 `PostInput.topic_ids`，不存在的关联 ID 自动忽略；公开专题详情 `meta` 含 `pagination` 与 `filters.tags`。

#### 3.12.3 媒体 ALT

`PATCH /api/admin/media/{id}/alt` 见 3.8.2；接收 `{alt}`，去空白后 ≤200 字符，超限返回 `400 alt_too_long`，返回更新后的 Media（`alt` 为空时省略）。

#### 3.12.4 失效链接检查

| Method | URL | 说明 |
|---|---|---|
| `GET` | `/api/admin/link-checks` | 最近一次检查结果列表，`meta {enabled, external, interval_hours, last_run}` |
| `POST` | `/api/admin/link-checks/run` | 立即同步检查（最长 90 秒），返回检查结果，`meta {total, broken}` |

检查公开文章与页面正文中的站内链接（如 `/post/`、`/page/`、`/topic/` 等）及可选外链（开启 `link_check_external` 后每轮最多 80 个唯一外链，HEAD 5 秒超时、最多 3 次重定向）。每个结果含 `{id, target_type, url, status, status_code?, error?, checked_at}`，`target_type` 为 `internal`/`external`，`status` 为 `broken`/`ok`。服务运行约 20 秒后首次定时检查，此后每分钟检查是否距上次运行达到 `site.link_check_interval_hours`（1–168，默认 24 小时）。

#### 3.12.5 评论反垃圾设置与错误

`PUT /api/admin/settings` 的 `site` 中新增：

| 字段 | 默认 | 范围 | 说明 |
|---|---|---|---|
| `comment_min_seconds` | 2 | 0–60 | 评论最短填写时间；`0` 关闭，`started_at` 缺失/为 0 时兼容旧客户端不拒绝 |
| `comment_keywords` | 空 | ≤4000 字符 | 关键词/正则，每行、逗号或分号分隔；`re:` 开头按 Go 正则匹配 |
| `comment_max_links` | 2 | 0–20 | 单条评论最多链接数，`0` 不限制 |
| `comment_rate_limit` | 20 | 1–600 | 每 IP 每分钟评论上限 |
| `comment_rate_burst` | 5 | 1–100 | 每 IP 评论突发额度 |
| `link_check_enabled` | true | bool | 是否启用定时链接检查 |
| `link_check_external` | false | bool | 是否检查外链 |
| `link_check_interval_hours` | 24 | 1–168 | 定时检查间隔（小时） |
| `comments_captcha_type` | `math` | `math` / `numeric` / `alphanumeric` / `turnstile` | 验证码类型；选择 `turnstile` 时需同时配置 `turnstile_site_key` 与 `turnstile_secret_key`，均为 Cloudflare Turnstile 免费版密钥（字母、数字、`_`、`-`，≤200 字符）；缺少任一密钥时自动回退到 `math` |
| `turnstile_site_key` | 空 | ≤200 字符 | Cloudflare Turnstile Site Key，会通过公开接口 `meta.captcha_sitekey` 下发 |
| `turnstile_secret_key` | 空 | ≤200 字符 | Cloudflare Turnstile Secret Key，仅服务端用于调用 siteverify，不会出现在公开响应中 |

评论 POST 新增可选 `started_at`（Unix 秒）；关键词/正则命中返回 `400 blocked_content`，链接数超限返回 `400 too_many_links`，触发频率或最短填写时间返回 `429 rate_limited`，验证码错误仍为 `400 invalid_captcha`，`website` 蜜罐命中仍静默成功但不落库。

---

## 4. 公开端接口（阅读/离线）

公开端不需要认证。私有模式下会被拦截（见 1.7）。

### 4.1 站点信息

#### `GET /api/v1/site`

```json
{
  "ok": true,
  "data": {
    "site": {
      "title": "Mote",
      "description": "一个轻量、开放、AI 友好的博客与导航系统",
      "logo": "/media/logo.webp",
      "favicon": "/favicon.ico",
      "language": "zh-CN",
      "private": false,
      "site_url": "https://blog.example.com",
      "footer": "",
      "copyright": "© 2026",
      "icp": "",
      "analytics": "",
      "comments_enabled": true,
      "comments_moderation": true,
      "comments_captcha": false,
      "comments_captcha_type": "math",
      "posts_per_page": 10,
      "archive_per_page": 30,
      "category_per_page": 10,
      "tag_per_page": 10,
      "slug_strategy": "title",
      "default_cover": true,
      "timezone": "Asia/Shanghai",
      "blocked_ips": "",
      "probe": {
        "enabled": false,
        "provider": "cf",
        "label": "CF 探针",
        "url": "",
        "panel_url": ""
      },
      "seo": {
        "default_title": "",
        "default_description": "",
        "share_image": "",
        "canonical_url": "",
        "allow_indexing": true,
        "google_verification": "",
        "bing_verification": ""
      },
      "stats": {
        "umami": {
          "base_url": "",
          "website_id": "",
          "token": "",
          "username": "",
          "password": ""
        },
        "uptime_kuma_url": ""
      }
    },
    "modules": {
      "links": true,
      "probe": true,
      "monitor": true,
      "stats": true,
      "webhooks": false,
      "indexnow": false,
      "newsletter": false
    },
    "version": {
      "version": "1.4.0",
      "commit": "a1b2c3d",
      "build_date": "2026-12-01T10:00:00Z",
      "display": "v1.4.0",
      "repo": "https://github.com/usxs/mote"
    },
    "initialized": true,
    "counts": {
      "posts": 128,
      "moments": 56,
      "pages": 4,
      "categories": 8,
      "tags": 42
    }
  }
}
```

- `site.stats` 被清空，`site.blocked_ips` 为空字符串；不要依赖公开响应里的敏感配置。
- `counts` 可能省略（数据库不可用时）。
- `posts_per_page` 建议作为公开文章列表的默认 `limit`。

### 4.2 文章列表

#### `GET /api/v1/posts`

查询参数：

| 参数 | 默认 | 说明 |
|---|---|---|
| `page` | 1 | 页码 |
| `limit` | `site.posts_per_page` | 最大 50 |
| `q` | — | 标题/摘要/正文搜索 |
| `category` | — | 分类 slug |
| `tag` | — | 标签 slug（兼容单标签） |
| `tags` | — | 逗号分隔的标签 slug，最多 20 个，按 AND 组合（与 `tag` 同时提供时合并） |

响应：

```json
{
  "ok": true,
  "data": [
    {
      "id": 42,
      "slug": "hello-world",
      "title": "Hello World",
      "excerpt": "文章摘要",
      "cover": "/media/cover.webp",
      "category_id": 3,
      "category": {
        "id": 3,
        "name": "Go",
        "slug": "go",
        "description": "",
        "sort": 0,
        "post_count": 12,
        "created_at": 1750000000,
        "updated_at": 1750000000
      },
      "tags": [
        {"id": 1, "name": "Go", "slug": "go"}
      ],
      "status": "published",
      "pinned": false,
      "allow_comments": true,
      "hidden": false,
      "encrypted": false,
      "views": 123,
      "published_at": 1760000000,
      "created_at": 1759000000,
      "updated_at": 1760000000,
      "reading_minutes": 3
    }
  ],
  "meta": {
    "pagination": {
      "page": 1,
      "limit": 10,
      "total": 128,
      "total_pages": 13
    },
    "filters": {
      "category": "",
      "tag": "",
      "q": ""
    }
  }
}
```

- **列表不返回 `content` / `content_html`**；
- 只返回 `status=published`、`published_at<=now`、`hidden=false` 的文章；
- 置顶文章排在最前；
- 如果站点开启默认封面，空 `cover` 会被填上默认封面。

#### `GET /api/v1/categories`

返回全部分类，`post_count` 只统计已发布文章；无分页，按 `sort ASC, id ASC` 排序。没有已发布文章的分类也会返回（`post_count` 为 0）。

```json
{
  "ok": true,
  "data": [
    {
      "id": 3,
      "name": "Go",
      "slug": "go",
      "description": "",
      "sort": 0,
      "post_count": 12,
      "created_at": 1750000000,
      "updated_at": 1750000000
    }
  ]
}
```

#### `GET /api/v1/tags`

返回至少有一篇已发布文章的标签；无分页，按 `post_count DESC, name ASC` 排序。

```json
{
  "ok": true,
  "data": [
    {"id": 1, "name": "Go", "slug": "go", "post_count": 12}
  ]
}
```

### 4.3 文章详情

#### `GET /api/v1/posts/{slug}`

响应：

```json
{
  "ok": true,
  "data": {
    "id": 42,
    "slug": "hello-world",
    "title": "Hello World",
    "excerpt": "文章摘要",
    "content": "# 标题\n\n正文 Markdown",
    "content_html": "<h1>标题</h1><p>正文</p>",
    "cover": "/media/cover.webp",
    "category_id": 3,
    "category": {
      "id": 3,
      "name": "Go",
      "slug": "go",
      "description": "",
      "sort": 0,
      "post_count": 12,
      "created_at": 1750000000,
      "updated_at": 1750000000
    },
    "tags": [
      {"id": 1, "name": "Go", "slug": "go"}
    ],
    "status": "published",
    "pinned": false,
    "allow_comments": true,
    "hidden": false,
    "encrypted": false,
    "views": 124,
    "published_at": 1760000000,
    "created_at": 1759000000,
    "updated_at": 1760000000,
    "reading_minutes": 3
  },
  "meta": {
    "comments_count": 8,
    "comments_enabled": true
  }
}
```

- 每次请求会把 `views` 加 1，并返回加过之后的值；不要用它做精确统计。
- `comments_count` 只统计 `approved` 评论。
- `comments_enabled` = 站点评论总开关 && 文章 `allow_comments` && 文章未加密。
- 加密文章：

```json
{
  "ok": true,
  "data": {
    "id": 43,
    "slug": "secret",
    "title": "加密文章",
    "excerpt": "",
    "content": "",
    "content_html": "",
    "encrypted": true,
    "enc_hint": "请输入口令",
    "locked": true,
    "allow_comments": true,
    "status": "published",
    "views": 0,
    "published_at": 1760000000,
    "created_at": 1759000000,
    "updated_at": 1760000000
  },
  "meta": {
    "comments_count": 0,
    "comments_enabled": false
  }
}
```

### 4.4 解锁加密文章

#### `POST /api/v1/posts/{slug}/unlock`

```json
{"password": "文章口令"}
```

成功：

```json
{
  "ok": true,
  "data": {
    "content": "# 解密后的 Markdown",
    "content_html": "<h1>解密后的 Markdown</h1>"
  }
}
```

- 限流：每 IP 8 次/分钟；
- `400 not_encrypted`：文章未加密；
- `403 wrong_password`：口令错误；
- `429 rate_limited`：尝试过频。

### 4.5 文章评论

#### `GET /api/v1/posts/{slug}/comments`

只返回 `approved` 评论，按 `created_at ASC`：

```json
{
  "ok": true,
  "data": [
    {
      "id": 88,
      "post_id": 42,
      "parent_id": null,
      "name": "Alice",
      "content": "写得好。",
      "created_at": 1760000000
    }
  ],
  "meta": {
    "comments_enabled": true,
    "moderation_required": true,
    "captcha_enabled": false,
    "captcha_type": "math"
  }
}
```

- 加密文章返回 `403 post_locked`；
- 公开评论没有分页，全部返回；
- 不返回邮箱、IP、User-Agent、审核状态。

#### `POST /api/v1/posts/{slug}/comments`

请求：

```json
{
  "name": "Alice",
  "email": "alice@example.com",
  "content": "写得好。",
  "parent_id": null,
  "website": "",
  "started_at": 1760000000,
  "captcha_id": "",
  "captcha_answer": ""
}
```

校验：

| 字段 | 规则 |
|---|---|
| `name` | 1–40 字符 |
| `email` | 可选；≤160 字符；必须是合法邮箱 |
| `content` | 2–2000 字符 |
| `parent_id` | 可选；必须是同一文章下已审核通过的评论 |
| `website` | 蜜罐字段，必须为空；非空时服务端不会写库、不入库，但仍返回 201 + `pending`，用于迷惑机器人 |
| `started_at` | 可选，打开表单时的 Unix 秒；缺失或为 0 时兼容旧客户端不校验最短时间；填写过快（`comment_min_seconds`）返回 429 `rate_limited` |
| `captcha_id` / `captcha_answer` | 开启算术题/字符验证码时必填 |
| `captcha_token` | 开启 Cloudflare Turnstile 时必填，由前端 Turnstile 组件生成并提交服务端校验 |
| 频率 / 内容 | 每 IP 受 `comment_rate_limit`/`comment_rate_burst` 限流；命中 `comment_keywords` 返回 `blocked_content`；正文链接数超过 `comment_max_links` 返回 `too_many_links` |

成功：HTTP 201。

审核开启时：

```json
{
  "ok": true,
  "data": {
    "status": "pending",
    "message": "留言已提交，等待审核。"
  }
}
```

审核关闭时直接发布：

```json
{
  "ok": true,
  "data": {
    "status": "approved",
    "message": "留言已发布。"
  }
}
```

错误：

| HTTP | code | 说明 |
|---|---|---|
| 403 | `comments_disabled` | 站点关闭评论 / 文章关闭评论 / 文章加密 |
| 400 | `invalid_request` | 昵称、正文、邮箱或父评论不合法 |
| 400 | `invalid_captcha` | 验证码错误、过期或 Turnstile 令牌无效 |
| 503 | `captcha_unavailable` | Cloudflare Turnstile 校验服务暂时不可用或请求失败 |
| 400 | `blocked_content` | 评论命中屏蔽关键词/正则 |
| 400 | `too_many_links` | 评论链接数量超过 `site.comment_max_links` |
| 404 | `not_found` | 文章不存在 |
| 429 | `rate_limited` | 超过评论频率限制或填写过快（默认每 IP 20 次/分钟、突发额度 5） |

#### 验证码

#### `GET /api/v1/captcha`

```json
{
  "ok": true,
  "data": {
    "id": "captcha-id",
    "question": "3 + 5 = ?",
    "type": "math"
  }
}
```

- `type`：`math` / `numeric` / `alphanumeric` / `turnstile`；
- 算术题/字符验证码有效期 5 分钟，一次性；当前实现对 numeric/alphanumeric 类型，`question` 里直接包含答案字符，属于现有实现，客户端按原样展示即可；
- 当生效类型为 `turnstile` 时返回 `{"type":"turnstile","sitekey":"0x4AAAAA..."}`，前端使用 Cloudflare Turnstile 组件并在提交时携带 `captcha_token`；若配置为 `turnstile` 但缺少 Site Key 或 Secret Key，会自动回退为 `math`；
- 评论、瞬间、友链列表接口的 `meta` 含当前生效的 `captcha_type`，Turnstile 模式下额外含 `captcha_sitekey`；
- 若站点关闭验证码，返回 404 `captcha_disabled`。

### 4.6 瞬间 / 笔记

#### `GET /api/v1/moments`

```json
{
  "ok": true,
  "data": [
    {
      "id": 9,
      "content": "今天写完了 API 文档。",
      "content_html": "<p>今天写完了 API 文档。</p>",
      "images": ["/media/a.webp"],
      "status": "published",
      "created_at": 1760000000,
      "updated_at": 1760000000
    }
  ]
}
```

- 只返回 `published`；
- `content` / `content_html` 都返回；
- 无分页，服务端硬上限 200 条；
- 没有单条详情接口。
- `meta.moments_comments_enabled`：瞬间评论开关，独立于站点总开关；关闭时前端不显示瞬间评论按钮，`POST /api/v1/moments/{id}/comments` 返回 403 `comments_disabled`。`meta.comments_enabled` 仍是站点总开关，`meta.captcha_enabled` 按瞬间评论开关计算。

### 4.7 页面

#### `GET /api/v1/pages`

```json
{
  "ok": true,
  "data": [
    {
      "id": 4,
      "slug": "about",
      "title": "关于",
      "status": "published",
      "created_at": 1750000000,
      "updated_at": 1760000000
    }
  ]
}
```

- 只返回 `published`；
- **列表不返回正文**；
- 无分页。

#### `GET /api/v1/pages/{slug}`

返回完整页面，包含 `content` / `content_html`。

### 4.8 导航 / 搜索 / 归档

#### `GET /api/v1/nav`

返回分组数组，结构同 3.9（分组对象 + `items` 数组）。

#### `GET /api/v1/nav/{slug}`

返回单个分组。

#### `GET /api/v1/search`

查询参数：

| 参数 | 默认 | 说明 |
|---|---|---|
| `q` | 必填 | ≤100 字符 |
| `limit` | 20 | 最大 50 |

响应：

```json
{
  "ok": true,
  "data": [
    {
      "type": "post",
      "title": "Hello World",
      "slug": "hello-world",
      "excerpt": "文章摘要",
      "created_at": 1760000000
    },
    {
      "type": "page",
      "title": "关于",
      "slug": "about",
      "excerpt": "关于页面",
      "created_at": 1750000000
    },
    {
      "type": "nav",
      "title": "GitHub",
      "url": "https://github.com",
      "excerpt": "常用工具",
      "group": "常用工具"
    }
  ],
  "meta": {
    "query": "hello",
    "count": 3
  }
}
```

- `type`：`post` / `page` / `moment` / `nav`；
- 没有分页，只有 `limit`；
- 搜索索引可能不包含加密文章。

#### `GET /api/v1/archive`

```json
{
  "ok": true,
  "data": [
    {"year": 2026, "month": 12, "count": 8},
    {"year": 2026, "month": 11, "count": 12}
  ]
}
```

### 4.9 离线快照

#### `GET /api/v1/snapshot` 或 `GET /snapshot.json`

**原始 JSON，不是统一包络。**

```json
{
  "version": 1,
  "generated_at": 1760000000,
  "site": {},
  "posts": [],
  "post_details": {
    "hello-world": {
      "data": {},
      "meta": {
        "comments_count": 8,
        "comments_enabled": true
      }
    }
  },
  "pages": [],
  "page_details": {
    "about": {"data": {}}
  },
  "moments": [],
  "nav": [],
  "archive": [],
  "categories": [],
  "tags": []
}
```

- `site` 是完整的 `/api/v1/site` 响应的 `data` 对象，即 `{site, modules, version, initialized, counts}` 这层包装，不是单独的站点设置对象；
- `posts` 是文章列表（不含正文）；
- `post_details` 按 slug 存完整文章 + meta；
- `pages` 列表不含正文，`page_details` 按 slug 存完整页面；
- 快照最多每分钟重建一次；`/snapshot.json` 额外带 5 分钟公共缓存；
- 这是 iOS 做“全站离线缓存”的最佳入口，但数据量随文章数增长。

### 4.10 其他公开端点

| Method | URL | 说明 |
|---|---|---|
| `GET` | `/api/v1/version` | 版本信息 |
| `GET` | `/api/v1/i18n/en` | 英文文案字典 |
| `GET` | `/api/v1/openapi.yaml` | OpenAPI 文档（不完整） |
| `GET` | `/api/v1/ai-prompt` | AI 提示 JSON |
| `GET` | `/api/v1/ai-prompt.md` | AI 提示 Markdown |
| `GET` | `/api/v1/theme` | 当前主题信息及其设置分组、字段和值 |
| `GET` | `/api/v1/links` | 友链列表（受 links 模块控制） |
| `POST` | `/api/v1/links/apply` | 友链申请（受 links 模块控制） |
| `GET` | `/api/v1/probe` | 探针数据（受 probe 模块控制） |
| `GET` | `/api/v1/monitors` | 站点监测数据（受 monitor 模块控制） |
| `POST` | `/api/v1/newsletter/subscribe` | Newsletter 双确认订阅 `{email, website(蜜罐)}`，限流并通用响应防枚举 |
| `GET/POST` | `/newsletter/confirm` / `/api/v1/newsletter/confirm` | 确认落地页（GET 不消费 token）/ POST 确认（token 48h 有效，一次性） |
| `GET/POST` | `/newsletter/unsubscribe` | 退订落地页（GET）与一键退订（POST） |
| `GET` | `/<indexnow-key>.txt` | IndexNow 启用时返回纯文本 Key（`no-store`），优先于前台兜底路由 |
| `GET` | `/feed.xml` / `/rss.xml` | RSS |
| `GET` | `/sitemap.xml` | 站点地图 |
| `GET` | `/robots.txt` | robots，包含 Claude 系列爬虫与代理的 `Disallow: /` |
| `GET` | `/.well-known/tdmrep.json` | 全站文本与数据挖掘保留声明 |

模块关闭时返回纯文本 404，不是 JSON 包络。

---

## 5. 错误码汇总

### 5.1 HTTP 状态

| HTTP | 含义 |
|---|---|
| 200 | 成功 |
| 201 | 创建成功 |
| 204 | CORS 预检成功 |
| 400 | 参数/JSON/业务校验失败 |
| 401 | 未认证、凭证过期、私有站点 |
| 403 | 权限不足、CSRF、只读 key、密码错误 |
| 404 | 资源不存在、模块关闭 |
| 409 | 初始化状态冲突 |
| 413 | 请求体过大 |
| 415 | 上传类型不支持 |
| 429 | 限流 |
| 500 | 服务端错误 |
| 503 | 未初始化、依赖不可用 |

### 5.2 常见 `error.code`

| code | 典型 HTTP | 说明 |
|---|---|---|
| `invalid_json` | 400 | 未知字段、类型错误、JSON 语法错误 |
| `invalid_request` | 400 | 通用参数校验失败 |
| `invalid_title` | 400 | 标题为空/过长 |
| `invalid_slug` | 400 | slug 过长 |
| `invalid_status` | 400 | 状态非法 |
| `invalid_cover` | 400 | 封面地址非法 |
| `invalid_excerpt` | 400 | 摘要过长 |
| `invalid_enc_hint` | 400 | 加密提示过长 |
| `invalid_password` | 400 | 口令过长 |
| `content_too_large` | 400 | 正文/页面内容过大 |
| `too_many_tags` | 400 | 标签数组超过 20 |
| `too_many_images` | 400 | 瞬间图片超过 9 |
| `empty_moment` | 400 | 瞬间无文字也无图片 |
| `invalid_image` | 400 | 图片地址非法 |
| `password_required` | 400 | 加密文章缺少口令 |
| `wrong_password` | 403 | 文章口令错误 |
| `not_encrypted` | 400 | 文章未加密 |
| `not_found` | 404 | 资源不存在 |
| `unauthorized` | 401 | 缺少/无效凭证 |
| `read_only_key` | 403 | 只读 key 写操作 |
| `session_required` | 403 | 需要 Cookie 会话 |
| `csrf` | 403 | CSRF 校验失败 |
| `private_site` | 401 | 私有站点 |
| `ip_blocked` | 403 | IP 被封禁 |
| `rate_limited` | 429 | 限流 |
| `invalid_credentials` | 401 | 登录失败 |
| `challenge_expired` | 400 | MFA challenge 过期 |
| `invalid_code` | 401 | MFA 验证码错误 |
| `invalid_captcha` | 400 | 评论验证码错误 |
| `blocked_content` | 400 | 评论命中屏蔽关键词/正则 |
| `too_many_links` | 400 | 评论链接数量超限 |
| `alt_too_long` | 400 | 媒体 ALT 超过 200 字符 |
| `encrypted_post` | 400 | 加密文章不支持从历史版本恢复 |
| `invalid_name` | 400 | 专题名称不合法 |
| `description_too_long` | 400 | 专题描述超过 500 字符 |
| `comments_disabled` | 403 | 评论关闭 |
| `post_locked` | 403 | 加密文章禁止评论 |
| `unsupported_type` | 415 | 上传类型不支持 |
| `file_too_large` | 413 | 上传文件过大 |
| `upload_failed` | 400 | 上传保存失败 |
| `delete_failed` | 500 | 删除媒体文件失败 |
| `setup_required` | 503 | 站点未初始化 |
| `internal_error` | 500 | 未捕获的服务端错误 |

---

## 6. 建议补充的移动端接口 / 能力

以下按优先级排列；已实现的能力在对应小节标注，其余仍待补，iOS 只能绕行或等待后端实现。

### P0：阻断 iOS 体验

#### 6.1 移动端 Token 登录（替代 Cookie 换 Key）

现状：iOS 必须先用 Cookie 登录，再创建 API Key；Cookie 管理、CSRF、7 天过期都不适合纯原生 App。

建议：

```http
POST /api/auth/token
Content-Type: application/json

{
  "username": "admin",
  "password": "......",
  "device_name": "iPhone 15",
  "mfa_code": "123456"
}
```

响应：

```json
{
  "ok": true,
  "data": {
    "access_token": "mat_...",
    "refresh_token": "mrt_...",
    "token_type": "Bearer",
    "expires_in": 3600,
    "refresh_expires_in": 2592000,
    "scope": "write"
  }
}
```

- access token 短有效期（15–60 分钟）；
- refresh token 长有效期（30 天）、可轮换、可撤销；
- 不依赖 Cookie，不需要 CSRF；
- 与现有 API Key 并存，`Authorization: Bearer` 可复用。

#### 6.2 Token 刷新

```http
POST /api/auth/refresh

{"refresh_token": "mrt_..."}
```

响应新的 access/refresh token；旧 refresh token 立即失效（轮换）。刷新失败返回 401，App 回到登录页。

#### 6.3 扫码 / 设备配对（V1 已实现，v0.9.8 增强）

V1 采用**直接绑定长期 write API Key**的方式，不使用一次性配对码，也不使用账密登录。v0.9.8 起绑定设备与普通 API Key 通过 `kind` 隔离并拥有独立的设备接口。

流程：

1. 已登录的浏览器在“系统 → 移动端 App”点击生成绑定二维码：

```http
POST /api/admin/mobile/bind
```

2. 后端创建新的 write API Key（`kind="app"`），并返回：

```json
{
  "url": "https://blog.example.com",
  "key": "msk_...",
  "api_key": {
    "id": 4,
    "name": "App · 2026-12-16 16:50",
    "kind": "app",
    "scope": "write"
  },
  "qr_content": "{\"url\":\"https://blog.example.com\",\"key\":\"msk_...\"}",
  "qr_data_url": "data:image/png;base64,...",
  "warning": "二维码等同于超级管理员凭证，绑定过程会为 App 颁发具有超级管理员权限的个人令牌。不要分享或保存绑定二维码，并妥善保管已绑定设备。",
  "notice": "请立刻用 Mote App 扫码绑定，此密钥只会显示一次。"
}
```

3. 二维码内容为 JSON：

```json
{"url":"https://blog.example.com","key":"msk_..."}
```

4. Mote App 扫码后先调用 `GET /api/auth/me`，验证 `authenticated == true` 且 `scope == "write"`，通过后再写入系统安全存储。
5. 绑定页提供“手动输入站点 URL 与 API Key”作为无摄像头或模拟器兜底。

设备管理接口：

- `GET /api/admin/mobile/devices`：列出已绑定移动端设备（仅 `kind="app"`，`GET /api/admin/api-keys` 不包含它们）。
- `DELETE /api/admin/mobile/devices/{id}`：移除绑定设备并吊销其令牌；普通 API Key 走 `DELETE /api/admin/api-keys/{id}`，两类接口互不越界，交叉删除返回 404。
- 服务端通过 `X-Mote-Device` 记录 `last_used_ip` / `last_used_device`；后台按型号/系统识别设备图标，不能依赖绑定时生成的 `App · 时间` 名称判断平台。
- 升级到数据库 v9 会清空旧 `api_keys` 与旧绑定设备（均需重新创建/绑定）。

安全要求与已知限制：

- 二维码等同于超级管理员凭证，必须展示警告：“二维码等同于超级管理员凭证，绑定过程会为 App 颁发具有超级管理员权限的个人令牌。不要分享或保存绑定二维码，并妥善保管已绑定设备。”
- 二维码不设过期时间；每次生成都会创建新的 Key；撤销绑定使用 `DELETE /api/admin/mobile/devices/{id}`。
- 仍有一次性配对码、稳定设备指纹 / 设备历史等待补能力；不要移除现有绑定页的安全提示。

#### 6.4 草稿自动保存 / 版本历史

现状（v1.0.0 更新）：**已实现**文章与页面的修订历史与手动恢复（`GET /api/admin/posts/{id}/revisions`、`GET /api/admin/pages/{id}/revisions`、`GET /api/admin/revisions/{id}`、`POST /api/admin/revisions/{id}/restore`，每对象保留最近 30 个不同版本，见 3.12.1）；后台编辑器会每 60 秒把未保存内容写入浏览器本地草稿，可在重新打开时恢复或丢弃。
仍缺：**服务端自动保存、版本冲突检测（409）与局部 `PATCH`**；`PUT /api/admin/posts/{id}` 仍是全量替换，移动端编辑前仍须先 GET 完整对象。若后续补服务端自动保存，建议采用：

```http
POST /api/admin/posts/{id}/autosave
```

请求 `{title, content, base_updated_at}`，响应 `{saved_at, updated_at, conflict}`；`base_updated_at` 与服务端当前值不一致时返回 `409 conflict` 并带上服务端最新版本。

#### 6.5 补齐分页

现状：以下接口无分页，数据量大时 iOS 无法增量加载：

- `GET /api/admin/moments`（硬上限 200）
- `GET /api/admin/pages`
- `GET /api/admin/categories`
- `GET /api/admin/tags`
- `GET /api/v1/moments`（硬上限 200）
- `GET /api/v1/pages`
- `GET /api/v1/categories`
- `GET /api/v1/tags`
- `GET /api/v1/posts/{slug}/comments`
- `GET /api/v1/search`（只有 limit）

建议统一支持 `page` / `limit`，返回 `meta.pagination`；公开评论和搜索可增加 `cursor` 游标。

#### 6.6 APNs / 推送注册

现状：服务端通知只支持 SMTP 邮件和 Bark，没有 APNs/FCM 设备注册，iOS 收不到新评论/审核通知。

建议：

```http
POST /api/admin/push/devices
```

```json
{
  "platform": "ios",
  "token": "apns-device-token",
  "name": "iPhone 15",
  "topics": ["comment", "comment_approved", "update"]
}
```

- `DELETE /api/admin/push/devices/{id}` 注销；
- 服务端保存 device token，评论/审核事件触发 APNs；
- 需要处理 token 失效和重复注册。

### P1：体验优化

#### 6.7 HEIC/HEIF 上传

现状：只接受 JPEG/PNG/GIF/WebP/AVIF。iOS 相册默认 HEIC，用户直接选原图会 415。

建议二选一：

- 服务端增加 `image/heic`、`image/heif`，用 libheif/ImageMagick 转 WebP；
- 或在文档/客户端明确要求先转 JPEG，并提供客户端压缩参数建议。

#### 6.8 单条瞬间详情

```http
GET /api/v1/moments/{id}
```

便于分享链接、评论锚点、详情页刷新。当前只能拉全量列表再本地查找。

#### 6.9 管理员回复评论

```http
POST /api/admin/comments/{id}/reply
```

```json
{"content": "感谢反馈！"}
```

- 以管理员身份直接生成 `approved` 回复；
- 或提供 `POST /api/admin/comments` 指定 `post_id` / `parent_id` / `status`。

#### 6.10 批量审核 / 批量删除

```http
POST /api/admin/comments/batch
```

```json
{
  "ids": [1, 2, 3],
  "action": "approve"
}
```

`action`：`approve` / `spam` / `reject` / `delete`。移动端审核列表需要这个能力。

#### 6.11 增量同步

现状：`/api/v1/snapshot` 是全量，文章多时流量大。

建议：

```http
GET /api/v1/sync?since=1760000000&cursor=...
```

返回自 `since` 之后变更的文章/页面/瞬间/评论计数，或支持 `ETag` / `If-None-Match` 让客户端 304。

#### 6.12 可恢复上传

现状：25 MB 单次 multipart，无分片、无断点续传、无进度回调。

建议：

- `POST /api/admin/media/init` 创建上传会话；
- `PUT /api/admin/media/{upload_id}/chunks/{n}` 分片；
- `POST /api/admin/media/{upload_id}/complete` 合并；
- 或返回对象存储预签名 URL，让 iOS 直传。

#### 6.13 OpenAPI 补全 / 生成客户端

现状：`api/openapi.yaml` 只覆盖部分接口，且存在与代码不一致的地方。

建议补全所有管理端接口、错误响应、分页参数和 `PostInput` 的严格 schema，然后用 `swift-openapi-generator` 生成 iOS 客户端，减少手写 DTO 的未知字段问题。

#### 6.14 列表补充字段

管理端文章列表目前没有：

- `comment_count`
- `word_count`
- `content_html` 摘要

移动端列表如果要显示评论数/字数，只能逐篇请求详情。建议在列表项中增加 `comment_count`、`word_count`。

#### 6.15 设备 / Key 管理增强

- 已实现：API Key 记录 `last_used_ip`、`last_used_device`；`api_keys.kind` 区分普通 Key（`api`）与移动端绑定设备（`app`）；后台“系统 → 移动端 App”通过 `GET/DELETE /api/admin/mobile/devices` 展示并一键移除已绑定设备；普通 API Key 列表不再出现绑定设备；
- 待补：`expires_at`、稳定的 `device_id`、设备型号 / IP 的历史记录；
- 支持轮换（创建新 key 后旧 key 宽限期失效）；
- `GET /api/auth/me` 增加 `expires_at`（会话）和 `key_id`（API Key）；
- 支持“撤销所有设备”。

---

## 7. 附录

### 7.1 路由与源码位置

| 功能 | 源码 |
|---|---|
| 路由表 | `internal/server/server.go`（含 `registerFeatureRoutes`）、`internal/server/features.go`（修订/专题/媒体 ALT/链接检查/反垃圾） |
| 统一响应 / 参数解析 | `internal/server/helpers.go` |
| 登录 / 会话 / API Key | `internal/server/auth.go` |
| 文章 / 分类 / 标签 / 瞬间 / 页面 / 评论 / 导航 | `internal/server/admin.go`；文章/页面修订实现见 `internal/store/features.go` |
| 公开 API | `internal/server/public.go`、`internal/server/redirects.go`、`internal/server/newsletter.go` |
| 媒体上传 | `internal/server/media.go` |
| 回收站 / 301 | `internal/server/recycle.go`、`internal/server/redirects.go`、`internal/store/recycle.go` |
| 备份加密与恢复 | `internal/server/backup_crypto.go`、`internal/backup/crypto.go` |
| 内容导入导出 / WXR | `internal/server/contentio.go`、`internal/contentio/` |
| Webhook / IndexNow | `internal/server/webhooks.go`、`internal/server/indexnow.go`、`internal/webhook/` |
| Newsletter | `internal/server/newsletter.go`、`internal/store/newsletter.go` |
| 安全出站 HTTP | `internal/safehttp/` |
| 站点设置 | `internal/server/settings.go` |
| 离线快照 | `internal/server/snapshot.go` |
| 数据模型 | `internal/store/models.go` |
| 文章存储逻辑 | `internal/store/content.go` |
| 瞬间 / 页面 / 评论 / 媒体存储 | `internal/store/misc.go` |
| 统计 | `internal/store/admin.go:204` |
| OpenAPI | `api/openapi.yaml` |
| 旧文档 | `docs/api.md` |

### 7.2 与旧文档 / OpenAPI 的已知差异

1. `docs/api.md` 声称文章列表包含 `content_html`，**实际不包含**；列表查询使用 `postSelectFields(false)`，返回 `'' AS content, '' AS content_html`。
2. `api/openapi.yaml` 的 `PostInput.required` 包含 `content`，但服务端实际允许 `content` 为空；标题才是必填。
3. 服务端允许 `tags` 最多 20 个，但存储层只保留前 12 个；不要依赖第 13–20 个标签。
4. 媒体列表服务端默认 `limit=30`，存储层默认 24；以接口层 30 为准。
5. `POST /api/admin/posts` 的 `status` 省略时默认 `draft`，不是 `published`。
6. `PUT /api/admin/posts/{id}` 是全文替换，不是部分更新；旧文档没有强调这一点。
7. `PUT /api/admin/pages/{id}` 的 `status` 省略会重置为 `draft`，不是保留原状态。
8. `PUT /api/admin/moments/{id}` 的 `status` 省略会保留原状态（与页面相反）。
9. `GET /api/auth/me` 不要求认证，未登录返回 200 + `authenticated:false`，不是 401。
10. 模块关闭（links/probe/monitor/stats）返回纯文本 404，不是 `{ok:false}` 包络。
11. API Key 创建只允许 Cookie 会话，API Key 自己不能创建新 Key；但当前 `GET/DELETE /api/admin/api-keys` 与 `GET/DELETE /api/admin/mobile/devices` 未限制凭证种类（仅按 `kind` 隔离数据），`read` key 可列出、`write` key 可删除，属于待收紧的访问控制点。
12. 公开端文章详情每次请求都会增加浏览量；列表不会。
13. 数据库 v9 迁移会执行 `ALTER TABLE api_keys ADD COLUMN kind` 并清空全部旧 `api_keys`（普通 Key 与绑定设备），升级后旧密钥全部失效，需要重新创建 / 绑定。

### 7.3 移动端实现检查清单

- [ ] 用 `URLSession` + `HTTPCookieStorage` 完成首次登录和 API Key 创建。
- [ ] API Key 存 Keychain，不写 UserDefaults / 日志。
- [ ] 所有写请求只发送 DTO 白名单字段，避免 `invalid_json`。
- [ ] 更新文章前先 GET 详情，构造完整 `PostInput`。
- [ ] 上传前把 HEIC 转 JPEG，并压缩到 25 MB 以内。
- [ ] 处理 401：清除本地凭证，回到绑定页。
- [ ] 处理 403 `read_only_key`：提示重新创建 write key。
- [ ] 列表分页按 `meta.pagination.total_pages` 停止。
- [ ] 离线缓存使用 `/api/v1/snapshot`，并记录 `generated_at`。
- [ ] 私有站点模式：启动时先请求 `/api/v1/site`，若 401 `private_site` 则提示需要站点访问权限。
- [ ] 加密文章：详情返回 `locked=true` 时展示口令输入，调用 unlock 后本地渲染 `content_html`。
- [ ] 评论提交后根据 `status` 展示“已发布”或“待审核”。
