(function () {
  'use strict';

  var all = function (selector, scope) {
    return Array.prototype.slice.call((scope || document).querySelectorAll(selector));
  };

  /* Theme ---------------------------------------------------------------- */
  var root = document.documentElement;
  var themeToggle = document.querySelector('[data-theme-toggle]');
  var darkQuery = window.matchMedia ? window.matchMedia('(prefers-color-scheme: dark)') : null;
  var isEnglish = (root.lang || '').toLowerCase().indexOf('en') === 0;
  var themeLabels = isEnglish
    ? { auto: 'Auto', light: 'Light', dark: 'Dark', system: 'follows system', currently: 'currently', next: 'click to switch' }
    : { auto: '自动', light: '亮色', dark: '暗色', system: '跟随系统', currently: '当前', next: '点击切换' };

  function validMode(value) {
    return value === 'auto' || value === 'light' || value === 'dark';
  }

  function storedMode() {
    try {
      var value = localStorage.getItem('mote.theme');
      return validMode(value) ? value : 'auto';
    } catch (error) {
      return 'auto';
    }
  }

  function systemTheme() {
    return darkQuery && darkQuery.matches ? 'dark' : 'light';
  }

  function resolvedTheme(mode) {
    return mode === 'auto' ? systemTheme() : mode;
  }

  function nextMode(mode) {
    var system = systemTheme();
    if (mode === 'auto') return system === 'dark' ? 'light' : 'dark';
    if (mode !== system) return system;
    return 'auto';
  }

  function syncTheme(mode, theme) {
    if (themeToggle) {
      var label = isEnglish
        ? 'Theme: ' + themeLabels[mode] + (mode === 'auto' ? ' (' + themeLabels.system + ', ' + themeLabels.currently + ' ' + themeLabels[theme] + ')' : '') + ' · ' + themeLabels.next
        : '主题：' + themeLabels[mode] + (mode === 'auto' ? '（' + themeLabels.system + '，' + themeLabels.currently + themeLabels[theme] + '）' : '') + ' · ' + themeLabels.next;
      themeToggle.setAttribute('aria-label', label);
      themeToggle.setAttribute('title', label);
      themeToggle.removeAttribute('aria-pressed');
    }
    var color = theme === 'dark' ? '#131310' : '#f6f1e7';
    all('meta[name="theme-color"]').forEach(function (meta) {
      meta.setAttribute('content', color);
    });
  }

  var currentMode = storedMode();

  function applyTheme(mode) {
    currentMode = validMode(mode) ? mode : 'auto';
    var theme = resolvedTheme(currentMode);
    root.dataset.theme = theme;
    root.dataset.themeMode = currentMode;
    syncTheme(currentMode, theme);
  }

  applyTheme(currentMode);

  document.addEventListener('click', function (event) {
    var toggle = event.target.closest('[data-theme-toggle]');
    if (!toggle) return;
    var next = nextMode(currentMode);
    try {
      localStorage.setItem('mote.theme', next);
    } catch (error) {
      /* storage can be unavailable in private mode */
    }
    applyTheme(next);
  });

  if (darkQuery) {
    var onSchemeChange = function () {
      if (currentMode === 'auto') applyTheme('auto');
    };
    if (darkQuery.addEventListener) darkQuery.addEventListener('change', onSchemeChange);
    else if (darkQuery.addListener) darkQuery.addListener(onSchemeChange);
  }

  window.addEventListener('storage', function (event) {
    if (event.key !== 'mote.theme') return;
    applyTheme(validMode(event.newValue) ? event.newValue : 'auto');
  });

  /* Mobile menu ---------------------------------------------------------- */
  all('.mobile-menu').forEach(function (menu) {
    var summary = menu.querySelector('summary');
    document.addEventListener('click', function (event) {
      if (menu.open && !menu.contains(event.target)) menu.open = false;
    });
    document.addEventListener('keydown', function (event) {
      if (event.key === 'Escape' && menu.open) {
        menu.open = false;
        if (summary) summary.focus();
      }
    });
    all('a', menu).forEach(function (link) {
      link.addEventListener('click', function () {
        menu.open = false;
      });
    });
  });

  /* Scroll reveal -------------------------------------------------------- */
  var revealItems = all('[data-reveal]');
  var reduceQuery = window.matchMedia ? window.matchMedia('(prefers-reduced-motion: reduce)') : null;

  function revealAll() {
    revealItems.forEach(function (el) { el.classList.add('is-revealed'); });
    root.classList.remove('has-reveal');
  }

  window.__moteRevealReady = true;

  if (!revealItems.length) {
    root.classList.remove('has-reveal');
  } else if (typeof IntersectionObserver === 'undefined' || (reduceQuery && reduceQuery.matches)) {
    revealAll();
  } else {
    var revealObserver = new IntersectionObserver(function (entries) {
      entries.forEach(function (entry) {
        if (!entry.isIntersecting) return;
        entry.target.classList.add('is-revealed');
        revealObserver.unobserve(entry.target);
      });
    }, { rootMargin: '0px 0px -8% 0px', threshold: 0.08 });

    revealItems.forEach(function (el) { revealObserver.observe(el); });

    if (reduceQuery) {
      var onReduceChange = function (event) {
        if (!event.matches) return;
        revealObserver.disconnect();
        revealAll();
      };
      if (reduceQuery.addEventListener) reduceQuery.addEventListener('change', onReduceChange);
      else if (reduceQuery.addListener) reduceQuery.addListener(onReduceChange);
    }
  }

  /* Tabs ----------------------------------------------------------------- */
  var adminDesktop = window.matchMedia ? window.matchMedia('(min-width: 901px)') : null;

  all('[data-tabs]').forEach(function (group) {
    var list = group.querySelector('[role="tablist"]');
    var tabs = all('[role="tab"]', group);
    var panels = tabs.map(function (tab) {
      return document.getElementById(tab.getAttribute('aria-controls') || '');
    });
    if (!list || !tabs.length || panels.some(function (panel) { return !panel; })) return;

    var isAdmin = group.classList.contains('admin-tabs');

    function setOrientation() {
      var vertical = Boolean(isAdmin && adminDesktop && adminDesktop.matches);
      list.setAttribute('aria-orientation', vertical ? 'vertical' : 'horizontal');
    }

    setOrientation();
    if (isAdmin && adminDesktop) {
      if (adminDesktop.addEventListener) adminDesktop.addEventListener('change', setOrientation);
      else if (adminDesktop.addListener) adminDesktop.addListener(setOrientation);
    }

    function activate(index, options) {
      options = options || {};
      tabs.forEach(function (tab, i) {
        var selected = i === index;
        tab.setAttribute('aria-selected', String(selected));
        tab.tabIndex = selected ? 0 : -1;
        panels[i].hidden = !selected;
        if (selected && options.focus) tab.focus();
      });
      if (options.scroll) {
        var selectedTab = tabs[index];
        if (selectedTab && typeof selectedTab.scrollIntoView === 'function') {
          selectedTab.scrollIntoView({ block: 'nearest', inline: 'nearest' });
        }
      }
    }

    var initial = Math.max(0, tabs.findIndex(function (tab) {
      return tab.getAttribute('aria-selected') === 'true';
    }));
    activate(initial, { scroll: false });

    tabs.forEach(function (tab, index) {
      tab.addEventListener('click', function () {
        activate(index, { scroll: true });
      });
      tab.addEventListener('keydown', function (event) {
        var vertical = list.getAttribute('aria-orientation') === 'vertical';
        var next = null;
        if (event.key === (vertical ? 'ArrowDown' : 'ArrowRight')) next = (index + 1) % tabs.length;
        else if (event.key === (vertical ? 'ArrowUp' : 'ArrowLeft')) next = (index - 1 + tabs.length) % tabs.length;
        else if (event.key === 'Home') next = 0;
        else if (event.key === 'End') next = tabs.length - 1;
        if (next === null) return;
        event.preventDefault();
        activate(next, { focus: true, scroll: true });
      });
    });
  });

  /* Copy buttons --------------------------------------------------------- */
  all('.code-copy').forEach(function (button) {
    var originalLabel = button.getAttribute('aria-label') || '';
    var doneLabel = button.getAttribute('data-copied-label') || 'Copied';
    var block = button.closest('.code-block');
    var status = block ? block.querySelector('.copy-status') : null;
    var timer = null;

    button.addEventListener('click', function () {
      var target = document.getElementById(button.getAttribute('data-copy-target') || '');
      var text = target ? target.innerText : '';
      if (!text) return;

      var done = function () {
        button.classList.add('copied');
        button.setAttribute('aria-label', doneLabel);
        if (status) status.textContent = doneLabel;
        window.clearTimeout(timer);
        timer = window.setTimeout(function () {
          button.classList.remove('copied');
          button.setAttribute('aria-label', originalLabel);
          if (status) status.textContent = '';
        }, 2000);
      };

      var fallback = function () {
        try {
          var area = document.createElement('textarea');
          area.value = text;
          area.setAttribute('readonly', '');
          area.style.position = 'fixed';
          area.style.opacity = '0';
          document.body.appendChild(area);
          area.select();
          var ok = document.execCommand('copy');
          area.remove();
          if (ok) done();
        } catch (error) {
          /* leave the button unchanged if copying is unavailable */
        }
      };

      if (navigator.clipboard && window.isSecureContext) {
        navigator.clipboard.writeText(text).then(done).catch(fallback);
      } else {
        fallback();
      }
    });
  });

  /* GitHub stars and latest release -------------------------------------- */
  var REPO = 'usxs/mote';
  var CACHE_KEY = 'mote-github-stats-v2';
  var CACHE_TTL = 12 * 60 * 60 * 1000;

  function formatCount(value) {
    if (value >= 1000) {
      var rounded = Math.round(value / 100) / 10;
      return (rounded % 1 === 0 ? rounded.toFixed(0) : rounded.toFixed(1)) + 'k';
    }
    return String(value);
  }

  function reveal(selector, value) {
    if (!value) return;
    all(selector).forEach(function (el) {
      el.textContent = value;
      el.removeAttribute('hidden');
    });
  }

  function paintGitHub(data) {
    if (!data) return;
    if (data.stars) reveal('[data-github-stars]', formatCount(data.stars));
    reveal('[data-github-release]', data.version);
  }

  function loadGitHub() {
    var hasTargets = document.querySelector('[data-github-stars], [data-github-release]');
    if (!hasTargets) return;

    var cached = null;
    try {
      cached = JSON.parse(localStorage.getItem(CACHE_KEY) || 'null');
    } catch (error) {
      cached = null;
    }
    if (cached && Date.now() - cached.t < CACHE_TTL) {
      paintGitHub(cached);
      return;
    }

    var controller = typeof AbortController !== 'undefined' ? new AbortController() : null;
    var timer = window.setTimeout(function () {
      if (controller) controller.abort();
    }, 3000);
    var options = controller ? { signal: controller.signal } : {};

    Promise.all([
      fetch('https://api.github.com/repos/' + REPO, options),
      fetch('https://api.github.com/repos/' + REPO + '/releases/latest', options),
    ]).then(function (responses) {
      if (!responses[0].ok || !responses[1].ok) throw new Error('github api');
      return Promise.all([responses[0].json(), responses[1].json()]);
    }).then(function (payloads) {
      window.clearTimeout(timer);
      var data = {
        t: Date.now(),
        stars: payloads[0].stargazers_count,
        version: payloads[1].tag_name,
      };
      try {
        localStorage.setItem(CACHE_KEY, JSON.stringify(data));
      } catch (error) {
        /* ignore quota or privacy-mode errors */
      }
      paintGitHub(data);
    }).catch(function () {
      window.clearTimeout(timer);
      /* keep the static fallback stats */
    });
  }

  all('[data-year]').forEach(function (el) {
    el.textContent = String(new Date().getFullYear());
  });

  loadGitHub();
})();
