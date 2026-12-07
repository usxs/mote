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

## 内网 HTTPS（可选）

Mote 可以在同一个端口同时接受 HTTPS 和 HTTP：TLS 握手直接由 Mote 处理，普通 HTTP 请求返回 308 跳转到 HTTPS。这样局域网可以访问 `https://192.168.100.1:8787/admin/`，Cloudflare Tunnel 仍可继续回源到 `http://127.0.0.1:8787`。

实现上有两个例外：

- `/healthz` 不跳转，避免 Docker healthcheck 因 308 失败。
- 带 `CF-Ray` 或 `CF-Connecting-IP` 的请求不跳转，保持 Tunnel 的 HTTP 回源不变。

> HTTP 跳转只是使用便利，不是访问控制。真正的访问控制靠端口绑定、防火墙和登录鉴权。

### 1. 生成局域网证书

在宿主机上执行（把 `192.168.100.1` 换成实际的内网地址）。下面的 `data/tls` 是相对路径；如果 `/data` 已经绑定到宿主机目录（例如 `/mnt/nvme0n1-4/mote/data`），直接在该目录下创建 `tls/`：

```bash
umask 077
mkdir -p data/tls && cd data/tls

# 本地 CA；已有 CA 可跳过
openssl genrsa -out ca-key.pem 4096
openssl req -x509 -new -nodes -key ca-key.pem -sha256 -days 3650 \
  -subj "/CN=Mote Local CA" \
  -addext "basicConstraints=critical,CA:TRUE" \
  -addext "keyUsage=critical,keyCertSign,cRLSign" \
  -out ca.pem

# 服务器证书
openssl genrsa -out key.pem 2048
openssl req -new -key key.pem -subj "/CN=192.168.100.1" -out server.csr
cat > server.ext <<'EOF'
subjectAltName=IP:192.168.100.1,IP:127.0.0.1,DNS:localhost
basicConstraints=critical,CA:FALSE
extendedKeyUsage=serverAuth
keyUsage=critical,digitalSignature,keyEncipherment
EOF
openssl x509 -req -in server.csr -CA ca.pem -CAkey ca-key.pem -CAcreateserial \
  -out cert.pem -days 825 -sha256 -extfile server.ext
rm server.csr server.ext

chown 10001:10001 . cert.pem key.pem
chmod 700 .
chmod 600 key.pem ca-key.pem
chmod 644 cert.pem ca.pem

# CA 私钥不要留在 Mote 数据目录里；续签时再移回来
if [ -f ca-key.pem ]; then mv ca-key.pem /root/mote-ca-key.pem; fi
```

`ca.pem` 需要安装到访问设备的信任列表（macOS：钥匙串访问 → 导入 → 始终信任），否则浏览器会提示自签名证书。`ca-key.pem` 是本地 CA 的根私钥，已移到 `/root`，不要放进 `/data`。

### 2. 挂载证书并启用

```yaml
services:
  mote:
    ports:
      - "127.0.0.1:8787:8787"       # Cloudflare Tunnel 回源
      - "192.168.100.1:8787:8787"   # 局域网 HTTPS
    volumes:
      - mote-data:/data
      - ./data/tls:/data/tls:ro
    environment:
      MOTE_TLS_CERT: /data/tls/cert.pem
      MOTE_TLS_KEY: /data/tls/key.pem
```

不要用 `"8787:8787"`，否则可能把 8787 暴露到 WAN。分别绑定 loopback 和局域网地址即可，Tunnel 仍走 `127.0.0.1`。

重启后验证：

```bash
curl -I http://192.168.100.1:8787/admin/    # 308，Location: https://...
curl -kI https://192.168.100.1:8787/admin/  # 200
curl -I http://127.0.0.1:8787/healthz       # 200
```

Cloudflare Tunnel 的 ingress 不需要改，继续指向 `http://127.0.0.1:8787`。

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
