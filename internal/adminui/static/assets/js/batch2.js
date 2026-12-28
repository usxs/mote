import {
  api, apiData, h, button, field, setFieldError, checkboxField, textInput, textareaInput,
  toast, confirmDialog, formModal, openModal, loadingState, emptyState, errorState,
  pagination, formatDateTime, copyText, setButtonBusy, labelTable,
} from './core.js';

/* ------------------------------------------------------------------ */
/* Shared helpers                                                      */
/* ------------------------------------------------------------------ */

function pageStack(...children) {
  return h('div', { class: 'page-stack' }, ...children);
}

function card(title, description, actions, body, className = '') {
  const head = h('div', { class: 'card-header' },
    h('div', { class: 'card-heading' },
      h('h2', { class: 'card-title' }, title),
      description ? h('p', { class: 'card-desc' }, description) : null),
    actions ? h('div', { class: 'card-actions' }, actions) : null);
  return h('section', { class: `card${className ? ` ${className}` : ''}` },
    head,
    h('div', { class: 'card-body' }, body));
}

function badge(text, cls = 'badge-muted') {
  return h('span', { class: `badge ${cls}` }, text);
}

function clip(text, max = 52) {
  const value = String(text ?? '');
  if (value.length <= max) return value;
  return `${value.slice(0, max - 1)}…`;
}

function table(headers, rows, empty = '暂无数据') {
  if (!rows.length) return emptyState({ icon: 'inbox', title: empty });
  const el = h('div', { class: 'table-wrap' },
    h('table', { class: 'data-table' },
      h('thead', null, h('tr', null, ...headers.map((title) => h('th', { scope: 'col' }, title)))),
      h('tbody', null, ...rows)));
  return labelTable(el);
}

function replaceHost(host, ...nodes) {
  host.replaceChildren(...nodes);
}

async function copyValue(text, label = '内容') {
  if (!text) {
    toast(`没有可复制的${label}`, 'info');
    return;
  }
  try {
    await copyText(text);
    toast(`${label}已复制`, 'success');
  } catch {
    toast('复制失败，请手动选择复制', 'error');
  }
}

function formError(message) {
  return h('div', { class: 'notice notice-danger', role: 'alert' }, message);
}

/* ------------------------------------------------------------------ */
/* Webhooks                                                            */
/* ------------------------------------------------------------------ */

const PLATFORM_LABELS = {
  generic: '通用 Webhook',
  wecom: '企业微信群机器人',
  dingtalk: '钉钉群机器人',
  feishu: '飞书群机器人',
  telegram: 'Telegram Bot',
};

const EVENT_LABELS = {
  'post.published': '文章发布',
  'post.updated': '文章更新',
  'post.deleted': '文章删除',
  'page.published': '页面发布',
  'page.updated': '页面更新',
  'page.deleted': '页面删除',
  'moment.published': '瞬间发布',
  'moment.updated': '瞬间更新',
  'moment.deleted': '瞬间删除',
  'comment.created': '评论创建',
  'comment.approved': '评论通过',
  'comment.replied': '评论回复',
  'link.approved': '友链通过',
  'link.rejected': '友链拒绝',
  'backup.failed': '备份失败',
  'backup.recovered': '备份恢复',
  'monitor.down': '监测异常',
  'monitor.up': '监测恢复',
  'webhook.test': '测试事件',
};

function eventLabel(name) {
  return EVENT_LABELS[name] || name;
}

function webhookEventBadges(events) {
  if (!events || !events.length) return badge('未订阅事件', 'badge-muted');
  const shown = events.slice(0, 3).map((ev) => badge(eventLabel(ev), 'badge-muted'));
  if (events.length > 3) shown.push(badge(`+${events.length - 3}`, 'badge-muted'));
  return h('div', { class: 'badge-row' }, ...shown);
}

