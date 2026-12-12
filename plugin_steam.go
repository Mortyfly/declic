package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Steam : lancer un jeu installé, ouvrir la bibliothèque ; savoir si Steam
// est ouvert et quel jeu tourne (automatisations « quand un jeu démarre »).

var steamManifest = &PluginManifest{
	ID: "steam", Name: "Steam", Version: "1.0", Author: "Déclic", Glyph: "game", Color: "#1B2838",
	Description: "Lancer un jeu Steam, ouvrir la bibliothèque ; savoir quel jeu tourne.",
	Help:        "Rien à régler : Déclic lit la liste des jeux installés par Steam.",
	Settings:    []Field{},
	Actions: []PluginAction{
		{ID: "launch", Name: "Lancer un jeu Steam", Glyph: "game", Summary: "{game}",
			Description: "Lance un jeu installé (son nom, ou son numéro Steam).",
			Fields:      []Field{{Key: "game", Label: "Jeu", Kind: "text", Template: true, Suggest: "games", Placeholder: "Counter-Strike 2, Hades…"}}},
		{ID: "open", Name: "Ouvrir Steam", Glyph: "game", Summary: "{view}", Description: "Ouvre Steam sur la bibliothèque, le magasin, les amis ou Big Picture.",
			Fields: []Field{{Key: "view", Label: "Où", Kind: "select", Default: "games", Options: opts("games", "Bibliothèque", "store", "Magasin", "friends", "Amis", "downloads", "Téléchargements", "bigpicture", "Big Picture")}}},
		{ID: "current", Name: "Jeu en cours (Steam)", Glyph: "game", Produces: true, Description: "Le nom du jeu Steam qui tourne (vide sinon).", Fields: []Field{}},
	},
	States: []PluginState{
		{ID: "running", Name: "Steam ouvert", Kind: "bool"},
		{ID: "playing", Name: "Un jeu tourne", Kind: "bool"},
		{ID: "game", Name: "Jeu en cours", Kind: "text"},
	},
	Events: []PluginEvent{
		{ID: "game_started", Name: "Quand un jeu Steam démarre", Match: "Nom du jeu (vide = tous)", Description: "Le nom du jeu est dans {{entrée}}."},
		{ID: "game_stopped", Name: "Quand un jeu Steam s'arrête", Match: "Nom du jeu (vide = tous)", Description: "Le nom du jeu est dans {{entrée}}."},
	},
	Widgets: []PluginWidget{{ID: "jeu", Name: "Jeu en cours", Kind: "value", State: "game", Glyph: "game"}},
}

type steamPlugin struct {
	mu     sync.Mutex
	host   *pluginHost
	cancel context.CancelFunc
	games  []steamGame
	gameAt time.Time
}

type steamGame struct {
	ID   string
	Name string
}

var steamPluginImpl = registerBuiltin(&steamPlugin{})

func (s *steamPlugin) Manifest() *PluginManifest { return steamManifest }

func (s *steamPlugin) Start(settings map[string]string, host *pluginHost) {
	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	s.host, s.cancel = host, cancel
	s.mu.Unlock()
	safeGo("steam", func() {
		last := ""
		for {
			cur := s.poll(host, last)
			last = cur
			select {
			case <-ctx.Done():
				return
			case <-time.After(4 * time.Second):
			}
		}
	})
}

func (s *steamPlugin) Stop() {
	s.mu.Lock()
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	s.mu.Unlock()
}

// poll : Steam ouvert, et le jeu en cours ; renvoie le jeu (nom).
func (s *steamPlugin) poll(host *pluginHost, last string) string {
	names, _ := plat.ProcessNames()
	running := names["steam.exe"] || names["steam"]
	host.SetBool("running", running)
	game := ""
	if id := steamRunningApp(); id != "" && id != "0" {
		game = s.nameOf(id)
	}
	host.SetBool("playing", game != "")
	host.SetState("game", game)
	if steamRoot() == "" {
		host.Status("waiting", T("Steam n'est pas installé sur ce PC."))
	} else {
		host.Status("ok", "")
	}
	if game != last {
		if last != "" {
			host.Fire("game_stopped", last, last)
		}
		if game != "" {
			host.Fire("game_started", game, game)
		}
	}
	return game
}

func (s *steamPlugin) list() []steamGame {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.games == nil || time.Since(s.gameAt) > 5*time.Minute {
		s.games, s.gameAt = steamGames(steamRoot()), time.Now()
	}
	return s.games
}

func (s *steamPlugin) nameOf(id string) string {
	for _, g := range s.list() {
		if g.ID == id {
			return g.Name
		}
	}
	return "Steam " + id
}

func (s *steamPlugin) Do(ctx context.Context, action string, params map[string]string) (string, error) {
	switch action {
	case "launch":
		q := strings.TrimSpace(params["game"])
		if v, _, ok := strings.Cut(q, " — "); ok {
			q = strings.TrimSpace(v)
		}
		if q == "" {
			return "", errors.New(T("jeu à choisir"))
		}
		id := ""
		if _, err := strconv.Atoi(q); err == nil {
			id = q
		} else {
			fq := fold(q)
			for _, g := range s.list() {
				if fold(g.Name) == fq {
					id = g.ID
					break
				}
			}
			if id == "" {
				for _, g := range s.list() {
					if strings.Contains(fold(g.Name), fq) {
						id = g.ID
						break
					}
				}
			}
		}
		if id == "" {
			return "", fmt.Errorf(T("jeu Steam introuvable : %s"), q)
		}
		return s.nameOf(id), plat.Open("steam://rungameid/"+id, "")
	case "open":
		v := params["view"]
		if v == "" {
			v = "games"
		}
		return "", plat.Open("steam://open/"+v, "")
	case "current":
		if id := steamRunningApp(); id != "" && id != "0" {
			return s.nameOf(id), nil
		}
		return "", nil
	}
	return "", errors.New(T("action inconnue"))
}

func (s *steamPlugin) Options(ctx context.Context, source string) ([]string, error) {
	if source != "games" {
		return nil, nil
	}
	var out []string
	for _, g := range s.list() {
		out = append(out, g.Name)
	}
	return out, nil
}

var vdfPair = regexp.MustCompile(`"([^"]+)"\s+"([^"]*)"`)

// steamGames : les jeux installés, d'après les bibliothèques de Steam.
func steamGames(root string) []steamGame {
	if root == "" {
		return []steamGame{}
	}
	libs := []string{root}
	if b, err := os.ReadFile(filepath.Join(root, "steamapps", "libraryfolders.vdf")); err == nil {
		for _, m := range vdfPair.FindAllStringSubmatch(string(b), -1) {
			if m[1] == "path" {
				libs = append(libs, strings.ReplaceAll(m[2], `\\`, `\`))
			}
		}
	}
	seen := map[string]bool{}
	var out []steamGame
	for _, lib := range libs {
		files, _ := filepath.Glob(filepath.Join(lib, "steamapps", "appmanifest_*.acf"))
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil {
				continue
			}
			var g steamGame
			for _, m := range vdfPair.FindAllStringSubmatch(string(b), 20) {
				switch m[1] {
				case "appid":
					g.ID = m[2]
				case "name":
					g.Name = m[2]
				}
			}
			low := strings.ToLower(g.Name)
			if g.ID == "" || g.Name == "" || seen[g.ID] || g.ID == "228980" || strings.Contains(low, "redistributable") || strings.Contains(low, "steamworks") || strings.Contains(low, "proton") {
				continue
			}
			seen[g.ID] = true
			out = append(out, g)
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}
