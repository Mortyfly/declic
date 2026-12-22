package main

import (
	"strings"
	"testing"
	"time"
)

// Faux récepteur Logitech : répond comme une souris HID++ 2.0 à l'adresse 1.
type fakeHidpp struct {
	feats   map[uint16]byte // fonction → index
	present map[byte]bool
	replies [][]byte
	unified []byte // réponse de get_status (0x1004)
}

func (f *fakeHidpp) Write(m []byte) error {
	dev, feat, fnsw := m[1], m[2], m[3]
	if !f.present[dev] {
		f.replies = append(f.replies, []byte{0x10, dev, 0x8F, feat, fnsw, 0x09, 0})
		return nil
	}
	r := make([]byte, 20)
	r[0], r[1], r[2], r[3] = 0x11, dev, feat, fnsw
	switch {
	case feat == 0 && fnsw>>4 == 0: // IRoot.getFeature
		r[4] = f.feats[uint16(m[4])<<8|uint16(m[5])]
	case feat == 0 && fnsw>>4 == 1: // IRoot.ping
		r[4], r[5], r[6] = 4, 2, m[6]
	case feat == f.feats[featDeviceName] && fnsw>>4 == 0:
		r[4] = 14
	case feat == f.feats[featDeviceName] && fnsw>>4 == 1:
		copy(r[4:], "PRO X Wireless"[m[4]:])
	case feat == f.feats[featDeviceName] && fnsw>>4 == 2:
		r[4] = 3
	case feat == f.feats[featUnifiedBattery] && fnsw>>4 == 1:
		copy(r[4:], f.unified)
	}
	// Une notification sans rapport arrive avant la réponse : elle est ignorée.
	f.replies = append(f.replies, []byte{0x11, dev, 0x04, 0x00, 1, 2, 3}, r)
	return nil
}

func (f *fakeHidpp) Read(time.Duration) ([]byte, error) {
	if len(f.replies) == 0 {
		return nil, errHidppNoReply
	}
	r := f.replies[0]
	f.replies = f.replies[1:]
	return r, nil
}

func TestHidppMouse(t *testing.T) {
	f := &fakeHidpp{feats: map[uint16]byte{featDeviceName: 3, featUnifiedBattery: 7}, present: map[byte]bool{1: true}, unified: []byte{85, 4, 0, 0}}
	if (&hidppDev{port: f, index: 2}).ping() {
		t.Fatal("emplacement vide pris pour un appareil")
	}
	d := &hidppDev{port: f, index: 1}
	if !d.ping() {
		t.Fatal("souris non trouvée")
	}
	if n := d.name(); n != "PRO X Wireless" {
		t.Errorf("nom : %q", n)
	}
	if k := d.kind(); k != "mouse" {
		t.Errorf("type : %q", k)
	}
	b, err := d.battery()
	if err != nil || b.Level != 85 || b.Charging || b.Approx {
		t.Errorf("batterie : %+v %v", b, err)
	}
	// En charge, sans pourcentage : palier « bon » → environ 60 %.
	f.unified = []byte{0, 4, 1, 1}
	b, _ = d.battery()
	if b.Level != 60 || !b.Charging || !b.Approx {
		t.Errorf("palier en charge : %+v", b)
	}
}

func TestVoltageLevel(t *testing.T) {
	for mv, want := range map[int]int{4200: 100, 4150: 100, 3820: 50, 3845: 55, 3500: 0, 3000: 0} {
		if got := voltageLevel(mv); got != want {
			t.Errorf("%d mV : %d %%, attendu %d", mv, got, want)
		}
	}
}

func TestBatteryStoreAlerts(t *testing.T) {
	s := newBatteryStore()
	now := time.Now()
	mouse := batteryDevice{ID: "m", Name: "Souris", Level: 40, Connected: true}
	if low := s.merge([]batteryDevice{mouse}, now, 15); len(low) != 0 {
		t.Fatal("alerte à 40 %")
	}
	mouse.Level = 14
	if low := s.merge([]batteryDevice{mouse}, now, 15); len(low) != 1 {
		t.Fatal("pas d'alerte à 14 %")
	}
	mouse.Level = 12
	if low := s.merge([]batteryDevice{mouse}, now, 15); len(low) != 0 {
		t.Fatal("alerte répétée")
	}
	if got := s.takeLow(); len(got) != 1 || s.takeLow() != nil {
		t.Fatalf("alertes en attente : %v", got)
	}
	// Recharge puis nouvelle décharge : l'alerte revient.
	mouse.Charging = true
	s.merge([]batteryDevice{mouse}, now, 15)
	mouse.Charging, mouse.Level = false, 10
	if low := s.merge([]batteryDevice{mouse}, now, 15); len(low) != 1 {
		t.Fatal("alerte non réarmée après la charge")
	}
	// Absent de la lecture suivante : gardé, non connecté, même niveau.
	s.merge(nil, now, 15)
	l := s.list()
	if len(l) != 1 || l[0].Connected || l[0].Level != 10 {
		t.Fatalf("dernier niveau connu : %+v", l)
	}
	// Lecture sans niveau : l'ancien est gardé.
	mouse.Level = -1
	s.merge([]batteryDevice{mouse}, now, 15)
	if s.list()[0].Level != 10 {
		t.Fatal("niveau perdu")
	}
}

