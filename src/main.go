package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"
)

const appName = "Declic"
const version = "0.36.0"

var (
	logMu   sync.Mutex
	logFile *os.File
)

func logf(format string, a ...any) {
	line := time.Now().Format("2006-01-02 15:04:05 ") + fmt.Sprintf(format, a...) + "\n"
	logMu.Lock()
	defer logMu.Unlock()
	if logFile != nil {
		_, _ = logFile.WriteString(line)
	}
	if os.Getenv("DECLIC_DEBUG") != "" {
		_, _ = os.Stderr.WriteString(line)
	}
}

func openLog(dir string) {
	p := filepath.Join(dir, "declic.log")
	if st, err := os.Stat(p); err == nil && st.Size() > 1<<20 {
		_ = os.Rename(p, p+".old")
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err == nil {
		logFile = f
	}
	// Un arrêt brutal (panne interne, erreur de Windows) laisse sa trace ici.
	cp := filepath.Join(dir, "crash.log")
	if st, err := os.Stat(cp); err == nil && st.Size() > 256<<10 {
		_ = os.Rename(cp, cp+".old")
	}
	if cf, err := os.OpenFile(cp, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); err == nil {
		_ = debug.SetCrashOutput(cf, debug.CrashOptions{})
	}
}

// recoverHTTP : une panne pendant une requête est notée dans le journal et
// renvoyée comme une erreur, au lieu de couper la connexion (« Declic ne
// répond plus »).
func recoverHTTP(w http.ResponseWriter, r *http.Request) {
	p := recover()
	if p == nil || p == http.ErrAbortHandler {
		if p != nil {
			panic(p)
		}
		return
	}
	logf("panne interne (%s %s) : %v\n%s", r.Method, r.URL.Path, p, debug.Stack())
	defer func() { _ = recover() }() // en-têtes déjà envoyés : tant pis
	writeErr(w, 500, fmt.Sprintf(T("erreur interne de Declic (%v) : détails dans declic.log"), p))
}

// safeGo lance une tâche de fond qui ne peut pas faire tomber Declic.
func safeGo(name string, f func()) {
	go func() {
		defer func() {
			if p := recover(); p != nil {
				logf("panne interne (%s) : %v\n%s", name, p, debug.Stack())
			}
		}()
		f()
	}()
}

// crashedLastTime : Declic s'est-il arrêté brutalement depuis le dernier
// démarrage ? (taille de crash.log retenue dans crash.seen)
func crashedLastTime(dir string) bool {
	st, err := os.Stat(filepath.Join(dir, "crash.log"))
	if err != nil || st.Size() == 0 {
		return false
	}
	seenPath := filepath.Join(dir, "crash.seen")
	seen, _ := os.ReadFile(seenPath)
	cur := strconv.FormatInt(st.Size(), 10)
	_ = os.WriteFile(seenPath, []byte(cur), 0o600)
	return strings.TrimSpace(string(seen)) != cur
}

type App struct {
	store    *Store
	engine   *Engine
	secret   string // secret local partagé entre l'éditeur et les autres instances
	exePath  string
	bridge   *Bridge
	auto     *Automations
	clips    *ClipHistory
	sorter   *Sorter
	outbox   *Outbox
	menu     menuSync
	menuRuns menuBatch
	launcher *Launcher
}

func (a *App) editorURL() string {
	return fmt.Sprintf("http://127.0.0.1:%d/", a.store.Config().EditorPort)
}

func loadSecret(dir string) string {
	p := filepath.Join(dir, "local.secret")
	if b, err := os.ReadFile(p); err == nil && len(strings.TrimSpace(string(b))) >= 16 {
		return strings.TrimSpace(string(b))
	}
	s := randomHex(16)
	_ = os.WriteFile(p, []byte(s), 0o600)
	return s
}

// forward transmet une commande à une instance déjà lancée.
func forward(dir, secret, path string) bool {
	ok, err := forwardErr(dir, secret, path)
	if err != nil {
		logf("transmission %s : %v", path, err)
	}
	return ok
}

func forwardErr(dir, secret, path string) (bool, error) {
	return forwardBody(dir, secret, path, nil)
}

func forwardBody(dir, secret, path string, body []byte) (bool, error) {
	port := 8786
	if b, err := os.ReadFile(filepath.Join(dir, "config.json")); err == nil {
		var c Config
		if json.Unmarshal(b, &c) == nil && c.EditorPort != 0 {
			port = c.EditorPort
		}
	}
	req, _ := http.NewRequest("POST", fmt.Sprintf("http://127.0.0.1:%d%s", port, path), bytes.NewReader(body))
	req.Header.Set("X-Declic-Secret", secret)
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return false, nil // aucune instance à l'écoute : cas normal
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("réponse %d de l'instance ouverte", resp.StatusCode)
	}
	return true, nil
}

