//go:build windows

package main

import (
	"context"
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
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	ntdll = syscall.NewLazyDLL("ntdll.dll")

	pSHFileOperationW         = shell32.NewProc("SHFileOperationW")
	pSHEmptyRecycleBinW       = shell32.NewProc("SHEmptyRecycleBinW")
	pSHChangeNotify           = shell32.NewProc("SHChangeNotify")
	pSystemParametersInfoW    = user32.NewProc("SystemParametersInfoW")
	pSendMessageTimeoutW      = user32.NewProc("SendMessageTimeoutW")
	pGetForegroundWindow      = user32.NewProc("GetForegroundWindow")
	pGetWindow                = user32.NewProc("GetWindow")
	pGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	pGetWindowTextW           = user32.NewProc("GetWindowTextW")
	pGetWindowTextLengthW     = user32.NewProc("GetWindowTextLengthW")
	pIsWindowVisible          = user32.NewProc("IsWindowVisible")
	pEnumChildWindows         = user32.NewProc("EnumChildWindows")
	pIsZoomed                 = user32.NewProc("IsZoomed")
	pGetWindowLongPtrW        = user32.NewProc("GetWindowLongPtrW")
	pSetWindowLongPtrW        = user32.NewProc("SetWindowLongPtrW")
	pSetWindowPos             = user32.NewProc("SetWindowPos")
	pEnumWindows              = user32.NewProc("EnumWindows")
	pGetClassNameW            = user32.NewProc("GetClassNameW")
	pBringWindowToTop         = user32.NewProc("BringWindowToTop")
	pOpenProcess              = kernel32.NewProc("OpenProcess")
	pCloseHandle              = kernel32.NewProc("CloseHandle")
	pQueryFullProcessImageW   = kernel32.NewProc("QueryFullProcessImageNameW")
	pGetSystemPowerStatus     = kernel32.NewProc("GetSystemPowerStatus")
	pGlobalMemoryStatusEx     = kernel32.NewProc("GlobalMemoryStatusEx")
	pGetSystemTimes           = kernel32.NewProc("GetSystemTimes")
	pGetDiskFreeSpaceExW      = kernel32.NewProc("GetDiskFreeSpaceExW")
	pGetTickCount64           = kernel32.NewProc("GetTickCount64")
	pRtlGetVersion            = ntdll.NewProc("RtlGetVersion")
)

func (p *winPlatform) OpenAdmin(target, args string) error {
	return shellExecute("runas", expandWinEnv(strings.Trim(strings.TrimSpace(target), `"`)), args)
}

// ---------------------------------------------------------------------------
// Corbeille

type shFileOpStruct struct {
	hwnd                  uintptr
	wFunc                 uint32
	pFrom                 *uint16
	pTo                   *uint16
	fFlags                uint16
	fAnyOperationsAborted int32
	hNameMappings         uintptr
	lpszProgressTitle     *uint16
}

func (p *winPlatform) Trash(paths []string) error {
	var buf []uint16
	for _, x := range paths {
		abs, err := filepath.Abs(x)
		if err != nil {
			return err
		}
		u, _ := syscall.UTF16FromString(abs)
		buf = append(buf, u...) // chaque chemin se termine par un zéro
	}
	buf = append(buf, 0) // double zéro final
	op := shFileOpStruct{
		wFunc: 3, // FO_DELETE
		pFrom: &buf[0],
		// FOF_ALLOWUNDO | FOF_NOCONFIRMATION | FOF_SILENT | FOF_NOERRORUI | FOF_WANTNUKEWARNING
		fFlags: 0x40 | 0x10 | 0x4 | 0x400 | 0x4000,
	}
	r, _, _ := pSHFileOperationW.Call(uintptr(unsafe.Pointer(&op)))
	if r != 0 {
		return fmt.Errorf("mise à la Corbeille impossible (code %d)", r)
	}
	if op.fAnyOperationsAborted != 0 {
		return errors.New("mise à la Corbeille annulée")
	}
	return nil
}

