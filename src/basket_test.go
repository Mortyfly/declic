//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBasket(t *testing.T) {
	app, p := setup(t)
	dir := t.TempDir()
	f := filepath.Join(dir, "a.txt")
	_ = os.WriteFile(f, []byte("x"), 0o644)
	if p.BasketOn {
		t.Error("le bac s'affiche sans avoir été demandé")
	}
	_ = app.store.UpdateConfig(func(c *Config) { c.Basket = true })
	app.applyBasket()
	if !p.BasketOn {
		t.Fatal("languette absente")
	}
	p.Basket.Files([]string{f, f, filepath.Join(dir, "absent")})
	p.Basket.Text("deux\nlignes")
	p.Basket.Image([]byte("png"), `..\..\ma:photo.png`)
	b := app.engine.basket
	it := b.items()
	if len(it) != 3 || p.BasketN != 3 {
		t.Fatalf("%+v (compteur %d)", it, p.BasketN)
	}
	if filepath.Base(it[2].Path) != "ma_photo.png" || filepath.Dir(it[2].Path) != filepath.Join(app.store.dir, "bac") {
		t.Errorf("image : %s", it[2].Path)
	}
	if r := run1(t, app, "", act("basket", "kind", "file")); r.Result != f+"\n"+it[2].Path {
		t.Errorf("fichiers : %q", r.Result)
	}
	if again := newBasket(app.store.dir); len(again.items()) != 3 {
		t.Error("le bac ne survit pas au redémarrage")
	}
	if r := run1(t, app, "", act("basket", "op", "take", "kind", "text")); r.Result != "deux\nlignes" || len(b.items()) != 0 {
		t.Errorf("reprise : %q", r.Result)
	}
	if _, err := os.Stat(f); err != nil {
		t.Error("vider le bac a supprimé un fichier")
	}
	_ = p.ClipboardSetSecret("mdp")
	if _, err := app.basketFromClipboard(); err == nil {
		t.Error("un mot de passe est entré dans le bac")
	}
}
