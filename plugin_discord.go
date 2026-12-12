package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Discord : écrire dans un salon (webhook : message, fichier), couper le
// micro ou le son, rejoindre un salon vocal, ouvrir un salon.
//
// Micro, son et salon vocal : par le contrôle direct (RPC local, avec l'appli
// que chacun crée sur le portail développeur de Discord, comme pour Touch
// Portal), ou à défaut par les raccourcis clavier réglés dans Discord.

var discordManifest = &PluginManifest{
	ID: "discord", Name: "Discord", Version: "1.1", Author: "Déclic", Glyph: "chat", Color: "#5865F2",
	Description: "Couper le micro ou le son (avec leur état réel), rejoindre un salon vocal, écrire ou envoyer un fichier dans un salon.",
	Link:        "https://discord.com/developers/applications",
	Help: "Contrôle direct (conseillé) : sur discord.com/developers/applications, « New Application » (un nom au choix), puis page OAuth2 : copier le Client ID et le Client Secret (« Reset Secret ») ici, et ajouter la redirection http://127.0.0.1 (« Add Redirect », puis enregistrer). Discord demande ensuite une fois d'autoriser Déclic. " +
		"Sans appli : raccourcis clavier (Paramètres utilisateur › Raccourcis clavier : « Activer/désactiver le micro » et « Activer/désactiver le son », puis la même combinaison ici). " +
		"Écrire dans un salon : paramètres du salon › Intégrations › Webhooks › Nouveau webhook › « Copier l'URL du webhook ».",
	Settings: []Field{
		{Key: "clientId", Label: "Client ID (contrôle direct)", Kind: "text", Help: "Page OAuth2 de l'appli créée sur le portail développeur de Discord."},
		{Key: "clientSecret", Label: "Client Secret (contrôle direct)", Kind: "password", Help: "Gardé chiffré sur ce PC, envoyé seulement à Discord."},
		{Key: "favorites", Label: "Salons vocaux du widget", Kind: "textarea", Placeholder: "Équipe | https://discord.com/channels/…",
			Help: "Un par ligne : le lien du salon (clic droit sur le salon › Copier le lien), précédé si besoin d'un nom et de « | ». Chaque salon devient un bouton du widget Discord : un appui le rejoint, un autre le quitte."},
		{Key: "webhook", Label: "URL du webhook du salon", Kind: "password", Help: "Commence par https://discord.com/api/webhooks/… Facultatif : seulement pour écrire dans un salon."},
		{Key: "name", Label: "Nom affiché pour les messages", Kind: "text", Help: "Vide : le nom du webhook."},
		{Key: "mute", Label: "Raccourci Discord « Activer/désactiver le micro » (sans contrôle direct)", Kind: "keys"},
		{Key: "deafen", Label: "Raccourci Discord « Activer/désactiver le son » (sans contrôle direct)", Kind: "keys"},
	},
	Actions: []PluginAction{
		{ID: "mute", Name: "Micro (Discord)", Glyph: "micoff", Summary: "{op}", Description: "Coupe, rétablit ou bascule le micro dans Discord.",
			Fields: []Field{{Key: "op", Label: "Action", Kind: "select", Default: "toggle", Options: opts("toggle", "Basculer", "on", "Couper le micro", "off", "Rétablir le micro")}}},
		{ID: "deafen", Name: "Son (Discord)", Glyph: "headphone", Summary: "{op}", Description: "Coupe, rétablit ou bascule le son dans Discord.",
			Fields: []Field{{Key: "op", Label: "Action", Kind: "select", Default: "toggle", Options: opts("toggle", "Basculer", "on", "Couper le son", "off", "Rétablir le son")}}},
		{ID: "join", Name: "Rejoindre un salon vocal (Discord)", Glyph: "headphone", Summary: "{link}",
			Description: "Rejoint le salon vocal du lien (clic droit sur le salon › Copier le lien). Contrôle direct nécessaire.",
			Fields:      []Field{{Key: "link", Label: "Lien du salon vocal", Kind: "text", Template: true, Placeholder: "https://discord.com/channels/…"}}},
		{ID: "join_toggle", Name: "Rejoindre ou quitter un salon vocal (Discord)", Glyph: "headphone", Summary: "{link}",
			Description: "Rejoint le salon du lien, ou le quitte si on y est déjà. Contrôle direct nécessaire.",
			Fields:      []Field{{Key: "link", Label: "Lien du salon vocal", Kind: "text", Template: true, Placeholder: "https://discord.com/channels/…"}}},
		{ID: "leave", Name: "Quitter le salon vocal (Discord)", Glyph: "headphone", Description: "Raccroche. Contrôle direct nécessaire.", Fields: []Field{}},
		{ID: "send", Name: "Écrire dans un salon (Discord)", Glyph: "chat", Summary: "{message}",
			Description: "Publie un message dans le salon du webhook.",
			Fields: []Field{
				{Key: "message", Label: "Message", Kind: "textarea", Template: true, Default: "{{entrée}}"},
				{Key: "name", Label: "Nom affiché (facultatif)", Kind: "text", Template: true},
			}},
		{ID: "file", Name: "Envoyer un fichier dans un salon (Discord)", Glyph: "upload", Summary: "{path}",
			Description: "Publie un ou plusieurs fichiers (10 au plus, 10 Mo chacun) dans le salon du webhook.",
			Fields: []Field{
				{Key: "path", Label: "Fichier(s), un par ligne", Kind: "textarea", Template: true, Default: "{{entrée}}"},
				{Key: "message", Label: "Message (facultatif)", Kind: "text", Template: true},
			}},
		{ID: "open", Name: "Ouvrir Discord", Glyph: "chat", Summary: "{link}",
			Description: "Ouvre Discord, sur un salon si un lien est indiqué (clic droit sur le salon › Copier le lien).",
			Fields:      []Field{{Key: "link", Label: "Lien du salon (facultatif)", Kind: "text", Template: true, Placeholder: "https://discord.com/channels/…"}}},
	},
	States: []PluginState{
		{ID: "muted", Name: "Micro coupé", Kind: "bool", OnName: "Micro coupé", OffName: "Micro ouvert", OnColor: "#E5484D", Glyph: "micoff",
			SetOn: &PluginCall{Action: "mute", Params: map[string]string{"op": "on"}}, SetOff: &PluginCall{Action: "mute", Params: map[string]string{"op": "off"}}},
		{ID: "deafened", Name: "Son coupé", Kind: "bool", OnName: "Son coupé", OffName: "Son actif", OnColor: "#E5484D", Glyph: "headphone",
			SetOn: &PluginCall{Action: "deafen", Params: map[string]string{"op": "on"}}, SetOff: &PluginCall{Action: "deafen", Params: map[string]string{"op": "off"}}},
		{ID: "voice", Name: "Salon vocal", Kind: "text"},
		{ID: "voiceId", Name: "Identifiant du salon vocal", Kind: "text"},
		{ID: "running", Name: "Discord ouvert", Kind: "bool"},
	},
	Events: []PluginEvent{
		{ID: "muted", Name: "Quand le micro Discord est coupé"},
		{ID: "unmuted", Name: "Quand le micro Discord est rétabli"},
		{ID: "voice_joined", Name: "Quand je rejoins un salon vocal Discord", Match: "Nom du salon (vide = tous)", Description: "Le nom du salon est dans {{entrée}}."},
		{ID: "voice_left", Name: "Quand je quitte un salon vocal Discord", Description: "Le nom du salon est dans {{entrée}}."},
		{ID: "started", Name: "Quand Discord s'ouvre"},
		{ID: "stopped", Name: "Quand Discord se ferme"},
	},
	Widgets: []PluginWidget{{ID: "voix", Name: "Discord", Kind: "buttons", Buttons: []PluginButton{
		{Label: "Micro", Action: "mute", Params: map[string]string{"op": "toggle"}}, {Label: "Son", Action: "deafen", Params: map[string]string{"op": "toggle"}},
	}}},
}

