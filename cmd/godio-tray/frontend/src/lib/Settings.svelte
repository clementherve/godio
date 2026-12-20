<script lang="ts">
  import { untrack } from 'svelte'
  import Confirm from './Confirm.svelte'
  import ModelPick from './ModelPick.svelte'
  import Select from './Select.svelte'
  import { act, g, message, Service } from './godio.svelte'
  import { fill, size } from './format'

  type Loaded = Awaited<ReturnType<typeof Service.Settings>>
  type Values = Record<string, string>
  const t = $derived(g.boot.UI)
  const s = $derived(g.boot.Settings)

  let loaded = $state<Loaded>()
  let v = $state<Values>({})
  let saved = $state<Values>({})
  let errors = $state('')
  let ok = $state(false)
  const dirty = $derived(JSON.stringify(v) !== JSON.stringify(saved))

  async function load() {
    const x = await Service.Settings()
    if (dirty) return // something was edited in the meantime
    loaded = x
    saved = { ...(x.Values as Values) }
    v = { ...saved }
  }
  // Follow config.toml when it changes elsewhere, unless that would lose edits.
  // Only g.boot may trigger this: load writes everything else it reads.
  $effect(() => {
    void g.boot
    untrack(() => { if (!dirty) void load() })
  })

  async function save(e: SubmitEvent) {
    e.preventDefault()
    errors = ''
    try {
      await Service.SaveSettings(v)
      saved = { ...v }
      ok = true
      setTimeout(() => (ok = false), 2500)
    } catch (err) {
      errors = message(err)
    }
  }

  async function autostart(on: boolean) {
    await act(async () => { loaded!.Autostart = await Service.SetAutostart(on) })
  }
  async function browse() {
    await act(async () => {
      const p = await Service.PickVault()
      if (p) v['obsidian.vault'] = p
    })
  }

  let cleaned = $state('')
  let confirmClean = $state<Confirm>()
  const summary = (r: Awaited<ReturnType<typeof Service.Cleanup>>, text: string) =>
    r.Audio || r.Sessions ? fill(text, { audio: r.Audio, sessions: r.Sessions, size: size(r.Bytes) }) : ''
  // Deleting is announced with what it would delete, and only then done.
  async function cleanup(dry: boolean) {
    await act(async () => {
      const values = { ...v }
      const would = summary(await Service.Cleanup(values, true), t.WouldFree)
      cleaned = would || t.CleanNothing
      if (dry || !would || !(await confirmClean!.ask())) return
      cleaned = summary(await Service.Cleanup(values, false), t.Freed) || t.CleanNothing
    })
  }
  const retention = ['sessions.keep_audio_days', 'sessions.keep_days', 'sessions.max_size_gb']
  const cleaning = $derived(retention.some((k) => Number(v[k]) > 0))
  function toggleCleaning(on: boolean) {
    cleaned = ''
    for (const k of retention) v[k] = '0'
    if (on) v['sessions.keep_audio_days'] = '30'
  }

  const sides = $derived([
    ['audio.mic_device', t.Mic, loaded?.Devices.Mics ?? [], loaded?.Devices.DefaultMic ?? '', ''],
    ['audio.loopback_device', t.Output, loaded?.Devices.Outputs ?? [], loaded?.Devices.DefaultOutput ?? '', t.OutputHint],
  ] as const)
  // A device that is unplugged stays listed while it is the one chosen.
  const devices = (chosen: string, names: string[], def: string) => [
    { value: '', label: t.DeviceDefault + (def ? ` (${def})` : '') },
    ...names.map((n) => ({ value: n, label: n })),
    ...(chosen && !names.includes(chosen) ? [{ value: chosen, label: `${chosen} (${t.DeviceMissing})` }] : []),
  ]
</script>

