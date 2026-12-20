<script lang="ts">
  import Confirm from './Confirm.svelte'
  import Markdown from './Markdown.svelte'
  import More from './More.svelte'
  import ModelPick from './ModelPick.svelte'
  import Wave from './Wave.svelte'
  import { act, g, message, Service, type Session } from './godio.svelte'
  import { day, duration, effortLabel, modelLabel, size, time, title } from './format'

  let { session }: { session: Session } = $props()
  const t = $derived(g.boot.UI)
  const idle = $derived(g.state.Phase === 'idle')
  const mine = $derived(g.state.Session === session.ID)

  type Content = Awaited<ReturnType<typeof Service.Content>>
  let content = $state<Content>()
  let tab = $state<'notes' | 'transcript' | 'history'>('notes')

  // The list is replaced whenever something changed, which is when to reread.
  $effect(() => {
    void g.sessions
    Service.Content(session.ID).then((c) => (content = c), (e) => (g.error = message(e)))
  })

  let name = $state('')
  $effect(() => { name = session.Title })
  async function rename() {
    if (name.trim() !== session.Title) await act(() => Service.Rename(session.ID, name))
  }

  let confirmDelete = $state<Confirm>()
  let confirmAdd = $state<Confirm>()
  async function remove() {
    if (await confirmDelete!.ask()) await act(() => Service.Delete(session.ID))
  }
  async function add() {
    if (!session.InNote || (await confirmAdd!.ask())) await act(() => Service.AddToNote(session.ID))
  }

  let redo = $state<HTMLDialogElement>()
  let pick = $state({ model: '', effort: '', style: '', transcribe: false })
  async function openRedo() {
    const v = (await Service.Settings()).Values!
    pick = { model: v['claude.model']!, effort: v['claude.effort']!, style: v['claude.style']!, transcribe: false }
    redo!.returnValue = ''
    redo!.showModal()
  }
  function runRedo() {
    if (redo!.returnValue === 'yes')
      void act(() => Service.Reprocess(session.ID, pick.transcribe, pick.model, pick.effort, pick.style))
  }

  const stage = (s: string) => ({ transcribe: t.StageTranscribe, extract: t.StageExtract, write: t.StageWrite })[s] ?? s
  const how = (r: { Model: string; Effort: string }) =>
    r.Model ? modelLabel(r.Model) + (r.Effort ? `, ${effortLabel(r.Effort).toLowerCase()}` : '') : ''
  const write = $derived(content?.Notes ? t.RewriteNotes : t.WriteNotes)
  const others = $derived([
    ...(session.InNote ? [{ label: t.OpenNote, run: () => act(() => Service.OpenNote(session.ID)) }] : []),
    { label: t.OpenFolder, run: () => act(() => Service.OpenFolder(session.ID)) },
    { label: t.Delete, run: remove, danger: true, disabled: mine },
  ])
</script>

