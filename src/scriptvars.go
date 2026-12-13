package main

import (
	"fmt"
	"regexp"
	"runtime"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Variables dans « Exécuter une commande » : leur valeur reste toujours du
// texte, jamais du code. Sans cela, un presse-papier, un titre de fenêtre (choisi
// par n'importe quelle page web) ou un texte reçu du téléphone contenant
// « "; Remove-Item … » ferait exécuter sa propre commande.
//
// PowerShell : chaque valeur est échappée selon l'endroit où elle est insérée
// (entre '…', entre "…", ou hors guillemets, où elle devient un texte '…').
// Invite de commandes : aucun échappement n'y est fiable, les valeurs passent
// donc par des variables d'environnement lues après l'analyse de la ligne
// (!DECLIC_V1!, expansion retardée).

const cmdDelayed = "cmd-v" // invite de commandes avec expansion retardée (/v:on)

// cmdVarRef : lecture d'une variable d'environnement, après l'analyse de la
// ligne (Windows : !X! avec /v:on ; ailleurs, pour les tests : sh et ${X}).
var cmdVarRef = func() string {
	if runtime.GOOS == "windows" {
		return "!DECLIC_V%d!"
	}
	return "${DECLIC_V%d}"
}()

type psKind int

const (
	psCode psKind = iota
	psSingle
	psDouble
	psHereSingle
	psHereDouble
	psComment
	psBlockComment
)

type psFrame struct {
	kind  psKind
	sub   bool // « $( … ) » à l'intérieur d'un texte entre guillemets
	depth int  // parenthèses ouvertes dans ce bloc
}

var psNumber = regexp.MustCompile(`^-?\d+(\.\d+)?$`)

func isSingleQuote(r rune) bool { return r == '\'' || (r >= 0x2018 && r <= 0x201B) }
func isDoubleQuote(r rune) bool { return r == '"' || (r >= 0x201C && r <= 0x201E) }

// scriptWithVars remplace les {{variables}} d'un script. Renvoie le script, le
// langage à utiliser et les variables d'environnement à ajouter.
func scriptWithVars(shell, script string, value func(placeholder string) string) (string, string, []string) {
	spans := varPattern.FindAllStringIndex(script, -1)
	if len(spans) == 0 {
		return script, shell, nil
	}
	if shell == "cmd" {
		var env []string
		n := 0
		out := varPattern.ReplaceAllStringFunc(script, func(m string) string {
			n++
			env = append(env, fmt.Sprintf("DECLIC_V%d=%s", n, value(m)))
			return fmt.Sprintf(cmdVarRef, n)
		})
		return out, cmdDelayed, env
	}
	return psWithVars(script, spans, value), shell, nil
}

func psWithVars(s string, spans [][]int, value func(string) string) string {
	var b strings.Builder
	stack := []psFrame{{kind: psCode}}
	top := func() *psFrame { return &stack[len(stack)-1] }
	pop := func() {
		if len(stack) > 1 {
			stack = stack[:len(stack)-1]
		}
	}
	next := func(i int) rune {
		if i >= len(s) {
			return 0
		}
		r, _ := utf8.DecodeRuneInString(s[i:])
		return r
	}
	var prev rune = '\n'
	si := 0
	for i := 0; i < len(s); {
		if si < len(spans) && i == spans[si][0] {
			b.WriteString(psEscape(top().kind, value(s[spans[si][0]:spans[si][1]])))
			i = spans[si][1]
			si++
			prev = 'x'
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		f := top()
		j := i + size
		copyN := func(n int) { b.WriteString(s[i : i+n]) }
		switch f.kind {
		case psCode:
			switch {
			case r == '`' && j < len(s):
				_, s2 := utf8.DecodeRuneInString(s[j:])
				copyN(size + s2)
				i, prev = j+s2, 'x'
				continue
			case r == '#' && (unicode.IsSpace(prev) || strings.ContainsRune(";({|", prev)):
				stack = append(stack, psFrame{kind: psComment})
			case r == '<' && next(j) == '#':
				stack = append(stack, psFrame{kind: psBlockComment})
				copyN(2)
				i, prev = i+2, '#'
				continue
			case r == '@' && (next(j) == '\'' || next(j) == '"') && restOfLineBlank(s, j+1):
				k := psHereSingle
				if next(j) == '"' {
					k = psHereDouble
				}
				stack = append(stack, psFrame{kind: k})
				copyN(2)
				i, prev = i+2, 'x'
				continue
			case isSingleQuote(r):
				stack = append(stack, psFrame{kind: psSingle})
			case isDoubleQuote(r):
				stack = append(stack, psFrame{kind: psDouble})
			case r == '(':
				f.depth++
			case r == ')':
				if f.sub && f.depth == 0 {
					pop()
				} else if f.depth > 0 {
					f.depth--
				}
			}
		case psSingle:
			if isSingleQuote(r) {
				if isSingleQuote(next(j)) {
					_, s2 := utf8.DecodeRuneInString(s[j:])
					copyN(size + s2)
					i = j + s2
					continue
				}
				pop()
			}
		case psDouble, psHereDouble:
			switch {
			case r == '`' && j < len(s):
				_, s2 := utf8.DecodeRuneInString(s[j:])
				copyN(size + s2)
				i = j + s2
				continue
			case r == '$' && next(j) == '(':
				stack = append(stack, psFrame{kind: psCode, sub: true})
				copyN(2)
				i, prev = i+2, '('
				continue
			case f.kind == psDouble && isDoubleQuote(r):
				if isDoubleQuote(next(j)) {
					_, s2 := utf8.DecodeRuneInString(s[j:])
					copyN(size + s2)
					i = j + s2
					continue
				}
				pop()
			case f.kind == psHereDouble && r == '\n' && strings.HasPrefix(s[j:], "\"@"):
				copyN(size + 2)
				i = j + 2
				pop()
				continue
			}
		case psHereSingle:
			if r == '\n' && strings.HasPrefix(s[j:], "'@") {
				copyN(size + 2)
				i = j + 2
				pop()
				continue
			}
		case psComment:
			if r == '\n' {
				pop()
			}
		case psBlockComment:
			if r == '#' && next(j) == '>' {
				copyN(2)
				i = i + 2
				pop()
				continue
			}
		}
		copyN(size)
		i, prev = j, r
	}
	return b.String()
}

func restOfLineBlank(s string, i int) bool {
	for ; i < len(s); i++ {
		switch s[i] {
		case '\n':
			return true
		case ' ', '\t', '\r':
		default:
			return false
		}
	}
	return true
}

func doubleSingleQuotes(v string) string {
	var b strings.Builder
	for _, r := range v {
		b.WriteRune(r)
		if isSingleQuote(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// psEscape : la valeur d'une variable, inerte à l'endroit où elle est insérée.
func psEscape(k psKind, v string) string {
	switch k {
	case psSingle:
		return doubleSingleQuotes(v)
	case psDouble:
		var b strings.Builder
		for _, r := range v {
			if r == '`' || r == '$' || isDoubleQuote(r) {
				b.WriteRune('`')
			}
			b.WriteRune(r)
		}
		return b.String()
	case psHereSingle:
		return strings.ReplaceAll(v, "\n'@", "\n' @")
	case psHereDouble:
		var b strings.Builder
		for _, r := range v {
			if r == '`' || r == '$' {
				b.WriteRune('`')
			}
			b.WriteRune(r)
		}
		return strings.ReplaceAll(b.String(), "\n\"@", "\n\" @")
	default: // hors guillemets : un texte entre apostrophes, sauf un nombre
		if psNumber.MatchString(v) {
			return v
		}
		return "'" + doubleSingleQuotes(v) + "'"
	}
}
