<script lang="ts">
  // The help: keyboard shortcuts, tutorial, usage guide, FAQ and what's
  // new, as tabs in one dialog. Each document is its own lazily loaded chunk
  // (the guide and the changelog are large), parsed by lib/markdown and
  // rendered without injecting HTML.
  import { tick } from 'svelte';
  import Modal from './Modal.svelte';
  import Markdown from './Markdown.svelte';
  import HelpFaq from './HelpFaq.svelte';
  import { help } from '../state/help.svelte';
  import { ENGLISH_ONLY, HELP_TABS, parseFaq, tabFromKey, type Faq, type HelpTab } from '../lib/help';
  import { parseMarkdown, tableOfContents, type Block, type DocId, type TocEntry } from '../lib/markdown';
  import { appShortcutHelp, shortcutHelp } from '../lib/keys';
  import { lang, t } from '../state/i18n.svelte';

  type Loader = () => Promise<string>;
  const raw = (m: Promise<{ default: string }>) => m.then((x) => x.default);
  const faqs = import.meta.glob<string>('../../../docs/faq/FAQ.*.md', { query: '?raw', import: 'default' });
  const tutorials = import.meta.glob<string>('../../../docs/tutorial/TUTORIAL.*.md', { query: '?raw', import: 'default' });
  function loader(tab: HelpTab, l: string): Loader | null {
    switch (tab) {
      case 'usage':
        return () => raw(import('../../../docs/USAGE.md?raw'));
      case 'changelog':
        return () => raw(import('../../../docs/CHANGELOG.md?raw'));
      case 'faq':
        return faqs[`../../../docs/faq/FAQ.${l}.md`] ?? (() => raw(import('../../../docs/FAQ.md?raw')));
      case 'tutorial':
        return tutorials[`../../../docs/tutorial/TUTORIAL.${l}.md`] ?? (() => raw(import('../../../docs/TUTORIAL.md?raw')));
    }
    return null;
  }

  type Loaded = { blocks: Block[]; toc: TocEntry[] } | { faq: Faq };
  let docs: Record<string, Loaded | 'error'> = $state({});
  const key = $derived(help.tab === 'usage' || help.tab === 'changelog' ? help.tab : `${help.tab}:${lang()}`);
  const current = $derived(docs[key]);
  let attempt = $state(0);

  $effect(() => {
    const k = key;
    const tab = help.tab;
    const load = loader(tab, lang());
    void attempt;
    if (!load || (docs[k] && docs[k] !== 'error')) return;
    load()
      .then((src) => {
        if (tab === 'faq') docs[k] = { faq: parseFaq(src) };
        else {
          const blocks = parseMarkdown(src);
          docs[k] = { blocks, toc: tableOfContents(blocks, 2, tab === 'tutorial' ? 2 : 3) };
        }
      })
      .catch(() => (docs[k] = 'error'));
  });

  // After a link to another document, scroll to its heading once it is shown.
  $effect(() => {
    const a = help.anchor;
    if (!a || help.tab === 'faq' || !current || current === 'error') return;
    tick().then(() => go(a));
  });

  let panel: HTMLElement | undefined = $state();
  function go(anchor: string) {
    const el = document.getElementById(`help-${help.tab}-${anchor}`);
    if (el) {
      el.scrollIntoView({ block: 'start' });
      el.focus();
    }
    help.anchor = '';
  }
  function ondoc(doc: DocId | null, anchor: string) {
    if (!doc || doc === help.tab) go(anchor || 'top');
    else {
      help.anchor = anchor;
      select(doc, false);
    }
  }
  function select(tab: HelpTab, focus = true) {
    help.tab = tab;
    if (focus) tick().then(() => document.getElementById('help-tab-' + tab)?.focus());
    tick().then(() => panel?.closest('.content')?.scrollTo({ top: 0 }));
  }
  function retry() {
    delete docs[key];
    attempt++;
  }
  function tabKey(e: KeyboardEvent) {
    const next = tabFromKey(help.tab, e.key);
    if (!next) return;
    e.preventDefault();
    select(next);
  }

  const sections = $derived(
    help.context === 'console'
      ? [
          { id: 'console', title: t('help.consoleShortcuts'), keys: shortcutHelp },
          { id: 'app', title: t('help.appShortcuts'), keys: appShortcutHelp },
        ]
      : [
          { id: 'app', title: t('help.appShortcuts'), keys: appShortcutHelp },
          { id: 'console', title: t('help.consoleShortcuts'), keys: shortcutHelp },
        ],
  );
  const englishOnly = $derived(ENGLISH_ONLY.includes(help.tab));
</script>

