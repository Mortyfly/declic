package main

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// execCore exécute les actions courantes : variables, listes, fichiers,
// images, réglages Windows, web et téléphone.
func (e *Engine) execCore(a Action, def *ActionDef, rc *runCtx) (string, error) {
	raw := func(k string) string { return param(a, def, k) }
	val := func(k string) string { return rc.expand(raw(k)) }
	num := func(k string, d float64) float64 {
		if f, ok := parseNumber(val(k)); ok {
			return f
		}
		return d
	}
	boolp := func(k string) bool { return boolParam(a.Params, def, k) }

	switch a.Type {
	case "else", "endif", "endrepeat", "menu_case", "endmenu", "catch", "endtry", "comment":
		return "", nil

	// ---------------------------------------------------------------- logique
	case "stop":
		if t := val("text"); t != "" {
			rc.result = t
		}
		return "", errStop
	case "set_var", "append_var":
		name := foldName(raw("name"))
		if name == "" {
			return "", errors.New("donner un nom à la variable")
		}
		if _, reserved := builtinAliases[name]; reserved {
			return "", fmt.Errorf("« %s » est un nom réservé", raw("name"))
		}
		v := val("value")
		keep := boolParam(a.Params, def, "keep")
		prev, had := rc.vars[name]
		if !had && keep {
			prev, _ = globals.Get(name)
		}
		if a.Type == "append_var" && prev != "" {
			v = prev + "\n" + v
		}
		rc.vars[name] = v
		if keep && !rc.dry {
			globals.Set(name, v)
		}
		return "", nil
	case "calc":
		expr := strings.TrimSpace(val("expr"))
		if expr == "" {
			return "", errors.New("calcul vide")
		}
		v, err := evalExpr(expr)
		if err != nil {
			return "", fmt.Errorf("%v dans « %s »", err, expr)
		}
		dec := -1
		if d, err := strconv.Atoi(raw("decimals")); err == nil {
			dec = d
		}
		return formatNumber(v, dec, raw("sep") != "dot"), nil
	case "random":
		clamp := func(f float64) int { return int(math.Max(-1e12, math.Min(1e12, f))) }
		lo, hi := clamp(num("min", 1)), clamp(num("max", 6))
		return strconv.Itoa(randomInt(lo, hi)), nil
	case "date":
		t, err := parseDate(val("source"), time.Now())
		if err != nil {
			return "", err
		}
		if n, ok := parseNumber(val("add")); ok && n != 0 {
			t = addDuration(t, n, raw("unit"))
		}
		pat := datePresets[raw("format")]
		if raw("format") == "custom" {
			pat = raw("pattern")
		}
		if pat == "" {
			pat = "jj/mm/aaaa"
		}
		return formatDate(t, pat), nil

	// ---------------------------------------------------------------- listes
	case "split":
		return strings.Join(splitText(val("text"), raw("sep"), raw("custom")), "\n"), nil
	case "join":
		sep := map[string]string{"comma": ", ", "space": " ", "lines": "\n"}[raw("sep")]
		if raw("sep") == "custom" {
			sep = raw("custom")
		}
		return strings.Join(toList(val("list")), sep), nil
	case "list_item":
		items := toList(val("list"))
		if len(items) == 0 {
			return "", errors.New("la liste est vide")
		}
		switch raw("which") {
		case "last":
			return items[len(items)-1], nil
		case "random":
			return items[randomInt(0, len(items)-1)], nil
		case "index":
			i := int(num("index", 1))
			if i < 1 || i > len(items) {
				return "", fmt.Errorf("il n'y a pas d'élément n° %d (la liste en compte %d)", i, len(items))
			}
			return items[i-1], nil
		}
		return items[0], nil
	case "list_ops":
		return strings.Join(listOp(toList(val("list")), raw("op")), "\n"), nil
	case "count":
		return strconv.Itoa(countText(val("text"), raw("what"))), nil
	case "json_get":
		return jsonGet(val("text"), raw("path"))

	// ---------------------------------------------------------------- interaction
	case "alert":
		if rc.source == "iPhone" {
			rc.result = val("text") // renvoyé au téléphone
			return "", nil
		}
		return "", plat.Alert(rc.ctx, val("title"), val("text"))
	case "speak":
		t := strings.TrimSpace(val("text"))
		if t == "" {
			return "", nil
		}
		return "", plat.Speak(rc.ctx, t)

	// ---------------------------------------------------------------- fichiers
	case "file_copy":
		paths := pathList(val("paths"))
		if len(paths) == 0 {
			return "", errors.New("aucun fichier indiqué")
		}
		out, err := copyOrMove(paths, cleanPath(val("dest")), raw("mode") == "move")
		return strings.Join(out, "\n"), err
	case "file_rename":
		p := cleanPath(val("path"))
		if p == "" {
			return "", errors.New("aucun fichier indiqué")
		}
		return renameFile(p, val("name"), boolp("keepext"))
	case "file_trash":
		paths := pathList(val("paths"))
		if len(paths) == 0 {
			return "", errors.New("aucun fichier indiqué")
		}
		for _, p := range paths {
			if _, err := os.Stat(p); err != nil {
				return "", fmt.Errorf("introuvable : %s", p)
			}
		}
		return "", plat.Trash(paths)
	case "mkdir":
		p := cleanPath(val("path"))
		if p == "" {
			return "", errors.New("aucun dossier indiqué")
		}
		return p, os.MkdirAll(p, 0o755)
	case "list_folder":
		out, err := listFolder(cleanPath(val("folder")), raw("pattern"), boolp("recursive"), raw("sort"), int(num("limit", 0)))
		return strings.Join(out, "\n"), err
	case "file_info":
		return fileInfo(cleanPath(val("path")), raw("what"))
	case "zip":
		return zipPaths(pathList(val("paths")), cleanPath(val("dest")))
	case "unzip":
		return unzipTo(cleanPath(val("path")), cleanPath(val("dest")))
	case "choose_file":
		paths, ok, err := plat.ChooseFile(rc.ctx, val("prompt"), raw("mode"), raw("filter"))
		if err != nil {
			return "", err
		}
		if !ok {
			return "", errStopped
		}
		return strings.Join(paths, "\n"), nil
	case "reveal":
		p := cleanPath(val("path"))
		if _, err := os.Stat(p); err != nil {
			return "", fmt.Errorf("introuvable : %s", p)
		}
		plat.Reveal(p)
		return "", nil

	// ---------------------------------------------------------------- presse-papier
	case "clipboard_files":
		return clipboardFiles(raw("what"), val("folder"), raw("filter"))
	case "clipboard_set_files":
		return setClipboardFiles(val("path"))

	// ---------------------------------------------------------------- images
	case "image_resize", "image_convert", "image_rotate":
		paths := pathList(val("path"))
		if len(paths) == 0 {
			return "", errors.New("aucune image indiquée")
		}
		var out []string
		for _, p := range paths {
			img, format, err := loadImage(p)
			if err != nil {
				return strings.Join(out, "\n"), err
			}
			target := format
			if f := raw("format"); f == "jpeg" || f == "png" {
				target = f
			}
			if target != "jpeg" && target != "png" {
				target = "png" // gif → png
			}
			if a.Type == "image_convert" && format == target {
				out = append(out, p) // déjà au bon format : rien à créer
				continue
			}
			ext := map[string]string{"jpeg": ".jpg", "png": ".png"}[target]
			var suffix string
			switch a.Type {
			case "image_resize":
				img = resizeImage(img, int(num("width", 0)), int(num("height", 0)))
				suffix = "réduite"
			case "image_convert":
				suffix = strings.ToUpper(strings.TrimPrefix(ext, "."))
			case "image_rotate":
				deg, _ := strconv.Atoi(raw("angle"))
				img = rotateImage(img, deg)
				suffix = "pivotée"
			}
			if a.Type == "image_resize" && strings.EqualFold(filepath.Ext(p), ext) && raw("format") == "same" {
				ext = filepath.Ext(p)
			}
			dst := derivedPath(p, suffix, ext)
			q, _ := strconv.Atoi(raw("quality"))
			if err := saveImage(img, dst, target, q); err != nil {
				return strings.Join(out, "\n"), err
			}
			out = append(out, dst)
		}
		return strings.Join(out, "\n"), nil

	// ---------------------------------------------------------------- système
	case "volume":
		lvl := int(num("level", -1))
		if raw("mode") == "set" && (lvl < 0 || lvl > 100) {
			return "", errors.New("niveau entre 0 et 100")
		}
		return "", plat.SetVolume(raw("mode"), lvl)
	case "theme":
		return "", plat.SetTheme(raw("mode"))
	case "wallpaper":
		p := cleanPath(val("path"))
		if _, err := os.Stat(p); err != nil {
			return "", fmt.Errorf("image introuvable : %s", p)
		}
		return "", plat.SetWallpaper(p)
	case "window":
		return plat.WindowOp(raw("op"), strings.TrimSpace(val("process")))
	case "open_settings":
		return "", plat.Open("ms-settings:"+raw("page"), "")
	case "system_info":
		return systemInfo(raw("what"))
	case "empty_trash":
		return "", plat.EmptyTrash()
	case "wol":
		return "", wakeOnLAN(val("mac"), val("broadcast"))

	// ---------------------------------------------------------------- web
	case "weather":
		return weather(rc.ctx, val("city"), raw("what"))
	case "download":
		return download(rc.ctx, val("url"), cleanPath(val("folder")))
	case "discord":
		return "", discordPost(rc.ctx, strings.TrimSpace(raw("webhook")), val("message"))

	// ---------------------------------------------------------------- iPhone
	case "ask_iphone":
		return e.askPhone(rc, val("question"), toList(val("choices")), num("timeout", 2), raw("onTimeout"))
	}
	return e.execDocs(a, def, rc)
}
