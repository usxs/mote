/* Mote admin — content management pages: posts, categories, tags, moments, pages. */

import {
  api, h, svgIcon, button, linkButton, field, setFieldError, checkboxField,
  toast, confirmDialog, formModal, openModal, emptyState, errorState, loadingState, pagination, formatDate,
  textInput, formatDateTime, formatNumber, statusBadge, statusLabel, setButtonBusy, flashButtonSuccess,
  tsToLocalInput, localInputToTs, errorBox, isHttpUrl, labelTable, truncate,
} from './core.js?v=1.0.0';
import { openMediaLightbox } from './system.js?v=1.0.0';

/* ------------------------------------------------------------------ */
/* Local helpers                                                       */
/* ------------------------------------------------------------------ */

function option(value, label, selected = false) {
  return h('option', { value, selected }, label);
}

function rowAction(icon, label, onClick, variant = 'ghost') {
  return button('', {
    icon,
    variant,
    size: 'sm',
    title: label,
    ariaLabel: label,
    onClick,
  });
}

function rowLink(icon, label, href) {
  return linkButton('', href, { icon, variant: 'ghost', size: 'sm', title: label });
}

function rowSub(text) {
  return h('div', { class: 'row-sub' }, text);
}

function cellStrong(text) {
  return h('span', { class: 'cell-strong' }, text);
}

function attachCounter(textarea, counter, limit = 0) {
  const update = () => {
    const count = Array.from(textarea.value).length;
    counter.textContent = limit ? `${formatNumber(count)} / ${formatNumber(limit)} 字` : `${formatNumber(count)} 字`;
    counter.classList.toggle('is-over', Boolean(limit && count > limit));
  };
  update();
  textarea.addEventListener('input', update);
  return update;
}

function navigate(hash) {
  if (location.hash === hash) return;
  location.hash = hash;
}

function goAfterDelete(ctx, hash) {
  if (location.hash === hash) ctx.reload();
  else location.hash = hash;
}

function parseTags(value) {
  return String(value || '')
    .split(/[,，]/)
    .map((tag) => tag.trim())
    .filter(Boolean);
}

/* ------------------------------------------------------------------ */
/* 修订历史与本地草稿                                                  */
/* ------------------------------------------------------------------ */

function readLocalDraft(key) {
  if (!key) return null;
  try {
    const raw = localStorage.getItem(key);
    if (!raw) return null;
    const draft = JSON.parse(raw);
    if (!draft || typeof draft !== 'object' || !draft.saved_at) return null;
    return draft;
  } catch (err) {
    return null;
  }
}

function writeLocalDraft(key, snapshot) {
  if (!key) return 0;
  const savedAt = Math.floor(Date.now() / 1000);
  try {
    localStorage.setItem(key, JSON.stringify({ version: 1, saved_at: savedAt, ...snapshot }));
    return savedAt;
  } catch (err) {
    return 0;
  }
}

function clearLocalDraft(key) {
  if (!key) return;
  try { localStorage.removeItem(key); } catch (err) { /* localStorage unavailable */ }
}

function selectedIDs(select) {
  if (!select) return [];
  return Array.from(select.selectedOptions || [])
    .map((option) => Number(option.value))
    .filter((value) => Number.isFinite(value) && value > 0);
}

function selectIDs(select, values) {
  if (!select) return;
  const wanted = new Set((Array.isArray(values) ? values : []).map((value) => Number(value)));
  Array.from(select.options || []).forEach((option) => {
    option.selected = wanted.has(Number(option.value));
  });
}

function draftBanner(slot) {
  const text = h('span', {});
  let restoreHandler = () => {};
  let discardHandler = () => {};
  const restoreBtn = button('恢复草稿', {
    variant: 'secondary', size: 'sm', type: 'button', icon: 'refresh',
    onClick: () => restoreHandler(),
  });
  const discardBtn = button('丢弃草稿', {
    variant: 'secondary', size: 'sm', type: 'button', icon: 'trash',
    onClick: () => discardHandler(),
  });
  const el = h('div', { class: 'notice draft-banner', hidden: true, role: 'status' },
    svgIcon('clock'), text,
    h('div', { class: 'draft-banner-actions' }, restoreBtn, discardBtn));
  slot.append(el);
  return {
    show(draft, onRestore, onDiscard) {
      restoreHandler = onRestore;
      discardHandler = onDiscard;
      text.textContent = `发现 ${formatDateTime(draft.saved_at)} 自动保存的本地草稿，是否恢复？`;
      el.hidden = false;
    },
    hide() { el.hidden = true; },
  };
}

function openRevisionHistory({ resource, targetId, label, ctx }) {
  const listPane = h('div', { class: 'revision-list' }, loadingState('正在读取历史版本…'));
  const previewPane = h('div', { class: 'revision-preview' },
    h('p', { class: 'muted' }, '选择左侧版本查看正文。'));
  const modal = openModal({
    title: `${label}历史版本`,
    size: 'xl',
    body: h('div', { class: 'revision-layout' }, listPane, previewPane),
  });
  let items = [];
  let activeId = null;

  function renderList() {
    if (!items.length) {
      listPane.replaceChildren(h('p', { class: 'muted' }, '还没有历史版本。保存内容后会自动保留最近 30 个版本。'));
      return;
    }
    listPane.replaceChildren(...items.map((item) => h('button', {
      type: 'button',
      class: `revision-item${item.id === activeId ? ' is-active' : ''}`,
      'aria-pressed': item.id === activeId ? 'true' : 'false',
      onClick: () => { showVersion(item.id); },
    },
    h('strong', { class: 'revision-item-title' }, item.title || '（无标题）'),
    h('span', { class: 'revision-item-time muted small' }, formatDateTime(item.created_at)))));
  }

  async function showVersion(id) {
    activeId = id;
    renderList();
    previewPane.replaceChildren(loadingState('正在读取版本内容…'));
    try {
      const res = await api(`/api/admin/revisions/${encodeURIComponent(id)}`);
      if (activeId !== id) return;
      const item = res.data || {};
      const data = item.data || {};
      const status = h('p', { class: 'form-error', role: 'alert', hidden: true });
      const restoreBtn = button('恢复此版本', {
        variant: 'primary', type: 'button', icon: 'refresh',
        onClick: async () => {
          const ok = await confirmDialog({
            title: '恢复历史版本？',
            message: `确定恢复到 ${formatDateTime(item.created_at)} 的版本吗？当前内容会被覆盖。`,
            confirmText: '恢复此版本',
          });
          if (!ok) return;
          setButtonBusy(restoreBtn, true, '恢复中…');
          try {
            await api(`/api/admin/revisions/${encodeURIComponent(item.id)}/restore`, { method: 'POST' });
            toast('已恢复到历史版本', 'success');
            modal.close();
            ctx.reload();
          } catch (err) {
            status.textContent = err.message;
            status.hidden = false;
            toast(err.message, 'error');
            setButtonBusy(restoreBtn, false);
          }
        },
      });
      previewPane.replaceChildren(
        h('div', { class: 'revision-preview-head' },
          h('h3', {}, item.title || '（无标题）'),
          h('p', { class: 'muted small' },
            `${formatDateTime(item.created_at)} · ${item.target_type === 'post' ? '文章' : '页面'}`)),
        h('pre', { class: 'revision-preview-content' }, data.content || '（无正文内容）'),
        status,
        h('div', { class: 'form-actions' }, restoreBtn));
    } catch (err) {
      if (activeId === id) previewPane.replaceChildren(errorState(err, () => showVersion(id)));
    }
  }

  (async () => {
    try {
      const res = await api(`/api/admin/${resource}/${encodeURIComponent(targetId)}/revisions`);
      items = Array.isArray(res.data) ? res.data : [];
      if (items.length) await showVersion(items[0].id);
      else renderList();
    } catch (err) {
      listPane.replaceChildren(errorState(err));
    }
  })();
  return modal;
}

/* ------------------------------------------------------------------ */
/* 图片上传（文章 / 瞬间共用）                                         */
/* ------------------------------------------------------------------ */

const IMAGE_MAX_BYTES = 25 * 1024 * 1024;
const IMAGE_ACCEPT = 'image/jpeg,image/png,image/gif,image/webp,image/avif';
const IMAGE_EXT = /\.(jpe?g|png|gif|webp|avif)$/i;

function isImageFile(file) {
  return Boolean(file) && (String(file.type || '').startsWith('image/') || IMAGE_EXT.test(file.name || ''));
}

function imageAltFromName(name) {
  return String(name || '图片')
    .replace(/\.[^.]+$/, '')
    .replace(/[\[\]\r\n]/g, ' ')
    .trim() || '图片';
}

function uploadImageFile(file, signal, groupId = '') {
  const body = new FormData();
  body.append('file', file, file.name || 'image');
  if (groupId) body.append('group_id', String(groupId));
  return api('/api/admin/media', { method: 'POST', body, signal });
}

function imageUploadKey(groupId, file) {
  return `${groupId || ''}|${file.name}|${file.size}|${file.lastModified}`;
}