<Modal bind:open={help.open} title={t('help.title')} wide id="help-title">
  <div class="help">
    <div class="tabs" role="tablist" aria-label={t('help.title')}>
      {#each HELP_TABS as id (id)}
        <button
          type="button"
          role="tab"
          id={'help-tab-' + id}
          aria-selected={help.tab === id}
          aria-controls="help-panel"
          tabindex={help.tab === id ? 0 : -1}
          onclick={() => select(id)}
          onkeydown={tabKey}>{t('help.tab.' + id)}</button
        >
      {/each}
    </div>
    <div class="panel" id="help-panel" role="tabpanel" aria-labelledby={'help-tab-' + help.tab} bind:this={panel} data-help-tab={help.tab}>
      {#if help.tab === 'shortcuts'}
        <p class="muted">{t('help.shortcutsIntro')}</p>
        {#each sections as s (s.id)}
          <section aria-labelledby={'help-keys-' + s.id}>
            <h3 id={'help-keys-' + s.id}>{s.title}</h3>
            <dl class="keys">
              {#each s.keys as [k, label] (k)}<dt><kbd>{k}</kbd></dt><dd>{t(label)}</dd>{/each}
            </dl>
          </section>
        {/each}
      {:else if current === 'error'}
        <p class="error-text" role="alert">{t('help.loadError')}</p>
        <button class="btn" type="button" onclick={retry}>{t('help.retry')}</button>
      {:else if !current}
        <p><span class="spinner" aria-hidden="true"></span> {t('common.loading')}</p>
      {:else}
        {#if englishOnly && lang() !== 'en'}<p class="note">{t('help.englishOnly')}</p>{/if}
        {#if 'faq' in current}
          <HelpFaq faq={current.faq} anchor={help.tab === 'faq' ? help.anchor : ''} {ondoc} />
        {:else}
          <div lang={englishOnly ? 'en' : undefined} id={'help-' + help.tab + '-top'} tabindex="-1" class="doc">
            {#if current.toc.length > 2}
              <nav class="toc" aria-labelledby={'help-toc-' + help.tab}>
                <details open={current.toc.length <= 15}>
                  <summary id={'help-toc-' + help.tab}>{t('help.contents')}</summary>
                  <ul>
                    {#each current.toc as e (e.id)}
                      <li class:sub={e.level > 2}><a href={'#help-' + help.tab + '-' + e.id} onclick={(ev) => (ev.preventDefault(), go(e.id))}>{e.text}</a></li>
                    {/each}
                  </ul>
                </details>
              </nav>
            {/if}
            <Markdown blocks={current.blocks} prefix={'help-' + help.tab + '-'} {ondoc} />
          </div>
        {/if}
      {/if}
    </div>
  </div>
</Modal>

<style>
  .help { display: grid; grid-template-columns: minmax(0, 1fr); gap: 0.8rem; }
  .tabs { display: flex; flex-wrap: wrap; gap: 0.3rem; border-bottom: 1px solid var(--border); padding-bottom: 0.5rem; }
  .tabs button { font: inherit; font-weight: 650; min-height: 40px; padding: 0.4rem 0.85rem; border-radius: 999px; border: 1px solid var(--border); background: var(--surface); color: var(--text); cursor: pointer; }
  .tabs button[aria-selected='true'] { background: var(--primary); color: var(--on-primary); border-color: var(--primary); }
  .tabs button:hover:not([aria-selected='true']) { background: var(--surface-2); }
  .panel { min-height: 40vh; }
  h3 { font-size: 1.1rem; margin: 1rem 0 0.5rem; }
  .keys { display: grid; grid-template-columns: auto 1fr; gap: 0.5rem 1rem; margin: 0; }
  .keys dd { margin: 0; }
  kbd { font: inherit; font-weight: 700; padding: 0.05rem 0.4rem; border: 1px solid var(--border); border-bottom-width: 2px; border-radius: 6px; background: var(--surface-2); white-space: nowrap; }
  .note { padding: 0.5rem 0.8rem; border-radius: var(--radius-sm); background: var(--surface-2); border-inline-start: 4px solid var(--primary); }
  .doc { overflow-wrap: anywhere; }
  .doc:focus { outline: none; }
  .toc { margin: 0 0 1rem; padding: 0.5rem 0.8rem; border: 1px solid var(--border); border-radius: var(--radius-sm); background: var(--surface); }
  .toc summary { cursor: pointer; font-weight: 700; min-height: 24px; }
  .toc ul { list-style: none; margin: 0.4rem 0 0; padding: 0; columns: 2 16rem; column-gap: 1.5rem; }
  .toc li { margin: 0.15rem 0; break-inside: avoid; }
  .toc li.sub { padding-inline-start: 1rem; font-size: 0.95em; }
  @media (max-width: 560px) {
    .keys { grid-template-columns: 1fr; gap: 0.15rem; }
    .keys dd { margin-bottom: 0.5rem; }
  }
</style>
