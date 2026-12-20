<script lang="ts">
  // Who spoke when. One lane per side, growing away from the line between
  // them; it doubles as the player's position bar.
  import { g, Service, type Session } from './godio.svelte'
  import { clock } from './format'

  let { session }: { session: Session } = $props()
  const t = $derived(g.boot.UI)

  const N = 240
  let me = $state<number[]>([])
  let them = $state<number[]>([])
  let hear = $state({ me: true, them: true })
  let player = $state<HTMLAudioElement>()
  let at = $state(0)
  let playing = $state(false)
  const height = (v: number) => 1 + v * 45
  const total = $derived(session.Seconds || 1)

  $effect(() => {
    void Service.Wave(session.ID, N).then((w) => {
      me = w.Me ?? []
      them = w.Them ?? []
    })
  })

  const src = $derived(
    `/audio/${session.ID}.wav?` + (['me', 'them'] as const).filter((s) => hear[s]).map((s) => `track=${s}`).join('&'),
  )

  // Changing what is heard loads another file: carry on from the same place.
  function toggle(side: 'me' | 'them') {
    const other = side === 'me' ? 'them' : 'me'
    if (hear[side] && !hear[other]) return
    const [pos, was] = [at, playing]
    hear[side] = !hear[side]
    player?.addEventListener('loadedmetadata', () => {
      player!.currentTime = pos
      if (was) void player!.play()
    }, { once: true })
  }

  const seek = (s: number) => {
    at = Math.min(Math.max(s, 0), total)
    if (player) player.currentTime = at
  }
  function drag(e: PointerEvent) {
    const el = e.currentTarget as HTMLElement
    if (e.type === 'pointerdown') el.setPointerCapture(e.pointerId)
    else if (!el.hasPointerCapture(e.pointerId)) return
    const r = el.getBoundingClientRect()
    seek(((e.clientX - r.left) / r.width) * total)
  }
  function keys(e: KeyboardEvent) {
    const step = { ArrowRight: 5, ArrowLeft: -5, PageUp: 60, PageDown: -60 }[e.key]
    if (step) seek(at + step)
    else if (e.key === ' ') void (playing ? player?.pause() : player?.play())
    else return
    e.preventDefault()
  }
</script>

<div class="wave">
  <div class="sides">
    {#each [['me', t.Me], ['them', t.Them]] as const as [side, label]}
      <button class="bare {side}" aria-pressed={hear[side]} onclick={() => toggle(side)}>{label}</button>
    {/each}
  </div>
  <div
    class="lanes" role="slider" tabindex="0" aria-label={t.Position}
    aria-valuemin="0" aria-valuemax={Math.round(total)} aria-valuenow={Math.round(at)} aria-valuetext={clock(at)}
    onpointerdown={drag} onpointermove={drag} onkeydown={keys}
  >
    <svg viewBox="0 0 {N} 100" preserveAspectRatio="none" aria-hidden="true">
      {#each [['me', me], ['them', them]] as const as [side, values]}
        <g class={[side, { muted: !hear[side] }]}>
          {#each values as v, i}
            <rect x={i + 0.15} width="0.7" y={side === 'me' ? 49 - height(v) : 51} height={height(v)} class={{ past: i / N < at / total }} />
          {/each}
        </g>
      {/each}
    </svg>
    <span class="cursor" style:left="{(at / total) * 100}%"></span>
  </div>
  <div class="play">
    <button onclick={() => (playing ? player?.pause() : player?.play())}>{playing ? t.Pause : t.Play}</button>
    <span class="soft">{clock(at)} / {clock(total)}</span>
  </div>
  <audio
    bind:this={player} {src} preload="none"
    onplay={() => (playing = true)} onpause={() => (playing = false)}
    ontimeupdate={() => player && !player.seeking && player.readyState && (at = player.currentTime)}
  ></audio>
</div>

<style>
  .wave { display: grid; grid-template-columns: auto 1fr; gap: 8px 12px; }
  .sides { display: grid; grid-template-rows: 1fr 1fr; }
  .sides button { text-align: right; padding: 2px 6px; font-weight: 600; opacity: 0.45; text-decoration: line-through; }
  .sides button[aria-pressed='true'] { opacity: 1; text-decoration: none; }
  .me { color: var(--me); fill: var(--me); }
  .them { color: var(--them); fill: var(--them); }
  .lanes { position: relative; height: 104px; cursor: pointer; touch-action: none; border-radius: 4px; }
  svg { width: 100%; height: 100%; display: block; }
  rect { opacity: 0.45; }
  rect.past { opacity: 1; }
  .muted rect { fill: var(--line); opacity: 1; }
  .cursor { position: absolute; inset-block: 0; width: 2px; margin-left: -1px; background: var(--ink); }
  .play { grid-column: 2; display: flex; align-items: center; gap: 12px; font-variant-numeric: tabular-nums; }
</style>
