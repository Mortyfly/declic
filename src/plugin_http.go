package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Connexions « web » : décrites entièrement par leur manifeste (aucun code).
// Une action envoie une requête à l'appli (adresse donnée dans les
// réglages), un état est relu toutes les quelques secondes. Home Assistant,
// Elgato, WLED, Shelly, Hue, VLC… et celles de la communauté (.declicplugin).

// HTTPSpec : l'adresse de base et les en-têtes communs.
type HTTPSpec struct {
	Base    string            `json:"base"` // « http://{{host}}:{{port}} »
	Headers map[string]string `json:"headers,omitempty"`
	Timeout int               `json:"timeout,omitempty"` // secondes (5 par défaut)
	Every   int               `json:"every,omitempty"`   // relecture des états, secondes (5 par défaut)
	Check   string            `json:"check,omitempty"`   // chemin lu pour vérifier la connexion
	// Pas de vérification du certificat (appareils du réseau local en https auto-signé).
	Insecure bool `json:"insecure,omitempty"`
	// Authentification « basique » (VLC, Shelly…) : identifiant et mot de passe.
	BasicUser string `json:"basicUser,omitempty"`
	BasicPass string `json:"basicPass,omitempty"`
}

// HTTPRequest : ce qu'une action envoie.
type HTTPRequest struct {
	Method  string            `json:"method,omitempty"` // GET par défaut, POST si un corps
	Path    string            `json:"path"`             // « /api/services/{{domain}}/toggle »
	Body    string            `json:"body,omitempty"`   // texte ; dans du JSON, les valeurs sont échappées
	Headers map[string]string `json:"headers,omitempty"`
	Result  string            `json:"result,omitempty"` // chemin JSON du résultat (« data.0.name »)
}

// HTTPPoll : comment lire un état.
type HTTPPoll struct {
	Path  string `json:"path"`
	Value string `json:"value,omitempty"` // chemin JSON ; vide = tout le texte
	On    string `json:"on,omitempty"`    // état oui / non : valeur qui vaut « oui » (sinon true, on, 1, yes)
}

// HTTPList : une liste de choix (entités, scènes…). List mène à une liste
// ou à un objet ; Value et Label se lisent dans chaque élément (« @key » :
// la clé de l'objet). Un choix s'affiche « valeur — libellé ».
type HTTPList struct {
	Path   string `json:"path"`
	List   string `json:"list"` // « [].entity_id », « lights »
	Value  string `json:"value,omitempty"`
	Label  string `json:"label,omitempty"`
	Prefix string `json:"prefix,omitempty"` // ne garder que les valeurs qui commencent ainsi (« scene. »)
}

type httpPlugin struct {
	m *PluginManifest

	mu       sync.Mutex
	settings map[string]string
	host     *pluginHost
	cancel   context.CancelFunc
	kick     chan struct{}
}

func newHTTPPlugin(m *PluginManifest) *httpPlugin { return &httpPlugin{m: m} }

func (p *httpPlugin) Manifest() *PluginManifest { return p.m }

func (p *httpPlugin) Start(settings map[string]string, host *pluginHost) {
	ctx, cancel := context.WithCancel(context.Background())
	p.mu.Lock()
	p.settings, p.host, p.cancel, p.kick = settings, host, cancel, make(chan struct{}, 1)
	kick := p.kick
	p.mu.Unlock()
	safeGo("connexion "+p.m.ID, func() { p.loop(ctx, kick) })
}

func (p *httpPlugin) Stop() {
	p.mu.Lock()
	if p.cancel != nil {
		p.cancel()
		p.cancel = nil
	}
	p.mu.Unlock()
}

func (p *httpPlugin) every() time.Duration {
	if p.m.HTTP != nil && p.m.HTTP.Every >= 1 {
		return time.Duration(p.m.HTTP.Every) * time.Second
	}
	return 5 * time.Second
}

