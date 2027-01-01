package main

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Mesures des widgets de connexion : jauge, seuils d'alerte, curseur.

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
	// Une version plus ancienne de Declic ignore ces champs et montre la jauge.
	Slider *PluginSlider `json:"slider,omitempty"`
	Mute   *PluginMute   `json:"mute,omitempty"`
	Live   string        `json:"live,omitempty"` // état texte court, en petit sur la ligne
}

// PluginSlider : la mesure se règle. Action reçoit la valeur choisie dans son
// champ Param ; Params : ses autres champs, fixes.
type PluginSlider struct {
	Action string            `json:"action"`
	Param  string            `json:"param"`
	Params map[string]string `json:"params,omitempty"`
	Min    *float64          `json:"min,omitempty"`  // 0
	Max    *float64          `json:"max,omitempty"`  // 100
	Step   *float64          `json:"step,omitempty"` // 1
}

// PluginMute : le bouton au bout de la ligne, allumé quand State vaut oui.
type PluginMute struct {
	Action string            `json:"action"`
	Params map[string]string `json:"params,omitempty"`
	State  string            `json:"state"`
}

func (s *PluginSlider) bounds() (lo, hi, step float64) {
	lo, hi, step = 0, 100, 1
	if s.Min != nil {
		lo = *s.Min
	}
	if s.Max != nil {
		hi = *s.Max
	}
	if s.Step != nil {
		step = *s.Step
	}
	return lo, hi, step
}

// usable : des bornes qui tiennent debout. Une connexion installée avant que
// Declic les vérifie garde alors sa simple jauge.
func (s *PluginSlider) usable() bool {
	if s == nil {
		return false
	}
	lo, hi, step := s.bounds()
	return lo < hi && step > 0
}

// decimals : les chiffres après la virgule d'un nombre tel qu'il s'écrit.
func decimals(v float64) int {
	_, d, _ := strings.Cut(strconv.FormatFloat(v, 'f', -1, 64), ".")
	return len(d)
}

// text : la valeur ramenée dans les bornes et sur le pas, telle qu'elle part
// à l'appli : point décimal, sans reste de calcul (« 0.3 »).
func (s *PluginSlider) text(v float64) (string, error) {
	if math.IsNaN(v) || math.IsInf(v, 0) || !s.usable() {
		return "", errors.New(T("valeur invalide"))
	}
	lo, hi, step := s.bounds()
	last := math.Floor((hi-lo)/step + 1e-9) // dernier cran avant max
	n := max(0, min(last, math.Round((max(lo, min(hi, v))-lo)/step)))
	out, err := strconv.ParseFloat(strconv.FormatFloat(lo+n*step, 'f', max(decimals(lo), decimals(step)), 64), 64)
	if err != nil || math.IsNaN(out) || math.IsInf(out, 0) {
		return "", errors.New(T("valeur invalide"))
	}
	if out == 0 {
		out = 0 // jamais « -0 »
	}
	return strconv.FormatFloat(out, 'f', -1, 64), nil
}

// sliderCall : ce que le widget demande à la connexion, d'après son manifeste seul ;
// la demande ne donne qu'un numéro de mesure et une valeur.
func (wd *PluginWidget) sliderCall(i int, v float64) (*PluginCall, error) {
	if wd.Kind != "stats" || i < 0 || i >= len(wd.Values) || !wd.Values[i].Slider.usable() {
		return nil, errors.New(T("curseur inconnu"))
	}
	s := wd.Values[i].Slider
	txt, err := s.text(v)
	if err != nil {
		return nil, err
	}
	params := map[string]string{}
	maps.Copy(params, s.Params)
	params[s.Param] = txt
	return &PluginCall{Action: s.Action, Params: params}, nil
}

func (wd *PluginWidget) muteCall(i int) (*PluginCall, error) {
	if wd.Kind != "stats" || i < 0 || i >= len(wd.Values) || wd.Values[i].Mute == nil {
		return nil, errors.New(T("bouton inconnu"))
	}
	m := wd.Values[i].Mute
	return &PluginCall{Action: m.Action, Params: m.Params}, nil
}

var leadingNumber = regexp.MustCompile(`[-−]?\d+(?:[.,]\d+)?`)

