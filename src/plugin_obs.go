package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ---------------------------------------------------------------------------
// OBS Studio, par son serveur WebSocket intégré (OBS 28 et plus, protocole 5).

var obsPluginImpl = registerBuiltin(&obsPlugin{})

var obsManifest = &PluginManifest{
	ID: "obs", Name: "OBS Studio", Version: "1.0", Author: "Declic", Glyph: "video", Color: "#302E31",
	Description: "Scènes, enregistrement, stream, replay, micro et sources d'OBS, depuis un raccourci, le téléphone ou une automatisation.",
	Help:        "Dans OBS : Outils › Paramètres du serveur WebSocket › cocher « Activer le serveur WebSocket ». « Afficher les informations de connexion » donne le port et le mot de passe à recopier ici.",
	Link:        "https://obsproject.com",
	Settings: []Field{
		{Key: "host", Label: "Adresse du PC où tourne OBS", Kind: "text", Default: "127.0.0.1", Help: "127.0.0.1 : ce PC. Sinon, l'adresse de l'autre PC du réseau."},
		{Key: "port", Label: "Port", Kind: "number", Default: "4455"},
		{Key: "password", Label: "Mot de passe du serveur", Kind: "password", Help: "Vide si l'authentification est désactivée dans OBS."},
	},
	Actions: []PluginAction{
		{ID: "scene", Name: "Changer de scène", Glyph: "video", Summary: "Scène {scene}",
			Description: "Passe OBS sur une scène.",
			Fields:      []Field{{Key: "scene", Label: "Scène", Kind: "text", Template: true, Suggest: "scenes", Placeholder: "Jeu, Pause, Discussion…"}}},
		{ID: "record", Name: "Enregistrement", Glyph: "record", Summary: "{op}", Produces: true,
			Description: "Lance, arrête ou met en pause l'enregistrement. À l'arrêt, le chemin de la vidéo devient le résultat.",
			Fields: []Field{{Key: "op", Label: "Action", Kind: "select", Default: "toggle", Options: opts(
				"toggle", "Lancer ou arrêter", "start", "Lancer", "stop", "Arrêter",
				"togglepause", "Pause ou reprise", "pause", "Mettre en pause", "resume", "Reprendre")}}},
		{ID: "stream", Name: "Diffusion en direct", Glyph: "upload", Summary: "{op}",
			Description: "Lance ou arrête le stream.",
			Fields: []Field{{Key: "op", Label: "Action", Kind: "select", Default: "toggle", Options: opts(
				"toggle", "Lancer ou arrêter", "start", "Lancer", "stop", "Arrêter")}}},
		{ID: "replay", Name: "Replay", Glyph: "save", Summary: "{op}", Produces: true,
			Description: "Sauvegarde les dernières secondes (tampon de relecture), ou le lance et l'arrête. Après une sauvegarde, le chemin de la vidéo devient le résultat.",
			Fields: []Field{{Key: "op", Label: "Action", Kind: "select", Default: "save", Options: opts(
				"save", "Sauvegarder le replay", "start", "Lancer le tampon", "stop", "Arrêter le tampon", "toggle", "Lancer ou arrêter le tampon")}}},
		{ID: "mute", Name: "Couper le son d'une source", Glyph: "mic", Summary: "{op} {input}",
			Description: "Coupe ou rétablit le micro, le son du bureau ou une autre source audio.",
			Fields: []Field{
				{Key: "input", Label: "Source audio", Kind: "text", Template: true, Suggest: "inputs", Placeholder: "Mic/Aux, Audio du bureau…"},
				{Key: "op", Label: "Action", Kind: "select", Default: "toggle", Options: opts("toggle", "Couper ou rétablir", "mute", "Couper", "unmute", "Rétablir")}}},
		{ID: "volume", Name: "Volume d'une source", Glyph: "volume", Summary: "{input} : {db} dB",
			Description: "Règle le volume d'une source audio, en décibels comme dans le mélangeur d'OBS.",
			Fields: []Field{
				{Key: "input", Label: "Source audio", Kind: "text", Template: true, Suggest: "inputs"},
				{Key: "db", Label: "Volume (dB : 0 = maximum, -10, -20… -100 = silence)", Kind: "text", Template: true, Default: "0"}}},
		{ID: "source", Name: "Afficher ou masquer une source", Glyph: "view", Summary: "{op} {source}",
			Description: "Montre ou cache une source dans une scène (webcam, image, alerte…).",
			Fields: []Field{
				{Key: "source", Label: "Source", Kind: "text", Template: true, Suggest: "sources"},
				{Key: "op", Label: "Action", Kind: "select", Default: "toggle", Options: opts("toggle", "Afficher ou masquer", "show", "Afficher", "hide", "Masquer")},
				{Key: "scene", Label: "Dans la scène (vide = scène en cours)", Kind: "text", Template: true, Suggest: "scenes"}}},
		{ID: "text", Name: "Changer un texte", Glyph: "edit", Summary: "{input} : {text}",
			Description: "Remplace le contenu d'une source Texte (score, titre, message à l'écran…).",
			Fields: []Field{
				{Key: "input", Label: "Source Texte", Kind: "text", Template: true, Suggest: "texts"},
				{Key: "text", Label: "Nouveau texte", Kind: "textarea", Template: true, Default: "{{résultat}}"}}},
		{ID: "virtualcam", Name: "Caméra virtuelle", Glyph: "camera", Summary: "{op}",
			Description: "Lance ou arrête la caméra virtuelle d'OBS (pour Teams, Discord, Zoom…).",
			Fields: []Field{{Key: "op", Label: "Action", Kind: "select", Default: "toggle", Options: opts(
				"toggle", "Lancer ou arrêter", "start", "Lancer", "stop", "Arrêter")}}},
		{ID: "screenshot", Name: "Capture d'OBS", Glyph: "camera", Summary: "{source}", Produces: true,
			Description: "Enregistre une image de la scène en cours (ou d'une source). Son chemin devient le résultat.",
			Fields: []Field{
				{Key: "source", Label: "Scène ou source (vide = scène en cours)", Kind: "text", Template: true, Suggest: "scenes"},
				{Key: "path", Label: "Enregistrer sous", Kind: "text", Template: true, Default: `{{images}}\OBS {{date-heure}}.png`}}},
		{ID: "request", Name: "Requête OBS (avancé)", Glyph: "code", Summary: "{type}", Produces: true,
			Description: "Envoie n'importe quelle requête du protocole obs-websocket. La réponse (JSON) devient le résultat.",
			Fields: []Field{
				{Key: "type", Label: "Requête", Kind: "text", Template: true, Placeholder: "GetStats, SetCurrentSceneTransition…"},
				{Key: "data", Label: "Données (JSON, facultatif)", Kind: "textarea", Template: true, Placeholder: `{"transitionName": "Fondu"}`}}},
	},
	States: []PluginState{
		{ID: "connected", Name: "OBS ouvert", Kind: "bool"},
		{ID: "scene", Name: "Scène en cours", Kind: "text"},
		{ID: "recording", Name: "Enregistrement en cours", Kind: "bool", OnName: "REC", OffName: "Enregistrer", Glyph: "record",
			SetOn: &PluginCall{"record", map[string]string{"op": "start"}}, SetOff: &PluginCall{"record", map[string]string{"op": "stop"}}},
		{ID: "paused", Name: "Enregistrement en pause", Kind: "bool", OnName: "En pause", OffName: "Pause", Glyph: "pause", OnColor: "#FF9500",
			SetOn: &PluginCall{"record", map[string]string{"op": "pause"}}, SetOff: &PluginCall{"record", map[string]string{"op": "resume"}}},
		{ID: "streaming", Name: "Stream en cours", Kind: "bool", OnName: "En direct", OffName: "Stream", Glyph: "upload",
			SetOn: &PluginCall{"stream", map[string]string{"op": "start"}}, SetOff: &PluginCall{"stream", map[string]string{"op": "stop"}}},
		{ID: "replay", Name: "Tampon de replay actif", Kind: "bool", OnName: "Replay prêt", OffName: "Replay", Glyph: "save", OnColor: "#34C759",
			SetOn: &PluginCall{"replay", map[string]string{"op": "start"}}, SetOff: &PluginCall{"replay", map[string]string{"op": "stop"}}},
		{ID: "virtualcam", Name: "Caméra virtuelle active", Kind: "bool", OnName: "Caméra virtuelle", OffName: "Caméra virtuelle", Glyph: "camera", OnColor: "#34C759",
			SetOn: &PluginCall{"virtualcam", map[string]string{"op": "start"}}, SetOff: &PluginCall{"virtualcam", map[string]string{"op": "stop"}}},
	},
	Events: []PluginEvent{
		{ID: "scene_changed", Name: "Quand la scène change", Match: "Nom de la scène (vide = toutes)", Description: "Le nom de la scène est dans {{entrée}}."},
		{ID: "record_started", Name: "Quand l'enregistrement démarre"},
		{ID: "record_stopped", Name: "Quand l'enregistrement s'arrête", Description: "Le chemin de la vidéo est dans {{entrée}}."},
		{ID: "stream_started", Name: "Quand le stream démarre"},
		{ID: "stream_stopped", Name: "Quand le stream s'arrête"},
		{ID: "replay_saved", Name: "Quand un replay est sauvegardé", Description: "Le chemin de la vidéo est dans {{entrée}}."},
		{ID: "input_muted", Name: "Quand une source est coupée", Match: "Nom de la source (vide = toutes)", Description: "Le nom de la source est dans {{entrée}}."},
		{ID: "input_unmuted", Name: "Quand une source est rétablie", Match: "Nom de la source (vide = toutes)", Description: "Le nom de la source est dans {{entrée}}."},
		{ID: "connected", Name: "Quand OBS s'ouvre", Description: "Une fois Declic connecté à OBS."},
		{ID: "disconnected", Name: "Quand OBS se ferme"},
	},
}

