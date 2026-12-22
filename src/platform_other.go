//go:build !windows

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// otherPlatform sert au développement et aux tests hors Windows :
// les actions système sont simulées et journalisées.
type otherPlatform struct {
	mu             sync.Mutex
	clipboard      string
	clipSeq        uint32
	Events         []string
	Procs          map[string]bool
	Image          []byte
	Files          []string
	Sensitive      bool
	NoMediaControl bool   // la commande directe du lecteur échoue (repli sur les touches)
	Active         string // appli au premier plan (vide : notepad.exe)
	AudioOut       string
	Bright         int
	Mode           DisplayMode
	Wins           []WindowInfo
	Choice         string
	Words          []OCRWord // mots « reconnus »
	Gestures       func(Gesture)
	Full           FullscreenInfo
	Basket         BasketDrop
	BasketOn       bool
	BasketN        int
	Toasts         []ToastInfo   // notifications affichées
	Pad            []string      // touches de manette enfoncées
	Places         []WindowState // fenêtres ouvertes
	Wall           string        // fond d'écran
	Buttons        []string      // boutons de la fenêtre active
	Folders        map[string]string
	State          SenseState
	DevList        []string
	Expander       expander
	SSID           string
	AppList        []AppEntry
	WinKey         bool
	// États simulés (boutons à états)
	WifiOff, Muted, MicMuted, Playing, Dark bool
	Layout                                  string
	Recent                                  []RecentFile
	Volume                                  int
	Sessions                                []AudioSession
	ExtExe                                  map[string]string
}

func (p *otherPlatform) RecentFiles() []RecentFile { return p.Recent }

func (p *otherPlatform) MasterVolume() (int, bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.Volume == 0 {
		p.Volume = 40
	}
	return p.Volume, p.Muted, nil
}
func (p *otherPlatform) SetMasterVolume(level int) error {
	p.mu.Lock()
	p.Volume = max(0, min(100, level))
	p.mu.Unlock()
	p.event("volume %d", level)
	return nil
}
func (p *otherPlatform) AudioSessions() ([]AudioSession, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.Sessions == nil {
		p.Sessions = []AudioSession{{Name: "Discord", Level: 80}, {Name: "Spotify", Level: 55}, {Name: "Sons système", Level: 100}}
	}
	return append([]AudioSession(nil), p.Sessions...), nil
}
func (p *otherPlatform) SetSessionVolume(name string, level, mute int) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := range p.Sessions {
		if strings.EqualFold(p.Sessions[i].Name, name) {
			if level >= 0 {
				p.Sessions[i].Level = level
			}
			if mute >= 0 {
				p.Sessions[i].Muted = mute == 1
			}
			return nil
		}
	}
	return fmt.Errorf("« %s » ne joue pas de son en ce moment", name)
}
func (p *otherPlatform) NetRates() NetInfo {
	return NetInfo{Down: 2.4e6, Up: 180e3, IP: "192.168.1.20", SSID: p.SSID}
}
func (p *otherPlatform) ExeForExt(ext string) string {
	return p.ExtExe[strings.ToLower(ext)]
}

func newPlatform() Platform { return &otherPlatform{} }

func (p *otherPlatform) event(f string, a ...any) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.Events = append(p.Events, fmt.Sprintf(f, a...))
	logf("[simulé] "+f, a...)
}

func (p *otherPlatform) Notify(t, m string) { p.event("notification %q %q", t, m) }
func (p *otherPlatform) ClipboardGet() (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.clipboard, nil
}
func (p *otherPlatform) ClipboardSet(s string) error {
	p.mu.Lock()
	p.clipboard = s
	p.Image = nil
	p.Files = nil
	p.clipSeq++
	p.mu.Unlock()
	p.event("presse-papier ← %q", s)
	return nil
}
func (p *otherPlatform) Open(t, a string) error  { p.event("ouvrir %q %q", t, a); return nil }
func (p *otherPlatform) SendKeys(c string) error { p.event("touches %q", c); return validateCombo(c) }
func (p *otherPlatform) Media(k string, n int) error {
	p.event("média %s ×%d", k, n)
	return nil
}
func (p *otherPlatform) System(c string) error     { p.event("système %s", c); return nil }
func (p *otherPlatform) PowerPlan(pl string) error { p.event("plan %s", pl); return nil }
func (p *otherPlatform) Ask(_ context.Context, q, d string) (string, bool, error) {
	p.event("question %q", q)
	return d, d != "", nil
}

