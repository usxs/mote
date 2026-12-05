# 自动发布

`make publish` 把一次本地更新按固定顺序发布到 GitHub、Docker 生产环境和
Cloudflare Pages：

```
测试 / 密钥扫描
      │
      ▼
从当前生产 API 生成 frontend/snapshot.json
      │
      ▼
git commit + push main（代码 + 快照）
      │
      ▼
部署 Docker 后端（image 或 binary 模式）
      │
      ▼
构建 dist/pages 并用 Wrangler 上传到 Cloudflare Pages
      │
      ▼
检查首页 HTTP 状态
```

后端有两种传输方式，由 `.env.deploy` 的 `MOTE_DEPLOY_MODE` 决定：

- `image`（默认）：等待 GitHub Actions 构建 `ghcr.io/usxs/mote:sha-<commit>`，
  然后 SSH 到主机 `docker pull` 并重建容器。
- `binary`：本机交叉编译 Linux 二进制，`scp` 到主机，在主机上以现有
  基础镜像构建新镜像并切换 Compose。适合 192.168.100.1 这种没有
  镜像仓库登录、但已有 `mote:0.4.6` 基础镜像的小主机。

任何一步失败都会停止，旧容器和旧 Pages 部署保持在线。

## 一次性配置

### 1. 本地发布配置

```bash
cp .env.deploy.example .env.deploy
chmod 600 .env.deploy
```

`.env.deploy` 已被 `.gitignore` 忽略，不能提交。至少填写：

- `MOTE_SSH_HOST`、`MOTE_SSH_USER`、`MOTE_SSH_PORT`
- `MOTE_SSH_KEY`（推荐）或确保 ssh-agent 里有已授权到主机的密钥
- `MOTE_DIR`（默认 `/opt/mote`）
- `MOTE_DEPLOY_MODE`（`image` 或 `binary`）
- `CLOUDFLARE_API_TOKEN`
- `CLOUDFLARE_ACCOUNT_ID`

binary 模式还需要：

- `MOTE_BASE_IMAGE`：主机上已有的基础镜像，例如 `mote:0.4.6`
- `MOTE_VERSION`：写入二进制的版本号，例如 `0.4.9`
- `MOTE_REMOTE_DATA_DIR`：生产数据目录，发布前会打 tar 快照
- `MOTE_TARGET_ARCH`：默认 `auto`，根据远程 `uname -m` 选择 `amd64`/`arm64`

本机 192.168.100.1 的 binary 配置示例（密钥路径按实际填写）：

```bash
MOTE_DEPLOY_MODE=binary
MOTE_BASE_IMAGE=mote:0.4.6
MOTE_VERSION=0.4.9
MOTE_SSH_HOST=192.168.100.1
MOTE_SSH_USER=root
MOTE_SSH_PORT=22
MOTE_SSH_KEY=/Users/xingyu/Desktop/Web/.deploy/mote_deploy
MOTE_DIR=/opt/mote
MOTE_REMOTE_DATA_DIR=/mnt/nvme0n1-4/mote/data
MOTE_REMOTE_BACKUP_DIR=/opt/mote/backups
```

### 2. SSH 到生产主机

生产 Mote 运行在局域网主机 `192.168.100.1:8787`，由 Cloudflare Tunnel
`mote-api` 回源。发布脚本只通过 SSH 执行 Docker 命令，不会暴露 Docker
socket 或 SSH 到公网。

需要满足：

1. 本机公钥已加入目标主机的 `authorized_keys`。OpenWrt/Dropbear 主机
   通常读取 `/etc/dropbear/authorized_keys`，不是 `/root/.ssh/authorized_keys`。
2. 目标主机有 Docker 和 Docker Compose v2。
3. 目标主机上的 Compose 项目容器名为 `mote`，或显式设置 `MOTE_DIR`。
4. image 模式要求目标主机能拉取 GHCR 镜像；binary 模式只要求基础镜像
   已存在。

可以先用下面的命令验证，成功后再发布：

```bash
ssh -i /path/to/key root@192.168.100.1 'docker compose version && docker ps --filter name=mote'
```

binary 模式每次会：

1. 交叉编译 `linux/<arch>` 静态二进制；
2. 备份数据目录和 `docker-compose.yml`；
3. 上传二进制并在主机上构建 `mote:<version>-<commit>`；
4. 切换 Compose 的 `image:` 并 `docker compose up -d --force-recreate`；
5. 健康检查失败时自动恢复旧 Compose 文件并重启旧镜像。

### 3. Cloudflare API Token

Cloudflare Dashboard → My Profile → API Tokens → Create Token，权限至少包含：

- Account → Cloudflare Pages → Edit（`Account · Cloudflare Pages: Edit`）
- Account → Account Settings → Read（可选，Wrangler 用于校验账号）

把 token 写入 `.env.deploy` 的 `CLOUDFLARE_API_TOKEN`。不要把 token 写进
仓库、README 或 GitHub Actions 的明文配置。

也可以跳过 token，改用本机 Wrangler 登录：

```bash
npx wrangler login
make deploy-pages
```

