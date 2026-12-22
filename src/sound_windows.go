package main

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// ---------------------------------------------------------------------------
// Sons de la soundboard : décodés par Windows (Media Foundation : mp3, wav,
// m4a, aac, wma, flac… et ogg si l'extension Web Media est installée), puis
// joués sur une sortie audio choisie (waveOut), par exemple l'entrée d'un
// câble virtuel que Discord ou OBS écoutent.

var (
	mfplat                 = syscall.NewLazyDLL("mfplat.dll")
	mfreadwrite            = syscall.NewLazyDLL("mfreadwrite.dll")
	pMFStartup             = mfplat.NewProc("MFStartup")
	pMFCreateMediaType     = mfplat.NewProc("MFCreateMediaType")
	pMFCreateSourceReader  = mfreadwrite.NewProc("MFCreateSourceReaderFromURL")
	winmm                  = syscall.NewLazyDLL("winmm.dll")
	pWaveOutGetNumDevs     = winmm.NewProc("waveOutGetNumDevs")
	pWaveOutGetDevCapsW    = winmm.NewProc("waveOutGetDevCapsW")
	pWaveOutOpen           = winmm.NewProc("waveOutOpen")
	pWaveOutPrepareHeader  = winmm.NewProc("waveOutPrepareHeader")
	pWaveOutWrite          = winmm.NewProc("waveOutWrite")
	pWaveOutReset          = winmm.NewProc("waveOutReset")
	pWaveOutUnprepareHdr   = winmm.NewProc("waveOutUnprepareHeader")
	pWaveOutClose          = winmm.NewProc("waveOutClose")
	pCreateEventW          = kernel32.NewProc("CreateEventW")
	pWaitForSingleObject   = kernel32.NewProc("WaitForSingleObject")
	pCloseHandleSnd        = kernel32.NewProc("CloseHandle")
	mfOnce                 sync.Once
	mfErr                  error
	guidMTMajorType        = parseGUID("{48eba18e-f8c9-4687-bf11-0a74c9f96a8f}")
	guidMTSubtype          = parseGUID("{f7e34c9a-42e8-4714-b74b-cb29d72c35e5}")
	guidMediaTypeAudio     = parseGUID("{73647561-0000-0010-8000-00AA00389B71}")
	guidAudioFormatFloat   = parseGUID("{00000003-0000-0010-8000-00AA00389B71}")
	guidAudioFormatPCM     = parseGUID("{00000001-0000-0010-8000-00AA00389B71}")
	guidMTAudioChannels    = parseGUID("{37e48bf5-645e-4c5b-89de-ada9e29b696a}")
	guidMTAudioSampleRate  = parseGUID("{5faeeae7-0290-4c31-9e8a-c534f68d9dba}")
	guidMTAudioBitsPerSamp = parseGUID("{f2deb57f-40fa-4764-aa33-ed4f2d1ff669}")
)

const (
	mfVersion            = 0x00020070
	mfFirstAudioStream   = 0xFFFFFFFD
	mfEndOfStream        = 0x2
	waveMapper           = 0xFFFFFFFF
	callbackEvent        = 0x00050000
	whdrDone             = 0x1
	soundMaxPCM          = 200 << 20 // ~20 min en stéréo 44,1 kHz : au-delà, refusé
	waveOutCapsSize      = 84
	waveFormatPCM        = 1
	waveFormatFloat      = 3
	waitObjectTimeoutRet = 0x102
)

type waveFormatEx struct {
	FormatTag      uint16
	Channels       uint16
	SamplesPerSec  uint32
	AvgBytesPerSec uint32
	BlockAlign     uint16
	BitsPerSample  uint16
	CbSize         uint16
}

type waveHdr struct {
	Data          *byte
	BufferLength  uint32
	BytesRecorded uint32
	User          uintptr
	Flags         uint32
	Loops         uint32
	Next          uintptr
	Reserved      uintptr
}

// soundOutputs : les sorties audio (noms de waveOut, 31 caractères au plus).
func soundOutputs() []string {
	n, _, _ := pWaveOutGetNumDevs.Call()
	var out []string
	for i := uintptr(0); i < n; i++ {
		var caps [waveOutCapsSize]byte
		if r, _, _ := pWaveOutGetDevCapsW.Call(i, uintptr(unsafe.Pointer(&caps[0])), waveOutCapsSize); r != 0 {
			continue
		}
		name := (*[32]uint16)(unsafe.Pointer(&caps[8]))
		out = append(out, syscall.UTF16ToString(name[:]))
	}
	return out
}

