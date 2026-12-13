package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// Le téléphone (côté navigateur) : déchiffre comme le ferait le service worker.
func pushDecrypt(t *testing.T, ua *ecdh.PrivateKey, auth, body []byte) []byte {
	t.Helper()
	salt, rs, idlen := body[:16], binary.BigEndian.Uint32(body[16:20]), int(body[20])
	if rs != 4096 || idlen != 65 {
		t.Fatalf("en-tête : rs=%d idlen=%d", rs, idlen)
	}
	asPub, err := ecdh.P256().NewPublicKey(body[21 : 21+idlen])
	if err != nil {
		t.Fatal(err)
	}
	shared, _ := ua.ECDH(asPub)
	prkKey, _ := hkdf.Extract(sha256.New, shared, auth)
	ikm, _ := hkdf.Expand(sha256.New, prkKey, "WebPush: info\x00"+string(ua.PublicKey().Bytes())+string(asPub.Bytes()), 32)
	prk, _ := hkdf.Extract(sha256.New, ikm, salt)
	cek, _ := hkdf.Expand(sha256.New, prk, "Content-Encoding: aes128gcm\x00", 16)
	nonce, _ := hkdf.Expand(sha256.New, prk, "Content-Encoding: nonce\x00", 12)
	blk, _ := aes.NewCipher(cek)
	gcm, _ := cipher.NewGCM(blk)
	pt, err := gcm.Open(nil, nonce, body[21+idlen:], nil)
	if err != nil {
		t.Fatalf("déchiffrement : %v", err)
	}
	if pt[len(pt)-1] != 0x02 {
		t.Fatalf("délimiteur : %x", pt[len(pt)-1])
	}
	return pt[:len(pt)-1]
}

func newPhone(t *testing.T, endpoint string) (*ecdh.PrivateKey, []byte, PushSub) {
	ua, _ := ecdh.P256().GenerateKey(rand.Reader)
	auth := make([]byte, 16)
	_, _ = rand.Read(auth)
	enc := base64.RawURLEncoding
	return ua, auth, PushSub{Endpoint: endpoint, P256dh: enc.EncodeToString(ua.PublicKey().Bytes()), Auth: enc.EncodeToString(auth)}
}

func TestPushEncryptRoundTrip(t *testing.T) {
	ua, auth, sub := newPhone(t, "https://push.example/x")
	msg := []byte(`{"title":"Declic","body":"Bonjour 👋"}`)
	body, err := pushEncrypt(sub, msg)
	if err != nil {
		t.Fatal(err)
	}
	if got := pushDecrypt(t, ua, auth, body); string(got) != string(msg) {
		t.Fatalf("message : %q", got)
	}
}

func TestVapidJWT(t *testing.T) {
	p := &pushStore{path: filepath.Join(t.TempDir(), "push.json")}
	if _, err := p.PublicKey(); err != nil {
		t.Fatal(err)
	}
	tok, err := vapidJWT(p.key, "https://web.push.apple.com", time.Unix(1_800_000_000, 0))
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		t.Fatalf("jeton : %s", tok)
	}
	var claims map[string]any
	raw, _ := base64.RawURLEncoding.DecodeString(parts[1])
	_ = json.Unmarshal(raw, &claims)
	if claims["aud"] != "https://web.push.apple.com" || !strings.HasPrefix(claims["sub"].(string), "https://") {
		t.Fatalf("contenu : %v", claims)
	}
	sig, _ := base64.RawURLEncoding.DecodeString(parts[2])
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if len(sig) != 64 || !ecdsa.Verify(&p.key.PublicKey, sum[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		t.Fatal("signature invalide")
	}
	// La clé est gardée d'un lancement à l'autre.
	k1, _ := p.PublicKey()
	p2 := &pushStore{path: p.path}
	if k2, _ := p2.PublicKey(); k2 != k1 {
		t.Fatal("clé régénérée")
	}
}

func TestPushEnrollAndSend(t *testing.T) {
	var mu sync.Mutex
	var got []string
	gone := false
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		defer mu.Unlock()
		if r.Header.Get("Content-Encoding") != "aes128gcm" || !strings.HasPrefix(r.Header.Get("Authorization"), "vapid t=") || r.Header.Get("TTL") == "" {
			w.WriteHeader(400)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/old") && gone {
			w.WriteHeader(410)
			return
		}
		if len(b) < 100 {
			w.WriteHeader(400)
			return
		}
		got = append(got, r.URL.Path)
		w.WriteHeader(201)
	}))
	defer srv.Close()
	old := pushClient
	pushClient = srv.Client()
	defer func() { pushClient = old }()

	p := &pushStore{path: filepath.Join(t.TempDir(), "push.json")}
	_, _, sub := newPhone(t, srv.URL+"/a")
	if _, err := p.Enroll("inconnu", sub); err == nil {
		t.Fatal("code inconnu accepté")
	}
	code := p.NewCode("iPhone")
	if _, err := p.Enroll(code, PushSub{Endpoint: "http://pas-https/x", P256dh: sub.P256dh, Auth: sub.Auth}); err == nil {
		t.Fatal("adresse non HTTPS acceptée")
	}
	if _, err := p.Enroll(code, sub); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Enroll(code, sub); err == nil {
		t.Fatal("code réutilisé")
	}
	_, _, sub2 := newPhone(t, srv.URL+"/old")
	if _, err := p.Enroll(p.NewCode("iPad"), sub2); err != nil {
		t.Fatal(err)
	}
	if n := len(p.Subs()); n != 2 {
		t.Fatalf("abonnés : %d", n)
	}
	if err := p.Send(PushMsg{Title: "T", Body: "B"}); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("envois : %v", got)
	}
	// Téléphone désabonné (410) : retiré, les autres reçoivent toujours.
	gone = true
	if err := p.Send(PushMsg{Title: "T", Body: strings.Repeat("x", 9000)}); err != nil {
		t.Fatal(err)
	}
	if s := p.Subs(); len(s) != 1 || s[0].Name != "iPhone" {
		t.Fatalf("après 410 : %v", s)
	}
	// Réinscription du même appareil : remplace l'ancienne.
	_, _, sub3 := newPhone(t, srv.URL+"/b")
	if _, err := p.Enroll(p.NewCode("iPhone"), sub3); err != nil {
		t.Fatal(err)
	}
	if s := p.Subs(); len(s) != 1 || !strings.HasSuffix(s[0].Endpoint, "/b") {
		t.Fatalf("réinscription : %v", s)
	}
}

func TestPushPage(t *testing.T) {
	old := updateRepo
	defer func() { updateRepo = old }()
	updateRepo = "Mortyfly/declic-versions"
	if got := pushPage(); got != "https://declic.run/notif/" {
		t.Fatal(got)
	}
	updateRepo = "Quelqu-un/autre-depot"
	if got := pushPage(); got != "https://quelqu-un.github.io/autre-depot/notif/" {
		t.Fatal(got)
	}
}