function formatBytesShort(bytes) {
  if (!bytes) return '0 B';
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(0)} KB`;
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
}

/**
 * 紧凑的图片上传面板：选择、拖拽、粘贴、即时预览、取消和失败提示。
 * onUploaded(media, file, item) 在上传成功且用户未取消后调用。
 * beforeUpload() 在读取文件时同步调用，返回本批次要插入的位置对象。
 */
function createImageUploadPanel({ onUploaded, beforeUpload = null, hint = '点击、拖拽或粘贴图片，自动转换为 WebP。', compact = false } = {}) {
  const input = h('input', {
    type: 'file',
    accept: IMAGE_ACCEPT,
    multiple: true,
    hidden: true,
    'aria-hidden': 'true',
  });
  const list = h('div', { class: 'upload-list', hidden: true });
  const status = h('p', { class: 'upload-status', role: 'status', 'aria-live': 'polite', hidden: true });
  const pickBtn = button('上传图片', {
    icon: 'image',
    variant: 'secondary',
    size: 'sm',
    type: 'button',
    onClick: () => input.click(),
  });
  const groupSelect = h('select', {
    class: 'input input-sm upload-group-select',
    'aria-label': '上传到分组',
    title: '上传到分组',
  }, option('', '默认分组', true));
  const groupField = h('label', { class: 'upload-group-field' },
    h('span', { class: 'upload-group-label' }, '分组'),
    groupSelect);
  api('/api/admin/media/groups').then((res) => {
    const groups = Array.isArray(res.data) ? res.data : [];
    if (!groups.length) return;
    groupSelect.replaceChildren(...groups.map((group) => option(
      String(group.id),
      group.is_default ? `${group.name}（默认）` : group.name,
      Boolean(group.is_default),
    )));
    const preferred = groups.find((group) => group.is_default) || groups[0];
    if (preferred) groupSelect.value = String(preferred.id);
  }).catch(() => { /* 分组加载失败时保持默认分组，上传仍可正常进行 */ });
  const node = h('div', { class: `editor-upload${compact ? ' editor-upload--compact' : ''}` },
    h('div', { class: 'editor-upload-head' },
      h('div', { class: 'editor-upload-copy' },
        h('span', { class: 'editor-upload-title' }, '图片'),
        h('span', { class: 'editor-upload-hint' }, hint)),
      h('div', { class: 'editor-upload-actions' }, groupField, pickBtn)),
    input,
    list,
    status);

  const seen = new Map();
  let active = 0;

  function activeGroupId() {
    return String(groupSelect.value || '').trim();
  }

  function setStatus(text, kind = '') {
    status.hidden = !text;
    status.textContent = text || '';
    status.className = `upload-status${kind ? ` is-${kind}` : ''}`;
  }

  function updateCount() {
    list.hidden = !list.children.length;
    if (!active) {
      if (list.children.length) setStatus('', '');
    }
  }

  function markBusy() {
    const busy = active > 0;
    pickBtn.disabled = busy;
    setButtonBusy(pickBtn, busy, '上传中…');
  }

  function createItem(file, position) {
    const previewURL = URL.createObjectURL(file);
    const thumb = h('img', { class: 'upload-thumb', src: previewURL, alt: '' });
    const name = h('span', { class: 'upload-name', title: file.name }, file.name);
    const meta = h('span', { class: 'upload-meta' }, formatBytesShort(file.size));
    const chip = h('span', { class: 'upload-chip' }, '准备中');
    const cancel = button('取消', { variant: 'ghost', size: 'sm', type: 'button' });
    const retry = button('重试', { variant: 'ghost', size: 'sm', type: 'button' });
    const remove = button('', { icon: 'trash', variant: 'ghost', size: 'sm', title: '移除', ariaLabel: '移除', type: 'button' });
    retry.hidden = true;
    remove.hidden = true;
    const item = h('div', { class: 'upload-item' },
      thumb,
      h('div', { class: 'upload-body' }, h('div', { class: 'upload-line' }, name, meta), chip),
      h('div', { class: 'upload-actions' }, retry, cancel, remove));
    let controller = new AbortController();
    let settled = false;

    function finish(ok, media, message) {
      if (settled) return;
      settled = true;
      active -= 1;
      markBusy();
      updateCount();
      cancel.hidden = true;
      if (ok) {
        item.classList.add('is-done');
        chip.textContent = '已上传';
        chip.className = 'upload-chip is-done';
        thumb.src = media.thumbnail || media.path || previewURL;
        remove.hidden = false;
        if (onUploaded) onUploaded(media, file, item, position);
      } else if (message === 'cancelled') {
        item.classList.add('is-cancelled');
        chip.textContent = '已取消';
        chip.className = 'upload-chip is-cancelled';
        remove.hidden = false;
      } else {
        item.classList.add('is-error');
        chip.textContent = message || '上传失败';
        chip.className = 'upload-chip is-error';
        retry.hidden = false;
        remove.hidden = false;
        toast(`「${file.name}」上传失败：${message || '请稍后重试'}`, 'error');
      }
    }

    function start() {
      const currentController = controller;
      const groupId = activeGroupId();
      retry.hidden = true;
      remove.hidden = true;
      item.classList.remove('is-error', 'is-cancelled');
      item.classList.add('is-uploading');
      chip.textContent = '上传中…';
      chip.className = 'upload-chip is-uploading';
      active += 1;
      markBusy();
      uploadImageFile(file, currentController.signal, groupId).then((res) => {
        const media = res && res.data;
        if (!media || !media.path) throw new Error('后端未返回图片地址');
        seen.set(imageUploadKey(groupId, file), media);
        finish(true, media);
      }).catch((err) => {
        if (err && (err.name === 'AbortError' || currentController.signal.aborted)) finish(false, null, 'cancelled');
        else finish(false, null, (err && err.message) || '网络异常');
      }).finally(() => {
        item.classList.remove('is-uploading');
      });
    }

    cancel.addEventListener('click', () => {
      controller.abort();
      finish(false, null, 'cancelled');
    });
    retry.addEventListener('click', () => {
      controller = new AbortController();
      start();
    });
    remove.addEventListener('click', () => {
      controller.abort();
      URL.revokeObjectURL(previewURL);
      item.remove();
      updateCount();
    });

    list.append(item);
    list.hidden = false;
    start();
    return item;
  }

  function handleFiles(files) {
    const all = Array.from(files || []).filter(Boolean);
    if (!all.length) return;
    const position = beforeUpload ? beforeUpload() : null;
    let accepted = 0;
    for (const file of all) {
      if (!isImageFile(file)) {
        toast(`「${file.name || '文件'}」不是支持的图片格式。`, 'error');
        continue;
      }
      if (file.size > IMAGE_MAX_BYTES) {
        toast(`「${file.name}」超过 25 MB，暂不支持上传。`, 'error');
        continue;
      }
      accepted += 1;
      const key = imageUploadKey(activeGroupId(), file);
      const existing = seen.get(key);
      if (existing) {
        const item = h('div', { class: 'upload-item is-done' },
          h('img', { class: 'upload-thumb', src: existing.thumbnail || existing.path, alt: '' }),
          h('div', { class: 'upload-body' },
            h('div', { class: 'upload-line' }, h('span', { class: 'upload-name' }, file.name), h('span', { class: 'upload-meta' }, formatBytesShort(file.size))),
            h('span', { class: 'upload-chip is-done' }, '已使用')),
          h('div', { class: 'upload-actions' },
            button('', { icon: 'trash', variant: 'ghost', size: 'sm', title: '移除', ariaLabel: '移除', type: 'button', onClick: () => { item.remove(); updateCount(); } })));
        list.append(item);
        list.hidden = false;
        if (onUploaded) onUploaded(existing, file, item, position);
        continue;
      }
      if (file.size === 0) {
        toast(`「${file.name}」是空文件，已跳过。`, 'error');
        continue;
      }
      createItem(file, position);
    }
    if (!accepted) return;
    active > 0 && setStatus('图片上传中，完成后会自动插入。', 'busy');
  }

  input.addEventListener('change', () => {
    handleFiles(input.files);
    input.value = '';
  });

  function attachDropTarget(target) {
    if (!target) return () => {};
    let depth = 0;
    const onDragEnter = (event) => {
      if (!event.dataTransfer || Array.from(event.dataTransfer.types || []).indexOf('Files') === -1) return;
      event.preventDefault();
      depth += 1;
      target.classList.add('is-dragover');
    };
    const onDragOver = (event) => {
      if (!event.dataTransfer || Array.from(event.dataTransfer.types || []).indexOf('Files') === -1) return;
      event.preventDefault();
      event.dataTransfer.dropEffect = 'copy';
    };
    const onDragLeave = () => {
      depth = Math.max(0, depth - 1);
      if (!depth) target.classList.remove('is-dragover');
    };
    const onDrop = (event) => {
      depth = 0;
      target.classList.remove('is-dragover');
      const files = event.dataTransfer && event.dataTransfer.files;
      if (!files || !files.length) return;
      event.preventDefault();
      handleFiles(files);
    };
    const onPaste = (event) => {
      const files = event.clipboardData && event.clipboardData.files;
      if (!files || !files.length) return;
      const images = Array.from(files).filter(isImageFile);
      if (!images.length) return;
      event.preventDefault();
      handleFiles(images);
    };
    target.addEventListener('dragenter', onDragEnter);
    target.addEventListener('dragover', onDragOver);
    target.addEventListener('dragleave', onDragLeave);
    target.addEventListener('drop', onDrop);
    target.addEventListener('paste', onPaste);
    return () => {
      target.removeEventListener('dragenter', onDragEnter);
      target.removeEventListener('dragover', onDragOver);
      target.removeEventListener('dragleave', onDragLeave);
      target.removeEventListener('drop', onDrop);
      target.removeEventListener('paste', onPaste);
    };
  }

  return { node, input, handleFiles, attachDropTarget };
}

function insertMarkdownImage(textarea, media, alt, position) {
  const value = textarea.value;
  let start = position && Number.isInteger(position.start) ? Math.min(position.start, value.length) : value.length;
  let end = position && Number.isInteger(position.end) ? Math.min(position.end, value.length) : start;
  const before = value.slice(0, start);
  const prefix = before && !/\n\n$/.test(before) ? (before.endsWith('\n') ? '\n' : '\n\n') : '';
  const snippet = `${prefix}![${alt}](${media.path})`;
  textarea.setRangeText(snippet, start, end, 'end');
  textarea.dispatchEvent(new Event('input', { bubbles: true }));
  position.start = start + snippet.length;
  position.end = position.start;
  return snippet;
}


/* ------------------------------------------------------------------ */
/* Posts                                                               */
/* ------------------------------------------------------------------ */

function postsHash({ page = 1, status = '', q = '' } = {}) {
  const params = new URLSearchParams();
  if (status) params.set('status', status);
  if (q) params.set('q', q);
  if (page > 1) params.set('page', String(page));
  const query = params.toString();
  return `#/posts${query ? `?${query}` : ''}`;
}

export async function postsPage({ query, ctx }) {
  const page = Math.max(1, parseInt(query.get('page') || '1', 10) || 1);
  const rawStatus = query.get('status') || '';
  const status = rawStatus === 'draft' || rawStatus === 'published' ? rawStatus : '';
  const q = (query.get('q') || '').trim();

  const params = new URLSearchParams({ page: String(page), limit: '20' });
  if (status) params.set('status', status);
  if (q) params.set('q', q);

  const res = await api(`/api/admin/posts?${params.toString()}`);
  const posts = Array.isArray(res.data) ? res.data : [];
  const meta = res.meta && res.meta.pagination ? res.meta.pagination : {};

  const statusSelect = h('select', { class: 'input input-sm', 'aria-label': '按状态筛选' },
    option('', '全部状态', !status),
    option('draft', '草稿', status === 'draft'),
    option('published', '已发布', status === 'published'));
  statusSelect.addEventListener('change', () => {
    navigate(postsHash({ status: statusSelect.value, q }));
  });

  const searchInput = h('input', {
    class: 'input input-sm',
    type: 'search',
    value: q,
    placeholder: '搜索标题 / 内容…',
    'aria-label': '搜索文章',
  });
  const searchForm = h('form', { class: 'filter-form', role: 'search' },
    statusSelect,
    searchInput,
    button('搜索', { size: 'sm', icon: 'search', type: 'submit' }));
  searchForm.addEventListener('submit', (event) => {
    event.preventDefault();
    navigate(postsHash({ status: statusSelect.value, q: searchInput.value.trim() }));
  });

  const toolbar = h('div', { class: 'toolbar card' },
    h('div', { class: 'toolbar-filters' }, searchForm),
    h('div', { class: 'toolbar-actions' },
      h('span', { class: 'toolbar-count' }, `共 ${formatNumber(meta.total || posts.length)} 篇`),
      linkButton('新建文章', '#/posts/new', { variant: 'primary', icon: 'plus' })));

  const root = h('div', { class: 'page-stack' }, toolbar);

  if (!posts.length) {
    const filtered = Boolean(q || status);
    root.append(emptyState({
      icon: 'file',
      title: filtered ? '没有符合条件的文章' : '还没有文章',
      description: filtered ? '试试更换筛选条件或关键词。' : '写下第一篇文章，让站点开始生长。',
      action: filtered
        ? button('清除筛选', { icon: 'refresh', onClick: () => navigate('#/posts') })
        : linkButton('新建文章', '#/posts/new', { variant: 'primary', icon: 'plus' }),
    }));
    return root;
  }

  const table = h('table', { class: 'data-table' },
    h('thead', {},
      h('tr', {},
        h('th', { scope: 'col' }, '文章'),
        h('th', { scope: 'col' }, '状态'),
        h('th', { scope: 'col' }, '分类'),
        h('th', { scope: 'col', class: 'num' }, '浏览'),
        h('th', { scope: 'col' }, '更新时间'),
        h('th', { scope: 'col', class: 'actions-col' }, '操作'))),
    h('tbody', {}, posts.map((post) => {
      const titleCell = h('div', { class: 'cell-stack' },
        h('div', { class: 'cell-title-line' },
          post.pinned ? h('span', { class: 'pin-mark', title: '置顶' }, svgIcon('pin')) : null,
          h('a', { class: 'cell-title-link', href: `#/posts/edit/${encodeURIComponent(post.id)}` },
            post.title || '（无标题）')),
        h('div', { class: 'row-sub' },
          h('code', { class: 'mono' }, `/${post.slug || ''}`),
          post.tags && post.tags.length
            ? h('span', { class: 'tag-inline' }, post.tags.map((tag) => tag.name).join(' · '))
            : null));

      const deleteBtn = rowAction('trash', '移入回收站', async () => {
        const ok = await confirmDialog({
          title: '移入回收站？',
          message: `确定将《${post.title || '无标题'}》移入回收站吗？`,
          confirmText: '移入回收站',
        });
        if (!ok) return;
        try {
          await api(`/api/admin/posts/${encodeURIComponent(post.id)}`, { method: 'DELETE' });
          toast('文章已移入回收站', 'success');
          if (posts.length === 1 && page > 1) goAfterDelete(ctx, postsHash({ page: page - 1, status, q }));
          else ctx.reload();
        } catch (err) {
          toast(err.message, 'error');
        }
      });

      return h('tr', {},
        h('td', {}, titleCell),
        h('td', {}, statusBadge(post.status)),
        h('td', {}, post.category ? post.category.name : h('span', { class: 'muted' }, '未分类')),
        h('td', { class: 'num' }, formatNumber(post.views || 0)),
        h('td', { class: 'nowrap muted' }, formatDateTime(post.updated_at)),
        h('td', { class: 'actions-col' },
          h('div', { class: 'cell-actions' },
            rowLink('edit', '编辑文章', `#/posts/edit/${encodeURIComponent(post.id)}`),
            deleteBtn)));
    })));

  labelTable(table);
  root.append(h('div', { class: 'card' }, h('div', { class: 'table-wrap' }, table)));
  const pager = pagination(meta, (target) => navigate(postsHash({ page: target, status, q })));
  if (pager) root.append(pager);
  return root;
}

function parsePostForm({
  titleField, titleInput, slugInput, excerptField, excerptInput, contentInput,
  coverInput, categorySelect, tagsInput, statusSelect, publishedInput,
  pinnedField, commentsField, hiddenField, encryptedField, encHintInput, encPasswordInput,
  topicsSelect = null, relatedSelect = null,
}, { silent = false } = {}) {
  if (!silent) {
    setFieldError(titleField, '');
    setFieldError(excerptField, '');
  }

  const title = titleInput.value.trim();
  if (!title) {
    if (!silent) {
      setFieldError(titleField, '请输入文章标题。');
      titleInput.focus();
    }
    throw new Error('请填写文章标题。');
  }
  if (Array.from(title).length > 200) {
    if (!silent) {
      setFieldError(titleField, '标题不能超过 200 个字符。');
      titleInput.focus();
    }
    throw new Error('标题过长。');
  }
  const excerpt = excerptInput.value.trim();
  if (Array.from(excerpt).length > 500) {
    if (!silent) {
      setFieldError(excerptField, '摘要不能超过 500 个字符。');
      excerptInput.focus();
    }
    throw new Error('摘要过长。');
  }

  return {
    title,
    slug: slugInput.value.trim(),
    excerpt,
    content: contentInput.value,
    cover: coverInput.value.trim(),
    category_id: categorySelect.value ? Number(categorySelect.value) : null,
    tags: parseTags(tagsInput.value),
    status: statusSelect.value,
    pinned: pinnedField.control.checked,
    allow_comments: commentsField.control.checked,
    hidden: hiddenField.control.checked,
    encrypted: encryptedField.control.checked,
    enc_hint: encHintInput.value.trim(),
    enc_password: encPasswordInput.value,
    published_at: localInputToTs(publishedInput.value),
    topic_ids: selectedIDs(topicsSelect),
    related_ids: selectedIDs(relatedSelect),
  };
}

