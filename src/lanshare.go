package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// ---------------------------------------------------------------------------
// Partage sur le réseau local : envoyer des fichiers à n'importe quel PC ou
// téléphone du même réseau, sans appairage.
//
//   - Vers un autre PC qui a Declic : il est trouvé tout seul (annonce UDP) ;
//     le PC qui reçoit affiche « X veut envoyer N fichiers » avec un code à
//     comparer, et rien n'arrive sans « Accepter ».
//   - Depuis un téléphone ou un PC sans Declic : la page /drop du PC (QR code
//     à scanner) envoie les fichiers, avec le même accord sur le PC.
//   - Vers un téléphone sans Declic : le QR code de téléchargement (qr.go).

var catalogLAN = []ActionDef{
	{Type: "lan_share", Name: "Partager sur le réseau local", Category: catPhone, Glyph: "upload",
		Description: "Ouvre la fenêtre de partage : les fichiers partent vers un autre PC Declic du réseau (il doit accepter), ou deviennent un QR code de téléchargement pour un téléphone. Sans fichier : affiche le QR code qui permet à un téléphone ou un PC sans Declic d'envoyer des fichiers à ce PC.",
		Summary:     "{path}",
		Fields:      []Field{{Key: "path", Label: "Fichier(s), un par ligne (vide = recevoir)", Kind: "textarea", Template: true, Default: "{{entrée}}"}}},
}

const (
	dropMaxFiles   = 500
	dropAcceptWait = 2 * time.Minute  // délai pour accepter sur le PC
	dropUploadWait = 10 * time.Minute // délai pour commencer l'envoi une fois accepté
)

type dropFile struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// dropOffer : une demande d'envoi reçue par ce PC.
type dropOffer struct {
	ID       string
	Code     string
	From     string
	Files    []dropFile
	Total    int64
	State    string // pending, ok, refused, receiving, done, failed
	Received []string
	expires  time.Time
	created  time.Time
}

type dropList struct {
	mu   sync.Mutex
	list map[string]*dropOffer
}

var drops = &dropList{list: map[string]*dropOffer{}}

func (d *dropList) get(id string) (*dropOffer, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	o, ok := d.list[id]
	if ok && time.Now().After(o.expires) && o.State != "receiving" {
		return nil, false
	}
	return o, ok
}

// Nom de fichier annoncé : sans dossier, sans caractères interdits.
func dropName(n string) string {
	n = strings.ReplaceAll(n, "\\", "/")
	n = n[strings.LastIndex(n, "/")+1:]
	return sanitizeFilename(strings.TrimSpace(n))
}

