package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ---------------------------------------------------------------------------
// Catalogue des actions (servi tel quel à l'éditeur, qui génère les champs).

type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type Field struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Kind        string   `json:"kind"` // text, textarea, number, select, bool, keys, shortcut
	Placeholder string   `json:"placeholder,omitempty"`
	Default     string   `json:"default,omitempty"`
	Options     []Option `json:"options,omitempty"`
	Help        string   `json:"help,omitempty"`
	Template    bool     `json:"template,omitempty"` // accepte les {{variables}}
	Suggest     string   `json:"suggest,omitempty"`  // choix proposés par la connexion (« scenes »)
	Pick        string   `json:"pick,omitempty"`     // bouton « Choisir » : app, process, file, folder
}

type ActionDef struct {
	Type        string  `json:"type"`
	Name        string  `json:"name"`
	Category    string  `json:"category"`
	Glyph       string  `json:"glyph"`
	Description string  `json:"description"`
	Fields      []Field `json:"fields"`
	Produces    bool    `json:"produces"`         // produit un résultat réutilisable
	Summary     string  `json:"summary"`          // modèle de résumé affiché sur la carte
	Plugin      string  `json:"plugin,omitempty"` // action d'une connexion (OBS…)
}

func opts(pairs ...string) []Option {
	var o []Option
	for i := 0; i+1 < len(pairs); i += 2 {
		o = append(o, Option{pairs[i], pairs[i+1]})
	}
	return o
}

const (
	catApps   = "Applis"
	catSystem = "Système"
	catText   = "Presse-papier et texte"
	catInter  = "Interaction"
	catWeb    = "Web et téléphone"
	catFlow   = "Raccourcis"
)