function buildWebhookForm(item, events) {
  const isEdit = Boolean(item);
  const nameInput = textInput(item?.name || '', { maxlength: '80', placeholder: '例如：发布通知群' });
  const platformSelect = h('select', { class: 'input' },
    ...Object.entries(PLATFORM_LABELS).map(([value, label]) =>
      h('option', { value, selected: (item?.platform || 'generic') === value }, label)));
  const urlInput = textInput(item?.url || '', { placeholder: 'https://…' });
  const secretInput = h('input', {
    class: 'input', type: 'password', autocomplete: 'new-password',
    placeholder: isEdit && item?.secret_set ? '已设置，留空保持不变' : '可选；通用 Webhook 用于签名',
  });
  const tokenInput = h('input', {
    class: 'input', type: 'password', autocomplete: 'new-password',
    placeholder: isEdit && item?.token_set ? '已设置，留空保持不变' : 'Telegram Bot Token',
  });
  const chatIdInput = textInput(item?.chat_id || '', { placeholder: 'Telegram Chat ID，例如 -1001234567890' });
  const keywordInput = textInput(item?.keyword || '', { placeholder: '可选：钉钉机器人关键词' });
  const eventChecks = new Map();
  const eventGrid = h('div', { class: 'check-grid' },
    ...events.map((ev) => {
      const input = h('input', {
        type: 'checkbox',
        checked: Array.isArray(item?.events) && (item.events.includes(ev) || item.events.includes('*')),
      });
      eventChecks.set(ev, input);
      return h('label', { class: 'check-item' }, input, h('span', null, eventLabel(ev)));
    }));
  const enabled = checkboxField('启用此 Webhook', item ? Boolean(item.enabled) : true, {
    hint: '关闭后不再接收事件，也不会发送测试以外的通知。',
  });

  const urlField = field('Webhook 地址 / 请求地址', urlInput, {
    hint: '默认仅允许公网 HTTPS 地址；企微/钉钉/飞书/Telegram 可填写平台机器人地址或 API 地址。',
  });
  const tokenField = field('Bot Token', tokenInput, { hint: '仅 Telegram 需要；只写不回显。' });
  const chatField = field('Chat ID', chatIdInput, { hint: '仅 Telegram 需要。' });
  const keywordField = field('关键词', keywordInput, { hint: '仅钉钉机器人配置关键词时填写。' });

  const syncPlatform = () => {
    const platform = platformSelect.value;
    urlField.hidden = platform === 'telegram';
    tokenField.hidden = platform !== 'telegram';
    chatField.hidden = platform !== 'telegram';
    keywordField.hidden = platform !== 'dingtalk';
  };
  platformSelect.addEventListener('change', syncPlatform);
  syncPlatform();

  const content = h('div', { class: 'form-stack' },
    field('名称', nameInput, { required: true }),
    field('平台', platformSelect, { required: true }),
    urlField,
    tokenField,
    chatField,
    keywordField,
    field('签名密钥', secretInput, {
      hint: item?.secret_set ? '当前已设置；留空则保持原密钥不变。' : '可选；用于 X-Mote-Signature 或平台加签。',
    }),
    h('div', { class: 'field' },
      h('span', { class: 'field-label' }, '订阅事件 ', h('span', { class: 'req', 'aria-hidden': 'true' }, '*')),
      eventGrid,
      h('p', { class: 'field-hint' }, '也可以单独订阅测试事件 webhook.test。')),
    enabled);

  return {
    content,
    nameField: nameInput.closest('.field'),
    read() {
      const selectedEvents = Array.from(eventChecks.entries())
        .filter(([, input]) => input.checked).map(([ev]) => ev);
      return {
        name: nameInput.value.trim(),
        platform: platformSelect.value,
        url: urlInput.value.trim(),
        secret: secretInput.value,
        token: tokenInput.value,
        chat_id: chatIdInput.value.trim(),
        keyword: keywordInput.value.trim(),
        events: selectedEvents,
        enabled: enabled.control.checked,
      };
    },
  };
}

function openWebhookEditor(item, events, onSaved) {
  const form = buildWebhookForm(item, events);
  formModal({
    title: item ? '编辑 Webhook' : '新建 Webhook',
    size: 'lg',
    content: form.content,
    submitLabel: item ? '保存修改' : '创建 Webhook',
    async onSubmit({ showError, close }) {
      const payload = form.read();
      if (!payload.name) {
        showError('请填写 Webhook 名称');
        return;
      }
      if (payload.platform !== 'telegram' && !payload.url) {
        showError('请填写 Webhook 地址');
        return;
      }
      if (!payload.events.length) {
        showError('请至少选择一个订阅事件');
        return;
      }
      if (item) await api(`/api/admin/webhooks/${item.id}`, { method: 'PUT', body: payload });
      else await api('/api/admin/webhooks', { method: 'POST', body: payload });
      toast(item ? 'Webhook 已保存' : 'Webhook 已创建', 'success');
      close();
      onSaved();
    },
  });
}

async function openWebhookSettings(data, onSaved) {
  const privateBox = checkboxField('允许访问内网 / 本机地址', Boolean(data.allow_private), {
    hint: '高级选项。开启后仍会阻止回环、链路本地与云元数据地址；仅在明确需要内网机器人时开启。',
  });
  const httpBox = checkboxField('允许明文 HTTP 地址', Boolean(data.allow_http), {
    hint: '高级选项。HTTP 会明文传输消息内容与签名，请仅在可信内网使用。',
  });
  formModal({
    title: 'Webhook 投递设置',
    size: 'md',
    content: h('div', { class: 'form-stack' },
      h('div', { class: 'notice notice-warning' },
        '默认只允许公网 HTTPS 地址并阻止 SSRF。放宽限制会降低安全性，请确认你了解影响。'),
      privateBox,
      httpBox),
    submitLabel: '保存设置',
    async onSubmit({ close }) {
      await api('/api/admin/webhook-settings', {
        method: 'PUT',
        body: { allow_private: privateBox.control.checked, allow_http: httpBox.control.checked },
      });
      toast('Webhook 投递设置已保存', 'success');
      close();
      onSaved();
    },
  });
}

async function openWebhookDeliveries(item) {
  const body = h('div', null, loadingState('正在加载投递记录…'));
  const modal = openModal({ title: `投递记录 · ${item.name}`, size: 'xl', body });
  try {
    const data = await apiData(`/api/admin/webhooks/${item.id}/deliveries?limit=100`);
    const list = data.deliveries || [];
    replaceHost(body, table(
      ['时间', '事件', '结果', '状态码', '尝试', '耗时', '错误'],
      list.map((d) => h('tr', null,
        h('td', null, formatDateTime(d.created_at)),
        h('td', null, eventLabel(d.event)),
        h('td', null, badge(d.ok ? '成功' : '失败', d.ok ? 'badge-published' : 'badge-rejected')),
        h('td', null, d.status_code || '—'),
        h('td', null, String(d.attempts || 0)),
        h('td', null, `${Number(d.duration_ms) || 0} ms`),
        h('td', { title: d.error || '' }, clip(d.error || '—', 42)))),
      '暂无投递记录'),
    );
    if (list.length) body.append(h('p', { class: 'field-hint' }, '仅展示最近 100 条投递记录。'));
  } catch (err) {
    replaceHost(body, errorState(err));
  }
  return modal;
}

