//go:build !windows

package main

import (
	"archive/zip"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExportImport(t *testing.T) {
	app, p := setup(t)
	dl := t.TempDir()
	p.Folders = map[string]string{"downloads": dl, "desktop": dl}
	sc := &Shortcut{ID: "s1", Name: "Ménage", Hotkey: "ctrl+alt+m", Remote: true, Groups: []string{"Maison"},
		Triggers: []Trigger{{Type: "time", Time: "09:00"}},
		Actions:  []Action{act("run", "shell", "powershell", "script", "Get-Date"), act("file_trash", "paths", "x")}}
	_ = app.store.Put(sc)
	path, err := app.exportTo([]*Shortcut{sc}, sc.Name)
	if err != nil || filepath.Ext(path) != ".declic" {
		t.Fatal(path, err)
	}
	data, _ := os.ReadFile(path)
	if strings.Contains(string(data), "ctrl+alt+m") || strings.Contains(string(data), `"s1"`) {
		t.Fatal("identifiant ou raccourci clavier exporté")
	}
	list, err := parseShare(data)
	if err != nil {
		t.Fatal(err)
	}
	pv := previewImport(list)
	if len(pv) != 1 || len(pv[0].Risks) != 2 || pv[0].Triggers != 1 {
		t.Fatalf("%+v", pv)
	}
	added, err := app.importShortcuts(list)
	if err != nil || len(added) != 1 {
		t.Fatal(err)
	}
	got := added[0]
	if got.ID == "s1" || got.Remote || !got.Triggers[0].Disabled || got.Hotkey != "" || got.Groups[0] != "Maison" {
		t.Fatalf("%+v", got)
	}
	// fichier invalide / action inconnue
	if _, err := parseShare([]byte("bonjour")); err == nil {
		t.Fatal("fichier invalide accepté")
	}
	bad, _ := json.Marshal(shareFile{Declic: 1, Shortcuts: []*Shortcut{{Name: "X", Actions: []Action{{Type: "pirater"}}}}})
	if _, err := parseShare(bad); err == nil || !strings.Contains(err.Error(), "inconnue") {
		t.Fatal(err)
	}
}

func TestReportRedacted(t *testing.T) {
	app, p := setup(t)
	dl := t.TempDir()
	p.Folders = map[string]string{"desktop": dl}
	c := app.store.Config()
	c.NtfyTopic = "declic-secretsujet"
	_ = app.store.SetConfig(c)
	rr := editorReq(t, app, "POST", "/api/report", `{"note":"l'icône ne marche pas"}`)
	if rr.Code != 200 {
		t.Fatal(rr.Body)
	}
	var out map[string]string
	_ = json.Unmarshal(rr.Body.Bytes(), &out)
	z, err := zip.OpenReader(out["path"])
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	names := map[string]string{}
	for _, f := range z.File {
		rc, _ := f.Open()
		b := make([]byte, f.UncompressedSize64)
		_, _ = rc.Read(b)
		rc.Close()
		names[f.Name] = string(b)
	}
	if strings.Contains(names["config.json"], c.Token) || strings.Contains(names["config.json"], "secretsujet") {
		t.Fatal("jeton ou sujet ntfy dans le rapport")
	}
	if !strings.Contains(names["infos.txt"], "l'icône ne marche pas") {
		t.Fatal("note absente")
	}
}

func TestVersionsAndConnect(t *testing.T) {
	if !newerVersion("v0.5.0", "0.4.0") || newerVersion("0.4.0", "0.4.0") || newerVersion("0.3.9", "0.4.0") || !newerVersion("1.0", "0.9.9") {
		t.Fatal("comparaison de versions")
	}
	app, _ := setup(t)
	h := app.bridge.routes()
	tok := app.store.Config().Token
	rr := bridgeReq(t, h, "GET", "/k/"+tok+"/api/setup", "", "", nil)
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), "/k/"+tok) {
		t.Fatalf("%d %s", rr.Code, rr.Body)
	}
	rr = bridgeReq(t, h, "GET", "/k/"+tok+"/", "", "", nil)
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), "Déclic") {
		t.Fatalf("télécommande via l'adresse de connexion : %d", rr.Code)
	}
	if l := validIOSLinks([]IOSLink{{"A", "https://www.icloud.com/shortcuts/abc"}, {"B", "https://evil.com"}, {"", "https://www.icloud.com/shortcuts/x"}}); len(l) != 1 {
		t.Fatal(l)
	}
	if g := cleanGroups([]string{" Travail", "travail", "", "Maison"}); strings.Join(g, ",") != "Travail,Maison" {
		t.Fatal(g)
	}
}

func editorReq(t *testing.T, app *App, method, path, body string) *httptestRecorder {
	t.Helper()
	return doEditor(app, method, path, body)
}
