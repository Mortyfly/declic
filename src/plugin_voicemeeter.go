package main

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Voicemeeter (VB-Audio) : couper, régler le volume des entrées et sorties,
// par la bibliothèque « VoicemeeterRemote » installée avec Voicemeeter.

var vmTargets = []string{"Strip[0]", "Strip[1]", "Strip[2]", "Strip[3]", "Strip[4]", "Bus[0]", "Bus[1]", "Bus[2]", "Bus[3]", "Bus[4]"}

var voicemeeterManifest = &PluginManifest{
	ID: "voicemeeter", Name: "Voicemeeter", Version: "1.0", Author: "Declic", Glyph: "mic", Color: "#2C3E50",
	Description: "Couper ou régler les entrées (Strip) et sorties (Bus) de Voicemeeter.",
	Help:        "Voicemeeter doit être installé et ouvert. Strip[0] est la première entrée, Bus[0] la sortie A1.",
	Settings:    []Field{},
	Actions: []PluginAction{
		{ID: "mute", Name: "Couper ou rétablir (Voicemeeter)", Glyph: "micoff", Summary: "{target} : {op}",
			Description: "Coupe ou rétablit une entrée ou une sortie.",
			Fields: []Field{{Key: "target", Label: "Entrée ou sortie", Kind: "text", Default: "Strip[0]", Suggest: "targets"},
				{Key: "op", Label: "Action", Kind: "select", Default: "toggle", Options: opts("toggle", "Couper ou rétablir", "on", "Couper", "off", "Rétablir")}}},
		{ID: "gain", Name: "Volume (Voicemeeter)", Glyph: "volume", Summary: "{target} : {db} dB",
			Description: "Règle le volume d'une entrée ou d'une sortie, en décibels (-60 à +12).",
			Fields: []Field{{Key: "target", Label: "Entrée ou sortie", Kind: "text", Default: "Strip[0]", Suggest: "targets"},
				{Key: "db", Label: "Volume (dB)", Kind: "text", Template: true, Default: "0"}}},
		{ID: "script", Name: "Commande Voicemeeter (avancé)", Glyph: "code", Summary: "{script}",
			Description: "Une ou plusieurs commandes Voicemeeter, séparées par ; (Strip[1].A1=1; Bus[0].Gain=-6).",
			Fields:      []Field{{Key: "script", Label: "Commandes", Kind: "text", Template: true, Placeholder: "Strip[0].Mute=1"}}},
	},
	States: []PluginState{
		{ID: "in1_mute", Name: "Entrée 1 coupée", Kind: "bool", OnName: "Micro coupé", OffName: "Micro", OnColor: "#FF3B30", Glyph: "micoff",
			SetOn:  &PluginCall{Action: "mute", Params: map[string]string{"target": "Strip[0]", "op": "on"}},
			SetOff: &PluginCall{Action: "mute", Params: map[string]string{"target": "Strip[0]", "op": "off"}}},
		{ID: "a1_mute", Name: "Sortie A1 coupée", Kind: "bool", OnName: "A1 coupée", OffName: "A1", OnColor: "#FF3B30", Glyph: "mute",
			SetOn:  &PluginCall{Action: "mute", Params: map[string]string{"target": "Bus[0]", "op": "on"}},
			SetOff: &PluginCall{Action: "mute", Params: map[string]string{"target": "Bus[0]", "op": "off"}}},
	},
	Events: []PluginEvent{},
	Widgets: []PluginWidget{
		{ID: "micro", Name: "Entrée 1", Kind: "toggle", State: "in1_mute", Glyph: "mic"},
		{ID: "a1", Name: "Sortie A1", Kind: "toggle", State: "a1_mute", Glyph: "volume"},
	},
}

type voicemeeterPlugin struct {
	mu     sync.Mutex
	cancel context.CancelFunc
}

var voicemeeterPluginImpl = registerBuiltin(&voicemeeterPlugin{})

func (v *voicemeeterPlugin) Manifest() *PluginManifest { return voicemeeterManifest }

func (v *voicemeeterPlugin) Start(settings map[string]string, host *pluginHost) {
	ctx, cancel := context.WithCancel(context.Background())
	v.mu.Lock()
	v.cancel = cancel
	v.mu.Unlock()
	safeGo("voicemeeter", func() {
		defer vmLogout()
		for {
			err := vmLogin()
			if err == nil {
				var m float32
				if m, err = vmGet("Strip[0].Mute"); err == nil {
					host.SetBool("in1_mute", m >= 0.5)
					if m, err = vmGet("Bus[0].Mute"); err == nil {
						host.SetBool("a1_mute", m >= 0.5)
					}
				}
			}
			if err != nil {
				host.Status("waiting", err.Error())
			} else {
				host.Status("ok", "")
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(1500 * time.Millisecond):
			}
		}
	})
}

func (v *voicemeeterPlugin) Stop() {
	v.mu.Lock()
	if v.cancel != nil {
		v.cancel()
		v.cancel = nil
	}
	v.mu.Unlock()
}

var vmTargetPattern = regexp.MustCompile(`^(Strip|Bus)\[[0-7]\]$`)

func vmTarget(s string) (string, error) {
	s = strings.TrimSpace(s)
	if v, _, ok := strings.Cut(s, " — "); ok {
		s = strings.TrimSpace(v)
	}
	if !vmTargetPattern.MatchString(s) {
		return "", fmt.Errorf(T("entrée ou sortie invalide « %s » (Strip[0] à Strip[7], Bus[0] à Bus[7])"), s)
	}
	return s, nil
}

func (v *voicemeeterPlugin) Do(ctx context.Context, action string, params map[string]string) (string, error) {
	if err := vmLogin(); err != nil {
		return "", err
	}
	switch action {
	case "mute":
		t, err := vmTarget(params["target"])
		if err != nil {
			return "", err
		}
		val := "1"
		switch params["op"] {
		case "off":
			val = "0"
		case "on":
		default:
			cur, err := vmGet(t + ".Mute")
			if err != nil {
				return "", err
			}
			if cur >= 0.5 {
				val = "0"
			}
		}
		return "", vmSet(t + ".Mute=" + val)
	case "gain":
		t, err := vmTarget(params["target"])
		if err != nil {
			return "", err
		}
		db, ok := parseNumber(strings.TrimSpace(params["db"]))
		if !ok || db < -60 || db > 12 {
			return "", errors.New(T("volume entre -60 et 12 dB"))
		}
		return "", vmSet(fmt.Sprintf("%s.Gain=%.1f", t, db))
	case "script":
		sc := strings.TrimSpace(params["script"])
		if sc == "" {
			return "", errors.New(T("commande vide"))
		}
		return "", vmSet(sc)
	}
	return "", errors.New(T("action inconnue"))
}

func (v *voicemeeterPlugin) Options(ctx context.Context, source string) ([]string, error) {
	if source != "targets" {
		return nil, nil
	}
	var out []string
	for _, t := range vmTargets {
		label := T("entrée")
		if strings.HasPrefix(t, "Bus") {
			label = T("sortie")
		}
		n := t[strings.Index(t, "[")+1 : len(t)-1]
		if strings.HasPrefix(t, "Bus") {
			out = append(out, fmt.Sprintf("%s — %s %s", t, label, map[string]string{"0": "A1", "1": "A2", "2": "A3", "3": "B1", "4": "B2"}[n]))
		} else {
			out = append(out, fmt.Sprintf("%s — %s %d", t, label, int(n[0]-'0')+1))
		}
	}
	return out, nil
}
