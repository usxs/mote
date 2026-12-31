/* Mote admin — links, detection, statistics, modules and themes. */

import {
  api, state, h, svgIcon, button, linkButton, field, setFieldError, checkboxField,
  toast, confirmDialog, formModal, openModal, emptyState, errorState, loadingState,
  formatDateTime, formatDate, formatNumber, formatRelative, statusBadge, statusLabel,
  isHttpUrl, setButtonBusy, textInput, truncate, motionBehavior,
} from './core.js?v=1.1.3';
import { themeSettingsPage } from './system.js?v=1.1.3';

/* ------------------------------------------------------------------ */
/* Shared bits                                                         */
/* ------------------------------------------------------------------ */

const PALETTE = ['#2f7d68', '#d8843c', '#5576c2', '#b2536b', '#7a9a3a', '#8a63b8', '#c7a22a'];

function card(title, description, body, actions = null, className = '') {
  return h('section', { class: `card settings-section ${className}`.trim() },
    h('div', { class: 'card-header' },
      h('div', {},
        h('h2', { class: 'card-title' }, title),
        description ? h('p', { class: 'card-desc' }, description) : null),
      actions ? h('div', { class: 'card-actions' }, actions) : null),
    h('div', { class: 'card-body' }, body));
}

function option(value, label, selected = false) {
  return h('option', { value, selected }, label);
}

function selectInput(options, value, attrs = {}) {
  return h('select', { class: 'input', ...attrs },
    ...options.map(([v, label]) => option(v, label, String(v) === String(value))));
}

function metric(label, value, hint = '') {
  return h('div', { class: 'metric-cell' },
    h('span', { class: 'metric-label' }, label),
    h('strong', { class: 'metric-value' }, value),
    hint ? h('span', { class: 'metric-hint' }, hint) : null);
}

function emptyPanel(text = '暂无数据') {
  return h('p', { class: 'insight-empty' }, text);
}

function safeNumber(value) {
  const n = Number(value);
  return Number.isFinite(n) ? n : 0;
}

function percent(value) {
  return `${safeNumber(value).toFixed(1)}%`;
}

function latency(value) {
  const n = safeNumber(value);
  return n > 0 ? `${Math.round(n)} ms` : '—';
}

function duration(seconds) {
  const n = Math.round(safeNumber(seconds));
  if (n <= 0) return '—';
  if (n < 60) return `${n} 秒`;
  const m = Math.floor(n / 60);
  const s = n % 60;
  return s ? `${m} 分 ${s} 秒` : `${m} 分`;
}

function sectionTitle(title, description = '') {
  return h('div', { class: 'insight-section-head' },
    h('h3', { class: 'form-section-title' }, title),
    description ? h('p', { class: 'field-hint' }, description) : null);
}

/* ------------------------------------------------------------------ */
/* Tiny dependency-free SVG charts                                     */
/* ------------------------------------------------------------------ */

const SVG_NS = 'http://www.w3.org/2000/svg';

function s(tag, attrs = {}, ...children) {
  const el = document.createElementNS(SVG_NS, tag);
  for (const [key, value] of Object.entries(attrs)) {
    if (value === null || value === undefined || value === false) continue;
    el.setAttribute(key, String(value));
  }
  for (const child of children) {
    if (child === null || child === undefined) continue;
    el.appendChild(typeof child === 'string' ? document.createTextNode(child) : child);
  }
  return el;
}

function lineChart(points, { height = 180, color = 'var(--accent)', label = '趋势图' } = {}) {
  const rows = Array.isArray(points) ? points.filter(Boolean) : [];
  if (!rows.length) return emptyPanel('暂无趋势数据');
  const width = 640;
  const pad = 18;
  const top = 14;
  const bottom = 28;
  const values = rows.map((p) => safeNumber(p.y));
  const max = Math.max(1, ...values);
  const stepX = rows.length > 1 ? (width - pad * 2) / (rows.length - 1) : 0;
  const x = (i) => pad + stepX * i;
  const y = (v) => height - bottom - (v / max) * (height - top - bottom);
  const line = rows.map((p, i) => `${i === 0 ? 'M' : 'L'}${x(i).toFixed(1)},${y(values[i]).toFixed(1)}`).join(' ');
  const area = `${line} L${x(rows.length - 1).toFixed(1)},${height - bottom} L${x(0).toFixed(1)},${height - bottom} Z`;
  const svg = s('svg', {
    class: 'insight-chart', viewBox: `0 0 ${width} ${height}`, role: 'img',
    'aria-label': label, preserveAspectRatio: 'none',
  },
  s('line', { x1: pad, x2: width - pad, y1: height - bottom, y2: height - bottom, class: 'chart-axis' }),
  s('path', { d: area, class: 'chart-area', style: `fill:${color}` }),
  s('path', { d: line, class: 'chart-line', style: `stroke:${color}` }));
  rows.forEach((p, i) => {
    svg.appendChild(s('circle', {
      cx: x(i), cy: y(values[i]), r: 2.4, class: 'chart-dot', style: `fill:${color}`,
    },
    s('title', {}, `${p.x ?? ''}: ${formatNumber(values[i])}`)));
  });
  svg.appendChild(s('text', { x: pad, y: height - 8, class: 'chart-label' }, String(rows[0].x ?? '')));
  if (rows.length > 1) {
    svg.appendChild(s('text', {
      x: width - pad, y: height - 8, class: 'chart-label', 'text-anchor': 'end',
    }, String(rows[rows.length - 1].x ?? '')));
  }
  return h('div', { class: 'insight-chart-wrap' }, svg);
}

function donut(rows, { label = '占比图' } = {}) {
  const data = (Array.isArray(rows) ? rows : []).filter((r) => safeNumber(r.count) > 0).slice(0, 7);
  const total = data.reduce((sum, r) => sum + safeNumber(r.count), 0);
  if (!total) return emptyPanel('暂无分布数据');
  let offset = 0;
  const segs = data.map((row, i) => {
    const pct = (safeNumber(row.count) / total) * 100;
    const seg = s('circle', {
      cx: 21, cy: 21, r: 15.915,
      fill: 'none',
      stroke: PALETTE[i % PALETTE.length],
      'stroke-width': 6.2,
      'stroke-dasharray': `${pct.toFixed(2)} ${(100 - pct).toFixed(2)}`,
      'stroke-dashoffset': (25 - offset).toFixed(2),
    }, s('title', {}, `${row.name}: ${formatNumber(row.count)}（${pct.toFixed(1)}%）`));
    offset += pct;
    return seg;
  });
  return h('div', { class: 'donut-block' },
    s('svg', { class: 'donut-chart', viewBox: '0 0 42 42', role: 'img', 'aria-label': label },
      s('circle', { cx: 21, cy: 21, r: 15.915, fill: 'none', class: 'donut-track', 'stroke-width': 6.2 }),
      ...segs,
      s('text', { x: 21, y: 20, class: 'donut-total', 'text-anchor': 'middle' }, formatNumber(total)),
      s('text', { x: 21, y: 25, class: 'donut-caption', 'text-anchor': 'middle' }, '合计')),
    h('div', { class: 'legend-list' },
      data.map((row, i) => h('div', { class: 'legend-row' },
        h('span', { class: 'legend-dot', style: { background: PALETTE[i % PALETTE.length] } }),
        h('span', { class: 'legend-name' }, row.name),
        h('span', { class: 'legend-value' }, formatNumber(row.count))))));
}