func (p *winPlatform) EmptyTrash() error {
	r, _, _ := pSHEmptyRecycleBinW.Call(0, 0, 7) // sans confirmation, ni barre, ni son
	if r != 0 && uint32(r) != 0x8000FFFF {       // E_UNEXPECTED : déjà vide
		return fmt.Errorf("impossible de vider la Corbeille (code 0x%X)", uint32(r))
	}
	return nil
}

func (p *winPlatform) Reveal(path string) {
	cmd := exec.Command("explorer.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `explorer.exe /select,"` + path + `"`}
	_ = cmd.Start()
}

// ---------------------------------------------------------------------------
// Dialogues

var (
	pEnumThreadWindows = user32.NewProc("EnumThreadWindows")
	closeWindowCB      = syscall.NewCallback(func(h, _ uintptr) uintptr {
		pPostMessageW.Call(h, 0x0010, 0, 0) // WM_CLOSE
		return 1
	})
)

// Alert : la fenêtre se ferme seule si le raccourci est arrêté.
func (p *winPlatform) Alert(ctx context.Context, title, text string) error {
	if title == "" {
		title = appName
	}
	if strings.TrimSpace(text) == "" {
		text = "(vide)"
	}
	runtime.LockOSThread() // la fenêtre appartient à ce fil : c'est ainsi qu'on la retrouve
	defer runtime.UnlockOSThread()
	tid := windows.GetCurrentThreadId()
	closed := make(chan struct{})
	watched := make(chan struct{})
	go func() {
		defer close(watched)
		select {
		case <-closed:
			return
		case <-ctx.Done():
		}
		for { // la fenêtre peut être encore en train de s'ouvrir
			pEnumThreadWindows.Call(uintptr(tid), closeWindowCB, 0)
			select {
			case <-closed:
				return
			case <-time.After(100 * time.Millisecond):
			}
		}
	}()
	// MB_OK | MB_ICONINFORMATION | MB_SETFOREGROUND | MB_TOPMOST
	pMessageBoxW.Call(0, ptr(utf16p(text)), ptr(utf16p(title)), 0x40|0x10000|0x40000)
	close(closed)
	<-watched // plus rien ne vise ce fil quand il est rendu
	return ctx.Err()
}

var fileFilters = map[string]string{
	"images": "Images|*.png;*.jpg;*.jpeg;*.gif;*.bmp;*.webp;*.heic",
	"docs":   "Documents|*.pdf;*.doc;*.docx;*.odt;*.rtf;*.txt;*.xls;*.xlsx;*.ods;*.csv;*.ppt;*.pptx",
	"video":  "Vidéos|*.mp4;*.mov;*.mkv;*.avi;*.webm",
	"audio":  "Audio|*.mp3;*.wav;*.flac;*.m4a;*.ogg;*.aac",
}

const chooseFileScript = `
Add-Type -AssemblyName System.Windows.Forms
[System.Windows.Forms.Application]::EnableVisualStyles()
$owner = New-Object System.Windows.Forms.Form
$owner.TopMost = $true; $owner.ShowInTaskbar = $false; $owner.WindowState = 'Minimized'; $owner.Show(); $owner.Hide()
if ($mode -eq 'folder') {
  $d = New-Object System.Windows.Forms.FolderBrowserDialog
  $d.Description = $prompt; $d.ShowNewFolderButton = $true
  if ($d.ShowDialog($owner) -eq 'OK') { [Console]::Out.Write('OK:' + $d.SelectedPath) } else { [Console]::Out.Write('CANCEL') }
} else {
  $d = New-Object System.Windows.Forms.OpenFileDialog
  $d.Title = $prompt; $d.Multiselect = ($mode -eq 'files'); $d.Filter = $filter
  if ($d.ShowDialog($owner) -eq 'OK') { [Console]::Out.Write('OK:' + ($d.FileNames -join "` + "`" + `n")) } else { [Console]::Out.Write('CANCEL') }
}
`

func (p *winPlatform) ChooseFile(ctx context.Context, prompt, mode, filter string) ([]string, bool, error) {
	f := "Tous les fichiers|*.*"
	if v, ok := fileFilters[filter]; ok {
		f = v + "|Tous les fichiers|*.*"
	}
	script := "$prompt = " + psQuote(prompt) + "\n$mode = " + psQuote(mode) + "\n$filter = " + psQuote(f) + "\n" + chooseFileScript
	out, err := p.runPSContext(ctx, script, 30*time.Minute)
	if err != nil {
		return nil, false, err
	}
	if !strings.HasPrefix(out, "OK:") {
		return nil, false, nil
	}
	var paths []string
	for _, l := range strings.Split(strings.TrimPrefix(out, "OK:"), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			paths = append(paths, l)
		}
	}
	return paths, len(paths) > 0, nil
}

