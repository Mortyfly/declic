package main

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

// Vrai PowerShell et vraie invite de commandes : la valeur ressort à l'identique.
func TestRunScriptsWithHostileValues(t *testing.T) {
	val := func(string) string { return evil }
	for _, sc := range []struct{ shell, script string }{
		{"powershell", `Write-Output '{{x}}'`},
		{"powershell", `Write-Output "{{x}}"`},
		{"powershell", `Write-Output {{x}}`},
		{"powershell", "$t = @'\n{{x}}\n'@\nWrite-Output $t"},
		{"powershell", "$t = @\"\n{{x}}\n\"@\nWrite-Output $t"},
		{"cmd", `echo {{x}}`},
		{"cmd", `echo "{{x}}"`},
	} {
		script, shell, env := scriptWithVars(sc.shell, sc.script, val)
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		cmd := (&winPlatform{}).Command(ctx, shell, script, false)
		cmd.Env = append(os.Environ(), env...)
		out, err := cmd.CombinedOutput()
		cancel()
		o := string(out)
		got := strings.TrimSpace(strings.ReplaceAll(o, "\r\n", "\n"))
		if sc.shell == "cmd" && strings.HasPrefix(sc.script, `echo "`) {
			got = strings.Trim(got, `"`)
		}
		want := evil
		if sc.shell == "cmd" { // la console de cmd rend ’ par ' : sans rapport avec la sécurité
			want, got = strings.ReplaceAll(want, "’", "'"), strings.ReplaceAll(got, "’", "'")
		}
		if err != nil || got != want {
			t.Errorf("%s %q : %v\n%s", sc.shell, sc.script, err, o)
		}
	}
}