function barList(rows, { label = '排行' } = {}) {
  const data = Array.isArray(rows) ? rows : [];
  if (!data.length) return emptyPanel('暂无数据');
  const max = Math.max(1, ...data.map((r) => safeNumber(r.count)));
  return h('div', { class: 'bar-list', role: 'img', 'aria-label': label },
    data.map((row, i) => h('div', { class: 'bar-row' },
      h('span', { class: 'bar-name', title: row.name }, truncate(row.name || '—', 18)),
      h('span', { class: 'bar-track' },
        h('span', {
          class: 'bar-fill',
          style: { width: `${Math.max(2, (safeNumber(row.count) / max) * 100)}%`, background: PALETTE[i % PALETTE.length] },
        })),
      h('span', { class: 'bar-value' }, formatNumber(row.count)))));
}

function statusStrip(values, title = '最近状态') {
  const rows = Array.isArray(values) ? values : [];
  if (!rows.length) return h('span', { class: 'monitor-strip-empty' }, '暂无记录');
  return h('span', { class: 'monitor-strip', title },
    rows.map((v) => h('span', {
      class: `monitor-tick ${Number(v) ? 'is-up' : 'is-down'}`,
      title: Number(v) ? '正常' : '异常',
    })));
}

/* ------------------------------------------------------------------ */
/* Links                                                               */
/* ------------------------------------------------------------------ */

const LINK_STATUS = [
  ['', '全部'],
  ['pending', '待审核'],
  ['approved', '已通过'],
  ['rejected', '已拒绝'],
];

function linkPayload(link, patch = {}) {
  return {
    name: link.name || '',
    url: link.url || '',
    icon: link.icon || '',
    email: link.email || '',
    description: link.description || '',
    status: link.status || 'approved',
    sort_order: safeNumber(link.sort_order),
    ...patch,
  };
}

async function linkStatus(link, status, reason = '') {
  const body = linkPayload(link, { status });
  if (reason) body.reason = reason;
  await api(`/api/admin/links/${link.id}`, { method: 'PUT', body });
  toast(status === 'approved' ? '友链已通过' : '友链已拒绝', 'success');
}

function rejectLink(link, onDone) {
  const reason = h('textarea', {
    class: 'input', rows: 3, maxlength: '500',
    placeholder: '可选。会写入拒绝通知邮件，留空则使用默认说明。',
  });
  formModal({
    title: `拒绝「${link.name}」`,
    submitLabel: '拒绝并通知',
    danger: true,
    content: [
      field('拒绝原因', reason, { hint: '仅当友链填写了站长邮箱且系统已启用邮件通知时发送。' }),
      h('p', { class: 'field-hint' }, '站长邮箱不会在公开接口中展示。'),
    ],
    onSubmit: async () => {
      await linkStatus(link, 'rejected', reason.value.trim());
      await onDone();
    },
  });
}

function linkEditor(link = null, onSaved) {
  const isEdit = Boolean(link);
  const name = textInput(link ? link.name : '', { maxlength: '80', placeholder: '网站名称' });
  const url = textInput(link ? link.url : '', { type: 'url', placeholder: 'https://example.com' });
  const icon = textInput(link ? link.icon : '', { type: 'url', placeholder: 'https://example.com/avatar.png' });
  const email = textInput(link ? link.email : '', { type: 'email', placeholder: '可选，仅管理员可见' });
  const description = h('textarea', { class: 'input', rows: 3, maxlength: '500' }, link ? link.description : '');
  const status = selectInput([['approved', '已通过'], ['pending', '待审核'], ['rejected', '已拒绝']], link ? link.status : 'approved');
  const sort = textInput(String(link ? link.sort_order : 0), { type: 'number', step: '1' });
  formModal({
    title: isEdit ? '编辑友链' : '新增友链',
    submitLabel: isEdit ? '保存' : '添加',
    content: [
      field('网站名称', name, { required: true }),
      field('网站 URL', url, { required: true, hint: '仅支持 http(s) 绝对地址，且不能与已有友链重复。' }),
      field('Icon URL', icon, { hint: '留空或加载失败时，前台显示网站名称首字色块。' }),
      field('站长邮箱', email, { hint: '仅后台可见，公开接口不会返回邮箱。' }),
      field('描述', description),
      h('div', { class: 'form-grid' }, field('状态', status), field('排序值', sort, { hint: '数值越大越靠前。' })),
    ],
    onSubmit: async ({ showError }) => {
      if (!name.value.trim() || !url.value.trim()) {
        showError('请填写网站名称和 URL。');
        throw new Error('请填写网站名称和 URL。');
      }
      if (!isHttpUrl(url.value.trim())) {
        showError('网站 URL 必须是完整的 http(s) 地址。');
        throw new Error('URL 格式不正确。');
      }
      if (email.value.trim() && !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email.value.trim())) {
        showError('站长邮箱格式不正确。');
        throw new Error('邮箱格式不正确。');
      }
      const body = {
        name: name.value.trim(),
        url: url.value.trim(),
        icon: icon.value.trim(),
        email: email.value.trim(),
        description: description.value.trim(),
        status: status.value,
        sort_order: parseInt(sort.value, 10) || 0,
      };
      await api(isEdit ? `/api/admin/links/${link.id}` : '/api/admin/links', {
        method: isEdit ? 'PUT' : 'POST',
        body,
      });
      toast(isEdit ? '友链已更新' : '友链已添加', 'success');
      onSaved();
    },
  });
}

