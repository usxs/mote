# Mote 插件化可行性报告

> 注：本文为历史调研记录，其中关于内嵌 `frontend/` 的目录结构描述已过时；当前前台主题已拆分到独立仓库，详见[前端模板](frontend.md)与[主题开发](theme-development.md)。

- 分析对象：`github.com/usxs/mote`（当前工作区，v0.6.x，单个 Go 后端二进制应用）
- 分析范围：数据统计、站点监测、探针、友链、通知推送五个模块
- 目标形态：类似 Halo 的插件——安装后才生效，不安装则路由、菜单、数据和后台页面都不存在
- 结论：**技术上可行；但不能直接套用 Go 原生 `plugin`，需要先补一个插件内核。建议分“编译期插件 → 运行时插件”两步走。**

---

## 0. 执行摘要

### 0.1 一句话结论

当前项目已经完成了插件化的 **40%**：四个模块都有独立的路由开关、后台菜单开关和部分生命周期处理（站点监测调度器）。但距离 Halo 式插件还缺三样东西：

1. **插件契约**：manifest、版本、依赖、生命周期、权限、扩展点；
2. **资源隔离**：独立设置命名空间、独立数据库迁移、独立后台 UI/静态资源；
3. **真正的运行时装载**：单个 Go 后端二进制里“没装就不存在”目前只能是逻辑上的不存在，物理上代码仍在二进制里。

### 0.2 推荐路线

| 阶段 | 做法 | 效果 | 估算 |
| --- | --- | --- | --- |
| 第一阶段 | 做插件内核，把五个模块改成**编译期插件包** | 后台有“安装/启用/停用/卸载”，路由和 UI 真正按安装状态挂载；代码仍随二进制发布 | 6–9 周 |
| 第二阶段 | 增加 **sidecar 运行时**（独立进程 + HTTP/Unix Socket） | 第三方插件可以运行时安装、升级、卸载；崩溃隔离；可复用现有 Go 模块代码 | 再 4–6 周 |
| 不建议 | Go 标准库 `plugin` 包 | 与 `CGO_ENABLED=0`、跨平台单后端、容器部署冲突 | — |
| 可选 | Wasm/JS 轻量插件 | 适合通知钩子等小逻辑，不适合完整后台页面和定时任务 | 后续 |

### 0.3 五个模块的优先级

| 顺序 | 模块 | 插件化难度 | 原因 |
| --- | --- | --- | --- |
| 1 | 探针 | 低 | 无数据表、无后台任务，只有外部 HTTP 拉取和前台展示 |
| 2 | 通知推送 | 低–中 | 代码已独立成包，只需把硬编码调用改成事件订阅 |
| 3 | 友链 | 中 | 有表、有审核流、有前台 SSR 页面、有邮件通知钩子 |
| 4 | 数据统计 | 中 | 有外部 Umami 代理和本地聚合，且当前 SQL 直接读 `links`/`monitors` 表 |
| 5 | 站点监测 | 中–高 | 有后台调度 goroutine、日志表、前台检测页和跨模块统计依赖 |

> 如果目标是“先证明插件机制可行”，建议用**探针**做第一个试点；如果目标是“先解决最脏的耦合”，建议先做**通知推送**（事件总线）和**数据统计**（去掉跨模块 SQL）。

---

## 1. 项目现状

### 1.1 运行形态

- Go 1.27，`CGO_ENABLED=0`，单个后端二进制；SQLite（modernc）或 MySQL。
- 前台、后台、API、RSS、媒体全部由同一个进程提供。
- 后台是**无构建步骤的原生 ES Module SPA**，通过 `embed` 打进二进制：
  - `embed.go` 嵌入 `frontend/` 和 `api/openapi.yaml`；
  - `internal/adminui` 嵌入后台静态文件；
  - `internal/server.handleAdminStatic` 直接从 `fs.FS` 读文件。
- 主题已经是“可安装资源”的雏形：`internal/theme/theme.go` 支持上传 ZIP、校验 `theme.json`、防 Zip Slip、热切换、删除。
- 部署方式：Docker 单镜像 + Cloudflare Tunnel，数据目录 `/data`，主题目录 `/themes`。

### 1.2 现有的“模块”机制

当前不是插件，而是**功能开关**，核心在 `internal/server/modules.go`：

- `moduleCatalog` 定义四个模块：`links`、`probe`、`monitor`、`stats`（`modules.go:13-20`）。
- 状态存在 settings 表：`modules.<id> = "1" | "0"`，缺省为开启（`modules.go:41-61`）。
- `requireModule(id, next)` 在路由层直接返回 404（`modules.go:64-71`）。
- 后台 `/api/admin/modules` 读写开关（`modules.go:96-126`）。
- 后台菜单按 `state.me.modules` 过滤（`internal/adminui/static/assets/admin.js:1010-1070`）。
- 前台 `/links`、`/probe`、`/detection` 按开关返回 404（`internal/server/server.go:621-626`）。
- 站点监测开关会启动/停止调度 goroutine（`modules.go:121` → `monitor.go:27-57`）。

