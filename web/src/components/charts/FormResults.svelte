<script lang="ts">
  import { t } from '../../lib/i18n.svelte';
  import BarChart from './BarChart.svelte';
  interface F { id: string; label: string; kind: string; options?: string[] }
  let { fields, stats, rows, responses, compact = false }: { fields: F[]; stats: Record<string, Record<string, number>>; rows: { ts: number; fields: Record<string, string> }[]; responses: number; compact?: boolean } = $props();
  const choiceFields = $derived(fields.filter((f) => stats?.[f.id] && (f.options?.length || 0) > 0));
</script>

<div class="form-res">
  <p class="count"><strong>{responses}</strong> {t('present.responses.other', { n: '' }).trim()}</p>
  {#each choiceFields.slice(0, compact ? 1 : 3) as f (f.id)}
    <div class="block">
      <h3>{f.label}</h3>
      <BarChart options={(f.options || []).map((o, i) => ({ id: String(i), label: o, count: stats[f.id][o] || 0 }))} total={responses} />
    </div>
  {/each}
  {#if !compact && choiceFields.length === 0 && rows?.length}
    <div class="table-wrap">
      <table>
        <thead><tr>{#each fields.slice(0, 4) as f (f.id)}<th>{f.label}</th>{/each}</tr></thead>
        <tbody>
          {#each rows.slice(-8).reverse() as r, i (i)}
            <tr>{#each fields.slice(0, 4) as f (f.id)}<td>{r.fields[f.id] || '—'}</td>{/each}</tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
</div>

<style>
  .form-res {
    width: 100%;
    color: var(--t-text, inherit);
  }
  .count {
    font-size: clamp(20px, 4cqh, 48px);
    margin: 0 0 16px;
  }
  .count strong {
    font-weight: 900;
  }
  h3 {
    font-size: clamp(16px, 2.2cqh, 26px);
    margin: 0 0 10px;
  }
  .block + .block {
    margin-top: 20px;
  }
  .table-wrap {
    overflow: auto;
  }
  table {
    width: 100%;
    border-collapse: collapse;
    font-size: clamp(14px, 2cqh, 22px);
  }
  th,
  td {
    text-align: left;
    padding: 8px 12px;
    border-bottom: 1px solid color-mix(in srgb, var(--t-text, #000) 20%, transparent);
  }
</style>
