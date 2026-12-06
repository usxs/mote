# 自动发布

`make publish` 把一次发布串成四步：

1. 跑测试、`go vet`、前端语法检查和敏感信息扫描。
2. 提交并推送 GitHub。
3. 通过 SSH 部署后端（Docker 镜像或二进制模式）。
4. 验证 `https://www.example.com/` 返回 200。

仓库内的 `frontend/snapshot.json` 是脱敏空快照，发布脚本不会从生产站点刷新它，也不会把它提交进仓库。需要完整离线兜底的部署，可在自己的构建环境中单独运行 `make snapshot`，只保留在本地构建产物中。

生产形态是单域名：`www.example.com → Cloudflare Tunnel → Mote`。页面、后台、API、媒体和 RSS 由同一个进程提供，没有独立的前端部署步骤。

## 配置

复制 `.env.deploy.example` 为 `.env.deploy`（不要提交），填写：

```bash
MOTE_SITE_URL=https://www.example.com
MOTE_SSH_HOST=192.168.100.1
MOTE_SSH_USER=root
MOTE_SSH_KEY=/absolute/path/to/deploy_key
MOTE_DEPLOY_MODE=image   # 或 binary
```

脚本会依次读取 `~/.config/mote/deploy.conf` 和仓库根目录的 `.env.deploy`。

## 常用命令

```bash
make publish MSG="feat: ..."   # 测试、推送、部署、验证
make deploy-backend            # 只部署后端
make snapshot BASE=https://www.example.com
```

部署脚本的健康检查和版本校验默认使用：

- `https://www.example.com/healthz`
- `https://www.example.com/api/v1/version`

需要临时覆盖时设置 `MOTE_HEALTH_URL` / `MOTE_VERSION_URL`。

## 部署模式

### image

GitHub Actions 在每次推送到 `main` 时构建 `ghcr.io/usxs/mote:sha-<commit>`。部署脚本在远端拉取该镜像、重建容器，然后做健康检查。

### binary

脚本本地交叉编译 Linux 二进制，上传到远端，用基础镜像构建一个替换镜像，再重建容器。适合没有镜像仓库或想快速回滚的场景。

两种模式都保留 `docker-compose.yml` 备份，健康检查失败会自动回滚。

## 安全

- `.env.deploy` 权限设为 `600`，不要提交。
- `scripts/check-secrets.sh` 会在提交前后各扫描一次。
- SSH 建议使用专用密钥，并限制到部署用户/主机。
- 发布前确认生产 `data/` 已备份；数据库迁移会在启动时自动执行。