**已经具备的能力：**

- 关闭后 API/页面/菜单同时下线；
- 关闭不删数据，重新开启恢复；
- 监测调度器能即时停止并等待退出；
- 前台导航会隐藏对应入口。

**还缺的能力：**

- 没有“安装”这个概念，只有“启用/禁用”；
- 没有 manifest、版本、作者、依赖、权限；
- 没有独立数据库迁移，所有表挤在 `store.Migrate` 的全局版本里；
- 没有独立设置命名空间，探针和统计配置塞在 `SiteConfig`；
- 没有独立后台 UI 包，所有页面都在同一个 `admin.js` 静态 bundle；
- 没有扩展点/事件总线，通知钩子硬编码在评论和友链流程里；
- 代码永远在二进制里，无法运行时装卸。

### 1.3 模块代码与耦合地图

行数为相关文件/代码块的近似值，用于判断工作量。

| 模块 | 服务端 | 存储 | 后台 UI | 前台 UI | 配置 | 依赖/钩子 |
| --- | --- | --- | --- | --- | --- | --- |
| 探针 | `internal/server/probe.go`（390 行） | 无表，`site.probe` JSON | `insight.js` 检测页探针卡片 | `app.js` 检测页 | `SiteConfig.Probe` | 外部探针 API、前台检测页 |
| 友链 | `internal/server/links.go`（249 行） | `links` 表（migrateV5） | `insight.js` 友链页 | `/links` SSR + 申请表单 | 无独立配置 | 验证码、限流、邮件通知、统计、sitemap |
| 站点监测 | `internal/server/monitor.go`（409 行） | `monitors`、`monitor_logs` | `insight.js` 监测页 | 检测页监测区 | 无独立配置 | 调度器、统计、检测页、探针共用页面 |
| 数据统计 | `internal/server/umami.go`（448 行） | 无自有表 | `insight.js` 统计页 | 无 | `SiteConfig.Stats.Umami`、`UptimeKumaURL` | Umami API、`store.Insights`、iOS |
| 通知推送 | `internal/notify`（约 435 行）+ `internal/server/notify.go`（313 行） | `notification_templates` | `system.js` 通知设置 | 无 | `notify.*` settings | 评论创建/审核、友链审核、SMTP/Bark |

### 1.4 关键耦合点（按严重程度）

1. **路由是硬编码的**
   - `buildHandler` 一次性注册所有路由，模块路由只是套了 `requireModule`（`server.go:158-331`）。
   - 插件若要在运行时增删路由，必须改成可变的 route registry，而不是静态 `http.ServeMux`。

2. **`Server` 是单例大对象**
   - 探针缓存、Umami 缓存、监测调度器、限流器、主题管理器都挂在 `Server` 上（`server.go:52-91`）。
   - 插件需要自己的状态容器，不能继续往 `Server` 上加字段。

3. **`SiteConfig` 是单体配置**
   - `Probe` 和 `Stats` 直接嵌在 `SiteConfig` 里（`settings.go:46-56`）。
   - 保存时序列化到 `site.probe`、`site.stats`（`settings.go:381-383`）。
   - 插件应有 `plugin.<id>.*` 命名空间，否则装/卸插件会污染站点主配置。

4. **数据库迁移是全局版本号**
   - `schema_migrations` 只存一个全局 `version`（`store.go:151-240`）。
   - 插件无法独立升级/回滚；第三方插件更不能改全局版本。
   - 需要 `plugin_migrations(plugin_id, version)` 和插件自己的迁移执行器。

5. **统计模块跨模块查表**
   - `store.Insights` 直接 `SELECT COUNT(*) FROM links` 和 `monitors`（`insights.go:35-39`）。
   - 如果友链/监测未安装，这两张表可能不存在，统计接口会报错。
   - 这是最典型的“模块间数据库耦合”，必须先解耦。

6. **通知钩子硬编码**
   - `public.go:304` 新评论、`public.go:306` 自动通过、`admin.go:917` 审核通过、`links.go:237` 友链审核，直接调用 `Server.notifyXxx`。
   - 通知插件卸载后，这些调用必须变成 no-op；否则核心流程会被插件绑架。
   - 正确方向是核心发事件，通知插件订阅。

7. **监测调度器的生命周期绑在 `Server` 上**
   - `New` 启动（`server.go:129`），`Close` 停止（`server.go:135`），换数据库时重启（`server.go:476-488`），模块开关时同步（`modules.go:121`）。
   - 插件内核需要统一的后台任务接口：`Start(ctx)` / `Stop(ctx)` / `Reload()`。

8. **后台 UI 是单个静态 bundle**
   - `admin.js` 顶部静态 import 所有路由模块（`admin.js:14-19`），`ROUTES` 静态拼接（`admin.js:1437-1450`），导航静态定义（`admin.js:1010-1060`）。
   - 插件 UI 需要动态 import + 运行时注册；静态资源还要从数据目录提供（当前 `handleAdminStatic` 只读 `adminFS`）。
   - CSP 是 `script-src 'self'`（`server.go` 的 `handleAdminStatic`），同源动态 import 可行，但不能加载外部 CDN。

