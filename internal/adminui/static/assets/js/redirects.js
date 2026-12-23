/* Mote admin — redirect rule management panel (settings tab). */

import {
  api, h, svgIcon, button, field, setFieldError, toast, confirmDialog, formModal,
  emptyState, errorState, loadingState, pagination, formatDateTime, formatNumber,
  textInput, labelTable,
} from './core.js?v=1.0.4';

export function createRedirectsPanel({ readOnly = false } = {}) {
  let page = 1;
  let query = '';
  let loaded = false;
  let loadSeq = 0;
  let items = [];
  let meta = {};

  const searchInput = h('input', {
    class: 'input input-sm',
    type: 'search',
    placeholder: '搜索源路径或目标路径…',
    'aria-label': '搜索跳转规则',
    autocomplete: 'off',
  });
  const clearFilterBtn = button('清除筛选', {
    size: 'sm',
    variant: 'ghost',
    icon: 'refresh',
    onClick: () => {
      query = '';
      searchInput.value = '';
      load(1);
    },
  });
  clearFilterBtn.hidden = true;
  const searchForm = h('form', { class: 'filter-form', role: 'search' },
    searchInput,
    button('搜索', { size: 'sm', icon: 'search', type: 'submit' }),
    clearFilterBtn);
  searchForm.addEventListener('submit', (event) => {
    event.preventDefault();
    query = searchInput.value.trim();
    load(1);
  });

  const countEl = h('span', { class: 'toolbar-count' }, '共 0 条规则');
  const addBtn = button('新增规则', {
    variant: 'primary',
    icon: 'plus',
    disabled: readOnly,
    title: readOnly ? '演示站为只读体验' : undefined,
    onClick: () => openRedirectModal(null),
  });

  const toolbar = h('div', { class: 'toolbar card' },
    h('div', { class: 'toolbar-filters' }, searchForm),
    h('div', { class: 'toolbar-actions' }, countEl, addBtn));

  const notice = h('div', { class: 'notice notice-info' },
    svgIcon('info'),
    h('div', {},
      '修改文章或页面的别名后，系统会自动生成 301 跳转，旧链接会跳转到新地址。自动生成的规则也会列在下方，可随时编辑或删除。'));

  const listHost = h('div', { class: 'redirects-list' }, loadingState('正在加载…'));

  const root = h('div', { class: 'page-stack redirects-panel' }, toolbar, notice, listHost);

  function updateCount() {
    const total = Number(meta.total || items.length || 0);
    countEl.textContent = `共 ${formatNumber(total)} 条规则`;
    clearFilterBtn.hidden = !query;
  }

  function renderEmpty() {
    const filtered = Boolean(query);
    listHost.replaceChildren(emptyState({
      icon: 'link',
      title: filtered ? '没有符合条件的跳转规则' : '还没有跳转规则',
      description: filtered
        ? '试试更换关键词，或清除筛选查看全部规则。'
        : '修改文章或页面别名会自动生成规则；也可以手动添加旧路径到新路径的 301 跳转。',
      action: filtered
        ? button('清除筛选', {
          icon: 'refresh',
          onClick: () => {
            query = '';
            searchInput.value = '';
            load(1);
          },
        })
        : (readOnly ? null : button('新增规则', {
          variant: 'primary',
          icon: 'plus',
          onClick: () => openRedirectModal(null),
        })),
    }));
  }

  function renderList() {
    updateCount();
    if (!items.length) {
      renderEmpty();
      return;
    }
    const table = h('table', { class: 'data-table' },
      h('thead', {},
        h('tr', {},
          h('th', { scope: 'col' }, '源路径'),
          h('th', { scope: 'col' }, '目标路径'),
          h('th', { scope: 'col' }, '类型'),
          h('th', { scope: 'col', class: 'num' }, '命中次数'),
          h('th', { scope: 'col' }, '最近命中'),
          h('th', { scope: 'col', class: 'actions-col' }, '操作'))),
      h('tbody', {}, items.map((item) => {
        const editBtn = button('', {
          icon: 'edit',
          variant: 'ghost',
          size: 'sm',
          title: readOnly ? '演示站为只读体验' : '编辑跳转规则',
          ariaLabel: readOnly ? '演示站为只读体验' : '编辑跳转规则',
          disabled: readOnly,
          onClick: () => openRedirectModal(item),
        });
        const deleteBtn = button('', {
          icon: 'trash',
          variant: 'ghost',
          size: 'sm',
          title: readOnly ? '演示站为只读体验' : '删除跳转规则',
          ariaLabel: readOnly ? '演示站为只读体验' : '删除跳转规则',
          disabled: readOnly,
          onClick: () => removeRedirect(item),
        });
        return h('tr', {},
          h('td', {}, h('div', { class: 'redirect-path-cell' },
            h('code', { class: 'mono' }, item.source || ''))),
          h('td', {}, h('div', { class: 'redirect-path-cell' },
            h('code', { class: 'mono' }, item.target || ''))),
          h('td', {}, item.auto
            ? h('span', { class: 'badge badge-published' }, '自动生成')
            : h('span', { class: 'badge badge-muted' }, '手动')),
          h('td', { class: 'num' }, formatNumber(item.hits || 0)),
          h('td', { class: 'nowrap muted' }, item.last_hit_at ? formatDateTime(item.last_hit_at) : '—'),
          h('td', { class: 'actions-col' }, h('div', { class: 'cell-actions' }, editBtn, deleteBtn)));
      })));
    labelTable(table);
    const pager = pagination(meta, (target) => load(target));
    listHost.replaceChildren(
      h('div', { class: 'card' }, h('div', { class: 'table-wrap' }, table)),
      ...(pager ? [pager] : []));
  }

  async function load(targetPage = 1) {
    page = Math.max(1, Number(targetPage) || 1);
    const seq = ++loadSeq;
    if (!loaded) {
      listHost.replaceChildren(loadingState('正在加载…'));
    }
    const params = new URLSearchParams({ page: String(page), limit: '20' });
    if (query) params.set('q', query);
    try {
      const res = await api(`/api/admin/redirects?${params.toString()}`);
      if (seq !== loadSeq) return;
      loaded = true;
      items = Array.isArray(res.data) ? res.data : [];
      meta = res.meta && res.meta.pagination ? res.meta.pagination : {};
      if (!items.length && page > 1 && Number(meta.total_pages) > 0 && page > Number(meta.total_pages)) {
        return load(Number(meta.total_pages));
      }
      renderList();
    } catch (err) {
      if (seq !== loadSeq) return;
      updateCount();
      listHost.replaceChildren(errorState(err, () => load(page)));
    }
  }

  function openRedirectModal(redirect) {
    if (readOnly) return;
    const isEdit = Boolean(redirect);
    const sourceInput = textInput(redirect ? redirect.source : '', {
      placeholder: '/old-path',
      autocomplete: 'off',
      spellcheck: 'false',
    });
    const targetInput = textInput(redirect ? redirect.target : '', {
      placeholder: '/new-path',
      autocomplete: 'off',
      spellcheck: 'false',
    });
    const sourceField = field('源路径（旧地址）', sourceInput, {
      hint: '以 / 开头的站内路径，例如 /old-post；不含域名、查询参数或锚点。',
      required: true,
    });
    const targetField = field('目标路径（新地址）', targetInput, {
      hint: '以 / 开头的站内路径，例如 /new-post；不能与源路径相同或形成循环。',
      required: true,
    });
    const content = h('div', { class: 'form-stack' },
      isEdit && redirect.auto
        ? h('div', { class: 'notice notice-info' }, svgIcon('info'),
          h('div', {}, '这是系统根据别名变更自动生成的规则，仍可编辑或删除；删除后旧链接将不再跳转。'))
        : null,
      sourceField,
      targetField);

    formModal({
      title: isEdit ? '编辑跳转规则' : '新增跳转规则',
      content,
      submitLabel: isEdit ? '保存修改' : '创建规则',
      cancelLabel: '取消',
      onSubmit: async () => {
        const source = sourceInput.value.trim();
        const target = targetInput.value.trim();
        setFieldError(sourceField, '');
        setFieldError(targetField, '');
        if (!source) {
          setFieldError(sourceField, '请输入源路径。');
          sourceInput.focus();
          throw new Error('请输入源路径。');
        }
        if (!target) {
          setFieldError(targetField, '请输入目标路径。');
          targetInput.focus();
          throw new Error('请输入目标路径。');
        }
        if (!source.startsWith('/') || /\s/.test(source)) {
          setFieldError(sourceField, '源路径格式不正确');
          sourceInput.focus();
          throw new Error('源路径格式不正确');
        }
        if (!target.startsWith('/') || /\s/.test(target)) {
          setFieldError(targetField, '目标路径格式不正确');
          targetInput.focus();
          throw new Error('目标路径格式不正确');
        }
        const url = isEdit
          ? `/api/admin/redirects/${encodeURIComponent(redirect.id)}`
          : '/api/admin/redirects';
        try {
          await api(url, {
            method: isEdit ? 'PUT' : 'POST',
            body: { source, target },
          });
        } catch (err) {
          const code = err && err.code;
          if (code === 'invalid_source' || code === 'reserved_source' || code === 'source_conflict' || code === 'redirect_exists') {
            setFieldError(sourceField, err.message);
            sourceInput.focus();
          } else if (code === 'invalid_target' || code === 'self_redirect' || code === 'redirect_cycle') {
            setFieldError(targetField, err.message);
            targetInput.focus();
          }
          toast(err.message, 'error');
          throw err;
        }
        toast(isEdit ? '跳转规则已更新' : '跳转规则已创建', 'success');
        await load(isEdit ? page : 1);
      },
    });
    window.setTimeout(() => sourceInput.focus(), 0);
  }

  async function removeRedirect(item) {
    if (readOnly) return;
    const ok = await confirmDialog({
      title: '删除跳转规则',
      message: '确定删除这条跳转规则吗？删除后该源路径将不再跳转。',
      confirmText: '删除',
      danger: true,
    });
    if (!ok) return;
    try {
      await api(`/api/admin/redirects/${encodeURIComponent(item.id)}`, { method: 'DELETE' });
      toast('跳转规则已删除', 'success');
      const nextPage = items.length === 1 && page > 1 ? page - 1 : page;
      await load(nextPage);
    } catch (err) {
      toast(err.message, 'error');
    }
  }

  return {
    el: root,
    load: () => load(page),
  };
}
