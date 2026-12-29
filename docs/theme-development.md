# 主题开发

Mote 的公开站点是**服务端渲染的多页应用（MPA）**。每个公开 URL 都由 Go 进程直接返回完整 HTML：标题、正文、导航、分页、SEO 标签和 HTTP 状态码都在服务端生成。浏览器里的 JavaScript 只负责交互增强，不负责首屏数据，也不负责错误页。

这和水合式 SPA 主题的区别：

- 爬虫和浏览器拿到的第一份 HTML 就是最终内容，不需要执行 JS 再请求 API。
- 页面数据不经过 `/api/v1/posts` 之类的接口；主题 JS 不要再 fetch 页面数据并替换 `#main`。
- 404、401、500、503 由服务端返回真实状态码，并渲染独立的 `error.html`，不会返回 200 的错误页。
- 主题是 HTML/CSS/JS 外壳；Mote 把服务端生成的页面片段注入 `<main id="main">`。

## 目录结构

```text
my-theme/
├── theme.json          # 必填：id、name、version 等
├── index.html          # 必填：页面外壳
├── error.html          # 可选：独立错误页
└── assets/
    ├── style.css
    └── theme.js
```

`theme.json` 的 `id` 必须与目录名一致，只能包含小写字母、数字、点、下划线和短横线。根目录必须包含 `theme.json` 和 `index.html`。主题不内嵌在后端二进制中，由后台 **系统 → 主题管理** 安装、更新或热切换；站点必须至少保留一个启用主题。

## 最小可用主题

```html
<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <!--seo:start-->
  <title>我的站点</title>
  <!--seo:end-->
  <link rel="stylesheet" href="assets/style.css">
</head>
<body>
  <header class="site-header">
    <a href="/">我的站点</a>
    <nav>
      <a href="/">首页</a>
      <a href="/moments">瞬间</a>
      <a href="/links">友链</a>
      <a href="/nav">导航</a>
      <a href="/archive">归档</a>
      <a href="/search">搜索</a>
    </nav>
  </header>

  <main id="main">
    <!-- Mote 会把服务端生成的整页内容替换到这里 -->
  </main>

  <footer class="site-footer">
    <p>Powered by Mote</p>
  </footer>

  <script src="/assets/config.js"></script>
  <script src="assets/theme.js" defer></script>
</body>
</html>
```

### 两个必需的注入点

| 标记 | 作用 | 要求 |
| --- | --- | --- |
| `<!--seo:start-->...<!--seo:end-->` | 服务端注入 `<title>`、description、canonical、Open Graph、Twitter、robots、JSON-LD | 放在 `<head>` 内；不要把 `<title>` 写在这个区间之外 |
| `<main id="main">...</main>` | 服务端注入当前路由的完整页面 HTML | 全页只能有一个；主题自己的骨架会被整段替换 |

`<html lang>` 由主题自己设置；如果使用带 `data-seo-lang` 标记的默认写法，Mote 会在注入 SEO 时按站点语言更新 `lang`。

如果 `index.html` 没有 `<main id="main">`，Mote 会把它当作普通静态页返回：没有 SSR 正文，所有公开路由都只返回这个外壳。除非你明确要做纯静态页，否则不要省略。

### 服务端会注入什么

Mote 注入的是完整片段，不是 JSON。主题只需要提供容器和样式。

常见结构：

- 首页：`.home-intro`、`.post-list`、`.post-card`
- 文章：`<article class="article-shell" data-post-slug="...">`，内部有 `.article-header`、`.article-body`
- 独立页面：`.page-shell`
- 瞬间：`.moment-list`、`.moment-item`
- 友链：`.link-list`、`.link-card`
- 导航：`.nav-group`、`.nav-card`
- 归档：`.archive-year`、`.archive-item`
- 搜索：`.search-form`、`.search-results`
- 状态页：`.state-page`、`.state-code`、`.state-title`、`.state-text`

主题可以按这些类名写样式，也可以只写基础排版。没有注入内容时，`#main` 里的占位骨架只会在极短的请求间隙出现。

## 错误页 `error.html`

公开页面出错时，Mote 不返回主题的 `index.html`，也不加载 `assets/app.js`。它会：