9. **前台主题路由是硬编码的**
   - `app.js` 的路由解析写死 `/links`、`/detection`、`/probe`（`app.js:1495-1496`），导航显隐写死模块字段（`app.js:1359-1363`），检测页写死探针/监测两栏（`app.js:4081-4210`）。
   - 外置主题不一定包含这些页面；插件页面需要一套通用的“插件页面挂载点”，否则每个主题都要改。

10. **SSR/SEO/sitemap 有模块分支**
    - `renderMain` 对 `links` 调 `renderLinks`（`ssr.go:60`），`detection` 只给占位页（`ssr.go:62`）。
    - sitemap 只在友链模块开启且有数据时加入 `/links`（`seo.go:734`）。
    - 插件若提供公开页面，需要 SSR 钩子或至少 sitemap 钩子。

11. **iOS 客户端依赖现有接口**
    - `ios/Mote/ViewModels/DashboardViewModel.swift` 调 `/api/admin/stats` 和 `/api/admin/insights`，并已对 stats 关闭做容错。
    - 插件化后接口路径应保持兼容，或提供版本化别名。

12. **API 文档是手写的**
    - `api/openapi.yaml` 已包含模块端点（`/v1/links`、`/admin/monitors`、`/admin/probe` 等）。
    - 插件系统需要“插件自带 OpenAPI 片段”并被主文档聚合，否则第三方插件无法进入统一文档。

---

## 2. Halo 插件模型拆解

Halo 2 的插件体验大致由这些部分组成：

| Halo 概念 | 作用 | Mote 现状 | 缺口 |
| --- | --- | --- | --- |
| `plugin.yaml` | 插件元数据、版本、依赖、入口 | 无 | 需要 manifest |
| JAR 包 | 可安装/升级/卸载的代码载体 | 单个后端二进制 | 需要运行时载体（sidecar/Wasm）或编译期包 |
| Extension Point | 主题、路由、事件、模板等扩展点 | 只有 `requireModule` 开关 | 需要路由/导航/设置/事件/SSR 扩展点 |
| Plugin Lifecycle | install → enable → disable → uninstall | 只有 enable/disable | 需要安装状态、迁移、回滚 |
| ClassLoader 隔离 | 插件依赖隔离 | 无（同一进程） | 运行时方案需要进程/Wasm 隔离 |
| Plugin Settings | 插件独立设置页 | 配置混在 `SiteConfig` | 需要 schema + 命名空间 |
| Plugin Resources | 插件自带静态资源/模板 | 无 | 需要资源目录和路由 |
| Marketplace | 在线安装 | 无 | 可后续做，非第一阶段 |

**结论：** Mote 不需要照搬 JVM 的类加载器，但需要照搬“manifest + 生命周期 + 扩展点 + 独立资源”这四件事。

---

## 3. Go 实现路线对比

| 方案 | 真正运行时安装 | 热插拔 | 隔离性 | 复用现有 Go 代码 | 跨平台/单后端 | 运维复杂度 | 适合度 |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 现有功能开关 | 否 | 是（逻辑） | 无 | 是 | 是 | 低 | 现状，不够 |
| Go build tags 编译期模块 | 否 | 需重编译 | 无 | 是 | 是 | 低 | **第一阶段推荐** |
| Go 标准库 `plugin` | 是 | 否（不能卸载） | 弱（同进程） | 是 | **否** | 中 | **不推荐** |
| Wasm（wazero） | 是 | 是 | 强（沙箱） | 否（TinyGo/Rust 重写） | 是 | 高 | 轻量钩子可考虑 |
| 嵌入式 JS（goja） | 是 | 是 | 中（沙箱需自建） | 否 | 是 | 中 | 轻量钩子可考虑 |
| Sidecar 独立进程 | 是 | 是 | 强（进程级） | 是（现有模块可直接编译成插件二进制） | 需按平台打包 | 中–高 | **第二阶段推荐** |

### 3.1 为什么不能用 Go 原生 `plugin`

- 只支持 Linux、FreeBSD、macOS，不支持 Windows；
- 需要 CGO，而本项目是 `CGO_ENABLED=0` 构建；
- 主程序和插件必须使用**完全相同的 Go 版本、构建标签和依赖版本**；
- 插件一旦加载不能卸载，升级必须重启；
- 插件 panic 会带崩主进程；
- 与单个后端二进制、跨平台、Docker 镜像的发布方式冲突。

因此，Go 原生 `plugin` 不适合作为 Halo 式插件载体。

### 3.2 为什么推荐 sidecar 作为运行时方案

