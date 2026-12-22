package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Blocs façon Raccourcis iOS : la liste d'étapes reste plate, des marqueurs
// délimitent les blocs (Si / Sinon / Fin si, Répéter / Fin, Menu / Choix / Fin).

var blockEnds = map[string]string{
	"if":           "endif",
	"repeat":       "endrepeat",
	"repeat_each":  "endrepeat",
	"repeat_while": "endrepeat",
	"menu":         "endmenu",
	"state_switch": "endstate",
	"try":          "endtry",
}

func isBlockStart(t string) bool { _, ok := blockEnds[t]; return ok }
func isBlockMarker(t string) bool {
	switch t {
	case "else", "endif", "endrepeat", "menu_case", "endmenu", "state_case", "endstate", "catch", "endtry":
		return true
	}
	return false
}

type node struct {
	idx      int // position dans la liste (pour le journal)
	action   Action
	children []*node  // corps (Si, Répéter)
	elseBody []*node  // Sinon
	cases    []*mcase // Menu
}

type mcase struct {
	label string
	body  []*node
}

// parseFlow transforme la liste plate en arbre et vérifie la structure.
func parseFlow(actions []Action) ([]*node, error) {
	nodes, i, stop, err := parseUntil(actions, 0, nil)
	if err != nil {
		return nil, err
	}
	if stop != "" {
		return nil, fmt.Errorf("étape %d : « %s » sans début de bloc", i+1, markerName(stop))
	}
	return nodes, nil
}

func markerName(t string) string {
	if d, ok := defFor(t); ok {
		return d.Name
	}
	return t
}

// parseUntil lit des étapes jusqu'à l'un des marqueurs « stops ».
// Renvoie le marqueur rencontré et sa position.
func parseUntil(actions []Action, i int, stops []string) ([]*node, int, string, error) {
	var out []*node
	for i < len(actions) {
		a := actions[i]
		if isBlockMarker(a.Type) {
			for _, s := range stops {
				if a.Type == s {
					return out, i, a.Type, nil
				}
			}
			return out, i, a.Type, nil // marqueur inattendu : remonté à l'appelant
		}
		n := &node{idx: i, action: a}
		if !isBlockStart(a.Type) {
			out = append(out, n)
			i++
			continue
		}
		end := blockEnds[a.Type]
		switch a.Type {
		case "if":
			body, j, stop, err := parseUntil(actions, i+1, []string{"else", end})
			if err != nil {
				return nil, j, "", err
			}
			n.children = body
			if stop == "else" {
				eb, k, stop2, err := parseUntil(actions, j+1, []string{end})
				if err != nil {
					return nil, k, "", err
				}
				if stop2 != end {
					return nil, k, "", fmt.Errorf("étape %d : bloc « Si » sans « Fin si »", i+1)
				}
				n.elseBody = eb
				j = k
			} else if stop != end {
				return nil, j, "", fmt.Errorf("étape %d : bloc « Si » sans « Fin si »", i+1)
			}
			i = j + 1
		case "try":
			body, j, stop, err := parseUntil(actions, i+1, []string{"catch", end})
			if err != nil {
				return nil, j, "", err
			}
			n.children = body
			if stop == "catch" {
				if n.elseBody, j, stop, err = parseUntil(actions, j+1, []string{end}); err != nil {
					return nil, j, "", err
				}
			}
			if stop != end {
				return nil, j, "", fmt.Errorf("étape %d : bloc « Essayer » sans « Fin de l'essai »", i+1)
			}
			i = j + 1
		case "repeat", "repeat_each", "repeat_while":
			body, j, stop, err := parseUntil(actions, i+1, []string{end})
			if err != nil {
				return nil, j, "", err
			}
			if stop != end {
				return nil, j, "", fmt.Errorf("étape %d : bloc « Répéter » sans « Fin de la répétition »", i+1)
			}
			n.children = body
			i = j + 1
		case "state_switch":
			j := i + 1
			pre, k, stop, err := parseUntil(actions, j, []string{"state_case", end})
			if err != nil {
				return nil, k, "", err
			}
			if len(pre) > 0 {
				return nil, k, "", fmt.Errorf("étape %d : un « Quand l'état est » doit précéder les étapes", pre[0].idx+1)
			}
			j = k
			for stop == "state_case" {
				st := strings.TrimSpace(actions[j].Params["label"])
				body, k, s2, err := parseUntil(actions, j+1, []string{"state_case", end})
				if err != nil {
					return nil, k, "", err
				}
				n.cases = append(n.cases, &mcase{label: st, body: body})
				j, stop = k, s2
			}
			if stop != end {
				return nil, j, "", fmt.Errorf("étape %d : bloc « Selon l'état du bouton » sans fin", i+1)
			}
			i = j + 1
		case "menu":
			j := i + 1
			// étapes éventuelles avant le premier choix : ignorées (rattachées à rien)
			pre, k, stop, err := parseUntil(actions, j, []string{"menu_case", end})
			if err != nil {
				return nil, k, "", err
			}
			if len(pre) > 0 {
				return nil, k, "", fmt.Errorf("étape %d : un choix doit précéder les étapes du menu", pre[0].idx+1)
			}
			j = k
			for stop == "menu_case" {
				label := strings.TrimSpace(actions[j].Params["label"])
				body, k, s2, err := parseUntil(actions, j+1, []string{"menu_case", end})
				if err != nil {
					return nil, k, "", err
				}
				n.cases = append(n.cases, &mcase{label: label, body: body})
				j, stop = k, s2
			}
			if stop != end {
				return nil, j, "", fmt.Errorf("étape %d : bloc « Menu » sans « Fin du menu »", i+1)
			}
			if len(n.cases) == 0 {
				return nil, j, "", fmt.Errorf("étape %d : le menu n'a aucun choix", i+1)
			}
			i = j + 1
		}
		out = append(out, n)
	}
	return out, i, "", nil
}

