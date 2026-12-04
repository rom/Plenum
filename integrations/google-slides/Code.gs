/**
 * Plenum for Google Slides (Editor add-on, Apps Script).
 *
 * - "Insert join QR code": adds the presentation's join QR code (linked)
 *   and the join link to the current slide.
 * - "Open presenter": opens the Plenum presenter console.
 * - "Present in Plenum": imports this deck into Plenum
 *   (/present-from?url=...), which only works for decks Plenum may download
 *   (link sharing on, host allow-listed in integrations.present_from).
 *
 * The sidebar asks Plenum (/api/v1/integrations/status) whether the server
 * can be reached, whether the add-on is turned on and whether the
 * presentation with the saved join code is running. That request is made
 * by the sidebar in the browser, so the add-on needs no permission to reach
 * external services.
 *
 * PLENUM_URL is filled in when the source is downloaded from your Plenum
 * server (Admin, Integrations). See docs/INTEGRATIONS.md.
 */
var PLENUM_URL = '{{PUBLIC_URL}}';

// Sidebar and error texts, chosen by the user's Google locale.
var TEXTS_ = {
  en: {
    code: 'Join code', codeHelp: 'The digits shown in the Plenum presenter console.', presenter: 'Presenter console address (optional)',
    save: 'Save', saved: 'Saved', insert: 'Insert join QR code', inserted: 'Inserted', openPresenter: 'Open presenter', presentFrom: 'Present in Plenum',
    retry: 'Check again', checking: 'Checking Plenum…', live: 'The presentation is running.', notRunning: 'The presentation is not running. Start it in the Plenum presenter console.',
    unknownCode: 'Plenum does not know this join code. Copy it again from the presenter console.', unreachable: 'Plenum cannot be reached. Check the network connection and try again.',
    addonOff: 'Your Plenum administrator has turned off the Google Slides add-on.', presentFromOff: 'Present in Plenum is turned off on this Plenum server.',
    ready: 'Plenum is reachable. Save a join code to check the presentation.', busy: 'Too many checks; try again in a moment.',
    badCode: 'The join code must be 4 to 12 digits.', badPresenter: 'Paste the address of the Plenum presenter console:', needPresenter: 'Paste the presenter console address first.',
    qrAlt: 'QR code: join at'
  },
  sv: {
    code: 'Anslutningskod', codeHelp: 'Siffrorna som visas i presentatörsvyn i Plenum.', presenter: 'Presentatörsvyns adress (valfri)',
    save: 'Spara', saved: 'Sparat', insert: 'Infoga QR-kod för anslutning', inserted: 'Infogat', openPresenter: 'Öppna presentatörsvyn', presentFrom: 'Presentera i Plenum',
    retry: 'Kontrollera igen', checking: 'Kontrollerar Plenum…', live: 'Presentationen körs.', notRunning: 'Presentationen körs inte. Starta den i presentatörsvyn i Plenum.',
    unknownCode: 'Plenum känner inte till anslutningskoden. Kopiera den igen från presentatörsvyn.', unreachable: 'Det går inte att nå Plenum. Kontrollera nätverksanslutningen och försök igen.',
    addonOff: 'Din Plenum-administratör har stängt av tillägget för Google Presentationer.', presentFromOff: 'Presentera i Plenum är avstängt på den här Plenum-servern.',
    ready: 'Plenum går att nå. Spara en anslutningskod för att kontrollera presentationen.', busy: 'För många kontroller; försök igen om en stund.',
    badCode: 'Anslutningskoden måste vara 4 till 12 siffror.', badPresenter: 'Klistra in adressen till presentatörsvyn i Plenum:', needPresenter: 'Klistra in presentatörsvyns adress först.',
    qrAlt: 'QR-kod: anslut på'
  },
  nb: {
    code: 'Deltakerkode', codeHelp: 'Sifrene som vises i presentatørvisningen i Plenum.', presenter: 'Adressen til presentatørvisningen (valgfri)',
    save: 'Lagre', saved: 'Lagret', insert: 'Sett inn QR-kode for å bli med', inserted: 'Satt inn', openPresenter: 'Åpne presentatørvisningen', presentFrom: 'Presenter i Plenum',
    retry: 'Kontroller på nytt', checking: 'Kontrollerer Plenum…', live: 'Presentasjonen kjører.', notRunning: 'Presentasjonen kjører ikke. Start den i presentatørvisningen i Plenum.',
    unknownCode: 'Plenum kjenner ikke denne deltakerkoden. Kopier den på nytt fra presentatørvisningen.', unreachable: 'Får ikke kontakt med Plenum. Kontroller nettverkstilkoblingen og prøv igjen.',
    addonOff: 'Plenum-administratoren har slått av tillegget for Google Presentasjoner.', presentFromOff: 'Presenter i Plenum er slått av på denne Plenum-serveren.',
    ready: 'Plenum kan nås. Lagre en deltakerkode for å kontrollere presentasjonen.', busy: 'For mange kontroller; prøv igjen om litt.',
    badCode: 'Deltakerkoden må være 4 til 12 sifre.', badPresenter: 'Lim inn adressen til presentatørvisningen i Plenum:', needPresenter: 'Lim inn adressen til presentatørvisningen først.',
    qrAlt: 'QR-kode: bli med på'
  },
  da: {
    code: 'Deltagerkode', codeHelp: 'Cifrene, der vises i præsentationsvisningen i Plenum.', presenter: 'Adressen på præsentationsvisningen (valgfri)',
    save: 'Gem', saved: 'Gemt', insert: 'Indsæt QR-kode til deltagelse', inserted: 'Indsat', openPresenter: 'Åbn præsentationsvisningen', presentFrom: 'Præsentér i Plenum',
    retry: 'Kontrollér igen', checking: 'Kontrollerer Plenum…', live: 'Præsentationen kører.', notRunning: 'Præsentationen kører ikke. Start den i præsentationsvisningen i Plenum.',
    unknownCode: 'Plenum kender ikke denne deltagerkode. Kopiér den igen fra præsentationsvisningen.', unreachable: 'Plenum kan ikke nås. Kontrollér netværksforbindelsen, og prøv igen.',
    addonOff: 'Din Plenum-administrator har slået tilføjelsen til Google Slides fra.', presentFromOff: 'Præsentér i Plenum er slået fra på denne Plenum-server.',
    ready: 'Plenum kan nås. Gem en deltagerkode for at kontrollere præsentationen.', busy: 'For mange kontroller; prøv igen om lidt.',
    badCode: 'Deltagerkoden skal være 4 til 12 cifre.', badPresenter: 'Indsæt adressen på præsentationsvisningen i Plenum:', needPresenter: 'Indsæt adressen på præsentationsvisningen først.',
    qrAlt: 'QR-kode: deltag på'
  },
  fi: {
    code: 'Liittymiskoodi', codeHelp: 'Plenumin esittäjänäkymässä näkyvät numerot.', presenter: 'Esittäjänäkymän osoite (valinnainen)',
    save: 'Tallenna', saved: 'Tallennettu', insert: 'Lisää liittymisen QR-koodi', inserted: 'Lisätty', openPresenter: 'Avaa esittäjänäkymä', presentFrom: 'Esitä Plenumissa',
    retry: 'Tarkista uudelleen', checking: 'Tarkistetaan Plenumia…', live: 'Esitys on käynnissä.', notRunning: 'Esitys ei ole käynnissä. Käynnistä se Plenumin esittäjänäkymässä.',
    unknownCode: 'Plenum ei tunne tätä liittymiskoodia. Kopioi se uudelleen esittäjänäkymästä.', unreachable: 'Plenumiin ei saada yhteyttä. Tarkista verkkoyhteys ja yritä uudelleen.',
    addonOff: 'Plenumin ylläpitäjä on poistanut Google Slides -lisäosan käytöstä.', presentFromOff: 'Esitä Plenumissa ei ole käytössä tällä Plenum-palvelimella.',
    ready: 'Plenum on tavoitettavissa. Tallenna liittymiskoodi, niin esitys tarkistetaan.', busy: 'Liian monta tarkistusta; yritä hetken päästä uudelleen.',
    badCode: 'Liittymiskoodissa on oltava 4–12 numeroa.', badPresenter: 'Liitä Plenumin esittäjänäkymän osoite:', needPresenter: 'Liitä ensin esittäjänäkymän osoite.',
    qrAlt: 'QR-koodi: liity osoitteessa'
  }
};

