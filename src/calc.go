package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// ---------------------------------------------------------------------------
// Calcul : + - * / % ^, parenthèses, virgule ou point décimal.

type calcParser struct {
	s   []rune
	pos int
}

func evalExpr(expr string) (float64, error) {
	p := &calcParser{s: []rune(strings.ReplaceAll(strings.ReplaceAll(expr, "×", "*"), "÷", "/"))}
	v, err := p.sum()
	if err != nil {
		return 0, err
	}
	p.space()
	if p.pos < len(p.s) {
		return 0, fmt.Errorf("caractère inattendu « %c »", p.s[p.pos])
	}
	if math.IsInf(v, 0) || math.IsNaN(v) {
		return 0, errors.New("résultat impossible (division par zéro ?)")
	}
	return v, nil
}

func (p *calcParser) space() {
	for p.pos < len(p.s) && unicode.IsSpace(p.s[p.pos]) {
		p.pos++
	}
}

func (p *calcParser) peek() rune {
	p.space()
	if p.pos < len(p.s) {
		return p.s[p.pos]
	}
	return 0
}

func (p *calcParser) sum() (float64, error) {
	v, err := p.product()
	if err != nil {
		return 0, err
	}
	for {
		switch p.peek() {
		case '+':
			p.pos++
			w, err := p.product()
			if err != nil {
				return 0, err
			}
			v += w
		case '-':
			p.pos++
			w, err := p.product()
			if err != nil {
				return 0, err
			}
			v -= w
		default:
			return v, nil
		}
	}
}

func (p *calcParser) product() (float64, error) {
	v, err := p.power()
	if err != nil {
		return 0, err
	}
	for {
		switch p.peek() {
		case '*':
			p.pos++
			w, err := p.power()
			if err != nil {
				return 0, err
			}
			v *= w
		case '/':
			p.pos++
			w, err := p.power()
			if err != nil {
				return 0, err
			}
			if w == 0 {
				return 0, errors.New("division par zéro")
			}
			v /= w
		case '%':
			p.pos++
			w, err := p.power()
			if err != nil {
				return 0, err
			}
			if w == 0 {
				return 0, errors.New("division par zéro")
			}
			v = math.Mod(v, w)
		default:
			return v, nil
		}
	}
}

func (p *calcParser) power() (float64, error) {
	v, err := p.unary()
	if err != nil {
		return 0, err
	}
	if p.peek() == '^' {
		p.pos++
		w, err := p.power()
		if err != nil {
			return 0, err
		}
		return math.Pow(v, w), nil
	}
	return v, nil
}

func (p *calcParser) unary() (float64, error) {
	switch p.peek() {
	case '-':
		p.pos++
		v, err := p.unary()
		return -v, err
	case '+':
		p.pos++
		return p.unary()
	case '(':
		p.pos++
		v, err := p.sum()
		if err != nil {
			return 0, err
		}
		if p.peek() != ')' {
			return 0, errors.New("parenthèse fermante manquante")
		}
		p.pos++
		return v, nil
	}
	start := p.pos
	for p.pos < len(p.s) && (unicode.IsDigit(p.s[p.pos]) || p.s[p.pos] == '.' || p.s[p.pos] == ',' || p.s[p.pos] == ' ' || p.s[p.pos] == ' ') {
		p.pos++
	}
	if start == p.pos {
		if p.pos >= len(p.s) {
			return 0, errors.New("calcul incomplet")
		}
		return 0, fmt.Errorf("caractère inattendu « %c »", p.s[p.pos])
	}
	num := strings.NewReplacer(",", ".", " ", "", " ", "").Replace(string(p.s[start:p.pos]))
	v, err := strconv.ParseFloat(num, 64)
	if err != nil {
		return 0, fmt.Errorf("nombre invalide « %s »", string(p.s[start:p.pos]))
	}
	return v, nil
}

// formatNumber écrit un nombre avec virgule (ou point) et sans zéros inutiles.
func formatNumber(v float64, decimals int, comma bool) string {
	var s string
	if decimals >= 0 {
		s = strconv.FormatFloat(v, 'f', decimals, 64)
	} else {
		s = strconv.FormatFloat(math.Round(v*1e9)/1e9, 'f', -1, 64)
	}
	if comma {
		s = strings.Replace(s, ".", ",", 1)
	}
	return s
}

func randomInt(min, max int) int {
	if max < min {
		min, max = max, min
	}
	return min + rand.Intn(max-min+1)
}

// ---------------------------------------------------------------------------
// Dates

var frDays = []string{"dimanche", "lundi", "mardi", "mercredi", "jeudi", "vendredi", "samedi"}
var frMonths = []string{"", "janvier", "février", "mars", "avril", "mai", "juin", "juillet", "août", "septembre", "octobre", "novembre", "décembre"}

var dateLayouts = []string{
	"02/01/2006 15:04:05", "02/01/2006 15:04", "02/01/2006", "2/1/2006",
	"2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02T15:04:05Z07:00", "2006-01-02T15:04", "2006-01-02",
	"2006-01-02 15-04-05", "15:04:05", "15:04",
}