var catalog = []ActionDef{
	{Type: "open", Name: "Ouvrir", Category: catApps, Glyph: "folder",
		Description: "Ouvre une application, un fichier, un dossier ou une adresse web.",
		Summary:     "Ouvrir {target}",
		Fields: []Field{
			{Key: "target", Label: "Quoi ouvrir", Kind: "text", Template: true, Placeholder: "notepad, C:\\Program Files\\App\\app.exe, https://…",
				Help: "Nom d'une appli (notepad, spotify, msedge…), chemin complet, dossier ou adresse web."},
			{Key: "args", Label: "Arguments", Kind: "text", Template: true, Placeholder: "facultatif"},
			{Key: "admin", Label: "En tant qu'administrateur", Kind: "bool", Default: "false"},
		}},
	{Type: "kill", Name: "Fermer une appli", Category: catApps, Glyph: "delete",
		Description: "Ferme de force un programme par son nom de processus.",
		Summary:     "Fermer {process}",
		Fields: []Field{
			{Key: "process", Label: "Applis à fermer", Kind: "text", Pick: "process", Placeholder: "chrome, OneDrive, Discord",
				Help: "Noms visibles dans le Gestionnaire des tâches, onglet Détails, séparés par des virgules. Une appli déjà fermée n'est pas une erreur."},
		}},
	{Type: "run", Name: "Exécuter une commande", Category: catApps, Glyph: "code",
		Description: "Lance un script PowerShell ou une commande. Sa sortie devient le résultat.",
		Produces:    true, Summary: "{shell} : {script}",
		Fields: []Field{
			{Key: "shell", Label: "Langage", Kind: "select", Default: "powershell", Options: opts("powershell", "PowerShell", "cmd", "Invite de commandes")},
			{Key: "script", Label: "Script", Kind: "textarea", Template: true, Placeholder: "Get-Date"},
			{Key: "wait", Label: "Attendre la fin", Kind: "bool", Default: "true"},
			{Key: "visible", Label: "Afficher la fenêtre", Kind: "bool", Default: "false"},
			{Key: "timeout", Label: "Délai maximum (secondes)", Kind: "number", Default: "60"},
		}},
	{Type: "powerplan", Name: "Mode d'alimentation", Category: catSystem, Glyph: "power",
		Description: "Change le plan d'alimentation Windows.",
		Summary:     "Plan {plan}",
		Fields: []Field{
			{Key: "plan", Label: "Plan", Kind: "select", Default: "balanced", Options: opts("performance", "Performances élevées", "balanced", "Équilibré", "saver", "Économie d'énergie")},
		}},
	{Type: "system", Name: "Commande système", Category: catSystem, Glyph: "lock",
		Description: "Verrouille, met en veille, éteint l'écran ou le PC.",
		Summary:     "{command}",
		Fields: []Field{
			{Key: "command", Label: "Commande", Kind: "select", Default: "lock", Options: opts(
				"lock", "Verrouiller la session",
				"screenoff", "Éteindre l'écran",
				"sleep", "Mettre en veille",
				"logoff", "Se déconnecter",
				"restart", "Redémarrer",
				"shutdown", "Éteindre le PC")},
		}},
	{Type: "media", Name: "Contrôle multimédia", Category: catSystem, Glyph: "music",
		Description: "Lecture/pause, piste suivante, volume, muet.",
		Summary:     "{key}",
		Fields: []Field{
			{Key: "key", Label: "Touche", Kind: "select", Default: "playpause", Options: opts(
				"playpause", "Lecture / pause", "next", "Piste suivante", "prev", "Piste précédente", "stop", "Arrêt",
				"mute", "Couper / rétablir le son", "volup", "Monter le volume", "voldown", "Baisser le volume")},
			{Key: "repeat", Label: "Répéter (volume : 1 pas = 2 %)", Kind: "number", Default: "1"},
		}},
	{Type: "keys", Name: "Raccourci clavier", Category: catSystem, Glyph: "settings",
		Description: "Simule une combinaison de touches (ex. le raccourci « couper le micro » de Discord).",
		Summary:     "Touches {combo}",
		Fields: []Field{
			{Key: "combo", Label: "Combinaison", Kind: "keys", Placeholder: "ctrl+shift+m"},
		}},
	{Type: "wait", Name: "Attendre", Category: catSystem, Glyph: "recent",
		Description: "Fait une pause avant l'action suivante. Accepte une variable (ex. minutes demandées).",
		Summary:     "{seconds} {unit}",
		Fields: []Field{
			{Key: "seconds", Label: "Durée", Kind: "text", Template: true, Default: "1"},
			{Key: "unit", Label: "Unité", Kind: "select", Default: "s", Options: opts("s", "secondes", "min", "minutes", "h", "heures")},
		}},

	{Type: "clipboard_get", Name: "Lire le presse-papier", Category: catText, Glyph: "paste",
		Description: "Le texte du presse-papier devient le résultat. Pour une image ou des fichiers copiés : « Obtenir l'image ou les fichiers copiés ».", Produces: true, Summary: "Presse-papier"},
	{Type: "clipboard_set", Name: "Copier dans le presse-papier", Category: catText, Glyph: "copy",
		Description: "Place un texte dans le presse-papier.", Summary: "Copier {text}",
		Fields: []Field{{Key: "text", Label: "Texte", Kind: "textarea", Template: true, Default: "{{résultat}}"}}},
	{Type: "text", Name: "Texte", Category: catText, Glyph: "edit",
		Description: "Compose un texte (avec variables) qui devient le résultat.", Produces: true, Summary: "{text}",
		Fields: []Field{{Key: "text", Label: "Texte", Kind: "textarea", Template: true}}},
	{Type: "clean", Name: "Nettoyer le texte", Category: catText, Glyph: "refresh",
		Description: "Recolle les lignes d'un texte copié depuis un PDF, supprime les espaces en trop.",
		Produces:    true, Summary: "Nettoyer ({mode})",
		Fields: []Field{
			{Key: "text", Label: "Texte", Kind: "text", Template: true, Default: "{{résultat}}"},
			{Key: "mode", Label: "Nettoyage", Kind: "select", Default: "lines", Options: opts(
				"lines", "Recoller les lignes (garde les paragraphes)",
				"oneline", "Tout sur une seule ligne",
				"spaces", "Espaces en trop seulement")},
		}},
	{Type: "case", Name: "Changer la casse", Category: catText, Glyph: "edit",
		Description: "MAJUSCULES, minuscules, Première Lettre…", Produces: true, Summary: "{mode}",
		Fields: []Field{
			{Key: "text", Label: "Texte", Kind: "text", Template: true, Default: "{{résultat}}"},
			{Key: "mode", Label: "Casse", Kind: "select", Default: "upper", Options: opts(
				"upper", "MAJUSCULES", "lower", "minuscules", "title", "Chaque Mot En Majuscule", "sentence", "Première lettre en majuscule")},
		}},
	{Type: "replace", Name: "Remplacer du texte", Category: catText, Glyph: "search",
		Description: "Cherche et remplace, avec expressions régulières en option.", Produces: true, Summary: "« {find} » → « {with} »",
		Fields: []Field{
			{Key: "text", Label: "Texte", Kind: "text", Template: true, Default: "{{résultat}}"},
			{Key: "find", Label: "Chercher", Kind: "text"},
			{Key: "with", Label: "Remplacer par", Kind: "text", Template: true},
			{Key: "regex", Label: "Expression régulière", Kind: "bool", Default: "false"},
			{Key: "ignorecase", Label: "Ignorer la casse", Kind: "bool", Default: "true"},
		}},
	{Type: "extract", Name: "Extraire du texte", Category: catText, Glyph: "search",
		Description: "Récupère les e-mails, liens ou nombres d'un texte (un par ligne).", Produces: true, Summary: "Extraire {what}",
		Fields: []Field{
			{Key: "text", Label: "Texte", Kind: "text", Template: true, Default: "{{résultat}}"},
			{Key: "what", Label: "Quoi", Kind: "select", Default: "emails", Options: opts("emails", "Adresses e-mail", "urls", "Liens", "numbers", "Nombres", "phones", "Numéros de téléphone")},
		}},

	{Type: "notify", Name: "Notification", Category: catInter, Glyph: "chat",
		Description: "Affiche une notification Windows.", Summary: "{message}",
		Fields: []Field{
			{Key: "title", Label: "Titre", Kind: "text", Template: true, Default: "Declic"},
			{Key: "message", Label: "Message", Kind: "textarea", Template: true, Default: "{{résultat}}"},
		}},
	{Type: "ask", Name: "Demander un texte", Category: catInter, Glyph: "edit",
		Description: "Affiche une boîte de saisie. Lancé depuis le téléphone avec un texte envoyé, ce texte est utilisé à la place.",
		Produces:    true, Summary: "« {prompt} »",
		Fields: []Field{
			{Key: "prompt", Label: "Question", Kind: "text", Template: true, Default: "Texte ?"},
			{Key: "default", Label: "Valeur par défaut", Kind: "text", Template: true},
		}},
	{Type: "condition", Name: "Continuer seulement si", Category: catInter, Glyph: "flag",
		Description: "Arrête le raccourci si la condition n'est pas remplie.", Summary: "{value} {op} {compare}",
		Fields: []Field{
			{Key: "value", Label: "Valeur", Kind: "text", Template: true, Default: "{{résultat}}"},
			{Key: "op", Label: "Condition", Kind: "select", Default: "notempty", Options: condOptions},
			{Key: "compare", Label: "Comparer à", Kind: "text", Template: true},
		}},

	{Type: "http", Name: "Requête web", Category: catWeb, Glyph: "globe",
		Description: "Appelle une adresse web ou une API. La réponse devient le résultat.", Produces: true, Summary: "{method} {url}",
		Fields: []Field{
			{Key: "method", Label: "Méthode", Kind: "select", Default: "GET", Options: opts("GET", "GET", "POST", "POST", "PUT", "PUT", "DELETE", "DELETE")},
			{Key: "url", Label: "Adresse", Kind: "text", Template: true, Placeholder: "https://…"},
			{Key: "headers", Label: "En-têtes (un par ligne, Nom: valeur)", Kind: "textarea", Template: true},
			{Key: "body", Label: "Corps", Kind: "textarea", Template: true},
		}},
	{Type: "ntfy", Name: "Notifier le téléphone", Category: catWeb, Glyph: "phone",
		Description: "Envoie une notification sur le téléphone (à activer dans les réglages de la télécommande, ou avec ntfy).",
		Summary:     "{message}",
		Fields: []Field{
			{Key: "title", Label: "Titre", Kind: "text", Template: true, Default: "Declic"},
			{Key: "message", Label: "Message", Kind: "textarea", Template: true, Default: "{{résultat}}"},
			{Key: "priority", Label: "Priorité", Kind: "select", Default: "3", Options: opts("2", "Basse", "3", "Normale", "4", "Haute", "5", "Urgente")},
			{Key: "click", Label: "Lien ouvert en touchant la notification", Kind: "text", Template: true, Placeholder: "facultatif : https://…"},
		}},
	{Type: "send_iphone", Name: "Envoyer au téléphone", Category: catWeb, Glyph: "send",
		Description: "Met un fichier, une image ou un texte à disposition du téléphone (télécommande, rubrique « Reçu du PC »). Si les notifications sont activées, le téléphone est aussi prévenu, même hors de la maison.",
		Produces:    true, Summary: "{what}",
		Fields: []Field{
			{Key: "what", Label: "Quoi", Kind: "select", Default: "file", Options: opts("file", "Fichier(s) (un chemin par ligne)", "clipboard", "Presse-papier (texte, image ou fichiers copiés)", "text", "Texte")},
			{Key: "path", Label: "Fichier(s) ou texte", Kind: "textarea", Template: true, Default: "{{résultat}}"},
			{Key: "notify", Label: "Prévenir le téléphone par une notification", Kind: "bool", Default: "true"},
		}},
	{Type: "copy_image", Name: "Copier une image", Category: catText, Glyph: "copy",
		Description: "Place une image (fichier PNG, JPEG ou GIF) dans le presse-papier, prête à coller.",
		Summary:     "{path}",
		Fields:      []Field{{Key: "path", Label: "Fichier image", Kind: "text", Template: true, Default: "{{résultat}}"}}},

	{Type: "screenshot", Name: "Capture d'écran", Category: catApps, Glyph: "camera",
		Description: "Capture une zone choisie à la souris ou tout l'écran, en PNG. Le chemin du fichier devient le résultat.",
		Produces:    true, Summary: "{mode}",
		Fields: []Field{
			{Key: "mode", Label: "Capture", Kind: "select", Default: "zone", Options: opts("zone", "Zone choisie à la souris", "full", "Tout l'écran", "window", "La fenêtre active")},
			{Key: "folder", Label: "Dossier", Kind: "text", Template: true, Default: "{{images}}\\Captures Declic"},
			{Key: "copy", Label: "Copier aussi l'image dans le presse-papier", Kind: "bool", Default: "true", Help: "La capture de zone est toujours copiée par Windows."},
		}},
	{Type: "file_append", Name: "Écrire dans un fichier", Category: catApps, Glyph: "save",
		Description: "Ajoute un texte à la fin d'un fichier (ou le remplace). Pratique pour un journal ou des notes rapides.",
		Summary:     "{path}",
		Fields: []Field{
			{Key: "path", Label: "Fichier", Kind: "text", Template: true, Placeholder: "{{documents}}\\Notes.txt"},
			{Key: "text", Label: "Texte", Kind: "textarea", Template: true, Default: "{{résultat}}"},
			{Key: "mode", Label: "Mode", Kind: "select", Default: "append", Options: opts("append", "Ajouter à la fin", "overwrite", "Remplacer le contenu")},
		}},
	{Type: "file_read", Name: "Lire un fichier", Category: catApps, Glyph: "document",
		Description: "Le contenu d'un fichier texte devient le résultat.", Produces: true, Summary: "{path}",
		Fields: []Field{{Key: "path", Label: "Fichier", Kind: "text", Template: true}}},
	{Type: "sort_downloads", Name: "Ranger les dossiers", Category: catApps, Glyph: "download",
		Description: "Range maintenant un dossier de la page Rangement (ou tous), selon ses règles. Ne supprime rien.",
		Produces:    true, Summary: "{folder}",
		Fields: []Field{{Key: "folder", Label: "Dossier", Kind: "text", Placeholder: "vide = tous les dossiers ; sinon son nom (Téléchargements, Bureau…)"}}},

	{Type: "ocr", Name: "Lire le texte (OCR)", Category: catText, Glyph: "search",
		Description: "Reconnaît le texte d'une zone de l'écran, de l'image du presse-papier ou d'un fichier image. Fonctionne hors ligne.",
		Produces:    true, Summary: "{source}",
		Fields: []Field{
			{Key: "source", Label: "Image", Kind: "select", Default: "zone", Options: opts("zone", "Zone de l'écran choisie à la souris", "clipboard", "Image du presse-papier", "file", "Fichier image")},
			{Key: "path", Label: "Fichier image (si « Fichier image »)", Kind: "text", Template: true, Default: "{{résultat}}"},
		}},
	{Type: "paste_text", Name: "Coller un texte", Category: catText, Glyph: "paste",
		Description: "Tape un texte là où se trouve le curseur, dans n'importe quelle appli (signature, adresse, réponse type…).",
		Summary:     "{text}",
		Fields: []Field{
			{Key: "text", Label: "Texte", Kind: "textarea", Template: true},
			{Key: "restore", Label: "Remettre le presse-papier d'avant", Kind: "bool", Default: "true"},
		}},
	{Type: "url_encode", Name: "Encoder pour une adresse web", Category: catText, Glyph: "link",
		Description: "Prépare un texte pour l'insérer dans une adresse (ex. une recherche Google).", Produces: true, Summary: "{text}",
		Fields: []Field{{Key: "text", Label: "Texte", Kind: "text", Template: true, Default: "{{résultat}}"}}},
	{Type: "choose", Name: "Choisir dans une liste", Category: catInter, Glyph: "flag",
		Description: "Affiche une liste et renvoie l'élément choisi. Lancé depuis le téléphone avec un texte, ce texte est utilisé.",
		Produces:    true, Summary: "« {prompt} »",
		Fields: []Field{
			{Key: "prompt", Label: "Question", Kind: "text", Template: true, Default: "Choisir :"},
			{Key: "items", Label: "Éléments (un par ligne)", Kind: "textarea", Template: true},
		}},

	{Type: "run_shortcut", Name: "Lancer un raccourci", Category: catFlow, Glyph: "bolt",
		Description: "Exécute un autre raccourci. Son résultat revient ici.", Produces: true, Summary: "→ {shortcut}",
		Fields: []Field{
			{Key: "shortcut", Label: "Raccourci", Kind: "shortcut"},
			{Key: "input", Label: "Entrée transmise", Kind: "text", Template: true, Default: "{{résultat}}"},
		}},
	{Type: "stop_shortcut", Name: "Arrêter un raccourci en cours", Category: catFlow, Glyph: "delete",
		Description: "Arrête un raccourci lancé qui tourne encore (attente, répétition, question affichée, commande). Le résultat est le nombre de lancements arrêtés : 0 s'il ne tournait pas.",
		Produces:    true, Summary: "{shortcut}",
		Fields: []Field{
			{Key: "shortcut", Label: "Raccourci (vide = tous les autres)", Kind: "shortcut"},
		}},
}

