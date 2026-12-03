/* Mote admin — comments, media, settings, account and update screens. */

import {
  api, h, svgIcon, button, linkButton, field, setFieldError, checkboxField,
  toast, confirmDialog, formModal, openModal, emptyState, errorState,
  loadingState, pagination, formatDateTime, formatDate, formatNumber,
  formatBytes, formatRelative, statusBadge, statusLabel, copyText, isHttpUrl,
  safeHref, setButtonBusy, textInput, truncate,
} from './core.js';

/* ------------------------------------------------------------------ */
/* Shared bits                                                         */
/* ------------------------------------------------------------------ */

function option(value, label, selected = false) {
  return h('option', { value, selected }, label);
}

function sectionCard(title, { description = '', actions = null, body = null, className = '' } = {}) {
  return h('section', { class: `card settings-section ${className}`.trim() },
    h('div', { class: 'card-header' },
      h('div', {},
        h('h2', { class: 'card-title' }, title),
        description ? h('p', { class: 'card-desc' }, description) : null),
      actions ? h('div', { class: 'card-actions' }, actions) : null),
    h('div', { class: 'card-body' }, body));
}

function rowAction(icon, label, onClick, { variant = 'ghost', disabled = false } = {}) {
  return button('', {
    icon,
    variant,
    size: 'sm',
    title: label,
    ariaLabel: label,
    disabled,
    onClick,
  });
}

function inlineError(message) {
  return h('p', { class: 'inline-error', role: 'alert' }, message);
}

/* ------------------------------------------------------------------ */
/* Comments                                                            */
/* ------------------------------------------------------------------ */

function commentsHash({ page = 1, status = '' } = {}) {
  const params = new URLSearchParams();
  if (status) params.set('status', status);
  if (page > 1) params.set('page', String(page));
  const query = params.toString();
  return `#/comments${query ? `?${query}` : ''}`;
}

export async function commentsPage({ query, ctx }) {
  const page = Math.max(1, parseInt(query.get('page') || '1', 10) || 1);
  const status = query.get('status') || '';
  const params = new URLSearchParams({ page: String(page), limit: '20' });
  if (status) params.set('status', status);

  const res = await api(`/api/admin/comments?${params.toString()}`);
  const comments = Array.isArray(res.data) ? res.data : [];
  const meta = res.meta && res.meta.pagination ? res.meta.pagination : {};

  const statusSelect = h('select', { class: 'input input-sm', 'aria-label': '按评论状态筛选' },
    option('', '全部评论', status === ''),
    option('pending', '待审核', status === 'pending'),
    option('approved', '已通过', status === 'approved'),
    option('spam', '垃圾评论', status === 'spam'),
    option('rejected', '已拒绝', status === 'rejected'));
  statusSelect.addEventListener('change', () => {
    location.hash = commentsHash({ status: statusSelect.value });
  });

  const root = h('div', { class: 'page-stack' });
  root.append(h('div', { class: 'toolbar card' },
    h('div', { class: 'toolbar-filters' }, statusSelect,
      h('span', { class: 'toolbar-count' }, meta.total ? `共 ${formatNumber(meta.total)} 条` : '')),
    h('div', { class: 'toolbar-actions' },
      button('刷新', { icon: 'refresh', size: 'sm', onClick: () => ctx.reload() }))));

  if (!comments.length) {
    root.append(emptyState({
      icon: 'message',
      title: status ? '没有符合条件的评论' : '还没有评论',
      description: status === 'pending' ? '所有评论都处理完了，感谢你的维护。' : '访客的评论会显示在这里。',
      action: status
        ? button('查看全部评论', { onClick: () => { location.hash = '#/comments'; } })
        : null,
    }));
    return root;
  }

  async function updateStatus(comment, nextStatus, btn) {
    setButtonBusy(btn, true, '处理中…');
    try {
      await api(`/api/admin/comments/${encodeURIComponent(comment.id)}`, {
        method: 'PUT',
        body: { status: nextStatus },
      });
      toast(`评论已标记为「${statusLabel(nextStatus)}」`, 'success');
      ctx.reload();
    } catch (err) {
      toast(err.message, 'error');
      setButtonBusy(btn, false);
    }
  }

  async function removeComment(comment, btn) {
    const ok = await confirmDialog({
      title: '删除评论',
      message: `确定删除 ${comment.name || '匿名访客'} 的这条评论吗？此操作不可恢复。`,
      confirmText: '删除',
    });
    if (!ok) return;
    setButtonBusy(btn, true, '删除中…');
    try {
      await api(`/api/admin/comments/${encodeURIComponent(comment.id)}`, { method: 'DELETE' });
      toast('评论已删除', 'success');
      ctx.reload();
    } catch (err) {
      toast(err.message, 'error');
      setButtonBusy(btn, false);
    }
  }

  const table = h('table', { class: 'data-table comments-table' },
    h('thead', {},
      h('tr', {},
        h('th', { scope: 'col' }, '评论者'),
        h('th', { scope: 'col' }, '内容'),
        h('th', { scope: 'col' }, '文章'),
        h('th', { scope: 'col' }, '状态'),
        h('th', { scope: 'col' }, '时间'),
        h('th', { scope: 'col', class: 'actions-col' }, '操作'))),
    h('tbody', {}, comments.map((comment) => {
      const approve = rowAction('check', '通过评论', (event) => {
        updateStatus(comment, 'approved', event.currentTarget);
      }, { disabled: comment.status === 'approved' });
      const reject = rowAction('x', '拒绝评论', (event) => {
        updateStatus(comment, 'rejected', event.currentTarget);
      }, { disabled: comment.status === 'rejected' });
      const spam = rowAction('shield', '标记为垃圾', (event) => {
        updateStatus(comment, 'spam', event.currentTarget);
      }, { disabled: comment.status === 'spam' });
      const remove = rowAction('trash', '删除评论', (event) => {
        removeComment(comment, event.currentTarget);
      }, { variant: 'danger' });
      return h('tr', {},
        h('td', {},
          h('div', { class: 'cell-strong' }, comment.name || '匿名访客'),
          comment.email ? h('div', { class: 'row-sub' }, comment.email) : null,
          comment.ip ? h('div', { class: 'row-sub mono' }, comment.ip) : null),
        h('td', { class: 'comment-cell' },
          h('p', { class: 'comment-text' }, truncate(comment.content || '', 180))),
        h('td', {},
          h('div', { class: 'cell-strong' }, comment.post_title || `文章 #${comment.post_id}`),
          comment.parent_id ? h('div', { class: 'row-sub' }, `回复 #${comment.parent_id}`) : null),
        h('td', {}, statusBadge(comment.status)),
        h('td', { class: 'nowrap muted' }, formatDateTime(comment.created_at)),
        h('td', { class: 'actions-col' },
          h('div', { class: 'cell-actions' }, approve, reject, spam, remove)));
    })));

  root.append(h('div', { class: 'card' }, h('div', { class: 'table-wrap' }, table)));
  const pager = pagination(meta, (nextPage) => {
    location.hash = commentsHash({ page: nextPage, status });
  });
  if (pager) root.append(pager);
  return root;
}

