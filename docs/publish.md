# 自动发布

`make publish` 把一次本地更新按固定顺序发布到 GitHub、Docker 生产环境和
Cloudflare Pages：

```
测试 / 密钥扫描
      │
      ▼
git commit + push main
      │
      ▼
GitHub Actions 构建镜像 ghcr.io/usxs/mote:sha-<commit>
      │
      ▼
SSH 到 192.168.100.1：docker pull + compose up -d
      │
      ▼
从生产 API 生成 frontend/snapshot.json
      │
      ▼
构建 dist/pages 并用 Wrangler 上传到 Cloudflare Pages
      │
      ▼
检查首页 HTTP 状态
```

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
- `MOTE_DIR`（可留空，脚本会从容器 label 自动探测 Compose 目录）
- `CLOUDFLARE_API_TOKEN`
- `CLOUDFLARE_ACCOUNT_ID`

### 2. SSH 到生产主机

生产 Mote 运行在局域网主机 `192.168.100.1:8787`，由 Cloudflare Tunnel
`mote-api` 回源。发布脚本只通过 SSH 执行 `docker pull` 和
`docker compose up -d`，不会暴露 Docker socket 或 SSH 到公网。

需要满足：

1. 本机公钥已加入目标主机的 `authorized_keys`。
2. 目标主机有 Docker 和 Docker Compose v2。
3. 目标主机上的 Compose 项目容器名为 `mote`，或显式设置 `MOTE_DIR`。
4. 目标主机能拉取 GHCR 镜像；若镜像是私有的，先在主机上
   `docker login ghcr.io`。公开仓库也可以把 package 设为 Public：
   GitHub → 你的头像 → Packages → `mote` → Package settings →
   Change visibility → Public。

可以先用下面的命令验证，成功后再发布：

```bash
ssh -i /path/to/key root@192.168.100.1 'docker compose version && docker ps --filter name=mote'
```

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

### 4. GitHub 镜像构建

`.github/workflows/image.yml` 在每次推送 `main` 时构建：

```
ghcr.io/usxs/mote:latest
ghcr.io/usxs/mote:sha-<完整 commit SHA>
```

发布脚本等待精确的 `sha-<commit>` 镜像出现后再部署，避免 `latest` 还没
更新就重启容器。该 workflow 使用仓库自带的 `GITHUB_TOKEN` 推送 GHCR，
不需要额外 secret。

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
3. `git add -A`，有改动则提交。
4. 推送到 `origin main`；默认 SSH 失败时自动改用
   `ssh.github.com:443`。
5. 等待 `image` workflow 构建并部署 Docker 后端。
6. 从 `https://api.starspace.cc/api/v1/snapshot` 更新
   `frontend/snapshot.json`，有变化则提交并推送。
7. 构建 `dist/pages` 并上传到 Cloudflare Pages。
8. 检查首页是否返回 200。

## 分步执行

```bash
make pages            # 只构建 dist/pages
make deploy-backend   # 只更新 Docker 后端
make deploy-pages     # 只构建并上传 Pages
make snapshot BASE=https://api.starspace.cc
```

### Pages 构建目录

`tools/pagesbundle` 会：

- 复制 `frontend/`，但排除本地 `config.js`；
- 生成 `assets/config.js`；
- 尝试从 `/api/v1/snapshot` 下载最新快照，失败时保留
  `frontend/snapshot.json`；
- 补齐 `_redirects`、`_headers`、`functions/_middleware.js`。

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
| `Permission denied (publickey,password)` | 确认公钥已写入目标主机，或设置 `MOTE_SSH_KEY`；当前 root/xingyu 的旧密钥都被拒绝，需要重新授权 |
| 等待镜像超时 | 打开 GitHub Actions 的 `image` workflow，确认构建成功、GHCR 包可见 |
| `docker compose` 找不到 | 目标主机安装 Compose v2，或设置 `MOTE_DIR` |
| Pages 401/403 | 检查 `CLOUDFLARE_API_TOKEN` 是否有 Pages Edit 权限，账号 ID 是否正确 |
| Pages 部署成功但内容旧 | 确认 Wrangler 上传的是 `dist/pages`；浏览器缓存可强刷 |
| 快照仍是旧内容 | 后端 `/api/v1/snapshot` 是否 200；`make snapshot BASE=...` 手动重试 |
