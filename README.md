# Declic

<p align="center"><b>English</b> · <a href="README.fr.md">Français</a></p>

<p align="center"><a href="https://ko-fi.com/mortyfly"><img src="https://img.shields.io/badge/Ko--fi-support%20Declic-FF5E5B?logo=ko-fi&logoColor=white" alt="Support Declic on Ko-fi"></a></p>

**Shortcuts, a phone remote and automations for Windows.**

I wanted the iPhone Shortcuts app on my PC, plus a Stream Deck I didn't have to buy. So I built Declic: a free, open-source app in a single `Declic.exe`, no install, no account. It's in English and French.

<p align="center">
  <a href="https://declic.run/en/"><img src="https://raw.githubusercontent.com/Mortyfly/declic-versions/main/video/apercu-en.jpg" alt="78-second video tour of Declic" width="100%"></a><br>
  <sub>▶ 78-second video and screenshots on <a href="https://declic.run/en/">declic.run</a></sub>
</p>

<p align="center">
  <a href="https://github.com/Mortyfly/declic-versions/releases/latest/download/Declic.exe"><b>⬇ Download Declic for Windows</b></a>
  &nbsp;·&nbsp;
  <a href="https://github.com/Mortyfly/declic-versions/releases/latest">All releases</a>
</p>

<p align="center">
  <img src="https://raw.githubusercontent.com/Mortyfly/declic-versions/main/images/en/02-remote.png" alt="The phone remote" width="49%">
  <img src="https://raw.githubusercontent.com/Mortyfly/declic-versions/main/images/en/03-shortcuts.png" alt="The shortcut editor" width="49%">
</p>

## What it does

- **Shortcuts**: chain steps without writing code (about 130 of them: files, images, clipboard, Windows settings, web, phone), with real logic: if/else, repeat, menus, variables, maths, dates, lists, JSON.
- **A phone remote**: your iPhone, iPad or Android phone becomes a Stream Deck-style panel, from the browser, nothing to install on the phone.
- **PC ↔ phone**: shared clipboard (text and images), photos and files both ways, notifications on the phone even away from home.
- **Keyboard search**, Spotlight style (Ctrl+Alt+Space): apps, files, settings, calculations.
- **Automations**: at startup, at a set time, when an app opens, when a USB key is plugged in, when a file arrives from the phone…
- **Widgets**: music, performance, weather, clock… on the PC, phone or tablet, as big as you like, up to a full page with the clock taking over when nothing plays.
- **Connections** to other apps: OBS, Home Assistant, Steam, Voicemeeter, Discord, or your own with a small JSON file ([guide](src/web/dev/CONNECTIONS.md)).
- Small daily tools: clipboard history, offline text recognition (OCR), text expansion, download folder tidying (it never deletes anything).

Everything is optional: you pick a profile (Essentials, Gamer/streamer, Office/school, Everything) and hide what you don't use.

## Privacy and security, in short

- The editor only listens on `127.0.0.1` and needs a local secret.
- The phone bridge only answers on your local network, with a token you can change at any time. Only the shortcuts you mark as "available from the phone" can be run remotely.
- Nothing is sent to the publisher. Declic only contacts outside services for features that need them (weather, exchange rates, update checks, connections you set up). Notifications to the phone are end-to-end encrypted.
- The optional browser extension only reads the sites you allow and only talks to Declic on `127.0.0.1`, with its own key. Artwork is fetched from those sites' image servers.
- Your data lives in `%APPDATA%\Declic`.

Found a security problem? Please report it privately: see [SECURITY.md](.github/SECURITY.md).

## Building it

You need Go 1.24 or newer. Dependencies are vendored, so no download is needed.

```sh
./build.sh          # tests + dist/Declic.exe
go test ./...       # tests only
```

The app code is in [`src/`](src). The architecture guide is in [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md). Code comments are in French.

## Getting involved

- Bugs: [Issues](https://github.com/Mortyfly/declic-versions/issues)
- Ideas, shared shortcuts and connections: [the forum](https://github.com/Mortyfly/declic-versions/discussions)
- Code: see [CONTRIBUTING.md](CONTRIBUTING.md)

Declic is a personal project. It's free, in beta, and comes with no warranty. If it's useful to you, [a coffee on Ko-fi](https://ko-fi.com/mortyfly) is always appreciated, but never expected.

## License

[GNU GPL v3](LICENSE) or later. Bundled libraries keep their own licenses: see [LICENCES-TIERS.txt](LICENCES-TIERS.txt).
