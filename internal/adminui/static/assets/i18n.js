/* Mote runtime translation layer.
 *
 * The interface is authored in Simplified Chinese. English is applied by
 * translating text nodes and common attributes at runtime, so the same DOM
 * builders can serve both languages without a build step. The exact-string
 * dictionary is fetched once from /api/v1/i18n/en; a small set of patterns
 * covers counts, dates and other interpolated labels.
 */
(function (global) {
  'use strict';

  var ATTRS = ['title', 'placeholder', 'aria-label', 'alt', 'aria-description'];
  var dictionary = {};
  var language = 'zh-CN';
  var dictionaryPromise = null;
  var observer = null;
  var applying = false;
  var textState = new WeakMap();
  var attrState = new WeakMap();
  var titleState = { original: '', applied: '' };
  var CJK = /[\u3400-\u9fff]/;

  var patterns = [
    [/^没有可复制的(.+)$/, function (m, label) { return 'No ' + translateText(label) + ' to copy'; }],
    [/^(.+?)已复制$/, function (m, label) { return translateText(label) + ' copied'; }],
    [/^投递记录 · (.+)$/, 'Deliveries · $1'],
    [/^邮件预览 · (.+)$/, 'Email preview · $1'],
    [/^主题：(.+)$/, 'Subject: $1'],
    [/^测试发送成功（HTTP (\d+)，(\d+) ms）$/, 'Test sent successfully (HTTP $1, $2 ms)'],
    [/^Chat ID: 未填写 · Token 已设置$/, 'Chat ID: not set · Token set'],
    [/^Chat ID: 未填写 · 未设置 Token$/, 'Chat ID: not set · Token not set'],
    [/^Chat ID: (.+?) · Token 已设置$/, 'Chat ID: $1 · Token set'],
    [/^Chat ID: (.+?) · 未设置 Token$/, 'Chat ID: $1 · Token not set'],
    [/^已加入队列 (\d+) 个 URL（共收集 (\d+) 个）$/, 'Queued $1 URLs ($2 collected)'],
    [/^将发送活动「(.+)」的测试邮件，仅发送一封，不会影响订阅者与发送进度。$/, 'A test email for "$1" will be sent once; subscribers and campaign progress are not affected.'],
    [/^测试邮件已发送至 (.+)$/, 'Test email sent to $1'],
    [/^确定删除订阅者「(.+)」吗？.*$/, 'Delete subscriber "$1"? This cannot be undone and they will no longer receive campaigns.'],
    [/^将向全部 (.+) 位订阅者发送「(.+?)」。.*$/, function (m, count, subject) {
      if (count === '已确认') count = 'confirmed';
      return 'Send "' + subject + '" to all ' + count + ' subscribers. Once started the content cannot be edited, sending is rate-limited, and failed deliveries can be retried individually.';
    }],
    [/^已重新入队 (\d+) 条失败记录$/, '$1 failed deliveries re-queued'],
    [/^待发 (\d+) · 成功 (\d+) · 失败 (\d+) \/ 共 (\d+)$/, 'Pending $1 · Sent $2 · Failed $3 / Total $4'],
    [/^导出失败（HTTP (\d+)）$/, 'Export failed (HTTP $1)'],
    [/^导出完成，已跳过 (\d+) 篇加密文章$/, 'Export complete; skipped $1 encrypted posts'],
    [/^确定删除「(.+?)」吗？删除后不会再推送到该地址，历史投递记录也会清理。$/, 'Delete "$1"? No further events will be sent to this endpoint and delivery history will be removed.'],
    [/^确定删除「(.+?)」吗？$/, 'Delete "$1"?'],
    [/^将导入「(.+)」。.*$/, 'Import "$1". Items with conflicting slugs are skipped by default and existing content is not overwritten; imported media gets new filenames. Continue?'],
    [/^导入完成：成功 (\d+) 项，跳过 (\d+) 项，失败 (\d+) 项$/, 'Import complete: $1 imported, $2 skipped, $3 failed'],
    [/^成功导入 (\d+) 项，跳过 (\d+) 项，失败 (\d+) 项，导入媒体 (\d+) 个。$/, '$1 imported, $2 skipped, $3 failed, $4 media imported.'],
    [/^预设封面\s*(\d+)$/, 'Preset cover $1'],
    [/^共\s*([\d,.]+)\s*个分类$/, '$1 categories'],
    [/^共\s*([\d,.]+)\s*个标签$/, '$1 tags'],
    [/^共\s*([\d,.]+)\s*条瞬间$/, '$1 moments'],
    [/^共\s*([\d,.]+)\s*篇文章$/, '$1 posts'],
    [/^共\s*([\d,.]+)\s*篇$/, '$1 posts'],
    [/^([\d,.]+)\s*篇文章$/, '$1 posts'],
    [/^([\d,.]+)\s*个分类$/, '$1 categories'],
    [/^([\d,.]+)\s*个标签$/, '$1 tags'],
    [/^([\d,.]+)\s*条瞬间$/, '$1 moments'],
    [/^共\s*([\d,.]+)\s*个页面$/, '$1 pages'],
    [/^共\s*([\d,.]+)\s*个分组$/, '$1 groups'],
    [/^([\d,.]+)\s*个链接$/, '$1 links'],
    [/^([\d,.]+)\s*个页面$/, '$1 pages'],
    [/^([\d,.]+)\s*个分组$/, '$1 groups'],
    [/^([\d,.]+)\s*个年份$/, '$1 years'],
    [/^([\d,.]+)\s*位朋友$/, '$1 friends'],
    [/^([\d,.]+)\s*条评论$/, '$1 comments'],
    [/^([\d,.]+)\s*条结果$/, '$1 results'],
    [/^([\d,.]+)\s*条记录$/, '$1 records'],
    [/^([\d,.]+)\s*条$/, '$1 in total'],
    [/^共\s*([\d,.]+)\s*条$/, '$1 in total'],
    [/^([\d,.]+)\s*次浏览$/, '$1 views'],
    [/^([\d,.]+)\s*次访问$/, '$1 visits'],
    [/^([\d,.]+)\s*个赞$/, '$1 likes'],
    [/^([\d,.]+)\s*分钟阅读$/, '$1 min read'],
    [/^分钟阅读$/, 'min read'],
    [/^([\d,.]+)\s*\/\s*([\d,.]+)\s*字$/, '$1 / $2 characters'],
    [/^([\d,.]+)\s*字$/, '$1 characters'],
    [/^([\d,.]+)\s*字符$/, '$1 characters'],
    [/^第\s*([\d,.]+)\s*步\s*\/\s*共\s*([\d,.]+)\s*步$/, 'Step $1 of $2'],
    [/^第\s*([\d,.]+)\s*\/\s*([\d,.]+)\s*页\s*·\s*共\s*([\d,.]+)\s*篇$/, 'Page $1 of $2 · $3 posts'],
    [/^([\d,.]+)\s*篇文章\s*·\s*第\s*([\d,.]+)\s*\/\s*([\d,.]+)\s*页$/, '$1 posts · Page $2 of $3'],
    [/^第\s*([\d,.]+)\s*页\s*\/\s*共\s*([\d,.]+)\s*页$/, 'Page $1 of $2'],
    [/^第\s*([\d,.]+)\s*页$/, 'Page $1'],
    [/^([\d,.]+)\s*篇文章\s*·\s*([\d,.]+)\s*个年份$/, '$1 posts · $2 years'],
    [/^共\s*([\d,.]+)\s*篇文章，按发布时间归档。$/, '$1 posts, archived by publish date.'],
    [/^共\s*([\d,.]+)\s*条回收站内容$/, '$1 recycle bin items'],
    [/^回收站内容会保留\s*([\d,.]+)\s*天，到期后自动永久删除。$/, 'Recycle bin items are kept for $1 days and then permanently deleted.'],
    [/^确定将《(.+?)》移入回收站吗？$/, 'Move “$1” to the recycle bin?'],
    [/^确定将页面「(.+?)」移入回收站吗？$/, 'Move page “$1” to the recycle bin?'],
    [/^已选\s*([\d,.]+)\s*张$/, '$1 selected'],
    [/^共\s*([\d,.]+)\s*条规则$/, '$1 rules'],
    [/^已选择\s*([\d,.]+)\s*项$/, '$1 selected'],
    [/^永久删除所选\s*([\d,.]+)\s*项内容？$/, 'Permanently delete $1 selected items?'],
    [/^已处理\s*([\d,.]+)\s*项，跳过\s*([\d,.]+)\s*项$/, '$1 processed, $2 skipped'],
    [/^已跳过\s*([\d,.]+)\s*项$/, '$1 skipped'],
    [/^已处理\s*([\d,.]+)\s*项$/, '$1 processed'],
    [/^已清空\s*([\d,.]+)\s*项，跳过\s*([\d,.]+)\s*项$/, '$1 cleared, $2 skipped'],
    [/^已清空\s*([\d,.]+)\s*项$/, '$1 cleared'],
    [/^找到\s*([\d,.]+)\s*个本地备份文件。$/, '$1 local backup files found.'],
    [/^下载备份失败（HTTP (.+)）$/, 'Failed to download backup (HTTP $1)'],
    [/^已上传备份（(.+)），重启 Mote 后自动恢复。$/, 'Backup uploaded ($1); it will be restored automatically after restarting Mote.'],
    [/^备份创建时间：\s*(.+)$/, 'Backup created: $1'],
    [/^来源：\s*(.+)$/, 'Source: $1'],
    [/^(\d+)\s*分钟前$/, '$1 min ago'],
    [/^(\d+)\s*小时前$/, '$1 hr ago'],
    [/^(\d+)\s*天前$/, '$1 d ago'],
    [/^(\d+)\s*秒$/, '$1s'],
    [/^(\d+)\s*分\s*(\d+)\s*秒$/, '$1m $2s'],
    [/^(\d+)\s*分$/, '$1m'],
    [/^已加入 (.+) 的友链。$/, 'Joined the links on $1.'],
    [/^(.+?) 已加入 (.+?) 的友链。$/, '$1 joined the links on $2.'],
    [/^可写 “(.+) <(.+)>”。$/, 'Example: “$1 <$2>”.'],
    [/^友链通过审核后发送给站长邮箱。 \/ (.+)$/, '$1'],
    [/^预览已更新 · 友链审核通过 · (.+)$/, 'Preview updated · Link approved · $1'],
    [/^预览已更新 · 友链审核未通过 · (.+)$/, 'Preview updated · Link rejected · $1'],
    [/^预览已更新 · 新评论：(.+)$/, 'Preview updated · New comment: $1'],
    [/^预览已更新 · 你的评论已通过审核 · (.+)$/, 'Preview updated · Comment approved · $1'],
    [/^预览已更新 · 有人回复了你的评论 · (.+)$/, 'Preview updated · New reply · $1'],
    [/^预览已更新 · (.+)$/, function (m, subject) { return 'Preview updated · ' + translateText(subject); }],
    [/^友链已通过 · (.+)$/, 'Link approved · $1'],
    [/^友链未通过 · (.+)$/, 'Link rejected · $1'],
    [/^新评论 · (.+)$/, 'New comment · $1'],
    [/^新评论：(.+)$/, 'New comment: $1'],
    [/^你的评论已通过审核 · (.+)$/, 'Your comment was approved · $1'],
    [/^有人回复了你的评论 · (.+)$/, 'Someone replied to your comment · $1'],
    [/^主题目录：\s*(.+)$/, 'Theme directory: $1'],
    [/^将从 GitHub 仓库「(.+)」下载最新 Release 并原子替换主题文件，主题设置会保留。$/, function (m, repo) { return 'The latest Release will be downloaded from GitHub repository "' + repo + '" and atomically replace the theme files. Theme settings will be preserved.'; }],
    [/^主题「(.+)」已更新至 v(.+)$/, 'Theme "$1" updated to v$2'],
    [/^主题「(.+)」已更新$/, 'Theme "$1" updated'],
    [/^主题「(.+)」安装完成$/, 'Theme "$1" installed'],
    [/^确定删除主题「(.+)」吗？$/, 'Delete theme "$1"?'],
    [/^主题包下载地址不在 GitHub 域名内$/, 'Theme download URL is not on a GitHub domain'],
    [/^主题仓库没有已发布的 Release$/, 'The theme repository has no published Release'],
    [/^主题仓库的最新 Release 仍为草稿$/, 'The latest Release in the theme repository is still a draft'],
    [/^GitHub API 触发限流，请稍后再试$/, 'GitHub API rate limit exceeded, please try again later'],
    [/^该主题未声明更新仓库，请手动上传 zip 更新$/, 'This theme does not declare an update repository. Upload a zip package to update it manually'],
    [/^已安装并启用主题「(.+)」。$/, 'Theme "$1" installed and enabled.'],
    [/^支持离线环境，仅接受根目录含 theme\.json 与 index\.html 的 \.zip，最大 (\d+)MB。$/, 'Works offline. Only .zip packages with theme.json and index.html at the root are accepted, up to $1 MB.'],
    [/^官方主题「(.+)」已安装并启用$/, 'Official theme "$1" installed and enabled'],
    [/^官方主题已安装，当前仍使用主题「(.+)」，可在主题列表中手动切换$/, 'Official theme installed. The current theme "$1" is still active; switch to it manually in the theme list.'],
    [/^主题「(.+)」已更新并启用$/, 'Theme "$1" updated and enabled'],
    [/^主题「(.+)」已安装并启用$/, 'Theme "$1" installed and enabled'],
    [/^主题包不能超过 (\d+)MB。?$/, 'Theme package cannot exceed $1 MB'],
    [/^下载官方主题失败: (.+)$/, function (m, err) { return 'Failed to download official theme: ' + translateText(err); }],
    [/^官方主题包无效: (.+)$/, function (m, err) { return 'Invalid official theme package: ' + translateText(err); }],
    [/^(.+) 请点击重试重新安装。$/, function (m, msg) { return translateText(msg) + ' Click retry to install again.'; }],
    [/^(.+) 请检查主题包后重试。$/, function (m, msg) { return translateText(msg) + ' Check the theme package and try again.'; }],
    [/^数据目录：\s*(.+)$/, 'Data directory: $1'],
    [/^发现 (.+) 自动保存的本地草稿，是否恢复？$/, 'Unsaved local draft from $1 found. Restore it?'],
    [/^确定恢复到 (.+) 的版本吗？当前内容会被覆盖。$/, 'Restore the version from $1? Current content will be overwritten.'],
    [/^本地草稿已暂存 (.+)$/, 'Local draft saved $1'],
    [/^(.+) · 已发布$/, '$1 · Published'],
    [/^(.+) · 草稿$/, '$1 · Draft'],
    [/^ALT：(.+)$/, 'ALT: $1'],
    [/^(.+?)需为 (\d+)–(\d+) 的整数。$/, function (m, label, min, max) {
      return translateText(label) + ' must be a whole number from ' + min + ' to ' + max + '.';
    }],
    [/^(.+?)格式不正确。$/, function (m, label) { return translateText(label) + ' is invalid.'; }],
    [/^定时检查：(.+?) · 外链检查：(.+?) · 检查间隔：([\d,.]+) 小时 · 上次检查：(.+)$/, function (m, enabled, external, interval, last) {
      return 'Scheduled checks: ' + translateText(enabled) + ' · External links: ' + translateText(external) + ' · Interval: ' + interval + ' hours · Last checked: ' + translateText(last);
    }],
    [/^检查完成：共 ([\d,.]+) 个链接，其中 ([\d,.]+) 个失效。$/, 'Check complete: $1 links checked, $2 broken.'],
    [/^最后更新于 (.+)$/, 'Last updated $1'],
    [/^上次检查：\s*刚刚$/, 'Last checked: just now'],
    [/^最近活动\s*(.+?)\s*·\s*登录于\s*(.+)$/, function (m, active, signed) {
      return 'Last active ' + translateText(active) + ' · signed in ' + signed;
    }],
    [/^发布于\s*(.+)$/, 'Published $1'],
    [/^更新于\s*(.+)$/, 'Updated $1'],
    [/^上次检查：\s*(.+)$/, 'Last checked: $1'],
    [/^发布时间：\s*(.+)$/, 'Published: $1'],
    [/^发现新版本\s*(.+)$/, 'Version $1 is available'],
    [/^更新到 v(.+)$/, 'Update to v$1'],
    [/^检查更新失败：\s*(.+)$/, 'Update check failed: $1'],
    [/^通知配置加载失败：\s*(.+)$/, 'Failed to load notification settings: $1'],
    [/^通知模板加载失败：\s*(.+)$/, 'Failed to load notification templates: $1'],
    [/^测试已发送：\s*(.+)$/, 'Test sent: $1'],
    [/^读取失败：\s*(.+)$/, 'Failed to load: $1'],
    [/^最近使用\s*(.+)$/, 'Last used $1'],
    [/^最近活动\s*(.+)$/, 'Last active $1'],
    [/^共\s*(.+?)\s*篇文章，按发布时间归档。$/, '$1 posts, archived by publish date.'],
    [/^共\s*(.+?)\s*个页面$/, '$1 pages'],
    [/^「(.+?)」标签的文章。$/, 'Posts tagged “$1”.'],
    [/^浏览「(.+?)」分类下的全部文章。$/, 'All posts in “$1”.'],
    [/^「(.+?)」分类下还没有文章。$/, 'No posts in “$1” yet.'],
    [/^还没有带有「(.+?)」标签的文章。$/, 'No posts tagged “$1” yet.'],
    [/^分类：\s*(.+)$/, 'Category: $1'],
    [/^标签：\s*(.+)$/, 'Tags: $1'],
    [/^分组：\s*(.+)$/, 'Group: $1'],
    [/^搜索「(.+?)」$/, 'Search “$1”'],
    [/^搜索：\s*(.+)$/, 'Search: $1'],
    [/^浏览「(.+?)」$/, 'Browse “$1”'],
    [/^关键词「(.+?)」$/, 'Keywords “$1”'],
    [/^「(.+?)」相关的内容。可以换个关键词试试。$/, 'No content related to “$1”. Try a different keyword.'],
    [/^确定删除[「《](.+?)[」》]吗？.*$/, 'Delete “$1”?'],
    [/^延迟\s*(.+)$/, 'Latency $1'],
    [/^每\s*(.+?)\s*\/\s*超时\s*(.+)$/, 'Every $1 / timeout $2'],
    [/^(\d+)\s*个启用中$/, '$1 enabled'],
    [/^查看第\s*([\d,.]+)\s*张图片$/, 'View image $1'],
    [/^(\d{4})\s*年$/, '$1'],
    [/^(\d{1,2})\s*月$/, function (m, month) {
      try {
        return new Date(2000, Number(month) - 1, 1).toLocaleString('en', { month: 'short' });
      } catch (err) { return m; }
    }],
    [/^(\d{4})\s*年\s*(\d{1,2})\s*月\s*·\s*([\d,.]+)\s*篇文章$/, function (m, year, month, count) {
      try {
        var label = new Date(Number(year), Number(month) - 1, 1).toLocaleString('en', { month: 'short' });
        return label + ' ' + year + ' · ' + count + ' posts';
      } catch (err) { return m; }
    }],
    [/^(\d{4})\s*年\s*(\d{1,2})\s*月$/, function (m, year, month) {
      try {
        var label = new Date(Number(year), Number(month) - 1, 1).toLocaleString('en', { month: 'short' });
        return label + ' ' + year;
      } catch (err) { return m; }
    }],
  ];

  function normalize(value) {
    return String(value || '').replace(/\s+/g, ' ').trim();
  }

  function isEnglish() {
    return language === 'en';
  }

  function loadDictionary() {
    if (dictionaryPromise) return dictionaryPromise;
    dictionaryPromise = fetch('/api/v1/i18n/en?v=1.0.1', { credentials: 'same-origin' })
      .then(function (res) {
        if (!res.ok) throw new Error('i18n ' + res.status);
        return res.json();
      })
      .then(function (data) {
        if (data && typeof data === 'object') dictionary = data;
        return dictionary;
      })
      .catch(function () {
        // Translation is progressive enhancement; the Chinese UI still works.
        dictionaryPromise = null;
        return dictionary;
      });
    return dictionaryPromise;
  }

  function patternTranslate(value) {
    for (var i = 0; i < patterns.length; i += 1) {
      if (patterns[i][0].test(value)) return value.replace(patterns[i][0], patterns[i][1]);
    }
    return value;
  }

  function translateText(value) {
    if (!isEnglish() || !value || !CJK.test(value)) return value;
    var lead = (value.match(/^\s*/) || [''])[0];
    var trail = (value.match(/\s*$/) || [''])[0];
    var core = value.slice(lead.length, value.length - trail.length);
    if (!core) return value;
    var key = normalize(core);
    var translated = dictionary[key];
    if (!translated) translated = patternTranslate(core);
    if (!translated || translated === core) return value;
    return lead + translated + trail;
  }

  function translateAttribute(value) {
    if (!isEnglish() || !value || !CJK.test(value)) return value;
    var key = normalize(value);
    return dictionary[key] || translateText(value);
  }

  function shouldSkip(node) {
    var parent = node.nodeType === 1 ? node : node.parentElement;
    if (!parent) return false;
    var tag = parent.tagName;
    if (tag === 'SCRIPT' || tag === 'STYLE' || tag === 'NOSCRIPT' || tag === 'CODE' ||
      tag === 'PRE' || tag === 'TEXTAREA' || tag === 'KBD' || tag === 'SAMP') return true;
    return Boolean(parent.closest(
      '.prose, .markdown-body, .release-markdown, .template-email-preview, [contenteditable], .notranslate, [data-no-i18n], ' +
      '.post-card-title, .post-card-excerpt, .post-card-tags, .post-card-kicker a, ' +
      '.article-title, .article-kicker a, .article-tags, ' +
      '.comment-name, .comment-text, .comment-avatar, ' +
      '.nav-item-name, .nav-item-desc, .nav-group-title, .nav-group-desc, .nav-icon, .nav-icon-text, ' +
      '.friend-name, .friend-desc, .friend-avatar, ' +
      '#brand-name, #brand-tagline, #footer-name, #footer-desc, #footer-custom, #footer-copyright, ' +
      '.state-brand-name, .state-brand-mark, .brand-mark, ' +
      '.search-result-title, .search-result-excerpt, .search-result-meta, ' +
      '.category-link span:first-child, .tag-cloud-link span:first-child'
    ));
  }

  function applyTextNode(node) {
    if (!node || node.nodeType !== 3 || shouldSkip(node)) return;
    var current = node.nodeValue;
    if (!current) return;
    var state = textState.get(node);
    if (state && state.applied === current) return;
    if (!CJK.test(current)) {
      if (state && current === state.original) textState.delete(node);
      return;
    }
    var next = translateText(current);
    if (next === current) return;
    if (!state) state = {};
    if (!state.original) state.original = current;
    state.applied = next;
    textState.set(node, state);
    node.nodeValue = next;
  }

  function applyAttributes(element) {
    if (!element || element.nodeType !== 1 || shouldSkip(element)) return;
    var states = attrState.get(element);
    for (var i = 0; i < ATTRS.length; i += 1) {
      var name = ATTRS[i];
      var current = element.getAttribute(name);
      if (!current || !CJK.test(current)) continue;
      var state = states && states[name];
      var next = translateAttribute(current);
      if (next === current) continue;
      if (!states) { states = {}; attrState.set(element, states); }
      if (!state) state = states[name] = { original: current };
      state.applied = next;
      states[name] = state;
      element.setAttribute(name, next);
    }
  }

  function walk(root) {
    if (!root) return;
    if (root.nodeType === 3) { applyTextNode(root); return; }
    if (root.nodeType !== 1 && root.nodeType !== 9 && root.nodeType !== 11) return;
    if (root.nodeType === 1) applyAttributes(root);
    var walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT | NodeFilter.SHOW_ELEMENT, {
      acceptNode: function (node) {
        if (shouldSkip(node)) return NodeFilter.FILTER_REJECT;
        if (node.nodeType === 1) applyAttributes(node);
        return NodeFilter.FILTER_ACCEPT;
      },
    });
    var node = walker.nextNode();
    while (node) {
      if (node.nodeType === 3) applyTextNode(node);
      node = walker.nextNode();
    }
  }

  function restore(root) {
    if (!root) return;
    var walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT | NodeFilter.SHOW_ELEMENT, null);
    var node = walker.nextNode();
    while (node) {
      if (node.nodeType === 3) {
        var state = textState.get(node);
        if (state && state.original && node.nodeValue !== state.original) node.nodeValue = state.original;
        textState.delete(node);
      } else if (node.nodeType === 1) {
        var states = attrState.get(node);
        if (states) {
          Object.keys(states).forEach(function (name) {
            var st = states[name];
            if (st && st.original) node.setAttribute(name, st.original);
          });
          attrState.delete(node);
        }
      }
      node = walker.nextNode();
    }
  }

  function applyDocumentTitle() {
    if (!document.title) return;
    if (!titleState.original || document.title !== titleState.applied) {
      titleState.original = document.title;
    }
    if (!isEnglish()) {
      if (titleState.original && document.title !== titleState.original) document.title = titleState.original;
      return;
    }
    // Titles look like "Search · Site". Translate only segments that exactly
    // match interface labels; post, page and category names stay as authored.
    var parts = titleState.original.split(' · ');
    if (parts.length < 2) return;
    var changed = false;
    var next = parts.map(function (part) {
      var translated = translateText(part);
      if (translated !== part) changed = true;
      return translated;
    }).join(' · ');
    if (!changed || next === document.title) {
      titleState.applied = document.title;
      return;
    }
    titleState.applied = next;
    document.title = next;
  }

  function startObserver() {
    if (observer || typeof MutationObserver !== 'function') return;
    observer = new MutationObserver(function (mutations) {
      if (applying || !isEnglish()) return;
      applying = true;
      try {
        for (var i = 0; i < mutations.length; i += 1) {
          var mutation = mutations[i];
          if (mutation.type === 'characterData') applyTextNode(mutation.target);
          else if (mutation.type === 'attributes') applyAttributes(mutation.target);
          else {
            for (var j = 0; j < mutation.addedNodes.length; j += 1) walk(mutation.addedNodes[j]);
          }
        }
        applyDocumentTitle();
      } finally {
        applying = false;
      }
    });
    observer.observe(document.documentElement, {
      childList: true,
      subtree: true,
      characterData: true,
      attributes: true,
      attributeFilter: ATTRS,
    });
  }

  function setLanguage(next) {
    var lang = String(next || '').toLowerCase().indexOf('zh') === 0 ? 'zh-CN' : 'en';
    language = lang === 'zh-CN' ? 'zh-CN' : 'en';
    document.documentElement.lang = language;
    if (!isEnglish()) {
      restore(document.body || document.documentElement);
      applyDocumentTitle();
      return Promise.resolve('zh-CN');
    }
    return loadDictionary().then(function () {
      if (!isEnglish()) return language;
      applying = true;
      try {
        walk(document.body || document.documentElement);
        applyDocumentTitle();
      } finally { applying = false; }
      startObserver();
      return language;
    });
  }

  function translate(value) {
    return translateText(value);
  }

  function untranslated(root) {
    var out = [];
    var walker = document.createTreeWalker(root || document.body, NodeFilter.SHOW_TEXT, null);
    var node;
    while ((node = walker.nextNode())) {
      if (!shouldSkip(node) && CJK.test(node.nodeValue || '')) out.push(node.nodeValue.trim());
    }
    return out;
  }

  global.MoteI18n = {
    setLanguage: setLanguage,
    translate: translate,
    untranslated: untranslated,
    get language() { return language; },
  };
}(window));
