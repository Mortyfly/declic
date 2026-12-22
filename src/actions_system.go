package main

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"image"
	"image/draw"
	"image/png"
	"net"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ---------------------------------------------------------------------------
// Actions « système » : sortie audio, volume par appli, luminosité,
// affichage, placement des fenêtres, bureaux virtuels, souris, frappe,
// couleur à l'écran ; attendre qu'une chose arrive, minuteurs et rappels,
// confirmation, expressions régulières, encodage, test de connexion, lecture
// en cours, jouer un son.

var catalogSystem = []ActionDef{
	// ------------------------------------------------------------ Système
	{Type: "audio_device", Name: "Sortie audio ou micro", Category: catSystem, Glyph: "headphone",
		Description: "Change le périphérique audio par défaut de Windows (casque, enceintes, écran…), passe au suivant, ou donne celui en cours.",
		Produces:    true, Summary: "{op} {device}",
		Fields: []Field{
			{Key: "op", Label: "Action", Kind: "select", Default: "set_out", Options: opts(
				"set_out", "Choisir la sortie audio", "next_out", "Passer à la sortie suivante", "get_out", "Obtenir la sortie en cours",
				"set_in", "Choisir le micro", "next_in", "Passer au micro suivant", "get_in", "Obtenir le micro en cours")},
			{Key: "device", Label: "Périphérique (une partie du nom suffit)", Kind: "text", Template: true, Suggest: "audio", Placeholder: "Casque, Enceintes, HDMI…",
				Help: "Pour « suivant », une liste séparée par des virgules limite le tour à ces périphériques (ex. Casque, Enceintes)."},
		}},
	{Type: "app_volume", Name: "Volume d'une appli", Category: catSystem, Glyph: "volume",
		Description: "Règle ou coupe le son d'une seule appli (mélangeur de volume de Windows) : baisser la musique sans toucher au jeu.",
		Summary:     "{app} {op} {level}",
		Fields: []Field{
			{Key: "app", Label: "Appli", Kind: "text", Template: true, Pick: "process", Placeholder: "spotify, chrome, discord…"},
			{Key: "op", Label: "Action", Kind: "select", Default: "set", Options: opts("set", "Régler le volume", "mute", "Couper", "unmute", "Rétablir")},
			{Key: "level", Label: "Volume (0 à 100)", Kind: "text", Template: true, Default: "30"},
		}},
	{Type: "brightness", Name: "Luminosité de l'écran", Category: catSystem, Glyph: "brightness",
		Description: "Règle la luminosité : écran d'un PC portable, et écrans externes qui acceptent le réglage par câble (DDC/CI).",
		Produces:    true, Summary: "{op} {level}",
		Fields: []Field{
			{Key: "op", Label: "Action", Kind: "select", Default: "set", Options: opts("set", "Régler à", "up", "Augmenter de", "down", "Baisser de", "get", "Obtenir la luminosité")},
			{Key: "level", Label: "Valeur (0 à 100)", Kind: "text", Template: true, Default: "50"},
		}},
	{Type: "display_mode", Name: "Mode d'affichage", Category: catSystem, Glyph: "view",
		Description: "Change la fréquence (60, 144 Hz…) ou la définition de l'écran principal, ou donne le mode en cours. Pratique sur batterie, ou avant un jeu.",
		Produces:    true, Summary: "{op} {hz} {size}",
		Fields: []Field{
			{Key: "op", Label: "Action", Kind: "select", Default: "hz", Options: opts("hz", "Changer la fréquence", "hz_max", "Fréquence la plus haute", "hz_min", "Fréquence la plus basse",
				"size", "Changer la définition", "get", "Obtenir le mode en cours")},
			{Key: "hz", Label: "Fréquence (Hz)", Kind: "text", Template: true, Default: "60", Suggest: "display_hz"},
			{Key: "size", Label: "Définition (largeur x hauteur)", Kind: "text", Template: true, Placeholder: "1920x1080", Suggest: "display_size"},
		}},
	{Type: "window_place", Name: "Placer une fenêtre", Category: catSystem, Glyph: "copy",
		Description: "Range la fenêtre active (ou celle d'une appli) : moitié ou quart d'écran, centre, taille précise, autre écran.",
		Summary:     "{op} {process}",
		Fields: []Field{
			{Key: "op", Label: "Place", Kind: "select", Default: "left", Options: opts(
				"left", "Moitié gauche", "right", "Moitié droite", "top", "Moitié haute", "bottom", "Moitié basse",
				"top_left", "Quart haut gauche", "top_right", "Quart haut droit", "bottom_left", "Quart bas gauche", "bottom_right", "Quart bas droit",
				"center", "Au centre", "resize", "Taille précise, au centre", "move", "Position précise",
				"next_monitor", "Écran suivant", "maximize", "Agrandir", "minimize", "Réduire", "restore", "Restaurer")},
			{Key: "process", Label: "Appli (vide = fenêtre active)", Kind: "text", Template: true, Pick: "process", Placeholder: "chrome, notepad…"},
			{Key: "size", Label: "Taille (largeur x hauteur)", Kind: "text", Template: true, Placeholder: "1280x720"},
			{Key: "pos", Label: "Position (x, y depuis le coin de l'écran)", Kind: "text", Template: true, Placeholder: "0, 0"},
		}},
	{Type: "virtual_desktop", Name: "Bureaux virtuels", Category: catSystem, Glyph: "view",
		Description: "Passe au bureau virtuel suivant ou précédent, en crée un ou ferme celui en cours.",
		Summary:     "{op}",
		Fields:      []Field{{Key: "op", Label: "Action", Kind: "select", Default: "next", Options: opts("next", "Bureau suivant", "prev", "Bureau précédent", "new", "Nouveau bureau", "close", "Fermer ce bureau", "overview", "Vue des tâches")}}},
	{Type: "mouse", Name: "Souris", Category: catSystem, Glyph: "edit",
		Description: "Déplace la souris, clique ou fait défiler. Sans position, l'action se fait là où est la souris.",
		Produces:    true, Summary: "{op} {pos}",
		Fields: []Field{
			{Key: "op", Label: "Action", Kind: "select", Default: "click", Options: opts("click", "Clic gauche", "double", "Double clic", "right", "Clic droit", "middle", "Clic du milieu",
				"move", "Déplacer", "scroll_down", "Défiler vers le bas", "scroll_up", "Défiler vers le haut", "pos", "Obtenir la position")},
			{Key: "pos", Label: "Position (x, y) — vide = ici", Kind: "text", Template: true, Placeholder: "960, 540", Help: "« Obtenir la position » la donne : placer la souris, lancer le raccourci."},
			{Key: "count", Label: "Nombre de clics ou de crans", Kind: "text", Template: true, Default: "1"},
			{Key: "window", Label: "Position dans la fenêtre de… (vide = l'écran)", Kind: "text", Template: true, Pick: "process", Help: "Comptée depuis le coin de cette fenêtre : le clic reste juste si elle a bougé."},
		}},
	{Type: "type_text", Name: "Taper un texte", Category: catText, Glyph: "keyboard",
		Description: "Tape le texte touche par touche dans la fenêtre active, pour les champs qui refusent le collage (bureau à distance, jeux, certains formulaires).",
		Summary:     "{text}",
		Fields: []Field{
			{Key: "text", Label: "Texte", Kind: "textarea", Template: true, Default: "{{résultat}}"},
			{Key: "delay", Label: "Pause entre les touches (ms)", Kind: "text", Default: "0"},
		}},
	{Type: "pixel_color", Name: "Couleur à l'écran", Category: catImages, Glyph: "brightness",
		Description: "Donne la couleur (#RRGGBB) du point sous la souris ou d'une position : une pipette.",
		Produces:    true, Summary: "{pos}",
		Fields: []Field{{Key: "pos", Label: "Position (x, y) — vide = sous la souris", Kind: "text", Template: true}}},

	// ------------------------------------------------------------ Logique et attente
	{Type: "wait_for", Name: "Attendre que…", Category: catLogic, Glyph: "recent",
		Description: "Met le raccourci en pause jusqu'à ce qu'une chose arrive : une appli ouverte ou fermée, une fenêtre, un fichier, Internet, une heure. Le résultat dit si c'est arrivé (oui) ou si le délai est passé (non).",
		Produces:    true, Summary: "{what} {target}",
		Fields: []Field{
			{Key: "what", Label: "Attendre", Kind: "select", Default: "app_open", Options: opts(
				"app_open", "qu'une appli soit ouverte", "app_closed", "qu'une appli soit fermée",
				"window", "qu'une fenêtre existe (titre)", "window_gone", "qu'une fenêtre disparaisse (titre)",
				"file", "qu'un fichier existe", "file_gone", "qu'un fichier disparaisse",
				"online", "qu'Internet soit joignable", "clipboard", "que le presse-papier change", "time", "une heure précise")},
			{Key: "target", Label: "Appli, titre, fichier ou heure", Kind: "text", Template: true, Placeholder: "obs64, « Enregistrer sous », C:\\fichier.txt, 18:30"},
			{Key: "timeout", Label: "Délai maximum (secondes, 0 = sans limite)", Kind: "text", Template: true, Default: "60"},
			{Key: "onTimeout", Label: "Si le délai passe", Kind: "select", Default: "continue", Options: opts("continue", "Continuer (résultat « non »)", "stop", "Arrêter le raccourci", "error", "Échouer")},
		}},
	{Type: "timer", Name: "Minuteur ou rappel", Category: catInter, Glyph: "recent",
		Description: "Programme une notification (et, si besoin, un raccourci) dans un moment ou à une heure, sans bloquer le raccourci. Les rappels en attente se voient et s'annulent dans la page Automatisations ; ils survivent au redémarrage.",
		Produces:    true, Summary: "{when} {amount} {unit} {time} — {title}",
		Fields: []Field{
			{Key: "when", Label: "Quand", Kind: "select", Default: "in", Options: opts("in", "Dans…", "at", "À une heure précise")},
			{Key: "amount", Label: "Durée", Kind: "text", Template: true, Default: "25"},
			{Key: "unit", Label: "Unité", Kind: "select", Default: "min", Options: opts("s", "secondes", "min", "minutes", "h", "heures")},
			{Key: "time", Label: "Heure (pour « à une heure précise »)", Kind: "text", Template: true, Placeholder: "18:30"},
			{Key: "title", Label: "Titre", Kind: "text", Template: true, Default: "Minuteur terminé"},
			{Key: "message", Label: "Message", Kind: "text", Template: true},
			{Key: "shortcut", Label: "Lancer aussi ce raccourci (facultatif)", Kind: "shortcut"},
		}},
	{Type: "confirm", Name: "Demander oui ou non", Category: catInter, Glyph: "flag",
		Description: "Pose une question fermée. Le résultat est « oui » ou « non » ; « Non » peut arrêter le raccourci.",
		Produces:    true, Summary: "« {prompt} »",
		Fields: []Field{
			{Key: "prompt", Label: "Question", Kind: "text", Template: true, Default: "Continuer ?"},
			{Key: "stop", Label: "Arrêter le raccourci si la réponse est non", Kind: "bool", Default: "true"},
		}},
	{Type: "play_sound", Name: "Jouer un son", Category: catInter, Glyph: "music",
		Description: "Joue un fichier son (mp3, wav, m4a, flac…) sur la sortie habituelle : une alerte, un jingle de fin de tâche.",
		Summary:     "{path}",
		Fields: []Field{
			{Key: "path", Label: "Fichier son", Kind: "text", Template: true, Pick: "file"},
			{Key: "volume", Label: "Volume (%)", Kind: "text", Default: "100"},
			{Key: "wait", Label: "Attendre la fin du son", Kind: "bool", Default: "false"},
		}},

	// ------------------------------------------------------------ Texte et données
	{Type: "regex", Name: "Expression régulière", Category: catText, Glyph: "code",
		Description: "Cherche un motif dans un texte : y est-il (oui / non), la première correspondance, toutes (une par ligne), ou un groupe entre parenthèses.",
		Produces:    true, Summary: "{pattern}",
		Fields: []Field{
			{Key: "text", Label: "Texte", Kind: "textarea", Template: true, Default: "{{résultat}}"},
			{Key: "pattern", Label: "Motif", Kind: "text", Placeholder: `\d{2}/\d{2}/\d{4}`, Help: "Syntaxe RE2. (?i) au début ignore la casse."},
			{Key: "what", Label: "Obtenir", Kind: "select", Default: "first", Options: opts("first", "La première correspondance", "all", "Toutes les correspondances", "group", "Un groupe (parenthèses)", "test", "Oui ou non")},
			{Key: "group", Label: "Numéro du groupe", Kind: "text", Default: "1"},
		}},
	{Type: "encode", Name: "Encoder, décoder, hacher", Category: catText, Glyph: "code",
		Description: "Base64, empreintes (SHA-256, SHA-1, MD5), hexadécimal, texte pour le HTML, identifiant unique (UUID).",
		Produces:    true, Summary: "{mode}",
		Fields: []Field{
			{Key: "text", Label: "Texte", Kind: "textarea", Template: true, Default: "{{résultat}}"},
			{Key: "mode", Label: "Opération", Kind: "select", Default: "base64", Options: opts("base64", "Encoder en Base64", "unbase64", "Décoder du Base64", "sha256", "Empreinte SHA-256", "sha1", "Empreinte SHA-1", "md5", "Empreinte MD5",
				"hex", "En hexadécimal", "unhex", "Depuis l'hexadécimal", "html", "Échapper pour le HTML", "unhtml", "Depuis le HTML", "uuid", "Nouvel identifiant (UUID)", "file_sha256", "SHA-256 d'un fichier (chemin)")},
		}},
	{Type: "net_check", Name: "Tester la connexion", Category: catWeb, Glyph: "wifi",
		Description: "Internet (ou un serveur précis) est-il joignable ? Résultat : oui ou non.",
		Produces:    true, Summary: "{host}",
		Fields: []Field{{Key: "host", Label: "Serveur (vide = Internet)", Kind: "text", Template: true, Placeholder: "192.168.1.10:445, monsite.fr"}}},
	{Type: "media_info", Name: "Lecture en cours", Category: catSystem, Glyph: "music",
		Description: "Ce qui joue sur le PC (Spotify, navigateur, lecteur…) : titre, artiste, album, appli ou état.",
		Produces:    true, Summary: "{what}",
		Fields: []Field{{Key: "what", Label: "Obtenir", Kind: "select", Default: "both", Options: opts("both", "Artiste – Titre", "title", "Le titre", "artist", "L'artiste", "album", "L'album", "app", "L'appli", "state", "L'état (lecture, pause, rien)")}}},
	{Type: "app_running", Name: "Appli ouverte ?", Category: catApps, Glyph: "search",
		Description: "Dit si une appli tourne (oui ou non), pour décider de la suite avec « Si ».",
		Produces:    true, Summary: "{process}",
		Fields: []Field{{Key: "process", Label: "Appli", Kind: "text", Template: true, Pick: "process", Placeholder: "obs64, steam…"}}},
	{Type: "window_list", Name: "Fenêtres ouvertes", Category: catApps, Glyph: "copy",
		Description: "La liste des fenêtres ouvertes (une par ligne : « appli — titre »), à filtrer ou à proposer dans « Choisir dans une liste ».",
		Produces:    true, Summary: "{process}",
		Fields: []Field{{Key: "process", Label: "Seulement cette appli (facultatif)", Kind: "text", Template: true, Pick: "process"}}},
}

