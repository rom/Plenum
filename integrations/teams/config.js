/*
 * Teams tab configuration page: the meeting organiser pastes the embed
 * link of a Plenum presentation. The tab then shows the big screen on the
 * meeting stage and the participant view (joined automatically) in the
 * side panel. See tab.js.
 */
(function () {
  'use strict';
  var P = window.Plenum;
  var T = window.microsoftTeams;
  var $ = function (id) { return document.getElementById(id); };
  var chosen = null; // { token, title, id }
  var timer = 0;

  function check() {
    var token = P.embedToken($('embed').value);
    chosen = null;
    $('embed-error').textContent = '';
    $('status').textContent = '';
    T.pages.config.setValidityState(false);
    if (!$('embed').value.trim()) return;
    if (!token) {
      $('embed-error').textContent = P.t('invalidLink');
      return;
    }
    P.embedInfo(token).then(function (f) {
      chosen = { token: token, title: String(f.title || 'Plenum').slice(0, 100), id: String(f.id || '') };
      $('status').textContent = chosen.title;
      T.pages.config.setValidityState(true);
    }, function (err) {
      var kind = P.problem(err);
      $('embed-error').textContent = P.t(kind === 'expired' ? 'invalidLink' : kind);
    });
  }

  T.app.initialize().then(function () {
    return T.app.getContext();
  }).then(function (ctx) {
    P.setLang((ctx && ctx.app && ctx.app.locale) || '');
    P.translate();
    $('form').addEventListener('submit', function (e) { e.preventDefault(); });
    $('embed').addEventListener('input', function () {
      clearTimeout(timer);
      timer = setTimeout(check, 300);
    });
    T.pages.config.registerOnSaveHandler(function (save) {
      if (!chosen) {
        save.notifyFailure('invalid');
        return;
      }
      var content = location.origin + '/integrations/teams/tab.html?embed=' + encodeURIComponent(chosen.token);
      T.pages.config.setConfig({
        entityId: 'plenum-' + chosen.id,
        contentUrl: content,
        websiteUrl: P.embedURL(chosen.token),
        suggestedDisplayName: chosen.title
      }).then(function () { save.notifySuccess(); }, function () { save.notifyFailure('save'); });
    });
    T.app.notifySuccess();
  });
})();
