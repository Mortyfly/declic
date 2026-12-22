package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"sync"
	"time"
)

var webClient = &http.Client{Timeout: 30 * time.Second}

func systemInfo(what string) (string, error) {
	switch what {
	case "ip_local":
		l := lanAddresses()
		if len(l) == 0 {
			return "", errors.New("aucun réseau")
		}
		return l[0], nil
	case "ip_public":
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		req, _ := http.NewRequestWithContext(ctx, "GET", "https://api.ipify.org", nil)
		resp, err := webClient.Do(req)
		if err != nil {
			return "", fmt.Errorf("Internet injoignable : %v", err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 100))
		return strings.TrimSpace(string(b)), nil
	case "pc_name":
		h, err := os.Hostname()
		return h, err
	case "user":
		for _, k := range []string{"USERNAME", "USER"} {
			if v := os.Getenv(k); v != "" {
				return v, nil
			}
		}
		return "", errors.New("utilisateur inconnu")
	}
	return plat.SysInfo(what)
}

// ---------------------------------------------------------------------------
// Wake-on-LAN

func wakeOnLAN(mac, broadcast string) error {
	clean := strings.NewReplacer(":", "", "-", "", ".", "", " ", "").Replace(strings.TrimSpace(mac))
	hw, err := hex.DecodeString(clean)
	if err != nil || len(hw) != 6 {
		return fmt.Errorf("adresse MAC invalide « %s » (ex. AA:BB:CC:DD:EE:FF)", mac)
	}
	pkt := bytes.Repeat([]byte{0xFF}, 6)
	for i := 0; i < 16; i++ {
		pkt = append(pkt, hw...)
	}
	if broadcast = strings.TrimSpace(broadcast); broadcast == "" {
		broadcast = "255.255.255.255"
	}
	conn, err := net.Dial("udp", net.JoinHostPort(broadcast, "9"))
	if err != nil {
		return err
	}
	defer conn.Close()
	for i := 0; i < 3; i++ {
		if _, err := conn.Write(pkt); err != nil {
			return err
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Météo (Open-Meteo)

var weatherCodes = map[int]string{
	0: "ciel dégagé", 1: "plutôt dégagé", 2: "partiellement nuageux", 3: "couvert",
	45: "brouillard", 48: "brouillard givrant",
	51: "bruine légère", 53: "bruine", 55: "bruine forte", 56: "bruine verglaçante", 57: "bruine verglaçante",
	61: "pluie faible", 63: "pluie", 65: "forte pluie", 66: "pluie verglaçante", 67: "pluie verglaçante",
	71: "neige faible", 73: "neige", 75: "forte neige", 77: "grésil",
	80: "averses", 81: "averses", 82: "fortes averses", 85: "averses de neige", 86: "averses de neige",
	95: "orage", 96: "orage avec grêle", 99: "orage avec grêle",
}

var weatherBase = "https://api.open-meteo.com"
var geocodeBase = "https://geocoding-api.open-meteo.com"

func getJSON(ctx context.Context, u string, v any) error {
	req, _ := http.NewRequestWithContext(ctx, "GET", u, nil)
	resp, err := webClient.Do(req)
	if err != nil {
		return fmt.Errorf("service injoignable : %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("le service a répondu %d", resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(v)
}

// WeatherInfo : la météo du moment et du jour (Open-Meteo).
type WeatherInfo struct {
	City string  `json:"city"`
	Temp float64 `json:"temp"`
	Code int     `json:"code"`
	Cond string  `json:"cond"`
	Min  float64 `json:"min"`
	Max  float64 `json:"max"`
	Rain float64 `json:"rain"`
	Wind float64 `json:"wind"`
}

// geocode : nom exact et coordonnées d'une ville.
func geocode(ctx context.Context, city string) (name string, lat, lon float64, err error) {
	city = strings.TrimSpace(city)
	if city == "" {
		return "", 0, 0, errors.New(T("ville à indiquer"))
	}
	var geo struct {
		Results []struct {
			Name      string  `json:"name"`
			Latitude  float64 `json:"latitude"`
			Longitude float64 `json:"longitude"`
		} `json:"results"`
	}
	if err := getJSON(ctx, geocodeBase+"/v1/search?count=1&language="+currentLang()+"&name="+url.QueryEscape(city), &geo); err != nil {
		return "", 0, 0, err
	}
	if len(geo.Results) == 0 {
		return "", 0, 0, fmt.Errorf(T("ville introuvable : %s"), city)
	}
	g := geo.Results[0]
	return g.Name, g.Latitude, g.Longitude, nil
}

func weatherData(ctx context.Context, city string) (WeatherInfo, error) {
	name, lat, lon, err := geocode(ctx, city)
	if err != nil {
		return WeatherInfo{}, err
	}
	var w struct {
		Current struct {
			Temp float64 `json:"temperature_2m"`
			Code int     `json:"weather_code"`
			Wind float64 `json:"wind_speed_10m"`
		} `json:"current"`
		Daily struct {
			Max  []float64 `json:"temperature_2m_max"`
			Min  []float64 `json:"temperature_2m_min"`
			Rain []float64 `json:"precipitation_probability_max"`
		} `json:"daily"`
	}
	u := fmt.Sprintf("%s/v1/forecast?latitude=%.4f&longitude=%.4f&current=temperature_2m,weather_code,wind_speed_10m&daily=temperature_2m_max,temperature_2m_min,precipitation_probability_max&timezone=auto&forecast_days=1",
		weatherBase, lat, lon)
	if err := getJSON(ctx, u, &w); err != nil {
		return WeatherInfo{}, err
	}
	out := WeatherInfo{City: name, Temp: w.Current.Temp, Code: w.Current.Code, Cond: T(weatherCodes[w.Current.Code]), Wind: w.Current.Wind}
	if len(w.Daily.Min) > 0 {
		out.Min, out.Max = w.Daily.Min[0], w.Daily.Max[0]
	}
	if len(w.Daily.Rain) > 0 {
		out.Rain = w.Daily.Rain[0]
	}
	return out, nil
}

func weather(ctx context.Context, city, what string) (string, error) {
	wi, err := weatherData(ctx, city)
	if err != nil {
		return "", err
	}
	deg := func(f float64) string { return formatNumber(f, 0, true) + " °C" }
	cond, mn, mx, rain := wi.Cond, wi.Min, wi.Max, wi.Rain
	g := struct{ Name string }{wi.City}
	w := struct{ Current struct{ Temp float64 } }{}
	w.Current.Temp = wi.Temp
	switch what {
	case "temp":
		return formatNumber(w.Current.Temp, 0, true), nil
	case "min":
		return formatNumber(mn, 0, true), nil
	case "max":
		return formatNumber(mx, 0, true), nil
	case "rain":
		return formatNumber(rain, 0, true), nil
	case "condition":
		return cond, nil
	}
	return fmt.Sprintf(T("%s : %s, %s. Aujourd'hui de %s à %s, risque de pluie %s %%."),
		g.Name, deg(w.Current.Temp), cond, deg(mn), deg(mx), formatNumber(rain, 0, true)), nil
}

// ---------------------------------------------------------------------------
// Téléchargement, Discord

func download(ctx context.Context, rawURL, folder string) (string, error) {
	rawURL = strings.TrimSpace(rawURL)
	if !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "https://") {
		return "", errors.New("l'adresse doit commencer par http:// ou https://")
	}
	if folder == "" {
		folder = plat.KnownFolder("downloads")
	}
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, "GET", rawURL, nil)
	if err != nil {
		return "", err
	}
	resp, err := (&http.Client{Timeout: 2 * time.Hour}).Do(req)
	if err != nil {
		return "", fmt.Errorf("téléchargement impossible : %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("le site a répondu %d", resp.StatusCode)
	}
	name := ""
	if _, p, err := mime.ParseMediaType(resp.Header.Get("Content-Disposition")); err == nil {
		name = p["filename"]
	}
	if name == "" {
		name, _ = url.PathUnescape(path.Base(resp.Request.URL.Path))
	}
	if name == "" || name == "/" || name == "." {
		name = "telechargement"
	}
	if !strings.Contains(name, ".") {
		if ct, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type")); ct != "" {
			name += extFor(ct)
		}
	}
	dst := uniquePath(folder, sanitizeFilename(name))
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return "", err
	}
	_, err = io.Copy(f, io.LimitReader(resp.Body, 8<<30))
	cerr := f.Close()
	if err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(dst)
		return "", err
	}
	markFromInternet(dst)
	return dst, nil
}

func discordPost(ctx context.Context, webhook, message string) error {
	if !strings.HasPrefix(webhook, "https://discord.com/api/webhooks/") && !strings.HasPrefix(webhook, "https://discordapp.com/api/webhooks/") {
		return errors.New("adresse de webhook Discord invalide")
	}
	if len([]rune(message)) > 2000 {
		message = string([]rune(message)[:1997]) + "…"
	}
	body, _ := json.Marshal(map[string]string{"content": message})
	req, _ := http.NewRequestWithContext(ctx, "POST", webhook, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := webClient.Do(req)
	if err != nil {
		return fmt.Errorf("Discord injoignable : %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 500))
		return fmt.Errorf("Discord a refusé (%d) : %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	return nil
}

// ---------------------------------------------------------------------------
// Question sur le téléphone (notification, réponse via le pont)

type answerBox struct {
	mu      sync.Mutex
	pending map[string]chan string
}

var answers = &answerBox{pending: map[string]chan string{}}

func (b *answerBox) open() (string, chan string) {
	id := randomHex(16) // l'identifiant suffit à répondre : il doit être imprévisible
	ch := make(chan string, 1)
	b.mu.Lock()
	b.pending[id] = ch
	b.mu.Unlock()
	return id, ch
}

func (b *answerBox) close(id string) {
	b.mu.Lock()
	delete(b.pending, id)
	b.mu.Unlock()
}

// Answer transmet la réponse du téléphone ; false si la question a expiré.
func (b *answerBox) Answer(id, v string) bool {
	b.mu.Lock()
	ch, ok := b.pending[id]
	b.mu.Unlock()
	if !ok {
		return false
	}
	select {
	case ch <- v:
	default:
	}
	return true
}

func (e *Engine) askPhone(rc *runCtx, question string, choices []string, minutes float64, onTimeout string) (string, error) {
	cfg := e.store.Config()
	base := ""
	if e.bridgeBase != nil {
		base = e.bridgeBase()
	}
	if base == "" {
		return "", errors.New("le pont téléphone doit être activé (onglet Téléphone)")
	}
	if len(choices) == 0 {
		choices = []string{"Oui", "Non"}
	}
	if len(choices) > 3 {
		choices = choices[:3] // limite de ntfy
	}
	if minutes <= 0 {
		minutes = 2
	}
	if minutes > 60 {
		minutes = 60
	}
	id, ch := answers.open()
	defer answers.close(id)
	var actions []map[string]any
	for _, c := range choices {
		actions = append(actions, map[string]any{
			"action": "http", "label": c, "method": "POST", "clear": true,
			"url": fmt.Sprintf("%s/answer/%s?v=%s", base, id, url.QueryEscape(c)), // sans le jeton : ce lien passe par ntfy
		})
	}
	if pushes.Any() {
		// Notification web : la toucher ouvre une page du PC (Wi-Fi) avec les réponses.
		q := url.Values{"q": {question}, "c": choices}
		if err := pushes.Send(PushMsg{Title: T("Question du PC"), Body: question, URL: fmt.Sprintf("%s/answer/%s?%s", base, id, q.Encode()), Choices: choices, Urgent: true}); err != nil {
			return "", err
		}
	} else if strings.TrimSpace(cfg.NtfyTopic) == "" {
		return "", errors.New(T("notifications du téléphone non activées : Réglages de la télécommande › Notifications"))
	} else if err := ntfyPublishRaw(cfg, map[string]any{"title": "Question du PC", "message": question, "priority": 4, "actions": actions}); err != nil {
		return "", err
	}
	select {
	case v := <-ch:
		return v, nil
	case <-time.After(time.Duration(minutes * float64(time.Minute))):
		if onTimeout == "continue" {
			return "", nil
		}
		rc.addLog("Pas de réponse du téléphone")
		return "", errStopped
	case <-rc.ctx.Done():
		return "", rc.ctx.Err()
	}
}
