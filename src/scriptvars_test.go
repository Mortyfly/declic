package main

import (
	"fmt"
	"testing"
)

// Une valeur hostile ne doit jamais s'exécuter, où qu'elle soit insérée.
const evil = `x'; "; $(Write-Output PWNED) ; Write-Output PWNED; ' "` + "`" + `$env:USERNAME ’; Write-Output PWNED`

func TestPSEscapePlacement(t *testing.T) {
	val := func(string) string { return "a'b\"c$d" }
	cases := map[string]string{
		`Write-Output '{{x}}'`:           `Write-Output 'a''b"c$d'`,
		`Write-Output "{{x}}"`:           "Write-Output \"a'b`\"c`$d\"",
		`Write-Output {{x}}`:             `Write-Output 'a''b"c$d'`,
		`"$(Get-Item {{x}})"`:            `"$(Get-Item 'a''b"c$d')"`,
		`# c'est {{x}}` + "\n" + `{{x}}`: `# c'est 'a''b"c$d'` + "\n" + `'a''b"c$d'`,
	}
	for in, want := range cases {
		if got, _, _ := scriptWithVars("powershell", in, val); got != want {
			t.Errorf("%s\n got  %s\n want %s", in, got, want)
		}
	}
	if got, _, _ := scriptWithVars("powershell", `{{n}} + 1`, func(string) string { return "41" }); got != `41 + 1` {
		t.Error("nombre :", got)
	}
}

func TestCmdVarsUseEnvironment(t *testing.T) {
	got, shell, env := scriptWithVars("cmd", `echo {{a}} & echo "{{b}}"`, func(m string) string { return "v&calc" })
	want := `echo ` + fmt.Sprintf(cmdVarRef, 1) + ` & echo "` + fmt.Sprintf(cmdVarRef, 2) + `"`
	if got != want || shell != cmdDelayed || len(env) != 2 || env[0] != "DECLIC_V1=v&calc" {
		t.Fatal(got, shell, env)
	}
	if s, sh, e := scriptWithVars("cmd", "echo ok", nil); s != "echo ok" || sh != "cmd" || e != nil {
		t.Fatal("sans variable, rien ne change")
	}
}