var delayedVar = regexp.MustCompile(`!(DECLIC_V\d+)!`)

func (p *otherPlatform) Command(ctx context.Context, shell, script string, visible bool) *exec.Cmd {
	// Écriture de cmd (scriptvars.go) quand la simulation tourne sur Windows.
	script = delayedVar.ReplaceAllString(script, "${$1}")
	cmd := exec.CommandContext(ctx, "sh", "-c", script)
	cmd.WaitDelay = commandGrace
	return cmd
}
func (p *otherPlatform) CloseApp(n string) error {
	p.event("fermer l'appli %s", n)
	return nil
}

func (p *otherPlatform) KillProcess(n string) error {
	if n == "" {
		return errors.New("nom de processus vide")
	}
	p.event("fermer %s", n)
	return nil
}
func (p *otherPlatform) InstallIcon(sc *Shortcut, d, s bool) ([]string, error) {
	p.event("icône %s bureau=%v démarrer=%v", sc.Name, d, s)
	return nil, errors.New("disponible uniquement sous Windows")
}
func (p *otherPlatform) RemoveIcon(sc *Shortcut)         {}
func (p *otherPlatform) SetAutostart(bool) error         { return nil }
func (p *otherPlatform) OpenEditorWindow(url string)     { p.event("éditeur %s", url) }
func (p *otherPlatform) OpenFolder(path string)          { p.event("dossier %s", path) }
func (p *otherPlatform) RevealFile(path string)          { p.event("montrer %s", path) }
func (p *otherPlatform) RemoveAppShortcut()              { p.event("menu Démarrer retiré") }
func (p *otherPlatform) HotkeysChanged()                 { p.event("raccourcis clavier réinscrits") }
func (p *otherPlatform) HotkeyErrors() map[string]string { return map[string]string{} }
func (p *otherPlatform) Name() string                    { return "test" }

// runApp : hors Windows, pas de zone de notification, on attend simplement.
func runApp(app *App) { select {} }

func showFatal(msg string) {}

func (p *otherPlatform) ProcessNames() (map[string]bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := map[string]bool{}
	for k, v := range p.Procs {
		out[k] = v
	}
	return out, nil
}
func (p *otherPlatform) ClipboardSeq() uint32 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.clipSeq
}
func (p *otherPlatform) ClipboardSensitive() bool { return p.Sensitive }
func (p *otherPlatform) ClipboardSetSecret(t string) error {
	err := p.ClipboardSet(t)
	p.Sensitive = true
	return err
}
func (p *otherPlatform) ClipboardImagePNG() ([]byte, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.Image, nil
}
func (p *otherPlatform) LaunchScreenClip() error {
	p.event("capture de zone")
	go func() {
		p.mu.Lock()
		p.Image = []byte("\x89PNG-zone")
		p.clipSeq++
		p.mu.Unlock()
	}()
	return nil
}

// CaptureScreenPNG : une vraie petite image (200 × 100), pour le recadrage.
func (p *otherPlatform) CaptureScreenPNG() ([]byte, error) {
	img := image.NewRGBA(image.Rect(0, 0, 200, 100))
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes(), nil
}
func (p *otherPlatform) OCR(path string) (string, error) {
	p.event("ocr %s", path)
	return "texte reconnu", nil
}
func (p *otherPlatform) Choose(_ context.Context, prompt string, items []string) (string, bool, error) {
	p.event("choix %q", items)
	if p.Choice == "" {
		return "", false, nil
	}
	return p.Choice, true, nil
}
func (p *otherPlatform) KnownFolder(key string) string {
	if d, ok := p.Folders[key]; ok {
		return d
	}
	home, _ := os.UserHomeDir()
	names := map[string]string{"documents": "Documents", "pictures": "Pictures", "downloads": "Downloads", "desktop": "Desktop", "music": "Music", "videos": "Videos"}
	return filepath.Join(home, names[key])
}

func runWindow(url string) {}

func runPopup(url string) {}

func (p *otherPlatform) ClipboardSetImagePNG(png []byte) error {
	if _, _, err := decodeImage(png); err != nil {
		return err
	}
	p.mu.Lock()
	p.Image = png
	p.Files = nil
	p.clipboard = ""
	p.clipSeq++
	p.mu.Unlock()
	p.event("presse-papier ← image %d octets", len(png))
	return nil
}
func (p *otherPlatform) SetSendTo(enabled bool) error {
	p.event("envoyer vers %v", enabled)
	return nil
}

