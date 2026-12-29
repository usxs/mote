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
  -v mote-themes:/themes \
  -e TZ=Asia/Shanghai \
  ghcr.io/usxs/mote:latest
```

只绑定 `127.0.0.1`，让 Tunnel 访问本机，避免暴露到局域网。

镜像已内置与本次构建同期固定版本的官方主题 **Mote Folio** 种子包（构建时解析一次最新稳定主题并记录版本与 sha256）：容器首次启动时，entrypoint 会把缺失的官方主题复制到 `/themes`，不会覆盖已有主题或用户已更新的版本。之后可以在后台 **系统 → 主题管理** 热切换或一键更新主题，无需重启容器，也无需重新拉取后端镜像。请同时挂载 `/themes` 命名卷或目录，避免重建容器后丢失主题更新；`/data` 与 `/themes` 都建议纳入备份。

> Mote 默认不信任转发头。通过 Tunnel 访问时，把连接到 Mote 的 cloudflared / 容器网桥地址加入 `MOTE_TRUSTED_PROXIES`（例如同主机时 `127.0.0.1/32`，Docker 默认网桥常见为 `172.17.0.1/32`）；否则限流和 IP 黑名单会按代理地址计算。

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

打开 `https://www.example.com/setup`（或访问 `/` 自动跳转），向导包含四步：

1. 站点信息：网站名、描述、Logo；站点域名自动使用当前访问地址。
2. 数据库：SQLite 或 MySQL。
3. 管理员：创建并自动登录后进入主题步骤。
4. 主题：已有可用主题（Docker 镜像、安装脚本、离线包或完整包预置的 Mote Folio）会自动跳过；没有主题时可一键安装官方主题 Mote Folio，或上传本地 `.zip` 主题包（30MB 上限，离线可用），安装后自动启用并跳转公开首页 `/`。也可以显式选择暂时跳过，向导会提示公开页面在安装主题前返回 503，完成后跳转后台主题管理页继续安装。

初始化入口固定为 `/setup`，完成主题步骤后（或显式跳过后）立即返回 404，与后台路径无关。站点域名之后可在后台「设置 → 站点域名」修改。它用于 canonical、Open Graph、RSS、sitemap 和 WebAuthn；必须是完整的 `http(s)://域名[:端口]`，不要带路径。

### 4. 更新内容

后台默认在 `/admin/`；可以在安全设置中修改入口，或用 `MOTE_ADMIN_PATH` 指定并锁定。旧入口由后端直接返回 401，不会跳转。发布文章后刷新页面即可，不需要重新部署任何前端。

### 5. SEO、Sitemap 与 Robots

Mote 会为首页、文章、页面和列表页直接注入 title、description、canonical、Open Graph、Twitter Card 与 JSON-LD；`/sitemap.xml`、`/robots.txt`、`/feed.xml` 也由同一个域名提供。

非公开主机名（例如仍保留的旧 API 域名或临时预览域名）会自动返回 `X-Robots-Tag: noindex, nofollow`，`robots.txt` 输出 `Disallow: /`，不会和主站争收录。

## 绑定挂载与目录权限

Mote 镜像以非 root 用户 `mote`（uid/gid `10001:10001`）运行，entrypoint 只负责复制随镜像预置的主题种子，不会以 root 修改挂载目录归属。使用命名卷（`mote-data:/data`、`mote-themes:/themes`）时 Docker 会处理卷权限；改用绑定挂载宿主机目录时，需要让 `/data` 与 `/themes` 对容器内运行用户可写。

方式一：在 Compose 中指定与宿主机目录一致的 uid/gid（宿主机无需 root）：

```yaml
services:
  mote:
    image: ghcr.io/usxs/mote:latest
    user: "1000:1000"          # 改成宿主机目录属主的实际 uid:gid，可用 id -u / id -g 查看
    ports:
      - "127.0.0.1:8787:8787"
    volumes:
      - ./data:/data
      - ./themes:/themes
    environment:
      TZ: Asia/Shanghai
```

并确保宿主机目录归属同一用户：

```bash
mkdir -p ./data ./themes
sudo chown -R 1000:1000 ./data ./themes
```

方式二：保持容器默认的 `10001:10001`，把宿主机目录交给该 uid/gid：

```bash
mkdir -p ./data ./themes
sudo chown -R 10001:10001 ./data ./themes
```