func parseDate(s string, now time.Time) (time.Time, error) {
	s = strings.TrimSpace(s)
	switch strings.ToLower(s) {
	case "", "maintenant", "now", "aujourd'hui":
		return now, nil
	case "demain":
		return now.AddDate(0, 0, 1), nil
	case "hier":
		return now.AddDate(0, 0, -1), nil
	}
	for _, l := range dateLayouts {
		if t, err := time.ParseInLocation(l, s, time.Local); err == nil {
			if !strings.Contains(l, "2006") { // heure seule : aujourd'hui
				t = time.Date(now.Year(), now.Month(), now.Day(), t.Hour(), t.Minute(), t.Second(), 0, time.Local)
			}
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("date non reconnue « %s » (ex. 25/12/2026 ou 2026-12-25 14:30)", s)
}

func addDuration(t time.Time, n float64, unit string) time.Time {
	switch unit {
	case "min":
		return t.Add(time.Duration(n * float64(time.Minute)))
	case "h":
		return t.Add(time.Duration(n * float64(time.Hour)))
	case "d":
		return t.AddDate(0, 0, int(n))
	case "w":
		return t.AddDate(0, 0, 7*int(n))
	case "m":
		return t.AddDate(0, int(n), 0)
	case "y":
		return t.AddDate(int(n), 0, 0)
	}
	return t
}

// formatDate accepte des motifs lisibles : jjjj (lundi), jj, mmmm (janvier),
// mm, aaaa, aa, hh, mn, ss.
func formatDate(t time.Time, pattern string) string {
	repl := []struct{ k, v string }{
		{"jjjj", frDays[t.Weekday()]},
		{"mmmm", frMonths[t.Month()]},
		{"aaaa", fmt.Sprintf("%04d", t.Year())},
		{"jj", fmt.Sprintf("%02d", t.Day())},
		{"mm", fmt.Sprintf("%02d", int(t.Month()))},
		{"aa", fmt.Sprintf("%02d", t.Year()%100)},
		{"hh", fmt.Sprintf("%02d", t.Hour())},
		{"mn", fmt.Sprintf("%02d", t.Minute())},
		{"ss", fmt.Sprintf("%02d", t.Second())},
	}
	var b strings.Builder
	for i := 0; i < len(pattern); {
		matched := false
		for _, r := range repl {
			if strings.HasPrefix(pattern[i:], r.k) {
				b.WriteString(r.v)
				i += len(r.k)
				matched = true
				break
			}
		}
		if !matched {
			b.WriteByte(pattern[i])
			i++
		}
	}
	return b.String()
}

var datePresets = map[string]string{
	"short":    "jj/mm/aaaa",
	"iso":      "aaaa-mm-jj",
	"datetime": "jj/mm/aaaa hh:mn",
	"time":     "hh:mn",
	"long":     "jjjj jj mmmm aaaa",
	"file":     "aaaa-mm-jj hh-mn-ss",
}

// ---------------------------------------------------------------------------
// Listes et données

func splitText(s, sep, custom string) []string {
	var parts []string
	switch sep {
	case "comma":
		parts = strings.Split(s, ",")
	case "semicolon":
		parts = strings.Split(s, ";")
	case "space":
		parts = strings.Fields(s)
	case "custom":
		if custom == "" {
			return []string{s}
		}
		parts = strings.Split(s, custom)
	default:
		parts = strings.Split(strings.ReplaceAll(s, "\r", ""), "\n")
	}
	out := []string{}
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func listOp(items []string, op string) []string {
	out := append([]string(nil), items...)
	switch op {
	case "sort_az":
		sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(foldName(out[i])) < strings.ToLower(foldName(out[j])) })
	case "sort_za":
		sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(foldName(out[i])) > strings.ToLower(foldName(out[j])) })
	case "sort_num":
		sort.SliceStable(out, func(i, j int) bool {
			a, _ := parseNumber(out[i])
			b, _ := parseNumber(out[j])
			return a < b
		})
	case "reverse":
		for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
	case "unique":
		seen := map[string]bool{}
		u := out[:0]
		for _, s := range out {
			if !seen[s] {
				seen[s] = true
				u = append(u, s)
			}
		}
		out = u
	case "shuffle":
		rand.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	}
	return out
}

// jsonGet lit une valeur par chemin : « current.temperature », « items.0.name ».
func jsonGet(text, path string) (string, error) {
	var v any
	if err := json.Unmarshal([]byte(strings.TrimSpace(text)), &v); err != nil {
		return "", errors.New("le texte n'est pas du JSON valide")
	}
	path = strings.TrimSpace(path)
	if path != "" {
		for _, key := range strings.Split(path, ".") {
			switch cur := v.(type) {
			case map[string]any:
				val, ok := cur[key]
				if !ok {
					return "", fmt.Errorf("clé « %s » introuvable", key)
				}
				v = val
			case []any:
				i, err := strconv.Atoi(key)
				if err != nil || i < 0 || i >= len(cur) {
					return "", fmt.Errorf("élément « %s » introuvable (la liste en compte %d, à partir de 0)", key, len(cur))
				}
				v = cur[i]
			default:
				return "", fmt.Errorf("impossible d'aller plus loin que « %s »", key)
			}
		}
	}
	if arr, ok := v.([]any); ok {
		scalar := true
		for _, x := range arr {
			switch x.(type) {
			case map[string]any, []any:
				scalar = false
			}
		}
		if scalar {
			lines := make([]string, len(arr))
			for i, x := range arr {
				lines[i] = jsonScalar(x)
			}
			return strings.Join(lines, "\n"), nil
		}
	}
	if m, ok := v.(map[string]any); ok {
		b, _ := json.MarshalIndent(m, "", "  ")
		return string(b), nil
	}
	return jsonScalar(v), nil
}

func countText(s, what string) int {
	switch what {
	case "words":
		return len(strings.Fields(s))
	case "chars":
		return len([]rune(s))
	default:
		return len(toList(s))
	}
}