var catalogByType = func() map[string]*ActionDef {
	m := map[string]*ActionDef{}
	for i := range catalog {
		m[catalog[i].Type] = &catalog[i]
	}
	return m
}()

// ---------------------------------------------------------------------------
// Variables {{…}}

var varPattern = regexp.MustCompile(`\{\{\s*([^{}]+?)\s*\}\}`)

// foldName met un nom de variable en minuscules sans accents ni espaces.
func foldName(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if rep, ok := accentFold[r]; ok {
			b.WriteString(rep)
			continue
		}
		if r == ' ' || r == '_' {
			r = '-'
		}
		b.WriteRune(r)
	}
	return b.String()
}

var accentFold = map[rune]string{
	'à': "a", 'â': "a", 'ä': "a", 'á': "a", 'é': "e", 'è': "e", 'ê': "e", 'ë': "e",
	'î': "i", 'ï': "i", 'í': "i", 'ô': "o", 'ö': "o", 'ó': "o", 'ù': "u", 'û': "u",
	'ü': "u", 'ú': "u", 'ç': "c", 'ñ': "n", 'œ': "oe", 'æ': "ae", 'ÿ': "y",
}

var loopAliases = map[string]string{"item": "element", "index": "indice", "error": "erreur"}

var builtinAliases = map[string]string{
	"resultat": "resultat", "result": "resultat",
	"entree": "entree", "input": "entree",
	"presse-papier": "presse-papier", "clipboard": "presse-papier",
	"date": "date", "heure": "heure", "time": "heure",
	"date-heure": "date-heure", "datetime": "date-heure",
	"date-iso": "date-iso",
	"pc":       "pc", "source": "source", "etat": "etat", "state": "etat",
	"documents": "documents", "images": "images", "pictures": "images",
	"videos": "videos", "telechargements": "telechargements", "downloads": "telechargements", "bureau": "bureau", "desktop": "bureau",
	// Ajouts 0.27 : le contexte du PC, sans étape à ajouter.
	"jour": "jour", "day": "jour", "utilisateur": "utilisateur", "user": "utilisateur",
	"appli-active": "appli-active", "active-app": "appli-active", "titre-fenetre": "titre-fenetre", "window-title": "titre-fenetre",
	"batterie": "batterie", "battery": "batterie", "wifi": "wifi",
	"musique": "musique", "music": "musique",
}