// Adresses de webhook acceptées (le secret ne part que chez Discord).
var discordWebhookRe = regexp.MustCompile(`^https://(?:(?:ptb|canary)\.)?discord(?:app)?\.com/api(?:/v\d+)?/webhooks/\d+/[\w-]+$`)

// discordLinkRe : lien de salon copié dans Discord.
var discordLinkRe = regexp.MustCompile(`^https://(?:(?:ptb|canary)\.)?discord(?:app)?\.com/channels/(@me|\d+)(?:/(\d+))?(?:/(\d+))?/?$`)

const discordMaxFile = 10 << 20 // limite d'un compte sans abonnement

type discordPlugin struct {
	mu       sync.Mutex
	settings map[string]string
	host     *pluginHost
	cancel   context.CancelFunc
	client   *http.Client
	rpc      *discordRPC // contrôle direct, quand il est établi
	voice    discordVoice
	channel  string            // salon vocal en cours
	names    map[string]string // identifiant de salon → nom (salons favoris)
	denied   bool              // « Annuler » dans Discord : plus de demande jusqu'au prochain réglage
	// Pour les tests : autre adresse que celle de Discord.
	allow func(string) bool
}

var discordPluginImpl = registerBuiltin(&discordPlugin{})

// Manifest : le widget suit les salons favoris réglés.
func (d *discordPlugin) Manifest() *PluginManifest {
	d.mu.Lock()
	favs := discordFavorites(d.settings["favorites"])
	names := map[string]string{}
	for k, v := range d.names {
		names[k] = v
	}
	d.mu.Unlock()
	m := *discordManifest
	btns := []PluginButton{
		{Label: "Micro", Action: "mute", Params: map[string]string{"op": "toggle"}, State: "muted", Alert: true},
		{Label: "Son", Action: "deafen", Params: map[string]string{"op": "toggle"}, State: "deafened", Alert: true},
	}
	for _, f := range favs {
		label := f.Name
		if label == "" {
			label = names[f.ID]
		}
		if label == "" {
			label = "Salon " + f.ID[max(0, len(f.ID)-4):]
		}
		btns = append(btns, PluginButton{Label: label, Action: "join_toggle", Params: map[string]string{"link": f.Link}, State: "voiceId", Is: f.ID})
	}
	btns = append(btns, PluginButton{Label: "Raccrocher", Action: "leave"})
	m.Widgets = []PluginWidget{{ID: "voix", Name: "Discord", Kind: "buttons", Buttons: btns}}
	return &m
}

