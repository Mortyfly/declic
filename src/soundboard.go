package main

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ---------------------------------------------------------------------------
// Soundboard : un dossier de sons devient des touches (PC et téléphone).
// Chaque son part sur la sortie audio choisie : l'entrée d'un câble virtuel
// (VB-CABLE, Voicemeeter…) que Discord, OBS ou un jeu prennent comme micro ;
// « m'entendre aussi » le joue en même temps sur la sortie habituelle.

var soundExts = map[string]bool{".mp3": true, ".wav": true, ".m4a": true, ".aac": true, ".wma": true, ".flac": true, ".ogg": true, ".opus": true}

// pcmSound : un son décodé, en PCM 16 bits.
type pcmSound struct {
	Data     []byte
	Channels int
	Rate     int
	Gain     float64 // niveau d'origine, si le son dépassait le maximum (0 ou 1 : tel quel)
}

func (s *pcmSound) Duration() time.Duration {
	if s.Rate == 0 || s.Channels == 0 {
		return 0
	}
	return time.Duration(float64(len(s.Data)/(2*s.Channels)) / float64(s.Rate) * float64(time.Second))
}

// scaled : copie au volume demandé (0 à 1), sans saturation.
func (s *pcmSound) scaled(volume float64) []byte {
	if volume >= 0.999 || volume < 0 {
		return s.Data
	}
	out := make([]byte, len(s.Data))
	for i := 0; i+1 < len(s.Data); i += 2 {
		v := float64(int16(binary.LittleEndian.Uint16(s.Data[i:]))) * volume
		binary.LittleEndian.PutUint16(out[i:], uint16(int16(math.Max(-32768, math.Min(32767, v)))))
	}
	return out
}

// toPCM16 : 8, 16, 24 ou 32 bits entiers → 16 bits.
func toPCM16(raw []byte, ch, rate, bits int) (*pcmSound, error) {
	bps := bits / 8
	if bps == 0 || ch == 0 {
		return nil, errors.New(T("format audio non pris en charge"))
	}
	n := len(raw) / bps
	if n*2 > soundMaxPCM {
		return nil, errors.New(T("son trop long pour la soundboard (20 minutes au plus)"))
	}
	if bits == 16 {
		return &pcmSound{Data: raw[:n*2], Channels: ch, Rate: rate}, nil
	}
	out := make([]byte, n*2)
	for i := 0; i < n; i++ {
		var v int16
		p := raw[i*bps:]
		switch bits {
		case 8:
			v = int16(int(p[0])-128) << 8
		case 24:
			v = int16(uint16(p[1]) | uint16(p[2])<<8)
		case 32:
			v = int16(binary.LittleEndian.Uint32(p) >> 16)
		}
		binary.LittleEndian.PutUint16(out[i*2:], uint16(v))
	}
	return &pcmSound{Data: out, Channels: ch, Rate: rate}, nil
}

// Touches de la soundboard (au-delà, le widget deviendrait illisible).
const soundMaxButtons = 300

// soundLabel : « filthy_frank-oh_my_god.mp3 » → « Filthy frank oh my god ».
func soundLabel(path string) string {
	n := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	n = strings.Join(strings.Fields(strings.NewReplacer("_", " ", "-", " ").Replace(n)), " ")
	if n == "" {
		return filepath.Base(path)
	}
	r := []rune(n)
	return preview(strings.ToUpper(string(r[:1]))+string(r[1:]), 40)
}

// Lecture remplaçable dans les tests.
var (
	soundDecode  = decodeSound
	soundPlay    = playPCM
	soundOutList = soundOutputs
)

// Sons décodés gardés en mémoire (touches rejouées tout de suite).
type soundCacheEntry struct {
	s    *pcmSound
	mod  time.Time
	used time.Time
}

var sounds = struct {
	mu      sync.Mutex
	cache   map[string]*soundCacheEntry
	playing map[int]chan struct{}
	seq     int
}{cache: map[string]*soundCacheEntry{}, playing: map[int]chan struct{}{}}

const soundCacheMax = 96 << 20

