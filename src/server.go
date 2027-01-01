package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

//go:embed web
var webFS embed.FS

// pendingNav : onglet à afficher dans la fenêtre déjà ouverte (lu par la page).
var pendingNav atomic.Value

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// writeJSONBody écrit du JSON sans changer le type de contenu déjà choisi.
func writeJSONBody(w http.ResponseWriter, v any) {
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func readJSON(r *http.Request, v any) error {
	return json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(v)
}

func eq(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

func staticHandler() http.Handler {
	_ = mime.AddExtensionType(".woff2", "font/woff2") // polices intégrées (web/fonts)
	sub, _ := fs.Sub(webFS, "web")
	// Développement : DECLIC_WEBDIR=<dossier web> sert l'interface depuis le
	// disque (modifications visibles sans recompiler). Jamais défini chez
	// les utilisateurs.
	if dir := os.Getenv("DECLIC_WEBDIR"); dir != "" {
		sub = os.DirFS(dir)
	}
	return http.StripPrefix("/static/", http.FileServer(http.FS(sub)))
}

func readWeb(name string) string {
	if dir := os.Getenv("DECLIC_WEBDIR"); dir != "" { // développement uniquement
		if b, err := os.ReadFile(filepath.Join(dir, name)); err == nil {
			return string(b)
		}
	}
	b, _ := webFS.ReadFile("web/" + name)
	return string(b)
}

// webBuild : empreinte de la version et des fichiers de l'interface. Deux exe de
// même numéro mais d'interface différente n'ont pas la même : le téléphone
// resté ouvert sait alors qu'il doit recharger sa page.
func webBuild() string {
	if dir := os.Getenv("DECLIC_WEBDIR"); dir != "" { // développement uniquement : relue à chaque fois
		return hashWeb(os.DirFS(dir))
	}
	return embeddedBuild()
}

var embeddedBuild = sync.OnceValue(func() string {
	sub, _ := fs.Sub(webFS, "web")
	return hashWeb(sub)
})

func hashWeb(files fs.FS) string {
	sum := sha256.New()
	_, _ = io.WriteString(sum, version)
	_ = fs.WalkDir(files, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		f, err := files.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		// Nom et contenu séparés : renommer un fichier change aussi l'empreinte.
		_, _ = io.WriteString(sum, "\x00"+p+"\x00")
		_, err = io.Copy(sum, f)
		return err
	})
	return hex.EncodeToString(sum.Sum(nil))[:12]
}

// lanAddresses renvoie les adresses IPv4 du PC sur le réseau local.
// vpnName : une carte réseau de VPN (son adresse n'est pas celle que le
// téléphone peut joindre sur le Wi-Fi de la maison).
func vpnName(name string) bool {
	for _, k := range []string{"wireguard", "nordlynx", "openvpn", "tap-windows", "wintun", "proton", "mullvad", "surfshark", "expressvpn", "cyberghost", "windscribe", "pia", "vpn", "zerotier", "hamachi", "tun"} {
		if strings.Contains(name, k) {
			return true
		}
	}
	return false
}

func lanAddresses() []string {
	type cand struct {
		ip   string
		rank int
	}
	var out []cand
	ifaces, _ := net.Interfaces()
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		name := strings.ToLower(ifc.Name)
		if strings.Contains(name, "vethernet") || strings.Contains(name, "virtualbox") || strings.Contains(name, "vmware") || strings.HasPrefix(name, "docker") || strings.HasPrefix(name, "veth") {
			continue
		}
		vpn := vpnName(name) && !strings.Contains(name, "tailscale")
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok || ipn.IP.To4() == nil || ipn.IP.IsLinkLocalUnicast() {
				continue
			}
			ip := ipn.IP.String()
			r := 4
			switch {
			case strings.HasPrefix(ip, "192.168."):
				r = 0
			case strings.HasPrefix(ip, "10."):
				r = 1
			case strings.HasPrefix(ip, "172."):
				r = 2
			case strings.HasPrefix(ip, "100."): // Tailscale
				r = 3
			}
			// Un VPN (nom connu, ou adresse seule sur son réseau, /32) passe en
			// dernier : on la garde, mais le QR code montre celle de la maison.
			if ones, _ := ipn.Mask.Size(); vpn || ones == 32 {
				r += 10
			}
			out = append(out, cand{ip, r})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].rank < out[j].rank })
	ips := make([]string, len(out))
	for i, c := range out {
		ips[i] = c.ip
	}
	return ips
}

// ---------------------------------------------------------------------------
// Serveur de l'éditeur (127.0.0.1 uniquement)

