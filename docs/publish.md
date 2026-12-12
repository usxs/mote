# 自动发布

`make publish` 把一次发布串成四步：

1. 跑测试、`go vet`、前端语法检查和敏感信息扫描。
2. 提交并推送 GitHub。
3. 通过 SSH 部署后端（Docker 镜像或二进制模式）。
4. 验证站点返回 200，并检查 SSR 与错误状态。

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
```

部署脚本的健康检查和版本校验默认使用：

- `https://www.example.com/healthz`
- `https://www.example.com/api/v1/version`

需要临时覆盖时设置 `MOTE_HEALTH_URL` / `MOTE_VERSION_URL`。

## 发布验收标准

### 1. 首屏 HTML 自包含

```bash
curl -s https://www.example.com/ | rg -n '<title>|post-card|article'
curl -s https://www.example.com/post/hello | rg -n '<title>|article-body'
```

响应里必须直接包含标题和正文，不能只有骨架屏或“加载中”。关闭 JavaScript 后页面仍然可读。

### 2. 错误状态真实

```bash
curl -i https://www.example.com/post/not-exist
curl -i https://www.example.com/
```

- 未知文章：`404`，`X-Robots-Tag: noindex`，页面不引用 `assets/app.js`。
- 私有站点公开页：`401`，同样 noindex。
- 数据库/后端不可用：`503` 或 Cloudflare `502/503/504`，不能返回 200 的错误页。

### 3. SEO 标签与状态一致

```bash
curl -s https://www.example.com/ | rg -n 'canonical|og:title|application/ld\+json'
curl -s https://www.example.com/sitemap.xml | head
```

canonical 必须指向当前规范域名；404/500 页面不应有 canonical。

### 4. 主题不接管首屏

浏览器 Network 面板中，首页和文章页不应出现用于渲染正文的 `/api/v1/posts` 请求。评论、搜索建议等交互请求可以存在，但不能替换 `#main` 或修改服务端注入的 title/meta。

### 5. 静态资源与配置

```bash
curl -s https://www.example.com/assets/config.js
curl -I https://www.example.com/assets/app.js
```

`config.js` 中的 `version` 应与部署版本一致；`assets/*` 使用长缓存，更新后必要时改文件名或加版本查询串。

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
