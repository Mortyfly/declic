package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// ---------------------------------------------------------------------------
// Boutons à états : une touche qui montre où on en est (Wi-Fi coupé, clavier
// FR, micro coupé, OBS qui enregistre…) et dont l'apparence change avec.
//
// L'état vient soit de Windows ou d'une connexion (source « wifi »,
// « keyboard », « obs.recording »… : Declic le lit, l'affichage reste juste
// même si on change ailleurs), soit de Declic lui-même (source vide : état
// retenu, avancé par l'étape « Changer l'état du bouton »).

type BtnState struct {
	ID    string `json:"id"`
	Name  string `json:"name"`            // affiché sur la touche
	Glyph string `json:"glyph,omitempty"` // icône, « t:FR » (texte ou emoji), « letter »
	Color string `json:"color,omitempty"`
	Image string `json:"image,omitempty"` // image perso (voir images.go)
}

type StateButton struct {
	Source string     `json:"source"` // "" : retenu par Declic ; « app » : appli ouverte ou fermée
	States []BtnState `json:"states"`
	App    *AppRef    `json:"app,omitempty"` // pour la source « app »
}

// AppRef : une appli à surveiller, ouvrir et fermer.
type AppRef struct {
	Name    string `json:"name,omitempty"`
	Target  string `json:"target"`  // ce qu'on ouvre (exe, raccourci, appli du Store)
	Process string `json:"process"` // nom du programme (Gestionnaire des tâches)
}

// processNameOf : « C:\…\WordCraft.lnk », « WordCraft.exe », « wordcraft »
// → « WordCraft » (nom du programme, sans .exe).
func processNameOf(s string) string {
	s = strings.Trim(strings.TrimSpace(s), `"`)
	if s == "" {
		return ""
	}
	if strings.EqualFold(filepath.Ext(s), ".lnk") {
		if t := lnkTarget(s); t != "" {
			s = t
		}
	}
	if i := strings.LastIndexAny(s, `\/`); i >= 0 {
		s = s[i+1:]
	}
	if strings.EqualFold(filepath.Ext(s), ".exe") || strings.EqualFold(filepath.Ext(s), ".lnk") {
		s = s[:len(s)-4]
	}
	return s
}

// appSource : la source « Appli ouverte ou fermée » d'un bouton.
func appSource(a *AppRef) *btnSource {
	if a == nil || strings.TrimSpace(a.Process) == "" {
		return nil
	}
	proc := normProc(a.Process)
	return &btnSource{ID: "app:" + proc,
		read: func() (string, error) {
			names, err := plat.ProcessNames()
			if err != nil {
				return "", err
			}
			if names[proc] {
				return "on", nil
			}
			return "off", nil
		},
		set: func(s string) error {
			if s == "on" {
				t := strings.TrimSpace(a.Target)
				if t == "" {
					t = a.Process
				}
				return plat.Open(t, "")
			}
			return plat.CloseApp(a.Process)
		}}
}

func sourceFor(sb *StateButton) *btnSource {
	if sb.Source == "app" {
		return appSource(sb.App)
	}
	return findSource(sb.Source)
}

// btnSource : un état lisible (et modifiable) de Windows ou d'une connexion.
type btnSource struct {
	ID       string     `json:"id"`
	Name     string     `json:"name"`
	Group    string     `json:"group"`
	Help     string     `json:"help,omitempty"`
	Defaults []BtnState `json:"states"` // états proposés, avec leur apparence
	read     func() (string, error)
	set      func(state string) error
}

var errNoSource = errors.New("source d'état inconnue")

