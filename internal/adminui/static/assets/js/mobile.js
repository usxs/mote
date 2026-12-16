/* Mote admin — mobile app pairing and paired-device management. */

import {
  api, h, svgIcon, button, field, openModal, toast, confirmDialog,
  emptyState, errorState, loadingState, formatDateTime, formatRelative,
  setButtonBusy, copyText, state, identifyDevice, deviceGlyph, collapsibleList,
} from './core.js?v=0.9.7';

function sectionCard(title, { description = '', actions = null, body = null, className = '' } = {}) {
  return h('section', { class: `card settings-section ${className}`.trim() },
    h('div', { class: 'card-header' },
      h('div', {},
        h('h2', { class: 'card-title' }, title),
        description ? h('p', { class: 'card-desc' }, description) : null),
      actions ? h('div', { class: 'card-actions' }, actions) : null),
    h('div', { class: 'card-body' }, body));
}

function showBindModal(data, { onBound = null } = {}) {
  const urlInput = h('input', {
    class: 'input mono',
    type: 'text',
    readonly: true,
    value: data.url || '',
    'aria-label': '绑定站点 URL',
  });
  const keyInput = h('input', {
    class: 'input mono',
    type: 'text',
    readonly: true,
    value: data.key || '',
    'aria-label': '绑定 API Key',
  });
  const copy = (value, label) => button(label, {
    size: 'sm',
    icon: 'copy',
    onClick: async () => {
      const ok = await copyText(value || '');
      toast(ok ? '已复制' : '复制失败，请手动选择', ok ? 'success' : 'error');
    },
  });
  const qr = data.qr_data_url
    ? h('img', {
      class: 'totp-qr mobile-bind-qr',
      src: data.qr_data_url,
      width: '240',
      height: '240',
      alt: 'Mote iOS App 绑定二维码',
    })
    : h('p', { class: 'muted' }, '二维码生成失败，请使用下方手动绑定信息。');
  const manual = h('details', { class: 'mobile-bind-manual' },
    h('summary', {}, '手动绑定信息'),
    h('div', { class: 'form-stack' },
      h('p', { class: 'muted' }, '无摄像头环境或 Xcode 模拟器调试时，可手动输入以下信息。'),
      field('站点 URL', urlInput),
      field('API Key', keyInput),
      h('div', { class: 'row-inline' },
        copy(data.url, '复制 URL'),
        copy(data.key, '复制 Key'),
        copy(data.qr_content, '复制二维码内容'))));
  const content = h('div', { class: 'form-stack' },
    h('p', { class: 'muted' }, '用 Mote iOS App 扫描下方二维码。二维码内容包含站点地址和新创建的 write API Key；扫码绑定成功后此窗口会自动关闭。'),
    qr,
    h('div', { class: 'notice notice-warning' }, svgIcon('alert-circle'),
      h('span', {}, data.warning || '二维码等同于超级管理员凭证，请勿分享或保存。')),
    h('p', { class: 'muted' }, '此二维码不会过期；只要对应的 API Key 未被移除，扫码即可绑定。每次生成都会创建新的 Key。'),
    manual);
  const keyID = data.api_key && data.api_key.id ? Number(data.api_key.id) : null;
  let modal = null;
  let closed = false;
  let pollTimer = null;
  const stopPolling = () => {
    if (pollTimer) {
      clearInterval(pollTimer);
      pollTimer = null;
    }
  };
  const checkBinding = async () => {
    if (closed || !keyID) return;
    try {
      const res = await api('/api/admin/api-keys');
      const keys = Array.isArray(res.data) ? res.data : [];
      const boundKey = keys.find((item) => Number(item.id) === keyID);
      if (boundKey && (Number(boundKey.last_used_at) > 0 || boundKey.last_used_device)) {
        closed = true;
        stopPolling();
        if (modal) modal.close();
        toast('绑定成功，设备已连接', 'success');
        onBound?.();
      } else if (!boundKey) {
        closed = true;
        stopPolling();
      }
    } catch {
      /* Transient network failure: keep the QR visible and try again. */
    }
  };
  modal = openModal({
    title: '绑定 Mote iOS App',
    body: content,
    size: 'lg',
    footer: button('完成', {
      variant: 'primary',
      onClick: () => { if (modal) modal.close(); },
    }),
    onClose: () => {
      closed = true;
      stopPolling();
    },
  });
  if (keyID) {
    pollTimer = window.setInterval(checkBinding, 2000);
    window.setTimeout(checkBinding, 1200);
  }
}

async function generateBind(event, onCreated) {
  const trigger = event && event.currentTarget;
  setButtonBusy(trigger, true, '生成中…');
  try {
    const res = await api('/api/admin/mobile/bind', { method: 'POST' });
    showBindModal(res.data || {}, { onBound: onCreated });
    onCreated?.();
    toast('绑定二维码已生成', 'success');
  } catch (err) {
    toast(err.message, 'error');
  } finally {
    setButtonBusy(trigger, false);
  }
}