func (a *App) startEditorServer() error {
	port := a.store.Config().EditorPort
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.Handle("GET /static/", staticHandler())
	mux.HandleFunc("GET /img/{id}", hImage) // images des touches (nom tiré du contenu, rien de secret)
	mux.HandleFunc("GET /{$}", a.pageWithSecret("editor.html"))
	mux.HandleFunc("GET /palette", a.pageWithSecret("palette.html"))
	mux.HandleFunc("GET /qr", a.pageWithSecret("qr.html"))
	mux.HandleFunc("GET /pair", a.pageWithSecret("pair.html"))
	mux.HandleFunc("GET /drop", a.pageWithSecret("dropask.html"))
	mux.HandleFunc("GET /share", a.pageWithSecret("share.html"))
	mux.HandleFunc("GET /basket", a.pageWithSecret("basket.html"))

	api := http.NewServeMux()
	a.pluginRoutes(api)
	a.webExtRoutes(api)
	registerPushAPI(api, a)
	a.themeRoutes(mux, api)
	a.storeSyncRoutes(api)
	a.copyRoutes(api)
	a.runRoutes(api)
	widgetRoutes(api)
	api.HandleFunc("POST /api/images", hImageUpload)
	api.HandleFunc("GET /api/buttons", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, Faces(a.store.List(), nil))
	})
	api.HandleFunc("GET /api/button-sources", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, buttonSources())
	})
	api.HandleFunc("GET /api/state", a.hState)
	api.HandleFunc("POST /api/sendto/repair", func(w http.ResponseWriter, r *http.Request) {
		_ = a.store.UpdateConfig(func(c *Config) { c.SendTo, c.SendToChosen = true, true })
		if err := plat.SetSendTo(true); err != nil {
			logf("envoyer vers : %v", err)
			writeErr(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	api.HandleFunc("GET /api/outbox", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, a.outbox.List())
	})
	api.HandleFunc("GET /api/outbox/{id}", func(w http.ResponseWriter, r *http.Request) {
		a.outbox.Serve(w, r, r.PathValue("id"))
	})
	api.HandleFunc("DELETE /api/outbox", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]int{"deleted": a.outbox.Clear()})
	})
	api.HandleFunc("DELETE /api/outbox/{id}", func(w http.ResponseWriter, r *http.Request) {
		a.outbox.Delete(r.PathValue("id"))
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	api.HandleFunc("POST /api/outbox", func(w http.ResponseWriter, r *http.Request) {
		ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		var items []OutItem
		if ct == "multipart/form-data" {
			mr, err := r.MultipartReader()
			if err != nil {
				writeErr(w, 400, err.Error())
				return
			}
			for {
				part, err := mr.NextPart()
				if err == io.EOF {
					break
				}
				if err != nil {
					writeErr(w, 400, err.Error())
					return
				}
				if part.FileName() == "" {
					continue
				}
				it, err := a.outbox.AddReader(part.FileName(), part)
				if err != nil {
					writeErr(w, 400, err.Error())
					return
				}
				items = append(items, it)
			}
			notify := r.URL.Query().Get("notify") != "0"
			go a.notifyPhone(items, notify)
			writeJSON(w, 200, items)
			return
		}
		var body struct{ What, Text string }
		_ = readJSON(r, &body)
		res, err := a.engine.sendToPhone(body.What, body.Text, true)
		if err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		writeJSON(w, 200, map[string]string{"result": res})
	})
	api.HandleFunc("POST /internal/share", func(w http.ResponseWriter, r *http.Request) {
		var paths []string
		_ = readJSON(r, &paths)
		go func() {
			if _, err := a.openShare(strings.Join(paths, "\n")); err != nil {
				plat.Notify(appName, err.Error())
			}
		}()
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	api.HandleFunc("POST /internal/send", func(w http.ResponseWriter, r *http.Request) {
		var paths []string
		_ = readJSON(r, &paths)
		go a.sendPaths(paths)
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	api.HandleFunc("GET /api/nav", func(w http.ResponseWriter, r *http.Request) {
		tab, _ := pendingNav.Swap("").(string)
		writeJSON(w, 200, map[string]string{"tab": tab})
	})
	api.HandleFunc("POST /api/open-url", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ URL string }
		_ = readJSON(r, &body)
		if !strings.HasPrefix(body.URL, "https://") && !strings.HasPrefix(body.URL, "http://") && body.URL != "ms-settings:startupapps" {
			writeErr(w, 400, "adresse invalide")
			return
		}
		if err := plat.Open(body.URL, ""); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	api.HandleFunc("GET /api/history", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"runs": a.engine.History(), "bridge": a.bridge.Events()})
	})
	api.HandleFunc("POST /api/shortcuts", a.hCreate)
	api.HandleFunc("PUT /api/shortcuts/{id}", a.hSave)
	api.HandleFunc("DELETE /api/shortcuts/{id}", a.hDelete)
	api.HandleFunc("POST /api/shortcuts/{id}/duplicate", a.hDuplicate)
	api.HandleFunc("POST /api/shortcuts/{id}/run", a.hRun)
	api.HandleFunc("POST /api/shortcuts/{id}/start", a.hStart)
	api.HandleFunc("POST /api/shortcuts/{id}/export", a.hExport)
	api.HandleFunc("POST /api/pages/{id}/export", func(w http.ResponseWriter, r *http.Request) {
		p, err := a.exportPage(r.PathValue("id"))
		if err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		writeJSON(w, 200, map[string]string{"path": p})
	})
	api.HandleFunc("POST /api/export", a.hExport)
	api.HandleFunc("POST /api/import/preview", a.hImportPreview)
	api.HandleFunc("POST /api/import", a.hImport)
	api.HandleFunc("GET /api/import/pending", a.hImportPending)
	api.HandleFunc("DELETE /api/import/pending", a.hImportPending)
	api.HandleFunc("POST /api/report", a.hReport)
	api.HandleFunc("GET /api/update", a.hUpdate)
	api.HandleFunc("POST /api/update/install", a.hUpdateInstall)
	api.HandleFunc("POST /internal/import", func(w http.ResponseWriter, r *http.Request) {
		var paths []string
		_ = readJSON(r, &paths)
		if len(paths) > 0 {
			go a.queueImport(paths[0])
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	api.HandleFunc("POST /api/shortcuts/{id}/install", a.hInstall)
	api.HandleFunc("POST /api/shortcuts/{id}/uninstall", a.hUninstall)
	api.HandleFunc("POST /api/shortcuts/{id}/test-icon", a.hTestIcon)
	api.HandleFunc("GET /api/templates", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"categories": templateCategories, "templates": templates})
	})
	api.HandleFunc("POST /api/onboarding", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Autostart, ClipHistory bool
			SendTo                 *bool // absent : l'entrée « Envoyer vers » ne change pas
			Templates              []string
		}
		if err := readJSON(r, &body); err != nil {
			writeErr(w, 400, "données invalides")
			return
		}
		old := a.store.Config()
		err := a.store.UpdateConfig(func(c *Config) {
			c.Autostart, c.ClipHistory = body.Autostart, body.ClipHistory
			if body.SendTo != nil {
				c.SendTo, c.SendToChosen = *body.SendTo, true
			}
		})
		if err == nil {
			err = a.store.SetOnboarded()
		}
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		c := a.store.Config()
		if old.Autostart != c.Autostart {
			if err := plat.SetAutostart(c.Autostart); err != nil {
				logf("démarrage automatique : %v", err)
			}
		}
		if old.PaletteHotkey() != c.PaletteHotkey() {
			plat.HotkeysChanged()
		}
		if old.SendTo != c.SendTo {
			go func() {
				if err := plat.SetSendTo(c.SendTo); err != nil {
					logf("envoyer vers : %v", err)
				}
			}()
		}
		have := map[string]bool{}
		for _, sc := range a.store.List() {
			have[sc.Template] = true
		}
		added := 0
		for _, k := range body.Templates {
			t, ok := findTemplate(k)
			if !ok || have[k] {
				continue
			}
			sc := templateShortcut(t)
			sc.Order = len(a.store.List())
			if a.store.Put(sc) == nil {
				added++
			}
		}
		plat.HotkeysChanged()
		writeJSON(w, 200, map[string]int{"added": added})
	})
	api.HandleFunc("POST /api/templates/{key}", func(w http.ResponseWriter, r *http.Request) {
		for _, t := range templates {
			if t.Key == r.PathValue("key") {
				sc := templateShortcut(t)
				sc.Order = len(a.store.List())
				if err := a.store.Put(sc); err != nil {
					writeErr(w, 500, err.Error())
					return
				}
				got, _ := a.store.Get(sc.ID)
				writeJSON(w, 200, got)
				return
			}
		}
		writeErr(w, 404, "modèle introuvable")
	})
	// Détection d'un appareil : on photographie la liste, l'utilisateur branche
	// ou connecte son appareil, et l'éditeur voit ce qui est apparu.
	var devMu sync.Mutex
	var devBase map[string]int
	api.HandleFunc("POST /api/devices/watch", func(w http.ResponseWriter, r *http.Request) {
		base := deviceCounts(plat.Devices())
		devMu.Lock()
		devBase = base
		devMu.Unlock()
		writeJSON(w, 200, map[string]int{"count": len(base)})
	})
	api.HandleFunc("GET /api/devices/watch", func(w http.ResponseWriter, r *http.Request) {
		devMu.Lock()
		base := devBase
		devMu.Unlock()
		out := []string{}
		if base != nil {
			for d, n := range deviceCounts(plat.Devices()) {
				if n > base[d] {
					out = append(out, strings.TrimPrefix(d, "Bluetooth : "))
				}
			}
		}
		sort.Strings(out)
		writeJSON(w, 200, out)
	})
	api.HandleFunc("GET /api/devices", func(w http.ResponseWriter, r *http.Request) {
		out := []string{}
		for _, d := range plat.Devices() {
			if strings.HasPrefix(d, "Bluetooth : ") {
				out = append(out, strings.TrimPrefix(d, "Bluetooth : "))
			}
		}
		writeJSON(w, 200, map[string]any{"bluetooth": out, "wifi": plat.WifiSSID()})
	})
	a.qrRoutes(api)
	a.pairEditorRoutes(api)
	a.lanShareRoutes(api)
	a.reminderRoutes(api)
	a.automationRoutes(api)
	a.trashRoutes(api)
	a.selectionRoutes(api)
	if a.launcher != nil {
		a.launcher.routes(api)
	}
	// L'assistant attend que l'iPhone ouvre la télécommande.
	api.HandleFunc("GET /api/bridge/seen", func(w http.ResponseWriter, r *http.Request) {
		since, _ := strconv.ParseInt(r.URL.Query().Get("since"), 10, 64)
		for _, e := range a.bridge.Events() {
			if e.At >= since {
				writeJSON(w, 200, map[string]any{"seen": true, "from": e.From})
				return
			}
		}
		writeJSON(w, 200, map[string]any{"seen": false})
	})
	api.HandleFunc("POST /api/reset", a.hReset)
	api.HandleFunc("POST /api/uninstall-pc", a.hUninstallPC)
	api.HandleFunc("GET /api/processes", func(w http.ResponseWriter, r *http.Request) {
		m, err := plat.ProcessNames()
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		list := []string{}
		for p := range m {
			list = append(list, p)
		}
		sort.Strings(list)
		writeJSON(w, 200, list)
	})
	api.HandleFunc("GET /api/clip", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, a.clips.List())
	})
	api.HandleFunc("POST /api/clip/{id}/copy", func(w http.ResponseWriter, r *http.Request) {
		e, ok := a.clips.Get(r.PathValue("id"))
		if !ok {
			writeErr(w, 404, "élément introuvable")
			return
		}
		if err := plat.ClipboardSet(e.Text); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	api.HandleFunc("POST /api/clip/{id}/pin", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Pinned bool }
		_ = readJSON(r, &body)
		a.clips.SetPinned(r.PathValue("id"), body.Pinned)
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	api.HandleFunc("DELETE /api/clip/{id}", func(w http.ResponseWriter, r *http.Request) {
		a.clips.Delete(r.PathValue("id"))
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	api.HandleFunc("POST /api/clip/clear", func(w http.ResponseWriter, r *http.Request) {
		a.clips.Clear()
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	api.HandleFunc("GET /api/sort", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"journal": a.sorter.Journal(r.URL.Query().Get("folder"), 200), "templates": sortTemplates()})
	})
	// Aperçu : ce que « Ranger maintenant » ferait (dossier envoyé tel qu'il
	// est dans l'éditeur, même pas encore enregistré).
	api.HandleFunc("POST /api/sort/preview", func(w http.ResponseWriter, r *http.Request) {
		var f SortFolder
		if err := readJSON(r, &f); err != nil {
			writeErr(w, 400, "dossier invalide")
			return
		}
		list, _ := cleanSortFolders([]SortFolder{f})
		if len(list) == 0 {
			writeErr(w, 400, "dossier invalide")
			return
		}
		list[0].ID = f.ID
		plan, err := a.sorter.Plan(list[0], true)
		if err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		if plan == nil {
			plan = []SortMove{}
		}
		writeJSON(w, 200, map[string]any{"moves": plan})
	})
	api.HandleFunc("POST /api/sort/run", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Folder string }
		_ = readJSON(r, &body)
		var n int
		var err error
		if body.Folder == "" {
			n, err = a.sorter.RunAll(true)
		} else {
			n, err = a.sorter.Run(body.Folder, true)
		}
		if err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		writeJSON(w, 200, map[string]int{"moved": n})
	})
	api.HandleFunc("POST /api/sort/undo", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Folder string }
		_ = readJSON(r, &body)
		n, err := a.sorter.Undo(body.Folder)
		if err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		writeJSON(w, 200, map[string]int{"restored": n})
	})
	api.HandleFunc("POST /api/order", func(w http.ResponseWriter, r *http.Request) {
		var ids []string
		if err := readJSON(r, &ids); err != nil {
			writeErr(w, 400, "liste invalide")
			return
		}
		if err := a.store.Reorder(ids); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	api.HandleFunc("PUT /api/config", a.hConfig)
	api.HandleFunc("POST /api/token", func(w http.ResponseWriter, r *http.Request) {
		tok := randomHex(12)
		if err := a.store.UpdateConfig(func(c *Config) { c.Token = tok }); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, map[string]string{"token": tok})
	})
	api.HandleFunc("POST /api/ntfy-test", func(w http.ResponseWriter, r *http.Request) {
		cfg := a.store.Config()
		if err := ntfyPublish(cfg, NtfyMsg{Title: appName, Message: "Ça marche ! Le PC peut envoyer des notifications et des fichiers au téléphone.", Tags: []string{"white_check_mark"}}); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		server, topic, _ := ntfyBase(cfg)
		writeJSON(w, 200, map[string]string{"server": server, "topic": topic})
	})
	api.HandleFunc("POST /api/open-folder", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Which string }
		_ = readJSON(r, &body)
		p := a.store.dir
		if body.Which == "receive" {
			p = a.store.Config().ReceiveDir
			_ = os.MkdirAll(p, 0o755)
		}
		plat.OpenFolder(p)
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	api.HandleFunc("POST /internal/run/{id}", func(w http.ResponseWriter, r *http.Request) {
		sc, ok := a.store.Find(r.PathValue("id"))
		if !ok {
			plat.Notify(appName, "Raccourci introuvable : "+r.PathValue("id"))
			writeJSON(w, 200, map[string]bool{"ok": false})
			return
		}
		go a.engine.Run(sc, "", "icône")
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	api.HandleFunc("POST /internal/open", func(w http.ResponseWriter, r *http.Request) {
		go plat.OpenEditorWindow(a.editorURL())
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	api.HandleFunc("POST /internal/menu/{id}", func(w http.ResponseWriter, r *http.Request) {
		var paths []string
		_ = readJSON(r, &paths)
		a.queueMenuRun(r.PathValue("id"), paths)
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	api.HandleFunc("POST /api/classic-menu", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ On bool }
		_ = readJSON(r, &body)
		if storeBuild {
			writeErr(w, 400, T("réglage indisponible dans la version Microsoft Store"))
			return
		}
		if err := plat.SetClassicMenu(body.On); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true, "on": plat.ClassicMenu()})
	})
	api.HandleFunc("GET /internal/version", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]string{"version": version, "exe": a.exePath})
	})
	api.HandleFunc("POST /internal/ping", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]bool{"ok": true})
	})

	guarded := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := r.Header.Get("X-Declic-Secret")
		if got == "" && r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/outbox/") {
			got = r.URL.Query().Get("s") // miniatures <img> de l'éditeur
		}
		if !eq(got, a.secret) {
			writeErr(w, 403, "accès refusé")
			return
		}
		api.ServeHTTP(w, r)
	})
	mux.Handle("/api/", guarded)
	mux.Handle("/internal/", guarded)
	mux.Handle("/ext/", extHandler())

	allowedHosts := map[string]bool{
		fmt.Sprintf("127.0.0.1:%d", port): true,
		fmt.Sprintf("localhost:%d", port): true,
	}
	srv := &http.Server{
		ReadHeaderTimeout: 10 * time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Protection contre le « DNS rebinding » : seul l'hôte local est accepté.
			if !allowedHosts[strings.ToLower(r.Host)] {
				http.Error(w, "hôte refusé", http.StatusForbidden)
				return
			}
			defer recoverHTTP(w, r)
			noFraming(w)
			if !pollingRequest(r) {
				noteActivity()
			}
			mux.ServeHTTP(w, r)
		}),
	}
	go func() { _ = srv.Serve(ln) }()
	return nil
}

func (a *App) hState(w http.ResponseWriter, r *http.Request) {
	cfg := a.store.Config()
	writeJSON(w, 200, map[string]any{
		"version":      version,
		"platform":     plat.Name(),
		"config":       cfg,
		"shortcuts":    a.store.List(),
		"catalog":      localCatalog(),
		"plugins":      plugins.Views(),
		"sendToOK":     plat.SendToOK(),
		"glyphs":       glyphs,
		"lan":          lanAddresses(),
		"wol":          wolInfo(),
		"hotkeyErrors": plat.HotkeyErrors(),
		"bridge":       a.bridge.Status(),
		"dataDir":      a.store.dir,
		"exePath":      a.exePath,
		"exeWarning":   exeWarning(a.exePath),
		"triggerTypes": triggerLabels,
		"remoteURL":    a.remoteURL(),
		"localName":    localName(),
		"lang":         currentLang(),
		"pcName":       a.pcName(),
		"connectURL":   a.connectURL(),
		"updateRepo":   updateRepo,
		"supportUrl":   shownSupportURL(),
		"paletteKey":   a.store.Config().PaletteHotkey(),
		"selectionKey": a.store.Config().SelectionHotkey(),
		"classicMenu":  plat.ClassicMenu(),
		"store":        storeBuild,
	})
}

