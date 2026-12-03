/*
 * Plenum PowerPoint content add-in.
 *
 * Shows the big screen of a Plenum presentation (its embed link) inside a
 * slide. "Advance together": when the slide show moves to a PowerPoint
 * slide listed in the mapping, the add-in asks Plenum to go to the mapped
 * Plenum slide, authorised by the presenter's remote link.
 *
 * What is stored where:
 * - the embed link and the mapping are document settings (saved in the
 *   .pptx, so the deck shows the poll wherever it is opened; an embed link
 *   is display-only and can be revoked in Plenum);
 * - the remote link can control the presentation, so it is kept in this
 *   device's local storage only and never written into the file.
 */
(function () {
  'use strict';
  var P = window.Plenum;
  var $ = function (id) { return document.getElementById(id); };
  var state = { embed: null, mapping: [], remote: null, slides: [], lastPpt: -1 };
  var docSettings = null; // Office.context.document.settings when hosted

  function presID(token) {
    return token ? token.split(':')[1] || '' : '';
  }

  function getSetting(k) {
    if (docSettings) return docSettings.get(k);
    var v = P.load('ppt:' + k);
    try { return v ? JSON.parse(v) : null; } catch (e) { return null; }
  }

  function setSettings(values, done) {
    for (var k in values) {
      if (docSettings) docSettings.set(k, values[k]);
      else P.store('ppt:' + k, JSON.stringify(values[k]));
    }
    if (docSettings) docSettings.saveAsync(function () { done && done(); });
    else if (done) done();
  }

  function cleanMapping(m) {
    var out = [];
    if (!Array.isArray(m)) return out;
    for (var i = 0; i < m.length && out.length < 500; i++) {
      var ppt = parseInt(m[i] && m[i].ppt, 10);
      var slide = String((m[i] && m[i].slide) || '');
      if (ppt >= 1 && ppt <= 9999 && /^[A-Za-z0-9_-]{1,64}$/.test(slide)) out.push({ ppt: ppt, slide: slide });
    }
    return out;
  }

  // showStage checks the embed link before showing the big screen, so an
  // expired or revoked link, embedding switched off or an unreachable
  // server get a clear message instead of an empty frame.
  function showStage() {
    if (!state.embed) return showSettings();
    return P.embedInfo(state.embed).then(function (f) {
      $('settings').hidden = true;
      $('notice').hidden = true;
      P.frame($('stage'), P.embedURL(state.embed), 'Plenum');
      var running = !!(f && f.state && f.state.active);
      $('banner').textContent = running ? '' : P.t('notRunning');
      $('banner').hidden = running;
      $('toolbar').hidden = false;
    }, function (err) {
      showNotice(P.problem(err));
    });
  }

  function showNotice(kind) {
    $('stage').hidden = true;
    $('toolbar').hidden = true;
    $('settings').hidden = true;
    $('notice').hidden = false;
    $('notice-text').textContent = P.t(kind);
    // An expired link needs a new one, not another try.
    $('retry').hidden = kind === 'expired';
    (kind === 'expired' ? $('notice-settings') : $('retry')).focus();
  }

  function showSettings() {
    $('stage').hidden = true;
    $('toolbar').hidden = true;
    $('notice').hidden = true;
    $('settings').hidden = false;
    $('embed').value = state.embed ? P.embedURL(state.embed) : '';
    $('remote').value = state.remote ? location.origin + '/remote#' + state.remote : '';
    renderRows();
    if (!state.embed) $('status').textContent = P.t('notConfigured');
  }

  function slideOptions(selected) {
    var html = '<option value="">' + escapeHTML(P.t('none')) + '</option>';
    for (var i = 0; i < state.slides.length; i++) {
      var s = state.slides[i];
      html += '<option value="' + escapeHTML(s.id) + '"' + (s.id === selected ? ' selected' : '') + '>' +
        (s.index + 1) + '. ' + escapeHTML(s.title || s.type) + '</option>';
    }
    return html;
  }

  function escapeHTML(s) {
    return String(s).replace(/[&<>"']/g, function (c) {
      return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c];
    });
  }

  function renderRows() {
    var body = $('rows');
    body.textContent = '';
    state.mapping.forEach(function (m, i) { addRow(m, i); });
  }

  function addRow(m, i) {
    var tr = document.createElement('tr');
    var n = i + 1;
    tr.innerHTML =
      '<td><input type="number" min="1" max="9999" inputmode="numeric" class="ppt" aria-label="' + escapeHTML(P.t('pptSlide') + ' ' + n) + '"></td>' +
      '<td><select class="slide" aria-label="' + escapeHTML(P.t('plenumSlide') + ' ' + n) + '">' + slideOptions(m.slide) + '</select></td>' +
      '<td><button type="button" class="ghost del">' + escapeHTML(P.t('remove')) + '</button></td>';
    tr.querySelector('.ppt').value = m.ppt || '';
    tr.querySelector('.del').addEventListener('click', function () {
      tr.remove();
    });
    $('rows').appendChild(tr);
  }

  function readRows() {
    var out = [];
    var trs = $('rows').querySelectorAll('tr');
    for (var i = 0; i < trs.length; i++) {
      out.push({ ppt: trs[i].querySelector('.ppt').value, slide: trs[i].querySelector('.slide').value });
    }
    return cleanMapping(out);
  }

  function loadSlides() {
    if (!state.remote) {
      state.slides = [];
      return Promise.resolve();
    }
    return P.remoteSlides(state.remote).then(function (list) {
      state.slides = Array.isArray(list) ? list : [];
    }, function () {
      state.slides = [];
    });
  }

  function save(ev) {
    ev.preventDefault();
    $('embed-error').textContent = '';
    $('remote-error').textContent = '';
    var embed = P.embedToken($('embed').value);
    var remoteText = $('remote').value.trim();
    var remote = remoteText ? P.remoteToken(remoteText) : null;
    if (!embed) {
      $('embed-error').textContent = P.t('invalidLink');
      $('embed').setAttribute('aria-invalid', 'true');
      $('embed').focus();
      return;
    }
    $('embed').removeAttribute('aria-invalid');
    if (remoteText && !remote) {
      $('remote-error').textContent = P.t('invalidLink');
      $('remote').focus();
      return;
    }
    P.embedInfo(embed).then(function () {
      state.embed = embed;
      state.remote = remote;
      state.mapping = readRows();
      P.store('remote:' + presID(embed), remote);
      setSettings({ embed: embed, mapping: state.mapping }, function () {
        $('status').textContent = P.t('saved');
        loadSlides().then(renderRows);
      });
    }, function (err) {
      var kind = P.problem(err);
      $('embed-error').textContent = P.t(kind === 'expired' ? 'invalidLink' : kind);
      $('embed').focus();
    });
  }

  // onSlideChanged follows the slide show: PowerPoint reports the selected
  // slide (1-based index) when the show advances.
  function onSlideChanged() {
    if (!state.remote || !state.mapping.length || !window.Office || !Office.context || !Office.context.document) return;
    Office.context.document.getSelectedDataAsync(Office.CoercionType.SlideRange, function (r) {
      if (r.status !== Office.AsyncResultStatus.Succeeded || !r.value || !r.value.slides || !r.value.slides.length) return;
      var ppt = r.value.slides[0].index;
      if (ppt === state.lastPpt) return;
      state.lastPpt = ppt;
      var target = null;
      for (var i = 0; i < state.mapping.length; i++) if (state.mapping[i].ppt === ppt) target = state.mapping[i].slide;
      if (!target) return;
      for (var j = 0; j < state.slides.length; j++) {
        if (state.slides[j].id === target) {
          P.remoteGoto(state.remote, state.slides[j].index).catch(function () { /* expired or revoked: ignore */ });
          return;
        }
      }
    });
  }

  function init(hostLang) {
    P.setLang(hostLang);
    P.translate();
    state.embed = P.embedToken(getSetting('embed') || '');
    state.mapping = cleanMapping(getSetting('mapping'));
    state.remote = P.remoteToken(P.load('remote:' + presID(state.embed)) || '');
    $('form').addEventListener('submit', save);
    $('add-row').addEventListener('click', function () { addRow({ ppt: '', slide: '' }, $('rows').children.length); });
    $('show').addEventListener('click', showStage);
    $('open-settings').addEventListener('click', showSettings);
    $('notice-settings').addEventListener('click', showSettings);
    $('retry').addEventListener('click', showStage);
    loadSlides().then(function () {
      if (state.embed) showStage();
      else showSettings();
    });
    if (window.Office && Office.context && Office.context.document && Office.EventType) {
      Office.context.document.addHandlerAsync(Office.EventType.DocumentSelectionChanged, onSlideChanged);
      if (Office.EventType.ActiveViewChanged) {
        Office.context.document.addHandlerAsync(Office.EventType.ActiveViewChanged, function (e) {
          // No settings button during the slide show.
          $('toolbar').hidden = e.activeView === 'read' || $('stage').hidden;
          onSlideChanged();
        });
      }
    }
  }

  if (window.Office && Office.onReady) {
    Office.onReady(function () {
      var ctx = Office.context || {};
      docSettings = ctx.document && ctx.document.settings ? ctx.document.settings : null;
      init(ctx.displayLanguage || '');
    });
  } else {
    init('');
  }
})();
