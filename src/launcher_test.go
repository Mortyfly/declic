//go:build !windows

package main

import (
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

// lnkBytes fabrique un petit raccourci Windows avec une cible locale.
func lnkBytes(target string) []byte {
	b := make([]byte, 0x4C)
	binary.LittleEndian.PutUint32(b, 0x4C)
	binary.LittleEndian.PutUint32(b[0x14:], 0x2|0x80) // HasLinkInfo | IsUnicode
	li := make([]byte, 0x1C)
	path := append([]byte(target), 0)
	suffix := []byte{0}
	binary.LittleEndian.PutUint32(li[4:], 0x1C)                      // taille de l'en-tête
	binary.LittleEndian.PutUint32(li[8:], 1)                         // VolumeIDAndLocalBasePath
	binary.LittleEndian.PutUint32(li[0x0C:], 0x1C)                   // VolumeID (non lu)
	binary.LittleEndian.PutUint32(li[0x10:], 0x1C)                   // LocalBasePath
	binary.LittleEndian.PutUint32(li[0x18:], uint32(0x1C+len(path))) // CommonPathSuffix
	li = append(li, path...)
	li = append(li, suffix...)
	binary.LittleEndian.PutUint32(li[0:], uint32(len(li)))
	return append(b, li...)
}

func TestLnkIcon(t *testing.T) {
	b := lnkBytes(`C:\Riot Games\Riot Client\RiotClientServices.exe`)
	binary.LittleEndian.PutUint32(b[0x14:], 0x2|0x80|0x40) // + HasIconLocation
	icon := `C:\ProgramData\Riot Games\Metadata\valorant.live\valorant.live.ico,0`
	u := utf16.Encode([]rune(icon))
	b = binary.LittleEndian.AppendUint16(b, uint16(len(u)))
	for _, c := range u {
		b = binary.LittleEndian.AppendUint16(b, c)
	}
	target, ic := parseLnkFull(b)
	if target != `C:\Riot Games\Riot Client\RiotClientServices.exe` || ic != `C:\ProgramData\Riot Games\Metadata\valorant.live\valorant.live.ico` {
		t.Fatalf("cible %q icône %q", target, ic)
	}
	src := iconSources(AppEntry{Target: `C:\Start\VALORANT.lnk`, Exe: target, Icon: ic})
	if len(src) != 3 || src[0] != ic {
		t.Fatalf("ordre des icônes : %v", src)
	}
}

func TestLnkTarget(t *testing.T) {
	parseLnk := func(b []byte) string { s, _ := parseLnkFull(b); return s }
	if got := parseLnk(lnkBytes(`C:\Program Files\Appli\appli.exe`)); got != `C:\Program Files\Appli\appli.exe` {
		t.Fatalf("cible : %q", got)
	}
	if parseLnk([]byte("pas un raccourci")) != "" || parseLnk(nil) != "" {
		t.Fatal("un fichier quelconque n'a pas de cible")
	}
	// Tronqué : pas de plantage.
	b := lnkBytes(`C:\x.exe`)
	for i := 0; i < len(b); i += 7 {
		_ = parseLnk(b[:i])
	}
}

func launcherApp(t *testing.T) (*App, *otherPlatform) {
	app, p := setup(t)
	// Pas de dossiers de l'utilisateur dans les tests : seulement ceux choisis.
	p.Folders = map[string]string{"desktop": "", "documents": "", "downloads": "", "pictures": "", "videos": "", "music": ""}
	app.launcher = NewLauncher(app)
	p.AppList = []AppEntry{
		{Name: "Visual Studio Code", Target: `C:\Start\Visual Studio Code.lnk`, Exe: `C:\VSCode\Code.exe`},
		{Name: "Calculatrice", Target: `shell:AppsFolder\Microsoft.WindowsCalculator_8wekyb3d8bbwe!App`, Store: true},
		{Name: "Uninstall Code", Target: `C:\Start\Uninstall.lnk`},
	}
	app.launcher.refreshApps()
	return app, p
}

func firstOf(items []*LItem, kind string) *LItem {
	for _, it := range items {
		if it.Kind == kind {
			return it
		}
	}
	return nil
}

func TestLauncherSearchKinds(t *testing.T) {
	app, _ := launcherApp(t)
	l := app.launcher
	c := app.store.Config()
	c.LauncherNoFiles = true
	_ = app.store.SetConfig(c)

	// Initiales : « vsc » → Visual Studio Code, avant le désinstalleur.
	res := l.Search("vsc")
	if len(res) == 0 || res[0].Title != "Visual Studio Code" {
		t.Fatalf("initiales : %+v", res)
	}
	res = l.Search("code")
	if res[0].Title != "Visual Studio Code" {
		t.Fatalf("le désinstalleur passe devant : %s", res[0].Title)
	}
	app1 := firstOf(res, "app")
	ids := map[string]bool{}
	for _, a := range app1.Actions {
		ids[a.ID] = true
	}
	if !ids["admin"] || !ids["location"] || !ids["menu"] {
		t.Fatalf("actions d'une appli : %+v", app1.Actions)
	}
	// Appli du Store : pas d'administrateur.
	calc := firstOf(l.Search("calculatrice"), "app")
	for _, a := range calc.Actions {
		if a.ID == "admin" {
			t.Fatal("administrateur proposé pour une appli du Store")
		}
	}
	// Calcul à la française et conversions.
	if it := firstOf(l.Search("12*4,5"), "calc"); it == nil || it.Title != "54" {
		t.Fatalf("calcul : %+v", it)
	}
	if it := firstOf(l.Search("(2+3)^2"), "calc"); it == nil || it.Title != "25" {
		t.Fatalf("calcul avec puissance : %+v", it)
	}
	if it := firstOf(l.Search("10 km en miles"), "calc"); it == nil || !strings.HasPrefix(it.Title, "6,213712") {
		t.Fatalf("conversion : %+v", it)
	}
	if it := firstOf(l.Search("100 f en c"), "calc"); it == nil || !strings.HasPrefix(it.Title, "37,77") {
		t.Fatalf("température : %+v", it)
	}
	if firstOf(l.Search("2026"), "calc") != nil {
		t.Fatal("un nombre seul n'est pas un calcul")
	}
	// Commandes et réglages de Windows, en français ou en anglais.
	if it := firstOf(l.Search("verrou"), "cmd"); it == nil || it.ID != "cmd:lock" {
		t.Fatalf("commande : %+v", it)
	}
	if it := firstOf(l.Search("bluetooth"), "setting"); it == nil || it.target != "ms-settings:bluetooth" {
		t.Fatalf("réglage : %+v", it)
	}
	if it := firstOf(l.Search("dark mode"), "setting"); it == nil {
		t.Fatal("mots-clés anglais")
	}
	// Web : toujours en dernier ; préfixes.
	res = l.Search("recette crêpes")
	if last := res[len(res)-1]; last.Kind != "web" || !strings.Contains(last.target, "google.com/search?q=recette") {
		t.Fatalf("recherche web : %+v", last)
	}
	if it := l.Search("yt lofi")[0]; it.Kind != "web" || !strings.Contains(it.target, "youtube.com") || !strings.Contains(it.Title, "YouTube") {
		t.Fatalf("préfixe yt : %+v", it)
	}
	if it := firstOf(l.Search("github.com"), "web"); it == nil || it.target != "https://github.com" {
		t.Fatalf("adresse : %+v", it)
	}
	// Raccourcis Declic.
	sc := app.store.List()[0]
	if it := firstOf(l.Search(sc.Name), "shortcut"); it == nil || it.target != sc.ID {
		t.Fatalf("raccourci %q introuvable", sc.Name)
	}
}

func TestLauncherFilesAndActions(t *testing.T) {
	app, p := launcherApp(t)
	for _, k := range []string{"OneDrive", "OneDriveConsumer", "OneDriveCommercial"} {
		t.Setenv(k, "") // pas les vrais dossiers du PC qui teste
	}
	root := t.TempDir()
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(filepath.Join(root, "Factures", "2026"), 0o755))
	must(os.MkdirAll(filepath.Join(root, "node_modules", "lib"), 0o755))
	must(os.MkdirAll(filepath.Join(root, ".git"), 0o755))
	must(os.WriteFile(filepath.Join(root, "Factures", "2026", "Facture EDF mars.pdf"), []byte("x"), 0o644))
	must(os.WriteFile(filepath.Join(root, "node_modules", "lib", "facture.js"), []byte("x"), 0o644))
	must(os.WriteFile(filepath.Join(root, ".git", "facture-config"), []byte("x"), 0o644))
	must(os.WriteFile(filepath.Join(root, "notes.txt"), []byte("x"), 0o644))
	c := app.store.Config()
	c.LauncherFolders = []string{filepath.Join(root, "Factures"), root, root + "/", filepath.Join(root, "absent")} // le premier est dans le second
	_ = app.store.SetConfig(c)
	if r := app.launcher.roots(); len(r) != 2 {
		t.Fatalf("dossiers : %v", r)
	}
	app.launcher.reindex()
	if n := len(app.launcher.Search("f mars")); n != 1 {
		t.Fatalf("fichier compté %d fois (dossier inclus dans un autre)", n)
	}
	// Dossier exclu.
	c = app.store.Config()
	c.LauncherExclude = []string{filepath.Join(root, "Factures", "2026")}
	_ = app.store.SetConfig(c)
	app.launcher.reindex()
	if len(app.launcher.Search("f mars")) != 0 {
		t.Fatal("dossier exclu indexé")
	}
	c.LauncherExclude = nil
	_ = app.store.SetConfig(c)
	app.launcher.reindex()

	res := app.launcher.Search("facture edf")
	f := firstOf(res, "file")
	if f == nil || filepath.Base(f.target) != "Facture EDF mars.pdf" || f.Sub == "" {
		t.Fatalf("fichier introuvable : %+v", res)
	}
	for _, it := range app.launcher.Search("f facture") {
		if strings.Contains(it.target, "node_modules") || strings.Contains(it.target, ".git") {
			t.Fatalf("dossier technique indexé : %s", it.target)
		}
		if it.Kind != "file" && it.Kind != "folder" {
			t.Fatalf("« f » ne doit donner que des fichiers : %s", it.Kind)
		}
	}
	if firstOf(app.launcher.Search("factures"), "folder") == nil {
		t.Fatal("dossier introuvable")
	}

	// Un raccourci Declic du clic droit sur les PDF apparaît dans les actions.
	sc := app.store.List()[0]
	sc.Menu = &FileMenu{Types: "pdf"}
	if err := app.store.Put(sc); err != nil {
		t.Fatal(err)
	}
	api := http.NewServeMux()
	app.launcher.routes(api)
	rr := httptest.NewRecorder()
	api.ServeHTTP(rr, httptest.NewRequest("GET", "/api/launcher/search?q=facture+edf", nil))
	var body struct{ Items []*LItem }
	_ = json.Unmarshal(rr.Body.Bytes(), &body)
	fi := firstOf(body.Items, "file")
	found, lastMenu := false, false
	for i, a := range fi.Actions {
		if a.ID == "sc:"+sc.ID {
			found = true
		}
		lastMenu = a.ID == "menu" && i == len(fi.Actions)-1
	}
	if !found || !lastMenu {
		t.Fatalf("actions du fichier : %+v", fi.Actions)
	}

	run := func(id, action string) string {
		rr := httptest.NewRecorder()
		b, _ := json.Marshal(map[string]string{"id": id, "action": action})
		api.ServeHTTP(rr, httptest.NewRequest("POST", "/api/launcher/run", strings.NewReader(string(b))))
		if rr.Code != 200 {
			t.Fatalf("%s %s : %d %s", id, action, rr.Code, rr.Body)
		}
		return rr.Body.String()
	}
	pdf := filepath.Join(root, "Factures", "2026", "Facture EDF mars.pdf")
	run(fi.ID, "location")
	run(fi.ID, "copypath")
	if got, _ := p.ClipboardGet(); got != pdf {
		t.Fatalf("chemin copié : %q", got)
	}
	run(fi.ID, "copyfile")
	if len(p.Files) != 1 || p.Files[0] != pdf {
		t.Fatalf("fichier copié : %v", p.Files)
	}
	run(fi.ID, "openwith")
	appIt := firstOf(app.launcher.Search("visual"), "app")
	run(appIt.ID, "admin")
	run(appIt.ID, "location")
	ev := strings.Join(p.Events, "\n")
	for _, want := range []string{"révéler " + pdf, "verbe openas " + pdf, `ouvrir (admin) "C:\\Start\\Visual Studio Code.lnk"`, `révéler C:\VSCode\Code.exe`} {
		if !strings.Contains(ev, want) {
			t.Errorf("événement manquant %q dans\n%s", want, ev)
		}
	}
	// Menu clic droit de Windows.
	rr = httptest.NewRecorder()
	api.ServeHTTP(rr, httptest.NewRequest("POST", "/api/launcher/menu", strings.NewReader(`{"id":`+jsonStr(fi.ID)+`,"x":40,"y":120}`)))
	if rr.Code != 200 || !strings.Contains(strings.Join(p.Events, "\n"), "menu clic droit "+pdf+" (40, 120)") {
		t.Fatalf("menu : %d %s", rr.Code, rr.Body)
	}
	// Une appli souvent lancée remonte.
	run(appIt.ID, "open")
	if app.launcher.useBoost(appIt.ID) <= 0 {
		t.Fatal("utilisation non comptée")
	}
	// Résultat inconnu.
	rr = httptest.NewRecorder()
	api.ServeHTTP(rr, httptest.NewRequest("POST", "/api/launcher/run", strings.NewReader(`{"id":"file:/nulle/part"}`)))
	if rr.Code != 400 {
		t.Fatalf("résultat inconnu accepté : %d", rr.Code)
	}
	// Commande qui demande confirmation côté page, exécutée ici directement.
	cmd := firstOf(app.launcher.Search("corbeille"), "cmd")
	run(cmd.ID, "open")
	if !strings.Contains(strings.Join(p.Events, "\n"), "vider corbeille") {
		t.Fatal("commande non exécutée")
	}
}

