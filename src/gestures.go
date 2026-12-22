package main

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Enregistrer mes gestes : les clics, les touches et les applis deviennent un
// raccourci fait d'étapes ordinaires, à relire et à modifier.
//
// Règle de confidentialité : un texte n'est gardé que si Windows confirme que
// le champ est un champ de texte ordinaire. Mot de passe, terminal, champ
// inconnu : rien n'est retenu, une note le signale à sa place. Tout reste en
// mémoire jusqu'à l'arrêt, et rien n'est écouté en dehors de l'enregistrement.

// Gesture : un geste, tel que le rend la plateforme.
type Gesture struct {
	At     time.Time
	Kind   string // click, text, key
	Op     string // clic : click, right, middle, drag
	X, Y   int    // clic : depuis le coin de la fenêtre
	Name   string // texte du bouton cliqué, s'il en a un
	Proc   string // appli concernée
	Target string // programme de l'appli
	New    bool   // l'appli n'était pas ouverte au début
	Text   string // texte tapé (vide si Secret)
	Secret bool   // texte à ne pas garder
	Combo  string // touche ou combinaison
}

const (
	maxGestures  = 400
	gestureLimit = 10 * time.Minute
	doubleClick  = 500 * time.Millisecond
)

// gestureSteps transforme les gestes en étapes.
func gestureSteps(in []Gesture) []Action {
	out := []Action{}
	add := func(t string, kv ...string) {
		p := map[string]string{}
		for i := 0; i+1 < len(kv); i += 2 {
			p[kv[i]] = kv[i+1]
		}
		out = append(out, Action{Type: t, Params: p})
	}
	proc, opened := "", map[string]bool{}
	var last time.Time
	for i := 0; i < len(in); i++ {
		g := in[i]
		if g.Proc != "" && g.Proc != proc {
			if g.New && !opened[g.Proc] && g.Target != "" {
				target, args := sceneLaunch(g.Target)
				add("open", "target", target, "args", args)
				add("wait_for", "what", "app_open", "target", g.Proc, "timeout", "30", "onTimeout", "error")
				add("wait", "seconds", "2")
			} else {
				add("window", "op", "focus_app", "process", g.Proc)
			}
			opened[g.Proc], proc, last = true, g.Proc, g.At
		}
		// Une vraie pause est gardée (page qui charge…), sans dépasser 5 s. Un
		// bouton nommé n'en a pas besoin : l'étape attend qu'il apparaisse.
		if gap := g.At.Sub(last); !last.IsZero() && gap > 1500*time.Millisecond && (g.Kind != "click" || g.Name == "" || g.Op != "click") {
			add("wait", "seconds", strconv.Itoa(min(5, int(gap.Seconds()+0.5))))
		}
		last = g.At
		switch g.Kind {
		case "click":
			pos := []string{"pos", fmt.Sprintf("%d, %d", g.X, g.Y), "window", g.Proc}
			switch {
			case g.Op == "drag":
				add("comment", "text", T("Glisser-déposer non enregistré : à remplacer par une autre étape."))
			case g.Op == "click" && i+1 < len(in) && isDouble(g, in[i+1]):
				i++
				last = in[i].At
				add("mouse", append([]string{"op", "double"}, pos...)...)
			case g.Op == "click" && g.Name != "":
				add("click_button", "name", g.Name, "process", g.Proc)
			default:
				add("mouse", append([]string{"op", g.Op}, pos...)...)
			}
		case "text":
			text, secret := "", false
			for ; i < len(in) && in[i].Kind == "text" && (in[i].Proc == g.Proc); i++ {
				secret = secret || in[i].Secret
				if in[i].Text == "\b" {
					if r := []rune(text); len(r) > 0 {
						text = string(r[:len(r)-1])
					}
					continue
				}
				text += in[i].Text
				last = in[i].At
			}
			i--
			if secret {
				add("comment", "text", T("Texte non enregistré : mot de passe, ou champ que Windows ne reconnaît pas."))
				add("notify", "title", T("À taper maintenant"), "message", T("Ce texte n'est pas dans le raccourci (mot de passe ?). Le raccourci reprend dans 10 secondes."))
				add("wait", "seconds", "10")
			} else if text != "" {
				add("type_text", "text", text)
			}
		case "key":
			n := 1
			for i+1 < len(in) && in[i+1].Kind == "key" && in[i+1].Combo == g.Combo && in[i+1].Proc == g.Proc && n < 50 {
				i++
				n++
				last = in[i].At
			}
			if n > 2 {
				add("repeat", "count", strconv.Itoa(n))
				add("keys", "combo", g.Combo)
				add("endrepeat")
				break
			}
			for ; n > 0; n-- {
				add("keys", "combo", g.Combo)
			}
		}
	}
	return out
}