<article>
  <input class="title" aria-label={t.Title} placeholder={title({ ...session, Title: '' } as Session)} bind:value={name}
    disabled={mine} onblur={rename} onkeydown={(e) => e.key === 'Enter' && e.currentTarget.blur()} />
  <p class="soft meta">
    <span>{day(session.Started)}, {time(session.Started)}</span>
    {#if session.Seconds}<span>{duration(session.Seconds)}</span>{/if}
    <span>{size(session.Bytes)}</span>
  </p>

  {#if session.HasAudio && session.Seconds}
    <Wave {session} />
  {:else if !session.HasAudio}
    <p class="soft">{t.AudioGone}</p>
  {/if}

  <div class="buttons actions">
    {#if session.HasAudio || content?.Transcript}
      <button disabled={!idle} onclick={openRedo}>{write}</button>
    {/if}
    {#if content?.Notes}
      <button disabled={!idle} onclick={add}>{t.AddToNote}</button>
    {/if}
    {#each others as o}
      <button class={["wide", { danger: o.danger }]} disabled={o.disabled} onclick={o.run}>{o.label}</button>
    {/each}
    <span class="narrow"><More label={t.More} items={others} /></span>
  </div>

  <div class="tabs" role="tablist">
    {#each [['notes', t.Notes], ['transcript', t.Transcript], ['history', t.History]] as const as [id, label]}
      <button class="tab" role="tab" aria-selected={tab === id} onclick={() => (tab = id)}>{label}</button>
    {/each}
  </div>

  <div role="tabpanel">
    {#if content}
      {#if tab === 'notes'}
        {#if content.Notes}<Markdown text={content.Notes} />{:else}<p class="soft">{t.NoNotes}</p>{/if}
      {:else if tab === 'transcript'}
        {#if content.Transcript}<p class="transcript">{content.Transcript}</p>{:else}<p class="soft">{t.NoTranscript}</p>{/if}
      {:else if content.Runs?.length}
        <table>
          <tbody>
            {#each content.Runs as r}
              <tr>
                <td class="soft">{day(r.Started)}, {time(r.Started)}</td>
                <td>{stage(r.Stage)}{#if r.Error}<br /><span class="error">{r.Error}</span>{/if}</td>
                <td>{how(r)}</td>
                <td class="soft">{duration(r.Seconds)}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      {:else}
        <p class="soft">{t.NoHistory}</p>
      {/if}
    {/if}
  </div>
</article>

<Confirm bind:this={confirmDelete} title={t.DeleteTitle} body={t.DeleteBody} action={t.Delete} danger />
<Confirm bind:this={confirmAdd} title={t.AddAgainTitle} body={t.AddAgain} action={t.AddToNote} />
<dialog bind:this={redo} onclose={runRedo}>
  <form method="dialog" class="fields">
    <h2>{write}</h2>
    {#if content?.Notes}<p class="soft">{t.RewriteHint}</p>{/if}
    <ModelPick bind:model={pick.model} bind:effort={pick.effort} bind:style={pick.style} />
    {#if session.HasAudio && content?.Transcript}
      <label class="check"><input type="checkbox" bind:checked={pick.transcribe} />{t.Retranscribe}</label>
    {/if}
    <div class="buttons">
      <button value="">{t.Cancel}</button>
      <button value="yes" class="main">{write}</button>
    </div>
  </form>
</dialog>

<style>
  article { overflow-y: auto; padding: 20px 28px 40px; background: var(--sheet); display: flex; flex-direction: column; gap: 16px; }
  .title { font: 600 22px/1.3 'Segoe UI Variable Display', 'Segoe UI', system-ui, sans-serif; border-color: transparent !important; background: none !important; padding: 2px 6px; margin: 0 -6px; }
  .title::placeholder { color: var(--ink); opacity: 1; }
  .title:hover:not(:disabled), .title:focus { border-color: var(--line) !important; }
  .meta { display: flex; gap: 18px; margin-top: -12px; }
  .actions { container-type: inline-size; flex-wrap: nowrap; }
  .actions .danger { margin-left: auto; }
  .narrow { display: none; }
  @container (max-width: 640px) {
    .wide { display: none; }
    .narrow { display: block; }
  }
  .tabs { display: flex; gap: 4px; border-bottom: 1px solid var(--line); }
  .tab { border: 0; background: none; border-radius: 0; color: var(--soft); padding: 6px 10px; }
  .tab[aria-selected='true'] { color: var(--ink); font-weight: 600; box-shadow: inset 0 -2px var(--ink); }
  .transcript { white-space: pre-wrap; max-width: 76ch; line-height: 1.65; overflow-wrap: anywhere; user-select: text; }
  table { border-collapse: collapse; }
  td { padding: 5px 20px 5px 0; vertical-align: top; }
  .fields { display: grid; gap: 14px; }
  .fields h2 { margin: 0; }
  .fields :global(label:not(.check)) { display: grid; gap: 4px; }
  .check { display: flex; gap: 8px; align-items: center; }
  .fields .buttons { margin-top: 6px; }
</style>
