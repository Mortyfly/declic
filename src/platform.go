package main

import (
	"context"
	"os/exec"
	"time"
)

// commandGrace : une fois une commande finie ou arrêtée, temps laissé à ce
// qu'elle a lancé pour refermer sa sortie. Sans limite, l'étape attendrait sans
// fin un programme ouvert par le script.
const commandGrace = 2 * time.Second

// Platform isole tout ce qui dépend du système d'exploitation.
// L'implémentation Windows se trouve dans platform_windows.go ;
// platform_other.go fournit une version de test (Linux/macOS).
type Platform interface {
	Notify(title, message string)
	ClipboardGet() (string, error)
	ClipboardSet(text string) error
	Open(target, args string) error
	SendKeys(combo string) error
	Media(key string, repeat int) error
	System(command string) error
	PowerPlan(plan string) error
	Ask(ctx context.Context, prompt, def string) (string, bool, error)
	// Command prépare une commande shell ("powershell" ou "cmd").
	Command(ctx context.Context, shell, script string, visible bool) *exec.Cmd
	KillProcess(name string) error
	CloseApp(name string) error // comme le bouton × ; de force seulement si l'appli n'a plus de fenêtre
	// InstallIcon génère l'icône et crée les raccourcis Windows (.lnk).
	InstallIcon(sc *Shortcut, desktop, startMenu bool) ([]string, error)
	RemoveIcon(sc *Shortcut)
	SetAutostart(enabled bool) error
	OpenEditorWindow(url string)
	OpenFolder(path string)
	RevealFile(path string) // ouvre le dossier, le fichier sélectionné
	RemoveAppShortcut()     // retire l'entrée « Declic » du menu Démarrer
	// HotkeysChanged demande la réinscription des raccourcis clavier.
	HotkeysChanged()
	HotkeyErrors() map[string]string
	Name() string

	// Ajouts 0.2
	ProcessNames() (map[string]bool, error) // noms en minuscules, avec .exe
	ClipboardSeq() uint32
	ClipboardSetSecret(text string) error // texte marqué « ne pas garder »
	ClipboardSensitive() bool             // contenu marqué « ne pas garder » (gestionnaires de mots de passe)
	ClipboardImagePNG() ([]byte, error)   // nil si le presse-papier ne contient pas d'image
	LaunchScreenClip() error              // outil de sélection de zone de Windows
	CaptureScreenPNG() ([]byte, error)    // tout l'écran (tous les moniteurs)
	OCR(pngPath string) (string, error)
	Choose(ctx context.Context, prompt string, items []string) (string, bool, error)
	KnownFolder(key string) string // documents, pictures, downloads, desktop

	// Ajouts 0.3
	ClipboardSetImagePNG(png []byte) error
	SetSendTo(enabled bool) error // entrée « Téléphone (Declic) » du menu Envoyer vers

	// Ajouts 0.5 : menu clic droit, menu classique de Windows 11
	SetFileMenu(entries []MenuEntry) error
	SetClassicMenu(on bool) error
	ClassicMenu() bool

	// Ajouts 0.6 : capteurs pour les automatisations
	Sense() SenseState
	Devices() []string // appareils présents et Bluetooth connectés
	WifiSSID() string

	// Ajouts 0.7 : petite fenêtre (QR code), mot de passe du Wi-Fi enregistré
	ShowPopup(url string)
	// SetAbbreviations surveille la frappe pour remplacer les abréviations
	// (liste vide : surveillance arrêtée).
	SetAbbreviations(list []Abbrev, expand func(string) string)
	// ActiveWindow : la fenêtre où l'utilisateur travaille ; FocusWindow la remet devant.
	ActiveWindow() uintptr
	FocusWindow(h uintptr)
	// CopyCombo : touches pour copier la sélection dans cette fenêtre
	// (Ctrl+Inser dans un terminal, où Ctrl+C interromprait le programme).
	CopyCombo(h uintptr) string
	// WaitKeysUp attend que les touches de modification soient relâchées.
	WaitKeysUp(max time.Duration)
	// SystemLanguage : langue de l'interface du système (« fr-FR », « en-US »…).
	SystemLanguage() string
	WifiPassword(ssid string) string

	// Ajouts 0.6 : PDF (moteur de Windows) et Office
	PDFRender(pdf, outDir, format string, scale float64) ([]string, error)
	PDFText(pdf string) (string, error)
	OfficeToPDF(in, out string) error

	// Ajouts 0.4.3 : ferme les autres Declic (anciennes versions), renvoie leurs chemins
	StopOtherInstances() []string

	// Ajouts 0.4.1 : fichiers copiés dans l'Explorateur (CF_HDROP)
	ClipboardFiles() ([]string, error)
	ClipboardSetFiles(paths []string) error

	// Ajouts 0.4
	OpenAdmin(target, args string) error
	Trash(paths []string) error
	ChooseFile(ctx context.Context, prompt, mode, filter string) ([]string, bool, error)
	Alert(ctx context.Context, title, text string) error
	Speak(ctx context.Context, text string) error
	SetVolume(mode string, level int) error
	SetTheme(mode string) error
	SetWallpaper(path string) error
	WindowOp(op, process string) (string, error)
	SysInfo(what string) (string, error)
	EmptyTrash() error
	Reveal(path string)
	ShowPalette(url string)
	ClosePalette() // le mini-lanceur se recrée à la prochaine ouverture (thème)
	RegisterFileType() error

	// Ajouts 0.12 : mini-lanceur façon Spotlight
	Apps() []AppEntry                                // applis du menu Démarrer et du Store
	IconPNG(target string, size int) ([]byte, error) // icône d'un fichier, dossier ou appli
	RecentFiles() []RecentFile                       // fichiers ouverts récemment (Windows, Office)
	MasterVolume() (int, bool, error)                // volume général (0 à 100), coupé ou non
	SetMasterVolume(level int) error
	AudioSessions() ([]AudioSession, error) // mélangeur : le volume de chaque appli
	SetSessionVolume(name string, level, mute int) error
	NetRates() NetInfo           // débit du réseau
	ExeForExt(ext string) string // programme qui ouvre ce type de fichier (« winword.exe »)
	// ShellMenu affiche le menu clic droit de l'Explorateur pour ce fichier,
	// à la position (x, y) du lanceur ; vrai si une commande a été choisie.
	ShellMenu(target string, x, y int) (bool, error)
	ShellVerb(verb, target string) error // « openas » : Ouvrir avec…
	// SetWinKeyLauncher : la touche Windows seule ouvre le lanceur (Win+E… inchangés).
	SetWinKeyLauncher(on bool, open func())
	Drives() []DriveInfo // disques du PC (C:, D:, clés USB…)
	// Boutons à états : lire et changer quelques états de Windows.
	WifiRadio() (bool, error)
	SetWifiRadio(on bool) error
	AudioMuted(capture bool) (bool, error) // capture : le micro
	SetAudioMuted(capture, mute bool) error
	MediaPlaying() (bool, error)
	MediaNow() (MediaInfo, error) // ce qui joue : titre, artiste, appli
	MediaRepair() error           // relance le service de lecture de Windows
	MediaControl(op string) bool  // playpause, next, prev, stop sur la session affichée
	Perf() PerfInfo               // processeur, carte graphique, mémoire…
	ThemeLight() (bool, error)
	KeyboardLayouts() ([]KbLayout, string, error) // dispositions, et l'active
	SetKeyboardLayout(id string) error
	// Protect / Unprotect : chiffre un secret pour ce compte Windows (DPAPI).
	Protect(b []byte) ([]byte, error)
	Unprotect(b []byte) ([]byte, error)
	SendToOK() bool // l'entrée « Envoyer vers › Téléphone (Declic) » existe

	// Ajouts 0.27
	AudioDevices(capture bool) ([]AudioDevice, error)         // sorties (ou micros) actives
	SetAudioDevice(capture bool, name string) (string, error) // par une partie du nom, ou « next » ; renvoie le nom choisi
	Brightness() (int, error)                                 // luminosité de l'écran, 0 à 100
	SetBrightness(level int) error
	DisplayModes() ([]DisplayMode, DisplayMode, error) // modes de l'écran principal, et l'actuel
	SetDisplayMode(w, h, hz int) error                 // 0 : garder la valeur actuelle
	Windows() []WindowInfo                             // fenêtres ouvertes (titre, appli)
	// WindowPlace place une fenêtre (celle de l'appli, sinon l'active) :
	// left, right, top, bottom, top_left…, center, resize, move, next_monitor,
	// maximize, minimize, restore.
	WindowPlace(process, op string, x, y, w, h int) error
	ActiveWindowRect() (x, y, w, h int, ok bool) // dans le repère de CaptureScreenPNG
	// Mouse : move, click, double, right, middle, scroll_up, scroll_down, pos.
	// x ou y à mouseHere : là où est la souris.
	Mouse(op string, x, y, n int) (string, error)
	TypeText(text string, delayMs int) error          // frappe touche par touche
	PixelColor(x, y int, cursor bool) (string, error) // « #RRGGBB »

	// Ajouts 0.36 : étapes de l'écran (actions_screen.go)
	OCRWords(path string) ([]OCRWord, error)
	ClickNamed(process, name string) (string, error) // renvoie le nom complet du bouton
	LockThread() func()                              // un seul fil pour la capture et l'encodeur
	ScreenGrabber(x, y, w, h int) (ScreenGrabber, error)
	VideoWriter(path string, w, h, fps int) (VideoWriter, error)
	WindowStates() []WindowState // place et état des fenêtres ouvertes
	SetWindowState(h uintptr, s WindowState) error
	Wallpaper() string // fond d'écran actuel
	Notifications() ([]ToastInfo, error)
	PadButtons() []string                             // touches de manette enfoncées
	BasketTab(on bool, look BasketLook, d BasketDrop) // languette du bac au bord de l'écran
	BasketCount(n int)
	Pointer(ev PointerEvent) error // pavé tactile du téléphone
	// Stylet simulé : la tablette dessine dans les applis du PC (remote_pen.go).
	PenTarget(window bool) (PenArea, error)
	PenInject(in PenInput) error
	PenClose()
	FullscreenApp() FullscreenInfo // appli en plein écran au premier plan
	MouseCorner() string           // coin de l'écran où est la souris
	WatchGestures(emit func(Gesture), finish func()) (stop func(), err error)
}

