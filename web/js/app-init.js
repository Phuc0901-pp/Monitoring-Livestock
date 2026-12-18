/* TBSG Monitoring Livestock - 360 Animal Profile, Modals & App Bootstrap */
(function (global) {
  'use strict';
  var C = global.AppCtx;
  var i18n = C.i18n, esc = C.esc, t = C.t, tEnum = C.tEnum, state = C.state;
  var ALL_FARM_IDS = C.ALL_FARM_IDS, ROLE_USERS = C.ROLE_USERS;
  var apiFetch = C.apiFetch, showProblem = C.showProblem, getFarmQueryParam = C.getFarmQueryParam;
  var updateTopbarOffset = C.updateTopbarOffset, buildQueryString = C.buildQueryString, debounce = C.debounce;
  var resetAllPages = C.resetAllPages, syncUrlState = C.syncUrlState, applyUrlRoute = C.applyUrlRoute;
  var setFarmFilter = C.setFarmFilter, syncFarmFilterUI = C.syncFarmFilterUI;
  var loadHome = C.loadHome, updateRailBadges = C.updateRailBadges, renderFarmMatrix = C.renderFarmMatrix;
  var loadReproduction = C.loadReproduction, loadActivity = C.loadActivity, loadHealthAlerts = C.loadHealthAlerts;
  var submitTriageForm = C.submitTriageForm, loadHerd = C.loadHerd, loadDevices = C.loadDevices;
  var renderGateways = C.renderGateways, openTicketModal = C.openTicketModal, submitTicketForm = C.submitTicketForm;
  var loadCompliance = C.loadCompliance, renderComplianceRateLimit = C.renderComplianceRateLimit;
  /* ---------- 360° Animal Profile, Chart Zoom & Event Modal ---------- */

  function openChartZoomModal(title, mountFn) {
    var modal = document.getElementById('chartZoomModal');
    var titleEl = document.getElementById('chartZoomTitle');
    var bodyEl = document.getElementById('chartZoomBody');
    if (!modal || !bodyEl) return;
    if (titleEl) titleEl.textContent = title || 'Chart';
    bodyEl.innerHTML = '';
    modal.hidden = false;
    if (typeof mountFn === 'function') {
      mountFn(bodyEl);
    }
    var closeBtn = modal.querySelector('[data-close-modal="chartZoomModal"]');
    if (closeBtn) closeBtn.focus();
  }

  async function openAnimalProfile(vid, opts) {
    state.lastFocusedEl = document.activeElement;
    state.activeAnimalVid = String(vid || '');
    if (!(opts && opts.skipHistory)) {
      syncUrlState(true);
    }
    var modal = document.getElementById('animalProfileModal');
    var body = document.getElementById('animalProfileBody');
    if (!modal || !body) return;

    body.innerHTML = '<div class="empty-state">Loading 360° profile for ' + esc(vid) + '...</div>';
    modal.hidden = false;

    try {
      var prof = await apiFetch('/api/v1/animals/' + encodeURIComponent(vid));
      var ani = prof.animal;
      var tag = prof.active_tag;
      var act = prof.activity;
      var ha = prof.health_alert;
      var rs = prof.repro_summary || {};
      var aiHtml = (prof.ai_window && global.DatamarsCharts)
        ? global.DatamarsCharts.renderAIWindowTimeline(prof.ai_window, {
            title: t('aiWindowTitle'),
            insem: tEnum('INSEMINATED'),
            notInsem: 'Open for AI'
          })
        : '';

      var renderHistoryItems = function (filterKind) {
        var hist = Array.isArray(prof.history) ? prof.history : [];
        var list = filterKind && filterKind !== 'ALL'
          ? hist.filter(function (item) {
              if (filterKind === 'HEAT') return item.kind === 'HEAT' || item.kind === 'PREGNANCY_LOSS';
              return item.kind === filterKind;
            })
          : hist;
        if (!list.length) {
          return '<div class="empty-state">' + esc(t('noData')) + '</div>';
        }
        var groupedHtml = '';
        var lastMonth = '';
        list.forEach(function (item) {
          if (item.month_label !== lastMonth) {
            if (lastMonth) groupedHtml += '</div>';
            lastMonth = item.month_label;
            groupedHtml += '<h4 class="history-month">' + esc(lastMonth) + '</h4><div class="history-timeline">';
          }
          var iconCls = item.kind === 'HEAT' ? 'is-heat'
            : item.kind === 'INSEMINATION' ? 'is-insem'
            : item.kind === 'PREGNANCY_LOSS' ? 'is-loss'
            : item.kind === 'HEALTH' ? 'is-health'
            : 'is-note';
          var glyph = item.kind === 'HEAT' ? 'H'
            : item.kind === 'INSEMINATION' ? 'AI'
            : item.kind === 'PREGNANCY_LOSS' ? '!'
            : item.kind === 'HEALTH' ? '+'
            : 'N';
          groupedHtml += '<div class="history-item">' +
            '<span class="history-icon ' + iconCls + '" aria-hidden="true">' + glyph + '</span>' +
            '<div class="history-body">' +
              '<div class="farm-tile-top"><strong>' + esc(item.title) + '</strong><span class="mono card-sub">' + esc(i18n.formatDateTime(item.date_utc)) + '</span></div>' +
              '<div class="card-sub">' + esc(item.detail) + '</div>' +
            '</div>' +
          '</div>';
        });
        if (lastMonth) groupedHtml += '</div>';
        return groupedHtml;
      };

      body.innerHTML =
        '<div class="profile-tabs" role="tablist" aria-label="Animal Profile Views">' +
          '<button type="button" class="profile-tab is-active" role="tab" aria-selected="true" data-ptab="summary">' + esc(t('tabSummary')) + '</button>' +
          '<button type="button" class="profile-tab" role="tab" aria-selected="false" data-ptab="history">' + esc(t('tabHistory')) + ' (' + esc((prof.history || []).length) + ')</button>' +
        '</div>' +
        '<div id="profileSummaryPane">' +
          '<div class="profile-grid">' +
            '<div class="profile-kv"><span>Cow VID / EID</span><strong>' + esc(ani.vid) + ' · <span class="mono">' + esc(ani.eid) + '</span></strong></div>' +
            '<div class="profile-kv"><span>Farm / Group / Lactation</span><strong>' + esc(ani.farm_name) + ' · ' + esc(ani.group) + ' (L' + esc(ani.lactation) + ')</strong></div>' +
            '<div class="profile-kv"><span>Active Tag (' + esc((tag && tag.type) || 'Collar tag') + ')</span><strong>' + esc(tag ? (tag.id + ' · ' + tag.state + ' (' + tag.battery_pct + '%, ' + tag.rssi_dbm + ' dBm)') : ani.active_tag_id) + '</strong></div>' +
            '<div class="profile-kv"><span>Reproduction Summary</span><strong>' + esc(ani.reproductive_status) + ' · Prev Heat ' + esc(rs.previous_heat_days_ago || 0) + 'd · Last AI ' + esc(rs.last_ai_days_ago || 0) + 'd · Last Calv ' + esc(rs.last_calving_days_ago || 0) + 'd</strong></div>' +
          '</div>' +
          aiHtml +
          '<div class="card"><h3>' + esc(t('multiParamChartTitle')) + '</h3><div id="profileMultiParamHost"></div></div>' +
          '<div class="card"><h3>' + esc(t('collarTelemetryTitle')) + '</h3><div id="profileChartHost"></div></div>' +
          (act ? '<div class="profile-grid">' +
            '<div class="profile-kv"><span>Daily Rumination / Feeding</span><strong>' + esc(act.daily_rumination_min) + 'm / ' + esc(act.daily_feeding_min) + 'm</strong></div>' +
            '<div class="profile-kv"><span>Standing / Lying / Resting</span><strong>' + esc(act.daily_standing_min) + 'm / ' + esc(act.daily_lying_min) + 'm / ' + esc(act.daily_resting_min) + 'm</strong></div>' +
          '</div>' : '') +
          (ha ? '<div class="card">' +
            (ha.withdrawal_days > 0 ? '<div class="problem-banner">' + esc(t('withdrawalLockBanner')) + ' (' + esc(ha.withdrawal_days) + 'd)</div>' : '') +
            '<strong>Health Alert (' + esc(ha.health_index_pct) + '% · ' + esc(ha.triage_state) + ')</strong><div>' + global.DatamarsCharts.renderHealth6hBars(ha.history_6h, ha.trend_6h) + '</div></div>' : '') +
        '</div>' +
        '<div id="profileHistoryPane" hidden>' +
          '<div class="history-filters" role="group" aria-label="History category filter">' +
            '<button type="button" class="mp-range-btn is-active" data-hfilter="ALL">' + esc(t('historyAll')) + '</button>' +
            '<button type="button" class="mp-range-btn" data-hfilter="HEAT">' + esc(t('historyHeat')) + '</button>' +
            '<button type="button" class="mp-range-btn" data-hfilter="INSEMINATION">' + esc(t('historyInsem')) + '</button>' +
            '<button type="button" class="mp-range-btn" data-hfilter="HEALTH">' + esc(t('historyHealth')) + '</button>' +
            '<button type="button" class="mp-range-btn" data-hfilter="NOTE">' + esc(t('historyNote')) + '</button>' +
          '</div>' +
          '<div id="profileHistoryList">' + renderHistoryItems('ALL') + '</div>' +
        '</div>' +
        '<div class="drawer-actions">' +
          '<button type="button" class="btn btn-primary btn-sm" id="profileAddEventBtn" data-vid="' + esc(ani.vid) + '" data-farm="' + esc(ani.farm_id) + '">' + esc(t('addNoteBtn')) + '</button>' +
          '<button type="button" class="btn btn-sm" data-close-modal="animalProfileModal">' + esc(t('cancelBtn')) + '</button>' +
        '</div>';

      var mpLabels = {
        expand: t('expandChartBtn'),
        prevPeriod: t('prevPeriod'),
        nextPeriod: t('nextPeriod'),
        todayBtn: t('todayBtn'),
        scaleFull: t('scaleFull'),
        scaleAuto: t('scaleAuto'),
        presetAll: t('presetAll'),
        presetRepro: t('presetRepro'),
        presetHealth: t('presetHealth'),
        presetPosture: t('presetPosture')
      };

      var currentProf = prof;
      function mountProfileCharts(targetProf, snapState, zoomBody) {
        var mpHost = document.getElementById('profileMultiParamHost');
        var chartHost = document.getElementById('profileChartHost');
        var s = snapState || {};

        var handleWindowChange = async function (nextDays, nextEndIso, nextSnap, activeZoomBody) {
          try {
            var qWin = buildQueryString({ days: nextDays, end_date: nextEndIso });
            var updated = await apiFetch('/api/v1/animals/' + encodeURIComponent(ani.vid) + qWin);
            currentProf = updated;
            mountProfileCharts(currentProf, Object.assign({}, nextSnap, { days: nextDays, endDate: nextEndIso }), activeZoomBody || null);
          } catch (_err) {
            // Keep prior view on error
          }
        };

        var buildMpOpts = function (expanded, activeZoomBody) {
          return {
            compareLabel: t('compareToGroup'),
            labels: mpLabels,
            isExpanded: expanded,
            initialDays: s.days || 3,
            initialEndDate: s.endDate || '2026-12-18',
            initialAutoScale: Boolean(s.autoScale),
            initialCompare: s.compareGroup !== undefined ? s.compareGroup : true,
            initialVisibleKeys: s.visibleKeys,
            onWindowChange: function (d, iso, curSnap) {
              handleWindowChange(d, iso, curSnap, activeZoomBody);
            },
            onExpand: function (curSnap) {
              openChartZoomModal('VID ' + ani.vid + ' · ' + t('multiParamChartTitle'), function (zBody) {
                global.DatamarsCharts.renderAnimalMultiParamChart(zBody, currentProf.series_6h || [], currentProf.group_baseline_6h || [], buildMpOpts(true, zBody));
              });
            }
          };
        };

        if (mpHost && global.DatamarsCharts) {
          global.DatamarsCharts.renderAnimalMultiParamChart(mpHost, targetProf.series_6h || [], targetProf.group_baseline_6h || [], buildMpOpts(false, null));
        }
        if (chartHost && global.DatamarsCharts) {
          global.DatamarsCharts.renderTelemetry7dChart(chartHost, targetProf.telemetry_7d || [], {
            expandLabel: t('expandChartBtn'),
            onExpand: function () {
              openChartZoomModal('VID ' + ani.vid + ' · ' + t('collarTelemetryTitle'), function (zBody) {
                global.DatamarsCharts.renderTelemetry7dChart(zBody, currentProf.telemetry_7d || [], { isExpanded: true });
              });
            }
          });
        }
        if (zoomBody && global.DatamarsCharts) {
          global.DatamarsCharts.renderAnimalMultiParamChart(zoomBody, targetProf.series_6h || [], targetProf.group_baseline_6h || [], buildMpOpts(true, zoomBody));
        }
      }

      mountProfileCharts(prof, { days: 3, endDate: '2026-12-18', compareGroup: true }, null);

      var summaryPane = document.getElementById('profileSummaryPane');
      var historyPane = document.getElementById('profileHistoryPane');
      body.querySelectorAll('.profile-tab[data-ptab]').forEach(function (tabBtn) {
        tabBtn.addEventListener('click', function () {
          var targetTab = tabBtn.getAttribute('data-ptab');
          body.querySelectorAll('.profile-tab[data-ptab]').forEach(function (b) {
            var active = b.getAttribute('data-ptab') === targetTab;
            b.classList.toggle('is-active', active);
            b.setAttribute('aria-selected', String(active));
          });
          if (summaryPane) summaryPane.hidden = targetTab !== 'summary';
          if (historyPane) historyPane.hidden = targetTab !== 'history';
        });
      });

      var histListEl = document.getElementById('profileHistoryList');
      body.querySelectorAll('[data-hfilter]').forEach(function (fBtn) {
        fBtn.addEventListener('click', function () {
          var fk = fBtn.getAttribute('data-hfilter');
          body.querySelectorAll('[data-hfilter]').forEach(function (b) {
            b.classList.toggle('is-active', b.getAttribute('data-hfilter') === fk);
          });
          if (histListEl) histListEl.innerHTML = renderHistoryItems(fk);
        });
      });

      var addBtn = document.getElementById('profileAddEventBtn');
      if (addBtn) {
        addBtn.addEventListener('click', function () {
          closeModal('animalProfileModal');
          openEventModal({ vid: addBtn.getAttribute('data-vid'), farmId: addBtn.getAttribute('data-farm'), type: 'NOTE' });
        });
      }
      body.querySelectorAll('[data-close-modal]').forEach(function (b) {
        b.addEventListener('click', function () { closeModal(b.getAttribute('data-close-modal')); });
      });
    } catch (_err) {
      closeModal('animalProfileModal');
    }
  }

  function openEventModal(prefill) {
    state.lastFocusedEl = document.activeElement;
    var modal = document.getElementById('eventModal');
    if (!modal) return;
    var farmSel = document.getElementById('eventFarmSelect');
    if (prefill && prefill.farmId && farmSel) farmSel.value = prefill.farmId;
    document.getElementById('eventVidInput').value = (prefill && prefill.vid) || '';
    document.getElementById('eventTypeSelect').value = (prefill && prefill.type) || 'INSEMINATION';
    document.getElementById('eventNoteInput').value = '';
    modal.hidden = false;
    document.getElementById('eventVidInput').focus();
  }

  async function submitEventForm(e) {
    e.preventDefault();
    var payload = {
      farm_id: document.getElementById('eventFarmSelect').value,
      vid: document.getElementById('eventVidInput').value.trim(),
      event_type: document.getElementById('eventTypeSelect').value,
      note: document.getElementById('eventNoteInput').value.trim()
    };
    try {
      await apiFetch('/api/v1/events', { method: 'POST', body: payload });
      closeModal('eventModal');
      if (global.LucianToast) global.LucianToast.push({ kind: 'ok', title: t('eventSavedTitle'), detail: 'VID ' + payload.vid + ' · ' + payload.event_type });
      refreshActiveView();
    } catch (_err) {
      // RFC 9457 handled
    }
  }

  function closeModal(id, opts) {
    var modal = document.getElementById(id);
    if (modal) modal.hidden = true;
    if (id === 'animalProfileModal' && state.activeAnimalVid) {
      state.activeAnimalVid = '';
      if (!(opts && opts.skipHistory)) syncUrlState(true);
    }
    if (state.lastFocusedEl && typeof state.lastFocusedEl.focus === 'function') {
      state.lastFocusedEl.focus();
      state.lastFocusedEl = null;
    }
  }

  /* ---------- Navigation & Translation ---------- */

  async function ensureFarmsMeta() {
    if (state.farms.length) return;
    try {
      var data = await apiFetch('/api/v1/overview', { silentError: true });
      state.overview = data;
      state.farms = Array.isArray(data.farms) ? data.farms : [];
      if (state.selectedFarmId) {
        var found = state.farms.find(function (f) { return f.id === state.selectedFarmId; });
        if (found) state.selectedFarmName = found.name;
      }
      syncFarmFilterUI();
      updateRailBadges(data);
    } catch (_e) {
      // Optional preload for deep-link dropdowns
    }
  }

  async function refreshActiveView() {
    try {
      if (state.activeView !== 'home') ensureFarmsMeta();
      if (state.activeView === 'home') await loadHome();
      else if (state.activeView === 'reproduction') await loadReproduction();
      else if (state.activeView === 'activity') await loadActivity();
      else if (state.activeView === 'health') await loadHealthAlerts();
      else if (state.activeView === 'herd') await loadHerd();
      else if (state.activeView === 'devices') await loadDevices();
      else if (state.activeView === 'compliance') await loadCompliance();
    } catch (_err) {
      // Surfaced in banner & toast
    }
  }

  function applyStaticTranslations() {
    document.querySelectorAll('[data-i18n]').forEach(function (el) {
      var key = el.getAttribute('data-i18n');
      if (key) el.textContent = t(key);
    });
    document.querySelectorAll('[data-i18n-aria]').forEach(function (el) {
      var key = el.getAttribute('data-i18n-aria');
      if (key) el.setAttribute('aria-label', t(key));
    });
    document.querySelectorAll('[data-i18n-placeholder]').forEach(function (el) {
      var key = el.getAttribute('data-i18n-placeholder');
      if (key) el.setAttribute('placeholder', t(key));
    });
    if (global.LucianRail) global.LucianRail.refresh();
    if (global.LucianSegmented) global.LucianSegmented.refreshAll();
  }

  function switchView(viewKey, opts) {
    state.activeView = viewKey;
    if (viewKey !== 'herd') state.activeAnimalVid = '';
    document.querySelectorAll('.tab-panel').forEach(function (p) {
      var isTarget = p.id === ('panel-' + viewKey);
      p.classList.toggle('is-active', isTarget);
      p.hidden = !isTarget;
    });
    if (!(opts && opts.skipHistory)) {
      syncUrlState(!(opts && opts.replaceHistory));
    }
    refreshActiveView();
  }

  /* ---------- Bootstrap ---------- */

  function init() {
    i18n.setLang(i18n.getLang());

    if (global.LucianThemeSwitch) global.LucianThemeSwitch.init();
    if (global.LucianToast) global.LucianToast.init();
    if (global.LucianSegmented) global.LucianSegmented.initAll();
    if (global.LucianRail) global.LucianRail.init(switchView);
    if (global.LucianSearch) {
      global.LucianSearch.init(function (picked) {
        if (picked && picked.vid) openAnimalProfile(picked.vid);
      });
    }

    if (global.LucianSegmented) global.LucianSegmented.setValue('langSeg', i18n.getLang());
    var langSeg = document.getElementById('langSeg');
    if (langSeg) {
      langSeg.addEventListener('seg-change', function (e) {
        i18n.setLang(e.detail.value);
        applyStaticTranslations();
        syncUrlState(true);
        refreshActiveView();
      });
    }

    var roleSel = document.getElementById('roleSelect');
    var railRole = document.getElementById('railRoleLabel');
    if (roleSel) {
      roleSel.value = state.role;
      if (railRole) railRole.textContent = state.role;
      roleSel.addEventListener('change', function () {
        state.role = roleSel.value;
        if (railRole) railRole.textContent = state.role;
        localStorage.setItem('datamars_role', state.role);
        resetAllPages();
        renderComplianceRateLimit();
        refreshActiveView();
      });
    }

    var refreshBtn = document.getElementById('refreshBtn');
    if (refreshBtn) refreshBtn.addEventListener('click', refreshActiveView);

    var clearFarmBtn = document.getElementById('clearFarmFilterBtn');
    if (clearFarmBtn) clearFarmBtn.addEventListener('click', function () { setFarmFilter('', ''); });

    var reproSeg = document.getElementById('reproSubSeg');
    if (reproSeg) {
      reproSeg.addEventListener('seg-change', function (e) {
        state.reproSubView = e.detail.value;
        syncUrlState(true);
        loadReproduction();
      });
    }

    var healthSeg = document.getElementById('healthInjurySeg');
    if (healthSeg) {
      healthSeg.addEventListener('seg-change', function (e) {
        state.healthInjuryFilter = e.detail.value;
        state.pages.health = 1;
        syncUrlState(false);
        loadHealthAlerts();
      });
    }
    var triageFilterSel = document.getElementById('healthTriageFilter');
    if (triageFilterSel) {
      triageFilterSel.addEventListener('change', function () {
        state.healthTriageFilter = triageFilterSel.value;
        state.pages.health = 1;
        syncUrlState(false);
        loadHealthAlerts();
      });
    }

    var actSearch = document.getElementById('activitySearchInput');
    if (actSearch) {
      actSearch.addEventListener('input', debounce(function () {
        state.activityQuery = actSearch.value;
        state.pages.activity = 1;
        syncUrlState(false);
        loadActivity();
      }, 220));
    }

    var herdSearch = document.getElementById('herdSearchInput');
    if (herdSearch) {
      herdSearch.addEventListener('input', debounce(function () {
        state.herdQuery = herdSearch.value;
        state.pages.herd = 1;
        syncUrlState(false);
        loadHerd();
      }, 220));
    }
    var herdRepro = document.getElementById('herdReproFilter');
    if (herdRepro) {
      herdRepro.addEventListener('change', function () {
        state.herdReproFilter = herdRepro.value;
        state.pages.herd = 1;
        syncUrlState(false);
        loadHerd();
      });
    }

    var tagStateSel = document.getElementById('deviceTagStateFilter');
    if (tagStateSel) {
      tagStateSel.addEventListener('change', function () {
        state.deviceTagStateFilter = tagStateSel.value;
        state.pages.tags = 1;
        syncUrlState(false);
        loadDevices();
      });
    }

    var farmMatrixSearch = document.getElementById('farmMatrixSearch');
    if (farmMatrixSearch) {
      farmMatrixSearch.addEventListener('input', debounce(function () {
        state.farmMatrixQuery = farmMatrixSearch.value;
        state.pages.farmMatrix = 1;
        renderFarmMatrix(state.farms);
      }, 180));
    }
    var farmMatrixStatusSel = document.getElementById('farmMatrixStatusFilter');
    if (farmMatrixStatusSel) {
      farmMatrixStatusSel.addEventListener('change', function () {
        state.farmMatrixStatus = farmMatrixStatusSel.value;
        state.pages.farmMatrix = 1;
        renderFarmMatrix(state.farms);
      });
    }
    var gwSearch = document.getElementById('gatewaySearchInput');
    if (gwSearch) {
      gwSearch.addEventListener('input', debounce(function () {
        state.gatewayQuery = gwSearch.value;
        state.pages.gateways = 1;
        renderGateways();
      }, 180));
    }
    var gwStatusSel = document.getElementById('gatewayStatusFilter');
    if (gwStatusSel) {
      gwStatusSel.addEventListener('change', function () {
        state.gatewayStatus = gwStatusSel.value;
        state.pages.gateways = 1;
        renderGateways();
      });
    }

    var openTicketBtn = document.getElementById('openTicketModalBtn');
    if (openTicketBtn) openTicketBtn.addEventListener('click', function () { openTicketModal(null); });

    var openEventBtn = document.getElementById('openEventBtn');
    if (openEventBtn) openEventBtn.addEventListener('click', function () { openEventModal({ type: 'INSEMINATION' }); });
    var expandActBtn = document.getElementById('expandActivityChartBtn');
    if (expandActBtn) {
      expandActBtn.addEventListener('click', function () {
        openChartZoomModal(t('activityGroupChartTitle'), function (zoomBody) {
          if (global.DatamarsCharts) {
            global.DatamarsCharts.renderActivityGroupChart(zoomBody, state.activityGroups || [], {
              rumination: t('colRumination'),
              feeding: t('colFeeding'),
              resting: t('colResting'),
              standing: t('colStanding'),
              lying: t('colLying'),
              noData: t('noData'),
              isExpanded: true
            });
          }
        });
      });
    }
    var openNoteBtn = document.getElementById('openNoteBtn');
    if (openNoteBtn) openNoteBtn.addEventListener('click', function () { openEventModal({ type: 'NOTE' }); });
    var herdAddEventBtn = document.getElementById('herdAddEventBtn');
    if (herdAddEventBtn) herdAddEventBtn.addEventListener('click', function () { openEventModal({ type: 'INSEMINATION' }); });

    ['topFarmSelect', 'reproFarmSelect', 'activityFarmSelect', 'healthFarmSelect', 'herdFarmSelect', 'deviceFarmSelect'].forEach(function (id) {
      var sel = document.getElementById(id);
      if (!sel) return;
      sel.addEventListener('change', function () {
        var opt = sel.options[sel.selectedIndex];
        state.selectedFarmId = sel.value;
        state.selectedFarmName = sel.value && opt ? opt.textContent : '';
        resetAllPages();
        syncFarmFilterUI();
        syncUrlState(true);
        refreshActiveView();
      });
    });

    var triageForm = document.getElementById('triageForm');
    if (triageForm) triageForm.addEventListener('submit', submitTriageForm);

    var ticketForm = document.getElementById('ticketForm');
    if (ticketForm) ticketForm.addEventListener('submit', submitTicketForm);

    var eventForm = document.getElementById('eventForm');
    if (eventForm) eventForm.addEventListener('submit', submitEventForm);

    document.querySelectorAll('[data-close-modal]').forEach(function (btn) {
      btn.addEventListener('click', function () { closeModal(btn.getAttribute('data-close-modal')); });
    });

    document.querySelectorAll('.modal-backdrop').forEach(function (backdrop) {
      backdrop.addEventListener('click', function (e) {
        if (e.target === backdrop) closeModal(backdrop.id);
      });
    });

    document.addEventListener('keydown', function (e) {
      var openModal = ['chartZoomModal', 'animalProfileModal', 'triageModal', 'ticketModal', 'eventModal']
        .map(function (id) { return document.getElementById(id); })
        .find(function (m) { return m && !m.hidden; });
      if (!openModal) return;

      if (e.key === 'Escape') {
        closeModal(openModal.id);
        return;
      }
      if (e.key === 'Tab') {
        var focusables = Array.prototype.slice.call(
          openModal.querySelectorAll('button:not([disabled]), input:not([type="hidden"]):not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])')
        );
        if (!focusables.length) return;
        var first = focusables[0];
        var last = focusables[focusables.length - 1];
        if (e.shiftKey && document.activeElement === first) {
          e.preventDefault();
          last.focus();
        } else if (!e.shiftKey && document.activeElement === last) {
          e.preventDefault();
          first.focus();
        }
      }
    });

    var rbacTestBtn = document.getElementById('rbacTestBtn');
    if (rbacTestBtn) {
      rbacTestBtn.addEventListener('click', async function () {
        var targetFarm = state.farms.find(function (f) { return f.id !== 'farm-09-van-chuc'; });
        var targetFarmId = targetFarm ? targetFarm.id : 'farm-04-loi-tuoi';
        try {
          await apiFetch('/api/v1/health/alerts?farm_id=' + encodeURIComponent(targetFarmId), {
            headers: {
              'X-User-Role': 'FARM_MANAGER',
              'X-User-ID': 'usr-mgr-vanchuc',
              'X-Allowed-Farms': 'farm-09-van-chuc'
            }
          });
          if (global.LucianToast) global.LucianToast.push({ kind: 'info', title: 'HTTP 200 OK', detail: state.role + ' accessed ' + targetFarmId });
        } catch (_err) {
          // 403 RFC 9457 displayed in banner & toast
        }
      });
    }

    var exportVietBtn = document.getElementById('exportVietgahpBtn');
    if (exportVietBtn) {
      exportVietBtn.addEventListener('click', async function () {
        try {
          var q = getFarmQueryParam();
          var roleMeta = ROLE_USERS[state.role] || ROLE_USERS.SYSTEM_OWNER;
          var hdrs = { 'X-User-Role': state.role, 'X-User-ID': roleMeta.userId };
          if (roleMeta.farmScope === 'ALL') {
            var list = state.farms.length ? state.farms.map(function (f) { return f.id; }) : ALL_FARM_IDS;
            hdrs['X-Allowed-Farms'] = list.join(',');
          } else if (roleMeta.farmScope) {
            hdrs['X-Allowed-Farms'] = roleMeta.farmScope;
          }
          var res = await fetch('/api/v1/reports/vietgahp' + q, { headers: hdrs });
          if (!res.ok) throw new Error('HTTP ' + res.status);
          var blob = await res.blob();
          var url = global.URL.createObjectURL(blob);
          var a = document.createElement('a');
          a.href = url;
          a.download = 'veterinary-treatment-log.csv';
          document.body.appendChild(a);
          a.click();
          document.body.removeChild(a);
          global.URL.revokeObjectURL(url);
        } catch (err) {
          showProblem({ title: t('apiErrorTitle'), status: 0, detail: String(err && err.message ? err.message : err) });
        }
      });
    }

    var testEmailBtn = document.getElementById('sendTestEmailBtn');
    if (testEmailBtn) {
      testEmailBtn.addEventListener('click', async function () {
        try {
          await apiFetch('/api/v1/notify/test-email', { method: 'POST' });
          if (global.LucianToast) global.LucianToast.push({ kind: 'ok', title: t('emailSentTitle'), detail: 'Gmail SMTP TLS' });
        } catch (_err) {
          // RFC 9457 displayed in banner & toast
        }
      });
    }

    var reloadAlertsBtn = document.getElementById('reloadAlertsBtn');
    if (reloadAlertsBtn) reloadAlertsBtn.addEventListener('click', loadHome);

    var authActionBtn = document.getElementById('authActionBtn');
    if (authActionBtn) {
      authActionBtn.title = t('logoutLabel');
      authActionBtn.setAttribute('aria-label', t('logoutLabel'));
      authActionBtn.addEventListener('click', async function () {
        try {
          await fetch('/api/v1/auth/logout', { method: 'POST', credentials: 'same-origin' });
        } catch (_e) {
          // Proceed to login even if offline
        }
        try {
          global.localStorage.removeItem('datamars_user');
        } catch (_err) {
          // ignore
        }
        global.location.assign('/login');
      });
    }

    updateTopbarOffset();
    global.addEventListener('resize', updateTopbarOffset);
    if (typeof global.ResizeObserver === 'function') {
      var topbarEl = document.querySelector('.topbar');
      if (topbarEl) {
        var ro = new global.ResizeObserver(updateTopbarOffset);
        ro.observe(topbarEl);
      }
    }

    var initialRoute = applyUrlRoute(global.location.pathname, global.location.search);
    applyStaticTranslations();
    syncFarmFilterUI();
    if (global.LucianRail) global.LucianRail.setActive(initialRoute.view, false);
    switchView(initialRoute.view, { replaceHistory: true });
    if (initialRoute.vid) {
      openAnimalProfile(initialRoute.vid, { skipHistory: true });
    }

    global.addEventListener('popstate', function () {
      closeModal('animalProfileModal', { skipHistory: true });
      var route = applyUrlRoute(global.location.pathname, global.location.search);
      applyStaticTranslations();
      syncFarmFilterUI();
      if (global.LucianRail) global.LucianRail.setActive(route.view, false);
      switchView(route.view, { skipHistory: true });
      if (route.vid) {
        openAnimalProfile(route.vid, { skipHistory: true });
      }
    });
  }

  C.openChartZoomModal = openChartZoomModal; C.openAnimalProfile = openAnimalProfile; C.openEventModal = openEventModal; C.closeModal = closeModal; C.refreshActiveView = refreshActiveView; C.switchView = switchView;
  document.addEventListener('DOMContentLoaded', init);
})(window);
