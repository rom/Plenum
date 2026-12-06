<script lang="ts">
  import { art } from '../lib/artimg';
  import { portal } from '../lib/portal';
  import { onDestroy } from 'svelte';
  import { flip } from 'svelte/animate';
  import { api, ApiError } from '../lib/api';
  import type { DataChart, Option, Presentation, Settings, Slide, SlideType } from '../lib/types';
  import { isSpecial } from '../lib/special';
  import SpecialEditor from '../components/SpecialEditor.svelte';
  import { convertSlide, duplicateSlide, editsOptions, localID, move, newSlide, parseNumber, slideProblems, slideTypes, typeIcon, isInteractive, pinBoard } from '../lib/slides';
  import { sampleResults } from '../lib/sample';
  import { brandingVars, styleString } from '../lib/color';
  import { languageNames, supported } from '../lib/i18n';
  import { fontById, fontsByCategory } from '../lib/fonts';
  import { themeStyleChanges, type StyleKey } from '../lib/themestyle';
  import { History, undoShortcut, type Step } from '../lib/history';
  import { cleanTimerOptions, contentPresets, formatClock, parseTimer, setTimerOption, timerAllowed, timerLimits, timerPresets } from '../lib/timer';
  import { app, can, errorText, toast } from '../state/app.svelte';
  import { lang, t, tIn } from '../state/i18n.svelte';
  import { decorationOf, loadThemes, themes } from '../state/themes.svelte';
  import Shell from '../components/Shell.svelte';
  import SlideStage from '../components/SlideStage.svelte';
  import AnswerForm from '../components/AnswerForm.svelte';
  import AudienceScope from '../components/AudienceScope.svelte';
  import DataChartEditor from '../components/DataChartEditor.svelte';
  import DataChartView from '../components/DataChartView.svelte';
  import FormFieldsEditor from '../components/FormFieldsEditor.svelte';
  import BranchingEditor from '../components/BranchingEditor.svelte';
  import FlowOverview from '../components/FlowOverview.svelte';
  import TeamsEditor from '../components/TeamsEditor.svelte';
  import ImageOptionsEditor from '../components/ImageOptionsEditor.svelte';
  import ArtPicker from '../components/ArtPicker.svelte';
  import { setArtContext } from '../state/artctx.svelte';
  import SliderEditor from '../components/SliderEditor.svelte';
  import QuestionEditor from '../components/QuestionEditor.svelte';
  import ExerciseEditor from '../components/ExerciseEditor.svelte';
  import PuzzleEditor from '../components/PuzzleEditor.svelte';
  import VideoEditor from '../components/VideoEditor.svelte';
  import SlideSoundEditor from '../components/SlideSoundEditor.svelte';
  import SlideReactionsEditor from '../components/SlideReactionsEditor.svelte';
  import SlideLogoEditor from '../components/SlideLogoEditor.svelte';
  import LogoSettingsEditor from '../components/LogoSettingsEditor.svelte';
  import ScopeSection from '../components/ScopeSection.svelte';
  import { overriddenCount, scopeSlideTitle } from '../lib/scope';
  import ReactionSetEditor from '../components/ReactionSetEditor.svelte';
  import { DEFAULT_REACTIONS } from '../lib/reactions';
  import EffectPicker from '../components/EffectPicker.svelte';
  import BackgroundField from '../components/BackgroundField.svelte';
  import PictureEditor from '../components/PictureEditor.svelte';
  import type { ImageFx } from '../lib/imagefx';
  import SlideBackgroundEditor from '../components/SlideBackgroundEditor.svelte';
  import LinkEditor from '../components/LinkEditor.svelte';
  import SoundSettingsEditor from '../components/SoundSettingsEditor.svelte';
  import ParticipantAccessEditor from '../components/ParticipantAccessEditor.svelte';
  import JoinSettingsEditor from '../components/JoinSettingsEditor.svelte';
  import { isSelfPaced, pruneBranches } from '../lib/branching';
  import { fromLocalInput, toLocalInput } from '../lib/qa';
  import { aiStatus } from '../lib/ai';
  import Icon from '../components/Icon.svelte';
  import RehearseDialog from '../components/RehearseDialog.svelte';
  import ScheduleDialog from '../components/ScheduleDialog.svelte';
  import MoreFormats from '../components/MoreFormats.svelte';
  import { contentFormats, withFormat } from '../lib/exportformats';
  import ShareDialog from '../components/ShareDialog.svelte';
  import UseInDialog from '../components/UseInDialog.svelte';
  import type { PresPermissions } from '../lib/types';
  import { untrack } from 'svelte';
  import { baseFrom, historyRemote, isEditing, isEmpty, leaseOf, makePatch, rebase, sentBase, takeTheirs, conflictPin, type Base, type BasePart, type Conflict, type Doc, type Lease, type Member, type PresenceFrame, type ServerDoc } from '../lib/collab';
  import { LiveStream, realtimeOptions } from '../lib/sse';
  import PresenceBar from '../components/PresenceBar.svelte';
  import ConflictDialog from '../components/ConflictDialog.svelte';
  import PublishTemplateDialog from '../components/PublishTemplateDialog.svelte';
  import VersionsDialog from '../components/VersionsDialog.svelte';
  import SlideHistoryDialog from '../components/SlideHistoryDialog.svelte';
  import { restoreSlideInto, type VersionMeta } from '../lib/versions';
  import { ask } from '../state/ask.svelte';
  import CataloguePanel from '../components/CataloguePanel.svelte';
  import QuizGenerator from '../components/QuizGenerator.svelte';
  import type { InsertResult } from '../lib/quizgen';
  import SaveToCatalogueDialog from '../components/SaveToCatalogueDialog.svelte';
  import DrawSettingsEditor from '../components/DrawSettingsEditor.svelte';
  import ProgressSettingsEditor from '../components/ProgressSettingsEditor.svelte';
  import ChainEditor from '../components/ChainEditor.svelte';
  import { canShuffleQuestions, insertAfter, replaceSlide } from '../lib/catalogue';
  import { clampScale } from '../lib/projector';
  import { zoomChoices } from '../lib/zoom';
  import type { CatalogueUpdate } from '../lib/types';
  import { provideQRZoom } from '../state/qrzoom';

  let { id }: { id: string } = $props();
  // Join QR codes in the preview and dialogs can be enlarged.
  provideQRZoom();

  let pres = $state<Presentation | null>(null);
  let loadError = $state('');
  let sel = $state(0);
  let panel = $state<'content' | 'design' | 'settings'>('content');
  let status = $state<'saved' | 'saving' | 'dirty' | 'error' | 'conflict'>('saved');
  let saveError = $state('');
  let addOpen = $state(false);
  // The add-slide menu is positioned against the window, not the slide
  // list: the list scrolls (overflow) and is narrower than the menu, so an
  // absolutely positioned menu was clipped on both axes.
  let addBtn = $state<HTMLButtonElement | null>(null);
  let addPos = $state('');
  function placeAddMenu() {
    if (!addBtn) return;
    const r = addBtn.getBoundingClientRect();
    const w = Math.min(320, window.innerWidth - 16);
    const left = Math.max(8, Math.min(r.left, window.innerWidth - w - 8));
    const below = window.innerHeight - r.bottom - 14;
    const above = r.top - 14;
    addPos = below >= 260 || below >= above
      ? `top:${r.bottom + 6}px;left:${left}px;width:${w}px;max-height:${Math.max(160, below)}px`
      : `bottom:${window.innerHeight - r.top + 6}px;left:${left}px;width:${w}px;max-height:${above}px`;
  }
  function toggleAdd() {
    addOpen = !addOpen;
    if (addOpen) placeAddMenu();
  }
  function addOutside(e: PointerEvent) {
    if (!addOpen) return;
    const el = e.target as Node;
    if (addBtn?.contains(el) || document.querySelector('.addmenu')?.contains(el)) return;
    addOpen = false;
  }
  let catOpen = $state(false);
  let quizgenOpen = $state(false);
  let catSaveOpen = $state(false);
  let catSaveMode = $state<'slide' | 'quiz' | 'template'>('slide');
  let catUpdates = $state<CatalogueUpdate[]>([]);
  let catUpdating = $state('');
  let uploading = $state('');
  let dragFrom = $state<number | null>(null);
  let dragOver = $state<number | null>(null);
  let previewMode = $state<'both' | 'screen' | 'phone'>('both');

  // Undo/redo history (see the undo section below).
  type Snap = { doc: string; sel: number };
  let history: History<Snap> | null = null;
  let perms = $state<PresPermissions | null>(null);
  let shareOpen = $state(false);
  let useInOpen = $state(false);
  // Collaborative editing (see the section below).
  let readonly = $state(false);
  let base: Base | null = null;
  let members = $state<Member[]>([]);
  let leases = $state<Lease[]>([]);
  let myConn = $state('');
  let conflicts = $state<Conflict[]>([]);
  let conflictRemote = $state<ServerDoc | null>(null);
  let conflictOpen = $state(false);
  let publishOpen = $state(false);
  let versionsOpen = $state(false);
  let slideHistoryOpen = $state(false);
  let lastEditAt = 0;
  let pendingRefresh = false;
  let presence: LiveStream<PresenceFrame> | null = null;
  let beatTimer: ReturnType<typeof setInterval> | undefined;

  loadThemes();
  (async () => {
    try {
      perms = await api.get<PresPermissions>('/api/v1/presentations/' + id + '/permissions');
      // People without edit rights (viewers) watch other people's edits
      // live, read-only.
      readonly = !perms.actions.write;
      pres = await api.get<Presentation>('/api/v1/presentations/' + id);
      base = baseFrom(pres as ServerDoc);
      history = new History<Snap>({ doc: docString(), sel: 0 }, { limit: 100, coalesceMs: 1000, equals: (a, b) => a.doc === b.doc });
      startPresence();
      if (!readonly) loadCatalogueUpdates();
    } catch (e) {
      loadError = errorText(e, t('common.error'));
    }
  })();

  // ---------- content catalogue ----------
  async function loadCatalogueUpdates() {
    catUpdates = (await api.get<{ updates: CatalogueUpdate[] }>('/api/v1/presentations/' + id + '/catalogue/updates').catch(() => ({ updates: [] }))).updates ?? [];
  }
  function insertFromCatalogue(add: Slide[]) {
    if (!pres || readonly || !add.length) return;
    const r = insertAfter(pres.slides, pres.slides.length ? sel : -1, add);
    pres.slides = r.slides;
    sel = r.index;
    panel = 'content';
    app.announce = t('catalogue.inserted', { count: add.length });
    changed('add');
  }
  // A generated quiz goes after the current slide, together with the team
  // settings it turns on, as one undo step.
  function insertGenerated(r: InsertResult) {
    if (!pres || readonly || !r.slides?.length) return;
    const at = insertAfter(pres.slides, pres.slides.length ? sel : -1, r.slides);
    pres.slides = at.slides;
    if (r.teams && !pres.settings.teams?.enabled) pres.settings.teams = r.teams;
    sel = at.index;
    panel = 'content';
    app.announce = t('quizgen.inserted', { count: r.slides.length });
    changed('quizgen');
  }
  async function updateFromCatalogue(u: CatalogueUpdate) {
    if (!pres || readonly) return;
    catUpdating = u.slide_id;
    try {
      const r = await api.post<{ slides: Slide[] }>('/api/v1/presentations/' + pres.id + '/catalogue/insert', { items: [{ id: u.item_id, index: u.index, slide_id: u.slide_id }] });
      if (r.slides[0]) {
        pres.slides = replaceSlide(pres.slides, r.slides[0]);
        catUpdates = catUpdates.filter((x) => x.slide_id !== u.slide_id);
        app.announce = t('catalogue.updatedSlide', { title: u.title });
        changed('catalogue');
      }
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    } finally {
      catUpdating = '';
    }
  }
  function openCatalogueSave(mode: 'slide' | 'quiz' | 'template') {
    catSaveMode = mode;
    catSaveOpen = true;
  }

  const slide = $derived(pres?.slides[Math.min(sel, (pres?.slides.length ?? 1) - 1)]);
  // "This slide (slide N: title)" in the Settings tab.
  const slideNo = $derived(Math.min(sel, (pres?.slides.length ?? 1) - 1) + 1);
  const ownReactions = $derived(overriddenCount(pres?.slides, 'reactions'));
  const ownSound = $derived(overriddenCount(pres?.slides, 'sound'));
  const ownBackground = $derived(overriddenCount(pres?.slides, 'background'));
  // The current slide with a picture in place, for the picture library's live preview.
  function slidePicturePreview(ref: string, fx?: ImageFx) {
    const s = pres?.slides[sel];
    return { slide: s ? { ...s, image: ref, image_fx: fx } : undefined, settings: pres!.settings, code: pres?.code ?? '', title: pres?.title ?? '' };
  }
  // The current slide with a presentation background, for the background picker's live preview.
  function deckBackgroundPreview(ref: string, fx?: ImageFx) {
    const s = pres?.slides[sel];
    return { slide: s ? { ...s, background: undefined } : undefined, settings: { ...pres!.settings, background: ref, background_fx: fx }, code: pres?.code ?? '', title: pres?.title ?? '' };
  }
  // A new presentation background drops the transform of the old one.
  function setDeckBackground(v: string) {
    if (!pres) return;
    if (v !== pres.settings.background) delete pres.settings.background_fx;
    setSetting('background', v);
  }
  // The picture tools for the slide picture.
  let picTools = $state(false);
  function setSlideImageFx(fx: ImageFx | undefined) {
    const s = pres?.slides[sel];
    if (!s) return;
    if (fx) s.image_fx = fx;
    else delete s.image_fx;
    changed();
  }
  // New slides' default texts reach the audience: in the presentation's language.
  const tr = (k: string) => tIn(pres?.settings.language ?? '', k);

  // ---------- undo / redo ----------
  // Every edit goes through changed(), which records a snapshot of the whole
  // document. Typing in one field within a second is one undo step; slide
  // operations are always their own step. Undo and redo save like any edit.
  let canUndo = $state(false);
  let canRedo = $state(false);
  let undoLabel = $state('');
  let redoLabel = $state('');
  // Bumped on undo/redo so sub-editors with local drafts re-read the slide.
  let restored = $state(0);
  const fieldKeys = new WeakMap<Element, string>();
  let fieldSeq = 0;

  function docString(): string {
    if (!pres) return '';
    return docJSON(docOf());
  }
  function docJSON(d: Doc): string {
    return JSON.stringify({ title: d.title, settings: d.settings, slides: d.slides, archived: d.archived });
  }
  function docOf(): Doc {
    const p = pres!;
    return { title: p.title, settings: $state.snapshot(p.settings) as Settings, slides: $state.snapshot(p.slides) as Slide[], archived: p.archived };
  }
  function applyDoc(d: Doc) {
    if (!pres) return;
    const selID = pres.slides[sel]?.id;
    pres.title = d.title;
    pres.settings = d.settings;
    pres.slides = d.slides;
    pres.archived = d.archived;
    const i = d.slides.findIndex((x) => x.id === selID);
    sel = Math.max(0, Math.min(i >= 0 ? i : sel, d.slides.length - 1));
  }
  // Text-like fields coalesce: the key identifies the element and the slide.
  function fieldKey(): string | undefined {
    const el = document.activeElement;
    if (!el) return undefined;
    const type = el instanceof HTMLInputElement ? el.type : '';
    if (!(el instanceof HTMLTextAreaElement) && !(el instanceof HTMLInputElement && ['text', 'number', 'search', 'color', 'url', 'email'].includes(type))) return undefined;
    let k = fieldKeys.get(el);
    if (!k) fieldKeys.set(el, (k = 'f' + ++fieldSeq));
    return k + ':' + sel;
  }
  function syncHistory() {
    canUndo = !!history?.canUndo;
    canRedo = !!history?.canRedo;
    undoLabel = history?.undoLabel ? t('editor.action.' + history.undoLabel) : '';
    redoLabel = history?.redoLabel ? t('editor.action.' + history.redoLabel) : '';
  }
  function say(text: string) {
    app.announce = '';
    setTimeout(() => (app.announce = text), 30);
  }
  function applySnap(step: Step<Snap>, selAt: number, verb: 'undone' | 'redone') {
    if (!pres) return;
    const d = JSON.parse(step.state.doc) as Pick<Presentation, 'title' | 'settings' | 'slides' | 'archived'>;
    pres.title = d.title;
    pres.settings = d.settings;
    pres.slides = d.slides;
    pres.archived = d.archived;
    sel = Math.max(0, Math.min(selAt, pres.slides.length - 1));
    restored++;
    syncHistory();
    say(t('editor.' + verb, { action: t('editor.action.' + step.label) }));
    scheduleSave();
  }
  function undo() {
    if (!history || status === 'conflict' || readonly) return;
    const at = history.present.sel;
    const step = history.undo();
    if (step) applySnap(step, at, 'undone');
  }
  function redo() {
    if (!history || status === 'conflict' || readonly) return;
    const step = history.redo();
    if (step) applySnap(step, step.state.sel, 'redone');
  }

  // ---------- autosave with optimistic concurrency ----------
  let timer: ReturnType<typeof setTimeout> | undefined;
  let inflight = false;
  let again = false;

  // changed is also used directly as an input handler, so a non-string
  // argument (the event) means a plain edit.
  function changed(kind?: unknown) {
    if (status === 'conflict' || readonly) return;
    const wasEditing = isEditing(lastEditAt, Date.now());
    lastEditAt = Date.now();
    if (!wasEditing) beat();
    const label = typeof kind === 'string' ? kind : 'edit';
    if (history && pres) {
      history.record({ doc: docString(), sel }, label, label === 'edit' ? fieldKey() : undefined);
      syncHistory();
    }
    scheduleSave();
  }
  function scheduleSave() {
    if (status === 'conflict' || readonly) return;
    status = 'dirty';
    clearTimeout(timer);
    timer = setTimeout(save, 700);
  }

  async function save() {
    if (!pres || !base || readonly || conflicts.length) return;
    if (inflight) {
      again = true;
      return;
    }
    inflight = true;
    status = 'saving';
    // Skip logic that points at deleted or moved slides, options or fields
    // can never apply: remove it before saving and say so.
    const pruned = pruneBranches($state.snapshot(pres.slides) as Slide[]);
    if (pruned.removed) {
      pres.slides = pruned.slides;
      toast(t('branch.pruned', { count: pruned.removed }));
    }
    // Only the parts that differ from the version this copy is based on
    // are sent; the server merges them with other editors' changes.
    const sent = docOf();
    const patch = makePatch(base, sent);
    try {
      if (isEmpty(patch)) {
        status = again ? 'dirty' : 'saved';
        return;
      }
      const r = await api.patch<{ presentation: Presentation }>('/api/v1/presentations/' + id, patch);
      merge(sentBase(base, sent), r.presentation as ServerDoc);
      status = again ? 'dirty' : 'saved';
      saveError = '';
    } catch (e) {
      const data = e instanceof ApiError ? (e.data as { presentation?: Presentation; conflicts?: Conflict[] } | undefined) : undefined;
      if (e instanceof ApiError && e.code === 'conflict' && data?.presentation && data.conflicts?.length) {
        // Everything else merged; these parts were changed by somebody
        // else too. Both versions stay available until the user chooses.
        const remote = data.presentation as ServerDoc;
        merge(sentBase(base, sent), remote, new Map(data.conflicts.map((c) => conflictPin(c, remote))));
        conflictRemote = remote;
        conflicts = data.conflicts;
        conflictOpen = true;
        status = 'conflict';
      } else if (e instanceof ApiError && e.code === 'stale') status = 'conflict';
      else {
        status = 'error';
        saveError = e instanceof ApiError && e.status === 400 ? e.message + (e.field ? ` (${e.field})` : '') : t('editor.saveError');
        if (!(e instanceof ApiError) || e.status !== 400) timer = setTimeout(save, 4000);
      }
    } finally {
      inflight = false;
      if (again) {
        again = false;
        save();
      } else if (pendingRefresh) refresh();
    }
  }

  // ---------- collaborative editing ----------
  // `base` is the server version this copy is based on (per part, with the
  // revision stamps). Other editors' saves arrive as presence frames with a
  // newer revision; the new document is merged in: slides nobody changed
  // here are refreshed, dirty ones are kept (see lib/collab.ts). Every undo
  // step is merged the same way, so undo never reverts somebody else's work.

  function merge(oldBase: Base, remote: ServerDoc, pins: Map<string, BasePart | null> = new Map(), ownFollowUp = '') {
    if (!pres) return;
    const before = docString();
    // A follow-up question this user inserted from the presenter console
    // becomes an undo step of its own (see historyRemote); undo removes it
    // and saves that like any edit.
    const hist = historyRemote(remote, ownFollowUp, pres.slides.map((s) => s.id));
    const r = rebase(oldBase, docOf(), remote, pins);
    const changedHere = docJSON(r.doc) !== before;
    if (changedHere) applyDoc(r.doc);
    base = r.base;
    const rp = remote as unknown as Presentation;
    pres.updated_at = rp.updated_at;
    pres.code = rp.code;
    pres.revision = remote.revision;
    pres.collab = remote.collab;
    history?.map((snap) => ({ doc: docJSON(rebase(oldBase, JSON.parse(snap.doc) as Doc, hist.remote, pins).doc), sel: snap.sel }));
    if (hist.undoable) history?.record({ doc: docString(), sel }, 'followUp');
    syncHistory();
    // Sub-editors with local drafts re-read the slide only when it changed.
    if (changedHere) restored++;
  }

  let pendingFollowUp = '';
  async function refresh(ownFollowUp = '') {
    pendingRefresh = false;
    if (ownFollowUp) pendingFollowUp = ownFollowUp;
    if (!pres || !base) return;
    if (inflight || conflicts.length) {
      pendingRefresh = true;
      return;
    }
    let remote: Presentation;
    try {
      remote = await api.get<Presentation>('/api/v1/presentations/' + id);
    } catch {
      return;
    }
    if (inflight || conflicts.length) {
      pendingRefresh = true;
      return;
    }
    if ((remote.revision ?? 0) <= (pres.revision ?? 0)) return;
    const fu = pendingFollowUp;
    pendingFollowUp = '';
    merge(base, remote as ServerDoc, new Map(), fu);
  }

  function startPresence() {
    const path = `/api/v1/presentations/${id}/presence`;
    presence = new LiveStream<PresenceFrame>({
      url: path + '/stream',
      ...realtimeOptions(app.info?.realtime, path + '/ws', location, typeof WebSocket !== 'undefined'),
      onFrame: (f) => {
        if (f.type === 'hello' && f.you) {
          myConn = f.you;
          beat();
          return;
        }
        if (f.type !== 'presence') return;
        members = f.members ?? [];
        leases = f.leases ?? [];
        if (pres && (f.revision ?? 0) > (pres.revision ?? 0)) {
          const mine = !!f.last && f.last.by === app.me?.user.id;
          const by = f.last && !mine ? f.last.by_name : '';
          const fu = f.last?.followup ?? '';
          refresh(mine ? fu : '').then(() => {
            if (fu) say(mine ? t('followup.editorMine') : t('followup.editorInserted', { name: by }));
            else if (by) say(t('collab.refreshed', { name: by }));
          });
        }
      },
      poll: () => api.get<PresenceFrame>(path),
      staleMs: 50000,
    }).start();
    beatTimer = setInterval(beat, 10000);
  }

  // Heartbeat: where this editor is and whether it is editing (soft lock).
  function beat() {
    if (!myConn || !pres) return;
    const slideID = pres.slides[sel]?.id ?? '';
    api
      .post('/api/v1/presentations/' + id + '/presence', { conn: myConn, slide: slideID, editing: !readonly && isEditing(lastEditAt, Date.now()) })
      .catch(() => {});
  }
  $effect(() => {
    void sel;
    void myConn;
    untrack(beat);
  });

  function resolveConflict(c: Conflict, choice: 'mine' | 'theirs') {
    if (!pres || !conflictRemote) return;
    if (choice === 'theirs') {
      applyDoc(takeTheirs(docOf(), c, conflictRemote));
      restored++;
    }
    history?.record({ doc: docString(), sel }, choice === 'mine' ? 'keepMine' : 'takeTheirs');
    syncHistory();
    say(t('editor.action.' + (choice === 'mine' ? 'keepMine' : 'takeTheirs')));
    conflicts = conflicts.slice(1);
    if (!conflicts.length) {
      conflictOpen = false;
      conflictRemote = null;
      status = 'dirty';
      scheduleSave();
    }
  }
  const lease = $derived(slide && myConn ? leaseOf(leases, slide.id, myConn, 0) : undefined);

  async function flush() {
    if (status === 'dirty') {
      clearTimeout(timer);
      await save();
    }
  }

  // ---------- version history ----------
  // Restoring is done by the server (it keeps the current state as a
  // version first). The result is adopted here as this user's own edit:
  // one undo step brings the previous document back (and saves it).
  async function settle(): Promise<boolean> {
    await flush();
    for (let i = 0; i < 100 && (inflight || again); i++) await new Promise((r) => setTimeout(r, 50));
    return status === 'saved';
  }
  async function restoreVersion(v: VersionMeta): Promise<boolean> {
    if (!pres || !base || readonly) return false;
    const name = v.name || t('versions.reason.' + v.reason);
    if (!(await ask(t('versions.restoreText', { name }), { title: t('versions.restoreTitle'), confirm: t('versions.restore') }))) return false;
    if (!(await settle())) {
      toast(t('versions.unsaved'), 'error');
      return false;
    }
    let whileLive = false;
    for (;;) {
      try {
        const r = await api.post<{ presentation: Presentation }>('/api/v1/presentations/' + id + '/versions/' + v.id + '/restore', { revision: pres.revision ?? 0, while_live: whileLive });
        adoptOwn(r.presentation as ServerDoc, 'restoreVersion');
        say(t('versions.restored', { name }));
        toast(t('versions.restored', { name }));
        return true;
      } catch (e) {
        if (e instanceof ApiError && e.code === 'live' && !whileLive) {
          if (!(await ask(t('versions.liveText'), { title: t('versions.liveTitle'), confirm: t('versions.restoreAnyway'), danger: true }))) return false;
          whileLive = true;
          continue;
        }
        if (e instanceof ApiError && e.code === 'stale') {
          await refresh();
          toast(t('versions.stale'), 'error');
          return false;
        }
        toast(errorText(e, t('common.error')), 'error');
        return false;
      }
    }
  }
  // Puts one slide of an earlier version back: it replaces the slide with
  // the same id, or a deleted slide returns to its former place. One undo
  // step, saved like any edit.
  function restoreSlide(s: Slide, after: string, position: number) {
    if (!pres || readonly || status === 'conflict') return;
    const r = restoreSlideInto($state.snapshot(pres.slides) as Slide[], $state.snapshot(s) as Slide, after, position);
    pres.slides = r.slides;
    sel = r.index;
    panel = 'content';
    restored++;
    changed('restoreSlide');
    say(t(r.inserted ? 'versions.slideReinserted' : 'versions.slideRestored', { title: s.title || t('editor.untitled'), n: r.index + 1 }));
  }

  // adoptOwn takes a document this user's own request saved on the server
  // as the new state, recorded as one undo step (label).
  function adoptOwn(remote: ServerDoc, label: string) {
    if (!pres || !base) return;
    const r = rebase(base, docOf(), remote);
    applyDoc(r.doc);
    base = r.base;
    const rp = remote as unknown as Presentation;
    pres.updated_at = rp.updated_at;
    pres.revision = remote.revision;
    pres.collab = remote.collab;
    history?.record({ doc: docString(), sel }, label);
    syncHistory();
    restored++;
  }

  onDestroy(() => {
    if (status === 'dirty') save();
    clearTimeout(timer);
    presence?.stop();
    clearInterval(beatTimer);
  });

  // ---------- slide operations ----------
  function addSlide(type: SlideType) {
    if (!pres || readonly) return;
    const s = newSlide(type, tr);
    pres.slides.splice(sel + 1, 0, s);
    sel = Math.min(sel + 1, pres.slides.length - 1);
    if (pres.slides.length === 1) sel = 0;
    addOpen = false;
    panel = 'content';
    changed('add');
    queueMicrotask(() => document.getElementById('q-title')?.focus());
  }
  function moveSlide(from: number, to: number) {
    if (!pres || readonly || to < 0 || to >= pres.slides.length) return;
    pres.slides = move(pres.slides, from, to);
    sel = to;
    app.announce = t('editor.moved', { n: to + 1 });
    changed('move');
  }
  function removeSlide(i: number) {
    if (!pres || readonly) return;
    pres.slides.splice(i, 1);
    sel = Math.max(0, Math.min(sel, pres.slides.length - 1));
    changed('delete');
  }
  function dupSlide(i: number) {
    if (!pres) return;
    pres.slides.splice(i + 1, 0, duplicateSlide(pres.slides[i]));
    sel = i + 1;
    changed('duplicate');
  }
  function changeType(type: SlideType) {
    if (!pres || !slide) return;
    pres.slides[sel] = convertSlide(slide, type, tr);
    changed('type');
  }
  function toggleHidden(i: number) {
    if (!pres) return;
    const s = pres.slides[i];
    s.hidden = !s.hidden || undefined;
    changed('hide');
    app.announce = t(s.hidden ? 'editor.hiddenOn' : 'editor.hiddenOff', { n: i + 1 });
  }
  let timerInvalid = $state(false);
  $effect(() => {
    void sel;
    timerInvalid = false;
  });
  function setTimer(v: string | number) {
    if (!slide) return;
    const n = parseTimer(v);
    timerInvalid = n === null;
    if (n === null) return;
    slide.timer = n;
    cleanTimerOptions(slide);
    changed();
  }
  function setTimerOpt(key: 'timer_start' | 'timer_end' | 'timer_show', value: string) {
    if (!slide) return;
    setTimerOption(slide, key, value);
    changed();
  }
  function listKey(e: KeyboardEvent, i: number) {
    if (e.altKey && e.key === 'ArrowUp') {
      e.preventDefault();
      moveSlide(i, i - 1);
      queueMicrotask(() => document.getElementById('slide-item-' + (i - 1))?.focus());
    } else if (e.altKey && e.key === 'ArrowDown') {
      e.preventDefault();
      moveSlide(i, i + 1);
      queueMicrotask(() => document.getElementById('slide-item-' + (i + 1))?.focus());
    } else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault();
      const j = i + (e.key === 'ArrowDown' ? 1 : -1);
      if (pres && j >= 0 && j < pres.slides.length) {
        sel = j;
        document.getElementById('slide-item-' + j)?.focus();
      }
    } else if (e.key === 'Delete' && e.shiftKey) removeSlide(i);
  }

  // options
  function addOption() {
    if (!slide) return;
    const isScale = slide.type === 'scale';
    slide.options = [...(slide.options ?? []), { id: localID('o'), label: `${isScale ? tr('editor.statement') : tr('editor.option')} ${(slide.options?.length ?? 0) + 1}` }];
    changed();
    queueMicrotask(() => {
      const inputs = document.querySelectorAll<HTMLInputElement>('.opt-input');
      inputs[inputs.length - 1]?.select();
    });
  }
  function removeOption(o: Option) {
    if (!slide) return;
    slide.options = slide.options?.filter((x) => x.id !== o.id);
    if (slide.correct) slide.correct = slide.correct.filter((c) => c !== o.id);
    changed();
  }
  function moveOption(i: number, d: number) {
    if (!slide?.options) return;
    slide.options = move(slide.options, i, i + d);
    changed();
  }
  function toggleCorrect(o: Option) {
    if (!slide) return;
    // A before/after question may have no correct answer.
    slide.correct = slide.type === 'before_after' && slide.correct?.includes(o.id) ? [] : [o.id];
    changed();
  }
  const marksCorrect = (s: Slide) => (s.type === 'quiz' && !s.quiz_kind) || s.type === 'prediction' || s.type === 'before_after';
  function optKey(e: KeyboardEvent, i: number) {
    if (e.key === 'Enter') {
      e.preventDefault();
      if (i === (slide?.options?.length ?? 0) - 1) addOption();
      else (document.querySelectorAll<HTMLInputElement>('.opt-input')[i + 1])?.focus();
    }
  }

  async function upload(e: Event, apply: (url: string) => void, key: string) {
    const f = (e.currentTarget as HTMLInputElement).files?.[0];
    if (!f) return;
    uploading = key;
    try {
      const r = await api.request<{ url: string }>('/api/v1/media', { method: 'POST', raw: f, contentType: f.type || 'application/octet-stream' });
      apply(r.url);
      changed();
    } catch {
      toast(t('editor.uploadError'), 'error');
    } finally {
      uploading = '';
      (e.currentTarget as HTMLInputElement).value = '';
    }
  }

  let aiEnabled = $state(false);
  aiStatus(api).then((s) => (aiEnabled = s.enabled));

  // The picture library for the slide picture and the logo; pickers in the
  // option editors preview in the same theme and language.
  let artOpen = $state(false);
  let artFor = $state<'slide' | 'logo'>('slide');
  $effect(() => {
    if (pres) setArtContext(pres.settings);
  });
  function openArt(target: 'slide' | 'logo') {
    artFor = target;
    artOpen = true;
  }
  function pickArt(ref: string, alt: string) {
    if (!pres) return;
    if (artFor === 'logo') {
      setSetting('logo', ref);
      return;
    }
    const s = pres.slides[sel];
    if (!s) return;
    if (ref !== s.image) delete s.image_fx;
    s.image = ref;
    s.image_alt = alt;
    changed();
  }

  function setSetting<K extends keyof Settings>(k: K, v: Settings[K]) {
    if (!pres) return;
    pres.settings[k] = v;
    changed('settings');
  }

  // Font, frame and layout the user picked by hand in this session; a theme's
  // suggestions never override them.
  const pinned = new Set<StyleKey>();
  function pickStyle(k: StyleKey, v: string) {
    pinned.add(k);
    setSetting(k, v);
  }
  function pickTheme(name: string) {
    if (!pres) return;
    const find = (n: string) => themes.list.find((x) => x.name === n);
    const s = pres.settings;
    const ch = themeStyleChanges({ font: s.font, frame: s.frame, layout: s.layout }, find(s.theme), find(name), pinned);
    Object.assign(pres.settings, ch);
    setSetting('theme', name);
  }

  function numberInput(e: Event): number {
    const v = parseInt((e.currentTarget as HTMLInputElement).value, 10);
    return Number.isFinite(v) ? v : 0;
  }
  function floatInput(e: Event): number | undefined {
    return parseNumber((e.currentTarget as HTMLInputElement).value);
  }

  const fontGroups = fontsByCategory();
  const frames = ['none', 'rounded', 'card', 'polaroid', 'neon', 'glass'];
  const layouts = ['classic', 'split', 'focus', 'minimal'];
  const charts = ['bars', 'columns', 'donut', 'pie', 'dots'];
  const publicURL = $derived(app.info?.public_url ?? location.origin);
  const preview = $derived(slide ? sampleResults($state.snapshot(slide) as Slide) : undefined);
  const statusText = $derived(
    { saved: t('editor.saved'), saving: t('editor.saving'), dirty: t('editor.saving'), error: saveError || t('editor.saveError'), conflict: t('editor.conflict') }[status],
  );

  // "Rehearse with simulated audience" (a private, unsaved run).
  let rehearseOpen = $state(false);
  // Timed and recurring starts.
  let scheduleOpen = $state(false);
