//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Rendu des pages PDF par le moteur intégré à Windows (Windows.Data.Pdf),
// puis éventuellement la reconnaissance de texte (Windows.Media.Ocr).
const pdfScript = `
Add-Type -AssemblyName System.Runtime.WindowsRuntime
$all = [System.WindowsRuntimeSystemExtensions].GetMethods()
$asTaskOp = ($all | Where-Object { $_.Name -eq 'AsTask' -and $_.GetParameters().Count -eq 1 -and $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation` + "`" + `1' })[0]
$asTaskAct = ($all | Where-Object { $_.Name -eq 'AsTask' -and $_.GetParameters().Count -eq 1 -and $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncAction' })[0]
function Await($op, [Type]$t) { $task = $asTaskOp.MakeGenericMethod($t).Invoke($null, @($op)); $task.Wait(-1) | Out-Null; $task.Result }
function AwaitAction($op) { $task = $asTaskAct.Invoke($null, @($op)); $task.Wait(-1) | Out-Null }
$null = [Windows.Storage.StorageFile, Windows.Storage, ContentType = WindowsRuntime]
$null = [Windows.Data.Pdf.PdfDocument, Windows.Data.Pdf, ContentType = WindowsRuntime]
$null = [Windows.Graphics.Imaging.BitmapDecoder, Windows.Graphics, ContentType = WindowsRuntime]
$null = [Windows.Media.Ocr.OcrEngine, Windows.Foundation, ContentType = WindowsRuntime]
$null = [Windows.Storage.Streams.InMemoryRandomAccessStream, Windows.Storage.Streams, ContentType = WindowsRuntime]
$file = Await ([Windows.Storage.StorageFile]::GetFileFromPathAsync($path)) ([Windows.Storage.StorageFile])
try {
  $doc = Await ([Windows.Data.Pdf.PdfDocument]::LoadFromFileAsync($file)) ([Windows.Data.Pdf.PdfDocument])
} catch {
  [Console]::Error.WriteLine('PDF illisible ou protégé par un mot de passe.'); exit 3
}
if ($mode -eq 'text') {
  $engine = [Windows.Media.Ocr.OcrEngine]::TryCreateFromUserProfileLanguages()
  if ($engine -eq $null) { [Console]::Error.WriteLine('Aucune langue de reconnaissance de texte installée sur ce PC.'); exit 2 }
} else {
  $folder = Await ([Windows.Storage.StorageFolder]::GetFolderFromPathAsync($outDir)) ([Windows.Storage.StorageFolder])
}
$n = [int]$doc.PageCount
for ($i = 0; $i -lt $n; $i++) {
  $page = $doc.GetPage([uint32]$i)
  $opts = New-Object Windows.Data.Pdf.PdfPageRenderOptions
  $opts.DestinationWidth = [uint32][math]::Round($page.Size.Width * $scale)
  if ($mode -eq 'text') {
    $mem = New-Object Windows.Storage.Streams.InMemoryRandomAccessStream
    AwaitAction ($page.RenderToStreamAsync($mem, $opts))
    $dec = Await ([Windows.Graphics.Imaging.BitmapDecoder]::CreateAsync($mem)) ([Windows.Graphics.Imaging.BitmapDecoder])
    $bmp = Await ($dec.GetSoftwareBitmapAsync()) ([Windows.Graphics.Imaging.SoftwareBitmap])
    $res = Await ($engine.RecognizeAsync($bmp)) ([Windows.Media.Ocr.OcrResult])
    $lines = @($res.Lines | ForEach-Object { $_.Text })
    if ($n -gt 1) { [Console]::Out.WriteLine('--- Page ' + ($i + 1) + ' ---') }
    [Console]::Out.WriteLine(($lines -join "` + "`" + `n"))
    $mem.Dispose()
  } else {
    if ($format -eq 'jpeg') { $opts.BitmapEncoderId = [Windows.Graphics.Imaging.BitmapEncoder]::JpegEncoderId; $ext = '.jpg' } else { $ext = '.png' }
    $name = $base + ' - page ' + ($i + 1) + $ext
    $out = Await ($folder.CreateFileAsync($name, [Windows.Storage.CreationCollisionOption]::GenerateUniqueName)) ([Windows.Storage.StorageFile])
    $s = Await ($out.OpenAsync([Windows.Storage.FileAccessMode]::ReadWrite)) ([Windows.Storage.Streams.IRandomAccessStream])
    AwaitAction ($page.RenderToStreamAsync($s, $opts))
    $s.Dispose()
    [Console]::Out.WriteLine('IMG:' + $out.Path)
  }
  $page.Dispose()
}
`

