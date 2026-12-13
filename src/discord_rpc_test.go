//go:build !windows

package main

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// fakeDiscord : l'appli Discord vue par son canal local.
type fakeDiscord struct {
	mu        sync.Mutex
	voice     discordVoice
	channel   string
	channelID string
	authorize int // demandes d'autorisation reçues
	deny      bool
	cmds      []string
	conns     []net.Conn
}

func (f *fakeDiscord) dial() (io.ReadWriteCloser, error) {
	a, b := net.Pipe()
	f.mu.Lock()
	f.conns = append(f.conns, b)
	f.mu.Unlock()
	go f.serve(b)
	return a, nil
}

func (f *fakeDiscord) push(evt string, data any) {
	f.mu.Lock()
	conns := append([]net.Conn(nil), f.conns...)
	f.mu.Unlock()
	d, _ := json.Marshal(data)
	for _, c := range conns {
		_ = rpcWrite(c, 1, rpcFrame{Cmd: "DISPATCH", Evt: evt, Data: d})
	}
}

func (f *fakeDiscord) serve(c net.Conn) {
	defer c.Close()
	if _, _, err := rpcRead(c); err != nil { // poignée de main
		return
	}
	_ = rpcWrite(c, 1, rpcFrame{Cmd: "DISPATCH", Evt: "READY", Data: json.RawMessage(`{"v":1}`)})
	for {
		_, b, err := rpcRead(c)
		if err != nil {
			return
		}
		var in struct {
			Cmd   string          `json:"cmd"`
			Evt   string          `json:"evt"`
			Nonce string          `json:"nonce"`
			Args  json.RawMessage `json:"args"`
		}
		_ = json.Unmarshal(b, &in)
		f.mu.Lock()
		f.cmds = append(f.cmds, in.Cmd)
		out := rpcFrame{Cmd: in.Cmd, Nonce: in.Nonce, Evt: in.Evt, Data: json.RawMessage(`{}`)}
		errOut := func(code int, msg string) {
			out.Evt = "ERROR"
			out.Data, _ = json.Marshal(map[string]any{"code": code, "message": msg})
		}
		switch in.Cmd {
		case "AUTHORIZE":
			f.authorize++
			if f.deny {
				errOut(5000, "OAuth2 Error: access_denied")
			} else {
				out.Data = json.RawMessage(`{"code":"CODE123"}`)
			}
		case "AUTHENTICATE":
			var a struct {
				AccessToken string `json:"access_token"`
			}
			_ = json.Unmarshal(in.Args, &a)
			if a.AccessToken != "JETON" {
				errOut(4009, "Invalid OAuth2 access token")
			}
		case "GET_VOICE_SETTINGS":
			out.Data, _ = json.Marshal(f.voice)
		case "SET_VOICE_SETTINGS":
			var v map[string]bool
			_ = json.Unmarshal(in.Args, &v)
			if m, ok := v["mute"]; ok {
				f.voice.Mute = m
			}
			if d, ok := v["deaf"]; ok {
				f.voice.Deaf = d
			}
			out.Data, _ = json.Marshal(f.voice)
		case "GET_SELECTED_VOICE_CHANNEL":
			if f.channel == "" {
				out.Data = json.RawMessage(`null`)
			} else {
				out.Data, _ = json.Marshal(map[string]string{"id": f.channelID, "name": f.channel})
			}
		case "SELECT_VOICE_CHANNEL":
			var a struct {
				ChannelID *string `json:"channel_id"`
			}
			_ = json.Unmarshal(in.Args, &a)
			f.channel, f.channelID = "", ""
			if a.ChannelID != nil {
				f.channel, f.channelID = "Salon "+*a.ChannelID, *a.ChannelID
			}
		case "GET_CHANNEL":
			var a struct {
				ChannelID string `json:"channel_id"`
			}
			_ = json.Unmarshal(in.Args, &a)
			out.Data, _ = json.Marshal(map[string]string{"id": a.ChannelID, "name": "Vocal " + a.ChannelID})
		}
		v := f.voice
		f.mu.Unlock()
		_ = rpcWrite(c, 1, out)
		if in.Cmd == "SET_VOICE_SETTINGS" {
			f.push("VOICE_SETTINGS_UPDATE", v)
		}
		if in.Cmd == "SELECT_VOICE_CHANNEL" {
			f.push("VOICE_CHANNEL_SELECT", map[string]any{})
		}
	}
}

