package main

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Réponses directes du mini-lanceur : durées, pourcentages, dates, devises,
// minuteurs, texte donné à un raccourci, mots-clés web personnels, emojis.

func calcResult(title, sub, copy string) *LItem {
	return &LItem{ID: "calc", Kind: "calc", Title: title, Sub: sub + " · " + T("Entrée copie le résultat"), Glyph: "code",
		target: copy, score: 100, Actions: []LAction{{ID: "copy", Label: T("Copier le résultat"), Glyph: "copy", Keys: "Entrée"}}}
}

// answerItem : la première réponse directe qui convient, ou nil.
func answerItem(q string) *LItem {
	q = strings.TrimSpace(q)
	if q == "" || len(q) > 200 {
		return nil
	}
	for _, f := range []func(string) *LItem{percentItem, durationItem, dateItem, currencyItem} {
		if it := f(q); it != nil {
			return it
		}
	}
	return nil
}

// --------------------------------------------------------------- pourcentages

var percentRe = regexp.MustCompile(`(?i)^([\d.,]+)\s*%\s*(?:de|d'|of)\s*([\d.,\s]+)$`)

func percentItem(q string) *LItem {
	m := percentRe.FindStringSubmatch(q)
	if m == nil {
		return nil
	}
	p, ok1 := parseNumber(m[1])
	v, ok2 := parseNumber(m[2])
	if !ok1 || !ok2 {
		return nil
	}
	res := formatCalc(p * v / 100)
	return calcResult(res, q+" = "+res, res)
}

// --------------------------------------------------------------- durées

// « 1h30 », « 1 h 30 min », « 45 min », « 2j », « 90 s ».
var durationTok = regexp.MustCompile(`(?i)(\d+(?:[.,]\d+)?)\s*(jours?|days?|heures?|hours?|minutes?|mins?|mn|secondes?|seconds?|secs?|h|j|d|m|s)(?:\s*(\d{1,2})(?:\s*(minutes?|mins?|mn|m))?)?`)
var durationLeft = regexp.MustCompile(`^[\d\s.,+\-*/×÷()]+$`)

func durationUnit(u string) float64 {
	switch u = strings.ToLower(u); {
	case strings.HasPrefix(u, "j"), strings.HasPrefix(u, "d"):
		return 86400
	case strings.HasPrefix(u, "h"):
		return 3600
	case strings.HasPrefix(u, "m"):
		return 60
	}
	return 1
}

// durationExpr remplace chaque durée par ses secondes ; n = nombre de durées.
func durationExpr(q string) (expr string, n int) {
	var b strings.Builder
	last := 0
	for _, m := range durationTok.FindAllStringSubmatchIndex(q, -1) {
		v, ok := parseNumber(q[m[2]:m[3]])
		unit := q[m[4]:m[5]]
		if !ok {
			return "", 0
		}
		sec := v * durationUnit(unit)
		end := m[5]
		// « 1h30 » : les minutes suivent l'heure ; ailleurs, le nombre d'après est à part.
		if m[6] >= 0 && durationUnit(unit) == 3600 {
			mn, _ := strconv.ParseFloat(q[m[6]:m[7]], 64)
			sec += mn * 60
			end = m[1]
		}
		// Un mot commencé par une unité (« 3 heroes ») n'est pas une durée.
		if end < len(q) && isWordChar(rune(q[end])) && (q[end] < '0' || q[end] > '9') {
			return "", 0
		}
		// Deux durées côte à côte (« 2 h 15 min », « 1 j 4 h ») s'ajoutent.
		between := strings.TrimSpace(q[last:m[0]])
		if n > 0 && between == "" {
			b.WriteString("+")
		}
		b.WriteString(q[last:m[0]])
		b.WriteString(strconv.FormatFloat(sec, 'f', -1, 64))
		last = end
		n++
	}
	b.WriteString(q[last:])
	return strings.ReplaceAll(b.String(), ",", "."), n
}