- 现有模块本来就是 Go 代码，可以直接编译成独立二进制，改造成本最低；
- 进程隔离：插件崩溃不影响主站；
- 可以运行时安装、升级、卸载、回滚；
- 插件可以用任意语言写，只要遵守 HTTP/JSON 协议；
- 主站负责鉴权、路由前缀、静态资源、反向代理和生命周期；
- 缺点是要管理子进程、端口/Unix Socket、日志、健康检查和按平台打包。

### 3.3 Wasm/JS 的定位

- 适合通知渠道、Webhook、简单过滤器等“小钩子”；
- 不适合完整后台页面、复杂数据库查询、定时任务和 SSR；
- 如果第一阶段就上 Wasm，会把大量时间花在宿主 API 和工具链上，而不是插件体验。

---

## 4. 推荐目标架构

### 4.1 分层

```
┌─────────────────────────────────────────────────────────┐
│ 管理后台 SPA                                             │
│  core shell + 动态 import 插件 admin.js + schema 表单     │
└───────────────────────┬─────────────────────────────────┘
                        │ /api/admin/plugins/*
┌───────────────────────▼─────────────────────────────────┐
│ Plugin Host（插件内核）                                   │
│  registry / lifecycle / settings / migrations / events   │
│  route mux / nav slots / asset serving / permissions     │
└───────┬───────────────────────┬─────────────────────────┘
        │ 进程内                  │ 反向代理（可选）
┌───────▼─────────┐     ┌───────▼─────────────────────────┐
│ 内置插件包       │     │ Sidecar 插件                     │
│ probe/links/... │     │ /run/mote/plugins/<id>.sock      │
└─────────────────┘     └─────────────────────────────────┘
```

### 4.2 插件契约（Go 侧）

```go
type Plugin interface {
    Manifest() Manifest
    Migrate(ctx context.Context, db *sql.DB) error
    Register(ctx context.Context, env Env) error
    Start(ctx context.Context) error
    Stop(ctx context.Context) error
}

type Env struct {
    Store    *store.Store
    Settings SettingsStore   // plugin.<id>.*
    Events   EventBus
    Router   RouteRegistrar
    Assets   AssetRegistrar
    Log      *slog.Logger
}
```

Manifest 建议字段：

```json
{
  "id": "probe",
  "name": "探针",
  "version": "1.0.0",
  "api": 1,
  "kind": "builtin",
  "description": "服务器状态探针页面与数据代理",
  "dependencies": [],
  "permissions": ["http:outbound", "settings:own"],
  "routes": [
    { "method": "GET", "path": "/api/v1/probe", "public": true }
  ],
  "admin": {
    "nav": [{ "label": "检测", "icon": "monitor", "href": "#/detection" }],
    "assets": "admin/",
    "settings_schema": "settings.json"
  },
  "frontend": {
    "routes": ["/probe", "/detection"],
    "nav": true
  },
  "hooks": ["comment.created", "comment.approved"],
  "migrations": "migrations/"
}
```

### 4.3 生命周期与数据

```
discovered → installed → enabled ⇄ disabled → uninstalled
                 │            │
                 └─ upgrade ──┘
```

- `installed`：写入 manifest、执行迁移、注册资源，但不一定挂路由；
- `enabled`：挂载路由/导航/任务；
- `disabled`：卸载路由/任务，保留数据；
- `uninstalled`：默认保留数据，管理员可选择“彻底删除”；
- 迁移失败自动回滚到上一个版本，插件进入 `failed` 状态并给出日志。

数据层建议：

- `plugin_migrations(plugin_id TEXT, version INTEGER, applied_at INTEGER, PRIMARY KEY(plugin_id, version))`；
- 设置键：`plugin.<id>.<key>`；
- 内置模块保留现有表名（`links`、`monitors`、`monitor_logs`、`notification_templates`），避免迁移风险；
- 第三方插件建议使用 `plugin_<id>_*` 前缀，或使用独立 SQLite 文件；
- 卸载默认不删表，后台提供“保留数据/删除数据”两个选项。

### 4.4 管理端 UI 集成

三档方案，按插件复杂度选择：

1. **Schema 表单（推荐给多数插件）**
   - 插件提供 `settings_schema.json`，核心渲染设置页；
   - 字段类型：string、text、number、boolean、select、secret、url；
   - 适合探针、Umami、SMTP 这类配置。

2. **自定义 ES Module（推荐给友链/监测这类复杂页面）**
   - 插件资源目录提供 `admin.js`，核心动态 `import()`；
   - 通过 `window.MoteAdmin.register({ nav, routes, settings })` 注册；
   - 资源由 `/admin/assets/plugins/<id>/...` 提供，带插件版本 query 做缓存失效；
   - CSP 保持 `script-src 'self'`，不引入外部脚本。

3. **Iframe（最后的兜底）**
   - 插件提供完整 HTML，核心用 iframe 嵌入；
   - 集成度低，但隔离最好，适合第三方插件。

需要改的核心点：

- `admin.js` 的静态 `ROUTES`/`NAV_SECTIONS` 改成运行时注册表；
- `handleAdminStatic` 增加插件资源目录的读取；
- 插件资源 URL 需要处理管理员自定义后台前缀（`__MOTE_ADMIN_PATH__`）；
- 插件卸载后，已打开的页面要能优雅提示“插件已卸载”。

