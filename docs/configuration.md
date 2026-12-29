# 配置说明

Mote 的配置分两层：**启动参数/环境变量**决定进程怎么跑，**`data/config.json` 与数据库 settings** 决定站点长什么样。前者优先。

## 启动参数

| 参数 | 说明 | 默认 |
| --- | --- | --- |
| `-data-dir` | 数据目录 | `./data`，或 `MOTE_DATA_DIR` |
| `-listen` | HTTP 监听地址 | `:8787`，或 `MOTE_LISTEN` |
| `-version` | 打印版本后退出 | — |

## 环境变量

| 变量 | 作用 |
| --- | --- |
| `MOTE_DATA_DIR` | 数据目录；存放 `config.json`、SQLite、`uploads/` |
| `MOTE_LISTEN` | 监听地址，如 `127.0.0.1:8787` |
| `MOTE_ADMIN_PATH` | 管理后台挂载路径，默认 `/admin`；见下文「后台入口」 |
| `MOTE_THEMES_DIR` | 主题目录；未设置时优先使用程序同级 `themes/`，否则回退到数据目录下的 `themes/` |
| `MOTE_PROXIES` | GitHub 下载加速前缀（空格分隔）；`mote theme install` 与安装脚本使用，未设置时尝试内置列表，空字符串仅直连 |
| `MOTE_THEME_REPO` / `MOTE_THEME_VERSION` / `MOTE_THEME_ASSET` | 覆盖官方主题仓库、Release 标签与资产名（`mote theme install` 与安装脚本）；`install.sh` 默认从同一个 Mote Release 获取配套 `folio.zip`，设置上述任一变量或 `MOTE_THEME_CUSTOM=1` 时改为从主题仓库下载 |
| `MOTE_THEMES_SEED_DIR` | 启动时自动播种主题的来源目录（`os.PathListSeparator` 分隔多个路径，每个来源目录下包含一个或多个主题目录，如 `folio/`）；设置后覆盖默认来源（程序同级 `themes-seed/` 与 `themes/`） |
| `MOTE_THEME_ZIP` | 本地主题 zip 路径；`mote theme install` 未传 `--file` 时使用 |
| `MOTE_TRUSTED_PROXIES` | 可信反向代理 IP/CIDR 列表（逗号分隔）；默认不信任转发头，见 [部署](deployment.md) |
| `MOTE_TLS_CERT` / `MOTE_TLS_KEY` | 可选的 TLS 证书与私钥路径，用于直接启用 HTTPS |
| `MOTE_DB_DRIVER` | `sqlite` 或 `mysql`，覆盖 `config.json` 中的数据库类型 |
| `MOTE_DB_DSN` | 覆盖数据库连接串。SQLite 为文件路径；MySQL 为 Go DSN |
| `MOTE_SETUP_TOKEN` | 非空时，初始化向导要求 `X-Setup-Token`（或 `?token=`） |
| `MOTE_DEMO` | 设为 `1`/`true`/`on` 开启演示模式；默认关闭，详见 [演示站](demo.md) |
| `MOTE_UPDATE_TOKEN` | 可选的 GitHub Token，用于 Mote 更新检查与主题仓库更新检查，提高 API 限额 |
| `MOTE_DEBUG` | 非空时日志级别为 debug |

优先级：命令行参数 > 环境变量 > `config.json` > 默认值。

## 后台入口

管理后台整体挂载在 `admin_path`（`MOTE_ADMIN_PATH` 可覆盖）上，默认 `/admin`。例如设为 `/ops-console` 后，`/ops-console`、`/ops-console/` 与 `/ops-console/assets/*` 都由后台直接提供，不经过 301/302 跳转。

初始化入口与后台入口分离：向导固定在 `/setup`，不随后台路径变化；初始化完成后 `/setup` 和旧的 `/<admin>/setup` 都返回 404。登录页不显示初始化链接。

入口可以在后台 **设置 → 安全设置 → 管理员入口** 修改；修改要求当前密码，启用两步验证时还要求 TOTP 动态码或恢复码。设置 `MOTE_ADMIN_PATH` 时后台 UI 会锁定该入口。

