package gui

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestIsolatedSession(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := server{host: "127.0.0.1:61001", token: "session-key", root: t.TempDir(), target: "hackura", stop: cancel}
	for _, tc := range []struct {
		path string
		want int
	}{
		{"/", 200}, {"/style.css", 200}, {"/app.js", 200}, {"/run", 404}, {"/../go.mod", 404}, {"/installer/app/hackura.apk", 404},
	} {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "http://"+s.host+tc.path, nil))
		if w.Code != tc.want || strings.Contains(w.Body.String(), s.token) || strings.Contains(w.Body.String(), s.root) {
			t.Fatalf("%s: %d", tc.path, w.Code)
		}
		if !strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
			t.Fatal("missing frame protection")
		}
	}
	for _, tc := range []struct {
		host, origin, token, ctype, path, body string
		want                                   int
	}{
		{s.host, s.host, "", "application/json", "/quit", "{}", 403},
		{s.host, "localhost:61001", s.token, "application/json", "/quit", "{}", 403},
		{"example.org", s.host, s.token, "application/json", "/quit", "{}", 403},
		{s.host, s.host, s.token, "text/plain", "/quit", "{}", 403},
		{s.host, s.host, s.token, "application/json", "/run", "{} {}", 400},
		{s.host, s.host, s.token, "application/json", "/run", `{"action":"setup","yes":true}`, 400},
		{s.host, s.host, s.token, "application/json", "/run", strings.Repeat(" ", 16384) + "{}", 400},
		{s.host, s.host, s.token, "application/json", "/start", "{}", 200},
		{s.host, s.host, s.token, "application/json", "/run", `{"action":"doctor"}`, 200},
		{s.host, s.host, s.token, "application/json", "/quit", "{}", 200},
	} {
		if ctx.Err() != nil {
			t.Fatal("unauthorized shutdown")
		}
		r := httptest.NewRequest("POST", "http://"+tc.host+tc.path, strings.NewReader(tc.body))
		r.Header.Set("Origin", "http://"+tc.origin)
		r.Header.Set("Content-Type", tc.ctype)
		r.Header.Set("X-Hackura-Session", tc.token)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != tc.want || tc.want == 200 && !json.Valid(w.Body.Bytes()) {
			t.Fatalf("%s: status %d", tc.path, w.Code)
		}
	}
	if ctx.Err() == nil {
		t.Fatal("quit did not stop the server")
	}
}
