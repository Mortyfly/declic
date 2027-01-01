package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// Action est une étape d'un raccourci.
type Action struct {
	Type     string            `json:"type"`
	Params   map[string]string `json:"params"`
	Disabled bool              `json:"disabled,omitempty"`
	// OnError « continue » : si l'étape échoue, le raccourci continue ; le
	// message est dans {{erreur}} (vide quand tout va bien).
	OnError string `json:"onError,omitempty"`
}

// Shortcut est un raccourci complet, tel qu'édité dans l'interface.
type Shortcut struct {
	ID        string       `json:"id"`
	Name      string       `json:"name"`
	Glyph     string       `json:"glyph"` // clé d'icône (voir glyphs.go) ou "letter"
	Color     string       `json:"color"` // #RRGGBB
	Hotkey    string       `json:"hotkey,omitempty"`
	InTray    bool         `json:"inTray"`
	Remote    bool         `json:"remote"`
	Actions   []Action     `json:"actions"`
	Triggers  []Trigger    `json:"triggers"`
	Installed []string     `json:"installed,omitempty"` // fichiers .lnk créés
	Template  string       `json:"template,omitempty"`  // modèle de la galerie d'origine
	Groups    []string     `json:"groups,omitempty"`    // groupes du lanceur
	Menu      *FileMenu    `json:"menu,omitempty"`      // menu clic droit de l'Explorateur
	SelMenu   bool         `json:"selMenu,omitempty"`   // dans le menu du texte sélectionné
	Image     string       `json:"image,omitempty"`     // image perso à la place de l'icône
	States    *StateButton `json:"states,omitempty"`    // bouton à états (Wi-Fi, clavier, micro…)
	PinnedApp string       `json:"pinnedApp,omitempty"` // appli épinglée (ce qu'ouvre la touche)
	Order     int          `json:"order"`
	UpdatedAt int64        `json:"updatedAt"`
}

// Trigger déclenche un raccourci automatiquement.
type Trigger struct {
	Type     string `json:"type"`              // startup, time, app_start, app_stop, usb, iphone_file
	Time     string `json:"time,omitempty"`    // « 08:30 »
	Days     []int  `json:"days,omitempty"`    // 1 = lundi … 7 = dimanche ; vide = tous les jours
	Process  string `json:"process,omitempty"` // nom du processus
	Match    string `json:"match,omitempty"`   // nom d'appareil, de Wi-Fi, motif de fichier, texte copié…
	Folder   string `json:"folder,omitempty"`  // dossier surveillé
	Level    int    `json:"level,omitempty"`   // % de batterie, minutes d'inactivité
	Op       string `json:"op,omitempty"`      // variante (presse-papier : link, text, contains, image, files)
	Text     string `json:"text,omitempty"`    // mots attendus (notification, page web)
	Disabled bool   `json:"disabled,omitempty"`
	CatchUp  bool   `json:"catchUp,omitempty"` // heure fixe : lancer au retour si le PC était éteint ou en veille
}

// IOSLink : un raccourci iPhone partagé par lien iCloud.
type IOSLink struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

const defaultPaletteKey = "ctrl+alt+space"

// PaletteHotkey renvoie le raccourci clavier du mini-lanceur (vide si désactivé).
func (c Config) PaletteHotkey() string {
	if !c.ModuleOn("search") {
		return ""
	}
	switch strings.TrimSpace(c.PaletteKey) {
	case "":
		return defaultPaletteKey
	case "none":
		return ""
	}
	return c.PaletteKey
}