func isDouble(a, b Gesture) bool {
	near := func(x, y int) bool { return x-y < 6 && y-x < 6 }
	return b.Kind == "click" && b.Op == "click" && a.Proc == b.Proc && b.At.Sub(a.At) <= doubleClick && near(a.X, b.X) && near(a.Y, b.Y)
}

// secretName : un champ dont le nom annonce une donnée à ne pas garder, même
// si son contenu est affiché en clair.
func secretName(name string) bool {
	fold := strings.NewReplacer("é", "e", "è", "e", "ê", "e", "ñ", "n", "à", "a", "-", " ", "\u00a0", " ")
	n := strings.TrimSpace(fold.Replace(strings.ToLower(name)))
	for _, w := range []string{"mot de passe", "password", "passcode", "passphrase", "code secret", "code pin", "pin code", "code de securite", "cvv", "cvc", "carte bancaire", "numero de carte", "card number", "iban", "contrasena", "kennwort", "passwort", "one time", "code a usage unique", "2fa", "otp"} {
		if strings.Contains(n, w) {
			return true
		}
	}
	return n == "pin"
}

// gestureRecorder : un seul enregistrement à la fois.
type gestureRecorder struct {
	mu    sync.Mutex
	on    bool
	into  string // raccourci à compléter ("" : un nouveau)
	list  []Gesture
	stop  func()
	timer *time.Timer
	last  string // raccourci obtenu
}

var gestures gestureRecorder

func (a *App) startGestures(into string) error {
	g := &gestures
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.on {
		return errors.New(T("un enregistrement est déjà en cours"))
	}
	finish := func() { go a.stopGestures(true) }
	stop, err := plat.WatchGestures(func(x Gesture) {
		g.mu.Lock()
		full := len(g.list) >= maxGestures*10
		if g.on && !full {
			g.list = append(g.list, x)
		}
		g.mu.Unlock()
		if full {
			finish()
		}
	}, finish)
	if err != nil {
		return err
	}
	g.on, g.into, g.list, g.stop, g.last = true, into, nil, stop, ""
	g.timer = time.AfterFunc(gestureLimit, finish)
	return nil
}

// stopGestures arrête l'écoute et range les étapes dans un raccourci.
func (a *App) stopGestures(show bool) (*Shortcut, error) {
	g := &gestures
	g.mu.Lock()
	if !g.on {
		g.mu.Unlock()
		return nil, errors.New(T("aucun enregistrement en cours"))
	}
	stop := g.stop
	g.timer.Stop()
	g.mu.Unlock()
	stop() // rend la main une fois les derniers gestes transmis
	g.mu.Lock()
	list, into := g.list, g.into
	g.on, g.list, g.stop = false, nil, nil
	g.mu.Unlock()
	steps := gestureSteps(list)
	if len(steps) == 0 {
		if show {
			plat.Notify(T("Gestes enregistrés"), T("Aucun geste à garder."))
		}
		return nil, nil
	}
	if len(steps) > maxGestures {
		steps = steps[:maxGestures]
	}
	sc, ok := a.store.Get(into)
	if !ok {
		sc = &Shortcut{ID: newID(), Name: T("Mes gestes du") + " " + time.Now().Format("02/01 15:04"), Glyph: "record", Color: "#c2410c"}
	}
	sc.Actions = append(sc.Actions, steps...)
	if err := a.store.Put(sc); err != nil {
		return nil, err
	}
	g.mu.Lock()
	g.last = sc.ID
	g.mu.Unlock()
	if show && into == "" {
		plat.OpenEditorWindow(a.editorURL() + "#shortcuts/" + sc.ID)
	}
	return sc, nil
}

func (a *App) gestureRoutes(api *http.ServeMux) {
	api.HandleFunc("GET /api/gestures", func(w http.ResponseWriter, r *http.Request) {
		gestures.mu.Lock()
		defer gestures.mu.Unlock()
		writeJSON(w, 200, map[string]any{"on": gestures.on, "count": len(gestures.list), "shortcut": gestures.last})
	})
	api.HandleFunc("POST /api/gestures/start", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Into string }
		_ = readJSON(r, &body)
		if err := a.startGestures(body.Into); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		writeJSON(w, 200, map[string]any{"on": true})
	})
	api.HandleFunc("POST /api/gestures/stop", func(w http.ResponseWriter, r *http.Request) {
		sc, err := a.stopGestures(false)
		if err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		id := ""
		if sc != nil {
			id = sc.ID
		}
		writeJSON(w, 200, map[string]any{"shortcut": id})
	})
}