func pluginStateVal(id, key string) string {
	for _, v := range plugins.Views() {
		if v.ID == id {
			return v.StateVals[key]
		}
	}
	return ""
}

func TestDiscordDirectControl(t *testing.T) {
	t.Setenv("DECLIC_DATA", t.TempDir())
	old, oldDial, oldURL := plugins, dialDiscord, discordTokenURL
	t.Cleanup(func() {
		if plugins != nil {
			plugins.StopAll()
		}
		plugins, dialDiscord, discordTokenURL = old, oldDial, oldURL
	})
	p := &otherPlatform{Procs: map[string]bool{"discord.exe": true}}
	plat = p
	fd := &fakeDiscord{channel: ""}
	dialDiscord = fd.dial
	var exchanges []string
	tok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		exchanges = append(exchanges, r.Form.Get("grant_type")+":"+r.Form.Get("code")+":"+r.Form.Get("redirect_uri")+":"+r.Form.Get("client_secret"))
		_, _ = io.WriteString(w, `{"access_token":"JETON","refresh_token":"R","expires_in":604800}`)
	}))
	defer tok.Close()
	discordTokenURL = tok.URL

	plugins = NewPlugins(t.TempDir(), builtinPlugins)
	var mu sync.Mutex
	var fired []string
	plugins.fire = func(kind, detail, input string) {
		mu.Lock()
		fired = append(fired, kind+"|"+input)
		mu.Unlock()
	}
	has := func(s string) func() bool {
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
	if err := plugins.Configure("discord", &on, map[string]string{"clientId": "123", "clientSecret": "SECRET",
		"favorites": "Équipe | https://discord.com/channels/111/222\nhttps://discord.com/channels/111/333\nligne sans lien"}, nil); err != nil {
		t.Fatal(err)
	}
	waitForMsg(t, "contrôle direct établi", func() bool { s, m := pluginStatus("discord"); return s == "ok" && strings.Contains(m, "direct actif") })
	if len(exchanges) != 1 || exchanges[0] != "authorization_code:CODE123:"+discordRedirect+":SECRET" {
		t.Fatalf("échange du code : %v", exchanges)
	}
	if v := pluginStateVal("discord", "muted"); v != T("non") {
		t.Fatalf("état du micro : %q", v)
	}
	ctx := context.Background()
	// Basculer : micro coupé, état et événement suivis.
	if _, err := plugins.Do(ctx, "discord", "mute", map[string]string{"op": "toggle"}); err != nil {
		t.Fatal(err)
	}
	waitForMsg(t, "micro coupé", func() bool { return pluginStateVal("discord", "muted") == T("oui") })
	waitForMsg(t, "événement micro coupé", has("discord.muted|"))
	// « Couper » quand c'est déjà coupé : reste coupé.
	if _, err := plugins.Do(ctx, "discord", "mute", map[string]string{"op": "on"}); err != nil {
		t.Fatal(err)
	}
	fd.mu.Lock()
	if !fd.voice.Mute {
		t.Fatal("« couper » a rétabli le micro")
	}
	fd.mu.Unlock()
	// Son coupé, puis micro rétabli : le son revient aussi.
	_, _ = plugins.Do(ctx, "discord", "deafen", map[string]string{"op": "on"})
	_, _ = plugins.Do(ctx, "discord", "mute", map[string]string{"op": "off"})
	fd.mu.Lock()
	if fd.voice.Mute || fd.voice.Deaf {
		t.Fatalf("micro et son attendus rétablis : %+v", fd.voice)
	}
	fd.mu.Unlock()
	// Salon vocal : rejoindre par le lien, puis quitter.
	if _, err := plugins.Do(ctx, "discord", "join", map[string]string{"link": "https://discord.com/channels/111/222"}); err != nil {
		t.Fatal(err)
	}
	waitForMsg(t, "salon rejoint", has("discord.voice_joined|Salon 222"))
	if v := pluginStateVal("discord", "voice"); v != "Salon 222" {
		t.Fatalf("salon : %q", v)
	}
	_, _ = plugins.Do(ctx, "discord", "leave", nil)
	waitForMsg(t, "salon quitté", has("discord.voice_left|Salon 222"))

	// Widget : micro, son, un bouton par salon favori (nom donné ou lu dans
	// Discord), raccrocher ; un appui sur un salon le rejoint, un autre le quitte.
	wd, _, ok := plugins.Widget("discord.voix")
	if !ok {
		t.Fatal("widget absent")
	}
	var labels []string
	for _, b := range wd.Buttons {
		labels = append(labels, b.Label)
	}
	if strings.Join(labels, ",") != "Micro,Son,Équipe,Vocal 333,Raccrocher" {
		t.Fatalf("boutons : %v", labels)
	}
	b := wd.Buttons[3]
	if _, err := plugins.Do(ctx, "discord", b.Action, b.Params); err != nil {
		t.Fatal(err)
	}
	waitForMsg(t, "salon favori rejoint", func() bool { return pluginStateVal("discord", "voiceId") == "333" })
	if _, err := plugins.Do(ctx, "discord", b.Action, b.Params); err != nil {
		t.Fatal(err)
	}
	waitForMsg(t, "salon favori quitté", func() bool { return pluginStateVal("discord", "voiceId") == "" })

	// Redémarrage : le jeton gardé suffit, pas de nouvelle demande dans Discord.
	plugins.StopAll()
	plugins = NewPlugins(t.TempDir(), builtinPlugins)
	plugins.fire = func(string, string, string) {}
	if err := plugins.Configure("discord", &on, map[string]string{"clientId": "123", "clientSecret": "SECRET"}, nil); err != nil {
		t.Fatal(err)
	}
	waitForMsg(t, "reconnexion", func() bool { s, m := pluginStatus("discord"); return s == "ok" && strings.Contains(m, "direct actif") })
	fd.mu.Lock()
	n := fd.authorize
	fd.mu.Unlock()
	if n != 1 || len(exchanges) != 1 {
		t.Fatalf("nouvelle autorisation demandée : %d, échanges %v", n, exchanges)
	}
}

