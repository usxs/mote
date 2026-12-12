# Sky Blog for Mote

面向 Mote 主题系统测试的外部主题。视觉与信息架构参考
[sky121666/halo-theme-sky-blog-1](https://github.com/sky121666/halo-theme-sky-blog-1)，
页面、脚本和样式均为 Mote 原生实现，不包含原 Halo 主题的模板或构建产物。

## 文件

```
themes/sky-blog-1/
├── theme.json      # 元数据与后台「主题设置」表单
├── index.html      # 主题外壳（SEO / SSR 注入点）
├── preview.svg     # 后台主题预览图
└── assets/
    ├── sky.css     # 全部样式，无渐变、阴影和滤镜
    └── sky.js      # 原生 JavaScript 渲染，直接消费 Mote 公开 API
```

## 功能

- 首页：Hero、作者名片、置顶/最新文章、分类/标签/订阅侧栏、最新瞬间。
- 内容：文章详情、目录、上一篇/下一篇、版权卡片、加密文章解锁、评论与回复。
- 列表：归档、分类、标签、搜索、瞬间、友链申请、独立页面。
- 外观：浅色/深色/跟随系统、强调色、内容宽度、字号、卡片/列表布局。
- 站内导航：客户端路由、路由进度条、移动端折叠菜单。

后台“系统 → 主题设置”中的值对所有访客生效。导航栏的“主题设置”抽屉只把
改动保存在当前浏览器的 localStorage（键名前缀 `mote-theme-settings:`），
“恢复默认”会清除本地覆盖。

## 本地测试

```bash
MOTE_THEMES_DIR=themes go run ./cmd/mote
```

启动后进入“系统 → 主题管理”激活 Sky Blog，再进入“系统 → 主题设置”修改
主题参数。
