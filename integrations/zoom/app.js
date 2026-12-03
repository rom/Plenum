/*
 * Plenum Zoom App. In a meeting it shows the participant view (joined
 * with the presentation's code); the host can switch to the big screen
 * (for example to share it). The embed link is pasted once and kept in
 * this device's local storage.
 */
(function () {
  'use strict';
  var P = window.Plenum;
  var Z = window.zoomSdk;
  var $ = function (id) { return document.getElementById(id); };
  var token = P.embedToken(P.load('zoom:embed') || '');
  var info = null;
  var view = 'participant';

  function settings(msg) {
    $('stage').hidden = true;
    $('toolbar').hidden = true;
    $('settings').hidden = false;
    $('embed').value = token ? P.embedURL(token) : '';
    $('embed-error').textContent = msg || '';
  }

  function show() {
    if (!token || !info) return settings();
    $('settings').hidden = true;
    $('toolbar').hidden = false;
    if (view === 'screen') P.frame($('stage'), P.embedURL(token), P.t('bigScreen'));
    else P.frame($('stage'), location.origin + '/embed/j/' + encodeURIComponent(info.code), P.t('participantView'));
  }

  function load() {
    if (!token) return settings();
    P.embedInfo(token).then(function (f) {
      info = f;
      show();
    }, function (err) {
      var kind = P.problem(err);
      settings(P.t(kind === 'expired' ? 'invalidLink' : kind));
    });
  }

  $('form').addEventListener('submit', function (e) {
    e.preventDefault();
    var t = P.embedToken($('embed').value);
    if (!t) {
      $('embed-error').textContent = P.t('invalidLink');
      $('embed').focus();
      return;
    }
    token = t;
    P.store('zoom:embed', t);
    load();
  });
  $('to-participant').addEventListener('click', function () { view = 'participant'; show(); });
  $('to-screen').addEventListener('click', function () { view = 'screen'; show(); });
  $('open-settings').addEventListener('click', function () { settings(); });

  function start(lang, ctx) {
    P.setLang(lang);
    P.translate();
    // Outside a meeting (the Zoom client's app panel) the big screen is the
    // more useful default for presenters preparing a session.
    if (ctx && ctx !== 'inMeeting') view = 'screen';
    load();
  }

  if (Z && Z.config) {
    Z.config({ capabilities: ['getRunningContext', 'getUserContext'], version: '0.16.0' })
      .then(function () { return Z.getRunningContext(); })
      .then(function (r) { start(navigator.language, r && r.context); }, function () { start(navigator.language, ''); });
  } else {
    start(navigator.language, '');
  }
})();