// exeWarning signale un Declic.exe lancé depuis un emplacement provisoire :
// les icônes créées pointeraient vers un fichier qui va disparaître.
func exeWarning(exe string) string {
	low := strings.ToLower(exe)
	tmp := strings.ToLower(os.TempDir())
	switch {
	case tmp != "" && strings.HasPrefix(low, tmp):
		return "Declic tourne depuis un dossier temporaire (sans doute directement depuis le .zip). Extraire Declic.exe dans un vrai dossier, le relancer, puis recréer les icônes."
	case strings.Contains(low, `\downloads\`) || strings.Contains(low, `\téléchargements\`):
		return "Declic tourne depuis le dossier Téléchargements. Si le rangement automatique est actif ou si le fichier est déplacé, les icônes ne marcheront plus : mieux vaut ranger Declic.exe dans un dossier fixe (ex. Documents\\Declic) et recréer les icônes."
	}
	return ""
}

func (a *App) hTestIcon(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	sc, ok := a.store.Get(id)
	if !ok {
		writeErr(w, 404, "raccourci introuvable")
		return
	}
	var lnk string
	for _, f := range sc.Installed {
		if _, err := os.Stat(f); err == nil {
			lnk = f
			break
		}
	}
	if lnk == "" {
		writeErr(w, 400, "aucune icône trouvée : la créer d'abord")
		return
	}
	t0 := time.Now().UnixMilli()
	if err := plat.Open(lnk, ""); err != nil {
		writeJSON(w, 200, map[string]any{"ok": false, "message": "Windows n'a pas pu ouvrir l'icône : " + err.Error()})
		return
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(300 * time.Millisecond)
		for _, rep := range a.engine.History() {
			if rep.ShortcutID == id && rep.Source == "icône" && rep.StartedAt >= t0 {
				msg := "L'icône fonctionne : le raccourci a été lancé."
				if !rep.OK {
					msg = "L'icône fonctionne, mais le raccourci a échoué : " + rep.Error
				}
				writeJSON(w, 200, map[string]any{"ok": rep.OK, "launched": true, "message": msg, "report": rep})
				return
			}
		}
	}
	writeJSON(w, 200, map[string]any{"ok": false, "launched": false,
		"message": "L'icône n'a pas lancé le raccourci. Le journal peut aider : Réglages › Diagnostic › Signaler un problème."})
}

func (a *App) hCreate(w http.ResponseWriter, r *http.Request) {
	var sc Shortcut
	_ = readJSON(r, &sc)
	sc.ID = newID()
	sc.Installed = nil
	sc.Order = len(a.store.List())
	if strings.TrimSpace(sc.Name) == "" {
		sc.Name = "Nouveau raccourci"
	}
	if err := a.store.Put(&sc); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	got, _ := a.store.Get(sc.ID)
	writeJSON(w, 200, got)
}

func (a *App) hSave(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	old, ok := a.store.Get(id)
	if !ok {
		writeErr(w, 404, "raccourci introuvable")
		return
	}
	var sc Shortcut
	if err := readJSON(r, &sc); err != nil {
		writeErr(w, 400, "données invalides")
		return
	}
	sc.ID = id
	sc.Installed = old.Installed
	sc.Order = old.Order
	sc.Groups = cleanGroups(sc.Groups)
	if sc.Hotkey != "" && strings.EqualFold(sc.Hotkey, a.store.Config().SelectionHotkey()) {
		writeErr(w, 400, "ce raccourci clavier ouvre déjà le menu du texte sélectionné (modifiable dans Réglages)")
		return
	}
	if sc.Hotkey != "" && strings.EqualFold(sc.Hotkey, a.store.Config().PaletteHotkey()) {
		writeErr(w, 400, "raccourci clavier déjà utilisé par la recherche")
		return
	}
	if sc.Hotkey != "" {
		if _, _, err := parseHotkey(sc.Hotkey); err != nil {
			writeErr(w, 400, "raccourci clavier : "+err.Error())
			return
		}
		for _, other := range a.store.List() {
			if other.ID != id && strings.EqualFold(other.Hotkey, sc.Hotkey) {
				writeErr(w, 400, fmt.Sprintf("raccourci clavier déjà utilisé par « %s »", other.Name))
				return
			}
		}
	}
	if err := a.store.Put(&sc); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if old.Hotkey != sc.Hotkey {
		plat.HotkeysChanged()
	}
	// Icônes déjà installées : on les met à jour si l'apparence change.
	if len(old.Installed) > 0 && (old.Name != sc.Name || old.Glyph != sc.Glyph || old.Color != sc.Color) {
		go a.reinstall(id)
	}
	got, _ := a.store.Get(id)
	writeJSON(w, 200, got)
}

func (a *App) reinstall(id string) {
	sc, ok := a.store.Get(id)
	if !ok {
		return
	}
	desk, start := false, false
	for _, f := range sc.Installed {
		if strings.Contains(strings.ToLower(f), `\start menu\`) {
			start = true
		} else {
			desk = true
		}
	}
	plat.RemoveIcon(sc)
	files, err := plat.InstallIcon(sc, desk, start)
	if err != nil {
		logf("mise à jour de l'icône « %s » : %v", sc.Name, err)
	}
	_ = a.store.SetInstalled(id, files)
}

func (a *App) hDelete(w http.ResponseWriter, r *http.Request) {
	sc, err := a.store.Delete(r.PathValue("id"))
	if err != nil {
		writeErr(w, 404, err.Error())
		return
	}
	plat.RemoveIcon(sc)
	if sc.Hotkey != "" {
		plat.HotkeysChanged()
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) hDuplicate(w http.ResponseWriter, r *http.Request) {
	sc, ok := a.store.Get(r.PathValue("id"))
	if !ok {
		writeErr(w, 404, "raccourci introuvable")
		return
	}
	sc.ID = newID()
	sc.Name += " (copie)"
	sc.Hotkey = ""
	sc.Installed = nil
	sc.Order = len(a.store.List())
	if err := a.store.Put(sc); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	got, _ := a.store.Get(sc.ID)
	writeJSON(w, 200, got)
}

func (a *App) hRun(w http.ResponseWriter, r *http.Request) {
	sc, ok := a.store.Get(r.PathValue("id"))
	if !ok {
		writeErr(w, 404, "raccourci introuvable")
		return
	}
	var body struct{ Input, Source string }
	_ = readJSON(r, &body)
	src := "éditeur"
	if body.Source == "lanceur" {
		src = "lanceur"
	}
	writeJSON(w, 200, a.engine.Run(sc, body.Input, src))
}

func (a *App) hInstall(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	sc, ok := a.store.Get(id)
	if !ok {
		writeErr(w, 404, "raccourci introuvable")
		return
	}
	var body struct{ Desktop, StartMenu bool }
	_ = readJSON(r, &body)
	if !body.Desktop && !body.StartMenu {
		writeErr(w, 400, "choisir au moins un emplacement")
		return
	}
	plat.RemoveIcon(sc)
	files, err := plat.InstallIcon(sc, body.Desktop, body.StartMenu)
	_ = a.store.SetInstalled(id, files)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "files": files})
}

func (a *App) hUninstall(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	sc, ok := a.store.Get(id)
	if !ok {
		writeErr(w, 404, "raccourci introuvable")
		return
	}
	plat.RemoveIcon(sc)
	_ = a.store.SetInstalled(id, nil)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) hConfig(w http.ResponseWriter, r *http.Request) {
	old, rev := a.store.ConfigRev()
	// Seuls les champs envoyés changent : une page ouverte depuis longtemps
	// n'écrase plus un réglage modifié ailleurs.
	body, _ := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	var keys map[string]json.RawMessage
	c := old
	c.SortRules, c.IOSLinks, c.LauncherPages, c.Abbrevs, c.Devices = nil, nil, nil, nil, nil
	c.LauncherFolders, c.LauncherDrives, c.LauncherExclude = nil, nil, nil // jamais décodés dans les tableaux partagés avec old
	c.LibraryFilters, c.ModulesOff, c.SortFolders, c.WebKeywords = nil, nil, nil, nil
	if json.Unmarshal(body, &keys) != nil || json.Unmarshal(body, &c) != nil {
		writeErr(w, 400, "réglages invalides")
		return
	}
	if _, ok := keys["sortRules"]; !ok {
		c.SortRules = old.SortRules
	}
	if _, ok := keys["iosLinks"]; !ok {
		c.IOSLinks = old.IOSLinks
	}
	if _, ok := keys["libraryFilters"]; !ok {
		c.LibraryFilters = old.LibraryFilters
	}
	if _, ok := keys["sortFolders"]; ok {
		c.SortFolders, _ = cleanSortFolders(c.SortFolders)
	} else {
		c.SortFolders = old.SortFolders
	}
	if _, ok := keys["modulesOff"]; ok {
		c.ModulesOff = cleanModules(c.ModulesOff)
	} else {
		c.ModulesOff = old.ModulesOff
	}
	if len(c.LibraryFilters) > 50 {
		c.LibraryFilters = c.LibraryFilters[:50]
	}
	// Listes de dossiers du mini-lanceur : nettoyées, ou gardées si absentes.
	for _, f := range []struct {
		key      string
		cur, old *[]string
	}{{"launcherFolders", &c.LauncherFolders, &old.LauncherFolders}, {"launcherDrives", &c.LauncherDrives, &old.LauncherDrives}, {"launcherExclude", &c.LauncherExclude, &old.LauncherExclude}} {
		if _, ok := keys[f.key]; !ok {
			*f.cur = *f.old
			continue
		}
		var dirs []string
		for _, d := range *f.cur {
			if d = strings.TrimSpace(d); d != "" && len(dirs) < 40 {
				dirs = append(dirs, d)
			}
		}
		*f.cur = dirs
	}
	if _, ok := keys["abbrevs"]; ok {
		c.Abbrevs = cleanAbbrevs(c.Abbrevs)
	} else {
		c.Abbrevs = old.Abbrevs
	}
	if _, ok := keys["webKeywords"]; ok {
		c.WebKeywords = cleanWebKeywords(c.WebKeywords)
	} else {
		c.WebKeywords = old.WebKeywords
	}
	if _, ok := keys["launcherPages"]; ok {
		c.LauncherPages = cleanPages(c.LauncherPages, func(id string) bool { _, ok := a.store.Get(id); return ok })
		if len(c.LauncherPages) == 0 {
			c.LauncherPages = []LauncherPage{{ID: "favoris", Name: T("Favoris"), Items: []string{}}}
		}
	} else {
		c.LauncherPages = old.LauncherPages
	}
	if c.Theme != "" {
		if _, ok := themes.Get(c.Theme); !ok {
			c.Theme = ""
		}
	}
	if c.LauncherTheme != "" && c.LauncherTheme != "default" {
		if _, ok := themes.Get(c.LauncherTheme); !ok {
			c.LauncherTheme = ""
		}
	}
	if c.LauncherLook != "lcd" {
		c.LauncherLook = ""
	}
	if c.MascotRoam != "off" && c.MascotRoam != "often" && c.MascotRoam != "always" {
		c.MascotRoam = ""
	}
	if c.MascotLauncher != "off" && c.MascotLauncher != "lively" {
		c.MascotLauncher = ""
	}
	if !slices.Contains(screenColors, c.LauncherScreen) {
		c.LauncherScreen = ""
	}
	if c.Theme != old.Theme || c.LauncherTheme != old.LauncherTheme || c.LauncherKeepAwake != old.LauncherKeepAwake ||
		c.LauncherLook != old.LauncherLook || c.LauncherScreen != old.LauncherScreen {
		defer plat.ClosePalette()
	}
	// Appareils : renommer ou oublier depuis le PC (jamais en ajouter).
	if _, ok := keys["devices"]; ok {
		kept := []RemoteDevice{}
		ids := map[string]bool{}
		for _, d := range c.Devices {
			for _, o := range old.Devices {
				if o.ID == d.ID && !ids[d.ID] {
					o.Name = strings.TrimSpace(d.Name)
					if r := []rune(o.Name); len(r) > 40 {
						o.Name = string(r[:40])
					}
					if o.Name == "" {
						o.Name = map[string]string{"tablet": T("Tablette"), "phone": T("Téléphone")}[o.Kind]
					}
					kept = append(kept, o)
					ids[o.ID] = true
				}
			}
		}
		c.Devices = kept
		for _, o := range old.Devices {
			if !ids[o.ID] {
				c.LauncherPages = forgetDevice(c.LauncherPages, o.ID)
			}
		}
	} else {
		c.Devices = old.Devices
	}
	c.Token = old.Token
	c.EditorPort = old.EditorPort // changer ce port demanderait un redémarrage
	c.IOSLinks = validIOSLinks(c.IOSLinks)
	if sk := strings.TrimSpace(c.SelectionKey); sk != "" && sk != "none" {
		if _, _, err := parseHotkey(sk); err != nil {
			writeErr(w, 400, "raccourci du menu de sélection : "+err.Error())
			return
		}
		if strings.EqualFold(sk, c.PaletteHotkey()) {
			writeErr(w, 400, "ce raccourci ouvre déjà la recherche")
			return
		}
		for _, sc := range a.store.List() {
			if strings.EqualFold(sc.Hotkey, sk) {
				writeErr(w, 400, fmt.Sprintf("raccourci clavier déjà utilisé par « %s »", sc.Name))
				return
			}
		}
	}
	if pk := strings.TrimSpace(c.PaletteKey); pk != "" && pk != "none" {
		if _, _, err := parseHotkey(pk); err != nil {
			writeErr(w, 400, "raccourci de la recherche : "+err.Error())
			return
		}
		for _, sc := range a.store.List() {
			if strings.EqualFold(sc.Hotkey, pk) {
				writeErr(w, 400, fmt.Sprintf("raccourci clavier déjà utilisé par « %s »", sc.Name))
				return
			}
		}
	}
	if c.BridgePort < 1024 || c.BridgePort > 65535 || c.BridgePort == c.EditorPort {
		writeErr(w, 400, "port du pont invalide (1024 à 65535, différent de celui de l'éditeur)")
		return
	}
	c.ReceiveDir = strings.Trim(strings.TrimSpace(c.ReceiveDir), `"`)
	if c.ReceiveDir == "" {
		c.ReceiveDir = defaultReceiveDir()
	}
	if c.ReceiveDir != old.ReceiveDir {
		// Nouveau dossier des fichiers reçus : chemin complet, créé tout de suite
		// pour signaler un problème maintenant plutôt qu'au premier envoi.
		if !filepath.IsAbs(c.ReceiveDir) {
			writeErr(w, 400, T("dossier des fichiers reçus : indiquer un chemin complet (ex. D:\\Photos)"))
			return
		}
		c.ReceiveDir = filepath.Clean(c.ReceiveDir)
		if err := os.MkdirAll(c.ReceiveDir, 0o755); err != nil {
			writeErr(w, 400, T("dossier des fichiers reçus impossible à créer : ")+err.Error())
			return
		}
	}
	c.NtfyTopic = strings.TrimSpace(c.NtfyTopic)
	if c.ClipMax < 10 || c.ClipMax > 1000 {
		c.ClipMax = 150
	}
	c.SortDir = strings.TrimSpace(c.SortDir)
	rules := []SortRule{}
	for _, r := range c.SortRules {
		r.Folder = strings.TrimSpace(r.Folder)
		if r.Folder == "" || sanitizeFilename(r.Folder) != r.Folder {
			continue
		}
		exts := []string{}
		for _, e := range r.Exts {
			if e = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(e)), "."); e != "" {
				exts = append(exts, e)
			}
		}
		r.Exts = exts
		rules = append(rules, r)
	}
	c.SortRules = rules
	if c.SortEnabled && c.SortDir != "" {
		if st, err := os.Stat(c.SortDir); err != nil || !st.IsDir() {
			writeErr(w, 400, "le dossier à ranger n'existe pas")
			return
		}
	}
	if c.NtfyServer = strings.TrimSpace(c.NtfyServer); c.NtfyServer == "" {
		c.NtfyServer = "https://ntfy.sh"
	}
	if old.SendTo != c.SendTo {
		c.SendToChosen = true
	}
	saved, err := a.store.SetConfigAt(rev, c)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if !saved { // modifiés entre-temps (téléphone…) : refaire sur les réglages actuels
		r.Body = io.NopCloser(bytes.NewReader(body))
		a.hConfig(w, r)
		return
	}
	if old.SendTo != c.SendTo {
		if err := plat.SetSendTo(c.SendTo); err != nil {
			logf("envoyer vers : %v", err)
		}
	}
	if old.Autostart != c.Autostart {
		if err := plat.SetAutostart(c.Autostart); err != nil {
			logf("démarrage automatique : %v", err)
		}
	}
	if old.Lang != c.Lang {
		setLang(c.Lang)
		if c.SendTo { // le nom de l'entrée « Envoyer vers » suit la langue
			go func() {
				if err := plat.SetSendTo(true); err != nil {
					logf("envoyer vers : %v", err)
				}
			}()
		}
		plat.HotkeysChanged() // menus et libellés du système dans la nouvelle langue
	}
	if old.PaletteHotkey() != c.PaletteHotkey() || old.SelectionHotkey() != c.SelectionHotkey() {
		plat.HotkeysChanged() // réinscrit les raccourcis du mini-lanceur et du menu de sélection
	}
	a.applyAbbrevs()
	a.applyBasket()
	a.applyWebExt()
	listsChanged := strings.Join(old.LauncherFolders, "|") != strings.Join(c.LauncherFolders, "|") ||
		strings.Join(old.LauncherDrives, "|") != strings.Join(c.LauncherDrives, "|") ||
		strings.Join(old.LauncherExclude, "|") != strings.Join(c.LauncherExclude, "|")
	if a.launcher != nil && (old.LauncherNoFiles != c.LauncherNoFiles || listsChanged) && !c.LauncherNoFiles {
		go a.launcher.reindex()
	}
	a.bridge.Apply()
	writeJSON(w, 200, map[string]any{"ok": true, "config": a.store.Config(), "bridge": a.bridge.Status()})
}

