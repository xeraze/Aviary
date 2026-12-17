// Aviary - network plugin platform for the Phoenix Discord client.
// Copyright (C) 2026 xeraze
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	_ "embed"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"
)

//go:embed panel.html
var panelHTML []byte

type Hits struct {
	mu    sync.Mutex
	items map[string]int
}

func NewHits() *Hits { return &Hits{items: map[string]int{}} }

func (h *Hits) Inc(name string) {
	h.mu.Lock()
	h.items[name]++
	h.mu.Unlock()
}

func (h *Hits) Snapshot() map[string]int {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make(map[string]int, len(h.items))
	for key, value := range h.items {
		out[key] = value
	}
	return out
}

type Notices struct {
	mu    sync.Mutex
	items []map[string]any
}

func NewNotices() *Notices { return &Notices{} }

func (n *Notices) Push(text string) {
	n.mu.Lock()
	n.items = append(n.items, map[string]any{"at": nowISO(), "text": text})
	if len(n.items) > 40 {
		n.items = n.items[len(n.items)-40:]
	}
	n.mu.Unlock()
}

func (n *Notices) Drain() []map[string]any {
	n.mu.Lock()
	out := n.items
	n.items = nil
	n.mu.Unlock()
	if out == nil {
		out = []map[string]any{}
	}
	return out
}

func (a *Agent) hit(name string)      { a.hits.Inc(name) }
func (a *Agent) pushNotice(text string) { a.notices.Push(text) }

func (a *Agent) startAPI(addr string) (net.Listener, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/stats", a.apiStats)
	mux.HandleFunc("/api/config", a.apiConfig)
	mux.HandleFunc("/api/settings", a.apiSettings)
	mux.HandleFunc("/api/hits", a.apiHits)
	mux.HandleFunc("/api/plugins", a.apiPlugins)
	mux.HandleFunc("/api/plugins/reload", a.apiReload)
	mux.HandleFunc("/api/update", a.apiUpdate)
	mux.HandleFunc("/api/update/install", a.apiInstall)
	mux.HandleFunc("/api/changelog", a.apiChangelog)
	mux.HandleFunc("/api/notices", a.apiNotices)
	mux.HandleFunc("/api/messages", a.apiMessages)
	mux.HandleFunc("/api/edits", a.apiEdits)
	mux.HandleFunc("/api/health", a.apiHealth)
	mux.HandleFunc("/api/phoenix/start", a.apiPhoenixStart)
	mux.HandleFunc("/api/phoenix/restart", a.apiPhoenixRestart)
	mux.HandleFunc("/panel", a.apiPanel)
	mux.HandleFunc("/panel.html", a.apiPanel)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/", "/index.html", "/viewer", "/viewer.html":
			http.Redirect(w, r, "/panel", http.StatusFound)
		default:
			http.NotFound(w, r)
		}
	})
	server := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := server.Serve(ln); err != nil && err != http.ErrServerClosed {
			agentLog("ui server: %v", err)
		}
	}()
	return ln, nil
}

func writeJSON(w http.ResponseWriter, obj any) {
	body, err := json.Marshal(obj)
	if err != nil {
		http.Error(w, `{"error":"internal"}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	_, _ = w.Write(body)
}

func (a *Agent) apiStats(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, a.store.stats())
}

func (a *Agent) apiConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		var payload any
		body, _ := io.ReadAll(io.LimitReader(r.Body, 64*1024))
		if json.Unmarshal(body, &payload) != nil {
			http.Error(w, `{"error":"invalid json"}`, http.StatusBadRequest)
			return
		}
		writeJSON(w, a.cfg.Save(payload))
		return
	}
	writeJSON(w, a.cfg.Load())
}

func settingsMap(s Settings) map[string]any {
	blob, _ := json.Marshal(s)
	var out map[string]any
	_ = json.Unmarshal(blob, &out)
	return out
}

func (a *Agent) apiSettings(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		var payload map[string]any
		body, _ := io.ReadAll(io.LimitReader(r.Body, 64*1024))
		if json.Unmarshal(body, &payload) != nil {
			http.Error(w, `{"error":"invalid json"}`, http.StatusBadRequest)
			return
		}
		if enabled, ok := payload["autostart"].(bool); ok {
			setAutostart(a.root, enabled)
		}
		saved := a.settings.Save(payload)
		out := settingsMap(saved)
		out["autostart"] = autostartEnabled(a.root)
		writeJSON(w, out)
		return
	}
	out := settingsMap(a.settings.Load())
	out["autostart"] = autostartEnabled(a.root)
	writeJSON(w, out)
}

func (a *Agent) apiHits(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, a.hits.Snapshot())
}

func (a *Agent) apiPlugins(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, a.readManifest())
}

func (a *Agent) apiReload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	items := a.external.Reload()
	writeJSON(w, map[string]any{"ok": true, "count": len(items)})
}

func (a *Agent) apiUpdate(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, a.checkUpdate())
}

func (a *Agent) apiInstall(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, a.installUpdate())
}

func (a *Agent) apiChangelog(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, a.listReleases())
}

func (a *Agent) apiNotices(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, a.notices.Drain())
}

func queryArg(r *http.Request, name, fallback string) string {
	values, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return fallback
	}
	if list, ok := values[name]; ok && len(list) > 0 {
		return list[0]
	}
	return fallback
}

func queryLimit(r *http.Request) int {
	value, _ := strconv.Atoi(queryArg(r, "limit", "200"))
	if value <= 0 {
		value = 200
	}
	if value > 1000 {
		value = 1000
	}
	return value
}

func (a *Agent) apiMessages(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, a.store.queryComments(
		queryArg(r, "kind", "deleted"),
		queryArg(r, "q", ""),
		queryLimit(r),
		queryArg(r, "author", ""),
		queryArg(r, "guild", ""),
		queryArg(r, "channel", ""),
		queryArg(r, "date_from", ""),
		queryArg(r, "date_to", ""),
	))
}

func (a *Agent) apiEdits(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, a.store.queryEdits(
		queryArg(r, "q", ""),
		queryLimit(r),
		queryArg(r, "author", ""),
		queryArg(r, "guild", ""),
		queryArg(r, "channel", ""),
		queryArg(r, "date_from", ""),
		queryArg(r, "date_to", ""),
	))
}

func (a *Agent) apiHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{
		"app":          AppName,
		"version":      AppVersion,
		"certTrusted":  a.ca.trusted(),
		"phoenix":      phoenixRunning(),
		"proxyRunning": true,
		"root":         a.root,
	})
}

func (a *Agent) apiPanel(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.Itoa(len(panelHTML)))
	_, _ = w.Write(panelHTML)
}

func (a *Agent) apiPhoenixStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, a.startPhoenix(false))
}

func (a *Agent) apiPhoenixRestart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, a.startPhoenix(true))
}
