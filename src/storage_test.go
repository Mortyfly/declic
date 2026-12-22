package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
)

func testStore(t *testing.T, dir string) *Store {
	t.Helper()
	s, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestDeepCopy(t *testing.T) {
	menu := &Shortcut{ID: "a", Triggers: []Trigger{{Type: "time", Time: "8:00"}}, Actions: []Action{{Type: "text", Params: map[string]string{"text": "un"}}},
		States: &StateButton{States: []BtnState{{ID: "x"}}}}
	c := deepCopy(menu)
	if !reflect.DeepEqual(menu, c) {
		t.Fatal("copie différente")
	}
	c.Triggers[0].Time, c.Actions[0].Params["text"], c.States.States[0].ID = "9:00", "deux", "y"
	if menu.Triggers[0].Time != "8:00" || menu.Actions[0].Params["text"] != "un" || menu.States.States[0].ID != "x" {
		t.Fatal("la copie partage des données avec l'original")
	}
	cfg := Config{LauncherPages: []LauncherPage{{Items: []string{}, Sizes: map[string]string{"a": "w"}}}}
	d := deepCopy(cfg)
	d.LauncherPages[0].Sizes["a"] = "b"
	if cfg.LauncherPages[0].Sizes["a"] != "w" || d.LauncherPages[0].Items == nil || d.LauncherPages[0].PhoneItems != nil {
		t.Fatal("tables partagées, ou listes vides et absentes confondues")
	}
}

// Lire les réglages pendant qu'ils changent : « concurrent map read and map
// write » arrête tout le programme, sans rattrapage possible.
func TestConfigConcurrentUse(t *testing.T) {
	s := testStore(t, t.TempDir())
	sc := &Shortcut{Name: "Touche"}
	if err := s.Put(sc); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for g := range 4 {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for i := range 25 {
				_ = s.UpdateConfig(func(c *Config) {
					c.LauncherPages[0].Items = []string{sc.ID}
					c.LauncherPages[0].Sizes = map[string]string{sc.ID: strconv.Itoa(g + i)}
				})
			}
		}()
		go func() {
			defer wg.Done()
			for range 2000 {
				for _, p := range s.Config().LauncherPages {
					for k, v := range p.Sizes {
						_ = k + v
					}
				}
			}
		}()
	}
	wg.Wait()
}

func TestSetConfigAtKeepsOtherChanges(t *testing.T) {
	s := testStore(t, t.TempDir())
	c, rev := s.ConfigRev()
	_ = s.UpdateConfig(func(c *Config) { c.NotifyRuns = true })
	c.ClipMax = 42
	if ok, err := s.SetConfigAt(rev, c); ok || err != nil {
		t.Fatalf("des réglages périmés ne doivent pas écraser les nouveaux : %v %v", ok, err)
	}
	c, rev = s.ConfigRev()
	c.ClipMax = 42
	if ok, err := s.SetConfigAt(rev, c); !ok || err != nil || !s.Config().NotifyRuns || s.Config().ClipMax != 42 {
		t.Fatalf("enregistrement : %v %v", ok, err)
	}
}

// Une page vidée exprès pour le téléphone reste vide après un redémarrage.
func TestEmptyPhonePageSurvivesRestart(t *testing.T) {
	dir := t.TempDir()
	s := testStore(t, dir)
	sc := &Shortcut{Name: "Touche"}
	_ = s.Put(sc)
	_ = s.UpdateConfig(func(c *Config) {
		c.LauncherPages = []LauncherPage{{ID: "p", Name: "P", Items: []string{sc.ID}, PhoneOwn: true, PhoneItems: []string{}}}
	})
	p := testStore(t, dir).Config().LauncherPages[0]
	if !p.PhoneOwn || p.PhoneItems == nil || len(p.PhoneItems) != 0 {
		t.Fatalf("page du téléphone : %#v", p.PhoneItems)
	}
}

