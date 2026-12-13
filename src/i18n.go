package main

import (
	"encoding/json"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
)

// ---------------------------------------------------------------------------
// Langues. Le français est la langue source : chaque texte de l'interface
// est écrit en français dans le code, et web/i18n/<langue>.json donne sa
// traduction. Les pages sont traduites à l'affichage (web/i18n.js), les
// notifications, menus et noms de dossiers ici avec T().
//
// Dans un dictionnaire, « {} » remplace une partie variable (nom de
// fichier, nombre…) : « {} fichiers envoyés » → « {} files sent ».

var supportedLangs = []string{"fr", "en"}

type dict struct {
	exact    map[string]string
	pattern  map[string]string // clés avec {} (pour T() appliqué à un format Go)
	patterns []dictPattern
}

type dictPattern struct {
	re  *regexp.Regexp
	out string
}

var (
	langMu   sync.RWMutex
	appLang  = "fr"
	dicts    = map[string]*dict{}
	dictOnce sync.Once
)

var goVerb = regexp.MustCompile(`%[-+# 0]*[0-9]*(\.[0-9]+)?[sdvqfx]`)

func loadDicts() {
	dictOnce.Do(func() {
		for _, l := range supportedLangs {
			if l == "fr" {
				continue
			}
			b, err := webFS.ReadFile("web/i18n/" + l + ".json")
			if err != nil {
				continue
			}
			var m map[string]string
			if json.Unmarshal(b, &m) != nil {
				continue
			}
			d := &dict{exact: map[string]string{}, pattern: map[string]string{}}
			keys := make([]string, 0, len(m))
			for k, v := range m {
				if strings.Contains(k, "{}") {
					keys = append(keys, k)
					d.pattern[k] = v
				} else {
					d.exact[k] = v
				}
			}
			// Les motifs les plus longs d'abord (les plus précis).
			sort.Slice(keys, func(i, j int) bool { return len(keys[i]) > len(keys[j]) })
			for _, k := range keys {
				parts := strings.Split(k, "{}")
				for i := range parts {
					parts[i] = regexp.QuoteMeta(parts[i])
				}
				re, err := regexp.Compile("^" + strings.Join(parts, "([\\s\\S]*?)") + "$")
				if err == nil {
					d.patterns = append(d.patterns, dictPattern{re, m[k]})
				}
			}
			dicts[l] = d
		}
	})
}

// dictJSON : le dictionnaire brut d'une langue, pour les pages web.
func dictJSON(lang string) string {
	if lang == "fr" {
		return ""
	}
	b, err := webFS.ReadFile("web/i18n/" + lang + ".json")
	if err != nil {
		return ""
	}
	return string(b)
}

func currentLang() string {
	langMu.RLock()
	defer langMu.RUnlock()
	return appLang
}

// setLang choisit la langue : réglage de l'utilisateur, sinon celle de Windows.
func setLang(pref string) {
	l := normLang(pref)
	if l == "" {
		l = normLang(plat.SystemLanguage())
	}
	if l == "" {
		l = "en"
	}
	langMu.Lock()
	appLang = l
	langMu.Unlock()
}

// normLang ramène « fr-FR », « en_US.UTF-8 »… à une langue prise en charge
// ("" si aucune).
func normLang(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if len(s) < 2 {
		return ""
	}
	s = s[:2]
	for _, l := range supportedLangs {
		if l == s {
			return l
		}
	}
	return ""
}

// acceptLang : la première langue prise en charge d'un en-tête Accept-Language.
func acceptLang(h string) string {
	for _, part := range strings.Split(h, ",") {
		if l := normLang(strings.SplitN(part, ";", 2)[0]); l != "" {
			return l
		}
	}
	if strings.TrimSpace(h) == "" {
		return currentLang()
	}
	return "en"
}

// T traduit un texte français dans la langue de l'appli.
func T(s string) string { return TL(currentLang(), s) }

// TL traduit dans une langue donnée. Un format Go (« %d fichiers ») est
// cherché sous sa forme « {} fichiers » et garde ses %d dans la traduction.
func TL(lang, s string) string {
	if lang == "fr" || s == "" {
		return s
	}
	loadDicts()
	d := dicts[lang]
	if d == nil {
		return s
	}
	lead := s[:len(s)-len(strings.TrimLeft(s, " \n"))]
	trail := s[len(strings.TrimRight(s, " \n")):]
	core := strings.TrimSpace(s)
	if v, ok := d.exact[core]; ok {
		return lead + v + trail
	}
	if verbs := goVerb.FindAllString(core, -1); len(verbs) > 0 {
		if v, ok := d.pattern[goVerb.ReplaceAllString(core, "{}")]; ok {
			for _, vb := range verbs {
				v = strings.Replace(v, "{}", vb, 1)
			}
			return lead + v + trail
		}
	}
	for _, p := range d.patterns {
		if m := p.re.FindStringSubmatch(core); m != nil {
			out := p.out
			for _, g := range m[1:] {
				out = strings.Replace(out, "{}", TL(lang, g), 1)
			}
			return lead + out + trail
		}
	}
	return s
}

func langFromEnv() string {
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(k); v != "" {
			return v
		}
	}
	return ""
}

// peekLang lit la langue choisie dans config.json, avant l'ouverture des réglages.
func peekLang(dir string) string {
	b, err := os.ReadFile(dir + string(os.PathSeparator) + "config.json")
	if err != nil {
		return ""
	}
	var c struct {
		Lang string `json:"lang"`
	}
	_ = json.Unmarshal(b, &c)
	return c.Lang
}

// Noms des variables intégrées dans la langue de l'interface (le moteur
// comprend les deux).
var varNamesEN = strings.NewReplacer("{{résultat}}", "{{result}}", "{{entrée}}", "{{input}}",
	"{{presse-papier}}", "{{clipboard}}", "{{heure}}", "{{time}}", "{{élément}}", "{{item}}", "{{indice}}", "{{index}}")

func localVars(s string) string {
	if currentLang() == "fr" || !strings.Contains(s, "{{") {
		return s
	}
	return varNamesEN.Replace(s)
}

// localCatalog : le catalogue d'actions avec les valeurs par défaut des
// champs écrites avec les noms de variables de la langue.
func localCatalog() []ActionDef {
	all := fullCatalog()
	if currentLang() == "fr" {
		return all
	}
	out := make([]ActionDef, len(all))
	for i, d := range all {
		fs := make([]Field, len(d.Fields))
		for j, f := range d.Fields {
			if f.Kind == "text" || f.Kind == "textarea" {
				f.Default = T(f.Default)
			}
			f.Default = localVars(f.Default)
			f.Placeholder = localVars(f.Placeholder)
			fs[j] = f
		}
		d.Fields = fs
		out[i] = d
	}
	return out
}
