package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// ---------------------------------------------------------------------------
// Notifications web (Web Push) : le PC envoie lui-même ses notifications au
// service de notifications du téléphone (Apple, Google, Mozilla), sans
// serveur de l'éditeur ni compte. Le message est chiffré pour le téléphone
// (RFC 8291) : le service l'achemine sans pouvoir le lire. Chaque PC a sa
// propre paire de clés (VAPID, RFC 8292).
//
// L'iPhone n'accepte ces notifications que d'une page HTTPS installée sur
// l'écran d'accueil : une petite page fixe, publiée avec les versions
// (GitHub Pages), sert à les autoriser. Elle ne stocke rien et ne voit passer
// aucune notification ; l'abonnement revient au PC par le Wi-Fi.

// PushSub : un téléphone abonné.
type PushSub struct {
	ID       string    `json:"id"`
	Name     string    `json:"name,omitempty"`
	Endpoint string    `json:"endpoint"`
	P256dh   string    `json:"p256dh"`
	Auth     string    `json:"auth"`
	Added    time.Time `json:"added"`
}

type pushState struct {
	Key  string    `json:"key"` // clé privée VAPID (DER, base64)
	Subs []PushSub `json:"subs,omitempty"`
}

type pushStore struct {
	mu    sync.Mutex
	path  string
	st    pushState
	key   *ecdsa.PrivateKey
	codes map[string]pushCode // codes d'inscription à usage unique
}

type pushCode struct {
	name string
	exp  time.Time
}

var pushes = &pushStore{}

// pushRepo : dépôt des versions, dont la page GitHub accueille l'inscription.
const defaultPushRepo = "Mortyfly/declic-versions"

// pushPageURL : la page HTTPS d'inscription (modifiable à la compilation).
var pushPageURL = ""

// defaultPushPage : la page d'inscription du dépôt des versions officiel, sur
// le domaine du site (l'ancienne adresse github.io y redirige).
const defaultPushPage = "https://declic.run/notif/"

func pushPage() string {
	if pushPageURL != "" {
		return pushPageURL
	}
	repo := updateRepo
	if repo == "" {
		repo = defaultPushRepo
	}
	if repo == defaultPushRepo {
		return defaultPushPage
	}
	owner, name, ok := strings.Cut(repo, "/")
	if !ok {
		return ""
	}
	return "https://" + strings.ToLower(owner) + ".github.io/" + name + "/notif/"
}

func (p *pushStore) load() error {
	if p.path == "" {
		p.path = filepath.Join(dataDir(), "push.json")
	}
	if p.key != nil {
		return nil
	}
	if b, err := os.ReadFile(p.path); err == nil {
		_ = json.Unmarshal(b, &p.st)
	}
	if der, err := base64.StdEncoding.DecodeString(p.st.Key); err == nil && len(der) > 0 {
		if k, err := x509.ParseECPrivateKey(der); err == nil && k.Curve == elliptic.P256() {
			p.key = k
		}
	}
	if p.key == nil {
		k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return err
		}
		der, _ := x509.MarshalECPrivateKey(k)
		p.key, p.st.Key = k, base64.StdEncoding.EncodeToString(der)
		p.st.Subs = nil // nouvelle clé : les anciens abonnements ne valent plus
		return p.save()
	}
	return nil
}

func (p *pushStore) save() error {
	b, _ := json.MarshalIndent(p.st, "", "  ")
	_ = os.MkdirAll(filepath.Dir(p.path), 0o755)
	return writeFileAtomic(p.path, b)
}

// PublicKey : la clé publique VAPID, en base64url (format attendu par le navigateur).
func (p *pushStore) PublicKey() (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.load(); err != nil {
		return "", err
	}
	pub, err := p.key.PublicKey.ECDH()
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(pub.Bytes()), nil
}

func (p *pushStore) Subs() []PushSub {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.load() != nil {
		return nil
	}
	return append([]PushSub(nil), p.st.Subs...)
}

func (p *pushStore) Any() bool { return len(p.Subs()) > 0 }

// NewCode : un code d'inscription valable 30 minutes, pour un appareil nommé.
func (p *pushStore) NewCode(name string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.codes == nil {
		p.codes = map[string]pushCode{}
	}
	for c, v := range p.codes {
		if time.Now().After(v.exp) {
			delete(p.codes, c)
		}
	}
	c := randomHex(16)
	p.codes[c] = pushCode{name: name, exp: time.Now().Add(30 * time.Minute)}
	return c
}