// ---------------------------------------------------------------------------
// Pont iPhone : serveur accessible sur le réseau local, protégé par jeton.

type BridgeEvent struct {
	At     int64  `json:"at"`
	Kind   string `json:"kind"`
	Detail string `json:"detail"`
	From   string `json:"from"`
}

type Bridge struct {
	app     *App
	mu      sync.Mutex
	applyMu sync.Mutex
	srv     *http.Server
	port    int
	err     string
	events  []BridgeEvent

	lastHostIP bool
}

func (b *Bridge) event(r *http.Request, kind, detail string) {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	b.mu.Lock()
	defer b.mu.Unlock()
	b.events = append([]BridgeEvent{{At: time.Now().UnixMilli(), Kind: kind, Detail: detail, From: host}}, b.events...)
	if len(b.events) > 40 {
		b.events = b.events[:40]
	}
}

// noteHost retient comment le téléphone joint le PC : par son nom ou par
// son adresse IP (qui peut changer).
func (b *Bridge) noteHost(host string) {
	h, _, err := net.SplitHostPort(host)
	if err != nil {
		h = host
	}
	b.mu.Lock()
	b.lastHostIP = net.ParseIP(h) != nil
	b.mu.Unlock()
}

func (b *Bridge) usesIP() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.lastHostIP
}

func (b *Bridge) Events() []BridgeEvent {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]BridgeEvent(nil), b.events...)
}

func (b *Bridge) Status() map[string]any {
	b.mu.Lock()
	defer b.mu.Unlock()
	return map[string]any{"running": b.srv != nil, "port": b.port, "error": b.err}
}

// Apply démarre, arrête ou redémarre le pont selon les réglages.
func (b *Bridge) Apply() {
	b.applyMu.Lock() // un seul changement à la fois
	defer b.applyMu.Unlock()
	cfg := b.app.store.Config()
	b.mu.Lock()
	old := b.srv
	stop := old != nil && (!cfg.BridgeOn() || b.port != cfg.BridgePort)
	if stop {
		b.srv = nil
	}
	b.mu.Unlock()
	if stop {
		// Hors verrou : les requêtes en cours peuvent finir (et noter leur passage).
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = old.Shutdown(ctx)
		cancel()
	}
	if !cfg.BridgeOn() {
		mdns.Stop()
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.err = ""
	if !cfg.BridgeOn() || b.srv != nil {
		return
	}
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", cfg.BridgePort))
	if err != nil {
		b.err = fmt.Sprintf("impossible d'ouvrir le port %d : %v", cfg.BridgePort, err)
		logf("pont : %s", b.err)
		return
	}
	b.port = cfg.BridgePort
	routes := b.routes()
	b.srv = &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer recoverHTTP(w, r)
		noFraming(w)
		// La télécommande ouverte relit boutons et widgets toutes les 2,5 s :
		// seules les actions (pas les lectures) comptent comme une activité.
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			noteActivity()
		}
		routes.ServeHTTP(w, r)
	}), ReadHeaderTimeout: 15 * time.Second}
	go func(s *http.Server) { _ = s.Serve(tlsRefusingListener{ln}) }(b.srv)
	logf("pont téléphone actif sur le port %d", cfg.BridgePort)
	go mdns.Start()
}

func (b *Bridge) authorized(r *http.Request) bool {
	tok := b.app.store.Config().Token
	got := r.Header.Get("X-Token")
	if got == "" {
		got = r.URL.Query().Get("t")
	}
	if got == "" {
		if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
			got = strings.TrimPrefix(h, "Bearer ")
		}
	}
	return got != "" && eq(got, tok)
}

// bodyText lit un texte envoyé brut ou en JSON {"text": …} / {"input": …}.
func bodyText(r *http.Request) string {
	b, _ := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	s := string(b)
	if strings.Contains(r.Header.Get("Content-Type"), "json") || (len(s) > 0 && s[0] == '{') {
		var m map[string]any
		if json.Unmarshal(b, &m) == nil {
			for _, k := range []string{"text", "input", "texte", "message"} {
				if v, ok := m[k]; ok {
					return fmt.Sprint(v)
				}
			}
		}
	}
	if strings.Contains(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded") {
		// Le corps est déjà lu : r.ParseForm n'y trouverait plus rien.
		if form, err := url.ParseQuery(s); err == nil {
			for _, k := range []string{"text", "input", "texte", "message"} {
				if v := form.Get(k); v != "" {
					return v
				}
			}
		}
	}
	return s
}

