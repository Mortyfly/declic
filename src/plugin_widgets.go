package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Mesures des widgets de connexion : jauge et seuils d'alerte.

// PluginLevel : jauge (Max) et alerte (AlertAbove, AlertBelow) d'une mesure.
// Level : l'état chiffré qui les règle, quand celui affiché est un texte
// (« 9,2 / 10,6 »).
type PluginLevel struct {
	Level      string   `json:"level,omitempty"`
	Max        float64  `json:"max,omitempty"`
	AlertAbove *float64 `json:"alertAbove,omitempty"`
	AlertBelow *float64 `json:"alertBelow,omitempty"`
}

// PluginValue : une mesure d'un widget « stats ».
type PluginValue struct {
	Label string `json:"label"`
	State string `json:"state"`
	Unit  string `json:"unit,omitempty"`
	PluginLevel
}

var leadingNumber = regexp.MustCompile(`-?\d+(?:[.,]\d+)?`)

// stateNumber : le premier nombre d'un état (« ≈ 87 », « 33,8 »).
func stateNumber(s string) (float64, bool) {
	n := leadingNumber.FindString(s)
	if n == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(strings.Replace(n, ",", ".", 1), 64)
	return v, err == nil
}

// read : remplissage de la jauge (0 à 100, -1 sans jauge) et alerte.
func (l PluginLevel) read(plugin, state string) (pct int, hot bool) {
	if l.Level != "" {
		state = l.Level
	}
	raw, _ := plugins.State(plugin + "." + state)
	v, ok := stateNumber(raw)
	pct = -1
	if l.Max > 0 {
		pct = 0
		if ok {
			pct = int(max(0, min(100, 100*v/l.Max)))
		}
	}
	return pct, ok && (l.AlertAbove != nil && v >= *l.AlertAbove || l.AlertBelow != nil && v < *l.AlertBelow)
}

type statValue struct {
	Label string `json:"label"`
	Value string `json:"value"`
	Unit  string `json:"unit,omitempty"`
	Pct   int    `json:"pct"`
	Hot   bool   `json:"hot"`
}

func statValues(plugin string, wd *PluginWidget) []statValue {
	out := []statValue{}
	for _, v := range wd.Values {
		s, _ := plugins.State(plugin + "." + v.State)
		pct, hot := v.read(plugin, v.State)
		out = append(out, statValue{Label: T(v.Label), Value: s, Unit: v.Unit, Pct: pct, Hot: hot})
	}
	return out
}

// checkWidgets : types de widgets connus.
func checkWidgets(m *PluginManifest) error {
	for _, w := range m.Widgets {
		switch w.Kind {
		case "value", "toggle", "buttons":
		case "stats":
			if len(w.Values) == 0 || len(w.Values) > 24 {
				return fmt.Errorf(T("widget « %s » : de 1 à 24 mesures dans values"), w.ID)
			}
		default:
			return fmt.Errorf(T("widget « %s » : type value, stats, toggle ou buttons"), w.ID)
		}
	}
	return nil
}

// checkWidgetStates : un widget relié à un état absent se signale à
// l'installation, pas par une case vide sur le téléphone. Pas au démarrage :
// une connexion déjà installée continue de marcher.
func checkWidgetStates(m *PluginManifest) error {
	states := map[string]bool{}
	for _, st := range m.States {
		states[st.ID] = true
	}
	known := func(w PluginWidget, ids ...string) error {
		for _, id := range ids {
			if id != "" && !states[id] {
				return fmt.Errorf(T("widget « %s » : état « %s » inconnu"), w.ID, id)
			}
		}
		return nil
	}
	for _, w := range m.Widgets {
		if err := known(w, w.State, w.Level); err != nil {
			return err
		}
		for _, v := range w.Values {
			if v.State == "" {
				return fmt.Errorf(T("widget « %s » : mesure sans état (state)"), w.ID)
			}
			if err := known(w, v.State, v.Level); err != nil {
				return err
			}
		}
	}
	return nil
}