func loadSound(path string) (*pcmSound, error) {
	st, err := os.Stat(path)
	if err != nil || st.IsDir() {
		return nil, fmt.Errorf(T("son introuvable : %s"), path)
	}
	sounds.mu.Lock()
	if e := sounds.cache[path]; e != nil && e.mod.Equal(st.ModTime()) {
		e.used = time.Now()
		sounds.mu.Unlock()
		return e.s, nil
	}
	sounds.mu.Unlock()
	s, err := soundDecode(path)
	if err != nil {
		return nil, err
	}
	sounds.mu.Lock()
	defer sounds.mu.Unlock()
	sounds.cache[path] = &soundCacheEntry{s: s, mod: st.ModTime(), used: time.Now()}
	for {
		total := 0
		var old string
		var oldAt time.Time
		for k, e := range sounds.cache {
			total += len(e.s.Data)
			if old == "" || e.used.Before(oldAt) {
				old, oldAt = k, e.used
			}
		}
		if total <= soundCacheMax || len(sounds.cache) <= 1 {
			break
		}
		delete(sounds.cache, old)
	}
	return s, nil
}

// expireSounds : les sons décodés qui n'ont pas servi depuis un moment sortent de la mémoire.
func expireSounds(unused time.Duration) {
	sounds.mu.Lock()
	defer sounds.mu.Unlock()
	for k, e := range sounds.cache {
		if time.Since(e.used) > unused {
			delete(sounds.cache, k)
		}
	}
}

// playSound lance le son (sans attendre la fin) ; renvoie quand la lecture a démarré.
// monitorVolume : le volume sur la sortie habituelle quand le son y joue aussi
// (« M'entendre aussi ») ; négatif = le même que volume.
func playSound(path, output string, volume, monitorVolume float64, monitor, exclusive bool) error {
	s, err := loadSound(path)
	if err != nil {
		return err
	}
	if exclusive {
		stopSounds()
	}
	stop := make(chan struct{})
	sounds.mu.Lock()
	sounds.seq++
	id := sounds.seq
	sounds.playing[id] = stop
	sounds.mu.Unlock()
	outs := []string{output}
	if monitor && strings.TrimSpace(output) != "" {
		outs = append(outs, "") // aussi sur la sortie par défaut
	}
	play := soundPlay
	errc := make(chan error, len(outs))
	var wg sync.WaitGroup
	for _, o := range outs {
		wg.Add(1)
		go func(o string) {
			defer wg.Done()
			v := volume
			if o == "" && o != output && monitorVolume >= 0 {
				v = monitorVolume
			}
			errc <- play(s, o, v, stop)
		}(o)
	}
	go func() {
		wg.Wait()
		sounds.mu.Lock()
		delete(sounds.playing, id)
		sounds.mu.Unlock()
		close(errc)
	}()
	// Une erreur d'ouverture arrive tout de suite ; sinon, c'est parti.
	select {
	case err := <-errc:
		if err != nil {
			return err
		}
	case <-time.After(150 * time.Millisecond):
	}
	return nil
}

func stopSounds() int {
	sounds.mu.Lock()
	defer sounds.mu.Unlock()
	n := len(sounds.playing)
	for id, ch := range sounds.playing {
		close(ch)
		delete(sounds.playing, id)
	}
	return n
}

func soundsPlaying() bool {
	sounds.mu.Lock()
	defer sounds.mu.Unlock()
	return len(sounds.playing) > 0
}

// ---------------------------------------------------------------------------
// La connexion « Soundboard ».

