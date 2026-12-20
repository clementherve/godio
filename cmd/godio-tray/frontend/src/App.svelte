<script lang="ts">
  import Detail from './lib/Detail.svelte'
  import Header from './lib/Header.svelte'
  import List from './lib/List.svelte'
  import Settings from './lib/Settings.svelte'
  import { g } from './lib/godio.svelte'

  const session = $derived(g.sessions.find((s) => s.ID === g.selected))
</script>

<div class="app">
  <Header />
  {#if g.error}
    <p class="failure error" role="alert">
      <span>{g.error}</span>
      <button class="bare" onclick={() => (g.error = '')}>{g.boot.UI.Close}</button>
    </p>
  {/if}
  {#if g.view === 'settings'}
    <Settings />
  {:else}
    <main>
      <List />
      {#if session}
        {#key session.ID}<Detail {session} />{/key}
      {:else if g.sessions.length}
        <p class="none soft">{g.boot.UI.PickOne}</p>
      {/if}
    </main>
  {/if}
</div>

<style>
  .app { height: 100%; display: flex; flex-direction: column; }
  main { flex: 1; min-height: 0; display: grid; grid-template-columns: clamp(240px, 32%, 360px) 1fr; }
  .none { place-self: center; padding: 24px; }
  .failure { display: flex; align-items: center; gap: 12px; padding: 6px 20px; border-bottom: 1px solid var(--line); background: var(--sheet); }
  .failure span { flex: 1; white-space: pre-line; }
</style>