const speakScript = `
Add-Type -AssemblyName System.Speech
$s = New-Object System.Speech.Synthesis.SpeechSynthesizer
$v = $s.GetInstalledVoices() | Where-Object { $_.Enabled -and $_.VoiceInfo.Culture.Name -like 'fr*' } | Select-Object -First 1
if ($v) { $s.SelectVoice($v.VoiceInfo.Name) }
$s.Speak($text)
`

func (p *winPlatform) Speak(ctx context.Context, text string) error {
	_, err := p.runPSContext(ctx, "$text = "+psQuote(text)+"\n"+speakScript, 15*time.Minute)
	return err
}

// ---------------------------------------------------------------------------
// Volume (API audio de Windows, via PowerShell)

const volumeScript = `
Add-Type -TypeDefinition @'
using System.Runtime.InteropServices;
[Guid("5CDF2C82-841E-4546-9722-0CF74078229A"), InterfaceType(ComInterfaceType.InterfaceIsIUnknown)]
interface IAudioEndpointVolume {
  int f(); int g(); int h(); int i();
  int SetMasterVolumeLevelScalar(float fLevel, System.Guid pguidEventContext);
  int j();
  int GetMasterVolumeLevelScalar(out float pfLevel);
  int k(); int l(); int m(); int n();
  int SetMute([MarshalAs(UnmanagedType.Bool)] bool bMute, System.Guid pguidEventContext);
  int GetMute(out bool pbMute);
}
[Guid("D666063F-1587-4E43-81F1-B948E807363F"), InterfaceType(ComInterfaceType.InterfaceIsIUnknown)]
interface IMMDevice { int Activate(ref System.Guid id, int clsCtx, int activationParams, out IAudioEndpointVolume aev); }
[Guid("A95664D2-9614-4F35-A746-DE8DB63617E6"), InterfaceType(ComInterfaceType.InterfaceIsIUnknown)]
interface IMMDeviceEnumerator { int f(); int GetDefaultAudioEndpoint(int dataFlow, int role, out IMMDevice endpoint); }
[ComImport, Guid("BCDE0395-E52F-467C-8E3D-C4579291692E")] class MMDeviceEnumeratorComObject { }
public class DeclicAudio {
  static IAudioEndpointVolume Vol() {
    var en = new MMDeviceEnumeratorComObject() as IMMDeviceEnumerator;
    IMMDevice dev = null;
    Marshal.ThrowExceptionForHR(en.GetDefaultAudioEndpoint(0, 1, out dev));
    IAudioEndpointVolume v = null;
    var id = typeof(IAudioEndpointVolume).GUID;
    Marshal.ThrowExceptionForHR(dev.Activate(ref id, 23, 0, out v));
    return v;
  }
  public static void Level(float x) { Marshal.ThrowExceptionForHR(Vol().SetMasterVolumeLevelScalar(x, System.Guid.Empty)); }
  public static void Mute(bool m) { Marshal.ThrowExceptionForHR(Vol().SetMute(m, System.Guid.Empty)); }
  public static bool Muted() { bool m; Marshal.ThrowExceptionForHR(Vol().GetMute(out m)); return m; }
}
'@
switch ($mode) {
  'set'         { [DeclicAudio]::Mute($false); [DeclicAudio]::Level([float]$level / 100) }
  'mute_on'     { [DeclicAudio]::Mute($true) }
  'mute_off'    { [DeclicAudio]::Mute($false) }
  'mute_toggle' { [DeclicAudio]::Mute(-not [DeclicAudio]::Muted()) }
}
`

