/* Datamars Livestock Scientific SVG Chart Suite (Strict CSP-safe, zero dependencies)
   - 6-bar Health Index with 0/50/100% reference lines & -5h..Now axis
   - Activity Group Bar Chart with physiological bovine targets (480m rumination, 300m feeding)
   - 7-Day Collar Telemetry Small Multiples (3 independent Y-scale panels: Battery %, Temp °C, RSSI dBm) */
(function (global) {
  'use strict';

  function esc(v) {
    return String(v === null || v === undefined ? '' : v)
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;');
  }

  /* 1. Datamars-style 6-bar vertical color-coded Health Index chart with 0/50/100% guides */
  function renderHealth6hBars(history6h, trend6h) {
    var pts = Array.isArray(history6h) && history6h.length ? history6h.slice(-6) : [0, 0, 0, 0, 0, 0];
    while (pts.length < 6) pts.unshift(pts[0] || 0);

    var w = 156;
    var h = 58;
    var padL = 22;
    var padB = 14;
    var padT = 5;
    var plotH = h - padB - padT;
    var barW = 14;
    var gap = 6;

    var guides = [0, 50, 100].map(function (pct) {
      var y = (padT + plotH * (1 - pct / 100)).toFixed(1);
      return '<line x1="' + padL + '" y1="' + y + '" x2="' + (w - 2) + '" y2="' + y + '" stroke="var(--border-subtle)" stroke-dasharray="' + (pct === 0 ? '0' : '2 2') + '"/>' +
        '<text x="' + (padL - 3) + '" y="' + (Number(y) + 3) + '" text-anchor="end" class="svg-mini-txt">' + pct + '</text>';
    }).join('');

    var barsSvg = pts.map(function (val, idx) {
      var clamped = Math.max(0, Math.min(100, Number(val) || 0));
      var bh = Math.max(3, Math.round((clamped / 100) * plotH));
      var x = padL + 4 + idx * (barW + gap);
      var y = padT + plotH - bh;
      var color = clamped >= 70 ? 'var(--status-ok)' : clamped >= 40 ? 'var(--status-warn)' : 'var(--status-danger)';
      var hrLabel = idx === 5 ? 'Now' : ('-' + (5 - idx) + 'h');
      return '<rect x="' + x + '" y="' + y + '" width="' + barW + '" height="' + bh + '" rx="3" fill="' + color + '"><title>' + hrLabel + ': ' + clamped + '%</title></rect>' +
        '<text x="' + (x + barW / 2) + '" y="' + (h - 2) + '" text-anchor="middle" class="svg-mini-txt">' + hrLabel + '</text>';
    }).join('');

    var trendGlyph = trend6h === 'Decreasing' ? '↓' : trend6h === 'Increasing' ? '↑' : '=';
    return (
      '<div class="dm-health-6h">' +
        '<svg class="dm-health-bars-svg" viewBox="0 0 ' + w + ' ' + h + '" role="img" aria-label="6h Health Index bars (%): ' + esc(pts.join(', ')) + '">' +
          guides + barsSvg +
        '</svg>' +
        '<span class="dm-trend-glyph" title="Trend: ' + esc(trend6h) + '" aria-label="Trend ' + esc(trend6h) + '">' + trendGlyph + '</span>' +
      '</div>'
    );
  }

  /* 2. Visual Dual-Track AI Window mini-diagram & Heat Intensity indicator */
  function renderHeatWindowBar(remainingHours, intensityPct, isInseminated) {
    var rem = Math.max(0, Math.min(24, Number(remainingHours) || 0));
    var inten = Math.max(0, Math.min(100, Number(intensityPct) || 0));
    var progRatio = isInseminated ? 0.72 : Math.max(0.08, Math.min(0.95, 1 - rem / 24));
    var mx = Math.round(4 + progRatio * 96);
    var svg =
      '<svg width="104" height="26" viewBox="0 0 104 26" role="img" aria-label="AI Window Intensity ' + esc(inten) + '%">' +
        '<rect x="4" y="4" width="96" height="5" rx="2" fill="#9ac44d"/>' +
        '<rect x="38" y="3" width="46" height="7" rx="2" fill="#568222"/>' +
        '<rect x="54" y="15" width="46" height="5" rx="2" fill="#db7898"/>' +
        '<rect x="70" y="14" width="30" height="7" rx="2" fill="#c73a6f"/>' +
        '<line x1="' + mx + '" y1="1" x2="' + mx + '" y2="24" stroke="#111827" stroke-width="1.8"/>' +
        '<polygon points="' + (mx - 3) + ',22 ' + (mx + 3) + ',22 ' + mx + ',26" fill="#111827"/>' +
      '</svg>';
    return (
      '<div class="dm-meter-stack" title="Conventional & Sexed Semen AI Window · Intensity ' + esc(inten) + '%">' +
        svg +
        '<div class="dm-meter-meta"><span>Intensity ' + esc(inten) + '%</span></div>' +
      '</div>'
    );
  }

  function hydrateMeters(root) {
    if (!root) return;
    root.querySelectorAll('.dm-meter-fill').forEach(function (el) {
      el.style.width = (el.getAttribute('data-w') || '0') + '%';
      el.style.background = el.getAttribute('data-c') || 'var(--brand-primary)';
    });
  }

  /* 3. Grouped SVG Bar Chart for Activity with Physiological Target Thresholds */
  function renderActivityGroupChart(container, groups, labels) {
    if (!container) return;
    if (!Array.isArray(groups) || !groups.length) {
      container.innerHTML = '<div class="empty-state">' + esc((labels && labels.noData) || 'No activity data') + '</div>';
      return;
    }

    var metrics = [
      { key: 'avg_rumination_min', name: (labels && labels.rumination) || 'Rumination', color: '#0f52ba' },
      { key: 'avg_feeding_min', name: (labels && labels.feeding) || 'Feeding', color: '#0c7a58' },
      { key: 'avg_resting_min', name: (labels && labels.resting) || 'Resting', color: '#007a78' },
      { key: 'avg_standing_min', name: (labels && labels.standing) || 'Standing', color: '#d97706' },
      { key: 'avg_lying_min', name: (labels && labels.lying) || 'Lying', color: '#6366f1' }
    ];

    var maxVal = 720;
    groups.forEach(function (g) {
      metrics.forEach(function (m) {
        if ((g[m.key] || 0) > maxVal) maxVal = Math.ceil((g[m.key] || 0) / 100) * 100;
      });
    });

    var W = (labels && labels.isExpanded) ? 840 : 680;
    var H = (labels && labels.isExpanded) ? 310 : 260;
    var padL = 52;
    var padR = 16;
    var padT = 22;
    var padB = 34;
    var plotW = W - padL - padR;
    var plotH = H - padT - padB;
    var groupW = plotW / groups.length;
    var barGap = 4;
    var barW = Math.min(24, Math.max(10, (groupW - 24 - barGap * (metrics.length - 1)) / metrics.length));

    var gridSvg = [0, 0.25, 0.5, 0.75, 1].map(function (frac) {
      var y = (padT + plotH * (1 - frac)).toFixed(1);
      var val = Math.round(maxVal * frac);
      return '<line x1="' + padL + '" y1="' + y + '" x2="' + (W - padR) + '" y2="' + y + '" stroke="var(--border-subtle)" stroke-dasharray="3 3"/>' +
        '<text x="' + (padL - 6) + '" y="' + (Number(y) + 4) + '" text-anchor="end" class="svg-axis-txt">' + val + 'm</text>';
    }).join('');

    // Physiological target reference lines: 480m rumination, 300m feeding.
    var yRumTarget = (padT + plotH * (1 - 480 / maxVal)).toFixed(1);
    var yFeedTarget = (padT + plotH * (1 - 300 / maxVal)).toFixed(1);
    var targetsSvg =
      '<line x1="' + padL + '" y1="' + yRumTarget + '" x2="' + (W - padR) + '" y2="' + yRumTarget + '" stroke="#0f52ba" stroke-width="1.2" stroke-dasharray="5 4" opacity="0.65"/>' +
      '<text x="' + (W - padR) + '" y="' + (Number(yRumTarget) - 4) + '" text-anchor="end" class="svg-mini-txt">Target Rum 480m</text>' +
      '<line x1="' + padL + '" y1="' + yFeedTarget + '" x2="' + (W - padR) + '" y2="' + yFeedTarget + '" stroke="#0c7a58" stroke-width="1.2" stroke-dasharray="5 4" opacity="0.65"/>' +
      '<text x="' + (W - padR) + '" y="' + (Number(yFeedTarget) - 4) + '" text-anchor="end" class="svg-mini-txt">Target Feed 300m</text>';

    var barsSvg = groups.map(function (g, gi) {
      var totalBarsW = metrics.length * barW + (metrics.length - 1) * barGap;
      var startX = padL + gi * groupW + (groupW - totalBarsW) / 2;
      var gBars = metrics.map(function (m, mi) {
        var val = Math.round(Number(g[m.key]) || 0);
        var pct24 = ((val / 1440) * 100).toFixed(1);
        var bh = Math.max(2, (val / maxVal) * plotH);
        var x = (startX + mi * (barW + barGap)).toFixed(1);
        var y = (padT + plotH - bh).toFixed(1);
        var tip = g.group + ' (' + g.animal_count + ' cows) · ' + m.name + ': ' + val + ' min/d (' + pct24 + '% of 24h)';
        return '<rect class="svg-bar-hover" x="' + x + '" y="' + y + '" width="' + barW.toFixed(1) + '" height="' + bh.toFixed(1) + '" rx="4" fill="' + m.color + '" data-tip="' + esc(tip) + '" tabindex="0"><title>' + esc(tip) + '</title></rect>';
      }).join('');
      var cx = (padL + gi * groupW + groupW / 2).toFixed(1);
      return gBars + '<text x="' + cx + '" y="' + (H - 10) + '" text-anchor="middle" class="svg-label-txt">' + esc(g.group) + ' (n=' + g.animal_count + ')</text>';
    }).join('');

    var legendHtml = metrics.map(function (m) {
      return '<span class="chart-legend-item"><i class="chart-dot" data-c="' + m.color + '"></i>' + esc(m.name) + '</span>';
    }).join('');

    container.innerHTML =
      '<div class="chart-header-row">' +
        '<div class="chart-legend">' + legendHtml + '</div>' +
        '<div class="chart-live-readout mono" aria-live="polite">Unit: min/day (24h = 1,440m)</div>' +
      '</div>' +
      '<svg class="dm-svg-chart" viewBox="0 0 ' + W + ' ' + H + '" role="img" aria-label="Herd group activity bar chart in minutes per day">' +
        gridSvg + targetsSvg + barsSvg +
      '</svg>';

    container.querySelectorAll('.chart-dot').forEach(function (d) {
      d.style.background = d.getAttribute('data-c');
    });

    var readout = container.querySelector('.chart-live-readout');
    container.querySelectorAll('.svg-bar-hover').forEach(function (rect) {
      var show = function () { if (readout) readout.textContent = rect.getAttribute('data-tip') || ''; };
      rect.addEventListener('pointerenter', show);
      rect.addEventListener('focus', show);
    });
  }

  /* 4. 7-Day Collar Telemetry Small Multiples (3 synchronized independent-scale SVG panels) */
  function renderTelemetry7dChart(container, points, opts) {
    if (!container) return;
    if (!Array.isArray(points) || !points.length) {
      container.innerHTML = '<div class="empty-state">No 7-day telemetry available.</div>';
      return;
    }

    var isExpanded = Boolean(opts && opts.isExpanded);
    var expandLabel = (opts && opts.expandLabel) || '⤢ Phóng to';
    var panels = [
      {
        title: 'Battery Remaining (%)',
        key: 'battery_pct',
        unit: '%',
        dec: 1,
        min: 0,
        max: 100,
        color: '#0f52ba',
        warnLine: 20,
        warnLabel: 'Low <20%'
      },
      {
        title: 'Collar Temperature (°C)',
        key: 'temperature_c',
        unit: '°C',
        dec: 1,
        min: 36,
        max: 41,
        color: '#d97706',
        bandMin: 38.0,
        bandMax: 39.3,
        bandLabel: 'Normal 38.0–39.3°C'
      },
      {
        title: 'Signal Strength RSSI (dBm)',
        key: 'rssi_dbm',
        unit: ' dBm',
        dec: 0,
        min: -110,
        max: -50,
        color: '#0c7a58',
        warnLine: -85,
        warnLabel: 'Weak <-85 dBm'
      }
    ];

    var W = isExpanded ? 780 : 540;
    var H = isExpanded ? 132 : 104;
    var padL = 46;
    var padR = 16;
    var padT = 12;
    var padB = 22;
    var plotW = W - padL - padR;
    var plotH = H - padT - padB;
    var n = points.length;

    function xAt(i) {
      return n === 1 ? padL + plotW / 2 : padL + (i / (n - 1)) * plotW;
    }

    var lastPt = points[n - 1];
    var defaultSummary = lastPt.day_label + ': Batt ' + Number(lastPt.battery_pct).toFixed(1) + '% · Temp ' +
      Number(lastPt.temperature_c).toFixed(1) + '°C · RSSI ' + Number(lastPt.rssi_dbm).toFixed(0) + ' dBm';

    var panelsHtml = panels.map(function (cfg) {
      function yAt(v) {
        var clamped = Math.max(cfg.min, Math.min(cfg.max, v));
        return padT + plotH * (1 - (clamped - cfg.min) / (cfg.max - cfg.min));
      }

      var bandSvg = '';
      if (cfg.bandMin !== undefined && cfg.bandMax !== undefined) {
        var yTop = yAt(cfg.bandMax);
        var yBot = yAt(cfg.bandMin);
        bandSvg = '<rect x="' + padL + '" y="' + yTop.toFixed(1) + '" width="' + plotW + '" height="' + (yBot - yTop).toFixed(1) + '" fill="var(--status-ok-bg)" opacity="0.65"/>';
      }

      var warnSvg = '';
      if (cfg.warnLine !== undefined) {
        var yW = yAt(cfg.warnLine).toFixed(1);
        warnSvg = '<line x1="' + padL + '" y1="' + yW + '" x2="' + (W - padR) + '" y2="' + yW + '" stroke="var(--status-danger)" stroke-dasharray="4 3" stroke-width="1.2"/>' +
          '<text x="' + (W - padR) + '" y="' + (Number(yW) - 3) + '" text-anchor="end" class="svg-mini-txt">' + esc(cfg.warnLabel) + '</text>';
      }

      var ticksSvg = [0, 0.5, 1].map(function (f) {
        var v = cfg.min + f * (cfg.max - cfg.min);
        var y = (padT + plotH * (1 - f)).toFixed(1);
        return '<line x1="' + padL + '" y1="' + y + '" x2="' + (W - padR) + '" y2="' + y + '" stroke="var(--border-subtle)" stroke-dasharray="2 2"/>' +
          '<text x="' + (padL - 5) + '" y="' + (Number(y) + 3) + '" text-anchor="end" class="svg-mini-txt">' + v.toFixed(cfg.dec === 1 ? 0 : 0) + '</text>';
      }).join('');

      var xAxis = points.map(function (p, i) {
        return '<text x="' + xAt(i).toFixed(1) + '" y="' + (H - 5) + '" text-anchor="middle" class="svg-mini-txt">' + esc(p.day_label) + '</text>';
      }).join('');

      var pathD = points.map(function (p, i) {
        return (i === 0 ? 'M' : 'L') + xAt(i).toFixed(1) + ',' + yAt(Number(p[cfg.key]) || 0).toFixed(1);
      }).join(' ');

      var dotsSvg = points.map(function (p, i) {
        var cx = xAt(i).toFixed(1);
        var cy = yAt(Number(p[cfg.key]) || 0).toFixed(1);
        var tip = p.day_label + ': Batt ' + Number(p.battery_pct).toFixed(1) + '% · Temp ' +
          Number(p.temperature_c).toFixed(1) + '°C · RSSI ' + Number(p.rssi_dbm).toFixed(0) + ' dBm';
        return '<circle class="svg-dot-hover" cx="' + cx + '" cy="' + cy + '" r="4.5" fill="' + cfg.color + '" data-tip="' + esc(tip) + '" tabindex="0"><title>' + esc(tip) + '</title></circle>';
      }).join('');

      return '<div class="sm-panel">' +
        '<div class="sm-panel-head"><span>' + esc(cfg.title) + '</span><strong class="mono">' + Number(lastPt[cfg.key]).toFixed(cfg.dec) + cfg.unit + '</strong></div>' +
        '<svg class="dm-svg-chart" viewBox="0 0 ' + W + ' ' + H + '" role="img" aria-label="' + esc(cfg.title) + '">' +
          bandSvg + ticksSvg + warnSvg + xAxis +
          '<path d="' + pathD + '" fill="none" stroke="' + cfg.color + '" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"/>' +
          dotsSvg +
        '</svg>' +
      '</div>';
    }).join('');

    var expandBtnHtml = (!isExpanded && opts && typeof opts.onExpand === 'function')
      ? '<button type="button" class="btn btn-sm chart-expand-btn" data-expand-tel="1">' + esc(expandLabel) + '</button>'
      : '';

    container.innerHTML =
      '<div class="chart-header-row">' +
        '<span class="card-sub">Small Multiples (independent SI scales)</span>' +
        '<div class="mp-history-nav">' +
          '<div class="chart-live-readout mono" aria-live="polite">' + esc(defaultSummary) + '</div>' +
          expandBtnHtml +
        '</div>' +
      '</div>' +
      '<div class="sm-stack">' + panelsHtml + '</div>';

    var readout = container.querySelector('.chart-live-readout');
    container.querySelectorAll('.svg-dot-hover').forEach(function (dot) {
      var show = function () { if (readout) readout.textContent = dot.getAttribute('data-tip') || ''; };
      dot.addEventListener('pointerenter', show);
      dot.addEventListener('focus', show);
    });

    var expBtn = container.querySelector('[data-expand-tel]');
    if (expBtn && opts && typeof opts.onExpand === 'function') {
      expBtn.addEventListener('click', function () { opts.onExpand(); });
    }
  }

  function fmtHHMM(iso) {
    if (!iso) return '--:--';
    var d = new Date(iso);
    if (Number.isNaN(d.getTime())) return '--:--';
    return String(d.getUTCHours()).padStart(2, '0') + ':' + String(d.getUTCMinutes()).padStart(2, '0');
  }

  function fmtHMS(iso) {
    if (!iso) return '--:--:--';
    var d = new Date(iso);
    if (Number.isNaN(d.getTime())) return '--:--:--';
    return String(d.getUTCHours()).padStart(2, '0') + ':' +
      String(d.getUTCMinutes()).padStart(2, '0') + ':' +
      String(d.getUTCSeconds()).padStart(2, '0');
  }

  /* 5. Datamars Dual-Track Optimal AI Window Diagram (Conventional vs Sexed Semen) */
  function renderAIWindowTimeline(ai, labels) {
    if (!ai) return '';
    var tStart = new Date(ai.started_at).getTime();
    var tEnd = new Date(ai.ends_at).getTime();
    var tSpan = Math.max(1, tEnd - tStart);
    var X0 = 32;
    var X1 = 608;
    var xAt = function (iso) {
      var ts = new Date(iso).getTime();
      var r = Math.max(0, Math.min(1, (ts - tStart) / tSpan));
      return X0 + r * (X1 - X0);
    };

    var convOptX = xAt(ai.conv_opt_start_at);
    var convOptW = Math.max(10, xAt(ai.conv_opt_end_at) - convOptX);
    var convEarlyX = xAt(new Date(tStart + 4 * 3600000).toISOString());
    var sexStartX = xAt(ai.sexed_start_at);
    var sexStartW = Math.max(10, X1 - sexStartX);
    var sexOptX = xAt(ai.sexed_opt_start_at);
    var sexOptW = Math.max(10, X1 - sexOptX);
    var nowX = xAt(ai.current_at);

    var tickTimes = [
      tStart,
      tStart + 4 * 3600000,
      new Date(ai.conv_opt_start_at).getTime(),
      new Date(ai.sexed_start_at).getTime(),
      new Date(ai.sexed_opt_start_at).getTime(),
      new Date(ai.conv_opt_end_at).getTime(),
      tEnd
    ];
    var ticksSvg = tickTimes.map(function (ms) {
      var tx = X0 + ((ms - tStart) / tSpan) * (X1 - X0);
      var lbl = fmtHHMM(new Date(ms).toISOString());
      return '<line x1="' + tx.toFixed(1) + '" y1="68" x2="' + tx.toFixed(1) + '" y2="75" stroke="var(--border-subtle)"/>' +
        '<text x="' + tx.toFixed(1) + '" y="86" text-anchor="middle" class="svg-mini-txt">' + esc(lbl) + '</text>';
    }).join('');

    var titleTxt = (labels && labels.title) || 'Animal is in heat';
    var badgeTxt = ai.is_inseminated ? ((labels && labels.insem) || 'Inseminated') : ((labels && labels.notInsem) || 'Open for AI');
    var badgeCls = ai.is_inseminated ? 'pill-info' : 'pill-warn';

    return '<div class="ai-window-card">' +
      '<div class="ai-window-head">' +
        '<div><strong>' + esc(titleTxt) + '</strong><div class="card-sub">Heat intensity: <strong>' + esc(ai.heat_intensity) + '%</strong></div></div>' +
        '<span class="pill ' + badgeCls + '">' + esc(badgeTxt) + '</span>' +
      '</div>' +
      '<svg class="dm-svg-chart" viewBox="0 0 640 126" role="img" aria-label="Optimal AI Window timeline">' +
        '<line x1="' + X0 + '" y1="71" x2="' + X1 + '" y2="71" stroke="var(--border-subtle)"/>' +
        ticksSvg +
        '<rect x="' + X0 + '" y="50" width="' + (X1 - X0) + '" height="12" rx="3" fill="#9ac44d"/>' +
        '<rect x="' + convEarlyX.toFixed(1) + '" y="48" width="' + (X1 - convEarlyX).toFixed(1) + '" height="15" rx="3" fill="#6ea132"/>' +
        '<rect x="' + convOptX.toFixed(1) + '" y="46" width="' + convOptW.toFixed(1) + '" height="19" rx="4" fill="#568222"/>' +
        '<text x="' + (convOptX + convOptW / 2).toFixed(1) + '" y="59" text-anchor="middle" fill="#ffffff" font-size="10" font-weight="800">OPTIMAL</text>' +
        '<rect x="' + sexStartX.toFixed(1) + '" y="94" width="' + sexStartW.toFixed(1) + '" height="14" rx="3" fill="#db7898"/>' +
        '<rect x="' + sexOptX.toFixed(1) + '" y="92" width="' + sexOptW.toFixed(1) + '" height="18" rx="4" fill="#c73a6f"/>' +
        '<text x="' + (sexOptX + sexOptW / 2).toFixed(1) + '" y="104" text-anchor="middle" fill="#ffffff" font-size="10" font-weight="800">OPTIMAL</text>' +
        '<circle cx="' + nowX.toFixed(1) + '" cy="20" r="18" fill="var(--bg-surface)" stroke="#111827" stroke-width="1.6"/>' +
        '<text x="' + nowX.toFixed(1) + '" y="23" text-anchor="middle" fill="var(--text-primary)" font-size="8.5" font-weight="800">' + esc(fmtHMS(ai.current_at)) + '</text>' +
        '<line x1="' + nowX.toFixed(1) + '" y1="38" x2="' + nowX.toFixed(1) + '" y2="115" stroke="#111827" stroke-width="1.6"/>' +
        '<polygon points="' + (nowX - 4).toFixed(1) + ',112 ' + (nowX + 4).toFixed(1) + ',112 ' + nowX.toFixed(1) + ',120" fill="#111827"/>' +
      '</svg>' +
      '<div class="ai-window-legend">' +
        '<div><strong>Conventional semen:</strong> ' +
          '<span class="ai-legend-line"><i class="ai-legend-dot is-conv-base"></i>Window ' + esc(fmtHHMM(ai.conv_start_at)) + ' – ' + esc(fmtHHMM(ai.conv_end_at)) + '</span> · ' +
          '<span class="ai-legend-line"><i class="ai-legend-dot is-conv-opt"></i>Optimal ' + esc(fmtHHMM(ai.conv_opt_start_at)) + ' – ' + esc(fmtHHMM(ai.conv_opt_end_at)) + ' (<strong>' + Number(ai.conv_opt_remaining_hours || 0).toFixed(1) + 'h</strong>)</span>' +
        '</div>' +
        '<div><strong>Sexed semen:</strong> ' +
          '<span class="ai-legend-line"><i class="ai-legend-dot is-sexed-base"></i>Window ' + esc(fmtHHMM(ai.sexed_start_at)) + ' – ' + esc(fmtHHMM(ai.sexed_end_at)) + '</span> · ' +
          '<span class="ai-legend-line"><i class="ai-legend-dot is-sexed-opt"></i>Optimal ' + esc(fmtHHMM(ai.sexed_opt_start_at)) + ' – ' + esc(fmtHHMM(ai.sexed_opt_end_at)) + ' (<strong>' + Number(ai.sexed_opt_remaining_hours || 0).toFixed(1) + 'h</strong>)</span>' +
        '</div>' +
      '</div>' +
    '</div>';
  }

  /* 6. Datamars 8-Parameter Activity, Heat & Health Dual-Axis SVG Chart with History Pan, Auto-Zoom & Crosshair */
  function renderAnimalMultiParamChart(container, series6h, group6h, opts) {
    if (!container) return;
    if (!Array.isArray(series6h) || !series6h.length) {
      container.innerHTML = '<div class="empty-state">No behavioral telemetry available for selected period.</div>';
      return;
    }

    var lbl = (opts && opts.labels) || {};
    var defaultOnKeys = (opts && Array.isArray(opts.initialVisibleKeys))
      ? opts.initialVisibleKeys
      : ['heat_intensity', 'health_index', 'rumination_min', 'feeding_min', 'standing_min', 'lying_min'];

    var cfgSeries = [
      { key: 'heat_intensity', label: 'Heat intensity', cls: 'is-heat', color: '#6ea132', axis: 'right', unit: '%', on: defaultOnKeys.indexOf('heat_intensity') !== -1 },
      { key: 'health_index', label: 'Health index', cls: 'is-health', color: '#c81e1e', axis: 'right', unit: '%', on: defaultOnKeys.indexOf('health_index') !== -1 },
      { key: 'rumination_min', label: 'Rumination', cls: 'is-rum', color: '#be185d', axis: 'left', unit: 'm', on: defaultOnKeys.indexOf('rumination_min') !== -1 },
      { key: 'feeding_min', label: 'Feeding', cls: 'is-feed', color: '#111827', axis: 'left', unit: 'm', on: defaultOnKeys.indexOf('feeding_min') !== -1 },
      { key: 'resting_min', label: 'Resting', cls: 'is-rest', color: '#ea580c', axis: 'left', unit: 'm', on: defaultOnKeys.indexOf('resting_min') !== -1 },
      { key: 'other_min', label: 'Other', cls: 'is-other', color: '#92400e', axis: 'left', unit: 'm', on: defaultOnKeys.indexOf('other_min') !== -1 },
      { key: 'standing_min', label: 'Standing', cls: 'is-stand', color: '#1d4ed8', axis: 'left', unit: 'm', on: defaultOnKeys.indexOf('standing_min') !== -1 },
      { key: 'lying_min', label: 'Lying', cls: 'is-lying', color: '#a16207', axis: 'left', unit: 'm', on: defaultOnKeys.indexOf('lying_min') !== -1 }
    ];

    var rangeDays = (opts && opts.initialDays) || 3;
    var lastIso = series6h[series6h.length - 1].timestamp_utc
      ? String(series6h[series6h.length - 1].timestamp_utc).slice(0, 10)
      : '2026-12-18';
    var endDateIso = (opts && opts.initialEndDate) || lastIso;
    var autoScale = Boolean(opts && opts.initialAutoScale);
    var compareGroup = (opts && opts.initialCompare !== undefined) ? Boolean(opts.initialCompare) : true;
    var isExpanded = Boolean(opts && opts.isExpanded);

    var ranges = [
      { days: 1, label: '1 day' },
      { days: 3, label: '3 days' },
      { days: 7, label: '7 days' },
      { days: 30, label: '30 days' },
      { days: 90, label: '90 days' }
    ];

    var presets = [
      { id: 'ALL', label: lbl.presetAll || 'Tất cả', keys: ['heat_intensity', 'health_index', 'rumination_min', 'feeding_min', 'resting_min', 'other_min', 'standing_min', 'lying_min'] },
      { id: 'REPRO', label: lbl.presetRepro || 'Động dục & AI', keys: ['heat_intensity', 'standing_min', 'resting_min'] },
      { id: 'HEALTH', label: lbl.presetHealth || 'Sức khỏe & Nhai lại', keys: ['health_index', 'rumination_min', 'feeding_min'] },
      { id: 'POSTURE', label: lbl.presetPosture || 'Đứng / Nằm', keys: ['standing_min', 'lying_min', 'resting_min', 'other_min'] }
    ];

    function snapshotState() {
      return {
        days: rangeDays,
        endDate: endDateIso,
        autoScale: autoScale,
        compareGroup: compareGroup,
        visibleKeys: cfgSeries.filter(function (s) { return s.on; }).map(function (s) { return s.key; })
      };
    }

    function shiftIsoDate(isoStr, deltaDays) {
      var d = new Date((isoStr || '2026-12-18') + 'T12:00:00Z');
      if (Number.isNaN(d.getTime())) d = new Date('2026-12-18T12:00:00Z');
      d.setUTCDate(d.getUTCDate() + deltaDays);
      var maxD = new Date('2026-12-18T12:00:00Z');
      if (d > maxD) d = maxD;
      return d.toISOString().slice(0, 10);
    }

    function draw() {
      var pts = series6h;
      var grp = Array.isArray(group6h) ? group6h : [];
      var n = pts.length;

      var yMinLeft = 0;
      var yMaxLeft = 360;
      if (autoScale) {
        var lo = 360;
        var hi = 0;
        var hasLeft = false;
        cfgSeries.forEach(function (s) {
          if (!s.on || s.axis !== 'left') return;
          hasLeft = true;
          pts.forEach(function (p) {
            var v = Number(p[s.key]) || 0;
            if (v < lo) lo = v;
            if (v > hi) hi = v;
          });
          if (compareGroup) {
            grp.forEach(function (g) {
              var gv = Number(g[s.key]) || 0;
              if (gv < lo) lo = gv;
              if (gv > hi) hi = gv;
            });
          }
        });
        if (hasLeft && hi >= lo) {
          yMinLeft = Math.max(0, Math.floor((lo - 15) / 10) * 10);
          yMaxLeft = Math.min(360, Math.ceil((hi + 20) / 10) * 10);
          if (yMaxLeft - yMinLeft < 40) {
            yMaxLeft = Math.min(360, yMinLeft + 40);
          }
        }
      }

      var W = isExpanded ? 840 : 680;
      var H = isExpanded ? 316 : 262;
      var padL = 44;
      var padR = 40;
      var padT = 18;
      var padB = 42;
      var plotW = W - padL - padR;
      var plotH = H - padT - padB;
      var xAt = function (i) { return n <= 1 ? padL : padL + (i / (n - 1)) * plotW; };
      var yLeft = function (v) {
        var clamped = Math.max(yMinLeft, Math.min(yMaxLeft, v));
        return padT + plotH * (1 - (clamped - yMinLeft) / Math.max(1, yMaxLeft - yMinLeft));
      };
      var yRight = function (v) { return padT + plotH * (1 - Math.max(0, Math.min(100, v)) / 100); };

      var gridSvg = '';
      var steps = 6;
      for (var gi = 0; gi <= steps; gi++) {
        var frac = gi / steps;
        var mVal = Math.round(yMinLeft + (yMaxLeft - yMinLeft) * frac);
        var pctVal = Math.round(100 * frac);
        var gy = (padT + plotH * (1 - frac)).toFixed(1);
        gridSvg += '<line x1="' + padL + '" y1="' + gy + '" x2="' + (W - padR) + '" y2="' + gy + '" stroke="var(--border-subtle)" stroke-dasharray="' + (gi === 0 ? '0' : '2 2') + '"/>';
        gridSvg += '<text x="' + (padL - 5) + '" y="' + (Number(gy) + 3) + '" text-anchor="end" class="svg-mini-txt">' + mVal + 'm</text>';
        gridSvg += '<text x="' + (W - padR + 5) + '" y="' + (Number(gy) + 3) + '" text-anchor="start" class="svg-mini-txt">' + pctVal + '</text>';
      }

      var xTicksSvg = pts.map(function (p, i) {
        var stride = n > 12 ? 3 : (n > 6 ? 2 : 1);
        if (i % stride !== 0 && i !== n - 1) return '';
        var x = xAt(i).toFixed(1);
        return '<text x="' + x + '" y="' + (H - 18) + '" text-anchor="middle" class="svg-mini-txt">' + esc(p.label) + '</text>';
      }).join('');

      var pathsSvg = '';
      cfgSeries.forEach(function (s) {
        if (!s.on) return;
        var yFn = s.axis === 'right' ? yRight : yLeft;
        var coords = pts.map(function (p, i) {
          return xAt(i).toFixed(1) + ',' + yFn(Number(p[s.key]) || 0).toFixed(1);
        });
        var poly = xAt(0).toFixed(1) + ',' + (padT + plotH).toFixed(1) + ' ' + coords.join(' ') + ' ' + xAt(n - 1).toFixed(1) + ',' + (padT + plotH).toFixed(1);
        pathsSvg += '<polygon points="' + poly + '" fill="' + s.color + '" fill-opacity="0.10"/>';
        pathsSvg += '<path d="M' + coords.join(' L') + '" fill="none" stroke="' + s.color + '" stroke-width="' + (isExpanded ? '2.4' : '2') + '" stroke-linecap="round" stroke-linejoin="round"/>';

        if (compareGroup && grp.length === n && s.axis === 'left') {
          var gCoords = grp.map(function (g, i) {
            return xAt(i).toFixed(1) + ',' + yFn(Number(g[s.key]) || 0).toFixed(1);
          });
          pathsSvg += '<path d="M' + gCoords.join(' L') + '" fill="none" stroke="' + s.color + '" stroke-width="1.6" stroke-dasharray="4 3" opacity="0.72"/>';
        }
      });

      var eventTrackSvg = '<line x1="' + padL + '" y1="' + (H - 8) + '" x2="' + (W - padR) + '" y2="' + (H - 8) + '" stroke="var(--border-subtle)"/>';
      pts.forEach(function (p, i) {
        var cx = xAt(i).toFixed(1);
        if (p.heat_intensity >= 70) {
          eventTrackSvg += '<circle cx="' + cx + '" cy="' + (H - 8) + '" r="4.5" fill="#6ea132"><title>Heat peak: ' + p.heat_intensity + '%</title></circle>';
        }
        if (p.health_index <= 65) {
          eventTrackSvg += '<circle cx="' + cx + '" cy="' + (H - 8) + '" r="4.5" fill="#c81e1e"><title>Health drop: ' + p.health_index + '%</title></circle>';
        }
      });

      var formatPointTip = function (idx) {
        var p = pts[idx];
        var g = grp[idx];
        var parts = [p.label];
        cfgSeries.forEach(function (s) {
          if (!s.on) return;
          var val = Number(p[s.key]) || 0;
          var seg = s.label + ' ' + val + s.unit;
          if (compareGroup && g && s.axis === 'left') {
            var diff = val - (Number(g[s.key]) || 0);
            seg += ' (' + (diff >= 0 ? '+' : '') + diff + ')';
          }
          parts.push(seg);
        });
        return parts.join(' · ');
      };

      var hitRects = pts.map(function (p, i) {
        var colW = n > 1 ? plotW / (n - 1) : plotW;
        var rx = Math.max(padL, xAt(i) - colW / 2).toFixed(1);
        var tip = formatPointTip(i);
        return '<rect class="mp-hit-col" x="' + rx + '" y="' + padT + '" width="' + colW.toFixed(1) + '" height="' + plotH + '" fill="transparent" data-idx="' + i + '" data-tip="' + esc(tip) + '" tabindex="0"><title>' + esc(tip) + '</title></rect>';
      }).join('');

      var firstLbl = pts[0].label;
      var lastLbl = pts[n - 1].label;
      var defaultReadout = formatPointTip(n - 1);

      var rangesHtml = ranges.map(function (r) {
        return '<button type="button" class="mp-range-btn' + (r.days === rangeDays ? ' is-active' : '') + '" data-days="' + r.days + '">' + esc(r.label) + '</button>';
      }).join('');

      var presetsHtml = presets.map(function (pr) {
        return '<button type="button" class="mp-range-btn" data-preset="' + pr.id + '">' + esc(pr.label) + '</button>';
      }).join('');

      var seriesPillsHtml = cfgSeries.map(function (s) {
        return '<button type="button" class="mp-series-pill ' + s.cls + (s.on ? ' is-on' : '') + '" data-skey="' + s.key + '" aria-pressed="' + String(s.on) + '">' + esc(s.label) + '</button>';
      }).join('') +
      '<button type="button" class="mp-series-pill is-group' + (compareGroup ? ' is-on' : '') + '" data-action="toggle-group" aria-pressed="' + String(compareGroup) + '">' + esc((opts && opts.compareLabel) || 'Compare to group') + '</button>';

      var expandBtnHtml = (!isExpanded && opts && typeof opts.onExpand === 'function')
        ? '<button type="button" class="btn btn-sm chart-expand-btn" data-action="expand-mp">' + esc(lbl.expand || '⤢ Phóng to') + '</button>'
        : '';

      container.innerHTML =
        '<div class="mp-controls-row">' +
          '<div class="mp-range-group" role="group" aria-label="Time range">' + rangesHtml + '</div>' +
          '<div class="mp-history-nav">' +
            '<button type="button" class="mp-range-btn' + (autoScale ? ' is-active' : '') + '" data-action="toggle-scale">' + esc(autoScale ? (lbl.scaleAuto || 'Auto Y-Zoom') : (lbl.scaleFull || 'Thang 0–360m')) + '</button>' +
            expandBtnHtml +
          '</div>' +
        '</div>' +
        '<div class="mp-controls-row">' +
          '<div class="mp-history-nav" aria-label="Historical date lookup">' +
            '<button type="button" class="mp-range-btn" data-action="prev-win">&lsaquo; ' + esc(lbl.prevPeriod || 'Trước') + '</button>' +
            '<input type="date" class="mp-date-input" value="' + esc(endDateIso) + '" max="2026-12-18" aria-label="End date">' +
            '<button type="button" class="mp-range-btn" data-action="next-win">' + esc(lbl.nextPeriod || 'Sau') + ' &rsaquo;</button>' +
            '<button type="button" class="mp-range-btn" data-action="today-win">' + esc(lbl.todayBtn || 'Hôm nay') + '</button>' +
            '<span class="mp-range-label mono">' + esc(firstLbl) + ' → ' + esc(lastLbl) + '</span>' +
          '</div>' +
          '<div class="mp-preset-bar" role="group" aria-label="Metric presets">' + presetsHtml + '</div>' +
        '</div>' +
        '<div class="mp-series-bar" role="group" aria-label="Series visibility">' + seriesPillsHtml + '</div>' +
        '<div class="mp-hover-card mono" aria-live="polite">' + esc(defaultReadout) + '</div>' +
        '<div class="mp-axis-captions"><span>Activities [' + yMinLeft + '–' + yMaxLeft + 'm]</span><span>Heat &amp; Health (%)</span></div>' +
        '<svg class="mp-chart-svg" viewBox="0 0 ' + W + ' ' + H + '" role="img" aria-label="8-parameter Activity, Heat and Health chart">' +
          gridSvg + xTicksSvg + pathsSvg + eventTrackSvg +
          '<line class="mp-crosshair" x1="0" y1="' + padT + '" x2="0" y2="' + (padT + plotH) + '" stroke="var(--brand-primary)" stroke-width="1.3" stroke-dasharray="3 2" visibility="hidden"/>' +
          '<g class="mp-hover-dots"></g>' +
          hitRects +
        '</svg>';

      var triggerWindowFetch = function (nextDays, nextDate) {
        rangeDays = nextDays;
        endDateIso = nextDate;
        if (opts && typeof opts.onWindowChange === 'function') {
          opts.onWindowChange(rangeDays, endDateIso, snapshotState());
        } else {
          draw();
        }
      };

      container.querySelectorAll('.mp-range-btn[data-days]').forEach(function (btn) {
        btn.addEventListener('click', function () {
          var nextD = parseInt(btn.getAttribute('data-days'), 10) || 3;
          triggerWindowFetch(nextD, endDateIso);
        });
      });

      var prevBtn = container.querySelector('[data-action="prev-win"]');
      if (prevBtn) prevBtn.addEventListener('click', function () {
        triggerWindowFetch(rangeDays, shiftIsoDate(endDateIso, -Math.max(1, rangeDays)));
      });
      var nextBtn = container.querySelector('[data-action="next-win"]');
      if (nextBtn) nextBtn.addEventListener('click', function () {
        triggerWindowFetch(rangeDays, shiftIsoDate(endDateIso, Math.max(1, rangeDays)));
      });
      var todayBtn = container.querySelector('[data-action="today-win"]');
      if (todayBtn) todayBtn.addEventListener('click', function () {
        triggerWindowFetch(rangeDays, '2026-12-18');
      });
      var dateInp = container.querySelector('.mp-date-input');
      if (dateInp) {
        dateInp.addEventListener('change', function () {
          if (dateInp.value) triggerWindowFetch(rangeDays, dateInp.value);
        });
      }

      var scaleBtn = container.querySelector('[data-action="toggle-scale"]');
      if (scaleBtn) {
        scaleBtn.addEventListener('click', function () {
          autoScale = !autoScale;
          draw();
        });
      }

      container.querySelectorAll('[data-preset]').forEach(function (btn) {
        btn.addEventListener('click', function () {
          var pid = btn.getAttribute('data-preset');
          var found = presets.find(function (p) { return p.id === pid; });
          if (!found) return;
          cfgSeries.forEach(function (s) { s.on = found.keys.indexOf(s.key) !== -1; });
          draw();
        });
      });

      container.querySelectorAll('.mp-series-pill[data-skey]').forEach(function (btn) {
        btn.addEventListener('click', function () {
          var key = btn.getAttribute('data-skey');
          cfgSeries.forEach(function (s) { if (s.key === key) s.on = !s.on; });
          draw();
        });
      });

      var grpBtn = container.querySelector('[data-action="toggle-group"]');
      if (grpBtn) {
        grpBtn.addEventListener('click', function () {
          compareGroup = !compareGroup;
          draw();
        });
      }

      var expBtn = container.querySelector('[data-action="expand-mp"]');
      if (expBtn && opts && typeof opts.onExpand === 'function') {
        expBtn.addEventListener('click', function () { opts.onExpand(snapshotState()); });
      }

      var readoutEl = container.querySelector('.mp-hover-card');
      var crosshairEl = container.querySelector('.mp-crosshair');
      var hoverDotsEl = container.querySelector('.mp-hover-dots');
      var svgNS = 'http://www.w3.org/2000/svg';

      container.querySelectorAll('.mp-hit-col').forEach(function (col) {
        var show = function () {
          var idx = parseInt(col.getAttribute('data-idx'), 10);
          if (readoutEl) readoutEl.textContent = col.getAttribute('data-tip') || '';
          if (crosshairEl && !Number.isNaN(idx)) {
            var cx = xAt(idx).toFixed(1);
            crosshairEl.setAttribute('x1', cx);
            crosshairEl.setAttribute('x2', cx);
            crosshairEl.setAttribute('visibility', 'visible');
          }
          if (hoverDotsEl && !Number.isNaN(idx) && pts[idx]) {
            hoverDotsEl.innerHTML = '';
            cfgSeries.forEach(function (s) {
              if (!s.on) return;
              var yFn = s.axis === 'right' ? yRight : yLeft;
              var dot = document.createElementNS(svgNS, 'circle');
              dot.setAttribute('cx', xAt(idx).toFixed(1));
              dot.setAttribute('cy', yFn(Number(pts[idx][s.key]) || 0).toFixed(1));
              dot.setAttribute('r', isExpanded ? '4.5' : '3.8');
              dot.setAttribute('fill', s.color);
              dot.setAttribute('stroke', '#ffffff');
              dot.setAttribute('stroke-width', '1.4');
              hoverDotsEl.appendChild(dot);
            });
          }
        };
        col.addEventListener('pointerenter', show);
        col.addEventListener('focus', show);
      });
    }

    draw();
  }

  global.DatamarsCharts = {
    renderHealth6hBars: renderHealth6hBars,
    renderHeatWindowBar: renderHeatWindowBar,
    hydrateMeters: hydrateMeters,
    renderActivityGroupChart: renderActivityGroupChart,
    renderTelemetry7dChart: renderTelemetry7dChart,
    renderAIWindowTimeline: renderAIWindowTimeline,
    renderAnimalMultiParamChart: renderAnimalMultiParamChart
  };
})(window);
