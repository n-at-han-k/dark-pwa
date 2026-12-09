package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"

	preactiso "example.com/m/vendor"
)

// Route is the server-side route manifest (polyglot-utils README).
type Route struct {
	Path      string `json:"path"`
	Component string `json:"component"` // source entry key in the client manifest
	Title     string `json:"title"`
	Default   bool   `json:"default"`
}

type ManifestEntry struct {
	File    string   `json:"file"`
	CSS     []string `json:"css"`
	Imports []string `json:"imports"`
}

func main() {
	routes := mustJSON[[]Route]("dist/routes.json")
	manifest := mustJSON[map[string]ManifestEntry]("dist/client/manifest.json")
	clientEntry := manifest["web/entry-client.tsx"].File

	mux := http.NewServeMux()

	// Static assets: built client (hashed => immutable) and public (icon).
	mux.Handle("/assets/", cache(http.StripPrefix("/", http.FileServer(http.Dir("dist/client"))), true))
	mux.Handle("/icon.svg", fileHandler("dist/client/icon.svg", "image/svg+xml", true))
	// VitePWA-generated files (manifest + sw + workbox) live at dist/client root.
	mux.HandleFunc("/manifest.webmanifest", serveDistFile("dist/client/manifest.webmanifest", "application/manifest+json", false))
	mux.HandleFunc("/sw.js", serveDistFile("dist/client/sw.js", "application/javascript", false))
	mux.HandleFunc("/registerSW.js", serveDistFile("dist/client/registerSW.js", "application/javascript", false))
	mux.HandleFunc("/workbox-", serveWorkbox)

	// SPA catch-all: match route (polyglot-utils), SSR the preact-iso app, inject preloads.
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		urlPath := r.URL.RequestURI()

		var matched *Route
		var params *preactiso.Matches
		for i := range routes {
			m := &preactiso.Matches{Params: map[string]string{}}
			if preactiso.Match(r.URL.Path, routes[i].Path, m) != nil {
				matched, params = &routes[i], m
				break
			}
		}
		if matched == nil {
			http.NotFound(w, r)
			return
		}
		if matched.Default && r.URL.Path != "/" && isUnknown(r.URL.Path, routes) {
			w.WriteHeader(http.StatusNotFound)
		}

		// SSR: runs web/entry-server.tsx (locationStub + prerender) so lazy routes resolve.
		appHTML, err := renderSSR(urlPath)
		if err != nil {
			log.Println("ssr error:", err)
			http.Error(w, "SSR error", http.StatusInternalServerError)
			return
		}

		preloads := preloadTags(matched, manifest)
		title := resolveTitle(matched, params)

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, htmlDoc(title, preloads, appHTML, clientEntry))
	})

	// Exit when the terminal is closed (SIGHUP) or on interrupt/terminate.
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	go func() {
		<-sig
		os.Exit(0)
	}()

	log.Println("listening on http://localhost:3000")
	log.Fatal(http.ListenAndServe(":3000", mux))
}

func renderSSR(urlPath string) (string, error) {
	// Minimal SSR bridge: call the built server entry. (Production: keep a warm worker.)
	script := `import { render } from './dist/server/entry-server.js';
const r = await render(process.argv[1]);
process.stdout.write(JSON.stringify(r));`
	cmd := exec.Command("node", "--input-type=module", "-e", script, urlPath)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	var res struct {
		HTML string `json:"html"`
	}
	if err := json.Unmarshal(out, &res); err != nil {
		return string(bytes.TrimSpace(out)), nil
	}
	return res.HTML, nil
}

func preloadTags(r *Route, manifest map[string]ManifestEntry) string {
	if r == nil {
		return ""
	}
	e, ok := manifest[r.Component]
	if !ok {
		return ""
	}
	var b strings.Builder
	seen := map[string]bool{}
	add := func(s string) {
		if s == "" || seen[s] {
			return
		}
		seen[s] = true
		b.WriteString(s)
	}
	for _, css := range e.CSS {
		add(fmt.Sprintf("<link rel=\"stylesheet\" href=\"%s\">\n", html.EscapeString(css)))
	}
	for _, js := range append([]string{e.File}, e.Imports...) {
		add(fmt.Sprintf("<link rel=\"modulepreload\" href=\"%s\">\n", html.EscapeString(js)))
	}
	return b.String()
}

func resolveTitle(r *Route, m *preactiso.Matches) string {
	if r == nil {
		return "App"
	}
	t := r.Title
	if m != nil {
		for k, v := range m.Params {
			t = strings.ReplaceAll(t, ":"+k, v)
		}
	}
	return t
}

func htmlDoc(title, preloads, appHTML, clientEntry string) string {
	return `<!doctype html><html lang="en"><head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="theme-color" content="#111111">
<link rel="manifest" href="/manifest.webmanifest">
<link rel="icon" href="/icon.svg" type="image/svg+xml">
<title>` + html.EscapeString(title) + `</title>
` + preloads + `</head><body>
<div id="app">` + appHTML + `</div>
<script type="module" src="` + html.EscapeString(clientEntry) + `"></script>
<script src="/registerSW.js"></script>
</body></html>`
}

func isUnknown(path string, routes []Route) bool {
	for i := range routes {
		if routes[i].Default {
			continue
		}
		if preactiso.Match(path, routes[i].Path, &preactiso.Matches{Params: map[string]string{}}) != nil {
			return false
		}
	}
	return true
}

func cache(next http.Handler, immutable bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if immutable {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		next.ServeHTTP(w, r)
	})
}

func fileHandler(path, contentType string, immutable bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, err := os.ReadFile(path)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if immutable {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		w.Header().Set("Content-Type", contentType)
		_, _ = w.Write(b)
	})
}

func serveDistFile(path, contentType string, immutable bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		b, err := os.ReadFile(path)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if immutable {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		w.Header().Set("Content-Type", contentType)
		_, _ = w.Write(b)
	}
}

func serveWorkbox(w http.ResponseWriter, r *http.Request) {
	// vite-plugin-pwa emits /workbox-<hash>.js
	name := strings.TrimPrefix(r.URL.Path, "/")
	if !strings.HasPrefix(name, "workbox-") || strings.Contains(name, "/") {
		http.NotFound(w, r)
		return
	}
	serveDistFile("dist/client/"+name, "application/javascript", true)(w, r)
}

func mustJSON[T any](p string) T {
	var v T
	b, err := os.ReadFile(p)
	if err != nil {
		log.Fatalf("read %s: %v", p, err)
	}
	if err := json.Unmarshal(b, &v); err != nil {
		log.Fatalf("parse %s: %v", p, err)
	}
	return v
}
