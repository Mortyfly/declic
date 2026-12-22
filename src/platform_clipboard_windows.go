//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	gdi32 = syscall.NewLazyDLL("gdi32.dll")
	ole32 = syscall.NewLazyDLL("ole32.dll")

	pGetClipboardSequenceNumber = user32.NewProc("GetClipboardSequenceNumber")
	pRegisterClipboardFormatW   = user32.NewProc("RegisterClipboardFormatW")
	pGetDC                      = user32.NewProc("GetDC")
	pReleaseDC                  = user32.NewProc("ReleaseDC")
	pCreateCompatibleDC         = gdi32.NewProc("CreateCompatibleDC")
	pCreateCompatibleBitmap     = gdi32.NewProc("CreateCompatibleBitmap")
	pSelectObject               = gdi32.NewProc("SelectObject")
	pBitBlt                     = gdi32.NewProc("BitBlt")
	pGetDIBits                  = gdi32.NewProc("GetDIBits")
	pDeleteObject               = gdi32.NewProc("DeleteObject")
	pDeleteDC                   = gdi32.NewProc("DeleteDC")
	pSHGetKnownFolderPath       = shell32.NewProc("SHGetKnownFolderPath")
	pCoTaskMemFree              = ole32.NewProc("CoTaskMemFree")
	pLstrlenW                   = kernel32.NewProc("lstrlenW")
)

const (
	cfDIB            = 8
	srcCopy          = 0x00CC0020
	captureBlt       = 0x40000000
	smXVirtualScreen = 76
	smYVirtualScreen = 77
	smCxVirtualScr   = 78
	smCyVirtualScr   = 79
)

// ---------------------------------------------------------------------------
// Processus

// ProcessNames : relevé partagé pendant une seconde (automatisations, boutons
// à états, Steam, Discord le demandent chacun de leur côté). La liste rendue
// ne doit pas être modifiée.
var procCache struct {
	mu    sync.Mutex
	at    time.Time
	names map[string]bool
}

func (p *winPlatform) ProcessNames() (map[string]bool, error) {
	procCache.mu.Lock()
	defer procCache.mu.Unlock()
	if procCache.names != nil && time.Since(procCache.at) < time.Second {
		return procCache.names, nil
	}
	m, err := processNamesNow()
	if err != nil {
		return nil, err
	}
	procCache.names, procCache.at = m, time.Now()
	return m, nil
}

