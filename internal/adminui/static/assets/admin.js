/* Mote admin — application shell, authentication, dashboard, setup wizard and router. */

import {
  api, state, setSetupToken, h, svgIcon, button, linkButton, field,
  setFieldError, toast, confirmDialog, emptyState, errorState, loadingState,
  formatNumber, formatDateTime, formatRelative, safeHref, isHttpUrl,
  setButtonBusy, statusBadge, initialOf, passkeySupported, passkeyErrorMessage,
  getPasskeyAssertion, credentialToJSON, motionBehavior, prefersReducedMotion,
} from './js/core.js?v=1.1.3';
import { contentRoutes } from './js/content.js?v=1.1.3';
import { navRoutes } from './js/nav.js?v=1.1.3';
import { mobileRoutes } from './js/mobile.js?v=1.1.3';
import { systemRoutes } from './js/system.js?v=1.1.3';
import { insightRoutes } from './js/insight.js?v=1.1.3';
import { menuRoutes } from './js/menu.js?v=1.1.3';
import { batch2Routes } from './js/batch2.js?v=1.1.3';

/* ------------------------------------------------------------------ */
/* Helpers                                                             */
/* ------------------------------------------------------------------ */

function appRoot() {
  return document.getElementById('app');
}

function adminBasePath() {
  const meta = document.querySelector('meta[name="mote-admin-path"]');
  const configured = meta ? String(meta.getAttribute('content') || '').trim() : '';
  if (configured.startsWith('/')) {
    return configured.replace(/\/+$/, '') || '/admin';
  }
  const path = location.pathname.replace(/\/+$/, '');
  return path.replace(/\/setup$/, '') || '/admin';
}

const ADMIN_PATH = adminBasePath();

function adminPath(suffix = '/') {
  return `${ADMIN_PATH}${suffix.startsWith('/') ? suffix : `/${suffix}`}`;
}

function isSetupPath() {
  return (location.pathname.replace(/\/+$/, '') || '/') === '/setup';
}

function currentHashPath() {
  const raw = location.hash.replace(/^#/, '');
  const path = raw.split('?')[0].replace(/^\/+|\/+$/g, '');
  return path || 'dashboard';
}

function parseHash() {
  const raw = location.hash.replace(/^#/, '');
  const [pathPart, queryPart = ''] = raw.split('?');
  const segments = pathPart.split('/').filter(Boolean);
  return {
    segments: segments.length ? segments : ['dashboard'],
    query: new URLSearchParams(queryPart),
  };
}

function navigate(hash) {
  if (location.hash === hash) return;
  location.hash = hash;
}

const ADMIN_SITE_CACHE = 'mote.admin.site';

function readCachedSite() {
  try {
    const cached = JSON.parse(localStorage.getItem(ADMIN_SITE_CACHE) || 'null');
    if (!cached || typeof cached !== 'object') return {};
    return {
      title: String(cached.title || ''),
      description: String(cached.description || ''),
      logo: String(cached.logo || ''),
      favicon: String(cached.favicon || ''),
      language: String(cached.language || ''),
    };
  } catch {
    return {};
  }
}

function brandTitle() {
  return state.siteTitle || readCachedSite().title || '';
}

function brandLabel() {
  return brandTitle() || '管理后台';
}

let faviconLetter = '';

function accentColor() {
  const value = getComputedStyle(document.documentElement).getPropertyValue('--accent').trim();
  return /^#[0-9a-f]{3,8}$/i.test(value) ? value : '#b0492d';
}

function setAdminFavicon(letter) {
  const value = String(letter || '').trim();
  if (!value) return;
  faviconLetter = value;
  const text = value.replace(/[&<>"']/g, (ch) => ({
    '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
  }[ch]));
  const fill = '#b0492d'.replace(/[&<>"']/g, (ch) => ({
    '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
  }[ch]));
  const svg = '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32">' +
    `<rect width="32" height="32" rx="8" fill="${fill}"/>` +
    `<text x="16" y="17" fill="#ffffff" font-family="'Smiley Sans', 'Inter Variable', 'Noto Sans SC Variable', sans-serif" font-size="17" font-weight="400" text-anchor="middle" dominant-baseline="central">${text}</text></svg>`;
  let link = document.querySelector('link[rel="icon"]');
  if (!link) {
    link = document.createElement('link');
    link.setAttribute('rel', 'icon');
    document.head.append(link);
  }
  link.setAttribute('type', 'image/svg+xml');
  link.setAttribute('href', `data:image/svg+xml,${encodeURIComponent(svg)}`);
}

if (typeof window.matchMedia === 'function') {
  const scheme = window.matchMedia('(prefers-color-scheme: dark)');
  if (typeof scheme.addEventListener === 'function') {
    scheme.addEventListener('change', () => {
      if (faviconLetter) setAdminFavicon(faviconLetter);
    });
  }
}

function applySiteBranding(site) {
  const title = String((site && site.title) || '').trim();
  const description = String((site && site.description) || '').trim();
  if (!title) return;
  state.siteTitle = title;
  state.siteDescription = description;
  const logo = String((site && site.logo) || '').trim();
  const favicon = String((site && site.favicon) || '').trim();
  try {
    localStorage.setItem(ADMIN_SITE_CACHE, JSON.stringify({
      title, description, logo, favicon,
      language: String((site && site.language) || state.uiLanguage || ''),
    }));
  } catch { /* storage can be unavailable */ }
  state.siteLogo = logo;
  paintAdminBrand(title, logo);
  if (favicon) {
    let link = document.querySelector('link[rel="icon"]');
    if (!link) {
      link = document.createElement('link');
      link.setAttribute('rel', 'icon');
      document.head.append(link);
    }
    link.setAttribute('href', favicon);
    link.removeAttribute('type');
  } else {
    setAdminFavicon(initialOf(title));
  }
}

function paintBrandMark(mark, title, logo) {
  if (!mark) return;
  const label = String(title || '').trim() || '管理后台';
  const value = String(logo || '').trim();
  if (!value) {
    mark.classList.remove('has-logo');
    mark.textContent = initialOf(label);
    return;
  }
  const img = document.createElement('img');
  img.src = value;
  img.alt = '';
  img.decoding = 'async';
  img.addEventListener('error', () => {
    mark.classList.remove('has-logo');
    mark.replaceChildren(document.createTextNode(initialOf(label)));
  });
  mark.classList.add('has-logo');
  mark.replaceChildren(img);
}

function brandMarkNode() {
  const mark = h('span', { class: 'brand-mark', 'aria-hidden': 'true' });
  paintBrandMark(mark, brandTitle(), state.siteLogo || readCachedSite().logo || '');
  return mark;
}

function paintAdminBrand(title, logo) {
  for (const mark of document.querySelectorAll('.brand-mark')) {
    paintBrandMark(mark, title, logo);
  }
  for (const name of document.querySelectorAll('.brand-name')) {
    name.textContent = title;
  }
}

function setAdminLanguage(value) {
  const next = /^zh/i.test(String(value || '')) ? 'zh-CN' : 'en';
  state.uiLanguage = next;
  document.documentElement.lang = next;
  if (window.MoteI18n) return window.MoteI18n.setLanguage(next);
  return Promise.resolve(next);
}

function initialAdminLanguage() {
  const cached = readCachedSite();
  return cached.language || state.uiLanguage || navigator.language || document.documentElement.lang;
}

async function loadSiteBranding() {
  const cached = readCachedSite();
  if (cached.title) applySiteBranding(cached);
  try {
    const res = await api('/api/v1/site');
    const site = res.data && res.data.site ? res.data.site : {};
    if (site.title) applySiteBranding(site);
    if (site.language) await setAdminLanguage(site.language);
  } catch { /* branding is best-effort; the shell still works */ }
}

function setDocumentTitle(title) {
  const brand = brandLabel();
  document.title = title ? `${title} · ${brand}` : brand;
}

function describeSummary(value) {
  if (value === null || value === undefined || value === '') return '—';
  if (typeof value === 'string' || typeof value === 'number' || typeof value === 'boolean') {
    return String(value);
  }
  if (typeof value === 'object') {
    return Object.entries(value)
      .filter(([, v]) => v !== null && v !== undefined && v !== '')
      .map(([k, v]) => `${k}: ${v}`)
      .join(' · ');
  }
  return String(value);
}

function loginPath() {
  return adminPath('/');
}

/* ------------------------------------------------------------------ */
/* Login                                                               */
/* ------------------------------------------------------------------ */

