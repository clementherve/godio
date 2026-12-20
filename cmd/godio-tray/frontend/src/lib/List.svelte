<script lang="ts">
  import { g, refresh, type Session } from './godio.svelte'
  import { day, duration, fill, time, title } from './format'

  const t = $derived(g.boot.UI)
  let timer: ReturnType<typeof setTimeout>
  function search() {
    clearTimeout(timer)
    timer = setTimeout(refresh, 150)
  }

  const days = $derived.by(() => {
    const out: { name: string; rows: Session[] }[] = []
    for (const s of g.sessions) {
      const name = day(s.Started)
      if (out.at(-1)?.name !== name) out.push({ name, rows: [] })
      out.at(-1)!.rows.push(s)
    }
    return out
  })

  function note(s: Session): string {
    if (g.state.Session === s.ID) return g.state.Phase === 'recording' ? t.StateRecording : t.StateWorking
    if (s.State === 'done') return s.Actions === 1 ? t.ActionOne : s.Actions ? fill(t.ActionsMany, { n: s.Actions }) : ''
    return { recording: t.StateRecording, recorded: t.StateRecorded, transcribed: t.StateTranscribed }[s.State] ?? ''
  }

  // Arrow keys walk the list, as in any mail program.
  function keys(e: KeyboardEvent) {
    const step = { ArrowDown: 1, ArrowUp: -1 }[e.key]
    if (!step) return
    e.preventDefault()
    const rows = [...(e.currentTarget as HTMLElement).querySelectorAll<HTMLElement>('.row')]
    const next = rows[rows.indexOf(document.activeElement as HTMLElement) + step]
    next?.focus()
    next?.click()
  }
</script>

<section class="list">
  <input type="search" placeholder={t.Search} aria-label={t.SearchHint} title={t.SearchHint} bind:value={g.query} oninput={search} />
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="rows" onkeydown={keys}>
    {#each days as d (d.name)}
      <h2>{d.name}</h2>
      {#each d.rows as s (s.ID)}
        <button class="row" aria-current={g.selected === s.ID || undefined} onclick={() => (g.selected = s.ID)}>
          <span class={["title", { alone: !s.Title }]}>{title(s)}</span>
          {#if s.Title}<span class="soft end">{time(s.Started)}</span>{/if}
          <span class="soft">{s.Seconds ? duration(s.Seconds) : ''}</span>
          <span class={["note end", { live: g.state.Session === s.ID, todo: s.State !== 'done' }]}>{note(s)}</span>
        </button>
      {/each}
    {:else}
      {#if g.loaded}
        <div class="empty">
          {#if g.query}
            <p>{t.NoMatch}</p>
          {:else}
            <p>{t.NoRecordings}</p>
            <p class="soft">{t.NoRecordingsHint}</p>
          {/if}
        </div>
      {/if}
    {/each}
  </div>
</section>

<style>
  .list { display: flex; flex-direction: column; min-height: 0; border-right: 1px solid var(--line); }
  input { margin: 14px 14px 6px; }
  .rows { flex: 1; overflow-y: auto; padding: 0 8px 16px; }
  h2 { font-size: 13px; color: var(--soft); padding: 14px 10px 4px; }
  .row { display: grid; grid-template-columns: 1fr auto; gap: 0 10px; width: 100%; text-align: left; border: 0; background: none; padding: 8px 10px; }
  .row:hover { background: color-mix(in srgb, var(--pick) 50%, transparent); }
  .row[aria-current] { background: var(--pick); }
  .title { font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .end { text-align: right; }
  .alone { grid-column: 1 / -1; }
  .note { color: var(--soft); }
  .note.todo { color: var(--warn); }
  .note.live { color: var(--live); }
  .empty { padding: 24px 10px; display: grid; gap: 6px; }
</style>