{#snippet text(key: string, label: string, hint = '', attrs: Record<string, unknown> = {})}
  <label><span>{label}</span><input bind:value={v[key]} {...attrs} />{#if hint}<small class="soft">{hint}</small>{/if}</label>
{/snippet}
{#snippet check(key: string, label: string)}
  <label class="check"><input type="checkbox" checked={v[key] === 'on'} onchange={(e) => (v[key] = e.currentTarget.checked ? 'on' : '')} />{label}</label>
{/snippet}
{#snippet list(key: string, label: string, options: string[][])}
  <Select {label} bind:value={() => v[key] ?? '', (x) => (v[key] = x)} options={options.map(([value, name]) => ({ value: value!, label: name ?? value! }))} />
{/snippet}

{#if loaded}
  <form onsubmit={save}>
    <div class="page">
      <section>
        <h2>{s.SecVault}</h2>
        <div class="fields">
          <label class="wide"><span>{s.Vault}</span>
            <span class="pair"><input bind:value={v['obsidian.vault']} /><button type="button" onclick={browse}>{s.Browse}</button></span></label>
          {@render text('obsidian.daily_folder', s.DailyFolder)}
          {@render text('obsidian.date_format', s.DateFormat, s.DateFormatHint)}
          {@render text('obsidian.heading', s.Heading)}
        </div>
      </section>

      <section>
        <h2>{s.SecNotes}</h2>
        <div class="fields">
          <ModelPick bind:model={v['claude.model']} bind:effort={v['claude.effort']} bind:style={v['claude.style']} />
          {@render text('claude.timeout', s.Timeout, s.DurationHint)}
        </div>
      </section>

      <section>
        <h2>{s.SecAudio}</h2>
        <div class="fields">
          {#each sides as [key, label, names, def, hint]}
            <Select {label} {hint} bind:value={() => v[key] ?? '', (x) => (v[key] = x)} options={devices(v[key] ?? '', names, def)} />
          {/each}
          {@render text('audio.auto_stop', s.AutoStop, s.DurationHint)}
          {@render text('audio.auto_stop_warning', s.AutoStopWarning, s.DurationHint)}
          {@render text('audio.silence_dbfs', s.SilenceDBFS, '', { inputmode: 'decimal' })}
        </div>
      </section>

      <section>
        <h2>{s.SecMeetings}</h2>
        <div class="fields">
          {@render check('meetings.detect', s.Detect)}
          {@render text('meetings.delay', s.Delay, s.DurationHint)}
          {@render check('meetings.detect_end', s.DetectEnd)}
          {@render text('meetings.end_delay', s.EndDelay, s.DurationHint)}
        </div>
      </section>

      <section>
        <h2>{s.SecTranscription}</h2>
        <div class="fields">
          {@render text('whisper.language', s.WhisperLanguage, s.WhisperLanguageHint)}
          {@render list('whisper.preset', s.Preset, [['fast'], ['balanced'], ['accurate']])}
          {@render list('whisper.backend', s.Backend, [['auto'], ['cuda'], ['cpu']])}
          {@render text('whisper.threads', s.Threads, s.ThreadsHint, { inputmode: 'numeric' })}
          <div class="wide"><button type="button" disabled={g.state.Phase !== 'idle'} onclick={() => act(Service.Setup)}>{t.InstallModels}</button></div>
        </div>
      </section>

      <section>
        <h2>{t.SecCleanup}</h2>
        <div class="fields">
          <p class="soft wide">{t.CleanupHint}</p>
          <label class="check wide"><input type="checkbox" checked={cleaning} onchange={(e) => toggleCleaning(e.currentTarget.checked)} />{t.CleanupOn}</label>
          {#if cleaning}
            {@render text('sessions.keep_audio_days', s.KeepAudioDays, s.ZeroNever, { inputmode: 'numeric' })}
            {@render text('sessions.keep_days', s.KeepDays, s.ZeroNever, { inputmode: 'numeric' })}
            {@render text('sessions.max_size_gb', t.MaxSize, t.MaxSizeHint, { inputmode: 'numeric' })}
            <div class="wide buttons">
              <button type="button" onclick={() => cleanup(true)}>{t.Preview}</button>
              <button type="button" class="danger" disabled={g.state.Phase !== 'idle'} onclick={() => cleanup(false)}>{t.CleanNow}</button>
            </div>
            {#if cleaned}<p class="wide" role="status">{cleaned}</p>{/if}
          {/if}
        </div>
      </section>

      <section>
        <h2>{s.SecInterface}</h2>
        <div class="fields">
          {#if loaded.Autostart.Supported}
            <label class="check wide"><input type="checkbox" checked={loaded.Autostart.Enabled && !loaded.Autostart.Blocked}
              onchange={(e) => autostart(e.currentTarget.checked)} />{t.Autostart}</label>
            {#if loaded.Autostart.Blocked}
              <p class="wide error">{t.AutostartBlocked} <button type="button" onclick={() => autostart(true)}>{t.AutostartUnblock}</button></p>
            {/if}
          {/if}
          {@render list('language', s.Language, [['auto', s.LanguageAuto], ['fr', 'Français'], ['en', 'English']])}
        </div>
      </section>

      <section>
        <h2>{s.SecUpdate}</h2>
        <div class="fields">
          <p class="wide">godio {g.boot.Version}</p>
          {@render check('update.check_on_start', s.CheckOnStart)}
          {@render check('update.prerelease', s.Prerelease)}
          <div class="wide buttons">
            <button type="button" disabled={g.state.Phase !== 'idle'} onclick={() => act(Service.Update)}>{t.UpdateNow}</button>
            <button type="button" onclick={() => act(Service.OpenConfig)}>{t.OpenConfig}</button>
          </div>
        </div>
      </section>
    </div>

    {#if dirty || errors || ok}
      <footer>
        {#if errors}<p class="error" role="alert"><strong>{s.ErrorsTitle}</strong><br />{errors}</p>
        {:else if dirty}<p>{t.Unsaved}</p>
        {:else}<p role="status">{s.Saved}</p>{/if}
        {#if dirty}
          <button type="button" onclick={() => { v = { ...saved }; errors = '' }}>{t.Revert}</button>
          <button class="main">{s.Save}</button>
        {/if}
      </footer>
    {/if}
  </form>
{/if}

<Confirm bind:this={confirmClean} title={t.CleanNow} body={cleaned} action={t.Delete} danger />

<style>
  form { flex: 1; min-height: 0; display: flex; flex-direction: column; }
  .page { flex: 1; overflow-y: auto; padding: 8px 28px 32px; }
  section { display: grid; grid-template-columns: 180px minmax(0, 640px); gap: 24px; padding: 22px 0; }
  section + section { border-top: 1px solid var(--line); }
  h2 { font-size: 15px; }
  .fields { display: grid; grid-template-columns: 1fr 1fr; gap: 16px 20px; align-items: start; }
  .fields :global(label:not(.check)) { display: grid; gap: 4px; }
  .wide { grid-column: 1 / -1; }
  .check { display: flex; align-items: center; gap: 8px; align-self: center; }
  .pair { display: flex; gap: 8px; }
  .pair input { flex: 1; }
  footer { display: flex; align-items: center; gap: 10px; padding: 12px 28px; background: var(--sheet); border-top: 1px solid var(--line); }
  footer p { flex: 1; white-space: pre-line; }
  @media (max-width: 820px) { section { grid-template-columns: 1fr; gap: 12px; } }
</style>