路径会在保存时规范化：

- 自动补全前导 `/`，去掉末尾 `/`；`my-console/` 会变成 `/my-console`。
- `/`、`..`、`?`、`#`、`//`、反斜杠、`%` 编码、控制字符、空白、非 ASCII 字符均不允许；长度不超过 128，可包含多级路径。
- 不能与核心路由冲突：`/api`、`/media`、`/setup`、`/assets`、`/search`、`/healthz`、`/feed.xml`、`/rss.xml`、`/sitemap`、`/sitemap.xml`、`/robots.txt`、`/.well-known`，以及 `/post`、`/posts`、`/login`、`/settings`、`/uploads` 等公开路由。比较不区分大小写并包含子路径。
- 配置为自定义路径后，旧 `/admin`、`/admin/*` 以及所有历史入口由后端最外层直接返回 **HTTP 401**，不会跳转，也不会返回后台 HTML/API 数据或泄露新入口。历史入口保存在 `retired_admin_paths`，重启后继续拦截。
- `/setup` 只在初始化前提供向导；初始化完成后返回 404。它不会跳转到后台前缀。

无论后台页面路径如何变化，管理 API 仍固定为 `/api/admin/*`，鉴权规则不变。

## 目录结构

```
data/
├── config.json         # 0600，含数据库 DSN（MySQL 密码明文），请保护
├── mote.db             # SQLite（WAL 模式，另有 -wal/-shm）
├── uploads/            # 媒体文件（所有分组平铺在同一目录），通过 /media/<文件名> 访问
└── themes/             # 回退主题目录（见下方说明）
```

前台主题位于独立主题目录：优先 `MOTE_THEMES_DIR`，未设置时使用程序同级的 `themes/`，都不存在或不可写时回退到数据目录下的 `themes/`。服务启动时（进入初始化向导之前）自动播种主题：来源依次为 `MOTE_THEMES_SEED_DIR`（设置后覆盖默认来源）、程序同级 `themes-seed/`、程序同级 `themes/`（仅当它不是当前解析出的主题目录）；每个来源目录下包含一个或多个合法主题目录（如 `folio/`），只复制缺失主题、不覆盖已有主题，来源不存在或复制失败只记日志、不阻塞启动。完整包、Docker 镜像、安装脚本和离线包会预置与本次发布/镜像构建同期固定版本的官方主题（每次发布或镜像构建解析一次最新稳定主题）；裸二进制可用 `mote theme install` 安装，正式构建默认安装与当前 Mote 同期固定的版本，开发构建回退最新稳定版，`--version TAG` 指定版本；离线用 `mote theme install --file folio.zip`，`--dest DIR` 指定主题根目录（安装到 `DIR/<theme-id>`）；`--data-dir` 与 `MOTE_DATA_DIR` 对齐且不会修改运行中的配置。`scripts/fetch-theme.sh` 保留给源码运行与维护者使用。备份和升级前请同时保留数据目录与主题目录。

媒体分组仅保存在数据库中，升级时只新增分组表与 `media.group_id` 关联列并回填默认分组，不移动已有文件、不改变 URL、不重写引用；移动图片只更新分组归属。备份与恢复会递归包含 `uploads/` 目录。

`config.json` 的主要字段：

```json
{
  "listen": ":8787",
  "admin_path": "/admin",
  "retired_admin_paths": [],
  "data_dir": "/data",
  "database": { "driver": "sqlite", "dsn": "" },
  "initialized": true,
  "setup_stage": "done",
  "pending_site": {
    "name": "My Site",
    "description": "",
    "logo": "",
    "site_url": "https://www.example.com"
  }
}
```

`setup_stage` 在初始化期间依次为 `site`、`database`、`admin`、`theme`，真正完成初始化后为 `done`；`initialized` 只会在管理员创建完成并调用 `POST /api/setup/complete`（或旧版兼容调用 `POST /api/setup/admin` 不带延迟字段）后设为 `true`。管理员已创建但尚未完成主题步骤时，刷新 `/setup` 会恢复到主题步骤。

