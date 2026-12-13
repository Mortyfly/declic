package main

import (
	"os"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

var (
	reSpaces    = regexp.MustCompile(`[ \t\x{00A0}]+`)
	reParaBreak = regexp.MustCompile(`\n[ \t]*\n+`)
	reHyphenEOL = regexp.MustCompile(`(\p{L})-\n(\p{Ll})`)
	reEmail     = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
	reURL       = regexp.MustCompile(`(?i)\b(?:https?://|www\.)[^\s<>"']+`)
	reNumber    = regexp.MustCompile(`-?\d+(?:[.,]\d+)?`)
	rePhone     = regexp.MustCompile(`(?:\+\d{1,3}[ .\-]?)?(?:\(?\d{1,4}\)?[ .\-]?){2,5}\d{2,4}`)
)

func cleanText(s, mode string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	switch mode {
	case "oneline":
		s = reHyphenEOL.ReplaceAllString(s, "$1$2")
		s = strings.ReplaceAll(s, "\n", " ")
	case "spaces":
		// rien de plus que la normalisation des espaces ci-dessous
	default: // "lines" : recoller les lignes, garder les paragraphes
		s = reHyphenEOL.ReplaceAllString(s, "$1$2")
		const marker = "\x00PARA\x00"
		s = reParaBreak.ReplaceAllString(s, marker)
		s = strings.ReplaceAll(s, "\n", " ")
		s = strings.ReplaceAll(s, marker, "\n\n")
	}
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(reSpaces.ReplaceAllString(l, " "))
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func changeCase(s, mode string) string {
	switch mode {
	case "lower":
		return strings.ToLower(s)
	case "title":
		prev := ' '
		var b strings.Builder
		for _, r := range strings.ToLower(s) {
			if !unicode.IsLetter(prev) && !unicode.IsDigit(prev) && prev != '\'' && prev != '’' {
				r = unicode.ToUpper(r)
			}
			b.WriteRune(r)
			prev = r
		}
		return b.String()
	case "sentence":
		var b strings.Builder
		up := true
		for _, r := range strings.ToLower(s) {
			if up && unicode.IsLetter(r) {
				r = unicode.ToUpper(r)
				up = false
			}
			if r == '.' || r == '!' || r == '?' || r == '\n' {
				up = true
			}
			b.WriteRune(r)
		}
		return b.String()
	default:
		return strings.ToUpper(s)
	}
}

func replaceText(s, find, with string, isRegex, ignoreCase bool) (string, error) {
	if find == "" {
		return s, nil
	}
	pat := find
	if !isRegex {
		pat = regexp.QuoteMeta(find)
		with = strings.ReplaceAll(with, "$", "$$")
	}
	if ignoreCase {
		pat = "(?i)" + pat
	}
	re, err := regexp.Compile(pat)
	if err != nil {
		return s, err
	}
	return re.ReplaceAllString(s, with), nil
}

func extractText(s, what string) string {
	var re *regexp.Regexp
	switch what {
	case "urls":
		re = reURL
	case "numbers":
		re = reNumber
	case "phones":
		re = rePhone
	default:
		re = reEmail
	}
	seen := map[string]bool{}
	var out []string
	for _, m := range re.FindAllString(s, -1) {
		m = strings.TrimRight(strings.TrimSpace(m), ".,;:)")
		if what == "phones" {
			digits := 0
			for _, r := range m {
				if unicode.IsDigit(r) {
					digits++
				}
			}
			if digits < 8 {
				continue
			}
		}
		if m != "" && !seen[m] {
			seen[m] = true
			out = append(out, m)
		}
	}
	return strings.Join(out, "\n")
}

var condOptions = opts(
	"notempty", "n'est pas vide", "empty", "est vide",
	"contains", "contient", "notcontains", "ne contient pas",
	"equals", "est égal à", "notequals", "est différent de",
	"startswith", "commence par", "endswith", "finit par",
	"gt", "est supérieur à (nombre)", "lt", "est inférieur à (nombre)",
	"matches", "correspond à l'expression régulière", "exists", "est un fichier ou dossier existant",
	"istrue", "est vrai (oui)", "isfalse", "est faux (non ou vide)")

func parseNumber(s string) (float64, bool) {
	s = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(s, "\u00a0", ""), " ", ""))
	s = strings.ReplaceAll(s, ",", ".")
	f, err := strconv.ParseFloat(s, 64)
	return f, err == nil
}

func evalCondition(v, op, cmp string) bool {
	lv, lc := strings.ToLower(strings.TrimSpace(v)), strings.ToLower(strings.TrimSpace(cmp))
	switch op {
	case "empty":
		return lv == ""
	case "contains":
		return strings.Contains(lv, lc)
	case "notcontains":
		return !strings.Contains(lv, lc)
	case "equals":
		if a, ok := parseNumber(v); ok {
			if b, ok := parseNumber(cmp); ok {
				return a == b
			}
		}
		return lv == lc
	case "notequals":
		return !evalCondition(v, "equals", cmp)
	case "startswith":
		return strings.HasPrefix(lv, lc)
	case "endswith":
		return strings.HasSuffix(lv, lc)
	case "gt", "lt":
		a, ok1 := parseNumber(v)
		b, ok2 := parseNumber(cmp)
		if !ok1 || !ok2 {
			return false
		}
		if op == "gt" {
			return a > b
		}
		return a < b
	case "matches":
		re, err := regexp.Compile("(?i)" + strings.TrimSpace(cmp))
		return err == nil && re.MatchString(v)
	case "istrue":
		return isYes(lv)
	case "isfalse":
		return !isYes(lv)
	case "exists":
		p := cleanPath(v)
		if p == "" {
			return false
		}
		_, err := os.Stat(p)
		return err == nil
	default:
		return lv != ""
	}
}

// expandWinEnv remplace les %VARIABLES% Windows (ex. %USERPROFILE%).
func expandWinEnv(s string) string {
	for {
		i := strings.Index(s, "%")
		if i < 0 {
			return s
		}
		j := strings.Index(s[i+1:], "%")
		if j < 0 {
			return s
		}
		name := s[i+1 : i+1+j]
		v, ok := os.LookupEnv(name)
		if !ok {
			return s
		}
		s = s[:i] + v + s[i+2+j:]
	}
}

// isYes : « oui », « yes », « true », « 1 », « on »… (états des connexions).
func isYes(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "oui", "yes", "true", "vrai", "1", "on":
		return true
	}
	return false
}
