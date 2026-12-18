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
    if (global.AppCtx && global.AppCtx.renderComplianceRateLimit) global.AppCtx.renderComplianceRateLimit();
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
    if (global.AppCtx && global.AppCtx.refreshActiveView) global.AppCtx.refreshActiveView();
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

  global.AppCtx = {
    i18n: i18n, esc: esc, t: t, tEnum: tEnum,
    PAGE_SIZE: PAGE_SIZE, HEALTH_PAGE_SIZE: HEALTH_PAGE_SIZE, MATRIX_PAGE_SIZE: MATRIX_PAGE_SIZE, ALERTS_PAGE_SIZE: ALERTS_PAGE_SIZE,
    ALL_FARM_IDS: ALL_FARM_IDS, ROLE_USERS: ROLE_USERS, ICONS: ICONS, state: state,
    extractArray: extractArray, updateRateLimitFromHeaders: updateRateLimitFromHeaders, apiFetch: apiFetch,
    showProblem: showProblem, clearProblem: clearProblem,
    makePill: makePill, vidButton: vidButton, bindAnimalProfileLinks: bindAnimalProfileLinks,
    urgencyPill: urgencyPill, triagePill: triagePill, tagStatePill: tagStatePill, behaviorPill: behaviorPill, ticketStatusPill: ticketStatusPill,
    getFarmQueryParam: getFarmQueryParam, updateTopbarOffset: updateTopbarOffset, paginateClientList: paginateClientList,
    buildQueryString: buildQueryString, debounce: debounce, resetAllPages: resetAllPages,
    getPaginationKeyForView: getPaginationKeyForView, renderPaginationBar: renderPaginationBar, bindPaginationBar: bindPaginationBar,
    langUrlCode: langUrlCode, buildAppUrl: buildAppUrl, syncUrlState: syncUrlState, applyUrlRoute: applyUrlRoute,
    setFarmFilter: setFarmFilter, syncFarmFilterUI: syncFarmFilterUI, shortFarmCode: shortFarmCode, refreshGlobalSearchIndex: refreshGlobalSearchIndex
  };
})(window);