import { subscribe } from './api'
import type { Menu, State, Weather } from './api'
import { icon } from './icons'

const stage = document.getElementById('stage') as HTMLElement
const frame = document.getElementById('photos-frame') as HTMLIFrameElement
const menuEl = document.getElementById('menu') as HTMLElement
const menuBody = document.getElementById('menu-body') as HTMLElement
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

function renderMenu(menu: Menu): void {
  menuBody.textContent = ''
  if (menu.title) menuBody.appendChild(el('h1', 'menu-title', menu.title))
  for (const section of menu.sections) {
    const block = el('div', 'menu-section')
    if (section.heading) block.appendChild(el('h2', 'menu-heading', section.heading))
    for (const item of section.items) {
      const row = el('div', 'menu-item')
      row.appendChild(el('div', 'menu-name', item.name))
      if (item.note) row.appendChild(el('div', 'menu-note', item.note))
      block.appendChild(row)
    }
    menuBody.appendChild(block)
  }
  if (menu.sections.length === 0) {
    menuBody.appendChild(el('p', 'menu-empty', 'Nothing on the menu yet'))
  }
}

// Shrinks the menu text until it fits its tile, so a long menu gets smaller
// instead of being cut off. Below the floor it clips.
function fitMenu(): void {
  let scale = 1
  menuEl.style.setProperty('--scale', '1')
  if (menuEl.clientHeight === 0) return // hidden in this scene
  while (menuBody.scrollHeight > menuEl.clientHeight && scale > 0.5) {
    scale -= 0.05
    menuEl.style.setProperty('--scale', scale.toFixed(2))
  }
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
subscribe(render, setConnected)