// loop relit les états, et indique si l'appli répond.
func (p *httpPlugin) loop(ctx context.Context, kick chan struct{}) {
	for {
		p.refresh(ctx)
		select {
		case <-ctx.Done():
			return
		case <-kick:
		case <-time.After(p.every()):
		}
	}
}

func (p *httpPlugin) refresh(ctx context.Context) {
	p.mu.Lock()
	host := p.host
	p.mu.Unlock()
	if host == nil {
		return
	}
	var firstErr error
	polled := false
	p.mu.Lock()
	settings := p.settings
	p.mu.Unlock()
	// Plusieurs états lus au même endroit : une seule requête par passage.
	type answer struct {
		body []byte
		err  error
	}
	seen := map[string]answer{}
	for _, st := range p.m.States {
		if st.Poll == nil || !filled(st.Poll.Path, settings) {
			continue // réglage facultatif vide (appareil suivi…) : rien à lire
		}
		polled = true
		a, done := seen[st.Poll.Path]
		if !done {
			a.body, a.err = p.request(ctx, "GET", st.Poll.Path, "", nil, nil)
			seen[st.Poll.Path] = a
		}
		body, err := a.body, a.err
		if err != nil {
			host.Lose(st.ID)
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		v := strings.TrimSpace(string(body))
		if st.Poll.Value != "" {
			var data any
			if json.Unmarshal(body, &data) != nil {
				host.Lose(st.ID)
				firstErr = errors.New(T("réponse inattendue (pas du JSON)"))
				continue
			}
			v = jsonString(jsonPath(data, st.Poll.Value))
		}
		if st.Kind == "bool" {
			host.SetBool(st.ID, truthy(v, st.Poll.On))
		} else {
			host.SetState(st.ID, v)
		}
	}
	if !polled && p.m.HTTP != nil && p.m.HTTP.Check != "" {
		_, firstErr = p.request(ctx, "GET", p.m.HTTP.Check, "", nil, nil)
	}
	if ctx.Err() != nil {
		return
	}
	if firstErr != nil {
		host.Status("waiting", firstErr.Error())
	} else {
		host.Status("ok", "")
	}
}

// filled : chaque {{réglage}} du chemin a une valeur.
func filled(path string, vals map[string]string) bool {
	for _, m := range tplVar.FindAllStringSubmatch(path, -1) {
		if strings.TrimSpace(vals[m[1]]) == "" {
			return false
		}
	}
	return true
}

func truthy(v, on string) bool {
	v = strings.ToLower(strings.TrimSpace(v))
	if on != "" {
		return v == strings.ToLower(on)
	}
	switch v {
	case "true", "on", "1", "yes", "oui", "open", "playing":
		return true
	}
	return false
}

var tplVar = regexp.MustCompile(`\{\{\s*([A-Za-z0-9_.-]+)\s*\}\}`)

// fill remplace {{clé}} par les réglages et paramètres, échappés selon l'endroit.
func fill(s string, vals map[string]string, esc func(string) string) string {
	return tplVar.ReplaceAllStringFunc(s, func(m string) string {
		k := tplVar.FindStringSubmatch(m)[1]
		v, ok := vals[k]
		if !ok {
			return ""
		}
		if esc != nil {
			return esc(v)
		}
		return v
	})
}

// fillJSON : dans un corps JSON, {{x}} entre guillemets reçoit le texte
// échappé ; hors guillemets, un nombre, true, false ou null tel quel, et tout
// autre texte entre guillemets.
func fillJSON(s string, vals map[string]string) string {
	var b strings.Builder
	last := 0
	for _, loc := range tplVar.FindAllStringSubmatchIndex(s, -1) {
		b.WriteString(s[last:loc[0]])
		v := vals[s[loc[2]:loc[3]]]
		quoted := loc[0] > 0 && s[loc[0]-1] == '"' && loc[1] < len(s) && s[loc[1]] == '"'
		switch {
		case quoted:
			b.WriteString(jsonEsc(v))
		case json.Valid([]byte(strings.TrimSpace(v))) && strings.TrimSpace(v) != "" && !strings.HasPrefix(strings.TrimSpace(v), "\""):
			b.WriteString(strings.TrimSpace(v))
		default:
			q, _ := json.Marshal(v)
			b.Write(q)
		}
		last = loc[1]
	}
	b.WriteString(s[last:])
	return b.String()
}

func urlEsc(v string) string { return strings.ReplaceAll(url.QueryEscape(v), "+", "%20") }

func jsonEsc(v string) string {
	b, _ := json.Marshal(v)
	return string(b[1 : len(b)-1])
}

// request envoie une requête à l'appli, à l'adresse des réglages seulement.
func (p *httpPlugin) request(ctx context.Context, method, path, body string, headers map[string]string, params map[string]string) ([]byte, error) {
	if p.m.HTTP == nil {
		return nil, errors.New(T("connexion sans adresse"))
	}
	p.mu.Lock()
	vals := map[string]string{}
	for k, v := range p.settings {
		vals[k] = v
	}
	p.mu.Unlock()
	// L'adresse vient des réglages seuls : un paramètre d'action du même nom ne
	// doit pas pouvoir envoyer le jeton ailleurs.
	base := strings.TrimRight(fill(p.m.HTTP.Base, vals, nil), "/")
	for k, v := range params {
		vals[k] = v
	}
	bu, err := url.Parse(base)
	if err != nil || (bu.Scheme != "http" && bu.Scheme != "https") || bu.Host == "" {
		return nil, fmt.Errorf(T("adresse à compléter dans les réglages (%s)"), base)
	}
	rel := fill(path, vals, urlEsc)
	if !strings.HasPrefix(rel, "/") {
		rel = "/" + rel
	}
	full := base + rel
	if u, err := url.Parse(full); err != nil || u.Host != bu.Host {
		return nil, errors.New(T("adresse refusée : la connexion ne peut contacter que l'appli de ses réglages"))
	}
	var rd io.Reader
	if body != "" {
		if t := strings.TrimSpace(body); strings.HasPrefix(t, "{") || strings.HasPrefix(t, "[") {
			rd = strings.NewReader(fillJSON(body, vals))
		} else {
			rd = strings.NewReader(fill(body, vals, nil))
		}
		if method == "" || method == "GET" {
			method = "POST"
		}
	}
	if method == "" {
		method = "GET"
	}
	timeout := 5 * time.Second
	if p.m.HTTP.Timeout > 0 {
		timeout = time.Duration(min(p.m.HTTP.Timeout, 60)) * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, strings.ToUpper(method), full, rd)
	if err != nil {
		return nil, err
	}
	for k, v := range p.m.HTTP.Headers {
		req.Header.Set(k, fill(v, vals, nil))
	}
	for k, v := range headers {
		req.Header.Set(k, fill(v, vals, nil))
	}
	if p.m.HTTP.BasicUser != "" || p.m.HTTP.BasicPass != "" {
		req.SetBasicAuth(fill(p.m.HTTP.BasicUser, vals, nil), fill(p.m.HTTP.BasicPass, vals, nil))
	}
	if body != "" && req.Header.Get("Content-Type") == "" {
		if t := strings.TrimSpace(body); strings.HasPrefix(t, "{") || strings.HasPrefix(t, "[") {
			req.Header.Set("Content-Type", "application/json")
		} else {
			req.Header.Set("Content-Type", "text/plain; charset=utf-8")
		}
	}
	client := pluginHTTPClient
	if p.m.HTTP.Insecure {
		client = pluginHTTPClientInsecure
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf(T("%s ne répond pas (%s)"), p.m.Name, shortNetErr(err))
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode >= 400 {
		msg := strings.TrimSpace(string(b))
		if len(msg) > 160 {
			msg = msg[:160] + "…"
		}
		if resp.StatusCode == 401 || resp.StatusCode == 403 {
			return nil, fmt.Errorf(T("%s refuse l'accès (%d) : vérifier le jeton ou le mot de passe"), p.m.Name, resp.StatusCode)
		}
		return nil, fmt.Errorf("%s : %d %s", p.m.Name, resp.StatusCode, msg)
	}
	return b, nil
}

func shortNetErr(err error) string {
	s := err.Error()
	switch {
	case strings.Contains(s, "connection refused"), strings.Contains(s, "actively refused"):
		return T("connexion refusée")
	case strings.Contains(s, "deadline"), strings.Contains(s, "timeout"):
		return T("délai dépassé")
	case strings.Contains(s, "no such host"):
		return T("adresse introuvable")
	}
	if i := strings.LastIndex(s, ": "); i >= 0 && len(s)-i < 80 {
		return s[i+2:]
	}
	return s
}

func (p *httpPlugin) Do(ctx context.Context, action string, params map[string]string) (string, error) {
	var a *PluginAction
	for i := range p.m.Actions {
		if p.m.Actions[i].ID == action {
			a = &p.m.Actions[i]
		}
	}
	if a == nil || a.Request == nil {
		return "", errors.New(T("action inconnue"))
	}
	// Un choix proposé (« 3 — Salon ») : seule la valeur part à l'appli.
	clean := map[string]string{}
	for k, v := range params {
		clean[k] = v
	}
	for _, f := range a.Fields {
		if f.Suggest != "" {
			if v, _, ok := strings.Cut(clean[f.Key], " — "); ok {
				clean[f.Key] = strings.TrimSpace(v)
			}
		}
	}
	// Paramètres écrits avec un réglage (« {{entity}} » dans setOn).
	p.mu.Lock()
	for k, v := range clean {
		if strings.Contains(v, "{{") {
			clean[k] = fill(v, p.settings, nil)
		}
	}
	p.mu.Unlock()
	params = clean
	b, err := p.request(ctx, a.Request.Method, a.Request.Path, a.Request.Body, a.Request.Headers, params)
	if err != nil {
		return "", err
	}
	p.mu.Lock()
	if p.kick != nil {
		select {
		case p.kick <- struct{}{}: // relire les états tout de suite
		default:
		}
	}
	p.mu.Unlock()
	if a.Request.Result != "" {
		var data any
		if json.Unmarshal(b, &data) == nil {
			return jsonString(jsonPath(data, a.Request.Result)), nil
		}
	}
	out := strings.TrimSpace(string(b))
	if len(out) > 4000 {
		out = out[:4000]
	}
	return out, nil
}

func (p *httpPlugin) Options(ctx context.Context, source string) ([]string, error) {
	l, ok := p.m.Options[source]
	if !ok {
		return nil, nil
	}
	b, err := p.request(ctx, "GET", l.Path, "", nil, nil)
	if err != nil {
		return nil, err
	}
	var data any
	if err := json.Unmarshal(b, &data); err != nil {
		return nil, err
	}
	var out []string
	add := func(key string, item any) {
		val := jsonString(item)
		if l.Value == "@key" {
			val = key
		} else if l.Value != "" {
			val = jsonString(jsonPath(item, l.Value))
		}
		if val == "" || len(out) >= 500 || (l.Prefix != "" && !strings.HasPrefix(val, l.Prefix)) {
			return
		}
		if l.Label != "" {
			if lab := jsonString(jsonPath(item, l.Label)); lab != "" && lab != val {
				val += " — " + lab
			}
		}
		out = append(out, val)
	}
	switch v := jsonPath(data, l.List).(type) {
	case []any:
		for _, x := range v {
			add("", x)
		}
	case map[string]any:
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			add(k, v[k])
		}
	default:
		add("", v)
	}
	return out, nil
}

// jsonPath : « a.b.0.c » ; « [] » parcourt une liste (« [].entity_id »).
func jsonPath(v any, path string) any {
	path = strings.TrimSpace(path)
	if path == "" || path == "." {
		return v
	}
	parts := strings.Split(path, ".")
	for i, part := range parts {
		if part == "" {
			continue
		}
		if part == "[]" {
			arr, ok := v.([]any)
			if !ok {
				return nil
			}
			rest := strings.Join(parts[i+1:], ".")
			out := make([]any, 0, len(arr))
			for _, x := range arr {
				if r := jsonPath(x, rest); r != nil {
					out = append(out, r)
				}
			}
			return out
		}
		switch c := v.(type) {
		case map[string]any:
			v = c[part]
		case []any:
			n, err := strconv.Atoi(part)
			if err != nil || n < 0 || n >= len(c) {
				return nil
			}
			v = c[n]
		default:
			return nil
		}
	}
	return v
}

func jsonString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case bool:
		if x {
			return "true"
		}
		return "false"
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	}
	b, _ := json.Marshal(v)
	return string(b)
}

