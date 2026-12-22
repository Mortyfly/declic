package main

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ---------------------------------------------------------------------------
// Déclencheurs 0.6 : appareils (Bluetooth, USB…), Wi-Fi, alimentation,
// verrouillage, inactivité, écrans, nouveaux fichiers, presse-papier.

func init() {
	for k, v := range map[string]string{
		"device_on":     "à la connexion d'un appareil",
		"device_off":    "à la déconnexion d'un appareil",
		"wifi_on":       "à la connexion à un Wi-Fi",
		"wifi_off":      "à la déconnexion d'un Wi-Fi",
		"power_ac":      "au branchement du chargeur",
		"power_battery": "au passage sur batterie",
		"battery_low":   "quand la batterie est faible",
		"lock":          "au verrouillage du PC",
		"unlock":        "au déverrouillage du PC",
		"idle":          "après une inactivité",
		"display_on":    "au branchement d'un écran",
		"display_off":   "au débranchement d'un écran",
		"folder_file":   "à l'arrivée d'un fichier dans un dossier",
		"clipboard":     "quand je copie",
		"webhook":       "à l'appel de son adresse web",
	} {
		triggerLabels[k] = v
	}
}

type folderMemo struct {
	known   map[string]int64
	pending map[string]int64
	resync  bool
}

type sensors struct {
	mu        sync.Mutex
	stInit    bool
	st        SenseState
	idleFired map[string]bool
	devInit   bool
	devices   map[string]int
	devTrig   map[string]*devTrigState // par automatisation « appareil »
	sys       *systemSensors
	ssidInit  bool
	ssid      string
	folders   map[string]*folderMemo
	clipInit  bool
	clipSeq   uint32
	busy      map[string]bool
}

func (a *Automations) sense() *sensors {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.sn == nil {
		a.sn = &sensors{idleFired: map[string]bool{}, devices: map[string]int{}, devTrig: map[string]*devTrigState{}, folders: map[string]*folderMemo{}, busy: map[string]bool{}}
	}
	return a.sn
}

// matchAny : « airpods, casque » ; insensible à la casse ; vide = tout.
func matchAny(list, name string) bool {
	if strings.TrimSpace(list) == "" {
		return true
	}
	n := strings.ToLower(foldName(name))
	for _, p := range strings.FieldsFunc(list, func(r rune) bool { return r == ',' || r == ';' }) {
		if p = strings.ToLower(foldName(strings.TrimSpace(p))); p != "" && strings.Contains(n, p) {
			return true
		}
	}
	return false
}

// fireEach lance chaque raccourci au plus une fois : pick choisit l'entrée
// (et "" , false pour ne pas lancer) pour chacun de ses déclencheurs du type.
func (a *Automations) fireEach(kind string, pick func(t Trigger, i int, sc *Shortcut) (string, bool)) int {
	n := 0
	for _, sc := range a.app.store.List() {
		for i, t := range sc.Triggers {
			if t.Disabled || t.Type != kind {
				continue
			}
			input, ok := pick(t, i, sc)
			if !ok {
				continue
			}
			logf("automatisation « %s » : %s %s", sc.Name, triggerLabels[kind], input)
			n++
			a.runGuarded(sc, input, kind)
			break
		}
	}
	return n
}

// runGuarded : un raccourci lancé par un capteur ne se relance pas lui-même
// (fichier qu'il crée dans le dossier surveillé, texte qu'il copie…).
func (a *Automations) runGuarded(sc *Shortcut, input, kind string) {
	s := a.sense()
	s.mu.Lock()
	if s.busy[sc.ID] {
		s.mu.Unlock()
		return
	}
	s.busy[sc.ID] = true
	s.mu.Unlock()
	pl := plat
	go func() {
		a.app.engine.Run(sc, input, "automatisation")
		seq := pl.ClipboardSeq()
		s.mu.Lock()
		delete(s.busy, sc.ID)
		switch kind {
		case "clipboard": // ce que le raccourci a copié ne le relance pas
			s.clipSeq = seq
		case "folder_file": // ni les fichiers qu'il a créés dans le dossier
			for _, f := range s.folders {
				f.resync = true
			}
		}
		s.mu.Unlock()
	}()
}