// WindowState : une fenêtre, sa place (coordonnées de Windows) et ce qui la lance.
type WindowState struct {
	Handle  uintptr `json:"-"`
	Process string  `json:"process"`
	Target  string  `json:"target"` // programme, ou shell:AppsFolder\… (Store)
	Title   string  `json:"title,omitempty"`
	X       int     `json:"x"`
	Y       int     `json:"y"`
	W       int     `json:"w"`
	H       int     `json:"h"`
	Show    string  `json:"show"` // normal, max, min
}

// mouseHere : « à la position actuelle de la souris ».
const mouseHere = -1 << 30

// AudioDevice : une sortie audio ou un micro.
type AudioDevice struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Default bool   `json:"default"`
}

// DisplayMode : définition et fréquence d'un écran.
type DisplayMode struct {
	W  int `json:"w"`
	H  int `json:"h"`
	Hz int `json:"hz"`
}

// WindowInfo : une fenêtre ouverte.
type WindowInfo struct {
	Title   string  `json:"title"`
	Process string  `json:"process"`
	Handle  uintptr `json:"handle"`
}

// DriveInfo : un disque, pour choisir ceux du mini-lanceur.
type DriveInfo struct {
	Root  string  `json:"root"`  // « D:\\ »
	Label string  `json:"label"` // nom du volume
	Kind  string  `json:"kind"`  // fixed, removable, network
	GB    float64 `json:"gb"`    // taille totale
}