var soundboardManifest = &PluginManifest{
	ID: "soundboard", Name: "Soundboard", Version: "1.0", Author: "Declic", Glyph: "music", Color: "#FF2D55",
	Description: "Un dossier de sons devient des touches, sur le PC et le téléphone. Chaque son part dans Discord, OBS ou un jeu par un câble audio virtuel.",
	Link:        "https://vb-audio.com/Cable/",
	Help: "1. Mettre les sons (mp3, wav, m4a, flac…) dans un dossier, et l'indiquer ici : chaque son devient une touche du widget Soundboard. " +
		"2. Pour que les autres les entendent : installer un câble audio virtuel (VB-CABLE, gratuit, ou Voicemeeter), choisir sa sortie « CABLE Input » ici, " +
		"et dans Discord (Paramètres › Voix et vidéo) ou OBS, prendre « CABLE Output » comme micro. Avec Voicemeeter, la voix et les sons se mélangent. " +
		"Sans câble virtuel, les sons passent seulement dans les enceintes ou le casque.",
	Settings: []Field{
		{Key: "folder", Label: "Dossier des sons", Kind: "text", Pick: "folder", Help: "Chaque fichier son de ce dossier devient une touche (300 au plus, par ordre alphabétique)."},
		{Key: "output", Label: "Sortie audio des sons", Kind: "text", Suggest: "outputs", Help: "Vide : la sortie habituelle. Pour Discord ou OBS : l'entrée du câble virtuel (CABLE Input…)."},
		{Key: "volume", Label: "Volume pour les autres (%)", Kind: "text", Help: "Le son envoyé sur la sortie choisie : avec un câble virtuel, ce qu'entendent Discord, OBS ou le jeu. 100 par défaut ; le baisser si les autres trouvent les sons trop forts."},
		{Key: "monitor", Label: "M'entendre aussi", Kind: "bool", Help: "Le son joue aussi sur la sortie habituelle (casque, enceintes), pour l'entendre soi-même."},
		{Key: "monitorVolume", Label: "Volume dans mon casque (%)", Kind: "text", Help: "Avec « M'entendre aussi » : le son sur la sortie habituelle, réglé à part. Vide : le même que pour les autres."},
	},
	Actions: []PluginAction{
		{ID: "play", Name: "Jouer un son (Soundboard)", Glyph: "music", Summary: "{sound}",
			Description: "Joue un son du dossier (ou un fichier) sur la sortie choisie.",
			Fields: []Field{
				{Key: "sound", Label: "Son (nom dans le dossier, ou chemin)", Kind: "text", Template: true, Suggest: "sounds"},
				{Key: "output", Label: "Sortie (vide = celle des réglages)", Kind: "text", Suggest: "outputs"},
				{Key: "volume", Label: "Volume % (vide = celui des réglages)", Kind: "text", Template: true},
				{Key: "mode", Label: "Si un son joue déjà", Kind: "select", Default: "mix", Options: opts("mix", "Les superposer", "replace", "L'arrêter")},
			}},
		{ID: "stop", Name: "Arrêter les sons (Soundboard)", Glyph: "pause", Description: "Coupe tous les sons en cours.", Fields: []Field{}},
	},
	States: []PluginState{{ID: "playing", Name: "Un son joue", Kind: "bool"}},
}

type soundboardPlugin struct {
	mu       sync.Mutex
	settings map[string]string
	cancel   context.CancelFunc
	list     []string
	listAt   time.Time
	listDir  string
}

var soundboardPluginImpl = registerBuiltin(&soundboardPlugin{})

// Manifest : le widget a une touche par son du dossier.
func (sb *soundboardPlugin) Manifest() *PluginManifest {
	m := *soundboardManifest
	var btns []PluginButton
	for _, f := range sb.files() {
		btns = append(btns, PluginButton{Label: soundLabel(f), Action: "play", Params: map[string]string{"sound": filepath.Base(f)}})
	}
	btns = append(btns, PluginButton{Label: "Stop", Action: "stop", State: "playing", Alert: true, Pin: true})
	m.Widgets = []PluginWidget{{ID: "sons", Name: "Soundboard", Kind: "buttons", Buttons: btns}}
	return &m
}

func (sb *soundboardPlugin) setting(k string) string {
	sb.mu.Lock()
	defer sb.mu.Unlock()
	return strings.TrimSpace(sb.settings[k])
}