注意事项：

- 首次启动前完成 `chown -R`；运行中目录不可写会导致写库、上传媒体或保存配置失败。
- 如果使用内网 HTTPS，证书目录的归属也要与运行用户一致（见下文示例中的 `chown 10001:10001`，改用 `user:` 时替换为实际 uid:gid）。
- 不要用 `user: "0:0"` 让容器以 root 运行来绕过权限问题。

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
- 为 Mote 设置 `MOTE_TRUSTED_PROXIES=127.0.0.1/32`（Nginx 不在同机时填 Nginx 地址/网段），否则后端不会信任 `X-Real-IP` / `X-Forwarded-For`，所有访客都会按反代地址限流，IP 黑名单也无法命中。Cloudflare → Nginx → Mote 时可把 Cloudflare IP 段一并加入，以便跳过边缘节点得到真实访客 IP。
- `CF-Connecting-IP` 不再作为客户端 IP 来源；后端只从可信代理链解析 `X-Forwarded-For`（从右向左取第一个非可信地址），并在缺失时回退 `X-Real-IP`。

## 二进制 + systemd（不使用 Docker）

Linux（amd64/arm64）可直接运行安装脚本。脚本会自动下载对应架构的 Release 二进制，并在首次安装时默认从同一个 Mote Release 获取配套的 `folio.zip` 预置到主题目录（设置 `MOTE_THEME_REPO`、`MOTE_THEME_VERSION`、`MOTE_THEME_ASSET` 或 `MOTE_THEME_CUSTOM=1` 时改为从主题仓库按指定版本或最新下载；下载失败不阻断后端安装）；GitHub 直连失败时依次尝试内置加速节点，也支持自定义代理。升级时不会覆盖已有的 `/opt/mote/themes` 内容。

如果手动部署（不使用安装脚本），推荐下载 Release 的完整包 `mote-<version>-<os>-<arch>-bundle.tar.gz`（Windows 为 `.zip`），解压后即包含后端二进制与 `themes/folio/`，运行二进制并访问 `/setup` 完成初始化向导。如果只下载裸二进制，运行其内置命令 `./mote theme install`（Windows 为 `mote.exe theme install`）即可下载并安装官方主题；默认主题目录解析与服务端一致（`MOTE_THEMES_DIR` > 可写程序同级 `themes/` > 数据目录 `themes/`），也可用 `--dest DIR` 指定主题根目录。离线时可先下载 Release 的 `folio.zip`，再运行 `./mote theme install --file folio.zip`；`--file` 优先于 `MOTE_THEME_ZIP`。`scripts/fetch-theme.sh` 仅保留在源码仓库，供从源码运行或维护者使用。后端不再内嵌默认主题，缺少可用主题时公开页面返回 503 并按站点语言提示到后台「系统 → 主题管理」安装官方主题或上传主题包；也可以直接在初始化向导主题步骤一键安装或上传，后台主题管理在空状态同样提供官方主题一键安装，且仍可管理并上传主题。

```bash
curl -fsSL https://raw.githubusercontent.com/usxs/mote/main/scripts/install.sh -o /tmp/mote-install.sh && sudo bash /tmp/mote-install.sh
```

如果 `raw.githubusercontent.com` 无法访问，可在地址前加加速节点前缀，例如：

```bash
curl -fsSL https://ghproxy.net/https://raw.githubusercontent.com/usxs/mote/main/scripts/install.sh -o /tmp/mote-install.sh
sudo bash /tmp/mote-install.sh
```

安装完成后，直接在终端输入 `mote` 即可再次打开交互菜单：

1. 安装/升级到最新版
2. 卸载（默认保留数据）
3. 修改管理员用户名/密码
4. 关闭管理员两步验证
5. 查看状态、日志、重启、打包数据目录

默认为：

| 项目 | 路径/值 |
| --- | --- |
| 程序 | `/opt/mote/mote` |
| 安装脚本 | `/opt/mote/install.sh` |
| 快捷命令 | `/usr/local/bin/mote`（输入 `mote` 打开菜单） |
| 数据 | `/var/lib/mote` |
| 主题 | `/opt/mote/themes` |
| 运行用户 | `mote` |
| systemd 服务 | `mote.service` |
| 监听 | `:8787` |

常用非交互命令：

```bash
sudo mote install
sudo mote status
sudo mote passwd
sudo mote disable-2fa
sudo mote uninstall
```

