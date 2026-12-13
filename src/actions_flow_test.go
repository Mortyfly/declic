//go:build !windows

package main

import (
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func run1(t *testing.T, app *App, input string, acts ...Action) RunReport {
	t.Helper()
	return app.engine.Run(&Shortcut{ID: "t", Name: "T", Actions: acts}, input, "test")
}

func TestIfElseNested(t *testing.T) {
	app, _ := setup(t)
	acts := []Action{
		act("text", "text", "12"),
		act("if", "value", "{{résultat}}", "op", "gt", "compare", "10"),
		act("if", "value", "{{résultat}}", "op", "lt", "compare", "11"),
		act("text", "text", "entre 10 et 11"),
		act("else"),
		act("text", "text", "plus de 11"),
		act("endif"),
		act("else"),
		act("text", "text", "petit"),
		act("endif"),
	}
	if r := run1(t, app, "", acts...); !r.OK || r.Result != "plus de 11" {
		t.Fatalf("%+v", r)
	}
	acts[0] = act("text", "text", "3,5")
	if r := run1(t, app, "", acts...); r.Result != "petit" {
		t.Fatalf("%+v", r)
	}
}

func TestRepeatAndVars(t *testing.T) {
	app, _ := setup(t)
	r := run1(t, app, "",
		act("set_var", "name", "total", "value", "0"),
		act("repeat", "count", "4"),
		act("calc", "expr", "{{total}} + {{indice}}", "saveAs", "total"),
		act("endrepeat"),
		act("text", "text", "{{total}}"),
	)
	if !r.OK || r.Result != "10" {
		t.Fatalf("%+v", r)
	}
	r = run1(t, app, "",
		act("text", "text", "pomme\npoire\nkiwi"),
		act("repeat_each", "list", "{{résultat}}"),
		act("case", "text", "{{indice}}-{{élément}}", "mode", "upper"),
		act("append_var", "name", "liste", "value", "{{résultat}}"),
		act("endrepeat"),
		act("join", "list", "{{liste}}", "sep", "comma"),
	)
	if !r.OK || r.Result != "1-POMME, 2-POIRE, 3-KIWI" {
		t.Fatalf("%+v", r)
	}
	// le résultat de la répétition = résultats de chaque tour
	r = run1(t, app, "", act("repeat", "count", "3"), act("text", "text", "x{{indice}}"), act("endrepeat"))
	if r.Result != "x1\nx2\nx3" {
		t.Fatalf("%q", r.Result)
	}
	if r := run1(t, app, "", act("repeat", "count", "5000"), act("endrepeat")); r.OK {
		t.Fatal("limite de répétitions non appliquée")
	}
}

func TestMenuStopAndStructure(t *testing.T) {
	app, p := setup(t)
	menu := []Action{
		act("menu", "prompt", "Quoi ?"),
		act("menu_case", "label", "Café"),
		act("text", "text", "un café"),
		act("menu_case", "label", "Thé"),
		act("text", "text", "un thé"),
		act("stop", "text", "fini plus tôt"),
		act("text", "text", "jamais"),
		act("endmenu"),
		act("text", "text", "après le menu : {{résultat}}"),
	}
	p.Choice = "Café"
	if r := run1(t, app, "", menu...); r.Result != "après le menu : un café" {
		t.Fatalf("%+v", r)
	}
	r := run1(t, app, "thé", menu...) // depuis l'iPhone : le texte choisit
	if !r.OK || !r.Stopped || r.Result != "fini plus tôt" {
		t.Fatalf("%+v", r)
	}
	p.Choice = ""
	if r := run1(t, app, "", menu...); !r.Stopped {
		t.Fatal("annulation du menu non gérée")
	}
	// structures invalides
	for _, bad := range [][]Action{
		{act("if"), act("text", "text", "x")},
		{act("endif")},
		{act("repeat", "count", "2"), act("endif")},
		{act("menu"), act("endmenu")},
	} {
		if r := run1(t, app, "", bad...); r.OK {
			t.Fatalf("structure invalide acceptée : %v", bad)
		}
	}
	// bloc désactivé : sauté en entier
	if r := run1(t, app, "", act("text", "text", "a"), Action{Type: "repeat", Params: map[string]string{"count": "3"}, Disabled: true}, act("text", "text", "b"), act("endrepeat")); r.Result != "a" {
		t.Fatalf("%q", r.Result)
	}
	// erreur dans un bloc : numéro d'étape exact
	r = run1(t, app, "", act("if", "value", "x"), act("keys", "combo", "ctrl+zzz"), act("endif"))
	if r.OK || !strings.Contains(r.Error, "étape 2") {
		t.Fatalf("%+v", r)
	}
}

func TestCalcDateData(t *testing.T) {
	cases := map[string]string{"2+3*4": "14", "(2+3)*4": "20", "10/4": "2,5", "2^10": "1024", "-3+5": "2", "7 % 3": "1", "1,5 × 2": "3"}
	for e, want := range cases {
		v, err := evalExpr(e)
		if err != nil || formatNumber(v, -1, true) != want {
			t.Errorf("%s = %v %v", e, v, err)
		}
	}
	if _, err := evalExpr("1/0"); err == nil {
		t.Error("division par zéro acceptée")
	}
	if _, err := evalExpr("2+"); err == nil {
		t.Error("expression incomplète acceptée")
	}
	d := time.Date(2026, 10, 9, 8, 5, 0, 0, time.Local) // vendredi
	if got := formatDate(d, "jjjj jj mmmm aaaa à hh:mn"); got != "vendredi 09 octobre 2026 à 08:05" {
		t.Error(got)
	}
	if got := formatDate(addDuration(d, 1, "m"), "jj/mm/aaaa"); got != "09/11/2026" {
		t.Error(got)
	}
	if p, err := parseDate("25/12/2026 14:30", d); err != nil || p.Hour() != 14 || p.Day() != 25 {
		t.Error(p, err)
	}
	if p, _ := parseDate("demain", d); p.Day() != 10 {
		t.Error(p)
	}
	if v, err := jsonGet(`{"a":{"b":[{"c":"ok"},{"c":2}]}}`, "a.b.1.c"); v != "2" || err != nil {
		t.Error(v, err)
	}
	if v, _ := jsonGet(`{"l":["x","y"]}`, "l"); v != "x\ny" {
		t.Error(v)
	}
	if _, err := jsonGet(`{"a":1}`, "b"); err == nil {
		t.Error("clé absente acceptée")
	}
	if got := strings.Join(listOp([]string{"b", "é", "a", "a"}, "unique"), ","); got != "b,é,a" {
		t.Error(got)
	}
	if got := strings.Join(listOp([]string{"b", "é", "a"}, "sort_az"), ","); got != "a,b,é" {
		t.Error(got)
	}
	if got := strings.Join(listOp([]string{"10", "9", "100"}, "sort_num"), ","); got != "9,10,100" {
		t.Error(got)
	}
	if !evalCondition("15", "gt", "9,5") || evalCondition("abc", "gt", "1") || !evalCondition("Facture-12.pdf", "matches", `^facture-\d+`) {
		t.Error("conditions")
	}
	if !evalCondition("3", "equals", "3,0") {
		t.Error("égalité numérique")
	}
}

func writePNG(t *testing.T, p string, w, h int) {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.NRGBA{uint8(x), uint8(y), 100, 255})
		}
	}
	f, _ := os.Create(p)
	_ = png.Encode(f, img)
	f.Close()
}

