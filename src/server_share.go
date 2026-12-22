package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ---------------------------------------------------------------------------
// Lanceur : exécution sans attendre (mini-lanceur)

func (a *App) hStart(w http.ResponseWriter, r *http.Request) {
	sc, ok := a.store.Get(r.PathValue("id"))
	if !ok {
		writeErr(w, 404, "raccourci introuvable")
		return
	}
	src := r.URL.Query().Get("source")
	if src == "" {
		src = "lanceur"
	}
	if src == "recherche" && a.launcher != nil { // touche de la grille du mini-lanceur
		a.launcher.noteUse("sc:" + sc.ID)
	}
	go func() {
		// laisse au mini-lanceur le temps de se cacher et à l'appli
		// précédente de reprendre le premier plan
		time.Sleep(250 * time.Millisecond)
		a.engine.Run(sc, "", src)
	}()
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ---------------------------------------------------------------------------
// Partage : fichiers .declic

type shareFile struct {
	Declic    int               `json:"declic"`
	App       string            `json:"app"`
	Version   string            `json:"version"`
	Shortcuts []*Shortcut       `json:"shortcuts"`
	Images    map[string][]byte `json:"images,omitempty"` // images des touches (base64)
	// Une page de l'Accueil : ses éléments « #2 » renvoient au 3e raccourci du fichier.
	Page *LauncherPage `json:"page,omitempty"`
	// Les connexions installées dont le contenu a besoin (fichiers .declicplugin).
	Plugins []json.RawMessage `json:"plugins,omitempty"`
}

func exportable(sc *Shortcut) *Shortcut {
	c := clone(sc)
	c.ID, c.Installed, c.Hotkey, c.Order, c.UpdatedAt = "", nil, "", 0, 0
	return c
}

func (a *App) exportTo(list []*Shortcut, name string, page ...*LauncherPage) (string, error) {
	f := shareFile{Declic: 1, App: appName, Version: version}
	if len(page) > 0 {
		f.Page = page[0]
	}
	for _, sc := range list {
		f.Shortcuts = append(f.Shortcuts, exportable(sc))
	}
	f.Images = shortcutImages(list)
	f.Plugins = pluginsToShare(list, f.Page)
	b, _ := json.MarshalIndent(f, "", "  ")
	dir := plat.KnownFolder("downloads")
	if dir == "" {
		dir = a.store.dir
	}
	_ = os.MkdirAll(dir, 0o755)
	p := uniquePath(dir, sanitizeFilename(name)+".declic")
	if err := os.WriteFile(p, b, 0o644); err != nil {
		return "", err
	}
	plat.Reveal(p)
	return p, nil
}

func (a *App) hExport(w http.ResponseWriter, r *http.Request) {
	var list []*Shortcut
	name := "Mes raccourcis Declic"
	if id := r.PathValue("id"); id != "" {
		sc, ok := a.store.Get(id)
		if !ok {
			writeErr(w, 404, "raccourci introuvable")
			return
		}
		list, name = []*Shortcut{sc}, sc.Name
	} else {
		list = a.store.List()
	}
	p, err := a.exportTo(list, name)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]string{"path": p})
}

// Ce qu'un raccourci importé peut faire de sensible : affiché avant l'ajout.
var riskLabels = map[string]string{
	"run":            "exécuter des commandes",
	"kill":           "fermer des applis",
	"file_trash":     "mettre des fichiers à la Corbeille",
	"file_copy":      "copier ou déplacer des fichiers",
	"file_rename":    "renommer des fichiers",
	"empty_trash":    "vider la Corbeille",
	"system":         "verrouiller, mettre en veille ou éteindre le PC",
	"http":           "contacter des sites web",
	"download":       "télécharger des fichiers",
	"discord":        "publier sur Discord",
	"open":           "ouvrir des programmes ou des sites",
	"keys":           "simuler des touches du clavier",
	"paste_text":     "taper du texte",
	"send_iphone":    "envoyer des fichiers au téléphone",
	"file_append":    "écrire dans des fichiers",
	"unzip":          "écrire dans des fichiers",
	"zip":            "écrire dans des fichiers",
	"mkdir":          "créer des dossiers",
	"sort_downloads": "copier ou déplacer des fichiers",
	"type_text":      "taper du texte",
	"mouse":          "contrôler la souris",
	"click_button":   "contrôler la souris",
	"screen_record":  "filmer l'écran",
	"ntfy":           "envoyer des messages sur Internet",
	"webhook":        "contacter des sites web",
	"wallpaper":      "changer le fond d'écran",
	"powerplan":      "changer le mode d'alimentation",
}

