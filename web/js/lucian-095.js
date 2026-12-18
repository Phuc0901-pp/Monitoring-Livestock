/* Lucian UX/UI Prompt #095 · MIT License (c) 2026 Seokwoooo · https://lucianlabs.dev/uxui-prompt/#095 */
(function (global) {
  'use strict';

  function mount(container, cfg) {
    if (!container) return;
    var datasets = Array.isArray(cfg && cfg.datasets) ? cfg.datasets : [];
    if (!datasets.length) return;
    var onBarClick = cfg && cfg.onBarClick;
    var selectedKey = (cfg && cfg.selectedKey) || '';
    var rm = window.matchMedia('(prefers-reduced-motion: reduce)').matches;

    container.innerHTML = '';
    var root = document.createElement('div');
    root.className = 'ux u095';

    var header = document.createElement('div');
    header.className = 'u095-h';

    var left = document.createElement('div');
    var topRow = document.createElement('div');
    topRow.className = 'u095-top';
    var lab = document.createElement('small');
    lab.className = 'u095-lab';
    var dl = document.createElement('span');
    dl.className = 'u095-dl';
    topRow.appendChild(lab);
    topRow.appendChild(dl);
    var bigWrap = document.createElement('div');
    bigWrap.className = 'u095-v';
    var big = document.createElement('b');
    big.textContent = '0';
    bigWrap.appendChild(big);
    left.appendChild(topRow);
    left.appendChild(bigWrap);

    var seg = document.createElement('div');
    seg.className = 'u095-seg';
    seg.setAttribute('role', 'group');
    seg.setAttribute('aria-label', 'Metric series');
    var segBtns = datasets.map(function (ds, idx) {
      var btn = document.createElement('button');
      btn.type = 'button';
      btn.textContent = ds.tabLabel;
      btn.setAttribute('aria-pressed', String(idx === 0));
      seg.appendChild(btn);
      return btn;
    });

    header.appendChild(left);
    header.appendChild(seg);

    var ch = document.createElement('div');
    ch.className = 'u095-ch';
    var grid = document.createElement('div');
    grid.className = 'u095-grid';
    grid.setAttribute('aria-hidden', 'true');
    var bars = document.createElement('div');
    bars.className = 'u095-bars';
    bars.setAttribute('role', 'group');
    bars.setAttribute('aria-label', 'Farm comparison bars');
    var avg = document.createElement('div');
    avg.className = 'u095-avg';
    avg.setAttribute('aria-hidden', 'true');
    var avgSpan = document.createElement('span');
    avgSpan.textContent = 'Avg';
    avg.appendChild(avgSpan);
    var tip = document.createElement('div');
    tip.className = 'u095-tip';
    tip.setAttribute('aria-hidden', 'true');
    var tipSpan = document.createElement('span');
    tip.appendChild(tipSpan);

    ch.appendChild(grid);
    ch.appendChild(bars);
    ch.appendChild(avg);
    ch.appendChild(tip);

    root.appendChild(header);
    root.appendChild(ch);
    container.appendChild(root);

    var G = [0, 1, 2, 3].map(function (k) {
      var g = document.createElement('div');
      g.className = 'u095-gl';
      g.style.bottom = (k / 3 * 100).toFixed(3) + '%';
      var sp = document.createElement('span');
      g.appendChild(sp);
      grid.appendChild(g);
      return g;
    });

    var B = [];
    var set = 0;
    var act = -1;
    var shown = 0;
    var tw = 0;

    function niceMax(m) {
      if (m <= 3) return 3;
      var p = Math.pow(10, Math.floor(Math.log10(m / 3)));
      var opts = [1, 2, 2.5, 5, 10];
      for (var i = 0; i < opts.length; i++) {
        if (opts[i] * p * 3 >= m) return opts[i] * p * 3;
      }
      return Math.ceil(m / 3) * 3;
    }

    function formatVal(v, d) {
      var unit = (d && d.unit) || '';
      var dec = (d && d.decimals) || 0;
      var num = dec > 0 ? Number(v).toFixed(dec) : Math.round(v).toLocaleString();
      return num + unit;
    }

    function roll(to, d) {
      cancelAnimationFrame(tw);
      var from = shown;
      var t0 = performance.now();
      var dur = rm ? 1 : 380;
      (function f(n) {
        if (!root.isConnected) return;
        var k = Math.min(1, (n - t0) / dur);
        var e = 1 - Math.pow(1 - k, 3);
        shown = from + (to - from) * e;
        big.textContent = formatVal(shown, d);
        if (k < 1) tw = requestAnimationFrame(f);
      })(t0);
    }

    function updateHeader() {
      var d = datasets[set];
      if (act >= 0 && d.items[act]) {
        var it = d.items[act];
        lab.textContent = it.fullLabel;
        roll(it.value, d);
        dl.textContent = it.hint || '';
      } else {
        var sum = d.items.reduce(function (a, b) { return a + b.value; }, 0);
        var agg = (d.aggregateMode === 'avg' && d.items.length) ? (sum / d.items.length) : sum;
        lab.textContent = d.title;
        roll(agg, d);
        dl.textContent = d.subtitle || '';
      }
    }

    function ensureBars(n) {
      while (B.length < n) {
        var b = document.createElement('button');
        b.type = 'button';
        b.className = 'u095-b';
        b.appendChild(document.createElement('i'));
        b.appendChild(document.createElement('em'));
        bars.appendChild(b);
        B.push(b);
      }
      while (B.length > n) {
        var rem = B.pop();
        rem.remove();
      }
    }

    function draw(k, first) {
      set = k;
      act = -1;
      var d = datasets[k];
      var n = d.items.length;
      ensureBars(n);
      var maxVal = d.maxOverride || niceMax(Math.max.apply(null, d.items.map(function (x) { return x.value; }).concat([1])));
      var mean = n ? (d.items.reduce(function (a, x) { return a + x.value; }, 0) / n) : 0;

      segBtns.forEach(function (s, j) { s.setAttribute('aria-pressed', String(j === k)); });

      B.forEach(function (b, j) {
        var item = d.items[j];
        var isPin = selectedKey && item.key === selectedKey;
        b.classList.toggle('pin', Boolean(isPin));
        b.classList.remove('on');
        b.style.setProperty('--d', j);
        b.style.setProperty('--bar-c', item.color || d.color || 'var(--ux-accent)');
        b.querySelector('em').textContent = item.shortLabel;
        b.setAttribute('aria-label', item.fullLabel + ': ' + item.value);
        b.setAttribute('title', item.fullLabel + ': ' + item.value);
        b.style.setProperty('--h', first ? 0 : (item.value / maxVal).toFixed(3));
        b.tabIndex = j === 0 ? 0 : -1;
      });

      if (first) {
        requestAnimationFrame(function () {
          requestAnimationFrame(function () {
            B.forEach(function (b, j) {
              if (d.items[j]) b.style.setProperty('--h', (d.items[j].value / maxVal).toFixed(3));
            });
          });
        });
      }

      G.forEach(function (g, j) {
        g.firstChild.textContent = formatVal(maxVal * j / 3, { unit: d.unit, decimals: 0 });
        g.firstChild.style.opacity = Math.abs(j / 3 - mean / maxVal) < 0.08 ? '0' : '1';
      });
      avg.style.setProperty('--a', (mean / maxVal).toFixed(3));
      avgSpan.textContent = 'Avg ' + (d.decimals ? mean.toFixed(1) : mean.toFixed(1)) + (d.unit || '');
      root.classList.remove('has');
      updateHeader();
    }

    function show(j) {
      act = j;
      var d = datasets[set];
      B.forEach(function (b, k) { b.classList.toggle('on', k === j); });
      root.classList.toggle('has', j >= 0);
      if (j >= 0 && d.items[j]) {
        var item = d.items[j];
        var b = B[j];
        tipSpan.textContent = item.shortLabel + ': ' + formatVal(item.value, d);
        var cw = ch.clientWidth;
        var tw2 = tip.offsetWidth || 90;
        var cx = b.offsetLeft + b.offsetWidth / 2;
        var hh = parseFloat(b.style.getPropertyValue('--h') || '0') * (ch.clientHeight - 34);
        tip.style.setProperty('--tx', Math.max(0, Math.min(cw - tw2, cx - tw2 / 2)).toFixed(1) + 'px');
        tip.style.setProperty('--ty', Math.max(0, ch.clientHeight - 34 - hh - 34).toFixed(1) + 'px');
      }
      updateHeader();
    }

    function idxAt(x) {
      var best = 0;
      for (var j = 0; j < B.length; j++) {
        var r = B[j].getBoundingClientRect();
        if (x >= r.left) best = j;
      }
      return best;
    }

    bars.addEventListener('pointermove', function (e) { show(idxAt(e.clientX)); });
    bars.addEventListener('pointerleave', function () { show(-1); });
    bars.addEventListener('click', function (e) {
      var b = e.target.closest('.u095-b');
      if (!b) return;
      var j = B.indexOf(b);
      var item = datasets[set].items[j];
      if (item && typeof onBarClick === 'function') {
        onBarClick(item);
      }
    });
    bars.addEventListener('keydown', function (e) {
      var j = B.indexOf(document.activeElement);
      var to = e.key === 'ArrowRight' ? j + 1 : e.key === 'ArrowLeft' ? j - 1 : e.key === 'Home' ? 0 : e.key === 'End' ? B.length - 1 : null;
      if (to === null) return;
      e.preventDefault();
      to = Math.max(0, Math.min(B.length - 1, to));
      B.forEach(function (b, k) { b.tabIndex = k === to ? 0 : -1; });
      B[to].focus();
      show(to);
    });
    bars.addEventListener('focusin', function (e) {
      var j = B.indexOf(e.target);
      if (j >= 0) show(j);
    });
    bars.addEventListener('focusout', function (e) {
      if (!bars.contains(e.relatedTarget)) show(-1);
    });

    segBtns.forEach(function (btn, k) {
      btn.addEventListener('click', function () {
        if (k !== set) draw(k, false);
      });
    });

    draw(0, !rm);
  }

  global.LucianBarChart = {
    mount: mount
  };
})(window);
