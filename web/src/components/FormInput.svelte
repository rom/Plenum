<script lang="ts">
  import type { Answer, FieldValue, FormField, Slide } from '../lib/types';
  import { formAnswer, formProblems } from '../lib/interactive';
  import { parseNumber } from '../lib/slides';
  import { audienceT } from '../state/audience.svelte';
  import Icon from './Icon.svelte';
  const ta = audienceT();

  let { slide, previous, busy = false, disabled = false, onsubmit }: { slide: Slide; previous?: Answer; busy?: boolean; disabled?: boolean; onsubmit: (a: Answer) => void } = $props();

  const fields = $derived(slide.fields ?? []);
  // Checkboxes start unticked (an explicit "no"); everything else starts
  // from the earlier submission so people can edit it.
  function initial(): Record<string, FieldValue> {
    const v: Record<string, FieldValue> = {};
    for (const f of slide.fields ?? []) if (f.kind === 'checkbox') v[f.id] = false;
    return { ...v, ...(previous?.fields ?? {}) };
  }
  let values = $state<Record<string, FieldValue>>(initial());
  let tried = $state(false);
  const problems = $derived(formProblems(fields, values));
  const show = (id: string) => tried && problems.includes(id);

  function set(id: string, v: FieldValue) {
    values = { ...values, [id]: v };
  }
  function toggle(id: string, opt: string) {
    const cur = Array.isArray(values[id]) ? (values[id] as string[]) : [];
    set(id, cur.includes(opt) ? cur.filter((x) => x !== opt) : [...cur, opt]);
  }
  function errorText(f: FormField): string {
    if (f.kind === 'email' && values[f.id]) return ta('part.formEmail');
    if (f.kind === 'number' && typeof values[f.id] === 'number') return ta('part.formRange', { min: f.min ?? '–', max: f.max ?? '–' });
    return f.kind === 'checkbox' ? ta('part.formCheck') : ta('part.formRequired');
  }
  function submit(e: SubmitEvent) {
    e.preventDefault();
    tried = true;
    if (problems.length) {
      document.getElementById('ff-' + problems[0])?.focus();
      return;
    }
    onsubmit({ fields: formAnswer(fields, values) });
  }
  const str = (v: FieldValue | undefined) => (typeof v === 'string' ? v : typeof v === 'number' ? String(v) : '');
</script>

