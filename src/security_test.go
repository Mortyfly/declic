package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestScrubReport(t *testing.T) {
	in := "panne (GET /k/0123456789abcdef01234567/api/run) https://x.io/a?key=ABCDEF123&q=1 Authorization: Bearer abcdefghijkl sujet-perso"
	out := string(scrubReport([]byte(in), "0123456789abcdef01234567", "", "sujet-perso"))
	for _, leak := range []string{"0123456789abcdef", "ABCDEF123", "abcdefghijkl", "sujet-perso"} {
		if strings.Contains(out, leak) {
			t.Fatalf("fuite %q dans %s", leak, out)
		}
	}
	if !strings.Contains(out, "q=1") {
		t.Fatal(out)
	}
}

func TestMarkFromInternet(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip()
	}
	p := filepath.Join(t.TempDir(), "recu.exe")
	if err := os.WriteFile(p, []byte("MZ"), 0o644); err != nil {
		t.Fatal(err)
	}
	markFromInternet(p)
	b, err := os.ReadFile(p + ":Zone.Identifier")
	if err != nil || !strings.Contains(string(b), "ZoneId=3") {
		t.Fatalf("marque absente : %v %q", err, b)
	}
}
