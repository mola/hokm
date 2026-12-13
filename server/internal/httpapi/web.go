package httpapi

import (
	"encoding/json"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"hokm/engine"
	"hokm/server/internal/httpx"
)

// engineHandler exposes the same JSON bridge the Android app calls over a method
// channel, so the web client reaches the identical rules engine. It is
// stateless: the caller carries the document, exactly like the offline app does.
func engineHandler(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Op   string          `json:"op"`
		Body json.RawMessage `json:"body"`
	}
	if err := httpx.DecodeJSON(r, &req, 1<<20); err != nil {
		httpx.FromError(w, r, err)
		return
	}
	body := strings.TrimSpace(string(req.Body))
	if body == "" || body == "null" {
		body = "{}"
	}

	var out string
	switch req.Op {
	case "games":
		out = engine.GamesJSON()
	case "seed":
		out = engine.RandomSeedJSON()
	case "open":
		out = engine.OpenJSON(body)
	case "apply":
		out = engine.ApplyJSON(body)
	case "view":
		out = engine.ViewJSON(body)
	case "legal":
		out = engine.LegalJSON(body)
	case "bot":
		out = engine.BotJSON(body)
	case "commitment":
		out = engine.CommitmentJSON(body)
	case "reveal":
		out = engine.RevealJSON(body)
	default:
		httpx.Error(w, r, http.StatusBadRequest, "bad_op", "unknown engine operation "+req.Op)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(out))
}

// webFallback serves the built web client for anything that is not an API route,
// falling back to index.html so client-side routes survive a reload. It reports
// whether it handled the request; when no bundle is configured the caller
// returns the usual problem+json 404 instead.
func webFallback(root string, w http.ResponseWriter, r *http.Request) bool {
	if root == "" || r.Method != http.MethodGet {
		return false
	}
	root = filepath.Clean(root)
	index := filepath.Join(root, "index.html")
	if _, err := os.Stat(index); err != nil {
		return false
	}

	clean := filepath.Clean("/" + r.URL.Path)
	if clean == "/" {
		clean = "/index.html"
	}
	full := filepath.Join(root, filepath.FromSlash(clean))
	if !strings.HasPrefix(full, root+string(os.PathSeparator)) {
		return false
	}

	if info, err := os.Stat(full); err == nil && !info.IsDir() {
		serveAsset(w, r, full)
		return true
	}

	// Unknown path: let the client router decide, but never cache the shell.
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFile(w, r, index)
	return true
}

func serveAsset(w http.ResponseWriter, r *http.Request, full string) {
	switch filepath.Ext(full) {
	case ".html":
		w.Header().Set("Cache-Control", "no-cache")
	case ".wasm":
		w.Header().Set("Content-Type", "application/wasm")
		w.Header().Set("Cache-Control", "public, max-age=86400")
	case ".js", ".mjs":
		// The bundle keeps the same name between builds, so it must revalidate.
		// A stale main.dart.js is indistinguishable from "my change did nothing".
		if ct := mime.TypeByExtension(filepath.Ext(full)); ct != "" {
			w.Header().Set("Content-Type", ct)
		} else {
			w.Header().Set("Content-Type", "application/javascript")
		}
		w.Header().Set("Cache-Control", "no-cache")
	case ".json":
		if ct := mime.TypeByExtension(filepath.Ext(full)); ct != "" {
			w.Header().Set("Content-Type", ct)
		}
		w.Header().Set("Cache-Control", "no-cache")
	default:
		w.Header().Set("Cache-Control", "public, max-age=86400")
	}
	http.ServeFile(w, r, full)
}