/* ------------------------------------------------------------------ */
/* Media                                                               */
/* ------------------------------------------------------------------ */

function mediaHash({ page = 1, q = '' } = {}) {
  const params = new URLSearchParams();
  if (q) params.set('q', q);
  if (page > 1) params.set('page', String(page));
  const query = params.toString();
  return `#/media${query ? `?${query}` : ''}`;
}

const ACCEPTED_MEDIA = 'image/jpeg,image/png,image/gif,image/webp,image/avif,application/pdf';

export async function mediaPage({ query, ctx }) {
  const page = Math.max(1, parseInt(query.get('page') || '1', 10) || 1);
  const q = (query.get('q') || '').trim();
  const params = new URLSearchParams({ page: String(page), limit: '24' });
  if (q) params.set('q', q);

  const res = await api(`/api/admin/media?${params.toString()}`);
  const items = Array.isArray(res.data) ? res.data : [];
  const meta = res.meta && res.meta.pagination ? res.meta.pagination : {};

  const root = h('div', { class: 'page-stack' });

  const fileInput = h('input', {
    type: 'file',
    accept: ACCEPTED_MEDIA,
    hidden: true,
    'aria-hidden': 'true',
    tabindex: '-1',
  });
  const uploadBtn = button('上传文件', { variant: 'primary', icon: 'upload', onClick: () => fileInput.click() });

  const searchInput = h('input', {
    class: 'input input-sm',
    type: 'search',
    value: q,
    placeholder: '搜索文件名…',
    'aria-label': '搜索媒体文件',
  });
  const form = h('form', { class: 'filter-form', role: 'search' },
    searchInput,
    button('搜索', { size: 'sm', icon: 'search', type: 'submit' }));
  form.addEventListener('submit', (event) => {
    event.preventDefault();
    location.hash = mediaHash({ q: searchInput.value.trim() });
  });

  const toolbar = h('div', { class: 'toolbar card' },
    h('div', { class: 'toolbar-filters' }, form,
      h('span', { class: 'toolbar-count' }, meta.total ? `共 ${formatNumber(meta.total)} 个文件` : '')),
    h('div', { class: 'toolbar-actions' }, uploadBtn));
  root.append(toolbar);

  async function uploadFile(file) {
    if (!file) return;
    if (file.size > 25 * 1024 * 1024) {
      toast('文件不能超过 25MB', 'error');
      return;
    }
    setButtonBusy(uploadBtn, true, '上传中…');
    const data = new FormData();
    data.append('file', file, file.name);
    try {
      const uploaded = await api('/api/admin/media', { method: 'POST', body: data });
      const media = uploaded.data || {};
      toast(`已上传 ${media.filename || file.name}`, 'success');
      ctx.reload();
    } catch (err) {
      toast(err.message, 'error');
      setButtonBusy(uploadBtn, false);
      fileInput.value = '';
    }
  }

  fileInput.addEventListener('change', () => {
    const [file] = fileInput.files || [];
    uploadFile(file);
  });

  const dropZone = h('div', {
    class: 'upload-zone',
    tabindex: '0',
    role: 'button',
    'aria-label': '上传媒体文件',
  },
  h('span', { class: 'upload-zone-icon' }, svgIcon('upload')),
  h('strong', {}, '拖拽文件到这里，或点击选择文件'),
  h('span', { class: 'muted small' }, '支持 JPG / PNG / GIF / WebP / AVIF 图片与 PDF，单文件最大 25MB；图片会自动转为多尺寸 WebP'),
  uploadBtn.cloneNode(true));
  const zoneButton = dropZone.querySelector('button');
  if (zoneButton) zoneButton.addEventListener('click', (event) => {
    event.stopPropagation();
    fileInput.click();
  });
  dropZone.addEventListener('click', () => fileInput.click());
  dropZone.addEventListener('keydown', (event) => {
    if (event.key === 'Enter' || event.key === ' ') {
      event.preventDefault();
      fileInput.click();
    }
  });
  dropZone.addEventListener('dragover', (event) => {
    event.preventDefault();
    dropZone.classList.add('is-dragover');
  });
  dropZone.addEventListener('dragleave', () => dropZone.classList.remove('is-dragover'));
  dropZone.addEventListener('drop', (event) => {
    event.preventDefault();
    dropZone.classList.remove('is-dragover');
    const [file] = event.dataTransfer ? event.dataTransfer.files : [];
    uploadFile(file);
  });
  root.append(dropZone, fileInput);

  if (!items.length) {
    root.append(emptyState({
      icon: 'image',
      title: q ? '没有找到匹配的文件' : '还没有上传媒体',
      description: q ? '换一个关键词试试。' : '上传图片后，可以在文章、页面和瞬间中引用它们。',
      action: q ? button('清除搜索', { onClick: () => { location.hash = '#/media'; } }) : null,
    }));
    return root;
  }

  async function removeMedia(item, btn) {
    const ok = await confirmDialog({
      title: '删除媒体文件',
      message: `确定删除「${item.filename || item.path}」吗？引用该文件的页面将无法显示图片。`,
      confirmText: '删除',
    });
    if (!ok) return;
    setButtonBusy(btn, true, '删除中…');
    try {
      await api(`/api/admin/media/${encodeURIComponent(item.id)}`, { method: 'DELETE' });
      toast('文件已删除', 'success');
      ctx.reload();
    } catch (err) {
      toast(err.message, 'error');
      setButtonBusy(btn, false);
    }
  }

  const grid = h('div', { class: 'media-grid' }, items.map((item) => {
    const image = /^image\//i.test(item.mime || '');
    const href = safeHref(item.path);
    const variants = Array.isArray(item.variants) ? item.variants : [];
    const srcset = variants.map((variant) => `${variant.path} ${variant.width}w`).join(', ');
    const preview = image
      ? h('a', { class: 'media-thumb', href, target: '_blank', rel: 'noopener noreferrer', title: '查看大图' },
        h('img', {
          src: item.thumbnail || item.path,
          srcset: srcset || null,
          sizes: '(max-width: 720px) 50vw, 240px',
          alt: item.filename || '',
          loading: 'lazy',
          decoding: 'async',
        }))
      : h('a', { class: 'media-thumb media-thumb-file', href, target: '_blank', rel: 'noopener noreferrer', title: '打开文件' },
        svgIcon('file'),
        h('span', { class: 'media-ext' }, (item.filename || '').split('.').pop().toUpperCase() || 'FILE'));

    const copyBtn = button('复制路径', {
      size: 'sm',
      icon: 'copy',
      onClick: async (event) => {
        const btn = event.currentTarget;
        const ok = await copyText(item.path);
        toast(ok ? '路径已复制到剪贴板' : '复制失败，请手动选择路径', ok ? 'success' : 'error');
        if (ok) setButtonBusy(btn, false);
      },
    });
    const deleteBtn = rowAction('trash', '删除文件', (event) => {
      removeMedia(item, event.currentTarget);
    }, { variant: 'danger' });

    return h('article', { class: 'media-card card' },
      preview,
      h('div', { class: 'media-card-body' },
        h('div', { class: 'media-name', title: item.filename || item.path }, item.filename || item.path),
        h('div', { class: 'media-meta' },
          h('span', {}, formatBytes(item.size)),
          item.width && item.height ? h('span', {}, `${item.width} × ${item.height}`) : null,
          variants.length ? h('span', {}, `${variants.length} 个 WebP 尺寸`) : null,
          h('span', {}, formatDate(item.created_at)))),
      h('div', { class: 'media-card-actions' },
        h('code', { class: 'media-path', title: item.path }, item.path),
        h('div', { class: 'media-buttons' }, copyBtn, deleteBtn)));
  }));

  root.append(grid);
  const pager = pagination(meta, (nextPage) => {
    location.hash = mediaHash({ page: nextPage, q });
  });
  if (pager) root.append(pager);
  return root;
}