// files : les sons du dossier (relus toutes les 5 secondes au plus).
func (sb *soundboardPlugin) files() []string {
	sb.mu.Lock()
	defer sb.mu.Unlock()
	dir := expandWinEnv(strings.TrimSpace(sb.settings["folder"]))
	if dir == "" {
		return nil
	}
	if dir == sb.listDir && time.Since(sb.listAt) < 5*time.Second {
		return sb.list
	}
	var out []string
	if entries, err := os.ReadDir(dir); err == nil {
		for _, e := range entries {
			if !e.IsDir() && soundExts[strings.ToLower(filepath.Ext(e.Name()))] {
				out = append(out, filepath.Join(dir, e.Name()))
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return fold(filepath.Base(out[i])) < fold(filepath.Base(out[j])) })
	if len(out) > soundMaxButtons {
		out = out[:soundMaxButtons]
	}
	sb.list, sb.listAt, sb.listDir = out, time.Now(), dir
	return out
}

func (sb *soundboardPlugin) Start(settings map[string]string, host *pluginHost) {
	ctx, cancel := context.WithCancel(context.Background())
	sb.mu.Lock()
	sb.settings, sb.cancel, sb.listAt = settings, cancel, time.Time{}
	sb.mu.Unlock()
	dir := expandWinEnv(strings.TrimSpace(settings["folder"]))
	switch {
	case dir == "":
		host.Status("waiting", T("Indiquer le dossier des sons."))
	case len(sb.files()) == 0:
		host.Status("waiting", T("Aucun son dans ce dossier (mp3, wav, m4a, flac…)."))
	default:
		host.Status("ok", fmt.Sprintf(T("%d son(s) prêts."), len(sb.files())))
	}
	if o := strings.TrimSpace(settings["output"]); o != "" {
		if _, err := soundOutputID(o); err != nil {
			host.Status("error", err.Error())
		}
	}
	safeGo("soundboard", func() {
		last := false
		for {
			if p := soundsPlaying(); p != last {
				host.SetBool("playing", p)
				last = p
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(300 * time.Millisecond):
			}
		}
	})
	host.SetBool("playing", false)
}

func (sb *soundboardPlugin) Stop() {
	sb.mu.Lock()
	if sb.cancel != nil {
		sb.cancel()
		sb.cancel = nil
	}
	sb.mu.Unlock()
	stopSounds()
}

// resolve : un nom du dossier (avec ou sans extension) ou un chemin.
func (sb *soundboardPlugin) resolve(q string) (string, error) {
	q = strings.Trim(strings.TrimSpace(q), `"`)
	if q == "" {
		return "", errors.New(T("son à choisir"))
	}
	if filepath.IsAbs(q) {
		return q, nil
	}
	fq := fold(q)
	for _, f := range sb.files() {
		b := filepath.Base(f)
		if fold(b) == fq || fold(strings.TrimSuffix(b, filepath.Ext(b))) == fq {
			return f, nil
		}
	}
	for _, f := range sb.files() {
		if strings.Contains(fold(filepath.Base(f)), fq) {
			return f, nil
		}
	}
	return "", fmt.Errorf(T("son introuvable dans le dossier : %s"), q)
}

func (sb *soundboardPlugin) Do(ctx context.Context, action string, params map[string]string) (string, error) {
	switch action {
	case "play":
		path, err := sb.resolve(params["sound"])
		if err != nil {
			return "", err
		}
		output := strings.TrimSpace(params["output"])
		if output == "" {
			output = sb.setting("output")
		}
		vol := 100.0
		for _, v := range []string{params["volume"], sb.setting("volume")} {
			if n, ok := parsePercent(v); ok {
				vol = n
				break
			}
		}
		monitor := isYes(sb.setting("monitor"))
		mon := -1.0
		if n, ok := parsePercent(sb.setting("monitorVolume")); ok {
			mon = math.Max(0, math.Min(n, 100)) / 100
		}
		if err := playSound(path, output, math.Max(0, math.Min(vol, 100))/100, mon, monitor, params["mode"] == "replace"); err != nil {
			return "", err
		}
		return filepath.Base(path), nil
	case "stop":
		return strconv.Itoa(stopSounds()), nil
	}
	return "", errors.New(T("action inconnue"))
}

func (sb *soundboardPlugin) Options(ctx context.Context, source string) ([]string, error) {
	switch source {
	case "outputs":
		return soundOutList(), nil
	case "sounds":
		var out []string
		for _, f := range sb.files() {
			out = append(out, filepath.Base(f))
		}
		return out, nil
	}
	return nil, nil
}

// parsePercent : « 50 », « 50 % », « 37,5 ». ok = false si vide ou illisible.
func parsePercent(v string) (float64, bool) {
	v = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(strings.ReplaceAll(v, ",", ".")), "%"))
	if v == "" {
		return 0, false
	}
	n, err := strconv.ParseFloat(v, 64)
	return n, err == nil
}
