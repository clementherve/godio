<script lang="ts">
  // A drop-down drawn by the page, so it looks the same on every system. It
  // follows the ARIA "select-only combobox" pattern: focus stays on the button.
  type Option = { value: string; label: string }
  let { label, hint = '', value = $bindable(), options }: { label: string; hint?: string; value: string; options: Option[] } = $props()

  const id = $props.id()
  let button = $state<HTMLButtonElement>()
  let list = $state<HTMLElement>()
  let open = $state(false)
  let active = $state(0)
  let place = $state('')
  const current = $derived(options.findIndex((o) => o.value === value))

  // The list lives in the top layer, out of reach of any scrolling parent and
  // above a modal dialog, so it is placed by hand.
  function toggling(e: ToggleEvent) {
    open = e.newState === 'open'
    if (!open) return
    active = Math.max(current, 0)
    const r = button!.getBoundingClientRect()
    const [below, above] = [innerHeight - r.bottom - 12, r.top - 12]
    const up = below < Math.min(options.length * 32 + 10, 260) && above > below
    place = `left:${r.left}px;width:${r.width}px;max-height:${Math.min(up ? above : below, 320)}px;` +
      (up ? `bottom:${innerHeight - r.top + 4}px` : `top:${r.bottom + 4}px`)
  }
  $effect(() => {
    if (open) list!.children[active]?.scrollIntoView({ block: 'nearest' })
  })

  function choose(i: number) {
    if (options[i]) value = options[i].value
    list!.hidePopover()
  }

  let typed = ''
  let typing: ReturnType<typeof setTimeout>
  function find(key: string) {
    clearTimeout(typing)
    typing = setTimeout(() => (typed = ''), 600)
    typed += key.toLowerCase()
    const i = options.findIndex((o) => o.label.toLowerCase().startsWith(typed))
    if (i >= 0) active = i
  }

  function keys(e: KeyboardEvent) {
    if (e.ctrlKey || e.metaKey || e.altKey) return
    const last = options.length - 1
    const to = { ArrowDown: Math.min(active + 1, last), ArrowUp: Math.max(active - 1, 0), Home: 0, End: last }[e.key]
    if (!open) {
      if (to === undefined) return // Enter and Space click the button
      list!.showPopover()
    } else if (to !== undefined) active = to
    else if (e.key === 'Enter' || (e.key === ' ' && !typed)) choose(active)
    else if (e.key === 'Escape') list!.hidePopover()
    else if (e.key === 'Tab') return choose(active)
    else if (e.key.length === 1) find(e.key)
    else return
    e.preventDefault()
  }
  function moved(e: Event) {
    if (open && e.target !== list) list!.hidePopover()
  }
</script>

<svelte:window onscrollcapture={moved} onresize={moved} />

<div class="field">
  <span id="{id}-label">{label}</span>
  <button
    bind:this={button} type="button" class="select" role="combobox" popovertarget="{id}-list"
    aria-haspopup="listbox" aria-expanded={open} aria-controls="{id}-list" aria-labelledby="{id}-label"
    aria-describedby={hint ? `${id}-hint` : undefined} aria-activedescendant={open ? `${id}-${active}` : undefined}
    onkeydown={keys}
  >
    <span class="value">{options[current]?.label ?? value}</span>
    <svg viewBox="0 0 10 6" aria-hidden="true"><path d="M1 1l4 4 4-4" /></svg>
  </button>
  {#if hint}<small class="soft" id="{id}-hint">{hint}</small>{/if}
  <div bind:this={list} id="{id}-list" class="popup" popover="auto" role="listbox" tabindex="-1" aria-labelledby="{id}-label" style={place} onbeforetoggle={toggling}>
    {#each options as o, i (o.value)}
      <!-- The keyboard is handled by the button, which keeps the focus. -->
      <!-- svelte-ignore a11y_click_events_have_key_events -->
      <div id="{id}-{i}" role="option" tabindex="-1" class={["option", { active: i === active }]} aria-selected={i === current}
        onpointermove={() => (active = i)} onpointerdown={(e) => e.preventDefault()} onclick={() => choose(i)}>{o.label}</div>
    {/each}
  </div>
</div>

<style>
  .select { display: flex; align-items: center; gap: 8px; width: 100%; text-align: left; padding: 5px 9px; }
  .value { flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  svg { width: 10px; flex: none; fill: none; stroke: var(--soft); stroke-width: 1.5; stroke-linecap: round; stroke-linejoin: round; }
</style>
