# 主题开发指南

本文面向为 Mote 编写前端主题的开发者。Mote 的后端、后台、公开 API 和媒体文件始终由同一个 Go 进程提供；主题只需要提供静态 HTML、CSS、JavaScript 和图片。

- 主题运行在站点同源下，API 地址使用相对路径，例如 `/api/v1/posts`。
- 主题不能执行服务端代码，也不需要 Node、打包器或 CDN。
- 主题只能调用公开 API，不能调用 `/api/admin/*`，更不能把 API Key 写进前端。
- Mote 始终内置默认主题作为兜底；外部主题损坏或删除后，站点会自动回到默认主题。

## 1. 最小主题

一个主题就是一个目录，目录名就是主题 ID：

```text
themes/my-theme/
├── theme.json          # 必需，主题元数据和设置表单
├── index.html          # 必需，页面入口
├── preview.png         # 可选，后台预览图
└── assets/
    ├── style.css
    └── app.js
```

创建 `theme.json`：

```json
{
  "id": "my-theme",
  "name": "My Theme",
  "version": "1.0.0",
  "author": "your-name",
  "description": "一个使用 Mote 公开 API 的静态主题。",
  "preview": "preview.png"
}
```

创建 `index.html`。下面是最小可运行骨架，包含 Mote 需要的 SEO 占位符和 SSR 注入点：

```html
<!doctype html>
<html lang="zh-CN" data-seo-lang data-theme="light">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <meta name="color-scheme" content="light dark">
  <!--seo:start--><!--seo:end-->
  <link rel="stylesheet" href="/assets/style.css">
  <script src="/assets/config.js"></script>
</head>
<body>
  <header class="site-header" id="site-header"></header>

  <main id="main">
    <p>正在加载…</p>
  </main>

  <footer class="site-footer" id="site-footer"></footer>

  <noscript>此主题需要启用 JavaScript。</noscript>
  <script src="/assets/app.js"></script>
</body>
</html>
```

`assets/app.js` 的最小启动逻辑：

```js
const app = document.getElementById('main');

async function api(path) {
  const res = await fetch(path, {
    headers: { Accept: 'application/json' },
    credentials: 'same-origin'
  });
  let body = null;
  try {
    body = await res.json();
  } catch (err) {
    // 非 JSON 响应
  }
  if (!res.ok || !body || body.ok !== true) {
    const err = new Error((body && body.error && body.error.message) || `请求失败：${res.status}`);
    err.status = res.status;
    err.code = body && body.error && body.error.code;
    throw err;
  }
  return body;
}

async function boot() {
  try {
    const siteRes = await api('/api/v1/site');
    const postsRes = await api('/api/v1/posts?page=1');

    const site = siteRes.data.site;
    document.title = site.title;
    document.getElementById('site-header').innerHTML =
      `<a href="/">${escapeHTML(site.title)}</a>`;

    app.innerHTML = postsRes.data.length
      ? `<ul>${postsRes.data.map(post => `
          <li>
            <a href="/post/${encodeURIComponent(post.slug)}">${escapeHTML(post.title)}</a>
            <p>${escapeHTML(post.excerpt || '')}</p>
          </li>`).join('')}</ul>`
      : '<p>还没有文章。</p>';
  } catch (err) {
    app.innerHTML = `<h1>加载失败</h1><p>${escapeHTML(err.message)}</p>`;
  }
}

function escapeHTML(value) {
  return String(value == null ? '' : value).replace(/[&<>"']/g, ch => ({
    '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'
  }[ch]));
}

boot();
```

## 2. 主题发现与安装

Mote 按以下顺序查找外部主题目录：

1. 环境变量 `MOTE_THEMES_DIR`；
2. 程序同级的 `themes/`（存在或可创建时）；
3. 数据目录下的 `themes/`（容器或程序目录只读时的回退）。

本地开发建议显式指定：

```bash
MOTE_THEMES_DIR="$PWD/themes" go run ./cmd/mote
```

后台 **系统 → 主题管理** 会列出目录中的主题，可以激活、删除和上传 `.zip`。切换主题不需要重启；外部主题的静态资源使用 `no-cache`，修改文件后刷新即可。

### `theme.json` 规则

