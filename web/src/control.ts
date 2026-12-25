import { load, send, subscribe } from './api'
import type { State } from './api'
import { createPhotosPanel } from './photos'

function byId<T extends HTMLElement>(id: string): T {
  return document.getElementById(id) as T
}

const statusEl = byId('status')
const statusText = byId('status-text')
const nowEl = byId('now')
const nowDetail = byId('now-detail')
const nowDiagram = byId('now-diagram')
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
const imageFile = byId<HTMLInputElement>('image-file')
const imageUploadLabel = byId('image-upload-label')
const natureNotice = byId('nature-notice')
const natureSubject = byId<HTMLSelectElement>('nature-subject')
const natureSeconds = byId<HTMLSelectElement>('nature-seconds')
const natureClock = byId<HTMLButtonElement>('nature-clock')
const webNotice = byId('web-notice')
const webForm = byId<HTMLFormElement>('web-form')
const webUrl = byId<HTMLInputElement>('web-url')
const webShow = byId<HTMLButtonElement>('web-show')
const webHide = byId<HTMLButtonElement>('web-hide')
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

/** Draws a scene as a small portrait screen with its widgets stacked. */
function drawScene(target: HTMLElement, state: State, id: string): void {
  target.textContent = ''
  const scene = state.scenes.find((s) => s.id === id)
  for (const widget of scene ? scene.widgets : []) {
    const block = document.createElement('span')
    block.className = `d-${widget}`
    target.appendChild(block)
  }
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

const PAGES = ['display', 'photos', 'nature', 'web', 'menu']

/** Shows one page of settings. The address remembers which, across reloads. */
function showPage(id: string): void {
  if (PAGES.indexOf(id) === -1) id = PAGES[0]
  for (const page of Array.from(document.querySelectorAll<HTMLElement>('.page'))) {
    page.hidden = page.dataset.page !== id
  }
  if (id === 'nature') checkNature()
  if (id === 'web') checkWeb()
  for (const tab of Array.from(document.querySelectorAll<HTMLElement>('#pages button'))) {
    const on = tab.dataset.page === id
    tab.classList.toggle('active', on)
    if (on) tab.setAttribute('aria-current', 'page')
    else tab.removeAttribute('aria-current')
  }
}

/** Says on the Nature page why there would be no photos, if that's so. */
async function checkNature(): Promise<void> {
  let problem = ''
  try {
    await load('/api/widgets/nature/photos')
  } catch (err) {
    problem = (err as Error).message
  }
  natureNotice.textContent = `No nature photos right now: ${problem}. The Nature scenes show your Immich photos until this is fixed.`
  natureNotice.hidden = problem === ''
}

/** Warns on the Website page if the current site won't work in a frame. */
async function checkWeb(): Promise<void> {
  webNotice.hidden = true
  const result = await load<{ url: string; problem: string }>('/api/widgets/web/check').catch(() => null)
  // The site may have been changed while this was being checked.
  if (!result || (current && result.url !== current.web.url)) return
  webNotice.textContent = result.problem
  webNotice.hidden = result.problem === ''
}

function updateWebButton(): void {
  const onScreen = current !== null && current.scene === 'web'
  const same = current !== null && webUrl.value.trim() === current.web.url
  webShow.textContent = onScreen && same ? 'Reload from the start' : 'Show on display'
  webShow.disabled = webUrl.value.trim() === ''
}

let savedWebUrl = ''
function renderWeb(state: State): void {
  // Leave an address someone is typing alone.
  if (webUrl.value === savedWebUrl) webUrl.value = state.web.url
  savedWebUrl = state.web.url
  webHide.hidden = state.scene !== 'web' || !state.override
  updateWebButton()
}

function renderNature(state: State): void {
  natureSubject.textContent = ''
  for (const subject of state.natureSubjects) {
    natureSubject.appendChild(new Option(subject.label, subject.id))
  }
  natureSubject.value = state.nature.subject
  // The API takes any duration, so the current one may not be in the list.
  const seconds = String(state.nature.seconds)
  if (!Array.from(natureSeconds.options).some((o) => o.value === seconds)) {
    natureSeconds.appendChild(new Option(`${seconds} seconds`, seconds))
  }
  natureSeconds.value = seconds
  natureClock.setAttribute('aria-checked', String(state.nature.clock))
}

function render(state: State): void {
  current = state
  photosPanel.render(state)
  renderNature(state)
  renderWeb(state)

  let detail = 'This is the default scene.'
  if (state.override) {
    detail = state.override.expiresAt
      ? `Until ${formatTime(state.override.expiresAt)}, then ${sceneLabel(state, state.base)}.`
      : 'Until you change it.'
  }
  nowEl.textContent = sceneLabel(state, state.scene)
  nowDetail.textContent = detail
  drawScene(nowDiagram, state, state.scene)
  clearBtn.hidden = !state.override
  clearBtn.textContent = `Go back to ${sceneLabel(state, state.base)}`

  scenesEl.textContent = ''
  for (const scene of state.scenes) {
    const active = scene.id === state.scene
    const button = document.createElement('button')
    button.type = 'button'
    button.className = active ? 'scene active' : 'scene'
    button.setAttribute('aria-pressed', String(active))
    const diagram = document.createElement('span')
    diagram.className = 'diagram'
    drawScene(diagram, state, scene.id)
    const text = document.createElement('span')
    const name = document.createElement('span')
    name.className = 'scene-name'
    name.textContent = scene.label
    text.appendChild(name)
    if (active) {
      const note = document.createElement('span')
      note.className = 'scene-state'
      note.textContent = 'On screen'
      text.appendChild(note)
    }
    button.appendChild(diagram)
    button.appendChild(text)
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
    const active = theme.id === state.menu.theme
    button.className = active ? 'theme active' : 'theme'
    button.setAttribute('aria-pressed', String(active))
    const [paper, ink] = THEME_SWATCH[theme.id] || ['#222', '#fff']
    const preview = document.createElement('span')
    preview.className = 'theme-preview'
    preview.style.background = paper
    preview.style.color = ink
    for (let line = 0; line < 4; line++) preview.appendChild(document.createElement('i'))
    const name = document.createElement('span')
    name.className = 'theme-name'
    name.textContent = theme.label
    button.appendChild(preview)
    button.appendChild(name)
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
    remove.textContent = '×'
    remove.setAttribute('aria-label', `Remove image ${index + 1}`)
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
      ? `Up to ${MAX_IMAGES}`
      : `${images.length} of ${MAX_IMAGES}${images.length > 2 ? ', the first is shown largest' : ''}`
  const adder = imageUrlForm.parentElement as HTMLElement
  adder.hidden = full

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
    window.scrollTo(0, 0)
  })
}
showPage(location.hash.slice(1))

clearBtn.addEventListener('click', () => {
  run(() => send('DELETE', '/api/scene'))
})

natureSubject.addEventListener('change', async () => {
  if (await run(() => send('PUT', '/api/widgets/nature', { subject: natureSubject.value }))) checkNature()
})

natureSeconds.addEventListener('change', () => {
  run(() => send('PUT', '/api/widgets/nature', { seconds: Number(natureSeconds.value) }))
})

natureClock.addEventListener('click', () => {
  const clock = natureClock.getAttribute('aria-checked') !== 'true'
  run(() => send('PUT', '/api/widgets/nature', { clock }))
})

webUrl.addEventListener('input', updateWebButton)

webForm.addEventListener('submit', async (e) => {
  e.preventDefault()
  const url = webUrl.value.trim()
  // Count it as saved, so the box is refilled with what the server stored.
  savedWebUrl = webUrl.value
  if (!(await run(() => send('PUT', '/api/widgets/web', { url })))) return
  checkWeb()
  if (current && current.scene !== 'web') {
    run(() => send('PUT', '/api/scene', { scene: 'web', ttl: 0, source: 'control' }))
  }
})

webHide.addEventListener('click', () => {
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
    statusText.textContent = connected ? 'Connected' : 'Reconnecting…'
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