// Routes du pont, sans jeton : c'est l'accord donné sur le PC qui ouvre la porte.
func (b *Bridge) dropRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /drop", func(w http.ResponseWriter, r *http.Request) {
		page := readWeb("drop.html")
		page = strings.ReplaceAll(page, "{{PC}}", htmlEscape(b.app.pcName()))
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = io.WriteString(w, page)
	})
	mux.HandleFunc("POST /drop/offer", func(w http.ResponseWriter, r *http.Request) {
		if !lanOrigin(r) {
			http.Error(w, "Demande refusée : elle ne vient pas du réseau local.", http.StatusForbidden)
			return
		}
		if !b.app.store.Config().ModuleOn("share") {
			http.Error(w, "Le partage est désactivé sur ce PC.", http.StatusForbidden)
			return
		}
		var body struct {
			From  string     `json:"from"`
			Files []dropFile `json:"files"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&body); err != nil {
			http.Error(w, "Demande illisible.", http.StatusBadRequest)
			return
		}
		if len(body.Files) == 0 || len(body.Files) > dropMaxFiles {
			http.Error(w, fmt.Sprintf("Entre 1 et %d fichiers par envoi.", dropMaxFiles), http.StatusBadRequest)
			return
		}
		var total int64
		files := make([]dropFile, 0, len(body.Files))
		for _, f := range body.Files {
			n := dropName(f.Name)
			if n == "" || f.Size < 0 || f.Size > maxUpload {
				http.Error(w, "Fichier invalide ou trop gros (4 Go au plus) : "+preview(f.Name, 60), http.StatusBadRequest)
				return
			}
			total += f.Size
			files = append(files, dropFile{Name: n, Size: f.Size})
		}
		drops.mu.Lock()
		recent, pending := 0, 0
		for k, o := range drops.list {
			if time.Since(o.created) < time.Minute {
				recent++
			}
			if o.State == "pending" && time.Now().Before(o.expires) {
				pending++
			}
			if time.Now().After(o.expires) && o.State != "receiving" {
				delete(drops.list, k)
			}
		}
		if recent >= 5 || pending >= 3 {
			drops.mu.Unlock()
			http.Error(w, "Trop de demandes : réessayer dans une minute.", http.StatusTooManyRequests)
			return
		}
		from := preview(strings.TrimSpace(body.From), 40)
		if from == "" {
			from = "Un appareil"
		}
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		o := &dropOffer{ID: randomHex(16), Code: pairCode(), From: from, Files: files, Total: total, State: "pending",
			expires: time.Now().Add(dropAcceptWait), created: time.Now()}
		drops.list[o.ID] = o
		drops.mu.Unlock()
		b.event(r, "drop", from)
		logf("partage réseau : %s (%s) veut envoyer %d fichier(s), %s — code %s", from, host, len(files), humanSize(total), o.Code)
		plat.ShowPopup(b.app.editorURL() + "drop?id=" + o.ID)
		writeJSON(w, 200, map[string]string{"id": o.ID, "code": o.Code, "pc": b.app.pcName()})
	})
	mux.HandleFunc("GET /drop/offer/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !lanOrigin(r) {
			http.Error(w, "Demande refusée.", http.StatusForbidden)
			return
		}
		o, ok := drops.get(r.PathValue("id"))
		if !ok {
			writeJSON(w, 200, map[string]string{"state": "expired"})
			return
		}
		drops.mu.Lock()
		st := o.State
		drops.mu.Unlock()
		writeJSON(w, 200, map[string]string{"state": st})
	})
	mux.HandleFunc("POST /drop/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !lanOrigin(r) {
			http.Error(w, "Demande refusée.", http.StatusForbidden)
			return
		}
		o, ok := drops.get(r.PathValue("id"))
		drops.mu.Lock()
		if !ok || o.State != "ok" {
			drops.mu.Unlock()
			time.Sleep(300 * time.Millisecond)
			http.Error(w, "Envoi non accepté sur le PC, ou expiré.", http.StatusForbidden)
			return
		}
		o.State = "receiving" // un seul envoi par accord
		drops.mu.Unlock()
		names, err := b.receiveDrop(r, o)
		drops.mu.Lock()
		o.Received = names
		o.State = "done"
		if err != nil {
			o.State = "failed"
		}
		o.expires = time.Now().Add(time.Minute)
		drops.mu.Unlock()
		dir := b.app.store.Config().ReceiveDir
		for _, n := range names {
			b.event(r, "file", n)
			if b.app.auto != nil {
				b.app.auto.Fire("iphone_file", n, filepath.Join(dir, n))
			}
		}
		if len(names) > 0 {
			msg := names[0]
			if len(names) > 1 {
				msg = plural(len(names), "fichier", "fichiers")
			}
			plat.Notify("Reçu de "+o.From, msg)
		}
		if err != nil {
			logf("partage réseau depuis %s : %v (%d reçu(s))", o.From, err, len(names))
			http.Error(w, fmt.Sprintf("Envoi interrompu (%v). Bien reçus : %d", err, len(names)), http.StatusBadRequest)
			return
		}
		logf("partage réseau : %d fichier(s) reçu(s) de %s", len(names), o.From)
		writeJSON(w, 200, map[string]any{"ok": true, "received": names})
	})
}

// receiveDrop : enregistre les fichiers annoncés, rien de plus (noms et tailles
// tenus à ce qui a été accepté).
func (b *Bridge) receiveDrop(r *http.Request, o *dropOffer) ([]string, error) {
	dir := b.app.store.Config().ReceiveDir
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("dossier de réception inaccessible : %v", err)
	}
	mr, err := r.MultipartReader()
	if err != nil {
		return nil, errors.New("envoi illisible")
	}
	left := map[string][]int64{} // nom → tailles annoncées restantes
	for _, f := range o.Files {
		left[f.Name] = append(left[f.Name], f.Size)
	}
	var names []string
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return names, err
		}
		if part.FileName() == "" {
			continue
		}
		n := dropName(part.FileName())
		sizes := left[n]
		if len(sizes) == 0 {
			return names, fmt.Errorf("fichier non annoncé : %s", n)
		}
		size := sizes[0]
		left[n] = sizes[1:]
		p := uniquePath(dir, n)
		f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err != nil {
			return names, err
		}
		got, err := io.Copy(f, io.LimitReader(part, size+1))
		cerr := f.Close()
		if err == nil && got != size {
			err = fmt.Errorf("taille différente de celle annoncée : %s", n)
		}
		if err == nil {
			err = cerr
		}
		if err != nil {
			_ = os.Remove(p)
			return names, err
		}
		markFromInternet(p)
		names = append(names, filepath.Base(p))
	}
	if len(names) == 0 {
		return nil, errors.New("aucun fichier dans l'envoi")
	}
	return names, nil
}

// ---------------------------------------------------------------------------
// Envoi depuis ce PC vers un autre PC Declic.

type shareJob struct {
	ID    string   `json:"id"`
	Paths []string `json:"paths"`
	// État de l'envoi en cours (un à la fois par fenêtre de partage).
	To    string `json:"to,omitempty"`
	State string `json:"state"` // idle, offering, waiting, sending, done, refused, failed
	Code  string `json:"code,omitempty"`
	Msg   string `json:"msg,omitempty"`
	Total int64  `json:"total"`
	sent  atomic.Int64
	Sent  int64 `json:"sent"`
	stop  context.CancelFunc
	at    time.Time
	temp  string // copie des fichiers glissés dans la fenêtre, supprimée avec le partage
}

var shareJobs = struct {
	mu   sync.Mutex
	list map[string]*shareJob
}{list: map[string]*shareJob{}}

func getJob(id string) (*shareJob, bool) {
	shareJobs.mu.Lock()
	defer shareJobs.mu.Unlock()
	j, ok := shareJobs.list[id]
	return j, ok
}

// openShare : la fenêtre de partage, pour ces fichiers (aucun = recevoir).
func (a *App) openShare(paths string) (string, error) {
	j, err := a.newShare(paths)
	if err != nil {
		return "", err
	}
	plat.ShowPopup(a.editorURL() + "share?id=" + j.ID)
	if len(j.Paths) == 0 {
		return "réception", nil
	}
	return strings.Join(j.Paths, "\n"), nil
}

// newShare prépare un partage (sans ouvrir la fenêtre).
func (a *App) newShare(paths string) (*shareJob, error) {
	list := pathList(paths)
	for _, p := range list {
		if _, err := os.Stat(p); err != nil {
			return nil, fmt.Errorf("introuvable : %s", p)
		}
	}
	if !a.store.Config().BridgeOn() {
		return nil, errors.New("le pont téléphone est coupé : à activer dans l'onglet Téléphone (le partage passe par lui)")
	}
	j := &shareJob{ID: randomHex(8), Paths: list, State: "idle", at: time.Now()}
	addJob(j)
	go a.announce(true) // les autres PC répondent pendant que la fenêtre s'ouvre
	return j, nil
}

func addJob(j *shareJob) {
	shareJobs.mu.Lock()
	defer shareJobs.mu.Unlock()
	for k, o := range shareJobs.list {
		if time.Since(o.at) > 6*time.Hour && o.State != "sending" {
			if o.temp != "" {
				_ = os.RemoveAll(o.temp)
			}
			delete(shareJobs.list, k)
		}
	}
	shareJobs.list[j.ID] = j
}

// stageShare : fichiers glissés sur la page Partage (le navigateur intégré ne
// donne pas leur chemin) : copiés dans un dossier temporaire de Declic.
func (a *App) stageShare(r *http.Request) (*shareJob, error) {
	mr, err := r.MultipartReader()
	if err != nil {
		return nil, errors.New("envoi illisible")
	}
	dir := filepath.Join(dataDir(), "partage", "envoi-"+randomHex(6))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	var list []string
	fail := func(err error) (*shareJob, error) {
		_ = os.RemoveAll(dir)
		return nil, err
	}
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fail(err)
		}
		if part.FileName() == "" {
			continue
		}
		p := uniquePath(dir, dropName(part.FileName()))
		f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return fail(err)
		}
		n, err := io.Copy(f, io.LimitReader(part, maxUpload+1))
		cerr := f.Close()
		if err == nil && n > maxUpload {
			err = errors.New("fichier trop gros (4 Go au plus)")
		}
		if err == nil {
			err = cerr
		}
		if err != nil {
			return fail(err)
		}
		list = append(list, p)
	}
	if len(list) == 0 {
		return fail(errors.New("aucun fichier"))
	}
	j := &shareJob{ID: randomHex(8), Paths: list, State: "idle", at: time.Now(), temp: dir}
	addJob(j)
	return j, nil
}

// cleanStaged : copies temporaires d'un lancement précédent.
func cleanStaged() {
	old, _ := filepath.Glob(filepath.Join(dataDir(), "partage", "envoi-*"))
	for _, d := range old {
		if st, err := os.Stat(d); err == nil && time.Since(st.ModTime()) > 24*time.Hour {
			_ = os.RemoveAll(d)
		}
	}
}

func (j *shareJob) set(state, msg string) {
	shareJobs.mu.Lock()
	j.State, j.Msg = state, msg
	shareJobs.mu.Unlock()
}

// sendTo envoie les fichiers du partage à un autre PC Declic.
func (a *App) sendTo(j *shareJob, p peer) {
	ctx, cancel := context.WithCancel(context.Background())
	shareJobs.mu.Lock()
	if j.stop != nil {
		j.stop()
	}
	j.stop, j.To, j.Code, j.Msg, j.State, j.Sent = cancel, p.Name, "", "", "offering", 0
	j.sent.Store(0)
	shareJobs.mu.Unlock()
	defer cancel()

	// Les dossiers partent en .zip.
	var files []string
	var temp []string
	defer func() {
		for _, t := range temp {
			_ = os.Remove(t)
		}
	}()
	for _, path := range j.Paths {
		st, err := os.Stat(path)
		if err != nil {
			j.set("failed", "Introuvable : "+filepath.Base(path))
			return
		}
		if st.IsDir() {
			dir := filepath.Join(dataDir(), "partage")
			_ = os.MkdirAll(dir, 0o700)
			z, err := zipPaths([]string{path}, filepath.Join(dir, randomHex(6)+".zip"))
			if err != nil {
				j.set("failed", "Dossier impossible à compresser : "+err.Error())
				return
			}
			named := filepath.Join(filepath.Dir(z), filepath.Base(path)+".zip")
			if os.Rename(z, named) == nil {
				z = named
			}
			temp = append(temp, z)
			path = z
		}
		files = append(files, path)
	}
	offer := struct {
		From  string     `json:"from"`
		Files []dropFile `json:"files"`
	}{From: a.pcName()}
	var total int64
	for _, f := range files {
		st, err := os.Stat(f)
		if err != nil {
			j.set("failed", "Introuvable : "+filepath.Base(f))
			return
		}
		offer.Files = append(offer.Files, dropFile{Name: filepath.Base(f), Size: st.Size()})
		total += st.Size()
	}
	shareJobs.mu.Lock()
	j.Total = total
	shareJobs.mu.Unlock()

	base := "http://" + net.JoinHostPort(p.IP, strconv.Itoa(p.Port))
	cl := &http.Client{Timeout: 15 * time.Second}
	body, _ := json.Marshal(offer)
	req, _ := http.NewRequestWithContext(ctx, "POST", base+"/drop/offer", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := cl.Do(req)
	if err != nil {
		j.set("failed", "« "+p.Name+" » ne répond pas. Declic y est-il ouvert, avec le pont téléphone actif ?")
		return
	}
	var got struct{ ID, Code string }
	msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		j.set("failed", "« "+p.Name+" » a une version de Declic trop ancienne pour recevoir : la mettre à jour.")
		return
	}
	if resp.StatusCode != 200 || json.Unmarshal(msg, &got) != nil || got.ID == "" {
		j.set("failed", strings.TrimSpace(string(msg)))
		return
	}
	shareJobs.mu.Lock()
	j.Code, j.State = got.Code, "waiting"
	shareJobs.mu.Unlock()
	logf("partage réseau : envoi proposé à %s (%d fichier(s), code %s)", p.Name, len(files), got.Code)

	// Attente de l'accord sur l'autre PC.
	until := time.Now().Add(dropAcceptWait + 5*time.Second)
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
		if time.Now().After(until) {
			j.set("failed", "Pas de réponse sur « "+p.Name+" ».")
			return
		}
		req, _ := http.NewRequestWithContext(ctx, "GET", base+"/drop/offer/"+got.ID, nil)
		resp, err := cl.Do(req)
		if err != nil {
			continue
		}
		var st struct{ State string }
		_ = json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&st)
		resp.Body.Close()
		switch st.State {
		case "ok":
			goto send
		case "refused":
			j.set("refused", "Refusé sur « "+p.Name+" ».")
			return
		case "expired":
			j.set("failed", "Demande expirée sur « "+p.Name+" ».")
			return
		}
	}
send:
	j.set("sending", "")
	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	go func() {
		for _, f := range files {
			src, err := os.Open(f)
			if err != nil {
				_ = pw.CloseWithError(err)
				return
			}
			part, err := mw.CreateFormFile("file", filepath.Base(f))
			if err == nil {
				_, err = io.Copy(part, &countReader{r: src, n: &j.sent})
			}
			src.Close()
			if err != nil {
				_ = pw.CloseWithError(err)
				return
			}
		}
		_ = pw.CloseWithError(mw.Close())
	}()
	req, _ = http.NewRequestWithContext(ctx, "POST", base+"/drop/"+got.ID, pr)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err = (&http.Client{}).Do(req) // pas de délai global : gros fichiers
	if err != nil {
		if ctx.Err() != nil {
			j.set("failed", "Envoi annulé.")
		} else {
			j.set("failed", "Envoi coupé : "+err.Error())
		}
		return
	}
	msg, _ = io.ReadAll(io.LimitReader(resp.Body, 4096))
	resp.Body.Close()
	if resp.StatusCode != 200 {
		j.set("failed", strings.TrimSpace(string(msg)))
		return
	}
	logf("partage réseau : %d fichier(s) envoyé(s) à %s", len(files), p.Name)
	j.set("done", "")
}

type countReader struct {
	r io.Reader
	n *atomic.Int64
}

func (c *countReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n.Add(int64(n))
	return n, err
}

// Routes de l'éditeur : fenêtres « Partager » et « Recevoir des fichiers ? ».
func (a *App) lanShareRoutes(api *http.ServeMux) {
	api.HandleFunc("GET /api/drop/{id}", func(w http.ResponseWriter, r *http.Request) {
		o, ok := drops.get(r.PathValue("id"))
		if !ok {
			writeErr(w, 404, "Demande expirée")
			return
		}
		drops.mu.Lock()
		defer drops.mu.Unlock()
		writeJSON(w, 200, map[string]any{"code": o.Code, "from": o.From, "files": o.Files, "total": o.Total, "state": o.State,
			"received": o.Received, "pc": a.pcName(), "dir": a.store.Config().ReceiveDir})
	})
	api.HandleFunc("POST /api/drop/{id}", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Accept bool }
		_ = readJSON(r, &body)
		o, ok := drops.get(r.PathValue("id"))
		if !ok {
			writeErr(w, 404, "Demande expirée")
			return
		}
		drops.mu.Lock()
		if o.State == "pending" {
			if body.Accept {
				o.State = "ok"
				o.expires = time.Now().Add(dropUploadWait)
			} else {
				o.State = "refused"
				o.expires = time.Now().Add(time.Minute)
			}
		}
		st := o.State
		drops.mu.Unlock()
		logf("partage réseau depuis %s : %s", o.From, st)
		writeJSON(w, 200, map[string]string{"state": st})
	})
	api.HandleFunc("POST /api/share", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Paths string }
		_ = readJSON(r, &body)
		j, err := a.newShare(body.Paths)
		if err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		if r.URL.Query().Get("popup") != "0" {
			plat.ShowPopup(a.editorURL() + "share?id=" + j.ID)
		}
		writeJSON(w, 200, map[string]string{"id": j.ID})
	})
	api.HandleFunc("POST /api/share/stage", func(w http.ResponseWriter, r *http.Request) {
		j, err := a.stageShare(r)
		if err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		writeJSON(w, 200, map[string]string{"id": j.ID})
	})
	// Page Partage : ce PC, sa visibilité, les appareils autour.
	api.HandleFunc("GET /api/share-info", func(w http.ResponseWriter, r *http.Request) {
		wait := time.Duration(0)
		if r.URL.Query().Get("probe") == "1" {
			wait = 1200 * time.Millisecond
		}
		cfg := a.store.Config()
		recv := ""
		if b := a.bridgeBase(); b != "" {
			recv = b + "/drop"
		}
		writeJSON(w, 200, map[string]any{"pc": a.pcName(), "visible": cfg.BridgeOn(), "receive": recv, "peers": a.Peers(wait)})
	})
	api.HandleFunc("GET /api/share/{id}", func(w http.ResponseWriter, r *http.Request) {
		j, ok := getJob(r.PathValue("id"))
		if !ok {
			writeErr(w, 404, "Partage expiré")
			return
		}
		names := make([]string, len(j.Paths))
		for i, p := range j.Paths {
			names[i] = filepath.Base(p)
		}
		shareJobs.mu.Lock()
		j.Sent = j.sent.Load()
		out := map[string]any{"names": names, "to": j.To, "state": j.State, "code": j.Code, "msg": j.Msg, "total": j.Total, "sent": j.Sent,
			"pc": a.pcName(), "receive": a.bridgeBase() + "/drop"}
		shareJobs.mu.Unlock()
		if a.bridgeBase() == "" {
			out["receive"] = ""
		}
		writeJSON(w, 200, out)
	})
	api.HandleFunc("GET /api/share/{id}/peers", func(w http.ResponseWriter, r *http.Request) {
		wait := time.Duration(0)
		if r.URL.Query().Get("probe") == "1" {
			wait = 1200 * time.Millisecond
		}
		writeJSON(w, 200, a.Peers(wait))
	})
	api.HandleFunc("POST /api/share/{id}/send", func(w http.ResponseWriter, r *http.Request) {
		j, ok := getJob(r.PathValue("id"))
		if !ok {
			writeErr(w, 404, "Partage expiré")
			return
		}
		var body struct{ PCID string }
		_ = readJSON(r, &body)
		var target *peer
		for _, p := range a.Peers(0) {
			if p.PCID == body.PCID {
				target = &p
				break
			}
		}
		if target == nil {
			writeErr(w, 404, "Ce PC n'est plus visible sur le réseau")
			return
		}
		if len(j.Paths) == 0 {
			writeErr(w, 400, "Aucun fichier à envoyer")
			return
		}
		go a.sendTo(j, *target)
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	api.HandleFunc("POST /api/share/{id}/cancel", func(w http.ResponseWriter, r *http.Request) {
		if j, ok := getJob(r.PathValue("id")); ok {
			shareJobs.mu.Lock()
			if j.stop != nil {
				j.stop()
			}
			shareJobs.mu.Unlock()
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	api.HandleFunc("POST /api/share/{id}/qr", func(w http.ResponseWriter, r *http.Request) {
		j, ok := getJob(r.PathValue("id"))
		if !ok {
			writeErr(w, 404, "Partage expiré")
			return
		}
		if _, err := a.showQR("file", "", strings.Join(j.Paths, "\n"), 30); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
}