| 字段 | 必需 | 说明 |
| --- | --- | --- |
| `id` | 是 | 必须与目录名一致；只能使用小写字母、数字、点、下划线和短横线，且不能是 `default` |
| `name` | 否 | 展示名称；留空时使用 `id` |
| `version` | 否 | 版本号；留空时视为 `1.0.0` |
| `author` | 否 | 作者 |
| `description` | 否 | 简介 |
| `preview` | 否 | 预览图相对路径，例如 `preview.png` 或 `preview.svg` |
| `settings` | 否 | 后台设置表单 schema，见第 3 节 |

`theme.json` 最大 64 KiB。根目录必须同时存在 `theme.json` 和 `index.html`。`id` 的正则约束为：

```text
^[a-z0-9][a-z0-9._-]{0,63}$
```

### 上传包限制

`.zip` 可以是主题根目录，也可以是只包含一个主题目录的外层目录。Mote 会校验：

- 压缩包不超过 30 MB；
- 单个文件不超过 10 MB；
- 解压后不超过 80 MB；
- 最多 1000 个文件；
- 拒绝绝对路径、`..` 路径穿越、符号链接和非法路径；
- 解压后必须能找到 `theme.json` 和 `index.html`。

## 3. 主题设置

主题可以在 `theme.json` 的 `settings` 中声明设置表单。后台会自动渲染这些控件，并保存、校验、回填值，不需要编写后台代码。

```json
{
  "id": "my-theme",
  "name": "My Theme",
  "version": "1.0.0",
  "settings": [
    {
      "key": "home",
      "label": "首页",
      "description": "首页封面和文章列表。",
      "fields": [
        {
          "key": "hero_title",
          "label": "封面主标题",
          "type": "text",
          "default": "",
          "max_length": 60,
          "placeholder": "留空时使用站点名称"
        },
        {
          "key": "posts_per_page",
          "label": "每页文章数",
          "type": "number",
          "default": 10,
          "min": 1,
          "max": 50,
          "integer": true,
          "unit": "篇"
        },
        {
          "key": "accent_color",
          "label": "主题色",
          "type": "color",
          "default": "#2f6f5e"
        },
        {
          "key": "home_layout",
          "label": "列表布局",
          "type": "select",
          "default": "cards",
          "options": [
            { "label": "双列卡片", "value": "cards" },
            { "label": "单列列表", "value": "list" }
          ]
        }
      ]
    }
  ]
}
```

### 字段类型

| `type` | 说明 | 可用属性 |
| --- | --- | --- |
| `text` | 单行文本 | `default`、`placeholder`、`help`、`max_length` |
| `textarea` | 多行文本 | 同上；未声明 `max_length` 时默认 5000 字符 |
| `number` | 数字 | `default`、`min`、`max`、`integer`、`unit` |
| `boolean` | 开关 | `default`（布尔值） |
| `select` | 下拉选择 | `default`、`options` |
| `url` | URL | 必须是 `http(s)` 地址或站内 `/` 路径 |
| `color` | 颜色 | `#RGB` 或 `#RRGGBB` |

`select` 的 `options` 格式：

```json
{
  "type": "select",
  "default": "auto",
  "options": [
    { "label": "跟随系统", "value": "auto" },
    { "label": "浅色", "value": "light" },
    { "label": "深色", "value": "dark" }
  ]
}
```

### Schema 限制

- 最多 20 个分组、160 个字段、每个 `select` 最多 50 个选项。
- 分组 `key` 和字段 `key` 必须匹配 `^[a-z][a-z0-9_]{0,63}$`，且在各自范围内唯一。
- 分组标题最多 80 个字符；分组描述最多 300 个字符；字段标题最多 80 个字符。
- `help` 最多 400 个字符，`placeholder` 最多 200 个字符，`unit` 最多 20 个字符。
- `number` 的默认值必须是数字；`boolean` 的默认值必须是布尔值；`select` 的默认值必须存在于选项中。
- `max_length` 限制在 0–20000。
- 非 `select` 字段不能声明 `options`。

### 读取设置

主题前端不需要读取后台接口，启动时请求公开接口：

```http
GET /api/v1/theme
```

响应：

