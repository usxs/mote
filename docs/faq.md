# 常见问题

## 打不开 / 页面空白

**访问 `/` 被重定向到 `/setup`**：还没初始化，正常。完成向导后该入口会返回 404。

**访问 `/admin/` 白屏或返回 401**：确认后台入口是否改过，或是否设置了 `MOTE_ADMIN_PATH`。入口可以在 **设置 → 安全设置 → 管理员入口** 查看；改名后旧 `/admin/` 会直接返回 HTTP 401（不会跳转），应使用新入口。打开浏览器控制台看报错，常见原因是把 `data/` 目录错误地当静态站点部署，或反向代理只转发了 `/api`。后台路径必须由 Mote 进程提供。

**健康检查**：`curl http://localhost:8787/healthz` 应返回 `{"ok":true,...}`。如果失败，先看进程日志。

**Docker 起不来**：`docker logs mote`。数据目录权限问题常见于把宿主目录绑定挂载到 `/data` 但属主与容器用户不一致；改用命名卷，或在宿主机执行 `chown -R 10001:10001 ./data`。想用宿主机自己的低权限账户，可在 Compose 里加 `user: "<uid>:<gid>"`（用 `id -u` / `id -g` 查看）并把 `./data` 归属改成同一用户，详见 [部署文档 · 绑定挂载与目录权限](deployment.md#绑定挂载与目录权限)。

## 跨域请求失败

Mote 默认同源部署，页面、后台和 API 都在一个域名下，通常不会遇到 CORS。只有从其他域名调用 API 时才需要：

1. 确认后台「设置 → 站点域名」与浏览器访问的协议、域名、端口完全一致。
2. 其他来源填 `cors_origins`（逗号分隔，不要带路径）。
3. 修改站点域名后无需重新部署前端，刷新页面即可。

## 登录后写操作 403

写接口会校验 `Origin`/`Referer` 与后端同源或位于允许列表。以下情况会被拒绝：

- 用 curl 但没带 `Origin`：加上 `-H 'Origin: https://www.example.com'`（同源）或使用 `X-API-Key`。
- 反向代理改写了 `Host`，导致浏览器 Origin 与后端看到的不一致。
- 从其他域名调用管理接口：管理接口只接受 Cookie 同源写入；跨域脚本请用 API Key（只读场景）。

## 中文标题的 slug 为什么是 post-20261202-ab

`Slugify` 只保留 ASCII；中文标题无法直接生成有意义的英文 slug，于是回退为日期 + 随机后缀。建议在后台手动填写英文 slug（可留空则自动）。URL 中的中文并非不能工作，只是可读性和分享性差。

## 导航图标不显示

图标优先级：自定义 `icon` → 站点 `favicon.ico` → 名称首字。

- 很多站点没有 `/favicon.ico` 或返回 404，前端会自动回退到首字图标，这是预期行为。
- 想固定图标：在后台填完整 URL（推荐 32×32 或 SVG），或上传到媒体库后用 `/media/...`。
- `favicon` 由后端按 URL 推导，不发起探测请求；所以填了不一定存在，前端负责兜底。

## 评论提交后看不到

默认开启审核。到后台「评论」→「待审」通过即可；或在设置里关闭「评论审核」。被识别为 honeypot 的提交会被静默丢弃。

## 上传图片失败

- 上限 25MB（演示站为 10MB），支持 JPEG/PNG/GIF/WebP/AVIF。
- 反向代理的 `client_max_body_size` 要大于 25MB。
- 检查 `data/uploads` 写权限；Docker 用户确认卷权限。
- 返回 413 是请求体过大；返回 415 是类型不支持。

## 怎么备份和迁移

停服后复制整个 `data/`：

```bash
docker stop mote
docker run --rm -v mote-data:/data -v "$PWD":/backup alpine \
  tar czf /backup/mote-backup.tgz -C /data .
```

恢复时解压回同一路径，启动即可。SQLite 的 `-wal`/`-shm` 文件要一起复制，或先执行 `sqlite3 mote.db '.backup backup.db'`。

也可以在后台 **设置 → 系统 → 自动备份** 中配置定时备份、保留份数，以及可选的 WebDAV / S3 兼容存储自动上传与失败通知。远程备份包未加密，请使用 HTTPS 并确认存储服务可信。

## 能换数据库吗

可以在初始化时选 SQLite 或 MySQL，但**运行中不提供自动迁移**。已有内容要换库，需要自行导出/导入。初始化向导只在未初始化时可用。

## 如何升级

```bash
docker pull ghcr.io/usxs/mote:latest && docker compose up -d
```

或替换二进制重启。启动自动迁移；升级前备份。后台更新横幅只提示，不会自动升级。

## 忘记管理员密码

没有找回邮件，但不需要手改数据库。停服后运行：

```bash
mote admin set-password --data-dir ./data --stdin
```

按提示输入新密码即可；命令会同时注销该管理员的全部后台会话。忘记 2FA 设备时可用 `mote admin disable-2fa --data-dir ./data` 关闭两步验证。Docker 部署可运行 `docker exec -it mote mote admin set-password --data-dir /data --stdin`（容器名以实际部署为准）。

## 支持多用户 / 多站点吗

当前是单管理员、单站点。API Key 用于机器访问，不提供多用户权限体系。

## 为什么没有评论邮件通知 / 对象存储 / Redis

这是有意的取舍：保持单个后端进程、零外部依赖。需要这些能力时，建议在反向代理层或独立服务里做，而不是让核心变重。

## 前端可以完全自定义吗

可以。前端主题是独立于后端的静态文件目录，调用同源 `/api/v1`，放在主题目录后由后台热切换即可，无需重新构建或升级后端。官方主题 **Mote Folio** 在 [usxs/mote-theme-folio](https://github.com/usxs/mote-theme-folio) 单独维护；也可以直接修改官方主题或让 AI 按 `/api/v1/ai-prompt.md` 生成一套，打包 `.zip` 后在后台 **系统 → 主题管理** 安装或更新。站点域名、分页和页脚等站点级设置在后台维护，不需要改前端代码。

## 数据目录可以放在网络盘吗

SQLite 不建议放 NFS/SMB：文件锁与 WAL 在网络文件系统上不可靠。可以用本地盘 + 定期备份。MySQL 模式下 `uploads/` 仍建议本地盘。

## 项目为什么叫 Mote

一个很小的粒子，也可以指「尘埃」。轻、可组合、不喧宾夺主。
