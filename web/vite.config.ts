import { fileURLToPath } from 'node:url'
import { defineConfig } from 'vite'

const page = (name: string) => fileURLToPath(new URL(name, import.meta.url))

export default defineConfig({
  build: {
    // The display is a Samsung Tizen panel with an old Chromium. Tizen 5.5
    // ships Chromium 69; newer panels are ahead of that, so this is a floor.
    target: 'chrome69',
    rolldownOptions: {
      input: { index: page('index.html'), control: page('control.html') },
    },
  },
  server: {
    // `npm run dev` serves the pages; the Go server on :8090 serves the API.
    proxy: { '/api': 'http://localhost:8090' },
  },
})