type discordFav struct{ Name, Link, ID string }

// discordFavorites : « Nom | lien » ou « lien », un par ligne.
func discordFavorites(txt string) []discordFav {
	var out []discordFav
	for _, line := range strings.Split(txt, "\n") {
		line = strings.TrimSpace(line)
		i := strings.Index(line, "https://")
		if i < 0 {
			continue
		}
		link := strings.Fields(line[i:])[0]
		m := discordLinkRe.FindStringSubmatch(link)
		if m == nil || m[2] == "" {
			continue
		}
		name := strings.TrimSpace(strings.TrimRight(strings.TrimSpace(line[:i]), "|:=-–—"))
		out = append(out, discordFav{Name: preview(name, 30), Link: link, ID: m[2]})
	}
	return out
}

func (d *discordPlugin) Start(settings map[string]string, host *pluginHost) {
	ctx, cancel := context.WithCancel(context.Background())
	d.mu.Lock()
	d.settings, d.host, d.cancel, d.denied = settings, host, cancel, false
	d.mu.Unlock()
	if w := strings.TrimSpace(settings["webhook"]); w != "" && !d.validHook(w) {
		host.Status("error", T("URL de webhook invalide : elle doit commencer par https://discord.com/api/webhooks/"))
	} else {
		host.Status("ok", d.modeMessage())
	}
	safeGo("discord", func() {
		last := -1
		for {
			names, _ := plat.ProcessNames()
			on := names["discord.exe"] || names["discordptb.exe"] || names["discordcanary.exe"] || names["discord"]
			host.SetBool("running", on)
			if last >= 0 && on != (last == 1) {
				if on {
					host.Fire("started", "Discord", "")
				} else {
					host.Fire("stopped", "Discord", "")
				}
			}
			last = 0
			if on {
				last = 1
				d.ensureRPC(ctx, host)
			}
			select {
			case <-ctx.Done():
				d.dropRPC()
				return
			case <-time.After(4 * time.Second):
			}
		}
	})
}

func (d *discordPlugin) Stop() {
	d.mu.Lock()
	if d.cancel != nil {
		d.cancel()
		d.cancel = nil
	}
	d.mu.Unlock()
	d.dropRPC()
}

func (d *discordPlugin) direct() bool {
	return d.setting("clientId") != "" && d.setting("clientSecret") != ""
}

