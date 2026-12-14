package main

import (
	"math/bits"
	"strings"
)

// ---------------------------------------------------------------------------
// Correspondance approchée du mini-lanceur : quand un mot cherché n'est pas
// dans le nom tel quel, on accepte encore
//   - les lettres dans l'ordre, par petits morceaux (« vscd » → « VS Code ») ;
//   - une faute de frappe : deux lettres inversées (« itoc » → « itco »), une
//     lettre en trop, en moins ou fausse (deux à partir de 8 lettres) ; une
//     première lettre fausse seulement si le reste du mot est exact
//     (« umpot » → « impot »).
// Ces résultats passent toujours après ceux qui contiennent le mot exact.
// Rien n'est gardé en mémoire : tout est calculé à la volée, sans allocation.
// Les textes reçus sont déjà repliés (fold : minuscules, sans accents).

const (
	fuzzyMaxWord = 24  // mots plus longs : pas de tolérance
	fuzzyMaxText = 160 // textes plus longs (presse-papier…) : pas de tolérance
	scoreSubseq  = 13
	scoreTypo    = 9
)

// typoBudget : nombre de fautes tolérées pour un mot de n octets.
func typoBudget(n int) int {
	switch {
	case n < 4:
		return 0
	case n < 8:
		return 1
	}
	return 2
}

// charMask : un bit par lettre ou chiffre présent (les autres caractères
// partagent un seul bit).
func charMask(s string) uint64 {
	var m uint64
	for i := 0; i < len(s); i++ {
		m |= charBits[s[i]]
	}
	return m
}

var charBits = func() (t [256]uint64) {
	for c := 0; c < 256; c++ {
		t[c] = charBit(byte(c))
	}
	return
}()

func charBit(c byte) uint64 {
	switch {
	case c >= 'a' && c <= 'z':
		return 1 << (c - 'a')
	case c >= '0' && c <= '9':
		return 1 << (26 + c - '0')
	case c >= 0x80:
		return 1 << 36
	}
	return 0
}

func isWordByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c >= 0x80
}

// wordStart : le caractère i commence un mot du nom.
func wordStart(t string, i int) bool {
	return isWordByte(t[i]) && (i == 0 || !isWordByte(t[i-1]))
}

// fuzzyMayMatch : tri rapide avant le calcul (des centaines de milliers de
// noms à chaque frappe) : la première lettre du mot doit être dans le nom.
func fuzzyMayMatch(t, w string) bool {
	if len(w) < 3 || len(w) > fuzzyMaxWord || len(t) > fuzzyMaxText {
		return false
	}
	// La première lettre est là, ou tout le reste du mot (première lettre
	// fausse : « umpot » pour « impot »).
	return strings.IndexByte(t, w[0]) >= 0 || len(w) >= 4 && strings.Contains(t, w[1:])
}

// firstLetterTypo : seule la première lettre est fausse, au début d'un mot
// (« umpot » → « impot sur les revenus »). Le reste du mot doit être exact :
// autrement, une faute sur la première lettre donnerait trop de bruit.
func firstLetterTypo(t, w string) bool {
	if len(w) < 4 {
		return false
	}
	rest := w[1:]
	for off := 0; ; {
		i := strings.Index(t[off:], rest)
		if i < 0 {
			return false
		}
		p := off + i
		if p >= 1 && wordStart(t, p-1) {
			return true
		}
		off = p + 1
	}
}