func TestCopiesAndRecovery(t *testing.T) {
	dir := t.TempDir()
	s := testStore(t, dir)
	keep, later := &Shortcut{Name: "Gardé", Installed: nil}, &Shortcut{Name: "Ajouté après"}
	_ = s.Put(keep)
	token := s.Config().Token

	// Relancé : la première modification du jour copie d'abord l'état du disque.
	_ = os.RemoveAll(filepath.Join(dir, "copies"))
	s = testStore(t, dir)
	n := len(s.List())
	keep.Name = "Renommé"
	_ = s.Put(keep)
	_ = s.Put(later)
	copies := s.Copies()
	if len(copies) != 1 || copies[0].Shortcuts != n {
		t.Fatalf("copies : %+v", copies)
	}

	// Retour à la copie : le nom revient, l'ajout part à la corbeille, l'état
	// d'avant le retour est gardé lui aussi, et le téléphone reste relié.
	removed, err := s.RestoreCopy(copies[0].ID)
	if err != nil || len(removed) != 1 || removed[0].ID != later.ID {
		t.Fatalf("retour : %v %v", removed, err)
	}
	if sc, ok := s.Get(keep.ID); !ok || sc.Name != "Gardé" {
		t.Fatalf("raccourci : %+v", sc)
	}
	if tr := s.Trash(); len(tr) != 1 {
		t.Fatalf("corbeille : %+v", tr)
	}
	if s.Config().Token != token || len(s.Copies()) != 2 {
		t.Fatalf("jeton ou copies : %d", len(s.Copies()))
	}
	for _, id := range []string{"../config", "copie-2020-01-01", ""} {
		if _, err := s.RestoreCopy(id); err == nil {
			t.Fatalf("copie %q acceptée", id)
		}
	}

	// Fichiers tronqués (coupure de courant) : repris depuis la dernière copie.
	for _, f := range []string{"shortcuts.json", "config.json"} {
		b, _ := os.ReadFile(filepath.Join(dir, f))
		if err := os.WriteFile(filepath.Join(dir, f), b[:len(b)/2], 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s = testStore(t, dir)
	if _, ok := s.Get(keep.ID); !ok || s.Config().Token != token || len(s.Warnings) != 2 {
		t.Fatalf("reprise : jeton gardé %v, avertissements %q", s.Config().Token == token, s.Warnings)
	}
	for _, w := range s.Warnings {
		if !strings.Contains(w, "/20") {
			t.Fatalf("l'avertissement doit donner la date de la copie : %q", w)
		}
	}
}

// Un fichier abîmé est mis de côté : le prochain enregistrement ne l'efface pas.
func TestDamagedFileKeptAside(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "connexions.json")
	if err := loadJSON(p, &struct{}{}); err != nil {
		t.Fatalf("premier lancement : %v", err)
	}
	broken := `{"obs":{"enabled":true,"sett`
	_ = os.WriteFile(p, []byte(broken), 0o600)
	ps := NewPlugins(dir, nil)
	if ps.conf == nil || len(ps.conf) != 0 {
		t.Fatalf("connexions : %v", ps.conf)
	}
	l, _ := filepath.Glob(p + ".abime-*")
	if len(l) != 1 {
		t.Fatalf("fichier mis de côté : %v", l)
	}
	if b, _ := os.ReadFile(l[0]); string(b) != broken {
		t.Fatalf("contenu perdu : %q", b)
	}
}

func TestCreateUniqueSameName(t *testing.T) {
	dir := t.TempDir()
	var wg sync.WaitGroup
	for range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			f, err := createUnique(dir, "photo.jpg", 0o644)
			if err != nil {
				t.Error(err)
				return
			}
			_ = f.Close()
		}()
	}
	wg.Wait()
	if l, _ := os.ReadDir(dir); len(l) != 12 {
		t.Fatalf("%d fichiers pour 12 envois", len(l))
	}
}
