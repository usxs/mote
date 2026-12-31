/* Mote admin — comments, media, settings, account and update screens. */

import {
  api, state, h, svgIcon, button, linkButton, field, setFieldError, setFieldStatus, checkboxField,
  toast, confirmDialog, formModal, openModal, emptyState, errorState,
  loadingState, pagination, formatDateTime, formatDate, formatNumber,
  formatBytes, formatRelative, statusBadge, statusLabel, copyText, isHttpUrl, isHttpOrigin,
  safeHref, setButtonBusy, flashButtonSuccess, textInput, truncate,
  passkeySupported, passkeyErrorMessage, createPasskey, credentialToJSON, labelTable,
  identifyDevice, deviceGlyph, collapsibleList, motionBehavior, prefersReducedMotion,
} from './core.js?v=1.1.3';
import { autoBackupPanel } from './auto_backup.js?v=1.1.3';
import { createRedirectsPanel } from './redirects.js?v=1.1.3';
import { transferPanel, webhookSettingsPanel, indexNowSettingsPanel } from './batch2.js?v=1.1.3';

/* ------------------------------------------------------------------ */
/* Shared bits                                                         */
/* ------------------------------------------------------------------ */

function option(value, label, selected = false) {
  return h('option', { value, selected }, label);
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

function commentsHash({ page = 1, status = '', target = '' } = {}) {
  const params = new URLSearchParams();
  if (status) params.set('status', status);
  if (target) params.set('target', target);
  if (page > 1) params.set('page', String(page));
  const query = params.toString();
  return `#/comments${query ? `?${query}` : ''}`;
}

export async function commentsPage({ query, ctx }) {
  const page = Math.max(1, parseInt(query.get('page') || '1', 10) || 1);
  const status = query.get('status') || '';
  const target = query.get('target') || '';
  const params = new URLSearchParams({ page: String(page), limit: '20' });
  if (status) params.set('status', status);
  if (target) params.set('target', target);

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
    location.hash = commentsHash({ status: statusSelect.value, target });
  });

  const targetSelect = h('select', { class: 'input input-sm', 'aria-label': '按评论目标筛选' },
    option('', '全部来源', target === ''),
    option('post', '文章', target === 'post'),
    option('moment', '瞬间', target === 'moment'));
  targetSelect.addEventListener('change', () => {
    location.hash = commentsHash({ status, target: targetSelect.value });
  });

  const root = h('div', { class: 'page-stack' });
  root.append(h('div', { class: 'toolbar card' },
    h('div', { class: 'toolbar-filters' }, statusSelect, targetSelect,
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

  function openReplyModal(comment) {
    const input = h('textarea', {
      class: 'input',
      rows: 5,
      maxlength: '2000',
      placeholder: '写下回复…',
      required: true,
    });
    const content = h('div', { class: 'form-stack' },
      h('p', { class: 'muted small' },
        `回复 ${comment.name || '匿名访客'}：${truncate(comment.content || '', 80)}`),
      field('回复内容', input, { required: true, hint: '回复会立即公开显示，并标记为站长。' }));
    return formModal({
      title: '回复评论',
      content,
      size: 'lg',
      submitLabel: '发送回复',
      onSubmit: async () => {
        const text = input.value.trim();
        if (!text) throw new Error('请输入回复内容。');
        try {
          await api(`/api/admin/comments/${encodeURIComponent(comment.id)}/reply`, {
            method: 'POST',
            body: { content: text },
          });
          toast('回复已发布', 'success');
        } catch (err) {
          toast(err.message, 'error');
          throw err;
        }
        ctx.reload();
      },
    });
  }

  const table = h('table', { class: 'data-table comments-table' },
    h('thead', {},
      h('tr', {},
        h('th', { scope: 'col' }, '评论者'),
        h('th', { scope: 'col' }, '内容'),
        h('th', { scope: 'col' }, '目标'),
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
      const reply = rowAction('message', '回复评论', () => openReplyModal(comment));
      const isMoment = comment.target_type === 'moment' || Boolean(comment.moment_id);
      const targetTitle = isMoment ? '瞬间' : comment.post_title || `文章 #${comment.post_id}`;
      return h('tr', {},
        h('td', {},
          h('div', { class: 'cell-name' },
            h('span', { class: 'cell-strong' }, comment.name || '匿名访客'),
            comment.is_owner ? ownerBadge() : null),
          comment.email ? h('div', { class: 'row-sub' }, comment.email) : null,
          comment.ip ? h('div', { class: 'row-sub mono' }, comment.ip) : null),
        h('td', { class: 'comment-cell' },
          h('p', { class: 'comment-text' }, truncate(comment.content || '', 180))),
        h('td', {},
          h('div', { class: 'cell-strong' },
            targetTitle,
            isMoment && comment.moment_id ? ` #${comment.moment_id}` : ''),
          isMoment && comment.moment_preview
            ? h('div', { class: 'row-sub' }, truncate(comment.moment_preview, 42))
            : null,
          comment.parent_id ? h('div', { class: 'row-sub' }, `回复 #${comment.parent_id}`) : null),
        h('td', {}, statusBadge(comment.status)),
        h('td', { class: 'nowrap muted' }, formatDateTime(comment.created_at)),
        h('td', { class: 'actions-col' },
          h('div', { class: 'cell-actions' }, reply, approve, reject, spam, remove)));
    })));

  labelTable(table);
  root.append(h('div', { class: 'card' }, h('div', { class: 'table-wrap' }, table)));
  const pager = pagination(meta, (nextPage) => {
    location.hash = commentsHash({ page: nextPage, status, target });
  });
  if (pager) root.append(pager);
  return root;
}

/* ------------------------------------------------------------------ */
/* Media                                                               */
/* ------------------------------------------------------------------ */

function mediaHash({ page = 1, q = '', group = '' } = {}) {
  const params = new URLSearchParams();
  if (group) params.set('group', String(group));
  if (q) params.set('q', q);
  if (page > 1) params.set('page', String(page));
  const query = params.toString();
  return `#/media${query ? `?${query}` : ''}`;
}

const ACCEPTED_MEDIA = 'image/jpeg,image/png,image/gif,image/webp,image/avif';

function mediaLimitBytes() {
  return ((state.demo || (state.me && state.me.demo)) ? 10 : 25) * 1024 * 1024;
}

let mediaLightbox = null;

function closeMediaLightbox(options = {}) {
  if (!mediaLightbox) return;
  const current = mediaLightbox;
  const immediate = Boolean(options && options.immediate) || prefersReducedMotion();
  mediaLightbox = null;
  document.removeEventListener('keydown', current.onKeyDown, true);
  window.removeEventListener('hashchange', current.onHashChange);
  if (current.previous && typeof current.previous.focus === 'function') {
    try { current.previous.focus({ preventScroll: true }); } catch { /* ignore */ }
  }
  const cleanup = () => {
    current.overlay.remove();
    if (!mediaLightbox) document.body.classList.remove('lightbox-open');
  };
  if (immediate) {
    cleanup();
    return;
  }
  current.overlay.classList.add('is-closing');
  let done = false;
  const finish = () => {
    if (done) return;
    done = true;
    cleanup();
  };
  current.overlay.addEventListener('animationend', finish, { once: true });
  window.setTimeout(finish, 220);
}

export function openMediaLightbox(items, index = 0) {
  if (!Array.isArray(items) || !items.length) return;
  closeMediaLightbox({ immediate: true });

  const total = items.length;
  let current = Math.max(0, Math.min(index, total - 1));

  const overlay = h('div', {
    class: 'media-lightbox',
    role: 'dialog',
    'aria-modal': 'true',
    'aria-label': '图片预览',
  });
  const figure = h('figure', { class: 'media-lightbox-figure' });
  const image = h('img', { class: 'media-lightbox-image', alt: '', decoding: 'async' });
  figure.append(image);
  const counter = h('p', { class: 'media-lightbox-counter', 'aria-live': 'polite' });
  const closeBtn = h('button', {
    type: 'button',
    class: 'media-lightbox-close',
    'aria-label': '关闭图片预览',
  }, '×');
  const prevBtn = h('button', {
    type: 'button',
    class: 'media-lightbox-nav media-lightbox-nav--prev',
    'aria-label': '上一张',
  }, '‹');
  const nextBtn = h('button', {
    type: 'button',
    class: 'media-lightbox-nav media-lightbox-nav--next',
    'aria-label': '下一张',
  }, '›');
  overlay.append(figure, counter, closeBtn, prevBtn, nextBtn);

  const render = () => {
    const item = items[current];
    if (!item) return;
    image.src = item.src;
    image.alt = item.alt || '';
    counter.textContent = total > 1 ? `${current + 1} / ${total}` : '';
    prevBtn.hidden = total < 2;
    nextBtn.hidden = total < 2;
  };

  const move = (delta) => {
    if (total < 2) return;
    current = (current + delta + total) % total;
    render();
  };

  const onKeyDown = (event) => {
    if (event.key === 'Escape') {
      event.preventDefault();
      closeMediaLightbox();
    } else if (event.key === 'ArrowLeft') {
      event.preventDefault();
      move(-1);
    } else if (event.key === 'ArrowRight') {
      event.preventDefault();
      move(1);
    } else if (event.key === 'Tab') {
      const buttons = [closeBtn, prevBtn, nextBtn].filter((btn) => !btn.hidden);
      const first = buttons[0];
      const last = buttons[buttons.length - 1];
      if (event.shiftKey && (document.activeElement === first || !overlay.contains(document.activeElement))) {
        event.preventDefault();
        last.focus();
      } else if (!event.shiftKey && document.activeElement === last) {
        event.preventDefault();
        first.focus();
      }
    }
  };

  const onHashChange = () => closeMediaLightbox();

  closeBtn.addEventListener('click', closeMediaLightbox);
  prevBtn.addEventListener('click', () => move(-1));
  nextBtn.addEventListener('click', () => move(1));
  overlay.addEventListener('click', (event) => {
    if (event.target === overlay || event.target === figure) closeMediaLightbox();
  });

  const previous = document.activeElement;
  document.body.append(overlay);
  document.body.classList.add('lightbox-open');
  document.addEventListener('keydown', onKeyDown, true);
  window.addEventListener('hashchange', onHashChange);
  mediaLightbox = { overlay, onKeyDown, onHashChange, previous };
  render();
  closeBtn.focus({ preventScroll: true });
}

export async function mediaPage({ query, ctx }) {
  const page = Math.max(1, parseInt(query.get('page') || '1', 10) || 1);
  const q = (query.get('q') || '').trim();
  const groupParam = (query.get('group') || '').trim();

  const groupsRes = await api('/api/admin/media/groups');
  const groups = Array.isArray(groupsRes.data) ? groupsRes.data : [];
  const selectedGroup = groups.find((group) => String(group.id) === groupParam)
    || groups.find((group) => group.is_default)
    || groups[0]
    || null;
  const groupId = selectedGroup ? selectedGroup.id : 0;
  const groupValue = groupId ? String(groupId) : '';
  const selectedGroupName = selectedGroup ? selectedGroup.name : '默认分组';

  const params = new URLSearchParams({ page: String(page), limit: '24' });
  if (q) params.set('q', q);
  if (groupId) params.set('group_id', String(groupId));

  const res = await api(`/api/admin/media?${params.toString()}`);
  const items = Array.isArray(res.data) ? res.data : [];
  const meta = res.meta && res.meta.pagination ? res.meta.pagination : {};

  const root = h('div', { class: 'page-stack' });
  const selectedIds = new Set();
  let moving = false;

  function goToGroup(group) {
    const next = mediaHash({ group: String(group.id) });
    if (location.hash === next) ctx.reload();
    else location.hash = next;
  }

  function openGroupForm(editing = null) {
    const nameInput = textInput(editing ? editing.name : '', {
      maxlength: '80',
      required: true,
      placeholder: '例如：文章配图',
      autocomplete: 'off',
    });
    const nameField = field('分组名称', nameInput, { required: true, hint: '最多 80 个字符' });
    const uuidInput = editing ? null : textInput('', {
      placeholder: '留空自动生成 UUID',
      autocomplete: 'off',
      spellcheck: 'false',
    });
    const uuidField = editing ? null : field('UUID（可选）', uuidInput, {
      hint: '留空自动生成；手动填写需为标准 8-4-4-4-12 UUID，创建后不可修改',
    });
    const content = editing
      ? [
        nameField,
        h('p', { class: 'media-group-uuid-note' }, 'UUID：', h('code', {}, editing.uuid || ''),
          '（创建后不可修改）'),
      ]
      : [nameField, uuidField];

    return formModal({
      title: editing ? '重命名分组' : '新建分组',
      content,
      submitLabel: editing ? '保存' : '创建',
      onSubmit: async () => {
        const name = nameInput.value.trim();
        if (!name) {
          setFieldError(nameField, '请输入分组名称。');
          nameInput.focus();
          throw new Error('请输入分组名称。');
        }
        if (Array.from(name).length > 80) {
          setFieldError(nameField, '分组名称不能超过 80 个字符。');
          nameInput.focus();
          throw new Error('分组名称不能超过 80 个字符。');
        }
        try {
          if (editing) {
            await api(`/api/admin/media/groups/${encodeURIComponent(editing.id)}`, {
              method: 'PUT',
              body: { name },
            });
            toast('分组已重命名', 'success');
            ctx.reload();
          } else {
            const payload = { name };
            const uuid = uuidInput.value.trim();
            if (uuid) payload.uuid = uuid;
            const createdRes = await api('/api/admin/media/groups', { method: 'POST', body: payload });
            const created = createdRes.data || {};
            toast(`已创建分组「${created.name || name}」`, 'success');
            const next = mediaHash({ group: String(created.id || '') });
            if (location.hash === next) ctx.reload();
            else location.hash = next;
          }
        } catch (err) {
          toast(err.message, 'error');
          throw err;
        }
      },
    });
  }

  async function removeGroup(group, btn) {
    const ok = await confirmDialog({
      title: '删除分组',
      message: `确定删除分组「${group.name}」吗？只有空分组可以删除，分组内仍有图片时请先移动图片。`,
      confirmText: '删除',
    });
    if (!ok) return;
    setButtonBusy(btn, true, '删除中…');
    try {
      await api(`/api/admin/media/groups/${encodeURIComponent(group.id)}`, { method: 'DELETE' });
      toast('分组已删除', 'success');
      if (selectedGroup && selectedGroup.id === group.id) {
        const fallback = groups.find((item) => item.is_default);
        const next = mediaHash({ group: fallback ? String(fallback.id) : '' });
        if (location.hash === next) ctx.reload();
        else location.hash = next;
      } else {
        ctx.reload();
      }
    } catch (err) {
      toast(err.message, 'error');
      setButtonBusy(btn, false);
    }
  }

  const groupRows = groups.map((group) => {
    const active = Boolean(selectedGroup && selectedGroup.id === group.id);
    const selectBtn = h('button', {
      type: 'button',
      class: 'media-group-select',
      title: group.uuid ? `UUID: ${group.uuid}` : group.name,
      'aria-current': active ? 'true' : null,
      onClick: () => goToGroup(group),
    },
    h('span', { class: 'media-group-name-wrap' },
      h('span', { class: 'media-group-name' }, group.name),
      group.is_default ? h('span', { class: 'media-group-tag' }, '默认') : null),
    h('span', { class: 'media-group-count' }, formatNumber(group.count || 0)));

    const actions = h('div', { class: 'media-group-actions' },
      rowAction('edit', '重命名分组', () => openGroupForm(group)),
      group.is_default ? null : rowAction('trash', '删除分组', (event) => {
        removeGroup(group, event.currentTarget);
      }, { variant: 'danger' }));

    return h('div', { class: `media-group-row${active ? ' is-active' : ''}` }, selectBtn, actions);
  });

  const sidebar = h('aside', { class: 'card media-sidebar', 'aria-label': '媒体分组' },
    h('div', { class: 'media-sidebar-head' },
      h('h2', { class: 'media-sidebar-title' }, '分组'),
      button('新建分组', {
        icon: 'plus',
        variant: 'secondary',
        size: 'sm',
        onClick: () => openGroupForm(),
      })),
    h('div', { class: 'media-group-list' }, groupRows));

  const main = h('div', { class: 'media-main' });
  root.append(h('div', { class: 'media-layout' }, sidebar, main));

  const fileInput = h('input', {
    type: 'file',
    accept: ACCEPTED_MEDIA,
    hidden: true,
    'aria-hidden': 'true',
    tabindex: '-1',
  });
  const uploadRules = mediaLimitBytes() === 10 * 1024 * 1024
    ? '支持 JPG / PNG / GIF / WebP / AVIF 图片，单文件最大 10MB；图片会自动转为多尺寸 WebP'
    : '支持 JPG / PNG / GIF / WebP / AVIF 图片，单文件最大 25MB；图片会自动转为多尺寸 WebP';
  const uploadBtn = button('上传文件', {
    variant: 'primary',
    icon: 'upload',
    title: `上传到「${selectedGroupName}」 · ${uploadRules}`,
    onClick: () => fileInput.click(),
  });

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
    location.hash = mediaHash({ q: searchInput.value.trim(), group: groupValue });
  });

  const toolbar = h('div', { class: 'toolbar card' },
    h('div', { class: 'toolbar-filters' }, form,
      h('span', { class: 'toolbar-count' }, meta.total
        ? `${selectedGroupName} · 共 ${formatNumber(meta.total)} 个文件`
        : selectedGroupName)),
    h('div', { class: 'toolbar-actions' }, uploadBtn));

  async function uploadFile(file) {
    if (!file) return;
    if (file.size > mediaLimitBytes()) {
      toast(mediaLimitBytes() === 10 * 1024 * 1024 ? '文件不能超过 10MB' : '文件不能超过 25MB', 'error');
      return;
    }
    setButtonBusy(uploadBtn, true, '上传中…');
    const data = new FormData();
    data.append('file', file, file.name);
    if (groupId) data.append('group_id', String(groupId));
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

  const dropOverlay = h('div', { class: 'media-drop-overlay', 'aria-hidden': 'true' },
    h('span', { class: 'media-drop-icon' }, svgIcon('upload')),
    h('strong', {}, `松开上传到「${selectedGroupName}」`),
    h('span', { class: 'muted small' }, uploadRules));
  let dragDepth = 0;
  function hasDraggedFiles(event) {
    const types = event.dataTransfer ? event.dataTransfer.types : null;
    return Boolean(types && Array.from(types).includes('Files'));
  }
  function setDragging(active) {
    root.classList.toggle('is-dragover', active);
    if (active) {
      if (!dropOverlay.isConnected) document.body.append(dropOverlay);
    } else {
      dropOverlay.remove();
    }
  }
  root.addEventListener('dragenter', (event) => {
    if (!hasDraggedFiles(event)) return;
    event.preventDefault();
    dragDepth += 1;
    setDragging(true);
  });
  root.addEventListener('dragover', (event) => {
    if (!hasDraggedFiles(event)) return;
    event.preventDefault();
    if (event.dataTransfer) event.dataTransfer.dropEffect = 'copy';
  });
  root.addEventListener('dragleave', () => {
    if (!dragDepth) return;
    dragDepth = Math.max(0, dragDepth - 1);
    if (!dragDepth) setDragging(false);
  });
  root.addEventListener('drop', (event) => {
    if (!hasDraggedFiles(event)) return;
    event.preventDefault();
    dragDepth = 0;
    setDragging(false);
    const [file] = event.dataTransfer ? event.dataTransfer.files : [];
    uploadFile(file);
  });

  const selectAll = h('input', {
    type: 'checkbox',
    class: 'media-select-all',
    'aria-label': '全选当前页图片',
  });
  const selectionCount = h('span', { class: 'media-selection-count' }, '已选 0 张');
  const targets = groups.filter((group) => !selectedGroup || group.id !== selectedGroup.id);
  const targetSelect = h('select', {
    class: 'input input-sm media-move-target',
    'aria-label': '目标分组',
    title: '目标分组',
  },
  h('option', { value: '' }, targets.length ? '选择目标分组' : '暂无其他分组'),
  targets.map((group) => option(String(group.id), group.is_default ? `${group.name}（默认）` : group.name)));
  targetSelect.disabled = !targets.length;
  const moveBtn = button('移动到', {
    variant: 'primary',
    size: 'sm',
    icon: 'swap',
    onClick: () => moveSelected(),
  });
  const cancelBtn = button('取消选择', {
    variant: 'ghost',
    size: 'sm',
    onClick: () => {
      selectedIds.clear();
      syncSelection();
    },
  });
  cancelBtn.hidden = true;
  const selectionBar = h('div', { class: 'card media-selection-bar' },
    h('label', { class: 'media-select-all-wrap' }, selectAll, h('span', {}, '全选')),
    selectionCount,
    h('div', { class: 'media-move-controls' }, targetSelect, moveBtn, cancelBtn));

  const checkboxes = new Map();
  const cards = new Map();

  function syncSelection() {
    for (const item of items) {
      const selected = selectedIds.has(item.id);
      const checkbox = checkboxes.get(item.id);
      if (checkbox) checkbox.checked = selected;
      const card = cards.get(item.id);
      if (card) card.classList.toggle('is-selected', selected);
    }
    const total = items.length;
    const chosen = selectedIds.size;
    selectAll.checked = total > 0 && chosen === total;
    selectAll.indeterminate = chosen > 0 && chosen < total;
    selectionCount.textContent = `已选 ${formatNumber(chosen)} 张`;
    cancelBtn.hidden = chosen === 0;
    moveBtn.disabled = moving || chosen === 0 || !targets.length;
    if (chosen === 0) targetSelect.value = '';
  }

  selectAll.addEventListener('change', () => {
    if (selectAll.checked) items.forEach((item) => selectedIds.add(item.id));
    else selectedIds.clear();
    syncSelection();
  });

  async function moveSelected() {
    if (moving) return;
    const ids = Array.from(selectedIds);
    if (!ids.length) {
      toast('请先选择要移动的图片', 'error');
      return;
    }
    const targetGroupId = parseInt(targetSelect.value, 10) || 0;
    if (!targetGroupId) {
      toast('请选择目标分组', 'error');
      targetSelect.focus();
      return;
    }
    moving = true;
    setButtonBusy(moveBtn, true, '移动中…');
    try {
      const moveRes = await api('/api/admin/media/move', {
        method: 'POST',
        body: { ids, group_id: targetGroupId },
      });
      const data = moveRes.data || {};
      const moved = Number(data.moved) || 0;
      const skipped = Number(data.skipped) || 0;
      toast(skipped ? `已移动 ${moved} 张图片，跳过 ${skipped} 张` : `已移动 ${moved} 张图片`, 'success');
      selectedIds.clear();
      ctx.reload();
    } catch (err) {
      moving = false;
      setButtonBusy(moveBtn, false);
      syncSelection();
      toast(err.message, 'error');
    }
  }

  main.append(toolbar, fileInput);

  if (!items.length) {
    const inCustomGroup = Boolean(selectedGroup && !selectedGroup.is_default);
    main.append(emptyState({
      icon: 'image',
      title: q ? '没有找到匹配的文件' : (inCustomGroup ? '该分组还没有图片' : '还没有上传媒体'),
      description: q
        ? '换一个关键词试试。'
        : (inCustomGroup ? '上传图片到当前分组，或从其他分组选择图片移动到这里。' : '上传图片后，可以在文章、页面和瞬间中引用它们。'),
      action: q ? button('清除搜索', { onClick: () => { location.hash = mediaHash({ group: groupValue }); } }) : null,
    }));
    return root;
  }

  main.append(selectionBar);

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

  function editMediaAlt(item) {
    const altInput = h('textarea', {
      class: 'input',
      rows: 3,
      maxlength: '200',
      placeholder: '描述图片内容，供屏幕阅读器与搜索引擎使用',
    }, item.alt || '');
    const altField = field('替代文本（ALT）', altInput, {
      hint: '最多 200 个字符；留空表示装饰性图片。',
    });
    return formModal({
      title: '编辑替代文本',
      content: h('div', { class: 'form-stack' },
        altField,
        h('p', { class: 'muted small media-alt-file' }, item.filename || item.path || '')),
      submitLabel: '保存',
      onSubmit: async () => {
        const alt = altInput.value.trim();
        if (Array.from(alt).length > 200) {
          setFieldError(altField, '替代文本不能超过 200 个字符。');
          altInput.focus();
          throw new Error('替代文本不能超过 200 个字符。');
        }
        try {
          await api(`/api/admin/media/${encodeURIComponent(item.id)}/alt`, {
            method: 'PATCH',
            body: { alt },
          });
          toast('替代文本已更新', 'success');
        } catch (err) {
          toast(err.message, 'error');
          throw err;
        }
        ctx.reload();
      },
    });
  }

  const imageItems = [];
  const imageIndexes = new Map();
  items.forEach((item) => {
    if (!/^image\//i.test(item.mime || '')) return;
    const src = safeHref(item.path);
    if (!src) return;
    imageIndexes.set(item.id, imageItems.length);
    imageItems.push({ src, alt: item.alt || item.filename || '' });
  });

  const grid = h('div', { class: 'media-grid' }, items.map((item) => {
    const image = /^image\//i.test(item.mime || '');
    const href = safeHref(item.path);
    const variants = Array.isArray(item.variants) ? item.variants : [];
    const srcset = variants.map((variant) => `${variant.path} ${variant.width}w`).join(', ');
    const preview = image
      ? h('a', { class: 'media-thumb', href, title: '查看大图' },
        h('img', {
          src: item.thumbnail || item.path,
          srcset: srcset || null,
          sizes: '(max-width: 720px) 50vw, 240px',
          alt: item.alt || item.filename || '',
          loading: 'lazy',
          decoding: 'async',
        }))
      : h('a', { class: 'media-thumb media-thumb-file', href, target: '_blank', rel: 'noopener noreferrer', title: '打开文件' },
        svgIcon('file'),
        h('span', { class: 'media-ext' }, (item.filename || '').split('.').pop().toUpperCase() || 'FILE'));

    if (image) {
      preview.addEventListener('click', (event) => {
        if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
        event.preventDefault();
        const index = imageIndexes.get(item.id);
        openMediaLightbox(imageItems, index === undefined ? 0 : index);
      });
    }

    const checkbox = h('input', {
      type: 'checkbox',
      class: 'media-check',
      'aria-label': `选择 ${item.filename || item.path}`,
      onChange: () => {
        if (checkbox.checked) selectedIds.add(item.id);
        else selectedIds.delete(item.id);
        syncSelection();
      },
    });
    checkboxes.set(item.id, checkbox);

    const copyBtn = button('', {
      size: 'sm',
      icon: 'copy',
      title: '复制路径',
      ariaLabel: '复制路径',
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

    const card = h('article', { class: 'media-card card' },
      h('div', { class: 'media-preview-wrap' },
        preview,
        h('label', { class: 'media-select-box', title: '选择图片' }, checkbox)),
      h('div', { class: 'media-card-body' },
        h('div', { class: 'media-name', title: item.filename || item.path }, item.filename || item.path),
        h('div', { class: 'media-meta' },
          h('span', {}, formatBytes(item.size)),
          item.width && item.height ? h('span', {}, `${item.width} × ${item.height}`) : null,
          variants.length ? h('span', {}, `${variants.length} 个 WebP 尺寸`) : null,
          h('span', {}, formatDate(item.created_at))),
        h('p', { class: 'media-alt-line muted small', title: item.alt || '' },
          item.alt ? `ALT：${item.alt}` : 'ALT：未设置')),
      h('div', { class: 'media-card-actions' },
        h('code', { class: 'media-path', title: item.path }, item.path),
        h('div', { class: 'media-buttons' },
          button('ALT', {
            size: 'sm', icon: 'edit', variant: 'secondary',
            title: '编辑替代文本', ariaLabel: '编辑替代文本',
            onClick: () => editMediaAlt(item),
          }),
          copyBtn, deleteBtn)));
    cards.set(item.id, card);
    return card;
  }));

  main.append(grid);
  syncSelection();

  const pager = pagination(meta, (nextPage) => {
    location.hash = mediaHash({ page: nextPage, q, group: groupValue });
  });
  if (pager) main.append(pager);
  return root;
}


/* ------------------------------------------------------------------ */
/* Update panel                                                        */
/* ------------------------------------------------------------------ */

function releaseDateTime(value) {
  if (!value) return '';
  const ms = Date.parse(value);
  return Number.isNaN(ms) ? '' : formatDateTime(Math.floor(ms / 1000));
}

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
  const channelLabels = {
    release: '正式版',
    prerelease: '预发布版',
    development: '开发版',
  };
  const channel = channelLabels[state.channel] || '';
  const released = releaseDateTime(state.released_at);
  const release = safeHref(state.release_url);
  const card = h('div', { class: 'update-state' },
    h('div', { class: 'update-versions' },
      h('div', { class: 'update-version' },
        h('span', { class: 'muted small' }, '当前运行版本'),
        h('strong', { class: 'mono' }, current || '未知'),
        channel ? h('span', { class: 'badge badge-muted' }, channel) : null),
      h('span', { class: 'update-arrow', 'aria-hidden': 'true' }, '→'),
      h('div', { class: 'update-version' },
        h('span', { class: 'muted small' }, 'GitHub 最新正式版'),
        h('strong', { class: 'mono' }, latest || '暂无正式版'),
        released ? h('span', { class: 'muted small' }, `发布于 ${released}`) : null)),
    state.checked_at ? h('p', { class: 'muted small' }, `上次检查：${formatRelative(state.checked_at)}`) : null);

  if (state.has_update) {
    card.prepend(h('div', { class: 'update-banner' },
      h('span', { class: 'update-banner-icon' }, svgIcon('spark')),
      h('div', {},
        h('strong', {}, `发现新版本 ${latest}`),
        released ? h('p', { class: 'muted small' }, `发布时间：${released}`) : null,
        h('p', {}, '建议先阅读发布说明并备份数据，再进行升级。'),
        release ? h('a', {
          class: 'btn btn-primary btn-sm',
          href: release,
          target: '_blank',
          rel: 'noopener noreferrer',
        }, h('span', {}, '查看 GitHub Release'), svgIcon('external')) : null)));
  } else if (!state.error) {
    if (state.relation === 'no_release') {
      card.append(h('div', { class: 'notice' }, svgIcon('info'),
        h('span', {}, 'GitHub 尚未发布正式 Release，暂时没有可比较的版本。')));
    } else if (state.relation === 'ahead') {
      card.append(h('div', { class: 'notice' }, svgIcon('info'),
        h('span', {}, '当前运行版本高于 GitHub 最新正式版。')));
    } else if (state.relation === 'development') {
      card.append(h('div', { class: 'notice' }, svgIcon('info'),
        h('span', {}, '当前运行的是开发版，核心版本与最新正式版一致，当前已经是最新版本。')));
    } else if (latest) {
      card.append(h('div', { class: 'notice notice-success' }, svgIcon('check-circle'),
        h('span', {}, '当前已经是最新版本。')));
    }
  }
  if (!state.error && (state.release_notes_html || state.release_notes)) {
    const markdown = state.release_notes_html
      ? h('div', { class: 'release-markdown', html: state.release_notes_html })
      : null;
    const details = h('details', { class: 'release-notes' },
      h('summary', {}, '更新说明'),
      markdown || h('pre', {}, state.release_notes));
    if (markdown) {
      // Math/diagrams are laid out lazily when the collapsible notes open.
      details.addEventListener('toggle', () => {
        if (details.open && window.MoteMarkdown) window.MoteMarkdown.enhance(markdown);
      });
    }
    card.append(details);
  }
  if (!state.has_update && release) {
    card.append(h('div', { class: 'form-actions' },
      h('a', {
        class: 'btn btn-secondary btn-sm',
        href: release,
        target: '_blank',
        rel: 'noopener noreferrer',
      }, h('span', {}, '查看 GitHub Release'), svgIcon('external'))));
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
    className: 'card-span-2',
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
      state = data.state || {};
      state.release_notes_html = data.release_notes_html || '';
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
      state = data.state || {};
      state.release_notes_html = data.release_notes_html || '';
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

function buildBackupRestoreCard(system) {
  function pendingLabel(pending) {
    if (!pending || !pending.created_at) return '';
    const ms = new Date(pending.created_at).getTime();
    const seconds = Number.isFinite(ms) ? Math.floor(ms / 1000) : Number(pending.created_at) || 0;
    return formatDateTime(seconds);
  }

  const pendingNotice = h('div', {
    class: 'notice notice-warning',
    hidden: !system.restore_pending,
  }, svgIcon('clock'), h('span', {},
    system.restore_pending
      ? `已上传备份（${formatDateTime(system.restore_pending_at)}），重启 Mote 后自动恢复。`
      : ''));

  const updatePendingNotice = (pending) => {
    const stamp = pendingLabel(pending);
    if (!stamp) return;
    system.restore_pending = true;
    pendingNotice.hidden = false;
    pendingNotice.replaceChildren(svgIcon('clock'), h('span', {},
      `已上传备份（${stamp}），重启 Mote 后自动恢复。`));
  };

  function showRestoreReadyModal(label, pending) {
    const systemdCommand = 'systemctl restart mote';
    const dockerCommand = 'docker compose restart';
    const systemdInput = h('input', {
      class: 'input mono',
      type: 'text',
      readonly: true,
      value: systemdCommand,
    });
    const dockerInput = h('input', {
      class: 'input mono',
      type: 'text',
      readonly: true,
      value: dockerCommand,
    });
    const copyButton = (input) => button('复制命令', {
      size: 'sm',
      icon: 'copy',
      onClick: async () => {
        const ok = await copyText(input.value);
        toast(ok ? '命令已复制' : '复制失败，请手动选择', ok ? 'success' : 'error');
      },
    });
    const created = pending && pending.created_at
      ? pendingLabel(pending)
      : '';
    const content = h('div', { class: 'form-stack' },
      h('div', { class: 'notice notice-success' }, svgIcon('check-circle'),
        h('div', {},
          h('p', {}, '备份已通过校验并暂存。重启服务后自动恢复数据库和媒体文件。'),
          label ? h('p', { class: 'muted small' }, `来源：${label}`) : null)),
      h('p', { class: 'muted' },
        '恢复前会保留当前数据到数据目录下的 .pre-restore-* 目录。恢复完成前请勿再次上传备份。'),
      field('systemd / 二进制安装', systemdInput, {
        hint: 'SSH 执行后等待服务重新启动即可。',
        status: copyButton(systemdInput),
      }),
      field('Docker Compose', dockerInput, {
        hint: '在 docker-compose.yml 所在目录执行。',
        status: copyButton(dockerInput),
      }),
      created
        ? h('p', { class: 'muted' }, `备份创建时间：${created}`)
        : null);
    let modal = null;
    modal = openModal({
      title: '重启以完成恢复',
      body: content,
      size: 'lg',
      footer: button('知道了', {
        variant: 'primary',
        onClick: () => { if (modal) modal.close(); },
      }),
    });
  }

  /* ---------------- Download backup ---------------- */
  let downloading = false;
  const backupPassword = h('input', {
    type: 'password',
    class: 'input',
    autocomplete: 'new-password',
    maxlength: '1024',
    placeholder: '留空则导出未加密备份',
  });
  const backupPasswordConfirm = h('input', {
    type: 'password',
    class: 'input',
    autocomplete: 'new-password',
    maxlength: '1024',
    placeholder: '再次输入备份密码',
  });
  const backupPasswordField = field('备份密码（可选）', backupPassword, {
    hint: '留空导出未加密备份；设置密码后导出加密备份，密码只随本次请求提交且无法找回。',
  });
  const backupConfirmField = field('确认备份密码', backupPasswordConfirm, {
    hint: '再次输入相同的密码。',
  });
  const downloadError = h('div', { class: 'form-error', role: 'alert', hidden: true });
  const downloadBtn = button('下载备份', {
    variant: 'primary',
    icon: 'download',
  });

  function showDownloadError(message) {
    downloadError.textContent = message || '';
    downloadError.hidden = !message;
  }

  function backupFilename(response) {
    const disposition = response.headers.get('Content-Disposition') || '';
    const utfMatch = /filename\*=UTF-8''([^;]+)/i.exec(disposition);
    if (utfMatch) {
      try { return decodeURIComponent(utfMatch[1].trim().replace(/^"|"$/g, '')); } catch (err) { /* fall through */ }
    }
    const plainMatch = /filename="?([^";]+)"?/i.exec(disposition);
    if (plainMatch) return plainMatch[1].trim();
    const now = new Date();
    const pad = (n) => String(n).padStart(2, '0');
    return `mote-backup-${now.getFullYear()}${pad(now.getMonth() + 1)}${pad(now.getDate())}-${pad(now.getHours())}${pad(now.getMinutes())}${pad(now.getSeconds())}.zip`;
  }

  async function downloadBackup() {
    if (downloading) return;
    showDownloadError('');
    setFieldError(backupConfirmField, '');
    const password = backupPassword.value;
    const confirm = backupPasswordConfirm.value;
    if (password !== confirm) {
      const message = '两次输入的备份密码不一致。';
      setFieldError(backupConfirmField, message);
      showDownloadError(message);
      backupPasswordConfirm.focus();
      return;
    }
    downloading = true;
    const encrypted = password.length > 0;
    setButtonBusy(downloadBtn, true, '正在生成备份…');
    try {
      const response = await fetch('/api/admin/backup', {
        method: 'POST',
        credentials: 'same-origin',
        headers: {
          'Content-Type': 'application/json',
          'Accept': 'application/zip, application/json',
        },
        body: JSON.stringify({ password, confirm_password: confirm }),
      });
      if (!response.ok) {
        let message = `下载备份失败（HTTP ${response.status}）`;
        try {
          const payload = await response.json();
          if (payload && payload.error && payload.error.message) message = payload.error.message;
        } catch (err) { /* keep default */ }
        throw new Error(message);
      }
      const blob = await response.blob();
      const filename = backupFilename(response);
      const url = URL.createObjectURL(blob);
      const anchor = h('a', { href: url, download: filename, hidden: true });
      document.body.append(anchor);
      anchor.click();
      anchor.remove();
      window.setTimeout(() => URL.revokeObjectURL(url), 1500);
      backupPassword.value = '';
      backupPasswordConfirm.value = '';
      toast(encrypted ? '加密备份已开始下载' : '备份已开始下载', 'success');
    } catch (err) {
      const message = err && err.message ? err.message : '下载备份失败';
      showDownloadError(message);
      toast(message, 'error');
    } finally {
      downloading = false;
      setButtonBusy(downloadBtn, false);
    }
  }
  downloadBtn.addEventListener('click', downloadBackup);

  /* ---------------- Restore backup ---------------- */
  let restoring = false;
  const resultBox = h('div', { class: 'backup-result', role: 'status', 'aria-live': 'polite', hidden: true });

  function renderResultIdle(message) {
    resultBox.hidden = false;
    resultBox.replaceChildren(h('div', { class: 'notice notice-info' }, svgIcon('info'), h('span', {}, message)));
  }
  function renderResultError(message) {
    resultBox.hidden = false;
    resultBox.replaceChildren(h('div', { class: 'notice notice-danger' }, svgIcon('alert-circle'),
      h('div', {}, h('strong', {}, '恢复失败'), h('p', {}, message || '恢复备份失败，请检查文件或密码后重试。'))));
  }
  function renderResultSuccess(label, pending) {
    resultBox.hidden = false;
    resultBox.replaceChildren(h('div', { class: 'notice notice-success' }, svgIcon('check-circle'),
      h('div', { class: 'backup-result-content' },
        h('strong', {}, '恢复已就绪'),
        h('p', {}, '备份已通过校验并暂存，重启 Mote 后自动恢复数据库和媒体文件。'),
        label ? h('p', { class: 'muted small' }, `来源：${label}`) : null,
        h('div', { class: 'form-actions' },
          button('查看重启步骤', {
            variant: 'primary',
            size: 'sm',
            icon: 'refresh',
            onClick: () => showRestoreReadyModal(label, pending),
          })))));
  }

  const uploadFileInput = h('input', {
    id: 'restore-upload-file',
    type: 'file',
    accept: '.zip,application/zip,application/x-zip-compressed',
    hidden: true,
  });
  const uploadFileName = h('span', { class: 'backup-file-name' }, '选择备份文件');
  const uploadPickHint = h('span', { class: 'backup-pick-hint small', hidden: true }, '更换');
  const uploadPicker = h('label', {
    class: 'backup-file-picker backup-file-drop',
    for: 'restore-upload-file',
    tabindex: '0',
  }, svgIcon('upload'), uploadFileName, uploadPickHint);
  const uploadPassword = h('input', {
    type: 'password',
    class: 'input',
    autocomplete: 'new-password',
    maxlength: '1024',
    placeholder: '未加密时留空',
  });
  const uploadPasswordField = field('备份密码（可选）', uploadPassword, {
    hint: '仅加密备份需要填写；密码只用于本次恢复，不会保存。',
  });
  const uploadError = h('div', { class: 'form-error', role: 'alert', hidden: true });
  const uploadRestoreBtn = button('上传并准备恢复', {
    variant: 'primary',
    icon: 'upload',
    disabled: true,
  });
  let selectedFile = null;

  function setUploadError(message) {
    uploadError.textContent = message || '';
    uploadError.hidden = !message;
  }

  uploadPicker.addEventListener('keydown', (event) => {
    if (event.key !== 'Enter' && event.key !== ' ') return;
    if (restoring) return;
    event.preventDefault();
    uploadFileInput.click();
  });
  uploadFileInput.addEventListener('change', () => {
    setUploadError('');
    const file = uploadFileInput.files && uploadFileInput.files[0];
    if (!file) {
      selectedFile = null;
      uploadFileName.textContent = '选择备份文件';
      uploadPickHint.hidden = true;
      syncRestoreButtons();
      return;
    }
    if (file.size > 8 * 1024 ** 3) {
      selectedFile = null;
      uploadFileInput.value = '';
      uploadFileName.textContent = '选择备份文件';
      uploadPickHint.hidden = true;
      setUploadError('备份文件不能超过 8 GB。');
      syncRestoreButtons();
      return;
    }
    selectedFile = file;
    uploadFileName.textContent = `${file.name}（${formatBytes(file.size)}）`;
    uploadPickHint.hidden = false;
    syncRestoreButtons();
  });

  const localSelect = h('select', { class: 'input' },
    h('option', { value: '' }, '请选择本地备份'));
  const localStatus = h('p', { class: 'muted small backup-local-status' }, '');
  const localRefreshBtn = button('刷新本地备份', {
    size: 'sm',
    icon: 'refresh',
    onClick: () => loadLocalBackups(true),
  });
  const localPassword = h('input', {
    type: 'password',
    class: 'input',
    autocomplete: 'new-password',
    maxlength: '1024',
    placeholder: '未加密时留空',
  });
  const localPasswordField = field('备份密码（可选）', localPassword, {
    hint: '仅加密的本地备份需要填写。',
  });
  const localError = h('div', { class: 'form-error', role: 'alert', hidden: true });
  const localRestoreBtn = button('从本地备份恢复', {
    variant: 'secondary',
    icon: 'refresh',
    disabled: true,
  });
  let localFiles = [];
  let localLoaded = false;
  let localLoading = false;

  function setLocalError(message) {
    localError.textContent = message || '';
    localError.hidden = !message;
  }

  async function loadLocalBackups(force = false) {
    if (localLoading || (localLoaded && !force)) return;
    localLoading = true;
    setLocalError('');
    localStatus.textContent = '正在读取本地备份列表…';
    localRefreshBtn.disabled = true;
    try {
      const res = await api('/api/admin/auto-backup');
      localFiles = res && res.data && Array.isArray(res.data.files) ? res.data.files : [];
      localSelect.replaceChildren(h('option', { value: '' },
        localFiles.length ? '请选择本地备份' : '没有可用的本地备份'));
      for (const file of localFiles) {
        localSelect.append(h('option', { value: file.name },
          `${file.name} · ${formatBytes(file.size)} · ${formatDateTime(file.created_at)}`));
      }
      localLoaded = true;
      localStatus.textContent = localFiles.length
        ? `找到 ${localFiles.length} 个本地备份文件。`
        : '还没有本地自动备份，可在下方「自动备份」中查看计划任务状态。';
      syncRestoreButtons();
    } catch (err) {
      localStatus.textContent = '';
      setLocalError((err && err.message) || '读取本地备份列表失败');
    } finally {
      localLoading = false;
      localRefreshBtn.disabled = restoring;
    }
  }
  localSelect.addEventListener('change', () => {
    setLocalError('');
    syncRestoreButtons();
  });

  const urlInput = textInput('', {
    placeholder: 'https://example.com/mote-backup.zip',
    autocomplete: 'off',
    spellcheck: 'false',
  });
  const urlField = field('远程备份 URL', urlInput, {
    hint: '仅支持公网 HTTPS 地址；服务器会下载并校验，文件上限 8 GB。',
  });
  const urlPassword = h('input', {
    type: 'password',
    class: 'input',
    autocomplete: 'new-password',
    maxlength: '1024',
    placeholder: '未加密时留空',
  });
  const urlPasswordField = field('备份密码（可选）', urlPassword, {
    hint: '仅加密备份需要填写。',
  });
  const urlError = h('div', { class: 'form-error', role: 'alert', hidden: true });
  const urlRestoreBtn = button('从远程 URL 恢复', {
    variant: 'secondary',
    icon: 'download',
  });

  function setUrlError(message) {
    urlError.textContent = message || '';
    urlError.hidden = !message;
  }
  urlInput.addEventListener('input', () => setUrlError(''));

  const uploadPanel = h('div', { class: 'form-stack backup-source-panel' },
    uploadPicker,
    uploadFileInput,
    uploadPasswordField,
    uploadError,
    h('div', { class: 'form-actions' }, uploadRestoreBtn));

  const localPanel = h('div', { class: 'form-stack backup-source-panel', hidden: true },
    h('div', { class: 'backup-local-row' }, localSelect, localRefreshBtn),
    localStatus,
    localPasswordField,
    localError,
    h('div', { class: 'form-actions' }, localRestoreBtn));

  const urlPanel = h('div', { class: 'form-stack backup-source-panel', hidden: true },
    urlField,
    urlPasswordField,
    urlError,
    h('div', { class: 'form-actions' }, urlRestoreBtn));

  const restoreButtons = new Map();
  const restorePanels = new Map();
  const restoreSwitch = h('div', { class: 'segmented', role: 'tablist', 'aria-label': '恢复来源' });
  const restoreSources = [
    ['upload', '上传备份文件', uploadPanel],
    ['local', '本地自动备份', localPanel],
    ['url', '远程 URL', urlPanel],
  ];
  function switchRestoreSource(key) {
    for (const [k, btn] of restoreButtons) {
      const active = k === key;
      btn.classList.toggle('is-active', active);
      btn.setAttribute('aria-selected', active ? 'true' : 'false');
    }
    for (const [k, panel] of restorePanels) panel.hidden = k !== key;
    if (key === 'local' && !localLoaded && !localLoading) loadLocalBackups(false);
  }
  for (const [key, label, panel] of restoreSources) {
    const btn = h('button', {
      type: 'button',
      class: 'segmented-item',
      role: 'tab',
      'aria-selected': key === 'upload' ? 'true' : 'false',
      onClick: () => switchRestoreSource(key),
    }, label);
    restoreButtons.set(key, btn);
    restorePanels.set(key, panel);
    restoreSwitch.append(btn);
  }

  const restoreControls = [
    uploadPicker, uploadFileInput, uploadPassword,
    localSelect, localPassword, localRefreshBtn,
    urlInput, urlPassword,
  ];

  function syncRestoreButtons() {
    for (const control of restoreControls) {
      if ('disabled' in control) control.disabled = restoring;
    }
    uploadPicker.setAttribute('aria-disabled', restoring ? 'true' : 'false');
    uploadPicker.tabIndex = restoring ? -1 : 0;
    localRefreshBtn.disabled = restoring || localLoading;
    uploadRestoreBtn.disabled = restoring || !selectedFile;
    localRestoreBtn.disabled = restoring || !localSelect.value;
    urlRestoreBtn.disabled = restoring;
    restoreSwitch.querySelectorAll('button').forEach((btn) => { btn.disabled = restoring; });
  }

  function resetRestorePasswords() {
    uploadPassword.value = '';
    localPassword.value = '';
    urlPassword.value = '';
  }

  function validHttpsURL(raw) {
    try {
      const parsed = new URL(raw);
      return parsed.protocol === 'https:' && Boolean(parsed.hostname);
    } catch (err) {
      return false;
    }
  }

  async function runRestore({ label, confirmMessage, progressMessage, request }) {
    if (restoring) return;
    const ok = await confirmDialog({
      title: '确认恢复备份？',
      message: confirmMessage,
      confirmText: '开始恢复',
      danger: true,
    });
    if (!ok) return;
    restoring = true;
    syncRestoreButtons();
    renderResultIdle(progressMessage);
    try {
      const result = await request();
      const data = result && result.data ? result.data : {};
      const pending = data.pending || null;
      updatePendingNotice(pending);
      resetRestorePasswords();
      renderResultSuccess(label, pending);
      toast('备份已上传，重启服务后生效', 'success');
      showRestoreReadyModal(label, pending);
    } catch (err) {
      const message = (err && err.message) || '恢复备份失败，请稍后重试';
      renderResultError(message);
      toast(message, 'error');
    } finally {
      restoring = false;
      syncRestoreButtons();
    }
  }

  uploadRestoreBtn.addEventListener('click', async () => {
    setUploadError('');
    const file = selectedFile;
    if (!file) {
      setUploadError('请先选择备份文件。');
      return;
    }
    const password = uploadPassword.value;
    await runRestore({
      label: file.name,
      confirmMessage: '将上传所选备份文件并覆盖当前数据库和媒体文件（当前数据会保留在数据目录下的 .pre-restore-* 目录）。重启 Mote 后生效。',
      progressMessage: '正在上传备份并校验，请勿关闭页面…',
      request: () => {
        const form = new FormData();
        form.append('file', file);
        if (password) form.append('password', password);
        return api('/api/admin/restore', { method: 'POST', body: form });
      },
    });
  });

  localRestoreBtn.addEventListener('click', async () => {
    setLocalError('');
    const name = localSelect.value;
    if (!name) {
      setLocalError('请先选择本地备份。');
      return;
    }
    const password = localPassword.value;
    await runRestore({
      label: name,
      confirmMessage: '将使用所选本地备份覆盖当前数据库和媒体文件（当前数据会保留在数据目录下的 .pre-restore-* 目录）。重启 Mote 后生效。',
      progressMessage: '正在读取本地备份并校验…',
      request: () => {
        const body = { name };
        if (password) body.password = password;
        return api('/api/admin/restore/local', { method: 'POST', body });
      },
    });
  });

  urlRestoreBtn.addEventListener('click', async () => {
    setUrlError('');
    const raw = urlInput.value.trim();
    if (!raw) {
      setUrlError('请输入远程备份 URL。');
      urlInput.focus();
      return;
    }
    if (!validHttpsURL(raw)) {
      setUrlError('远程备份 URL 必须是有效的 HTTPS 地址（以 https:// 开头）。');
      setFieldError(urlField, '仅支持公网 HTTPS 地址。');
      urlInput.focus();
      return;
    }
    setFieldError(urlField, '');
    const password = urlPassword.value;
    await runRestore({
      label: raw,
      confirmMessage: '服务器将从填写的远程 URL 下载备份，并覆盖当前数据库和媒体文件（当前数据会保留在数据目录下的 .pre-restore-* 目录）。重启 Mote 后生效。',
      progressMessage: '服务器正在下载远程备份并校验，可能需要较长时间，请勿关闭页面…',
      request: () => {
        const body = { url: raw };
        if (password) body.password = password;
        return api('/api/admin/restore/url', { method: 'POST', body });
      },
    });
  });

  syncRestoreButtons();

  const card = sectionCard('备份与恢复', {
    description: '导出数据库与媒体文件，或从备份压缩包恢复。',
    className: 'card-span-2',
    body: h('div', { class: 'form-stack backup-card' },
      pendingNotice,
      h('section', { class: 'backup-section' },
        h('h3', { class: 'form-section-title' }, '下载备份'),
        h('p', { class: 'muted backup-note' },
          '包含数据库和 uploads 媒体文件，不包含配置文件、主题目录和可执行文件。'),
        h('div', { class: 'form-grid' }, backupPasswordField, backupConfirmField),
        downloadError,
        h('div', { class: 'form-actions' }, downloadBtn)),
      h('section', { class: 'backup-section' },
        h('h3', { class: 'form-section-title' }, '恢复备份'),
        h('div', { class: 'notice notice-warning' }, svgIcon('info'),
          h('span', {}, '恢复会覆盖当前数据库和媒体文件，重启 Mote 后生效；当前数据会先保留在数据目录下的 .pre-restore-*。压缩包上限 8 GB。')),
        restoreSwitch,
        h('div', { class: 'backup-source-panels' }, uploadPanel, localPanel, urlPanel),
        resultBox)),
  });
  return card;
}

export async function settingsPage({ ctx, query }) {
  const demo = demoExperience();
  const res = await api('/api/admin/settings');
  const data = res.data || {};
  const site = data.site || {};
  const system = data.system || {};

  const titleInput = textInput(site.title || '', { maxlength: '80', required: true });
  const descInput = h('textarea', { class: 'input', rows: 3, maxlength: '500' }, site.description || '');
  const logoInput = textInput(site.logo || '', { placeholder: 'https://example.com/logo.png 或 /media/logo.png' });
  const logoField = field('Logo URL', logoInput, { hint: '必须是以 http(s) 开头的地址或站内 / 路径（媒体库路径如 /media/logo.png）；留空则使用站点名首字符。' });
  const faviconInput = textInput(site.favicon || '', { placeholder: '留空使用默认图标，或 /media/icon.webp' });
  const faviconField = field('Favicon URL', faviconInput, { hint: '方形图片地址（支持 JPG/PNG/GIF/WebP，会自动生成 PNG/ICO）；支持媒体库图片地址（如 /media/icon.webp）；留空使用默认图标。' });
  const languageSelect = h('select', { class: 'input' },
    option('zh-CN', '简体中文', (site.language || 'zh-CN') === 'zh-CN'),
    option('en', 'English', site.language === 'en'));
  const privateField = checkboxField('全站私有', Boolean(site.private), {
    hint: '开启后公开站点只显示私有提示页，适合尚未公开的实例。',
  });
  const siteURLInput = textInput(site.site_url || '', {
    type: 'url',
    placeholder: 'https://www.example.com',
    spellcheck: 'false',
    autocomplete: 'url',
  });
  const siteURLField = field('站点域名', siteURLInput, {
    hint: '用于 canonical、RSS、分享链接和 WebAuthn；只填写协议、域名与端口，不要包含路径。',
  });
  const analyticsInput = h('textarea', {
    class: 'input',
    rows: 4,
    placeholder: '粘贴统计代码（会注入到公开站点页面底部）',
    spellcheck: 'false',
  }, site.analytics || '');
  const corsInput = textInput(site.cors_origins || '', { placeholder: 'https://a.com, https://b.com' });
  const commentsEnabled = checkboxField('启用文章评论', Boolean(site.comments_enabled), {
    hint: '关闭后访客无法提交新评论。',
  });
  const momentsCommentsEnabled = checkboxField('启用瞬间评论', Boolean(site.moments_comments_enabled), {
    hint: '独立于「启用文章评论」。关闭后瞬间下方不显示评论按钮，访客无法提交瞬间评论。',
  });
  const newsletterFormEnabled = checkboxField('启用页脚邮件订阅表单', Boolean(site.newsletter_form_enabled), {
    hint: '在公开站点页脚显示邮件订阅表单（double opt-in）。需先配置 SMTP 与站点域名；默认关闭。外部主题也可直接调用公开订阅 API。',
  });
  const commentsModeration = checkboxField('新评论需要审核', Boolean(site.comments_moderation), {
    hint: '开启后新评论默认为待审核状态。',
  });
  const captchaEnabled = checkboxField('启用评论验证码', Boolean(site.comments_captcha), {
    hint: '开启后访客提交评论前需要完成验证。',
  });
  const captchaType = h('select', { class: 'input' },
    option('math', '算术题（推荐）', (site.comments_captcha_type || 'math') === 'math'),
    option('numeric', '数字验证码', site.comments_captcha_type === 'numeric'),
    option('alphanumeric', '字母数字验证码', site.comments_captcha_type === 'alphanumeric'),
    option('turnstile', 'Cloudflare Turnstile', site.comments_captcha_type === 'turnstile'));
  const turnstileSiteKeyInput = textInput(site.turnstile_site_key || '', {
    placeholder: '0x4AAAAAAA...',
    spellcheck: 'false',
    autocomplete: 'off',
  });
  const turnstileSecretKeyInput = h('input', {
    class: 'input', type: 'password', autocomplete: 'new-password',
    spellcheck: 'false', placeholder: 'Cloudflare Turnstile Secret Key',
    value: site.turnstile_secret_key || '',
  });
  const turnstileSiteKeyField = field('Turnstile Site Key', turnstileSiteKeyInput, {
    hint: '在 Cloudflare 控制台 → Turnstile 添加站点后获取。',
  });
  const turnstileSecretKeyField = field('Turnstile Secret Key', turnstileSecretKeyInput, {
    hint: '仅保存在服务端，用于向 Cloudflare 校验访客令牌，不会发送到公开页面。',
  });
  const turnstileKeys = h('div', { class: 'form-grid turnstile-keys', hidden: true },
    turnstileSiteKeyField, turnstileSecretKeyField);
  const refreshCaptchaFields = () => {
    turnstileKeys.hidden = !(captchaEnabled.control.checked && captchaType.value === 'turnstile');
  };
  captchaEnabled.control.addEventListener('change', refreshCaptchaFields);
  captchaType.addEventListener('change', refreshCaptchaFields);
  refreshCaptchaFields();
  const ownerNicknameInput = textInput(site.owner_nickname || '站长', {
    maxlength: '40',
    placeholder: '站长',
  });
  const blockedNicknamesInput = h('textarea', {
    class: 'input',
    rows: 4,
    spellcheck: 'false',
    placeholder: 'admin\nwebmaster\n管理员',
  }, site.blocked_nicknames || '');
  const intSetting = (value, fallback) => {
    const raw = String(value ?? '').trim();
    return /^\d+$/.test(raw) ? Number(raw) : fallback;
  };
  const readIntegerInput = (input) => {
    const raw = String(input.value ?? '').trim();
    return /^\d+$/.test(raw) ? Number(raw) : NaN;
  };
  const commentMinSecondsInput = h('input', {
    class: 'input', type: 'number', min: '0', max: '60', step: '1', inputmode: 'numeric',
    value: String(intSetting(site.comment_min_seconds, 2)),
  });
  const commentRateLimitInput = h('input', {
    class: 'input', type: 'number', min: '1', max: '600', step: '1', inputmode: 'numeric',
    value: String(intSetting(site.comment_rate_limit, 20)),
  });
  const commentRateBurstInput = h('input', {
    class: 'input', type: 'number', min: '1', max: '100', step: '1', inputmode: 'numeric',
    value: String(intSetting(site.comment_rate_burst, 5)),
  });
  const commentMaxLinksInput = h('input', {
    class: 'input', type: 'number', min: '0', max: '20', step: '1', inputmode: 'numeric',
    value: String(intSetting(site.comment_max_links, 2)),
  });
  const commentKeywordsInput = h('textarea', {
    class: 'input', rows: 4, spellcheck: 'false',
    placeholder: '每行一个关键词；正则请以 re: 开头，例如：\nre:https?://spam\\.example',
  }, site.comment_keywords || '');
  const linkCheckEnabled = checkboxField('启用定时链接检查', site.link_check_enabled !== false, {
    hint: '定时扫描公开文章与页面中的站内链接；默认开启。',
  });
  const linkCheckExternal = checkboxField('检查外部链接', Boolean(site.link_check_external), {
    hint: '开启后会检测 http(s) 外链（最多 80 个）；默认关闭，避免对第三方站点产生额外请求。',
  });
  const linkCheckIntervalInput = h('input', {
    class: 'input', type: 'number', min: '1', max: '168', step: '1', inputmode: 'numeric',
    value: String(intSetting(site.link_check_interval_hours, 24)),
  });
  const slugStrategy = h('select', { class: 'input' },
    option('title', '标题别名（默认）', (site.slug_strategy || 'title') === 'title'),
    option('date', '日期 + 标题', site.slug_strategy === 'date'),
    option('random', '随机短码', site.slug_strategy === 'random'));
  const blockedIPsInput = h('textarea', {
    class: 'input', rows: 4, spellcheck: 'false',
    placeholder: '每行一个 IP，例如：\n203.0.113.7\n198.51.100.0/24',
  }, site.blocked_ips || '');
  const timezone = timezoneField(site.timezone);
  const retentionRaw = site.recycle_retention_days;
  const retentionValue = Number.isInteger(Number(retentionRaw)) && retentionRaw !== '' && retentionRaw !== null && retentionRaw !== undefined
    ? Number(retentionRaw)
    : 30;
  const recycleRetentionInput = h('input', {
    class: 'input',
    type: 'number',
    min: '0',
    max: '3650',
    step: '1',
    inputmode: 'numeric',
    value: String(retentionValue),
  });
  const recycleRetentionField = field('回收站保留天数', recycleRetentionInput, {
    hint: '已删除内容在回收站中保留的天数；0 表示不自动清理。默认 30 天，最长 3650 天。',
  });

  /* Site-level fields that used to live in the theme settings screen.
     They remain backend-owned because every theme reads them. */
  const footerInput = h('textarea', {
    class: 'input', rows: 2, maxlength: '500',
    placeholder: '显示在公开站点页脚的文案',
  }, site.footer || '');
  const copyrightInput = textInput(site.copyright || '', {
    maxlength: '200', placeholder: '© 2026 站点名称',
  });
  const icpInput = textInput(site.icp || '', {
    maxlength: '100', placeholder: '备案号（可选）',
  });
  const postsPerPageInput = h('input', {
    class: 'input', type: 'number', min: '1', max: '50', step: '1', inputmode: 'numeric',
    value: String(intSetting(site.posts_per_page, 10)),
  });
  const archivePerPageInput = h('input', {
    class: 'input', type: 'number', min: '1', max: '100', step: '1', inputmode: 'numeric',
    value: String(intSetting(site.archive_per_page, 30)),
  });
  const categoryPerPageInput = h('input', {
    class: 'input', type: 'number', min: '1', max: '100', step: '1', inputmode: 'numeric',
    value: String(intSetting(site.category_per_page, 10)),
  });
  const tagPerPageInput = h('input', {
    class: 'input', type: 'number', min: '1', max: '100', step: '1', inputmode: 'numeric',
    value: String(intSetting(site.tag_per_page, 10)),
  });
  const defaultCover = checkboxField('列表默认显示封面', Boolean(site.default_cover), {
    hint: '文章未设置封面时，列表使用默认封面占位。',
  });

  /* SEO and indexing. Empty values fall back to the site title/description so
     an existing instance keeps working without configuring anything. */
  const seo = site.seo || {};
  const seoTitleInput = textInput(seo.default_title || '', {
    maxlength: '120',
    placeholder: site.title || '留空则使用站点标题',
  });
  const seoDescInput = h('textarea', {
    class: 'input', rows: 2, maxlength: '300',
    placeholder: '留空则使用站点描述',
  }, seo.default_description || '');
  const seoShareInput = textInput(seo.share_image || '', {
    placeholder: 'https://example.com/share.jpg 或 /share.jpg',
  });
  const seoCanonicalInput = textInput(seo.canonical_url || '', {
    placeholder: 'https://blog.example.com',
  });
  const seoGoogleInput = textInput(seo.google_verification || '', {
    maxlength: '200',
    placeholder: 'Google Search Console 的 content 值',
    spellcheck: 'false',
    autocomplete: 'off',
  });
  const seoBingInput = textInput(seo.bing_verification || '', {
    maxlength: '200',
    placeholder: 'Bing Webmaster Tools 的 content 值',
    spellcheck: 'false',
    autocomplete: 'off',
  });
  const seoIndexing = checkboxField('允许搜索引擎索引本站', seo.allow_indexing !== false, {
    hint: '关闭后公开页面会输出 noindex，robots.txt 也会禁止抓取。',
  });
  const seoCanonicalField = field('Canonical 域名', seoCanonicalInput, {
    hint: '用于 canonical、sitemap 和分享链接的公开域名；留空时使用站点域名，再退回到当前访问域名。',
  });
  const seoShareField = field('默认分享图', seoShareInput, {
    hint: '文章没有封面时使用；建议 1200×630，可填 http(s) 地址或站内路径。',
  });
  const seoGoogleField = field('Google 站点验证', seoGoogleInput, {
    hint: '填写 Search Console 验证方式中的 meta 标签 content 值；也可改用 DNS TXT 或 HTML 文件验证。',
  });
  const seoBingField = field('Bing 站点验证', seoBingInput, {
    hint: '填写 Bing Webmaster Tools 提供的 meta content 值；也可改用 XML 文件或 DNS 验证。',
  });

  function seoPreviewBase() {
    const canonical = seoCanonicalInput.value.trim().replace(/\/+$/, '');
    if (canonical) return canonical;
    const siteURL = siteURLInput.value.trim().replace(/\/+$/, '');
    if (siteURL) return siteURL;
    return location.origin;
  }
  const seoSitemapCode = h('code', {}, '');
  const seoRobotsCode = h('code', {}, '');
  const seoStateText = h('p', { class: 'seo-state-text' }, '');
  function refreshSeoPreview() {
    const base = seoPreviewBase();
    seoSitemapCode.textContent = base + '/sitemap.xml';
    seoRobotsCode.textContent = base + '/robots.txt';
    const enabled = seoIndexing.control.checked;
    seoStateText.textContent = enabled
      ? '当前允许搜索引擎索引公开页面，robots.txt 会放行文章、页面与静态资源，并屏蔽后台和搜索页。'
      : '当前已关闭索引：公开页面输出 noindex，robots.txt 禁止抓取全部路径。';
    seoStateText.classList.toggle('is-off', !enabled);
  }
  seoCanonicalInput.addEventListener('input', refreshSeoPreview);
  siteURLInput.addEventListener('input', refreshSeoPreview);
  seoIndexing.control.addEventListener('change', refreshSeoPreview);

  /* Probe settings moved to the 检测 board. Keep the loaded values in the
     payload so saving site settings never clears them. */
  const probe = site.probe || {};

  const stats = site.stats || {};
  const umami = stats.umami || {};
  const umamiBase = textInput(umami.base_url || '', {
    type: 'url', placeholder: 'https://umami.example.com', autocomplete: 'off',
  });
  const umamiWebsite = textInput(umami.website_id || '', {
    placeholder: 'Umami 网站 ID', autocomplete: 'off',
  });
  const umamiToken = h('input', {
    class: 'input', type: 'password', autocomplete: 'new-password',
    value: umami.token || '',
  });
  const umamiUser = textInput(umami.username || '', {
    placeholder: 'Umami 用户名（可选）', autocomplete: 'username',
  });
  const umamiPassword = h('input', {
    class: 'input', type: 'password', autocomplete: 'new-password',
    value: umami.password || '',
  });
  const uptimeKuma = textInput(stats.uptime_kuma_url || '', {
    type: 'url', placeholder: 'https://status.example.com/api/status-page/...', autocomplete: 'off',
  });

  function sitePayload() {
    return {
      title: titleInput.value.trim(),
      description: descInput.value.trim(),
      logo: logoInput.value.trim(),
      favicon: faviconInput.value.trim(),
      language: languageSelect.value,
      private: privateField.control.checked,
      site_url: siteURLInput.value.trim(),
      footer: footerInput.value.trim(),
      copyright: copyrightInput.value.trim(),
      icp: icpInput.value.trim(),
      analytics: analyticsInput.value.trim(),
      cors_origins: corsInput.value.trim(),
      comments_enabled: commentsEnabled.control.checked,
      moments_comments_enabled: momentsCommentsEnabled.control.checked,
      newsletter_form_enabled: newsletterFormEnabled.control.checked,
      comments_moderation: commentsModeration.control.checked,
      comments_captcha: captchaEnabled.control.checked,
      comments_captcha_type: captchaType.value,
      turnstile_site_key: turnstileSiteKeyInput.value.trim(),
      turnstile_secret_key: turnstileSecretKeyInput.value.trim(),
      comment_min_seconds: Number(commentMinSecondsInput.value),
      comment_keywords: commentKeywordsInput.value.trim(),
      comment_max_links: Number(commentMaxLinksInput.value),
      comment_rate_limit: Number(commentRateLimitInput.value),
      comment_rate_burst: Number(commentRateBurstInput.value),
      link_check_enabled: linkCheckEnabled.control.checked,
      link_check_external: linkCheckExternal.control.checked,
      link_check_interval_hours: Number(linkCheckIntervalInput.value),
      owner_nickname: ownerNicknameInput.value.trim(),
      blocked_nicknames: blockedNicknamesInput.value,
      posts_per_page: readIntegerInput(postsPerPageInput),
      archive_per_page: readIntegerInput(archivePerPageInput),
      category_per_page: readIntegerInput(categoryPerPageInput),
      tag_per_page: readIntegerInput(tagPerPageInput),
      slug_strategy: slugStrategy.value,
      recycle_retention_days: Number(recycleRetentionInput.value),
      default_cover: defaultCover.control.checked,
      /* Home hero is a theme setting now; keep the legacy value untouched so
         upgraded installations preserve their previous switch state. */
      hero_enabled: Boolean(site.hero_enabled),
      timezone: timezone.input.value.trim(),
      blocked_ips: blockedIPsInput.value.trim(),
      seo: {
        default_title: seoTitleInput.value.trim(),
        default_description: seoDescInput.value.trim(),
        share_image: seoShareInput.value.trim(),
        canonical_url: seoCanonicalInput.value.trim(),
        allow_indexing: seoIndexing.control.checked,
        google_verification: seoGoogleInput.value.trim(),
        bing_verification: seoBingInput.value.trim(),
      },
      stats: {
        umami: {
          base_url: umamiBase.value.trim(),
          website_id: umamiWebsite.value.trim(),
          token: umamiToken.value.trim(),
          username: umamiUser.value.trim(),
          password: umamiPassword.value,
        },
        uptime_kuma_url: uptimeKuma.value.trim(),
      },
      probe: {
        enabled: Boolean(probe.enabled),
        provider: probe.provider || 'cf',
        label: probe.label || '',
        url: probe.url || '',
        panel_url: probe.panel_url || '',
      },
    };
  }

  function setFormError(el, message) {
    el.textContent = message || '';
    el.hidden = !message;
    if (message) el.scrollIntoView({ behavior: motionBehavior(), block: 'center' });
  }

  function validateSite() {
    if (!titleInput.value.trim()) {
      setFieldError(fieldFor(titleInput), '请填写站点标题。');
      titleInput.focus();
      return '请填写站点标题。';
    }
    setFieldError(fieldFor(titleInput), '');
    for (const [input, wrapper, label] of [[logoInput, logoField, 'Logo'], [faviconInput, faviconField, 'Favicon']]) {
      const value = input.value.trim();
      if (value && !isHttpUrl(value) && !(value.startsWith('/') && !value.startsWith('//'))) {
        setFieldError(wrapper, `${label} 必须是 http(s) 地址或站内 / 路径。`);
        input.focus();
        return `${label} 地址格式不正确。`;
      }
      setFieldError(wrapper, '');
    }
    const statsURLs = [
      [umamiBase, 'Umami Base URL'],
      [uptimeKuma, 'Uptime Kuma 状态页'],
    ];
    for (const [input, label] of statsURLs) {
      const value = input.value.trim();
      if (value && !isHttpUrl(value)) {
        input.focus();
        return `${label}必须是完整的 http(s) 地址。`;
      }
    }
    if ((umamiBase.value.trim() && !umamiWebsite.value.trim()) || (!umamiBase.value.trim() && umamiWebsite.value.trim())) {
      (umamiBase.value.trim() ? umamiWebsite : umamiBase).focus();
      return 'Umami Base URL 与 Website ID 需要同时填写。';
    }
    const siteURL = siteURLInput.value.trim();
    if (siteURL && !isHttpOrigin(siteURL)) {
      setFieldError(siteURLField, '必须是不含路径、查询参数或账号信息的 http(s) 地址。');
      siteURLInput.focus();
      return '站点域名格式不正确。';
    }
    setFieldError(siteURLField, '');
    if (!timezone.input.value.trim()) {
      timezone.input.focus();
      return '请填写时区，例如 Asia/Shanghai。';
    }
    const retentionRaw = recycleRetentionInput.value.trim();
    const retentionNumber = Number(retentionRaw);
    if (retentionRaw === '' || !/^\d+$/.test(retentionRaw) || !Number.isInteger(retentionNumber)
      || retentionNumber < 0 || retentionNumber > 3650) {
      setFieldError(recycleRetentionField, '请输入 0 到 3650 之间的整数天；0 表示不自动清理。');
      recycleRetentionInput.focus();
      return '回收站保留天数必须是 0 到 3650 之间的整数。';
    }
    setFieldError(recycleRetentionField, '');
    const integerRules = [
      [postsPerPageInput, '首页每页文章数', 1, 50],
      [archivePerPageInput, '归档每页条数', 1, 100],
      [categoryPerPageInput, '分类每页条数', 1, 100],
      [tagPerPageInput, '标签每页条数', 1, 100],
      [commentMinSecondsInput, '评论最短填写时间', 0, 60],
      [commentRateLimitInput, '评论频率上限', 1, 600],
      [commentRateBurstInput, '评论突发额度', 1, 100],
      [commentMaxLinksInput, '单条评论最多链接数', 0, 20],
      [linkCheckIntervalInput, '链接检查间隔', 1, 168],
    ];
    for (const [input, label, min, max] of integerRules) {
      const value = readIntegerInput(input);
      if (!Number.isInteger(value) || value < min || value > max) {
        setFieldError(fieldFor(input), `${label}需为 ${min}–${max} 的整数。`);
        input.focus();
        return `${label}格式不正确。`;
      }
      setFieldError(fieldFor(input), '');
    }
    if (captchaEnabled.control.checked && captchaType.value === 'turnstile') {
      for (const [input, wrapper, label] of [
        [turnstileSiteKeyInput, turnstileSiteKeyField, 'Turnstile Site Key'],
        [turnstileSecretKeyInput, turnstileSecretKeyField, 'Turnstile Secret Key'],
      ]) {
        const token = input.value.trim();
        if (!token) {
          setFieldError(wrapper, `请填写 ${label}。`);
          input.focus();
          return `请填写 ${label}。`;
        }
        if (!/^[A-Za-z0-9_-]+$/.test(token)) {
          setFieldError(wrapper, `${label}只能包含字母、数字、下划线和短横线。`);
          input.focus();
          return `${label}格式不正确。`;
        }
        setFieldError(wrapper, '');
      }
    } else {
      setFieldError(turnstileSiteKeyField, '');
      setFieldError(turnstileSecretKeyField, '');
    }
    if (seoCanonicalInput.value.trim() && !isHttpUrl(seoCanonicalInput.value.trim())) {
      setFieldError(seoCanonicalField, '请输入完整的 http(s) 地址。');
      seoCanonicalInput.focus();
      return 'Canonical 域名格式不正确。';
    }
    setFieldError(seoCanonicalField, '');
    if (seoShareInput.value.trim() && !isHttpUrl(seoShareInput.value.trim())
      && !(seoShareInput.value.trim().startsWith('/') && !seoShareInput.value.trim().startsWith('//'))) {
      setFieldError(seoShareField, '请输入 http(s) 地址或站内 / 路径。');
      seoShareInput.focus();
      return '默认分享图地址格式不正确。';
    }
    setFieldError(seoShareField, '');
    for (const [input, wrapper, label] of [[seoGoogleInput, seoGoogleField, 'Google 验证码'], [seoBingInput, seoBingField, 'Bing 验证码']]) {
      const token = input.value.trim();
      if (token && !/^[A-Za-z0-9_-]+$/.test(token)) {
        setFieldError(wrapper, `${label}只能包含字母、数字、下划线和短横线。`);
        input.focus();
        return `${label}格式不正确。`;
      }
      setFieldError(wrapper, '');
    }
    return '';
  }

  function fieldFor(input) {
    return input.closest('.field') || input.parentElement;
  }

  function wireSiteForm(form, errorEl, saveBtn, successMessage, { beforeSave = null } = {}) {
    form.addEventListener('submit', async (event) => {
      event.preventDefault();
      if (demoExperience()) {
        toast('演示站为只读体验，站点设置不会保存', 'info');
        return;
      }
      const error = validateSite();
      if (error) {
        setFormError(errorEl, error);
        return;
      }
      setFormError(errorEl, '');
      if (beforeSave) {
        const proceed = await beforeSave();
        if (!proceed) return;
      }
      setButtonBusy(saveBtn, true, '保存中…');
      try {
        const result = await api('/api/admin/settings', { method: 'PUT', body: { site: sitePayload() } });
        const updatedSite = result && result.data && result.data.site;
        if (updatedSite) {
          window.dispatchEvent(new CustomEvent('mote:site-updated', { detail: updatedSite }));
        }
        if (window.MoteI18n && languageSelect.value) {
          await window.MoteI18n.setLanguage(languageSelect.value);
        }
        toast(successMessage, 'success');
        setButtonBusy(saveBtn, false);
        flashButtonSuccess(saveBtn, '已保存', 1100);
        window.setTimeout(() => ctx.reload(), 1250);
      } catch (err) {
        setFormError(errorEl, err.message);
        toast(err.message, 'error');
      } finally {
        if (!saveBtn.classList.contains('is-success')) setButtonBusy(saveBtn, false);
      }
    });
  }

  function siteFormCard(title, description, children, successMessage, { className = '', beforeSave = null } = {}) {
    const error = h('div', { class: 'form-error', role: 'alert', hidden: true });
    const readOnly = demoExperience();
    const save = button('保存设置', { variant: 'primary', icon: 'check', type: 'submit', disabled: readOnly, title: readOnly ? '演示站为只读体验' : undefined });
    const reset = button('重新加载', { icon: 'refresh', type: 'button', onClick: () => ctx.reload() });
    const form = h('form', { class: 'form-stack', novalidate: true },
      error,
      ...children,
      h('div', { class: 'form-actions' }, reset, save));
    wireSiteForm(form, error, save, successMessage, { beforeSave });
    return sectionCard(title, { description, body: form, className });
  }

  const basicForm = siteFormCard('基本设置', '站点标题、图标、语言和访问方式。', [
    field('站点标题', titleInput, { required: true, hint: '显示在浏览器标题和页头。' }),
    field('站点描述', descInput, { hint: '最多 500 个字符，用于 SEO 描述、页头和页脚。' }),
    h('div', { class: 'form-grid' }, logoField, faviconField),
    field('首选语言', languageSelect, { hint: '用于公开界面的默认语言。' }),
    privateField,
    newsletterFormEnabled,
    siteURLField,
    timezone.wrap,
    recycleRetentionField,
    h('h3', { class: 'form-section-title' }, '页脚信息'),
    field('页脚文案', footerInput, { hint: '由主题渲染在公开站点页脚；留空则使用站点描述或主题默认文案。' }),
    h('div', { class: 'form-grid' },
      field('版权信息', copyrightInput, { hint: '显示在页脚的版权声明。' }),
      field('备案号', icpInput, { hint: '显示在页脚的 ICP 备案号（可选）。' })),
    field('CORS 允许来源', corsInput, { hint: '多个来源用逗号分隔；同源部署通常留空，仅跨域调用 API 时需要。' }),
    field('统计代码', analyticsInput, { hint: '原样注入到公开页面，请只粘贴可信代码。' }),
  ], '基本设置已保存');

  const postsForm = siteFormCard('文章列表与链接', '文章别名、列表分页和默认封面。', [
    field('别名生成策略', slugStrategy, {
      hint: '仅在新建文章未填写别名时生效；已有链接不会改变。',
    }),
    h('h3', { class: 'form-section-title' }, '列表分页'),
    h('div', { class: 'form-grid' },
      field('首页每页文章数', postsPerPageInput, { hint: '1–50 篇，默认 10。' }),
      field('归档每页条数', archivePerPageInput, { hint: '1–100 条，默认 30。' })),
    h('div', { class: 'form-grid' },
      field('分类每页条数', categoryPerPageInput, { hint: '1–100 条，默认 10。' }),
      field('标签每页条数', tagPerPageInput, { hint: '1–100 条，默认 10。' })),
    defaultCover,
  ], '文章设置已保存');

  const statsForm = siteFormCard('数据统计', '由后端代理 Umami API，凭证不会发送到公开前台。未配置时数据看板会优雅降级。', [
    h('h3', { class: 'form-section-title' }, 'Umami 流量统计'),
    h('div', { class: 'form-grid' },
      field('Umami Base URL', umamiBase, { hint: '例如 https://analytics.example.com，可省略末尾 /api。' }),
      field('Website ID', umamiWebsite, { hint: 'Umami 站点设置中的 Website ID。' })),
    field('API Token 或 API Key', umamiToken, {
      hint: '推荐方式。留空则使用下方账号密码登录换取并缓存令牌。',
    }),
    h('div', { class: 'form-grid' },
      field('用户名', umamiUser, { hint: '仅在使用账号密码模式时填写。' }),
      field('密码', umamiPassword, { hint: '密码只保存在服务端数据库，不会返回给公开页面。' })),
    h('h3', { class: 'form-section-title' }, 'Uptime Kuma（可选）'),
    field('状态页 JSON 地址', uptimeKuma, {
      hint: '可选的外部状态页 API；留空时只展示 Mote 自身「监测」模块的数据。',
    }),
  ], '数据统计设置已保存');

  const commentsForm = siteFormCard('评论设置', '审核策略、站长身份、访客验证与反垃圾规则。', [
    commentsEnabled,
    commentsModeration,
    momentsCommentsEnabled,
    captchaEnabled,
    field('验证码类型', captchaType, {
      hint: '算术题与字符验证码由 Mote 自行生成；Cloudflare Turnstile 需填写 Site Key 与 Secret Key。',
    }),
    turnstileKeys,
    field('站长昵称', ownerNicknameInput, {
      hint: '站长回复时显示的名称，修改后历史站长回复会同步更新。',
    }),
    field('屏蔽昵称', blockedNicknamesInput, {
      hint: '每行一个，不区分大小写；访客使用这些昵称留言会被拒绝。',
    }),
    h('h3', { class: 'form-section-title' }, '反垃圾与频率限制'),
    field('评论最短填写时间（秒）', commentMinSecondsInput, {
      hint: '0–60 秒，默认 2 秒；访客打开表单后过快提交会被拒绝，0 表示关闭。',
    }),
    h('div', { class: 'form-grid' },
      field('评论频率上限（条/分钟/IP）', commentRateLimitInput, {
        hint: '1–600，默认 20；同一 IP 每分钟最多提交的评论数。',
      }),
      field('评论突发额度', commentRateBurstInput, {
        hint: '1–100，默认 5；短时间连续提交允许的突发次数。',
      })),
    field('单条评论最多链接数', commentMaxLinksInput, {
      hint: '0–20，默认 2；超过将拒绝提交，0 表示不限制链接数量。',
    }),
    field('屏蔽关键词与正则', commentKeywordsInput, {
      hint: '每行一个关键词（不区分大小写）；以 re: 开头按正则匹配，例如 re:https?://spam\\.example。',
    }),
  ], '评论设置已保存');

  const linkCheckForm = siteFormCard('链接检查设置', '定时扫描公开文章与页面中的失效链接。外链检查默认关闭。', [
    linkCheckEnabled,
    linkCheckExternal,
    field('检查间隔（小时）', linkCheckIntervalInput, {
      hint: '1–168 小时，默认 24 小时；保存设置后下一次定时检查按新间隔执行。',
    }),
  ], '链接检查设置已保存');

  const linkCheckSummary = h('p', { class: 'muted small linkcheck-summary' }, '打开「链接检查」标签时读取检查状态。');
  const linkCheckNotice = h('div', { class: 'notice', hidden: true, role: 'status' });
  const linkCheckError = h('div', { class: 'form-error', role: 'alert', hidden: true });
  const linkCheckBody = h('div', { class: 'linkcheck-results' }, loadingState('正在准备链接检查…'));
  const linkCheckRunBtn = button('立即检查', {
    variant: 'primary', icon: 'refresh', type: 'button', disabled: true,
  });
  let linkCheckLoading = false;
  let linkCheckHasData = false;

  function renderLinkChecks(items, meta = {}) {
    const lastRun = Number(meta.last_run) > 0 ? formatDateTime(Number(meta.last_run)) : '尚未运行';
    linkCheckSummary.textContent = `定时检查：${meta.enabled ? '已开启' : '已关闭'} · 外链检查：${meta.external ? '已开启' : '已关闭（仅检查站内链接）'} · 检查间隔：${formatNumber(meta.interval_hours || 24)} 小时 · 上次检查：${lastRun}`;
    if (!items.length) {
      linkCheckBody.replaceChildren(emptyState({
        icon: 'link',
        title: '暂无检查结果',
        description: meta.enabled ? '可点击右上角「立即检查」，或等待下一次定时检查。' : '启用定时检查后会自动运行，也可以手动立即检查。',
      }));
      return;
    }
    const table = h('table', { class: 'data-table linkcheck-table' },
      h('thead', {}, h('tr', {},
        h('th', { scope: 'col' }, '类型'),
        h('th', { scope: 'col' }, '链接'),
        h('th', { scope: 'col' }, '结果'),
        h('th', { scope: 'col', class: 'num' }, '状态码'),
        h('th', { scope: 'col' }, '说明'),
        h('th', { scope: 'col' }, '检查时间'))),
      h('tbody', {}, items.map((item) => h('tr', {},
        h('td', {}, item.target_type === 'external' ? '外链' : '站内'),
        h('td', {}, h('code', { class: 'mono linkcheck-url', title: item.url || '' }, item.url || '—')),
        h('td', {}, h('span', { class: `badge ${item.status === 'broken' ? 'badge-spam' : 'badge-approved'}` }, item.status === 'broken' ? '失效' : '正常')),
        h('td', { class: 'num' }, item.status_code ? String(item.status_code) : '—'),
        h('td', {}, item.error || '—'),
        h('td', { class: 'nowrap muted' }, formatDateTime(item.checked_at))))));
    labelTable(table);
    linkCheckBody.replaceChildren(h('div', { class: 'table-wrap' }, table));
  }

  async function loadLinkChecks() {
    if (linkCheckLoading) return;
    linkCheckLoading = true;
    linkCheckRunBtn.disabled = true;
    linkCheckError.hidden = true;
    try {
      const res = await api('/api/admin/link-checks');
      linkCheckHasData = true;
      renderLinkChecks(Array.isArray(res.data) ? res.data : [], res.meta || {});
    } catch (err) {
      linkCheckHasData = false;
      linkCheckError.textContent = err.message;
      linkCheckError.hidden = false;
      linkCheckBody.replaceChildren(errorState(err, loadLinkChecks));
    } finally {
      linkCheckLoading = false;
      linkCheckRunBtn.disabled = demo || !linkCheckHasData;
    }
  }

  linkCheckRunBtn.addEventListener('click', async () => {
    if (demo) return;
    linkCheckError.hidden = true;
    linkCheckNotice.hidden = true;
    setButtonBusy(linkCheckRunBtn, true, '检查中…');
    try {
      const res = await api('/api/admin/link-checks/run', { method: 'POST' });
      linkCheckHasData = true;
      renderLinkChecks(Array.isArray(res.data) ? res.data : [], res.meta || {});
      const meta = res.meta || {};
      const broken = Number(meta.broken) || 0;
      linkCheckNotice.textContent = `检查完成：共 ${formatNumber(Number(meta.total) || 0)} 个链接，其中 ${formatNumber(broken)} 个失效。`;
      linkCheckNotice.classList.toggle('notice-warning', broken > 0);
      linkCheckNotice.hidden = false;
      toast('链接检查完成', 'success');
    } catch (err) {
      linkCheckError.textContent = err.message;
      linkCheckError.hidden = false;
      toast(err.message, 'error');
    } finally {
      setButtonBusy(linkCheckRunBtn, false);
      linkCheckRunBtn.disabled = demo || !linkCheckHasData;
    }
  });

  const linkChecksPanel = h('div', { class: 'settings-tab-panel', hidden: true },
    linkCheckForm,
    sectionCard('链接检查结果', {
      description: '检查文章和页面中的站内链接；开启外链检查后会额外检测被引用的外部地址。',
      actions: linkCheckRunBtn,
      body: h('div', { class: 'form-stack' }, linkCheckSummary, linkCheckNotice, linkCheckError, linkCheckBody),
    }));

  const seoForm = siteFormCard('SEO 与索引', '搜索引擎、社交分享和站点验证。未填写的项目会自动回退到站点标题、描述和 Logo。', [
    h('h3', { class: 'form-section-title' }, '基础 SEO'),
    field('默认 SEO 标题', seoTitleInput, { hint: '首页与未单独设置标题的页面使用；留空则使用站点标题。' }),
    field('默认 SEO 描述', seoDescInput, {
      hint: '首页与缺少摘要的页面使用；最多 300 个字符。文章优先使用自己的摘要。',
    }),
    h('div', { class: 'form-grid' }, seoCanonicalField, seoShareField),
    seoIndexing,
    h('h3', { class: 'form-section-title' }, '搜索引擎验证'),
    h('div', { class: 'form-grid' }, seoGoogleField, seoBingField),
    h('h3', { class: 'form-section-title' }, '索引管理'),
    h('div', { class: 'seo-endpoints' },
      h('div', { class: 'seo-endpoint' }, h('span', {}, 'Sitemap 地址'), seoSitemapCode),
      h('div', { class: 'seo-endpoint' }, h('span', {}, 'Robots 地址'), seoRobotsCode)),
    seoStateText,
    h('p', { class: 'muted seo-endpoint-note' },
      'Sitemap 只收录公开内容，会自动排除草稿、私密文章和加密文章。Sitemap 与 robots.txt 始终由 Mote 在当前域名下提供。'),
  ], 'SEO 设置已保存');
  refreshSeoPreview();

  /* Top-level tabs are created after the notification/security/system cards
     have been built, so every panel can own its existing widgets. */
  const generalPanel = h('div', { class: 'settings-tab-panel' }, basicForm);
  const postsPanel = h('div', { class: 'settings-tab-panel', hidden: true }, postsForm);
  const commentsPanel = h('div', { class: 'settings-tab-panel', hidden: true }, commentsForm);
  const moduleOn = (id) => {
    const modules = state.me && state.me.modules;
    return !modules || modules[id] !== false;
  };
  const seoChildren = [seoForm];
  if (!demo && moduleOn('indexnow')) seoChildren.push(indexNowSettingsPanel());
  const seoPanel = h('div', { class: 'settings-tab-panel', hidden: true }, ...seoChildren);
  const statsPanel = h('div', { class: 'settings-tab-panel', hidden: true }, statsForm);
  const redirectsApi = createRedirectsPanel({ readOnly: demo });
  const redirectsPanel = h('div', { class: 'settings-tab-panel', hidden: true }, redirectsApi.el);
  const transferPanelEl = h('div', { class: 'settings-tab-panel', hidden: true }, transferPanel());

  /* Comment notifications */
  let notification = {};
  let notificationLoadError = '';
  if (!demo) {
    try {
      const notifyRes = await api('/api/admin/notify');
      notification = notifyRes.data || {};
    } catch (err) {
      notificationLoadError = err.message;
    }
  }

  const notifyEnabled = checkboxField('启用通知', Boolean(notification.enabled), {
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
  });
  const smtpFrom = textInput(notification.smtp_from || '', { placeholder: 'Mote <noreply@example.com>', autocomplete: 'off' });
  const smtpTLS = h('select', { class: 'input' },
    option('starttls', 'STARTTLS（587）', (notification.smtp_tls || 'starttls') === 'starttls'),
    option('tls', 'TLS（465）', notification.smtp_tls === 'tls'),
    option('none', '不加密（仅内网）', notification.smtp_tls === 'none'));
  const adminEmail = textInput(notification.admin_email || '', { placeholder: '你接收评论通知的邮箱', autocomplete: 'off' });
  const barkEnabled = checkboxField('即时通知（Bark）', Boolean(notification.bark_enabled), {
    hint: '新评论会推送到 Bark；可填自建 Bark 服务地址。',
  });
  const barkServer = textInput(notification.bark_server || 'https://api.day.app', { placeholder: 'https://api.day.app', autocomplete: 'off' });
  const barkKey = h('input', {
    class: 'input', type: 'password', autocomplete: 'new-password',
  });
  const barkGroup = textInput(notification.bark_group || '', { placeholder: 'Mote（可选）', autocomplete: 'off' });
  const smtpPasswordField = field('SMTP 密码', smtpPassword, {
    hint: 'QQ/163 等邮箱请使用授权码。',
    status: notificationLoadError ? '' : (notification.password_set ? '已设置，留空保持不变' : '尚未设置'),
  });
  const barkKeyField = field('Bark Device Key', barkKey, {
    status: notificationLoadError ? '' : (notification.bark_key_set ? '已设置，留空保持不变' : '尚未设置'),
  });
  const clearSMTPPassword = checkboxField('清空已保存的 SMTP 密码', false, {
    hint: '勾选并保存后会删除已保存的密码。',
  });
  const clearBarkKey = checkboxField('清空已保存的 Bark Device Key', false, {
    hint: '勾选并保存后会删除已保存的 Device Key。',
  });

  const notifyError = h('div', { class: 'form-error', role: 'alert', hidden: true });
  const notifySave = button('保存通知设置', { variant: 'primary', icon: 'check', type: 'submit' });
  const notifyTest = button('发送测试', { variant: 'secondary', icon: 'bell', type: 'button' });
  const notifyForm = h('form', { class: 'form-stack', novalidate: true },
    notifyError,
    notificationLoadError ? inlineError(`通知配置加载失败：${notificationLoadError}`) : null,
    notifyEnabled,
    h('h3', { class: 'form-section-title' }, '邮件通知'),
    h('div', { class: 'form-grid' },
      field('SMTP 服务器', smtpHost, { hint: '例如 smtp.qq.com、smtp.gmail.com。' }),
      field('端口', smtpPort, { hint: '465 用 TLS，587 通常用 STARTTLS。' })),
    h('div', { class: 'form-grid' },
      field('SMTP 用户名', smtpUser),
      smtpPasswordField),
    clearSMTPPassword,
    h('div', { class: 'form-grid' },
      field('发件人', smtpFrom, { hint: '可写 “Mote <noreply@example.com>”。' }),
      field('加密方式', smtpTLS)),
    field('站长邮箱', adminEmail, { hint: '接收新评论邮件；留空则只发 Bark。' }),
    h('h3', { class: 'form-section-title' }, '即时通知'),
    barkEnabled,
    h('div', { class: 'form-grid' },
      field('Bark 服务地址', barkServer, { hint: '默认 https://api.day.app。' }),
      field('Bark 分组', barkGroup)),
    barkKeyField,
    clearBarkKey,
    h('div', { class: 'form-actions' }, notifyTest, notifySave));

  function showNotifyError(message) {
    notifyError.textContent = message || '';
    notifyError.hidden = !message;
    if (message) notifyError.scrollIntoView({ behavior: motionBehavior(), block: 'center' });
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
        clear_smtp_password: clearSMTPPassword.control.checked,
        clear_bark_device_key: clearBarkKey.control.checked,
      };
      const saved = await api('/api/admin/notify', { method: 'PUT', body });
      notification = saved.data || {};
      smtpPassword.value = '';
      barkKey.value = '';
      clearSMTPPassword.control.checked = false;
      clearBarkKey.control.checked = false;
      setFieldStatus(smtpPasswordField, notification.password_set ? '已设置，留空保持不变' : '尚未设置');
      setFieldStatus(barkKeyField, notification.bark_key_set ? '已设置，留空保持不变' : '尚未设置');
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

  const notifyPanel = h('div', { class: 'settings-tab-panel', hidden: true },
    sectionCard('通知设置', {
      description: 'SMTP 邮件通知评论者，Bark 将新评论推送到你的手机。保存后可发送测试。',
      body: notifyForm,
    }));

  /* Notification templates */
  let templateData = { templates: [], scenes: [], defaults: {}, variables: {} };
  let templateLoadError = '';
  if (!demo) {
    try {
      const templateRes = await api('/api/admin/notification-templates');
      templateData = templateRes.data || templateData;
    } catch (err) {
      templateLoadError = err.message;
    }
  }
  const templateScenes = Array.isArray(templateData.scenes) ? templateData.scenes : [];
  const templateMap = new Map((Array.isArray(templateData.templates) ? templateData.templates : []).map((tpl) => [tpl.scene, tpl]));
  const templateDefaults = templateData.defaults || {};
  const templateHelp = templateData.variables || {};
  let currentScene = templateScenes.length ? templateScenes[0].scene : 'link_approved';
  let templateDirty = false;
  let previewTimer = 0;
  let previewToken = 0;

  const templateSelect = h('select', { class: 'input' },
    ...templateScenes.map((scene) => option(scene.scene, scene.name, scene.scene === currentScene)));
  const templateSubject = textInput('', { placeholder: '邮件主题，例如：友链审核通过 · {{site_name}}' });
  const templateHTML = h('textarea', { class: 'input template-html-input', rows: 16, spellcheck: 'false' });
  const templateBarkTitle = textInput('', { placeholder: 'Bark 推送标题' });
  const templateBarkBody = h('textarea', { class: 'input', rows: 3, placeholder: 'Bark 推送正文' });
  const templateBarkGroup = textInput('', { placeholder: '分组，留空使用通知设置中的默认分组' });
  const templateBarkIcon = textInput('', { placeholder: '可选：图标 URL' });
  const templateBarkSound = textInput('', { placeholder: '可选：铃声名称，如 bell' });
  const templateSceneHint = h('p', { class: 'field-hint' }, '');
  const templateVariableList = h('div', { class: 'template-variables' });
  const templateStateText = h('span', { class: 'muted small' }, '');
  const templateError = h('div', { class: 'form-error', role: 'alert', hidden: true });
  const templateEmailFrame = h('iframe', {
    class: 'template-email-preview', title: '邮件实时预览', sandbox: 'allow-same-origin',
  });
  const barkPreviewTitle = h('strong', {}, '推送标题');
  const barkPreviewBody = h('p', {}, '推送正文');
  const barkPreviewMeta = h('span', {}, '分组：—');
  const templatePreviewStatus = h('span', { class: 'muted small' }, '预览使用内置模拟数据');

  function currentTemplate(scene) {
    return templateMap.get(scene) || templateDefaults[scene] || {
      scene, subject: '', html: '', bark_title: '', bark_body: '', bark_group: '', bark_icon: '', bark_sound: '',
    };
  }

  function templateBody() {
    return {
      subject: templateSubject.value.trim(),
      html: templateHTML.value,
      bark_title: templateBarkTitle.value.trim(),
      bark_body: templateBarkBody.value,
      bark_group: templateBarkGroup.value.trim(),
      bark_icon: templateBarkIcon.value.trim(),
      bark_sound: templateBarkSound.value.trim(),
    };
  }

  function renderTemplateVariables() {
    const scene = templateScenes.find((item) => item.scene === currentScene);
    const vars = scene && Array.isArray(scene.variables) ? scene.variables : [];
    templateVariableList.replaceChildren(...vars.map((name) => h('span', { class: 'template-variable' },
      h('code', {}, `{{${name}}}`),
      h('span', {}, templateHelp[name] || name))));
  }

  function setTemplateDirty(dirty) {
    templateDirty = dirty;
    templateStateText.textContent = dirty ? '有未保存的修改' : '模板已加载';
    templateStateText.classList.toggle('is-dirty', dirty);
  }

  async function refreshTemplatePreview() {
    const token = ++previewToken;
    templatePreviewStatus.textContent = '正在渲染预览…';
    try {
      const res = await api(`/api/admin/notification-templates/preview?scene=${encodeURIComponent(currentScene)}`, {
        method: 'POST', body: templateBody(),
      });
      if (token !== previewToken) return;
      const data = res.data || {};
      templateEmailFrame.setAttribute('srcdoc', String(data.html || ''));
      barkPreviewTitle.textContent = data.bark_title || '（无标题）';
      barkPreviewBody.textContent = data.bark_body || '（无正文）';
      barkPreviewMeta.textContent = '分组：' + (data.bark_group || '默认');
      templatePreviewStatus.textContent = '预览已更新 · ' + (data.subject || '无主题');
    } catch (err) {
      if (token !== previewToken) return;
      templatePreviewStatus.textContent = '预览失败：' + err.message;
    }
  }

  function scheduleTemplatePreview() {
    window.clearTimeout(previewTimer);
    previewTimer = window.setTimeout(refreshTemplatePreview, 350);
  }

  function loadTemplateScene(scene) {
    const tpl = currentTemplate(scene);
    currentScene = scene;
    templateSubject.value = tpl.subject || '';
    templateHTML.value = tpl.html || '';
    templateBarkTitle.value = tpl.bark_title || '';
    templateBarkBody.value = tpl.bark_body || '';
    templateBarkGroup.value = tpl.bark_group || '';
    templateBarkIcon.value = tpl.bark_icon || '';
    templateBarkSound.value = tpl.bark_sound || '';
    const sceneMeta = templateScenes.find((item) => item.scene === scene);
    templateSceneHint.textContent = sceneMeta
      ? sceneMeta.description + (sceneMeta.description_en ? ' / ' + sceneMeta.description_en : '')
      : '';
    renderTemplateVariables();
    setTemplateDirty(false);
    templateError.hidden = true;
    scheduleTemplatePreview();
  }

  function showTemplateError(message) {
    templateError.textContent = message || '';
    templateError.hidden = !message;
    if (message) templateError.scrollIntoView({ behavior: motionBehavior(), block: 'nearest' });
  }

  [templateSubject, templateHTML, templateBarkTitle, templateBarkBody, templateBarkGroup, templateBarkIcon, templateBarkSound]
    .forEach((input) => {
      input.addEventListener('input', () => {
        setTemplateDirty(true);
        scheduleTemplatePreview();
      });
    });

  templateSelect.addEventListener('change', async () => {
    if (templateDirty) {
      const ok = await confirmDialog({
        title: '切换通知模板',
        message: '当前模板有未保存的修改，切换后会丢失。确定继续吗？',
        confirmText: '放弃修改',
      });
      if (!ok) {
        templateSelect.value = currentScene;
        return;
      }
    }
    loadTemplateScene(templateSelect.value);
  });

  const templateSave = button('保存模板', {
    variant: 'primary', icon: 'check', type: 'button',
    onClick: async () => {
      showTemplateError('');
      if (!templateSubject.value.trim()) {
        showTemplateError('邮件主题不能为空。');
        return;
      }
      if (!templateHTML.value.trim()) {
        showTemplateError('邮件正文不能为空。');
        return;
      }
      setButtonBusy(templateSave, true, '保存中…');
      try {
        const res = await api(`/api/admin/notification-templates/${encodeURIComponent(currentScene)}`, {
          method: 'PUT', body: templateBody(),
        });
        templateMap.set(currentScene, res.data || { ...templateBody(), scene: currentScene });
        setTemplateDirty(false);
        toast('通知模板已保存', 'success');
        refreshTemplatePreview();
      } catch (err) {
        showTemplateError(err.message);
        toast(err.message, 'error');
      } finally {
        setButtonBusy(templateSave, false);
      }
    },
  });

  const templateReset = button('恢复默认', {
    variant: 'secondary', icon: 'refresh', type: 'button',
    onClick: async () => {
      const scene = templateScenes.find((item) => item.scene === currentScene);
      const ok = await confirmDialog({
        title: '恢复默认模板',
        message: `确定将「${scene ? scene.name : currentScene}」恢复为内置模板吗？当前修改会被覆盖。`,
        confirmText: '恢复默认',
      });
      if (!ok) return;
      try {
        const res = await api(`/api/admin/notification-templates/${encodeURIComponent(currentScene)}`, { method: 'POST' });
        templateMap.set(currentScene, res.data || currentTemplate(currentScene));
        loadTemplateScene(currentScene);
        toast('已恢复默认模板', 'success');
      } catch (err) {
        showTemplateError(err.message);
        toast(err.message, 'error');
      }
    },
  });

  const templatePreviewBtn = button('刷新预览', {
    variant: 'ghost', icon: 'eye', type: 'button', onClick: refreshTemplatePreview,
  });

  const templateForm = h('div', { class: 'form-stack' },
    templateLoadError ? inlineError(`通知模板加载失败：${templateLoadError}`) : null,
    field('通知场景', templateSelect, { hint: '不同场景可分别设置主题、HTML 正文与 Bark 参数。' }),
    h('div', { class: 'field' },
      h('span', { class: 'field-label' }, '状态'),
      h('div', { class: 'template-status-line' }, templateStateText, templatePreviewBtn)),
    templateSceneHint,
    field('邮件主题（Subject）', templateSubject, { required: true }),
    field('邮件正文（HTML）', templateHTML, {
      hint: '支持内联 CSS 与 {{变量}} 占位符。所有变量默认做 HTML 转义；{{site_logo_html}} 为安全的预设 HTML。',
    }),
    templateError,
    h('div', { class: 'form-section-title' }, '可用变量'),
    templateVariableList,
    h('h3', { class: 'form-section-title' }, 'Bark 推送模板'),
    field('推送标题', templateBarkTitle),
    field('推送正文', templateBarkBody),
    h('div', { class: 'form-grid' },
      field('分组', templateBarkGroup),
      field('图标 URL', templateBarkIcon)),
    field('铃声', templateBarkSound, { hint: '留空使用 Bark 默认铃声；需 Bark 服务端支持。' }),
    h('div', { class: 'form-actions' }, templateReset, templateSave));

  const templatePreviewPane = h('div', { class: 'template-preview-pane' },
    h('div', { class: 'template-preview-head' },
      h('h3', {}, '实时预览'),
      templatePreviewStatus),
    h('div', { class: 'template-email-shell' }, templateEmailFrame),
    h('div', { class: 'bark-preview' },
      h('div', { class: 'bark-preview-bar' },
        h('span', { class: 'bark-preview-dot' }),
        h('strong', {}, 'Bark 推送预览')),
      barkPreviewTitle,
      barkPreviewBody,
      barkPreviewMeta));

  const templateCard = sectionCard('通知模板', {
    description: '统一管理邮件与 Bark 通知内容。左侧编辑，右侧使用模拟数据实时渲染，保存后立即用于实际通知。',
    body: h('div', { class: 'template-editor' }, templateForm, templatePreviewPane),
    className: 'notification-template-card',
  });
  notifyPanel.append(templateCard);
  if (!demo && moduleOn('webhooks')) notifyPanel.append(webhookSettingsPanel());

  if (templateScenes.length) {
    const activeScene = templateScenes.find((item) => item.scene === currentScene);
    if (activeScene) {
      templateSceneHint.textContent = activeScene.description + (activeScene.description_en ? ' / ' + activeScene.description_en : '');
    }
    loadTemplateScene(currentScene);
  } else {
    templateStateText.textContent = templateLoadError ? '无法加载模板' : '暂无模板';
    templateEmailFrame.setAttribute('srcdoc', '<p style="padding:24px;font-family:sans-serif;color:#777">暂无可编辑的通知模板。</p>');
  }

  const accountGrid = h('div', { class: 'settings-grid' });
  const accountCard = sectionCard('管理员账户', {
    description: '当前登录后台的唯一管理员账号。',
    body: h('dl', { class: 'info-list' },
      h('div', { class: 'info-item' }, h('dt', {}, '用户名'), h('dd', { class: 'mono' }, (state.me && state.me.username) || '管理员')),
      h('div', { class: 'info-item' }, h('dt', {}, '权限'), h('dd', {}, '超级管理员')),
      h('div', { class: 'info-item' }, h('dt', {}, '安全建议'), h('dd', {}, '开启两步验证并至少添加一枚通行密钥；定期检查登录设备与 IP 黑名单。'))),
    className: 'card-span-2',
  });
  const securityPanel = h('div', { class: 'settings-tab-panel', hidden: true }, accountGrid);
  accountGrid.append(accountCard);

  /* Admin console path */
  let currentAdminPath = '/admin';
  const adminPathCurrent = h('code', { class: 'mono' }, '读取中…');
  const adminPathMeta = h('p', { class: 'muted small' }, '正在读取管理员入口…');
  const adminPathSuccess = h('div', { class: 'notice notice-success', hidden: true, role: 'status' });
  const adminPathBtn = button('修改入口', {
    variant: 'secondary',
    icon: 'shield',
    disabled: true,
    onClick: () => openAdminPathModal(),
  });
  const adminPathBody = h('div', { class: 'form-stack' },
    h('dl', { class: 'info-list' },
      h('div', { class: 'info-item' },
        h('dt', {}, '当前管理员入口'),
        h('dd', {}, adminPathCurrent))),
    h('div', { class: 'notice notice-warning' }, svgIcon('alert-circle'),
      h('span', {}, '修改成功后，当前入口会立即返回 401 并失效，请使用新入口重新打开后台。')),
    adminPathMeta,
    adminPathSuccess,
    h('div', { class: 'form-actions' }, adminPathBtn));
  const adminPathCard = sectionCard('管理员入口', {
    description: '自定义后台控制台的访问地址。默认入口为 /admin。',
    className: 'card-span-2',
    body: adminPathBody,
  });
  accountGrid.append(adminPathCard);

  async function loadAdminPath() {
    adminPathMeta.textContent = '正在读取管理员入口…';
    try {
      const res = await api('/api/admin/security/admin-path');
      const data = res.data || {};
      currentAdminPath = data.path || '/admin';
      adminPathCurrent.textContent = currentAdminPath;
      if (data.editable === false) {
        adminPathBtn.disabled = true;
        adminPathMeta.textContent = '当前入口由 MOTE_ADMIN_PATH 环境变量固定，无法在后台修改。';
      } else {
        adminPathBtn.disabled = false;
        adminPathMeta.textContent = data.retired_count
          ? `已有 ${formatNumber(data.retired_count)} 个旧入口被永久停用；修改后当前入口也会立即失效。`
          : '修改后当前入口会立即失效，旧入口不会重定向到新地址。';
      }
    } catch (err) {
      adminPathBtn.disabled = true;
      adminPathMeta.textContent = err.message || '无法读取管理员入口。';
    }
  }

  async function openAdminPathModal() {
    if (demoExperience()) {
      showDemoRestriction('演示站无法修改管理员入口。');
      return;
    }
    let codeRequired = true;
    try {
      const tfa = await api('/api/auth/2fa');
      codeRequired = !!(tfa.data && tfa.data.enabled);
    } catch (err) {
      // The server remains the source of truth. If the status cannot be
      // loaded, leave the code field visible so 2FA-enabled accounts are
      // never locked out of an otherwise valid change.
    }
    const newPathInput = h('input', {
      class: 'input mono',
      type: 'text',
      value: currentAdminPath,
      spellcheck: 'false',
      autocapitalize: 'off',
      autocomplete: 'off',
      placeholder: '/control-panel',
    });
    const passwordInput = h('input', {
      class: 'input',
      type: 'password',
      autocomplete: 'current-password',
      required: true,
    });
    const codeInput = h('input', {
      class: 'input mono',
      type: 'text',
      autocomplete: 'one-time-code',
      placeholder: '身份验证器动态码或恢复码',
    });
    const codeField = field('两步验证码', codeInput, {
      hint: '已开启两步验证时必填；可使用一枚未使用的恢复码。',
    });
    codeField.hidden = !codeRequired;
    const formError = h('div', { class: 'form-error', role: 'alert', hidden: true });
    const submitBtn = button('保存入口', { variant: 'primary', type: 'submit' });
    const form = h('form', { class: 'form-stack', novalidate: true },
      formError,
      h('div', { class: 'notice notice-warning' }, svgIcon('alert-circle'),
        h('span', {}, '保存后旧入口立即返回 401，且不会重定向。当前后台标签页需要改用新入口重新加载。')),
      field('新管理员入口', newPathInput, {
        required: true,
        hint: '以 / 开头，只能包含字母、数字、点、下划线、波浪线、连字符，可包含多级路径。',
      }),
      field('当前密码', passwordInput, { required: true, hint: '修改安全设置前需要重新验证身份。' }),
      codeField,
      h('div', { class: 'form-actions' }, submitBtn));
    const modal = openModal({
      title: '修改管理员入口',
      size: 'md',
      body: form,
      footer: h('div', { class: 'form-actions' },
        button('取消', { variant: 'ghost', onClick: () => modal.close() }),
        button('保存入口', {
          variant: 'primary',
          onClick: () => form.requestSubmit(),
        })),
    });
    form.addEventListener('submit', async (event) => {
      event.preventDefault();
      formError.hidden = true;
      const next = newPathInput.value.trim();
      if (!next) {
        formError.textContent = '请输入新的管理员入口。';
        formError.hidden = false;
        newPathInput.focus();
        return;
      }
      if (!/^\/[A-Za-z0-9._~-]+(?:\/[A-Za-z0-9._~-]+)*$/.test(next)) {
        formError.textContent = '入口必须以 / 开头，且只能包含字母、数字、点、下划线、波浪线、连字符。';
        formError.hidden = false;
        newPathInput.focus();
        return;
      }
      if (next === currentAdminPath) {
        formError.textContent = '新管理员入口不能与当前入口相同。';
        formError.hidden = false;
        newPathInput.focus();
        return;
      }
      if (!passwordInput.value) {
        formError.textContent = '请输入当前密码。';
        formError.hidden = false;
        passwordInput.focus();
        return;
      }
      if (codeRequired && !codeInput.value.trim()) {
        formError.textContent = '请输入两步验证码或恢复码。';
        formError.hidden = false;
        codeInput.focus();
        return;
      }
      setButtonBusy(submitBtn, true, '保存中…');
      const footerSubmit = modal.footerEl && modal.footerEl.querySelectorAll('button')[1];
      if (footerSubmit) setButtonBusy(footerSubmit, true, '保存中…');
      try {
        const res = await api('/api/admin/security/admin-path', {
          method: 'PUT',
          body: {
            current_path: currentAdminPath,
            new_path: next,
            password: passwordInput.value,
            code: codeInput.value.trim(),
          },
        });
        const savedPath = (res.data && res.data.path) || next;
        currentAdminPath = savedPath;
        adminPathCurrent.textContent = savedPath;
        adminPathBtn.disabled = true;
        adminPathMeta.textContent = '新入口已生效。当前标签页仍停留在旧地址，刷新后会返回 401。';
        adminPathSuccess.hidden = false;
        adminPathSuccess.replaceChildren(
          h('span', {}, '新的管理员入口：'),
          h('code', { class: 'mono' }, savedPath),
          linkButton('打开新入口', `${savedPath}/`, {
            variant: 'primary',
            size: 'sm',
            icon: 'external',
            target: '_self',
          }));
        modal.close();
        toast((res.data && res.data.warn) || '管理员入口已更新', res.data && res.data.warn ? 'error' : 'success');
      } catch (err) {
        formError.textContent = err.message;
        formError.hidden = false;
      } finally {
        setButtonBusy(submitBtn, false);
        if (footerSubmit) setButtonBusy(footerSubmit, false);
      }
    });
    window.setTimeout(() => newPathInput.focus(), 30);
  }

  loadAdminPath();

  function demoExperience() {
    return Boolean((state.me && state.me.demo) || state.demo);
  }

  function showDemoRestriction(message) {
    openModal({
      title: '演示站只读体验',
      size: 'sm',
      body: h('div', { class: 'demo-restriction' },
        h('span', { class: 'demo-restriction-x', 'aria-hidden': 'true' }, '✕'),
        h('p', {}, message)),
      footer: button('知道了', {
        variant: 'primary',
        onClick: () => { if (state.activeModal) state.activeModal.close(); },
      }),
    });
  }

  /* Password */
  const currentPassword = h('input', { class: 'input', type: 'password', autocomplete: 'current-password' });
  const newPassword = h('input', { class: 'input', type: 'password', autocomplete: 'new-password' });
  const confirmPassword = h('input', { class: 'input', type: 'password', autocomplete: 'new-password' });
  const passwordError = h('div', { class: 'form-error', role: 'alert', hidden: true });
  const passwordBtn = button('修改密码', { variant: 'secondary', icon: 'shield', type: 'submit' });
  const passwordForm = h('form', { class: 'form-stack', novalidate: true },
    passwordError,
    field('当前密码', currentPassword, { required: true }),
    field('新密码', newPassword, { required: true, hint: '至少 8 个字符，最多 72 字节（一个中文字符约占 3 字节）。' }),
    field('确认新密码', confirmPassword, { required: true }),
    h('div', { class: 'form-actions' }, passwordBtn));
  passwordForm.addEventListener('submit', async (event) => {
    event.preventDefault();
    if (demoExperience()) {
      showDemoRestriction('演示站无法修改密码。');
      return;
    }
    passwordError.hidden = true;
    if (newPassword.value.length < 8) {
      passwordError.textContent = '新密码至少需要 8 个字符。';
      passwordError.hidden = false;
      newPassword.focus();
      return;
    }
    if (new TextEncoder().encode(newPassword.value).length > 72) {
      passwordError.textContent = '新密码不能超过 72 字节（一个中文字符约占 3 字节）。';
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
    className: 'card-span-2',
  }));

  /* Two-factor authentication */
  const totpBody = h('div', { class: 'form-stack' }, loadingState('正在读取两步验证状态…'));
  const totpCard = sectionCard('两步验证', {
    description: '登录时除密码外再验证一次动态码，支持身份验证器 App。',
    body: totpBody,
    className: 'card-span-2',
  });
  accountGrid.append(totpCard);

  function badgeText(text, variant) {
    return h('span', { class: `badge badge-${variant}` }, text);
  }

  function formatSecret(secret) {
    return String(secret || '').replace(/(.{4})/g, '$1 ').trim();
  }

  function showRecoveryCodes(codes, notice) {
    const list = h('div', { class: 'recovery-codes' },
      ...(codes || []).map((code) => h('code', { class: 'mono' }, code)));
    const copyBtn = button('复制全部恢复码', {
      icon: 'copy',
      variant: 'secondary',
      onClick: async () => {
        const ok = await copyText((codes || []).join('\n'));
        toast(ok ? '恢复码已复制' : '复制失败，请手动保存', ok ? 'success' : 'error');
      },
    });
    openModal({
      title: '保存恢复码',
      size: 'md',
      body: h('div', { class: 'form-stack' },
        h('div', { class: 'notice notice-warning' }, svgIcon('alert-circle'),
          h('span', {}, notice || '恢复码只在此时显示一次。每枚恢复码可使用一次，请离线妥善保存。')),
        list,
        h('div', { class: 'form-actions' }, copyBtn)),
      footer: button('我已保存', {
        variant: 'primary',
        onClick: () => { if (state.activeModal) state.activeModal.close(); },
      }),
    });
  }

  function openVerifyCodeModal({ title, description, confirmText, submitLabel, onVerify }) {
    const codeInput = h('input', {
      class: 'input mono',
      type: 'text',
      autocomplete: 'one-time-code',
      placeholder: '动态验证码或恢复码',
      required: true,
      autofocus: true,
    });
    const content = h('div', { class: 'form-stack' },
      h('p', { class: 'muted' }, description),
      field('验证码', codeInput, { required: true, hint: '输入身份验证器中的动态码，或使用一枚恢复码。' }));
    return formModal({
      title,
      content,
      submitLabel: submitLabel || confirmText,
      danger: true,
      onSubmit: async () => {
        const code = codeInput.value.trim();
        if (!code) {
          codeInput.focus();
          throw new Error('请输入验证码或恢复码。');
        }
        await onVerify(code);
      },
    });
  }

  async function openTOTPSetup(pending) {
    if (demoExperience()) {
      showDemoRestriction('演示站无法设置 2FA。');
      return;
    }
    let data = pending || {};
    if (!pending) {
      const res = await api('/api/auth/2fa/setup', { method: 'POST' });
      data = res.data || {};
    }
    const secretText = h('code', { class: 'mono break-all' }, formatSecret(data.secret));
    const copySecret = button('复制密钥', {
      size: 'sm',
      icon: 'copy',
      onClick: async () => {
        const ok = await copyText(data.secret || '');
        toast(ok ? '密钥已复制' : '复制失败，请手动输入', ok ? 'success' : 'error');
      },
    });
    const qr = data.qr_data_url
      ? h('img', {
        class: 'totp-qr',
        src: data.qr_data_url,
        width: '200',
        height: '200',
        alt: '两步验证二维码',
      })
      : null;
    const codeInput = h('input', {
      class: 'input mono',
      type: 'text',
      inputmode: 'numeric',
      autocomplete: 'one-time-code',
      maxlength: '6',
      placeholder: '6 位验证码',
      required: true,
      autofocus: true,
    });
    const content = h('div', { class: 'form-stack' },
      h('p', { class: 'muted' }, data.qr_data_url
        ? '用身份验证器 App 扫描二维码，然后输入 App 中显示的 6 位验证码。'
        : '此前已生成密钥。请在身份验证器中手动添加下面的密钥，再输入当前验证码。'),
      qr,
      h('div', { class: 'totp-secret' },
        h('span', { class: 'field-label' }, '密钥'),
        h('div', { class: 'row-inline' }, secretText, copySecret)),
      field('验证码', codeInput, { required: true }));
    let recoveryCodes = null;
    const modal = formModal({
      title: '启用两步验证',
      content,
      submitLabel: '启用',
      size: 'md',
      onSubmit: async () => {
        const code = codeInput.value.trim();
        if (!/^\d{6}$/.test(code)) {
          throw new Error('请输入 6 位数字验证码。');
        }
        const res = await api('/api/auth/2fa/enable', { method: 'POST', body: { code } });
        recoveryCodes = (res.data && res.data.recovery_codes) || [];
        toast('两步验证已开启', 'success');
        loadTOTP();
      },
    });
    const originalClose = modal.modal.close;
    modal.modal.close = () => {
      originalClose();
      if (recoveryCodes && recoveryCodes.length) {
        const codes = recoveryCodes;
        recoveryCodes = null;
        window.setTimeout(() => showRecoveryCodes(codes), 120);
      }
    };
    return modal;
  }

  async function loadTOTP() {
    totpBody.replaceChildren(loadingState('正在读取两步验证状态…'));
    try {
      const res = await api('/api/auth/2fa');
      const data = res.data || {};
      const rows = [];
      if (data.enabled) {
        rows.push(h('div', { class: 'account-status' },
          badgeText('已启用', 'approved'),
          h('span', { class: 'muted small' }, `剩余 ${formatNumber(data.recovery_codes_remaining || 0)} 枚恢复码`)));
        rows.push(h('p', { class: 'muted' }, '每次登录都需要输入身份验证器中的动态验证码。请妥善保存恢复码，以免丢失设备后无法登录。'));
        rows.push(h('div', { class: 'form-actions' },
          button('重新生成恢复码', {
            icon: 'refresh',
            onClick: () => {
              if (demoExperience()) return showDemoRestriction('演示站无法设置 2FA。');
              openVerifyCodeModal({
                title: '重新生成恢复码',
                description: '验证当前身份后，旧的恢复码将立即失效。',
                submitLabel: '生成',
                onVerify: async (code) => {
                  const result = await api('/api/auth/2fa/recovery-codes', { method: 'POST', body: { code } });
                  const codes = (result.data && result.data.recovery_codes) || [];
                  window.setTimeout(() => showRecoveryCodes(codes, result.data && result.data.notice), 120);
                  toast('恢复码已重新生成', 'success');
                  loadTOTP();
                },
              });
            },
          }),
          button('关闭两步验证', {
            variant: 'danger',
            onClick: () => {
              if (demoExperience()) return showDemoRestriction('演示站无法设置 2FA。');
              openVerifyCodeModal({
                title: '关闭两步验证',
                description: '验证通过后将不再要求动态验证码，账号安全性会降低。',
                submitLabel: '关闭',
                onVerify: async (code) => {
                  await api('/api/auth/2fa/disable', { method: 'POST', body: { code } });
                  toast('两步验证已关闭', 'success');
                  loadTOTP();
                },
              });
            },
          })));
      } else if (data.pending) {
        rows.push(h('div', { class: 'account-status' }, badgeText('待完成', 'pending')));
        rows.push(h('p', { class: 'muted' }, '已生成两步验证密钥，但还没有完成验证。继续完成设置即可启用。'));
        rows.push(h('div', { class: 'form-actions' },
          button('继续设置', {
            variant: 'primary',
            icon: 'shield',
            onClick: () => {
              if (demoExperience()) return showDemoRestriction('演示站无法设置 2FA。');
              openTOTPSetup({ secret: data.secret, otpauth_url: data.otpauth_url }).catch((err) => toast(err.message, 'error'));
            },
          })));
      } else {
        rows.push(h('div', { class: 'account-status' }, badgeText('未启用', 'muted')));
        rows.push(h('p', { class: 'muted' }, '开启后，登录管理后台时除密码外还需要输入身份验证器生成的动态验证码。'));
        rows.push(h('div', { class: 'form-actions' },
          button('启用两步验证', {
            variant: 'primary',
            icon: 'shield',
            onClick: () => {
              if (demoExperience()) return showDemoRestriction('演示站无法设置 2FA。');
              openTOTPSetup().catch((err) => toast(err.message, 'error'));
            },
          })));
      }
      totpBody.replaceChildren(...rows);
    } catch (err) {
      totpBody.replaceChildren(errorState(err, loadTOTP));
    }
  }

  /* Passkeys */
  let passkeysExpanded = false;
  let sessionsExpanded = false;
  let keysExpanded = false;
  const passkeyBody = h('div', { class: 'session-list' }, loadingState('正在加载通行密钥…'));
  const addPasskeyBtn = button('添加通行密钥', {
    variant: 'primary',
    icon: 'key',
    size: 'sm',
    disabled: !passkeySupported(),
    title: passkeySupported() ? '添加通行密钥' : '需要 HTTPS 与支持 WebAuthn 的浏览器',
    onClick: () => openAddPasskey(),
  });
  const passkeyCard = sectionCard('通行密钥', {
    description: '用指纹、面容或系统 PIN 登录后台，免去输入密码。通行密钥与域名绑定。',
    actions: addPasskeyBtn,
    body: passkeyBody,
    className: 'card-span-2',
  });
  accountGrid.append(passkeyCard);
  if (demoExperience()) {
    passkeyBody.before(h('div', { class: 'notice' }, svgIcon('info'),
      h('span', {}, '演示站可以添加通行密钥；登录时仍保留密码方式，不会强制要求使用通行密钥。')));
  }

  function openAddPasskey() {
    const nameInput = h('input', {
      class: 'input',
      type: 'text',
      maxlength: '60',
      placeholder: '例如：MacBook 触控 ID',
      autofocus: true,
    });
    const nameField = field('通行密钥名称', nameInput, {
      required: true,
      hint: '用来说明这台设备，之后可在列表中识别。',
    });
    const content = h('div', { class: 'form-stack' },
      h('p', { class: 'muted' }, '点击继续后，浏览器会要求使用指纹、面容或安全密钥确认。'),
      nameField);
    return formModal({
      title: '添加通行密钥',
      content,
      submitLabel: '继续',
      onSubmit: async () => {
        const name = nameInput.value.trim();
        if (!name) {
          setFieldError(nameField, '请填写名称。');
          throw new Error('请填写名称。');
        }
        try {
          const begin = await api('/api/auth/passkeys/register/begin', { method: 'POST', body: { name } });
          const payload = begin.data || {};
          const credential = await createPasskey(payload.options);
          await api('/api/auth/passkeys/register/finish', {
            method: 'POST',
            body: {
              challenge_id: payload.challenge_id,
              credential: credentialToJSON(credential),
            },
          });
          toast('通行密钥已添加', 'success');
          loadPasskeys();
        } catch (err) {
          throw new Error(passkeyErrorMessage(err));
        }
      },
    });
  }

  function openRenamePasskey(passkey) {
    const nameInput = h('input', { class: 'input', type: 'text', maxlength: '60', value: passkey.name || '' });
    const nameField = field('名称', nameInput, { required: true });
    return formModal({
      title: '重命名通行密钥',
      content: h('div', { class: 'form-stack' }, nameField),
      onSubmit: async () => {
        const name = nameInput.value.trim();
        if (!name) {
          setFieldError(nameField, '请填写名称。');
          throw new Error('请填写名称。');
        }
        await api(`/api/auth/passkeys/${encodeURIComponent(passkey.id)}`, {
          method: 'PUT',
          body: { name },
        });
        toast('名称已更新', 'success');
        loadPasskeys();
      },
    });
  }

  async function loadPasskeys() {
    passkeyBody.replaceChildren(loadingState('正在加载通行密钥…'));
    try {
      const res = await api('/api/auth/passkeys');
      const items = Array.isArray(res.data) ? res.data : [];
      if (!items.length) {
        passkeyBody.replaceChildren(emptyState({
          icon: 'key',
          title: '还没有通行密钥',
          description: passkeySupported()
            ? '添加后可以在登录页直接使用指纹或面容登录。'
            : '当前浏览器或访问方式不支持通行密钥，请使用 HTTPS 访问后再试。',
          action: passkeySupported() ? button('添加通行密钥', {
            variant: 'primary',
            icon: 'key',
            onClick: () => openAddPasskey(),
          }) : null,
        }));
        return;
      }
      collapsibleList(passkeyBody, items, {
        limit: 4,
        unit: '个通行密钥',
        expanded: passkeysExpanded,
        onToggle: (value) => { passkeysExpanded = value; },
        renderItem: (passkey) => h('div', { class: 'session-row' },
          h('span', { class: 'session-icon' }, svgIcon('key')),
          h('div', { class: 'session-info' },
            h('div', { class: 'session-name' },
              h('span', { class: 'row-title', title: passkey.name || '未命名通行密钥' }, passkey.name || '未命名通行密钥')),
            h('div', { class: 'row-sub' },
              `添加于 ${formatDate(passkey.created_at)} · ${passkey.last_used_at ? `最近使用 ${formatRelative(passkey.last_used_at)}` : '尚未使用'}`)),
          h('div', { class: 'row-actions' },
            rowAction('edit', '重命名', () => openRenamePasskey(passkey)),
            rowAction('trash', '删除通行密钥', async (event) => {
              const ok = await confirmDialog({
                title: '删除通行密钥',
                message: `确定删除「${passkey.name || '该通行密钥'}」吗？删除后这台设备将无法再用它登录。`,
                confirmText: '删除',
              });
              if (!ok) return;
              setButtonBusy(event.currentTarget, true, '删除中…');
              try {
                await api(`/api/auth/passkeys/${encodeURIComponent(passkey.id)}`, { method: 'DELETE' });
                toast('通行密钥已删除', 'success');
                loadPasskeys();
              } catch (err) {
                toast(err.message, 'error');
                setButtonBusy(event.currentTarget, false);
              }
            }))),
      });
    } catch (err) {
      passkeyBody.replaceChildren(errorState(err, loadPasskeys));
    }
  }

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
    className: 'card-span-2',
  });
  if (!demoExperience()) accountGrid.append(sessionsCard);

  async function loadSessions() {
    sessionsBody.replaceChildren(loadingState('正在加载登录设备…'));
    try {
      const sessionsRes = await api('/api/auth/sessions');
      const sessions = Array.isArray(sessionsRes.data) ? sessionsRes.data : [];
      if (!sessions.length) {
        sessionsBody.replaceChildren(h('p', { class: 'muted' }, '没有活跃的登录会话。'));
        return;
      }
      const ordered = sessions.slice().sort((a, b) => {
        if (Boolean(a.current) !== Boolean(b.current)) return a.current ? -1 : 1;
        return Number(b.last_seen_at || 0) - Number(a.last_seen_at || 0);
      });
      collapsibleList(sessionsBody, ordered, {
        limit: 4,
        unit: '台设备',
        expanded: sessionsExpanded,
        onToggle: (value) => { sessionsExpanded = value; },
        renderItem: (session) => {
          const profile = identifyDevice({ name: session.name, userAgent: session.user_agent });
          const displayName = profile.label || session.name || '未知设备';
          const titleText = session.user_agent ? `${displayName}\n${session.user_agent}` : displayName;
          const meta = `${session.ip || '未知 IP'} · 最近活动 ${formatRelative(session.last_seen_at)} · 登录于 ${formatDateTime(session.created_at)}`;
          const removeBtn = rowAction('trash', '注销该设备', async (event) => {
            if (demoExperience()) {
              showDemoRestriction('演示站无法注销登录设备。');
              return;
            }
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
          });

          return h('div', { class: `session-row ${session.current ? 'is-current' : ''}`.trim() },
            h('span', { class: 'session-icon' }, deviceGlyph(profile)),
            h('div', { class: 'session-info' },
              h('div', { class: 'session-name' },
                h('span', { class: 'row-title', title: titleText }, displayName),
                session.current ? h('span', { class: 'badge badge-approved' }, '当前设备') : null),
              h('div', { class: 'row-sub', title: meta }, meta)),
            removeBtn);
        },
      });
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
    className: 'card-span-2',
  });
  if (!demoExperience()) accountGrid.append(keysCard);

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
      collapsibleList(keysBody, keys, {
        limit: 4,
        unit: '个 API Key',
        expanded: keysExpanded,
        onToggle: (value) => { keysExpanded = value; },
        renderItem: (key) => h('div', { class: 'key-row' },
          h('div', { class: 'key-info' },
            h('div', { class: 'key-name' },
              h('span', { class: 'row-title', title: key.name }, key.name),
              h('span', { class: `badge badge-${key.scope === 'write' ? 'published' : 'muted'}` },
                key.scope === 'write' ? '读写' : '只读')),
            h('div', { class: 'row-sub' }, h('code', { class: 'mono' }, `${key.prefix}…`)),
            h('div', { class: 'row-sub' },
              `创建于 ${formatDate(key.created_at)} · ${key.last_used_at ? `最近使用 ${formatRelative(key.last_used_at)}` : '从未使用'}`)),
          rowAction('trash', '删除 API Key', async (event) => {
            if (demoExperience()) {
              showDemoRestriction('演示站无法删除 API Key。');
              return;
            }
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
          })),
      });
    } catch (err) {
      keysBody.replaceChildren(errorState(err, loadKeys));
    }
  }

  function openCreateKey() {
    if (demoExperience()) {
      showDemoRestriction('演示站无法创建 API Key。');
      return;
    }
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
  const systemGrid = h('div', { class: 'settings-grid' });
  systemGrid.append(sectionCard('系统信息', {
    description: '当前构建和运行环境。',
    className: 'card-span-2',
    body: h('div', { class: 'system-info' }, info, links),
  }));

  if (!demo) {
    if (system.update_enabled === false) {
      systemGrid.append(sectionCard('版本与更新', {
        description: '当前构建未启用更新检查。',
        body: h('p', { class: 'muted' }, '如需检查 GitHub Releases，请在服务端开启更新检查。'),
        className: 'card-span-2',
      }));
    } else {
      systemGrid.append(updatePanel(undefined));
    }

    systemGrid.append(buildBackupRestoreCard(system));
  }

  systemGrid.append(autoBackupPanel({ demo }));

  const systemPanel = h('div', { class: 'settings-tab-panel', hidden: true }, systemGrid);

  accountGrid.append(siteFormCard('IP 黑名单', '被列入的访客无法访问公开站点和 API。每行一个 IP 或 CIDR。', [
    field('黑名单', blockedIPsInput, { hint: '支持 IPv4、IPv6 和 CIDR；修改后立即生效。' }),
  ], '黑名单已保存', { className: 'card-span-2' }));

  const allTabItems = [
    { key: 'general', label: '基本设置', panel: generalPanel },
    { key: 'posts', label: '文章设置', panel: postsPanel },
    { key: 'comments', label: '评论设置', panel: commentsPanel },
    { key: 'seo', label: 'SEO 设置', panel: seoPanel },
    { key: 'redirects', label: '跳转管理', panel: redirectsPanel, onActivate: () => redirectsApi.load() },
    { key: 'linkchecks', label: '链接检查', panel: linkChecksPanel, onActivate: () => loadLinkChecks() },
    { key: 'stats', label: '数据统计', panel: statsPanel },
    { key: 'security', label: '安全设置', panel: securityPanel },
    { key: 'notify', label: '通知设置', panel: notifyPanel },
    { key: 'system', label: '系统', panel: systemPanel },
  ];
  if (!demo) {
    allTabItems.push({ key: 'transfer', label: '导入导出', panel: transferPanelEl });
  }
  const tabItems = demo ? allTabItems.filter((item) => item.key !== 'notify') : allTabItems;
  const tabBar = h('div', { class: 'settings-tabs', role: 'tablist', 'aria-label': '设置分类' });
  const tabPanels = h('div', { class: 'settings-tab-panels' });
  let activeTab = 0;
  const tabButtons = [];
  function settingsTabHash(key) {
    return `#/settings?tab=${encodeURIComponent(key)}`;
  }
  function activateTab(index, { syncHash = true } = {}) {
    activeTab = index;
    tabButtons.forEach((btn, i) => {
      btn.classList.toggle('is-active', i === index);
      btn.setAttribute('aria-selected', i === index ? 'true' : 'false');
      btn.tabIndex = i === index ? 0 : -1;
    });
    tabItems.forEach((item, i) => { item.panel.hidden = i !== index; });
    if (tabItems[index] && typeof tabItems[index].onActivate === 'function') {
      tabItems[index].onActivate();
    }
    if (syncHash) {
      const nextHash = settingsTabHash(tabItems[index].key);
      if (location.hash !== nextHash) history.replaceState(null, '', nextHash);
    }
    const activeButton = tabButtons[index];
    if (activeButton && tabBar.scrollWidth > tabBar.clientWidth) {
      activeButton.scrollIntoView({ block: 'nearest', inline: 'center', behavior: motionBehavior() });
    }
  }
  tabItems.forEach((item, i) => {
    const btn = h('button', {
      class: 'settings-tab', type: 'button', role: 'tab',
      onClick: () => activateTab(i),
      onKeydown: (event) => {
        if (event.key !== 'ArrowRight' && event.key !== 'ArrowLeft') return;
        event.preventDefault();
        const next = (activeTab + (event.key === 'ArrowRight' ? 1 : -1) + tabItems.length) % tabItems.length;
        activateTab(next);
        tabButtons[next].focus();
      },
    }, item.label);
    tabButtons.push(btn);
    tabBar.append(btn);
    tabPanels.append(item.panel);
  });
  const requestedTab = query ? query.get('tab') : '';
  const initialTab = tabItems.findIndex((item) => item.key === requestedTab);
  activateTab(initialTab >= 0 ? initialTab : 0, { syncHash: false });

  const root = h('div', { class: 'page-stack settings-page' },
    demoExperience()
      ? h('div', { class: 'notice notice-warning' }, svgIcon('info'),
        h('span', {}, '演示站为只读体验：站点设置不可修改，通知设置不开放，系统页的自动备份仅只读展示；密码和两步验证会被限制，通行密钥仍可正常添加。'))
      : null,
    tabBar, tabPanels);

  if (!demoExperience()) {
    loadSessions();
    loadKeys();
  }
  loadTOTP();
  loadPasskeys();
  return root;
}

