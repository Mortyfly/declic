package main

import (
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ---------------------------------------------------------------------------
// Saisie depuis l'iPhone : un raccourci qui demande un texte (étape
// « Demander » ou variable {{entrée}}) ouvre un champ sur la télécommande
// au lieu d'une fenêtre sur le PC.

func shortcutInput(sc *Shortcut) (bool, string) {
	for _, a := range sc.Actions {
		if a.Type == "ask" {
			p := strings.TrimSpace(a.Params["prompt"])
			if p == "" {
				p = "Texte :"
			}
			return true, p
		}
		for _, v := range a.Params {
			l := strings.ToLower(v)
			if strings.Contains(l, "{{entrée}}") || strings.Contains(l, "{{entree}}") {
				return true, "Texte à envoyer :"
			}
		}
	}
	return false, ""
}

// ---------------------------------------------------------------------------
// Alimentation : éteindre, redémarrer, veille depuis l'iPhone ; infos pour
// le réveil par le réseau (Wake-on-LAN), qui se fait forcément depuis un
// autre appareil puisque le PC éteint ne répond plus.

type WolInfo struct {
	IP        string `json:"ip"`
	MAC       string `json:"mac"`
	Broadcast string `json:"broadcast"`
	Iface     string `json:"iface"`
	Wired     bool   `json:"wired"`
}

func wolInfo() WolInfo {
	lan := lanAddresses()
	if len(lan) == 0 {
		return WolInfo{}
	}
	ifaces, _ := net.Interfaces()
	for _, ifc := range ifaces {
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok || ipn.IP.String() != lan[0] {
				continue
			}
			ip4 := ipn.IP.To4()
			bc := make(net.IP, 4)
			mask := ipn.Mask
			if len(mask) == 16 {
				mask = mask[12:]
			}
			for i := 0; i < 4 && len(mask) == 4; i++ {
				bc[i] = ip4[i] | ^mask[i]
			}
			n := strings.ToLower(ifc.Name)
			wired := !strings.Contains(n, "wi-fi") && !strings.Contains(n, "wifi") && !strings.Contains(n, "wlan") && !strings.Contains(n, "sans fil") && !strings.Contains(n, "wireless")
			return WolInfo{IP: lan[0], MAC: strings.ToUpper(ifc.HardwareAddr.String()), Broadcast: bc.String(), Iface: ifc.Name, Wired: wired}
		}
	}
	return WolInfo{IP: lan[0]}
}

var powerOps = map[string]string{
	"shutdown": "Arrêt du PC dans 15 secondes.",
	"restart":  "Redémarrage du PC dans 15 secondes.",
	"sleep":    "Mise en veille du PC.",
	"lock":     "PC verrouillé.",
	"cancel":   "Arrêt annulé.",
}

// Arrêt et redémarrage différés : Déclic tient lui-même le compte à rebours
// (en mémoire seulement). Annuler marche donc toujours, un nouvel ordre
// remplace l'ancien, et rien ne peut être rejoué après un rallumage.
const powerDelay = 15 * time.Second

var startedAt = time.Now()

var power struct {
	mu    sync.Mutex
	timer *time.Timer
	op    string
	at    time.Time
	seq   int
}

// schedulePower prépare l'arrêt ou le redémarrage ; renvoie l'ordre remplacé.
func schedulePower(op string, delay time.Duration) (replaced string) {
	power.mu.Lock()
	defer power.mu.Unlock()
	if power.timer != nil && power.timer.Stop() {
		replaced = power.op
	}
	power.seq++
	seq := power.seq
	power.op, power.at = op, time.Now().Add(delay)
	power.timer = time.AfterFunc(delay, func() {
		power.mu.Lock()
		ok := power.seq == seq && power.op == op
		power.timer, power.op = nil, ""
		power.mu.Unlock()
		if ok {
			logf("alimentation : %s maintenant", op)
			_ = plat.System(op)
		}
	})
	return replaced
}

// cancelPower annule l'ordre en attente ; false s'il n'y en avait pas.
func cancelPower() bool {
	power.mu.Lock()
	defer power.mu.Unlock()
	had := power.timer != nil && power.timer.Stop()
	power.seq++
	power.timer, power.op = nil, ""
	return had
}

// PendingPower : l'ordre en attente et le temps restant.
func PendingPower() (string, time.Duration) {
	power.mu.Lock()
	defer power.mu.Unlock()
	if power.op == "" {
		return "", 0
	}
	return power.op, time.Until(power.at)
}

func (b *Bridge) hPower(w http.ResponseWriter, r *http.Request) {
	op := r.PathValue("op")
	msg, ok := powerOps[op]
	if !ok && op != "status" {
		http.Error(w, T("Commande inconnue."), 404)
		return
	}
	if op == "status" {
		pop, left := PendingPower()
		writeJSON(w, 200, map[string]any{"op": pop, "left": int(left.Seconds() + 0.5)})
		return
	}
	if b.app.store.Config().NoPowerButtons {
		http.Error(w, T("Les boutons d'alimentation sont désactivés sur le PC (onglet Téléphone)."), 403)
		return
	}
	// Une demande ancienne (partie avant un arrêt, arrivée après le
	// rallumage, ou gardée par le téléphone) n'est jamais exécutée.
	if op != "cancel" {
		at, err := strconv.ParseInt(r.Header.Get("X-Declic-At"), 10, 64)
		if err != nil || time.Since(time.UnixMilli(at)).Abs() > 45*time.Second || time.Since(startedAt) < 20*time.Second && (op == "shutdown" || op == "restart") {
			logf("alimentation depuis le téléphone : %s ignoré (demande ancienne)", op)
			http.Error(w, T("Demande trop ancienne : rien n'a été fait. Réessayer."), 409)
			return
		}
	}
	switch op {
	case "shutdown", "restart":
		replaced := schedulePower(op, powerDelay)
		if replaced != "" && replaced != op {
			msg = map[string]string{"shutdown": T("Arrêt du PC dans 15 secondes, à la place du redémarrage."), "restart": T("Redémarrage du PC dans 15 secondes, à la place de l'arrêt.")}[op]
		}
		plat.Notify(appName, T(msg)+" "+T("Demandé depuis le téléphone. Pour annuler : le téléphone, ou le menu de l'icône Déclic."))
	case "cancel":
		had := cancelPower()
		_ = plat.System("cancel_shutdown") // un arrêt lancé autrement (shutdown /t)
		if !had {
			msg = "Aucun arrêt en attente."
		} else {
			plat.Notify(appName, T("Arrêt annulé depuis le téléphone."))
		}
	default:
		if err := plat.System(op); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
	}
	b.event(r, "power", op)
	logf("alimentation depuis le téléphone : %s", op)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	fmt.Fprint(w, T(msg))
}
