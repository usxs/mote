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
cmd/mote/               main：flag、配置、store、server、优雅退出
internal/config/        config.json 读写、初始化阶段
internal/store/         数据层：schema、posts/nav/misc、SQLite/MySQL 差异
internal/server/        HTTP 路由、中间件、setup、auth、公开/管理 API
internal/adminui/       管理后台，//go:embed static
internal/markdown/      goldmark 配置
internal/update/        GitHub Release 检查
internal/textutil/      slug、摘要、阅读时长等
themes/                 运行时主题目录（官方主题由脚本/镜像预置，不参与编译）
api/openapi.yaml        OpenAPI
docs/                   MkDocs 文档
```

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
