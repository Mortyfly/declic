//go:build windows

package main

import (
	"errors"
	"runtime"
	"syscall"
	"unsafe"
)

// Secrets (mots de passe des connexions) chiffrés pour le compte Windows en
// cours : illisibles ailleurs, même en copiant le fichier.

var (
	crypt32               = syscall.NewLazyDLL("crypt32.dll")
	pCryptProtectData     = crypt32.NewProc("CryptProtectData")
	pCryptUnprotectData   = crypt32.NewProc("CryptUnprotectData")
	pLocalFree            = syscall.NewLazyDLL("kernel32.dll").NewProc("LocalFree")
	dpapiEntropy          = []byte("Declic/connexions")
	errProtectUnavailable = errors.New("chiffrement Windows indisponible")
)

type dataBlob struct {
	n uint32
	p *byte
}

func blobOf(b []byte) dataBlob {
	if len(b) == 0 {
		return dataBlob{}
	}
	return dataBlob{n: uint32(len(b)), p: &b[0]}
}

func dpapi(proc *syscall.LazyProc, in []byte) ([]byte, error) {
	if proc.Find() != nil {
		return nil, errProtectUnavailable
	}
	src, ent := blobOf(in), blobOf(dpapiEntropy)
	var out dataBlob
	r, _, err := proc.Call(uintptr(unsafe.Pointer(&src)), 0, uintptr(unsafe.Pointer(&ent)), 0, 0, 0x1 /* UI_FORBIDDEN */, uintptr(unsafe.Pointer(&out)))
	runtime.KeepAlive(in)
	if r == 0 {
		return nil, err
	}
	defer pLocalFree.Call(uintptr(unsafe.Pointer(out.p)))
	return append([]byte(nil), unsafe.Slice(out.p, out.n)...), nil
}

func (p *winPlatform) Protect(b []byte) ([]byte, error) { return dpapi(pCryptProtectData, b) }

func (p *winPlatform) Unprotect(b []byte) ([]byte, error) { return dpapi(pCryptUnprotectData, b) }
