# 前端模板

Mote 采用单域名同源架构：公开页面、管理后台、API、媒体和 RSS 都由同一个 Go 进程提供。公开站点是服务端渲染的 MPA，但**前台主题不内嵌在后端二进制中**：所有主题都放在主题目录（`MOTE_THEMES_DIR`、程序同级 `themes/` 或数据目录 `themes/`）里，运行时按需读取。

官方默认主题 **Mote Folio** 在独立仓库 [usxs/mote-theme-folio](https://github.com/usxs/mote-theme-folio) 维护与发版；每次发布或构建镜像时解析一次最新稳定主题，本次构建产出的 Mote 安装脚本、离线包、完整包、Release 资产和 Docker 镜像固定使用同一主题版本并预置对应的 `folio.zip`。主题仍可独立升级，不需要重新编译后端。

## 公开页面怎么渲染

请求 `/`、`/post/{slug}`、`/archive` 等公开路径时，Go 进程会：

1. 解析当前启用主题（`active_theme`；失效或未设置时回退到 `folio`，再回退到首个可用主题）；
2. 解析路由并加载数据，生成完整正文 HTML；
3. 读取当前主题的 `index.html`，把正文注入 `<main id="main">`，并替换品牌占位符；
4. 注入 `<title>`、description、canonical、Open Graph、Twitter、JSON-LD；
5. 如主题声明了 `hero` 且设置开启，在干净首页首屏注入其 Hero 模板；
6. 使用当前主题 `error.html`（缺失时使用内置错误页）返回真实 HTTP 状态码；没有任何可用主题时公开页面返回 503，按站点语言提示到管理后台「系统 → 主题管理」安装官方主题或上传主题包（不暴露自定义管理员路径），后台仍可访问。

浏览器拿到的是最终 HTML，不需要再执行 JS 请求页面数据。主题 JS 只做主题切换、菜单、评论、灯箱等交互增强。

## 使用官方主题

安装脚本、离线安装包、完整包和 Docker 镜像会自动预置与本次发布/镜像构建同期固定版本的 Mote Folio，初始化向导的主题步骤会自动完成并跳过。裸二进制运行 `mote theme install` 时，正式构建默认安装与当前 Mote 同期固定的版本，开发构建回退最新稳定版；可用 `--version TAG` 指定版本，离线用 `mote theme install --file folio.zip`，`--dest DIR` 可指定主题根目录（默认目录解析与服务端一致）。裸二进制或全新站点可在向导主题步骤一键安装官方主题 Mote Folio，或上传本地 `.zip` 主题包（30MB 上限，支持离线）；也可以暂时跳过，完成后公开页会返回 503 并引导到后台 **系统 → 主题管理**。后台主题页面在没有可用主题时会显示“安装官方主题 Mote Folio”按钮（固定官方源，安装后自动启用），也支持上传 `folio.zip` 或点击检查更新。

## 自己写主题

主题是静态 HTML/CSS/JS 外壳，放在主题目录下的 `themes/<theme-id>/`：

```bash
# 裸二进制：下载官方主题到指定主题根目录
./mote theme install --dest themes

# 源码仓库仍可用脚本拉取到本地主题目录作为参考（默认 themes/）
bash scripts/fetch-theme.sh
```

最小要求：

- `theme.json`
- `index.html`，包含 `<!--seo:start-->...<!--seo:end-->` 和 `<main id="main">`
- 可选 `hero.html`（在 `theme.json` 声明 `hero`）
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
- 404、401、500、503 使用主题 `error.html`，返回真实状态码，不加载主题交互脚本。
- 文章内容使用服务端返回的 `content_html`；主题 JS 处理其它字段时使用 `textContent`，评论绝不 `innerHTML`。
- 主题支持「自动（跟随系统）/ 白天 / 黑夜」三态，选择记忆在 localStorage。
- 无框架、无 CDN；字体由二进制自托管（见下方「字体」），不加载外部字体服务。

## 字体

内置字体文件位于 `internal/renderassets/static/fonts/`，通过共享资源路径提供：

- 样式：`/assets/mote/fonts/fonts.css?v=1.1.3`（主题 HTML 使用 `{{MOTE_ASSET_VERSION}}` 占位符，由后端自动填入当前版本号）
- 字体文件：`/assets/mote/fonts/files/*.woff2`
- 许可原文：`/assets/mote/fonts/licenses/*.txt`

所有字体均采用 SIL Open Font License 1.1，可免费商用：

- 界面与中文正文：`Noto Sans SC Variable`（思源黑体）、`Inter Variable`
- 中英文标题：`Smiley Sans`（得意黑），中文与拉丁字母共用同一套标题字形
- 阅读衬线：`Noto Serif SC Variable`（思源宋体）、`Playfair Display Variable`

公开前端、管理后台、官网、文档站、错误页、订阅结果页和邮件模板共用同一套字体栈。字体使用 `font-display: swap`；带 `v` 查询串的 `fonts.css` 与 `fonts/files/` 为长缓存 `immutable`，不带版本查询的 `fonts.css` 与许可文本为 `no-cache`。自定义主题可以直接复用这些共享资源链接；构建官网时 `scripts/build-www.sh` 会把字体目录复制到 `.www-build/assets/mote/fonts/`。

## 交互 API

页面正文不依赖 API。以下接口只用于增强：

- 评论：`/api/v1/posts/{slug}/comments`
- 解锁：`/api/v1/posts/{slug}/unlock`
- 站点配置：`/api/v1/site`
- 当前主题设置：`/api/v1/theme`
- 搜索建议：`/api/v1/search?q=`

完整契约见 `GET /api/v1/openapi.yaml`。

## 资源与缓存

- 主题目录中的 HTML 与静态资源均使用 `no-cache`；切换或更新主题后刷新即可生效。
- `/assets/mote/fonts/` 由后端共享托管，带版本查询串时使用长缓存。
- 更新主题无需重启后端；可在后台 **系统 → 主题管理** 热切换或更新。

## 离线与错误

公开页面由服务端生成，断网或后端不可用时浏览器会显示服务端或 Cloudflare 返回的错误，而不是靠前端快照恢复。交互请求失败时，主题可以提示重试，但不要用旧数据覆盖页面正文。

详见[离线与错误处理](offline.md)。
