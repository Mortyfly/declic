package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// ---------------------------------------------------------------------------
// Mise à jour en un clic : la dernière version publiée sur GitHub (Releases)
// est téléchargée, vérifiée (empreinte SHA-256 publiée avec elle), puis
// remplace Declic.exe. La nouvelle version démarre et prend la place de
// l'ancienne ; raccourcis et réglages ne bougent pas (ils sont dans %APPDATA%).

var githubAPI = "https://api.github.com"

var updateClient = &http.Client{Timeout: 10 * time.Minute}

const exeAsset = "Declic.exe"

type releaseAsset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
	Size int64  `json:"size"`
}

type release struct {
	Tag    string         `json:"tag_name"`
	URL    string         `json:"html_url"`
	Body   string         `json:"body"`
	Draft  bool           `json:"draft"`
	Assets []releaseAsset `json:"assets"`
}

// betaUpdates : proposer aussi les versions marquées « bêta » sur GitHub.
var betaUpdates = func() bool { return false }

func githubGet(ctx context.Context, path string, v any) error {
	req, _ := http.NewRequestWithContext(ctx, "GET", githubAPI+"/repos/"+updateRepo+path, nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Declic/"+version)
	resp, err := updateClient.Do(req)
	if err != nil {
		return fmt.Errorf("GitHub injoignable : %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return errors.New("aucune version publiée pour l'instant")
	}
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		return errors.New("GitHub limite le nombre de vérifications : réessayer dans une heure")
	}
	if resp.StatusCode >= 300 {
		return fmt.Errorf("GitHub a répondu %d", resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(v); err != nil {
		return fmt.Errorf("réponse de GitHub illisible : %v", err)
	}
	return nil
}

// latestRelease : la version stable la plus récente, ou la plus récente
// tout court (bêta comprises) si l'utilisateur l'a demandé.
func latestRelease(ctx context.Context) (release, error) {
	var rel release
	if storeBuild {
		return rel, errors.New(T("les mises à jour passent par le Microsoft Store"))
	}
	if updateRepo == "" {
		return rel, errors.New("vérification des mises à jour non configurée")
	}
	if !betaUpdates() {
		err := githubGet(ctx, "/releases/latest", &rel)
		return rel, err
	}
	var list []release
	if err := githubGet(ctx, "/releases?per_page=20", &list); err != nil {
		return rel, err
	}
	found := false
	for _, r := range list {
		if r.Draft {
			continue
		}
		if !found || newerVersion(r.Tag, rel.Tag) {
			rel, found = r, true
		}
	}
	if !found {
		return rel, errors.New("aucune version publiée pour l'instant")
	}
	return rel, nil
}

func (r release) asset(name string) (releaseAsset, bool) {
	for _, a := range r.Assets {
		if strings.EqualFold(a.Name, name) {
			return a, true
		}
	}
	return releaseAsset{}, false
}

var updateMu sync.Mutex

// downloadUpdate récupère une URL dans un fichier, sans dépasser max octets.
func downloadUpdate(ctx context.Context, u, dst string, max int64) (string, error) {
	req, _ := http.NewRequestWithContext(ctx, "GET", u, nil)
	req.Header.Set("User-Agent", "Declic/"+version)
	resp, err := updateClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("téléchargement impossible : %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("téléchargement refusé (%d)", resp.StatusCode)
	}
	f, err := os.Create(dst)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, max+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > max {
		err = errors.New("fichier anormalement gros")
	}
	if err != nil {
		_ = os.Remove(dst)
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func fetchText(ctx context.Context, u string) (string, error) {
	req, _ := http.NewRequestWithContext(ctx, "GET", u, nil)
	req.Header.Set("User-Agent", "Declic/"+version)
	resp, err := updateClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("réponse %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	return string(b), err
}

// installUpdate télécharge et met en place la nouvelle version ; renvoie le
// chemin de l'exe à relancer. L'ancien fichier est gardé à côté
// (Declic.old.exe) le temps du redémarrage, puis supprimé.
func installUpdate(ctx context.Context, exe string) (string, string, error) {
	updateMu.Lock()
	defer updateMu.Unlock()
	rel, err := latestRelease(ctx)
	if err != nil {
		return "", "", err
	}
	if !newerVersion(rel.Tag, version) {
		return "", "", errors.New("Declic est déjà à jour")
	}
	bin, ok := rel.asset(exeAsset)
	sum, ok2 := rel.asset(exeAsset + ".sha256")
	if !ok || !ok2 {
		return "", "", errors.New("cette version n'a pas de Declic.exe vérifiable : la télécharger depuis la page de la version")
	}
	want, err := fetchText(ctx, sum.URL)
	if err != nil {
		return "", "", fmt.Errorf("empreinte introuvable : %v", err)
	}
	want = strings.ToLower(strings.Fields(want + " x")[0])
	if len(want) != 64 {
		return "", "", errors.New("empreinte de la version illisible")
	}
	dir := filepath.Dir(exe)
	tmp := filepath.Join(dir, "Declic.download")
	got, err := downloadUpdate(ctx, bin.URL, tmp, 200<<20)
	if err != nil {
		return "", "", err
	}
	if got != want {
		_ = os.Remove(tmp)
		return "", "", errors.New("le fichier téléchargé ne correspond pas à l'empreinte publiée : mise à jour annulée")
	}
	if err := checkExecutable(tmp); err != nil {
		_ = os.Remove(tmp)
		return "", "", err
	}
	old := filepath.Join(dir, "Declic.old.exe")
	_ = os.Remove(old)
	// Windows autorise à renommer un exe en cours d'exécution, pas à l'écraser.
	if err := os.Rename(exe, old); err != nil {
		_ = os.Remove(tmp)
		return "", "", fmt.Errorf("impossible de remplacer %s (%v) : déplacer Declic dans un dossier personnel, par exemple Documents", filepath.Base(exe), err)
	}
	if err := os.Rename(tmp, exe); err != nil {
		_ = os.Rename(old, exe)
		_ = os.Remove(tmp)
		return "", "", err
	}
	_ = os.Chmod(exe, 0o755)
	logf("mise à jour installée : %s → %s", version, strings.TrimPrefix(rel.Tag, "v"))
	return exe, strings.TrimPrefix(rel.Tag, "v"), nil
}

// checkExecutable : un exe Windows commence par « MZ » (ELF sous Linux pour les tests).
func checkExecutable(p string) error {
	f, err := os.Open(p)
	if err != nil {
		return err
	}
	defer f.Close()
	b := make([]byte, 4)
	if _, err := io.ReadFull(f, b); err != nil || !(b[0] == 'M' && b[1] == 'Z' || string(b) == "\x7fELF") {
		return errors.New("le fichier téléchargé n'est pas un programme valide")
	}
	return nil
}

// rollbackUpdate remet l'ancienne version si la nouvelle n'a pas pu démarrer.
func rollbackUpdate(exe string) {
	old := filepath.Join(filepath.Dir(exe), "Declic.old.exe")
	if _, err := os.Stat(old); err != nil {
		return
	}
	_ = os.Rename(exe, filepath.Join(filepath.Dir(exe), "Declic.failed.exe"))
	_ = os.Rename(old, exe)
}

// cleanupOldExe supprime l'ancienne version laissée par une mise à jour.
func cleanupOldExe(exe string) {
	dir := filepath.Dir(exe)
	for _, n := range []string{"Declic.old.exe", "Declic.failed.exe", "Declic.download"} {
		p := filepath.Join(dir, n)
		if strings.EqualFold(p, exe) {
			continue
		}
		for i := 0; i < 10; i++ {
			if err := os.Remove(p); err == nil || os.IsNotExist(err) {
				break
			}
			time.Sleep(time.Second)
		}
	}
}

func (a *App) hUpdateInstall(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	exe, ver, err := installUpdate(ctx, a.exePath)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	cmd := exec.Command(exe, "--updated")
	if err := cmd.Start(); err != nil {
		rollbackUpdate(exe)
		writeErr(w, 500, "la nouvelle version n'a pas démarré, l'ancienne est remise : "+err.Error())
		return
	}
	_ = cmd.Process.Release()
	writeJSON(w, 200, map[string]string{"version": ver})
	// La nouvelle instance ferme celle-ci en prenant sa place. Si elle ne l'a
	// pas fait au bout de 30 s, elle n'a pas démarré : on remet l'ancienne.
	go func() {
		time.Sleep(30 * time.Second)
		logf("mise à jour : la version %s n'a pas pris le relais, retour à %s", ver, version)
		rollbackUpdate(exe)
		plat.Notify("Mise à jour de Declic annulée", "La version "+ver+" n'a pas démarré : la version "+version+" est remise.")
	}()
}