function lang_() {
  var l = '';
  try {
    l = String(Session.getActiveUserLocale() || '').toLowerCase().slice(0, 2);
  } catch (e) {
    l = '';
  }
  if (l === 'no' || l === 'nn') l = 'nb';
  return TEXTS_[l] ? l : 'en';
}

function text_(key) {
  return TEXTS_[lang_()][key] || TEXTS_.en[key] || key;
}

function onOpen() {
  SlidesApp.getUi().createAddonMenu().addItem('Open Plenum', 'showSidebar').addToUi();
}

function onInstall() {
  onOpen();
}

function showSidebar() {
  var t = HtmlService.createTemplateFromFile('Sidebar');
  t.plenumUrl = PLENUM_URL;
  t.settings = getSettings();
  t.lang = lang_();
  t.text = TEXTS_[t.lang];
  SlidesApp.getUi().showSidebar(t.evaluate().setTitle('Plenum'));
}

function getSettings() {
  var p = PropertiesService.getDocumentProperties();
  return { code: p.getProperty('plenumCode') || '', presenter: p.getProperty('plenumPresenter') || '' };
}

function cleanCode_(code) {
  code = String(code || '').replace(/\s+/g, '');
  if (!/^[0-9]{4,12}$/.test(code)) throw new Error(text_('badCode'));
  return code;
}