func (p *winPlatform) SetVolume(mode string, level int) error {
	// Couper / rétablir : directement par Windows (instantané).
	switch mode {
	case "mute_on", "mute_off":
		return p.SetAudioMuted(false, mode == "mute_on")
	case "mute_toggle":
		m, err := p.AudioMuted(false)
		if err == nil {
			return p.SetAudioMuted(false, !m)
		}
	}
	if level < 0 {
		level = 0
	}
	if level > 100 {
		level = 100
	}
	_, err := p.runPS(fmt.Sprintf("$mode = %s\n$level = %d\n%s", psQuote(mode), level, volumeScript), 60*time.Second)
	if err != nil {
		return fmt.Errorf("réglage du volume impossible : %v", err)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Thème, fond d'écran

func broadcastSetting(area string) {
	// HWND_BROADCAST, WM_SETTINGCHANGE, SMTO_ABORTIFHUNG
	pSendMessageTimeoutW.Call(0xFFFF, 0x1A, 0, ptr(utf16p(area)), 2, 1000, 0)
}

func (p *winPlatform) SetTheme(mode string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("réglages du thème inaccessibles : %v", err)
	}
	defer k.Close()
	light := uint32(1)
	switch mode {
	case "dark":
		light = 0
	case "toggle":
		cur, _, err := k.GetIntegerValue("AppsUseLightTheme")
		if err == nil && cur == 1 {
			light = 0
		}
	}
	if err := k.SetDWordValue("AppsUseLightTheme", light); err != nil {
		return err
	}
	_ = k.SetDWordValue("SystemUsesLightTheme", light)
	broadcastSetting("ImmersiveColorSet")
	return nil
}

func (p *winPlatform) SetWallpaper(path string) error {
	abs, _ := filepath.Abs(path)
	// SPI_SETDESKWALLPAPER, SPIF_UPDATEINIFILE | SPIF_SENDCHANGE
	if r, _, err := pSystemParametersInfoW.Call(0x14, 0, ptr(utf16p(abs)), 3); r == 0 {
		return fmt.Errorf("fond d'écran refusé par Windows : %v", err)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Fenêtres

func windowProcessPath(h uintptr) string {
	var pid uint32
	pGetWindowThreadProcessId.Call(h, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return ""
	}
	hp, _, _ := pOpenProcess.Call(0x1000, 0, uintptr(pid)) // PROCESS_QUERY_LIMITED_INFORMATION
	if hp == 0 {
		return ""
	}
	defer pCloseHandle.Call(hp)
	buf := make([]uint16, 1024)
	n := uint32(len(buf))
	if r, _, _ := pQueryFullProcessImageW.Call(hp, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n))); r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

func windowText(h uintptr) string {
	n, _, _ := pGetWindowTextLengthW.Call(h)
	if n == 0 {
		return ""
	}
	buf := make([]uint16, n+1)
	pGetWindowTextW.Call(h, uintptr(unsafe.Pointer(&buf[0])), n+1)
	return syscall.UTF16ToString(buf)
}

func windowClass(h uintptr) string {
	buf := make([]uint16, 256)
	pGetClassNameW.Call(h, uintptr(unsafe.Pointer(&buf[0])), 256)
	return syscall.UTF16ToString(buf)
}

// targetWindow : la fenêtre active, en ignorant celles de Declic (lanceur,
// éditeur) pour viser l'appli sur laquelle l'utilisateur travaillait.
func targetWindow() uintptr {
	exe, _ := os.Executable()
	h, _, _ := pGetForegroundWindow.Call()
	for i := 0; h != 0 && i < 200; i++ {
		vis, _, _ := pIsWindowVisible.Call(h)
		ex, _, _ := pGetWindowLongPtrW.Call(h, uintptr(^uintptr(19))) // GWL_EXSTYLE = -20
		cls := windowClass(h)
		own := strings.EqualFold(windowProcessPath(h), exe)
		if vis != 0 && ex&0x80 == 0 && !own && windowText(h) != "" && cls != "Shell_TrayWnd" && cls != "Progman" && cls != "WorkerW" {
			return h
		}
		h, _, _ = pGetWindow.Call(h, 2) // GW_HWNDNEXT
	}
	return 0
}

var enumMu sync.Mutex // enumTarget et enumResult sont partagés

// hasVisibleWindow : l'appli a-t-elle encore une fenêtre visible ?
func hasVisibleWindow(proc string) bool {
	enumMu.Lock()
	defer enumMu.Unlock()
	enumTarget, enumResult = proc, 0
	pEnumWindows.Call(enumCallback, 0)
	return enumResult != 0
}

// CloseApp ferme une appli comme le bouton × (elle peut demander
// d'enregistrer). Si elle tourne encore sans fenêtre (partie dans la zone de
// notification, comme Discord ou Steam), elle est fermée pour de bon.
func (p *winPlatform) CloseApp(process string) error {
	name := normProc(process)
	if name == "" {
		return errors.New("appli à indiquer")
	}
	// Demande polie, comme le × : WM_CLOSE à ses fenêtres (sans lancer de
	// programme système).
	for _, h := range visibleWindowsOf(name) {
		pPostMessageW.Call(h, 0x0010, 0, 0) // WM_CLOSE
	}
	for i := 0; i < 12; i++ {
		time.Sleep(250 * time.Millisecond)
		if names, err := processNamesNow(); err == nil && !names[name] {
			return nil
		}
	}
	if hasVisibleWindow(name) {
		return fmt.Errorf(T("%s attend une réponse avant de se fermer (enregistrer ?)"), strings.TrimSuffix(process, ".exe"))
	}
	return p.KillProcess(name)
}

var enumResult uintptr
var enumTarget string
var enumAll []uintptr

// visibleWindowsOf : les fenêtres visibles et titrées d'une appli.
func visibleWindowsOf(proc string) []uintptr {
	enumMu.Lock()
	defer enumMu.Unlock()
	enumTarget, enumAll = proc, nil
	pEnumWindows.Call(enumAllCallback, 0)
	out := enumAll
	enumAll = nil
	return out
}

var enumAllCallback = syscall.NewCallback(func(h, _ uintptr) uintptr {
	if vis, _, _ := pIsWindowVisible.Call(h); vis == 0 || windowText(h) == "" {
		return 1
	}
	if strings.EqualFold(filepath.Base(windowProcessPath(h)), enumTarget) && len(enumAll) < 64 {
		enumAll = append(enumAll, h)
	}
	return 1
})

var enumCallback = syscall.NewCallback(func(h, _ uintptr) uintptr {
	if vis, _, _ := pIsWindowVisible.Call(h); vis == 0 || windowText(h) == "" {
		return 1
	}
	if strings.EqualFold(filepath.Base(windowProcessPath(h)), enumTarget) {
		enumResult = h
		return 0
	}
	return 1
})

// forceForeground met une fenêtre au premier plan, sans appui simulé sur
// Alt (qui, dans les navigateurs, sélectionne le bouton du menu).
func forceForeground(h uintptr) { focusWindow(h) }

func (p *winPlatform) WindowOp(op, process string) (string, error) {
	if op == "minimize_all" {
		return "", p.SendKeys("win+d")
	}
	if op == "focus_app" {
		name := normProc(process)
		if name == "" {
			return "", errors.New("appli à indiquer (ex. notepad, chrome)")
		}
		enumMu.Lock()
		enumTarget, enumResult = name, 0
		pEnumWindows.Call(enumCallback, 0)
		h := enumResult
		enumMu.Unlock()
		if h == 0 {
			return "", fmt.Errorf("aucune fenêtre ouverte pour %s", name)
		}
		forceForeground(h)
		return "", nil
	}
	h := targetWindow()
	if h == 0 {
		return "", errors.New("aucune fenêtre active")
	}
	switch op {
	case "close_active":
		pPostMessageW.Call(h, 0x10, 0, 0) // WM_CLOSE
	case "minimize_active":
		pShowWindow.Call(h, 6)
	case "maximize_active":
		if z, _, _ := pIsZoomed.Call(h); z != 0 {
			pShowWindow.Call(h, 9)
		} else {
			pShowWindow.Call(h, 3)
		}
	case "topmost_toggle":
		ex, _, _ := pGetWindowLongPtrW.Call(h, uintptr(^uintptr(19)))
		after := ^uintptr(0) // HWND_TOPMOST (-1)
		if ex&0x8 != 0 {
			after = ^uintptr(1) // HWND_NOTOPMOST (-2)
		}
		pSetWindowPos.Call(h, after, 0, 0, 0, 0, 0x1|0x2|0x10) // NOSIZE | NOMOVE | NOACTIVATE
	case "active_app":
		return filepath.Base(windowProcessPath(h)), nil
	case "active_title":
		return windowText(h), nil
	default:
		return "", fmt.Errorf("action inconnue « %s »", op)
	}
	return "", nil
}

// ---------------------------------------------------------------------------
// Infos système

type systemPowerStatus struct {
	ACLineStatus, BatteryFlag, BatteryLifePercent, SystemStatusFlag byte
	BatteryLifeTime, BatteryFullLifeTime                            uint32
}

type memoryStatusEx struct {
	Length, MemoryLoad                                 uint32
	TotalPhys, AvailPhys, TotalPageFile, AvailPageFile uint64
	TotalVirtual, AvailVirtual, AvailExtendedVirtual   uint64
}

type osVersionInfo struct {
	Size, Major, Minor, Build, Platform uint32
	CSDVersion                          [128]uint16
}

func fileTime(ft [2]uint32) uint64 { return uint64(ft[1])<<32 | uint64(ft[0]) }

func (p *winPlatform) SysInfo(what string) (string, error) {
	switch what {
	case "battery", "charging":
		var s systemPowerStatus
		if r, _, _ := pGetSystemPowerStatus.Call(uintptr(unsafe.Pointer(&s))); r == 0 {
			return "", errors.New("état de la batterie indisponible")
		}
		if what == "charging" {
			if s.ACLineStatus == 1 {
				return "oui", nil
			}
			return "non", nil
		}
		if s.BatteryLifePercent == 255 || s.BatteryFlag&128 != 0 {
			return "", errors.New("pas de batterie sur ce PC")
		}
		return fmt.Sprint(s.BatteryLifePercent), nil
	case "ram":
		var m memoryStatusEx
		m.Length = uint32(unsafe.Sizeof(m))
		pGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&m)))
		return fmt.Sprint(m.MemoryLoad), nil
	case "cpu":
		var i1, k1, u1, i2, k2, u2 [2]uint32
		pGetSystemTimes.Call(uintptr(unsafe.Pointer(&i1)), uintptr(unsafe.Pointer(&k1)), uintptr(unsafe.Pointer(&u1)))
		time.Sleep(500 * time.Millisecond)
		pGetSystemTimes.Call(uintptr(unsafe.Pointer(&i2)), uintptr(unsafe.Pointer(&k2)), uintptr(unsafe.Pointer(&u2)))
		idle := fileTime(i2) - fileTime(i1)
		total := (fileTime(k2) - fileTime(k1)) + (fileTime(u2) - fileTime(u1))
		if total == 0 {
			return "0", nil
		}
		return fmt.Sprint(int(100 - idle*100/total)), nil
	case "disk_free":
		var free, total, totalFree uint64
		if r, _, err := pGetDiskFreeSpaceExW.Call(ptr(utf16p(`C:\`)), uintptr(unsafe.Pointer(&free)), uintptr(unsafe.Pointer(&total)), uintptr(unsafe.Pointer(&totalFree))); r == 0 {
			return "", err
		}
		return humanSize(int64(free)), nil
	case "uptime":
		ms, _, _ := pGetTickCount64.Call()
		d := time.Duration(ms) * time.Millisecond
		days := int(d.Hours()) / 24
		if days > 0 {
			return fmt.Sprintf("%d j %d h", days, int(d.Hours())%24), nil
		}
		return fmt.Sprintf("%d h %02d min", int(d.Hours()), int(d.Minutes())%60), nil
	case "os":
		var v osVersionInfo
		v.Size = uint32(unsafe.Sizeof(v))
		pRtlGetVersion.Call(uintptr(unsafe.Pointer(&v)))
		name := "Windows 10"
		if v.Build >= 22000 {
			name = "Windows 11"
		}
		return fmt.Sprintf("%s (version %d.%d, build %d)", name, v.Major, v.Minor, v.Build), nil
	}
	return "", fmt.Errorf("information inconnue « %s »", what)
}

// ---------------------------------------------------------------------------
// Fichiers .declic : double-clic pour importer

func (p *winPlatform) RegisterFileType() error {
	if storeBuild {
		return nil // déclaré dans le paquet (AppxManifest)
	}
	exe := launchExe()
	set := func(path, name, value string) error {
		k, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Classes\`+path, registry.SET_VALUE)
		if err != nil {
			return err
		}
		defer k.Close()
		return k.SetStringValue(name, value)
	}
	cmd := `"` + exe + `" import "%1"`
	if k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Classes\Declic.Raccourci\shell\open\command`, registry.QUERY_VALUE); err == nil {
		cur, _, _ := k.GetStringValue("")
		k.Close()
		if cur == cmd {
			return nil // déjà à jour
		}
	}
	for _, kv := range [][3]string{
		{".declic", "", "Declic.Raccourci"},
		{"Declic.Raccourci", "", "Raccourci Declic"},
		{`Declic.Raccourci\DefaultIcon`, "", appIconFile() + ",0"},
		{`Declic.Raccourci\shell\open\command`, "", cmd},
	} {
		if err := set(kv[0], kv[1], kv[2]); err != nil {
			return err
		}
	}
	pSHChangeNotify.Call(0x08000000, 0, 0, 0) // SHCNE_ASSOCCHANGED
	return nil
}

// ---------------------------------------------------------------------------
// Anciennes versions encore lancées (démarrage automatique vers un ancien
// Declic.exe) : la nouvelle version les ferme pour prendre la main.

func (p *winPlatform) StopOtherInstances() []string {
	snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer syscall.CloseHandle(snap)
	self := uint32(os.Getpid())
	var stopped []string
	var e syscall.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = syscall.Process32First(snap, &e); err == nil; err = syscall.Process32Next(snap, &e) {
		name := strings.ToLower(syscall.UTF16ToString(e.ExeFile[:]))
		if e.ProcessID == self || !strings.HasSuffix(name, ".exe") || !strings.Contains(name, "declic") {
			continue
		}
		const access = 0x1000 | 0x0001 | 0x00100000 // requête, arrêt, attente
		h, err := syscall.OpenProcess(access, false, e.ProcessID)
		if err != nil {
			continue
		}
		buf := make([]uint16, 1024)
		n := uint32(len(buf))
		path := name
		if r, _, _ := pQueryFullProcessImageW.Call(uintptr(h), 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n))); r != 0 {
			path = syscall.UTF16ToString(buf[:n])
		}
		if syscall.TerminateProcess(h, 0) == nil {
			_, _ = syscall.WaitForSingleObject(h, 3000)
			stopped = append(stopped, path)
		}
		syscall.CloseHandle(h)
	}
	return stopped
}