// ---------------------------------------------------------------------------
// Exécution

var errStop = errors.New("arrêté par l'étape « Arrêter le raccourci »")

const (
	maxSteps   = 20000
	maxLogLine = 300
	maxRepeat  = 1000
)

type stepError struct {
	idx  int
	name string
	err  error
}

func (s *stepError) Error() string { return fmt.Sprintf("étape %d (%s) : %v", s.idx+1, s.name, s.err) }
func (s *stepError) Unwrap() error { return s.err }

func (rc *runCtx) addLog(line string) {
	if len(rc.log) < maxLogLine {
		rc.log = append(rc.log, line)
	} else if len(rc.log) == maxLogLine {
		rc.log = append(rc.log, "… (journal tronqué)")
	}
}

func (e *Engine) execNodes(nodes []*node, rc *runCtx) error {
	for _, n := range nodes {
		if err := rc.ctx.Err(); err != nil {
			return err
		}
		rc.steps++
		if rc.steps > maxSteps {
			return errors.New("trop d'étapes exécutées (boucle sans fin ?)")
		}
		a := n.action
		def, _ := defFor(a.Type)
		if def == nil {
			return &stepError{n.idx, a.Type, fmt.Errorf("action inconnue « %s »", a.Type)}
		}
		if a.Disabled {
			continue // un bloc désactivé est sauté en entier
		}
		label := fmt.Sprintf("%d. %s", n.idx+1, def.Name)
		t := time.Now()
		var err error
		switch a.Type {
		case "if":
			err = e.execIf(n, def, rc)
		case "repeat", "repeat_each":
			err = e.execRepeat(n, def, rc)
		case "repeat_while":
			err = e.execWhile(n, def, rc)
		case "try":
			err = e.execTry(n, rc)
		case "menu":
			err = e.execMenu(n, def, rc)
		case "state_switch":
			err = e.execStateSwitch(n, def, rc)
		default:
			var out string
			if rc.dry {
				var note string
				if out, note, err = e.dryStep(a, def, rc); err == nil {
					if def.Produces {
						rc.setResult(a, out)
					}
					rc.addLog(label + " — " + note)
					continue
				}
				break
			}
			note := e.prepareUndo(a, def, rc)
			out, err = e.exec(a, def, rc)
			note(out, err)
			if err == nil && def.Produces {
				rc.setResult(a, out)
			}
		}
		if err != nil && a.OnError == "continue" && !errors.Is(err, errStopped) && !errors.Is(err, errStop) && rc.ctx.Err() == nil {
			// « Continuer même si cette étape échoue » : l'erreur est notée,
			// gardée dans {{erreur}}, et le raccourci poursuit.
			msg := err.Error()
			var se *stepError
			if errors.As(err, &se) {
				msg = se.err.Error()
			}
			rc.vars["erreur"] = msg
			rc.addLog(label + " — erreur ignorée : " + msg)
			continue
		}
		if err == nil && a.OnError == "continue" {
			rc.vars["erreur"] = ""
		}
		if err != nil {
			var se *stepError
			switch {
			case errors.As(err, &se):
				return err // déjà situé dans un bloc imbriqué
			case rc.ctx.Err() != nil:
				rc.addLog(label + " — arrêté à la demande")
				return err
			case errors.Is(err, errStopped):
				rc.addLog(label + " — arrêt (condition ou annulation)")
				return err
			case errors.Is(err, errStop):
				rc.addLog(label + " — arrêt demandé")
				return err
			}
			rc.addLog(label + " — erreur : " + err.Error())
			return &stepError{n.idx, def.Name, err}
		}
		if !isBlockStart(a.Type) {
			rc.addLog(fmt.Sprintf("%s — ok (%d ms)", label, time.Since(t).Milliseconds()))
		}
	}
	return nil
}

