package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ---------------------------------------------------------------------------
// Contrôle direct de Discord (RPC local), comme Touch Portal ou Macro Deck :
// chacun crée sa propre appli sur le portail développeur de Discord (son ID
// client et son secret restent sur ce PC), Discord demande une fois
// « Autoriser », puis Déclic coupe le micro ou le son, rejoint un salon
// vocal, et connaît l'état réel du micro, du son et du salon.
//
// Discord réserve ces fonctions (bêta privée) au propriétaire de l'appli et
// à ses testeurs : c'est pour cela que chacun utilise sa propre appli.

const discordRedirect = "http://127.0.0.1"

var discordScopes = []string{"rpc", "rpc.voice.read", "rpc.voice.write"}

// Adresse d'échange du code (remplacée dans les tests).
var discordTokenURL = "https://discord.com/api/oauth2/token"

// dialDiscord ouvre le canal local de l'appli Discord (remplacé dans les tests).
var dialDiscord = dialDiscordIPC

type discordToken struct {
	ClientID string    `json:"clientId"`
	Access   string    `json:"access"`
	Refresh  string    `json:"refresh"`
	Expires  time.Time `json:"expires"`
}

type rpcFrame struct {
	Cmd   string          `json:"cmd"`
	Evt   string          `json:"evt,omitempty"`
	Nonce string          `json:"nonce,omitempty"`
	Args  any             `json:"args,omitempty"`
	Data  json.RawMessage `json:"data,omitempty"`
}

type discordVoice struct {
	Mute bool `json:"mute"`
	Deaf bool `json:"deaf"`
}

// discordRPC : une connexion au Discord de ce PC.
type discordRPC struct {
	conn    io.ReadWriteCloser
	wmu     sync.Mutex
	mu      sync.Mutex
	waiting map[string]chan rpcFrame
	seq     int
	onEvent func(rpcFrame)
	done    chan struct{}
}

func rpcWrite(w io.Writer, op uint32, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	hdr := make([]byte, 8)
	binary.LittleEndian.PutUint32(hdr[0:], op)
	binary.LittleEndian.PutUint32(hdr[4:], uint32(len(b)))
	_, err = w.Write(append(hdr, b...))
	return err
}

func rpcRead(r io.Reader) (uint32, []byte, error) {
	hdr := make([]byte, 8)
	if _, err := io.ReadFull(r, hdr); err != nil {
		return 0, nil, err
	}
	op, n := binary.LittleEndian.Uint32(hdr[0:]), binary.LittleEndian.Uint32(hdr[4:])
	if n > 1<<20 {
		return 0, nil, errors.New("message Discord trop long")
	}
	b := make([]byte, n)
	_, err := io.ReadFull(r, b)
	return op, b, err
}

// openDiscordRPC : poignée de main, puis lecture en continu.
func openDiscordRPC(clientID string, onEvent func(rpcFrame)) (*discordRPC, error) {
	conn, err := dialDiscord()
	if err != nil {
		return nil, err
	}
	if err := rpcWrite(conn, 0, map[string]any{"v": 1, "client_id": clientID}); err != nil {
		conn.Close()
		return nil, err
	}
	op, b, err := rpcRead(conn)
	if err != nil {
		conn.Close()
		return nil, err
	}
	if op == 2 { // fermeture : ID client refusé
		var e struct{ Message string }
		_ = json.Unmarshal(b, &e)
		conn.Close()
		return nil, fmt.Errorf(T("Discord refuse l'ID client (%s)"), e.Message)
	}
	c := &discordRPC{conn: conn, waiting: map[string]chan rpcFrame{}, onEvent: onEvent, done: make(chan struct{})}
	go c.readLoop()
	return c, nil
}

func (c *discordRPC) readLoop() {
	defer close(c.done)
	for {
		op, b, err := rpcRead(c.conn)
		if err != nil {
			break
		}
		switch op {
		case 3: // ping
			c.wmu.Lock()
			_ = rpcWrite(c.conn, 4, json.RawMessage(b))
			c.wmu.Unlock()
			continue
		case 2:
			return
		}
		var f rpcFrame
		if json.Unmarshal(b, &f) != nil {
			continue
		}
		if f.Nonce != "" {
			c.mu.Lock()
			ch := c.waiting[f.Nonce]
			delete(c.waiting, f.Nonce)
			c.mu.Unlock()
			if ch != nil {
				ch <- f
				continue
			}
		}
		if f.Cmd == "DISPATCH" && c.onEvent != nil {
			c.onEvent(f)
		}
	}
	c.mu.Lock()
	for k, ch := range c.waiting {
		close(ch)
		delete(c.waiting, k)
	}
	c.mu.Unlock()
}

func (c *discordRPC) Close() { _ = c.conn.Close() }

