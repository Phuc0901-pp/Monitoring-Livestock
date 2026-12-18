/* TBSG Monitoring Livestock - IoT Devices & System Audit Views */
(function (global) {
  'use strict';
  var C = global.AppCtx;
  var i18n = C.i18n, esc = C.esc, t = C.t, tEnum = C.tEnum, state = C.state;
  var PAGE_SIZE = C.PAGE_SIZE, MATRIX_PAGE_SIZE = C.MATRIX_PAGE_SIZE, ROLE_USERS = C.ROLE_USERS;
  var extractArray = C.extractArray, apiFetch = C.apiFetch, makePill = C.makePill, vidButton = C.vidButton;
  var bindAnimalProfileLinks = C.bindAnimalProfileLinks, tagStatePill = C.tagStatePill, ticketStatusPill = C.ticketStatusPill;
  var paginateClientList = C.paginateClientList, buildQueryString = C.buildQueryString, renderPaginationBar = C.renderPaginationBar;
  var bindPaginationBar = C.bindPaginationBar, syncUrlState = C.syncUrlState, refreshGlobalSearchIndex = C.refreshGlobalSearchIndex;
  /* ---------- View 6: My Devices ---------- */

  async function loadDevices() {
    var devQs = buildQueryString({
      farm_id: state.selectedFarmId,
      state: state.deviceTagStateFilter,
      page: state.pages.tags,
      page_size: PAGE_SIZE
    });
    var ticketQs = buildQueryString({
      farm_id: state.selectedFarmId,
      page: state.pages.tickets,
      page_size: PAGE_SIZE
    });

    var results = await Promise.all([
      apiFetch('/api/v1/devices' + devQs),
      apiFetch('/api/v1/devices/tickets' + ticketQs)
    ]);
    var combined = results[0];
    state.gateways = extractArray(combined, 'gateways');
    state.tags = extractArray(combined, 'active_tags');
    state.meta.tags = (combined && combined.tags_meta) || null;
    state.readers = extractArray(combined, 'readers');
    state.tickets = extractArray(results[1], 'tickets');
    state.meta.tickets = (results[1] && results[1].meta) || null;

    var devDonut = document.getElementById('devicesDonutHost');
    if (devDonut && global.LucianDonut && combined && combined.summary) {
      var sm = combined.summary;
      global.LucianDonut.mount(devDonut, {
        eyebrow: state.selectedFarmName || 'Device Inventory',
        title: 'Active Tag State Distribution',
        totalLabel: 'Tags',
        subLabel: state.deviceTagStateFilter ? ('Filter: ' + state.deviceTagStateFilter) : 'Click slice/legend to filter',
        activeKey: state.deviceTagStateFilter,
        onSelect: function (slice) {
          var nextKey = slice.key || '';
          state.deviceTagStateFilter = state.deviceTagStateFilter === nextKey ? '' : nextKey;
          state.pages.tags = 1;
          var sel = document.getElementById('deviceTagStateFilter');
          if (sel) sel.value = state.deviceTagStateFilter;
          syncUrlState(true);
          loadDevices().then(function () {
            var tagsWrap = document.getElementById('tagsTableWrap');
            if (tagsWrap && typeof tagsWrap.scrollIntoView === 'function') {
              tagsWrap.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
            }
          });
        },
        slices: [
          { key: 'OK', label: 'OK', value: sm.tags_ok || 0, color: '#0c7a58' },
          { key: 'Offline', label: 'Offline', value: sm.tags_offline || 0, color: '#d97706' },
          { key: 'Active Tag is off animal', label: 'Off animal', value: sm.tags_off_animal || 0, color: '#bd1e38' },
          { key: 'Not paired,Returned under warranty', label: 'Not paired / Warranty', value: (sm.tags_not_paired || 0) + (sm.tags_warranty || 0), color: '#6366f1' }
        ]
      });
    }

    renderGateways();
    renderTagsTable();
    renderReaders();
    renderTicketsTable();
    refreshGlobalSearchIndex();
  }

  function renderGateways() {
    var grid = document.getElementById('gatewayGrid');
    var pgWrap = document.getElementById('gatewayPagination');
    if (!grid) return;

    var q = (state.gatewayQuery || '').trim().toLowerCase();
    var stFilter = state.gatewayStatus || '';
    var filtered = (state.gateways || []).filter(function (g) {
      if (q) {
        var hay = [g.name, g.farm_name, g.farm_id, g.mac, g.serial_number].join(' ').toLowerCase();
        if (hay.indexOf(q) === -1) return false;
      }
      if (stFilter === 'online' && !g.online) return false;
      if (stFilter === 'offline' && g.online) return false;
      return true;
    });

    if (!filtered.length) {
      grid.innerHTML = '<div class="empty-state">' + esc(t('noData')) + '</div>';
      if (pgWrap) pgWrap.innerHTML = '';
      return;
    }

    var paged = paginateClientList(filtered, state.pages.gateways, MATRIX_PAGE_SIZE);
    state.pages.gateways = paged.meta.page;

    grid.innerHTML = paged.items.map(function (g) {
      var status = g.online ? makePill('ok', 'ok', t('gatewayOnline')) : makePill('danger', 'danger', t('gatewayOffline'));
      return '<article class="gateway-card">' +
        '<div class="farm-tile-top">' +
          '<div class="device-card-head">' +
            '<img class="device-thumb" src="/img/gateway.png" alt="Farm Network Gateway">' +
            '<div><strong>' + esc(g.name || g.id) + '</strong><div class="card-sub">' + esc(g.farm_name || g.farm_id) + '</div></div>' +
          '</div>' + status +
        '</div>' +
        '<div class="mono card-sub">MAC: ' + esc(g.mac) + ' · FW ' + esc(g.firmware_version) + '</div>' +
        '<div class="farm-stats">' +
          '<div class="farm-stat-item"><span>Supply V</span><strong>' + esc(i18n.formatNumber(g.supply_voltage_v, 1)) + 'V</strong></div>' +
          '<div class="farm-stat-item"><span>Battery V</span><strong>' + esc(i18n.formatNumber(g.battery_voltage_v, 1)) + 'V</strong></div>' +
          '<div class="farm-stat-item"><span>Uptime 30d</span><strong>' + esc(i18n.formatNumber(g.uptime_pct_30d, 1)) + '%</strong></div>' +
          '<div class="farm-stat-item"><span>Tags</span><strong>' + esc(g.connected_tags) + '</strong></div>' +
        '</div>' +
        '<div><button type="button" class="btn btn-sm" data-ticket-device="' + esc(g.id) + '" data-ticket-kind="GATEWAY" data-ticket-farm="' + esc(g.farm_id) + '">' + esc(t('createTicketBtn')) + '</button></div>' +
      '</article>';
    }).join('');
    bindQuickTicketButtons(grid);

    if (pgWrap) {
      pgWrap.innerHTML = renderPaginationBar(paged.meta, 'gateways');
      bindPaginationBar(pgWrap, function (nextPage) {
        state.pages.gateways = nextPage;
        renderGateways();
      });
    }
  }

  function renderTagsTable() {
    var wrap = document.getElementById('tagsTableWrap');
    if (!wrap) return;
    var rows = state.tags;
    if (!rows.length) {
      wrap.innerHTML = '<div class="empty-state">' + esc(t('noData')) + '</div>';
      return;
    }
    wrap.innerHTML =
      '<div class="table-wrap"><table class="data-table">' +
        '<thead><tr>' +
          '<th>' + esc(t('colTagId')) + '</th>' +
          '<th>' + esc(t('colAnimalVid')) + '</th>' +
          '<th>' + esc(t('colTagState')) + '</th>' +
          '<th>' + esc(t('colBattery')) + '</th>' +
          '<th>' + esc(t('colRssi')) + '</th>' +
          '<th>' + esc(t('colTemp')) + '</th>' +
          '<th>' + esc(t('colLastSeen')) + '</th>' +
          '<th></th>' +
        '</tr></thead><tbody>' +
        rows.map(function (tag) {
          var tagImg = tag.type === 'Ear Tag' ? 'active-tag-ear.png' : 'active-tag-collar.png';
          var tagIdHtml = tag.animal_vid
            ? '<button type="button" class="vid-link-btn mono" data-animal-vid="' + esc(tag.id) + '" title="360° Cow & Collar Profile">' + esc(tag.id) + '</button>'
            : '<strong class="mono">' + esc(tag.id) + '</strong>';
          return '<tr>' +
            '<td data-label="' + esc(t('colTagId')) + '">' +
              '<div class="tag-id-cell">' +
                '<img class="device-thumb-sm" src="/img/' + tagImg + '" alt="' + esc(tag.type || 'Active Tag') + '">' +
                '<div>' + tagIdHtml + '<br><span class="card-sub">' + esc(tag.farm_name || tag.farm_id) + (tag.type ? ' · ' + esc(tag.type) : '') + '</span></div>' +
              '</div>' +
            '</td>' +
            '<td data-label="' + esc(t('colAnimalVid')) + '">' + (tag.animal_vid ? vidButton(tag.animal_vid) : '—') + '</td>' +
            '<td data-label="' + esc(t('colTagState')) + '">' + tagStatePill(tag.state) + '</td>' +
            '<td data-label="' + esc(t('colBattery')) + '"><span class="mono">' + esc(i18n.formatNumber(tag.battery_pct, 0)) + '%</span></td>' +
            '<td data-label="' + esc(t('colRssi')) + '"><span class="mono">' + esc(i18n.formatNumber(tag.rssi_dbm, 0)) + '</span></td>' +
            '<td data-label="' + esc(t('colTemp')) + '"><span class="mono">' + esc(i18n.formatNumber(tag.temperature_c, 1)) + '°C</span></td>' +
            '<td data-label="' + esc(t('colLastSeen')) + '"><span class="mono">' + esc(i18n.formatDateTime(tag.last_seen_at)) + '</span></td>' +
            '<td><button type="button" class="btn btn-sm" data-ticket-device="' + esc(tag.id) + '" data-ticket-kind="ACTIVE_TAG" data-ticket-farm="' + esc(tag.farm_id) + '">' + esc(t('createTicketBtn')) + '</button></td>' +
          '</tr>';
        }).join('') +
      '</tbody></table></div>' +
      renderPaginationBar(state.meta.tags, 'tags');
    bindQuickTicketButtons(wrap);
    bindAnimalProfileLinks(wrap);
    bindPaginationBar(wrap, function (nextPage) {
      state.pages.tags = nextPage;
      syncUrlState(true);
      loadDevices();
    });
  }

  function renderReaders() {
    var grid = document.getElementById('readersGrid');
    var pgWrap = document.getElementById('readersPagination');
    if (!grid) return;
    if (!state.readers.length) {
      grid.innerHTML = '<div class="empty-state">' + esc(t('noReadersForFarm')) + '</div>';
      if (pgWrap) pgWrap.innerHTML = '';
      return;
    }

    var paged = paginateClientList(state.readers, state.pages.readers, MATRIX_PAGE_SIZE);
    state.pages.readers = paged.meta.page;

    grid.innerHTML = paged.items.map(function (r) {
      var pill = r.sync_stale ? makePill('warn', 'clock', 'Sync Stale') : makePill('ok', 'ok', 'Synced');
      var catPill = r.device_category ? makePill('info', 'info', r.device_category) : '';
      return '<article class="gateway-card">' +
        '<div class="farm-tile-top">' +
          '<div class="device-card-head">' +
            '<img class="device-thumb" src="/img/reader-stick.png" alt="Readers and Indicators">' +
            '<div><strong>' + esc(r.device_model) + ' (' + esc(r.serial_number) + ')</strong><div class="card-sub">' + esc(r.farm_name || r.farm_id) + '</div></div>' +
          '</div>' + pill +
        '</div>' +
        (catPill ? '<div class="filter-group">' + catPill + '</div>' : '') +
        '<div class="mono card-sub">FW ' + esc(r.firmware_version) + ' · User ' + esc(r.last_user) + '</div>' +
        '<div class="card-sub">' + esc(t('colLastSeen')) + ': <span class="mono">' + esc(i18n.formatDateTime(r.last_seen_at)) + '</span></div>' +
      '</article>';
    }).join('');

    if (pgWrap) {
      pgWrap.innerHTML = renderPaginationBar(paged.meta, 'readers');
      bindPaginationBar(pgWrap, function (nextPage) {
        state.pages.readers = nextPage;
        renderReaders();
      });
    }
  }

  function renderTicketsTable() {
    var wrap = document.getElementById('ticketsTableWrap');
    if (!wrap) return;
    if (!state.tickets.length) {
      wrap.innerHTML = '<div class="empty-state">' + esc(t('noData')) + '</div>';
      return;
    }
    wrap.innerHTML =
      '<div class="table-wrap"><table class="data-table">' +
        '<thead><tr><th>ID</th><th>' + esc(t('filterFarm')) + '</th><th>' + esc(t('colDevice')) + '</th><th>' + esc(t('colIssue')) + '</th><th>' + esc(t('colAssigned')) + '</th><th>' + esc(t('colStatus')) + '</th></tr></thead><tbody>' +
        state.tickets.map(function (tk) {
          return '<tr>' +
            '<td data-label="ID"><span class="mono">' + esc(tk.id) + '</span></td>' +
            '<td data-label="' + esc(t('filterFarm')) + '">' + esc(tk.farm_name || tk.farm_id) + '</td>' +
            '<td data-label="' + esc(t('colDevice')) + '"><span class="mono">' + esc(tk.device_id) + '</span> (' + esc(tk.device_kind) + ')</td>' +
            '<td data-label="' + esc(t('colIssue')) + '">' + esc(tk.issue_type) + '<br><span class="card-sub">' + esc(tk.notes) + '</span></td>' +
            '<td data-label="' + esc(t('colAssigned')) + '">' + esc(tk.assigned_to) + '</td>' +
            '<td data-label="' + esc(t('colStatus')) + '">' + ticketStatusPill(tk.status) + '</td>' +
          '</tr>';
        }).join('') +
      '</tbody></table></div>' +
      renderPaginationBar(state.meta.tickets, 'tickets');
    bindPaginationBar(wrap, function (nextPage) {
      state.pages.tickets = nextPage;
      loadDevices();
    });
  }

  function bindQuickTicketButtons(container) {
    container.querySelectorAll('[data-ticket-device]').forEach(function (btn) {
      btn.addEventListener('click', function () {
        openTicketModal({
          deviceId: btn.getAttribute('data-ticket-device'),
          deviceKind: btn.getAttribute('data-ticket-kind'),
          farmId: btn.getAttribute('data-ticket-farm')
        });
      });
    });
  }

  function openTicketModal(prefill) {
    state.lastFocusedEl = document.activeElement;
    var modal = document.getElementById('ticketModal');
    if (!modal) return;
    var farmSel = document.getElementById('ticketFarmSelect');
    if (prefill && prefill.farmId && farmSel) farmSel.value = prefill.farmId;
    document.getElementById('ticketDeviceKind').value = (prefill && prefill.deviceKind) || 'ACTIVE_TAG';
    document.getElementById('ticketDeviceId').value = (prefill && prefill.deviceId) || '';
    document.getElementById('ticketIssueType').value = (prefill && prefill.deviceKind === 'GATEWAY') ? 'GATEWAY_DOWN' : 'OFF_ANIMAL';
    document.getElementById('ticketAssignedTo').value = 'tech-field-01';
    document.getElementById('ticketNotes').value = '';
    modal.hidden = false;
    document.getElementById('ticketDeviceId').focus();
  }

  async function submitTicketForm(e) {
    e.preventDefault();
    var payload = {
      farm_id: document.getElementById('ticketFarmSelect').value,
      device_id: document.getElementById('ticketDeviceId').value.trim(),
      device_kind: document.getElementById('ticketDeviceKind').value,
      issue_type: document.getElementById('ticketIssueType').value,
      assigned_to: document.getElementById('ticketAssignedTo').value.trim(),
      notes: document.getElementById('ticketNotes').value.trim()
    };
    try {
      await apiFetch('/api/v1/devices/tickets', { method: 'POST', body: payload });
      C.closeModal('ticketModal');
      if (global.LucianToast) global.LucianToast.push({ kind: 'ok', title: t('ticketCreatedTitle'), detail: payload.device_id });
      await loadDevices();
    } catch (_err) {
      // RFC 9457 handled
    }
  }

  /* ---------- View 7: Compliance & Ops ---------- */

  async function loadCompliance() {
    renderComplianceRateLimit();
    var qs = buildQueryString({ farm_id: state.selectedFarmId, page: state.pages.auditLogs, page_size: PAGE_SIZE });
    var results = await Promise.all([
      apiFetch('/api/v1/audit-logs' + qs),
      apiFetch('/api/v1/metrics', { silentError: true }).catch(function () { return null; })
    ]);
    state.auditLogs = extractArray(results[0], 'items');
    state.meta.auditLogs = (results[0] && results[0].meta) || null;
    if (results[1]) state.metrics = results[1];
    renderComplianceRateLimit();
    renderAuditLogsTable();
  }

  function renderComplianceRateLimit() {
    var limitEl = document.getElementById('rlLimitVal');
    var remEl = document.getElementById('rlRemainingVal');
    var metaEl = document.getElementById('rlMetaVal');
    if (limitEl) limitEl.textContent = state.rateLimit.limit;
    if (remEl) remEl.textContent = state.rateLimit.remaining;
    if (metaEl) metaEl.textContent = 'HTTP ' + state.rateLimit.lastStatus + ' · Reset ' + state.rateLimit.reset;
    var scopeEl = document.getElementById('rbacCurrentScope');
    if (scopeEl) {
      var info = ROLE_USERS[state.role];
      scopeEl.textContent = state.role + (info && info.farmScope ? (' → ' + info.farmScope) : ' → ALL');
    }
    var obsReqEl = document.getElementById('obsReqTotal');
    var obsErrEl = document.getElementById('obsErrTotal');
    var obsMetaEl = document.getElementById('obsMetaVal');
    if (state.metrics) {
      if (obsReqEl) obsReqEl.textContent = i18n.formatNumber(state.metrics.total_requests, 0);
      if (obsErrEl) obsErrEl.textContent = i18n.formatNumber(state.metrics.error_requests, 0);
      if (obsMetaEl) {
        obsMetaEl.textContent = 'DLQ: ' + state.metrics.dlq_rejected_total + ' · CB: ' + state.metrics.circuit_breaker_state + ' · ReqID: ' + (state.rateLimit.requestId || '—');
      }
    }
  }

  function renderAuditLogsTable() {
    var wrap = document.getElementById('auditTableWrap');
    if (!wrap) return;
    if (!state.auditLogs.length) {
      wrap.innerHTML = '<div class="empty-state">' + esc(t('noData')) + '</div>';
      return;
    }
    wrap.innerHTML =
      '<div class="table-wrap"><table class="data-table">' +
        '<thead><tr><th>' + esc(t('colTime')) + '</th><th>' + esc(t('colActor')) + '</th><th>' + esc(t('colAction')) + '</th><th>' + esc(t('colTarget')) + '</th><th>' + esc(t('colSnapshot')) + '</th></tr></thead><tbody>' +
        state.auditLogs.map(function (log) {
          return '<tr>' +
            '<td data-label="' + esc(t('colTime')) + '"><span class="mono">' + esc(i18n.formatDateTime(log.created_at)) + '</span></td>' +
            '<td data-label="' + esc(t('colActor')) + '"><strong>' + esc(log.actor_id) + '</strong><br><span class="card-sub">' + esc(log.actor_role) + '</span></td>' +
            '<td data-label="' + esc(t('colAction')) + '">' + makePill('info', 'info', log.action) + '</td>' +
            '<td data-label="' + esc(t('colTarget')) + '"><span class="mono">' + esc(log.target_id) + '</span><br><span class="card-sub">' + esc(log.farm_id) + '</span></td>' +
            '<td data-label="' + esc(t('colSnapshot')) + '"><pre class="snapshot-pre">PRE: ' + esc(log.pre_state_json || '—') + '\nPOST: ' + esc(log.post_state_json || '—') + '</pre></td>' +
          '</tr>';
        }).join('') +
      '</tbody></table></div>' +
      renderPaginationBar(state.meta.auditLogs, 'auditLogs');
    bindPaginationBar(wrap, function (nextPage) {
      state.pages.auditLogs = nextPage;
      syncUrlState(true);
      loadCompliance();
    });
  }

  C.loadDevices = loadDevices; C.renderGateways = renderGateways; C.openTicketModal = openTicketModal; C.submitTicketForm = submitTicketForm; C.loadCompliance = loadCompliance; C.renderComplianceRateLimit = renderComplianceRateLimit;
})(window);
