package main

import (
	"net/http"
	"runtime"
	"runtime/debug"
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
	if r.Method != http.MethodGet {
		return false
	}
	switch r.URL.Path {
	case "/api/media", "/api/media/art", "/api/pwidget":
		return true
	}
	return false
}

const (
	idleCheckEvery = 2 * time.Minute
	idleAfter      = 4 * time.Minute
)

func startIdleTrim() {
	noteActivity()
	go func() {
		trimmed := int64(0) // activité déjà traitée
		for {
			time.Sleep(idleCheckEvery)
			expireSounds(10 * time.Minute)
			last := lastActivity.Load()
			if time.Since(time.UnixMilli(last)) < idleAfter || last == trimmed {
				continue
			}
			trimmed = last
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			debug.FreeOSMemory()
			trimWorkingSet()
			runtime.ReadMemStats(&after)
			logf("au repos : mémoire rendue à Windows (tas %d → %d Ko)", (before.HeapSys-before.HeapReleased)/1024, (after.HeapSys-after.HeapReleased)/1024)
		}
	}()
}