export async function linksPage({ query }) {
  const status = query.get('status') || '';
  const listBox = h('div', { class: 'table-wrap' }, loadingState('正在读取友链…'));
  const tabs = h('div', { class: 'segmented', role: 'tablist' });
  const root = h('div', { class: 'page-stack' });
  let data = [];

  const load = async () => {
    const res = await api(`/api/admin/links${status ? `?status=${encodeURIComponent(status)}` : ''}`);
    data = Array.isArray(res.data && res.data.links) ? res.data.links : [];
    const counts = (res.data && res.data.counts) || {};
    tabs.replaceChildren(...LINK_STATUS.map(([value, label]) => {
      const count = value ? counts[value] || 0 : data.length;
      const btn = button(label, {
        variant: status === value ? 'primary' : 'ghost', size: 'sm',
        onClick: () => { location.hash = value ? `#/links?status=${value}` : '#/links'; },
      });
      btn.setAttribute('role', 'tab');
      btn.setAttribute('aria-selected', status === value ? 'true' : 'false');
      btn.append(h('span', { class: 'count-pill' }, String(count)));
      return btn;
    }));
    if (!data.length) {
      listBox.replaceChildren(emptyState({
        icon: 'link', title: status ? '这个状态下还没有友链' : '还没有友链',
        description: '可以主动添加，或等待访客在前台提交申请。',
      }));
      return;
    }
    listBox.replaceChildren(h('table', { class: 'data-table' },
      h('thead', {}, h('tr', {},
        h('th', {}, '网站'), h('th', {}, '状态'), h('th', {}, '排序'),
        h('th', { class: 'cell-muted' }, '申请时间'), h('th', { class: 'actions-col' }, '操作'))),
      h('tbody', {}, data.map((link) => h('tr', {},
        h('td', {},
          h('div', { class: 'cell-stack' },
            h('strong', {}, link.name),
            h('a', { href: link.url, target: '_blank', rel: 'noopener noreferrer', class: 'cell-link' }, link.url),
            link.description ? h('span', { class: 'cell-muted' }, truncate(link.description, 60)) : null)),
        h('td', {}, statusBadge(link.status)),
        h('td', {}, h('span', { class: 'mono' }, String(link.sort_order || 0))),
        h('td', { class: 'cell-muted' }, formatDate(link.created_at)),
        h('td', { class: 'actions-col' }, h('div', { class: 'cell-actions' },
          h('div', { class: 'row-actions' },
            link.status !== 'approved' ? button('', {
              icon: 'check', size: 'sm', variant: 'ghost', title: '通过',
              onClick: async () => { try { await linkStatus(link, 'approved'); await load(); } catch (err) { toast(err.message, 'error'); } },
            }) : null,
            link.status !== 'rejected' ? button('', {
              icon: 'x', size: 'sm', variant: 'ghost', title: '拒绝',
              onClick: () => rejectLink(link, load),
            }) : null,
            button('', {
              icon: 'edit', size: 'sm', variant: 'ghost', title: '编辑',
              onClick: () => linkEditor(link, load),
            }),
            button('', {
              icon: 'trash', size: 'sm', variant: 'ghost', title: '删除',
              onClick: async () => {
                const ok = await confirmDialog({ title: '删除友链', message: `确定删除「${link.name}」吗？`, confirmText: '删除' });
                if (!ok) return;
                try { await api(`/api/admin/links/${link.id}`, { method: 'DELETE' }); toast('友链已删除', 'success'); await load(); } catch (err) { toast(err.message, 'error'); }
              },
            }))))))),
    ));
  };

  root.append(h('div', { class: 'toolbar card' },
    h('div', { class: 'toolbar-filters' }, tabs),
    h('div', { class: 'toolbar-actions' },
      linkButton('查看前台', '/links', { icon: 'external', target: '_blank', size: 'sm' }),
      button('新增友链', { icon: 'plus', variant: 'primary', size: 'sm', onClick: () => linkEditor(null, load) }))),
  h('div', { class: 'card' }, h('div', { class: 'card-body card-body-flush' }, listBox)));
  try { await load(); } catch (err) { listBox.replaceChildren(errorState(err, load)); }
  return root;
}

/* ------------------------------------------------------------------ */
/* Detection — probe settings + HTTP monitors                          */
/* ------------------------------------------------------------------ */

function monitorEditor(monitor = null, onSaved) {
  const isEdit = Boolean(monitor);
  const name = textInput(monitor ? monitor.name : '', { maxlength: '80', placeholder: '主站' });
  const url = textInput(monitor ? monitor.url : '', { type: 'url', placeholder: 'https://example.com' });
  const interval = textInput(String(monitor ? monitor.interval_sec : 300), { type: 'number', min: '30', max: '86400' });
  const timeout = textInput(String(monitor ? monitor.timeout_sec : 10), { type: 'number', min: '1', max: '60' });
  const enabled = checkboxField('启用定时检测', monitor ? monitor.enabled : true, {
    hint: '关闭后保留历史记录，但调度器不再请求该地址。',
  });
  formModal({
    title: isEdit ? '编辑监测' : '新增监测',
    submitLabel: isEdit ? '保存' : '添加',
    content: [
      field('名称', name, { required: true }),
      field('检测 URL', url, { required: true, hint: '仅 HTTP 200 判定为正常。' }),
      h('div', { class: 'form-grid' },
        field('间隔（秒）', interval, { hint: '最短 30 秒，默认 300 秒。' }),
        field('超时（秒）', timeout, { hint: '1–60 秒，默认 10 秒。' })),
      enabled,
    ],
    onSubmit: async ({ showError }) => {
      if (!name.value.trim() || !url.value.trim()) throw new Error('请填写名称与检测 URL。');
      if (!isHttpUrl(url.value.trim())) throw new Error('检测 URL 必须是完整的 http(s) 地址。');
      const body = {
        name: name.value.trim(),
        url: url.value.trim(),
        interval_sec: parseInt(interval.value, 10) || 300,
        timeout_sec: parseInt(timeout.value, 10) || 10,
        enabled: enabled.control.checked,
      };
      try {
        await api(isEdit ? `/api/admin/monitors/${monitor.id}` : '/api/admin/monitors', {
          method: isEdit ? 'PUT' : 'POST', body,
        });
      } catch (err) {
        showError(err.message);
        throw err;
      }
      toast(isEdit ? '监测已更新' : '监测已添加', 'success');
      onSaved();
    },
  });
}

async function showMonitorLogs(monitor) {
  const box = h('div', { class: 'table-wrap' }, loadingState('正在读取检查日志…'));
  const modal = openModal({
    title: `${monitor.name} · 最近检查`,
    size: 'lg',
    body: box,
    footer: button('关闭', { onClick: () => modal.close() }),
  });
  try {
    const res = await api(`/api/admin/monitors/${monitor.id}/logs?limit=100`);
    const logs = Array.isArray(res.data) ? res.data : [];
    if (!logs.length) {
      box.replaceChildren(emptyState({ icon: 'clock', title: '暂无检查记录', description: '点击「立即检测」或等待调度器执行。' }));
      return;
    }
    box.replaceChildren(h('table', { class: 'data-table' },
      h('thead', {}, h('tr', {}, h('th', {}, '时间'), h('th', {}, '状态'), h('th', {}, 'HTTP'), h('th', {}, '延迟'), h('th', {}, '错误'))),
      h('tbody', {}, logs.map((log) => h('tr', {},
        h('td', {}, formatDateTime(log.checked_at)),
        h('td', {}, h('span', { class: `monitor-badge ${log.is_up ? 'is-up' : 'is-down'}` }, log.is_up ? '正常' : '异常')),
        h('td', {}, h('span', { class: 'mono' }, log.status_code ? String(log.status_code) : '—')),
        h('td', {}, latency(log.latency_ms)),
        h('td', { class: 'cell-muted' }, log.error_msg || '—'))))));
  } catch (err) {
    box.replaceChildren(errorState(err));
  }
}

