// The Photos page of the control panel: Immich Kiosk's settings, laid out in
// tabs and sections from the list the server provides. A setting that isn't
// changed here shows the value Kiosk uses by itself. Changes collect in a
// draft and reach the display when applied, since each change of the photos
// address restarts the slideshow.

import { load, send } from './api'
import type { LibraryEntry, PhotoField, PhotoLibrary, PhotoOption, PhotoSettings, PhotoTab, State } from './api'

type ListName = 'albums' | 'people' | 'tags'
type Run = (change: () => Promise<State>) => Promise<boolean>

interface Defaults {
  /** False when Kiosk's config couldn't be read and these are stock values. */
  fromKiosk: boolean
  values: PhotoSettings
}

const THUMBNAILS = '/api/widgets/photos/thumbnail'
const ID_PATTERN = '[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}'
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

function button(className: string, text: string, onClick: () => void): HTMLButtonElement {
  const node = el('button', className, text)
  node.type = 'button'
  node.addEventListener('click', onClick)
  return node
}

function same(a: string[] | undefined, b: string[] | undefined): boolean {
  return JSON.stringify(a || []) === JSON.stringify(b || [])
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
  const sourceEl = byId('photos-source')
  const urlEl = byId<HTMLAnchorElement>('photos-url')
  const applyBar = byId('applybar')
  const applyCount = byId('apply-count')
  const applyBtn = byId<HTMLButtonElement>('photos-apply')
  const revertBtn = byId<HTMLButtonElement>('photos-revert')
  const clearBtn = byId<HTMLButtonElement>('photos-clear')
  const reloadBtn = byId<HTMLButtonElement>('photos-reload')
  const pendingDot = byId('photos-pending')

  let tabs: PhotoTab[] = []
  let library: PhotoLibrary | null = null
  let defaults: Defaults = { fromKiosk: false, values: {} }
  let activeTab = ''
  // What the display is using, and the edits not applied yet.
  let saved: PhotoSettings = {}
  let draft: PhotoSettings = {}
  // Each built control registers how to show the current values.
  let updaters: Array<() => void> = []
  // The same for the open picker dialog, if there is one.
  let updatePicker: (() => void) | null = null

  function pending(): number {
    const params = Object.keys(Object.assign({}, saved, draft))
    return params.filter((param) => !same(saved[param], draft[param])).length
  }

  const defaultOf = (param: string): string[] => defaults.values[param] || []
  const isSet = (param: string): boolean => draft[param] !== undefined
  /** What the display will use: the value set here, or else Kiosk's own. */
  const effective = (param: string): string[] => draft[param] || defaultOf(param)

  /** Sets a value. Going back to Kiosk's own value unsets it instead. */
  function setValues(param: string, next: string[]): void {
    if (next.length === 0 || same(next, defaultOf(param))) delete draft[param]
    else draft[param] = next
    refresh()
  }

  /** Brings every control, count and button in line with the draft. */
  function refresh(): void {
    for (const update of updaters) update()
    if (updatePicker) updatePicker()
    for (const node of Array.from(tabsEl.children) as HTMLElement[]) {
      const tab = tabs.find((t) => t.id === node.dataset.tab)
      let count = 0
      for (const section of tab ? tab.sections : []) {
        for (const field of section.fields) if (isSet(field.param)) count++
      }
      const badge = node.querySelector('.count') as HTMLElement
      badge.textContent = String(count)
      badge.title = `${count} changed here`
      badge.hidden = count === 0
    }
    const changes = pending()
    applyBar.hidden = changes === 0
    applyCount.textContent = `${changes} unsaved`
    pendingDot.hidden = changes === 0
    clearBtn.disabled = Object.keys(draft).length === 0
  }

  // ---- Wording ----

  function isList(field: PhotoField): boolean {
    return field.kind === 'albums' || field.kind === 'people' || field.kind === 'tags'
  }

  function optionsOf(field: PhotoField): PhotoOption[] {
    return field.options || []
  }

  /** The library entry or keyword behind a value, if it is known. */
  function lookup(field: PhotoField, id: string): LibraryEntry | undefined {
    const keyword = optionsOf(field).find((o) => o.value === id)
    if (keyword) return { id, name: keyword.label }
    return library ? library[field.kind as ListName].find((entry) => entry.id === id) : undefined
  }

  function nameOf(field: PhotoField, id: string): string {
    const entry = lookup(field, id)
    return entry ? entry.name : `${id.slice(0, 8)}…`
  }

  /** A setting's default in words: "On", "Cross-fade", "60 sec". */
  function describeDefault(field: PhotoField): string {
    const values = defaultOf(field.param)
    if (values.length === 0) return isList(field) ? 'none chosen' : 'not set'
    if (field.kind === 'toggle') return values[0] === 'true' ? 'On' : 'Off'
    if (field.kind === 'number') {
      if (!field.unit) return values[0]
      return field.unit === '%' ? `${values[0]}%` : `${values[0]} ${field.unit}`
    }
    if (isList(field)) return values.map((v) => nameOf(field, v)).join(', ')
    const labels = values.map((v) => {
      const option = optionsOf(field).find((o) => o.value === v)
      return option ? option.label : v
    })
    return labels.join(', ')
  }

  // ---- Controls ----

  function toggle(field: PhotoField): HTMLElement {
    const node = button('switch', '', () => {
      setValues(field.param, [effective(field.param)[0] === 'true' ? 'false' : 'true'])
    })
    node.setAttribute('role', 'switch')
    node.setAttribute('aria-label', field.label)
    updaters.push(() => node.setAttribute('aria-checked', String(effective(field.param)[0] === 'true')))
    return node
  }

  function segmented(field: PhotoField, many: boolean): HTMLElement {
    const group = el('div', 'segmented')
    group.setAttribute('role', 'group')
    group.setAttribute('aria-label', field.label)
    for (const option of optionsOf(field)) {
      const node = button('', option.label, () => {
        if (!many) {
          setValues(field.param, [option.value])
          return
        }
        // Kept in the listed order, so the same choices always compare equal.
        const current = effective(field.param)
        const wasOn = current.indexOf(option.value) !== -1
        const next = optionsOf(field)
          .map((o) => o.value)
          .filter((v) => (v === option.value ? !wasOn : current.indexOf(v) !== -1))
        // Kiosk has no way to be told "none of these" in its address.
        if (next.length > 0) setValues(field.param, next)
      })
      updaters.push(() => {
        const on = effective(field.param).indexOf(option.value) !== -1
        node.classList.toggle('on', on)
        node.setAttribute('aria-pressed', String(on))
      })
      group.appendChild(node)
    }
    return group
  }

  function dropdown(field: PhotoField): HTMLElement {
    const select = el('select')
    select.setAttribute('aria-label', field.label)
    const fallback = defaultOf(field.param)[0]
    if (fallback === undefined) {
      const none = el('option', '', 'Not set')
      none.value = ''
      select.appendChild(none)
    }
    for (const option of optionsOf(field)) {
      const node = el('option', '', option.value === fallback ? `${option.label} (default)` : option.label)
      node.value = option.value
      select.appendChild(node)
    }
    select.addEventListener('change', () => setValues(field.param, select.value ? [select.value] : []))
    updaters.push(() => {
      select.value = effective(field.param)[0] || ''
    })
    return select
  }

  /** A box that stays empty, with the default greyed in, until typed in. */
  function textbox(field: PhotoField): HTMLElement {
    const input = el('input')
    input.setAttribute('aria-label', field.label)
    input.placeholder = defaultOf(field.param)[0] || (field.placeholder ? `e.g. ${field.placeholder}` : '')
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
    input.addEventListener('input', () => {
      const value = input.value.trim()
      setValues(field.param, value ? [value] : [])
    })
    updaters.push(() => {
      // Leave the box alone while it is being typed in.
      if (document.activeElement === input) return
      input.value = (draft[field.param] || [])[0] || ''
    })
    // Typing the default unsets the setting; show it as such afterwards.
    input.addEventListener('blur', () => {
      input.value = (draft[field.param] || [])[0] || ''
    })
    if (!field.unit) return input
    const wrap = el('label', 'number')
    wrap.appendChild(input)
    wrap.appendChild(el('span', '', field.unit))
    return wrap
  }

  function thumbnail(list: ListName, entry: LibraryEntry): HTMLElement | null {
    let src = ''
    if (list === 'people') src = `${THUMBNAILS}/person/${entry.id}`
    else if (list === 'albums' && entry.cover) src = `${THUMBNAILS}/asset/${entry.cover}`
    if (!src) return null
    const img = el('img', `thumb ${list}`)
    img.alt = ''
    img.loading = 'lazy'
    img.addEventListener('error', () => img.classList.add('blank'))
    img.src = src
    return img
  }

  function toggleListed(field: PhotoField, id: string): void {
    const current = effective(field.param)
    const on = current.indexOf(id) !== -1
    setValues(field.param, on ? current.filter((v) => v !== id) : current.concat(id))
  }

  /** The chosen albums, people or tags, and the way into the picker. */
  function listControl(field: PhotoField, list: ListName): HTMLElement {
    const chips = el('div', 'chips')
    updaters.push(() => {
      chips.textContent = ''
      const chosen = effective(field.param)
      for (const id of chosen) {
        const entry = lookup(field, id)
        const chip = button('chip', '', () => toggleListed(field, id))
        const thumb = entry && thumbnail(list, entry)
        if (thumb) chip.appendChild(thumb)
        else chip.classList.add('bare')
        chip.appendChild(el('span', 'chip-name', nameOf(field, id)))
        chip.appendChild(el('span', 'chip-x', '×'))
        chip.setAttribute('aria-label', `Remove ${nameOf(field, id)}`)
        chips.appendChild(chip)
      }
      if (chosen.length === 0) chips.appendChild(el('span', 'none', 'None chosen (default)'))
      const choose = button('choose', chosen.length ? 'Change' : `Choose ${list}`, () => openPicker(field, list))
      chips.appendChild(choose)
    })
    return chips
  }

  // ---- Picker dialog ----

  const picker = byId<HTMLDialogElement>('picker')
  const pickerTitle = byId('picker-title')
  const pickerSearch = byId<HTMLInputElement>('picker-search')
  const pickerNote = byId('picker-note')
  const pickerList = byId('picker-list')
  const pickerAdd = byId<HTMLFormElement>('picker-add')
  const pickerId = byId<HTMLInputElement>('picker-id')
  let pickerField: PhotoField | null = null

  function openPicker(field: PhotoField, list: ListName): void {
    pickerField = field
    pickerTitle.textContent = field.label
    pickerList.textContent = ''
    pickerSearch.value = ''
    pickerSearch.placeholder = `Search ${list}`
    pickerSearch.setAttribute('aria-label', `Search ${list}`)

    // Keywords such as "Favorites" come first, then what Immich has.
    const entries: LibraryEntry[] = optionsOf(field)
      .map((o): LibraryEntry => ({ id: o.value, name: o.label }))
      .concat(library ? library[list] : [])
    pickerSearch.hidden = entries.length <= SEARCH_FROM

    const rows: Array<{ node: HTMLElement; id: string }> = []
    for (const entry of entries) {
      const row = button('pick', '', () => toggleListed(field, entry.id))
      row.dataset.name = entry.name.toLowerCase()
      const thumb = thumbnail(list, entry)
      if (thumb) row.appendChild(thumb)
      row.appendChild(el('span', 'pick-name', entry.name))
      if (entry.count !== undefined) row.appendChild(el('span', 'pick-count', `${entry.count} ${entry.count === 1 ? 'photo' : 'photos'}`))
      row.appendChild(el('span', 'pick-check'))
      pickerList.appendChild(row)
      rows.push({ node: row, id: entry.id })
    }

    let problem = ''
    if (!library) problem = "Couldn't load the lists from Immich."
    else if (!library.configured) problem = 'The display server has no Immich API key, so names are unavailable.'
    else if (library.errors[list]) problem = library.errors[list]
    let note = problem ? `${problem} You can still add an Immich ID.` : ''
    if (!note && library && library[list].length === 0) {
      note = list === 'people' ? 'Nobody has been named in Immich yet.' : `Immich has no ${list} yet.`
    }
    pickerNote.textContent = note
    pickerNote.hidden = note === ''
    pickerNote.classList.toggle('warn', problem !== '')
    // Without the list from Immich, an ID can still be pasted in.
    pickerAdd.hidden = problem === ''

    updatePicker = () => {
      const chosen = effective(field.param)
      for (const row of rows) row.node.setAttribute('aria-pressed', String(chosen.indexOf(row.id) !== -1))
    }
    updatePicker()
    picker.showModal()
  }

  pickerSearch.addEventListener('input', () => {
    const needle = pickerSearch.value.trim().toLowerCase()
    for (const row of Array.from(pickerList.children) as HTMLElement[]) {
      row.hidden = (row.dataset.name || '').indexOf(needle) === -1
    }
  })
  pickerId.pattern = ID_PATTERN
  pickerId.title = 'An Immich ID, like 601a00d7-d875-44be-9c90-e6cc64984400'
  pickerAdd.addEventListener('submit', (e) => {
    e.preventDefault()
    const id = pickerId.value.trim().toLowerCase()
    if (!pickerField) return
    const current = effective(pickerField.param)
    if (current.indexOf(id) === -1) setValues(pickerField.param, current.concat(id))
    pickerId.value = ''
    picker.close()
  })
  byId('picker-close').addEventListener('click', () => picker.close())
  picker.addEventListener('click', (e) => {
    if (e.target === picker) picker.close() // the backdrop
  })
  picker.addEventListener('close', () => {
    updatePicker = null
    pickerField = null
  })

  // ---- Page ----

  function control(field: PhotoField): HTMLElement {
    switch (field.kind) {
      case 'toggle':
        return toggle(field)
      case 'choice':
        // Buttons need a selected one to read well, so a setting with no
        // known default is a dropdown, which can say "Not set".
        return optionsOf(field).length <= 3 && defaultOf(field.param).length > 0
          ? segmented(field, false)
          : dropdown(field)
      case 'multi':
        return segmented(field, true)
      case 'albums':
      case 'people':
      case 'tags':
        return listControl(field, field.kind)
      default:
        return textbox(field)
    }
  }

  function settingRow(field: PhotoField): HTMLElement {
    const row = el('div', isList(field) ? 'row wide' : 'row')
    if (field.kind === 'choice' || field.kind === 'multi') row.classList.add('stack')
    const main = el('div', 'row-main')
    main.appendChild(el('span', 'row-label', field.label))
    if (field.help) main.appendChild(el('div', 'row-help', field.help))
    const fallback = el('div', 'row-default', `Default: ${describeDefault(field)} · `)
    const reset = button('link', 'Reset', () => setValues(field.param, []))
    reset.setAttribute('aria-label', `Reset ${field.label}`)
    fallback.appendChild(reset)
    main.appendChild(fallback)
    row.appendChild(main)
    if (isList(field)) {
      row.appendChild(control(field))
    } else {
      const holder = el('div', 'row-control')
      holder.appendChild(control(field))
      row.appendChild(holder)
    }
    updaters.push(() => row.classList.toggle('set', isSet(field.param)))
    return row
  }

  function build(): void {
    updaters = []
    tabsEl.textContent = ''
    fieldsEl.textContent = ''
    if (!tabs.some((t) => t.id === activeTab)) activeTab = tabs.length ? tabs[0].id : ''

    for (const tab of tabs) {
      const on = tab.id === activeTab
      const node = button(on ? 'active' : '', tab.label, () => {
        activeTab = tab.id
        build()
      })
      node.dataset.tab = tab.id
      node.setAttribute('role', 'tab')
      node.setAttribute('aria-selected', String(on))
      node.appendChild(el('span', 'count'))
      tabsEl.appendChild(node)
    }

    const tab = tabs.find((t) => t.id === activeTab)
    for (const section of tab ? tab.sections : []) {
      const block = el('section')
      const head = el('div', 'section-head')
      head.appendChild(el('h2', '', section.label))
      block.appendChild(head)
      if (section.help) block.appendChild(el('p', 'section-help', section.help))
      const group = el('div', 'group')
      for (const field of section.fields) group.appendChild(settingRow(field))
      block.appendChild(group)
      fieldsEl.appendChild(block)
    }

    noticeEl.hidden = !(library && !library.configured)
    noticeEl.textContent =
      'Album, people and tag names are unavailable because the display server has no Immich API key ' +
      '(CONTROL_PANEL_IMMICH_API_KEY). They can still be added by Immich ID.'
    sourceEl.textContent = defaults.fromKiosk
      ? "Defaults are read from this Kiosk's own configuration."
      : "This Kiosk's configuration couldn't be read, so the defaults shown are the ones Kiosk ships with."
    refresh()
  }

  /** Loads the lists and defaults, which can change outside this page. */
  async function loadSources(): Promise<void> {
    reloadBtn.disabled = true
    const [lib, defs] = await Promise.all([
      load<PhotoLibrary>('/api/widgets/photos/library').catch(() => null),
      load<Defaults>('/api/widgets/photos/defaults').catch(() => null),
    ])
    library = lib
    if (defs) defaults = defs
    reloadBtn.disabled = false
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

  reloadBtn.addEventListener('click', async () => {
    await loadSources()
    build()
  })

  // Shown only once the defaults are in, so no control flashes a wrong value.
  Promise.all([load<{ tabs: PhotoTab[] }>('/api/widgets/photos/options'), loadSources()])
    .then(([options]) => {
      tabs = options.tabs
      build()
    })
    .catch(() => {
      fieldsEl.textContent = "Couldn't load the photo settings. Reload the page to try again."
    })

  return {
    render(state: State): void {
      urlEl.textContent = state.photosUrl
      urlEl.href = state.photosUrl
      // Don't overwrite settings someone is in the middle of changing.
      const editing = pending() > 0
      saved = clone(state.photos)
      if (!editing) draft = clone(saved)
      refresh()
    },
  }
}