export async function postEditorPage({ params, ctx }) {
  let editing = Boolean(params.id);
  let postId = editing ? params.id : null;

  const [categoriesRes, postRes, topicsRes, postsRes] = await Promise.all([
    api('/api/admin/categories'),
    editing ? api(`/api/admin/posts/${encodeURIComponent(postId)}`) : Promise.resolve(null),
    api('/api/admin/topics'),
    api('/api/admin/posts?limit=100'),
  ]);
  const categories = Array.isArray(categoriesRes.data) ? categoriesRes.data : [];
  const topics = Array.isArray(topicsRes.data) ? topicsRes.data : [];
  let post = postRes ? postRes.data : null;
  if (editing && !post) throw new Error('文章不存在或已被删除。');
  const relatedCandidates = (Array.isArray(postsRes.data) ? postsRes.data : [])
    .filter((candidate) => !post || candidate.id !== post.id);

  const titleInput = h('input', {
    id: 'post-title-input',
    class: 'editor-title-input',
    type: 'text',
    value: post ? post.title : '',
    placeholder: '请输入文章标题',
    maxlength: '200',
    required: true,
    'aria-required': 'true',
  });
  const titleError = h('p', { class: 'field-error', role: 'alert', hidden: true });
  const titleField = h('div', { class: 'field editor-title-field' },
    h('div', { class: 'editor-title-meta' },
      h('label', { class: 'editor-title-label', for: 'post-title-input' }, '文章标题'),
      h('span', { class: 'editor-title-flag' }, '必填')),
    titleInput,
    titleError);
  titleField.control = titleInput;
  titleField.errorEl = titleError;

  const slugInput = h('input', {
    class: 'input mono',
    type: 'text',
    value: post ? post.slug : '',
    placeholder: '留空则根据标题自动生成',
  });

  const excerptInput = h('textarea', {
    class: 'input',
    rows: 2,
    placeholder: '显示在列表与分享卡片中的简短摘要，留空则自动截取正文。',
    maxlength: '500',
  }, post ? post.excerpt || '' : '');
  const excerptField = field('摘要', excerptInput, { hint: '建议 80–160 字，留空由服务端自动生成。' });

  const contentInput = h('textarea', {
    class: 'editor-textarea',
    spellcheck: 'false',
    placeholder: '从第一句话开始。支持 Markdown 语法。',
    'aria-label': '正文',
  }, post ? post.content || '' : '');
  const contentCounter = h('span', { class: 'editor-counter' });
  function updateContentCount() {
    contentCounter.textContent = `${formatNumber(Array.from(contentInput.value).length)} 字符`;
  }
  updateContentCount();

  const coverInput = h('input', {
    class: 'input',
    type: 'text',
    value: post ? post.cover || '' : '',
    placeholder: 'https://example.com/cover.jpg 或 /media/…',
  });

  const categorySelect = h('select', { class: 'input' },
    option('', '未分类', !post || !post.category_id),
    categories.map((cat) => option(String(cat.id), cat.name, Boolean(post && post.category_id === cat.id))));
  if (!categories.length) categorySelect.disabled = true;

  const tagsInput = h('input', {
    class: 'input',
    type: 'text',
    value: post && Array.isArray(post.tags) ? post.tags.map((tag) => tag.name).join(', ') : '',
    placeholder: '例如：Go, 自托管, 教程',
  });

  const selectedTopicIDs = new Set((post && Array.isArray(post.topics) ? post.topics : []).map((topic) => Number(topic.id)));
  const topicsSelect = h('select', {
    class: 'input editor-multi-select',
    multiple: true,
    size: String(Math.min(4, Math.max(2, topics.length || 2))),
    'aria-label': '所属专题',
  }, ...topics.map((topic) => option(String(topic.id), topic.name, selectedTopicIDs.has(Number(topic.id)))));
  const topicsField = field('所属专题', topicsSelect, {
    hint: '可多选（按住 Ctrl / ⌘）；还没有专题时可先到专题管理创建。',
  });
  const selectedRelatedIDs = new Set((post && Array.isArray(post.related_ids) ? post.related_ids : []).map(Number));
  const relatedSelect = h('select', {
    class: 'input editor-multi-select',
    multiple: true,
    size: String(Math.min(5, Math.max(2, relatedCandidates.length || 2))),
    'aria-label': '手动相关文章',
  }, ...relatedCandidates.map((candidate) => option(
    String(candidate.id),
    `${candidate.title || '（无标题）'} · ${candidate.status === 'published' ? '已发布' : '草稿'}`,
    selectedRelatedIDs.has(Number(candidate.id)))));
  const relatedField = field('手动相关文章', relatedSelect, {
    hint: '可多选；优先展示在这里选中的文章，未选择时自动按标签与分类推荐。',
  });

  const statusSelect = h('select', { class: 'input' },
    option('draft', '草稿', !post || post.status === 'draft'),
    option('published', '已发布', Boolean(post && post.status === 'published')));
  statusSelect.value = post ? post.status : 'draft';

  const publishedInput = h('input', {
    class: 'input',
    type: 'datetime-local',
    value: post ? tsToLocalInput(post.published_at) : '',
  });

  const pinnedField = checkboxField('置顶文章', Boolean(post && post.pinned), {
    hint: '置顶后会排在文章列表前面。',
    className: 'toggle-card',
  });
  const commentsField = checkboxField('允许评论', !post || post.allow_comments !== false, {
    hint: '关闭后这篇文章不接受新评论。',
    className: 'toggle-card',
  });
  const hiddenField = checkboxField('在前端隐藏', Boolean(post && post.hidden), {
    hint: '隐藏后不会出现在公开列表、归档、搜索与 RSS 中，仅后台可见。',
    className: 'toggle-card',
  });
  const encryptedField = checkboxField('整篇加密', Boolean(post && post.encrypted), {
    hint: '正文使用 AES-256-GCM 加密，访客需要口令才能阅读。',
    className: 'toggle-card',
  });

  const encPasswordInput = h('input', {
    class: 'input',
    type: 'password',
    autocomplete: 'new-password',
    maxlength: '200',
  });
  const encPasswordField = field('访问口令', encPasswordInput, {
    hint: post && post.encrypted
      ? '输入口令后载入正文；修改正文后保存会重新加密。'
      : '至少设置一个只有你知道的口令。',
    status: post && post.encrypted ? '已加密，留空保留原口令' : '尚未设置访问口令',
  });
  const encHintInput = h('input', {
    class: 'input',
    type: 'text',
    maxlength: '120',
    value: post ? post.enc_hint || '' : '',
    placeholder: '例如：一个我们都知道的日期',
  });
  const unlockBtn = post && post.encrypted
    ? button('载入正文', { icon: 'key', variant: 'secondary', size: 'sm', type: 'button' })
    : null;
  const encStatus = h('p', { class: 'field-hint enc-status', hidden: true, 'aria-live': 'polite' });
  const encFields = h('div', { class: 'enc-fields', hidden: true },
    h('div', { class: 'editor-meta-grid' },
      encPasswordField,
      field('口令提示', encHintInput, { hint: '会公开显示，帮助读者回忆口令，但不要写出答案。' })),
    unlockBtn ? h('div', { class: 'unlock-row' }, unlockBtn, encStatus) : encStatus);

  function syncEncFields() {
    encFields.hidden = !encryptedField.control.checked;
  }
  encryptedField.control.addEventListener('change', () => {
    syncEncFields();
    markDirty();
  });
  syncEncFields();

  if (unlockBtn) {
    unlockBtn.addEventListener('click', async () => {
      const password = encPasswordInput.value;
      if (!password) {
        encStatus.textContent = '请先填写访问口令。';
        encStatus.hidden = false;
        encPasswordInput.focus();
        return;
      }
      setButtonBusy(unlockBtn, true, '解锁中…');
      encStatus.hidden = true;
      try {
        const res = await api(`/api/admin/posts/${encodeURIComponent(postId)}/unlock`, {
          method: 'POST',
          body: { password },
        });
        contentInput.value = (res.data && res.data.content) || '';
        previewRenderedContent = null;
        compareRenderedContent = null;
        updateContentCount();
        schedulePreview();
        encStatus.textContent = '正文已载入。保存时会使用当前口令重新加密。';
        encStatus.hidden = false;
        toast('正文已载入', 'success');
      } catch (err) {
        encStatus.textContent = err.message;
        encStatus.hidden = false;
        toast(err.message, 'error');
      } finally {
        setButtonBusy(unlockBtn, false);
      }
    });
  }

  let previewTimer = 0;
  let previewSeq = 0;
  let activeTab = 'content';
  let previewRenderedContent = null;
  let compareRenderedContent = null;
  let pendingPreviewBuffer = null;
  const previewBody = h('div', { class: 'preview-content' },
    h('p', { class: 'preview-placeholder' }, '正在准备预览…'));
  const compareSource = h('div', { class: 'compare-source' });
  const comparePreview = h('div', { class: 'preview-content' },
    h('p', { class: 'preview-placeholder' }, '正在准备预览…'));
  const previewPane = h('div', { class: 'editor-pane editor-preview', hidden: true }, previewBody);
  const comparePane = h('div', { class: 'editor-pane editor-compare', hidden: true },
    h('div', { class: 'compare-pane' },
      h('div', { class: 'pane-label' }, 'Markdown'),
      compareSource),
    h('div', { class: 'compare-pane' },
      h('div', { class: 'pane-label' }, '预览'),
      comparePreview));
  const contentPane = h('div', { class: 'editor-pane editor-source' }, contentInput);

  function escapeText(value) {
    return String(value ?? '').replace(/[&<>"']/g, (ch) => ({
      '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
    }[ch]));
  }

  function clearPreviewBuffer() {
    if (pendingPreviewBuffer) {
      pendingPreviewBuffer.remove();
      pendingPreviewBuffer = null;
    }
  }

  async function refreshPreview() {
    const tab = activeTab;
    if (tab !== 'preview' && tab !== 'compare') return;
    const content = contentInput.value;
    if (tab === 'preview' && previewRenderedContent === content) return;
    if (tab === 'compare' && compareRenderedContent === content) return;
    const seq = ++previewSeq;
    const target = tab === 'preview' ? previewBody : comparePreview;
    let buffer = null;
    try {
      const res = await api('/api/admin/preview', { method: 'POST', body: { content } });
      if (seq !== previewSeq || activeTab !== tab) return;
      const html = (res.data && res.data.html) || '';
      const safe = html || '<p class="preview-placeholder">还没有正文。</p>';
      if (tab === 'preview') {
        target.innerHTML = safe;
        if (window.MoteMarkdown) await window.MoteMarkdown.enhance(target);
        if (seq !== previewSeq || activeTab !== tab) return;
        previewRenderedContent = content;
        return;
      }
      // Keep the visible preview untouched while the next version is laid out
      // and all math/diagrams finish rendering, then swap it in atomically.
      clearPreviewBuffer();
      buffer = document.createElement('div');
      buffer.className = 'preview-content preview-buffer';
      buffer.setAttribute('aria-hidden', 'true');
      buffer.innerHTML = safe;
      target.parentNode.appendChild(buffer);
      pendingPreviewBuffer = buffer;
      if (window.MoteMarkdown) await window.MoteMarkdown.enhance(buffer);
      if (seq !== previewSeq || activeTab !== 'compare') {
        if (pendingPreviewBuffer === buffer) clearPreviewBuffer();
        else buffer.remove();
        return;
      }
      if (pendingPreviewBuffer === buffer) pendingPreviewBuffer = null;
      const fragment = document.createDocumentFragment();
      while (buffer.firstChild) fragment.appendChild(buffer.firstChild);
      buffer.remove();
      target.replaceChildren(fragment);
      compareRenderedContent = content;
    } catch (err) {
      if (buffer && pendingPreviewBuffer === buffer) clearPreviewBuffer();
      if (seq !== previewSeq || activeTab !== tab) return;
      const message = `<p class="preview-placeholder">预览失败：${escapeText(err.message)}</p>`;
      target.innerHTML = message;
      if (tab === 'preview') previewRenderedContent = null;
      else compareRenderedContent = null;
    }
  }

  function schedulePreview() {
    if (activeTab !== 'preview' && activeTab !== 'compare') return;
    window.clearTimeout(previewTimer);
    previewTimer = window.setTimeout(refreshPreview, 180);
  }

  function setTab(tab) {
    window.clearTimeout(previewTimer);
    previewSeq += 1;
    clearPreviewBuffer();
    activeTab = tab;
    for (const item of tabButtons) {
      const selected = item.dataset.tab === tab;
      item.classList.toggle('is-active', selected);
      item.setAttribute('aria-selected', selected ? 'true' : 'false');
    }
    contentPane.hidden = tab !== 'content';
    previewPane.hidden = tab !== 'preview';
    comparePane.hidden = tab !== 'compare';
    // Keep one editable textarea as the single source of truth. In compare
    // view it lives in the left pane so editing, undo/redo and toolbar actions
    // all continue to operate on the same element.
    if (tab === 'compare') compareSource.appendChild(contentInput);
    else contentPane.appendChild(contentInput);
    if (tab === 'preview' && previewRenderedContent !== contentInput.value) refreshPreview();
    if (tab === 'compare' && compareRenderedContent !== contentInput.value) refreshPreview();
    if (tab === 'content' || tab === 'compare') contentInput.focus();
  }

  const tabButtons = [
    ['content', '写作'],
    ['preview', '预览'],
    ['compare', '对照'],
  ].map(([key, label]) => h('button', {
    type: 'button',
    class: 'editor-tab',
    dataset: { tab: key },
    'aria-selected': key === 'content' ? 'true' : 'false',
    onClick: () => setTab(key),
  }, label));

  contentInput.addEventListener('input', () => {
    updateContentCount();
    schedulePreview();
    markDirty();
  });

  function mdButton(label, title, action) {
    return h('button', {
      type: 'button',
      class: 'md-btn',
      title,
      'aria-label': title,
      onClick: action,
    }, label);
  }

  function wrapSelection(before, after, placeholder) {
    const start = contentInput.selectionStart;
    const end = contentInput.selectionEnd;
    const selected = contentInput.value.slice(start, end) || placeholder;
    contentInput.setRangeText(`${before}${selected}${after}`, start, end, 'end');
    contentInput.focus();
    contentInput.dispatchEvent(new Event('input', { bubbles: true }));
  }

  function prefixLines(prefix, placeholder) {
    const value = contentInput.value;
    const start = value.lastIndexOf('\n', contentInput.selectionStart - 1) + 1;
    let end = value.indexOf('\n', contentInput.selectionEnd);
    if (end < 0) end = value.length;
    const selected = value.slice(start, end) || placeholder;
    const next = selected.split('\n').map((line) => prefix + line).join('\n');
    contentInput.setRangeText(next, start, end, 'select');
    contentInput.focus();
    contentInput.dispatchEvent(new Event('input', { bubbles: true }));
  }

  function insertBlock(text) {
    const start = contentInput.selectionStart;
    contentInput.setRangeText(text, start, contentInput.selectionEnd, 'end');
    contentInput.focus();
    contentInput.dispatchEvent(new Event('input', { bubbles: true }));
  }

  const uploadPanel = createImageUploadPanel({
    hint: '点击、拖拽或粘贴图片，上传后插入到当前光标位置。',
    beforeUpload() {
      const focused = document.activeElement === contentInput;
      const start = focused ? contentInput.selectionStart : contentInput.value.length;
      const end = focused ? contentInput.selectionEnd : start;
      return { start, end };
    },
    onUploaded(media, file, item, position) {
      insertMarkdownImage(contentInput, media, imageAltFromName(file.name), position || { start: contentInput.value.length, end: contentInput.value.length });
      toast(`「${file.name}」已上传并插入正文`, 'success');
    },
  });

  const toolbar = h('div', { class: 'editor-toolbar', role: 'toolbar', 'aria-label': 'Markdown 工具栏' },
    mdButton('H1', '一级标题', () => prefixLines('# ', '标题')),
    mdButton('H2', '二级标题', () => prefixLines('## ', '标题')),
    mdButton('H3', '三级标题', () => prefixLines('### ', '标题')),
    h('span', { class: 'toolbar-divider' }),
    mdButton(h('strong', {}, 'B'), '加粗', () => wrapSelection('**', '**', '加粗文字')),
    mdButton(h('em', {}, 'I'), '斜体', () => wrapSelection('*', '*', '斜体文字')),
    mdButton(h('s', {}, 'S'), '删除线', () => wrapSelection('~~', '~~', '删除文字')),
    mdButton('A', '链接', () => wrapSelection('[', '](https://)', '链接文字')),
    h('span', { class: 'toolbar-divider' }),
    mdButton('“', '引用', () => prefixLines('> ', '引用内容')),
    mdButton('</>', '代码块', () => wrapSelection('```\n', '\n```', '代码')),
    mdButton('图', '上传图片', () => uploadPanel.input.click()),
    h('span', { class: 'toolbar-divider' }),
    mdButton('•', '无序列表', () => prefixLines('- ', '列表项')),
    mdButton('1.', '有序列表', () => prefixLines('1. ', '列表项')),
    mdButton('—', '分隔线', () => insertBlock('\n\n---\n\n')));

  const workspace = h('section', { class: 'card editor-workspace' },
    h('div', { class: 'editor-workspace-head' },
      h('div', { class: 'editor-tabs', role: 'tablist' }, tabButtons),
      h('span', { class: 'editor-shortcuts' }, '⌘/Ctrl + 1 / 2 / 3 切换视图')),
    toolbar,
    uploadPanel.node,
    h('div', { class: 'editor-panes' }, contentPane, previewPane, comparePane),
    h('div', { class: 'editor-workspace-foot' },
      h('span', { class: 'muted small' }, 'Markdown 以纯文本保存，由服务端渲染。'),
      contentCounter));

  const metaCard = h('section', { class: 'card editor-meta-card' },
    h('div', { class: 'card-body form-stack' },
      h('div', { class: 'editor-meta-grid' },
        field('状态', statusSelect),
        field('发布时间', publishedInput, { hint: '留空使用保存时刻。' }),
        field('分类', categorySelect),
        field('标签', tagsInput, { hint: '用逗号分隔。' })),
      h('div', { class: 'editor-meta-grid' },
        field('Slug', slugInput, { hint: '留空自动生成。' }),
        field('封面图', coverInput, { hint: 'http(s) 或站内路径。' })),
      h('div', { class: 'editor-meta-grid' }, topicsField, relatedField),
      excerptField));

  const protectionCard = h('section', { class: 'card editor-protection' },
    h('div', { class: 'card-body' },
      h('div', { class: 'protection-head' },
        h('h3', { class: 'card-title' }, '内容保护'),
        h('p', { class: 'card-desc' }, '控制文章是否公开可见，以及是否需要口令阅读。')),
      h('div', { class: 'protection-grid' }, hiddenField, encryptedField),
      h('div', { class: 'protection-grid protection-grid-small' }, pinnedField, commentsField),
      encFields));

  const saveState = h('span', { class: 'save-state' }, editing ? '已保存' : '尚未保存');
  const topSaveBtn = button('保存文章', { variant: 'primary', icon: 'check', type: 'submit' });
  const publishBtn = button('发布', {
    variant: 'secondary',
    icon: 'spark',
    onClick: () => { saveArticle({ statusOverride: 'published' }); },
  });
  const deleteBtn = editing
    ? button('删除', { variant: 'danger', icon: 'trash', onClick: handleDelete })
    : null;
  const historyBtn = editing
    ? button('历史版本', {
      variant: 'secondary', icon: 'clock', type: 'button',
      onClick: () => openRevisionHistory({ resource: 'posts', targetId: postId, label: '文章', ctx }),
    })
    : null;

  const barContext = h('span', { class: 'editor-bar-context' }, editing ? '编辑文章' : '新建文章');
  const topbar = h('div', { class: 'editor-bar' },
    h('div', { class: 'editor-bar-left' },
      h('a', { class: 'editor-back', href: '#/posts' }, svgIcon('arrow-left'), h('span', {}, '返回列表')),
      h('span', { class: 'editor-bar-divider', 'aria-hidden': 'true' }),
      barContext,
      saveState),
    h('div', { class: 'editor-bar-right' }, historyBtn, deleteBtn, publishBtn, topSaveBtn));

  const eyebrow = h('p', { class: 'eyebrow' }, editing ? '编辑文章' : '新建稿件');
  const headingSub = h('p', { class: 'editor-heading-sub' },
    editing && post
      ? `最后更新于 ${formatDateTime(post.updated_at)}`
      : '写好之后，随时可以回到这里继续。');
  const heading = h('div', { class: 'editor-heading' },
    eyebrow,
    titleField,
    headingSub);

  const bottomSaveBtn = button('保存文章', { variant: 'primary', icon: 'check', type: 'submit' });
  const draftStatus = h('span', { class: 'muted small draft-status' }, '本地草稿每 60 秒自动暂存');
  const footer = h('div', { class: 'editor-footer' },
    h('div', { class: 'editor-footer-meta' },
      h('span', { class: 'muted small' }, '快捷键：⌘ / Ctrl + S 保存'),
      draftStatus),
    h('div', { class: 'editor-bar-right' }, bottomSaveBtn));

  const pageError = errorBox('');
  pageError.hidden = true;
  const draftNoticeSlot = h('div', { class: 'draft-notice-slot' });

  const form = h('form', { class: 'editor-form', novalidate: true },
    pageError, draftNoticeSlot, topbar, heading, metaCard, protectionCard, workspace, footer);
  uploadPanel.attachDropTarget(form);

  let dirty = false;
  let saving = false;
  let changeSeq = 0;

  const setSaveState = (text, stateClass = '') => {
    saveState.textContent = text;
    saveState.className = stateClass ? `save-state ${stateClass}` : 'save-state';
  };

  const markDirty = () => {
    dirty = true;
    changeSeq += 1;
    if (!saving) setSaveState('有未保存的修改', 'is-dirty');
  };
  form.addEventListener('input', (event) => {
    if (event.target !== contentInput) markDirty();
  });
  form.addEventListener('change', markDirty);

  function applySavedPost() {
    if (!post) return;
    if (document.activeElement !== slugInput) slugInput.value = post.slug || '';
    if (document.activeElement !== publishedInput) publishedInput.value = tsToLocalInput(post.published_at);
    if (document.activeElement !== statusSelect) {
      statusSelect.value = post.status === 'published' ? 'published' : 'draft';
    }
    headingSub.textContent = `最后更新于 ${formatDateTime(post.updated_at)}`;
  }

  let draftKey = `mote.editor.draft.post.${postId || 'new'}`;
  const draftNotice = draftBanner(draftNoticeSlot);

  function draftSnapshot() {
    return {
      title: titleInput.value,
      slug: slugInput.value,
      excerpt: excerptInput.value,
      content: contentInput.value,
      cover: coverInput.value,
      category_id: categorySelect.value,
      tags: tagsInput.value,
      status: statusSelect.value,
      published_at: publishedInput.value,
      pinned: pinnedField.control.checked,
      allow_comments: commentsField.control.checked,
      hidden: hiddenField.control.checked,
      encrypted: encryptedField.control.checked,
      enc_hint: encHintInput.value,
      topic_ids: selectedIDs(topicsSelect),
      related_ids: selectedIDs(relatedSelect),
    };
  }

  function applyDraft(draft) {
    if (!draft) return;
    if (typeof draft.title === 'string') titleInput.value = draft.title;
    if (typeof draft.slug === 'string') slugInput.value = draft.slug;
    if (typeof draft.excerpt === 'string') excerptInput.value = draft.excerpt;
    if (typeof draft.content === 'string') contentInput.value = draft.content;
    if (typeof draft.cover === 'string') coverInput.value = draft.cover;
    if (draft.category_id !== undefined && draft.category_id !== null) categorySelect.value = String(draft.category_id);
    if (typeof draft.tags === 'string') tagsInput.value = draft.tags;
    statusSelect.value = draft.status === 'published' ? 'published' : 'draft';
    if (typeof draft.published_at === 'string') publishedInput.value = draft.published_at;
    pinnedField.control.checked = Boolean(draft.pinned);
    commentsField.control.checked = draft.allow_comments !== false;
    hiddenField.control.checked = Boolean(draft.hidden);
    encryptedField.control.checked = Boolean(draft.encrypted);
    if (typeof draft.enc_hint === 'string') encHintInput.value = draft.enc_hint;
    selectIDs(topicsSelect, draft.topic_ids);
    selectIDs(relatedSelect, draft.related_ids);
    syncEncFields();
    updateContentCount();
    schedulePreview();
    markDirty();
  }

  function saveLocalDraftNow() {
    const savedAt = writeLocalDraft(draftKey, draftSnapshot());
    if (savedAt) {
      draftStatus.textContent = `本地草稿已暂存 ${formatDateTime(savedAt)}`;
      return true;
    }
    draftStatus.textContent = '本地草稿暂存失败（浏览器存储不可用）';
    return false;
  }

  function persistLocalDraftIfNeeded() {
    if (!form.isConnected || !dirty) return;
    saveLocalDraftNow();
  }

  const existingDraft = readLocalDraft(draftKey);
  if (existingDraft) {
    draftNotice.show(existingDraft, () => {
      applyDraft(existingDraft);
      draftNotice.hide();
      toast('已恢复本地草稿', 'success');
    }, () => {
      clearLocalDraft(draftKey);
      draftNotice.hide();
      draftStatus.textContent = '已丢弃本地草稿';
    });
  }

  function onDraftPageHide() { persistLocalDraftIfNeeded(); }
  function onDraftVisibility() {
    if (document.visibilityState === 'hidden') persistLocalDraftIfNeeded();
  }
  function onDraftRouteChange() {
    if (dirty) saveLocalDraftNow();
  }
  const localDraftTimer = window.setInterval(() => {
    if (!form.isConnected) {
      window.clearInterval(localDraftTimer);
      window.removeEventListener('pagehide', onDraftPageHide);
      window.removeEventListener('hashchange', onDraftRouteChange);
      document.removeEventListener('visibilitychange', onDraftVisibility);
      return;
    }
    if (!dirty) return;
    saveLocalDraftNow();
  }, 60000);
  window.addEventListener('pagehide', onDraftPageHide);
  window.addEventListener('hashchange', onDraftRouteChange);
  document.addEventListener('visibilitychange', onDraftVisibility);

  async function handleDelete() {
    const ok = await confirmDialog({
      title: '移入回收站？',
      message: `确定将《${post ? post.title : titleInput.value || '无标题'}》移入回收站吗？`,
      confirmText: '移入回收站',
    });
    if (!ok) return;
    try {
      await api(`/api/admin/posts/${encodeURIComponent(postId)}`, { method: 'DELETE' });
      dirty = false;
      clearLocalDraft(draftKey);
      toast('文章已移入回收站', 'success');
      location.hash = '#/posts';
    } catch (err) {
      toast(err.message, 'error');
    }
  }

  async function saveArticle({ auto = false, statusOverride = '' } = {}) {
    if (saving) return;
    if (!auto) pageError.hidden = true;

    let body;
    try {
      body = parsePostForm({
        titleField, titleInput, slugInput, excerptField, excerptInput, contentInput,
        coverInput, categorySelect, tagsInput, statusSelect, publishedInput,
        pinnedField, commentsField, hiddenField, encryptedField, encHintInput, encPasswordInput,
        topicsSelect, relatedSelect,
      }, { silent: auto });
      if (statusOverride) body.status = statusOverride;
      if (body.encrypted && !body.enc_password && !(post && post.encrypted)) {
        throw new Error('整篇加密需要设置访问口令。');
      }
      if (!body.encrypted && post && post.encrypted && !body.enc_password) {
        throw new Error('关闭整篇加密需要填写当前访问口令。');
      }
    } catch (err) {
      if (auto) {
        setSaveState('有未保存的修改', 'is-dirty');
      } else if (err.message) {
        toast(err.message, 'error');
      }
      return;
    }

    const versionAtStart = changeSeq;
    const wasEditing = editing;
    const busyLabel = statusOverride === 'published' ? '发布中…' : '保存中…';
    const buttons = [topSaveBtn, bottomSaveBtn, publishBtn];
    saving = true;
    if (auto) {
      setSaveState('正在自动保存…', 'is-dirty');
    } else {
      for (const btn of buttons) setButtonBusy(btn, true, busyLabel);
    }

    try {
      const res = await api(
        editing ? `/api/admin/posts/${encodeURIComponent(postId)}` : '/api/admin/posts',
        { method: editing ? 'PUT' : 'POST', body });
      post = res.data;
      if (!editing) {
        editing = true;
        postId = post.id;
        const oldDraftKey = draftKey;
        draftKey = `mote.editor.draft.post.${postId}`;
        if (oldDraftKey !== draftKey) clearLocalDraft(oldDraftKey);
        history.replaceState(null, '', `${location.pathname}${location.search}#/posts/edit/${encodeURIComponent(postId)}`);
        barContext.textContent = '编辑文章';
        eyebrow.textContent = '编辑文章';
        const topbarTitle = document.querySelector('.topbar-title');
        if (topbarTitle) topbarTitle.textContent = '编辑文章';
        const topbarSub = document.querySelector('.topbar-sub');
        if (topbarSub) topbarSub.textContent = '修改正文与发布设置';
      }
      applySavedPost();
      if (changeSeq === versionAtStart) {
        dirty = false;
        clearLocalDraft(draftKey);
        draftNotice.hide();
        draftStatus.textContent = '内容已保存，无需恢复本地草稿';
        setSaveState(auto ? `已自动保存 ${formatDateTime(post.updated_at).slice(-5)}` : '已保存', 'is-saved');
      } else {
        setSaveState('有未保存的修改', 'is-dirty');
      }
      if (!auto) {
        for (const btn of buttons) setButtonBusy(btn, false);
        toast(statusOverride === 'published' ? '文章已发布' : (wasEditing ? '文章已保存' : '文章已创建'), 'success');
        if (statusOverride === 'published') {
          flashButtonSuccess(publishBtn, '已发布');
        } else {
          flashButtonSuccess(topSaveBtn, '已保存');
          flashButtonSuccess(bottomSaveBtn, '已保存');
        }
      }
    } catch (err) {
      const message = err && err.message ? err.message : '保存失败，请稍后重试。';
      if (auto) {
        setSaveState('自动保存失败，请手动保存', 'is-dirty');
      } else {
        pageError.textContent = message;
        pageError.hidden = false;
        pageError.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
        toast(message, 'error');
      }
    } finally {
      saving = false;
      if (!auto) {
        for (const btn of buttons) {
          if (!btn.classList.contains('is-success')) setButtonBusy(btn, false);
        }
      }
    }
  }

  const autoSaveTimer = window.setInterval(() => {
    if (!form.isConnected) {
      window.clearInterval(autoSaveTimer);
      return;
    }
    if (!dirty || saving || !titleInput.value.trim()) return;
    if (encryptedField.control.checked && !(post && post.encrypted) && !encPasswordInput.value.trim()) return;
    saveArticle({ auto: true });
  }, 30000);

  form.addEventListener('submit', (event) => {
    event.preventDefault();
    saveArticle();
  });
  form.addEventListener('keydown', (event) => {
    if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 's') {
      event.preventDefault();
      saveArticle();
      return;
    }
    if ((event.metaKey || event.ctrlKey) && ['1', '2', '3'].includes(event.key)) {
      event.preventDefault();
      setTab({ 1: 'content', 2: 'preview', 3: 'compare' }[event.key]);
    }
  });

  return form;
}

