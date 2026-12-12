package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

// Extensions du mini-lanceur : « ia une question », « ha salon »… déclarées
// par les connexions (section « launcher » du manifeste).

func (l *Launcher) searchExtensions(raw string) []*LItem {
	q := strings.TrimSpace(raw)
	var out []*LItem
	for _, x := range plugins.LauncherExts() {
		kw := strings.ToLower(x.Keyword)
		head, rest, _ := strings.Cut(q, " ")
		switch {
		case strings.EqualFold(head, kw) && strings.TrimSpace(rest) != "":
			rest = strings.TrimSpace(rest)
			title := T(x.Name) + " : " + rest
			out = append(out, &LItem{ID: "ext:" + x.Plugin + "." + x.ID + ":" + rest, Kind: "ext", Title: title, Sub: x.Name,
				Glyph: firstNonEmpty(x.Glyph, "robot"), score: 200, target: rest, extra: x.Plugin + "." + x.ID,
				Actions: []LAction{{ID: "open", Label: T("Envoyer"), Glyph: "send", Keys: "Entrée"}}})
		case len(q) >= 2 && strings.HasPrefix(kw, strings.ToLower(q)) && !strings.Contains(q, " "):
			// Rappel : le mot-clé est en train d'être tapé.
			hint := firstNonEmpty(T(x.Hint), T("taper la demande après le mot-clé"))
			out = append(out, &LItem{ID: "exthint:" + x.Plugin + "." + x.ID, Kind: "exthint", Title: x.Keyword + " … — " + T(x.Name), Sub: hint,
				Glyph: firstNonEmpty(x.Glyph, "robot"), score: 30, target: x.Keyword + " ", Actions: []LAction{{ID: "open", Label: T("Compléter"), Keys: "Entrée"}}})
		}
	}
	return out
}

func extByID(id string) (LauncherExt, bool) {
	for _, x := range plugins.LauncherExts() {
		if x.Plugin+"."+x.ID == id {
			return x, true
		}
	}
	return LauncherExt{}, false
}

// ExtResult : la réponse d'une extension, à afficher dans le mini-lanceur.
type ExtResult struct {
	Mode   string        `json:"mode"`
	Title  string        `json:"title"`
	Answer string        `json:"answer,omitempty"`
	Items  []ExtListItem `json:"items,omitempty"`
}

type ExtListItem struct {
	Title string `json:"title"`
	Sub   string `json:"sub,omitempty"`
	URL   string `json:"url,omitempty"`
	Text  string `json:"text,omitempty"`
}

// RunExt envoie la demande à la connexion.
func (l *Launcher) RunExt(ctx context.Context, id string) (ExtResult, error) {
	it, ok := l.item(id)
	if !ok || it.Kind != "ext" {
		return ExtResult{}, errors.New(T("résultat expiré : relancer la recherche"))
	}
	x, ok := extByID(it.extra)
	if !ok {
		return ExtResult{}, errors.New(T("connexion désactivée"))
	}
	res, err := plugins.Do(ctx, x.Plugin, x.Action, map[string]string{x.Param: it.target})
	if err != nil {
		return ExtResult{}, err
	}
	out := ExtResult{Mode: firstNonEmpty(x.Mode, "answer"), Title: T(x.Name) + " : " + it.target}
	if out.Mode == "answer" {
		out.Answer = strings.TrimSpace(res)
		return out, nil
	}
	var data any
	if json.Unmarshal([]byte(res), &data) != nil {
		out.Mode, out.Answer = "answer", strings.TrimSpace(res)
		return out, nil
	}
	arr, _ := data.([]any)
	lst := x.List
	if lst == nil {
		lst = &LauncherList{Title: "title"}
	}
	for _, e := range arr {
		li := ExtListItem{Title: jsonString(jsonPath(e, lst.Title))}
		if lst.Sub != "" {
			li.Sub = jsonString(jsonPath(e, lst.Sub))
		}
		if lst.URL != "" {
			li.URL = jsonString(jsonPath(e, lst.URL))
			if !strings.HasPrefix(li.URL, "http://") && !strings.HasPrefix(li.URL, "https://") {
				li.URL = ""
			}
		}
		if lst.Text != "" {
			li.Text = jsonString(jsonPath(e, lst.Text))
		}
		if li.Title != "" && len(out.Items) < 50 {
			out.Items = append(out.Items, li)
		}
	}
	return out, nil
}

func (l *Launcher) extRoutes(api *http.ServeMux) {
	api.HandleFunc("POST /api/launcher/ext", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ ID string }
		if err := readJSON(r, &body); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
		defer cancel()
		res, err := l.RunExt(ctx, body.ID)
		if err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		writeJSON(w, 200, res)
	})
	// Coller un texte dans l'appli revenue au premier plan (réponse de l'IA…).
	api.HandleFunc("POST /api/launcher/paste", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Text string }
		if err := readJSON(r, &body); err != nil || body.Text == "" {
			writeErr(w, 400, T("texte vide"))
			return
		}
		go pasteText(body.Text)
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	api.HandleFunc("GET /api/launcher/extensions", func(w http.ResponseWriter, r *http.Request) {
		type ext struct {
			Keyword string `json:"keyword"`
			Name    string `json:"name"`
			Plugin  string `json:"pluginName"`
		}
		out := []ext{}
		for _, x := range plugins.LauncherExts() {
			out = append(out, ext{x.Keyword, T(x.PluginLauncher.Name), T(x.Name)})
		}
		writeJSON(w, 200, out)
	})
}
