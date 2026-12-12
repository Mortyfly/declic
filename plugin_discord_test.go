package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDiscordWebhook(t *testing.T) {
	var got []map[string]any
	var files []string
	status := 200
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("wait") != "true" {
			t.Errorf("wait manquant : %s", r.URL)
		}
		m := map[string]any{}
		if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
			_ = r.ParseMultipartForm(1 << 20)
			_ = json.Unmarshal([]byte(r.FormValue("payload_json")), &m)
			for k, fh := range r.MultipartForm.File {
				f, _ := fh[0].Open()
				b, _ := io.ReadAll(f)
				files = append(files, k+"="+fh[0].Filename+":"+string(b))
			}
		} else {
			_ = json.NewDecoder(r.Body).Decode(&m)
		}
		got = append(got, m)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, `{"message":"Unknown Webhook"}`)
	}))
	defer srv.Close()

	d := &discordPlugin{settings: map[string]string{"webhook": srv.URL + "/api/webhooks/1/abc", "name": "Déclic"}, client: srv.Client(),
		allow: func(u string) bool { return strings.HasPrefix(u, srv.URL) }}
	ctx := context.Background()
	if _, err := d.Do(ctx, "send", map[string]string{"message": "Partie lancée @everyone"}); err != nil {
		t.Fatal(err)
	}
	if got[0]["content"] != "Partie lancée @everyone" || got[0]["username"] != "Déclic" {
		t.Fatalf("message : %+v", got[0])
	}
	if am, _ := got[0]["allowed_mentions"].(map[string]any); am == nil {
		t.Fatal("mentions non bloquées")
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "clip.txt")
	_ = os.WriteFile(p, []byte("abc"), 0o644)
	if _, err := d.Do(ctx, "file", map[string]string{"path": p, "message": "Voilà", "name": "Bot"}); err != nil {
		t.Fatal(err)
	}
	if got[1]["content"] != "Voilà" || got[1]["username"] != "Bot" || len(files) != 1 || files[0] != "files[0]=clip.txt:abc" {
		t.Fatalf("fichier : %+v %v", got[1], files)
	}
	if _, err := d.Do(ctx, "send", map[string]string{"message": strings.Repeat("a", 2001)}); err == nil {
		t.Fatal("message trop long accepté")
	}
	status = 404
	if _, err := d.Do(ctx, "send", map[string]string{"message": "x"}); err == nil || !strings.Contains(err.Error(), "webhook") {
		t.Fatalf("webhook supprimé : %v", err)
	}
	// Sans test : seules les adresses de Discord sont acceptées.
	d2 := &discordPlugin{settings: map[string]string{"webhook": "https://exemple.com/api/webhooks/1/abc"}}
	if _, err := d2.Do(ctx, "send", map[string]string{"message": "x"}); err == nil {
		t.Fatal("webhook hors Discord accepté")
	}
	if !discordWebhookRe.MatchString("https://discord.com/api/webhooks/123456/AbC_-9") || !discordWebhookRe.MatchString("https://canary.discordapp.com/api/v10/webhooks/1/x") {
		t.Fatal("webhook Discord refusé")
	}
	if _, err := (&discordPlugin{settings: map[string]string{}}).Do(ctx, "mute", nil); err == nil {
		t.Fatal("micro sans raccourci réglé")
	}
}

func TestDiscordLink(t *testing.T) {
	for in, want := range map[string]string{
		"https://discord.com/channels/111/222":   "discord://-/channels/111/222",
		"https://discord.com/channels/@me/333":   "discord://-/channels/@me/333",
		"https://ptb.discord.com/channels/1/2/3": "discord://-/channels/1/2/3",
		"":                                       "discord://",
		"https://autre-site.com/channels/1/2":    "discord://",
		"javascript:alert(1)":                    "discord://",
	} {
		if got := discordAppLink(in); got != want {
			t.Errorf("%q → %q, attendu %q", in, got, want)
		}
	}
}
