/* Lucian UX/UI Prompt #027 · MIT License (c) 2026 Seokwoooo · https://lucianlabs.dev/uxui-prompt/#027 */
(function (global) {
  'use strict';

  var root, input, xBtn, list;
  var items = [];
  var shown = [];
  var act = -1;
  var onPickCb = null;
  var uid = 'u027-' + Math.random().toString(36).slice(2, 7);

  function esc(s) {
    return String(s || '').replace(/[&<>"]/g, function (c) {
      return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c];
    });
  }

  function setItems(nextItems) {
    items = Array.isArray(nextItems) ? nextItems : [];
    if (root && root.classList.contains('is-open')) render();
  }

  function render() {
    if (!input || !list) return;
    var q = input.value.trim();
    var ql = q.toLowerCase();
    root.classList.toggle('has-query', q.length > 0);
    shown = items.filter(function (d) {
      if (!ql) return true;
      return String(d.vid).toLowerCase().indexOf(ql) >= 0 ||
        String(d.eid || '').toLowerCase().indexOf(ql) >= 0 ||
        String(d.tagId || '').toLowerCase().indexOf(ql) >= 0 ||
        String(d.farmName || '').toLowerCase().indexOf(ql) >= 0;
    }).slice(0, 6);
    act = shown.length ? 0 : -1;

    if (!shown.length) {
      list.innerHTML = '<li class="u027-empty">No matching VID / EID / Tag for “' + esc(q) + '”</li>';
      input.removeAttribute('aria-activedescendant');
      return;
    }

    list.innerHTML = shown.map(function (d, i) {
      var label = 'VID ' + d.vid + (d.tagId ? (' · ' + d.tagId) : '');
      var safeLabel = esc(label);
      if (q) {
        var re = new RegExp('(' + q.replace(/[.*+?^${}()|[\]\\]/g, '\\$&') + ')', 'ig');
        safeLabel = safeLabel.replace(re, '<mark>$1</mark>');
      }
      var badge = d.badge || 'ID';
      return '<li class="u027-opt" role="option" id="' + uid + '-' + i + '" aria-selected="' + String(i === act) + '">' +
        '<i aria-hidden="true">' + esc(badge) + '</i>' +
        '<span><b>' + safeLabel + '</b><small>' + esc(d.meta || d.farmName) + '</small></span>' +
      '</li>';
    }).join('');
    mark();
  }

  function mark() {
    Array.prototype.forEach.call(list.children, function (li, i) {
      if (li.setAttribute) li.setAttribute('aria-selected', String(i === act));
    });
    if (act >= 0) input.setAttribute('aria-activedescendant', uid + '-' + act);
    else input.removeAttribute('aria-activedescendant');
  }

  function open() {
    if (!root) return;
    root.classList.add('is-open');
    input.setAttribute('aria-expanded', 'true');
    render();
  }

  function close() {
    if (!root) return;
    root.classList.remove('is-open');
    input.setAttribute('aria-expanded', 'false');
  }

  function pickIndex(idx) {
    if (idx < 0 || idx >= shown.length) return;
    var chosen = shown[idx];
    close();
    if (typeof onPickCb === 'function') onPickCb(chosen);
  }

  function init(onPick) {
    onPickCb = onPick;
    root = document.getElementById('globalSearchBox');
    if (!root) return;
    input = root.querySelector('.u027-in');
    xBtn = root.querySelector('.u027-x');
    list = root.querySelector('.u027-list');
    var go = root.querySelector('.u027-go');
    list.id = uid;
    input.setAttribute('aria-controls', uid);

    if (go) go.addEventListener('click', function () { input.focus(); open(); });
    if (xBtn) xBtn.addEventListener('click', function () { input.value = ''; render(); input.focus(); });

    input.addEventListener('focus', open);
    input.addEventListener('input', open);
    input.addEventListener('keydown', function (e) {
      if (e.key === 'Escape') { e.preventDefault(); close(); input.blur(); }
      if (e.key === 'ArrowDown' && shown.length) { e.preventDefault(); act = (act + 1) % shown.length; mark(); }
      if (e.key === 'ArrowUp' && shown.length) { e.preventDefault(); act = (act - 1 + shown.length) % shown.length; mark(); }
      if (e.key === 'Enter' && !e.isComposing) {
        e.preventDefault();
        if (act >= 0 && shown[act]) pickIndex(act);
        else if (input.value.trim() && typeof onPickCb === 'function') {
          close();
          onPickCb({ vid: input.value.trim() });
        }
      }
    });

    list.addEventListener('click', function (e) {
      var li = e.target.closest('.u027-opt');
      if (!li) return;
      var i = Array.prototype.indexOf.call(list.children, li);
      pickIndex(i);
    });

    root.querySelectorAll('.u027-recent button').forEach(function (b) {
      b.addEventListener('click', function () {
        input.value = b.getAttribute('data-q') || b.textContent;
        open();
        input.focus();
      });
    });

    document.addEventListener('click', function (e) {
      if (root && !root.contains(e.target)) close();
    });
  }

  global.LucianSearch = {
    init: init,
    setItems: setItems
  };
})(window);
