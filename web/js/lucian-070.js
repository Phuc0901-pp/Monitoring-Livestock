/* Lucian UX/UI Prompt #070 · MIT License (c) 2026 Seokwoooo · https://lucianlabs.dev/uxui-prompt/#070 */
/* Ported for Strict CSP Plain HTML as accessible stacking toast notifications (aria-live, swipe-dismiss, hover fan-out). */
(function (global) {
  'use strict';

  var zone = null;
  var live = null;
  var list = [];
  var open = false;
  var DUR = 4500;
  var seq = 0;
  var rm = false;

  var ICON = {
    ok: '<svg viewBox="0 0 18 18"><path d="M4 9.4l3.2 3.2L14 5.6"/></svg>',
    err: '<svg viewBox="0 0 18 18"><path d="M9 5v5M9 13h.01"/></svg>',
    warn: '<svg viewBox="0 0 18 18"><path d="M9 3.5l6.5 11H2.5zM9 8v3M9 13h.01"/></svg>',
    info: '<svg viewBox="0 0 18 18"><path d="M9 8v5M9 5.3h.01"/><circle cx="9" cy="9" r="7"/></svg>'
  };

  var TONE_CLASS = {
    ok: 'tone-ok',
    err: 'tone-err',
    warn: 'tone-warn',
    info: 'tone-info'
  };

  function layout() {
    var acc = 0;
    list.forEach(function (t, i) {
      var el = t.el;
      el.classList.toggle('back', !open && i > 0);
      if (open) {
        el.style.setProperty('--y', -acc + 'px');
        el.style.setProperty('--s', '1');
        el.style.setProperty('--o', '1');
        acc += el.offsetHeight + 8;
      } else {
        el.style.setProperty('--y', -(i * 14) + 'px');
        el.style.setProperty('--s', (1 - i * 0.06).toFixed(2));
        el.style.setProperty('--o', i > 2 ? '0' : '1');
      }
      el.style.zIndex = String(50 - i);
      el.inert = !open && i > 0;
    });
  }

  function remove(t, dir) {
    var i = list.indexOf(t);
    if (i < 0) return;
    list.splice(i, 1);
    t.el.classList.add('leave');
    if (dir) {
      t.el.style.setProperty('--dir', String(dir));
      t.el.classList.add('side');
    }
    setTimeout(function () {
      t.el.remove();
    }, rm ? 50 : 450);
    layout();
  }

  function setOpen(v) {
    if (open === v) return;
    open = v;
    layout();
  }

  function push(opts) {
    if (!zone) return;
    var k = TONE_CLASS[opts.kind] ? opts.kind : 'info';
    var title = String(opts.title || '');
    var detail = String(opts.detail || '');

    var el = document.createElement('div');
    el.className = 'u070-t enter ' + TONE_CLASS[k];
    el.setAttribute('role', k === 'err' ? 'alert' : 'status');

    var ic = document.createElement('span');
    ic.className = 'u070-ic';
    ic.setAttribute('aria-hidden', 'true');
    ic.innerHTML = ICON[k];

    var tx = document.createElement('span');
    tx.className = 'u070-tx';
    var b = document.createElement('b');
    b.textContent = title;
    var small = document.createElement('small');
    small.textContent = detail;
    tx.appendChild(b);
    tx.appendChild(small);

    var closeBtn = document.createElement('button');
    closeBtn.className = 'u070-x';
    closeBtn.type = 'button';
    closeBtn.setAttribute('aria-label', 'Dismiss notification');
    closeBtn.innerHTML = '<svg viewBox="0 0 14 14"><path d="M3.5 3.5l7 7M10.5 3.5l-7 7"/></svg>';

    var bar = document.createElement('span');
    bar.className = 'u070-bar';
    bar.setAttribute('aria-hidden', 'true');

    el.appendChild(ic);
    el.appendChild(tx);
    el.appendChild(closeBtn);
    el.appendChild(bar);

    var t = { el: el, left: DUR, id: ++seq, k: k };
    zone.appendChild(el);
    list.unshift(t);
    if (list.length > 5) {
      remove(list[list.length - 1], 0);
    }
    void el.offsetWidth;
    el.classList.remove('enter');
    layout();
    if (live) live.textContent = title + (detail ? ': ' + detail : '');

    closeBtn.addEventListener('click', function () {
      remove(t, 0);
    });

    var sx = 0;
    var dx = 0;
    var down = false;
    el.addEventListener('pointerdown', function (e) {
      if (e.target.closest('button')) return;
      down = true;
      sx = e.clientX;
      dx = 0;
      el.setPointerCapture(e.pointerId);
      el.classList.add('drag');
    });
    el.addEventListener('pointermove', function (e) {
      if (!down) return;
      dx = e.clientX - sx;
      el.style.setProperty('--dx', dx + 'px');
      el.style.setProperty('--o', String(Math.max(0.2, 1 - Math.abs(dx) / 260)));
    });
    function end() {
      if (!down) return;
      down = false;
      el.classList.remove('drag');
      if (Math.abs(dx) > 90) {
        remove(t, dx > 0 ? 1 : -1);
      } else {
        el.style.setProperty('--dx', '0px');
        layout();
      }
    }
    el.addEventListener('pointerup', end);
    el.addEventListener('pointercancel', end);
  }

  function init() {
    var dock = document.querySelector('.u070-dock');
    if (!dock) return;
    zone = dock.querySelector('.u070-zone');
    live = dock.querySelector('.u070-live');
    rm = global.matchMedia && global.matchMedia('(prefers-reduced-motion: reduce)').matches;
    if (!zone) return;

    zone.addEventListener('pointerenter', function (e) {
      if (e.pointerType === 'mouse') setOpen(true);
    });
    zone.addEventListener('pointerleave', function (e) {
      if (e.pointerType === 'mouse' && !zone.contains(document.activeElement)) setOpen(false);
    });
    zone.addEventListener('focusin', function () { setOpen(true); });
    zone.addEventListener('focusout', function (e) {
      if (!zone.contains(e.relatedTarget)) setOpen(false);
    });

    var last = performance.now();
    (function loop(now) {
      var dt = now - last;
      last = now;
      if (!open) {
        list.slice().forEach(function (t, i) {
          if (i > 0 || t.left === Infinity) return;
          t.left -= dt;
          t.el.style.setProperty('--left', Math.max(0, t.left / DUR).toFixed(3));
          if (t.left <= 0) remove(t, 0);
        });
      }
      requestAnimationFrame(loop);
    })(last);
  }

  global.LucianToast = {
    init: init,
    push: push
  };
})(window);