/* ------------------------------------------------------------------ */
/* Categories                                                          */
/* ------------------------------------------------------------------ */

function openCategoryModal(category, ctx) {
  const nameInput = h('input', {
    class: 'input',
    type: 'text',
    value: category ? category.name : '',
    maxlength: '60',
    required: true,
  });
  const nameField = field('名称', nameInput, { required: true });
  const slugInput = h('input', {
    class: 'input mono',
    type: 'text',
    value: category ? category.slug : '',
    placeholder: '留空自动生成',
  });
  const descInput = h('textarea', {
    class: 'input',
    rows: 3,
    maxlength: '500',
    placeholder: '可选，显示在分类页面。',
  }, category ? category.description || '' : '');
  const sortInput = h('input', {
    class: 'input',
    type: 'number',
    min: '0',
    step: '1',
    value: category ? String(category.sort || 0) : '0',
  });

  const content = h('div', { class: 'form-stack' },
    nameField,
    field('Slug', slugInput, { hint: '分类的 URL 片段，留空自动生成。' }),
    field('描述', descInput),
    field('排序', sortInput, { hint: '数字越小越靠前。' }));

  return formModal({
    title: category ? '编辑分类' : '新建分类',
    content,
    onSubmit: async () => {
      const name = nameInput.value.trim();
      if (!name) {
        setFieldError(nameField, '请输入分类名称。');
        throw new Error('请填写分类名称。');
      }
      const body = {
        name,
        slug: slugInput.value.trim(),
        description: descInput.value.trim(),
        sort: Number(sortInput.value) || 0,
      };
      try {
        await api(
          category ? `/api/admin/categories/${encodeURIComponent(category.id)}` : '/api/admin/categories',
          { method: category ? 'PUT' : 'POST', body });
        toast(category ? '分类已更新' : '分类已创建', 'success');
      } catch (err) {
        toast(err.message, 'error');
        throw err;
      }
      ctx.reload();
    },
  });
}

