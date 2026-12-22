package main

import (
	"math"
	"testing"
)

func TestPlayerSession(t *testing.T) {
	list := []AudioSession{{Name: "Discord"}, {Name: "Spotify"}, {Name: "chrome"}, {Name: "msedge", Active: true}, {Name: "Deezer"}, {Name: "AMPLibraryAgent"}, {Name: "Cider"}, {Name: "firefox"}, {Name: "vlc"}, {Name: "Microsoft.Media.Player"}, {Name: "YouTube Music"}, {Name: "TIDAL"}}
	for app, want := range map[string]string{
		"SpotifyAB.SpotifyMusic_zpdnekdrzrea0!Spotify": "Spotify",
		"Spotify.exe": "Spotify",
		"Deezer.62021768415AF_q7m17pa7q8kj0!Deezer.Music": "Deezer",
		"com.deezer.deezer-desktop":                       "Deezer",
		"AppleInc.AppleMusicWin_nzyj5cx40ttqa!App":        "AMPLibraryAgent",
		"Chrome":                            "chrome",
		"MSEdge":                            "msedge",
		"308046B0AF4A39CB":                  "firefox",
		"sh.cider.genten":                   "Cider",
		"music.youtube.com-5929F88F_x!App":  "msedge",
		"VLC media player":                  "vlc",
		"Helium.BEN7YJ5P44LJY6BZH2CQCKAW6Q": "msedge",
		"Microsoft.ZuneMusic_8wekyb3d8bbwe!Microsoft.ZuneMusic": "Microsoft.Media.Player",
		"com.github.th-ch.youtube-music":                        "YouTube Music",
		"com.squirrel.TIDAL.TIDAL":                              "TIDAL",
		"Inconnu":                                               "",
		"":                                                      "",
	} {
		if got := playerSession(app, list); got != want {
			t.Errorf("%q → %q, attendu %q", app, got, want)
		}
	}
	// Apple Music et son second programme : le lecteur d'abord s'il est là.
	if got := playerSession("AppleInc.AppleMusicWin_nzyj5cx40ttqa!App", append(list, AudioSession{Name: "AppleMusic"})); got != "AppleMusic" {
		t.Error(got)
	}
}

func TestWaveRecorder(t *testing.T) {
	var wr waveRecorder
	m := MediaInfo{Playing: true, Title: "A", Artist: "B", DurationMs: 150_000}
	s := make([]float32, 100)
	play := func(sec int64, vol float32) {
		m.PositionMs = sec*1000 + 300
		wr.mu.Lock()
		wr.track(m)
		wr.mu.Unlock()
		for i := range s {
			s[i] = vol
		}
		wr.hear(s, wr.at)
	}
	play(10, 0.5)
	play(11, 0.25)
	play(12, 0) // silence : rien à noter
	w := wr.shape("A|B")
	if w[9] != 0 || w[10] != 100 || w[11] != int(100*math.Pow(0.5, 1.6)+0.5) || w[12] != 0 {
		t.Fatal(w[8:14])
	}
	m.Title = "C"
	play(5, 0.1)
	if w := wr.shape("C|B"); w[5] != 100 || w[10] != 0 {
		t.Error("morceau suivant mélangé au précédent", w[:12])
	}
	if w := wr.shape("A|B"); w[10] != 100 {
		t.Error("morceau précédent oublié")
	}
	m.Playing = false
	play(20, 0.9)
	if w := wr.shape("C|B"); w[20] != 0 {
		t.Error("noté en pause")
	}
	for i := 0; i < 100; i++ {
		m.Playing, m.Title = true, string(rune(1000+i))
		play(1, 0.1)
	}
	if len(wr.songs) != waveSongs {
		t.Error(len(wr.songs))
	}
}
