/* Mote admin — shared core: state, API client, DOM helpers and UI primitives. */
/* global sessionStorage */

const SETUP_TOKEN_KEY = 'mote.setup_token';

function readSetupToken() {
  try {
    return sessionStorage.getItem(SETUP_TOKEN_KEY) || '';
  } catch {
    return '';
  }
}

export const state = {
  me: null,
  setupToken: readSetupToken(),
  activeModal: null,
};

export function setSetupToken(token) {
  state.setupToken = String(token || '').trim();
  try {
    if (state.setupToken) sessionStorage.setItem(SETUP_TOKEN_KEY, state.setupToken);
    else sessionStorage.removeItem(SETUP_TOKEN_KEY);
  } catch {
    /* storage can be unavailable — the token still lives in memory */
  }
}

export class ApiError extends Error {
  constructor(message, { status = 0, code = '', payload = null } = {}) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
    this.payload = payload;
  }
}

export async function api(path, { method = 'GET', body, headers = {}, signal } = {}) {
  const opts = {
    method,
    credentials: 'same-origin',
    headers: { Accept: 'application/json', ...headers },
    signal,
  };

  if (body instanceof FormData) {
    opts.body = body;
  } else if (body !== undefined) {
    opts.headers['Content-Type'] = 'application/json';
    opts.body = JSON.stringify(body);
  }

  if (state.setupToken && path.startsWith('/api/setup/')) {
    opts.headers['X-Setup-Token'] = state.setupToken;
  }

  let res;
  try {
    res = await fetch(path, opts);
  } catch (err) {
    if (err && err.name === 'AbortError') throw err;
    throw new ApiError('无法连接服务器，请检查网络后重试。');
  }

  const text = await res.text();
  let payload = null;
  if (text) {
    try {
      payload = JSON.parse(text);
    } catch {
      payload = null;
    }
  }

  if (payload && payload.ok === false) {
    const error = payload.error || {};
    const apiError = new ApiError(error.message || '请求失败，请稍后重试。', {
      status: res.status,
      code: error.code || '',
      payload,
    });
    notifyUnauthorized(path, res.status);
    throw apiError;
  }

  if (!res.ok) {
    const message = (payload && (payload.message || (payload.error && payload.error.message))) ||
      `请求失败（HTTP ${res.status}）`;
    const apiError = new ApiError(message, { status: res.status, payload });
    notifyUnauthorized(path, res.status);
    throw apiError;
  }

  if (!payload) {
    throw new ApiError('服务器返回了无法解析的数据。', { status: res.status });
  }
  return payload;
}

function notifyUnauthorized(path, status) {
  if (status !== 401) return;
  if (path.startsWith('/api/auth/login') || path.startsWith('/api/auth/me')) return;
  if (path.startsWith('/api/setup/')) return;
  window.dispatchEvent(new CustomEvent('mote:unauthorized'));
}

export async function apiData(path, opts) {
  const res = await api(path, opts);
  return res.data;
}

/* ------------------------------------------------------------------ */
/* DOM helpers                                                         */
/* ------------------------------------------------------------------ */

let uidCounter = 0;

export function prefersReducedMotion() {
  return typeof window.matchMedia === 'function' &&
    window.matchMedia('(prefers-reduced-motion: reduce)').matches;
}

export function motionBehavior(fallback = 'smooth') {
  return prefersReducedMotion() ? 'auto' : fallback;
}

export function uid(prefix = 'el') {
  uidCounter += 1;
  return `${prefix}-${uidCounter}`;
}

export function h(tag, attrs, ...children) {
  const el = document.createElement(tag);
  if (attrs) {
    for (const [key, value] of Object.entries(attrs)) {
      if (value === null || value === undefined || value === false) continue;
      if (key === 'class' || key === 'className') {
        el.className = value;
      } else if (key === 'dataset') {
        Object.assign(el.dataset, value);
      } else if (key === 'style' && typeof value === 'object') {
        Object.assign(el.style, value);
      } else if (key === 'html') {
        el.innerHTML = value;
      } else if (key === 'text') {
        el.textContent = value;
      } else if (key.startsWith('on') && typeof value === 'function') {
        el.addEventListener(key.slice(2).toLowerCase(), value);
      } else if (key === 'value') {
        el.value = value;
      } else if (key === 'checked' || key === 'disabled' || key === 'selected' ||
        key === 'multiple' || key === 'required' || key === 'hidden' || key === 'autofocus') {
        el[key] = Boolean(value);
      } else if (key === 'for') {
        el.htmlFor = value;
      } else {
        el.setAttribute(key, value === true ? '' : String(value));
      }
    }
  }
  appendChildren(el, children);
  return el;
}

function appendChildren(parent, children) {
  for (const child of children) {
    if (child === null || child === undefined || child === false || child === '') continue;
    if (Array.isArray(child)) {
      appendChildren(parent, child);
    } else if (child instanceof Node) {
      parent.appendChild(child);
    } else {
      parent.appendChild(document.createTextNode(String(child)));
    }
  }
}

export function frag(...children) {
  const fragment = document.createDocumentFragment();
  appendChildren(fragment, children);
  return fragment;
}

export function clear(el) {
  while (el.firstChild) el.removeChild(el.firstChild);
  return el;
}

export function debounce(fn, wait = 250) {
  let timer = null;
  return (...args) => {
    clearTimeout(timer);
    timer = setTimeout(() => fn(...args), wait);
  };
}

/* ------------------------------------------------------------------ */
/* Icons (inline SVG — no external assets)                             */
/* ------------------------------------------------------------------ */