export function webhookSettingsPanel() {
  const root = h('div', { class: 'form-stack webhook-settings-panel' });
  const host = h('div', null, loadingState());
  let data = { webhooks: [], events: [], allow_private: false, allow_http: false };

  const addBtn = button('新建 Webhook', {
    variant: 'primary', icon: 'plus',
    onClick: () => openWebhookEditor(null, data.events, load),
  });
  const settingsBtn = button('投递设置', {
    variant: 'secondary', icon: 'sliders',
    onClick: () => openWebhookSettings(data, load),
  });
  const refreshBtn = button('刷新', { variant: 'secondary', icon: 'refresh', onClick: () => load() });

  root.append(card(
    'Webhook 通知',
    '将文章发布、评论、友链审核、备份与监测等事件推送到群机器人或自定义 HTTP 接口。密钥只写不回显。',
    h('div', { class: 'toolbar-actions' }, refreshBtn, settingsBtn, addBtn),
    host,
  ));

  async function load() {
    replaceHost(host, loadingState());
    try {
      data = await apiData('/api/admin/webhooks');
      const items = data.webhooks || [];
      render(items);
    } catch (err) {
      replaceHost(host, errorState(err, load));
    }
  }

  function render(items) {
    const rows = items.map((item) => {
      const actions = h('div', { class: 'row-actions' },
        button('测试', {
          variant: 'secondary', size: 'sm',
          onClick: async () => {
            try {
              const res = await apiData(`/api/admin/webhooks/${item.id}/test`, { method: 'POST' });
              toast(`测试发送成功（HTTP ${res.status_code || 200}，${res.duration_ms || 0} ms）`, 'success');
            } catch (err) {
              toast(err.message || '测试发送失败', 'error');
            }
          },
        }),
        button(item.enabled ? '停用' : '启用', {
          variant: 'secondary', size: 'sm',
          onClick: async () => {
            try {
              await api(`/api/admin/webhooks/${item.id}/toggle`, {
                method: 'POST', body: { enabled: !item.enabled },
              });
              toast(item.enabled ? 'Webhook 已停用' : 'Webhook 已启用', 'success');
              load();
            } catch (err) {
              toast(err.message || '操作失败', 'error');
            }
          },
        }),
        button('记录', { variant: 'secondary', size: 'sm', onClick: () => openWebhookDeliveries(item) }),
        button('编辑', {
          variant: 'secondary', size: 'sm',
          onClick: () => openWebhookEditor(item, data.events, load),
        }),
        button('删除', {
          variant: 'danger', size: 'sm',
          onClick: async () => {
            const ok = await confirmDialog({
              title: '删除 Webhook？',
              message: `确定删除「${item.name}」吗？删除后不会再推送到该地址，历史投递记录也会清理。`,
              confirmText: '删除',
              danger: true,
            });
            if (!ok) return;
            try {
              await api(`/api/admin/webhooks/${item.id}`, { method: 'DELETE' });
              toast('Webhook 已删除', 'success');
              load();
            } catch (err) {
              toast(err.message || '删除失败', 'error');
            }
          },
        }));
      const endpoint = item.platform === 'telegram'
        ? `Chat ID: ${item.chat_id || '未填写'}${item.token_set ? ' · Token 已设置' : ' · 未设置 Token'}`
        : item.url;
      return h('tr', null,
        h('td', null,
          h('div', { class: 'cell-title' }, item.name),
          h('div', { class: 'cell-sub' }, PLATFORM_LABELS[item.platform] || item.platform)),
        h('td', { title: endpoint }, clip(endpoint, 38)),
        h('td', null, webhookEventBadges(item.events)),
        h('td', null, badge(item.enabled ? '已启用' : '已停用', item.enabled ? 'badge-published' : 'badge-draft')),
        h('td', null, formatDateTime(item.updated_at || item.created_at)),
        h('td', { class: 'actions-col' }, actions));
    });
    replaceHost(host, table(
      ['名称', '平台 / 地址', '订阅事件', '状态', '更新时间', '操作'],
      rows,
      '还没有 Webhook 订阅'));
    if (!items.length) {
      host.append(h('div', { class: 'state-action' },
        button('新建第一个 Webhook', {
          variant: 'primary', icon: 'plus',
          onClick: () => openWebhookEditor(null, data.events, load),
        })));
    }
  }

  load();
  return root;
}

/* ------------------------------------------------------------------ */
/* IndexNow                                                            */
/* ------------------------------------------------------------------ */

