/* Mote admin — primary site menu. */

import {
  api, h, svgIcon, button, field, setFieldError, checkboxField, toast,
  confirmDialog, formModal, emptyState, formatNumber,
} from './core.js?v=0.9.12';

const TYPE_LABELS = {
  system: '系统页面',
  custom: '自定义链接',
};

const MAX_ITEMS = 12;
const MAX_CHILDREN = 20;

function option(value, label, selected = false) {
  return h('option', { value, selected }, label);
}

function iconAction(icon, label, onClick, { disabled = false, variant = 'ghost' } = {}) {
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

function isExternal(url) {
  return /^https?:\/\//i.test(String(url || ''));
}

function isValidMenuURL(value) {
  const url = String(value || '').trim();
  if (!url) return false;
  if (isExternal(url)) {
    try {
      const parsed = new URL(url);
      return (parsed.protocol === 'http:' || parsed.protocol === 'https:') && Boolean(parsed.hostname);
    } catch {
      return false;
    }
  }
  return url.startsWith('/') && !url.startsWith('//') && !url.startsWith('/\\');
}

export async function menuPage({ ctx }) {
  const res = await api('/api/admin/menu');
  const data = res.data || {};
  let items = Array.isArray(data.items) ? data.items : [];
  const defaults = data.defaults || {};
  const system = Array.isArray(data.system) ? data.system : [];
  const demo = Boolean(data.demo);
  let dirty = false;
  let saving = false;

  const root = h('div', { class: 'page-stack menu-editor' });
  const countLabel = h('span', { class: 'toolbar-count' });
  const saveBtn = button('保存更改', {
    variant: 'primary',
    icon: 'check',
    disabled: true,
    onClick: save,
  });
  const discardBtn = button('撤销更改', {
    icon: 'refresh',
    disabled: true,
    onClick: () => ctx.reload(),
  });
  const addCustomBtn = button('添加自定义链接', {
    variant: 'secondary',
    icon: 'plus',
    disabled: demo,
    onClick: () => openItemModal({ item: null, parent: null }),
  });
  const addSystemBtn = button('添加系统页面', {
    icon: 'plus',
    disabled: demo,
    onClick: openSystemModal,
  });

  root.append(h('div', { class: 'toolbar card' },
    h('div', { class: 'toolbar-filters' }, countLabel),
    h('div', { class: 'toolbar-actions' },
      button('刷新', { icon: 'refresh', size: 'sm', onClick: () => ctx.reload() }),
      addSystemBtn,
      addCustomBtn)));

  if (demo) {
    root.append(h('div', { class: 'notice notice-warning' },
      svgIcon('info'),
      h('span', {}, '演示站的菜单为只读体验，数据每小时重置。')));
  } else {
    root.append(h('div', { class: 'notice' },
      svgIcon('info'),
      h('span', {}, `首页固定为第一个菜单项，不可隐藏。系统页面的链接由程序固定，只能修改名称、顺序和显隐；自定义链接可以放在主菜单或作为二级菜单。最多 ${MAX_ITEMS} 个主菜单项，每项最多 ${MAX_CHILDREN} 个子项。`)));
  }

  const list = h('div', { class: 'menu-list' });
  const footer = h('div', { class: 'menu-savebar' },
    h('span', { class: 'menu-savebar-hint' }, '修改会保存到当前站点配置。'),
    h('div', { class: 'toolbar-actions' }, discardBtn, saveBtn));
  root.append(list, footer);

  function markDirty() {
    dirty = true;
    saveBtn.disabled = demo || saving;
    discardBtn.disabled = demo || saving;
    renderFooter();
  }

  function renderFooter() {
    footer.hidden = demo;
    saveBtn.disabled = demo || saving || !dirty;
    discardBtn.disabled = demo || saving || !dirty;
    saveBtn.querySelector('.btn-label').textContent = saving ? '保存中…' : '保存更改';
  }

  function render() {
    const atItemLimit = items.length >= MAX_ITEMS;
    addSystemBtn.disabled = demo || atItemLimit;
    addCustomBtn.disabled = demo || atItemLimit;
    countLabel.textContent = `共 ${formatNumber(items.length)} / ${MAX_ITEMS} 个主菜单项`;
    renderFooter();
    if (!items.length) {
      list.replaceChildren(emptyState({
        icon: 'menu',
        title: '主菜单还是空的',
        description: '首页会自动保留，添加系统页面或自定义链接来组成主菜单。',
        action: demo ? null : button('添加系统页面', { variant: 'primary', icon: 'plus', onClick: openSystemModal }),
      }));
      return;
    }
    list.replaceChildren(...items.map((item, index) => renderItem(item, index)));
  }

  function renderItem(item, index) {
    const children = Array.isArray(item.children) ? item.children : [];
    const isHome = item.key === 'home';
    const defaultName = defaults[item.key] || '';
    const name = item.name || defaultName || item.url || '未命名';
    const badges = [
      h('span', { class: `badge badge-${item.type === 'system' ? 'read' : 'muted'}` }, TYPE_LABELS[item.type] || item.type),
      isHome ? h('span', { class: 'badge badge-write' }, '固定首页') : null,
      item.hidden ? h('span', { class: 'badge badge-muted' }, '已隐藏') : null,
      children.length ? h('span', { class: 'badge badge-muted' }, `${children.length} 个子项`) : null,
    ].filter(Boolean);

    const actions = demo ? [] : [
      iconAction('edit', '编辑菜单项', () => openItemModal({ item, parent: null })),
      iconAction('up', '上移', () => moveItem(index, -1), { disabled: index <= 1 || isHome }),
      iconAction('down', '下移', () => moveItem(index, 1), { disabled: isHome || index === items.length - 1 }),
      iconAction('trash', '删除菜单项', () => removeItem(index), { disabled: isHome }),
    ];

    const childList = children.length
      ? h('div', { class: 'menu-children' }, ...children.map((child, childIndex) => renderChild(item, child, childIndex)))
      : null;

    return h('article', { class: `menu-row card ${item.hidden ? 'is-hidden' : ''}` },
      h('div', { class: 'menu-row-main' },
        h('span', { class: 'menu-row-index', 'aria-hidden': 'true' }, String(index + 1).padStart(2, '0')),
        h('div', { class: 'menu-row-info' },
          h('div', { class: 'menu-row-name' }, name, badges),
          h('div', { class: 'menu-row-url' },
            h('code', {}, item.url || '/'),
            item.type === 'system' ? h('span', { class: 'menu-row-note' }, `系统键 ${item.key || ''}`) : null)),
        h('div', { class: 'menu-row-actions' },
          !demo && item.type === 'custom' && children.length < MAX_CHILDREN
            ? button('添加子项', {
              size: 'sm',
              icon: 'plus',
              onClick: () => openItemModal({ item: null, parent: item }),
            })
            : null,
          actions)),
      childList);
  }

  function renderChild(parent, child, index) {
    const actions = demo ? [] : [
      iconAction('edit', '编辑子项', () => openItemModal({ item: child, parent })),
      iconAction('up', '上移子项', () => moveChild(parent, index, -1), { disabled: index === 0 }),
      iconAction('down', '下移子项', () => moveChild(parent, index, 1), { disabled: index === (parent.children || []).length - 1 }),
      iconAction('trash', '删除子项', () => removeChild(parent, index)),
    ];
    return h('div', { class: 'menu-child-row' },
      h('span', { class: 'menu-child-branch', 'aria-hidden': 'true' }, '└'),
      h('div', { class: 'menu-row-info' },
        h('div', { class: 'menu-row-name' }, child.name || child.url || '未命名',
          child.hidden ? h('span', { class: 'badge badge-muted' }, '已隐藏') : null),
        h('div', { class: 'menu-row-url' }, h('code', {}, child.url || '/'))),
      h('div', { class: 'menu-row-actions' }, actions));
  }

  function moveItem(index, delta) {
    const target = index + delta;
    if (target < 0 || target >= items.length) return;
    if (index === 0 || target === 0) return;
    const next = items.slice();
    [next[index], next[target]] = [next[target], next[index]];
    items = next;
    markDirty();
    render();
  }

  function moveChild(parent, index, delta) {
    const children = parent.children || [];
    const target = index + delta;
    if (target < 0 || target >= children.length) return;
    const next = children.slice();
    [next[index], next[target]] = [next[target], next[index]];
    parent.children = next;
    markDirty();
    render();
  }

  async function removeItem(index) {
    const item = items[index];
    const ok = await confirmDialog({
      title: '删除菜单项',
      message: item.type === 'system'
        ? `确定从主菜单移除「${item.name || defaults[item.key] || item.key}」吗？之后仍可通过“添加系统页面”找回。`
        : `确定删除「${item.name || item.url}」及其子项吗？`,
      confirmText: '删除',
    });
    if (!ok) return;
    items.splice(index, 1);
    markDirty();
    render();
  }

  async function removeChild(parent, index) {
    const child = (parent.children || [])[index];
    const ok = await confirmDialog({
      title: '删除子菜单项',
      message: `确定删除「${child.name || child.url}」吗？`,
      confirmText: '删除',
    });
    if (!ok) return;
    parent.children.splice(index, 1);
    markDirty();
    render();
  }

  function openSystemModal() {
    if (items.length >= MAX_ITEMS) {
      toast(`主菜单最多 ${MAX_ITEMS} 项`, 'info');
      return;
    }
    const used = new Set(items.filter((item) => item.type === 'system').map((item) => item.key));
    const available = system.filter((entry) => !used.has(entry.key));
    if (!available.length) {
      toast('所有系统页面都已在主菜单中', 'info');
      return;
    }
    const sel = h('select', { class: 'input' },
      ...available.map((entry) => option(entry.key, `${entry.name} · ${entry.url}`)));
    formModal({
      title: '添加系统页面',
      size: 'sm',
      content: field('系统页面', sel, { hint: '系统页面的链接固定，添加后可以修改显示名称。' }),
      submitLabel: '添加',
      onSubmit: ({ close }) => {
        const entry = available.find((row) => row.key === sel.value) || available[0];
        items.push({ key: entry.key, type: 'system', name: entry.name, url: entry.url, target: '_self', hidden: false });
        markDirty();
        render();
        close();
      },
    });
  }

  function openItemModal({ item, parent }) {
    if (parent && parent.type !== 'custom') {
      toast('系统页面不能添加子项', 'info');
      return;
    }
    const isNew = !item;
    if (isNew && !parent && items.length >= MAX_ITEMS) {
      toast(`主菜单最多 ${MAX_ITEMS} 项`, 'info');
      return;
    }
    if (isNew && parent && (parent.children || []).length >= MAX_CHILDREN) {
      toast(`每个菜单项最多 ${MAX_CHILDREN} 个子项`, 'info');
      return;
    }
    const isSystem = Boolean(item && item.type === 'system');
    const nameInput = h('input', {
      class: 'input',
      type: 'text',
      value: item ? item.name || '' : '',
      maxlength: '24',
      placeholder: isSystem ? (defaults[item.key] || '') : '例如：关于',
      autofocus: true,
    });
    const urlInput = h('input', {
      class: 'input',
      type: 'text',
      value: item ? item.url || '' : '',
      maxlength: '500',
      placeholder: 'https://example.com 或 /about',
      readonly: isSystem,
    });
    const targetSelect = h('select', { class: 'input', disabled: isSystem },
      option('_self', '当前窗口', !item || item.target !== '_blank'),
      option('_blank', '新窗口', Boolean(item && item.target === '_blank')));
    const hiddenInput = checkboxField('在导航中隐藏', Boolean(item && item.hidden), {
      hint: parent ? '隐藏后不会出现在二级菜单中，但仍保留配置。' : '隐藏后不会出现在主菜单中，但仍保留配置。',
    });
    if (item && item.key === 'home') {
      hiddenInput.control.disabled = true;
      hiddenInput.querySelector('.switch-hint').textContent = '首页固定显示，不能隐藏。';
    }

    const nameField = field('显示名称', nameInput, {
      required: !isSystem,
      hint: isSystem ? `留空时使用默认名称「${defaults[item.key] || ''}」。` : '',
    });
    const urlField = field('链接地址', urlInput, {
      required: !isSystem,
      hint: isSystem ? '系统页面的链接由程序固定。' : '支持站内路径（/about）或完整的 http(s) 链接。',
    });

    const content = h('div', { class: 'form-grid' },
      h('div', { class: 'field-span-2' }, nameField),
      isSystem ? h('div', { class: 'field-span-2' }, urlField) : urlField,
      isSystem ? null : field('打开方式', targetSelect),
      h('div', { class: 'field-span-2' }, hiddenInput));

    formModal({
      title: isNew ? (parent ? `添加「${parent.name || parent.url}」的子项` : '添加自定义链接') : '编辑菜单项',
      content,
      submitLabel: isNew ? '添加' : '保存',
      onSubmit: ({ close, showError }) => {
        const name = nameInput.value.trim();
        const url = urlInput.value.trim();
        if (!isSystem) {
          if (!name) {
            setFieldError(nameField, '请填写显示名称。');
            nameInput.focus();
            throw new Error('请填写显示名称。');
          }
          if (!isValidMenuURL(url)) {
            setFieldError(urlField, '请填写以 / 开头的站内路径或完整的 http(s) 链接。');
            urlInput.focus();
            throw new Error('链接地址格式不正确。');
          }
        }
        const next = {
          key: item ? item.key : '',
          type: isSystem ? 'system' : 'custom',
          name,
          url: isSystem ? item.url : url,
          target: targetSelect.value === '_blank' ? '_blank' : '_self',
          hidden: hiddenInput.control.checked,
          children: item && Array.isArray(item.children) ? item.children : [],
        };
        if (isSystem) next.url = item.url;
        if (parent) {
          parent.children = Array.isArray(parent.children) ? parent.children : [];
          const at = item ? parent.children.indexOf(item) : -1;
          if (at >= 0) parent.children[at] = next;
          else parent.children.push(next);
        } else if (isNew) {
          items.push(next);
        } else {
          const at = items.indexOf(item);
          if (at >= 0) items[at] = next;
          else items.push(next);
        }
        markDirty();
        render();
        close();
      },
    });
  }

  async function save() {
    if (saving || demo) return;
    saving = true;
    renderFooter();
    try {
      const out = await api('/api/admin/menu', { method: 'PUT', body: { items } });
      const saved = out.data || {};
      items = Array.isArray(saved.items) ? saved.items : items;
      dirty = false;
      toast('菜单已保存', 'success');
      render();
    } catch (err) {
      toast(err.message || '保存失败', 'error');
    } finally {
      saving = false;
      renderFooter();
    }
  }

  render();
  return root;
}

export const menuRoutes = [
  {
    path: ['menu'],
    title: '菜单',
    subtitle: '编排站点主导航、二级菜单与显示顺序',
    nav: 'menu',
    render: menuPage,
  },
];
