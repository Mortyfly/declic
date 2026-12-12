//go:build !windows

package main

import (
	"bufio"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Faux OBS : protocole obs-websocket 5 réduit à ce que Déclic utilise.
type fakeOBS struct {
	ln       net.Listener
	password string
	mu       sync.Mutex
	scene    string
	rec      bool
	conns    []*wsConn
}

func newFakeOBS(t *testing.T, password string) *fakeOBS {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeOBS{ln: ln, password: password, scene: "Jeu"}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go f.serve(c)
		}
	}()
	t.Cleanup(func() { ln.Close(); f.dropAll() })
	return f
}

func (f *fakeOBS) port() string { return strconv.Itoa(f.ln.Addr().(*net.TCPAddr).Port) }

func (f *fakeOBS) dropAll() {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.conns {
		c.Close()
	}
	f.conns = nil
}

func (f *fakeOBS) send(c *wsConn, op int, d any) {
	b, _ := json.Marshal(map[string]any{"op": op, "d": d})
	_ = c.WriteText(b)
}

func (f *fakeOBS) event(c *wsConn, typ string, data map[string]any) {
	f.send(c, 5, map[string]any{"eventType": typ, "eventIntent": 1, "eventData": data})
}

func (f *fakeOBS) serve(raw net.Conn) {
	br := bufio.NewReader(raw)
	req, err := http.ReadRequest(br)
	if err != nil {
		raw.Close()
		return
	}
	h := sha1.Sum([]byte(req.Header.Get("Sec-WebSocket-Key") + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	_, _ = raw.Write([]byte("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: " +
		base64.StdEncoding.EncodeToString(h[:]) + "\r\n\r\n"))
	c := &wsConn{c: raw, r: br, server: true}
	f.mu.Lock()
	f.conns = append(f.conns, c)
	f.mu.Unlock()
	defer c.Close()
	salt, challenge := "sel", "defi"
	hello := map[string]any{"obsWebSocketVersion": "5.5.0", "rpcVersion": 1}
	if f.password != "" {
		hello["authentication"] = map[string]string{"challenge": challenge, "salt": salt}
	}
	f.send(c, 0, hello)
	b, err := c.ReadMessage()
	if err != nil {
		return
	}
	var id struct {
		D struct {
			Auth string `json:"authentication"`
		} `json:"d"`
	}
	_ = json.Unmarshal(b, &id)
	if f.password != "" {
		s1 := sha256.Sum256([]byte(f.password + salt))
		s2 := sha256.Sum256([]byte(base64.StdEncoding.EncodeToString(s1[:]) + challenge))
		if id.D.Auth != base64.StdEncoding.EncodeToString(s2[:]) {
			_ = c.writeFrame(0x8, []byte{0x0F, 0xA9}) // 4009
			return
		}
	}
	f.send(c, 2, map[string]any{"negotiatedRpcVersion": 1})
	for {
		b, err := c.ReadMessage()
		if err != nil {
			return
		}
		var m struct {
			D struct {
				Type string         `json:"requestType"`
				ID   string         `json:"requestId"`
				Data map[string]any `json:"requestData"`
			} `json:"d"`
		}
		_ = json.Unmarshal(b, &m)
		ok, code, data := true, 100, map[string]any{}
		f.mu.Lock()
		var after func()
		switch m.D.Type {
		case "GetCurrentProgramScene":
			data["currentProgramSceneName"] = f.scene
		case "GetRecordStatus":
			data["outputActive"], data["outputPaused"] = f.rec, false
		case "GetStreamStatus", "GetVirtualCamStatus":
			data["outputActive"] = false
		case "GetReplayBufferStatus":
			data["outputActive"] = true
		case "GetSceneList":
			data["scenes"] = []map[string]any{{"sceneName": "Pause", "sceneIndex": 0}, {"sceneName": "Jeu", "sceneIndex": 1}}
		case "SetCurrentProgramScene":
			s, _ := m.D.Data["sceneName"].(string)
			if s != "Jeu" && s != "Pause" {
				ok, code = false, 600
				break
			}
			f.scene = s
			after = func() { f.event(c, "CurrentProgramSceneChanged", map[string]any{"sceneName": s}) }
		case "StartRecord":
			if f.rec {
				ok, code = false, 500
				break
			}
			f.rec = true
			after = func() {
				f.event(c, "RecordStateChanged", map[string]any{"outputActive": true, "outputState": "OBS_WEBSOCKET_OUTPUT_STARTED"})
			}
		case "StopRecord":
			f.rec = false
			data["outputPath"] = `C:\Videos\rec.mkv`
			after = func() {
				f.event(c, "RecordStateChanged", map[string]any{"outputActive": false, "outputState": "OBS_WEBSOCKET_OUTPUT_STOPPED", "outputPath": `C:\Videos\rec.mkv`})
			}
		case "SaveReplayBuffer":
			after = func() { f.event(c, "ReplayBufferSaved", map[string]any{"savedReplayPath": `C:\Videos\replay.mkv`}) }
		case "ToggleInputMute":
			after = func() {
				f.event(c, "InputMuteStateChanged", map[string]any{"inputName": "Mic/Aux", "inputMuted": true})
			}
		default:
			ok, code = false, 204
		}
		f.mu.Unlock()
		f.send(c, 7, map[string]any{"requestType": m.D.Type, "requestId": m.D.ID,
			"requestStatus": map[string]any{"result": ok, "code": code}, "responseData": data})
		if after != nil {
			after()
		}
	}
}

func waitForMsg(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("délai dépassé : %s", what)
}

func pluginStatus(id string) (string, string) {
	for _, v := range plugins.Views() {
		if v.ID == id {
			return v.Status, v.Message
		}
	}
	return "", ""
}

func TestOBSPlugin(t *testing.T) {
	old := plugins
	t.Cleanup(func() {
		if plugins != nil {
			plugins.StopAll()
		}
		plugins = old
	})
	plat = &otherPlatform{}
	f := newFakeOBS(t, "secret")
	plugins = NewPlugins(t.TempDir(), builtinPlugins)
	var mu sync.Mutex
	var fired []string
	plugins.fire = func(kind, detail, input string) {
		mu.Lock()
		fired = append(fired, kind+"|"+input)
		mu.Unlock()
	}
	hasFired := func(s string) func() bool {
		return func() bool {
			mu.Lock()
			defer mu.Unlock()
			for _, x := range fired {
				if x == s {
					return true
				}
			}
			return false
		}
	}
	on := true
	// Mauvais mot de passe : refusé, et dit clairement.
	if err := plugins.Configure("obs", &on, map[string]string{"port": f.port(), "password": "faux"}, nil); err != nil {
		t.Fatal(err)
	}
	waitForMsg(t, "refus du mot de passe", func() bool { s, _ := pluginStatus("obs"); return s == "error" })
	// Le secret n'est jamais renvoyé à l'interface.
	var v pluginView
	for _, x := range plugins.Views() {
		if x.ID == "obs" {
			v = x
		}
	}
	if v.Values["password"] != "" || !v.SecretsSet["password"] {
		t.Fatalf("secret exposé ou perdu : %+v", v.Values)
	}
	if err := plugins.Configure("obs", nil, map[string]string{"password": "secret"}, nil); err != nil {
		t.Fatal(err)
	}
	waitForMsg(t, "connexion", func() bool { s, _ := pluginStatus("obs"); return s == "ok" })
	waitForMsg(t, "état initial", func() bool { v, _ := plugins.State("obs.scene"); return v == "Jeu" })
	waitForMsg(t, "événement connecté", hasFired("obs.connected|"))
	if v, _ := plugins.State("obs.recording"); v != "non" {
		t.Fatalf("recording = %q", v)
	}
	if v, _ := plugins.State("obs.replay"); v != "oui" {
		t.Fatalf("replay = %q", v)
	}
	ctx := context.Background()
	// Scène, via une étape de raccourci et une variable.
	e := NewEngine(nil)
	sc := &Shortcut{ID: "x", Name: "Pause", Actions: []Action{
		{Type: "obs.scene", Params: map[string]string{"scene": "Pause"}},
		{Type: "set_var", Params: map[string]string{"name": "s", "value": "{{obs.scene}}"}},
	}}
	if r := e.run(sc, &runCtx{ctx: ctx, vars: map[string]string{}}); !r.OK {
		t.Fatal(r.Error)
	}
	waitForMsg(t, "scène changée", func() bool { v, _ := plugins.State("obs.scene"); return v == "Pause" })
	waitForMsg(t, "événement de scène", hasFired("obs.scene_changed|Pause"))
	if _, err := plugins.Do(ctx, "obs", "scene", map[string]string{"scene": "Inconnue"}); err == nil || !strings.Contains(err.Error(), "nom exact") {
		t.Fatalf("scène inconnue : %v", err)
	}
	// Enregistrement : lancer deux fois n'est pas une erreur ; l'arrêt donne le fichier.
	for i := 0; i < 2; i++ {
		if _, err := plugins.Do(ctx, "obs", "record", map[string]string{"op": "start"}); err != nil {
			t.Fatal(err)
		}
	}
	waitForMsg(t, "enregistrement", func() bool { v, _ := plugins.State("obs.recording"); return v == "oui" })
	p, err := plugins.Do(ctx, "obs", "record", map[string]string{"op": "stop"})
	if err != nil || p != `C:\Videos\rec.mkv` {
		t.Fatalf("arrêt : %q %v", p, err)
	}
	waitForMsg(t, "événement d'arrêt", hasFired(`obs.record_stopped|C:\Videos\rec.mkv`))
	// Replay : le chemin arrive par l'événement.
	if p, err := plugins.Do(ctx, "obs", "replay", map[string]string{"op": "save"}); err != nil || p != `C:\Videos\replay.mkv` {
		t.Fatalf("replay : %q %v", p, err)
	}
	if _, err := plugins.Do(ctx, "obs", "mute", map[string]string{"input": "Mic/Aux"}); err != nil {
		t.Fatal(err)
	}
	waitForMsg(t, "micro coupé", hasFired("obs.input_muted|Mic/Aux"))
	if l, err := (&obsPlugin{}).Options(ctx, "x"); err != nil || len(l) != 0 {
		t.Fatal("options inconnues")
	}
	pl := plugins.entries["obs"].impl
	if l, err := pl.Options(ctx, "scenes"); err != nil || strings.Join(l, ",") != "Jeu,Pause" {
		t.Fatalf("scènes : %v %v", l, err)
	}
	if _, err := plugins.Do(ctx, "obs", "request", map[string]string{"type": "Nimporte"}); err == nil {
		t.Fatal("requête inconnue acceptée")
	}
	// OBS se ferme : états remis à zéro, événement, puis reconnexion.
	f.dropAll()
	waitForMsg(t, "déconnexion", hasFired("obs.disconnected|"))
	if v, _ := plugins.State("obs.connected"); v != "non" {
		t.Fatalf("connected = %q", v)
	}
	waitForMsg(t, "reconnexion", func() bool { v, _ := plugins.State("obs.connected"); return v == "oui" })
	// Désactivé : l'action le dit.
	off := false
	_ = plugins.Configure("obs", &off, nil, nil)
	if _, err := plugins.Do(ctx, "obs", "scene", map[string]string{"scene": "Jeu"}); err == nil || !strings.Contains(err.Error(), "Connexions") {
		t.Fatalf("désactivé : %v", err)
	}
	if _, ok := plugins.State("obs.scene"); ok {
		t.Fatal("état d'une connexion désactivée")
	}
	// Réglages relus depuis le disque.
	ps2 := NewPlugins(plugins.path[:strings.LastIndex(plugins.path, "/")], builtinPlugins)
	if c := ps2.conf["obs"]; c == nil || c.Settings["port"] != f.port() || c.Secrets["password"] == "" {
		t.Fatalf("réglages perdus : %+v", c)
	}
}

func TestBoolConditions(t *testing.T) {
	if !evalCondition("oui", "istrue", "") || evalCondition("non", "istrue", "") || !evalCondition("", "isfalse", "") || !evalCondition("Yes", "istrue", "") {
		t.Fatal("istrue / isfalse")
	}
}
