package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Données des widgets (Accueil et téléphone) : volume, mélangeur, réseau,
// météo, OBS, variables gardées, presse-papier.

func widgetRoutes2(api *http.ServeMux) {
	api.HandleFunc("GET /api/volume", func(w http.ResponseWriter, r *http.Request) {
		lvl, muted, err := plat.MasterVolume()
		out := map[string]any{"level": lvl, "muted": muted}
		if err != nil {
			out["error"] = err.Error()
		}
		if r.URL.Query().Get("apps") != "" {
			s, _ := plat.AudioSessions()
			out["apps"] = s
		}
		writeJSON(w, 200, out)
	})
	api.HandleFunc("POST /api/volume", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			App   string `json:"app"`
			Level *int   `json:"level"`
			Muted *bool  `json:"muted"`
		}
		if err := readJSON(r, &body); err != nil {
			writeErr(w, 400, T("données invalides"))
			return
		}
		var err error
		if body.App != "" {
			lvl, mute := -1, -1
			if body.Level != nil {
				lvl = max(0, min(100, *body.Level))
			}
			if body.Muted != nil {
				mute = 0
				if *body.Muted {
					mute = 1
				}
			}
			err = plat.SetSessionVolume(body.App, lvl, mute)
		} else {
			if body.Level != nil {
				err = plat.SetMasterVolume(*body.Level)
			}
			if err == nil && body.Muted != nil {
				err = plat.SetAudioMuted(false, *body.Muted)
				buttons.forget("sound")
			}
		}
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	api.HandleFunc("GET /api/net", func(w http.ResponseWriter, r *http.Request) {
		n := plat.NetRates()
		n.IP = localIPv4()
		n.SSID = plat.WifiSSID()
		netPast.add(n.Down, n.Up)
		if r.URL.Query().Get("more") == "" {
			writeJSON(w, 200, n)
			return
		}
		writeJSON(w, 200, map[string]any{"now": n, "past": netPast.list()})
	})
	api.HandleFunc("GET /api/weather", func(w http.ResponseWriter, r *http.Request) {
		wi, err := cachedWeather(r.URL.Query().Get("city"))
		if err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		writeJSON(w, 200, wi)
	})
	api.HandleFunc("GET /api/weather/days", func(w http.ResponseWriter, r *http.Request) {
		f, err := cachedForecast(r.URL.Query().Get("city"))
		if err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		writeJSON(w, 200, f)
	})
	api.HandleFunc("GET /api/vars", func(w http.ResponseWriter, r *http.Request) {
		name := foldName(r.URL.Query().Get("name"))
		all := globals.All()
		if name != "" {
			v, ok := all[name]
			writeJSON(w, 200, map[string]any{"name": name, "value": v.Value, "at": v.At, "found": ok})
			return
		}
		writeJSON(w, 200, all)
	})
	// Widgets déclarés par une connexion (« w:p.ha.salon ») : Declic les dessine.
	api.HandleFunc("GET /api/pwidget", func(w http.ResponseWriter, r *http.Request) {
		full := r.URL.Query().Get("id")
		wd, m, ok := plugins.Widget(full)
		if !ok {
			// Page pleine d'une connexion retirée, ou d'un widget disparu dans une
			// mise à jour : la vue l'explique, et revient si le widget revient.
			if r.URL.Query().Get("page") != "" {
				id, _, _ := strings.Cut(full, ".")
				writeJSON(w, 200, map[string]any{"gone": true, "installed": pluginKnown(id), "plugin": id})
				return
			}
			writeErr(w, 404, T("widget introuvable"))
			return
		}
		out := map[string]any{"name": T(wd.Name), "kind": wd.Kind, "unit": wd.Unit, "plugin": m.Name}
		if m.HTTP != nil && m.HTTP.Every >= 1 {
			out["every"] = m.HTTP.Every // relu souvent : le widget suit le même rythme
		}
		if msg := plugins.trouble(m.ID); msg != "" {
			out["trouble"] = msg
		}
		if wd.State != "" {
			v, running := plugins.State(m.ID + "." + wd.State)
			out["value"], out["on"], out["off"] = v, isYes(v), !running
		} else {
			out["off"] = !pluginRunning(m.ID)
		}
		if wd.Kind == "value" {
			out["pct"], out["hot"] = wd.read(m.ID, wd.State)
		}
		if wd.Kind == "stats" {
			out["values"] = statValues(m.ID, wd)
		}
		labels, active, alert, pin := []string{}, []bool{}, []bool{}, []bool{}
		for _, b := range wd.Buttons {
			labels = append(labels, T(b.Label))
			on := false
			if b.State != "" {
				v, _ := plugins.State(m.ID + "." + b.State)
				on = (b.Is == "" && isYes(v)) || (b.Is != "" && v == b.Is)
			}
			active = append(active, on)
			alert = append(alert, b.Alert)
			pin = append(pin, b.Pin)
		}
		out["buttons"], out["active"], out["alert"], out["pin"] = labels, active, alert, pin
		writeJSON(w, 200, out)
	})
	api.HandleFunc("POST /api/pwidget", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ID     string   `json:"id"`
			Button *int     `json:"button"` // pointeurs : un champ absent n'est pas l'indice 0
			Toggle bool     `json:"toggle"`
			Slider *int     `json:"slider"`
			Value  *float64 `json:"value"`
			Mute   *int     `json:"mute"`
		}
		if err := readJSON(r, &body); err != nil {
			writeErr(w, 400, T("données invalides"))
			return
		}
		wd, m, ok := plugins.Widget(body.ID)
		if !ok {
			writeErr(w, 404, T("widget introuvable"))
			return
		}
		var call *PluginCall
		var bad error
		if body.Slider != nil {
			if bad = errors.New(T("valeur invalide")); body.Value != nil {
				call, bad = wd.sliderCall(*body.Slider, *body.Value)
			}
		} else if body.Mute != nil {
			call, bad = wd.muteCall(*body.Mute)
		} else if body.Toggle && wd.Kind == "toggle" {
			v, _ := plugins.State(m.ID + "." + wd.State)
			for _, st := range m.States {
				if st.ID == wd.State {
					call = st.SetOn
					if isYes(v) {
						call = st.SetOff
					}
				}
			}
		} else if body.Button != nil && *body.Button >= 0 && *body.Button < len(wd.Buttons) {
			b := wd.Buttons[*body.Button]
			call = &PluginCall{Action: b.Action, Params: b.Params}
		}
		if bad != nil {
			writeErr(w, 400, bad.Error())
			return
		}
		if call == nil {
			writeErr(w, 400, T("rien à faire pour ce widget"))
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		res, err := plugins.Do(ctx, m.ID, call.Action, call.Params)
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, map[string]string{"result": res})
	})
	api.HandleFunc("GET /api/obs", func(w http.ResponseWriter, r *http.Request) {
		st := func(k string) string { v, _ := plugins.State("obs." + k); return v }
		out := map[string]any{"connected": isYes(st("connected")), "scene": st("scene"), "recording": isYes(st("recording")),
			"streaming": isYes(st("streaming")), "paused": isYes(st("paused")), "scenes": []string{}}
		if _, ok := plugins.State("obs.connected"); !ok {
			out["off"] = true // connexion OBS désactivée dans Declic
		} else if r.URL.Query().Get("scenes") != "" && isYes(st("connected")) {
			plugins.mu.Lock()
			e := plugins.entries["obs"]
			running := e != nil && e.running
			plugins.mu.Unlock()
			if running {
				ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
				if list, err := e.impl.Options(ctx, "scenes"); err == nil {
					out["scenes"] = list
				}
				cancel()
			}
		}
		writeJSON(w, 200, out)
	})
	api.HandleFunc("POST /api/obs/{op}", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Scene string `json:"scene"`
		}
		_ = readJSON(r, &body)
		action, params := "", map[string]string{}
		switch r.PathValue("op") {
		case "record":
			action, params["op"] = "record", "toggle"
		case "pause":
			action, params["op"] = "record", "togglepause"
		case "stream":
			action, params["op"] = "stream", "toggle"
		case "replay":
			action, params["op"] = "replay", "save"
		case "scene":
			action, params["scene"] = "scene", body.Scene
		default:
			writeErr(w, 400, T("commande inconnue"))
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		defer cancel()
		if _, err := plugins.Do(ctx, "obs", action, params); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
}

