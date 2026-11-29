import { send, subscribe } from './api'
import type { State } from './api'

function byId<T extends HTMLElement>(id: string): T {
  return document.getElementById(id) as T
}

const statusEl = byId('status')
const nowEl = byId('now')
const clearBtn = byId<HTMLButtonElement>('clear')
const ttlSelect = byId<HTMLSelectElement>('ttl')
const scenesEl = byId('scenes')
const baseSelect = byId<HTMLSelectElement>('base')
const menuForm = byId<HTMLFormElement>('menu-form')
const menuTitle = byId<HTMLInputElement>('menu-title')
const menuText = byId<HTMLTextAreaElement>('menu-text')
const menuSave = byId<HTMLButtonElement>('menu-save')
const menuRevert = byId<HTMLButtonElement>('menu-revert')
const errorEl = byId('error')

let current: State | null = null
// The menu as last received from the server, to tell unsaved edits apart.
let savedTitle = ''
let savedText = ''

function sceneLabel(state: State, id: string): string {
  const scene = state.scenes.find((s) => s.id === id)
  return scene ? scene.label : id
}

function formatTime(iso: string): string {
  const date = new Date(iso)
  const time = date.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' })
  const sameDay = date.toDateString() === new Date().toDateString()
  return sameDay ? time : `${date.toLocaleDateString([], { weekday: 'short' })} ${time}`
}

function menuDirty(): boolean {
  return menuTitle.value !== savedTitle || menuText.value !== savedText
}

function updateMenuButtons(): void {
  const dirty = menuDirty()
  menuSave.disabled = !dirty
  menuRevert.disabled = !dirty
}

function render(state: State): void {
  current = state

  let detail = 'default scene'
  if (state.override) {
    detail = state.override.expiresAt ? `until ${formatTime(state.override.expiresAt)}` : 'until changed'
  }
  nowEl.textContent = `${sceneLabel(state, state.scene)} — ${detail}`
  clearBtn.hidden = !state.override
  clearBtn.textContent = `Back to default (${sceneLabel(state, state.base)})`

  scenesEl.textContent = ''
  for (const scene of state.scenes) {
    const button = document.createElement('button')
    button.type = 'button'
    button.textContent = scene.label
    if (scene.id === state.scene) button.className = 'active'
    button.addEventListener('click', () => {
      run(() => send('PUT', '/api/scene', { scene: scene.id, ttl: Number(ttlSelect.value), source: 'control' }))
    })
    scenesEl.appendChild(button)
  }

  baseSelect.textContent = ''
  for (const scene of state.scenes) {
    const option = document.createElement('option')
    option.value = scene.id
    option.textContent = scene.label
    baseSelect.appendChild(option)
  }
  baseSelect.value = state.base

  // Don't overwrite a menu someone is in the middle of editing.
  const dirty = menuDirty()
  savedTitle = state.menu.title
  savedText = state.menu.text
  if (!dirty) {
    menuTitle.value = savedTitle
    menuText.value = savedText
  }
  updateMenuButtons()
}

/** Runs a change against the server, showing the result or the error. */
async function run(change: () => Promise<State>): Promise<boolean> {
  errorEl.hidden = true
  try {
    render(await change())
    return true
  } catch (err) {
    errorEl.textContent = err instanceof TypeError ? "Couldn't reach the display server." : (err as Error).message
    errorEl.hidden = false
    return false
  }
}

clearBtn.addEventListener('click', () => {
  run(() => send('DELETE', '/api/scene'))
})

baseSelect.addEventListener('change', () => {
  run(() => send('PUT', '/api/scene/base', { scene: baseSelect.value }))
})

menuTitle.addEventListener('input', updateMenuButtons)
menuText.addEventListener('input', updateMenuButtons)

menuRevert.addEventListener('click', () => {
  menuTitle.value = savedTitle
  menuText.value = savedText
  updateMenuButtons()
})

menuForm.addEventListener('submit', async (e) => {
  e.preventDefault()
  const title = menuTitle.value
  const text = menuText.value
  menuSave.disabled = true
  // Mark the submitted values as saved first, so the response re-fills the
  // fields with what the server stored (it trims the title).
  const before = { title: savedTitle, text: savedText }
  savedTitle = title
  savedText = text
  const ok = await run(() => send('PUT', '/api/widgets/menu', { title, text }))
  if (!ok) {
    savedTitle = before.title
    savedText = before.text
    updateMenuButtons()
  }
})

subscribe(
  (state) => render(state),
  (connected) => {
    statusEl.textContent = connected ? 'Connected' : 'Reconnecting…'
    statusEl.className = connected ? 'status ok' : 'status'
  },
)

// Keeps "until 6:30 PM" honest if the tab sits open past an expiry and the
// stream was asleep (phones suspend background tabs).
document.addEventListener('visibilitychange', () => {
  if (!document.hidden && current) {
    fetch('/api/state')
      .then((res) => res.json())
      .then((state: State) => render(state))
      .catch(() => undefined)
  }
})
