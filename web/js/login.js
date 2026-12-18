/* TANBAO AgTech · Login Page Coordinator (i18n, Theme Sync & Auth State Check)
   Strict CSP · Zero inline handlers · Escaped DOM writes */
(function (global) {
  'use strict';

  var DICT = {
    'vi-VN': {
      skipToForm: 'Chuyển tới khung đăng nhập',
      liveStatus: '12 Trang trại · Giám sát trực tuyến',
      heroKicker: 'Nền tảng Điều hành Chăn nuôi Thông minh',
      heroTitle: 'Công nghệ cốt lõi cho vận hành đàn bò đa trang trại',
      heroLead: 'Kết hợp phân tích hành vi vòng cổ thời gian thực, phát hiện động dục AI và kiểm soát truy cập bảo mật trên cùng một trung tâm.',
      tech1Title: 'Phân tích Động dục & Sức khỏe',
      tech1Desc: 'Theo dõi chuỗi 6 giờ, điểm sức khỏe và xác định cửa sổ phối giống AI tối ưu theo từng cá thể.',
      tech2Title: 'Mạng cảm biến Active Tag & Gateway',
      tech2Desc: 'Thu thập pin, nhiệt độ vòng cổ, cường độ tín hiệu RSSI và trạng thái cổng mạng đa trang trại.',
      tech3Title: 'Bảo mật JWT HS256 & Cô lập RBAC',
      tech3Desc: 'Phiên đăng nhập HttpOnly cookie, phân quyền chặt theo trang trại và nhật ký kiểm toán thao tác.',
      tech4Title: 'Chống quá tải & Cảnh báo SMTP',
      tech4Desc: 'Giới hạn tần suất Token Bucket, ngắt mạch bảo vệ hệ thống và gửi email cảnh báo tức thì.',
      kpiFarmsLabel: 'Trang trại kết nối',
      kpiTagsLabel: 'Cảm biến Active Tag',
      kpiUptimeLabel: 'Giám sát & Cảnh báo',
      secBadge: 'HS256 · RBAC',
      cardTitle: 'Đăng nhập Hệ thống',
      cardSubtitle: 'Sử dụng tài khoản quản trị TANBAO AgTech của bạn',
      emailLabel: 'Email đăng nhập',
      emailPlaceholder: 'name@company.com',
      passwordLabel: 'Mật khẩu',
      passwordPlaceholder: 'Nhập mật khẩu',
      capsWarning: 'Đang bật Caps Lock',
      sessionNote: 'Phiên JWT 15 phút · Cookie bảo mật',
      signInBtn: 'Đăng nhập',
      enterDashBtn: 'Vào Trung tâm Điều hành',
      switchAccountBtn: 'Dùng tài khoản khác',
      previewReturn: 'Mở thẳng Bảng điều khiển (Chế độ xem trước nội bộ)',
      footerCopy: 'TANBAO AgTech · Hệ thống Giám sát Đàn bò & Thiết bị IoT',
      showPassword: 'Hiện mật khẩu',
      hidePassword: 'Ẩn mật khẩu',
      missingCredentials: 'Vui lòng nhập đầy đủ email và mật khẩu.',
      signingIn: 'Đang xác thực',
      signedIn: 'Đăng nhập thành công',
      welcomeUser: 'Xin chào, ',
      sessionReady: 'Phiên HS256 JWT 15 phút đã sẵn sàng',
      networkError: 'Không thể kết nối máy chủ API. Kiểm tra dịch vụ đang chạy.',
      rateLimited: 'Quá nhiều lần thử. Vui lòng chờ vài giây rồi thử lại.',
      invalidCreds: 'Email hoặc mật khẩu không đúng',
      triesLeft: 'lần thử còn lại',
      serverError: 'Không thể đăng nhập'
    },
    'en-GB': {
      skipToForm: 'Skip to sign-in form',
      liveStatus: '12 Farms · Live Telemetry Active',
      heroKicker: 'Smart Livestock Operations Platform',
      heroTitle: 'Core technology for multi-farm herd monitoring',
      heroLead: 'Unifying real-time collar behavior analytics, AI estrus detection, and farm-scoped security in one command center.',
      tech1Title: 'Estrus & Health Analytics',
      tech1Desc: '6-hour physiological windows, health index scoring, and AI insemination timing per cow.',
      tech2Title: 'Active Tag & Gateway Mesh',
      tech2Desc: 'Continuous battery, collar temperature, RSSI signal, and gateway uptime telemetry.',
      tech3Title: 'HS256 JWT & RBAC Isolation',
      tech3Desc: 'HttpOnly session cookies, strict per-farm access boundaries, and immutable action logs.',
      tech4Title: 'Rate-Limit & SMTP Dispatch',
      tech4Desc: 'Token-bucket ingestion protection, circuit breaking, and automated email alert delivery.',
      kpiFarmsLabel: 'Connected Farms',
      kpiTagsLabel: 'Active Collar Tags',
      kpiUptimeLabel: 'Telemetry & Alerts',
      secBadge: 'HS256 · RBAC',
      cardTitle: 'Sign In',
      cardSubtitle: 'Use your TANBAO AgTech operator credentials',
      emailLabel: 'Email address',
      emailPlaceholder: 'name@company.com',
      passwordLabel: 'Password',
      passwordPlaceholder: 'Enter your password',
      capsWarning: 'Caps Lock is on',
      sessionNote: '15-min JWT session · Secure cookie',
      signInBtn: 'Sign in',
      enterDashBtn: 'Open Command Center',
      switchAccountBtn: 'Use another account',
      previewReturn: 'Open Dashboard directly (Local preview mode)',
      footerCopy: 'TANBAO AgTech · Multi-Farm Livestock & IoT Telemetry Platform',
      showPassword: 'Show password',
      hidePassword: 'Hide password',
      missingCredentials: 'Please enter both email and password.',
      signingIn: 'Authenticating',
      signedIn: 'Signed in',
      welcomeUser: 'Welcome, ',
      sessionReady: '15-minute HS256 JWT session active',
      networkError: 'Cannot reach API server. Verify the backend service is running.',
      rateLimited: 'Too many attempts. Please wait a moment and try again.',
      invalidCreds: 'Invalid email or password',
      triesLeft: 'attempts left',
      serverError: 'Unable to sign in'
    }
  };

  var currentLang = global.localStorage.getItem('datamars_lang') || 'vi-VN';
  if (!DICT[currentLang]) currentLang = 'vi-VN';

  function t(key) {
    return (DICT[currentLang] && DICT[currentLang][key]) || DICT['vi-VN'][key] || key;
  }

  function applyTheme(theme) {
    var resolved = theme === 'dark' ? 'dark' : 'light';
    document.documentElement.setAttribute('data-theme', resolved);
    try {
      global.localStorage.setItem('datamars_theme', resolved);
    } catch (_e) {
      // ignore storage errors
    }
    var btn = document.getElementById('loginThemeBtn');
    if (btn) {
      btn.setAttribute('aria-pressed', resolved === 'dark' ? 'true' : 'false');
    }
  }

  function applyLanguage(lang) {
    if (!DICT[lang]) return;
    currentLang = lang;
    document.documentElement.lang = lang === 'en-GB' ? 'en' : 'vi';
    try {
      global.localStorage.setItem('datamars_lang', lang);
    } catch (_e) {
      // ignore storage errors
    }
    document.querySelectorAll('[data-login-i18n]').forEach(function (el) {
      var k = el.getAttribute('data-login-i18n');
      if (k) el.textContent = t(k);
    });
    document.querySelectorAll('[data-login-placeholder]').forEach(function (el) {
      var k = el.getAttribute('data-login-placeholder');
      if (k) el.setAttribute('placeholder', t(k));
    });
    document.querySelectorAll('[data-lang]').forEach(function (btn) {
      var active = btn.getAttribute('data-lang') === lang;
      btn.classList.toggle('is-active', active);
      btn.setAttribute('aria-pressed', active ? 'true' : 'false');
    });
  }

  async function checkPreviewSession() {
    var link = document.getElementById('previewReturnLink');
    if (!link) return;
    try {
      var res = await fetch('/api/v1/auth/me', { credentials: 'same-origin' });
      if (!res.ok) return;
      var data = await res.json();
      if (data && data.auth_enforced === false) {
        link.hidden = false;
      }
    } catch (_e) {
      // Keep link hidden if offline
    }
  }

  global.LoginI18n = { t: t };

  document.addEventListener('DOMContentLoaded', function () {
    var savedTheme = 'light';
    try {
      savedTheme = global.localStorage.getItem('datamars_theme') ||
        (global.matchMedia && global.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light');
    } catch (_e) {
      savedTheme = 'light';
    }
    applyTheme(savedTheme);
    applyLanguage(currentLang);

    var themeBtn = document.getElementById('loginThemeBtn');
    if (themeBtn) {
      themeBtn.addEventListener('click', function () {
        var cur = document.documentElement.getAttribute('data-theme') === 'dark' ? 'dark' : 'light';
        applyTheme(cur === 'dark' ? 'light' : 'dark');
      });
    }

    document.querySelectorAll('[data-lang]').forEach(function (btn) {
      btn.addEventListener('click', function () {
        applyLanguage(btn.getAttribute('data-lang'));
      });
    });

    checkPreviewSession();
  });
})(window);