func (a *Automations) checkSense() {
	if !a.needs("power_ac", "power_battery", "battery_low", "lock", "unlock", "idle", "display_on", "display_off") {
		return
	}
	st := plat.Sense()
	s := a.sense()
	s.mu.Lock()
	prev, first := s.st, !s.stInit
	s.st, s.stInit = st, true
	s.mu.Unlock()
	if first {
		return
	}
	if prev.AC >= 0 && st.AC >= 0 && prev.AC != st.AC {
		kind := "power_battery"
		if st.AC == 1 {
			kind = "power_ac"
		}
		a.fireEach(kind, func(Trigger, int, *Shortcut) (string, bool) { return strconv.Itoa(st.Battery), true })
	}
	if st.AC == 0 && st.Battery >= 0 && prev.Battery >= 0 {
		a.fireEach("battery_low", func(t Trigger, _ int, _ *Shortcut) (string, bool) {
			lvl := t.Level
			if lvl <= 0 {
				lvl = 20
			}
			return strconv.Itoa(st.Battery), prev.Battery >= lvl && st.Battery < lvl
		})
	}
	if prev.Locked != st.Locked {
		kind := "unlock"
		if st.Locked {
			kind = "lock"
		}
		a.fireEach(kind, func(Trigger, int, *Shortcut) (string, bool) { return "", true })
	}
	if st.Monitors != prev.Monitors && prev.Monitors > 0 && st.Monitors > 0 {
		kind := "display_off"
		if st.Monitors > prev.Monitors {
			kind = "display_on"
		}
		a.fireEach(kind, func(Trigger, int, *Shortcut) (string, bool) { return strconv.Itoa(st.Monitors), true })
	}
	// Inactivité : une fois par période d'absence.
	a.fireEach("idle", func(t Trigger, i int, sc *Shortcut) (string, bool) {
		mins := t.Level
		if mins <= 0 {
			mins = 10
		}
		key := sc.ID + "#" + strconv.Itoa(i)
		s.mu.Lock()
		defer s.mu.Unlock()
		if st.IdleSec < 20 {
			delete(s.idleFired, key)
			return "", false
		}
		if st.IdleSec >= mins*60 && !s.idleFired[key] {
			s.idleFired[key] = true
			return strconv.Itoa(mins), true
		}
		return "", false
	})
}

// deviceCounts : nombre d'appareils par nom (un nom peut revenir plusieurs fois).
func deviceCounts(list []string) map[string]int {
	m := map[string]int{}
	for _, d := range list {
		m[d]++
	}
	return m
}

// devTrigState : ce qu'une automatisation « appareil » voit de SON appareil.
type devTrigState struct {
	count  int       // nombre d'entrées correspondantes, retenu (-1 : pas encore relevé)
	low    int       // relevés consécutifs en dessous (anti-rebond des départs)
	lastUp time.Time // dernière hausse : les hausses groupées ne comptent qu'une fois
	lastDn time.Time // dernier départ retenu
}

// Un casque qui se connecte fait apparaître ses entrées en plusieurs temps
// (lien Bluetooth, sortie stéréo, mains libres…) : les hausses rapprochées
// forment une seule arrivée.
const devGroup = 12 * time.Second

// devClock : l'heure (remplacée dans les tests).
var devClock = time.Now