// Config regroupe les réglages de l'application.
type Config struct {
	BridgeEnabled bool   `json:"bridgeEnabled"`
	BridgePort    int    `json:"bridgePort"`
	EditorPort    int    `json:"editorPort"`
	Token         string `json:"token"`
	ReceiveDir    string `json:"receiveDir"`
	Lang          string `json:"lang,omitempty"` // "" = langue de Windows, sinon fr, en…
	// Identité du PC pour la télécommande : identifiant stable, nom affiché,
	// et nom réseau (nom.local) confirmé joignable par un téléphone.
	PCID    string `json:"pcId,omitempty"`
	PCName  string `json:"pcName,omitempty"`
	LocalOK bool   `json:"localOk,omitempty"`
	// Boutons Éteindre / Redémarrer / Veille sur la télécommande (actifs par défaut).
	NoPowerButtons bool   `json:"noPowerButtons,omitempty"`
	PhonePad       bool   `json:"phonePad,omitempty"`    // pavé tactile et clavier depuis le téléphone
	BetaUpdates    bool   `json:"betaUpdates,omitempty"` // proposer aussi les versions bêta
	NtfyServer     string `json:"ntfyServer"`
	NtfyTopic      string `json:"ntfyTopic"`
	Autostart      bool   `json:"autostart"`
	NotifyRemote   bool   `json:"notifyRemote"` // notifier sur le PC quand l'iPhone déclenche quelque chose
	NotifyErrors   bool   `json:"notifyErrors"` // notifier les échecs (icône, menu, clavier, automatisation, iPhone)
	NotifyRuns     bool   `json:"notifyRuns"`   // confirmer chaque lancement hors éditeur

	ClipHistory bool `json:"clipHistory"`
	ClipMax     int  `json:"clipMax"`

	SendTo bool `json:"sendTo"` // entrée « Envoyer vers > iPhone »
	// Choix « Envoyer vers » fait explicitement (réglage, assistant). Sans
	// choix, l'entrée est présente : avant la 0.13.4, relancer l'assistant
	// pouvait la retirer sans le dire.
	SendToChosen bool   `json:"sendToChosen,omitempty"`
	PaletteKey   string `json:"paletteKey"` // raccourci du mini-lanceur ("" = défaut, "none" = aucun)
	// Menu du texte sélectionné ("" = Ctrl+Alt+X, "none" = aucun).
	SelectionKey string    `json:"selectionKey,omitempty"`
	IOSLinks     []IOSLink `json:"iosLinks"` // liens iCloud de raccourcis iPhone à installer
	// Pages du lanceur (façon Stream Deck) : la première est la page d'accueil.
	LauncherPages []LauncherPage `json:"launcherPages"`
	// Abréviations remplacées pendant la frappe (« ;adr » → adresse complète).
	Abbrevs   []Abbrev `json:"abbrevs,omitempty"`
	AbbrevOff bool     `json:"abbrevOff,omitempty"` // tout couper d'un coup
	// Mini-lanceur : recherche de fichiers (dossiers indexés, vide = dossiers
	// de l'utilisateur) et touche Windows seule qui l'ouvre.
	LauncherNoFiles   bool         `json:"launcherNoFiles,omitempty"`
	LauncherFolders   []string     `json:"launcherFolders,omitempty"` // en plus des dossiers de l'utilisateur
	LauncherDrives    []string     `json:"launcherDrives,omitempty"`  // disques entiers (« D:\\ »)
	LauncherExclude   []string     `json:"launcherExclude,omitempty"` // dossiers à ne pas parcourir
	Basket            bool         `json:"basket,omitempty"`          // bac à ingrédients (languette au bord de l'écran)
	BasketSide        string       `json:"basketSide,omitempty"`      // emplacement : left, top-right… (basketSpots) ; vide = à droite
	BasketShow        string       `json:"basketShow,omitempty"`      // hover (cachée, sort au survol), open (le survol ouvre le bac) ; vide = toujours là
	BasketScreen      string       `json:"basketScreen,omitempty"`    // mouse (l'écran où est la souris) ; vide = écran principal
	WebExt            bool         `json:"webExt,omitempty"`          // extension de navigateur (webmedia.go)
	WebKeywords       []WebKeyword `json:"webKeywords,omitempty"`     // « lbc perceuse » : recherche sur un site choisi
	LauncherWinKey    bool         `json:"launcherWinKey,omitempty"`
	LauncherKeepAwake bool         `json:"launcherKeepAwake,omitempty"` // ne pas endormir le mini-lanceur caché
	LauncherNoRecents bool         `json:"launcherNoRecents,omitempty"` // pas d'applis récentes dans la recherche
	// Thèmes (id d'un .declictheme ; "" = Windows). LauncherTheme "" = comme
	// l'appli, "default" = Windows.
	Theme         string `json:"theme,omitempty"`
	LauncherTheme string `json:"launcherTheme,omitempty"`
	// Mini-lanceur en écran (« effet console », comme les widgets) et sa
	// couleur ("" = touches ; couleur "" = vert).
	LauncherLook   string `json:"launcherLook,omitempty"`
	LauncherScreen string `json:"launcherScreen,omitempty"`
	// La mascotte reste immobile (Réglages › Apparence).
	MascotStill bool `json:"mascotStill,omitempty"`
	// Balades de la mascotte dans l'appli : "" = de temps en temps, "off" =
	// jamais, "often" = souvent.
	MascotRoam string `json:"mascotRoam,omitempty"`
	// Mascotte du mini-lanceur : "" (discrète), "off" ou "lively".
	MascotLauncher string `json:"mascotLauncher,omitempty"`
	// Appareils reliés (téléphones, tablettes), chacun ses pages.
	Devices []RemoteDevice `json:"devices,omitempty"`
	// Tailles des widgets séparées entre le PC et les appareils (0.18).
	PagesV18       bool     `json:"pagesV18,omitempty"`
	LibraryFilters []string `json:"libraryFilters,omitempty"` // filtres créés dans la bibliothèque
	Onboarded      bool     `json:"onboarded"`                // assistant de démarrage terminé
	SeenVersion    string   `json:"seenVersion,omitempty"`    // dernière version dont « Quoi de neuf » a été vu

	// Rangement d'avant la 0.17 (un seul dossier) : repris dans SortFolders.
	SortEnabled bool         `json:"sortEnabled"`
	SortDir     string       `json:"sortDir"`
	SortRules   []SortRule   `json:"sortRules"`
	SortFolders []SortFolder `json:"sortFolders"` // dossiers à ranger, chacun ses règles

	// Fonctions à la carte : celles masquées (et arrêtées) par l'utilisateur,
	// et le profil choisi à l'accueil (essentiel, gamer, bureau, tout).
	ModulesOff []string `json:"modulesOff,omitempty"`
	DevMode    bool     `json:"devMode,omitempty"` // mode développeur (connexions)
	// Widgets de l'accueil placés dans la première page (0.17).
	WidgetsPlaced bool   `json:"widgetsPlaced,omitempty"`
	Profile       string `json:"profile,omitempty"`
	// Prévenir quand un appareil sans fil passe sous 15 % (widget Batteries).
	BatteryAlert bool `json:"batteryAlert,omitempty"`
}