1. 设置真实 HTTP 状态码（401、403、404、408、425、429、500、502、503、504 等）。
2. 设置 `X-Robots-Tag: noindex, nofollow` 和 `Cache-Control: no-store`。
3. 渲染当前主题根目录的 `error.html`；没有这个文件时使用内置错误页。

`error.html` 是可选的，但建议提供，让错误页和主题视觉一致。它是一份完整 HTML，使用以下占位符：

| 占位符 | 含义 |
| --- | --- |
| `{{MOTE_SITE_TITLE}}` | 站点名称 |
| `{{MOTE_SITE_MARK}}` | 站点名称首字符，用于圆形标记 |
| `{{MOTE_SITE_DESCRIPTION}}` | 站点描述 |
| `{{MOTE_ERROR_CODE}}` | HTTP 状态码，例如 `404` |
| `{{MOTE_ERROR_TITLE}}` | 错误标题，例如 `页面不存在` |
| `{{MOTE_ERROR_MESSAGE}}` | 面向访客的错误说明 |

注意：

- 占位符由服务端做 HTML 转义，直接放在文本节点里即可。
- 错误页不要依赖 `/api/v1`，也不要在里面放会请求页面数据的 JS；后端不可用时它仍然要能显示。
- 错误页也可以使用 `/assets/config.js` 读取站点名和主题设置，但不要引入 `assets/app.js`。
- 如果主题没有 `error.html`，Mote 使用内置错误页，状态码和 noindex 仍然正确。

## 主题 JS 的边界

主题 JS 可以做：

- 主题切换（自动 / 白天 / 黑夜），把选择写入 `localStorage`。
- 移动端菜单、滚动效果、图片灯箱、代码复制。
- 评论区增强：读取 `/api/v1/posts/{slug}/comments`、提交评论、解锁文章。
- 搜索建议等非首屏增强。
- 读取 `/assets/config.js` 中的站点名、描述、版本和超时。

主题 JS 不要做：

- 不要请求 `/api/v1/posts`、`/api/v1/pages` 等接口来生成首屏正文。
- 不要用 `innerHTML` 替换 `#main`；服务端已经给了完整内容。
- 不要在前端拼 `<title>`、description、canonical、OG；这些由服务端注入。
- 不要把加载失败、空列表、404 渲染成 200 页面；服务端会返回真实状态码和 `error.html`。
- 不要拦截所有站内链接做 History API 路由；公开站点是 MPA，正常链接跳转即可。

站内跳转、刷新、前进后退都由浏览器完成；需要局部更新的只有评论、点赞、解锁等交互。

## 路由与状态码

| 路径 | 内容 | 失败时 |
| --- | --- | --- |
| `/` | 首页文章列表，支持 `?page=` | 数据库不可用 → 503 |
| `/post/{slug}` | 文章正文、评论容器 | 不存在 → 404；数据库不可用 → 503 |
| `/page/{slug}` | 独立页面 | 不存在 → 404；数据库不可用 → 503 |
| `/moments` | 瞬间时间线 | 数据库不可用 → 503 |
| `/nav` | 导航分组 | 数据库不可用 → 503 |
| `/links` | 友链 | 数据库不可用 → 503 |
| `/archive` | 归档 | 数据库不可用 → 503 |
| `/search?q=` | 服务端搜索结果 | 数据库不可用 → 503 |
| `/category/{slug}`、`/tag/{slug}` | 分类/标签列表 | 不存在 → 404；数据库不可用 → 503 |

分页越界、未知分类/标签、未知文章都返回 404。私有站点对公开页面返回 401。所有错误页都带 noindex。

## 运行时配置

后端在 `/assets/config.js` 动态生成：

```js
window.MOTE_CONFIG = {
  siteName: "My Site",
  description: "...",
  version: "0.6.0",
  apiTimeout: 8000
};
```

`apiTimeout` 只影响主题自己的增强请求（例如评论），不影响首屏 HTML。站点名、描述也可以由主题自己的设置覆盖；`config.js` 是默认值。

## 主题设置

`theme.json` 的 `settings` 仍然由后台「系统 → 主题管理」渲染，不需要写后台代码：

