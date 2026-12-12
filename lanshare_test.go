//go:build !windows

package main

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// pendingDrop : la demande en attente la plus récente sur ce PC.
func pendingDrop(t *testing.T) *dropOffer {
	t.Helper()
	for i := 0; i < 200; i++ {
		drops.mu.Lock()
		for _, o := range drops.list {
			if o.State == "pending" {
				drops.mu.Unlock()
				return o
			}
		}
		drops.mu.Unlock()
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("aucune demande reçue")
	return nil
}

func answerDrop(t *testing.T, recv *App, id string, accept bool) {
	t.Helper()
	api := http.NewServeMux()
	recv.lanShareRoutes(api)
	body, _ := json.Marshal(map[string]bool{"accept": accept})
	rr := httptest.NewRecorder()
	api.ServeHTTP(rr, httptest.NewRequest("POST", "/api/drop/"+id, bytes.NewReader(body)))
	if rr.Code != 200 {
		t.Fatalf("réponse : %d %s", rr.Code, rr.Body)
	}
}

func waitJob(t *testing.T, j *shareJob, states ...string) string {
	t.Helper()
	for i := 0; i < 400; i++ {
		shareJobs.mu.Lock()
		st := j.State
		shareJobs.mu.Unlock()
		for _, s := range states {
			if st == s {
				return st
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("état final attendu %v, obtenu %q (%s)", states, j.State, j.Msg)
	return ""
}

// Deux PC Déclic : l'un envoie un fichier et un dossier, l'autre accepte.
func TestLANShareBetweenPCs(t *testing.T) {
	drops.mu.Lock()
	drops.list = map[string]*dropOffer{}
	drops.mu.Unlock()
	recv, _ := setup(t)
	srv := httptest.NewServer(recv.bridge.routes())
	defer srv.Close()
	host, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	pn, _ := strconv.Atoi(port)
	to := peer{PCID: "pc-b", Name: "PC de Léa", IP: host, Port: pn}

	send, _ := setup(t)
	src := t.TempDir()
	_ = os.WriteFile(filepath.Join(src, "notes.txt"), []byte("bonjour"), 0o644)
	_ = os.MkdirAll(filepath.Join(src, "Projet"), 0o755)
	_ = os.WriteFile(filepath.Join(src, "Projet", "plan.md"), []byte("# plan"), 0o644)
	j := &shareJob{ID: "j1", Paths: []string{filepath.Join(src, "notes.txt"), filepath.Join(src, "Projet")}}

	// Refus : rien n'arrive.
	go send.sendTo(j, to)
	answerDrop(t, recv, pendingDrop(t).ID, false)
	if st := waitJob(t, j, "refused", "failed", "done"); st != "refused" {
		t.Fatalf("refus attendu : %s %s", st, j.Msg)
	}
	dir := recv.store.Config().ReceiveDir
	if l, _ := os.ReadDir(dir); len(l) != 0 {
		t.Fatalf("fichiers reçus malgré le refus : %v", l)
	}

	// Accord : le fichier et le dossier (en .zip) arrivent.
	go send.sendTo(j, to)
	o := pendingDrop(t)
	if o.From == "" || len(o.Files) != 2 || o.Files[1].Name != "Projet.zip" {
		t.Fatalf("demande : %+v", o)
	}
	answerDrop(t, recv, o.ID, true)
	if st := waitJob(t, j, "done", "failed", "refused"); st != "done" {
		t.Fatalf("envoi : %s %s", st, j.Msg)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "notes.txt")); string(b) != "bonjour" {
		t.Fatalf("notes.txt : %q", b)
	}
	if st, err := os.Stat(filepath.Join(dir, "Projet.zip")); err != nil || st.Size() == 0 {
		t.Fatalf("Projet.zip : %v", err)
	}
	if j.sent.Load() != j.Total || j.Total == 0 {
		t.Fatalf("progression : %d / %d", j.sent.Load(), j.Total)
	}
	// Le .zip temporaire de l'envoyeur est supprimé.
	if l, _ := filepath.Glob(filepath.Join(dataDir(), "partage", "Projet.zip")); len(l) != 0 {
		t.Fatalf("zip temporaire resté : %v", l)
	}
}

func dropUpload(h http.Handler, id string, files map[string]string) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for n, c := range files {
		w, _ := mw.CreateFormFile("file", n)
		_, _ = w.Write([]byte(c))
	}
	_ = mw.Close()
	req := httptest.NewRequest("POST", "/drop/"+id, &buf)
	req.RemoteAddr = "192.168.1.42:5555"
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

// Garde-fous : origine, accord obligatoire, noms et tailles annoncés.
func TestLANShareGuards(t *testing.T) {
	drops.mu.Lock()
	drops.list = map[string]*dropOffer{}
	drops.mu.Unlock()
	app, _ := setup(t)
	h := app.bridge.routes()
	if rr := bridgeReq(t, h, "GET", "/drop", "", "", nil); rr.Code != 200 || !strings.Contains(rr.Body.String(), "Envoyer à") {
		t.Fatalf("page d'envoi : %d", rr.Code)
	}
	offer := func(origin string, files string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/drop/offer", strings.NewReader(`{"from":"iPhone de Tom","files":`+files+`}`))
		req.RemoteAddr = "192.168.1.42:5555"
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		return rr
	}
	if rr := offer("https://site-quelconque.com", `[{"name":"a.txt","size":3}]`); rr.Code != 403 {
		t.Fatalf("origine internet acceptée : %d", rr.Code)
	}
	if rr := offer("", `[]`); rr.Code != 400 {
		t.Fatalf("envoi vide accepté : %d", rr.Code)
	}
	rr := offer("http://192.168.1.42:8787", `[{"name":"..\\..\\a.txt","size":3}]`)
	if rr.Code != 200 {
		t.Fatalf("offre : %d %s", rr.Code, rr.Body)
	}
	var got struct{ ID, Code string }
	_ = json.Unmarshal(rr.Body.Bytes(), &got)
	if len(got.Code) != 4 {
		t.Fatalf("code : %+v", got)
	}
	// Avant l'accord : refusé.
	if rr := dropUpload(h, got.ID, map[string]string{"a.txt": "abc"}); rr.Code != 403 {
		t.Fatalf("envoi sans accord : %d", rr.Code)
	}
	answerDrop(t, app, got.ID, true)
	dir := app.store.Config().ReceiveDir
	// Taille différente de l'annonce : rejeté, rien de gardé.
	if rr := dropUpload(h, got.ID, map[string]string{"a.txt": "abcdef"}); rr.Code != 400 {
		t.Fatalf("taille non annoncée : %d", rr.Code)
	}
	if l, _ := os.ReadDir(dir); len(l) != 0 {
		t.Fatalf("fichier gardé : %v", l)
	}
	// Un accord ne sert qu'une fois.
	if rr := dropUpload(h, got.ID, map[string]string{"a.txt": "abc"}); rr.Code != 403 {
		t.Fatalf("accord réutilisé : %d", rr.Code)
	}
	// Nouvel envoi accepté : le nom est réduit au fichier, sans dossier.
	rr = offer("", `[{"name":"photo.jpg","size":4}]`)
	_ = json.Unmarshal(rr.Body.Bytes(), &got)
	answerDrop(t, app, got.ID, true)
	if rr := dropUpload(h, got.ID, map[string]string{"autre.exe": "abcd"}); rr.Code != 400 {
		t.Fatalf("nom non annoncé : %d", rr.Code)
	}
	rr = offer("", `[{"name":"photo.jpg","size":4}]`)
	_ = json.Unmarshal(rr.Body.Bytes(), &got)
	answerDrop(t, app, got.ID, true)
	if rr := dropUpload(h, got.ID, map[string]string{"photo.jpg": "abcd"}); rr.Code != 200 {
		t.Fatalf("envoi : %d %s", rr.Code, rr.Body)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "photo.jpg")); string(b) != "abcd" {
		t.Fatalf("photo.jpg : %q", b)
	}
	if dropName(`..\..\Windows\a.txt`) != "a.txt" || dropName("x/../../b.pdf") != "b.pdf" {
		t.Fatal("nom de fichier avec dossier")
	}
	drops.mu.Lock()
	drops.list = map[string]*dropOffer{}
	drops.mu.Unlock()
}

// Fichiers glissés sur la page Partage : copiés à part, nettoyés avec le partage.
func TestShareStage(t *testing.T) {
	app, _ := setup(t)
	api := http.NewServeMux()
	app.lanShareRoutes(api)
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	w, _ := mw.CreateFormFile("file", `..\CR réunion.txt`)
	_, _ = w.Write([]byte("compte rendu"))
	_ = mw.Close()
	req := httptest.NewRequest("POST", "/api/share/stage", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rr := httptest.NewRecorder()
	api.ServeHTTP(rr, req)
	var got struct{ ID string }
	_ = json.Unmarshal(rr.Body.Bytes(), &got)
	j, ok := getJob(got.ID)
	if rr.Code != 200 || !ok || len(j.Paths) != 1 || filepath.Base(j.Paths[0]) != "CR réunion.txt" || !strings.HasPrefix(j.Paths[0], j.temp) {
		t.Fatalf("préparation : %d %s %+v", rr.Code, rr.Body, j)
	}
	if b, _ := os.ReadFile(j.Paths[0]); string(b) != "compte rendu" {
		t.Fatalf("contenu : %q", b)
	}
	shareJobs.mu.Lock()
	j.at = time.Now().Add(-7 * time.Hour)
	shareJobs.mu.Unlock()
	addJob(&shareJob{ID: "autre", at: time.Now()})
	if _, err := os.Stat(j.temp); !os.IsNotExist(err) {
		t.Fatal("copie temporaire non supprimée")
	}
	rr = httptest.NewRecorder()
	api.ServeHTTP(rr, httptest.NewRequest("GET", "/api/share-info", nil))
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), `"peers"`) {
		t.Fatalf("share-info : %d %s", rr.Code, rr.Body)
	}
}