// Sources de Windows (les connexions s'ajoutent dans buttonSources).
func systemSources() []*btnSource {
	onOff := func(on, off BtnState) []BtnState {
		on.ID, off.ID = "on", "off"
		return []BtnState{on, off}
	}
	bool2 := func(b bool) string {
		if b {
			return "on"
		}
		return "off"
	}
	src := []*btnSource{
		{ID: "wifi", Name: T("Wi-Fi allumé ou coupé"), Group: T("Windows"),
			Defaults: onOff(BtnState{Name: "Wi-Fi", Glyph: "wifi", Color: "#007AFF"}, BtnState{Name: T("Wi-Fi coupé"), Glyph: "wifioff", Color: "#8E8E93"}),
			read:     func() (string, error) { on, err := plat.WifiRadio(); return bool2(on), err },
			set:      func(s string) error { return plat.SetWifiRadio(s == "on") }},
		{ID: "sound", Name: T("Son du PC coupé ou non"), Group: T("Windows"),
			Defaults: onOff(BtnState{Name: T("Son"), Glyph: "volume", Color: "#34C759"}, BtnState{Name: T("Son coupé"), Glyph: "mute", Color: "#FF3B30"}),
			read:     func() (string, error) { m, err := plat.AudioMuted(false); return bool2(!m), err },
			set:      func(s string) error { return plat.SetAudioMuted(false, s == "off") }},
		{ID: "mic", Name: T("Micro coupé ou non"), Group: T("Windows"), Help: T("Le micro par défaut de Windows, pour toutes les applis."),
			Defaults: onOff(BtnState{Name: T("Micro"), Glyph: "mic", Color: "#34C759"}, BtnState{Name: T("Micro coupé"), Glyph: "micoff", Color: "#FF3B30"}),
			read:     func() (string, error) { m, err := plat.AudioMuted(true); return bool2(!m), err },
			set:      func(s string) error { return plat.SetAudioMuted(true, s == "off") }},
		{ID: "media", Name: T("Lecture ou pause (musique, vidéo)"), Group: T("Windows"), Help: T("L'appli qui joue en ce moment : Spotify, YouTube dans le navigateur, VLC…"),
			Defaults: []BtnState{{ID: "playing", Name: T("Pause"), Glyph: "pause", Color: "#FF2D55"}, {ID: "paused", Name: T("Lecture"), Glyph: "play", Color: "#8E8E93"}},
			read: func() (string, error) {
				playing, err := plat.MediaPlaying()
				if playing {
					return "playing", err
				}
				return "paused", err
			},
			set: func(string) error { return plat.Media("playpause", 1) }},
		{ID: "theme", Name: T("Mode clair ou sombre"), Group: T("Windows"),
			Defaults: []BtnState{{ID: "light", Name: T("Mode clair"), Glyph: "brightness", Color: "#FF9500"}, {ID: "dark", Name: T("Mode sombre"), Glyph: "moon", Color: "#3A3A3C"}},
			read: func() (string, error) {
				light, err := plat.ThemeLight()
				if light {
					return "light", err
				}
				return "dark", err
			},
			set: func(s string) error { return plat.SetTheme(s) }},
	}
	// Appli ouverte ou fermée (l'appli se choisit dans le bouton).
	src = append(src, &btnSource{ID: "app", Name: T("Appli ouverte ou fermée"), Group: T("Windows"),
		Help:     T("Un appui ouvre l'appli, ou la ferme si elle tourne déjà. La touche suit l'appli, même ouverte ou fermée ailleurs."),
		Defaults: onOff(BtnState{Name: T("Ouverte"), Glyph: "bolt", Color: "#34C759"}, BtnState{Name: T("Fermée"), Glyph: "bolt", Color: "#8E8E93"}),
		read:     func() (string, error) { return "", errors.New(T("appli à choisir")) },
		set:      func(string) error { return errors.New(T("appli à choisir")) }})
	// Langue du clavier : un état par disposition installée.
	kb := &btnSource{ID: "keyboard", Name: T("Langue du clavier"), Group: T("Windows"), Help: T("Un état par langue installée dans Windows ; chaque appui passe à la suivante.")}
	if list, _, err := plat.KeyboardLayouts(); err == nil {
		colors := []string{"#007AFF", "#FF9500", "#34C759", "#AF52DE", "#FF2D55"}
		for i, l := range list {
			kb.Defaults = append(kb.Defaults, BtnState{ID: l.ID, Name: l.Name, Glyph: "t:" + l.Short, Color: colors[i%len(colors)]})
		}
	}
	kb.read = func() (string, error) { _, cur, err := plat.KeyboardLayouts(); return cur, err }
	kb.set = func(s string) error { return plat.SetKeyboardLayout(s) }
	// Sortie audio : un état par sortie active (casque, enceintes, écran…).
	au := &btnSource{ID: "audio_out", Name: T("Sortie audio (casque, enceintes…)"), Group: T("Windows"),
		Help: T("Un état par sortie audio branchée ; chaque appui passe à la suivante. La touche montre celle qui joue.")}
	colors := []string{"#5856D6", "#34C759", "#FF9500", "#007AFF", "#FF2D55"}
	for i, d := range audioOutsCached() {
		glyph := "volume"
		if n := fold(d.Name); strings.Contains(n, "casque") || strings.Contains(n, "head") || strings.Contains(n, "ecouteur") || strings.Contains(n, "earbud") || strings.Contains(n, "airpods") {
			glyph = "headphone"
		}
		au.Defaults = append(au.Defaults, BtnState{ID: d.Name, Name: audioShortName(d.Name), Glyph: glyph, Color: colors[i%len(colors)]})
	}
	au.read = func() (string, error) {
		for _, d := range audioOutsCached() {
			if d.Default {
				return d.Name, nil
			}
		}
		return "", errors.New(T("aucune sortie audio trouvée"))
	}
	au.set = func(s string) error {
		_, err := plat.SetAudioDevice(false, s)
		audioOuts.mu.Lock()
		audioOuts.at = time.Time{}
		audioOuts.mu.Unlock()
		return err
	}
	return append(src, kb, au)
}

