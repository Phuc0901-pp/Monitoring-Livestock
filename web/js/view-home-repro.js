/* TBSG Monitoring Livestock - Home & Reproduction Views */
(function (global) {
  'use strict';
  var C = global.AppCtx;
  var i18n = C.i18n, esc = C.esc, t = C.t, tEnum = C.tEnum, state = C.state;
  var PAGE_SIZE = C.PAGE_SIZE, MATRIX_PAGE_SIZE = C.MATRIX_PAGE_SIZE, ALERTS_PAGE_SIZE = C.ALERTS_PAGE_SIZE;
  var searchWarmupDone = false;
  var extractArray = C.extractArray, apiFetch = C.apiFetch, makePill = C.makePill, vidButton = C.vidButton;
  var bindAnimalProfileLinks = C.bindAnimalProfileLinks, urgencyPill = C.urgencyPill, getFarmQueryParam = C.getFarmQueryParam;
  var paginateClientList = C.paginateClientList, buildQueryString = C.buildQueryString, renderPaginationBar = C.renderPaginationBar;
  var bindPaginationBar = C.bindPaginationBar, syncUrlState = C.syncUrlState, setFarmFilter = C.setFarmFilter;
  var syncFarmFilterUI = C.syncFarmFilterUI, shortFarmCode = C.shortFarmCode, refreshGlobalSearchIndex = C.refreshGlobalSearchIndex;
  /* ---------- View 1: Home ---------- */

  async function loadHome() {
    var q = getFarmQueryParam();
    var res = await Promise.all([
      apiFetch('/api/v1/overview'),
      apiFetch('/api/v1/events' + q, { silentError: true }).catch(function () { return { items: [] }; })
    ]);
    var data = res[0];
    state.overview = data;
    state.farms = Array.isArray(data.farms) ? data.farms : [];
    state.events = extractArray(res[1], 'items');

    renderKpiStrip(data);
    renderHomeCharts(data);
    renderHomeEvents();
    renderFarmMatrix(state.farms);
    renderCorrelatedAlerts(data.top_alerts || []);
    syncFarmFilterUI();
    updateRailBadges(data);
    preloadSearchWarmup();
  }

  async function preloadSearchWarmup() {
    if (searchWarmupDone || (state.heats.length && state.healthAlerts.length)) {
      searchWarmupDone = true;
      refreshGlobalSearchIndex();
      return;
    }
    searchWarmupDone = true;
    try {
      var results = await Promise.all([
        apiFetch('/api/v1/reproduction/heats?page=1&page_size=25', { silentError: true }),
        apiFetch('/api/v1/health/alerts?page=1&page_size=25', { silentError: true }),
        apiFetch('/api/v1/herd?page=1&page_size=25', { silentError: true })
      ]);
      if (!state.heats.length) state.heats = extractArray(results[0], 'items');
      if (!state.healthAlerts.length) state.healthAlerts = extractArray(results[1], 'items');
      if (!state.herdRows.length) state.herdRows = extractArray(results[2], 'items');
      refreshGlobalSearchIndex();
    } catch (_e) {
      // Optional warmup
    }
  }

  function updateRailBadges(data) {
    if (!data) return;
    var rEl = document.getElementById('railBadgeRepro');
    var hEl = document.getElementById('railBadgeHealth');
    var dEl = document.getElementById('railBadgeDevices');
    if (rEl) rEl.textContent = data.total_in_heat > 0 ? String(data.total_in_heat) : '';
    if (hEl) hEl.textContent = data.total_health_alerts > 0 ? String(data.total_health_alerts) : '';
    if (dEl) dEl.textContent = data.total_tags_faulty > 0 ? String(data.total_tags_faulty) : '';
  }

  function renderKpiStrip(data) {
    var strip = document.getElementById('kpiStrip');
    if (!strip || !data) return;

    var kpi = {
      farms: data.total_farms,
      animals: data.total_animals,
      inHeat: data.total_in_heat,
      healthAlerts: data.total_health_alerts,
      suspectedInjury: data.total_suspected_injury,
      reproIssues: data.total_repro_issues,
      tagsFaulty: data.total_tags_faulty,
      gwOnline: data.total_gateways_online,
      gwTotal: data.total_gateways
    };
    if (state.selectedFarmId && Array.isArray(data.farms)) {
      var selFarm = data.farms.find(function (f) { return f.id === state.selectedFarmId; });
      if (selFarm) {
        kpi = {
          farms: 1,
          animals: selFarm.total_animals,
          inHeat: selFarm.in_heat_count,
          healthAlerts: selFarm.health_alert_count,
          suspectedInjury: selFarm.suspected_injury_count,
          reproIssues: selFarm.repro_issue_count,
          tagsFaulty: (selFarm.tag_off_animal || 0) + (selFarm.tag_offline || 0) + (selFarm.tag_low_battery || 0),
          gwOnline: selFarm.gateway_online ? selFarm.gateway_total : 0,
          gwTotal: selFarm.gateway_total
        };
      }
    }

    var cards = [
      { label: t('kpiFarms'), val: i18n.formatNumber(kpi.farms, 0), sub: t('kpiFarmsSub') },
      { label: t('kpiAnimals'), val: i18n.formatNumber(kpi.animals, 0), sub: t('kpiAnimalsSub') },
      { label: t('kpiInHeat'), val: i18n.formatNumber(kpi.inHeat, 0), sub: t('kpiInHeatSub') },
      { label: t('kpiHealth'), val: i18n.formatNumber(kpi.healthAlerts, 0), sub: t('kpiHealthSub') + ' ' + i18n.formatNumber(kpi.suspectedInjury, 0) },
      { label: t('kpiReproIssues'), val: i18n.formatNumber(kpi.reproIssues, 0), sub: t('kpiReproIssuesSub') },
      { label: t('kpiDevices'), val: i18n.formatNumber(kpi.tagsFaulty, 0), sub: t('kpiDevicesSub') + ' ' + i18n.formatNumber(kpi.gwOnline, 0) + '/' + i18n.formatNumber(kpi.gwTotal, 0) }
    ];

    strip.innerHTML = cards.map(function (c) {
      return '<article class="kpi-card">' +
        '<span class="kpi-label">' + esc(c.label) + '</span>' +
        '<strong class="kpi-value">' + esc(c.val) + '</strong>' +
        '<span class="kpi-sub">' + esc(c.sub) + '</span>' +
      '</article>';
    }).join('');
  }

  function renderHomeCharts(data) {
    var farms = Array.isArray(data.farms) ? data.farms : [];
    var barHost = document.getElementById('farmCompareChartHost');
    if (barHost && global.LucianBarChart) {
      var barCfg = {
        selectedKey: state.selectedFarmId,
        onBarClick: function (item) {
          setFarmFilter(item.key, item.fullLabel);
        },
        datasets: [
          {
            tabLabel: 'Tag Health %',
            title: 'Active Tag Health Rate by Farm (%)',
            subtitle: 'Click any bar to filter',
            color: '#0f52ba',
            unit: '%',
            decimals: 1,
            maxOverride: 100,
            aggregateMode: 'avg',
            items: farms.map(function (f) {
              var rate = f.tag_total > 0 ? (f.tag_ok / f.tag_total) * 100 : 100;
              return { key: f.id, shortLabel: shortFarmCode(f.name), fullLabel: f.name, value: Number(rate.toFixed(1)), hint: f.tag_ok + '/' + f.tag_total + ' OK' };
            })
          },
          {
            tabLabel: 'Health / Injury',
            title: 'Health & Suspected Injuries (cows)',
            subtitle: 'Collar health alerts',
            color: '#bd1e38',
            unit: ' cows',
            decimals: 0,
            items: farms.map(function (f) {
              return { key: f.id, shortLabel: shortFarmCode(f.name), fullLabel: f.name, value: f.health_alert_count, hint: f.suspected_injury_count + ' injury' };
            })
          },
          {
            tabLabel: 'In Heat',
            title: 'Cows in Heat · AI Window (cows)',
            subtitle: 'Active estrus events',
            color: '#d97706',
            unit: ' cows',
            decimals: 0,
            items: farms.map(function (f) {
              return { key: f.id, shortLabel: shortFarmCode(f.name), fullLabel: f.name, value: f.in_heat_count, hint: f.due_calve_7d + ' due 7d' };
            })
          },
          {
            tabLabel: 'Faulty Tags',
            title: 'Faulty Active Tags per Farm (tags)',
            subtitle: 'Off animal / Offline / Low batt',
            color: '#6366f1',
            unit: ' tags',
            decimals: 0,
            items: farms.map(function (f) {
              var ft = (f.tag_off_animal || 0) + (f.tag_offline || 0) + (f.tag_low_battery || 0);
              return { key: f.id, shortLabel: shortFarmCode(f.name), fullLabel: f.name, value: ft, hint: (f.gateway_online ? 'GW OK' : 'GW OFFLINE') };
            })
          }
        ]
      };
      barHost.innerHTML =
        '<div class="chart-zoom-bar"><button type="button" class="btn btn-sm chart-expand-btn" id="expandFarmCompareBtn">' + esc(t('expandChartBtn')) + '</button></div>' +
        '<div id="farmCompareInner"></div>';
      var barInner = document.getElementById('farmCompareInner');
      global.LucianBarChart.mount(barInner, barCfg);
      var expFarmBtn = document.getElementById('expandFarmCompareBtn');
      if (expFarmBtn) {
        expFarmBtn.addEventListener('click', function () {
          C.openChartZoomModal('12-Farm Comparison · Telemetry & Alerts', function (zoomBody) {
            global.LucianBarChart.mount(zoomBody, barCfg);
          });
        });
      }
    }

    var donutHost = document.getElementById('tagDonutHost');
    if (donutHost && global.LucianDonut) {
      var scopedFarms = state.selectedFarmId
        ? farms.filter(function (f) { return f.id === state.selectedFarmId; })
        : farms;
      var ok = 0, offAn = 0, offline = 0, lowBatt = 0;
      scopedFarms.forEach(function (f) {
        ok += f.tag_ok || 0;
        offAn += f.tag_off_animal || 0;
        offline += f.tag_offline || 0;
        lowBatt += f.tag_low_battery || 0;
      });
      global.LucianDonut.mount(donutHost, {
        eyebrow: state.selectedFarmName || '12 Farms Active Tag Fleet',
        title: 'Active Tag Status Breakdown',
        totalLabel: 'Active Tags',
        subLabel: 'Click slice/legend to filter',
        activeKey: state.deviceTagStateFilter,
        onSelect: function (slice) {
          state.deviceTagStateFilter = slice.key || '';
          state.pages.tags = 1;
          var sel = document.getElementById('deviceTagStateFilter');
          if (sel) sel.value = state.deviceTagStateFilter;
          if (global.LucianRail) global.LucianRail.setActive('devices', false);
          C.switchView('devices');
        },
        slices: [
          { key: 'OK', label: 'OK', value: ok, color: '#0c7a58' },
          { key: 'Offline', label: 'Offline', value: offline, color: '#d97706' },
          { key: 'Active Tag is off animal', label: 'Off animal', value: offAn, color: '#bd1e38' },
          { key: 'Not paired,Returned under warranty', label: 'Low Batt / Unpaired', value: lowBatt, color: '#6366f1' }
        ]
      });
    }
  }

  function renderHomeEvents() {
    var listEl = document.getElementById('homeEventsList');
    if (!listEl) return;
    var rows = state.events.slice(0, 4);
    if (!rows.length) {
      listEl.innerHTML = '<li class="empty-state">' + esc(t('noData')) + '</li>';
      return;
    }
    listEl.innerHTML = rows.map(function (ev) {
      return '<li class="events-mini-item">' +
        '<div>' + vidButton(ev.vid) + ' <strong>' + esc(ev.event_type) + '</strong> · ' + esc(ev.note) +
        '<div class="card-sub">' + esc(ev.farm_name) + ' · ' + esc(ev.created_by) + '</div></div>' +
        '<span class="mono card-sub">' + esc(i18n.formatDateTime(ev.created_at)) + '</span>' +
      '</li>';
    }).join('');
    bindAnimalProfileLinks(listEl);
  }

  function renderFarmMatrix(farms) {
    var grid = document.getElementById('farmMatrixGrid');
    var pgWrap = document.getElementById('farmMatrixPagination');
    if (!grid) return;

    var q = (state.farmMatrixQuery || '').trim().toLowerCase();
    var stFilter = state.farmMatrixStatus || '';
    var filtered = (farms || []).filter(function (f) {
      if (q) {
        var name = String(f.name || '').toLowerCase();
        var id = String(f.id || '').toLowerCase();
        if (name.indexOf(q) === -1 && id.indexOf(q) === -1) return false;
      }
      if (stFilter === 'online' && !f.gateway_online) return false;
      if (stFilter === 'offline' && f.gateway_online) return false;
      return true;
    });

    if (!filtered.length) {
      grid.innerHTML = '<div class="empty-state">' + esc(t('noData')) + '</div>';
      if (pgWrap) pgWrap.innerHTML = '';
      return;
    }

    var paged = paginateClientList(filtered, state.pages.farmMatrix, MATRIX_PAGE_SIZE);
    state.pages.farmMatrix = paged.meta.page;

    grid.innerHTML = paged.items.map(function (f) {
      var faulty = (f.tag_off_animal || 0) + (f.tag_offline || 0) + (f.tag_low_battery || 0);
      var gwPill = f.gateway_online
        ? makePill('ok', 'ok', t('gatewayOnline'))
        : makePill('danger', 'danger', t('gatewayOffline'));
      var isSel = state.selectedFarmId === f.id;
      return '<button type="button" class="farm-tile' + (isSel ? ' is-selected' : '') + '" data-farm-id="' + esc(f.id) + '" data-farm-name="' + esc(f.name) + '" aria-pressed="' + String(isSel) + '">' +
        '<div class="farm-tile-top"><span class="farm-name">' + esc(f.name) + '</span>' + gwPill + '</div>' +
        '<div class="farm-stats">' +
          '<div class="farm-stat-item"><span>' + esc(t('animalsCount')) + '</span><strong>' + esc(i18n.formatNumber(f.total_animals, 0)) + '</strong></div>' +
          '<div class="farm-stat-item"><span>' + esc(t('inHeatShort')) + '</span><strong>' + esc(f.in_heat_count) + '</strong></div>' +
          '<div class="farm-stat-item"><span>' + esc(t('injuryShort')) + '</span><strong>' + esc(f.suspected_injury_count) + '</strong></div>' +
          '<div class="farm-stat-item"><span>' + esc(t('faultyTagsShort')) + '</span><strong>' + esc(faulty) + '</strong></div>' +
        '</div>' +
      '</button>';
    }).join('');

    grid.querySelectorAll('.farm-tile').forEach(function (tile) {
      tile.addEventListener('click', function () {
        setFarmFilter(tile.getAttribute('data-farm-id'), tile.getAttribute('data-farm-name'));
      });
    });

    if (pgWrap) {
      pgWrap.innerHTML = renderPaginationBar(paged.meta, 'farmMatrix');
      bindPaginationBar(pgWrap, function (nextPage) {
        state.pages.farmMatrix = nextPage;
        renderFarmMatrix(state.farms);
      });
    }
  }

  function renderCorrelatedAlerts(alerts) {
    var box = document.getElementById('correlatedAlertsBox');
    var pgWrap = document.getElementById('correlatedAlertsPagination');
    if (!box || !global.LucianInlineAlerts) return;
    var filtered = state.selectedFarmId
      ? alerts.filter(function (a) { return a.farm_id === state.selectedFarmId; })
      : alerts;

    var paged = paginateClientList(filtered, state.pages.alerts, ALERTS_PAGE_SIZE);
    state.pages.alerts = paged.meta.page;

    global.LucianInlineAlerts.render(box, paged.items, {
      onAck: async function (alertId, done) {
        try {
          await apiFetch('/api/v1/alerts/' + encodeURIComponent(alertId) + '/ack', { method: 'POST' });
          if (state.overview && Array.isArray(state.overview.top_alerts)) {
            state.overview.top_alerts.forEach(function (a) {
              if (a.id === alertId) a.acknowledged = true;
            });
          }
          if (global.LucianToast) global.LucianToast.push({ kind: 'ok', title: t('ackSuccessTitle'), detail: alertId });
          done(true);
        } catch (_err) {
          done(false);
        }
      }
    });

    if (pgWrap) {
      pgWrap.innerHTML = renderPaginationBar(paged.meta, 'alerts');
      bindPaginationBar(pgWrap, function (nextPage) {
        state.pages.alerts = nextPage;
        renderCorrelatedAlerts((state.overview && state.overview.top_alerts) || alerts);
      });
    }
  }

  /* ---------- View 2: Reproduction ---------- */

  async function loadReproduction() {
    if (state.reproSubView === 'in-heat') {
      var hQs = buildQueryString({ farm_id: state.selectedFarmId, page: state.pages.heats, page_size: PAGE_SIZE });
      var hData = await apiFetch('/api/v1/reproduction/heats' + hQs);
      state.heats = extractArray(hData, 'items');
      state.meta.heats = (hData && hData.meta) || null;
      renderHeatsTable();
    } else {
      var iQs = buildQueryString({ farm_id: state.selectedFarmId, page: state.pages.reproIssues, page_size: PAGE_SIZE });
      var iData = await apiFetch('/api/v1/reproduction/issues' + iQs);
      state.reproIssues = extractArray(iData, 'items');
      state.meta.reproIssues = (iData && iData.meta) || null;
      renderReproIssuesTable();
    }
    refreshGlobalSearchIndex();
  }

  function renderHeatsTable() {
    var container = document.getElementById('reproContent');
    if (!container) return;
    var rows = state.heats;

    if (!rows.length) {
      container.innerHTML = '<div class="empty-state">' + esc(t('noData')) + '</div>';
      return;
    }

    container.innerHTML =
      '<div class="table-wrap"><table class="data-table">' +
        '<thead><tr>' +
          '<th>' + esc(t('colVidEid')) + '</th>' +
          '<th>' + esc(t('colFarmGroup')) + '</th>' +
          '<th>' + esc(t('colHeatIntensity')) + '</th>' +
          '<th>' + esc(t('colAiWindow')) + '</th>' +
          '<th>' + esc(t('colReproStatus')) + '</th>' +
          '<th>' + esc(t('colInseminated')) + '</th>' +
        '</tr></thead><tbody>' +
        rows.map(function (h) {
          var insemPill = h.is_inseminated ? makePill('info', 'ok', t('yesLabel')) : makePill('warn', 'clock', t('noLabel'));
          return '<tr>' +
            '<td data-label="' + esc(t('colVidEid')) + '">' + vidButton(h.vid) + '<br><span class="mono card-sub">' + esc(h.eid) + '</span></td>' +
            '<td data-label="' + esc(t('colFarmGroup')) + '">' + esc(h.farm_name || h.farm_id) + '<br><span class="card-sub">' + esc(h.group) + '</span></td>' +
            '<td data-label="' + esc(t('colHeatIntensity')) + '">' + global.DatamarsCharts.renderHeatWindowBar(h.remaining_hours, h.heat_intensity, h.is_inseminated) + '</td>' +
            '<td data-label="' + esc(t('colAiWindow')) + '">' + urgencyPill(h.urgency) + ' <span class="mono">' + esc(i18n.formatNumber(h.remaining_hours, 1)) + ' ' + esc(t('hoursLeft')) + '</span></td>' +
            '<td data-label="' + esc(t('colReproStatus')) + '">' + esc(h.reproductive_status) + '</td>' +
            '<td data-label="' + esc(t('colInseminated')) + '">' + insemPill + '</td>' +
          '</tr>';
        }).join('') +
      '</tbody></table></div>' +
      renderPaginationBar(state.meta.heats, 'heats');
    global.DatamarsCharts.hydrateMeters(container);
    bindAnimalProfileLinks(container);
    bindPaginationBar(container, function (nextPage) {
      state.pages.heats = nextPage;
      syncUrlState(true);
      loadReproduction();
    });
  }

  function renderReproIssuesTable() {
    var container = document.getElementById('reproContent');
    if (!container) return;
    var rows = state.reproIssues;

    if (!rows.length) {
      container.innerHTML = '<div class="empty-state">' + esc(t('noData')) + '</div>';
      return;
    }

    container.innerHTML =
      '<div class="table-wrap"><table class="data-table">' +
        '<thead><tr>' +
          '<th>' + esc(t('colVidEid')) + '</th>' +
          '<th>' + esc(t('colFarmGroup')) + '</th>' +
          '<th>' + esc(t('colIssueType')) + '</th>' +
          '<th>' + esc(t('colDetectedAgo')) + '</th>' +
          '<th>' + esc(t('colVwp')) + '</th>' +
          '<th>' + esc(t('colLastAiCalving')) + '</th>' +
        '</tr></thead><tbody>' +
        rows.map(function (r) {
          var tone = r.issue_type === 'Pregnancy loss' ? 'danger' : 'warn';
          var issuePill = makePill(tone, tone === 'danger' ? 'danger' : 'warn', tEnum(r.issue_type));
          var aiCalv = 'AI: ' + (r.last_ai_days_ago !== undefined && r.last_ai_days_ago !== null ? r.last_ai_days_ago + 'd' : '—') +
            ' · Calv: ' + (r.last_calving_days_ago !== undefined && r.last_calving_days_ago !== null ? r.last_calving_days_ago + 'd' : '—');
          return '<tr>' +
            '<td data-label="' + esc(t('colVidEid')) + '">' + vidButton(r.vid) + '<br><span class="mono card-sub">' + esc(r.eid) + '</span></td>' +
            '<td data-label="' + esc(t('colFarmGroup')) + '">' + esc(r.farm_name || r.farm_id) + '<br><span class="card-sub">' + esc(r.group) + ' · L' + esc(r.lactation) + '</span></td>' +
            '<td data-label="' + esc(t('colIssueType')) + '">' + issuePill + '</td>' +
            '<td data-label="' + esc(t('colDetectedAgo')) + '"><span class="mono">' + esc(r.detected_days_ago) + ' ' + esc(t('daysAgo')) + '</span></td>' +
            '<td data-label="' + esc(t('colVwp')) + '"><span class="mono">' + esc(r.vwp_days) + '</span></td>' +
            '<td data-label="' + esc(t('colLastAiCalving')) + '"><span class="mono">' + esc(aiCalv) + '</span></td>' +
          '</tr>';
        }).join('') +
      '</tbody></table></div>' +
      renderPaginationBar(state.meta.reproIssues, 'reproIssues');
    bindAnimalProfileLinks(container);
    bindPaginationBar(container, function (nextPage) {
      state.pages.reproIssues = nextPage;
      syncUrlState(true);
      loadReproduction();
    });
  }

  C.loadHome = loadHome; C.loadReproduction = loadReproduction; C.updateRailBadges = updateRailBadges; C.renderFarmMatrix = renderFarmMatrix;
})(window);