func (rc *runCtx) setResult(a Action, out string) {
	rc.result = out
	if name := strings.TrimSpace(a.Params["saveAs"]); name != "" {
		rc.vars[foldName(name)] = out
	}
}

func param(a Action, def *ActionDef, k string) string {
	if v, ok := a.Params[k]; ok {
		return v
	}
	return fieldDefault(def, k)
}

func (e *Engine) execIf(n *node, def *ActionDef, rc *runCtx) error {
	a := n.action
	v := rc.expand(param(a, def, "value"))
	ok := evalCondition(v, param(a, def, "op"), rc.expand(param(a, def, "compare")))
	branch := "non"
	body := n.elseBody
	if ok {
		branch, body = "oui", n.children
	}
	rc.addLog(fmt.Sprintf("%d. Si — %s", n.idx+1, branch))
	return e.execNodes(body, rc)
}

// execTry : les étapes de « Essayer » ; si l'une échoue, celles d'« En cas
// d'échec ». Un arrêt voulu (condition, annulation, étape « Arrêter ») n'est
// pas un échec.
func (e *Engine) execTry(n *node, rc *runCtx) error {
	err := e.execNodes(n.children, rc)
	if err == nil {
		rc.vars["erreur"] = ""
		return nil
	}
	if errors.Is(err, errStopped) || errors.Is(err, errStop) || rc.ctx.Err() != nil || rc.steps > maxSteps {
		return err
	}
	msg := err.Error()
	var se *stepError
	if errors.As(err, &se) {
		msg = se.err.Error()
	}
	rc.vars["erreur"] = msg
	rc.addLog(fmt.Sprintf("%d. Essayer — échec : %s", n.idx+1, msg))
	return e.execNodes(n.elseBody, rc)
}

func (e *Engine) execRepeat(n *node, def *ActionDef, rc *runCtx) error {
	a := n.action
	var items []string
	if a.Type == "repeat" {
		s := strings.TrimSpace(strings.ReplaceAll(rc.expand(param(a, def, "count")), ",", "."))
		f, err := strconv.ParseFloat(s, 64)
		if err != nil || f < 0 {
			return &stepError{n.idx, def.Name, fmt.Errorf("nombre de répétitions invalide « %s »", s)}
		}
		if f > maxRepeat {
			return &stepError{n.idx, def.Name, fmt.Errorf("%d répétitions maximum", maxRepeat)}
		}
		count := int(f)
		if count > maxRepeat {
			return &stepError{n.idx, def.Name, fmt.Errorf("%d répétitions maximum", maxRepeat)}
		}
		items = make([]string, count)
		for i := range items {
			items[i] = strconv.Itoa(i + 1)
		}
	} else {
		items = toList(rc.expand(param(a, def, "list")))
		if len(items) > maxRepeat {
			items = items[:maxRepeat]
		}
	}
	rc.addLog(fmt.Sprintf("%d. %s — %s", n.idx+1, def.Name, plural(len(items), "tour", "tours")))
	var results []string
	saveEl, saveIdx := rc.vars["element"], rc.vars["indice"]
	for i, it := range items {
		if rc.dry && i >= dryLoops {
			rc.addLog(fmt.Sprintf(T("%d. … et %d autres tours"), n.idx+1, len(items)-i))
			break
		}
		rc.vars["indice"] = strconv.Itoa(i + 1)
		if a.Type == "repeat_each" {
			rc.vars["element"] = it
			rc.result = it
		}
		if err := e.execNodes(n.children, rc); err != nil {
			return err
		}
		if rc.result != "" {
			results = append(results, rc.result)
		}
	}
	rc.vars["element"], rc.vars["indice"] = saveEl, saveIdx
	rc.setResult(a, strings.Join(results, "\n"))
	return nil
}

