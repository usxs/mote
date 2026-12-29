# 更新检查

Mote 自带一个「有新的正式版才提醒」的功能，只读、不依赖第三方服务，也不会自动下载或覆盖数据。

## 行为

- 后台每隔 6 小时请求：

  ```
  GET https://api.github.com/repos/usxs/mote/releases/latest
  ```

- 只接受 GitHub 最新 **正式 Release** 的 `tag_name`；草稿、预发布 Release 以及不是完整版本号的 tag 都会被忽略。
- 当前版本由构建时的 `-ldflags` 注入。Mote 会识别三种渠道：
  - 正式版：`v0.4.6`、`0.4.6`
  - 预发布版：`v0.5.0-rc.1`、`v0.5.0-beta.2`
  - 开发版：`0.4.6-29-gf9b962b`、`0.4.9-dev`、带 `-dirty` 的本地构建
- 比较的是语义化版本的核心版本号，而不是整段字符串：
  - 远端正式版核心高于当前版本：提示更新。
  - 当前版本高于远端：显示当前版本领先，不提示更新。
  - 核心版本相同：正式版显示已经是最新版本；预发布版会提示升级到同核心的正式版；开发版不提示更新。
- 只有远端正式版确实高于当前版本时才设置 `has_update=true`，后台顶部出现横幅并链接到 Release 页面。
- GitHub API 超时、限流、返回异常或版本号无效时，只在状态里记录错误，**绝不误报发现新版本**。
- 全程只读：不下载、不执行、不写文件；失败不影响任何功能。
- 检查结果会缓存：正常情况下 6 小时；请求失败 10 分钟；仓库没有 Release 1 小时；远端版本号无效 30 分钟。后台「检查更新」按钮可强制刷新。

## 配置

| 变量 | 作用 |
| --- | --- |
| `MOTE_UPDATE_TOKEN` | 可选 GitHub Token，用于 Mote 更新检查与主题仓库更新检查，提高 API 限额（未认证 60 次/小时/IP） |

目前没有单独开关。如果不需要检查更新，可以忽略横幅，或限制进程访问 `api.github.com`。

## 接口

```
GET  /api/admin/update
POST /api/admin/update/check
```

返回示例（有更新）：

```json
{
  "ok": true,
  "data": {
    "enabled": true,
    "state": {
      "repo": "usxs/mote",
      "current": "0.4.6",
      "current_base": "0.4.6",
      "channel": "release",
      "latest": "0.5.0",
      "has_update": true,
      "relation": "update_available",
      "release_url": "https://github.com/usxs/mote/releases/tag/v0.5.0",
      "release_notes": "...",
      "released_at": "2026-12-07T10:00:00Z",
      "checked_at": 1796551200,
      "error": ""
    }
  }
}
```

`checked_at` 是 Unix 秒整数；`relation` 可能为 `up_to_date`、`update_available`、`ahead`、`development`、`no_release` 或 `unknown`。

- 仓库没有 Release 时返回 `latest` 为空、`has_update=false`、`relation=no_release`，不视为错误。
- GitHub 限流（403/429）、超时或网络失败会写进 `error`，`has_update` 保持 `false`，稍后自动重试。
- 当前版本无法解析时也只报告错误，不提示更新。

## 升级方式

更新检查只负责提醒，升级仍然是手动的，也不会覆盖站点数据或配置：

```bash
# Docker
docker pull ghcr.io/usxs/mote:latest
docker compose up -d

# 二进制
# 下载新版本，替换文件，重启
```

升级前备份 `data/`。启动时会自动迁移数据库；迁移只增不删，但跨大版本仍建议先备份。

## 主题更新检查

主题更新检查与 Mote 自身更新检查相互独立：不会升级 Mote，也不会自动覆盖已安装主题。默认随发行包预置的官方主题与当前 Mote 发版同期固定；只有用户点击更新后才会安装最新版本。

- 进入后台 **系统 → 主题管理** 时，页面自动读取已安装主题的更新状态；不后台轮询，也不在其他页面显示全局红点或横幅。
- 只检查 `theme.json` 中声明了 `repository`（GitHub `owner/repo`）的主题：请求 `GET https://api.github.com/repos/{repository}/releases/latest`，只接受正式 Release 的完整版本 tag，忽略草稿和预发布版。
- 比较主题 `theme.json` 的 `version` 与最新正式 Release 的核心版本号：高于当前版本才提示“发现新版本”，并只在对应主题卡片上显示更新按钮；更新必须是管理员点击并在确认后触发，替换主题目录时保留 `theme.<id>.*` 设置。
- 缓存策略：成功结果 6 小时；网络/接口失败 10 分钟；仓库没有正式 Release 1 小时且不视为错误。过期后下一次进入主题管理页自动检查。页面上的「检查更新」按钮调用 `POST /api/admin/themes/updates/check` 强制刷新全部可检查主题。
- GitHub API 超时、限流、返回异常或版本号无效时只在主题卡片上低调显示检查失败，不误报新版本，不影响主题列表与站点运行。
- 与 Mote 更新检查共用可选的 `MOTE_UPDATE_TOKEN` 提高 GitHub API 限额。
- 主题更新检查没有单独开关；如果不需要，可以忽略卡片提示，或限制进程访问 `api.github.com`。

接口：

```
GET  /api/admin/themes/updates
POST /api/admin/themes/updates/check
```

返回示例（`states` 以主题 ID 为键）：

```json
{
  "ok": true,
  "data": {
    "enabled": true,
    "states": {
      "folio": {
        "id": "folio",
        "repository": "usxs/mote-theme-folio",
        "current": "1.0.4",
        "latest": "1.0.5",
        "has_update": true,
        "relation": "update_available",
        "release_url": "https://github.com/usxs/mote-theme-folio/releases/tag/v1.0.5",
        "released_at": "2026-12-29T00:00:00Z",
        "checked_at": 1796551200,
        "error": ""
      }
    }
  }
}
```

`current` 与 `latest` 是不带 `v` 前缀的核心版本号；`relation` 可能为 `update_available`、`up_to_date`、`ahead`、`no_release` 或 `unknown`。`GET` 在缓存过期时自动检查并返回结果，`POST .../updates/check` 忽略缓存强制刷新（需要管理员会话与 CSRF，演示模式只读）。

## 为什么检测的是 usxs/mote

Mote 是专用仓库，更新源写死为上游，避免 fork 后误报别人的版本。如果你自行维护分支，可以在构建时修改 `cmd/mote/main.go` 里的 `defaultUpdateRepo`。