var (
	pluginHTTPClient         = &http.Client{Timeout: 65 * time.Second, CheckRedirect: sameHostRedirect}
	pluginHTTPClientInsecure = &http.Client{Timeout: 65 * time.Second, CheckRedirect: sameHostRedirect, Transport: &http.Transport{
		Proxy:           http.ProxyFromEnvironment,
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, // appareils du réseau local, certificat auto-signé
	}}
)

// ---------------------------------------------------------------------------
// Fichiers .declicplugin : un manifeste JSON.

var (
	pluginIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,29}$`)
	actionIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,29}$`)
)

// parsePluginFile vérifie un manifeste de connexion « web ».
func parsePluginFile(b []byte) (*PluginManifest, error) {
	m, err := parseManifest(b)
	if err != nil {
		return nil, err
	}
	for _, p := range builtinPlugins {
		if p.Manifest().ID == m.ID {
			return nil, fmt.Errorf(T("« %s » est une connexion intégrée à Declic"), m.ID)
		}
	}
	m.Installed = true
	return m, nil
}

// checkPluginFile : avant d'installer, vérifie aussi les états des widgets.
func checkPluginFile(b []byte) (*PluginManifest, error) {
	m, err := parsePluginFile(b)
	if err == nil {
		err = checkWidgetStates(m)
	}
	if err != nil {
		return nil, err
	}
	return m, nil
}

