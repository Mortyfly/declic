package main

import (
	"sort"
	"strings"
	"sync"
	"unicode/utf8"
)

// ---------------------------------------------------------------------------
// Abréviations : on tape « ;adr » n'importe où, Déclic le remplace par le
// texte complet. Seules les dernières touches tapées sont gardées en mémoire
// (jamais écrites ni envoyées), le temps de reconnaître une abréviation.

type Abbrev struct {
	Key      string `json:"key"`
	Text     string `json:"text"`
	Disabled bool   `json:"disabled,omitempty"`
}

const expanderBuf = 48

type expander struct {
	mu      sync.Mutex
	buf     []rune
	list    []Abbrev // actives, la plus longue d'abord
	pending *Abbrev  // reconnue, mais début d'une abréviation plus longue
	after   string   // tapé depuis l'abréviation en attente
}

func (x *expander) Set(list []Abbrev) {
	act := []Abbrev{}
	for _, a := range list {
		if !a.Disabled && utf8.RuneCountInString(a.Key) >= 2 && a.Text != "" {
			act = append(act, a)
		}
	}
	sort.SliceStable(act, func(i, j int) bool { return utf8.RuneCountInString(act[i].Key) > utf8.RuneCountInString(act[j].Key) })
	x.mu.Lock()
	x.list, x.buf, x.pending, x.after = act, nil, nil, ""
	x.mu.Unlock()
}

func (x *expander) Active() bool {
	x.mu.Lock()
	defer x.mu.Unlock()
	return len(x.list) > 0
}

func (x *expander) Reset() {
	x.mu.Lock()
	x.buf, x.pending, x.after = x.buf[:0], nil, ""
	x.mu.Unlock()
}

func (x *expander) Backspace() {
	x.mu.Lock()
	if len(x.buf) > 0 {
		x.buf = x.buf[:len(x.buf)-1]
	}
	if x.pending != nil {
		if r := []rune(x.after); len(r) > 0 {
			x.after = string(r[:len(r)-1])
		} else {
			x.pending = nil
		}
	}
	x.mu.Unlock()
}

// Feed ajoute un caractère tapé ; renvoie l'abréviation reconnue s'il y en a
// une, et ce qui a été tapé après elle (à retaper derrière le texte).
// « ;a » et « ;adr » coexistent : « ;a » attend de voir si « ;adr » arrive.
func (x *expander) Feed(r rune) (Abbrev, string, bool) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if r < ' ' {
		x.buf, x.pending, x.after = x.buf[:0], nil, ""
		return Abbrev{}, "", false
	}
	x.buf = append(x.buf, r)
	if len(x.buf) > expanderBuf {
		x.buf = append(x.buf[:0], x.buf[len(x.buf)-expanderBuf:]...)
	}
	s := string(x.buf)
	var hit *Abbrev
	for i := range x.list {
		if strings.HasSuffix(s, x.list[i].Key) {
			hit = &x.list[i]
			break
		}
	}
	if x.pending != nil {
		x.after += string(r)
		if hit != nil && len(hit.Key) > len(x.pending.Key) {
			x.pending, x.after = nil, ""
			return x.fire(*hit, "")
		}
		prefix := x.pending.Key + x.after
		for _, a := range x.list {
			if len(a.Key) > len(prefix) && strings.HasPrefix(a.Key, prefix) {
				return Abbrev{}, "", false // on se dirige peut-être vers une plus longue
			}
		}
		p, after := *x.pending, x.after
		x.pending, x.after = nil, ""
		return x.fire(p, after)
	}
	if hit == nil {
		return Abbrev{}, "", false
	}
	for _, a := range x.list {
		if len(a.Key) > len(hit.Key) && strings.HasPrefix(a.Key, hit.Key) {
			h := *hit
			x.pending, x.after = &h, ""
			return Abbrev{}, "", false
		}
	}
	return x.fire(*hit, "")
}

func (x *expander) fire(a Abbrev, after string) (Abbrev, string, bool) {
	x.buf = x.buf[:0]
	return a, after, true
}

// cleanAbbrevs : abréviations valides, sans doublon, en nombre raisonnable.
func cleanAbbrevs(in []Abbrev) []Abbrev {
	out := []Abbrev{}
	seen := map[string]bool{}
	for _, a := range in {
		a.Key = strings.TrimSpace(a.Key)
		if a.Key == "" || strings.ContainsAny(a.Key, "\r\n\t") || utf8.RuneCountInString(a.Key) > 30 || seen[a.Key] {
			continue
		}
		if len(a.Text) > 20000 {
			a.Text = a.Text[:20000]
		}
		seen[a.Key] = true
		out = append(out, a)
		if len(out) >= 500 {
			break
		}
	}
	return out
}

// expandAbbrev remplace les variables ({{date}}, {{presse-papier}}…) du texte.
func (a *App) expandAbbrev(text string) string {
	rc := &runCtx{vars: map[string]string{}, source: "abréviation"}
	return rc.expand(text)
}

// applyAbbrevs met à jour la surveillance du clavier selon les réglages.
func (a *App) applyAbbrevs() {
	cfg := a.store.Config()
	list := cfg.Abbrevs
	if !cfg.AbbrevsOn() {
		list = nil
	}
	plat.SetAbbreviations(list, a.expandAbbrev)
	plat.SetWinKeyLauncher(cfg.LauncherWinKey && cfg.ModuleOn("search"), func() { plat.ShowPalette(a.editorURL() + "palette") })
}
