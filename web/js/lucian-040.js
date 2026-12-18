/* Lucian UX/UI Prompt #040 · MIT License (c) 2026 Seokwoooo · https://lucianlabs.dev/uxui-prompt/#040 */
(function (global) {
  'use strict';

  var rootEl = null;
  var hlEl = null;
  var items = [];
  var onSelectCb = null;

  function placeHighlight(btn) {
    if (!hlEl || !btn || !btn.parentNode) return;
    hlEl.style.setProperty('--y', btn.parentNode.offsetTop + 'px');
  }

  function setActive(viewKey, triggerCallback) {
    var target = null;
    items.forEach(function (it) {
      var match = it.getAttribute('data-view') === viewKey;
      if (match) {
        it.setAttribute('aria-current', 'page');
        target = it;
      } else {
        it.removeAttribute('aria-current');
      }
    });
    if (target) placeHighlight(target);
    if (rootEl) rootEl.classList.remove('is-mobile-open');
    var mobBtn = document.getElementById('mobileMenuBtn');
    if (mobBtn) mobBtn.setAttribute('aria-expanded', 'false');
    if (triggerCallback && typeof onSelectCb === 'function') {
      onSelectCb(viewKey);
    }
  }

  function init(onSelect) {
    onSelectCb = onSelect;
    rootEl = document.getElementById('sideRail');
    if (!rootEl) return;
    var tog = rootEl.querySelector('.u040-tog');
    hlEl = rootEl.querySelector('.u040-hl');
    items = Array.prototype.slice.call(rootEl.querySelectorAll('.u040-it'));

    if (tog) {
      tog.addEventListener('click', function () {
        var wide = !rootEl.classList.contains('is-wide');
        rootEl.classList.toggle('is-wide', wide);
        tog.setAttribute('aria-expanded', String(wide));
        tog.setAttribute('aria-label', wide ? 'Collapse navigation' : 'Expand navigation');
        localStorage.setItem('datamars_rail_wide', wide ? '1' : '0');
      });
      if (localStorage.getItem('datamars_rail_wide') === '0') {
        rootEl.classList.remove('is-wide');
        tog.setAttribute('aria-expanded', 'false');
      }
    }

    items.forEach(function (it, i) {
      it.addEventListener('click', function () {
        setActive(it.getAttribute('data-view'), true);
      });
      it.addEventListener('keydown', function (e) {
        var d = e.key === 'ArrowDown' ? 1 : e.key === 'ArrowUp' ? -1 : 0;
        if (d) {
          e.preventDefault();
          items[(i + d + items.length) % items.length].focus();
        }
      });
    });

    var mobBtn = document.getElementById('mobileMenuBtn');
    if (mobBtn) {
      mobBtn.addEventListener('click', function () {
        var open = !rootEl.classList.contains('is-mobile-open');
        rootEl.classList.toggle('is-mobile-open', open);
        mobBtn.setAttribute('aria-expanded', String(open));
      });
    }

    var current = items.find(function (it) { return it.getAttribute('aria-current') === 'page'; }) || items[0];
    if (current) placeHighlight(current);
  }

  function refresh() {
    var current = items.find(function (it) { return it.getAttribute('aria-current') === 'page'; }) || items[0];
    if (current) placeHighlight(current);
  }

  global.LucianRail = {
    init: init,
    setActive: setActive,
    refresh: refresh
  };
})(window);