// audioShortName : « Casque (WH-1000XM4 Stereo) » → « WH-1000XM4 Stereo » ;
// le nom entre parenthèses est celui de l'appareil.
func audioShortName(n string) string {
	if i, j := strings.Index(n, "("), strings.LastIndex(n, ")"); i >= 0 && j > i+1 {
		return strings.TrimSpace(n[i+1 : j])
	}
	return n
}

// Sorties audio relues au plus toutes les 3 secondes (les boutons à états
// les demandent à chaque rafraîchissement).
var audioOuts struct {
	mu   sync.Mutex
	at   time.Time
	list []AudioDevice
}

func audioOutsCached() []AudioDevice {
	audioOuts.mu.Lock()
	defer audioOuts.mu.Unlock()
	if time.Since(audioOuts.at) < 3*time.Second {
		return audioOuts.list
	}
	list, err := plat.AudioDevices(false)
	if err == nil {
		audioOuts.list = list
	}
	audioOuts.at = time.Now()
	return audioOuts.list
}

// pluginSources : les états oui / non des connexions actives (OBS…).
func pluginSources() []*btnSource {
	var out []*btnSource
	for _, v := range plugins.Views() {
		if !v.Enabled {
			continue
		}
		for _, st := range v.States {
			if st.Kind != "bool" {
				continue
			}
			id, pid, st := v.ID+"."+st.ID, v.ID, st
			on := BtnState{ID: "on", Name: T(firstNonEmpty(st.OnName, st.Name)), Glyph: firstNonEmpty(st.Glyph, v.Glyph), Color: firstNonEmpty(st.OnColor, "#FF3B30")}
			off := BtnState{ID: "off", Name: T(firstNonEmpty(st.OffName, st.Name)), Glyph: firstNonEmpty(st.Glyph, v.Glyph), Color: "#8E8E93"}
			out = append(out, &btnSource{ID: id, Name: T(st.Name), Group: v.Name, Defaults: []BtnState{on, off},
				read: func() (string, error) {
					val, ok := plugins.State(id)
					if !ok {
						return "", errors.New(T("connexion désactivée"))
					}
					if isYes(val) {
						return "on", nil
					}
					return "off", nil
				},
				set: func(s string) error {
					call := st.SetOff
					if s == "on" {
						call = st.SetOn
					}
					if call == nil {
						return fmt.Errorf(T("« %s » ne se change pas depuis Declic"), st.Name)
					}
					ctx, cancel := contextTimeout(20 * time.Second)
					defer cancel()
					_, err := plugins.Do(ctx, pid, call.Action, call.Params)
					return err
				}})
		}
	}
	return out
}