type obsResp struct {
	ok   bool
	code int
	msg  string
	data json.RawMessage
}

type obsPlugin struct {
	mu       sync.Mutex
	host     *pluginHost
	settings map[string]string
	conn     *wsConn
	ready    chan struct{} // fermé une fois identifié
	pending  map[string]chan obsResp
	seq      int
	stop     chan struct{}
	done     chan struct{}
	wake     chan struct{}
	saved    chan string // chemins des replays sauvegardés (pour l'action)
}

func (o *obsPlugin) Manifest() *PluginManifest { return obsManifest }

func (o *obsPlugin) Start(settings map[string]string, host *pluginHost) {
	o.mu.Lock()
	o.settings, o.host = settings, host
	o.stop, o.done, o.wake = make(chan struct{}), make(chan struct{}), make(chan struct{}, 1)
	o.ready = make(chan struct{})
	o.pending = map[string]chan obsResp{}
	o.saved = make(chan string, 4)
	stop, done := o.stop, o.done
	o.mu.Unlock()
	go o.loop(stop, done)
}

func (o *obsPlugin) Stop() {
	o.mu.Lock()
	stop, done, c := o.stop, o.done, o.conn
	o.stop = nil
	o.mu.Unlock()
	if stop == nil {
		return
	}
	close(stop)
	if c != nil {
		c.Close()
	}
	<-done
}