func (b *Bridge) routes() http.Handler {
	mux := http.NewServeMux()
	notify := func(title, msg string) {
		if b.app.store.Config().NotifyRemote {
			plat.Notify(title, msg)
		}
	}

	mux.HandleFunc("GET /icon.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		b, _ := webFS.ReadFile("web/icon-180.png")
		_, _ = w.Write(b)
	})
	// Polices et style des pages du pont (libres, sans donnée) : rien d'autre.
	mux.Handle("GET /static/fonts/", staticHandler())
	mux.Handle("GET /static/console-mini.css", staticHandler())
	mux.Handle("GET /static/mascot.js", staticHandler())      // la mascotte de la télécommande
	mux.Handle("GET /static/mascot-roam.js", staticHandler()) // et ses balades
	mux.Handle("GET /static/widget-big.js", staticHandler())  // les widgets en grand
	// Manifeste d'appli web (Android : « Ajouter à l'écran d'accueil »).
	mux.HandleFunc("GET /manifest.json", func(w http.ResponseWriter, r *http.Request) {
		tok := b.app.store.Config().Token
		if !eq(r.Header.Get("X-Token"), tok) {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/manifest+json")
		writeJSONBody(w, map[string]any{
			"name": "Declic", "short_name": "Declic", "start_url": "/k/" + tok + "/", "scope": "/",
			"display": "standalone", "background_color": "#000000", "theme_color": "#000000",
			"icons": []map[string]string{{"src": "/icon.png?v=2", "sizes": "180x180", "type": "image/png", "purpose": "any"}},
		})
	})
	mux.HandleFunc("GET /r/{token}", func(w http.ResponseWriter, r *http.Request) {
		if !eq(r.PathValue("token"), b.app.store.Config().Token) {
			time.Sleep(400 * time.Millisecond)
			http.Error(w, "Lien invalide ou expiré. Rescanner le QR code dans Declic.", http.StatusForbidden)
			return
		}
		b.event(r, "remote", "")
		host, _ := os.Hostname()
		page := readWeb("remote.html")
		page = strings.ReplaceAll(page, "{{TOKEN}}", b.app.store.Config().Token)
		page = strings.ReplaceAll(page, "{{PC}}", htmlEscape(b.app.pcName()))
		page = strings.ReplaceAll(page, "{{PCID}}", b.app.store.Config().PCID)
		page = strings.ReplaceAll(page, "{{MANIFEST}}", "/k/"+b.app.store.Config().Token+"/manifest.json")
		page = strings.ReplaceAll(page, "{{LOCAL}}", localName())
		page = strings.ReplaceAll(page, "{{PORT}}", strconv.Itoa(b.app.store.Config().BridgePort))
		_ = host
		page = strings.ReplaceAll(page, "{{VERSION}}", version)
		page = strings.ReplaceAll(page, "{{BUILD}}", webBuild())
		page = strings.Replace(page, "{{ICONS}}", readWeb("icons.svg"), 1)
		// Langue du téléphone (celle de son navigateur).
		page = strings.Replace(page, "</head>", i18nScript(acceptLang(r.Header.Get("Accept-Language")))+"</head>", 1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = io.WriteString(w, page)
	})

	api := http.NewServeMux()
	registerPushAPI(api, b.app)
	registerPushBridge(mux, b)
	// La télécommande a joint le PC par son nom réseau : on s'en servira partout.
	api.HandleFunc("POST /api/localok", func(w http.ResponseWriter, r *http.Request) {
		if !b.app.store.Config().LocalOK {
			_ = b.app.store.UpdateConfig(func(c *Config) { c.LocalOK = true })
			logf("nom réseau confirmé par un téléphone : %s", localName())
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	// Autres PC avec Declic sur le même réseau (sans leur jeton).
	api.HandleFunc("GET /api/peers", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, b.app.Peers(700*time.Millisecond))
	})
	api.HandleFunc("GET /api/ping", func(w http.ResponseWriter, r *http.Request) {
		host, _ := os.Hostname()
		writeJSON(w, 200, map[string]string{"app": appName, "version": version, "build": webBuild(), "pc": host})
	})
	api.HandleFunc("GET /api/outbox", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, b.app.outbox.List())
	})
	api.HandleFunc("GET /api/outbox/{id}", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("id")
		if it, _, ok := b.app.outbox.Get(name); ok {
			name = it.Name
			if it.Kind == "text" {
				name = preview(it.Text, 40)
			}
		}
		b.event(r, "outbox-get", name)
		b.app.outbox.Serve(w, r, r.PathValue("id"))
	})
	api.HandleFunc("DELETE /api/outbox", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]int{"deleted": b.app.outbox.Clear()})
	})
	api.HandleFunc("DELETE /api/outbox/{id}", func(w http.ResponseWriter, r *http.Request) {
		b.app.outbox.Delete(r.PathValue("id"))
		_, _ = io.WriteString(w, "OK")
	})
	api.HandleFunc("GET /api/setup", b.hSetup)
	api.HandleFunc("POST /api/answer/{id}", func(w http.ResponseWriter, r *http.Request) {
		v := r.URL.Query().Get("v")
		if !answers.Answer(r.PathValue("id"), v) {
			http.Error(w, "Question expirée.", http.StatusGone)
			return
		}
		b.event(r, "answer", v)
		_, _ = io.WriteString(w, "OK")
	})
	api.HandleFunc("GET /api/clipboard/history", func(w http.ResponseWriter, r *http.Request) {
		type item struct {
			ID     string `json:"id"`
			Text   string `json:"text"`
			At     int64  `json:"at"`
			Pinned bool   `json:"pinned"`
		}
		list := []item{}
		if b.app.clips != nil && b.app.store.Config().ClipOn() {
			for i, e := range b.app.clips.List() {
				if i >= 40 {
					break
				}
				list = append(list, item{e.ID, e.Text, e.At, e.Pinned})
			}
		}
		writeJSON(w, 200, list)
	})
	api.HandleFunc("DELETE /api/clipboard/history/{id}", func(w http.ResponseWriter, r *http.Request) {
		if b.app.clips != nil {
			b.app.clips.Delete(r.PathValue("id"))
		}
		_, _ = io.WriteString(w, "OK")
	})
	api.HandleFunc("DELETE /api/clipboard/history", func(w http.ResponseWriter, r *http.Request) {
		if b.app.clips != nil {
			b.app.clips.Clear() // les éléments épinglés restent
		}
		_, _ = io.WriteString(w, "OK")
	})
	api.HandleFunc("GET /api/shortcuts", func(w http.ResponseWriter, r *http.Request) {
		type item struct {
			ID     string `json:"id"`
			Name   string `json:"name"`
			Glyph  string `json:"glyph"`
			Code   string `json:"code"`
			Color  string `json:"color"`
			Image  string `json:"image,omitempty"`
			State  string `json:"state,omitempty"`
			Toggle bool   `json:"toggle,omitempty"` // bouton à états
			Index  int    `json:"index"`
			Count  int    `json:"count,omitempty"`
			Input  bool   `json:"input,omitempty"`
			Ask    string `json:"ask,omitempty"`
		}
		list := []item{}
		for _, sc := range b.app.store.List() {
			if sc.Remote {
				f := faceOf(sc)
				in, ask := shortcutInput(sc)
				list = append(list, item{sc.ID, f.Name, f.Glyph, f.Code, f.Color, f.Image, f.State, sc.States != nil, f.Index, f.Count, in, ask})
			}
		}
		writeJSON(w, 200, list)
	})
	// Apparence actuelle des boutons à états (rafraîchie par la télécommande).
	api.HandleFunc("GET /api/buttons", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, Faces(b.app.store.List(), func(sc *Shortcut) bool { return sc.Remote }))
	})
	api.HandleFunc("GET /api/images/{id}", hImage)
	widgetRoutes(api)
	b.app.gameRoutes(api)
	b.app.clicRoutes(api)
	b.padRoutes(api)
	b.penRoutes(api)
	// Pages de l'accueil, pour naviguer façon Stream Deck sur le téléphone
	// (seulement les raccourcis accessibles depuis le téléphone).
	// Fonctions affichées sur la télécommande (Réglages › Fonctionnalités du PC).
	// Widget « Applis récentes » : les ouvrir depuis le téléphone.
	api.HandleFunc("GET /api/recent-apps", func(w http.ResponseWriter, r *http.Request) {
		type app struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		}
		out := []app{}
		if l := b.app.launcher; l != nil {
			for _, it := range l.RecentAppItems(8) {
				out = append(out, app{it.ID, it.Title})
			}
		}
		writeJSON(w, 200, out)
	})
	recentOK := func(id string) bool {
		if b.app.launcher == nil {
			return false
		}
		for _, it := range b.app.launcher.RecentAppItems(8) {
			if it.ID == id {
				return true
			}
		}
		return false
	}
	api.HandleFunc("GET /api/recent-apps/icon", func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		if !recentOK(id) {
			http.NotFound(w, r)
			return
		}
		it, _ := b.app.launcher.item(id)
		for _, src := range append(append([]string{}, it.alts...), it.target) {
			if png, err := launcherIcon(src, iconSize(r)); err == nil && len(png) > 0 {
				w.Header().Set("Content-Type", "image/png")
				w.Header().Set("Cache-Control", "max-age=600")
				_, _ = w.Write(png)
				return
			}
		}
		http.NotFound(w, r)
	})
	api.HandleFunc("POST /api/recent-apps/open", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ ID string }
		if err := readJSON(r, &body); err != nil || !recentOK(body.ID) {
			writeErr(w, 404, "appli introuvable")
			return
		}
		if _, err := b.app.launcher.Run(body.ID, "open"); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	api.HandleFunc("GET /api/features", func(w http.ResponseWriter, r *http.Request) {
		c := b.app.store.Config()
		type pw struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		}
		list := []pw{}
		if plugins != nil {
			for _, v := range plugins.Views() {
				if !v.Enabled {
					continue
				}
				for _, w := range v.Widgets {
					list = append(list, pw{"p." + v.ID + "." + w.ID, T(w.Name) + " (" + v.Name + ")"})
				}
			}
		}
		writeJSON(w, 200, map[string]any{"widgets": c.ModuleOn("widgets"), "pluginWidgets": list})
	})
	// Appareils : chaque téléphone ou tablette se présente (id tiré au hasard
	// et gardé par l'appareil), et a ses propres pages.
	api.HandleFunc("POST /api/device", func(w http.ResponseWriter, r *http.Request) {
		var body RemoteDevice
		if err := readJSON(r, &body); err != nil || !deviceIDPattern.MatchString(body.ID) {
			writeErr(w, 400, T("appareil invalide"))
			return
		}
		dev := b.app.registerDevice(body)
		writeJSON(w, 200, dev)
	})
	// Pages gérées depuis un appareil : créer, renommer, colonnes, disposition, masquer.
	api.HandleFunc("POST /api/pages", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Name string `json:"name"`
		}
		_ = readJSON(r, &body)
		name := strings.TrimSpace(body.Name)
		if name == "" {
			name = T("Téléphone")
		}
		where := "phone"
		if dev := deviceOf(r); dev != "" {
			where = "dev:" + dev
		}
		np := LauncherPage{ID: newID(), Name: name, Items: []string{}, Where: where}
		known := b.knownShortcuts()
		err := b.app.store.UpdateConfig(func(c *Config) {
			c.LauncherPages = cleanPages(append(c.LauncherPages, np), func(id string) bool { return known[id] })
		})
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, map[string]string{"id": np.ID})
	})
	api.HandleFunc("POST /api/pages/{id}/settings", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Name     *string `json:"name"`
			Cols     *int    `json:"cols"`
			ColsLand *int    `json:"colsLand"`
			PhoneOwn *bool   `json:"phoneOwn"`
			Apps     *string `json:"apps"`
			AppsMode *string `json:"appsMode"`
			Full     *string `json:"full"` // un seul widget, en plein
			Idle     *int    `json:"idle"` // mode veille (minutes)
			Hide     bool    `json:"hide"`
		}
		if err := readJSON(r, &body); err != nil {
			writeErr(w, 400, T("données invalides"))
			return
		}
		id, dev := r.PathValue("id"), deviceOf(r)
		known := b.knownShortcuts()
		found := false
		err := b.app.store.UpdateConfig(func(c *Config) {
			out := []LauncherPage{}
			for _, p := range c.LauncherPages {
				if p.ID != id {
					out = append(out, p)
					continue
				}
				found = true
				if body.Hide {
					// La page de cet appareil est supprimée ; une page commune est
					// seulement masquée ici (les autres appareils la gardent).
					if p.Where == "dev:"+dev || (p.Where == "phone" && len(c.Devices) <= 1) {
						continue
					}
					if dev == "" {
						p.Where = "pc"
					} else {
						deviceEntry(&p, dev).Hidden = true
					}
				}
				if body.Name != nil && strings.TrimSpace(*body.Name) != "" {
					p.Name = strings.TrimSpace(*body.Name)
				}
				if body.Apps != nil { // commun à tous les appareils
					p.Apps = cleanPageApps(*body.Apps)
				}
				if body.AppsMode != nil {
					p.AppsMode = *body.AppsMode
				}
				if dev == "" { // ancienne télécommande : réglages communs
					if body.Cols != nil {
						p.PhoneCols = *body.Cols
					}
					if body.Full != nil {
						p.Full = *body.Full
					}
					if body.Idle != nil {
						p.Idle = *body.Idle
					}
					if body.PhoneOwn != nil {
						p.PhoneOwn = *body.PhoneOwn
						if p.PhoneOwn && p.PhoneItems == nil {
							p.PhoneItems = slices.Clone(p.Items)
						}
					}
				} else {
					d := deviceEntry(&p, dev)
					if body.Cols != nil {
						d.Cols = *body.Cols
					}
					if body.ColsLand != nil {
						d.ColsLand = *body.ColsLand
					}
					if body.Full != nil {
						d.Full = body.Full
					}
					if body.Idle != nil {
						d.Idle = body.Idle
					}
					if body.PhoneOwn != nil {
						d.Own = *body.PhoneOwn
						if d.Own {
							d.Items = slices.Clone(phoneItems(p))
						} else {
							d.Items = nil
						}
					}
				}
				out = append(out, p)
			}
			c.LauncherPages = cleanPages(out, func(id string) bool { return known[id] })
		})
		if !found {
			writeErr(w, 404, T("page introuvable"))
			return
		}
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	// Appli au premier plan sur le PC, pour que la page du téléphone la suive.
	api.HandleFunc("GET /api/active", func(w http.ResponseWriter, r *http.Request) {
		// running : parmi les applis liées aux pages « tant que l'appli est
		// ouverte », celles qui tournent en ce moment.
		writeJSON(w, 200, map[string]any{"app": activeAppCached(), "running": runningLinkedApps(b.app.store.Config().LauncherPages)})
	})
	api.HandleFunc("GET /api/pages", func(w http.ResponseWriter, r *http.Request) {
		type page struct {
			ID       string                       `json:"id"`
			Name     string                       `json:"name"`
			Items    []string                     `json:"items"`
			Cols     int                          `json:"cols,omitempty"`
			ColsLand int                          `json:"colsLand,omitempty"`
			Sizes    map[string]string            `json:"sizes,omitempty"`
			Opts     map[string]map[string]string `json:"opts,omitempty"`
			Own      bool                         `json:"own,omitempty"` // disposition propre à l'appareil
			Where    string                       `json:"where,omitempty"`
			Apps     string                       `json:"apps,omitempty"` // applis liées (la page suit l'appli active)
			AppsMode string                       `json:"appsMode,omitempty"`
			Full     string                       `json:"full,omitempty"` // un seul widget, en plein
			Idle     int                          `json:"idle,omitempty"`
		}
		remote := b.remoteSet()
		cfg := b.app.store.Config()
		dev := deviceOf(r)
		out := []page{}
		for _, p := range cfg.LauncherPages {
			if !pageOnDevice(p, dev) {
				continue
			}
			v := mobileView(p, dev)
			where := p.Where
			if strings.HasPrefix(where, "dev:") {
				where = "phone" // page de cet appareil seulement
			}
			pg := page{ID: p.ID, Name: T(p.Name), Items: []string{}, Cols: v.Cols, ColsLand: v.ColsLand, Sizes: v.Sizes, Opts: p.WOpts, Own: v.Own, Where: where, Apps: p.Apps, AppsMode: p.AppsMode}
			for _, id := range v.Items {
				if remote[id] || (isWidgetItem(id) && cfg.ModuleOn("widgets")) {
					pg.Items = append(pg.Items, id)
				}
			}
			if cfg.ModuleOn("widgets") {
				pg.Full, pg.Idle = v.Full, v.Idle
			}
			if len(pg.Items) > 0 || pg.Full != "" || where == "phone" {
				out = append(out, pg)
			}
		}
		writeJSON(w, 200, out)
	})
	// Ranger une page depuis un appareil (appui long) : l'ordre des éléments
	// visibles, les touches non accessibles restant à leur place. Ranger
	// donne à l'appareil sa propre disposition : le PC ne bouge pas.
	api.HandleFunc("POST /api/pages/{id}/layout", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Items []string          `json:"items"`
			Sizes map[string]string `json:"sizes"`
			// Couleur d'écran d'un widget : partagée par le PC et les appareils.
			Screens map[string]string `json:"screens"`
		}
		if err := readJSON(r, &body); err != nil {
			writeErr(w, 400, "disposition invalide")
			return
		}
		remote := b.remoteSet()
		visible := func(id string) bool { return remote[id] || isWidgetItem(id) }
		for _, id := range body.Items {
			if !visible(id) {
				writeErr(w, 400, "élément inconnu")
				return
			}
		}
		id, dev := r.PathValue("id"), deviceOf(r)
		found := false
		known := b.knownShortcuts()
		err := b.app.store.UpdateConfig(func(c *Config) {
			for i := range c.LauncherPages {
				p := &c.LauncherPages[i]
				if p.ID != id {
					continue
				}
				found = true
				devPage := p.Where == "phone" || p.Where == "dev:"+dev
				switch {
				case body.Items == nil:
				case devPage:
					p.Items = mergeVisible(p.Items, body.Items, visible)
				case dev != "":
					d := deviceEntry(p, dev)
					if !d.Own {
						d.Own, d.Items = true, slices.Clone(phoneItems(*p))
					}
					d.Items = mergeVisible(d.Items, body.Items, visible)
				case p.PhoneOwn:
					p.PhoneItems = mergeVisible(phoneItems(*p), body.Items, visible)
				default:
					p.Items = mergeVisible(p.Items, body.Items, visible)
				}
				for k, v := range body.Sizes {
					// Widgets : cinq tailles. Touches : normale (s), 2 cases (w), 2 × 2 (b).
					isKey := !isWidgetItem(k)
					if isKey && v != "s" && !validKeySize(v) || !isKey && !validWidgetSize(v) {
						continue
					}
					target := &p.PhoneSizes
					if dev != "" {
						target = &deviceEntry(p, dev).Sizes
					}
					if *target == nil {
						*target = map[string]string{}
					}
					if isKey && v == "s" {
						delete(*target, k)
						continue
					}
					(*target)[k] = v
				}
				for k, v := range body.Screens {
					if !isWidgetItem(k) || !slices.Contains(screenColors, v) {
						continue
					}
					if p.WOpts == nil {
						p.WOpts = map[string]map[string]string{}
					}
					o := map[string]string{}
					for ok, ov := range p.WOpts[k] {
						o[ok] = ov
					}
					if v == "" {
						delete(o, "scr")
					} else {
						o["scr"] = v
					}
					p.WOpts[k] = o
				}
			}
			c.LauncherPages = cleanPages(c.LauncherPages, func(id string) bool { return known[id] })
		})
		if !found {
			writeErr(w, 404, "page introuvable")
			return
		}
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	runHandler := func(w http.ResponseWriter, r *http.Request) {
		sc, ok := b.app.store.Find(r.PathValue("id"))
		if !ok || !sc.Remote {
			http.Error(w, "Raccourci introuvable ou non autorisé depuis le téléphone.", http.StatusNotFound)
			return
		}
		input := r.URL.Query().Get("input")
		if r.Method == http.MethodPost {
			if t := bodyText(r); t != "" {
				input = t
			}
		}
		rep := b.app.engine.Run(sc, input, "iPhone")
		b.event(r, "run", sc.Name)
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("X-Declic-Ok", strconv.FormatBool(rep.OK))
		if rep.Cancelled {
			w.Header().Set("X-Declic-Stopped", "1")
		}
		if !rep.OK {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, "Erreur : "+rep.Error)
			return
		}
		_, _ = io.WriteString(w, rep.Result)
	}
	api.HandleFunc("POST /api/power/{op}", b.hPower)
	api.HandleFunc("GET /api/power/{op}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("op") != "status" {
			http.NotFound(w, r)
			return
		}
		b.hPower(w, r)
	})
	api.HandleFunc("POST /api/scan", b.hScan)
	api.HandleFunc("POST /api/run/{id}", runHandler)
	api.HandleFunc("GET /api/run/{id}", runHandler)
	// Seconde pression sur une touche en cours : l'arrêter.
	api.HandleFunc("POST /api/run/{id}/stop", func(w http.ResponseWriter, r *http.Request) {
		sc, ok := b.app.store.Find(r.PathValue("id"))
		if !ok || !sc.Remote {
			http.Error(w, "Raccourci introuvable ou non autorisé depuis le téléphone.", http.StatusNotFound)
			return
		}
		b.event(r, "stop", sc.Name)
		writeJSON(w, 200, map[string]int{"stopped": b.app.engine.StopRuns(sc.ID, 0)})
	})
	api.HandleFunc("GET /api/clipboard", func(w http.ResponseWriter, r *http.Request) {
		t, err := plat.ClipboardGet()
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		// Pas de texte : on renvoie l'image du presse-papier s'il y en a une.
		if strings.TrimSpace(t) == "" || r.URL.Query().Get("type") == "image" {
			if png, err := plat.ClipboardImagePNG(); err == nil && png != nil {
				b.event(r, "clipboard-get", "image")
				w.Header().Set("Content-Type", "image/png")
				w.Header().Set("Content-Disposition", `inline; filename="Image.png"`)
				w.Header().Set("Cache-Control", "no-store")
				_, _ = w.Write(png)
				return
			}
		}
		b.event(r, "clipboard-get", fmt.Sprintf("%d caractères", len([]rune(t))))
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = io.WriteString(w, t)
	})
	api.HandleFunc("POST /api/clipboard", func(w http.ResponseWriter, r *http.Request) {
		data, isImage, err := clipboardBody(r)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if isImage {
			png, err := toPNG(data)
			if err == nil {
				err = plat.ClipboardSetImagePNG(png)
			}
			if err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			b.event(r, "clipboard-set", "image")
			notify("Image reçue", "Prête à coller (Ctrl+V)")
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			_, _ = io.WriteString(w, "OK")
			return
		}
		t := string(data)
		if err := plat.ClipboardSet(t); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		b.event(r, "clipboard-set", fmt.Sprintf("%d caractères", len([]rune(t))))
		notify("Presse-papier reçu", preview(t, 80))
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, "OK")
	})
	api.HandleFunc("POST /api/file", func(w http.ResponseWriter, r *http.Request) {
		names, err := b.receiveFiles(r)
		if err != nil {
			logf("réception depuis le téléphone : %v (type %q, taille annoncée %d)", err, r.Header.Get("Content-Type"), r.ContentLength)
		}
		if err != nil && len(names) == 0 {
			http.Error(w, err.Error(), 400)
			return
		}
		dir := b.app.store.Config().ReceiveDir
		for _, n := range names {
			b.event(r, "file", n)
			if b.app.auto != nil {
				b.app.auto.Fire("iphone_file", n, filepath.Join(dir, n))
			}
		}
		if len(names) == 1 {
			notify("Fichier reçu du téléphone", names[0])
		} else {
			notify("Fichiers reçus du téléphone", fmt.Sprintf("%d fichiers", len(names)))
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if err != nil {
			// Envoi coupé en route : les premiers fichiers sont bien arrivés.
			w.WriteHeader(400)
			_, _ = io.WriteString(w, fmt.Sprintf("Envoi interrompu (%v). Bien reçus : %s", err, strings.Join(names, ", ")))
			return
		}
		_, _ = io.WriteString(w, strings.Join(names, "\n"))
	})
	// Diagnostic envoyé par la télécommande quand un envoi échoue (declic.log).
	api.HandleFunc("POST /api/diag", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(io.LimitReader(r.Body, 4<<10))
		logf("télécommande, diagnostic : %s", strings.ReplaceAll(string(b), "\n", " "))
		_, _ = io.WriteString(w, "OK")
	})
	api.HandleFunc("POST /api/notify", func(w http.ResponseWriter, r *http.Request) {
		title := r.URL.Query().Get("title")
		if title == "" {
			title = "Depuis le téléphone"
		}
		t := bodyText(r)
		plat.Notify(title, t)
		b.event(r, "notify", preview(t, 60))
		_, _ = io.WriteString(w, "OK")
	})

	b.shareRoute(mux)
	b.pairRoutes(mux)
	b.dropRoutes(mux)

	// Réponse à « Demander sur l'iPhone » : l'identifiant à usage unique, aléatoire,
	// remplace le jeton (le lien transite par le serveur ntfy).
	// Adresse web d'une automatisation (webhook) : un service ou un autre
	// appareil lance le raccourci. Le secret de l'adresse tient lieu de jeton.
	hook := func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if len(id) < 16 || !b.hookExists(id) {
			http.Error(w, "Aucune automatisation active à cette adresse.", http.StatusNotFound)
			return
		}
		if !hookAllowed(id) {
			http.Error(w, "Trop d'appels : réessayer dans une minute.", http.StatusTooManyRequests)
			return
		}
		input := r.URL.Query().Get("input")
		if r.Method == http.MethodPost {
			if t := bodyText(r); t != "" {
				input = t
			}
		}
		n := 0
		if b.app.auto != nil {
			n = b.app.auto.fireEach("webhook", func(t Trigger, _ int, _ *Shortcut) (string, bool) {
				return input, subtleEq(t.Match, id)
			})
		}
		if n == 0 {
			http.Error(w, "Aucune automatisation active à cette adresse.", http.StatusNotFound)
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "started": n})
	}
	mux.HandleFunc("POST /hook/{id}", hook)
	mux.HandleFunc("GET /hook/{id}", hook)

	mux.HandleFunc("POST /answer/{id}", func(w http.ResponseWriter, r *http.Request) {
		v := r.URL.Query().Get("v")
		if !answers.Answer(r.PathValue("id"), v) {
			http.Error(w, "Question expirée.", http.StatusGone)
			return
		}
		b.event(r, "answer", v)
		if strings.Contains(r.Header.Get("Accept"), "text/html") { // bouton de la page ouverte depuis une notification
			pushPageHTML(w, 200, T("Réponse envoyée"), v, "")
			return
		}
		_, _ = io.WriteString(w, "OK")
	})
	mux.Handle("/api/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !b.authorized(r) {
			time.Sleep(400 * time.Millisecond) // freine les essais au hasard
			host, _, _ := net.SplitHostPort(r.RemoteAddr)
			logf("pont : jeton refusé depuis %s (%s)", host, r.URL.Path)
			http.Error(w, "Jeton manquant ou invalide (en-tête X-Token).", http.StatusUnauthorized)
			return
		}
		api.ServeHTTP(w, r)
	}))
	// Adresse de connexion unique pour l'iPhone : /k/<jeton>/api/… (le jeton
	// est dans le chemin, rien à saisir dans les en-têtes des Raccourcis).
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !localPeer(r.RemoteAddr) {
			http.Error(w, "Declic n'accepte que les appareils du réseau local.", http.StatusForbidden)
			return
		}
		// La télécommande d'un autre PC peut piloter celui-ci (plusieurs PC) :
		// accès entre origines autorisé, le jeton reste exigé pour tout le reste.
		w.Header().Set("Access-Control-Allow-Origin", "*")
		// Tout en-tête ajouté par la télécommande doit être listé ici, sinon le
		// navigateur bloque les appels vers un autre PC ou vers « nom.local ».
		w.Header().Set("Access-Control-Allow-Headers", "X-Token, Content-Type, X-Declic-Device, X-Declic-At")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE")
		w.Header().Set("Access-Control-Expose-Headers", "X-Declic-Stopped")
		w.Header().Set("Access-Control-Max-Age", "600")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		b.noteHost(r.Host)
		if r.URL.Path == "/hello" {
			// Sans jeton : seulement de quoi reconnaître ce PC, et jamais pour un
			// site web ouvert sur un appareil du réseau (il pourrait le suivre).
			if !lanOrigin(r) {
				http.Error(w, "Demande refusée.", http.StatusForbidden)
				return
			}
			cfg := b.app.store.Config()
			writeJSON(w, 200, map[string]any{"app": "declic", "pcId": cfg.PCID, "name": b.app.pcName(), "local": localName(), "port": cfg.BridgePort})
			return
		}
		if strings.HasPrefix(r.URL.Path, "/k/") {
			rest := strings.TrimPrefix(r.URL.Path, "/k/")
			tok, sub, _ := strings.Cut(rest, "/")
			r2 := r.Clone(r.Context())
			r2.URL.Path = "/" + sub
			r2.URL.RawPath = ""
			r2.Header.Set("X-Token", tok)
			if sub == "" || sub == "r" {
				r2.URL.Path = "/r/" + tok
			}
			mux.ServeHTTP(w, r2)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func preview(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

func htmlEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;").Replace(s)
}

func sanitizeFilename(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	var b strings.Builder
	for _, r := range name {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			r = '_'
		}
		// Caractères invisibles d'inversion du sens d'écriture : « facture\u202Efdp.exe »
		// s'afficherait « facture exe.pdf ». On les retire.
		if (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069) || r == 0x200E || r == 0x200F || r == 0x061C {
			continue
		}
		b.WriteRune(r)
	}
	n := strings.Trim(b.String(), " .")
	if rs := []rune(n); len(rs) > 150 {
		ext := filepath.Ext(n)
		n = string(rs[:150-len([]rune(ext))]) + ext
	}
	if n == "" || strings.HasPrefix(n, ".") {
		return "fichier" + n
	}
	// Noms réservés de Windows (« NUL.tar.gz », « COM3.jpg » partiraient vers un périphérique).
	stem, _, _ := strings.Cut(n, ".")
	if reservedName.MatchString(strings.TrimRight(stem, " ")) {
		n = "_" + n
	}
	return n
}