export async function categoriesPage({ ctx }) {
  const res = await api('/api/admin/categories');
  const categories = Array.isArray(res.data) ? res.data : [];
  const root = h('div', { class: 'page-stack' });

  root.append(h('div', { class: 'toolbar card' },
    h('div', { class: 'toolbar-filters' },
      h('span', { class: 'toolbar-count' }, `共 ${formatNumber(categories.length)} 个分类`)),
    h('div', { class: 'toolbar-actions' },
      button('新建分类', { variant: 'primary', icon: 'plus', onClick: () => openCategoryModal(null, ctx) }))));

  if (!categories.length) {
    root.append(emptyState({
      icon: 'folder',
      title: '还没有分类',
      description: '为文章建立分类，让读者更容易找到内容。',
      action: button('新建分类', { variant: 'primary', icon: 'plus', onClick: () => openCategoryModal(null, ctx) }),
    }));
    return root;
  }

  const table = h('table', { class: 'data-table' },
    h('thead', {},
      h('tr', {},
        h('th', { scope: 'col' }, '分类'),
        h('th', { scope: 'col' }, 'Slug'),
        h('th', { scope: 'col', class: 'num' }, '文章数'),
        h('th', { scope: 'col', class: 'num' }, '排序'),
        h('th', { scope: 'col', class: 'actions-col' }, '操作'))),
    h('tbody', {}, categories.map((category) => {
      const deleteBtn = rowAction('trash', '删除分类', async () => {
        const ok = await confirmDialog({
          title: '删除分类',
          message: `确定删除分类「${category.name}」吗？该分类下的文章将变为未分类。`,
          confirmText: '删除',
        });
        if (!ok) return;
        try {
          await api(`/api/admin/categories/${encodeURIComponent(category.id)}`, { method: 'DELETE' });
          toast('分类已删除', 'success');
          ctx.reload();
        } catch (err) {
          toast(err.message, 'error');
        }
      });
      return h('tr', {},
        h('td', {}, h('div', { class: 'cell-stack' },
          cellStrong(category.name),
          category.description ? rowSub(category.description) : null)),
        h('td', {}, h('code', { class: 'mono' }, category.slug || '—')),
        h('td', { class: 'num' }, formatNumber(category.post_count || 0)),
        h('td', { class: 'num' }, formatNumber(category.sort || 0)),
        h('td', { class: 'actions-col' }, h('div', { class: 'cell-actions' },
          rowAction('edit', '编辑分类', () => openCategoryModal(category, ctx)),
          deleteBtn)));
    })));

  labelTable(table);
  root.append(h('div', { class: 'card' }, h('div', { class: 'table-wrap' }, table)));
  return root;
}

/* ------------------------------------------------------------------ */
/* Tags                                                                */
/* ------------------------------------------------------------------ */

function openTagModal(tag, ctx) {
  const nameInput = h('input', {
    class: 'input',
    type: 'text',
    value: tag ? tag.name : '',
    maxlength: '40',
    required: true,
  });
  const nameField = field('名称', nameInput, { required: true });
  const slugInput = h('input', {
    class: 'input mono',
    type: 'text',
    value: tag ? tag.slug : '',
    placeholder: '留空自动生成',
  });

  const content = h('div', { class: 'form-stack' },
    nameField,
    field('Slug', slugInput, { hint: '标签的 URL 片段，留空自动生成。' }));

  return formModal({
    title: tag ? '编辑标签' : '新建标签',
    content,
    onSubmit: async () => {
      const name = nameInput.value.trim();
      if (!name) {
        setFieldError(nameField, '请输入标签名称。');
        throw new Error('请填写标签名称。');
      }
      try {
        await api(tag ? `/api/admin/tags/${encodeURIComponent(tag.id)}` : '/api/admin/tags', {
          method: tag ? 'PUT' : 'POST',
          body: { name, slug: slugInput.value.trim() },
        });
        toast(tag ? '标签已更新' : '标签已创建', 'success');
      } catch (err) {
        toast(err.message, 'error');
        throw err;
      }
      ctx.reload();
    },
  });
}

export async function tagsPage({ ctx }) {
  const res = await api('/api/admin/tags');
  const tags = Array.isArray(res.data) ? res.data : [];
  const root = h('div', { class: 'page-stack' });

  root.append(h('div', { class: 'toolbar card' },
    h('div', { class: 'toolbar-filters' },
      h('span', { class: 'toolbar-count' }, `共 ${formatNumber(tags.length)} 个标签`)),
    h('div', { class: 'toolbar-actions' },
      button('新建标签', { variant: 'primary', icon: 'plus', onClick: () => openTagModal(null, ctx) }))));

  if (!tags.length) {
    root.append(emptyState({
      icon: 'tag',
      title: '还没有标签',
      description: '用标签串联不同主题的文章。',
      action: button('新建标签', { variant: 'primary', icon: 'plus', onClick: () => openTagModal(null, ctx) }),
    }));
    return root;
  }

  const table = h('table', { class: 'data-table' },
    h('thead', {},
      h('tr', {},
        h('th', { scope: 'col' }, '标签'),
        h('th', { scope: 'col' }, 'Slug'),
        h('th', { scope: 'col', class: 'num' }, '文章数'),
        h('th', { scope: 'col', class: 'actions-col' }, '操作'))),
    h('tbody', {}, tags.map((tag) => {
      const deleteBtn = rowAction('trash', '删除标签', async () => {
        const ok = await confirmDialog({
          title: '删除标签',
          message: `确定删除标签「${tag.name}」吗？`,
          confirmText: '删除',
        });
        if (!ok) return;
        try {
          await api(`/api/admin/tags/${encodeURIComponent(tag.id)}`, { method: 'DELETE' });
          toast('标签已删除', 'success');
          ctx.reload();
        } catch (err) {
          toast(err.message, 'error');
        }
      });
      return h('tr', {},
        h('td', {}, h('span', { class: 'tag-pill' }, tag.name)),
        h('td', {}, h('code', { class: 'mono' }, tag.slug || '—')),
        h('td', { class: 'num' }, formatNumber(tag.post_count || 0)),
        h('td', { class: 'actions-col' }, h('div', { class: 'cell-actions' },
          rowAction('edit', '编辑标签', () => openTagModal(tag, ctx)),
          deleteBtn)));
    })));

  labelTable(table);
  root.append(h('div', { class: 'card' }, h('div', { class: 'table-wrap' }, table)));
  return root;
}

/* ------------------------------------------------------------------ */
/* Moments                                                             */
/* ------------------------------------------------------------------ */

