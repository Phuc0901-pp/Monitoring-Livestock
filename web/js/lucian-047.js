/* Lucian UX/UI Prompt #047 · MIT License (c) 2026 Seokwoooo · https://lucianlabs.dev/uxui-prompt/#047 */
/* Ported segmented control for Strict CSP Plain HTML (language switcher, reproduction sub-views, triage filter). */
(function (global) {
  'use strict';

  var registry = [];

  function initAll() {
    var segs = document.querySelectorAll('.u047-seg');
    segs.forEach(function (seg) {
      var knob = seg.querySelector('.u047-knob');
      var opts = Array.prototype.slice.call(seg.querySelectorAll('.u047-opt'));
      if (!knob || !opts.length) return;

      var cur = opts.findIndex(function (o) {
        return o.getAttribute('aria-checked') === 'true';
      });
      if (cur < 0) cur = 0;

      function place(dir, animate) {
        var o = opts[cur];
        if (!o) return;
        if (!animate) knob.style.transition = 'none';
        seg.classList.toggle('go-r', dir > 0);
        seg.classList.toggle('go-l', dir < 0);
        knob.style.setProperty('--l', o.offsetLeft + 'px');
        knob.style.setProperty('--r', Math.max(0, seg.clientWidth - o.offsetLeft - o.offsetWidth) + 'px');
        if (!animate) {
          void knob.offsetWidth;
          knob.style.transition = '';
        }
      }

      function select(i, focus, silent) {
        if (i < 0 || i >= opts.length) return;
        var dir = i > cur ? 1 : i < cur ? -1 : 0;
        cur = i;
        opts.forEach(function (o, k) {
          o.setAttribute('aria-checked', String(k === i));
          o.tabIndex = k === i ? 0 : -1;
        });
        if (focus) opts[i].focus();
        place(dir, !silent);
        if (!silent) {
          seg.dispatchEvent(new CustomEvent('seg-change', {
            bubbles: true,
            detail: { value: opts[i].getAttribute('data-value') || '', index: i }
          }));
        }
      }

      opts.forEach(function (o, i) {
        o.addEventListener('click', function () {
          select(i, false, false);
        });
        o.addEventListener('keydown', function (e) {
          var d = (e.key === 'ArrowRight' || e.key === 'ArrowDown') ? 1 :
            (e.key === 'ArrowLeft' || e.key === 'ArrowUp') ? -1 : 0;
          if (d) {
            e.preventDefault();
            select((i + d + opts.length) % opts.length, true, false);
          }
        });
      });

      select(cur, false, true);

      registry.push({
        seg: seg,
        place: function () { place(0, false); },
        setValue: function (val) {
          var idx = opts.findIndex(function (o) {
            return o.getAttribute('data-value') === val;
          });
          if (idx >= 0) select(idx, false, true);
        }
      });
    });

    global.addEventListener('resize', refreshAll);
  }

  function refreshAll() {
    registry.forEach(function (item) {
      item.place();
    });
  }

  function setValue(segId, val) {
    registry.forEach(function (item) {
      if (item.seg.id === segId) item.setValue(val);
    });
  }

  global.LucianSegmented = {
    initAll: initAll,
    refreshAll: refreshAll,
    setValue: setValue
  };
})(window);
