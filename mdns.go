package main

import (
	"encoding/binary"
	"errors"
	"net"
	"os"
	"strings"
	"sync"
	"time"
	"unicode"
)

// ---------------------------------------------------------------------------
// Nom réseau du PC (mDNS / Bonjour) : l'iPhone et Android joignent le PC par
// « declic-nom.local » au lieu de son adresse IP, qui change quand la box en
// attribue une autre. Petit répondeur maison : il ne répond qu'à son nom.

var mdnsGroup = &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353}

// localName : nom .local propre à Déclic sur ce PC (minuscules, sans accents).
func localName() string {
	h, _ := os.Hostname()
	var b strings.Builder
	for _, r := range strings.ToLower(h) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '-' || r == '_' || r == ' ' || r == '.':
			b.WriteByte('-')
		case unicode.IsLetter(r):
			b.WriteRune(foldAccent(r))
		}
	}
	n := strings.Trim(b.String(), "-")
	if n == "" {
		n = "pc"
	}
	if len(n) > 40 {
		n = n[:40]
	}
	return "declic-" + n + ".local"
}

func foldAccent(r rune) rune {
	switch {
	case strings.ContainsRune("àâäáãå", r):
		return 'a'
	case strings.ContainsRune("éèêë", r):
		return 'e'
	case strings.ContainsRune("îïíì", r):
		return 'i'
	case strings.ContainsRune("ôöóòõ", r):
		return 'o'
	case strings.ContainsRune("ûüúù", r):
		return 'u'
	case r == 'ç':
		return 'c'
	case r == 'ñ':
		return 'n'
	}
	return 'x'
}

// dnsName découpe un nom DNS en étiquettes (pas de compression : pour les
// questions, les clients mDNS n'en utilisent pas en pratique ; sinon on suit).
func readName(msg []byte, off int) (string, int, error) {
	var labels []string
	jumped, end := false, 0
	for hops := 0; hops < 20; hops++ {
		if off >= len(msg) {
			return "", 0, errors.New("nom tronqué")
		}
		l := int(msg[off])
		switch {
		case l == 0:
			if !jumped {
				end = off + 1
			}
			return strings.Join(labels, "."), end, nil
		case l&0xC0 == 0xC0:
			if off+1 >= len(msg) {
				return "", 0, errors.New("pointeur tronqué")
			}
			if !jumped {
				end = off + 2
			}
			jumped = true
			off = int(binary.BigEndian.Uint16(msg[off:]) & 0x3FFF)
		default:
			if off+1+l > len(msg) {
				return "", 0, errors.New("étiquette tronquée")
			}
			labels = append(labels, string(msg[off+1:off+1+l]))
			off += 1 + l
		}
	}
	return "", 0, errors.New("boucle de pointeurs")
}

func appendName(b []byte, name string) []byte {
	for _, l := range strings.Split(strings.TrimSuffix(name, "."), ".") {
		b = append(b, byte(len(l)))
		b = append(b, l...)
	}
	return append(b, 0)
}

// mdnsQuestion : une question reçue qui nous concerne.
type mdnsQuestion struct {
	ID      uint16
	Unicast bool // bit « QU » : répondre directement au demandeur
}

// parseMDNSQuery renvoie la question si le paquet demande l'adresse IPv4 de name.
func parseMDNSQuery(msg []byte, name string) (mdnsQuestion, bool) {
	if len(msg) < 12 || msg[2]&0x80 != 0 { // réponse, pas question
		return mdnsQuestion{}, false
	}
	qd := int(binary.BigEndian.Uint16(msg[4:]))
	off := 12
	for i := 0; i < qd && i < 16; i++ {
		n, next, err := readName(msg, off)
		if err != nil || next+4 > len(msg) {
			return mdnsQuestion{}, false
		}
		qtype := binary.BigEndian.Uint16(msg[next:])
		qclass := binary.BigEndian.Uint16(msg[next+2:])
		off = next + 4
		if strings.EqualFold(n, strings.TrimSuffix(name, ".")) && (qtype == 1 || qtype == 255) && qclass&0x7FFF == 1 {
			return mdnsQuestion{ID: binary.BigEndian.Uint16(msg[0:]), Unicast: qclass&0x8000 != 0}, true
		}
	}
	return mdnsQuestion{}, false
}

// buildMDNSAnswer : réponse faisant autorité, une adresse IPv4 par enregistrement.
func buildMDNSAnswer(id uint16, name string, ips []net.IP) []byte {
	b := make([]byte, 12, 64)
	binary.BigEndian.PutUint16(b[0:], id)
	binary.BigEndian.PutUint16(b[2:], 0x8400) // réponse, fait autorité
	binary.BigEndian.PutUint16(b[6:], uint16(len(ips)))
	for _, ip := range ips {
		b = appendName(b, name)
		b = binary.BigEndian.AppendUint16(b, 1)      // A
		b = binary.BigEndian.AppendUint16(b, 0x8001) // IN + « cache-flush »
		b = binary.BigEndian.AppendUint32(b, 120)    // TTL
		b = binary.BigEndian.AppendUint16(b, 4)
		b = append(b, ip.To4()...)
	}
	return b
}