### 4.5 前台/SSR/SEO 集成

- 插件可注册前台路由，例如 `/links`、`/probe`；
- 前台主题通过 `/api/v1/site` 的 `plugins` 字段获得插件列表和导航项，主题只负责渲染通用挂载点；
- SSR 两种模式：
  - **内置插件**：直接实现 `RenderPage(path) (html, ok)`，由 `renderMain` 调用；
  - **Sidecar 插件**：主站请求插件 `/render?path=...`，带超时和缓存；失败时退回客户端渲染；
- sitemap 增加插件钩子：`SitemapEntries(ctx) []Entry`；
- i18n 使用命名空间：`plugin.<id>.*`，避免与核心文案冲突；
- 插件页面 404 行为与现有模块保持一致：未安装/未启用直接 404。

### 4.6 事件总线

核心只发事件，不直接依赖通知插件：

```go
type Event struct {
    Name string
    Data map[string]any
}
```

建议先定义：

- `comment.created`
- `comment.approved`
- `link.reviewed`
- `monitor.down` / `monitor.up`
- `plugin.installed` / `plugin.enabled` / `plugin.disabled`

通知插件订阅事件并发送邮件/Bark。这样：

- 通知插件未安装时，核心流程完全不受影响；
- 新增通知渠道只需新增订阅者；
- 友链审核邮件不再写死在 `links.go` 里。

### 4.7 安全模型

- 插件安装仅限管理员，且需要二次确认；
- 第三方插件包必须签名（或至少提供 SHA-256 + 来源）；
- manifest 声明权限：出站 HTTP、读取核心数据、写入自有表、注册路由、发送通知；
- Sidecar 默认无网络出站权限（可选开启），通过 Unix Socket 与主站通信；
- 插件日志单独落盘，限制大小和保留天数；
- 插件崩溃自动重启，连续失败进入 `failed` 状态，不影响主站；
- 禁止插件直接访问主站数据库文件；需要数据时走宿主 API 或自有数据库。

---

## 5. 分模块可行性

### 5.1 探针（Probe）

**现状**

- `internal/server/probe.go`：拉取外部探针 JSON，统一成 `ProbeServer` 模型，20 秒缓存，8 秒超时，2MB 上限。
- 配置在 `SiteConfig.Probe`，保存为 `site.probe`。
- 后台配置页在检测页的探针卡片（`insight.js`），前台在 `/detection` 或 `/probe`。
- 无数据库表、无后台任务、无写操作。

**耦合点**

- `SiteConfig.Probe` 和 `site.probe`；
- 前台检测页与站点监测共用；
- `/api/v1/site` 会带出探针配置（公开字段）；
- 后台检测页同时管理探针和监测。

**拆分方案**

- 新建 `plugins/probe` 包，自带 manifest、设置 schema、公开/后台路由；
- 探针缓存挂到插件实例，不挂 `Server`；
- 后台 UI 用 schema 表单或独立 `admin.js`；
- 前台提供 `/probe` 页面和检测页的“探针区块”挂载点；
- 配置迁移：`site.probe` → `plugin.probe.*`，保留旧键读取兼容。

**可行性评级**

- 编译期插件：**5/5**，最适合做第一个试点。
- 运行时插件：**4/5**，纯 HTTP 出站 + 设置 + 页面，sidecar 很容易实现。

**估算**：2–3 人日（编译期），5–8 人日（含 sidecar 与 UI 联调）。

---

### 5.2 通知推送（Notify）

**现状**

- `internal/notify` 已是独立包：SMTP 和 Bark，配置读写、校验、发送都在里面。
- `internal/server/notify.go` 提供后台 API、测试发送、模板渲染。
- 触发点硬编码：新评论、评论审核通过、友链审核通过/拒绝。
- 模板存在 `notification_templates` 表（migrateV6）。
- 后台设置页在 `system.js` 的站点设置里，通知模板有独立编辑页。

**耦合点**

- 评论创建/审核流程直接调用 `notifyNewComment`、`notifyCommentApproved`；
- 友链审核直接调用 `notifyLinkReview`；
- 通知配置存在全局 `notify.*` settings；
- 模板编辑与核心设置页混在一起；
- 邮件里的站点名、文章标题、链接需要核心数据。

**拆分方案**

- 核心增加事件总线；评论/友链流程只 `Publish`，不 import 通知包；
- 通知插件订阅 `comment.created`、`comment.approved`、`link.reviewed`；
- `internal/notify` 保留为插件内部实现；
- 配置迁移到 `plugin.notify.*`；
- 模板表保留，插件卸载默认保留模板；
- 后台通知设置页由插件提供，或先用 schema 表单。

**可行性评级**

- 编译期插件：**5/5**，代码已经基本独立，主要工作是事件反转。
- 运行时插件：**4/5**，sidecar 需要接收事件 Webhook，SMTP/Bark 出站由插件进程完成。

