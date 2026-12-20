<script lang="ts">
  import { g } from './godio.svelte'
  import { effortLabel, modelLabel } from './format'

  let { model = $bindable(), effort = $bindable(), style = $bindable() }: { model: string; effort: string; style: string } = $props()
  const t = $derived(g.boot.UI)
  // A model pinned by its full id in config.toml stays available.
  const models = $derived([...new Set([...(g.boot.Models ?? []), model])].filter(Boolean))
</script>

<label>
  <span>{g.boot.Settings.Model}</span>
  <select bind:value={model}>
    {#each models as m}<option value={m}>{modelLabel(m)}</option>{/each}
  </select>
  <small class="soft">{t.ModelHint}</small>
</label>
<label>
  <span>{t.Effort}</span>
  <select bind:value={effort}>
    {#each ['', ...(g.boot.Efforts ?? [])] as e}<option value={e}>{effortLabel(e)}</option>{/each}
  </select>
  <small class="soft">{t.EffortHint}</small>
</label>
<label>
  <span>{g.boot.Settings.Style}</span>
  <select bind:value={style}>
    {#each g.boot.Styles ?? [] as s}<option value={s.Value}>{s.Label}</option>{/each}
  </select>
</label>
