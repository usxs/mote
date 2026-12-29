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

首次启动日志会提示监听地址。打开 `http://<主机>:8787/`，会自动跳转到固定初始化入口 `/setup`；该入口与 `MOTE_ADMIN_PATH` 无关，初始化完成后返回 404。

Docker 镜像已内置与本次镜像构建同期固定版本的官方主题（构建时解析一次最新稳定主题），首次启动会预置到容器内 `/themes`；如需持久化或自行管理主题，可额外挂载 `-v mote-themes:/themes`。

## 方式二：下载完整包

从 [Releases](https://github.com/usxs/mote/releases) 下载对应平台的完整包，包内已包含后端二进制与官方主题 `themes/folio/`：

```bash
tar xzf mote-<version>-linux-amd64-bundle.tar.gz
cd mote-<version>-linux-amd64-bundle
./mote
```

Windows PowerShell：

```powershell
Expand-Archive -Path mote-<version>-windows-amd64-bundle.zip -DestinationPath .
cd mote-<version>-windows-amd64-bundle
.\mote.exe
```

升级时只替换二进制，保留 `themes/` 与数据目录（默认 `./data`）。

如果只需要裸二进制，可以单独下载 Release 中的裸二进制，再用内置命令下载并安装官方主题（默认主题目录解析与服务端一致：`MOTE_THEMES_DIR` > 可写程序同级 `themes/` > 数据目录 `themes/`）：

```bash
chmod +x mote-linux-amd64
./mote-linux-amd64 theme install
MOTE_DATA_DIR=./data ./mote-linux-amd64
```

Windows 运行 `mote.exe theme install`。离线时可先从 Releases 下载 `folio.zip`，再执行 `mote theme install --file folio.zip`；`--dest DIR` 可指定主题根目录（安装到 `DIR/<theme-id>`），`--file` 与 `--dest` 同样适用于任意合法主题 ID 的本地主题包。

后端不再内嵌默认主题，裸二进制部署必须准备主题；没有可用主题时公开页面返回 503，后台仍可上传和管理主题。`scripts/fetch-theme.sh` 保留在源码仓库，用于本地开发、从源码运行或维护者脚本。

默认监听 `:8787`。用 `MOTE_LISTEN=127.0.0.1:9000` 可改端口；用 `-listen` 参数也可以。

## 方式三：从源码

```bash
git clone https://github.com/usxs/mote.git
cd mote
CGO_ENABLED=0 go build -trimpath -o mote ./cmd/mote
bash scripts/fetch-theme.sh --dest themes
MOTE_DATA_DIR=./data ./mote
```

需要 Go 1.27 或更高版本。首次运行前请安装官方主题（或手动放到 `themes/`）。

## 首次初始化

无论哪种方式启动，第一次打开网页都会进入四步向导：

1. **站点信息**：网站名、描述、Logo。站点域名默认使用当前访问地址，之后可在后台设置中修改。
2. **数据库**：选择 SQLite（默认，填数据目录即可）或 MySQL（主机、端口、库名、用户、密码）。可以先点「测试连接」。
3. **管理员**：用户名 3–32 位（字母、数字、`_ . -`），密码至少 8 个字符、最多 72 字节（一个中文字符约占 3 字节）。向导会创建管理员并自动登录，然后进入主题步骤。
4. **主题**：已有可用主题（Docker 镜像、安装脚本或完整包预置的 Mote Folio）时自动完成并跳过；没有主题时可一键安装官方主题 Mote Folio，或上传本地 `.zip` 主题包（最大 30MB，支持离线，安装后自动启用），完成后跳转公开首页 `/`。也可以显式选择暂时跳过，向导会提示公开页面在安装主题前返回 503，完成后跳转后台主题管理页继续安装。

向导完成主题步骤（或选择暂时跳过）时调用 `POST /api/setup/complete` 真正完成初始化，`/setup` 随即失效，登录页也不会再显示初始化链接；在此前刷新 `/setup` 会继续停留在主题步骤。如果忘记管理员密码，使用 `mote admin set-password --data-dir <数据目录> --stdin` 重置，无需重新初始化或手改数据库。

完成后：

- 公开站点：`/`
- 管理后台：默认 `/admin/`（可用 `MOTE_ADMIN_PATH` 修改）
- 健康检查：`/healthz`
- 接口版本：`/api/v1/version`

## 初始化后的第一件事

1. 后台「设置」检查站点标题、每页文章数、评论审核策略。
2. 「导航管理」里编辑默认分组，把图标留空即可自动走 favicon。
3. 「文章」新建第一篇；「瞬间」发一条短内容。
4. 如果部署在公网，建议在反向代理层再加一层访问控制，或设置 `MOTE_SETUP_TOKEN` 后再暴露到公网。

!!! tip "数据目录"
    数据状态在 `MOTE_DATA_DIR`（默认 `./data`）：`config.json`、`mote.db`、`uploads/`；前台主题位于主题目录（`MOTE_THEMES_DIR`、程序同级 `themes/`，或数据目录下的 `themes/`）。升级前请同时备份数据目录与主题目录。

## 下一步

- [部署到 Cloudflare Tunnel（单域名）](deployment.md)
- [配置环境变量](configuration.md)
- [API 与 AI 前端提示词](api.md)
