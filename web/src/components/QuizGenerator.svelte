<script lang="ts">
  // The quiz generator wizard: choose a source (the question bank and
  // catalogue, your own text, or the AI when it is on and the
  // presentation has not opted out), set it up, preview and edit the
  // questions (swap single bank questions), then choose the common
  // options and create a presentation (dashboard) or insert the slides
  // after the current slide (editor). The server validates everything
  // again when the quiz is built (see internal/server/quizgen.go).
  import { tick } from 'svelte';
  import Modal from './Modal.svelte';
  import Icon from './Icon.svelte';
  import { api } from '../lib/api';
  import { languageNames, supported } from '../lib/i18n';
  import { aiStatus } from '../lib/ai';
  import {
    aiBlocked,
    aiKinds,
    aiReasonKey,
    aiRequest,
    bankKinds,
    bankRequest,
    buildQuestions,
    cleanOptions,
    defaultKinds,
    defaultOptions,
    example,
    excludeList,
    issueText,
    kindOf,
    move,
    parseAccepted,
    parseQuizText,
    questionProblems,
    slideCount,
    toggleCorrect,
    MAX_AI_TOPIC,
    MAX_QUESTIONS,
    MAX_TOPICS,
    type GenQuestion,
    type InsertResult,
    type Issue,
    type Preview,
    type Source,
    type TextFormat,
    type Topic,
  } from '../lib/quizgen';
  import { parseTags } from '../lib/catalogue';
  import type { Presentation } from '../lib/types';
  import { errorText } from '../state/app.svelte';
  import { t, lang } from '../state/i18n.svelte';

  let {
    open = $bindable(false),
    presentationId = '',
    language = '',
    deckTitle = '',
    aiOptOut = false,
    oncreated,
    oninsert,
  }: {
    open?: boolean;
    /** Set in the editor: the quiz is inserted into this presentation. */
    presentationId?: string;
    language?: string;
    deckTitle?: string;
    /** The presentation's ai_opt_out: the AI source is then not offered. */
    aiOptOut?: boolean;
    oncreated?: (p: Presentation) => void;
    oninsert?: (r: InsertResult) => void;
  } = $props();

  const steps = ['source', 'questions', 'preview', 'finish'] as const;
  let step = $state(0);
  let heading = $state<HTMLElement | undefined>();
  let source = $state<Source>('bank');
  let quizLang = $state('en');
  let busy = $state(false);
  let error = $state('');
  let note = $state('');

  // The bank and catalogue.
  let topics = $state<Topic[]>([]);
  let topicsFor = $state('');
  let topicsError = $state('');
  let chosen = $state<string[]>([]);
  let tagText = $state('');
  let minD = $state(1);
  let maxD = $state(5);
  let count = $state(10);
  let kinds = $state<string[]>([...defaultKinds]);
  let shuffle = $state(false);
  // Your own text.
  let format = $state<TextFormat>('text');
  let text = $state('');
  // The AI.
  let aiEnabled = $state(false);
  let aiTopic = $state('');
  let aiText = $state('');
  let aiCount = $state(10);
  let aiLevel = $state(0);
  let aiChosen = $state<string[]>([...aiKinds]);
  let dropped = $state(0);
  // The preview.
  let questions = $state<GenQuestion[]>([]);
  let issues = $state<Issue[]>([]);
  let available = $state(0);
  // The common options.
  let quizTitle = $state('');
  let opts = $state(defaultOptions());
  let teamsOn = $state(false);
  let teamCount = $state(2);

  const editor = $derived(!!presentationId);
  const base = $derived(editor ? `/api/v1/presentations/${encodeURIComponent(presentationId)}/quizgen` : '/api/v1/quizgen');
  const live = $derived(source === 'text' && format === 'text' && text.trim() ? parseQuizText(text) : null);
  const tags = $derived(parseTags(tagText));
  const problems = $derived(questions.map((q) => questionProblems(q.slide)));
  const ready = $derived(questions.length > 0 && problems.every((p) => p.length === 0));
  const tooManyTopics = $derived(chosen.length > MAX_TOPICS);
  const aiWhy = $derived(aiBlocked(aiEnabled, aiOptOut));
  const sourceKey = $derived('quizgen.source.' + source);
  const cannotGenerate = $derived(
    busy ||
      (source === 'bank' && (tooManyTopics || !kinds.length)) ||
      (source === 'text' && !text.trim()) ||
      (source === 'ai' && (!!aiWhy || !aiChosen.length || (!aiTopic.trim() && !aiText.trim()))),
  );

  $effect(() => {
    if (!open) return;
    step = 0;
    source = 'bank';
    quizLang = language || lang();
    error = note = '';
    questions = [];
    issues = [];
    chosen = [];
    text = '';
    quizTitle = '';
    opts = defaultOptions();
    teamsOn = false;
    aiTopic = aiText = '';
    aiChosen = [...aiKinds];
    dropped = 0;
    aiStatus(api).then((st) => (aiEnabled = st.enabled));
  });

  // Topics of the bank in the quiz language.
  $effect(() => {
    if (!open || source !== 'bank' || step !== 1 || topicsFor === quizLang) return;
    const l = quizLang;
    topicsFor = l;
    topicsError = '';
    api
      .get<{ topics: Topic[] }>('/api/v1/quizgen/topics?language=' + encodeURIComponent(l))
      .then((r) => {
        if (topicsFor === l) {
          topics = r.topics ?? [];
          chosen = chosen.filter((c) => topics.some((x) => x.name === c));
        }
      })
      .catch((e) => (topicsError = errorText(e, t('common.error'))));
  });

  async function go(n: number) {
    step = n;
    error = '';
    await tick();
    heading?.focus();
  }

  function request(extra: { count?: number; topics?: string[]; exclude?: string[] } = {}) {
    if (source === 'bank') {
      return bankRequest({
        topics: extra.topics ?? chosen,
        tags,
        language: quizLang,
        min_difficulty: minD,
        max_difficulty: maxD,
        count: extra.count ?? count,
        kinds,
        shuffle,
        exclude: extra.exclude,
      });
    }
    if (source === 'ai') {
      return aiRequest({ topic: aiTopic, text: aiText, language: quizLang, count: aiCount, kinds: aiChosen, difficulty: aiLevel });
    }
    return { source: format, language: quizLang, text };
  }

  async function generate() {
    if (busy) return;
    busy = true;
    error = note = '';
    try {
      const r = await api.post<Preview>(base + '/questions', request());
      questions = r.questions ?? [];
      issues = r.issues ?? [];
      available = r.available ?? 0;
      dropped = r.dropped ?? 0;
      if (questions.length) {
        if (source === 'bank' && questions.length < count) note = t('quizgen.fewer', { count: questions.length });
        if (source === 'ai' && dropped) note = t('quizgen.ai.dropped', { count: dropped });
        await go(2);
      } else if (source === 'ai') error = t(aiReasonKey(r.ai));
      else if (!issues.length) error = t(source === 'bank' ? 'quizgen.noMatch' : 'quizgen.noQuestions');
    } catch (e) {
      error = errorText(e, t('common.error'));
    } finally {
      busy = false;
    }
  }

  // Swaps one bank question for another of the same topic.
  async function swap(i: number) {
    const q = questions[i];
    if (busy || !q) return;
    busy = true;
    note = '';
    try {
      const topic = q.origin.topic ? [q.origin.topic] : chosen;
      const r = await api.post<Preview>(base + '/questions', request({ count: 1, topics: topic, exclude: excludeList(questions) }));
      const next = r.questions?.[0];
      if (next) {
        questions[i] = next;
        note = t('quizgen.swapped', { n: i + 1 });
      } else note = t('quizgen.noOther');
    } catch (e) {
      note = errorText(e, t('common.error'));
    } finally {
      busy = false;
    }
  }

  function remove(i: number) {
    questions = questions.filter((_, k) => k !== i);
    note = t('quizgen.removed', { n: i + 1 });
  }
  function reorder(i: number, d: number) {
    questions = move(questions, i, d);
    note = t('quizgen.moved', { n: i + 1 + d });
  }

  async function finish() {
    if (busy || !ready) return;
    busy = true;
    error = '';
    const body = {
      title: quizTitle.trim(),
      language: quizLang,
      questions: buildQuestions(questions),
      options: cleanOptions({ ...opts, teams: teamsOn ? teamCount : 0 }),
    };
    try {
      if (editor) {
        const r = await api.post<InsertResult>(base, body);
        open = false;
        oninsert?.(r);
      } else {
        const p = await api.post<Presentation>(base, body);
        open = false;
        oncreated?.(p);
      }
    } catch (e) {
      error = errorText(e, t('common.error'));
    } finally {
      busy = false;
    }
  }

  const kindLabel = (k: string) => t('quizKind.' + k);
  const originText = (q: GenQuestion) => {
    const o = q.origin;
    const parts: string[] = [];
    if (o.kind === 'catalogue') parts.push(t('quizgen.fromCatalogue'));
    if (o.kind === 'bank') parts.push(t('quizgen.fromBank'));
    if (o.kind === 'text' && o.line) parts.push(t('quizgen.fromLine', { line: o.line }));
    if (o.topic) parts.push(o.topic);
    if (o.difficulty) parts.push(t('catalogue.difficultyN', { n: o.difficulty }));
    return parts.join(' · ');
  };
  const total = $derived(slideCount(questions.length, { ...opts, teams: 0 }));
