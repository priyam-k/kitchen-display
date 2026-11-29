// Weather icons as inline SVG, so the display doesn't depend on the panel
// having an emoji font. Names match the server's weather.describe().

const CLOUD = '<path d="M7 18h10a4 4 0 0 0 .6-7.96A6 6 0 0 0 6.1 11.1 3.5 3.5 0 0 0 7 18z"/>'
const HIGH_CLOUD = `<g transform="translate(0 -4)">${CLOUD}</g>`

const SHAPES: Record<string, string> = {
  clear:
    '<circle cx="12" cy="12" r="4.2"/>' +
    '<path d="M12 2.5v2.4M12 19.1v2.4M2.5 12h2.4M19.1 12h2.4M5.3 5.3 7 7M17 17l1.7 1.7M18.7 5.3 17 7M7 17l-1.7 1.7"/>',
  'clear-night': '<path d="M20 14.5A8 8 0 1 1 9.5 4 6.5 6.5 0 0 0 20 14.5z"/>',
  partly:
    '<circle cx="8" cy="8" r="3"/><path d="M8 2.2v1.5M2.2 8h1.5M3.9 3.9 5 5M12.1 3.9 11 5"/>' +
    '<g transform="translate(2 2)">' +
    CLOUD +
    '</g>',
  cloudy: CLOUD,
  fog: '<path d="M4 8h16M3 12h18M5 16h14M8 20h8"/>',
  rain: HIGH_CLOUD + '<path d="M8.5 17l-1 3.5M12.5 17l-1 3.5M16.5 17l-1 3.5"/>',
  snow: HIGH_CLOUD + '<path d="M8 18.5h.01M12 18.5h.01M16 18.5h.01M10 21.5h.01M14 21.5h.01"/>',
  storm: HIGH_CLOUD + '<path d="M12.5 15.5 10 19h3l-1.5 3.5"/>',
}

export function icon(name: string): string {
  const shape = SHAPES[name] || SHAPES.cloudy
  return (
    '<svg class="icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" ' +
    'stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' +
    shape +
    '</svg>'
  )
}
