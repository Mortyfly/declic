package main

import (
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// ---------------------------------------------------------------------------
// Recherche de fichiers du mini-lanceur : un index en mémoire des dossiers de
// l'utilisateur (Bureau, Documents, Téléchargements, Images, Vidéos, Musique,
// OneDrive…), refait en arrière-plan. Rien n'est envoyé ni écrit sur le
// disque. Les dossiers techniques (AppData, node_modules, .git…) sont ignorés.

const fileIndexMax = 500_000

// fileEntry : un fichier de l'index, en 20 octets et sans pointeur (le
// ramasse-miettes n'a rien à y suivre). Les noms sont mis bout à bout dans un
// seul texte (FileIndex.names), les dossiers parents dans une table.
type fileEntry struct {
	base, name       uint32 // place du nom réel et du nom replié (minuscules, sans accents)
	mod              uint32 // secondes Unix
	dir              uint32 // dossier parent (FileIndex.dirs) ; bit de poids fort : c'est un dossier
	baseLen, nameLen uint16
}

const entryIsDir = 1 << 31

func (x *FileIndex) nameOf(e *fileEntry) string { return x.names[e.name : e.name+uint32(e.nameLen)] }
func (x *FileIndex) pathOf(e *fileEntry) string {
	return filepath.Join(x.dirs[e.dir&^entryIsDir], x.names[e.base:e.base+uint32(e.baseLen)])
}

// rawEntry : un fichier hors index (dossiers lus à l'instant).
type rawEntry struct {
	name, path string
	isDir      bool
	mod        int64
}

type FileIndex struct {
	mu       sync.RWMutex
	entries  []fileEntry
	names    string
	dirs     []string
	roots    []string
	counts   map[string]int // éléments par dossier racine
	built    time.Time
	took     time.Duration
	building atomic.Bool
	partial  bool // limite atteinte
}

var skipDirNames = map[string]bool{
	"node_modules": true, "appdata": true, "$recycle.bin": true, "__pycache__": true,
	"venv": true, "site-packages": true, "bower_components": true, "packages": true,
	"system volume information": true, "windows": true, "program files": true,
	"program files (x86)": true, "programdata": true, "cache": true, "caches": true,
	"temp": true, "tmp": true, "obj": true, "target": true, "vendor": true,
	"windowsapps": true, "recovery": true, "perflogs": true, "msocache": true,
	"config.msi": true, "onedrivetemp": true, "steamapps": true, "shadercache": true,
	"$windows.~bt": true, "$windows.~ws": true, "$winreagent": true, "$sysreset": true,
}

func skipDir(name string) bool {
	if name == "" {
		return false
	}
	if name[0] == '.' || name[0] == '$' || name[0] == '~' {
		return true
	}
	return skipDirNames[strings.ToLower(name)]
}

// defaultIndexRoots : les dossiers de l'utilisateur, sans doublon.
func defaultIndexRoots() []string {
	var roots []string
	for _, k := range []string{"desktop", "documents", "downloads", "pictures", "videos", "music"} {
		if d := plat.KnownFolder(k); d != "" {
			roots = append(roots, d)
		}
	}
	for _, env := range []string{"OneDrive", "OneDriveConsumer", "OneDriveCommercial"} {
		if d := os.Getenv(env); d != "" {
			roots = append(roots, d)
		}
	}
	return cleanRoots(roots)
}

// cleanRoots retire les dossiers absents ou en double, dans l'ordre donné
// (les premiers sont parcourus d'abord : ils passent avant la limite).
func cleanRoots(in []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, r := range in {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		if len(r) == 2 && r[1] == ':' {
			r += `\`
		}
		r = filepath.Clean(r)
		k := strings.ToLower(r)
		if seen[k] {
			continue
		}
		if st, err := os.Stat(r); err != nil || !st.IsDir() {
			continue
		}
		seen[k] = true
		out = append(out, r)
	}
	return out
}

func isUnder(p, root string) bool {
	p, root = strings.ToLower(filepath.Clean(p)), strings.ToLower(filepath.Clean(root))
	if p == root {
		return true
	}
	if !strings.HasSuffix(root, string(filepath.Separator)) {
		root += string(filepath.Separator)
	}
	return strings.HasPrefix(p, root)
}

// Rebuild parcourt les dossiers (en arrière-plan ; un seul parcours à la
// fois). Un dossier racine contenu dans un autre n'est parcouru qu'une fois ;
// les dossiers exclus sont sautés.
func (x *FileIndex) Rebuild(roots, exclude []string) {
	if !x.building.CompareAndSwap(false, true) {
		return
	}
	defer x.building.Store(false)
	start := time.Now()
	isRoot := map[string]bool{}
	for _, r := range roots {
		isRoot[strings.ToLower(filepath.Clean(r))] = true
	}
	excluded := func(p string) bool {
		for _, e := range exclude {
			if e != "" && isUnder(p, e) {
				return true
			}
		}
		return false
	}
	var out []fileEntry
	var names []byte
	var dirs []string
	dirIdx := map[string]uint32{}
	counts := map[string]int{}
	partial := false
	for _, root := range roots {
		if partial || excluded(root) {
			continue
		}
		n0 := len(out)
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				if d != nil && d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if len(out) >= fileIndexMax {
				partial = true
				return filepath.SkipAll
			}
			if p == root {
				return nil
			}
			name := d.Name()
			// Un autre dossier racine : présent dans l'index, mais son contenu est parcouru à part.
			otherRoot := false
			if d.IsDir() {
				if skipDir(name) || excluded(p) {
					return filepath.SkipDir
				}
				otherRoot = isRoot[strings.ToLower(p)]
			} else if !d.Type().IsRegular() || strings.EqualFold(name, "desktop.ini") || strings.HasPrefix(name, "~$") {
				return nil
			}
			parent := filepath.Dir(p)
			di, ok := dirIdx[parent]
			if !ok {
				di = uint32(len(dirs))
				dirs = append(dirs, parent)
				dirIdx[parent] = di
			}
			folded := fold(name)
			if len(name) > math.MaxUint16 || len(folded) > math.MaxUint16 {
				return nil
			}
			e := fileEntry{base: uint32(len(names)), baseLen: uint16(len(name)), nameLen: uint16(len(folded)), dir: di}
			names = append(names, name...)
			if e.name = e.base; folded != name { // même texte : une seule copie
				e.name = uint32(len(names))
				names = append(names, folded...)
			}
			if d.IsDir() {
				e.dir |= entryIsDir
			}
			if info, err := d.Info(); err == nil {
				e.mod = uint32(max(0, min(math.MaxUint32, info.ModTime().Unix())))
			}
			out = append(out, e)
			if otherRoot {
				return filepath.SkipDir
			}
			return nil
		})
		counts[root] = len(out) - n0
	}
	// Tableaux à la taille juste (append en réserve jusqu'au double).
	out = append(make([]fileEntry, 0, len(out)), out...)
	dirs = append(make([]string, 0, len(dirs)), dirs...)
	x.mu.Lock()
	x.entries, x.names, x.dirs, x.roots, x.counts, x.built, x.took, x.partial = out, string(names), dirs, roots, counts, time.Now(), time.Since(start), partial
	x.mu.Unlock()
	debug.FreeOSMemory() // l'ancien index et le parcours : rendus à Windows tout de suite
	logf("recherche de fichiers : %d éléments indexés en %s", len(out), time.Since(start).Round(time.Millisecond))
}

// Stale : l'index a plus de max d'âge (ou n'existe pas).
func (x *FileIndex) Stale(max time.Duration) bool {
	x.mu.RLock()
	defer x.mu.RUnlock()
	return x.built.IsZero() || time.Since(x.built) > max
}

func (x *FileIndex) Status() map[string]any {
	x.mu.RLock()
	defer x.mu.RUnlock()
	st := map[string]any{"count": len(x.entries), "roots": x.roots, "counts": x.counts, "building": x.building.Load(), "partial": x.partial}
	if !x.built.IsZero() {
		st["built"] = x.built.Unix()
		st["tookMs"] = x.took.Milliseconds()
	}
	return st
}

// fileMatch : score d'un nom pour les mots cherchés (0 = pas trouvé).
func fileMatch(name string, words []string, full string) float64 {
	score := 0.0
	var mask uint64 // lettres du nom, calculées au premier mot introuvable
	for _, w := range words {
		i := strings.Index(name, w)
		if i < 0 {
			if full != "" && strings.Contains(full, w) {
				score += 5 // trouvé dans le chemin seulement
				continue
			}
			if mask == 0 && fuzzyMayMatch(name, w) {
				mask = charMask(name)
			}
			f := fuzzyWord(name, mask, w)
			if f == 0 {
				return 0
			}
			score += f // à peu près (lettres dans l'ordre, faute de frappe)
			continue
		}
		switch {
		case i == 0:
			score += 30
		case !isWordChar(rune(name[i-1])):
			score += 22
		default:
			score += 10
		}
	}
	q := strings.Join(words, " ")
	base := strings.TrimSuffix(name, filepath.Ext(name))
	if base == q || name == q {
		score += 40
	}
	// Les noms courts d'abord, à score égal.
	score -= float64(len(name)) / 40
	return score
}

func isWordChar(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r > 127
}

type fileHit struct {
	path  string
	dir   bool
	mod   int64
	score float64
}

// Search : les meilleurs fichiers pour la requête (mots séparés par des espaces).
// Les noms sont cherchés ; si la requête contient « \ » ou « / », tout le chemin.
func (x *FileIndex) Search(q string, limit int, extra []rawEntry) []fileHit {
	words := strings.Fields(fold(q))
	if len(words) == 0 {
		return nil
	}
	usePath := strings.ContainsAny(q, `\/`)
	now := time.Now().Unix()
	var hits []fileHit
	seen := map[string]bool{}
	consider := func(name string, path func() string, isDir bool, mod int64) {
		full := ""
		if usePath {
			full = fold(path())
		}
		s := fileMatch(name, words, full)
		if s <= 0 {
			return
		}
		p := path()
		key := strings.ToLower(p)
		if seen[key] {
			return
		}
		seen[key] = true
		if age := now - mod; mod > 0 && age < 7*86400 {
			s += 12
		} else if mod > 0 && age < 60*86400 {
			s += 5
		}
		if isDir {
			s += 3
		}
		hits = append(hits, fileHit{p, isDir, mod, s})
	}
	for _, e := range extra {
		e := e
		consider(e.name, func() string { return e.path }, e.isDir, e.mod)
	}
	x.mu.RLock()
	for i := range x.entries {
		e := &x.entries[i]
		consider(x.nameOf(e), func() string { return x.pathOf(e) }, e.dir&entryIsDir != 0, int64(e.mod))
	}
	x.mu.RUnlock()
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return hits[i].mod > hits[j].mod
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return hits
}

// freshEntries : le contenu actuel des dossiers qui changent souvent
// (Téléchargements, Bureau), pour trouver un fichier arrivé à l'instant.
func freshEntries() []rawEntry {
	var out []rawEntry
	for _, k := range []string{"downloads", "desktop"} {
		d := plat.KnownFolder(k)
		if d == "" {
			continue
		}
		list, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		for _, e := range list {
			if len(out) > 3000 {
				return out
			}
			if e.IsDir() && skipDir(e.Name()) || strings.EqualFold(e.Name(), "desktop.ini") {
				continue
			}
			var mod int64
			if info, err := e.Info(); err == nil {
				mod = info.ModTime().Unix()
			}
			out = append(out, rawEntry{name: fold(e.Name()), path: filepath.Join(d, e.Name()), isDir: e.IsDir(), mod: mod})
		}
	}
	return out
}
