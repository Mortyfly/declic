# Creating a connection for Declic

A connection lets Declic control an app or a device: its **actions** become
shortcut steps, its **states** become variables (`{{id.state}}`) and
multi-state buttons, and its **widgets** become tiles on the Home page and the
phone.

A "web" connection is **a single JSON file** (`.declicplugin`), with no
program: Declic sends the requests it describes, only to the address set in
its settings. It suits any app with a local or online HTTP API: Home
Assistant, WLED, Shelly, Elgato, VLC, Philips Hue…

## Try it

1. Settings › Advanced › **Developer mode**.
2. Connections page › "Try a manifest": paste the JSON, "Check", then
   "Install".
3. Turn the connection on, fill in its settings, then open "Developer tools":
   pick an action and its parameters, then "Try it". The raw response and the
   log (states, errors) are shown.
4. Share it: a `.declicplugin` file installs by drag and drop onto Declic, or
   with "Import a connection".

Shared connections are welcome in the forum, in the "Show and tell"
category: https://github.com/Mortyfly/declic-versions/discussions

## The manifest

```json
{
  "id": "my-lamp",
  "name": "My lamp",
  "version": "1.0",
  "author": "Nickname",
  "description": "What the connection does, in one sentence.",
  "glyph": "bolt",
  "color": "#FF9500",
  "help": "How to prepare the app (turn on its API, find its address…).",
  "settings": [ … ],
  "http": { … },
  "actions": [ … ],
  "states": [ … ],
  "options": { … },
  "widgets": [ … ],
  "launcher": [ … ]
}
```

- `id`: lowercase letters, digits and dashes (2 to 30). An action `power`
  becomes the step `my-lamp.power`, a state `on` the variable
  `{{my-lamp.on}}`.
- `glyph`: a Declic icon (bolt, play, mic, wifi, video, home…).

### Settings

```json
"settings": [
  { "key": "host", "label": "Address", "kind": "text", "default": "192.168.1.50" },
  { "key": "token", "label": "Token", "kind": "password", "help": "Profile › Tokens." }
]
```

`kind`: `text`, `number`, `password` (encrypted for the Windows account,
never shown again). Each setting can then be used as `{{host}}`, `{{token}}`.

### The app's address

```json
"http": {
  "base": "http://{{host}}:8123",
  "headers": { "Authorization": "Bearer {{token}}" },
  "timeout": 5,
  "every": 5,
  "check": "/api/",
  "insecure": false
}
```

- `base`: the only address contacted (http or https). A request cannot leave
  this address.
- `every` (1 at least; at 1 or 2, the connection's widgets refresh at the same
  pace): how often states are read again, in seconds. `check`: a path read
  to know whether the app responds, when the connection has no state.
- `insecure: true`: accepts a self-signed certificate (device on the local
  network).

### Actions

```json
{ "id": "toggle", "name": "Toggle a light", "description": "…",
  "summary": "{entity}",
  "fields": [ { "key": "entity", "label": "Light", "kind": "text", "template": true, "suggest": "lights" } ],
  "request": { "method": "POST", "path": "/api/services/light/toggle",
               "body": "{\"entity_id\": \"{{entity}}\"}", "result": "0.entity_id" },
  "produces": true }
```

- Fields: `text`, `textarea`, `number`, `select` (with `options`), `bool`.
  `template: true` accepts the shortcut's variables; `suggest` offers a list
  read from the app (see `options`).
- `request.path` and `body` receive `{{field}}` and `{{setting}}`. In a JSON
  body, `"{{x}}"` inside quotes receives the escaped text; outside quotes,
  `{{x}}` gives a number, `true`, `false` or a quoted text.
- `result`: JSON path of the returned value (`data.0.name`, `[].id` for a
  list); without `result`, the text of the response. With `produces: true`, it
  becomes the shortcut's result variable (`{{result}}` in the English
  interface).

### States

