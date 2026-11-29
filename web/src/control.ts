import { send, subscribe } from './api'
import type { State } from './api'
import { createPhotosPanel } from './photos'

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
const themesEl = byId('themes')
const imagesEl = byId('images')
const imagesHint = byId('images-hint')
const imageUrlForm = byId<HTMLFormElement>('image-url-form')
const imageUrl = byId<HTMLInputElement>('image-url')
const imageUpload = byId('image-upload')
const imageFile = byId<HTMLInputElement>('image-file')
const imageUploadLabel = byId('image-upload-label')
const errorEl = byId('error')

const MAX_IMAGES = 6
// Uploads are shrunk to this before sending: plenty for the display, and it
// keeps phone photos to a few hundred KB.
const UPLOAD_MAX_EDGE = 1600

// Background and accent of each menu theme, for the picker's swatches.
const THEME_SWATCH: Record<string, [string, string]> = {
  classic: ['#0e0f11', '#e9b96e'],
  bistro: ['#f3ead6', '#8a2c22'],
  noir: ['#0a0a0b', '#c8a45a'],
  chalkboard: ['#22302c', '#f3d568'],
  diner: ['#fbf2dc', '#d4372c'],
}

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

const PAGES = ['display', 'photos', 'menu']

/** Shows one page of settings. The address remembers which, across reloads. */
function showPage(id: string): void {
  if (PAGES.indexOf(id) === -1) id = PAGES[0]
  for (const page of Array.from(document.querySelectorAll<HTMLElement>('.page'))) {
    page.hidden = page.dataset.page !== id
  }
  for (const tab of Array.from(document.querySelectorAll<HTMLElement>('#pages button'))) {
    const on = tab.dataset.page === id
    tab.classList.toggle('active', on)
    tab.setAttribute('aria-selected', String(on))
  }
}

function render(state: State): void {
  current = state
  photosPanel.render(state)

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

  themesEl.textContent = ''
  for (const theme of state.menuThemes) {
    const button = document.createElement('button')
    button.type = 'button'
    if (theme.id === state.menu.theme) button.className = 'active'
    const colors = THEME_SWATCH[theme.id]
    if (colors) {
      const swatch = document.createElement('span')
      swatch.className = 'swatch'
      swatch.style.background = colors[0]
      swatch.style.borderColor = colors[1]
      button.appendChild(swatch)
    }
    button.appendChild(document.createTextNode(theme.label))
    button.addEventListener('click', () => {
      run(() => send('PUT', '/api/widgets/menu', { theme: theme.id }))
    })
    themesEl.appendChild(button)
  }

  const images = state.menu.images
  imagesEl.textContent = ''
  images.forEach((src, index) => {
    const tile = document.createElement('div')
    tile.className = 'image'
    const img = document.createElement('img')
    img.alt = `Menu image ${index + 1}`
    img.referrerPolicy = 'no-referrer'
    img.src = src
    const remove = document.createElement('button')
    remove.type = 'button'
    remove.textContent = 'Remove'
    remove.addEventListener('click', () => {
      setImages(images.filter((_, i) => i !== index))
    })
    tile.appendChild(img)
    tile.appendChild(remove)
    imagesEl.appendChild(tile)
  })
  const full = images.length >= MAX_IMAGES
  imagesHint.textContent =
    images.length === 0
      ? `Add up to ${MAX_IMAGES} images by address or from your photos.`
      : `${images.length} of ${MAX_IMAGES}. With three or more, the first is shown largest.`
  imageUrlForm.hidden = full
  imageUpload.hidden = full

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
    showError(err instanceof TypeError ? "Couldn't reach the display server." : (err as Error).message)
    return false
  }
}

const photosPanel = createPhotosPanel(run)

function setImages(images: string[]): Promise<boolean> {
  return run(() => send('PUT', '/api/widgets/menu', { images }))
}

function showError(message: string): void {
  errorEl.textContent = message
  errorEl.hidden = false
  errorEl.scrollIntoView({ block: 'nearest' })
}

/** Reads a photo, shrinks it and returns it as a JPEG data URI. */
function shrink(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const url = URL.createObjectURL(file)
    const img = new Image()
    img.onload = () => {
      URL.revokeObjectURL(url)
      const scale = Math.min(1, UPLOAD_MAX_EDGE / Math.max(img.naturalWidth, img.naturalHeight))
      const canvas = document.createElement('canvas')
      canvas.width = Math.round(img.naturalWidth * scale)
      canvas.height = Math.round(img.naturalHeight * scale)
      const ctx = canvas.getContext('2d')
      if (!ctx) {
        reject(new Error("This browser can't prepare the photo."))
        return
      }
      // JPEG has no transparency; put transparent images on white.
      ctx.fillStyle = '#fff'
      ctx.fillRect(0, 0, canvas.width, canvas.height)
      ctx.drawImage(img, 0, 0, canvas.width, canvas.height)
      resolve(canvas.toDataURL('image/jpeg', 0.85))
    }
    img.onerror = () => {
      URL.revokeObjectURL(url)
      reject(new Error(`"${file.name}" isn't an image this browser can read.`))
    }
    img.src = url
  })
}

imageUrlForm.addEventListener('submit', async (e) => {
  e.preventDefault()
  if (!current) return
  const ok = await setImages(current.menu.images.concat(imageUrl.value.trim()))
  if (ok) imageUrl.value = ''
})

imageFile.addEventListener('change', async () => {
  const files = Array.from(imageFile.files || [])
  imageFile.value = '' // so picking the same photo again fires a change
  if (!current || files.length === 0) return
  const room = MAX_IMAGES - current.menu.images.length
  imageUploadLabel.textContent = 'Uploading…'
  try {
    const added = await Promise.all(files.slice(0, room).map(shrink))
    const ok = await setImages(current.menu.images.concat(added))
    if (ok && files.length > room) {
      showError(`Only ${room} more ${room === 1 ? 'image fits' : 'images fit'}; the rest were skipped.`)
    }
  } catch (err) {
    showError((err as Error).message)
  } finally {
    imageUploadLabel.textContent = 'Upload photos'
  }
})

for (const tab of Array.from(document.querySelectorAll<HTMLElement>('#pages button'))) {
  tab.addEventListener('click', () => {
    errorEl.hidden = true
    history.replaceState(null, '', `#${tab.dataset.page}`)
    showPage(tab.dataset.page || '')
  })
}
showPage(location.hash.slice(1))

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
