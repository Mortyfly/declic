package main

import (
	"net/http"
	"runtime"
	"runtime/debug"
	"strings"
	"sync/atomic"
	"time"
)

// ---------------------------------------------------------------------------
// Au repos, Declic rend sa mémoire : après quelques minutes sans raccourci ni
// fenêtre active, les caches inutilisés partent, la mémoire libérée par Go
// retourne à Windows, et les pages que Declic ne touche plus sortent de sa
// mémoire de travail (elles reviennent à la demande, sans rien perdre).

var lastActivity atomic.Int64 // dernière activité (millisecondes Unix)

func noteActivity() { lastActivity.Store(time.Now().UnixMilli()) }

// pollingRequest (serveur local) : relevé automatique fait en boucle par un autre programme
// (lecture en cours, widget d'un plugin, lus toutes les 2 s par un shell ou
// une barre de widgets). Il ne compte pas comme une activité : sinon Declic
// ne passerait jamais au repos tant que ce programme tourne.
func pollingRequest(r *http.Request) bool {
	if strings.HasPrefix(r.URL.Path, "/ext/") { // l'extension de navigateur donne de ses nouvelles
		return true
	}
	if r.Method != http.MethodGet {
		return false
	}
	switch r.URL.Path {
	case "/api/media", "/api/media/art", "/api/pwidget",
		// Relevés des widgets et de la mascotte, fenêtre de Declic ouverte.
		"/api/media/queue", "/api/media/volume", "/api/media/wave", "/api/audio/live", "/api/perf", "/api/net", "/api/volume", "/api/game",
		"/api/batteries", "/api/weather", "/api/buttons", "/api/clic", "/api/activity", "/api/nav", "/api/power/status",
		"/api/obs", "/api/vars", "/api/clip", "/api/launcher/recents", "/api/history", "/api/pen":
		return true
	}
	return false
}

const (
	idleCheckEvery = 2 * time.Minute
	idleAfter      = 4 * time.Minute
	// Toujours au repos : la mémoire est rendue de nouveau de temps en temps
	// (les relevés des autres programmes en reprennent un peu).
	idleRetrimEvery = 30 * time.Minute
)

// idleTrimDue : faut-il rendre la mémoire maintenant ? first : premier
// passage de cette période de repos (noté dans le journal).
func idleTrimDue(now time.Time, last, trimmedFor int64, trimmedAt time.Time) (due, first bool) {
	if now.Sub(time.UnixMilli(last)) < idleAfter {
		return false, false
	}
	if last != trimmedFor {
		return true, true
	}
	return now.Sub(trimmedAt) >= idleRetrimEvery, false
}

func startIdleTrim() {
	noteActivity()
	go func() {
		trimmedFor := int64(0) // activité dont la période de repos a déjà commencé
		var trimmedAt time.Time
		for {
			time.Sleep(idleCheckEvery)
			expireSounds(10 * time.Minute)
			last := lastActivity.Load()
			due, first := idleTrimDue(time.Now(), last, trimmedFor, trimmedAt)
			if !due || soundsPlaying() { // jamais pendant un son : il grésillerait
				continue
			}
			trimmedFor, trimmedAt = last, time.Now()
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			trimIcons(1 << 20)
			debug.FreeOSMemory()
			trimWorkingSet()
			runtime.ReadMemStats(&after)
			if first {
				logf("au repos : mémoire rendue à Windows (tas %d → %d Ko)", (before.HeapSys-before.HeapReleased)/1024, (after.HeapSys-after.HeapReleased)/1024)
			}
		}
	}()
}