```json
{
  "ok": true,
  "data": {
    "theme": {
      "id": "my-theme",
      "name": "My Theme",
      "version": "1.0.0",
      "author": "your-name",
      "description": "一个使用 Mote 公开 API 的静态主题。",
      "preview": "preview.png",
      "external": true
    },
    "groups": [
      {
        "key": "home",
        "label": "首页",
        "description": "首页封面和文章列表。",
        "fields": [
          {
            "key": "hero_title",
            "label": "封面主标题",
            "type": "text",
            "default": "",
            "placeholder": "留空时使用站点名称",
            "value": "保持好奇"
          },
          {
            "key": "posts_per_page",
            "label": "每页文章数",
            "type": "number",
            "default": 10,
            "min": 1,
            "max": 50,
            "integer": true,
            "unit": "篇",
            "value": 10
          }
        ]
      }
    ]
  }
}
```

`value` 是已经合并默认值后的当前值，类型与字段类型一致。前端可以把它整理成普通对象：

```js
const res = await api('/api/v1/theme');
const values = {};
for (const group of res.data.groups) {
  for (const field of group.fields) {
    values[field.key] = field.value;
  }
}
```

注意事项：

- `GET /api/v1/theme` 只返回**当前激活主题**的设置；切换主题后重新请求即可。
- 主题设置是公开数据，**不要放 API Key、密码、Token 等秘密**。
- 外部主题的值保存在设置表的 `theme.<theme-id>.<field-key>`；主题升级后 schema 中已不存在的旧值会被忽略。
- 后台保存接口是 `GET/PUT /api/admin/theme-settings`，仅供后台使用。PUT 请求体为 `{"theme_id":"...","values":{...}}`；提交过期主题会返回 `409 theme_changed`。主题前端不需要调用它。
- 内置默认主题使用同一套机制，设置项会映射回原有的 `site.*` 配置，因此主题设置页和旧接口保持兼容。

## 4. `index.html` 与服务端注入

### 4.1 SEO 注入

Mote 会在 `index.html` 中查找下面两个**原样**标记，并把当前页面的标题、描述、Open Graph、Twitter Card、canonical 和 JSON-LD 插入中间：

```html
<!--seo:start--><!--seo:end-->
```

建议放在 `<head>` 中。使用该占位符时不要再放第二个静态 `<title>`，否则会出现重复标题。

站点语言通过下面的标记替换：

```html
<html lang="zh-CN" data-seo-lang>
```

后端只会替换完整的 `lang="zh-CN" data-seo-lang` 字符串。自定义初始语言可以保留该结构，由后台语言设置接管。

### 4.2 SSR 正文注入

如果 `index.html` 包含 `<main id="main">` 和对应的 `</main>`，后端会把当前路由的服务端渲染 HTML 插入其中。这样即使客户端 JavaScript 尚未执行，爬虫和慢速客户端也能看到正文。

```html
<main id="main">
  <p>正在加载…</p>
</main>
```

客户端启动后应当用前端渲染结果替换 `#main` 的内容。SSR 注入的标记使用默认主题的类名；外部主题可以只把它作为兜底，也可以为这些基础类名提供少量样式。

并不是所有自定义路径都有 SSR 内容。Mote 当前为以下路由生成可索引的正文：首页、文章、页面、瞬间、导航、归档、搜索、友链、分类、标签、探测页。主题应优先使用这些路径。

### 4.3 运行时配置

```html
<script src="/assets/config.js"></script>
```

后端动态生成该文件，内容类似：

```js
window.MOTE_CONFIG = {
  "siteName": "Mote",
  "description": "一个轻量、开放、AI 友好的博客与导航系统",
  "version": "0.8.1",
  "apiTimeout": 8000,
  "snapshotUrl": "/snapshot.json"
};
```

它是可选的。主题也可以直接请求 `/api/v1/site` 获取完整站点信息。`/assets/config.js` 缓存 60 秒。

## 5. 前台路由

Mote 的服务端会把这些路径识别为公开页面；外部主题的 `index.html` 会被用于渲染，具体页面内容通常由主题 JavaScript 请求 API 后生成：

| 路径 | 页面 |
| --- | --- |
| `/` | 首页文章列表 |
| `/post/{slug}` | 文章详情 |
| `/page/{slug}` | 独立页面 |
| `/moments` | 瞬间 |
| `/nav` | 导航 |
| `/archive` | 归档 |
| `/search?q={keyword}` | 搜索 |
| `/links` | 友链 |
| `/category/{slug}` | 分类文章列表 |
| `/tag/{slug}` | 标签文章列表 |
| `/probe`、`/detection` | 探针/检测页 |