/* ------------------------------------------------------------------ */
/* Theme settings                                                      */
/* ------------------------------------------------------------------ */

function themeSettingControl(spec, value) {
  const type = String(spec.type || 'text');
  if (type === 'boolean') {
    const control = checkboxField(spec.label, Boolean(value), { hint: spec.help || '' });
    return { spec, kind: 'boolean', control, wrap: control };
  }
  if (type === 'select') {
    const select = h('select', { class: 'input' },
      ...(Array.isArray(spec.options) ? spec.options : []).map((opt) => option(
        String(opt.value), String(opt.label || opt.value), String(opt.value) === String(value ?? ''))));
    return { spec, kind: 'select', control: select, wrap: field(spec.label, select, { hint: spec.help || '' }) };
  }
  if (type === 'textarea') {
    const area = h('textarea', {
      class: 'input', rows: 4,
      maxlength: spec.max_length ? String(spec.max_length) : undefined,
      placeholder: spec.placeholder || '',
    }, value == null ? '' : String(value));
    return { spec, kind: 'text', control: area, wrap: field(spec.label, area, { hint: spec.help || '' }) };
  }
  const input = h('input', {
    class: 'input',
    type: type === 'number' ? 'number' : (type === 'url' ? 'url' : 'text'),
    value: value == null ? '' : String(value),
    placeholder: spec.placeholder || '',
    min: spec.min == null ? undefined : String(spec.min),
    max: spec.max == null ? undefined : String(spec.max),
    step: type === 'number' ? (spec.integer ? '1' : 'any') : undefined,
    maxlength: spec.max_length ? String(spec.max_length) : undefined,
    spellcheck: type === 'url' ? 'false' : undefined,
    autocomplete: 'off',
  });
  let hint = spec.help || '';
  if (spec.unit) hint = hint ? `${hint} 单位：${spec.unit}` : `单位：${spec.unit}`;
  return { spec, kind: type === 'number' ? 'number' : 'text', control: input, wrap: field(spec.label, input, { hint }) };
}

