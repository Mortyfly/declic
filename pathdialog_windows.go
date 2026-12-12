//go:build windows

package main

import (
	"runtime"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

// Boîtes « Parcourir » de Windows (fichier ou dossier), ouvertes par la
// fenêtre de Déclic elle-même, devant elle.

var (
	comdlg32              = syscall.NewLazyDLL("comdlg32.dll")
	pGetOpenFileNameW     = comdlg32.NewProc("GetOpenFileNameW")
	pSHBrowseForFolderW   = shell32.NewProc("SHBrowseForFolderW")
	pSHGetPathFromIDListW = shell32.NewProc("SHGetPathFromIDListW")
)

type openFileName struct {
	StructSize      uint32
	Owner           uintptr
	Instance        uintptr
	Filter          *uint16
	CustomFilter    *uint16
	MaxCustomFilter uint32
	FilterIndex     uint32
	File            *uint16
	MaxFile         uint32
	FileTitle       *uint16
	MaxFileTitle    uint32
	InitialDir      *uint16
	Title           *uint16
	Flags           uint32
	FileOffset      uint16
	FileExtension   uint16
	DefExt          *uint16
	CustData        uintptr
	Hook            uintptr
	TemplateName    *uint16
	Reserved        uintptr
	Reserved2       uint32
	FlagsEx         uint32
}

type browseInfo struct {
	Owner       uintptr
	Root        uintptr
	DisplayName *uint16
	Title       *uint16
	Flags       uint32
	Callback    uintptr
	Param       uintptr
	Image       int32
}

// pickPath ouvre la boîte de Windows : kind « folder » pour un dossier,
// « app » ou « process » pour un programme, sinon un fichier. "" si annulé.
func pickPath(owner uintptr, kind string) string {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if kind == "folder" {
		name := make([]uint16, 260)
		title, _ := syscall.UTF16PtrFromString(T("Choisir un dossier"))
		bi := browseInfo{Owner: owner, DisplayName: &name[0], Title: title, Flags: 0x0001 | 0x0040} // RETURNONLYFSDIRS | NEWDIALOGSTYLE
		pidl, _, _ := pSHBrowseForFolderW.Call(uintptr(unsafe.Pointer(&bi)))
		if pidl == 0 {
			return ""
		}
		defer pCoTaskMemFree.Call(pidl)
		buf := make([]uint16, 32768)
		if r, _, _ := pSHGetPathFromIDListW.Call(pidl, uintptr(unsafe.Pointer(&buf[0]))); r == 0 {
			return ""
		}
		return syscall.UTF16ToString(buf)
	}
	filter := T("Tous les fichiers") + "\x00*.*\x00"
	if kind == "app" || kind == "process" {
		filter = T("Programmes et raccourcis") + "\x00*.exe;*.lnk;*.url;*.bat;*.cmd;*.ps1\x00" + filter
	}
	f := utf16.Encode([]rune(filter + "\x00"))
	file := make([]uint16, 32768)
	title, _ := syscall.UTF16PtrFromString(T("Choisir un fichier"))
	ofn := openFileName{Owner: owner, Filter: &f[0], FilterIndex: 1, File: &file[0], MaxFile: uint32(len(file)), Title: title,
		Flags: 0x00080000 | 0x00001000 | 0x00000800 | 0x00000008 | 0x00100000} // EXPLORER | FILEMUSTEXIST | PATHMUSTEXIST | NOCHANGEDIR | NODEREFERENCELINKS
	ofn.StructSize = uint32(unsafe.Sizeof(ofn))
	if r, _, _ := pGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn))); r == 0 {
		return ""
	}
	runtime.KeepAlive(f)
	return syscall.UTF16ToString(file)
}