```json
{ "id": "on", "name": "Light on", "kind": "bool",
  "poll": { "path": "/api/states/{{entity}}", "value": "state", "on": "on" },
  "onName": "On", "offName": "Off", "onColor": "#FFCC00", "glyph": "bolt",
  "setOn": { "action": "toggle" }, "setOff": { "action": "toggle" } }
```

- `kind`: `bool` (yes / no) or `text`.
- `poll.value`: JSON path; `poll.on`: the value that means "yes" (otherwise
  true, on, 1, yes).
- With `setOn` / `setOff`, the state becomes the source of a **multi-state
  button**: the key shows the state, and pressing it changes it.

### Choice lists

```json
"options": { "lights": { "path": "/api/states", "list": "[].entity_id" } }
```

### Widgets

Declic draws the widgets (no display code needed):

```json
"widgets": [
  { "id": "lamp", "name": "Living room", "kind": "toggle", "state": "on" },
  { "id": "temp", "name": "Temperature", "kind": "value", "state": "temp", "unit": "°C" },
  { "id": "pc", "name": "Performance", "kind": "stats", "values": [
    { "label": "GPU", "state": "gpu", "unit": "%", "max": 100, "alertAbove": 95 },
    { "label": "FPS", "state": "fps", "alertBelow": 30 },
    { "label": "VRAM", "state": "vram", "unit": "GB", "level": "vram_pct", "max": 100, "alertAbove": 95 } ] },
  { "id": "scenes", "name": "Moods", "kind": "buttons",
    "buttons": [ { "label": "Movie", "action": "scene", "params": { "scene": "movie" } } ] }
]
```

- `toggle`: a `bool` state and its `setOn` / `setOff`.
- `value`: the value of a state.
- `stats`: several readings in one widget (24 at most). Alone on its page, it
  fills the phone or tablet screen. Prefer it to one widget per reading.
- For `value` and each reading of `stats`, optionally: `max` adds a gauge (full
  at `max`); `alertAbove` / `alertBelow` switch the reading to the alert colour.
  When the displayed state is a text ("9.2 / 10.6"), `level` names the numeric
  state to use for the gauge and the alert.
- `buttons`: each button calls an action with its parameters.

Widgets are added from Home › Edit page › Add a widget, and also appear on
the phone.

#### Sliders, mute button and live text

Each reading of `stats` can also be adjusted:

```json
"actions": [
  { "id": "volume", "name": "Set the volume", "fields": [
      { "key": "channel", "label": "Channel", "kind": "text" },
      { "key": "level", "label": "Level", "kind": "number" } ],
    "request": { "method": "POST", "path": "/volume", "body": "{\"channel\":{{channel}},\"level\":{{level}}}" } },
  { "id": "mute", "name": "Mute or unmute", "fields": [
      { "key": "channel", "label": "Channel", "kind": "text" } ],
    "request": { "method": "POST", "path": "/mute", "body": "{\"channel\":{{channel}}}" } }
],
"states": [
  { "id": "game", "name": "Game", "kind": "text", "poll": { "path": "/state", "value": "game.level" } },
  { "id": "game_muted", "name": "Game muted", "kind": "bool", "poll": { "path": "/state", "value": "game.muted" } },
  { "id": "game_wave", "name": "Game, level", "kind": "text", "poll": { "path": "/state", "value": "game.wave" } },
  { "id": "cpu", "name": "Processor", "kind": "text", "poll": { "path": "/state", "value": "cpu" } }
],
"widgets": [
  { "id": "volumes", "name": "Volumes", "kind": "stats", "values": [
    { "label": "Game", "state": "game", "unit": "%", "max": 100,
      "slider": { "action": "volume", "param": "level", "params": { "channel": "game" }, "min": 0, "max": 100, "step": 1 },
      "mute": { "action": "mute", "params": { "channel": "game" }, "state": "game_muted" },
      "live": "game_wave" },
    { "label": "Processor", "state": "cpu", "unit": "%", "max": 100 } ] }
]
```

- `slider`: the reading becomes a slider. `action`: the action called; `param`:
  its field that receives the value; `params`: its other, fixed fields. `min`
  (0), `max` (100) and `step` (1) are optional; negatives and decimals are
  accepted (`-60`, `0.5`). The value is sent with a decimal point, brought
  within the bounds and onto the step.
