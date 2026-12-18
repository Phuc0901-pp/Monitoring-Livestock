/* Lucian UX/UI Prompt #062 · MIT License (c) 2026 Seokwoooo · https://lucianlabs.dev/uxui-prompt/#062 */
/* Strict CSP external script: wired to Go POST /api/v1/auth/login with HS256 JWT + HttpOnly cookie */
(function (global) {
  'use strict';

  function msg(key, fallback) {
    if (global.LoginI18n && typeof global.LoginI18n.t === 'function') {
      return global.LoginI18n.t(key) || fallback;
    }
    return fallback;
  }

  function safeNextUrl() {
    var params = new URLSearchParams(global.location.search || '');
    var raw = params.get('next') || '/';
    // Prevent open redirect: only allow relative same-origin paths starting with single '/'
    if (typeof raw !== 'string' || raw.charAt(0) !== '/' || raw.indexOf('//') === 0) {
      return '/';
    }
    return raw;
  }

  function triggerShake(root) {
    root.classList.remove('shake');
    void root.offsetWidth;
    root.classList.add('shake');
  }

  function initSignInCard(root) {
    if (!root || root.dataset.u062Init === '1') return;
    root.dataset.u062Init = '1';

    var form = root.querySelector('.u062-login');
    var hi = root.querySelector('.u062-hi');
    var emailInput = root.querySelector('#loginEmail');
    var pwF = root.querySelector('.u062-pw');
    var pw = root.querySelector('#loginPassword');
    var err = pwF ? pwF.querySelector('.u062-err span') : null;
    var eye = root.querySelector('.u062-eye');
    var caps = root.querySelector('.u062-caps');
    var go = root.querySelector('.u062-go');
    var hiTitle = root.querySelector('#u062WelcomeTitle');
    var hiSub = root.querySelector('#u062WelcomeSub');
    var hiAv = root.querySelector('#u062Avatar');
    var enterBtn = root.querySelector('#u062EnterBtn');
    var backBtn = root.querySelector('#u062BackBtn');

    if (!form || !hi || !emailInput || !pwF || !pw || !err || !eye || !go) return;

    var uid = 'u062' + Math.random().toString(36).slice(2, 7);
    root.querySelectorAll('.u062-login .u062-f').forEach(function (f, i) {
      var inp = f.querySelector('input');
      var lbl = f.querySelector('label');
      if (inp && !inp.id) inp.id = uid + i;
      if (inp && lbl) lbl.htmlFor = inp.id;
    });
    err.id = uid + 'e';
    pw.setAttribute('aria-describedby', err.id);

    var left = 5;
    var busy = false;
    var redirectTimer = 0;

    function showError(text) {
      err.textContent = text;
      pwF.classList.add('bad');
      pw.setAttribute('aria-invalid', 'true');
      triggerShake(root);
    }

    function clearError() {
      pwF.classList.remove('bad');
      pw.removeAttribute('aria-invalid');
      err.textContent = '';
    }

    eye.addEventListener('click', function () {
      var on = eye.getAttribute('aria-pressed') !== 'true';
      eye.setAttribute('aria-pressed', String(on));
      eye.setAttribute('aria-label', on ? msg('hidePassword', 'Ẩn mật khẩu') : msg('showPassword', 'Hiện mật khẩu'));
      pw.type = on ? 'text' : 'password';
    });

    pw.addEventListener('keyup', function (e) {
      if (caps && e.getModifierState) {
        caps.classList.toggle('on', e.getModifierState('CapsLock'));
      }
    });

    emailInput.addEventListener('input', clearError);
    pw.addEventListener('input', clearError);

    form.addEventListener('submit', async function (e) {
      e.preventDefault();
      if (busy) return;

      var email = String(emailInput.value || '').trim();
      var password = String(pw.value || '');
      if (!email || !password) {
        showError(msg('missingCredentials', 'Vui lòng nhập đầy đủ email và mật khẩu.'));
        if (!email) emailInput.focus();
        else pw.focus();
        return;
      }

      clearError();
      busy = true;
      go.classList.add('busy');
      go.setAttribute('aria-label', msg('signingIn', 'Đang xác thực'));

      var res = null;
      var payload = null;
      try {
        res = await fetch('/api/v1/auth/login', {
          method: 'POST',
          credentials: 'same-origin',
          headers: {
            'Content-Type': 'application/json',
            Accept: 'application/json'
          },
          body: JSON.stringify({ email: email, password: password })
        });
        try {
          payload = await res.json();
        } catch (_parseErr) {
          payload = null;
        }
      } catch (_netErr) {
        busy = false;
        go.classList.remove('busy');
        go.removeAttribute('aria-label');
        showError(msg('networkError', 'Không thể kết nối máy chủ API. Kiểm tra dịch vụ đang chạy.'));
        return;
      }

      if (!root.isConnected) return;
      go.classList.remove('busy');

      if (res && res.ok) {
        var user = (payload && payload.user) || {};
        var role = user.role || 'SYSTEM_OWNER';
        try {
          global.localStorage.setItem('datamars_role', role);
          global.localStorage.setItem('datamars_user', JSON.stringify({
            user_id: user.user_id || '',
            role: role,
            email: email,
            logged_in_at: new Date().toISOString()
          }));
        } catch (_storageErr) {
          // Ignore private-browsing storage failure
        }

        if (hiAv) {
          hiAv.textContent = email.slice(0, 2).toUpperCase();
        }
        if (hiTitle) {
          hiTitle.textContent = msg('welcomeUser', 'Xin chào, ') + email.split('@')[0];
        }
        if (hiSub) {
          hiSub.textContent = role + ' · ' + msg('sessionReady', 'Phiên HS256 JWT 15 phút đã sẵn sàng');
        }

        go.classList.add('ok');
        go.setAttribute('aria-label', msg('signedIn', 'Đăng nhập thành công'));

        var targetUrl = safeNextUrl();
        redirectTimer = global.setTimeout(function () {
          if (!root.isConnected) return;
          root.classList.add('is-in');
          form.inert = true;
          hi.setAttribute('aria-hidden', 'false');
          if (enterBtn) enterBtn.tabIndex = 0;
          if (backBtn) backBtn.tabIndex = 0;
          if (enterBtn) enterBtn.focus({ preventScroll: true });

          redirectTimer = global.setTimeout(function () {
            if (root.isConnected && root.classList.contains('is-in')) {
              global.location.assign(targetUrl);
            }
          }, 900);
        }, 550);
        return;
      }

      busy = false;
      go.removeAttribute('aria-label');

      if (res && res.status === 429) {
        showError(msg('rateLimited', 'Quá nhiều lần thử. Vui lòng chờ vài giây rồi thử lại.'));
        return;
      }

      left = Math.max(0, left - 1);
      var detail = (payload && payload.detail) ? payload.detail : '';
      if (res && res.status === 401) {
        showError(msg('invalidCreds', 'Email hoặc mật khẩu không đúng') + (left > 0 ? ' · ' + left + ' ' + msg('triesLeft', 'lần thử còn lại') : ''));
      } else {
        showError(detail || msg('serverError', 'Không thể đăng nhập (HTTP ' + (res ? res.status : 0) + ')'));
      }
      pw.select();
    });

    root.addEventListener('animationend', function (e) {
      if (e.target === root) root.classList.remove('shake');
    });

    if (enterBtn) {
      enterBtn.addEventListener('click', function () {
        global.clearTimeout(redirectTimer);
        global.location.assign(safeNextUrl());
      });
    }

    if (backBtn) {
      backBtn.addEventListener('click', function () {
        global.clearTimeout(redirectTimer);
        root.classList.remove('is-in');
        form.inert = false;
        hi.setAttribute('aria-hidden', 'true');
        if (enterBtn) enterBtn.tabIndex = -1;
        backBtn.tabIndex = -1;
        go.classList.remove('ok');
        go.removeAttribute('aria-label');
        busy = false;
        left = 5;
        pw.value = '';
        clearError();
        pw.focus({ preventScroll: true });
      });
    }
  }

  document.addEventListener('DOMContentLoaded', function () {
    document.querySelectorAll('.u062').forEach(initSignInCard);
  });
})(window);