function themeSettingValue(control) {
  if (control.kind === 'boolean') return control.control.control.checked;
  if (control.kind === 'number') {
    const raw = control.control.value.trim();
    if (raw === '') throw new Error(`请填写「${control.spec.label}」。`);
    const value = Number(raw);
    if (!Number.isFinite(value)) throw new Error(`「${control.spec.label}」必须是数字。`);
    return value;
  }
  return control.control.value.trim();
}

export async function themeSettingsPage({ ctx, embedded = false } = {}) {
  const demo = Boolean(state.demo || (state.me && state.me.demo));
  let payload;
  try {
    const res = await api('/api/admin/theme-settings');
    payload = res.data || {};
  } catch (err) {
    if (err && (err.code === 'theme_not_found' || err.status === 404)) {
      return h('div', { class: 'page-stack' }, sectionCard('主题设置', {
        description: '主题设置由当前启用的主题提供。',
        body: emptyState({
          icon: 'sun',
          title: '尚未启用主题',
          description: '请先安装并启用一个主题，再配置主题设置。',
        }),
      }));
    }
    return h('div', { class: 'page-stack' }, errorState(err, () => ctx && ctx.reload && ctx.reload()));
  }
  const theme = payload.theme || {};
  const groups = Array.isArray(payload.groups) ? payload.groups : [];

  const themeBody = h('div', { class: 'theme-body' },
    h('div', { class: 'theme-title-row' },
      h('h3', { class: 'theme-name' }, theme.name || theme.id || '未知主题'),
      h('span', { class: 'chip chip-accent' }, '当前使用')),
    h('p', { class: 'theme-desc' }, theme.description || '该主题没有提供描述。'),
    h('p', { class: 'theme-meta' },
      `v${theme.version || '1.0.0'}`,
      theme.author ? ` · ${theme.author}` : '',
      theme.id ? ` · ${theme.id}` : ''));
  const header = sectionCard('当前主题', {
    description: '这里的设置只作用于当前启用的主题。切换主题后，各主题的设置会分别保留。',
    actions: linkButton('主题管理', '#/themes', { icon: 'sun' }),
    body: themeBody,
  });

  const cards = groups.map((group) => {
    const controls = (Array.isArray(group.fields) ? group.fields : [])
      .map((spec) => themeSettingControl(spec, spec.value));
    if (!controls.length) return null;
    if (demo) {
      for (const control of controls) {
        const el = control.kind === 'boolean' ? control.control.control : control.control;
        if (el) el.disabled = true;
      }
    }
    const error = h('div', { class: 'form-error', role: 'alert', hidden: true });
    const save = button('保存设置', { variant: 'primary', icon: 'check', type: 'submit', disabled: demo });
    const form = h('form', { class: 'form-stack', novalidate: true, onSubmit: async (event) => {
      event.preventDefault();
      error.hidden = true;
      let values;
      try {
        values = {};
        for (const control of controls) values[control.spec.key] = themeSettingValue(control);
      } catch (err) {
        error.textContent = err.message;
        error.hidden = false;
        return;
      }
      setButtonBusy(save, true, '保存中…');
      try {
        const out = await api('/api/admin/theme-settings', {
          method: 'PUT',
          body: { theme_id: theme.id, values },
        });
        // Reflect server-side normalization in the visible controls.
        const savedGroups = (out.data && out.data.groups) || [];
        for (const savedGroup of savedGroups) {
          for (const savedField of savedGroup.fields || []) {
            const control = controls.find((item) => item.spec.key === savedField.key);
            if (!control) continue;
            if (control.kind === 'boolean') control.control.control.checked = Boolean(savedField.value);
            else control.control.value = savedField.value == null ? '' : String(savedField.value);
          }
        }
        toast('主题设置已保存', 'success');
        setButtonBusy(save, false);
        flashButtonSuccess(save, '已保存', 1100);
      } catch (err) {
        error.textContent = err.message;
        error.hidden = false;
        toast(err.message, 'error');
      } finally {
        if (!save.classList.contains('is-success')) setButtonBusy(save, false);
      }
    } },
      error,
      ...controls.map((control) => control.wrap),
      h('div', { class: 'form-actions' }, save));
    return sectionCard(embedded ? `主题设置 · ${group.label || '未命名分组'}` : (group.label || '主题设置'), {
      description: group.description || '',
      body: form,
      className: 'theme-settings-group',
    });
  }).filter(Boolean);

  if (!cards.length) {
    cards.push(sectionCard('主题设置', {
      description: '该主题没有声明可配置项。',
      body: emptyState({
        icon: 'sliders',
        title: '没有主题设置',
        description: '主题作者可以在 theme.json 的 settings 字段中声明配置表单。',
      }),
    }));
  }

  return h('div', { class: 'page-stack' }, embedded ? null : header,
    demo && !embedded ? h('div', { class: 'notice notice-warning' }, svgIcon('info'),
      h('span', {}, '演示站的主题设置只读，不能修改。')) : null,
    ...cards);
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
    subtitle: '站点、内容、安全与通知',
    nav: 'settings',
    render: settingsPage,
  },
];