func (d *discordPlugin) modeMessage() string {
	if d.direct() {
		return T("Contrôle direct : en attente de Discord.")
	}
	if d.setting("mute") != "" || d.setting("deafen") != "" {
		return T("Micro et son par les raccourcis clavier de Discord (état inconnu). Le contrôle direct donne l'état réel : voir l'aide.")
	}
	return ""
}

func (d *discordPlugin) dropRPC() {
	d.mu.Lock()
	r := d.rpc
	d.rpc = nil
	d.mu.Unlock()
	if r != nil {
		r.Close()
	}
}

func (d *discordPlugin) getRPC() *discordRPC {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.rpc != nil {
		select {
		case <-d.rpc.done: // Discord fermé ou redémarré
			d.rpc = nil
		default:
		}
	}
	return d.rpc
}

// ensureRPC : établit le contrôle direct si l'appli Discord est réglée.
func (d *discordPlugin) ensureRPC(ctx context.Context, host *pluginHost) {
	if !d.direct() || d.getRPC() != nil {
		return
	}
	d.mu.Lock()
	denied := d.denied
	d.mu.Unlock()
	if denied {
		return
	}
	id, secret := d.setting("clientId"), d.setting("clientSecret")
	r, err := openDiscordRPC(id, func(f rpcFrame) { d.onEvent(host, f) })
	if err != nil {
		host.Status("waiting", T("Contrôle direct : Discord ne répond pas encore."))
		return
	}
	cctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	if err := r.authenticate(cctx, id, secret, func(m string) { host.Status("waiting", m) }); err != nil {
		r.Close()
		if errors.Is(err, errDiscordDenied) {
			d.mu.Lock()
			d.denied = true
			d.mu.Unlock()
			host.Status("error", T("Autorisation refusée dans Discord. « Enregistrer et se connecter » pour redemander."))
			return
		}
		host.Status("error", err.Error())
		return
	}
	for _, evt := range []string{"VOICE_SETTINGS_UPDATE", "VOICE_CHANNEL_SELECT"} {
		_, _ = r.call(cctx, "SUBSCRIBE", map[string]any{}, evt)
	}
	d.mu.Lock()
	d.rpc = r
	d.mu.Unlock()
	if data, err := r.call(cctx, "GET_VOICE_SETTINGS", map[string]any{}, ""); err == nil {
		var v discordVoice
		_ = json.Unmarshal(data, &v)
		d.setVoice(host, v, false)
	}
	d.refreshChannel(host, false)
	d.resolveFavorites(cctx, r)
	host.Status("ok", T("Contrôle direct actif : micro, son et salon vocal suivis en temps réel."))
	host.Logf("discord : contrôle direct établi")
}

// resolveFavorites : nom des salons favoris donnés sans nom.
func (d *discordPlugin) resolveFavorites(ctx context.Context, r *discordRPC) {
	d.mu.Lock()
	favs := discordFavorites(d.settings["favorites"])
	if d.names == nil {
		d.names = map[string]string{}
	}
	d.mu.Unlock()
	for _, f := range favs {
		if f.Name != "" {
			continue
		}
		data, err := r.call(ctx, "GET_CHANNEL", map[string]any{"channel_id": f.ID}, "")
		if err != nil {
			continue
		}
		var ch struct{ Name string }
		if json.Unmarshal(data, &ch) == nil && ch.Name != "" {
			d.mu.Lock()
			d.names[f.ID] = ch.Name
			d.mu.Unlock()
		}
	}
}

func (d *discordPlugin) setVoice(host *pluginHost, v discordVoice, fire bool) {
	d.mu.Lock()
	old := d.voice
	d.voice = v
	d.mu.Unlock()
	host.SetBool("muted", v.Mute || v.Deaf)
	host.SetBool("deafened", v.Deaf)
	if fire && (old.Mute || old.Deaf) != (v.Mute || v.Deaf) {
		if v.Mute || v.Deaf {
			host.Fire("muted", "", "")
		} else {
			host.Fire("unmuted", "", "")
		}
	}
}

