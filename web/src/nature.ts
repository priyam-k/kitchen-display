// The nature widget: a cross-fading slideshow of Unsplash photos. The server
// supplies the list; the images load straight from Unsplash, as it requires.
// It only runs while a nature scene is showing.

import { load } from './api'
import type { Nature, NaturePhoto } from './api'

// How long to show the Immich photos before trying Unsplash again.
const RETRY_MS = 5 * 60 * 1000
const FADE_MS = 1500
// This many photos failing in a row means Unsplash can't be reached.
const MAX_FAILURES = 3
const WEEKDAYS = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday']
const MONTHS = [
  'January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December',
]

/** The photo's address, cropped by Unsplash to the size it is shown at. */
function sized(photo: NaturePhoto, width: number, height: number): string {
  // The parameters already there must stay: Unsplash counts views by them.
  const join = photo.url.indexOf('?') === -1 ? '?' : '&'
  return `${photo.url}${join}w=${width}&h=${height}&fit=crop&crop=entropy&auto=format&q=80`
}

export function createNature(
  root: HTMLElement,
  onAvailable: (available: boolean) => void,
): { update: (settings: Nature, showing: boolean) => void } {
  const clock = root.querySelector('.nature-clock') as HTMLElement
  const time = root.querySelector('.nature-time') as HTMLElement
  const date = root.querySelector('.nature-date') as HTMLElement
  const credit = root.querySelector('.nature-credit') as HTMLElement

  let settings: Nature | null = null
  let showing = false
  let queue: NaturePhoto[] = []
  let current: HTMLElement | null = null
  let failures = 0
  let nextTimer: number | undefined
  let retryTimer: number | undefined
  let clockTimer: number | undefined
  // Goes up whenever what is loading stops being wanted, so that a late
  // answer can tell it is out of date.
  let run = 0

  function giveUp(): void {
    stop()
    failures = 0
    onAvailable(false)
    clearTimeout(retryTimer)
    retryTimer = window.setTimeout(() => {
      retryTimer = undefined
      onAvailable(true) // the display then shows this widget again, or fails again
    }, RETRY_MS)
  }

  async function next(): Promise<void> {
    const mine = ++run
    clearTimeout(nextTimer)
    if (queue.length === 0) {
      const orientation = root.clientWidth > root.clientHeight ? 'landscape' : 'portrait'
      try {
        const list = await load<{ photos: NaturePhoto[] }>(`/api/widgets/nature/photos?orientation=${orientation}`)
        if (mine !== run) return
        queue = shuffle(list.photos)
      } catch {
        if (mine === run) giveUp()
        return
      }
    }
    const photo = queue.shift()
    if (!photo) {
      giveUp()
      return
    }
    const ratio = Math.min(window.devicePixelRatio || 1, 2)
    const src = sized(photo, Math.round(root.clientWidth * ratio), Math.round(root.clientHeight * ratio))
    const image = new Image()
    image.onload = () => {
      if (mine !== run) return
      failures = 0
      show(photo, src)
      nextTimer = window.setTimeout(next, (settings ? settings.seconds : 60) * 1000)
    }
    image.onerror = () => {
      if (mine !== run) return
      failures++
      if (failures >= MAX_FAILURES) giveUp()
      else next()
    }
    image.src = src
  }

  function show(photo: NaturePhoto, src: string): void {
    const layer = document.createElement('div')
    layer.className = 'nature-photo'
    layer.style.backgroundColor = photo.color
    layer.style.backgroundImage = `url("${src}")`
    root.insertBefore(layer, clock)
    const previous = current
    current = layer
    // Read a layout value so the browser starts the fade from transparent.
    void layer.offsetWidth
    layer.classList.add('shown')
    if (previous) setTimeout(() => previous.remove(), FADE_MS)

    credit.textContent = 'Photo by '
    const name = document.createElement('a')
    name.textContent = photo.photographer
    if (photo.profile) name.href = photo.profile
    const site = document.createElement('a')
    site.textContent = 'Unsplash'
    site.href = 'https://unsplash.com/?utm_source=kitchen_display&utm_medium=referral'
    credit.appendChild(name)
    credit.appendChild(document.createTextNode(' on '))
    credit.appendChild(site)
  }

  function tick(): void {
    const now = new Date()
    const minutes = now.getMinutes()
    time.textContent = `${now.getHours() % 12 || 12}:${minutes < 10 ? '0' : ''}${minutes}`
    date.textContent = `${WEEKDAYS[now.getDay()]}, ${MONTHS[now.getMonth()]} ${now.getDate()}`
  }

  function start(): void {
    tick()
    clockTimer = window.setInterval(tick, 1000)
    next()
  }

  function stop(): void {
    run++
    clearTimeout(nextTimer)
    clearInterval(clockTimer)
  }

  return {
    update(settingsNow: Nature, showingNow: boolean): void {
      const before = settings
      settings = settingsNow
      clock.hidden = !settings.clock
      const newSubject = before !== null && before.subject !== settings.subject
      const newPace = before !== null && before.seconds !== settings.seconds
      if (newSubject) queue = []
      if (showingNow !== showing) {
        showing = showingNow
        if (showing) start()
        else stop()
      } else if (showing && (newSubject || newPace)) {
        next()
      }
    },
  }
}

function shuffle<T>(items: T[]): T[] {
  const out = items.slice()
  for (let i = out.length - 1; i > 0; i--) {
    const j = Math.floor(Math.random() * (i + 1))
    const held = out[i]
    out[i] = out[j]
    out[j] = held
  }
  return out
}
