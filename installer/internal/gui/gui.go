// Package gui serves a self-contained interface on a random loopback port.
// Only a local session with the per-launch secret may request an action.
package gui

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/app"
	"github.com/jefflikesbagels/RDX-ReverseEngineering-public/installer/internal/toolchain"
)

//go:embed assets/index.html assets/app.js assets/style.css
var files embed.FS

type server struct {
	host, token, root, target, apk string
	engine                         app.Engine
	stop                           context.CancelFunc
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'self'; object-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	if r.Host != s.host {
		http.Error(w, "Invalid host", 403)
		return
	}
	if r.Method == "GET" {
		names := map[string]string{"/": "index.html", "/app.js": "app.js", "/style.css": "style.css"}
		name, ok := names[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		data, _ := files.ReadFile("assets/" + name)
		h.Set("Content-Type", map[string]string{"index.html": "text/html; charset=utf-8", "style.css": "text/css", "app.js": "text/javascript"}[name])
		w.Write(data)
		return
	}
	if r.Method != "POST" || r.Header.Get("Origin") != "http://"+s.host ||
		r.Header.Get("Content-Type") != "application/json" ||
		subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Hackura-Session")), []byte(s.token)) != 1 {
		http.Error(w, "Reopen the link from your installer.", 403)
		return
	}
	enc := json.NewEncoder(w)
	h.Set("Content-Type", "application/json")
	switch r.URL.Path {
	case "/start":
		enc.Encode(map[string]string{"root": s.root, "target": s.target, "apk": s.apk, "version": app.Version})
	case "/quit":
		enc.Encode(map[string]bool{"quit": true})
		s.stop()
	case "/run":
		var q app.Request
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
		dec.DisallowUnknownFields()
		if dec.Decode(&q) != nil || dec.Decode(&struct{}{}) != io.EOF {
			http.Error(w, "Invalid installer request", 400)
			return
		}
		h.Set("Content-Type", "application/x-ndjson")
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Minute)
		defer cancel()
		result, err := s.engine.Run(ctx, q, func(line string) {
			if enc.Encode(map[string]string{"log": line}) != nil {
				cancel()
			}
			http.NewResponseController(w).Flush()
		})
		msg := ""
		if err != nil {
			msg = err.Error()
		}
		enc.Encode(struct {
			Result app.Result `json:"result"`
			Error  string     `json:"error,omitempty"`
		}{result, msg})
	default:
		http.NotFound(w, r)
	}
}

func open(url string) error {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		sys := filepath.Join(os.Getenv("SystemRoot"), "System32")
		if !filepath.IsAbs(sys) {
			return errors.New("Windows system directory unavailable")
		}
		cmd = exec.Command(filepath.Join(sys, "rundll32.exe"), filepath.Join(sys, "url.dll")+",FileProtocolHandler", url)
	} else {
		cmd = exec.Command("xdg-open", url)
	}
	cmd.Env = toolchain.PublicEnv()
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}

// Run never exposes ADB or the project directory via a file server.
func Run(ctx context.Context, cfg app.Request, launch bool, out io.Writer) error {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer l.Close()
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	var token [32]byte
	if _, err = rand.Read(token[:]); err != nil {
		return err
	}
	s := &server{host: l.Addr().String(), token: hex.EncodeToString(token[:]), root: cfg.Root, target: cfg.Target, apk: cfg.APK, stop: stop}
	srv := http.Server{Handler: s, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, IdleTimeout: time.Minute, MaxHeaderBytes: 16384}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(l) }()
	url := "http://" + s.host + "/#" + s.token
	fmt.Fprintf(out, "Hackura %s · Local session only. Keep this link private. Quit in the window or press Ctrl+C.\n%s\n", app.Version, url)
	if launch {
		if err := open(url); err != nil {
			fmt.Fprintln(out, "Open the link above in your browser.")
		}
	}
	select {
	case err := <-done:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		// Let any device operation already in progress finish before exiting.
		closeCtx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		return srv.Shutdown(closeCtx)
	}
}