// Couleurs d'écran des widgets et du mini-lanceur ("" = vert).
var screenColors = []string{"", "amber", "blue", "red", "violet", "white"}

// Modules : les fonctions qu'on peut masquer (Réglages › Fonctionnalités).
var Modules = []string{"search", "gallery", "phone", "connections", "clipboard", "abbrevs", "sort", "states", "automations", "widgets"}

// ModuleOn : la fonction est affichée et active.
func (c Config) ModuleOn(id string) bool {
	for _, m := range c.ModulesOff {
		if m == id {
			return false
		}
	}
	return true
}

// Réglages effectifs, une fonction masquée étant arrêtée.
func (c Config) BridgeOn() bool  { return c.BridgeEnabled && c.ModuleOn("phone") }
func (c Config) ClipOn() bool    { return c.ClipHistory && c.ModuleOn("clipboard") }
func (c Config) SortOn() bool    { return c.SortEnabled && c.ModuleOn("sort") }
func (c Config) AbbrevsOn() bool { return !c.AbbrevOff && c.ModuleOn("abbrevs") }

func defaultSortRules() []SortRule {
	return []SortRule{
		{Folder: "Images", Exts: []string{"jpg", "jpeg", "png", "gif", "webp", "heic", "bmp", "svg", "avif"}},
		{Folder: "Documents", Exts: []string{"pdf", "doc", "docx", "odt", "rtf", "txt", "md", "xls", "xlsx", "ods", "csv", "ppt", "pptx", "odp"}},
		{Folder: "Vidéos", Exts: []string{"mp4", "mov", "mkv", "avi", "webm", "m4v"}},
		{Folder: "Audio", Exts: []string{"mp3", "wav", "flac", "m4a", "ogg", "aac", "aif", "aiff"}},
		{Folder: "Archives", Exts: []string{"zip", "rar", "7z", "tar", "gz", "xz"}},
		{Folder: "Installeurs", Exts: []string{"exe", "msi", "msix", "appx", "msixbundle"}},
	}
}

func defaultDownloadsDir() string {
	if plat != nil {
		if d := plat.KnownFolder("downloads"); d != "" {
			return d
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, "Downloads")
}

type LauncherPage struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Items []string `json:"items"` // raccourcis et widgets (« w:media »), dans l'ordre
	// Mise en page : colonnes sur le PC (0 = auto, 3 à 8) et sur le
	// téléphone (0 = auto, 2 à 4), taille des widgets (s, w, l).
	Cols      int               `json:"cols,omitempty"`
	PhoneCols int               `json:"phoneCols,omitempty"`
	Sizes     map[string]string `json:"sizes,omitempty"`
	// Réglages des widgets (ville de la météo, nom de la variable…).
	WOpts map[string]map[string]string `json:"wopts,omitempty"`
	// Un seul widget qui prend toute la page (« w:media ») ; "" : la grille.
	// Les éléments de la page sont gardés pour le retour à la grille.
	Full string `json:"full,omitempty"`
	// Mode veille d'une page Média : l'horloge après ce nombre de minutes sans
	// musique (0 = jamais).
	Idle int `json:"idle,omitempty"`
	// Où la page s'affiche : "" (PC et appareils), "pc", "phone" (tous les
	// appareils, pas le PC) ou "dev:<id>" (un seul appareil).
	Where string `json:"where,omitempty"`
	// Disposition propre aux appareils (sinon, la même que sur le PC) : celle
	// des appareils qui n'ont pas encore la leur.
	PhoneOwn   bool              `json:"phoneOwn,omitempty"`
	PhoneItems []string          `json:"phoneItems,omitzero"`
	PhoneSizes map[string]string `json:"phoneSizes,omitempty"` // tailles des widgets sur les appareils
	// Réglages propres à chaque appareil (téléphone, tablette), par id.
	Devices map[string]*DeviceLayout `json:"devices,omitempty"`
	// Applis liées (« obs64, photoshop ») : quand l'une passe au premier plan
	// sur le PC, les téléphones et tablettes affichent cette page.
	Apps string `json:"apps,omitempty"`
	// AppsMode : "" la page s'affiche quand l'appli est au premier plan ;
	// "open" tant que l'appli est ouverte (même sur un autre écran, sans clic).
	AppsMode string `json:"appsMode,omitempty"`
}

// DeviceLayout : une page sur un appareil donné. Créé dès que l'appareil
// règle quelque chose ; ses valeurs priment alors.
type DeviceLayout struct {
	Own      bool              `json:"own,omitempty"` // éléments à lui (sinon ceux du PC)
	Items    []string          `json:"items,omitempty"`
	Cols     int               `json:"cols,omitempty"`     // en portrait (0 = auto)
	ColsLand int               `json:"colsLand,omitempty"` // en paysage (0 = auto)
	Sizes    map[string]string `json:"sizes,omitempty"`
	Hidden   bool              `json:"hidden,omitempty"` // page masquée sur cet appareil
	// Widget en plein sur cet appareil : nil = comme sur le PC, "" = la grille.
	Full *string `json:"full,omitempty"`
	Idle *int    `json:"idle,omitempty"` // mode veille, même règle
}

// RemoteDevice : un téléphone ou une tablette qui a ouvert la télécommande.
type RemoteDevice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"` // phone, tablet
	Seen int64  `json:"seen"` // dernière connexion (secondes)
}