// localIPv4 : l'adresse du PC sur le réseau local.
func localIPv4() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return ""
	}
	for _, a := range addrs {
		if ipn, ok := a.(*net.IPNet); ok && !ipn.IP.IsLoopback() && ipn.IP.To4() != nil && !ipn.IP.IsLinkLocalUnicast() {
			return ipn.IP.String()
		}
	}
	return ""
}

var weatherCache struct {
	sync.Mutex
	m map[string]struct {
		at time.Time
		wi WeatherInfo
	}
}

// cachedWeather : une demande par ville toutes les 10 minutes au plus.
func cachedWeather(city string) (WeatherInfo, error) {
	key := strings.ToLower(strings.TrimSpace(city))
	weatherCache.Lock()
	if weatherCache.m == nil {
		weatherCache.m = map[string]struct {
			at time.Time
			wi WeatherInfo
		}{}
	}
	c, ok := weatherCache.m[key]
	weatherCache.Unlock()
	if ok && time.Since(c.at) < 10*time.Minute {
		return c.wi, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	wi, err := weatherData(ctx, city)
	if err != nil {
		return wi, err
	}
	weatherCache.Lock()
	weatherCache.m[key] = struct {
		at time.Time
		wi WeatherInfo
	}{time.Now(), wi}
	weatherCache.Unlock()
	return wi, nil
}

func pluginRunning(id string) bool {
	if plugins == nil {
		return false
	}
	plugins.mu.Lock()
	defer plugins.mu.Unlock()
	e := plugins.entries[id]
	return e != nil && e.running
}