var weekdaysFR = [...]string{"dimanche", "lundi", "mardi", "mercredi", "jeudi", "vendredi", "samedi"}

// ---------------------------------------------------------------------------
// Exécution

type RunReport struct {
	ShortcutID string   `json:"shortcutId"`
	Name       string   `json:"name"`
	Source     string   `json:"source"`
	OK         bool     `json:"ok"`
	Stopped    bool     `json:"stopped,omitempty"`   // arrêté par une condition
	Cancelled  bool     `json:"cancelled,omitempty"` // arrêté à la demande, en cours de route
	Dry        bool     `json:"dry,omitempty"`       // essai à blanc
	RunID      int64    `json:"runId,omitempty"`
	Undo       int      `json:"undo,omitempty"` // changements qui peuvent être annulés
	Result     string   `json:"result"`
	Error      string   `json:"error,omitempty"`
	Log        []string `json:"log"`
	StartedAt  int64    `json:"startedAt"`
	DurationMs int64    `json:"durationMs"`
}

type runCtx struct {
	sc            *Shortcut // raccourci en cours (bouton à états)
	ctx           context.Context
	runID         int64 // lancement en cours (runs.go)
	input         string
	inputConsumed bool
	vars          map[string]string
	result        string
	source        string
	depth         int
	steps         int
	log           []string
	dry           bool     // essai à blanc (runs_dry.go)
	undo          *undoLog // de quoi revenir en arrière (runs_undo.go)
}

var errStopped = errors.New("arrêté par une condition")

type Engine struct {
	store      *Store
	mu         sync.Mutex
	history    []RunReport
	basket     *basketStore         // bac à ingrédients (basket.go)
	scenes     *sceneStore          // scènes de bureau (scenes.go)
	undos      []undoEntry          // derniers lancements annulables (runs_undo.go)
	active     map[int64]*activeRun // lancements en cours (runs.go)
	runSeq     int64
	lastAuto   map[string]RunReport // dernier lancement automatique de chaque raccourci
	http       *http.Client
	sorter     *Sorter
	outbox     *Outbox
	remoteURL  func() string // adresse de la télécommande sur le réseau local
	bridgeBase func() string // http://ip:port du pont
	miles      *milestones   // lancements comptés (milestones.go)
	showQR     func(kind, text, paths string, minutes int) (string, error)
	lanShare   func(paths string) (string, error)
}

func NewEngine(s *Store) *Engine {
	e := &Engine{store: s, http: &http.Client{Timeout: 30 * time.Second}}
	if s != nil {
		e.scenes, e.basket, e.miles = newSceneStore(s.dir), newBasket(s.dir), newMilestones(s.dir)
	}
	return e
}

