/* Mote admin — content management pages: posts, categories, tags, moments, pages. */

import {
  api, h, svgIcon, button, linkButton, field, setFieldError, checkboxField,
  toast, confirmDialog, formModal, emptyState, pagination, formatDate,
  formatDateTime, formatNumber, statusBadge, statusLabel, setButtonBusy,
  tsToLocalInput, localInputToTs, errorBox, isHttpUrl,
} from './core.js';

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

function parseImages(value) {
  return String(value || '')
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter(Boolean);
}

function parseTags(value) {
  return String(value || '')
    .split(/[,，]/)
    .map((tag) => tag.trim())
    .filter(Boolean);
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
  const status = query.get('status') || '';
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

      const deleteBtn = rowAction('trash', '删除文章', async () => {
        const ok = await confirmDialog({
          title: '删除文章',
          message: `确定删除《${post.title || '无标题'}》吗？该操作不可撤销。`,
          confirmText: '删除',
        });
        if (!ok) return;
        try {
          await api(`/api/admin/posts/${encodeURIComponent(post.id)}`, { method: 'DELETE' });
          toast('文章已删除', 'success');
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

  root.append(h('div', { class: 'card' }, h('div', { class: 'table-wrap' }, table)));
  const pager = pagination(meta, (target) => navigate(postsHash({ page: target, status, q })));
  if (pager) root.append(pager);
  return root;
}

function parsePostForm({
  titleField, titleInput, slugInput, excerptField, excerptInput, contentInput,
  coverInput, categorySelect, tagsInput, statusSelect, publishedInput,
  pinnedInput, commentsInput,
}) {
  setFieldError(titleField, '');
  setFieldError(excerptField, '');

  const title = titleInput.value.trim();
  if (!title) {
    setFieldError(titleField, '请输入文章标题。');
    titleInput.focus();
    throw new Error('请填写文章标题。');
  }
  if (Array.from(title).length > 200) {
    setFieldError(titleField, '标题不能超过 200 个字符。');
    titleInput.focus();
    throw new Error('标题过长。');
  }
  const excerpt = excerptInput.value.trim();
  if (Array.from(excerpt).length > 500) {
    setFieldError(excerptField, '摘要不能超过 500 个字符。');
    excerptInput.focus();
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
    pinned: pinnedInput.checked,
    allow_comments: commentsInput.checked,
    published_at: localInputToTs(publishedInput.value),
  };
}

export async function postEditorPage({ params, ctx }) {
  const editing = Boolean(params.id);
  const postId = editing ? params.id : null;

  const [categoriesRes, postRes] = await Promise.all([
    api('/api/admin/categories'),
    editing ? api(`/api/admin/posts/${encodeURIComponent(postId)}`) : Promise.resolve(null),
  ]);
  const categories = Array.isArray(categoriesRes.data) ? categoriesRes.data : [];
  let post = postRes ? postRes.data : null;
  if (editing && !post) throw new Error('文章不存在或已被删除。');

  const titleInput = h('input', {
    class: 'input input-lg',
    type: 'text',
    value: post ? post.title : '',
    placeholder: '输入一个清晰、具体的标题',
    maxlength: '200',
    required: true,
  });
  const titleField = field('标题', titleInput, { required: true });

  const slugInput = h('input', {
    class: 'input mono',
    type: 'text',
    value: post ? post.slug : '',
    placeholder: '留空则根据标题自动生成',
  });

  const excerptInput = h('textarea', {
    class: 'input',
    rows: 3,
    placeholder: '显示在列表与分享卡片中的简短摘要，留空则自动截取正文。',
    maxlength: '500',
  }, post ? post.excerpt || '' : '');
  const excerptField = field('摘要', excerptInput, { hint: '建议 80–160 字，留空由服务端自动生成。' });

  const contentInput = h('textarea', {
    class: 'input code-area',
    rows: 22,
    spellcheck: 'false',
    placeholder: '使用 Markdown 编写正文…',
  }, post ? post.content || '' : '');
  const contentCounter = h('span', { class: 'counter' });
  attachCounter(contentInput, contentCounter);
  const contentField = field('正文', contentInput, { hint: '支持 Markdown 语法；内容以纯文本保存，不会在后台执行渲染。' });

  const coverInput = h('input', {
    class: 'input',
    type: 'text',
    value: post ? post.cover || '' : '',
    placeholder: 'https://example.com/cover.jpg 或 /media/…',
  });

  const categorySelect = h('select', { class: 'input' },
    option('', '未分类', !post || !post.category_id),
    categories.map((cat) => option(String(cat.id), cat.name, Boolean(post && post.category_id === cat.id))));
  if (!categories.length) {
    categorySelect.disabled = true;
  }

  const tagsInput = h('input', {
    class: 'input',
    type: 'text',
    value: post && Array.isArray(post.tags) ? post.tags.map((tag) => tag.name).join(', ') : '',
    placeholder: '例如：Go, 自托管, 教程',
  });

  const statusSelect = h('select', { class: 'input' },
    option('draft', '草稿', !post || post.status === 'draft'),
    option('published', '已发布', Boolean(post && post.status === 'published')));

  const publishedInput = h('input', {
    class: 'input',
    type: 'datetime-local',
    value: post ? tsToLocalInput(post.published_at) : '',
  });

  const pinnedInput = h('input', { type: 'checkbox', checked: Boolean(post && post.pinned) });
  const commentsInput = h('input', { type: 'checkbox', checked: !post || post.allow_comments !== false });

  const createdInfo = post
    ? h('dl', { class: 'info-list compact' },
      h('div', { class: 'info-item' }, h('dt', {}, '创建时间'), h('dd', {}, formatDateTime(post.created_at))),
      h('div', { class: 'info-item' }, h('dt', {}, '最后更新'), h('dd', {}, formatDateTime(post.updated_at))),
      h('div', { class: 'info-item' }, h('dt', {}, '浏览数'), h('dd', {}, formatNumber(post.views || 0))))
    : null;

  const mainCard = h('div', { class: 'card' },
    h('div', { class: 'card-body' },
      h('div', { class: 'form-stack' },
        titleField,
        h('div', { class: 'form-grid' },
          field('Slug', slugInput, { hint: '用于文章链接，留空自动生成。' }),
          field('封面图 URL', coverInput, { hint: '支持 http(s) 或站内路径。' })),
        excerptField,
        h('div', { class: 'field' },
          h('div', { class: 'field-label-row' },
            h('label', { class: 'field-label', for: contentInput.id }, '正文'),
            contentCounter),
          contentInput,
          h('p', { class: 'field-hint' }, '支持 Markdown 语法；内容以纯文本保存，不会在后台执行渲染。')))));

  const sideColumn = h('aside', { class: 'editor-side' },
    h('div', { class: 'card' },
      h('div', { class: 'card-header' }, h('h3', { class: 'card-title' }, '发布设置')),
      h('div', { class: 'card-body form-stack' },
        field('状态', statusSelect),
        field('发布时间', publishedInput, { hint: '留空表示使用保存时刻；可设置未来时间。' }),
        field('分类', categorySelect, { hint: categories.length ? '' : '暂无分类，可先在分类页面创建。' }),
        field('标签', tagsInput, { hint: '使用英文逗号或中文逗号分隔。' }),
        h('div', { class: 'field' },
          h('label', { class: 'checkbox-line' }, pinnedInput, h('span', {}, '置顶文章')),
          h('label', { class: 'checkbox-line' }, commentsInput, h('span', {}, '允许评论'))))),
    createdInfo
      ? h('div', { class: 'card' },
        h('div', { class: 'card-header' }, h('h3', { class: 'card-title' }, '文章信息')),
        h('div', { class: 'card-body' }, createdInfo))
      : null);

  const saveState = h('span', { class: 'save-state' }, editing ? '已保存' : '尚未保存');
  const topSaveBtn = button('保存文章', { variant: 'primary', icon: 'check', type: 'submit' });
  const deleteBtn = editing
    ? button('删除', { variant: 'danger', icon: 'trash', onClick: handleDelete })
    : null;

  const topbar = h('div', { class: 'editor-bar' },
    h('div', { class: 'editor-bar-left' },
      h('a', { class: 'btn btn-ghost btn-sm', href: '#/posts' }, svgIcon('arrow-left'), h('span', {}, '返回列表')),
      saveState),
    h('div', { class: 'editor-bar-right' }, deleteBtn, topSaveBtn));

  const bottomSaveBtn = button('保存文章', { variant: 'primary', icon: 'check', type: 'submit' });
  const footer = h('div', { class: 'editor-footer' },
    h('span', { class: 'muted small' }, '快捷键：⌘ / Ctrl + S 保存'),
    h('div', { class: 'editor-bar-right' }, bottomSaveBtn));

  const pageError = errorBox('');
  pageError.hidden = true;

  const form = h('form', { class: 'editor-form', novalidate: true },
    pageError, topbar, h('div', { class: 'editor-layout' }, mainCard, sideColumn), footer);

  let dirty = false;
  const markDirty = () => {
    if (dirty) return;
    dirty = true;
    saveState.textContent = '有未保存的修改';
    saveState.className = 'save-state is-dirty';
  };
  form.addEventListener('input', markDirty);
  form.addEventListener('change', markDirty);

  async function handleDelete() {
    const ok = await confirmDialog({
      title: '删除文章',
      message: `确定删除《${post ? post.title : titleInput.value || '无标题'}》吗？该操作不可撤销。`,
      confirmText: '删除',
    });
    if (!ok) return;
    try {
      await api(`/api/admin/posts/${encodeURIComponent(postId)}`, { method: 'DELETE' });
      toast('文章已删除', 'success');
      location.hash = '#/posts';
    } catch (err) {
      toast(err.message, 'error');
    }
  }

  async function saveArticle() {
    pageError.hidden = true;
    let body;
    try {
      body = parsePostForm({
        titleField, titleInput, slugInput, excerptField, excerptInput, contentInput,
        coverInput, categorySelect, tagsInput, statusSelect, publishedInput,
        pinnedInput, commentsInput,
      });
    } catch (err) {
      if (err.message) toast(err.message, 'error');
      return;
    }

    setButtonBusy(topSaveBtn, true, '保存中…');
    setButtonBusy(bottomSaveBtn, true, '保存中…');
    try {
      const res = await api(
        editing ? `/api/admin/posts/${encodeURIComponent(postId)}` : '/api/admin/posts',
        { method: editing ? 'PUT' : 'POST', body });
      toast(editing ? '文章已保存' : '文章已创建', 'success');
      if (!editing) {
        location.hash = `#/posts/edit/${encodeURIComponent(res.data.id)}`;
        return;
      }
      post = res.data;
      slugInput.value = post.slug || '';
      publishedInput.value = tsToLocalInput(post.published_at);
      dirty = false;
      saveState.textContent = '已保存';
      saveState.className = 'save-state is-saved';
    } catch (err) {
      pageError.textContent = err.message;
      pageError.hidden = false;
      pageError.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
      toast(err.message, 'error');
    } finally {
      setButtonBusy(topSaveBtn, false);
      setButtonBusy(bottomSaveBtn, false);
    }
  }

  form.addEventListener('submit', (event) => {
    event.preventDefault();
    saveArticle();
  });
  form.addEventListener('keydown', (event) => {
    if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 's') {
      event.preventDefault();
      saveArticle();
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

  root.append(h('div', { class: 'card' }, h('div', { class: 'table-wrap' }, table)));
  return root;
}

/* ------------------------------------------------------------------ */
/* Moments                                                             */
/* ------------------------------------------------------------------ */

function openMomentModal(moment, ctx) {
  const contentInput = h('textarea', {
    class: 'input',
    rows: 6,
    maxlength: '2000',
    placeholder: '这一刻的想法…',
  }, moment ? moment.content || '' : '');
  const counter = h('span', { class: 'counter' });
  attachCounter(contentInput, counter, 2000);

  const imagesInput = h('textarea', {
    class: 'input mono',
    rows: 5,
    placeholder: '每行一个图片 URL\nhttps://example.com/a.jpg\n/media/2025/01/b.png',
  }, moment && Array.isArray(moment.images) ? moment.images.join('\n') : '');

  const statusSelect = h('select', { class: 'input' },
    option('published', '已发布', !moment || moment.status === 'published'),
    option('draft', '草稿', Boolean(moment && moment.status === 'draft')));

  const content = h('div', { class: 'form-stack' },
    h('div', { class: 'field' },
      h('div', { class: 'field-label-row' },
        h('label', { class: 'field-label', for: contentInput.id }, '内容'),
        counter),
      contentInput,
      h('p', { class: 'field-hint' }, '纯文本内容，支持换行，最多 2000 字。')),
    field('图片', imagesInput, { hint: '每行一个 URL，最多 9 张；支持 http(s) 或站内路径。' }),
    field('状态', statusSelect));

  return formModal({
    title: moment ? '编辑瞬间' : '发布瞬间',
    size: 'lg',
    content,
    submitLabel: moment ? '保存' : '发布',
    onSubmit: async () => {
      const text = contentInput.value.trim();
      const images = parseImages(imagesInput.value);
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
    return h('article', { class: 'card moment-card' },
      h('div', { class: 'moment-head' },
        h('div', { class: 'moment-head-main' },
          statusBadge(moment.status),
          h('span', { class: 'muted small' }, formatDateTime(moment.created_at))),
        h('div', { class: 'cell-actions' },
          rowAction('edit', '编辑瞬间', () => openMomentModal(moment, ctx)),
          rowAction('trash', '删除瞬间', async () => {
            const ok = await confirmDialog({
              title: '删除瞬间',
              message: '确定删除这条瞬间吗？该操作不可撤销。',
              confirmText: '删除',
            });
            if (!ok) return;
            try {
              await api(`/api/admin/moments/${encodeURIComponent(moment.id)}`, { method: 'DELETE' });
              toast('瞬间已删除', 'success');
              ctx.reload();
            } catch (err) {
              toast(err.message, 'error');
            }
          }))),
      moment.content ? h('p', { class: 'moment-content' }, moment.content) : null,
      images.length
        ? h('div', { class: 'moment-images' }, images.map((src) => h('a', {
          class: 'moment-thumb',
          href: src,
          target: '_blank',
          rel: 'noopener noreferrer',
        }, h('img', { src, alt: '', loading: 'lazy' }))))
        : null,
      h('div', { class: 'moment-foot muted small' },
        `最后更新 ${formatDateTime(moment.updated_at)}`));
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
  attachCounter(contentInput, counter);

  const content = h('div', { class: 'form-stack' },
    titleField,
    h('div', { class: 'form-grid' },
      field('Slug', slugInput, { hint: '用于页面链接，留空自动生成。' }),
      field('状态', statusSelect)),
    h('div', { class: 'field' },
      h('div', { class: 'field-label-row' },
        h('label', { class: 'field-label', for: contentInput.id }, '正文'),
        counter),
      contentInput,
      h('p', { class: 'field-hint' }, '支持 Markdown 语法。')));

  return formModal({
    title: editing ? '编辑页面' : '新建页面',
    size: 'xl',
    content,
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
      const editBtn = rowAction('edit', '编辑页面', (event) => {
        openPageEditor(page.id, ctx, event.currentTarget);
      });
      const deleteBtn = rowAction('trash', '删除页面', async () => {
        const ok = await confirmDialog({
          title: '删除页面',
          message: `确定删除页面「${page.title}」吗？`,
          confirmText: '删除',
        });
        if (!ok) return;
        try {
          await api(`/api/admin/pages/${encodeURIComponent(page.id)}`, { method: 'DELETE' });
          toast('页面已删除', 'success');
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
        h('td', { class: 'actions-col' }, h('div', { class: 'cell-actions' }, editBtn, deleteBtn)));
    })));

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
  { path: ['moments'], title: '瞬间', subtitle: '发布短内容与图片', nav: 'moments', render: momentsPage },
  { path: ['pages'], title: '页面', subtitle: '管理关于、友链等固定页面', nav: 'pages', render: pagesPage },
];