function probeCard(probe) {
  const enabled = checkboxField('启用探针模块页面', Boolean(probe.enabled), {
    hint: '同时需要顶部「模块管理」中的探针开关为开启状态。',
  });
  const provider = selectInput([['cf', 'CF-Server-Monitor（/api/servers）'], ['minimal', '极简探针（/api/nodes）']], probe.provider || 'cf');
  const label = textInput(probe.label || 'CF 探针', { maxlength: '40' });
  const url = textInput(probe.url || '', { type: 'url', placeholder: 'https://ping.example.com' });
  const panel = textInput(probe.panel_url || '', { type: 'url', placeholder: 'https://ping.example.com/#/' });
  const save = button('保存探针设置', { icon: 'check', variant: 'primary' });
  save.addEventListener('click', async () => {
    const body = {
      enabled: enabled.control.checked,
      provider: provider.value,
      label: label.value.trim(),
      url: url.value.trim(),
      panel_url: panel.value.trim(),
    };
    if (body.url && !isHttpUrl(body.url)) { toast('探针地址必须是完整的 http(s) URL。', 'error'); return; }
    if (body.panel_url && !isHttpUrl(body.panel_url)) { toast('监控后台地址必须是完整的 http(s) URL。', 'error'); return; }
    setButtonBusy(save, true, '保存中…');
    try {
      await api('/api/admin/probe', { method: 'PUT', body });
      toast('探针设置已保存', 'success');
    } catch (err) {
      toast(err.message, 'error');
    } finally {
      setButtonBusy(save, false);
    }
  });
  return card('探针', '原「系统设置」中的探针配置已迁到检测板块。Mote 只代理读取外部探针数据。', [
    enabled,
    h('div', { class: 'form-grid' },
      field('数据来源', provider),
      field('显示名称', label, { hint: '最多 40 个字符。' })),
    field('探针地址', url, { hint: '填监控面板首页，Mote 会拼接 /api/servers 或 /api/nodes。' }),
    field('监控后台地址', panel, { hint: '可选，前台「打开监控后台」按钮使用。' }),
    h('div', { class: 'form-actions' },
      linkButton('打开前台探针页', '/probe', { icon: 'external', target: '_blank' }), save),
  ], null, 'probe-settings-card');
}

function monitorRow(monitor, reload) {
  const up = monitor.last_checked_at > 0 && monitor.is_up;
  const checked = monitor.last_checked_at > 0 ? formatRelative(monitor.last_checked_at) : '尚未检测';
  const badgeText = monitor.last_checked_at > 0 ? (up ? '正常' : `异常${monitor.last_status ? ` · ${monitor.last_status}` : ''}`) : '等待首检';
  return h('article', { class: `monitor-card ${up ? 'is-up' : (monitor.last_checked_at ? 'is-down' : 'is-idle')}` },
    h('div', { class: 'monitor-main' },
      h('div', { class: 'monitor-heading' },
        h('span', { class: `monitor-dot ${up ? 'is-up' : (monitor.last_checked_at ? 'is-down' : 'is-idle')}` }),
        h('h3', { class: 'monitor-name' }, monitor.name),
        !monitor.enabled ? h('span', { class: 'chip chip-muted' }, '已暂停') : null),
      h('a', { href: monitor.url, target: '_blank', rel: 'noopener noreferrer', class: 'cell-link' }, monitor.url),
      h('div', { class: 'monitor-meta' },
        h('span', { class: `monitor-badge ${up ? 'is-up' : (monitor.last_checked_at ? 'is-down' : 'is-idle')}` }, badgeText),
        h('span', {}, `延迟 ${latency(monitor.last_latency_ms)}`),
        h('span', {}, checked),
        h('span', {}, `每 ${monitor.interval_sec}s / 超时 ${monitor.timeout_sec}s`))),
    h('div', { class: 'monitor-uptime' },
      metric('24h 可用率', percent(monitor.uptime_24h)),
      metric('7d 可用率', percent(monitor.uptime_7d)),
      h('div', { class: 'monitor-strip-label' }, '最近 30 次'),
      statusStrip(monitor.recent)),
    h('div', { class: 'monitor-actions' },
      button('立即检测', {
        icon: 'refresh', size: 'sm',
        onClick: async (event) => {
          const btn = event.currentTarget;
          setButtonBusy(btn, true, '检测中…');
          try {
            await api(`/api/admin/monitors/${monitor.id}/check`, { method: 'POST' });
            toast('检测完成', 'success');
            await reload();
          } catch (err) {
            toast(err.message, 'error');
          } finally {
            setButtonBusy(btn, false);
          }
        },
      }),
      button('日志', { icon: 'clock', size: 'sm', onClick: () => showMonitorLogs(monitor) }),
      button('编辑', { icon: 'edit', size: 'sm', onClick: () => monitorEditor(monitor, reload) }),
      button('删除', {
        icon: 'trash', size: 'sm', variant: 'ghost',
        onClick: async () => {
          const ok = await confirmDialog({ title: '删除监测', message: `确定删除「${monitor.name}」及其全部日志吗？`, confirmText: '删除' });
          if (!ok) return;
          try { await api(`/api/admin/monitors/${monitor.id}`, { method: 'DELETE' }); toast('监测已删除', 'success'); await reload(); } catch (err) { toast(err.message, 'error'); }
        },
      })));
}

function monitorSection() {
  const box = h('div', { class: 'monitor-list' }, loadingState('正在读取监测目标…'));
  let reload = async () => {};
  const addBtn = button('新增监测', { icon: 'plus', variant: 'primary', size: 'sm', onClick: () => monitorEditor(null, () => reload()) });
  const root = card('站点监测', '调度器只把 HTTP 200 视为正常；关闭模块或暂停目标后不再发起请求。日志自动保留 7 天。', box, addBtn);
  reload = async () => {
    try {
      const res = await api('/api/admin/monitors');
      const monitors = (res.data && res.data.monitors) || [];
      const uptime = (res.data && res.data.uptime) || {};
      const summary = h('div', { class: 'metric-grid metric-grid-3' },
        metric('7 天整体可用率', uptime.total_checks ? percent(uptime.uptime) : '—', `${formatNumber(uptime.up_checks)} / ${formatNumber(uptime.total_checks)} 次正常`),
        metric('平均延迟', latency(uptime.avg_latency_ms), '基于最近 7 天检查'),
        metric('目标数量', String(monitors.length), `${monitors.filter((m) => m.enabled).length} 个启用中`));
      const list = monitors.length
        ? h('div', { class: 'monitor-list' }, monitors.map((m) => monitorRow(m, reload)))
        : emptyState({ icon: 'monitor', title: '还没有监测目标', description: '添加一个 URL，调度器会自动开始检查。' });
      box.replaceChildren(summary, list);
    } catch (err) {
      box.replaceChildren(errorState(err, reload));
    }
  };
  reload();
  return root;
}

