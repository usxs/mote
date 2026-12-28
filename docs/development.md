# 开发

## 环境

- Go 1.27+
- 无需 Node、无需数据库服务（默认 SQLite）
- 可选：Docker（构建镜像）、MkDocs（文档站）

```bash
git clone https://github.com/usxs/mote.git
cd mote
go mod download
go test ./...
go run ./cmd/mote
```

默认数据目录 `./data`（已被 `.gitignore` 忽略），访问 `http://localhost:8787/`。

## 目录结构

```
cmd/mote/               composition root：flag、配置、store、server、优雅退出
internal/config/        config.json 读写、初始化阶段（内部零依赖）
internal/store/         持久化：schema、posts/nav/misc、SQLite/MySQL 差异
internal/server/        HTTP 组合根：路由、中间件、setup、auth、公开/管理 API
internal/server/httpx/  共享 HTTP 助手：响应封装、JSON 解码、参数解析、限流器
internal/server/sitecfg/ 站点配置纯类型与默认值/归一化/校验
internal/server/redirects/ 跳转规则管理与公共解析
internal/server/probe/  探针代理与管理配置
internal/server/webhooks/ Webhook 管理、签名投递与后台 worker
internal/server/monitor/ 可用性监控、日志与后台 worker
internal/server/media/  媒体上传、响应式变体、媒体分组
internal/server/modules/ 内置功能开关目录、默认值、持久化与后台切换
internal/server/notifications/ 通知配置、通知模板渲染与评论/友链通知投递
internal/server/links/  友链展示、申请、审核与管理
internal/server/captcha/ 图形验证码与 Turnstile 校验
internal/server/comments/ 评论/动态评论的公开提交、校验与管理审核
internal/server/indexnow/ IndexNow 密钥管理、URL 收集与提交队列
internal/server/authn/  令牌、限流器、挑战存储、TOTP/恢复码与二维码等认证原语
internal/server/newsletter/ 邮件订阅确认、退订、群发活动与投递队列
internal/server/analytics/ Umami 统计代理、缓存与 Uptime Kuma 可用率
internal/server/feed/  RSS/Atom 订阅源生成
internal/server/favicon/ 站点 Favicon 解析、抓取、裁剪与缓存
internal/server/themes/  主题发现/启用/安装/预览/设置与主题配置
internal/server/portability/ 内容导出/导入（Mote 归档、WXR、媒体打包与恢复）
internal/lifecycle/     通用后台 worker 生命周期管理（纯 Go，无内部依赖）
internal/model/         纯领域展示模型（无持久化/传输依赖）
internal/backup/        备份包格式与恢复（不依赖 config/store/server）
internal/autobackup/    自动备份调度（只依赖 internal/backup）
internal/adminui/       管理后台，//go:embed static
internal/contentio/     内容导入导出
internal/i18n/          多语言文案
internal/markdown/      goldmark 配置
internal/mediapath/     媒体路径与 URL 规则
internal/notify/        通知渠道
internal/renderassets/  主题资源版本/渲染注入
internal/safehttp/      出站 HTTP SSRF 防护
internal/secure/        密钥与签名工具
internal/textutil/      slug、摘要、阅读时长等
internal/theme/         主题加载
internal/update/        GitHub Release 检查
internal/version/       构建版本信息
internal/webhook/       Webhook 签名与投递
internal/arch/          可执行的架构分层依赖测试
themes/                 运行时主题目录（官方主题由脚本/镜像预置，不参与编译）
api/openapi.yaml        OpenAPI
docs/                   MkDocs 文档
```

### 分层约束

依赖只能向下，具体规则由 `internal/arch/arch_test.go` 在 `go test ./...` 中强制校验：