async function mobilePage() {
  const demo = Boolean(state.demo || (state.me && state.me.demo));
  if (demo) {
    return h('div', { class: 'page-stack' },
      sectionCard('移动端 App', {
        description: '演示站不提供设备绑定与凭据管理。',
        body: h('div', { class: 'notice notice-warning' }, svgIcon('alert-circle'),
          h('span', {}, '演示站无法生成绑定二维码或管理已绑定设备。你仍可在正式站点使用移动端 App。')),
      }));
  }

  let devicesExpanded = false;
  const devicesBody = h('div', { class: 'session-list' }, loadingState('正在加载已绑定设备…'));

  async function removeDevice(device, onChanged, event) {
    const trigger = event && event.currentTarget;
    const ok = await confirmDialog({
      title: '移除绑定设备',
      message: '确定移除这台设备吗？该设备上的 App 将立即失去访问权限，需要重新扫码绑定。',
      confirmText: '移除',
    });
    if (!ok) return;
    setButtonBusy(trigger, true, '移除中…');
    try {
      await api(`/api/admin/api-keys/${encodeURIComponent(device.id)}`, { method: 'DELETE' });
      toast('设备已移除', 'success');
      onChanged();
    } catch (err) {
      toast(err.message, 'error');
      setButtonBusy(trigger, false);
    }
  }

  function renderDevice(device, onChanged) {
    const connected = Boolean(device.last_used_at);
    const model = (device.last_used_device || '').trim();
    const title = model || (connected ? '未知设备' : '等待 App 连接');
    const profile = identifyDevice({ name: `${title} ${device.name || ''}`, defaultForm: 'phone' });
    const ip = device.last_used_ip || '—';
    const lastSeen = connected ? `上次访问 ${formatRelative(device.last_used_at)}` : '尚未访问';
    return h('div', { class: 'key-row mobile-device-row' },
      h('span', { class: 'session-icon' }, deviceGlyph(profile)),
      h('div', { class: 'key-info' },
        h('div', { class: 'key-name' },
          h('span', { class: 'row-title', title: title }, title),
          h('span', { class: `badge badge-${connected ? 'published' : 'muted'}` },
            connected ? '已绑定' : '待连接')),
        h('div', { class: 'row-sub' }, h('span', {}, 'IP '), h('code', { class: 'mono' }, ip)),
        h('div', { class: 'row-sub' },
          `${lastSeen} · 创建于 ${formatDateTime(device.created_at)}`),
        h('div', { class: 'row-sub' }, h('span', { class: 'muted small' }, device.name || 'Mote iOS App'))),
      button('', {
        variant: 'ghost',
        size: 'sm',
        icon: 'trash',
        title: '移除设备',
        ariaLabel: `移除设备 ${title}`,
        onClick: (event) => removeDevice(device, onChanged, event),
      }));
  }

  async function loadDevices() {
    devicesBody.replaceChildren(loadingState('正在加载已绑定设备…'));
    try {
      const res = await api('/api/admin/api-keys');
      const keys = Array.isArray(res.data) ? res.data : [];
      const devices = keys.filter((key) => key.scope === 'write'
        && String(key.name || '').startsWith('iOS App ·'));
      if (!devices.length) {
        devicesBody.replaceChildren(emptyState({
          icon: 'key',
          title: '还没有绑定设备',
          description: '点击右上角生成绑定二维码，然后使用 Mote iOS App 扫码。',
        }));
        return;
      }
      collapsibleList(devicesBody, devices, {
        limit: 4,
        unit: '台设备',
        expanded: devicesExpanded,
        onToggle: (value) => { devicesExpanded = value; },
        renderItem: (device) => renderDevice(device, loadDevices),
      });
    } catch (err) {
      devicesBody.replaceChildren(errorState(err, loadDevices));
    }
  }

  const generate = button('生成绑定二维码', {
    variant: 'primary',
    icon: 'key',
    size: 'sm',
    onClick: (event) => generateBind(event, loadDevices),
  });
  const refresh = button('刷新', {
    icon: 'refresh',
    size: 'sm',
    onClick: () => loadDevices(),
  });

  const root = h('div', { class: 'page-stack' },
    sectionCard('绑定新设备', {
      description: '让 Mote iOS App 获得该站点的管理权限。每台设备使用独立的个人令牌。',
      actions: generate,
      body: h('div', { class: 'form-stack' },
        h('div', { class: 'notice notice-warning' }, svgIcon('alert-circle'),
          h('span', {}, '二维码等同于超级管理员凭证，绑定过程会为 App 颁发具有超级管理员权限的个人令牌。不要分享或保存绑定二维码，并妥善保管已绑定设备。')),
        h('p', { class: 'muted' }, '扫码后 App 会先验证令牌，再写入系统 Keychain。若不再使用某台设备，可在下方立即移除。')),
    }),
    sectionCard('已绑定设备', {
      description: '显示通过二维码绑定到该站点的手机及其最近访问信息。',
      actions: refresh,
      body: devicesBody,
    }));

  loadDevices();
  return root;
}

export const mobileRoutes = [
  {
    path: ['mobile'],
    title: '移动端 App',
    subtitle: '扫码绑定设备并管理已授权手机',
    nav: 'mobile',
    render: mobilePage,
  },
];