func TestDiscordDirectDenied(t *testing.T) {
	t.Setenv("DECLIC_DATA", t.TempDir())
	old, oldDial := plugins, dialDiscord
	t.Cleanup(func() {
		if plugins != nil {
			plugins.StopAll()
		}
		plugins, dialDiscord = old, oldDial
	})
	plat = &otherPlatform{Procs: map[string]bool{"discord.exe": true}}
	fd := &fakeDiscord{deny: true}
	dialDiscord = fd.dial
	plugins = NewPlugins(t.TempDir(), builtinPlugins)
	plugins.fire = func(string, string, string) {}
	on := true
	_ = plugins.Configure("discord", &on, map[string]string{"clientId": "123", "clientSecret": "S"}, nil)
	waitForMsg(t, "refus signalé", func() bool { s, m := pluginStatus("discord"); return s == "error" && strings.Contains(m, "refusée") })
	// Sans contrôle direct ni raccourci : « couper » explique quoi régler.
	if _, err := plugins.Do(context.Background(), "discord", "mute", map[string]string{"op": "on"}); err == nil {
		t.Fatal("couper sans contrôle direct accepté")
	}
	fd.mu.Lock()
	n := fd.authorize
	fd.mu.Unlock()
	if n != 1 {
		t.Fatalf("demandes répétées après refus : %d", n)
	}
}