var errOBSAuth = errors.New("auth")

func (o *obsPlugin) loop(stop, done chan struct{}) {
	defer close(done)
	defer func() {
		if p := recover(); p != nil {
			logf("obs : panne interne : %v\n%s", p, debug.Stack())
			o.host.Status("error", T("Panne interne de la connexion : détails dans declic.log"))
		}
	}()
	backoff := 2 * time.Second
	for {
		o.host.Status("connecting", "")
		connected, err := o.session(stop)
		select {
		case <-stop:
			return
		default:
		}
		wait := backoff
		switch {
		case errors.Is(err, errOBSAuth):
			o.host.Status("error", T("Mot de passe refusé par OBS : le vérifier ci-dessous."))
			wait = time.Minute
		case connected:
			backoff = 2 * time.Second
			wait = backoff
			o.host.Status("waiting", T("OBS fermé : reconnexion automatique à sa réouverture."))
		default:
			o.host.Status("waiting", T("En attente d'OBS (fermé, ou serveur WebSocket désactivé)."))
			if backoff < 15*time.Second {
				backoff += 3 * time.Second
			}
		}
		select {
		case <-stop:
			return
		case <-o.wake:
		case <-time.After(wait):
		}
	}
}

// session : connexion, identification, puis lecture jusqu'à la coupure.
func (o *obsPlugin) session(stop chan struct{}) (connected bool, err error) {
	addr := net.JoinHostPort(strings.TrimSpace(o.settings["host"]), strings.TrimSpace(o.settings["port"]))
	c, err := wsDial("ws://"+addr, "obswebsocket.json", 3*time.Second)
	if err != nil {
		return false, err
	}
	defer c.Close()
	o.mu.Lock()
	if o.stop != stop { // arrêté pendant la connexion
		o.mu.Unlock()
		return false, errors.New("arrêt")
	}
	o.conn = c
	o.mu.Unlock()
	defer func() {
		o.mu.Lock()
		o.conn = nil
		for id, ch := range o.pending {
			ch <- obsResp{msg: T("connexion à OBS perdue")}
			delete(o.pending, id)
		}
		select {
		case <-o.ready:
			o.ready = make(chan struct{})
		default:
		}
		o.mu.Unlock()
		if connected {
			for _, s := range []string{"connected", "recording", "paused", "streaming", "replay", "virtualcam"} {
				o.host.SetBool(s, false)
			}
			o.host.SetState("scene", "")
			o.host.Fire("disconnected", "", "")
		}
	}()
	// Hello → Identify → Identified
	_ = c.c.SetReadDeadline(time.Now().Add(5 * time.Second))
	var hello struct {
		Op int `json:"op"`
		D  struct {
			Auth *struct{ Challenge, Salt string } `json:"authentication"`
		} `json:"d"`
	}
	b, err := c.ReadMessage()
	if err != nil {
		return false, err
	}
	if json.Unmarshal(b, &hello) != nil || hello.Op != 0 {
		return false, errors.New(T("ce n'est pas OBS qui répond sur ce port"))
	}
	ident := map[string]any{"rpcVersion": 1, "eventSubscriptions": 1 | 4 | 8 | 64} // général, scènes, sources, sorties
	if a := hello.D.Auth; a != nil {
		pw := o.settings["password"]
		if pw == "" {
			return false, errOBSAuth
		}
		s1 := sha256.Sum256([]byte(pw + a.Salt))
		s2 := sha256.Sum256([]byte(base64.StdEncoding.EncodeToString(s1[:]) + a.Challenge))
		ident["authentication"] = base64.StdEncoding.EncodeToString(s2[:])
	}
	msg, _ := json.Marshal(map[string]any{"op": 1, "d": ident})
	if err := c.WriteText(msg); err != nil {
		return false, err
	}
	b, err = c.ReadMessage()
	if err != nil {
		var ce *wsCloseError
		if errors.As(err, &ce) && ce.Code == 4009 {
			return false, errOBSAuth
		}
		return false, err
	}
	var idf struct{ Op int }
	if json.Unmarshal(b, &idf) != nil || idf.Op != 2 {
		return false, errors.New(T("réponse inattendue d'OBS"))
	}
	_ = c.c.SetReadDeadline(time.Time{})
	connected = true
	o.mu.Lock()
	close(o.ready)
	o.mu.Unlock()
	o.host.Status("ok", "")
	o.host.Logf("connecté à OBS (%s)", addr)
	safeGo("obs refresh", o.refresh)
	for {
		b, err := c.ReadMessage()
		if err != nil {
			return true, err
		}
		o.handle(b)
	}
}

