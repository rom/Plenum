// Applies the stored appearance (colour theme of the application) before the
// first paint, so the page does not flash light and then turn dark. A plain
// script, loaded from <head> before the app (the Content-Security-Policy
// allows no inline scripts). Mirrors documentTheme() in src/lib/uitheme.ts;
// tests/uitheme.test.ts checks that both agree.
(function () {
  try {
    var p = location.pathname;
    // Audience pages (join, phones, big screen, embeds, shared results) keep
    // the presentation's theme.
    if (/^\/(?:j\/|join\/|q\/?$|screen\/|rehearse\/[^/]+\/screen\/?$|embed(?:\/|$)|s\/)/.test(p) || /^\/?$/.test(p)) return;
    if (/^\/(?:(?=[0-9A-Za-z]*[0-9])[0-9A-Za-z]{4,12}|[A-Z]{4,12})\/?$/.test(p)) return;
    var v = window.localStorage.getItem('plenum:ui-theme') || 'system';
    if (!/^[a-z]{2,24}$/.test(v)) v = 'system';
    if (v === 'system') v = window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
    if (/^\/(?:login|reset-password|unsubscribe)\/?$/.test(p)) v = v === 'light' ? 'lavender' : v === 'dark' ? 'midnight' : v;
    document.documentElement.setAttribute('data-theme', v);
  } catch (e) {
    /* storage blocked: the default theme */
  }
})();