func (e *Engine) History() []RunReport {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]RunReport, len(e.history))
	copy(out, e.history)
	return out
}

func (e *Engine) record(r RunReport) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if r.Source == "automatisation" {
		if e.lastAuto == nil {
			e.lastAuto = map[string]RunReport{}
		}
		slim := r
		slim.Log, slim.Result = nil, preview(r.Result, 200)
		e.lastAuto[r.ShortcutID] = slim
	}
	e.history = append([]RunReport{r}, e.history...)
	if len(e.history) > 40 {
		e.history = e.history[:40]
	}
}

// Run exécute un raccourci et enregistre le rapport dans l'historique.
func (e *Engine) Run(sc *Shortcut, input, source string) RunReport {
	noteActivity()
	ctx, id, done := e.begin(sc, source)
	defer done()
	rc := &runCtx{ctx: ctx, runID: id, input: input, vars: map[string]string{}, source: source, undo: &undoLog{}}
	// Seul le texte envoyé depuis l'iPhone répond d'office à « Demander » ou
	// « Choisir » (il a été tapé pour ça). Ailleurs, l'entrée est une donnée
	// (fichier cliqué, lettre de clé USB…) : elle reste dans {{entrée}} et la
	// question est bien posée.
	rc.inputConsumed = source != "iPhone" && source != "test" && source != "recherche (texte)"
	r := e.run(sc, rc)
	done() // plus « en cours » dès maintenant, avant les notifications
	e.pushUndo(id, sc, rc.undo)
	r.RunID, r.Undo = id, len(rc.undo.ops)
	e.record(r)
	e.miles.add()
	logf("exécution « %s » (%s) : ok=%v %s", sc.Name, source, r.OK, r.Error)
	cfg := e.store.Config()
	if source != "éditeur" && source != "lanceur" {
		switch {
		case !r.OK && cfg.NotifyErrors:
			plat.Notify("Échec : "+sc.Name, preview(r.Error, 200))
		case r.OK && cfg.NotifyRuns && source != "iPhone":
			msg := "Terminé"
			if r.Cancelled {
				msg = "Arrêté"
			} else if r.Stopped {
				msg = "Arrêté par une condition"
			}
			plat.Notify(sc.Name, msg)
		}
	}
	return r
}

func (e *Engine) run(sc *Shortcut, rc *runCtx) RunReport {
	start := time.Now()
	r := RunReport{ShortcutID: sc.ID, Name: sc.Name, Source: rc.source, StartedAt: start.UnixMilli()}
	rc.sc = sc
	if rc.input != "" {
		rc.result = rc.input
	}
	nodes, err := parseFlow(sc.Actions)
	if err == nil {
		err = e.safeExec(nodes, rc)
	}
	r.Log = rc.log
	r.Result = rc.result
	r.DurationMs = time.Since(start).Milliseconds()
	switch {
	case err != nil && rc.ctx.Err() != nil: // arrêt demandé : ni réussite ni échec
		r.OK, r.Stopped, r.Cancelled, r.Result = true, true, true, ""
	case err == nil:
		r.OK = true
	case errors.Is(err, errStopped), errors.Is(err, errStop):
		r.OK, r.Stopped = true, true
	default:
		r.Error = err.Error()
	}
	return r
}

var firstNumber = regexp.MustCompile(`[0-9]+(?:[.,][0-9]+)?`)

// safeExec transforme une panne interne (bug, fichier piégé) en erreur du
// raccourci au lieu de faire tomber Declic.
func (e *Engine) safeExec(nodes []*node, rc *runCtx) (err error) {
	defer func() {
		if p := recover(); p != nil {
			logf("panne interne : %v\n%s", p, debug.Stack())
			err = fmt.Errorf("erreur interne de Declic (%v) : détails dans declic.log", p)
		}
	}()
	return e.execNodes(nodes, rc)
}

func (rc *runCtx) expand(s string) string {
	return varPattern.ReplaceAllStringFunc(s, func(m string) string {
		name := foldName(varPattern.FindStringSubmatch(m)[1])
		if b, ok := builtinAliases[name]; ok {
			now := time.Now()
			switch b {
			case "resultat":
				return rc.result
			case "entree":
				return rc.input
			case "presse-papier":
				t, _ := plat.ClipboardGet()
				return t
			case "date":
				return now.Format("02/01/2006")
			case "heure":
				return now.Format("15:04")
			case "date-heure":
				return now.Format("2006-01-02 15-04-05")
			case "date-iso":
				return now.Format("2006-01-02")
			case "documents":
				return plat.KnownFolder("documents")
			case "images":
				return plat.KnownFolder("pictures")
			case "telechargements":
				return plat.KnownFolder("downloads")
			case "videos":
				return plat.KnownFolder("videos")
			case "bureau":
				return plat.KnownFolder("desktop")
			case "pc":
				h, _ := os.Hostname()
				return h
			case "source":
				return rc.source
			case "jour":
				return T(weekdaysFR[now.Weekday()])
			case "utilisateur":
				return userName()
			case "appli-active":
				v, _ := plat.WindowOp("active_app", "")
				return v
			case "titre-fenetre":
				v, _ := plat.WindowOp("active_title", "")
				return v
			case "batterie":
				if b := plat.Sense().Battery; b >= 0 {
					return strconv.Itoa(b)
				}
				return ""
			case "wifi":
				return plat.WifiSSID()
			case "musique":
				m, _ := plat.MediaNow()
				if m.Artist != "" && m.Title != "" {
					return m.Artist + " – " + m.Title
				}
				return m.Title
			case "etat":
				if rc.sc != nil && rc.sc.States != nil {
					if i, err := buttons.Current(rc.sc); err == nil && i >= 0 {
						return rc.sc.States.States[i].Name
					}
				}
				return ""
			}
		}
		if v, ok := rc.vars[name]; ok {
			return v
		}
		if v, ok := globals.Get(name); ok { // variable gardée par un autre raccourci
			return v
		}
		if v, ok := plugins.State(name); ok { // {{obs.scene}}…
			return v
		}
		if alias, ok := loopAliases[name]; ok {
			if v, ok := rc.vars[alias]; ok {
				return v
			}
		}
		return m // variable inconnue : laissée telle quelle
	})
}