// fuzzyWord : score de la correspondance approchée d'un mot w dans t (0 = rien).
// tm est charMask(t) (0 : calculé ici).
func fuzzyWord(t string, tm uint64, w string) float64 {
	if !fuzzyMayMatch(t, w) {
		return 0
	}
	if tm == 0 {
		tm = charMask(t)
	}
	wm := charMask(w)
	missing := bits.OnesCount64(wm &^ tm)
	if missing == 0 && subseqWord(t, w) {
		return scoreSubseq
	}
	k := typoBudget(len(w))
	if k == 0 || missing > k {
		return 0
	}
	if firstLetterTypo(t, w) {
		return scoreTypo
	}
	if strings.IndexByte(t, w[0]) < 0 {
		return 0
	}
	// Sinon la première lettre est juste (ou inversée avec la deuxième) :
	// une faute de plus loin sur un mot à la première lettre fausse ferait
	// trop de bruit.
	// (Départ une case avant la première occurrence : « tioc » pour « itoc ».)
	for i := max(strings.IndexByte(t, w[0])-1, 0); i < len(t); i++ {
		if !wordStart(t, i) {
			continue
		}
		if t[i] != w[0] && !(t[i] == w[1] && i+1 < len(t) && t[i+1] == w[0]) {
			continue
		}
		if prefixDistance(w, t[i:], k) <= k {
			return scoreTypo
		}
	}
	return 0
}

// subseqWord : les lettres de w se suivent dans t, en au plus 4 morceaux ;
// le premier commence un mot, les suivants restent dans le même mot (une
// lettre sautée au plus) ou commencent un des mots suivants.
// « vscd » → « vs code » ; pas « itoc » → « invitation-dec… ».
func subseqWord(t, w string) bool {
	for s := 0; s < len(t); s++ {
		if !wordStart(t, s) || t[s] != w[0] {
			continue
		}
		i, j, runs := s+1, 1, 1
		for j < len(w) && i < len(t) {
			if t[i] == w[j] {
				i, j = i+1, j+1
				continue
			}
			// Morceau suivant : plus loin dans le même mot, ou au début
			// d'un des mots qui suivent.
			// Dans le même mot, une seule lettre sautée (« vs cod » → « vscd ») :
			// sinon « cdier » trouverait « checktypednilinterface ».
			n, sameWord := i, true
			for n < len(t) {
				if !isWordByte(t[n]) {
					sameWord = false
				} else if t[n] == w[j] && ((sameWord && n-i <= 1) || wordStart(t, n)) {
					break
				}
				n++
			}
			if n == len(t) {
				break
			}
			runs++
			if runs > 4 {
				break
			}
			i = n
		}
		if j == len(w) && runs > 1 {
			return true // un seul morceau = sous-chaîne exacte, déjà comptée
		}
	}
	return false
}

// prefixDistance : la plus petite distance d'édition (avec inversion de deux
// lettres voisines) entre w et un début de t. Au-delà de k, renvoie k+1.
func prefixDistance(w, t string, k int) int {
	n := len(w)
	m := len(t)
	if m > n+k {
		m = n + k
	}
	// Trois lignes de la table, sur la pile (w ≤ fuzzyMaxWord, k ≤ 2).
	var r0, r1, r2 [fuzzyMaxWord + 4]int
	prev2, prev, cur := r0[:m+1], r1[:m+1], r2[:m+1]
	for j := 0; j <= m; j++ {
		prev[j] = j
	}
	for i := 1; i <= n; i++ {
		cur[0] = i
		rowMin := cur[0]
		for j := 1; j <= m; j++ {
			cost := 1
			if w[i-1] == t[j-1] {
				cost = 0
			}
			v := prev[j-1] + cost
			if d := prev[j] + 1; d < v {
				v = d
			}
			if d := cur[j-1] + 1; d < v {
				v = d
			}
			if i > 1 && j > 1 && w[i-1] == t[j-2] && w[i-2] == t[j-1] {
				if d := prev2[j-2] + 1; d < v {
					v = d
				}
			}
			cur[j] = v
			if v < rowMin {
				rowMin = v
			}
		}
		if rowMin > k {
			return k + 1
		}
		prev2, prev, cur = prev, cur, prev2
	}
	best := k + 1
	for j := 0; j <= m; j++ { // n'importe quelle fin : « début de t »
		if prev[j] < best {
			best = prev[j]
		}
	}
	return best
}
