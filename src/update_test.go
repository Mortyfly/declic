package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fakeGitHub(t *testing.T, exe []byte, sum string, rels []map[string]any) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fix := func(m map[string]any) map[string]any {
			m["assets"] = []map[string]any{
				{"name": "Declic.exe", "browser_download_url": srv.URL + "/dl/exe", "size": len(exe)},
				{"name": "Declic.exe.sha256", "browser_download_url": srv.URL + "/dl/sum", "size": 80},
			}
			return m
		}
		switch {
		case strings.HasSuffix(r.URL.Path, "/releases/latest"):
			for _, m := range rels {
				if m["prerelease"] != true {
					_ = json.NewEncoder(w).Encode(fix(m))
					return
				}
			}
			http.NotFound(w, r)
		case strings.HasSuffix(r.URL.Path, "/releases"):
			out := []map[string]any{}
			for _, m := range rels {
				out = append(out, fix(m))
			}
			_ = json.NewEncoder(w).Encode(out)
		case r.URL.Path == "/dl/exe":
			_, _ = w.Write(exe)
		case r.URL.Path == "/dl/sum":
			_, _ = w.Write([]byte(sum + "  Declic.exe\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	return srv
}

func withRepo(t *testing.T, api string, beta bool) {
	oldAPI, oldRepo, oldBeta := githubAPI, updateRepo, betaUpdates
	githubAPI, updateRepo, betaUpdates = api, "moi/declic", func() bool { return beta }
	t.Cleanup(func() { githubAPI, updateRepo, betaUpdates = oldAPI, oldRepo, oldBeta })
}

func TestOneClickUpdate(t *testing.T) {
	newExe := append([]byte("MZ"), []byte(strings.Repeat("nouvelle version ", 100))...)
	h := sha256.Sum256(newExe)
	srv := fakeGitHub(t, newExe, hex.EncodeToString(h[:]), []map[string]any{{"tag_name": "v99.0.0", "body": "Nouveautés"}})
	defer srv.Close()
	withRepo(t, srv.URL, false)

	dir := t.TempDir()
	exe := filepath.Join(dir, "Declic.exe")
	_ = os.WriteFile(exe, []byte("MZ ancienne"), 0o755)

	u, err := checkUpdate(context.Background())
	if err != nil || !u.Available || u.Version != "99.0.0" || !u.OneClick || u.Notes != "Nouveautés" {
		t.Fatalf("checkUpdate = %+v, %v", u, err)
	}
	p, ver, err := installUpdate(context.Background(), exe)
	if err != nil || p != exe || ver != "99.0.0" {
		t.Fatalf("installUpdate = %q %q %v", p, ver, err)
	}
	if b, _ := os.ReadFile(exe); string(b) != string(newExe) {
		t.Fatal("le nouvel exe n'est pas en place")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "Declic.old.exe")); string(b) != "MZ ancienne" {
		t.Fatal("l'ancien exe n'est pas gardé")
	}
	rollbackUpdate(exe)
	if b, _ := os.ReadFile(exe); string(b) != "MZ ancienne" {
		t.Fatal("le retour arrière n'a pas remis l'ancien exe")
	}
	cleanupOldExe(exe)
	if _, err := os.Stat(filepath.Join(dir, "Declic.failed.exe")); !os.IsNotExist(err) {
		t.Fatal("les restes de la mise à jour ne sont pas nettoyés")
	}
}

func TestUpdateRejectsBadChecksum(t *testing.T) {
	newExe := []byte("MZ pirate")
	srv := fakeGitHub(t, newExe, strings.Repeat("ab", 32), []map[string]any{{"tag_name": "v99.0.0"}})
	defer srv.Close()
	withRepo(t, srv.URL, false)
	dir := t.TempDir()
	exe := filepath.Join(dir, "Declic.exe")
	_ = os.WriteFile(exe, []byte("MZ ancienne"), 0o755)
	if _, _, err := installUpdate(context.Background(), exe); err == nil || !strings.Contains(err.Error(), "empreinte") {
		t.Fatalf("erreur attendue sur l'empreinte, obtenu %v", err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "MZ ancienne" {
		t.Fatal("l'exe a été modifié malgré une empreinte fausse")
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("fichiers laissés : %v", entries)
	}
}

func TestUpdateBetaChannel(t *testing.T) {
	rels := []map[string]any{{"tag_name": "v99.1.0", "prerelease": true}, {"tag_name": "v99.0.0"}, {"tag_name": "v99.2.0", "draft": true}}
	srv := fakeGitHub(t, []byte("MZ"), strings.Repeat("0", 64), rels)
	defer srv.Close()
	withRepo(t, srv.URL, false)
	if r, err := latestRelease(context.Background()); err != nil || r.Tag != "v99.0.0" {
		t.Fatalf("stable : %q %v", r.Tag, err)
	}
	betaUpdates = func() bool { return true }
	if r, err := latestRelease(context.Background()); err != nil || r.Tag != "v99.1.0" {
		t.Fatalf("bêta : %q %v", r.Tag, err)
	}
}

func TestUpdateAlreadyCurrent(t *testing.T) {
	srv := fakeGitHub(t, []byte("MZ"), strings.Repeat("0", 64), []map[string]any{{"tag_name": "v" + version}})
	defer srv.Close()
	withRepo(t, srv.URL, false)
	if _, _, err := installUpdate(context.Background(), filepath.Join(t.TempDir(), "Declic.exe")); err == nil || !strings.Contains(err.Error(), "à jour") {
		t.Fatalf("attendu « déjà à jour », obtenu %v", err)
	}
}

func TestAccentStyle(t *testing.T) {
	if s := accentStyle(); s != "" && !strings.Contains(s, "--sys-accent:#") {
		t.Fatalf("style d'accent inattendu : %q", s)
	}
	b, _ := webFS.ReadFile("web/icons.svg")
	for _, g := range glyphs {
		if !strings.Contains(string(b), `id="g-`+g.Key+`"`) {
			t.Errorf("icône iPhone manquante pour %q", g.Key)
		}
	}
}

func TestOutboxSharedAndRecovered(t *testing.T) {
	dir := t.TempDir()
	a := NewOutbox(dir)
	f := filepath.Join(t.TempDir(), "photo.png")
	_ = os.WriteFile(f, []byte("png"), 0o644)
	if _, err := a.AddFile(f); err != nil {
		t.Fatal(err)
	}
	// Un second processus Declic sur les mêmes données : rien ne doit se perdre.
	b := NewOutbox(dir)
	b.AddText("depuis b")
	a.AddText("depuis a")
	if n := len(a.List()); n != 3 {
		t.Fatalf("a voit %d envois, 3 attendus", n)
	}
	if n := len(NewOutbox(dir).List()); n != 3 {
		t.Fatalf("index : %d envois, 3 attendus", n)
	}
	// Index perdu : les fichiers encore là reviennent.
	_ = os.Remove(filepath.Join(dir, "envois", "index.json"))
	c := NewOutbox(dir)
	if l := c.List(); len(l) != 1 || l[0].Name != "photo.png" {
		t.Fatalf("récupération : %+v", l)
	}
	if n := c.Clear(); n != 1 || len(c.List()) != 0 || len(NewOutbox(dir).List()) != 0 {
		t.Fatalf("Clear : %d", n)
	}
}