`deploy-pages.sh` 会检测登录状态；CI 或无人值守环境仍建议使用 API Token。
macOS 本机可以把 token 存入 Keychain，避免在磁盘上保存明文：

```bash
security add-generic-password -U -s mote-cloudflare-pages -a token -w "$CLOUDFLARE_API_TOKEN"
security add-generic-password -U -s mote-cloudflare-pages -a account_id -w "$CLOUDFLARE_ACCOUNT_ID"
```

`scripts/deploy-pages.sh` 在环境变量和 `.env.deploy` 都没有 token 时会读取
这两个 Keychain 条目。`scripts/publish.sh` 还会读取用户级配置
`~/.config/mote/deploy.conf`（不在仓库内），适合放主机、SSH 密钥路径等
非敏感的本机默认值；`.env.deploy` 优先于它。

### 4. GitHub 镜像构建（image 模式）

`.github/workflows/image.yml` 在每次推送 `main` 时构建：

```
ghcr.io/usxs/mote:latest
ghcr.io/usxs/mote:sha-<完整 commit SHA>
```

image 模式会等待精确的 `sha-<commit>` 镜像出现后再部署，避免 `latest`
还没更新就重启容器。该 workflow 使用仓库自带的 `GITHUB_TOKEN` 推送
GHCR，不需要额外 secret。binary 模式不依赖这个 workflow。

## 日常发布

```bash
make publish MSG="feat: 首页增加离线提示"
```

或者：

```bash
./scripts/publish.sh "fix: ..."
```

发布脚本会：

1. 运行 `go test ./...`、`go vet ./...`、`node --check frontend/assets/app.js`。
2. 扫描敏感文件、私钥、Cloudflare token、GitHub token。
3. 从当前生产 API 更新 `frontend/snapshot.json`；失败时保留旧快照。
4. `git add -A`，有改动则提交。
5. 推送到 `origin main`；默认 SSH 失败时自动改用
   `ssh.github.com:443`。
6. 按 `MOTE_DEPLOY_MODE` 部署 Docker 后端（image 模式会等待 workflow）。
7. 构建 `dist/pages` 并上传到 Cloudflare Pages。
8. 检查首页是否返回 200。

快照在部署新后端之前生成，因此一次发布只产生一个提交，后端和 Pages
使用同一个 commit。首次部署、生产 API 还没有 `/api/v1/snapshot` 时，
会保留旧快照并继续；升级后再次发布即可刷新。

## 分步执行

```bash
make pages            # 只构建 dist/pages
make deploy-backend   # 只更新 Docker 后端
make deploy-pages     # 只构建并上传 Pages
make snapshot BASE=https://api.starspace.cc
```

### Pages 构建目录

`deploy-pages.sh` 会从 `dist/pages` 目录内运行 Wrangler，确保
`functions/_middleware.js` 一并打包，公开页面、`/feed.xml`、
`/sitemap.xml`、`/robots.txt` 与 `/media/*` 由 Pages Functions 反代到后端。

`tools/pagesbundle` 会：

- 复制 `frontend/`，但排除本地 `config.js`；
- 生成 `assets/config.js`；
- 尝试从 `/api/v1/snapshot` 下载最新快照，失败时保留
  `frontend/snapshot.json`；
- 补齐 `_headers`、`functions/_middleware.js`；不再生成 SPA 回退的 `_redirects`。

产物在 `dist/pages`，可直接用 Wrangler 上传，也可以在 Cloudflare
Dashboard 手工上传。

## 敏感信息规则

以下内容永远不提交：

- `.env.deploy`、`.env`、`.deploy/`
- SSH 私钥、`*.pem`、`*.key`
- `CLOUDFLARE_API_TOKEN`
- `frontend/config.js`、`frontend/assets/config.js`

`.gitignore` 已覆盖这些路径；`scripts/check-secrets.sh` 还会在发布前扫描
文件内容和新增 diff。它只是最后一道保险，提交前仍应人工检查
`git diff --cached`。

## 故障排查

| 现象 | 处理 |
| --- | --- |
| `Permission denied (publickey,password)` | 确认公钥已写入目标主机（Dropbear 常用 `/etc/dropbear/authorized_keys`），或设置 `MOTE_SSH_KEY` |
| 等待镜像超时 | 仅 image 模式；打开 GitHub Actions 的 `image` workflow，确认构建成功、GHCR 包可见 |
| binary 模式找不到基础镜像 | 在主机上 `docker images` 确认 `MOTE_BASE_IMAGE` 存在，或改成实际标签 |
| binary 模式构建后容器起不来 | 看 `docker logs --tail 100 mote`；脚本已自动回滚 Compose，旧镜像应仍在 |
| `docker compose` 找不到 | 目标主机安装 Compose v2，或设置 `MOTE_DIR` |
| Pages 401/403 | 检查 `CLOUDFLARE_API_TOKEN` 是否有 Pages Edit 权限，账号 ID 是否正确 |
| Pages 部署成功但内容旧 | 确认 Wrangler 上传的是 `dist/pages`；浏览器缓存可强刷 |
| 快照仍是旧内容 | 后端 `/api/v1/snapshot` 是否 200；`make snapshot BASE=...` 手动重试 |
