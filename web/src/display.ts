import { subscribe } from './api'
import type { Menu, State, Weather } from './api'
import { icon } from './icons'

const stage = document.getElementById('stage') as HTMLElement
const frame = document.getElementById('photos-frame') as HTMLIFrameElement
const menuEl = document.getElementById('menu') as HTMLElement
const menuGallery = document.getElementById('menu-gallery') as HTMLElement
const menuBody = document.getElementById('menu-body') as HTMLElement
const menuContent = document.getElementById('menu-content') as HTMLElement
const weatherEl = document.getElementById('weather') as HTMLElement
const offline = document.getElementById('offline') as HTMLElement

const WEEKDAYS = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat']

function el(tag: string, className: string, text?: string): HTMLElement {
  const node = document.createElement(tag)
  node.className = className
  if (text !== undefined) node.textContent = text
  return node
}

// The iframe stays mounted across scene changes (scenes only hide or resize
// it), so the slideshow never restarts. Its src is set once.
let frameUrl = ''
function renderPhotos(url: string): void {
  if (url && url !== frameUrl) {
    frameUrl = url
    frame.src = url
  }
}

// The gallery's layout depends on how many images it holds, so an image
// that fails to load is dropped and the rest are laid out again.
function layoutGallery(): void {
  const count = menuGallery.children.length
  menuGallery.dataset.count = String(count)
  menuGallery.hidden = count === 0
  fitMenu()
}

function renderGallery(images: string[]): void {
  menuGallery.textContent = ''
  for (const src of images) {
    const shot = el('div', 'shot')
    const img = document.createElement('img')
    img.alt = ''
    // Some image hosts refuse requests that name another site as referrer.
    img.referrerPolicy = 'no-referrer'
    img.addEventListener('error', () => {
      if (shot.parentNode) {
        shot.parentNode.removeChild(shot)
        layoutGallery()
      }
    })
    img.src = src
    shot.appendChild(img)
    menuGallery.appendChild(shot)
  }
  layoutGallery()
}

// Weather updates push the whole state; re-rendering an unchanged menu
// would reload its images for nothing.
let renderedMenu = ''
function renderMenu(menu: Menu): void {
  const key = JSON.stringify(menu)
  if (key === renderedMenu) return
  renderedMenu = key

  menuEl.dataset.theme = menu.theme
  menuContent.textContent = ''
  if (menu.title) menuContent.appendChild(el('h1', 'menu-title', menu.title))
  const sections = el('div', 'menu-sections')
  for (const section of menu.sections) {
    const block = el('div', 'menu-section')
    if (section.heading) block.appendChild(el('h2', 'menu-heading', section.heading))
    for (const item of section.items) {
      const row = el('div', 'menu-item')
      row.appendChild(el('div', 'menu-name', item.name))
      if (item.note) row.appendChild(el('div', 'menu-note', item.note))
      block.appendChild(row)
    }
    sections.appendChild(block)
  }
  menuContent.appendChild(sections)
  if (menu.sections.length === 0) {
    menuContent.appendChild(el('p', 'menu-empty', 'Nothing on the menu yet'))
  }
  renderGallery(menu.images)
}

// Makes the menu text fit its tile, so a long menu is never cut off. In
// order: shrink it a little, flow it into two columns, give it some of the
// gallery's space, then shrink further. Below the floor it clips.
function fitMenu(): void {
  menuEl.classList.remove('two-col', 'compact')
  menuEl.style.setProperty('--scale', '1')
  if (menuBody.clientHeight === 0) return // hidden in this scene
  if (shrinkMenuTo(0.75)) return
  menuEl.classList.add('two-col')
  if (shrinkMenuTo(0.75)) return
  menuEl.classList.add('compact')
  shrinkMenuTo(0.5)
}

/** Lowers the text scale from 1 until the menu fits; false if it never does. */
function shrinkMenuTo(floor: number): boolean {
  const fits = () => menuBody.scrollHeight <= menuBody.clientHeight
  let scale = 1
  menuEl.style.setProperty('--scale', '1')
  while (!fits() && scale > floor + 0.001) {
    scale -= 0.05
    menuEl.style.setProperty('--scale', scale.toFixed(2))
  }
  return fits()
}

function degrees(n: number): string {
  return `${Math.round(n)}°`
}

function weekday(date: string): string {
  const [y, m, d] = date.split('-').map(Number)
  return WEEKDAYS[new Date(y, m - 1, d).getDay()]
}

function renderWeather(weather: Weather | null): void {
  weatherEl.textContent = ''
  if (!weather) {
    weatherEl.appendChild(el('p', 'weather-empty', 'Weather unavailable'))
    return
  }
  const today = weather.days[0]

  const now = el('div', 'weather-now')
  const nowIcon = el('div', 'weather-now-icon')
  nowIcon.innerHTML = icon(weather.current.icon)
  now.appendChild(nowIcon)
  now.appendChild(el('div', 'weather-temp', degrees(weather.current.temp)))
  const detail = el('div', 'weather-detail')
  detail.appendChild(el('div', 'weather-label', weather.current.label))
  if (today) {
    detail.appendChild(el('div', 'weather-range', `High ${degrees(today.high)} · Low ${degrees(today.low)}`))
  }
  now.appendChild(detail)
  weatherEl.appendChild(now)

  const days = el('div', 'weather-days')
  for (const day of weather.days.slice(1, 4)) {
    const cell = el('div', 'weather-day')
    cell.appendChild(el('div', 'weather-day-name', weekday(day.date)))
    const dayIcon = el('div', 'weather-day-icon')
    dayIcon.innerHTML = icon(day.icon)
    cell.appendChild(dayIcon)
    cell.appendChild(el('div', 'weather-day-temps', `${degrees(day.high)} / ${degrees(day.low)}`))
    cell.appendChild(el('div', 'weather-day-precip', day.precip === null ? '' : `${day.precip}% rain`))
    days.appendChild(cell)
  }
  weatherEl.appendChild(days)
}

function render(state: State): void {
  stage.dataset.scene = state.scene
  renderPhotos(state.immichFrameUrl)
  renderMenu(state.menu)
  renderWeather(state.weather)
  fitMenu()
}

// Only flag a lost connection if it stays lost; brief blips aren't worth a
// mark on the wall. The last known state stays on screen either way.
let offlineTimer: number | undefined
function setConnected(connected: boolean): void {
  if (connected) {
    clearTimeout(offlineTimer)
    offlineTimer = undefined
    offline.hidden = true
  } else if (offlineTimer === undefined) {
    offlineTimer = window.setTimeout(() => {
      offline.hidden = false
    }, 30000)
  }
}

window.addEventListener('resize', fitMenu)
// A theme's fonts load the first time it is used, and change the text's size
// when they arrive.
const fontSet = (document as Document & { fonts?: EventTarget }).fonts
if (fontSet) fontSet.addEventListener('loadingdone', fitMenu)
subscribe(render, setConnected)