func TestFileActions(t *testing.T) {
	app, _ := setup(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	_ = os.MkdirAll(filepath.Join(src, "sous"), 0o755)
	_ = os.WriteFile(filepath.Join(src, "a.pdf"), []byte("A"), 0o644)
	_ = os.WriteFile(filepath.Join(src, "b.txt"), []byte("B"), 0o644)
	_ = os.WriteFile(filepath.Join(src, "sous", "c.pdf"), []byte("C"), 0o644)
	dst := filepath.Join(dir, "dst")

	r := run1(t, app, "",
		act("list_folder", "folder", src, "pattern", "*.pdf", "recursive", "true"),
		act("file_copy", "paths", "{{résultat}}", "dest", dst, "mode", "copy"),
		act("count", "text", "{{résultat}}"),
	)
	if !r.OK || r.Result != "2" {
		t.Fatalf("%+v", r)
	}
	// recopie : jamais d'écrasement
	r = run1(t, app, "", act("file_copy", "paths", filepath.Join(src, "a.pdf"), "dest", dst))
	if !strings.HasSuffix(r.Result, "a (2).pdf") {
		t.Fatalf("%q", r.Result)
	}
	r = run1(t, app, "", act("file_rename", "path", filepath.Join(dst, "a.pdf"), "name", "Facture {{date}}"))
	if !r.OK || !strings.HasPrefix(filepath.Base(r.Result), "Facture ") || filepath.Ext(r.Result) != ".pdf" {
		t.Fatalf("%+v", r)
	}
	// zip puis extraction
	r = run1(t, app, "", act("zip", "paths", src), act("unzip", "path", "{{résultat}}", "dest", filepath.Join(dir, "x")))
	if !r.OK {
		t.Fatal(r.Error)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "x", "src", "sous", "c.pdf")); string(b) != "C" {
		t.Fatal("contenu de l'archive incorrect")
	}
	// déplacer puis Corbeille
	r = run1(t, app, "", act("file_copy", "paths", filepath.Join(src, "b.txt"), "dest", dst, "mode", "move"), act("file_trash", "paths", "{{résultat}}"))
	if !r.OK {
		t.Fatal(r.Error)
	}
	if _, err := os.Stat(filepath.Join(src, "b.txt")); !os.IsNotExist(err) {
		t.Fatal("non déplacé")
	}
	if _, err := os.Stat(filepath.Join(dst, "b.txt")); !os.IsNotExist(err) {
		t.Fatal("non mis à la Corbeille")
	}
	r = run1(t, app, "", act("file_info", "path", filepath.Join(dst, "a (2).pdf"), "what", "name_noext"))
	if r.Result != "a (2)" {
		t.Fatal(r.Result)
	}
	if r := run1(t, app, "", act("if", "value", filepath.Join(dst, "absent.pdf"), "op", "exists"), act("text", "text", "oui"), act("else"), act("text", "text", "non"), act("endif")); r.Result != "non" {
		t.Fatal(r.Result)
	}
}