// refresh lit l'état d'OBS juste après la connexion.
func (o *obsPlugin) refresh() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	o.host.SetBool("connected", true)
	var sc struct {
		Name string `json:"currentProgramSceneName"`
	}
	if o.callInto(ctx, "GetCurrentProgramScene", nil, &sc) == nil {
		o.host.SetState("scene", sc.Name)
	}
	var out struct {
		Active bool `json:"outputActive"`
		Paused bool `json:"outputPaused"`
	}
	for _, r := range []struct{ req, state string }{{"GetRecordStatus", "recording"}, {"GetStreamStatus", "streaming"}, {"GetReplayBufferStatus", "replay"}, {"GetVirtualCamStatus", "virtualcam"}} {
		out.Active, out.Paused = false, false
		_ = o.callInto(ctx, r.req, nil, &out)
		o.host.SetBool(r.state, out.Active)
		if r.state == "recording" {
			o.host.SetBool("paused", out.Paused)
		}
	}
	o.host.Fire("connected", "", "")
}

func (o *obsPlugin) handle(b []byte) {
	var m struct {
		Op int             `json:"op"`
		D  json.RawMessage `json:"d"`
	}
	if json.Unmarshal(b, &m) != nil {
		return
	}
	switch m.Op {
	case 7: // réponse
		var r struct {
			ID     string `json:"requestId"`
			Status struct {
				Result  bool   `json:"result"`
				Code    int    `json:"code"`
				Comment string `json:"comment"`
			} `json:"requestStatus"`
			Data json.RawMessage `json:"responseData"`
		}
		if json.Unmarshal(m.D, &r) != nil {
			return
		}
		o.mu.Lock()
		ch := o.pending[r.ID]
		delete(o.pending, r.ID)
		o.mu.Unlock()
		if ch != nil {
			ch <- obsResp{ok: r.Status.Result, code: r.Status.Code, msg: r.Status.Comment, data: r.Data}
		}
	case 5: // événement
		var ev struct {
			Type string `json:"eventType"`
			Data struct {
				SceneName string `json:"sceneName"`
				Active    bool   `json:"outputActive"`
				State     string `json:"outputState"`
				Path      string `json:"outputPath"`
				Saved     string `json:"savedReplayPath"`
				Input     string `json:"inputName"`
				Muted     bool   `json:"inputMuted"`
			} `json:"eventData"`
		}
		if json.Unmarshal(m.D, &ev) != nil {
			return
		}
		d := ev.Data
		switch ev.Type {
		case "CurrentProgramSceneChanged":
			o.host.SetState("scene", d.SceneName)
			o.host.Fire("scene_changed", d.SceneName, d.SceneName)
		case "RecordStateChanged":
			switch d.State {
			case "OBS_WEBSOCKET_OUTPUT_STARTED":
				o.host.SetBool("recording", true)
				o.host.SetBool("paused", false)
				o.host.Fire("record_started", "", "")
			case "OBS_WEBSOCKET_OUTPUT_STOPPED":
				o.host.SetBool("recording", false)
				o.host.SetBool("paused", false)
				o.host.Fire("record_stopped", d.Path, d.Path)
			case "OBS_WEBSOCKET_OUTPUT_PAUSED":
				o.host.SetBool("paused", true)
			case "OBS_WEBSOCKET_OUTPUT_RESUMED":
				o.host.SetBool("paused", false)
			}
		case "StreamStateChanged":
			switch d.State {
			case "OBS_WEBSOCKET_OUTPUT_STARTED":
				o.host.SetBool("streaming", true)
				o.host.Fire("stream_started", "", "")
			case "OBS_WEBSOCKET_OUTPUT_STOPPED":
				o.host.SetBool("streaming", false)
				o.host.Fire("stream_stopped", "", "")
			}
		case "ReplayBufferStateChanged":
			o.host.SetBool("replay", d.Active)
		case "VirtualcamStateChanged":
			o.host.SetBool("virtualcam", d.Active)
		case "ReplayBufferSaved":
			o.mu.Lock()
			select {
			case o.saved <- d.Saved:
			default:
			}
			o.mu.Unlock()
			o.host.Fire("replay_saved", d.Saved, d.Saved)
		case "InputMuteStateChanged":
			if d.Muted {
				o.host.Fire("input_muted", d.Input, d.Input)
			} else {
				o.host.Fire("input_unmuted", d.Input, d.Input)
			}
		}
	}
}