// checkDevices : chaque automatisation « appareil » suit le nombre d'entrées
// Windows qui correspondent à SON appareil (lien Bluetooth, sorties audio,
// périphérique USB…). Une hausse est une arrivée, une baisse confirmée sur
// deux relevés un départ. Aucun signal n'est cru sur parole : un casque
// appairé garde des entrées présentes même éteint, et l'indicateur
// « connecté » du Bluetooth n'est pas fiable sur tous les PC ; seul le
// changement compte. Une coupure d'un seul relevé (Windows recrée les sorties
// audio quand un autre appareil se connecte) ne déclenche rien.
func (a *Automations) checkDevices() {
	if !a.needs("device_on", "device_off") {
		return
	}
	list := plat.Devices()
	now := deviceCounts(list)
	s := a.sense()
	s.mu.Lock()
	prev, first := s.devices, !s.devInit
	s.devices, s.devInit = now, true
	s.mu.Unlock()
	if !first {
		// Journal (diagnostic) : ce qui est apparu ou parti.
		var on, off []string
		for k, n := range now {
			if n > prev[k] {
				on = append(on, k)
			}
		}
		for k, n := range prev {
			if n > now[k] {
				off = append(off, k)
			}
		}
		sort.Strings(on)
		sort.Strings(off)
		if len(on) > 0 {
			logf("appareils connectés : %q", on)
		}
		if len(off) > 0 {
			logf("appareils déconnectés : %q", off)
		}
	}
	type fire struct {
		sc   *Shortcut
		kind string
		name string
	}
	var fires []fire
	t0 := devClock()
	seen := map[string]bool{}
	for _, sc := range a.app.store.List() {
		for i, t := range sc.Triggers {
			if t.Disabled || (t.Type != "device_on" && t.Type != "device_off") || strings.TrimSpace(t.Match) == "" {
				continue
			}
			key := sc.ID + "#" + strconv.Itoa(i) + "#" + t.Type + "#" + t.Match
			seen[key] = true
			cur, name := 0, ""
			var names []string
			for _, d := range list {
				if !matchAny(t.Match, d) {
					continue
				}
				cur++
				names = append(names, d)
				if name == "" || strings.HasPrefix(d, "Bluetooth : ") {
					name = strings.TrimPrefix(d, "Bluetooth : ")
				}
			}
			s.mu.Lock()
			st := s.devTrig[key]
			if st == nil {
				st = &devTrigState{count: -1}
				s.devTrig[key] = st
			}
			switch {
			case st.count < 0: // premier relevé : l'état de départ
				st.count = cur
				logf("automatisation « %s » : appareil « %s » suivi, %d entrée(s) au départ %q", sc.Name, t.Match, cur, names)
			case cur > st.count:
				grouped := !st.lastUp.IsZero() && t0.Sub(st.lastUp) < devGroup
				logf("automatisation « %s » : appareil « %s » %d → %d entrée(s) %q", sc.Name, t.Match, st.count, cur, names)
				st.count, st.low, st.lastUp = cur, 0, t0
				if t.Type == "device_on" && !grouped {
					fires = append(fires, fire{sc, t.Type, name})
				}
			case cur < st.count:
				st.low++
				if st.low >= 2 {
					grouped := !st.lastDn.IsZero() && t0.Sub(st.lastDn) < devGroup
					logf("automatisation « %s » : appareil « %s » %d → %d entrée(s) %q", sc.Name, t.Match, st.count, cur, names)
					// Un vrai départ : la prochaine hausse sera une nouvelle arrivée.
					st.count, st.low, st.lastDn, st.lastUp = cur, 0, t0, time.Time{}
					if t.Type == "device_off" && !grouped {
						fires = append(fires, fire{sc, t.Type, strings.TrimSpace(t.Match)})
					}
				}
			default:
				st.low = 0
			}
			s.mu.Unlock()
		}
	}
	// Automatisations supprimées ou modifiées : leur suivi s'efface.
	s.mu.Lock()
	for k := range s.devTrig {
		if !seen[k] {
			delete(s.devTrig, k)
		}
	}
	s.mu.Unlock()
	for _, f := range fires {
		logf("automatisation « %s » : %s %s", f.sc.Name, triggerLabels[f.kind], f.name)
		a.runGuarded(f.sc, f.name, f.kind)
	}
}

func (a *Automations) checkWifi() {
	if !a.needs("wifi_on", "wifi_off") {
		return
	}
	cur := plat.WifiSSID()
	s := a.sense()
	s.mu.Lock()
	prev, first := s.ssid, !s.ssidInit
	s.ssid, s.ssidInit = cur, true
	s.mu.Unlock()
	if first || prev == cur {
		return
	}
	if prev != "" {
		a.fireEach("wifi_off", func(t Trigger, _ int, _ *Shortcut) (string, bool) { return prev, matchAny(t.Match, prev) })
	}
	if cur != "" {
		a.fireEach("wifi_on", func(t Trigger, _ int, _ *Shortcut) (string, bool) { return cur, matchAny(t.Match, cur) })
	}
}

var tempSuffixes = []string{".crdownload", ".part", ".partial", ".tmp", ".download", ".opdownload"}

func (a *Automations) watchedFolders() map[string]bool {
	out := map[string]bool{}
	rc := &runCtx{vars: map[string]string{}}
	for _, sc := range a.app.store.List() {
		for _, t := range sc.Triggers {
			if !t.Disabled && t.Type == "folder_file" && strings.TrimSpace(t.Folder) != "" {
				out[cleanPath(rc.expand(t.Folder))] = true
			}
		}
	}
	return out
}

