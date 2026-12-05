# 部署指南

Mote 支持两种典型拓扑，也可以混合使用。

## 拓扑 A：小主机 + Cloudflare Tunnel + Pages（推荐）

```
浏览器 → Cloudflare (Pages, 静态前端)
              │  /api/v1、/feed.xml 等
              ▼
        Cloudflare Tunnel
              │
        Mote (:8787, 小主机)
```

优点：家庭宽带/小主机不需要公网 IP，不需要在路由器开端口，Cloudflare 负责 TLS 和 CDN。

### 1. 启动 Mote

```bash
docker run -d --name mote --restart unless-stopped \
  -p 127.0.0.1:8787:8787 \
  -v mote-data:/data \
  -e TZ=Asia/Shanghai \
  ghcr.io/usxs/mote:latest
```

只绑定 `127.0.0.1`，让 Tunnel 访问本机，避免暴露到局域网。

### 2. 创建 Tunnel

在 Cloudflare Zero Trust → Networks → Tunnels 新建隧道，添加 Public Hostname：

| 字段 | 值 |
| --- | --- |
| Subdomain | `api` |
| Domain | `example.com` |
| Service | `http://localhost:8787` |

保存后应能访问 `https://api.example.com/healthz`。

### 3. 初始化并生成前端包

打开 `https://api.example.com/`，向导中：

- 前端域名：`https://blog.example.com`
- 后端域名：`https://api.example.com`
- 数据库：SQLite
- 管理员：自行设置

最后一步下载 `mote-frontend.zip`。

### 4. 部署到 Cloudflare Pages

**手动上传**：Cloudflare Dashboard → Workers & Pages → Create → Pages → Upload assets，把 ZIP 解压后上传整个目录。

**命令行**：

```bash
unzip mote-frontend.zip -d mote-frontend
npx wrangler pages deploy mote-frontend --project-name mote-blog
```

ZIP 内已包含 `functions/_middleware.js`（把公开页面、`/feed.xml`、sitemap/robots 和 `/media/*` 反代到后端）和 `assets/config.js`（`apiBase` 指向后端域名）。以后改域名时，重新在向导/设置页下载即可。

如果需要把「测试 → GitHub → Docker 后端 → 快照 → Pages」串起来，使用仓库自带的
[自动发布](publish.md)（`make publish`）。

### 5. 绑定自定义域

Pages 项目 → Custom domains → 添加 `blog.example.com`。Cloudflare 自动签发证书。

### 6. 更新内容

后台始终由后端域名提供，默认路径 `/admin/`；设置 `MOTE_ADMIN_PATH` 后请使用自定义前缀，旧 `/admin` 不会跳转。前端只负责展示。前后端分离时请访问后端域名下的后台入口（如 `https://api.example.com/admin/`），不要使用 Pages 域名下的同名路径（Pages 中间件不会反代该路径，会直接返回 404）。发布文章后前端刷新即可，无需重新部署 Pages（除非改了站点域名或前端模板）。

### 7. SEO、Sitemap 与 Robots

同一个二级域访问时，后端会为首页、文章、页面和列表页直接注入 title、description、canonical、Open Graph、Twitter Card 与 JSON-LD。

前后端分离时：

- 在后台「设置 → SEO 设置」把 **Canonical 域名** 填成 `https://blog.example.com`，否则 canonical 和 sitemap 可能指回后端域名。
- 生成的 Pages 包会在 `functions/_middleware.js` 中把公开页面、`/feed.xml`、`/sitemap.xml`、`/sitemap/{n}.xml`、`/robots.txt` 和 `/media/*` 反代到后端 `apiBase`。Cloudflare Pages 不支持 `_redirects` 对站外 URL 的 200 反代，因此不要删除该 Functions 目录。
- 中间件回源后，文章页会直接返回后端渲染的标题、正文、canonical 与正确的 404 状态；Pages 的静态 `index.html` 只作为离线兜底。预览域名（`*.pages.dev`）会额外返回 `X-Robots-Tag: noindex`。

## 拓扑 B：Nginx 反代 + Cloudflare

```
浏览器 → Cloudflare (代理 api.example.com) → Nginx (443) → Mote (127.0.0.1:8787)
```

Nginx 示例：

```nginx
server {
    listen 443 ssl http2;
    server_name api.example.com;

    ssl_certificate     /etc/ssl/cloudflare/api.example.com.pem;
    ssl_certificate_key /etc/ssl/cloudflare/api.example.com.key;

    client_max_body_size 30m;   # 媒体上传上限 25MB，留一点余量

    location / {
        proxy_pass http://127.0.0.1:8787;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_read_timeout 120s;
    }
}
```

要点：

- `Host` 必须传到后端，否则 Origin 校验和生成的绝对地址会不对。
- `X-Forwarded-Proto https` 让安全 Cookie 正确启用。
- 上传请求体上限要大于 25MB。
- Cloudflare 代理开启后，后端会优先读取 `CF-Connecting-IP` 作为客户端 IP。

如果前端也放在同一域名（例如 `/` 由 Mote 托管），不需要 Pages，也不需要额外 CORS 配置。

## Docker Compose 与 MySQL

默认 SQLite 足够个人站点使用。需要 MySQL 时：

```yaml
services:
  mote:
    image: ghcr.io/usxs/mote:latest
    restart: unless-stopped
    ports: ["8787:8787"]
    volumes: ["mote-data:/data"]
    environment:
      MOTE_DB_DRIVER: mysql
      MOTE_DB_DSN: "mote:password@tcp(mysql:3306)/mote?charset=utf8mb4&parseTime=false&loc=Local"
    depends_on: [mysql]

  mysql:
    image: mysql:8.4
    restart: unless-stopped
    environment:
      MYSQL_DATABASE: mote
      MYSQL_USER: mote
      MYSQL_PASSWORD: password
      MYSQL_ROOT_PASSWORD: change-me
    volumes: ["mysql-data:/var/lib/mysql"]

volumes:
  mote-data:
  mysql-data:
```

注意：

- 库字符集需为 `utf8mb4`，排序规则建议 `utf8mb4_unicode_ci`。
- 先建库和用户，Mote 只负责建表与迁移。
- MySQL 模式下 `data/uploads` 仍然是本地目录，媒体文件不进数据库。

## 升级

```bash
docker pull ghcr.io/usxs/mote:latest
docker compose up -d
```

或替换二进制后重启。启动时会自动执行数据库迁移；跨版本升级前仍建议备份 `data/`。后台右上角的更新横幅只做提示，不会自动升级。

## 安全清单

- [ ] 用 HTTPS（Cloudflare 或 Nginx）。
- [ ] 不要把 `data/` 暴露为静态目录；媒体只经 `/media/`。
- [ ] 公网初始化时设置 `MOTE_SETUP_TOKEN`。
- [ ] 管理员使用长密码；后台「设置 → 登录设备」可踢掉其他会话。
- [ ] 反向代理层限制请求体大小与超时。
- [ ] 定期备份 `data/`。
