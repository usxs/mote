# 安全政策

## 受支持版本

只为最新正式版本提供安全修复，请尽快升级到最新版本。

| 版本 | 是否支持安全修复 |
| --- | --- |
| 1.0.7 及以上 | 是 |
| 低于 1.0.7 | 否，请升级 |

## 报告漏洞

请**不要**在公开 Issue 中提交漏洞细节或利用代码。

推荐使用 GitHub 私密漏洞报告（仅维护者可见）：

<https://github.com/usxs/mote/security/advisories/new>

报告中请尽量包含：

- 受影响的版本或 commit；
- 部署方式（直连、Nginx 等反向代理、Cloudflare Tunnel、Docker 等）；
- 复现步骤与前置条件；
- 影响范围与可能的修复思路；
- 是否希望公开致谢，以及希望使用的名字或账号。

### 响应预期

- 72 小时内确认收到；
- 7 天内给出初步评估与处理计划；
- 修复发布后在安全公告中致谢（除非你希望匿名）。

## 范围

在范围内：

- 本仓库提供的服务端、管理后台与公开前端；
- 默认配置、Docker 镜像与部署文档中的安全问题；
- 认证、授权、会话、限流、上传等核心功能的安全问题。

不在范围内：

- 第三方主题或用户自行修改的代码；
- 未按文档安全配置的实例（如将管理端直接暴露在公网）；
- 仅影响本机且需要已控制管理员权限的问题；
- 纯自动化扫描产生的低价值报告。

## 安全研究约定

请在**本地或你拥有授权的实例**上进行最小化、非破坏性验证，不要访问他人数据、不要破坏服务或进行大流量压测；发现敏感信息时请立即停止并删除相关数据。

---

# Security Policy

## Supported versions

Security fixes are provided for the latest stable release only. Please upgrade as soon as possible.

| Version | Supported |
| --- | --- |
| 1.0.7 and later | Yes |
| Below 1.0.7 | No, please upgrade |

## Reporting a vulnerability

Please **do not** open a public issue with vulnerability details or exploit code.

Use GitHub private vulnerability reporting (visible to maintainers only):

<https://github.com/usxs/mote/security/advisories/new>

Please include, when possible:

- Affected version or commit;
- Deployment setup (direct, Nginx or another reverse proxy, Cloudflare Tunnel, Docker, etc.);
- Steps to reproduce and preconditions;
- Impact and any suggested fix;
- Whether you want public credit, and the name or handle to use.

### What to expect

- Acknowledgement within 72 hours;
- Initial assessment and plan within 7 days;
- Credit in the security advisory after the fix is released (unless you prefer to stay anonymous).

## Scope

In scope:

- Server, admin console and public frontend in this repository;
- Issues in default configuration, Docker image or deployment docs;
- Authentication, authorization, session, rate limiting and upload security.

Out of scope:

- Third-party themes or locally modified code;
- Instances not configured as documented (for example exposing the admin console directly to the internet);
- Issues that only affect a local machine and require an authenticated administrator;
- Low-value automated scanner reports.

## Research guidelines

Test only on local or authorized instances with minimal, non-destructive verification. Do not access other users' data, disrupt services or run high-volume load tests. If you encounter sensitive data, stop and delete it immediately.