function authBrandPanel(subtitle) {
  return h('section', { class: 'auth-brand' },
    h('a', { class: 'brand brand-large', href: loginPath() },
      brandMarkNode(),
      h('span', { class: 'brand-copy' },
        h('strong', { class: 'brand-name' }, brandLabel()),
        h('span', { class: 'brand-sub' }, subtitle))),
    h('h1', { class: 'auth-headline' }, '把内容，', h('br'), '留在自己手里。'),
    h('p', { class: 'auth-lede' },
      '一个安静的后台：写文章、记瞬间、整理页面。'),
    h('ul', { class: 'auth-points' },
      h('li', {}, svgIcon('check'), 'Markdown 写作与预览'),
      h('li', {}, svgIcon('check'), '数据保存在自己的主机'),
      h('li', {}, svgIcon('check'), '单个 Go 后端二进制，主题独立存放')));
}

function completeLogin(res, fallbackUsername = '') {
  const data = res.data || {};
  state.demo = Boolean(data.demo);
  state.me = data.admin || { username: fallbackUsername || '管理员' };
  state.me.modules = data.modules || {};
  state.me.demo = state.demo;
  if (!location.hash || location.hash === '#') {
    history.replaceState(null, '', `${loginPath()}#/dashboard`);
  }
  renderShell();
}

async function passkeyLogin(username) {
  const begin = await api('/api/auth/passkey/login/begin', {
    method: 'POST',
    body: username ? { username } : {},
  });
  const payload = begin.data || {};
  const assertion = await getPasskeyAssertion(payload.options);
  return api('/api/auth/passkey/login/finish', {
    method: 'POST',
    body: {
      challenge_id: payload.challenge_id,
      credential: credentialToJSON(assertion),
    },
  });
}

function renderLogin({ message = '', error = '' } = {}) {
  setDocumentTitle('登录');
  state.me = null;

  const usernameInput = h('input', {
    class: 'input',
    type: 'text',
    name: 'username',
    autocomplete: 'username',
    placeholder: '管理员用户名',
    required: true,
    autofocus: true,
  });
  const passwordInput = h('input', {
    class: 'input',
    type: 'password',
    name: 'password',
    autocomplete: 'current-password',
    placeholder: '密码',
    required: true,
  });
  const usernameField = field('用户名', usernameInput, { required: true });
  const passwordField = field('密码', passwordInput, { required: true });
  const formError = h('div', { class: 'form-error', role: 'alert', hidden: !error }, error);
  const submitBtn = button('登录', { variant: 'primary', type: 'submit', className: 'btn-block' });

  const form = h('form', { class: 'login-form', novalidate: true },
    formError,
    usernameField,
    passwordField,
    submitBtn);

  form.addEventListener('submit', async (event) => {
    event.preventDefault();
    formError.hidden = true;
    setFieldError(usernameField, '');
    setFieldError(passwordField, '');
    if (!usernameInput.value.trim()) {
      setFieldError(usernameField, '请输入用户名。');
      usernameInput.focus();
      return;
    }
    if (!passwordInput.value) {
      setFieldError(passwordField, '请输入密码。');
      passwordInput.focus();
      return;
    }
    setButtonBusy(submitBtn, true, '登录中…');
    try {
      const res = await api('/api/auth/login', {
        method: 'POST',
        body: {
          username: usernameInput.value.trim(),
          password: passwordInput.value,
        },
      });
      if (res.data && res.data.mfa_required) {
        renderMfaChallenge({
          challenge: res.data.challenge,
          passkeys: Boolean(res.data.passkeys),
          username: usernameInput.value.trim(),
        });
        return;
      }
      completeLogin(res, usernameInput.value.trim());
    } catch (err) {
      formError.textContent = err.message;
      formError.hidden = false;
      passwordInput.focus();
      passwordInput.select();
      setButtonBusy(submitBtn, false);
    }
  });

  /* Passkey login — only offered when the account actually has one. */
  const passkeyBtn = button('使用通行密钥登录', {
    icon: 'key',
    variant: 'secondary',
    className: 'btn-block',
    onClick: async () => {
      formError.hidden = true;
      setButtonBusy(passkeyBtn, true, '等待设备确认…');
      try {
        const res = await passkeyLogin(usernameInput.value.trim());
        completeLogin(res, usernameInput.value.trim());
      } catch (err) {
        formError.textContent = passkeyErrorMessage(err);
        formError.hidden = false;
        setButtonBusy(passkeyBtn, false);
      }
    },
  });
  const passkeyWrap = h('div', { class: 'login-alt' },
    h('p', { class: 'muted small login-alt-label' }, '或'),
    passkeyBtn);
  passkeyWrap.hidden = true;
  if (passkeySupported()) {
    api('/api/auth/passkey/available').then((res) => {
      passkeyWrap.hidden = !(res.data && res.data.available);
    }).catch(() => { /* passkeys are optional */ });
  }

  const notice = message
    ? h('div', { class: 'notice notice-info' }, svgIcon('info'), h('span', {}, message))
    : null;

  const view = h('div', { class: 'auth-page' },
    h('div', { class: 'auth-grid' },
      authBrandPanel('写作与归档'),
      h('section', { class: 'auth-card card' },
        h('div', { class: 'auth-card-head' },
          h('h2', {}, '登录管理后台'),
          h('p', { class: 'muted' }, '使用初始化时创建的管理员账号登录。')),
        notice,
        form,
        passkeyWrap)));

  appRoot().replaceChildren(view);
  window.setTimeout(() => usernameInput.focus(), 30);
}

function renderMfaChallenge({ challenge, passkeys = false, username = '' }) {
  setDocumentTitle('两步验证');
  state.me = null;

  const codeInput = h('input', {
    class: 'input mono',
    type: 'text',
    inputmode: 'numeric',
    autocomplete: 'one-time-code',
    placeholder: '6 位验证码',
    maxlength: '20',
    required: true,
    autofocus: true,
  });
  const hint = h('p', { class: 'field-hint' }, '输入身份验证器中的 6 位动态验证码，或改用一次性恢复码。');
  const codeField = field('验证码', codeInput, { required: true });
  codeField.append(hint);
  const formError = h('div', { class: 'form-error', role: 'alert', hidden: true });
  const submitBtn = button('验证并登录', { variant: 'primary', type: 'submit', className: 'btn-block' });
  const recoveryBtn = button('使用恢复码', {
    variant: 'ghost',
    size: 'sm',
    onClick: () => {
      recoveryMode = !recoveryMode;
      codeInput.placeholder = recoveryMode ? 'XXXX-XXXXXX' : '6 位验证码';
      codeInput.inputMode = recoveryMode ? 'text' : 'numeric';
      hint.textContent = recoveryMode
        ? '输入一枚恢复码，每枚只能使用一次。'
        : '输入身份验证器中的 6 位动态验证码，或改用一次性恢复码。';
      recoveryBtn.querySelector('.btn-label').textContent = recoveryMode ? '使用验证器验证码' : '使用恢复码';
      codeInput.focus();
    },
  });
  let recoveryMode = false;

  const form = h('form', { class: 'login-form', novalidate: true },
    formError,
    codeField,
    submitBtn,
    h('div', { class: 'form-actions' }, recoveryBtn));

  form.addEventListener('submit', async (event) => {
    event.preventDefault();
    formError.hidden = true;
    const code = codeInput.value.trim();
    if (!code) {
      formError.textContent = recoveryMode ? '请输入恢复码。' : '请输入验证码。';
      formError.hidden = false;
      codeInput.focus();
      return;
    }
    setButtonBusy(submitBtn, true, '验证中…');
    try {
      const res = await api('/api/auth/login/mfa', {
        method: 'POST',
        body: { challenge, code },
      });
      completeLogin(res, username);
    } catch (err) {
      formError.textContent = err.message;
      formError.hidden = false;
      codeInput.focus();
      codeInput.select();
      if (err.code === 'challenge_expired') {
        formError.append(h('br'), h('a', { href: loginPath() }, '返回登录'));
      }
      setButtonBusy(submitBtn, false);
    }
  });

  let passkeyBtn = null;
  if (passkeys && passkeySupported()) {
    passkeyBtn = button('改用通行密钥', {
      icon: 'key',
      variant: 'secondary',
      className: 'btn-block',
      onClick: async () => {
        formError.hidden = true;
        setButtonBusy(passkeyBtn, true, '等待设备确认…');
        try {
          const res = await passkeyLogin(username);
          completeLogin(res, username);
        } catch (err) {
          formError.textContent = passkeyErrorMessage(err);
          formError.hidden = false;
          setButtonBusy(passkeyBtn, false);
        }
      },
    });
  }

  const view = h('div', { class: 'auth-page' },
    h('div', { class: 'auth-grid' },
      authBrandPanel('写作与归档'),
      h('section', { class: 'auth-card card' },
        h('div', { class: 'auth-card-head' },
          h('h2', {}, '两步验证'),
          h('p', { class: 'muted' }, '账号已开启两步验证，请输入动态验证码完成登录。')),
        formError,
        form,
        passkeyBtn ? h('div', { class: 'login-alt' },
          h('p', { class: 'muted small login-alt-label' }, '或'),
          passkeyBtn) : null,
        h('div', { class: 'auth-foot' },
          h('a', { href: loginPath(), onClick: (event) => { event.preventDefault(); renderLogin(); } }, '← 返回登录')))));

  appRoot().replaceChildren(view);
  window.setTimeout(() => codeInput.focus(), 30);
}