`database.dsn` 为空表示使用 `<data_dir>/mote.db`。MySQL DSN 形如：

```
user:password@tcp(127.0.0.1:3306)/mote?charset=utf8mb4&parseTime=false&loc=Local
```

## 站点设置（数据库 settings）

初始化完成后，站点级配置保存在数据库的 `settings` 表，可在后台「设置」里改：

| 键 | 说明 |
| --- | --- |
| `site.title` | 网站名 |
| `site.description` | 描述/副标题 |
| `site.logo` | Logo URL（可为 `/media/logo.webp` 等站内媒体路径或外部地址） |
| `site.url` | 站点唯一域名，用于 canonical、Open Graph、RSS、sitemap、CORS 和 WebAuthn；必须是完整的 `http(s)://域名[:端口]`，不能包含路径、查询参数、锚点或账号信息 |
| `site.footer` / `site.icp` | 页脚文案与备案号 |
| `site.analytics` | 统计代码（原样插入页脚，仅管理员可写） |
| `site.cors_origins` | 额外允许的来源，逗号分隔 |
| `site.comments_enabled` | 总评论开关 |
| `site.moments_comments_enabled` | 瞬间评论开关，独立于总开关；关闭后瞬间不显示评论按钮，也不接受提交 |
| `site.comments_moderation` | 新评论是否需要审核 |
| `site.comments_captcha` | 是否开启评论/友链验证码 |
| `site.comments_captcha_type` | 验证码类型：`math`、`numeric`、`alphanumeric` 或 `turnstile`；选 `turnstile` 时需同时配置下方两个密钥 |
| `site.turnstile_site_key` | Cloudflare Turnstile Site Key（免费版即可），会下发到公开页面用于渲染验证组件 |
| `site.turnstile_secret_key` | Cloudflare Turnstile Secret Key，仅服务端调用 siteverify 使用，不会暴露在公开接口 |
| `site.comment_min_seconds` | 评论最短填写时间（秒），0–60，默认 `2`；`0` 关闭 |
| `site.comment_keywords` | 屏蔽关键词/正则，每行一个（或逗号/分号分隔）；`re:` 开头按正则匹配 |
| `site.comment_max_links` | 单条评论最多链接数，0–20，默认 `2`；`0` 不限制 |
| `site.comment_rate_limit` | 每 IP 每分钟评论上限，1–600，默认 `20` |
| `site.comment_rate_burst` | 每 IP 评论突发额度，1–100，默认 `5` |
| `site.link_check_enabled` | 是否启用定时链接检查，默认开启 |
| `site.link_check_external` | 是否检查被引用的外部链接，默认关闭（关闭时仅检查站内链接） |
| `site.link_check_interval_hours` | 定时链接检查间隔（小时），1–168，默认 `24` |
| `site.posts_per_page` | 列表每页数量（1–50） |
| `site.timezone` | IANA 时区，默认 `Asia/Shanghai` |
| `site.seo` | SEO 设置（JSON），见下文「SEO 设置」 |
| `site.recycle_retention_days` | 回收站自动清理保留天数，默认 `30`；`0` 表示不自动清理；有效范围 0–3650 |
| `site.newsletter_form_enabled` | 是否在官方主题页脚显示 Newsletter 订阅表单，默认 `false`（关闭）；同时需开启 `newsletter` 模块 |

模块管理开关保存在 `modules.<id>` 设置中：

| 模块 ID | 默认值 | 说明 |
| --- | --- | --- |
| `links` / `probe` / `monitor` / `stats` | 开启 | 基础功能模块 |
| `webhooks` | 关闭 | 通用 Webhook 通知：设置 → 通知设置；关闭后相关 API 返回 404、投递任务停止，订阅与记录保留 |
| `indexnow` | 关闭 | IndexNow 设置位于设置 → SEO 设置；关闭后 Key 文件与相关 API 返回 404、提交队列停止，配置与日志保留 |
| `newsletter` | 关闭 | 邮件订阅管理位于左侧「互动 → 邮件订阅」；关闭后订阅入口、确认/退订页面、管理 API 与群发任务停止，数据保留 |

