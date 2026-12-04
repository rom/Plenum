/*
 * Teams meeting tab. The frame context decides what is shown:
 * - meetingStage: the big screen (embed link, display only);
 * - meetingSidePanel: the participant view, joined with the
 *   presentation's code, so attendees answer without leaving Teams;
 * - chat and details tabs: the big screen.
 * The token comes from the contentUrl saved by config.js.
 */
(function () {
  'use strict';
  var P = window.Plenum;
  var T = window.microsoftTeams;
  var $ = function (id) { return document.getElementById(id); };

  function fail(err) {
    $('stage').hidden = true;
    $('toolbar').hidden = true;
    $('message').hidden = false;
    var kind = err ? P.problem(err) : 'expired';
    $('error').textContent = P.t(kind === 'expired' ? 'invalidLink' : kind);
  }

  var params = new URLSearchParams(location.search);
  var token = P.embedToken(params.get('embed') || '');

  function show(frameContext) {
    if (!token) return fail();
    P.embedInfo(token).then(function (f) {
      if (frameContext === 'sidePanel' || frameContext === 'meetingSidePanel') {
        P.frame($('stage'), location.origin + '/embed/j/' + encodeURIComponent(f.code), P.t('participantView'));
        if (T.meeting && T.meeting.getAppContentStageSharingCapabilities) {
          T.meeting.getAppContentStageSharingCapabilities(function (err, caps) {
            if (!err && caps && caps.doesAppHaveSharePermission) $('toolbar').hidden = false;
          });
        }
      } else {
        P.frame($('stage'), P.embedURL(token), P.t('bigScreen'));
      }
    }, fail);
  }

  $('share').addEventListener('click', function () {
    T.meeting.shareAppContentToStage(function () {}, location.href);
  });

  T.app.initialize().then(function () {
    return T.app.getContext();
  }).then(function (ctx) {
    P.setLang((ctx && ctx.app && ctx.app.locale) || '');
    P.translate();
    show(ctx && ctx.page ? ctx.page.frameContext : 'content');
    T.app.notifySuccess();
  }, function () {
    // Opened outside Teams (for example the website URL): big screen.
    P.translate();
    show('content');
  });
})();