/* ------------------------------------------------------------------ */
/* Setup wizard                                                        */
/* ------------------------------------------------------------------ */

const SETUP_STEPS = [
  { key: 'site', title: '网站信息', icon: 'sliders' },
  { key: 'database', title: '数据库', icon: 'database' },
  { key: 'admin', title: '管理员', icon: 'shield' },
  { key: 'theme', title: '主题', icon: 'sun' },
];

function stageIndex(stage) {
  const index = SETUP_STEPS.findIndex((step) => step.key === stage);
  if (index >= 0) return index;
  return stage === 'done' ? SETUP_STEPS.length : 0;
}

async function fetchSetupStatus() {
  const res = await api('/api/setup/status');
  return res.data;
}

function setupErrorText(err) {
  if (err && err.code === 'setup_token_required') {
    return '需要安装令牌。请在页面上方的「安装令牌」输入框填写令牌后重试。';
  }
  if (err && err.code === 'already_initialized') {
    return '站点已经完成初始化，正在前往管理后台。';
  }
  return err && err.message ? err.message : '操作失败，请稍后重试。';
}

function setupLanguageSwitch() {
  const current = /^zh/i.test(state.setupLanguage || document.documentElement.lang || '') ? 'zh-CN' : 'en';
  return h('div', { class: 'setup-lang', role: 'group', 'aria-label': '界面语言 / Interface language' },
    [['zh-CN', '中文'], ['en', 'English']].map(([value, label]) =>
      h('button', {
        type: 'button',
        class: `setup-lang-btn${current === value ? ' is-active' : ''}`,
        'data-no-i18n': '',
        'aria-pressed': current === value ? 'true' : 'false',
        onClick: () => {
          if (current === value) return;
          state.setupLanguage = value;
          setAdminLanguage(value).then(() => renderSetup());
        },
      }, label)));
}

function setupPageShell(body) {
  return h('div', { class: 'setup-page' },
    h('header', { class: 'setup-header' },
      h('a', { class: 'brand', href: loginPath() },
        brandMarkNode(),
        h('span', { class: 'brand-copy' },
          h('strong', { class: 'brand-name' }, brandLabel()),
          h('span', { class: 'brand-sub' }, '初始化向导'))),
      h('div', { class: 'setup-header-side' },
        h('span', { class: 'muted small' }, '整个流程共 4 步，大约需要 3 分钟'),
        setupLanguageSwitch())),
    h('main', { class: 'setup-main' }, body));
}

function renderSetupLoading() {
  setDocumentTitle('初始化');
  appRoot().replaceChildren(setupPageShell(h('div', { class: 'setup-card card' }, loadingState('正在读取初始化状态…'))));
}

function renderBootLoading() {
  setDocumentTitle('加载中');
  appRoot().replaceChildren(h('div', { class: 'boot-screen', role: 'status' },
    h('span', { class: 'boot-mark', 'aria-hidden': 'true' }, initialOf(brandLabel())),
    h('span', { class: 'spinner', 'aria-hidden': 'true' }),
    h('p', {}, brandTitle() ? `正在加载 ${brandTitle()}…` : '正在加载管理后台…')));
}

function renderSetupError(err, retry) {
  setDocumentTitle('初始化');
  const body = h('div', { class: 'setup-card card' },
    errorState(err, retry),
    h('div', { class: 'setup-foot' },
      h('a', { href: loginPath() }, '返回管理后台')));
  appRoot().replaceChildren(setupPageShell(body));
}

async function renderSetup() {
  renderSetupLoading();
  let status;
  try {
    status = await fetchSetupStatus();
  } catch (err) {
    renderSetupError(err, renderSetup);
    return;
  }
  const language = state.setupLanguage || status.language || status.detected_language || navigator.language;
  state.setupLanguage = language;
  await setAdminLanguage(language);
  renderSetupWizard(status, stageIndex(status.stage));
}