// soundOutputID : la sortie dont le nom commence comme name (vide : celle par défaut).
func soundOutputID(name string) (uintptr, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return waveMapper, nil
	}
	fn := fold(name)
	list := soundOutputs()
	for i, n := range list {
		if fold(n) == fn {
			return uintptr(i), nil
		}
	}
	for i, n := range list {
		fo := fold(n)
		if strings.HasPrefix(fn, fo) || strings.HasPrefix(fo, fn) || strings.Contains(fo, fn) {
			return uintptr(i), nil
		}
	}
	return 0, fmt.Errorf(T("sortie audio introuvable : %s"), name)
}

// startMF démarre Media Foundation, une fois pour toutes.
func startMF() error {
	mfOnce.Do(func() {
		if err := mfplat.Load(); err != nil {
			mfErr = errors.New(T("lecture audio indisponible sur ce Windows (Media Foundation absent)"))
			return
		}
		if r, _, _ := pMFStartup.Call(mfVersion, 0); r != 0 {
			mfErr = fmt.Errorf(T("lecture audio indisponible (0x%x)"), r)
		}
	})
	return mfErr
}

// decodeSound : le fichier en PCM (Media Foundation).
func decodeSound(path string) (*pcmSound, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if r, _, _ := pCoInitializeEx.Call(0, 0); r == 0 || r == 1 {
		defer pCoUninitialize.Call()
	}
	if err := startMF(); err != nil {
		return nil, err
	}
	var reader uintptr
	if r, _, _ := pMFCreateSourceReader.Call(uintptr(unsafe.Pointer(utf16p(path))), 0, uintptr(unsafe.Pointer(&reader))); r != 0 || reader == 0 {
		return nil, fmt.Errorf(T("format audio non lu par Windows : %s"), path)
	}
	defer comRelease(reader)
	var mt uintptr
	if r, _, _ := pMFCreateMediaType.Call(uintptr(unsafe.Pointer(&mt))); r != 0 || mt == 0 {
		return nil, errors.New(T("lecture audio indisponible"))
	}
	defer comRelease(mt)
	comCall(mt, 24, uintptr(unsafe.Pointer(&guidMTMajorType)), uintptr(unsafe.Pointer(&guidMediaTypeAudio))) // SetGUID
	comCall(mt, 24, uintptr(unsafe.Pointer(&guidMTSubtype)), uintptr(unsafe.Pointer(&guidAudioFormatPCM)))
	// En virgule flottante d'abord : les crêtes d'un son poussé à fond restent
	// intactes (voir sound_quality.go). Sinon, en entiers.
	comCall(mt, 24, uintptr(unsafe.Pointer(&guidMTSubtype)), uintptr(unsafe.Pointer(&guidAudioFormatFloat)))
	float := comCall(reader, 7, mfFirstAudioStream, 0, mt) == 0 // SetCurrentMediaType
	if !float {
		comCall(mt, 24, uintptr(unsafe.Pointer(&guidMTSubtype)), uintptr(unsafe.Pointer(&guidAudioFormatPCM)))
	}
	if r := comCall(reader, 7, mfFirstAudioStream, 0, mt); r != 0 {
		return nil, fmt.Errorf(T("format audio non lu par Windows : %s"), path)
	}
	var cur uintptr
	if r := comCall(reader, 6, mfFirstAudioStream, uintptr(unsafe.Pointer(&cur))); r != 0 || cur == 0 { // GetCurrentMediaType
		return nil, errors.New(T("format audio inconnu"))
	}
	var ch, rate, bits uint32
	comCall(cur, 7, uintptr(unsafe.Pointer(&guidMTAudioChannels)), uintptr(unsafe.Pointer(&ch))) // GetUINT32
	comCall(cur, 7, uintptr(unsafe.Pointer(&guidMTAudioSampleRate)), uintptr(unsafe.Pointer(&rate)))
	comCall(cur, 7, uintptr(unsafe.Pointer(&guidMTAudioBitsPerSamp)), uintptr(unsafe.Pointer(&bits)))
	comRelease(cur)
	if ch == 0 || rate == 0 || (bits != 8 && bits != 16 && bits != 24 && bits != 32) {
		return nil, fmt.Errorf(T("format audio non pris en charge (%d canaux, %d bits)"), ch, bits)
	}
	var raw []byte
	for {
		var idx, flags uint32
		var ts int64
		var sample uintptr
		if r := comCall(reader, 9, mfFirstAudioStream, 0, uintptr(unsafe.Pointer(&idx)), uintptr(unsafe.Pointer(&flags)), uintptr(unsafe.Pointer(&ts)), uintptr(unsafe.Pointer(&sample))); r != 0 {
			break
		}
		if sample != 0 {
			var buf uintptr
			if comCall(sample, 41, uintptr(unsafe.Pointer(&buf))) == 0 && buf != 0 { // ConvertToContiguousBuffer
				var p *byte
				var maxLen, curLen uint32
				if comCall(buf, 3, uintptr(unsafe.Pointer(&p)), uintptr(unsafe.Pointer(&maxLen)), uintptr(unsafe.Pointer(&curLen))) == 0 { // Lock
					if curLen > 0 && p != nil {
						raw = append(raw, unsafe.Slice(p, curLen)...)
					}
					comCall(buf, 4) // Unlock
				}
				comRelease(buf)
			}
			comRelease(sample)
		}
		if flags&mfEndOfStream != 0 || len(raw) > soundMaxPCM*2 {
			break
		}
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf(T("son vide ou illisible : %s"), path)
	}
	if float && bits == 32 {
		if len(raw)/2 > soundMaxPCM {
			return nil, errors.New(T("son trop long pour la soundboard (20 minutes au plus)"))
		}
		return floatSound(unsafe.Slice((*float32)(unsafe.Pointer(&raw[0])), len(raw)/4), int(ch), int(rate)), nil
	}
	return toPCM16(raw, int(ch), int(rate), int(bits))
}

