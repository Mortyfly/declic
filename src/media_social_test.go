package main

import (
	"fmt"
	"testing"
	"time"
)

func TestSocialVideo(t *testing.T) {
	for _, c := range []struct {
		app, title, artist string
		want               bool
	}{
		{"Helium.BEN7YJ5P44LJY6BZH2CQCKAW6Q", "(3) Accueil / X", "x.com", true},
		{"Chrome", "Un titre quelconque", "www.instagram.com", true},
		{"Chrome", "Un titre quelconque", "https://m.facebook.com", true},
		{"MSEdge", "(12) Facebook", "", true},
		{"MSEdge", "Instagram", "", true},
		{"Chrome", "Marie (@marie) • Instagram", "", true},
		{"Chrome", "Paul sur X : « Regardez ça » / X", "", true},
		{"Chrome", "Une danse | TikTok", "@quelquun", true},
		{"Chrome", "Le chaos total du tout premier Battle Royale", "Kombo", false},
		{"Chrome", "instagram", "DEAN", false}, // la chanson
		{"Chrome", "X", "Lil Uzi", false},
		{"Chrome", "Une vidéo - YouTube", "youtube.com", false},
		{"Chrome", "Compilation des meilleures danses | TikTok", "Une chaîne", false},
		{"Chrome", "Le drame sur X : « tout savoir » - YouTube", "", false},
		{"Chrome", "Compilation / X", "www.youtube.com", false},
		{"Chrome", "Film", "netflix.com", false}, // finit par « x.com »
		{"Cider", "Instagram", "", false},
		{"Spotify.exe", "Facebook", "", false},
	} {
		if got := socialVideo(c.app, c.title, c.artist); got != c.want {
			t.Errorf("%+v → %v", c, got)
		}
	}
	for in, want := range map[string]string{
		"Accueil / X – Helium":      "Accueil / X",
		"Facebook - Google Chrome":  "Facebook",
		"Ma page — Mozilla Firefox": "Ma page",
		"Artiste - Morceau":         "Artiste - Morceau",
	} {
		if got := tabTitle(in); got != want {
			t.Errorf("%q → %q", in, got)
		}
	}
}

func TestSocialMemory(t *testing.T) {
	const app = "Helium.BEN7YJ5P44LJY6BZH2CQCKAW6Q"
	now := time.Now()
	open := func(l ...string) func() []string { return func() []string { return l } }
	feed, video := open("(3) Accueil / X"), "On vous a vendu un tyran. Regardez une minute."
	s := &socialMemory{}
	check := func(what string, want, got bool) {
		t.Helper()
		if got != want {
			t.Errorf("%s : %v", what, got)
		}
	}
	check("YouTube déjà lancé au démarrage de Declic, X affiché", false, s.judge(app, "Déjà là", "Kombo", true, false, feed, now))
	s.kept(MediaInfo{}, now)
	check("YouTube affiché", false, s.judge(app, "Battle Royale", "Kombo", true, false, open("Battle Royale - YouTube", "Accueil / X"), now))
	check("le même, X affiché", false, s.judge(app, "Battle Royale", "Kombo", true, false, feed, now))
	check("vidéo du fil de X", true, s.judge(app, video, "Dubd", true, false, feed, now))
	check("la même, onglet quitté", true, s.judge(app, video, "Dubd", true, false, open("Météo"), now))
	check("vidéo en pause jamais vue", false, s.judge(app, "Ancienne", "Kombo", false, false, feed, now))
	check("message ouvert sur X", true, s.judge(app, "Regardez ça", "Paul", true, false, open("Paul sur X : « Regardez ça » / X"), now))
	check("morceau suivant d'une liste, X affiché", false, s.judge(app, "Piste 2", "Artiste", true, true, feed, now))
	check("titre de l'onglet en retard", true, s.judge(app, "Tout juste lancée", "Kombo", true, false, feed, now))
	check("puis à jour", false, s.judge(app, "Tout juste lancée", "Kombo", true, false, open("Tout juste lancée - YouTube", "Accueil / X"), now))
	s.kept(MediaInfo{App: app, PositionMs: 599000, DurationMs: 600000}, now)
	check("YouTube enchaîne pendant que X est affiché", false, s.judge(app, "La suivante", "Kombo", true, false, feed, now.Add(10*time.Second)))
	check("titre à la ponctuation différente", false, s.judge(app, "L’été « chaud » 🔥", "Kombo", true, false, open("L'été \"chaud\" - YouTube", "Accueil / X"), now))
	for i := range 400 {
		s.judge(app, fmt.Sprint("vidéo du fil ", i), "Paul", true, false, feed, now.Add(time.Hour))
	}
	check("YouTube encore reconnu après 400 vidéos de X", false, s.judge(app, "Battle Royale", "Kombo", true, false, feed, now.Add(time.Hour)))
	check("autre site", false, s.judge(app, "Un direct", "Chaîne", true, false, open("Un direct - Twitch"), now))
}