/* ------------------------------------------------------------------ */
/* Update panel                                                        */
/* ------------------------------------------------------------------ */

function renderUpdateState(body, state) {
  body.replaceChildren();
  if (!state) {
    body.append(h('p', { class: 'muted' }, '暂无更新信息。'));
    return;
  }
  if (state.error) {
    body.append(h('div', { class: 'notice notice-warning' }, svgIcon('alert-circle'),
      h('span', {}, `检查更新失败：${state.error}`)));
  }
  const current = state.current || '';
  const latest = state.latest || '';
  const card = h('div', { class: 'update-state' },
    h('div', { class: 'update-versions' },
      h('div', { class: 'update-version' },
        h('span', { class: 'muted small' }, '当前版本'),
        h('strong', { class: 'mono' }, current || '未知')),
      h('span', { class: 'update-arrow', 'aria-hidden': 'true' }, '→'),
      h('div', { class: 'update-version' },
        h('span', { class: 'muted small' }, '最新版本'),
        h('strong', { class: 'mono' }, latest || '未知'))),
    state.checked_at ? h('p', { class: 'muted small' }, `上次检查：${formatRelative(state.checked_at)}`) : null);

  if (state.has_update) {
    const release = safeHref(state.release_url);
    card.prepend(h('div', { class: 'update-banner' },
      h('span', { class: 'update-banner-icon' }, svgIcon('spark')),
      h('div', {},
        h('strong', {}, `发现新版本 ${latest}`),
        h('p', {}, '建议先阅读发布说明并备份数据，再进行升级。'),
        release ? h('a', {
          class: 'btn btn-primary btn-sm',
          href: release,
          target: '_blank',
          rel: 'noopener noreferrer',
        }, h('span', {}, '查看 Release'), svgIcon('external')) : null)));
    if (state.release_notes) {
      card.append(h('details', { class: 'release-notes' },
        h('summary', {}, '发布说明'),
        h('pre', {}, state.release_notes)));
    }
  } else if (!state.error && latest) {
    card.append(h('div', { class: 'notice notice-success' }, svgIcon('check-circle'),
      h('span', {}, '当前已是最新版本。')));
  }
  body.append(card);
}