export function indexNowSettingsPanel() {
  const root = h('div', { class: 'form-stack indexnow-settings-panel' });
  const host = h('div', { class: 'form-stack' }, loadingState());
  root.append(host);

  async function load() {
    replaceHost(host, loadingState());
    try {
      const data = await apiData('/api/admin/indexnow');
      render(data);
    } catch (err) {
      replaceHost(host, errorState(err, load));
    }
  }

  function render(data) {
    const enabled = Boolean(data.enabled);
    const log = Array.isArray(data.log) ? data.log : [];
    const toggle = checkboxField('启用 IndexNow', enabled, {
      hint: '开启后，文章/页面首次公开或公开更新会自动提交到 IndexNow（主要覆盖 Bing、Yandex 等）。',
    });
    toggle.control.addEventListener('change', async () => {
      toggle.control.disabled = true;
      try {
        await api('/api/admin/indexnow', { method: 'PUT', body: { enabled: toggle.control.checked } });
        toast(toggle.control.checked ? 'IndexNow 已开启' : 'IndexNow 已关闭', 'success');
        await load();
      } catch (err) {
        toggle.control.checked = !toggle.control.checked;
        toast(err.message || '保存失败', 'error');
        toggle.control.disabled = false;
      }
    });

    const keyValue = data.key || '';
    const keyFile = data.key_file || '';
    const statusNotice = !enabled
      ? h('div', { class: 'notice notice-info' }, 'IndexNow 当前未开启。开启并配置公网站点地址后生效，localhost 等本地地址不可用。')
      : data.error
        ? h('div', { class: 'notice notice-danger', role: 'alert' }, data.error)
        : h('div', { class: 'notice notice-success' }, 'IndexNow 已就绪，可以自动提交新内容与手动提交全站 URL。');

    const submitBtn = button('提交全部公开 URL', {
      variant: 'primary', icon: 'upload', disabled: !enabled || Boolean(data.error),
      onClick: async () => {
        const ok = await confirmDialog({
          title: '提交全部公开 URL？',
          message: '将收集当前全部公开的文章与页面并加入 IndexNow 提交队列，分批异步发送。',
          confirmText: '开始提交', danger: false,
        });
        if (!ok) return;
        setButtonBusy(submitBtn, true, '提交中…');
        try {
          const res = await apiData('/api/admin/indexnow/submit', { method: 'POST' });
          toast(`已加入队列 ${res.queued || 0} 个 URL（共收集 ${res.total || 0} 个）`, 'success');
          await load();
        } catch (err) {
          toast(err.message || '提交失败', 'error');
          setButtonBusy(submitBtn, false);
        }
      },
    });
    const regenBtn = button('重新生成 Key', {
      variant: 'secondary', icon: 'refresh',
      onClick: async () => {
        const ok = await confirmDialog({
          title: '重新生成 IndexNow Key？',
          message: '旧 Key 文件地址会立即失效，需要确保搜索引擎能访问新的 Key 文件。',
          confirmText: '重新生成', danger: true,
        });
        if (!ok) return;
        try {
          await api('/api/admin/indexnow/regenerate', { method: 'POST' });
          toast('IndexNow Key 已重新生成', 'success');
          await load();
        } catch (err) {
          toast(err.message || '重新生成失败', 'error');
        }
      },
    });
    const refreshBtn = button('刷新', { variant: 'secondary', icon: 'refresh', onClick: load });

    const keyBlock = h('div', { class: 'key-list' },
      h('div', { class: 'key-row' },
        h('span', { class: 'key-label' }, '当前 Key'),
        h('code', { class: 'code-block' }, keyValue || '尚未生成（开启或提交时自动生成）'),
        keyValue ? button('复制', { variant: 'secondary', size: 'sm', icon: 'copy', onClick: () => copyValue(keyValue, 'Key') }) : null),
      h('div', { class: 'key-row' },
        h('span', { class: 'key-label' }, 'Key 文件地址'),
        h('code', { class: 'code-block' }, keyFile || '—'),
        keyFile ? button('复制', { variant: 'secondary', size: 'sm', icon: 'copy', onClick: () => copyValue(keyFile, 'Key 文件地址') }) : null,
        keyFile ? h('a', {
          class: 'btn btn-secondary btn-sm', href: keyFile, target: '_blank', rel: 'noopener noreferrer',
        }, '打开') : null),
      h('div', { class: 'key-row' },
        h('span', { class: 'key-label' }, '站点地址'),
        h('code', { class: 'code-block' }, data.site_url || '未配置（请先在站点设置中填写站点地址）')));

    const logTable = table(
      ['URL', '提交时间', '结果', '错误'],
      log.map((entry) => h('tr', null,
        h('td', { title: entry.url }, clip(entry.url, 64)),
        h('td', null, formatDateTime(entry.submitted_at)),
        h('td', null, badge(entry.ok ? '成功' : '失败', entry.ok ? 'badge-published' : 'badge-rejected')),
        h('td', { title: entry.error || '' }, clip(entry.error || '—', 42)))),
      '还没有提交记录');

    const indexSection = (title, desc, content, action = null) => h('section', { class: 'indexnow-section' },
      h('div', { class: 'section-heading indexnow-section-head' },
        h('div', { class: 'indexnow-section-copy' },
          h('h3', { class: 'section-title' }, title),
          desc ? h('p', { class: 'section-desc' }, desc) : null),
        action ? h('div', { class: 'section-actions' }, action) : null),
      content);

    replaceHost(host, card('IndexNow', '向 Bing、Yandex 等支持 IndexNow 的搜索引擎即时通知新增或更新的公开 URL。',
      [regenBtn, refreshBtn],
      h('div', { class: 'form-stack indexnow-body' },
        statusNotice,
        toggle,
        indexSection('Key 与站点信息', 'Key 文件由 Mote 自动在站点根路径提供，无需手动上传。', keyBlock),
        indexSection('手动提交', '将当前全部公开的文章与页面加入队列，后台异步分批提交，失败会自动重试。',
          h('p', { class: 'field-hint' }, '草稿、隐藏内容与回收站中的内容不会被提交。短时间内的重复更新会自动去重。'),
          submitBtn),
        indexSection('最近提交结果', '展示最近最多 50 条 URL 的提交结果。', logTable))));
  }

  load();
  return root;
}

/* ------------------------------------------------------------------ */
/* Newsletter                                                          */
/* ------------------------------------------------------------------ */

const CAMPAIGN_BADGES = {
  draft: ['草稿', 'badge-draft'],
  sending: ['发送中', 'badge-pending'],
  sent: ['已发送', 'badge-published'],
  failed: ['发送失败', 'badge-rejected'],
};

function campaignBadge(status) {
  const item = CAMPAIGN_BADGES[status] || [status || '未知', 'badge-muted'];
  return badge(item[0], item[1]);
}

function subscriberBadge(status) {
  if (status === 'active') return badge('已确认', 'badge-published');
  if (status === 'unsubscribed') return badge('已退订', 'badge-muted');
  return badge('待确认', 'badge-pending');
}