func TestImageActions(t *testing.T) {
	app, _ := setup(t)
	dir := t.TempDir()
	p := filepath.Join(dir, "photo.png")
	writePNG(t, p, 400, 200)
	r := run1(t, app, "", act("image_resize", "path", p, "width", "100", "height", "100", "format", "same"))
	if !r.OK {
		t.Fatal(r.Error)
	}
	img, _, err := loadImage(r.Result)
	if err != nil || img.Bounds().Dx() != 100 || img.Bounds().Dy() != 50 {
		t.Fatalf("%v %v", img.Bounds(), err)
	}
	r = run1(t, app, "", act("image_convert", "path", p, "format", "jpeg"), act("image_rotate", "path", "{{résultat}}", "angle", "90"))
	if !r.OK || !strings.HasSuffix(r.Result, ".jpg") {
		t.Fatalf("%+v", r)
	}
	img, format, _ := loadImage(r.Result)
	if format != "jpeg" || img.Bounds().Dx() != 200 || img.Bounds().Dy() != 400 {
		t.Fatalf("%s %v", format, img.Bounds())
	}
	// pas d'agrandissement
	r = run1(t, app, "", act("image_resize", "path", p, "width", "4000", "height", "4000"))
	img, _, _ = loadImage(r.Result)
	if img.Bounds().Dx() != 400 {
		t.Fatal("image agrandie")
	}
}

func TestWeatherAndAskPhone(t *testing.T) {
	app, _, f := setupV3(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/v1/search") {
			_, _ = w.Write([]byte(`{"results":[{"name":"Lorient","latitude":47.75,"longitude":-3.37}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"current":{"temperature_2m":14.4,"weather_code":80,"wind_speed_10m":20},"daily":{"temperature_2m_max":[16.2],"temperature_2m_min":[10.8],"precipitation_probability_max":[70]}}`))
	}))
	defer srv.Close()
	weatherBase, geocodeBase = srv.URL, srv.URL
	r := run1(t, app, "", act("weather", "city", "lorient"))
	if r.Result != "Lorient : 14 °C, averses. Aujourd'hui de 11 °C à 16 °C, risque de pluie 70 %." {
		t.Fatalf("%q %s", r.Result, r.Error)
	}

	// Question sur l'iPhone : on répond via le pont
	app.engine.bridgeBase = func() string { return "http://192.168.1.10:8787" }
	done := make(chan RunReport)
	go func() {
		done <- run1(t, app, "", act("ask_iphone", "question", "On sort ?", "choices", "Oui\nNon\nPlus tard\nJamais"))
	}()
	var id string
	for i := 0; i < 100 && id == ""; i++ {
		time.Sleep(20 * time.Millisecond)
		answers.mu.Lock()
		for k := range answers.pending {
			id = k
		}
		answers.mu.Unlock()
	}
	if id == "" {
		t.Fatal("question non posée")
	}
	body := string((func() (r struct {
		Method, Path string
		Header       http.Header
		Body         []byte
	}) {
		l := f.snapshot()
		return l[len(l)-1]
	}()).Body)
	if !strings.Contains(body, "/answer/"+id) || strings.Contains(body, app.store.Config().Token) || strings.Contains(body, "Jamais") {
		t.Fatalf("%s", body)
	}
	h := app.bridge.routes()
	if rr := bridgeReq(t, h, "POST", "/answer/inconnu?v=x", "", "", nil); rr.Code != 410 {
		t.Fatalf("identifiant inconnu accepté : %d", rr.Code)
	}
	rr := bridgeReq(t, h, "POST", "/answer/"+id+"?v=Plus+tard", "", "", nil)
	if rr.Code != 200 {
		t.Fatalf("%d %s", rr.Code, rr.Body)
	}
	if r := <-done; r.Result != "Plus tard" {
		t.Fatalf("%+v", r)
	}
	if rr := bridgeReq(t, h, "POST", "/answer/"+id+"?v=x", "", "", nil); rr.Code != 410 {
		t.Fatalf("réponse acceptée deux fois : %d", rr.Code)
	}
}