var deviceIDPattern = regexp.MustCompile(`^[a-z0-9]{8,32}$`)

// Tailles de widget : petit (1×1), moyen (2×1), grand (2×2), toute la
// ligne, toute la ligne sur deux rangées, ou libre « CxR » (1 à 12 colonnes,
// 1 à 4 rangées ; l'interface la plie aux colonnes réelles de la page).
var widgetSizes = []string{"s", "w", "b", "l", "xl"}

var widgetSizeGrid = regexp.MustCompile(`^([1-9]|1[0-2])x[1-4]$`)

func validWidgetSize(v string) bool {
	return slices.Contains(widgetSizes, v) || widgetSizeGrid.MatchString(v)
}

func cleanSizes(in map[string]string, has func(string) bool) map[string]string {
	return cleanSizesFor(in, has, false)
}

// cleanPageApps : « OBS64.exe ; photoshop,, » → « obs64, photoshop » (12 au plus).
func cleanPageApps(s string) string {
	var out []string
	for _, a := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' || r == '\n' }) {
		a = strings.ToLower(strings.TrimSpace(a))
		a = strings.TrimSuffix(a, ".exe")
		if i := strings.LastIndexAny(a, `\/`); i >= 0 {
			a = a[i+1:]
		}
		if a != "" && len(a) <= 60 && !slices.Contains(out, a) && len(out) < 12 {
			out = append(out, a)
		}
	}
	return strings.Join(out, ", ")
}

// validKeySize : une touche du téléphone peut prendre 2 cases (w) ou 2 × 2 (b) ;
// la taille normale (une case) ne se note pas.
func validKeySize(v string) bool { return v == "w" || v == "b" }