func (a *Automations) checkFolders() {
	dirs := a.watchedFolders()
	s := a.sense()
	s.mu.Lock()
	for d := range s.folders {
		if !dirs[d] {
			delete(s.folders, d)
		}
	}
	s.mu.Unlock()
	rc := &runCtx{vars: map[string]string{}}
	for dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		cur := map[string]int64{}
		for _, e := range entries {
			name := e.Name()
			low := strings.ToLower(name)
			if e.IsDir() || strings.HasPrefix(name, "~$") || strings.HasPrefix(name, ".") {
				continue
			}
			skip := false
			for _, suf := range tempSuffixes {
				if strings.HasSuffix(low, suf) {
					skip = true
				}
			}
			if skip {
				continue
			}
			if info, err := e.Info(); err == nil {
				cur[name] = info.Size()
			}
		}
		s.mu.Lock()
		m := s.folders[dir]
		if m == nil || m.resync {
			s.folders[dir] = &folderMemo{known: cur, pending: map[string]int64{}}
			s.mu.Unlock()
			continue
		}
		var ready []string
		for name, size := range cur {
			if _, ok := m.known[name]; ok {
				continue
			}
			if ps, ok := m.pending[name]; ok && ps == size && size > 0 {
				ready = append(ready, name) // taille stable : fichier fini d'écrire
				m.known[name] = size
				delete(m.pending, name)
			} else {
				m.pending[name] = size
			}
		}
		for name := range m.known {
			if _, ok := cur[name]; !ok {
				delete(m.known, name)
			}
		}
		s.mu.Unlock()
		for _, name := range ready {
			full := filepath.Join(dir, name)
			a.fireEach("folder_file", func(t Trigger, _ int, _ *Shortcut) (string, bool) {
				if cleanPath(rc.expand(t.Folder)) != dir {
					return "", false
				}
				pat := strings.TrimSpace(t.Match)
				if pat == "" {
					return full, true
				}
				for _, p := range strings.FieldsFunc(pat, func(r rune) bool { return r == ',' || r == ';' }) {
					if ok, _ := filepath.Match(strings.ToLower(strings.TrimSpace(p)), strings.ToLower(name)); ok {
						return full, true
					}
				}
				return "", false
			})
		}
	}
}

func (a *Automations) checkClipboard() {
	if !a.needs("clipboard") {
		return
	}
	seq := plat.ClipboardSeq()
	s := a.sense()
	s.mu.Lock()
	first, same := !s.clipInit, s.clipSeq == seq
	s.clipSeq, s.clipInit = seq, true
	s.mu.Unlock()
	if first || same || plat.ClipboardSensitive() {
		return
	}
	text, _ := plat.ClipboardGet()
	var files []string
	var hasImg, filesRead, imgRead bool
	a.fireEach("clipboard", func(t Trigger, _ int, sc *Shortcut) (string, bool) {
		s.mu.Lock()
		busy := s.busy[sc.ID]
		s.mu.Unlock()
		if busy {
			return "", false
		}
		switch t.Op {
		case "text":
			return text, strings.TrimSpace(text) != ""
		case "contains":
			return text, text != "" && strings.TrimSpace(t.Match) != "" && matchAny(t.Match, text)
		case "image":
			if !imgRead {
				img, _ := plat.ClipboardImagePNG()
				hasImg, imgRead = img != nil, true
			}
			return "", hasImg
		case "files":
			if !filesRead {
				files, _ = plat.ClipboardFiles()
				filesRead = true
			}
			return strings.Join(files, "\n"), len(files) > 0
		default: // link
			return text, urlInText.MatchString(text)
		}
	})
}

// startSensors : relevés réguliers, seulement pour les déclencheurs utilisés.
func (a *Automations) startSensors() {
	go func() {
		fast := time.NewTicker(800 * time.Millisecond)
		mid := time.NewTicker(3 * time.Second)
		slow := time.NewTicker(10 * time.Second)
		defer fast.Stop()
		defer mid.Stop()
		defer slow.Stop()
		for {
			select {
			case <-a.stop:
				return
			case <-fast.C:
				a.checkClipboard()
				a.checkFocus()
			case now := <-mid.C:
				a.checkWake(now)
				a.checkSense()
				a.checkDevices()
				a.checkFolders()
				a.checkMedia()
				a.checkToasts()
				a.checkFast()
			case now := <-slow.C:
				a.checkWifi()
				a.checkInterval(now)
				a.checkBatteryFull()
				a.checkDeviceBatteries(now)
				go a.checkSun(now)
				go a.checkPages(now)
				go a.checkOnline() // le test de connexion peut prendre quelques secondes
			}
		}
	}()
}