// playPCM joue le son sur une sortie, jusqu'au bout ou jusqu'à stop.
func playPCM(s *pcmSound, output string, volume float64, stop <-chan struct{}) error {
	dev, err := soundOutputID(output)
	if err != nil {
		return err
	}
	if len(s.Data) == 0 {
		return nil
	}
	data := s.play(volume)
	wf := waveFormatEx{FormatTag: waveFormatFloat, Channels: uint16(s.Channels), SamplesPerSec: uint32(s.Rate), BitsPerSample: 32,
		BlockAlign: uint16(s.Channels * 4), AvgBytesPerSec: uint32(s.Rate * s.Channels * 4)}
	ev, _, _ := pCreateEventW.Call(0, 0, 0, 0)
	if ev == 0 {
		return errors.New(T("lecture audio impossible"))
	}
	defer pCloseHandleSnd.Call(ev)
	var hwo uintptr
	r, _, _ := pWaveOutOpen.Call(uintptr(unsafe.Pointer(&hwo)), dev, uintptr(unsafe.Pointer(&wf)), ev, 0, callbackEvent)
	if r == 32 { // WAVERR_BADFORMAT : sortie sans flottant, en 16 bits
		data = s.scaled(volume)
		wf.FormatTag, wf.BitsPerSample = waveFormatPCM, 16
		wf.BlockAlign, wf.AvgBytesPerSec = uint16(s.Channels*2), uint32(s.Rate*s.Channels*2)
		r, _, _ = pWaveOutOpen.Call(uintptr(unsafe.Pointer(&hwo)), dev, uintptr(unsafe.Pointer(&wf)), ev, 0, callbackEvent)
	}
	if r != 0 {
		return fmt.Errorf(T("sortie audio indisponible (%s, erreur %d)"), firstNonEmpty(output, T("par défaut")), r)
	}
	hdr := &waveHdr{Data: &data[0], BufferLength: uint32(len(data))}
	defer func() {
		pWaveOutReset.Call(hwo)
		pWaveOutUnprepareHdr.Call(hwo, uintptr(unsafe.Pointer(hdr)), unsafe.Sizeof(*hdr))
		pWaveOutClose.Call(hwo)
		runtime.KeepAlive(data)
		runtime.KeepAlive(hdr)
	}()
	if r, _, _ := pWaveOutPrepareHeader.Call(hwo, uintptr(unsafe.Pointer(hdr)), unsafe.Sizeof(*hdr)); r != 0 {
		return errors.New(T("lecture audio impossible"))
	}
	if r, _, _ := pWaveOutWrite.Call(hwo, uintptr(unsafe.Pointer(hdr)), unsafe.Sizeof(*hdr)); r != 0 {
		return errors.New(T("lecture audio impossible"))
	}
	limit := time.Now().Add(s.Duration() + 5*time.Second)
	for {
		select {
		case <-stop:
			return nil
		default:
		}
		r, _, _ := pWaitForSingleObject.Call(ev, 50)
		if hdr.Flags&whdrDone != 0 {
			return nil
		}
		if r != waitObjectTimeoutRet && r != 0 || time.Now().After(limit) {
			return nil
		}
	}
}
