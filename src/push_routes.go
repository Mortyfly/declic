package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Routes des notifications web, communes à l'appli du PC et à la télécommande
// (derrière leur jeton respectif).
func registerPushAPI(api *http.ServeMux, a *App) {
	api.HandleFunc("GET /api/push", func(w http.ResponseWriter, r *http.Request) {
		type row struct {
			ID    string    `json:"id"`
			Name  string    `json:"name"`
			Added time.Time `json:"added"`
		}
		out := []row{}
		for _, s := range pushes.Subs() {
			out = append(out, row{s.ID, s.Name, s.Added})
		}
		writeJSON(w, 200, map[string]any{"subs": out, "page": pushPage(), "bridge": a.bridgeBase() != "", "ntfy": strings.TrimSpace(a.store.Config().NtfyTopic) != ""})
	})
	// Lien d'activation : la page HTTPS, avec la clé publique du PC et
	// l'adresse (Wi-Fi) où renvoyer l'abonnement, à usage unique.
	api.HandleFunc("POST /api/push/enroll", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Name string `json:"name"`
		}
		_ = readJSON(r, &body)
		base, page := a.bridgeBase(), pushPage()
		if base == "" || page == "" {
			writeErr(w, 400, T("le pont téléphone doit être activé (onglet Téléphone)"))
			return
		}
		key, err := pushes.PublicKey()
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		name := strings.TrimSpace(body.Name)
		if len([]rune(name)) > 40 {
			name = string([]rune(name)[:40])
		}
		code := pushes.NewCode(name)
		q := url.Values{}
		q.Set("k", key)
		q.Set("e", base+"/push/enroll/"+code)
		q.Set("b", base)
		q.Set("n", a.pcName())
		writeJSON(w, 200, map[string]string{"url": page + "?" + q.Encode()})
	})
	api.HandleFunc("POST /api/push/test", func(w http.ResponseWriter, r *http.Request) {
		if err := pushes.Send(PushMsg{Title: appName, Body: T("Ça marche ! Le PC peut prévenir ce téléphone."), Tag: "test"}); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	api.HandleFunc("DELETE /api/push/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !pushes.Remove(r.PathValue("id")) {
			writeErr(w, 404, T("appareil introuvable"))
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
}

// registerPushBridge : pages ouvertes par le téléphone sur le Wi-Fi, sans
// jeton (le code à usage unique ou l'identifiant de question en tiennent lieu).
func registerPushBridge(mux *http.ServeMux, b *Bridge) {
	// Retour de la page d'inscription : l'abonnement (JSON en base64url) dans s.
	mux.HandleFunc("GET /push/enroll/{code}", func(w http.ResponseWriter, r *http.Request) {
		var sub PushSub
		raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(r.URL.Query().Get("s"), "="))
		if err == nil {
			var js struct {
				Endpoint string `json:"endpoint"`
				Keys     struct {
					P256dh string `json:"p256dh"`
					Auth   string `json:"auth"`
				} `json:"keys"`
			}
			if err = json.Unmarshal(raw, &js); err == nil {
				sub = PushSub{Endpoint: js.Endpoint, P256dh: js.Keys.P256dh, Auth: js.Keys.Auth}
			}
		}
		if err == nil {
			sub, err = pushes.Enroll(r.PathValue("code"), sub)
		}
		if err != nil {
			pushPageHTML(w, http.StatusBadRequest, T("Notifications non activées"), err.Error(), "")
			return
		}
		b.event(r, "push", sub.Name)
		go func() {
			_ = pushes.Send(PushMsg{Title: appName, Body: T("Notifications activées : le PC peut prévenir ce téléphone."), Tag: "test"})
		}()
		pushPageHTML(w, 200, T("Notifications activées"), T("Une notification de test arrive. Toucher « OK » pour revenir."), "")
	})
	// Question du PC ouverte depuis une notification : les réponses en boutons.
	mux.HandleFunc("GET /answer/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		var sb strings.Builder
		for _, c := range r.URL.Query()["c"] {
			fmt.Fprintf(&sb, `<form method="post" action="/answer/%s?v=%s"><button>%s</button></form>`,
				html.EscapeString(url.PathEscape(id)), html.EscapeString(url.QueryEscape(c)), html.EscapeString(c))
		}
		pushPageHTML(w, 200, T("Question du PC"), r.URL.Query().Get("q"), sb.String())
	})
}

func pushPageHTML(w http.ResponseWriter, code int, title, msg, extra string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	fmt.Fprintf(w, `<!DOCTYPE html><html lang="%s"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>%s</title><style>body{font:17px/1.45 -apple-system,system-ui,sans-serif;margin:0;padding:32px 22px;background:#f2f2f7;color:#1c1c1e}
h1{font-size:22px;margin:0 0 10px}p{color:#555}button{display:block;width:100%%;margin:10px 0;padding:14px;border:0;border-radius:12px;background:#ff6a13;color:#fff;font:inherit;font-weight:600}
@media(prefers-color-scheme:dark){body{background:#000;color:#f2f2f7}p{color:#aaa}}</style></head>
<body><h1>%s</h1><p>%s</p>%s</body></html>`, html.EscapeString(currentLang()), html.EscapeString(title), html.EscapeString(title), html.EscapeString(msg), extra)
}