export async function detectionPage({ query }) {
  const modules = (state.me && state.me.modules) || {};
  const probeOn = modules.probe !== false;
  const monitorOn = modules.monitor !== false;
  const requested = query.get('tab');
  let tab = requested === 'monitors' ? 'monitors' : 'probe';
  if (!monitorOn) tab = 'probe';
  else if (!probeOn || (requested !== 'probe' && requested !== 'monitors')) tab = probeOn ? 'probe' : 'monitors';
  const panel = h('div', { class: 'page-stack' }, loadingState('正在加载检测配置…'));
  const tabs = h('div', { class: 'segmented', role: 'tablist' },
    probeOn ? button('探针', { variant: tab === 'probe' ? 'primary' : 'ghost', onClick: () => { location.hash = '#/detection?tab=probe'; } }) : null,
    monitorOn ? button('监测', { variant: tab === 'monitors' ? 'primary' : 'ghost', onClick: () => { location.hash = '#/detection?tab=monitors'; } }) : null);
  const root = h('div', { class: 'page-stack' },
    h('div', { class: 'toolbar card' }, h('div', { class: 'toolbar-filters' }, tabs),
      probeOn ? h('div', { class: 'toolbar-actions' }, linkButton('查看前台探针', '/probe', { icon: 'external', target: '_blank', size: 'sm' })) : null),
    panel);
  if (tab === 'monitors') {
    panel.replaceChildren(monitorSection());
  } else {
    try {
      const res = await api('/api/admin/probe');
      panel.replaceChildren(probeCard(res.data || {}));
    } catch (err) {
      panel.replaceChildren(errorState(err));
    }
  }
  return root;
}

/* ------------------------------------------------------------------ */
/* Statistics                                                          */
/* ------------------------------------------------------------------ */

function rangeCard(title, range) {
  return h('div', { class: 'range-card' },
    h('div', { class: 'range-head' }, h('span', { class: 'range-title' }, title),
      h('span', { class: 'range-sub' }, `${formatNumber(range.visits)} 次访问`)),
    h('div', { class: 'metric-grid metric-grid-2' },
      metric('浏览量 PV', formatNumber(range.pageviews)),
      metric('访客 UV', formatNumber(range.visitors)),
      metric('跳出率', percent(range.bounce_rate)),
      metric('平均停留', duration(range.avg_duration))));
}

function topList(title, rows, icon = 'file') {
  const data = Array.isArray(rows) ? rows : [];
  return h('div', { class: 'top-panel' },
    h('div', { class: 'top-panel-head' }, svgIcon(icon), h('h3', {}, title)),
    data.length ? h('ol', { class: 'rank-list' },
      data.map((row, i) => h('li', { class: 'rank-row' },
        h('span', { class: 'rank-index' }, String(i + 1)),
        h('span', { class: 'rank-name', title: row.x }, truncate(row.x || '—', 44)),
        h('span', { class: 'rank-value' }, formatNumber(row.y)))))
      : emptyPanel('暂无数据'));
}

function analyticsSection(analytics) {
  if (!analytics.configured) {
    return card('Umami 流量统计', '由 Go 后端代理请求 Umami API，凭证不会发送到浏览器。', h('div', { class: 'notice notice-warning' },
      h('strong', {}, '尚未配置 Umami'),
      h('p', {}, analytics.error || '请在「系统设置 → 数据统计」中填写 Base URL 与 Website ID。'),
      linkButton('前往设置', '#/settings', { icon: 'sliders', size: 'sm' })));
  }
  const updated = analytics.updated_at ? `缓存于 ${formatRelative(analytics.updated_at)}` : '';
  return card('Umami 流量统计', `服务端代理 + 5 分钟内存缓存${updated ? ` · ${updated}` : ''}。`, [
    analytics.stale ? h('div', { class: 'notice notice-warning' }, 'Umami 暂时不可用，以下为最近的缓存结果。') : null,
    h('div', { class: 'range-grid' },
      rangeCard('今日', analytics.today || {}),
      rangeCard('近 7 天', analytics.week || {}),
      rangeCard('近 30 天', analytics.month || {})),
    h('div', { class: 'insight-split' },
      h('div', {},
        sectionTitle('访问趋势', '按日统计的浏览量。'),
        lineChart(analytics.trend || [], { label: 'Umami 访问趋势' })),
      h('div', {},
        sectionTitle('实时在线', 'Umami 当前在线访客。'),
        h('div', { class: 'online-card' },
          h('strong', { class: 'online-value' }, formatNumber(analytics.online)),
          h('span', { class: 'online-label' }, '当前在线')))) ,
    h('div', { class: 'insight-split' },
      topList('热门页面', analytics.pages, 'file'),
      topList('来源排行', analytics.referrers, 'compass')),
  ]);
}