- The position comes from `state`, or from `level` when present (useful when
  `state` is a text). Unreadable or missing: the slider is inactive, never 0.
- While dragging: at most ten calls per second, one at a time, and the last
  value wins. The app must report the new value in its state: after two seconds
  the slider goes back to what the app says.
- `mute`: a button at the end of the line, lit when `state` is yes. The action
  must **toggle** (mute, then unmute).
- `live`: a short text state, small on the line ("▂▃▅▇"), read again every
  `http.every` seconds. First thing hidden when space is short.
- Plain readings and sliders can be mixed, 24 at most per widget.
- On install, Declic refuses with a clear message an unknown action, a `param`
  missing from the action's fields, `min` ≥ `max`, `step` ≤ 0, and an unknown
  state in `mute` or `live`.
- An older version of Declic (0.36 and before) ignores `slider`, `mute` and
  `live`: it shows the reading and its gauge. Keep `max` next to `slider` so
  that this gauge exists.

#### A whole page for one widget

Any connection widget can fill a whole page, on the PC, the phone and the
tablet: in Home, a new page, "A single full-page widget". In a `.declic` file
it is the page's `full` field, and the connection is included in the export:

```json
"page": { "name": "Volumes", "items": [], "full": "w:p.my-connection.volumes" }
```

Connection turned off, removed, or widget gone: the page says so, keeps its
setting and its other items, and comes back with the connection.

### Mini launcher

A keyword in the search bar (Ctrl+Space) calls an action; the answer is shown
in the mini launcher, ready to copy or paste:

```json
"launcher": [
  { "id": "ask", "keyword": "ai", "name": "Ask the AI",
    "hint": "\"ai\", then the question, then Enter",
    "action": "ask", "param": "prompt", "mode": "answer" },
  { "id": "find", "keyword": "wiki", "name": "Wikipedia",
    "action": "search", "param": "q", "mode": "list",
    "list": { "title": "title", "sub": "description", "url": "url" } }
]
```

- `keyword`: the word typed first ("ai how are you"); the rest of the input
  becomes the action's `param` field.
- `mode: "answer"`: the action's result (`result`) is shown as text. Enter
  copies it, Ctrl+Enter pastes it into the previous app.
- `mode: "list"`: the result is a JSON array; `list` says which fields give
  the title, the line below, the address (http/https only) or the text to
  copy.
- The keyword only works while the connection is on. The list of keywords is
  in Settings › Search.

The "AI assistant" connection that ships with Declic is a complete example:
OpenAI, Mistral or Ollama (to install yourself), with the address and key in
its settings.

## Sharing a whole page (`.declic`)

"Export the page" (Home › Edit page) creates **a single file** with the page,
its shortcuts, their automations, the linked apps and the installed connections
it uses (without settings or tokens). On import, Declic adds the connections
first, then the page; a connection that is already installed is only
updated when the file has a newer `version` and the same address (`base`).
By hand, it is the `plugins` field: the list of complete manifests, next to
`shortcuts` and `page`.

## The app has no HTTP API

A connection never runs a program. To read a log, a sensor or a game, a small
script can serve the values as JSON on `127.0.0.1`:

1. Write a PowerShell script that answers `GET /stats`, listening **only** on
   `127.0.0.1`, and that stops when the app is closed.
2. Create a shortcut with the "Run a command" step ("Wait until it finishes" off)
   and the "when an app opens" trigger. The script fits inside the step: no
   file to keep next to it.
3. Declare the connection with `"base": "http://127.0.0.1:8797"`. Several states
   read at the same path cost a single request.
4. Export the page: everything goes into one file. On import, Declic warns that
   the shortcut can run commands.

## Good practices

- Write short, neutral labels ("Choose the light").
- A clear error beats silence: Declic shows the status code and the start of
  the app's response.
- Never put a token in the file: use a `password` setting.

The example `example.declicplugin` (a WLED LED strip) shows all of this.
