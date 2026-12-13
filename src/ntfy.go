package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

// Notifications vers le téléphone via ntfy (https://ntfy.sh, gratuit, sans compte).

type NtfyMsg struct {
	Title    string
	Message  string
	Priority int
	Click    string
	Tags     []string
}

var ntfyClient = &http.Client{Timeout: 25 * time.Second}

const ntfyMaxAttachment = 15 << 20 // limite de ntfy.sh

func ntfyBase(cfg Config) (string, string, error) {
	topic := strings.TrimSpace(cfg.NtfyTopic)
	if topic == "" {
		return "", "", errors.New("aucun sujet ntfy : règle-le dans l'onglet Téléphone")
	}
	if strings.ContainsAny(topic, "/ ?#&") {
		return "", "", errors.New("le sujet ntfy ne doit contenir ni espace ni caractère spécial")
	}
	server := strings.TrimRight(strings.TrimSpace(cfg.NtfyServer), "/")
	if server == "" {
		server = "https://ntfy.sh"
	}
	if !strings.HasPrefix(server, "https://") && !strings.HasPrefix(server, "http://") {
		server = "https://" + server
	}
	return server, topic, nil
}

func ntfyError(resp *http.Response, err error) error {
	if err != nil {
		return fmt.Errorf("ntfy injoignable : vérifier la connexion Internet du PC (%v)", err)
	}
	if resp.StatusCode < 300 {
		return nil
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 2000))
	var e struct {
		Error string `json:"error"`
	}
	msg := strings.TrimSpace(string(b))
	if json.Unmarshal(b, &e) == nil && e.Error != "" {
		msg = e.Error
	}
	switch resp.StatusCode {
	case 429:
		return errors.New("ntfy limite le nombre d'envois : réessayer dans quelques minutes")
	case 413:
		return errors.New("fichier trop gros pour ntfy (15 Mo maximum)")
	}
	return fmt.Errorf("ntfy a refusé l'envoi (%d) : %s", resp.StatusCode, msg)
}

// ntfyPublish envoie une notification texte.
func ntfyPublish(cfg Config, m NtfyMsg) error {
	if m.Priority == 0 {
		m.Priority = 3
	}
	if strings.TrimSpace(m.Message) == "" {
		m.Message = " "
	}
	body := map[string]any{"message": m.Message, "priority": m.Priority}
	if m.Title != "" {
		body["title"] = m.Title
	}
	if m.Click != "" {
		body["click"] = m.Click
	}
	if len(m.Tags) > 0 {
		body["tags"] = m.Tags
	}
	return ntfyPublishRaw(cfg, body)
}

// ntfyPublishRaw publie un message JSON (le sujet est ajouté ici).
func ntfyPublishRaw(cfg Config, body map[string]any) error {
	server, topic, err := ntfyBase(cfg)
	if err != nil {
		return err
	}
	body["topic"] = topic
	payload, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", server+"/", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	resp, err := ntfyClient.Do(req)
	if resp != nil {
		defer resp.Body.Close()
	}
	if err := ntfyError(resp, err); err != nil {
		logf("ntfy : %v", err)
		return err
	}
	return nil
}

// ntfyAttach envoie un fichier en pièce jointe (15 Mo max sur ntfy.sh).
func ntfyAttach(cfg Config, path, name string, m NtfyMsg) error {
	server, topic, err := ntfyBase(cfg)
	if err != nil {
		return err
	}
	st, err := os.Stat(path)
	if err != nil {
		return err
	}
	if st.Size() > ntfyMaxAttachment {
		return errors.New("fichier trop gros pour ntfy (15 Mo maximum)")
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	req, _ := http.NewRequest("PUT", server+"/"+topic, f)
	req.ContentLength = st.Size()
	enc := func(v string) string { return mime.BEncoding.Encode("UTF-8", v) }
	req.Header.Set("Filename", enc(name))
	if m.Title != "" {
		req.Header.Set("Title", enc(m.Title))
	}
	if m.Message != "" {
		req.Header.Set("Message", enc(strings.ReplaceAll(m.Message, "\n", " ")))
	}
	if m.Click != "" {
		req.Header.Set("Click", m.Click)
	}
	if m.Priority != 0 {
		req.Header.Set("Priority", strconv.Itoa(m.Priority))
	}
	resp, err := (&http.Client{Timeout: 5 * time.Minute}).Do(req)
	if resp != nil {
		defer resp.Body.Close()
	}
	if err := ntfyError(resp, err); err != nil {
		logf("ntfy (pièce jointe) : %v", err)
		return err
	}
	return nil
}

func randomTopic() string {
	// 16 caractères tirés au hasard (générateur cryptographique) parmi 31 :
	// environ 79 bits, impossible à deviner sur un serveur ntfy public.
	const letters = "abcdefghjkmnpqrstuvwxyz23456789"
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	out := make([]byte, 16)
	for i := range out {
		out[i] = letters[int(b[i])%len(letters)]
	}
	return "declic-" + string(out)
}