func durationItem(q string) *LItem {
	if !strings.ContainsAny(q, "+-*/×÷") {
		return nil
	}
	expr, n := durationExpr(q)
	if n == 0 || !durationLeft.MatchString(expr) || strings.Contains(q, "km/h") || strings.Contains(q, "m/s") {
		return nil
	}
	v, err := evalExpr(expr)
	if err != nil || math.IsInf(v, 0) || math.IsNaN(v) || math.Abs(v) > 1e10 {
		return nil
	}
	// Durée divisée par une durée : un rapport, pas une durée.
	if n == 2 && strings.ContainsAny(q, "/÷") && !strings.ContainsAny(q, "+-*×") {
		res := formatCalc(v)
		return calcResult(res, q+" = "+res, res)
	}
	res := formatDuration(v)
	return calcResult(res, q+" = "+res, res)
}

func formatDuration(sec float64) string {
	sign := ""
	if sec < 0 {
		sign, sec = "-", -sec
	}
	s := int64(math.Round(sec))
	d, h, m := s/86400, s/3600%24, s/60%60
	var p []string
	if d > 0 {
		p = append(p, fmt.Sprintf("%d %s", d, map[bool]string{true: "j", false: "d"}[currentLang() == "fr"]))
	}
	if h > 0 {
		p = append(p, fmt.Sprintf("%d h", h))
	}
	if m > 0 {
		p = append(p, fmt.Sprintf("%d min", m))
	}
	if s%60 > 0 || len(p) == 0 {
		p = append(p, fmt.Sprintf("%d s", s%60))
	}
	return sign + strings.Join(p, " ")
}

// --------------------------------------------------------------- dates

var dateRe = regexp.MustCompile(`^(dans|in|il y a)\s+(\d{1,5})\s*(jours?|days?|semaines?|weeks?|mois|months?|ans?|annees?|years?)$`)

func dateItem(q string) *LItem {
	m := dateRe.FindStringSubmatch(fold(q))
	if m == nil {
		return nil
	}
	n, _ := strconv.Atoi(m[2])
	if m[1] == "il y a" {
		n = -n
	}
	now := time.Now()
	var d time.Time
	switch u := m[3]; {
	case strings.HasPrefix(u, "j"), strings.HasPrefix(u, "d"):
		d = now.AddDate(0, 0, n)
	case strings.HasPrefix(u, "s"), strings.HasPrefix(u, "w"):
		d = now.AddDate(0, 0, 7*n)
	case strings.HasPrefix(u, "m"):
		d = now.AddDate(0, n, 0)
	default:
		d = now.AddDate(n, 0, 0)
	}
	res := T(weekdayNames[d.Weekday()]) + " " + d.Format("02/01/2006")
	return calcResult(res, q, d.Format("02/01/2006"))
}

var weekdayNames = [7]string{"dimanche", "lundi", "mardi", "mercredi", "jeudi", "vendredi", "samedi"}

// --------------------------------------------------------------- devises

// Taux de la Banque centrale européenne, servis par Frankfurter (sans compte
// ni clé). Seule la table des taux est demandée, jamais le montant tapé ; elle
// sert douze heures, et l'ancienne reste utilisable sans Internet.
var ratesURL = "https://api.frankfurter.dev/v1/latest?base=EUR"

type rateTable struct {
	mu      sync.Mutex
	rates   map[string]float64 // pour 1 €
	date    string
	at      time.Time
	loading chan struct{} // fermé à la fin du chargement en cours
}

var rates = &rateTable{}

const ratesFresh = 12 * time.Hour