var parenNumbers = regexp.MustCompile(`-?\d+`)

// twoInts lit « 1280x720 », « 960, 540 »…
func twoInts(s string) (int, int, bool) {
	m := parenNumbers.FindAllString(strings.ReplaceAll(strings.ToLower(s), "x", " "), 3)
	if len(m) < 2 {
		return 0, 0, false
	}
	a, _ := strconv.Atoi(m[0])
	b, _ := strconv.Atoi(m[1])
	return a, b, true
}

func yesNo(b bool) string {
	if b {
		return T("oui")
	}
	return T("non")
}

// pickAudioDevice : le périphérique dont le nom contient name ; « next » (ou
// « next:Casque, Enceintes ») : celui qui suit le périphérique par défaut.
func pickAudioDevice(list []AudioDevice, name string) (AudioDevice, error) {
	if len(list) == 0 {
		return AudioDevice{}, errors.New(T("aucun périphérique audio actif"))
	}
	name = strings.TrimSpace(name)
	if name == "next" || strings.HasPrefix(name, "next:") {
		pool := list
		if only := strings.TrimSpace(strings.TrimPrefix(name, "next")); len(only) > 1 {
			pool = nil
			for _, part := range strings.FieldsFunc(only[1:], func(r rune) bool { return r == ',' || r == ';' || r == '\n' }) {
				if d, err := pickAudioDevice(list, part); err == nil {
					pool = append(pool, d)
				}
			}
			if len(pool) == 0 {
				return AudioDevice{}, errors.New(T("aucun des périphériques indiqués n'est branché"))
			}
		}
		for i, d := range pool {
			if d.Default {
				return pool[(i+1)%len(pool)], nil
			}
		}
		return pool[0], nil
	}
	if name == "" {
		return AudioDevice{}, errors.New(T("périphérique audio à indiquer"))
	}
	fn := fold(name)
	for _, d := range list {
		if fold(d.Name) == fn {
			return d, nil
		}
	}
	for _, d := range list {
		if strings.Contains(fold(d.Name), fn) {
			return d, nil
		}
	}
	return AudioDevice{}, fmt.Errorf(T("périphérique audio introuvable : %s"), name)
}

