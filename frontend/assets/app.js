/* ==========================================================================
 * Mote 公共前端
 *
 * 零构建、无依赖。使用 History API 做站内路由，所有页面数据来自 Mote 的
 * 公开 API（默认 /api/v1）。除服务端渲染的 content_html 外，所有接口字段
 * 一律通过 textContent 写入 DOM。
 * ========================================================================== */
(function () {
  'use strict';

  /* ---------- 配置与常量 ---------- */

  var cfg = window.MOTE_CONFIG || {};
  var API = String(cfg.apiBase || location.origin).replace(/\/$/, '') + '/api/v1';
  var BACKEND = String(cfg.backendUrl || '').replace(/\/+$/, '');
  var THEME_KEY = 'mote.theme';
  var NAV_STORAGE_PREFIX = 'mote.nav.';
  var DEFAULT_SITE_TITLE = 'Mote';
  var DEFAULT_SITE_DESCRIPTION = '轻量博客与导航';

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
  var themeToggle = document.getElementById('theme-toggle');
  var metaDescriptionEl = document.querySelector('meta[name="description"]');
  var metaThemeColorEl = document.getElementById('meta-theme-color');

  /* ---------- 运行状态 ---------- */

  var state = {
    site: null,
    renderToken: 0,
    controller: null,
    route: null,
    pageMeta: { title: '', description: '' }
  };

  var sitePromise = null;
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
    if (!chars.length) return 'M';
    var first = chars[0];
    if (/^[a-z]$/i.test(first)) return first.toUpperCase();
    return first;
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
    return site.title || cfg.siteName || DEFAULT_SITE_TITLE;
  }

  function siteDescription() {
    var site = me();
    return site.description || cfg.description || DEFAULT_SITE_DESCRIPTION;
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

  function formatWithOptions(timestamp, options) {
    var date = toDate(timestamp);
    if (!date) return '';
    var opts = {};
    Object.keys(options || {}).forEach(function (key) { opts[key] = options[key]; });
    var tz = siteTimezone();
    if (tz) opts.timeZone = tz;
    try {
      return new Intl.DateTimeFormat('zh-CN', opts).format(date);
    } catch (err) {
      delete opts.timeZone;
      try {
        return new Intl.DateTimeFormat('zh-CN', opts).format(date);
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
      var parts = new Intl.DateTimeFormat('zh-CN', opts).formatToParts(date);
      return parts
        .filter(function (part) { return part.type !== 'literal'; })
        .map(function (part) { return part.value; })
        .join('.');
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
      return new Intl.NumberFormat('zh-CN').format(number);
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
    if (value.charAt(0) === '/') {
      // 前后端分开部署时，后端的相对媒体地址需要拼接 backendUrl。
      if (BACKEND && cfg.apiBase) return BACKEND + value;
      return value;
    }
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

  function apiFetch(path, options) {
    var opts = options || {};
    var request = {
      method: opts.method || 'GET',
      credentials: 'omit',
      signal: opts.signal,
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
          var error = payload && payload.error ? payload.error : null;
          var message = error && error.message ? String(error.message) : '';
          if (!hasChinese(message)) message = statusMessage(response.status);
          throw new ApiError(message, error && error.code ? error.code : 'http_' + response.status, response.status);
        }
        return payload;
      });
    }).catch(function (err) {
      if (err && err.name === 'AbortError') throw err;
      if (err instanceof ApiError) throw err;
      throw new ApiError('网络连接失败，请检查网络后重试。', 'network', 0);
    });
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
    if (themeToggle) {
      var label = effectiveTheme() === 'dark' ? '切换到浅色主题' : '切换到深色主题';
      themeToggle.setAttribute('aria-label', label);
      themeToggle.setAttribute('title', label);
    }
  }

  function setupTheme() {
    if (!themeToggle) return;
    syncThemeColor();
    themeToggle.addEventListener('click', function () {
      var next = effectiveTheme() === 'dark' ? 'light' : 'dark';
      document.documentElement.setAttribute('data-theme', next);
      try {
        localStorage.setItem(THEME_KEY, next);
      } catch (err) { /* 忽略存储不可用 */ }
      syncThemeColor();
    });
    if (window.matchMedia) {
      var media = window.matchMedia('(prefers-color-scheme: dark)');
      var onChange = function () {
        if (!document.documentElement.getAttribute('data-theme')) syncThemeColor();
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

  function setupHeaderScroll() {
    if (!headerEl) return;
    var update = function () {
      headerEl.classList.toggle('is-scrolled', window.scrollY > 4);
    };
    update();
    window.addEventListener('scroll', update, { passive: true });
  }

  function setActiveNav(name) {
    if (!primaryNav) return;
    var links = primaryNav.querySelectorAll('a[data-nav]');
    Array.prototype.forEach.call(links, function (link) {
      if (link.getAttribute('data-nav') === name) link.setAttribute('aria-current', 'page');
      else link.removeAttribute('aria-current');
    });
  }

  function activeNavFor(routeName) {
    if (routeName === 'post' || routeName === 'category' || routeName === 'tag' || routeName === 'page') return 'home';
    if (routeName === 'moments' || routeName === 'nav' || routeName === 'archive' || routeName === 'search') return routeName;
    return 'home';
  }

  /* ---------- 站点信息 ---------- */

  function rssHref() {
    return BACKEND ? BACKEND + '/feed.xml' : '/feed.xml';
  }

  function applySite(data) {
    var site = data && data.site ? data.site : {};
    var title = site.title || cfg.siteName || DEFAULT_SITE_TITLE;
    var description = site.description || cfg.description || DEFAULT_SITE_DESCRIPTION;

    setText('brand-name', title);
    setText('brand-tagline', description);
    setText('footer-name', title);
    setText('footer-desc', description);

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
      copyright.textContent = '© ' + year + ' ' + title;
    }

    var rss = document.getElementById('footer-rss');
    if (rss) rss.setAttribute('href', rssHref());

    var version = '';
    if (data && data.version) {
      version = data.version.display || data.version.version || '';
    }
    if (!version) version = cfg.version || '';
    var versionEl = document.getElementById('footer-version');
    if (versionEl) {
      versionEl.textContent = version ? ' · ' + (String(version).charAt(0) === 'v' ? version : 'v' + version) : '';
    }

    refreshPageMeta();
  }

  function loadSite() {
    if (sitePromise) return sitePromise;
    sitePromise = apiFetch('/site').then(function (payload) {
      state.site = payload.data || {};
      applySite(state.site);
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
    document.title = title ? title + ' · ' + base : base;
    if (metaDescriptionEl) {
      metaDescriptionEl.setAttribute('content', truncateChars(description || siteDescription(), 180));
    }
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

  function navigateTo(url) {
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
    closeMenu();
    if (next === current) {
      render();
      return;
    }
    history.pushState({}, '', next);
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
      event.preventDefault();
      if (headerEl && headerEl.contains(anchor)) closeMenu();
      navigateTo(target.href);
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

  function renderState(options) {
    var section = el('section', 'state-page');
    if (options.alert) section.setAttribute('role', 'alert');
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
    var status = err && err.status ? 'HTTP ' + err.status : '';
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
    if (page > 1) params.set('page', String(page));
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
    aboutCard.append(el('p', 'sidebar-note', siteDescription()));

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
    mainEl.replaceChildren(container);

    setPageMeta(metaTitle, metaDescription);
  }

  /* ---------- 文章页 ---------- */

  function enhanceContent(root) {
    if (!root) return;
    var images = root.querySelectorAll('img');
    Array.prototype.forEach.call(images, function (img) {
      img.setAttribute('loading', 'lazy');
      img.setAttribute('decoding', 'async');
      img.addEventListener('error', function () {
        img.classList.add('img-error');
      }, { once: true });
    });
  }

  function articleMetaItem(text) {
    return el('span', 'meta-item', text);
  }

  function buildNeighborNav(neighbors) {
    if (!neighbors) return null;
    var prev = neighbors.prev;
    var next = neighbors.next;
    if (!prev && !next) return null;

    var nav = el('nav', 'post-nav');
    nav.setAttribute('aria-label', '上一篇与下一篇');

    function addNeighbor(item, label, direction, placeholder) {
      if (!item || !item.slug) {
        if (placeholder) nav.append(el('div', 'post-nav-link post-nav-placeholder'));
        return;
      }
      var link = el('a', 'post-nav-link' + (direction === 'next' ? ' post-nav-link--next' : ''));
      link.href = '/post/' + encodeURIComponent(item.slug);
      link.append(el('span', 'post-nav-label', label));
      link.append(el('span', 'post-nav-title', item.title || '未命名文章'));
      nav.append(link);
    }

    addNeighbor(prev, '上一篇', 'prev', Boolean(next));
    addNeighbor(next, '下一篇', 'next', Boolean(prev));
    return nav;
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

    var neighborNav = buildNeighborNav(meta.neighbors);
    if (neighborNav) {
      var footer = el('footer', 'article-footer');
      footer.append(neighborNav);
      article.append(footer);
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

  function commentNode(node, formApi) {
    var comment = node.comment || {};
    var item = el('li', 'comment');
    var name = comment.name || '访客';
    var avatar = el('span', 'comment-avatar tone-' + toneFor(name), initialOf(name));
    avatar.setAttribute('aria-hidden', 'true');

    var main = el('div', 'comment-main');
    var head = el('div', 'comment-head');
    head.append(el('span', 'comment-name', name));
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

  function createCommentForm(meta, post, ctx, handlers) {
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
    honeyLabel.setAttribute('for', 'comment-website');
    var honeyInput = el('input');
    honeyInput.id = 'comment-website';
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
    nameLabel.setAttribute('for', 'comment-name');
    nameLabel.append(el('span', 'optional', '（必填）'));
    var nameInput = el('input', 'form-input');
    nameInput.id = 'comment-name';
    nameInput.name = 'name';
    nameInput.type = 'text';
    nameInput.maxLength = 40;
    nameInput.required = true;
    nameInput.autocomplete = 'nickname';
    nameInput.placeholder = '怎么称呼你？';
    var nameError = el('p', 'form-error');
    nameError.id = 'comment-name-error';
    nameError.setAttribute('aria-live', 'polite');
    nameInput.setAttribute('aria-describedby', 'comment-name-error');
    nameField.append(nameLabel, nameInput, nameError);

    var emailField = el('div', 'form-field');
    var emailLabel = el('label', 'form-label', '邮箱 ');
    emailLabel.setAttribute('for', 'comment-email');
    emailLabel.append(el('span', 'optional', '（选填，不公开）'));
    var emailInput = el('input', 'form-input');
    emailInput.id = 'comment-email';
    emailInput.name = 'email';
    emailInput.type = 'email';
    emailInput.maxLength = 160;
    emailInput.autocomplete = 'email';
    emailInput.placeholder = 'you@example.com';
    var emailError = el('p', 'form-error');
    emailError.id = 'comment-email-error';
    emailError.setAttribute('aria-live', 'polite');
    emailInput.setAttribute('aria-describedby', 'comment-email-error');
    emailField.append(emailLabel, emailInput, emailError);

    row.append(nameField, emailField);
    form.append(row);

    var contentField = el('div', 'form-field');
    var contentLabel = el('label', 'form-label', '评论内容 ');
    contentLabel.setAttribute('for', 'comment-content');
    contentLabel.append(el('span', 'optional', '（2–2000 字）'));
    var contentInput = el('textarea', 'form-textarea');
    contentInput.id = 'comment-content';
    contentInput.name = 'content';
    contentInput.required = true;
    contentInput.maxLength = 2000;
    contentInput.rows = 5;
    contentInput.placeholder = '写下你的想法…';
    var contentHint = el('p', 'form-hint', meta.moderation_required ? '提交后需等待审核。' : '支持纯文本，换行会保留。');
    var contentError = el('p', 'form-error');
    contentError.id = 'comment-content-error';
    contentError.setAttribute('aria-live', 'polite');
    contentInput.setAttribute('aria-describedby', 'comment-content-error comment-content-hint');
    contentHint.id = 'comment-content-hint';
    contentField.append(contentLabel, contentInput, contentHint, contentError);
    form.append(contentField);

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
        website: ''
      };
      if (parentId !== null && parentId !== undefined) body.parent_id = parentId;

      apiFetch('/posts/' + encodeURIComponent(post.slug || '') + '/comments', {
        method: 'POST',
        body: body,
        signal: ctx.signal
      }).then(function (payload) {
        if (!isCurrent(ctx)) return;
        setStatus('', '');
        handlers.onSubmitted(payload);
      }).catch(function (err) {
        if (err && err.name === 'AbortError') return;
        if (!isCurrent(ctx)) return;
        var message = friendlyError(err);
        if (err && err.code === 'comments_disabled') message = '评论功能已关闭。';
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

  function buildMomentCard(moment) {
    var item = el('li', 'moment-item');

    var rail = el('div', 'moment-rail');
    rail.append(el('span', 'moment-date', formatMonthDay(moment.created_at) || '—'));
    rail.append(el('span', 'moment-year', formatYear(moment.created_at)));

    var card = el('div', 'moment-card');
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
        link.target = '_blank';
        link.rel = 'noopener noreferrer';
        link.setAttribute('aria-label', '查看第 ' + (index + 1) + ' 张图片');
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

    var footer = el('div', 'moment-footer');
    footer.append(el('span', null, '发布于'));
    var time = document.createElement('time');
    var iso = isoDate(moment.created_at);
    if (iso) time.setAttribute('datetime', iso);
    time.textContent = formatDateTime(moment.created_at);
    footer.append(time);
    card.append(footer);

    item.append(rail, card);
    return item;
  }

  async function renderMoments(ctx) {
    var payload = await apiFetch('/moments', { signal: ctx.signal });
    if (!isCurrent(ctx)) return;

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
      moments.forEach(function (moment) { list.append(buildMomentCard(moment)); });
      container.append(list);
    }

    mainEl.replaceChildren(container);
    setPageMeta('瞬间', '一些片段、想法与日常记录。');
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
    return Boolean(ctx) && !ctx.signal.aborted && ctx.seq === state.renderToken;
  }

  async function render() {
    if (!mainEl) return;

    var route = parseRoute(location.pathname, location.search);
    state.route = route;
    var seq = state.renderToken + 1;
    state.renderToken = seq;
    if (state.controller) state.controller.abort();
    var controller = new AbortController();
    state.controller = controller;
    var ctx = { seq: seq, signal: controller.signal, route: route };

    setActiveNav(activeNavFor(route.name));

    if (route.name === 'notfound') {
      renderNotFound();
      window.scrollTo(0, 0);
      if (!state.site) loadSite().catch(function () { /* 404 页面不因站点信息失败而中断 */ });
      return;
    }

    showSkeleton(skeletonFor(route));
    window.scrollTo(0, 0);

    try {
      if (!state.site) {
        await loadSite();
        if (!isCurrent(ctx)) return;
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

      if (isCurrent(ctx)) mainEl.setAttribute('aria-busy', 'false');
    } catch (err) {
      if (err && err.name === 'AbortError') return;
      if (!isCurrent(ctx)) return;
      if (err && err.status === 404) {
        renderMissing('内容不存在', '这个地址没有对应的内容，可能是链接有误。');
        return;
      }
      renderLoadError(err);
    }
  }

  function init() {
    if (!mainEl) return;
    setupTheme();
    setupMenu();
    setupHeaderScroll();
    setupLinkInterception();
    try {
      if ('scrollRestoration' in history) history.scrollRestoration = 'manual';
    } catch (err) { /* 忽略 */ }

    window.addEventListener('popstate', function () {
      render();
    });

    render();
  }

  init();
}());
