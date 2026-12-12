package main

import (
	"errors"
	"strings"
	"time"
)

// HID++ 2.0 (Logitech) : lecture seule de la batterie d'une souris ou d'un
// clavier, directement ou à travers un récepteur (Lightspeed, Bolt, Unifying).
// Écrit d'après la spécification publique de Logitech : un message court
// (0x10, 7 octets) ou long (0x11, 20 octets) = numéro d'appareil, index de
// fonction (« feature »), puis (fonction << 4 | identifiant du logiciel) et
// les paramètres. L'index 0 (IRoot) donne l'index de chaque fonction.

const (
	hidppShort = 0x10
	hidppLong  = 0x11
	hidppSWID  = 0x0A // identifiant de Déclic dans les réponses (0 = notification)

	featRoot           = 0x0000
	featDeviceName     = 0x0005
	featBatteryStatus  = 0x1000
	featBatteryVoltage = 0x1001
	featUnifiedBattery = 0x1004
)

var errHidppNoReply = errors.New("pas de réponse")

// hidppPort : un canal vers le matériel (le récepteur ou l'appareil branché).
type hidppPort interface {
	Write(report []byte) error
	// Read attend un rapport entrant (court ou long) au plus d pendant d.
	Read(d time.Duration) ([]byte, error)
}

type hidppDev struct {
	port  hidppPort
	index byte // 1 à 6 derrière un récepteur, 0xFF pour un appareil branché
	feats map[uint16]byte
}

// call envoie une requête longue et attend la réponse correspondante ; les
// notifications et réponses à d'autres requêtes sont ignorées.
func (d *hidppDev) call(feat byte, fn byte, params ...byte) ([]byte, error) {
	msg := make([]byte, 20)
	msg[0], msg[1], msg[2], msg[3] = hidppLong, d.index, feat, fn<<4|hidppSWID
	copy(msg[4:], params)
	if err := d.port.Write(msg); err != nil {
		return nil, err
	}
	deadline := time.Now().Add(900 * time.Millisecond)
	for {
		left := time.Until(deadline)
		if left <= 0 {
			return nil, errHidppNoReply
		}
		r, err := d.port.Read(left)
		if err != nil {
			return nil, err
		}
		if len(r) < 7 || (r[0] != hidppShort && r[0] != hidppLong) || r[1] != d.index {
			continue
		}
		// Erreur HID++ 1.0 (appareil absent, endormi…) : 0x8F, puis la requête.
		if r[2] == 0x8F && r[3] == feat && r[4] == msg[3] {
			return nil, errHidppNoReply
		}
		// Erreur HID++ 2.0 : 0xFF, puis la requête, puis le code.
		if r[2] == 0xFF && r[3] == feat && r[4] == msg[3] {
			return nil, errors.New("requête refusée")
		}
		if r[2] == feat && r[3] == msg[3] {
			return r[4:], nil
		}
	}
}

// feature renvoie l'index d'une fonction (0 : absente).
func (d *hidppDev) feature(id uint16) (byte, error) {
	if i, ok := d.feats[id]; ok {
		return i, nil
	}
	p, err := d.call(0, 0, byte(id>>8), byte(id))
	if err != nil {
		return 0, err
	}
	if d.feats == nil {
		d.feats = map[uint16]byte{}
	}
	d.feats[id] = p[0]
	return p[0], nil
}

// ping : vrai si un appareil HID++ 2.0 répond à cet emplacement.
func (d *hidppDev) ping() bool {
	p, err := d.call(0, 1, 0, 0, 0x5A)
	return err == nil && p[0] >= 2
}

func (d *hidppDev) name() string {
	i, err := d.feature(featDeviceName)
	if err != nil || i == 0 {
		return ""
	}
	p, err := d.call(i, 0)
	if err != nil {
		return ""
	}
	n := int(p[0])
	var b []byte
	for len(b) < n && len(b) < 64 {
		q, err := d.call(i, 1, byte(len(b)))
		if err != nil {
			break
		}
		chunk := q[:min(16, n-len(b))]
		if len(chunk) == 0 {
			break
		}
		b = append(b, chunk...)
	}
	return strings.TrimSpace(strings.TrimRight(string(b), "\x00"))
}

// kind : type d'appareil (fonction 0x0005, appel 2).
func (d *hidppDev) kind() string {
	i, err := d.feature(featDeviceName)
	if err != nil || i == 0 {
		return ""
	}
	p, err := d.call(i, 2)
	if err != nil {
		return ""
	}
	switch p[0] {
	case 0, 2:
		return "keyboard"
	case 3, 4, 5:
		return "mouse"
	case 8:
		return "headset"
	}
	return ""
}

type batteryReading struct {
	Level    int  // 0 à 100, -1 si inconnu
	Charging bool // en charge ou branché
	Full     bool
	Approx   bool // estimé (d'après la tension ou un palier)
}

// battery essaie, dans l'ordre, les trois façons dont les appareils Logitech
// donnent leur batterie.
func (d *hidppDev) battery() (batteryReading, error) {
	if i, err := d.feature(featUnifiedBattery); err == nil && i != 0 {
		if p, err := d.call(i, 1); err == nil {
			r := batteryReading{Level: int(p[0]), Charging: p[2] == 1 || p[2] == 2 || p[3] != 0, Full: p[2] == 3}
			if r.Level == 0 || r.Level > 100 { // pourcentage non fourni : palier
				r.Level, r.Approx = unifiedLevel(p[1]), true
			}
			return r, nil
		}
	} else if err != nil {
		return batteryReading{}, err
	}
	if i, err := d.feature(featBatteryStatus); err == nil && i != 0 {
		if p, err := d.call(i, 0); err == nil && p[0] <= 100 {
			return batteryReading{Level: int(p[0]), Charging: p[2] == 1 || p[2] == 2 || p[2] == 4, Full: p[2] == 3}, nil
		}
	}
	if i, err := d.feature(featBatteryVoltage); err == nil && i != 0 {
		if p, err := d.call(i, 0); err == nil {
			mv := int(p[0])<<8 | int(p[1])
			return batteryReading{Level: voltageLevel(mv), Charging: p[2]&0x80 != 0, Approx: true}, nil
		}
	}
	return batteryReading{Level: -1}, errors.New("batterie non lisible")
}

func unifiedLevel(flags byte) int {
	switch {
	case flags&8 != 0:
		return 100
	case flags&4 != 0:
		return 60
	case flags&2 != 0:
		return 20
	case flags&1 != 0:
		return 5
	}
	return -1
}

// voltageLevel : estimation du pourcentage d'un accu lithium-ion d'après sa
// tension (courbe de décharge générique, arrondie).
func voltageLevel(mv int) int {
	curve := [][2]int{{4150, 100}, {4050, 90}, {3980, 80}, {3920, 70}, {3870, 60}, {3820, 50}, {3790, 40}, {3760, 30}, {3730, 20}, {3690, 10}, {3600, 5}, {3500, 0}}
	if mv >= curve[0][0] {
		return 100
	}
	for k := 1; k < len(curve); k++ {
		hi, lo := curve[k-1], curve[k]
		if mv >= lo[0] {
			return lo[1] + (mv-lo[0])*(hi[1]-lo[1])/(hi[0]-lo[0])
		}
	}
	return 0
}
