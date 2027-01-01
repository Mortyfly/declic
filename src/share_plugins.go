package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Connexions jointes à un fichier .declic : une page ou un raccourci partagé
// arrive avec les connexions installées dont il a besoin, sans ordre
// d'import à connaître.

// importPlugin : une connexion du fichier, telle qu'annoncée avant l'ajout.
type importPlugin struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Host      string `json:"host"`
	Installed bool   `json:"installed"` // déjà là : gardée telle quelle
	Update    bool   `json:"update"`    // déjà là, plus ancienne et à la même adresse : mise à jour
	Ready     bool   `json:"ready"`     // rien à régler : activée à l'ajout
	raw       []byte
	m         *PluginManifest
}

// importInfo : ce qu'un fichier .declic contient, montré avant l'ajout.
type importInfo struct {
	Items   []importItem   `json:"items"`
	Page    string         `json:"page,omitempty"`
	Plugins []importPlugin `json:"plugins"`
	Missing []string       `json:"missing"` // connexions nécessaires, ni jointes ni installées
}

func pluginKnown(id string) bool {
	if plugins == nil {
		return false
	}
	plugins.mu.Lock()
	defer plugins.mu.Unlock()
	return plugins.entries[id] != nil
}

// updatesPlugin : le fichier apporte une version plus récente d'une connexion
// installée, qui contacte exactement la même adresse, de la même façon. Sinon
// ses réglages et jetons pourraient partir ailleurs : on n'y touche pas.
func updatesPlugin(m *PluginManifest) bool {
	plugins.mu.Lock()
	defer plugins.mu.Unlock()
	e := plugins.entries[m.ID]
	if e == nil {
		return false
	}
	old := e.impl.Manifest()
	// Une adresse par défaut différente changerait aussi l'appli contactée.
	defaults := func(m *PluginManifest) map[string]string {
		out := map[string]string{}
		for _, f := range m.Settings {
			if strings.TrimSpace(f.Default) != "" && slices.ContainsFunc(tplVar.FindAllStringSubmatch(m.HTTP.Base, -1), func(v []string) bool { return v[1] == f.Key }) {
				out[f.Key] = f.Default
			}
		}
		return out
	}
	return old.Installed && old.HTTP != nil && old.HTTP.Base == m.HTTP.Base && maps.Equal(defaults(old), defaults(m)) && old.HTTP.Insecure == m.HTTP.Insecure && newerVersion(m.Version, old.Version)
}

// sharedPlugins vérifie les connexions jointes à un fichier.
func sharedPlugins(raws []json.RawMessage) ([]importPlugin, error) {
	if len(raws) > 20 {
		return nil, errors.New(T("trop de connexions dans le fichier"))
	}
	out := []importPlugin{}
	for _, raw := range raws {
		m, err := checkPluginFile(raw)
		if err != nil {
			return nil, err
		}
		ready, defaults := true, map[string]string{}
		for _, f := range m.Settings {
			defaults[f.Key] = firstNonEmpty(f.Default, "…")
			if f.Kind == "password" || strings.TrimSpace(f.Default) == "" {
				ready = false
			}
		}
		known := pluginKnown(m.ID)
		out = append(out, importPlugin{Update: known && updatesPlugin(m), ID: m.ID, Name: m.Name, Host: fill(m.HTTP.Base, defaults, nil), Installed: known, Ready: ready, raw: raw, m: m})
	}
	return out, nil
}

// installShared ajoute les connexions jointes qui manquent, et met à jour
// celles que updatesPlugin autorise (réglages et activation gardés).
func installShared(list []importPlugin) error {
	for _, p := range list {
		if p.Installed && !p.Update {
			continue
		}
		m, err := installPlugin(p.raw)
		if err != nil {
			return err
		}
		if p.Ready && !p.Installed {
			on := true
			if err := plugins.Configure(m.ID, &on, nil, nil); err != nil {
				return err
			}
		}
	}
	return nil
}

// itemPlugin : la connexion d'un widget (« w:p.ha.salon » → « ha »).
func itemPlugin(item string) string {
	rest, ok := strings.CutPrefix(item, "w:p.")
	if !ok {
		return ""
	}
	id, _, _ := strings.Cut(rest, ".")
	return id
}

// usedPlugins : les connexions dont ces raccourcis et cette page se servent.
func usedPlugins(list []*Shortcut, page *LauncherPage) []string {
	var out []string
	add := func(id string) {
		if id != "" && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	for _, sc := range list {
		for _, act := range sc.Actions {
			if id, _, ok := strings.Cut(act.Type, "."); ok {
				add(id)
			}
		}
	}
	if page != nil {
		for _, it := range append(slices.Clone(page.Items), page.PhoneItems...) {
			add(itemPlugin(it))
		}
		add(itemPlugin(page.Full))
	}
	return out
}

// pluginsToShare : le fichier des connexions installées (pas des intégrées, que
// chaque Declic a déjà) utilisées par ce qui est exporté. Les réglages et
// jetons n'y sont jamais.
func pluginsToShare(list []*Shortcut, page *LauncherPage) []json.RawMessage {
	var out []json.RawMessage
	for _, id := range usedPlugins(list, page) {
		if !pluginIDPattern.MatchString(id) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(pluginsDir(), id+".declicplugin"))
		if err == nil && json.Valid(b) {
			out = append(out, b)
		}
	}
	return out
}

// readShare lit un fichier .declic avec tout ce qu'il contient.
func readShare(data []byte) ([]*Shortcut, *LauncherPage, []importPlugin, error) {
	list, page, err := parseShareFull(data)
	if err != nil {
		return nil, nil, nil, err
	}
	var f shareFile
	_ = json.Unmarshal(data, &f)
	pl, err := sharedPlugins(f.Plugins)
	return list, page, pl, err
}

func describeShare(list []*Shortcut, page *LauncherPage, pl []importPlugin) importInfo {
	info := importInfo{Items: previewImport(list), Plugins: pl, Missing: []string{}}
	if info.Items == nil {
		info.Items = []importItem{}
	}
	if page != nil {
		info.Page = firstNonEmpty(strings.TrimSpace(page.Name), T("Page importée"))
	}
	for _, id := range usedPlugins(list, page) {
		if !pluginKnown(id) && !slices.ContainsFunc(pl, func(p importPlugin) bool { return p.ID == id }) {
			info.Missing = append(info.Missing, id)
		}
	}
	return info
}

// checkShareActions : chaque étape existe, ici ou dans une connexion jointe.
func checkShareActions(f *shareFile) error {
	joined := map[string]bool{}
	if len(f.Plugins) > 0 {
		pl, err := sharedPlugins(f.Plugins)
		if err != nil {
			return err
		}
		for _, p := range pl {
			for _, a := range p.m.Actions {
				joined[p.ID+"."+a.ID] = true
			}
		}
	}
	for _, sc := range f.Shortcuts {
		for _, act := range sc.Actions {
			if _, ok := defFor(act.Type); !ok && !joined[act.Type] {
				if id, _, isPlugin := strings.Cut(act.Type, "."); isPlugin && !pluginKnown(id) {
					return fmt.Errorf(T("« %s » a besoin de la connexion « %s » : l'installer d'abord (page Connexions)"), sc.Name, id)
				}
				return fmt.Errorf("« %s » utilise une action inconnue (%s) : une mise à jour de Declic est nécessaire", sc.Name, act.Type)
			}
		}
	}
	return nil
}