function renderSetupWizard(status, active) {
  setDocumentTitle('初始化');
  if (status.initialized) {
    renderSetupComplete(status);
    return;
  }
  if (active < 0 || active > SETUP_STEPS.length) active = 0;
  const reached = stageIndex(status.stage);
  let current = Math.min(active, reached);

  const tokenPanel = status.setup_token_required ? buildSetupTokenPanel() : null;

  function rerender(nextStatus, nextActive) {
    renderSetupWizard(nextStatus, nextActive === undefined ? nextActiveIn(nextStatus) : nextActive);
  }

  function nextActiveIn(nextStatus) {
    const index = stageIndex(nextStatus.stage);
    return Math.min(index, SETUP_STEPS.length - 1);
  }

  function applyStatus(nextStatus) {
    if (nextStatus && nextStatus.initialized) {
      renderSetupComplete(nextStatus);
      return;
    }
    if (nextStatus && nextStatus.stage === 'done') {
      renderSetupComplete(nextStatus);
      return;
    }
    const nextActive = nextActiveIn(nextStatus);
    renderSetupWizard(nextStatus, nextActive);
  }

  function goTo(index) {
    if (index < 0 || index >= SETUP_STEPS.length) return;
    const allowed = index <= reached;
    if (!allowed) return;
    renderSetupWizard(status, index);
  }

  const stepper = h('ol', { class: 'setup-steps', 'aria-label': '初始化步骤' },
    SETUP_STEPS.map((step, index) => {
      const themeReady = Boolean(status.theme && status.theme.available);
      const done = index < reached || (step.key === 'theme' && index <= reached && themeReady);
      const isActive = index === current;
      const enabled = index <= reached;
      return h('li', { class: `setup-step ${done ? 'is-done' : ''} ${isActive ? 'is-active' : ''}`.trim() },
        h('button', {
          type: 'button',
          class: 'setup-step-btn',
          disabled: !enabled,
          'aria-current': isActive ? 'step' : undefined,
          onClick: () => goTo(index),
        },
        h('span', { class: 'setup-step-dot', 'aria-hidden': 'true' },
          done ? svgIcon('check') : String(index + 1)),
        h('span', { class: 'setup-step-label' },
          h('span', { class: 'setup-step-title' }, step.title),
          h('span', { class: 'setup-step-state' }, done ? '已完成' : isActive ? '进行中' : '待进行'))));
    }));

  const errorBox = h('div', { class: 'form-error setup-error', role: 'alert', hidden: true });
  const bodyCard = h('section', { class: 'setup-card card' },
    h('div', { class: 'setup-card-head' },
      h('div', { class: 'setup-card-eyebrow' }, `第 ${current + 1} 步 / 共 ${SETUP_STEPS.length} 步`),
      h('h1', { class: 'setup-card-title' }, SETUP_STEPS[current].title),
      h('p', { class: 'setup-card-desc' }, SETUP_STEP_DESCRIPTIONS[SETUP_STEPS[current].key])),
    errorBox,
    buildSetupStep(current));

  function setError(message) {
    errorBox.textContent = message || '';
    errorBox.hidden = !message;
    if (message) errorBox.scrollIntoView({ behavior: motionBehavior(), block: 'center' });
  }

  function handleError(err) {
    setError(setupErrorText(err));
    if (err && err.code === 'already_initialized') {
      window.setTimeout(() => { location.href = loginPath(); }, 800);
    }
  }

  function buildSetupStep(index) {
    const key = SETUP_STEPS[index].key;
    if (key === 'site') return buildSiteStep();
    if (key === 'database') return buildDatabaseStep();
    if (key === 'admin') return buildAdminStep();
    return buildThemeStep();
  }

  function buildSiteStep() {
    const site = status.site || {};
    const nameInput = h('input', { class: 'input', type: 'text', value: site.name || 'Mote', maxlength: '80', required: true });
    const nameField = field('网站名称', nameInput, { required: true, hint: '显示在浏览器标题、页头和 RSS 中。' });
    const descInput = h('textarea', { class: 'input', rows: 3, maxlength: '500', placeholder: '一句话介绍你的站点' }, site.description || '');
    const logoInput = h('input', { class: 'input', type: 'text', value: site.logo || '', placeholder: 'https://example.com/logo.png 或 /logo.svg' });
    const logoField = field('Logo URL', logoInput, { hint: '可选，支持 http(s) 地址或站内 / 路径。' });
    const siteHint = status.suggested_site
      ? `站点将使用当前访问地址 ${status.suggested_site}；API、后台与媒体都通过这一个域名访问。`
      : '站点将使用当前访问地址；API、后台与媒体都通过这一个域名访问。';

    const form = h('form', { class: 'form-stack', novalidate: true },
      nameField,
      field('站点描述', descInput, { hint: '最多 500 个字符，用于 SEO 与页脚。' }),
      logoField,
      h('div', { class: 'notice notice-info' }, svgIcon('info'), h('span', {}, siteHint)),
      h('div', { class: 'setup-actions' },
        button('保存并继续', { variant: 'primary', icon: 'arrow-right', type: 'submit', className: 'btn-next' })));

    form.addEventListener('submit', async (event) => {
      event.preventDefault();
      setError('');
      const name = nameInput.value.trim();
      if (!name) {
        setFieldError(nameField, '请填写网站名称。');
        nameInput.focus();
        return;
      }
      if (name.length > 80) {
        setFieldError(nameField, '网站名称不能超过 80 个字符。');
        return;
      }
      setFieldError(nameField, '');
      const logo = logoInput.value.trim();
      if (logo && !isHttpUrl(logo) && !(logo.startsWith('/') && !logo.startsWith('//'))) {
        setFieldError(logoField, 'Logo 必须是 http(s) 地址或站内 / 路径。');
        return;
      }
      setFieldError(logoField, '');
      const submit = form.querySelector('button[type="submit"]');
      setButtonBusy(submit, true, '保存中…');
      try {
        const res = await api('/api/setup/site', {
          method: 'POST',
          body: {
            name,
            description: descInput.value.trim(),
            logo,
            language: state.setupLanguage || status.language || status.detected_language || 'zh-CN',
          },
        });
        toast('网站信息已保存', 'success');
        applyStatus(res.data);
      } catch (err) {
        handleError(err);
        setButtonBusy(submit, false);
      }
    });
    return form;
  }

  function buildDatabaseStep() {
    const db = status.database || {};
    const currentDriver = db.driver === 'mysql' ? 'mysql' : 'sqlite';
    const driver = h('input', { type: 'radio', name: 'db-driver', value: 'sqlite', checked: currentDriver === 'sqlite' });
    const mysqlRadio = h('input', { type: 'radio', name: 'db-driver', value: 'mysql', checked: currentDriver === 'mysql' });

    const hostInput = h('input', { class: 'input', type: 'text', value: '127.0.0.1', placeholder: '127.0.0.1' });
    const portInput = h('input', { class: 'input', type: 'number', min: '1', max: '65535', value: '3306' });
    const dbInput = h('input', { class: 'input', type: 'text', placeholder: 'mote' });
    const userInput = h('input', { class: 'input', type: 'text', placeholder: 'root' });
    const passInput = h('input', { class: 'input', type: 'password', autocomplete: 'new-password' });
    const dsnInput = h('input', { class: 'input mono', type: 'text', placeholder: '可选：user:pass@tcp(127.0.0.1:3306)/mote?charset=utf8mb4' });

    const mysqlFields = h('div', { class: 'form-stack' },
      h('div', { class: 'form-grid' },
        field('主机', hostInput),
        field('端口', portInput)),
      h('div', { class: 'form-grid' },
        field('数据库名', dbInput),
        field('用户名', userInput)),
      field('密码', passInput, { hint: '会随配置保存在数据目录中，请确保目录权限安全。' }),
      field('DSN（可选）', dsnInput, { hint: '填写后将忽略上面的连接字段，直接使用此 DSN。' }));
    mysqlFields.hidden = currentDriver !== 'mysql';

    driver.addEventListener('change', () => { mysqlFields.hidden = true; });
    mysqlRadio.addEventListener('change', () => { mysqlFields.hidden = false; });

    const sqliteNote = h('div', { class: 'notice notice-info' }, svgIcon('info'),
      h('span', {}, 'SQLite 无需额外配置，数据库文件会创建在后端数据目录中。适合单机部署和小型站点。'));

    const testResult = h('div', { class: 'db-test-result', 'aria-live': 'polite' });
    const testBtn = button('测试连接', { icon: 'refresh', onClick: testConnection });
    const saveBtn = button('保存并继续', { variant: 'primary', icon: 'arrow-right', type: 'submit' });
    const dbSummary = db.connected && db.summary
      ? h('div', { class: 'notice notice-success' }, svgIcon('check-circle'),
        h('span', {}, `当前数据库已连接：${describeSummary(db.summary)}`))
      : null;

    const form = h('form', { class: 'form-stack', novalidate: true },
      dbSummary,
      h('div', { class: 'radio-cards' },
        h('label', { class: 'radio-card' }, driver,
          h('span', { class: 'radio-card-body' },
            h('strong', {}, 'SQLite'),
            h('span', {}, '零配置、无需额外服务，推荐个人博客使用。'))),
        h('label', { class: 'radio-card' }, mysqlRadio,
          h('span', { class: 'radio-card-body' },
            h('strong', {}, 'MySQL'),
            h('span', {}, '适合已有数据库或需要多实例连接的场景。')))),
      sqliteNote,
      mysqlFields,
      testResult,
      h('div', { class: 'setup-actions' },
        h('div', { class: 'setup-actions-left' }, testBtn),
        h('div', { class: 'setup-actions-right' },
          h('a', { class: 'btn btn-ghost', href: '#', onClick: (event) => { event.preventDefault(); renderSetupWizard(status, current - 1); } }, '上一步'),
          saveBtn)));

    function dbPayload() {
      const selected = mysqlRadio.checked ? 'mysql' : 'sqlite';
      return {
        driver: selected,
        dsn: selected === 'mysql' ? dsnInput.value.trim() : '',
        host: selected === 'mysql' ? hostInput.value.trim() : '',
        port: selected === 'mysql' ? (Number(portInput.value) || 0) : 0,
        database: selected === 'mysql' ? dbInput.value.trim() : '',
        username: selected === 'mysql' ? userInput.value.trim() : '',
        password: selected === 'mysql' ? passInput.value : '',
      };
    }

    async function testConnection() {
      testResult.replaceChildren();
      testResult.className = 'db-test-result';
      if (mysqlRadio.checked && !dbInput.value.trim() && !dsnInput.value.trim()) {
        testResult.className = 'db-test-result is-error';
        testResult.textContent = '请填写 MySQL 数据库名，或直接填写 DSN。';
        return;
      }
      setButtonBusy(testBtn, true, '连接中…');
      try {
        const res = await api('/api/setup/database/test', { method: 'POST', body: dbPayload() });
        const data = res.data || {};
        testResult.className = 'db-test-result is-success';
        testResult.textContent = `${data.message || '连接成功'}${data.summary ? ` · ${describeSummary(data.summary)}` : ''}`;
      } catch (err) {
        testResult.className = 'db-test-result is-error';
        testResult.textContent = err.message;
      } finally {
        setButtonBusy(testBtn, false);
      }
    }

    form.addEventListener('submit', async (event) => {
      event.preventDefault();
      setError('');
      if (mysqlRadio.checked && !dbInput.value.trim() && !dsnInput.value.trim()) {
        setError('请填写 MySQL 数据库名，或直接填写 DSN。');
        return;
      }
      setButtonBusy(saveBtn, true, '保存中…');
      try {
        const res = await api('/api/setup/database', { method: 'POST', body: dbPayload() });
        toast('数据库已配置', 'success');
        applyStatus(res.data);
      } catch (err) {
        handleError(err);
        setButtonBusy(saveBtn, false);
      }
    });

    return form;
  }

  function buildAdminStep() {
    if (status.admin_exists) {
      return h('div', { class: 'form-stack' },
        h('div', { class: 'notice notice-success' }, svgIcon('check-circle'),
          h('span', {}, '管理员账号已创建，请继续完成主题设置。')),
        h('div', { class: 'setup-actions' },
          h('div', { class: 'setup-actions-left' }),
          h('div', { class: 'setup-actions-right' },
            button('继续主题设置', {
              variant: 'primary',
              icon: 'arrow-right',
              onClick: () => renderSetupWizard(status, SETUP_STEPS.length - 1),
            }))));
    }

    const usernameInput = h('input', {
      class: 'input',
      type: 'text',
      autocomplete: 'username',
      placeholder: '3-32 位字母、数字或 _ . -',
      required: true,
    });
    const usernameField = field('管理员用户名', usernameInput, { required: true });
    const passwordInput = h('input', { class: 'input', type: 'password', autocomplete: 'new-password', required: true });
    const passwordField = field('密码', passwordInput, { required: true, hint: '至少 8 个字符，最多 72 字节（一个中文字符约占 3 字节）。' });
    const confirmInput = h('input', { class: 'input', type: 'password', autocomplete: 'new-password', required: true });
    const confirmField = field('确认密码', confirmInput, { required: true });
    const saveBtn = button('创建管理员并继续', { variant: 'primary', icon: 'shield', type: 'submit' });

    const form = h('form', { class: 'form-stack', novalidate: true },
      h('div', { class: 'notice notice-warning' }, svgIcon('shield'),
        h('span', {}, '这是站点的唯一管理员账号，请使用强密码并妥善保管。')),
      usernameField,
      h('div', { class: 'form-grid' }, passwordField, confirmField),
      h('div', { class: 'setup-actions' },
        h('div', { class: 'setup-actions-left' },
          h('a', { class: 'btn btn-ghost', href: '#', onClick: (event) => { event.preventDefault(); goTo(1); } }, '上一步')),
        h('div', { class: 'setup-actions-right' }, saveBtn)));

    form.addEventListener('submit', async (event) => {
      event.preventDefault();
      setError('');
      const username = usernameInput.value.trim();
      if (!/^[A-Za-z0-9_.-]{3,32}$/.test(username)) {
        setFieldError(usernameField, '用户名需为 3-32 位字母、数字或 _ . -。');
        usernameInput.focus();
        return;
      }
      setFieldError(usernameField, '');
      if (passwordInput.value.length < 8) {
        setFieldError(passwordField, '密码至少需要 8 个字符。');
        passwordInput.focus();
        return;
      }
      if (new TextEncoder().encode(passwordInput.value).length > 72) {
        setFieldError(passwordField, '密码不能超过 72 字节（一个中文字符约占 3 字节）。');
        return;
      }
      if (passwordInput.value !== confirmInput.value) {
        setFieldError(confirmField, '两次输入的密码不一致。');
        confirmInput.focus();
        return;
      }
      setFieldError(passwordField, '');
      setFieldError(confirmField, '');
      setButtonBusy(saveBtn, true, '创建中…');
      try {
        const res = await api('/api/setup/admin', {
          method: 'POST',
          body: { username, password: passwordInput.value, defer_completion: true },
        });
        const next = (res.data && res.data.status) || null;
        if (next) state.me = (res.data && res.data.admin) || null;
        toast('管理员已创建，已自动登录', 'success');
        if (next) {
          applyStatus(next);
          return;
        }
        const redirect = (res.data && res.data.redirect) || loginPath();
        window.setTimeout(() => { location.href = redirect; }, 450);
      } catch (err) {
        handleError(err);
        setButtonBusy(saveBtn, false);
      }
    });
    return form;
  }

  function buildThemeStep() {
    const themeInfo = status.theme || {};
    const hasTheme = Boolean(themeInfo.available);
    const uploadLimitMB = Number(themeInfo.upload_limit_mb) || 30;

    async function completeSetup(skip) {
      const res = await api('/api/setup/complete', {
        method: 'POST',
        body: { skip_theme: Boolean(skip) },
      });
      const redirect = (res.data && res.data.redirect) || (skip ? `${loginPath()}#/themes` : '/');
      location.href = redirect;
      return res.data || {};
    }

    if (hasTheme) {
      const active = themeInfo.active || '';
      const finishBtn = button('完成初始化并进入站点', {
        variant: 'primary',
        icon: 'check-circle',
        onClick: async () => {
          setError('');
          setButtonBusy(finishBtn, true, '正在完成…');
          try {
            await completeSetup(false);
          } catch (err) {
            handleError(err);
            setButtonBusy(finishBtn, false);
          }
        },
      });
      return h('div', { class: 'form-stack' },
        h('div', { class: 'notice notice-success' }, svgIcon('check-circle'),
          h('span', {}, active ? `已安装并启用主题「${active}」。` : '已检测到可用主题，无需重复安装。')),
        h('div', { class: 'notice notice-info' }, svgIcon('info'),
          h('span', {}, '主题已就绪，完成初始化后即可访问公开首页。')),
        h('div', { class: 'setup-actions' },
          h('div', { class: 'setup-actions-left' }),
          h('div', { class: 'setup-actions-right' }, finishBtn)));
    }

    const fileInput = h('input', { type: 'file', accept: '.zip,application/zip', class: 'input' });
    const officialBtn = button('安装官方主题 Mote Folio', { variant: 'primary', icon: 'download' });
    const uploadBtn = button('上传并安装主题包', { variant: 'secondary', icon: 'upload' });
    const skipBtn = button('暂时跳过，稍后在后台安装主题', { variant: 'ghost', icon: 'arrow-right' });

    async function installThenComplete(btn, busyLabel, action, successMessage) {
      setError('');
      setButtonBusy(btn, true, busyLabel);
      try {
        const out = await action();
        const data = out.data || {};
        toast(typeof successMessage === 'function' ? successMessage(data) : successMessage, 'success');
        try {
          await completeSetup(false);
          return;
        } catch (err) {
          handleError(err);
          try {
            const nextStatus = await fetchSetupStatus();
            if (nextStatus) {
              applyStatus(nextStatus);
              return;
            }
          } catch { /* keep the installer available for retry */ }
        }
      } catch (err) {
        handleError(err);
      } finally {
        setButtonBusy(btn, false);
      }
    }

    officialBtn.addEventListener('click', () => {
      installThenComplete(officialBtn, '下载安装中…', () =>
        api('/api/setup/theme/official', { method: 'POST' }),
      (data) => {
        const name = (data.theme && data.theme.name) || 'Mote Folio';
        return `官方主题「${name}」已安装并启用`;
      });
    });

    uploadBtn.addEventListener('click', () => {
      const file = fileInput.files && fileInput.files[0];
      if (!file) {
        setError('请选择 .zip 主题包。');
        fileInput.focus();
        return;
      }
      if (!/\.zip$/i.test(file.name)) {
        setError('仅支持 .zip 主题包。');
        fileInput.focus();
        return;
      }
      if (file.size > uploadLimitMB * 1024 * 1024) {
        setError(`主题包不能超过 ${uploadLimitMB}MB。`);
        return;
      }
      const form = new FormData();
      form.append('file', file);
      installThenComplete(uploadBtn, '上传安装中…', () =>
        api('/api/setup/theme/upload', { method: 'POST', body: form }),
      (data) => {
        const name = (data.theme && data.theme.name) || '主题';
        return data.replaced ? `主题「${name}」已更新并启用` : `主题「${name}」已安装并启用`;
      });
    });

    skipBtn.addEventListener('click', async () => {
      setError('');
      const ok = await confirmDialog({
        title: '暂时跳过主题设置',
        message: '公开页面在安装主题前会返回 503。完成初始化后将前往后台主题管理页，你可以在那里安装官方主题或上传主题包。',
        confirmText: '仍然跳过',
      });
      if (!ok) return;
      setButtonBusy(skipBtn, true, '正在完成…');
      try {
        await completeSetup(true);
      } catch (err) {
        handleError(err);
        setButtonBusy(skipBtn, false);
      }
    });

    return h('div', { class: 'form-stack' },
      h('div', { class: 'notice notice-warning' }, svgIcon('info'),
        h('span', {}, '当前没有可用主题。安装并启用主题后公开首页才能访问；也可以先完成初始化，稍后在后台主题管理页继续。')),
      h('div', { class: 'notice notice-info' }, svgIcon('download'),
        h('span', {}, '推荐一键安装官方主题 Mote Folio（固定官方来源下载并自动启用）；离线环境可上传本地 .zip 主题包。')),
      h('div', { class: 'setup-theme-actions' },
        h('div', { class: 'setup-theme-action' },
          h('strong', {}, '官方主题'),
          h('p', { class: 'muted small' }, '从 Mote 官方主题仓库下载并自动启用，需要能访问 GitHub。'),
          officialBtn),
        h('div', { class: 'setup-theme-action' },
          h('strong', {}, '上传主题包'),
          h('p', { class: 'muted small' }, `支持离线环境，仅接受根目录含 theme.json 与 index.html 的 .zip，最大 ${uploadLimitMB}MB。`),
          field('主题包', fileInput),
          uploadBtn)),
      h('div', { class: 'setup-actions' },
        h('div', { class: 'setup-actions-left' },
          h('a', { class: 'btn btn-ghost', href: '#', onClick: (event) => { event.preventDefault(); goTo(2); } }, '上一步')),
        h('div', { class: 'setup-actions-right' }, skipBtn)));
  }

  const layout = h('div', { class: 'setup-layout' },
    tokenPanel,
    h('div', { class: 'setup-progress card' }, stepper),
    bodyCard);

  appRoot().replaceChildren(setupPageShell(layout));
}

