# Kitchen Display

A shell page for a wall-mounted kitchen display. It tiles a few widgets in
fixed portrait layouts ("scenes") and is controlled from a phone or over HTTP.

Widgets:

- **Photos**: an existing [Immich Kiosk](https://github.com/damongolding/immich-kiosk) instance, in
  an iframe. Its slideshow settings (albums, people, clock, layout and so on) are set from the
  control page.
- **Nature**: a slideshow of nature photos from [Unsplash](https://unsplash.com), in the same
  tile positions as Photos.
- **Website**: any website, full screen in a sandboxed frame.
- **Menu**: a title, a few sections of items and up to six images, in one of
  several themes. Edited from the control page.
- **Weather**: current conditions and a three-day forecast from [Open-Meteo](https://open-meteo.com).

The display normally shows the default scene. Anything else is an override,
optionally with a time limit, after which the display falls back by itself.

## Run

```sh
docker compose up -d --build
```

- Display: `http://<host>:8090/`
- Control: `http://<host>:8090/control`

There is no authentication. Keep it on the LAN.

## Configuration

Set these in `compose.yaml`. The keys are read from the environment, so
put them in a `.env` file next to `compose.yaml` rather than in the file itself:

```sh
CONTROL_PANEL_IMMICH_API_KEY=...
UNSPLASH_ACCESS_KEY=...
```

| Variable | Default | Purpose |
|---|---|---|
| `KIOSK_URL` | `http://192.168.1.112:3000` | Immich Kiosk address the display loads photos from. The panel's browser must be able to reach it |
| `IMMICH_URL` | `http://192.168.1.112:2283` | Immich server, read by this server for the album, people and tag lists |
| `CONTROL_PANEL_IMMICH_API_KEY` | unset | Immich API key for those lists. Needs `album.read`, `person.read`, `tag.read` and `asset.view`. Without it the control page takes Immich IDs instead of names |
| `UNSPLASH_ACCESS_KEY` | unset | Unsplash Access Key for the nature scenes (the Secret Key isn't used). Without it they show the Immich photos |
| `WEATHER_LAT`, `WEATHER_LON` | unset | Forecast location in decimal degrees. Weather is off until both are set |
| `WEATHER_UNITS` | `metric` | `metric` or `imperial` |
| `ADDR` | `:8090` | Listen address |
| `DATA_DIR` | `/data` in the image | Where `state.json` and uploaded images are kept |
| `WEB_DIR` | `/web` in the image | Built frontend |

## API

Every mutation returns the full state document, the same one `GET /api/state` returns.

| Route | Body | Effect |
|---|---|---|
| `GET /api/state` | | Current state |
| `GET /api/events` | | Server-sent events: the full state on connect and after every change |
| `PUT /api/scene` | `{"scene": "board", "ttl": 3600}` | Show a scene. `ttl` is in seconds; omit it to keep the scene until cleared |
| `DELETE /api/scene` | | Return to the default scene |
| `PUT /api/scene/base` | `{"scene": "photos"}` | Change the default scene |
| `GET /api/widgets/menu` | | The menu |
| `PUT /api/widgets/menu` | `{"title": "Dinner", "text": "...", "theme": "bistro", "images": ["..."]}` | Update the menu. Fields left out are unchanged |
| `GET /api/widgets/photos` | | The photo settings and the Kiosk address they produce |
| `PUT /api/widgets/photos` | `{"settings": {"album": ["<id>"], "duration": 30}}` | Replace all photo settings. Anything left out goes back to Kiosk's default |
| `PATCH /api/widgets/photos` | `{"settings": {"show_time": true, "duration": null}}` | Change only the settings named. `null` puts one back to Kiosk's default |
| `GET /api/widgets/photos/options` | | Every supported setting, grouped as on the control page |
| `GET /api/widgets/photos/defaults` | | What each setting falls back to: this Kiosk's own configuration, or Kiosk's stock defaults if that can't be read |
| `GET /api/widgets/photos/library` | | Albums, named people and tags from Immich |
| `GET /api/widgets/nature` | | The nature settings |
| `PUT /api/widgets/nature` | `{"subject": "forest", "seconds": 60, "clock": true}` | Update the nature settings. Fields left out are unchanged |
| `GET /api/widgets/nature/photos` | | The photos the display is choosing from. `?orientation=` is `portrait` or `landscape` |
| `GET /api/widgets/web` | | The website's address |
| `PUT /api/widgets/web` | `{"url": "https://example.com"}` | Set the website, and reload it if it's showing. Show it with the `web` scene |
| `GET /api/widgets/web/check` | | Whether the current site can be shown in a frame. `problem` is empty if so |
| `GET /api/widgets/weather` | | The latest forecast, or `null` |

Scenes: `photos`, `photos-weather`, `photos-menu`, `board` (photos, menu and
weather) and `menu` (menu and weather). `nature`, `nature-weather`,
`nature-menu` and `nature-board` are the same layouts with nature photos.
`web` is the website, full screen.

### Photos

Immich Kiosk reads its settings from the query string of its address. The
server keeps the settings and builds the address for the photos iframe, so a
change reloads the slideshow on the panel with the new settings. The setting
names are Kiosk's own URL parameters, the same ones its URL builder
(`<kiosk>/url-builder/extended`) produces: `album`, `person`, `tag`,
`exclude_album`, `duration`, `layout`, `show_time` and so on. A setting
that isn't set is left out of the address and Kiosk falls back to its own
configuration. Values can be strings, numbers or booleans, and lists for the
settings that take several:

```sh
curl -X PATCH http://<host>:8090/api/widgets/photos \
  -d '{"settings": {"album": ["favorites"], "show_time": true, "duration": 30}}'
```

`album` takes Immich album IDs or the keywords `all`, `owned`, `shared` and
`favorites`. `person` and `tag` take Immich IDs. Query parameters already in
`KIOSK_URL` (a `password`, for example) are kept.

The control page shows the value Kiosk itself uses for every setting that
isn't changed there. The server reads those from Kiosk's `/config` page, so
they follow Kiosk's `config.yaml`.

The Immich API key never reaches the browser: the server fetches the lists
and passes thumbnails through.

### Nature

Subjects: `nature`, `mountains`, `forest`, `ocean`, `water`, `flowers`,
`wildlife` and `sky`. `seconds` is 10 to 3600.

The server gets photo lists from Unsplash 30 at a time, only while a nature
scene is showing, which stays well inside a free key's 50 requests an hour.
The images load on the panel straight from Unsplash with the photographer's
name, as its API guidelines require, so the panel needs internet access. If
Unsplash can't be used, the display shows the Immich photos in the same
place and tries again every five minutes.

### Website

The site runs in a sandboxed iframe: it can use scripts, forms and its own
cookies, but can't open pop-ups or tabs, navigate the display away, show
alert boxes or download files. The frame is removed when another scene is
shown, and starts from the set address each time.

Many sites forbid being framed (`X-Frame-Options` or `frame-ancestors`). The
browser enforces that and the display can't get around it; the control page
warns when it is the case.

### Menu

Menu text is one item per line. A line starting with `#` is a section
heading, and ` - ` separates an item from its note:

```
# Tonight
Dal makhani - with jeera rice
Kachumber salad
```

Menu themes: `classic`, `bistro`, `noir`, `chalkboard` and `diner`.

`images` replaces the whole list (an empty list clears it). Each entry is one of:

- an `http(s)` image address, which the display loads directly;
- a base64 `data:` URI of a JPEG, PNG, WebP or GIF up to 8 MB, which the
  server stores and replaces with a `/media/...` path;
- a `/media/...` path from an earlier upload, to keep that image.

Uploads live in `DATA_DIR/media` and are deleted once the menu no longer
uses them. The gallery lays itself out by image count; with three or more,
the first image is the large one. Long menus shrink and flow into two
columns to stay on screen.

```sh
curl -X PUT http://<host>:8090/api/widgets/menu \
  -d '{"theme": "noir", "images": ["https://example.com/dal.jpg"]}'
```

For example, to show the menu for two hours:

```sh
curl -X PUT http://<host>:8090/api/scene -d '{"scene": "board", "ttl": 7200}'
```

## Development

Needs Go 1.24+ and Node 20+.

```sh
go run ./cmd/kitchen-display        # API on :8090, state in ./data
cd web && npm install && npm run dev # pages with hot reload, proxying /api
```

In dev the control page is at `/control.html`. To serve the built pages from
the Go server instead, run `npm run build` in `web/`.

```sh
go test ./...
```

Layout:

- `cmd/kitchen-display`: entrypoint and configuration
- `internal/state`: scenes, overrides, menu, photo settings, persistence
- `internal/kiosk`: the Immich Kiosk settings and how they become an address
- `internal/immich`: Immich client for albums, people, tags and thumbnails
- `internal/media`: storage for uploaded images
- `internal/weather`: Open-Meteo client
- `internal/unsplash`: Unsplash client for the nature scenes
- `internal/server`: HTTP API, event stream, static files
- `web`: the display and control pages (vanilla TypeScript, built with Vite)

Adding a scene means adding it to `internal/state/scenes.go` and giving it
layout rules in `web/src/display.css`. Adding a menu theme means adding it to
`internal/state/menu.go` and styling it in `web/src/menu-themes.css` (plus a
swatch in `web/src/control.ts`). Adding a Kiosk setting means adding it to
`internal/kiosk/options.go`; the control page builds its form from that list.

## The display panel

The target is a Samsung Tizen panel with an old Chromium, so the build
targets Chromium 69 and the display's CSS avoids newer features. Theme fonts
are bundled, so the panel needs no internet for them. The page reloads
itself when the server restarts, so deploys reach the panel without touching it.