// pickDisplayMode : le mode demandé parmi ceux de l'écran (0 : garder). hz à
// -1 : la fréquence la plus haute pour cette définition ; -2 : la plus basse.
func pickDisplayMode(modes []DisplayMode, cur DisplayMode, w, h, hz int) (DisplayMode, error) {
	if w <= 0 || h <= 0 {
		w, h = cur.W, cur.H
	}
	var same []DisplayMode
	for _, m := range modes {
		if m.W == w && m.H == h {
			same = append(same, m)
		}
	}
	if len(same) == 0 {
		return cur, fmt.Errorf(T("définition %d × %d non proposée par l'écran"), w, h)
	}
	best := same[0]
	switch {
	case hz == -1:
		for _, m := range same {
			if m.Hz > best.Hz {
				best = m
			}
		}
	case hz == -2:
		for _, m := range same {
			if m.Hz < best.Hz && m.Hz >= 24 {
				best = m
			}
		}
	default:
		if hz <= 0 {
			hz = cur.Hz
		}
		// 59 ou 60, 143 ou 144 : la fréquence la plus proche, à 2 Hz près ; à
		// défaut (définition changée sans fréquence), la plus proche possible.
		found := false
		for _, m := range same {
			if d := abs3(m.Hz - hz); !found || d < abs3(best.Hz-hz) {
				best, found = m, true
			}
		}
		if abs3(best.Hz-hz) > 2 && (w == cur.W && h == cur.H) {
			return cur, fmt.Errorf(T("fréquence de %d Hz non proposée par l'écran"), hz)
		}
	}
	return best, nil
}

