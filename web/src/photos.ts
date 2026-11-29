// The Photos page of the control panel: Immich Kiosk's settings, laid out in
// tabs and sections from the list the server provides. Changes collect in a
// draft and reach the display when applied, since each change of the photos
// address restarts the slideshow.

import { load, send } from './api'
import type { LibraryEntry, PhotoField, PhotoLibrary, PhotoSettings, PhotoTab, State } from './api'

type ListName = 'albums' | 'people' | 'tags'
type Run = (change: () => Promise<State>) => Promise<boolean>

const THUMBNAILS = '/api/widgets/photos/thumbnail'
// Lists longer than this get a search box.
const SEARCH_FROM = 8

function byId<T extends HTMLElement>(id: string): T {
  return document.getElementById(id) as T
}

function el<K extends keyof HTMLElementTagNameMap>(tag: K, className = '', text?: string): HTMLElementTagNameMap[K] {
  const node = document.createElement(tag)
  if (className) node.className = className
  if (text !== undefined) node.textContent = text
  return node
}

function canonical(settings: PhotoSettings): string {
  return JSON.stringify(
    Object.keys(settings)
      .sort()
      .map((param) => [param, settings[param]]),
  )
}

function clone(settings: PhotoSettings): PhotoSettings {
  const copy: PhotoSettings = {}
  for (const param of Object.keys(settings)) copy[param] = settings[param].slice()
  return copy
}