function openCampaignEditor(campaign, onSaved) {
  const subjectInput = textInput(campaign?.subject || '', { maxlength: '200', placeholder: '邮件主题' });
  const contentInput = textareaInput(campaign?.content_md || '', {
    rows: 14, placeholder: '使用 Markdown 编写正文。每封邮件会自动附上退订链接。',
  });
  formModal({
    title: campaign ? '编辑群发活动' : '新建群发活动',
    size: 'lg',
    content: h('div', { class: 'form-stack' },
      field('邮件主题', subjectInput, { required: true }),
      field('正文（Markdown）', contentInput, { required: true, hint: '支持标题、列表、链接、图片与代码等 Markdown 语法；链接建议使用绝对地址。' })),
    submitLabel: campaign ? '保存草稿' : '创建草稿',
    async onSubmit({ close }) {
      const payload = { subject: subjectInput.value.trim(), content_md: contentInput.value };
      if (!payload.subject) throw new Error('请填写邮件主题');
      if (campaign) await api(`/api/admin/newsletter/campaigns/${campaign.id}`, { method: 'PUT', body: payload });
      else await api('/api/admin/newsletter/campaigns', { method: 'POST', body: payload });
      toast(campaign ? '活动已保存' : '活动草稿已创建', 'success');
      close();
      onSaved();
    },
  });
}

async function openCampaignPreview(campaign) {
  const body = h('div', null, loadingState('正在生成预览…'));
  openModal({ title: `邮件预览 · ${campaign.subject}`, size: 'xl', body });
  try {
    const data = await apiData(`/api/admin/newsletter/campaigns/${campaign.id}/preview`, { method: 'POST' });
    const subject = h('div', { class: 'notice notice-info' }, `主题：${data.subject || campaign.subject}`);
    const frame = h('iframe', {
      class: 'preview-frame', sandbox: 'allow-same-origin', title: '邮件 HTML 预览',
      style: { width: '100%', height: '520px', border: '0', background: '#fff' },
    });
    frame.setAttribute('srcdoc', data.email_html || '<p>无内容</p>');
    replaceHost(body, h('div', { class: 'form-stack' }, subject, h('div', { class: 'preview-box' }, frame)));
  } catch (err) {
    replaceHost(body, errorState(err));
  }
}

function openCampaignTest(campaign, onDone) {
  const emailInput = textInput('', { type: 'email', placeholder: '留空则发送到通知设置中的管理员邮箱' });
  formModal({
    title: '发送测试邮件',
    content: h('div', { class: 'form-stack' },
      h('p', { class: 'field-hint' }, `将发送活动「${campaign.subject}」的测试邮件，仅发送一封，不会影响订阅者与发送进度。`),
      field('测试收件邮箱', emailInput, { hint: '留空使用通知设置中的管理员邮箱。' })),
    submitLabel: '发送测试',
    async onSubmit({ close }) {
      const res = await apiData(`/api/admin/newsletter/campaigns/${campaign.id}/test`, {
        method: 'POST', body: { email: emailInput.value.trim() },
      });
      toast(`测试邮件已发送至 ${res.to || emailInput.value.trim() || '管理员邮箱'}`, 'success');
      close();
      if (onDone) onDone();
    },
  });
}

async function openCampaignDeliveries(campaign) {
  const body = h('div', { class: 'form-stack' }, loadingState('正在加载投递记录…'));
  const filter = h('select', { class: 'input' },
    h('option', { value: '' }, '全部状态'),
    h('option', { value: 'pending' }, '待发送'),
    h('option', { value: 'sent' }, '已发送'),
    h('option', { value: 'failed' }, '失败'));
  const tableHost = h('div', null);
  let page = 1;
  const modal = openModal({ title: `投递记录 · ${campaign.subject}`, size: 'xl', body });
  replaceHost(body, h('div', { class: 'toolbar' }, h('div', { class: 'toolbar-filters' }, filter)), tableHost);

  filter.addEventListener('change', () => { page = 1; loadPage(); });

  async function loadPage() {
    replaceHost(tableHost, loadingState());
    try {
      const q = new URLSearchParams({ page: String(page), limit: '20' });
      if (filter.value) q.set('status', filter.value);
      const res = await api(`/api/admin/newsletter/campaigns/${campaign.id}/deliveries?${q}`);
      const list = res.data || [];
      const pager = pagination(res.meta, (next) => { page = next; loadPage(); });
      const host = h('div', null,
        table(['邮箱', '状态', '尝试', '发送时间', '错误'], list.map((d) => h('tr', null,
          h('td', null, d.email),
          h('td', null, d.status === 'sent'
            ? badge('已发送', 'badge-published')
            : d.status === 'failed' ? badge('失败', 'badge-rejected') : badge('待发送', 'badge-pending')),
          h('td', null, String(d.attempts || 0)),
          h('td', null, formatDateTime(d.sent_at)),
          h('td', { title: d.last_error || '' }, clip(d.last_error || '—', 44)))),
        '暂无投递记录'));
      replaceHost(tableHost, host);
      if (pager) tableHost.append(pager);
    } catch (err) {
      replaceHost(tableHost, errorState(err, loadPage));
    }
  }
  loadPage();
  return modal;
}