export function updatePanel(initialState = undefined) {
  const body = h('div', { class: 'update-body' });
  const checkBtn = button('检查更新', { icon: 'refresh', size: 'sm' });
  const panel = sectionCard('版本与更新', {
    description: '从 GitHub Releases 检查是否有新版本可用。',
    actions: checkBtn,
    body,
  });

  let state = initialState;
  let loaded = initialState !== undefined;

  async function load() {
    body.replaceChildren(loadingState('正在读取更新状态…'));
    try {
      const res = await api('/api/admin/update');
      const data = res.data || {};
      if (!data.enabled) {
        body.replaceChildren(h('p', { class: 'muted' }, '当前构建未启用更新检查。'));
        checkBtn.disabled = true;
        return;
      }
      state = data.state;
      renderUpdateState(body, state);
    } catch (err) {
      body.replaceChildren(errorState(err, load));
    }
  }

  checkBtn.addEventListener('click', async () => {
    setButtonBusy(checkBtn, true, '检查中…');
    try {
      const res = await api('/api/admin/update/check', { method: 'POST' });
      const data = res.data || {};
      if (!data.enabled) {
        body.replaceChildren(h('p', { class: 'muted' }, '当前构建未启用更新检查。'));
        checkBtn.disabled = true;
        return;
      }
      state = data.state;
      renderUpdateState(body, state);
      if (!state || !state.error) toast('更新检查完成', 'success');
    } catch (err) {
      toast(err.message, 'error');
    } finally {
      setButtonBusy(checkBtn, false);
    }
  });

  if (loaded) renderUpdateState(body, state);
  else load();

  return panel;
}

/* ------------------------------------------------------------------ */
/* Settings                                                            */
/* ------------------------------------------------------------------ */

function timezoneField(value) {
  const input = textInput(value || 'Asia/Shanghai', {
    list: 'timezone-options',
    placeholder: 'Asia/Shanghai',
    autocomplete: 'off',
  });
  const datalist = h('datalist', { id: 'timezone-options' },
    ['Asia/Shanghai', 'Asia/Tokyo', 'Asia/Singapore', 'Europe/London', 'Europe/Berlin',
      'America/New_York', 'America/Los_Angeles', 'UTC'].map((tz) => h('option', { value: tz })));
  const wrap = field('时区', input, { hint: 'IANA 时区名称，例如 Asia/Shanghai。用于展示文章发布时间。' });
  wrap.append(datalist);
  return { wrap, input };
}