func boolParam(p map[string]string, def *ActionDef, key string) bool {
	v, ok := p[key]
	if !ok {
		v = fieldDefault(def, key)
	}
	return v == "true" || v == "1" || v == "oui"
}

func fieldDefault(def *ActionDef, key string) string {
	for _, f := range def.Fields {
		if f.Key == key {
			return f.Default
		}
	}
	return ""
}

func (e *Engine) exec(a Action, def *ActionDef, rc *runCtx) (string, error) {
	// raw : valeur brute (défaut si absente) ; val : valeur avec variables remplacées
	raw := func(k string) string {
		if v, ok := a.Params[k]; ok {
			return v
		}
		return fieldDefault(def, k)
	}
	if def.Plugin != "" {
		return e.execPlugin(a, def, rc)
	}
	switch a.Type {
	case "state_set":
		return e.execStateSet(a, def, rc)
	case "wifi", "mic", "keyboard_layout":
		return e.execSysState(a, def, rc)
	}
	val := func(k string) string { return rc.expand(raw(k)) }
	num := func(k string, d float64) float64 {
		f, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(val(k)), ",", "."), 64)
		if err != nil {
			return d
		}
		return f
	}

	switch a.Type {
	case "open":
		t := strings.TrimSpace(val("target"))
		if t == "" {
			return "", errors.New("rien à ouvrir")
		}
		if boolParam(a.Params, def, "admin") {
			return "", plat.OpenAdmin(t, val("args"))
		}
		return "", plat.Open(t, val("args"))
	case "kill":
		var errs []string
		n := 0
		for _, p := range strings.FieldsFunc(val("process"), func(r rune) bool { return r == ',' || r == ';' || r == '\n' }) {
			if p = processNameOf(p); p == "" { // un chemin ou un raccourci : son nom de programme
				continue
			}
			n++
			if err := plat.KillProcess(p); err != nil {
				errs = append(errs, err.Error())
			}
		}
		if n == 0 {
			return "", errors.New("aucune appli indiquée")
		}
		if len(errs) > 0 {
			return "", errors.New(strings.Join(errs, " ; "))
		}
		return "", nil
	case "run":
		timeout := time.Duration(num("timeout", 60) * float64(time.Second))
		if timeout <= 0 {
			timeout = 60 * time.Second
		}
		ctx, cancel := context.WithTimeout(rc.ctx, timeout)
		// Les variables restent du texte : jamais interprétées comme du code (scriptvars.go).
		script, shell, env := scriptWithVars(raw("shell"), raw("script"), rc.expand)
		withEnv := func(c *exec.Cmd) *exec.Cmd {
			if len(env) > 0 {
				c.Env = append(os.Environ(), env...)
			}
			return c
		}
		cmd := withEnv(plat.Command(ctx, shell, script, boolParam(a.Params, def, "visible")))
		if !boolParam(a.Params, def, "wait") {
			cancel()
			cmd = withEnv(plat.Command(context.Background(), shell, script, boolParam(a.Params, def, "visible")))
			if err := cmd.Start(); err != nil {
				return "", err
			}
			go func() { _ = cmd.Wait() }()
			return "", nil
		}
		defer cancel()
		var out, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &stderr
		err := cmd.Run()
		if errors.Is(err, exec.ErrWaitDelay) {
			err = nil // commande finie ; un programme qu'elle a lancé garde sa sortie ouverte
		}
		res := strings.TrimRight(strings.ReplaceAll(out.String(), "\r\n", "\n"), " \t\n")
		if ctx.Err() == context.DeadlineExceeded {
			return res, errors.New("délai dépassé")
		}
		if err != nil {
			msg := strings.TrimSpace(stderr.String())
			if msg == "" {
				msg = err.Error()
			}
			return res, errors.New(firstLines(msg, 3))
		}
		return res, nil
	case "powerplan":
		return "", plat.PowerPlan(raw("plan"))
	case "system":
		return "", plat.System(raw("command"))
	case "media":
		return "", plat.Media(raw("key"), int(num("repeat", 1)))
	case "keys":
		return "", plat.SendKeys(raw("combo"))
	case "wait":
		mult := map[string]float64{"min": 60, "h": 3600}[raw("unit")]
		if mult == 0 {
			mult = 1
		}
		// « 10 », « 10 min », « 2,5 » : on prend le premier nombre écrit.
		txt := strings.TrimSpace(val("seconds"))
		if txt == "" {
			txt = "1"
		}
		n, ok := parseNumber(firstNumber.FindString(txt))
		if !ok || n < 0 {
			return "", fmt.Errorf("durée invalide « %s »", txt)
		}
		d := time.Duration(n * mult * float64(time.Second))
		if d > 24*time.Hour {
			return "", errors.New("attente trop longue (24 h maximum)")
		}
		select {
		case <-time.After(d):
		case <-rc.ctx.Done():
			return "", rc.ctx.Err()
		}
		return "", nil
	case "clipboard_get":
		return plat.ClipboardGet()
	case "clipboard_set":
		return "", plat.ClipboardSet(val("text"))
	case "text":
		return val("text"), nil
	case "clean":
		return cleanText(val("text"), raw("mode")), nil
	case "case":
		return changeCase(val("text"), raw("mode")), nil
	case "replace":
		return replaceText(val("text"), raw("find"), val("with"), boolParam(a.Params, def, "regex"), boolParam(a.Params, def, "ignorecase"))
	case "extract":
		return extractText(val("text"), raw("what")), nil
	case "notify":
		plat.Notify(val("title"), val("message"))
		return "", nil
	case "ask":
		if rc.input != "" && !rc.inputConsumed {
			rc.inputConsumed = true
			return rc.input, nil
		}
		v, ok, err := plat.Ask(rc.ctx, val("prompt"), val("default"))
		if err != nil {
			return "", err
		}
		if !ok {
			return "", errStopped
		}
		return v, nil
	case "condition":
		if !evalCondition(val("value"), raw("op"), val("compare")) {
			return "", errStopped
		}
		return "", nil
	case "http":
		return e.doHTTP(rc.ctx, raw("method"), val("url"), val("headers"), val("body"))
	case "ntfy":
		p, _ := strconv.Atoi(raw("priority"))
		return "", phoneNotify(e.store.Config(), NtfyMsg{Title: val("title"), Message: val("message"), Priority: p, Click: strings.TrimSpace(val("click"))})
	case "send_iphone":
		return e.sendToPhone(raw("what"), val("path"), boolParam(a.Params, def, "notify"))
	case "copy_image":
		b, err := os.ReadFile(cleanPath(val("path")))
		if err != nil {
			return "", fmt.Errorf("image introuvable : %v", err)
		}
		png, err := toPNG(b)
		if err != nil {
			return "", err
		}
		return "", plat.ClipboardSetImagePNG(png)
	case "screenshot":
		var png []byte
		var err error
		if raw("mode") == "full" {
			png, err = plat.CaptureScreenPNG()
		} else if raw("mode") == "window" {
			// La fenêtre active : tout l'écran, recadré sur elle.
			if x, y, w, h, ok := plat.ActiveWindowRect(); !ok {
				err = errors.New(T("aucune fenêtre active"))
			} else if png, err = plat.CaptureScreenPNG(); err == nil {
				png, err = cropPNG(png, x, y, w, h)
			}
		} else {
			png, err = captureZone(rc.ctx)
		}
		if err != nil {
			return "", err
		}
		dir := cleanPath(val("folder"))
		if dir == "" {
			dir = brandDir(plat.KnownFolder("pictures"), "Captures Declic")
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
		p := uniquePath(dir, "Capture "+time.Now().Format("2006-01-02 15-04-05")+".png")
		if err := os.WriteFile(p, png, 0o644); err != nil {
			return "", err
		}
		if raw("mode") != "zone" && boolParam(a.Params, def, "copy") {
			_ = plat.ClipboardSetImagePNG(png)
		}
		return p, nil
	case "file_append":
		p := cleanPath(val("path"))
		if p == "" {
			return "", errors.New("aucun fichier indiqué")
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return "", err
		}
		text := val("text")
		if raw("mode") == "overwrite" {
			return "", os.WriteFile(p, []byte(text), 0o644)
		}
		f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			return "", err
		}
		defer f.Close()
		text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\n", lineBreak)
		if st, err := f.Stat(); err == nil && st.Size() > 0 {
			text = lineBreak + text
		} else if strings.EqualFold(filepath.Ext(p), ".csv") {
			text = "\uFEFF" + text // sans ce repère, Excel lit mal les accents
		}
		_, err = f.WriteString(text)
		return "", err
	case "file_read":
		f, err := os.Open(cleanPath(val("path")))
		if err != nil {
			return "", fmt.Errorf("lecture impossible : %v", err)
		}
		b, err := io.ReadAll(io.LimitReader(f, 4<<20)) // un fichier énorme n'est pas chargé en entier
		_ = f.Close()
		if err != nil {
			return "", fmt.Errorf("lecture impossible : %v", err)
		}
		return strings.TrimPrefix(string(b), "\uFEFF"), nil
	case "sort_downloads":
		if e.sorter == nil {
			return "", errors.New("rangement indisponible")
		}
		var n int
		var err error
		if f := strings.TrimSpace(val("folder")); f != "" {
			n, err = e.sorter.Run(f, true)
		} else {
			n, err = e.sorter.RunAll(true)
		}
		if err != nil {
			return "", err
		}
		return plural(n, T("fichier rangé"), T("fichiers rangés")), nil
	case "ocr":
		return e.ocr(rc, raw("source"), val("path"))
	case "paste_text":
		return "", pasteOver(val("text"), boolParam(a.Params, def, "restore"))
	case "url_encode":
		return url.QueryEscape(val("text")), nil
	case "choose":
		var items []string
		for _, l := range strings.Split(strings.ReplaceAll(val("items"), "\r", ""), "\n") {
			if l = strings.TrimSpace(l); l != "" {
				items = append(items, l)
			}
		}
		if len(items) == 0 {
			return "", errors.New("la liste est vide")
		}
		if rc.input != "" && !rc.inputConsumed {
			rc.inputConsumed = true
			return rc.input, nil
		}
		v, ok, err := plat.Choose(rc.ctx, val("prompt"), items)
		if err != nil {
			return "", err
		}
		if !ok {
			return "", errStopped
		}
		return v, nil
	case "run_shortcut":
		if rc.depth >= 5 {
			return "", errors.New("trop de raccourcis imbriqués")
		}
		sub, ok := e.store.Find(raw("shortcut"))
		if !ok {
			return "", errors.New("raccourci introuvable")
		}
		child := &runCtx{ctx: rc.ctx, runID: rc.runID, input: val("input"), vars: map[string]string{}, source: rc.source, depth: rc.depth + 1, dry: rc.dry, undo: rc.undo}
		r := e.run(sub, child)
		if rc.dry {
			for _, l := range r.Log {
				rc.addLog("   " + l)
			}
		}
		if !r.OK {
			return "", errors.New(r.Error)
		}
		if r.Cancelled {
			return "", rc.ctx.Err() // l'arrêt vaut pour toute la chaîne
		}
		return r.Result, nil
	case "stop_shortcut":
		id := ""
		if ref := strings.TrimSpace(raw("shortcut")); ref != "" {
			sc, ok := e.store.Find(ref)
			if !ok {
				return "", errors.New("raccourci introuvable")
			}
			id = sc.ID
		}
		return strconv.Itoa(e.StopRuns(id, rc.runID)), nil
	}
	switch a.Type {
	case "scene":
		return e.execScene(a, def, rc)
	case "basket":
		return e.execBasket(a, def, rc)
	}
	if out, ok, err := e.execScreen(a, def, rc); ok {
		return out, err
	}
	return e.execCore(a, def, rc)
}

