package edge

import (
	"errors"
	"unsafe"
)

// Ajout de Déclic : mise en sommeil d'une vue cachée (ICoreWebView2_3
// TrySuspend / Resume). Une vue endormie libère l'essentiel de sa mémoire
// et ne consomme plus de processeur ; elle se réveille à l'affichage.

type trySuspendHandlerVtbl struct {
	_IUnknownVtbl
	Invoke ComProc
}

type trySuspendHandler struct {
	vtbl *trySuspendHandlerVtbl
}

var suspendHandlerFn = trySuspendHandlerVtbl{
	_IUnknownVtbl{
		NewComProc(func(this, refiid, object uintptr) uintptr {
			if object != 0 {
				*(*uintptr)(unsafe.Pointer(object)) = this
			}
			return 0
		}),
		NewComProc(func(this uintptr) uintptr { return 1 }),
		NewComProc(func(this uintptr) uintptr { return 1 }),
	},
	NewComProc(func(this, errorCode, isSuccessful uintptr) uintptr { return 0 }),
}

// Gardé en vie pour toute la durée du processus : WebView2 le rappelle.
var suspendHandler = &trySuspendHandler{vtbl: &suspendHandlerFn}

// TrySuspend endort la vue ; elle doit être cachée (IsVisible à faux).
func (e *Chromium) TrySuspend() error {
	if e.webview == nil {
		return errors.New("vue absente")
	}
	wv3 := e.webview.GetICoreWebView2_3()
	if wv3 == nil {
		return errors.New("WebView2 trop ancien pour la mise en sommeil")
	}
	defer wv3.vtbl.Release.Call(uintptr(unsafe.Pointer(wv3)))
	if hr, _, _ := wv3.vtbl.TrySuspend.Call(uintptr(unsafe.Pointer(wv3)), uintptr(unsafe.Pointer(suspendHandler))); hr != 0 {
		return errors.New("mise en sommeil refusée")
	}
	return nil
}

// Resume réveille la vue (sans effet si elle ne dort pas).
func (e *Chromium) Resume() error {
	if e.webview == nil {
		return errors.New("vue absente")
	}
	wv3 := e.webview.GetICoreWebView2_3()
	if wv3 == nil {
		return nil
	}
	defer wv3.vtbl.Release.Call(uintptr(unsafe.Pointer(wv3)))
	_, _, _ = wv3.vtbl.Resume.Call(uintptr(unsafe.Pointer(wv3)))
	return nil
}