const SETUP_STEP_DESCRIPTIONS = {
  site: '先告诉 Mote 你的站点叫什么。之后都可以在设置里修改。',
  database: '选择数据存储方式。SQLite 适合大多数个人站点，MySQL 适合已有数据库的环境。',
  admin: '创建用于登录管理后台的账号。这是唯一的超级管理员。',
  theme: '选择站点主题。已有可用主题时自动跳过；公开首页需要安装并启用主题后才能访问。',
};

function buildSetupTokenPanel() {
  const input = h('input', {
    class: 'input',
    type: 'password',
    value: state.setupToken,
    placeholder: '启动服务时配置的安装令牌',
    autocomplete: 'off',
  });
  const saveBtn = button('保存令牌', {
    variant: 'secondary',
    size: 'sm',
    onClick: () => {
      setSetupToken(input.value);
      toast(state.setupToken ? '安装令牌已保存' : '已清除安装令牌', 'success');
      renderSetup();
    },
  });
  const tokenField = field('安装令牌', input);
  return h('div', { class: 'notice notice-warning setup-token' },
    svgIcon('key'),
    h('div', { class: 'setup-token-body' },
      h('strong', {}, '需要安装令牌'),
      h('p', { class: 'muted small' }, '服务端启用了安装令牌保护。请填写启动时设置的令牌，所有初始化请求会自动携带。'),
      h('div', { class: 'setup-token-input' }, tokenField, saveBtn)));
}