func (p *winPlatform) runPDF(pdf, mode, outDir, format string, scale float64) (string, error) {
	abs, _ := filepath.Abs(pdf)
	if scale <= 0 {
		scale = 2
	}
	script := "$path = " + psQuote(abs) + "\n$mode = " + psQuote(mode) + "\n$outDir = " + psQuote(outDir) +
		"\n$format = " + psQuote(format) + "\n$base = " + psQuote(stem(pdf)) + fmt.Sprintf("\n$scale = %.2f\n", scale) + pdfScript
	return p.runPS(script, 10*time.Minute)
}

func (p *winPlatform) PDFRender(pdf, outDir, format string, scale float64) ([]string, error) {
	out, err := p.runPDF(pdf, "render", outDir, format, scale)
	var files []string
	for _, l := range strings.Split(out, "\n") {
		if f := strings.TrimSpace(strings.TrimPrefix(l, "IMG:")); strings.HasPrefix(l, "IMG:") && f != "" {
			files = append(files, f)
		}
	}
	if err != nil {
		return files, fmt.Errorf("PDF → images impossible : %v", err)
	}
	return files, nil
}

func (p *winPlatform) PDFText(pdf string) (string, error) {
	out, err := p.runPDF(pdf, "text", "", "", 2.5)
	if err != nil {
		return "", fmt.Errorf("lecture du PDF impossible : %v", err)
	}
	out = strings.TrimSpace(out)
	if out == "" {
		return "", errors.New("aucun texte trouvé dans le PDF")
	}
	return out, nil
}