func firstLines(s string, n int) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r", ""), "\n")
	if len(lines) > n {
		lines = lines[:n]
	}
	return strings.Join(lines, " ")
}

func (e *Engine) doHTTP(ctx context.Context, method, url, headers, body string) (string, error) {
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return "", errors.New("l'adresse doit commencer par http:// ou https://")
	}
	var rdr io.Reader
	if body != "" {
		rdr = strings.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, rdr)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(headers, "\n") {
		if k, v, ok := strings.Cut(line, ":"); ok && strings.TrimSpace(k) != "" {
			req.Header.Set(strings.TrimSpace(k), strings.TrimSpace(v))
		}
	}
	if body != "" && req.Header.Get("Content-Type") == "" {
		if json.Valid([]byte(body)) {
			req.Header.Set("Content-Type", "application/json")
		} else {
			req.Header.Set("Content-Type", "text/plain; charset=utf-8")
		}
	}
	resp, err := e.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode >= 400 {
		return string(b), fmt.Errorf("réponse HTTP %d", resp.StatusCode)
	}
	return string(b), nil
}

const lineBreak = "\r\n"

// captureZone ouvre l'outil de sélection de Windows et attend l'image.
func captureZone(ctx context.Context) ([]byte, error) {
	before := plat.ClipboardSeq()
	if err := plat.LaunchScreenClip(); err != nil {
		return nil, err
	}
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
		if plat.ClipboardSeq() == before {
			continue
		}
		png, err := plat.ClipboardImagePNG()
		if err != nil {
			return nil, err
		}
		if png != nil {
			return png, nil
		}
	}
	return nil, errors.New("capture annulée ou trop longue (60 s)")
}