// cleanSizesFor : keys accepte aussi la taille des touches (dispositions du
// téléphone et des appareils ; sur le PC, seules les tailles de widgets comptent).
func cleanSizesFor(in map[string]string, has func(string) bool, keys bool) map[string]string {
	out := map[string]string{}
	for id, v := range in {
		if !has(id) {
			continue
		}
		if keptItem(id) {
			if validWidgetSize(v) {
				out[id] = v
			}
		} else if keys && validKeySize(v) {
			out[id] = v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// keyCount : le nombre de touches (sans les widgets).
func keyCount(items []string) int {
	n := 0
	for _, id := range items {
		if !keptItem(id) {
			n++
		}
	}
	return n
}

// Widgets qu'une page peut contenir.
var widgetKinds = []string{"media", "perf", "apps", "volume", "mixer", "obs", "var", "timer", "weather", "clip", "net", "clock", "date", "batteries", "game"}

// Widgets qui peuvent prendre toute une page : ceux que widget-big.js montre en grand.
var fullKinds = []string{"media", "perf", "game", "net", "weather", "mixer", "volume", "batteries", "obs", "clip", "timer", "clock", "date"}

func cleanIdle(n int) int { return max(0, min(n, 240)) }

// cleanFull garde aussi le widget d'une connexion absente ou désactivée : la
// page l'explique, et revient avec la connexion.
func cleanFull(id string) string {
	if isPluginItem(id) {
		return id
	}
	if k, ok := strings.CutPrefix(id, "w:"); ok && slices.Contains(fullKinds, k) {
		return id
	}
	return ""
}

// isPluginItem : la forme d'un widget de connexion (« w:p.ha.salon »), que la
// connexion soit installée ou non.
func isPluginItem(id string) bool {
	rest, ok := strings.CutPrefix(id, "w:p.")
	plugin, widget, dot := strings.Cut(rest, ".")
	return ok && dot && pluginIDPattern.MatchString(plugin) && widget != "" && len(widget) <= 100
}

// keptItem : un widget qu'une page garde. Celui d'une connexion retirée ne se
// voit plus, mais reprend sa place si elle revient.
func keptItem(id string) bool { return isWidgetItem(id) || isPluginItem(id) }

func isWidgetItem(id string) bool {
	k, ok := strings.CutPrefix(id, "w:")
	if !ok {
		return false
	}
	if pw, ok := strings.CutPrefix(k, "p."); ok { // widget d'une connexion
		_, _, found := plugins.Widget(pw)
		return found
	}
	return slices.Contains(widgetKinds, k)
}

// cleanPages garde des pages valides : noms non vides, sans doublon ni
// raccourci disparu, au moins une page.
func cleanPages(in []LauncherPage, exists func(string) bool) []LauncherPage {
	out := []LauncherPage{}
	seenPage := map[string]bool{}
	for _, p := range in {
		p.Name = strings.TrimSpace(p.Name)
		if p.Name == "" {
			p.Name = "Page"
		}
		if r := []rune(p.Name); len(r) > 40 {
			p.Name = string(r[:40])
		}
		if p.ID == "" || seenPage[p.ID] {
			p.ID = newID()
		}
		seenPage[p.ID] = true
		clean := func(in []string) []string {
			items := []string{}
			seen := map[string]bool{}
			for _, id := range in {
				if !seen[id] && (keptItem(id) || exists(id)) && len(items) < 200 {
					seen[id] = true
					items = append(items, id)
				}
			}
			return items
		}
		p.Items = clean(p.Items)
		if p.PhoneOwn {
			if p.PhoneItems == nil {
				p.PhoneItems = slices.Clone(p.Items)
			}
			p.PhoneItems = clean(p.PhoneItems)
		} else {
			p.PhoneItems = nil
		}
		if p.Where != "pc" && p.Where != "phone" && !(strings.HasPrefix(p.Where, "dev:") && deviceIDPattern.MatchString(p.Where[4:])) {
			p.Where = ""
		}
		if p.Cols != 0 && (p.Cols < 3 || p.Cols > 8) {
			p.Cols = 0
		}
		if p.PhoneCols != 0 && (p.PhoneCols < 2 || p.PhoneCols > 4) {
			p.PhoneCols = 0
		}
		p.Full, p.Idle = cleanFull(p.Full), cleanIdle(p.Idle)
		p.Apps = cleanPageApps(p.Apps)
		if p.AppsMode != "open" || p.Apps == "" {
			p.AppsMode = ""
		}
		inPage := func(id string) bool { return slices.Contains(p.Items, id) || slices.Contains(p.PhoneItems, id) }
		p.Sizes = cleanSizes(p.Sizes, inPage)
		p.PhoneSizes = cleanSizesFor(p.PhoneSizes, inPage, true)
		devs := map[string]*DeviceLayout{}
		for id, d := range p.Devices {
			if d == nil || !deviceIDPattern.MatchString(id) || len(devs) >= 20 {
				continue
			}
			dd := *d
			if dd.Full != nil {
				f := cleanFull(*dd.Full)
				dd.Full = &f
			}
			if dd.Idle != nil {
				n := cleanIdle(*dd.Idle)
				dd.Idle = &n
			}
			if dd.Own {
				if dd.Items == nil {
					dd.Items = slices.Clone(phoneItems(p))
				}
				dd.Items = clean(dd.Items)
			} else {
				dd.Items = nil
			}
			if dd.Cols != 0 && (dd.Cols < 2 || dd.Cols > 8) {
				dd.Cols = 0
			}
			if dd.ColsLand != 0 && (dd.ColsLand < 2 || dd.ColsLand > 12) {
				dd.ColsLand = 0
			}
			dd.Sizes = cleanSizesFor(dd.Sizes, func(id string) bool { return inPage(id) || slices.Contains(dd.Items, id) }, true)
			devs[id] = &dd
		}
		p.Devices = devs
		if len(devs) == 0 {
			p.Devices = nil
		}
		opts := map[string]map[string]string{}
		for id, o := range p.WOpts {
			if !keptItem(id) || len(opts) > 20 {
				continue
			}
			clean := map[string]string{}
			for k, v := range o {
				if k == "scr" && !slices.Contains(screenColors, v) {
					continue
				}
				if len(clean) < 8 && len(k) <= 20 && len(v) <= 200 {
					clean[k] = strings.TrimSpace(v)
				}
			}
			opts[id] = clean
		}
		p.WOpts = opts
		if len(opts) == 0 {
			p.WOpts = nil
		}
		out = append(out, p)
		if len(out) >= 30 {
			break
		}
	}
	return out
}

type Store struct {
	mu        sync.RWMutex
	dir       string
	shortcuts map[string]*Shortcut
	config    Config
	configRev uint64   // change à chaque modification des réglages
	copyDay   string   // jour de la dernière copie de sécurité (backups.go)
	Warnings  []string // problèmes rencontrés au chargement, signalés au démarrage
	OnChange  func()   // appelé après chaque enregistrement des raccourcis
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func newID() string { return randomHex(5) }

func dataDir() string {
	if d := os.Getenv("DECLIC_DATA"); d != "" {
		return d
	}
	base, err := os.UserConfigDir() // %APPDATA% sous Windows
	if err != nil {
		base = "."
	}
	return filepath.Join(base, "Declic")
}

func defaultReceiveDir() string {
	return filepath.Join(defaultDownloadsDir(), T("Depuis le téléphone"))
}

func OpenStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	s := &Store{dir: dir, shortcuts: map[string]*Shortcut{}}
	s.config = Config{
		BridgeEnabled: true,
		BridgePort:    8787,
		EditorPort:    8786,
		NtfyServer:    "https://ntfy.sh",
		NotifyRemote:  true,
		NotifyErrors:  true,
		ClipHistory:   true,
		ClipMax:       150,
		SortDir:       defaultDownloadsDir(),
		SortRules:     defaultSortRules(),
	}
	if b, err := readRetry(filepath.Join(dir, "config.json")); err == nil {
		if err := json.Unmarshal(b, &s.config); err != nil {
			// Réglages abîmés : on garde le fichier de côté (jeton, sujet ntfy…).
			bak := "config.corrompu-" + time.Now().Format("20060102-150405") + ".json"
			_ = os.Rename(filepath.Join(dir, "config.json"), filepath.Join(dir, bak))
			logf("config.json illisible (%v) : mis de côté dans %s", err, bak)
			if c, ok := s.lastGoodCopy(); ok {
				_ = json.Unmarshal(c.Config, &s.config)
				s.Warnings = append(s.Warnings, fmt.Sprintf(T("Les réglages étaient abîmés : Declic a repris ceux de la copie de sécurité du %s."), c.day()))
			} else {
				s.Warnings = append(s.Warnings, "Les réglages étaient abîmés : Declic est reparti des réglages par défaut. L'ancien fichier est gardé dans le dossier de données ("+bak+").")
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("config.json : %v", err)
	}
	if s.config.Token == "" {
		s.config.Token = randomHex(12)
	}
	if s.config.PCID == "" {
		s.config.PCID = randomHex(8)
	}
	if s.config.ReceiveDir == "" {
		s.config.ReceiveDir = defaultReceiveDir()
	}
	if s.config.BridgePort == 0 {
		s.config.BridgePort = 8787
	}
	if s.config.EditorPort == 0 {
		s.config.EditorPort = 8786
	}
	if s.config.NtfyServer == "" {
		s.config.NtfyServer = "https://ntfy.sh"
	}
	if s.config.NtfyTopic == "" && !s.config.Onboarded {
		s.config.NtfyTopic = randomTopic()
	}
	if !s.config.SendToChosen {
		s.config.SendTo = true
	}
	if s.config.ClipMax <= 0 {
		s.config.ClipMax = 150
	}
	if s.config.SortDir == "" {
		s.config.SortDir = defaultDownloadsDir()
	}
	migrateSortFolders(&s.config)
	migratePagesV18(&s.config)

	b, err := readRetry(filepath.Join(dir, "shortcuts.json"))
	switch {
	case err == nil:
		var list []*Shortcut
		if err := json.Unmarshal(b, &list); err != nil {
			// Fichier abîmé : on le met de côté plutôt que de l'écraser.
			bak := "shortcuts.corrompu-" + time.Now().Format("20060102-150405") + ".json"
			_ = os.Rename(filepath.Join(dir, "shortcuts.json"), filepath.Join(dir, bak))
			logf("shortcuts.json illisible (%v) : mis de côté dans %s", err, bak)
			if c, ok := s.lastGoodCopy(); ok {
				old, _, _ := c.decode()
				for _, sc := range old {
					s.shortcuts[sc.ID] = sc
				}
				s.Warnings = append(s.Warnings, fmt.Sprintf(T("Le fichier des raccourcis était abîmé : Declic a repris ceux de la copie de sécurité du %s."), c.day()))
			} else {
				s.Warnings = append(s.Warnings, "Le fichier des raccourcis était abîmé : il est gardé dans le dossier de données ("+bak+").")
			}
		} else {
			for _, sc := range list {
				if sc == nil {
					continue
				}
				normalize(sc)
				s.shortcuts[sc.ID] = sc
			}
		}
	case errors.Is(err, os.ErrNotExist):
		// Tout premier lancement : l'assistant reste à faire tant qu'il n'est pas terminé.
		_ = os.WriteFile(filepath.Join(dir, "onboarding.todo"), []byte("1"), 0o600)
		for i, sc := range exampleShortcuts() {
			sc.Order = i
			normalize(sc)
			s.shortcuts[sc.ID] = sc
		}
	default:
		// Fichier verrouillé (antivirus, OneDrive…) : surtout ne rien réécrire.
		return nil, fmt.Errorf("shortcuts.json : %v", err)
	}
	if s.config.LauncherPages == nil {
		// Première page « Favoris » : les premiers raccourcis, dans leur ordre.
		var list []*Shortcut
		for _, sc := range s.shortcuts {
			list = append(list, sc)
		}
		sort.Slice(list, func(i, j int) bool { return list[i].Order < list[j].Order })
		fav := LauncherPage{ID: "favoris", Name: T("Favoris"), Items: []string{}}
		for _, sc := range list {
			if len(fav.Items) < 12 {
				fav.Items = append(fav.Items, sc.ID)
			}
		}
		s.config.LauncherPages = []LauncherPage{fav}
		// Les anciens « groupes du lanceur » deviennent des pages.
		byGroup := map[string][]string{}
		var groups []string
		for _, sc := range list {
			for _, g := range sc.Groups {
				if g = strings.TrimSpace(g); g != "" {
					if byGroup[g] == nil {
						groups = append(groups, g)
					}
					byGroup[g] = append(byGroup[g], sc.ID)
				}
			}
		}
		sort.Strings(groups)
		for _, g := range groups {
			s.config.LauncherPages = append(s.config.LauncherPages, LauncherPage{ID: newID(), Name: g, Items: byGroup[g]})
		}
	}
	// 0.17 : les widgets de l'accueil deviennent des éléments de la première page.
	if !s.config.WidgetsPlaced && len(s.config.LauncherPages) > 0 {
		s.config.WidgetsPlaced = true
		has := false
		for _, p := range s.config.LauncherPages {
			has = has || slices.ContainsFunc(p.Items, isWidgetItem)
		}
		if !has {
			p := &s.config.LauncherPages[0]
			p.Items = append([]string{"w:media", "w:perf"}, p.Items...)
			if p.Sizes == nil {
				p.Sizes = map[string]string{}
			}
			p.Sizes["w:media"], p.Sizes["w:perf"] = "w", "w"
		}
	}
	// « Assistant terminé » est aussi noté dans un fichier à part : un ancien
	// Declic.exe qui réécrit config.json sans ce champ ne le fait plus oublier.
	// Des raccourcis déjà enregistrés veulent aussi dire que ce n'est pas un premier lancement.
	marker := filepath.Join(dir, "onboarded.ok")
	if _, err := os.Stat(filepath.Join(dir, "onboarding.todo")); err == nil {
		s.config.Onboarded = false // premier lancement ou réinitialisation : assistant pas encore terminé
		_ = os.Remove(marker)
	} else if _, err := os.Stat(marker); err == nil || s.config.Onboarded || b != nil {
		s.config.Onboarded = true
		_ = os.WriteFile(marker, []byte("ok"), 0o600)
	}
	if err := s.saveConfigLocked(); err != nil {
		return nil, err
	}
	return s, s.saveShortcutsLocked()
}

func normalize(sc *Shortcut) {
	if sc.ID == "" {
		sc.ID = newID()
	}
	if sc.Name == "" {
		sc.Name = "Sans titre"
	}
	if sc.Glyph == "" {
		sc.Glyph = "bolt"
	}
	if sc.Color == "" {
		sc.Color = "#5856D6"
	}
	for i := range sc.Triggers {
		// Adresse web (webhook) : un secret long, tiré au hasard une fois.
		if sc.Triggers[i].Type == "webhook" && len(sc.Triggers[i].Match) < 16 {
			sc.Triggers[i].Match = randomHex(12)
		}
	}
	for i := range sc.Actions {
		if sc.Actions[i].Params == nil {
			sc.Actions[i].Params = map[string]string{}
		}
	}
	if sc.Actions == nil {
		sc.Actions = []Action{}
	}
	if sc.Triggers == nil {
		sc.Triggers = []Trigger{}
	}
	if !validImageID(sc.Image) {
		sc.Image = ""
	}
	if sb := sc.States; sb != nil {
		if sb.App != nil {
			sb.App.Target = strings.TrimSpace(sb.App.Target)
			if sb.App.Process = processNameOf(sb.App.Process); sb.App.Process == "" {
				sb.App.Process = processNameOf(sb.App.Target)
			}
		}
		if len(sb.States) == 0 {
			sc.States = nil
			return
		}
		if len(sb.States) > 12 {
			sb.States = sb.States[:12]
		}
		seen := map[string]bool{}
		for i := range sb.States {
			st := &sb.States[i]
			st.ID = strings.TrimSpace(st.ID)
			if st.ID == "" || seen[strings.ToLower(st.ID)] {
				st.ID = fmt.Sprintf("e%d", i+1)
			}
			seen[strings.ToLower(st.ID)] = true
			if !validImageID(st.Image) {
				st.Image = ""
			}
		}
	}
}

// writeFileAtomic remplace un fichier d'un coup : l'ancien reste entier tant que
// le nouveau n'est pas vraiment sur le disque (Sync), sinon une coupure de
// courant juste après laisserait un fichier rempli de zéros.
func writeFileAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	// Antivirus ou synchronisation qui lit le fichier à cet instant : réessayer.
	for i := 1; ; i++ {
		if err = os.Rename(tmp, path); err == nil || i >= 6 {
			return err
		}
		time.Sleep(time.Duration(i) * 30 * time.Millisecond)
	}
}

func (s *Store) saveConfigLocked() error {
	b, err := json.MarshalIndent(s.config, "", "  ")
	if err != nil {
		return err
	}
	s.dailyCopyLocked()
	return writeFileAtomic(filepath.Join(s.dir, "config.json"), b)
}

func (s *Store) saveShortcutsLocked() error {
	b, err := json.MarshalIndent(s.listLocked(), "", "  ")
	if err != nil {
		return err
	}
	s.dailyCopyLocked()
	err = writeFileAtomic(filepath.Join(s.dir, "shortcuts.json"), b)
	if s.OnChange != nil {
		s.OnChange() // ne doit pas reprendre le verrou tout de suite
	}
	return err
}

func (s *Store) listLocked() []*Shortcut {
	list := make([]*Shortcut, 0, len(s.shortcuts))
	for _, sc := range s.shortcuts {
		list = append(list, sc)
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].Order != list[j].Order {
			return list[i].Order < list[j].Order
		}
		return list[i].Name < list[j].Name
	})
	return list
}

func clone(sc *Shortcut) *Shortcut { return deepCopy(sc) }

// ownConfigLocked : à appeler avant de modifier s.config sur place. Config()
// donne des copies qui partagent listes et tables avec s.config : les modifier
// pendant qu'une autre requête les lit arrêterait Declic net (« concurrent map
// read and map write »). On travaille donc sur une copie, les anciennes restent
// intactes.
func (s *Store) ownConfigLocked() {
	s.config = deepCopy(s.config)
	s.configRev++
}

// List renvoie une copie triée des raccourcis.
func (s *Store) List() []*Shortcut {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []*Shortcut{}
	for _, sc := range s.listLocked() {
		out = append(out, clone(sc))
	}
	return out
}

func (s *Store) Get(id string) (*Shortcut, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sc, ok := s.shortcuts[id]
	if !ok {
		return nil, false
	}
	return clone(sc), true
}

// Find cherche par identifiant, puis par nom (sans tenir compte de la casse).
func (s *Store) Find(idOrName string) (*Shortcut, bool) {
	if sc, ok := s.Get(idOrName); ok {
		return sc, true
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	want := strings.TrimSpace(strings.ToLower(idOrName))
	for _, sc := range s.listLocked() {
		if strings.ToLower(strings.TrimSpace(sc.Name)) == want {
			return clone(sc), true
		}
	}
	return nil, false
}

func (s *Store) Put(sc *Shortcut) error {
	normalize(sc)
	sc.UpdatedAt = time.Now().UnixMilli()
	s.mu.Lock()
	defer s.mu.Unlock()
	if old, ok := s.shortcuts[sc.ID]; ok && sc.Installed == nil {
		sc.Installed = old.Installed
	}
	_, existed := s.shortcuts[sc.ID]
	if !existed && sc.Order == 0 {
		sc.Order = len(s.shortcuts)
	}
	s.shortcuts[sc.ID] = clone(sc)
	// Un nouveau raccourci arrive dans les Favoris tant qu'il y a de la place.
	if !existed && len(s.config.LauncherPages) > 0 && keyCount(s.config.LauncherPages[0].Items) < 12 {
		s.ownConfigLocked()
		s.config.LauncherPages[0].Items = append(slices.Clone(s.config.LauncherPages[0].Items), sc.ID)
		_ = s.saveConfigLocked()
	}
	return s.saveShortcutsLocked()
}

func (s *Store) SetInstalled(id string, files []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sc, ok := s.shortcuts[id]
	if !ok {
		return errors.New("raccourci introuvable")
	}
	sc.Installed = files
	return s.saveShortcutsLocked()
}

func (s *Store) Delete(id string) (*Shortcut, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sc, ok := s.shortcuts[id]
	if !ok {
		return nil, errors.New("raccourci introuvable")
	}
	delete(s.shortcuts, id)
	s.ownConfigLocked()
	var pages []string
	for i := range s.config.LauncherPages {
		if slices.Contains(s.config.LauncherPages[i].Items, id) {
			pages = append(pages, s.config.LauncherPages[i].ID)
		}
		s.config.LauncherPages[i].Items = slices.DeleteFunc(slices.Clone(s.config.LauncherPages[i].Items), func(x string) bool { return x == id })
		if s.config.LauncherPages[i].PhoneItems != nil {
			s.config.LauncherPages[i].PhoneItems = slices.DeleteFunc(slices.Clone(s.config.LauncherPages[i].PhoneItems), func(x string) bool { return x == id })
		}
	}
	_ = s.saveConfigLocked()
	s.trashAddLocked(sc, pages)
	return sc, s.saveShortcutsLocked()
}

func (s *Store) Reorder(ids []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, id := range ids {
		if sc, ok := s.shortcuts[id]; ok {
			sc.Order = i
		}
	}
	return s.saveShortcutsLocked()
}

func (s *Store) Config() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.config
}

// ConfigRev : les réglages et leur numéro de révision, pour SetConfigAt.
func (s *Store) ConfigRev() (Config, uint64) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.config, s.configRev
}

func (s *Store) SetConfig(c Config) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.setConfigLocked(c)
}