var plat Platform

// SenseState : état du PC relevé toutes les quelques secondes.
type SenseState struct {
	AC       int // 1 secteur, 0 batterie, -1 inconnu (PC fixe)
	Battery  int // %, -1 sans batterie
	Locked   bool
	IdleSec  int
	Monitors int
}

// KbLayout : une langue de clavier installée (« fr-FR », « Français », « FR »).
type KbLayout struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Short string `json:"short"`
}

// MediaInfo : la lecture en cours (contrôles multimédias de Windows).
type MediaInfo struct {
	Playing bool   `json:"playing"`
	Status  int    `json:"status,omitempty"`
	Title   string `json:"title,omitempty"`
	Artist  string `json:"artist,omitempty"`
	Album   string `json:"album,omitempty"`
	App     string `json:"app,omitempty"`
	Error   string `json:"error,omitempty"`
	// Position et durée en millisecondes (0 : le lecteur ne les donne pas).
	PositionMs int64 `json:"positionMs,omitempty"`
	DurationMs int64 `json:"durationMs,omitempty"`
	// Pochette : identifiant qui change avec le morceau ("" : pas de pochette).
	Art string `json:"art,omitempty"`
	// Guess : lecteur non déclaré à Windows, reconnu au son qui sort de
	// l'appli (titre = celui de sa fenêtre ; les touches peuvent ne pas agir).
	Guess bool `json:"guess,omitempty"`
	// Music : de la musique (et pas une vidéo), voir isMusic.
	Music bool `json:"music,omitempty"`
	// Ce que le lecteur accepte et son réglage (repeat : off, one, all).
	Seek       bool   `json:"seek,omitempty"`
	CanShuffle bool   `json:"canShuffle,omitempty"`
	Shuffle    bool   `json:"shuffle,omitempty"`
	CanRepeat  bool   `json:"canRepeat,omitempty"`
	Repeat     string `json:"repeat,omitempty"`
	// Skipped : une vidéo d'un réseau social joue, laissée de côté (media_social.go).
	Skipped bool `json:"skipped,omitempty"`
	// Stuck : le service de lecture de Windows ne répond plus (à relancer).
	Stuck bool `json:"stuck,omitempty"`
	// Site : lecteur d'un onglet, donné par l'extension de navigateur.
	Site string `json:"site,omitempty"`
	web  string // son onglet
	away bool   // son qui ne sort pas du navigateur (FlaviBot)
}

// AudioSession : une appli du mélangeur de volume.
type AudioSession struct {
	Active bool   `json:"-"` // du son en sort (ou va en sortir) en ce moment
	Name   string `json:"name"`
	Level  int    `json:"level"`
	Muted  bool   `json:"muted"`
}

// NetInfo : débit (octets par seconde), adresse locale, Wi-Fi.
type NetInfo struct {
	Down float64 `json:"down"`
	Up   float64 `json:"up"`
	IP   string  `json:"ip,omitempty"`
	SSID string  `json:"ssid,omitempty"`
}
