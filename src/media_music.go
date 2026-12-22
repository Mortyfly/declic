package main

import "strings"

// Musique ou vidéo ? La mascotte ne danse que sur de la musique : lecteurs de
// musique connus, leur version web, ou un morceau qui a un album.

var musicApps = []string{
	"spotify", "deezer", "cider", "applemusic", "itunes", "tidal", "qobuz", "amazonmusic", "youtubemusic", "youtube-music", "ytmusic", "ytmdesktop",
	"soundcloud", "musicbee", "foobar2000", "winamp", "aimp", "feishin", "plexamp", "spotube", "nuclear", "strawberry", "clementine",
	"harmonoid", "supersonic", "tauon", "dopamine", "audacious", "mediamonkey", "napster", "pandora", "sonos", "roon", "bandcamp", "zunemusic",
}

// Fin du titre de la fenêtre quand le lecteur tourne dans un navigateur.
var musicSites = []string{"youtube music", "spotify", "deezer", "apple music", "soundcloud", "tidal", "qobuz", "amazon music", "bandcamp"}

var browserApps = []string{"chrome", "msedge", "edge", "firefox", "brave", "opera", "vivaldi", "helium", "arc", "zen", "chromium", "308046b0af4a39cb"}

func isMusicApp(app string) bool {
	a := strings.NewReplacer(" ", "", "_", "").Replace(strings.ToLower(app))
	for _, n := range musicApps {
		if strings.Contains(a, n) {
			return true
		}
	}
	return false
}

func isBrowserApp(app string) bool {
	a := strings.ToLower(app)
	for _, n := range browserApps {
		if strings.Contains(a, n) {
			return true
		}
	}
	return false
}

// musicSite : l'onglet affiché est celui d'un service de musique.
func musicSite(title string) bool {
	t := strings.ToLower(title)
	for _, n := range musicSites {
		if strings.Contains(t, n) {
			return true
		}
	}
	return false
}

func (m MediaInfo) isMusic() bool {
	switch {
	case m.Site != "":
		return m.Music
	case isMusicApp(m.App):
		return true
	case !isBrowserApp(m.App):
		return false
	case m.Guess:
		return musicSite(m.Title)
	}
	return m.Album != "" || musicSite(m.Title)
}
