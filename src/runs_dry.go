package main

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// Essai à blanc : le raccourci est déroulé sans toucher à rien. Les étapes qui
// ne font que lire ou calculer tournent vraiment ; les autres disent ce
// qu'elles feraient, avec leurs variables remplacées.

// dryReal : étapes sans effet, exécutées pour de vrai.
var dryReal = map[string]bool{
	"text": true, "clean": true, "case": true, "replace": true, "extract": true, "regex": true, "encode": true, "url_encode": true, "url_clean": true,
	"split": true, "join": true, "list_item": true, "list_ops": true, "count": true, "json_get": true, "calc": true, "random": true, "date": true,
	"set_var": true, "append_var": true, "condition": true, "stop": true, "comment": true, "run_shortcut": true,
	"clipboard_get": true, "file_read": true, "file_info": true, "list_folder": true, "system_info": true, "app_running": true, "window_list": true,
	"media_info": true, "pixel_color": true, "table_read": true, "docx_text": true, "pdf_count": true,
}

// dryGet : étapes dont une seule option (« lire l'état ») est sans effet.
var dryGet = map[string]string{"brightness": "get", "display_mode": "get", "basket": "get"}

const dryLoops = 5 // tours montrés dans une boucle

func (e *Engine) dryStep(a Action, def *ActionDef, rc *runCtx) (string, string, error) {
	raw := func(k string) string { return param(a, def, k) }
	val := func(k string) string { return rc.expand(raw(k)) }
	real := dryReal[a.Type]
	if g, ok := dryGet[a.Type]; ok && raw("op") == g {
		real = true
	}
	if a.Type == "system_info" && raw("what") == "ip_public" {
		real = false // demanderait à un site
	}
	if real {
		out, err := e.exec(a, def, rc)
		if err == nil || errors.Is(err, errStopped) || errors.Is(err, errStop) || rc.ctx.Err() != nil {
			return out, T("ok"), err
		}
		// Un fichier que l'étape d'avant aurait créé n'existe pas : on continue.
		return dryPlaceholder(def), fmt.Sprintf(T("pas vérifiable à blanc (%s)"), err), nil
	}
	answer := ""
	switch a.Type {
	case "ask", "ask_iphone", "ask_filename":
		if answer = val("default"); answer == "" {
			answer = dryPlaceholder(def)
		}
	case "choose":
		if l := toList(val("items")); len(l) > 0 {
			answer = l[0]
		}
	case "confirm":
		answer = T("Oui")
	}
	if rc.input != "" && !rc.inputConsumed && answer != "" {
		rc.inputConsumed, answer = true, rc.input
	}
	if answer != "" {
		return answer, fmt.Sprintf(T("demanderait « %s », réponse supposée : %s"), preview(val("prompt"), 80), preview(answer, 60)), nil
	}
	what := describeAction(a, def, rc)
	if what == "" {
		what = T(def.Name)
	}
	return dryPlaceholder(def), T("ferait :") + " " + what, nil
}

func dryPlaceholder(def *ActionDef) string {
	if !def.Produces {
		return ""
	}
	return "‹" + T(def.Name) + "›"
}

// describeAction : le résumé d'une étape, variables remplacées et choix en clair.
func describeAction(a Action, def *ActionDef, rc *runCtx) string {
	s := def.Summary
	if s == "" {
		s = "{" + firstField(def) + "}"
	}
	for _, f := range def.Fields {
		if !strings.Contains(s, "{"+f.Key+"}") {
			continue
		}
		v := param(a, def, f.Key)
		if f.Template {
			v = rc.expand(v)
		}
		for _, o := range f.Options {
			if o.Value == v {
				v = T(o.Label)
			}
		}
		s = strings.ReplaceAll(s, "{"+f.Key+"}", preview(strings.Join(strings.Fields(v), " "), 100))
	}
	return strings.TrimSpace(s)
}

func firstField(def *ActionDef) string {
	if len(def.Fields) == 0 {
		return "-"
	}
	return def.Fields[0].Key
}

// DryRun déroule le raccourci à blanc. Rien n'est gardé dans l'historique.
func (e *Engine) DryRun(sc *Shortcut, input string) RunReport {
	ctx, id, done := e.begin(sc, "essai à blanc")
	defer done()
	rc := &runCtx{ctx: ctx, runID: id, input: input, inputConsumed: input == "", vars: map[string]string{}, source: "essai à blanc", dry: true}
	r := e.run(sc, rc)
	r.Dry = true
	return r
}

func (a *App) dryRoutes(api *http.ServeMux) {
	api.HandleFunc("POST /api/shortcuts/{id}/dryrun", func(w http.ResponseWriter, r *http.Request) {
		sc, ok := a.store.Get(r.PathValue("id"))
		if !ok {
			writeErr(w, 404, "raccourci introuvable")
			return
		}
		var body struct{ Input string }
		_ = readJSON(r, &body)
		writeJSON(w, 200, a.engine.DryRun(sc, body.Input))
	})
}