**估算**：3–5 人日（编译期），7–10 人日（含事件总线和 sidecar）。

---

### 5.3 友链（Links）

**现状**

- `internal/server/links.go`：公开列表、公开申请、后台 CRUD、审核状态、限流、验证码。
- `internal/store/links.go`：`links` 表，`status`、`sort_order`、唯一 URL。
- 前台 `/links` 有 SSR 页面（`ssr.go:271`）和客户端申请表单（`app.js:4584`）。
- 后台 `insight.js` 的友链页支持审核、编辑、排序、删除。
- 友链审核会发邮件（`links.go:237`）。
- sitemap 会加入 `/links`（`seo.go:734`）。

**耦合点**

- `links` 表被 `store.Insights` 统计（`insights.go:35`）；
- 邮件通知；
- 验证码/限流器属于核心 `Server`；
- 前台 SSR + 客户端两套渲染；
- sitemap/SEO；
- 后台导航与模块开关。

**拆分方案**

- 插件拥有 `links` 表和迁移，保留表名；
- 插件注册公开路由 `/api/v1/links`、`/api/v1/links/apply`、后台 CRUD；
- 插件提供前台路由 `/links`，SSR 由插件实现或走 sidecar 渲染；
- 申请接口需要的验证码/限流通过宿主服务注入（接口化，不直接依赖 `Server`）；
- 审核事件 `link.reviewed` 交给通知插件；
- 统计模块不再直接查 `links`，改为插件贡献统计。

**可行性评级**

- 编译期插件：**4/5**，边界清楚但 UI 和 SSR 工作量较大。
- 运行时插件：**3/5**，需要 SSR 桥接、静态资源、表单接口和邮件事件。

**估算**：5–7 人日（编译期），10–15 人日（含运行时 SSR 和 UI）。

---

### 5.4 数据统计（Stats）

**现状**

- `internal/server/umami.go`：服务端 Umami 代理，5 分钟缓存，token/账号两种认证，12 秒超时。
- `internal/store/insights.go`：本地统计聚合（文章、字数、分类、标签、评论、浏览量、友链数、监测在线数、月度趋势、Top 文章）。
- 后台统计页在 `insight.js`，展示 Umami 概览、本地洞察、监测状态、Uptime Kuma 链接。
- 配置在 `SiteConfig.Stats`，保存为 `site.stats`。
- iOS 仪表盘也调用 `/api/admin/insights`。

**耦合点**

- `store.Insights` 直接查 `links` 和 `monitors` 表（`insights.go:35-39`）；
- `/api/admin/insights` 还调用 `ListMonitors` 并返回 Uptime Kuma 配置（`umami.go:386-403`）；
- 配置嵌在 `SiteConfig`；
- 后台统计页与监测/友链展示混在一起；
- iOS 依赖接口路径。

**拆分方案**

- 把统计拆成两部分：
  - **核心洞察**：文章/评论/浏览量等核心表聚合，保留在核心或核心插件；
  - **可选贡献**：友链数、监测在线数由对应插件通过 `StatsContributor` 接口提供；
- Umami 代理整体进统计插件，缓存挂插件实例；
- 配置迁移到 `plugin.stats.*`；
- 后台统计页由插件提供；
- 保留 `/api/admin/insights`、`/api/admin/analytics` 路径作为兼容别名；
- iOS 不需要改。

**可行性评级**

- 编译期插件：**5/5**，去掉跨表 SQL 后很干净。
- 运行时插件：**3.5/5**，需要宿主提供只读统计 API 或允许插件读核心数据；Umami 出站很简单。

**估算**：4–6 人日（编译期），8–12 人日（含运行时数据接口）。

---

### 5.5 站点监测（Monitor）

**现状**

- `internal/server/monitor.go`：15 秒 tick 的调度器，并发 4，按 `interval_sec` 判断到期，HTTP 检查，写日志。
- `internal/store/monitors.go`：`monitors`、`monitor_logs`，7 天日志保留，24h/7d 可用率，最近 30 次状态。
- 后台检测页支持新增/编辑/删除/立即检查/查看日志。
- 前台检测页展示站点在线状态。
- 调度器生命周期绑在 `Server`：启动、关闭、换库、模块开关。

**耦合点**

- 调度 goroutine 生命周期；
- `monitor_logs` 保留策略；
- `store.Insights` 统计在线/离线数；
- 前台检测页与探针共用；
- 后台检测页同时管理探针和监测；
- 邮件/通知可能未来要加“站点宕机提醒”。

**拆分方案**

- 插件实现 `Start/Stop/Reload`，内核统一管理；
- 插件拥有 `monitors`、`monitor_logs` 表；
- 插件注册公开 `/api/v1/monitors` 和后台 CRUD；
- 检测页拆成“探针区块 + 监测区块”，各自插件注册；
- 宕机事件 `monitor.down` 交给通知插件；
- 统计模块通过 `StatsContributor` 获取在线数。

**可行性评级**