<form class="form" onsubmit={submit} novalidate>
  {#each fields as f (f.id)}
    {@const err = show(f.id)}
    {@const desc = [f.help ? 'fh-' + f.id : '', err ? 'fe-' + f.id : ''].filter(Boolean).join(' ') || undefined}
    <div class="ff" class:err>
      {#if f.kind === 'single_choice' || f.kind === 'multi_choice' || f.kind === 'rating'}
        <fieldset aria-describedby={desc}>
          <legend>{f.label}{#if f.required}<span class="req" aria-hidden="true"> *</span><span class="sr-only"> ({ta('part.formRequiredShort')})</span>{/if}</legend>
          {#if f.help}<p class="help" id="fh-{f.id}">{f.help}</p>{/if}
          {#if f.kind === 'rating'}
            <div class="stars">
              {#each [1, 2, 3, 4, 5] as n (n)}
                <label class="star" class:on={typeof values[f.id] === 'number' && (values[f.id] as number) >= n}>
                  <input type="radio" id={n === 1 ? 'ff-' + f.id : undefined} name="ff-{f.id}" value={n} checked={values[f.id] === n} {disabled} onchange={() => set(f.id, n)} />
                  <span aria-hidden="true">★</span><span class="sr-only">{ta('part.formStars', { count: n })}</span>
                </label>
              {/each}
            </div>
          {:else}
            {#each f.options ?? [] as o, i (o.id)}
              {@const multi = f.kind === 'multi_choice'}
              <label class="check opt">
                <input
                  type={multi ? 'checkbox' : 'radio'}
                  id={i === 0 ? 'ff-' + f.id : undefined}
                  name="ff-{f.id}"
                  checked={multi ? Array.isArray(values[f.id]) && (values[f.id] as string[]).includes(o.id) : (Array.isArray(values[f.id]) ? (values[f.id] as string[])[0] : values[f.id]) === o.id}
                  {disabled}
                  onchange={() => (multi ? toggle(f.id, o.id) : set(f.id, [o.id]))}
                />{o.label}
              </label>
            {/each}
          {/if}
        </fieldset>
      {:else if f.kind === 'checkbox'}
        <label class="check">
          <input type="checkbox" id="ff-{f.id}" checked={values[f.id] === true} {disabled} aria-describedby={desc} aria-invalid={err || undefined} aria-required={f.required || undefined}
            onchange={(e) => set(f.id, (e.currentTarget as HTMLInputElement).checked)} />
          <span>{f.label}{#if f.required}<span class="req" aria-hidden="true"> *</span>{/if}</span>
        </label>
        {#if f.help}<p class="help" id="fh-{f.id}">{f.help}</p>{/if}
      {:else}
        <label class="lbl" for="ff-{f.id}">{f.label}{#if f.required}<span class="req" aria-hidden="true"> *</span>{/if}</label>
        {#if f.help}<p class="help" id="fh-{f.id}">{f.help}</p>{/if}
        {#if f.kind === 'long_text'}
          <textarea id="ff-{f.id}" rows="4" maxlength={(f.max_length ?? 1000) + 10} value={str(values[f.id])} {disabled} aria-describedby={desc} aria-invalid={err || undefined} aria-required={f.required || undefined}
            oninput={(e) => set(f.id, (e.currentTarget as HTMLTextAreaElement).value)}></textarea>
        {:else if f.kind === 'number'}
          <input id="ff-{f.id}" type="number" inputmode="decimal" min={f.min} max={f.max} step="any" value={str(values[f.id])} {disabled} aria-describedby={desc} aria-invalid={err || undefined} aria-required={f.required || undefined}
            oninput={(e) => { const v = parseNumber((e.currentTarget as HTMLInputElement).value); set(f.id, v === undefined ? '' : v); }} />
        {:else}
          <input
            id="ff-{f.id}"
            type={f.kind === 'email' ? 'email' : f.kind === 'date' ? 'date' : 'text'}
            autocomplete={f.kind === 'email' ? 'email' : 'off'}
            maxlength={f.kind === 'short_text' ? (f.max_length ?? 200) + 5 : 260}
            value={str(values[f.id])}
            {disabled}
            aria-describedby={desc}
            aria-invalid={err || undefined}
            aria-required={f.required || undefined}
            oninput={(e) => set(f.id, (e.currentTarget as HTMLInputElement).value)}
          />
        {/if}
      {/if}
      {#if err}<p class="emsg" id="fe-{f.id}"><Icon name="x" size={16} />{errorText(f)}</p>{/if}
    </div>
  {/each}
  <p class="hint">{ta('part.formRequiredNote')}</p>
  <button class="btn primary xl" type="submit" disabled={busy || disabled}><Icon name="send" />{busy ? ta('part.sending') : ta('part.submit')}</button>
</form>

<style>
  .form { display: grid; gap: 1rem; }
  .ff { display: grid; gap: 0.35rem; }
  .lbl, legend { font-weight: 700; font-size: 1.02rem; padding: 0; }
  fieldset { border: 0; padding: 0; margin: 0; display: grid; gap: 0.1rem; }
  .req { color: var(--danger); }
  .help { margin: 0; color: var(--muted); font-size: 0.88rem; }
  input:not([type='checkbox']):not([type='radio']), textarea { min-height: 48px; font-size: 1.05rem; }
  input[type='date'] { width: 100%; padding: 0.6rem 0.8rem; font: inherit; color: var(--text); background: var(--surface); border: 1.5px solid var(--border); border-radius: var(--radius-sm); }
  .opt { min-height: 44px; align-items: center; }
  .ff.err input:not([type='checkbox']):not([type='radio']), .ff.err textarea { border-color: var(--danger); }
  .emsg { margin: 0; color: var(--danger); font-weight: 650; font-size: 0.9rem; display: flex; gap: 0.3rem; align-items: center; }
  .stars { display: flex; gap: 0.3rem; }
  .star { position: relative; width: 48px; height: 48px; display: grid; place-items: center; font-size: 2rem; line-height: 1; color: var(--muted); cursor: pointer; border-radius: var(--radius-sm); }
  .star.on { color: var(--accent); }
  .star input { position: absolute; inset: 0; opacity: 0; margin: 0; cursor: pointer; }
  .star:focus-within { box-shadow: var(--focus); }
  .hint { margin: 0; color: var(--muted); font-size: 0.85rem; }
</style>