func buttonSources() []*btnSource { return append(systemSources(), pluginSources()...) }

func findSource(id string) *btnSource {
	if id == "" {
		return nil
	}
	if strings.Contains(id, ".") {
		for _, s := range pluginSources() {
			if s.ID == id {
				return s
			}
		}
		return nil
	}
	for _, s := range systemSources() {
		if s.ID == id {
			return s
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// États retenus par Declic (etats.json) et lecture des sources (cache court).

type buttonStore struct {
	mu    sync.Mutex
	path  string
	memo  map[string]string // raccourci → état
	cache map[string]cachedState
}

type cachedState struct {
	val string
	err error
	at  time.Time
}

var buttons = &buttonStore{memo: map[string]string{}, cache: map[string]cachedState{}}

func (b *buttonStore) open(dir string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.path = filepath.Join(dir, "etats.json")
	if data, err := os.ReadFile(b.path); err == nil {
		_ = json.Unmarshal(data, &b.memo)
	}
	if b.memo == nil {
		b.memo = map[string]string{}
	}
}

func (b *buttonStore) saveLocked() {
	if b.path == "" {
		return
	}
	data, _ := json.MarshalIndent(b.memo, "", "  ")
	_ = writeFileAtomic(b.path, data)
}

// readSource lit une source (au plus une lecture par demi-seconde).
func (b *buttonStore) readSource(src *btnSource) (string, error) {
	b.mu.Lock()
	c, ok := b.cache[src.ID]
	b.mu.Unlock()
	if ok && time.Since(c.at) < 500*time.Millisecond {
		return c.val, c.err
	}
	v, err := src.read()
	b.mu.Lock()
	b.cache[src.ID] = cachedState{v, err, time.Now()}
	b.mu.Unlock()
	return v, err
}

func (b *buttonStore) forget(source string) {
	b.mu.Lock()
	delete(b.cache, source)
	b.mu.Unlock()
}

// Current : l'état actuel d'un bouton (indice dans sb.States, -1 si inconnu).
func (b *buttonStore) Current(sc *Shortcut) (int, error) {
	sb := sc.States
	if sb == nil || len(sb.States) == 0 {
		return -1, errors.New(T("ce raccourci n'est pas un bouton à états"))
	}
	var id string
	if sb.Source == "" {
		b.mu.Lock()
		id = b.memo[sc.ID]
		b.mu.Unlock()
		if id == "" {
			return 0, nil
		}
	} else {
		src := sourceFor(sb)
		if src == nil {
			if sb.Source == "app" {
				return -1, errors.New(T("appli à choisir dans la section « Bouton à états »"))
			}
			return -1, errNoSource
		}
		v, err := b.readSource(src)
		if err != nil {
			return -1, err
		}
		id = v
	}
	for i, s := range sb.States {
		if strings.EqualFold(s.ID, id) {
			return i, nil
		}
	}
	if sb.Source == "" {
		return 0, nil
	}
	return -1, fmt.Errorf(T("état « %s » sans apparence dans ce bouton"), id)
}

// Set fait passer le bouton à un état (et change vraiment Wi-Fi, clavier…).
func (b *buttonStore) Set(sc *Shortcut, id string) error {
	sb := sc.States
	if sb == nil {
		return errors.New(T("ce raccourci n'est pas un bouton à états"))
	}
	if sb.Source == "" {
		b.mu.Lock()
		b.memo[sc.ID] = id
		b.saveLocked()
		b.mu.Unlock()
		return nil
	}
	src := sourceFor(sb)
	if src == nil {
		if sb.Source == "app" {
			return errors.New(T("appli à choisir dans la section « Bouton à états »"))
		}
		return errNoSource
	}
	err := src.set(id)
	b.mu.Lock()
	if err == nil { // Windows met parfois un instant à suivre : on retient le nouvel état
		b.cache[src.ID] = cachedState{val: id, at: time.Now().Add(time.Second)}
	} else {
		delete(b.cache, src.ID)
	}
	b.mu.Unlock()
	return err
}

// Remove oublie l'état retenu d'un raccourci supprimé.
func (b *buttonStore) Remove(id string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, ok := b.memo[id]; ok {
		delete(b.memo, id)
		b.saveLocked()
	}
}

// ButtonFace : ce qu'une touche affiche maintenant.
type ButtonFace struct {
	State string `json:"state,omitempty"`
	Name  string `json:"name"`
	Glyph string `json:"glyph"`
	Code  string `json:"code,omitempty"`
	Color string `json:"color"`
	Image string `json:"image,omitempty"`
	Index int    `json:"index"`
	Count int    `json:"count,omitempty"`
	Error string `json:"error,omitempty"`
}

func faceOf(sc *Shortcut) ButtonFace {
	f := ButtonFace{Name: sc.Name, Glyph: sc.Glyph, Color: sc.Color, Image: sc.Image, Index: -1}
	if sc.States == nil || len(sc.States.States) == 0 {
		f.Code, _ = glyphCode(f.Glyph)
		return f
	}
	f.Count = len(sc.States.States)
	i, err := buttons.Current(sc)
	if err != nil {
		f.Error = err.Error()
	}
	if i >= 0 {
		s := sc.States.States[i]
		f.State, f.Index = s.ID, i
		if s.Name != "" {
			f.Name = s.Name
		}
		if s.Glyph != "" {
			f.Glyph, f.Image = s.Glyph, ""
		}
		if s.Image != "" {
			f.Image = s.Image
		}
		if s.Color != "" {
			f.Color = s.Color
		}
	}
	f.Code, _ = glyphCode(f.Glyph)
	return f
}

// Faces : l'apparence actuelle des boutons à états (keep : lesquels).
func Faces(list []*Shortcut, keep func(*Shortcut) bool) map[string]ButtonFace {
	out := map[string]ButtonFace{}
	for _, sc := range list {
		if sc.States != nil && (keep == nil || keep(sc)) {
			out[sc.ID] = faceOf(sc)
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// Étapes : « Selon l'état du bouton » (bloc) et « Changer l'état du bouton ».

func (e *Engine) execStateSwitch(n *node, def *ActionDef, rc *runCtx) error {
	if rc.sc == nil || rc.sc.States == nil {
		return &stepError{n.idx, def.Name, errors.New(T("à utiliser dans un bouton à états (section « Bouton à états » du raccourci)"))}
	}
	i, err := buttons.Current(rc.sc)
	if err != nil {
		return &stepError{n.idx, def.Name, err}
	}
	cur := rc.sc.States.States[i]
	for _, c := range n.cases {
		if strings.EqualFold(c.label, cur.ID) {
			rc.addLog(fmt.Sprintf("%d. %s — « %s »", n.idx+1, def.Name, cur.Name))
			return e.execNodes(c.body, rc)
		}
	}
	rc.addLog(fmt.Sprintf("%d. %s — « %s » : rien à faire", n.idx+1, def.Name, cur.Name))
	return nil
}

// execSysState : Wi-Fi, micro, langue du clavier (aussi hors bouton à états).
func (e *Engine) execSysState(a Action, def *ActionDef, rc *runCtx) (string, error) {
	op := param(a, def, "op")
	switch a.Type {
	case "wifi":
		on := op == "on"
		if op == "toggle" || op == "" {
			cur, err := plat.WifiRadio()
			if err != nil {
				return "", err
			}
			on = !cur
		}
		buttons.forget("wifi")
		return "", plat.SetWifiRadio(on)
	case "mic":
		mute := op == "mute"
		if op == "toggle" || op == "" {
			cur, err := plat.AudioMuted(true)
			if err != nil {
				return "", err
			}
			mute = !cur
		}
		buttons.forget("mic")
		return "", plat.SetAudioMuted(true, mute)
	case "keyboard_layout":
		list, cur, err := plat.KeyboardLayouts()
		if err != nil {
			return "", err
		}
		want := strings.TrimSpace(rc.expand(param(a, def, "lang")))
		target := -1
		for i, l := range list {
			if want == "" && strings.EqualFold(l.ID, cur) {
				target = (i + 1) % len(list)
			}
			if want != "" && (strings.EqualFold(want, l.Short) || strings.EqualFold(want, l.ID) || strings.EqualFold(want, l.Name) ||
				strings.EqualFold(want, localeOf(l))) {
				target = i
				break
			}
		}
		if target < 0 {
			if want != "" {
				return "", fmt.Errorf(T("langue de clavier « %s » non installée dans Windows"), want)
			}
			target = 0
		}
		buttons.forget("keyboard")
		return list[target].Name, plat.SetKeyboardLayout(list[target].ID)
	}
	return "", nil
}

// localeOf : « fr » pour une disposition « FR » ou « FR2 ».
func localeOf(l KbLayout) string { return strings.TrimRight(strings.ToLower(l.Short), "0123456789") }

func (e *Engine) execStateSet(a Action, def *ActionDef, rc *runCtx) (string, error) {
	sc := rc.sc
	if sc == nil || sc.States == nil || len(sc.States.States) == 0 {
		return "", errors.New(T("à utiliser dans un bouton à états (section « Bouton à états » du raccourci)"))
	}
	states := sc.States.States
	target := -1
	switch op := param(a, def, "op"); op {
	case "next", "prev", "":
		i, err := buttons.Current(sc)
		if err != nil && sc.States.Source != "" {
			return "", err
		}
		if i < 0 {
			i = 0
		}
		if op == "prev" {
			target = (i - 1 + len(states)) % len(states)
		} else {
			target = (i + 1) % len(states)
		}
	default: // un état précis
		for i, s := range states {
			if strings.EqualFold(s.ID, op) {
				target = i
			}
		}
		if target < 0 {
			return "", fmt.Errorf(T("état inconnu « %s »"), op)
		}
	}
	if err := buttons.Set(sc, states[target].ID); err != nil {
		return "", err
	}
	return states[target].Name, nil
}

var catalogButtons = []ActionDef{
	{Type: "state_switch", Name: "Selon l'état du bouton", Category: catLogic, Glyph: "sync",
		Description: "Dans un bouton à états : des étapes différentes pour chaque état (allumé, coupé, FR, EN…).",
		Summary:     "état actuel"},
	{Type: "state_case", Name: "Quand l'état est", Category: catHidden, Glyph: "sync",
		Fields: []Field{{Key: "label", Label: "État", Kind: "buttonstate"}}},
	{Type: "endstate", Name: "Fin de « Selon l'état »", Category: catHidden, Glyph: "sync"},
	{Type: "wifi", Name: "Wi-Fi", Category: catSystem, Glyph: "wifi",
		Description: "Allume ou coupe le Wi-Fi du PC.", Summary: "{op}",
		Fields: []Field{{Key: "op", Label: "Action", Kind: "select", Default: "toggle", Options: opts("toggle", "Allumer ou couper", "on", "Allumer", "off", "Couper")}}},
	{Type: "mic", Name: "Micro", Category: catSystem, Glyph: "mic",
		Description: "Coupe ou rétablit le micro par défaut de Windows, pour toutes les applis.", Summary: "{op}",
		Fields: []Field{{Key: "op", Label: "Action", Kind: "select", Default: "toggle", Options: opts("toggle", "Couper ou rétablir", "mute", "Couper", "unmute", "Rétablir")}}},
	{Type: "keyboard_layout", Name: "Langue du clavier", Category: catSystem, Glyph: "keyboard",
		Description: "Passe le clavier à la langue suivante (FR, EN…), ou à une langue précise. Le nom de la langue devient le résultat.",
		Produces:    true, Summary: "{lang}",
		Fields: []Field{{Key: "lang", Label: "Langue", Kind: "text", Template: true, Placeholder: "vide = la suivante ; sinon FR, EN, de-DE…"}}},
	{Type: "state_set", Name: "Changer l'état du bouton", Category: catLogic, Glyph: "refresh",
		Description: "Passe le bouton à l'état suivant, ou à un état précis. Pour le Wi-Fi, le clavier, le micro… Windows change vraiment avec. Le nom du nouvel état devient le résultat.",
		Produces:    true, Summary: "{op}",
		Fields: []Field{{Key: "op", Label: "Vers", Kind: "buttonstate", Default: "next"}}},
}
