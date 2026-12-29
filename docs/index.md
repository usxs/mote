# Mote 文档

Mote 是一个用 Go 写的自托管内容系统：博客、瞬间、页面和书签导航共用一套后台与开放 API。默认 SQLite，也可以连接 MySQL；公开页面由后端服务端渲染，主题是 HTML/CSS/JS 外壳。

## 三分钟开始

```bash
docker run -d --name mote -p 8787:8787 -v mote-data:/data ghcr.io/usxs/mote:latest
```

打开 <http://localhost:8787/>，会跳转到固定入口 `/setup`，按向导填写站点、数据库、管理员与主题（已有可用主题时自动跳过；没有主题时可一键安装官方主题 Mote Folio 或上传本地 `.zip`，也可暂时跳过并在后台主题管理继续安装）。完成后打开 `/admin/`（默认）就是管理后台；设置 `MOTE_ADMIN_PATH` 可使用自定义入口。初始化后 `/setup` 会返回 404；无主题时公开页面返回 503 并提示到后台「系统 → 主题管理」安装或启用主题。

## 这个项目适合谁

- 想要**一个后端二进制、一份数据目录和主题目录**就能跑的博客/导航站，不想维护 Node、PHP、数据库服务。
- 想用一个域名、一个进程同时提供页面、后台、API 和媒体，不想维护独立前端服务。
- 想让 AI 帮自己写一套前端，但不想重新设计后端——接口和提示词都是现成的。
- 喜欢「文章 + 说说 + 书签」混合的信息流，而不是只有文章列表。

## 文档地图

| 文档 | 你会看到 |
| --- | --- |
| [快速开始](quickstart.md) | 二进制、Docker、首次初始化 |
| [部署指南](deployment.md) | Cloudflare Tunnel + 单域名、Nginx + Cloudflare、MySQL、HTTPS |
| [配置说明](configuration.md) | 环境变量、`config.json`、目录结构 |
| [演示站](demo.md) | 只读限制、上传配额、数据回滚 |
| [导航与图标](navigation.md) | 折叠分组、图标优先级与兼容策略 |
| [前端模板](frontend.md) | 服务端渲染的 MPA、`config.js`、主题边界 |
| [主题开发](theme-development.md) | 主题目录、`theme.json`、SSR/SEO 注入、错误页与公开 API |
| [API](api.md) | 认证、分页、错误码、OpenAPI |
| [更新检查](updates.md) | 更新提醒的边界与关闭方式 |
| [开发](development.md) | 本地运行、测试、目录结构 |
| [常见问题](faq.md) | 打不开、跨域、备份、升级 |

## 设计取向

1. **默认安全**：管理员密码 bcrypt；会话 Cookie HttpOnly + SameSite；所有写接口校验 Origin；登录与评论限流；API Key 只有哈希落库。
2. **默认可搬走**：没有对象存储、没有 Redis、没有后台任务队列。数据目录复制走就能恢复。
3. **接口先于界面**：后台、外部客户端和交互增强使用公开/管理 API；公开页面由服务端渲染，不依赖首屏 API。
4. **克制的依赖**：后端只依赖标准库和少量小库；前端零构建、零 CDN。