type mdnsResponder struct {
	mu     sync.Mutex
	conns  []*net.UDPConn
	stop   chan struct{}
	recent map[string]time.Time // questions déjà traitées (plusieurs sockets les reçoivent)
}

// seen évite de répondre plusieurs fois à la même question.
func (m *mdnsResponder) seen(from *net.UDPAddr, msg []byte) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.recent == nil {
		m.recent = map[string]time.Time{}
	}
	k := from.String() + string(msg)
	now := time.Now()
	for kk, t := range m.recent {
		if now.Sub(t) > time.Second {
			delete(m.recent, kk)
		}
	}
	if t, ok := m.recent[k]; ok && now.Sub(t) < time.Second {
		return true
	}
	m.recent[k] = now
	return false
}

// answerIPs : l'adresse du PC sur le réseau du demandeur (même sous-réseau).
func answerIPs(peer net.IP) []net.IP {
	var all, same []net.IP
	ifaces, _ := net.Interfaces()
	for i := range ifaces {
		if ifaces[i].Flags&net.FlagUp == 0 || ifaces[i].Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := ifaces[i].Addrs()
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok || ipn.IP.To4() == nil || ipn.IP.IsLinkLocalUnicast() {
				continue
			}
			all = append(all, ipn.IP.To4())
			if peer != nil && ipn.Contains(peer) {
				same = append(same, ipn.IP.To4())
			}
		}
	}
	if len(same) > 0 {
		return same
	}
	if len(all) > 2 {
		all = all[:2]
	}
	return all
}

var mdns = &mdnsResponder{}

// ipv4On : adresses IPv4 utiles d'une interface (celle où la question est arrivée).
func ipv4On(ifc *net.Interface) []net.IP {
	var out []net.IP
	addrs, _ := ifc.Addrs()
	for _, a := range addrs {
		if ipn, ok := a.(*net.IPNet); ok && ipn.IP.To4() != nil && !ipn.IP.IsLinkLocalUnicast() && !ipn.IP.IsLoopback() {
			out = append(out, ipn.IP.To4())
		}
	}
	return out
}

// Start écoute sur chaque interface réseau active ; relancé quand le réseau change.
func (m *mdnsResponder) Start() {
	m.Stop()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stop = make(chan struct{})
	name := localName()
	ifaces, _ := net.Interfaces()
	for i := range ifaces {
		ifc := ifaces[i]
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagMulticast == 0 || ifc.Flags&net.FlagLoopback != 0 || len(ipv4On(&ifc)) == 0 {
			continue
		}
		c, err := net.ListenMulticastUDP("udp4", &ifc, mdnsGroup)
		if err != nil {
			logf("nom réseau : écoute impossible sur %s : %v", ifc.Name, err)
			continue
		}
		m.conns = append(m.conns, c)
		go m.serve(c, name, m.stop)
		// Annonce : les appareils qui avaient l'ancienne adresse en cache la remplacent.
		_, _ = c.WriteToUDP(buildMDNSAnswer(0, name, ipv4On(&ifc)), mdnsGroup)
	}
	if len(m.conns) > 0 {
		logf("nom réseau : %s (%d interface(s))", name, len(m.conns))
	} else {
		logf("nom réseau : aucune interface utilisable (le téléphone utilisera l'adresse IP)")
	}
}

func (m *mdnsResponder) serve(c *net.UDPConn, name string, stop chan struct{}) {
	buf := make([]byte, 1500)
	for {
		n, from, err := c.ReadFromUDP(buf)
		if err != nil {
			select {
			case <-stop:
				return
			default:
			}
			time.Sleep(200 * time.Millisecond)
			continue
		}
		q, ok := parseMDNSQuery(buf[:n], name)
		if !ok {
			continue
		}
		ips := answerIPs(from.IP)
		if len(ips) == 0 || m.seen(from, buf[:n]) {
			continue
		}
		dst := mdnsGroup
		if q.Unicast || from.Port != 5353 {
			dst = from // question « unicast » ou client simple (port aléatoire)
		}
		id := uint16(0)
		if from.Port != 5353 {
			id = q.ID
		}
		_, _ = c.WriteToUDP(buildMDNSAnswer(id, name, ips), dst)
	}
}

func (m *mdnsResponder) Stop() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.stop != nil {
		close(m.stop)
		m.stop = nil
	}
	for _, c := range m.conns {
		_ = c.Close()
	}
	m.conns = nil
}

// watchNetwork relance le répondeur quand les adresses du PC changent
// (Wi-Fi différent, nouvelle adresse donnée par la box…).
func (m *mdnsResponder) watchNetwork(onChange func(old, cur string)) {
	last := strings.Join(lanAddresses(), ",")
	for {
		time.Sleep(15 * time.Second)
		cur := strings.Join(lanAddresses(), ",")
		if cur != last {
			logf("réseau : adresses %q → %q", last, cur)
			m.Start()
			if onChange != nil {
				onChange(last, cur)
			}
			last = cur
		}
	}
}
