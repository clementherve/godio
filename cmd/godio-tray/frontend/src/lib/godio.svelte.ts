// What godio is doing, kept up to date by its events, and the interface texts.
import { Events } from '@wailsio/runtime'
import { Service, type Boot, type Session, type State } from '../../bindings/github.com/clementherve/godio/internal/gui'

export { Service }
export type { Session, State }

export const g = $state({
  boot: undefined as unknown as Boot,
  state: undefined as unknown as State,
  view: 'recordings',
  query: '',
  sessions: [] as Session[],
  loaded: false,
  selected: '',
  error: '',
})

/** Error text of a failed call: Go's message, without the wrapping. */
export function message(e: unknown): string {
  const s = e instanceof Error ? e.message : String(e)
  try {
    return JSON.parse(s).message ?? s
  } catch {
    return s
  }
}

/** Runs an action and shows why it failed, if it did. */
export async function act(fn: () => Promise<unknown>): Promise<boolean> {
  g.error = ''
  try {
    await fn()
    return true
  } catch (e) {
    g.error = message(e)
    return false
  }
}

let asked = 0
export async function refresh() {
  const n = ++asked
  try {
    const list = await Service.Sessions(g.query)
    if (n !== asked) return // a later search has been sent
    g.sessions = list ?? []
    g.loaded = true
    if (g.selected && !g.query && !g.sessions.some((s) => s.ID === g.selected)) g.selected = ''
  } catch (e) {
    if (n === asked) g.error = message(e)
  }
}

async function loadBoot() {
  const b = await Service.Boot()
  g.boot = b
  g.state = b.State
  document.documentElement.lang = b.Lang
}

export async function boot() {
  await loadBoot()
  g.view = g.boot.View
  Events.On('godio:state', (e) => (g.state = e.data as State))
  Events.On('godio:sessions', refresh)
  Events.On('godio:config', loadBoot)
  Events.On('godio:show', (e) => (g.view = e.data as string))
  void refresh()
}
