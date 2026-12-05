# Mote

> 一个可以认真写博客、随手发瞬间、顺手收工具的轻量自托管站点。

Mote 是一个 **单二进制、零外部依赖** 的内容系统：后端用 Go 写成，默认 SQLite（可选 MySQL），服务端渲染 Markdown，内置管理后台与初始化向导；前端是纯静态模板，既可由后端直接托管，也能一键部署到 Cloudflare Pages。

**Mote 同时是「人可读」和「AI 可读」的**：开放的 `/api/v1` 接口、OpenAPI 描述、给 AI 的前端生成提示词，都随仓库公开。

[English README](README.en.md) · [部署文档](https://github.com/usxs/mote/tree/main/docs) · [API 契约](api/openapi.yaml)

---

## 特性

- **两种部署形态**：单个二进制 / 官方 Docker 镜像；前端可同域托管，也可前后端分离。
- **首次打开就是向导**：网站信息 → 数据库（SQLite/MySQL）→ 管理员 → 下载前端部署包，全程网页完成。
- **浏览器里写一切**：文章、页面、瞬间、分类、标签、媒体库、评论审核、导航配置都有管理界面。
- **轻量全文搜索**：SQLite FTS5 + trigram 索引，中文可按子串搜索；短词与 MySQL 自动回退 `LIKE`，无需外部搜索引擎。
- **评论通知**：新评论通过 SMTP 邮件和 Bark 推送给站长；审核通过、收到回复时邮件通知评论者。
- **搜索友好**：服务端输出每页独立 title / description / canonical、Open Graph、Twitter Card 与 Article/Breadcrumb JSON-LD；自动生成可分页的 sitemap 和 robots.txt，后台可配 Google / Bing 验证与索引开关。
- **顺手的编辑体验**：文章与瞬间都支持点击、拖拽、粘贴上传图片，自动插入 Markdown 或图片列表；后台按钮统一为加载 / 成功 / 失败三态，成功对勾不会一直旋转。
- **首页 Hero 与时间线**：直接访问或刷新首页显示 Hero，站内点「首页」/ Logo 回到文章列表；瞬间按站点时区合并同日日期，只在当天最晚一条显示日期。
- **自托管媒体**：上传图片自动生成 320 / 640 / 1280 / 2560 宽 WebP 响应式变体并丢弃原图，列表使用缩略图。
- **私密与加密**：文章可从前端隐藏，或整篇用访问口令加密；口令不落盘，正文只在解锁请求中由服务端解密。
- **导航式书签**：分组可折叠；图标三级回退——自定义 URL → 站点 `favicon.ico` → 名称首字。
- **开放 API**：`/api/v1` 公开只读、`/api/admin` 管理、`/api/auth` 会话与 API Key；附 OpenAPI 3.1。
- **为 AI 准备的前端提示词**：`/api/v1/ai-prompt.md` 让任意 AI 按同一份接口契约生成你自己的前端。
- **更新提醒**：内置检查 `usxs/mote` 的 Release，只在真的落后时提醒。
- **轻**：CGO 关闭、前端零构建、无框架、无 CDN、无外部运行时。

## 截图

| 首页 Hero | 文章列表 |
| --- | --- |
| ![首页 Hero](docs/screenshots/home.png) | ![文章列表](docs/screenshots/posts.png) |

| 文章详情 | 瞬间时间线 |
| --- | --- |
| ![文章详情](docs/screenshots/post.png) | ![瞬间时间线](docs/screenshots/moments.png) |

| 管理后台 | 文章编辑 |
| --- | --- |
| ![管理后台](docs/screenshots/admin.png) | ![文章编辑](docs/screenshots/editor.png) |

| SEO 设置 | 移动端 |
| --- | --- |
| ![SEO 设置](docs/screenshots/seo.png) | ![移动端首页](docs/screenshots/mobile.png) |

> 截图来自实际运行的站点，首次运行的数据由你决定。

## 快速开始

### Docker（推荐）

```bash
docker run -d --name mote \
  -p 8787:8787 \
  -v mote-data:/data \
  -e TZ=Asia/Shanghai \
  ghcr.io/usxs/mote:latest
```

打开 `http://localhost:8787/`，第一次会自动跳转到初始化向导。

或者使用 Compose：

```bash
docker compose up -d
```

镜像尚未发布时，可以直接从源码构建：

```bash
docker build -t mote .
docker run -d --name mote -p 8787:8787 -v mote-data:/data mote
```

### 二进制

从 [Releases](https://github.com/usxs/mote/releases) 下载对应平台文件，或自行编译：

```bash
CGO_ENABLED=0 go build -o mote ./cmd/mote
MOTE_DATA_DIR=./data ./mote
```

Windows：`.\mote.exe`。默认监听 `:8787`，所有运行数据（SQLite、上传文件、配置）都在 `MOTE_DATA_DIR`。

## 部署到 Cloudflare（CFT + Pages）

最省事的组合：

1. 小主机运行 Mote，用 **Cloudflare Tunnel** 把 `8787` 暴露为 `api.example.com`（无需公网 IP、无需开端口）。
2. 在初始化向导里把「前端域名」填 `https://blog.example.com`，「后端域名」填 `https://api.example.com`。
3. 向导最后一步下载 `mote-frontend.zip`，在 Cloudflare Pages 里直接上传，或在 Dashboard 连接 Git 仓库。
4. 前端 `config.js` 已写入 `apiBase`，跨域由后端根据前端/后端域名自动放行。

也支持传统 **Nginx 反代 + Cloudflare**：把 `/` 交给 Mote，证书用 Cloudflare Origin 或 Let's Encrypt。详见 [部署指南](docs/deployment.md)。

本仓库还提供 `make publish` 一键发布：测试、推送 GitHub、更新 Docker 后端、刷新离线快照并上传 Cloudflare Pages。配置与安全说明见 [自动发布](docs/publish.md)。

## 初始化流程

| 步骤 | 内容 |
| --- | --- |
| 1. 站点 | 网站名、Logo、前端域名、后端域名 |
| 2. 数据库 | SQLite（默认）或 MySQL 连接信息，可先测试连接 |
| 3. 管理员 | 管理员账户与密码（bcrypt） |
| 4. 前端 | 下载 Cloudflare Pages 部署包，或使用内置前端 |

完成后默认 `/admin/` 即后台入口；可通过 `MOTE_ADMIN_PATH`（或 `data/config.json` 的 `admin_path`）改成自定义前缀，例如 `/ops-console`。后台会直接挂载在新路径下，旧 `/admin` 不会跳转到新地址。前后端分离部署时，后台始终在后端域名下（例如 `https://api.example.com/admin/`），不是 Pages 前端域名。设置向导在初始化后自动锁定；如需额外的保护，设置环境变量 `MOTE_SETUP_TOKEN`，向导会要求输入令牌。

## 数据与备份

默认目录结构：

```
data/
├── config.json     # 初始化状态、数据库配置
├── mote.db         # SQLite（MySQL 模式下不存在）
└── uploads/        # 媒体文件，映射到 /media/
```

备份 = 复制整个 `data/` 目录。SQLite 使用 WAL，请在停服或使用 `sqlite3 .backup` 时复制。Docker 用户直接备份 `mote-data` 卷。

## 项目结构

```
cmd/mote/               入口与启动参数
internal/config/        配置读写与初始化状态机
internal/store/         数据层（SQLite/MySQL，迁移与 CRUD）
internal/server/        HTTP API、会话、上传、RSS、向导
internal/notify/        SMTP 与 Bark 通知
internal/adminui/       内嵌管理后台（零构建）
internal/markdown/      Markdown 渲染
internal/update/        GitHub Release 更新检查
frontend/               官方公开前端模板（零构建，可部署到 Pages）
api/openapi.yaml        OpenAPI 3.1 契约
docs/                   MkDocs 文档站
```

## AI 友好

- `GET /api/v1/openapi.yaml`：完整接口定义。
- `GET /api/v1/ai-prompt` / `.md`：可直接粘贴给 AI 的前端实现提示词，包含所有页面与接口约定。
- 所有管理接口用统一的 `{ok,data,meta}` 信封；错误带稳定的 `code`。

用户可以用官方前端，也可以让 AI 按提示词生成自己的前端——后端不用改一行。

## 更新提醒

后台会定期请求 `https://api.github.com/repos/usxs/mote/releases/latest`，仅当远端版本高于当前版本时显示横幅。全程只读、不下载、不执行任何东西。可选 `MOTE_UPDATE_TOKEN` 提高 API 限额。

## 路线图

- [x] 初始化向导、SQLite/MySQL、Docker、Cloudflare Pages 前端包
- [x] 文章/页面/瞬间/分类/标签/评论/媒体/导航管理
- [x] 折叠导航与三级图标回退
- [x] OpenAPI、AI 提示词、更新检查
- [x] SQLite FTS5 全文搜索、评论 SMTP/Bark 通知、WebP 响应式媒体
- [x] 站点地图分页与 SEO（canonical、Open Graph、JSON-LD、robots）
- [ ] 主题模板市场

## 开发

```bash
go test ./...      # 单元与端到端测试
go vet ./...
make build         # 生成 ./bin/mote
make docker        # 构建镜像
```

需要 Go 1.27+。前端与后台均为原生 HTML/CSS/JS，不需要 Node 或打包步骤。

## 许可证

[MIT](LICENSE) © 2026 usxs