- 编译期插件：**4/5**，需要先有生命周期契约。
- 运行时插件：**3/5**，sidecar 自己跑定时任务最自然，但 UI/数据/事件要打通。

**估算**：5–8 人日（编译期），10–16 人日（含 sidecar 调度和 UI）。

---

## 6. 实施计划

### 6.1 方案 A：只做编译期插件（推荐先做）

**目标**：保留单个后端二进制，获得 Halo 式的“安装/启用/停用/卸载”体验；代码仍在二进制里，但未安装时路由、菜单、任务、设置都不挂载。

**阶段 0：解耦（2–3 人日）**

- `store.Insights` 去掉对 `links`/`monitors` 的直接 SQL，改成可注册的统计贡献者；
- `SiteConfig` 移除 `Probe`、`Stats`，改为插件设置；
- 通知调用改成事件 `Publish`；
- 为 `Server` 抽出 `RouteRegistrar`、`SettingsStore`、`EventBus` 接口。

**阶段 1：插件内核（5–8 人日）**

- `internal/plugin`：manifest、registry、生命周期、迁移、设置、事件、资源路由；
- `plugin_migrations` 表；
- 后台“插件管理”页：安装（内置包）、启用/停用、卸载、版本、日志；
- 路由/导航运行时注册；
- 插件资源目录和 `/admin/assets/plugins/<id>/` 路由；
- 插件契约测试。

**阶段 2：迁移五个模块（19–29 人日）**

- 探针 2–3 天；
- 通知 3–5 天；
- 友链 5–7 天；
- 统计 4–6 天；
- 监测 5–8 天；
- 兼容旧路径、旧设置键、旧数据表；
- 更新 API 文档和 README。

**阶段 3：验收（2–3 人日）**

- 安装/启用/停用/卸载全流程；
- 未安装时所有模块路径 404；
- 卸载重装数据保留；
- 监测调度器停止/恢复；
- 通知插件卸载后评论流程正常；
- iOS 仪表盘不受影响；
- SQLite/MySQL 双数据库测试。

**总计：约 6–9 周**（1 名熟悉代码库的工程师；部分模块可并行压缩）。

### 6.2 方案 B：编译期 + sidecar 运行时（完整 Halo 体验）

在方案 A 之上增加：

- 插件包格式：`plugin.zip`（manifest + 平台二进制 + admin 资源 + migrations）；
- 安装器：解压到 `data/plugins/<id>/`，校验签名/哈希，按平台选择二进制；
- 进程管理：Unix Socket、健康检查、自动重启、日志轮转、资源限制；
- 反向代理：`/api/plugins/<id>/*` → sidecar；
- 事件投递：核心 → sidecar Webhook（HMAC 签名、重试、超时）；
- 插件设置代理：核心保存 JSON，sidecar 读取；
- 插件页面：iframe 或同源 ES Module；
- 卸载：停止进程、保留/删除数据、清理路由。

**额外估算：4–6 周**。

### 6.3 方案 C：Wasm/JS 插件（不建议第一阶段）

- 适合通知渠道、Webhook、简单过滤器；
- 需要设计宿主 API、权限、沙箱、工具链；
- 无法直接复用现有 Go 模块代码；
- 适合作为方案 B 的补充，而不是替代。

---

## 7. 风险登记

| 风险 | 影响 | 缓解 |
| --- | --- | --- |
| 插件化后旧数据/旧路径不兼容 | 升级后友链、监测、统计丢失或 404 | 保留表名和 API 路径；设置键双读；迁移脚本 + 回滚开关 |
| 统计模块跨表 SQL 未解耦 | 卸载友链/监测后统计接口 500 | 先做统计贡献者接口，再迁模块 |
| 通知插件卸载影响评论流程 | 评论提交失败 | 事件总线 + 订阅者缺失时 no-op；核心流程不依赖插件 |
| 监测调度器重复启动/泄漏 | 重复检查、日志膨胀 | 生命周期状态机 + `Stop` 等待 `WaitGroup`；单实例锁 |
| 后台 UI 动态加载破坏现有页面 | 后台白屏/路由冲突 | 保留静态核心路由；插件路由命名空间；失败降级 |
| CSP 限制插件资源 | 插件脚本无法加载 | 同源 `/admin/assets/plugins/`；禁止外部 CDN；iframe 兜底 |
| 第三方插件执行任意代码 | 服务器被接管 | 管理员安装 + 签名 + 权限声明 + sidecar 隔离 + 审计 |
| Sidecar 打包/平台矩阵复杂 | 用户装不上 | 先只支持 linux-amd64/arm64；Docker 镜像内置常用插件 |
| 插件升级迁移失败 | 数据损坏 | 迁移前备份；事务；失败回滚；保留上一版本目录 |
| 主题不包含插件页面 | 前台 404/样式错乱 | 通用插件页面挂载点；主题文档；默认主题兜底 |
| iOS 依赖旧接口 | App 仪表盘异常 | 保留 `/api/admin/insights` 兼容别名；版本化 API |
| 插件市场维护成本 | 长期负担 | 第一阶段不做市场；只做本地安装和官方插件 |

