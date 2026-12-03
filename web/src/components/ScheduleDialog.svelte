<script lang="ts">
  import { ask } from '../state/ask.svelte';
  import { api, ApiError } from '../lib/api';
  import {
    analyticsURL,
    buildSpec,
    canRepeat,
    canRestore,
    canSkip,
    emptyForm,
    formError,
    formFromSpec,
    formatIn,
    icsURL,
    LIMITS,
    parseEmails,
    plausibleEmail,
    scheduleURL,
    timezones,
    WEEKDAYS,
    weekdayNames,
    type Occurrence,
    type Recipient,
    type RecipientList,
    type ScheduleForm,
    type ScheduleResponse,
  } from '../lib/schedule';
  import type { PresentationSummary } from '../lib/types';
  import { errorText, toast } from '../state/app.svelte';
  import { lang, t } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';
  import Modal from './Modal.svelte';

  // "Schedule": a timed start (absolute or relative), an optional
  // recurrence and closing time, the upcoming occurrences (pause, resume,
  // skip) and the people invited by e-mail.
  let { open = $bindable(false), id, title = '' }: { open?: boolean; id: string; title?: string } = $props();

  const uid = 'sc-' + Math.random().toString(36).slice(2, 8);
  let data = $state<ScheduleResponse | null>(null);
  let form = $state<ScheduleForm>(emptyForm(Date.now()));
  let others = $state<PresentationSummary[]>([]);
  let loadErr = $state('');
  let saveErr = $state('');
  let busy = $state(false);
  let skew = 0;
  let recips = $state<RecipientList | null>(null);
  let emails = $state('');
  let recipErr = $state('');
  let status = $state('');
  let loadedFor = '';

  $effect(() => {
    if (open && loadedFor !== id) {
      loadedFor = id;
      load();
    }
    if (!open) loadedFor = '';
  });

  const now = () => Date.now() + skew;
  const zones = $derived(timezones(form.timezone));
  const days = $derived(weekdayNames(lang()));
  const canEdit = $derived(!!data?.can_edit);
  const occurrences = $derived(data?.occurrences ?? []);

  function apply(r: ScheduleResponse) {
    data = r;
    skew = r.server_time - Date.now();
    form = r.schedule ? formFromSpec(r.schedule.spec, now()) : emptyForm(now());
  }

  async function load() {
    loadErr = '';
    data = null;
    recips = null;
    try {
      const r = await api.get<ScheduleResponse>(scheduleURL(id));
      apply(r);
      if (r.schedule && r.can_edit) loadRecipients();
      const [mine, shared] = await Promise.all([
        api.get<PresentationSummary[]>('/api/v1/presentations').catch(() => []),
        api.get<PresentationSummary[]>('/api/v1/presentations?scope=shared').catch(() => []),
      ]);
      const seen = new Set<string>();
      others = [...mine, ...shared].filter((p) => p.id !== id && !p.archived && !seen.has(p.id) && (seen.add(p.id), true));
    } catch (e) {
      loadErr = errorText(e, t('common.error'));
    }
  }

  async function loadRecipients() {
    try {
      recips = await api.get<RecipientList>(scheduleURL(id, '/recipients'));
    } catch {
      recips = null;
    }
  }

  async function save(e: SubmitEvent) {
    e.preventDefault();
    if (busy) return;
    const k = formError(form);
    if (k) {
      saveErr = t(k);
      return;
    }
    saveErr = '';
    busy = true;
    try {
      apply(await api.put<ScheduleResponse>(scheduleURL(id), buildSpec(form)));
      if (!recips) loadRecipients();
      toast(t('schedule.saved'), 'ok');
    } catch (err) {
      saveErr = errorText(err, t('common.error'));
    } finally {
      busy = false;
    }
  }

  async function act(path: string, method: 'POST' | 'DELETE', done: string) {
    if (busy) return;
    busy = true;
    try {
      const r = method === 'POST' ? await api.post<ScheduleResponse>(scheduleURL(id, path)) : await api.del<ScheduleResponse>(scheduleURL(id, path));
      if (r) apply(r);
      else apply({ ...(data as ScheduleResponse), schedule: null, occurrences: [] });
      status = done;
    } catch (err) {
      toast(err instanceof ApiError && err.status === 409 ? t('schedule.tooLate') : errorText(err, t('common.error')), 'error');
    } finally {
      busy = false;
    }
  }

  async function remove() {
    if (!(await ask(t('schedule.removeConfirm'), { danger: true, confirm: t('schedule.remove') }))) return;
    await act('', 'DELETE', t('schedule.removed'));
    recips = null;
  }

  async function addRecipients(e: SubmitEvent) {
    e.preventDefault();
    const list = parseEmails(emails);
    const bad = list.filter((x) => !plausibleEmail(x));
    if (!list.length || bad.length) {
      recipErr = bad.length ? t('schedule.badEmails', { list: bad.slice(0, 3).join(', ') }) : t('schedule.noEmails');
      return;
    }
    if (list.length > LIMITS.recipientsPerRequest) {
      recipErr = t('schedule.tooManyAtOnce', { max: LIMITS.recipientsPerRequest });
      return;
    }
    recipErr = '';
    try {
      recips = await api.post<RecipientList>(scheduleURL(id, '/recipients'), { emails: list, lang: lang() });
      emails = '';
      status = t('schedule.recipientsAdded', { count: list.length });
    } catch (err) {
      recipErr = errorText(err, t('common.error'));
    }
  }

  async function removeRecipient(r: Recipient) {
    try {
      await api.del(scheduleURL(id, '/recipients/' + encodeURIComponent(r.id)));
      if (recips) recips = { ...recips, recipients: recips.recipients.filter((x) => x.id !== r.id) };
      status = t('schedule.recipientRemoved', { email: r.email });
    } catch (err) {
      toast(errorText(err, t('common.error')), 'error');
    }
  }

  const when = (o: Occurrence) => formatIn(o.starts_at, lang(), form.timezone);
  const anchorLabel = (pid: string) => others.find((p) => p.id === pid)?.title ?? '';