// call envoie une commande et attend sa réponse (ou l'erreur de Discord).
func (c *discordRPC) call(ctx context.Context, cmd string, args any, evt string) (json.RawMessage, error) {
	c.mu.Lock()
	c.seq++
	nonce := strconv.Itoa(c.seq)
	ch := make(chan rpcFrame, 1)
	c.waiting[nonce] = ch
	c.mu.Unlock()
	c.wmu.Lock()
	err := rpcWrite(c.conn, 1, rpcFrame{Cmd: cmd, Args: args, Evt: evt, Nonce: nonce})
	c.wmu.Unlock()
	if err != nil {
		return nil, err
	}
	select {
	case f, ok := <-ch:
		if !ok {
			return nil, errors.New(T("Discord s'est fermé"))
		}
		if f.Evt == "ERROR" {
			var e struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			}
			_ = json.Unmarshal(f.Data, &e)
			return nil, &rpcError{e.Code, e.Message}
		}
		return f.Data, nil
	case <-ctx.Done():
		c.mu.Lock()
		delete(c.waiting, nonce)
		c.mu.Unlock()
		return nil, ctx.Err()
	}
}

type rpcError struct {
	Code    int
	Message string
}

func (e *rpcError) Error() string { return fmt.Sprintf("Discord : %s (%d)", e.Message, e.Code) }

// ---------------------------------------------------------------------------
// Jeton : gardé chiffré sur ce PC (DPAPI), lié à l'ID client.

func discordTokenPath() string { return filepath.Join(dataDir(), "discord-rpc.bin") }

func loadDiscordToken(clientID string) *discordToken {
	b, err := os.ReadFile(discordTokenPath())
	if err != nil {
		return nil
	}
	if b, err = plat.Unprotect(b); err != nil {
		return nil
	}
	var t discordToken
	if json.Unmarshal(b, &t) != nil || t.ClientID != clientID || t.Access == "" {
		return nil
	}
	return &t
}

func saveDiscordToken(t *discordToken) {
	if t == nil {
		_ = os.Remove(discordTokenPath())
		return
	}
	b, _ := json.Marshal(t)
	if p, err := plat.Protect(b); err == nil {
		_ = os.WriteFile(discordTokenPath(), p, 0o600)
	}
}

// exchangeDiscord : code d'autorisation ou jeton de renouvellement → jeton.
func exchangeDiscord(ctx context.Context, clientID, secret string, form url.Values) (*discordToken, error) {
	form.Set("client_id", clientID)
	form.Set("client_secret", secret)
	req, _ := http.NewRequestWithContext(ctx, "POST", discordTokenURL, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf(T("Discord injoignable : %v"), err)
	}
	defer resp.Body.Close()
	var out struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
		Expires int    `json:"expires_in"`
		Error   string `json:"error"`
		Desc    string `json:"error_description"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&out)
	if resp.StatusCode != 200 || out.Access == "" {
		switch {
		case out.Error == "invalid_client":
			return nil, errors.New(T("ID client ou secret client refusé par Discord : les recopier depuis la page OAuth2 de l'appli"))
		case strings.Contains(out.Desc, "redirect_uri"):
			return nil, fmt.Errorf(T("ajouter %s dans les redirections (page OAuth2 de l'appli Discord), puis enregistrer"), discordRedirect)
		case out.Error != "":
			return nil, fmt.Errorf("Discord : %s %s", out.Error, out.Desc)
		}
		return nil, fmt.Errorf(T("Discord a répondu %d"), resp.StatusCode)
	}
	return &discordToken{ClientID: clientID, Access: out.Access, Refresh: out.Refresh, Expires: time.Now().Add(time.Duration(out.Expires) * time.Second)}, nil
}

// errDiscordDenied : « Annuler » dans la fenêtre d'autorisation de Discord.
var errDiscordDenied = errors.New("refusé dans Discord")

// authenticate : jeton gardé, renouvelé, ou nouvelle autorisation (fenêtre
// « Autoriser » dans Discord, une seule fois).
func (c *discordRPC) authenticate(ctx context.Context, clientID, secret string, status func(string)) error {
	tryToken := func(t *discordToken) error {
		_, err := c.call(ctx, "AUTHENTICATE", map[string]string{"access_token": t.Access}, "")
		return err
	}
	if t := loadDiscordToken(clientID); t != nil {
		if time.Until(t.Expires) < 24*time.Hour && t.Refresh != "" {
			if nt, err := exchangeDiscord(ctx, clientID, secret, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {t.Refresh}}); err == nil {
				t = nt
				saveDiscordToken(t)
			}
		}
		if err := tryToken(t); err == nil {
			return nil
		}
		saveDiscordToken(nil) // jeton périmé ou retiré dans Discord
	}
	status(T("Accepter la demande de Déclic dans la fenêtre de Discord."))
	actx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	data, err := c.call(actx, "AUTHORIZE", map[string]any{"client_id": clientID, "scopes": discordScopes}, "")
	if err != nil {
		var re *rpcError
		if errors.As(err, &re) && (re.Code == 5000 || strings.Contains(strings.ToLower(re.Message), "cancel")) {
			return errDiscordDenied
		}
		return err
	}
	var got struct{ Code string }
	_ = json.Unmarshal(data, &got)
	if got.Code == "" {
		return errors.New(T("Discord n'a pas donné d'autorisation"))
	}
	t, err := exchangeDiscord(ctx, clientID, secret, url.Values{"grant_type": {"authorization_code"}, "code": {got.Code}, "redirect_uri": {discordRedirect}})
	if err != nil {
		return err
	}
	saveDiscordToken(t)
	return tryToken(t)
}