---

## 8. 最终建议

### 8.1 如果目标是“代码更好维护”

只做**方案 A（编译期插件）**就够了。它能把五个模块从 `server` 大杂烩里拆出来，获得清晰的边界、独立设置、独立迁移和安装状态，但不需要承担运行时插件进程管理的复杂度。

### 8.2 如果目标是“Halo 式第三方生态”

必须做**方案 B（sidecar 运行时）**。建议顺序：

1. 先做方案 A，把插件契约和五个模块跑通；
2. 选一个最小插件（探针）做 sidecar 原型；
3. 验证安装/升级/卸载/崩溃恢复/事件投递；
4. 再迁移友链、监测、统计；
5. 最后做插件市场/签名/权限体系。

### 8.3 不建议做的事

- **不要用 Go 原生 `plugin`**：与当前构建和发布方式冲突；
- **不要一上来做 Wasm**：会把时间花在宿主 API 和工具链上；
- **不要让插件直接读写核心表**：统计模块的跨表 SQL 就是前车之鉴；
- **不要把插件 UI 继续塞进 `admin.js`**：否则“卸载插件”只是隐藏菜单，代码和样式仍常驻；
- **不要在没有事件总线的情况下拆通知**：否则核心流程会长期依赖通知插件。

### 8.4 最小可行插件规范（MVP）

如果只做一件事，建议先定下这 8 条：

1. 插件有 `id`、`name`、`version`、`api`、`kind`、`dependencies`、`permissions`；
2. 安装状态与启用状态分离；
3. 每个插件有独立设置命名空间 `plugin.<id>.*`；
4. 每个插件有独立迁移表 `plugin_migrations`；
5. 插件可注册公开路由、后台路由、后台导航、前台导航；
6. 插件可注册后台静态资源；
7. 核心提供事件总线，插件可订阅；
8. 未安装/未启用时，所有插件路由统一 404，后台菜单不出现。

满足这 8 条，就已经具备 Halo 插件体验的骨架；剩下的 sidecar、签名、市场可以逐步加。

---

## 附录 A：模块端点清单

| 模块 | 公开端点 | 后台端点 |
| --- | --- | --- |
| 探针 | `GET /api/v1/probe` | `GET/PUT /api/admin/probe` |
| 友链 | `GET /api/v1/links`、`POST /api/v1/links/apply` | `GET/POST /api/admin/links`、`PUT/DELETE /api/admin/links/{id}` |
| 监测 | `GET /api/v1/monitors` | `GET/POST /api/admin/monitors`、`PUT/DELETE /api/admin/monitors/{id}`、`POST /api/admin/monitors/{id}/check`、`GET /api/admin/monitors/{id}/logs` |
| 统计 | 无 | `GET /api/admin/insights`、`GET /api/admin/analytics` |
| 通知 | 无 | `GET/PUT /api/admin/notify`、`POST /api/admin/notify/test`、`GET /api/admin/notification-templates`、`POST /api/admin/notification-templates/preview`、`PUT/POST /api/admin/notification-templates/{scene}` |

## 附录 B：关键文件索引

| 文件 | 作用 |
| --- | --- |
| `internal/server/modules.go` | 现有模块开关、模块目录、后台模块 API |
| `internal/server/server.go` | 路由表、Server 状态、静态资源、前台入口 |
| `internal/server/settings.go` | `SiteConfig`、探针/统计配置、设置保存 |
| `internal/server/probe.go` | 探针拉取、缓存、公开 API |
| `internal/server/monitor.go` | 监测调度器、检查、后台/公开 API |
| `internal/server/links.go` | 友链公开/后台 API、审核通知 |
| `internal/server/notify.go` | 通知 API、模板、评论/友链通知 |
| `internal/notify/` | SMTP、Bark、通知配置 |
| `internal/server/umami.go` | Umami 代理、统计/洞察 API |
| `internal/store/insights.go` | 本地统计聚合（含跨模块 SQL） |
| `internal/store/store.go` | 全局迁移、表结构 |
| `internal/store/links.go` | 友链表访问 |
| `internal/store/monitors.go` | 监测表访问 |
| `internal/adminui/static/assets/admin.js` | 后台壳、静态路由、导航 |
| `internal/adminui/static/assets/js/insight.js` | 友链/检测/统计/模块/主题后台页 |
| `internal/adminui/static/assets/js/system.js` | 站点设置、通知设置、通知模板 |
| `frontend/assets/app.js` | 前台路由、检测页、友链页 |
| `internal/server/ssr.go` | 前台 SSR（友链/检测占位） |
| `internal/server/seo.go` | sitemap、SEO（友链入口） |
| `internal/theme/theme.go` | 现有可安装主题机制（插件资源管理的参考） |
| `api/openapi.yaml` | API 文档（模块端点） |

---

*本报告基于当前工作区代码静态分析，工作量为经验估算，实际以试点结果为准。*