// riskConnection : étape d'une connexion (« id.action »).
const riskConnection = "utiliser des connexions"

type importItem struct {
	Name     string   `json:"name"`
	Steps    int      `json:"steps"`
	Risks    []string `json:"risks"`
	Triggers int      `json:"triggers"`
}

func parseShare(data []byte) ([]*Shortcut, error) {
	list, _, err := parseShareFull(data)
	return list, err
}

func parseShareFull(data []byte) ([]*Shortcut, *LauncherPage, error) {
	list, err := parseShareOnly(data)
	if err != nil {
		return nil, nil, err
	}
	var f shareFile
	_ = json.Unmarshal(data, &f)
	return list, f.Page, nil
}

func parseShareOnly(data []byte) ([]*Shortcut, error) {
	var f shareFile
	if err := json.Unmarshal(data, &f); err != nil || f.Declic == 0 {
		// un raccourci seul, exporté à la main ?
		var sc Shortcut
		if json.Unmarshal(data, &sc) == nil && len(sc.Actions) > 0 {
			return []*Shortcut{&sc}, nil
		}
		return nil, errors.New("ce fichier n'est pas un raccourci Declic")
	}
	if len(f.Shortcuts) == 0 && f.Page == nil { // une page peut n'avoir que des widgets
		return nil, errors.New("le fichier ne contient aucun raccourci")
	}
	if len(f.Shortcuts) > 500 {
		return nil, errors.New("trop de raccourcis dans le fichier")
	}
	if err := checkShareActions(&f); err != nil {
		return nil, err
	}
	saveSharedImages(f.Images)
	return f.Shortcuts, nil
}

func previewImport(list []*Shortcut) []importItem {
	var out []importItem
	for _, sc := range list {
		seen := map[string]bool{}
		it := importItem{Name: sc.Name, Steps: len(sc.Actions), Triggers: len(sc.Triggers), Risks: []string{}}
		for _, act := range sc.Actions {
			l, ok := riskLabels[act.Type]
			if !ok && strings.Contains(act.Type, ".") {
				l, ok = riskConnection, true
			}
			if ok && !seen[l] {
				seen[l] = true
				it.Risks = append(it.Risks, l)
			}
		}
		sort.Strings(it.Risks)
		out = append(out, it)
	}
	return out
}

var (
	pendingImportMu sync.Mutex
	pendingImport   []byte
)

func (a *App) importShortcuts(list []*Shortcut, enableTriggers ...bool) ([]*Shortcut, error) {
	keep := len(enableTriggers) > 0 && enableTriggers[0]
	var added []*Shortcut
	for _, sc := range list {
		c := clone(sc)
		c.ID, c.Installed, c.Hotkey = newID(), nil, ""
		c.Remote = false // à réactiver volontairement
		if !keep {
			for i := range c.Triggers {
				c.Triggers[i].Disabled = true // jamais d'automatisme sans accord explicite
			}
		}
		if strings.TrimSpace(c.Name) == "" {
			c.Name = "Raccourci importé"
		}
		c.Order = len(a.store.List())
		if err := a.store.Put(c); err != nil {
			return added, err
		}
		got, _ := a.store.Get(c.ID)
		added = append(added, got)
	}
	return added, nil
}

func (a *App) hImportPreview(w http.ResponseWriter, r *http.Request) {
	var body struct{ Data string }
	if err := readJSON(r, &body); err != nil {
		writeErr(w, 400, "fichier illisible")
		return
	}
	list, page, pl, err := readShare([]byte(body.Data))
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, describeShare(list, page, pl))
}

func (a *App) hImport(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Data           string
		EnableTriggers bool
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, 400, "fichier illisible")
		return
	}
	list, page, pl, err := readShare([]byte(body.Data))
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	// Les connexions d'abord : la page ne garde que les widgets connus.
	if err := installShared(pl); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	added, err := a.importShortcuts(list, body.EnableTriggers)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if added == nil {
		added = []*Shortcut{}
	}
	out := map[string]any{"added": added}
	if page != nil {
		out["page"] = a.importPage(page, added)
	}
	writeJSON(w, 200, out)
}

func (a *App) hImportPending(w http.ResponseWriter, r *http.Request) {
	pendingImportMu.Lock()
	data := pendingImport
	if r.Method == http.MethodDelete {
		pendingImport = nil
	}
	pendingImportMu.Unlock()
	writeJSON(w, 200, map[string]string{"data": string(data)})
}