所有新增模块均可在后台「模块管理」中随时重新开启；关闭模块不会删除已有数据。Newsletter 邮件统一使用通知设置的品牌化邮件外壳（Logo、站点名、描述与页脚）。

Newsletter 与 IndexNow 的运行时配置：

| 键 | 说明 |
| --- | --- |
| `newsletter.token_secret` | 自动生成的确认/退订令牌 HMAC 密钥（仅存储于数据库，不通过 API 回显，请勿写入日志或备份分享） |
| `indexnow.enabled` | 是否启用 IndexNow，默认 `false`；开启后才会生成并提供 Key 文件 |
| `indexnow.key` | IndexNow Key，8–128 位 URL 安全随机字符串；仅在启用时生成，可通过后台重新生成 |
| `webhook.allow_private` | 是否允许 Webhook 访问内网/私有地址，默认 `false`；开启前会提示安全风险，回环与元数据地址仍被拒绝 |
| `webhook.allow_http` | 是否允许 Webhook 使用明文 HTTP，默认 `false`；默认仅允许公网 HTTPS |
| （数据表）Webhook/IndexNow/Newsletter | Webhook 订阅与投递任务、IndexNow 队列/日志、Newsletter 订阅者/活动/投递记录保存在数据库表中，随数据库备份一起迁移 |

回收站内容默认保留 30 天，后台保存设置或定时清理任务会按该值清理过期条目；要禁用自动清理将 `site.recycle_retention_days` 设为 `0`。IndexNow 的公开 Key 文件路径为 `/<key>.txt`，仅在 `indexnow.enabled=true` 且 Key 合法时提供。

评论反垃圾规则在「设置 → 评论设置」维护：同一 IP 的评论提交按 `comment_rate_limit`/`comment_rate_burst` 做令牌桶限流（429 `rate_limited`）；`comment_min_seconds` 要求评论表单至少填写指定秒数（开启时 `started_at` 缺失、为 0、位于未来或填写过快均返回 429 `rate_limited`，前端表单会自动携带该时间戳）；`comment_keywords` 命中返回 400 `blocked_content`；`comment_max_links` 统计正文中的 `http(s)://` 与 `www.` 链接，超限返回 400 `too_many_links`。`website` 蜜罐字段填写时静默返回成功但不落库。

链接检查默认每 24 小时扫描公开文章与页面中的站内链接（`/post/`、`/page/` 等），后台可手动立即检查；外部链接默认不检查，开启后每次最多检查 80 个唯一外链。服务启动约 20 秒后首次运行，之后每分钟检查是否到达 `site.link_check_interval_hours`（最小 1 小时）间隔。文章/页面修订历史保留最近 30 个不同版本（阅读数等非内容字段变化不产生新版本），数据库迁移至 v14 新增修订与链接检查表及 `media.alt` 列。

Newsletter 群发依赖已配置的 SMTP 邮件通知；未配置 SMTP 时无法发送确认邮件和群发。`Site.url`（站点域名）必须是公网 `http(s)` 地址才能正常生成确认/退订链接与 IndexNow 提交地址。

`site.url` 会自动加入 CORS 白名单，不需要在 `cors_origins` 里重复填。同源部署时通常不需要额外的跨域来源。

### SEO 设置

后台「设置 → SEO 设置」维护，保存为 `site.seo`：

| 键 | 说明 |
| --- | --- |
| `default_title` | 默认 SEO 标题；留空使用站点标题 |
| `default_description` | 默认描述；留空使用站点描述，文章优先使用自身摘要 |
| `share_image` | 默认分享图，可填 `https://` 地址或站内媒体路径 `/media/...` |
| `canonical_url` | 可选的 canonical 覆盖值；留空时按 `site.url` → 当前请求推导 |
| `allow_indexing` | 是否允许搜索引擎索引，默认 `true`；关闭后输出 `noindex`，sitemap 返回 404 |
| `google_verification` | Google Search Console 的 meta 验证码 |
| `bing_verification` | Bing Webmaster Tools 的 meta 验证码 |

