# 导航与图标

「导航」是 Mote 与普通博客最大的不同：它把书签做成和文章并列的一等内容，适合做个人主页、资源站、工具集合。

## 数据模型

- **分组（group）**：名称、slug、描述、是否默认折叠、排序。
- **链接（item）**：名称、URL、可选图标、描述、排序，属于某个分组。

旧版「奇奇怪怪」模块里的 `title/url/desc` 会被当作链接导入；Mote 不再有单独的「奇奇怪怪」分类，导航即分类。

## 折叠行为

- 后台可设置分组的 `collapsed`：`true` 表示访客首次看到时收起，`false` 表示展开。
- 前端用原生 `<details>` 或按钮实现折叠，不依赖 JS 框架。
- 用户手动展开/收起后，状态写入 `localStorage`（键 `mote.nav.<slug>`），下次访问优先使用用户选择；换设备或清缓存后回到后台默认值。
- 分组较多时建议只让 1–2 个常用分组默认展开。

## 图标优先级

每个链接的图标按以下顺序解析，**向下兼容旧数据**：

1. **自定义图标**：后台填写的 `icon`。可以是完整 URL、站内路径（`/media/...`），也可以是 emoji 或单个字符。
2. **站点 favicon**：`icon` 为空且 URL 是 `http(s)` 时，自动使用 `scheme://host/favicon.ico`。
3. **名称首字**：前两者都不可用时，取名称第一个字符生成圆形徽标（拉丁字母自动大写）。

API 返回的字段对应：

| 字段 | 含义 |
| --- | --- |
| `icon` | 管理员填写的原始值 |
| `favicon` | 由 URL 推导出的 favicon 地址 |
| `initial` | 名称首字 |
| `icon_kind` | `custom` / `favicon` / `initial` |

前端应优先渲染 `icon_kind`，并在图片加载失败时回退到 `initial`（例如站点没有 favicon 或返回 404）。这样即使 favicon 挂了，也不会出现破图。

## 排序

- 分组按 `sort` 升序，`sort` 相同按 id。
- 链接同理，仅在组内排序。
- 后台提供上移/下移，提交 `POST /api/admin/nav/reorder`：

```json
{ "group_ids": [3, 1, 2], "item_ids": [9, 7, 8] }
```

两个字段都可选；`item_ids` 应在一次请求里包含同一分组的完整顺序，避免部分更新。

## 公开接口

```
GET /api/v1/nav            # 所有分组（含 items）
GET /api/v1/nav/{slug}     # 单个分组
```

返回示例：

```json
{
  "ok": true,
  "data": [
    {
      "id": 1,
      "name": "常用推荐",
      "slug": "common",
      "description": "每天都会点开的站点",
      "collapsed": false,
      "item_count": 3,
      "items": [
        {
          "id": 1,
          "name": "Cloudflare",
          "url": "https://www.cloudflare.com",
          "icon": "",
          "favicon": "https://www.cloudflare.com/favicon.ico",
          "initial": "C",
          "icon_kind": "favicon",
          "description": "DNS / CDN / Tunnel",
          "sort": 0
        }
      ]
    }
  ]
}
```

## 导入与兼容

- 旧数据里 `module_items.module = 'quirky'` 的数组可以逐条写入 `nav_items`；字段映射：`title → name`、`url → url`、`desc → description`。
- 没有分类的旧链接建议放入「未分类」分组，再手动整理。
- 图标留空即可享受 favicon 回退，不必为每个站点找图标。

## 设计建议

- 分组用「常用」「开发」「设计」「阅读」这类动词/场景命名，比按字母分类更容易用。
- 链接描述控制在一行内（约 30 字），前端卡片高度更整齐。
- 外链默认新窗口打开并加 `rel="noopener noreferrer"`；前端模板已处理。
