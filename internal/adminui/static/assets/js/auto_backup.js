/* Mote admin — automatic backup settings, status and local file list. */

import {
  api, h, svgIcon, button, linkButton, field, setFieldStatus, checkboxField,
  toast, confirmDialog, formatBytes, setButtonBusy, flashButtonSuccess, textInput,
  collapsibleList, motionBehavior,
} from './core.js?v=1.1.3';

const POLL_INTERVAL = 2000;
const DEFAULT_TIMEZONE = 'Asia/Shanghai';

function option(value, label, selected = false) {
  return h('option', { value, selected }, label);
}

function formatSiteTime(ts, timezone) {
  const n = Number(ts);
  if (!n) return '—';
  const date = new Date(n * 1000);
  if (Number.isNaN(date.getTime())) return '—';
  const tz = timezone || DEFAULT_TIMEZONE;
  try {
    const parts = new Intl.DateTimeFormat('en-CA', {
      timeZone: tz,
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
      hourCycle: 'h23',
    }).formatToParts(date);
    const values = {};
    for (const part of parts) values[part.type] = part.value;
    return `${values.year}-${values.month}-${values.day} ${values.hour}:${values.minute}`;
  } catch {
    const pad = (v) => String(v).padStart(2, '0');
    return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`;
  }
}

function phaseLabel(phase) {
  switch (phase) {
    case 'creating_local': return '正在生成本地备份';
    case 'pruning_local': return '正在清理本地备份';
    case 'uploading': return '正在上传远程备份';
    case 'waiting_retry': return '上传失败，等待重试';
    case 'pruning_remote': return '正在清理远程备份';
    default: return '空闲';
  }
}

function failurePhaseLabel(phase) {
  if (phase === 'backup') return '本地备份';
  if (phase === 'upload') return '远程上传';
  return '备份任务';
}

function remoteLabel(type) {
  if (type === 'webdav') return 'WebDAV';
  if (type === 's3') return 'S3';
  if (type === 'off') return '未启用远程存储';
  return '';
}

function resultBadge(result) {
  const map = {
    success: ['成功', 'badge-published'],
    failed: ['失败', 'badge-spam'],
    skipped: ['已跳过', 'badge-muted'],
  };
  const item = map[result];
  if (!item) return null;
  return h('span', { class: `badge ${item[1]}` }, item[0]);
}

function statusRow(label, ...value) {
  return h('div', { class: 'auto-backup-status-row' },
    h('span', { class: 'auto-backup-status-label' }, label),
    h('span', { class: 'auto-backup-status-value' }, ...value));
}

function parseInteger(input) {
  const raw = String(input.value ?? '').trim();
  if (!/^\d+$/.test(raw)) return NaN;
  return Number(raw);
}

export function autoBackupPanel({ demo = false } = {}) {
  const readOnly = Boolean(demo);
  let panelRoot = null;
  let loaded = false;
  let lastRunning = false;
  let savedSecretKeySet = false;
  let savedSessionTokenSet = false;
  let pollTimer = 0;
  let pollFailures = 0;

  const errorBox = h('div', { class: 'form-error', role: 'alert', hidden: true });
  const loadErrorBox = h('div', { class: 'notice notice-danger', hidden: true });
  const loadErrorText = h('span', {});
  const loadRetryBtn = button('重试', { size: 'sm', icon: 'refresh' });
  loadErrorBox.append(svgIcon('alert-circle'), loadErrorText, loadRetryBtn);

  const enabledField = checkboxField('启用自动备份', false, {
    hint: '按计划在本地生成备份，并可按需自动上传到远程存储。',
  });

  const frequencySelect = h('select', { class: 'input' },
    option('interval', '按间隔小时', true),
    option('daily', '每天定时'),
    option('weekly', '每周定时'));
  const intervalHoursInput = textInput('24', {
    type: 'number', min: '1', max: '168', step: '1', inputmode: 'numeric',
  });
  const dailyTimeInput = textInput('03:00', { type: 'time' });
  const weeklyDaySelect = h('select', { class: 'input' },
    option('1', '周一'),
    option('2', '周二'),
    option('3', '周三'),
    option('4', '周四'),
    option('5', '周五'),
    option('6', '周六'),
    option('7', '周日', true));
  const weeklyTimeInput = textInput('03:00', { type: 'time' });
  const keepInput = textInput('7', {
    type: 'number', min: '0', max: '100', step: '1', inputmode: 'numeric',
  });

  const intervalGroup = h('div', { class: 'auto-backup-freq-group' },
    field('间隔（小时）', intervalHoursInput, { hint: '支持 1–168 小时。' }));
  const dailyGroup = h('div', { class: 'auto-backup-freq-group', hidden: true },
    field('每日时间', dailyTimeInput, { hint: '按站点时区执行。' }));
  const weeklyGroup = h('div', { class: 'form-grid auto-backup-freq-group', hidden: true },
    field('星期', weeklyDaySelect),
    field('时间', weeklyTimeInput, { hint: '按站点时区执行。' }));

  const remoteTypeSelect = h('select', { class: 'input' },
    option('off', '不启用', true),
    option('webdav', 'WebDAV'),
    option('s3', 'S3 兼容存储'));

  const httpWarning = h('div', { class: 'notice notice-warning', hidden: true },
    svgIcon('alert-circle'),
    h('span', {}, '当前远程地址使用 HTTP 明文传输，凭据和备份内容可能被窃听，建议改用 HTTPS。'));

  const webdavURLInput = textInput('', {
    type: 'url', placeholder: 'https://dav.example.com/remote.php/dav/files/user', spellcheck: 'false', autocomplete: 'off',
  });
  const webdavDirInput = textInput('/mote-backups', { placeholder: '/mote-backups', spellcheck: 'false', autocomplete: 'off' });
  const webdavUserInput = textInput('', { autocomplete: 'off' });
  const webdavPasswordInput = h('input', {
    class: 'input', type: 'password', autocomplete: 'new-password',
  });
  const webdavPasswordField = field('密码', webdavPasswordInput, {
    hint: '仅保存在服务端，不会在页面回显。',
    status: '尚未设置',
  });
  const webdavGroup = h('div', { class: 'form-stack auto-backup-remote-group', hidden: true },
    h('div', { class: 'form-grid' },
      field('WebDAV 地址', webdavURLInput, { hint: '例如 https://dav.example.com/dav。' }),
      field('远程目录', webdavDirInput, { hint: '以 / 开头，默认 /mote-backups。' })),
    h('div', { class: 'form-grid' },
      field('用户名', webdavUserInput, { hint: '可选，取决于服务端配置。' }),
      webdavPasswordField));

  const s3EndpointInput = textInput('', {
    type: 'url', placeholder: 'https://s3.example.com', spellcheck: 'false', autocomplete: 'off',
  });
  const s3RegionInput = textInput('us-east-1', { placeholder: 'us-east-1', spellcheck: 'false', autocomplete: 'off' });
  const s3BucketInput = textInput('', { spellcheck: 'false', autocomplete: 'off' });
  const s3PrefixInput = textInput('mote-backups/', { placeholder: 'mote-backups/', spellcheck: 'false', autocomplete: 'off' });
  const s3AccessKeyInput = textInput('', { spellcheck: 'false', autocomplete: 'off' });
  const s3SecretKeyInput = h('input', {
    class: 'input', type: 'password', autocomplete: 'new-password',
  });
  const s3SecretKeyField = field('Secret Key', s3SecretKeyInput, {
    hint: '仅保存在服务端，不会在页面回显。',
    status: '尚未设置',
  });
  const s3SessionTokenInput = h('input', {
    class: 'input', type: 'password', autocomplete: 'new-password',
  });
  const s3SessionTokenField = field('Session Token（可选）', s3SessionTokenInput, {
    hint: '使用临时凭据时填写；仅保存在服务端。',
    status: '尚未设置',
  });
  const s3PathStyleField = checkboxField('使用 Path-Style 访问', true, {
    hint: '兼容 MinIO 等自建对象存储；AWS S3 通常可关闭。',
  });
  const s3Group = h('div', { class: 'form-stack auto-backup-remote-group', hidden: true },
    h('div', { class: 'form-grid' },
      field('Endpoint', s3EndpointInput, { hint: '兼容 S3 的服务地址。' }),
      field('Region', s3RegionInput, { hint: '默认 us-east-1。' })),
    h('div', { class: 'form-grid' },
      field('Bucket', s3BucketInput, { hint: '备份文件将上传到该存储桶。' }),
      field('Prefix', s3PrefixInput, { hint: '对象键前缀，默认 mote-backups/。' })),
    h('div', { class: 'form-grid' },
      field('Access Key', s3AccessKeyInput),
      s3SecretKeyField),
    s3SessionTokenField,
    s3PathStyleField);

  const notifyFailureField = checkboxField('失败时发送通知', false, {
    hint: '备份或远程上传最终失败时，通过已配置的邮件 / Bark 通知；需先在「通知设置」中启用。',
  });

  const testBtn = button('测试连接', { icon: 'link' });
  const runBtn = button('立即备份', { icon: 'database' });
  const saveBtn = button('保存设置', { variant: 'primary', icon: 'check', type: 'submit' });

  let statusList = null;
  let statusNotices = null;
  let filesList = null;
  let filesCount = null;
  let filesExpanded = false;

  function showFormError(message) {
    errorBox.textContent = message || '';
    errorBox.hidden = !message;
    if (message) errorBox.scrollIntoView({ behavior: motionBehavior(), block: 'center' });
  }

  function updateFrequencyFields() {
    const value = frequencySelect.value;
    intervalGroup.hidden = value !== 'interval';
    dailyGroup.hidden = value !== 'daily';
    weeklyGroup.hidden = value !== 'weekly';
  }

  function updateHTTPWarning() {
    const type = remoteTypeSelect.value;
    let raw = '';
    if (type === 'webdav') raw = webdavURLInput.value.trim();
    else if (type === 's3') raw = s3EndpointInput.value.trim();
    httpWarning.hidden = !/^http:\/\//i.test(raw);
  }

  function updateRemoteFields() {
    const type = remoteTypeSelect.value;
    webdavGroup.hidden = type !== 'webdav';
    s3Group.hidden = type !== 's3';
    updateHTTPWarning();
    updateActionState();
  }

  function updateActionState() {
    if (readOnly) {
      saveBtn.disabled = true;
      testBtn.disabled = true;
      runBtn.disabled = true;
      return;
    }
    saveBtn.disabled = !loaded || saveBtn.classList.contains('is-busy') || saveBtn.classList.contains('is-success');
    testBtn.disabled = !loaded || testBtn.classList.contains('is-busy') || testBtn.classList.contains('is-success')
      || remoteTypeSelect.value === 'off';
    runBtn.disabled = !loaded || runBtn.classList.contains('is-busy') || lastRunning;
  }

  function flashSuccess(btn, label) {
    flashButtonSuccess(btn, label);
    updateActionState();
    window.setTimeout(() => {
      if (panelRoot && panelRoot.isConnected) updateActionState();
    }, 1700);
  }

  function setCredentialStatuses(webdavSet, secretSet, tokenSet) {
    setFieldStatus(webdavPasswordField, webdavSet ? '已设置，留空保持不变' : '尚未设置');
    setFieldStatus(s3SecretKeyField, secretSet ? '已设置，留空保持不变' : '尚未设置');
    setFieldStatus(s3SessionTokenField, tokenSet ? '已设置，留空保持不变' : '尚未设置');
  }

  function fillForm(payload) {
    const cfg = payload.config || {};
    const remote = cfg.remote || {};
    const webdav = remote.webdav || {};
    const s3 = remote.s3 || {};

    enabledField.control.checked = Boolean(cfg.enabled);
    frequencySelect.value = cfg.frequency || 'interval';
    intervalHoursInput.value = String(cfg.interval_hours || 24);
    dailyTimeInput.value = cfg.daily_time || '03:00';
    weeklyDaySelect.value = String(cfg.weekly_day || 7);
    weeklyTimeInput.value = cfg.weekly_time || '03:00';
    keepInput.value = String(cfg.keep ?? 7);
    notifyFailureField.control.checked = Boolean(cfg.notify_on_failure);

    remoteTypeSelect.value = remote.type || 'off';
    webdavURLInput.value = webdav.url || '';
    webdavDirInput.value = webdav.directory || '/mote-backups';
    webdavUserInput.value = webdav.username || '';
    webdavPasswordInput.value = '';

    s3EndpointInput.value = s3.endpoint || '';
    s3RegionInput.value = s3.region || 'us-east-1';
    s3BucketInput.value = s3.bucket || '';
    s3PrefixInput.value = s3.prefix || 'mote-backups/';
    s3AccessKeyInput.value = s3.access_key || '';
    s3SecretKeyInput.value = '';
    s3SessionTokenInput.value = '';
    s3PathStyleField.control.checked = s3.path_style !== false;

    savedSecretKeySet = Boolean(s3.secret_key_set);
    savedSessionTokenSet = Boolean(s3.session_token_set);
    setCredentialStatuses(Boolean(webdav.password_set), savedSecretKeySet, savedSessionTokenSet);

    updateFrequencyFields();
    updateRemoteFields();
  }

  function collectConfig() {
    const webdavPassword = webdavPasswordInput.value;
    const s3SecretKey = s3SecretKeyInput.value;
    const s3SessionToken = s3SessionTokenInput.value;
    return {
      enabled: enabledField.control.checked,
      frequency: frequencySelect.value,
      interval_hours: parseInteger(intervalHoursInput),
      daily_time: dailyTimeInput.value || '03:00',
      weekly_day: parseInteger(weeklyDaySelect),
      weekly_time: weeklyTimeInput.value || '03:00',
      keep: parseInteger(keepInput),
      notify_on_failure: notifyFailureField.control.checked,
      remote: {
        type: remoteTypeSelect.value,
        webdav: {
          url: webdavURLInput.value.trim(),
          directory: webdavDirInput.value.trim(),
          username: webdavUserInput.value.trim(),
          password: webdavPassword,
        },
        s3: {
          endpoint: s3EndpointInput.value.trim(),
          region: s3RegionInput.value.trim(),
          bucket: s3BucketInput.value.trim(),
          prefix: s3PrefixInput.value.trim(),
          access_key: s3AccessKeyInput.value.trim(),
          secret_key: s3SecretKey,
          session_token: s3SessionToken,
          path_style: s3PathStyleField.control.checked,
        },
      },
    };
  }

  function validateForm() {
    const frequency = frequencySelect.value;
    if (frequency === 'interval') {
      const hours = parseInteger(intervalHoursInput);
      if (!Number.isInteger(hours) || hours < 1 || hours > 168) {
        return '间隔小时数必须是 1 到 168 的整数';
      }
    } else if (frequency === 'daily') {
      if (!dailyTimeInput.value) return '请选择每日备份时间';
    } else if (frequency === 'weekly') {
      if (!weeklyTimeInput.value) return '请选择每周备份时间';
    }
    const keep = parseInteger(keepInput);
    if (!Number.isInteger(keep) || keep < 0 || keep > 100) {
      return '保留份数必须是 0 到 100 的整数（0 表示不自动清理）';
    }
    const type = remoteTypeSelect.value;
    if (type === 'webdav') {
      if (!webdavURLInput.value.trim()) return '请填写 WebDAV 地址';
    } else if (type === 's3') {
      if (!s3EndpointInput.value.trim()) return '请填写 S3 Endpoint';
      if (!s3BucketInput.value.trim()) return '请填写 S3 Bucket';
      if (!s3AccessKeyInput.value.trim()) return '请填写 S3 Access Key';
      if (!s3SecretKeyInput.value && !savedSecretKeySet) return '请填写 S3 Secret Key';
    }
    return '';
  }

  function renderStatus(payload) {
    const cfg = payload.config || {};
    const st = payload.state || {};
    const tz = payload.timezone || DEFAULT_TIMEZONE;
    const running = Boolean(payload.running);
    const phase = payload.phase || st.phase || 'idle';

    const rows = [];
    rows.push(statusRow('当前状态',
      h('span', { class: `badge ${running ? 'badge-published' : 'badge-muted'}` },
        running ? `运行中 · ${phaseLabel(phase)}` : '空闲')));

    const backupParts = [];
    const backupResult = st.last_backup_result;
    if (!st.last_backup_at && !backupResult) {
      backupParts.push('尚未执行');
    } else {
      const badge = resultBadge(backupResult);
      if (badge) backupParts.push(badge);
      if (st.last_backup_at) backupParts.push(formatSiteTime(st.last_backup_at, tz));
      if (backupResult === 'success' && st.last_backup_file) {
        const size = st.last_backup_size ? `（${formatBytes(st.last_backup_size)}）` : '';
        backupParts.push(`${st.last_backup_file}${size}`);
      }
    }
    rows.push(statusRow('上次本地备份', ...backupParts));

    const uploadParts = [];
    const uploadResult = st.last_upload_result;
    const remoteType = cfg.remote && cfg.remote.type ? cfg.remote.type : 'off';
    if (!st.last_upload_at && !uploadResult) {
      uploadParts.push(remoteType === 'off' ? '未启用远程存储' : '尚未执行');
    } else if (uploadResult === 'skipped') {
      const badge = resultBadge('skipped');
      if (badge) uploadParts.push(badge);
      uploadParts.push('未启用远程存储');
    } else {
      const badge = resultBadge(uploadResult);
      if (badge) uploadParts.push(badge);
      if (st.last_upload_at) uploadParts.push(formatSiteTime(st.last_upload_at, tz));
      const label = remoteLabel(st.last_upload_remote || remoteType);
      if (label) uploadParts.push(label);
    }
    rows.push(statusRow('上次远程上传', ...uploadParts));

    const nextParts = [];
    if (!cfg.enabled) {
      nextParts.push('自动备份未启用');
    } else if (st.next_run_at) {
      nextParts.push(`${formatSiteTime(st.next_run_at, tz)}（${tz}）`);
    } else {
      nextParts.push('等待调度');
    }
    rows.push(statusRow('下次计划执行', ...nextParts));
    statusList.replaceChildren(...rows);

    const notices = [];
    if (st.cleanup_warning) {
      notices.push(h('div', { class: 'notice notice-warning' }, svgIcon('alert-circle'),
        h('span', {}, `清理警告：${st.cleanup_warning}`)));
    }
    let errorMessage = '';
    let errorPhase = st.last_error_phase;
    if (st.last_error) {
      errorMessage = st.last_error;
    } else if (st.last_backup_result === 'failed' && st.last_backup_error) {
      errorMessage = st.last_backup_error;
      errorPhase = 'backup';
    } else if (st.last_upload_result === 'failed' && st.last_upload_error) {
      errorMessage = st.last_upload_error;
      errorPhase = 'upload';
    }
    if (errorMessage) {
      const when = st.last_error_at ? `（${formatSiteTime(st.last_error_at, tz)}）` : '';
      notices.push(h('div', { class: 'notice notice-danger' }, svgIcon('alert-circle'),
        h('span', {}, `最近一次任务异常 · ${failurePhaseLabel(errorPhase)}${when}：${errorMessage}`)));
    }
    statusNotices.replaceChildren(...notices);
  }

  function renderFiles(files, timezone) {
    const tzName = timezone || DEFAULT_TIMEZONE;
    const list = Array.isArray(files) ? files.slice() : [];
    list.sort((a, b) => {
      const diff = Number(b.created_at || 0) - Number(a.created_at || 0);
      return diff !== 0 ? diff : String(b.name || '').localeCompare(String(a.name || ''));
    });
    filesCount.textContent = list.length ? `${list.length} 份` : '';
    if (!list.length) {
      filesList.replaceChildren(h('div', { class: 'auto-backup-empty' },
        svgIcon('inbox'),
        h('span', {}, '暂无本地备份。保存设置后可点击“立即备份”，计划任务执行后也会出现在这里。')));
      return;
    }
    collapsibleList(filesList, list, {
      limit: 5,
      unit: '份备份',
      expanded: filesExpanded,
      onToggle: (value) => { filesExpanded = value; },
      renderItem: (file) => {
        const name = String(file.name || '');
        let actions = null;
        if (!readOnly) {
          const href = `/api/admin/auto-backup/files/${encodeURIComponent(name)}`;
          const downloadLink = linkButton('', href, {
            icon: 'download',
            size: 'sm',
            title: '下载备份',
            download: name,
          });
          const deleteBtn = button('', {
            icon: 'trash',
            variant: 'ghost',
            size: 'sm',
            title: '删除备份',
            ariaLabel: `删除备份 ${name}`,
          });
          deleteBtn.addEventListener('click', async () => {
            const ok = await confirmDialog({
              title: '删除本地备份？',
              message: `将删除本地备份 ${name}。此操作不可撤销，远程存储中的备份不受影响。`,
              confirmText: '删除',
            });
            if (!ok) return;
            setButtonBusy(deleteBtn, true, '');
            try {
              const res = await api(`/api/admin/auto-backup/files/${encodeURIComponent(name)}`, { method: 'DELETE' });
              applyPayload(res.data || {}, { form: false });
              toast('本地备份已删除', 'success');
            } catch (err) {
              setButtonBusy(deleteBtn, false);
              toast(err.message, 'error');
            }
          });
          actions = h('div', { class: 'auto-backup-file-actions' }, downloadLink, deleteBtn);
        }
        return h('div', { class: 'auto-backup-file' },
          h('span', { class: 'auto-backup-file-icon' }, svgIcon('database')),
          h('div', { class: 'auto-backup-file-main' },
            h('span', { class: 'auto-backup-file-name mono' }, name),
            h('span', { class: 'auto-backup-file-meta' },
              `${formatBytes(file.size)} · ${formatSiteTime(file.created_at, tzName)}`)),
          actions);
      },
    });
  }

  function stopPolling() {
    if (pollTimer) {
      window.clearTimeout(pollTimer);
      pollTimer = 0;
    }
  }

  function schedulePoll(delay = POLL_INTERVAL) {
    if (pollTimer) return;
    pollTimer = window.setTimeout(pollOnce, delay);
  }

  async function pollOnce() {
    pollTimer = 0;
    if (!panelRoot || !panelRoot.isConnected) {
      stopPolling();
      return;
    }
    try {
      const res = await api('/api/admin/auto-backup');
      if (!panelRoot || !panelRoot.isConnected) {
        stopPolling();
        return;
      }
      pollFailures = 0;
      applyPayload(res.data || {}, { form: false });
    } catch {
      if (!panelRoot || !panelRoot.isConnected) {
        stopPolling();
        return;
      }
      pollFailures += 1;
      if (pollFailures < 3) {
        schedulePoll(3000);
      } else {
        pollFailures = 0;
        stopPolling();
      }
    }
  }

  function applyPayload(payload, { form = false } = {}) {
    lastRunning = Boolean(payload.running);
    const timezone = payload.timezone || DEFAULT_TIMEZONE;
    if (form) fillForm(payload);
    renderStatus(payload);
    renderFiles(payload.files || [], timezone);
    updateActionState();
    if (lastRunning) schedulePoll();
    else stopPolling();
  }

  const form = h('form', { class: 'form-stack', novalidate: true },
    errorBox,
    enabledField,
    h('h3', { class: 'form-section-title' }, '备份计划'),
    h('div', { class: 'form-grid' },
      field('备份频率', frequencySelect),
      field('保留份数', keepInput, { hint: '保留最近几份本地和远程备份；0 表示不自动清理。' })),
    intervalGroup,
    dailyGroup,
    weeklyGroup,
    h('h3', { class: 'form-section-title' }, '远程存储（可选）'),
    httpWarning,
    field('远程存储类型', remoteTypeSelect),
    webdavGroup,
    s3Group,
    notifyFailureField,
    h('p', { class: 'muted small auto-backup-run-hint' },
      '「立即备份」使用最近一次保存的配置（即使自动备份未启用），修改后请先保存设置。'),
    h('div', { class: 'form-actions' }, testBtn, runBtn, saveBtn));

  statusList = h('div', { class: 'auto-backup-status-list' },
    h('p', { class: 'muted small' }, '正在读取自动备份状态…'));
  statusNotices = h('div', { class: 'auto-backup-notices' });

  filesCount = h('span', { class: 'muted small' });
  filesList = h('div', { class: 'auto-backup-files' },
    h('div', { class: 'auto-backup-empty' }, svgIcon('inbox'), h('span', {}, '正在读取本地备份…')));

  const statusBlock = h('div', { class: 'auto-backup-block' },
    h('h3', { class: 'form-section-title' }, '运行状态'),
    statusList,
    statusNotices);

  const filesBlock = h('div', { class: 'auto-backup-block' },
    h('div', { class: 'auto-backup-section-head' },
      h('div', {},
        h('h3', { class: 'form-section-title' }, '本地备份文件'),
        h('p', { class: 'auto-backup-section-desc' }, '仅列出本地备份，时间按站点时区显示。')),
      filesCount),
    filesList);

  const notes = h('div', { class: 'auto-backup-notes' },
    h('p', { class: 'muted small' }, '自动备份包含数据库与 uploads 媒体文件，不包含 config.json、主题目录和可执行文件。'),
    h('p', { class: 'muted small' }, '远程存储中的备份不会在此列出；如需恢复，请从远程存储下载压缩包后，使用上方「备份与恢复」恢复。'),
    h('p', { class: 'muted small' }, '备份压缩包未加密，上传到远程存储前请确认存储服务可信并已启用 HTTPS。'));

  const demoNotice = readOnly
    ? h('div', { class: 'notice notice-warning' }, svgIcon('info'),
      h('span', {}, '当前为演示站版本：自动备份仅只读展示，无法保存设置、测试连接或执行备份。'))
    : null;

  const root = h('section', { class: 'card settings-section card-span-2 auto-backup-card' },
    h('div', { class: 'card-header' },
      h('div', {},
        h('h2', { class: 'card-title' }, '自动备份'),
        h('p', { class: 'card-desc' }, '按计划在本地生成备份，并可自动上传到 WebDAV 或 S3 兼容存储。'))),
    h('div', { class: 'card-body' },
      h('div', { class: 'auto-backup-body' },
        demoNotice,
        loadErrorBox,
        form,
        statusBlock,
        filesBlock,
        notes)));
  panelRoot = root;

  async function load() {
    loadErrorBox.hidden = true;
    showFormError('');
    try {
      const res = await api('/api/admin/auto-backup');
      loaded = true;
      applyPayload(res.data || {}, { form: true });
    } catch (err) {
      loaded = false;
      loadErrorText.textContent = `无法读取自动备份设置：${err.message}`;
      loadErrorBox.hidden = false;
      statusList.replaceChildren(h('p', { class: 'muted small' }, '加载失败，请重试。'));
      filesList.replaceChildren(h('div', { class: 'auto-backup-empty' },
        svgIcon('alert-circle'), h('span', {}, '本地备份列表加载失败。')));
      updateActionState();
    }
  }

  loadRetryBtn.addEventListener('click', () => {
    load();
  });
  frequencySelect.addEventListener('change', updateFrequencyFields);
  remoteTypeSelect.addEventListener('change', updateRemoteFields);
  webdavURLInput.addEventListener('input', updateHTTPWarning);
  s3EndpointInput.addEventListener('input', updateHTTPWarning);

  form.addEventListener('submit', async (event) => {
    event.preventDefault();
    if (readOnly) {
      toast('演示站版本仅只读展示，无法保存自动备份设置', 'info');
      return;
    }
    showFormError('');
    const message = validateForm();
    if (message) {
      showFormError(message);
      toast(message, 'error');
      return;
    }
    setButtonBusy(saveBtn, true, '保存中…');
    try {
      const res = await api('/api/admin/auto-backup', {
        method: 'PUT',
        body: collectConfig(),
      });
      applyPayload(res.data || {}, { form: true });
      flashSuccess(saveBtn, '已保存');
      toast('自动备份设置已保存', 'success');
    } catch (err) {
      setButtonBusy(saveBtn, false);
      updateActionState();
      showFormError(err.message);
      toast(err.message, 'error');
    }
  });

  testBtn.addEventListener('click', async () => {
    if (readOnly) {
      toast('演示站版本仅只读展示，无法测试远程连接', 'info');
      return;
    }
    showFormError('');
    const message = validateForm();
    if (message) {
      showFormError(message);
      toast(message, 'error');
      return;
    }
    setButtonBusy(testBtn, true, '测试中…');
    try {
      await api('/api/admin/auto-backup/test', {
        method: 'POST',
        body: collectConfig(),
      });
      setButtonBusy(testBtn, false);
      flashSuccess(testBtn, '连接正常');
      toast('远程存储连接成功', 'success');
    } catch (err) {
      setButtonBusy(testBtn, false);
      updateActionState();
      showFormError(err.message);
      toast(err.message, 'error');
    }
  });

  runBtn.addEventListener('click', async () => {
    if (readOnly) {
      toast('演示站版本仅只读展示，无法执行备份', 'info');
      return;
    }
    if (lastRunning) return;
    showFormError('');
    setButtonBusy(runBtn, true, '启动中…');
    try {
      const res = await api('/api/admin/auto-backup/run', { method: 'POST' });
      setButtonBusy(runBtn, false);
      applyPayload(res.data || {}, { form: false });
      toast('备份任务已启动', 'success');
    } catch (err) {
      setButtonBusy(runBtn, false);
      updateActionState();
      showFormError(err.message);
      toast(err.message, 'error');
    }
  });

  updateFrequencyFields();
  updateRemoteFields();
  updateActionState();
  if (readOnly) {
    form.querySelectorAll('input, select, textarea, button').forEach((el) => { el.disabled = true; });
  }
  load();
  return root;
}