const ICONS = {
  grid: '<rect x="3" y="3" width="7" height="7" rx="1.5"/><rect x="14" y="3" width="7" height="7" rx="1.5"/><rect x="3" y="14" width="7" height="7" rx="1.5"/><rect x="14" y="14" width="7" height="7" rx="1.5"/>',
  file: '<path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><path d="M14 2v6h6"/><path d="M8 13h8M8 17h5"/>',
  folder: '<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>',
  tag: '<path d="M20.6 13.4 13.4 20.6a2 2 0 0 1-2.8 0l-7.2-7.2A2 2 0 0 1 3 12V5a2 2 0 0 1 2-2h7a2 2 0 0 1 1.4.6l7.2 7.2a2 2 0 0 1 0 2.6z"/><circle cx="7.5" cy="7.5" r="1.5"/>',
  zap: '<path d="M13 2 3 14h8l-1 8 10-12h-8z"/>',
  page: '<path d="M5 3h9l6 6v12a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1z"/><path d="M14 3v6h6"/>',
  compass: '<circle cx="12" cy="12" r="9"/><path d="m15.5 8.5-2 5-5 2 2-5z"/>',
  message: '<path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/>',
  image: '<rect x="3" y="3" width="18" height="18" rx="2"/><circle cx="8.5" cy="8.5" r="1.8"/><path d="m21 15-5-5L5 21"/>',
  sliders: '<path d="M4 6h9M17 6h3M4 12h3M11 12h9M4 18h11M19 18h1"/><circle cx="15" cy="6" r="2"/><circle cx="9" cy="12" r="2"/><circle cx="17" cy="18" r="2"/>',
  logout: '<path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4"/><path d="m16 17 5-5-5-5"/><path d="M21 12H9"/>',
  menu: '<path d="M3 6h18M3 12h18M3 18h18"/>',
  x: '<path d="M18 6 6 18M6 6l12 12"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  edit: '<path d="M12 20h9"/><path d="M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4z"/>',
  trash: '<path d="M3 6h18"/><path d="M8 6V4a1 1 0 0 1 1-1h6a1 1 0 0 1 1 1v2"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/><path d="M10 11v6M14 11v6"/>',
  up: '<path d="m18 15-6-6-6 6"/>',
  down: '<path d="m6 9 6 6 6-6"/>',
  'chevron-down': '<path d="m6 9 6 6 6-6"/>',
  'chevron-right': '<path d="m9 18 6-6-6-6"/>',
  external: '<path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"/><path d="M15 3h6v6"/><path d="M10 14 21 3"/>',
  refresh: '<path d="M21 12a9 9 0 1 1-2.64-6.36"/><path d="M21 3v6h-6"/>',
  swap: '<path d="M4 8h13"/><path d="m14 5 3 3-3 3"/><path d="M20 16H7"/><path d="m10 13-3 3 3 3"/>',
  copy: '<rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/>',
  upload: '<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><path d="m17 8-5-5-5 5"/><path d="M12 3v12"/>',
  download: '<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><path d="m7 10 5 5 5-5"/><path d="M12 15V3"/>',
  search: '<circle cx="11" cy="11" r="7"/><path d="m21 21-4.3-4.3"/>',
  'arrow-left': '<path d="M19 12H5"/><path d="m12 19-7-7 7-7"/>',
  'arrow-right': '<path d="M5 12h14"/><path d="m12 5 7 7-7 7"/>',
  shield: '<path d="M12 22s8-3.6 8-10V5l-8-3-8 3v7c0 6.4 8 10 8 10z"/><path d="m9 12 2 2 4-4"/>',
  key: '<circle cx="7.5" cy="15.5" r="4.5"/><path d="m11 12 9-9"/><path d="m17 3 4 4"/><path d="m14 6 2 2"/>',
  database: '<ellipse cx="12" cy="5" rx="8" ry="3"/><path d="M4 5v6c0 1.7 3.6 3 8 3s8-1.3 8-3V5"/><path d="M4 11v6c0 1.7 3.6 3 8 3s8-1.3 8-3v-6"/>',
  check: '<path d="M20 6 9 17l-5-5"/>',
  'check-circle': '<circle cx="12" cy="12" r="9"/><path d="m8.5 12 2.5 2.5 4.5-5"/>',
  'alert-circle': '<circle cx="12" cy="12" r="9"/><path d="M12 7v6"/><path d="M12 16.5h.01"/>',
  info: '<circle cx="12" cy="12" r="9"/><path d="M12 11v5"/><path d="M12 7.5h.01"/>',
  clock: '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>',
  monitor: '<rect x="2" y="3" width="20" height="14" rx="2"/><path d="M8 21h8M12 17v4"/>',
  smartphone: '<rect x="6" y="2" width="12" height="20" rx="2.5"/><path d="M11 18h2"/>',
  tablet: '<rect x="3" y="4" width="18" height="16" rx="2.5"/><path d="M10 17h4"/>',
  fold: '<rect x="2.5" y="5" width="8.5" height="14" rx="1.8"/><rect x="13" y="5" width="8.5" height="14" rx="1.8"/><path d="M12 4v16"/>',
  apple: '<path fill="currentColor" stroke="none" d="M12.152 6.896c-.948 0-2.415-1.078-3.96-1.04-2.04.027-3.91 1.183-4.961 3.014-2.117 3.675-.546 9.103 1.519 12.09 1.013 1.454 2.208 3.09 3.792 3.039 1.52-.065 2.09-.987 3.935-.987 1.831 0 2.35.987 3.96.948 1.637-.026 2.676-1.48 3.676-2.948 1.156-1.688 1.636-3.325 1.662-3.415-.039-.013-3.182-1.221-3.22-4.857-.026-3.04 2.48-4.494 2.597-4.559-1.429-2.09-3.623-2.324-4.39-2.376-2-.156-3.675 1.09-4.61 1.09zM15.53 3.83c.843-1.012 1.4-2.427 1.245-3.83-1.207.052-2.662.805-3.532 1.818-.78.896-1.454 2.338-1.273 3.714 1.338.104 2.715-.688 3.559-1.701"/>',
  android: '<path d="M5 11a7 7 0 0 1 14 0v6a1 1 0 0 1-1 1H6a1 1 0 0 1-1-1z"/><path d="m7 5-1.3-2M17 5l1.3-2"/><circle cx="9.5" cy="10.5" r=".9" fill="currentColor" stroke="none"/><circle cx="14.5" cy="10.5" r=".9" fill="currentColor" stroke="none"/><path d="M8 18v2M16 18v2"/>',
  windows: '<path fill="currentColor" stroke="none" d="M3 5.5 10.5 4.4v7.1H3zM11.5 4.3 21 3v8.5h-9.5zM3 12.5h7.5v7.1L3 18.5zM11.5 12.5H21V21l-9.5-1.3z"/>',
  server: '<rect x="3" y="4" width="18" height="7" rx="2"/><rect x="3" y="13" width="18" height="7" rx="2"/><path d="M7 7.5h.01M7 16.5h.01"/>',
  inbox: '<path d="M22 12h-6l-2 3h-4l-2-3H2"/><path d="M5.5 5.5 2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.5-6.5A2 2 0 0 0 16.7 4H7.3a2 2 0 0 0-1.8 1.5z"/>',
  eye: '<path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12z"/><circle cx="12" cy="12" r="3"/>',
  pin: '<path d="M12 17v5"/><path d="M9 10.8V6a3 3 0 0 1 6 0v4.8l2.5 3.2a1 1 0 0 1-.8 1.6H7.3a1 1 0 0 1-.8-1.6z"/>',
  spark: '<path d="m12 3 1.9 5.1L19 10l-5.1 1.9L12 17l-1.9-5.1L5 10l5.1-1.9z"/><path d="M19 15l.8 2.2L22 18l-2.2.8L19 21l-.8-2.2L16 18l2.2-.8z"/>',
  sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M2 12h2M20 12h2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M19.1 4.9l-1.4 1.4M6.3 17.7l-1.4 1.4"/>',
  link: '<path d="M10 13a5 5 0 0 0 7.5.5l2-2a5 5 0 0 0-7-7l-1.1 1.1"/><path d="M14 11a5 5 0 0 0-7.5-.5l-2 2a5 5 0 0 0 7 7l1.1-1.1"/>',
  code: '<path d="m8 7-5 5 5 5"/><path d="m16 7 5 5-5 5"/>',
};