function renderSetupComplete(status) {
  setDocumentTitle('初始化完成');
  const card = h('div', { class: 'setup-card card setup-complete' },
    h('span', { class: 'setup-complete-icon' }, svgIcon('check-circle')),
    h('h1', {}, '初始化完成'),
    h('p', { class: 'muted' }, 'Mote 已经准备就绪。现在可以访问公开首页，或登录管理后台开始写第一篇文章。'),
    h('dl', { class: 'info-list compact' },
      h('div', { class: 'info-item' }, h('dt', {}, '版本'), h('dd', { class: 'mono' }, status.version || '—')),
      h('div', { class: 'info-item' }, h('dt', {}, '站点'), h('dd', {}, (status.site && status.site.name) || 'Mote'))),
    h('div', { class: 'setup-actions setup-complete-actions' },
      h('a', { class: 'btn btn-primary btn-lg', href: '/' }, '访问公开首页'),
      h('a', { class: 'btn btn-ghost btn-lg', href: loginPath() }, '进入管理后台')));
  appRoot().replaceChildren(setupPageShell(card));
}

/* ------------------------------------------------------------------ */
/* Shell                                                               */
/* ------------------------------------------------------------------ */

const NAV_SECTIONS = [
  {
    label: '概览',
    items: [{ key: 'dashboard', label: '仪表盘', icon: 'grid', href: '#/dashboard' }],
  },
  {
    label: '内容',
    items: [
      { key: 'posts', label: '文章', icon: 'file', href: '#/posts' },
      { key: 'categories', label: '分类', icon: 'folder', href: '#/categories' },
      { key: 'tags', label: '标签', icon: 'tag', href: '#/tags' },
      { key: 'moments', label: '瞬间', icon: 'zap', href: '#/moments' },
      { key: 'pages', label: '页面', icon: 'page', href: '#/pages' },
      { key: 'nav', label: '导航', icon: 'compass', href: '#/nav' },
      { key: 'recycle', label: '回收站', icon: 'trash', href: '#/recycle' },
    ],
  },
  {
    label: '互动',
    items: [
      { key: 'comments', label: '评论', icon: 'message', href: '#/comments' },
      { key: 'links', label: '友链', icon: 'link', href: '#/links', module: 'links' },
      { key: 'newsletter', label: '邮件订阅', icon: 'inbox', href: '#/newsletter' },
    ],
  },
  {
    label: '媒体',
    items: [{ key: 'media', label: '媒体库', icon: 'image', href: '#/media' }],
  },
  {
    label: '检测',
    items: [{
      key: 'detection',
      label: '检测',
      icon: 'monitor',
      href: '#/detection',
      modules: ['probe', 'monitor'],
    }],
  },
  {
    label: '数据',
    items: [{ key: 'stats', label: '数据统计', icon: 'spark', href: '#/stats', module: 'stats' }],
  },
  {
    label: '系统',
    items: [
      { key: 'mobile', label: '移动端 App', icon: 'key', href: '#/mobile' },
      { key: 'menu', label: '菜单', icon: 'menu', href: '#/menu' },
      { key: 'modules', label: '模块管理', icon: 'grid', href: '#/modules' },
      { key: 'themes', label: '主题管理', icon: 'sun', href: '#/themes' },
      { key: 'settings', label: '设置', icon: 'sliders', href: '#/settings' },
    ],
  },
];

function moduleEnabled(id) {
  if (!id) return true;
  const modules = state.me && state.me.modules;
  return !modules || modules[id] !== false;
}

function navItemVisible(item) {
  if (Array.isArray(item.modules)) return item.modules.some(moduleEnabled);
  return moduleEnabled(item.module);
}

function visibleNavSections() {
  return NAV_SECTIONS
    .map((section) => ({ ...section, items: section.items.filter(navItemVisible) }))
    .filter((section) => section.items.length > 0);
}

let shell = null;
let routeToken = 0;
let scrimHideCleanup = null;

function cancelScrimHide() {
  if (scrimHideCleanup) {
    scrimHideCleanup();
    scrimHideCleanup = null;
  }
}

function hideScrimAfterClose() {
  cancelScrimHide();
  if (!shell) return;
  const scrim = shell.scrim;
  scrim.setAttribute('aria-hidden', 'true');
  if (prefersReducedMotion()) {
    scrim.hidden = true;
    return;
  }
  const finish = () => {
    cancelScrimHide();
    if (shell && !shell.shellEl.classList.contains('nav-open')) shell.scrim.hidden = true;
  };
  const onEnd = (event) => {
    if (event.target === scrim && event.propertyName === 'opacity') finish();
  };
  scrim.addEventListener('transitionend', onEnd);
  const timer = window.setTimeout(finish, 320);
  scrimHideCleanup = () => {
    scrim.removeEventListener('transitionend', onEnd);
    window.clearTimeout(timer);
  };
}

