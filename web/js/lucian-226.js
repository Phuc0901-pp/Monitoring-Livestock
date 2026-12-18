/* Lucian UX/UI Prompt #226 · MIT License (c) 2026 Seokwoooo · https://lucianlabs.dev/uxui-prompt/#226 */
/* Strict CSP external script: fluid responsive grid beams + spotlight pointer tracking */
(function (global) {
  'use strict';

  function initGridBeamHero(root) {
    if (!root || root.dataset.u226Init === '1') return;
    root.dataset.u226Init = '1';

    var cv = root.querySelector('.u226-cv');
    if (!cv) return;
    var cx = cv.getContext('2d');
    if (!cx) return;

    var rm = global.matchMedia && global.matchMedia('(prefers-reduced-motion: reduce)').matches;
    var W = Math.max(320, root.clientWidth || 640);
    var H = Math.max(320, root.clientHeight || 640);
    var C = 36;
    var dpr = Math.min(2, global.devicePixelRatio || 1);
    var B = [];
    var acc = 0;
    var raf = 0;
    var last = 0;
    var vis = true;

    // TANBAO AgTech palette: AgTech emerald, telemetry cyan, TANBAO crimson
    var COL = ['16,185,129', '56,189,248', '227,30,36'];

    function resize() {
      W = Math.max(320, root.clientWidth || 640);
      H = Math.max(320, root.clientHeight || 640);
      dpr = Math.min(2, global.devicePixelRatio || 1);
      cv.width = Math.round(W * dpr);
      cv.height = Math.round(H * dpr);
      cx.setTransform(dpr, 0, 0, dpr, 0, 0);
    }

    function spawn() {
      var v = Math.random() < 0.5;
      var maxLines = Math.max(2, Math.floor((v ? W : H) / C) - 1);
      var line = (1 + Math.floor(Math.random() * maxLines)) * C - 1;
      var dir = Math.random() < 0.5 ? 1 : -1;
      B.push({
        v: v,
        l: line,
        p: dir > 0 ? -70 : (v ? H : W) + 70,
        d: dir,
        sp: 110 + Math.random() * 95,
        len: 56 + Math.random() * 52,
        c: COL[Math.floor(Math.random() * COL.length)]
      });
    }

    function draw() {
      cx.clearRect(0, 0, W, H);
      for (var i = 0; i < B.length; i++) {
        var b = B[i];
        var x0 = b.v ? b.l : b.p - b.d * b.len;
        var y0 = b.v ? b.p - b.d * b.len : b.l;
        var x1 = b.v ? b.l : b.p;
        var y1 = b.v ? b.p : b.l;
        var g = cx.createLinearGradient(x0, y0, x1, y1);
        g.addColorStop(0, 'rgba(' + b.c + ',0)');
        g.addColorStop(1, 'rgba(' + b.c + ',0.95)');
        cx.strokeStyle = g;
        cx.lineWidth = 1.6;
        cx.beginPath();
        cx.moveTo(x0 + 0.5, y0 + 0.5);
        cx.lineTo(x1 + 0.5, y1 + 0.5);
        cx.stroke();

        cx.fillStyle = 'rgba(' + b.c + ',1)';
        cx.shadowColor = 'rgba(' + b.c + ',0.9)';
        cx.shadowBlur = 8;
        cx.beginPath();
        cx.arc(x1 + 0.5, y1 + 0.5, 2, 0, Math.PI * 2);
        cx.fill();
        cx.shadowBlur = 0;
      }
    }

    function frame(now) {
      raf = 0;
      if (!root.isConnected || !vis) return;
      var dt = Math.min(0.05, Math.max(0, (now - last) / 1000));
      last = now;
      acc += dt;
      if (acc > 0.36 && B.length < 11) {
        acc = 0;
        spawn();
      }
      for (var i = 0; i < B.length; i++) {
        B[i].p += B[i].d * B[i].sp * dt;
      }
      B = B.filter(function (b) {
        var lim = (b.v ? H : W) + 80;
        return b.d > 0 ? b.p < lim : b.p > -80;
      });
      draw();
      raf = global.requestAnimationFrame(frame);
    }

    function run() {
      if (!raf && vis && !rm) {
        last = performance.now();
        raf = global.requestAnimationFrame(frame);
      }
    }

    resize();
    if ('ResizeObserver' in global) {
      new global.ResizeObserver(resize).observe(root);
    } else {
      global.addEventListener('resize', resize);
    }

    if ('IntersectionObserver' in global) {
      new global.IntersectionObserver(function (es) {
        vis = !!(es[0] && es[0].isIntersecting);
        run();
      }).observe(root);
    }

    root.addEventListener('pointermove', function (e) {
      var r = root.getBoundingClientRect();
      root.style.setProperty('--mx', (e.clientX - r.left).toFixed(0) + 'px');
      root.style.setProperty('--my', (e.clientY - r.top).toFixed(0) + 'px');
    });

    root.addEventListener('pointerleave', function () {
      root.style.setProperty('--mx', '-240px');
      root.style.setProperty('--my', '-240px');
    });

    for (var i = 0; i < 5; i++) {
      spawn();
      B[i].p = (B[i].v ? H : W) * (0.16 + i * 0.16);
    }
    draw();
    run();
  }

  document.addEventListener('DOMContentLoaded', function () {
    document.querySelectorAll('.u226').forEach(initGridBeamHero);
  });
})(window);
