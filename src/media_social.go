package main

import (
	"maps"
	"regexp"
	"strings"
	"time"
	"unicode"
)

// Les vidéos qui défilent dans un fil (X, Instagram, Facebook…) ne sont pas
// une lecture en cours : elles ne prennent pas la place de la musique.
//
// Un navigateur dit à Windows le titre de l'onglet et, quand la page ne donne
// pas d'artiste, l'adresse du site à sa place. X donne le texte du message et le nom
// de son auteur : seul l'onglet affiché le trahit alors (socialMemory).

var socialSites = []string{"x.com", "twitter.com", "instagram.com", "facebook.com", "fb.watch", "tiktok.com", "threads.net", "threads.com",
	"reddit.com", "snapchat.com", "linkedin.com", "bsky.app", "pinterest.com", "pinterest.fr"}

var (
	socialTab = regexp.MustCompile(`(?i)^(\(\d+\+?\)\s*)?(x|twitter|instagram|facebook|tiktok|threads|reddit|linkedin)$|^(tiktok|reddit) - `)
	socialEnd = regexp.MustCompile(`(?i)( / (x|twitter)|[|•·–—-] (instagram|facebook|tiktok|threads|linkedin|reddit|bluesky)( reels)?| : r/\w+)$|^(\(\d+\+?\)\s*)?.{1,60} (sur|on) (x|instagram|threads)\s?: ["«“]`)
)

func siteAddress(s string) bool { return strings.Contains(s, ".") && !strings.ContainsAny(s, " ,") }

// socialVideo : la vidéo d'un fil, d'après ce que le navigateur en dit.
func socialVideo(app, title, artist string) bool {
	if !isBrowserApp(app) {
		return false
	}
	a := strings.ToLower(strings.TrimSpace(artist))
	a = strings.TrimPrefix(strings.TrimPrefix(a, "https://"), "http://")
	a, _, _ = strings.Cut(a, "/")
	for _, h := range socialSites {
		if a == h || strings.HasSuffix(a, "."+h) {
			return true
		}
	}
	title = strings.TrimSpace(title)
	// Une vidéo avec un auteur (« Compilation | TikTok » sur YouTube) n'est pas
	// jugée sur son titre, et YouTube reste toujours une lecture en cours.
	if a != "" && !siteAddress(a) && a[0] != '@' || strings.HasSuffix(a, "youtube.com") || strings.HasSuffix(title, "- YouTube") {
		return false
	}
	return socialEnd.MatchString(title) || socialTab.MatchString(title)
}

// socialMemory juge chaque nouvelle vidéo d'un navigateur sur les onglets
// affichés à ce moment-là, puis retient l'avis : une vidéo YouTube lancée avant
// d'ouvrir X reste une lecture en cours pendant qu'on fait défiler le fil.
type socialMemory struct {
	seen  map[string]bool // vidéo → réseau social ?
	ready bool            // un relevé a déjà eu lieu : ce qui apparaît est nouveau
	ended time.Time       // dernière fois qu'une vidéo gardée touchait à sa fin
}

const socialFollow = 30 * time.Second // la vidéo suivante de YouTube s'enchaîne

// plainTitle : lettres et chiffres seulement. Le titre de l'onglet et celui du
// lecteur diffèrent souvent par une espace, un guillemet ou un émoji.
func plainTitle(s string) string {
	out := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
	if out == "" {
		return strings.TrimSpace(s)
	}
	return out
}

// judge : next = le lecteur a un bouton « suivant » (une liste de lecture, jamais
// un fil) ; tabs = les titres des onglets affichés.
func (s *socialMemory) judge(app, title, artist string, playing, next bool, tabs func() []string, now time.Time) bool {
	if socialVideo(app, title, artist) {
		return true
	}
	t := plainTitle(title)
	if t == "" {
		return false
	}
	k := t + "|" + artist
	was, known := s.seen[k]
	if known && !was || !known && !playing { // en pause et jamais vue jouer : rien à en dire
		return false
	}
	verdict, feed := false, false
	for _, tab := range tabs() {
		social := socialVideo(app, tab, "")
		if strings.Contains(plainTitle(tab), t) { // l'onglet même de la vidéo
			verdict, feed = social, false
			known = false
			break
		}
		feed = feed || social
	}
	if known {
		return was
	}
	if feed {
		verdict = !next && s.ready && now.Sub(s.ended) > socialFollow
	}
	if s.seen == nil {
		s.seen = map[string]bool{}
	}
	if len(s.seen) > 200 { // les vidéos gardées comptent plus : une peut encore jouer derrière
		maps.DeleteFunc(s.seen, func(_ string, social bool) bool { return social })
	}
	if len(s.seen) > 1000 {
		clear(s.seen)
	}
	s.seen[k] = verdict
	return verdict
}

// kept : la vidéo finalement montrée, à chaque relevé.
func (s *socialMemory) kept(m MediaInfo, now time.Time) {
	s.ready = true
	if isBrowserApp(m.App) && m.DurationMs > 0 && m.PositionMs > m.DurationMs-8000 {
		s.ended = now
	}
}

// tabTitle : le titre d'une fenêtre de navigateur, sans le nom du navigateur
// (« Accueil / X – Helium », « … - Google Chrome »).
func tabTitle(window string) string {
	for _, sep := range []string{" – ", " — ", " - "} {
		if i := strings.LastIndex(window, sep); i > 0 {
			end := window[i+len(sep):]
			if isBrowserApp(end) || strings.EqualFold(end, "Mozilla Firefox") {
				return strings.TrimSpace(window[:i])
			}
		}
	}
	return window
}
