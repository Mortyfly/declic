//go:build windows

package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	createNoWindow   = 0x08000000
	createNewConsole = 0x00000010
)

type winPlatform struct {
	mu        sync.Mutex
	hkErrors  map[string]string
	installMu sync.Mutex
}

func newPlatform() Platform { return &winPlatform{hkErrors: map[string]string{}} }

func (p *winPlatform) Name() string { return "windows" }

// ---------------------------------------------------------------------------
// Notifications : bulle de la zone de notification, convertie en notification
// Windows 10/11 par le système.

func (p *winPlatform) Notify(title, message string) {
	if title == "" {
		title = appName
	}
	if strings.TrimSpace(message) == "" {
		message = " "
	}
	trayNotify(T(title), T(message))
}

// ---------------------------------------------------------------------------
// Presse-papier

// clipMu : un seul accès au presse-papier à la fois dans Declic (l'historique,
// les raccourcis et le téléphone y vont en même temps).
var clipMu sync.Mutex

// openClipboard ouvre le presse-papier et renvoie la fonction qui le referme.
// Windows exige que le même fil ouvre et ferme : sans LockOSThread, Go peut
// changer de fil entre les deux, la fermeture échoue en silence et le
// presse-papier reste verrouillé pour tout Windows (Ctrl+C / Ctrl+V morts).
func openClipboard() (func(), error) {
	clipMu.Lock()
	runtime.LockOSThread()
	for i := 0; i < 20; i++ {
		if r, _, _ := pOpenClipboard.Call(trayHwnd()); r != 0 {
			return func() {
				pCloseClipboard.Call()
				runtime.UnlockOSThread()
				clipMu.Unlock()
			}, nil
		}
		time.Sleep(25 * time.Millisecond)
	}
	runtime.UnlockOSThread()
	clipMu.Unlock()
	return nil, errors.New("presse-papier occupé par une autre application")
}

func (p *winPlatform) ClipboardGet() (string, error) {
	closeCb, err := openClipboard()
	if err != nil {
		return "", err
	}
	defer closeCb()
	if r, _, _ := pIsClipboardFormatAvail.Call(cfUnicodeText); r == 0 {
		return "", nil // pas de texte (image, fichiers…)
	}
	h, _, _ := pGetClipboardData.Call(cfUnicodeText)
	if h == 0 {
		return "", nil
	}
	size, _, _ := pGlobalSize.Call(h)
	src, _, _ := pGlobalLock.Call(h)
	if src == 0 || size < 2 {
		return "", nil
	}
	defer pGlobalUnlock.Call(h)
	buf := make([]uint16, size/2)
	pRtlMoveMemory.Call(uintptr(unsafe.Pointer(&buf[0])), src, uintptr(len(buf)*2))
	for i, c := range buf {
		if c == 0 {
			buf = buf[:i]
			break
		}
	}
	return string(utf16.Decode(buf)), nil
}

func (p *winPlatform) ClipboardSet(text string) error { return setClipboardText(text, false) }

// ClipboardSetSecret : ni l'historique de Windows ni celui de Declic ne garderont ce texte.
func (p *winPlatform) ClipboardSetSecret(text string) error { return setClipboardText(text, true) }

