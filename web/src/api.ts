// Shared between the display and control pages: the state document the
// server pushes, and the helpers to receive and change it.

export interface Scene {
  id: string
  label: string
  widgets: string[]
}

export interface Override {
  scene: string
  source?: string
  expiresAt?: string
}

export interface MenuItem {
  name: string
  note?: string
}

export interface MenuSection {
  heading: string
  items: MenuItem[]
}

export interface Theme {
  id: string
  label: string
}

export interface Menu {
  title: string
  text: string
  theme: string
  /** Remote URLs or /media/ paths of uploaded images. */
  images: string[]
  sections: MenuSection[]
}

export interface WeatherDay {
  date: string
  high: number
  low: number
  precip: number | null
  label: string
  icon: string
}

export interface Weather {
  units: string
  current: { temp: number; feelsLike: number; label: string; icon: string }
  days: WeatherDay[]
  fetchedAt: string
}

export interface State {
  build: string
  immichFrameUrl: string
  scenes: Scene[]
  menuThemes: Theme[]
  scene: string
  base: string
  override: Override | null
  menu: Menu
  weather: Weather | null
}

const RETRY_MS = 5000

/**
 * Subscribes to the server's state stream. The full state arrives on connect
 * and after every change, so a reconnect always recovers. If the server's
 * build changes, the page reloads itself to pick up new assets.
 */
export function subscribe(onState: (s: State) => void, onConnection: (connected: boolean) => void): void {
  let build: string | null = null

  const connect = () => {
    const es = new EventSource('/api/events')
    es.addEventListener('open', () => onConnection(true))
    es.addEventListener('state', (e) => {
      const state = JSON.parse((e as MessageEvent).data) as State
      if (build !== null && state.build !== build) {
        location.reload()
        return
      }
      build = state.build
      onState(state)
    })
    es.addEventListener('error', () => {
      onConnection(false)
      // The browser retries by itself unless it gave up (e.g. on an HTTP
      // error while the server restarts); then we have to start over.
      if (es.readyState === EventSource.CLOSED) {
        setTimeout(connect, RETRY_MS)
      }
    })
  }
  connect()
}

/** Calls a mutating endpoint and returns the resulting state. */
export async function send(method: 'PUT' | 'DELETE', path: string, body?: unknown): Promise<State> {
  const res = await fetch(path, {
    method,
    headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  const data = await res.json().catch(() => null)
  if (!res.ok) {
    throw new Error((data && data.error) || `Request failed (${res.status})`)
  }
  return data as State
}