// SetConfigAt enregistre des réglages préparés à partir de la révision rev.
// false : ils ont changé entre-temps (téléphone, autre page), rien n'est écrit
// et il faut repartir des réglages actuels.
func (s *Store) SetConfigAt(rev uint64, c Config) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if rev != s.configRev {
		return false, nil
	}
	return true, s.setConfigLocked(c)
}

func (s *Store) setConfigLocked(c Config) error {
	if c.Token == "" {
		c.Token = s.config.Token
	}
	if c.PCID == "" {
		c.PCID = s.config.PCID
	}
	s.config = c
	s.configRev++
	if c.Onboarded {
		_ = os.WriteFile(filepath.Join(s.dir, "onboarded.ok"), []byte("ok"), 0o600)
		_ = os.Remove(filepath.Join(s.dir, "onboarding.todo"))
	}
	return s.saveConfigLocked()
}

// UpdateConfig modifie les réglages sous verrou (pas de perte entre lecture et écriture).
func (s *Store) UpdateConfig(f func(*Config)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ownConfigLocked()
	f(&s.config)
	return s.saveConfigLocked()
}

// SetOnboarded : assistant de démarrage terminé.
func (s *Store) SetOnboarded() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.config
	c.Onboarded = true
	return s.setConfigLocked(c)
}