// ---------------------------------------------------------------- 0.4 (simulé)
func (p *otherPlatform) OpenAdmin(t, a string) error {
	p.event("ouvrir (admin) %q %q", t, a)
	return nil
}
func (p *otherPlatform) Trash(paths []string) error {
	dir := filepath.Join(os.TempDir(), "declic-corbeille")
	_ = os.MkdirAll(dir, 0o755)
	for _, x := range paths {
		if err := os.Rename(x, uniquePath(dir, filepath.Base(x))); err != nil {
			return err
		}
	}
	p.event("corbeille %d", len(paths))
	return nil
}
func (p *otherPlatform) ChooseFile(_ context.Context, prompt, mode, filter string) ([]string, bool, error) {
	p.event("choisir fichier %s", mode)
	if p.Choice == "" {
		return nil, false, nil
	}
	return strings.Split(p.Choice, "\n"), true, nil
}
func (p *otherPlatform) Alert(_ context.Context, t, m string) error {
	p.event("alerte %q %q", t, m)
	return nil
}
func (p *otherPlatform) Speak(_ context.Context, t string) error { p.event("voix %q", t); return nil }
func (p *otherPlatform) SetVolume(mode string, l int) error {
	p.event("volume %s %d", mode, l)
	if mode == "set" {
		p.mu.Lock()
		p.Volume = l
		p.mu.Unlock()
	}
	return nil
}
func (p *otherPlatform) SetTheme(m string) error {
	p.event("thème %s", m)
	p.mu.Lock()
	p.Dark = m == "dark" || (m == "toggle" && !p.Dark)
	p.mu.Unlock()
	return nil
}
func (p *otherPlatform) SetWallpaper(x string) error { p.event("fond %s", x); p.Wall = x; return nil }
func (p *otherPlatform) WindowOp(op, proc string) (string, error) {
	p.event("fenêtre %s %s", op, proc)
	if op == "active_app" {
		p.mu.Lock()
		a := p.Active
		p.mu.Unlock()
		if a == "" {
			a = "notepad.exe"
		}
		return a, nil
	}
	return "", nil
}
func (p *otherPlatform) SysInfo(w string) (string, error) { return "42", nil }
func (p *otherPlatform) EmptyTrash() error                { p.event("vider corbeille"); return nil }
func (p *otherPlatform) Reveal(x string)                  { p.event("révéler %s", x) }
func (p *otherPlatform) ShowPalette(u string)             { p.event("palette %s", u) }
func (p *otherPlatform) ClosePalette()                    { p.event("palette fermée") }
func (p *otherPlatform) RegisterFileType() error          { return nil }

func runPalette(url string) {}

func (p *otherPlatform) ClipboardFiles() ([]string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.Files...), nil
}
func (p *otherPlatform) ClipboardSetFiles(paths []string) error {
	p.mu.Lock()
	p.Files = append([]string(nil), paths...)
	p.Image = nil
	p.clipboard = ""
	p.clipSeq++
	p.mu.Unlock()
	p.event("presse-papier ← %d fichier(s)", len(paths))
	return nil
}

func (p *otherPlatform) StopOtherInstances() []string { return nil }

func (p *otherPlatform) SetFileMenu(entries []MenuEntry) error {
	p.event("menu clic droit : %d", len(entries))
	return nil
}
func (p *otherPlatform) SetClassicMenu(on bool) error { p.event("menu classique %v", on); return nil }
func (p *otherPlatform) ClassicMenu() bool            { return false }

func (p *otherPlatform) PDFRender(pdf, outDir, format string, scale float64) ([]string, error) {
	p.event("pdf → images %s", filepath.Base(pdf))
	out := filepath.Join(outDir, "page 1."+map[string]string{"png": "png"}[format]+map[bool]string{true: "jpg"}[format != "png"])
	return []string{out}, os.WriteFile(out, []byte("img"), 0o644)
}
func (p *otherPlatform) PDFText(pdf string) (string, error) {
	p.event("texte du pdf %s", filepath.Base(pdf))
	return "texte du PDF", nil
}
func (p *otherPlatform) OfficeToPDF(in, out string) error {
	p.event("office → pdf %s", filepath.Base(in))
	return errors.New("Microsoft Office ou LibreOffice introuvable sur ce PC")
}