func parseManifest(b []byte) (*PluginManifest, error) {
	var m PluginManifest
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf(T("fichier de connexion illisible : %v"), err)
	}
	if !pluginIDPattern.MatchString(m.ID) {
		return nil, errors.New(T("identifiant de connexion invalide (minuscules, chiffres, tirets)"))
	}
	if strings.TrimSpace(m.Name) == "" {
		return nil, errors.New(T("la connexion n'a pas de nom"))
	}
	if m.HTTP == nil || strings.TrimSpace(m.HTTP.Base) == "" {
		return nil, errors.New(T("la connexion n'indique pas l'adresse de l'appli (http.base)"))
	}
	if !strings.HasPrefix(m.HTTP.Base, "http://") && !strings.HasPrefix(m.HTTP.Base, "https://") && !strings.HasPrefix(m.HTTP.Base, "{{") {
		return nil, errors.New(T("http.base doit commencer par http://, https:// ou un réglage ({{url}})"))
	}
	if len(m.Actions) > 200 || len(m.States) > 100 || len(m.Widgets) > 30 || len(m.Settings) > 30 {
		return nil, errors.New(T("connexion trop grande"))
	}
	ids := map[string]bool{}
	for i, a := range m.Actions {
		if !actionIDPattern.MatchString(a.ID) {
			return nil, fmt.Errorf(T("action %d : identifiant invalide"), i+1)
		}
		if ids[a.ID] {
			return nil, fmt.Errorf(T("action « %s » en double"), a.ID)
		}
		ids[a.ID] = true
		if a.Request == nil || strings.TrimSpace(a.Request.Path) == "" {
			return nil, fmt.Errorf(T("action « %s » : requête manquante (request.path)"), a.ID)
		}
		if m.Actions[i].Fields == nil {
			m.Actions[i].Fields = []Field{}
		}
	}
	for _, st := range m.States {
		if st.Kind != "bool" && st.Kind != "text" {
			return nil, fmt.Errorf(T("état « %s » : type bool ou text"), st.ID)
		}
	}
	for _, l := range m.Launcher {
		if !actionIDPattern.MatchString(strings.ToLower(l.Keyword)) || l.Action == "" || l.Param == "" {
			return nil, fmt.Errorf(T("extension du mini-lanceur « %s » : keyword, action et param attendus"), l.ID)
		}
		if l.Mode != "" && l.Mode != "answer" && l.Mode != "list" {
			return nil, fmt.Errorf(T("extension du mini-lanceur « %s » : mode answer ou list"), l.ID)
		}
	}
	if err := checkWidgets(&m); err != nil {
		return nil, err
	}
	for _, f := range m.Settings {
		if f.Key == "" {
			return nil, errors.New(T("réglage sans clé"))
		}
	}
	if m.Settings == nil {
		m.Settings = []Field{}
	}
	if m.States == nil {
		m.States = []PluginState{}
	}
	if m.Events == nil {
		m.Events = []PluginEvent{}
	}
	m.Installed = false
	return &m, nil
}