function cleanPresenter_(url) {
  url = String(url || '').trim();
  if (url === '') return '';
  var prefix = PLENUM_URL + '/present/';
  if (url.indexOf(prefix) !== 0 || !/^[A-Za-z0-9_-]{1,64}$/.test(url.slice(prefix.length))) {
    throw new Error(text_('badPresenter') + ' ' + prefix + '...');
  }
  return url;
}

function saveSettings(s) {
  var code = cleanCode_(s && s.code);
  var presenter = cleanPresenter_(s && s.presenter);
  var p = PropertiesService.getDocumentProperties();
  p.setProperty('plenumCode', code);
  p.setProperty('plenumPresenter', presenter);
  return getSettings();
}

function currentSlide_() {
  var pres = SlidesApp.getActivePresentation();
  var page = pres.getSelection().getCurrentPage();
  if (page && page.getPageType() === SlidesApp.PageType.SLIDE) return page.asSlide();
  var slides = pres.getSlides();
  return slides.length ? slides[0] : pres.appendSlide();
}

function insertJoin(code) {
  code = cleanCode_(code);
  var join = PLENUM_URL + '/j/' + code;
  var slide = currentSlide_();
  var img = slide.insertImage(PLENUM_URL + '/api/v1/qr/' + code + '.png');
  img.setWidth(180).setHeight(180).setLeft(20).setTop(20);
  img.setLinkUrl(join);
  img.setDescription(text_('qrAlt') + ' ' + join);
  var box = slide.insertTextBox(join, 210, 90, 420, 40);
  box.getText().getTextStyle().setFontSize(20).setLinkUrl(join);
  return join;
}

function presentInPlenumUrl() {
  return PLENUM_URL + '/present-from?url=' + encodeURIComponent(SlidesApp.getActivePresentation().getUrl());
}