func processNamesNow() (map[string]bool, error) {
	snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer syscall.CloseHandle(snap)
	out := map[string]bool{}
	var e syscall.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	if err := syscall.Process32First(snap, &e); err != nil {
		return nil, err
	}
	for {
		name := strings.ToLower(syscall.UTF16ToString(e.ExeFile[:]))
		if name != "" {
			out[name] = true
		}
		if err := syscall.Process32Next(snap, &e); err != nil {
			break
		}
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Presse-papier : numéro de version, contenu confidentiel, images

func (p *winPlatform) ClipboardSeq() uint32 {
	r, _, _ := pGetClipboardSequenceNumber.Call()
	return uint32(r)
}

var (
	fmtOnce                                     sync.Once
	fmtExclude, fmtNoHistory, fmtIgnore, fmtPNG uintptr
)

func clipFormats() {
	fmtOnce.Do(func() {
		reg := func(n string) uintptr { r, _, _ := pRegisterClipboardFormatW.Call(ptr(utf16p(n))); return r }
		fmtExclude = reg("ExcludeClipboardContentFromMonitorProcessing")
		fmtNoHistory = reg("CanIncludeInClipboardHistory")
		fmtIgnore = reg("Clipboard Viewer Ignore")
		fmtPNG = reg("PNG")
	})
}

func (p *winPlatform) ClipboardSensitive() bool {
	clipFormats()
	for _, f := range []uintptr{fmtExclude, fmtNoHistory, fmtIgnore} {
		if f != 0 {
			if r, _, _ := pIsClipboardFormatAvail.Call(f); r != 0 {
				return true
			}
		}
	}
	return false
}

func globalBytes(h uintptr) []byte {
	size, _, _ := pGlobalSize.Call(h)
	src, _, _ := pGlobalLock.Call(h)
	if src == 0 || size == 0 {
		return nil
	}
	defer pGlobalUnlock.Call(h)
	buf := make([]byte, size)
	pRtlMoveMemory.Call(uintptr(unsafe.Pointer(&buf[0])), src, size)
	return buf
}

func (p *winPlatform) ClipboardImagePNG() ([]byte, error) {
	clipFormats()
	closeCb, err := openClipboard()
	if err != nil {
		return nil, err
	}
	defer closeCb()
	if fmtPNG != 0 {
		if r, _, _ := pIsClipboardFormatAvail.Call(fmtPNG); r != 0 {
			if h, _, _ := pGetClipboardData.Call(fmtPNG); h != 0 {
				if b := globalBytes(h); len(b) > 8 {
					return b, nil
				}
			}
		}
	}
	if r, _, _ := pIsClipboardFormatAvail.Call(cfDIB); r == 0 {
		return nil, nil
	}
	h, _, _ := pGetClipboardData.Call(cfDIB)
	if h == 0 {
		return nil, nil
	}
	return dibToPNG(globalBytes(h))
}

func (p *winPlatform) LaunchScreenClip() error {
	if err := shellExecute("open", "ms-screenclip:", ""); err != nil {
		return errors.New("l'outil Capture d'écran de Windows est introuvable")
	}
	return nil
}

// ---------------------------------------------------------------------------
// Capture d'écran (GDI, tous les moniteurs)

type bitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

type bitmapInfo struct {
	Header bitmapInfoHeader
	Colors [4]byte
}

func metric(i uintptr) int32 {
	r, _, _ := pGetSystemMetrics.Call(i)
	return int32(r)
}

func (p *winPlatform) CaptureScreenPNG() ([]byte, error) {
	x, y := metric(smXVirtualScreen), metric(smYVirtualScreen)
	w, h := metric(smCxVirtualScr), metric(smCyVirtualScr)
	if w <= 0 || h <= 0 {
		return nil, errors.New("écran introuvable")
	}
	screen, _, _ := pGetDC.Call(0)
	if screen == 0 {
		return nil, errors.New("capture impossible")
	}
	defer pReleaseDC.Call(0, screen)
	mem, _, _ := pCreateCompatibleDC.Call(screen)
	defer pDeleteDC.Call(mem)
	bmp, _, _ := pCreateCompatibleBitmap.Call(screen, uintptr(w), uintptr(h))
	if bmp == 0 {
		return nil, errors.New("mémoire insuffisante pour la capture")
	}
	defer pDeleteObject.Call(bmp)
	old, _, _ := pSelectObject.Call(mem, bmp)
	r, _, _ := pBitBlt.Call(mem, 0, 0, uintptr(w), uintptr(h), screen, uintptr(x), uintptr(y), srcCopy|captureBlt)
	pSelectObject.Call(mem, old)
	if r == 0 {
		return nil, errors.New("capture refusée par Windows")
	}
	bi := bitmapInfo{Header: bitmapInfoHeader{Width: w, Height: -h, Planes: 1, BitCount: 32}}
	bi.Header.Size = uint32(unsafe.Sizeof(bi.Header))
	px := make([]byte, int(w)*int(h)*4)
	lines, _, _ := pGetDIBits.Call(mem, bmp, 0, uintptr(h), uintptr(unsafe.Pointer(&px[0])), uintptr(unsafe.Pointer(&bi)), 0)
	if lines == 0 {
		return nil, errors.New("lecture de la capture impossible")
	}
	return bgraToPNG(px, int(w), int(h))
}

// ---------------------------------------------------------------------------
// Dossiers connus (tiennent compte de OneDrive et des dossiers déplacés)

var knownFolderIDs = map[string]string{
	"documents": "FDD39AD0-238F-46AF-ADB4-6C85480369C7",
	"pictures":  "33E28130-4E1E-4676-835A-98395C3BC3BB",
	"downloads": "374DE290-123F-4565-9164-39C4925E467B",
	"desktop":   "B4BFCC3A-DB2C-424C-B029-7FE99A87C641",
	"music":     "4BD8D571-6D19-48D3-BE97-422220080E43",
	"videos":    "18989B1D-99B5-455B-841C-AB7C74E4DDFC",
}

var (
	kfMu    sync.Mutex
	kfCache = map[string]string{}
)

func (p *winPlatform) KnownFolder(key string) string {
	kfMu.Lock()
	defer kfMu.Unlock()
	if v, ok := kfCache[key]; ok {
		return v
	}
	id, ok := knownFolderIDs[key]
	if !ok {
		return ""
	}
	g := parseGUID(id)
	var out uintptr
	r, _, _ := pSHGetKnownFolderPath.Call(uintptr(unsafe.Pointer(&g)), 0, 0, uintptr(unsafe.Pointer(&out)))
	if r != 0 || out == 0 {
		return ""
	}
	defer pCoTaskMemFree.Call(out)
	n, _, _ := pLstrlenW.Call(out)
	if n == 0 {
		return ""
	}
	buf := make([]uint16, n)
	pRtlMoveMemory.Call(uintptr(unsafe.Pointer(&buf[0])), out, n*2)
	v := syscall.UTF16ToString(buf)
	kfCache[key] = v
	return v
}

// ---------------------------------------------------------------------------
// OCR (moteur intégré à Windows 10/11, hors ligne)

const ocrScript = `
Add-Type -AssemblyName System.Runtime.WindowsRuntime
$asTaskGeneric = ([System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object { $_.Name -eq 'AsTask' -and $_.GetParameters().Count -eq 1 -and $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation` + "`" + `1' })[0]
function Await($op, [Type]$t) { $task = $asTaskGeneric.MakeGenericMethod($t).Invoke($null, @($op)); $task.Wait(-1) | Out-Null; $task.Result }
$null = [Windows.Storage.StorageFile, Windows.Storage, ContentType = WindowsRuntime]
$null = [Windows.Media.Ocr.OcrEngine, Windows.Foundation, ContentType = WindowsRuntime]
$null = [Windows.Graphics.Imaging.BitmapDecoder, Windows.Graphics, ContentType = WindowsRuntime]
$file = Await ([Windows.Storage.StorageFile]::GetFileFromPathAsync($path)) ([Windows.Storage.StorageFile])
$stream = Await ($file.OpenAsync([Windows.Storage.FileAccessMode]::Read)) ([Windows.Storage.Streams.IRandomAccessStream])
$decoder = Await ([Windows.Graphics.Imaging.BitmapDecoder]::CreateAsync($stream)) ([Windows.Graphics.Imaging.BitmapDecoder])
$bitmap = Await ($decoder.GetSoftwareBitmapAsync()) ([Windows.Graphics.Imaging.SoftwareBitmap])
$engine = [Windows.Media.Ocr.OcrEngine]::TryCreateFromUserProfileLanguages()
if ($engine -eq $null) { [Console]::Error.WriteLine('Aucune langue de reconnaissance de texte installée sur ce PC.'); exit 2 }
$result = Await ($engine.RecognizeAsync($bitmap)) ([Windows.Media.Ocr.OcrResult])
$stream.Dispose()
$lines = @($result.Lines | ForEach-Object { $_.Text })
[Console]::Out.Write(($lines -join "` + "`" + `n"))
`

func (p *winPlatform) OCR(path string) (string, error) {
	out, err := p.runPS("$path = "+psQuote(filepath.FromSlash(path))+"\n"+ocrScript, 90*time.Second)
	if err != nil {
		return "", fmt.Errorf("reconnaissance de texte impossible : %v", err)
	}
	out = strings.TrimSpace(out)
	if out == "" {
		return "", errors.New("aucun texte reconnu dans l'image")
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Choisir dans une liste

const chooseScript = `
Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing
[System.Windows.Forms.Application]::EnableVisualStyles()
$f = New-Object System.Windows.Forms.Form
$f.Text = 'Declic'; $f.ClientSize = New-Object System.Drawing.Size(380, 320)
$f.StartPosition = 'CenterScreen'; $f.TopMost = $true; $f.FormBorderStyle = 'FixedDialog'
$f.MaximizeBox = $false; $f.MinimizeBox = $false; $f.ShowInTaskbar = $true
$f.Font = New-Object System.Drawing.Font('Segoe UI', 10)
$l = New-Object System.Windows.Forms.Label; $l.Text = $prompt; $l.SetBounds(12, 10, 356, 22)
$lb = New-Object System.Windows.Forms.ListBox; $lb.SetBounds(12, 36, 356, 232); $lb.IntegralHeight = $false
foreach ($i in $items) { [void]$lb.Items.Add($i) }
$lb.SelectedIndex = 0
$ok = New-Object System.Windows.Forms.Button; $ok.Text = 'OK'; $ok.SetBounds(206, 280, 78, 30); $ok.DialogResult = 'OK'
$ca = New-Object System.Windows.Forms.Button; $ca.Text = 'Annuler'; $ca.SetBounds(290, 280, 78, 30); $ca.DialogResult = 'Cancel'
$lb.Add_DoubleClick({ $f.DialogResult = [System.Windows.Forms.DialogResult]::OK; $f.Close() })
$f.AcceptButton = $ok; $f.CancelButton = $ca
$f.Controls.AddRange(@($l, $lb, $ok, $ca))
$f.Add_Shown({ $f.Activate(); $lb.Focus() })
if ($f.ShowDialog() -eq [System.Windows.Forms.DialogResult]::OK -and $lb.SelectedItem -ne $null) { [Console]::Out.Write('OK:' + $lb.SelectedItem) } else { [Console]::Out.Write('CANCEL') }
`

func (p *winPlatform) Choose(ctx context.Context, prompt string, items []string) (string, bool, error) {
	q := make([]string, len(items))
	for i, it := range items {
		q[i] = psQuote(it)
	}
	script := "$prompt = " + psQuote(prompt) + "\n$items = @(" + strings.Join(q, ", ") + ")\n" + chooseScript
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
// Clé USB / disque branché (message WM_DEVICECHANGE)

type devBroadcastVolume struct {
	Size     uint32
	DevType  uint32
	Reserved uint32
	UnitMask uint32
	Flags    uint16
	_        uint16
}

func onDeviceArrival(lparam uintptr) {
	if lparam == 0 || trayApp == nil || trayApp.auto == nil {
		return
	}
	var v devBroadcastVolume
	pRtlMoveMemory.Call(uintptr(unsafe.Pointer(&v)), lparam, 12)
	if v.DevType != 2 { // DBT_DEVTYP_VOLUME
		return
	}
	pRtlMoveMemory.Call(uintptr(unsafe.Pointer(&v)), lparam, 18)
	if v.Flags&1 != 0 { // DBTF_MEDIA : CD inséré, pas un périphérique branché
		return
	}
	for i := 0; i < 26; i++ {
		if v.UnitMask&(1<<uint(i)) != 0 {
			drive := string(rune('A'+i)) + `:\`
			go trayApp.auto.Fire("usb", drive, drive)
		}
	}
}

// ---------------------------------------------------------------------------
// Image vers le presse-papier : CF_DIB (compatible partout) + « PNG »
// (garde la transparence dans les applis qui le gèrent).

func setGlobal(format uintptr, data []byte) error {
	h, _, _ := pGlobalAlloc.Call(gmemMoveable, uintptr(len(data)))
	if h == 0 {
		return errors.New("mémoire insuffisante")
	}
	dst, _, _ := pGlobalLock.Call(h)
	if dst == 0 {
		pGlobalFree.Call(h)
		return errors.New("impossible d'écrire dans le presse-papier")
	}
	pRtlMoveMemory.Call(dst, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)))
	pGlobalUnlock.Call(h)
	if r, _, _ := pSetClipboardData.Call(format, h); r == 0 {
		pGlobalFree.Call(h)
		return errors.New("impossible d'écrire dans le presse-papier")
	}
	return nil
}

func (p *winPlatform) ClipboardSetImagePNG(png []byte) error {
	img, _, err := decodeImage(png)
	if err != nil {
		return err
	}
	dib := imageToDIB(img)
	clipFormats()
	closeCb, err := openClipboard()
	if err != nil {
		return err
	}
	defer closeCb()
	pEmptyClipboard.Call()
	if err := setGlobal(cfDIB, dib); err != nil {
		return err
	}
	if fmtPNG != 0 {
		_ = setGlobal(fmtPNG, png)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Menu « Envoyer vers » de l'Explorateur

// Nom de l'entrée (suit la langue) ; les anciens noms sont retirés.
func sendToName() string { return T("Téléphone (Declic)") + ".lnk" }

var sendToOldNames = []string{"iPhone (Declic).lnk", "Téléphone (Declic).lnk", "Phone (Declic).lnk",
	"iPhone (Déclic).lnk", "Téléphone (Déclic).lnk", "Phone (Déclic).lnk"} // avant 0.33 : « Déclic »

// Deuxième entrée : partager avec un appareil du réseau local.
func sendToShareName() string { return T("Appareil du réseau (Declic)") + ".lnk" }

var sendToShareOldNames = []string{"Appareil du réseau (Declic).lnk", "Network device (Declic).lnk",
	"Appareil du réseau (Déclic).lnk", "Network device (Déclic).lnk"}

func (p *winPlatform) sendToPath() string {
	g := parseGUID("8983036C-27C0-404B-8F08-102D10DCFD74") // FOLDERID_SendTo
	var out uintptr
	r, _, _ := pSHGetKnownFolderPath.Call(uintptr(unsafe.Pointer(&g)), 0, 0, uintptr(unsafe.Pointer(&out)))
	if r != 0 || out == 0 {
		return ""
	}
	defer pCoTaskMemFree.Call(out)
	n, _, _ := pLstrlenW.Call(out)
	buf := make([]uint16, n)
	if n > 0 {
		pRtlMoveMemory.Call(uintptr(unsafe.Pointer(&buf[0])), out, n*2)
	}
	return syscall.UTF16ToString(buf)
}

func (p *winPlatform) SetSendTo(enabled bool) error {
	if storeBuild {
		return nil // version Store : dossier isolé par Windows, l'entrée serait invisible
	}
	dir := p.sendToPath()
	if dir == "" {
		return errors.New("dossier « Envoyer vers » introuvable")
	}
	lnk := dir + `\` + sendToName()
	for _, old := range sendToOldNames {
		if p := dir + `\` + old; p != lnk || !enabled {
			_ = os.Remove(p)
		}
	}
	share := dir + `\` + sendToShareName()
	for _, old := range sendToShareOldNames {
		if p := dir + `\` + old; p != share || !enabled {
			_ = os.Remove(p)
		}
	}
	if !enabled {
		return nil
	}
	_ = os.MkdirAll(dir, 0o755)
	exe, icon := launchExe(), appIconFile()
	if err := createShortcut(lnkSpec{Path: share, Target: exe, Args: "share", Icon: icon, Dir: filepath.Dir(exe), Description: T("Partager avec un appareil du réseau local")}); err != nil {
		logf("envoyer vers : entrée « appareil du réseau » non créée (%v)", err)
	}
	err := createShortcut(lnkSpec{Path: lnk, Target: exe, Args: "send", Icon: icon, Dir: filepath.Dir(exe), Description: T("Envoyer au téléphone avec Declic")})
	if err != nil {
		// Repli : PowerShell, comme avant.
		logf("envoyer vers : création directe impossible (%v), essai avec PowerShell", err)
		script := "$ws = New-Object -ComObject WScript.Shell\n$l = $ws.CreateShortcut(" + psQuote(lnk) + ")\n" +
			"$l.TargetPath = " + psQuote(exe) + "\n$l.Arguments = 'send'\n$l.IconLocation = " + psQuote(icon+",0") +
			"\n$l.Description = " + psQuote(T("Envoyer au téléphone avec Declic")) + "\n$l.Save()\n"
		if _, err2 := p.runPS(script, 60*time.Second); err2 != nil {
			return fmt.Errorf("création du raccourci Envoyer vers : %v ; %v", err, err2)
		}
	}
	if _, err := os.Stat(lnk); err != nil {
		return fmt.Errorf("le raccourci Envoyer vers n'a pas été créé (%s)", lnk)
	}
	return nil
}

// SendToOK : l'entrée « Envoyer vers » existe bien.
func (p *winPlatform) SendToOK() bool {
	if storeBuild {
		return true // sans objet dans la version Store
	}
	dir := p.sendToPath()
	if dir == "" {
		return false
	}
	_, err := os.Stat(dir + `\` + sendToName())
	return err == nil
}

// ---------------------------------------------------------------------------
// Fichiers copiés dans l'Explorateur (CF_HDROP)

func (p *winPlatform) ClipboardFiles() ([]string, error) {
	closeCb, err := openClipboard()
	if err != nil {
		return nil, err
	}
	defer closeCb()
	if r, _, _ := pIsClipboardFormatAvail.Call(cfHDrop); r == 0 {
		return nil, nil
	}
	h, _, _ := pGetClipboardData.Call(cfHDrop)
	if h == 0 {
		return nil, nil
	}
	return parseDropFiles(globalBytes(h)), nil
}

func (p *winPlatform) ClipboardSetFiles(paths []string) error {
	closeCb, err := openClipboard()
	if err != nil {
		return err
	}
	defer closeCb()
	pEmptyClipboard.Call()
	if err := setGlobal(cfHDrop, buildDropFiles(paths)); err != nil {
		return err
	}
	// « Copier » et non « Couper » quand on colle dans l'Explorateur.
	if f, _, _ := pRegisterClipboardFormatW.Call(ptr(utf16p("Preferred DropEffect"))); f != 0 {
		_ = setGlobal(f, []byte{1, 0, 0, 0})
	}
	return nil
}
