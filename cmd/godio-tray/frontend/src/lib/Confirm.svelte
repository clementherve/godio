<script lang="ts">
  import { g } from './godio.svelte'

  let { title, body, action, danger = false }: { title: string; body: string; action: string; danger?: boolean } = $props()
  let el = $state<HTMLDialogElement>()
  let done: (ok: boolean) => void

  /** Asks, and resolves to whether the answer was yes. */
  export function ask(): Promise<boolean> {
    el!.returnValue = ''
    el!.showModal()
    return new Promise((r) => (done = r))
  }
</script>

<dialog bind:this={el} onclose={() => done(el!.returnValue === 'yes')}>
  <form method="dialog">
    <h2>{title}</h2>
    <p>{body}</p>
    <div class="buttons">
      <button value="">{g.boot.UI.Cancel}</button>
      <button value="yes" class={["main", { danger }]}>{action}</button>
    </div>
  </form>
</dialog>