func exampleShortcuts() []*Shortcut {
	var out []*Shortcut
	for _, k := range starterTemplates {
		if t, ok := findTemplate(k); ok {
			out = append(out, templateShortcut(t))
		}
	}
	return out
}

// readRetry relit un fichier quelques fois s'il est momentanément verrouillé
// (antivirus ou synchronisation au démarrage de Windows).
func readRetry(p string) ([]byte, error) {
	var err error
	for i := 0; i < 6; i++ {
		var b []byte
		if b, err = os.ReadFile(p); err == nil || errors.Is(err, os.ErrNotExist) {
			return b, err
		}
		time.Sleep(500 * time.Millisecond)
	}
	return nil, err
}

// cleanModules ne garde que les fonctions connues, sans doublon.
func cleanModules(in []string) []string {
	out := []string{}
	for _, m := range Modules {
		for _, x := range in {
			if x == m {
				out = append(out, m)
				break
			}
		}
	}
	return out
}

// migratePagesV18 : avant la 0.18, une seule taille par widget servait au PC
// et au téléphone ; le téléphone garde celle qu'il avait.
func migratePagesV18(c *Config) {
	if c.PagesV18 {
		return
	}
	for i := range c.LauncherPages {
		p := &c.LauncherPages[i]
		if len(p.Sizes) > 0 && p.PhoneSizes == nil {
			p.PhoneSizes = maps.Clone(p.Sizes)
		}
	}
	c.PagesV18 = true
}
