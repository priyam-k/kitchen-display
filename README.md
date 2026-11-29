# Kitchen Display

A shell page for a wall-mounted kitchen display. It tiles a few widgets in
fixed portrait layouts ("scenes") and is controlled from a phone or over HTTP.

Widgets:

- **Photos**: an existing [ImmichFrame](https://immichframe.online) instance, in an iframe.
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

Set these in `compose.yaml`:

| Variable | Default | Purpose |
|---|---|---|
| `IMMICHFRAME_URL` | `http://192.168.1.112:8080` | Address the display loads photos from |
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
| `GET /api/widgets/weather` | | The latest forecast, or `null` |

Scenes: `photos`, `photos-weather`, `photos-menu`, `board` (photos, menu and
weather) and `menu` (menu and weather).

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
- `internal/state`: scenes, overrides, menu, persistence
- `internal/media`: storage for uploaded images
- `internal/weather`: Open-Meteo client
- `internal/server`: HTTP API, event stream, static files
- `web`: the display and control pages (vanilla TypeScript, built with Vite)

Adding a scene means adding it to `internal/state/scenes.go` and giving it
layout rules in `web/src/display.css`. Adding a menu theme means adding it to
`internal/state/menu.go` and styling it in `web/src/menu-themes.css` (plus a
swatch in `web/src/control.ts`).

## The display panel

The target is a Samsung Tizen panel with an old Chromium, so the build
targets Chromium 69 and the display's CSS avoids newer features. Theme fonts
are bundled, so the panel needs no internet for them. The page reloads
itself when the server restarts, so deploys reach the panel without touching it.
