# Kitchen Display

A shell page for a wall-mounted kitchen display. It tiles a few widgets in
fixed portrait layouts ("scenes") and is controlled from a phone or over HTTP.

Widgets:

- **Photos**: an existing [ImmichFrame](https://immichframe.online) instance, in an iframe.
- **Menu**: a title and a few sections of items, edited from the control page.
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
| `DATA_DIR` | `/data` in the image | Where `state.json` is kept |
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
| `PUT /api/widgets/menu` | `{"title": "Dinner", "text": "..."}` | Replace the menu |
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
- `internal/weather`: Open-Meteo client
- `internal/server`: HTTP API, event stream, static files
- `web`: the display and control pages (vanilla TypeScript, built with Vite)

Adding a scene means adding it to `internal/state/scenes.go` and giving it
layout rules in `web/src/display.css`.

## The display panel

The target is a Samsung Tizen panel with an old Chromium, so the build
targets Chromium 69 and `display.css` avoids newer CSS. The page reloads
itself when the server restarts, so deploys reach the panel without touching it.