主题内部跳转建议使用上面的路径。不要使用相对路径引用静态资源：在 `/post/foo` 下，`assets/app.js` 会被解析成 `/post/assets/app.js`，应当写成 `/assets/app.js`。

访问不存在的路径时，服务端会返回 `404`，但页面仍由主题的 `index.html` 承载；主题应提供自己的 404 状态视图，不要假设 API 一定成功。

## 6. API 通用约定

### 6.1 地址与认证

- 所有公开 API 前缀：`/api/v1`。
- 不使用跨域地址，不写死域名；主题和 API 同源。
- 公开读接口不需要登录，也不要携带 API Key。
- 主题不能调用管理接口。评论和友链申请是公开写接口，浏览器同源请求即可。
- 公开写接口会校验同源 `Origin`/`Referer`，并做频率限制。不要把主题部署到另一个域名后直接跨域写。

### 6.2 成功与失败信封

成功：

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
    "code": "not_found",
    "message": "文章不存在"
  }
}
```

HTTP 状态码同时表达语义：`400` 参数错误、`401` 未登录、`403` 禁止、`404` 不存在、`409` 冲突、`413` 过大、`429` 限流、`500` 服务端错误、`503` 未初始化。

### 6.3 分页

列表接口的 `meta.pagination`：

```json
{
  "pagination": {
    "page": 1,
    "limit": 10,
    "total": 42,
    "total_pages": 5
  }
}
```

常用查询参数：

| 参数 | 说明 |
| --- | --- |
| `page` | 页码，从 1 开始 |
| `limit` | 每页数量；文章列表最大 50 |
| `category` | 分类 slug |
| `tag` | 标签 slug |
| `q` | 文章列表内搜索关键词 |

### 6.4 时间与资源地址

- 所有时间戳都是 **Unix 秒**（UTC），不是毫秒。
- 展示日期时使用站点设置里的 `timezone`，例如 `Asia/Shanghai`。
- 图片、封面和媒体地址可能是 `/media/...` 这样的站内绝对路径，也可能是完整的 `http(s)` URL。渲染时直接使用；站内路径不要加主题目录前缀。
- 文章正文使用 `content_html`（服务端已经渲染的 HTML）。标题、摘要、导航名称等普通字段必须经过 HTML 转义。

## 7. 公开 API

### 7.1 站点信息

```http
GET /api/v1/site
```

```json
{
  "ok": true,
  "data": {
    "site": {
      "title": "Mote",
      "description": "一个轻量、开放、AI 友好的博客与导航系统",
      "logo": "",
      "favicon": "",
      "language": "zh-CN",
      "private": false,
      "site_url": "",
      "footer": "",
      "copyright": "",
      "icp": "",
      "comments_enabled": true,
      "comments_moderation": true,
      "comments_captcha": false,
      "comments_captcha_type": "math",
      "posts_per_page": 10,
      "archive_per_page": 30,
      "category_per_page": 10,
      "tag_per_page": 10,
      "timezone": "Asia/Shanghai",
      "default_cover": false,
      "seo": {}
    },
    "modules": {
      "links": true,
      "probe": true,
      "monitor": true,
      "stats": true
    },
    "version": {
      "version": "0.8.1",
      "commit": "abc1234",
      "build_date": "2026-12-11T00:00:00Z",
      "display": "0.8.1",
      "repo": "https://github.com/usxs/mote"
    },
    "initialized": true,
    "counts": {
      "posts": 12,
      "moments": 3,
      "pages": 2,
      "categories": 4,
      "tags": 9
    }
  }
}
```

用途：

- 设置导航、页脚、Logo、语言和评论开关。
- 根据 `modules` 隐藏关闭的模块入口。模块关闭后对应 API 返回 `404`，例如 `links` 关闭时不要展示友链入口。
- `posts_per_page`、`archive_per_page`、`category_per_page`、`tag_per_page` 可作为列表请求的默认 `limit`。
- `private` 为 `true` 时，访问控制由 Mote 负责；主题不要尝试绕过。

### 7.2 主题设置

```http
GET /api/v1/theme
```

响应结构见第 3 节。前端启动时请求一次即可。

### 7.3 文章列表

```http
GET /api/v1/posts?page=1&limit=10&category=tech&tag=go&q=mote
```

`data` 是文章数组，`meta` 包含分页和当前筛选：

```json
{
  "ok": true,
  "data": [
    {
      "id": 1,
      "slug": "hello-mote",
      "title": "Hello Mote",
      "excerpt": "第一篇文章。",
      "cover": "/media/2026/12/hello.webp",
      "category_id": 1,
      "category": {
        "id": 1,
        "name": "技术",
        "slug": "tech",
        "description": "",
        "sort": 0,
        "post_count": 8,
        "created_at": 1760000000,
        "updated_at": 1760000000
      },
      "tags": [
        { "id": 1, "name": "Go", "slug": "go", "post_count": 3 }
      ],
      "status": "published",
      "pinned": false,
      "allow_comments": true,
      "hidden": false,
      "encrypted": false,
      "views": 42,
      "published_at": 1760000000,
      "created_at": 1760000000,
      "updated_at": 1760000000,
      "reading_minutes": 5
    }
  ],
  "meta": {
    "pagination": {
      "page": 1,
      "limit": 10,
      "total": 42,
      "total_pages": 5
    },
    "filters": {
      "category": "",
      "tag": "",
      "q": ""
    }
  }
}
```

只返回已发布、未隐藏且已到发布时间的文章。`category` 和 `tags` 可能为空数组。列表中的正文摘要字段可省略，卡片优先使用 `excerpt` 和 `cover`。

### 7.4 文章详情

```http
GET /api/v1/posts/{slug}
```

`data` 是完整的文章对象，额外包含 `content` 和 `content_html`；`meta`：

```json
{
  "neighbors": {
    "prev": { "slug": "older-post", "title": "更早的文章" },
    "next": { "slug": "newer-post", "title": "更新的文章" }
  },
  "comments_count": 3,
  "comments_enabled": true
}
```

- `prev` 是时间上更早的一篇，`next` 是更新的一篇，均可能为 `null`。
- 详情请求会增加一次阅读量。
- 加密文章只返回 `locked: true`、`enc_hint`，正文和摘要为空，并且 `comments_enabled` 为 `false`。不要直接展示加密文章的正文区域。

### 7.5 解锁加密文章

```http
POST /api/v1/posts/{slug}/unlock
Content-Type: application/json

