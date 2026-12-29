<p align="center">
  <img src="docs/assets/logo.svg" alt="Mote" width="96">
</p>

<h1 align="center">Mote</h1>

<!-- no-claude-badge:start -->
<p align="center">
  <a href="https://github.com/usxs/mote/releases/latest"><img src="https://img.shields.io/github/v/release/usxs/mote?label=release&color=9B3520" alt="Latest release"></a>
  <img src="https://img.shields.io/github/go-mod/go-version/usxs/mote?label=go&color=00ADD8" alt="Go version">
  <a href="https://github.com/usxs/mote/pkgs/container/mote"><img src="https://img.shields.io/badge/ghcr.io-usxs%2Fmote-2496ED?logo=docker&logoColor=white" alt="Docker image"></a>
  <a href="./LICENSE"><img src="https://img.shields.io/badge/License-MITNC--1.0-dc2626.svg" alt="License: MITNC-1.0"></a>
  <a href="./CLAUDE.md"><img src="https://img.shields.io/badge/Anthropic_Claude-Prohibited-111827.svg" alt="Anthropic Claude: Prohibited"></a>
</p>
<p align="center">
  <img src="https://img.shields.io/badge/platform-Linux%20%7C%20macOS%20%7C%20Windows-4B5563" alt="Platforms">
  <a href="https://www.mote.blog"><img src="https://img.shields.io/badge/website-mote.blog-9B3520" alt="Website"></a>
  <a href="https://www.mote.blog/docs/"><img src="https://img.shields.io/badge/docs-mote.blog%2Fdocs-4B5563" alt="Docs"></a>
</p>
<!-- no-claude-badge:end -->

> 一个可以认真写博客、随手发瞬间、顺手收藏链接的轻量自托管站点。

Mote 是一个由单个 Go 后端二进制提供服务的零构建前端内容系统：默认 SQLite（可选 MySQL），在服务端渲染 Markdown；管理后台和公开前台主题都是原生 HTML/CSS/JS，由同一个进程、同一个域名直接提供。前台主题放在外部主题目录中，按需加载。

它适合想要长期写作、又不想维护一套复杂前端工具链的人：启动一个容器、运行一键脚本，或下载后端二进制并安装主题，完成网页向导，就可以开始写。

<p align="center"><a href="README.en.md">English README</a> · <a href="https://www.mote.blog/docs/">文档</a> · <a href="api/openapi.yaml">API 契约</a> · <a href="https://github.com/usxs/mote/releases">Releases</a></p>

## 目录

