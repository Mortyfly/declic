package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// Variables gardées : une étape « Définir une variable » cochée « Garder »
// laisse sa valeur ici, lisible par les autres raccourcis ({{nom}}) et par
// le widget « Variable ».

type GlobalVar struct {
	Value string `json:"value"`
	At    int64  `json:"at"`
}

type globalStore struct {
	mu     sync.Mutex
	loaded bool
	m      map[string]GlobalVar
}

var globals globalStore

func (g *globalStore) path() string { return filepath.Join(dataDir(), "variables.json") }

func (g *globalStore) loadLocked() {
	if g.loaded {
		return
	}
	g.loaded = true
	g.m = map[string]GlobalVar{}
	if loadJSON(g.path(), &g.m) != nil || g.m == nil {
		g.m = map[string]GlobalVar{}
	}
}

func (g *globalStore) Get(name string) (string, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.loadLocked()
	v, ok := g.m[name]
	return v.Value, ok
}

func (g *globalStore) Set(name, value string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.loadLocked()
	if len(value) > 64<<10 {
		value = value[:64<<10]
	}
	g.m[name] = GlobalVar{Value: value, At: time.Now().UnixMilli()}
	if len(g.m) > 500 { // les plus anciennes s'en vont
		type kv struct {
			k  string
			at int64
		}
		var all []kv
		for k, v := range g.m {
			all = append(all, kv{k, v.At})
		}
		sort.Slice(all, func(i, j int) bool { return all[i].at < all[j].at })
		for _, x := range all[:len(all)-500] {
			delete(g.m, x.k)
		}
	}
	b, _ := json.MarshalIndent(g.m, "", " ")
	_ = os.MkdirAll(filepath.Dir(g.path()), 0o700)
	_ = writeFileAtomic(g.path(), b)
}

func (g *globalStore) All() map[string]GlobalVar {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.loadLocked()
	out := make(map[string]GlobalVar, len(g.m))
	for k, v := range g.m {
		out[k] = v
	}
	return out
}