function openMomentModal(moment, ctx) {
  let images = moment && Array.isArray(moment.images)
    ? moment.images
        .slice(0, 9)
        .map((image) => (typeof image === 'string' ? image : (image && (image.url || image.path)) || ''))
        .filter(Boolean)
    : [];

  const contentInput = h('textarea', {
    id: 'moment-content-input',
    class: 'moment-content-input',
    rows: 8,
    maxlength: '2000',
    placeholder: '这一刻的想法…',
  }, moment ? moment.content || '' : '');
  const counter = h('span', { class: 'counter' });
  attachCounter(contentInput, counter, 2000);

  const imageCount = h('span', { class: 'moment-image-count' }, '0 / 9');
  const imageEmpty = h('p', { class: 'moment-image-empty' }, '还没有图片，上传后会立即出现在这里。');
  const imageList = h('div', { class: 'moment-image-list' });

  const statusSelect = h('select', { class: 'input' },
    option('published', '已发布', !moment || moment.status === 'published'),
    option('draft', '草稿', Boolean(moment && moment.status === 'draft')));

  function renderImages() {
    imageCount.textContent = `${images.length} / 9`;
    imageEmpty.hidden = images.length > 0;
    imageList.replaceChildren();
    images.forEach((src, index) => {
      const item = h('figure', { class: 'moment-image-item' },
        h('img', { src, alt: `图片 ${index + 1}`, loading: 'lazy', decoding: 'async' }),
        h('figcaption', { class: 'moment-image-bar' },
          h('span', { class: 'moment-image-index' }, `${index + 1}`),
          h('span', { class: 'moment-image-actions' },
            button('', {
              icon: 'up', variant: 'ghost', size: 'sm', type: 'button',
              title: '前移', ariaLabel: '前移', disabled: index === 0,
              onClick: () => {
                if (index === 0) return;
                const [moved] = images.splice(index, 1);
                images.splice(index - 1, 0, moved);
                renderImages();
              },
            }),
            button('', {
              icon: 'down', variant: 'ghost', size: 'sm', type: 'button',
              title: '后移', ariaLabel: '后移', disabled: index === images.length - 1,
              onClick: () => {
                if (index === images.length - 1) return;
                const [moved] = images.splice(index, 1);
                images.splice(index + 1, 0, moved);
                renderImages();
              },
            }),
            button('', {
              icon: 'trash', variant: 'ghost', size: 'sm', type: 'button',
              title: '删除图片', ariaLabel: '删除图片',
              onClick: () => {
                images.splice(index, 1);
                renderImages();
              },
            }))));
      imageList.append(item);
    });
  }
  renderImages();

  const uploadPanel = createImageUploadPanel({
    compact: true,
    hint: '拖拽或粘贴上传，自动生成 WebP。',
    onUploaded(media) {
      if (!media || !media.path) return;
      if (images.length >= 9) {
        toast('最多添加 9 张图片，请先删除不需要的图片。', 'error');
        return;
      }
      images.push(media.path);
      renderImages();
    },
  });

  const urlInput = h('input', {
    class: 'input input-sm',
    type: 'text',
    placeholder: '粘贴已有图片链接',
    'aria-label': '图片链接',
  });
  function addImageUrl() {
    const value = urlInput.value.trim();
    if (!value) return;
    if (!isHttpUrl(value) && !value.startsWith('/')) {
      toast('图片链接必须是 http(s) 地址或站内 / 路径。', 'error');
      urlInput.focus();
      return;
    }
    if (images.length >= 9) {
      toast('最多添加 9 张图片。', 'error');
      return;
    }
    images.push(value);
    urlInput.value = '';
    renderImages();
  }
  urlInput.addEventListener('keydown', (event) => {
    if (event.key === 'Enter') {
      event.preventDefault();
      addImageUrl();
    }
  });

  const mediaCard = h('section', { class: 'moment-media-card' },
    h('div', { class: 'moment-media-head' },
      h('div', {},
        h('h3', { class: 'moment-card-title' }, '图片'),
        h('p', { class: 'moment-card-desc' }, '最多 9 张，可调整顺序或删除。')),
      imageCount),
    imageEmpty,
    imageList,
    uploadPanel.node,
    h('div', { class: 'moment-add-row' },
      urlInput,
      button('添加', { variant: 'secondary', size: 'sm', type: 'button', onClick: addImageUrl })));

  const contentPane = h('section', { class: 'moment-editor-main' },
    h('div', { class: 'moment-content-field' },
      h('div', { class: 'moment-content-head' },
        h('label', { class: 'moment-content-label', for: 'moment-content-input' }, '内容'),
        counter),
      contentInput,
      h('p', { class: 'moment-content-hint' }, '纯文本内容，支持换行，最多 2000 字。')));

  const content = h('div', { class: 'moment-editor' },
    contentPane,
    h('aside', { class: 'moment-editor-side' },
      mediaCard,
      h('div', { class: 'moment-side-status' }, field('状态', statusSelect))));

  uploadPanel.attachDropTarget(content);

  return formModal({
    title: moment ? '编辑瞬间' : '发布瞬间',
    size: 'xl',
    content,
    submitLabel: moment ? '保存' : '发布',
    onSubmit: async () => {
      const text = contentInput.value.trim();
      if (!text && !images.length) {
        throw new Error('请填写内容或至少添加一张图片。');
      }
      if (Array.from(text).length > 2000) {
        throw new Error('内容不能超过 2000 个字符。');
      }
      if (images.length > 9) {
        throw new Error('最多添加 9 张图片。');
      }
      const invalid = images.find((src) => !isHttpUrl(src) && !src.startsWith('/'));
      if (invalid) {
        throw new Error(`图片地址无效：${invalid}`);
      }
      try {
        await api(moment ? `/api/admin/moments/${encodeURIComponent(moment.id)}` : '/api/admin/moments', {
          method: moment ? 'PUT' : 'POST',
          body: { content: text, images, status: statusSelect.value },
        });
        toast(moment ? '瞬间已更新' : '瞬间已发布', 'success');
      } catch (err) {
        toast(err.message, 'error');
        throw err;
      }
      ctx.reload();
    },
  });
}

const OWNER_BADGE_SVG = '<svg viewBox="0 0 1024 1024" aria-hidden="true" focusable="false">' +
  '<path fill="currentColor" d="M820.9408 624.7936l80.5376-80.5376a44.0064 44.0064 0 0 0 0-62.2592l-80.5376-80.5376a44.06784 44.06784 0 0 1-12.9024-31.1296V256.512a44.032 44.032 0 0 0-44.032-44.032h-113.8688c-11.6736 0-22.8864-4.6592-31.1296-12.9024l-80.5376-80.5376a44.0064 44.0064 0 0 0-62.2592 0L395.776 199.6288a44.06784 44.06784 0 0 1-31.1296 12.9024H250.7776a44.032 44.032 0 0 0-44.032 44.032v113.8688c0 11.6736-4.6592 22.8864-12.9024 31.1296L113.3568 482.048a44.0064 44.0064 0 0 0 0 62.2592l80.5376 80.5376a44.06784 44.06784 0 0 1 12.9024 31.1296v113.8688a44.032 44.032 0 0 0 44.032 44.032h113.8688c11.6736 0 22.8864 4.6592 31.1296 12.9024l80.5376 80.5376a44.0064 44.0064 0 0 0 62.2592 0l80.5376-80.5376a44.06784 44.06784 0 0 1 31.1296-12.9024h113.8688a44.032 44.032 0 0 0 44.032-44.032v-113.8688a43.3152 43.3152 0 0 1 12.7488-31.1808z"/>' +
  '<path class="owner-badge-check" d="M479.3344 634.624h-0.1024c-12.1856-0.0512-23.9104-5.12-32.3072-13.9264l-89.9584-94.6176a20.52608 20.52608 0 0 1 0.7168-28.9792 20.52608 20.52608 0 0 1 28.9792 0.7168l89.9584 94.6176c0.9216 0.9728 1.9968 1.1776 2.7136 1.1776 0.5632-0.1024 1.792-0.2048 2.7648-1.1776l167.5776-174.2848a20.52096 20.52096 0 0 1 28.9792-0.5632 20.52096 20.52096 0 0 1 0.5632 28.9792l-167.5776 174.2848a44.85632 44.85632 0 0 1-32.3072 13.7728z"/>' +
  '</svg>';

function ownerBadge() {
  const badge = h('span', { class: 'owner-badge', role: 'img', 'aria-label': '站长', title: '站长' });
  badge.innerHTML = OWNER_BADGE_SVG;
  return badge;
}

function openMomentComments(moment, ctx) {
  const list = h('div', { class: 'admin-comment-list' }, h('p', { class: 'muted small' }, '正在加载评论…'));
  const replyHint = h('p', { class: 'muted small admin-reply-hint' }, '直接发送将作为新评论；点击某条评论的“回复”可回复该访客。');
  const replyInput = h('textarea', {
    class: 'input',
    rows: 3,
    maxlength: '2000',
  });
  let replyTo = null;

  const resetReply = () => {
    replyTo = null;
    replyHint.textContent = '直接发送将作为新评论；点击某条评论的“回复”可回复该访客。';
  };

  const body = h('div', { class: 'form-stack' }, list,
    h('div', { class: 'admin-reply-box' }, replyHint, replyInput,
      h('div', { class: 'admin-reply-actions' }, null)));

  let loadComments = async () => {};

  const submit = button('发送', {
    variant: 'primary',
    icon: 'message',
    onClick: async () => {
      const content = replyInput.value.trim();
      if (!content) {
        toast('请输入回复内容', 'error');
        return;
      }
      submit.disabled = true;
      try {
        if (replyTo) {
          await api(`/api/admin/comments/${encodeURIComponent(replyTo.id)}/reply`, {
            method: 'POST',
            body: { content },
          });
        } else {
          await api(`/api/admin/moments/${encodeURIComponent(moment.id)}/comments`, {
            method: 'POST',
            body: { content },
          });
        }
        replyInput.value = '';
        resetReply();
        toast('回复已发布', 'success');
        await loadComments();
        ctx.reload();
      } catch (err) {
        toast(err.message, 'error');
      } finally {
        submit.disabled = false;
      }
    },
  });
  body.querySelector('.admin-reply-actions').append(submit);

  const modal = openModal({
    title: '瞬间评论',
    body,
    size: 'lg',
    onClose: resetReply,
  });

  const titleEl = modal.panel.querySelector('.modal-title');
  loadComments = async () => {
    list.replaceChildren(h('p', { class: 'muted small' }, '正在加载评论…'));
    try {
      const items = await api(`/api/admin/moments/${encodeURIComponent(moment.id)}/comments`);
      const comments = Array.isArray(items) ? items : (Array.isArray(items?.data) ? items.data : []);
      const pending = comments.filter((comment) => comment.status === 'pending').length;
      titleEl.textContent = `瞬间评论 · ${formatNumber(comments.length)} 条${pending ? `（${formatNumber(pending)} 条待审）` : ''}`;
      if (!comments.length) {
        list.replaceChildren(h('p', { class: 'muted small' }, '还没有评论。'));
        return;
      }
      list.replaceChildren(...comments.map((comment) => {
        const author = h('span', { class: 'admin-comment-author' },
          h('strong', {}, comment.name || '访客'),
          comment.is_owner ? ownerBadge() : null);
        const head = h('div', { class: 'admin-comment-head' },
          author,
          comment.status === 'pending' ? h('span', { class: 'badge badge-pending' }, '待审') : null,
          h('span', { class: 'muted small' }, formatDateTime(comment.created_at)));
        const actions = h('div', { class: 'admin-comment-actions' },
          button('回复', {
            variant: 'ghost',
            size: 'sm',
            icon: 'message',
            onClick: () => {
              replyTo = comment;
              replyHint.textContent = `正在回复 ${comment.name || '访客'}：${truncate(comment.content || '', 40)}`;
              replyInput.focus();
              replyInput.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
            },
          }));
        return h('div', { class: `admin-comment-item${comment.parent_id ? ' is-child' : ''}` },
          h('div', { class: 'admin-comment-main' }, head,
            h('p', { class: 'admin-comment-content' }, comment.content || '')),
          actions);
      }));
    } catch (err) {
      list.replaceChildren(h('p', { class: 'form-error' }, err.message));
    }
  };
  loadComments();
}

