/* Mote website: theme, mobile menu, tabs, copy buttons, GitHub data. */
(function () {
  'use strict';

  function all(selector) {
    return Array.prototype.slice.call(document.querySelectorAll(selector));
  }

  /* Theme */
  var root = document.documentElement;
  var darkMedia = window.matchMedia ? window.matchMedia('(prefers-color-scheme: dark)') : null;
  var themeBtn = document.querySelector('[data-theme-toggle]');
  var themeMeta = document.querySelector('meta[name="theme-color"]');

  function savedTheme() {
    try {
      var value = localStorage.getItem('mote.theme');
      return value === 'light' || value === 'dark' ? value : null;
    } catch (error) {
      return null;
    }
  }

  function systemTheme() {
    return darkMedia && darkMedia.matches ? 'dark' : 'light';
  }

  function currentTheme() {
    var attr = root.getAttribute('data-theme');
    return attr === 'light' || attr === 'dark' ? attr : systemTheme();
  }

  function syncTheme(theme) {
    var current = theme || currentTheme();
    if (themeMeta) themeMeta.setAttribute('content', current === 'dark' ? '#141411' : '#f7f3ea');
    if (themeBtn) {
      var key = current === 'dark' ? 'data-label-light' : 'data-label-dark';
      var label = themeBtn.getAttribute(key);
      if (label) themeBtn.setAttribute('aria-label', label);
    }
  }

  syncTheme();

  if (themeBtn) {
    themeBtn.addEventListener('click', function () {
      var next = currentTheme() === 'dark' ? 'light' : 'dark';
      root.setAttribute('data-theme', next);
      try {
        localStorage.setItem('mote.theme', next);
      } catch (error) {}
      syncTheme(next);
    });
  }

  if (darkMedia) {
    var followSystem = function () {
      if (!savedTheme()) syncTheme(systemTheme());
    };
    if (typeof darkMedia.addEventListener === 'function') darkMedia.addEventListener('change', followSystem);
    else if (typeof darkMedia.addListener === 'function') darkMedia.addListener(followSystem);
  }

  /* Mobile menu */
  var menu = document.querySelector('.mobile-menu');
  if (menu) {
    var summary = menu.querySelector('summary');
    menu.addEventListener('click', function (event) {
      var link = event.target && event.target.closest ? event.target.closest('a') : null;
      if (link) menu.open = false;
    });
    document.addEventListener('click', function (event) {
      if (menu.open && !menu.contains(event.target)) menu.open = false;
    });
    document.addEventListener('keydown', function (event) {
      if (event.key === 'Escape' && menu.open) {
        menu.open = false;
        if (summary) summary.focus();
      }
    });
  }

  /* Tabs */
  var desktop = window.matchMedia ? window.matchMedia('(min-width: 1024px)') : null;
  var orientationUpdates = [];

  all('[data-tabs]').forEach(function (group) {
    var tablist = group.querySelector('[role="tablist"]');
    var tabs = Array.prototype.slice.call(group.querySelectorAll('[role="tab"]'));
    if (!tablist || !tabs.length) return;

    function setOrientation() {
      tablist.setAttribute('aria-orientation', desktop && desktop.matches ? 'vertical' : 'horizontal');
    }
    setOrientation();
    if (desktop) orientationUpdates.push(setOrientation);

    function activate(index, focus) {
      tabs.forEach(function (tab, i) {
        var selected = i === index;
        tab.setAttribute('aria-selected', selected ? 'true' : 'false');
        tab.tabIndex = selected ? 0 : -1;
        var panel = document.getElementById(tab.getAttribute('aria-controls'));
        if (panel) panel.hidden = !selected;
      });
      if (focus) tabs[index].focus();
    }

    var initial = 0;
    tabs.forEach(function (tab, i) {
      if (tab.getAttribute('aria-selected') === 'true') initial = i;
      tab.addEventListener('click', function () {
        activate(i, false);
      });
    });
    activate(initial, false);

    tablist.addEventListener('keydown', function (event) {
      var currentIndex = tabs.indexOf(document.activeElement);
      if (currentIndex === -1) return;
      var next = null;
      if (event.key === 'ArrowRight' || event.key === 'ArrowDown') next = (currentIndex + 1) % tabs.length;
      else if (event.key === 'ArrowLeft' || event.key === 'ArrowUp') next = (currentIndex - 1 + tabs.length) % tabs.length;
      else if (event.key === 'Home') next = 0;
      else if (event.key === 'End') next = tabs.length - 1;
      else return;
      event.preventDefault();
      activate(next, true);
    });
  });

  if (desktop) {
    var updateOrientations = function () {
      orientationUpdates.forEach(function (update) { update(); });
    };
    if (typeof desktop.addEventListener === 'function') desktop.addEventListener('change', updateOrientations);
    else if (typeof desktop.addListener === 'function') desktop.addListener(updateOrientations);
  }

  /* Copy buttons */
  var copyTimers = new WeakMap();

  function copyFrom(button) {
    var text = button.getAttribute('data-copy-text');
    if (text === null) {
      var target = document.getElementById(button.getAttribute('data-copy-target') || '');
      if (!target) return;
      text = target.textContent;
    }
    if (!navigator.clipboard || typeof navigator.clipboard.writeText !== 'function') return;

    navigator.clipboard.writeText(text).then(function () {
      button.classList.add('is-copied');
      var status = button.parentElement ? button.parentElement.querySelector('.copy-status') : null;
      if (status) status.textContent = button.getAttribute('data-copied-label') || 'Copied';
      var previous = copyTimers.get(button);
      if (previous) clearTimeout(previous);
      copyTimers.set(button, setTimeout(function () {
        button.classList.remove('is-copied');
        if (status) status.textContent = '';
        copyTimers.delete(button);
      }, 2000));
    }).catch(function () {});
  }

  all('.copy-btn').forEach(function (button) {
    button.addEventListener('click', function () { copyFrom(button); });
  });

  /* GitHub data */
  var CACHE_KEY = 'mote.www.github';
  var CACHE_TTL = 60 * 60 * 1000;
  var REPO_API = 'https://api.github.com/repos/usxs/mote';
  var RELEASE_API = 'https://api.github.com/repos/usxs/mote/releases/latest';

  function readCache() {
    try {
      var data = JSON.parse(localStorage.getItem(CACHE_KEY) || 'null');
      return data && typeof data === 'object' ? data : {};
    } catch (error) {
      return {};
    }
  }

  function writeCache(cache) {
    try {
      localStorage.setItem(CACHE_KEY, JSON.stringify(cache));
    } catch (error) {}
  }

  function revealContainer() {
    all('[data-github-stats]').forEach(function (el) { el.hidden = false; });
  }

  function showStars(count) {
    var text = count > 1000 ? (count / 1000).toFixed(1).replace(/\.0$/, '') + 'k' : String(count);
    all('[data-github-stars]').forEach(function (el) {
      el.textContent = text;
      el.hidden = false;
      var stat = el.closest ? el.closest('.repo-stat') : null;
      if (stat) stat.hidden = false;
    });
    revealContainer();
  }

  function showVersion(version) {
    all('[data-github-version]').forEach(function (el) {
      el.textContent = version;
      el.hidden = false;
      var stat = el.closest ? el.closest('.repo-stat') : null;
      if (stat) stat.hidden = false;
    });
    revealContainer();
  }

  function fetchJson(url) {
    return new Promise(function (resolve, reject) {
      var done = false;
      var controller = typeof AbortController === 'function' ? new AbortController() : null;
      var timer = setTimeout(function () {
        if (done) return;
        done = true;
        if (controller) controller.abort();
        reject(new Error('timeout'));
      }, 3000);
      var options = { headers: { Accept: 'application/vnd.github+json' }, cache: 'no-store' };
      if (controller) options.signal = controller.signal;
      fetch(url, options).then(function (response) {
        if (!response.ok) throw new Error('HTTP ' + response.status);
        return response.json();
      }).then(function (data) {
        if (done) return;
        done = true;
        clearTimeout(timer);
        resolve(data);
      }).catch(function (error) {
        if (done) return;
        done = true;
        clearTimeout(timer);
        reject(error);
      });
    });
  }

  function loadGithub() {
    var cache = readCache();
    var now = Date.now();
    var stars = cache.stars && cache.stars.expires > now && typeof cache.stars.value === 'number' ? cache.stars : null;
    var version = cache.version && typeof cache.version.value === 'string' && cache.version.value ? cache.version : null;

    if (stars) showStars(stars.value);
    else fetchJson(REPO_API).then(function (data) {
      if (data && typeof data.stargazers_count === 'number' && isFinite(data.stargazers_count)) {
        cache.stars = { value: data.stargazers_count, expires: Date.now() + CACHE_TTL };
        writeCache(cache);
        showStars(data.stargazers_count);
      }
    }).catch(function () {});

    if (version) showVersion(version.value);
    if (!version || version.expires <= now) fetchJson(RELEASE_API).then(function (data) {
      if (data && typeof data.tag_name === 'string' && data.tag_name) {
        cache.version = { value: data.tag_name, expires: Date.now() + CACHE_TTL };
        writeCache(cache);
        showVersion(data.tag_name);
      } else if (version) {
        showVersion(version.value);
      }
    }).catch(function () {
      if (version) showVersion(version.value);
    });
  }

  var githubStarted = false;
  function startGithub() {
    if (githubStarted) return;
    githubStarted = true;
    loadGithub();
  }
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', startGithub, { once: true });
  else startGithub();
})();
