/* Mote admin — navigation groups and links. */

import {
  api, state, h, svgIcon, button, field, setFieldError, checkboxField, toast,
  confirmDialog, formModal, emptyState, iconPreview, faviconFor, safeHref,
  formatNumber, isHttpUrl,
} from './core.js?v=0.9.10';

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

function describeIcon(name, url, icon) {
  if (String(icon || '').trim()) return '自定义图标';
  if (faviconFor(url)) return '站点 favicon';
  return '名称首字徽标';
}

function isValidNavUrl(value) {
  const url = String(value || '').trim();
  if (!url) return false;
  if (isHttpUrl(url)) return true;
  return url.startsWith('/') && !url.startsWith('//');
}

export async function navPage({ ctx }) {
  const res = await api('/api/admin/nav');
  const groups = Array.isArray(res.data) ? res.data : [];
  const demo = Boolean(state.demo || (state.me && state.me.demo));
  const expanded = new Map();
  for (const group of groups) expanded.set(group.id, !group.collapsed);
  let reorderLocked = false;

  const root = h('div', { class: 'page-stack' });
  const toolbar = h('div', { class: 'toolbar card' },
    h('div', { class: 'toolbar-filters' },
      h('span', { class: 'toolbar-count' }, `共 ${formatNumber(groups.length)} 个分组`)),
    h('div', { class: 'toolbar-actions' },
      button('刷新', { icon: 'refresh', size: 'sm', onClick: () => ctx.reload() }),
      button('新建分组', {
        variant: 'primary',
        icon: 'plus',
        disabled: demo,
        title: demo ? '演示站为只读体验' : '',
        onClick: () => openGroupModal(null),
      })));
  root.append(toolbar);
  root.append(h('div', { class: demo ? 'notice notice-warning' : 'notice' },
    svgIcon('info'),
    h('span', {},
      demo
        ? '演示站的导航页为只读体验，数据每小时重置。'
        : '图标显示优先级：自定义图标 → 站点 favicon → 名称首字徽标。使用每行右侧的上移 / 下移按钮调整顺序。')));

  const list = h('div', { class: 'nav-groups' });
  root.append(list);

  function render() {
    if (!groups.length) {
      list.replaceChildren(emptyState({
        icon: 'compass',
        title: '还没有导航分组',
        description: demo ? '演示站暂不提供导航分组编辑。' : '创建第一个分组，然后向其中添加常用站点链接。',
        action: demo ? null : button('新建分组', { variant: 'primary', icon: 'plus', onClick: () => openGroupModal(null) }),
      }));
      return;
    }
    list.replaceChildren(...groups.map((group, index) => renderGroup(group, index)));
  }

  function renderGroup(group, index) {
    const isOpen = Boolean(expanded.get(group.id));
    const items = Array.isArray(group.items) ? group.items : [];
    const toggle = h('button', {
      type: 'button',
      class: 'nav-group-toggle',
      'aria-label': `${isOpen ? '收起' : '展开'}分组「${group.name}」`,
      'aria-expanded': String(isOpen),
      title: isOpen ? '收起分组' : '展开分组',
      onClick: () => {
        expanded.set(group.id, !isOpen);
        render();
      },
    },
    h('span', { class: `chevron ${isOpen ? 'is-open' : ''}` }, svgIcon('chevron-right')));

    const headings = h('div', { class: 'nav-group-headings' },
      h('div', { class: 'nav-group-name' }, group.name),
      h('div', { class: 'nav-group-meta' },
        `/${group.slug}`,
        h('span', { class: 'dot-sep', 'aria-hidden': 'true' }, '·'),
        `${items.length} 个链接`,
        group.collapsed ? h('span', { class: 'badge badge-muted' }, '默认折叠') : null));

    const addBtn = iconAction('plus', `向「${group.name}」添加链接`, () => openItemModal({ group }), { variant: 'secondary', disabled: demo });
    const editBtn = iconAction('edit', '编辑分组', () => openGroupModal(group), { disabled: demo });
    const upBtn = iconAction('up', '上移分组', () => moveGroup(index, -1), { disabled: demo || index === 0 });
    const downBtn = iconAction('down', '下移分组', () => moveGroup(index, 1), { disabled: demo || index === groups.length - 1 });
    const deleteBtn = iconAction('trash', '删除分组', async () => {
      const ok = await confirmDialog({
        title: '删除导航分组',
        message: items.length
          ? `确定删除分组「${group.name}」吗？其中的 ${items.length} 个链接也会被删除。`
          : `确定删除分组「${group.name}」吗？`,
        confirmText: '删除',
      });
      if (!ok) return;
      try {
        await api(`/api/admin/nav/groups/${encodeURIComponent(group.id)}`, { method: 'DELETE' });
        toast('分组已删除', 'success');
        ctx.reload();
      } catch (err) {
        toast(err.message, 'error');
      }
    }, { disabled: demo });

    const itemRows = items.length
      ? items.map((item, itemIndex) => renderItem(group, item, itemIndex))
      : h('div', { class: 'nav-empty' },
        h('span', { class: 'muted' }, '该分组还没有链接。'),
        button('添加链接', {
          size: 'sm',
          icon: 'plus',
          disabled: demo,
          onClick: () => openItemModal({ group }),
        }));

    return h('article', { class: `nav-group card ${isOpen ? 'is-open' : ''}` },
      h('div', { class: 'nav-group-top' },
        toggle,
        headings,
        h('div', { class: 'nav-group-actions' }, addBtn, editBtn, upBtn, downBtn, deleteBtn)),
      isOpen
        ? h('div', { class: 'nav-group-body' },
          group.description ? h('p', { class: 'nav-group-desc' }, group.description) : null,
          h('div', { class: 'nav-item-list' }, itemRows))
        : null);
  }

  function renderItem(group, item, itemIndex) {
    const href = safeHref(item.url);
    const external = href.startsWith('http');
    const urlNode = href
      ? h('a', {
        class: 'nav-item-url',
        href,
        title: item.url,
        target: external ? '_blank' : undefined,
        rel: external ? 'noopener noreferrer' : undefined,
      }, item.url)
      : h('span', { class: 'nav-item-url' }, item.url || '未填写链接');

    const upBtn = iconAction('up', '上移链接', () => moveItem(group, itemIndex, -1), {
      disabled: demo || itemIndex === 0,
    });
    const downBtn = iconAction('down', '下移链接', () => moveItem(group, itemIndex, 1), {
      disabled: demo || itemIndex === (group.items || []).length - 1,
    });

    return h('div', { class: 'nav-item-row' },
      iconPreview(item, 'md'),
      h('div', { class: 'nav-item-info' },
        h('div', { class: 'nav-item-name-line' },
          h('span', { class: 'nav-item-name' }, item.name),
          item.description ? h('span', { class: 'nav-item-desc' }, item.description) : null),
        urlNode),
      h('div', { class: 'nav-item-actions' },
        iconAction('edit', '编辑链接', () => openItemModal({ group, item }), { disabled: demo }),
        upBtn,
        downBtn,
        iconAction('trash', '删除链接', async () => {
          const ok = await confirmDialog({
            title: '删除导航链接',
            message: `确定删除链接「${item.name}」吗？`,
            confirmText: '删除',
          });
          if (!ok) return;
          try {
            await api(`/api/admin/nav/items/${encodeURIComponent(item.id)}`, { method: 'DELETE' });
            toast('链接已删除', 'success');
            ctx.reload();
          } catch (err) {
            toast(err.message, 'error');
          }
        }, { disabled: demo })));
  }

  async function submitReorder(nextGroups, itemIds) {
    if (demo) {
      toast('演示站的导航页为只读体验', 'info');
      return;
    }
    if (reorderLocked) return;
    reorderLocked = true;
    try {
      await api('/api/admin/nav/reorder', {
        method: 'POST',
        body: {
          group_ids: nextGroups.map((group) => group.id),
          item_ids: itemIds,
        },
      });
      toast('排序已更新', 'success');
      ctx.reload();
    } catch (err) {
      reorderLocked = false;
      toast(err.message, 'error');
    }
  }

  function moveGroup(index, delta) {
    const target = index + delta;
    if (target < 0 || target >= groups.length) return;
    const next = groups.slice();
    [next[index], next[target]] = [next[target], next[index]];
    submitReorder(next, []);
  }

  function moveItem(group, index, delta) {
    const items = (group.items || []).slice();
    const target = index + delta;
    if (target < 0 || target >= items.length) return;
    [items[index], items[target]] = [items[target], items[index]];
    submitReorder(groups, items.map((item) => item.id));
  }

  function openGroupModal(group) {
    if (demo) {
      toast('演示站的导航页为只读体验', 'info');
      return;
    }
    const editing = Boolean(group);
    const nameInput = h('input', {
      class: 'input',
      type: 'text',
      value: group ? group.name : '',
      maxlength: '60',
      required: true,
    });
    const nameField = field('名称', nameInput, { required: true });
    const slugInput = h('input', {
      class: 'input mono',
      type: 'text',
      value: group ? group.slug : '',
      placeholder: '留空自动生成',
    });
    const descInput = h('textarea', {
      class: 'input',
      rows: 3,
      maxlength: '500',
      placeholder: '可选，会显示在前台分组标题下方。',
    }, group ? group.description || '' : '');
    const collapsedField = checkboxField('前台默认折叠此分组', Boolean(group && group.collapsed), {
      hint: '访客打开导航页时，该分组默认收起。',
    });

    const content = h('div', { class: 'form-stack' },
      nameField,
      field('Slug', slugInput, { hint: '分组的 URL 片段，留空自动生成。' }),
      field('描述', descInput),
      collapsedField);

    return formModal({
      title: editing ? '编辑分组' : '新建分组',
      content,
      onSubmit: async () => {
        const name = nameInput.value.trim();
        if (!name) {
          setFieldError(nameField, '请输入分组名称。');
          throw new Error('请填写分组名称。');
        }
        try {
          await api(
            editing ? `/api/admin/nav/groups/${encodeURIComponent(group.id)}` : '/api/admin/nav/groups',
            {
              method: editing ? 'PUT' : 'POST',
              body: {
                name,
                slug: slugInput.value.trim(),
                description: descInput.value.trim(),
                collapsed: collapsedField.control.checked,
              },
            });
          toast(editing ? '分组已更新' : '分组已创建', 'success');
        } catch (err) {
          toast(err.message, 'error');
          throw err;
        }
        ctx.reload();
      },
    });
  }

  function openItemModal({ group = null, item = null }) {
    if (demo) {
      toast('演示站的导航页为只读体验', 'info');
      return;
    }
    const editing = Boolean(item);
    if (!groups.length) {
      toast('请先创建导航分组', 'error');
      return;
    }
    const groupSelect = h('select', { class: 'input', 'aria-label': '所属分组' },
      groups.map((entry) => option(
        String(entry.id),
        entry.name,
        item ? entry.id === item.group_id : group ? entry.id === group.id : entry.id === groups[0].id,
      )));

    const nameInput = h('input', {
      class: 'input',
      type: 'text',
      value: item ? item.name : '',
      maxlength: '60',
      required: true,
      placeholder: '例如：GitHub',
    });
    const nameField = field('名称', nameInput, { required: true });
    const urlInput = h('input', {
      class: 'input',
      type: 'text',
      value: item ? item.url : '',
      placeholder: 'https://github.com 或 /about',
    });
    const urlField = field('链接地址', urlInput, { required: true, hint: '支持 http(s) 链接或站内 / 路径。' });
    const iconInput = h('input', {
      class: 'input',
      type: 'text',
      value: item ? item.icon || '' : '',
      placeholder: 'emoji、短文本、https://… 或 /assets/icon.svg',
    });
    const descInput = h('input', {
      class: 'input',
      type: 'text',
      value: item ? item.description || '' : '',
      maxlength: '200',
      placeholder: '可选的一句介绍',
    });

    const previewHost = h('span', { class: 'icon-preview-slot' });
    const kindLabel = h('span', { class: 'muted small' });
    const previewRow = h('div', { class: 'icon-preview-row' },
      previewHost,
      h('div', { class: 'icon-preview-copy' },
        h('strong', {}, '图标实时预览'),
        kindLabel,
        h('span', { class: 'muted small' }, '留空图标时，将自动尝试站点 favicon，再退回名称首字。')));

    const syncPreview = () => {
      const model = {
        name: nameInput.value,
        url: urlInput.value,
        icon: iconInput.value,
      };
      previewHost.replaceChildren(iconPreview(model, 'lg'));
      kindLabel.textContent = describeIcon(model.name, model.url, model.icon);
    };
    for (const input of [nameInput, urlInput, iconInput]) {
      input.addEventListener('input', syncPreview);
    }
    syncPreview();

    const content = h('div', { class: 'form-stack' },
      field('所属分组', groupSelect),
      h('div', { class: 'form-grid' },
        nameField,
        field('图标', iconInput, { hint: '自定义图标优先；文字或 emoji 直接显示。' })),
      urlField,
      field('描述', descInput),
      previewRow);

    return formModal({
      title: editing ? '编辑链接' : '添加链接',
      content,
      onSubmit: async () => {
        const name = nameInput.value.trim();
        const url = urlInput.value.trim();
        if (!name) {
          setFieldError(nameField, '请输入链接名称。');
          throw new Error('请填写链接名称。');
        }
        if (!isValidNavUrl(url)) {
          setFieldError(urlField, '请输入有效的 http(s) 链接或站内 / 路径。');
          throw new Error('链接地址格式不正确。');
        }
        setFieldError(urlField, '');
        const body = {
          group_id: Number(groupSelect.value),
          name,
          url,
          icon: iconInput.value.trim(),
          description: descInput.value.trim(),
        };
        try {
          await api(
            editing ? `/api/admin/nav/items/${encodeURIComponent(item.id)}` : '/api/admin/nav/items',
            { method: editing ? 'PUT' : 'POST', body });
          toast(editing ? '链接已更新' : '链接已添加', 'success');
        } catch (err) {
          toast(err.message, 'error');
          throw err;
        }
        ctx.reload();
      },
    });
  }

  render();
  return root;
}

export const navRoutes = [
  { path: ['nav'], title: '导航', subtitle: '管理导航分组、链接与图标', nav: 'nav', render: navPage },
];
