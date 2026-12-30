(function () {
  try {
    var savedTheme = localStorage.getItem('theme')
    var prefersDark = window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches
    var useDark = savedTheme === 'dark' || (!savedTheme && prefersDark)
    document.documentElement.classList.toggle('dark', useDark)
    document.documentElement.style.colorScheme = useDark ? 'dark' : 'light'
  } catch (_) {
    // Keep first paint resilient when storage or media queries are unavailable.
  }
})()

// Before Vue Router is available, a missing entry module would otherwise
// leave an empty document. Never reload a mounted checkout or retry a POST.
;(function () {
  var key = 'chunk_reload_attempted'
  var boot = new URL(location.href)
  var retrying = boot.searchParams.has('__chunk_reload')
  function onError(event) {
    var target = event.target
    if (!(target instanceof HTMLScriptElement) || target.type !== 'module') return
    var script = new URL(target.src, location.href)
    if (script.origin !== location.origin || !script.pathname.startsWith('/assets/')) return
    if (retrying || !document.getElementById('startup-recovery')) return
    try {
      var now = Date.now()
      if (now - Number(sessionStorage.getItem(key)) < 60000) return
      sessionStorage.setItem(key, String(now))
      retrying = true
      boot.searchParams.set('__chunk_reload', String(now))
      setTimeout(function () {
        if (document.getElementById('startup-recovery')) location.replace(boot.href)
      }, 1200)
    } catch (_) {
      // Manual retry remains available when storage is blocked.
    }
  }
  window.addEventListener('error', onError, true)
  window.addEventListener('load', function () { window.removeEventListener('error', onError, true) }, { once: true })
})()