{ "password": "口令" }
```

成功：

```json
{
  "ok": true,
  "data": {
    "content": "Markdown 原文",
    "content_html": "<p>渲染后的正文</p>"
  }
}
```

- 口令错误：`403 wrong_password`。
- 文章未加密：`400 not_encrypted`。
- 同一 IP 有频率限制；返回 `429 rate_limited`。

解锁结果只对当前响应有效，主题可以缓存在当前页面状态中，但不要把口令写入 URL 或日志。

### 7.6 评论

读取：

```http
GET /api/v1/posts/{slug}/comments
```

```json
{
  "ok": true,
  "data": [
    {
      "id": 10,
      "post_id": 1,
      "parent_id": null,
      "name": "Alice",
      "content": "写得很清楚。",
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

评论是扁平数组，用 `parent_id` 自行构建楼层树。只返回审核通过的评论。

提交：

```http
POST /api/v1/posts/{slug}/comments
Content-Type: application/json

{
  "name": "Alice",
  "email": "alice@example.com",
  "content": "写得很清楚。",
  "parent_id": null,
  "website": "",
  "captcha_id": "",
  "captcha_answer": ""
}
```

字段要求：

| 字段 | 说明 |
| --- | --- |
| `name` | 1–40 个字符 |
| `email` | 可选；填写时必须是合法邮箱，最长 160 字符 |
| `content` | 2–2000 个字符 |
| `parent_id` | 回复的评论 ID；必须是同文章下已通过的评论 |
| `website` |  honeypot，正常用户必须留空 |
| `captcha_id` / `captcha_answer` | 验证码开启时必填 |

响应：

```json
{
  "ok": true,
  "data": {
    "status": "pending",
    "message": "留言已提交，等待审核。"
  }
}
```

- `status` 为 `pending` 或 `approved`，由站点审核设置决定。
- 评论关闭、文章禁止评论或文章加密时返回 `403 comments_disabled`。
- 触发限流返回 `429 rate_limited`。
- 蜜罐字段被填写时服务端会静默返回成功，不会创建评论。

验证码：

```http
GET /api/v1/captcha
```

```json
{
  "ok": true,
  "data": {
    "id": "opaque-id",
    "question": "3 + 5 = ?",
    "type": "math"
  }
}
```

验证码未开启时返回 `404 captcha_disabled`。把 `question` 展示给用户，提交时带上 `captcha_id` 和用户输入的 `captcha_answer`。验证码一次性使用，过期或错误返回 `400 invalid_captcha`。

### 7.7 分类与标签

```http
GET /api/v1/categories
GET /api/v1/tags
```

分类：

```json
{
  "id": 1,
  "name": "技术",
  "slug": "tech",
  "description": "",
  "sort": 0,
  "post_count": 8,
  "created_at": 1760000000,
  "updated_at": 1760000000
}
```

标签：

```json
{
  "id": 1,
  "name": "Go",
  "slug": "go",
  "post_count": 3,
  "created_at": 1760000000
}
```

使用分类/标签页时，用 `/api/v1/posts?category={slug}` 或 `/api/v1/posts?tag={slug}` 获取文章，并配合 `site.category_per_page` / `site.tag_per_page`。

### 7.8 瞬间

```http
GET /api/v1/moments
```

```json
{
  "ok": true,
  "data": [
    {
      "id": 1,
      "content": "今天的天空很好看。",
      "content_html": "<p>今天的天空很好看。</p>",
      "images": ["/media/2026/12/sky.webp"],
      "status": "published",
      "created_at": 1760000000,
      "updated_at": 1760000000
    }
  ]
}
```

只返回公开的瞬间。`images` 可能为空数组。

### 7.9 独立页面

列表：

```http
GET /api/v1/pages
```

详情：

```http
GET /api/v1/pages/{slug}
```

页面对象：

```json
{
  "id": 1,
  "slug": "about",
  "title": "关于",
  "content": "Markdown 原文",
  "content_html": "<p>关于本站。</p>",
  "status": "published",
  "created_at": 1760000000,
  "updated_at": 1760000000
}
```

导航和页脚常用页面列表生成链接；页面详情页使用 `/page/{slug}`。

### 7.10 导航

```http
GET /api/v1/nav
GET /api/v1/nav/{slug}
```

`/api/v1/nav` 返回分组数组：

```json
{
  "id": 1,
  "name": "工具",
  "slug": "tools",
  "description": "常用工具。",
  "sort": 0,
  "collapsed": false,
  "item_count": 2,
  "items": [
    {
      "id": 1,
      "group_id": 1,
      "name": "Mote",
      "url": "https://github.com/usxs/mote",
      "icon": "",
      "favicon": "https://github.com/favicon.ico",
      "initial": "M",
      "icon_kind": "favicon",
      "description": "开源博客系统",
      "sort": 0
    }
  ]
}
```

`icon_kind` 的渲染优先级：

| 值 | 含义 |
| --- | --- |
| `custom` | 使用 `icon` 字段的自定义图标 |
| `favicon` | 使用 `favicon` 字段 |
| `initial` | 使用 `initial` 生成首字色块 |

如果图标为空或加载失败，应回退到 `initial`。外链使用 `target="_blank" rel="noopener noreferrer"`。

### 7.11 搜索

```http
GET /api/v1/search?q=mote&limit=20
```

```json
{
  "ok": true,
  "data": [
    {
      "type": "post",
      "title": "Hello Mote",
      "slug": "hello-mote",
      "url": "/post/hello-mote",
      "excerpt": "第一篇文章。",
      "group": "",
      "created_at": 1760000000
    }
  ],
  "meta": {
    "query": "mote",
    "count": 1
  }
}
```

`type` 可能为 `post`、`page`、`moment`、`nav`。优先使用返回的 `url` 跳转；没有 `url` 时再按类型拼接。

### 7.12 归档

```http
GET /api/v1/archive
```

```json
{
  "ok": true,
  "data": [
    { "year": 2026, "month": 12, "count": 5 },
    { "year": 2026, "month": 11, "count": 3 }
  ]
}
```

该接口只返回年月计数。归档页还需要请求文章列表；可以使用 `/api/v1/posts?page=1&limit={site.archive_per_page}`，或按年月筛选后自行展示。

### 7.13 友链

```http
GET /api/v1/links
```

```json
{
  "ok": true,
  "data": [
    {
      "id": 1,
      "name": "Mote",
      "url": "https://github.com/usxs/mote",
      "icon": "https://github.com/favicon.ico",
      "description": "开源博客系统",
      "sort_order": 0,
      "created_at": 1760000000
    }
  ],
  "meta": {
    "captcha_enabled": false,
    "captcha_type": "math"
  }
}
```

只返回审核通过的友链，且不包含申请邮箱。`links` 模块关闭时该接口返回 `404`。

申请友链：

```http
POST /api/v1/links/apply
Content-Type: application/json

{
  "name": "我的站点",
  "url": "https://example.com",
  "icon": "https://example.com/icon.png",
  "email": "me@example.com",
  "description": "一个个人博客。",
  "website": "",
  "captcha_id": "",
  "captcha_answer": ""
}
```

- `url` 必须是完整的 `http(s)` 地址，最长 500 字符。
- `icon` 可空；填写时必须是完整 URL。
- `description` 最多 500 个字符。
- 重复站点返回 `409 link_exists`。
- 成功返回 `{status:"pending", message}`；`website` 为蜜罐字段。

### 7.14 版本与语言

```http
GET /api/v1/version
```

```json
{
  "ok": true,
  "data": {
    "version": "0.8.1",
    "commit": "abc1234",
    "build_date": "2026-12-11T00:00:00Z",
    "display": "0.8.1",
    "repo": "https://github.com/usxs/mote"
  }
}
```

```http
GET /api/v1/i18n/en
```

返回默认前端使用的英文词典 JSON（**不使用** `{ok,data}` 信封）。只有需要与默认前端保持一致的多语言主题才需要它；也可以完全使用自己的文案。

### 7.15 可选：探针与站点监测

这两个接口受模块开关控制，关闭时返回 `404`：

```http
GET /api/v1/probe
GET /api/v1/monitors
```

探针响应包含 `enabled`、`provider`、`label`、`panel_url`、`servers`、`stats`、`updated_at`；监测响应包含 `monitors` 和 `updated_at`。如果主题只做博客，可以完全忽略这两个接口，仅根据 `site.modules.probe` / `site.modules.monitor` 决定是否显示入口。

### 7.16 离线快照

```http
GET /snapshot.json
```

返回完整公开站点的原始 JSON，**不使用** `{ok,data}` 信封，适合静态托管或离线兜底。字段包括 `version`、`generated_at`、`site`、`posts`、`post_details`、`pages`、`page_details`、`moments`、`nav`、`archive`、`categories`、`tags`。加密文章只包含 `locked: true` 和空正文。

## 8. 页面实现建议

### 8.1 首页

1. 请求 `/api/v1/site` 和 `/api/v1/theme`；
2. 请求 `/api/v1/posts?page={page}`；
3. 根据主题设置渲染封面、文章卡片、分页；
4. 如果 `site.modules.links` 为真，可以展示友链入口；`modules.probe` 控制检测入口。

### 8.2 文章页

1. 从 `location.pathname` 解析 `/post/{slug}`，并 `decodeURIComponent`；
2. 请求 `/api/v1/posts/{slug}`；
3. 如果 `locked`，展示口令表单，提交 `/unlock` 后用返回的 `content_html` 替换正文；
4. 根据 `meta.comments_enabled` 请求评论；`comments_count` 用于标题区；
5. 使用 `meta.neighbors` 渲染上一篇/下一篇。

### 8.3 评论树

```js
function buildTree(list) {
  const map = new Map();
  const roots = [];
  for (const comment of list) {
    map.set(comment.id, { ...comment, children: [] });
  }
  for (const comment of list) {
    const node = map.get(comment.id);
    const parent = comment.parent_id && map.get(comment.parent_id);
    if (parent) parent.children.push(node);
    else roots.push(node);
  }
  return roots;
}
```

### 8.4 404 与错误状态

API 请求失败时区分：

- `404`：展示“页面不存在”，不要显示“网络错误”；
- `429`：提示稍后再试；
- `503 setup_required`：站点尚未初始化；
- 其他：展示可重试的错误状态。

### 8.5 日期与时区

```js
function formatDate(unix, timezone) {
  if (!unix) return '';
  return new Intl.DateTimeFormat('zh-CN', {
    dateStyle: 'medium',
    timeZone: timezone || 'Asia/Shanghai'
  }).format(new Date(unix * 1000));
}
```

### 8.6 图片

- 列表封面使用 `loading="lazy"`。
- 封面为空时使用主题自己的占位视觉，不要请求不存在的图片。
- 友链图标和导航 favicon 加载失败时回退到首字色块。
- 外链加 `rel="noopener noreferrer"`。

## 9. 安全与性能

- 标题、摘要、名称、URL 等普通字段使用 `textContent` 或转义后再拼 HTML；不要直接 `innerHTML` 未经处理的用户内容。
- `content_html` 是服务端渲染的正文，可以直接插入；但仍然不要用它拼接标题、导航等字段。
- 不要在前端保存管理员会话、API Key 或站点密钥。
- 不要调用 `/api/admin/*`；主题只需要公开 API。
- 评论提交需要同源；不要从第三方域名直接 POST。
- 静态资源使用绝对路径，避免在子路由下解析错误。
- 主题资源会被设置为 `no-cache`，可以放心修改后刷新；API 数据按需请求，避免每次渲染重复拉取不变的数据。
- 列表请求使用分页，避免一次拉取全部文章。
- 不要把主题设置设计成公开秘密；它和 `GET /api/v1/theme` 对所有访客可见。

## 10. 本地测试与发布检查

1. 把主题放到 `themes/<theme-id>/`，确保 `theme.json` 的 `id` 与目录名一致。
2. 启动：

   ```bash
   MOTE_THEMES_DIR="$PWD/themes" go run ./cmd/mote
   ```

3. 打开后台 **系统 → 主题管理**，激活主题。
4. 检查首页、文章、页面、瞬间、导航、归档、搜索、友链、分类、标签、404、加密文章、评论、深色/浅色、移动端。
5. 用 `curl -s http://localhost:8787/api/v1/theme | jq` 检查设置是否按 schema 返回。
6. 打包并上传：

   ```bash
   cd themes/my-theme
   zip -r ../../my-theme.zip .
   ```

   也可以在主题外层目录打包，Mote 会自动寻找唯一的主题子目录。

发布前确认：

- `theme.json` 是合法 JSON，`id`、`preview` 路径正确；
- `index.html` 的 SEO 占位符、`<main id="main">` 和资源路径正确；
- 没有把 API Key、密码或管理员接口写进主题；
- 在无 JavaScript 时，至少能通过 SSR 看到文章正文；
- 外部链接、图片回退、分页、空状态和错误状态都可用。

## 11. 常见问题

**主题改了但页面没变化？**

外部主题资源是 `no-cache`，优先硬刷新；确认后台激活的是这个主题，并检查文件是否在正确的主题目录。

**`/api/v1/...` 返回 HTML？**

说明请求落到了前端文档路由。检查路径是否拼错，或主题是否把 API 地址写成了相对路径。

**上传 zip 成功但主题不显示？**

检查 `theme.json` 的 `id` 是否与目录名一致、根目录是否有 `index.html`、`preview` 是否指向存在的文件，以及 schema 是否合法。

**为什么主题设置里没有我的字段？**

`theme.json` 的 `settings` 校验失败时整个主题不会加载；检查字段 `key` 是否匹配 `^[a-z][a-z0-9_]{0,63}$`、`select` 默认值是否存在、数字默认值是否为数字。

**为什么文章正文一开始会闪一下？**

服务端先注入 SSR 正文，客户端启动后替换为前端渲染。可以在 CSS 中对 `#main` 的初始状态做过渡，但不要隐藏 SSR 内容导致爬虫看不到。

## 12. 相关文档

- [API 概览](api.md)
- [前端模板](frontend.md)
- [配置说明](configuration.md)
- [开发](development.md)
- [OpenAPI 契约](https://github.com/usxs/mote/blob/main/api/openapi.yaml)