// queueImport : double-clic sur un fichier .declic dans l'Explorateur.
func (a *App) queueImport(path string) {
	b, err := os.ReadFile(path)
	if err != nil {
		plat.Notify("Import impossible", err.Error())
		return
	}
	if len(b) > 8<<20 {
		plat.Notify("Import impossible", "fichier trop gros")
		return
	}
	pendingImportMu.Lock()
	pendingImport = b
	pendingImportMu.Unlock()
	pendingNav.Store("import")
	plat.OpenEditorWindow(a.editorURL() + "#import")
}

// ---------------------------------------------------------------------------
// Kit bêta : rapport de problème, mises à jour

var redactPattern = regexp.MustCompile(`("(?:token|ntfyTopic)"\s*:\s*)"[^"]*"`)

var (
	scrubPath   = regexp.MustCompile(`/k/[0-9A-Za-z]{8,}`)
	scrubQuery  = regexp.MustCompile(`(?i)([?&](?:key|apikey|api_key|token|access_token|auth|secret|password|pass|sig|signature|code)=)[^&\s"'<>]+`)
	scrubBearer = regexp.MustCompile(`(?i)(bearer\s+)[A-Za-z0-9._~+/=-]{8,}`)
)

// scrubReport retire d'un fichier du rapport de problème ce qui donnerait
// accès au PC ou à un service : jeton du téléphone, secret de l'éditeur,
// sujet ntfy, clés passées dans les adresses, jetons « Bearer ». Le rapport
// finit souvent joint à une Issue publique.
func scrubReport(b []byte, secrets ...string) []byte {
	for _, s := range secrets {
		if len(s) >= 4 {
			b = bytes.ReplaceAll(b, []byte(s), []byte("(masqué)"))
		}
	}
	b = scrubPath.ReplaceAll(b, []byte("/k/(masqué)"))
	b = scrubQuery.ReplaceAll(b, []byte("${1}(masqué)"))
	return scrubBearer.ReplaceAll(b, []byte("${1}(masqué)"))
}

func (a *App) hReport(w http.ResponseWriter, r *http.Request) {
	var body struct{ Note string }
	_ = readJSON(r, &body)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	cfg0 := a.store.Config()
	add := func(name string, data []byte) {
		f, err := zw.Create(name)
		if err == nil {
			_, _ = f.Write(scrubReport(data, cfg0.Token, a.secret, cfg0.NtfyTopic))
		}
	}
	// Raccourcis sans leurs secrets (webhooks, en-têtes avec clés d'API…).
	var scs []Shortcut
	for _, sc := range a.store.List() {
		c := *sc
		c.Actions = make([]Action, len(sc.Actions))
		for i, act := range sc.Actions {
			act.Params = maps.Clone(act.Params)
			for k := range act.Params {
				switch k {
				case "webhook", "headers", "body", "password", "token":
					act.Params[k] = "(masqué)"
				}
			}
			c.Actions[i] = act
		}
		scs = append(scs, c)
	}
	if b, err := json.MarshalIndent(scs, "", "  "); err == nil {
		add("shortcuts.json", b)
	}
	for _, n := range []string{"declic.log", "declic.log.old"} {
		if b, err := os.ReadFile(filepath.Join(a.store.dir, n)); err == nil {
			add(n, b)
		}
	}
	if b, err := os.ReadFile(filepath.Join(a.store.dir, "config.json")); err == nil {
		add("config.json", redactPattern.ReplaceAll(b, []byte(`$1"(masqué)"`)))
	}
	for _, n := range []string{"crash.log", "crash.log.old"} {
		if b, err := os.ReadFile(filepath.Join(a.store.dir, n)); err == nil && len(b) > 0 {
			if len(b) > 128<<10 {
				b = b[len(b)-128<<10:]
			}
			add(n, b)
		}
	}
	if b := plugins.reportJSON(); len(b) > 0 {
		add("connexions.json", b)
	}
	osv, _ := plat.SysInfo("os")
	cfg := a.store.Config()
	info := fmt.Sprintf("Declic %s\nSystème : %s\nArchitecture : %s\nExécutable : %s\nAvertissement : %s\nPont : %v (port %d)\nRéseaux : %d\nntfy réglé : %v\nRaccourcis : %d\nErreurs de raccourcis clavier : %v\nDate : %s\n\nNote de l'utilisateur :\n%s\n",
		version, osv, runtime.GOARCH, a.exePath, exeWarning(a.exePath), cfg.BridgeOn(), cfg.BridgePort,
		len(lanAddresses()), cfg.NtfyTopic != "", len(a.store.List()), plat.HotkeyErrors(), time.Now().Format(time.RFC3339), body.Note)
	add("infos.txt", []byte(info))
	// Historique sans résultats ni journal : ils contiennent souvent le presse-papier.
	runs := a.engine.History()
	for i := range runs {
		runs[i].Result, runs[i].Log = "", nil
	}
	hist, _ := json.MarshalIndent(runs, "", "  ")
	add("executions.json", hist)
	if err := zw.Close(); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	// Sur le bureau, sinon dans Téléchargements, sinon dans le dossier des données.
	dir := a.store.dir
	for _, k := range []string{"desktop", "downloads"} {
		if d := plat.KnownFolder(k); d != "" {
			if st, err := os.Stat(d); err == nil && st.IsDir() {
				dir = d
				break
			}
		}
	}
	p := uniquePath(dir, "Rapport Declic "+time.Now().Format("2006-01-02 15-04")+".zip")
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	plat.Reveal(p)
	writeJSON(w, 200, map[string]string{"path": p})
}

