<script lang="ts">
  import { t } from '../../state/i18n.svelte';
  import Icon from '../Icon.svelte';
  import {
    BYTE_UNITS, GRANTABLE, PROVIDER_KINDS, ROLES, changed, display, editable, helpKey, joinBytes, labelKey, lockReason, optionKey,
    mapRows, newProvider, newToken, rowsMap, secretText, splitBytes, toggleGrant, validDuration,
    type Provider, type SettingField, type Token,
  } from '../../lib/settings';

  // One setting: its control (by kind), help, default and file values, and
  // badges (changed, needs restart, read-only). The value is the draft the
  // panel keeps; onreset drops the admin value, onclear removes a secret.
  let { field, value = $bindable(), errors = [], onreset, onclear }: {
    field: SettingField;
    value: unknown;
    errors?: string[];
    onreset: (f: SettingField) => void;
    onclear: (f: SettingField) => void;
  } = $props();

  const id = $derived('set-' + field.key.replace(/[^a-z0-9]+/gi, '-'));
  const can = $derived(editable(field));
  const dirty = $derived(can && changed(field, value));
  const reason = $derived(lockReason(field));
  const plainSecret = $derived(field.secret && field.kind !== 'providers' && field.kind !== 'tokens');
  const durationBad = $derived(field.kind === 'duration' && typeof value === 'string' && !validDuration(value));
  const describedBy = $derived([id + '-help', id + '-src', errors.length || durationBad ? id + '-err' : ''].filter(Boolean).join(' '));

  // number + unit (bytes)
  let unit = $state('B');
  $effect.pre(() => {
    if (field.unit === 'bytes') unit = splitBytes((field.value as number) ?? 0).unit;
  });
  const factor = $derived(BYTE_UNITS.find((u) => u.unit === unit)?.factor ?? 1);
  const amount = $derived(field.unit === 'bytes' ? ((value as number) ?? 0) / factor : 0);

  // map rows (kept locally so empty rows can be edited)
  let rows = $state<{ k: string; v: string }[]>([]);
  $effect.pre(() => {
    if (field.kind === 'map') rows = mapRows(value as Record<string, string>);
  });
  function setRows(r: { k: string; v: string }[]) {
    rows = r;
    value = rowsMap(r);
  }
  const list = $derived((value as string[]) ?? []);
  const providers = $derived((value as Provider[]) ?? []);
  const tokens = $derived((value as Token[]) ?? []);
  const grants = $derived((value as Record<string, string[]>) ?? {});
  const label = $derived(t(labelKey(field.key)));
</script>

