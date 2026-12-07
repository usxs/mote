# Changelog

All notable changes to Mote are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project aims
to use [Semantic Versioning](https://semver.org/).

The latest release is **v0.4.11**. An English mirror is maintained in
[CHANGELOG.en.md](CHANGELOG.en.md); both files are used to build bilingual
GitHub Release notes.

## [0.4.11] - 2026-12-07

### Added

- 可选的内网 HTTPS：设置 `MOTE_TLS_CERT` 与 `MOTE_TLS_KEY` 后，Mote 在同一端口
  自动识别 TLS 握手，普通 HTTP 请求返回 308 跳转到 HTTPS；Cloudflare Tunnel
  回源与 `/healthz` 健康检查保持 HTTP 可用。新增 `scripts/gen-lan-cert.sh`
  和部署文档，便于生成局域网 CA 与服务器证书。
- 公开前端主题切换升级为「自动（跟随系统）/ 白天 / 黑夜」三态菜单；
  自动模式使用小电脑图标，并实时响应系统深浅色变化。

### Changed

- 初始化向导与后台加载页改用当前 paper / terracotta 主题色，
  修正三步进度条列数、提示框配色与 token 面板间距。
- 前端与后台资源版本号更新为 `0.4.11`。

### Fixed

- 后台图标生成的 SVG 缺少固有尺寸，导致媒体库文件占位等场景图标过大；
  `svgIcon()` 现在默认输出 `width="16" height="16"`，文件占位图标单独设为 34px。
- 部署脚本在备份数据目录时使用 `umask 077`，避免备份文件权限过宽。

### Upgrade notes

- 无需数据库结构迁移。
- 不启用内网 HTTPS 时无需新增配置；启用时请只挂载证书目录，不要提交
  证书私钥或 CA 私钥。

## [0.4.10] - 2026-12-07

### Added

- **设置 → 文章设置** 新增「开启默认封面图」开关和三款内置预设封面。
  没有自定义封面的文章会按文章 ID 稳定分配预设图；自定义封面始终优先，
  关闭开关不会清空已有自定义封面。预设资源内嵌在二进制中，不依赖外链。
- `/snapshot.json` 改为动态生成，返回当前站点的真实文章、瞬间、导航与页面数据，
  带 5 分钟缓存；数据库未初始化或生成失败时回退到仓库内置的空快照。
  这修复了生产环境离线时显示 `Mote / 0 篇文章` 空 Demo 的问题。
- 后台浮动标签字段新增独立的状态行（`.field-status`），用于展示
  「已设置，留空保持不变」「尚未设置」等状态，不再把状态文本塞进
  `placeholder`。

### Changed

- 公开前端本地 API 缓存增加 7 天最大年龄；过期缓存会被丢弃，避免长期展示旧内容。
- `/sitemap.xml` 与 `/robots.txt` 使用 `public, max-age=600,
  stale-while-revalidate=86400`；`/healthz`、静态 404 与缺失媒体 404 使用
  `no-store`，避免错误页被边缘缓存。
- 前端与后台资源版本号更新为 `0.4.9.6`。

### Fixed

- 通知设置保存后，「SMTP 密码」「Bark Device Key」被重新赋值的 placeholder
  与浮动标签重叠；文章加密口令等同类字段一并改为状态行。
- 版本与更新面板两张版本卡片因文案行数不同而高度不一致；改为等高 Grid，
  移动端单列布局。
- 「瞬间」图片灯箱在竖图、长图和手机视口下按原始尺寸渲染被裁切；现在
  初始完整适配窗口，并支持「放大浏览」自然尺寸滚动/拖拽、双击与键盘缩放。
  关闭灯箱后恢复原页面滚动位置。
- `/media/` 缺失文件返回的 404 可能被浏览器或 Cloudflare 缓存，导致文件恢复后
  仍显示裂图；现在缺失媒体响应明确为 `no-store`。
- 默认封面、SSR 卡片、文章 SEO/OG 图与离线快照使用同一套封面优先级规则。

### Upgrade notes

- 无需数据库结构迁移。
- 新配置键 `site.default_cover` 默认关闭；开启后只影响没有自定义封面的文章。
- 生产环境部署本版本后，`/snapshot.json` 不再依赖构建时生成的内嵌快照；
  首次请求会按当前数据库内容生成并缓存 5 分钟。

## [0.4.9] - 2026-12-06

### Added

- Admin console mount path can now be changed from
  **设置 → 安全设置 → 管理员入口**. Changing it requires the current password
  and, when enabled, a TOTP or recovery code. The previous path is persisted as
  a retired path and immediately returns HTTP 401 before any admin page or
  middleware runs. No redirect is issued and the new path is not disclosed to
  unauthenticated requests.
- The security settings page shows the active console path, warns that the old
  path stops working, and offers a direct link to the new path after a
  successful change.
- The version panel now reports the running channel (release, prerelease or
  development), the core version, the latest formal GitHub Release, its
  publication time and release notes. Manual update checks are available, and
  cached results use a six-hour TTL (ten minutes after a failed request).
- `scripts/release-notes.sh` extracts the matching CHANGELOG section for a
  release tag.

### Changed

- Version detection now compares semantic-version cores. A development build
  such as `0.4.6-29-gf9b962b` is no longer treated as older than the formal
  `0.4.6` release. A prerelease with the same core is still offered the stable
  release, while a newer formal release correctly produces an update notice.
- GitHub update checks accept only complete formal tags (`v1.2.3` or `1.2.3`).
  Draft/prerelease releases and malformed tags are not presented as updates.
  API timeouts, rate limits, HTTP errors and unparseable responses set an error
  state with `has_update = false` instead of falsely reporting an update.
- The release workflow now runs `go vet` and the full test suite before
  building, refuses tags that are not stable `vMAJOR.MINOR.PATCH` versions,
  refuses a tag without a matching CHANGELOG section, and creates the GitHub
  Release body from that section. Ordinary commits do not trigger a release.
- The home Hero is now a one-time welcome. A localStorage marker records that
  the visitor has seen it, so refreshes, history navigation, the logo, the Home
  link, new tabs and browser restarts do not replay it. The marker is written
  as soon as any real page renders, and a small pre-paint guard prevents the
  server-rendered list from flashing before the Hero is mounted. Clearing site
  data restores the welcome.
- Mote now uses a single origin for pages, admin, API, media and RSS. The
  Cloudflare Pages bundle, frontend ZIP download, split frontend/backend
  settings and the fourth setup step were removed.
- Public pages are server-rendered by the same process, with per-page
  canonical/OG metadata, RSS autodiscovery, article bodies and real 404 status.

### Fixed

- The false “发现新版本 0.4.6” notice on an already-current `0.4.6-29-g…`
  deployment, caused by comparing a git-describe suffix as a SemVer
  prerelease.
- The Hero appearing again after every direct visit or refresh of the home
  page, and the server-rendered post list flashing before the Hero appeared.
- The previous admin mount returning 404 after a path change; retired paths
  now return 401 with no `Location` header, no admin HTML and no API payload.
- Post and page slugs containing dots (for example `分享一个-.cc-域名`) are
  served as documents instead of being mistaken for static assets.
- The public frontend waits up to 8 seconds for API GET requests instead of
  2.5 seconds, so slow tunnel responses no longer fall back to stale content.
- Offline mode probes the API every 15 seconds and when the tab becomes
  visible again, reloading automatically once the backend recovers.
- Public frontend and admin assets use the `0.4.9.3` cache-busting query.

### Security

- Custom admin paths are normalized and length-limited; empty paths, query
  strings, fragments, backslashes, traversal segments, encoded separators,
  control characters and non-ASCII paths are rejected.
- Reserved routes and their prefixes are rejected case-insensitively, including
  `/api`, `/post`, `/posts`, `/login`, `/settings`, `/assets`, `/uploads`,
  `/sitemap.xml` and other public endpoints. `/admin` remains valid only as the
  default console entry.
- Changing the console path requires a browser session, CSRF validation, the
  current password and a second factor when enabled. The new path is written
  atomically to `data/config.json`; the in-memory router is swapped only after
  the write succeeds.
- `MOTE_ADMIN_PATH` still takes precedence and locks changes in the UI.
- The repository's offline snapshot is now a sanitized, empty placeholder
  rather than a copy of a live site. Production content is no longer committed
  to the public repository.

### Upgrade notes

- No database schema migration is required.
- `frontend/snapshot.json` in this repository is intentionally empty. Operators
  who want a full offline fallback should generate their own snapshot from
  their instance with `make snapshot` and build that artifact, without
  committing the generated content.
- `data/config.json` gains an optional `retired_admin_paths` array. Older
  versions ignore it; newer versions use it to keep old console paths at 401
  across restarts.
- Existing installations keep `/admin` unless the path is changed explicitly.
  After a change, update bookmarks and any external links to the console.
- The admin API remains at `/api/admin/*` and keeps its own authentication and
  authorization checks.

## [0.4.6] - 2026-12-04

Tagged release. The GitHub Release for this version links to the commit range;
no curated changelog entry was recorded at the time.

## [0.3.0] - 2026-12-03

### Added

- Whole-post encryption with AES-256-GCM and scrypt; passwords are never stored.
  Public post responses expose only a lock state and hint, and unlock through
  `POST /api/v1/posts/{slug}/unlock`.
- Hidden posts that stay out of public lists, detail pages, neighbors and search.
- Admin preview endpoint and a three-view Markdown editor (write, preview,
  compare) with a formatting toolbar and keyboard shortcuts.
- Warm paper/ink/terracotta visual system shared by the admin and public frontend.

### Changed

- Binary checkboxes are now switches; selects remain native selects.
- Login and dashboard are quieter and more editorial.
- Media, comment and settings pages use the refreshed visual language.

## [0.2.0] - 2026-12-03

### Added

- SQLite FTS5 search with trigram indexing, CJK substring support, BM25 ranking
  and a LIKE fallback for short queries and MySQL.
- SMTP and Bark notifications for new comments, approvals and replies.
- Automatic responsive WebP variants (320/640/1280/2560) with original uploads
  discarded for supported raster images.

## [0.1.0] - 2026-12-02

First public-ready baseline of the rewritten Mote codebase.

### Added

- Go single-binary backend with embedded admin console and public frontend.
- First-run setup wizard: site identity, SQLite/MySQL selection and admin
  account. (The old fourth step that downloaded a separate frontend bundle has
  since been removed.)
- SQLite (pure Go, CGO-free) and MySQL support with automatic migrations.
- Content model: posts (Markdown, tags, categories, drafts, pinning), pages,
  moments, media library, threaded comments with moderation, and navigation
  groups/items.
- Public API under `/api/v1`, admin API under `/api/admin`, cookie sessions,
  bcrypt passwords, CSRF protection, rate limiting, and scoped API keys.
- Bookmark navigation with collapsible groups and icon fallback:
  custom icon → site `favicon.ico` → name initial.
- RSS feed, sitemap, robots.txt, OpenAPI 3.1 contract and an AI-ready frontend
  prompt at `/api/v1/ai-prompt.md`.
- Update checker against GitHub Releases of `usxs/mote`.
- Official Docker image, Compose file, Makefile, CI and multi-platform release
  workflows.
- Bilingual README and a MkDocs documentation site.