</script>

<Modal bind:open title={t('quizgen.title')} wide id="quizgen-title">
  <div class="qg" data-quizgen-step={steps[step]}>
    <ol class="steps" aria-label={t('quizgen.stepsLabel')}>
      {#each steps as s, i (s)}
        <li class:done={i < step} class:on={i === step} aria-current={i === step ? 'step' : undefined}>
          <span class="n" aria-hidden="true">{#if i < step}<Icon name="check" size={14} />{:else}{i + 1}{/if}</span>
          <span>{t('quizgen.step.' + s)}</span>
        </li>
      {/each}
    </ol>

    {#if step === 0}
      <h3 tabindex="-1" bind:this={heading}>{t('quizgen.step.source')}</h3>
      <fieldset class="sources">
        <legend class="sr-only">{t('quizgen.sourceLegend')}</legend>
        <label class="src" class:on={source === 'bank'}>
          <input type="radio" name="quizgen-source" value="bank" bind:group={source} />
          <span class="ico"><Icon name="folder" size={22} /></span>
          <span><strong>{t('quizgen.source.bank')}</strong><small>{t('quizgen.source.bankHint')}</small></span>
        </label>
        <label class="src" class:on={source === 'text'}>
          <input type="radio" name="quizgen-source" value="text" bind:group={source} />
          <span class="ico"><Icon name="text" size={22} /></span>
          <span><strong>{t('quizgen.source.text')}</strong><small>{t('quizgen.source.textHint')}</small></span>
        </label>
        <label class="src" class:on={source === 'ai'} class:off={!!aiWhy}>
          <input type="radio" name="quizgen-source" value="ai" bind:group={source} disabled={!!aiWhy} aria-describedby={aiWhy ? 'qg-ai-why' : undefined} />
          <span class="ico"><Icon name="sparkles" size={22} /></span>
          <span><strong>{t('quizgen.source.ai')}</strong><small>{t('quizgen.source.aiHint')}</small>
            {#if aiWhy}<small class="why" id="qg-ai-why"><Icon name="lock" size={14} />{t(aiWhy)}</small>{/if}</span>
        </label>
      </fieldset>
      {#if !editor}
        <label class="field lang"><span>{t('dash.language')}</span>
          <select bind:value={quizLang}>{#each supported as l (l)}<option value={l}>{languageNames[l]}</option>{/each}</select>
        </label>
      {:else}
        <p class="muted small">{t('quizgen.editorLanguage', { language: languageNames[quizLang as 'en'] ?? quizLang })}</p>
      {/if}
    {:else if step === 1}
      <h3 tabindex="-1" bind:this={heading}>{t(sourceKey)}</h3>
      {#if source === 'bank'}
        <fieldset class="group">
          <legend>{t('quizgen.topics')}</legend>
          <p class="muted small" id="qg-topics-hint">{t('quizgen.topicsHint', { max: MAX_TOPICS })}</p>
          {#if topicsError}<p class="error-text" role="alert">{topicsError}</p>{/if}
          {#if topicsFor === quizLang && !topics.length && !topicsError}<p class="muted">{t('quizgen.noTopics')}</p>{/if}
          <div class="topics">
            {#each topics as tp (tp.name)}
              <label class="check"><input type="checkbox" value={tp.name} bind:group={chosen} aria-describedby="qg-topics-hint" />{tp.name} <span class="muted small">({tp.count})</span></label>
            {/each}
          </div>
          {#if tooManyTopics}<p class="error-text" role="alert">{t('quizgen.tooManyTopics', { max: MAX_TOPICS })}</p>{/if}
        </fieldset>
        <div class="row">
          <label class="field"><span>{t('quizgen.count')}</span><input type="number" min="1" max={MAX_QUESTIONS} bind:value={count} /></label>
          <label class="field"><span>{t('quizgen.minDifficulty')}</span>
            <select bind:value={minD}>{#each [1, 2, 3, 4, 5] as d (d)}<option value={d}>{t('quizgen.level.' + d)}</option>{/each}</select>
          </label>
          <label class="field"><span>{t('quizgen.maxDifficulty')}</span>
            <select bind:value={maxD}>{#each [1, 2, 3, 4, 5] as d (d)}<option value={d}>{t('quizgen.level.' + d)}</option>{/each}</select>
          </label>
        </div>
        <p class="muted small">{t('quizgen.difficultyHint')}</p>
        <label class="field"><span>{t('catalogue.tags')} <span class="muted">({t('common.optional')})</span></span><input bind:value={tagText} placeholder={t('quizgen.tagsPlaceholder')} /></label>
        <fieldset class="group">
          <legend>{t('quizgen.kinds')}</legend>
          <div class="kinds">
            {#each bankKinds as k (k)}
              <label class="check"><input type="checkbox" value={k} bind:group={kinds} />{kindLabel(k)}</label>
            {/each}
          </div>
        </fieldset>
        <label class="check"><input type="checkbox" bind:checked={shuffle} />{t('quizgen.shuffle')}</label>
      {:else if source === 'ai'}
        <p class="muted small" id="qg-ai-privacy">{t('quizgen.ai.privacy')}</p>
        <label class="field"><span>{t('quizgen.ai.topic')}</span>
          <input bind:value={aiTopic} maxlength={MAX_AI_TOPIC} placeholder={t('quizgen.ai.topicPlaceholder')} aria-describedby="qg-ai-privacy" />
        </label>
        <label class="field"><span>{t('quizgen.ai.text')} <span class="muted">({t('common.optional')})</span></span>
          <textarea rows="6" bind:value={aiText} aria-describedby="qg-ai-text-hint qg-ai-privacy"></textarea>
        </label>
        <p class="muted small" id="qg-ai-text-hint">{t('quizgen.ai.textHint')}</p>
        <div class="row">
          <label class="field"><span>{t('quizgen.count')}</span><input type="number" min="1" max={MAX_QUESTIONS} bind:value={aiCount} /></label>
          <label class="field"><span>{t('quizgen.ai.level')}</span>
            <select bind:value={aiLevel}>
              <option value={0}>{t('quizgen.ai.mixed')}</option>
              {#each [1, 2, 3, 4, 5] as d (d)}<option value={d}>{t('quizgen.level.' + d)}</option>{/each}
            </select>
          </label>
        </div>
        <fieldset class="group">
          <legend>{t('quizgen.kinds')}</legend>
          <div class="kinds">
            {#each aiKinds as k (k)}
              <label class="check"><input type="checkbox" value={k} bind:group={aiChosen} />{kindLabel(k)}</label>
            {/each}
          </div>
        </fieldset>
      {:else}
        <fieldset class="group">
          <legend>{t('quizgen.format')}</legend>
          <label class="check"><input type="radio" name="quizgen-format" value="text" bind:group={format} />{t('quizgen.formatText')}</label>
          <label class="check"><input type="radio" name="quizgen-format" value="csv" bind:group={format} />{t('quizgen.formatCsv')}</label>
        </fieldset>
        <div class="howto">
          <h4 id="qg-example-h">{t('quizgen.exampleTitle')}</h4>
          {#if format === 'text'}
            <ul class="small">
              <li>{t('quizgen.help.question')}</li>
              <li>{t('quizgen.help.options')}</li>
              <li>{t('quizgen.help.typed')}</li>
              <li>{t('quizgen.help.order')}</li>
              <li>{t('quizgen.help.explain')}</li>
              <li>{t('quizgen.help.pipe')}</li>
            </ul>
          {:else}
            <p class="small">{t('quizgen.help.csv')}</p>
          {/if}
          <!-- svelte-ignore a11y_no_noninteractive_tabindex (the scrollable example must be reachable by keyboard) -->
          <div class="example" role="region" aria-labelledby="qg-example-h" tabindex="0"><pre>{example(format, t)}</pre></div>
          <button class="btn sm" type="button" onclick={() => (text = example(format, t))}><Icon name="copy" size={16} />{t('quizgen.useExample')}</button>
        </div>
        <label class="field"><span>{t(format === 'csv' ? 'quizgen.pasteCsv' : 'quizgen.pasteText')}</span>
          <textarea class="mono" rows="10" spellcheck="false" bind:value={text} aria-describedby="qg-live" aria-invalid={!!live?.issues.length}></textarea>
        </label>
        <div id="qg-live" aria-live="polite">
          {#if live}
            <p class="small">{t('quizgen.parsed', { count: live.questions.length })}{#if live.issues.length} · <span class="error-text">{t('quizgen.problems', { count: live.issues.length })}</span>{/if}</p>
            {#if live.issues.length}
              <ul class="issues">{#each live.issues.slice(0, 20) as i, n (n)}<li>{issueText(i, t)}</li>{/each}</ul>
            {/if}
          {/if}
        </div>
      {/if}
      {#if issues.length && !questions.length}
        <div class="issues-box" role="alert">
          <p><strong>{t('quizgen.problems', { count: issues.length })}</strong></p>
          <ul class="issues">{#each issues.slice(0, 50) as i, n (n)}<li>{issueText(i, t)}</li>{/each}</ul>
        </div>
      {/if}
    {:else if step === 2}
      <h3 tabindex="-1" bind:this={heading}>{t('quizgen.previewTitle', { count: questions.length })}</h3>
      {#if source === 'bank'}<p class="muted small">{t('quizgen.available', { count: available })}</p>{/if}
      {#if source === 'ai'}<p class="ai-review"><Icon name="flag" size={16} />{t('quizgen.ai.review')}</p>{/if}
      {#if issues.length}
        <details class="issues-box">
          <summary class="error-text">{t('quizgen.skipped', { count: issues.length })}</summary>
          <ul class="issues">{#each issues.slice(0, 50) as i, n (n)}<li>{issueText(i, t)}</li>{/each}</ul>
        </details>
      {/if}
      <ol class="preview">
        {#each questions as q, i (q.key + ':' + i)}
          {@const k = kindOf(q.slide)}
          {@const bad = problems[i] ?? []}
          <li class="q" class:bad={bad.length > 0}>
            <div class="qhead">
              <span class="pill">{kindLabel(k)}</span>
              {#if q.origin.kind === 'ai'}<span class="pill ai"><Icon name="sparkles" size={14} />{t('quizgen.aiGenerated')}</span>{/if}
              <span class="muted small">{originText(q)}</span>
              <span class="spacer"></span>
              {#if source === 'bank'}<button class="btn sm ghost" type="button" disabled={busy} onclick={() => swap(i)}><Icon name="dice" size={16} />{t('quizgen.swap')}<span class="sr-only"> {t('quizgen.questionN', { n: i + 1 })}</span></button>{/if}
              <button class="btn sm ghost icon" type="button" aria-label="{t('editor.moveUp')}: {t('quizgen.questionN', { n: i + 1 })}" disabled={i === 0} onclick={() => reorder(i, -1)}><Icon name="chevron-up" size={16} /></button>
              <button class="btn sm ghost icon" type="button" aria-label="{t('editor.moveDown')}: {t('quizgen.questionN', { n: i + 1 })}" disabled={i === questions.length - 1} onclick={() => reorder(i, 1)}><Icon name="chevron-down" size={16} /></button>
              <button class="btn sm ghost icon" type="button" aria-label="{t('editor.remove')}: {t('quizgen.questionN', { n: i + 1 })}" onclick={() => remove(i)}><Icon name="trash" size={16} /></button>
            </div>
            <label class="field"><span>{t('quizgen.questionN', { n: i + 1 })}</span>
              <input bind:value={q.slide.title} maxlength="300" aria-invalid={bad.includes('quizgen.problem.title')} aria-describedby={bad.length ? `qg-bad-${i}` : undefined} />
            </label>
            {#if k === 'choice' || k === 'order'}
              <ul class="opts">
                {#each q.slide.options ?? [] as o, j (o.id)}
                  <li>
                    <input aria-label={t('quizgen.optionN', { n: j + 1, q: i + 1 })} bind:value={o.label} maxlength="200" />
                    {#if k === 'choice'}
                      <label class="check"><input type="checkbox" checked={(q.slide.correct ?? []).includes(o.id)} onchange={(e) => (q.slide = toggleCorrect(q.slide, o.id, e.currentTarget.checked))} />{t('quizgen.correct')}<span class="sr-only">: {t('quizgen.optionN', { n: j + 1, q: i + 1 })}</span></label>
                    {/if}
                  </li>
                {/each}
              </ul>
              {#if k === 'order'}<p class="muted small">{t('quizgen.orderHint')}</p>{/if}
            {:else if k === 'true_false'}
              <fieldset class="tf">
                <legend class="sr-only">{t('quizgen.correctAnswerN', { n: i + 1 })}</legend>
                <label class="check"><input type="radio" name="qg-tf-{i}" checked={q.slide.correct?.[0] === 'true'} onchange={() => (q.slide.correct = ['true'])} />{t('quizgen.true')}</label>
                <label class="check"><input type="radio" name="qg-tf-{i}" checked={q.slide.correct?.[0] === 'false'} onchange={() => (q.slide.correct = ['false'])} />{t('quizgen.false')}</label>
              </fieldset>
            {:else if k === 'type_answer'}
              <label class="field"><span>{t('quizgen.accepted')}</span>
                <textarea rows="2" value={(q.slide.accepted ?? []).join('\n')} oninput={(e) => (q.slide.accepted = parseAccepted(e.currentTarget.value))} aria-invalid={bad.includes('quizgen.problem.accepted')}></textarea>
              </label>
            {:else}
              <p class="muted small">{t('quizgen.editLater')}</p>
            {/if}
            {#if bad.length}<ul class="error-text small" id="qg-bad-{i}">{#each bad as b (b)}<li>{t(b)}</li>{/each}</ul>{/if}
          </li>
        {/each}
      </ol>
      {#if !questions.length}<p class="muted">{t('quizgen.allRemoved')}</p>{/if}
    {:else}
      <h3 tabindex="-1" bind:this={heading}>{t('quizgen.step.finish')}</h3>
      <label class="field"><span>{t(editor ? 'quizgen.startTitle' : 'quizgen.quizTitle')}</span><input bind:value={quizTitle} maxlength="200" placeholder={editor ? deckTitle : t('quizgen.defaultTitle')} /></label>
      <div class="row">
        <label class="field"><span>{t('quizgen.timeLimit')}</span><input type="number" min="5" max="300" bind:value={opts.time_limit} aria-describedby="qg-time-hint" /></label>
        <label class="field"><span>{t('quizgen.points')}</span><input type="number" min="10" max="10000" step="10" bind:value={opts.points} aria-describedby="qg-points-hint" /></label>
        <label class="field"><span>{t('quizgen.leaderboardEvery')}</span><input type="number" min="0" max={MAX_QUESTIONS} bind:value={opts.leaderboard_every} aria-describedby="qg-lb-hint" /></label>
      </div>
      <p class="muted small" id="qg-time-hint">{t('quizgen.timeHint')}</p>
      <p class="muted small" id="qg-points-hint">{t('quizgen.pointsHint')}</p>
      <p class="muted small" id="qg-lb-hint">{t('quizgen.leaderboardHint')}</p>
      <label class="check"><input type="checkbox" bind:checked={opts.title_slide} />{t('quizgen.titleSlide')}</label>
      <label class="check"><input type="checkbox" bind:checked={opts.podium} />{t('quizgen.podium')}</label>
      <label class="check"><input type="checkbox" bind:checked={teamsOn} />{t('teams.enable')}</label>
      {#if teamsOn}
        <label class="field narrow"><span>{t('teams.count')}</span><input type="number" min="2" max="12" bind:value={teamCount} /></label>
      {/if}
      <p class="summary" aria-live="polite">{t('quizgen.summary', { questions: questions.length, slides: total })}</p>
    {/if}

    {#if error}<p class="error-text" role="alert">{error}</p>{/if}
    <p class="note" aria-live="polite">{note}</p>
  </div>

  {#snippet footer()}
    <button class="btn" type="button" onclick={() => (open = false)}>{t('common.cancel')}</button>
    {#if step > 0}<button class="btn" type="button" disabled={busy} onclick={() => go(step - 1)}><Icon name="chevron-left" size={16} />{t('common.back')}</button>{/if}
    {#if step === 0}
      <button class="btn primary" type="button" onclick={() => go(1)}>{t('common.continue')}</button>
    {:else if step === 1}
      <button class="btn primary" type="button" disabled={cannotGenerate} onclick={generate}><Icon name="wand" size={16} />{t('quizgen.generate')}</button>
    {:else if step === 2}
      {#if source !== 'text'}<button class="btn" type="button" disabled={busy} onclick={generate}><Icon name="reset" size={16} />{t('quizgen.again')}</button>{/if}
      <button class="btn primary" type="button" disabled={!ready} onclick={() => go(3)}>{t('common.continue')}</button>
    {:else}
      <button class="btn primary" type="button" disabled={busy || !ready} onclick={finish}><Icon name={editor ? 'plus' : 'check'} size={16} />{t(editor ? 'quizgen.insert' : 'quizgen.create')}</button>
    {/if}
  {/snippet}
</Modal>

<style>
  .qg { display: grid; gap: 0.8rem; }
  .steps { display: flex; flex-wrap: wrap; gap: 0.4rem 1rem; list-style: none; margin: 0; padding: 0 0 0.6rem; border-bottom: 1px solid var(--border); }
  .steps li { display: flex; align-items: center; gap: 0.4rem; color: var(--muted); }
  .steps li.on { color: var(--text); font-weight: 600; }
  .steps .n { display: inline-grid; place-items: center; min-width: 1.6rem; height: 1.6rem; border-radius: 999px; border: 2px solid currentColor; font-size: 0.85rem; }
  .steps li.on .n { background: var(--primary); border-color: var(--primary); color: var(--on-primary); }
  h3 { margin: 0; font-size: 1.1rem; }
  h3:focus { outline: none; }
  h3:focus-visible { outline: 2px solid var(--focus, var(--primary)); outline-offset: 2px; }
  h4 { margin: 0 0 0.3rem; font-size: 1rem; }
  .sources { display: grid; gap: 0.6rem; border: 0; padding: 0; margin: 0; grid-template-columns: repeat(auto-fit, minmax(220px, 1fr)); }
  .src { display: flex; gap: 0.7rem; align-items: flex-start; padding: 0.8rem; border: 2px solid var(--border); border-radius: var(--radius); cursor: pointer; }
  .src.on { border-color: var(--primary); }
  .src.off { cursor: not-allowed; border-style: dashed; }
  .src .why { display: flex; gap: 0.3rem; align-items: center; margin-top: 0.3rem; color: var(--text); }
  .ai-review { display: flex; gap: 0.4rem; align-items: flex-start; margin: 0; padding: 0.5rem 0.7rem; border-left: 4px solid var(--primary); background: var(--surface-2); }
  .src:focus-within { outline: 2px solid var(--focus, var(--primary)); outline-offset: 2px; }
  .src small { display: block; color: var(--muted); }
  .src input { margin-top: 0.3rem; }
  .ico { color: var(--primary); }
  .group { border: 1px solid var(--border); border-radius: var(--radius); padding: 0.6rem 0.8rem; margin: 0; }
  .topics, .kinds { display: flex; flex-wrap: wrap; gap: 0.2rem 1.2rem; max-height: 14rem; overflow: auto; }
  .row { display: flex; flex-wrap: wrap; gap: 0.8rem; }
  .row .field { flex: 1 1 9rem; }
  .narrow { max-width: 12rem; }
  .howto { border: 1px solid var(--border); border-radius: var(--radius); padding: 0.6rem 0.8rem; }
  .howto ul { margin: 0 0 0.5rem; padding-left: 1.2rem; }
  .example { margin: 0 0 0.5rem; padding: 0.6rem; background: var(--surface-2); border-radius: var(--radius-sm); max-height: 12rem; overflow: auto; }
  .example pre { margin: 0; white-space: pre-wrap; font-size: 0.9rem; }
  .issues { margin: 0.2rem 0 0; padding-left: 1.2rem; }
  .issues-box { border-left: 4px solid var(--danger); padding: 0.4rem 0.8rem; }
  .preview { list-style: none; margin: 0; padding: 0; display: grid; gap: 0.7rem; }
  .q { border: 1px solid var(--border); border-radius: var(--radius); padding: 0.6rem 0.8rem; display: grid; gap: 0.4rem; }
  .q.bad { border-color: var(--danger); }
  .qhead { display: flex; flex-wrap: wrap; align-items: center; gap: 0.4rem; }
  .spacer { flex: 1; }
  .pill.ai { outline: 1px solid var(--primary); }
  .opts { list-style: none; margin: 0; padding: 0; display: grid; gap: 0.3rem; }
  .opts li { display: flex; flex-wrap: wrap; gap: 0.5rem; align-items: center; }
  .opts li > input { flex: 1 1 12rem; min-height: 2rem; }
  .tf { border: 0; padding: 0; margin: 0; display: flex; gap: 1.2rem; }
  .summary { margin: 0.4rem 0 0; font-weight: 600; }
  .note { margin: 0; min-height: 1.2em; }
</style>