func (e *Engine) ocr(rc *runCtx, source, path string) (string, error) {
	switch source {
	case "file":
		p := cleanPath(path)
		if p == "" {
			return "", errors.New("aucun fichier image indiqué")
		}
		return plat.OCR(p)
	}
	var png []byte
	var err error
	if source == "clipboard" {
		if fs, _ := plat.ClipboardFiles(); len(fs) > 0 && isImageFile(fs[0]) {
			return plat.OCR(fs[0])
		}
		png, err = plat.ClipboardImagePNG()
		if err == nil && png == nil {
			err = errors.New("le presse-papier ne contient pas d'image")
		}
	} else {
		png, err = captureZone(rc.ctx)
	}
	if err != nil {
		return "", err
	}
	tmp := filepath.Join(dataDir(), "tmp")
	_ = os.MkdirAll(tmp, 0o700)
	p := filepath.Join(tmp, "ocr-"+newID()+".png")
	if err := os.WriteFile(p, png, 0o600); err != nil {
		return "", err
	}
	defer os.Remove(p)
	return plat.OCR(p)
}

// cleanPath accepte \ ou / et les %VARIABLES% Windows.
func cleanPath(p string) string {
	p = strings.Trim(strings.TrimSpace(expandWinEnv(strings.TrimSpace(p))), `"`)
	if p == "" {
		return ""
	}
	return filepath.Clean(filepath.FromSlash(strings.ReplaceAll(p, `\`, "/")))
}

// sendToPhone dépose un ou plusieurs éléments dans la boîte d'envoi et
// prévient le téléphone par une notification si demandé.
func (e *Engine) sendToPhone(what, value string, notify bool) (string, error) {
	if e.outbox == nil {
		return "", errors.New("boîte d'envoi indisponible")
	}
	var items []OutItem
	var paths []string
	switch what {
	case "text":
		if strings.TrimSpace(value) == "" {
			return "", errors.New("texte vide")
		}
		items = append(items, e.outbox.AddText(value))
	case "clipboard":
		if fs, _ := plat.ClipboardFiles(); len(fs) > 0 {
			for _, p := range fs {
				it, err := e.outbox.AddFile(p)
				if err != nil {
					return "", err
				}
				items = append(items, it)
			}
		} else if t, _ := plat.ClipboardGet(); strings.TrimSpace(t) != "" {
			items = append(items, e.outbox.AddText(t))
		} else if png, err := plat.ClipboardImagePNG(); err == nil && png != nil {
			it, err := e.outbox.AddBytes("Image "+time.Now().Format("2006-01-02 15-04-05")+".png", png)
			if err != nil {
				return "", err
			}
			items = append(items, it)
		} else {
			return "", errors.New("le presse-papier est vide")
		}
	default:
		for _, line := range strings.Split(strings.ReplaceAll(value, "\r", ""), "\n") {
			if p := cleanPath(line); p != "" {
				paths = append(paths, p)
			}
		}
		if len(paths) == 0 {
			return "", errors.New("aucun fichier indiqué")
		}
		for _, p := range paths {
			it, err := e.outbox.AddFile(p)
			if err != nil {
				return "", err
			}
			items = append(items, it)
		}
	}
	names := make([]string, len(items))
	for i, it := range items {
		names[i] = it.Name
	}
	result := strings.Join(names, "\n")
	cfg := e.store.Config()
	if !notify || !phoneNotifyOn(cfg) {
		return result, nil
	}
	click := ""
	if e.remoteURL != nil {
		click = e.remoteURL()
	}
	var errs []string
	for _, it := range items {
		var err error
		switch {
		case it.Kind == "text":
			msg := NtfyMsg{Title: "Depuis le PC", Message: it.Text}
			if u := strings.TrimSpace(it.Text); (strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://")) && !strings.ContainsAny(u, " \n") {
				msg.Click = u
				msg.Title = "Lien depuis le PC"
			}
			err = phoneNotify(cfg, msg)
		default:
			_, p, _ := e.outbox.Get(it.ID)
			err = phoneNotifyFile(cfg, p, it.Name, it.Size, NtfyMsg{Title: "Depuis le PC", Message: it.Name}, click)
		}
		if err != nil {
			errs = append(errs, err.Error())
		}
	}
	if len(errs) > 0 {
		// L'envoi a réussi (télécommande) : on signale juste la notification ratée.
		logf("envoi au téléphone : notification impossible : %s", errs[0])
		plat.Notify("Notification téléphone impossible", "Disponible quand même dans la télécommande. "+errs[0])
	}
	return result, nil
}
