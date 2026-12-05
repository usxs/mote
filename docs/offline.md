# 离线与断连降级

Mote 的前端是纯静态页面，后端通过 `apiBase` 访问。网络正常时始终以 API 为准；当 API 超时、断网或返回 5xx 时，页面会自动切换到本地数据，避免白屏和长时间等待。

## 双层缓存

| 层级 | 存储位置 | 写入时机 | 作用 |
| --- | --- | --- | --- |
| 本地响应缓存 | 浏览器 `localStorage`，键前缀 `mote.api.v2.` | 每次成功的 GET 响应 | 保存访客最近看过的数据，通常比快照新 |
| 静态兜底快照 | 前端同源的 `/snapshot.json` | 部署时生成，随 Pages 一起发布 | 首次访问、没有 localStorage 数据时仍能展示内容 |

回退顺序固定为：

1. 请求 `apiBase`，GET 默认超时 **8 秒**（`config.js` 的 `apiTimeout` 可调，范围 500–30000 毫秒）。
2. 请求失败且属于可降级错误（超时、网络错误、5xx、408、425、429）时，先读取 **localStorage 中同一路径的响应**。命中时提示「当前离线，显示 … 的本地缓存」。
3. 本地没有该路径的缓存时，读取同源 **`snapshot.json`**。命中时提示「当前离线，显示 … 的站点快照」。
4. 两者都没有时，才显示原来的加载失败页面。

401、403、404 不会触发降级：权限不足或不存在的资源不应被旧数据掩盖。

失败后前端会进入 **15 秒熔断**，后续 GET 直接走缓存/快照，避免每个请求都等 8 秒。

熔断期间，如果页面显示了缓存或快照，前端会每 15 秒自动探测一次 API；标签页重新可见时也会立即探测。探测成功后自动重新加载当前页面，并尽量保持原来的滚动位置。收到 `online` 事件、点击提示条上的「重试」或任意请求成功后，熔断同样立即解除。

快照只读，不写入 localStorage。这样重新部署的新快照不会被旧快照播种的浏览器缓存压住；在线请求仍然正常更新 localStorage。

快照只包含文本数据。封面、文章图片等媒体仍由浏览器 HTTP 缓存决定；如果从未在线加载过某张图片，后端断开后它不会凭空出现。

## 快照格式

`snapshot.json` 的字段与公开 API 的响应形状一致：

```json
{
  "version": 1,
  "generated_at": 1735689600,
  "site": { "site": {}, "version": {}, "initialized": true, "counts": {} },
  "posts": [],
  "post_details": {
    "hello-mote": { "data": {}, "meta": { "neighbors": {}, "comments_count": 0, "comments_enabled": true } }
  },
  "pages": [],
  "page_details": {},
  "moments": [],
  "nav": [],
  "archive": [],
  "categories": [],
  "tags": []
}
```

- `posts`/`pages` 使用列表形状（不含正文），`post_details`/`page_details` 保存详情。
- 加密文章的正文和摘要会被清空，只保留 `locked: true`。
- 快照包含全部公开文章和页面；前端在本地完成分类、标签、搜索和分页。
- 评论接口离线时返回空列表并关闭评论区，而不是显示错误。

## 生成与更新

后端提供 `GET /api/v1/snapshot`，返回上述原始 JSON（不是 `{ok,data}` 信封），并带 `Cache-Control: no-store`。

运行中的实例可以直接导出：

```bash
# 默认连接 http://127.0.0.1:8787
make snapshot

# 或者指定线上地址
go run ./tools/snapshot -base https://api.example.com -out frontend/snapshot.json
```

脚本会：

1. 自动补全 `/api/v1/snapshot`；
2. 校验 HTTP 200、JSON、`version: 1` 和站点非私有；
3. 先写同目录临时文件，`fsync` 后原子 `rename`；
4. 任何一步失败都退出非 0，并保留旧的 `frontend/snapshot.json`。

因此定时任务或 CI 拉取失败时，部署包不会变成空快照。

### Cloudflare Pages

从后台下载 `mote-frontend.zip` 时，后端会实时生成快照并放进 ZIP，同时把 `assets/config.js` 写成：

```js
window.MOTE_CONFIG = {
  apiBase: "https://api.example.com",
  // ...
  apiTimeout: 8000,
  snapshotUrl: "/snapshot.json"
};
```

直接重新上传 ZIP 即可。若使用仓库里的 `frontend/` 手动部署，先执行 `make snapshot`（或 `tools/snapshot`），再部署整个目录。`_headers` 会为 `/snapshot.json` 设置 5 分钟缓存；内容更新后重新部署即可。

## 本地验证

### 准备

```bash
# 1. 启动后端并完成初始化
make run

# 2. 生成快照（后端保持运行）
make snapshot

# 3. 让静态前端指向本地 API
cp frontend/assets/config.example.js frontend/assets/config.js
# 把 apiBase 改成 http://127.0.0.1:8787

# 4. 用一个独立端口模拟 Cloudflare Pages
python3 -m http.server 8080 -d frontend
```

打开 `http://127.0.0.1:8080/`。确认在线状态正常，并让首页、文章页各访问一次，使 localStorage 有数据。

### 场景一：首次访问 + 后端不可用

1. 打开 DevTools → Application → Local Storage，删除 `http://127.0.0.1:8080` 下的 `mote.api.v2.*` 和 `mote.site`。
2. 停止后端（`Ctrl+C`），但保留 `python3 -m http.server`。
3. 刷新 `http://127.0.0.1:8080/`。

预期：

- 约 8 秒内结束 API 等待，不出现长时间骨架屏；
- 首页从 `snapshot.json` 渲染文章列表；
- 顶部出现「当前离线，显示 … 的站点快照」；
- 点开快照里的文章、页面、分类、标签、归档、搜索都能工作；
- 评论区显示为关闭状态，而不是报错。

### 场景二：二次访问 + 后端不可用

1. 重新启动后端，刷新页面，确认在线。
2. 访问首页和一篇文章，让对应 GET 响应写入 localStorage。
3. 再次停止后端，刷新页面。

预期：

- 首页优先显示「本地缓存」，时间比快照新；
- 已缓存的文章详情直接打开；未缓存的详情回退到快照；
- 点击提示条「重试」会重新请求 API；后端仍不可用时回到缓存提示；
- 后端恢复后无需手动刷新：15 秒内自动探测成功并重新加载当前页面。

### 场景三：只有 Tunnel 断开

保持 Pages/静态站点可访问，只停止 `cloudflared` 或断开 Tunnel：

- 首次访问（清空 localStorage）应看到站点快照；
- 二次访问应看到本地缓存；
- 若 DNS 仍解析但连接超时，8 秒超时逻辑同样生效；
- 若 Cloudflare 返回 502/503/504，5xx 分支同样会降级。

### 快速检查清单

```bash
# 快照可访问且是原始 JSON
curl -s http://127.0.0.1:8080/snapshot.json | head

# 后端快照接口
curl -s http://127.0.0.1:8787/api/v1/snapshot | head

# 私有站点应返回 401，且 tools/snapshot 拒绝写入
curl -i http://127.0.0.1:8787/api/v1/snapshot
```

浏览器控制台不应出现未捕获异常；Network 面板中失败的 API 请求应在 8 秒左右结束，随后出现对 `/snapshot.json` 的请求（仅首次）。
