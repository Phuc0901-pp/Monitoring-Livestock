/* Lucian UX/UI Prompt #072 · MIT License (c) 2026 Seokwoooo · https://lucianlabs.dev/uxui-prompt/#072 */
/* Ported for Strict CSP Plain HTML to render Correlated Alerts (P0-P3) with collapsing acknowledge animation and expandable technical details. */
(function (global) {
  'use strict';

  var SEV_ICONS = {
    P0: '<svg viewBox="0 0 16 16"><path d="M8 3.5v5.2M8 11.5h.01"/><circle cx="8" cy="8" r="6.5"/></svg>',
    P1: '<svg viewBox="0 0 16 16"><path d="M8 2.5l6 10.5H2zM8 6.8v2.7M8 11.2h.01"/></svg>',
    P2: '<svg viewBox="0 0 16 16"><path d="M8 7.5v4M8 4.8h.01"/><circle cx="8" cy="8" r="6.5"/></svg>',
    P3: '<svg viewBox="0 0 16 16"><path d="M4 8.4l2.6 2.6L12 5.5"/></svg>'
  };

  function sevClass(sev) {
    if (sev === 'P0') return 'sev-p0';
    if (sev === 'P1') return 'sev-p1';
    if (sev === 'P2') return 'sev-p2';
    return 'sev-p3';
  }

  function pillClass(sev) {
    if (sev === 'P0') return 'pill-danger';
    if (sev === 'P1') return 'pill-warn';
    if (sev === 'P2') return 'pill-info';
    return 'pill-ok';
  }

  function render(container, alerts, handlers) {
    if (!container) return;
    var esc = global.AppI18n.escapeHtml;
    var t = global.AppI18n.t;

    var listEl = container.querySelector('.u072-list');
    var countEl = container.querySelector('.u072-n');
    var calmEl = container.querySelector('.u072-calm');
    if (!listEl) return;

    var activeAlerts = (alerts || []).filter(function (a) { return !a.acknowledged; });
    container.classList.toggle('is-clear', activeAlerts.length === 0);
    if (calmEl) calmEl.setAttribute('aria-hidden', String(activeAlerts.length > 0));
    if (countEl) {
      countEl.textContent = String(activeAlerts.length);
    }

    if (activeAlerts.length === 0) {
      listEl.innerHTML = '';
      return;
    }

    listEl.innerHTML = activeAlerts.map(function (a) {
      var sev = a.severity || 'P2';
      var icon = SEV_ICONS[sev] || SEV_ICONS.P2;
      var suppressed = a.suppressed_count ? '<span class="pill pill-neutral">' + esc(t('suppressedLabel')) + ' ' + esc(a.suppressed_count) + '</span>' : '';
      var detailText = [
        'ID: ' + (a.id || '—'),
        'Farm: ' + (a.farm_name || a.farm_id || '—'),
        'Category: ' + (a.category || '—'),
        'Entity: ' + (a.entity_id || '—') + (a.animal_vid ? ' (VID ' + a.animal_vid + ')' : ''),
        'Time: ' + (a.created_at || '—')
      ].join('\n');

      return (
        '<li class="u072-it" data-alert-id="' + esc(a.id) + '">' +
          '<div>' +
            '<div class="u072-a ' + sevClass(sev) + '" role="' + (sev === 'P0' ? 'alert' : 'status') + '">' +
              '<span class="u072-ic" aria-hidden="true">' + icon + '</span>' +
              '<div class="u072-tx">' +
                '<div class="u072-meta">' +
                  '<span class="pill ' + pillClass(sev) + '">' + icon + '<span>' + esc(sev) + '</span></span>' +
                  '<span class="pill pill-neutral">' + esc(a.farm_name || a.farm_id) + '</span>' +
                  suppressed +
                '</div>' +
                '<b>' + esc(a.title) + '</b>' +
                '<p>' + esc(a.description) + '</p>' +
                '<div class="u072-actions">' +
                  '<button class="u072-more" type="button" aria-expanded="false">' +
                    '<span>' + esc(t('detailsBtn')) + '</span>' +
                    '<svg viewBox="0 0 12 12" aria-hidden="true"><path d="M3 4.5l3 3 3-3"/></svg>' +
                  '</button>' +
                  '<button class="u072-ack-btn" type="button" data-ack-id="' + esc(a.id) + '">' +
                    '<svg viewBox="0 0 16 16" aria-hidden="true"><path d="M3.5 8.5l3 3L12.5 5"/></svg>' +
                    '<span>' + esc(t('ackBtn')) + '</span>' +
                  '</button>' +
                '</div>' +
                '<div class="u072-log"><div><code>' + esc(detailText) + '</code></div></div>' +
              '</div>' +
            '</div>' +
          '</div>' +
        '</li>'
      );
    }).join('');

    listEl.querySelectorAll('.u072-more').forEach(function (btn) {
      btn.addEventListener('click', function () {
        var on = btn.getAttribute('aria-expanded') !== 'true';
        btn.setAttribute('aria-expanded', String(on));
        btn.querySelector('span').textContent = on ? t('hideDetailsBtn') : t('detailsBtn');
        var log = btn.closest('.u072-tx').querySelector('.u072-log');
        if (log) log.classList.toggle('on', on);
      });
    });

    listEl.querySelectorAll('[data-ack-id]').forEach(function (btn) {
      btn.addEventListener('click', function () {
        var alertId = btn.getAttribute('data-ack-id');
        var item = btn.closest('.u072-it');
        btn.disabled = true;
        if (handlers && typeof handlers.onAck === 'function') {
          handlers.onAck(alertId, function (ok) {
            if (ok && item) {
              item.classList.add('gone');
              item.inert = true;
              setTimeout(function () {
                var remaining = listEl.querySelectorAll('.u072-it:not(.gone)').length;
                if (countEl) countEl.textContent = String(remaining);
                if (remaining === 0) {
                  container.classList.add('is-clear');
                  if (calmEl) calmEl.setAttribute('aria-hidden', 'false');
                }
              }, 460);
            } else {
              btn.disabled = false;
            }
          });
        }
      });
    });
  }

  global.LucianInlineAlerts = {
    render: render
  };
})(window);
