/* Lucian UX/UI Prompt #097 · MIT License (c) 2026 Seokwoooo · https://lucianlabs.dev/uxui-prompt/#097 */
(function (global) {
  'use strict';

  function mount(container, cfg) {
    if (!container) return;
    var slices = Array.isArray(cfg && cfg.slices) ? cfg.slices : [];
    var eyebrow = (cfg && cfg.eyebrow) || '';
    var title = (cfg && cfg.title) || '';
    var totalLabel = (cfg && cfg.totalLabel) || 'Total';
    var subLabel = (cfg && cfg.subLabel) || '';
    var activeKey = (cfg && cfg.activeKey) || '';
    var onSelect = (cfg && typeof cfg.onSelect === 'function') ? cfg.onSelect : null;
    var rm = window.matchMedia('(prefers-reduced-motion: reduce)').matches;

    container.innerHTML = '';
    var root = document.createElement('div');
    root.className = 'ux u097';

    var h = document.createElement('div');
    h.className = 'u097-h';
    var hSmall = document.createElement('small');
    hSmall.textContent = eyebrow;
    var hBold = document.createElement('b');
    hBold.textContent = title;
    h.appendChild(hSmall);
    h.appendChild(hBold);

    var dn = document.createElement('div');
    dn.className = 'u097-dn';
    var svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
    svg.setAttribute('viewBox', '0 0 216 216');
    svg.setAttribute('aria-hidden', 'true');
    var trk = document.createElementNS('http://www.w3.org/2000/svg', 'circle');
    trk.setAttribute('class', 'u097-trk');
    trk.setAttribute('cx', '108');
    trk.setAttribute('cy', '108');
    trk.setAttribute('r', '80');
    svg.appendChild(trk);

    var center = document.createElement('div');
    center.className = 'u097-c';
    center.setAttribute('aria-live', 'polite');
    var cs = document.createElement('small');
    var cb = document.createElement('b');
    var cp = document.createElement('span');
    center.appendChild(cs);
    center.appendChild(cb);
    center.appendChild(cp);
    dn.appendChild(svg);
    dn.appendChild(center);

    var lg = document.createElement('div');
    lg.className = 'u097-lg';
    lg.setAttribute('role', 'group');
    lg.setAttribute('aria-label', title || 'Donut legend');

    root.appendChild(h);
    root.appendChild(dn);
    root.appendChild(lg);
    container.appendChild(root);

    var R = 80;
    var C = 2 * Math.PI * R;
    var GAP = 3;
    var on = slices.map(function () { return true; });
    var fr = slices.map(function () { return 0; });
    var act = -1;
    var tw = 0;
    var shownTotal = 0;
    var cnt = 0;

    function total() {
      return slices.reduce(function (s, d, i) { return s + (on[i] ? Math.max(0, d.value) : 0); }, 0);
    }

    var segs = slices.map(function (d, i) {
      var c = document.createElementNS('http://www.w3.org/2000/svg', 'circle');
      c.setAttribute('class', 'u097-sg');
      c.setAttribute('cx', '108');
      c.setAttribute('cy', '108');
      c.setAttribute('r', String(R));
      c.style.stroke = d.color;
      c.addEventListener('pointerenter', function () { focusSlice(i); });
      c.addEventListener('click', function () {
        if (onSelect) onSelect(d, i);
        else toggleSlice(i);
      });
      svg.appendChild(c);
      return c;
    });

    var items = slices.map(function (d, i) {
      var b = document.createElement('button');
      b.type = 'button';
      var isSelected = Boolean(activeKey && (d.key === activeKey || d.label === activeKey));
      b.className = 'u097-it' + (isSelected ? ' is-selected' : '');
      b.style.setProperty('--c', d.color);
      b.setAttribute('aria-pressed', onSelect ? String(isSelected) : 'true');
      var dot = document.createElement('i');
      dot.setAttribute('aria-hidden', 'true');
      var sp = document.createElement('span');
      sp.textContent = d.label;
      var sm = document.createElement('small');
      sm.textContent = Number(d.value || 0).toLocaleString();
      b.appendChild(dot);
      b.appendChild(sp);
      b.appendChild(sm);
      b.setAttribute('aria-label', d.label + ' ' + d.value + ', ' + (onSelect ? (isSelected ? 'selected' : 'filter') : 'included'));
      b.addEventListener('pointerenter', function () { focusSlice(i); });
      b.addEventListener('focus', function () { focusSlice(i); });
      b.addEventListener('click', function () {
        if (onSelect) onSelect(d, i);
        else toggleSlice(i);
      });
      lg.appendChild(b);
      return b;
    });

    svg.addEventListener('pointerleave', function () { focusSlice(-1); });
    lg.addEventListener('pointerleave', function () { if (!lg.contains(document.activeElement)) focusSlice(-1); });
    lg.addEventListener('focusout', function (e) { if (!lg.contains(e.relatedTarget)) focusSlice(-1); });

    function paint() {
      var acc = 0;
      segs.forEach(function (c, i) {
        var len = fr[i] * C;
        var vis = Math.max(0, len - GAP);
        c.setAttribute('stroke-dasharray', vis.toFixed(2) + ' ' + C.toFixed(2));
        c.setAttribute('stroke-dashoffset', (-acc - GAP / 2).toFixed(2));
        var mid = (acc + len / 2) / C * Math.PI * 2;
        c.style.transform = i === act && on[i]
          ? 'translate(' + (Math.cos(mid) * 7).toFixed(2) + 'px,' + (Math.sin(mid) * 7).toFixed(2) + 'px)'
          : '';
        acc += len;
      });
    }

    function morph(stagger) {
      cancelAnimationFrame(tw);
      var t = total() || 1;
      var to = slices.map(function (d, i) { return on[i] ? Math.max(0, d.value) / t : 0; });
      var from = fr.slice();
      var t0 = performance.now();
      var dur = rm ? 1 : stagger ? 900 : 520;
      (function f(n) {
        if (!root.isConnected) return;
        var k = Math.min(1, (n - t0) / dur);
        fr = from.map(function (v, i) {
          var kk = stagger ? Math.max(0, Math.min(1, (k - i * 0.08) / 0.65)) : k;
          var e = kk < 0.5 ? 4 * kk * kk * kk : 1 - Math.pow(-2 * kk + 2, 3) / 2;
          return v + (to[i] - v) * e;
        });
        paint();
        if (k < 1) tw = requestAnimationFrame(f);
      })(t0);
    }

    function rollTotal(to) {
      var from = shownTotal;
      var t0 = performance.now();
      var dur = rm ? 1 : 500;
      var my = ++cnt;
      (function f(n) {
        if (!root.isConnected || my !== cnt || act >= 0) return;
        var k = Math.min(1, (n - t0) / dur);
        var e = 1 - Math.pow(1 - k, 3);
        shownTotal = from + (to - from) * e;
        cb.textContent = Math.round(shownTotal).toLocaleString();
        if (k < 1) requestAnimationFrame(f);
      })(t0);
    }

    function updateLabel() {
      center.classList.remove('sw');
      void center.offsetWidth;
      center.classList.add('sw');
      var t = total();
      if (act >= 0 && on[act]) {
        cs.textContent = slices[act].label;
        cb.textContent = Number(slices[act].value).toLocaleString();
        cp.textContent = t > 0 ? ((slices[act].value / t) * 100).toFixed(1) + '%' : '0.0%';
      } else {
        var n = on.filter(Boolean).length;
        cs.textContent = n === slices.length ? totalLabel : n + '/' + slices.length;
        cb.textContent = Math.round(shownTotal).toLocaleString();
        var fullTotal = slices.reduce(function (s, d) { return s + d.value; }, 0);
        cp.textContent = n === slices.length ? subLabel : (t.toLocaleString() + ' / ' + fullTotal.toLocaleString());
        rollTotal(t);
      }
    }

    function focusSlice(i) {
      if (i === act) return;
      act = i;
      root.classList.toggle('has', i >= 0 && on[i]);
      segs.forEach(function (c, k) { c.classList.toggle('on', k === i && on[k]); });
      items.forEach(function (b, k) { b.classList.toggle('on', k === i); });
      paint();
      updateLabel();
    }

    function toggleSlice(i) {
      if (on[i] && on.filter(Boolean).length === 1) return;
      on[i] = !on[i];
      items[i].setAttribute('aria-pressed', String(on[i]));
      items[i].setAttribute('aria-label', slices[i].label + ' ' + slices[i].value + ', ' + (on[i] ? 'included' : 'excluded'));
      morph(false);
      act = -2;
      focusSlice(on[i] ? i : -1);
    }

    shownTotal = 0;
    updateLabel();
    morph(!rm);
  }

  global.LucianDonut = {
    mount: mount
  };
})(window);