也可以继续使用下载到 `/tmp` 的脚本，例如 `sudo bash /tmp/mote-install.sh install`。

覆盖默认值：

```bash
sudo MOTE_DATA_DIR=/srv/mote MOTE_PORT=9000 bash /tmp/mote-install.sh install
sudo MOTE_VERSION=v0.5.0 bash /tmp/mote-install.sh install
sudo MOTE_PROXIES="https://ghproxy.net/ https://gh-proxy.com/" bash /tmp/mote-install.sh install
# 可选：从可信渠道取得 SHA-256 后校验下载文件
sudo MOTE_SHA256=... MOTE_VERSION=v0.5.0 bash /tmp/mote-install.sh install
```

GitHub 加速节点是第三方服务，可能篡改下载内容。脚本会优先直连 GitHub；只有直连失败才使用代理，并在使用代理时给出提示。对安全要求较高时，请设置 `MOTE_SHA256` 校验，或从 GitHub 自行下载后按二进制方式部署。

脚本不修改防火墙。公网部署还需要放行端口，或像推荐拓扑一样只监听本机并由 Cloudflare Tunnel/Nginx 转发。升级前建议先在后台 **设置 → 系统 → 备份与恢复** 下载备份，或执行 `sudo mote backup`。`backup` 命令只打包数据目录；请另行备份主题目录 `/opt/mote/themes`；使用 MySQL 时数据库内容需要后台备份或 `mysqldump`。

### 管理员账户恢复

不使用 Docker 时，可以直接操作本机数据库：

```bash
sudo -u mote /opt/mote/mote admin status --data-dir /var/lib/mote
sudo -u mote /opt/mote/mote admin set-password --data-dir /var/lib/mote --stdin
sudo -u mote /opt/mote/mote admin set-username newname --data-dir /var/lib/mote
sudo -u mote /opt/mote/mote admin disable-2fa --data-dir /var/lib/mote
```

修改密码、用户名或关闭 2FA 会同时让该管理员的全部后台会话失效。

## Docker Compose 与 MySQL

默认 SQLite 足够个人站点使用。需要 MySQL 时：

```yaml
services:
  mote:
    image: ghcr.io/usxs/mote:latest
    restart: unless-stopped
    ports: ["127.0.0.1:8787:8787"]
    volumes:
      - mote-data:/data
      - mote-themes:/themes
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
  mote-themes:
  mysql-data:
```

注意：

- 库字符集需为 `utf8mb4`，排序规则建议 `utf8mb4_unicode_ci`。
- 先建库和用户，Mote 只负责建表与迁移。
- MySQL 模式下 `data/uploads` 仍然是本地目录，媒体文件不进数据库；主题仍需单独挂载 `/themes`。

## 升级

```bash
docker pull ghcr.io/usxs/mote:latest
docker compose up -d
```

或替换二进制后重启。启动时会自动执行数据库迁移，v1.1.0 起迁移到 v17；跨版本升级前请备份 `data/` 与主题目录。安装脚本升级后端时会缺失才补装官方主题，不会覆盖已有主题；主题更新请在后台 **系统 → 主题管理** 完成，与后端升级相互独立。后台右上角的更新横幅只做提示，不会自动升级。

v1.1.2 无需数据库迁移：完整包、Docker 镜像、离线包与安装脚本随附与该版本配套的官方主题并在首次启动自动播种，且不覆盖已有主题；裸二进制可运行 `mote theme install` 安装配套主题；后台只在主题卡片提示新版本，由管理员确认后更新。

v1.1.0 按领域拆分了后端内部包并加入架构依赖测试，公开路由、URL 与 API 保持不变，同时包含首页/列表查询性能优化和全量安全审计修复；升级前请先完整备份数据目录与主题目录。

## 安全清单

- [ ] 用 HTTPS（Cloudflare 或 Nginx）。
- [ ] 不要把 `data/` 暴露为静态目录；媒体只经 `/media/`。
- [ ] 公网初始化时设置 `MOTE_SETUP_TOKEN`。
- [ ] 管理员使用长密码；后台「设置 → 登录设备」可踢掉其他会话。
- [ ] 反向代理层限制请求体大小与超时。
- [ ] 定期备份 `data/` 与主题目录（`MOTE_THEMES_DIR` 或程序同级 `themes/`）。