- [特性](#特性)
- [页面展示](#页面展示)
- [技术栈](#技术栈)
- [快速开始](#快速开始)
- [iOS 管理端](#ios-管理端)
- [配置](#配置)
- [初始化流程](#初始化流程)
- [管理员入口](#管理员入口)
- [模块与主题](#模块与主题)
- [通知模板与双语界面](#通知模板与双语界面)
- [版本与更新](#版本与更新)
- [数据、备份与恢复](#数据备份与恢复)
- [部署](#部署)
- [发布流程（维护者）](#发布流程维护者)
- [开发与测试](#开发与测试)
- [项目结构](#项目结构)
- [API 与 AI](#api-与-ai)
- [贡献与问题反馈](#贡献与问题反馈)
- [许可证](#许可证)

---

## 特性

### 写作与内容管理

- **文章、页面、瞬间、分类、标签、媒体、评论、导航** 都在浏览器里管理。
- Markdown 编辑器支持 **写作 / 预览 / 对照** 三种视图、格式工具栏、快捷键、拖拽/粘贴上传图片；支持 GFM 扩展语法、数学公式、Mermaid 图表与代码高亮。
- 文章支持草稿、置顶、隐藏、定时发布时间、摘要、封面、标签和整篇加密。
- 媒体上传自动生成 320 / 640 / 1280 / 2560 宽 WebP 响应式变体，原图不长期保留。
- 评论支持审核、回复、IP 黑名单、站长昵称与敏感昵称拦截，以及可自定义模板的 SMTP / Bark 通知。
- 瞬间支持匿名点赞（可取消）与评论；站长可在后台直接回复，回复在前后台与 App 中显示认证对勾。
- SQLite FTS5 + trigram 索引，中文可按子串搜索；短词和 MySQL 自动回退 `LIKE`。

### 阅读与站点体验

- 响应式首页、文章详情、分类/标签、归档、搜索、瞬间时间线、独立页面和书签导航。
- 服务端输出每页独立的 title、description、canonical、Open Graph、Twitter Card 和 Article/Breadcrumb JSON-LD。
- 自动生成分页 sitemap、RSS 和 robots.txt；后台可配置搜索引擎验证与索引开关。
- 支持减少动态效果（`prefers-reduced-motion`）。

### 模块、主题与友链

- **内置模块开关**：友链、探针、站点监测、数据统计默认开启，可在 **后台 → 系统 → 模块管理** 单独关闭。关闭后侧边栏与前台导航入口同步隐藏，相关页面和 API 返回 404；站点监测的后台调度器会取消并等待退出，重新开启时自动恢复，不会空转。
- **可换主题**：前台主题放在外部主题目录，官方主题 **Mote Folio** 在独立仓库 [usxs/mote-theme-folio](https://github.com/usxs/mote-theme-folio) 维护，前端发版无需升级后端。Docker 镜像、一键安装脚本、离线包与各平台完整包会预置官方主题，仅裸二进制部署需另行下载安装主题。放在 `themes/<theme-id>/` 的主题会被自动识别。首次初始化向导的最后一步可在缺少主题时一键安装官方主题或上传 `.zip`；后台 **系统 → 主题管理** 也提供空状态一键安装、热切换、上传 `.zip` 安装或更新、一键更新带 GitHub 仓库声明的官方主题、删除未启用主题以及配置当前主题的设置，切换无需重启。站点始终保留一个启用主题；没有任何可用主题时公开页面返回 503 并提示到后台安装或启用主题，后台仍可管理并上传主题；分页、默认封面、页脚等站点级设置仍在后台站点设置中维护。
- **友链系统**：前台 `/links` 展示已审核友链，提供带验证码/限流/蜜罐的申请表单；后台支持按状态筛选、通过、拒绝、编辑、排序和主动新增。公开接口只返回已通过数据且不包含站长邮箱。
- **头像降级**：友链图标为空或加载失败时，自动显示与主题一致的首字色块，支持中英文和 Emoji。

### 检测与数据统计

- **检测板块**：前台 `/detection`（兼容旧地址 `/probe`）以只读方式展示探针服务器状态与站点监测，不含任何写操作入口。后台侧边栏的 **检测** 包含探针配置与站点监测。站点监测按自定义间隔发起带超时和 User-Agent 的请求，仅 HTTP 200 判定为正常，记录状态码、延迟和错误；支持手动立即检测、24 小时/7 天可用率与状态条。日志只保留最近 7 天。
- **Umami 流量看板**：后端代理 Umami API 并做 5 分钟内存缓存，支持 API Token 或用户名密码换取 Token；凭证只保存在服务端，前台和公开接口都不会返回。未配置或请求失败时显示提示，失败时优先展示缓存数据。
- **站内数据图表**：文章、字数、分类、标签、评论、友链、浏览量等指标，以及发文趋势、分类占比、热门标签、热门文章、评论排行和活跃评论者，均由本地数据库聚合；图表使用内联 SVG，无第三方 CDN。
- **可用性概览**：复用站点监测数据展示整体在线率、平均延迟与状态条，也可选填外部 Uptime Kuma 状态页 JSON 地址。

### 安全与运维

- 单域名同源部署：页面、后台、API、媒体和 RSS 不需要 CORS 或第二个域名。
- bcrypt 密码、CSRF 校验、登录限流、会话管理、两步验证（TOTP）、恢复码和 WebAuthn 通行密钥。
- API Key 支持只读/读写作用域，适合脚本和外部工具。
- **管理员入口可自定义**：默认 `/admin`，可在 **设置 → 安全设置 → 管理员入口** 修改。修改需要当前密码，启用 2FA 时还需要动态码或恢复码；旧入口立即返回 HTTP 401，不重定向、不泄露新地址。
- **演示模式**：设置 `MOTE_DEMO=1` 后，站点可正常登录、编辑内容和上传图片，但站点设置、菜单/主题、账号安全与出口类操作会被只读限制，上传上限降为 10MB。适合公开试玩；数据回滚由部署层负责，见 [演示站](docs/demo.md)。
- 版本检查只认 GitHub **正式 Release**，区分正式版、预发布版和开发版，不会把 git commit 或开发构建误判成新版本；Release Notes 在后台按 Markdown 安全渲染，适配日间/夜间主题。
- **统一通知模板**：后台 **设置 → 通知设置 → 通知模板** 可分别编辑友链审核通过、友链审核拒绝、新评论、评论通过、评论回复五种场景的邮件主题、HTML 正文与 Bark 标题/正文/分组/图标/铃声；内置品牌化响应式邮件模板，支持占位变量、实时预览与一键恢复默认。
- **中英文双语界面**：公开页面、管理后台、初始化向导均可在中文与英文之间即时切换；初始化时优先根据浏览器 `Accept-Language`，并在服务端回退检查 `LANG` / `LC_ALL`，自动选择向导与站点默认语言。英文语言包内嵌在二进制中，不依赖外部 CDN 或翻译服务。
- **架构与安全**：后端按领域拆分为多个子包，并由 `internal/arch` 依赖测试约束分层；v1.1.0 优化了首页与列表查询性能，并修复了全量安全审计发现的问题，详见 [CHANGELOG](CHANGELOG.md)。

## 页面展示

| 首页 | 文章详情 |
| --- | --- |
| ![首页文章列表](docs/screenshots/home.png) | ![文章详情](docs/screenshots/post.png) |

| 后台仪表盘 | 文章编辑 |
| --- | --- |
| ![后台仪表盘](docs/screenshots/admin-dashboard.png) | ![文章编辑](docs/screenshots/admin-editor.png) |

| 系统设置与版本面板 | 安全设置与管理员入口 |
| --- | --- |
| ![系统设置](docs/screenshots/admin-settings.png) | ![安全设置](docs/screenshots/admin-security.png) |

| 移动端首页 | 移动端文章 |
| --- | --- |
| ![移动端首页](docs/screenshots/mobile-home.png) | ![移动端文章](docs/screenshots/mobile-post.png) |

## 技术栈

| 层 | 实现 |
| --- | --- |
| 后端 | Go 1.27+，标准库 `net/http`，单个后端二进制 + 外部主题目录 |
| 数据库 | SQLite（`modernc.org/sqlite`，默认，CGO-free）或 MySQL |
| 前端 | 原生 HTML / CSS / JavaScript，主题目录运行时加载，无框架、无构建步骤、无 CDN |
| 管理后台 | 嵌入式静态 SPA，`go:embed` 打包进二进制 |
| Markdown | `goldmark` |
| 媒体 | `golang.org/x/image` + `gen2brain/vpx` 生成 WebP 变体 |
| 认证 | bcrypt、TOTP、WebAuthn、HttpOnly 会话、CSRF、API Key |
| 搜索 | SQLite FTS5 + trigram（短词/MySQL 回退 `LIKE`） |
| 发布 | GitHub Actions 多平台构建 + GitHub Release + GHCR 镜像 |

## 快速开始

### Docker（推荐）

```bash
docker run -d --name mote \
  -p 8787:8787 \
  -v mote-data:/data \
  -e TZ=Asia/Shanghai \
  ghcr.io/usxs/mote:latest
```

打开 <http://localhost:8787/>，首次访问会跳转到固定初始化入口 <http://localhost:8787/setup>。`ghcr.io/usxs/mote` 同时提供 `linux/amd64` 与 `linux/arm64` 镜像，并按版本、`latest` 与 `sha-*` 打标签。

镜像内置官方主题 Mote Folio，容器启动时会把预置主题复制到 `/themes`（不覆盖已有主题）。建议同时挂载独立的主题卷 `/themes`，以便保留后台更新的主题文件和自行上传的主题：

```bash
docker run -d --name mote \
  -p 8787:8787 \
  -v mote-data:/data \
  -v mote-themes:/themes \
  -e TZ=Asia/Shanghai \
  ghcr.io/usxs/mote:latest
```

`MOTE_THEMES_DIR` 默认为 `/themes`，也可显式传入其他容器内路径。主题目录与站点数据分开备份。

也可以使用仓库内的 Compose 配置：

```bash
docker compose up -d
```

镜像默认以非 root 用户 `mote`（uid/gid `10001`）运行。如果绑定挂载宿主机目录，可在 Compose 中设置 `user: "<uid>:<gid>"` 并将目录归属改为同一用户，详见 [绑定挂载与目录权限](docs/deployment.md#绑定挂载与目录权限)。

### 一键安装（Linux）

Linux 服务器可以执行一条命令，自动识别 `amd64` / `arm64`、下载对应 Release 二进制并配置 systemd。GitHub 直连失败时会自动切换加速节点：

```bash
curl -fsSL https://raw.githubusercontent.com/usxs/mote/main/scripts/install.sh -o /tmp/mote-install.sh && sudo bash /tmp/mote-install.sh
```

安装完成后，直接在终端输入 `mote` 即可再次打开安装与维护菜单：安装/升级、卸载、修改管理员账户密码、关闭 2FA、查看状态、日志、重启和备份数据。默认安装到 `/opt/mote`，数据在 `/var/lib/mote`，服务名 `mote`；可通过 `MOTE_INSTALL_DIR`、`MOTE_DATA_DIR`、`MOTE_PORT`、`MOTE_VERSION`、`MOTE_PROXIES`、`MOTE_COMMAND` 覆盖。非交互用法见 [部署文档](docs/deployment.md#二进制--systemd不使用-docker)。

如果 `raw.githubusercontent.com` 无法访问，可在地址前加加速节点前缀，例如 `https://ghproxy.net/https://raw.githubusercontent.com/usxs/mote/main/scripts/install.sh`。

脚本安装时默认从同一个 Mote Release 获取配套的 `folio.zip` 并预置到主题目录；设置 `MOTE_THEME_REPO`、`MOTE_THEME_VERSION`、`MOTE_THEME_ASSET`（或 `MOTE_THEME_CUSTOM=1`）时改为从主题仓库按指定版本或最新下载。下载失败不会阻断后端安装，可稍后在后台手动上传或点击更新。本地可用 `scripts/package-release.sh` 生成离线安装包和各平台完整包：构建时解析一次最新稳定官方主题并携带 `themes/`，`install.sh` 优先使用同目录的二进制，首次安装时复制包内主题且不覆盖已有主题。

### 下载完整包

从 [GitHub Releases](https://github.com/usxs/mote/releases) 下载对应平台的完整包。一个压缩包同时包含后端二进制与官方主题 `themes/folio/`，解压后完成初始化向导即可使用：

```bash
tar xzf mote-<version>-linux-amd64-bundle.tar.gz
cd mote-<version>-linux-amd64-bundle
./mote
```

Windows 下载 `mote-<version>-windows-amd64-bundle.zip`，解压后进入目录运行 `mote.exe`。默认监听 `:8787`，首次访问会自动跳转到 `http://localhost:8787/setup` 完成向导。升级时只替换二进制，保留 `themes/` 与数据目录（默认 `./data`）。

高级选项：只需要裸二进制时，可以单独下载 Release 中的裸二进制，再用它自带的 `mote theme install` 命令下载并安装官方主题（默认安装到程序同级的 `themes/folio/`；主题目录解析与服务端一致：`MOTE_THEMES_DIR` > 可写程序同级 `themes/` > 数据目录 `themes/`）：

```bash
chmod +x mote-linux-amd64
./mote-linux-amd64 theme install
MOTE_DATA_DIR=./data ./mote-linux-amd64
```

离线环境可先从 Releases 下载 `folio.zip`，再安装本地主题包（`--file` 不限制主题 ID，且优先于 `MOTE_THEME_ZIP`；`--dest DIR` 可显式指定主题根目录并安装到 `DIR/<theme-id>`）：

```bash
./mote-linux-amd64 theme install --file folio.zip
./mote-linux-amd64 theme install --file my-theme.zip --dest /opt/mote/themes
```

Windows 裸二进制为 `mote-windows-amd64.exe`，运行 `mote.exe theme install` 即可，同样支持 `--file` 与 `--dest`。后端不再内嵌默认主题，裸二进制部署必须准备主题；没有可用主题时公开页面返回 503，后台仍可上传、切换和管理主题。`mote theme install` 默认从官方仓库 `usxs/mote-theme-folio` 下载 `folio.zip`，可用 `--version`/`--repo`/`--asset` 或对应 `MOTE_THEME_*` 变量覆盖，下载加速前缀通过 `MOTE_PROXIES` 配置；下载失败时可检查网络、设置代理或使用 `--file folio.zip`。`scripts/fetch-theme.sh` 保留在源码仓库，供从源码运行、安装脚本和维护工具链使用。

### 从源码构建

```bash
CGO_ENABLED=0 go build -trimpath -o mote ./cmd/mote
bash scripts/fetch-theme.sh --dest themes
MOTE_DATA_DIR=./data ./mote
```

或者：

```bash
make build        # 输出 ./bin/mote，版本号来自 git describe
bash scripts/fetch-theme.sh --dest themes
make run          # 开发模式运行，数据写入 ./data
```

环境要求：Go 1.27+。前端和后台均为原生静态资源，不需要 Node.js、npm 或打包工具；前台主题由 `themes/` 目录在运行时加载。

## iOS 管理端

原生 SwiftUI 管理端独立维护：[usxs/mote-app](https://github.com/usxs/mote-app)。最低 iOS 17，使用 Swift 6、Swift Charts、VisionKit、PhotosUI 和 WebKit，不引入任何第三方依赖；单站点、竖屏 iPhone，Bundle ID 为 `com.usxs.mote.ios`。

当前已完成 Phase 1–4：

- 后台 **系统 → 移动端 App** 生成一次性展示的绑定二维码，App 扫码后用 `X-API-Key` 调用 `/api/auth/me` 校验 write 权限，并将 Key 存入 Keychain。
- 仪表盘（统计、洞察、快捷入口）、文章列表与筛选、Markdown 编辑器、服务端预览、封面/正文图片上传、瞬间发布。
- 评论审核：状态筛选、详情、通过、垃圾、拒绝、删除、站长回复与左滑操作，Tab 显示待审核红点；评论列表标注所属文章或瞬间。
- 瞬间互动：点赞数、评论数、待审数、评论列表与站长回复，站长回复显示认证徽章。
- 完整媒体库：网格缩略图、搜索、分页、相册上传转 JPEG、详情、复制直链/Markdown 与删除。
- 独立页面与导航管理：页面列表/编辑/删除，导航分组与条目的增删改、上下移排序。
- 图片在客户端统一缩放并转 JPEG 后上传；私有模式媒体通过带鉴权的 `AuthorizedAsyncImage` 加载，Markdown 预览中的媒体也通过自定义 URL Scheme 携带 `X-API-Key` 加载。

构建方式、版本与使用说明见 [mote-app README](https://github.com/usxs/mote-app#readme)。

绑定二维码等同于超级管理员凭证。不要分享或保存二维码，并妥善保管已绑定设备；撤销绑定需在后台删除对应的 API Key。

## 配置

常用环境变量：

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `MOTE_DATA_DIR` | `./data` | 数据目录，包含配置、SQLite 和上传文件 |
| `MOTE_LISTEN` | `:8787` | HTTP 监听地址 |
| `MOTE_ADMIN_PATH` | `/admin` | 管理后台入口；设置后后台 UI 不允许再修改 |
| `MOTE_DB_DRIVER` | `sqlite` | `sqlite` 或 `mysql` |
| `MOTE_DB_DSN` | 空 | MySQL DSN |
| `MOTE_UPDATE_TOKEN` | 空 | 可选的 GitHub Token，提高 API 限额 |
| `MOTE_SETUP_TOKEN` | 空 | 可选的初始化向导访问令牌 |
| `MOTE_DEMO` | `0` | 设为 `1` 开启演示模式：限制站点结构、菜单/主题、账号安全等高风险写操作，上传上限 10MB；内容编辑和评论仍可用，详见 [演示站](docs/demo.md) |
| `MOTE_THEMES_DIR` | 见下文 | 主题目录；未设置时优先使用程序同级的 `themes/`，不可写则回退到数据目录下的 `themes/` |
| `MOTE_TRUSTED_PROXIES` | 空 | 可信反代 IP / CIDR（逗号或空格分隔）；仅这些来源的 `X-Forwarded-For` / `X-Real-IP` 会被采信，默认不信任转发头 |
| `TZ` | 系统时区 | 站点时区，影响发布时间和瞬间日期分组 |

也可以使用命令行参数 `-data-dir` 和 `-listen`，或直接编辑 `data/config.json`。配置写入采用临时文件 + rename，权限为 `0600`。

## 初始化流程

| 步骤 | 内容 |
| --- | --- |
| 1. 站点 | 网站名称、Logo、界面语言；站点域名默认使用当前访问地址，语言由浏览器与服务端环境自动判定 |
| 2. 数据库 | SQLite（默认）或 MySQL，可先测试连接 |
| 3. 管理员 | 管理员用户名和密码（bcrypt）；向导调用会先创建管理员并登录，再进入主题步骤 |
| 4. 主题 | 已有可用主题（如 Docker/安装脚本/完整包预置）时自动完成并跳过；否则一键安装官方主题 Mote Folio，或上传本地 `.zip` 主题包（30MB 上限，支持离线）。也可以显式选择暂时跳过 |

初始化入口固定为 `/setup`，不受 `MOTE_ADMIN_PATH` 影响；向导流程只有在管理员创建后调用 `POST /api/setup/complete` 才真正完成初始化，`/setup` 随即返回 404（旧版客户端调用 `/api/setup/admin` 时省略 `defer_completion` 仍会自动完成初始化以保持兼容）。刷新 `/setup` 会继续停留在主题步骤；如果登录会话已丢失，使用第 3 步创建的管理员账号登录后再回到 `/setup` 即可继续。管理员创建后的主题安装与完成初始化接口都要求管理员会话（浏览器 Cookie）并通过同源/CSRF 校验。登录页不再显示初始化链接。设置 `MOTE_SETUP_TOKEN` 可以要求额外的初始化令牌。

主题步骤安装成功会自动启用并跳转公开首页 `/`。如果选择“暂时跳过”，向导会明确提示公开页面在安装主题前返回 503，完成后跳转到后台主题管理页（默认 `/admin/#/themes`），可继续一键安装官方主题或上传主题包。

默认后台入口是 `/admin/`。建议初始化完成后尽快在 **设置 → 安全设置** 中开启两步验证或添加通行密钥。

## 管理员入口

管理员入口可以在 **后台 → 设置 → 安全设置 → 管理员入口** 修改：

1. 点击「修改入口」。
2. 输入新的路径，例如 `/control-panel`。
3. 输入当前密码；如果已开启两步验证，再输入 TOTP 动态码或恢复码。
4. 保存后当前入口立即失效，使用新入口重新打开后台。

规则与行为：

- 允许字母、数字、点、下划线、波浪线和连字符；可包含路径层级；长度不超过 128。
- 拒绝空路径、根路径、查询参数、fragment、协议/域名、反斜杠、`..`、编码分隔符、控制字符和非 ASCII 字符。
- 保留路径（以及它们的子路径）不能使用，例如 `/api`、`/post`、`/posts`、`/login`、`/settings`、`/assets`、`/uploads`、`/sitemap.xml`。
- 旧入口由后端在最外层直接返回 **HTTP 401**，不会返回 301/302、不会返回后台 HTML 或 API 数据，也不会泄露新入口。
- 新入口在服务重启后依然有效；旧入口列表保存在 `data/config.json` 的 `retired_admin_paths` 中。
- 管理 API 仍固定在 `/api/admin/*`，继续执行独立的会话、CSRF、权限和速率限制检查。
- 如果使用 `MOTE_ADMIN_PATH` 环境变量，后台 UI 会显示为不可修改；需要先移除环境变量再使用页面修改。

## 模块与主题

### 模块管理

内置模块默认开启，可在 **后台 → 系统 → 模块管理** 随时切换：

| 模块 ID | 功能 | 关闭后的行为 |
| --- | --- | --- |
| `links` | 友链展示与申请 | 隐藏前台和后台入口，页面及 API 返回 404 |
| `probe` | 探针数据与前台检测页的服务器状态区 | 隐藏探针数据与对应页面区域；探针 API 返回 404 |
| `monitor` | HTTP 站点监测 | 隐藏站点监测区，停止后台调度器并取消在途检测，API 返回 404；探针仍开启时前台检测页继续可用 |
| `stats` | 数据统计看板 | 隐藏统计入口，统计与 Umami 代理 API 返回 404 |

模块状态保存在数据库中，不依赖修改配置文件。关闭模块不会删除已有数据；重新开启后原数据继续可用。

### 主题目录与规范

Mote 后端不再内置前台页面，所有主题都是主题目录中的独立文件夹。官方默认主题 **Mote Folio** 在单独仓库 [usxs/mote-theme-folio](https://github.com/usxs/mote-theme-folio) 维护与发版；每次发布或构建镜像时解析一次最新稳定主题，本次 Release / 镜像的全部产物（裸二进制注入的 `ThemeVersion`、完整包、`folio.zip`、安装脚本与 Docker 种子包）固定使用同一主题版本并预置到主题目录，后端与主题仍可分别升级。主题按以下顺序查找：

1. 环境变量 `MOTE_THEMES_DIR` 指定的目录；
2. 程序同级的 `themes/`（存在或可创建时）；
3. 数据目录下的 `themes/`（Docker 或程序目录只读时的回退）。

服务启动时（包括进入初始化向导之前）会自动播种主题：按 `MOTE_THEMES_SEED_DIR`（`os.PathListSeparator` 分隔多个目录；设置后覆盖默认来源）→ 程序同级 `themes-seed/` → 程序同级 `themes/`（仅当它不是当前解析出的主题目录）的顺序查找来源。每个来源目录下应包含一个或多个主题目录（如 `folio/`）；只复制合法主题目录，目标中已存在的主题不会被覆盖，来源不存在、不可写或复制失败只记日志，不阻塞启动。

每个主题一个目录，目录名就是主题 ID：

```text
themes/
└── paper/
    ├── theme.json
    ├── index.html
    ├── hero.html        # 可选：首页 Hero 模板
    ├── error.html       # 可选：独立错误页
    ├── preview.png
    └── assets/
        ├── theme.js
        └── style.css
```

`theme.json` 示例：

```json
{
  "id": "paper",
  "name": "Paper",
  "version": "1.0.0",
  "author": "your-name",
  "description": "一个米色纸张质感的极简主题",
  "preview": "preview.png",
  "repository": "usxs/mote-theme-folio",
  "release_asset": "folio.zip"
}
```

规则：

- `id` 必须与目录名一致，只能包含小写字母、数字、点、下划线和短横线。
- 根目录必须包含 `theme.json` 和 `index.html`；`name` 为空时显示 ID，`version` 为空时视为 `1.0.0`。
- 公开站点是服务端渲染的 MPA：主题是 HTML/CSS/JS 外壳，Mote 把完整页面 HTML 注入 `<main id="main">`。
- `index.html` 必须包含 `<main id="main">` 和 `<!--seo:start-->...<!--seo:end-->`；标题、description、canonical、OG 和正文都由服务端生成。
- 主题 JS 只做主题切换、菜单、评论、灯箱等增强；不要 fetch 页面数据、替换 `#main` 或用 JS 设置 title/meta。
- 可选 `error.html` 用于 401/404/500/503 等错误页；Mote 返回真实状态码和 `X-Robots-Tag: noindex`。
- 可选 `hero` 声明首页 Hero 模板与开关设置项；后端按通用占位符渲染，没有该声明或关闭开关时不输出 Hero。
- `/assets/config.js` 由后端按当前站点动态生成；主题可以引入它读取站点名称、版本和超时配置。
- 主题静态资源使用 `no-cache`，切换主题或更新文件后刷新即可生效。
- 当前启用主题按 `active_theme` 设置解析；未设置、主题缺失或损坏时，优先回退到 `folio`，否则回退到按 ID 排序的首个可用主题，且不会改写已保存的选择。没有任何可用主题时，公开页面返回 503 并提示到后台安装或启用主题；后台仍可正常操作。

完整的主题开发指南（目录规范、`theme.json`、设置 schema、Hero、SSR/SEO 注入、错误页契约和公开 API）：[docs/theme-development.md](docs/theme-development.md)。

在 **后台 → 系统 → 主题管理** 中可以查看、激活、上传 `.zip` 安装或更新主题、删除未启用主题；没有任何可用主题时页面会显示醒目的“安装官方主题 Mote Folio”按钮，从固定官方源下载并自动启用。公开页面在无可用主题时返回 503，文案会按站点语言提示登录管理后台 → 系统 → 主题管理安装官方主题或上传主题包，且不会暴露自定义管理员路径。上传包可以是主题根目录，或只包含一个主题目录的外层目录；同 ID 的包会原子替换现有主题（包括当前启用主题），`theme.<id>.*` 中的设置不会丢失。安装会校验 Zip Slip 路径穿越、绝对路径、符号链接、文件数量和解压体积；默认限制为压缩包 30MB、单文件 10MB、解压总量 80MB、最多 1000 个文件。声明了 `repository`（GitHub `owner/repo`）的主题会在进入主题管理时自动检查最新正式 Release（缓存 6 小时，失败 10 分钟，无正式 Release 1 小时），有新版本时只在对应主题卡片提示，由管理员确认后读取最新 Release 中由 `release_asset`（默认 `<id>.zip`）指定的资产并替换主题目录、保留设置；也可点击“检查更新”强制刷新。没有声明仓库、检查失败或暂不升级时可手动上传 zip。当前启用的主题不能直接删除（需先启用其他主题），站点必须至少保留一个启用主题。

### 主题设置

主题可以在 `theme.json` 的 `settings` 中声明自己的设置表单，后台 **系统 → 主题管理** 会按当前主题自动渲染，无需为每个主题编写后台代码：

```json
{
  "id": "paper",
  "name": "Paper",
  "version": "1.0.0",
  "settings": [
    {
      "key": "home",
      "label": "首页",
      "description": "首页封面与文章列表。",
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
        }
      ]
    }
  ]
}
```

支持的字段类型：

| 类型 | 说明 |
| --- | --- |
| `text` / `textarea` | 单行 / 多行文本，支持 `max_length`、`placeholder`、`help`；多行默认上限 5000 字符 |
| `number` | 数字，支持 `min`、`max`、`integer` 和 `unit` |
| `boolean` | 开关 |
| `select` | 下拉选择，使用 `options: [{"value":"...","label":"..."}]` |
| `url` | `http(s)` 地址或站内 `/` 路径 |
| `color` | `#RGB` 或 `#RRGGBB` 十六进制颜色 |

- 每个主题最多 20 个分组、160 个字段；字段 `key` 只能使用小写字母、数字和下划线，且以字母开头。
分组和字段的 `label` 会直接显示在后台。
- 主题设置的值保存在设置表的 `theme.<theme-id>.<field-key>`，由后端按 schema 校验；主题升级后失效的旧值会回退到字段默认值。
- `GET /api/v1/theme` 返回当前主题信息和带值的设置分组，主题前端可在启动时读取并缓存到本地。
- `GET/PUT /api/admin/theme-settings` 供后台读写；PUT 请求体为 `{"theme_id":"...","values":{...}}`，只能保存当前激活主题，切换后提交旧主题会返回 409。没有任何可用主题时返回 `404 theme_not_found`。
- 站点级设置不归主题所有：每页文章数、默认封面、页脚版权与备案信息等在后台 **设置 → 系统设置** 中维护，保存在 `site.*`。官方主题的 Hero 开关保存在 `theme.folio.hero_enabled`；旧站点未保存该值时沿用原 `site.hero_enabled`。

## 通知模板与双语界面

### 通知模板

后台 **设置 → 通知设置 → 通知模板** 管理以下场景：

| 场景 | 收件人 | 触发条件 |
| --- | --- | --- |
| `link_approved` | 友链站长 | 后台将友链审核状态改为「已通过」且该友链填写了邮箱 |
| `link_rejected` | 友链站长 | 后台将友链审核状态改为「已拒绝」，可附带拒绝原因 |
| `comment_new` | 站长邮箱 | 收到新评论 |
| `comment_approved` | 评论作者 | 评论通过审核 |
| `comment_reply` | 被回复者 | 收到回复 |

每个场景分别保存邮件主题、HTML 正文、Bark 标题/正文/分组/图标/铃声。编辑器支持 `{{site_name}}`、`{{link_name}}`、`{{link_url}}`、`{{reason}}`、`{{comment_content}}`、`{{post_title}}` 等占位变量，右侧使用模拟数据实时渲染邮件与 Bark 预览，并列出当前模板支持的变量。模板保存在数据库中，系统首次启动时自动写入默认模板；可随时恢复默认。实际发信时统一读取数据库中的模板。

默认邮件使用表格和容器布局、内联 CSS、站点 Logo/名称、状态标识、信息卡片与页脚链接，兼容 Gmail、Apple Mail、QQ 邮箱和 Outlook。SMTP 与 Bark 发送均在后台异步执行，失败只记录日志，不阻塞审核接口。

### 界面语言

- 后台 **设置 → 基本设置 → 首选语言** 支持简体中文和 English，保存后立即生效，无需刷新或重启。
- 公开页面与后台共享站点语言；切换语言会同步更新 `<html lang>`、导航、按钮、提示、邮件模板编辑器界面和版本与更新面板。
- 英文语言包内嵌在后端二进制中，由 `/api/v1/i18n/en` 提供并带长缓存；文章、页面、评论、友链等用户内容不会被机器翻译。
- 初始化向导会自动检测语言：优先读取浏览器 `Accept-Language`，无匹配时回退到服务端 `LANG`、`LC_ALL` 或 `LC_MESSAGES`。中文环境默认中文，其他环境默认英文；向导顶部仍可手动切换。

## 版本与更新

- **最新正式版**：[Releases](https://github.com/usxs/mote/releases)
- **更新日志**：[CHANGELOG](CHANGELOG.md)

后台的「版本与更新」面板会显示：

- 当前运行版本及其渠道（正式版 / 预发布版 / 开发版）；
- GitHub 最新正式 Release 的版本号和发布时间；
- 发现更新时的 Release 说明（Markdown 渲染，原始 HTML 已转义、危险链接会被移除）与 GitHub 入口；
- 手动「检查更新」按钮；
- 检查失败、暂无正式 Release、当前版本领先等状态。

版本判断使用语义化版本的核心版本比较。像 `0.4.6-29-gf9b962b` 这样的开发构建不会再被当成低于 `0.4.6` 的预发布版。GitHub API 请求失败、超时、限流、返回草稿/预发布版本或无效 tag 时，只会显示检查失败或对应状态，不会提示发现新版本。

更新检查只读，不会自动下载、覆盖配置或修改数据。升级前请先备份数据目录（`MOTE_DATA_DIR`）与主题目录（`MOTE_THEMES_DIR` 或程序同级 `themes/`）；升级时替换二进制/镜像，数据库会在启动时自动迁移到 v17。

## 数据、备份与恢复

默认目录结构：

```text
data/
├── config.json     # 初始化状态、数据库、管理员入口与退役入口
├── mote.db         # SQLite（MySQL 模式下不存在）
├── uploads/        # 媒体文件（所有分组平铺保存），映射到 /media/<文件名>
└── themes/         # 主题回退目录（未使用 MOTE_THEMES_DIR 或程序同级目录时）
```

主题目录不一定在数据目录内：如果使用了 `MOTE_THEMES_DIR` 或程序同级的 `themes/`，请把主题目录一起纳入备份。模块开关、当前激活主题和主题设置保存在数据库中。

后台 **设置 → 系统 → 备份与恢复** 可以直接下载完整备份（`manifest.json`、当前数据库快照和 `uploads/`），也可以上传备份包，重启服务后自动恢复。恢复包不包含 `config.json`、主题目录和二进制，因此不会覆盖监听地址、数据库连接和管理员入口；数据库驱动需与当前实例一致。应用恢复前的数据会保留在数据目录的 `.pre-restore-*` 文件夹中。

同一页面的 **自动备份** 卡片可以按计划自动生成同样的本地备份，并可选上传到 WebDAV 或 S3 兼容存储：

- **计划**：支持按间隔小时（1–168）、每天定时或每周定时，按站点时区执行；也可以保存后手动点击「立即备份」。
- **保留份数**：默认保留最近 7 份，可设置 0–100；超过份数时自动清理本地与远程备份，设为 0 表示不自动清理。
- **远程存储**：支持 WebDAV（远程目录默认 `/mote-backups`）和 S3 兼容存储（前缀默认 `mote-backups/`）；支持测试连接与保存后自动上传。修改配置时密码/密钥留空会保留原值，不会在页面回显。
- **失败通知**：可选在备份或上传最终失败时通过已启用的邮件 / Bark 通知，通知内容不包含密码等密钥。
- **本地备份列表**：可查看、下载或删除本地备份；远程备份不会在列表中显示，需要恢复时请先从远程存储下载压缩包，再用「上传备份并恢复」。远程备份包未加密，建议使用 HTTPS 并确认存储服务可信。

也可以手动备份：

1. 停止 Mote，或对 SQLite 使用 `sqlite3 mote.db ".backup 'mote-backup.db'"`。
2. 复制整个 `data/` 目录（包括 `config.json`、数据库、上传文件和可能存在的 `themes/`）。
3. 复制 `MOTE_THEMES_DIR` 或程序同级的 `themes/`（如果使用）。
4. Docker 用户备份 `mote-data` 卷以及单独挂载的主题目录。

恢复：停止服务，将备份目录放回 `MOTE_DATA_DIR`，重新启动即可。数据库结构会在启动时自动迁移到 v17；从旧版本升级前请先完整备份数据目录与主题目录。

## 部署

### Cloudflare Tunnel + 单域名

1. 在小主机上运行 Mote，监听 `127.0.0.1:8787`。
2. 使用 Cloudflare Tunnel 将 `8787` 暴露为你的域名。
3. 打开站点完成初始化。页面、后台、API、媒体和 RSS 全部由同一个 Go 进程提供，不需要 Cloudflare Pages，也不需要额外 CORS 配置。

### Nginx 反向代理

将站点根路径 `/` 交给 Mote，保留 `Host`、`X-Forwarded-For` 和 `X-Forwarded-Proto` 头，并把 Nginx 地址加入 `MOTE_TRUSTED_PROXIES`（如 `127.0.0.1/32`）。具体示例见 [部署文档](docs/deployment.md)。

## 发布流程（维护者）

正式版本只通过 Git tag 发布，普通 commit 不会触发 Release：

1. 同步更新 `CHANGELOG.md` 与 `CHANGELOG.en.md`，两边都必须存在对应的 `## [x.y.z]` 小节；缺少任一中英文小节时发布工作流会直接失败。
2. 运行 `go test ./...` 和 `go vet ./...`。
3. 创建并推送 tag：

   ```bash
   git tag -a vX.Y.Z -m "Mote vX.Y.Z"
   git push origin vX.Y.Z
   ```

4. GitHub Actions 的 `release` 工作流会：
   - 拒绝非 `vMAJOR.MINOR.PATCH` 的 tag；
   - 要求中英文 CHANGELOG 中都存在对应小节；
   - 运行 `go vet` 和完整测试；
   - 构建 Linux/macOS/Windows 二进制，并生成 5 个平台的完整包 `mote-<version>-<os>-<arch>-bundle.tar.gz`（Windows 为 `.zip`，内含二进制、`themes/folio/` 与 `README.txt`）；
   - 先解析并校验一次最新稳定官方主题（记录版本与 sha256），本次 Release 全程固定使用；把该 `folio.zip`、5 个裸二进制（注入 `ThemeVersion`）与 5 个完整包一并上传为 Release 资产，Release Notes 标注官方主题版本；
   - 构建并推送 `linux/amd64`、`linux/arm64` 的 `ghcr.io/usxs/mote` 镜像（镜像内预置同一固定版本官方主题）；
   - 用中英文 CHANGELOG 生成对照版 Release Notes 并创建 GitHub Release；Release Notes 自动附带对应版本的 `docker pull` 命令。`main` 分支和手动触发的镜像构建仍由 `docker-publish` 工作流负责。

测试、构建或说明缺失时不会发布。发布前请确认 tag 指向正确的 `main` 提交。

## 开发与测试

```bash
go test ./...       # 单元与端到端测试（含 internal/arch 分层依赖测试）
go test -race ./... # 竞态检测
go vet ./...
make build          # ./bin/mote
make docker         # 构建镜像
```

前端与后台没有 Node 构建步骤。后台代码在 `internal/adminui/static/`，修改后重新编译；站点外观由主题仓库或 `themes/` 中的独立主题提供，使用 `scripts/fetch-theme.sh` 可拉取官方主题到本地主题目录，在后台热切换后无需重新编译后端。新增 Go 代码后请运行 `go test ./...` 与 `go test -race ./...`；修改原生 JS 可用 `node --check` 做语法检查。

## 项目结构

```text
cmd/mote/               唯一 composition root：入口、启动参数与依赖组装
internal/config/        配置读写、初始化状态、管理员入口校验
internal/store/         SQLite/MySQL 数据层、迁移与 CRUD
internal/server/        HTTP 组合根：路由、中间件、setup、公开/管理 API
internal/server/*/      领域子包：httpx、sitecfg、redirects、probe、webhooks、monitor、media、modules、notifications、links、captcha、comments、indexnow、authn、newsletter、analytics、feed、favicon、themes、portability
internal/lifecycle/     后台 worker 生命周期管理（独立启停与优雅退出）
internal/model/         纯展示模型
internal/backup/        备份包格式与恢复
internal/autobackup/    自动备份调度
internal/safehttp/      出站 HTTP SSRF 防护
internal/theme/         主题发现、Zip 安装/更新校验与安全路径检查
internal/notify/        SMTP、Bark 与通知模板渲染
internal/i18n/          内嵌英文语言包与语言环境检测
internal/adminui/       内嵌管理后台（零构建）
internal/markdown/      Markdown 渲染
internal/update/        GitHub Release 更新检查
internal/arch/          可执行的架构分层依赖测试
themes/                 主题目录（运行时读取，不参与编译；官方主题由脚本/镜像预置）
api/openapi.yaml        OpenAPI 3.1 契约
docs/                   文档与演示截图
scripts/                部署、发布与 Release Notes 工具
```

## API 与 AI

- `GET /api/v1/openapi.yaml`：完整接口定义。
- `GET /api/v1/ai-prompt` / `.md`：可直接交给 AI 的前端实现提示词，包含页面与接口约定。
- 管理端使用 `/api/admin/*`，认证使用 `/api/auth/*`；统一 `{ok,data,meta}` 信封和稳定错误码。
- 公开页面由服务端渲染，API 主要用于评论、搜索建议和外部客户端，不参与首屏正文。
- 主题不再内嵌在二进制中。官方主题源码在 [usxs/mote-theme-folio](https://github.com/usxs/mote-theme-folio) 单独维护；也可在 `themes/` 中放置或上传自定义主题，热切换与更新均无需重新编译后端。

## 贡献与问题反馈

- 提交 Issue：<https://github.com/usxs/mote/issues>
- 提交 Pull Request 前请先运行 `go vet ./...` 和 `go test ./...`，并保持改动聚焦。
- 安全问题请不要公开提交可利用细节，请按 [SECURITY.md](SECURITY.md) 通过 GitHub 私密漏洞报告提交。

## 许可证

[MITNC-1.0](LICENSE) © 2026 usxs