// obsError : refus d'OBS, avec son code (voir RequestStatus du protocole).
type obsError struct {
	Code int
	Msg  string
}

func (e *obsError) Error() string {
	switch e.Code {
	case 600:
		return T("OBS ne trouve pas cet élément (vérifier le nom exact)") + obsDetail(e.Msg)
	case 500:
		return T("déjà en cours dans OBS")
	case 501:
		return T("pas en cours dans OBS")
	case 604:
		return T("non disponible dans OBS (option désactivée ?)") + obsDetail(e.Msg)
	case 204:
		return T("requête inconnue d'OBS") + obsDetail(e.Msg)
	}
	if e.Msg != "" {
		return "OBS : " + e.Msg
	}
	return fmt.Sprintf(T("OBS a refusé la demande (code %d)"), e.Code)
}

func obsDetail(m string) string {
	if m == "" {
		return ""
	}
	return " — " + m
}

// waitReady attend la connexion (quelques secondes si OBS vient de s'ouvrir).
func (o *obsPlugin) waitReady(ctx context.Context) error {
	o.mu.Lock()
	ready, wake := o.ready, o.wake
	running := o.stop != nil
	o.mu.Unlock()
	if !running {
		return errors.New(T("OBS Studio n'est pas activé : page Connexions de Declic"))
	}
	select {
	case <-ready:
		return nil
	default:
	}
	select {
	case wake <- struct{}{}: // retente tout de suite
	default:
	}
	select {
	case <-ready:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(4 * time.Second):
		return errors.New(T("OBS n'est pas joignable : est-il ouvert, avec le serveur WebSocket activé ?"))
	}
}

