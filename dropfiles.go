package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf16"
)

// Format CF_HDROP : ce que l'Explorateur met dans le presse-papier quand on
// copie des fichiers (Ctrl+C). Une structure DROPFILES de 20 octets suivie
// de la liste des chemins, terminée par un double zéro.

const cfHDrop = 15

func parseDropFiles(b []byte) []string {
	if len(b) < 20 {
		return nil
	}
	off := int(binary.LittleEndian.Uint32(b[0:4]))
	wide := binary.LittleEndian.Uint32(b[16:20]) != 0
	if off < 20 || off >= len(b) {
		return nil
	}
	var out []string
	data := b[off:]
	if wide {
		var cur []uint16
		for i := 0; i+1 < len(data); i += 2 {
			c := binary.LittleEndian.Uint16(data[i:])
			if c != 0 {
				cur = append(cur, c)
				continue
			}
			if len(cur) == 0 {
				break
			}
			out = append(out, string(utf16.Decode(cur)))
			cur = nil
		}
		return out
	}
	for _, s := range strings.Split(string(data), "\x00") {
		if s == "" {
			break
		}
		out = append(out, s)
	}
	return out
}

func buildDropFiles(paths []string) []byte {
	b := make([]byte, 20)
	binary.LittleEndian.PutUint32(b[0:4], 20)
	binary.LittleEndian.PutUint32(b[16:20], 1) // chemins en UTF-16
	for _, p := range paths {
		for _, c := range utf16.Encode([]rune(p)) {
			b = binary.LittleEndian.AppendUint16(b, c)
		}
		b = append(b, 0, 0)
	}
	return append(b, 0, 0)
}

var imageFileExts = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".bmp": true,
	".webp": true, ".heic": true, ".heif": true, ".tif": true, ".tiff": true,
}

func isImageFile(p string) bool { return imageFileExts[strings.ToLower(filepath.Ext(p))] }

// clipboardFiles : l'étape « Obtenir les fichiers ou l'image copiés ».
// what = auto (fichiers copiés, sinon image), files, image.
func clipboardFiles(what, folder, filter string) (string, error) {
	var files []string
	if what != "image" {
		fs, err := plat.ClipboardFiles()
		if err != nil {
			return "", err
		}
		for _, f := range fs {
			if filter == "images" && !isImageFile(f) {
				continue
			}
			files = append(files, f)
		}
		if len(files) > 0 {
			return strings.Join(files, "\n"), nil
		}
		if what == "files" {
			if len(fs) > 0 {
				return "", errors.New("aucune image parmi les fichiers copiés")
			}
			return "", errors.New("aucun fichier copié : les sélectionner dans l'Explorateur, puis Ctrl+C")
		}
	}
	png, err := plat.ClipboardImagePNG()
	if err != nil {
		return "", err
	}
	if png == nil {
		if what == "image" {
			return "", errors.New("le presse-papier ne contient pas d'image")
		}
		return "", errors.New("le presse-papier ne contient ni fichier ni image")
	}
	dir := cleanPath(folder)
	if dir == "" {
		dir = filepath.Join(plat.KnownFolder("pictures"), "Presse-papier Déclic")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("dossier impossible à créer : %v", err)
	}
	p := uniquePath(dir, "Image copiée "+time.Now().Format("2006-01-02 15-04-05")+".png")
	if err := os.WriteFile(p, png, 0o644); err != nil {
		return "", err
	}
	return p, nil
}

// setClipboardFiles : l'étape « Copier des fichiers ».
func setClipboardFiles(value string) (string, error) {
	paths := pathList(value)
	if len(paths) == 0 {
		return "", errors.New("aucun fichier indiqué")
	}
	for i, p := range paths {
		abs, err := filepath.Abs(p)
		if err == nil {
			paths[i] = abs
			p = abs
		}
		if _, err := os.Stat(p); err != nil {
			return "", fmt.Errorf("introuvable : %s", p)
		}
	}
	if err := plat.ClipboardSetFiles(paths); err != nil {
		return "", err
	}
	return strings.Join(paths, "\n"), nil
}
