//go:build !windows

package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
)

type httptestRecorder = httptest.ResponseRecorder

// doEditor appelle directement les gestionnaires de l'éditeur.
func doEditor(app *App, method, path, body string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/report", app.hReport)
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)
	return rr
}