func (o *obsPlugin) call(ctx context.Context, typ string, data any) (json.RawMessage, error) {
	if err := o.waitReady(ctx); err != nil {
		return nil, err
	}
	o.mu.Lock()
	c := o.conn
	if c == nil {
		o.mu.Unlock()
		return nil, errors.New(T("connexion à OBS perdue"))
	}
	o.seq++
	id := strconv.Itoa(o.seq)
	ch := make(chan obsResp, 1)
	o.pending[id] = ch
	o.mu.Unlock()
	d := map[string]any{"requestType": typ, "requestId": id}
	if data != nil {
		d["requestData"] = data
	}
	msg, _ := json.Marshal(map[string]any{"op": 6, "d": d})
	if err := c.WriteText(msg); err != nil {
		o.mu.Lock()
		delete(o.pending, id)
		o.mu.Unlock()
		return nil, err
	}
	select {
	case r := <-ch:
		if !r.ok {
			if r.code == 0 {
				return nil, errors.New(r.msg)
			}
			return nil, &obsError{r.code, r.msg}
		}
		return r.data, nil
	case <-ctx.Done():
		o.mu.Lock()
		delete(o.pending, id)
		o.mu.Unlock()
		return nil, errors.New(T("OBS ne répond pas"))
	}
}

func (o *obsPlugin) callInto(ctx context.Context, typ string, data any, out any) error {
	b, err := o.call(ctx, typ, data)
	if err != nil {
		return err
	}
	if out != nil && len(b) > 0 {
		return json.Unmarshal(b, out)
	}
	return nil
}

// already : « déjà lancé » / « déjà arrêté » ne sont pas des erreurs.
func obsAlready(err error) error {
	var oe *obsError
	if errors.As(err, &oe) && (oe.Code == 500 || oe.Code == 501) {
		return nil
	}
	return err
}

func (o *obsPlugin) currentScene(ctx context.Context) (string, error) {
	var sc struct {
		Name string `json:"currentProgramSceneName"`
	}
	err := o.callInto(ctx, "GetCurrentProgramScene", nil, &sc)
	return sc.Name, err
}