export function svgIcon(name, className = '') {
  const span = document.createElement('span');
  span.innerHTML = `<svg class="icon${className ? ` ${className}` : ''}" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false">${ICONS[name] || ICONS.info}</svg>`;
  return span.firstElementChild;
}

/* ------------------------------------------------------------------ */
/* Device identification & collapsible lists                           */
/* ------------------------------------------------------------------ */

const FOLDABLE_RE = /surface\s*duo|\bduo\b|galaxy\s*z\s*(?:fold|flip)|\bsm-[fg]\d{3,}[a-z]*\b|pixel\s*fold|mate\s*x\d*\b|magic\s*v\d*\b|find\s*n\d*\b|oneplus\s*open|\brazr\b|foldable|折叠/i;
const TABLET_RE = /ipad|tablet|matepad|galaxy\s*tab|surface\s*go|xiaomi\s*pad|lenovo\s*tab|\bpad\b|平板/i;
const PHONE_RE = /iphone|ipod|\bandroid\b|harmonyos|openharmony|\bphone\b|手机|\bmobi/i;
const HARMONY_RE = /harmonyos|openharmony|\bharmony\b/i;
const APPLE_RE = /iphone|ipad|ipod|macintosh|mac\s*os|macbook|\bmac\b|\bios\b|darwin|apple(?!webkit)|苹果/i;
const ANDROID_RE = /surface\s*duo|\bduo\b|android|pixel|samsung|galaxy|\bsm-[a-z]\d|oneplus|xiaomi|redmi|huawei|oppo|vivo|realme|motorola/i;
const WINDOWS_RE = /windows|win64|win32|wow64|\bwin\b/i;
const CHROMEOS_RE = /\bcros\b|chromeos|chrome\s*os/i;
const LINUX_RE = /linux|x11|ubuntu|debian|fedora/i;

const OS_BADGE_ICONS = { apple: 'apple', android: 'android', windows: 'windows' };
const FORM_ICONS = { phone: 'smartphone', tablet: 'tablet', fold: 'fold', desktop: 'monitor' };

/**
 * Identify a device's form factor, OS and browser from a session name and UA.
 * Returns display-ready labels plus the icon pair used by deviceGlyph().
 */