export function newsletterPage() {
  const root = pageStack();
  const statsHost = h('div', null, loadingState());
  const subscribersHost = h('div', null, loadingState());
  const campaignsHost = h('div', null, loadingState());
  const subsState = { page: 1, status: '', q: '' };
  const campsState = { page: 1 };
  let polling = null;
  let statsCache = null;

  const statusFilter = h('select', { class: 'input' },
    h('option', { value: '' }, '全部状态'),
    h('option', { value: 'pending' }, '待确认'),
    h('option', { value: 'active' }, '已确认'),
    h('option', { value: 'unsubscribed' }, '已退订'));
  const searchInput = h('input', {
    class: 'input', type: 'search', placeholder: '搜索邮箱…', 'aria-label': '搜索订阅者邮箱',
  });
  const searchBtn = button('搜索', { variant: 'secondary', icon: 'search', onClick: () => {
    subsState.q = searchInput.value.trim(); subsState.page = 1; loadSubscribers();
  } });
  const resetBtn = button('重置', { variant: 'secondary', onClick: () => {
    searchInput.value = ''; statusFilter.value = ''; subsState.q = ''; subsState.status = ''; subsState.page = 1; loadSubscribers();
  } });
  const exportBtn = button('导出 CSV', {
    variant: 'secondary', icon: 'download',
    onClick: async () => {
      exportBtn.disabled = true;
      try {
        const q = new URLSearchParams();
        if (subsState.status) q.set('status', subsState.status);
        if (subsState.q) q.set('q', subsState.q);
        const res = await fetch(`/api/admin/newsletter/subscribers/export${q.toString() ? `?${q}` : ''}`, { credentials: 'same-origin' });
        if (!res.ok) throw new Error('导出失败，请稍后重试');
        const blob = await res.blob();
        const url = URL.createObjectURL(blob);
        const a = h('a', { href: url, download: `mote-subscribers-${new Date().toISOString().slice(0, 10)}.csv` });
        document.body.append(a);
        a.click();
        a.remove();
        URL.revokeObjectURL(url);
        toast('订阅者 CSV 已导出', 'success');
      } catch (err) {
        toast(err.message || '导出失败', 'error');
      } finally {
        exportBtn.disabled = false;
      }
    },
  });
  const newCampaignBtn = button('新建群发活动', {
    variant: 'primary', icon: 'plus',
    onClick: () => openCampaignEditor(null, () => { campsState.page = 1; loadCampaigns(); loadStats(); }),
  });
  const refreshAllBtn = button('刷新', { variant: 'secondary', icon: 'refresh', onClick: () => {
    loadStats(); loadSubscribers(); loadCampaigns();
  } });

  statusFilter.addEventListener('change', () => {
    subsState.status = statusFilter.value; subsState.page = 1; loadSubscribers();
  });
  searchInput.addEventListener('keydown', (event) => {
    if (event.key === 'Enter') {
      event.preventDefault();
      subsState.q = searchInput.value.trim(); subsState.page = 1; loadSubscribers();
    }
  });

  root.append(
    h('div', { class: 'toolbar card' },
      h('div', { class: 'toolbar-filters' }, statusFilter, searchInput, searchBtn, resetBtn),
      h('div', { class: 'toolbar-actions' }, refreshAllBtn)),
    statsHost,
    card('订阅者', 'Double opt-in 订阅名单：只有已确认（active）的订阅者会收到群发邮件。', exportBtn, subscribersHost),
    card('群发活动', '编辑 Markdown 邮件，预览并发送测试后，再群发给全部已确认订阅者。', newCampaignBtn, campaignsHost),
  );

  async function loadStats() {
    try {
      const stats = await apiData('/api/admin/newsletter/stats');
      statsCache = stats;
      renderStats(stats);
    } catch (err) {
      replaceHost(statsHost, errorState(err, loadStats));
    }
  }

  function renderStats(stats) {
    const s = stats.subscribers || {};
    const tile = (label, value, hint) => h('div', { class: 'stat-tile' },
      h('span', { class: 'stat-label' }, label),
      h('strong', { class: 'stat-value' }, String(value ?? 0)),
      hint ? h('span', { class: 'stat-hint' }, hint) : null);
    const notices = [];
    if (!stats.smtp_ready) {
      notices.push(h('div', { class: 'notice notice-warning' }, '尚未配置 SMTP，无法发送测试邮件与群发邮件。请先前往「通知设置」完成 SMTP 配置。'));
    }
    if (!stats.site_url) {
      notices.push(h('div', { class: 'notice notice-warning' }, '尚未配置站点地址，确认链接与退订链接无法生成。请先在「站点设置」中填写站点地址。'));
    }
    replaceHost(statsHost, h('div', { class: 'form-stack' },
      ...notices,
      h('div', { class: 'batch2-stats' },
        tile('全部订阅者', s.total, '包含待确认与已退订'),
        tile('已确认订阅', s.active, '可接收群发邮件'),
        tile('待确认', s.pending, '已发送确认邮件，等待点击'),
        tile('已退订', s.unsubscribed, '不会再收到邮件'))));
  }

  async function loadSubscribers() {
    replaceHost(subscribersHost, loadingState());
    try {
      const q = new URLSearchParams({ page: String(subsState.page), limit: '20' });
      if (subsState.status) q.set('status', subsState.status);
      if (subsState.q) q.set('q', subsState.q);
      const res = await api(`/api/admin/newsletter/subscribers?${q}`);
      const list = res.data || [];
      const rows = list.map((sub) => h('tr', null,
        h('td', null, sub.email),
        h('td', null, subscriberBadge(sub.status)),
        h('td', null, sub.source || '—'),
        h('td', null, formatDateTime(sub.created_at)),
        h('td', null, formatDateTime(sub.confirmed_at)),
        h('td', { class: 'actions-col' },
          button('删除', {
            variant: 'danger', size: 'sm',
            onClick: async () => {
              const ok = await confirmDialog({
                title: '删除订阅者？',
                message: `确定删除订阅者「${sub.email}」吗？删除后无法恢复，也不会再收到群发邮件。`,
                confirmText: '删除', danger: true,
              });
              if (!ok) return;
              try {
                await api(`/api/admin/newsletter/subscribers/${sub.id}`, { method: 'DELETE' });
                toast('订阅者已删除', 'success');
                await loadSubscribers();
                await loadStats();
              } catch (err) {
                toast(err.message || '删除失败', 'error');
              }
            },
          }))));
      const pager = pagination(res.meta, (next) => { subsState.page = next; loadSubscribers(); });
      const content = table(['邮箱', '状态', '来源', '订阅时间', '确认时间', '操作'], rows, '还没有订阅者');
      replaceHost(subscribersHost, content);
      if (pager) subscribersHost.append(pager);
    } catch (err) {
      replaceHost(subscribersHost, errorState(err, loadSubscribers));
    }
  }

  async function loadCampaigns() {
    try {
      const q = new URLSearchParams({ page: String(campsState.page), limit: '20' });
      const res = await api(`/api/admin/newsletter/campaigns?${q}`);
      const list = res.data || [];
      const rows = list.map((campaign) => {
        const actions = h('div', { class: 'row-actions' });
        if (campaign.status === 'draft') {
          actions.append(button('编辑', {
            variant: 'secondary', size: 'sm',
            onClick: () => openCampaignEditor(campaign, () => { loadCampaigns(); loadStats(); }),
          }));
        }
        actions.append(button('预览', {
          variant: 'secondary', size: 'sm', onClick: () => openCampaignPreview(campaign),
        }));
        actions.append(button('测试', {
          variant: 'secondary', size: 'sm', onClick: () => openCampaignTest(campaign),
        }));
        if (campaign.status === 'draft') {
          actions.append(button('群发', {
            variant: 'primary', size: 'sm', icon: 'upload',
            onClick: async () => {
              const active = Number(statsCache?.subscribers?.active || 0);
              const ok = await confirmDialog({
                title: '开始群发？',
                message: `将向全部 ${active || '已确认'} 位订阅者发送「${campaign.subject}」。开始后不能编辑正文，发送会限速进行，失败项可单独重试。`,
                confirmText: '开始群发', danger: false,
              });
              if (!ok) return;
              try {
                await api(`/api/admin/newsletter/campaigns/${campaign.id}/send`, { method: 'POST' });
                toast('群发任务已开始', 'success');
                await loadCampaigns();
                await loadStats();
              } catch (err) {
                toast(err.message || '开始群发失败', 'error');
              }
            },
          }));
        }
        if (campaign.status === 'sending' || campaign.status === 'failed' || (campaign.status === 'sent' && Number(campaign.failed) > 0)) {
          actions.append(button('重试失败', {
            variant: 'secondary', size: 'sm',
            onClick: async () => {
              const ok = await confirmDialog({
                title: '重试失败投递？',
                message: '仅重试失败的投递记录，已成功的订阅者不会重复收到邮件。',
                confirmText: '重试失败', danger: false,
              });
              if (!ok) return;
              try {
                const result = await apiData(`/api/admin/newsletter/campaigns/${campaign.id}/retry`, { method: 'POST' });
                toast(`已重新入队 ${result.requeued || 0} 条失败记录`, 'success');
                await loadCampaigns();
              } catch (err) {
                toast(err.message || '重试失败', 'error');
              }
            },
          }));
        }
        actions.append(button('投递记录', {
          variant: 'secondary', size: 'sm', onClick: () => openCampaignDeliveries(campaign),
        }));
        if (campaign.status === 'draft') {
          actions.append(button('删除', {
            variant: 'danger', size: 'sm',
            onClick: async () => {
              const ok = await confirmDialog({
                title: '删除活动草稿？',
                message: `确定删除「${campaign.subject}」吗？`,
                confirmText: '删除', danger: true,
              });
              if (!ok) return;
              try {
                await api(`/api/admin/newsletter/campaigns/${campaign.id}`, { method: 'DELETE' });
                toast('活动草稿已删除', 'success');
                await loadCampaigns();
              } catch (err) {
                toast(err.message || '删除失败', 'error');
              }
            },
          }));
        }
        return h('tr', null,
          h('td', null,
            h('div', { class: 'cell-title' }, campaign.subject || '（未填写主题）'),
            h('div', { class: 'cell-sub' }, `待发 ${campaign.pending || 0} · 成功 ${campaign.sent || 0} · 失败 ${campaign.failed || 0} / 共 ${campaign.total || 0}`)),
          h('td', null, campaignBadge(campaign.status)),
          h('td', null, formatDateTime(campaign.updated_at || campaign.created_at)),
          h('td', { class: 'actions-col' }, actions));
      });
      const pager = pagination(res.meta, (next) => { campsState.page = next; loadCampaigns(); });
      const hasSending = list.some((c) => c.status === 'sending');
      replaceHost(campaignsHost, table(['主题 / 进度', '状态', '更新时间', '操作'], rows, '还没有群发活动'));
      if (pager) campaignsHost.append(pager);
      if (hasSending && !polling) {
        polling = window.setInterval(() => {
          if (!root.isConnected) {
            window.clearInterval(polling);
            polling = null;
            return;
          }
          loadCampaigns();
        }, 5000);
      } else if (!hasSending && polling) {
        window.clearInterval(polling);
        polling = null;
      }
    } catch (err) {
      replaceHost(campaignsHost, errorState(err, loadCampaigns));
    }
  }

  loadStats();
  loadSubscribers();
  loadCampaigns();
  return root;
}

