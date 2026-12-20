<script lang="ts">
  import { g } from './godio.svelte'
  import Select from './Select.svelte'
  import { effortLabel, modelLabel } from './format'

  let { model = $bindable(), effort = $bindable(), style = $bindable() }: { model: string; effort: string; style: string } = $props()
  const t = $derived(g.boot.UI)
  // A model pinned by its full id in config.toml stays available.
  const models = $derived([...new Set([...(g.boot.Models ?? []), model])].filter(Boolean))
</script>

<Select label={g.boot.Settings.Model} hint={t.ModelHint} bind:value={model}
  options={models.map((m) => ({ value: m, label: modelLabel(m) }))} />
<Select label={t.Effort} hint={t.EffortHint} bind:value={effort}
  options={['', ...(g.boot.Efforts ?? [])].map((e) => ({ value: e, label: effortLabel(e) }))} />
<Select label={g.boot.Settings.Style} bind:value={style}
  options={(g.boot.Styles ?? []).map((s) => ({ value: s.Value, label: s.Label }))} />