func (p *otherPlatform) Sense() SenseState {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.State
}
func (p *otherPlatform) Devices() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.DevList...)
}
func (p *otherPlatform) WifiSSID() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.SSID
}

// EventsCopy : journal simulé, lisible sans course pendant que des tâches tournent.
func (p *otherPlatform) EventsCopy() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.Events...)
}

func (p *otherPlatform) ShowPopup(url string)       { p.event("fenêtre %s", url) }
func (p *otherPlatform) ActiveWindow() uintptr      { return 1 }
func (p *otherPlatform) CopyCombo(uintptr) string   { return "ctrl+c" }
func (p *otherPlatform) WaitKeysUp(_ time.Duration) {}
func (p *otherPlatform) SystemLanguage() string     { return langFromEnv() }
func (p *otherPlatform) FocusWindow(h uintptr)      { p.event("fenêtre devant %d", h) }
func (p *otherPlatform) SetAbbreviations(list []Abbrev, expand func(string) string) {
	p.Expander.Set(list)
	p.event("abréviations : %d", len(list))
}
func (p *otherPlatform) WifiPassword(ssid string) string {
	p.event("mot de passe wifi %s", ssid)
	return "motdepasse;1"
}

func (p *otherPlatform) Apps() []AppEntry {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]AppEntry(nil), p.AppList...)
}

func (p *otherPlatform) IconPNG(target string, size int) ([]byte, error) {
	return nil, errors.New("icônes indisponibles ici")
}

func (p *otherPlatform) ShellMenu(target string, x, y int) (bool, error) {
	p.event("menu clic droit %s (%d, %d)", target, x, y)
	return false, nil
}

func (p *otherPlatform) ShellVerb(verb, target string) error {
	p.event("verbe %s %s", verb, target)
	return nil
}

func (p *otherPlatform) SetWinKeyLauncher(on bool, open func()) {
	p.mu.Lock()
	p.WinKey = on
	p.mu.Unlock()
}

func (p *otherPlatform) Drives() []DriveInfo { return nil }

func (p *otherPlatform) SendToOK() bool { return true }

func (p *otherPlatform) Protect(b []byte) ([]byte, error)   { return append([]byte(nil), b...), nil }
func (p *otherPlatform) Unprotect(b []byte) ([]byte, error) { return append([]byte(nil), b...), nil }

func (p *otherPlatform) WifiRadio() (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return !p.WifiOff, nil
}
func (p *otherPlatform) SetWifiRadio(on bool) error {
	p.event("wifi %v", on)
	p.mu.Lock()
	p.WifiOff = !on
	p.mu.Unlock()
	return nil
}
func (p *otherPlatform) AudioMuted(capture bool) (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if capture {
		return p.MicMuted, nil
	}
	return p.Muted, nil
}
func (p *otherPlatform) SetAudioMuted(capture, mute bool) error {
	p.event("muet micro=%v %v", capture, mute)
	p.mu.Lock()
	if capture {
		p.MicMuted = mute
	} else {
		p.Muted = mute
	}
	p.mu.Unlock()
	return nil
}
func (p *otherPlatform) MediaPlaying() (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.Playing, nil
}
func (p *otherPlatform) ThemeLight() (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return !p.Dark, nil
}
func (p *otherPlatform) KeyboardLayouts() ([]KbLayout, string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	cur := p.Layout
	if cur == "" {
		cur = "fr-FR"
	}
	return []KbLayout{{"fr-FR", "Français", "FR"}, {"en-US", "English", "EN"}}, cur, nil
}
func (p *otherPlatform) SetKeyboardLayout(id string) error {
	p.event("clavier %s", id)
	p.mu.Lock()
	p.Layout = id
	p.mu.Unlock()
	return nil
}

// MediaWatch : sans objet hors Windows.
func MediaWatch(bool) int { return 0 }

func mediaArtPath() string { return filepath.Join(dataDir(), "media-art.bin") }

func (p *otherPlatform) MediaControl(op string) bool {
	p.event("média direct %s", op)
	p.mu.Lock()
	defer p.mu.Unlock()
	if op == "playpause" {
		p.Playing = !p.Playing
	}
	return !p.NoMediaControl
}

func (p *otherPlatform) MediaRepair() error { return nil }

