/* Datamars Livestock Multi-Farm Command Center - Main Application Logic
   Strict CSP-safe Vanilla ES6 JS · Zero inline handlers · All dynamic HTML escaped */
(function (global) {
  'use strict';

  var i18n = global.AppI18n;
  var esc = i18n.escapeHtml;
  var t = i18n.t;
  var tEnum = i18n.tEnum;
  var PAGE_SIZE = 5;
  var HEALTH_PAGE_SIZE = 4;
  var MATRIX_PAGE_SIZE = 3;
  var ALERTS_PAGE_SIZE = 3;
  var searchWarmupDone = false;

  var ALL_FARM_IDS = [
    'farm-01-pham-hoang-phuc', 'farm-02-dinh-van-tan', 'farm-03-huyenthoai',
    'farm-04-loi-tuoi', 'farm-05-quang-vinh', 'farm-06-quyet-thang',
    'farm-07-tan-bao-agtech', 'farm-08-tran-nhu-hoan', 'farm-09-van-chuc',
    'farm-10-van-hieu', 'farm-11-van-uan', 'farm-12-vh-dairyfarm'
  ];

  var ROLE_USERS = {
    SYSTEM_OWNER: { userId: 'usr-sysowner-01', label: 'SYSTEM_OWNER (All 12 Farms)', farmScope: '' },
    FARM_MANAGER: { userId: 'usr-mgr-01', label: 'FARM_MANAGER (All 12 Farms)', farmScope: 'ALL' },
    VET_BREEDER: { userId: 'usr-vet-01', label: 'VET_BREEDER (Clinical & Repro)', farmScope: 'ALL' },
    DEVICE_TECH: { userId: 'usr-tech-01', label: 'DEVICE_TECH (IoT Field Maintenance)', farmScope: 'ALL' }
  };

  var ICONS = {
    ok: '<svg viewBox="0 0 16 16" aria-hidden="true"><path d="M3.5 8.5l3 3L12.5 5"/></svg>',
    warn: '<svg viewBox="0 0 16 16" aria-hidden="true"><path d="M8 2.5l6 10.5H2zM8 6.8v2.7M8 11.2h.01"/></svg>',
    danger: '<svg viewBox="0 0 16 16" aria-hidden="true"><circle cx="8" cy="8" r="6"/><path d="M8 5v3.5M8 11h.01"/></svg>',
    info: '<svg viewBox="0 0 16 16" aria-hidden="true"><circle cx="8" cy="8" r="6"/><path d="M8 7.5v3.5M8 5.2h.01"/></svg>',
    clock: '<svg viewBox="0 0 16 16" aria-hidden="true"><circle cx="8" cy="8" r="6"/><path d="M8 4.8v3.4l2.2 1.4"/></svg>',
    minus: '<svg viewBox="0 0 16 16" aria-hidden="true"><path d="M4 8h8"/></svg>'
  };

  var state = {
    activeView: 'home',
    role: localStorage.getItem('datamars_role') || 'SYSTEM_OWNER',
    selectedFarmId: '',
    selectedFarmName: '',
    reproSubView: 'in-heat',
    healthInjuryFilter: 'all',
    healthTriageFilter: '',
    deviceTagStateFilter: '',
    activityQuery: '',
    herdQuery: '',
    herdReproFilter: '',
    farmMatrixQuery: '',
    farmMatrixStatus: '',
    gatewayQuery: '',
    gatewayStatus: '',
    activeAnimalVid: '',
    pages: {
      heats: 1,
      reproIssues: 1,
      activity: 1,
      health: 1,
      herd: 1,
      tags: 1,
      tickets: 1,
      auditLogs: 1,
      farmMatrix: 1,
      gateways: 1,
      readers: 1,
      alerts: 1
    },
    meta: {
      heats: null,
      reproIssues: null,
      activity: null,
      health: null,
      herd: null,
      tags: null,
      tickets: null,
      auditLogs: null
    },
    farms: [],
    overview: null,
    heats: [],
    reproIssues: [],
    activityRows: [],
    activityGroups: [],
    healthAlerts: [],
    herdRows: [],
    herdSummary: {},
    gateways: [],
    tags: [],
    readers: [],
    tickets: [],
    events: [],
    auditLogs: [],
    rateLimit: {
      limit: '—',
      remaining: '—',
      reset: '—',
      lastStatus: '—',
      lastAt: '—',
      requestId: '—'
    },
    metrics: null,
    lastFocusedEl: null
  };

  if (!ROLE_USERS[state.role]) state.role = 'SYSTEM_OWNER';

  /* ---------- API Client ---------- */

  function extractArray(data, key) {
    if (Array.isArray(data)) return data;
    if (data && Array.isArray(data[key])) return data[key];
    if (data && Array.isArray(data.items)) return data.items;
    return [];
  }

  function updateRateLimitFromHeaders(res) {
    var limit = res.headers.get('RateLimit-Limit') || res.headers.get('X-RateLimit-Limit');
    var remaining = res.headers.get('RateLimit-Remaining') || res.headers.get('X-RateLimit-Remaining');
    var reset = res.headers.get('RateLimit-Reset') || res.headers.get('Retry-After');
    var reqId = res.headers.get('X-Request-ID');
    if (limit !== null) state.rateLimit.limit = limit;
    if (remaining !== null) state.rateLimit.remaining = remaining;
    if (reset !== null) state.rateLimit.reset = reset;
    if (reqId !== null) state.rateLimit.requestId = reqId;
    state.rateLimit.lastStatus = String(res.status);
    state.rateLimit.lastAt = new Date().toISOString();
  }

  async function apiFetch(path, options) {
    var opts = options || {};
    var roleMeta = ROLE_USERS[state.role] || ROLE_USERS.SYSTEM_OWNER;
    var headers = Object.assign({
      Accept: 'application/json',
      'X-User-Role': state.role,
      'X-User-ID': roleMeta.userId
    }, opts.headers || {});

    if (roleMeta.farmScope === 'ALL') {
      var list = state.farms.length ? state.farms.map(function (f) { return f.id; }) : ALL_FARM_IDS;
      headers['X-Allowed-Farms'] = list.join(',');
    } else if (roleMeta.farmScope) {
      headers['X-Allowed-Farms'] = roleMeta.farmScope;
    }
    if (opts.body && !headers['Content-Type']) {
      headers['Content-Type'] = 'application/json';
    }

    var res;
    try {
      res = await fetch(path, {
        method: opts.method || 'GET',
        headers: headers,
        body: opts.body ? JSON.stringify(opts.body) : undefined
      });
    } catch (_netErr) {
      var problem = {
        type: 'about:blank',
        title: t('networkErrorTitle'),
        status: 0,
        detail: t('networkErrorDetail'),
        instance: path
      };
      showProblem(problem);
      throw problem;
    }

    updateRateLimitFromHeaders(res);

    var json = null;
    try { json = await res.json(); } catch (_e) { json = null; }

    if (!res.ok) {
      if (res.status === 401 && global.location && global.location.pathname.indexOf('/login') !== 0) {
        var nextPath = (global.location.pathname || '/') + (global.location.search || '');
        global.location.assign('/login?next=' + encodeURIComponent(nextPath));
        throw { status: 401, title: 'Unauthorized', detail: 'Session expired' };
      }
      var errProblem = (json && typeof json === 'object') ? {
        type: json.type || 'about:blank',
        title: json.title || ('HTTP ' + res.status),
        status: json.status || res.status,
        detail: json.detail || res.statusText,
        instance: json.instance || path
      } : {
        type: 'about:blank',
        title: 'HTTP ' + res.status,
        status: res.status,
        detail: res.statusText || 'Request rejected',
        instance: path
      };
      if (!opts.silentError) {
        showProblem(errProblem);
        if (global.LucianToast) {
          global.LucianToast.push({
            kind: 'err',
            title: errProblem.status + ' · ' + errProblem.title,
            detail: errProblem.detail
          });
        }
      }
      throw errProblem;
    }

    clearProblem();
    return json;
  }

  function showProblem(problem) {
    var banner = document.getElementById('problemBanner');
    if (!banner) return;
    banner.hidden = false;
    banner.innerHTML =
      '<div>' +
        '<h3>' + esc(t('apiErrorTitle')) + ' · ' + esc(problem.status) + ' ' + esc(problem.title) + '</h3>' +
        '<p>' + esc(problem.detail) + '</p>' +
        '<div class="problem-meta">' + esc(problem.type) + (problem.instance ? ' · ' + esc(problem.instance) : '') + '</div>' +
      '</div>' +
      '<button type="button" class="btn btn-sm" id="dismissProblemBtn">' + esc(t('cancelBtn')) + '</button>';

    var dismiss = document.getElementById('dismissProblemBtn');
    if (dismiss) dismiss.addEventListener('click', clearProblem);
    renderComplianceRateLimit();
  }

  function clearProblem() {
    var banner = document.getElementById('problemBanner');
    if (banner) {
      banner.hidden = true;
      banner.innerHTML = '';
    }
  }

  /* ---------- UI Helpers ---------- */

  function makePill(tone, iconKey, text) {
    return '<span class="pill pill-' + esc(tone) + '">' + (ICONS[iconKey] || '') + '<span>' + esc(text) + '</span></span>';
  }

  function vidButton(vid) {
    return '<button type="button" class="vid-link-btn" data-animal-vid="' + esc(vid) + '" title="360° Cow & Collar Profile">' + esc(vid) + '</button>';
  }

  function bindAnimalProfileLinks(root) {
    if (!root) return;
    root.querySelectorAll('[data-animal-vid]').forEach(function (btn) {
      btn.addEventListener('click', function () {
        var vid = btn.getAttribute('data-animal-vid');
        if (vid) openAnimalProfile(vid);
      });
    });
  }

  function urgencyPill(u) {
    if (u === 'CRITICAL') return makePill('danger', 'danger', tEnum(u));
    if (u === 'OPTIMAL') return makePill('ok', 'ok', tEnum(u));
    if (u === 'INSEMINATED') return makePill('info', 'info', tEnum(u));
    return makePill('neutral', 'clock', tEnum(u));
  }

  function triagePill(st) {
    if (st === 'NEW') return makePill('danger', 'danger', tEnum(st));
    if (st === 'INVESTIGATING') return makePill('warn', 'warn', tEnum(st));
    if (st === 'TREATING') return makePill('info', 'clock', tEnum(st));
    return makePill('ok', 'ok', tEnum(st));
  }

  function tagStatePill(st) {
    if (st === 'OK') return makePill('ok', 'ok', tEnum(st));
    if (st === 'Active Tag is off animal') return makePill('danger', 'danger', tEnum(st));
    if (st === 'Offline') return makePill('warn', 'warn', tEnum(st));
    if (st === 'Not paired') return makePill('neutral', 'minus', tEnum(st));
    return makePill('info', 'info', tEnum(st));
  }

  function behaviorPill(b) {
    var tone = b.state === 'Abnormal' ? 'danger' : b.state === 'Recovered' ? 'ok' : 'neutral';
    var icon = b.state === 'Abnormal' ? 'danger' : b.state === 'Recovered' ? 'ok' : 'minus';
    return makePill(tone, icon, tEnum(b.name) + ': ' + tEnum(b.state));
  }

  function ticketStatusPill(st) {
    if (st === 'OPEN') return makePill('danger', 'danger', tEnum(st));
    if (st === 'IN_PROGRESS') return makePill('warn', 'clock', tEnum(st));
    return makePill('ok', 'ok', tEnum(st));
  }

  function getFarmQueryParam() {
    return state.selectedFarmId ? ('?farm_id=' + encodeURIComponent(state.selectedFarmId)) : '';
  }

  function updateTopbarOffset() {
    var topbar = document.querySelector('.topbar');
    if (!topbar) return;
    var rect = topbar.getBoundingClientRect();
    var offset = Math.max(86, Math.ceil(rect.height + 24));
    document.documentElement.style.setProperty('--topbar-offset', offset + 'px');
  }

  function paginateClientList(items, page, pageSize) {
    var list = Array.isArray(items) ? items : [];
    var ps = pageSize || MATRIX_PAGE_SIZE;
    var total = list.length;
    var totalPages = total ? Math.ceil(total / ps) : 1;
    var safePage = Math.max(1, Math.min(page || 1, totalPages));
    var startIdx = (safePage - 1) * ps;
    return {
      items: list.slice(startIdx, startIdx + ps),
      meta: {
        page: safePage,
        page_size: ps,
        total_items: total,
        total_pages: totalPages
      }
    };
  }

  function buildQueryString(params) {
    var parts = [];
    Object.keys(params || {}).forEach(function (k) {
      var val = params[k];
      if (val !== undefined && val !== null && String(val) !== '') {
        parts.push(encodeURIComponent(k) + '=' + encodeURIComponent(String(val)));
      }
    });
    return parts.length ? ('?' + parts.join('&')) : '';
  }

  function debounce(fn, delayMs) {
    var timer = null;
    return function () {
      var args = arguments;
      var ctx = this;
      if (timer) clearTimeout(timer);
      timer = setTimeout(function () {
        timer = null;
        fn.apply(ctx, args);
      }, delayMs || 220);
    };
  }

  function resetAllPages() {
    Object.keys(state.pages).forEach(function (k) {
      state.pages[k] = 1;
    });
  }

  function getPaginationKeyForView(viewKey) {
    if (viewKey === 'reproduction') {
      return state.reproSubView === 'issues' ? 'reproIssues' : 'heats';
    }
    if (viewKey === 'activity') return 'activity';
    if (viewKey === 'health') return 'health';
    if (viewKey === 'herd') return 'herd';
    if (viewKey === 'devices') return 'tags';
    if (viewKey === 'compliance') return 'auditLogs';
    return null;
  }

  function renderPaginationBar(meta, targetKey) {
    if (!meta || !meta.total_items) return '';
    var page = meta.page || 1;
    var ps = meta.page_size || PAGE_SIZE;
    var total = meta.total_items;
    var totalPages = Math.max(1, meta.total_pages || 1);
    var start = (page - 1) * ps + 1;
    var end = Math.min(total, page * ps);
    return '<div class="pagination-bar" data-pg-key="' + esc(targetKey) + '">' +
      '<span>' + esc(t('showingItems')) + ' <strong>' + esc(start) + '–' + esc(end) + '</strong> ' + esc(t('ofTotal')) + ' <strong>' + esc(total) + '</strong> · ' + esc(t('pageLabel')) + ' <strong>' + esc(page) + '/' + esc(totalPages) + '</strong></span>' +
      '<div class="pagination-controls">' +
        '<button type="button" class="pagination-btn" data-page="' + esc(page - 1) + '"' + (page <= 1 ? ' disabled' : '') + '>&lsaquo; ' + esc(t('prevPage')) + '</button>' +
        '<button type="button" class="pagination-btn" data-page="' + esc(page + 1) + '"' + (page >= totalPages ? ' disabled' : '') + '>' + esc(t('nextPage')) + ' &rsaquo;</button>' +
      '</div>' +
    '</div>';
  }

  function bindPaginationBar(container, onPageChange) {
    if (!container || typeof onPageChange !== 'function') return;
    container.querySelectorAll('.pagination-btn[data-page]').forEach(function (btn) {
      btn.addEventListener('click', function () {
        var nextPage = parseInt(btn.getAttribute('data-page'), 10);
        if (!Number.isNaN(nextPage) && nextPage >= 1) {
          onPageChange(nextPage);
        }
      });
    });
  }

  function langUrlCode() {
    return i18n.getLang() === 'en-GB' ? 'en' : 'vi';
  }

  function buildAppUrl() {
    var path = '/' + langUrlCode();
    if (state.selectedFarmId) {
      path += '/farms/' + encodeURIComponent(state.selectedFarmId);
    } else if (state.activeView === 'home' && !state.activeAnimalVid) {
      path += '/farms';
    }

    if (state.activeAnimalVid) {
      path += '/herd/animals/' + encodeURIComponent(state.activeAnimalVid);
    } else if (state.activeView === 'reproduction') {
      path += '/reproduction/' + (state.reproSubView === 'issues' ? 'issues' : 'heats');
    } else if (['activity', 'health', 'herd', 'devices', 'compliance'].indexOf(state.activeView) !== -1) {
      path += '/' + state.activeView;
    }

    var qp = new URLSearchParams();
    if (!state.activeAnimalVid) {
      var pgKey = getPaginationKeyForView(state.activeView);
      if (pgKey) {
        var viewSize = state.activeView === 'health' ? HEALTH_PAGE_SIZE : PAGE_SIZE;
        qp.set('page', String(state.pages[pgKey] || 1));
        qp.set('page_size', String(viewSize));
      }
      if (state.activeView === 'activity' && state.activityQuery) {
        qp.set('q', state.activityQuery);
      }
      if (state.activeView === 'health') {
        if (state.healthInjuryFilter === 'injury') qp.set('suspected_injury', 'true');
        if (state.healthTriageFilter) qp.set('triage_state', state.healthTriageFilter);
      }
      if (state.activeView === 'herd') {
        if (state.herdQuery) qp.set('q', state.herdQuery);
        if (state.herdReproFilter) qp.set('repro_status', state.herdReproFilter);
      }
      if (state.activeView === 'devices' && state.deviceTagStateFilter) {
        qp.set('state', state.deviceTagStateFilter);
      }
    }
    var qs = qp.toString();
    return path + (qs ? ('?' + qs) : '');
  }

  function syncUrlState(push) {
    if (!global.history || typeof global.history.pushState !== 'function') return;
    var nextUrl = buildAppUrl();
    var currentUrl = global.location.pathname + global.location.search;
    if (nextUrl === currentUrl) return;
    if (push === false) {
      global.history.replaceState({ view: state.activeView, farmId: state.selectedFarmId, vid: state.activeAnimalVid }, '', nextUrl);
    } else {
      global.history.pushState({ view: state.activeView, farmId: state.selectedFarmId, vid: state.activeAnimalVid }, '', nextUrl);
    }
  }

  function applyUrlRoute(pathname, search) {
    var cleanPath = String(pathname || '/');
    var m = cleanPath.match(/^\/(vi|en)(?:\/(.*))?$/i);
    var remainder = cleanPath.replace(/^\/+/, '');
    if (m) {
      var targetLang = m[1].toLowerCase() === 'en' ? 'en-GB' : 'vi-VN';
      i18n.setLang(targetLang);
      if (global.LucianSegmented) global.LucianSegmented.setValue('langSeg', targetLang);
      remainder = m[2] || '';
    }

    var segs = remainder.split('/').filter(Boolean);
    state.selectedFarmId = '';
    state.selectedFarmName = '';
    state.activeAnimalVid = '';
    state.activeView = 'home';

    if (segs[0] === 'farms') {
      if (segs[1]) {
        state.selectedFarmId = decodeURIComponent(segs[1]);
        var foundFarm = state.farms.find(function (f) { return f.id === state.selectedFarmId; });
        state.selectedFarmName = foundFarm ? foundFarm.name : state.selectedFarmId;
        segs = segs.slice(2);
      } else {
        segs = segs.slice(1);
      }
    }

    if (!segs.length) {
      state.activeView = 'home';
    } else if (segs[0] === 'reproduction') {
      state.activeView = 'reproduction';
      state.reproSubView = segs[1] === 'issues' ? 'issues' : 'in-heat';
      if (global.LucianSegmented) global.LucianSegmented.setValue('reproSubSeg', state.reproSubView);
    } else if (segs[0] === 'herd') {
      state.activeView = 'herd';
      if (segs[1] === 'animals' && segs[2]) {
        state.activeAnimalVid = decodeURIComponent(segs[2]);
      }
    } else if (segs[0] === 'animals' && segs[1]) {
      state.activeView = 'herd';
      state.activeAnimalVid = decodeURIComponent(segs[1]);
    } else if (['activity', 'health', 'devices', 'compliance'].indexOf(segs[0]) !== -1) {
      state.activeView = segs[0];
    }

    var qp = new URLSearchParams(search || '');
    var pageNum = parseInt(qp.get('page'), 10);
    var pgKey = getPaginationKeyForView(state.activeView);
    if (pgKey && !Number.isNaN(pageNum) && pageNum >= 1) {
      state.pages[pgKey] = pageNum;
    }

    if (state.activeView === 'activity') {
      state.activityQuery = qp.get('q') || '';
      var actIn = document.getElementById('activitySearchInput');
      if (actIn) actIn.value = state.activityQuery;
    } else if (state.activeView === 'health') {
      state.healthInjuryFilter = qp.get('suspected_injury') === 'true' ? 'injury' : 'all';
      state.healthTriageFilter = qp.get('triage_state') || '';
      if (global.LucianSegmented) global.LucianSegmented.setValue('healthInjurySeg', state.healthInjuryFilter);
      var triageSel = document.getElementById('healthTriageFilter');
      if (triageSel) triageSel.value = state.healthTriageFilter;
    } else if (state.activeView === 'herd') {
      state.herdQuery = qp.get('q') || '';
      state.herdReproFilter = qp.get('repro_status') || '';
      var herdIn = document.getElementById('herdSearchInput');
      if (herdIn) herdIn.value = state.herdQuery;
      var herdSel = document.getElementById('herdReproFilter');
      if (herdSel) herdSel.value = state.herdReproFilter;
    } else if (state.activeView === 'devices') {
      state.deviceTagStateFilter = qp.get('state') || '';
      var tagSel = document.getElementById('deviceTagStateFilter');
      if (tagSel) tagSel.value = state.deviceTagStateFilter;
    }

    return { view: state.activeView, vid: state.activeAnimalVid };
  }

  function setFarmFilter(farmId, farmName) {
    if (farmId && state.selectedFarmId === farmId) {
      state.selectedFarmId = '';
      state.selectedFarmName = '';
    } else {
      state.selectedFarmId = farmId || '';
      state.selectedFarmName = farmName || farmId || '';
    }
    resetAllPages();
    syncFarmFilterUI();
    syncUrlState(true);
    refreshActiveView();
  }

  function syncFarmFilterUI() {
    var banner = document.getElementById('farmFilterBanner');
    var label = document.getElementById('farmFilterName');
    if (banner && label) {
      banner.hidden = !state.selectedFarmId;
      label.textContent = state.selectedFarmName || state.selectedFarmId;
    }

    var optionsHtml = '<option value="">' + esc(t('filterAllFarms')) + '</option>' +
      state.farms.map(function (f) {
        return '<option value="' + esc(f.id) + '">' + esc(f.name) + '</option>';
      }).join('');

    ['topFarmSelect', 'reproFarmSelect', 'activityFarmSelect', 'healthFarmSelect', 'herdFarmSelect', 'deviceFarmSelect', 'ticketFarmSelect', 'eventFarmSelect'].forEach(function (id) {
      var sel = document.getElementById(id);
      if (!sel) return;
      if (id === 'ticketFarmSelect' || id === 'eventFarmSelect') {
        sel.innerHTML = state.farms.map(function (f) {
          return '<option value="' + esc(f.id) + '">' + esc(f.name) + '</option>';
        }).join('');
        if (state.selectedFarmId) sel.value = state.selectedFarmId;
      } else {
        sel.innerHTML = optionsHtml;
        sel.value = state.selectedFarmId;
      }
    });
  }

  function shortFarmCode(name) {
    return String(name || '')
      .replace(/^VN\s*-\s*/i, '')
      .replace(/^VN-/i, '')
      .replace(/\s+FARM$/i, '')
      .slice(0, 9);
  }

  function refreshGlobalSearchIndex() {
    if (!global.LucianSearch) return;
    var byVid = {};
    var addItem = function (vid, eid, tagId, farmName, meta, badge) {
      if (!vid || byVid[vid]) return;
      byVid[vid] = { vid: vid, eid: eid || '', tagId: tagId || '', farmName: farmName || '', meta: meta || farmName, badge: badge };
    };
    state.healthAlerts.forEach(function (a) {
      addItem(a.vid, a.eid, a.active_tag_id, a.farm_name, a.farm_name + ' · Health ' + a.health_index_pct + '%', 'HL');
    });
    state.heats.forEach(function (h) {
      addItem(h.vid, h.eid, '', h.farm_name, h.farm_name + ' · In heat (' + h.remaining_hours.toFixed(1) + 'h)', 'HT');
    });
    state.reproIssues.forEach(function (r) {
      addItem(r.vid, r.eid, '', r.farm_name, r.farm_name + ' · ' + r.issue_type, 'RP');
    });
    state.herdRows.forEach(function (c) {
      addItem(c.vid, c.eid, c.active_tag_id, c.farm_name, c.farm_name + ' · ' + c.group + ' (' + c.reproductive_status + ')', 'CW');
    });
    state.tags.forEach(function (tg) {
      if (tg.animal_vid) addItem(tg.animal_vid, tg.animal_eid, tg.id, tg.farm_name, tg.farm_name + ' · ' + tg.state, 'TG');
    });
    global.LucianSearch.setItems(Object.keys(byVid).map(function (k) { return byVid[k]; }));
  }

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
          openChartZoomModal('12-Farm Comparison · Telemetry & Alerts', function (zoomBody) {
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
          switchView('devices');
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
      closeModal('triageModal');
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
      closeModal('ticketModal');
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

  document.addEventListener('DOMContentLoaded', init);
})(window);
