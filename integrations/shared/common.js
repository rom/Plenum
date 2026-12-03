/*
 * Plenum integrations: helpers shared by the PowerPoint add-in, the Teams
 * meeting app and the Zoom App pages. These pages are served by Plenum
 * itself (/integrations/...), so every API call is same-origin and no
 * cookie is used: embed and remote links are the only credentials.
 */
(function () {
  'use strict';

  var EMBED_RE = /^e1:[A-Za-z0-9_:-]{8,400}\.[A-Za-z0-9_-]{16,64}$/;
  var REMOTE_RE = /^r1:[A-Za-z0-9_:-]{8,400}\.[A-Za-z0-9_-]{16,64}$/;

  var STRINGS = {
    en: {
      addRow: 'Add mapping', bigScreen: 'Big screen', embedHelp: 'In Plenum, open the presenter console, choose "Embed link" and paste the link here.',
      embedLabel: 'Embed link', invalidLink: 'This link is not valid for this Plenum server, has expired or was revoked.',
      embedOff: 'Embedding is turned off on this Plenum server. Ask your administrator.', expired: 'This embed link has expired or was revoked. Create a new one in the Plenum presenter console and paste it in Settings.', notRunning: 'The presentation is not running in Plenum yet. Start it in the presenter console; this view follows automatically.', retry: 'Try again', unreachable: 'Plenum cannot be reached. Check the network connection and try again.',
      mapping: 'Advance together: PowerPoint slide → Plenum slide', none: '(do nothing)', notConfigured: 'Not set up yet: paste an embed link.',
      participantView: 'Participant view', plenumSlide: 'Plenum slide', pptSlide: 'PowerPoint slide number', remoteHelp: 'Lets PowerPoint move Plenum to the mapped slide when the slide show advances. Stored on this device only, never in the file.',
      remoteLabel: 'Remote link (optional)', remove: 'Remove', save: 'Save', saved: 'Saved', settings: 'Settings',
      shareToStage: 'Share to stage', show: 'Show', zoomHelp: 'Paste the embed link once; Plenum remembers it on this device.'
    },
    sv: {
      addRow: 'Lägg till koppling', bigScreen: 'Storbild', embedHelp: 'Öppna presentatörsvyn i Plenum, välj "Inbäddningslänk" och klistra in länken här.',
      embedLabel: 'Inbäddningslänk', invalidLink: 'Länken gäller inte för den här Plenum-servern, har gått ut eller har återkallats.',
      embedOff: 'Inbäddning är avstängd på den här Plenum-servern. Fråga din administratör.', expired: 'Inbäddningslänken har gått ut eller återkallats. Skapa en ny i presentatörsvyn i Plenum och klistra in den under Inställningar.', notRunning: 'Presentationen körs inte i Plenum ännu. Starta den i presentatörsvyn; den här vyn följer med automatiskt.', retry: 'Försök igen', unreachable: 'Det går inte att nå Plenum. Kontrollera nätverksanslutningen och försök igen.',
      mapping: 'Byt bild samtidigt: PowerPoint-bild → Plenum-bild', none: '(gör ingenting)', notConfigured: 'Inte inställt ännu: klistra in en inbäddningslänk.',
      participantView: 'Deltagarvy', plenumSlide: 'Plenum-bild', pptSlide: 'PowerPoint-bildnummer', remoteHelp: 'Låter PowerPoint flytta Plenum till kopplad bild när bildspelet går vidare. Sparas bara på den här enheten, aldrig i filen.',
      remoteLabel: 'Fjärrlänk (valfri)', remove: 'Ta bort', save: 'Spara', saved: 'Sparat', settings: 'Inställningar',
      shareToStage: 'Dela till scenen', show: 'Visa', zoomHelp: 'Klistra in inbäddningslänken en gång; Plenum kommer ihåg den på den här enheten.'
    },
    nb: {
      addRow: 'Legg til kobling', bigScreen: 'Storskjerm', embedHelp: 'Åpne presentatørvisningen i Plenum, velg «Innebyggingslenke» og lim inn lenken her.',
      embedLabel: 'Innebyggingslenke', invalidLink: 'Lenken gjelder ikke for denne Plenum-serveren, er utløpt eller trukket tilbake.',
      embedOff: 'Innebygging er slått av på denne Plenum-serveren. Spør administratoren.', expired: 'Innebyggingslenken er utløpt eller trukket tilbake. Lag en ny i presentatørvisningen i Plenum og lim den inn under Innstillinger.', notRunning: 'Presentasjonen kjører ikke i Plenum ennå. Start den i presentatørvisningen; denne visningen følger med automatisk.', retry: 'Prøv igjen', unreachable: 'Får ikke kontakt med Plenum. Kontroller nettverkstilkoblingen og prøv igjen.',
      mapping: 'Bytt lysbilde samtidig: PowerPoint-lysbilde → Plenum-lysbilde', none: '(gjør ingenting)', notConfigured: 'Ikke satt opp ennå: lim inn en innebyggingslenke.',
      participantView: 'Deltakervisning', plenumSlide: 'Plenum-lysbilde', pptSlide: 'PowerPoint-lysbildenummer', remoteHelp: 'Lar PowerPoint flytte Plenum til koblet lysbilde når fremvisningen går videre. Lagres bare på denne enheten, aldri i filen.',
      remoteLabel: 'Fjernkontrollenke (valgfri)', remove: 'Fjern', save: 'Lagre', saved: 'Lagret', settings: 'Innstillinger',
      shareToStage: 'Del til scenen', show: 'Vis', zoomHelp: 'Lim inn innebyggingslenken én gang; Plenum husker den på denne enheten.'
    },
    da: {
      addRow: 'Tilføj kobling', bigScreen: 'Storskærm', embedHelp: 'Åbn præsentationsvisningen i Plenum, vælg "Indlejringslink" og indsæt linket her.',
      embedLabel: 'Indlejringslink', invalidLink: 'Linket gælder ikke for denne Plenum-server, er udløbet eller tilbagekaldt.',
      embedOff: 'Indlejring er slået fra på denne Plenum-server. Spørg din administrator.', expired: 'Indlejringslinket er udløbet eller tilbagekaldt. Opret et nyt i præsentationsvisningen i Plenum, og indsæt det under Indstillinger.', notRunning: 'Præsentationen kører ikke i Plenum endnu. Start den i præsentationsvisningen; denne visning følger automatisk med.', retry: 'Prøv igen', unreachable: 'Plenum kan ikke nås. Kontrollér netværksforbindelsen, og prøv igen.',
      mapping: 'Skift dias samtidig: PowerPoint-dias → Plenum-dias', none: '(gør ingenting)', notConfigured: 'Ikke sat op endnu: indsæt et indlejringslink.',
      participantView: 'Deltagervisning', plenumSlide: 'Plenum-dias', pptSlide: 'PowerPoint-diasnummer', remoteHelp: 'Lader PowerPoint flytte Plenum til det koblede dias, når diasshowet går videre. Gemmes kun på denne enhed, aldrig i filen.',
      remoteLabel: 'Fjernbetjeningslink (valgfrit)', remove: 'Fjern', save: 'Gem', saved: 'Gemt', settings: 'Indstillinger',
      shareToStage: 'Del til scenen', show: 'Vis', zoomHelp: 'Indsæt indlejringslinket én gang; Plenum husker det på denne enhed.'
    },
    fi: {
      addRow: 'Lisää kytkentä', bigScreen: 'Valkokangas', embedHelp: 'Avaa Plenumin esittäjänäkymä, valitse "Upotuslinkki" ja liitä linkki tähän.',
      embedLabel: 'Upotuslinkki', invalidLink: 'Linkki ei kelpaa tälle Plenum-palvelimelle, on vanhentunut tai peruttu.',
      embedOff: 'Upottaminen ei ole käytössä tällä Plenum-palvelimella. Kysy ylläpitäjältä.', expired: 'Upotuslinkki on vanhentunut tai peruttu. Luo uusi Plenumin esittäjänäkymässä ja liitä se kohtaan Asetukset.', notRunning: 'Esitys ei ole vielä käynnissä Plenumissa. Käynnistä se esittäjänäkymässä; tämä näkymä seuraa automaattisesti.', retry: 'Yritä uudelleen', unreachable: 'Plenumiin ei saada yhteyttä. Tarkista verkkoyhteys ja yritä uudelleen.',
      mapping: 'Vaihda dia yhdessä: PowerPoint-dia → Plenum-dia', none: '(ei mitään)', notConfigured: 'Ei vielä määritetty: liitä upotuslinkki.',
      participantView: 'Osallistujanäkymä', plenumSlide: 'Plenum-dia', pptSlide: 'PowerPoint-dian numero', remoteHelp: 'PowerPoint siirtää Plenumin kytkettyyn diaan, kun diaesitys etenee. Tallennetaan vain tälle laitteelle, ei koskaan tiedostoon.',
      remoteLabel: 'Kaukosäädinlinkki (valinnainen)', remove: 'Poista', save: 'Tallenna', saved: 'Tallennettu', settings: 'Asetukset',
      shareToStage: 'Jaa lavalle', show: 'Näytä', zoomHelp: 'Liitä upotuslinkki kerran; Plenum muistaa sen tällä laitteella.'
    }
  };

  function pickLang(hint) {
    var cands = [hint, navigator.language].concat(navigator.languages || []);
    for (var i = 0; i < cands.length; i++) {
      var l = String(cands[i] || '').toLowerCase().slice(0, 2);
      if (l === 'no' || l === 'nn') l = 'nb';
      if (STRINGS[l]) return l;
    }
    return 'en';
  }

  var lang = pickLang('');

  function t(key) {
    return (STRINGS[lang] && STRINGS[lang][key]) || STRINGS.en[key] || key;
  }

  // tokenFrom accepts a bare token or a link to this server whose fragment
  // holds the token (https://plenum.example/embed#e1:...).
  function tokenFrom(text, re, path) {
    text = String(text || '').trim();
    if (re.test(text)) return text;
    var u;
    try {
      u = new URL(text);
    } catch (e) {
      return null;
    }
    if (u.origin !== location.origin || u.pathname !== path) return null;
    var h = '';
    try {
      h = decodeURIComponent(u.hash.slice(1));
    } catch (e) {
      return null;
    }
    return re.test(h) ? h : null;
  }

  function request(method, path, headers, body) {
    var h = { Accept: 'application/json' };
    for (var k in headers || {}) h[k] = headers[k];
    if (body !== undefined) h['Content-Type'] = 'application/json';
    return fetch(path, { method: method, headers: h, credentials: 'omit', cache: 'no-store', body: body === undefined ? undefined : JSON.stringify(body) })
      .then(function (r) {
        if (!r.ok) {
          var err = new Error('HTTP ' + r.status);
          err.status = r.status;
          throw err;
        }
        return r.json();
      });
  }

  function storage() {
    try {
      return window.localStorage;
    } catch (e) {
      return null;
    }
  }

  window.Plenum = {
    t: t,
    setLang: function (hint) {
      lang = pickLang(hint);
      document.documentElement.lang = lang;
    },
    translate: function (root) {
      var els = (root || document).querySelectorAll('[data-t]');
      for (var i = 0; i < els.length; i++) els[i].textContent = t(els[i].getAttribute('data-t'));
    },
    embedToken: function (text) {
      return tokenFrom(text, EMBED_RE, '/embed');
    },
    remoteToken: function (text) {
      return tokenFrom(text, REMOTE_RE, '/remote');
    },
    // problem names the message for a failed request: an expired or
    // revoked link (401/403), embedding switched off (404), or Plenum not
    // reachable (no answer, or a proxy error).
    problem: function (err) {
      var st = err && err.status;
      if (st === 401 || st === 403) return 'expired';
      if (st === 404) return 'embedOff';
      return 'unreachable';
    },
    embedURL: function (token) {
      return location.origin + '/embed#' + encodeURIComponent(token);
    },
    // embedInfo returns the big-screen frame (title, code, slide) of a link.
    embedInfo: function (token) {
      return request('GET', '/api/v1/embed', { 'X-Embed-Token': token });
    },
    remoteSlides: function (token) {
      return request('GET', '/api/v1/remote/slides', { 'X-Remote-Token': token });
    },
    remoteGoto: function (token, index) {
      return request('POST', '/api/v1/remote/control', { 'X-Remote-Token': token }, { action: 'goto', index: index });
    },
    load: function (key) {
      var s = storage();
      try {
        return s ? s.getItem('plenum:' + key) : null;
      } catch (e) {
        return null;
      }
    },
    store: function (key, value) {
      var s = storage();
      try {
        if (!s) return;
        if (value) s.setItem('plenum:' + key, value);
        else s.removeItem('plenum:' + key);
      } catch (e) {
        /* private mode: kept in memory only */
      }
    },
    // frame shows url in the full-page iframe of an integration page.
    frame: function (el, url, title) {
      var f = el.querySelector('iframe');
      if (!f) {
        f = document.createElement('iframe');
        f.setAttribute('allow', 'fullscreen');
        el.appendChild(f);
      }
      f.title = title || 'Plenum';
      if (f.getAttribute('src') !== url) f.setAttribute('src', url);
      el.hidden = false;
    }
  };
})();
