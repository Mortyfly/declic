# How the code is organized

Declic is a single Go program (`src/`, package `main`). It shows an HTML/CSS/JS interface, with no framework, in a WebView2 window. Code comments and identifiers of user-facing concepts are in French; English translations of the UI live in `src/web/i18n/en.json`.

At the repository root: documentation, [`pages/`](../pages) (the [declic.run](https://declic.run/) website and the phone notification page), [`packaging/`](../packaging) (Microsoft Store edition) and `vendor/` (dependencies).

## The big picture

```
 ┌──────────── PC ─────────────┐            ┌── phone (browser) ──┐
 │ WebView2 window (src/web)   │            │ remote.html         │
 │        │ 127.0.0.1 + secret │            │                     │
 │ editor server ──┐           │   LAN +    │                     │
 │                 ├─ Engine ──┼── token ───┤ phone bridge        │
 │ automations ────┘  (steps)  │            └─────────────────────┘
 │ Windows integration (*_windows.go)       │
 └──────────────────────────────────────────┘
```

- **Two HTTP servers** live in `server.go`: the editor (127.0.0.1 only, `X-Declic-Secret` header, Host check) and the phone bridge (local network only, token).
- **The engine** (`engine.go`) runs a shortcut step by step. Each step type is described in the catalog and executed by one of the `actions_*.go` files.
- **The platform** (`platform.go`) is an interface: `platform_windows.go` and friends do the real work, `platform_other.go` simulates it so tests run on Linux.

## Where to find things (paths relative to `src/`)

| Files | What they do |
| --- | --- |
| `main.go`, `globals.go`, `model.go`, `deepcopy.go` | Start-up, data folder, shortcuts and settings on disk |
| `engine.go`, `flow.go`, `textops.go`, `scriptvars.go` | Engine, blocks (If, Repeat, Menu, Try), `{{…}}` variables, safe variables in commands |
| `runs.go`, `proctree_windows.go` | Running shortcuts and how to stop them, child processes included |
| `runs_dry.go`, `runs_undo.go`, `milestones.go` | Dry run, undoing a run, launch counter celebrated by the mascot |
| `scenes.go`, `gestures.go`, `basket.go` | Desktop scenes, action recorder (hooks only while recording, password fields never kept), tray at the screen edge |
| `media_music.go`, `media_repair_windows.go`, `sound_quality.go` | Is it music?, restarting a stuck Windows playback service, soundboard rendering (float, 48 kHz, no clipping) |
| `catalog.go` | The catalog of steps shown in the editor |
| `actions_core.go`, `calc.go`, `fileops.go`, `webops.go`, `images.go` | Everyday steps: variables, lists, files, images, web, phone |
| `actions_system.go` | System steps: audio output, displays, windows, mouse, waiting, encodings |
| `actions_screen.go`, `qrdecode.go`, `gifwriter.go` | Reading QR codes, recording the screen, blurring images, clicking a button by name |
| `docs.go`, `docs_actions.go`, `pdf_windows.go`, `pdfcompress.go`, `scan.go`, `qr.go` | PDF, Office files, tables, phone scanner, QR codes |
| `automation.go`, `automation_sense.go`, `automation_system.go`, `automation_api.go`, `automation_world.go`, `automation_missed.go`, `sense_windows.go` | Triggers: notifications, sun, gamepad, screen corners, web pages, time, apps, devices, Wi-Fi, power, folders, clipboard, wake-up, focus… |
| `templates.go`, `templates_system.go`, `templates_tools.go` | The gallery of ready-made shortcuts |
| `server.go` | Editor server and phone bridge |
| `server_share.go` | Launcher API, `.declic` sharing (import preview with risk labels), problem report |
| `outbox.go`, `ntfy.go`, `webpush.go`, `push_routes.go` | Sending to the phone; notifications (web push, RFC 8291; ntfy as an option) |
| `mdns.go`, `peers.go`, `lanshare.go` | PC name on the network, other PCs, pairing, AirDrop-style sharing |
| `remote_control.go` | Phone touchpad (off by default) and game dashboard |
| `launcher*.go`, `fileindex.go`, `recent*.go` | Keyboard search (apps, files, settings, calculations) |
| `buttons.go`, `widgets.go`, `glyphs.go` | Remote buttons with states, widgets |
| `webmedia.go`, `extension/` | Browser extension (Chromium, off by default, embedded in the exe): queue, sharp artwork and controls for YouTube, Spotify, Deezer, FlaviBot; `page.js` holds one adapter per site; it only reaches `/ext/` on 127.0.0.1 with its own key |
| `widgets_history.go`, `media_queue.go` | Data for full-size widgets: last 5 minutes, busiest apps, forecast; player queue (Cider) and tracks heard |
| `audio_beat.go`, `audio_beat_windows.go` | Spectrum and tempo from the PC's own audio output (loopback, never the microphone), only while a widget asks for it; nothing is stored |
| `media_wave.go`, `media_volume.go` | Waveform of the current track, noted while it plays (up to 10 minutes after the last widget poll, kept in memory only); volume of the player itself rather than the PC |
| `media_social.go` | Leaves social-network videos (X, Instagram, Facebook, TikTok…) out of "now playing": judged once, from the site address and the visible tab |
| `remote_pen.go`, `platform_pen_windows.go` | Tablet stylus injected as a Windows pen (pressure, tilt) |
| `window_rest_windows.go` | Editor window at rest when covered, suspended when minimized; memory handed back to Windows |
| `plugins.go`, `plugin_http.go`, `plugin_*.go`, `ws.go`, `dpapi_windows.go` | Connections: manifest, registry, encrypted secrets, OBS, Steam, Discord, Voicemeeter. Format: [PLUGINS.md](PLUGINS.md) |
| `expander.go`, `textexpand_windows.go`, `selection.go` | Text expansion, selected-text menu |
| `cliphistory.go`, `sorter.go`, `trash.go`, `backups.go` | Clipboard history, folder tidying, 30-day trash, daily safety copies and recovery of damaged files |
| `batteries.go`, `hidpp.go`, `hid_windows.go`, `battery_windows.go` | Wireless device batteries (Logitech HID++ 2.0, Bluetooth) |
| `update.go` | One-click updates (GitHub Releases, SHA-256 check, rollback) |
| `i18n.go` | Translations and system language detection |
| `build_store.go`, `storeswitch.go` | Microsoft Store edition (`-tags store`) |
| `platform*_windows.go`, `*_windows.go` | Windows integration: tray, clipboard, hotkeys, OCR, screenshots, audio, displays, WebView2 window |
| `platform_other.go`, `*_other.go` | Simulated platform for tests outside Windows |

## The interface (`src/web/`)

| Files | What they do |
| --- | --- |
| `editor.html`, `editor.js` | The main window: library, shortcut editor, dialogs, navigation |
| `editor-*.js` | One file per page or feature: `pages` (automations list, gallery, clipboard), `phone`, `launcher`, `settings`, `connections`, `buttons`, `features` (à la carte modules), `sorter`, `layout`, `plugins`, `themes`, `share`, `automations` |
| `remote.html` | The phone remote (served by the bridge) |
| `palette.html`, `pair.html`, `qr.html`, `share.html`, `drop*.html`, `basket.html` | Small windows: search bar, tray, pairing, QR code, sharing, drop zone |
| `console.css`, `console-mini.css`, `editor.css`, `themes/` | Styles and themes |
| `mascot.js`, `mascot-roam.js` | Clic, the mascot, and its walks around the app |
| `widget-big.js` | Full-size widgets, shared by the PC and the phone; also single-widget pages (`mount`, page field `full`) |
| `i18n.js`, `i18n/en.json` | Translations |
| `connectors/` | Built-in connections (Home Assistant, Hue, WLED…) as `.declicplugin` files |
| `dev/` | Connection guide and example, also shipped in the app |

Script order matters: `editor.html` loads `editor.js` first, then the `editor-*.js` files.

## Tools (`src/tools/`)

- `mascot/icons.go` regenerates every icon from the same drawing: `cd src && go run tools/mascot/icons.go`.
- `winres/res2syso.go` rebuilds `rsrc_windows_amd64.syso` (icon, manifest, version info) without windres.

## Live-editing the interface

Start Declic with `DECLIC_WEBDIR` pointing at `src/web/`: pages are then read from disk, no rebuild needed. Set `DECLIC_DATA` to a test folder to leave your real data alone.
