# Changelog

All notable changes to Mote are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project aims
to use [Semantic Versioning](https://semver.org/).

The latest release is **v0.9.15**. An English mirror is maintained in
[CHANGELOG.en.md](CHANGELOG.en.md); both files are used to build bilingual
GitHub Release notes.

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
- **移除内置 Sky Blog 主题**：默认主题继续内嵌在二进制中，外部主题按新的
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
  「系统 → 主题管理」；内置默认主题仍映射回原有 `site.*` 字段，保存后与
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
