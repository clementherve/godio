<script lang="ts">
  // The actions that do not fit on the line of a narrow window.
  let { label, items }: { label: string; items: { label: string; run: () => unknown; danger?: boolean; disabled?: boolean }[] } = $props()
  const id = $props.id()
  let button = $state<HTMLButtonElement>()
  let menu = $state<HTMLElement>()
  let place = $state('')
  function toggling(e: ToggleEvent) {
    if (e.newState !== 'open') return
    const r = button!.getBoundingClientRect()
    place = `top:${r.bottom + 4}px;right:${innerWidth - r.right}px`
  }
  const close = () => menu?.matches(':popover-open') && menu.hidePopover()
</script>

<svelte:window onscrollcapture={close} onresize={close} />

<button bind:this={button} type="button" popovertarget={id}>{label}</button>
<div bind:this={menu} {id} class="popup" popover="auto" style={place} onbeforetoggle={toggling}>
  {#each items as i}
    <button type="button" class={["option", { danger: i.danger }]} disabled={i.disabled} onclick={() => { close(); void i.run() }}>{i.label}</button>
  {/each}
</div>