function insightsSection(insights, monitors, uptimeKuma) {
  const totals = insights.totals || {};
  const monitor = insights.monitor || {};
  const totalsCard = card('站内数据', '直接聚合本地 SQLite / MySQL 数据，不依赖第三方服务。',
    h('div', { class: 'metric-grid metric-grid-4' },
      metric('文章总数', formatNumber(totals.posts), `${formatNumber(totals.drafts)} 篇草稿`),
      metric('总字数', formatNumber(totals.words)),
      metric('分类 / 标签', `${formatNumber(totals.categories)} / ${formatNumber(totals.tags)}`),
      metric('评论总数', formatNumber(totals.comments)),
      metric('友链', formatNumber(totals.links)),
      metric('总浏览量', formatNumber(totals.views)),
      metric('媒体文件', formatNumber(totals.media)),
      metric('监测目标', `${formatNumber(totals.monitor_up)} 正常 / ${formatNumber(totals.monitor_down)} 异常`)));

  const uptimeCard = card('站点可用性', '复用「检测 → 监测」的本地检查记录，可选叠加 Uptime Kuma 状态页。', [
    h('div', { class: 'metric-grid metric-grid-3' },
      metric('整体可用率', monitor.total_checks ? percent(monitor.uptime) : '—', `${formatNumber(monitor.up_checks)} / ${formatNumber(monitor.total_checks)} 次正常`),
      metric('平均延迟', latency(monitor.avg_latency_ms), '最近 7 天'),
      metric('启用目标', String((monitors || []).filter((m) => m.enabled).length), `共 ${(monitors || []).length} 个`)),
    monitors && monitors.length ? h('div', { class: 'uptime-mini-list' },
      monitors.map((m) => h('div', { class: 'uptime-mini' },
        h('div', { class: 'uptime-mini-head' },
          h('span', { class: 'monitor-dot ' + (m.last_checked_at ? (m.is_up ? 'is-up' : 'is-down') : 'is-idle') }),
          h('strong', {}, m.name),
          h('span', { class: 'cell-muted' }, percent(m.uptime_7d))),
        statusStrip(m.recent, `${m.name} 最近状态`)))) : emptyPanel('尚无监测目标'),
    uptimeKuma && uptimeKuma.configured ? h('div', { class: 'notice' },
      h('strong', {}, 'Uptime Kuma'),
      h('p', {}, uptimeKuma.error ? `读取失败：${uptimeKuma.error}` : '已配置外部状态页。'),
      h('pre', { class: 'code-block' }, JSON.stringify(uptimeKuma.data || {}, null, 2).slice(0, 2000)),
      linkButton('打开状态页', uptimeKuma.url, { target: '_blank', icon: 'external', size: 'sm' })) : null,
  ]);

  const trendCard = card('发文趋势', '最近 12 个月与最近 6 年的已发布文章数量。', h('div', { class: 'insight-split' },
    h('div', {}, sectionTitle('按月'), lineChart(insights.monthly || [], { label: '按月发文趋势' })),
    h('div', {}, sectionTitle('按年'), lineChart(insights.yearly || [], { label: '按年发文趋势', color: '#d8843c' }))));

  const distributionCard = card('内容分布', '分类占比与标签 Top N。', h('div', { class: 'insight-split' },
    h('div', {}, sectionTitle('分类占比'), donut(insights.categories || [], { label: '分类占比' })),
    h('div', {}, sectionTitle('热门标签'), barList(insights.tags || [], { label: '热门标签' }))));

  const rankings = card('排行榜', '热门文章、评论最多文章与活跃评论者。', h('div', { class: 'ranking-grid' },
    rankingPanel('热门文章 Top 10', insights.top_posts || [], 'eye'),
    rankingPanel('评论最多 Top 10', insights.top_commented || [], 'message'),
    h('div', { class: 'top-panel' },
      h('div', { class: 'top-panel-head' }, svgIcon('message'), h('h3', {}, '活跃评论者')),
      (insights.top_commenters || []).length ? h('ol', { class: 'rank-list' },
        insights.top_commenters.map((row, i) => h('li', { class: 'rank-row' },
          h('span', { class: 'rank-index' }, String(i + 1)),
          h('span', { class: 'rank-name' }, row.name || '匿名'),
          h('span', { class: 'rank-value' }, `${formatNumber(row.count)} 条`)))) : emptyPanel('暂无评论'))));

  return [totalsCard, uptimeCard, trendCard, distributionCard, rankings];
}

function rankingPanel(title, rows, icon) {
  return h('div', { class: 'top-panel' },
    h('div', { class: 'top-panel-head' }, svgIcon(icon), h('h3', {}, title)),
    rows.length ? h('ol', { class: 'rank-list' },
      rows.map((row, i) => h('li', { class: 'rank-row' },
        h('span', { class: 'rank-index' }, String(i + 1)),
        h('a', { class: 'rank-name', href: `#/posts/${row.id}`, title: row.title }, truncate(row.title || '—', 38)),
        h('span', { class: 'rank-value' }, icon === 'message' ? `${formatNumber(row.comments)} 评论` : `${formatNumber(row.views)} 阅读`)))) : emptyPanel('暂无数据'));
}

export async function statsPage() {
  const root = h('div', { class: 'page-stack' }, loadingState('正在汇总统计数据…'));
  try {
    const [analyticsRes, insightsRes] = await Promise.all([
      api('/api/admin/analytics'),
      api('/api/admin/insights'),
    ]);
    const data = insightsRes.data || {};
    root.replaceChildren(analyticsSection(analyticsRes.data || {}), ...insightsSection(
      data.insights || {}, data.monitors || [], data.uptime_kuma || {}));
  } catch (err) {
    root.replaceChildren(errorState(err, () => { location.reload(); }));
  }
  return root;
}

/* ------------------------------------------------------------------ */
/* Modules                                                             */
/* ------------------------------------------------------------------ */

export async function modulesPage() {
  const demo = Boolean(state.demo || (state.me && state.me.demo));
  const root = h('div', { class: 'page-stack' }, loadingState('正在读取模块状态…'));
  try {
    const res = await api('/api/admin/modules');
    const modules = res.data.modules || {};
    const catalog = Array.isArray(res.data.catalog) ? res.data.catalog : [];
    const groupNames = { content: '内容', detect: '检测', insight: '数据', integration: '集成与订阅' };
    const switches = {};
    const groups = h('div', { class: 'module-groups' });

    const save = button('保存模块设置', {
      icon: 'check',
      variant: 'primary',
      disabled: demo,
      title: demo ? '演示站为只读体验' : '保存模块设置',
    });
    save.addEventListener('click', async () => {
      if (demo) {
        toast('演示站为只读体验，模块设置不会保存', 'info');
        return;
      }
      const values = {};
      for (const [id, input] of Object.entries(switches)) values[id] = input.control.checked;
      setButtonBusy(save, true, '保存中…');
      try {
        const out = await api('/api/admin/modules', { method: 'PUT', body: { modules: values } });
        if (state.me) state.me.modules = (out.data && out.data.modules) || values;
        window.dispatchEvent(new CustomEvent('mote:modules-changed'));
        toast('模块设置已保存，相关菜单与路由已即时生效', 'success');
      } catch (err) {
        toast(err.message, 'error');
      } finally {
        setButtonBusy(save, false);
      }
    });

    for (const group of Object.keys(groupNames)) {
      const items = catalog.filter((m) => m.group === group);
      if (!items.length) continue;
      groups.append(h('section', { class: 'module-group card' },
        h('div', { class: 'card-header' }, h('h2', { class: 'card-title' }, groupNames[group])),
        h('div', { class: 'card-body module-list' },
          items.map((m) => {
            const sw = checkboxField(m.label, modules[m.id] !== false, { hint: m.description });
            sw.control.disabled = demo;
            switches[m.id] = sw;
            return sw;
          }))));
    }
    const body = h('div', {},
      demo ? h('div', { class: 'notice notice-warning' }, svgIcon('info'),
        h('span', {}, '演示站的模块设置为只读体验，数据每小时重置。')) : null,
      groups);
    root.replaceChildren(
      card('模块管理', '关闭模块后，后台菜单、前台导航与相关 API 会同时下线；相关后台任务会立即停止，重新开启后恢复。Webhook 通知、IndexNow 与邮件订阅默认关闭，可按需开启。', body,
        save),
      builtinThemeHint());
  } catch (err) {
    root.replaceChildren(errorState(err));
  }
  return root;
}

function builtinThemeHint() {
  return h('div', { class: 'notice' },
    h('strong', {}, '内置兜底'),
    h('p', {}, '基础功能默认开启；Webhook 通知、IndexNow 与邮件订阅默认关闭。配置与文件均保存在数据目录，关闭模块不会删除已有数据，随时可以重新开启。'));
}