func main() {
	// Mémoire : le ramasse-miettes passe plus souvent (moins de marge
	// gardée), et resserre encore au-delà de 150 Mo.
	debug.SetGCPercent(50)
	debug.SetMemoryLimit(150 << 20)
	if len(os.Args) >= 2 && os.Args[1] == "--media-watch" {
		os.Exit(MediaWatch(len(os.Args) > 2 && os.Args[2] == "--no-art"))
	}
	if len(os.Args) >= 3 && os.Args[1] == "--trash-data" {
		pid, _ := strconv.Atoi(os.Args[2])
		os.Exit(trashDataLater(pid))
	}
	dir := dataDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		fatal("Impossible de créer le dossier de données : " + err.Error())
	}
	openLog(dir)
	secret := loadSecret(dir)

	args := os.Args[1:]
	if len(args) >= 2 && (args[0] == "--window" || args[0] == "--popup" || args[0] == "--palette") {
		exitWithParent()
	}
	if len(args) >= 2 && args[0] == "--window" {
		runWindow(args[1])
		return
	}
	if len(args) >= 2 && args[0] == "--popup" {
		runPopup(args[1])
		return
	}
	if len(args) >= 2 && args[0] == "--palette" {
		runPalette(args[1])
		return
	}
	mode, runID := "editor", ""
	if len(args) >= 2 && args[0] == "run" {
		mode, runID = "run", args[1]
	} else if len(args) >= 1 && args[0] == "--updated" {
		mode = "updated"
	} else if len(args) >= 1 && args[0] == "--restart" {
		mode = "restart" // redémarrage demandé (reprise de données) : remplace l'instance en cours
	} else if len(args) >= 1 && (args[0] == "--background" || args[0] == "--fond") {
		mode = "background"
	} else if len(args) >= 2 && args[0] == "menu" {
		mode, runID = "menu", args[1]
	} else if len(args) >= 1 && args[0] == "send" {
		mode = "send"
	} else if len(args) >= 1 && args[0] == "share" {
		mode = "share"
	} else if len(args) >= 2 && args[0] == "import" {
		mode = "import"
	} else if len(args) == 0 && startedWithWindows() {
		mode = "background" // version Store lancée par Windows à l'ouverture de session
	}

	exe0, _ := os.Executable()
	logf("lancement : %q (mode %s) depuis %s", args, mode, exe0)

	// Une instance tourne déjà ? Si c'est une version plus ancienne (souvent un
	// vieux Declic.exe lancé au démarrage de Windows), on la ferme et on prend
	// sa place ; sinon on lui passe la main.
	var replaced []string
	if ver, alive := runningVersion(dir, secret); alive && (ver == "" || newerVersion(version, ver) || mode == "restart") {
		plat = newPlatform()
		replaced = plat.StopOtherInstances()
		logf("ancienne instance (%q) remplacée : %q", ver, replaced)
		waitPortFree(dir)
		markStopped(dir) // fermée volontairement : pas un arrêt imprévu
	} else {
		switch mode {
		case "run":
			if forward(dir, secret, "/internal/run/"+url.PathEscape(runID)) {
				logf("raccourci %s transmis à l'instance déjà ouverte", runID)
				return
			}
			logf("aucune instance ouverte : démarrage complet pour lancer %s", runID)
		case "editor":
			if forward(dir, secret, "/internal/open") {
				return
			}
		case "background":
			if forward(dir, secret, "/internal/ping") {
				return
			}
		case "send":
			body, _ := json.Marshal(args[1:])
			if ok, _ := forwardBody(dir, secret, "/internal/send", body); ok {
				return
			}
		case "share":
			body, _ := json.Marshal(args[1:])
			if ok, _ := forwardBody(dir, secret, "/internal/share", body); ok {
				return
			}
		case "import":
			body, _ := json.Marshal(args[1:])
			if ok, _ := forwardBody(dir, secret, "/internal/import", body); ok {
				return
			}
		case "menu":
			body, _ := json.Marshal(args[2:])
			if ok, _ := forwardBody(dir, secret, "/internal/menu/"+url.PathEscape(runID), body); ok {
				return
			}
		}
	}

	if plat == nil {
		plat = newPlatform()
	}
	setLang(peekLang(dir)) // avant les réglages : noms de dossiers par défaut dans la bonne langue
	takeBack := applyPendingTakeBack(dir)
	store, err := OpenStore(dir)
	if err != nil {
		fatal("Impossible de lire les réglages : " + err.Error())
	}
	setLang(store.Config().Lang)
	if takeBack != "" {
		store.Warnings = append(store.Warnings, takeBack)
	} else if w := storeSwitchWarning(dir); w != "" {
		store.Warnings = append(store.Warnings, w)
	}
	if storeBuild {
		if v := otherAutostart(); v != "" {
			store.Warnings = append(store.Warnings, T("La version téléchargée de Declic se lance aussi avec Windows : deux Declic se disputeraient le démarrage. Pour n'en garder qu'une : Paramètres de Windows › Applications › Démarrage, désactiver « Declic » (éditeur MortyFly) et garder « Declic » (éditeur MortyFly)."))
		}
	}
	exe, _ := os.Executable()
	app := &App{store: store, engine: NewEngine(store), secret: secret, exePath: exe}
	app.sorter = NewSorter(app)
	app.engine.sorter = app.sorter
	app.clips = NewClipHistory(app)
	app.outbox = NewOutbox(dir)
	app.engine.outbox = app.outbox
	app.engine.remoteURL = app.remoteURL
	app.engine.bridgeBase = app.bridgeBase
	app.engine.showQR = app.showQR
	app.engine.lanShare = app.openShare
	reminders = NewReminders(dir, app.fireReminder)
	reminders.Start()
	go cleanStaged()
	app.auto = NewAutomations(app)
	app.launcher = NewLauncher(app)
	plugins = NewPlugins(dir, append(append([]pluginImpl{}, builtinPlugins...), loadInstalledPlugins()...))
	buttons.open(dir)
	plugins.fire = func(kind, detail, input string) { app.auto.FirePlugin(kind, detail, input) }
	logf("démarrage %s %s (%s, processus %d), données : %s", appName, version, plat.Name(), os.Getpid(), dir)

	if err := app.startEditorServer(); err != nil {
		fatal(fmt.Sprintf("Le port %d est déjà utilisé : %v", store.Config().EditorPort, err))
	}
	app.bridge = &Bridge{app: app}
	app.bridge.Apply()
	app.startPeers()
	app.applyAbbrevs()
	app.applyBasket()
	app.applyWebExt()
	app.clips.Start()
	app.sorter.Start()
	app.auto.Start()
	app.launcher.Start()
	plugins.StartAll()
	go func() {
		if err := plat.RegisterFileType(); err != nil {
			logf("association des fichiers .declic : %v", err)
		}
	}()
	betaUpdates = func() bool { return store.Config().BetaUpdates }
	go cleanupOldExe(exe)
	// Adresse IP changée (box, autre Wi-Fi) : le nom réseau suit ; si le
	// téléphone utilisait encore l'adresse, on prévient.
	go mdns.watchNetwork(func(old, cur string) {
		if old != "" && cur != "" && app.bridge.usesIP() && store.Config().BridgeOn() {
			plat.Notify("Declic : l'adresse du PC a changé", "Sur le téléphone, ouvrir la télécommande depuis le QR code de l'onglet Téléphone : elle passera au nom du PC, qui ne change pas.")
		}
	})
	if mode == "updated" {
		plat.Notify("Declic est à jour", "Version "+version+" installée. Raccourcis et réglages n'ont pas bougé.")
	}
	if updateRepo != "" && !storeBuild {
		go func() {
			time.Sleep(20 * time.Second)
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			if u, err := checkUpdate(ctx); err == nil && u.Available {
				plat.Notify("Mise à jour de Declic disponible", "Version "+u.Version+" : Réglages › Mises à jour, un clic pour l'installer.")
			}
		}()
	}
	for _, p := range replaced {
		if !strings.EqualFold(p, exe) && !strings.EqualFold(filepath.Base(p), "Declic.old.exe") {
			store.Warnings = append(store.Warnings, "Une ancienne version de Declic tournait encore ("+p+") : elle a été fermée. Supprimer ce fichier évite qu'elle revienne.")
		}
	}
	if store.Config().Autostart {
		// Le démarrage automatique pointe toujours vers ce Declic.exe-ci.
		go func() { _ = plat.SetAutostart(true) }()
	}
	store.OnChange = func() { app.refreshFileMenu(false) }
	app.refreshFileMenu(true) // remet aussi le chemin de ce Declic.exe dans le registre
	markRunning(dir)
	// Navigateur à part du mini-lanceur (0.19.7 à 0.20.1) : plus utilisé.
	go func() { _ = os.RemoveAll(filepath.Join(dir, "lanceur")) }()
	if crashedLastTime(dir) {
		logf("Declic s'était arrêté brutalement : détails dans crash.log")
		store.Warnings = append(store.Warnings, T("Declic s'est arrêté brutalement la dernière fois. Réglages › Diagnostic › « Signaler un problème » aide à le corriger."))
	}
	if len(store.Warnings) > 0 {
		go func() {
			time.Sleep(3 * time.Second)
			for _, w := range store.Warnings {
				plat.Notify(appName, w)
			}
		}()
	}
	if store.Config().SendTo {
		go func() { // suit Declic.exe s'il a été déplacé
			if err := plat.SetSendTo(true); err != nil {
				logf("envoyer vers : %v", err)
			} else {
				logf("envoyer vers : entrée présente (%v)", plat.SendToOK())
			}
		}()
	} else {
		logf("envoyer vers : désactivé dans les réglages")
	}

	go func() { // applis épinglées : touches à états, icônes plus nettes
		app.repointDesktopIcons()
		app.upgradePinnedApps()
		time.Sleep(20 * time.Second)
		app.upgradePinnedIcons()
	}()
	switch mode {
	case "run":
		go func() {
			time.Sleep(300 * time.Millisecond) // laisse la zone de notification s'installer
			if sc, ok := store.Find(runID); ok {
				app.engine.Run(sc, "", "icône")
			} else {
				plat.Notify(appName, "Raccourci introuvable : "+runID)
			}
		}()
	case "send":
		go func() {
			time.Sleep(500 * time.Millisecond)
			app.sendPaths(args[1:])
		}()
	case "share":
		go func() {
			time.Sleep(800 * time.Millisecond) // le temps que le pont démarre
			if _, err := app.openShare(strings.Join(args[1:], "\n")); err != nil {
				plat.Notify(appName, err.Error())
			}
		}()
	case "import":
		go func() {
			time.Sleep(500 * time.Millisecond)
			app.queueImport(args[1])
		}()
	case "menu":
		app.queueMenuRun(runID, args[2:])
	case "editor", "updated":
		go plat.OpenEditorWindow(app.editorURL())
	}
	startIdleTrim()
	runApp(app)
	logf("arrêt : fin de la boucle de Windows")
	markStopped(dir)
}

