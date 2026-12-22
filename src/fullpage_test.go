package main

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Une page « un seul widget » garde ses éléments ; un widget qui n'a pas de
// grande vue est refusé.
func TestCleanPagesFull(t *testing.T) {
	in := []LauncherPage{
		{ID: "a", Name: "A", Items: []string{"w:clock", "k"}, Full: "w:media"},
		{ID: "b", Name: "B", Full: "w:apps"},
		{ID: "c", Name: "C", Full: "media"},
	}
	out := cleanPages(in, func(string) bool { return true })
	if out[0].Full != "w:media" || len(out[0].Items) != 2 || out[1].Full != "" || out[2].Full != "" {
		t.Fatalf("%+v", out)
	}
}

// La liste du serveur est celle des vues de widget-big.js.
func TestFullKindsMatchViews(t *testing.T) {
	src := readWeb("widget-big.js")
	views := []string{"game"} // montré par « perf »
	for _, m := range regexp.MustCompile(`VIEWS\.(\w+) = `).FindAllStringSubmatch(src, -1) {
		views = append(views, m[1])
	}
	slices.Sort(views)
	want := slices.Sorted(slices.Values(fullKinds))
	if strings.Join(slices.Compact(views), " ") != strings.Join(want, " ") {
		t.Fatalf("vues %v, serveur %v", views, want)
	}
}