/* ------------------------------------------------------------------ */
/* Themes                                                             */
/* ------------------------------------------------------------------ */

function themePreview(theme) {
  if (theme.preview && theme.external) {
    return h('img', {
      class: 'theme-preview', src: `/api/admin/themes/${encodeURIComponent(theme.id)}/preview`,
      alt: `${theme.name} 预览图`, loading: 'lazy',
    });
  }
  return h('div', { class: 'theme-preview theme-preview-fallback' },
    h('span', { class: 'theme-fallback-mark' }, theme.name ? theme.name.slice(0, 1) : 'T'),
    h('span', { class: 'theme-fallback-label' }, '暂无预览'));
}

function themeUpdateNote(theme, update) {
  if (!theme.repository || !update || typeof update !== 'object') return null;
  if (update.error) {
    return h('p', { class: 'theme-update', title: update.error }, '更新检查失败');
  }
  if (update.has_update && update.latest) {
    return h('p', { class: 'theme-update is-available' }, `发现新版本 v${update.latest}`);
  }
  if (update.relation === 'up_to_date') {
    return h('p', { class: 'theme-update' }, '已是最新版本');
  }
  return null;
}

export async function themesPage({ ctx }) {
  const demo = Boolean(state.demo || (state.me && state.me.demo));
  const root = h('div', { class: 'page-stack' }, loadingState('正在扫描主题目录…'));
  const fileInput = h('input', { type: 'file', accept: '.zip,application/zip', class: 'input', disabled: demo });
  const uploadBtn = button('上传并安装 / 更新', { icon: 'upload', variant: 'primary', disabled: demo });
  let updateInfo = { enabled: true, states: {} };
  let updateError = '';

  const load = async ({ skipUpdates = false } = {}) => {
    try {
      const updatesPromise = skipUpdates
        ? Promise.resolve(null)
        : api('/api/admin/themes/updates').then(
          (out) => ({ ok: true, out }),
          (err) => ({ ok: false, err }),
        );
      const [res, updatesResult] = await Promise.all([api('/api/admin/themes'), updatesPromise]);
      if (updatesResult) {
        if (updatesResult.ok) {
          const data = updatesResult.out.data || {};
          updateInfo = {
            enabled: data.enabled !== false,
            states: data.states && typeof data.states === 'object' ? data.states : {},
          };
          updateError = '';
        } else {
          updateInfo = { enabled: true, states: {} };
          updateError = (updatesResult.err && updatesResult.err.message) || '更新检查失败';
        }
      }
      const themes = Array.isArray(res.data.themes) ? res.data.themes : [];
      const active = res.data.active || '';
      const hasUsable = Boolean(active);
      const grid = h('div', { class: 'theme-grid' }, themes.map((theme) => {
        const isActive = theme.id === active;
        const update = theme.repository ? updateInfo.states[theme.id] : null;
        const hasUpdate = Boolean(update && update.has_update && update.latest);
        return h('article', { class: `theme-card ${isActive ? 'is-active' : ''}`.trim() },
          themePreview(theme),
          h('div', { class: 'theme-body' },
            h('div', { class: 'theme-title-row' },
              h('h3', { class: 'theme-name' }, theme.name || theme.id),
              isActive ? h('span', { class: 'chip chip-accent' }, '当前使用') : null),
            h('p', { class: 'theme-desc' }, theme.description || '未提供描述'),
            h('p', { class: 'theme-meta' },
              `v${theme.version || '0.0.0'}`,
              theme.author ? ` · ${theme.author}` : '',
              ` · ${theme.id}`),
            themeUpdateNote(theme, update),
            h('div', { class: 'theme-actions' },
              isActive ? button('正在使用', { icon: 'check', size: 'sm', disabled: true })
                : button('切换到此主题', {
                  icon: 'swap', size: 'sm', variant: 'primary', disabled: demo,
                  title: demo ? '演示站主题为只读体验' : '切换到此主题',
                  onClick: async (event) => {
                    const btn = event.currentTarget;
                    setButtonBusy(btn, true, '切换中…');
                    try {
                      await api(`/api/admin/themes/${encodeURIComponent(theme.id)}/activate`, { method: 'POST' });
                      toast('主题已热切换，无需重启服务', 'success');
                      await load();
                    } catch (err) { toast(err.message, 'error'); } finally { setButtonBusy(btn, false); }
                  },
                }),
              theme.repository ? button(hasUpdate ? `更新到 v${update.latest}` : '在线更新', {
                icon: 'refresh', size: 'sm', variant: hasUpdate ? 'primary' : 'secondary', disabled: demo,
                title: demo ? '演示站主题为只读体验' : `从 GitHub 仓库 ${theme.repository} 更新主题`,
                onClick: async (event) => {
                  const btn = event.currentTarget;
                  const ok = await confirmDialog({
                    title: '在线更新主题',
                    message: `将从 GitHub 仓库「${theme.repository}」下载最新 Release 并原子替换主题文件，主题设置会保留。`,
                    confirmText: '开始更新',
                  });
                  if (!ok) return;
                  setButtonBusy(btn, true, '更新中…');
                  try {
                    const out = await api(`/api/admin/themes/${encodeURIComponent(theme.id)}/update`, { method: 'POST' });
                    const version = out.data && out.data.latest_version;
                    toast(`主题「${theme.name}」已更新${version ? `至 v${version}` : ''}`, 'success');
                    await load();
                  } catch (err) { toast(err.message, 'error'); } finally { setButtonBusy(btn, false); }
                },
              }) : null,
              button('删除', {
                icon: 'trash', size: 'sm', variant: 'ghost', disabled: demo || isActive,
                title: isActive ? '当前启用的主题不能删除，请先切换到其他主题' : (demo ? '演示站主题为只读体验' : '删除主题'),
                onClick: async () => {
                  if (isActive) return;
                  const ok = await confirmDialog({ title: '删除主题', message: `确定删除主题「${theme.name}」吗？`, confirmText: '删除' });
                  if (!ok) return;
                  try { await api(`/api/admin/themes/${encodeURIComponent(theme.id)}`, { method: 'DELETE' }); toast('主题已删除', 'success'); await load(); } catch (err) { toast(err.message, 'error'); }
                },
              }))));
      }));

      const checkBtn = button('检查更新', {
        icon: 'refresh', size: 'sm', disabled: demo,
        title: demo ? '演示站主题为只读体验' : '检查更新',
      });
      async function checkUpdates() {
        setButtonBusy(checkBtn, true, '检查中…');
        try {
          const out = await api('/api/admin/themes/updates/check', { method: 'POST' });
          const data = out.data || {};
          updateInfo = {
            enabled: data.enabled !== false,
            states: data.states && typeof data.states === 'object' ? data.states : {},
          };
          updateError = '';
          toast('更新检查完成', 'success');
          await load({ skipUpdates: true });
        } catch (err) {
          toast((err && err.message) || '检查更新失败，请稍后重试。', 'error');
        } finally {
          setButtonBusy(checkBtn, false);
        }
      }
      checkBtn.addEventListener('click', checkUpdates);

      const actionErrorText = h('span');
      const actionRetryBtn = button('重试', { icon: 'refresh', size: 'sm' });
      const actionError = h('div', { class: 'notice notice-warning theme-action-error', role: 'alert', hidden: true },
        svgIcon('info'), actionErrorText, actionRetryBtn);
      let retryAction = null;
      function clearActionError() {
        actionError.hidden = true;
        actionErrorText.textContent = '';
        retryAction = null;
      }
      function showActionError(message, retry) {
        actionErrorText.textContent = message || '操作失败，请稍后重试。';
        retryAction = retry || null;
        actionRetryBtn.hidden = !retryAction;
        actionError.hidden = false;
        actionError.scrollIntoView({ behavior: motionBehavior(), block: 'center' });
      }
      actionRetryBtn.addEventListener('click', () => {
        const fn = retryAction;
        if (fn) fn();
      });

      const officialBtn = button('安装官方主题 Mote Folio', {
        icon: 'download', variant: 'primary', disabled: demo,
        title: demo ? '演示站主题为只读体验' : '从官方仓库下载并安装主题',
      });
      officialBtn.addEventListener('click', () => installOfficial());

      async function installOfficial() {
        clearActionError();
        const btn = officialBtn;
        setButtonBusy(btn, true, '安装中…');
        try {
          const out = await api('/api/admin/themes/install-official', { method: 'POST' });
          const data = out.data || {};
          const name = (data.theme && data.theme.name) || 'Mote Folio';
          if (data.activated) {
            toast(`官方主题「${name}」已安装并启用`, 'success');
          } else {
            const current = data.active || active;
            toast(current
              ? `官方主题已安装，当前仍使用主题「${current}」，可在主题列表中手动切换`
              : '官方主题已安装，请在主题列表中手动启用', 'success');
          }
          await load();
        } catch (err) {
          const msg = (err && err.message) || '安装官方主题失败，请检查网络后重试。';
          showActionError(`${msg} 请点击重试重新安装。`, installOfficial);
          toast(msg, 'error');
        } finally {
          setButtonBusy(btn, false);
        }
      }

      async function uploadTheme() {
        clearActionError();
        const file = fileInput.files && fileInput.files[0];
        if (!file) {
          showActionError('请选择 .zip 主题包。', null);
          toast('请选择 .zip 主题包', 'error');
          return;
        }
        if (!/\.zip$/i.test(file.name)) {
          showActionError('仅支持 .zip 主题包。', null);
          toast('仅支持 .zip 主题包', 'error');
          return;
        }
        if (file.size > 30 * 1024 * 1024) {
          showActionError('主题包不能超过 30MB。', null);
          toast('主题包不能超过 30MB', 'error');
          return;
        }
        const form = new FormData();
        form.append('file', file);
        setButtonBusy(uploadBtn, true, '上传中…');
        try {
          const out = await api('/api/admin/themes/install', { method: 'POST', body: form });
          const name = (out.data && out.data.name) || '主题';
          toast(out.data && out.data.replaced ? `主题「${name}」已更新` : `主题「${name}」安装完成`, 'success');
          fileInput.value = '';
          await load();
        } catch (err) {
          const msg = (err && err.message) || '上传主题包失败，请稍后重试。';
          showActionError(`${msg} 请检查主题包后重试。`, uploadTheme);
          toast(msg, 'error');
        } finally {
          setButtonBusy(uploadBtn, false);
        }
      }
      uploadBtn.onclick = uploadTheme;

      const emptyCard = !hasUsable
        ? card('还没有可用主题', '公开首页在安装并启用主题前会返回 503。推荐一键安装官方主题 Mote Folio（自动下载、校验并启用），也可以上传本地 .zip 主题包。', [
          h('div', { class: 'theme-empty-actions' }, officialBtn),
          h('p', { class: 'field-hint' }, '无法访问 GitHub 时，可使用下方“安装或更新主题”上传本地主题包。'),
        ])
        : null;

      const settings = await themeSettingsPage({ ctx, embedded: true });
      const children = [
        demo ? h('div', { class: 'notice notice-warning' }, svgIcon('info'),
          h('span', {}, '演示站的主题为只读体验，不能上传、安装、切换或删除主题。')) : null,
        actionError,
        emptyCard,
        card('主题', '主题按目录存放，切换立即生效。必须保留一个启用的主题，启用中的主题需先切换后才能删除；已安装主题损坏或缺失时会自动回退到可用主题。', [
          updateError ? h('p', {
            class: 'theme-update theme-update-failure', role: 'status', title: updateError,
          }, '更新检查失败，请点击“检查更新”重试') : null,
          themes.length ? grid : h('p', { class: 'muted' }, '尚未安装任何主题。'),
        ], updateInfo.enabled !== false ? checkBtn : null),
        settings,
        card('安装或更新主题', '上传 .zip 包，根目录或单层包装目录中需包含 theme.json 与 index.html；上传同名主题包会原子更新主题文件并保留主题设置。服务端已做 Zip Slip 路径穿越校验。', [
          h('div', { class: 'theme-upload' }, field('主题包', fileInput), uploadBtn),
          h('pre', { class: 'code-block' }, `{\n  "id": "paper",\n  "name": "Paper",\n  "version": "1.0.0",\n  "author": "you",\n  "description": "A quiet reading theme.",\n  "preview": "preview.png"\n}`),
          h('p', { class: 'field-hint' }, `主题目录：${res.data.dir || '数据目录/themes'}`),
        ]),
      ].filter(Boolean);
      root.replaceChildren(...children);
    } catch (err) {
      root.replaceChildren(errorState(err, load));
    }
  };
  await load();
  return root;
}

/* ------------------------------------------------------------------ */
/* Routes                                                              */
/* ------------------------------------------------------------------ */

export const insightRoutes = [
  {
    path: ['links'], title: '友链', subtitle: '审核申请、维护友链与排序',
    nav: 'links', module: 'links', render: linksPage,
  },
  {
    path: ['detection'], title: '检测', subtitle: '探针配置与 HTTP 200 站点监测',
    nav: 'detection', modules: ['probe', 'monitor'], render: detectionPage,
  },
  {
    path: ['stats'], title: '数据统计', subtitle: '流量、可用性与站内内容洞察',
    nav: 'stats', module: 'stats', render: statsPage,
  },
  {
    path: ['modules'], title: '模块管理', subtitle: '一键开关内置功能模块',
    nav: 'modules', render: modulesPage,
  },
  {
    path: ['themes'], title: '主题管理', subtitle: '切换、安装主题并配置当前主题',
    nav: 'themes', render: themesPage,
  },
];