```json
{
  "id": "my-theme",
  "name": "My Theme",
  "version": "1.0.0",
  "author": "your-name",
  "description": "一个简单的 MPA 主题",
  "settings": [
    {
      "key": "accent",
      "label": "强调色",
      "type": "color",
      "default": "#b0492d"
    }
  ]
}
```

- 设置值保存在 `theme.<theme-id>.<field-key>`，按 schema 校验；主题升级后失效的值回退到字段默认值。主题更新不会丢失设置。
- 后台 **设置 → 系统设置** 维护站点级设置（每页文章数、默认封面、页脚版权/备案等），它们属于站点而不属于主题，保存在 `site.*`。
- 主题 JS 可通过 `GET /api/v1/theme` 或公开站点设置读取当前值；设置只影响外观，不要用来生成正文。

## 更新仓库与 Hero 能力

`theme.json` 还可以声明两个可选能力：

```json
{
  "id": "folio",
  "repository": "usxs/mote-theme-folio",
  "release_asset": "folio.zip",
  "hero": {
    "template": "hero.html",
    "setting": "hero_enabled"
  },
  "settings": [
    {
      "key": "hero",
      "label": "首页 Hero",
      "fields": [
        { "key": "hero_enabled", "label": "启用首页 Hero", "type": "boolean", "default": true }
      ]
    }
  ]
}
```

- `repository` 为 GitHub `owner/repo`（可选），`release_asset` 为 Release 中主题 zip 资产名（可选，默认 `<id>.zip`）。后台主题管理会对所有声明了仓库的已安装主题自动检查更新并只在对应主题卡片提示：请求 `GET https://api.github.com/repos/{repository}/releases/latest`，只接受正式 Release 并比较核心版本号；检查结果缓存 6 小时（失败 10 分钟、无正式 Release 1 小时），页面「检查更新」可强制刷新。更新必须由管理员手动点击并在确认后触发，后端匹配资产后校验并原子替换主题目录，保留全部设置；可通过 `MOTE_UPDATE_TOKEN` 使用令牌。没有声明仓库时后端拒绝一键更新，需手动上传 zip。手动上传同 ID 的 zip 也会执行同样的安全更新。主题 `version` 必须是可解析的版本号，更新检查才能比较。
- `hero` 声明首页 Hero 模板路径与对应的布尔设置项（`setting` 可省略，省略时始终启用）。后端只在当前主题被启用、请求为干净的首页第一页且该设置开启时读取并渲染模板；模板支持以下占位符：
  - `{{MOTE_SITE_TITLE}}` / `{{MOTE_SITE_DESCRIPTION}}` / `{{MOTE_SITE_MARK}}`
  - `{{MOTE_SITE_DESCRIPTION_ATTR}}`（描述为空时输出 ` hidden`）
  - `{{MOTE_HERO_LOGO_CLASS}}` / `{{MOTE_HERO_LOGO_CONTENT}}`（有站点 Logo 时输出图片，否则输出站点首字）
- `index.html` 与 `error.html` 支持品牌占位符：`{{MOTE_SITE_TITLE}}`、`{{MOTE_SITE_DESCRIPTION}}`、`{{MOTE_SITE_MARK}}`、`{{MOTE_BRAND_LOGO_ATTR}}`、`{{MOTE_BRAND_LOGO_URL}}`、`{{MOTE_BRAND_MARK_ATTR}}`、`{{MOTE_NEWSLETTER_FORM_ATTR}}`、`{{MOTE_ASSET_VERSION}}`（后端静态资源版本号，用于 `fonts.css` 等后端资源缓存刷新）。`{{MOTE_NAV}}` 可作为导航占位。
- 主题 `hero.setting` 必须指向 `settings` 中一个 `boolean` 字段；旧站点若未保存该值，后端对 `hero_enabled` 会兼容回退到 `site.hero_enabled`。

## 启用、删除与更新规则

