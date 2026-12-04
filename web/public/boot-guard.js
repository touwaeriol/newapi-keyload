/*
 * Prototype boot guard. Loaded before the app bundles (plain <script>, not module/defer).
 * 1) Sandboxed iframes without allow-same-origin throw SecurityError on localStorage /
 *    sessionStorage / document.cookie. Probe each one and, when it throws, replace it with an
 *    in-memory implementation so the app still renders (state just is not persisted).
 * 2) window.onerror / unhandledrejection: show the error on the page instead of a blank screen.
 * 3) Sandboxed iframes without allow-forms: native form submission is blocked; re-dispatch it (see below).
 */
;(function () {
  'use strict'
  function memoryStorage() {
    var data = Object.create(null)
    var api = {
      getItem: function (k) { k = String(k); return k in data ? data[k] : null },
      setItem: function (k, v) { data[String(k)] = String(v) },
      removeItem: function (k) { delete data[String(k)] },
      clear: function () { data = Object.create(null) },
      key: function (i) { var ks = Object.keys(data); return i < ks.length ? ks[i] : null },
    }
    Object.defineProperty(api, 'length', { get: function () { return Object.keys(data).length } })
    return api
  }
  var fallback = []
  ;['localStorage', 'sessionStorage'].forEach(function (name) {
    try {
      var s = window[name]
      var probe = '__kd_probe__'
      s.setItem(probe, '1')
      s.removeItem(probe)
    } catch (e) {
      try {
        Object.defineProperty(window, name, { value: memoryStorage(), configurable: true })
        fallback.push(name)
      } catch (e2) { /* nothing more we can do */ }
    }
  })
  try {
    void document.cookie
  } catch (e) {
    var jar = Object.create(null)
    try {
      Object.defineProperty(document, 'cookie', {
        configurable: true,
        get: function () { return Object.keys(jar).map(function (k) { return k + '=' + jar[k] }).join('; ') },
        set: function (v) {
          var pair = String(v).split(';')[0]
          var i = pair.indexOf('=')
          if (i < 0) return
          var k = pair.slice(0, i).trim()
          var val = pair.slice(i + 1).trim()
          if (/max-age=0|expires=thu, 01 jan 1970/i.test(String(v))) delete jar[k]
          else jar[k] = val
        },
      })
      fallback.push('cookie')
    } catch (e2) { /* ignore */ }
  }
  window.__KD_STORAGE_FALLBACK__ = fallback

  // 3) Sandboxed iframes without allow-forms block native form submission *before* the submit
  //    event fires, so React's onSubmit never runs (login, save buttons do nothing). Probe it, and
  //    when blocked, turn submit-button clicks / Enter in inputs / requestSubmit() into a dispatched
  //    submit event (the app always preventDefaults it and handles it in JS; nothing is posted).
  var formsBlocked = false
  try {
    var probeForm = document.createElement('form')
    var fired = false
    probeForm.addEventListener('submit', function (e) { fired = true; e.preventDefault() })
    probeForm.style.display = 'none'
    ;(document.body || document.documentElement).appendChild(probeForm)
    if (typeof probeForm.requestSubmit === 'function') probeForm.requestSubmit()
    else fired = true // very old engines: assume forms work
    probeForm.remove()
    formsBlocked = !fired
  } catch (e) { formsBlocked = false }
  if (formsBlocked) {
    fallback.push('forms')
    var dispatchSubmit = function (form, submitter) {
      var ev
      try { ev = new SubmitEvent('submit', { bubbles: true, cancelable: true, submitter: submitter || null }) }
      catch (e) { ev = new Event('submit', { bubbles: true, cancelable: true }) }
      form.dispatchEvent(ev)
    }
    var isSubmitControl = function (el) {
      return el && (el.tagName === 'BUTTON' || el.tagName === 'INPUT') && String(el.type).toLowerCase() === 'submit'
    }
    // bubble phase on window: runs after the app's own handlers, and only if none of them prevented it
    window.addEventListener('click', function (e) {
      if (e.defaultPrevented || e.button !== 0) return
      var el = e.target && e.target.closest ? e.target.closest('button, input') : null
      if (!isSubmitControl(el) || el.disabled || !el.form) return
      e.preventDefault() // the native submission would only be blocked (and logged) anyway
      var form = el.form
      setTimeout(function () { dispatchSubmit(form, el) }, 0)
    })
    window.addEventListener('keydown', function (e) {
      if (e.defaultPrevented || e.key !== 'Enter' || e.isComposing || e.shiftKey || e.ctrlKey || e.altKey || e.metaKey) return
      var el = e.target
      if (!el || el.tagName !== 'INPUT' || !el.form) return
      var t = String(el.type).toLowerCase()
      if (['button', 'checkbox', 'radio', 'file', 'submit', 'reset', 'image', 'color', 'range'].indexOf(t) >= 0) return
      var form = el.form
      var submitter = null
      for (var i = 0; i < form.elements.length; i++) { if (isSubmitControl(form.elements[i])) { submitter = form.elements[i]; break } }
      if (submitter && submitter.disabled) return
      e.preventDefault()
      setTimeout(function () { dispatchSubmit(form, submitter) }, 0)
    })
    try {
      HTMLFormElement.prototype.requestSubmit = function (submitter) { dispatchSubmit(this, submitter) }
    } catch (e) { /* ignore */ }
  }

  function show(msg) {
    try {
      var root = document.getElementById('root')
      // only take over the page when the app has not rendered anything
      if (root && root.childElementCount > 0) return
      var box = document.getElementById('kd-boot-error')
      if (!box) {
        box = document.createElement('div')
        box.id = 'kd-boot-error'
        box.setAttribute('style', 'font:14px/1.6 system-ui,sans-serif;max-width:760px;margin:48px auto;padding:20px 24px;border:1px solid #f3b4b4;border-radius:10px;background:#fff6f6;color:#7a1f1f;white-space:pre-wrap;word-break:break-word')
        box.textContent = '原型加载出错（不是白屏，请把下面的信息发给开发）：\n'
        ;(document.body || document.documentElement).appendChild(box)
      }
      box.textContent += '\n' + msg
    } catch (e) { /* ignore */ }
  }
  window.__KD_SHOW_BOOT_ERROR__ = show
  window.addEventListener('error', function (ev) {
    if (ev && ev.target && ev.target !== window && (ev.target.src || ev.target.href)) {
      show('资源加载失败：' + (ev.target.src || ev.target.href))
      return
    }
    show((ev && ev.message) || '未知错误' + (ev && ev.filename ? '\n  at ' + ev.filename + ':' + ev.lineno : ''))
  }, true)
  window.addEventListener('unhandledrejection', function (ev) {
    var r = ev && ev.reason
    var text = (r && (r.stack || r.message)) || String(r)
    // chunk load failures make the page blank; other rejections are handled by the app
    if (/ChunkLoadError|Loading (CSS )?chunk|dynamically imported module|Failed to fetch/i.test(text)) show('分块加载失败：' + text)
  })
})()
