<script lang="ts">
  import { act, g, Service } from './godio.svelte'
  import { clock } from './format'

  const t = $derived(g.boot.UI)
  const recording = $derived(g.state.Phase === 'recording')
  const busy = $derived(g.state.Phase === 'processing' || g.state.Phase === 'installing')

  let now = $state(Date.now())
  $effect(() => {
    if (!recording) return
    now = Date.now()
    const id = setInterval(() => (now = Date.now()), 500)
    return () => clearInterval(id)
  })
</script>

<header>
  <nav>
    {#each [['recordings', t.Recordings], ['settings', t.Settings]] as [id, label]}
      <button class="tab" aria-current={g.view === id ? 'page' : undefined} onclick={() => (g.view = id)}>{label}</button>
    {/each}
  </nav>

  <div class="status" aria-live="polite">
    {#if recording}
      <div class="lanes">
        {#each [['me', t.Me, g.state.Me], ['them', t.Them, g.state.Them]] as const as [side, label, level]}
          <span class="name">{label}</span>
          <span class="lane"><span class={["level", side, { quiet: !level.Active }]} style:width="{level.Value * 100}%"></span></span>
        {/each}
      </div>
      <strong class="clock">{clock((now - g.state.Started) / 1000)}</strong>
    {/if}
    {#if !recording || g.state.Status !== g.boot.UI.Record}
      <span class={["text", { error: g.state.Failed }]} title={g.state.Status}>{g.state.Status}</span>
    {/if}
    {#if busy}
      <progress max="100" value={g.state.Percent >= 0 ? g.state.Percent : undefined}></progress>
    {/if}
  </div>

  {#if g.state.Restart}
    <button onclick={() => act(Service.Restart)}>{t.RestartNow}</button>
  {:else if g.state.Update}
    <button disabled={g.state.Phase !== 'idle'} onclick={() => act(Service.Update)}>{t.UpdateTo}{g.state.Update}</button>
  {/if}
  {#if recording}
    <button class="rec main danger" onclick={() => act(Service.Stop)}><span class="square"></span>{t.Stop}</button>
  {:else}
    <button class="rec main" disabled={busy} onclick={() => act(Service.Start)}><span class="dot"></span>{t.Record}</button>
  {/if}
</header>

<style>
  header { display: flex; align-items: center; gap: 16px; padding: 10px 20px; background: var(--sheet); border-bottom: 1px solid var(--line); min-height: 60px; }
  nav { display: flex; gap: 4px; }
  .tab { border: 0; background: none; padding: 6px 10px; color: var(--soft); }
  .tab[aria-current] { color: var(--ink); font-weight: 600; box-shadow: inset 0 -2px var(--ink); border-radius: 0; }
  .status { flex: 1; min-width: 0; display: flex; align-items: center; justify-content: flex-end; gap: 14px; }
  .text { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--soft); }
  .text.error { color: var(--live); }
  progress { width: 120px; accent-color: var(--ink); flex: none; }
  .clock { font-variant-numeric: tabular-nums; }
  .lanes { display: grid; grid-template-columns: auto 130px; gap: 2px 8px; align-items: center; font-size: 12px; flex: none; }
  .name { text-align: right; color: var(--soft); }
  .lane { height: 8px; border-radius: 4px; background: var(--paper); overflow: hidden; }
  .level { display: block; height: 100%; border-radius: 4px; background: var(--me); transition: width 0.4s linear; }
  .level.them { background: var(--them); }
  .level.quiet { background: var(--line); }
  .rec { display: flex; align-items: center; gap: 8px; padding: 8px 16px; font-weight: 600; flex: none; }
  .dot, .square { width: 10px; height: 10px; background: #f0716c; border-radius: 50%; }
  .square { background: #fff; border-radius: 2px; }
  @media (prefers-reduced-motion: reduce) { .level { transition: none; } }
</style>