// Connexions « web » intégrées à Declic (web/connectors), à activer dans la
// page Connexions.
var embeddedConnectors = func() []pluginImpl {
	_ = obsPluginImpl // OBS d'abord dans la page Connexions
	var out []pluginImpl
	entries, _ := webFS.ReadDir("web/connectors")
	for _, e := range entries {
		b, err := webFS.ReadFile("web/connectors/" + e.Name())
		if err != nil {
			continue
		}
		m, err := parseManifest(b)
		if err != nil {
			panic("connexion intégrée " + e.Name() + " : " + err.Error())
		}
		out = append(out, registerBuiltin(newHTTPPlugin(m)))
	}
	return out
}()

func pluginsDir() string { return filepath.Join(dataDir(), "plugins") }

// loadInstalledPlugins : les connexions ajoutées depuis des fichiers.
func loadInstalledPlugins() []pluginImpl {
	var out []pluginImpl
	entries, _ := os.ReadDir(pluginsDir())
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".declicplugin") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(pluginsDir(), e.Name()))
		if err != nil {
			continue
		}
		m, err := parsePluginFile(b)
		if err != nil {
			logf("connexion %s ignorée : %v", e.Name(), err)
			continue
		}
		out = append(out, newHTTPPlugin(m))
	}
	return out
}

// installPlugin enregistre un .declicplugin et l'ajoute aux connexions.
func installPlugin(b []byte) (*PluginManifest, error) {
	m, err := checkPluginFile(b)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(pluginsDir(), 0o755); err != nil {
		return nil, err
	}
	if err := writeFileAtomic(filepath.Join(pluginsDir(), m.ID+".declicplugin"), b); err != nil {
		return nil, err
	}
	plugins.Add(newHTTPPlugin(m))
	logf("connexion installée : %s %s", m.Name, m.Version)
	return m, nil
}

func uninstallPlugin(id string) error {
	if err := plugins.Remove(id); err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(pluginsDir(), id+".declicplugin"))
	return nil
}

// sameHostRedirect : une connexion ne suit pas une redirection vers une autre
// adresse que celle de ses réglages.
func sameHostRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New(T("trop de redirections"))
	}
	if req.URL.Host != via[0].URL.Host {
		return errors.New(T("adresse refusée : la connexion ne peut contacter que l'appli de ses réglages"))
	}
	return nil
}