func TestBatteryNames(t *testing.T) {
	if n := cleanBTName("WH-1000XM4 Hands-Free AG"); n != "WH-1000XM4" {
		t.Errorf("nom Bluetooth : %q", n)
	}
	for name, want := range map[string]string{"Xbox Wireless Controller": "gamepad", "WH-1000XM4": "headset", "MX Master 3S": "mouse", "MX Keys": "keyboard", "Truc": "other"} {
		if k := batteryKind(name); k != want {
			t.Errorf("%s : %s, attendu %s", name, k, want)
		}
	}
}

func TestBatteryStorePersist(t *testing.T) {
	path := t.TempDir() + "/batteries.json"
	s := newBatteryStore()
	s.merge([]batteryDevice{{ID: "m", Name: "Souris", Level: 85, Connected: true}, {ID: "x", Name: "Sans niveau", Level: -1}}, time.Now(), 15)
	s.save(path)
	r := newBatteryStore()
	r.load(path)
	l := r.list()
	if len(l) != 1 || l[0].Level != 85 || l[0].Connected {
		t.Fatalf("relu : %+v", l)
	}
}

// Le widget doit être connu des deux côtés : la liste du serveur (sinon il
// est retiré de la page à l'enregistrement) et celle de l'interface.
func TestBatteriesWidgetRegistered(t *testing.T) {
	if !isWidgetItem("w:batteries") {
		t.Fatal("widget absent de widgetKinds")
	}
	b, err := webFS.ReadFile("web/editor-buttons.js")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "batteries: { name:") {
		t.Fatal("widget absent de WIDGETS (editor-buttons.js)")
	}
}

// Chaque widget de l'interface est accepté par le serveur, et inversement.
func TestWidgetListsMatch(t *testing.T) {
	b, err := webFS.ReadFile("web/editor-buttons.js")
	if err != nil {
		t.Fatal(err)
	}
	js := string(b)
	start := strings.Index(js, "const WIDGETS = {")
	end := strings.Index(js[start:], "\n};")
	block := js[start : start+end]
	for _, k := range widgetKinds {
		if !strings.Contains(block, "\n  "+k+": {") {
			t.Errorf("widget %q accepté par le serveur mais absent de l'interface", k)
		}
	}
	for _, line := range strings.Split(block, "\n")[1:] {
		k, _, ok := strings.Cut(strings.TrimSpace(line), ":")
		if ok && k != "" && !isWidgetItem("w:"+k) {
			t.Errorf("widget %q de l'interface refusé par le serveur", k)
		}
	}
}

// Deux casques associés du même nom : un seul affiché, celui connecté, puis
// le dernier vu connecté quand aucun ne l'est.
func TestBatteryTwins(t *testing.T) {
	s := newBatteryStore()
	t0 := time.Now()
	a := batteryDevice{ID: "a", Name: "WH-1000XM4", Kind: "headset", Level: 90}
	b := batteryDevice{ID: "b", Name: "WH-1000XM4", Kind: "headset", Level: 100, Connected: true}
	pad := batteryDevice{ID: "x", Name: "Xbox Wireless Controller", Kind: "gamepad", Level: 97}
	s.merge([]batteryDevice{a, b, pad}, t0, 15)
	v := s.visible()
	if len(v) != 2 || v[0].ID != "b" || !v[0].Connected {
		t.Fatalf("connecté : %+v", v)
	}
	b.Connected = false
	s.merge([]batteryDevice{a, b, pad}, t0.Add(time.Minute), 15)
	if v := s.visible(); len(v) != 2 || v[0].ID != "b" && v[1].ID != "b" {
		t.Fatalf("dernier vu : %+v", v)
	}
}

// Un appareil qui ne répond jamais ne bloque ni la page, ni les suivantes.
func TestBatteriesNeverBlock(t *testing.T) {
	old, wait := batteryRead, batteryWait
	hold := make(chan struct{})
	batteryRead, batteryWait = func() []batteryDevice { <-hold; return nil }, 40*time.Millisecond
	done := batteryRun
	defer func() {
		close(hold)
		batteryMu.Lock()
		done = batteryRun
		batteryMu.Unlock()
		if done != nil {
			<-done
		}
		batteryRead, batteryWait = old, wait
	}()
	for range 3 {
		if t0 := time.Now(); batteriesNow(0) == nil && time.Since(t0) > time.Second {
			t.Fatal("la page attend l'appareil")
		} else if time.Since(t0) > time.Second {
			t.Fatal("trop long")
		}
	}
}

func TestBatteryReadPanic(t *testing.T) {
	t.Setenv("DECLIC_DATA", t.TempDir())
	old := batteryRead
	defer func() { batteryRead = old }()
	batteryRead = func() []batteryDevice { panic("pilote en panne") }
	batteriesNow(0)
	for range 100 {
		batteryMu.Lock()
		done := batteryRun == nil
		batteryMu.Unlock()
		if done {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("la lecture en panne bloque les suivantes")
}
