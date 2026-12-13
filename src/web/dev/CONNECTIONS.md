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
- `every`: how often states are read again, in seconds. `check`: a path read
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
  { "id": "scenes", "name": "Moods", "kind": "buttons",
    "buttons": [ { "label": "Movie", "action": "scene", "params": { "scene": "movie" } } ] }
]
```

- `toggle`: a `bool` state and its `setOn` / `setOff`.
- `value`: the value of a state.
- `buttons`: each button calls an action with its parameters.

Widgets are added from Home › Edit page › Add a widget, and also appear on
the phone.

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

## Good practices

- Write short, neutral labels ("Choose the light").
- A clear error beats silence: Declic shows the status code and the start of
  the app's response.
- Never put a token in the file: use a `password` setting.

The example `example.declicplugin` (a WLED LED strip) shows all of this.