- `cmd/mote` 是唯一 composition root，负责组装配置、store、backup 与 server。
- `internal/server` 只由 `cmd/mote` 导入；返回给渲染层的依赖通过构造参数注入。
- `internal/config` 只能被 `cmd/mote` 和 `internal/server` 导入，自身不依赖任何内部包。
- `internal/store` 不依赖 config、markdown、backup 或 server；Markdown 渲染通过 `store.Options.RenderMarkdown` 注入。
- `internal/backup` 不依赖任何内部包；运行环境通过 `backup.Env` 传入，由 server/cmd 侧适配。
- `internal/autobackup` 只依赖 `internal/backup`。
- `internal/model`、`internal/lifecycle` 不依赖 server/store/config 等业务包。
- `internal/server/*` 领域子包（redirects/probe/webhooks/monitor/media/modules/notifications/links/captcha/comments/indexnow/authn/newsletter/analytics/feed/favicon/themes/portability）只能共享 `httpx`、`sitecfg` 与底层包，禁止 import 父包 `internal/server`、`internal/config` 或彼此；服务通过 `internal/server/services.go` 注入窄接口，store 以 `func() *store.Store` 动态获取以兼容 setup/restore 换库。

v1.1.0 将原先集中在 `internal/server` 的领域逻辑按上述子包拆出（净迁出约 1.1 万行），`internal/server` 只保留路由、中间件与组合根职责；`internal/arch/arch_test.go` 在每次 `go test ./...` 中强制校验分层依赖方向。提交前请同时运行 `go test ./...`、`go test -race ./...` 与 `go vet ./...`。

## 常用命令

```bash
make test        # go test ./...
make vet         # go vet ./...
make fmt         # gofmt
make build       # ./bin/mote，注入版本信息
make docker      # 构建镜像
```

## 数据库迁移

- 表结构在 `internal/store/store.go` 的 `schemaSQLite` / `schemaMySQL`。
- 迁移版本记录在 `schema_migrations`，新版本追加编号与 SQL，旧库启动时自动执行。
- SQLite 与 MySQL 的差异（占位符、自增、upsert、日期函数）封装在 store 层，不要散落到 handler。

## 测试

- `internal/server/server_test.go`：从空目录跑完整初始化、登录、CSRF、文章、评论审核、API Key 只读、导航图标、静态资源。
- `internal/store/store_test.go`：SQLite 上的迁移、CRUD、分页、标签、归档、搜索。
- `internal/version`、`internal/textutil`：纯函数测试。
- `internal/arch`：分层依赖边界测试，新增跨层 import 会直接失败。

测试不依赖外部网络或数据库服务；每个用例使用临时目录。

## 加一个接口的步骤

1. `store` 加方法（必要时加迁移）。
2. `server` 注册路由与 handler；公开接口放 `/api/v1`，管理接口走 `requireAuth`。
3. 更新 `api/openapi.yaml`。
4. 如果影响前端，更新 `internal/server/ai.go` 的提示词。
5. 加 httptest 用例；`go test ./...`。
6. 中文文档与 README 同步更新（英文 README 也需对应）。

## 前端与后台

- 都是原生 HTML/CSS/JS，无构建步骤；改完刷新即可。
- 管理后台代码在 `internal/adminui/static/`，通过 `//go:embed` 打包，改完需重新编译。
- 公开前端不在后端仓库内：官方主题在独立仓库 [usxs/mote-theme-folio](https://github.com/usxs/mote-theme-folio) 维护，后端只负责按主题目录读取并做 SSR 注入。本地开发可运行 `bash scripts/fetch-theme.sh` 将官方主题拉到 `themes/`；发版时脚本/镜像/工作流会自动拉取 `folio.zip` 预置。
- 主题目录中的 `assets/config.js` 由后端动态生成，不需要手动创建。

## 版本注入

```bash
go build -ldflags "-X github.com/usxs/mote/internal/version.Version=v0.1.0 \
  -X github.com/usxs/mote/internal/version.Commit=$(git rev-parse --short HEAD) \
  -X github.com/usxs/mote/internal/version.BuildDate=$(date -u +%FT%TZ)" \
  -o mote ./cmd/mote
```

`-version` 打印结果；更新检查用它做比较。

## 文档站

```bash
pip install mkdocs-material
mkdocs serve
```

`mkdocs.yml` 里配置了中文导航与明暗主题；发布到 GitHub Pages 可用 `mkdocs gh-deploy`。