func uniquePath(dir, name string) string {
	p := filepath.Join(dir, name)
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for i := 2; i < 10000; i++ {
		_, err := os.Stat(p)
		if errors.Is(err, os.ErrNotExist) {
			return p
		}
		if err != nil {
			return p // accès refusé, nom invalide… : l'écriture dira pourquoi
		}
		p = filepath.Join(dir, fmt.Sprintf("%s (%d)%s", base, i, ext))
	}
	return filepath.Join(dir, fmt.Sprintf("%s %s%s", base, randomHex(4), ext))
}

// createUnique crée un fichier neuf dans dir : deux envois simultanés du même
// nom obtiennent chacun le leur.
func createUnique(dir, name string, perm os.FileMode) (*os.File, error) {
	for try := 0; ; try++ {
		f, err := os.OpenFile(uniquePath(dir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
		if !errors.Is(err, os.ErrExist) || try >= 50 {
			return f, err
		}
	}
}

var reservedName = regexp.MustCompile(`(?i)^(CON|PRN|AUX|NUL|CONIN\$|CONOUT\$|COM[0-9¹²³]|LPT[0-9¹²³])$`)

const maxUpload = 4 << 30 // 4 Go

func (b *Bridge) saveStream(dir, name string, rdr io.Reader) (string, error) {
	f, err := createUnique(dir, sanitizeFilename(name), 0o644)
	if err != nil {
		return "", err
	}
	p := f.Name()
	n, err := io.Copy(f, io.LimitReader(rdr, maxUpload+1))
	cerr := f.Close()
	if err == nil && n > maxUpload {
		err = errors.New("fichier trop gros (4 Go maximum)")
	}
	if err == nil && n == 0 {
		err = errors.New("fichier vide : le téléphone n'a transmis aucun contenu")
	}
	if err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(p)
		return "", err
	}
	markFromInternet(p)
	return filepath.Base(p), nil
}

func (b *Bridge) receiveFiles(r *http.Request) ([]string, error) {
	dir := b.app.store.Config().ReceiveDir
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("dossier de réception inaccessible : %v", err)
	}
	ct := r.Header.Get("Content-Type")
	mediaType, params, _ := mime.ParseMediaType(ct)
	if mediaType == "multipart/form-data" && params["boundary"] != "" {
		mr, err := r.MultipartReader()
		if err != nil {
			return nil, err
		}
		var names []string
		var lastName string
		for {
			part, err := mr.NextPart()
			if err == io.EOF {
				break
			}
			if err != nil {
				if len(names) == 0 && strings.Contains(err.Error(), "EOF") {
					return nil, errors.New("envoi vide : le téléphone n'a transmis aucun contenu. Réessayer avec le bouton « Envoyer au PC »")
				}
				return names, err
			}
			if part.FileName() == "" {
				// champ « name » éventuel pour renommer le fichier suivant
				if part.FormName() == "name" {
					v, _ := io.ReadAll(io.LimitReader(part, 300))
					lastName = strings.TrimSpace(string(v))
				}
				continue
			}
			n := part.FileName()
			if lastName != "" {
				n, lastName = withExt(lastName, n), ""
			}
			saved, err := b.saveStream(dir, n, part)
			if err != nil {
				return names, err
			}
			names = append(names, saved)
		}
		if len(names) == 0 {
			return nil, errors.New("aucun fichier dans l'envoi")
		}
		return names, nil
	}
	name := r.URL.Query().Get("name")
	if name == "" {
		name = r.Header.Get("X-Filename")
	}
	if name == "" {
		if _, p, err := mime.ParseMediaType(r.Header.Get("Content-Disposition")); err == nil {
			name = p["filename"]
		}
	}
	if name == "" {
		name = "depuis-iphone-" + time.Now().Format("2006-01-02-150405")
	}
	if filepath.Ext(name) == "" && mediaType != "" {
		if ext := extFor(mediaType); ext != "" {
			name += ext
		}
	}
	saved, err := b.saveStream(dir, name, r.Body)
	if err != nil {
		return nil, err
	}
	return []string{saved}, nil
}