// Enroll enregistre l'abonnement envoyé par la page d'inscription.
func (p *pushStore) Enroll(code string, sub PushSub) (PushSub, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	c, ok := p.codes[code]
	if !ok || time.Now().After(c.exp) {
		return sub, errors.New(T("lien d'activation expiré : le redemander depuis la télécommande"))
	}
	if err := checkPushSub(sub); err != nil {
		return sub, err
	}
	if err := p.load(); err != nil {
		return sub, err
	}
	delete(p.codes, code)
	sub.Name, sub.Added = c.name, time.Now()
	// Même téléphone réinscrit : l'ancien abonnement est remplacé.
	keep := p.st.Subs[:0]
	for _, s := range p.st.Subs {
		if s.Endpoint != sub.Endpoint && !(c.name != "" && s.Name == c.name) {
			keep = append(keep, s)
		}
	}
	sub.ID = randomHex(6)
	p.st.Subs = append(keep, sub)
	if len(p.st.Subs) > 20 {
		p.st.Subs = p.st.Subs[len(p.st.Subs)-20:]
	}
	return sub, p.save()
}

func (p *pushStore) Remove(id string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.load() != nil {
		return false
	}
	for i, s := range p.st.Subs {
		if s.ID == id {
			p.st.Subs = append(p.st.Subs[:i], p.st.Subs[i+1:]...)
			_ = p.save()
			return true
		}
	}
	return false
}

// checkPushSub : adresse HTTPS d'un service de notifications et clés valides.
func checkPushSub(s PushSub) error {
	u, err := url.Parse(s.Endpoint)
	if err != nil || u.Scheme != "https" || u.Host == "" || len(s.Endpoint) > 2048 {
		return errors.New(T("abonnement aux notifications invalide"))
	}
	pub, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(s.P256dh, "="))
	if err != nil || len(pub) != 65 {
		return errors.New(T("abonnement aux notifications invalide"))
	}
	if _, err := ecdh.P256().NewPublicKey(pub); err != nil {
		return errors.New(T("abonnement aux notifications invalide"))
	}
	if a, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(s.Auth, "=")); err != nil || len(a) != 16 {
		return errors.New(T("abonnement aux notifications invalide"))
	}
	return nil
}

// PushMsg : ce que la page affiche (titre, texte, lien au toucher, question).
type PushMsg struct {
	Title   string   `json:"title"`
	Body    string   `json:"body"`
	URL     string   `json:"url,omitempty"`
	Answer  string   `json:"answer,omitempty"` // adresse de réponse (question du PC)
	Choices []string `json:"choices,omitempty"`
	Tag     string   `json:"tag,omitempty"`
	Urgent  bool     `json:"-"`
}

var pushClient = &http.Client{Timeout: 20 * time.Second}

// errPushGone : le téléphone s'est désabonné (page supprimée, autorisation retirée).
var errPushGone = errors.New("abonnement expiré")

// Send envoie le message à tous les téléphones abonnés. Les abonnements
// expirés sont retirés. Erreur seulement si aucun téléphone ne l'a reçu.
func (p *pushStore) Send(m PushMsg) error {
	subs := p.Subs()
	if len(subs) == 0 {
		return errors.New(T("aucun téléphone n'a activé les notifications"))
	}
	p.mu.Lock()
	key := p.key
	p.mu.Unlock()
	payload, _ := json.Marshal(m)
	if len(payload) > 3800 { // limite des services : environ 4 Ko chiffrés
		r := []rune(m.Body)
		m.Body = string(r[:min(len(r), 1000)]) + "…"
		payload, _ = json.Marshal(m)
	}
	var firstErr error
	ok := 0
	for _, s := range subs {
		err := pushSend(key, s, payload, m.Urgent)
		switch {
		case err == nil:
			ok++
		case errors.Is(err, errPushGone):
			logf("notifications : %s s'est désabonné, retiré de la liste", s.Name)
			p.Remove(s.ID)
		default:
			logf("notifications : envoi à %s impossible (%v)", s.Name, err)
			if firstErr == nil {
				firstErr = err
			}
		}
	}
	if ok == 0 {
		if firstErr == nil {
			firstErr = errors.New(T("aucun téléphone n'a activé les notifications"))
		}
		return firstErr
	}
	return nil
}