export async function settingsPage({ ctx }) {
  const res = await api('/api/admin/settings');
  const data = res.data || {};
  const site = data.site || {};
  const system = data.system || {};

  const titleInput = textInput(site.title || '', { maxlength: '80', required: true });
  const titleField = field('站点标题', titleInput, { required: true, hint: '显示在浏览器标题和页头。' });
  const descInput = h('textarea', { class: 'input', rows: 3, maxlength: '500' }, site.description || '');
  const logoInput = textInput(site.logo || '', { placeholder: 'https://example.com/logo.png 或 /logo.svg' });
  const logoField = field('Logo URL', logoInput, { hint: '必须是以 http(s) 开头的地址或站内 / 路径。' });
  const frontendInput = textInput(site.frontend_url || '', { placeholder: 'https://blog.example.com' });
  const frontendField = field('前端域名', frontendInput, { hint: '用于生成分享链接、RSS 和 CORS 判断。' });
  const backendInput = textInput(site.backend_url || '', { placeholder: 'https://api.example.com' });
  const backendField = field('后端域名', backendInput, { hint: 'API 与媒体文件的访问地址。' });
  const footerInput = textInput(site.footer || '', { maxlength: '200' });
  const icpInput = textInput(site.icp || '', { maxlength: '80' });
  const analyticsInput = h('textarea', {
    class: 'input',
    rows: 4,
    placeholder: '粘贴统计代码（会注入到公开站点页面底部）',
    spellcheck: 'false',
  }, site.analytics || '');
  const corsInput = textInput(site.cors_origins || '', { placeholder: 'https://a.com, https://b.com' });
  const commentsEnabled = checkboxField('启用评论', Boolean(site.comments_enabled), {
    hint: '关闭后访客无法提交新评论。',
  });
  const commentsModeration = checkboxField('评论需要审核', Boolean(site.comments_moderation), {
    hint: '开启后新评论默认为待审核状态。',
  });
  const postsPerPage = h('input', {
    class: 'input',
    type: 'number',
    min: '1',
    max: '50',
    step: '1',
    value: String(site.posts_per_page || 10),
  });
  const timezone = timezoneField(site.timezone);

  const formError = h('div', { class: 'form-error', role: 'alert', hidden: true });
  const saveBtn = button('保存设置', { variant: 'primary', icon: 'check', type: 'submit' });
  const resetBtn = button('重新加载', {
    icon: 'refresh',
    onClick: () => ctx.reload(),
  });

  const siteForm = h('form', { class: 'form-stack', novalidate: true },
    formError,
    titleField,
    field('站点描述', descInput, { hint: '最多 500 个字符，用于 SEO 描述和页脚。' }),
    h('div', { class: 'form-grid' },
      logoField,
      field('页脚文本', footerInput, { hint: '例如版权声明，可留空。' })),
    h('div', { class: 'form-grid' },
      frontendField,
      backendField),
    h('div', { class: 'form-grid' },
      field('ICP 备案号', icpInput, { hint: '展示在前台页脚，可留空。' }),
      field('每页文章数', postsPerPage, { hint: '1 – 50，影响公开文章列表分页。' })),
    field('CORS 允许来源', corsInput, { hint: '多个来源用逗号分隔；前端与后端分离部署时使用。' }),
    field('统计代码', analyticsInput, { hint: '原样注入到公开页面，请只粘贴可信代码。' }),
    timezone.wrap,
    h('div', { class: 'form-grid' }, commentsEnabled, commentsModeration),
    h('div', { class: 'form-actions' }, resetBtn, saveBtn));

  function showFormError(message) {
    formError.textContent = message || '';
    formError.hidden = !message;
    if (message) formError.scrollIntoView({ behavior: 'smooth', block: 'center' });
  }

  function validateSite() {
    if (!titleInput.value.trim()) {
      setFieldError(titleField, '请填写站点标题。');
      titleInput.focus();
      return '请填写站点标题。';
    }
    setFieldError(titleField, '');
    if (logoInput.value.trim()) {
      const logo = logoInput.value.trim();
      if (!isHttpUrl(logo) && !(logo.startsWith('/') && !logo.startsWith('//'))) {
        setFieldError(logoField, 'Logo 必须是 http(s) 地址或站内 / 路径。');
        return 'Logo 地址格式不正确。';
      }
    }
    setFieldError(logoField, '');
    for (const [inputWrap, input] of [[frontendField, frontendInput], [backendField, backendInput]]) {
      const value = input.value.trim();
      if (value && !isHttpUrl(value)) {
        setFieldError(inputWrap, '请输入完整的 http(s) 地址。');
        input.focus();
        return '域名地址格式不正确。';
      }
      setFieldError(inputWrap, '');
    }
    const n = Number(postsPerPage.value);
    if (!Number.isInteger(n) || n < 1 || n > 50) {
      showFormError('每页文章数必须是 1 到 50 之间的整数。');
      postsPerPage.focus();
      return '每页文章数格式不正确。';
    }
    if (!timezone.input.value.trim()) {
      showFormError('请填写时区，例如 Asia/Shanghai。');
      timezone.input.focus();
      return '请填写时区。';
    }
    return '';
  }

  siteForm.addEventListener('submit', async (event) => {
    event.preventDefault();
    const error = validateSite();
    if (error) {
      showFormError(error);
      return;
    }
    showFormError('');
    setButtonBusy(saveBtn, true, '保存中…');
    try {
      await api('/api/admin/settings', {
        method: 'PUT',
        body: {
          site: {
            title: titleInput.value.trim(),
            description: descInput.value.trim(),
            logo: logoInput.value.trim(),
            frontend_url: frontendInput.value.trim(),
            backend_url: backendInput.value.trim(),
            footer: footerInput.value.trim(),
            icp: icpInput.value.trim(),
            analytics: analyticsInput.value.trim(),
            cors_origins: corsInput.value.trim(),
            comments_enabled: commentsEnabled.control.checked,
            comments_moderation: commentsModeration.control.checked,
            posts_per_page: Number(postsPerPage.value),
            timezone: timezone.input.value.trim(),
          },
        },
      });
      toast('站点设置已保存', 'success');
      // The backend normalises values and syncs the bootstrap config, so pull
      // the authoritative settings again instead of trusting local form state.
      window.setTimeout(() => ctx.reload(), 500);
    } catch (err) {
      showFormError(err.message);
      toast(err.message, 'error');
    } finally {
      setButtonBusy(saveBtn, false);
    }
  });

  const root = h('div', { class: 'page-stack settings-page' });
  root.append(sectionCard('站点设置', {
    description: '这些信息会展示在公开站点，并影响 RSS、分享链接和评论行为。',
    actions: linkButton('访问站点', '/', { icon: 'external', size: 'sm', target: '_blank' }),
    body: siteForm,
  }));

  /* Comment notifications */
  let notification = {};
  let notificationLoadError = '';
  try {
    const notifyRes = await api('/api/admin/notify');
    notification = notifyRes.data || {};
  } catch (err) {
    notificationLoadError = err.message;
  }

  const notifyEnabled = checkboxField('启用评论通知', Boolean(notification.enabled), {
    hint: '新评论会通知站长；评论审核通过或被回复时会邮件通知评论者。',
  });
  const smtpHost = textInput(notification.smtp_host || '', { placeholder: 'smtp.example.com', autocomplete: 'off' });
  const smtpPort = h('input', {
    class: 'input', type: 'number', min: '1', max: '65535', step: '1',
    value: String(notification.smtp_port || 587),
  });
  const smtpUser = textInput(notification.smtp_username || '', { placeholder: 'noreply@example.com', autocomplete: 'off' });
  const smtpPassword = h('input', {
    class: 'input', type: 'password', autocomplete: 'new-password',
    placeholder: notification.password_set ? '已设置，留空保持不变' : 'SMTP 密码或授权码',
  });
  const smtpFrom = textInput(notification.smtp_from || '', { placeholder: 'Mote <noreply@example.com>', autocomplete: 'off' });
  const smtpTLS = h('select', { class: 'input' },
    option('starttls', 'STARTTLS（587）', (notification.smtp_tls || 'starttls') === 'starttls'),
    option('tls', 'TLS（465）', notification.smtp_tls === 'tls'),
    option('none', '不加密（仅内网）', notification.smtp_tls === 'none'));
  const adminEmail = textInput(notification.admin_email || '', { placeholder: '你接收评论通知的邮箱', autocomplete: 'off' });
  const barkEnabled = checkboxField('启用 Bark 推送', Boolean(notification.bark_enabled), {
    hint: '新评论会推送到 Bark；可填自建 Bark 服务地址。',
  });
  const barkServer = textInput(notification.bark_server || 'https://api.day.app', { placeholder: 'https://api.day.app', autocomplete: 'off' });
  const barkKey = h('input', {
    class: 'input', type: 'password', autocomplete: 'new-password',
    placeholder: notification.bark_key_set ? '已设置，留空保持不变' : 'Bark Device Key',
  });
  const barkGroup = textInput(notification.bark_group || '', { placeholder: 'Mote（可选）', autocomplete: 'off' });

  const notifyError = h('div', { class: 'form-error', role: 'alert', hidden: true });
  const notifySave = button('保存通知设置', { variant: 'primary', icon: 'check', type: 'submit' });
  const notifyTest = button('发送测试', { variant: 'secondary', icon: 'bell', type: 'button' });
  const notifyForm = h('form', { class: 'form-stack', novalidate: true },
    notifyError,
    notificationLoadError ? inlineError(`通知配置加载失败：${notificationLoadError}`) : null,
    notifyEnabled,
    h('div', { class: 'form-grid' },
      field('SMTP 服务器', smtpHost, { hint: '例如 smtp.qq.com、smtp.gmail.com。' }),
      field('端口', smtpPort, { hint: '465 用 TLS，587 通常用 STARTTLS。' })),
    h('div', { class: 'form-grid' },
      field('SMTP 用户名', smtpUser),
      field('SMTP 密码', smtpPassword, { hint: 'QQ/163 等邮箱请使用授权码。' })),
    h('div', { class: 'form-grid' },
      field('发件人', smtpFrom, { hint: '可写 “Mote <noreply@example.com>”。' }),
      field('加密方式', smtpTLS)),
    field('站长邮箱', adminEmail, { hint: '接收新评论邮件；留空则只发 Bark。' }),
    h('div', { class: 'form-grid' },
      barkEnabled,
      field('Bark 服务地址', barkServer, { hint: '默认 https://api.day.app。' })),
    h('div', { class: 'form-grid' },
      field('Bark Device Key', barkKey),
      field('Bark 分组', barkGroup)),
    h('div', { class: 'form-actions' }, notifyTest, notifySave));

  function showNotifyError(message) {
    notifyError.textContent = message || '';
    notifyError.hidden = !message;
    if (message) notifyError.scrollIntoView({ behavior: 'smooth', block: 'center' });
  }

  notifyForm.addEventListener('submit', async (event) => {
    event.preventDefault();
    showNotifyError('');
    setButtonBusy(notifySave, true, '保存中…');
    try {
      const body = {
        enabled: notifyEnabled.control.checked,
        smtp_host: smtpHost.value.trim(),
        smtp_port: Number(smtpPort.value) || 587,
        smtp_username: smtpUser.value.trim(),
        smtp_password: smtpPassword.value,
        smtp_from: smtpFrom.value.trim(),
        smtp_tls: smtpTLS.value,
        admin_email: adminEmail.value.trim(),
        bark_enabled: barkEnabled.control.checked,
        bark_server: barkServer.value.trim(),
        bark_device_key: barkKey.value,
        bark_group: barkGroup.value.trim(),
      };
      const saved = await api('/api/admin/notify', { method: 'PUT', body });
      notification = saved.data || {};
      smtpPassword.value = '';
      barkKey.value = '';
      smtpPassword.placeholder = notification.password_set ? '已设置，留空保持不变' : 'SMTP 密码或授权码';
      barkKey.placeholder = notification.bark_key_set ? '已设置，留空保持不变' : 'Bark Device Key';
      toast('通知设置已保存', 'success');
    } catch (err) {
      showNotifyError(err.message);
      toast(err.message, 'error');
    } finally {
      setButtonBusy(notifySave, false);
    }
  });

  notifyTest.addEventListener('click', async () => {
    showNotifyError('');
    setButtonBusy(notifyTest, true, '发送中…');
    try {
      const result = await api('/api/admin/notify/test', { method: 'POST' });
      const sent = result.data && Array.isArray(result.data.sent) ? result.data.sent.join('、') : '通知';
      toast(`测试已发送：${sent}`, 'success');
    } catch (err) {
      showNotifyError(err.message);
      toast(err.message, 'error');
    } finally {
      setButtonBusy(notifyTest, false);
    }
  });

  root.append(sectionCard('评论通知', {
    description: 'SMTP 邮件通知评论者，Bark 将新评论推送到你的手机。保存后可发送测试。',
    body: notifyForm,
  }));

  const accountGrid = h('div', { class: 'settings-grid' });
  root.append(accountGrid);

  /* Password */
  const currentPassword = h('input', { class: 'input', type: 'password', autocomplete: 'current-password' });
  const newPassword = h('input', { class: 'input', type: 'password', autocomplete: 'new-password' });
  const confirmPassword = h('input', { class: 'input', type: 'password', autocomplete: 'new-password' });
  const passwordError = h('div', { class: 'form-error', role: 'alert', hidden: true });
  const passwordBtn = button('修改密码', { variant: 'secondary', icon: 'shield', type: 'submit' });
  const passwordForm = h('form', { class: 'form-stack', novalidate: true },
    passwordError,
    field('当前密码', currentPassword, { required: true }),
    field('新密码', newPassword, { required: true, hint: '至少 8 个字符。' }),
    field('确认新密码', confirmPassword, { required: true }),
    h('div', { class: 'form-actions' }, passwordBtn));
  passwordForm.addEventListener('submit', async (event) => {
    event.preventDefault();
    passwordError.hidden = true;
    if (newPassword.value.length < 8) {
      passwordError.textContent = '新密码至少需要 8 个字符。';
      passwordError.hidden = false;
      newPassword.focus();
      return;
    }
    if (newPassword.value !== confirmPassword.value) {
      passwordError.textContent = '两次输入的新密码不一致。';
      passwordError.hidden = false;
      confirmPassword.focus();
      return;
    }
    setButtonBusy(passwordBtn, true, '提交中…');
    try {
      await api('/api/auth/password', {
        method: 'POST',
        body: {
          current_password: currentPassword.value,
          new_password: newPassword.value,
        },
      });
      toast('密码已更新，其他设备已被登出', 'success');
      passwordForm.reset();
    } catch (err) {
      passwordError.textContent = err.message;
      passwordError.hidden = false;
    } finally {
      setButtonBusy(passwordBtn, false);
    }
  });
  accountGrid.append(sectionCard('修改密码', {
    description: '修改后会登出除当前浏览器之外的其他设备。',
    body: passwordForm,
  }));

  /* Sessions */
  const sessionsBody = h('div', { class: 'session-list' }, loadingState('正在加载登录设备…'));
  const sessionsCard = sectionCard('登录设备', {
    description: '查看并管理当前账号的登录会话。',
    actions: button('刷新', {
      icon: 'refresh',
      size: 'sm',
      onClick: () => loadSessions(),
    }),
    body: sessionsBody,
  });
  accountGrid.append(sessionsCard);

  async function loadSessions() {
    sessionsBody.replaceChildren(loadingState('正在加载登录设备…'));
    try {
      const sessionsRes = await api('/api/auth/sessions');
      const sessions = Array.isArray(sessionsRes.data) ? sessionsRes.data : [];
      if (!sessions.length) {
        sessionsBody.replaceChildren(h('p', { class: 'muted' }, '没有活跃的登录会话。'));
        return;
      }
      sessionsBody.replaceChildren(...sessions.map((session) => {
        const removeBtn = rowAction('trash', '注销该设备', async (event) => {
          const ok = await confirmDialog({
            title: '注销登录设备',
            message: session.current
              ? '这是当前设备，注销后需要重新登录。确定继续吗？'
              : `确定注销 ${session.name || '该设备'} 的登录会话吗？`,
            confirmText: '注销',
          });
          if (!ok) return;
          setButtonBusy(event.currentTarget, true, '注销中…');
          try {
            await api(`/api/auth/sessions/${encodeURIComponent(session.id)}`, { method: 'DELETE' });
            if (session.current) {
              toast('当前会话已注销', 'success');
              window.dispatchEvent(new CustomEvent('mote:unauthorized'));
            } else {
              toast('设备已注销', 'success');
              loadSessions();
            }
          } catch (err) {
            toast(err.message, 'error');
            setButtonBusy(event.currentTarget, false);
          }
        }, { variant: session.current ? 'ghost' : 'danger' });

        return h('div', { class: `session-row ${session.current ? 'is-current' : ''}`.trim() },
          h('span', { class: 'session-icon' }, svgIcon('monitor')),
          h('div', { class: 'session-info' },
            h('div', { class: 'session-name' },
              session.name || '未知设备',
              session.current ? h('span', { class: 'badge badge-approved' }, '当前设备') : null),
            h('div', { class: 'row-sub' },
              `${session.ip || '未知 IP'} · ${truncate(session.user_agent || '未知浏览器', 90)}`),
            h('div', { class: 'row-sub' },
              `最近活动 ${formatRelative(session.last_seen_at)} · 登录于 ${formatDateTime(session.created_at)}`)),
          removeBtn);
      }));
    } catch (err) {
      sessionsBody.replaceChildren(errorState(err, loadSessions));
    }
  }

  /* API keys */
  const keysBody = h('div', { class: 'session-list' }, loadingState('正在加载 API Key…'));
  const keysCard = sectionCard('API Key', {
    description: '供脚本或外部工具调用管理 API；密钥只在创建时显示一次。',
    actions: button('创建 API Key', {
      variant: 'primary',
      icon: 'key',
      size: 'sm',
      onClick: () => openCreateKey(),
    }),
    body: keysBody,
  });
  accountGrid.append(keysCard);

  async function loadKeys() {
    keysBody.replaceChildren(loadingState('正在加载 API Key…'));
    try {
      const keysRes = await api('/api/admin/api-keys');
      const keys = Array.isArray(keysRes.data) ? keysRes.data : [];
      if (!keys.length) {
        keysBody.replaceChildren(emptyState({
          icon: 'key',
          title: '还没有 API Key',
          description: '创建一个只读或读写 Key，用于自动化脚本。',
          action: button('创建 API Key', {
            variant: 'primary',
            icon: 'key',
            size: 'sm',
            onClick: () => openCreateKey(),
          }),
        }));
        return;
      }
      keysBody.replaceChildren(...keys.map((key) => h('div', { class: 'key-row' },
        h('div', { class: 'key-info' },
          h('div', { class: 'key-name' },
            key.name,
            h('span', { class: `badge badge-${key.scope === 'write' ? 'published' : 'muted'}` },
              key.scope === 'write' ? '读写' : '只读')),
          h('div', { class: 'row-sub' }, h('code', { class: 'mono' }, `${key.prefix}…`)),
          h('div', { class: 'row-sub' },
            `创建于 ${formatDate(key.created_at)} · ${key.last_used_at ? `最近使用 ${formatRelative(key.last_used_at)}` : '从未使用'}`)),
        rowAction('trash', '删除 API Key', async (event) => {
          const ok = await confirmDialog({
            title: '删除 API Key',
            message: `确定删除「${key.name}」吗？使用该 Key 的脚本将立即失效。`,
            confirmText: '删除',
          });
          if (!ok) return;
          setButtonBusy(event.currentTarget, true, '删除中…');
          try {
            await api(`/api/admin/api-keys/${encodeURIComponent(key.id)}`, { method: 'DELETE' });
            toast('API Key 已删除', 'success');
            loadKeys();
          } catch (err) {
            toast(err.message, 'error');
            setButtonBusy(event.currentTarget, false);
          }
        }, { variant: 'danger' }))));
    } catch (err) {
      keysBody.replaceChildren(errorState(err, loadKeys));
    }
  }

  function openCreateKey() {
    const nameInput = h('input', { class: 'input', type: 'text', maxlength: '60', placeholder: '例如：部署脚本' });
    const nameField = field('名称', nameInput, { required: true, hint: '用于识别这个 Key 的用途。' });
    const scopeSelect = h('select', { class: 'input' },
      option('read', '只读（read）——可读取管理 API', true),
      option('write', '读写（write）——可创建和修改内容'));
    const content = h('div', { class: 'form-stack' },
      nameField,
      field('权限范围', scopeSelect, { hint: '遵循最小权限原则，自动化读取任务建议使用只读。' }));
    const modal = formModal({
      title: '创建 API Key',
      content,
      submitLabel: '创建',
      onSubmit: async () => {
        const name = nameInput.value.trim();
        if (!name) {
          setFieldError(nameField, '请填写 Key 名称。');
          throw new Error('请填写 Key 名称。');
        }
        try {
          const created = await api('/api/admin/api-keys', {
            method: 'POST',
            body: { name, scope: scopeSelect.value },
          });
          const payload = created.data || {};
          showKeySecret(payload.key, payload.notice);
          toast('API Key 已创建', 'success');
          loadKeys();
        } catch (err) {
          toast(err.message, 'error');
          throw err;
        }
      },
    });
    return modal;
  }

  function showKeySecret(key, notice) {
    const secretInput = h('input', {
      class: 'input mono',
      type: 'text',
      readonly: true,
      value: key || '',
      'aria-label': '新创建的 API Key',
    });
    secretInput.addEventListener('focus', () => secretInput.select());
    const copyBtn = button('复制密钥', {
      variant: 'primary',
      icon: 'copy',
      onClick: async () => {
        const ok = await copyText(secretInput.value);
        toast(ok ? '密钥已复制' : '复制失败，请手动选择', ok ? 'success' : 'error');
      },
    });
    const content = h('div', { class: 'form-stack' },
      h('div', { class: 'notice notice-warning' }, svgIcon('alert-circle'),
        h('span', {}, notice || '请立即复制并妥善保存，此密钥只会显示一次。')),
      field('API Key', secretInput, { hint: '关闭此窗口后将无法再次查看明文。' }),
      h('div', { class: 'form-actions' }, copyBtn));
    let secretModal = null;
    secretModal = openModal({
      title: 'API Key 已创建',
      body: content,
      size: 'lg',
      footer: button('我已保存', {
        variant: 'primary',
        onClick: () => { if (secretModal) secretModal.close(); },
      }),
    });
    secretInput.focus();
    secretInput.select();
  }

  /* System information + update */
  const info = h('dl', { class: 'info-list' },
    h('div', { class: 'info-item' }, h('dt', {}, '版本'), h('dd', { class: 'mono' }, system.version || '—')),
    h('div', { class: 'info-item' }, h('dt', {}, '提交'), h('dd', { class: 'mono' }, (system.commit || '—').slice(0, 12))),
    h('div', { class: 'info-item' }, h('dt', {}, '构建时间'), h('dd', { class: 'mono' }, system.build_date || '—')),
    h('div', { class: 'info-item' }, h('dt', {}, 'Go'), h('dd', { class: 'mono' }, system.go_version || '—')),
    h('div', { class: 'info-item' }, h('dt', {}, '数据库'), h('dd', {}, system.database || '—')),
    h('div', { class: 'info-item' }, h('dt', {}, '数据目录'), h('dd', { class: 'mono break-all' }, system.data_dir || '—')),
    h('div', { class: 'info-item' }, h('dt', {}, '时区'), h('dd', {}, system.timezone || '—')));
  const links = h('div', { class: 'settings-links' },
    linkButton('查看 AI Prompt', '/api/v1/ai-prompt.md', {
      icon: 'external',
      size: 'sm',
      target: '_blank',
    }),
    system.repo ? linkButton('GitHub 仓库', system.repo, {
      icon: 'external',
      size: 'sm',
      target: '_blank',
    }) : null);
  root.append(sectionCard('系统信息', {
    description: '当前构建和运行环境。',
    body: h('div', { class: 'system-info' }, info, links),
  }));

  const deployCard = sectionCard('前端部署包', {
    description: '下载包含当前站点配置的前端静态文件，解压后上传到 Cloudflare Pages 或任意静态托管。修改站点信息后请重新下载。',
    body: h('div', { class: 'deploy-panel' },
      h('div', { class: 'deploy-copy' },
        h('strong', {}, 'mote-frontend.zip'),
        h('p', { class: 'muted small' }, '包含 index.html、assets 和根据站点信息生成的配置文件。')),
      linkButton('下载部署包', '/api/admin/frontend.zip', {
        variant: 'primary',
        icon: 'download',
        download: 'mote-frontend.zip',
      })),
  });
  root.append(deployCard);

  if (system.update_enabled === false) {
    root.append(sectionCard('版本与更新', {
      description: '当前构建未启用更新检查。',
      body: h('p', { class: 'muted' }, '如需检查 GitHub Releases，请在服务端开启更新检查。'),
    }));
  } else {
    root.append(updatePanel(undefined));
  }

  loadSessions();
  loadKeys();
  return root;
}

/* ------------------------------------------------------------------ */
/* Routes                                                              */
/* ------------------------------------------------------------------ */

export const systemRoutes = [
  {
    path: ['comments'],
    title: '评论',
    subtitle: '审核、标记和清理访客评论',
    nav: 'comments',
    render: commentsPage,
  },
  {
    path: ['media'],
    title: '媒体',
    subtitle: '上传和管理文章、页面使用的图片与文件',
    nav: 'media',
    render: mediaPage,
  },
  {
    path: ['settings'],
    title: '设置',
    subtitle: '站点信息、账号安全与 API 集成',
    nav: 'settings',
    render: settingsPage,
  },
];
