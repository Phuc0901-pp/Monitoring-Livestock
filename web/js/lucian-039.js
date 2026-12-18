/* Lucian UX/UI Prompt #039 · MIT License (c) 2026 Seokwoooo · https://lucianlabs.dev/uxui-prompt/#039 */
/* Ported for Strict CSP Plain HTML as 5-tab Command Center navigation with sliding spring pill and keyboard ArrowLeft/ArrowRight support. */
(function (global) {
  'use strict';

  var instances = [];

  function init(onChange) {
    var roots = document.querySelectorAll('.u039');
    roots.forEach(function (root) {
      var tabs = Array.prototype.slice.call(root.querySelectorAll('.u039-tab'));
      var pill = root.querySelector('.u039-pill');
      var cur = 0;

      function movePill(animate) {
        var t = tabs[cur];
        if (!t || !pill) return;
        if (!animate) pill.style.transition = 'none';
        pill.style.setProperty('--x', t.offsetLeft + 'px');
        pill.style.setProperty('--w', t.offsetWidth + 'px');
        if (!animate) {
          void pill.offsetWidth;
          pill.style.transition = '';
        }
      }

      function select(i, focus) {
        if (i < 0 || i >= tabs.length) return;
        cur = i;
        tabs.forEach(function (t, k) {
          t.setAttribute('aria-selected', String(k === i));
          t.tabIndex = k === i ? 0 : -1;
        });
        if (focus) tabs[i].focus();
        movePill(true);
        if (typeof tabs[i].scrollIntoView === 'function') {
          tabs[i].scrollIntoView({ behavior: 'smooth', inline: 'nearest', block: 'nearest' });
        }
        if (typeof onChange === 'function') {
          onChange(tabs[i].getAttribute('data-tab') || String(i), i);
        }
      }

      tabs.forEach(function (t, i) {
        t.addEventListener('click', function () {
          select(i, false);
        });
        t.addEventListener('keydown', function (e) {
          var d = e.key === 'ArrowRight' ? 1 : e.key === 'ArrowLeft' ? -1 : 0;
          if (d) {
            e.preventDefault();
            select((i + d + tabs.length) % tabs.length, true);
          } else if (e.key === 'Home') {
            e.preventDefault();
            select(0, true);
          } else if (e.key === 'End') {
            e.preventDefault();
            select(tabs.length - 1, true);
          }
        });
      });

      tabs.forEach(function (t, k) {
        t.tabIndex = k === 0 ? 0 : -1;
      });
      movePill(false);

      instances.push({
        movePill: movePill,
        selectByKey: function (key) {
          var idx = tabs.findIndex(function (t) {
            return t.getAttribute('data-tab') === key;
          });
          if (idx >= 0) select(idx, false);
        }
      });
    });

    global.addEventListener('resize', function () {
      instances.forEach(function (inst) {
        inst.movePill(false);
      });
    });
  }

  function refresh() {
    instances.forEach(function (inst) {
      inst.movePill(false);
    });
  }

  function selectTab(key) {
    instances.forEach(function (inst) {
      inst.selectByKey(key);
    });
  }

  global.LucianTabs = {
    init: init,
    refresh: refresh,
    selectTab: selectTab
  };
})(window);