func setClipboardText(text string, secret bool) error {
	u := utf16.Encode([]rune(strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\n", "\r\n")))
	u = append(u, 0)
	closeCb, err := openClipboard()
	if err != nil {
		return err
	}
	defer closeCb()
	pEmptyClipboard.Call()
	h, _, _ := pGlobalAlloc.Call(gmemMoveable, uintptr(len(u)*2))
	if h == 0 {
		return errors.New("mémoire insuffisante")
	}
	dst, _, _ := pGlobalLock.Call(h)
	if dst == 0 {
		pGlobalFree.Call(h)
		return errors.New("impossible d'écrire dans le presse-papier")
	}
	pRtlMoveMemory.Call(dst, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)*2))
	pGlobalUnlock.Call(h)
	if r, _, _ := pSetClipboardData.Call(cfUnicodeText, h); r == 0 {
		pGlobalFree.Call(h)
		return errors.New("impossible d'écrire dans le presse-papier")
	}
	if secret {
		clipFormats()
		for _, f := range []uintptr{fmtExclude, fmtNoHistory} { // un DWORD à 0 (GMEM_ZEROINIT) : ne pas garder
			if m, _, _ := pGlobalAlloc.Call(gmemMoveable|0x40, 4); f != 0 && m != 0 {
				if r, _, _ := pSetClipboardData.Call(f, m); r == 0 {
					pGlobalFree.Call(m)
				}
			}
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Ouvrir, clavier, multimédia

func shellExecute(verb, file, args string) error {
	var a uintptr
	if args != "" {
		a = ptr(utf16p(args))
	}
	r, _, _ := pShellExecuteW.Call(0, ptr(utf16p(verb)), ptr(utf16p(file)), a, 0, 1)
	if r <= 32 {
		switch r {
		case 2, 3:
			return fmt.Errorf("« %s » introuvable (essayer le chemin complet du .exe)", file)
		case 5:
			return fmt.Errorf("accès refusé à « %s »", file)
		case 31:
			return fmt.Errorf("aucune application associée à « %s »", file)
		}
		return fmt.Errorf("impossible d'ouvrir « %s » (code %d)", file, r)
	}
	return nil
}

func (p *winPlatform) Open(target, args string) error {
	target = expandWinEnv(strings.Trim(strings.TrimSpace(target), `"`))
	return shellExecute("open", target, args)
}

func keyEvent(vk uint16, up bool) {
	scan, _, _ := pMapVirtualKeyW.Call(uintptr(vk), 0)
	var flags uintptr
	if vkExtended[vk] {
		flags |= keyeventfExtended
	}
	if up {
		flags |= keyeventfKeyUp
	}
	pKeybdEvent.Call(uintptr(vk), scan, flags, 0)
}

func (p *winPlatform) SendKeys(combo string) error {
	keys, err := parseCombo(combo)
	if err != nil {
		return err
	}
	for _, k := range keys {
		keyEvent(k, false)
		time.Sleep(15 * time.Millisecond)
	}
	for i := len(keys) - 1; i >= 0; i-- {
		keyEvent(keys[i], true)
		time.Sleep(10 * time.Millisecond)
	}
	return nil
}

func (p *winPlatform) Media(key string, repeat int) error {
	vk, ok := vkNames[key]
	if !ok {
		return fmt.Errorf("touche multimédia inconnue « %s »", key)
	}
	if repeat < 1 {
		repeat = 1
	}
	if repeat > 50 {
		repeat = 50
	}
	// Lecture, suivant, précédent : directement sur le lecteur affiché par le
	// widget ; la touche multimédia ne sert que si Windows ne répond pas.
	direct := key == "playpause" || key == "next" || key == "prev" || key == "stop"
	for i := 0; i < repeat; i++ {
		if direct && p.MediaControl(key) {
			continue
		}
		direct = false
		keyEvent(vk, false)
		keyEvent(vk, true)
		time.Sleep(20 * time.Millisecond)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Système et alimentation

func (p *winPlatform) hidden(name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
	return cmd
}

func (p *winPlatform) System(command string) error {
	// Les commandes qui coupent la session partent après un court délai,
	// pour que la réponse ait le temps d'arriver sur l'iPhone.
	later := func(f func()) error {
		go func() { time.Sleep(1500 * time.Millisecond); f() }()
		return nil
	}
	switch command {
	case "lock":
		if r, _, err := pLockWorkStation.Call(); r == 0 {
			return fmt.Errorf("verrouillage impossible : %v", err)
		}
		return nil
	case "screenoff":
		go func() {
			time.Sleep(700 * time.Millisecond)
			pSendMessageW.Call(trayHwnd(), wmSysCommand, scMonitorPower, 2)
		}()
		return nil
	case "sleep":
		return later(func() { pSetSuspendState.Call(0, 0, 0) })
	case "logoff":
		return later(func() { _ = p.hidden("shutdown.exe", "/l").Run() })
	case "restart":
		return later(func() { _ = p.hidden("shutdown.exe", "/r", "/t", "0").Run() })
	case "shutdown":
		return later(func() { _ = p.hidden("shutdown.exe", "/s", "/t", "0").Run() })
	case "shutdown_later", "restart_later":
		flag := map[string]string{"shutdown_later": "/s", "restart_later": "/r"}[command]
		// 15 s pour annuler depuis l'iPhone (ou « shutdown /a »).
		if out, err := p.hidden("shutdown.exe", flag, "/t", "15", "/c", "Demandé depuis le téléphone avec Declic.").CombinedOutput(); err != nil {
			return fmt.Errorf("arrêt refusé par Windows : %s", strings.TrimSpace(string(out)))
		}
		return nil
	case "cancel_shutdown":
		if err := p.hidden("shutdown.exe", "/a").Run(); err != nil {
			return errors.New("aucun arrêt en cours")
		}
		return nil
	}
	return fmt.Errorf("commande système inconnue « %s »", command)
}

func parseGUID(s string) guid {
	s = strings.Trim(s, "{}")
	var g guid
	var d4 [8]uint32
	fmt.Sscanf(s, "%08x-%04x-%04x-%02x%02x-%02x%02x%02x%02x%02x%02x",
		&g.Data1, &g.Data2, &g.Data3, &d4[0], &d4[1], &d4[2], &d4[3], &d4[4], &d4[5], &d4[6], &d4[7])
	for i := range d4 {
		g.Data4[i] = byte(d4[i])
	}
	return g
}

// Modes d'alimentation de Windows 10/11 (curseur « Mode d'alimentation »).
var overlayGUIDs = map[string]string{
	"performance": "ded574b5-45a0-4f42-8737-46345c09c238",
	"balanced":    "00000000-0000-0000-0000-000000000000",
	"saver":       "961cc777-2547-4f9d-8174-7d86181b8a7a",
}

func (p *winPlatform) PowerPlan(plan string) error {
	scheme := map[string]string{"performance": "SCHEME_MIN", "balanced": "SCHEME_BALANCED", "saver": "SCHEME_MAX"}[plan]
	if scheme == "" {
		return fmt.Errorf("plan inconnu « %s »", plan)
	}
	// 1. Plan classique, s'il existe sur ce PC.
	if err := p.hidden("powercfg.exe", "/setactive", scheme).Run(); err == nil && plan != "balanced" {
		return nil
	}
	// 2. Sur beaucoup de portables récents seul « Équilibré » existe :
	//    on règle alors le curseur « Mode d'alimentation ».
	_ = p.hidden("powercfg.exe", "/setactive", "SCHEME_BALANCED").Run()
	if err := pPowerSetActiveOverlay.Find(); err != nil {
		return errors.New("mode d'alimentation non pris en charge sur ce PC")
	}
	g := parseGUID(overlayGUIDs[plan])
	if r, _, _ := pPowerSetActiveOverlay.Call(uintptr(unsafe.Pointer(&g))); r != 0 {
		return fmt.Errorf("Windows a refusé le changement de mode (code %d)", r)
	}
	return nil
}

func (p *winPlatform) KillProcess(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("nom de processus vide")
	}
	if !strings.HasSuffix(strings.ToLower(name), ".exe") {
		name += ".exe"
	}
	err := p.hidden("taskkill.exe", "/IM", name, "/F", "/T").Run()
	var ee *exec.ExitError
	if errors.As(err, &ee) && ee.ExitCode() == 128 {
		return nil // pas lancé : rien à fermer, ce n'est pas une erreur
	}
	if err != nil {
		return fmt.Errorf("impossible de fermer %s", name)
	}
	return nil
}

// ---------------------------------------------------------------------------
// PowerShell

func psQuote(s string) string {
	r := strings.NewReplacer("'", "''", "\u2018", "\u2018\u2018", "\u2019", "\u2019\u2019", "\u201A", "\u201A\u201A", "\u201B", "\u201B\u201B")
	return "'" + r.Replace(s) + "'"
}

const psPrelude = "$ProgressPreference='SilentlyContinue';[Console]::OutputEncoding=[System.Text.Encoding]::UTF8;$OutputEncoding=[System.Text.Encoding]::UTF8;\n"

func (p *winPlatform) Command(ctx context.Context, shell, script string, visible bool) *exec.Cmd {
	var cmd *exec.Cmd
	if shell == "cmd" || shell == cmdDelayed {
		comspec := os.Getenv("ComSpec")
		if comspec == "" {
			comspec = `C:\Windows\System32\cmd.exe`
		}
		cmd = exec.CommandContext(ctx, comspec)
		opts := "/d /s /c"
		if shell == cmdDelayed {
			opts = "/d /v:on /s /c" // variables lues après l'analyse : !DECLIC_V1!
		}
		cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: opts + ` "chcp 65001 >nul & ` + script + `"`}
	} else {
		// Script de l'utilisateur : il peut charger ses propres modules ou fichiers .ps1,
		// que la stratégie d'exécution par défaut de Windows (Restricted) bloquerait.
		cmd = psCommand(ctx, script, visible, "-ExecutionPolicy", "Bypass")
	}
	if visible {
		cmd.SysProcAttr.CreationFlags = createNewConsole
	} else {
		// CREATE_NO_WINDOW suffit à masquer la console. On n'utilise pas HideWindow :
		// il cacherait aussi les fenêtres ouvertes par le script (boîte « Demander un texte »).
		cmd.SysProcAttr.CreationFlags = createNoWindow
	}
	// Délai dépassé ou raccourci arrêté : les programmes lancés par le script
	// s'arrêtent avec lui, pas seulement PowerShell ou l'Invite de commandes.
	cmd.Cancel = func() error {
		stopChildren(uint32(cmd.Process.Pid))
		return cmd.Process.Kill()
	}
	cmd.WaitDelay = commandGrace
	return cmd
}

// psCommand : PowerShell reçoit le script en clair (-Command), lisible par qui
// inspecte la ligne de commande. Pas d'-EncodedCommand : un script en base64 dans
// un PowerShell caché est le procédé typique des logiciels malveillants, et les
// antivirus le signalent. Limite : 32 767 caractères pour toute la ligne de commande.
func psCommand(ctx context.Context, script string, visible bool, extra ...string) *exec.Cmd {
	args := append([]string{"-NoProfile"}, extra...)
	if !visible {
		args = append(args, "-NonInteractive")
	} else {
		args = append(args, "-NoExit")
	}
	args = append(args, "-Command", psPrelude+script)
	cmd := exec.CommandContext(ctx, "powershell.exe", args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{}
	if visible {
		cmd.SysProcAttr.CreationFlags = createNewConsole
	} else {
		cmd.SysProcAttr.CreationFlags = createNoWindow
	}
	return cmd
}

// runPS : scripts internes de Declic (cmdlets et .NET intégrés à Windows), qui
// n'ont pas besoin de contourner la stratégie d'exécution.
func (p *winPlatform) runPS(script string, timeout time.Duration) (string, error) {
	return p.runPSContext(context.Background(), script, timeout)
}

// runPSContext : pareil, et le script s'arrête (sa fenêtre se ferme) avec ctx.
func (p *winPlatform) runPSContext(ctx context.Context, script string, timeout time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := psCommand(ctx, script, false)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	if err != nil {
		msg := strings.TrimSpace(errb.String())
		if msg == "" {
			msg = err.Error()
		}
		return out.String(), errors.New(firstLines(msg, 4))
	}
	return out.String(), nil
}

const askScript = `
Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing
[System.Windows.Forms.Application]::EnableVisualStyles()
$f = New-Object System.Windows.Forms.Form
$f.Text = 'Declic'; $f.ClientSize = New-Object System.Drawing.Size(420, 112)
$f.StartPosition = 'CenterScreen'; $f.TopMost = $true; $f.FormBorderStyle = 'FixedDialog'
$f.MaximizeBox = $false; $f.MinimizeBox = $false; $f.ShowInTaskbar = $true
$f.Font = New-Object System.Drawing.Font('Segoe UI', 9)
$l = New-Object System.Windows.Forms.Label; $l.Text = $prompt; $l.SetBounds(12, 10, 396, 20)
$t = New-Object System.Windows.Forms.TextBox; $t.Text = $def; $t.SetBounds(12, 34, 396, 24)
$ok = New-Object System.Windows.Forms.Button; $ok.Text = 'OK'; $ok.SetBounds(246, 72, 78, 28); $ok.DialogResult = 'OK'
$ca = New-Object System.Windows.Forms.Button; $ca.Text = 'Annuler'; $ca.SetBounds(330, 72, 78, 28); $ca.DialogResult = 'Cancel'
$f.AcceptButton = $ok; $f.CancelButton = $ca
$f.Controls.AddRange(@($l, $t, $ok, $ca))
$f.Add_Shown({ $f.Activate(); $t.SelectAll(); $t.Focus() })
if ($f.ShowDialog() -eq [System.Windows.Forms.DialogResult]::OK) { [Console]::Out.Write('OK:' + $t.Text) } else { [Console]::Out.Write('CANCEL') }
`

func (p *winPlatform) Ask(ctx context.Context, prompt, def string) (string, bool, error) {
	script := "$prompt = " + psQuote(prompt) + "\n$def = " + psQuote(def) + "\n" + askScript
	out, err := p.runPSContext(ctx, script, 30*time.Minute)
	if err != nil {
		return "", false, err
	}
	if strings.HasPrefix(out, "OK:") {
		return strings.TrimPrefix(out, "OK:"), true, nil
	}
	return "", false, nil
}

// ---------------------------------------------------------------------------
// Icônes et raccourcis Windows (.lnk)

const iconScript = `
Add-Type -AssemblyName System.Drawing
$fonts = (New-Object System.Drawing.Text.InstalledFontCollection).Families | ForEach-Object { $_.Name }
$iconFont = if ($fonts -contains 'Segoe Fluent Icons') { 'Segoe Fluent Icons' } elseif ($fonts -contains 'Segoe MDL2 Assets') { 'Segoe MDL2 Assets' } else { $null }
$base = [System.Drawing.ColorTranslator]::FromHtml($color)
function Lighten($c, $k) { [System.Drawing.Color]::FromArgb(255, [int]($c.R + (255 - $c.R) * $k), [int]($c.G + (255 - $c.G) * $k), [int]($c.B + (255 - $c.B) * $k)) }
$light = Lighten $base 0.22
if ($glyph -ne '' -and $iconFont) { $text = [string][char][Convert]::ToInt32($glyph, 16); $famName = $iconFont; $style = [System.Drawing.FontStyle]::Regular; $scale = 0.52 }
else { $text = $letter; $famName = 'Segoe UI'; $style = [System.Drawing.FontStyle]::Bold; $scale = 0.56 }
$fam = New-Object System.Drawing.FontFamily($famName)
foreach ($s in @(256, 64, 48, 40, 32, 24, 20, 16)) {
  $bmp = New-Object System.Drawing.Bitmap($s, $s, [System.Drawing.Imaging.PixelFormat]::Format32bppArgb)
  $g = [System.Drawing.Graphics]::FromImage($bmp)
  $g.SmoothingMode = 'AntiAlias'; $g.PixelOffsetMode = 'HighQuality'; $g.InterpolationMode = 'HighQualityBicubic'
  $d = [single]($s * 0.45); $e = [single]($s - 1)
  $p = New-Object System.Drawing.Drawing2D.GraphicsPath
  $p.AddArc(0, 0, $d, $d, 180, 90); $p.AddArc($e - $d, 0, $d, $d, 270, 90)
  $p.AddArc($e - $d, $e - $d, $d, $d, 0, 90); $p.AddArc(0, $e - $d, $d, $d, 90, 90); $p.CloseFigure()
  $rect = New-Object System.Drawing.RectangleF(0, 0, $s, $s)
  $br = New-Object System.Drawing.Drawing2D.LinearGradientBrush($rect, $light, $base, [single]90)
  $g.FillPath($br, $p)
  $gp = New-Object System.Drawing.Drawing2D.GraphicsPath
  $gp.AddString($text, $fam, [int]$style, [single]($s * $scale), (New-Object System.Drawing.PointF(0, 0)), [System.Drawing.StringFormat]::GenericTypographic)
  $b = $gp.GetBounds()
  if ($b.Width -gt 0) {
    $m = New-Object System.Drawing.Drawing2D.Matrix
    $m.Translate([single]($s / 2 - $b.X - $b.Width / 2), [single]($s / 2 - $b.Y - $b.Height / 2))
    $gp.Transform($m)
    $g.FillPath([System.Drawing.Brushes]::White, $gp)
  }
  $bmp.Save((Join-Path $tmp ("$s.png")), [System.Drawing.Imaging.ImageFormat]::Png)
  $g.Dispose(); $bmp.Dispose()
}
[Console]::Out.WriteLine('PNG-OK')
`

const lnkScript = `
$ws = New-Object -ComObject WScript.Shell
function MakeLnk($dir) {
  New-Item -ItemType Directory -Force -Path $dir | Out-Null
  $path = Join-Path $dir ($name + '.lnk')
  # Même nom qu'un autre raccourci Declic : on ne l'écrase pas.
  $n = 2
  while ((Test-Path -LiteralPath $path) -and ($ws.CreateShortcut($path).Arguments -ne $lnkArgs)) {
    $path = Join-Path $dir ($name + " ($n).lnk"); $n++
  }
  $l = $ws.CreateShortcut($path)
  $l.TargetPath = $exe; $l.Arguments = $lnkArgs; $l.IconLocation = $ico + ',0'
  $l.WorkingDirectory = Split-Path $exe; $l.Description = $desc
  $l.Save()
  [Console]::Out.WriteLine('LNK:' + $path)
}
if ($desk) { MakeLnk ([Environment]::GetFolderPath('Desktop')) }
if ($start) { MakeLnk (Join-Path ([Environment]::GetFolderPath('Programs')) 'Declic') }
`

// packICO assemble des PNG (du plus grand au plus petit) en un fichier .ico.
func packICO(pngs [][]byte, sizes []int) []byte {
	var buf bytes.Buffer
	n := len(pngs)
	_ = binary.Write(&buf, binary.LittleEndian, [3]uint16{0, 1, uint16(n)})
	offset := 6 + 16*n
	for i, data := range pngs {
		dim := byte(sizes[i])
		if sizes[i] >= 256 {
			dim = 0
		}
		buf.Write([]byte{dim, dim, 0, 0})
		_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
		_ = binary.Write(&buf, binary.LittleEndian, uint16(32))
		_ = binary.Write(&buf, binary.LittleEndian, uint32(len(data)))
		_ = binary.Write(&buf, binary.LittleEndian, uint32(offset))
		offset += len(data)
	}
	for _, data := range pngs {
		buf.Write(data)
	}
	return buf.Bytes()
}

func lnkName(name string) string {
	n := sanitizeFilename(name)
	if n == "fichier" {
		n = "Raccourci"
	}
	return n
}

func firstLetter(name string) string {
	for _, r := range name {
		if r != ' ' {
			return strings.ToUpper(string(r))
		}
	}
	return "D"
}

// makeIcon dessine l'icône du raccourci et renvoie le chemin du .ico.
func (p *winPlatform) makeIcon(sc *Shortcut) (string, error) {
	dir := filepath.Join(dataDir(), "icons")
	tmp := filepath.Join(dir, "tmp-"+sc.ID)
	_ = os.RemoveAll(tmp)
	if err := os.MkdirAll(tmp, 0o700); err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	code, ok := glyphCode(sc.Glyph)
	if !ok || sc.Glyph == "letter" {
		code = ""
	}
	script := "$color = " + psQuote(sc.Color) + "\n$glyph = " + psQuote(code) +
		"\n$letter = " + psQuote(firstLetter(sc.Name)) + "\n$tmp = " + psQuote(tmp) + "\n" + iconScript
	if out, err := p.runPS(script, 60*time.Second); err != nil || !strings.Contains(out, "PNG-OK") {
		return "", fmt.Errorf("dessin de l'icône impossible : %v", err)
	}
	sizes := []int{256, 64, 48, 40, 32, 24, 20, 16}
	var pngs [][]byte
	for _, s := range sizes {
		b, err := os.ReadFile(filepath.Join(tmp, fmt.Sprintf("%d.png", s)))
		if err != nil {
			return "", fmt.Errorf("icône incomplète : %v", err)
		}
		pngs = append(pngs, b)
	}
	// Nom unique à chaque génération : l'Explorateur garde les icônes en cache par chemin.
	ico := filepath.Join(dir, fmt.Sprintf("%s-%d.ico", sc.ID, time.Now().Unix()))
	if err := os.WriteFile(ico, packICO(pngs, sizes), 0o644); err != nil {
		return "", err
	}
	return ico, nil
}

func (p *winPlatform) InstallIcon(sc *Shortcut, desktop, startMenu bool) ([]string, error) {
	p.installMu.Lock()
	defer p.installMu.Unlock()
	if storeBuild {
		// Le menu Démarrer de l'utilisateur est dans AppData, isolé par Windows
		// pour une appli du Store : seules les icônes du Bureau sont visibles.
		startMenu = false
		if !desktop {
			return nil, errors.New(T("dans la version Microsoft Store, les icônes se placent sur le Bureau"))
		}
	}
	ico, err := p.makeIcon(sc)
	if err != nil {
		return nil, err
	}
	ico = physicalPath(ico) // l'Explorateur doit trouver le fichier réel
	exe := launchExe()
	b := func(v bool) string {
		if v {
			return "$true"
		}
		return "$false"
	}
	script := "$name = " + psQuote(lnkName(sc.Name)) + "\n$exe = " + psQuote(exe) +
		"\n$lnkArgs = " + psQuote("run "+sc.ID) + "\n$ico = " + psQuote(ico) +
		"\n$desc = " + psQuote("Declic : "+sc.Name) + "\n$desk = " + b(desktop) + "\n$start = " + b(startMenu) + "\n" + lnkScript
	out, err := p.runPS(script, 60*time.Second)
	var files []string
	for _, line := range strings.Split(out, "\n") {
		if f := strings.TrimSpace(strings.TrimPrefix(line, "LNK:")); strings.HasPrefix(line, "LNK:") && f != "" {
			files = append(files, f)
		}
	}
	if err != nil {
		return files, fmt.Errorf("création du raccourci Windows impossible : %v", err)
	}
	return files, nil
}

func (p *winPlatform) RemoveIcon(sc *Shortcut) {
	for _, f := range sc.Installed {
		if strings.EqualFold(filepath.Ext(f), ".lnk") {
			_ = os.Remove(f)
			_ = os.Remove(newBrandPath(f)) // dossier du menu Démarrer renommé (0.33)
		}
	}
	matches, _ := filepath.Glob(filepath.Join(dataDir(), "icons", sc.ID+"-*.ico"))
	for _, m := range matches {
		_ = os.Remove(m)
	}
}

// ensureAppShortcut crée l'entrée « Declic » du menu Démarrer pour retrouver
// l'appli. Directement par Windows (pas de PowerShell), et seulement si elle
// manque ou pointe ailleurs : rien n'est réécrit à chaque lancement.
func (p *winPlatform) ensureAppShortcut() {
	if storeBuild {
		return // le paquet a sa propre entrée dans le menu Démarrer
	}
	exe, _ := os.Executable()
	progs, err := windows.KnownFolderPath(windows.FOLDERID_Programs, 0)
	if err != nil || exe == "" {
		logf("entrée du menu Démarrer : dossier introuvable (%v)", err)
		return
	}
	migrateStartFolder(progs)
	lnk := filepath.Join(progs, "Declic", "Declic.lnk")
	// Exe déplacé : Windows suit la cible du raccourci, mais pas son icône, qui
	// pointe encore vers l'ancien emplacement (page blanche dans le menu
	// Démarrer). Les deux doivent donc correspondre.
	if t, ico := lnkInfo(lnk); strings.EqualFold(t, exe) && (ico == "" || strings.EqualFold(ico, exe)) {
		return
	}
	err = createShortcut(lnkSpec{Path: lnk, Target: exe, Icon: exe, Dir: filepath.Dir(exe), Description: "Raccourcis pour Windows"})
	if err != nil {
		logf("entrée du menu Démarrer : %v", err)
	}
}

// migrateStartFolder : le dossier « Déclic » du menu Démarrer (avant 0.33)
// devient « Declic ». Les entrées des raccourcis y sont gardées telles quelles ;
// seule l'ancienne entrée de l'appli est retirée (refaite sous le nouveau nom).
func migrateStartFolder(progs string) {
	old, dir := filepath.Join(progs, oldBrand), filepath.Join(progs, appName)
	if _, err := os.Stat(old); err != nil {
		return
	}
	_ = os.Remove(filepath.Join(old, oldBrand+".lnk"))
	if _, err := os.Stat(dir); err != nil {
		if err := os.Rename(old, dir); err != nil {
			logf("menu Démarrer : renommage du dossier impossible (%v)", err)
		}
		return
	}
	entries, _ := os.ReadDir(old)
	for _, e := range entries {
		if _, err := os.Stat(filepath.Join(dir, e.Name())); err == nil {
			continue // même nom déjà présent : on ne remplace rien
		}
		_ = os.Rename(filepath.Join(old, e.Name()), filepath.Join(dir, e.Name()))
	}
	_ = os.Remove(old) // seulement s'il est vide
}

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

// SetAutostart : valeur « Declic » de la clé Run de l'utilisateur, écrite
// directement (sans reg.exe) et seulement si elle change.
func (p *winPlatform) SetAutostart(enabled bool) error {
	if storeBuild {
		return nil // déclaré dans le paquet ; réglable dans Paramètres › Applications › Démarrage
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !enabled {
		if err := k.DeleteValue("Declic"); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return err
		}
		return nil
	}
	exe, _ := os.Executable()
	want := `"` + exe + `" --background`
	if cur, _, err := k.GetStringValue("Declic"); err == nil && cur == want {
		return nil
	}
	return k.SetStringValue("Declic", want)
}

func (p *winPlatform) OpenFolder(path string) { _ = shellExecute("open", path, "") }

func (p *winPlatform) HotkeysChanged() {
	if h := trayHwnd(); h != 0 {
		pPostMessageW.Call(h, wmHotkeysReload, 0, 0)
	}
}

func (p *winPlatform) HotkeyErrors() map[string]string {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := map[string]string{}
	for k, v := range p.hkErrors {
		out[k] = v
	}
	return out
}

func showFatal(msg string) { messageBox(appName, T(msg), 0x10) }
