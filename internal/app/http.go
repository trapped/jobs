package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type Config struct {
	Base, Dist      string
	MCPHost, MCPKey string
}
type Health struct {
	OK        bool   `json:"ok"`
	Revision  string `json:"revision"`
	Storage   string `json:"storage"`
	Workflows bool   `json:"workflows"`
}

func (c Config) Host() (string, error) {
	u, e := url.Parse(c.Base)
	if e != nil || u.Host == "" || u.User != nil || c.Base != u.Scheme+"://"+u.Host ||
		(u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1"))) {
		return "", fmt.Errorf("BASE_URL must be an HTTPS or loopback HTTP origin")
	}
	return u.Host, nil
}

const csp = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; font-src 'self'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; object-src 'none'; form-action 'self'"

var asset = regexp.MustCompile(`^/assets/[a-zA-Z0-9._-]+$`)

func (a *App) Handler(c Config) (http.Handler, error) {
	host, e := c.Host()
	if e != nil {
		return nil, e
	}
	mcp, e := a.agentHandler(c, host)
	if e != nil {
		return nil, e
	}
	api := newRoutes(a)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("Cache-Control", "private, no-store")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		h.Set("X-Frame-Options", "DENY")
		h.Set("X-Robots-Tag", "noindex, nofollow, noarchive")
		if strings.HasPrefix(c.Base, "https://") {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		p := r.URL.Path
		if mcp != nil && strings.EqualFold(r.Host, c.MCPHost) {
			mcp.ServeHTTP(w, r)
			return
		}
		if !strings.EqualFold(r.Host, host) || len(p) > 400 || r.URL.IsAbs() || r.URL.RawPath != "" || p != path.Clean(p) || strings.ContainsAny(p, "%\\\x00") {
			http.NotFound(w, r)
			return
		}
		if strings.HasPrefix(p, apiPrefix+"/") {
			if r.Method != "POST" || len(r.Header.Values("Origin")) != 1 || r.Header.Get("Origin") != c.Base || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
				fail(w, &Problem{403, "Use the Jobs app for this request."})
				return
			}
			api.mux.ServeHTTP(w, r)
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" {
			http.NotFound(w, r)
			return
		}
		switch p {
		case "/healthz":
			ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			defer cancel()
			var live bool
			if _, e := os.Stat(filepath.Join(c.Dist, "index.html")); e != nil || a.engine == nil || a.Pool.QueryRow(ctx, `SELECT to_regclass('openings') IS NOT NULL AND to_regclass('dbos.workflow_status') IS NOT NULL`).Scan(&live) != nil || !live {
				fail(w, &Problem{503, "Storage, workflows or frontend unavailable."})
				return
			}
			h.Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(Health{true, a.Build, "postgresql", true})
			return
		case "/":
			p = "/index.html"
		case "/mark.svg", "/app.webmanifest", "/icon.png", "/ui-notices.txt", "/server-notices.txt":
		default:
			if !asset.MatchString(p) {
				http.NotFound(w, r)
				return
			}
			h.Set("Cache-Control", "private, max-age=31536000, immutable")
		}
		switch filepath.Ext(p) {
		case ".txt":
			h.Set("Content-Type", "text/plain; charset=utf-8")
		case ".wasm":
			h.Set("Content-Type", "application/wasm")
		case ".js", ".mjs":
			// Only the training worker instantiates interpreter modules. Never allow
			// JavaScript string evaluation in the worker or in the main document.
			if strings.HasPrefix(p, "/assets/runner-") {
				h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self' 'wasm-unsafe-eval'; connect-src 'self'; base-uri 'none'")
			}
			h.Set("Content-Type", "text/javascript")
		case ".woff2":
			h.Set("Content-Type", "font/woff2")
		case ".webmanifest":
			h.Set("Content-Type", "application/manifest+json")
		case ".svg":
			h.Set("Content-Type", "image/svg+xml")
		}
		http.ServeFile(w, r, filepath.Join(c.Dist, p))
	}), nil
}