func (o *obsPlugin) Do(ctx context.Context, action string, p map[string]string) (string, error) {
	op := p["op"]
	need := func(k, what string) (string, error) {
		v := strings.TrimSpace(p[k])
		if v == "" {
			return "", errors.New(what)
		}
		return v, nil
	}
	switch action {
	case "scene":
		s, err := need("scene", T("scène à choisir"))
		if err != nil {
			return "", err
		}
		_, err = o.call(ctx, "SetCurrentProgramScene", map[string]any{"sceneName": s})
		return "", err
	case "record":
		req := map[string]string{"start": "StartRecord", "stop": "StopRecord", "toggle": "ToggleRecord",
			"pause": "PauseRecord", "resume": "ResumeRecord", "togglepause": "ToggleRecordPause"}[op]
		if req == "" {
			req = "ToggleRecord"
		}
		var r struct {
			Path string `json:"outputPath"`
		}
		err := o.callInto(ctx, req, nil, &r)
		return r.Path, obsAlready(err)
	case "stream":
		req := map[string]string{"start": "StartStream", "stop": "StopStream"}[op]
		if req == "" {
			req = "ToggleStream"
		}
		_, err := o.call(ctx, req, nil)
		return "", obsAlready(err)
	case "virtualcam":
		req := map[string]string{"start": "StartVirtualCam", "stop": "StopVirtualCam"}[op]
		if req == "" {
			req = "ToggleVirtualCam"
		}
		_, err := o.call(ctx, req, nil)
		return "", obsAlready(err)
	case "replay":
		switch op {
		case "start", "stop", "toggle":
			req := map[string]string{"start": "StartReplayBuffer", "stop": "StopReplayBuffer", "toggle": "ToggleReplayBuffer"}[op]
			_, err := o.call(ctx, req, nil)
			return "", obsAlready(err)
		}
		o.mu.Lock()
		for len(o.saved) > 0 { // anciens replays déjà signalés
			<-o.saved
		}
		saved := o.saved
		o.mu.Unlock()
		if _, err := o.call(ctx, "SaveReplayBuffer", nil); err != nil {
			var oe *obsError
			if errors.As(err, &oe) && (oe.Code == 501 || oe.Code == 604) {
				return "", errors.New(T("le tampon de replay n'est pas lancé dans OBS (bouton « Démarrer le tampon de relecture »)"))
			}
			return "", err
		}
		select {
		case path := <-saved:
			return path, nil
		case <-time.After(10 * time.Second):
		case <-ctx.Done():
		}
		var r struct {
			Path string `json:"savedReplayPath"`
		}
		_ = o.callInto(ctx, "GetLastReplayBufferReplay", nil, &r)
		return r.Path, nil
	case "mute":
		in, err := need("input", T("source audio à choisir"))
		if err != nil {
			return "", err
		}
		if op == "mute" || op == "unmute" {
			_, err = o.call(ctx, "SetInputMute", map[string]any{"inputName": in, "inputMuted": op == "mute"})
		} else {
			_, err = o.call(ctx, "ToggleInputMute", map[string]any{"inputName": in})
		}
		return "", err
	case "volume":
		in, err := need("input", T("source audio à choisir"))
		if err != nil {
			return "", err
		}
		db, ok := parseNumber(p["db"])
		if !ok || db > 26 || db < -100 {
			return "", errors.New(T("volume invalide : un nombre de dB entre -100 et 0"))
		}
		_, err = o.call(ctx, "SetInputVolume", map[string]any{"inputName": in, "inputVolumeDb": db})
		return "", err
	case "source":
		src, err := need("source", T("source à choisir"))
		if err != nil {
			return "", err
		}
		scene := strings.TrimSpace(p["scene"])
		if scene == "" {
			if scene, err = o.currentScene(ctx); err != nil {
				return "", err
			}
		}
		var item struct {
			ID int `json:"sceneItemId"`
		}
		if err := o.callInto(ctx, "GetSceneItemId", map[string]any{"sceneName": scene, "sourceName": src}, &item); err != nil {
			var oe *obsError
			if errors.As(err, &oe) && oe.Code == 600 {
				return "", fmt.Errorf(T("la source « %s » n'est pas dans la scène « %s »"), src, scene)
			}
			return "", err
		}
		show := op == "show"
		if op != "show" && op != "hide" {
			var st struct {
				On bool `json:"sceneItemEnabled"`
			}
			if err := o.callInto(ctx, "GetSceneItemEnabled", map[string]any{"sceneName": scene, "sceneItemId": item.ID}, &st); err != nil {
				return "", err
			}
			show = !st.On
		}
		_, err = o.call(ctx, "SetSceneItemEnabled", map[string]any{"sceneName": scene, "sceneItemId": item.ID, "sceneItemEnabled": show})
		return "", err
	case "text":
		in, err := need("input", T("source Texte à choisir"))
		if err != nil {
			return "", err
		}
		_, err = o.call(ctx, "SetInputSettings", map[string]any{"inputName": in, "inputSettings": map[string]any{"text": p["text"]}})
		return "", err
	case "screenshot":
		src := strings.TrimSpace(p["source"])
		var err error
		if src == "" {
			if src, err = o.currentScene(ctx); err != nil {
				return "", err
			}
		}
		path := cleanPath(p["path"])
		if path == "" {
			path = filepath.Join(plat.KnownFolder("pictures"), "OBS "+time.Now().Format("2006-01-02 15-04-05")+".png")
		}
		ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), ".")
		switch ext {
		case "png", "jpg", "jpeg", "bmp", "webp":
		default:
			ext = "png"
			path += ".png"
		}
		if ext == "jpeg" {
			ext = "jpg"
		}
		_ = os.MkdirAll(filepath.Dir(path), 0o755)
		_, err = o.call(ctx, "SaveSourceScreenshot", map[string]any{"sourceName": src, "imageFormat": ext, "imageFilePath": path})
		return path, err
	case "request":
		typ, err := need("type", T("nom de la requête à indiquer"))
		if err != nil {
			return "", err
		}
		var data any
		if d := strings.TrimSpace(p["data"]); d != "" {
			if err := json.Unmarshal([]byte(d), &data); err != nil {
				return "", fmt.Errorf(T("données JSON invalides : %v"), err)
			}
		}
		b, err := o.call(ctx, typ, data)
		if err != nil {
			return "", err
		}
		return string(b), nil
	}
	return "", fmt.Errorf(T("action inconnue « %s »"), action)
}