// updateRepo : dépôt GitHub des versions publiées (« propriétaire/dépôt »).
// Vide tant que le projet n'est pas publié : la vérification est alors masquée.
var updateRepo = ""

// supportURL : page de don (Ko-fi, GitHub Sponsors…), fixée à la compilation.
// Vide : rien ne s'affiche. Jamais de rappel insistant : une ligne discrète en
// bas de la barre de gauche et un bouton dans À propos, c'est tout.
var supportURL = ""

// shownSupportURL : rien dans l'édition Store (règles du Store sur les liens
// de paiement externes), sinon la page de don fixée à la compilation.
func shownSupportURL() string {
	if storeBuild {
		return ""
	}
	return supportURL
}

type updateInfo struct {
	Available bool   `json:"available"`
	Version   string `json:"version"`
	URL       string `json:"url"`
	Notes     string `json:"notes"`
	OneClick  bool   `json:"oneClick"`
}

func versionParts(v string) [3]int {
	var p [3]int
	fmt.Sscanf(strings.TrimPrefix(strings.TrimSpace(v), "v"), "%d.%d.%d", &p[0], &p[1], &p[2])
	return p
}

func newerVersion(a, b string) bool { // a > b ?
	x, y := versionParts(a), versionParts(b)
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

func checkUpdate(ctx context.Context) (updateInfo, error) {
	rel, err := latestRelease(ctx)
	if err != nil {
		return updateInfo{}, err
	}
	_, auto := rel.asset(exeAsset + ".sha256")
	return updateInfo{Available: newerVersion(rel.Tag, version), Version: strings.TrimPrefix(rel.Tag, "v"), URL: rel.URL, Notes: preview(rel.Body, 600), OneClick: auto}, nil
}

func (a *App) hUpdate(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	u, err := checkUpdate(ctx)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, u)
}

// ---------------------------------------------------------------------------
// Pont : réglages pour la télécommande (adresse de connexion, liens iCloud)

func (b *Bridge) hSetup(w http.ResponseWriter, r *http.Request) {
	cfg := b.app.store.Config()
	writeJSON(w, 200, map[string]any{
		"connect": "http://" + r.Host + "/k/" + cfg.Token,
		"links":   []any{},
		"wol":     wolInfo(),
		"power":   !cfg.NoPowerButtons,
		"pad":     cfg.PhonePad,
	})
}

func validIOSLinks(in []IOSLink) []IOSLink {
	out := []IOSLink{}
	for _, l := range in {
		l.Name, l.URL = strings.TrimSpace(l.Name), strings.TrimSpace(l.URL)
		if l.Name == "" || !strings.HasPrefix(l.URL, "https://www.icloud.com/shortcuts/") {
			continue
		}
		out = append(out, l)
		if len(out) >= 20 {
			break
		}
	}
	return out
}

func cleanGroups(in []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, g := range in {
		g = strings.TrimSpace(g)
		if r := []rune(g); len(r) > 30 {
			g = string(r[:30])
		}
		k := strings.ToLower(g)
		if g == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, g)
	}
	return out
}

// pageWithSecret sert une page de l'éditeur avec le secret local.
func (a *App) pageWithSecret(name string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		page := strings.ReplaceAll(readWeb(name), "{{SECRET}}", a.secret)
		theme := ""
		switch name {
		case "editor.html":
			theme = a.themeHead("app")
		case "palette.html":
			theme = a.themeHead("launcher")
		}
		page = strings.Replace(page, "</head>", accentStyle()+theme+i18nScript(currentLang())+"</head>", 1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = io.WriteString(w, page)
	}
}

