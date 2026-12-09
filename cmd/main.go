package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"log"
	"mime"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/i2y/dark"

	preactiso "example.com/m/internal/preactiso"
)

// Route is the server-side route manifest (polyglot-utils README).
type Route struct {
	Path      string `json:"path"`
	Component string `json:"component"` // entry file key, matches bundler manifest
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

	app, err := dark.New(dark.WithDevMode(true))
	if err != nil {
		log.Fatal(err)
	}
	defer app.Close()

	app.Use(dark.Logger())
	app.Use(dark.Recover())

	// PWA + built assets (hashed assets => immutable).
	app.Static("/assets/", "dist/client/assets")

	// SPA catch-all: SSR per request (preact-iso owns client-side nav after hydrate).
	handler := func(ctx dark.Context) (any, error) {
		r := ctx.Request()
		urlPath := r.URL.RequestURI()

		// VitePWA-generated files (sw.js, manifest.webmanifest, workbox-*, icon)
		// are served straight from the client build output.
		if serveClientFile(ctx.ResponseWriter(), r) {
			return nil, nil
		}

		// 1) match route (polyglot-utils) => preload/404 decision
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
			http.NotFound(ctx.ResponseWriter(), r)
			return nil, nil
		}
		if matched.Default && r.URL.Path != "/" && isUnknown(r.URL.Path, routes) {
			ctx.ResponseWriter().WriteHeader(http.StatusNotFound)
		}

		// 2) SSR the preact-iso app for this URL (locationStub + prerender inside).
		appHTML, err := renderSSR(urlPath)
		if err != nil {
			return nil, err
		}

		// 3) preload tags for the matched route's chunks (polyglot-utils README step 3).
		preloads := preloadTags(matched, manifest)
		title := resolveTitle(matched, params)

		ctx.SetHeader("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(ctx.ResponseWriter(), htmlDoc(title, preloads, appHTML, clientEntry))
		return nil, nil
	}

	app.Get("/", dark.Route{Loader: handler})
	app.Get("/{rest...}", dark.Route{Loader: handler})

	// Exit when the terminal is closed (SIGHUP) or on interrupt/terminate.
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	go func() {
		<-sig
		os.Exit(0)
	}()

	log.Println("listening on http://localhost:3000")
	log.Fatal(http.ListenAndServe(":3000", app.MustHandler()))
}

// serveClientFile serves a file from dist/client if it exists (PWA assets that
// live at the site root). Returns false when the path is a page route.
func serveClientFile(w http.ResponseWriter, r *http.Request) bool {
	p := filepath.Join("dist/client", filepath.Clean("/"+r.URL.Path))
	info, err := os.Stat(p)
	if err != nil || info.IsDir() {
		return false
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return false
	}
	ct := mime.TypeByExtension(filepath.Ext(p))
	if ct == "" {
		ct = "application/octet-stream"
	}
	if strings.EqualFold(filepath.Base(p), "manifest.webmanifest") {
		ct = "application/manifest+json"
	}
	w.Header().Set("Content-Type", ct)
	if strings.Contains(p, "workbox-") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	_, _ = w.Write(b)
	return true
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
