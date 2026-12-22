//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Accès HID de Windows (hid.dll) : liste des collections, et canal vers les
// collections « fournisseur » des appareils Logitech pour le HID++.

var (
	hidDLL                  = windows.NewLazySystemDLL("hid.dll")
	pHidD_GetHidGuid        = hidDLL.NewProc("HidD_GetHidGuid")
	pHidD_GetAttributes     = hidDLL.NewProc("HidD_GetAttributes")
	pHidD_GetPreparsedData  = hidDLL.NewProc("HidD_GetPreparsedData")
	pHidD_FreePreparsedData = hidDLL.NewProc("HidD_FreePreparsedData")
	pHidP_GetCaps           = hidDLL.NewProc("HidP_GetCaps")
)

type hidAttributes struct {
	Size      uint32
	VendorID  uint16
	ProductID uint16
	Version   uint16
}

type hidCaps struct {
	Usage, UsagePage                uint16
	InputLen, OutputLen, FeatureLen uint16
	_                               [17]uint16
	_                               [10]uint16
}

type hidInfo struct {
	Path             string
	VID, PID         uint16
	UsagePage, Usage uint16
	InLen, OutLen    int
	Instance         string // identifiant de l'appareil, pour regrouper les collections
}

func hidList() []hidInfo {
	var guid windows.GUID
	pHidD_GetHidGuid.Call(uintptr(unsafe.Pointer(&guid)))
	paths, err := windows.CM_Get_Device_Interface_List("", &guid, windows.CM_GET_DEVICE_INTERFACE_LIST_PRESENT)
	if err != nil {
		return nil
	}
	var out []hidInfo
	for _, p := range paths {
		if p == "" {
			continue
		}
		name, err := windows.UTF16PtrFromString(p)
		if err != nil {
			continue
		}
		// Accès 0 : lire les attributs même d'un clavier ou d'une souris
		// réservés par Windows, sans rien pouvoir y écrire.
		h, err := windows.CreateFile(name, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
		if err != nil {
			continue
		}
		info := hidInfo{Path: p, Instance: hidInstance(p)}
		attr := hidAttributes{Size: uint32(unsafe.Sizeof(hidAttributes{}))}
		if r, _, _ := pHidD_GetAttributes.Call(uintptr(h), uintptr(unsafe.Pointer(&attr))); r != 0 {
			info.VID, info.PID = attr.VendorID, attr.ProductID
		}
		var pre uintptr
		if r, _, _ := pHidD_GetPreparsedData.Call(uintptr(h), uintptr(unsafe.Pointer(&pre))); r != 0 {
			var c hidCaps
			if s, _, _ := pHidP_GetCaps.Call(pre, uintptr(unsafe.Pointer(&c))); s == 0x00110000 { // HIDP_STATUS_SUCCESS
				info.UsagePage, info.Usage = c.UsagePage, c.Usage
				info.InLen, info.OutLen = int(c.InputLen), int(c.OutputLen)
			}
			pHidD_FreePreparsedData.Call(pre)
		}
		windows.CloseHandle(h)
		out = append(out, info)
	}
	return out
}

// hidInstance : partie du chemin commune aux collections d'une même interface
// (…&mi_02&col01#… et …&mi_02&col02#… → …&mi_02).
func hidInstance(path string) string {
	s := strings.ToLower(path)
	if k := strings.Index(s, "&col"); k > 0 {
		return s[:k]
	}
	if k := strings.Index(s, "#{"); k > 0 {
		return s[:k]
	}
	return s
}

// hidPort : les collections HID++ d'une interface (courte et longue), lues en
// parallèle ; les rapports arrivent dans un seul canal.
type hidPort struct {
	handles []windows.Handle
	out     map[byte]windows.Handle // type de rapport → collection où l'écrire
	in      chan []byte
	stop    chan struct{}
	wg      sync.WaitGroup
	once    sync.Once
}

func openHidppPort(cols []hidInfo) (*hidPort, error) {
	p := &hidPort{out: map[byte]windows.Handle{}, in: make(chan []byte, 32), stop: make(chan struct{})}
	for _, c := range cols {
		name, err := windows.UTF16PtrFromString(c.Path)
		if err != nil {
			continue
		}
		h, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OVERLAPPED, 0)
		if err != nil {
			continue
		}
		p.handles = append(p.handles, h)
		switch c.OutLen {
		case 7:
			p.out[hidppShort] = h
		case 20:
			p.out[hidppLong] = h
		}
		size := c.InLen
		if size <= 0 {
			size = 64
		}
		p.wg.Add(1)
		go p.reader(h, size)
	}
	if p.out[hidppLong] == 0 {
		p.Close()
		return nil, fmt.Errorf("collection HID++ longue introuvable (%d collection(s) ouverte(s) sur %d)", len(p.handles), len(cols))
	}
	return p, nil
}

func (p *hidPort) reader(h windows.Handle, size int) {
	defer p.wg.Done()
	ev, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return
	}
	defer windows.CloseHandle(ev)
	buf := make([]byte, size)
	for {
		ov := windows.Overlapped{HEvent: ev}
		var n uint32
		err := windows.ReadFile(h, buf, &n, &ov)
		if err == windows.ERROR_IO_PENDING {
			// Attente par petits pas : une lecture relancée juste après
			// l'annulation de Close ne serait jamais annulée, et Close
			// attendrait pour toujours (souris qui envoie sans arrêt).
			for {
				if e, _ := windows.WaitForSingleObject(ev, 200); e == windows.WAIT_OBJECT_0 {
					err = windows.GetOverlappedResult(h, &ov, &n, false)
					break
				}
				select {
				case <-p.stop:
					windows.CancelIoEx(h, &ov)
				default:
				}
			}
		}
		select {
		case <-p.stop:
			return
		default:
		}
		if err != nil {
			return
		}
		if n > 0 {
			r := append([]byte(nil), buf[:n]...)
			select {
			case p.in <- r:
			default: // personne n'écoute : on jette (notifications)
			}
		}
	}
}

var hidTrace = os.Getenv("DECLIC_HID_TRACE") != ""

func (p *hidPort) Write(report []byte) error {
	if hidTrace {
		logf("hid → % x", report[:8])
	}
	h := p.out[report[0]]
	if h == 0 {
		return errors.New("type de rapport non pris en charge")
	}
	ev, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(ev)
	ov := windows.Overlapped{HEvent: ev}
	var n uint32
	err = windows.WriteFile(h, report, &n, &ov)
	if err == windows.ERROR_IO_PENDING {
		if e, _ := windows.WaitForSingleObject(ev, 1000); e != windows.WAIT_OBJECT_0 {
			windows.CancelIoEx(h, &ov)
			_ = windows.GetOverlappedResult(h, &ov, &n, true) // le tampon reste à Windows jusque-là
			return errors.New("écriture HID trop longue")
		}
		err = windows.GetOverlappedResult(h, &ov, &n, false)
	}
	return err
}

func (p *hidPort) Read(d time.Duration) ([]byte, error) {
	select {
	case r := <-p.in:
		if hidTrace {
			logf("hid ← % x", r[:min(len(r), 10)])
		}
		return r, nil
	case <-time.After(d):
		return nil, errHidppNoReply
	}
}

func (p *hidPort) Close() {
	p.once.Do(func() {
		close(p.stop)
		for _, h := range p.handles {
			windows.CancelIoEx(h, nil)
		}
		p.wg.Wait()
		for _, h := range p.handles {
			windows.CloseHandle(h)
		}
	})
}
