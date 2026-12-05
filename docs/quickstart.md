# 快速开始

## 方式一：Docker

```bash
docker run -d --name mote \
  -p 8787:8787 \
  -v mote-data:/data \
  -e TZ=Asia/Shanghai \
  ghcr.io/usxs/mote:latest
```

或用 Compose（仓库根目录的 `docker-compose.yml`）：

```bash
docker compose up -d
docker compose logs -f
```

首次启动日志会提示监听地址。打开 `http://<主机>:8787/`，会自动跳转到后台初始化向导（默认 `/admin/setup`，可由 `MOTE_ADMIN_PATH` 修改前缀）。

## 方式二：下载二进制

从 [Releases](https://github.com/usxs/mote/releases) 下载对应平台文件：

```bash
chmod +x mote-linux-amd64
MOTE_DATA_DIR=./data ./mote-linux-amd64
```

Windows PowerShell：

```powershell
$env:MOTE_DATA_DIR=".\data"
.\mote-windows-amd64.exe
```

默认监听 `:8787`。用 `MOTE_LISTEN=127.0.0.1:9000` 可改端口；用 `-listen` 参数也可以。

## 方式三：从源码

```bash
git clone https://github.com/usxs/mote.git
cd mote
CGO_ENABLED=0 go build -trimpath -o mote ./cmd/mote
MOTE_DATA_DIR=./data ./mote
```

需要 Go 1.27 或更高版本。

## 首次初始化

无论哪种方式启动，第一次打开网页都会进入四步向导：

1. **站点信息**：网站名、描述、Logo、前端域名、后端域名。
   - 同域部署时，两者都可以留空，系统会按当前访问地址推断。
   - 前后端分离时，前端域名填 Pages 域名，后端域名填 API 域名；CORS 会自动放行这两个来源。
2. **数据库**：选择 SQLite（默认，填数据目录即可）或 MySQL（主机、端口、库名、用户、密码）。可以先点「测试连接」。
3. **管理员**：用户名 3–32 位（字母、数字、`_ . -`），密码 8–128 位。完成后自动登录。
4. **前端**：下载 `mote-frontend.zip`，上传到 Cloudflare Pages；如果就用内置前端，直接点「完成」。

完成后：

- 公开站点：`/`
- 管理后台：默认 `/admin/`（可用 `MOTE_ADMIN_PATH` 修改；前后端分离部署时使用后端域名，如 `https://api.example.com/admin/`）
- 健康检查：`/healthz`
- 接口版本：`/api/v1/version`

## 初始化后的第一件事

1. 后台「设置」检查站点标题、每页文章数、评论审核策略。
2. 「导航管理」里编辑默认分组，把图标留空即可自动走 favicon。
3. 「文章」新建第一篇；「瞬间」发一条短内容。
4. 如果部署在公网，建议在反向代理层再加一层访问控制，或设置 `MOTE_SETUP_TOKEN` 后再暴露到公网。

!!! tip "数据目录"
    所有状态都在 `MOTE_DATA_DIR`（默认 `./data`）：`config.json`、`mote.db`、`uploads/`。备份这个目录即可。

## 下一步

- [部署到 Cloudflare Tunnel + Pages](deployment.md)
- [配置环境变量](configuration.md)
- [API 与 AI 前端提示词](api.md)