export function createPhotosPanel(run: Run): { render: (state: State) => void } {
  const tabsEl = byId('photo-tabs')
  const fieldsEl = byId('photo-fields')
  const noticeEl = byId('photos-notice')
  const urlEl = byId<HTMLAnchorElement>('photos-url')
  const applyBtn = byId<HTMLButtonElement>('photos-apply')
  const revertBtn = byId<HTMLButtonElement>('photos-revert')
  const clearBtn = byId<HTMLButtonElement>('photos-clear')
  const reloadBtn = byId<HTMLButtonElement>('photos-reload')

  let tabs: PhotoTab[] = []
  let library: PhotoLibrary | null = null
  let activeTab = ''
  // What the display is using, and the edits not applied yet.
  let saved: PhotoSettings = {}
  let draft: PhotoSettings = {}
  // Each built control registers how to show the draft's current value.
  let updaters: Array<() => void> = []

  const dirty = () => canonical(draft) !== canonical(saved)

  function values(param: string): string[] {
    return draft[param] || []
  }

  function setValues(param: string, next: string[]): void {
    if (next.length === 0) delete draft[param]
    else draft[param] = next
    refresh()
  }

  /** Brings every control, badge and button in line with the draft. */
  function refresh(): void {
    for (const update of updaters) update()
    for (const button of Array.from(tabsEl.children) as HTMLElement[]) {
      const tab = tabs.find((t) => t.id === button.dataset.tab)
      let count = 0
      if (tab) {
        for (const section of tab.sections) {
          for (const field of section.fields) if (draft[field.param]) count++
        }
      }
      const badge = button.querySelector('.badge') as HTMLElement
      badge.textContent = String(count)
      badge.hidden = count === 0
    }
    const changed = dirty()
    applyBtn.disabled = !changed
    revertBtn.disabled = !changed
    clearBtn.disabled = Object.keys(draft).length === 0
  }

  // ---- Controls ----

  /** A row of buttons where one is selected; '' is "leave it to Kiosk". */
  function segmented(field: PhotoField, options: Array<{ value: string; label: string }>): HTMLElement {
    const group = el('div', 'segmented')
    group.setAttribute('role', 'group')
    group.setAttribute('aria-label', field.label)
    for (const option of [{ value: '', label: 'Default' }].concat(options)) {
      const button = el('button', option.value ? '' : 'default', option.label)
      button.type = 'button'
      button.addEventListener('click', () => setValues(field.param, option.value ? [option.value] : []))
      updaters.push(() => {
        const on = (values(field.param)[0] || '') === option.value
        button.classList.toggle('active', on)
        button.setAttribute('aria-pressed', String(on))
      })
      group.appendChild(button)
    }
    return group
  }

  function dropdown(field: PhotoField): HTMLElement {
    const select = el('select')
    select.setAttribute('aria-label', field.label)
    for (const option of [{ value: '', label: 'Default' }].concat(field.options || [])) {
      const node = el('option', '', option.label)
      node.value = option.value
      select.appendChild(node)
    }
    select.addEventListener('change', () => setValues(field.param, select.value ? [select.value] : []))
    updaters.push(() => {
      select.value = values(field.param)[0] || ''
    })
    return select
  }

  function checkboxes(field: PhotoField): HTMLElement {
    const group = el('div', 'segmented')
    group.setAttribute('role', 'group')
    group.setAttribute('aria-label', field.label)
    for (const option of field.options || []) {
      const button = el('button', '', option.label)
      button.type = 'button'
      button.addEventListener('click', () => {
        const current = values(field.param)
        const on = current.indexOf(option.value) !== -1
        setValues(field.param, on ? current.filter((v) => v !== option.value) : current.concat(option.value))
      })
      updaters.push(() => {
        const on = values(field.param).indexOf(option.value) !== -1
        button.classList.toggle('active', on)
        button.setAttribute('aria-pressed', String(on))
      })
      group.appendChild(button)
    }
    return group
  }

  function textbox(field: PhotoField): HTMLElement {
    const input = el('input')
    input.setAttribute('aria-label', field.label)
    if (field.kind === 'number') {
      input.type = 'number'
      input.inputMode = 'numeric'
      if (field.min !== undefined) input.min = String(field.min)
      if (field.max !== undefined) input.max = String(field.max)
    } else {
      input.type = 'text'
      input.maxLength = 64
      input.autocomplete = 'off'
    }
    if (field.placeholder) input.placeholder = `Default (${field.placeholder})`
    input.addEventListener('input', () => {
      const value = input.value.trim()
      setValues(field.param, value ? [value] : [])
    })
    updaters.push(() => {
      // Leave the box alone while it is being typed in.
      const value = values(field.param)[0] || ''
      if (input.value.trim() !== value) input.value = value
    })
    return input
  }

  function thumbnail(list: ListName, entry: LibraryEntry): HTMLElement {
    let src = ''
    if (list === 'people') src = `${THUMBNAILS}/person/${entry.id}`
    else if (list === 'albums' && entry.cover) src = `${THUMBNAILS}/asset/${entry.cover}`
    if (!src) return el('span', `thumb blank ${list}`)
    const img = el('img', `thumb ${list}`)
    img.alt = ''
    img.loading = 'lazy'
    img.addEventListener('error', () => img.classList.add('blank'))
    img.src = src
    return img
  }

  /** Chosen albums, people or tags, with a list to choose more from. */
  function picker(field: PhotoField, list: ListName): HTMLElement {
    const noun = list // "albums", "people", "tags"
    const wrap = el('div', 'picker')
    const chips = el('div', 'chips')
    wrap.appendChild(chips)

    // Keywords such as "Favorites" come first, then what Immich has.
    const keywords: LibraryEntry[] = (field.options || []).map((o) => ({ id: o.value, name: o.label }))
    const entries = keywords.concat(library ? library[list] : [])
    const names: Record<string, LibraryEntry> = {}
    for (const entry of entries) names[entry.id] = entry
    const isKeyword = (id: string) => keywords.some((k) => k.id === id)

    const toggle = (id: string) => {
      const current = values(field.param)
      const on = current.indexOf(id) !== -1
      setValues(field.param, on ? current.filter((v) => v !== id) : current.concat(id))
    }

    updaters.push(() => {
      chips.textContent = ''
      const chosen = values(field.param)
      if (chosen.length === 0) {
        chips.appendChild(el('span', 'none', 'None chosen'))
        return
      }
      for (const id of chosen) {
        const entry = names[id]
        const chip = el('button', 'chip')
        chip.type = 'button'
        if (entry && !isKeyword(id)) chip.appendChild(thumbnail(list, entry))
        // An ID Immich didn't list (or lists that failed to load) still counts.
        chip.appendChild(el('span', 'chip-name', entry ? entry.name : `${id.slice(0, 8)}…`))
        chip.appendChild(el('span', 'chip-x', '×'))
        chip.setAttribute('aria-label', `Remove ${entry ? entry.name : id}`)
        chip.addEventListener('click', () => toggle(id))
        chips.appendChild(chip)
      }
    })

    const details = el('details')
    const summary = el('summary', '', `Choose ${noun}`)
    details.appendChild(summary)

    const problem = library ? library.errors[list] : "Couldn't load the lists from Immich."
    if (problem && library && library.configured) details.appendChild(el('p', 'hint warn', problem))

    if (entries.length > 0) {
      const rows = el('div', 'picker-list')
      const rowEls: Array<{ node: HTMLElement; name: string }> = []
      for (const entry of entries) {
        const row = el('button', 'pick')
        row.type = 'button'
        row.appendChild(isKeyword(entry.id) ? el('span', 'thumb keyword', '★') : thumbnail(list, entry))
        row.appendChild(el('span', 'pick-name', entry.name))
        if (entry.count !== undefined) row.appendChild(el('span', 'pick-count', String(entry.count)))
        row.appendChild(el('span', 'pick-check', '✓'))
        row.addEventListener('click', () => toggle(entry.id))
        updaters.push(() => {
          const on = values(field.param).indexOf(entry.id) !== -1
          row.classList.toggle('on', on)
          row.setAttribute('aria-pressed', String(on))
        })
        rows.appendChild(row)
        rowEls.push({ node: row, name: entry.name.toLowerCase() })
      }
      if (entries.length > SEARCH_FROM) {
        const search = el('input', 'picker-search')
        search.type = 'search'
        search.placeholder = `Search ${noun}`
        search.setAttribute('aria-label', `Search ${noun}`)
        search.addEventListener('input', () => {
          const needle = search.value.trim().toLowerCase()
          for (const row of rowEls) row.node.hidden = needle !== '' && row.name.indexOf(needle) === -1
        })
        details.appendChild(search)
      }
      details.appendChild(rows)
    } else if (!problem && library && library.configured) {
      details.appendChild(el('p', 'hint', `Immich has no ${list === 'people' ? 'named people' : noun} yet.`))
    }

    // Without the list from Immich, an ID can still be pasted in.
    if (!library || !library.configured || problem) {
      const form = el('form', 'inline')
      const input = el('input')
      input.type = 'text'
      input.placeholder = 'Immich ID'
      input.setAttribute('aria-label', `Add ${noun} by Immich ID`)
      input.pattern = '[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}'
      input.title = 'An Immich ID, like 601a00d7-d875-44be-9c90-e6cc64984400'
      input.required = true
      const add = el('button', '', 'Add')
      add.type = 'submit'
      form.appendChild(input)
      form.appendChild(add)
      form.addEventListener('submit', (e) => {
        e.preventDefault()
        const id = input.value.trim().toLowerCase()
        if (values(field.param).indexOf(id) === -1) setValues(field.param, values(field.param).concat(id))
        input.value = ''
      })
      details.appendChild(form)
    }
    wrap.appendChild(details)
    return wrap
  }

  function control(field: PhotoField): HTMLElement {
    switch (field.kind) {
      case 'toggle':
        return segmented(field, [
          { value: 'true', label: 'On' },
          { value: 'false', label: 'Off' },
        ])
      case 'choice':
        return (field.options || []).length <= 3 ? segmented(field, field.options || []) : dropdown(field)
      case 'multi':
        return checkboxes(field)
      case 'albums':
      case 'people':
      case 'tags':
        return picker(field, field.kind)
      default:
        return textbox(field)
    }
  }

  // ---- Page ----

  function build(): void {
    updaters = []
    tabsEl.textContent = ''
    fieldsEl.textContent = ''
    if (!tabs.some((t) => t.id === activeTab)) activeTab = tabs.length ? tabs[0].id : ''

    for (const tab of tabs) {
      const button = el('button')
      button.type = 'button'
      button.dataset.tab = tab.id
      button.setAttribute('role', 'tab')
      button.setAttribute('aria-selected', String(tab.id === activeTab))
      button.appendChild(document.createTextNode(tab.label))
      button.appendChild(el('span', 'badge'))
      if (tab.id === activeTab) button.className = 'active'
      button.addEventListener('click', () => {
        activeTab = tab.id
        build()
      })
      tabsEl.appendChild(button)
    }

    const tab = tabs.find((t) => t.id === activeTab)
    for (const section of tab ? tab.sections : []) {
      const card = el('section')
      card.appendChild(el('h2', '', section.label))
      if (section.help) card.appendChild(el('p', 'hint', section.help))
      for (const field of section.fields) {
        const row = el('div', `setting ${field.kind}`)
        const text = el('div', 'setting-text')
        text.appendChild(el('div', 'setting-label', field.label))
        if (field.help) text.appendChild(el('div', 'setting-help', field.help))
        row.appendChild(text)
        row.appendChild(control(field))
        card.appendChild(row)
      }
      fieldsEl.appendChild(card)
    }

    noticeEl.hidden = true
    if (library && !library.configured) {
      noticeEl.textContent =
        'Album, people and tag names are unavailable because the display server has no Immich API key ' +
        '(CONTROL_PANEL_IMMICH_API_KEY). They can still be added by Immich ID.'
      noticeEl.hidden = false
    }
    refresh()
  }

  async function loadLibrary(): Promise<void> {
    reloadBtn.disabled = true
    try {
      library = await load<PhotoLibrary>('/api/widgets/photos/library')
    } catch {
      library = null // pickers fall back to adding by ID
    }
    reloadBtn.disabled = false
    build()
  }

  applyBtn.addEventListener('click', async () => {
    const settings = clone(draft)
    // Count the submitted settings as applied up front, so the response
    // (and the push that follows it) replace the draft with what was stored.
    const before = saved
    saved = settings
    refresh()
    const ok = await run(() => send('PUT', '/api/widgets/photos', { settings }))
    if (!ok) {
      saved = before
      refresh()
    }
  })

  revertBtn.addEventListener('click', () => {
    draft = clone(saved)
    refresh()
  })

  clearBtn.addEventListener('click', () => {
    draft = {}
    refresh()
  })

  reloadBtn.addEventListener('click', () => {
    loadLibrary()
  })

  load<{ tabs: PhotoTab[] }>('/api/widgets/photos/options')
    .then((options) => {
      tabs = options.tabs
      build()
    })
    .catch(() => {
      fieldsEl.textContent = "Couldn't load the photo settings. Reload the page to try again."
    })
  loadLibrary()

  return {
    render(state: State): void {
      urlEl.textContent = state.photosUrl
      urlEl.href = state.photosUrl
      // Don't overwrite settings someone is in the middle of changing.
      const wasDirty = dirty()
      saved = clone(state.photos)
      if (!wasDirty) draft = clone(saved)
      refresh()
    },
  }
}
