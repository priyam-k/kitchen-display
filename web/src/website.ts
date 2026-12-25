// The website widget: any site in a sandboxed frame, usable with a mouse or
// remote. The frame only exists while the scene is showing, so a site can't
// keep playing sound or using the network after it has been put away.

import type { Web } from './api'

// What the site may do. Left out on purpose: opening pop-ups or tabs,
// navigating the display itself away, alert boxes and downloads.
// allow-same-origin gives the site its own origin, for its cookies and
// storage; it is safe because the site is never this server's own pages.
const SANDBOX = 'allow-scripts allow-same-origin allow-forms'

export function createWebsite(root: HTMLElement): { update: (web: Web, showing: boolean) => void } {
  let shown = '' // what the frame was made for, '' when there is none

  return {
    update(web: Web, showing: boolean): void {
      const wanted = showing ? `${web.rev} ${web.url}` : ''
      if (wanted === shown) return
      shown = wanted
      root.textContent = ''
      if (!wanted || new URL(web.url).origin === location.origin) return
      const frame = document.createElement('iframe')
      frame.title = 'Website'
      frame.setAttribute('sandbox', SANDBOX)
      frame.setAttribute('allow', 'autoplay; fullscreen; encrypted-media')
      // Lets the remote's keys reach the site without a click first.
      frame.addEventListener('load', () => frame.focus())
      frame.src = web.url
      root.appendChild(frame)
    },
  }
}