func (p *otherPlatform) MediaNow() (MediaInfo, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return MediaInfo{Playing: p.Playing, Title: "Titre simulé", Artist: "Artiste", App: "Lecteur", PositionMs: 61000, DurationMs: 215000}, nil
}

func (p *otherPlatform) Perf() PerfInfo {
	return PerfInfo{CPU: 23, GPU: 41, RAM: 58, RAMUsedGB: 9.3, RAMTotalGB: 16, DiskFreeGB: 210, DiskTotal: 476, Battery: -1, Uptime: "2 h 10"}
}

func launchExe() string        { exe, _ := os.Executable(); return exe }
func appIconFile() string      { return launchExe() }
func startedWithWindows() bool { return false }

func otherAutostart() string { return "" }

// ---------------------------------------------------------------------------
// Ajouts 0.27 (simulés).

func (p *otherPlatform) AudioDevices(capture bool) ([]AudioDevice, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if capture {
		return []AudioDevice{{ID: "m1", Name: "Microphone (USB)", Default: true}}, nil
	}
	if p.AudioOut == "" {
		p.AudioOut = "Haut-parleurs (Realtek)"
	}
	var out []AudioDevice
	for i, n := range []string{"Casque (WH-1000XM4 Stereo)", "Haut-parleurs (Realtek)", "Écran (HDMI)"} {
		out = append(out, AudioDevice{ID: "o" + strconv.Itoa(i), Name: n, Default: n == p.AudioOut})
	}
	return out, nil
}

func (p *otherPlatform) SetAudioDevice(capture bool, name string) (string, error) {
	list, _ := p.AudioDevices(capture)
	d, err := pickAudioDevice(list, name)
	if err != nil {
		return "", err
	}
	p.event("audio par défaut %s", d.Name)
	if !capture {
		p.mu.Lock()
		p.AudioOut = d.Name
		p.mu.Unlock()
	}
	return d.Name, nil
}

func (p *otherPlatform) Brightness() (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.Bright == 0 {
		p.Bright = 60
	}
	return p.Bright, nil
}

func (p *otherPlatform) SetBrightness(level int) error {
	p.event("luminosité %d", level)
	p.mu.Lock()
	p.Bright = max(1, level)
	p.mu.Unlock()
	return nil
}

func (p *otherPlatform) DisplayModes() ([]DisplayMode, DisplayMode, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.Mode.W == 0 {
		p.Mode = DisplayMode{2560, 1440, 144}
	}
	return []DisplayMode{{2560, 1440, 165}, {2560, 1440, 144}, {2560, 1440, 60}, {1920, 1080, 144}, {1920, 1080, 60}}, p.Mode, nil
}

func (p *otherPlatform) SetDisplayMode(w, h, hz int) error {
	modes, cur, _ := p.DisplayModes()
	m, err := pickDisplayMode(modes, cur, w, h, hz)
	if err != nil {
		return err
	}
	p.event("affichage %dx%d@%d", m.W, m.H, m.Hz)
	p.mu.Lock()
	p.Mode = m
	p.mu.Unlock()
	return nil
}

func (p *otherPlatform) Windows() []WindowInfo {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.Wins != nil {
		return p.Wins
	}
	return []WindowInfo{{Title: "Sans titre - Bloc-notes", Process: "notepad.exe", Handle: 1}, {Title: "Declic - GitHub - Navigateur", Process: "chrome.exe", Handle: 2}}
}

func (p *otherPlatform) WindowPlace(process, op string, x, y, w, h int) error {
	p.event("placer %s %s %d,%d %dx%d", process, op, x, y, w, h)
	return nil
}

func (p *otherPlatform) ActiveWindowRect() (int, int, int, int, bool) { return 10, 10, 40, 30, true }

func (p *otherPlatform) Mouse(op string, x, y, n int) (string, error) {
	if op == "pos" {
		return "640,360", nil
	}
	if x == mouseHere {
		p.event("souris %s ×%d", op, n)
	} else {
		p.event("souris %s %d,%d ×%d", op, x, y, n)
	}
	return "", nil
}

func (p *otherPlatform) TypeText(text string, delayMs int) error {
	p.event("frappe %q", text)
	return nil
}

func (p *otherPlatform) PixelColor(x, y int, cursor bool) (string, error) { return "#1E90FF", nil }

// physicalPath : sans objet hors Windows.
func physicalPath(p string) string { return p }