func pushSend(key *ecdsa.PrivateKey, s PushSub, payload []byte, urgent bool) error {
	body, err := pushEncrypt(s, payload)
	if err != nil {
		return err
	}
	u, _ := url.Parse(s.Endpoint)
	jwt, err := vapidJWT(key, u.Scheme+"://"+u.Host, time.Now())
	if err != nil {
		return err
	}
	pub, _ := key.PublicKey.ECDH()
	req, _ := http.NewRequest("POST", s.Endpoint, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("TTL", "86400")
	if urgent {
		req.Header.Set("Urgency", "high")
	} else {
		req.Header.Set("Urgency", "normal")
	}
	req.Header.Set("Authorization", "vapid t="+jwt+", k="+base64.RawURLEncoding.EncodeToString(pub.Bytes()))
	resp, err := pushClient.Do(req)
	if err != nil {
		return fmt.Errorf(T("service de notifications injoignable : vérifier la connexion Internet du PC (%v)"), err)
	}
	defer resp.Body.Close()
	msg, _ := io.ReadAll(io.LimitReader(resp.Body, 500))
	switch {
	case resp.StatusCode < 300:
		return nil
	case resp.StatusCode == 404 || resp.StatusCode == 410:
		return errPushGone
	case resp.StatusCode == 429:
		return errors.New(T("trop de notifications d'un coup : réessayer dans quelques minutes"))
	}
	return fmt.Errorf(T("notification refusée par le service (%d) : %s"), resp.StatusCode, strings.TrimSpace(string(msg)))
}

// vapidJWT : jeton signé (ES256) qui prouve au service que le PC est bien
// celui que le téléphone a autorisé.
func vapidJWT(key *ecdsa.PrivateKey, aud string, now time.Time) (string, error) {
	enc := base64.RawURLEncoding
	h := enc.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`))
	claims, _ := json.Marshal(map[string]any{
		"aud": aud,
		"exp": now.Add(12 * time.Hour).Unix(),
		"sub": "https://github.com/" + defaultPushRepo,
	})
	signing := h + "." + enc.EncodeToString(claims)
	sum := sha256.Sum256([]byte(signing))
	r, s, err := ecdsa.Sign(rand.Reader, key, sum[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return signing + "." + enc.EncodeToString(sig), nil
}

// pushEncrypt chiffre le message pour le téléphone (RFC 8291, aes128gcm).
func pushEncrypt(s PushSub, plaintext []byte) ([]byte, error) {
	uaPubBytes, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(s.P256dh, "="))
	if err != nil {
		return nil, err
	}
	authSecret, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(s.Auth, "="))
	if err != nil {
		return nil, err
	}
	uaPub, err := ecdh.P256().NewPublicKey(uaPubBytes)
	if err != nil {
		return nil, err
	}
	asPriv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	return pushEncryptWith(asPriv, uaPub, authSecret, salt, plaintext)
}

func pushEncryptWith(asPriv *ecdh.PrivateKey, uaPub *ecdh.PublicKey, authSecret, salt, plaintext []byte) ([]byte, error) {
	shared, err := asPriv.ECDH(uaPub)
	if err != nil {
		return nil, err
	}
	asPub := asPriv.PublicKey().Bytes()
	prkKey, err := hkdf.Extract(sha256.New, shared, authSecret)
	if err != nil {
		return nil, err
	}
	info := "WebPush: info\x00" + string(uaPub.Bytes()) + string(asPub)
	ikm, err := hkdf.Expand(sha256.New, prkKey, info, 32)
	if err != nil {
		return nil, err
	}
	prk, err := hkdf.Extract(sha256.New, ikm, salt)
	if err != nil {
		return nil, err
	}
	cek, err := hkdf.Expand(sha256.New, prk, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Expand(sha256.New, prk, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	rec := append(append([]byte{}, plaintext...), 0x02) // dernier (et seul) enregistrement
	ct := gcm.Seal(nil, nonce, rec, nil)
	const rs = 4096
	out := make([]byte, 0, 16+4+1+len(asPub)+len(ct))
	out = append(out, salt...)
	out = binary.BigEndian.AppendUint32(out, rs)
	out = append(out, byte(len(asPub)))
	out = append(out, asPub...)
	return append(out, ct...), nil
}

// ---------------------------------------------------------------------------
// Prévenir le téléphone : notifications web si un téléphone les a activées,
// sinon ntfy (pour qui l'a réglé).

func phoneNotifyOn(cfg Config) bool { return pushes.Any() || strings.TrimSpace(cfg.NtfyTopic) != "" }

func phoneNotify(cfg Config, m NtfyMsg) error {
	if pushes.Any() {
		return pushes.Send(PushMsg{Title: m.Title, Body: m.Message, URL: m.Click, Urgent: m.Priority >= 4})
	}
	if strings.TrimSpace(cfg.NtfyTopic) == "" {
		return errors.New(T("notifications du téléphone non activées : Réglages de la télécommande › Notifications"))
	}
	return ntfyPublish(cfg, m)
}

// phoneNotifyFile : un fichier mis à disposition. Les notifications web ne
// portent pas de fichier : elles annoncent qu'il attend dans la télécommande.
func phoneNotifyFile(cfg Config, path, name string, size int64, m NtfyMsg, click string) error {
	if pushes.Any() {
		return pushes.Send(PushMsg{Title: m.Title, Body: name + T(" : dans la télécommande, rubrique « Reçu du PC »."), URL: click})
	}
	if size <= ntfyMaxAttachment {
		return ntfyAttach(cfg, path, name, m)
	}
	return ntfyPublish(cfg, NtfyMsg{Title: T("Fichier prêt sur le PC"), Message: name + T(" : à récupérer dans la télécommande Declic, sur le Wi-Fi de la maison."), Click: click})
}
