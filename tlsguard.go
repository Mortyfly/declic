package main

import (
	"bufio"
	"net"
	"sync"
)

// Le pont téléphone parle en http simple (adresse locale, pas de certificat
// possible). Safari tente parfois d'abord https sur la même adresse : sans
// réponse claire, il affiche une erreur au lieu de revenir à http. Une
// connexion qui commence par une poignée de main TLS (octet 0x16) est donc
// fermée tout de suite, ce qui laisse le navigateur se rabattre sur http.

type tlsRefusingListener struct{ net.Listener }

func (l tlsRefusingListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return &peekConn{Conn: c, r: bufio.NewReader(c)}, nil
}

type peekConn struct {
	net.Conn
	r    *bufio.Reader
	once sync.Once
	tls  bool
}

func (c *peekConn) Read(p []byte) (int, error) {
	c.once.Do(func() {
		if b, err := c.r.Peek(1); err == nil && b[0] == 0x16 {
			c.tls = true
			_ = c.Conn.Close()
		}
	})
	if c.tls {
		return 0, net.ErrClosed
	}
	return c.r.Read(p)
}