// Témoin de fonctionnement : présent tant que Declic tourne. S'il est encore
// là au démarrage suivant, Declic s'est arrêté sans passer par une sortie
// prévue (fermeture forcée, arrêt de Windows, panne hors de Go…).
func markRunning(dir string) (stoppedBadly bool) {
	p := filepath.Join(dir, "running.flag")
	if b, err := os.ReadFile(p); err == nil {
		logf("Declic s'était arrêté sans prévenir (démarré le %s, aucune sortie prévue notée)", strings.TrimSpace(string(b)))
		stoppedBadly = true
	}
	_ = os.WriteFile(p, []byte(time.Now().Format("2006-01-02 15:04:05")+fmt.Sprintf(" pid %d", os.Getpid())), 0o600)
	return stoppedBadly
}

func markStopped(dir string) { _ = os.Remove(filepath.Join(dir, "running.flag")) }

func fatal(msg string) {
	logf("erreur fatale : %s", msg)
	markStopped(dataDir()) // sortie notée : pas « arrêté sans prévenir » au prochain lancement
	showFatal(msg)
	log.Fatal(msg)
}

// runningVersion interroge l'instance déjà lancée. alive=false : personne
// n'écoute. ver="" : une instance répond mais trop ancienne pour le dire.
func runningVersion(dir, secret string) (ver string, alive bool) {
	req, _ := http.NewRequest("GET", fmt.Sprintf("http://127.0.0.1:%d/internal/version", editorPort(dir)), nil)
	req.Header.Set("X-Declic-Secret", secret)
	resp, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
	if err != nil {
		return "", false
	}
	defer resp.Body.Close()
	var v struct{ Version string }
	if resp.StatusCode == http.StatusOK {
		_ = json.NewDecoder(resp.Body).Decode(&v)
	}
	return v.Version, true
}

func editorPort(dir string) int {
	if b, err := os.ReadFile(filepath.Join(dir, "config.json")); err == nil {
		var c Config
		if json.Unmarshal(b, &c) == nil && c.EditorPort != 0 {
			return c.EditorPort
		}
	}
	return 8786
}

// waitPortFree attend que l'ancienne instance ait libéré le port de l'éditeur.
func waitPortFree(dir string) {
	addr := fmt.Sprintf("127.0.0.1:%d", editorPort(dir))
	for i := 0; i < 40; i++ {
		if ln, err := net.Listen("tcp", addr); err == nil {
			ln.Close()
			return
		}
		time.Sleep(150 * time.Millisecond)
	}
}