- 当前启用主题保存在 `active_theme`。若未设置、目录缺失或损坏，按 `folio` → 按 ID 排序的首个可用主题回退，但不会改写已保存的值；没有可用主题时公开页面返回 503，后台仍可上传/启用主题。
- 当前启用的主题不能直接删除（接口返回 409 `theme_active`），必须先启用其他主题；站点必须至少保留一个可用主题。
- 上传新主题返回 201；上传同 ID 主题包（或一键更新）会原子替换并返回 200 且 `replaced=true`，包括更新当前启用主题。
- 安装/更新限制：压缩包 30MB、单文件 10MB、解压总量 80MB、最多 1000 个文件；拒绝 Zip Slip、绝对路径、符号链接和非法主题 ID。
- 主题的 `index.html`、`error.html`、Hero 模板和静态资源均实时读取，切换或更新后刷新即可生效。

## 公开 API 的定位

公开 API 仍然保留，供评论、搜索建议、外部客户端和自动化使用；它不是公开页面的首屏数据源。

常用接口：

- `GET /api/v1/site`：站点名、描述、Logo、分页大小、评论开关。
- `GET /api/v1/posts?page=&limit=`、`GET /api/v1/posts/{slug}`：列表和详情。
- `GET /api/v1/posts/{slug}/comments`、`POST /api/v1/posts/{slug}/comments`：评论。
- `POST /api/v1/posts/{slug}/unlock`：解锁加密文章。
- `GET /api/v1/nav`、`/api/v1/moments`、`/api/v1/links`、`/api/v1/archive`。
- `GET /api/v1/search?q=`：搜索。
- `GET /api/v1/openapi.yaml`：完整契约。

主题只应在交互中使用这些接口，不要把页面正文的渲染建立在它们之上。

## 从旧版客户端渲染主题迁移

旧主题通常会在 `assets/theme.js` 里：

1. `fetch('/api/v1/site')` 和 `fetch('/api/v1/posts')`；
2. 拼 HTML；
3. `document.querySelector('#main').innerHTML = html`；
4. 用 JS 设置 `document.title` 和 meta；
5. 用 `history.pushState` 接管站内路由。

迁移时：

- 删除首屏数据请求和 `#main` 替换；保留 `#main` 让服务端注入。
- 删除前端 title/meta/canonical 写入；在 `<head>` 放 `<!--seo:start-->...<!--seo:end-->`。
- 删除全局链接拦截和 `popstate` 渲染；需要交互的组件单独绑定。
- 增加 `error.html`，或直接使用后端内置错误页兜底。
- 保留主题切换、菜单、灯箱、评论等增强逻辑。
- 如果主题有自己的文章卡片样式，按服务端注入的类名调整 CSS，而不是重新渲染列表。

## 本地开发与验收

把主题目录放到 `themes/my-theme/`（或设置 `MOTE_THEMES_DIR` 指向主题根目录）并在后台激活；也可以 `git clone https://github.com/usxs/mote-theme-folio` 到 `themes/folio/` 以官方主题为参考。使用已构建的二进制时可运行 `./mote theme install --dest themes` 拉取官方主题到本地 `themes/`（正式构建默认安装与当前 Mote 同期固定的版本，开发构建回退最新稳定版；可用 `--version TAG` 指定版本，离线可用 `--file folio.zip`）；源码仓库中也可运行 `bash scripts/fetch-theme.sh`。修改主题静态文件后刷新浏览器即可生效，无需重新编译后端。

```bash
# 构建并启动
make run

# 首页：应直接包含文章标题和正文链接
curl -s http://127.0.0.1:8787/ | rg -n '<title>|post-card|article'

# 未知文章：必须是 404，且带 noindex
curl -i http://127.0.0.1:8787/post/not-exist

# 私有站点：公开页面必须是 401
curl -i http://127.0.0.1:8787/

# 只抓 HTML，不执行 JS，确认正文已经在响应里
curl -s http://127.0.0.1:8787/ | rg -n '文章标题'
```

验收清单：

- 关闭 JavaScript 后，首页、文章页、归档、搜索仍然能读到正文。
- 查看源代码能看到 `<title>`、description、canonical 和文章正文。
- 未知 URL 返回 404，不返回 200 的错误页。
- 数据库/后端不可用时返回 503，错误页不依赖 API。
- 主题 JS 不请求页面数据、不替换 `#main`。
- 移动端菜单、主题切换、评论、灯箱仍然可用。