// stateNumber : le premier nombre d'un état (« ≈ 87 », « 33,8 »).
func stateNumber(s string) (float64, bool) {
	n := leadingNumber.FindString(s)
	if n == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(strings.NewReplacer(",", ".", "−", "-").Replace(n), 64)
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

// sliderView : ce que l'interface dessine. Pos nil : position inconnue
// (appli fermée, état illisible), le curseur est inactif.
type sliderView struct {
	Pos  *float64 `json:"pos"`
	Min  float64  `json:"min"`
	Max  float64  `json:"max"`
	Step float64  `json:"step"`
	Own  bool     `json:"own"` // la valeur affichée est la position (pas un texte à part)
}

type muteView struct {
	On  bool `json:"on"`
	Off bool `json:"off"` // état inconnu : bouton inactif
}

type statValue struct {
	Label string `json:"label"`
	Value string `json:"value"`
	Unit  string `json:"unit,omitempty"`
	Pct   int    `json:"pct"`
	Hot   bool   `json:"hot"`

	Slider *sliderView `json:"slider,omitempty"`
	Mute   *muteView   `json:"mute,omitempty"`
	Live   string      `json:"live,omitempty"`
}

func statValues(plugin string, wd *PluginWidget) []statValue {
	out := []statValue{}
	for _, v := range wd.Values {
		s, _ := plugins.State(plugin + "." + v.State)
		pct, hot := v.read(plugin, v.State)
		sv := statValue{Label: T(v.Label), Value: s, Unit: v.Unit, Pct: pct, Hot: hot}
		if v.Slider.usable() {
			sl := &sliderView{Own: v.Level == ""}
			sl.Min, sl.Max, sl.Step = v.Slider.bounds()
			st := v.State
			if v.Level != "" {
				st = v.Level
			}
			if raw, ok := plugins.Fresh(plugin + "." + st); ok {
				if n, ok := stateNumber(raw); ok {
					n = max(sl.Min, min(sl.Max, n))
					sl.Pos = &n
				}
			}
			sv.Slider = sl
		}
		if v.Mute != nil {
			raw, ok := plugins.Fresh(plugin + "." + v.Mute.State)
			sv.Mute = &muteView{On: ok && isYes(raw), Off: !ok}
		}
		if v.Live != "" {
			if raw, ok := plugins.Fresh(plugin + "." + v.Live); ok {
				if r := []rune(strings.TrimSpace(raw)); len(r) > 40 {
					sv.Live = string(r[:40])
				} else {
					sv.Live = string(r)
				}
			}
		}
		out = append(out, sv)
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

// checkWidgetStates : un widget relié à un état absent, ou un curseur mal
// décrit, se signale à l'installation, pas par une case vide sur le téléphone. Pas au démarrage :
// une connexion déjà installée continue de marcher.
func checkWidgetStates(m *PluginManifest) error {
	states := map[string]bool{}
	for _, st := range m.States {
		states[st.ID] = true
	}
	action := func(w PluginWidget, id string) (*PluginAction, error) {
		for i := range m.Actions {
			if m.Actions[i].ID == id {
				return &m.Actions[i], nil
			}
		}
		return nil, fmt.Errorf(T("widget « %s » : action « %s » inconnue"), w.ID, id)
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
			if err := known(w, v.State, v.Level, v.Live); err != nil {
				return err
			}
			if s := v.Slider; s != nil {
				a, err := action(w, s.Action)
				if err != nil {
					return err
				}
				if s.Param == "" || !slices.ContainsFunc(a.Fields, func(f Field) bool { return f.Key == s.Param }) {
					return fmt.Errorf(T("widget « %s » : l'action « %s » n'a pas de champ « %s » (slider.param)"), w.ID, s.Action, s.Param)
				}
				lo, hi, step := s.bounds()
				if lo >= hi {
					return fmt.Errorf(T("widget « %s » : curseur « %s », min doit être plus petit que max"), w.ID, v.Label)
				}
				if step <= 0 {
					return fmt.Errorf(T("widget « %s » : curseur « %s », step doit être plus grand que 0"), w.ID, v.Label)
				}
			}
			if v.Mute != nil {
				if _, err := action(w, v.Mute.Action); err != nil {
					return err
				}
				if v.Mute.State == "" {
					return fmt.Errorf(T("widget « %s » : bouton muet sans état (mute.state)"), w.ID)
				}
				if err := known(w, v.Mute.State); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