// get renvoie les taux ; attend au plus wait si rien n'est encore connu.
func (r *rateTable) get(wait time.Duration) (map[string]float64, string) {
	r.mu.Lock()
	if r.rates != nil && time.Since(r.at) < ratesFresh {
		defer r.mu.Unlock()
		return r.rates, r.date
	}
	if r.loading == nil {
		ch := make(chan struct{})
		r.loading = ch
		go func() {
			defer close(ch)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			var v struct {
				Date  string             `json:"date"`
				Rates map[string]float64 `json:"rates"`
			}
			err := getJSON(ctx, ratesURL, &v)
			r.mu.Lock()
			defer r.mu.Unlock()
			r.loading = nil
			if err != nil || len(v.Rates) == 0 {
				logf("taux de change indisponibles : %v", err)
				if r.rates != nil { // ancienne table : nouvel essai dans une heure
					r.at = time.Now().Add(time.Hour - ratesFresh)
				}
				return
			}
			v.Rates["EUR"] = 1
			r.rates, r.date, r.at = v.Rates, v.Date, time.Now()
		}()
	}
	ch, old, date := r.loading, r.rates, r.date
	r.mu.Unlock()
	if old != nil {
		return old, date
	}
	select {
	case <-ch:
	case <-time.After(wait):
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.rates, r.date
}

var currencyNames = map[string]string{
	"€": "EUR", "euro": "EUR", "euros": "EUR", "eur": "EUR",
	"$": "USD", "dollar": "USD", "dollars": "USD", "usd": "USD",
	"£": "GBP", "livre": "GBP", "livres": "GBP", "pound": "GBP", "pounds": "GBP", "gbp": "GBP",
	"¥": "JPY", "yen": "JPY", "yens": "JPY", "jpy": "JPY",
	"chf": "CHF", "cad": "CAD", "aud": "AUD", "nzd": "NZD", "cny": "CNY", "yuan": "CNY", "yuans": "CNY",
	"sek": "SEK", "nok": "NOK", "dkk": "DKK", "pln": "PLN", "zloty": "PLN", "zlotys": "PLN", "czk": "CZK", "huf": "HUF", "ron": "RON",
	"brl": "BRL", "real": "BRL", "inr": "INR", "roupies": "INR", "krw": "KRW", "won": "KRW", "mxn": "MXN", "zar": "ZAR", "try": "TRY",
	"sgd": "SGD", "hkd": "HKD", "thb": "THB", "baht": "THB", "bahts": "THB", "idr": "IDR", "ils": "ILS", "myr": "MYR", "php": "PHP", "isk": "ISK",
}

var currencyRe = regexp.MustCompile(`(?i)^(?:([€$£¥])\s*)?(\d[\d\s\x{00a0}.,]*)\s*([€$£¥]|[a-z]+)?(?:\s*(?:en|in|to|vers|->|→)\s*([€$£¥]|[a-z]+))?$`)

func currencyItem(q string) *LItem {
	m := currencyRe.FindStringSubmatch(q)
	if m == nil || (m[1] != "") == (m[3] != "") {
		return nil
	}
	from := currencyNames[strings.ToLower(m[1]+m[3])]
	v, ok := parseNumber(m[2])
	if from == "" || !ok {
		return nil
	}
	to := "EUR"
	if m[4] != "" {
		if to = currencyNames[strings.ToLower(m[4])]; to == "" {
			return nil
		}
	} else if from == "EUR" {
		to = "USD"
	}
	table, date := rates.get(1500 * time.Millisecond)
	rf, rt := table[from], table[to]
	if rf == 0 || rt == 0 {
		return nil
	}
	n := formatNumber(v*rt/rf, 2, true)
	sub := fmt.Sprintf(T("%s %s, taux de la BCE du %s"), strings.TrimSpace(m[2]), from, shortDate(date))
	return calcResult(n+" "+to, sub, n)
}

func shortDate(iso string) string {
	if d, err := time.Parse("2006-01-02", iso); err == nil {
		return d.Format("02/01")
	}
	return iso
}

// --------------------------------------------------------------- minuteurs

var timerRe = regexp.MustCompile(`(?i)^(?:minuteur|timer|rappel|reminder)\s+(?:dans\s+|in\s+|de\s+)?(\S.*)$`)
var timerAt = regexp.MustCompile(`(?i)^(?:à|a|at)?\s*(\d{1,2})(?:h|:)(\d{2})(?:\s+(.*))?$`)
var timerIn = regexp.MustCompile(`(?i)^(\d+(?:[.,]\d+)?)\s*(heures?|hours?|h|minutes?|mins?|mn|m|secondes?|seconds?|secs?|s)?(?:\s+(.*))?$`)

type timerAsk struct {
	at      string  // heure « 18:30 »
	seconds float64 // ou durée
	label   string
}

// parseTimer : « minuteur 12 pâtes », « minuteur 1h30 », « rappel 18:30 appeler ».
func parseTimer(q string) (timerAsk, bool) {
	m := timerRe.FindStringSubmatch(strings.TrimSpace(q))
	if m == nil {
		return timerAsk{}, false
	}
	low := strings.ToLower(strings.TrimSpace(q))
	reminder := strings.HasPrefix(low, "r")
	if a := timerAt.FindStringSubmatch(m[1]); a != nil {
		h, _ := strconv.Atoi(a[1])
		mn, _ := strconv.Atoi(a[2])
		label := strings.TrimSpace(a[3])
		// « minuteur 1h30 » est une durée, « rappel 18h30 » une heure.
		if !reminder && !strings.Contains(a[0], ":") {
			return timerAsk{seconds: float64(h*3600 + mn*60), label: label}, h*3600+mn*60 > 0
		}
		if h > 23 || mn > 59 {
			return timerAsk{}, false
		}
		return timerAsk{at: fmt.Sprintf("%02d:%02d", h, mn), label: label}, true
	}
	a := timerIn.FindStringSubmatch(m[1])
	if a == nil {
		return timerAsk{}, false
	}
	v, ok := parseNumber(a[1])
	mult := 60.0
	if a[2] != "" {
		mult = durationUnit(a[2])
	}
	if sec := v * mult; ok && sec >= 1 && sec <= 30*86400 {
		return timerAsk{seconds: sec, label: strings.TrimSpace(a[3])}, true
	}
	return timerAsk{}, false
}

func timerItem(q string) *LItem {
	t, ok := parseTimer(q)
	if !ok || reminders == nil {
		return nil
	}
	title := strings.Replace(T("Minuteur de {}"), "{}", formatDuration(t.seconds), 1)
	if t.at != "" {
		title = strings.Replace(T("Rappel à {}"), "{}", t.at, 1)
	}
	if t.label != "" {
		title += " : " + t.label
	}
	return &LItem{ID: "timer:" + q, Kind: "timer", Title: title, Sub: T("Une notification préviendra."), Glyph: "recent", target: q, score: 95,
		Actions: []LAction{{ID: "open", Label: T("Démarrer"), Glyph: "play", Keys: "Entrée"}}}
}

func (l *Launcher) startTimer(q string) (string, error) {
	t, ok := parseTimer(q)
	if !ok {
		return "", fmt.Errorf("%s", T("durée illisible"))
	}
	title, when := t.label, "in"
	if t.at != "" {
		when = "at"
		title = firstNonEmpty(title, T("Rappel"))
	}
	msg := ""
	if t.at == "" {
		msg = strings.Replace(T("{} écoulées."), "{}", formatDuration(t.seconds), 1)
	}
	end, err := l.app.engine.addTimer(when, t.seconds, "s", t.at, title, msg, "")
	if err != nil {
		return "", err
	}
	res := strings.Replace(T("Notification prévue à {}."), "{}", end, 1)
	plat.Notify(firstNonEmpty(t.label, T("Minuteur")), res)
	return res, nil
}

// --------------------------------------------------------------- texte donné à un raccourci

// acceptsText : le raccourci pose une question ou lit {{entrée}}.
func acceptsText(sc *Shortcut) bool {
	for _, a := range sc.Actions {
		if a.Disabled {
			continue
		}
		if a.Type == "ask" {
			return true
		}
		for _, v := range a.Params {
			for _, m := range varPattern.FindAllStringSubmatch(v, -1) {
				if builtinAliases[foldName(m[1])] == "entree" {
					return true
				}
			}
		}
	}
	return false
}

// searchShortcutText : « note acheter du pain » lance « Note rapide » avec ce texte.
func (l *Launcher) searchShortcutText(lq launcherQuery) []*LItem {
	raw := strings.Fields(lq.q)
	if len(raw) < 2 {
		return nil
	}
	var out []*LItem
	for _, sc := range l.app.store.List() {
		name := strings.Fields(fold(sc.Name))
		n := 0
		for n < len(name) && n < len(raw)-1 && fold(raw[n]) == name[n] {
			n++
		}
		if n == 0 || (n < len(name) && len([]rune(name[0])) < 3) || !acceptsText(sc) {
			continue
		}
		text := strings.Join(raw[n:], " ")
		out = append(out, &LItem{ID: "sctext:" + sc.ID, Kind: "shortcut", Title: sc.Name + " : " + text, Sub: T("Lancer avec ce texte"),
			Glyph: sc.Glyph, Color: sc.Color, target: sc.ID, extra: text, score: 55 + float64(10*n),
			Actions: []LAction{{ID: "open", Label: T("Lancer"), Glyph: "play", Keys: "Entrée"}, {ID: "edit", Label: T("Modifier dans Declic"), Glyph: "edit"}}})
	}
	return out
}

// --------------------------------------------------------------- mots-clés web personnels

// WebKeyword : « bon perceuse » ouvre la recherche d'un site. {q} = le texte tapé.
type WebKeyword struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	URL  string `json:"url"`
}

