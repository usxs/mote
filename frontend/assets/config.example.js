/*
 * 自部署前端时的运行时配置示例。
 *
 * Cloudflare Pages 部署包里的 assets/config.js 由 Mote 后端自动生成，
 * 不需要手动创建。如果把 frontend/ 目录手工部署到静态托管，可复制本文件为
 * config.js 并填写后端地址。
 *
 * 若没有 config.js，前端会回退到同源后端（location.origin + /api/v1）。
 */
window.MOTE_CONFIG = {
  apiBase: "https://api.example.com",
  siteName: "Mote",
  description: "一个轻量、开放、AI 友好的博客与导航系统",
  frontendUrl: "https://example.com",
  backendUrl: "https://api.example.com",
  version: "0.3.0",
  // 后端请求超时（毫秒）。超时后会优先使用 localStorage 缓存，再回退到 snapshot.json。
  apiTimeout: 8000,
  // 离线兜底快照地址，相对于前端站点根目录。
  snapshotUrl: "/snapshot.json"
};
