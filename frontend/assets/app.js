/* ==========================================================================
 * Mote 公共前端
 *
 * 零构建、无依赖。公开页面由服务端渲染，本脚本只负责主题切换、菜单、灯箱、
 * 评论、点赞与解锁等交互增强；不接管站内路由，也不替换服务端注入的 #main。
 * 历史 SPA 渲染函数仍保留在文件后部，但 init() 不再调用它们。
 * ========================================================================== */
(function () {
  'use strict';

  /* ---------- 配置与常量 ---------- */

  var cfg = window.MOTE_CONFIG || {};
  var API = location.origin + '/api/v1';
  var THEME_KEY = 'mote.theme';
  var NAV_STORAGE_PREFIX = 'mote.nav.';
  var DEFAULT_SITE_TITLE = '';
  var DEFAULT_SITE_DESCRIPTION = '';
  var SITE_CACHE_KEY = 'mote.site';

  var TYPE_LABELS = {
    post: '文章',
    page: '页面',
    moment: '瞬间',
    nav: '导航'
  };
  var TYPE_ORDER = ['post', 'page', 'moment', 'nav'];

  var ICON_PATHS = {
    search: [
      'M11 19a8 8 0 1 0 0-16 8 8 0 0 0 0 16Z',
      'm21 21-4.35-4.35'
    ],
    chevron: ['m6 9 6 6 6-6'],
    external: [
      'M14 4h6v6',
      'M20 4 10 14',
      'M18 14v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h5'
    ],
    close: ['m6 6 12 12M18 6 6 18']
  };

  /* ---------- DOM ---------- */

  var mainEl = document.getElementById('main');
  var headerEl = document.getElementById('site-header');
  var primaryNav = document.getElementById('primary-nav');
  var menuToggle = document.getElementById('menu-toggle');
  var themeControl = document.getElementById('theme-control');
  var themeToggle = document.getElementById('theme-toggle');
  var themeMenu = document.getElementById('theme-menu');
  var themeOptions = themeMenu
    ? Array.prototype.slice.call(themeMenu.querySelectorAll('[data-theme-mode]'))
    : [];
  var metaDescriptionEl = document.querySelector('meta[name="description"]');
  var metaThemeColorEl = document.getElementById('meta-theme-color');

  /* ---------- 运行状态 ---------- */

  var HERO_SEEN_KEY = 'mote.hero.seen';

  var state = {
    site: null,
    renderToken: 0,
    controller: null,
    route: null,
    pageMeta: { title: '', description: '' },
    heroSeen: hasSeenHero()
  };

  function hasSeenHero() {
    try { return localStorage.getItem(HERO_SEEN_KEY) === '1'; } catch (err) { return false; }
  }

  function rememberHeroSeen() {
    if (state.heroSeen) return;
    state.heroSeen = true;
    try { localStorage.setItem(HERO_SEEN_KEY, '1'); } catch (err) { /* storage can be unavailable */ }
  }

  var sitePromise = null;
  var probeTimer = null;
  var taxonomyCache = { categories: null, tags: null };
  var taxonomyPromises = { categories: null, tags: null };
  var navGroupDefaults = new WeakMap();

  /* ---------- 基础工具 ---------- */

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }

  function append(parent) {
    for (var i = 1; i < arguments.length; i += 1) {
      var child = arguments[i];
      if (child !== null && child !== undefined) parent.append(child);
    }
    return parent;
  }

  function icon(name, className, size) {
    var svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
    svg.setAttribute('viewBox', '0 0 24 24');
    svg.setAttribute('width', String(size || 18));
    svg.setAttribute('height', String(size || 18));
    svg.setAttribute('aria-hidden', 'true');
    svg.setAttribute('focusable', 'false');
    svg.setAttribute('fill', 'none');
    if (className) svg.setAttribute('class', className);
    var paths = ICON_PATHS[name] || [];
    paths.forEach(function (d) {
      var path = document.createElementNS('http://www.w3.org/2000/svg', 'path');
      path.setAttribute('d', d);
      path.setAttribute('stroke', 'currentColor');
      path.setAttribute('stroke-width', '1.6');
      path.setAttribute('stroke-linecap', 'round');
      path.setAttribute('stroke-linejoin', 'round');
      svg.append(path);
    });
    return svg;
  }

  function runeLength(value) {
    return Array.from(String(value || '')).length;
  }

  function truncateChars(value, max) {
    var chars = Array.from(String(value || ''));
    if (chars.length <= max) return chars.join('');
    return chars.slice(0, max).join('') + '…';
  }

  function initialOf(value) {
    var chars = Array.from(String(value || '').trim());
    if (!chars.length) return '·';
    var first = chars[0];
    if (/^[a-z]$/i.test(first)) return first.toUpperCase();
    return first;
  }

  function readCachedSite() {
    try {
      var cached = JSON.parse(localStorage.getItem(SITE_CACHE_KEY) || 'null');
      if (!cached || typeof cached !== 'object') return {};
      return {
        title: String(cached.title || ''),
        description: String(cached.description || '')
      };
    } catch (err) {
      return {};
    }
  }

  var cachedSite = readCachedSite();

  function writeCachedSite(title, description) {
    try {
      localStorage.setItem(SITE_CACHE_KEY, JSON.stringify({
        title: String(title || ''),
        description: String(description || '')
      }));
    } catch (err) { /* storage can be unavailable */ }
  }

  function accentColor() {
    var value = '';
    try {
      value = getComputedStyle(document.documentElement).getPropertyValue('--accent').trim();
    } catch (err) { /* computed styles can be unavailable */ }
    return /^#[0-9a-f]{3,8}$/i.test(value) ? value : '#b0492d';
  }

  // Paint cached or configured branding synchronously so the first frame never
  // shows a stale product name while the site API request is in flight.
  function primeBranding() {
    var title = String((state.site && state.site.site && state.site.site.title) || cfg.siteName || cachedSite.title || '').trim();
    var description = String((state.site && state.site.site && state.site.site.description) || cfg.description || cachedSite.description || '').trim();
    if (title) {
      setText('brand-name', title);
      setText('footer-name', title);
      var mark = document.getElementById('brand-mark');
      var footerMark = document.querySelector('.footer-mark');
      if (mark) mark.textContent = initialOf(title);
      if (footerMark) footerMark.textContent = initialOf(title);
      var bootMark = document.querySelector('.boot-mark');
      if (bootMark) bootMark.textContent = initialOf(title);
      var bootText = document.querySelector('.boot-screen p');
      if (bootText) bootText.textContent = '正在加载 ' + title + '…';
    }
    if (description) {
      setText('brand-tagline', description);
      setText('footer-desc', description);
    }
  }

  function toneFor(value) {
    var hash = 0;
    var text = String(value || '');
    for (var i = 0; i < text.length; i += 1) {
      hash = ((hash << 5) - hash + text.charCodeAt(i)) | 0;
    }
    return Math.abs(hash) % 6;
  }

  function setText(id, value) {
    var node = document.getElementById(id);
    if (node) node.textContent = value === undefined || value === null ? '' : String(value);
    return node;
  }

  function setHidden(node, hidden) {
    if (!node) return;
    if (hidden) node.setAttribute('hidden', '');
    else node.removeAttribute('hidden');
  }

  function me() {
    return state.site && state.site.site ? state.site.site : {};
  }

  function siteTitle() {
    var site = me();
    return site.title || cfg.siteName || cachedSite.title || DEFAULT_SITE_TITLE;
  }

  function siteDescription() {
    var site = me();
    return site.description || cfg.description || cachedSite.description || DEFAULT_SITE_DESCRIPTION;
  }

  function siteTimezone() {
    return me().timezone || '';
  }

  /* ---------- 日期与数字 ---------- */

  function toDate(timestamp) {
    if (timestamp === null || timestamp === undefined || timestamp === '') return null;
    if (timestamp instanceof Date) return isNaN(timestamp.getTime()) ? null : timestamp;
    var number;
    if (typeof timestamp === 'number') {
      number = timestamp > 1000000000000 ? timestamp : timestamp * 1000;
    } else {
      number = Number(timestamp);
      if (!isFinite(number)) return null;
      if (number < 1000000000000) number *= 1000;
    }
    var date = new Date(number);
    return isNaN(date.getTime()) ? null : date;
  }

  function interfaceLocale() {
    var lang = (window.MoteI18n && window.MoteI18n.language) || document.documentElement.lang || '';
    return String(lang).toLowerCase().indexOf('en') === 0 ? 'en-US' : 'zh-CN';
  }

  function interfaceText(zh, en) {
    return interfaceLocale() === 'en-US' ? en : zh;
  }

  function formatWithOptions(timestamp, options) {
    var date = toDate(timestamp);
    if (!date) return '';
    var opts = {};
    Object.keys(options || {}).forEach(function (key) { opts[key] = options[key]; });
    var tz = siteTimezone();
    if (tz) opts.timeZone = tz;
    var locale = interfaceLocale();
    try {
      return new Intl.DateTimeFormat(locale, opts).format(date);
    } catch (err) {
      delete opts.timeZone;
      try {
        return new Intl.DateTimeFormat(locale, opts).format(date);
      } catch (err2) {
        return date.toLocaleString();
      }
    }
  }

  function formatDate(timestamp) {
    return formatWithOptions(timestamp, {
      year: 'numeric',
      month: 'long',
      day: 'numeric'
    });
  }

  function formatDateTime(timestamp) {
    return formatWithOptions(timestamp, {
      year: 'numeric',
      month: 'long',
      day: 'numeric',
      hour: '2-digit',
      minute: '2-digit',
      hour12: false
    });
  }

  function formatClock(timestamp) {
    return formatWithOptions(timestamp, {
      hour: '2-digit',
      minute: '2-digit',
      hour12: false
    });
  }

  function formatMonthDay(timestamp) {
    return formatWithOptions(timestamp, { month: 'long', day: 'numeric' });
  }

  function formatYear(timestamp) {
    return formatWithOptions(timestamp, { year: 'numeric' });
  }

  function formatNumericDate(timestamp) {
    var date = toDate(timestamp);
    if (!date) return '';
    var opts = { year: 'numeric', month: '2-digit', day: '2-digit' };
    var tz = siteTimezone();
    if (tz) opts.timeZone = tz;
    try {
      var parts = new Intl.DateTimeFormat(interfaceLocale(), opts).formatToParts(date);
      var values = {};
      parts.forEach(function (part) {
        if (part.type !== 'literal') values[part.type] = part.value;
      });
      return [values.year, values.month, values.day].filter(Boolean).join('.');
    } catch (err) {
      return formatDate(timestamp);
    }
  }

  function isoDate(timestamp) {
    var date = toDate(timestamp);
    return date ? date.toISOString() : '';
  }

  function formatNumber(value) {
    var number = Number(value || 0);
    try {
      return new Intl.NumberFormat(interfaceLocale()).format(number);
    } catch (err) {
      return String(number);
    }
  }

  /* ---------- URL / 图片 ---------- */

  function sanitizeHttpUrl(raw) {
    var value = String(raw || '').trim();
    if (!value) return '';
    if (/^(?:javascript|data|vbscript|file):/i.test(value)) return '';
    try {
      var parsed = new URL(value, location.href);
      if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') return '';
      return value;
    } catch (err) {
      return '';
    }
  }

  function assetUrl(raw) {
    var value = String(raw || '').trim();
    if (!value) return '';
    if (/^data:image\//i.test(value)) return value;
    if (/^(?:javascript|data|vbscript|file):/i.test(value)) return '';
    if (/^\/\//.test(value)) return location.protocol + value;
    if (/^https?:\/\//i.test(value)) return value;
    if (value.charAt(0) === '/') return value;
    return value;
  }

  function isExternalUrl(raw) {
    if (!raw) return false;
    try {
      return new URL(raw, location.href).origin !== location.origin;
    } catch (err) {
      return false;
    }
  }

  function hostOf(raw) {
    try {
      return new URL(raw, location.href).hostname.replace(/^www\./, '');
    } catch (err) {
      return '';
    }
  }

  function attachImageFallback(img, onFail) {
    img.setAttribute('loading', 'lazy');
    img.setAttribute('decoding', 'async');
    img.addEventListener('error', function () {
      onFail();
    }, { once: true });
  }

  function makeTime(timestamp, className) {
    var time = document.createElement('time');
    if (className) time.className = className;
    var iso = isoDate(timestamp);
    if (iso) time.setAttribute('datetime', iso);
    time.textContent = formatDate(timestamp);
    return time;
  }

  function plainText(html, max) {
    var wrap = document.createElement('div');
    wrap.innerHTML = String(html || '');
    var text = (wrap.textContent || '').replace(/\s+/g, ' ').trim();
    return max ? truncateChars(text, max) : text;
  }

  /* ---------- API ---------- */

  function ApiError(message, code, status) {
    this.name = 'ApiError';
    this.message = message;
    this.code = code || '';
    this.status = status || 0;
    if (Error.captureStackTrace) Error.captureStackTrace(this, ApiError);
  }
  ApiError.prototype = Object.create(Error.prototype);
  ApiError.prototype.constructor = ApiError;

  function hasChinese(value) {
    return /[\u3400-\u9fff]/.test(String(value || ''));
  }

  function statusMessage(status) {
    switch (status) {
      case 400: return '请求有误，请检查后重试。';
      case 401: return '需要登录后才能继续。';
      case 403: return '没有权限执行此操作。';
      case 404: return '内容不存在或已被删除。';
      case 409: return '操作发生冲突，请刷新后重试。';
      case 429: return '操作太频繁，请稍后再试。';
      case 500:
      case 502:
      case 503:
      case 504:
        return '服务器暂时不可用，请稍后重试。';
      default:
        return status ? '加载失败（HTTP ' + status + '），请稍后重试。' : '加载失败，请稍后重试。';
    }
  }

  /* ---------- 离线数据缓存 ---------- */

  var API_CACHE_PREFIX = 'mote.api.v2.';
  var API_CACHE_MAX = 80;
  var API_CACHE_MAX_AGE = 7 * 24 * 60 * 60 * 1000;
  var API_TIMEOUT = 8000;
  var API_WRITE_TIMEOUT = 12000;
  var OFFLINE_RETRY_MS = 15000;
  var apiMemoryCache = {};
  var offlineNotice = null;
  var offlineNoticeText = null;
  var offlineNoticeData = null;
  var offlineUntil = 0;
  var offlineRetryTimer = 0;
  var offlineRetryController = null;
  var offlineRetryNeeded = false;
  var warmStarted = false;

  function apiCacheKey(path) {
    return API_CACHE_PREFIX + API + '|' + path;
  }

  function cacheEntryFresh(entry) {
    var at = Number(entry && entry.at);
    return isFinite(at) && at > 0 && Date.now() - at <= API_CACHE_MAX_AGE;
  }

  function readApiCache(path) {
    var key = apiCacheKey(path);
    if (apiMemoryCache[key]) {
      if (cacheEntryFresh(apiMemoryCache[key])) return apiMemoryCache[key];
      delete apiMemoryCache[key];
    }
    try {
      var raw = localStorage.getItem(key);
      if (!raw) return null;
      var entry = JSON.parse(raw);
      if (!entry || !entry.payload || entry.payload.ok !== true) return null;
      if (!cacheEntryFresh(entry)) {
        localStorage.removeItem(key);
        return null;
      }
      apiMemoryCache[key] = entry;
      return entry;
    } catch (err) {
      return null;
    }
  }

  function pruneApiCache() {
    try {
      var keys = [];
      for (var i = 0; i < localStorage.length; i += 1) {
        var key = localStorage.key(i);
        if (key && key.indexOf(API_CACHE_PREFIX) === 0) keys.push(key);
      }
      if (keys.length <= API_CACHE_MAX) return;
      keys.sort(function (a, b) {
        var ea = 0;
        var eb = 0;
        try { ea = JSON.parse(localStorage.getItem(a) || '{}').at || 0; } catch (errA) { ea = 0; }
        try { eb = JSON.parse(localStorage.getItem(b) || '{}').at || 0; } catch (errB) { eb = 0; }
        return ea - eb;
      });
      for (var j = 0; j < keys.length - API_CACHE_MAX; j += 1) localStorage.removeItem(keys[j]);
    } catch (err) { /* 忽略存储异常 */ }
  }

  function writeApiCache(path, payload) {
    var entry = { at: Date.now(), payload: payload };
    var key = apiCacheKey(path);
    apiMemoryCache[key] = entry;
    try {
      localStorage.setItem(key, JSON.stringify(entry));
      pruneApiCache();
    } catch (err) {
      try {
        pruneApiCache();
        localStorage.setItem(key, JSON.stringify(entry));
      } catch (err2) { /* 容量不足时保留内存缓存 */ }
    }
  }

  function configuredApiTimeout() {
    var value = Number(cfg.apiTimeout);
    if (!isFinite(value) || value < 500) return API_TIMEOUT;
    return Math.min(value, 30000);
  }

  function fallbackPayload(path) {
    var cached = readApiCache(path);
    if (cached) {
      showOfflineNotice(cached.at, 'cache');
      return Promise.resolve(cached.payload);
    }
    return Promise.resolve(null);
  }

  function markOffline() {
    offlineUntil = Date.now() + OFFLINE_RETRY_MS;
  }

  function stopOfflineRetry() {
    if (offlineRetryTimer) {
      window.clearTimeout(offlineRetryTimer);
      offlineRetryTimer = 0;
    }
    if (offlineRetryController) {
      var controller = offlineRetryController;
      offlineRetryController = null;
      controller.abort();
    }
  }

  function clearOffline() {
    offlineUntil = 0;
    offlineRetryNeeded = false;
    stopOfflineRetry();
  }

  function scheduleOfflineRetry() {
    offlineRetryNeeded = true;
    if (offlineRetryTimer) window.clearTimeout(offlineRetryTimer);
    offlineRetryTimer = window.setTimeout(probeOfflineRecovery, OFFLINE_RETRY_MS);
  }

  function probeOfflineRecovery() {
    offlineRetryTimer = 0;
    if (!offlineRetryNeeded) return;
    if (document.hidden) {
      scheduleOfflineRetry();
      return;
    }
    if (offlineRetryController) return;
    var controller = new AbortController();
    offlineRetryController = controller;
    var timer = window.setTimeout(function () {
      controller.abort();
    }, Math.min(configuredApiTimeout(), 5000));
    fetch(API + '/site', {
      method: 'GET',
      credentials: 'omit',
      cache: 'no-store',
      signal: controller.signal
    }).then(function (response) {
      return response.ok;
    }).catch(function () {
      return false;
    }).then(function (ok) {
      window.clearTimeout(timer);
      if (offlineRetryController !== controller) return;
      offlineRetryController = null;
      if (ok) {
        retryOffline();
      } else {
        scheduleOfflineRetry();
      }
    });
  }

  function showOfflineNotice(cachedAt, source) {
    if (!offlineNotice) {
      offlineNotice = document.createElement('div');
      offlineNotice.id = 'offline-notice';
      offlineNotice.className = 'offline-notice';
      offlineNotice.setAttribute('role', 'status');
      offlineNotice.setAttribute('aria-live', 'polite');
      offlineNoticeText = document.createElement('span');
      offlineNoticeText.className = 'offline-notice-text';
      var retry = document.createElement('button');
      retry.type = 'button';
      retry.className = 'offline-notice-retry';
      retry.textContent = '重试';
      retry.addEventListener('click', retryOffline);
      offlineNotice.append(offlineNoticeText, retry);
      document.body.append(offlineNotice);
    }
    offlineNoticeData = { cachedAt: cachedAt, source: source };
    paintOfflineNotice();
    offlineNotice.hidden = false;
    scheduleOfflineRetry();
  }

  function paintOfflineNotice() {
    if (!offlineNoticeText || !offlineNoticeData) return;
    var when = offlineNoticeData.cachedAt ? formatDateTime(offlineNoticeData.cachedAt) : '';
    var label = interfaceText('本地缓存', 'local cache');
    offlineNoticeText.textContent = when
      ? interfaceText(
        '当前离线，显示 ' + when + ' 的' + label,
        'You are offline. Showing cached content from ' + when + '.'
      )
      : interfaceText(
        '当前离线，显示' + label + '内容',
        'You are offline. Showing cached content.'
      );
  }

  var observedInterfaceLocale = interfaceLocale();
  new MutationObserver(function () {
    var next = interfaceLocale();
    if (next === observedInterfaceLocale) return;
    observedInterfaceLocale = next;
    if (offlineNotice && !offlineNotice.hidden) paintOfflineNotice();
  }).observe(document.documentElement, { attributes: true, attributeFilter: ['lang'] });

  function hideOfflineNotice() {
    if (offlineNotice) offlineNotice.hidden = true;
  }

  function retryOffline() {
    clearOffline();
    hideOfflineNotice();
    window.location.reload();
  }

  function apiErrorMessage(response, payload) {
    var error = payload && payload.error ? payload.error : null;
    var message = error && error.message ? String(error.message) : '';
    if (!hasChinese(message)) message = statusMessage(response.status);
    return new ApiError(message, error && error.code ? error.code : 'http_' + response.status, response.status);
  }

  function apiFetch(path, options) {
    var opts = options || {};
    var method = opts.method || 'GET';
    var cacheable = method === 'GET' && opts.cache !== 'no-store' && path.indexOf('/probe') !== 0;

    if (cacheable && Date.now() < offlineUntil) {
      return fallbackPayload(path).then(function (payload) {
        if (payload) return payload;
        throw new ApiError('网络连接失败，请检查网络后重试。', 'network', 0);
      });
    }

    var controller = new AbortController();
    var timeout = Number(opts.timeout) > 0
      ? Number(opts.timeout)
      : (method === 'GET' ? configuredApiTimeout() : API_WRITE_TIMEOUT);
    var timer = window.setTimeout(function () { controller.abort(); }, timeout);
    var onAbort = function () { controller.abort(); };
    if (opts.signal) {
      if (opts.signal.aborted) controller.abort();
      else opts.signal.addEventListener('abort', onAbort, { once: true });
    }
    var request = {
      method: method,
      credentials: 'same-origin',
      cache: opts.cache,
      signal: controller.signal,
      headers: {}
    };
    if (opts.body !== undefined && opts.body !== null) {
      request.headers['Content-Type'] = 'application/json';
      request.body = JSON.stringify(opts.body);
    }

    return fetch(API + path, request).then(function (response) {
      return response.text().then(function (text) {
        var payload = null;
        if (text) {
          try {
            payload = JSON.parse(text);
          } catch (err) {
            payload = null;
          }
        }
        if (!response.ok || !payload || payload.ok !== true) {
          throw apiErrorMessage(response, payload);
        }
        if (cacheable) writeApiCache(path, payload);
        clearOffline();
        hideOfflineNotice();
        return payload;
      });
    }).catch(function (err) {
      if (err && err.name === 'AbortError') {
        if (opts.signal && opts.signal.aborted) throw err;
        if (cacheable) {
          markOffline();
          return fallbackPayload(path).then(function (payload) {
            if (payload) return payload;
            throw new ApiError('请求超时，请稍后重试。', 'timeout', 0);
          });
        }
        throw new ApiError('请求超时，请稍后重试。', 'timeout', 0);
      }
      var fallbackable = cacheable && (
        !(err instanceof ApiError) ||
        err.status === 0 || err.status >= 500 || err.status === 408 ||
        err.status === 425 || err.status === 429
      );
      if (fallbackable) {
        markOffline();
        return fallbackPayload(path).then(function (payload) {
          if (payload) return payload;
          if (err instanceof ApiError) throw err;
          throw new ApiError('网络连接失败，请检查网络后重试。', 'network', 0);
        });
      }
      if (err instanceof ApiError) throw err;
      throw new ApiError('网络连接失败，请检查网络后重试。', 'network', 0);
    }).finally(function () {
      window.clearTimeout(timer);
      if (opts.signal) opts.signal.removeEventListener('abort', onAbort);
    });
  }

  function warmOfflineCache() {
    if (warmStarted || !navigator.onLine || Date.now() < offlineUntil) return;
    warmStarted = true;
    var run = window.requestIdleCallback || function (callback) { return window.setTimeout(callback, 1200); };
    run(function () {
      (async function () {
        try {
          var list = await apiFetch('/posts?page=1&limit=50');
          await apiFetch('/moments');
          await apiFetch('/nav');
          await apiFetch('/archive');
          await apiFetch('/categories');
          await apiFetch('/tags');
          var posts = Array.isArray(list.data) ? list.data : [];
          var max = Math.min(posts.length, 20);
          for (var i = 0; i < max; i += 1) {
            var slug = posts[i] && posts[i].slug;
            if (!slug) continue;
            try {
              await apiFetch('/posts/' + encodeURIComponent(slug));
            } catch (err) { /* 单篇失败不影响其余缓存 */ }
          }
        } catch (err) { /* 预热失败时静默处理 */ }
      })();
    }, { timeout: 4000 });
  }

  function friendlyError(err) {
    if (!err) return statusMessage(0);
    if (err.name === 'AbortError') return '请求已取消。';
    if (err instanceof ApiError) {
      if (hasChinese(err.message)) return err.message;
      return statusMessage(err.status);
    }
    return '加载失败，请稍后重试。';
  }

  function settle(promise) {
    return promise.then(function (value) {
      return { ok: true, value: value };
    }).catch(function (error) {
      return { ok: false, error: error };
    });
  }

  /* ---------- 主题 ---------- */

  var THEME_MODES = ['auto', 'light', 'dark'];
  var THEME_MODE_LABELS = {
    auto: '自动（跟随系统）',
    light: '白天',
    dark: '黑夜'
  };

  function storedThemeMode() {
    try {
      var value = localStorage.getItem(THEME_KEY);
      if (value === 'light' || value === 'dark' || value === 'auto') return value;
    } catch (err) { /* 忽略存储不可用 */ }
    return 'auto';
  }

  function effectiveTheme() {
    var attribute = document.documentElement.getAttribute('data-theme');
    if (attribute === 'light' || attribute === 'dark') return attribute;
    return window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
  }

  function syncThemeColor() {
    if (metaThemeColorEl) {
      var background = getComputedStyle(document.documentElement).getPropertyValue('--bg').trim();
      if (background) metaThemeColorEl.setAttribute('content', background);
    }
    var mode = document.documentElement.getAttribute('data-theme-mode') || 'auto';
    var label = '主题模式：' + (THEME_MODE_LABELS[mode] || THEME_MODE_LABELS.auto);
    if (themeToggle) {
      themeToggle.setAttribute('aria-label', label);
      themeToggle.setAttribute('title', label);
    }
    themeOptions.forEach(function (option) {
      option.setAttribute('aria-checked', option.getAttribute('data-theme-mode') === mode ? 'true' : 'false');
    });
  }

  function applyThemeMode(mode, persist) {
    var next = THEME_MODES.indexOf(mode) >= 0 ? mode : 'auto';
    var root = document.documentElement;
    root.setAttribute('data-theme-mode', next);
    if (next === 'auto') root.removeAttribute('data-theme');
    else root.setAttribute('data-theme', next);
    if (persist) {
      try {
        localStorage.setItem(THEME_KEY, next);
      } catch (err) { /* 忽略存储不可用 */ }
    }
    syncThemeColor();
  }

  function themeMenuOpen() {
    return Boolean(themeMenu && !themeMenu.hidden);
  }

  function openThemeMenu() {
    if (!themeMenu || !themeToggle) return;
    themeMenu.hidden = false;
    themeToggle.setAttribute('aria-expanded', 'true');
    var mode = document.documentElement.getAttribute('data-theme-mode') || 'auto';
    var active = themeOptions.filter(function (option) {
      return option.getAttribute('data-theme-mode') === mode;
    })[0] || themeOptions[0];
    if (active) active.focus();
  }

  function closeThemeMenu(restoreFocus) {
    if (!themeMenu || !themeToggle || themeMenu.hidden) return;
    themeMenu.hidden = true;
    themeToggle.setAttribute('aria-expanded', 'false');
    if (restoreFocus) themeToggle.focus();
  }

  function setupTheme() {
    if (!themeToggle) return;
    applyThemeMode(storedThemeMode(), false);

    themeToggle.addEventListener('click', function () {
      if (themeMenuOpen()) closeThemeMenu(false);
      else openThemeMenu();
    });

    themeToggle.addEventListener('keydown', function (event) {
      if (event.key !== 'ArrowDown' && event.key !== 'ArrowUp') return;
      event.preventDefault();
      if (!themeMenuOpen()) openThemeMenu();
    });

    themeOptions.forEach(function (option) {
      option.addEventListener('click', function () {
        applyThemeMode(option.getAttribute('data-theme-mode'), true);
        closeThemeMenu(true);
      });
    });

    if (themeMenu) {
      themeMenu.addEventListener('keydown', function (event) {
        if (event.key === 'Escape') {
          event.preventDefault();
          closeThemeMenu(true);
          return;
        }
        if (event.key !== 'ArrowDown' && event.key !== 'ArrowUp' && event.key !== 'Home' && event.key !== 'End') return;
        if (!themeOptions.length) return;
        event.preventDefault();
        var current = themeOptions.indexOf(document.activeElement);
        var next;
        if (event.key === 'Home') next = 0;
        else if (event.key === 'End') next = themeOptions.length - 1;
        else {
          var step = event.key === 'ArrowDown' ? 1 : -1;
          next = current < 0 ? 0 : (current + step + themeOptions.length) % themeOptions.length;
        }
        themeOptions[next].focus();
      });
    }

    if (themeControl) {
      themeControl.addEventListener('focusout', function (event) {
        if (!themeMenuOpen()) return;
        if (event.relatedTarget && themeControl.contains(event.relatedTarget)) return;
        closeThemeMenu(false);
      });
    }

    document.addEventListener('pointerdown', function (event) {
      if (!themeMenuOpen()) return;
      if (themeControl && themeControl.contains(event.target)) return;
      closeThemeMenu(false);
    });

    if (window.matchMedia) {
      var media = window.matchMedia('(prefers-color-scheme: dark)');
      var onChange = function () {
        if ((document.documentElement.getAttribute('data-theme-mode') || 'auto') === 'auto') syncThemeColor();
      };
      if (media.addEventListener) media.addEventListener('change', onChange);
      else if (media.addListener) media.addListener(onChange);
    }
  }

  /* ---------- 顶栏 ---------- */

  function closeMenu() {
    if (!headerEl || !menuToggle) return;
    headerEl.classList.remove('nav-open');
    menuToggle.setAttribute('aria-expanded', 'false');
    menuToggle.setAttribute('aria-label', '打开菜单');
  }

  function setupMenu() {
    setupNavDropdowns();
    if (!menuToggle) return;
    menuToggle.addEventListener('click', function () {
      var open = !headerEl.classList.contains('nav-open');
      headerEl.classList.toggle('nav-open', open);
      menuToggle.setAttribute('aria-expanded', open ? 'true' : 'false');
      menuToggle.setAttribute('aria-label', open ? '关闭菜单' : '打开菜单');
    });
    document.addEventListener('keydown', function (event) {
      if (event.key !== 'Escape') return;
      if (headerEl.classList.contains('nav-open')) {
        closeMenu();
        menuToggle.focus();
      }
    });
    document.addEventListener('click', function (event) {
      if (!headerEl.classList.contains('nav-open')) return;
      if (headerEl.contains(event.target)) return;
      closeMenu();
    });
    if (window.matchMedia) {
      var wide = window.matchMedia('(min-width: 861px)');
      var onChange = function (event) {
        if (event.matches) closeMenu();
      };
      if (wide.addEventListener) wide.addEventListener('change', onChange);
      else if (wide.addListener) wide.addListener(onChange);
    }
  }

  function setupNavDropdowns() {
    if (!primaryNav) return;
    var dropdowns = primaryNav.querySelectorAll('[data-nav-dropdown]');

    function setOpen(drop, open) {
      var toggle = drop.querySelector('.nav-dropdown-toggle');
      var panel = drop.querySelector('.nav-dropdown-menu');
      if (toggle) toggle.setAttribute('aria-expanded', open ? 'true' : 'false');
      if (panel) panel.hidden = !open;
    }

    function closeAll(except) {
      Array.prototype.forEach.call(primaryNav.querySelectorAll('[data-nav-dropdown]'), function (drop) {
        if (drop === except) return;
        setOpen(drop, false);
      });
    }

    Array.prototype.forEach.call(dropdowns, function (drop) {
      if (drop.getAttribute('data-nav-ready') === '1') return;
      drop.setAttribute('data-nav-ready', '1');
      var toggle = drop.querySelector('.nav-dropdown-toggle');
      var panel = drop.querySelector('.nav-dropdown-menu');
      if (!toggle || !panel) return;
      toggle.addEventListener('click', function (event) {
        event.stopPropagation();
        var open = toggle.getAttribute('aria-expanded') !== 'true';
        closeAll(drop);
        setOpen(drop, open);
      });
      drop.addEventListener('focusout', function (event) {
        if (event.relatedTarget && drop.contains(event.relatedTarget)) return;
        setOpen(drop, false);
      });
      if (window.matchMedia && window.matchMedia('(hover: hover) and (pointer: fine)').matches) {
        drop.addEventListener('mouseenter', function () {
          closeAll(drop);
          setOpen(drop, true);
        });
        drop.addEventListener('mouseleave', function () {
          if (drop.contains(document.activeElement)) return;
          setOpen(drop, false);
        });
      }
    });

    if (primaryNav.getAttribute('data-nav-dropdown-bound') !== '1') {
      primaryNav.setAttribute('data-nav-dropdown-bound', '1');
      document.addEventListener('click', function (event) {
        if (primaryNav.contains(event.target)) return;
        closeAll(null);
      });
      document.addEventListener('keydown', function (event) {
        if (event.key !== 'Escape') return;
        closeAll(null);
      });
    }
  }

  function menuItemElement(item) {
    if (!item || !item.name || !item.url) return null;
    var link = document.createElement('a');
    link.href = item.url;
    link.textContent = item.name;
    if (item.type === 'system' && item.key) link.setAttribute('data-nav', item.key);
    if (item.target === '_blank') {
      link.target = '_blank';
      link.rel = 'noopener noreferrer';
    }
    return link;
  }

  function applyMenu(menu) {
    if (!primaryNav || !menu || !Array.isArray(menu.items)) return;
    if (primaryNav.getAttribute('data-menu-rendered') !== '1') {
      var fragment = document.createDocumentFragment();
      menu.items.forEach(function (item) {
        if (!item || item.hidden) return;
        var link = menuItemElement(item);
        if (!link) return;
        if (!Array.isArray(item.children) || !item.children.length) {
          fragment.appendChild(link);
          return;
        }
        var drop = document.createElement('div');
        drop.className = 'nav-dropdown';
        drop.setAttribute('data-nav-dropdown', '');
        link.classList.add('nav-dropdown-link');
        var toggle = document.createElement('button');
        toggle.type = 'button';
        toggle.className = 'nav-dropdown-toggle';
        toggle.setAttribute('aria-expanded', 'false');
        toggle.setAttribute('aria-haspopup', 'true');
        toggle.setAttribute('aria-label', '展开「' + item.name + '」子菜单');
        var chevron = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
        chevron.setAttribute('class', 'nav-dropdown-chevron');
        chevron.setAttribute('viewBox', '0 0 24 24');
        chevron.setAttribute('width', '14');
        chevron.setAttribute('height', '14');
        chevron.setAttribute('aria-hidden', 'true');
        chevron.setAttribute('focusable', 'false');
        var path = document.createElementNS('http://www.w3.org/2000/svg', 'path');
        path.setAttribute('d', 'm6 9 6 6 6-6');
        path.setAttribute('fill', 'none');
        path.setAttribute('stroke', 'currentColor');
        path.setAttribute('stroke-width', '1.8');
        path.setAttribute('stroke-linecap', 'round');
        path.setAttribute('stroke-linejoin', 'round');
        chevron.appendChild(path);
        toggle.appendChild(chevron);
        var panel = document.createElement('div');
        panel.className = 'nav-dropdown-menu';
        panel.hidden = true;
        item.children.forEach(function (child) {
          if (!child || child.hidden) return;
          var childLink = menuItemElement(child);
          if (childLink) {
            childLink.setAttribute('data-menu-child', '1');
            panel.appendChild(childLink);
          }
        });
        if (panel.childNodes.length) {
          drop.appendChild(link);
          drop.appendChild(toggle);
          drop.appendChild(panel);
          fragment.appendChild(drop);
        } else {
          fragment.appendChild(link);
        }
      });
      primaryNav.replaceChildren(fragment);
      primaryNav.setAttribute('data-menu-rendered', '1');
    }
    setupNavDropdowns();

    // The menu may arrive after the first render; re-apply the current route
    // so the freshly replaced links keep their active state.
    var route = state.route || parseRoute(location.pathname, location.search);
    setActiveNav(activeNavFor(route.name));
  }

  function navLinkPath(link) {
    try {
      var url = new URL(link.getAttribute('href'), location.origin);
      if (url.origin !== location.origin) return '';
      return url.pathname.replace(/\/+$/, '') || '/';
    } catch (err) {
      return '';
    }
  }

  function setActiveNav(name) {
    if (!primaryNav) return;
    var current = location.pathname.replace(/\/+$/, '') || '/';
    var links = primaryNav.querySelectorAll('a[data-nav], a[href]');
    var exact = false;
    Array.prototype.forEach.call(links, function (link) {
      if (navLinkPath(link) === current) {
        link.setAttribute('aria-current', 'page');
        exact = true;
      } else {
        link.removeAttribute('aria-current');
      }
    });
    if (!exact) {
      Array.prototype.forEach.call(primaryNav.querySelectorAll('a[data-nav]'), function (link) {
        if (link.getAttribute('data-nav') === name) link.setAttribute('aria-current', 'page');
      });
    }
    Array.prototype.forEach.call(primaryNav.querySelectorAll('[data-nav-dropdown]'), function (drop) {
      drop.classList.toggle('is-active', !!drop.querySelector('a[aria-current="page"]'));
    });
  }

  function activeNavFor(routeName) {
    if (routeName === 'post' || routeName === 'category' || routeName === 'tag' || routeName === 'page') return 'home';
    if (routeName === 'moments' || routeName === 'links' || routeName === 'detection' || routeName === 'nav' || routeName === 'archive' || routeName === 'search') return routeName;
    return 'home';
  }

  /* ---------- 站点信息 ---------- */

  function rssHref() {
    return '/feed.xml';
  }

  function applySite(data) {
    var site = data && data.site ? data.site : {};
    var title = site.title || cfg.siteName || DEFAULT_SITE_TITLE;
    var description = site.description || cfg.description || DEFAULT_SITE_DESCRIPTION;

    setText('brand-name', title);
    setText('brand-tagline', description);
    setText('footer-name', title);
    setText('footer-desc', description);

    writeCachedSite(title, description);
    var mark = document.getElementById('brand-mark');
    var footerMark = document.querySelector('.footer-mark');
    if (mark) mark.textContent = initialOf(title);
    if (footerMark) footerMark.textContent = initialOf(title);

    var logoWrap = document.getElementById('brand-logo');
    var logoImg = document.getElementById('brand-logo-img');
    var logo = assetUrl(site.logo);
    if (logo && logoWrap && logoImg && mark) {
      logoImg.alt = title;
      logoImg.loading = 'eager';
      logoImg.decoding = 'async';
      logoImg.onerror = function () {
        setHidden(logoWrap, true);
        setHidden(mark, false);
      };
      logoImg.src = logo;
      setHidden(logoWrap, false);
      setHidden(mark, true);
    } else if (mark) {
      setHidden(logoWrap, true);
      setHidden(mark, false);
    }

    var footerLogoWrap = document.getElementById('footer-logo');
    var footerLogoImg = document.getElementById('footer-logo-img');
    if (logo && footerLogoWrap && footerLogoImg && footerMark) {
      footerLogoImg.alt = '';
      footerLogoImg.decoding = 'async';
      footerLogoImg.onerror = function () {
        setHidden(footerLogoWrap, true);
        setHidden(footerMark, false);
      };
      footerLogoImg.src = logo;
      setHidden(footerLogoWrap, false);
      setHidden(footerMark, true);
    } else {
      if (footerLogoWrap) setHidden(footerLogoWrap, true);
      if (footerMark) setHidden(footerMark, false);
    }

    var footerCustom = document.getElementById('footer-custom');
    if (footerCustom) {
      footerCustom.textContent = site.footer || '';
      setHidden(footerCustom, !site.footer);
    }

    var icpWrap = document.getElementById('footer-icp-wrap');
    var icpLink = document.getElementById('footer-icp');
    if (site.icp) {
      if (icpLink) icpLink.textContent = site.icp;
      setHidden(icpWrap, false);
    } else {
      setHidden(icpWrap, true);
    }

    var copyright = document.getElementById('footer-copyright');
    if (copyright) {
      var year = new Date().getFullYear();
      copyright.textContent = site.copyright || ('© ' + year + ' ' + title);
    }

    var rss = document.getElementById('footer-rss');
    if (rss) rss.setAttribute('href', rssHref());

    var newsletter = document.getElementById('footer-newsletter');
    if (newsletter) setHidden(newsletter, !site.newsletter_form_enabled);

    var version = '';
    if (data && data.version) {
      version = data.version.display || data.version.version || '';
    }
    if (!version) version = cfg.version || '';
    var versionEl = document.getElementById('footer-version');
    if (versionEl) {
      versionEl.textContent = version ? ' · ' + (String(version).charAt(0) === 'v' ? version : 'v' + version) : '';
    }

    applyMenu(data && data.menu);

    var modules = (data && data.modules) || {};
    var detectionNav = primaryNav ? primaryNav.querySelector('a[data-nav="detection"]') : null;
    if (detectionNav) detectionNav.hidden = !detectionModules(site, modules).any;
    var linksNav = primaryNav ? primaryNav.querySelector('a[data-nav="links"]') : null;
    if (linksNav) linksNav.hidden = modules.links === false;

  }

  function loadSite() {
    if (sitePromise) return sitePromise;
    sitePromise = apiFetch('/site').then(function (payload) {
      state.site = payload.data || {};
      applySite(state.site);
      var language = (state.site.site && state.site.site.language) || document.documentElement.lang;
      if (window.MoteI18n) {
        return window.MoteI18n.setLanguage(language).then(function () {
          return state.site;
        });
      }
      return state.site;
    }).catch(function (err) {
      sitePromise = null;
      throw err;
    });
    return sitePromise;
  }

  /* ---------- 文档标题 / 描述 ---------- */

  function setPageMeta(title, description) {
    state.pageMeta = { title: title || '', description: description || '' };
    var base = siteTitle();
    var desc = truncateChars(description || siteDescription(), 180);
    document.title = title ? title + ' · ' + base : base;
    if (metaDescriptionEl) metaDescriptionEl.setAttribute('content', desc);
    syncDocumentSEO(title, desc);
  }

  // The server renders complete metadata for direct requests. Keep the same
  // tags in sync while the SPA navigates so a canonical URL never points at the
  // previously rendered page.
  function publicOrigin() {
    var site = (state.site && state.site.site) || {};
    var seo = site.seo || {};
    var base = String(seo.canonical_url || site.site_url || '').trim().replace(/\/+$/, '');
    return base || location.origin;
  }

  function ensureMetaTag(attr, name) {
    var selector = 'meta[' + attr + '="' + name + '"]';
    var tag = document.head.querySelector(selector);
    if (!tag) {
      tag = document.createElement('meta');
      tag.setAttribute(attr, name);
      document.head.appendChild(tag);
    }
    return tag;
  }

  function canonicalHref() {
    var route = state.route || { name: 'home' };
    if (route.name === 'notfound') return '';
    var path = location.pathname.replace(/\/+$/, '') || '/';
    var page = Number(route.page || 1);
    if (page > 1 && (route.name === 'home' || route.name === 'category' || route.name === 'tag')) {
      path += '?page=' + page;
    }
    return publicOrigin() + path;
  }

  function syncDocumentSEO(title, description) {
    var route = state.route || {};
    var site = (state.site && state.site.site) || {};
    var seo = site.seo || {};
    var canonical = canonicalHref();
    var noindex = Boolean(site.private) || seo.allow_indexing === false
      || route.name === 'notfound' || route.name === 'search' || route.name === 'detection';

    if (canonical) {
      var link = document.head.querySelector('link[rel="canonical"]');
      if (!link) {
        link = document.createElement('link');
        link.setAttribute('rel', 'canonical');
        document.head.appendChild(link);
      }
      link.setAttribute('href', canonical);
    } else {
      var staleLink = document.head.querySelector('link[rel="canonical"]');
      if (staleLink) staleLink.remove();
    }
    ensureMetaTag('property', 'og:type').setAttribute('content', route.name === 'post' ? 'article' : 'website');
    ensureMetaTag('property', 'og:title').setAttribute('content', document.title);
    ensureMetaTag('property', 'og:description').setAttribute('content', description);
    if (canonical) {
      ensureMetaTag('property', 'og:url').setAttribute('content', canonical);
    } else {
      var staleOG = document.head.querySelector('meta[property="og:url"]');
      if (staleOG) staleOG.remove();
    }
    ensureMetaTag('name', 'twitter:title').setAttribute('content', document.title);
    ensureMetaTag('name', 'twitter:description').setAttribute('content', description);
    ensureMetaTag('name', 'robots').setAttribute('content', noindex
      ? 'noindex,nofollow'
      : 'index,follow,max-image-preview:large,max-snippet:-1,max-video-preview:-1');
  }

  function refreshPageMeta() {
    if (!state.pageMeta) return;
    setPageMeta(state.pageMeta.title, state.pageMeta.description);
  }

  /* ---------- 路由 ---------- */

  function decodeSegment(value) {
    try {
      return decodeURIComponent(value);
    } catch (err) {
      return value;
    }
  }

  function positivePage(value) {
    var number = parseInt(value, 10);
    return Number.isFinite(number) && number > 0 ? number : 1;
  }

  function parseRoute(pathname, search) {
    var path = pathname || '/';
    if (path.length > 1) path = path.replace(/\/+$/, '');
    if (!path) path = '/';
    var params = new URLSearchParams(search || '');
    var match;

    if (path === '/') return { name: 'home', page: positivePage(params.get('page')), path: path };
    if (path === '/moments') return { name: 'moments', path: path };
    if (path === '/links') return { name: 'links', path: path };
    if (path === '/detection' || path === '/probe') return { name: 'detection', path: path };
    if (path === '/nav') return { name: 'nav', path: path };
    if (path === '/archive') return { name: 'archive', path: path };
    if (path === '/search') return { name: 'search', q: (params.get('q') || '').trim(), path: path };

    match = path.match(/^\/post\/([^/]+)$/);
    if (match) return { name: 'post', slug: decodeSegment(match[1]), path: path };

    match = path.match(/^\/page\/([^/]+)$/);
    if (match) return { name: 'page', slug: decodeSegment(match[1]), path: path };

    match = path.match(/^\/category\/([^/]+)$/);
    if (match) {
      return {
        name: 'category',
        slug: decodeSegment(match[1]),
        page: positivePage(params.get('page')),
        path: path
      };
    }

    match = path.match(/^\/tag\/([^/]+)$/);
    if (match) {
      return {
        name: 'tag',
        slug: decodeSegment(match[1]),
        page: positivePage(params.get('page')),
        path: path
      };
    }

    return { name: 'notfound', path: path };
  }

  function shouldHandleSpaPath(pathname) {
    var path = pathname || '/';
    if (/^\/(?:api|admin|setup|media|assets)(?:\/|$)/.test(path)) return false;
    if (/\/[^/]+\.[a-z0-9]{1,8}$/i.test(path)) return false;
    return true;
  }

  function navigateTo(url, options) {
    var target;
    try {
      target = new URL(url, location.href);
    } catch (err) {
      return;
    }
    if (target.origin !== location.origin) {
      location.href = target.href;
      return;
    }
    var next = target.pathname + target.search + target.hash;
    var current = location.pathname + location.search + location.hash;
    // Any in-app navigation to the home entry shows the article list. The
    // hero is reserved for a direct visit or a refresh of "/".
    var homeList = Boolean(options && options.homeList);
    var navState = homeList ? { moteHomeView: 'list' } : {};
    closeMenu();
    if (next === current) {
      if (homeList) {
        try { history.replaceState(navState, '', next); } catch (err) { /* 忽略 */ }
      }
      render();
      return;
    }
    history.pushState(navState, '', next);
    render();
  }

  function setupLinkInterception() {
    document.addEventListener('click', function (event) {
      if (event.defaultPrevented || event.button !== 0) return;
      if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
      var anchor = event.target && event.target.closest ? event.target.closest('a[href]') : null;
      if (!anchor) return;
      if (anchor.target && anchor.target !== '_self') return;
      if (anchor.hasAttribute('download')) return;
      var href = anchor.getAttribute('href');
      if (!href || href.charAt(0) === '#') return;
      if (/^(?:mailto|tel|javascript):/i.test(href)) return;
      var target;
      try {
        target = new URL(anchor.href, location.href);
      } catch (err) {
        return;
      }
      if (target.origin !== location.origin) return;
      if (!shouldHandleSpaPath(target.pathname)) return;

      var isFilterLink = (anchor.classList.contains('category-link') && target.pathname.indexOf('/category/') === 0)
        || (anchor.classList.contains('tag-cloud-link') && target.pathname.indexOf('/tag/') === 0);
      if (isFilterLink) {
        var returnKey = 'mote.filter.return';
        if (anchor.classList.contains('is-active')) {
          var returnPath = null;
          try { returnPath = sessionStorage.getItem(returnKey); } catch (errStore) { returnPath = null; }
          try { sessionStorage.removeItem(returnKey); } catch (errStore2) { /* 忽略 */ }
          event.preventDefault();
          if (headerEl && headerEl.contains(anchor)) closeMenu();
          navigateTo(returnPath && returnPath.charAt(0) === '/' ? returnPath : '/');
          return;
        }
        var onFilterPage = state.route && (state.route.name === 'category' || state.route.name === 'tag');
        if (!onFilterPage) {
          try { sessionStorage.setItem(returnKey, location.pathname + location.search); } catch (errStore3) { /* 忽略 */ }
        }
      }

      event.preventDefault();
      if (headerEl && headerEl.contains(anchor)) closeMenu();
      navigateTo(target.href, {
        homeList: target.pathname === '/' && !target.search
      });
    });
  }

  // Filters are server-rendered pages now. Tag pills are real toggle links
  // whose href is generated by the server (multi-select AND via ?tags=), so
  // they must navigate natively. Only an active category link keeps the old
  // "click again to return" behavior.
  function setupFilterLinks() {
    var returnKey = 'mote.filter.return';
    function isFilterPath(pathname) {
      return pathname.indexOf('/category/') === 0;
    }
    function filterReturnPath(value) {
      if (typeof value !== 'string' || value.charAt(0) !== '/' || value.charAt(1) === '/' || value.charAt(1) === '\\') return '/';
      try {
        var url = new URL(value, location.origin);
        if (url.origin !== location.origin || isFilterPath(url.pathname)) return '/';
        return url.pathname + url.search + url.hash;
      } catch (err) {
        return '/';
      }
    }
    document.addEventListener('click', function (event) {
      if (event.defaultPrevented || event.button !== 0) return;
      if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
      var anchor = event.target && event.target.closest ? event.target.closest('a.category-link') : null;
      if (!anchor || (anchor.target && anchor.target !== '_self') || anchor.hasAttribute('download')) return;
      var href = anchor.getAttribute('href');
      if (!href || href.charAt(0) === '#') return;
      var target;
      try {
        target = new URL(anchor.href, location.href);
      } catch (err) {
        return;
      }
      if (target.origin !== location.origin || !isFilterPath(target.pathname)) return;
      if (anchor.classList.contains('is-active')) {
        var returnPath = '';
        try { returnPath = sessionStorage.getItem(returnKey) || ''; } catch (errStore) { returnPath = ''; }
        try { sessionStorage.removeItem(returnKey); } catch (errStore2) { /* 忽略 */ }
        event.preventDefault();
        location.assign(filterReturnPath(returnPath));
        return;
      }
      if (!isFilterPath(location.pathname)) {
        try { sessionStorage.setItem(returnKey, location.pathname + location.search); } catch (errStore3) { /* 忽略 */ }
      }
    });
  }

  /* ---------- 通用 UI ---------- */

  function pageHead(options) {
    var head = el('div', options.list ? 'page-head page-head--list' : 'page-head');
    var text = el('div');
    if (options.eyebrow) text.append(el('p', 'eyebrow', options.eyebrow));
    var title = el('h1', 'page-title', options.title || '');
    text.append(title);
    if (options.lead) text.append(el('p', 'page-lead', options.lead));
    if (options.count) text.append(el('p', 'page-count', options.count));
    head.append(text);
    if (options.actions) {
      var actions = el('div', 'state-actions');
      options.actions.forEach(function (item) { actions.append(item); });
      head.append(actions);
    }
    return head;
  }

  function buttonLink(label, href, secondary, small) {
    var link = el('a', 'button' + (secondary ? ' button-secondary' : '') + (small ? ' button-small' : ''), label);
    link.href = href;
    return link;
  }

  function actionButton(label, onClick, secondary, small) {
    var button = el('button', 'button' + (secondary ? ' button-secondary' : '') + (small ? ' button-small' : ''), label);
    button.type = 'button';
    button.addEventListener('click', onClick);
    return button;
  }

  function stateBrand() {
    var site = (state.site && state.site.site) || {};
    var title = site.title || cachedSite.title || cfg.siteName || DEFAULT_SITE_TITLE;
    var wrap = el('a', 'state-brand');
    wrap.href = '/';
    wrap.setAttribute('aria-label', title);
    var logo = assetUrl(site.logo);
    if (logo) {
      var img = el('img', 'state-brand-logo');
      img.src = logo;
      img.alt = '';
      img.decoding = 'async';
      wrap.append(img);
    } else {
      wrap.append(el('span', 'state-brand-mark', initialOf(title)));
    }
    wrap.append(el('span', 'state-brand-name', title));
    return wrap;
  }

  function renderState(options) {
    var section = el('section', 'state-page');
    if (options.alert) section.setAttribute('role', 'alert');
    section.append(stateBrand());
    if (options.code) section.append(el('p', 'state-code', options.code));
    section.append(el('div', 'state-mark', options.mark || '!'));
    section.append(el('h1', 'state-title', options.title || '出了点问题'));
    if (options.text) section.append(el('p', 'state-text', options.text));
    if (options.actions && options.actions.length) {
      var actions = el('div', 'state-actions');
      options.actions.forEach(function (action) { actions.append(action); });
      section.append(actions);
    }
    mainEl.replaceChildren(section);
    mainEl.setAttribute('aria-busy', 'false');
  }

  function renderPrivate() {
    setPageMeta('私有站点', '此站点当前仅对管理员开放。');
    renderState({
      mark: '401',
      code: 'HTTP 401',
      title: '这是一个私有站点',
      text: '站点管理员开启了全站私有模式，公开内容暂不对外展示。',
      actions: [buttonLink('返回首页', '/', true)]
    });
  }

  function renderNotFound() {
    setPageMeta('页面不存在', '你访问的页面不存在或已被移动。');
    renderState({
      mark: '404',
      title: '页面走丢了',
      text: '这个地址没有对应的页面，可能是链接有误，也可能内容已经被移动。',
      actions: [
        buttonLink('返回首页', '/'),
        buttonLink('搜索内容', '/search', true)
      ]
    });
  }

  function renderLoadError(err) {
    var statusCode = err && err.status ? Number(err.status) : 0;
    var status = statusCode ? 'HTTP ' + statusCode : '';
    if (statusCode === 401 || statusCode === 403) {
      setPageMeta('访问受限', '当前访问方式没有权限。');
      renderState({
        mark: '401',
        code: status,
        alert: true,
        title: statusCode === 403 ? '访问被拒绝' : '需要访问权限',
        text: statusCode === 403 ? '当前网络地址已被站点管理员限制访问。' : '此站点当前设置为私有，或登录状态已失效。',
        actions: [
          actionButton('重新加载', function () { render(); }),
          buttonLink('返回首页', '/', true)
        ]
      });
      return;
    }
    if (!statusCode || statusCode >= 500) scheduleOfflineRetry();
    setPageMeta('加载失败', '页面加载失败，请稍后重试。');
    renderState({
      mark: '!',
      code: status,
      alert: true,
      title: '加载失败',
      text: friendlyError(err),
      actions: [
        actionButton('重新加载', function () { render(); }),
        buttonLink('返回首页', '/', true)
      ]
    });
  }

  function renderMissing(title, text) {
    setPageMeta(title, text);
    renderState({
      mark: '404',
      title: title,
      text: text,
      actions: [
        buttonLink('返回首页', '/'),
        buttonLink('去搜索', '/search', true)
      ]
    });
  }

  function showSkeleton(markup) {
    mainEl.setAttribute('aria-busy', 'true');
    mainEl.innerHTML = '<p class="visually-hidden" role="status">正在加载…</p>' + markup;
  }

  function listSkeleton() {
    var card = '<div class="sk-card"><div class="skeleton sk-card-cover"></div>' +
      '<div class="sk-card-body"><div class="skeleton sk-card-title"></div>' +
      '<div class="skeleton sk-card-text"></div><div class="skeleton sk-card-text"></div>' +
      '<div class="skeleton sk-card-text short"></div></div></div>';
    return '<div class="container"><div class="page-head sk-page-head">' +
      '<div class="skeleton sk-line sk-line-sm"></div>' +
      '<div class="skeleton sk-line sk-line-lg"></div>' +
      '<div class="skeleton sk-line sk-line-md"></div></div>' +
      '<div class="home-layout"><div class="post-column">' + card + card + card + '</div>' +
      '<aside class="sidebar"><div class="sidebar-card"><div class="sidebar-skeleton">' +
      '<div class="skeleton sk-line sk-line-sm"></div><div class="skeleton sk-line"></div>' +
      '<div class="skeleton sk-line"></div><div class="skeleton sk-line"></div></div></div>' +
      '<div class="sidebar-card"><div class="sidebar-skeleton">' +
      '<div class="skeleton sk-line sk-line-sm"></div><div class="skeleton sk-line"></div>' +
      '<div class="skeleton sk-line"></div></div></div></aside></div></div>';
  }

  function articleSkeleton() {
    return '<div class="container"><div class="article-shell"><div class="sk-page-head">' +
      '<div class="skeleton sk-line sk-line-sm"></div>' +
      '<div class="skeleton sk-article-title"></div>' +
      '<div class="skeleton sk-article-meta"></div></div>' +
      '<div class="skeleton sk-para"></div><div class="skeleton sk-para"></div>' +
      '<div class="skeleton sk-para"></div><div class="skeleton sk-para short"></div>' +
      '<div class="skeleton sk-para"></div><div class="skeleton sk-para"></div>' +
      '<div class="skeleton sk-para short"></div></div></div>';
  }

  function momentsSkeleton() {
    return '<div class="container"><div class="sk-page-head">' +
      '<div class="skeleton sk-line sk-line-sm"></div>' +
      '<div class="skeleton sk-line sk-line-lg"></div></div>' +
      '<div class="sk-group"><div class="skeleton sk-group-head"></div>' +
      '<div class="skeleton sk-para"></div><div class="skeleton sk-para short"></div></div>' +
      '<div class="sk-group"><div class="skeleton sk-group-head"></div>' +
      '<div class="skeleton sk-para"></div></div></div>';
  }

  function probeSkeleton() {
    return '<div class="container"><div class="sk-page-head">' +
      '<div class="skeleton sk-line sk-line-sm"></div>' +
      '<div class="skeleton sk-line sk-line-lg"></div></div>' +
      '<div class="sk-group"><div class="skeleton sk-group-head"></div>' +
      '<div class="skeleton sk-para"></div><div class="skeleton sk-para short"></div></div>' +
      '<div class="sk-group"><div class="skeleton sk-group-head"></div>' +
      '<div class="skeleton sk-para"></div><div class="skeleton sk-para short"></div></div></div>';
  }

  function navSkeleton() {
    return '<div class="container"><div class="nav-page"><div class="sk-page-head">' +
      '<div class="skeleton sk-line sk-line-sm"></div>' +
      '<div class="skeleton sk-line sk-line-lg"></div>' +
      '<div class="skeleton sk-line sk-line-md"></div></div>' +
      '<div class="skeleton" style="height:46px;border-radius:999px;max-width:460px;margin:22px 0 18px"></div>' +
      '<div class="sk-group"><div class="skeleton sk-group-head"></div><div class="sk-grid">' +
      '<div class="skeleton sk-item"></div><div class="skeleton sk-item"></div>' +
      '<div class="skeleton sk-item"></div><div class="skeleton sk-item"></div></div></div>' +
      '<div class="sk-group"><div class="skeleton sk-group-head"></div><div class="sk-grid">' +
      '<div class="skeleton sk-item"></div><div class="skeleton sk-item"></div></div></div>' +
      '</div></div>';
  }

  function linksSkeleton() {
    return '<div class="container"><div class="links-page"><div class="sk-page-head">' +
      '<div class="skeleton sk-line sk-line-sm"></div>' +
      '<div class="skeleton sk-line sk-line-lg"></div>' +
      '<div class="skeleton sk-line sk-line-md"></div></div>' +
      '<div class="sk-grid" style="padding:0">' +
      '<div class="skeleton sk-item" style="height:96px"></div>' +
      '<div class="skeleton sk-item" style="height:96px"></div>' +
      '<div class="skeleton sk-item" style="height:96px"></div>' +
      '<div class="skeleton sk-item" style="height:96px"></div></div></div></div>';
  }

  function searchSkeleton() {
    return '<div class="search-page"><div class="sk-page-head">' +
      '<div class="skeleton sk-line sk-line-sm"></div>' +
      '<div class="skeleton sk-line sk-line-lg"></div></div>' +
      '<div class="skeleton" style="height:52px;border-radius:999px;margin-bottom:26px"></div>' +
      '<div class="skeleton sk-line sk-line-md"></div>' +
      '<div class="sk-group"><div class="skeleton sk-line sk-line-sm"></div>' +
      '<div class="skeleton sk-para"></div><div class="skeleton sk-para"></div></div></div>';
  }

  function archiveSkeleton() {
    return '<div class="archive-page"><div class="sk-page-head">' +
      '<div class="skeleton sk-line sk-line-sm"></div>' +
      '<div class="skeleton sk-line sk-line-lg"></div></div>' +
      '<div class="sk-group"><div class="skeleton sk-group-head"></div>' +
      '<div class="skeleton sk-para"></div><div class="skeleton sk-para"></div>' +
      '<div class="skeleton sk-para short"></div></div>' +
      '<div class="sk-group"><div class="skeleton sk-group-head"></div>' +
      '<div class="skeleton sk-para"></div></div></div>';
  }

  function skeletonFor(route) {
    switch (route.name) {
      case 'home':
      case 'category':
      case 'tag':
        return listSkeleton();
      case 'post':
      case 'page':
        return articleSkeleton();
      case 'moments':
        return momentsSkeleton();
      case 'links':
        return linksSkeleton();
      case 'detection':
        return probeSkeleton();
      case 'nav':
        return navSkeleton();
      case 'search':
        return searchSkeleton();
      case 'archive':
        return archiveSkeleton();
      default:
        return '';
    }
  }

  /* ---------- 分类 / 标签缓存 ---------- */

  function getTaxonomy(kind) {
    if (taxonomyCache[kind]) return Promise.resolve(taxonomyCache[kind]);
    if (!taxonomyPromises[kind]) {
      taxonomyPromises[kind] = apiFetch('/' + kind).then(function (payload) {
        var items = Array.isArray(payload.data) ? payload.data : [];
        taxonomyCache[kind] = items;
        return items;
      }).catch(function (err) {
        taxonomyPromises[kind] = null;
        throw err;
      });
    }
    return taxonomyPromises[kind];
  }

  function findTaxonomy(items, slug) {
    if (!Array.isArray(items)) return null;
    for (var i = 0; i < items.length; i += 1) {
      if (String(items[i].slug) === String(slug)) return items[i];
    }
    return null;
  }

  function listApiPath(mode, slug, page) {
    var params = new URLSearchParams();
    var site = (state.site && state.site.site) || {};
    var limit = site.posts_per_page || 10;
    if (mode === 'category') limit = site.category_per_page || limit;
    else if (mode === 'tag') limit = site.tag_per_page || limit;
    else if (mode === 'archive') limit = site.archive_per_page || limit;
    if (page > 1) params.set('page', String(page));
    params.set('limit', String(limit));
    if (mode === 'category' && slug) params.set('category', slug);
    if (mode === 'tag' && slug) params.set('tag', slug);
    var query = params.toString();
    return '/posts' + (query ? '?' + query : '');
  }

  function listHref(mode, slug, page) {
    var base = '/';
    if (mode === 'category') base = '/category/' + encodeURIComponent(slug || '');
    else if (mode === 'tag') base = '/tag/' + encodeURIComponent(slug || '');
    return page > 1 ? base + '?page=' + page : base;
  }

  function normalizePagination(meta, requestedPage, fallbackTotal) {
    var page = requestedPage || 1;
    var total = fallbackTotal || 0;
    var limit = total || 10;
    var totalPages = total > 0 ? 1 : 0;
    if (meta) {
      if (Number(meta.page) > 0) page = Number(meta.page);
      if (Number(meta.limit) > 0) limit = Number(meta.limit);
      if (Number(meta.total) >= 0) total = Number(meta.total);
      if (Number(meta.total_pages) >= 0) totalPages = Number(meta.total_pages);
    }
    if (!totalPages && total > 0) totalPages = Math.ceil(total / limit);
    return { page: page, limit: limit, total: total, total_pages: totalPages };
  }

  /* ---------- 列表页 ---------- */

  function buildSidebar(categories, tags, mode, slug) {
    var sidebar = el('aside', 'sidebar');
    sidebar.setAttribute('aria-label', '文章筛选');

    var categoryCard = el('section', 'sidebar-card');
    var categoryTitle = el('h2', 'sidebar-title', '分类');
    categoryTitle.append(el('small', null, '按主题浏览'));
    categoryCard.append(categoryTitle);

    if (categories && categories.ok) {
      var categoryItems = Array.isArray(categories.value) ? categories.value : [];
      if (!categoryItems.length) {
        categoryCard.append(el('p', 'sidebar-note', '还没有分类。'));
      } else {
        var categoryList = el('ul', 'category-list');
        categoryItems.forEach(function (category) {
          var item = el('li');
          var link = el('a', 'category-link' + (mode === 'category' && category.slug === slug ? ' is-active' : ''));
          link.href = '/category/' + encodeURIComponent(category.slug || '');
          link.append(el('span', null, category.name || category.slug || '未命名分类'));
          link.append(el('span', 'count', category.post_count !== undefined ? category.post_count : ''));
          item.append(link);
          categoryList.append(item);
        });
        categoryCard.append(categoryList);
      }
    } else {
      var categoryError = el('div', 'sidebar-error');
      categoryError.append(el('span', null, '分类加载失败。'));
      categoryError.append(actionButton('重试', function () { render(); }, true, true));
      categoryCard.append(categoryError);
    }

    var tagCard = el('section', 'sidebar-card');
    var tagTitle = el('h2', 'sidebar-title', '标签');
    tagTitle.append(el('small', null, '按关键词浏览'));
    tagCard.append(tagTitle);

    if (tags && tags.ok) {
      var tagItems = Array.isArray(tags.value) ? tags.value : [];
      if (!tagItems.length) {
        tagCard.append(el('p', 'sidebar-note', '还没有标签。'));
      } else {
        var cloud = el('div', 'tag-cloud');
        tagItems.forEach(function (tag) {
          var link = el('a', 'tag-cloud-link' + (mode === 'tag' && tag.slug === slug ? ' is-active' : ''));
          link.href = '/tag/' + encodeURIComponent(tag.slug || '');
          link.append(el('span', null, tag.name || tag.slug || '未命名标签'));
          if (tag.post_count !== undefined) link.append(el('span', 'count', tag.post_count));
          cloud.append(link);
        });
        tagCard.append(cloud);
      }
    } else {
      var tagError = el('div', 'sidebar-error');
      tagError.append(el('span', null, '标签加载失败。'));
      tagError.append(actionButton('重试', function () { render(); }, true, true));
      tagCard.append(tagError);
    }

    var aboutCard = el('section', 'sidebar-card sidebar-card--wide');
    var aboutTitle = el('h2', 'sidebar-title', '关于本站');
    aboutCard.append(aboutTitle);
    var aboutNote = el('p', 'sidebar-note', siteDescription());
    aboutNote.setAttribute('data-no-i18n', '');
    aboutCard.append(aboutNote);

    var feed = el('a', 'tag-cloud-link');
    feed.href = rssHref();
    feed.style.marginTop = '12px';
    feed.textContent = 'RSS 订阅';
    aboutCard.append(feed);

    sidebar.append(categoryCard, tagCard, aboutCard);
    return sidebar;
  }

  function buildPostCard(post) {
    var item = el('li');
    var card = el('article', 'post-card');
    var coverUrl = assetUrl(post.cover);
    var cover = null;

    if (coverUrl) {
      card.classList.add('post-card--with-cover');
      var coverLink = el('a', 'post-card-cover');
      coverLink.href = '/post/' + encodeURIComponent(post.slug || '');
      coverLink.setAttribute('tabindex', '-1');
      coverLink.setAttribute('aria-hidden', 'true');
      var coverImg = document.createElement('img');
      coverImg.alt = '';
      coverImg.src = coverUrl;
      attachImageFallback(coverImg, function () {
        card.classList.remove('post-card--with-cover');
        coverLink.remove();
      });
      coverLink.append(coverImg);
      cover = coverLink;
      card.append(coverLink);
    }

    var body = el('div', 'post-card-body');
    var kicker = el('div', 'post-card-kicker');
    if (post.pinned) kicker.append(el('span', 'badge badge-pinned', '置顶'));
    if (post.published_at) {
      var time = makeTime(post.published_at);
      kicker.append(time);
    }
    if (!kicker.childNodes.length) kicker.append(el('span', null, '文章'));
    body.append(kicker);

    var title = el('h2', 'post-card-title');
    var titleLink = el('a', null, post.title || '未命名文章');
    titleLink.href = '/post/' + encodeURIComponent(post.slug || '');
    title.append(titleLink);
    body.append(title);

    if (post.excerpt) body.append(el('p', 'post-card-excerpt', post.excerpt));

    if (Array.isArray(post.tags) && post.tags.length) {
      var tags = el('ul', 'post-card-tags');
      post.tags.forEach(function (tag) {
        var tagItem = el('li');
        var tagLink = el('a', null, '#' + (tag.name || tag.slug || ''));
        tagLink.href = '/tag/' + encodeURIComponent(tag.slug || '');
        tagItem.append(tagLink);
        tags.append(tagItem);
      });
      body.append(tags);
    }

    var meta = el('div', 'post-card-meta');
    if (post.category) {
      var categoryLink = el('a', 'category-inline', post.category.name || post.category.slug || '');
      categoryLink.href = '/category/' + encodeURIComponent(post.category.slug || '');
      meta.append(categoryLink);
    }
    var minutes = Number(post.reading_minutes) > 0 ? Number(post.reading_minutes) : 1;
    if (meta.childNodes.length) meta.append(el('span', 'dot-separator'));
    meta.append(el('span', null, minutes + ' 分钟阅读'));
    body.append(meta);

    card.append(body);
    item.append(card);
    return item;
  }

  function pageSequence(current, total) {
    var pages = [1];
    if (total <= 9) {
      for (var n = 2; n <= total; n += 1) pages.push(n);
      return pages;
    }
    var start = Math.max(2, current - 1);
    var end = Math.min(total - 1, current + 1);
    if (current <= 3) {
      start = 2;
      end = 4;
    }
    if (current >= total - 2) {
      start = total - 3;
      end = total - 1;
    }
    for (var i = start; i <= end; i += 1) pages.push(i);
    pages.push(total);
    var unique = [];
    pages.forEach(function (page) {
      if (unique.indexOf(page) === -1) unique.push(page);
    });
    unique.sort(function (a, b) { return a - b; });
    return unique;
  }

  function buildPagination(pagination, hrefForPage) {
    if (!pagination || pagination.total_pages <= 1) return null;
    var wrap = el('div', 'pagination-wrap');
    var nav = el('nav', 'pagination');
    nav.setAttribute('aria-label', '分页');

    var current = pagination.page;
    var total = pagination.total_pages;
    if (current > 1) {
      var prev = el('a', 'page-link', '上一页');
      prev.href = hrefForPage(current - 1);
      nav.append(prev);
    } else {
      var prevDisabled = el('span', 'page-link page-link-disabled', '上一页');
      prevDisabled.setAttribute('aria-disabled', 'true');
      nav.append(prevDisabled);
    }

    var pages = pageSequence(current, total);
    var previous = 0;
    pages.forEach(function (page) {
      if (page - previous > 1) nav.append(el('span', 'page-ellipsis', '…'));
      if (page === current) {
        var currentPage = el('span', 'page-link page-link-current', page);
        currentPage.setAttribute('aria-current', 'page');
        nav.append(currentPage);
      } else {
        var pageLink = el('a', 'page-link', page);
        pageLink.href = hrefForPage(page);
        nav.append(pageLink);
      }
      previous = page;
    });

    if (current < total) {
      var next = el('a', 'page-link', '下一页');
      next.href = hrefForPage(current + 1);
      nav.append(next);
    } else {
      var nextDisabled = el('span', 'page-link page-link-disabled', '下一页');
      nextDisabled.setAttribute('aria-disabled', 'true');
      nav.append(nextDisabled);
    }

    wrap.append(nav);
    wrap.append(el('p', 'pagination-info', '第 ' + current + ' / ' + total + ' 页 · 共 ' + formatNumber(pagination.total) + ' 篇'));
    return wrap;
  }

  async function renderList(route, ctx) {
    var mode = route.name;
    var slug = route.slug || '';
    var requestedPage = route.page || 1;

    var results = await Promise.all([
      apiFetch(listApiPath(mode, slug, requestedPage), { signal: ctx.signal }),
      settle(getTaxonomy('categories')),
      settle(getTaxonomy('tags'))
    ]);
    if (!isCurrent(ctx)) return;

    var payload = results[0];
    var categories = results[1];
    var tags = results[2];
    var posts = Array.isArray(payload.data) ? payload.data : [];
    var pagination = normalizePagination(payload.meta && payload.meta.pagination, requestedPage, posts.length);

    var taxonomyItems = mode === 'category' ? categories : tags;
    var currentItem = null;
    if (mode === 'category' || mode === 'tag') {
      currentItem = taxonomyItems.ok ? findTaxonomy(taxonomyItems.value, slug) : null;
    }
    var displayName = currentItem && currentItem.name ? currentItem.name : slug;

    var title;
    var lead;
    var eyebrow;
    var metaTitle;
    var metaDescription;
    if (mode === 'category') {
      title = displayName;
      lead = currentItem && currentItem.description
        ? currentItem.description
        : '浏览「' + displayName + '」分类下的全部文章。';
      eyebrow = '分类';
      metaTitle = '分类：' + displayName;
      metaDescription = lead;
    } else if (mode === 'tag') {
      title = displayName;
      lead = '带有「' + displayName + '」标签的文章。';
      eyebrow = '标签';
      metaTitle = '标签：' + displayName;
      metaDescription = lead;
    } else {
      title = '最新文章';
      lead = siteDescription();
      eyebrow = '日志';
      metaTitle = '';
      metaDescription = siteDescription();
    }

    var countText = pagination.total > 0
      ? formatNumber(pagination.total) + ' 篇文章' + (pagination.total_pages > 1 ? ' · 第 ' + pagination.page + ' / ' + pagination.total_pages + ' 页' : '')
      : '暂无文章';
    var head = pageHead({
      eyebrow: eyebrow,
      title: title,
      lead: lead,
      count: countText
    });
    if (mode === 'category' || mode === 'tag') {
      // Taxonomy names and descriptions are user content, not interface text.
      var headTitle = head.querySelector('.page-title');
      if (headTitle) headTitle.setAttribute('data-no-i18n', '');
      if (currentItem && currentItem.description) {
        var headLead = head.querySelector('.page-lead');
        if (headLead) headLead.setAttribute('data-no-i18n', '');
      }
    }

    var section = el('section', 'post-column');
    section.setAttribute('aria-label', '文章列表');
    section.append(head);

    if (!posts.length) {
      var empty = el('div', 'empty-state');
      if (pagination.total > 0 && pagination.page > pagination.total_pages) {
        empty.append(el('p', null, '这一页还没有文章。'));
        empty.append(buttonLink('回到第一页', listHref(mode, slug, 1), true, true));
      } else if (mode === 'category') {
        empty.append(el('p', null, '「' + displayName + '」分类下还没有文章。'));
        empty.append(buttonLink('查看全部文章', '/', true, true));
      } else if (mode === 'tag') {
        empty.append(el('p', null, '还没有带有「' + displayName + '」标签的文章。'));
        empty.append(buttonLink('查看全部文章', '/', true, true));
      } else {
        empty.append(el('p', null, '这里还没有发布文章。'));
        empty.append(buttonLink('去搜索', '/search', true, true));
      }
      section.append(empty);
    } else {
      var list = el('ol', 'post-list');
      posts.forEach(function (post) { list.append(buildPostCard(post)); });
      section.append(list);
      var paginationEl = buildPagination(pagination, function (page) {
        return listHref(mode, slug, page);
      });
      if (paginationEl) section.append(paginationEl);
    }

    var container = el('div', 'container');
    var layout = el('div', 'home-layout');
    layout.append(section, buildSidebar(categories, tags, mode, slug));
    container.append(layout);

    // The hero is a one-time welcome, persisted in localStorage. It is not
    // tied to component lifetime, history state, refreshes or new tabs.
    var showHero = mode === 'home'
      && requestedPage === 1
      && !location.search
      && !state.heroSeen;
    document.body.classList.remove('hero-pending');
    document.documentElement.classList.remove('hero-first-pending');
    document.body.classList.toggle('has-hero', showHero);
    // Set the motion state together with has-hero so the menu never paints
    // in its visible default before the first hero morph mount.
    var heroMotion = showHero && !prefersReducedMotion();
    document.body.classList.toggle('hero-motion', heroMotion);
    if (!heroMotion) {
      document.body.classList.remove('hero-nav');
      if (menuToggle) menuToggle.tabIndex = 0;
    }
    if (showHero) {
      var hero = buildHomeHero();
      container.id = 'home-posts';
      mainEl.replaceChildren(hero, container);
      // Persist as soon as the welcome is actually mounted so refresh,
      // history navigation and a reopened browser never replay it.
      rememberHeroSeen();
    } else {
      mainEl.replaceChildren(container);
      rememberHeroSeen();
    }

    setPageMeta(metaTitle, metaDescription);
  }

  function buildHomeHero() {
    var section = el('section', 'home-hero');
    section.id = 'home-hero';
    section.setAttribute('aria-label', '站点介绍');

    var site = state.site && state.site.site ? state.site.site : {};
    var title = siteTitle();
    var description = siteDescription();
    var inner = el('div', 'home-hero-inner');

    if (prefersReducedMotion()) {
      var logo = assetUrl(site.logo || '');
      var logoNode = el('a', 'home-hero-logo' + (logo ? ' home-hero-logo--image' : ''));
      logoNode.href = '/';
      logoNode.setAttribute('aria-label', '查看文章列表');
      if (logo) {
        var image = document.createElement('img');
        image.src = logo;
        image.alt = title;
        image.decoding = 'async';
        logoNode.append(image);
      } else {
        var chars = Array.from(title || '·');
        logoNode.textContent = chars.length
          ? (/^[a-z]$/i.test(chars[0]) ? chars[0].toUpperCase() : chars[0])
          : '·';
      }
      inner.append(logoNode);
      inner.append(el('h1', 'home-hero-title', title));
      if (description) inner.append(el('p', 'home-hero-tagline', description));
    } else {
      var heading = el('h1', 'home-hero-title visually-hidden', title);
      inner.append(heading);
      if (description) inner.append(el('p', 'home-hero-tagline visually-hidden', description));
    }

    // A real element (instead of ::before) lets the scroll frame drive the
    // ring with transform/opacity only, without invalidating style on the
    // whole hero section.
    var ring = el('div', 'home-hero-ring');
    ring.setAttribute('aria-hidden', 'true');

    var scroll = el('a', 'home-hero-scroll', '向下滚动阅读');
    scroll.href = '#home-posts';
    section.append(ring, inner, scroll);
    return section;
  }

  function clampNumber(value, min, max) {
    return Math.min(max, Math.max(min, value));
  }

  function prefersReducedMotion() {
    try {
      return window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    } catch (err) {
      return false;
    }
  }

  var heroMorph = null;
  var heroFrame = null;
  var heroResizeTimer = null;

  function heroViewportSize() {
    // Prefer the visual viewport height so the initial composition is
    // centered in the part of the screen not covered by mobile browser
    // chrome. Height-only changes are deliberately ignored below, so the
    // morph never rebuilds when the address bar expands or collapses.
    var visual = window.visualViewport;
    return {
      width: window.innerWidth || document.documentElement.clientWidth || 0,
      height: (visual && visual.height) || window.innerHeight || document.documentElement.clientHeight || 0,
      dpr: window.devicePixelRatio || 1,
    };
  }

  function heroIsCoarsePointer() {
    try {
      return window.matchMedia('(pointer: coarse)').matches;
    } catch (err) {
      return false;
    }
  }

  function heroScrollTop() {
    return window.scrollY || window.pageYOffset || 0;
  }

  function setHeroBrandInteractive(interactive) {
    var brand = headerEl ? headerEl.querySelector('.brand') : null;
    if (!brand) return;
    brand.tabIndex = interactive ? 0 : -1;
    if (interactive) {
      brand.removeAttribute('inert');
      brand.removeAttribute('aria-hidden');
    } else {
      // opacity: 0 alone leaves the link in the tab order, which can focus an
      // invisible control (and make Chrome scroll the sticky header into view).
      brand.setAttribute('inert', '');
      brand.setAttribute('aria-hidden', 'true');
    }
  }

  function resetHeroNavState() {
    document.body.classList.remove('hero-nav', 'hero-motion');
    if (menuToggle) menuToggle.tabIndex = 0;
    setHeroBrandInteractive(true);
  }

  function clearHeroMorph(preserveNavState) {
    if (heroResizeTimer !== null) {
      window.clearTimeout(heroResizeTimer);
      heroResizeTimer = null;
    }
    if (heroFrame !== null) {
      window.cancelAnimationFrame(heroFrame);
      heroFrame = null;
    }
    if (heroMorph && heroMorph.root && heroMorph.root.parentNode) {
      heroMorph.root.parentNode.removeChild(heroMorph.root);
    }
    heroMorph = null;
    if (!preserveNavState) resetHeroNavState();
  }

  function heroTargetRect(node) {
    if (!node) return null;
    var rect = node.getBoundingClientRect();
    if (!rect.width || !rect.height) return null;
    return { left: rect.left, top: rect.top, width: rect.width, height: rect.height };
  }

  function heroHiddenTextWidth(node) {
    if (!node) return 0;
    var probe = node.cloneNode(true);
    probe.style.cssText = 'position:fixed;left:-10000px;top:0;display:block;width:auto;max-width:none;visibility:hidden;white-space:nowrap;';
    document.body.append(probe);
    var width = probe.getBoundingClientRect().width;
    probe.remove();
    return width;
  }

  function heroTextRect(node) {
    if (!node) return null;
    var range = document.createRange();
    range.selectNodeContents(node);
    var rect = range.getBoundingClientRect();
    if (!rect.width || !rect.height) return null;
    return { left: rect.left, top: rect.top, width: rect.width, height: rect.height };
  }

  // The glyphs inside a text box are rarely flush with its layout box: serif
  // faces can have significant left/right side bearing. Cache the ink box so
  // the morph centers what is actually painted instead of the CSS box.
  function heroInkBox(node) {
    var box = heroTargetRect(node);
    if (!box) return null;
    var ink = heroTextRect(node);
    if (!ink) return { w: box.width, h: box.height, ox: 0, oy: 0 };
    return {
      w: ink.width,
      h: ink.height,
      ox: ink.left - box.left,
      oy: ink.top - box.top,
    };
  }

  function heroMorphLogoClone(source, width, height, fontSize, radius) {
    var node;
    var image = source.querySelector('img');
    if (image) {
      node = el('div', 'brand-logo hero-morph-item');
      var img = document.createElement('img');
      img.src = image.src;
      img.alt = '';
      img.decoding = 'async';
      img.draggable = false;
      node.append(img);
    } else {
      node = el('div', 'brand-mark hero-morph-item', source.textContent || '·');
    }
    node.style.width = width + 'px';
    node.style.height = height + 'px';
    node.style.lineHeight = '1';
    if (fontSize) node.style.fontSize = fontSize + 'px';
    if (radius) node.style.borderRadius = radius + 'px';
    return node;
  }

  function heroMorphTextClone(source, kind, fontSize, lineHeight) {
    var node = el(
      'span',
      (kind === 'name' ? 'brand-name' : 'brand-tagline') + ' hero-morph-item',
      source.textContent || ''
    );
    node.style.fontSize = fontSize + 'px';
    node.style.lineHeight = lineHeight + 'px';
    return node;
  }

  function mountHeroMorph() {
    // A remount (resize) must not drop hero-motion: without it the menu
    // briefly becomes interactive while visibility waits out its hide delay.
    clearHeroMorph(true);
    var hero = document.getElementById('home-hero');
    var brand = document.querySelector('.site-header .brand');
    if (!hero || !brand) { resetHeroNavState(); return; }

    var staticInner = hero.querySelector('.home-hero-inner');
    if (staticInner) {
      var staticLogo = staticInner.querySelector('.home-hero-logo');
      if (staticLogo) {
        staticLogo.setAttribute('tabindex', '-1');
        staticLogo.setAttribute('aria-hidden', 'true');
      }
    }

    var mark = brand.querySelector('.brand-mark');
    var logoWrap = brand.querySelector('.brand-logo');
    var name = brand.querySelector('.brand-name');
    var tagline = brand.querySelector('.brand-tagline');
    if (!name) { resetHeroNavState(); return; }

    var nameRect = heroTextRect(name) || heroTargetRect(name);
    if (!nameRect) { resetHeroNavState(); return; }
    var logoNode = logoWrap && !logoWrap.hidden && heroTargetRect(logoWrap) ? logoWrap : mark;
    var logoRect = heroTargetRect(logoNode);
    if (!logoRect) { resetHeroNavState(); return; }

    var tagRect = heroTextRect(tagline) || heroTargetRect(tagline);
    if (!tagRect && tagline && tagline.textContent.trim()) {
      // Mobile hides the header tagline, so synthesize its resting box from
      // the brand name while keeping the natural text width for scaling.
      tagRect = {
        left: nameRect.left,
        top: nameRect.top + nameRect.height + 2,
        width: Math.max(80, heroHiddenTextWidth(tagline)),
        height: 16,
      };
    }

    var view = heroViewportSize();
    var vw = view.width;
    var vh = view.height;
    var dpr = view.dpr;
    var nameStyle = window.getComputedStyle(name);
    var nameFont = parseFloat(nameStyle.fontSize) || 19;
    var tagStyle = tagline ? window.getComputedStyle(tagline) : null;
    var tagFont = tagStyle ? (parseFloat(tagStyle.fontSize) || 12) : 12;
    var logoStyle = window.getComputedStyle(logoNode);
    var logoFont = parseFloat(logoStyle.fontSize) || 22;
    var logoRadius = parseFloat(logoStyle.borderRadius) || 12;

    // Match the static .home-hero-title/.home-hero-tagline scale so both
    // hero modes share one typographic size and raster footprint.
    var heroTitleSize = vw <= 720 ? clampNumber(vw * 0.11, 36, 52) : clampNumber(vw * 0.074, 42, 82);
    var nameScale = heroTitleSize / nameFont;
    var logoScale = clampNumber((vw * 0.26) / logoRect.width, 1.8, 3.6);
    var heroTagSize = clampNumber(vw * 0.017, 15, 19);
    var tagScale = tagRect ? clampNumber(heroTagSize / tagFont, 1.0, 1.9) : 1;
    if (tagRect) tagScale = Math.min(tagScale, (vw * 0.88) / tagRect.width);

    var logoH = logoRect.height * logoScale;
    var nameH = nameRect.height * nameScale;
    var tagH = tagRect ? tagRect.height * tagScale : 0;
    var gapLogo = clampNumber(logoH * 0.22, 14, 34);
    var gapName = clampNumber(nameH * 0.2, 8, 22);
    var total = logoH + gapLogo + nameH + (tagRect ? gapName + tagH : 0);
    var maxTotal = vh * 0.68;
    if (total > maxTotal) {
      var shrink = maxTotal / total;
      logoScale *= shrink;
      nameScale *= shrink;
      tagScale *= shrink;
      logoH *= shrink;
      nameH *= shrink;
      tagH *= shrink;
      gapLogo *= shrink;
      gapName *= shrink;
      total = maxTotal;
    }

    var top = Math.max(90, (vh - total) / 2);
    var nameTop = top + logoH + gapLogo;
    var tagTop = nameTop + nameH + gapName;

    var root = el('div', 'hero-morph');
    root.setAttribute('aria-hidden', 'true');
    root.style.visibility = 'hidden';

    var nameHeroFont = nameFont * nameScale;
    var tagHeroFont = tagFont * tagScale;
    var logoEl = heroMorphLogoClone(
      logoNode,
      logoRect.width * logoScale,
      logoRect.height * logoScale,
      logoFont * logoScale,
      logoRadius * logoScale
    );
    var nameEl = heroMorphTextClone(name, 'name', nameHeroFont, nameHeroFont * 1.08);
    var tagEl = tagRect ? heroMorphTextClone(tagline, 'tagline', tagHeroFont, tagHeroFont * 1.7) : null;
    root.append(logoEl, nameEl);
    if (tagEl) root.append(tagEl);
    document.body.append(root);

    // Measure once, after the clones exist in their true hero typography.
    // All later frames only touch transform/opacity.
    var logoBox = heroTargetRect(logoEl);
    var logoInk = logoBox ? { w: logoBox.width, h: logoBox.height, ox: 0, oy: 0 } : null;
    var nameInk = heroInkBox(nameEl);
    var tagInk = tagEl ? heroInkBox(tagEl) : null;
    if (!logoInk || !nameInk || (tagEl && !tagInk)) {
      root.remove();
      resetHeroNavState();
      return;
    }

    var items = [];
    function addItem(node, ink, heroCenterY, targetRect, endScale, scaleSpan) {
      items.push({
        el: node,
        w: ink.w,
        h: ink.h,
        ox: ink.ox,
        oy: ink.oy,
        heroCenterY: heroCenterY,
        targetCenterY: targetRect.top + targetRect.height / 2,
        targetLeft: targetRect.left,
        endScale: endScale,
        scaleSpan: scaleSpan,
      });
    }
    addItem(logoEl, logoInk, top + logoH / 2, logoRect, 1 / logoScale, 0.62);
    addItem(nameEl, nameInk, nameTop + nameH / 2, nameRect, 1 / nameScale, 1);
    if (tagEl && tagInk) addItem(tagEl, tagInk, tagTop + tagH / 2, tagRect, 1 / tagScale, 1);

    logoEl.style.pointerEvents = 'auto';
    logoEl.setAttribute('role', 'link');
    logoEl.setAttribute('aria-label', '查看全部文章');
    logoEl.addEventListener('click', function (event) {
      event.stopPropagation();
      var posts = document.getElementById('home-posts');
      if (posts) {
        posts.scrollIntoView({
          behavior: prefersReducedMotion() ? 'auto' : 'smooth',
          block: 'start'
        });
      } else {
        window.scrollTo({ top: 0, behavior: prefersReducedMotion() ? 'auto' : 'smooth' });
      }
    });
    root.addEventListener('click', function () {
      window.scrollTo({ top: 0, behavior: prefersReducedMotion() ? 'auto' : 'smooth' });
    });
    root.style.visibility = '';
    document.body.classList.add('hero-motion');
    setHeroBrandInteractive(false);

    heroMorph = {
      root: root,
      items: items,
      distance: clampNumber(vh * 0.6, 380, 620),
      vw: vw,
      vh: vh,
      dpr: dpr,
      ring: hero.querySelector('.home-hero-ring'),
      done: null,
      nav: null,
      lastRaw: -1,
    };
    updateHeroMorph();
  }

  function updateHeroMorph() {
    var morph = heroMorph;
    if (!morph) return;
    var raw = clampNumber(heroScrollTop() / morph.distance, 0, 1);
    if (raw === morph.lastRaw) return;
    morph.lastRaw = raw;

    // Hold the stacked hero composition for the first slice of the scroll so
    // the three clones shrink as one group before converging onto the header.
    // Without this the logo and title pass through each other while still
    // large, which reads as a collision on tall mobile screens.
    var travel = clampNumber((raw - 0.15) / 0.85, 0, 1);
    var eased = travel * travel * (3 - 2 * travel);
    var items = morph.items;
    for (var i = 0; i < items.length; i += 1) {
      var item = items[i];
      var scaleRaw = item.scaleSpan === 1 ? raw : clampNumber(raw / item.scaleSpan, 0, 1);
      var scaleEased = scaleRaw * scaleRaw * (3 - 2 * scaleRaw);
      var scale = 1 + (item.endScale - 1) * scaleEased;
      // Stay centered while the clone is still hero-sized, then glide into
      // the header position once it has mostly shrunk. Finish the horizontal
      // move before the final vertical approach so the three clones never
      // cross through one another.
      var moveRaw = clampNumber((raw - 0.45) / 0.25, 0, 1);
      var moveEased = moveRaw * moveRaw * (3 - 2 * moveRaw);
      var centered = (morph.vw - item.w * scale) / 2;
      var inkX = centered + (item.targetLeft - centered) * moveEased;
      var inkY = item.heroCenterY + (item.targetCenterY - item.heroCenterY) * eased;
      var tx = inkX - item.ox * scale;
      var ty = inkY - (item.h * scale) / 2 - item.oy * scale;
      // Snap only the vertical resting endpoints to the device pixel grid so
      // large hero glyphs stay sharp without quantizing the animation itself.
      // Horizontal placement stays fractional so every item shares the exact
      // same optical center instead of rounding to different pixel columns.
      if (raw === 0 || raw === 1) {
        ty = Math.round(ty * morph.dpr) / morph.dpr;
      }
      item.el.style.transform = 'translate3d(' + tx.toFixed(3) + 'px,' + ty.toFixed(3) + 'px,0) scale(' + scale.toFixed(4) + ')';
    }

    var ring = morph.ring;
    if (ring) {
      ring.style.transform = 'translate3d(-50%,-50%,0) scale(' + (1 + raw * 0.22).toFixed(4) + ')';
      ring.style.opacity = (0.7 - raw * 0.5).toFixed(3);
    }

    var done = morph.done;
    if (raw >= 0.999) done = true;
    else if (done && raw <= 0.985) done = false;
    if (done === null) done = false;
    if (done !== morph.done) {
      morph.done = done;
      document.body.classList.toggle('hero-done', done);
      setHeroBrandInteractive(done);
    }

    var nav = morph.nav;
    if (raw >= 0.972) nav = true;
    else if (nav && raw <= 0.938) nav = false;
    if (nav === null) nav = false;
    if (nav !== morph.nav) {
      morph.nav = nav;
      document.body.classList.toggle('hero-nav', nav);
      if (menuToggle) menuToggle.tabIndex = nav ? 0 : -1;
      if (!nav) {
        var active = document.activeElement;
        closeMenu();
        if (active && (active === menuToggle || (primaryNav && primaryNav.contains(active)))) {
          active.blur();
        }
      }
    }
  }

  function updateHeaderState() {
    if (!headerEl) return;
    var scrolled = heroScrollTop() > 4;
    if (headerEl.classList.contains('is-scrolled') !== scrolled) {
      headerEl.classList.toggle('is-scrolled', scrolled);
    }
  }

  function requestScrollFrame() {
    if (heroFrame !== null) return;
    heroFrame = window.requestAnimationFrame(function () {
      heroFrame = null;
      updateHeaderState();
      updateHeroMorph();
    });
  }

  function onHeroResize() {
    if (!heroMorph) return;
    var view = heroViewportSize();
    var widthChanged = Math.abs(view.width - heroMorph.vw) >= 0.5;
    var heightChanged = Math.abs(view.height - heroMorph.vh) >= 0.5;
    if (!widthChanged && !heightChanged) return;
    // Mobile browser chrome (address bar) changes only the visual height
    // while scrolling. Rebuilding the morph then thrashes layout mid-gesture;
    // the 100svh-based hero already stays put, so keep the current targets.
    if (!widthChanged && heroIsCoarsePointer()) return;
    var delay = widthChanged ? 80 : 160;
    if (heroResizeTimer !== null) window.clearTimeout(heroResizeTimer);
    heroResizeTimer = window.setTimeout(function () {
      heroResizeTimer = null;
      if (!heroMorph) return;
      mountHeroMorph();
    }, delay);
  }

  function setupScrollEffects() {
    updateHeaderState();
    window.addEventListener('scroll', requestScrollFrame, { passive: true });
    window.addEventListener('resize', onHeroResize, { passive: true });
  }

  function setupBackToTop() {
    var button = document.getElementById('back-to-top');
    if (!button) return;
    var threshold = 360;
    var ticking = false;
    function sync() {
      ticking = false;
      var top = window.scrollY || document.documentElement.scrollTop || 0;
      button.hidden = top <= threshold;
    }
    function requestSync() {
      if (ticking) return;
      ticking = true;
      window.requestAnimationFrame(sync);
    }
    window.addEventListener('scroll', requestSync, { passive: true });
    window.addEventListener('resize', requestSync, { passive: true });
    button.addEventListener('click', function () {
      window.scrollTo({ top: 0, left: 0, behavior: prefersReducedMotion() ? 'auto' : 'smooth' });
    });
    sync();
  }

  // The server renders the hero once for first-paint crawlers and no-JS
  // visitors. Here we either take over with the scroll morph or drop the hero
  // for returning visitors so the article list starts at the top immediately.
  function initServerHero() {
    var hero = document.getElementById('home-hero');
    if (!hero || state.heroSeen) {
      clearHeroMorph();
      if (hero && hero.parentNode) hero.parentNode.removeChild(hero);
      document.body.classList.remove(
        'has-hero', 'hero-motion', 'hero-done', 'hero-nav', 'hero-static', 'hero-pending'
      );
      document.documentElement.classList.remove('hero-first-pending');
      rememberHeroSeen();
      return;
    }
    document.body.classList.remove('hero-pending');
    document.documentElement.classList.remove('hero-first-pending');
    if (prefersReducedMotion() || document.documentElement.classList.contains('hero-reduced')) {
      clearHeroMorph();
      document.documentElement.classList.add('hero-reduced', 'hero-static');
      document.body.classList.add('hero-static');
      document.body.classList.remove('hero-motion', 'hero-done', 'hero-nav');
      rememberHeroSeen();
      return;
    }
    document.documentElement.classList.remove('hero-static');
    document.body.classList.add('has-hero');
    document.body.classList.remove('hero-static');
    mountHeroMorph();
    if (!heroMorph) {
      // Mount failed (for example a malformed custom header): keep the visible
      // static hero instead of leaving the real header brand hidden.
      document.documentElement.classList.add('hero-static');
      document.body.classList.add('hero-static');
      document.body.classList.remove('hero-motion', 'hero-done', 'hero-nav');
      resetHeroNavState();
    }
    rememberHeroSeen();
  }

  /* ---------- 文章页 ---------- */

  function copyToClipboard(text, button) {
    function done(ok) {
      if (!button) return;
      var original = button.getAttribute('data-label') || button.textContent || '复制';
      button.setAttribute('data-label', original);
      button.textContent = ok ? '已复制' : '复制失败';
      button.classList.toggle('is-copied', ok);
      window.setTimeout(function () {
        button.textContent = original;
        button.classList.remove('is-copied');
      }, 1600);
    }
    function legacyCopy() {
      var area = document.createElement('textarea');
      area.value = text;
      area.setAttribute('readonly', '');
      area.style.position = 'fixed';
      area.style.opacity = '0';
      document.body.append(area);
      area.select();
      var ok = false;
      try { ok = document.execCommand('copy'); } catch (err) { ok = false; }
      area.remove();
      return ok;
    }
    if (navigator.clipboard && window.isSecureContext) {
      navigator.clipboard.writeText(text).then(function () { done(true); }, function () { done(legacyCopy()); });
      return;
    }
    done(legacyCopy());
  }

  var lightboxState = null;

  function closeLightbox() {
    if (!lightboxState) return;
    var scrollY = lightboxState.scrollY || 0;
    lightboxState.overlay.remove();
    document.body.classList.remove('lightbox-open');
    document.body.style.top = '';
    document.body.style.left = '';
    document.body.style.right = '';
    document.body.style.width = '';
    document.body.style.paddingRight = '';
    document.removeEventListener('keydown', onLightboxKey);
    lightboxState = null;
    // Page-level smooth scrolling would animate the restore and can leave the
    // reader at the wrong offset when they close and immediately scroll.
    var root = document.documentElement;
    var behavior = root.style.scrollBehavior;
    root.style.scrollBehavior = 'auto';
    window.scrollTo(0, scrollY);
    root.style.scrollBehavior = behavior;
  }

  function setLightboxZoom(zoomed) {
    if (!lightboxState) return;
    lightboxState.zoomed = Boolean(zoomed);
    lightboxState.overlay.classList.toggle('is-zoomed', lightboxState.zoomed);
    lightboxState.zoom.textContent = lightboxState.zoomed ? '适应窗口' : '放大浏览';
    lightboxState.zoom.setAttribute('aria-pressed', lightboxState.zoomed ? 'true' : 'false');
    if (!lightboxState.zoomed) {
      lightboxState.stage.scrollTop = 0;
      lightboxState.stage.scrollLeft = 0;
    }
  }

  function onLightboxKey(event) {
    if (!lightboxState) return;
    if (event.key === 'Escape') closeLightbox();
    else if (event.key === 'ArrowLeft') moveLightbox(-1);
    else if (event.key === 'ArrowRight') moveLightbox(1);
    else if (event.key === 'z' || event.key === '0') {
      event.preventDefault();
      setLightboxZoom(!lightboxState.zoomed);
    }
  }

  function renderLightbox() {
    if (!lightboxState) return;
    var items = lightboxState.items;
    var index = lightboxState.index;
    var item = items[index];
    if (!item) return;
    setLightboxZoom(false);
    lightboxState.image.src = item.src;
    lightboxState.image.alt = item.alt || '';
    lightboxState.counter.textContent = String(index + 1) + ' / ' + String(items.length);
    lightboxState.prev.hidden = items.length < 2;
    lightboxState.next.hidden = items.length < 2;
  }

  function moveLightbox(delta) {
    if (!lightboxState) return;
    var length = lightboxState.items.length;
    if (length < 2) return;
    lightboxState.index = (lightboxState.index + delta + length) % length;
    renderLightbox();
  }

  function openLightbox(items, index) {
    if (!items || !items.length) return;
    closeLightbox();
    var scrollY = window.scrollY || window.pageYOffset || 0;
    var scrollbar = Math.max(0, window.innerWidth - document.documentElement.clientWidth);
    var overlay = el('div', 'lightbox');
    overlay.setAttribute('role', 'dialog');
    overlay.setAttribute('aria-modal', 'true');
    overlay.setAttribute('aria-label', '图片预览');
    var topbar = el('div', 'lightbox-topbar');
    var close = el('button', 'lightbox-close', '×');
    close.type = 'button';
    close.setAttribute('aria-label', '关闭图片预览');
    close.addEventListener('click', closeLightbox);
    topbar.append(close);
    var figure = el('figure', 'lightbox-figure');
    var image = document.createElement('img');
    image.className = 'lightbox-image';
    image.decoding = 'async';
    image.draggable = false;
    figure.append(image);
    var toolbar = el('div', 'lightbox-toolbar');
    var counter = el('p', 'lightbox-counter');
    var prev = el('button', 'lightbox-nav lightbox-nav--prev', '‹');
    prev.type = 'button';
    prev.setAttribute('aria-label', '上一张');
    prev.addEventListener('click', function () { moveLightbox(-1); });
    var next = el('button', 'lightbox-nav lightbox-nav--next', '›');
    next.type = 'button';
    next.setAttribute('aria-label', '下一张');
    next.addEventListener('click', function () { moveLightbox(1); });
    var zoom = el('button', 'lightbox-zoom', '放大浏览');
    zoom.type = 'button';
    zoom.setAttribute('aria-label', '切换放大浏览');
    zoom.setAttribute('aria-pressed', 'false');
    zoom.addEventListener('click', function () { setLightboxZoom(!lightboxState.zoomed); });
    toolbar.append(prev, counter, next, zoom);
    overlay.append(topbar, figure, toolbar);
    overlay.addEventListener('click', function (event) {
      if (event.target === overlay || (event.target === figure && !lightboxState.zoomed)) closeLightbox();
    });
    image.addEventListener('dblclick', function (event) {
      if (!lightboxState) return;
      event.preventDefault();
      setLightboxZoom(!lightboxState.zoomed);
    });
    var drag = null;
    figure.addEventListener('pointerdown', function (event) {
      if (!lightboxState || !lightboxState.zoomed || event.pointerType !== 'mouse') return;
      drag = { x: event.clientX, y: event.clientY, left: figure.scrollLeft, top: figure.scrollTop };
      figure.classList.add('is-dragging');
      figure.setPointerCapture(event.pointerId);
      event.preventDefault();
    });
    figure.addEventListener('pointermove', function (event) {
      if (!drag) return;
      figure.scrollLeft = drag.left - (event.clientX - drag.x);
      figure.scrollTop = drag.top - (event.clientY - drag.y);
    });
    function endDrag(event) {
      if (!drag) return;
      drag = null;
      figure.classList.remove('is-dragging');
      if (event.pointerId !== undefined && figure.hasPointerCapture(event.pointerId)) {
        figure.releasePointerCapture(event.pointerId);
      }
    }
    figure.addEventListener('pointerup', endDrag);
    figure.addEventListener('pointercancel', endDrag);
    document.body.append(overlay);
    document.body.style.top = '-' + scrollY + 'px';
    if (scrollbar > 0) document.body.style.paddingRight = scrollbar + 'px';
    document.body.classList.add('lightbox-open');
    document.addEventListener('keydown', onLightboxKey);
    lightboxState = {
      overlay: overlay, image: image, stage: figure, counter: counter, prev: prev, next: next,
      zoom: zoom, zoomed: false, scrollY: scrollY, items: items,
      index: Math.max(0, Math.min(index || 0, items.length - 1)),
    };
    renderLightbox();
    close.focus({ preventScroll: true });
  }

  function setupLightbox() {
    document.addEventListener('click', function (event) {
      var img = event.target && event.target.closest ? event.target.closest('img') : null;
      if (!img) return;
      var holder = img.closest('.prose, .moment-images');
      if (!holder) return;
      var link = img.closest('a');
      if (link) {
        var href = link.getAttribute('href') || '';
        if (link.classList.contains('moment-image-link') || /\.(png|jpe?g|webp|gif|avif|svg)(\?|$)/i.test(href)) event.preventDefault();
      }
      var images = holder.querySelectorAll('img');
      var items = [];
      var index = 0;
      Array.prototype.forEach.call(images, function (item) {
        if (!item.src || item.classList.contains('img-error')) return;
        if (item === img) index = items.length;
        items.push({ src: item.currentSrc || item.src, alt: item.alt || '' });
      });
      if (!items.length) return;
      openLightbox(items, index);
    });
  }

  function enhanceContent(root) {
    if (!root) return;
    root.classList.add('rich-content');
    var images = root.querySelectorAll('img');
    Array.prototype.forEach.call(images, function (img) {
      img.setAttribute('loading', 'lazy');
      img.setAttribute('decoding', 'async');
      img.addEventListener('error', function () {
        img.classList.add('img-error');
      }, { once: true });
    });
    Array.prototype.forEach.call(root.querySelectorAll('pre'), function (pre) {
      if (pre.querySelector('.code-copy')) return;
      var code = pre.querySelector('code');
      if (!code) return;
      pre.classList.add('has-code-copy');
      var button = el('button', 'code-copy', '复制');
      button.type = 'button';
      button.setAttribute('aria-label', '复制代码');
      button.addEventListener('click', function () {
        copyToClipboard(code.innerText || code.textContent || '', button);
      });
      pre.append(button);
    });
    if (window.MoteMarkdown) window.MoteMarkdown.enhance(root);
  }

  function articleMetaItem(text) {
    return el('span', 'meta-item', text);
  }

  async function renderPost(route, ctx) {
    var payload;
    try {
      payload = await apiFetch('/posts/' + encodeURIComponent(route.slug || ''), { signal: ctx.signal });
    } catch (err) {
      if (err && err.name === 'AbortError') return;
      if (!isCurrent(ctx)) return;
      if (err && err.status === 404) {
        renderMissing('文章不存在', '这篇文章可能已被删除，或者链接有误。');
        return;
      }
      throw err;
    }
    if (!isCurrent(ctx)) return;

    var post = payload.data || {};
    var meta = payload.meta || {};
    var commentsEnabled = meta.comments_enabled === true && post.allow_comments === true;

    var article = el('article', 'article-shell');
    var header = el('header', 'article-header');
    var kicker = el('div', 'article-kicker');
    if (post.category) {
      var categoryLink = el('a', null, post.category.name || post.category.slug || '未分类');
      categoryLink.href = '/category/' + encodeURIComponent(post.category.slug || '');
      kicker.append(categoryLink);
    } else {
      kicker.append(el('span', null, '文章'));
    }
    if (post.pinned) kicker.append(el('span', 'badge badge-pinned', '置顶'));
    header.append(kicker);

    header.append(el('h1', 'article-title', post.title || '未命名文章'));

    var metaRow = el('div', 'article-meta');
    if (post.published_at) {
      var timeWrap = el('span', 'meta-item');
      timeWrap.append(makeTime(post.published_at));
      metaRow.append(timeWrap);
    }
    var minutes = Number(post.reading_minutes) > 0 ? Number(post.reading_minutes) : 1;
    metaRow.append(articleMetaItem(minutes + ' 分钟阅读'));
    metaRow.append(articleMetaItem(formatNumber(post.views) + ' 次浏览'));
    if (commentsEnabled && Number(meta.comments_count) > 0) {
      metaRow.append(articleMetaItem(formatNumber(meta.comments_count) + ' 条评论'));
    }
    header.append(metaRow);

    if (Array.isArray(post.tags) && post.tags.length) {
      var tags = el('ul', 'tag-list article-tags');
      post.tags.forEach(function (tag) {
        var tagItem = el('li');
        var tagLink = el('a', 'tag', '#' + (tag.name || tag.slug || ''));
        tagLink.href = '/tag/' + encodeURIComponent(tag.slug || '');
        tagItem.append(tagLink);
        tags.append(tagItem);
      });
      header.append(tags);
    }
    article.append(header);

    var prose = el('div', 'prose');

    if (post.locked) {
      var lockPanel = el('section', 'post-lock');
      lockPanel.append(el('p', 'post-lock-kicker', '受保护的文章'));
      lockPanel.append(el('h2', 'post-lock-title', '输入访问口令'));
      lockPanel.append(el('p', 'post-lock-hint',
        post.enc_hint ? '提示：' + post.enc_hint : '这篇文章需要口令才能阅读。'));
      var lockForm = el('form', 'post-lock-form');
      var lockInput = el('input', 'post-lock-input');
      lockInput.type = 'password';
      lockInput.name = 'password';
      lockInput.autocomplete = 'current-password';
      lockInput.placeholder = '访问口令';
      lockInput.required = true;
      lockInput.setAttribute('aria-label', '访问口令');
      var lockButton = el('button', 'button post-lock-primary', '解锁阅读');
      lockButton.type = 'submit';
      var lockError = el('p', 'post-lock-error');
      lockError.hidden = true;
      lockError.setAttribute('role', 'alert');
      lockForm.append(lockInput, lockButton);
      lockPanel.append(lockForm, lockError);
      article.append(lockPanel);

      lockForm.addEventListener('submit', async function (event) {
        event.preventDefault();
        lockError.hidden = true;
        if (!lockInput.value) {
          lockError.textContent = '请输入访问口令。';
          lockError.hidden = false;
          lockInput.focus();
          return;
        }
        lockButton.disabled = true;
        lockButton.textContent = '解锁中…';
        try {
          var res = await apiFetch('/posts/' + encodeURIComponent(post.slug || '') + '/unlock', {
            method: 'POST',
            body: { password: lockInput.value }
          });
          var data = (res && res.data) || {};
          prose.innerHTML = typeof data.content_html === 'string' ? data.content_html : '';
          if (!prose.textContent.trim() && !prose.querySelector('img, video, iframe, table, pre')) {
            prose.append(el('p', null, '这篇文章暂时没有正文内容。'));
          }
          enhanceContent(prose);
          lockPanel.replaceWith(prose);
          post.locked = false;
        } catch (err) {
          lockError.textContent = err && err.message ? err.message : '口令错误，请重试。';
          lockError.hidden = false;
          lockInput.select();
          lockButton.disabled = false;
          lockButton.textContent = '解锁阅读';
        }
      });
      window.setTimeout(function () { lockInput.focus(); }, 30);
    } else {
      prose.innerHTML = typeof post.content_html === 'string' ? post.content_html : '';
      if (!prose.textContent.trim() && !prose.querySelector('img, video, iframe, table, pre')) {
        prose.append(el('p', null, '这篇文章暂时没有正文内容。'));
      }
      enhanceContent(prose);
      article.append(prose);
    }

    var container = el('div', 'container');
    container.append(article);
    mainEl.replaceChildren(container);

    var description = post.locked
      ? (post.enc_hint ? '受保护的文章：' + post.enc_hint : '这是一篇受保护的文章。')
      : (post.excerpt || plainText(post.content_html, 160) || siteDescription());
    setPageMeta(post.title || '文章', truncateChars(description, 180));

    if (post.allow_comments && meta.comments_enabled !== false) {
      initComments(article, post, meta, ctx);
    }
  }

  /* ---------- 独立页面 ---------- */

  async function renderPageView(route, ctx) {
    var payload;
    try {
      payload = await apiFetch('/pages/' + encodeURIComponent(route.slug || ''), { signal: ctx.signal });
    } catch (err) {
      if (err && err.name === 'AbortError') return;
      if (!isCurrent(ctx)) return;
      if (err && err.status === 404) {
        renderMissing('页面不存在', '这个页面可能已被删除，或者链接有误。');
        return;
      }
      throw err;
    }
    if (!isCurrent(ctx)) return;

    var page = payload.data || {};
    var article = el('article', 'article-shell');
    var header = el('header', 'article-header');
    header.append(el('div', 'article-kicker', '独立页面'));
    header.append(el('h1', 'article-title', page.title || '未命名页面'));

    var metaRow = el('div', 'article-meta');
    var stamp = page.updated_at || page.created_at;
    if (stamp) {
      var timeWrap = el('span', 'meta-item');
      timeWrap.append(makeTime(stamp));
      metaRow.append(timeWrap);
    }
    header.append(metaRow);
    article.append(header);

    var prose = el('div', 'prose');
    prose.innerHTML = typeof page.content_html === 'string' ? page.content_html : '';
    if (!prose.textContent.trim() && !prose.querySelector('img, video, iframe, table, pre')) {
      prose.append(el('p', null, '这个页面暂时没有内容。'));
    }
    enhanceContent(prose);
    article.append(prose);

    var container = el('div', 'container');
    container.append(article);
    mainEl.replaceChildren(container);

    var description = plainText(page.content_html, 160) || siteDescription();
    setPageMeta(page.title || '页面', truncateChars(description, 180));
  }

  /* ---------- 评论 ---------- */

  function commentsSkeleton() {
    var wrap = el('div', 'comments-loading');
    wrap.setAttribute('aria-hidden', 'true');
    for (var i = 0; i < 3; i += 1) {
      var row = el('div', 'comment');
      var avatar = el('div', 'skeleton');
      avatar.style.width = '36px';
      avatar.style.height = '36px';
      avatar.style.flex = '0 0 36px';
      avatar.style.borderRadius = '50%';
      var body = el('div', 'comment-main');
      var head = el('div', 'skeleton sk-line');
      head.style.width = '120px';
      var lineOne = el('div', 'skeleton sk-line');
      lineOne.style.width = '92%';
      var lineTwo = el('div', 'skeleton sk-line');
      lineTwo.style.width = '64%';
      lineTwo.style.marginBottom = '0';
      body.append(head, lineOne, lineTwo);
      row.append(avatar, body);
      wrap.append(row);
    }
    return wrap;
  }

  function buildCommentTree(comments) {
    var nodes = {};
    comments.forEach(function (comment) {
      nodes[String(comment.id)] = { comment: comment, children: [] };
    });
    var roots = [];
    comments.forEach(function (comment) {
      var node = nodes[String(comment.id)];
      var parentId = comment.parent_id;
      if (parentId !== null && parentId !== undefined && nodes[String(parentId)]) {
        nodes[String(parentId)].children.push(node);
      } else {
        roots.push(node);
      }
    });
    return roots;
  }

  function ownerBadge() {
    var badge = el('span', 'owner-badge');
    badge.setAttribute('role', 'img');
    badge.setAttribute('aria-label', '站长');
    badge.innerHTML = '<svg viewBox="0 0 1024 1024" aria-hidden="true" focusable="false">' +
      '<path fill="currentColor" d="M820.9408 624.7936l80.5376-80.5376a44.0064 44.0064 0 0 0 0-62.2592l-80.5376-80.5376a44.06784 44.06784 0 0 1-12.9024-31.1296V256.512a44.032 44.032 0 0 0-44.032-44.032h-113.8688c-11.6736 0-22.8864-4.6592-31.1296-12.9024l-80.5376-80.5376a44.0064 44.0064 0 0 0-62.2592 0L395.776 199.6288a44.06784 44.06784 0 0 1-31.1296 12.9024H250.7776a44.032 44.032 0 0 0-44.032 44.032v113.8688c0 11.6736-4.6592 22.8864-12.9024 31.1296L113.3568 482.048a44.0064 44.0064 0 0 0 0 62.2592l80.5376 80.5376a44.06784 44.06784 0 0 1 12.9024 31.1296v113.8688a44.032 44.032 0 0 0 44.032 44.032h113.8688c11.6736 0 22.8864 4.6592 31.1296 12.9024l80.5376 80.5376a44.0064 44.0064 0 0 0 62.2592 0l80.5376-80.5376a44.06784 44.06784 0 0 1 31.1296-12.9024h113.8688a44.032 44.032 0 0 0 44.032-44.032v-113.8688a43.3152 43.3152 0 0 1 12.7488-31.1808z"/>' +
      '<path class="owner-badge-check" d="M479.3344 634.624h-0.1024c-12.1856-0.0512-23.9104-5.12-32.3072-13.9264l-89.9584-94.6176a20.52608 20.52608 0 0 1 0.7168-28.9792 20.52608 20.52608 0 0 1 28.9792 0.7168l89.9584 94.6176c0.9216 0.9728 1.9968 1.1776 2.7136 1.1776 0.5632-0.1024 1.792-0.2048 2.7648-1.1776l167.5776-174.2848a20.52096 20.52096 0 0 1 28.9792-0.5632 20.52096 20.52096 0 0 1 0.5632 28.9792l-167.5776 174.2848a44.85632 44.85632 0 0 1-32.3072 13.7728z"/>' +
      '</svg>';
    return badge;
  }

  function commentNode(node, formApi) {
    var comment = node.comment || {};
    var item = el('li', 'comment');
    var name = comment.name || '访客';
    if (comment.is_owner) item.classList.add('comment-owner');
    var avatar = el('span', 'comment-avatar tone-' + toneFor(name), initialOf(name));
    avatar.setAttribute('aria-hidden', 'true');

    var main = el('div', 'comment-main');
    var head = el('div', 'comment-head');
    var author = el('span', 'comment-author');
    author.append(el('span', 'comment-name', name));
    if (comment.is_owner) author.append(ownerBadge());
    head.append(author);
    var time = el('time', 'comment-time', formatDateTime(comment.created_at));
    var iso = isoDate(comment.created_at);
    if (iso) time.setAttribute('datetime', iso);
    head.append(time);
    main.append(head);

    main.append(el('div', 'comment-text', comment.content || ''));

    if (formApi && comment.id !== undefined) {
      var actions = el('div', 'comment-actions');
      var reply = el('button', 'reply-button', '回复');
      reply.type = 'button';
      reply.setAttribute('aria-label', '回复 ' + name);
      reply.addEventListener('click', function () {
        formApi.replyTo(comment);
      });
      actions.append(reply);
      main.append(actions);
    }

    item.append(avatar, main);

    if (node.children && node.children.length) {
      var children = el('ol', 'comment-children');
      node.children.forEach(function (child) {
        children.append(commentNode(child, formApi));
      });
      main.append(children);
    }
    return item;
  }

  function renderCommentsInto(container, comments, formApi) {
    container.replaceChildren();
    if (!comments.length) {
      container.append(el('div', 'comment-empty', '还没有评论，来说两句吧。'));
      return;
    }
    var roots = buildCommentTree(comments);
    var list = el('ol', 'comment-list');
    roots.forEach(function (node) {
      list.append(commentNode(node, formApi));
    });
    container.append(list);
  }

  var commentFormSeq = 0;

  var turnstileScriptPromise = null;
  function loadTurnstileScript() {
    if (window.turnstile && typeof window.turnstile.render === 'function') {
      return Promise.resolve(window.turnstile);
    }
    if (turnstileScriptPromise) return turnstileScriptPromise;
    turnstileScriptPromise = new Promise(function (resolve, reject) {
      function fail() {
        turnstileScriptPromise = null;
        var stale = document.querySelector('script[data-mote-turnstile]');
        if (stale && stale.parentNode) stale.parentNode.removeChild(stale);
        reject(new Error('Turnstile 加载失败'));
      }
      function ready() {
        if (window.turnstile && typeof window.turnstile.render === 'function') resolve(window.turnstile);
        else fail();
      }
      var script = document.querySelector('script[data-mote-turnstile]');
      if (script) {
        script.addEventListener('load', ready, { once: true });
        script.addEventListener('error', fail, { once: true });
        if (window.turnstile) ready();
        return;
      }
      script = document.createElement('script');
      script.src = 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit';
      script.async = true;
      script.defer = true;
      script.setAttribute('data-mote-turnstile', '1');
      script.addEventListener('load', ready, { once: true });
      script.addEventListener('error', fail, { once: true });
      document.head.appendChild(script);
    });
    return turnstileScriptPromise;
  }

  var captchaCardSeq = 0;

  function turnstileMarkNode() {
    var mark = el('span', 'turnstile-mark');
    mark.setAttribute('aria-hidden', 'true');
    mark.innerHTML = '<svg viewBox="0 0 24 24" focusable="false"><path d="M16.5088 16.8447c.1475-.5068.0908-.9707-.1553-1.3154-.2246-.3164-.6045-.499-1.0615-.5205l-8.6592-.1123a.1559.1559 0 0 1-.1333-.0713c-.0283-.042-.0351-.0986-.021-.1553.0278-.084.1123-.1484.2036-.1562l8.7359-.1123c1.0351-.0489 2.1601-.8868 2.5537-1.9136l.499-1.3013c.0215-.0561.0293-.1128.0147-.168-.5625-2.5463-2.835-4.4453-5.5499-4.4453-2.5039 0-4.6284 1.6177-5.3876 3.8614-.4927-.3658-1.1187-.5625-1.794-.499-1.2026.119-2.1665 1.083-2.2861 2.2856-.0283.31-.0069.6128.0635.894C1.5683 13.171 0 14.7754 0 16.752c0 .1748.0142.3515.0352.5273.0141.083.0844.1475.1689.1475h15.9814c.0909 0 .1758-.0645.2032-.1553l.12-.4268zm2.7568-5.5634c-.0771 0-.1611 0-.2383.0112-.0566 0-.1054.0415-.127.0976l-.3378 1.1744c-.1475.5068-.0918.9707.1543 1.3164.2256.3164.6055.498 1.0625.5195l1.8437.1133c.0557 0 .1055.0263.1329.0703.0283.043.0351.1074.0214.1562-.0283.084-.1132.1485-.204.1553l-1.921.1123c-1.041.0488-2.1582.8867-2.5527 1.914l-.1406.3585c-.0283.0713.0215.1416.0986.1416h6.5977c.0771 0 .1474-.0489.169-.126.1122-.4082.1757-.837.1757-1.2803 0-2.6025-2.125-4.727-4.7344-4.727"/></svg>';
    return mark;
  }

  function turnstileCheckIcon(className) {
    var ns = 'http://www.w3.org/2000/svg';
    var svg = document.createElementNS(ns, 'svg');
    svg.setAttribute('class', className || 'turnstile-check');
    svg.setAttribute('viewBox', '0 0 20 20');
    svg.setAttribute('aria-hidden', 'true');
    var path = document.createElementNS(ns, 'path');
    path.setAttribute('d', 'M4.5 10.4l3.6 3.6 7.4-8');
    path.setAttribute('fill', 'none');
    path.setAttribute('stroke', 'currentColor');
    path.setAttribute('stroke-width', '2');
    path.setAttribute('stroke-linecap', 'round');
    path.setAttribute('stroke-linejoin', 'round');
    svg.append(path);
    return svg;
  }

  // Renders a branded security card backed by Cloudflare Turnstile's invisible
  // challenge: the widget is mounted off-screen with execution:"execute" and
  // only runs when the visitor clicks the card button, so Cloudflare's badge
  // never appears. `reset()` returns the card to idle after a submission.
  function createTurnstileChallenge(container, sitekey, errorNode, options) {
    options = options || {};
    var IDLE_TEXT = '点击右侧方框完成安全验证';
    var widgetId = null;
    var widgetReady = false;
    var preparing = false;
    var pendingExecute = false;
    var token = '';
    var state = 'idle';
    var destroyed = false;
    var statusId = 'turnstile-status-' + (++captchaCardSeq);

    var card = el('div', 'turnstile-card');
    card.tabIndex = -1;
    card.setAttribute('data-turnstile-state', 'idle');
    card.setAttribute('aria-describedby', statusId);
    var meta = el('div', 'turnstile-meta');
    var title = el('span', 'turnstile-title', '安全验证');
    var status = el('span', 'turnstile-status', IDLE_TEXT);
    status.id = statusId;
    status.setAttribute('role', 'status');
    status.setAttribute('aria-live', 'polite');
    meta.append(title, status);

    var indicator = el('span', 'turnstile-indicator');
    indicator.setAttribute('aria-hidden', 'true');
    indicator.append(el('span', 'turnstile-spinner'), turnstileCheckIcon());

    var action = el('button', 'turnstile-action');
    action.type = 'button';
    action.setAttribute('aria-label', '勾选完成安全验证');
    action.addEventListener('click', function () { trigger(); });

    var retry = el('button', 'turnstile-retry', '重试');
    retry.type = 'button';
    retry.hidden = true;
    retry.addEventListener('click', function () { restart(); });

    // Keep the widget mounted (so Turnstile can run invisible challenges) but
    // completely out of the layout and accessibility tree.
    var widgetSlot = el('div', 'turnstile-widget');
    widgetSlot.setAttribute('aria-hidden', 'true');
    widgetSlot.inert = true;
    card.append(turnstileMarkNode(), meta, indicator, action, retry, widgetSlot);
    container.replaceChildren(card);

    function setError(message) {
      if (errorNode) errorNode.textContent = message || '';
    }

    function setState(next, message) {
      state = next;
      card.setAttribute('data-turnstile-state', next);
      if (message) status.textContent = message;
      action.hidden = next !== 'idle' || !sitekey;
      retry.hidden = next !== 'error' || !sitekey;
    }

    function fail(message, hideRetry) {
      pendingExecute = false;
      token = '';
      setError('');
      setState('error', message);
      if (hideRetry) retry.hidden = true;
    }

    function clearWidget() {
      if (widgetId !== null && window.turnstile && typeof window.turnstile.remove === 'function') {
        try { window.turnstile.remove(widgetId); } catch (err) { /* ignore */ }
      }
      widgetId = null;
      widgetReady = false;
      widgetSlot.replaceChildren();
    }

    function onSuccess(value) {
      if (destroyed || state !== 'loading') return;
      token = value || '';
      pendingExecute = false;
      if (!token) {
        fail('安全验证未通过，请点击重试。');
        return;
      }
      setError('');
      setState('success', '验证已通过，可以继续提交。');
    }

    function onExpired() {
      if (destroyed) return;
      token = '';
      pendingExecute = false;
      if (state === 'loading') return;
      setError('');
      setState('idle', '验证已过期，请重新点击验证。');
    }

    function onTimeout() {
      if (destroyed || state !== 'loading') return;
      fail('验证超时，请点击重试。');
    }

    function onError() {
      if (destroyed) return;
      if (state === 'loading') {
        fail('安全验证未通过，请点击重试。');
      } else if (state === 'idle') {
        fail('安全验证加载失败，请点击重试。');
      }
    }

    function onUnsupported() {
      if (destroyed) return;
      fail('当前浏览器不支持安全验证，请更换浏览器。', true);
    }

    function onInteractive() {
      if (destroyed || state !== 'loading') return;
      // Invisible widgets never require interaction. If Cloudflare asks for a
      // visible challenge (e.g. a managed widget or a local interactive test
      // key), fail without revealing the widget.
      fail('当前环境未通过自动验证，请稍后重试。');
      setTimeout(function () {
        if (destroyed || widgetId === null || !window.turnstile || typeof window.turnstile.reset !== 'function') return;
        try { window.turnstile.reset(widgetId); } catch (err) { /* ignore */ }
      }, 0);
    }

    function prepare() {
      if (destroyed || widgetReady || preparing) return;
      if (!sitekey) {
        fail('安全验证暂不可用，请稍后再试。', true);
        return;
      }
      preparing = true;
      loadTurnstileScript().then(function (turnstile) {
        preparing = false;
        if (destroyed || widgetReady) return;
        try {
          widgetId = turnstile.render(widgetSlot, {
            sitekey: sitekey,
            theme: effectiveTheme() === 'dark' ? 'dark' : 'light',
            size: 'flexible',
            appearance: 'interaction-only',
            execution: 'execute',
            language: 'zh-cn',
            'before-interactive-callback': onInteractive,
            callback: onSuccess,
            'expired-callback': onExpired,
            'timeout-callback': onTimeout,
            'error-callback': onError,
            'unsupported-callback': onUnsupported
          });
          widgetReady = true;
          if (pendingExecute) {
            pendingExecute = false;
            executeWidget();
          }
        } catch (err) {
          preparing = false;
          pendingExecute = false;
          fail('安全验证加载失败，请点击重试。');
        }
      }).catch(function () {
        preparing = false;
        pendingExecute = false;
        if (!destroyed) fail('安全验证加载失败，请点击重试。');
      });
    }

    function executeWidget() {
      if (destroyed || token || state !== 'loading') return;
      if (!widgetReady || widgetId === null) {
        pendingExecute = true;
        prepare();
        return;
      }
      if (!window.turnstile || typeof window.turnstile.execute !== 'function') {
        fail('安全验证加载失败，请点击重试。');
        return;
      }
      setError('');
      try {
        window.turnstile.execute(widgetId);
      } catch (err) {
        fail('安全验证未能启动，请点击重试。');
      }
    }

    function trigger() {
      if (destroyed || token || state === 'loading') return;
      if (!sitekey) {
        fail('安全验证暂不可用，请稍后再试。', true);
        return;
      }
      setError('');
      token = '';
      pendingExecute = true;
      setState('loading', '正在验证…');
      if (widgetReady) {
        pendingExecute = false;
        executeWidget();
      } else {
        prepare();
      }
    }

    function reset() {
      if (destroyed) return;
      token = '';
      pendingExecute = false;
      setError('');
      setState('idle', IDLE_TEXT);
      if (widgetReady && widgetId !== null) {
        if (window.turnstile && typeof window.turnstile.reset === 'function') {
          try {
            window.turnstile.reset(widgetId);
          } catch (err) {
            clearWidget();
            prepare();
          }
        }
      }
    }

    function restart() {
      if (destroyed) return;
      reset();
      trigger();
    }

    function remove() {
      destroyed = true;
      token = '';
      pendingExecute = false;
      clearWidget();
    }

    if (options.autoRender !== false) prepare();
    return {
      getToken: function () { return token; },
      getValidationMessage: function () {
        if (state === 'loading') return '安全验证进行中，请稍候。';
        if (state === 'error') return '安全验证未通过，请点击右侧按钮重试。';
        return '请先点击右侧方框完成安全验证。';
      },
      reset: reset,
      render: prepare,
      remove: remove,
      setError: setError,
      focus: function () {
        try { card.focus(); } catch (err) { /* ignore */ }
      },
      getFocusTarget: function () {
        if (state === 'error' && !retry.hidden) return retry;
        if (state === 'idle' && !action.hidden) return action;
        return card;
      }
    };
  }

  function createCommentForm(meta, post, ctx, handlers, submitPath) {
    var uid = 'comment-' + (++commentFormSeq);
    var wrap = el('div', 'comment-form-wrap');
    var title = el('h3', 'comment-form-title', '留下评论');
    var hint = el('p', 'comment-form-hint',
      meta.moderation_required
        ? '评论需要审核，通过后才会公开显示。邮箱选填，且不会公开。'
        : '友善交流，邮箱选填且不会公开。');
    wrap.append(title, hint);

    var form = el('form', 'comment-form');
    form.setAttribute('novalidate', '');
    wrap.append(form);

    var honey = el('div', 'hp-field');
    var honeyLabel = el('label', null, '网站');
    honeyLabel.setAttribute('for', uid + '-website');
    var honeyInput = el('input');
    honeyInput.id = uid + '-website';
    honeyInput.name = 'website';
    honeyInput.type = 'text';
    honeyInput.tabIndex = -1;
    honeyInput.autocomplete = 'off';
    honeyInput.setAttribute('aria-hidden', 'true');
    honey.append(honeyLabel, honeyInput);
    form.append(honey);

    var replyBanner = el('div', 'reply-banner');
    replyBanner.setAttribute('hidden', '');
    var replyText = el('span', 'reply-banner-text');
    var replyCancel = el('button', 'reply-cancel', '取消');
    replyCancel.type = 'button';
    replyBanner.append(replyText, replyCancel);
    form.append(replyBanner);

    var row = el('div', 'form-row');
    var nameField = el('div', 'form-field');
    var nameLabel = el('label', 'form-label', '昵称 ');
    nameLabel.setAttribute('for', uid + '-name');
    nameLabel.append(el('span', 'optional', '（必填）'));
    var nameInput = el('input', 'form-input');
    nameInput.id = uid + '-name';
    nameInput.name = 'name';
    nameInput.type = 'text';
    nameInput.maxLength = 40;
    nameInput.required = true;
    nameInput.autocomplete = 'nickname';
    nameInput.placeholder = '怎么称呼你？';
    var nameError = el('p', 'form-error');
    nameError.id = uid + '-name-error';
    nameError.setAttribute('aria-live', 'polite');
    nameInput.setAttribute('aria-describedby', uid + '-name-error');
    nameField.append(nameLabel, nameInput, nameError);

    var emailField = el('div', 'form-field');
    var emailLabel = el('label', 'form-label', '邮箱 ');
    emailLabel.setAttribute('for', uid + '-email');
    emailLabel.append(el('span', 'optional', '（选填，不公开）'));
    var emailInput = el('input', 'form-input');
    emailInput.id = uid + '-email';
    emailInput.name = 'email';
    emailInput.type = 'email';
    emailInput.maxLength = 160;
    emailInput.autocomplete = 'email';
    emailInput.placeholder = 'you@example.com';
    var emailError = el('p', 'form-error');
    emailError.id = uid + '-email-error';
    emailError.setAttribute('aria-live', 'polite');
    emailInput.setAttribute('aria-describedby', uid + '-email-error');
    emailField.append(emailLabel, emailInput, emailError);

    row.append(nameField, emailField);
    form.append(row);

    var contentField = el('div', 'form-field');
    var contentLabel = el('label', 'form-label', '评论内容 ');
    contentLabel.setAttribute('for', uid + '-content');
    contentLabel.append(el('span', 'optional', '（2–2000 字）'));
    var contentInput = el('textarea', 'form-textarea');
    contentInput.id = uid + '-content';
    contentInput.name = 'content';
    contentInput.required = true;
    contentInput.maxLength = 2000;
    contentInput.rows = 5;
    contentInput.placeholder = '写下你的想法…';
    var contentHint = el('p', 'form-hint', meta.moderation_required ? '提交后需等待审核。' : '支持纯文本，换行会保留。');
    var contentError = el('p', 'form-error');
    contentError.id = uid + '-content-error';
    contentError.setAttribute('aria-live', 'polite');
    contentInput.setAttribute('aria-describedby', uid + '-content-error ' + uid + '-content-hint');
    contentHint.id = uid + '-content-hint';
    contentField.append(contentLabel, contentInput, contentHint, contentError);
    form.append(contentField);

    var captchaEnabled = Boolean(meta.captcha_enabled);
    var captchaIsTurnstile = captchaEnabled && meta.captcha_type === 'turnstile' && Boolean(meta.captcha_sitekey);
    var captchaId = '';
    var captchaInput = null;
    var captchaQuestion = null;
    var captchaError = null;
    var captchaRefresh = null;
    var turnstileChallenge = null;
    function loadCaptcha() {
      if (!captchaEnabled || captchaIsTurnstile) return;
      captchaId = '';
      if (captchaQuestion) captchaQuestion.textContent = '正在加载验证…';
      if (captchaError) captchaError.textContent = '';
      apiFetch('/captcha', { cache: 'no-store' }).then(function (res) {
        var data = (res && res.data) || res || {};
        if (!data.id) throw new Error('验证码加载失败');
        captchaId = data.id;
        if (captchaQuestion) captchaQuestion.textContent = data.question || '';
      }).catch(function () {
        if (captchaQuestion) captchaQuestion.textContent = '验证码加载失败';
        if (captchaError) captchaError.textContent = '验证码加载失败，请点击刷新重试。';
      });
    }
    if (captchaEnabled) {
      var captchaField = el('div', 'form-field captcha-field');
      var captchaLabel = el('span', 'form-label', '验证 ');
      captchaLabel.append(el('span', 'optional', '（必填）'));
      captchaError = el('p', 'form-error');
      captchaError.setAttribute('aria-live', 'polite');
      if (captchaIsTurnstile) {
        var turnstileContainer = el('div', 'captcha-turnstile');
        turnstileContainer.setAttribute('data-captcha-turnstile', '');
        captchaField.append(captchaLabel, turnstileContainer, captchaError);
        turnstileChallenge = createTurnstileChallenge(turnstileContainer, meta.captcha_sitekey, captchaError);
        if (ctx && ctx.signal) {
          if (ctx.signal.aborted) turnstileChallenge.remove();
          else ctx.signal.addEventListener('abort', function () {
            if (turnstileChallenge) turnstileChallenge.remove();
          }, { once: true });
        }
      } else {
        var captchaRow = el('div', 'captcha-row');
        captchaQuestion = el('span', 'captcha-question', '正在加载验证…');
        captchaInput = el('input', 'form-input captcha-input');
        captchaInput.type = 'text';
        captchaInput.autocomplete = 'off';
        captchaInput.maxLength = 12;
        captchaInput.placeholder = '答案';
        captchaInput.setAttribute('aria-label', '验证码答案');
        captchaRefresh = el('button', 'captcha-refresh', '刷新');
        captchaRefresh.type = 'button';
        captchaRefresh.addEventListener('click', loadCaptcha);
        captchaRow.append(captchaQuestion, captchaInput, captchaRefresh);
        captchaField.append(captchaLabel, captchaRow, captchaError);
        loadCaptcha();
      }
      form.append(captchaField);
    }

    var footer = el('div', 'form-footer');
    var status = el('p', 'form-status');
    status.setAttribute('role', 'status');
    status.setAttribute('aria-live', 'polite');
    var submit = el('button', 'button', '发表评论');
    submit.type = 'submit';
    footer.append(status, submit);
    form.append(footer);

    var parentId = null;
    var submitting = false;
    var startedAt = Math.floor(Date.now() / 1000);

    function setStatus(message, kind) {
      status.textContent = message || '';
      status.className = 'form-status' + (kind ? ' is-' + kind : '');
    }

    function setFieldError(input, errorNode, message) {
      errorNode.textContent = message || '';
      if (message) input.setAttribute('aria-invalid', 'true');
      else input.removeAttribute('aria-invalid');
    }

    function clearAllErrors() {
      setFieldError(nameInput, nameError, '');
      setFieldError(emailInput, emailError, '');
      setFieldError(contentInput, contentError, '');
    }

    function cancelReply() {
      parentId = null;
      replyBanner.setAttribute('hidden', '');
      replyText.textContent = '';
    }

    function replyTo(comment) {
      if (!comment || comment.id === undefined) return;
      parentId = comment.id;
      replyText.textContent = '正在回复 ' + (comment.name || '访客');
      replyBanner.removeAttribute('hidden');
      contentInput.focus();
      wrap.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
    }

    replyCancel.addEventListener('click', function () {
      cancelReply();
      contentInput.focus();
    });

    [nameInput, emailInput, contentInput].forEach(function (input) {
      input.addEventListener('input', function () {
        if (input === nameInput) setFieldError(nameInput, nameError, '');
        if (input === emailInput) setFieldError(emailInput, emailError, '');
        if (input === contentInput) setFieldError(contentInput, contentError, '');
      });
    });

    function validate() {
      clearAllErrors();
      var name = nameInput.value.trim();
      var email = emailInput.value.trim();
      var content = contentInput.value.trim();
      var firstInvalid = null;

      if (!name || runeLength(name) > 40) {
        setFieldError(nameInput, nameError, '请输入 1–40 个字符的昵称。');
        firstInvalid = firstInvalid || nameInput;
      }
      if (email) {
        if (runeLength(email) > 160) {
          setFieldError(emailInput, emailError, '邮箱地址过长。');
          firstInvalid = firstInvalid || emailInput;
        } else if (emailInput.validity && emailInput.validity.typeMismatch) {
          setFieldError(emailInput, emailError, '请输入有效的邮箱地址。');
          firstInvalid = firstInvalid || emailInput;
        }
      }
      if (!content || runeLength(content) < 2 || runeLength(content) > 2000) {
        setFieldError(contentInput, contentError, '评论内容需在 2–2000 个字符之间。');
        firstInvalid = firstInvalid || contentInput;
      }
      if (captchaEnabled) {
        if (captchaIsTurnstile) {
          if (!turnstileChallenge || !turnstileChallenge.getToken()) {
            if (captchaError) captchaError.textContent = turnstileChallenge ? turnstileChallenge.getValidationMessage() : '请完成人机验证。';
            firstInvalid = firstInvalid || (turnstileChallenge ? turnstileChallenge.getFocusTarget() : captchaField);
          } else if (captchaError) {
            captchaError.textContent = '';
          }
        } else if (!captchaId || !captchaInput || !captchaInput.value.trim()) {
          if (captchaError) captchaError.textContent = captchaId ? '请输入验证码。' : '验证码尚未加载，请点击刷新。';
          firstInvalid = firstInvalid || captchaInput;
        } else if (captchaError) {
          captchaError.textContent = '';
        }
      }
      if (firstInvalid) firstInvalid.focus();
      return firstInvalid ? null : { name: name, email: email, content: content };
    }

    form.addEventListener('submit', function (event) {
      event.preventDefault();
      if (submitting) return;
      if (honeyInput.value.trim()) {
        honeyInput.value = '';
        setStatus('评论已提交。', 'success');
        return;
      }
      var values = validate();
      if (!values) return;

      submitting = true;
      submit.disabled = true;
      submit.textContent = '提交中…';
      form.setAttribute('aria-busy', 'true');
      setStatus('正在提交…', '');

      var body = {
        name: values.name,
        email: values.email,
        content: values.content,
        website: '',
        started_at: startedAt
      };
      if (parentId !== null && parentId !== undefined) body.parent_id = parentId;
      if (captchaEnabled) {
        if (captchaIsTurnstile) {
          body.captcha_token = turnstileChallenge ? turnstileChallenge.getToken() : '';
        } else {
          body.captcha_id = captchaId;
          body.captcha_answer = captchaInput.value.trim();
        }
      }

      apiFetch(submitPath || ('/posts/' + encodeURIComponent((post && post.slug) || '') + '/comments'), {
        method: 'POST',
        body: body,
        signal: ctx.signal
      }).then(function (payload) {
        if (!isCurrent(ctx)) return;
        startedAt = Math.floor(Date.now() / 1000);
        setStatus('', '');
        handlers.onSubmitted(payload);
      }).catch(function (err) {
        if (err && err.name === 'AbortError') return;
        if (!isCurrent(ctx)) return;
        var message = friendlyError(err);
        if (err && err.code === 'comments_disabled') message = '评论功能已关闭。';
        if (err && err.code === 'invalid_captcha' && captchaEnabled) {
          if (captchaIsTurnstile) {
            if (turnstileChallenge) turnstileChallenge.reset();
            if (captchaError) captchaError.textContent = message;
          } else {
            loadCaptcha();
            if (captchaError) captchaError.textContent = message;
          }
        } else if (err && err.code === 'captcha_unavailable' && captchaError) {
          captchaError.textContent = message;
        }
        setStatus(message, 'error');
      }).finally(function () {
        submitting = false;
        submit.disabled = false;
        submit.textContent = '发表评论';
        form.removeAttribute('aria-busy');
      });
    });

    return {
      wrap: wrap,
      setStatus: setStatus,
      replyTo: replyTo,
      resetAfterSubmit: function () {
        contentInput.value = '';
        if (captchaIsTurnstile && turnstileChallenge) turnstileChallenge.reset();
        else if (captchaEnabled) loadCaptcha();
        cancelReply();
      }
    };
  }

  function initComments(article, post, postMeta, ctx) {
    var section = el('section', 'comments-section');
    section.id = 'comments';
    var header = el('div', 'comments-header');
    var title = el('h2', 'comments-title', '评论');
    var count = el('span', 'comments-count',
      Number(postMeta.comments_count) > 0 ? '共 ' + formatNumber(postMeta.comments_count) + ' 条' : '');
    header.append(title, count);
    var region = el('div');
    section.append(header, region);
    article.append(section);

    var formApi = null;
    var listRegion = null;
    var latestComments = [];

    function setCount(value) {
      count.textContent = '共 ' + formatNumber(value) + ' 条';
    }

    function commentsError(err) {
      var box = el('div', 'comments-error');
      box.append(el('span', null, friendlyError(err)));
      box.append(actionButton('重试', loadInitial, true, true));
      region.replaceChildren(box);
    }

    function refreshList() {
      apiFetch('/posts/' + encodeURIComponent(post.slug || '') + '/comments', { signal: ctx.signal })
        .then(function (payload) {
          if (!isCurrent(ctx)) return;
          var meta = payload.meta || {};
          if (meta.comments_enabled !== true) {
            section.remove();
            return;
          }
          latestComments = Array.isArray(payload.data) ? payload.data : [];
          setCount(latestComments.length);
          if (listRegion && formApi) renderCommentsInto(listRegion, latestComments, formApi);
        })
        .catch(function (err) {
          if (err && err.name === 'AbortError') return;
          if (!isCurrent(ctx)) return;
          // 刷新失败时保留已经显示的评论，不打断表单。
          if (!latestComments.length && !formApi) commentsError(err);
        });
    }

    function handleSubmitted(payload) {
      if (!formApi) return;
      var data = payload.data || {};
      var message = data.message || (postMeta.moderation_required
        ? '评论已提交，审核通过后显示。'
        : '评论已提交。');
      formApi.setStatus(message, 'success');
      formApi.resetAfterSubmit();
      if (data.status !== 'pending') refreshList();
    }

    function loadInitial() {
      region.replaceChildren(commentsSkeleton());
      apiFetch('/posts/' + encodeURIComponent(post.slug || '') + '/comments', { signal: ctx.signal })
        .then(function (payload) {
          if (!isCurrent(ctx)) return;
          var meta = payload.meta || {};
          var comments = Array.isArray(payload.data) ? payload.data : [];

          if (meta.comments_enabled !== true) {
            section.remove();
            return;
          }

          latestComments = comments;
          setCount(comments.length);

          if (!formApi) {
            formApi = createCommentForm(meta, post, ctx, { onSubmitted: handleSubmitted });
            listRegion = el('div');
          }
          region.replaceChildren();
          region.append(listRegion, formApi.wrap);
          renderCommentsInto(listRegion, comments, formApi);
        })
        .catch(function (err) {
          if (err && err.name === 'AbortError') return;
          if (!isCurrent(ctx)) return;
          commentsError(err);
        });
    }

    loadInitial();
  }

  /* ---------- 瞬间页 ---------- */

  function momentImageUrl(image) {
    if (typeof image === 'string') return assetUrl(image);
    if (image && typeof image === 'object') return assetUrl(image.url || image.src || '');
    return '';
  }

  var activeMomentComments = null;

  function momentActionIcon(name) {
    if (name === 'heart') {
      return '<svg viewBox="0 0 24 24" aria-hidden="true" focusable="false">' +
        '<path d="M12 20.6 4.3 13a5.1 5.1 0 0 1 7.2-7.2l.5.5.5-.5a5.1 5.1 0 0 1 7.2 7.2Z" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/>' +
        '</svg>';
    }
    return '<svg viewBox="0 0 24 24" aria-hidden="true" focusable="false">' +
      '<path d="M21 12a8.5 8.5 0 0 1-8.5 8.5H4l2.2-3.3A8.5 8.5 0 1 1 21 12Z" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/>' +
      '</svg>';
  }

  function initMomentComments(card, moment, ctx, meta, onCountChange, onToggle) {
    var section = el('section', 'moment-comments');
    section.id = 'moment-comments-' + moment.id;
    section.hidden = true;

    var head = el('div', 'moment-comments-head');
    var title = el('h3', 'moment-comments-title', '评论');
    var count = el('span', 'moment-comments-count', '');
    head.append(title, count);

    var listRegion = el('div', 'moment-comments-list');
    var formRegion = el('div', 'moment-comments-form');
    section.append(head, listRegion, formRegion);
    card.append(section);

    var formApi = null;
    var loading = false;
    var loaded = false;

    function setCount(value) {
      var number = Math.max(0, Number(value) || 0);
      count.textContent = number ? '共 ' + formatNumber(number) + ' 条' : '';
      if (onCountChange) onCountChange(number);
    }

    function showError(err) {
      var box = el('div', 'comments-error');
      box.append(el('span', null, friendlyError(err)));
      var retry = el('button', 'reply-button', '重试');
      retry.type = 'button';
      retry.addEventListener('click', function () {
        loaded = false;
        load();
      });
      box.append(retry);
      listRegion.replaceChildren(box);
    }

    function handleSubmitted(payload) {
      if (!formApi) return;
      var data = payload.data || {};
      var message = data.message || (meta.moderation_required
        ? '评论已提交，审核通过后显示。'
        : '评论已提交。');
      formApi.setStatus(message, 'success');
      formApi.resetAfterSubmit();
      if (data.status !== 'pending') {
        loaded = false;
        load();
      }
    }

    function load() {
      if (loading || loaded) return;
      loading = true;
      listRegion.replaceChildren(commentsSkeleton());
      apiFetch('/moments/' + encodeURIComponent(moment.id) + '/comments', { signal: ctx.signal })
        .then(function (payload) {
          if (!isCurrent(ctx)) return;
          var nextMeta = payload.meta || {};
          meta = nextMeta;
          var comments = Array.isArray(payload.data) ? payload.data : [];
          if (nextMeta.moments_comments_enabled === false) {
            setCount(0);
            formRegion.replaceChildren();
            listRegion.replaceChildren(el('div', 'comment-empty', '评论功能已关闭。'));
            loaded = true;
            return;
          }
          if (!formApi) {
            formApi = createCommentForm(nextMeta, null, ctx, { onSubmitted: handleSubmitted },
              '/moments/' + encodeURIComponent(moment.id) + '/comments');
            formRegion.append(formApi.wrap);
          }
          setCount(comments.length);
          renderCommentsInto(listRegion, comments, formApi);
          loaded = true;
        })
        .catch(function (err) {
          if (err && err.name === 'AbortError') return;
          if (!isCurrent(ctx)) return;
          showError(err);
        })
        .finally(function () {
          loading = false;
        });
    }

    var panel = {
      open: function () {
        if (activeMomentComments && activeMomentComments !== panel) activeMomentComments.close();
        activeMomentComments = panel;
        section.hidden = false;
        if (onToggle) onToggle(true);
        load();
      },
      close: function () {
        section.hidden = true;
        if (activeMomentComments === panel) activeMomentComments = null;
        if (onToggle) onToggle(false);
      },
      toggle: function () {
        if (section.hidden) panel.open();
        else panel.close();
      }
    };
    return panel;
  }

  function buildMomentCard(moment, ctx) {
    var item = el('li', 'moment-item');

    var rail = el('div', 'moment-rail');
    var time = el('time', 'moment-time', formatClock(moment.created_at) || '—');
    var timeIso = isoDate(moment.created_at);
    if (timeIso) time.setAttribute('datetime', timeIso);
    var timeTitle = formatDateTime(moment.created_at);
    if (timeTitle) time.setAttribute('title', timeTitle);
    rail.append(time);

    var card = el('article', 'moment-card');
    card.id = 'moment-' + moment.id;
    card.setAttribute('data-moment-id', String(moment.id));
    var meta = (ctx && ctx.momentsMeta) || {};
    var body = el('div', 'moment-body prose');
    body.innerHTML = typeof moment.content_html === 'string' ? moment.content_html : '';
    enhanceContent(body);

    var imageUrls = [];
    if (Array.isArray(moment.images)) {
      moment.images.forEach(function (image) {
        var url = momentImageUrl(image);
        if (url) imageUrls.push(url);
      });
    }

    if (!body.textContent.trim() && !body.querySelector('img, video, iframe, table, pre') && !imageUrls.length) {
      body.append(el('p', null, '这条瞬间没有正文内容。'));
    }
    card.append(body);

    if (imageUrls.length) {
      var grid = el('div', 'moment-images');
      grid.setAttribute('data-count', String(imageUrls.length));
      imageUrls.forEach(function (url, index) {
        var link = el('a', 'moment-image-link');
        link.href = url;
        link.setAttribute('aria-label', '查看第 ' + (index + 1) + ' 张图片');
        link.addEventListener('click', function (event) {
          if (event.defaultPrevented || event.button !== 0 ||
            event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
          event.preventDefault();
          event.stopPropagation();
          var items = imageUrls.map(function (src, i) {
            return { src: src, alt: '瞬间图片 ' + (i + 1) };
          });
          openLightbox(items, index);
        });
        var img = document.createElement('img');
        img.alt = '瞬间图片 ' + (index + 1);
        img.src = url;
        attachImageFallback(img, function () {
          var fallback = el('div', 'moment-image-error', '图片加载失败');
          link.replaceWith(fallback);
        });
        link.append(img);
        grid.append(link);
      });
      card.append(grid);
    }

    var likeCount = Math.max(0, Number(moment.like_count) || 0);
    var commentCount = Math.max(0, Number(moment.comment_count) || 0);
    var actions = el('div', 'moment-actions');
    var likeButton = el('button', 'moment-action moment-like');
    likeButton.type = 'button';
    likeButton.innerHTML = momentActionIcon('heart');
    var likeCountEl = el('span', 'moment-action-count', likeCount ? formatNumber(likeCount) : '赞');
    likeButton.append(likeCountEl);
    likeButton.classList.toggle('is-liked', moment.liked === true);
    likeButton.setAttribute('aria-pressed', moment.liked === true ? 'true' : 'false');
    likeButton.setAttribute('aria-label', (moment.liked ? '取消点赞' : '点赞') + '，当前 ' + likeCount + ' 人');

    var commentButton = el('button', 'moment-action moment-comment-toggle');
    commentButton.type = 'button';
    commentButton.innerHTML = momentActionIcon('comment');
    var commentCountEl = el('span', 'moment-action-count', commentCount ? formatNumber(commentCount) : '评论');
    commentButton.append(commentCountEl);
    commentButton.setAttribute('aria-expanded', 'false');
    commentButton.setAttribute('aria-controls', 'moment-comments-' + moment.id);
    commentButton.setAttribute('aria-label', '查看评论，当前 ' + commentCount + ' 条');

    var actionStatus = el('p', 'moment-actions-status');
    actionStatus.setAttribute('role', 'status');
    actionStatus.setAttribute('aria-live', 'polite');
    // Only an explicit false hides the comment controls, so a response without
    // the field (older backend) keeps the current behaviour.
    var commentsEnabled = meta.moments_comments_enabled !== false;
    actions.append(likeButton);
    if (commentsEnabled) actions.append(commentButton);
    actions.append(actionStatus);
    card.append(actions);

    if (commentsEnabled) {
      var commentsPanel = initMomentComments(card, moment, ctx, meta, function (value) {
        commentCount = value;
        commentCountEl.textContent = value ? formatNumber(value) : '评论';
        commentButton.setAttribute('aria-label', '查看评论，当前 ' + value + ' 条');
      }, function (open) {
        commentButton.setAttribute('aria-expanded', open ? 'true' : 'false');
        commentButton.classList.toggle('is-active', open);
      });

      commentButton.addEventListener('click', function () {
        commentsPanel.toggle();
      });
    }

    likeButton.addEventListener('click', function () {
      if (likeButton.disabled) return;
      likeButton.disabled = true;
      actionStatus.textContent = '';
      apiFetch('/moments/' + encodeURIComponent(moment.id) + '/like', {
        method: 'POST',
        signal: ctx.signal
      }).then(function (payload) {
        if (!isCurrent(ctx)) return;
        var data = payload.data || {};
        var liked = data.liked === true;
        var count = Math.max(0, Number(data.like_count) || 0);
        moment.liked = liked;
        moment.like_count = count;
        likeButton.classList.toggle('is-liked', liked);
        likeButton.setAttribute('aria-pressed', liked ? 'true' : 'false');
        likeButton.setAttribute('aria-label', (liked ? '取消点赞' : '点赞') + '，当前 ' + count + ' 人');
        likeCountEl.textContent = count ? formatNumber(count) : '赞';
      }).catch(function (err) {
        if (err && err.name === 'AbortError') return;
        actionStatus.textContent = friendlyError(err);
      }).finally(function () {
        likeButton.disabled = false;
      });
    });

    item.append(rail, card);
    return item;
  }

  /* 按站点时区的自然日分组；同一天只保留一个日期标题、一条时间轴。
     组内与组间都按发布时间倒序，日期组之间天然形成视觉分隔。 */
  function buildMomentTimeline(moments, ctx) {
    var groups = [];
    var byDay = Object.create(null);

    moments.forEach(function (moment) {
      var day = formatNumericDate(moment.created_at) || 'unknown';
      var date = toDate(moment.created_at);
      var time = date ? date.getTime() : -Infinity;
      var group = byDay[day];

      if (!group) {
        group = {
          key: day,
          dateLabel: formatMonthDay(moment.created_at) || '—',
          yearLabel: formatYear(moment.created_at),
          dateTime: day === 'unknown' ? '' : day.replace(/\./g, '-'),
          time: -Infinity,
          order: groups.length,
          moments: []
        };
        byDay[day] = group;
        groups.push(group);
      }

      group.moments.push({ moment: moment, time: time });
      if (time > group.time) group.time = time;
    });

    groups.sort(function (a, b) {
      if (a.time !== b.time) return b.time - a.time;
      return a.order - b.order;
    });

    return groups.map(function (group) {
      group.moments.sort(function (a, b) {
        if (a.time !== b.time) return b.time - a.time;
        return 0;
      });

      var day = el('li', 'moment-day');
      day.setAttribute('data-moment-day', group.key);

      var head = el('div', 'moment-day-head');
      var meta = el('div', 'moment-day-meta');
      var dateEl = el('time', 'moment-day-date', group.dateLabel);
      if (group.dateTime) dateEl.setAttribute('datetime', group.dateTime);
      meta.append(dateEl);
      if (group.yearLabel) meta.append(el('span', 'moment-day-year', group.yearLabel));
      head.append(meta);
      day.append(head);

      var items = el('ol', 'moment-day-items');
      group.moments.forEach(function (entry) {
        items.append(buildMomentCard(entry.moment, ctx));
      });
      day.append(items);
      return day;
    });
  }

  // The moment list is rendered on the server so the page works without JS.
  // Fetch it once to add the interactive like/comment controls; if the API is
  // unavailable the server-rendered list stays as-is.
  function hydrateServerMoments() {
    var list = mainEl.querySelector('.moment-list');
    if (!list) return;
    state.renderToken += 1;
    var controller = new AbortController();
    var ctx = {
      seq: state.renderToken,
      signal: controller.signal,
      route: { name: 'moments', path: location.pathname }
    };
    apiFetch('/moments', { signal: ctx.signal }).then(function (payload) {
      var moments = Array.isArray(payload.data) ? payload.data : [];
      if (!moments.length) return;
      ctx.momentsMeta = payload.meta || {};
      var next = el('ol', 'moment-list');
      buildMomentTimeline(moments, ctx).forEach(function (item) { next.append(item); });
      list.replaceWith(next);
    }).catch(function () {});
  }

  async function renderMoments(ctx) {
    activeMomentComments = null;
    var payload = await apiFetch('/moments', { signal: ctx.signal });
    if (!isCurrent(ctx)) return;

    ctx.momentsMeta = payload.meta || {};
    var moments = Array.isArray(payload.data) ? payload.data : [];
    var container = el('div', 'container');
    container.append(pageHead({
      eyebrow: '片段',
      title: '瞬间',
      lead: '一些片段、想法与日常记录。',
      count: moments.length ? formatNumber(moments.length) + ' 条记录' : '暂无记录'
    }));

    if (!moments.length) {
      var empty = el('div', 'empty-state');
      empty.append(el('p', null, '还没有发布瞬间。'));
      empty.append(buttonLink('回到首页', '/', true, true));
      container.append(empty);
    } else {
      var list = el('ol', 'moment-list');
      buildMomentTimeline(moments, ctx).forEach(function (item) { list.append(item); });
      container.append(list);
    }

    mainEl.replaceChildren(container);
    setPageMeta('瞬间', '一些片段、想法与日常记录。');
  }

  /* ---------- 探针页 ---------- */

  function clearProbeTimer() {
    if (probeTimer) {
      clearTimeout(probeTimer);
      probeTimer = null;
    }
  }

  function formatProbeSpeed(value) {
    var bytes = Number(value);
    if (!Number.isFinite(bytes) || bytes < 0) return '--';
    if (bytes >= 1024 * 1024) return (bytes / (1024 * 1024)).toFixed(1) + ' MB/s';
    if (bytes >= 1024) return (bytes / 1024).toFixed(1) + ' KB/s';
    return Math.round(bytes) + ' B/s';
  }

  function probeMessage(content, text) {
    var box = el('div', 'empty-state');
    box.append(el('p', null, text));
    content.replaceChildren(box);
  }

  function buildProbeCard(server) {
    var card = el('article', 'probe-server-card');
    var heading = el('div', 'probe-server-heading');
    var identity = el('div');
    identity.append(el('h2', null, server.name || '未命名服务器'));
    identity.append(el('span', null, server.region || server.group || '未标记区域'));
    var online = server.online === true;
    var stateEl = el('span', 'probe-state');
    stateEl.setAttribute('data-online', online ? 'true' : 'false');
    stateEl.append(el('i'));
    stateEl.append(document.createTextNode(online ? '在线' : '离线'));
    heading.append(identity, stateEl);
    card.append(heading);

    var memoryLabel = Number(server.memTotal) > 0
      ? (Number(server.memUsed) / 1024).toFixed(1) + ' / ' + (Number(server.memTotal) / 1024).toFixed(1) + ' GB'
      : '--';
    var diskPercent = Number(server.diskTotal) > 0
      ? Math.round((Number(server.diskUsed) / Number(server.diskTotal)) * 100) + '%'
      : '--';
    var hasNetwork = Number(server.netIn) > 0 || Number(server.netOut) > 0;
    var networkLabel = hasNetwork
      ? '↓ ' + formatProbeSpeed(server.netIn) + ' · ↑ ' + formatProbeSpeed(server.netOut)
      : '--';

    var metrics = el('div', 'probe-metrics');
    [
      ['CPU', Number.isFinite(Number(server.cpu)) ? Number(server.cpu).toFixed(1) + '%' : '--'],
      ['内存', memoryLabel],
      ['磁盘', diskPercent],
      ['网络吞吐', networkLabel]
    ].forEach(function (item) {
      var cell = el('div');
      cell.append(el('small', null, item[0]));
      cell.append(el('strong', null, item[1]));
      metrics.append(cell);
    });
    card.append(metrics);

    var pings = Array.isArray(server.pings) ? server.pings : [];
    var pingItems = pings.filter(function (ping) {
      return Number.isFinite(Number(ping && ping.ms)) && Number(ping.ms) >= 0;
    });
    if (pingItems.length) {
      var pingList = el('div', 'probe-ping-list');
      pingItems.forEach(function (ping) {
        var item = el('span');
        item.append(el('small', null, ping.label || ''));
        item.append(document.createTextNode(Number(ping.ms).toFixed(0) + ' ms'));
        pingList.append(item);
      });
      card.append(pingList);
    }

    var updated = Number(server.lastUpdated) > 0
      ? '最近上报 ' + formatDateTime(Number(server.lastUpdated))
      : '最近上报 等待上报';
    card.append(el('div', 'probe-server-updated', updated));
    return card;
  }

  function renderProbeServers(content, servers, meta) {
    var onlineCount = servers.filter(function (server) { return server.online === true; }).length;
    var overviewState = onlineCount === servers.length ? 'true' : (onlineCount ? 'warn' : 'false');
    var overview = el('div', 'probe-overview');
    var summary = el('strong');
    var dot = el('i');
    dot.setAttribute('data-state', overviewState);
    summary.append(dot, document.createTextNode(onlineCount + ' / ' + servers.length + ' 台服务器在线'));
    var note = el('span', null, '每 30 秒自动更新 · 数据由 ' + (meta.label || '监控') + ' 提供');
    overview.append(summary, note);

    var list = el('div', 'probe-server-list');
    servers.forEach(function (server) { list.append(buildProbeCard(server || {})); });
    content.replaceChildren(overview, list);
  }

  async function loadProbe(ctx, content, panelLink, refreshBtn) {
    if (!isCurrent(ctx) || !state.route || state.route.name !== 'detection') return;
    try {
      var payload = await apiFetch('/probe?t=' + Date.now(), { cache: 'no-store', signal: ctx.signal });
      if (!isCurrent(ctx)) return;
      var data = payload.data || {};
      var target = String(data.panel_url || '').trim();
      if (target) {
        panelLink.href = target;
        panelLink.hidden = false;
      } else {
        panelLink.hidden = true;
        panelLink.removeAttribute('href');
      }
      if (data.enabled === false) {
        probeMessage(content, '探针未启用。可在后台「设置 → 站点设置 → 探针」中开启并选择数据来源。');
        return;
      }
      if (data.error) {
        probeMessage(content, data.error === '未配置探针地址'
          ? '还没有配置探针地址，请在后台「设置 → 站点设置 → 探针」中填写。'
          : String(data.error));
        return;
      }
      var servers = Array.isArray(data.servers) ? data.servers : [];
      if (!servers.length) {
        probeMessage(content, '暂无公开服务器');
        return;
      }
      renderProbeServers(content, servers, data);
    } catch (err) {
      if (err && err.name === 'AbortError') return;
      if (!isCurrent(ctx)) return;
      probeMessage(content, '暂时无法读取服务器状态，请稍后重试。');
    }
  }

  function detectionModules(site, modules) {
    modules = modules || {};
    var probe = modules.probe !== false && Boolean(site && site.probe && site.probe.enabled);
    var monitor = modules.monitor !== false;
    return { probe: probe, monitor: monitor, any: probe || monitor };
  }

  function monitorStatus(monitor) {
    if (monitor.is_up === true) return { key: 'up', text: '在线' };
    if (Number(monitor.last_checked_at) > 0) return { key: 'down', text: '离线' };
    return { key: 'idle', text: '等待检测' };
  }

  function formatMonitorLatency(value) {
    var ms = Number(value);
    return Number.isFinite(ms) && ms >= 0 ? Math.round(ms) + ' ms' : '--';
  }

  function formatUptime(value) {
    var n = Number(value);
    if (!Number.isFinite(n) || n <= 0) return '--';
    return (Math.round(n * 100) / 100).toString().replace(/\.0+$/, '') + '%';
  }

  function buildMonitorCard(monitor) {
    var card = el('article', 'detection-monitor-card');
    var status = monitorStatus(monitor);
    var heading = el('div', 'detection-monitor-heading');
    var identity = el('div', 'detection-monitor-identity');
    identity.append(el('h2', null, monitor.name || '未命名监测'));
    var url = el('a', 'detection-monitor-url', monitor.url || '');
    if (monitor.url) {
      url.href = monitor.url;
      url.target = '_blank';
      url.rel = 'noopener noreferrer nofollow';
    }
    identity.append(url);
    var pill = el('span', 'detection-monitor-state');
    pill.setAttribute('data-state', status.key);
    pill.append(el('i'));
    pill.append(document.createTextNode(status.text));
    heading.append(identity, pill);
    card.append(heading);

    var metrics = el('div', 'detection-monitor-metrics');
    [
      ['最近延迟', formatMonitorLatency(monitor.last_latency_ms)],
      ['24 小时可用率', formatUptime(monitor.uptime_24h)],
      ['7 天可用率', formatUptime(monitor.uptime_7d)],
      ['最近检测', Number(monitor.last_checked_at) > 0 ? formatDateTime(Number(monitor.last_checked_at)) : '尚未检测']
    ].forEach(function (item) {
      var cell = el('div');
      cell.append(el('small', null, item[0]));
      cell.append(el('strong', null, item[1]));
      metrics.append(cell);
    });
    card.append(metrics);

    var recent = Array.isArray(monitor.recent) ? monitor.recent : [];
    var bars = el('div', 'detection-monitor-bars');
    if (!recent.length) {
      bars.append(el('span', 'detection-monitor-nodata', '暂无检测记录'));
    } else {
      recent.slice(-30).forEach(function (value) {
        var bar = el('i');
        bar.setAttribute('data-up', value === 1 ? 'true' : 'false');
        bar.title = value === 1 ? '正常' : '异常';
        bars.append(bar);
      });
    }
    card.append(bars);
    card.append(el('div', 'detection-monitor-foot', '仅展示 HTTP 200 视为在线的检测结果 · 数据每 30 秒刷新'));
    return card;
  }

  function renderMonitorOverview(content, monitors) {
    var up = monitors.filter(function (m) { return m.is_up === true; }).length;
    var overview = el('div', 'probe-overview');
    var summary = el('strong');
    var dot = el('i');
    dot.setAttribute('data-state', monitors.length && up === monitors.length ? 'true' : (up ? 'warn' : 'false'));
    summary.append(dot, document.createTextNode(up + ' / ' + monitors.length + ' 个站点在线'));
    overview.append(summary, el('span', null, 'HTTP 200 可用性监测 · 每 30 秒自动更新'));
    var list = el('div', 'detection-monitor-list');
    monitors.forEach(function (monitor) { list.append(buildMonitorCard(monitor || {})); });
    content.replaceChildren(overview, list);
  }

  async function loadMonitorPanel(ctx, content) {
    try {
      var payload = await apiFetch('/monitors?t=' + Date.now(), { cache: 'no-store', signal: ctx.signal });
      if (!isCurrent(ctx)) return;
      var monitors = Array.isArray(payload.data && payload.data.monitors) ? payload.data.monitors : [];
      if (!monitors.length) {
        probeMessage(content, '还没有添加站点监测。可在后台「检测」中添加需要监测的网址。');
        return;
      }
      renderMonitorOverview(content, monitors);
    } catch (err) {
      if (err && err.name === 'AbortError') return;
      if (!isCurrent(ctx)) return;
      probeMessage(content, '暂时无法读取站点监测数据，请稍后重试。');
    }
  }

  async function loadDetection(ctx, ui) {
    clearProbeTimer();
    if (!isCurrent(ctx) || !state.route || state.route.name !== 'detection') return;
    ui.refreshBtn.disabled = true;
    var tasks = [];
    if (ui.showProbe) tasks.push(loadProbe(ctx, ui.probeContent, ui.panelLink, ui.refreshBtn));
    if (ui.showMonitor) tasks.push(loadMonitorPanel(ctx, ui.monitorContent));
    await Promise.allSettled(tasks);
    if (isCurrent(ctx) && state.route && state.route.name === 'detection') {
      ui.refreshBtn.disabled = false;
      probeTimer = setTimeout(function () {
        loadDetection(ctx, ui);
      }, 30000);
    }
  }

  async function renderDetection(ctx) {
    clearProbeTimer();
    var site = (state.site && state.site.site) || {};
    var modules = (state.site && state.site.modules) || {};
    var visible = detectionModules(site, modules);
    var container = el('div', 'container probe-page detection-page');
    var panelLink = el('a', 'probe-panel-link', '打开监控后台 ↗');
    panelLink.target = '_blank';
    panelLink.rel = 'noopener noreferrer';
    panelLink.hidden = true;
    var refreshBtn = actionButton('刷新', function () {
      loadDetection(ctx, ui);
    }, true, true);
    refreshBtn.setAttribute('aria-label', '刷新检测数据');

    container.append(pageHead({
      eyebrow: '状态',
      title: '检测',
      lead: '服务器运行状况与站点 HTTP 可用性一览。',
      actions: [panelLink, refreshBtn]
    }));
    mainEl.replaceChildren(container);
    setPageMeta('检测', '服务器运行状况与站点 HTTP 可用性一览。');

    if (!visible.any) {
      var disabled = el('div', 'empty-state');
      disabled.append(el('p', null, '检测功能未启用。可在后台模块设置中开启探针或站点监测。'));
      container.append(disabled);
      return;
    }

    var probeContent = el('div', 'probe-content');
    var monitorContent = el('div', 'probe-content');
    var ui = {
      showProbe: visible.probe,
      showMonitor: visible.monitor,
      probeContent: probeContent,
      monitorContent: monitorContent,
      panelLink: panelLink,
      refreshBtn: refreshBtn
    };

    if (visible.probe && visible.monitor) {
      var tabs = el('div', 'detection-tabs');
      tabs.setAttribute('role', 'tablist');
      var probeTab = el('button', 'detection-tab', '服务器探针');
      var monitorTab = el('button', 'detection-tab', '站点监测');
      probeTab.type = 'button';
      monitorTab.type = 'button';
      probeTab.setAttribute('role', 'tab');
      monitorTab.setAttribute('role', 'tab');
      function selectTab(name) {
        var probeActive = name === 'probe';
        probeTab.setAttribute('aria-selected', probeActive ? 'true' : 'false');
        monitorTab.setAttribute('aria-selected', probeActive ? 'false' : 'true');
        probeTab.classList.toggle('is-active', probeActive);
        monitorTab.classList.toggle('is-active', !probeActive);
        probeContent.hidden = !probeActive;
        monitorContent.hidden = probeActive;
      }
      probeTab.addEventListener('click', function () { selectTab('probe'); });
      monitorTab.addEventListener('click', function () { selectTab('monitor'); });
      tabs.append(probeTab, monitorTab);
      container.append(tabs);
      selectTab(state.route.path === '/probe' ? 'probe' : 'probe');
      container.append(probeContent, monitorContent);
    } else if (visible.probe) {
      container.append(probeContent);
    } else {
      container.append(monitorContent);
    }

    var loading = el('div', 'empty-state');
    loading.append(el('p', null, '正在读取检测数据…'));
    if (visible.probe) probeContent.append(loading.cloneNode(true));
    if (visible.monitor) monitorContent.append(loading.cloneNode(true));
    loadDetection(ctx, ui);
  }

  /* ---------- 导航页 ---------- */

  function navStorageKey(group) {
    return NAV_STORAGE_PREFIX + (group.slug || 'group-' + (group.id !== undefined ? group.id : ''));
  }

  function readNavPreference(key) {
    try {
      var value = localStorage.getItem(key);
      if (value === 'open') return true;
      if (value === 'closed') return false;
    } catch (err) { /* 存储不可用时使用默认值 */ }
    return null;
  }

  function writeNavPreference(key, open) {
    try {
      localStorage.setItem(key, open ? 'open' : 'closed');
    } catch (err) { /* 忽略存储不可用 */ }
  }

  function looksLikeImagePath(value) {
    var text = String(value || '').trim();
    if (!text) return false;
    if (/^(?:https?:\/\/|\/\/|\/|\.{1,2}\/)/i.test(text)) return true;
    return /\.(?:svg|png|jpe?g|gif|webp|ico|avif)(?:[?#].*)?$/i.test(text);
  }

  function buildNavIcon(item) {
    var box = el('span', 'nav-icon');
    box.setAttribute('aria-hidden', 'true');
    var name = item.name || '';

    function badge() {
      return el('span', 'nav-icon-badge tone-' + toneFor(name), item.initial || initialOf(name));
    }

    var source = '';
    if (item.icon_kind === 'custom' && looksLikeImagePath(item.icon)) {
      source = assetUrl(item.icon);
    } else if (item.icon_kind === 'favicon') {
      source = assetUrl(item.favicon);
    }

    if (source) {
      box.classList.add('nav-icon--has-image');
      var img = document.createElement('img');
      img.alt = '';
      attachImageFallback(img, function () {
        box.replaceChildren(badge());
      });
      img.src = source;
      box.append(img);
    } else if (item.icon_kind === 'custom' && item.icon) {
      box.append(el('span', 'nav-icon-text', item.icon));
    } else {
      box.append(badge());
    }
    return box;
  }

  function buildNavItem(item) {
    var itemEl = el('li', 'nav-item');
    var safeUrl = sanitizeHttpUrl(item.url);
    var link;
    if (safeUrl) {
      link = el('a', 'nav-item-link');
      link.href = safeUrl;
      if (isExternalUrl(safeUrl)) {
        link.target = '_blank';
        link.rel = 'noopener noreferrer';
      }
    } else {
      link = el('div', 'nav-item-link');
    }

    link.append(buildNavIcon(item));

    var body = el('div', 'nav-item-body');
    var nameRow = el('span', 'nav-item-name');
    nameRow.append(document.createTextNode(item.name || item.url || '未命名链接'));
    if (safeUrl && isExternalUrl(safeUrl)) nameRow.append(icon('external', 'external-mark', 13));
    body.append(nameRow);
    if (item.description) body.append(el('span', 'nav-item-desc', item.description));
    var host = safeUrl ? hostOf(safeUrl) : '';
    if (host) body.append(el('span', 'nav-item-host', host));
    link.append(body);
    itemEl.append(link);

    return {
      el: itemEl,
      searchText: (String(item.name || '') + ' ' + String(item.description || '')).toLowerCase()
    };
  }

  function renderNav(route, ctx) {
    return apiFetch('/nav', { signal: ctx.signal }).then(function (payload) {
      if (!isCurrent(ctx)) return;

      var groups = Array.isArray(payload.data) ? payload.data : [];
      var totalLinks = 0;
      groups.forEach(function (group) {
        totalLinks += Array.isArray(group.items) ? group.items.length : 0;
      });

      var container = el('div', 'container');
      var page = el('div', 'nav-page');
      page.append(pageHead({
        eyebrow: '收藏',
        title: '导航',
        lead: '常用网站、服务与工具，按分组整理。',
        count: groups.length
          ? formatNumber(groups.length) + ' 个分组 · ' + formatNumber(totalLinks) + ' 个链接'
          : '暂无导航'
      }));

      if (!groups.length) {
        page.append(el('div', 'nav-empty', '还没有配置导航链接。'));
        container.append(page);
        mainEl.replaceChildren(container);
        setPageMeta('导航', '常用网站、服务与工具。');
        return;
      }

      var toolbar = el('div', 'nav-toolbar');
      var field = el('div', 'search-field');
      var label = el('label', 'visually-hidden', '搜索导航链接');
      label.setAttribute('for', 'nav-filter');
      var searchIcon = icon('search', 'search-icon', 17);
      var input = el('input', 'search-input');
      input.id = 'nav-filter';
      input.type = 'search';
      input.placeholder = '搜索链接名称或描述…';
      input.setAttribute('autocomplete', 'off');
      input.setAttribute('enterkeyhint', 'search');
      var clear = el('button', 'search-clear');
      clear.type = 'button';
      clear.setAttribute('aria-label', '清空搜索');
      clear.append(icon('close', null, 14));
      setHidden(clear, true);
      field.append(searchIcon, label, input, clear);

      var status = el('p', 'nav-status');
      status.setAttribute('role', 'status');
      status.setAttribute('aria-live', 'polite');
      toolbar.append(field, status);
      page.append(toolbar);

      var groupsWrap = el('div', 'nav-groups');
      var noResults = el('div', 'nav-no-results', '没有找到匹配的链接。');
      setHidden(noResults, true);
      var records = [];

      groups.forEach(function (group) {
        var items = Array.isArray(group.items) ? group.items : [];
        var details = document.createElement('details');
        details.className = 'nav-group';

        var summary = el('summary', 'nav-group-summary');
        var heading = el('span', 'nav-group-heading');
        var groupTitle = el('h2', 'nav-group-title', group.name || group.slug || '未命名分组');
        heading.append(groupTitle);
        if (group.description) heading.append(el('span', 'nav-group-desc', group.description));
        summary.append(heading);

        var initialCount = items.length;
        var countEl = el('span', 'nav-group-count', initialCount + ' 个链接');
        summary.append(countEl);
        summary.append(icon('chevron', 'nav-chevron', 16));

        var list = el('ul', 'nav-items');
        var entries = [];
        items.forEach(function (item) {
          var built = buildNavItem(item);
          list.append(built.el);
          entries.push(built);
        });
        details.append(summary, list);
        if (!items.length) details.append(el('p', 'nav-empty', '这个分组还没有链接。'));

        var key = navStorageKey(group);
        var defaultOpen = !group.collapsed;
        var stored = readNavPreference(key);
        var initialOpen = stored === null ? defaultOpen : stored;
        details.open = initialOpen;

        var record = {
          details: details,
          entries: entries,
          countEl: countEl,
          totalLabel: initialCount + ' 个链接',
          savedOpen: initialOpen,
          key: key
        };
        records.push(record);

        summary.addEventListener('click', function () {
          window.setTimeout(function () {
            record.savedOpen = details.open;
            writeNavPreference(key, details.open);
          }, 0);
        });

        groupsWrap.append(details);
      });

      function setDetailsOpen(record, open) {
        if (record.details.open === open) return;
        record.details.open = open;
      }

      function applyFilter() {
        var query = input.value.trim().toLowerCase();
        var terms = query.split(/\s+/).filter(Boolean);
        var matched = 0;

        records.forEach(function (record) {
          var visible = 0;
          record.entries.forEach(function (entry) {
            var hit = !terms.length || terms.every(function (term) {
              return entry.searchText.indexOf(term) !== -1;
            });
            entry.el.hidden = !hit;
            if (hit) visible += 1;
          });
          record.details.hidden = terms.length > 0 && visible === 0;
          record.countEl.textContent = terms.length ? visible + ' 个链接' : record.totalLabel;
          if (terms.length && visible > 0) setDetailsOpen(record, true);
          if (!terms.length) setDetailsOpen(record, record.savedOpen);
          matched += visible;
        });

        setHidden(noResults, !(terms.length && matched === 0));
        setHidden(clear, !query);
        if (!terms.length) {
          status.textContent = '';
        } else if (matched === 0) {
          status.textContent = '没有匹配的链接。';
        } else {
          status.textContent = '找到 ' + formatNumber(matched) + ' 个链接。';
        }
      }

      input.addEventListener('input', applyFilter);
      input.addEventListener('keydown', function (event) {
        if (event.key === 'Escape' && input.value) {
          input.value = '';
          applyFilter();
        }
      });
      clear.addEventListener('click', function () {
        input.value = '';
        applyFilter();
        input.focus();
      });

      page.append(groupsWrap, noResults);
      container.append(page);
      mainEl.replaceChildren(container);
      setPageMeta('导航', '常用网站、服务与工具，按分组整理。');
    });
  }

  /* ---------- 友链页 ---------- */

  function buildFriendCard(item) {
    var url = sanitizeHttpUrl(item.url);
    var card = el(url ? 'a' : 'div', 'friend-card');
    if (url) {
      card.href = url;
      if (isExternalUrl(url)) {
        card.target = '_blank';
        card.rel = 'noopener noreferrer';
      }
    }

    var avatar = el('span', 'friend-avatar tone-' + toneFor(item.name || url || ''));
    avatar.setAttribute('aria-hidden', 'true');
    avatar.append(el('span', 'friend-avatar-fallback', initialOf(item.name || url || '友')));
    var iconUrl = assetUrl(item.icon);
    if (iconUrl) {
      avatar.classList.add('friend-avatar--has-image');
      var img = document.createElement('img');
      img.alt = '';
      attachImageFallback(img, function () {
        img.remove();
        avatar.classList.remove('friend-avatar--has-image');
      });
      img.src = iconUrl;
      avatar.append(img);
    }

    var body = el('span', 'friend-info');
    var nameRow = el('span', 'friend-name', item.name || hostOf(url) || '未命名站点');
    if (url && isExternalUrl(url)) nameRow.append(icon('external', 'external-mark', 12));
    body.append(nameRow);
    if (item.description) body.append(el('span', 'friend-desc', item.description));
    var host = hostOf(url);
    if (host) body.append(el('span', 'friend-host', host));
    card.append(avatar, body);
    return card;
  }

  function renderLinks(route, ctx) {
    return apiFetch('/links', { signal: ctx.signal }).then(function (payload) {
      if (!isCurrent(ctx)) return;
      var links = Array.isArray(payload.data) ? payload.data : [];
      var meta = payload.meta || {};
      var container = el('div', 'container');
      var page = el('div', 'links-page');

      page.append(pageHead({
        eyebrow: '朋友',
        title: '友链',
        lead: '一些长期关注、彼此欣赏的站点。',
        count: links.length ? formatNumber(links.length) + ' 位朋友' : '期待第一位朋友'
      }));

      if (links.length) {
        var grid = el('div', 'friend-grid');
        links.forEach(function (item) {
          grid.append(buildFriendCard(item));
        });
        page.append(grid);
      } else {
        page.append(el('div', 'friend-empty', '还没有公开的友链，欢迎成为第一位朋友。'));
      }

      var applySection = el('section', 'friend-apply');
      var applyHead = el('div', 'friend-apply-head');
      var applyCopy = el('div');
      applyCopy.append(el('h2', 'friend-apply-title', '申请友链'));
      applyCopy.append(el('p', 'friend-apply-lead', '欢迎交换友链。提交后会进入人工审核，通过后自动展示。'));
      var openButton = el('button', 'button', '申请友链');
      openButton.type = 'button';
      openButton.setAttribute('aria-expanded', 'false');
      applyHead.append(applyCopy, openButton);
      applySection.append(applyHead);

      var formWrap = el('div', 'friend-form-wrap');
      setHidden(formWrap, true);
      var form = el('form', 'friend-form');
      form.noValidate = true;
      form.setAttribute('novalidate', 'novalidate');

      var honeypot = el('div', 'friend-honeypot');
      var honeypotInput = el('input');
      honeypotInput.type = 'text';
      honeypotInput.name = 'website';
      honeypotInput.tabIndex = -1;
      honeypotInput.autocomplete = 'off';
      honeypotInput.setAttribute('aria-hidden', 'true');
      honeypot.append(honeypotInput);
      form.append(honeypot);

      var nameField = el('div', 'form-field');
      var nameLabel = el('label', 'form-label', '网站名称');
      nameLabel.append(el('span', 'optional', '（必填）'));
      nameLabel.setAttribute('for', 'link-name');
      var nameInput = el('input', 'form-input');
      nameInput.id = 'link-name';
      nameInput.name = 'name';
      nameInput.type = 'text';
      nameInput.maxLength = 80;
      nameInput.autocomplete = 'organization';
      nameInput.placeholder = '例如：您的网站名';
      var nameError = el('p', 'form-error');
      nameError.setAttribute('aria-live', 'polite');
      nameField.append(nameLabel, nameInput, nameError);

      var urlField = el('div', 'form-field');
      var urlLabel = el('label', 'form-label', '网站 URL');
      urlLabel.append(el('span', 'optional', '（必填）'));
      urlLabel.setAttribute('for', 'link-url');
      var urlInput = el('input', 'form-input');
      urlInput.id = 'link-url';
      urlInput.name = 'url';
      urlInput.type = 'url';
      urlInput.maxLength = 500;
      urlInput.inputMode = 'url';
      urlInput.autocomplete = 'url';
      urlInput.placeholder = 'https://example.com';
      var urlError = el('p', 'form-error');
      urlError.setAttribute('aria-live', 'polite');
      urlField.append(urlLabel, urlInput, urlError);

      var iconField = el('div', 'form-field');
      var iconLabel = el('label', 'form-label', '网站 Icon URL');
      iconLabel.append(el('span', 'optional', '（选填）'));
      iconLabel.setAttribute('for', 'link-icon');
      var iconInput = el('input', 'form-input');
      iconInput.id = 'link-icon';
      iconInput.name = 'icon';
      iconInput.type = 'url';
      iconInput.maxLength = 500;
      iconInput.inputMode = 'url';
      iconInput.placeholder = 'https://example.com/avatar.png';
      var iconHint = el('p', 'form-hint', '留空或图片加载失败时，将显示网站名称首字。');
      var iconError = el('p', 'form-error');
      iconError.setAttribute('aria-live', 'polite');
      iconField.append(iconLabel, iconInput, iconHint, iconError);

      var emailField = el('div', 'form-field');
      var emailLabel = el('label', 'form-label', '站长邮箱');
      emailLabel.append(el('span', 'optional', '（选填）'));
      emailLabel.setAttribute('for', 'link-email');
      var emailInput = el('input', 'form-input');
      emailInput.id = 'link-email';
      emailInput.name = 'email';
      emailInput.type = 'email';
      emailInput.maxLength = 160;
      emailInput.autocomplete = 'email';
      emailInput.placeholder = 'you@example.com';
      var emailHint = el('p', 'form-hint', '仅用于联系，不会在前台展示。');
      var emailError = el('p', 'form-error');
      emailError.setAttribute('aria-live', 'polite');
      emailField.append(emailLabel, emailInput, emailHint, emailError);

      form.append(nameField, urlField, iconField, emailField);

      var captchaEnabled = Boolean(meta.captcha_enabled);
      var captchaIsTurnstile = captchaEnabled && meta.captcha_type === 'turnstile' && Boolean(meta.captcha_sitekey);
      var captchaId = '';
      var captchaInput = null;
      var captchaQuestion = null;
      var captchaError = null;
      var captchaRefresh = null;
      var turnstileChallenge = null;
      function loadCaptcha() {
        if (!captchaEnabled || captchaIsTurnstile) return;
        captchaId = '';
        if (captchaQuestion) captchaQuestion.textContent = '正在加载验证…';
        if (captchaError) captchaError.textContent = '';
        apiFetch('/captcha', { cache: 'no-store' }).then(function (res) {
          if (!isCurrent(ctx)) return;
          var data = res.data || {};
          captchaId = data.id || '';
          if (captchaQuestion) captchaQuestion.textContent = data.question || '';
        }).catch(function () {
          if (captchaQuestion) captchaQuestion.textContent = '验证码加载失败';
          if (captchaError) captchaError.textContent = '验证码加载失败，请点击刷新重试。';
        });
      }
      function ensureCaptcha() {
        if (!captchaEnabled) return;
        if (captchaIsTurnstile) {
          if (turnstileChallenge) turnstileChallenge.render();
        } else {
          loadCaptcha();
        }
      }
      if (captchaEnabled) {
        var captchaField = el('div', 'form-field captcha-field');
        var captchaLabel = el('span', 'form-label', '验证');
        captchaLabel.append(el('span', 'optional', '（必填）'));
        captchaError = el('p', 'form-error');
        captchaError.setAttribute('aria-live', 'polite');
        if (captchaIsTurnstile) {
          var turnstileContainer = el('div', 'captcha-turnstile');
          turnstileContainer.setAttribute('data-captcha-turnstile', '');
          captchaField.append(captchaLabel, turnstileContainer, captchaError);
          turnstileChallenge = createTurnstileChallenge(turnstileContainer, meta.captcha_sitekey, captchaError, { autoRender: false });
        } else {
          var captchaRow = el('div', 'captcha-row');
          captchaQuestion = el('span', 'captcha-question', '正在加载验证…');
          captchaInput = el('input', 'form-input captcha-input');
          captchaInput.type = 'text';
          captchaInput.autocomplete = 'off';
          captchaInput.maxLength = 12;
          captchaInput.placeholder = '答案';
          captchaInput.setAttribute('aria-label', '验证码答案');
          captchaRefresh = el('button', 'captcha-refresh', '刷新');
          captchaRefresh.type = 'button';
          captchaRefresh.addEventListener('click', loadCaptcha);
          captchaRow.append(captchaQuestion, captchaInput, captchaRefresh);
          captchaField.append(captchaLabel, captchaRow, captchaError);
        }
        form.append(captchaField);
      }

      var formFooter = el('div', 'form-footer');
      var submit = el('button', 'button', '提交申请');
      submit.type = 'submit';
      var status = el('p', 'form-status');
      status.setAttribute('role', 'status');
      status.setAttribute('aria-live', 'polite');
      formFooter.append(submit, status);
      form.append(formFooter);

      function clearErrors() {
        nameError.textContent = '';
        urlError.textContent = '';
        iconError.textContent = '';
        emailError.textContent = '';
        if (captchaError) captchaError.textContent = '';
        [nameInput, urlInput, iconInput, emailInput].forEach(function (input) {
          input.removeAttribute('aria-invalid');
        });
      }

      function fail(input, errorEl, message) {
        errorEl.textContent = message;
        input.setAttribute('aria-invalid', 'true');
      }

      form.addEventListener('submit', function (event) {
        event.preventDefault();
        clearErrors();
        status.textContent = '';
        var name = nameInput.value.trim();
        var url = urlInput.value.trim();
        var icon = iconInput.value.trim();
        var email = emailInput.value.trim();
        var firstInvalid = null;

        if (!name) {
          fail(nameInput, nameError, '请填写网站名称。');
          firstInvalid = firstInvalid || nameInput;
        } else if (name.length > 80) {
          fail(nameInput, nameError, '网站名称不能超过 80 个字符。');
          firstInvalid = firstInvalid || nameInput;
        }
        var parsedUrl = null;
        try { parsedUrl = new URL(url, location.href); } catch (err) { parsedUrl = null; }
        if (!url) {
          fail(urlInput, urlError, '请填写网站 URL。');
          firstInvalid = firstInvalid || urlInput;
        } else if (!parsedUrl || (parsedUrl.protocol !== 'http:' && parsedUrl.protocol !== 'https:')) {
          fail(urlInput, urlError, '请输入有效的 http:// 或 https:// 地址。');
          firstInvalid = firstInvalid || urlInput;
        }
        if (icon) {
          var parsedIcon = null;
          try { parsedIcon = new URL(icon, location.href); } catch (err) { parsedIcon = null; }
          if (!parsedIcon || (parsedIcon.protocol !== 'http:' && parsedIcon.protocol !== 'https:')) {
            fail(iconInput, iconError, 'Icon 需为有效的 http:// 或 https:// 地址。');
            firstInvalid = firstInvalid || iconInput;
          }
        }
        if (email && !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) {
          fail(emailInput, emailError, '请输入有效的邮箱地址。');
          firstInvalid = firstInvalid || emailInput;
        }
        if (captchaEnabled) {
          if (captchaIsTurnstile) {
            if (!turnstileChallenge || !turnstileChallenge.getToken()) {
              if (captchaError) captchaError.textContent = turnstileChallenge ? turnstileChallenge.getValidationMessage() : '请完成人机验证。';
              firstInvalid = firstInvalid || (turnstileChallenge ? turnstileChallenge.getFocusTarget() : submit);
            }
          } else if (!captchaId || !captchaInput || !captchaInput.value.trim()) {
            if (captchaError) captchaError.textContent = captchaId ? '请输入验证码。' : '验证码尚未加载，请点击刷新。';
            firstInvalid = firstInvalid || captchaInput;
          }
        }
        if (firstInvalid) {
          firstInvalid.focus();
          return;
        }

        var body = { name: name, url: url };
        if (icon) body.icon = icon;
        if (email) body.email = email;
        if (honeypotInput.value) body.website = honeypotInput.value;
        if (captchaEnabled) {
          if (captchaIsTurnstile) {
            body.captcha_token = turnstileChallenge ? turnstileChallenge.getToken() : '';
          } else {
            body.captcha_id = captchaId;
            body.captcha_answer = captchaInput.value.trim();
          }
        }

        submit.disabled = true;
        var originalLabel = submit.textContent;
        submit.textContent = '提交中…';
        status.textContent = '';
        apiFetch('/links/apply', { method: 'POST', body: body }).then(function () {
          if (!isCurrent(ctx)) return;
          form.reset();
          if (captchaIsTurnstile && turnstileChallenge) turnstileChallenge.reset();
          else if (captchaEnabled) loadCaptcha();
          status.textContent = '已提交，等待站长审核。';
          status.className = 'form-status form-status--success';
          formWrap.hidden = true;
          openButton.hidden = true;
          var done = el('p', 'friend-form-done', '已提交，等待站长审核。审核通过后会展示在这里。');
          applySection.append(done);
        }).catch(function (err) {
          var message = (err && err.message) || '提交失败，请稍后重试。';
          status.textContent = message;
          status.className = 'form-status form-status--error';
          if (err && err.code === 'invalid_captcha' && captchaEnabled) {
            if (captchaIsTurnstile) {
              if (turnstileChallenge) turnstileChallenge.reset();
              if (captchaError) captchaError.textContent = message;
            } else {
              loadCaptcha();
              if (captchaError) captchaError.textContent = message;
            }
          } else if (err && err.code === 'captcha_unavailable' && captchaError) {
            captchaError.textContent = message;
          }
        }).finally(function () {
          submit.disabled = false;
          submit.textContent = originalLabel;
        });
      });

      formWrap.append(form);
      applySection.append(formWrap);
      openButton.addEventListener('click', function () {
        var open = formWrap.hidden;
        formWrap.hidden = !open;
        openButton.setAttribute('aria-expanded', String(open));
        openButton.textContent = open ? '收起表单' : '申请友链';
        if (open) {
          ensureCaptcha();
          nameInput.focus();
        }
      });
      page.append(applySection);
      container.append(page);
      mainEl.replaceChildren(container);
      setPageMeta('友链', '朋友们的站点与友链申请。');
    });
  }

  /* ---------- 搜索页 ---------- */

  function searchHrefForItem(item) {
    var url = sanitizeHttpUrl(item.url);
    if (url) return url;
    if (item.type === 'post' && item.slug) return '/post/' + encodeURIComponent(item.slug);
    if (item.type === 'page' && item.slug) return '/page/' + encodeURIComponent(item.slug);
    if (item.type === 'moment') return '/moments';
    return '';
  }

  function buildSearchResult(item) {
    var li = el('li');
    var href = searchHrefForItem(item);
    var link = el('a', 'search-result');
    if (href) {
      link.href = href;
      if (isExternalUrl(href)) {
        link.target = '_blank';
        link.rel = 'noopener noreferrer';
      }
    } else {
      link.setAttribute('aria-disabled', 'true');
    }

    var head = el('span', 'search-result-head');
    head.append(el('span', 'search-result-title', item.title || item.slug || '未命名内容'));
    head.append(el('span', 'search-result-type', TYPE_LABELS[item.type] || item.type || '内容'));
    if (href && isExternalUrl(href)) head.append(icon('external', 'external-mark', 13));
    link.append(head);

    if (item.excerpt) link.append(el('span', 'search-result-excerpt', item.excerpt));

    var metaParts = [];
    if (item.group) metaParts.push('分组：' + item.group);
    if (href && isExternalUrl(href)) {
      var host = hostOf(href);
      if (host) metaParts.push(host);
    }
    if (item.created_at) metaParts.push(formatDate(item.created_at));
    if (metaParts.length) link.append(el('span', 'search-result-meta', metaParts.join(' · ')));

    li.append(link);
    return li;
  }

  function renderSearch(route, ctx) {
    var query = route.q || '';
    setPageMeta(query ? '搜索：' + query : '搜索', query
      ? '搜索「' + query + '」的结果。'
      : '搜索文章、页面、瞬间与导航链接。');

    var request = query
      ? apiFetch('/search?' + new URLSearchParams({ q: query, limit: '10' }).toString(), { signal: ctx.signal })
          .then(function (payload) { return { payload: payload, error: null }; })
          .catch(function (error) {
            if (error && error.name === 'AbortError') throw error;
            return { payload: null, error: error };
          })
      : Promise.resolve({ payload: null, error: null });

    return request.then(function (result) {
      if (!isCurrent(ctx)) return;

      var page = el('div', 'search-page');
      var head = el('header', 'search-page-head');
      head.append(el('p', 'eyebrow', '查找'));
      head.append(el('h1', 'page-title', '搜索'));
      head.append(el('p', 'page-lead', '搜索文章、页面、瞬间与导航链接。'));
      page.append(head);

      var form = el('form', 'search-form-large');
      form.setAttribute('role', 'search');
      form.action = '/search';
      form.method = 'get';
      var field = el('div', 'search-field');
      var label = el('label', 'visually-hidden', '搜索关键词');
      label.setAttribute('for', 'search-q');
      var input = el('input', 'search-input');
      input.id = 'search-q';
      input.name = 'q';
      input.type = 'search';
      input.value = query;
      input.maxLength = 100;
      input.placeholder = '输入关键词…';
      input.setAttribute('autocomplete', 'off');
      input.setAttribute('enterkeyhint', 'search');
      field.append(icon('search', 'search-icon', 17), label, input);
      var submit = el('button', 'button', '搜索');
      submit.type = 'submit';
      form.append(field, submit);
      page.append(form);

      form.addEventListener('submit', function (event) {
        event.preventDefault();
        var next = input.value.trim();
        if (!next) {
          if (location.pathname !== '/search' || location.search) navigateTo('/search');
          else input.focus();
          return;
        }
        navigateTo('/search?q=' + encodeURIComponent(next));
      });

      var summary = el('p', 'search-summary');
      page.append(summary);
      var region = el('div');
      page.append(region);

      if (!query) {
        summary.textContent = '';
        region.append(el('p', 'search-hint', '输入关键词开始搜索。可以搜索文章、独立页面、瞬间和导航链接。'));
      } else if (result.error) {
        summary.textContent = '';
        var errorBox = el('div', 'search-empty');
        errorBox.append(el('p', null, friendlyError(result.error)));
        errorBox.append(actionButton('重试搜索', function () { render(); }, true, true));
        region.append(errorBox);
      } else {
        var items = result.payload && Array.isArray(result.payload.data) ? result.payload.data : [];
        var meta = result.payload && result.payload.meta ? result.payload.meta : {};
        var total = Number(meta.count);
        if (!Number.isFinite(total)) total = items.length;
        summary.textContent = '关键词「' + query + '」 · ' + formatNumber(total) + ' 条结果';

        if (!items.length) {
          region.append(el('p', 'search-empty', '没有找到与「' + query + '」相关的内容。可以换个关键词试试。'));
        } else {
          var grouped = {};
          items.forEach(function (item) {
            var type = item.type || 'other';
            if (!grouped[type]) grouped[type] = [];
            grouped[type].push(item);
          });
          var order = TYPE_ORDER.filter(function (type) { return grouped[type]; });
          Object.keys(grouped).forEach(function (type) {
            if (order.indexOf(type) === -1) order.push(type);
          });
          order.forEach(function (type) {
            var group = el('section', 'search-group');
            var groupTitle = el('h2', 'search-group-title');
            groupTitle.append(document.createTextNode(TYPE_LABELS[type] || type));
            groupTitle.append(el('span', 'count', grouped[type].length));
            var list = el('ul', 'search-results');
            grouped[type].forEach(function (item) { list.append(buildSearchResult(item)); });
            group.append(groupTitle, list);
            region.append(group);
          });
        }
      }

      mainEl.replaceChildren(page);
    });
  }

  /* ---------- 归档页 ---------- */

  function renderArchive(route, ctx) {
    return apiFetch('/archive', { signal: ctx.signal }).then(function (payload) {
      if (!isCurrent(ctx)) return;

      var buckets = Array.isArray(payload.data) ? payload.data : [];
      var merged = {};
      buckets.forEach(function (bucket) {
        var year = Number(bucket.year);
        var month = Number(bucket.month);
        var count = Number(bucket.count);
        if (!Number.isFinite(year) || !Number.isFinite(month) || !Number.isFinite(count) || count <= 0) return;
        var key = year + '-' + month;
        if (!merged[key]) merged[key] = { year: year, month: month, count: 0 };
        merged[key].count += count;
      });

      var byYear = {};
      Object.keys(merged).forEach(function (key) {
        var bucket = merged[key];
        if (!byYear[bucket.year]) byYear[bucket.year] = { year: bucket.year, total: 0, months: [] };
        byYear[bucket.year].months.push(bucket);
        byYear[bucket.year].total += bucket.count;
      });
      var years = Object.keys(byYear).map(Number).sort(function (a, b) { return b - a; });
      var totalPosts = 0;
      years.forEach(function (year) {
        byYear[year].months.sort(function (a, b) { return b.month - a.month; });
        totalPosts += byYear[year].total;
      });

      var page = el('div', 'archive-page');
      page.append(pageHead({
        eyebrow: '时间',
        title: '归档',
        lead: '按发布时间浏览走过的日子。',
        count: totalPosts ? formatNumber(totalPosts) + ' 篇文章 · ' + years.length + ' 个年份' : '暂无文章'
      }));
      page.append(el('p', 'archive-note', '点击年份展开月份，条目对应该月发布的文章数量。'));

      if (!years.length) {
        var empty = el('div', 'empty-state');
        empty.append(el('p', null, '还没有可以归档的文章。'));
        empty.append(buttonLink('回到首页', '/', true, true));
        page.append(empty);
      } else {
        var list = el('div', 'archive-list');
        years.forEach(function (year, yearIndex) {
          var yearData = byYear[year];
          var details = document.createElement('details');
          details.className = 'archive-year';
          details.open = yearIndex === 0;

          var summary = document.createElement('summary');
          summary.className = 'archive-year-summary';
          summary.append(el('span', 'archive-year-title', year + ' 年'));
          summary.append(el('span', 'archive-year-count', formatNumber(yearData.total) + ' 篇'));
          summary.append(icon('chevron', 'archive-chevron', 16));

          var maxCount = 1;
          yearData.months.forEach(function (bucket) {
            if (bucket.count > maxCount) maxCount = bucket.count;
          });

          var months = el('ul', 'archive-months');
          yearData.months.forEach(function (bucket) {
            var row = el('li', 'archive-month');
            row.title = year + ' 年 ' + bucket.month + ' 月 · ' + bucket.count + ' 篇文章';
            row.append(el('span', 'archive-month-name', bucket.month + ' 月'));
            var bar = el('div', 'archive-bar');
            bar.setAttribute('aria-hidden', 'true');
            var fill = el('span', 'archive-bar-fill');
            fill.style.width = Math.max(5, Math.round(bucket.count / maxCount * 100)) + '%';
            bar.append(fill);
            row.append(bar, el('span', 'archive-month-count', formatNumber(bucket.count) + ' 篇'));
            months.append(row);
          });

          details.append(summary, months);
          list.append(details);
        });
        page.append(list);
      }

      mainEl.replaceChildren(page);
      setPageMeta('归档', totalPosts
        ? '共 ' + totalPosts + ' 篇文章，按发布时间归档。'
        : '按发布时间归档。');
    });
  }

  /* ---------- 渲染与路由 ---------- */

  function isCurrent(ctx) {
    if (!ctx) return false;
    // Hydrated server-rendered widgets may carry a context without a signal;
    // they are current until their DOM is replaced.
    if (!ctx.signal) return true;
    return !ctx.signal.aborted && ctx.seq === state.renderToken;
  }

  // html { scroll-behavior: smooth } would turn route changes into an
  // animated scroll and replay the hero morph. Route changes must jump.
  function jumpToTop() {
    var root = document.documentElement;
    var previous = root.style.scrollBehavior;
    root.style.scrollBehavior = 'auto';
    try {
      window.scrollTo({ top: 0, left: 0, behavior: 'instant' });
    } catch (err) {
      window.scrollTo(0, 0);
    }
    root.style.scrollBehavior = previous;
    updateHeaderState();
  }

  async function render() {
    if (!mainEl) return;
    clearProbeTimer();

    var route = parseRoute(location.pathname, location.search);
    state.route = route;
    document.body.classList.remove('has-hero', 'hero-done', 'hero-nav');
    // Keep the header inert while a hero route is still loading. Without this
    // the menu and real brand flash in the skeleton frame before the hero is
    // mounted, then disappear again.
    var wantsHero = route.name === 'home'
      && !location.search
      && !state.heroSeen;
    document.body.classList.toggle('hero-pending', wantsHero);
    document.documentElement.classList.toggle('hero-first-pending', wantsHero);
    clearHeroMorph();
    if (wantsHero && menuToggle) menuToggle.tabIndex = -1;
    closeMenu();
    var seq = state.renderToken + 1;
    state.renderToken = seq;
    if (state.controller) state.controller.abort();
    var controller = new AbortController();
    state.controller = controller;
    var ctx = { seq: seq, signal: controller.signal, route: route };

    setActiveNav(activeNavFor(route.name));

    if (route.name === 'notfound') {
      if (!state.site) {
        try { await loadSite(); } catch (err) { /* 404 页面仍要显示 */ }
      }
      document.body.classList.remove('hero-pending');
      document.documentElement.classList.remove('hero-first-pending');
      renderNotFound();
      jumpToTop();
      return;
    }

    showSkeleton(skeletonFor(route));
    jumpToTop();

    try {
      if (!state.site) {
        await loadSite();
        if (!isCurrent(ctx)) return;
      }
      if (state.site && state.site.site && state.site.site.private) {
        document.body.classList.remove('hero-pending');
        document.documentElement.classList.remove('hero-first-pending');
        rememberHeroSeen();
        renderPrivate();
        return;
      }

      switch (route.name) {
        case 'home':
        case 'category':
        case 'tag':
          await renderList(route, ctx);
          break;
        case 'post':
          await renderPost(route, ctx);
          break;
        case 'page':
          await renderPageView(route, ctx);
          break;
        case 'moments':
          await renderMoments(ctx);
          break;
        case 'links':
          await renderLinks(route, ctx);
          break;
        case 'detection':
          await renderDetection(ctx);
          break;
        case 'nav':
          await renderNav(route, ctx);
          break;
        case 'search':
          await renderSearch(route, ctx);
          break;
        case 'archive':
          await renderArchive(route, ctx);
          break;
        default:
          renderNotFound();
      }

      if (isCurrent(ctx)) {
        document.body.classList.remove('hero-pending');
        document.documentElement.classList.remove('hero-first-pending');
        if (!document.body.classList.contains('has-hero')) rememberHeroSeen();
        mainEl.setAttribute('aria-busy', 'false');
        if (document.body.classList.contains('has-hero') && !prefersReducedMotion()) {
          // mountHeroMorph() measures once and applies the current scroll
          // position synchronously, so no extra frame is needed here.
          mountHeroMorph();
        }
        warmOfflineCache();
      }
    } catch (err) {
      if (err && err.name === 'AbortError') return;
      if (!isCurrent(ctx)) return;
      document.body.classList.remove('hero-pending');
      document.documentElement.classList.remove('hero-first-pending');
      if (err && err.status === 404) {
        renderMissing('内容不存在', '这个地址没有对应的内容，可能是链接有误。');
        return;
      }
      renderLoadError(err);
    }
  }

  // Public pages are server-rendered (MPA). JavaScript only hydrates
  // interactive widgets; it never fetches page data or replaces #main.
  function enhanceServerContent() {
    Array.prototype.forEach.call(document.querySelectorAll('.prose'), function (root) {
      enhanceContent(root);
    });
  }

  function initServerComments() {
    var article = document.querySelector('article.article-shell[data-post-slug]');
    if (!article || article.getAttribute('data-comments') !== '1') return;
    var slug = article.getAttribute('data-post-slug') || '';
    try { slug = decodeURIComponent(slug); } catch (err) { /* keep raw slug */ }
    if (!slug) return;
    state.renderToken += 1;
    var controller = new AbortController();
    var ctx = {
      seq: state.renderToken,
      signal: controller.signal,
      route: { name: 'post', slug: slug, path: location.pathname }
    };
    initComments(article, { slug: slug }, {}, ctx);
  }

  // Server-rendered navigation: filtering and per-group open state only.
  function initServerNav() {
    var page = document.querySelector('[data-nav-page]');
    if (!page) return;
    var input = page.querySelector('#nav-filter');
    var clear = page.querySelector('[data-nav-clear]');
    var status = page.querySelector('[data-nav-status]');
    var noResults = page.querySelector('[data-nav-no-results]');
    if (!input) return;

    function badgeFor(box) {
      var badge = document.createElement('span');
      badge.className = 'nav-icon-badge tone-' + (box.getAttribute('data-nav-tone') || '0');
      badge.textContent = box.getAttribute('data-nav-initial') || '·';
      return badge;
    }

    function bindIcon(box) {
      var img = box.querySelector('img');
      if (!img) return;
      function fallback() {
        box.classList.remove('nav-icon--has-image');
        box.replaceChildren(badgeFor(box));
      }
      img.addEventListener('error', fallback);
      if (img.complete && img.naturalWidth === 0) fallback();
    }

    var records = Array.prototype.map.call(page.querySelectorAll('[data-nav-group]'), function (details) {
      var entries = Array.prototype.map.call(details.querySelectorAll('[data-nav-item]'), function (item) {
        return {
          el: item,
          text: String(item.getAttribute('data-nav-search') || '').toLowerCase()
        };
      });
      var key = details.getAttribute('data-nav-key') || '';
      var stored = readNavPreference(key);
      var savedOpen = stored === null ? details.open : stored;
      details.open = savedOpen;
      var summary = details.querySelector('summary');
      if (summary) {
        summary.addEventListener('click', function () {
          window.setTimeout(function () {
            savedOpen = details.open;
            writeNavPreference(key, details.open);
          }, 0);
        });
      }
      Array.prototype.forEach.call(details.querySelectorAll('[data-nav-icon]'), bindIcon);
      return {
        details: details,
        entries: entries,
        countEl: details.querySelector('[data-nav-count]'),
        totalLabel: entries.length + ' 个链接',
        savedOpen: savedOpen
      };
    });

    function applyFilter() {
      var query = input.value.trim().toLowerCase();
      var terms = query.split(/\s+/).filter(Boolean);
      var matched = 0;
      records.forEach(function (record) {
        var visible = 0;
        record.entries.forEach(function (entry) {
          var hit = !terms.length || terms.every(function (term) {
            return entry.text.indexOf(term) !== -1;
          });
          entry.el.hidden = !hit;
          if (hit) visible += 1;
        });
        record.details.hidden = terms.length > 0 && visible === 0;
        if (record.countEl) record.countEl.textContent = terms.length ? visible + ' 个链接' : record.totalLabel;
        if (terms.length && visible > 0) record.details.open = true;
        if (!terms.length) record.details.open = record.savedOpen;
        matched += visible;
      });
      setHidden(noResults, !(terms.length && matched === 0));
      setHidden(clear, !query);
      if (!terms.length) {
        status.textContent = '';
      } else if (matched === 0) {
        status.textContent = '没有匹配的链接。';
      } else {
        status.textContent = '找到 ' + formatNumber(matched) + ' 个链接。';
      }
    }

    input.addEventListener('input', applyFilter);
    input.addEventListener('keydown', function (event) {
      if (event.key === 'Escape' && input.value) {
        input.value = '';
        applyFilter();
      }
    });
    if (clear) {
      clear.addEventListener('click', function () {
        input.value = '';
        applyFilter();
        input.focus();
      });
    }
  }

  function initSearchClear() {
    Array.prototype.forEach.call(document.querySelectorAll('[data-search-clear]'), function (clear) {
      var field = clear.closest('.search-field');
      var input = field && field.querySelector('.search-input');
      if (!input) return;
      function sync() {
        setHidden(clear, !input.value);
      }
      input.addEventListener('input', sync);
      clear.addEventListener('click', function () {
        input.value = '';
        sync();
        input.focus();
      });
      sync();
    });
  }

  // Server-rendered friend-link application form.
  function initFriendApply() {
    var form = document.querySelector('[data-friend-form]');
    if (!form) return;
    var section = form.closest('[data-friend-apply]') || form.parentNode;
    var formWrap = form.closest('[data-friend-form-wrap]') || form.parentNode;
    var toggle = section ? section.querySelector('[data-friend-toggle]') : null;
    if (!formWrap) return;

    var nameInput = form.querySelector('[name="name"]');
    var urlInput = form.querySelector('[name="url"]');
    var iconInput = form.querySelector('[name="icon"]');
    var emailInput = form.querySelector('[name="email"]');
    var honeypotInput = form.querySelector('[name="website"]');
    var submit = form.querySelector('[data-friend-submit]');
    var status = form.querySelector('[data-friend-status]');
    var captchaEnabled = form.getAttribute('data-captcha-enabled') === '1';
    var captchaType = form.getAttribute('data-captcha-type') || '';
    var captchaSitekey = form.getAttribute('data-captcha-sitekey') || '';
    var captchaIsTurnstile = captchaEnabled && captchaType === 'turnstile' && Boolean(captchaSitekey);
    var captchaTurnstileContainer = form.querySelector('[data-captcha-turnstile]');
    var captchaQuestion = form.querySelector('[data-captcha-question]');
    var captchaInput = form.querySelector('[data-captcha-input]');
    var captchaRefresh = form.querySelector('[data-captcha-refresh]');
    var captchaId = '';
    var turnstileChallenge = null;
    var errors = {};
    Array.prototype.forEach.call(form.querySelectorAll('[data-error-for]'), function (node) {
      errors[node.getAttribute('data-error-for')] = node;
    });
    if (captchaIsTurnstile && captchaTurnstileContainer) {
      turnstileChallenge = createTurnstileChallenge(
        captchaTurnstileContainer, captchaSitekey, errors.captcha || null, { autoRender: false }
      );
    }

    function loadCaptcha() {
      if (!captchaEnabled || captchaIsTurnstile) return;
      captchaId = '';
      if (captchaQuestion) captchaQuestion.textContent = '正在加载验证…';
      if (errors.captcha) errors.captcha.textContent = '';
      apiFetch('/captcha', { cache: 'no-store' }).then(function (res) {
        var data = res.data || {};
        captchaId = data.id || '';
        if (captchaQuestion) captchaQuestion.textContent = data.question || '';
      }).catch(function () {
        if (captchaQuestion) captchaQuestion.textContent = '验证码加载失败';
        if (errors.captcha) errors.captcha.textContent = '验证码加载失败，请点击刷新重试。';
      });
    }

    function ensureCaptcha() {
      if (!captchaEnabled) return;
      if (captchaIsTurnstile) {
        if (turnstileChallenge) turnstileChallenge.render();
      } else if (!captchaId) {
        loadCaptcha();
      }
    }

    function resetCaptcha() {
      if (!captchaEnabled) return;
      if (captchaIsTurnstile) {
        if (turnstileChallenge) turnstileChallenge.reset();
      } else {
        loadCaptcha();
      }
    }

    function clearErrors() {
      Object.keys(errors).forEach(function (key) { errors[key].textContent = ''; });
      [nameInput, urlInput, iconInput, emailInput, captchaInput].forEach(function (input) {
        if (input) input.removeAttribute('aria-invalid');
      });
    }

    function fail(input, key, message) {
      if (errors[key]) errors[key].textContent = message;
      if (input) input.setAttribute('aria-invalid', 'true');
    }

    function setOpen(open) {
      formWrap.hidden = !open;
      if (toggle) {
        toggle.setAttribute('aria-expanded', String(open));
        toggle.textContent = open ? '收起表单' : '申请友链';
      }
      if (open) {
        ensureCaptcha();
        if (nameInput) nameInput.focus();
      }
    }

    if (toggle) {
      toggle.addEventListener('click', function () {
        setOpen(formWrap.hidden);
      });
    } else {
      formWrap.hidden = false;
      ensureCaptcha();
    }
    if (captchaRefresh) captchaRefresh.addEventListener('click', function () {
      if (captchaEnabled) resetCaptcha();
    });

    form.addEventListener('submit', function (event) {
      event.preventDefault();
      clearErrors();
      status.textContent = '';
      status.className = 'form-status';
      var name = nameInput.value.trim();
      var url = urlInput.value.trim();
      var icon = iconInput.value.trim();
      var email = emailInput.value.trim();
      var firstInvalid = null;

      if (!name) {
        fail(nameInput, 'name', '请填写网站名称。');
        firstInvalid = firstInvalid || nameInput;
      } else if (Array.from(name).length > 80) {
        fail(nameInput, 'name', '网站名称不能超过 80 个字符。');
        firstInvalid = firstInvalid || nameInput;
      }
      var parsedUrl = null;
      try { parsedUrl = new URL(url, location.href); } catch (err) { parsedUrl = null; }
      if (!url) {
        fail(urlInput, 'url', '请填写网站 URL。');
        firstInvalid = firstInvalid || urlInput;
      } else if (!parsedUrl || (parsedUrl.protocol !== 'http:' && parsedUrl.protocol !== 'https:')) {
        fail(urlInput, 'url', '请输入有效的 http:// 或 https:// 地址。');
        firstInvalid = firstInvalid || urlInput;
      }
      if (icon) {
        var parsedIcon = null;
        try { parsedIcon = new URL(icon, location.href); } catch (err) { parsedIcon = null; }
        if (!parsedIcon || (parsedIcon.protocol !== 'http:' && parsedIcon.protocol !== 'https:')) {
          fail(iconInput, 'icon', 'Icon 需为有效的 http:// 或 https:// 地址。');
          firstInvalid = firstInvalid || iconInput;
        }
      }
      if (email && !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) {
        fail(emailInput, 'email', '请输入有效的邮箱地址。');
        firstInvalid = firstInvalid || emailInput;
      }
      if (captchaEnabled) {
        if (captchaIsTurnstile) {
          if (!turnstileChallenge || !turnstileChallenge.getToken()) {
            var captchaFocusTarget = turnstileChallenge ? turnstileChallenge.getFocusTarget() : submit;
            fail(captchaFocusTarget, 'captcha', turnstileChallenge ? turnstileChallenge.getValidationMessage() : '请完成人机验证。');
            firstInvalid = firstInvalid || captchaFocusTarget;
          }
        } else if (!captchaId || !captchaInput || !captchaInput.value.trim()) {
          fail(captchaInput, 'captcha', captchaId ? '请输入验证码。' : '验证码尚未加载，请点击刷新。');
          firstInvalid = firstInvalid || captchaInput;
        }
      }
      if (firstInvalid) {
        firstInvalid.focus();
        return;
      }

      var body = { name: name, url: url };
      if (icon) body.icon = icon;
      if (email) body.email = email;
      if (honeypotInput && honeypotInput.value) body.website = honeypotInput.value;
      if (captchaEnabled) {
        if (captchaIsTurnstile) {
          body.captcha_token = turnstileChallenge ? turnstileChallenge.getToken() : '';
        } else {
          body.captcha_id = captchaId;
          body.captcha_answer = captchaInput.value.trim();
        }
      }

      var originalLabel = submit.textContent;
      submit.disabled = true;
      submit.textContent = '提交中…';
      apiFetch('/links/apply', { method: 'POST', body: body }).then(function () {
        form.reset();
        resetCaptcha();
        formWrap.hidden = true;
        if (toggle) toggle.hidden = true;
        var done = document.createElement('div');
        done.className = 'friend-form-done';
        done.append(document.createTextNode('已提交，等待站长审核。审核通过后会展示在这里。'));
        var back = document.createElement('a');
        back.className = 'button button-secondary';
        back.href = '/links';
        back.textContent = '返回友链';
        done.append(back);
        (section || formWrap.parentNode).append(done);
      }).catch(function (err) {
        var message = (err && err.message) || '提交失败，请稍后重试。';
        status.textContent = message;
        status.className = 'form-status form-status--error';
        if (err && err.code === 'invalid_captcha' && captchaEnabled) {
          resetCaptcha();
          if (errors.captcha) errors.captcha.textContent = message;
        } else if (err && err.code === 'captcha_unavailable' && errors.captcha) {
          errors.captcha.textContent = message;
        }
      }).finally(function () {
        submit.disabled = false;
        submit.textContent = originalLabel;
      });
    });
  }

  // Unlock an encrypted post without relying on the old client-side renderer.
  function initServerPostLock() {
    var article = document.querySelector('article.article-shell[data-post-slug]');
    if (!article) return;
    var lock = article.querySelector('[data-post-lock]');
    var form = lock && lock.querySelector('[data-post-lock-form]');
    var content = article.querySelector('[data-post-content]');
    if (!lock || !form || !content) return;
    var input = form.querySelector('[data-post-lock-input]');
    var button = form.querySelector('[data-post-lock-submit]');
    var error = lock.querySelector('[data-post-lock-error]');
    var slug = article.getAttribute('data-post-slug') || '';

    function showError(message) {
      if (!error) return;
      error.textContent = message;
      error.hidden = false;
    }

    form.addEventListener('submit', function (event) {
      event.preventDefault();
      if (!input || !input.value) {
        showError('请输入访问口令。');
        if (input) input.focus();
        return;
      }
      if (error) error.hidden = true;
      button.disabled = true;
      button.textContent = '解锁中…';
      apiFetch('/posts/' + encodeURIComponent(slug) + '/unlock', {
        method: 'POST',
        body: { password: input.value }
      }).then(function (res) {
        var data = (res && res.data) || {};
        content.innerHTML = typeof data.content_html === 'string' ? data.content_html : '';
        if (!content.textContent.trim() && !content.querySelector('img, video, iframe, table, pre')) {
          content.append(el('p', null, '这篇文章暂时没有正文内容。'));
        }
        enhanceContent(content);
        content.hidden = false;
        lock.remove();
      }).catch(function (err) {
        showError(err && err.message ? err.message : '口令错误，请重试。');
        if (input) input.select();
        button.disabled = false;
        button.textContent = '解锁阅读';
      });
    });
  }

  function setupNewsletterForm() {
    var form = document.getElementById('newsletter-form');
    if (!form) return;
    var emailInput = document.getElementById('newsletter-email');
    var submitBtn = document.getElementById('newsletter-submit');
    var statusEl = document.getElementById('newsletter-status');
    function setStatus(message, stateName) {
      if (!statusEl) return;
      statusEl.textContent = message || '';
      statusEl.className = 'newsletter-status' + (stateName ? ' is-' + stateName : '');
    }
    form.addEventListener('submit', function (event) {
      event.preventDefault();
      if (!emailInput || !submitBtn) return;
      var email = emailInput.value.trim();
      if (!email) {
        setStatus('请输入邮箱地址。', 'error');
        emailInput.focus();
        return;
      }
      submitBtn.disabled = true;
      setStatus('正在提交…', '');
      var website = document.getElementById('newsletter-website');
      fetch(location.origin + '/api/v1/newsletter/subscribe', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', 'X-Mote-Newsletter-Form': '1' },
        body: JSON.stringify({ email: email, website: website ? website.value : '' })
      }).then(function (res) {
        return res.json().catch(function () { return {}; }).then(function (body) {
          return { ok: res.ok, body: body };
        });
      }).then(function (result) {
        if (result.ok) {
          setStatus('如果该邮箱尚未订阅，请查收确认邮件。', 'success');
          emailInput.value = '';
        } else {
          var err = result.body && result.body.error;
          setStatus((err && err.message) || '提交失败，请稍后再试。', 'error');
        }
      }).catch(function () {
        setStatus('网络异常，请稍后再试。', 'error');
      }).then(function () {
        submitBtn.disabled = false;
      });
    });
  }

  function init() {
    if (!mainEl) return;
    primeBranding();
    setupTheme();
    setupMenu();
    setupScrollEffects();
    setupFilterLinks();
    setupBackToTop();
    setupNewsletterForm();
    initServerHero();
    window.addEventListener('online', function () {
      clearOffline();
      hideOfflineNotice();
    });
    window.addEventListener('offline', function () {
      markOffline();
    });
    document.addEventListener('visibilitychange', function () {
      if (document.hidden || !offlineRetryNeeded) return;
      if (offlineRetryTimer) {
        window.clearTimeout(offlineRetryTimer);
        offlineRetryTimer = 0;
      }
      probeOfflineRecovery();
    });
    setupLightbox();
    // The detection dashboard is live data with no SEO value; render it after
    // the server-rendered shell so the static page is never mistaken for the
    // final dashboard.
    if (mainEl.querySelector('[data-page="detection"]')) {
      render();
      return;
    }
    enhanceServerContent();
    initServerComments();
    hydrateServerMoments();
    initServerNav();
    initSearchClear();
    initFriendApply();
    initServerPostLock();
    // Site config only decorates the shell (footer, modules, favicon). It is
    // not page data: the article body is already in the server HTML.
    loadSite().catch(function () {});
  }

  init();
}());