func (o *obsPlugin) Options(ctx context.Context, source string) ([]string, error) {
	switch source {
	case "scenes":
		var r struct {
			Scenes []struct {
				Name  string `json:"sceneName"`
				Index int    `json:"sceneIndex"`
			} `json:"scenes"`
		}
		if err := o.callInto(ctx, "GetSceneList", nil, &r); err != nil {
			return nil, err
		}
		sort.Slice(r.Scenes, func(i, j int) bool { return r.Scenes[i].Index > r.Scenes[j].Index }) // ordre d'OBS
		out := []string{}
		for _, s := range r.Scenes {
			out = append(out, s.Name)
		}
		return out, nil
	case "inputs", "texts":
		var r struct {
			Inputs []struct {
				Name string `json:"inputName"`
				Kind string `json:"unversionedInputKind"`
			} `json:"inputs"`
		}
		if err := o.callInto(ctx, "GetInputList", nil, &r); err != nil {
			return nil, err
		}
		out := []string{}
		for _, in := range r.Inputs {
			if source == "texts" && !strings.HasPrefix(in.Kind, "text_") {
				continue
			}
			out = append(out, in.Name)
		}
		return out, nil
	case "sources":
		scenes, err := o.Options(ctx, "scenes")
		if err != nil {
			return nil, err
		}
		seen := map[string]bool{}
		out := []string{}
		for _, s := range scenes {
			var r struct {
				Items []struct {
					Name string `json:"sourceName"`
				} `json:"sceneItems"`
			}
			if o.callInto(ctx, "GetSceneItemList", map[string]any{"sceneName": s}, &r) != nil {
				continue
			}
			for _, it := range r.Items {
				if !seen[it.Name] {
					seen[it.Name] = true
					out = append(out, it.Name)
				}
			}
		}
		return out, nil
	}
	return []string{}, nil
}