/* ------------------------------------------------------------------ */
/* Content export / import (settings panel)                            */
/* ------------------------------------------------------------------ */

export function transferPanel() {
  const root = h('div', { class: 'form-stack' });
  const exportHost = h('div', { class: 'form-stack' });
  const importHost = h('div', { class: 'form-stack' });
  const resultHost = h('div', null);

  const exportBtn = button('导出 Markdown 压缩包', { variant: 'primary', icon: 'download' });
  exportBtn.addEventListener('click', async () => {
    setButtonBusy(exportBtn, true, '正在导出…');
    try {
      const res = await fetch('/api/admin/content/export', { credentials: 'same-origin' });
      if (!res.ok) {
        let message = `导出失败（HTTP ${res.status}）`;
        try {
          const body = await res.json();
          message = body?.error?.message || body?.message || message;
        } catch { /* ignore */ }
        throw new Error(message);
      }
      const skipped = Number(res.headers.get('X-Mote-Export-Skipped-Encrypted') || 0);
      const blob = await res.blob();
      const disposition = res.headers.get('Content-Disposition') || '';
      const match = /filename="?([^";]+)"?/i.exec(disposition);
      const filename = match ? match[1] : `mote-export-${new Date().toISOString().slice(0, 10)}.zip`;
      const url = URL.createObjectURL(blob);
      const a = h('a', { href: url, download: filename });
      document.body.append(a);
      a.click();
      a.remove();
      URL.revokeObjectURL(url);
      toast(skipped > 0 ? `导出完成，已跳过 ${skipped} 篇加密文章` : '导出完成', 'success');
    } catch (err) {
      toast(err.message || '导出失败', 'error');
    } finally {
      setButtonBusy(exportBtn, false);
    }
  });

  exportHost.append(
    h('p', { class: 'field-hint' },
      '导出文章、页面与引用到的本地媒体为 zip 压缩包，保留原始 Markdown 与可逆 frontmatter（标题、slug、状态、时间、分类、标签、封面等）。回收站内容不会导出；加密文章默认跳过并在结果中注明。'),
    h('div', { class: 'form-actions' }, exportBtn),
  );

  const fileInput = h('input', { class: 'input', type: 'file', accept: '.zip,.xml,application/zip,application/xml,text/xml' });
  const kindSelect = h('select', { class: 'input' },
    h('option', { value: 'auto' }, '自动识别'),
    h('option', { value: 'mote' }, 'Mote 导出包（.zip）'),
    h('option', { value: 'wxr' }, 'WordPress WXR（.xml）'));
  const downloadMedia = checkboxField('下载 WXR 中的远程图片', false, {
    hint: '默认将远程图片保留为外链。勾选后会尝试下载公网 HTTP/HTTPS 图片并走现有媒体处理流程（有大小、数量和超时限制，失败时保留原链接）。',
  });
  const importBtn = button('开始导入', { variant: 'primary', icon: 'upload' });
  importBtn.addEventListener('click', async () => {
    const file = fileInput.files && fileInput.files[0];
    if (!file) {
      toast('请先选择要导入的 .zip 或 .xml 文件', 'info');
      return;
    }
    const ok = await confirmDialog({
      title: '开始导入内容？',
      message: `将导入「${file.name}」。slug 冲突的内容默认跳过、不会覆盖现有内容；导入媒体会生成新的文件名。是否继续？`,
      confirmText: '开始导入', danger: false,
    });
    if (!ok) return;
    setButtonBusy(importBtn, true, '正在导入…');
    replaceHost(resultHost);
    try {
      const fd = new FormData();
      fd.append('file', file);
      if (kindSelect.value !== 'auto') fd.append('type', kindSelect.value);
      if (downloadMedia.control.checked) fd.append('download_media', '1');
      const result = await apiData('/api/admin/content/import', { method: 'POST', body: fd });
      renderImportResult(result);
      toast(`导入完成：成功 ${result.counts?.imported || 0} 项，跳过 ${result.counts?.skipped || 0} 项，失败 ${result.counts?.failed || 0} 项`, (result.counts?.failed || 0) > 0 ? 'info' : 'success');
    } catch (err) {
      replaceHost(resultHost, formError(err.message || '导入失败，请稍后重试'));
    } finally {
      setButtonBusy(importBtn, false);
    }
  });

  function renderImportResult(result) {
    const counts = result.counts || {};
    const report = Array.isArray(result.report) ? result.report : [];
    const summary = h('div', { class: 'notice notice-info' },
      `成功导入 ${counts.imported || 0} 项，跳过 ${counts.skipped || 0} 项，失败 ${counts.failed || 0} 项，导入媒体 ${counts.media_imported || 0} 个。`);
    const warnings = Array.isArray(counts.warnings) ? counts.warnings : [];
    const reportTable = report.length
      ? table(['类型', '标题', 'slug', '结果', '说明'], report.map((item) => h('tr', null,
        h('td', null, item.kind || '—'),
        h('td', null, clip(item.title || '—', 36)),
        h('td', null, clip(item.slug || '—', 30)),
        h('td', null, item.status === 'imported'
          ? badge('已导入', 'badge-published')
          : item.status === 'skipped' ? badge('已跳过', 'badge-pending') : badge('失败', 'badge-rejected')),
        h('td', { title: item.reason || '' }, item.reason || '—'))))
      : null;
    const warningList = warnings.length
      ? h('div', { class: 'notice notice-warning' }, warnings.join('；'))
      : null;
    replaceHost(resultHost, h('div', { class: 'form-stack' },
      summary,
      warningList,
      reportTable ? h('div', { class: 'result-block' }, h('h3', { class: 'card-title' }, '逐项结果'), reportTable) : null));
  }

  const importPanel = h('div', { class: 'form-stack' },
    field('选择文件', fileInput, { hint: '支持 Mote 导出的 zip 与 WordPress WXR（.xml）；单个上传上限 256 MiB（WXR 为 64 MiB）。' }),
    field('文件类型', kindSelect, { hint: '通常选择自动识别即可。' }),
    downloadMedia,
    h('div', { class: 'form-actions' }, importBtn),
    resultHost,
  );

  root.append(
    card('导出内容', '生成可迁移的 Markdown 压缩包。', null, exportHost),
    card('导入内容', '从 Mote 导出包或 WordPress WXR 导入文章、页面与媒体；逐项处理并给出结果报告。', null, importPanel),
  );
  return root;
}

export const batch2Routes = [
  { path: ['newsletter'], title: '邮件订阅', subtitle: '管理订阅者与邮件群发活动', nav: 'newsletter', render: newsletterPage },
];
