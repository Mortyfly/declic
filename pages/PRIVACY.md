# Declic — Privacy policy

*Last updated: December 22, 2026. Publisher: MortyFly.
Version française : [CONFIDENTIALITE.md](CONFIDENTIALITE.md).*

Declic is a Windows shortcuts app with a remote control for the phone. It
runs on the computer of the person who uses it.

## What Declic does not do

- No account, no sign-up.
- No personal data is sent to the publisher: no usage statistics, no ads, no
  trackers. The publisher runs no server that would receive user data.

## What stays on the computer

Shortcuts, settings, clipboard history (if enabled), the file search index
and the diagnostic log are stored locally, in Declic's data folder. They can
be deleted at any time (Settings › Reset, or uninstall).

For the tempo and the waveform, Declic measures the level of the sound played
by the computer, never the microphone; no sound is recorded. The gesture
recorder only listens to the keyboard and mouse during a recording started by
hand, and leaves out password fields.

## Network

- **Phone**: the remote connects directly to the computer over the local
  network (home Wi-Fi), protected by a secret token. Nothing goes through a
  publisher server.
- **Notifications to the phone** (if enabled): the computer encrypts each
  notification for the phone, then hands it to the phone's push service
  (Apple, Google or Mozilla), which delivers it without being able to read
  it. The "Declic Notifs" page used to enable them is a static page hosted on
  GitHub Pages: it collects nothing, and the phone's subscription is sent
  back to the computer over Wi-Fi. Recent notifications stay on the phone.
- **Features chosen by the user**: some actions contact a service only when
  they are used (weather and sun times from Open-Meteo, exchange rates from
  Frankfurter, public IP address from ipify, ntfy notifications if ntfy is
  set up, web search, a watched web page,
  a local or online AI assistant set up by the user, connections such as OBS
  or Home Assistant). The data exchanged is what the action needs, with the
  service the user chose.
- **Browser extension** (optional): it reads the title, artwork, queue and
  playback state, only on the sites allowed one by one (YouTube, Spotify,
  Deezer…), and only passes them to Declic, on the same computer. Artwork is
  loaded from those sites' image servers.
- **Updates**: the downloaded version asks GitHub, shortly after starting,
  which version is the latest (a plain read request, nothing else is sent);
  the Microsoft Store version is updated by the Store.

## Diagnostics

"Report a problem" creates a report on the computer. It is sent to no one:
the user decides whether to share it.

## Contact

Questions and problems can be reported on GitHub, in the "Issues" of the
releases repository: https://github.com/Mortyfly/declic-versions/issues