</script>

<Modal bind:open title={title ? t('schedule.titleFor', { title }) : t('schedule.title')} wide>
  <p class="sr-only" role="status" aria-live="polite">{status}</p>
  {#if loadErr}
    <p class="error-text" role="alert">{loadErr}</p>
  {:else if !data}
    <div class="center" aria-busy="true"><span class="spinner"></span><span class="sr-only">{t('common.loading')}</span></div>
  {:else}
    {#if !data.scheduler_enabled}<p class="note warn" role="note"><Icon name="timer" size={16} />{t('schedule.disabled')}</p>{/if}
    {#if data.schedule?.paused}<p class="note" role="note"><Icon name="pause" size={16} />{t('schedule.pausedNote')}</p>{/if}
    <form class="stack" onsubmit={save} aria-describedby="{uid}-intro">
      <p id="{uid}-intro" class="muted">{t('schedule.intro')}</p>
      <fieldset disabled={!canEdit}>
        <legend>{t('schedule.start')}</legend>
        <div class="opts">
          <label class="check"><input type="radio" name="{uid}-mode" value="at" bind:group={form.mode} />{t('schedule.mode.at')}</label>
          <label class="check"><input type="radio" name="{uid}-mode" value="delay" bind:group={form.mode} />{t('schedule.mode.delay')}</label>
          <label class="check"><input type="radio" name="{uid}-mode" value="occurrence" bind:group={form.mode} />{t('schedule.mode.occurrence')}</label>
          <label class="check"><input type="radio" name="{uid}-mode" value="session_end" bind:group={form.mode} />{t('schedule.mode.sessionEnd')}</label>
        </div>
        <div class="grid2">
          {#if form.mode === 'at'}
            <div class="field">
              <label for="{uid}-at">{t('schedule.at')}</label>
              <input id="{uid}-at" type="datetime-local" required bind:value={form.at} aria-describedby="{uid}-tzh" />
            </div>
          {:else if form.mode === 'delay'}
            <div class="field">
              <label for="{uid}-delay">{t('schedule.delay')}</label>
              <input id="{uid}-delay" type="number" min="0" max={LIMITS.offsetSaved} step="1" required bind:value={form.delay} aria-describedby="{uid}-delayh" />
              <span id="{uid}-delayh" class="hint">{t('schedule.delayHint')}</span>
            </div>
          {:else}
            <div class="field">
              <label for="{uid}-anchor">{form.mode === 'occurrence' ? t('schedule.anchorOccurrence') : t('schedule.anchorSessionEnd')}</label>
              <select id="{uid}-anchor" required bind:value={form.presentation}>
                <option value="">{t('schedule.choose')}</option>
                {#each others as p (p.id)}<option value={p.id}>{p.title}</option>{/each}
                {#if form.presentation && !anchorLabel(form.presentation)}<option value={form.presentation}>{t('schedule.otherPresentation')}</option>{/if}
              </select>
            </div>
            <div class="field">
              <label for="{uid}-offset">{t('schedule.offset')}</label>
              <input id="{uid}-offset" type="number" min={form.mode === 'occurrence' ? -LIMITS.offsetAnchor : 0} max={LIMITS.offsetAnchor} step="1" required bind:value={form.offset} aria-describedby="{uid}-offh" />
              <span id="{uid}-offh" class="hint">{form.mode === 'occurrence' ? t('schedule.offsetOccurrenceHint') : t('schedule.offsetSessionEndHint')}</span>
            </div>
          {/if}
          <div class="field">
            <label for="{uid}-tz">{t('schedule.timezone')}</label>
            <select id="{uid}-tz" bind:value={form.timezone} aria-describedby="{uid}-tzh">
              {#each zones as z (z)}<option value={z}>{z.replaceAll('_', ' ')}</option>{/each}
            </select>
            <span id="{uid}-tzh" class="hint">{t('schedule.timezoneHint')}</span>
          </div>
        </div>
      </fieldset>

      {#if canRepeat(form)}
        <fieldset disabled={!canEdit}>
          <legend>{t('schedule.repeat')}</legend>
          <div class="grid2">
            <div class="field">
              <label for="{uid}-freq">{t('schedule.frequency')}</label>
              <select id="{uid}-freq" bind:value={form.repeat}>
                <option value="">{t('schedule.freq.none')}</option>
                <option value="daily">{t('schedule.freq.daily')}</option>
                <option value="weekly">{t('schedule.freq.weekly')}</option>
                <option value="monthly">{t('schedule.freq.monthly')}</option>
              </select>
            </div>
            {#if form.repeat}
              <div class="field">
                <label for="{uid}-int">{t('schedule.interval.' + form.repeat)}</label>
                <input id="{uid}-int" type="number" min="1" max={LIMITS.interval} step="1" required bind:value={form.interval} />
              </div>
            {/if}
          </div>
          {#if form.repeat === 'weekly'}
            <fieldset class="days">
              <legend>{t('schedule.weekdays')}</legend>
              {#each WEEKDAYS as d, i (d)}
                <label class="check"><input type="checkbox" value={d} bind:group={form.weekdays} />{days[i]}</label>
              {/each}
            </fieldset>
          {/if}
          {#if form.repeat}
            <fieldset class="opts">
              <legend>{t('schedule.ends')}</legend>
              <label class="check"><input type="radio" name="{uid}-end" value="never" bind:group={form.repeatEnd} />{t('schedule.end.never')}</label>
              <label class="check"><input type="radio" name="{uid}-end" value="count" bind:group={form.repeatEnd} />{t('schedule.end.count')}</label>
              <label class="check"><input type="radio" name="{uid}-end" value="until" bind:group={form.repeatEnd} />{t('schedule.end.until')}</label>
            </fieldset>
            {#if form.repeatEnd === 'count'}
              <div class="field"><label for="{uid}-count">{t('schedule.count')}</label><input id="{uid}-count" type="number" min="1" max={LIMITS.count} step="1" required bind:value={form.count} /></div>
            {:else if form.repeatEnd === 'until'}
              <div class="field"><label for="{uid}-until">{t('schedule.until')}</label><input id="{uid}-until" type="date" required bind:value={form.until} /></div>
            {/if}
          {/if}
        </fieldset>
      {/if}

      <fieldset disabled={!canEdit}>
        <legend>{t('schedule.window')}</legend>
        <div class="opts">
          <label class="check"><input type="radio" name="{uid}-close" value="none" bind:group={form.close} />{t('schedule.close.none')}</label>
          <label class="check"><input type="radio" name="{uid}-close" value="duration" bind:group={form.close} />{t('schedule.close.duration')}</label>
          {#if form.mode === 'at' && !form.repeat}<label class="check"><input type="radio" name="{uid}-close" value="end_at" bind:group={form.close} />{t('schedule.close.endAt')}</label>{/if}
        </div>
        {#if form.close === 'duration'}
          <div class="field"><label for="{uid}-dur">{t('schedule.duration')}</label><input id="{uid}-dur" type="number" min="1" max={LIMITS.duration} step="1" required bind:value={form.duration} /></div>
        {:else if form.close === 'end_at' && form.mode === 'at' && !form.repeat}
          <div class="field"><label for="{uid}-end">{t('schedule.endAt')}</label><input id="{uid}-end" type="datetime-local" required bind:value={form.endAt} /></div>
        {/if}
      </fieldset>

      <fieldset disabled={!canEdit}>
        <legend>{t('schedule.options')}</legend>
        <label class="check"><input type="checkbox" bind:checked={form.autoStart} /><span>{t('schedule.autoStart')}<br /><span class="muted">{t('schedule.autoStartHint')}</span></span></label>
        <div class="grid2">
          <div class="field">
            <label for="{uid}-rem">{t('schedule.reminder')}</label>
            <input id="{uid}-rem" type="number" min="0" max={LIMITS.reminder} step="1" bind:value={form.reminder} aria-describedby="{uid}-remh" />
            <span id="{uid}-remh" class="hint">{t('schedule.reminderHint')}</span>
          </div>
          <div class="field">
            <label for="{uid}-cu">{t('schedule.catchUp')}</label>
            <select id="{uid}-cu" bind:value={form.catchUp} aria-describedby="{uid}-cuh">
              <option value="">{t('schedule.catchUp.default', { policy: t('schedule.catchUp.' + data.catch_up_default) })}</option>
              <option value="skip">{t('schedule.catchUp.skip')}</option>
              <option value="late">{t('schedule.catchUp.late')}</option>
            </select>
            <span id="{uid}-cuh" class="hint">{t('schedule.catchUpHint')}</span>
          </div>
          <div class="field">
            <label for="{uid}-label">{t('schedule.label')}</label>
            <input id="{uid}-label" maxlength={LIMITS.label} bind:value={form.label} aria-describedby="{uid}-labelh" />
            <span id="{uid}-labelh" class="hint">{t('schedule.labelHint')}</span>
          </div>
        </div>
      </fieldset>

      {#if saveErr}<p class="error-text" role="alert">{saveErr}</p>{/if}
      {#if canEdit}
        <div class="row end">
          {#if data.schedule}
            <button class="btn danger" type="button" disabled={busy} onclick={remove}><Icon name="trash" size={16} />{t('schedule.remove')}</button>
            {#if data.schedule.paused}
              <button class="btn" type="button" disabled={busy} onclick={() => act('/resume', 'POST', t('schedule.resumed'))}><Icon name="play" size={16} />{t('schedule.resume')}</button>
            {:else}
              <button class="btn" type="button" disabled={busy} onclick={() => act('/pause', 'POST', t('schedule.paused'))}><Icon name="pause" size={16} />{t('schedule.pause')}</button>
            {/if}
          {/if}
          <button class="btn primary" type="submit" disabled={busy} aria-busy={busy}><Icon name="timer" size={16} />{t('schedule.save')}</button>
        </div>
      {/if}
    </form>

    {#if data.schedule}
      <section class="occ" aria-labelledby="{uid}-occ">
        <div class="row between">
          <h3 id="{uid}-occ">{t('schedule.occurrences')}</h3>
          <a class="btn sm ghost" href={icsURL(id)} download><Icon name="download" size={16} />{t('schedule.icsSeries')}</a>
        </div>
        {#if !occurrences.length}
          <p class="muted">{t('schedule.noOccurrences')}</p>
        {:else}
          <table>
            <caption class="sr-only">{t('schedule.occurrences')}</caption>
            <thead><tr><th scope="col">{t('schedule.when')}</th><th scope="col">{t('schedule.status')}</th><th scope="col"><span class="sr-only">{t('schedule.actions')}</span></th></tr></thead>
            <tbody>
              {#each occurrences as o (o.key)}
                <tr>
                  <td>{when(o)}{#if o.ends_at}<span class="muted"> – {formatIn(o.ends_at, lang(), form.timezone)}</span>{/if}</td>
                  <td><span class="pill st-{o.status}">{t('schedule.st.' + o.status)}</span></td>
                  <td class="acts">
                    {#if canEdit && canSkip(o)}<button class="btn sm" disabled={busy} onclick={() => act(`/occurrences/${o.key}/skip`, 'POST', t('schedule.skipped'))}>{t('schedule.skip')}<span class="sr-only">: {when(o)}</span></button>{/if}
                    {#if canEdit && canRestore(o, now())}<button class="btn sm" disabled={busy} onclick={() => act(`/occurrences/${o.key}/restore`, 'POST', t('schedule.restored'))}>{t('schedule.restore')}<span class="sr-only">: {when(o)}</span></button>{/if}
                    {#if o.status !== 'skipped' && o.status !== 'missed'}<a class="btn sm ghost" href={icsURL(id, o.key)} download><Icon name="download" size={14} />ICS<span class="sr-only">: {when(o)}</span></a>{/if}
                    {#if o.session_id}<a class="btn sm ghost" href={analyticsURL(id, o.session_id)}><Icon name="bars" size={14} />{t('schedule.analyse')}<span class="sr-only">: {when(o)}</span></a>{/if}
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
        {/if}
      </section>

      {#if canEdit}
        <section class="recips" aria-labelledby="{uid}-rc">
          <h3 id="{uid}-rc">{t('schedule.recipients')}</h3>
          <p class="muted">{t('schedule.recipientsIntro')}</p>
          {#if recips && !recips.mail}<p class="note warn" role="note"><Icon name="mail" size={16} />{t('schedule.noMail')}</p>{/if}
          <form class="stack" onsubmit={addRecipients}>
            <div class="field">
              <label for="{uid}-em">{t('schedule.addRecipients')}</label>
              <textarea id="{uid}-em" rows="2" bind:value={emails} aria-describedby="{uid}-emh" aria-invalid={recipErr ? 'true' : undefined}></textarea>
              <span id="{uid}-emh" class="hint">{t('schedule.addRecipientsHint', { max: LIMITS.recipientsPerRequest })}</span>
            </div>
            {#if recipErr}<p class="error-text" role="alert">{recipErr}</p>{/if}
            <div class="row end"><button class="btn" type="submit"><Icon name="mail" size={16} />{t('schedule.add')}</button></div>
          </form>
          {#if recips?.recipients.length}
            <ul class="rlist">
              {#each recips.recipients as r (r.id)}
                <li><span>{r.email}</span>{#if r.invited_at}<span class="muted small"> · {t('schedule.invited')}</span>{/if}
                  <button class="btn sm ghost icon" aria-label={t('schedule.removeRecipient', { email: r.email })} onclick={() => removeRecipient(r)}><Icon name="x" size={16} /></button></li>
              {/each}
            </ul>
            <p class="muted small">{t('schedule.recipientCount', { count: recips.recipients.length, max: recips.max })}</p>
          {/if}
        </section>
      {/if}
    {/if}
  {/if}
</Modal>

<style>
  fieldset { border: 0; padding: 0; margin: 0; display: grid; gap: 0.5rem; }
  fieldset:disabled { opacity: 0.85; }
  legend { font-weight: 650; font-size: 0.98rem; margin-bottom: 0.3rem; }
  .opts, .days { display: flex; gap: 0.4rem 1rem; flex-wrap: wrap; }
  .grid2 { display: grid; grid-template-columns: repeat(auto-fit, minmax(14rem, 1fr)); gap: 0.6rem 1rem; }
  .field { display: grid; gap: 0.2rem; }
  .hint { color: var(--muted); font-size: 0.88rem; }
  .note { display: flex; gap: 0.4rem; align-items: center; font-size: 0.92rem; font-weight: 650; margin: 0 0 0.6rem; }
  .row.end { display: flex; justify-content: flex-end; gap: 0.6rem; flex-wrap: wrap; }
  .row.between { display: flex; justify-content: space-between; align-items: center; gap: 0.6rem; }
  input[type='number'] { max-width: 10rem; }
  h3 { margin: 1.2rem 0 0.4rem; font-size: 1.05rem; }
  table { width: 100%; border-collapse: collapse; font-size: 0.94rem; }
  th, td { text-align: start; padding: 0.35rem 0.4rem; border-bottom: 1px solid var(--border); vertical-align: middle; }
  td.acts { display: flex; gap: 0.3rem; flex-wrap: wrap; justify-content: flex-end; }
  .rlist { list-style: none; padding: 0; margin: 0.4rem 0; display: grid; gap: 0.2rem; }
  .rlist li { display: flex; align-items: center; gap: 0.3rem; }
  .rlist li > span:first-child { overflow-wrap: anywhere; }
  .small { font-size: 0.88rem; }
  textarea { width: 100%; }
</style>