</script>

<svelte:window
  onpointerdown={addOutside}
  onresize={() => { if (addOpen) placeAddMenu(); }}
  onscroll={() => { if (addOpen) placeAddMenu(); }}
  onbeforeunload={(e) => { if (status === 'dirty' || status === 'saving') e.preventDefault(); }}
  onkeydown={(e) => {
    if (e.key === 'Escape') addOpen = false;
    const u = undoShortcut(e);
    if (u && pres) {
      e.preventDefault();
      if (u === 'undo') undo();
      else redo();
    }
  }}
/>

{#snippet deckBackground()}
  {#if pres}
    <div class="field"><span class="label">{t('editor.background')}</span>
      <BackgroundField value={pres.settings.background ?? ''} fx={pres.settings.background_fx} label={t('editor.background')} onchange={setDeckBackground} onfx={(fx) => setSetting('background_fx', fx)} previewOf={deckBackgroundPreview} disabled={readonly} />
      {#if ownBackground}<p class="hint scope-count">{t('bg.slideTitle')}: {t('scope.overriddenOn', { count: ownBackground })}</p>{/if}
    </div>
  {/if}
{/snippet}

<Shell wide>
  {#if loadError}
    <div class="card center pad"><p class="error-text">{loadError}</p><a class="btn" href="/dashboard">{t('common.back')}</a></div>
  {:else if !pres}
    <div class="center pad"><span class="spinner"></span></div>
  {:else}
    <div class="topbar">
      <a class="btn ghost icon" href="/dashboard" aria-label={t('common.back')}><Icon name="chevron-left" /></a>
      <label class="sr-only" for="pres-title">{t('editor.title')}</label>
      <input id="pres-title" class="title-input" bind:value={pres.title} oninput={changed} maxlength="200" readonly={readonly} />
      <span class="status {status}" role="status" aria-live="polite">
        {#if status === 'saved'}<Icon name="check" size={16} />{:else if status === 'saving' || status === 'dirty'}<span class="spinner small"></span>{/if}
        {statusText}
      </span>
      {#if status === 'conflict' && conflicts.length}<button class="btn sm" onclick={() => (conflictOpen = true)}>{t('collab.conflictTitle')}</button>
      {:else if status === 'conflict'}<button class="btn sm" onclick={() => location.reload()}>{t('editor.reload')}</button>{/if}
      {#if readonly}<span class="pill ro">{t('collab.viewOnly')}</span>{/if}
      <div class="undo" role="group" aria-label={t('editor.history')} hidden={readonly}>
        <button class="btn ghost icon" disabled={!canUndo} onclick={undo} aria-label={undoLabel ? t('editor.undoWhat', { action: undoLabel }) : t('editor.undo')} title="{t('editor.undo')} (Ctrl+Z)" aria-keyshortcuts="Control+Z Meta+Z"><Icon name="undo" /></button>
        <button class="btn ghost icon" disabled={!canRedo} onclick={redo} aria-label={redoLabel ? t('editor.redoWhat', { action: redoLabel }) : t('editor.redo')} title="{t('editor.redo')} (Ctrl+Shift+Z)" aria-keyshortcuts="Control+Shift+Z Meta+Shift+Z Control+Y"><Icon name="redo" /></button>
      </div>
      <span class="spacer"></span>
      <PresenceBar {members} me={myConn} slides={pres.slides} {leases} />
      <button class="btn sm ghost" type="button" aria-haspopup="dialog" onclick={() => { flush(); versionsOpen = true; }}><Icon name="history" size={16} />{t('versions.button')}</button>
      {#if perms?.actions.share && can('template.publish')}<button class="btn sm ghost" onclick={() => (publishOpen = true)}><Icon name="upload" size={16} />{t('gallery.publish')}</button>{/if}
      <a class="btn sm ghost" href="/api/v1/presentations/{pres.id}/document?format=yaml" download><Icon name="download" size={16} />YAML</a>
      <a class="btn sm" href="/results/{pres.id}" onclick={flush}><Icon name="bars" size={16} />{t('dash.results')}</a>
      {#if perms?.actions.share}<button class="btn sm" onclick={() => (shareOpen = true)}><Icon name="share" size={16} />{t('share.button')}</button>{/if}
      {#if perms?.actions.present !== false}<button class="btn sm" aria-haspopup="dialog" onclick={() => (useInOpen = true)}><Icon name="share" size={16} />{t('usein.open')}</button>{/if}
      {#if perms?.actions.present !== false}<button class="btn sm" onclick={() => { flush(); scheduleOpen = true; }}><Icon name="timer" size={16} />{t('schedule.button')}</button>{/if}
      {#if perms?.actions.present !== false}<button class="btn sm" onclick={() => { flush(); rehearseOpen = true; }}><Icon name="users" size={16} />{t('rehearsal.short')}</button>{/if}
      {#if perms?.actions.present !== false}<a class="btn sm primary" href="/present/{pres.id}" onclick={flush}><Icon name="play" size={16} />{t('dash.present')}</a>{/if}
    </div>
    {#if perms?.actions.present !== false}<RehearseDialog bind:open={rehearseOpen} id={pres.id} />{/if}
    {#if perms?.actions.present !== false}<ScheduleDialog bind:open={scheduleOpen} id={pres.id} title={pres.title} />{/if}
    <ShareDialog bind:open={shareOpen} presentationId={pres.id} title={pres.title} />
    {#if useInOpen}<UseInDialog bind:open={useInOpen} id={pres.id} code={pres.code ?? ''} />{/if}
    {#if picTools && pres.slides[sel]?.image}<PictureEditor bind:open={picTools} src={pres.slides[sel].image!} fx={pres.slides[sel].image_fx} previewOf={slidePicturePreview} onapply={setSlideImageFx} />{/if}
    {#if artOpen}<ArtPicker bind:open={artOpen} value={artFor === 'logo' ? (pres.settings.logo ?? '') : (pres.slides[sel]?.image ?? '')} alt={artFor === 'logo' ? '' : (pres.slides[sel]?.image_alt ?? '')} allowDecorative withAlt={artFor !== 'logo'} place={artFor === 'logo' ? 'logo' : pinBoard(pres.slides[sel]) ? 'board' : 'slide'} previewOf={artFor === 'slide' && !pinBoard(pres.slides[sel]) ? slidePicturePreview : undefined} onpick={pickArt} />{/if}
    {#if quizgenOpen}<QuizGenerator bind:open={quizgenOpen} presentationId={pres.id} language={pres.settings.language} deckTitle={pres.title} aiOptOut={!!pres.settings.ai_opt_out} oninsert={insertGenerated} />{/if}
    {#if catOpen}<CataloguePanel bind:open={catOpen} presentationId={pres.id} position={sel} language={pres.settings.language} oninsert={insertFromCatalogue} />{/if}
    {#if catSaveOpen}<SaveToCatalogueDialog bind:open={catSaveOpen} {pres} {sel} mode={catSaveMode} />{/if}
    {#if catUpdates.length && !readonly}
      <section class="cat-updates" aria-labelledby="cat-upd-title">
        <h2 id="cat-upd-title">{t('catalogue.updatesTitle')}</h2>
        <ul>
          {#each catUpdates as u (u.slide_id)}
            <li>
              <span>{t('catalogue.newerVersion', { title: u.title, from: u.version, to: u.approved_version })}</span>
              <button class="btn sm" type="button" disabled={catUpdating === u.slide_id} onclick={() => updateFromCatalogue(u)}>{t('catalogue.updateSlide')}<span class="sr-only">: {u.title}</span></button>
            </li>
          {/each}
        </ul>
      </section>
    {/if}
    {#if versionsOpen}<VersionsDialog bind:open={versionsOpen} presentationId={pres.id} canWrite={!readonly} onrestore={restoreVersion} onrestoreslide={restoreSlide} />{/if}
    {#if slideHistoryOpen && slide}<SlideHistoryDialog bind:open={slideHistoryOpen} presentationId={pres.id} slideId={slide.id} slideTitle={slide.title} settings={pres.settings} canWrite={!readonly} onrestoreslide={restoreSlide} />{/if}
    {#if publishOpen}<PublishTemplateDialog bind:open={publishOpen} presentationId={pres.id} title={pres.title} language={pres.settings.language} />{/if}
    {#if conflictRemote && conflicts.length}<ConflictDialog bind:open={conflictOpen} {conflicts} local={docOf()} remote={conflictRemote} onresolve={resolveConflict} />{/if}
    {#if readonly}<p class="ro-note" role="note">{t('collab.readOnly')}</p>{/if}

    <div class="editor">
      <!-- slide list -->
      <aside class="list" aria-label={t('a11y.slideList')}>
        <div class="list-head">
          <h2>{t('editor.slides')}</h2>
          <div class="addwrap" hidden={readonly}>
            <button class="btn sm" type="button" onclick={() => (catOpen = true)}><Icon name="folder" size={16} />{t('catalogue.fromCatalogue')}</button>
            <button class="btn sm" type="button" aria-haspopup="dialog" onclick={() => { flush(); quizgenOpen = true; }} data-quizgen-open><Icon name="trophy" size={16} />{t('quizgen.editorButton')}</button>
            <button class="btn primary sm" aria-haspopup="menu" aria-expanded={addOpen} bind:this={addBtn} onclick={toggleAdd}><Icon name="plus" size={16} />{t('editor.addSlide')}</button>
            {#if addOpen}
              <div class="addmenu card" role="menu" style={addPos} use:portal>
                {#each slideTypes as ty (ty)}
                  <button role="menuitem" onclick={() => addSlide(ty)}>
                    <span class="ticon"><Icon name={typeIcon[ty]} size={20} /></span>
                    <span><strong>{t('type.' + ty)}</strong><small>{t('typeDesc.' + ty)}</small></span>
                  </button>
                {/each}
              </div>
            {/if}
          </div>
        </div>
        {#if !readonly}<p class="hint">{t('editor.dragHint')}</p>{/if}
        <ol class="slides">
          {#each pres.slides as s, i (s.id)}
            {@const probs = slideProblems(s)}
            <li
              animate:flip={{ duration: 200 }}
              class:over={dragOver === i}
              draggable={!readonly}
              ondragstart={(e) => { dragFrom = i; e.dataTransfer?.setData('text/plain', String(i)); }}
              ondragover={(e) => { e.preventDefault(); dragOver = i; }}
              ondragleave={() => (dragOver = null)}
              ondrop={(e) => { e.preventDefault(); if (dragFrom !== null) moveSlide(dragFrom, i); dragFrom = dragOver = null; }}
              ondragend={() => (dragFrom = dragOver = null)}
            >
              <button
                id="slide-item-{i}"
                class="sitem"
                class:hid={s.hidden}
                class:active={i === sel}
                aria-current={i === sel ? 'true' : undefined}
                onclick={() => (sel = i)}
                onkeydown={(e) => listKey(e, i)}
              >
                <span class="num">{i + 1}</span>
                <span class="ticon"><Icon name={typeIcon[s.type]} size={18} /></span>
                <span class="stitle"><span class="ell">{s.title || t('editor.untitled')}</span><small>{t('type.' + s.type)}{#if s.hidden} · {t('editor.hiddenSlide')}{/if}{#if s.timer} · {formatClock(s.timer)}{/if}</small></span>
                {#if s.hidden}<span class="hid-icon" aria-hidden="true"><Icon name="eye-off" size={16} /></span>{/if}
                {#if myConn && leaseOf(leases, s.id, myConn, 0)}{@const l = leaseOf(leases, s.id, myConn, 0)}<span class="lease" title={t('collab.editingBadge', { name: l?.name ?? '' })}><span aria-hidden="true">✎</span><span class="sr-only">{t('collab.editingBadge', { name: l?.name ?? '' })}</span></span>{/if}
                {#if probs.length}<span class="warn" title={t(probs[0])} aria-label={t(probs[0])}>!</span>{/if}
                <span class="grip" aria-hidden="true"><Icon name="grip" size={16} /></span>
              </button>
            </li>
          {/each}
        </ol>
      </aside>

      <!-- previews -->
      <section class="previews" aria-label={t('dash.preview')}>
        <div class="pv-tabs" role="group">
          <button class="btn sm" class:on={previewMode === 'both'} aria-pressed={previewMode === 'both'} onclick={() => (previewMode = 'both')}>{t('editor.previewScreen')} + {t('editor.previewPhone')}</button>
          <button class="btn sm" class:on={previewMode === 'screen'} aria-pressed={previewMode === 'screen'} onclick={() => (previewMode = 'screen')}><Icon name="monitor" size={16} />{t('editor.previewScreen')}</button>
          <button class="btn sm" class:on={previewMode === 'phone'} aria-pressed={previewMode === 'phone'} onclick={() => (previewMode = 'phone')}><Icon name="user" size={16} />{t('editor.previewPhone')}</button>
        </div>
        <div class="pv {previewMode}">
          {#if previewMode !== 'phone'}
            <div class="screen-pv" aria-hidden="true" inert>
              <SlideStage {slide} settings={pres.settings} results={preview} resultsVisible={true} revealed={true} code={pres.code} {publicURL} preview title={pres.title} respondents={preview?.respondents ?? 0} />
            </div>
          {/if}
          {#if previewMode !== 'screen' && slide}
            <div class="phone" aria-hidden="true">
              <div class="phone-in stage" data-theme={pres.settings.theme} data-font={pres.settings.font} data-decoration={decorationOf(pres.settings.theme)} style={styleString(brandingVars(pres.settings.primary_color, pres.settings.accent_color))} inert>
                <div class="pnotch"></div>
                <div class="pcontent">
                  <h3>{slide.title}</h3>
                  {#if isInteractive(slide.type)}
                    {#key slide.id + slide.type}<AudienceScope lang={pres.settings.language}><AnswerForm slide={$state.snapshot(slide) as Slide} lang={pres.settings.language || lang()} onsubmit={() => {}} /></AudienceScope>{/key}
                  {:else}
                    {#if slide.data_chart}<div class="pchart"><DataChartView chart={$state.snapshot(slide.data_chart) as DataChart} size="sm" lang={pres.settings.language} /></div>{/if}
                    <p class="muted">{tIn(pres.settings.language, slide.type === 'qa' ? 'part.ask' : 'part.waitingNext')}</p>
                  {/if}
                </div>
              </div>
            </div>
          {/if}
        </div>
      </section>

      <!-- properties panel -->
      <section class="props card" aria-label={t('editor.behaviour')}>
        <div class="ptabs" role="tablist">
          <button role="tab" aria-selected={panel === 'content'} onclick={() => (panel = 'content')}><Icon name="edit" size={16} />{t('editor.content')}</button>
          <button role="tab" aria-selected={panel === 'design'} onclick={() => (panel = 'design')}><Icon name="palette" size={16} />{t('editor.design')}</button>
          <button role="tab" aria-selected={panel === 'settings'} onclick={() => (panel = 'settings')}><Icon name="settings" size={16} />{t('editor.behaviour')}</button>
        </div>

        <div class="pbody" role="tabpanel">
          {#if lease}<p class="lease-note" role="status"><span aria-hidden="true">✎</span> {t('collab.editingSlide', { name: lease.name })}</p>{/if}
          <fieldset class="pfs" disabled={readonly}>
          {#if panel === 'content'}
            {#if !slide}
              <button class="btn primary" onclick={() => addSlide('multiple_choice')}><Icon name="plus" />{t('editor.addSlide')}</button>
            {:else}
              <label class="field"><span>{t('editor.changeType')}</span>
                <select value={slide.type} onchange={(e) => changeType((e.currentTarget as HTMLSelectElement).value as SlideType)}>
                  {#each slideTypes as ty (ty)}<option value={ty}>{t('type.' + ty)}</option>{/each}
                </select>
              </label>
              <label class="field"><span>{slide.type === 'content' || isSpecial(slide.type) ? t('editor.heading') : t('editor.question')}</span>
                <textarea id="q-title" class="qinput" rows="2" bind:value={slide.title} oninput={changed} maxlength="300" placeholder={isSpecial(slide.type) ? t('special.title.' + slide.type) : undefined}></textarea>
              </label>
              {#if slide.type === 'content'}
                <label class="field"><span>{t('editor.body')}</span><textarea rows="5" bind:value={slide.body} oninput={changed} maxlength="4000"></textarea></label>
                {#key slide.id + ':' + restored}<DataChartEditor bind:slide={pres.slides[Math.min(sel, pres.slides.length - 1)]} onchange={changed} />{/key}
              {/if}

              {#key slide.id + ':' + restored}<QuestionEditor {slide} {changed} lang={pres.settings.language} />{/key}

              {#if editsOptions(slide)}
                <fieldset class="opts">
                  <legend>{slide.type === 'scale' ? t('editor.statements') : slide.type === 'matrix' || slide.type === 'best_worst' || slide.type === 'pairwise' ? t('editor.items') : t('editor.options')}</legend>
                  {#each slide.options ?? [] as o, i (o.id)}
                    <div class="opt" animate:flip={{ duration: 180 }}>
                      {#if marksCorrect(slide)}
                        <button class="correct" class:on={slide.correct?.includes(o.id)} aria-pressed={slide.correct?.includes(o.id)} aria-label={t(slide.type === 'prediction' ? 'editor.markActual' : 'editor.markCorrect', { option: o.label })} title={t(slide.type === 'prediction' ? 'editor.actual' : 'editor.correct')} onclick={() => toggleCorrect(o)}><Icon name="check" size={16} /></button>
                      {:else}
                        <span class="dot" style:background="var(--chart-{(i % 6) + 1})"></span>
                      {/if}
                      <label class="sr-only" for="opt-{o.id}">{t('editor.option')} {i + 1}</label>
                      <input id="opt-{o.id}" class="opt-input" bind:value={o.label} oninput={changed} onkeydown={(e) => optKey(e, i)} maxlength="200" />
                      <button class="btn sm ghost icon" aria-label={t('editor.moveUp')} disabled={i === 0} onclick={() => moveOption(i, -1)}><Icon name="chevron-up" size={16} /></button>
                      <button class="btn sm ghost icon" aria-label={t('editor.moveDown')} disabled={i === (slide.options?.length ?? 0) - 1} onclick={() => moveOption(i, 1)}><Icon name="chevron-down" size={16} /></button>
                      <button class="btn sm ghost icon" aria-label="{t('editor.remove')} {o.label}" onclick={() => removeOption(o)}><Icon name="x" size={16} /></button>
                    </div>
                  {/each}
                  <button class="btn sm" disabled={(slide.type === 'best_worst' || slide.type === 'pairwise') && (slide.options?.length ?? 0) >= 20} onclick={addOption}><Icon name="plus" size={16} />{slide.type === 'scale' ? t('editor.addStatement') : t('editor.addOption')}</button>
                </fieldset>
              {/if}
              {#key slide.id + ':' + restored}<ExerciseEditor {slide} {changed} lang={pres.settings.language} />{/key}
              {#key slide.id + ':' + restored}<PuzzleEditor {slide} {changed} slides={pres.slides} />{/key}
              {#if isSpecial(slide.type)}{#key slide.id + ':' + restored}<SpecialEditor {slide} {changed} />{/key}{/if}

              {#if slide.type === 'image_choice'}
                {#key slide.id + ':' + restored}<ImageOptionsEditor {slide} {changed} />{/key}
                <label class="check"><input type="checkbox" bind:checked={slide.multi_select} onchange={changed} />{t('editor.multi')}</label>
                {#if slide.multi_select}
                  <label class="field small"><span>{t('editor.maxChoices')}</span><input type="number" min="1" max={slide.options?.length ?? 1} value={slide.max_choices ?? slide.options?.length} oninput={(e) => { slide.max_choices = numberInput(e); changed(); }} /></label>
                {/if}
                <div class="field"><span class="label">{t('editor.chart')}</span>
                  <div class="seg-wrap">
                    {#each ['bars', 'columns'] as c (c)}<button class="btn sm" class:on={(slide.chart || 'bars') === c} aria-pressed={(slide.chart || 'bars') === c} onclick={() => { slide.chart = c; changed(); }}>{t('editor.chart.' + c)}</button>{/each}
                  </div>
                </div>
              {/if}
              {#if slide.type === 'slider'}
                {#key slide.id + ':' + restored}<SliderEditor {slide} {changed} />{/key}
              {/if}
              {#if slide.type === 'multiple_choice'}
                <label class="check"><input type="checkbox" bind:checked={slide.multi_select} onchange={changed} />{t('editor.multi')}</label>
                {#if slide.multi_select}
                  <label class="field small"><span>{t('editor.maxChoices')}</span><input type="number" min="1" max={slide.options?.length ?? 1} value={slide.max_choices ?? slide.options?.length} oninput={(e) => { slide.max_choices = numberInput(e); changed(); }} /></label>
                {/if}
                <div class="field"><span class="label">{t('editor.chart')}</span>
                  <div class="seg-wrap">
                    {#each charts as c (c)}<button class="btn sm" class:on={(slide.chart || 'bars') === c} aria-pressed={(slide.chart || 'bars') === c} onclick={() => { slide.chart = c; changed(); }}>{t('editor.chart.' + c)}</button>{/each}
                  </div>
                </div>
              {/if}
              {#if slide.type === 'quiz'}
                <div class="grid2">
                  <label class="field"><span>{t('editor.timeLimit')}</span><input type="number" min="5" max={slide.quiz_kind === 'graded' ? 900 : 300} value={slide.time_limit ?? 20} oninput={(e) => { slide.time_limit = numberInput(e); changed(); }} /></label>
                  <label class="field"><span>{t('editor.points')}</span><input type="number" min="10" max="10000" step="10" value={slide.points ?? 1000} oninput={(e) => { slide.points = numberInput(e); changed(); }} /></label>
                </div>
              {/if}
              {#if slide.type === 'scale'}
                <div class="grid2">
                  <label class="field"><span>{t('editor.scaleMin')}</span><select value={String(slide.scale_min ?? 1)} onchange={(e) => { slide.scale_min = numberInput(e); changed(); }}><option value="0">0</option><option value="1">1</option></select></label>
                  <label class="field"><span>{t('editor.scaleMax')}</span><input type="number" min="2" max="10" value={slide.scale_max ?? 5} oninput={(e) => { slide.scale_max = numberInput(e); changed(); }} /></label>
                  <label class="field"><span>{t('editor.minLabel')}</span><input bind:value={slide.min_label} oninput={changed} maxlength="200" /></label>
                  <label class="field"><span>{t('editor.maxLabel')}</span><input bind:value={slide.max_label} oninput={changed} maxlength="200" /></label>
                </div>
              {/if}
              {#if slide.type === 'points'}
                <label class="field small"><span>{t('editor.budget')}</span><input type="number" min="10" max="1000" step="10" value={slide.budget ?? 100} oninput={(e) => { slide.budget = numberInput(e); changed(); }} /></label>
              {/if}
              {#if slide.type === 'number'}
                <div class="grid2">
                  <label class="field"><span>{t('editor.minValue')}</span><input type="number" step="any" value={slide.min_value ?? 0} oninput={(e) => { slide.min_value = floatInput(e) ?? 0; changed(); }} /></label>
                  <label class="field"><span>{t('editor.maxValue')}</span><input type="number" step="any" value={slide.max_value ?? 100} oninput={(e) => { slide.max_value = floatInput(e) ?? 0; changed(); }} /></label>
                  <label class="field"><span>{t('editor.step')}</span><input type="number" step="any" min="0" value={slide.step ?? 1} oninput={(e) => { slide.step = floatInput(e); changed(); }} /></label>
                  <label class="field"><span>{t('editor.unit')}</span><input bind:value={slide.unit} oninput={changed} maxlength="32" /></label>
                </div>
                <label class="field"><span>{t('editor.correctValue')} <small class="muted">({t('common.optional')})</small></span>
                  <input type="number" step="any" value={slide.correct_value ?? ''} oninput={(e) => { slide.correct_value = floatInput(e); changed(); }} />
                  <small class="hint">{t('editor.correctValueHint')}</small>
                </label>
              {/if}
              {#if slide.type === 'matrix'}
                <div class="grid2">
                  <label class="field"><span>{t('editor.xLabel')}</span><input bind:value={slide.x_label} oninput={changed} maxlength="200" /></label>
                  <label class="field"><span>{t('editor.yLabel')}</span><input bind:value={slide.y_label} oninput={changed} maxlength="200" /></label>
                </div>
                <fieldset class="group">
                  <legend>{t('editor.quadrants')}</legend>
                  <div class="grid2">
                    {#each [0, 1, 2, 3] as q (q)}
                      <label class="field"><span>{t('editor.quadrant.' + q)}</span>
                        <input value={slide.quadrants?.[q] ?? ''} maxlength="200" oninput={(e) => { const qs = [0, 1, 2, 3].map((k) => slide.quadrants?.[k] ?? ''); qs[q] = (e.currentTarget as HTMLInputElement).value; slide.quadrants = qs; changed(); }} />
                      </label>
                    {/each}
                  </div>
                </fieldset>
              {/if}
              {#if slide.type === 'pin'}
                <label class="field small"><span>{t('editor.maxPins')}</span><input type="number" min="1" max="10" value={slide.max_pins ?? 1} oninput={(e) => { slide.max_pins = numberInput(e); changed(); }} /></label>
                <p class="hint">{t('editor.pinImageHint')}</p>
              {/if}
              {#if slide.type === 'form'}
                {#key restored}<FormFieldsEditor {slide} {changed} lang={pres.settings.language} />{/key}
              {/if}
              {#if isSelfPaced(slide.type) && (pres.settings.pace === 'audience' || slide.branching)}
                {#key slide.id}<BranchingEditor slides={pres.slides} index={Math.min(sel, pres.slides.length - 1)} pace={pres.settings.pace} {changed} />{/key}
              {/if}
              {#if slide.type === 'word_cloud' || slide.type === 'open_text'}
                <div class="grid2">
                  <label class="field"><span>{t('editor.maxEntries')}</span><input type="number" min="1" max="10" value={slide.max_entries ?? 3} oninput={(e) => { slide.max_entries = numberInput(e); changed(); }} /></label>
                  <label class="field"><span>{t('editor.maxLength')}</span><input type="number" min="1" max={slide.type === 'word_cloud' ? 50 : 1000} value={slide.max_length ?? (slide.type === 'word_cloud' ? 25 : 280)} oninput={(e) => { slide.max_length = numberInput(e); changed(); }} /></label>
                </div>
                {#if slide.type === 'word_cloud'}
                  <label class="check"><input type="checkbox" checked={!!slide.merge_words} onchange={(e) => { slide.merge_words = (e.currentTarget as HTMLInputElement).checked; changed(); }} />{t('editor.mergeWords')}</label>
                {/if}
              {/if}
              {#if slide.type === 'open_text'}
                <div class="field"><span class="label">{t('editor.wall')}</span>
                  <div class="seg-wrap">
                    {#each ['cards', 'list'] as l (l)}<button class="btn sm" class:on={(slide.layout || 'cards') === l} aria-pressed={(slide.layout || 'cards') === l} onclick={() => { slide.layout = l; changed(); }}>{t('editor.wall.' + l)}</button>{/each}
                  </div>
                </div>
              {/if}

              {#if timerAllowed(slide.type)}
                {@const question = isInteractive(slide.type)}
                {@const presets = question ? timerPresets : contentPresets}
                <fieldset class="group timer-field">
                  <legend>{t('editor.timer')} <small class="muted">({t('common.optional')})</small></legend>
                  <div class="row timer-row">
                    <label class="sr-only" for="timer-in">{t('editor.timerSeconds')}</label>
                    <input id="timer-in" type="number" min={timerLimits.min} max={timerLimits.max} step="5" inputmode="numeric" value={slide.timer ?? ''} placeholder={t('editor.timerOff')} aria-describedby="timer-hint" aria-invalid={timerInvalid ? 'true' : undefined} oninput={(e) => setTimer((e.currentTarget as HTMLInputElement).value)} />
                    <span aria-hidden="true">{t('editor.secondsShort')}</span>
                  </div>
                  <div class="seg-wrap">
                    <button class="btn sm" class:on={!slide.timer} aria-pressed={!slide.timer} onclick={() => setTimer('')}>{t('editor.timerOff')}</button>
                    {#each presets as p (p)}<button class="btn sm" class:on={slide.timer === p} aria-pressed={slide.timer === p} onclick={() => setTimer(p)}>{formatClock(p)}</button>{/each}
                  </div>
                  <small id="timer-hint" class="hint" class:error-text={timerInvalid} role={timerInvalid ? 'alert' : undefined}>{timerInvalid ? t('editor.timerInvalid', { min: timerLimits.min, max: timerLimits.max }) : t('editor.timerHint')}</small>
                  {#if slide.timer}
                    <div class="timer-opts">
                      <fieldset class="topt">
                        <legend>{t('editor.timerStart')}</legend>
                        {#each ['manual', 'auto'] as v (v)}
                          <label class="check"><input type="radio" name="timer-start" value={v} checked={(slide.timer_start ?? 'manual') === v} onchange={() => setTimerOpt('timer_start', v)} />{t('editor.timerStart.' + v)}</label>
                        {/each}
                      </fieldset>
                      <fieldset class="topt">
                        <legend>{t('editor.timerEnd')}</legend>
                        {#if question}
                          {#each ['lock', 'show'] as v (v)}
                            <label class="check"><input type="radio" name="timer-end" value={v} checked={(slide.timer_end ?? 'lock') === v} onchange={() => setTimerOpt('timer_end', v)} />{t('editor.timerEnd.' + v)}</label>
                          {/each}
                        {:else}
                          <p class="hint">{t('editor.timerEnd.content')}</p>
                        {/if}
                      </fieldset>
                      <fieldset class="topt">
                        <legend>{t('editor.timerShow')}</legend>
                        {#each ['both', 'screen', 'phones'] as v (v)}
                          <label class="check"><input type="radio" name="timer-show" value={v} checked={(slide.timer_show ?? 'both') === v} onchange={() => setTimerOpt('timer_show', v)} />{t('editor.timerShow.' + v)}</label>
                        {/each}
                      </fieldset>
                    </div>
                    {#if question && pres.settings.pace === 'audience'}<p class="hint">{t('editor.timerSelfPaced')}</p>{/if}
                    {#if question && slide.timer_end !== 'show'}<p class="hint">{t('editor.timerTime')}</p>{/if}
                  {/if}
                </fieldset>
              {/if}

              {#if slide.type !== 'leaderboard'}
                {#key slide.id + ':' + restored}<VideoEditor {slide} {changed} info={app.info?.video} />{/key}
              {/if}
              <div class="field to-scope"><button class="btn sm" type="button" onclick={() => (panel = 'settings')}><Icon name="settings" size={16} />{t('scope.slideSettings')}</button></div>
              {#key slide.id + ':' + restored}<LinkEditor {slide} changed={() => changed()} presId={pres.id} {readonly} />{/key}
              {#if !(slide.type === 'quiz' && slide.quiz_kind === 'pin') && slide.type !== 'jigsaw'}
              <div class="field"><span class="label">{t('editor.image')}</span>
                {#if slide.image}
                  <div class="imgrow"><img use:art={slide.image} alt={t('editor.imageAlt')} /><button class="btn sm" type="button" onclick={() => openArt('slide')}><Icon name="palette" size={16} />{t('art.open')}<span class="sr-only">: {t('editor.image')}</span></button>{#if !pinBoard(slide)}<button class="btn sm" type="button" aria-haspopup="dialog" disabled={readonly} onclick={() => (picTools = true)} data-fx-open><Icon name="sliders" size={16} />{t('fx.edit')}<span class="sr-only">: {t('editor.image')}</span></button>{/if}<button class="btn sm danger" onclick={() => { slide.image = ''; slide.image_alt = ''; delete slide.image_fx; changed(); }}><Icon name="trash" size={16} />{t('editor.remove')}</button></div>
                  {#if slide.image_fx}<p class="hint">{t('fx.editedHint')}</p>{/if}
                  <label class="field imgalt"><span>{t('editor.altText')} <small class="muted">({t('common.optional')})</small></span>
                    <input value={slide.image_alt ?? ''} maxlength="300" aria-describedby="slide-img-alt-hint" oninput={(e) => { slide.image_alt = (e.currentTarget as HTMLInputElement).value; changed(); }} />
                    <small class="hint" id="slide-img-alt-hint">{t('editor.imageAltHint')}</small>
                  </label>
                {:else}
                  <div class="imgrow">
                    <label class="btn sm upload"><Icon name="image" size={16} />{uploading === 'slide' ? t('editor.uploading') : t('editor.upload')}<input type="file" accept="image/png,image/jpeg,image/gif,image/webp" class="sr-only" onchange={(e) => upload(e, (u) => { slide.image = u; slide.image_alt = ''; delete slide.image_fx; }, 'slide')} /></label>
                    <button class="btn sm" type="button" onclick={() => openArt('slide')}><Icon name="palette" size={16} />{t('art.open')}<span class="sr-only">: {t('editor.image')}</span></button>
                  </div>
                {/if}
              </div>
              {/if}
              {#if slide.type !== 'content'}
                <label class="field"><span>{t('editor.body')} <small class="muted">({t('common.optional')})</small></span><textarea rows="2" bind:value={slide.body} oninput={changed} maxlength="4000"></textarea></label>
              {/if}
              <label class="field"><span>{t('editor.notes')}</span><textarea rows="3" bind:value={slide.notes} oninput={changed} maxlength="8000"></textarea><small class="hint">{t('editor.notesHint')}</small></label>
              {@const probs = slideProblems(slide)}
              {#if probs.length}<ul class="problems" role="status">{#each probs as p (p)}<li>{t(p)}</li>{/each}</ul>{/if}
              <label class="check"><input type="checkbox" checked={!!slide.hidden} onchange={() => toggleHidden(sel)} />{t('editor.hideSlide')}</label>
              <p class="hint">{t('editor.hideSlideHint')}</p>
              <div class="row slide-actions">
                <button class="btn sm" onclick={() => dupSlide(sel)}><Icon name="copy" size={16} />{t('editor.duplicate')}</button>
                <button class="btn sm danger" onclick={() => removeSlide(sel)}><Icon name="trash" size={16} />{t('editor.delete')}</button>
                <button class="btn sm" type="button" aria-haspopup="dialog" onclick={() => { flush(); slideHistoryOpen = true; }}><Icon name="history" size={16} />{t('versions.slideHistoryButton')}</button>
              </div>
              <div class="row slide-actions">
                <button class="btn sm" type="button" onclick={() => openCatalogueSave('slide')}><Icon name="folder" size={16} />{t('catalogue.saveSlide')}</button>
                {#if pres.slides.some((x) => x.type === 'quiz')}<button class="btn sm" type="button" onclick={() => openCatalogueSave('quiz')}><Icon name="folder" size={16} />{t('catalogue.saveQuiz')}</button>{/if}
              </div>
              {#if slide.source}<p class="hint">{t(slide.source.draw ? 'catalogue.drawnFrom' : 'catalogue.fromVersion', { n: slide.source.version })}</p>{/if}
            {/if}
          {:else if panel === 'design'}
            <div class="field"><span class="label">{t('editor.theme')}</span>
              <div class="themes" role="radiogroup" aria-label={t('editor.theme')}>
                {#each themes.list as th (th.name)}
                  <button role="radio" aria-checked={pres.settings.theme === th.name} class="swatch" class:on={pres.settings.theme === th.name} onclick={() => pickTheme(th.name)} style:background="linear-gradient(135deg, {th.gradient.join(',')})" title={th.font ? `${th.name} · ${fontById(th.font).name}` : th.name}>
                    <span class="sw-title" style:color={th.text} style:font-family={th.font ? fontById(th.font).stack : undefined}>Aa</span>
                    <span class="sw-bars">{#each th.chart.slice(0, 3) as c, k (k)}<i style:background={c}></i>{/each}</span>
                    <span class="sw-name" style:color={th.text}>{th.name}</span>
                  </button>
                {/each}
              </div>
            </div>
            <p class="hint">{t('editor.themeHint')}</p>
            <div class="field"><span class="label" id="font-label">{t('editor.font')}</span>
              <div class="fonts" role="radiogroup" aria-labelledby="font-label">
                {#each fontGroups as g (g.category)}
                  <span class="fcat">{t('fontcat.' + g.category)}</span>
                  {#each g.fonts as f (f.id)}
                    <button role="radio" aria-checked={pres.settings.font === f.id} class="fopt" class:on={pres.settings.font === f.id} onclick={() => pickStyle('font', f.id)} style:font-family={f.stack}>
                      <span class="fname">{f.name}</span><span class="fsample" aria-hidden="true">Åäö Ææø 123</span>
                    </button>
                  {/each}
                {/each}
              </div>
            </div>
            <div class="field"><span class="label">{t('editor.layout')}</span>
              <div class="seg-wrap">{#each layouts as l (l)}<button class="btn sm" class:on={pres.settings.layout === l} aria-pressed={pres.settings.layout === l} onclick={() => pickStyle('layout', l)}>{t('layout.' + l)}</button>{/each}</div>
            </div>
            <div class="field"><span class="label">{t('editor.frame')}</span>
              <div class="seg-wrap">{#each frames as f (f)}<button class="btn sm" class:on={pres.settings.frame === f} aria-pressed={pres.settings.frame === f} onclick={() => pickStyle('frame', f)}>{t('frame.' + f)}</button>{/each}</div>
            </div>
            <label class="field small"><span>{t('editor.screenZoom')}</span>
              <select value={String(clampScale(pres.settings.projector_scale))} aria-describedby="zoom-hint" onchange={(e) => setSetting('projector_scale', clampScale((e.currentTarget as HTMLSelectElement).value))}>
                {#each zoomChoices(pres.settings.projector_scale) as z (z)}<option value={String(z)}>{z} %</option>{/each}
              </select>
              <span class="hint" id="zoom-hint">{t('editor.screenZoomHint')}</span>
            </label>
            <div class="grid2">
              <div class="field"><span class="label">{t('editor.primaryColor')}</span>
                <div class="row">
                  <input type="color" value={pres.settings.primary_color || '#4B4BE0'} oninput={(e) => setSetting('primary_color', (e.currentTarget as HTMLInputElement).value.toUpperCase())} aria-label={t('editor.primaryColor')} />
                  {#if pres.settings.primary_color}<button class="btn sm ghost" onclick={() => setSetting('primary_color', '')}>{t('editor.useTheme')}</button>{/if}
                </div>
              </div>
              <div class="field"><span class="label">{t('editor.accentColor')}</span>
                <div class="row">
                  <input type="color" value={pres.settings.accent_color || '#C2410C'} oninput={(e) => setSetting('accent_color', (e.currentTarget as HTMLInputElement).value.toUpperCase())} aria-label={t('editor.accentColor')} />
                  {#if pres.settings.accent_color}<button class="btn sm ghost" onclick={() => setSetting('accent_color', '')}>{t('editor.useTheme')}</button>{/if}
                </div>
              </div>
            </div>
            {@render deckBackground()}
            {#each [['logo', 'editor.logo']] as [key, label] (key)}
              {@const val = pres.settings[key as 'background' | 'logo']}
              <div class="field"><span class="label">{t(label)}</span>
                {#if val}
                  <div class="imgrow"><img use:art={val} alt="" />{#if key === 'logo'}<button class="btn sm" type="button" onclick={() => openArt('logo')}><Icon name="palette" size={16} />{t('art.open')}<span class="sr-only">: {t(label)}</span></button>{/if}<button class="btn sm danger" onclick={() => setSetting(key as 'background', '')}><Icon name="trash" size={16} />{t('editor.remove')}</button></div>
                {:else}
                  <div class="imgrow">
                    <label class="btn sm upload"><Icon name="image" size={16} />{uploading === key ? t('editor.uploading') : t('editor.upload')}<input type="file" accept="image/png,image/jpeg,image/gif,image/webp" class="sr-only" onchange={(e) => upload(e, (u) => setSetting(key as 'background', u), key)} /></label>
                    {#if key === 'logo'}<button class="btn sm" type="button" onclick={() => openArt('logo')}><Icon name="palette" size={16} />{t('art.open')}<span class="sr-only">: {t(label)}</span></button>{/if}
                  </div>
                {/if}
              </div>
              {#if key === 'logo' && val}<p class="hint">{t('logo.designHint')}</p>{/if}
            {/each}
          {:else}
            <!-- Settings tab: the selected slide's settings first (short), then
                 the presentation's. Slide-level settings, including new ones
                 such as per-slide effects, go inside this first section; a
                 setting that overrides a presentation one uses ScopeOverride
                 and a test in lib/scope.ts (SLIDE_OVERRIDES). -->
            {#if slide}
              <ScopeSection scope="slide" id="scope-slide" title={t('scope.slideTitle', { n: slideNo, title: scopeSlideTitle(slide.title, t('editor.untitled')) })} intro={t('scope.slideIntro')}>
                {#key slide.id + ':' + restored}<SlideSoundEditor {slide} settings={pres.settings} {changed} info={app.info?.audio} slides={pres.slides} />{/key}
                {#if pres.settings.reactions}
                  {#key slide.id + ':' + restored}<SlideReactionsEditor {slide} settings={pres.settings} {changed} slides={pres.slides} />{/key}
                {:else}
                  <p class="hint">{t('reactions.slide')}: {t('scope.reactions.off')}</p>
                {/if}
                {#key slide.id + ':' + restored}<EffectPicker {slide} settings={pres.settings} changed={() => changed()} />{/key}
                {#if pres.settings.logo}{#key slide.id + ':' + restored}<SlideLogoEditor {slide} settings={pres.settings} changed={() => changed()} slides={pres.slides} disabled={readonly} />{/key}{/if}
                {#key slide.id + ':' + restored}<SlideBackgroundEditor {slide} settings={pres.settings} {changed} slides={pres.slides} code={pres.code} title={pres.title} disabled={readonly} />{/key}
              </ScopeSection>
            {:else}
              <p class="hint">{t('scope.noSlide')}</p>
            {/if}
            <ScopeSection scope="deck" id="scope-deck" title={t('scope.deckTitle')} intro={t('scope.deckIntro')}>
            <fieldset class="group">
              <legend>{t('editor.pace')}</legend>
              <label class="check"><input type="radio" name="pace" checked={pres.settings.pace !== 'audience'} onchange={() => setSetting('pace', 'presenter')} />{t('editor.pace.presenter')}</label>
              <label class="check"><input type="radio" name="pace" checked={pres.settings.pace === 'audience'} onchange={() => setSetting('pace', 'audience')} />{t('editor.pace.audience')}</label>
            </fieldset>
            {#if pres.settings.pace === 'audience'}
              <FlowOverview slides={pres.slides} onselect={(i) => { sel = i; panel = 'content'; }} />
              <label class="check"><input type="checkbox" checked={!!pres.settings.shuffle_questions} disabled={!canShuffleQuestions(pres.slides)} onchange={(e) => setSetting('shuffle_questions', (e.currentTarget as HTMLInputElement).checked)} />{t('editor.shuffleQuestions')}</label>
              <p class="hint">{t(canShuffleQuestions(pres.slides) ? 'editor.shuffleQuestionsHint' : 'editor.shuffleQuestionsBranching')}</p>
            {/if}
            <ProgressSettingsEditor settings={pres.settings} changed={() => changed('settings')} />
            <LogoSettingsEditor settings={pres.settings} {slide} slides={pres.slides} code={pres.code} {publicURL} title={pres.title} changed={() => changed('settings')} disabled={readonly} ondesign={() => (panel = 'design')} />
            <fieldset class="group special-phones" disabled={readonly}>
              <legend>{t('special.phones')}</legend>
              <label class="check"><input type="checkbox" checked={!pres.settings.hide_start_on_phones} aria-describedby="special-phones-hint" onchange={(e) => setSetting('hide_start_on_phones', !(e.currentTarget as HTMLInputElement).checked)} />{t('special.phones.start')}</label>
              <label class="check"><input type="checkbox" checked={!pres.settings.hide_end_on_phones} aria-describedby="special-phones-hint" onchange={(e) => setSetting('hide_end_on_phones', !(e.currentTarget as HTMLInputElement).checked)} />{t('special.phones.end')}</label>
              <p class="hint" id="special-phones-hint">{t('special.phones.hint')}</p>
            </fieldset>
            <DrawSettingsEditor settings={pres.settings} presentationId={pres.id} changed={() => changed('settings')} />
            <label class="check"><input type="checkbox" checked={pres.settings.results_on_phones} onchange={(e) => setSetting('results_on_phones', (e.currentTarget as HTMLInputElement).checked)} />{t('editor.resultsOnPhones')}</label>
            <label class="check"><input type="checkbox" checked={!!pres.settings.hide_results} onchange={(e) => setSetting('hide_results', (e.currentTarget as HTMLInputElement).checked)} />{t('editor.hideResults')}</label>
            <label class="check"><input type="checkbox" checked={pres.settings.show_join_bar !== false} onchange={(e) => setSetting('show_join_bar', (e.currentTarget as HTMLInputElement).checked)} />{t('editor.showJoinBar')}</label>
            <label class="check"><input type="checkbox" checked={pres.settings.qa_enabled} onchange={(e) => setSetting('qa_enabled', (e.currentTarget as HTMLInputElement).checked)} />{t('editor.qaEnabled')}</label>
            {#if pres.settings.qa_enabled}<label class="check indent"><input type="checkbox" checked={!!pres.settings.qa_moderation} onchange={(e) => setSetting('qa_moderation', (e.currentTarget as HTMLInputElement).checked)} />{t('editor.qaModeration')}</label>{/if}
            {#if pres.settings.qa_enabled}
              <fieldset class="qahours indent">
                <legend>{t('editor.qaHours')}</legend>
                <p class="hint" id="qa-hours-hint">{t('editor.qaHoursHint', { tz: Intl.DateTimeFormat().resolvedOptions().timeZone })}</p>
                <label class="field"><span>{t('editor.qaOpensAt')}</span><input type="datetime-local" aria-describedby="qa-hours-hint" value={toLocalInput(pres.settings.qa_opens_at)} onchange={(e) => setSetting('qa_opens_at', fromLocalInput((e.currentTarget as HTMLInputElement).value))} /></label>
                <label class="field"><span>{t('editor.qaClosesAt')}</span><input type="datetime-local" aria-describedby="qa-hours-hint" value={toLocalInput(pres.settings.qa_closes_at)} onchange={(e) => setSetting('qa_closes_at', fromLocalInput((e.currentTarget as HTMLInputElement).value))} /></label>
                <label class="check"><input type="checkbox" checked={!!pres.settings.qa_publish_followup} onchange={(e) => setSetting('qa_publish_followup', (e.currentTarget as HTMLInputElement).checked)} />{t('editor.qaPublishFollowup')}</label>
              </fieldset>
            {/if}
            <label class="check"><input type="checkbox" checked={!!pres.settings.text_moderation} onchange={(e) => setSetting('text_moderation', (e.currentTarget as HTMLInputElement).checked)} />{t('editor.textModeration')}</label>
            <label class="check"><input type="checkbox" checked={pres.settings.reactions} onchange={(e) => setSetting('reactions', (e.currentTarget as HTMLInputElement).checked)} />{t('editor.reactions')}</label>
            {#if pres.settings.reactions}
              <div class="indent">
                <ReactionSetEditor set={pres.settings.reaction_set?.length ? pres.settings.reaction_set : DEFAULT_REACTIONS} legend={t(pres.settings.reaction_set?.length ? 'reactions.own' : 'reactions.standardSet')} onchange={(s) => setSetting('reaction_set', s)} reset={pres.settings.reaction_set?.length ? () => setSetting('reaction_set', undefined) : undefined} />
                <p class="hint">{t('reactions.settingsHint')}</p>
                {#if ownReactions}<p class="hint scope-count">{t('scope.overriddenOn', { count: ownReactions })}</p>{/if}
              </div>
            {/if}
            {@render deckBackground()}
            <SoundSettingsEditor settings={pres.settings} changed={() => changed('settings')} info={app.info?.audio} />
            {#if ownSound}<p class="hint scope-count">{t('sound.slideTitle')}: {t('scope.overriddenOn', { count: ownSound })}</p>{/if}
            <label class="check"><input type="checkbox" checked={!!pres.settings.effects_off} aria-describedby="effects-off-hint" onchange={(e) => setSetting('effects_off', (e.currentTarget as HTMLInputElement).checked || undefined)} />{t('effects.settingOff')}</label>
            <p class="hint" id="effects-off-hint">{t('effects.settingOffHint')}</p>
            {#if aiEnabled || pres.settings.ai_opt_out}<label class="check"><input type="checkbox" checked={!!pres.settings.ai_opt_out} onchange={(e) => setSetting('ai_opt_out', (e.currentTarget as HTMLInputElement).checked)} />{t('ai.optOut')}</label>{/if}
            <label class="field small"><span>{t('editor.breakdownMin')}</span>
              <input type="number" min="0" max="1000" value={pres.settings.breakdown_min_group || ''} aria-describedby="bd-min-hint" oninput={(e) => setSetting('breakdown_min_group', Math.max(0, Math.min(1000, Math.round(Number((e.currentTarget as HTMLInputElement).value) || 0))))} />
              <span class="hint" id="bd-min-hint">{t('editor.breakdownMinHint')}</span>
            </label>
            <label class="check"><input type="checkbox" checked={pres.settings.nicknames} onchange={(e) => setSetting('nicknames', (e.currentTarget as HTMLInputElement).checked)} />{t('editor.nicknames')}</label>
            <label class="check"><input type="checkbox" checked={!!pres.settings.avatars} aria-describedby="avatars-hint" onchange={(e) => setSetting('avatars', (e.currentTarget as HTMLInputElement).checked)} />{t('editor.avatars')}</label>
            <p class="hint indent" id="avatars-hint">{t('editor.avatarsHint')}</p>
            {#if pres.settings.teams?.enabled || pres.slides.some((x) => x.type === 'quiz')}<TeamsEditor settings={pres.settings} {changed} />{/if}
            <JoinSettingsEditor settings={pres.settings} changed={() => changed('settings')} code={pres.code} presId={pres.id} canPresent={!!perms?.actions.present && !readonly} oncode={(c) => pres && (pres.code = c)} />
            <ParticipantAccessEditor settings={pres.settings} changed={() => changed('settings')} />
            <ChainEditor settings={pres.settings} changed={() => changed('settings')} presId={pres.id} {readonly} />
            <label class="field"><span>{t('editor.profanity')}</span>
              <select value={pres.settings.profanity || 'inherit'} onchange={(e) => setSetting('profanity', (e.currentTarget as HTMLSelectElement).value)}>
                {#each ['inherit', 'mask', 'block', 'off'] as p (p)}<option value={p}>{t('editor.profanity.' + p)}</option>{/each}
              </select>
            </label>
            <label class="field"><span>{t('editor.language')}</span>
              <select value={pres.settings.language} onchange={(e) => setSetting('language', (e.currentTarget as HTMLSelectElement).value)}>
                {#each supported as l (l)}<option value={l}>{languageNames[l]}</option>{/each}
              </select>
            </label>
            <label class="check"><input type="checkbox" bind:checked={pres.archived} onchange={changed} />{t('editor.archived')}</label>
            <div class="row">
              <a class="btn sm" href="/api/v1/presentations/{pres.id}/document?format=json" download><Icon name="download" size={16} />{t('editor.exportJSON')}</a>
              <a class="btn sm" href="/api/v1/presentations/{pres.id}/document?format=yaml" download><Icon name="download" size={16} />{t('editor.exportYAML')}</a>
              <a class="btn sm" href="/api/v1/presentations/{pres.id}/document?format=md" download><Icon name="download" size={16} />{t('editor.exportMarkdown')}</a>
              <MoreFormats small formats={contentFormats} href={(f) => withFormat(`/api/v1/presentations/${pres!.id}/document`, f)} />
            </div>
            <div class="row"><button class="btn sm" type="button" onclick={() => openCatalogueSave('template')}><Icon name="folder" size={16} />{t('catalogue.saveTemplate')}</button></div>
            </ScopeSection>
          {/if}
          </fieldset>
        </div>
      </section>
    </div>
  {/if}
</Shell>


<style>
  .pad { padding: 3rem; }
  .topbar { display: flex; align-items: center; gap: 0.6rem; margin-bottom: 1rem; flex-wrap: wrap; }
  .title-input { flex: 0 1 420px; font-size: 1.3rem; font-weight: 800; border-color: transparent; background: transparent; }
  .title-input:hover { border-color: var(--border); }
  .status { display: inline-flex; align-items: center; gap: 0.35rem; font-size: 0.85rem; color: var(--muted); font-weight: 600; }
  .status.error, .status.conflict { color: var(--danger); }
  .spinner.small { width: 0.9em; height: 0.9em; border-width: 2px; }
  .editor { display: grid; grid-template-columns: 260px minmax(0, 1fr) 380px; gap: 1.2rem; align-items: start; }
  .list { position: sticky; top: 80px; max-height: calc(100dvh - 100px); overflow: hidden auto; padding: 0.2rem; min-width: 0; }
  .list-head { display: flex; align-items: center; justify-content: space-between; gap: 0.5rem; }
  .list-head h2 { font-size: 1rem; margin: 0; }
  .addwrap { position: relative; }
  :global(.addmenu) { position: fixed; z-index: 60; width: 320px; max-width: calc(100vw - 16px); padding: 0.4rem; display: grid; align-content: start; overflow-y: auto; overscroll-behavior: contain; }
  :global(.addmenu button) { display: flex; gap: 0.7rem; align-items: center; text-align: start; padding: 0.55rem; border: 0; border-radius: var(--radius-sm); background: none; color: var(--text); font: inherit; cursor: pointer; }
  :global(.addmenu button:hover), :global(.addmenu button:focus-visible) { background: var(--surface-2); }
  :global(.addmenu small) { display: block; color: var(--muted); font-size: 0.8rem; }
  .ticon { width: 34px; height: 34px; display: grid; place-items: center; border-radius: 10px; background: var(--primary-soft); color: var(--primary); flex: none; }
  .hint { font-size: 0.78rem; color: var(--muted); margin: 0.4rem 0 0.6rem; }
  .slides { list-style: none; padding: 0; margin: 0; display: grid; grid-template-columns: minmax(0, 1fr); gap: 0.4rem; }
  .slides li { min-width: 0; }
  .slides li.over { outline: 2px dashed var(--primary); border-radius: var(--radius); }
  .sitem { width: 100%; min-width: 0; display: flex; align-items: center; gap: 0.55rem; padding: 0.55rem 0.6rem; border-radius: var(--radius); border: 1.5px solid var(--border); background: var(--surface); color: var(--text); font: inherit; text-align: start; cursor: pointer; }
  .sitem.active { border-color: var(--primary); background: var(--primary-soft); }
  .num { font-weight: 800; color: var(--muted); width: 1.3rem; text-align: center; font-size: 0.85rem; }
  .sitem .ticon { width: 30px; height: 30px; }
  .stitle { flex: 1; min-width: 0; font-weight: 650; font-size: 0.9rem; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; display: grid; }
  .ell { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .stitle small { color: var(--muted); font-weight: 500; font-size: 0.75rem; }
  .warn { width: 20px; height: 20px; border-radius: 50%; background: var(--danger); color: #fff; font-size: 0.75rem; font-weight: 900; display: grid; place-items: center; }
  .grip { color: var(--muted); cursor: grab; }
  .undo { display: flex; gap: 0.1rem; }
  .pfs { border: 0; padding: 0; margin: 0; min-width: 0; }
  .ro-note { margin: -0.4rem 0 0.8rem; font-size: 0.9rem; color: var(--muted); }
  .lease { display: inline-grid; place-items: center; width: 22px; height: 22px; border-radius: 50%; background: var(--primary-soft); color: var(--text); font-size: 0.8rem; flex: none; }
  .lease-note { margin: 0 0 0.8rem; padding: 0.5rem 0.7rem; border-radius: var(--radius-sm); background: var(--primary-soft); font-size: 0.88rem; }
  .sitem.hid { border-style: dashed; background: var(--surface-2); }
  .sitem.hid .ell { font-style: italic; color: var(--muted); }
  .hid-icon { color: var(--muted); display: inline-flex; }
  .timer-row { display: flex; align-items: center; gap: 0.4rem; margin: 0.3rem 0; }
  .timer-row input { max-width: 120px; }
  .timer-field { margin-bottom: 1rem; }
  .timer-opts { display: flex; flex-wrap: wrap; gap: 0.4rem 1.5rem; margin-top: 0.6rem; }
  .topt { border: 0; padding: 0; margin: 0; min-width: 0; display: grid; gap: 0.15rem; align-content: start; }
  .topt legend { font-weight: 650; font-size: 0.92rem; padding: 0; margin-bottom: 0.2rem; }
  .topt .hint { max-width: 22rem; margin: 0; }
  .previews { display: grid; gap: 0.8rem; min-width: 0; }
  .pv-tabs { display: flex; gap: 0.3rem; flex-wrap: wrap; }
  .pv { display: grid; grid-template-columns: minmax(0, 1fr) 230px; gap: 1rem; align-items: start; }
  .pv.screen { grid-template-columns: 1fr; }
  .pv.phone { grid-template-columns: 1fr; justify-items: center; }
  .screen-pv { aspect-ratio: 16 / 9; border-radius: var(--radius); overflow: hidden; box-shadow: var(--shadow-lg); border: 1px solid var(--border); }
  .phone { width: 230px; aspect-ratio: 9 / 18.5; border-radius: 34px; padding: 9px; background: #111; box-shadow: var(--shadow-lg); }
  .pv.phone .phone { width: 300px; }
  .phone-in { width: 100%; height: 100%; border-radius: 26px; overflow: hidden; background: var(--bg-gradient); font-size: 12px; position: relative; }
  .pnotch { width: 40%; height: 18px; margin: 0 auto; background: #111; border-radius: 0 0 12px 12px; }
  .pcontent { padding: 0.8rem; display: grid; gap: 0.6rem; zoom: 0.82; overflow: hidden; max-height: calc(100% - 18px); }
  .pcontent h3 { font-size: 1.25rem; margin: 0; }
  .pchart { height: 260px; display: flex; }
  .props { min-width: 0; position: sticky; top: 80px; max-height: calc(100dvh - 100px); overflow: auto; padding: 0; }
  .ptabs { display: grid; grid-template-columns: repeat(3, 1fr); border-bottom: 1px solid var(--border); position: sticky; top: 0; background: var(--surface); z-index: 2; }
  .ptabs button { display: flex; gap: 0.35rem; align-items: center; justify-content: center; min-height: 48px; border: 0; background: none; font: inherit; font-weight: 650; color: var(--muted); cursor: pointer; border-bottom: 3px solid transparent; }
  .ptabs button[aria-selected='true'] { color: var(--text); border-bottom-color: var(--primary); }
  .pbody { padding: 1rem 1.1rem 1.4rem; }
  .qinput { font-size: 1.1rem; font-weight: 650; min-height: 3.5rem; }
  .opts { border: 0; padding: 0; margin: 0 0 1rem; display: grid; gap: 0.4rem; }
  .opts legend { font-weight: 650; font-size: 0.92rem; margin-bottom: 0.4rem; padding: 0; }
  .opt { display: flex; align-items: center; gap: 0.25rem; }
  .opt input { min-height: 40px; }
  .dot { width: 12px; height: 12px; border-radius: 50%; flex: none; margin: 0 0.3rem; }
  .correct { width: 30px; height: 30px; flex: none; border-radius: 50%; border: 2px solid var(--border); background: var(--surface); color: transparent; display: grid; place-items: center; cursor: pointer; }
  .correct.on { background: var(--success); border-color: var(--success); color: #fff; }
  .grid2 { display: grid; grid-template-columns: 1fr 1fr; gap: 0 0.7rem; }
  .small input { max-width: 120px; }
  .seg-wrap { display: flex; flex-wrap: wrap; gap: 0.3rem; }
  .imgrow { display: flex; align-items: center; flex-wrap: wrap; gap: 0.6rem; }
  .imgalt { margin-top: 0.5rem; }
  .imgrow img { width: 96px; height: 60px; object-fit: cover; border-radius: var(--radius-sm); border: 1px solid var(--border); }
  .upload { cursor: pointer; justify-self: start; }
  .problems { color: var(--danger); font-weight: 600; font-size: 0.9rem; padding-left: 1.1rem; }
  .slide-actions { margin-top: 0.5rem; }
  .cat-updates { border: 1px solid var(--border); border-inline-start: 4px solid var(--primary); border-radius: var(--radius-sm); padding: 0.5rem 0.8rem; margin-bottom: 0.8rem; background: var(--surface); }
  .cat-updates h2 { font-size: 0.95rem; margin: 0 0 0.3rem; }
  .cat-updates ul { list-style: none; margin: 0; padding: 0; display: grid; gap: 0.3rem; }
  .cat-updates li { display: flex; gap: 0.6rem; align-items: center; justify-content: space-between; flex-wrap: wrap; }
  .themes { display: grid; grid-template-columns: repeat(auto-fill, minmax(78px, 1fr)); gap: 0.45rem; }
  .swatch { position: relative; aspect-ratio: 4 / 3; border-radius: var(--radius-sm); border: 2px solid var(--border); padding: 0.35rem; cursor: pointer; display: grid; grid-template-rows: auto 1fr auto; text-align: start; overflow: hidden; }
  .swatch.on { border-color: var(--primary); box-shadow: 0 0 0 3px var(--primary-soft); }
  .sw-title { font-weight: 800; font-size: 0.95rem; }
  .sw-bars { display: flex; gap: 3px; align-items: flex-end; }
  .sw-bars i { width: 8px; height: 14px; border-radius: 2px; }
  .sw-bars i:nth-child(2) { height: 20px; }
  .sw-name { font-size: 0.68rem; font-weight: 700; text-transform: capitalize; }
  .fonts { display: grid; grid-template-columns: repeat(auto-fill, minmax(140px, 1fr)); gap: 0.35rem; max-height: 360px; overflow: auto; padding: 0.15rem; }
  .fcat { grid-column: 1 / -1; font-size: 0.75rem; font-weight: 700; text-transform: uppercase; letter-spacing: 0.04em; color: var(--muted); margin-top: 0.35rem; }
  .fopt { display: grid; gap: 0.1rem; text-align: start; padding: 0.4rem 0.55rem; min-height: 44px; border-radius: var(--radius-sm); border: 1.5px solid var(--border); background: var(--surface); color: var(--text); cursor: pointer; }
  .fopt.on { border-color: var(--primary); box-shadow: 0 0 0 3px var(--primary-soft); }
  .fname { font-size: 1rem; font-weight: 650; line-height: 1.2; }
  .fsample { font-size: 0.75rem; color: var(--muted); }
  .group { border: 0; padding: 0; margin: 0 0 0.6rem; }
  .group legend { font-weight: 650; padding: 0; }
  .indent { padding-left: 1.8rem; }
  @media (max-width: 1280px) {
    .editor { grid-template-columns: 220px minmax(0, 1fr) 340px; }
    .pv { grid-template-columns: 1fr; }
    .phone { display: none; }
    .pv.phone .phone { display: block; }
  }
  @media (max-width: 980px) {
    .editor { grid-template-columns: 1fr; }
    .list, .props { position: static; max-height: none; }
  }
</style>
