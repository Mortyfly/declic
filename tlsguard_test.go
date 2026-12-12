package main

import (
	"io"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestTLSRefusingListener(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "ok") })}
	go func() { _ = srv.Serve(tlsRefusingListener{ln}) }()
	defer srv.Close()

	// Une poignée de main TLS : connexion fermée sans rien renvoyer.
	c, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	_, _ = c.Write([]byte{0x16, 0x03, 0x01, 0x00, 0x05, 1, 2, 3, 4, 5})
	_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
	b, err := io.ReadAll(c)
	c.Close()
	if len(b) != 0 {
		t.Fatalf("réponse inattendue à une poignée TLS : %q (%v)", b, err)
	}

	// Le http normal marche toujours, y compris en keep-alive.
	for i := 0; i < 3; i++ {
		r, err := http.Get("http://" + ln.Addr().String() + "/")
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(r.Body)
		r.Body.Close()
		if string(body) != "ok" {
			t.Fatalf("http : %q", body)
		}
	}
}
