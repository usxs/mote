(function () {
  'use strict';

  var API = '/api/v1';
  var STORE_PREFIX = 'mote-theme-settings:';
  var MODE_STORAGE = 'mote-theme';
  var IDENTITY_STORAGE = 'mote-comment-identity';

  var DEFAULT_SETTINGS = {
    show_hero: true,
    hero_height: 'standard',
    hero_title: '',
    hero_subtitle: '',
    hero_image: '',
    show_moments: true,
    home_layout: 'cards',
    show_sidebar: true,
    posts_per_page: 10,
    theme_mode: 'auto',
    accent_color: '#2f6f5e',
    content_width: 1200,
    font_size: '16',
    sticky_nav: true,
    show_search: true,
    show_theme_switch: true,
    show_excerpt: true,
    show_toc: true,
    show_copyright: true,
    copyright_text: '本文版权归作者所有，转载请注明出处。',
    show_reading_time: true,
    show_post_cover: true,
    show_prev_next: true,
    brand_title: '',
    brand_subtitle: '',
    footer_text: '',
    copyright: '',
    icp: '',
    show_runtime_days: true,
    site_start_date: '2025-01-01',
    social_github: '',
    social_x: '',
    social_email: '',
    archive_per_page: 30,
    category_per_page: 10,
    tag_per_page: 10,
    moments_columns: '2'
  };

  var ICONS = {
    search: '<circle cx="11" cy="11" r="7"></circle><path d="m20 20-3.2-3.2"></path>',
    sun: '<circle cx="12" cy="12" r="4"></circle><path d="M12 2v2M12 20v2M4.93 4.93l1.42 1.42M17.66 17.66l1.41 1.41M2 12h2M20 12h2M4.93 19.07l1.42-1.42M17.66 6.34l1.41-1.41"></path>',
    moon: '<path d="M20 14.8A8.2 8.2 0 0 1 9.2 4a8.2 8.2 0 1 0 10.8 10.8Z"></path>',
    sliders: '<path d="M4 7h9M17 7h3M4 12h3M11 12h9M4 17h11M19 17h1"></path><circle cx="15" cy="7" r="2"></circle><circle cx="9" cy="12" r="2"></circle><circle cx="17" cy="17" r="2"></circle>',
    calendar: '<rect x="3" y="5" width="18" height="16" rx="2"></rect><path d="M16 3v4M8 3v4M3 11h18"></path>',
    clock: '<circle cx="12" cy="12" r="9"></circle><path d="M12 7v5l3 2"></path>',
    eye: '<path d="M2 12s3.6-6 10-6 10 6 10 6-3.6 6-10 6-10-6-10-6Z"></path><circle cx="12" cy="12" r="3"></circle>',
    arrow: '<path d="M5 12h14M13 6l6 6-6 6"></path>',
    chevron: '<path d="m9 6 6 6-6 6"></path>',
    left: '<path d="m15 18-6-6 6-6"></path>',
    right: '<path d="m9 18 6-6-6-6"></path>',
    rss: '<path d="M4 11a9 9 0 0 1 9 9M4 4a16 16 0 0 1 16 16"></path><circle cx="5" cy="19" r="1.4"></circle>',
    github: '<path d="M9 19c-4.3 1.3-4.3-2.2-6-2.7m12 5.4v-3.6c0-1 .1-1.4-.5-2 2.8-.3 5.5-1.3 5.5-6a4.7 4.7 0 0 0-1.3-3.2 4.4 4.4 0 0 0-.1-3.3s-1-.3-3.4 1.3a11.5 11.5 0 0 0-6 0C6.8 3.3 5.8 3.6 5.8 3.6a4.4 4.4 0 0 0-.1 3.3A4.7 4.7 0 0 0 4.4 10c0 4.6 2.7 5.6 5.5 6-.5.5-.5 1.1-.5 2V22"></path>',
    x: '<path d="M4 4l16 16M20 4 4 20"></path>',
    mail: '<rect x="3" y="5" width="18" height="14" rx="2"></rect><path d="m3 7 9 6 9-6"></path>',
    reply: '<path d="M9 17l-5-5 5-5"></path><path d="M4 12h10a6 6 0 0 1 6 6v1"></path>',
    tag: '<path d="M20 13 11 22 2 13V2h11l9 9a1.4 1.4 0 0 1 0 2Z"></path><circle cx="7" cy="7" r="1.4"></circle>',
    folder: '<path d="M3 6a2 2 0 0 1 2-2h5l2 3h7a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2Z"></path>',
    message: '<path d="M21 12a8 8 0 0 1-8 8H6l-4 2 1.4-4.2A8 8 0 1 1 21 12Z"></path>',
    send: '<path d="m22 2-7 20-4-9-9-4Z"></path><path d="M22 2 11 13"></path>',
    link: '<path d="M10 13a5 5 0 0 0 7 0l2-2a5 5 0 0 0-7-7l-1 1"></path><path d="M14 11a5 5 0 0 0-7 0l-2 2a5 5 0 0 0 7 7l1-1"></path>',
    book: '<path d="M4 19.5A2.5 2.5 0 0 1 6.5 17H20"></path><path d="M6.5 2H20v20H6.5A2.5 2.5 0 0 1 4 19.5v-15A2.5 2.5 0 0 1 6.5 2Z"></path>',
    filter: '<path d="M4 5h16l-6 7v6l-4 2v-8Z"></path>',
    lock: '<rect x="4" y="10" width="16" height="11" rx="2"></rect><path d="M8 10V7a4 4 0 0 1 8 0v3"></path>',
    home: '<path d="m3 11 9-8 9 8"></path><path d="M5 10v10h14V10"></path>',
    archive: '<rect x="3" y="4" width="18" height="5" rx="1"></rect><path d="M5 9v11h14V9M9 13h6"></path>'
  };

  var state = {
    sitePayload: null,
    site: null,
    pages: [],
    themePayload: null,
    themeId: '',
    settings: Object.assign({}, DEFAULT_SETTINGS),
    settingsBaseline: {},
    route: { name: 'home', path: '/' },
    controller: null,
    renderSeq: 0,
    replyId: 0,
    tocObserver: null,
    unlocked: {}
  };

  function icon(name, className) {
    return '<svg class="' + (className || '') + '" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' + (ICONS[name] || '') + '</svg>';
  }

  function escapeHTML(value) {
    return String(value == null ? '' : value).replace(/[&<>"']/g, function (char) {
      return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[char];
    });
  }

  function nl2br(value) {
    return escapeHTML(value).replace(/\n/g, '<br>');
  }

  function safeURL(value) {
    var raw = String(value == null ? '' : value).trim();
    if (!raw) return '';
    if (/^(https?:\/\/|\/(?!\/)|#)/i.test(raw)) return raw;
    if (/^mailto:/i.test(raw)) return raw;
    return '';
  }

  function safeHref(value, fallback) {
    var url = safeURL(value);
    return url || fallback || '#';
  }

  function stripHTML(html) {
    if (!html) return '';
    var box = document.createElement('div');
    box.innerHTML = html;
    return (box.textContent || box.innerText || '').trim();
  }

  function excerptOf(post) {
    if (!post) return '';
    var text = post.excerpt || stripHTML(post.content_html || '') || stripHTML(post.content || '');
    return text.replace(/\s+/g, ' ').trim();
  }

  function toDate(value) {
    if (value == null || value === '') return null;
    if (typeof value === 'number' || /^\d+$/.test(String(value))) {
      var seconds = Number(value);
      if (!isFinite(seconds) || seconds <= 0) return null;
      return new Date(seconds * 1000);
    }
    var date = new Date(value);
    return isNaN(date.getTime()) ? null : date;
  }

  function formatDate(value) {
    var date = toDate(value);
    if (!date) return '';
    return date.getFullYear() + '年' + (date.getMonth() + 1) + '月' + date.getDate() + '日';
  }

  function formatDateTime(value) {
    var date = toDate(value);
    if (!date) return '';
    var pad = function (n) { return String(n).padStart(2, '0'); };
    return date.getFullYear() + '-' + pad(date.getMonth() + 1) + '-' + pad(date.getDate()) + ' ' + pad(date.getHours()) + ':' + pad(date.getMinutes());
  }

  function isoDate(value) {
    var date = toDate(value);
    return date ? date.toISOString() : '';
  }

  function readingMinutes(post) {
    if (post && post.reading_minutes) return post.reading_minutes;
    var text = stripHTML(post && (post.content_html || post.content) || '');
    return Math.max(1, Math.round(text.length / 500));
  }

  function initialOf(text) {
    var value = String(text || 'M').trim();
    return value ? Array.from(value)[0].toUpperCase() : 'M';
  }

  function clampNumber(value, min, max, fallback) {
    var n = Number(value);
    if (!isFinite(n)) n = Number(fallback);
    if (!isFinite(n)) n = min;
    return Math.min(max, Math.max(min, n));
  }

  function intSetting(key, min, max) {
    return Math.round(clampNumber(state.settings[key], min, max, DEFAULT_SETTINGS[key]));
  }

  function postURL(post) {
    return '/post/' + encodeURIComponent(post.slug || '');
  }

  function pageURL(page) {
    return '/page/' + encodeURIComponent(page.slug || '');
  }

  function taxonomyURL(kind, slug) {
    return '/' + kind + '/' + encodeURIComponent(slug || '');
  }

  function getLocal(key, fallback) {
    try {
      var value = window.localStorage.getItem(key);
      return value == null ? fallback : value;
    } catch (err) {
      return fallback;
    }
  }

  function setLocal(key, value) {
    try { window.localStorage.setItem(key, value); } catch (err) {}
  }

  function removeLocal(key) {
    try { window.localStorage.removeItem(key); } catch (err) {}
  }

  function loadJSON(key, fallback) {
    try {
      var raw = window.localStorage.getItem(key);
      return raw ? JSON.parse(raw) : fallback;
    } catch (err) {
      return fallback;
    }
  }

  async function api(path, options) {
    options = options || {};
    var headers = { Accept: 'application/json' };
    var init = {
      method: options.method || 'GET',
      headers: headers,
      credentials: 'same-origin',
      signal: options.signal
    };
    if (options.body !== undefined) {
      headers['Content-Type'] = 'application/json';
      init.body = JSON.stringify(options.body);
    }
    var response = await fetch(API + path, init);
    var payload = null;
    try { payload = await response.json(); } catch (err) {}
    if (!response.ok || !payload || payload.ok === false) {
      var message = payload && payload.error && payload.error.message ? payload.error.message : ('请求失败（' + response.status + '）');
      var error = new Error(message);
      error.status = response.status;
      error.code = payload && payload.error ? payload.error.code : '';
      throw error;
    }
    return payload;
  }

  function optional(promise) {
    return promise.catch(function (err) {
      if (err && err.name === 'AbortError') throw err;
      return { data: [] };
    });
  }

  function settingsStorageKey() {
    return STORE_PREFIX + (state.themeId || 'default');
  }

  function readThemePayload(payload) {
    state.themePayload = payload || null;
    state.themeId = payload && payload.theme && payload.theme.id ? payload.theme.id : '';
    var groups = payload && payload.groups ? payload.groups : [];
    var values = {};
    groups.forEach(function (group) {
      (group.fields || []).forEach(function (field) {
        values[field.key] = field.value !== undefined ? field.value : field.default;
      });
    });
    Object.keys(DEFAULT_SETTINGS).forEach(function (key) {
      if (!Object.prototype.hasOwnProperty.call(values, key)) values[key] = DEFAULT_SETTINGS[key];
    });
    state.settingsBaseline = Object.assign({}, values);
    var stored = loadJSON(settingsStorageKey(), {});
    Object.keys(stored || {}).forEach(function (key) {
      if (Object.prototype.hasOwnProperty.call(values, key)) values[key] = stored[key];
    });
    state.settings = values;
  }

  function saveOverrides() {
    var values = {};
    if (state.themePayload && state.themePayload.groups) {
      state.themePayload.groups.forEach(function (group) {
        (group.fields || []).forEach(function (field) {
          var key = field.key;
          if (state.settings[key] !== state.settingsBaseline[key]) values[key] = state.settings[key];
        });
      });
    }
    if (Object.keys(values).length) setLocal(settingsStorageKey(), JSON.stringify(values));
    else removeLocal(settingsStorageKey());
  }

  function numericSetting(key, fallback) {
    var value = state.settings[key];
    if (value === '' || value == null) return fallback;
    return value;
  }

  function accentInk(hex) {
    var value = String(hex || '').replace('#', '');
    if (value.length === 3) value = value.split('').map(function (c) { return c + c; }).join('');
    if (!/^[0-9a-f]{6}$/i.test(value)) return '#ffffff';
    var r = parseInt(value.slice(0, 2), 16);
    var g = parseInt(value.slice(2, 4), 16);
    var b = parseInt(value.slice(4, 6), 16);
    var luminance = (0.299 * r + 0.587 * g + 0.114 * b) / 255;
    return luminance > 0.66 ? '#111827' : '#ffffff';
  }

  function isDarkMode() {
    var mode = document.documentElement.getAttribute('data-theme') || 'auto';
    return mode === 'dark' || (mode === 'auto' && window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches);
  }

  function applyThemeMode() {
    var mode = state.settings.theme_mode || 'auto';
    var local = getLocal(MODE_STORAGE, '');
    if (local === 'light' || local === 'dark') mode = local;
    if (mode !== 'light' && mode !== 'dark') mode = 'auto';
    document.documentElement.setAttribute('data-theme', mode);
    updateThemeToggle();
  }

  function applySettings() {
    var s = state.settings;
    var root = document.documentElement;
    var accent = /^#[0-9a-f]{6}$/i.test(String(s.accent_color || '')) ? s.accent_color : DEFAULT_SETTINGS.accent_color;
    root.style.setProperty('--accent', accent);
    root.style.setProperty('--accent-ink', accentInk(accent));
    root.style.setProperty('--content-width', Math.round(clampNumber(s.content_width, 720, 1600, 1200)) + 'px');
    root.style.setProperty('--font-size', (s.font_size === '15' || s.font_size === '17' ? s.font_size : '16') + 'px');
    applyThemeMode();
    if (state.site) {
      renderHeader();
      renderFooter();
    }
  }

  function updateThemeToggle() {
    var button = document.querySelector('[data-action="toggle-theme"]');
    if (!button) return;
    var dark = isDarkMode();
    button.innerHTML = icon(dark ? 'sun' : 'moon');
    button.setAttribute('aria-label', dark ? '切换为浅色模式' : '切换为深色模式');
    button.setAttribute('title', dark ? '浅色模式' : '深色模式');
  }

  function siteTitle() {
    return state.site && state.site.title ? state.site.title : 'Mote';
  }

  function siteDescription() {
    return state.site && state.site.description ? state.site.description : '';
  }

  function brandTitle() {
    return state.settings.brand_title || siteTitle();
  }

  function brandSubtitle() {
    return state.settings.brand_subtitle || siteDescription();
  }

  function moduleEnabled(name) {
    var modules = state.sitePayload && state.sitePayload.modules ? state.sitePayload.modules : {};
    return !!modules[name];
  }

  function renderHeader() {
    var host = document.getElementById('site-header');
    if (!host || !state.site) return;
    var settings = state.settings;
    var logo = safeURL(state.site.logo);
    var links = [
      { href: '/', label: '首页', key: 'home' },
      { href: '/archive', label: '归档', key: 'archive' },
      { href: '/categories', label: '分类', key: 'categories' },
      { href: '/tags', label: '标签', key: 'tags' },
      { href: '/moments', label: '瞬间', key: 'moments' }
    ];
    if (moduleEnabled('links')) links.push({ href: '/links', label: '友链', key: 'links' });
    links.push({ href: '/nav', label: '导航', key: 'nav' });

    var actions = '';
    if (settings.show_search !== false) {
      actions += '<a class="icon-button" href="/search" data-link aria-label="搜索" title="搜索">' + icon('search') + '</a>';
    }
    if (settings.show_theme_switch !== false) {
      actions += '<button class="icon-button" type="button" data-action="toggle-theme" aria-label="切换明暗模式" title="明暗模式">' + icon(isDarkMode() ? 'sun' : 'moon') + '</button>';
    }
    if (state.themeId && state.themeId !== 'default' && state.themePayload && state.themePayload.groups && state.themePayload.groups.length) {
      actions += '<button class="icon-button" type="button" data-action="open-settings" aria-label="主题设置" title="主题设置">' + icon('sliders') + '</button>';
    }

    host.innerHTML =
      '<div class="nav-inner">' +
        '<a class="brand" href="/" data-link aria-label="' + escapeHTML(siteTitle()) + ' 首页">' +
          '<span class="brand-mark">' + (logo ? '<img src="' + escapeHTML(logo) + '" alt="">' : escapeHTML(initialOf(siteTitle()))) + '</span>' +
          '<span class="brand-text">' + escapeHTML(siteTitle()) + '</span>' +
        '</a>' +
        '<nav class="nav-links" aria-label="主导航">' +
          links.map(function (link) {
            return '<a class="nav-link" href="' + link.href + '" data-link data-nav-key="' + link.key + '">' + escapeHTML(link.label) + '</a>';
          }).join('') +
        '</nav>' +
        '<div class="nav-actions">' + actions + '</div>' +
      '</div>';
    host.classList.toggle('is-sticky', settings.sticky_nav !== false);
    updateActiveNav();
  }

  function updateActiveNav() {
    var route = state.route || {};
    var key = route.name;
    var navKey = key;
    if (key === 'post' || key === 'page') navKey = '';
    if (key === 'category' || key === 'categories') navKey = 'categories';
    if (key === 'tag' || key === 'tags') navKey = 'tags';
    if (key === 'search' || key === 'notfound') navKey = '';
    document.querySelectorAll('[data-nav-key]').forEach(function (link) {
      link.classList.toggle('is-active', link.getAttribute('data-nav-key') === navKey);
    });
  }

  function footerRuntimeDays() {
    var start = state.settings.site_start_date;
    if (!start) return 0;
    var date = new Date(String(start).length <= 10 ? start + 'T00:00:00' : start);
    if (isNaN(date.getTime())) return 0;
    return Math.max(0, Math.floor((Date.now() - date.getTime()) / 86400000) + 1);
  }

  function renderFooter() {
    var host = document.getElementById('site-footer');
    if (!host || !state.site) return;
    var settings = state.settings;
    var logo = safeURL(state.site.logo);
    var pages = (state.pages || []).slice(0, 5);
    var browse = [
      { href: '/', label: '首页' },
      { href: '/archive', label: '归档' },
      { href: '/categories', label: '分类' },
      { href: '/tags', label: '标签' },
      { href: '/moments', label: '瞬间' },
      { href: '/nav', label: '导航' }
    ];
    if (moduleEnabled('links')) browse.push({ href: '/links', label: '友链' });

    var social = '';
    var github = safeURL(settings.social_github);
    var x = safeURL(settings.social_x);
    var email = String(settings.social_email || '').trim();
    if (github) social += '<a href="' + escapeHTML(github) + '" target="_blank" rel="noopener noreferrer">' + icon('github') + ' GitHub</a>';
    if (x) social += '<a href="' + escapeHTML(x) + '" target="_blank" rel="noopener noreferrer">' + icon('x') + ' X</a>';
    if (email) social += '<a href="' + escapeHTML('mailto:' + email) + '">' + icon('mail') + ' 邮件</a>';

    var footerText = settings.footer_text || (state.site.footer || '') || siteDescription();
    var copyright = settings.copyright || (state.site.copyright || '') || ('© ' + new Date().getFullYear() + ' ' + siteTitle());
    var icp = settings.icp || state.site.icp || '';
    var runtime = settings.show_runtime_days !== false ? footerRuntimeDays() : 0;

    var pageLinks = pages.length
      ? pages.map(function (page) {
          return '<li><a href="' + escapeHTML(pageURL(page)) + '">' + escapeHTML(page.title) + '</a></li>';
        }).join('')
      : '<li><a href="/feed.xml">RSS 订阅</a></li>';

    host.innerHTML =
      '<footer class="site-footer">' +
        '<div class="footer-inner">' +
          '<div class="footer-brand-block">' +
            '<div class="footer-brand">' +
              '<span class="brand-mark">' + (logo ? '<img src="' + escapeHTML(logo) + '" alt="">' : escapeHTML(initialOf(brandTitle()))) + '</span>' +
              '<span>' + escapeHTML(brandTitle()) + '</span>' +
            '</div>' +
            '<p class="footer-note">' + nl2br(footerText) + '</p>' +
            (social ? '<div class="footer-social">' + social + '</div>' : '') +
          '</div>' +
          '<div>' +
            '<h2 class="footer-title">浏览</h2>' +
            '<ul class="footer-links">' + browse.map(function (item) {
              return '<li><a href="' + item.href + '">' + escapeHTML(item.label) + '</a></li>';
            }).join('') + '</ul>' +
          '</div>' +
          '<div>' +
            '<h2 class="footer-title">页面</h2>' +
            '<ul class="footer-links">' + pageLinks + '</ul>' +
          '</div>' +
        '</div>' +
        '<div class="footer-bottom">' +
          '<span>' + nl2br(copyright) + '</span>' +
          '<div class="footer-meta">' +
            (runtime ? '<span>已运行 ' + runtime + ' 天</span>' : '') +
            (icp ? '<a href="https://beian.miit.gov.cn/" target="_blank" rel="noopener noreferrer">' + escapeHTML(icp) + '</a>' : '') +
            '<a href="/feed.xml">RSS</a>' +
            '<a href="/sitemap.xml">Sitemap</a>' +
          '</div>' +
        '</div>' +
      '</footer>';
  }

  function parseRoute(pathname, search) {
    var path = pathname || '/';
    if (path.length > 1) path = path.replace(/\/+$/, '');
    if (!path) path = '/';
    var params = new URLSearchParams(search || '');
    var match;

    if (path === '/') return { name: 'home', path: path, page: positivePage(params.get('page')) };
    if (path === '/archive') return { name: 'archive', path: path, page: positivePage(params.get('page')) };
    if (path === '/categories') return { name: 'categories', path: path };
    if (path === '/tags') return { name: 'tags', path: path };
    if (path === '/moments') return { name: 'moments', path: path };
    if (path === '/links') return { name: 'links', path: path };
    if (path === '/nav') return { name: 'nav', path: path };
    if (path === '/search') return { name: 'search', path: path, q: (params.get('q') || '').trim() };

    match = path.match(/^\/post\/([^/]+)$/);
    if (match) return { name: 'post', path: path, slug: decodeSegment(match[1]) };

    match = path.match(/^\/page\/([^/]+)$/);
    if (match) return { name: 'page', path: path, slug: decodeSegment(match[1]) };

    match = path.match(/^\/category\/([^/]+)$/);
    if (match) return { name: 'category', path: path, slug: decodeSegment(match[1]), page: positivePage(params.get('page')) };

    match = path.match(/^\/tag\/([^/]+)$/);
    if (match) return { name: 'tag', path: path, slug: decodeSegment(match[1]), page: positivePage(params.get('page')) };

    return { name: 'notfound', path: path };
  }

  function positivePage(value) {
    var page = parseInt(value, 10);
    return isFinite(page) && page > 0 ? page : 1;
  }

  function decodeSegment(value) {
    try { return decodeURIComponent(value); } catch (err) { return value; }
  }

  function pagination(meta, base, params) {
    if (!meta || !meta.total_pages || meta.total_pages <= 1) return '';
    var current = meta.page || 1;
    var total = meta.total_pages;
    var pageURLFor = function (page) {
      var query = new URLSearchParams(params || {});
      if (page > 1) query.set('page', page);
      var suffix = query.toString();
      return base + (suffix ? '?' + suffix : '');
    };
    var pages = [];
    for (var i = 1; i <= total; i++) {
      if (i === 1 || i === total || Math.abs(i - current) <= 2) pages.push(i);
    }
    var html = '<nav class="pagination" aria-label="分页">';
    html += '<a class="page-link' + (current <= 1 ? ' is-disabled' : '') + '" href="' + escapeHTML(pageURLFor(Math.max(1, current - 1))) + '" data-link aria-label="上一页">' + icon('left') + '</a>';
    var last = 0;
    pages.forEach(function (page) {
      if (last && page - last > 1) html += '<span class="page-gap">…</span>';
      if (page === current) {
        html += '<span class="page-link is-active" aria-current="page">' + page + '</span>';
      } else {
        html += '<a class="page-link" href="' + escapeHTML(pageURLFor(page)) + '" data-link>' + page + '</a>';
      }
      last = page;
    });
    html += '<a class="page-link' + (current >= total ? ' is-disabled' : '') + '" href="' + escapeHTML(pageURLFor(Math.min(total, current + 1))) + '" data-link aria-label="下一页">' + icon('right') + '</a>';
    html += '<span class="page-info">第 ' + current + ' / ' + total + ' 页，共 ' + (meta.total || 0) + ' 篇</span>';
    return html + '</nav>';
  }

  function postCard(post) {
    var cover = '';
    if (state.settings.show_post_cover !== false) {
      var image = safeURL(post.cover);
      cover = image
        ? '<a class="post-cover" href="' + escapeHTML(postURL(post)) + '" data-link tabindex="-1" aria-hidden="true"><img src="' + escapeHTML(image) + '" alt="" loading="lazy"></a>'
        : '<a class="post-cover--blank" href="' + escapeHTML(postURL(post)) + '" data-link tabindex="-1" aria-hidden="true"><span class="blank-cover-kicker">SKY BLOG</span><span class="blank-cover-title">' + escapeHTML(post.category && post.category.name ? post.category.name : '随笔') + '</span></a>';
    }
    var category = post.category
      ? '<a class="post-category" href="' + escapeHTML(taxonomyURL('category', post.category.slug)) + '" data-link>' + escapeHTML(post.category.name) + '</a>'
      : '';
    var pinned = post.pinned ? '<span class="post-pin">置顶</span>' : '';
    var tags = (post.tags || []).slice(0, 3).map(function (tag) {
      return '<a class="tag-pill" href="' + escapeHTML(taxonomyURL('tag', tag.slug)) + '" data-link>#' + escapeHTML(tag.name) + '</a>';
    }).join('');
    var excerpt = state.settings.show_excerpt !== false && excerptOf(post)
      ? '<p class="post-excerpt">' + escapeHTML(excerptOf(post)) + '</p>'
      : '';
    var meta = '<div class="post-meta">' +
      '<span>' + icon('calendar') + escapeHTML(formatDate(post.published_at || post.created_at)) + '</span>';
    if (state.settings.show_reading_time !== false) {
      meta += '<span>' + icon('clock') + readingMinutes(post) + ' 分钟</span>';
    }
    if (post.views) meta += '<span>' + icon('eye') + post.views + '</span>';
    meta += '</div>';

    return '<li class="post-item"><article class="post-card">' +
      cover +
      '<div class="post-body">' +
        '<div class="post-kicker">' + pinned + category + '</div>' +
        '<h3 class="post-title"><a href="' + escapeHTML(postURL(post)) + '" data-link>' + escapeHTML(post.title) + '</a></h3>' +
        excerpt +
        meta +
        (tags ? '<div class="post-tags">' + tags + '</div>' : '') +
      '</div>' +
    '</article></li>';
  }

  function postGrid(posts, listLayout) {
    if (!posts || !posts.length) return emptyState('还没有文章。', '');
    return '<ul class="post-grid' + (listLayout ? ' post-grid--list' : '') + '">' + posts.map(postCard).join('') + '</ul>';
  }

  function emptyState(message, action) {
    return '<div class="empty-state"><p>' + escapeHTML(message) + '</p>' + (action || '') + '</div>';
  }

  function sidebarHTML(categories, tags) {
    if (state.settings.show_sidebar === false) return '';
    var counts = state.sitePayload && state.sitePayload.counts ? state.sitePayload.counts : {};
    var catItems = (categories || []).slice(0, 10).map(function (cat) {
      return '<li><a class="cat-link" href="' + escapeHTML(taxonomyURL('category', cat.slug)) + '" data-link><span>' + escapeHTML(cat.name) + '</span><span class="count">' + (cat.post_count || 0) + '</span></a></li>';
    }).join('');
    var tagItems = (tags || []).slice(0, 24).map(function (tag) {
      return '<a class="cat-link" href="' + escapeHTML(taxonomyURL('tag', tag.slug)) + '" data-link>' + escapeHTML(tag.name) + '</a>';
    }).join('');

    return '<aside class="sidebar" aria-label="侧边栏">' +
      '<section class="side-card">' +
        '<h2 class="side-title">关于 <small>SITE</small></h2>' +
        '<p class="side-note">' + nl2br(brandSubtitle()) + '</p>' +
        '<div class="side-stats">' +
          '<div class="side-stat"><strong>' + (counts.posts || 0) + '</strong><span>文章</span></div>' +
          '<div class="side-stat"><strong>' + (counts.moments || 0) + '</strong><span>瞬间</span></div>' +
          '<div class="side-stat"><strong>' + (counts.categories || 0) + '</strong><span>分类</span></div>' +
          '<div class="side-stat"><strong>' + (counts.tags || 0) + '</strong><span>标签</span></div>' +
        '</div>' +
      '</section>' +
      (catItems ? '<section class="side-card"><h2 class="side-title">分类 <small>CATEGORY</small></h2><ul class="cat-list">' + catItems + '</ul></section>' : '') +
      (tagItems ? '<section class="side-card"><h2 class="side-title">标签 <small>TAG</small></h2><div class="tag-cloud">' + tagItems + '</div></section>' : '') +
      '<section class="side-card">' +
        '<h2 class="side-title">订阅 <small>RSS</small></h2>' +
        '<p class="side-note">通过 RSS 阅读器订阅本站更新。</p>' +
        '<p><a class="section-link" href="/feed.xml">' + icon('rss') + ' 订阅 Feed</a></p>' +
      '</section>' +
    '</aside>';
  }

  function heroHTML() {
    if (state.settings.show_hero === false) return '';
    var counts = state.sitePayload && state.sitePayload.counts ? state.sitePayload.counts : {};
    var heights = { compact: 'hero--compact', standard: 'hero--standard', full: 'hero--full' };
    var height = heights[state.settings.hero_height] || heights.standard;
    var image = safeURL(state.settings.hero_image);
    var title = state.settings.hero_title || siteTitle();
    var subtitle = state.settings.hero_subtitle || siteDescription();
    var style = image ? ' style="background-image:url(&quot;' + escapeHTML(image) + '&quot;)"' : '';
    return '<section class="hero ' + height + (image ? ' has-image' : '') + '"' + style + '>' +
      '<div class="hero-inner">' +
        '<span class="hero-eyebrow">' + escapeHTML('SKY BLOG · ' + (counts.posts || 0) + ' 篇文章') + '</span>' +
        '<h1 class="hero-title">' + escapeHTML(title) + '</h1>' +
        (subtitle ? '<p class="hero-subtitle">' + nl2br(subtitle) + '</p>' : '') +
        '<div class="hero-meta">' +
          '<span class="hero-stat"><strong>' + (counts.posts || 0) + '</strong> 文章</span>' +
          '<span class="hero-stat"><strong>' + (counts.moments || 0) + '</strong> 瞬间</span>' +
          '<span class="hero-stat"><strong>' + (counts.pages || 0) + '</strong> 页面</span>' +
        '</div>' +
      '</div>' +
    '</section>';
  }

  function momentsStripHTML(moments) {
    if (state.settings.show_moments === false || !moments || !moments.length) return '';
    var items = moments.slice(0, 3).map(function (moment) {
      var body = moment.content_html || nl2br(moment.content || '');
      return '<article class="moment-mini">' + body + '<time datetime="' + escapeHTML(isoDate(moment.created_at)) + '">' + escapeHTML(formatDate(moment.created_at)) + '</time></article>';
    }).join('');
    return '<section class="moments-strip" aria-label="最新瞬间">' +
      '<div class="moments-strip-inner">' +
        '<div class="moments-strip-head"><span class="moments-strip-title">最新瞬间</span><a class="section-link" href="/moments" data-link>全部瞬间 ' + icon('arrow') + '</a></div>' +
        '<div class="moment-mini-grid">' + items + '</div>' +
      '</div>' +
    '</section>';
  }

  async function renderHome(route, signal) {
    var limit = intSetting('posts_per_page', 1, 50);
    var showSidebar = state.settings.show_sidebar !== false;
    var showMoments = state.settings.show_moments !== false;
    var requests = [
      api('/posts?page=' + route.page + '&limit=' + limit, { signal: signal }),
      showSidebar ? optional(api('/categories', { signal: signal })) : Promise.resolve({ data: [] }),
      showSidebar ? optional(api('/tags', { signal: signal })) : Promise.resolve({ data: [] }),
      showMoments ? optional(api('/moments', { signal: signal })) : Promise.resolve({ data: [] })
    ];
    var results = await Promise.all(requests);
    var postsPayload = results[0];
    var posts = postsPayload.data || [];
    var meta = postsPayload.meta && postsPayload.meta.pagination;
    var layoutClass = 'layout' + (showSidebar ? '' : ' layout--single');
    var listLayout = state.settings.home_layout === 'list';
    var sectionTitle = route.page > 1 ? '文章 · 第 ' + route.page + ' 页' : '最新文章';
    return {
      title: route.page > 1 ? '第 ' + route.page + ' 页' : '',
      description: siteDescription(),
      html: heroHTML() + momentsStripHTML(results[3].data || []) +
        '<div class="container">' +
          '<div class="' + layoutClass + '">' +
            '<section>' +
              '<div class="section-head"><div><h2 class="section-title">' + escapeHTML(sectionTitle) + '</h2><p class="section-subtitle">记录、思考与生活碎片。</p></div><a class="section-link" href="/archive" data-link>查看归档 ' + icon('arrow') + '</a></div>' +
              postGrid(posts, listLayout) +
              pagination(meta, '/', {}) +
            '</section>' +
            sidebarHTML(results[1].data || [], results[2].data || []) +
          '</div>' +
        '</div>'
    };
  }

  async function renderTaxonomy(route, signal) {
    var kind = route.name === 'tags' ? 'tags' : 'categories';
    var payload = await api('/' + kind, { signal: signal });
    var items = payload.data || [];
    var title = kind === 'tags' ? '标签' : '分类';
    var cards = items.length
      ? '<div class="taxonomy-grid">' + items.map(function (item) {
          return '<a class="taxonomy-card" href="' + escapeHTML(taxonomyURL(kind === 'tags' ? 'tag' : 'category', item.slug)) + '" data-link>' +
            '<strong>' + escapeHTML(item.name) + '</strong>' +
            '<span>' + (item.post_count || 0) + ' 篇文章</span>' +
          '</a>';
        }).join('') + '</div>'
      : emptyState('暂无' + title + '。', '');
    return {
      title: title,
      description: '浏览站点的全部' + title + '。',
      html: '<div class="container"><div class="page-head"><p class="eyebrow">TAXONOMY</p><h1 class="page-title">' + title + '</h1><p class="page-lead">共 ' + items.length + ' 个' + title + '。按主题浏览文章。</p></div>' + cards + '</div>'
    };
  }

  async function renderTaxonPosts(route, signal) {
    var isTag = route.name === 'tag';
    var kind = isTag ? 'tag' : 'category';
    var limit = isTag ? intSetting('tag_per_page', 1, 100) : intSetting('category_per_page', 1, 100);
    var showSidebar = state.settings.show_sidebar !== false;
    var query = new URLSearchParams({ page: String(route.page), limit: String(limit) });
    query.set(isTag ? 'tag' : 'category', route.slug);
    var requests = [
      api('/posts?' + query.toString(), { signal: signal }),
      optional(api('/categories', { signal: signal })),
      optional(api('/tags', { signal: signal }))
    ];
    var results = await Promise.all(requests);
    var postsPayload = results[0];
    var posts = postsPayload.data || [];
    var meta = postsPayload.meta && postsPayload.meta.pagination;
    var categories = results[1].data || [];
    var tags = results[2].data || [];
    var entity = null;
    if (isTag) {
      entity = tags.find(function (item) { return item.slug === route.slug; }) || null;
    } else {
      entity = categories.find(function (item) { return item.slug === route.slug; }) || null;
    }
    if (!entity && posts.length) {
      if (isTag && posts[0].tags) entity = posts[0].tags.find(function (item) { return item.slug === route.slug; }) || null;
      if (!isTag && posts[0].category) entity = posts[0].category;
    }
    var name = entity && entity.name ? entity.name : route.slug;
    var description = entity && entity.description ? entity.description : '';
    var heading = isTag ? '标签' : '分类';
    var basePath = taxonomyURL(kind, route.slug);
    var layoutClass = 'layout' + (showSidebar ? '' : ' layout--single');
    return {
      title: heading + '：' + name,
      description: description || ('浏览' + heading + '「' + name + '」下的文章。'),
      html: '<div class="container">' +
        '<div class="page-head">' +
          '<p class="eyebrow">' + (isTag ? 'TAG' : 'CATEGORY') + '</p>' +
          '<h1 class="page-title">' + escapeHTML(name) + '</h1>' +
          (description ? '<p class="page-lead">' + escapeHTML(description) + '</p>' : '') +
          '<p class="page-count">共 ' + (meta ? meta.total : posts.length) + ' 篇文章</p>' +
        '</div>' +
        '<div class="' + layoutClass + '">' +
          '<section>' +
            postGrid(posts, state.settings.home_layout === 'list') +
            pagination(meta, basePath, {}) +
          '</section>' +
          sidebarHTML(categories, tags) +
        '</div>' +
      '</div>'
    };
  }

  async function renderArchive(route, signal) {
    var limit = intSetting('archive_per_page', 1, 100);
    var payload = await api('/posts?page=' + route.page + '&limit=' + limit, { signal: signal });
    var posts = payload.data || [];
    var meta = payload.meta && payload.meta.pagination;
    var groups = {};
    posts.forEach(function (post) {
      var date = toDate(post.published_at || post.created_at);
      var year = date ? date.getFullYear() : '未知';
      if (!groups[year]) groups[year] = [];
      groups[year].push(post);
    });
    var years = Object.keys(groups).sort(function (a, b) {
      if (a === '未知') return 1;
      if (b === '未知') return -1;
      return Number(b) - Number(a);
    });
    var list = years.length ? '<div class="archive-list">' + years.map(function (year, index) {
      var items = groups[year].map(function (post) {
        var date = toDate(post.published_at || post.created_at);
        var short = date ? String(date.getMonth() + 1).padStart(2, '0') + '-' + String(date.getDate()).padStart(2, '0') : '--';
        return '<li><time datetime="' + escapeHTML(isoDate(post.published_at || post.created_at)) + '">' + short + '</time><a href="' + escapeHTML(postURL(post)) + '" data-link>' + escapeHTML(post.title) + '</a><span>' + readingMinutes(post) + ' 分钟</span></li>';
      }).join('');
      return '<details class="archive-year"' + (index === 0 ? ' open' : '') + '>' +
        '<summary><span class="archive-chevron">' + icon('chevron') + '</span><span class="archive-year-title">' + escapeHTML(year) + ' 年</span><span class="archive-year-count">' + groups[year].length + ' 篇</span></summary>' +
        '<ul class="archive-posts">' + items + '</ul>' +
      '</details>';
    }).join('') + '</div>' : emptyState('归档里还没有文章。', '');
    return {
      title: '归档',
      description: '按时间浏览全部文章。',
      html: '<div class="container"><div class="page-head"><p class="eyebrow">ARCHIVE</p><h1 class="page-title">归档</h1><p class="page-lead">按年份整理的全部文章。</p><p class="page-count">共 ' + (meta ? meta.total : posts.length) + ' 篇文章</p></div>' + list + pagination(meta, '/archive', {}) + '</div>'
    };
  }

  async function renderMoments(route, signal) {
    var payload = await api('/moments', { signal: signal });
    var moments = payload.data || [];
    var columns = state.settings.moments_columns === '3' ? ' moments-grid--3' : '';
    var cards = moments.length ? '<div class="moments-grid' + columns + '">' + moments.map(function (moment) {
      var body = moment.content_html || nl2br(moment.content || '');
      var images = (moment.images || []).map(function (src) {
        var url = safeURL(src);
        return url ? '<img src="' + escapeHTML(url) + '" alt="" loading="lazy">' : '';
      }).join('');
      return '<article class="moment-card"><div class="moment-content">' + body + '</div>' +
        (images ? '<div class="moment-images">' + images + '</div>' : '') +
        '<time datetime="' + escapeHTML(isoDate(moment.created_at)) + '">' + escapeHTML(formatDateTime(moment.created_at)) + '</time></article>';
    }).join('') + '</div>' : emptyState('还没有瞬间。', '');
    return {
      title: '瞬间',
      description: '短小的生活记录与随手思考。',
      html: '<div class="container"><div class="page-head"><p class="eyebrow">MOMENTS</p><h1 class="page-title">瞬间</h1><p class="page-lead">短小的生活记录与随手思考。</p><p class="page-count">共 ' + moments.length + ' 条</p></div>' + cards + '</div>'
    };
  }

  function captchaInner(captcha) {
    if (!captcha) return '';
    return '<input type="hidden" name="captcha_id" value="' + escapeHTML(captcha.id) + '">' +
      '<span class="captcha-question">' + escapeHTML(captcha.question) + '</span>' +
      '<input class="input captcha-input" type="text" name="captcha_answer" required autocomplete="off" placeholder="答案">';
  }

  function captchaHTML(captcha) {
    if (!captcha) return '';
    return '<div class="captcha-row" data-captcha>' + captchaInner(captcha) + '</div>';
  }

  async function refreshCaptcha(form, signal) {
    var box = form.querySelector('[data-captcha]');
    if (!box) return;
    try {
      var payload = await api('/captcha', { signal: signal });
      box.innerHTML = captchaInner(payload.data || {});
    } catch (err) {}
  }

  function linkApplyHTML(captcha) {
    return '<details class="apply-panel">' +
      '<summary><span>申请友链</span><span class="archive-year-count">交换链接</span></summary>' +
      '<form class="comment-form" data-link-apply>' +
        '<div class="form-row">' +
          '<div class="field"><label for="link-name">站点名称</label><input class="input" id="link-name" name="name" required maxlength="80"></div>' +
          '<div class="field"><label for="link-url">站点地址</label><input class="input" id="link-url" name="url" type="text" inputmode="url" required placeholder="https://example.com"></div>' +
        '</div>' +
        '<div class="form-row">' +
          '<div class="field"><label for="link-icon">图标地址</label><input class="input" id="link-icon" name="icon" type="text" inputmode="url" placeholder="https://example.com/logo.png"></div>' +
          '<div class="field"><label for="link-email">联系邮箱</label><input class="input" id="link-email" name="email" type="email" autocomplete="email"></div>' +
        '</div>' +
        '<div class="field"><label for="link-description">站点描述</label><textarea class="textarea" id="link-description" name="description" rows="3" maxlength="300" placeholder="一句话介绍你的站点"></textarea></div>' +
        '<input class="honeypot" type="text" name="website" tabindex="-1" autocomplete="off" aria-hidden="true">' +
        captchaHTML(captcha) +
        '<div class="form-footer"><button class="button" type="submit">' + icon('send') + ' 提交申请</button><p class="form-status" data-status></p></div>' +
      '</form>' +
    '</details>';
  }

  async function renderLinks(route, signal) {
    var linksPayload = await api('/links', { signal: signal });
    var links = linksPayload.data || [];
    var captchaEnabled = !!(linksPayload.meta && linksPayload.meta.captcha_enabled);
    var captcha = null;
    if (captchaEnabled) {
      captcha = (await api('/captcha', { signal: signal })).data || null;
    }
    var cards = links.length ? '<div class="links-grid">' + links.map(function (link) {
      var href = safeURL(link.url) || '#';
      var iconURL = safeURL(link.icon);
      return '<a class="link-card" href="' + escapeHTML(href) + '" target="_blank" rel="noopener noreferrer">' +
        '<span class="link-avatar">' + (iconURL ? '<img src="' + escapeHTML(iconURL) + '" alt="" loading="lazy">' : escapeHTML(initialOf(link.name))) + '</span>' +
        '<span class="link-info"><strong>' + escapeHTML(link.name) + '</strong><span>' + escapeHTML(link.description || link.url || '') + '</span></span>' +
      '</a>';
    }).join('') + '</div>' : emptyState('还没有友链。', '');
    return {
      title: '友链',
      description: '交换链接，认识更多有趣的站点。',
      html: '<div class="container"><div class="page-head"><p class="eyebrow">LINKS</p><h1 class="page-title">友链</h1><p class="page-lead">交换链接，认识更多有趣的站点。</p></div>' + cards + linkApplyHTML(captcha) + '</div>'
    };
  }

  async function renderNav(route, signal) {
    var payload = await api('/nav', { signal: signal });
    var groups = payload.data || [];
    var html = groups.length ? '<div class="nav-groups">' + groups.map(function (group, index) {
      var items = (group.items || []).map(function (item) {
        var href = safeURL(item.url) || '#';
        return '<li class="nav-item"><a href="' + escapeHTML(href) + '"' + (/^https?:\/\//i.test(href) ? ' target="_blank" rel="noopener noreferrer"' : ' data-link') + '>' + escapeHTML(item.name) + (item.description ? '<small>' + escapeHTML(item.description) + '</small>' : '') + '</a></li>';
      }).join('');
      return '<details class="nav-group"' + ((!group.collapsed || index === 0) ? ' open' : '') + '>' +
        '<summary><span class="archive-chevron">' + icon('chevron') + '</span><span class="nav-group-title">' + escapeHTML(group.name) + '</span>' +
        (group.description ? '<span class="nav-group-desc">' + escapeHTML(group.description) + '</span>' : '') +
        '<span class="nav-group-count">' + (items ? (group.items || []).length : 0) + '</span></summary>' +
        (items ? '<ul class="nav-items">' + items + '</ul>' : '') +
      '</details>';
    }).join('') + '</div>' : emptyState('导航还是空的。', '');
    return {
      title: '导航',
      description: '收藏的站点与资源。',
      html: '<div class="container"><div class="page-head"><p class="eyebrow">NAVIGATION</p><h1 class="page-title">导航</h1><p class="page-lead">收藏的站点与资源。</p></div>' + html + '</div>'
    };
  }

  async function renderSearch(route, signal) {
    var q = route.q || '';
    var results = [];
    if (q) {
      try {
        var payload = await api('/search?q=' + encodeURIComponent(q) + '&limit=20', { signal: signal });
        results = payload.data || [];
      } catch (err) {
        if (err.name === 'AbortError') throw err;
      }
    }
    var items = results.map(function (item) {
      return '<a class="search-result" href="' + escapeHTML(searchHref(item)) + '"' + (/^https?:\/\//i.test(searchHref(item)) ? ' target="_blank" rel="noopener noreferrer"' : ' data-link') + '>' +
        '<strong>' + escapeHTML(item.title || item.slug || '未命名') + '</strong>' +
        (item.excerpt ? '<p>' + escapeHTML(item.excerpt) + '</p>' : '') +
        (item.created_at ? '<time datetime="' + escapeHTML(isoDate(item.created_at)) + '">' + escapeHTML(formatDate(item.created_at)) + '</time>' : '') +
      '</a>';
    }).join('');
    return {
      title: '搜索',
      description: '搜索站内文章、页面与瞬间。',
      html: '<div class="container narrow">' +
        '<div class="page-head"><p class="eyebrow">SEARCH</p><h1 class="page-title">搜索</h1></div>' +
        '<form class="search-panel" data-search-form role="search"><input class="input" type="search" name="q" value="' + escapeHTML(q) + '" placeholder="输入关键词…" aria-label="搜索关键词" autofocus><button class="button" type="submit">' + icon('search') + ' 搜索</button></form>' +
        (q ? '<p class="page-count">“' + escapeHTML(q) + '” 找到 ' + results.length + ' 条结果</p>' : '<p class="page-lead">输入关键词搜索站内内容。</p>') +
        (q && !results.length ? emptyState('没有找到相关内容，换个关键词试试。', '') : '<div>' + items + '</div>') +
      '</div>'
    };
  }

  function searchHref(item) {
    if (item.url && /^https?:\/\//i.test(item.url)) return item.url;
    if (item.url && item.url.charAt(0) === '/') return item.url;
    if (item.type === 'post' && item.slug) return '/post/' + encodeURIComponent(item.slug);
    if (item.type === 'page' && item.slug) return '/page/' + encodeURIComponent(item.slug);
    if (item.type === 'moment') return '/moments';
    if (item.type === 'nav') return '/nav';
    return '#';
  }

  function plainContent(content) {
    var raw = String(content || '');
    if (!raw) return '';
    if (/<[a-z][\s\S]*>/i.test(raw)) return raw;
    return raw.split(/\n{2,}/).map(function (block) {
      return '<p>' + nl2br(block) + '</p>';
    }).join('');
  }

  function prepareContent(post) {
    var html = post.content_html || plainContent(post.content);
    if (!html) return { html: '', toc: [] };
    var wrapper = document.createElement('div');
    wrapper.innerHTML = html;
    var toc = [];
    var used = {};
    wrapper.querySelectorAll('h2, h3').forEach(function (heading, index) {
      var id = heading.getAttribute('id') || ('heading-' + (index + 1));
      while (used[id]) id = id + '-' + (index + 1);
      used[id] = true;
      heading.setAttribute('id', id);
      toc.push({ id: id, text: heading.textContent || '', level: heading.tagName.toLowerCase() });
    });
    return { html: wrapper.innerHTML, toc: toc };
  }

  function tocHTML(toc) {
    if (state.settings.show_toc === false || !toc || toc.length < 1) return '';
    return '<aside class="toc" aria-label="文章目录"><p class="toc-title">目录</p><div class="toc-list">' +
      toc.map(function (item) {
        return '<a class="toc-link' + (item.level === 'h3' ? ' toc-link--h3' : '') + '" href="#' + escapeHTML(item.id) + '">' + escapeHTML(item.text) + '</a>';
      }).join('') +
    '</div></aside>';
  }

  function neighborHTML(meta) {
    if (state.settings.show_prev_next === false || !meta || !meta.neighbors) return '';
    var prev = meta.neighbors.prev;
    var next = meta.neighbors.next;
    if (!prev && !next) return '';
    return '<div class="neighbors">' +
      (prev ? '<a class="neighbor" href="' + escapeHTML('/post/' + encodeURIComponent(prev.slug)) + '" data-link><span>上一篇</span><strong>' + escapeHTML(prev.title) + '</strong></a>' : '<span></span>') +
      (next ? '<a class="neighbor neighbor--next" href="' + escapeHTML('/post/' + encodeURIComponent(next.slug)) + '" data-link><span>下一篇</span><strong>' + escapeHTML(next.title) + '</strong></a>' : '<span></span>') +
    '</div>';
  }

  function commentTreeHTML(comments) {
    if (!comments || !comments.length) return '';
    var byParent = {};
    comments.forEach(function (comment) {
      var key = comment.parent_id || 0;
      if (!byParent[key]) byParent[key] = [];
      byParent[key].push(comment);
    });
    var renderLevel = function (parentId, depth) {
      var children = byParent[parentId] || [];
      return children.map(function (comment) {
        var childHTML = depth < 4 ? renderLevel(comment.id, depth + 1) : '';
        return '<article class="comment" id="comment-' + comment.id + '">' +
          '<div class="comment-head"><strong class="comment-name">' + escapeHTML(comment.name || '访客') + '</strong>' +
          '<time datetime="' + escapeHTML(isoDate(comment.created_at)) + '">' + escapeHTML(formatDateTime(comment.created_at)) + '</time></div>' +
          '<div class="comment-body">' + nl2br(comment.content || '') + '</div>' +
          '<button class="comment-reply" type="button" data-reply-id="' + comment.id + '" data-reply-name="' + escapeHTML(comment.name || '') + '">' + icon('reply') + ' 回复</button>' +
          (childHTML ? '<div class="comment-children">' + childHTML + '</div>' : '') +
        '</article>';
      }).join('');
    };
    return '<div class="comment-list">' + renderLevel(0, 0) + '</div>';
  }

  function commentsHTML(post, comments, meta, captcha) {
    var enabled = meta && meta.comments_enabled;
    var count = (meta && meta.comments_count) || (comments ? comments.length : 0);
    var identity = loadJSON(IDENTITY_STORAGE, {});
    var form = enabled
      ? '<form class="comment-form" data-comment-form data-slug="' + escapeHTML(post.slug) + '">' +
          '<input type="hidden" name="parent_id" value="0">' +
          '<h3 class="comments-title" data-reply-label>发表评论</h3>' +
          '<div class="form-row">' +
            '<div class="field"><label for="comment-name">昵称</label><input class="input" id="comment-name" name="name" required maxlength="40" autocomplete="nickname" value="' + escapeHTML(identity.name || '') + '"></div>' +
            '<div class="field"><label for="comment-email">邮箱</label><input class="input" id="comment-email" name="email" type="email" autocomplete="email" maxlength="120" value="' + escapeHTML(identity.email || '') + '"></div>' +
          '</div>' +
          '<div class="field"><label for="comment-content">评论内容</label><textarea class="textarea" id="comment-content" name="content" required maxlength="2000" placeholder="说点什么…"></textarea></div>' +
          '<input class="honeypot" type="text" name="website" tabindex="-1" autocomplete="off" aria-hidden="true">' +
          captchaHTML(captcha) +
          '<div class="form-footer">' +
            '<button class="button" type="submit">' + icon('send') + ' 提交评论</button>' +
            '<button class="button button--ghost" type="button" data-cancel-reply hidden>取消回复</button>' +
            '<p class="form-status" data-status></p>' +
          '</div>' +
          (meta && meta.moderation_required ? '<p class="form-status">评论提交后需要站长审核，通过后才会显示。</p>' : '') +
        '</form>'
      : '<p class="side-note">评论已关闭。</p>';
    return '<section class="comments" id="comments">' +
      '<h2 class="comments-title">评论 <span class="muted">' + count + '</span></h2>' +
      commentTreeHTML(comments) +
      form +
    '</section>';
  }

  function unlockHTML(post) {
    return '<div class="empty-state unlock-panel">' +
      '<p class="unlock-icon">' + icon('lock') + '</p>' +
      '<h2>这是一篇加密文章</h2>' +
      '<p>' + escapeHTML(post.enc_hint || '请输入密码后阅读全文。') + '</p>' +
      '<form class="unlock-form" data-unlock-form data-slug="' + escapeHTML(post.slug) + '">' +
        '<input class="input" type="password" name="password" required autocomplete="current-password" placeholder="文章密码" aria-label="文章密码">' +
        '<button class="button" type="submit">解锁文章</button>' +
        '<p class="form-status" data-status></p>' +
      '</form>' +
    '</div>';
  }

  async function renderPost(route, signal) {
    var payload = await api('/posts/' + encodeURIComponent(route.slug), { signal: signal });
    var post = payload.data || {};
    var unlockedContent = state.unlocked[post.slug];
    var viewPost = unlockedContent
      ? Object.assign({}, post, { locked: false, content: '', content_html: unlockedContent.content_html || unlockedContent.content || '' })
      : post;
    var meta = payload.meta || {};
    var comments = [];
    var commentMeta = { comments_enabled: false };
    var captcha = null;
    if (meta.comments_enabled) {
      try {
        var commentsPayload = await api('/posts/' + encodeURIComponent(post.slug) + '/comments', { signal: signal });
        comments = commentsPayload.data || [];
        commentMeta = commentsPayload.meta || { comments_enabled: true };
        if (commentMeta.captcha_enabled) {
          captcha = (await api('/captcha', { signal: signal })).data || null;
        }
      } catch (err) {
        if (err.name === 'AbortError') throw err;
      }
    }
    var content = viewPost.locked ? { html: '', toc: [] } : prepareContent(viewPost);
    var articleBody = viewPost.locked ? unlockHTML(post) : content.html;
    var toc = content.toc;
    var cover = state.settings.show_post_cover !== false && safeURL(post.cover)
      ? '<div class="post-cover-large"><img src="' + escapeHTML(safeURL(post.cover)) + '" alt=""></div>'
      : '';
    var category = post.category
      ? '<a class="post-category" href="' + escapeHTML(taxonomyURL('category', post.category.slug)) + '" data-link>' + escapeHTML(post.category.name) + '</a>'
      : '';
    var postMeta = '<div class="post-head-meta">' +
      category +
      '<span>' + icon('calendar') + escapeHTML(formatDate(post.published_at || post.created_at)) + '</span>' +
      (state.settings.show_reading_time !== false ? '<span>' + icon('clock') + readingMinutes(viewPost) + ' 分钟</span>' : '') +
      (post.views ? '<span>' + icon('eye') + post.views + ' 次阅读</span>' : '') +
    '</div>';
    var tags = (post.tags || []).length
      ? '<div class="post-tags">' + post.tags.map(function (tag) {
          return '<a class="tag-pill" href="' + escapeHTML(taxonomyURL('tag', tag.slug)) + '" data-link>#' + escapeHTML(tag.name) + '</a>';
        }).join('') + '</div>'
      : '';
    var copyright = state.settings.show_copyright !== false && !viewPost.locked
      ? '<div class="copyright-box"><h2>版权声明</h2><p>' + nl2br(state.settings.copyright_text || DEFAULT_SETTINGS.copyright_text) + '</p></div>'
      : '';
    var neighbors = neighborHTML(meta);
    var articleClass = 'article-layout' + (tocHTML(toc) ? '' : ' article-layout--single');
    return {
      title: post.title || '文章',
      description: excerptOf(viewPost),
      html: '<article class="post">' +
        '<header class="post-hero"><div class="post-hero-inner">' +
          postMeta +
          '<h1 class="post-head-title">' + escapeHTML(post.title || '未命名') + '</h1>' +
          (excerptOf(viewPost) && !viewPost.locked ? '<p class="post-head-excerpt">' + escapeHTML(excerptOf(viewPost)) + '</p>' : '') +
        '</div></header>' +
        cover +
        '<div class="' + articleClass + '">' +
          '<div class="article">' +
            '<div class="article-body">' + articleBody + '</div>' +
            '<footer class="post-footer">' + tags + copyright + neighbors + '</footer>' +
            commentsHTML(post, comments, commentMeta, captcha) +
          '</div>' +
          tocHTML(toc) +
        '</div>' +
      '</article>'
    };
  }

  async function renderPage(route, signal) {
    var payload = await api('/pages/' + encodeURIComponent(route.slug), { signal: signal });
    var page = payload.data || {};
    var content = prepareContent(page);
    return {
      title: page.title || '页面',
      description: excerptOf(page),
      html: '<div class="narrow">' +
        '<div class="page-head"><p class="eyebrow">PAGE</p><h1 class="page-title">' + escapeHTML(page.title || '未命名') + '</h1></div>' +
        '<article class="article"><div class="article-body">' + (content.html || '') + '</div></article>' +
      '</div>'
    };
  }

  function errorHTML(error) {
    var notFound = error && error.status === 404;
    var status = notFound ? 404 : (error && error.status ? error.status : 500);
    return '<div class="container narrow"><div class="error-page">' +
      '<p class="error-code">' + status + '</p>' +
      '<h1>' + (notFound ? '页面不存在' : '加载失败') + '</h1>' +
      '<p>' + escapeHTML(notFound ? '你访问的内容不存在或已被删除。' : (error && error.message ? error.message : '请稍后再试。')) + '</p>' +
      '<a class="button" href="/" data-link>返回首页</a>' +
    '</div></div>';
  }

  function routeTitle(route, pageTitle) {
    if (route.name === 'home') return siteTitle() + (siteDescription() ? ' · ' + siteDescription() : '');
    return (pageTitle || '') + ' · ' + siteTitle();
  }

  function setMetaDescription(text) {
    if (!text) return;
    var meta = document.querySelector('meta[name="description"]');
    if (meta) meta.setAttribute('content', text);
  }

  function setupTOC() {
    if (state.tocObserver) {
      state.tocObserver.disconnect();
      state.tocObserver = null;
    }
    var links = Array.prototype.slice.call(document.querySelectorAll('.toc-link'));
    if (!links.length || !('IntersectionObserver' in window)) return;
    var map = {};
    links.forEach(function (link) {
      map[link.getAttribute('href').slice(1)] = link;
    });
    state.tocObserver = new IntersectionObserver(function (entries) {
      entries.forEach(function (entry) {
        if (!entry.isIntersecting) return;
        links.forEach(function (link) { link.classList.remove('is-active'); });
        var active = map[entry.target.id];
        if (active) active.classList.add('is-active');
      });
    }, { rootMargin: '-96px 0px -65% 0px', threshold: 0 });
    document.querySelectorAll('.article-body h2[id], .article-body h3[id]').forEach(function (heading) {
      state.tocObserver.observe(heading);
    });
  }

  var themeLightbox = null;

  function closeLightbox() {
    if (!themeLightbox) return;
    var current = themeLightbox;
    themeLightbox = null;
    current.overlay.remove();
    document.body.classList.remove('lightbox-open');
    document.removeEventListener('keydown', current.onKeyDown);
    if (current.previous && document.contains(current.previous)) {
      try { current.previous.focus({ preventScroll: true }); } catch (err) {}
    }
  }

  function renderLightbox() {
    if (!themeLightbox) return;
    var items = themeLightbox.items;
    var item = items[themeLightbox.index];
    if (!item) return;
    themeLightbox.image.src = item.src;
    themeLightbox.image.alt = item.alt || '';
    themeLightbox.counter.textContent = items.length > 1 ? (themeLightbox.index + 1) + ' / ' + items.length : '';
    themeLightbox.prev.hidden = items.length < 2;
    themeLightbox.next.hidden = items.length < 2;
  }

  function moveLightbox(delta) {
    if (!themeLightbox) return;
    var length = themeLightbox.items.length;
    if (length < 2) return;
    themeLightbox.index = (themeLightbox.index + delta + length) % length;
    renderLightbox();
  }

  function openLightbox(items, index) {
    if (!items || !items.length) return;
    closeLightbox();
    var overlay = document.createElement('div');
    overlay.className = 'theme-lightbox';
    overlay.setAttribute('role', 'dialog');
    overlay.setAttribute('aria-modal', 'true');
    overlay.setAttribute('aria-label', '图片预览');
    overlay.innerHTML = '<button type="button" class="theme-lightbox-close" aria-label="关闭图片预览">×</button>' +
      '<button type="button" class="theme-lightbox-nav theme-lightbox-nav--prev" aria-label="上一张">‹</button>' +
      '<figure class="theme-lightbox-figure"><img class="theme-lightbox-image" alt="" decoding="async"></figure>' +
      '<button type="button" class="theme-lightbox-nav theme-lightbox-nav--next" aria-label="下一张">›</button>' +
      '<p class="theme-lightbox-counter" aria-live="polite"></p>';
    var closeBtn = overlay.querySelector('.theme-lightbox-close');
    var prevBtn = overlay.querySelector('.theme-lightbox-nav--prev');
    var nextBtn = overlay.querySelector('.theme-lightbox-nav--next');
    var onKeyDown = function (event) {
      if (event.key === 'Escape') {
        event.preventDefault();
        closeLightbox();
      } else if (event.key === 'ArrowLeft') {
        event.preventDefault();
        moveLightbox(-1);
      } else if (event.key === 'ArrowRight') {
        event.preventDefault();
        moveLightbox(1);
      }
    };
    closeBtn.addEventListener('click', closeLightbox);
    prevBtn.addEventListener('click', function () { moveLightbox(-1); });
    nextBtn.addEventListener('click', function () { moveLightbox(1); });
    overlay.addEventListener('click', function (event) {
      if (event.target === overlay) closeLightbox();
    });
    var previous = document.activeElement;
    document.body.append(overlay);
    document.body.classList.add('lightbox-open');
    document.addEventListener('keydown', onKeyDown);
    themeLightbox = {
      overlay: overlay,
      image: overlay.querySelector('.theme-lightbox-image'),
      counter: overlay.querySelector('.theme-lightbox-counter'),
      prev: prevBtn,
      next: nextBtn,
      items: items,
      index: Math.max(0, Math.min(index || 0, items.length - 1)),
      onKeyDown: onKeyDown,
      previous: previous
    };
    renderLightbox();
    closeBtn.focus({ preventScroll: true });
  }

  async function render(route, options) {
    options = options || {};
    closeLightbox();
    var seq = ++state.renderSeq;
    if (state.controller) state.controller.abort();
    var controller = new AbortController();
    state.controller = controller;
    document.body.classList.add('is-routing');
    closeSettings();
    state.replyId = 0;
    try {
      var result;
      switch (route.name) {
        case 'home': result = await renderHome(route, controller.signal); break;
        case 'post': result = await renderPost(route, controller.signal); break;
        case 'page': result = await renderPage(route, controller.signal); break;
        case 'categories':
        case 'tags': result = await renderTaxonomy(route, controller.signal); break;
        case 'category':
        case 'tag': result = await renderTaxonPosts(route, controller.signal); break;
        case 'archive': result = await renderArchive(route, controller.signal); break;
        case 'moments': result = await renderMoments(route, controller.signal); break;
        case 'links': result = await renderLinks(route, controller.signal); break;
        case 'nav': result = await renderNav(route, controller.signal); break;
        case 'search': result = await renderSearch(route, controller.signal); break;
        default: result = { title: '页面不存在', html: errorHTML({ status: 404 }), description: '' };
      }
      if (seq !== state.renderSeq) return;
      var main = document.getElementById('main');
      if (main) main.innerHTML = result.html;
      document.documentElement.classList.remove('theme-booting');
      document.body.setAttribute('data-route', route.name);
      state.route = route;
      updateActiveNav();
      document.title = routeTitle(route, result.title);
      if (result.description) setMetaDescription(result.description);
      setupTOC();
      if (!options.keepScroll) window.scrollTo(0, 0);
    } catch (err) {
      if (err && err.name === 'AbortError') return;
      if (seq !== state.renderSeq) return;
      var missing = err && err.status === 404;
      var mainEl = document.getElementById('main');
      if (mainEl) mainEl.innerHTML = errorHTML(missing ? { status: 404 } : err);
      document.documentElement.classList.remove('theme-booting');
      state.route = route;
      updateActiveNav();
      document.title = routeTitle(route, missing ? '页面不存在' : '加载失败');
    } finally {
      if (seq === state.renderSeq) document.body.classList.remove('is-routing');
    }
  }

  function shouldIntercept(event, anchor) {
    if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return false;
    if (!anchor || anchor.hasAttribute('download')) return false;
    var target = anchor.getAttribute('target');
    if (target && target !== '_self') return false;
    var href = anchor.getAttribute('href') || '';
    if (!href || href.charAt(0) === '#' || /^javascript:/i.test(href)) return false;
    var url;
    try { url = new URL(href, window.location.href); } catch (err) { return false; }
    if (url.origin !== window.location.origin) return false;
    if (/^\/(api|admin|assets|media)(\/|$)/.test(url.pathname)) return false;
    if (/\.(xml|txt|zip|png|jpe?g|webp|gif|svg|css|js|pdf|json)$/i.test(url.pathname)) return false;
    if (url.pathname === window.location.pathname && url.search === window.location.search && url.hash) return false;
    return true;
  }

  function navigate(href, replace, keepScroll) {
    var url;
    try { url = new URL(href, window.location.href); } catch (err) { return; }
    if (url.origin !== window.location.origin) {
      window.location.href = url.href;
      return;
    }
    try {
      window.history.replaceState(Object.assign({}, window.history.state, { scrollY: window.scrollY }), '');
    } catch (err) {}
    var method = replace ? 'replaceState' : 'pushState';
    try {
      window.history[method]({ scrollY: 0 }, '', url.pathname + url.search + url.hash);
    } catch (err) {}
    var route = parseRoute(url.pathname, url.search);
    render(route, { keepScroll: keepScroll }).then(function () {
      if (url.hash) {
        var id = decodeSegment(url.hash.slice(1));
        var target = document.getElementById(id);
        if (target) target.scrollIntoView();
      }
    });
  }

  function setFormStatus(form, message, type) {
    var status = form.querySelector('[data-status]');
    if (!status) return;
    status.textContent = message || '';
    status.classList.remove('is-error', 'is-success');
    if (type) status.classList.add('is-' + type);
  }

  function setBusy(form, busy) {
    var button = form.querySelector('button[type="submit"]');
    if (!button) return;
    if (!button.getAttribute('data-label')) button.setAttribute('data-label', button.innerHTML);
    button.disabled = busy;
    if (busy) button.innerHTML = '处理中…';
    else button.innerHTML = button.getAttribute('data-label');
  }

  async function handleUnlock(form) {
    var password = form.elements.password ? form.elements.password.value : '';
    if (!password) return;
    setBusy(form, true);
    setFormStatus(form, '正在解锁…', '');
    try {
      var payload = await api('/posts/' + encodeURIComponent(form.getAttribute('data-slug')) + '/unlock', {
        method: 'POST',
        body: { password: password }
      });
      state.unlocked[form.getAttribute('data-slug')] = payload.data || {};
      setFormStatus(form, '解锁成功，正在加载…', 'success');
      var route = state.route;
      render(route, { keepScroll: true });
    } catch (err) {
      setFormStatus(form, err.message || '解锁失败', 'error');
      setBusy(form, false);
    }
  }

  async function handleComment(form) {
    var name = String(form.elements.name ? form.elements.name.value : '').trim();
    var email = String(form.elements.email ? form.elements.email.value : '').trim();
    var content = String(form.elements.content ? form.elements.content.value : '').trim();
    var website = String(form.elements.website ? form.elements.website.value : '').trim();
    var captchaID = form.querySelector('[name="captcha_id"]');
    var captchaAnswer = form.querySelector('[name="captcha_answer"]');
    var parentID = form.querySelector('[name="parent_id"]');
    if (!name || !content) {
      setFormStatus(form, '请填写昵称和评论内容。', 'error');
      return;
    }
    setBusy(form, true);
    setFormStatus(form, '正在提交…', '');
    var body = {
      name: name,
      email: email,
      content: content,
      parent_id: parentID && Number(parentID.value || 0) > 0 ? Number(parentID.value) : null,
      captcha_id: captchaID ? captchaID.value : '',
      captcha_answer: captchaAnswer ? captchaAnswer.value : '',
      website: website
    };
    try {
      var payload = await api('/posts/' + encodeURIComponent(form.getAttribute('data-slug')) + '/comments', {
        method: 'POST',
        body: body
      });
      setLocal(IDENTITY_STORAGE, JSON.stringify({ name: name, email: email }));
      form.reset();
      state.replyId = 0;
      var message = payload.data && payload.data.message ? payload.data.message : '评论已提交，谢谢！';
      setFormStatus(form, message, 'success');
      setBusy(form, false);
      if (payload.data && payload.data.status === 'approved') {
        var route = state.route;
        setTimeout(function () { render(route, { keepScroll: true }); }, 900);
      }
    } catch (err) {
      setFormStatus(form, err.message || '提交失败', 'error');
      setBusy(form, false);
      if (err.code === 'invalid_captcha') refreshCaptcha(form);
    }
  }

  async function handleLinkApply(form) {
    var captchaID = form.querySelector('[name="captcha_id"]');
    var captchaAnswer = form.querySelector('[name="captcha_answer"]');
    var body = {
      name: String(form.elements.name ? form.elements.name.value : '').trim(),
      url: String(form.elements.url ? form.elements.url.value : '').trim(),
      icon: String(form.elements.icon ? form.elements.icon.value : '').trim(),
      email: String(form.elements.email ? form.elements.email.value : '').trim(),
      description: String(form.elements.description ? form.elements.description.value : '').trim(),
      website: String(form.elements.website ? form.elements.website.value : '').trim(),
      captcha_id: captchaID ? captchaID.value : '',
      captcha_answer: captchaAnswer ? captchaAnswer.value : ''
    };
    if (!body.name || !body.url) {
      setFormStatus(form, '请填写站点名称和地址。', 'error');
      return;
    }
    setBusy(form, true);
    setFormStatus(form, '正在提交…', '');
    try {
      var payload = await api('/links/apply', { method: 'POST', body: body });
      var message = payload.data && payload.data.message ? payload.data.message : '已提交，等待站长审核。';
      form.reset();
      setFormStatus(form, message, 'success');
      setBusy(form, false);
    } catch (err) {
      setFormStatus(form, err.message || '提交失败', 'error');
      setBusy(form, false);
      if (err.code === 'invalid_captcha') refreshCaptcha(form);
    }
  }

  function replyTo(button) {
    var form = document.querySelector('[data-comment-form]');
    if (!form) return;
    var id = button.getAttribute('data-reply-id') || '0';
    var name = button.getAttribute('data-reply-name') || '访客';
    state.replyId = Number(id);
    var parent = form.querySelector('[name="parent_id"]');
    if (parent) parent.value = String(id);
    var label = form.querySelector('[data-reply-label]');
    if (label) label.textContent = '回复 @' + name;
    var cancel = form.querySelector('[data-cancel-reply]');
    if (cancel) cancel.hidden = false;
    form.scrollIntoView({ behavior: 'smooth', block: 'center' });
    var textarea = form.elements.content;
    if (textarea) setTimeout(function () { textarea.focus(); }, 220);
  }

  function cancelReply() {
    var form = document.querySelector('[data-comment-form]');
    if (!form) return;
    state.replyId = 0;
    var parent = form.querySelector('[name="parent_id"]');
    if (parent) parent.value = '0';
    var label = form.querySelector('[data-reply-label]');
    if (label) label.textContent = '发表评论';
    var cancel = form.querySelector('[data-cancel-reply]');
    if (cancel) cancel.hidden = true;
  }

  function buildSettingsPanel() {
    var groups = state.themePayload && state.themePayload.groups ? state.themePayload.groups : [];
    var body = groups.length ? groups.map(function (group) {
      var fields = (group.fields || []).map(function (field) {
        return settingsFieldHTML(field);
      }).join('');
      return '<section class="settings-group">' +
        '<div class="settings-group-head"><h3>' + escapeHTML(group.label || group.key) + '</h3>' +
        (group.description ? '<p>' + escapeHTML(group.description) + '</p>' : '') + '</div>' +
        fields +
      '</section>';
    }).join('') : '<p class="side-note">当前主题没有可配置项。</p>';
    return '<div class="settings-panel" role="dialog" aria-modal="true" aria-labelledby="settings-panel-title">' +
      '<div class="settings-head"><div><p class="eyebrow">THEME</p><h2 id="settings-panel-title">主题设置</h2></div><button class="icon-button" type="button" data-action="close-settings" aria-label="关闭设置">×</button></div>' +
      '<form data-settings-form>' +
        '<div class="settings-body">' + body + '<p class="settings-hint">这里的修改仅保存在当前浏览器，不会影响其他访客；站点默认值可在管理后台“系统 → 主题设置”中修改。</p></div>' +
        '<div class="settings-foot"><button class="button" type="submit">保存设置</button><button class="button button--ghost" type="button" data-action="reset-settings">恢复默认</button><p class="form-status" data-status></p></div>' +
      '</form>' +
    '</div>';
  }

  function settingsFieldHTML(field) {
    var value = state.settings[field.key];
    var id = 'setting-' + field.key;
    var control;
    if (field.type === 'boolean') {
      control = '<label class="switch"><input type="checkbox" id="' + id + '" name="' + escapeHTML(field.key) + '"' + (value !== false && value !== 'false' ? ' checked' : '') + '><span class="switch-track" aria-hidden="true"></span><span class="switch-label">' + (value !== false && value !== 'false' ? '已开启' : '已关闭') + '</span></label>';
    } else if (field.type === 'textarea') {
      control = '<textarea class="textarea" id="' + id + '" name="' + escapeHTML(field.key) + '" rows="4">' + escapeHTML(value == null ? '' : value) + '</textarea>';
    } else if (field.type === 'select') {
      control = '<select class="input" id="' + id + '" name="' + escapeHTML(field.key) + '">' + (field.options || []).map(function (option) {
        return '<option value="' + escapeHTML(option.value) + '"' + (String(option.value) === String(value) ? ' selected' : '') + '>' + escapeHTML(option.label || option.value) + '</option>';
      }).join('') + '</select>';
    } else if (field.type === 'color') {
      control = '<span class="color-control"><input class="color-input" type="color" id="' + id + '" name="' + escapeHTML(field.key) + '" value="' + escapeHTML(/^#[0-9a-f]{6}$/i.test(String(value || '')) ? value : '#4f46e5') + '"><span class="color-value">' + escapeHTML(value || '#4f46e5') + '</span></span>';
    } else if (field.type === 'number') {
      control = '<input class="input" type="number" id="' + id + '" name="' + escapeHTML(field.key) + '" value="' + escapeHTML(value == null ? '' : value) + '"' +
        (field.min !== undefined && field.min !== null ? ' min="' + escapeHTML(field.min) + '"' : '') +
        (field.max !== undefined && field.max !== null ? ' max="' + escapeHTML(field.max) + '"' : '') +
        (field.integer ? ' step="1"' : ' step="any"') + '>';
    } else {
      control = '<input class="input" type="text" id="' + id + '" name="' + escapeHTML(field.key) + '" value="' + escapeHTML(value == null ? '' : value) + '"' +
        (field.placeholder ? ' placeholder="' + escapeHTML(field.placeholder) + '"' : '') +
        (field.max_length ? ' maxlength="' + escapeHTML(field.max_length) + '"' : '') + '>';
    }
    return '<div class="settings-field"><label class="settings-label" for="' + id + '">' + escapeHTML(field.label || field.key) + '</label>' + control +
      (field.description ? '<p class="settings-desc">' + escapeHTML(field.description) + '</p>' : '') + '</div>';
  }

  function openSettings() {
    var layer = document.getElementById('settings-layer');
    if (!layer) return;
    layer.innerHTML = '<button class="settings-backdrop" type="button" data-action="close-settings" aria-label="关闭设置"></button>' + buildSettingsPanel();
    layer.hidden = false;
    document.body.classList.add('settings-open');
    var close = layer.querySelector('[data-action="close-settings"]');
    if (close) close.focus();
  }

  function closeSettings() {
    var layer = document.getElementById('settings-layer');
    if (!layer || layer.hidden) return;
    layer.hidden = true;
    layer.innerHTML = '';
    document.body.classList.remove('settings-open');
  }

  function saveSettings(form) {
    var values = {};
    var groups = state.themePayload && state.themePayload.groups ? state.themePayload.groups : [];
    groups.forEach(function (group) {
      (group.fields || []).forEach(function (field) {
        var input = form.elements[field.key];
        if (!input) return;
        if (field.type === 'boolean') values[field.key] = input.checked;
        else if (field.type === 'number') {
          var number = Number(input.value);
          values[field.key] = isFinite(number) ? number : field.default;
        } else {
          values[field.key] = input.value;
        }
      });
    });
    Object.keys(values).forEach(function (key) { state.settings[key] = values[key]; });
    removeLocal(MODE_STORAGE);
    saveOverrides();
    applySettings();
    closeSettings();
    render(state.route, { keepScroll: true });
  }

  function resetSettings() {
    removeLocal(settingsStorageKey());
    removeLocal(MODE_STORAGE);
    readThemePayload(state.themePayload);
    applySettings();
    closeSettings();
    render(state.route, { keepScroll: true });
  }

  function bindEvents() {
    document.addEventListener('click', function (event) {
      var zoomImage = event.target && event.target.closest
        ? event.target.closest('.article-body img, .moment-content img, .moment-images img')
        : null;
      if (zoomImage) {
        var holder = zoomImage.closest('.moment-images, .moment-content, .article-body');
        var images = holder ? holder.querySelectorAll('img') : [zoomImage];
        var items = [];
        var activeIndex = 0;
        Array.prototype.forEach.call(images, function (image) {
          if (!image.src || image.style.display === 'none') return;
          if (image === zoomImage) activeIndex = items.length;
          items.push({ src: image.currentSrc || image.src, alt: image.alt || '' });
        });
        if (items.length) {
          event.preventDefault();
          openLightbox(items, activeIndex);
          return;
        }
      }
      var actionNode = event.target.closest('[data-action]');
      if (actionNode) {
        var action = actionNode.getAttribute('data-action');
        if (action === 'toggle-theme') {
          var next = isDarkMode() ? 'light' : 'dark';
          setLocal(MODE_STORAGE, next);
          applyThemeMode();
          return;
        }
        if (action === 'open-settings') {
          event.preventDefault();
          openSettings();
          return;
        }
        if (action === 'close-settings') {
          event.preventDefault();
          closeSettings();
          return;
        }
        if (action === 'reset-settings') {
          event.preventDefault();
          resetSettings();
          return;
        }
      }
      var replyButton = event.target.closest('[data-reply-id]');
      if (replyButton) {
        event.preventDefault();
        replyTo(replyButton);
        return;
      }
      if (event.target.closest('[data-cancel-reply]')) {
        event.preventDefault();
        cancelReply();
        return;
      }
      var anchor = event.target.closest('a');
      if (shouldIntercept(event, anchor)) {
        event.preventDefault();
        closeSettings();
        navigate(anchor.getAttribute('href'));
      }
    });

    document.addEventListener('submit', function (event) {
      var form = event.target;
      if (form.matches('[data-settings-form]')) {
        event.preventDefault();
        saveSettings(form);
        return;
      }
      if (form.matches('[data-unlock-form]')) {
        event.preventDefault();
        handleUnlock(form);
        return;
      }
      if (form.matches('[data-comment-form]')) {
        event.preventDefault();
        handleComment(form);
        return;
      }
      if (form.matches('[data-link-apply]')) {
        event.preventDefault();
        handleLinkApply(form);
        return;
      }
      if (form.matches('[data-search-form]')) {
        event.preventDefault();
        var input = form.elements.q;
        var q = input ? String(input.value || '').trim() : '';
        navigate('/search' + (q ? '?q=' + encodeURIComponent(q) : ''));
      }
    });

    document.addEventListener('change', function (event) {
      var input = event.target;
      if (input.matches('.settings-field input[type="checkbox"]')) {
        var label = input.closest('.switch');
        var text = label ? label.querySelector('.switch-label') : null;
        if (text) text.textContent = input.checked ? '已开启' : '已关闭';
      }
      if (input.matches('.color-input')) {
        var value = input.closest('.color-control');
        var display = value ? value.querySelector('.color-value') : null;
        if (display) display.textContent = input.value;
      }
    });

    document.addEventListener('keydown', function (event) {
      if (event.key === 'Escape') closeSettings();
    });

    document.addEventListener('error', function (event) {
      if (event.target && event.target.tagName === 'IMG') {
        event.target.style.display = 'none';
      }
    }, true);

    window.addEventListener('popstate', function (event) {
      var route = parseRoute(window.location.pathname, window.location.search);
      var scroll = event.state && typeof event.state.scrollY === 'number' ? event.state.scrollY : 0;
      render(route, { keepScroll: true }).then(function () {
        window.scrollTo(0, scroll);
      });
    });

    if (window.matchMedia) {
      var query = window.matchMedia('(prefers-color-scheme: dark)');
      var onChange = function () {
        if (document.documentElement.getAttribute('data-theme') === 'auto') updateThemeToggle();
      };
      if (query.addEventListener) query.addEventListener('change', onChange);
      else if (query.addListener) query.addListener(onChange);
    }
  }

  function ensureExtras() {
    if (!document.getElementById('route-progress')) {
      var progress = document.createElement('div');
      progress.id = 'route-progress';
      progress.setAttribute('aria-hidden', 'true');
      document.body.appendChild(progress);
    }
    if (!document.getElementById('settings-layer')) {
      var layer = document.createElement('div');
      layer.id = 'settings-layer';
      layer.hidden = true;
      document.body.appendChild(layer);
    }
  }

  async function boot() {
    ensureExtras();
    bindEvents();
    try {
      var results = await Promise.all([
        api('/site'),
        optional(api('/theme')),
        optional(api('/pages'))
      ]);
      state.sitePayload = results[0].data || {};
      state.site = state.sitePayload.site || {};
      state.pages = results[2].data || [];
      var themePayload = results[1] && results[1].data && results[1].data.groups ? results[1].data : (results[1] && results[1].groups ? results[1] : null);
      readThemePayload(themePayload);
      document.documentElement.lang = state.site.language || 'zh-CN';
      renderHeader();
      renderFooter();
      applySettings();
      var route = parseRoute(window.location.pathname, window.location.search);
      state.route = route;
      await render(route);
      try { window.history.replaceState({ scrollY: window.scrollY }, '', window.location.href); } catch (err) {}
    } catch (err) {
      document.documentElement.classList.remove('theme-booting');
      var main = document.getElementById('main');
      if (main) main.innerHTML = errorHTML(err);
      document.title = '加载失败 · Mote';
    }
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', boot);
  } else {
    boot();
  }
})();
