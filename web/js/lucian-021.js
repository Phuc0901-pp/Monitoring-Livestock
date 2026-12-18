/* Lucian UX/UI Prompt #021 · MIT License (c) 2026 Seokwoooo · https://lucianlabs.dev/uxui-prompt/#021 */
/* Ported for Strict CSP Plain HTML with Light/Dark theme persistence on <html data-theme>. */
(function (global) {
  'use strict';

  function applyTheme(theme) {
    var root = document.querySelector('.u021');
    var night = theme === 'dark';
    document.documentElement.setAttribute('data-theme', night ? 'dark' : 'light');
    localStorage.setItem('datamars_theme', night ? 'dark' : 'light');
    if (root) {
      root.classList.toggle('is-night', night);
      var sw = root.querySelector('.u021-sw');
      if (sw) sw.setAttribute('aria-checked', String(night));
    }
  }

  function init() {
    var saved = localStorage.getItem('datamars_theme');
    var prefersDark = global.matchMedia && global.matchMedia('(prefers-color-scheme: dark)').matches;
    var initial = saved || (prefersDark ? 'dark' : 'light');
    applyTheme(initial);

    var roots = document.querySelectorAll('.u021');
    roots.forEach(function (root) {
      var sw = root.querySelector('.u021-sw');
      if (!sw) return;
      sw.addEventListener('click', function () {
        var next = root.classList.contains('is-night') ? 'light' : 'dark';
        applyTheme(next);
      });
    });
  }

  global.LucianThemeSwitch = {
    init: init,
    applyTheme: applyTheme
  };
})(window);