function renderShell() {
  cancelScrimHide();
  if (!state.me) {
    renderLogin();
    return;
  }

  const sidebar = h('aside', { class: 'sidebar', id: 'admin-sidebar', 'aria-label': '管理导航' },
    h('div', { class: 'sidebar-head' },
      h('a', { class: 'brand', href: '#/dashboard' },
        brandMarkNode(),
        h('span', { class: 'brand-copy' },
          h('strong', { class: 'brand-name' }, brandLabel()),
          h('span', { class: 'brand-sub' }, '管理后台')))),
    h('nav', { class: 'sidebar-nav' },
      visibleNavSections().map((section) => h('div', { class: 'nav-section' },
        h('p', { class: 'nav-section-label' }, section.label),
        section.items.map((item) => h('a', {
          class: 'nav-link',
          href: item.href,
          dataset: { nav: item.key },
        }, svgIcon(item.icon), h('span', {}, item.label)))))),
    h('div', { class: 'sidebar-foot' },
      h('div', { class: 'user-chip' },
        h('span', { class: 'avatar', 'aria-hidden': 'true' }, (state.me.username || 'A').slice(0, 1).toUpperCase()),
        h('div', { class: 'user-meta' },
          h('strong', {}, state.me.username || '管理员'),
          h('span', { class: 'muted small' }, '超级管理员'))),
      button('退出登录', {
        icon: 'logout',
        variant: 'ghost',
        size: 'sm',
        className: 'logout-btn',
        ariaLabel: '退出登录',
        title: '退出登录',
        onClick: logout,
      })));

  const scrim = h('div', { class: 'sidebar-scrim', hidden: true, 'aria-hidden': 'true' });
  const menuBtn = h('button', {
    type: 'button',
    class: 'icon-btn menu-btn',
    'aria-label': '打开导航菜单',
    'aria-controls': 'admin-sidebar',
    'aria-expanded': 'false',
    onClick: () => toggleDrawer(true),
  }, svgIcon('menu'));

  const titleEl = h('h1', { class: 'topbar-title' }, '仪表盘');
  const subtitleEl = h('p', { class: 'topbar-sub' }, '');
  const topbar = h('header', { class: 'topbar' },
    h('div', { class: 'topbar-left' }, menuBtn,
      h('div', { class: 'topbar-heading' },
        titleEl,
        subtitleEl)),
    h('div', { class: 'topbar-actions' },
      state.demo ? h('span', { class: 'chip chip-muted', title: '演示数据每小时重置' }, '演示站') : null,
      h('a', {
        class: 'btn btn-secondary btn-sm',
        href: '/',
        target: '_blank',
        rel: 'noopener noreferrer',
      }, svgIcon('external'), h('span', { class: 'btn-label' }, '查看站点'))));

  const main = h('main', { class: 'content', id: 'main-content', tabindex: '-1' });
  const shellEl = h('div', { class: 'admin-shell' }, sidebar, scrim,
    h('div', { class: 'main-wrap' }, topbar, main));
  appRoot().replaceChildren(shellEl);

  shell = { shellEl, sidebar, scrim, menuBtn, main, titleEl, subtitleEl };

  menuBtn.addEventListener('keydown', (event) => {
    if (event.key === 'Escape') toggleDrawer(false);
  });
  scrim.addEventListener('click', () => toggleDrawer(false));
  sidebar.addEventListener('click', (event) => {
    if (event.target.closest('.nav-link')) closeDrawer();
  });
  document.addEventListener('keydown', onShellKeydown);

  renderRoute();
}

function onShellKeydown(event) {
  if (event.key === 'Escape' && shell && shell.shellEl.classList.contains('nav-open')) {
    toggleDrawer(false);
    if (shell.menuBtn) shell.menuBtn.focus();
  }
}

function toggleDrawer(open) {
  if (!shell) return;
  cancelScrimHide();
  shell.shellEl.classList.toggle('nav-open', open);
  if (open) {
    shell.scrim.hidden = false;
    shell.scrim.setAttribute('aria-hidden', 'false');
  } else {
    hideScrimAfterClose();
  }
  shell.menuBtn.setAttribute('aria-expanded', String(open));
  shell.menuBtn.setAttribute('aria-label', open ? '关闭导航菜单' : '打开导航菜单');
  if (open) {
    const first = shell.sidebar.querySelector('.nav-link');
    if (first) first.focus();
  }
}

function closeDrawer() {
  if (!shell) return;
  cancelScrimHide();
  shell.shellEl.classList.remove('nav-open');
  hideScrimAfterClose();
  shell.menuBtn.setAttribute('aria-expanded', 'false');
  shell.menuBtn.setAttribute('aria-label', '打开导航菜单');
}

async function logout() {
  try {
    await api('/api/auth/logout', { method: 'POST' });
  } catch (err) {
    toast(err.message, 'error');
  }
  state.me = null;
  shell = null;
  history.replaceState(null, '', loginPath());
  renderLogin({ message: '已安全退出登录。' });
}

/* ------------------------------------------------------------------ */
/* Router                                                              */
/* ------------------------------------------------------------------ */

function matchRoute(segments) {
  for (const route of ROUTES) {
    if (route.path.length !== segments.length) continue;
    const params = {};
    let matched = true;
    for (let i = 0; i < route.path.length; i += 1) {
      const part = route.path[i];
      if (part.startsWith(':')) {
        params[part.slice(1)] = decodeURIComponent(segments[i]);
      } else if (part !== segments[i]) {
        matched = false;
        break;
      }
    }
    if (matched) return { route, params };
  }
  return null;
}

function routeForNav(navKey) {
  for (const section of NAV_SECTIONS) {
    for (const item of section.items) {
      if (item.key === navKey) return item;
    }
  }
  return null;
}

async function renderRoute() {
  if (!shell) return;
  const token = ++routeToken;
  const parsed = parseHash();
  const match = matchRoute(parsed.segments);
  let route = match ? match.route : null;
  if (route && !navItemVisible(route)) route = null;

  const navItem = route ? routeForNav(route.nav) : null;
  shell.titleEl.textContent = route ? route.title : '页面不存在';
  shell.subtitleEl.textContent = route ? route.subtitle || '' : '';
  shell.subtitleEl.hidden = !route || !route.subtitle;
  setDocumentTitle(route ? route.title : '页面不存在');

  for (const link of shell.sidebar.querySelectorAll('.nav-link')) {
    const active = Boolean(navItem && link.dataset.nav === navItem.key);
    link.classList.toggle('is-active', active);
    if (active) link.setAttribute('aria-current', 'page');
    else link.removeAttribute('aria-current');
  }

  if (!route) {
    shell.main.replaceChildren(h('div', { class: 'state-block state-empty' },
      h('span', { class: 'state-icon' }, svgIcon('compass')),
      h('h2', { class: 'state-title' }, '页面不存在'),
      h('p', { class: 'state-desc' }, '你访问的后台页面可能已被移动或删除。'),
      h('div', { class: 'state-action' },
        button('返回仪表盘', { variant: 'primary', onClick: () => navigate('#/dashboard') }))));
    return;
  }

  shell.main.replaceChildren(loadingState('正在加载…'));
  try {
    const node = await route.render({
      query: parsed.query,
      params: match.params,
      ctx: {
        reload: () => renderRoute(),
        navigate,
      },
    });
    if (token !== routeToken) return;
    shell.main.replaceChildren(node);
  } catch (err) {
    if (token !== routeToken) return;
    if (err && err.status === 401) return;
    shell.main.replaceChildren(errorState(err, () => renderRoute()));
  }
  shell.main.focus({ preventScroll: true });
  window.scrollTo({ top: 0, behavior: 'auto' });
  closeDrawer();
}

/* ------------------------------------------------------------------ */
/* Dashboard                                                           */
/* ------------------------------------------------------------------ */

const STAT_DEFS = [
  { key: 'posts', label: '文章', icon: 'file', href: '#/posts', tone: 'blue' },
  { key: 'drafts', label: '草稿', icon: 'edit', href: '#/posts?status=draft', tone: 'amber' },
  { key: 'moments', label: '瞬间', icon: 'zap', href: '#/moments', tone: 'violet' },
  { key: 'pages', label: '页面', icon: 'page', href: '#/pages', tone: 'teal' },
  { key: 'categories', label: '分类', icon: 'folder', href: '#/categories', tone: 'blue' },
  { key: 'tags', label: '标签', icon: 'tag', href: '#/tags', tone: 'violet' },
  { key: 'nav_groups', label: '导航分组', icon: 'compass', href: '#/nav', tone: 'teal' },
  { key: 'nav_items', label: '导航链接', icon: 'link', href: '#/nav', tone: 'amber' },
  { key: 'comments_pending', label: '待审评论', icon: 'message', href: '#/comments?status=pending', tone: 'rose' },
  { key: 'media', label: '媒体', icon: 'image', href: '#/media', tone: 'blue' },
];

function dashboardIntro(username) {
  return h('section', { class: 'page-intro' },
    h('div', {},
      h('p', { class: 'eyebrow' }, '欢迎回来'),
      h('h2', {}, `你好，${username || '管理员'}`),
      h('p', { class: 'muted' }, '这是站点的实时概览。可以从下方快速进入内容管理。')),
    h('div', { class: 'quick-actions' },
      linkButton('写文章', '#/posts/new', { variant: 'primary', icon: 'plus' }),
      linkButton('上传媒体', '#/media', { icon: 'upload' }),
      linkButton('查看站点', '/', { icon: 'external', target: '_blank' })));
}