export function identifyDevice({ name = '', userAgent = '', defaultForm = 'desktop' } = {}) {
  const label = String(name || '').trim();
  const ua = String(userAgent || '').trim();
  const text = `${label} ${ua}`;
  const lower = text.toLowerCase();

  let os = '';
  if (HARMONY_RE.test(lower)) os = 'harmony';
  else if (APPLE_RE.test(lower)) os = 'apple';
  else if (ANDROID_RE.test(lower)) os = 'android';
  else if (WINDOWS_RE.test(lower)) os = 'windows';
  else if (CHROMEOS_RE.test(lower)) os = 'chromeos';
  else if (LINUX_RE.test(lower)) os = 'linux';

  let form = '';
  if (FOLDABLE_RE.test(lower)) form = 'fold';
  else if (/ipad/i.test(lower)) form = 'tablet';
  else if (/macintosh/i.test(lower) && /\bmobile\b/i.test(ua)) form = 'tablet';
  else if (TABLET_RE.test(lower)) form = 'tablet';
  else if (/\bandroid\b/i.test(lower) && ua && !/\bmobile\b/i.test(ua)) form = 'tablet';
  else if (PHONE_RE.test(lower)) form = 'phone';

  if (!form) {
    const mobileOS = os === 'apple' || os === 'android' || os === 'harmony' || os === '';
    if (defaultForm === 'phone' && mobileOS) form = 'phone';
    else if (defaultForm === 'tablet' && mobileOS) form = 'tablet';
    else if (defaultForm === 'fold' && mobileOS) form = 'fold';
    else form = 'desktop';
  }

  let browser = '';
  if (ua) {
    if (/MicroMessenger/i.test(ua)) browser = '微信';
    else if (/SamsungBrowser/i.test(ua)) browser = '三星浏览器';
    else if (/Edg(?:A|iOS)?\//i.test(ua)) browser = 'Edge';
    else if (/OPR\/|Opera/i.test(ua)) browser = 'Opera';
    else if (/Firefox\/|FxiOS\//i.test(ua)) browser = 'Firefox';
    else if (/CriOS\/|Chrome\//i.test(ua)) browser = 'Chrome';
    else if (/Safari\//i.test(ua)) browser = 'Safari';
  }

  let platform = '';
  if (form === 'fold') {
    platform = /surface\s*duo|\bduo\b/i.test(text) ? 'Surface Duo' : '折叠屏';
  } else if (form === 'tablet') {
    platform = os === 'apple' ? 'iPad'
      : os === 'android' ? 'Android 平板'
        : os === 'harmony' ? 'HarmonyOS 平板' : '平板';
  } else if (form === 'phone') {
    platform = os === 'apple' ? 'iPhone'
      : os === 'android' ? 'Android'
        : os === 'harmony' ? 'HarmonyOS' : '手机';
  } else {
    platform = os === 'apple' ? 'macOS'
      : os === 'windows' ? 'Windows'
        : os === 'chromeos' ? 'ChromeOS'
          : os === 'linux' ? 'Linux'
            : os === 'android' ? 'Android'
              : os === 'harmony' ? 'HarmonyOS' : '';
  }

  return {
    form,
    os,
    icon: FORM_ICONS[form] || 'monitor',
    browser,
    platform,
    label: [platform, browser].filter(Boolean).join(' · '),
  };
}

/** Render a device icon with an optional OS badge in its corner. */
export function deviceGlyph(profile = {}) {
  const main = profile.icon || 'monitor';
  const badge = OS_BADGE_ICONS[profile.os] || '';
  const glyph = h('span', { class: `device-glyph${badge ? ' has-os' : ''}`.trim() });
  glyph.append(svgIcon(main, 'device-glyph-main'));
  if (badge) glyph.append(svgIcon(badge, 'device-glyph-os'));
  return glyph;
}

/** Render a list that folds everything past `limit` behind a subtle toggle. */
export function collapsibleList(container, items, {
  limit = 4,
  unit = '项',
  moreLabel = '查看全部',
  collapseLabel = '收起',
  expanded = false,
  renderItem = null,
  onToggle = null,
} = {}) {
  const list = Array.isArray(items) ? items.slice() : [];
  const total = list.length;
  const cap = Math.max(1, Number(limit) || 4);
  let isExpanded = Boolean(expanded);

  function render() {
    const visible = isExpanded ? list : list.slice(0, cap);
    const nodes = visible.map((item, index) => renderItem(item, index));
    if (total > cap) {
      const hidden = total - cap;
      const toggle = h('button', {
        type: 'button',
        class: 'list-more-toggle',
        'aria-expanded': isExpanded ? 'true' : 'false',
        onClick: () => {
          isExpanded = !isExpanded;
          if (typeof onToggle === 'function') onToggle(isExpanded);
          render();
        },
      }, isExpanded ? collapseLabel : moreLabel, svgIcon(isExpanded ? 'up' : 'chevron-down'));
      nodes.push(h('div', { class: 'list-more' },
        h('span', { class: 'list-more-text' },
          isExpanded ? `共 ${total} ${unit}` : `另有 ${hidden} ${unit}`),
        h('span', { class: 'list-more-sep', 'aria-hidden': 'true' }, '·'),
        toggle));
    }
    container.replaceChildren(...nodes);
  }

  render();
  return { render, isExpanded: () => isExpanded };
}

/* ------------------------------------------------------------------ */
/* Buttons, badges and small components                                */
/* ------------------------------------------------------------------ */

export function button(label, {
  variant = 'secondary',
  size = '',
  icon = '',
  type = 'button',
  className = '',
  onClick = null,
  disabled = false,
  title = '',
  ariaLabel = '',
} = {}) {
  const classes = ['btn', `btn-${variant}`];
  if (size) classes.push(`btn-${size}`);
  if (!label) classes.push('btn-icon');
  if (className) classes.push(className);
  const el = h('button', {
    type,
    class: classes.join(' '),
    disabled,
    title: title || undefined,
    'aria-label': ariaLabel || (label ? undefined : title || undefined),
    onClick,
  });
  if (icon) el.append(svgIcon(icon));
  if (label) el.append(h('span', { class: 'btn-label' }, label));
  return el;
}

export function linkButton(label, href, {
  variant = 'secondary',
  size = '',
  icon = '',
  className = '',
  target = '',
  download = '',
  title = '',
} = {}) {
  const classes = ['btn', `btn-${variant}`];
  if (size) classes.push(`btn-${size}`);
  if (!label) classes.push('btn-icon');
  if (className) classes.push(className);
  const el = h('a', {
    href,
    class: classes.join(' '),
    target: target || undefined,
    rel: target === '_blank' ? 'noopener noreferrer' : undefined,
    download: download || undefined,
    title: title || undefined,
    'aria-label': label ? undefined : title || undefined,
  });
  if (icon) el.append(svgIcon(icon));
  if (label) el.append(h('span', { class: 'btn-label' }, label));
  return el;
}

const STATUS_LABELS = {
  draft: '草稿',
  published: '已发布',
  pending: '待审',
  approved: '已通过',
  spam: '垃圾',
  rejected: '已拒绝',
  read: '只读',
  write: '读写',
  site: '网站信息',
  database: '数据库',
  admin: '管理员',
  done: '已完成',
};

export function statusLabel(status) {
  return STATUS_LABELS[status] || status || '未知';
}

export function statusBadge(status) {
  return h('span', { class: `badge badge-${status || 'muted'}` }, statusLabel(status));
}

export function clearButtonSuccess(btn) {
  if (!btn) return;
  if (btn._successTimer) {
    window.clearTimeout(btn._successTimer);
    btn._successTimer = 0;
  }
  btn.classList.remove('is-success');
  const extra = btn.querySelector('.btn-success-icon');
  if (extra) extra.remove();
  const label = btn.querySelector('.btn-label');
  if (label && btn.dataset.successLabel) {
    label.textContent = btn.dataset.successLabel;
    delete btn.dataset.successLabel;
  }
  if (btn.dataset.successDisabled === '0') btn.disabled = false;
  delete btn.dataset.successDisabled;
}

export function setButtonBusy(btn, busy, busyLabel = '处理中…') {
  if (!btn) return;
  const label = btn.querySelector('.btn-label') || btn;
  if (busy) {
    clearButtonSuccess(btn);
    if (btn.classList.contains('is-busy')) return;
    if (!btn.dataset.idleLabel) btn.dataset.idleLabel = label.textContent;
    btn.disabled = true;
    btn.classList.add('is-busy');
    if (!btn.querySelector('.btn-spinner')) {
      const spinner = h('span', { class: 'btn-spinner', 'aria-hidden': 'true' });
      btn.insertBefore(spinner, btn.firstChild);
    }
    btn.setAttribute('aria-busy', 'true');
    if (btn.querySelector('.btn-label')) label.textContent = busyLabel;
  } else {
    btn.disabled = false;
    btn.classList.remove('is-busy');
    btn.removeAttribute('aria-busy');
    const spinner = btn.querySelector('.btn-spinner');
    if (spinner) spinner.remove();
    if (btn.dataset.idleLabel && btn.querySelector('.btn-label')) {
      label.textContent = btn.dataset.idleLabel;
      delete btn.dataset.idleLabel;
    }
  }
}

/** 短暂显示静态成功态（绿色对勾 + 文案），结束后恢复按钮原始状态。 */
export function flashButtonSuccess(btn, successLabel = '已保存', duration = 1600) {
  if (!btn) return;
  if (btn.classList.contains('is-busy')) setButtonBusy(btn, false);
  clearButtonSuccess(btn);
  const label = btn.querySelector('.btn-label');
  if (label) {
    btn.dataset.successLabel = label.textContent;
    label.textContent = successLabel;
  }
  btn.dataset.successDisabled = btn.disabled ? '1' : '0';
  if (!btn.querySelector('.btn-success-icon')) {
    const icon = svgIcon('check');
    icon.classList.add('btn-success-icon');
    btn.insertBefore(icon, btn.firstChild);
  }
  btn.classList.add('is-success');
  btn.disabled = true;
  btn._successTimer = window.setTimeout(() => clearButtonSuccess(btn), duration);
}

/* ------------------------------------------------------------------ */
/* Form helpers                                                        */
/* ------------------------------------------------------------------ */

export function field(labelText, control, { hint = '', required = false, error = '', status = '' } = {}) {
  if (!control.id) control.id = uid('field');
  const hintId = hint ? `${control.id}-hint` : '';
  const statusId = status ? `${control.id}-status` : '';
  const describedBy = [hintId, statusId].filter(Boolean).join(' ');
  const errorEl = h('p', { class: 'field-error', id: `${control.id}-error`, role: 'alert' });
  if (required) control.setAttribute('aria-required', 'true');
  if (describedBy) control.setAttribute('aria-describedby', describedBy);
  const label = h('label', { class: 'field-label', for: control.id },
    labelText,
    required ? h('span', { class: 'req', 'aria-hidden': 'true' }, ' *') : null);
  const statusEl = h('p', { class: 'field-status', id: `${control.id}-status`, role: 'status' }, status);
  statusEl.hidden = !status;
  const wrap = h('div', { class: 'field' },
    label,
    control,
    statusEl,
    hint ? h('p', { class: 'field-hint', id: hintId }, hint) : null,
    errorEl);
  wrap.control = control;
  wrap.errorEl = errorEl;
  wrap.statusEl = statusEl;
  setFieldError(wrap, error);
  return wrap;
}

export function setFieldStatus(wrap, status) {
  if (!wrap || !wrap.statusEl) return;
  wrap.statusEl.textContent = status || '';
  wrap.statusEl.hidden = !status;
}

/**
 * Copy column headings onto table cells so the same markup can become
 * labelled cards on small screens. The CSS only consumes these labels in
 * the mobile breakpoint.
 */
export function labelTable(table) {
  if (!table) return table;
  const headers = Array.from(table.querySelectorAll('thead th'))
    .map((th) => (th.textContent || '').trim());
  table.querySelectorAll('tbody tr').forEach((row) => {
    Array.from(row.children).forEach((cell, index) => {
      const label = headers[index];
      if (label) cell.setAttribute('data-label', label);
    });
  });
  return table;
}

export function setFieldError(fieldWrap, message) {
  if (!fieldWrap) return;
  const errorEl = fieldWrap.errorEl;
  const control = fieldWrap.control;
  if (errorEl) {
    errorEl.textContent = message || '';
    errorEl.hidden = !message;
  }
  if (control) {
    control.classList.toggle('is-invalid', Boolean(message));
    if (message) control.setAttribute('aria-invalid', 'true');
    else control.removeAttribute('aria-invalid');
  }
}

export function checkboxField(labelText, checked, { hint = '', className = '' } = {}) {
  const input = h('input', { type: 'checkbox', checked });
  const outer = h('div', { class: `field field-switch ${className}`.trim() },
    h('label', { class: 'switch-line' },
      h('span', { class: 'switch-copy' },
        h('span', { class: 'switch-label' }, labelText),
        hint ? h('span', { class: 'switch-hint' }, hint) : null),
      h('span', { class: 'switch-control' },
        input,
        h('span', { class: 'switch-track', 'aria-hidden': 'true' }))));
  outer.control = input;
  return outer;
}

export function textInput(value = '', attrs = {}) {
  return h('input', { class: 'input', type: 'text', value: value ?? '', ...attrs });
}

export function textareaInput(value = '', attrs = {}) {
  return h('textarea', { class: 'input', rows: 4, ...attrs }, value ?? '');
}

/* ------------------------------------------------------------------ */
/* Feedback: toast, modal, confirm, form modal                         */
/* ------------------------------------------------------------------ */

const TOAST_ICONS = { success: 'check-circle', error: 'alert-circle', info: 'info' };

export function toast(message, type = 'info', timeout = 4200) {
  let region = document.getElementById('toast-region');
  if (!region) {
    region = h('div', { id: 'toast-region', class: 'toast-region', role: 'status', 'aria-live': 'polite' });
    document.body.append(region);
  }
  const el = h('div', { class: `toast toast-${type}` },
    svgIcon(TOAST_ICONS[type] || 'info'),
    h('div', { class: 'toast-msg' }, message),
    h('button', {
      type: 'button',
      class: 'toast-close',
      'aria-label': '关闭提示',
      onClick: () => dismiss(),
    }, svgIcon('x')));
  region.append(el);

  let timer = 0;
  let dismissed = false;
  const schedule = (delay) => {
    window.clearTimeout(timer);
    timer = window.setTimeout(dismiss, delay);
  };
  const pause = () => window.clearTimeout(timer);
  schedule(timeout);
  el.addEventListener('mouseenter', pause);
  el.addEventListener('mouseleave', () => { if (!dismissed) schedule(1500); });
  el.addEventListener('focusin', pause);
  el.addEventListener('focusout', () => { if (!dismissed) schedule(1500); });

  function dismiss() {
    if (dismissed) return;
    dismissed = true;
    window.clearTimeout(timer);
    const remove = () => el.remove();
    if (prefersReducedMotion()) {
      remove();
      return;
    }
    el.classList.add('toast-out');
    el.addEventListener('animationend', remove, { once: true });
    window.setTimeout(remove, 260);
  }
  return dismiss;
}

export function openModal({
  title = '',
  body = null,
  footer = null,
  size = 'md',
  onClose = null,
  closeOnBackdrop = true,
} = {}) {
  if (state.activeModal) state.activeModal.close({ immediate: true });

  const root = document.getElementById('modal-root');
  if (!root) throw new Error('缺少 modal-root 容器');
  const titleId = uid('modal-title');
  const previous = document.activeElement;
  const backdrop = h('div', { class: 'modal-backdrop' });
  const panel = h('div', {
    class: `modal modal-${size}`,
    role: 'dialog',
    'aria-modal': 'true',
    'aria-labelledby': titleId,
    tabindex: '-1',
  });
  const closeBtn = h('button', {
    type: 'button',
    class: 'btn btn-ghost btn-icon modal-close',
    'aria-label': '关闭对话框',
    onClick: () => close(),
  }, svgIcon('x'));
  const bodyEl = h('div', { class: 'modal-body' });
  if (body) bodyEl.append(body);

  panel.append(
    h('header', { class: 'modal-header' },
      h('h2', { class: 'modal-title', id: titleId }, title),
      closeBtn),
    bodyEl);

  let footerEl = null;
  if (footer) {
    footerEl = h('footer', { class: 'modal-footer' });
    footerEl.append(footer);
    panel.append(footerEl);
  }

  backdrop.append(panel);
  clear(root).append(backdrop);
  document.body.classList.add('modal-open');

  let closed = false;
  let cleanupTimer = 0;
  const cleanup = () => {
    if (cleanupTimer) {
      window.clearTimeout(cleanupTimer);
      cleanupTimer = 0;
    }
    if (root.contains(backdrop)) root.replaceChildren();
    if (!state.activeModal) document.body.classList.remove('modal-open');
  };
  const close = (options = {}) => {
    if (closed) return;
    closed = true;
    document.removeEventListener('keydown', onKeyDown, true);
    if (state.activeModal && state.activeModal.close === close) state.activeModal = null;
    if (previous && typeof previous.focus === 'function') {
      try { previous.focus({ preventScroll: true }); } catch { /* ignore */ }
    }
    if (typeof onClose === 'function') onClose();
    if ((options && options.immediate) || prefersReducedMotion()) {
      cleanup();
      return;
    }
    backdrop.classList.add('is-closing');
    backdrop.addEventListener('animationend', cleanup, { once: true });
    cleanupTimer = window.setTimeout(cleanup, 280);
  };

  const focusableSelector = 'a[href], button:not([disabled]), textarea:not([disabled]), input:not([disabled]), select:not([disabled]), [tabindex]:not([tabindex="-1"])';
  const listFocusable = () => Array.from(panel.querySelectorAll(focusableSelector))
    .filter((el) => el.offsetParent !== null || el === document.activeElement);

  const onKeyDown = (event) => {
    if (event.key === 'Escape') {
      event.preventDefault();
      close();
      return;
    }
    if (event.key !== 'Tab') return;
    const items = listFocusable();
    if (!items.length) {
      event.preventDefault();
      panel.focus();
      return;
    }
    const first = items[0];
    const last = items[items.length - 1];
    if (event.shiftKey && (document.activeElement === first || !panel.contains(document.activeElement))) {
      event.preventDefault();
      last.focus();
    } else if (!event.shiftKey && document.activeElement === last) {
      event.preventDefault();
      first.focus();
    }
  };

  document.addEventListener('keydown', onKeyDown, true);
  if (closeOnBackdrop) {
    backdrop.addEventListener('mousedown', (event) => {
      if (event.target === backdrop) close();
    });
  }

  state.activeModal = { close, panel, bodyEl, footerEl };
  requestAnimationFrame(() => {
    const autofocus = panel.querySelector('[autofocus]');
    const firstField = panel.querySelector('input:not([type="hidden"]), textarea, select, button.btn-primary');
    (autofocus || firstField || panel).focus({ preventScroll: true });
  });

  return { close, panel, bodyEl, footerEl, backdrop };
}

export function closeAllModals() {
  if (state.activeModal) state.activeModal.close();
}

export function confirmDialog({
  title = '确认操作',
  message = '',
  confirmText = '确认',
  cancelText = '取消',
  danger = true,
} = {}) {
  return new Promise((resolve) => {
    let settled = false;
    const finish = (value) => {
      if (settled) return;
      settled = true;
      resolve(value);
      modal.close();
    };
    const cancelBtn = button(cancelText, { onClick: () => finish(false) });
    const confirmBtn = button(confirmText, {
      variant: danger ? 'danger' : 'primary',
      onClick: () => finish(true),
    });
    const modal = openModal({
      title,
      size: 'sm',
      body: h('p', { class: 'modal-message' }, message),
      footer: frag(cancelBtn, confirmBtn),
      onClose: () => {
        if (!settled) {
          settled = true;
          resolve(false);
        }
      },
    });
  });
}

export function formModal({
  title,
  content,
  submitLabel = '保存',
  cancelLabel = '取消',
  size = 'md',
  danger = false,
  onSubmit,
  onClose = null,
}) {
  const formId = uid('modal-form');
  const errorBox = h('div', { class: 'form-error', role: 'alert', hidden: true });
  const form = h('form', { id: formId, class: 'form-stack', novalidate: true }, content, errorBox);
  const cancelBtn = button(cancelLabel, { onClick: () => modal.close() });
  const submitBtn = h('button', {
    type: 'submit',
    class: `btn btn-${danger ? 'danger' : 'primary'}`,
    form: formId,
  }, h('span', { class: 'btn-label' }, submitLabel));

  const showError = (message) => {
    errorBox.textContent = message || '操作失败，请稍后重试。';
    errorBox.hidden = false;
    errorBox.scrollIntoView({ block: 'nearest', behavior: motionBehavior() });
  };

  const modal = openModal({
    title,
    size,
    body: form,
    footer: frag(cancelBtn, submitBtn),
    onClose,
  });

  form.addEventListener('submit', async (event) => {
    event.preventDefault();
    errorBox.hidden = true;
    setButtonBusy(submitBtn, true, '保存中…');
    try {
      await onSubmit({ form, close: modal.close, showError });
      setButtonBusy(submitBtn, false);
      flashButtonSuccess(submitBtn, submitLabel === '保存' ? '已保存' : '已完成', 800);
      window.setTimeout(() => modal.close(), 860);
    } catch (err) {
      showError(err && err.message ? err.message : '操作失败，请稍后重试。');
    } finally {
      if (!submitBtn.classList.contains('is-success')) setButtonBusy(submitBtn, false);
    }
  });

  return { form, modal, submitBtn, showError };
}

/* ------------------------------------------------------------------ */
/* Page state blocks                                                   */
/* ------------------------------------------------------------------ */

export function loadingState(text = '正在加载…') {
  return h('div', { class: 'state-block state-loading', role: 'status', 'aria-live': 'polite' },
    h('span', { class: 'spinner', 'aria-hidden': 'true' }),
    h('p', { class: 'state-title' }, text),
    h('div', { class: 'skeleton-lines', 'aria-hidden': 'true' },
      h('span', { class: 'skeleton', style: { width: '72%' } }),
      h('span', { class: 'skeleton', style: { width: '54%' } }),
      h('span', { class: 'skeleton', style: { width: '64%' } })));
}

export function emptyState({ icon = 'inbox', title = '暂无内容', description = '', action = null } = {}) {
  return h('div', { class: 'state-block state-empty' },
    h('span', { class: 'state-icon' }, svgIcon(icon)),
    h('h3', { class: 'state-title' }, title),
    description ? h('p', { class: 'state-desc' }, description) : null,
    action ? h('div', { class: 'state-action' }, action) : null);
}

export function errorState(error, onRetry = null) {
  const message = error && error.message ? error.message : '发生未知错误。';
  return h('div', { class: 'state-block state-error', role: 'alert' },
    h('span', { class: 'state-icon state-icon-danger' }, svgIcon('alert-circle')),
    h('h3', { class: 'state-title' }, '加载失败'),
    h('p', { class: 'state-desc' }, message),
    onRetry ? h('div', { class: 'state-action' },
      button('重试', { variant: 'primary', icon: 'refresh', onClick: onRetry })) : null);
}

export function pagination(meta, onPage) {
  const info = (meta && meta.pagination) ? meta.pagination : meta;
  if (!info || !info.total) return null;
  const page = Number(info.page) || 1;
  const totalPages = Number(info.total_pages) || 1;
  const total = Number(info.total) || 0;

  const prevBtn = button('上一页', {
    variant: 'secondary',
    size: 'sm',
    disabled: page <= 1,
    onClick: () => onPage(page - 1),
  });
  const nextBtn = button('下一页', {
    variant: 'secondary',
    size: 'sm',
    disabled: page >= totalPages,
    onClick: () => onPage(page + 1),
  });

  return h('div', { class: 'pagination' },
    h('span', { class: 'pagination-info' }, `共 ${formatNumber(total)} 条 · 第 ${page} / ${totalPages} 页`),
    h('div', { class: 'pagination-controls' }, prevBtn, nextBtn));
}

/* ------------------------------------------------------------------ */
/* Formatting                                                          */
/* ------------------------------------------------------------------ */

const numberFormatter = new Intl.NumberFormat('zh-CN');

export function formatNumber(value) {
  const n = Number(value);
  return Number.isFinite(n) ? numberFormatter.format(n) : '0';
}

function pad2(n) {
  return String(n).padStart(2, '0');
}

export function formatDateTime(ts) {
  const n = Number(ts);
  if (!n) return '—';
  const d = new Date(n * 1000);
  if (Number.isNaN(d.getTime())) return '—';
  return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())} ${pad2(d.getHours())}:${pad2(d.getMinutes())}`;
}

export function formatDate(ts) {
  const n = Number(ts);
  if (!n) return '—';
  const d = new Date(n * 1000);
  if (Number.isNaN(d.getTime())) return '—';
  return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}`;
}

export function formatRelative(ts) {
  const n = Number(ts);
  if (!n) return '—';
  const diff = Math.floor(Date.now() / 1000) - n;
  if (diff < 0) return formatDateTime(n);
  if (diff < 60) return '刚刚';
  if (diff < 3600) return `${Math.floor(diff / 60)} 分钟前`;
  if (diff < 86400) return `${Math.floor(diff / 3600)} 小时前`;
  if (diff < 7 * 86400) return `${Math.floor(diff / 86400)} 天前`;
  return formatDate(n);
}

export function formatBytes(bytes) {
  const n = Number(bytes);
  if (!Number.isFinite(n) || n <= 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB'];
  let value = n;
  let i = 0;
  while (value >= 1024 && i < units.length - 1) {
    value /= 1024;
    i += 1;
  }
  return `${value >= 10 || i === 0 ? Math.round(value) : value.toFixed(1)} ${units[i]}`;
}

export function truncate(text, length = 80) {
  const str = String(text || '');
  return str.length > length ? `${str.slice(0, length)}…` : str;
}

export function tsToLocalInput(ts) {
  const n = Number(ts);
  if (!n) return '';
  const d = new Date(n * 1000);
  if (Number.isNaN(d.getTime())) return '';
  return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}T${pad2(d.getHours())}:${pad2(d.getMinutes())}`;
}

export function localInputToTs(value) {
  if (!value) return 0;
  const ms = new Date(value).getTime();
  return Number.isFinite(ms) ? Math.floor(ms / 1000) : 0;
}

/* ------------------------------------------------------------------ */
/* Nav icon resolution (mirrors backend priority)                      */
/* ------------------------------------------------------------------ */

export function initialOf(name) {
  const trimmed = String(name || '').trim();
  if (!trimmed) return '·';
  const first = Array.from(trimmed)[0];
  if (/^[a-z]$/i.test(first)) return first.toUpperCase();
  return first;
}

/* ------------------------------------------------------------------ */
/* WebAuthn / passkey helpers                                          */
/* ------------------------------------------------------------------ */

export function base64urlToBytes(value) {
  const normalized = String(value || '').replace(/-/g, '+').replace(/_/g, '/');
  const padded = normalized + '='.repeat((4 - (normalized.length % 4)) % 4);
  const binary = atob(padded);
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i += 1) bytes[i] = binary.charCodeAt(i);
  return bytes;
}

export function bytesToBase64url(value) {
  const bytes = value instanceof Uint8Array ? value : new Uint8Array(value);
  let binary = '';
  for (let i = 0; i < bytes.length; i += 1) binary += String.fromCharCode(bytes[i]);
  return btoa(binary).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

export function passkeySupported() {
  return Boolean(window.isSecureContext && window.PublicKeyCredential && navigator.credentials);
}

function prepareCreationOptions(payload) {
  const publicKey = { ...((payload && payload.publicKey) || payload) };
  publicKey.challenge = base64urlToBytes(publicKey.challenge);
  if (publicKey.user) {
    publicKey.user = { ...publicKey.user, id: base64urlToBytes(publicKey.user.id) };
  }
  if (Array.isArray(publicKey.excludeCredentials)) {
    publicKey.excludeCredentials = publicKey.excludeCredentials.map((item) => ({
      ...item,
      id: base64urlToBytes(item.id),
    }));
  }
  return publicKey;
}

function prepareRequestOptions(payload) {
  const publicKey = { ...((payload && payload.publicKey) || payload) };
  publicKey.challenge = base64urlToBytes(publicKey.challenge);
  if (Array.isArray(publicKey.allowCredentials)) {
    publicKey.allowCredentials = publicKey.allowCredentials.map((item) => ({
      ...item,
      id: base64urlToBytes(item.id),
    }));
  }
  return publicKey;
}

export async function createPasskey(payload) {
  if (!passkeySupported()) {
    throw new ApiError('当前浏览器或连接方式不支持通行密钥，请使用 HTTPS 访问。');
  }
  const credential = await navigator.credentials.create({ publicKey: prepareCreationOptions(payload) });
  if (!credential) throw new ApiError('创建通行密钥已取消。');
  return credential;
}

export async function getPasskeyAssertion(payload) {
  if (!passkeySupported()) {
    throw new ApiError('当前浏览器或连接方式不支持通行密钥，请使用 HTTPS 访问。');
  }
  const assertion = await navigator.credentials.get({ publicKey: prepareRequestOptions(payload) });
  if (!assertion) throw new ApiError('通行密钥登录已取消。');
  return assertion;
}

export function credentialToJSON(credential) {
  const response = credential.response || {};
  const payload = {
    id: credential.id,
    rawId: bytesToBase64url(new Uint8Array(credential.rawId)),
    type: credential.type,
    clientExtensionResults: typeof credential.getClientExtensionResults === 'function'
      ? credential.getClientExtensionResults()
      : {},
    response: {
      clientDataJSON: bytesToBase64url(new Uint8Array(response.clientDataJSON)),
    },
  };
  if (response.attestationObject) {
    payload.response.attestationObject = bytesToBase64url(new Uint8Array(response.attestationObject));
  }
  if (response.authenticatorData) {
    payload.response.authenticatorData = bytesToBase64url(new Uint8Array(response.authenticatorData));
    payload.response.signature = bytesToBase64url(new Uint8Array(response.signature));
    payload.response.userHandle = response.userHandle
      ? bytesToBase64url(new Uint8Array(response.userHandle))
      : null;
  }
  if (credential.authenticatorAttachment) {
    payload.authenticatorAttachment = credential.authenticatorAttachment;
  }
  return payload;
}

export function passkeyErrorMessage(err) {
  if (!err) return '通行密钥操作失败。';
  if (err.name === 'NotAllowedError') return '操作已取消或超时，请重试。';
  if (err.name === 'SecurityError') return '当前域名不允许使用通行密钥，请确认使用 HTTPS 访问。';
  if (err.name === 'InvalidStateError') return '这台设备已经注册过该通行密钥。';
  if (err.name === 'NotSupportedError') return '当前浏览器不支持所需的通行密钥能力。';
  return err.message || '通行密钥操作失败。';
}

export function faviconFor(url) {
  const raw = String(url || '').trim();
  if (!/^https?:\/\//i.test(raw)) return '';
  try {
    const parsed = new URL(raw);
    return `${parsed.protocol}//${parsed.host}/favicon.ico`;
  } catch {
    return '';
  }
}

export function iconPreview(item = {}, size = 'md') {
  const wrap = h('span', { class: `nav-icon nav-icon-${size}` });
  const initial = () => {
    wrap.classList.add('is-initial');
    wrap.replaceChildren(h('span', { class: 'nav-icon-initial' }, initialOf(item.name)));
  };
  const image = (src) => {
    initial();
    const img = h('img', {
      class: 'nav-icon-img',
      src,
      alt: '',
      loading: 'lazy',
      referrerpolicy: 'no-referrer',
    });
    img.addEventListener('load', () => {
      img.classList.remove('nav-icon-img');
      wrap.classList.remove('is-initial');
      wrap.classList.add('is-image');
      wrap.replaceChildren(img);
    }, { once: true });
    img.addEventListener('error', () => {
      img.remove();
    }, { once: true });
    wrap.append(img);
  };

  const icon = String(item.icon || '').trim();
  if (icon) {
    if (/^https?:\/\//i.test(icon) || icon.startsWith('/')) image(icon);
    else {
      wrap.classList.add('is-text');
      wrap.replaceChildren(h('span', { class: 'nav-icon-emoji' }, icon));
    }
    return wrap;
  }
  const favicon = faviconFor(item.url);
  if (favicon) image(favicon);
  else initial();
  return wrap;
}

/* ------------------------------------------------------------------ */
/* Misc utilities                                                      */
/* ------------------------------------------------------------------ */

export async function copyText(text) {
  const value = String(text ?? '');
  try {
    if (navigator.clipboard && window.isSecureContext) {
      await navigator.clipboard.writeText(value);
      return true;
    }
  } catch {
    /* fall through */
  }
  const area = h('textarea', { class: 'copy-fallback', readonly: true, 'aria-hidden': 'true' });
  area.value = value;
  document.body.append(area);
  area.select();
  let ok = false;
  try { ok = document.execCommand('copy'); } catch { ok = false; }
  area.remove();
  return ok;
}

export function isHttpUrl(url) {
  return /^https?:\/\/[^\s]+$/i.test(String(url || '').trim());
}

// Backend origins are advertised to browsers and generated frontend bundles,
// so they must be a bare http(s) origin: no credentials, path, query or hash.
export function isHttpOrigin(url) {
  const raw = String(url || '').trim();
  if (!raw || !/^https?:\/\//i.test(raw)) return false;
  try {
    const parsed = new URL(raw);
    if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') return false;
    if (parsed.username || parsed.password) return false;
    if (parsed.pathname && parsed.pathname !== '/') return false;
    if (parsed.search || parsed.hash) return false;
    return Boolean(parsed.hostname);
  } catch {
    return false;
  }
}

export function safeHref(url) {
  const raw = String(url || '').trim();
  if (/^https?:\/\//i.test(raw)) return raw;
  if (raw.startsWith('/') && !raw.startsWith('//')) return raw;
  return '';
}

export function errorBox(message) {
  return h('div', { class: 'form-error', role: 'alert' }, message);
}

export function pageHeader(title, description, actions = null) {
  return h('div', { class: 'section-heading' },
    h('div', {},
      h('h2', { class: 'section-title' }, title),
      description ? h('p', { class: 'section-desc' }, description) : null),
    actions ? h('div', { class: 'section-actions' }, actions) : null);
}
