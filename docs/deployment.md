# 部署指南

Mote 采用单域名同源架构：页面、管理后台、开放 API、媒体和 RSS 都由同一个进程、同一个域名提供。生产环境推荐用 Cloudflare Tunnel 把本机 `8787` 暴露为 `www.example.com`。

## 推荐拓扑：Cloudflare Tunnel + 单域名

```
浏览器 → https://www.example.com
              │
        Cloudflare Tunnel
              │
        Mote (127.0.0.1:8787)
```

优点：家庭宽带/小主机不需要公网 IP，不需要在路由器开端口，Cloudflare 负责 TLS 和 CDN；不需要 Pages，也没有跨域配置。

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
| Subdomain | `www` |
| Domain | `example.com` |
| Service | `http://localhost:8787` |

保存后应能访问 `https://www.example.com/healthz`。

apex 域名（`example.com`）建议用 Cloudflare Redirect Rule 301 到 `https://www.example.com`，并开启 Always Use HTTPS。

### 3. 初始化

打开 `https://www.example.com/`，向导只有三步：

1. 站点信息：网站名、描述、Logo；站点域名自动使用当前访问地址。
2. 数据库：SQLite 或 MySQL。
3. 管理员：创建后直接进入后台。

站点域名之后可在后台「设置 → 站点域名」修改。它用于 canonical、Open Graph、RSS、sitemap 和 WebAuthn；必须是完整的 `http(s)://域名[:端口]`，不要带路径。

### 4. 更新内容

后台默认在 `/admin/`；可以在安全设置中修改入口，或用 `MOTE_ADMIN_PATH` 指定并锁定。旧入口由后端直接返回 401，不会跳转。发布文章后刷新页面即可，不需要重新部署任何前端。

### 5. SEO、Sitemap 与 Robots

Mote 会为首页、文章、页面和列表页直接注入 title、description、canonical、Open Graph、Twitter Card 与 JSON-LD；`/sitemap.xml`、`/robots.txt`、`/feed.xml` 也由同一个域名提供。

非公开主机名（例如仍保留的旧 API 域名或临时预览域名）会自动返回 `X-Robots-Tag: noindex, nofollow`，`robots.txt` 输出 `Disallow: /`，不会和主站争收录。

## Nginx 反代 + Cloudflare

```
浏览器 → Cloudflare (代理 www.example.com) → Nginx (443) → Mote (127.0.0.1:8787)
```

Nginx 示例：

```nginx
server {
    listen 443 ssl http2;
    server_name www.example.com;

    ssl_certificate     /etc/ssl/cloudflare/www.example.com.pem;
    ssl_certificate_key /etc/ssl/cloudflare/www.example.com.key;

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

## Docker Compose 与 MySQL

默认 SQLite 足够个人站点使用。需要 MySQL 时：

```yaml
services:
  mote:
    image: ghcr.io/usxs/mote:latest
    restart: unless-stopped
    ports: ["127.0.0.1:8787:8787"]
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