Canonical 域名建议写成完整 origin（如 `https://www.example.com`，不带结尾斜杠）。单域名部署时一般留空，由 `site.url` 自动推导。

sitemap 和 robots.txt 由后端动态生成：

- `GET /sitemap.xml`：公开文章、页面、瞬间列表、导航、归档、分类、标签和首页；草稿、私密、加密文章不会进入。条目超过 2000 个时自动输出 sitemap index，子地图为 `/sitemap/{n}.xml`。
- `GET /robots.txt`：允许公开页面，禁止 `/api/`、`/search`，并在使用默认后台路径时禁止 `/admin/`；自定义后台前缀不会写入 `robots.txt`，避免泄露入口（后台页面自身带 `noindex`）。同时为 ClaudeBot、Claude-SearchBot、Claude-User、Claude-Agent、anthropic-ai、Claude-Web、claude-code、claude-cli、claude-desktop、claude-mcp 与 anthropicbot 输出 `User-agent` 与 `Disallow: /`。私密站或关闭索引时输出 `Disallow: /`，并声明 sitemap。
- `GET /.well-known/tdmrep.json`：返回 `[{"location":"/","tdm-reservation":1}]`，声明全站保留文本与数据挖掘权利。
- 文章/页面/列表页由后端直接托管，HTML 会注入对应 title、description、canonical、Open Graph、Twitter Card 和 JSON-LD；正文同时服务端渲染，搜索引擎无需执行 JavaScript。

## 数据库选择

### SQLite

- 默认，零配置；适合单机、个人站点、低并发。
- 使用 `modernc.org/sqlite`（纯 Go），因此可以在 `CGO_ENABLED=0` 下交叉编译。
- 已启用 WAL 与 busy timeout；不要多个进程同时写同一个库文件。

### MySQL

- 适合已有 MySQL、或希望数据库与机器分离的场景。
- 需要 MySQL 8+（MariaDB 10.6+ 亦可），库字符集 `utf8mb4`。
- 启动时会自动建表/迁移；不会自动建库，请先创建库和用户。
- 迁移记录在 `schema_migrations` 表。

从 SQLite 切到 MySQL 不会自动搬数据：请在新库初始化后重新导入内容（或直接继续用 SQLite）。切换前备份整个 `data/`。

## 反代相关

- 默认只按连接来源地址识别客户端 IP，不信任任何转发头，避免未授权客户端伪造地址绕过 IP 黑名单与限流。
- 部署在反向代理或 Cloudflare Tunnel 后时，把直接连接 Mote 的代理地址加入 `MOTE_TRUSTED_PROXIES`（逗号或空格分隔的 IP / CIDR，例如 `127.0.0.1/32,172.17.0.0/16`）。只有来源匹配该列表的请求才会读取 `X-Forwarded-For`（从右向左跳过可信代理）和 `X-Real-IP`。
- 反代需要覆盖 `X-Real-IP` 并追加 `X-Forwarded-For`；`CF-Connecting-IP` 不再直接采信，Cloudflare 请求同样通过 `X-Forwarded-For` 解析。Cloudflare → Nginx → Mote 时，可把 Cloudflare IP 段一并加入 `MOTE_TRUSTED_PROXIES` 以跳过边缘节点。
- 判定 HTTPS 时读取 `X-Forwarded-Proto` / `CF-Visitor`，以便设置安全 Cookie。
- 请让反代传递 `Host` 头；CORS 与同源判断依赖它。
- 上传大小上限 25MB；Nginx 的 `client_max_body_size` 要大于它。

## 重置

想重新走初始化：

1. 停服。
2. 备份后删除 `data/config.json`（SQLite 还要删 `mote.db*`，上传可保留）。
3. 启动，访问固定初始化入口 `/setup`（与 `MOTE_ADMIN_PATH` 无关）。

只想改管理员密码：后台「设置 → 修改密码」，或用 API `POST /api/auth/password`。忘记密码时用命令行：

```bash
mote admin set-password --data-dir ./data --stdin
```

该命令会注销此管理员的全部后台会话；`mote admin disable-2fa` 可在丢失 2FA 设备时关闭两步验证。