func (d *discordPlugin) refreshChannel(host *pluginHost, fire bool) {
	r := d.getRPC()
	if r == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	data, err := r.call(ctx, "GET_SELECTED_VOICE_CHANNEL", map[string]any{}, "")
	if err != nil {
		return
	}
	var ch struct{ ID, Name string }
	_ = json.Unmarshal(data, &ch) // null : aucun salon
	d.mu.Lock()
	old := d.channel
	d.channel = ch.Name
	d.mu.Unlock()
	host.SetState("voice", ch.Name)
	host.SetState("voiceId", ch.ID)
	if fire && old != ch.Name {
		if old != "" {
			host.Fire("voice_left", old, old)
		}
		if ch.Name != "" {
			host.Fire("voice_joined", ch.Name, ch.Name)
		}
	}
}

func (d *discordPlugin) onEvent(host *pluginHost, f rpcFrame) {
	switch f.Evt {
	case "VOICE_SETTINGS_UPDATE":
		var v discordVoice
		if json.Unmarshal(f.Data, &v) == nil {
			d.setVoice(host, v, true)
		}
	case "VOICE_CHANNEL_SELECT":
		go d.refreshChannel(host, true)
	}
}

// voiceSet : micro (« mute ») ou son (« deaf ») par le contrôle direct.
func (d *discordPlugin) voiceSet(ctx context.Context, r *discordRPC, key, op string) (string, error) {
	data, err := r.call(ctx, "GET_VOICE_SETTINGS", map[string]any{}, "")
	if err != nil {
		return "", err
	}
	var v discordVoice
	_ = json.Unmarshal(data, &v)
	cur := v.Mute || v.Deaf
	if key == "deaf" {
		cur = v.Deaf
	}
	want := !cur
	switch op {
	case "on":
		want = true
	case "off":
		want = false
	}
	args := map[string]any{key: want}
	if key == "mute" && !want && v.Deaf {
		args["deaf"] = false // rétablir le micro rétablit aussi le son, comme dans Discord
	}
	if _, err := r.call(ctx, "SET_VOICE_SETTINGS", args, ""); err != nil {
		return "", err
	}
	if want {
		return T("oui"), nil
	}
	return T("non"), nil
}

func (d *discordPlugin) setting(k string) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return strings.TrimSpace(d.settings[k])
}

func (d *discordPlugin) validHook(u string) bool {
	if d.allow != nil {
		return d.allow(u)
	}
	return discordWebhookRe.MatchString(u)
}

func (d *discordPlugin) hook() (string, error) {
	w := d.setting("webhook")
	if w == "" {
		return "", errors.New(T("aucun salon réglé : coller l'URL d'un webhook dans Connexions › Discord"))
	}
	if !d.validHook(w) {
		return "", errors.New(T("URL de webhook invalide : elle doit commencer par https://discord.com/api/webhooks/"))
	}
	return w, nil
}

