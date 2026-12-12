//go:build windows

package main

import (
	"fmt"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// readBatteries lit tous les appareils connus : Logitech (HID++) puis
// Bluetooth (niveau tenu à jour par Windows).
func readBatteries() []batteryDevice {
	out := logitechBatteries()
	return append(out, bluetoothBatteries()...)
}

// ---------------------------------------------------------------- Logitech

func logitechBatteries() []batteryDevice {
	groups := map[string][]hidInfo{}
	var order []string
	for _, c := range hidList() {
		if c.VID != 0x046D || c.UsagePage != 0xFF00 {
			continue
		}
		if _, ok := groups[c.Instance]; !ok {
			order = append(order, c.Instance)
		}
		groups[c.Instance] = append(groups[c.Instance], c)
	}
	var out []batteryDevice
	for _, inst := range order {
		cols := groups[inst]
		port, err := openHidppPort(cols)
		if err != nil {
			batteryLogOnce("logi-"+inst, "batteries : Logitech %04x : %v", cols[0].PID, err)
			continue
		}
		pid := cols[0].PID
		// Appareil branché en direct (câble) : il répond à l'adresse 0xFF.
		indexes := []byte{1, 2, 3, 4, 5, 6}
		if (&hidppDev{port: port, index: 0xFF}).ping() {
			indexes = []byte{0xFF}
		}
		found := false
		for _, idx := range indexes {
			d := &hidppDev{port: port, index: idx}
			if !d.ping() {
				continue
			}
			found = true
			name := d.name()
			if name == "" {
				name = "Logitech"
			}
			kind := d.kind()
			if kind == "" {
				kind = batteryKind(name)
			}
			b, err := d.battery()
			dev := batteryDevice{
				ID: fmt.Sprintf("logi-%04x-%d-%s", pid, idx, strings.ToLower(name)), Name: name, Kind: kind,
				Source: "logitech", Level: -1, Connected: err == nil,
			}
			if err == nil {
				dev.Level, dev.Charging, dev.Full, dev.Approx = b.Level, b.Charging, b.Full, b.Approx
			}
			out = append(out, dev)
		}
		if !found {
			batteryLogOnce("none-"+inst, "batteries : Logitech %04x : aucun appareil ne répond (éteint ou endormi ?)", pid)
		}
		port.Close()
	}
	return out
}

// batteryLogOnce note un souci de lecture une seule fois (pas toutes les minutes).
var batteryLogged sync.Map

func batteryLogOnce(key, format string, a ...any) {
	if _, dup := batteryLogged.LoadOrStore(key+format, true); !dup {
		logf(format, a...)
	}
}

// ---------------------------------------------------------------- Bluetooth

var (
	// Niveau de batterie tenu à jour par Windows pour les appareils Bluetooth.
	devpkeyBTBattery = windows.DEVPROPKEY{FmtID: windows.DEVPROPGUID{Data1: 0x104EA319, Data2: 0x6EE2, Data3: 0x4701, Data4: [8]byte{0xBD, 0x47, 0x8D, 0xDB, 0xF4, 0x25, 0xBB, 0xE5}}, PID: 2}
	// Appareil connecté en ce moment (et non seulement associé).
	devpkeyConnected = windows.DEVPROPKEY{FmtID: windows.DEVPROPGUID{Data1: 0x83DA6326, Data2: 0x97A6, Data3: 0x4088, Data4: [8]byte{0x94, 0x53, 0xA1, 0x92, 0x3F, 0x57, 0x3B, 0x29}}, PID: 15}
	devpkeyContainer = windows.DEVPROPKEY{FmtID: windows.DEVPROPGUID{Data1: 0x8C7ED206, Data2: 0x3F8A, Data3: 0x4827, Data4: [8]byte{0xB3, 0xAB, 0xAE, 0x9E, 0x1F, 0xAE, 0xFC, 0x6C}}, PID: 2}
)

func bluetoothBatteries() []batteryDevice {
	set, err := windows.SetupDiGetClassDevsEx(nil, "", 0, windows.DIGCF_ALLCLASSES|windows.DIGCF_PRESENT, 0, "")
	if err != nil {
		return nil
	}
	defer set.Close()
	// Un appareil Bluetooth a plusieurs nœuds (l'appareil lui-même, puis un par
	// profil : mains libres, audio…) réunis dans un même conteneur. Le niveau
	// est sur un nœud de profil, l'état « connecté » sur le nœud de l'appareil :
	// il faut tout lire, puis regrouper par conteneur.
	type group struct {
		d        batteryDevice
		devName  string // nom du nœud de l'appareil, le plus propre
		hasLevel bool
	}
	byID := map[string]*group{}
	var order []string
	for i := 0; ; i++ {
		info, err := set.EnumDeviceInfo(i)
		if err != nil {
			if err == windows.ERROR_NO_MORE_ITEMS {
				break
			}
			continue
		}
		inst, err := set.DeviceInstanceID(info)
		if err != nil || !(strings.HasPrefix(inst, "BTHENUM\\") || strings.HasPrefix(inst, "BTHLE\\")) {
			continue
		}
		id := inst
		if c, t := devProp(set, info, &devpkeyContainer); t == windows.DEVPROP_TYPE_GUID && len(c) >= 16 {
			id = (*windows.GUID)(unsafe.Pointer(&c[0])).String()
		}
		id = "bt-" + strings.ToLower(id)
		g := byID[id]
		if g == nil {
			g = &group{d: batteryDevice{ID: id, Source: "bluetooth", Level: -1}}
			byID[id] = g
			order = append(order, id)
		}
		name := ""
		if n, err := set.DeviceRegistryProperty(info, windows.SPDRP_FRIENDLYNAME); err == nil {
			name, _ = n.(string)
		}
		if name == "" {
			if n, err := set.DeviceRegistryProperty(info, windows.SPDRP_DEVICEDESC); err == nil {
				name, _ = n.(string)
			}
		}
		name = cleanBTName(name)
		if g.d.Name == "" {
			g.d.Name = name
		}
		if strings.Contains(inst, `\DEV_`) || strings.Contains(strings.ToUpper(inst), "BLUETOOTHDEVICE_") {
			if name != "" && g.devName == "" {
				g.devName = name
			}
		}
		if c, t := devProp(set, info, &devpkeyConnected); t == windows.DEVPROP_TYPE_BOOLEAN && len(c) > 0 && c[0] != 0 {
			g.d.Connected = true
		}
		if v, t := devProp(set, info, &devpkeyBTBattery); t == windows.DEVPROP_TYPE_BYTE && len(v) > 0 && v[0] <= 100 {
			if !g.hasLevel || int(v[0]) < g.d.Level {
				g.d.Level = int(v[0])
			}
			g.hasLevel = true
		}
	}
	out := make([]batteryDevice, 0, len(order))
	for _, id := range order {
		g := byID[id]
		if !g.hasLevel { // pas de batterie connue de Windows (enceinte, PC…)
			continue
		}
		if g.devName != "" {
			g.d.Name = g.devName
		}
		g.d.Kind = batteryKind(g.d.Name)
		out = append(out, g.d)
	}
	return out
}

var pSetupDiGetDevicePropertyW = windows.NewLazySystemDLL("setupapi.dll").NewProc("SetupDiGetDevicePropertyW")

// devProp lit une propriété d'appareil brute (octets + type).
func devProp(set windows.DevInfo, info *windows.DevInfoData, key *windows.DEVPROPKEY) ([]byte, windows.DEVPROPTYPE) {
	buf := make([]byte, 64)
	var typ windows.DEVPROPTYPE
	var size uint32
	r, _, _ := pSetupDiGetDevicePropertyW.Call(uintptr(set), uintptr(unsafe.Pointer(info)), uintptr(unsafe.Pointer(key)),
		uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(unsafe.Pointer(&size)), 0)
	if r == 0 || int(size) > len(buf) {
		return nil, 0
	}
	return buf[:size], typ
}
