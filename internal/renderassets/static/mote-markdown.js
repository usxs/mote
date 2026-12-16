/* Shared Markdown enhancements: KaTeX math and Mermaid diagrams.
 * Loaded on demand; safe to call after every innerHTML update.
 */
(function () {
  'use strict';

  var BASE = '/assets/mote/';
  var katexPromise = null;
  var mermaidPromise = null;
  var mermaidQueue = Promise.resolve();

  function loadStyle(href) {
    var existing = document.querySelector('link[data-mote-style="' + href + '"]');
    if (existing) return Promise.resolve();
    return new Promise(function (resolve) {
      var link = document.createElement('link');
      link.rel = 'stylesheet';
      link.href = href;
      link.setAttribute('data-mote-style', href);
      link.onload = function () { resolve(); };
      link.onerror = function () {
        link.remove();
        resolve();
      };
      document.head.appendChild(link);
    });
  }

  function loadScript(src) {
    return new Promise(function (resolve, reject) {
      var script = document.createElement('script');
      script.src = src;
      script.async = true;
      script.onload = function () { resolve(); };
      script.onerror = function () {
        script.remove();
        reject(new Error('无法加载 ' + src));
      };
      document.head.appendChild(script);
    });
  }

  function loadKatex() {
    if (window.katex && typeof window.katex.render === 'function') {
      return Promise.resolve(window.katex);
    }
    if (!katexPromise) {
      katexPromise = Promise.all([
        loadStyle(BASE + 'vendor/katex/katex.min.css'),
        loadScript(BASE + 'vendor/katex/katex.min.js')
      ]).then(function () {
        if (!window.katex || typeof window.katex.render !== 'function') {
          throw new Error('KaTeX 不可用');
        }
        return window.katex;
      }).catch(function (err) {
        katexPromise = null;
        throw err;
      });
    }
    return katexPromise;
  }

  function loadMermaid() {
    if (window.mermaid && typeof window.mermaid.run === 'function') {
      return Promise.resolve(window.mermaid);
    }
    if (!mermaidPromise) {
      mermaidPromise = loadScript(BASE + 'vendor/mermaid/mermaid.min.js').then(function () {
        if (!window.mermaid || typeof window.mermaid.run !== 'function') {
          throw new Error('Mermaid 不可用');
        }
        return window.mermaid;
      }).catch(function (err) {
        mermaidPromise = null;
        throw err;
      });
    }
    return mermaidPromise;
  }

  function currentTheme() {
    var root = document.documentElement;
    var theme = root.getAttribute('data-theme');
    if (theme === 'dark' || theme === 'light') return theme;
    var mode = root.getAttribute('data-theme-mode');
    if (mode === 'dark' || mode === 'light') return mode;
    return window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
  }

  function enhanceMath(root) {
    if (!root || !root.querySelectorAll) return Promise.resolve();
    var all = root.querySelectorAll('.math');
    var pending = [];
    for (var i = 0; i < all.length; i++) {
      var el = all[i];
      if (el.hasAttribute('data-mote-math')) continue;
      el.setAttribute('data-mote-math', 'pending');
      pending.push(el);
    }
    if (!pending.length) return Promise.resolve();
    return loadKatex().then(function (katex) {
      pending.forEach(function (el) {
        var tex = el.textContent || '';
        var display = el.classList.contains('math-block') || el.classList.contains('math-display');
        try {
          katex.render(tex, el, {
            displayMode: display,
            throwOnError: false,
            strict: 'ignore',
            trust: false
          });
          el.setAttribute('data-mote-math', 'done');
        } catch (err) {
          el.setAttribute('data-mote-math', 'error');
        }
      });
    }).catch(function () {
      pending.forEach(function (el) { el.removeAttribute('data-mote-math'); });
    });
  }

  function initializeMermaid(mermaid) {
    mermaid.initialize({
      startOnLoad: false,
      securityLevel: 'strict',
      theme: currentTheme() === 'dark' ? 'dark' : 'default',
      fontFamily: 'inherit'
    });
  }

  function collectMermaid(root) {
    if (!root || !root.querySelectorAll) return [];
    var nodes = [];
    var codes = root.querySelectorAll('pre > code');
    for (var i = 0; i < codes.length; i++) {
      var code = codes[i];
      var classes = (code.getAttribute('class') || '').split(/\s+/);
      var isMermaid = classes.some(function (name) {
        return name.toLowerCase() === 'language-mermaid';
      });
      if (!isMermaid) continue;
      var pre = code.parentNode;
      if (!pre || pre.tagName !== 'PRE' || !pre.parentNode) continue;
      var diagram = document.createElement('div');
      diagram.className = 'mermaid';
      diagram.textContent = (code.textContent || '').trim();
      diagram.setAttribute('data-mote-mermaid', 'pending');
      pre.parentNode.replaceChild(diagram, pre);
      nodes.push(diagram);
    }
    return nodes;
  }

  function renderMermaidNodes(nodes) {
    if (!nodes.length) return Promise.resolve();
    mermaidQueue = mermaidQueue.then(function () {
      return loadMermaid().then(function (mermaid) {
        initializeMermaid(mermaid);
        return nodes.reduce(function (chain, node) {
          return chain.then(function () {
            if (node.getAttribute('data-mote-mermaid') !== 'pending') return;
            var source = node.__moteMermaidSource;
            if (typeof source !== 'string') {
              source = node.textContent || '';
              node.__moteMermaidSource = source;
            }
            if (!source.trim()) {
              node.setAttribute('data-mote-mermaid', 'error');
              return;
            }
            return Promise.resolve()
              .then(function () { return mermaid.run({ nodes: [node] }); })
              .then(function () {
                if (node.querySelector('svg')) {
                  node.setAttribute('data-mote-mermaid', 'done');
                } else {
                  throw new Error('empty diagram');
                }
              })
              .catch(function () {
                node.textContent = source;
                node.removeAttribute('data-processed');
                node.classList.add('mermaid-error');
                node.setAttribute('data-mote-mermaid', 'error');
              });
          });
        }, Promise.resolve());
      }).catch(function () {
        nodes.forEach(function (node) {
          if (node.getAttribute('data-mote-mermaid') === 'pending') {
            node.textContent = node.__moteMermaidSource || node.textContent || '';
            node.removeAttribute('data-processed');
            node.classList.add('mermaid-error');
            node.setAttribute('data-mote-mermaid', 'error');
          }
        });
      });
    });
    return mermaidQueue;
  }

  function enhanceMermaid(root) {
    var nodes = collectMermaid(root);
    if (!nodes.length) return Promise.resolve();
    return renderMermaidNodes(nodes);
  }

  function rerenderMermaid() {
    if (!window.mermaid) return;
    var nodes = document.querySelectorAll('.mermaid[data-mote-mermaid="done"]');
    var pending = [];
    for (var i = 0; i < nodes.length; i++) {
      var node = nodes[i];
      var source = node.__moteMermaidSource;
      if (typeof source !== 'string' || !source) continue;
      node.textContent = source;
      node.removeAttribute('data-processed');
      node.classList.remove('mermaid-error');
      node.setAttribute('data-mote-mermaid', 'pending');
      pending.push(node);
    }
    if (pending.length) renderMermaidNodes(pending);
  }

  function enhance(root) {
    if (!root) return Promise.resolve();
    return Promise.all([enhanceMath(root), enhanceMermaid(root)]);
  }

  var lastTheme = currentTheme();
  if (window.MutationObserver) {
    new MutationObserver(function () {
      var next = currentTheme();
      if (next === lastTheme) return;
      lastTheme = next;
      rerenderMermaid();
    }).observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] });
  }
  if (window.matchMedia) {
    var media = window.matchMedia('(prefers-color-scheme: dark)');
    if (media && typeof media.addEventListener === 'function') {
      media.addEventListener('change', function () {
        var next = currentTheme();
        if (next === lastTheme) return;
        lastTheme = next;
        rerenderMermaid();
      });
    }
  }

  window.MoteMarkdown = {
    enhance: enhance,
    rerenderMermaid: rerenderMermaid
  };
})();