<div class="setting" class:dirty class:ro={!can} data-key={field.key}>
  <div class="head">
    {#if field.kind === 'bool'}
      <label class="check sw" for={id}>
        <input id={id} type="checkbox" role="switch" checked={!!value} disabled={!can} aria-describedby={describedBy} onchange={(e) => (value = e.currentTarget.checked)} />
        <span class="name">{label}</span>
      </label>
    {:else if ['list', 'map', 'grants', 'providers', 'tokens'].includes(field.kind)}
      <span class="name" id={id + '-label'}>{label}</span>
    {:else}
      <label class="name" for={id}>{label}</label>
    {/if}
    <code class="key">{field.key}</code>
    {#if dirty}<span class="pill changed">{t('settings.unsaved')}</span>{/if}
    {#if field.source === 'admin'}<span class="pill ok">{t('settings.changedHere')}</span>{/if}
    {#if field.restart}<span class="pill" title={t('settings.restartHint')}><Icon name="reset" size={14} />{t('settings.restart')}</span>{/if}
    {#if field.pending_restart}<span class="pill live">{t('settings.pending')}</span>{/if}
    {#if reason}<span class="pill"><Icon name="lock" size={14} />{t(reason)}</span>{/if}
  </div>
  <p class="hint" id={id + '-help'}>{t(helpKey(field.key))}</p>

  {#if plainSecret}
    <div class="row">
      <input id={id} type="password" autocomplete="new-password" disabled={!can} aria-describedby={describedBy} aria-invalid={errors.length > 0}
        placeholder={field.set ? t('settings.secretKeep') : t('settings.secretNotSet')} value={value as string} oninput={(e) => (value = e.currentTarget.value)} />
      {#if can && field.set && field.source === 'admin'}<button type="button" class="btn sm" onclick={() => onclear(field)}>{t('settings.secretClear')}<span class="sr-only"> {label}</span></button>{/if}
    </div>
  {:else if field.kind === 'bool'}
    <!-- the switch is in the heading -->
  {:else if field.kind === 'int' && field.unit === 'bytes'}
    <div class="row unit">
      <input id={id} type="number" min="0" step="any" disabled={!can} aria-describedby={describedBy} aria-invalid={errors.length > 0} value={amount}
        oninput={(e) => (value = joinBytes(Number(e.currentTarget.value), unit))} />
      <label class="sr-only" for={id + '-unit'}>{t('settings.unit')} {label}</label>
      <select id={id + '-unit'} disabled={!can} value={unit} onchange={(e) => { unit = e.currentTarget.value; value = joinBytes(amount, unit); }}>
        {#each BYTE_UNITS as u (u.unit)}<option value={u.unit}>{u.unit}</option>{/each}
      </select>
    </div>
  {:else if field.kind === 'int' || field.kind === 'float'}
    <input id={id} type="number" step={field.kind === 'int' ? 1 : 'any'} disabled={!can} aria-describedby={describedBy} aria-invalid={errors.length > 0}
      value={value as number} oninput={(e) => (value = e.currentTarget.value === '' ? 0 : Number(e.currentTarget.value))} />
  {:else if field.kind === 'duration'}
    <input id={id} type="text" inputmode="text" spellcheck="false" disabled={!can} aria-describedby={describedBy} aria-invalid={errors.length > 0 || durationBad}
      value={value as string} oninput={(e) => (value = e.currentTarget.value)} />
  {:else if field.kind === 'string' && field.enum?.length}
    <select id={id} disabled={!can} aria-describedby={describedBy} aria-invalid={errors.length > 0} value={value as string} onchange={(e) => (value = e.currentTarget.value)}>
      {#each field.enum as o (o)}<option value={o}>{o === '' ? t('settings.none') : optionKey(field.key, o) ? t(optionKey(field.key, o)!) : o}</option>{/each}
    </select>
  {:else if field.kind === 'string'}
    <input id={id} type="text" spellcheck="false" disabled={!can} aria-describedby={describedBy} aria-invalid={errors.length > 0} value={value as string} oninput={(e) => (value = e.currentTarget.value)} />
  {:else if field.kind === 'list' && field.enum?.length}
    <fieldset class="opts" aria-labelledby={id + '-label'} aria-describedby={describedBy}>
      {#each field.enum as o (o)}
        <label class="check"><input type="checkbox" disabled={!can} checked={list.includes(o)}
          onchange={(e) => (value = e.currentTarget.checked ? [...list, o] : list.filter((x) => x !== o))} />{o}</label>
      {/each}
    </fieldset>
  {:else if field.kind === 'list'}
    <ul class="items" aria-labelledby={id + '-label'} aria-describedby={describedBy}>
      {#each list as item, i (i)}
        <li class="row">
          <label class="sr-only" for="{id}-{i}">{label} {i + 1}</label>
          <input id="{id}-{i}" type="text" spellcheck="false" disabled={!can} value={item} oninput={(e) => (value = list.map((x, j) => (j === i ? e.currentTarget.value : x)))} />
          {#if can}<button type="button" class="btn sm ghost icon" aria-label="{t('settings.remove')} {item || label + ' ' + (i + 1)}" onclick={() => (value = list.filter((_, j) => j !== i))}><Icon name="x" size={16} /></button>{/if}
        </li>
      {/each}
    </ul>
    {#if can}<button type="button" class="btn sm" onclick={() => (value = [...list, ''])}><Icon name="plus" size={16} />{t('settings.add')}<span class="sr-only"> {label}</span></button>{/if}
  {:else if field.kind === 'map'}
    <table class="kvt" aria-labelledby={id + '-label'} aria-describedby={describedBy}>
      <thead><tr><th scope="col">{t('settings.mapKey')}</th><th scope="col">{t('settings.mapValue')}</th><th scope="col"><span class="sr-only">{t('admin.action')}</span></th></tr></thead>
      <tbody>
        {#each rows as r, i (i)}
          <tr>
            <td><input type="text" spellcheck="false" aria-label="{t('settings.mapKey')} {i + 1}" disabled={!can} value={r.k} oninput={(e) => setRows(rows.map((x, j) => (j === i ? { ...x, k: e.currentTarget.value } : x)))} /></td>
            <td>
              {#if field.enum?.length}
                <select aria-label="{t('settings.mapValue')} {i + 1}" disabled={!can} value={r.v} onchange={(e) => setRows(rows.map((x, j) => (j === i ? { ...x, v: e.currentTarget.value } : x)))}>
                  {#each field.enum as o (o)}<option value={o}>{o}</option>{/each}
                </select>
              {:else}
                <input type="text" spellcheck="false" aria-label="{t('settings.mapValue')} {i + 1}" disabled={!can} value={r.v} oninput={(e) => setRows(rows.map((x, j) => (j === i ? { ...x, v: e.currentTarget.value } : x)))} />
              {/if}
            </td>
            <td>{#if can}<button type="button" class="btn sm ghost icon" aria-label="{t('settings.remove')} {r.k || i + 1}" onclick={() => setRows(rows.filter((_, j) => j !== i))}><Icon name="x" size={16} /></button>{/if}</td>
          </tr>
        {/each}
      </tbody>
    </table>
    {#if can}<button type="button" class="btn sm" onclick={() => (rows = [...rows, { k: '', v: field.enum?.[0] ?? '' }])}><Icon name="plus" size={16} />{t('settings.add')}<span class="sr-only"> {label}</span></button>{/if}
  {:else if field.kind === 'grants'}
    <table class="kvt" aria-labelledby={id + '-label'} aria-describedby={describedBy}>
      <thead><tr><th scope="col">{t('admin.role')}</th>{#each GRANTABLE as p (p)}<th scope="col"><code>{p}</code></th>{/each}</tr></thead>
      <tbody>
        {#each ROLES.filter((r) => r !== 'admin') as role (role)}
          <tr>
            <th scope="row">{t('admin.role.' + role)}</th>
            {#each GRANTABLE as p (p)}
              <td><input type="checkbox" class="grant" aria-label="{p} → {t('admin.role.' + role)}" disabled={!can} checked={(grants[role] ?? []).includes(p)}
                onchange={(e) => (value = toggleGrant(grants, role, p, e.currentTarget.checked))} /></td>
            {/each}
          </tr>
        {/each}
      </tbody>
    </table>
  {:else if field.kind === 'providers'}
    <div class="objs" role="group" aria-labelledby={id + '-label'} aria-describedby={describedBy}>
      {#each providers as p, i (i)}
        {@const upd = (patch: Partial<Provider>) => (value = providers.map((x, j) => (j === i ? { ...x, ...patch } : x)))}
        <fieldset class="obj">
          <legend>{p.name || t('settings.provider') + ' ' + (i + 1)}</legend>
          <label class="field"><span>{t('settings.p.name')}</span><input type="text" disabled={!can} value={p.name} oninput={(e) => upd({ name: e.currentTarget.value })} /></label>
          <label class="field"><span>{t('settings.p.kind')}</span><select disabled={!can} value={p.kind} onchange={(e) => upd({ kind: e.currentTarget.value })}>{#each PROVIDER_KINDS as k (k)}<option value={k}>{k}</option>{/each}</select></label>
          <label class="field"><span>{t('settings.p.baseUrl')}</span><input type="url" disabled={!can} value={p.base_url} oninput={(e) => upd({ base_url: e.currentTarget.value })} /></label>
          <label class="field"><span>{t('settings.p.model')}</span><input type="text" disabled={!can} value={p.model} oninput={(e) => upd({ model: e.currentTarget.value })} /></label>
          <label class="field"><span>{t('settings.p.residency')}</span><input type="text" disabled={!can} value={p.residency} oninput={(e) => upd({ residency: e.currentTarget.value })} /></label>
          <label class="field"><span>{t('settings.p.timeout')}</span><input type="text" disabled={!can} value={p.timeout} oninput={(e) => upd({ timeout: e.currentTarget.value })} /></label>
          <label class="field"><span>{t('settings.p.apiKey')}</span><input type="password" autocomplete="new-password" disabled={!can || p.api_key_from_file}
            placeholder={p.api_key_from_file ? t('settings.lock.file_secret') : p.api_key_set ? t('settings.secretKeep') : t('settings.secretNotSet')}
            value={p.api_key ?? ''} oninput={(e) => upd({ api_key: e.currentTarget.value })} /></label>
          {#if can}<button type="button" class="btn sm" onclick={() => (value = providers.filter((_, j) => j !== i))}><Icon name="trash" size={16} />{t('settings.remove')}<span class="sr-only"> {p.name}</span></button>{/if}
        </fieldset>
      {/each}
      {#if can}<button type="button" class="btn sm" onclick={() => (value = [...providers, newProvider()])}><Icon name="plus" size={16} />{t('settings.addProvider')}</button>{/if}
    </div>
  {:else if field.kind === 'tokens'}
    <div class="objs" role="group" aria-labelledby={id + '-label'} aria-describedby={describedBy}>
      {#each tokens as tk, i (i)}
        {@const upd = (patch: Partial<Token>) => (value = tokens.map((x, j) => (j === i ? { ...x, ...patch } : x)))}
        <fieldset class="obj">
          <legend>{tk.name || t('settings.token') + ' ' + (i + 1)}</legend>
          <label class="field"><span>{t('settings.p.name')}</span><input type="text" disabled={!can} value={tk.name} oninput={(e) => upd({ name: e.currentTarget.value })} /></label>
          <label class="field"><span>{t('settings.token')}</span><input type="password" autocomplete="new-password" disabled={!can || tk.token_from_file}
            placeholder={tk.token_from_file ? t('settings.lock.file_secret') : tk.token_set ? t('settings.secretKeep') : t('settings.secretNotSet')}
            value={tk.token ?? ''} oninput={(e) => upd({ token: e.currentTarget.value })} /></label>
          {#if can}<button type="button" class="btn sm" onclick={() => (value = tokens.filter((_, j) => j !== i))}><Icon name="trash" size={16} />{t('settings.remove')}<span class="sr-only"> {tk.name}</span></button>{/if}
        </fieldset>
      {/each}
      {#if can}<button type="button" class="btn sm" onclick={() => (value = [...tokens, newToken()])}><Icon name="plus" size={16} />{t('settings.addToken')}</button>{/if}
    </div>
  {/if}

  {#if errors.length || durationBad}
    <ul class="errs error-text" id={id + '-err'}>
      {#each errors as m (m)}<li>{m}</li>{/each}
      {#if durationBad && !errors.length}<li>{t('settings.badDuration')}</li>{/if}
    </ul>
  {/if}
  <p class="hint src" id={id + '-src'}>
    {#if plainSecret}
      {t('settings.file')}: {secretText(field.file_set, t)}
    {:else}
      {t('settings.default')}: <span class="v">{display(field, field.default, t)}</span> · {t('settings.file')}: <span class="v">{display(field, field.file, t)}</span>
    {/if}
    {#if field.source === 'admin' && can}
      <button type="button" class="btn sm ghost" onclick={() => onreset(field)}><Icon name="undo" size={14} />{t('settings.reset')}<span class="sr-only"> {label}</span></button>
    {/if}
  </p>
</div>

<style>
  .setting { padding: 0.8rem 0; border-top: 1px solid var(--border); }
  .setting.dirty { border-left: 3px solid var(--primary); padding-left: 0.7rem; }
  .head { display: flex; flex-wrap: wrap; align-items: center; gap: 0.4rem 0.6rem; }
  .name { font-weight: 650; }
  .sw { min-height: 0; padding: 0; }
  .key { font-size: 0.8rem; color: var(--muted); }
  .hint { margin: 0.2rem 0 0.4rem; }
  .src { display: flex; flex-wrap: wrap; align-items: center; gap: 0.4rem; margin: 0.3rem 0 0; }
  .v { font-family: var(--font-mono); word-break: break-all; }
  .unit input { max-width: 12rem; }
  .unit select { max-width: 6rem; }
  .row input { flex: 1; }
  .items { list-style: none; padding: 0; margin: 0 0 0.4rem; display: grid; gap: 0.3rem; }
  .opts { border: 0; padding: 0; margin: 0; display: flex; flex-wrap: wrap; gap: 0 1rem; }
  .kvt { border-collapse: collapse; margin-bottom: 0.4rem; }
  .kvt th, .kvt td { padding: 0.2rem 0.4rem; text-align: left; }
  .grant { width: 1.25rem; height: 1.25rem; accent-color: var(--primary); }
  .objs { display: grid; gap: 0.6rem; }
  .obj { border: 1px solid var(--border); border-radius: var(--radius-sm); padding: 0.6rem 0.8rem; display: grid; grid-template-columns: repeat(auto-fit, minmax(14rem, 1fr)); gap: 0 0.8rem; }
  .obj legend { font-weight: 650; padding: 0 0.3rem; }
  .obj .field { margin-bottom: 0.5rem; }
  .errs { margin: 0.3rem 0; padding-left: 1.2rem; }
  .pill.changed { background: var(--primary-soft); }
</style>