func abs3(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// dialCheck : essai de connexion (remplacé dans les tests).
var dialCheck = func(ctx context.Context, addr string) bool {
	d := net.Dialer{Timeout: 3 * time.Second}
	c, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

// online : Internet (ou host) répond-il ?
func online(ctx context.Context, host string) bool {
	host = strings.TrimSpace(host)
	host = strings.TrimPrefix(strings.TrimPrefix(host, "https://"), "http://")
	if i := strings.IndexAny(host, "/?"); i >= 0 {
		host = host[:i]
	}
	if host != "" {
		if _, _, err := net.SplitHostPort(host); err != nil {
			host = net.JoinHostPort(host, "443")
		}
		return dialCheck(ctx, host)
	}
	// Deux adresses indépendantes : une panne chez l'un ne dit pas « hors ligne ».
	return dialCheck(ctx, "1.1.1.1:443") || dialCheck(ctx, "8.8.8.8:53")
}

func (e *Engine) execSystem(a Action, def *ActionDef, rc *runCtx) (string, error) {
	raw := func(k string) string { return param(a, def, k) }
	val := func(k string) string { return rc.expand(raw(k)) }
	num := func(k string, d float64) float64 {
		if f, ok := parseNumber(val(k)); ok {
			return f
		}
		return d
	}

	switch a.Type {
	case "audio_device":
		op := raw("op")
		capture := strings.HasSuffix(op, "_in")
		switch {
		case strings.HasPrefix(op, "get"):
			list, err := plat.AudioDevices(capture)
			if err != nil {
				return "", err
			}
			for _, d := range list {
				if d.Default {
					return d.Name, nil
				}
			}
			return "", nil
		case strings.HasPrefix(op, "next"):
			name := "next"
			if only := strings.TrimSpace(val("device")); only != "" {
				name = "next:" + only
			}
			return plat.SetAudioDevice(capture, name)
		}
		return plat.SetAudioDevice(capture, val("device"))
	case "app_volume":
		app := processNameOf(val("app"))
		if app == "" {
			return "", errors.New(T("appli à indiquer"))
		}
		level, mute := -1, -1
		switch raw("op") {
		case "mute":
			mute = 1
		case "unmute":
			mute = 0
		default:
			level = int(max(0, min(100, num("level", 30))))
		}
		return "", plat.SetSessionVolume(app, level, mute)
	case "brightness":
		op := raw("op")
		if op == "get" {
			v, err := plat.Brightness()
			return strconv.Itoa(v), err
		}
		level := int(num("level", 50))
		if op == "up" || op == "down" {
			cur, err := plat.Brightness()
			if err != nil {
				return "", err
			}
			if op == "down" {
				level = -level
			}
			level = cur + level
		}
		level = max(0, min(100, level))
		return strconv.Itoa(level), plat.SetBrightness(level)
	case "display_mode":
		modes, cur, err := plat.DisplayModes()
		if err != nil {
			return "", err
		}
		show := func(m DisplayMode) string { return fmt.Sprintf("%d x %d, %d Hz", m.W, m.H, m.Hz) }
		w, h, hz := 0, 0, 0
		switch raw("op") {
		case "get":
			return show(cur), nil
		case "hz_max":
			hz = -1
		case "hz_min":
			hz = -2
		case "size":
			var ok bool
			if w, h, ok = twoInts(val("size")); !ok {
				return "", errors.New(T("définition à indiquer (ex. 1920x1080)"))
			}
		default:
			if hz = int(num("hz", 0)); hz <= 0 {
				return "", errors.New(T("fréquence à indiquer (ex. 60)"))
			}
		}
		want, err := pickDisplayMode(modes, cur, w, h, hz)
		if err != nil {
			return "", err
		}
		return show(want), plat.SetDisplayMode(want.W, want.H, want.Hz)
	case "window_place":
		op := raw("op")
		w, h, _ := twoInts(val("size"))
		x, y, _ := twoInts(val("pos"))
		return "", plat.WindowPlace(processNameOf(val("process")), op, x, y, w, h)
	case "virtual_desktop":
		combo := map[string]string{"next": "ctrl+win+right", "prev": "ctrl+win+left", "new": "ctrl+win+d", "close": "ctrl+win+f4", "overview": "win+tab"}[raw("op")]
		if combo == "" {
			return "", errors.New(T("action inconnue"))
		}
		return "", plat.SendKeys(combo)
	case "mouse":
		x, y := mouseHere, mouseHere
		if px, py, ok := twoInts(val("pos")); ok {
			x, y = px, py
			if app := normProc(processNameOf(val("window"))); app != "" {
				at := slices.IndexFunc(plat.WindowStates(), func(w WindowState) bool { return normProc(w.Process) == app && w.Show != "min" })
				if at < 0 {
					return "", fmt.Errorf(T("aucune fenêtre ouverte pour %s"), app)
				}
				w := plat.WindowStates()[at]
				x, y = x+w.X, y+w.Y
			}
		}
		op := raw("op")
		if op == "move" && x == mouseHere {
			return "", errors.New(T("position à indiquer (ex. 960, 540)"))
		}
		return plat.Mouse(op, x, y, int(num("count", 1)))
	case "type_text":
		t := val("text")
		if t == "" {
			return "", errors.New(T("rien à taper"))
		}
		if len([]rune(t)) > 20000 {
			return "", errors.New(T("texte trop long à taper (20 000 caractères au plus)"))
		}
		return "", plat.TypeText(t, int(num("delay", 0)))
	case "pixel_color":
		if x, y, ok := twoInts(val("pos")); ok {
			return plat.PixelColor(x, y, false)
		}
		return plat.PixelColor(0, 0, true)

	case "wait_for":
		return e.waitFor(rc, raw("what"), strings.TrimSpace(val("target")), num("timeout", 60), raw("onTimeout"))
	case "timer":
		return e.addTimer(raw("when"), num("amount", 25), raw("unit"), val("time"), val("title"), val("message"), raw("shortcut"))
	case "confirm":
		yes, no := T("Oui"), T("Non")
		var answer string
		if rc.input != "" && !rc.inputConsumed {
			rc.inputConsumed = true
			answer = rc.input
		} else {
			v, ok, err := plat.Choose(rc.ctx, val("prompt"), []string{yes, no})
			if err != nil {
				return "", err
			}
			if !ok {
				return "", errStopped
			}
			answer = v
		}
		ok := strings.EqualFold(strings.TrimSpace(answer), yes) || isYes(answer)
		if !ok && boolParam(a.Params, def, "stop") {
			return "", errStopped
		}
		return yesNo(ok), nil
	case "play_sound":
		p := cleanPath(val("path"))
		if p == "" {
			return "", errors.New(T("fichier son à indiquer"))
		}
		vol := max(0, min(100, num("volume", 100))) / 100
		if err := playSound(p, "", vol, -1, false, false); err != nil {
			return "", err
		}
		if boolParam(a.Params, def, "wait") {
			if s, err := loadSound(p); err == nil {
				select {
				case <-time.After(s.Duration()):
				case <-rc.ctx.Done():
					return "", rc.ctx.Err()
				}
			}
		}
		return "", nil

	case "regex":
		pat := raw("pattern")
		if strings.TrimSpace(pat) == "" {
			return "", errors.New(T("motif à indiquer"))
		}
		re, err := regexp.Compile(rc.expand(pat))
		if err != nil {
			return "", fmt.Errorf(T("motif invalide : %v"), err)
		}
		text := val("text")
		switch raw("what") {
		case "test":
			return yesNo(re.MatchString(text)), nil
		case "all":
			return strings.Join(re.FindAllString(text, 5000), "\n"), nil
		case "group":
			g := int(num("group", 1))
			m := re.FindStringSubmatch(text)
			if m == nil || g < 0 || g >= len(m) {
				return "", nil
			}
			return m[g], nil
		}
		return re.FindString(text), nil
	case "encode":
		text := val("text")
		switch raw("mode") {
		case "unbase64":
			b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(text))
			if err != nil {
				if b, err = base64.URLEncoding.DecodeString(strings.TrimSpace(text)); err != nil {
					return "", errors.New(T("ce texte n'est pas du Base64"))
				}
			}
			return string(b), nil
		case "sha256":
			s := sha256.Sum256([]byte(text))
			return hex.EncodeToString(s[:]), nil
		case "sha1":
			s := sha1.Sum([]byte(text))
			return hex.EncodeToString(s[:]), nil
		case "md5":
			s := md5.Sum([]byte(text))
			return hex.EncodeToString(s[:]), nil
		case "hex":
			return hex.EncodeToString([]byte(text)), nil
		case "unhex":
			b, err := hex.DecodeString(strings.Join(strings.Fields(text), ""))
			if err != nil {
				return "", errors.New(T("ce texte n'est pas de l'hexadécimal"))
			}
			return string(b), nil
		case "html":
			return html.EscapeString(text), nil
		case "unhtml":
			return html.UnescapeString(text), nil
		case "uuid":
			var b [16]byte
			_, _ = rand.Read(b[:])
			b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
			return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
		case "file_sha256":
			f, err := os.ReadFile(cleanPath(strings.TrimSpace(text)))
			if err != nil {
				return "", fmt.Errorf(T("introuvable : %s"), strings.TrimSpace(text))
			}
			s := sha256.Sum256(f)
			return hex.EncodeToString(s[:]), nil
		}
		return base64.StdEncoding.EncodeToString([]byte(text)), nil
	case "net_check":
		ctx, cancel := context.WithTimeout(rc.ctx, 7*time.Second)
		defer cancel()
		return yesNo(online(ctx, val("host"))), nil
	case "media_info":
		m, _ := plat.MediaNow()
		switch raw("what") {
		case "title":
			return m.Title, nil
		case "artist":
			return m.Artist, nil
		case "album":
			return m.Album, nil
		case "app":
			return prettyAppID(m.App), nil
		case "state":
			switch {
			case m.Playing:
				return T("lecture"), nil
			case m.Title != "":
				return T("pause"), nil
			}
			return T("rien"), nil
		}
		if m.Artist != "" && m.Title != "" {
			return m.Artist + " – " + m.Title, nil
		}
		return m.Title, nil
	case "app_running":
		name := normProc(processNameOf(val("process")))
		if name == "" {
			return "", errors.New(T("appli à indiquer"))
		}
		names, err := plat.ProcessNames()
		if err != nil {
			return "", err
		}
		return yesNo(names[name]), nil
	case "window_list":
		only := normProc(processNameOf(val("process")))
		var out []string
		for _, w := range plat.Windows() {
			if only != "" && !strings.EqualFold(w.Process, only) {
				continue
			}
			out = append(out, strings.TrimSuffix(w.Process, ".exe")+" — "+w.Title)
		}
		return strings.Join(out, "\n"), nil
	}
	return "", fmt.Errorf("action non gérée : %s", a.Type)
}

// waitFor : attend (sans bloquer Declic) que la condition soit vraie.
func (e *Engine) waitFor(rc *runCtx, what, target string, timeout float64, onTimeout string) (string, error) {
	needTarget := what != "online" && what != "clipboard"
	if needTarget && target == "" {
		return "", errors.New(T("ce qu'il faut attendre n'est pas indiqué"))
	}
	var deadline time.Time
	if timeout > 0 {
		deadline = time.Now().Add(time.Duration(timeout * float64(time.Second)))
	}
	proc := normProc(processNameOf(target))
	titleHas := func() bool {
		ft := fold(target)
		for _, w := range plat.Windows() {
			if strings.Contains(fold(w.Title), ft) {
				return true
			}
		}
		return false
	}
	clip0 := plat.ClipboardSeq()
	var at time.Time
	if what == "time" {
		hm := normalizeHM(target)
		if hm == "" {
			return "", fmt.Errorf(T("heure invalide « %s » (ex. 18:30)"), target)
		}
		now := time.Now()
		t, _ := time.ParseInLocation("2006-01-02 15:04", now.Format("2006-01-02 ")+hm, time.Local)
		if !t.After(now) {
			t = t.Add(24 * time.Hour)
		}
		at = t
	}
	check := func() bool {
		switch what {
		case "app_open", "app_closed":
			names, err := plat.ProcessNames()
			if err != nil {
				return false
			}
			return names[proc] == (what == "app_open")
		case "window":
			return titleHas()
		case "window_gone":
			return !titleHas()
		case "file", "file_gone":
			_, err := os.Stat(cleanPath(target))
			return (err == nil) == (what == "file")
		case "online":
			ctx, cancel := context.WithTimeout(rc.ctx, 5*time.Second)
			defer cancel()
			return online(ctx, target)
		case "clipboard":
			return plat.ClipboardSeq() != clip0
		case "time":
			return !time.Now().Before(at)
		}
		return false
	}
	every := 400 * time.Millisecond
	if what == "online" {
		every = 3 * time.Second
	}
	for {
		if check() {
			return yesNo(true), nil
		}
		if !deadline.IsZero() && time.Now().After(deadline) {
			switch onTimeout {
			case "stop":
				return "", errStopped
			case "error":
				return "", errors.New(T("délai dépassé"))
			}
			return yesNo(false), nil
		}
		select {
		case <-rc.ctx.Done():
			return "", rc.ctx.Err()
		case <-time.After(every):
		}
	}
}

// cropPNG : une zone d'une image PNG (capture d'une seule fenêtre).
func cropPNG(src []byte, x, y, w, h int) ([]byte, error) {
	img, err := png.Decode(bytes.NewReader(src))
	if err != nil {
		return nil, err
	}
	r := image.Rect(x, y, x+w, y+h).Intersect(img.Bounds())
	if r.Empty() {
		return nil, errors.New(T("fenêtre hors de l'écran"))
	}
	dst := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(dst, dst.Bounds(), img, r.Min, draw.Src)
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, dst); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// coreOptions : choix proposés dans les champs des actions intégrées.
func coreOptions(source string) ([]string, bool) {
	switch source {
	case "audio", "audio_out", "audio_in":
		out := []string{}
		for _, capture := range []bool{false, true} {
			if (capture && source == "audio_out") || (!capture && source == "audio_in") {
				continue
			}
			list, _ := plat.AudioDevices(capture)
			for _, d := range list {
				out = append(out, d.Name)
			}
		}
		return out, true
	case "display_hz", "display_size":
		modes, cur, _ := plat.DisplayModes()
		seen := map[string]bool{}
		out := []string{}
		for _, m := range modes {
			v := strconv.Itoa(m.Hz)
			if source == "display_size" {
				v = fmt.Sprintf("%dx%d", m.W, m.H)
			} else if m.W != cur.W || m.H != cur.H {
				continue
			}
			if !seen[v] {
				seen[v] = true
				out = append(out, v)
			}
		}
		return out, true
	}
	return nil, false
}

// userName : le nom de session de l'utilisateur.
func userName() string {
	for _, k := range []string{"USERNAME", "USER"} {
		if v := os.Getenv(k); v != "" {
			return v
		}
	}
	return ""
}