func cleanWebKeywords(in []WebKeyword) []WebKeyword {
	out := []WebKeyword{}
	seen := map[string]bool{}
	for _, k := range in {
		k.Key = strings.ToLower(strings.TrimSpace(k.Key))
		k.Name, k.URL = strings.TrimSpace(k.Name), strings.TrimSpace(k.URL)
		if k.URL != "" && !strings.Contains(k.URL, "://") {
			k.URL = "https://" + k.URL
		}
		u, err := url.Parse(strings.ReplaceAll(k.URL, "{q}", "x"))
		if k.Key == "" || len(k.Key) > 20 || strings.ContainsAny(k.Key, " \t\r\n") || seen[k.Key] ||
			err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || len(k.URL) > 2000 {
			continue
		}
		if k.Name == "" {
			k.Name = strings.TrimPrefix(u.Host, "www.")
		}
		k.Name = preview(k.Name, 60)
		seen[k.Key] = true
		if out = append(out, k); len(out) >= 100 {
			break
		}
	}
	return out
}

// target : l'adresse pour ce texte ; sans {q}, le texte est ajouté à la fin.
func (k WebKeyword) target(text string) string {
	if !strings.Contains(k.URL, "{q}") {
		return k.URL + url.QueryEscape(text)
	}
	return strings.ReplaceAll(k.URL, "{q}", url.QueryEscape(text))
}

func webKeywordItem(q string, keys []WebKeyword) *LItem {
	i := strings.IndexByte(q, ' ')
	if i <= 0 {
		return nil
	}
	rest := strings.TrimSpace(q[i+1:])
	for _, k := range keys {
		if rest != "" && strings.EqualFold(q[:i], k.Key) {
			return &LItem{ID: "web:kw:" + k.Key, Kind: "web", Title: strings.NewReplacer("{1}", rest, "{2}", k.Name).Replace(T("Rechercher « {1} » sur {2}")),
				Sub: T("Web"), Glyph: "globe", target: k.target(rest), score: 98,
				Actions: []LAction{{ID: "open", Label: T("Ouvrir dans le navigateur"), Glyph: "globe", Keys: "Entrée"}, {ID: "copy", Label: T("Copier l'adresse"), Glyph: "copy"}}}
		}
	}
	return nil
}
