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
 * PLENUM_URL is filled in when the source is downloaded from your Plenum
 * server (Admin, Integrations). See docs/INTEGRATIONS.md.
 */
var PLENUM_URL = '{{PUBLIC_URL}}';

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
  SlidesApp.getUi().showSidebar(t.evaluate().setTitle('Plenum'));
}

function getSettings() {
  var p = PropertiesService.getDocumentProperties();
  return { code: p.getProperty('plenumCode') || '', presenter: p.getProperty('plenumPresenter') || '' };
}

function cleanCode_(code) {
  code = String(code || '').replace(/\s+/g, '');
  if (!/^[0-9]{4,12}$/.test(code)) throw new Error('The join code must be 4 to 12 digits.');
  return code;
}

function cleanPresenter_(url) {
  url = String(url || '').trim();
  if (url === '') return '';
  var prefix = PLENUM_URL + '/present/';
  if (url.indexOf(prefix) !== 0 || !/^[A-Za-z0-9_-]{1,64}$/.test(url.slice(prefix.length))) {
    throw new Error('Paste the address of the Plenum presenter console (' + prefix + '...).');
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
  img.setDescription('QR code: join at ' + join);
  var box = slide.insertTextBox(join, 210, 90, 420, 40);
  box.getText().getTextStyle().setFontSize(20).setLinkUrl(join);
  return join;
}

function presentInPlenumUrl() {
  return PLENUM_URL + '/present-from?url=' + encodeURIComponent(SlidesApp.getActivePresentation().getUrl());
}