function updateBanner(update) {
  const release = safeHref(update.release_url);
  return h('section', { class: 'update-banner' },
    h('span', { class: 'update-banner-icon' }, svgIcon('spark')),
    h('div', { class: 'update-banner-body' },
      h('strong', {}, `发现新版本 ${update.latest || ''}`),
      h('p', {}, '建议先阅读发布说明并备份数据，再进行升级。'),
      update.release_notes
        ? h('details', { class: 'release-notes' },
          h('summary', {}, '查看发布说明'),
          h('pre', {}, update.release_notes))
        : null),
    h('div', { class: 'update-banner-action' },
      release ? linkButton('前往 Release', release, {
        variant: 'primary',
        icon: 'external',
        target: '_blank',
      }) : null,
      update.checked_at ? h('span', { class: 'muted small' }, `检查于 ${formatRelative(update.checked_at)}`) : null));
}

function statsGrid(stats) {
  return h('div', { class: 'stats-grid' }, STAT_DEFS.map((def) => {
    const value = Number(stats[def.key] || 0);
    const highlight = def.key === 'comments_pending' && value > 0;
    return h('a', {
      class: `stat-card card tone-${def.tone} ${highlight ? 'is-alert' : ''}`.trim(),
      href: def.href,
    },
    h('span', { class: 'stat-icon' }, svgIcon(def.icon)),
    h('span', { class: 'stat-value' }, formatNumber(value)),
    h('span', { class: 'stat-label' }, def.label),
    highlight ? h('span', { class: 'stat-alert-dot', role: 'status', 'aria-label': '需要处理' }) : null);
  }));
}

function versionCard(version, ctx) {
  const resultLine = h('p', { class: 'muted small update-check-line', 'aria-live': 'polite' });
  const checkBtn = button('检查更新', { icon: 'refresh', size: 'sm' });
  checkBtn.addEventListener('click', async () => {
    setButtonBusy(checkBtn, true, '检查中…');
    resultLine.textContent = '';
    try {
      const res = await api('/api/admin/update/check', { method: 'POST' });
      const data = res.data || {};
      if (!data.enabled) {
        resultLine.textContent = '当前构建未启用更新检查。';
      } else if (data.state && data.state.has_update) {
        resultLine.textContent = `发现新版本 ${data.state.latest || ''}，正在刷新…`;
        toast('发现新版本', 'success');
        ctx.reload();
      } else if (data.state && data.state.error) {
        resultLine.textContent = `检查失败：${data.state.error}`;
      } else {
        resultLine.textContent = '当前已是最新版本。';
        toast('已是最新版本', 'success');
      }
    } catch (err) {
      resultLine.textContent = err.message;
      toast(err.message, 'error');
    } finally {
      setButtonBusy(checkBtn, false);
    }
  });

  return h('section', { class: 'card info-card' },
    h('div', { class: 'card-header' },
      h('div', {},
        h('h2', { class: 'card-title' }, '版本信息'),
        h('p', { class: 'card-desc' }, '当前运行的 Mote 构建。')),
      h('div', { class: 'card-actions' }, checkBtn)),
    h('div', { class: 'card-body' },
      h('dl', { class: 'info-list' },
        h('div', { class: 'info-item' }, h('dt', {}, '版本'), h('dd', { class: 'mono' }, version.display || version.version || '—')),
        h('div', { class: 'info-item' }, h('dt', {}, '提交'), h('dd', { class: 'mono' }, (version.commit || '—').slice(0, 12))),
        h('div', { class: 'info-item' }, h('dt', {}, '构建时间'), h('dd', { class: 'mono' }, version.build_date || '—'))),
      resultLine));
}

function systemCard(system) {
  return h('section', { class: 'card info-card' },
    h('div', { class: 'card-header' },
      h('div', {},
        h('h2', { class: 'card-title' }, '系统信息'),
        h('p', { class: 'card-desc' }, '数据库与运行环境。'))),
    h('div', { class: 'card-body' },
      h('dl', { class: 'info-list' },
        h('div', { class: 'info-item' }, h('dt', {}, '数据库'), h('dd', {}, system.database || '—')),
        h('div', { class: 'info-item' }, h('dt', {}, '连接'), h('dd', {}, describeSummary(system.database_summary))),
        h('div', { class: 'info-item' }, h('dt', {}, '运行环境'), h('dd', { class: 'mono' }, system.go_version || '—')),
        h('div', { class: 'info-item' }, h('dt', {}, '时区'), h('dd', {}, system.timezone || '—')),
        h('div', { class: 'info-item' }, h('dt', {}, '服务器时间'), h('dd', { class: 'num' }, formatDateTime(system.server_time))),
        h('div', { class: 'info-item' }, h('dt', {}, '数据目录'), h('dd', { class: 'mono break-all' }, system.data_dir || '—')))));
}

async function dashboardPage({ ctx }) {
  const res = await api('/api/admin/stats');
  const data = res.data || {};
  const stats = data.stats || {};
  const version = data.version || {};
  const system = data.system || {};
  const update = data.update;

  const root = h('div', { class: 'page-stack dashboard' });
  if (update && update.has_update) root.append(updateBanner(update));
  root.append(dashboardIntro(state.me && state.me.username));
  root.append(statsGrid(stats));

  const lower = h('div', { class: 'dashboard-grid' });
  lower.append(versionCard(version, ctx));
  lower.append(systemCard(system));
  root.append(lower);

  if (update && update.error) {
    root.append(h('div', { class: 'notice notice-warning' }, svgIcon('alert-circle'),
      h('span', {}, `更新检查失败：${update.error}`)));
  }
  return root;
}

/* ------------------------------------------------------------------ */
/* Boot                                                                */
/* ------------------------------------------------------------------ */

const ROUTES = [
  {
    path: ['dashboard'],
    title: '仪表盘',
    subtitle: '站点内容与运行状态概览',
    nav: 'dashboard',
    render: dashboardPage,
  },
  ...contentRoutes,
  ...navRoutes,
  ...mobileRoutes,
  ...systemRoutes,
  ...insightRoutes,
  ...menuRoutes,
  ...batch2Routes,
];

let booted = false;

function onUnauthorized() {
  if (!state.me) return;
  state.me = null;
  shell = null;
  toast('登录已过期，请重新登录。', 'error');
  renderLogin({ error: '登录已过期，请重新登录。' });
}

function onHashChange() {
  if (isSetupPath()) return;
  if (!state.me) return;
  if (!shell) renderShell();
  else renderRoute();
}

function onSkipLinkClick(event) {
  const link = event.target instanceof Element ? event.target.closest('.skip-link') : null;
  if (!link) return;
  event.preventDefault();
  const main = document.getElementById('main-content');
  if (main) main.focus();
}

async function boot() {
  if (booted) return;
  booted = true;
  window.addEventListener('mote:unauthorized', onUnauthorized);
  window.addEventListener('hashchange', onHashChange);
  window.addEventListener('mote:modules-changed', () => {
    if (state.me && shell) renderShell();
  });
  window.addEventListener('mote:site-updated', (event) => {
    const site = event && event.detail;
    if (site && typeof site === 'object' && String(site.title || '').trim()) {
      applySiteBranding(site);
    }
  });
  document.addEventListener('click', onSkipLinkClick);
  await setAdminLanguage(initialAdminLanguage());

  if (isSetupPath()) {
    await renderSetup();
    return;
  }

  const cached = readCachedSite();
  if (cached.title) applySiteBranding(cached);
  renderBootLoading();
  const sitePromise = loadSiteBranding();
  try {
    const res = await api('/api/auth/me');
    await sitePromise;
    const data = res.data || {};
    state.demo = Boolean(data.demo);
    if (!data.authenticated) {
      renderLogin();
      return;
    }
    state.me = data.admin || { username: data.username || '管理员' };
    state.me.modules = data.modules || {};
    state.me.demo = state.demo;
    if (!location.hash || location.hash === '#') {
      history.replaceState(null, '', `${location.pathname}${location.search}#/dashboard`);
    }
    renderShell();
  } catch (err) {
    await sitePromise;
    renderLogin({ error: err.message });
  }
}

boot();