func (d *discordPlugin) Do(ctx context.Context, action string, params map[string]string) (string, error) {
	switch action {
	case "send":
		msg := strings.TrimSpace(params["message"])
		if msg == "" {
			return "", errors.New(T("message vide"))
		}
		if n := len([]rune(msg)); n > 2000 {
			return "", fmt.Errorf(T("message trop long pour Discord (%d caractères, 2 000 au plus)"), n)
		}
		body, _ := json.Marshal(d.payload(msg, params["name"]))
		return "", d.post(ctx, "application/json", bytes.NewReader(body))
	case "file":
		list := pathList(params["path"])
		if len(list) == 0 {
			return "", errors.New(T("aucun fichier indiqué"))
		}
		if len(list) > 10 {
			return "", errors.New(T("10 fichiers au plus par message Discord"))
		}
		for _, p := range list {
			st, err := os.Stat(p)
			if err != nil || st.IsDir() {
				return "", fmt.Errorf(T("introuvable : %s"), p)
			}
			if st.Size() > discordMaxFile {
				return "", fmt.Errorf(T("%s dépasse 10 Mo, la limite de Discord"), filepath.Base(p))
			}
		}
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		pj, _ := json.Marshal(d.payload(strings.TrimSpace(params["message"]), params["name"]))
		_ = mw.WriteField("payload_json", string(pj))
		for i, p := range list {
			f, err := os.Open(p)
			if err != nil {
				return "", err
			}
			w, _ := mw.CreateFormFile(fmt.Sprintf("files[%d]", i), filepath.Base(p))
			_, err = io.Copy(w, f)
			f.Close()
			if err != nil {
				return "", err
			}
		}
		_ = mw.Close()
		if err := d.post(ctx, mw.FormDataContentType(), &buf); err != nil {
			return "", err
		}
		return strings.Join(list, "\n"), nil
	case "join", "leave", "join_toggle":
		r := d.getRPC()
		if r == nil {
			return "", errors.New(T("contrôle direct de Discord nécessaire : régler l'appli Discord dans Connexions › Discord"))
		}
		var id any // nil : quitter
		if action == "join_toggle" {
			m := discordLinkRe.FindStringSubmatch(strings.TrimSpace(params["link"]))
			if m == nil || m[2] == "" {
				return "", errors.New(T("lien de salon vocal attendu (clic droit sur le salon › Copier le lien)"))
			}
			cur := ""
			if data, err := r.call(ctx, "GET_SELECTED_VOICE_CHANNEL", map[string]any{}, ""); err == nil {
				var ch struct{ ID string }
				_ = json.Unmarshal(data, &ch)
				cur = ch.ID
			}
			if cur != m[2] {
				id = m[2]
			}
		} else if action == "join" {
			m := discordLinkRe.FindStringSubmatch(strings.TrimSpace(params["link"]))
			if m == nil || m[2] == "" {
				return "", errors.New(T("lien de salon vocal attendu (clic droit sur le salon › Copier le lien)"))
			}
			id = m[2]
		}
		_, err := r.call(ctx, "SELECT_VOICE_CHANNEL", map[string]any{"channel_id": id, "force": true}, "")
		return "", err
	case "mute", "deafen":
		if r := d.getRPC(); r != nil {
			key := "mute"
			if action == "deafen" {
				key = "deaf"
			}
			return d.voiceSet(ctx, r, key, params["op"])
		}
		if op := params["op"]; op == "on" || op == "off" {
			return "", errors.New(T("couper ou rétablir à coup sûr demande le contrôle direct de Discord (voir l'aide de la connexion) ; avec les raccourcis clavier, seul « Basculer » est possible"))
		}
		combo := d.setting(action)
		if combo == "" {
			what := T("micro")
			if action == "deafen" {
				what = T("son")
			}
			return "", fmt.Errorf(T("raccourci Discord du %s, ou contrôle direct, à régler dans Connexions › Discord"), what)
		}
		return "", plat.SendKeys(combo)
	case "open":
		return "", plat.Open(discordAppLink(params["link"]), "")
	}
	return "", errors.New(T("action inconnue"))
}

func (d *discordPlugin) payload(msg, name string) map[string]any {
	p := map[string]any{"allowed_mentions": map[string]any{"parse": []string{}}} // pas de @everyone par accident
	if msg != "" {
		p["content"] = msg
	}
	if name = strings.TrimSpace(name); name == "" {
		name = d.setting("name")
	}
	if name != "" {
		p["username"] = preview(name, 80)
	}
	return p
}

func (d *discordPlugin) post(ctx context.Context, ctype string, body io.Reader) error {
	u, err := d.hook()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "POST", u+"?wait=true", body)
	req.Header.Set("Content-Type", ctype)
	cl := d.client
	if cl == nil {
		cl = http.DefaultClient
	}
	resp, err := cl.Do(req)
	if err != nil {
		return fmt.Errorf(T("Discord injoignable : %v"), err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 == 2 {
		return nil
	}
	var e struct{ Message string }
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	_ = json.Unmarshal(b, &e)
	switch resp.StatusCode {
	case 401, 403, 404:
		return errors.New(T("webhook refusé par Discord (supprimé ou URL incomplète) : en créer un nouveau"))
	case 429:
		return errors.New(T("trop de messages envoyés à Discord : réessayer dans quelques secondes"))
	}
	if e.Message != "" {
		return fmt.Errorf("Discord : %s", e.Message)
	}
	return fmt.Errorf(T("Discord a répondu %d"), resp.StatusCode)
}

// discordAppLink : lien de salon → ouverture dans l'appli Discord.
func discordAppLink(link string) string {
	link = strings.TrimSpace(link)
	if m := discordLinkRe.FindStringSubmatch(link); m != nil {
		out := "discord://-/channels/" + m[1]
		if m[2] != "" {
			out += "/" + m[2]
		}
		if m[3] != "" {
			out += "/" + m[3]
		}
		return out
	}
	return "discord://"
}

func (d *discordPlugin) Options(ctx context.Context, source string) ([]string, error) {
	return nil, nil
}