func withExt(name, original string) string {
	if filepath.Ext(name) == "" {
		return name + filepath.Ext(original)
	}
	return name
}

func extFor(mediaType string) string {
	known := map[string]string{
		"image/jpeg": ".jpg", "image/png": ".png", "image/heic": ".heic", "image/gif": ".gif",
		"video/quicktime": ".mov", "video/mp4": ".mp4", "application/pdf": ".pdf",
		"text/plain": ".txt", "audio/mpeg": ".mp3", "audio/x-m4a": ".m4a", "audio/mp4": ".m4a",
		"application/zip": ".zip",
	}
	if e, ok := known[mediaType]; ok {
		return e
	}
	if exts, _ := mime.ExtensionsByType(mediaType); len(exts) > 0 {
		return exts[0]
	}
	return ""
}

// clipboardBody lit ce que l'iPhone envoie au presse-papier : texte brut,
// JSON {"text": …}, fichier (Raccourcis, corps « Fichier ») ou formulaire.
func clipboardBody(r *http.Request) ([]byte, bool, error) {
	ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if ct == "multipart/form-data" {
		mr, err := r.MultipartReader()
		if err != nil {
			return nil, false, err
		}
		for {
			part, err := mr.NextPart()
			if err != nil {
				return nil, false, errors.New("rien à copier dans l'envoi")
			}
			b, _ := io.ReadAll(io.LimitReader(part, 64<<20))
			if part.FileName() == "" && (part.FormName() == "text" || part.FormName() == "input") {
				return b, false, nil
			}
			if part.FileName() != "" {
				pct := part.Header.Get("Content-Type")
				if strings.HasPrefix(pct, "image/") || strings.HasPrefix(http.DetectContentType(b), "image/") {
					return b, true, nil
				}
				return b, false, nil
			}
		}
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, 64<<20))
	if err != nil {
		return nil, false, err
	}
	if strings.HasPrefix(ct, "image/") {
		return b, true, nil
	}
	if ct == "" || ct == "application/octet-stream" {
		if sniff := http.DetectContentType(b); strings.HasPrefix(sniff, "image/") {
			return b, true, nil
		}
		if len(b) > 12 && string(b[4:8]) == "ftyp" {
			return b, true, nil // HEIC : toPNG expliquera quoi faire
		}
	}
	if ct == "application/json" || (len(b) > 0 && b[0] == '{') {
		var m map[string]any
		if json.Unmarshal(b, &m) == nil {
			for _, k := range []string{"text", "input", "texte", "message"} {
				if v, ok := m[k]; ok {
					return []byte(fmt.Sprint(v)), false, nil
				}
			}
		}
	}
	if ct == "application/x-www-form-urlencoded" {
		if v, err := url.ParseQuery(string(b)); err == nil {
			for _, k := range []string{"text", "input"} {
				if t := v.Get(k); t != "" {
					return []byte(t), false, nil
				}
			}
		}
	}
	return b, false, nil
}

