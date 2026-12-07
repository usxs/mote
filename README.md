# Mote

> 一个可以认真写博客、随手发瞬间、顺手收藏链接的轻量自托管站点。

Mote 是一个 **单二进制、零构建前端、开箱即用** 的内容系统。后端使用 Go，默认 SQLite（可选 MySQL），在服务端渲染 Markdown；管理后台和公开前端都是原生 HTML/CSS/JS，由同一个进程、同一个域名直接提供。

它适合想要长期写作、又不想维护一套复杂前端工具链的人：下载一个文件，或者启动一个容器，完成网页向导，就可以开始写。

[English README](README.en.md) · [文档](docs/) · [API 契约](api/openapi.yaml) · [Releases](https://github.com/usxs/mote/releases)

---

## 特性

### 写作与内容管理

- **文章、页面、瞬间、分类、标签、媒体、评论、导航** 都在浏览器里管理。
- Markdown 编辑器支持 **写作 / 预览 / 对照** 三种视图、格式工具栏、快捷键、拖拽/粘贴上传图片。
- 文章支持草稿、置顶、隐藏、定时发布时间、摘要、封面、标签和整篇加密。
- 媒体上传自动生成 320 / 640 / 1280 / 2560 宽 WebP 响应式变体，原图不长期保留。
- 评论支持审核、回复、IP 黑名单，以及 SMTP / Bark 通知。
- SQLite FTS5 + trigram 索引，中文可按子串搜索；短词和 MySQL 自动回退 `LIKE`。

### 阅读与站点体验

- **首次访问的 Hero**：只在第一次访问网站时展示一次，之后刷新、返回首页、点击 Logo 或关闭浏览器重开都不会再次播放。状态保存在浏览器 localStorage，不会造成首页列表闪烁。
- 响应式首页、文章详情、分类/标签、归档、搜索、瞬间时间线、独立页面和书签导航。
- 服务端输出每页独立的 title、description、canonical、Open Graph、Twitter Card 和 Article/Breadcrumb JSON-LD。
- 自动生成分页 sitemap、RSS 和 robots.txt；后台可配置搜索引擎验证与索引开关。
- 支持减少动态效果（`prefers-reduced-motion`），Hero 会以静态版本呈现。

### 安全与运维

- 单域名同源部署：页面、后台、API、媒体和 RSS 不需要 CORS 或第二个域名。
- bcrypt 密码、CSRF 校验、登录限流、会话管理、两步验证（TOTP）、恢复码和 WebAuthn 通行密钥。
- API Key 支持只读/读写作用域，适合脚本和外部工具。
- **管理员入口可自定义**：默认 `/admin`，可在 **设置 → 安全设置 → 管理员入口** 修改。修改需要当前密码，启用 2FA 时还需要动态码或恢复码；旧入口立即返回 HTTP 401，不重定向、不泄露新地址。
- 版本检查只认 GitHub **正式 Release**，区分正式版、预发布版和开发版，不会把 git commit 或开发构建误判成新版本。

## 页面展示

> 以下截图来自独立的本地演示站 **Mote Demo**，使用虚构的文章、分类、账号和本地数据目录；不包含任何生产环境数据、域名、账号或密钥。演示站使用与当前仓库相同的 UI。

![Mote 首次访问 Hero](docs/screenshots/home-hero.png)

| 正常首页 | 文章详情 |
| --- | --- |
| ![首页文章列表](docs/screenshots/home.png) | ![文章详情](docs/screenshots/post.png) |

| 后台仪表盘 | 文章编辑 |
| --- | --- |
| ![后台仪表盘](docs/screenshots/admin-dashboard.png) | ![文章编辑](docs/screenshots/admin-editor.png) |

| 系统设置与版本面板 | 安全设置与管理员入口 |
| --- | --- |
| ![系统设置](docs/screenshots/admin-settings.png) | ![安全设置](docs/screenshots/admin-security.png) |

| 移动端 Hero | 移动端首页 | 移动端文章 |
| --- | --- | --- |
| ![移动端 Hero](docs/screenshots/mobile-home-hero.png) | ![移动端首页](docs/screenshots/mobile-home.png) | ![移动端文章](docs/screenshots/mobile-post.png) |

## 技术栈

| 层 | 实现 |
| --- | --- |
| 后端 | Go 1.27+，标准库 `net/http`，单二进制 |
| 数据库 | SQLite（`modernc.org/sqlite`，默认，CGO-free）或 MySQL |
| 前端 | 原生 HTML / CSS / JavaScript，无框架、无构建步骤、无 CDN |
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

打开 <http://localhost:8787/>，首次访问会进入初始化向导。

也可以使用仓库内的 Compose 配置：

```bash
docker compose up -d
```

### 下载二进制

从 [GitHub Releases](https://github.com/usxs/mote/releases) 下载对应平台的文件：

```bash
chmod +x mote-linux-amd64
MOTE_DATA_DIR=./data ./mote-linux-amd64
```

Windows 使用对应的 `.exe` 文件。默认监听 `:8787`。

### 从源码构建

```bash
CGO_ENABLED=0 go build -trimpath -o mote ./cmd/mote
MOTE_DATA_DIR=./data ./mote
```

或者：

```bash
make build        # 输出 ./bin/mote，版本号来自 git describe
make run          # 开发模式运行，数据写入 ./data
```

环境要求：Go 1.27+。前端和后台均为原生静态资源，不需要 Node.js、npm 或打包工具。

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
| `TZ` | 系统时区 | 站点时区，影响发布时间和瞬间日期分组 |

也可以使用命令行参数 `-data-dir` 和 `-listen`，或直接编辑 `data/config.json`。配置写入采用临时文件 + rename，权限为 `0600`。

## 初始化流程

| 步骤 | 内容 |
| --- | --- |
| 1. 站点 | 网站名称、Logo；站点域名默认使用当前访问地址 |
| 2. 数据库 | SQLite（默认）或 MySQL，可先测试连接 |
| 3. 管理员 | 管理员用户名和密码（bcrypt）；完成后直接进入后台 |

初始化完成后向导自动锁定。设置 `MOTE_SETUP_TOKEN` 可以要求额外的初始化令牌。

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

## 版本与更新

- **当前正式版**：[v0.4.10](https://github.com/usxs/mote/releases/tag/v0.4.10)（2026-12-07）。
- **发布说明**：见 [CHANGELOG](CHANGELOG.md) 的 `0.4.10` 小节。
- **Releases**：<https://github.com/usxs/mote/releases>
- **更新日志**：[CHANGELOG.md](CHANGELOG.md)

后台的「版本与更新」面板会显示：

- 当前运行版本及其渠道（正式版 / 预发布版 / 开发版）；
- GitHub 最新正式 Release 的版本号和发布时间；
- 发现更新时的 Release 说明与 GitHub 入口；
- 手动「检查更新」按钮；
- 检查失败、暂无正式 Release、当前版本领先等状态。

版本判断使用语义化版本的核心版本比较。像 `0.4.6-29-gf9b962b` 这样的开发构建不会再被当成低于 `0.4.6` 的预发布版。GitHub API 请求失败、超时、限流、返回草稿/预发布版本或无效 tag 时，只会显示检查失败或对应状态，不会提示发现新版本。

更新检查只读，不会自动下载、覆盖配置或修改数据。升级时请自行替换二进制/镜像，并保留整个数据目录。

## 数据、备份与恢复

默认目录结构：

```text
data/
├── config.json     # 初始化状态、数据库、管理员入口与退役入口
├── mote.db         # SQLite（MySQL 模式下不存在）
└── uploads/        # 媒体文件，映射到 /media/
```

备份：

1. 停止 Mote，或对 SQLite 使用 `sqlite3 mote.db ".backup 'mote-backup.db'"`。
2. 复制整个 `data/` 目录（包括 `config.json`、数据库和上传文件）。
3. Docker 用户备份 `mote-data` 卷。

恢复：停止服务，将备份目录放回 `MOTE_DATA_DIR`，重新启动即可。数据库结构迁移会在启动时自动执行；从旧版本升级前仍建议先做完整备份。

## 部署

### Cloudflare Tunnel + 单域名

1. 在小主机上运行 Mote，监听 `127.0.0.1:8787`。
2. 使用 Cloudflare Tunnel 将 `8787` 暴露为你的域名。
3. 打开站点完成初始化。页面、后台、API、媒体和 RSS 全部由同一个 Go 进程提供，不需要 Cloudflare Pages，也不需要额外 CORS 配置。

### Nginx 反向代理

将站点根路径 `/` 交给 Mote，保留 `Host`、`X-Forwarded-For` 和 `X-Forwarded-Proto` 头。具体示例见 [部署文档](docs/deployment.md)。

## 发布流程（维护者）

正式版本只通过 Git tag 发布，普通 commit 不会触发 Release：

1. 更新 `CHANGELOG.md`，确保存在 `## [x.y.z]` 小节，并更新需要发布的版本信息。
2. 运行 `go test ./...` 和 `go vet ./...`。
3. 创建并推送 tag：

   ```bash
   git tag -a v0.4.10 -m "Mote v0.4.10"
   git push origin v0.4.10
   ```

4. GitHub Actions 的 `release` 工作流会：
   - 拒绝非 `vMAJOR.MINOR.PATCH` 的 tag；
   - 要求 CHANGELOG 中存在对应小节；
   - 运行 `go vet` 和完整测试；
   - 构建 Linux/macOS/Windows 二进制；
   - 用 CHANGELOG 内容创建 GitHub Release；
   - 构建并推送 `ghcr.io/usxs/mote` 镜像。

测试、构建或说明缺失时不会发布。发布前请确认 tag 指向正确的 `main` 提交。

## 开发与测试

```bash
go test ./...       # 单元与端到端测试
go vet ./...
make build          # ./bin/mote
make docker         # 构建镜像
```

前端与后台没有 Node 构建步骤。修改 `frontend/` 或 `internal/adminui/static/` 后重新编译即可。

## 项目结构

```text
cmd/mote/               入口与启动参数
internal/config/        配置读写、初始化状态、管理员入口校验
internal/store/         SQLite/MySQL 数据层、迁移与 CRUD
internal/server/        HTTP API、会话、上传、RSS、向导、版本与入口路由
internal/notify/        SMTP 与 Bark 通知
internal/adminui/       内嵌管理后台（零构建）
internal/markdown/      Markdown 渲染
internal/update/        GitHub Release 更新检查
frontend/               官方公开前端模板（零构建，后端嵌入托管）
api/openapi.yaml        OpenAPI 3.1 契约
docs/                   文档与演示截图
scripts/                部署、发布、快照与 Release Notes 工具
```

## API 与 AI

- `GET /api/v1/openapi.yaml`：完整接口定义。
- `GET /api/v1/ai-prompt` / `.md`：可直接交给 AI 的前端实现提示词，包含页面与接口约定。
- 管理端使用 `/api/admin/*`，认证使用 `/api/auth/*`；统一 `{ok,data,meta}` 信封和稳定错误码。
- 你可以保留官方前端，也可以替换 `frontend/` 后重新构建二进制；后端接口不需要修改。

## 贡献与问题反馈

- 提交 Issue：<https://github.com/usxs/mote/issues>
- 提交 Pull Request 前请先运行 `go vet ./...` 和 `go test ./...`，并保持改动聚焦。
- 安全问题请不要公开提交可利用细节，先通过仓库维护者私下联系。

## 许可证

[MIT](LICENSE) © 2026 usxs
