# Changelog

All notable changes to Mote are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project aims
to use [Semantic Versioning](https://semver.org/).

The latest release is **v1.1.3**. An English mirror is maintained in
[CHANGELOG.en.md](CHANGELOG.en.md); both files are used to build bilingual
GitHub Release notes.

## [1.1.3] - 2026-12-31

### Changed

- 后台管理与官网完成一轮 UI 与交互刷新：采用更克制的 Apple 风格浅色 / 深色配色、扁平表面层次与更清晰的视觉反馈，统一按钮、卡片、弹窗、导航与表单控件样式；配套官方主题 Mote Folio 1.0.6 同步更新视觉与动效。
- 圆角升级为连续曲率（`corner-shape: squircle`），覆盖卡片、按钮、输入框、品牌标记、图标容器与表格裁剪，并在不支持该属性的浏览器中保持普通圆角降级。
- 动效整体收敛：缩短页面与控件过渡时长、减小位移，新增并完善 `prefers-reduced-motion` 支持；仪表盘卡片提示红点更醒目，表格卡片四角与内部裁剪同心对齐。
- 字体回退补齐：后台、官网与主题统一使用内置字体栈回退，避免字体缺失时版式跳动；静态资源查询串提升到 `1.1.3`，OpenAPI 版本更新到 `1.1.3`。

### Fixed

- 修复后台表格卡片四角与内部裁剪曲率不一致造成的双边错位；修复部分控件在深色模式下的对比度与边框层次。
- 修复仪表盘统计图标尺寸与圆角不协调、提示红点不清晰的问题。

### 升级说明

1. 从 1.1.x 升级无需数据库迁移，公开路由与 API 保持兼容。
2. 本次为视觉与交互刷新，静态资源查询串已提升到 `1.1.3`，升级后刷新浏览器缓存即可看到新界面。
3. 完整包、Docker 镜像与安装脚本继续预置与本次发布配套的官方主题 Mote Folio 1.0.6；已有主题不会被覆盖，可在后台「系统 → 主题管理」中更新。

## [1.1.2] - 2026-12-29

### Added

- 官方主题固定分发：发布流程新增 `theme` job，每次发布只解析一次 Mote Folio 稳定版本并校验 `folio.zip` 的主题 ID 与 SHA-256；完整包、Docker 镜像、Linux 一键安装脚本、离线与重试发布流程统一使用同一版本和校验和，Release Notes 自动标明配套官方主题版本。`scripts/fetch-theme.sh` 新增 `--resolve-latest`，`scripts/package-release.sh` 本地打包同样解析一次并固定版本。
- 新增官方主题启动自动播种：`MOTE_THEMES_SEED_DIR`（可用系统路径分隔符配置多个目录）、程序同级 `themes-seed/` 与 `themes/` 中的合法主题会在启动时复制到可写主题目录；按目录名与已安装主题 ID 跳过已有主题，绝不覆盖；采用临时目录与原子重命名，失败只记录日志、不影响启动。
- 新增 `mote theme install [--version <tag>] [--file <zip>] [--dest <dir>]` 命令：为裸二进制从 GitHub Release 下载并安装与当前构建配套的官方主题（开发构建回退 latest），支持离线 zip 与 `--dest`，复用服务端主题包安全校验。
- 新增后台主题更新检查：`GET /api/admin/themes/updates` 与 `POST /api/admin/themes/updates/check` 返回每个已安装主题的当前版本、最新正式 Release、是否可更新与检查时间；仅在对应主题卡片提示新版本，由管理员确认后更新，不自动升级，也不与 Mote 自身更新提醒混在一起。
- 初始化向导新增“主题”步骤：已有主题自动跳过；否则可一键安装官方主题、上传主题 zip，或暂时跳过并在后台“系统 → 主题管理”继续安装。
- 后台主题管理空状态支持一键安装官方主题；缺少主题时公开页 503 引导文案明确给出可操作入口。
- 新增完整包发行资产：`mote-<version>-<os>-<arch>-bundle.tar.gz|zip`，内含二进制、官方 `themes/folio/` 与说明；Docker 镜像与安装脚本首次启动自动播种官方主题。

### Changed

- 主题目录解析保持 `MOTE_THEMES_DIR`、可写程序同级 `themes/`、数据目录 `themes/` 的顺序；初始化与后台主题操作从可写主题目录读写。
- 官网、README 与部署、配置、主题开发、更新检查、快速开始、FAQ 文档同步更新：完整包成为推荐下载，补充 `MOTE_THEMES_SEED_DIR`、`mote theme install`、固定版本策略与主题更新检查边界；同步中文/英文提示与词典。
- 静态资源查询串提升到 `1.1.2`；OpenAPI 版本更新到 `1.1.2`。

### Fixed

- 修复重试发布流程误用旧 tag 打包脚本的问题；修复官网下载按钮嵌套与字体缓存查询串；修复主题更新检查路由被 `/{id}` 抢先匹配的问题。
- 修复空主题状态下初始化向导与后台主题管理无法直接安装官方主题的问题；修复无主题时公开页 503 仅提示失败、缺少继续操作指引的问题。
- 修复后台主题卡片的样式与文案问题，保持主题设置与主题更新相互独立。

### 升级说明

1. 从 1.1.x 升级无需数据库迁移，公开路由与 API 保持兼容。
2. 升级前备份 `MOTE_DATA_DIR` 与 `MOTE_THEMES_DIR`；完整包、Docker 镜像和安装脚本已随附同期的 Mote Folio，首次启动自动播种到可写主题目录且不覆盖已有主题。
3. 裸二进制运行 `./mote theme install` 安装与当前构建配套的官方主题；离线可使用 `./mote theme install --file folio.zip`。
4. 后台主题管理仅在对应主题卡片提示新版本，确认后才会更新；OpenAPI 是接口的权威说明。

## [1.1.1] - 2026-12-28

### Fixed

- 服务端渲染导航激活状态：页面 HTML 直接输出 `aria-current="page"` 与 `.nav-dropdown.is-active`，文章页回到首页导航，`/probe` 映射到检测，自定义菜单支持精确匹配与子菜单高亮，同源绝对链接可匹配，外链与查询串不参与匹配；修复慢网下导航高亮在 `app.js` 加载并完成 hydration 前闪烁或延迟的问题。
- 配合 Mote Folio 1.0.4 调整首屏渲染顺序：导航高亮随首帧出现，正文延迟一帧淡入，并兼容 `prefers-reduced-motion` 与首次访问首页 Hero；补充导航激活状态单元测试。
- 静态资源查询串提升到 `1.1.1`，同步更新官网、OpenAPI、管理后台与相关测试。

## [1.1.0] - 2026-12-28

### Added

- 新增 `internal/lifecycle` 通用后台 worker 生命周期管理，各模块可独立停止与启动；关闭模块时等待在途任务退出，不残留 goroutine，也不丢失已提交的数据。
- 新增 `internal/model` 纯展示模型与 `internal/arch` 可执行依赖方向测试，`go test ./...` 自动校验分层只能向下依赖。
- 新增性能与安全回归测试，覆盖列表查询、导入导出、认证限流与出站请求边界。

### Changed

- 后端架构解耦：将单体 `internal/server` 按领域拆分为 `httpx`、`sitecfg` 与 `redirects`、`probe`、`webhooks`、`monitor`、`media`、`modules`、`notifications`、`links`、`captcha`、`comments`、`indexnow`、`authn`、`newsletter`、`analytics`、`feed`、`favicon`、`themes`、`portability` 等领域子包，净迁出约 1.1 万行代码；`cmd/mote` 仍是唯一 composition root，`internal/server/services.go` 通过窄接口向子包注入依赖。
- 同步解耦 `internal/store`（模型迁移、自动备份、搜索同步与生命周期等拆分）；路由、URL、公开 API 与数据库结构保持兼容，数据库迁移到 v17（启动时自动迁移，升级前请备份）。
- 性能优化：基于真实二进制、8 并发、500 篇文章的基准测试，文章列表首页 p50 从 1914.98ms 降至 29.50ms（约 65×），`GET /api/v1/posts` 从 26.85ms 降至 2.73ms（约 9.8×），`GET /api/admin/posts` 从 25.55ms 降至 2.18ms（约 11.7×）。主要来自移除请求路径中的重复计算与查询、优化生命周期与缓存、优化列表查询及 `ListTags` 等标签查询（基准测试结果，实际耗时随环境变化）。
- 静态资源查询串提升到 `1.1.0`；更新 README、更新日志、配置与部署文档及 OpenAPI。

### Security

- 修复全量安全审计发现的 2 个 High、18 个 Medium 及若干 Low 问题，主要包括：
  - 修复 WebDAV 备份 PUT 请求跟随重定向时可能向第三方泄露凭据的问题。
  - 出站 HTTP 请求统一经由 `internal/safehttp` 校验：禁止访问云元数据与链路本地地址，并逐跳校验重定向，覆盖探针、站点监测、统计代理、Webhook、IndexNow、Favicon 与通知等出站场景。
  - 认证与会话：修复登录时序用户枚举，为 MFA/TOTP 等敏感操作增加限流，收紧 API Key 回退逻辑、CSRF 防护与限流器内存上限，2FA 启用/禁用增加口令确认，加强备份恢复与迁移校验。
  - 内容与订阅：防止加密文章内容通过 RSS/IndexNow 泄露；加强评论反垃圾与时间校验；加固退订 token 校验，修复 Newsletter worker 并发重复发送与尝试次数竞态；清理通知模板、设置与敏感字段输出。
  - 文件与导入：加强媒体 MIME/AVIF 内容校验与 `X-Content-Type-Options: nosniff`；修复 WXR/zip 路径与字符集处理问题；为内容导入导出增加取消与大小上限；加强管理后台输出转义。

### Fixed

- 修复 WebDAV 与自动备份中的调度并发、时区、取消和远端备份清理问题。
- 修复站点设置、主题管理、探针、站点监测、数据统计、评论、导航、友链、瞬间、多语言与 AI 提示词等功能问题。
- 修复搜索索引的 FTS 同步与内容删除后的清理问题。
- `go test -race ./...` 通过，并补充上述问题的回归测试。

### 升级说明

1. 裸二进制部署不包含默认主题：请同时下载 Release 资产 `folio.zip`（或使用 `bash scripts/fetch-theme.sh --dest themes`），解压到 `themes/folio/`（或设置 `MOTE_THEMES_DIR`）；Docker 镜像、一键安装脚本和离线包已预置主题。
2. 升级前请备份 `MOTE_DATA_DIR` 与 `MOTE_THEMES_DIR`；数据库会在启动时自动迁移到 v17。
3. 如使用可信反向代理，请继续正确配置 `MOTE_TRUSTED_PROXIES`。
4. 无公开 API 破坏性变更（以 OpenAPI 为准）。

## [1.0.9] - 2026-12-27

### Changed

- 默认主题拆分为独立仓库 Mote Folio（`usxs/mote-theme-folio`），后端仓库不再包含 `frontend/` 静态模板；所有主题统一从主题目录加载，`active_theme` 失效或仍为 `default` 时自动回退到 `folio` 或首个可用主题，没有可用主题时公开页面返回 503 引导安装，后台仍可管理。
- 首页 Hero 改为主题能力声明：主题在 `theme.json` 的 `hero` 中指定模板与布尔开关，后端按主题设置通用 SSR 注入 `hero.html`（Mote Folio 使用 `theme.folio.hero_enabled`）；站点级设置（页脚、备案、分页、默认封面等）保留在后台「站点设置」，主题设置只展示当前主题 schema。
- 后台主题管理支持官方主题一键更新（读取 `theme.json` 的 `repository` / `release_asset` 拉取 GitHub 最新 Release 并原地替换，保留主题设置）与上传 zip 覆盖更新；当前启用主题禁止删除，必须先切换再删除，删除后不再自动回退到默认主题。
- 新增 `scripts/fetch-theme.sh` 下载并安全校验官方主题包（拒绝路径穿越、符号链接、异常体积与压缩比），安装脚本、离线包、Docker 镜像与重试发布流程统一预置/校验最新 `folio.zip`；Docker 首次启动将镜像携带的官方主题包播种到 `/themes` 卷且不覆盖已有主题。
- 主题 HTML 使用 `{{MOTE_ASSET_VERSION}}` 占位符引用后端 `fonts.css`，避免后端字体升级被主题缓存冻结；更新后台文案与中英文词典、OpenAPI、主题开发/前端/部署/配置文档与官网；静态资源查询串提升到 `1.0.9`。

### Removed

- 移除 `frontend/` 内置模板目录、`FrontendFS` / `FrontendBuiltin` 配置及相关内嵌资源测试。

### Fixed

- 修复 Mote Folio 文章标签之间紧贴、缺少间距的问题。

## [1.0.8] - 2026-12-25

### Fixed

- 修复站点设置中的自定义统计代码（`site.analytics`）未在前台生效的问题：公开页面渲染时在 `</body>` 前原样注入配置的统计代码，留空时不改动页面；新增 `injectAnalytics` 单元测试。

### Changed

- 静态资源查询串提升到 `1.0.8`。

## [1.0.7] - 2026-12-24

### Security

- 修复客户端 IP 可被伪造的问题：默认不再信任任何转发头，新增 `MOTE_TRUSTED_PROXIES`（逗号或空格分隔的 IP / CIDR 白名单），仅来自可信反代的请求才读取 `X-Forwarded-For`（从右向左跳过可信代理）与 `X-Real-IP`，避免伪造来源地址绕过 IP 黑名单与限流；`CF-Connecting-IP` 不再作为客户端 IP 来源。
- 修复 `X-Forwarded-Proto` / `X-Forwarded-Host` 被无条件信任的问题：`requestScheme` 与 WebAuthn `requestOrigin` 仅在来源命中 `MOTE_TRUSTED_PROXIES` 时采信转发头，未配置白名单时一律以连接 TLS 状态和 `Host` 头为准，防止 Cookie `Secure` 属性误判与 sitemap / feed 链接被投毒。
- 升级 Go 工具链至 1.27.5，修复标准库漏洞（GO-2026-7037、GO-2026-7038、GO-2026-7039、GO-2026-7049、GO-2026-7051、GO-2026-7052）。

### Changed

- 更新 README、配置文档与部署文档，补充 `MOTE_TRUSTED_PROXIES` 在 Nginx、Cloudflare Tunnel 与 Docker Compose 下的配置说明；`docker-compose.yml` 增加对应环境变量示例；静态资源查询串提升到 `1.0.7`。

## [1.0.6] - 2026-12-24

### Removed

- 移除专题功能：删除后台专题管理（`/api/admin/topics` 系列接口、专题菜单与文章编辑器「所属专题」选择）、公开接口 `GET /api/v1/topics` 与 `GET /api/v1/topics/{slug}`、前台 `/topic/{slug}` 专题页及导航、搜索、SEO 与 `sitemap.xml` 中的专题入口；文章响应与修订快照不再包含 `topics` / `topic_ids`，文章表单与内部链接校验移除 `topic:` 协议，错误码移除 `invalid_name` 与 `description_too_long`；通过 v16 迁移删除 `topics` 与 `post_topics` 数据表。

### Changed

- 更新 API 文档、OpenAPI、配置文档与官网中英文说明，移除专题相关接口、页面与介绍；静态资源查询串提升到 `1.0.6`。

## [1.0.5] - 2026-12-23

### Changed

- 将 Cloudflare Turnstile 评论验证重构为点击式不可见验证卡片：文章评论、瞬间评论与友链申请先显示空白验证方框和「点击右侧方框完成安全验证」提示，点击后由 Turnstile 不可见模式直接校验，不再显示 Cloudflare 默认白色验证条；通过后显示对勾，失败或超时可在卡片内重试。
- 管理后台移除 Turnstile 相关文案中的「免费版」字样，静态资源查询串提升到 `1.0.5`。

### Fixed

- 修复 Turnstile 验证组件在验证前显示对勾的问题，并统一文章评论、瞬间评论与友链申请的验证状态与错误提示。

## [1.0.4] - 2026-12-23

### Added

- 评论区新增 Cloudflare Turnstile 免费版人机验证：站点设置可选择「Turnstile」并填写 Site Key / Secret Key，前端按需加载 Turnstile 脚本并自适应尺寸；公开评论接口校验 `captcha_token`（失效返回 `400 invalid_captcha`，验证服务不可用返回 `503 captcha_unavailable`），`GET /api/v1/captcha` 与评论列表 `meta` 返回验证码类型与 Site Key；未配置密钥时自动回退到原有算术验证码。

### Changed

- `POST /api/v1/posts/{slug}/comments` 与页面评论接口支持 `captcha_token`，管理后台评论设置展示 Turnstile 配置与密钥保存状态；更新 API 文档、OpenAPI 与配置说明，静态资源查询串提升到 `1.0.4`。

## [1.0.3] - 2026-12-23

### Removed

- 移除相关文章功能：删除文章编辑器的「手动相关文章」选择、公开接口 `GET /api/v1/posts/{slug}/related`、文章响应中的 `related_ids` 与 `meta.related_posts`、文章页的「相关文章」区块，并通过 v15 迁移删除 `post_related` 数据表；专题功能保留。

### Added

- 全站 `robots.txt` 新增 ClaudeBot、Claude-SearchBot、Claude-User、Claude-Agent、anthropic-ai、Claude-Web、claude-code、claude-cli、claude-desktop、claude-mcp 与 anthropicbot 的 `Disallow: /`；新增 `GET /.well-known/tdmrep.json` 返回 `[{"location":"/","tdm-reservation":1}]`，官网同步提供静态文件。

### Changed

- 仓库许可证切换为 MITNC-1.0，并通过 no-claude guard 加入仓库声明、Claude Code 禁用配置、CI 守卫与文档站 robots/TDM 文件。
- 更新 API 文档、OpenAPI 与官网中英文文案，移除相关文章说明并补充 Claude 爬虫屏蔽与 TDM 保留声明；静态资源查询串提升到 `1.0.3`。

## [1.0.2] - 2026-12-23

### Changed

- 统一全站标题字体为得意黑（Smiley Sans）：中文、英文与数字共用同一套标题字形，不再单独使用 Montserrat 作为英文标题；移除 Montserrat 字体文件与许可，内置标题字体统一使用 400 字重并关闭标题的字重合成。
- 官网与文档站接入共享字体栈；修复错误页、订阅页、邮件模板与后台 SVG 中字体族名不一致的问题，静态资源查询串统一提升到 `1.0.2`，官网 `site.css` 提升到 `v=6`。

### Fixed

- 修复英文与数字标题回退到正体无衬线字体、与中文得意黑斜体不一致的问题，现统一使用得意黑自带的拉丁字母与数字字形。

## [1.0.1] - 2026-12-21

### Changed

- 全站改用自托管、免费可商用的开源字体（均为 SIL Open Font License 1.1）：界面与中文正文使用 Inter Variable 与 Noto Sans SC Variable（思源黑体），中文标题使用 Smiley Sans（得意黑）、英文标题使用 Montserrat Variable，阅读衬线使用 Playfair Display Variable 与 Noto Serif SC Variable（思源宋体）。
- 前台、管理后台、官网、错误页、订阅结果页与邮件模板移除对专有系统字体（如 PingFang SC、Songti SC、Microsoft YaHei、SFMono 等）的依赖，统一使用内置字体并保留本地字体许可文件。
- 新增字体资源缓存策略与官网构建复制步骤，并将前后台静态资源版本号提升到 `1.0.1`。

### Added

- 新增 `internal/renderassets/static/fonts/` 自托管字体目录，包含按 unicode-range 分片的字体文件、字体栈样式与 OFL 许可文本；新增字体加载、缓存头、页面引用与专有字体名回归测试。
- 在 `docs/frontend.md` 补充内置字体说明及自定义主题复用方式。

## [1.0.0] - 2026-12-21

> 🎉 **恭喜 Mote 发布正式版 V1.0.0！** 感谢一路以来的使用、反馈与陪伴，Mote 正式迈入 1.0。

### 1.0.0 亮点

- **更踏实的内容管理**：媒体分组、加密备份、回收站与 301 跳转、文章/页面修订历史与本地草稿、内容导出/导入（支持 Mote 与 WordPress WXR）。
- **更完整的站点能力**：专题与相关文章、媒体 ALT 与失效链接检查、评论反垃圾增强、Webhook 通知、IndexNow、Newsletter 双确认订阅与群发。
- **更细致的体验打磨**：模块管理可独立开关、统一品牌化邮件外壳、后台上传/登录/邮件 Logo 修复、前台回到顶部按钮与标签多选反选、示例站点名统一为「您的网站名」。

### Added

- 媒体库新增自定义分组：支持自动生成或手动填写标准 UUID（创建后不可修改），默认分组 UUID 固定为 `default`，可重命名但不可删除；媒体公开路径保持稳定的平铺 `/media/<文件名>`，分组仅用于后台归类管理。
- 后台媒体库新增分组侧栏、新建/重命名/删除分组、按分组筛选与上传、搜索与分页保持当前分组，以及多选图片批量移动到目标分组。
- 所有后台上传入口增加分组选择（默认选中默认分组）：媒体库上传到当前分组，文章/瞬间编辑器图片上传面板可选择目标分组。
- 新增 `GET/POST /api/admin/media/groups`、`PUT/DELETE /api/admin/media/groups/{id}`、`POST /api/admin/media/move`；上传接口支持 `group_id`，列表接口支持 `group_id` 筛选且省略时保持旧客户端查出全部媒体的兼容行为。
- 备份下载支持可选密码加密：采用 `scrypt` 派生密钥与分块 AES-256-GCM 流式加密并校验完整性，旧版未加密 zip 保持兼容；密码仅在请求体中传输，不写入磁盘、数据库或日志。恢复支持上传 zip、已有本地/自动备份列表和远程 HTTPS URL；远程恢复拒绝内网、回环、链路本地、元数据地址并逐跳校验重定向，恢复前必须先成功创建快照。
- 新增回收站：文章、页面、瞬间软删除后保留 slug 并可恢复或彻底删除；回收站内容从公开页面、搜索、RSS、Sitemap、计数和上下篇中排除。默认保留 30 天（`site.recycle_retention_days`，`0` 表示不自动清理），支持最多 100 项的批量恢复/彻底删除/置顶/隐藏/显示与清空回收站。
- 新增站内 301 跳转管理及 `redirects` 表：文章/页面修改 slug 时自动记录并合并历史跳转、检测循环；公开端仅对 `GET/HEAD` 返回 301 并保留查询参数，后台支持规则搜索、分页、编辑、删除和命中统计。
- 新增内容导出/导入：导出 zip 包含 manifest、Markdown 原文、可逆 frontmatter 与引用媒体（默认跳过加密文章并报告）；支持导入 Mote 导出包和 WordPress WXR（HTML 转 Markdown、分类标签映射、可选下载远程媒体并防 SSRF），冲突项默认跳过且逐项报告，不触发全量搜索重建。
- 新增通用 Webhook 通知与投递记录：支持通用 JSON POST、企业微信、钉钉（加签/关键词）、飞书（签名）、Telegram；通用请求携带 `X-Mote-Signature` HMAC-SHA256 签名，覆盖内容发布/更新/删除、评论、友链审核、备份失败/恢复、监测异常和测试事件。投递任务持久化并有限重试，默认仅允许公网 HTTPS，内网/HTTP 仅可通过高级开关显式开启。
- 新增 IndexNow 集成：默认关闭，开启后生成随机 Key 并提供 `/<key>.txt`，文章/页面首次公开或公开更新时异步提交，支持去重队列、失败重试、日志和手动重推全站。
- 新增 Newsletter 双确认订阅：支持订阅确认、退订落地页与一键退订、SMTP 群发、失败重试且不重发已成功项、`List-Unsubscribe` 邮件头、订阅者搜索/CSV 导出、活动预览/测试/群发/投递记录；官方主题页脚订阅表单默认关闭，可通过 `site.newsletter_form_enabled` 开启。
- 新增后台上传功能的国际化文案，以及回收站、跳转管理、内容导入导出、Webhook、IndexNow、Newsletter 管理界面与前台订阅表单样式。
- 文章与页面编辑器新增修订历史：每次保存自动记录内容快照（每对象保留最近 30 个不同版本），支持查看历史正文并一键恢复；加密文章拒绝从历史版本恢复。编辑器同时每 60 秒将未保存内容暂存到浏览器本地草稿，刷新或重新进入后可恢复或丢弃；文章改为自动保留最近 30 个历史版本后，不再依赖手动备份。
- 新增专题（系列合集）与相关文章：后台可创建/编辑/删除专题，文章可多选所属专题与手动相关文章；前台新增 `/topic/{slug}` 专题聚合页、文章页专题链接与相关文章区块，以及 `GET /api/v1/topics`、`/api/v1/topics/{slug}`、`/api/v1/posts/{slug}/related` 公开接口；未手动指定相关文章时按共享标签/分类自动推荐。
- 新增媒体替代文本（ALT）：媒体列表与编辑器可编辑并保存图片 ALT（最多 200 字符），自动用于媒体缩略图、灯箱和文章图片的 `alt` 属性；新增 `PATCH /api/admin/media/{id}/alt`。
- 新增失效链接检查：后台「设置 → 链接检查」可开关定时检查、外链检查与间隔，支持立即检查并展示结果列表与失效/正常状态；默认每 24 小时检查公开文章与页面中的站内链接，外链检查默认关闭（开启后最多检查 80 个外链）；新增 `GET /api/admin/link-checks`、`POST /api/admin/link-checks/run` 接口。
- 评论反垃圾增强：后台评论设置新增最短填写时间、频率上限、突发额度、单条最多链接数、屏蔽关键词与 `re:` 正则；评论提交接口新增 `started_at`，快速提交/超频返回 `429 rate_limited`，关键词命中返回 `400 blocked_content`，链接超限返回 `400 too_many_links`，蜜罐命中继续静默丢弃。
- 新增「专题」后台内容导航、专题管理页与「链接检查」设置标签页，并补齐上述新界面的英文翻译。

### Changed

- 数据库升级仅新增 `media_groups` 表与 `media.group_id` 关联列，创建默认分组并回填已有媒体的分组归属；不移动磁盘文件、不改变任何媒体 URL、也不重写文章、页面、瞬间、设置或导航中的引用。
- 所有分组的媒体文件平铺保存在 `uploads/` 目录，通过 `/media/<文件名>` 访问；移动图片仅批量更新 `media.group_id`，不迁移文件、不改写引用，移动前后地址与文件内容不变。
- 精简后台媒体库上传界面：移除独立的拖拽上传卡片与重复按钮，只保留工具栏的唯一「上传文件」按钮；拖拽上传覆盖整个媒体内容区，拖入时显示分组与限制提示，平时不占用空间。
- 删除媒体会同时删除磁盘上的原图与全部变体文件；媒体访问继续禁止目录列表与路径穿越，未知或缺失文件返回 404 且禁止缓存，并启用同源 Referer 防盗链与 `Cross-Origin-Resource-Policy: same-origin`。
- 站点 Favicon、Feed 图片路径、私有模式拦截、备份与恢复均兼容平铺媒体存储；后台设置页示例路径与相关 API、配置文档同步更新。
- 内容新增、修改、删除仅增量维护对应搜索文档，由 SQLite FTS 触发器同步索引，不再在每次保存时全量重建搜索索引；导航排序同样不再触发检索重建。
- 提升前台与后台静态资源版本号到 `1.0.0`，避免浏览器继续使用旧资源。
- 数据库迁移新增回收站/301 相关列与表（v12）、Webhook、IndexNow、Newsletter 表（v13），以及内容修订、专题、相关文章、链接检查表与媒体 `alt` 列（v14）；同步补充 `API_SPEC.md`、`docs/api.md`、`api/openapi.yaml`、`docs/configuration.md` 与中英文更新日志。
- 站点设置新增 `site.comment_min_seconds`（默认 2，0–60）、`site.comment_keywords`、`site.comment_max_links`（默认 2，0–20）、`site.comment_rate_limit`（默认 20，1–600）、`site.comment_rate_burst`（默认 5，1–100）、`site.link_check_enabled`（默认开启）、`site.link_check_external`（默认关闭）与 `site.link_check_interval_hours`（默认 24，1–168）；评论提交与编辑器表单相应扩展。
- 站点设置新增 `site.recycle_retention_days`（默认 30，范围 0–3650）与 `site.newsletter_form_enabled`（默认关闭）；Webhook 高级开关 `webhook.allow_private` / `webhook.allow_http` 默认关闭；IndexNow 设置项 `indexnow.enabled` / `indexnow.key` 默认关闭。
- MySQL 下 `newsletter_campaigns.content_md` 使用 `MEDIUMTEXT`，与 256KB 活动正文上限保持一致。

### Fixed

- 修复后台上传面板图片缩略图预览被控制台 CSP 拦截的问题，仅对图片放行同源 `blob:` 预览地址。
- 修复标签创建写入不存在的 `tags.updated_at` 列导致 SQLite 下创建标签失败的问题。
- 修复 Newsletter 活动删除接口允许删除非草稿活动的问题，现在仅允许删除草稿。
- 修复 IndexNow 提交载荷中 `host` 包含端口及主题 Key 文件可能被缓存的问题，并移除保存 IndexNow 配置时对站点域名的 DNS 依赖。
- 演示模式限制覆盖新增的回收站清空/批量写操作、跳转写操作、备份恢复、内容导入、Webhook 写操作与测试、IndexNow 写操作和 Newsletter 管理写操作。
- 修复备份恢复旧入口重复注册导致的行为冲突，并补充备份加密/恢复渠道、回收站/301、内容导入导出/WXR、Webhook 持久化重试、IndexNow 与 Newsletter 的自动化测试。
- 后台模块管理新增 Webhook 通知、IndexNow、邮件订阅三个可关闭模块，默认关闭并可在「模块管理」手动开启；关闭后隐藏相关导航/设置区、停止后台任务、接口返回 404 且保留已有数据。
- 后台导航移除独立「集成」分组：Webhook 通知并入「设置 → 通知设置」，IndexNow 并入「设置 → SEO 设置」；修复 IndexNow 页面渲染空白的问题。
- Newsletter 确认、退订、测试与群发邮件统一改用品牌化邮件外壳，自动带入站点 Logo、站点名、站点描述与页脚版权；活动正文自动嵌入，无需手写 HTML 外壳，预览/测试/群发一致。
- 前台列表页侧栏标签支持多选：点击选中、再次点击反选，按 AND 组合筛选并写入 URL；分页、进入文章后返回保持当前选择，离开列表页清除；筛选无结果时展示空状态并支持一键清除标签。
- 优化后台设置面板与模块管理界面：为分段切换按钮补齐主题化样式与选中态，修复备份恢复多重边框与重复说明、合并上传恢复操作、优化 Newsletter 订阅统计卡片布局与文案，并为新增界面与功能补齐英文翻译。
- 修复评论反垃圾错误码与文案不一致的问题，统一关键词/正则命中返回 `blocked_content`；修复媒体 ALT 保存与图片替代文本展示，确保缩略图、灯箱与编辑器一致使用 ALT。

## [0.9.15] - 2026-12-19

### Fixed

- 后台管理页、初始化向导与登录页左上角的品牌标识改用后台上传的站点 Logo；保存站点设置后立即刷新，重新加载页面时也会优先复用本地缓存的 Logo 与站点图标。
- 邮件模板中的站点 Logo 移除品牌色背景块，直接展示上传的 Logo，避免背景与 Logo 颜色相近时影响显示；未设置 Logo 时仍保留品牌色首字母标识。
- 修复服务端渲染后首页侧栏的分类与标签筛选无法再次点击反选的问题。
- 将界面示例站点名称统一改为「您的网站名」，不再出现「山茶小站」。

### Added

- 前台所有页面右下角新增回到顶部按钮，页面滚动超过 360px 后显示，回到顶部范围时隐藏，自动跟随主题并适配移动端安全区与减少动态效果偏好。

### Changed

- 提升前台与后台静态资源版本号到 `0.9.15`，避免浏览器继续使用旧资源。

## [0.9.14] - 2026-12-17

### Fixed

- 页脚品牌区改用后台上传的站点 Logo；配置 Logo 时由服务端渲染直接隐藏首字母图标，前端站点信息加载后也会同步切换，图片加载失败时回退显示首字母。

### Changed

- 提升前台与后台静态资源版本号到 `0.9.14`，避免浏览器继续使用旧资源。

## [0.9.13] - 2026-12-17

### Fixed

- 友链页面在尚无公开友链时仍可正常访问，导航栏与页脚中的「友链」入口保持显示，并展示申请友链入口与空状态提示，方便其他站长前来申请。
- 404 等错误页面使用后台上传的站点 Logo 作为品牌形象，不再始终显示站点名首字母图标；未配置 Logo 时仍使用首字母图标。

### Changed

- 提升前台与后台静态资源版本号到 `0.9.13`，避免浏览器继续使用旧资源。

## [0.9.12] - 2026-12-17

### Fixed

- 修复新打开页面时页头同时短暂显示站点名首字母图标与已上传 Logo 的问题：配置了站点 Logo 时由服务端渲染直接隐藏首字母图标，不再等待前端站点信息接口返回后才消失。

### Changed

- 提升前台与后台静态资源版本号到 `0.9.12`，避免浏览器继续使用旧资源。

## [0.9.11] - 2026-12-17

### Fixed

- 站点 favicon 改为服务端在首页与错误页的原始 HTML 中直接输出，不再只依赖前端脚本动态替换；新增 `/favicon.ico`、`/favicon.png` 与 `/apple-touch-icon.png` 路由，自动将后台配置的 JPG/PNG/GIF/WebP 图标裁切并转换为 Google 搜索与浏览器可识别的 PNG/ICO 格式，未配置时提供默认栅格图标兜底。
- 移除前台脚本对 `link[rel="icon"]` 的动态覆盖，避免已上传的 WebP 或 SVG 图标覆盖服务端输出的 PNG 图标，解决 Google 搜索与站长后台长期显示默认地球图标的问题。

### Changed

- 后台 Favicon 设置说明更新为支持的图片格式与默认图标行为。
- 提升前台与后台静态资源版本号到 `0.9.11`，避免浏览器继续使用旧资源。

## [0.9.10] - 2026-12-16

### Fixed

- 修复正文与后台编辑器预览中表格的列对齐：`align="center"` / `align="right"` 不再被基础样式覆盖，居中与右对齐列正常生效。
- 补全 Markdown 语法演示文章中的裸链接示例（在冒号后补空格，严格遵循 GFM 自动链接边界规则），演示站更新时一并同步。

### Changed

- 提升前台与后台静态资源版本号到 `0.9.10`，避免浏览器继续使用旧资源。

## [0.9.9] - 2026-12-16

### Added

- Markdown 渲染完整支持常用扩展语法：数学公式（`$...$`、`$$...$$` 行内与块级公式，KaTeX 渲染）、Mermaid 图表、GFM 表格、任务列表、删除线、自动链接、脚注、定义列表、Emoji 短代码、标点转换、标题锚点与代码语法高亮（Chroma）。原始 HTML 仍会被安全过滤。
- 后台版本更新说明中的数学公式与 Mermaid 图表会在展开「更新说明」后按需渲染；前台文章、后台预览与更新说明共用 `/assets/mote/` 下的本地渲染资源，不依赖外部 CDN。

### Fixed

- 修复文章编辑页「对照」模式左侧 Markdown 不可编辑的问题：左侧复用同一个正文编辑框，可继续输入、撤销重做与使用工具栏，右侧实时同步渲染预览。

### Changed

- 对照模式预览先在隐藏缓冲区完成公式与 Mermaid 渲染，再整体替换旧预览，避免输入时闪烁或出现半成品；防抖延迟为 180ms。
- 提升后台静态资源版本号到 `0.9.9`，避免浏览器继续使用旧后台脚本。

## [0.9.8] - 2026-12-16

### Fixed

- 修复移动端绑定设备在后台错误显示为 Apple 图标的问题：设备图标只依据实际型号 / 系统描述（如 `Mote-Android/0.3.6`）识别，不再混入绑定时生成的设备名称。
- 修复移动端绑定设备会出现在「API Key」列表中的问题：数据库新增 `api_keys.kind`（`api` / `app`），普通 API Key 与移动端绑定设备彻底分开，绑定设备改由 `GET /api/admin/mobile/devices` 与 `DELETE /api/admin/mobile/devices/{id}` 管理。

### Changed

- 后台「移动端 App」绑定文案统一为 Mote App，绑定设备名称改为 `App · 日期 时间`，自定义提示也同步更新；设置页与接口文档同步区分两类凭证。
- 后台静态资源版本号提升到 `0.9.8`，避免浏览器继续使用旧后台脚本。
- **升级提示**：数据库 v9 迁移会清空旧 `api_keys`（含普通 API Key 与旧绑定设备），升级后需重新创建 API Key 并重新用 App 扫码绑定；演示模式同步禁止新的移动端设备接口。

## [0.9.7] - 2026-12-16

### Added

- 后台「登录设备」支持识别设备形态与系统并显示对应图标（手机、平板、折叠屏、
  桌面端及 Apple / Android 等）；默认显示当前设备与最近 3 台会话，其余折叠为
  「另有 N 台设备 · 查看全部」。
- 通行密钥、API Key、已绑定移动设备与本地备份文件列表采用一致的折叠展示，
  超出条目收进「另有 N 项」入口；本地备份列表随文件数量自然增长，不再使用
  固定高度滚动区域。
- 启动与登录时自动清理过期登录会话，避免无效会话长期堆积。

### Changed

- 统一后台与前台表单控件：移除输入框与文本域的浮动标签，全部使用顶部外置标签、
  控件与可选说明文字的三段式结构；统一输入框、下拉框、文本域的高度、圆角、
  焦点与禁用状态，多列表单网格顶部对齐。
- 统一后台卡片网格：并排卡片等宽等高，内容悬殊的仪表盘版本卡与系统信息卡改为
  单列堆叠；统一卡片标题区、操作按钮垂直对齐，数值与时间使用等宽数字并防止
  超长文本溢出。
- 登录设备列表中的超长 User-Agent 改为单行截断，悬停可查看完整信息，避免撑破
  卡片布局。
- 提升后台静态资源版本号到 `0.9.7`，避免浏览器继续使用旧后台脚本。

## [0.9.6] - 2026-12-16

### Added

- 后台「设置 → 系统」新增「自动备份」：支持按间隔小时（1–168）、每天或每周
  定时计划，按站点时区执行，并可使用已保存配置立即备份。
- 可选自动上传到 WebDAV 或 S3 兼容存储，支持测试连接、保留份数
  （0–100，默认 7，0 表示不自动清理），并同步清理本地与远程旧备份。
- 支持在备份或上传最终失败时通过已启用的邮件 / Bark 发送通知，通知不包含
  密码或密钥；远程凭据仅保存在服务端，接口不回显。
- 新增本地备份文件列表，可下载或删除；演示模式下自动备份仅只读展示，
  保存、测试、立即备份与文件下载/删除仍返回 `403 demo_restricted`。

### Changed

- 提升后台静态资源版本号到 `0.9.6`，避免浏览器继续使用旧后台脚本。

## [0.9.5] - 2026-12-15

### Fixed

- 修复主题设置保存成功后「保存设置」按钮仍保持加载状态、持续转圈且无法再次
  点击的问题；成功提示现在会正常结束，按钮随后恢复可点击。
- 提升后台静态资源版本号，避免浏览器继续使用缓存的旧后台脚本。

## [0.9.4] - 2026-12-15

### Added

- 首页恢复 Hero 首屏：服务端直接渲染站点标题、描述与 Logo，首次访问会播放
  完整的标题收拢动画，并在向下滚动后平滑衔接到文章列表。
- 主题设置新增「首页 Hero」开关，默认开启；关闭后首页隐藏 Hero，直接从文章
  列表开始。
- 访客首次完整看过 Hero 后会在本地记录并直接进入文章列表；返回访客通过
  首屏内联脚本提前隐藏 Hero，避免页面闪烁。

### Changed

- 移动端 Hero 动画适配：避免地址栏高度变化触发重建，遵循系统“减少动态效果”
  设置，以静态 Hero 展示。
- 提升静态资源版本号到 `0.9.4`，避免浏览器继续使用旧 `app.js`/`style.css`。

## [0.9.3] - 2026-12-14

### Added

- 新增 `MOTE_DEMO` 演示模式：保留内容编辑、评论、图片上传和通行密钥体验，
  服务端拦截站点设置、菜单、主题、账号安全、备份与通知等高风险写操作；
  演示站上传上限为 10MB，数据回滚由部署层负责。
- 后台新增「站点菜单」编辑器：可调整主菜单顺序、名称和显隐，添加系统页面
  或自定义链接，并创建二级下拉菜单；首页固定为第一个且不可隐藏。

### Changed

- 初始化入口固定为 `/setup`，登录页不再显示初始化链接；初始化完成后
  `/setup` 与旧的 `/<admin>/setup` 均返回 404，初始化 API 返回 409。
- 上传不再接受 PDF，仅保留 JPG/PNG/GIF/WebP/AVIF 图片。
- 提升静态资源版本号到 `0.9.3`，避免浏览器继续使用旧 `app.js`/`style.css`。

### Fixed

- 空内容页统一返回 404：空友链、空瞬间、空导航、空归档、空分类、空标签
  和越界分页不再以 200 空页被搜索引擎收录；空区块同时从主菜单和 sitemap
  移除。首页在 0 篇文章时保留 200，但输出 `noindex` 且不进入 sitemap。
- 分类和标签计数不再包含隐藏文章，归档也不再输出隐藏文章，避免出现
  “数量大于 0、列表为空”的软 404。
- 修复旧设置中 `site.seo` 缺少 `allow_indexing` 时被解析为 `false`、
  导致整站被误加 `noindex` 的问题；缺省值现在保持允许收录。

## [0.9.2] - 2026-12-13

### Fixed

- 浮动标签改为按表单显式开启，仅评论表单使用；友链申请、加密文章解锁和
  导航搜索恢复原生标签与 placeholder，不再出现文字重叠。
- 搜索框统一为服务端渲染的图标、输入框和自定义清除按钮，隐藏浏览器原生
  清除图标，修复搜索页 placeholder 被浮动标签遮挡的问题。
- 友链申请从友链列表中拆成独立页面 `/links/apply`，友链页保留入口按钮；
  申请页带真实布局、验证码、成功状态和 `noindex`，提交后不再跳到空白页。
- 修复 MPA 改造后加密文章只有提示、没有解锁入口的问题；服务端输出解锁
  表单，JS 调用现有 `/api/v1/posts/{slug}/unlock` 后注入正文。
- 导航页补齐服务端图标、分组折叠、链接搜索和清除按钮；归档页改为年份/
  月份时间线，友链页改为服务端卡片布局。
- 提升静态资源版本号到 `0.9.2`，避免浏览器继续使用旧 `app.js`/`style.css`。

### Tests

- 新增 `/links/apply`、搜索清除按钮、分页边界和服务端错误页相关测试。

## [0.9.1] - 2026-12-13

### Fixed

- 修复 MPA 改造后首页、分类页和标签页丢失主题侧栏的问题，分类、标签和
  “关于本站”重新由服务端渲染。
- 修复瞬间页时间线结构不匹配样式的问题，日期、时间和卡片重新按两栏时间线
  排列；服务端 HTML 直接可读，JS 仅按需增强点赞和评论按钮。
- 修复检测页只显示空壳的问题：先输出可索引的静态壳，再由 JS 加载实时探针数据。

## [0.9.0] - 2026-12-12

### Changed

- **公开页面改为服务端渲染的 MPA**：首页、文章、页面、瞬间、导航、归档、
  搜索、分类和标签等页面由 Go 直接生成完整 HTML、标题、description、
  canonical、Open Graph、Twitter Card 和 JSON-LD；主题 JS 只负责主题切换、
  菜单、评论、灯箱等交互增强，不再请求首屏数据或替换 `#main`。
- **主题契约升级**：主题根目录需要包含 `index.html`（含
  `<!--seo:start-->...<!--seo:end-->` 和 `<main id="main">`），可选
  `error.html`；主题 JS 不再负责页面渲染。同步重写
  `docs/theme-development.md`、`docs/frontend.md` 和 `docs/offline.md`。
- **错误页与真实状态码**：新增独立错误页模板。401、403、404、408、425、
  429、500、502、503、504 返回真实 HTTP 状态码和
  `X-Robots-Tag: noindex`，不再用 200 返回“加载失败”页面；错误页不加载
  `assets/app.js`。
- **移除快照兜底**：删除 `/snapshot.json`、快照生成工具和 `make snapshot`；
  `GET /api/v1/snapshot` 保留为公开数据导出接口，供备份、迁移和外部消费。
- **移除内置 Sky Blog 主题**：默认主题由主题目录提供，外部主题按新的
  MPA 契约开发；旧版客户端渲染主题需要迁移。

### Fixed

- 修复 Google 将“加载失败 · StarSpace”收录为首页标题和描述的问题：公开
  页面不再依赖首屏 API，错误页不再被搜索引擎索引。
- 分页越界（如 `?page=999`）返回 404，不再返回 200 空列表。
- 页面 HTML 的 header/footer 站点名由服务端注入，禁用 JavaScript 时也能看到
  品牌信息。

### Compatibility

- 配套 App 0.3.x 无需更新；本次变更未修改 `/api/admin/*`、`/api/auth/*`、
  `/api/v1/site` 等 App 使用的接口。

## [0.8.7] - 2026-12-12

### Added

- **主题开发指南**：新增 `docs/theme-development.md`，覆盖主题目录、
  `theme.json`、设置表单 schema、SSR/SEO 注入、前台路由和公开 API，并在
  README 与文档首页添加入口。

### Fixed

- **邮件通知 Logo**：改用邮件客户端兼容的表格布局。未配置 Logo 时，首字母
  色块在 Gmail App、Yahoo Mail 和 Outlook 中保持居中；配置 Logo 时保持
  比例，图片加载失败会自动回退为首字母。

## [0.8.6] - 2026-12-11

### Fixed

- 修正站长认证徽章与昵称的间距和垂直对齐，徽章现在贴近昵称右上角，前台和后台评论保持一致。

## [0.8.5] - 2026-12-11

### Fixed

- 修复后台设置页点击“保存设置”无响应的问题：移除已迁移到主题管理的分页字段残留校验，避免保存时抛出 JavaScript 错误。
- 移除瞬间评论回复框中的“回复瞬间或访客评论…”占位提示。

## [0.8.4] - 2026-12-11

### Fixed

- 站长认证徽章移到昵称右上角，并略微放大到 14px，更接近 X 的认证样式。

## [0.8.3] - 2026-12-11

### Fixed

- 缩小评论区站长认证徽章，并让其紧贴昵称显示。

## [0.8.2] - 2026-12-11

### Added

- **瞬间互动**：瞬间支持匿名点赞（同一浏览器一票，可取消）和评论；评论复用文章评论的审核、验证码、蜜罐、频率限制与邮件通知。站长可在网页后台和移动端 App 查看点赞数、评论数与待审数，展开评论并直接回复。
- **站长认证与昵称保护**：站长回复自动通过，并在前台、后台与 App 中于昵称旁显示 X 风格认证对勾。后台新增「站长昵称」（修改会同步历史站长回复）和敏感昵称黑名单，内置 `admin`、`webmaster`、`站长`、`管理员` 等词，支持自定义；匹配时忽略大小写、全角字符与零宽字符。
- **配套 App 0.3.0**：iOS / iPadOS / Android 客户端支持瞬间点赞数、评论数、待审数和站长回复。

### Changed

- 后台评论列表按文章 / 瞬间筛选，并显示评论所属的文章标题或瞬间摘要。
- 评论通知模板的目标名称与链接会区分文章和瞬间。

## [0.8.1] - 2026-12-11

### Changed

- **发布流程**：`release` 工作流在发布标签时同时构建并推送
  `linux/amd64`、`linux/arm64` 的 GHCR 镜像，Release Notes 会自动附带
  `docker pull` 命令；`docker-publish` 继续负责 `main` 和手动构建。
- **主题管理**：切换主题按钮的图标改为 ⇄，与切换操作更贴切。

## [0.8.0] - 2026-12-11

### Added

- **主题设置**：主题可在 `theme.json` 中声明 `settings` 表单，后台「系统 →
  主题管理」会按当前主题自动渲染分组、字段说明和保存操作；支持文本、长文本、
  数字、开关、下拉、URL 与颜色字段，并由后端统一校验。主题设置通过
  `GET /api/v1/theme` 暴露给主题前端，后台通过
  `GET/PUT /api/admin/theme-settings` 读写。

### Changed

- 后台「主题管理」与「主题设置」合并为同一页：主题列表、安装、切换和当前
  主题设置集中管理，侧边栏只保留一个「主题管理」入口。
- 默认主题的列表分页、默认封面和页脚信息从「设置」中的分散位置移到
  「系统 → 主题管理」；默认主题仍映射回原有 `site.*` 字段，保存后与
  既有设置接口完全兼容。
- `scripts/install.sh` 支持使用同目录的本地二进制和 `themes/` 目录；
  `scripts/package-release.sh` 可生成本地离线安装包及主题 zip，便于离线部署。

## [0.7.1] - 2026-12-11

### Fixed

- **系统设置布局**：把「备份与恢复」卡片移动到「版本与更新」右侧，两张
  卡片等宽等高；移动端仍自动切换为单列。

## [0.7.0] - 2026-12-11

### Added

- **备份与恢复**：后台「设置 → 系统 → 备份与恢复」支持下载 ZIP 备份，内容包含
  数据库一致性快照与 `uploads/` 媒体文件；上传备份后会在下次重启时恢复，
  并在数据目录保留恢复前的数据。SQLite 与 MySQL 均受支持。
- **Linux 安装脚本**：新增 `scripts/install.sh`，自动识别 `amd64`/`arm64`
  并下载对应 Release；GitHub 直连失败时自动尝试加速节点。支持安装/升级、
  卸载、修改管理员用户名和密码、关闭 2FA、查看状态/日志、重启和备份数据。
- **`mote` 快捷命令**：安装脚本会注册 `mote` 命令，安装完成后输入 `mote`
  即可打开交互式安装与维护菜单。
- **管理员恢复命令**：新增 `mote admin status|set-username|set-password|disable-2fa`，
  可在不使用 Web 后台时恢复账户访问。

### Security

- 恢复包会校验路径、符号链接、条目大小、SQLite 完整性和数据库类型；恢复
  失败时保留原数据库与媒体文件。
- 修改管理员密码、用户名或关闭 2FA 后，该管理员的旧会话会全部失效。

## [0.6.2] - 2026-12-08

### Fixed

- **移动端绑定弹窗自动关闭**：后台生成绑定二维码后，手机端首次校验令牌成功，
  网页端会自动关闭二维码弹窗并刷新已绑定设备列表，无需手动点击关闭。
- 补充绑定弹窗的自动关闭提示，并更新前端静态资源缓存版本。

## [0.6.1] - 2026-12-08

### Added

- **移动端设备管理**：每把 App 绑定 Key 记录设备型号、IP 地址和最近访问时间；
  后台「系统 → 移动端 App」可查看已绑定设备并一键移除。App 请求会通过
  `X-Mote-Device` 上报系统版本与设备型号，最近访问时间每小时最多刷新一次。

### Changed

- 移动端 App 入口从「设置 → 系统」移到一级「系统」导航下，与系统信息、
  安全设置等站点级配置并列。

### Fixed

- App 扫码绑定成功后自动关闭扫码页，不再停留在相机预览。
- 移动端绑定页的设备列表与二维码弹窗统一使用后台设计系统与中英文文案。

## [0.6.0] - 2026-12-08

### Added

- **移动端 App 绑定**：后台「系统 → 移动端 App」可生成一次性展示的绑定二维码。
  新增 `POST /api/admin/mobile/bind`，创建 `write` API Key，并返回站点 URL、
  二维码内容与安全提示；App 扫码或手动输入后先校验权限，再写入 Keychain。
- **独立 iOS 管理端**：新增 [mote-app](https://github.com/usxs/mote-app) 原生
  SwiftUI 项目，支持扫码绑定、仪表盘、文章/瞬间创作、评论审核、媒体库、
  独立页面与导航管理。

### Security

- 绑定接口只允许已登录的 Cookie 会话调用，API Key 调用返回
  `403 session_required`，避免已有令牌继续派生新令牌。
- 绑定 Key 的明文只返回一次；二维码等同于超级管理员凭证，撤销绑定需在后台
  删除对应的 API Key。

## [0.5.0] - 2026-12-08

### Added

- **模块、主题与友链**：新增友链、探针、站点监测、数据统计四个内置模块，
  可在后台按需关闭；新增外部主题目录、主题上传安装、热切换与删除回退。
- **检测页面**：前台原「探针」升级为只读「检测」，统一展示服务器探针与
  HTTP 200 站点监测；支持按模块显示探针、监测或双栏 Tab，不含任何写操作入口。
- **站点监测**：按自定义间隔检测 HTTP 200 可用性，记录延迟、状态码和错误，
  展示 24 小时/7 天可用率与最近 30 次状态条；后台支持立即检测与日志查看。
- **友链审核**：前台友链申请接入与评论一致的验证码、蜜罐和 IP 限流；
  后台审核通过/拒绝时可填写拒绝原因，并向站长邮箱异步发送审核结果通知。
- **通知模板**：后台「设置 → 通知设置 → 通知模板」支持友链审核通过、
  友链审核拒绝、新评论、评论通过、评论回复五种场景，分别编辑邮件主题、
  HTML 正文和 Bark 标题/正文/分组/图标/铃声，支持变量说明、实时预览、
  保存与恢复默认；实际发信和推送统一读取数据库模板。
- **品牌化邮件**：内置响应式表格布局邮件模板，展示站点名称、Logo、状态标识、
  信息卡片和页脚链接；默认模板支持中英文，并跟随站点品牌信息渲染。
- **国际化**：后台与前台支持完整中英文运行时切换，语言修改即时生效；
  初始化向导自动检测浏览器 `Accept-Language` 和系统 `LANG`，新站点默认使用
  检测到的语言，同时保留手动切换入口。
- **版本与更新**：后台「版本与更新」的 Release Notes 改为安全 Markdown 渲染，
  适配日间/夜间主题；支持正式版、预发布版与开发版状态区分。
- **Docker 与发布**：新增多架构 GHCR 构建工作流（`linux/amd64`、`linux/arm64`），
  支持 main、版本标签和手动触发；Docker 镜像支持持久化 `/data` 与外部
  `/themes` 目录；新增中英文 Release Notes 生成流程和 `CHANGELOG.en.md`。

### Changed

- 前台导航与页面标题由「探针」统一为「检测」，新地址 `/detection` 兼容旧地址 `/probe`。
- 通知发送从硬编码邮件改为数据库模板渲染，评论通知、友链审核通知和测试通知共用同一套模板。
- 默认通知模板按站点语言生成；已有模板保留自定义内容，旧版品牌标题自动升级为站点名称。
- Docker 镜像启动时自动创建可写的 `/data` 和 `/themes` 目录。
- README、部署文档和发布流程同步为中英文，GitHub Release 使用中英文对照更新日志。

### Fixed

- 友链申请与评论区使用一致的验证码、限流和蜜罐校验，前后端均校验并返回明确错误。
- 通知预览不再硬编码 `Mote`，状态标识、主题和示例数据跟随当前站点名称、Logo 与链接。
- 离线缓存提示和日期格式跟随界面语言切换，不再在英文界面显示中文日期。
- Markdown Release Notes 对 `javascript:`、`vbscript:`、`data:` 链接做安全过滤，避免 XSS。
- Docker 镜像版本号改由 Git 标签/`git describe` 注入，不再把分支名 `main` 当作版本号。

### Upgrade notes

- 首次启动自动创建 `notification_templates` 表并写入默认模板，无需手动迁移。
- 已有通知模板不会被覆盖；旧版 `Mote 通知` 等品牌标题会自动升级为 `{{site_name}} 网站通知`。
- Docker 用户建议同时挂载 `/data` 与外部主题目录 `/themes`，并将两者纳入备份。
- 新安装会按浏览器/系统语言初始化；已有站点保持原语言设置。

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
  关闭开关不会清空已有自定义封面。预设资源随官方主题分发，不依赖外链。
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
- 生产环境部署本版本后，`/snapshot.json` 不再依赖构建时生成的静态快照；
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

- Go backend binary with themed public pages and an embedded admin console.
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
