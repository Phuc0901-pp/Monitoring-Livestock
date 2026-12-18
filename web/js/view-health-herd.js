/* TBSG Monitoring Livestock - Activity, Health & Herd Views */
(function (global) {
  'use strict';
  var C = global.AppCtx;
  var i18n = C.i18n, esc = C.esc, t = C.t, tEnum = C.tEnum, state = C.state;
  var PAGE_SIZE = C.PAGE_SIZE, HEALTH_PAGE_SIZE = C.HEALTH_PAGE_SIZE;
  var extractArray = C.extractArray, apiFetch = C.apiFetch, makePill = C.makePill, vidButton = C.vidButton;
  var bindAnimalProfileLinks = C.bindAnimalProfileLinks, triagePill = C.triagePill, behaviorPill = C.behaviorPill;
  var buildQueryString = C.buildQueryString, renderPaginationBar = C.renderPaginationBar, bindPaginationBar = C.bindPaginationBar;
  var syncUrlState = C.syncUrlState, refreshGlobalSearchIndex = C.refreshGlobalSearchIndex;
  /* ---------- View 3: Activity ---------- */

  async function loadActivity() {
    var qs = buildQueryString({
      farm_id: state.selectedFarmId,
      q: state.activityQuery,
      page: state.pages.activity,
      page_size: PAGE_SIZE
    });

    var data = await apiFetch('/api/v1/activity' + qs);
    state.activityRows = extractArray(data, 'items');
    state.meta.activity = (data && data.meta) || null;
    state.activityGroups = Array.isArray(data.groups) ? data.groups : [];

    var chartHost = document.getElementById('activityGroupChartHost');
    if (chartHost && global.DatamarsCharts) {
      global.DatamarsCharts.renderActivityGroupChart(chartHost, state.activityGroups, {
        rumination: t('colRumination'),
        feeding: t('colFeeding'),
        resting: t('colResting'),
        standing: t('colStanding'),
        lying: t('colLying'),
        noData: t('noData')
      });
    }
    renderActivityTable();
  }

  function renderActivityTable() {
    var wrap = document.getElementById('activityTableWrap');
    if (!wrap) return;
    if (!state.activityRows.length) {
      wrap.innerHTML = '<div class="empty-state">' + esc(t('noData')) + '</div>';
      return;
    }

    wrap.innerHTML =
      '<div class="table-wrap"><table class="data-table">' +
        '<thead><tr>' +
          '<th>' + esc(t('colVidEid')) + '</th>' +
          '<th>' + esc(t('colFarmGroup')) + '</th>' +
          '<th>' + esc(t('colRumination')) + '</th>' +
          '<th>' + esc(t('colFeeding')) + '</th>' +
          '<th>' + esc(t('colStanding')) + '</th>' +
          '<th>' + esc(t('colLying')) + '</th>' +
          '<th>' + esc(t('colResting')) + '</th>' +
        '</tr></thead><tbody>' +
        state.activityRows.map(function (a) {
          var lowRum = a.daily_rumination_min < 300;
          return '<tr>' +
            '<td data-label="' + esc(t('colVidEid')) + '">' + vidButton(a.vid) + '<br><span class="mono card-sub">' + esc(a.eid) + '</span></td>' +
            '<td data-label="' + esc(t('colFarmGroup')) + '">' + esc(a.farm_name) + '<br><span class="card-sub">' + esc(a.group) + ' · L' + esc(a.lactation) + '</span></td>' +
            '<td data-label="' + esc(t('colRumination')) + '">' + (lowRum ? makePill('danger', 'warn', a.daily_rumination_min + 'm') : '<span class="mono">' + esc(a.daily_rumination_min) + 'm</span>') + '</td>' +
            '<td data-label="' + esc(t('colFeeding')) + '"><span class="mono">' + esc(a.daily_feeding_min) + 'm</span></td>' +
            '<td data-label="' + esc(t('colStanding')) + '"><span class="mono">' + esc(a.daily_standing_min) + 'm</span></td>' +
            '<td data-label="' + esc(t('colLying')) + '"><span class="mono">' + esc(a.daily_lying_min) + 'm</span></td>' +
            '<td data-label="' + esc(t('colResting')) + '"><span class="mono">' + esc(a.daily_resting_min) + 'm</span></td>' +
          '</tr>';
        }).join('') +
      '</tbody></table></div>' +
      renderPaginationBar(state.meta.activity, 'activity');
    bindAnimalProfileLinks(wrap);
    bindPaginationBar(wrap, function (nextPage) {
      state.pages.activity = nextPage;
      syncUrlState(true);
      loadActivity();
    });
  }

  /* ---------- View 4: Health & Injury ---------- */

  async function loadHealthAlerts() {
    var qs = buildQueryString({
      farm_id: state.selectedFarmId,
      suspected_injury: state.healthInjuryFilter === 'injury' ? 'true' : '',
      triage_state: state.healthTriageFilter,
      page: state.pages.health,
      page_size: HEALTH_PAGE_SIZE
    });

    var data = await apiFetch('/api/v1/health/alerts' + qs);
    state.healthAlerts = extractArray(data, 'items');
    state.meta.health = (data && data.meta) || null;
    renderHealthGrid();
    refreshGlobalSearchIndex();
  }

  function renderHealthGrid() {
    var grid = document.getElementById('healthGrid');
    if (!grid) return;
    var pgWrap = document.getElementById('healthPaginationWrap');
    if (!pgWrap) {
      pgWrap = document.createElement('div');
      pgWrap.id = 'healthPaginationWrap';
      grid.insertAdjacentElement('afterend', pgWrap);
    }

    var rows = state.healthAlerts;
    if (!rows.length) {
      grid.innerHTML = '<div class="empty-state">' + esc(t('noData')) + '</div>';
      pgWrap.innerHTML = '';
      return;
    }

    grid.innerHTML = rows.map(function (a) {
      var injuryBadge = a.suspected_injury ? makePill('danger', 'danger', t('suspectedInjuryBadge')) : '';
      var catBadge = a.clinical_category ? makePill('info', 'info', tEnum(a.clinical_category)) : '';
      var withdrawalBadge = a.withdrawal_days > 0 ? makePill('warn', 'clock', t('withdrawalBadgePrefix') + a.withdrawal_days + 'd') : '';
      var behaviorsHtml = (a.behaviors || []).map(behaviorPill).join('');

      return '<article class="health-card">' +
        '<div class="health-card-top">' +
          '<div>VID ' + vidButton(a.vid) + ' · <strong>' + esc(a.farm_name || a.farm_id) + '</strong>' +
            '<div class="card-sub mono">EID ' + esc(a.eid) + ' · Tag ' + esc(a.active_tag_id) + '</div>' +
          '</div>' +
          '<div class="filter-group">' + triagePill(a.triage_state) + injuryBadge + '</div>' +
        '</div>' +
        '<div class="health-index-row">' +
          '<div>' +
            '<div class="card-sub">' + esc(t('healthIndexLabel')) + ' · ' + esc(a.duration_hours) + 'h</div>' +
            '<div class="health-score">' + esc(a.health_index_pct) + '%</div>' +
          '</div>' +
          '<div>' + global.DatamarsCharts.renderHealth6hBars(a.history_6h, a.trend_6h) + '</div>' +
        '</div>' +
        (a.injury_reason ? '<p class="card-sub">' + esc(a.injury_reason) + '</p>' : '') +
        '<div class="behavior-pills">' + behaviorsHtml + '</div>' +
        '<div class="filter-group">' + catBadge + withdrawalBadge + '</div>' +
        (a.vet_note ? '<p class="card-sub"><strong>Vet:</strong> ' + esc(a.vet_note) + '</p>' : '') +
        '<div><button type="button" class="btn btn-primary btn-sm" data-triage-id="' + esc(a.id) + '">' + esc(t('triageBtn')) + '</button></div>' +
      '</article>';
    }).join('');

    bindAnimalProfileLinks(grid);
    grid.querySelectorAll('[data-triage-id]').forEach(function (btn) {
      btn.addEventListener('click', function () {
        var id = btn.getAttribute('data-triage-id');
        var alertObj = state.healthAlerts.find(function (x) { return x.id === id; });
        if (alertObj) openTriageModal(alertObj);
      });
    });

    pgWrap.innerHTML = renderPaginationBar(state.meta.health, 'health');
    bindPaginationBar(pgWrap, function (nextPage) {
      state.pages.health = nextPage;
      syncUrlState(true);
      loadHealthAlerts();
    });
  }

  function openTriageModal(alertObj) {
    state.lastFocusedEl = document.activeElement;
    var modal = document.getElementById('triageModal');
    if (!modal) return;
    document.getElementById('triageAlertId').value = alertObj.id;
    document.getElementById('triageAnimalMeta').textContent =
      'VID ' + alertObj.vid + ' · ' + (alertObj.farm_name || alertObj.farm_id) + ' · Health ' + alertObj.health_index_pct + '%';

    var nextSel = document.getElementById('triageNextState');
    nextSel.value = alertObj.triage_state === 'NEW' ? 'INVESTIGATING' :
      alertObj.triage_state === 'INVESTIGATING' ? 'TREATING' :
      alertObj.triage_state === 'TREATING' ? 'RECOVERED' : 'INVESTIGATING';
    document.getElementById('triageCategory').value = alertObj.clinical_category || (alertObj.suspected_injury ? 'INJURY_LAMENESS' : 'OTHER');
    document.getElementById('triageWithdrawal').value = String(alertObj.withdrawal_days || 0);
    document.getElementById('triageNote').value = alertObj.vet_note || '';

    modal.hidden = false;
    nextSel.focus();
  }

  async function submitTriageForm(e) {
    e.preventDefault();
    var alertId = document.getElementById('triageAlertId').value;
    var payload = {
      next_state: document.getElementById('triageNextState').value,
      clinical_category: document.getElementById('triageCategory').value,
      vet_note: document.getElementById('triageNote').value.trim(),
      withdrawal_days: parseInt(document.getElementById('triageWithdrawal').value, 10) || 0
    };
    try {
      await apiFetch('/api/v1/health/alerts/' + encodeURIComponent(alertId) + '/triage', { method: 'POST', body: payload });
      C.closeModal('triageModal');
      if (global.LucianToast) global.LucianToast.push({ kind: 'ok', title: t('triageSavedTitle'), detail: alertId + ' → ' + payload.next_state });
      await loadHealthAlerts();
    } catch (_err) {
      // RFC 9457 handled
    }
  }

  /* ---------- View 5: My Herd ---------- */

  async function loadHerd() {
    var qs = buildQueryString({
      farm_id: state.selectedFarmId,
      q: state.herdQuery,
      repro_status: state.herdReproFilter,
      page: state.pages.herd,
      page_size: PAGE_SIZE
    });

    var eq = buildQueryString({ farm_id: state.selectedFarmId, page: 1, page_size: PAGE_SIZE });
    var res = await Promise.all([
      apiFetch('/api/v1/herd' + qs),
      apiFetch('/api/v1/events' + eq, { silentError: true }).catch(function () { return { items: [] }; })
    ]);

    state.herdRows = extractArray(res[0], 'items');
    state.meta.herd = (res[0] && res[0].meta) || null;
    state.herdSummary = (res[0] && res[0].summary) || {};
    state.events = extractArray(res[1], 'items');

    var donutHost = document.getElementById('herdSummaryDonutHost');
    if (donutHost && global.LucianDonut) {
      global.LucianDonut.mount(donutHost, {
        eyebrow: state.selectedFarmName || 'All 12 Farms',
        title: 'Herd Reproductive Distribution',
        totalLabel: 'Cows',
        subLabel: 'Click slice to isolate',
        slices: [
          { label: 'Pregnant', value: state.herdSummary.Pregnant || 0, color: '#0c7a58' },
          { label: 'Inseminated', value: state.herdSummary.Inseminated || 0, color: '#0f52ba' },
          { label: 'Open', value: state.herdSummary.Open || 0, color: '#d97706' },
          { label: 'Not pregnant / Fresh', value: (state.herdSummary['Not pregnant'] || 0) + (state.herdSummary.Fresh || 0), color: '#6366f1' }
        ]
      });
    }

    var evList = document.getElementById('herdEventsList');
    if (evList) {
      if (!state.events.length) {
        evList.innerHTML = '<li class="empty-state">' + esc(t('noData')) + '</li>';
      } else {
        evList.innerHTML = state.events.slice(0, 5).map(function (ev) {
          return '<li class="events-mini-item">' +
            '<div>' + vidButton(ev.vid) + ' <strong>' + esc(ev.event_type) + '</strong> · ' + esc(ev.note) +
            '<div class="card-sub">' + esc(ev.farm_name) + ' · ' + esc(ev.created_by) + '</div></div>' +
            '<span class="mono card-sub">' + esc(i18n.formatDateTime(ev.created_at)) + '</span>' +
          '</li>';
        }).join('');
        bindAnimalProfileLinks(evList);
      }
    }

    renderHerdTable();
    refreshGlobalSearchIndex();
  }

  function renderHerdTable() {
    var wrap = document.getElementById('herdTableWrap');
    if (!wrap) return;
    if (!state.herdRows.length) {
      wrap.innerHTML = '<div class="empty-state">' + esc(t('noData')) + '</div>';
      return;
    }

    wrap.innerHTML =
      '<div class="table-wrap"><table class="data-table">' +
        '<thead><tr>' +
          '<th>' + esc(t('colVidEid')) + '</th>' +
          '<th>LID</th>' +
          '<th>' + esc(t('colFarmGroup')) + '</th>' +
          '<th>' + esc(t('colLactation')) + '</th>' +
          '<th>' + esc(t('colReproStatus')) + '</th>' +
          '<th>' + esc(t('colTagId')) + '</th>' +
        '</tr></thead><tbody>' +
        state.herdRows.map(function (c) {
          var tone = c.reproductive_status === 'Pregnant' ? 'ok' : c.reproductive_status === 'Inseminated' ? 'info' : 'neutral';
          return '<tr>' +
            '<td data-label="VID">' + vidButton(c.vid) + '<br><span class="mono card-sub">' + esc(c.eid) + '</span></td>' +
            '<td data-label="LID"><span class="mono">' + esc(c.lid) + '</span></td>' +
            '<td data-label="Farm">' + esc(c.farm_name) + '<br><span class="card-sub">' + esc(c.group) + '</span></td>' +
            '<td data-label="Lactation"><span class="mono">L' + esc(c.lactation) + '</span></td>' +
            '<td data-label="Repro">' + makePill(tone, 'info', c.reproductive_status) + '</td>' +
            '<td data-label="Tag"><span class="mono">' + esc(c.active_tag_id) + '</span></td>' +
          '</tr>';
        }).join('') +
      '</tbody></table></div>' +
      renderPaginationBar(state.meta.herd, 'herd');
    bindAnimalProfileLinks(wrap);
    bindPaginationBar(wrap, function (nextPage) {
      state.pages.herd = nextPage;
      syncUrlState(true);
      loadHerd();
    });
  }

  C.loadActivity = loadActivity; C.loadHealthAlerts = loadHealthAlerts; C.loadHerd = loadHerd; C.submitTriageForm = submitTriageForm;
})(window);
