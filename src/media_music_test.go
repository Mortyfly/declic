package main

import "testing"

func TestIsMusic(t *testing.T) {
	for _, c := range []struct {
		m    MediaInfo
		want bool
	}{
		{MediaInfo{App: "Spotify.exe"}, true},
		{MediaInfo{App: "SpotifyAB.SpotifyMusic_zpdnekdrzrea0!Spotify"}, true},
		{MediaInfo{App: "Cider"}, true},
		{MediaInfo{App: "AppleInc.AppleMusicWin_nzyj5cx40ttqa!App"}, true},
		{MediaInfo{App: "com.github.th-ch.youtube-music"}, true},
		{MediaInfo{App: "Deezer.62021768415AF_q7m17pa7q8kj0!Deezer.Music"}, true},
		{MediaInfo{App: "Chrome", Title: "Morceau", Album: "Album"}, true}, // YouTube Music dans un navigateur
		{MediaInfo{App: "Chrome", Title: "Une vidéo"}, false},
		{MediaInfo{App: "Chrome", Title: "Accueil / X – Helium", Guess: true}, false},
		{MediaInfo{App: "Chrome", Title: "Morceau - YouTube Music", Guess: true}, true},
		{MediaInfo{App: "vlc", Title: "film.mkv", Album: "x"}, false},
		{MediaInfo{}, false},
	} {
		if got := c.m.isMusic(); got != c.want {
			t.Errorf("%+v : %v", c.m, got)
		}
	}
}
