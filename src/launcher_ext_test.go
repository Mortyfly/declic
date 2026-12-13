//go:build !windows

package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestLauncherExtensions(t *testing.T) {
	app, _ := setup(t)
	var lastBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/chat/completions":
			b, _ := io.ReadAll(r.Body)
			lastBody = string(b)
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"  Bonjour !  "}}]}`))
		case "/find":
			_, _ = w.Write([]byte(`[{"t":"Doc","u":"https://exemple.fr/doc"},{"t":"Piège","u":"file:///C:/x"}]`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()
	manifest := `{"id":"ia-test","name":"IA","version":"1.0","description":"test",
	 "settings":[{"key":"url","label":"Adresse","kind":"text"}],
	 "http":{"base":"{{url}}"},
	 "actions":[{"id":"ask","name":"Demander","produces":true,"fields":[{"key":"prompt","label":"Q","kind":"text"}],
	   "request":{"method":"POST","path":"/v1/chat/completions","body":"{\"q\":\"{{prompt}}\"}","result":"choices.0.message.content"}},
	   {"id":"find","name":"Chercher","produces":true,"fields":[{"key":"q","label":"Q","kind":"text"}],"request":{"path":"/find"}}],
	 "launcher":[{"id":"ask","keyword":"ia","name":"Demander","action":"ask","param":"prompt","mode":"answer"},
	   {"id":"find","keyword":"doc","name":"Docs","action":"find","param":"q","mode":"list","list":{"title":"t","url":"u"}}]}`
	plugins = NewPlugins(t.TempDir(), builtinPlugins)
	m, err := installPlugin([]byte(manifest))
	if err != nil {
		t.Fatal(err)
	}
	// Mot-clé invalide refusé.
	if _, err := installPlugin([]byte(strings.Replace(manifest, `"keyword":"ia",`, ``, 1))); err == nil {
		t.Fatal("extension sans mot-clé acceptée")
	}
	l := NewLauncher(app)
	app.launcher = l
	if len(l.searchExtensions("ia salut")) != 0 {
		t.Fatal("extension d'une connexion arrêtée")
	}
	on := true
	if err := plugins.Configure(m.ID, &on, map[string]string{"url": srv.URL}, nil); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 40 && len(plugins.LauncherExts()) == 0; i++ {
		time.Sleep(50 * time.Millisecond)
	}
	if h := l.searchExtensions("ia"); len(h) != 1 || h[0].Kind != "exthint" || h[0].target != "ia " {
		t.Fatalf("rappel : %+v", h)
	}
	if h := l.searchExtensions("i"); len(h) != 0 {
		t.Fatal("rappel dès une lettre")
	}
	res := l.Search(`ia dis "bonjour"`)
	if len(res) == 0 || res[0].Kind != "ext" {
		t.Fatalf("recherche : %+v", res)
	}
	out, err := l.RunExt(context.Background(), res[0].ID)
	if err != nil || out.Mode != "answer" || out.Answer != "Bonjour !" {
		t.Fatalf("réponse : %+v %v", out, err)
	}
	var body map[string]string
	if json.Unmarshal([]byte(lastBody), &body) != nil || body["q"] != `dis "bonjour"` {
		t.Fatalf("corps : %s", lastBody)
	}
	res = l.Search("doc rapport")
	out, err = l.RunExt(context.Background(), res[0].ID)
	if err != nil || out.Mode != "list" || len(out.Items) != 2 || out.Items[0].URL != "https://exemple.fr/doc" || out.Items[1].URL != "" {
		t.Fatalf("liste : %+v %v", out, err)
	}
	if _, err := l.RunExt(context.Background(), "ext:inconnu"); err == nil {
		t.Fatal("identifiant inconnu accepté")
	}
}
