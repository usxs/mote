# 更新检查

Mote 自带一个「后端有新版才提醒」的功能，不依赖第三方服务。

## 行为

- 后台每隔 6 小时请求：

  ```
  GET https://api.github.com/repos/usxs/mote/releases/latest
  ```

- 把 `tag_name` 与当前二进制版本做语义化比较（正确处理 `v` 前缀、预发布、构建元数据）。
- 仅当远端版本 **严格高于** 当前版本时，`has_update` 为 `true`，后台顶部出现横幅，链接到 Release 页面。
- 当前版本由构建时的 `-ldflags` 注入；开发构建显示 `0.1.0-dev`，不会误报。
- 全程只读：不下载、不执行、不写文件；失败只记录错误，不影响任何功能。
- 结果缓存 6 小时；后台「检查更新」按钮可强制刷新。

## 配置

| 变量 | 作用 |
| --- | --- |
| `MOTE_UPDATE_TOKEN` | 可选 GitHub Token，仅用于提高 API 限额（未认证 60 次/小时/IP） |

关闭提醒：目前没有单独开关，可以把网络出口对 `api.github.com` 的访问禁用，或忽略横幅。后续版本会加 `site.update_check` 设置项。

## 接口

```
GET  /api/admin/update
POST /api/admin/update/check
```

返回：

```json
{
  "ok": true,
  "data": {
    "enabled": true,
    "state": {
      "repo": "usxs/mote",
      "current": "0.1.0",
      "latest": "0.2.0",
      "has_update": true,
      "release_url": "https://github.com/usxs/mote/releases/tag/v0.2.0",
      "release_notes": "...",
      "released_at": "2026-12-01T00:00:00Z",
      "checked_at": "2026-12-02T12:00:00Z",
      "error": ""
    }
  }
}
```

- 仓库没有 Release 时返回 `latest` 为空、`has_update=false`，不视为错误。
- GitHub 限流（403/429）会写进 `error`，下次自动重试。

## 升级方式

更新检查只负责提醒，升级仍然是手动的：

```bash
# Docker
docker pull ghcr.io/usxs/mote:latest
docker compose up -d

# 二进制
# 下载新版本，替换文件，重启
```

升级前备份 `data/`。启动时会自动迁移数据库；迁移只增不删，但跨大版本仍建议先备份。

## 为什么检测的是 usxs/mote

Mote 是专用仓库，更新源写死为上游，避免 fork 后误报别人的版本。如果你自行维护分支，可以在构建时修改 `cmd/mote/main.go` 里的 `defaultUpdateRepo`。