// Conversion Office → PDF : Word, Excel ou PowerPoint s'ils sont installés,
// sinon ONLYOFFICE, sinon LibreOffice.
const officeScript = `
$ErrorActionPreference = 'Stop'
$ext = [IO.Path]::GetExtension($in).ToLower()
$done = $false
try {
  if ('.doc','.docx','.docm','.rtf','.odt','.txt','.dot','.dotx' -contains $ext) {
    $app = New-Object -ComObject Word.Application; $app.Visible = $false; $app.DisplayAlerts = 0
    try { $d = $app.Documents.Open($in, $false, $true); $d.ExportAsFixedFormat($out, 17); $d.Close(0); $done = $true } finally { $app.Quit() }
  } elseif ('.xls','.xlsx','.xlsm','.csv','.ods' -contains $ext) {
    $app = New-Object -ComObject Excel.Application; $app.Visible = $false; $app.DisplayAlerts = $false
    try { $b = $app.Workbooks.Open($in, 0, $true); $b.ExportAsFixedFormat(0, $out); $b.Close($false); $done = $true } finally { $app.Quit() }
  } elseif ('.ppt','.pptx','.pps','.ppsx','.odp' -contains $ext) {
    $app = New-Object -ComObject PowerPoint.Application
    try { $pr = $app.Presentations.Open($in, -1, 0, 0); $pr.SaveAs($out, 32); $pr.Close(); $done = $true } finally { $app.Quit() }
  } else {
    [Console]::Error.WriteLine('Format non pris en charge : ' + $ext); exit 4
  }
} catch { $done = $false }
if (-not $done) {
  # ONLYOFFICE Desktop Editors : son convertisseur x2t, appelé comme le fait
  # l'appli elle-même (fichier de paramètres : polices, dossier temporaire).
  $x2t = @("$env:ProgramFiles\ONLYOFFICE\DesktopEditors\converter\x2t.exe", "${env:ProgramFiles(x86)}\ONLYOFFICE\DesktopEditors\converter\x2t.exe", "$env:LOCALAPPDATA\Programs\ONLYOFFICE\DesktopEditors\converter\x2t.exe") | Where-Object { Test-Path $_ } | Select-Object -First 1
  if ($x2t) {
    $fonts = "$env:LOCALAPPDATA\ONLYOFFICE\DesktopEditors\data\fonts"
    if (-not (Test-Path "$fonts\AllFonts.js")) {
      $fonts = $fontCache
      if (-not (Test-Path "$fonts\AllFonts.js")) {
        New-Item -ItemType Directory -Force -Path $fonts | Out-Null
        Push-Location (Split-Path $x2t)
        try { & $x2t '-create-allfonts' $fonts "$env:WINDIR\Fonts" "$env:LOCALAPPDATA\Microsoft\Windows\Fonts" 2>&1 | Out-Null } catch {}
        Pop-Location
      }
    }
    $work = Join-Path $env:TEMP ('declic-oo-' + [guid]::NewGuid())
    New-Item -ItemType Directory -Force -Path (Join-Path $work 'tmp') | Out-Null
    $esc = { param($v) [System.Security.SecurityElement]::Escape($v) }
    $xml = '<?xml version="1.0" encoding="utf-8"?><TaskQueueDataConvert>' +
      '<m_sFileFrom>' + (& $esc $in) + '</m_sFileFrom>' +
      '<m_sFileTo>' + (& $esc $out) + '</m_sFileTo>' +
      '<m_nFormatTo>513</m_nFormatTo>' +
      '<m_sFontDir>' + (& $esc $fonts) + '</m_sFontDir>' +
      '<m_sAllFontsPath>' + (& $esc (Join-Path $fonts 'AllFonts.js')) + '</m_sAllFontsPath>' +
      '<m_sTempDir>' + (& $esc (Join-Path $work 'tmp')) + '</m_sTempDir>' +
      '<m_bIsNoBase64>true</m_bIsNoBase64><m_bDontSaveAdditional>true</m_bDontSaveAdditional>' +
      '</TaskQueueDataConvert>'
    $params = Join-Path $work 'params.xml'
    [IO.File]::WriteAllText($params, $xml, (New-Object System.Text.UTF8Encoding($false)))
    Push-Location (Split-Path $x2t)
    $code = -1
    try { & $x2t $params 2>&1 | Out-Null; $code = $LASTEXITCODE } catch {}
    Pop-Location
    Remove-Item $work -Recurse -Force -ErrorAction SilentlyContinue
    if ((Test-Path $out) -and ((Get-Item $out).Length -gt 0)) { $done = $true }
    elseif (Test-Path $out) { Remove-Item $out -Recurse -Force -ErrorAction SilentlyContinue }
    if (-not $done) { $ooError = 'ONLYOFFICE n''a pas réussi la conversion (code ' + $code + ').' }
  }
}
if (-not $done) {
  $so = @("$env:ProgramFiles\LibreOffice\program\soffice.exe", "${env:ProgramFiles(x86)}\LibreOffice\program\soffice.exe") | Where-Object { Test-Path $_ } | Select-Object -First 1
  if ($so) {
    $tmp = Join-Path $env:TEMP ('declic-' + [guid]::NewGuid())
    New-Item -ItemType Directory -Path $tmp | Out-Null
    & $so --headless --convert-to pdf --outdir $tmp $in | Out-Null
    $f = Get-ChildItem $tmp -Filter *.pdf | Select-Object -First 1
    if ($f) { Move-Item $f.FullName $out; $done = $true }
    Remove-Item $tmp -Recurse -Force -ErrorAction SilentlyContinue
  }
}
if (-not $done) {
  if ($ooError) { [Console]::Error.WriteLine($ooError + ' Ouvrir le document dans ONLYOFFICE puis Fichier > Télécharger en PDF, ou installer LibreOffice.'); exit 6 }
  [Console]::Error.WriteLine('Conversion impossible : il faut Microsoft Office, ONLYOFFICE ou LibreOffice (gratuits tous les deux) sur ce PC.'); exit 5
}
[Console]::Out.Write('OK')
`

func (p *winPlatform) OfficeToPDF(in, out string) error {
	absIn, _ := filepath.Abs(in)
	absOut, _ := filepath.Abs(out)
	cache := filepath.Join(dataDir(), "polices-onlyoffice")
	res, err := p.runPS("$in = "+psQuote(absIn)+"\n$out = "+psQuote(absOut)+"\n$fontCache = "+psQuote(cache)+"\n"+officeScript, 5*time.Minute)
	if err != nil {
		return fmt.Errorf("%s : %v", filepath.Base(in), err)
	}
	if _, serr := os.Stat(absOut); serr != nil || !strings.Contains(res, "OK") {
		return fmt.Errorf("%s : le PDF n'a pas été créé", filepath.Base(in))
	}
	return nil
}