export async function momentsPage({ ctx }) {
  const res = await api('/api/admin/moments');
  const moments = Array.isArray(res.data) ? res.data : [];
  const root = h('div', { class: 'page-stack' });

  root.append(h('div', { class: 'toolbar card' },
    h('div', { class: 'toolbar-filters' },
      h('span', { class: 'toolbar-count' }, `共 ${formatNumber(moments.length)} 条瞬间`)),
    h('div', { class: 'toolbar-actions' },
      button('发布瞬间', { variant: 'primary', icon: 'zap', onClick: () => openMomentModal(null, ctx) }))));

  if (!moments.length) {
    root.append(emptyState({
      icon: 'zap',
      title: '还没有瞬间',
      description: '记录一句话、一张图，或者此刻的心情。',
      action: button('发布瞬间', { variant: 'primary', icon: 'zap', onClick: () => openMomentModal(null, ctx) }),
    }));
    return root;
  }

  const list = h('div', { class: 'moment-list' }, moments.map((moment) => {
    const images = Array.isArray(moment.images) ? moment.images : [];
    const previewItems = images.map((src) => ({ src, alt: '' }));
    return h('article', { class: 'card moment-card' },
      h('div', { class: 'card-body moment-card-body' },
        h('div', { class: 'moment-head' },
          h('div', { class: 'moment-head-main' },
            statusBadge(moment.status),
            h('span', { class: 'muted small moment-meta-time' }, formatDateTime(moment.created_at))),
          h('div', { class: 'cell-actions moment-actions' },
            rowAction('message', '查看评论', () => openMomentComments(moment, ctx)),
            rowAction('edit', '编辑瞬间', () => openMomentModal(moment, ctx)),
            rowAction('trash', '移入回收站', async () => {
              const ok = await confirmDialog({
                title: '移入回收站？',
                message: '确定将这条瞬间移入回收站吗？',
                confirmText: '移入回收站',
              });
              if (!ok) return;
              try {
                await api(`/api/admin/moments/${encodeURIComponent(moment.id)}`, { method: 'DELETE' });
                toast('瞬间已移入回收站', 'success');
                ctx.reload();
              } catch (err) {
                toast(err.message, 'error');
              }
            }))),
        moment.content ? h('p', { class: 'moment-content' }, moment.content) : null,
        images.length
          ? h('div', { class: 'moment-images' }, images.map((src, index) => h('a', {
            class: 'moment-thumb',
            href: src,
            rel: 'noopener noreferrer',
            'aria-label': '查看大图',
            title: '查看大图',
            onClick: (event) => {
              if (event.defaultPrevented || event.button !== 0 ||
                event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
              event.preventDefault();
              openMediaLightbox(previewItems, index);
            },
          }, h('img', { src, alt: '', loading: 'lazy' }))))
          : null,
        h('div', { class: 'moment-foot muted small' },
          h('span', { class: 'moment-stat' }, `${formatNumber(moment.like_count || 0)} 人点赞`),
          h('span', { class: 'moment-stat' }, `${formatNumber(moment.comment_count || 0)} 条评论`),
          moment.pending_comment_count
            ? h('span', { class: 'moment-stat is-pending' }, `${formatNumber(moment.pending_comment_count)} 条待审`)
            : null,
          h('span', { class: 'moment-updated' }, `最后更新 ${formatDateTime(moment.updated_at)}`))));
  }));

  root.append(list);
  return root;
}

/* ------------------------------------------------------------------ */
/* Pages                                                               */
/* ------------------------------------------------------------------ */

function openPageModal(page, ctx) {
  const editing = Boolean(page && page.id);
  const titleInput = h('input', {
    class: 'input',
    type: 'text',
    value: page ? page.title || '' : '',
    maxlength: '120',
    required: true,
  });
  const titleField = field('标题', titleInput, { required: true });
  const slugInput = h('input', {
    class: 'input mono',
    type: 'text',
    value: page ? page.slug || '' : '',
    placeholder: '留空自动生成',
  });
  const statusSelect = h('select', { class: 'input' },
    option('draft', '草稿', !page || page.status === 'draft'),
    option('published', '已发布', Boolean(page && page.status === 'published')));

  const contentInput = h('textarea', {
    class: 'input code-area modal-code-area',
    rows: 16,
    spellcheck: 'false',
    placeholder: '使用 Markdown 编写页面内容…',
  }, page ? page.content || '' : '');
  const counter = h('span', { class: 'counter' });
  const updateCounter = attachCounter(contentInput, counter);

  const draftKey = `mote.editor.draft.page.${editing ? page.id : 'new'}`;
  const draftNoticeSlot = h('div', { class: 'draft-notice-slot' });
  const draftStatus = h('span', { class: 'muted small draft-status' }, '本地草稿每 60 秒自动暂存');
  let dirty = false;
  const markPageDirty = () => { dirty = true; };

  function draftSnapshot() {
    return {
      title: titleInput.value,
      slug: slugInput.value,
      status: statusSelect.value,
      content: contentInput.value,
    };
  }

  function applyDraft(draft) {
    if (!draft) return;
    if (typeof draft.title === 'string') titleInput.value = draft.title;
    if (typeof draft.slug === 'string') slugInput.value = draft.slug;
    statusSelect.value = draft.status === 'published' ? 'published' : 'draft';
    if (typeof draft.content === 'string') contentInput.value = draft.content;
    updateCounter();
    dirty = true;
  }

  const content = h('div', { class: 'form-stack' },
    draftNoticeSlot,
    titleField,
    h('div', { class: 'form-grid' },
      field('Slug', slugInput, { hint: '用于页面链接，留空自动生成。' }),
      field('状态', statusSelect)),
    h('div', { class: 'field' },
      h('div', { class: 'field-label-row' },
        h('label', { class: 'field-label', for: contentInput.id }, '正文'),
        counter),
      contentInput,
      h('p', { class: 'field-hint' }, '支持 Markdown 语法。')),
    draftStatus);

  [titleInput, slugInput, contentInput].forEach((input) => input.addEventListener('input', markPageDirty));
  statusSelect.addEventListener('change', markPageDirty);

  const draftNotice = draftBanner(draftNoticeSlot);
  const existingDraft = readLocalDraft(draftKey);
  if (existingDraft) {
    draftNotice.show(existingDraft, () => {
      applyDraft(existingDraft);
      draftNotice.hide();
      toast('已恢复本地草稿', 'success');
    }, () => {
      clearLocalDraft(draftKey);
      draftNotice.hide();
      draftStatus.textContent = '已丢弃本地草稿';
    });
  }

  function persistPageDraftIfNeeded() {
    if (!dirty) return;
    const savedAt = writeLocalDraft(draftKey, draftSnapshot());
    if (savedAt) draftStatus.textContent = `本地草稿已暂存 ${formatDateTime(savedAt)}`;
    else draftStatus.textContent = '本地草稿暂存失败（浏览器存储不可用）';
  }
  function onPageDraftPageHide() { persistPageDraftIfNeeded(); }
  function onPageDraftVisibility() {
    if (document.visibilityState === 'hidden') persistPageDraftIfNeeded();
  }
  const localDraftTimer = window.setInterval(() => {
    if (!content.isConnected) {
      window.clearInterval(localDraftTimer);
      window.removeEventListener('pagehide', onPageDraftPageHide);
      document.removeEventListener('visibilitychange', onPageDraftVisibility);
      return;
    }
    persistPageDraftIfNeeded();
  }, 60000);
  window.addEventListener('pagehide', onPageDraftPageHide);
  document.addEventListener('visibilitychange', onPageDraftVisibility);
  function cleanupPageDraft() {
    window.clearInterval(localDraftTimer);
    window.removeEventListener('pagehide', onPageDraftPageHide);
    document.removeEventListener('visibilitychange', onPageDraftVisibility);
  }

  return formModal({
    title: editing ? '编辑页面' : '新建页面',
    size: 'xl',
    content,
    onClose: () => {
      persistPageDraftIfNeeded();
      cleanupPageDraft();
    },
    onSubmit: async () => {
      const title = titleInput.value.trim();
      if (!title) {
        setFieldError(titleField, '请输入页面标题。');
        throw new Error('请填写页面标题。');
      }
      try {
        await api(editing ? `/api/admin/pages/${encodeURIComponent(page.id)}` : '/api/admin/pages', {
          method: editing ? 'PUT' : 'POST',
          body: {
            title,
            slug: slugInput.value.trim(),
            content: contentInput.value,
            status: statusSelect.value,
          },
        });
        dirty = false;
        clearLocalDraft(draftKey);
        draftNotice.hide();
        draftStatus.textContent = '页面已保存，无需恢复本地草稿';
        toast(editing ? '页面已更新' : '页面已创建', 'success');
      } catch (err) {
        toast(err.message, 'error');
        throw err;
      }
      ctx.reload();
    },
  });
}

async function openPageEditor(id, ctx, trigger) {
  if (!id) {
    openPageModal(null, ctx);
    return;
  }
  if (trigger) trigger.disabled = true;
  try {
    const res = await api(`/api/admin/pages/${encodeURIComponent(id)}`);
    openPageModal(res.data, ctx);
  } catch (err) {
    toast(err.message, 'error');
  } finally {
    if (trigger) trigger.disabled = false;
  }
}

export async function pagesPage({ ctx }) {
  const res = await api('/api/admin/pages');
  const pages = Array.isArray(res.data) ? res.data : [];
  const root = h('div', { class: 'page-stack' });

  root.append(h('div', { class: 'toolbar card' },
    h('div', { class: 'toolbar-filters' },
      h('span', { class: 'toolbar-count' }, `共 ${formatNumber(pages.length)} 个页面`)),
    h('div', { class: 'toolbar-actions' },
      button('新建页面', { variant: 'primary', icon: 'plus', onClick: () => openPageModal(null, ctx) }))));

  if (!pages.length) {
    root.append(emptyState({
      icon: 'page',
      title: '还没有独立页面',
      description: '创建关于、友链等固定页面。',
      action: button('新建页面', { variant: 'primary', icon: 'plus', onClick: () => openPageModal(null, ctx) }),
    }));
    return root;
  }

  const table = h('table', { class: 'data-table' },
    h('thead', {},
      h('tr', {},
        h('th', { scope: 'col' }, '页面'),
        h('th', { scope: 'col' }, 'Slug'),
        h('th', { scope: 'col' }, '状态'),
        h('th', { scope: 'col' }, '更新时间'),
        h('th', { scope: 'col', class: 'actions-col' }, '操作'))),
    h('tbody', {}, pages.map((page) => {
      const historyBtn = rowAction('clock', '历史版本', () => {
        openRevisionHistory({ resource: 'pages', targetId: page.id, label: '页面', ctx });
      });
      const editBtn = rowAction('edit', '编辑页面', (event) => {
        openPageEditor(page.id, ctx, event.currentTarget);
      });
      const deleteBtn = rowAction('trash', '移入回收站', async () => {
        const ok = await confirmDialog({
          title: '移入回收站？',
          message: `确定将页面「${page.title}」移入回收站吗？`,
          confirmText: '移入回收站',
        });
        if (!ok) return;
        try {
          await api(`/api/admin/pages/${encodeURIComponent(page.id)}`, { method: 'DELETE' });
          toast('页面已移入回收站', 'success');
          ctx.reload();
        } catch (err) {
          toast(err.message, 'error');
        }
      });
      return h('tr', {},
        h('td', {}, cellStrong(page.title || '（无标题）')),
        h('td', {}, h('code', { class: 'mono' }, page.slug || '—')),
        h('td', {}, statusBadge(page.status)),
        h('td', { class: 'nowrap muted' }, formatDateTime(page.updated_at)),
        h('td', { class: 'actions-col' }, h('div', { class: 'cell-actions' }, historyBtn, editBtn, deleteBtn)));
    })));

  labelTable(table);
  root.append(h('div', { class: 'card' }, h('div', { class: 'table-wrap' }, table)));
  return root;
}

/* ------------------------------------------------------------------ */
/* Recycle bin                                                         */
/* ------------------------------------------------------------------ */

const RECYCLE_KINDS = { '': '全部', post: '文章', page: '页面', moment: '瞬间' };

export async function recyclePage({ ctx }) {
  let kind = '';
  let query = '';
  let page = 1;
  let loaded = false;
  let loadSeq = 0;
  let items = [];
  let meta = {};
  let retentionDays = null;
  let busy = false;
  const selected = new Map();

  const root = h('div', { class: 'page-stack' });

  const kindButtons = new Map();
  const kindSwitch = h('div', { class: 'segmented', role: 'tablist', 'aria-label': '内容类型' });
  for (const [value, label] of Object.entries(RECYCLE_KINDS)) {
    const btn = h('button', {
      type: 'button',
      class: 'segmented-item',
      role: 'tab',
      'aria-selected': value === kind ? 'true' : 'false',
      onClick: () => {
        if (kind === value) return;
        kind = value;
        page = 1;
        selected.clear();
        syncKindButtons();
        updateSelectionUi();
        load(1);
      },
    }, label);
    kindButtons.set(value, btn);
    kindSwitch.append(btn);
  }
  function syncKindButtons() {
    for (const [value, btn] of kindButtons) {
      const active = value === kind;
      btn.classList.toggle('is-active', active);
      btn.setAttribute('aria-selected', active ? 'true' : 'false');
    }
  }

  const searchInput = h('input', {
    type: 'search',
    class: 'input input-sm',
    placeholder: '搜索标题…',
    'aria-label': '搜索回收站标题',
    value: query,
  });
  const searchForm = h('form', {
    class: 'recycle-search',
    onSubmit: (event) => {
      event.preventDefault();
      query = searchInput.value.trim();
      page = 1;
      selected.clear();
      updateSelectionUi();
      load(1);
    },
  },
    searchInput,
    button('搜索', { type: 'submit', variant: 'secondary', size: 'sm', icon: 'search' }));
  searchInput.addEventListener('search', () => {
    if (!searchInput.value && query) {
      query = '';
      page = 1;
      selected.clear();
      updateSelectionUi();
      load(1);
    }
  });

  const countEl = h('span', { class: 'toolbar-count muted small' }, '');
  const clearBtn = button('清空回收站', {
    variant: 'ghost',
    size: 'sm',
    icon: 'trash',
    className: 'btn-danger-ghost',
    onClick: clearRecycle,
  });
  const refreshBtn = button('刷新', {
    variant: 'ghost',
    size: 'sm',
    icon: 'refresh',
    title: '刷新',
    ariaLabel: '刷新',
    onClick: () => load(page),
  });

  const toolbar = h('div', { class: 'toolbar card' },
    h('div', { class: 'toolbar-filters' }, kindSwitch, searchForm),
    h('div', { class: 'toolbar-actions' }, refreshBtn, countEl, clearBtn));

  const retentionHint = h('p', { class: 'recycle-retention-hint muted small' }, '');

  const selectionCount = h('span', { class: 'recycle-selection-count' }, '已选择 0 项');
  const selectAllBtn = button('选择本页', { variant: 'ghost', size: 'sm', onClick: selectCurrentPage });
  const cancelSelectBtn = button('取消选择', { variant: 'ghost', size: 'sm', onClick: clearSelection });
  const actionButtons = new Map();
  function makeAction(action, label, call, opts = {}) {
    const btn = button(label, {
      variant: opts.variant || 'ghost',
      size: 'sm',
      icon: opts.icon || null,
      className: opts.className || '',
      onClick: () => runBulk(action, label, opts),
    });
    actionButtons.set(action, btn);
    return btn;
  }
  const selectionBar = h('div', { class: 'media-selection-bar recycle-selection-bar' },
    h('span', { class: 'media-selection-count-wrap' }, selectionCount),
    h('div', { class: 'inline-actions' },
      selectAllBtn,
      cancelSelectBtn,
      makeAction('restore', '恢复所选', '恢复', { icon: 'refresh' }),
      makeAction('pin', '置顶所选', '置顶', { icon: 'pin' }),
      makeAction('unpin', '取消置顶', '取消置顶'),
      makeAction('hide', '隐藏所选', '隐藏', { icon: 'eye' }),
      makeAction('show', '取消隐藏', '取消隐藏', { icon: 'eye' }),
      makeAction('purge', '永久删除', '永久删除', { variant: 'danger', icon: 'trash' })));

  const listHost = h('div', { class: 'recycle-list' });

  function selectedItems() {
    return [...selected.values()].map((item) => ({ kind: item.kind, id: item.id }));
  }

  function updateSelectionUi() {
    const count = selected.size;
    selectionCount.textContent = `已选择 ${count} 项`;
    for (const btn of actionButtons.values()) {
      btn.disabled = count === 0 || busy;
    }
    selectAllBtn.disabled = busy || items.length === 0 || items.every((item) => selected.has(selectionKey(item)));
    cancelSelectBtn.disabled = busy || count === 0;
    const headerCheck = listHost.querySelector('.recycle-select-all');
    if (headerCheck) {
      const selectedOnPage = items.filter((item) => selected.has(selectionKey(item))).length;
      headerCheck.checked = items.length > 0 && selectedOnPage === items.length;
      headerCheck.indeterminate = selectedOnPage > 0 && selectedOnPage < items.length;
      headerCheck.disabled = busy || items.length === 0;
    }
    for (const check of listHost.querySelectorAll('.recycle-row-check')) {
      check.disabled = busy;
    }
    for (const actionBtn of listHost.querySelectorAll('[data-recycle-action]')) {
      actionBtn.disabled = busy;
    }
  }

  function selectionKey(item) {
    return `${item.kind}:${item.id}`;
  }

  function toggleItem(item, checked) {
    const key = selectionKey(item);
    if (checked) selected.set(key, item);
    else selected.delete(key);
    updateSelectionUi();
  }

  function selectCurrentPage() {
    for (const item of items) selected.set(selectionKey(item), item);
    updateSelectionUi();
  }

  function clearSelection() {
    selected.clear();
    updateSelectionUi();
  }

  function updateCount() {
    const total = Number(meta && meta.total) || 0;
    countEl.textContent = `共 ${total} 条回收站内容`;
  }

  function renderList() {
    const table = h('table', { class: 'data-table recycle-table' });
    const headCheck = h('input', {
      type: 'checkbox',
      class: 'recycle-select-all',
      'aria-label': '选择本页全部',
      onChange: (event) => {
        if (event.target.checked) selectCurrentPage();
        else clearSelection();
      },
    });
    const thead = h('thead', {}, h('tr', {},
      h('th', { class: 'recycle-check-col' }, headCheck),
      h('th', {}, '标题'),
      h('th', {}, '类型'),
      h('th', {}, '状态'),
      h('th', {}, '删除时间'),
      h('th', { class: 'actions-col' }, '操作')));
    const tbody = h('tbody');
    for (const item of items) {
      const key = selectionKey(item);
      const check = h('input', {
        type: 'checkbox',
        class: 'recycle-row-check',
        'aria-label': '选择此项',
        checked: selected.has(key),
        onChange: (event) => toggleItem(item, event.target.checked),
      });
      const titleEl = h('div', { class: 'cell-stack' },
        h('span', { class: 'cell-strong' }, item.title || '未命名内容'),
        item.slug ? rowSub(`/${item.slug}`) : rowSub(`ID ${item.id}`));
      const actions = h('div', { class: 'cell-actions' },
        button('恢复', {
          variant: 'ghost',
          size: 'sm',
          icon: 'refresh',
          onClick: () => runBulk('restore', '恢复', {}, { single: item }),
        }),
        button('永久删除', {
          variant: 'ghost',
          size: 'sm',
          icon: 'trash',
          className: 'btn-danger-ghost',
          onClick: () => runBulk('purge', '永久删除', { variant: 'danger' }, { single: item }),
        }));
      for (const actionBtn of actions.querySelectorAll('button')) {
        actionBtn.dataset.recycleAction = '1';
      }
      const tr = h('tr', {},
        h('td', { class: 'recycle-check-col' }, check),
        h('td', { 'data-label': '标题' }, titleEl),
        h('td', { 'data-label': '类型' }, h('span', { class: 'badge badge-muted' }, RECYCLE_KINDS[item.kind] || item.kind)),
        h('td', { 'data-label': '状态' }, statusBadge(item.status || 'draft')),
        h('td', { 'data-label': '删除时间' }, h('span', { class: 'small muted' }, formatDateTime(item.deleted_at))),
        h('td', { class: 'actions-col', 'data-label': '操作' }, actions));
      tbody.append(tr);
    }
    table.append(thead, tbody);
    const wrap = h('div', { class: 'table-wrap' }, table);
    const pager = pagination(meta, load);
    listHost.replaceChildren(wrap, pager || '');
    updateSelectionUi();
  }

  function showEmpty() {
    listHost.replaceChildren(h('div', { class: 'card' }, emptyState({
      icon: 'trash',
      title: query ? '没有匹配的回收站内容' : '回收站是空的',
      description: query ? '换个关键词，或切换内容类型后再试。' : '删除的文章、页面或瞬间会暂存在这里，可在保留期内恢复。',
    })));
    updateSelectionUi();
  }

  function updateRetentionHint() {
    if (retentionDays === null) {
      retentionHint.textContent = '';
      return;
    }
    retentionHint.textContent = retentionDays > 0
      ? `回收站内容会保留 ${retentionDays} 天，到期后自动永久删除。`
      : '回收站内容不会自动清理，请定期手动清空。';
  }

  async function load(targetPage = 1) {
    const nextPage = Math.max(1, Number(targetPage) || 1);
    if (loaded && nextPage !== page) {
      selected.clear();
      updateSelectionUi();
    }
    page = nextPage;
    const seq = ++loadSeq;
    if (!loaded) {
      listHost.replaceChildren(loadingState('正在加载…'));
    }
    const params = new URLSearchParams({ page: String(page), limit: '20' });
    if (kind) params.set('kind', kind);
    if (query) params.set('q', query);
    try {
      const res = await api(`/api/admin/recycle?${params.toString()}`);
      if (seq !== loadSeq) return;
      loaded = true;
      const data = res.data || {};
      items = Array.isArray(data.items) ? data.items : [];
      meta = res.meta && res.meta.pagination ? res.meta.pagination : {};
      if (typeof data.retention_days === 'number') {
        retentionDays = data.retention_days;
        updateRetentionHint();
      }
      if (!items.length && page > 1 && Number(meta.total_pages) > 0 && page > Number(meta.total_pages)) {
        return load(Number(meta.total_pages));
      }
      updateCount();
      if (!items.length) {
        showEmpty();
      } else {
        renderList();
      }
    } catch (err) {
      if (seq !== loadSeq) return;
      updateCount();
      listHost.replaceChildren(errorState(err, () => load(page)));
    }
  }

  function actionLabel(action) {
    return {
      restore: '恢复',
      purge: '永久删除',
      pin: '置顶',
      unpin: '取消置顶',
      hide: '隐藏',
      show: '取消隐藏',
    }[action] || action;
  }

  async function runBulk(action, label, { variant = 'ghost' } = {}, { single = null } = {}) {
    if (busy) return;
    const targetItems = single ? [single] : selectedItems();
    if (!targetItems.length) {
      toast('请先选择要操作的内容', 'info');
      return;
    }
    if (action === 'purge') {
      const ok = await confirmDialog({
        title: single ? '永久删除这项内容？' : `永久删除所选 ${targetItems.length} 项内容？`,
        message: '永久删除后无法恢复，相关数据将永久移除。',
        confirmText: '永久删除',
        danger: true,
      });
      if (!ok) return;
    }
    busy = true;
    updateSelectionUi();
    try {
      const res = await api('/api/admin/recycle/bulk', {
        method: 'POST',
        body: { action, items: targetItems },
      });
      const result = res.data || {};
      const applied = Number(result.applied) || 0;
      const skipped = Number(result.skipped) || 0;
      if (skipped > 0) {
        toast(applied > 0 ? `已处理 ${applied} 项，跳过 ${skipped} 项` : `已跳过 ${skipped} 项`, skipped > 0 && applied === 0 ? 'info' : 'success');
      } else {
        toast(`已处理 ${applied} 项`, applied > 0 ? 'success' : 'info');
      }
      selected.clear();
      busy = false;
      updateSelectionUi();
      await load(page);
    } catch (err) {
      toast(err.message || '操作失败，请稍后重试。', 'error');
      busy = false;
      updateSelectionUi();
    } finally {
      busy = false;
      updateSelectionUi();
    }
  }

  async function clearRecycle() {
    if (busy) return;
    const ok = await confirmDialog({
      title: '清空回收站？',
      message: '回收站中的全部内容将被永久删除且无法恢复。',
      confirmText: '清空回收站',
      danger: true,
    });
    if (!ok) return;
    busy = true;
    updateSelectionUi();
    try {
      const res = await api('/api/admin/recycle/clear', {
        method: 'POST',
        body: { confirm: true },
      });
      const data = res.data || {};
      const purged = Number(data.purged) || 0;
      const skipped = Number(data.skipped) || 0;
      if (skipped > 0) toast(`已清空 ${purged} 项，跳过 ${skipped} 项`, 'info');
      else toast(purged > 0 ? `已清空 ${purged} 项` : '回收站已经是空的', purged > 0 ? 'success' : 'info');
      selected.clear();
      await load(1);
    } catch (err) {
      toast(err.message || '清空回收站失败', 'error');
    } finally {
      busy = false;
      updateSelectionUi();
    }
  }

  root.append(toolbar, retentionHint, selectionBar, listHost);
  syncKindButtons();
  updateSelectionUi();
  load(1);
  return root;
}

/* ------------------------------------------------------------------ */
/* Topics                                                              */
/* ------------------------------------------------------------------ */

function openTopicModal(topic, ctx) {
  const nameInput = textInput(topic ? topic.name : '', {
    maxlength: '60',
    required: true,
    placeholder: '例如：从零搭建博客',
    autocomplete: 'off',
  });
  const nameField = field('专题名称', nameInput, {
    required: true,
    hint: '1–60 个字符，显示在专题页与文章专题链接上。',
  });
  const slugInput = h('input', {
    class: 'input mono',
    type: 'text',
    value: topic ? topic.slug || '' : '',
    placeholder: '留空自动生成',
  });
  const descInput = h('textarea', {
    class: 'input',
    rows: 3,
    maxlength: '500',
    placeholder: '可选：介绍这个专题收录的内容。',
  }, topic ? topic.description || '' : '');
  const sortInput = h('input', {
    class: 'input',
    type: 'number',
    min: '0',
    step: '1',
    value: topic ? String(topic.sort || 0) : '0',
  });
  const content = h('div', { class: 'form-stack' },
    nameField,
    field('Slug', slugInput, { hint: '专题页 URL 片段，留空自动生成。' }),
    field('专题描述', descInput, { hint: '最多 500 个字符，可留空。' }),
    field('排序', sortInput, { hint: '数字越小越靠前。' }));

  return formModal({
    title: topic ? '编辑专题' : '新建专题',
    content,
    onSubmit: async () => {
      const name = nameInput.value.trim();
      if (!name) {
        setFieldError(nameField, '请输入专题名称。');
        throw new Error('请填写专题名称。');
      }
      const body = {
        name,
        slug: slugInput.value.trim(),
        description: descInput.value.trim(),
        sort: Number(sortInput.value) || 0,
      };
      try {
        await api(topic ? `/api/admin/topics/${encodeURIComponent(topic.id)}` : '/api/admin/topics', {
          method: topic ? 'PUT' : 'POST',
          body,
        });
        toast(topic ? '专题已更新' : '专题已创建', 'success');
      } catch (err) {
        toast(err.message, 'error');
        throw err;
      }
      ctx.reload();
    },
  });
}

export async function topicsPage({ ctx }) {
  const res = await api('/api/admin/topics');
  const topics = Array.isArray(res.data) ? res.data : [];
  const root = h('div', { class: 'page-stack' });

  root.append(h('div', { class: 'toolbar card' },
    h('div', { class: 'toolbar-filters' },
      h('span', { class: 'toolbar-count' }, `共 ${formatNumber(topics.length)} 个专题`)),
    h('div', { class: 'toolbar-actions' },
      button('新建专题', { variant: 'primary', icon: 'plus', onClick: () => openTopicModal(null, ctx) }))));

  if (!topics.length) {
    root.append(emptyState({
      icon: 'folder',
      title: '还没有专题',
      description: '专题可以把同一系列的文章聚合为一个可分享的阅读合集。',
      action: button('新建专题', { variant: 'primary', icon: 'plus', onClick: () => openTopicModal(null, ctx) }),
    }));
    return root;
  }

  const table = h('table', { class: 'data-table' },
    h('thead', {},
      h('tr', {},
        h('th', { scope: 'col' }, '专题'),
        h('th', { scope: 'col' }, 'Slug'),
        h('th', { scope: 'col', class: 'num' }, '文章数'),
        h('th', { scope: 'col', class: 'num' }, '排序'),
        h('th', { scope: 'col', class: 'actions-col' }, '操作'))),
    h('tbody', {}, topics.map((topic) => {
      const deleteBtn = rowAction('trash', '删除专题', async () => {
        const ok = await confirmDialog({
          title: '删除专题？',
          message: `确定删除专题「${topic.name}」吗？专题内的文章不会被删除，仅解除关联。`,
          confirmText: '删除专题',
        });
        if (!ok) return;
        try {
          await api(`/api/admin/topics/${encodeURIComponent(topic.id)}`, { method: 'DELETE' });
          toast('专题已删除', 'success');
          ctx.reload();
        } catch (err) {
          toast(err.message, 'error');
        }
      });
      return h('tr', {},
        h('td', {}, h('div', { class: 'cell-stack' },
          h('div', { class: 'cell-title-line' }, cellStrong(topic.name)),
          topic.description ? rowSub(topic.description) : null)),
        h('td', {}, h('code', { class: 'mono' }, topic.slug || '—')),
        h('td', { class: 'num' }, formatNumber(topic.post_count || 0)),
        h('td', { class: 'num' }, formatNumber(topic.sort || 0)),
        h('td', { class: 'actions-col' }, h('div', { class: 'cell-actions' },
          rowAction('edit', '编辑专题', () => openTopicModal(topic, ctx)),
          deleteBtn)));
    })));

  labelTable(table);
  root.append(h('div', { class: 'card' }, h('div', { class: 'table-wrap' }, table)));
  return root;
}

/* ------------------------------------------------------------------ */
/* Routes                                                              */
/* ------------------------------------------------------------------ */

export const contentRoutes = [
  { path: ['posts'], title: '文章', subtitle: '管理全部文章、草稿与发布状态', nav: 'posts', render: postsPage },
  { path: ['posts', 'new'], title: '新建文章', subtitle: '撰写并发布一篇新文章', nav: 'posts', render: postEditorPage },
  { path: ['posts', 'edit', ':id'], title: '编辑文章', subtitle: '修改正文与发布设置', nav: 'posts', render: postEditorPage },
  { path: ['categories'], title: '分类', subtitle: '组织文章的分类结构', nav: 'categories', render: categoriesPage },
  { path: ['tags'], title: '标签', subtitle: '维护文章标签', nav: 'tags', render: tagsPage },
  { path: ['topics'], title: '专题', subtitle: '组织系列文章与阅读合集', nav: 'topics', render: topicsPage },
  { path: ['moments'], title: '瞬间', subtitle: '发布短内容与图片', nav: 'moments', render: momentsPage },
  { path: ['pages'], title: '页面', subtitle: '管理关于、友链等固定页面', nav: 'pages', render: pagesPage },
  { path: ['recycle'], title: '回收站', subtitle: '恢复或永久删除已删除的内容', nav: 'recycle', render: recyclePage },
];