func jsonStr(s string) string { b, _ := json.Marshal(s); return string(b) }

func TestLauncherConfig(t *testing.T) {
	app, p := launcherApp(t)
	h := http.HandlerFunc(app.hConfig)
	put := func(body string) {
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, httptest.NewRequest("POST", "/api/config", strings.NewReader(body)))
		if rr.Code != 200 {
			t.Fatalf("%s : %d %s", body, rr.Code, rr.Body)
		}
	}
	put(`{"launcherFolders":["  /tmp/a  ", "", "/tmp/b"],"launcherWinKey":true}`)
	c := app.store.Config()
	if len(c.LauncherFolders) != 2 || c.LauncherFolders[0] != "/tmp/a" || !c.LauncherWinKey || !p.WinKey {
		t.Fatalf("réglages : %+v winkey=%v", c.LauncherFolders, p.WinKey)
	}
	put(`{"clipHistory":true}`) // un autre réglage ne touche pas aux dossiers
	if len(app.store.Config().LauncherFolders) != 2 {
		t.Fatal("dossiers perdus")
	}
	put(`{"launcherWinKey":false}`)
	if p.WinKey {
		t.Fatal("touche Windows toujours active")
	}
}

func TestLauncherRanking(t *testing.T) {
	app, _ := launcherApp(t)
	root := t.TempDir()
	for i := 0; i < 15; i++ {
		_ = os.WriteFile(filepath.Join(root, "wifi-capture-"+strings.Repeat("x", i)+".png"), []byte("x"), 0o644)
	}
	_ = os.WriteFile(filepath.Join(root, "wifi.png"), []byte("x"), 0o644)
	c := app.store.Config()
	c.LauncherFolders = []string{root}
	_ = app.store.SetConfig(c)
	app.launcher.reindex()

	res := app.launcher.Search("wifi")
	if res[0].Kind != "setting" || res[0].Title != "Wi-Fi" {
		t.Fatalf("le réglage Wi-Fi doit passer devant les fichiers : %s (%s)", res[0].Title, res[0].Kind)
	}
	files, web := 0, -1
	for i, it := range res {
		if it.Kind == "file" {
			files++
		}
		if it.Kind == "web" {
			web = i
		}
	}
	if files > 6 || web < 0 || len(res) > 20 {
		t.Fatalf("%d fichiers, web en position %d, %d résultats", files, web, len(res))
	}
	if n := len(app.launcher.Search("f wifi")); n < 16 {
		t.Fatalf("« f » doit montrer tous les fichiers : %d", n)
	}
	// Rien de pertinent : la recherche web d'abord.
	if res := app.launcher.Search("zqxjk"); res[0].Kind != "web" {
		t.Fatalf("web d'abord : %+v", res[0])
	}
	// « bluetooth » et « vsc » restent bons.
	if it := app.launcher.Search("bluetooth")[0]; it.Kind != "setting" {
		t.Fatalf("bluetooth : %s", it.Title)
	}
}