var hexColor = regexp.MustCompile(`^#[0-9a-f]{6}$`)

// accentStyle reprend la couleur d'accent de Windows dans l'interface.
func accentStyle() string {
	l, d := systemAccent()
	if !hexColor.MatchString(l) || !hexColor.MatchString(d) {
		return ""
	}
	return "<style>:root{--sys-accent:" + l + ";--sys-accent-dark:" + d + "}</style>"
}

// i18nScript : langue de la page, son dictionnaire et le traducteur (web/i18n.js).
func i18nScript(lang string) string {
	d := dictJSON(lang)
	if d == "" {
		d = "{}"
	}
	return "<script>window.DECLIC_LANG=" + strconv.Quote(lang) + ";window.DECLIC_DICT=" + strings.ReplaceAll(d, "</", "<\\/") + ";</script><script>" + readWeb("i18n.js") + "</script>"
}

// exportPage : une page de l'Accueil, ses raccourcis et sa mise en page.
func (a *App) exportPage(id string) (string, error) {
	var pg *LauncherPage
	for _, p := range a.store.Config().LauncherPages {
		if p.ID == id {
			c := p
			pg = &c
		}
	}
	if pg == nil {
		return "", errors.New(T("page introuvable"))
	}
	var list []*Shortcut
	index := map[string]string{}
	add := func(items []string) []string {
		out := []string{}
		for _, it := range items {
			if isWidgetItem(it) {
				out = append(out, it)
				continue
			}
			if ref, ok := index[it]; ok {
				out = append(out, ref)
				continue
			}
			if sc, ok := a.store.Get(it); ok {
				index[it] = fmt.Sprintf("#%d", len(list))
				list = append(list, sc)
				out = append(out, index[it])
			}
		}
		return out
	}
	page := &LauncherPage{Name: pg.Name, Items: add(pg.Items), Cols: pg.Cols, PhoneCols: pg.PhoneCols, Sizes: pg.Sizes, WOpts: pg.WOpts, PhoneOwn: pg.PhoneOwn, Apps: pg.Apps, AppsMode: pg.AppsMode, Full: pg.Full, Idle: pg.Idle}
	if pg.PhoneOwn {
		page.PhoneItems = add(pg.PhoneItems)
	}
	if len(list) == 0 && len(page.Items) == 0 && page.Full == "" {
		return "", errors.New(T("page vide"))
	}
	return a.exportTo(list, T("Page")+" "+pg.Name, page)
}

// importPage ajoute la page d'un fichier, reliée aux raccourcis importés, et
// donne son identifiant.
func (a *App) importPage(p *LauncherPage, added []*Shortcut) string {
	mapIDs := func(items []string) []string {
		out := []string{}
		for _, it := range items {
			if n, ok := strings.CutPrefix(it, "#"); ok {
				if i, err := strconv.Atoi(n); err == nil && i >= 0 && i < len(added) {
					out = append(out, added[i].ID)
				}
				continue
			}
			if isWidgetItem(it) {
				out = append(out, it)
			}
		}
		return out
	}
	np := LauncherPage{ID: newID(), Name: strings.TrimSpace(p.Name), Items: mapIDs(p.Items), Cols: p.Cols, PhoneCols: p.PhoneCols, Sizes: p.Sizes, WOpts: p.WOpts, PhoneOwn: p.PhoneOwn, Apps: p.Apps, AppsMode: p.AppsMode, Full: p.Full, Idle: p.Idle}
	if np.Name == "" {
		np.Name = T("Page importée")
	}
	if p.PhoneOwn {
		np.PhoneItems = mapIDs(p.PhoneItems)
	}
	known := map[string]bool{}
	for _, sc := range a.store.List() {
		known[sc.ID] = true
	}
	_ = a.store.UpdateConfig(func(c *Config) {
		names := map[string]bool{}
		for _, x := range c.LauncherPages {
			names[x.Name] = true
		}
		base := np.Name
		for i := 2; names[np.Name]; i++ {
			np.Name = fmt.Sprintf("%s (%d)", base, i)
		}
		c.LauncherPages = cleanPages(append(c.LauncherPages, np), func(id string) bool { return known[id] })
	})
	logf("page importée : %s (%d éléments)", np.Name, len(np.Items))
	return np.ID
}