func (a *App) remoteURL() string {
	cfg := a.store.Config()
	if !cfg.BridgeOn() {
		return ""
	}
	l := lanAddresses()
	if len(l) == 0 {
		return ""
	}
	// Le QR code garde l'adresse IP (marche à coup sûr au moment du scan) ;
	// la télécommande passe ensuite d'elle-même au nom du PC si le téléphone le joint.
	return fmt.Sprintf("http://%s:%d/r/%s", l[0], cfg.BridgePort, cfg.Token)
}

// pcName : nom du PC affiché sur la télécommande.
func (a *App) pcName() string {
	if n := strings.TrimSpace(a.store.Config().PCName); n != "" {
		return n
	}
	h, _ := os.Hostname()
	return h
}

// notifyPhone prévient le téléphone des fichiers déposés depuis l'éditeur.
func (a *App) notifyPhone(items []OutItem, notify bool) {
	cfg := a.store.Config()
	if !notify || !phoneNotifyOn(cfg) {
		return
	}
	for _, it := range items {
		_, p, _ := a.outbox.Get(it.ID)
		err := phoneNotifyFile(cfg, p, it.Name, it.Size, NtfyMsg{Title: "Depuis le PC", Message: it.Name}, a.remoteURL())
		if err != nil {
			plat.Notify("Envoi au téléphone", "Déposé dans la télécommande, mais "+err.Error())
		}
	}
}

// sendPaths traite « Envoyer vers > iPhone » depuis l'Explorateur.
func (a *App) sendPaths(paths []string) {
	if len(paths) == 0 {
		return
	}
	res, err := a.engine.sendToPhone("file", strings.Join(paths, "\n"), true)
	switch {
	case err != nil:
		plat.Notify("Envoi au téléphone impossible", err.Error())
	default:
		n := len(strings.Split(res, "\n"))
		msg := "Disponible dans la télécommande Declic"
		if phoneNotifyOn(a.store.Config()) {
			msg = "Envoyé en notification et disponible dans la télécommande"
		}
		plat.Notify(plural(n, "fichier envoyé au téléphone", "fichiers envoyés au téléphone"), msg)
	}
}

func (a *App) bridgeBase() string {
	cfg := a.store.Config()
	l := lanAddresses()
	if !cfg.BridgeOn() || len(l) == 0 {
		return ""
	}
	if cfg.LocalOK {
		// Un téléphone a déjà joint le PC par son nom : adresse qui ne change pas.
		return fmt.Sprintf("http://%s:%d", localName(), cfg.BridgePort)
	}
	return fmt.Sprintf("http://%s:%d", l[0], cfg.BridgePort)
}

// connectURL : adresse unique à coller dans les raccourcis de l'iPhone.
func (a *App) connectURL() string {
	if b := a.bridgeBase(); b != "" {
		return b + "/k/" + a.store.Config().Token
	}
	return ""
}

var cgnat = &net.IPNet{IP: net.IPv4(100, 64, 0, 0), Mask: net.CIDRMask(10, 32)}

// localPeer : réseau de la maison (192.168…, 10…, 172.16…), Tailscale (100.64/10),
// lien local ou la machine elle-même. Jamais une adresse publique.
func localPeer(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	if ip == nil {
		return false
	}
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || cgnat.Contains(ip)
}

// remoteSet : les raccourcis accessibles depuis le téléphone.
func (b *Bridge) remoteSet() map[string]bool {
	remote := map[string]bool{}
	for _, sc := range b.app.store.List() {
		if sc.Remote {
			remote[sc.ID] = true
		}
	}
	return remote
}

func (b *Bridge) knownShortcuts() map[string]bool {
	known := map[string]bool{}
	for _, sc := range b.app.store.List() {
		known[sc.ID] = true
	}
	return known
}

// deviceOf : l'appareil qui fait la demande ("" pour une ancienne télécommande).
func deviceOf(r *http.Request) string {
	id := strings.ToLower(strings.TrimSpace(r.Header.Get("X-Declic-Device")))
	if deviceIDPattern.MatchString(id) {
		return id
	}
	return ""
}

// deviceEntry : les réglages d'une page sur un appareil, créés au besoin à
// partir de ceux communs aux appareils.
func deviceEntry(p *LauncherPage, dev string) *DeviceLayout {
	if p.Devices == nil {
		p.Devices = map[string]*DeviceLayout{}
	}
	d := p.Devices[dev]
	if d == nil {
		d = &DeviceLayout{Cols: p.PhoneCols, Sizes: maps.Clone(p.PhoneSizes)}
		p.Devices[dev] = d
	}
	return d
}

// pageOnDevice : la page s'affiche-t-elle sur cet appareil ?
func pageOnDevice(p LauncherPage, dev string) bool {
	if p.Where == "pc" {
		return false
	}
	if strings.HasPrefix(p.Where, "dev:") && p.Where != "dev:"+dev {
		return false
	}
	if d := p.Devices[dev]; dev != "" && d != nil && d.Hidden {
		return false
	}
	return true
}

type deviceView struct {
	Items          []string
	Cols, ColsLand int
	Sizes          map[string]string
	Own            bool
	Full           string
	Idle           int
}

// mobileView : la page telle qu'un appareil la montre.
func mobileView(p LauncherPage, dev string) deviceView {
	v := deviceView{Items: phoneItems(p), Cols: p.PhoneCols, Sizes: p.PhoneSizes, Full: p.Full, Idle: p.Idle,
		Own: p.PhoneOwn || p.Where == "phone" || strings.HasPrefix(p.Where, "dev:")}
	if d := p.Devices[dev]; dev != "" && d != nil {
		if d.Own && d.Items != nil {
			v.Items, v.Own = d.Items, true
		}
		v.Cols, v.ColsLand, v.Sizes = d.Cols, d.ColsLand, d.Sizes
		if d.Full != nil {
			v.Full = *d.Full
		}
		if d.Idle != nil {
			v.Idle = *d.Idle
		}
	}
	return v
}

// forgetDevice retire les pages et réglages propres à un appareil oublié.
func forgetDevice(pages []LauncherPage, id string) []LauncherPage {
	out := []LauncherPage{}
	for _, p := range pages {
		if p.Where == "dev:"+id {
			continue
		}
		if p.Devices[id] != nil {
			p.Devices = maps.Clone(p.Devices)
			delete(p.Devices, id)
		}
		out = append(out, p)
	}
	return out
}

// registerDevice note un appareil (nom, type, dernière connexion).
func (a *App) registerDevice(d RemoteDevice) RemoteDevice {
	d.Name = strings.TrimSpace(d.Name)
	if r := []rune(d.Name); len(r) > 40 {
		d.Name = string(r[:40])
	}
	if d.Kind != "tablet" {
		d.Kind = "phone"
	}
	d.Seen = time.Now().Unix()
	for _, x := range a.store.Config().Devices { // déjà connu, vu récemment : rien à écrire
		if x.ID == d.ID && x.Kind == d.Kind && d.Seen-x.Seen < 600 {
			return x
		}
	}
	out := d
	_ = a.store.UpdateConfig(func(c *Config) {
		for i := range c.Devices {
			if c.Devices[i].ID == d.ID {
				if c.Devices[i].Name != "" {
					d.Name = c.Devices[i].Name // renommé sur le PC : on garde
				}
				c.Devices[i] = d
				out = d
				return
			}
		}
		if d.Name == "" {
			d.Name = map[string]string{"tablet": T("Tablette"), "phone": T("Téléphone")}[d.Kind]
		}
		c.Devices = append(c.Devices, d)
		if len(c.Devices) > 20 { // le plus ancien s'en va
			sort.Slice(c.Devices, func(i, j int) bool { return c.Devices[i].Seen > c.Devices[j].Seen })
			c.Devices = c.Devices[:20]
		}
		out = d
	})
	return out
}

// phoneItems : les éléments d'une page tels que le téléphone les montre.
func phoneItems(p LauncherPage) []string {
	if p.PhoneOwn && p.PhoneItems != nil {
		return p.PhoneItems
	}
	return p.Items
}

// mergeVisible remplace, dans l'ordre d'origine, les éléments visibles par
// la nouvelle liste ; les autres gardent leur place, les nouveaux vont à la fin.
func mergeVisible(orig, newVisible []string, visible func(string) bool) []string {
	out := []string{}
	next := 0
	for _, id := range orig {
		if !visible(id) {
			out = append(out, id)
			continue
		}
		if next < len(newVisible) {
			out = append(out, newVisible[next])
			next++
		}
	}
	return append(out, newVisible[next:]...)
}

var hookCalls sync.Map // secret → []int64 (derniers appels)

// hookExists : une automatisation active a bien cette adresse. À vérifier avant
// de compter les appels, sinon n'importe quelle adresse inventée resterait en mémoire.
func (b *Bridge) hookExists(id string) bool {
	for _, sc := range b.app.store.List() {
		for _, t := range sc.Triggers {
			if t.Type == "webhook" && !t.Disabled && subtleEq(t.Match, id) {
				return true
			}
		}
	}
	return false
}

// hookAllowed : 30 appels par minute au plus pour une même adresse.
func hookAllowed(id string) bool {
	now := time.Now().UnixMilli()
	v, _ := hookCalls.LoadOrStore(id, &hookWindow{})
	hw := v.(*hookWindow)
	hw.mu.Lock()
	defer hw.mu.Unlock()
	keep := hw.at[:0]
	for _, t := range hw.at {
		if now-t < 60000 {
			keep = append(keep, t)
		}
	}
	hw.at = keep
	if len(hw.at) >= 30 {
		return false
	}
	hw.at = append(hw.at, now)
	return true
}

type hookWindow struct {
	mu sync.Mutex
	at []int64
}

func subtleEq(a, b string) bool {
	return len(a) == len(b) && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// noFraming : aucune page de Declic ne peut être affichée dans un cadre d'un
// autre site (sinon un site piégé pourrait la cacher et détourner les clics).
func noFraming(w http.ResponseWriter) {
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")
}

// markFromInternet pose sur un fichier reçu d'un autre appareil la marque
// « provient d'Internet » de Windows : à l'ouverture d'un programme reçu,
// SmartScreen et Office avertissent comme pour un téléchargement.
func markFromInternet(p string) {
	if runtime.GOOS != "windows" {
		return
	}
	_ = os.WriteFile(p+":Zone.Identifier", []byte("[ZoneTransfer]\r\nZoneId=3\r\n"), 0o644)
}