// execWhile : « Répéter tant que » la condition est vraie (1 000 tours au plus).
func (e *Engine) execWhile(n *node, def *ActionDef, rc *runCtx) error {
	a := n.action
	turns := 0
	saveIdx := rc.vars["indice"]
	for {
		if err := rc.ctx.Err(); err != nil {
			return err
		}
		v := rc.expand(param(a, def, "value"))
		if !evalCondition(v, param(a, def, "op"), rc.expand(param(a, def, "compare"))) {
			break
		}
		if rc.dry && turns >= dryLoops {
			break
		}
		if turns >= maxRepeat {
			return &stepError{n.idx, def.Name, fmt.Errorf("%d tours atteints : la condition ne devient jamais fausse ?", maxRepeat)}
		}
		turns++
		rc.vars["indice"] = strconv.Itoa(turns)
		if err := e.execNodes(n.children, rc); err != nil {
			return err
		}
	}
	rc.vars["indice"] = saveIdx
	rc.addLog(fmt.Sprintf("%d. %s — %s", n.idx+1, def.Name, plural(turns, "tour", "tours")))
	return nil
}

func (e *Engine) execMenu(n *node, def *ActionDef, rc *runCtx) error {
	a := n.action
	labels := make([]string, len(n.cases))
	for i, c := range n.cases {
		labels[i] = c.label
		if labels[i] == "" {
			labels[i] = fmt.Sprintf("Choix %d", i+1)
		}
	}
	var choice string
	if rc.input != "" && !rc.inputConsumed {
		rc.inputConsumed = true
		choice = rc.input
	} else if rc.dry {
		choice = labels[0] // essai à blanc : le premier choix
	} else {
		v, ok, err := plat.Choose(rc.ctx, rc.expand(param(a, def, "prompt")), labels)
		if err != nil {
			return &stepError{n.idx, def.Name, err}
		}
		if !ok {
			rc.addLog(fmt.Sprintf("%d. Menu — annulé", n.idx+1))
			return errStopped
		}
		choice = v
	}
	for i, l := range labels {
		if strings.EqualFold(strings.TrimSpace(l), strings.TrimSpace(choice)) {
			rc.addLog(fmt.Sprintf("%d. Menu — « %s »", n.idx+1, l))
			rc.result = l
			return e.execNodes(n.cases[i].body, rc)
		}
	}
	return &stepError{n.idx, def.Name, fmt.Errorf("choix inconnu « %s »", choice)}
}

// toList découpe un texte en éléments : tableau JSON ou une ligne par élément.
func toList(s string) []string {
	t := strings.TrimSpace(s)
	if strings.HasPrefix(t, "[") {
		var arr []any
		if json.Unmarshal([]byte(t), &arr) == nil {
			out := make([]string, 0, len(arr))
			for _, v := range arr {
				out = append(out, jsonScalar(v))
			}
			return out
		}
	}
	var out []string
	for _, l := range strings.Split(strings.ReplaceAll(s, "\r", ""), "\n") {
		if strings.TrimSpace(l) != "" {
			out = append(out, l)
		}
	}
	return out
}

func jsonScalar(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case nil:
		return ""
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		if x {
			return "vrai"
		}
		return "faux"
	default:
		b, _ := json.Marshal(x)
		return string(b)
	}
}
