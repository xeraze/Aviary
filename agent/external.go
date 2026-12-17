// Aviary - network plugin platform for the Phoenix Discord client.
// Copyright (C) 2026 xeraze
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/dop251/goja"
)

var externalIDPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,48}$`)

type ExternalPlugin struct {
	id          string
	folder      string
	meta        map[string]any
	status      string
	errMsg      string
	failures    int
	permissions map[string]bool
	vm          *goja.Runtime
	hooks       map[string][]goja.Callable
	mu          sync.Mutex
}

type ExternalManager struct {
	agent    *Agent
	mu       sync.RWMutex
	reloadMu sync.Mutex
	items    []*ExternalPlugin
	scanned  bool
}

func NewExternalManager(a *Agent) *ExternalManager {
	return &ExternalManager{agent: a}
}

func (m *ExternalManager) dir() string {
	return filepath.Join(m.agent.root, "plugins", "external")
}

func (m *ExternalManager) Items() []*ExternalPlugin {
	m.mu.RLock()
	if m.scanned {
		out := append([]*ExternalPlugin(nil), m.items...)
		m.mu.RUnlock()
		return out
	}
	m.mu.RUnlock()
	return m.Reload()
}

func (m *ExternalManager) Reload() []*ExternalPlugin {
	m.reloadMu.Lock()
	defer m.reloadMu.Unlock()
	items := m.scan()
	m.mu.Lock()
	m.items = items
	m.scanned = true
	m.mu.Unlock()

	cfg := m.agent.cfg.Load()
	plugins, _ := cfg["plugins"].(map[string]any)
	changed := false
	for _, plugin := range items {
		if plugin.status == "loaded" {
			if _, ok := plugins[plugin.id]; !ok {
				plugins[plugin.id] = map[string]any{"enabled": false}
				changed = true
			}
		}
	}
	if changed {
		m.agent.cfg.Save(cfg)
	}
	return items
}

func (m *ExternalManager) scan() []*ExternalPlugin {
	var items []*ExternalPlugin
	seen := map[string]bool{}
	entries, err := os.ReadDir(m.dir())
	if err != nil {
		return items
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		folder := filepath.Join(m.dir(), entry.Name())
		if _, err := os.Stat(filepath.Join(folder, "plugin.json")); err != nil {
			continue
		}
		fallback := regexp.MustCompile(`[^A-Za-z0-9_.-]+`).ReplaceAllString(entry.Name(), "-")
		if len(fallback) > 48 {
			fallback = fallback[:48]
		}
		if fallback == "" {
			fallback = "plugin"
		}
		plugin, err := m.load(folder, fallback)
		if err != nil {
			plugin = &ExternalPlugin{
				id:     fallback,
				folder: folder,
				meta:   map[string]any{},
				status: "invalid",
				errMsg: err.Error(),
			}
			m.log(fallback, plugin.errMsg)
		}
		if seen[plugin.id] {
			plugin.status = "invalid"
			plugin.errMsg = "duplicate plugin id"
		}
		seen[plugin.id] = true
		items = append(items, plugin)
	}
	return items
}

func (m *ExternalManager) load(folder, fallback string) (*ExternalPlugin, error) {
	blob, err := os.ReadFile(filepath.Join(folder, "plugin.json"))
	if err != nil {
		return nil, err
	}
	var meta map[string]any
	if err := json.Unmarshal(blob, &meta); err != nil {
		return nil, fmt.Errorf("plugin.json: %v", err)
	}
	id := strings.TrimSpace(asString(meta["id"]))
	if id == "" {
		id = fallback
	}
	if !externalIDPattern.MatchString(id) {
		return nil, fmt.Errorf("invalid plugin id")
	}
	if _, builtin := defaultConfig["plugins"].(map[string]any)[id]; builtin {
		return nil, fmt.Errorf("id collides with a built-in plugin")
	}
	plugin := &ExternalPlugin{
		id:          id,
		folder:      folder,
		meta:        meta,
		status:      "loaded",
		permissions: map[string]bool{},
		hooks:       map[string][]goja.Callable{},
	}
	if perms, ok := meta["permissions"].([]any); ok {
		for _, raw := range perms {
			p, _ := raw.(string)
			if p != "request" && p != "response" && p != "gateway" {
				return nil, fmt.Errorf("invalid permission %q", p)
			}
			plugin.permissions[p] = true
		}
	} else {
		for _, p := range []string{"request", "response", "gateway"} {
			plugin.permissions[p] = true
		}
	}
	if api, ok := meta["api"].(float64); !ok || int(api) != PluginAPI {
		plugin.status = "unsupported"
		plugin.errMsg = fmt.Sprintf("plugin API %v, expected %d", meta["api"], PluginAPI)
		return plugin, nil
	}
	if minVersion := asString(meta["min_version"]); minVersion != "" &&
		versionTuple(AppVersion).less(versionTuple(minVersion)) {
		plugin.status = "unsupported"
		plugin.errMsg = fmt.Sprintf("requires %s %s or newer", AppName, minVersion)
		return plugin, nil
	}
	entry := asString(meta["entry"])
	if entry == "" {
		entry = "plugin.js"
	}
	entryPath := filepath.Join(folder, filepath.FromSlash(entry))
	absFolder, _ := filepath.Abs(folder)
	absEntry, _ := filepath.Abs(entryPath)
	if !strings.HasPrefix(absEntry, absFolder+string(os.PathSeparator)) {
		return nil, fmt.Errorf("entry points outside the plugin folder")
	}
	if !strings.HasSuffix(strings.ToLower(absEntry), ".js") {
		return nil, fmt.Errorf("entry must be a .js file")
	}
	source, err := os.ReadFile(absEntry)
	if err != nil {
		return nil, fmt.Errorf("entry file not found")
	}
	plugin.vm = goja.New()
	api := plugin.vm.NewObject()
	_ = api.Set("id", plugin.id)
	_ = api.Set("pluginDir", folder)
	_ = api.Set("dataDir", m.agent.dataDir)
	_ = api.Set("config", pluginConfigCopy(m.agent.cfg.Plugin(plugin.id)))
	_ = api.Set("settings", m.agent.settings.Load())
	_ = api.Set("log", func(call goja.FunctionCall) goja.Value {
		m.log(plugin.id, call.Argument(0).String())
		return goja.Undefined()
	})
	_ = api.Set("hit", func(call goja.FunctionCall) goja.Value {
		m.agent.hit(plugin.id)
		return goja.Undefined()
	})
	register := func(kind string) func(goja.FunctionCall) goja.Value {
		return func(call goja.FunctionCall) goja.Value {
			fn, ok := goja.AssertFunction(call.Argument(0))
			if ok && plugin.permissions[kind] {
				plugin.hooks[kind] = append(plugin.hooks[kind], fn)
			}
			return goja.Undefined()
		}
	}
	_ = api.Set("onRequest", register("request"))
	_ = api.Set("onResponse", register("response"))
	_ = api.Set("onGateway", register("gateway"))
	_ = plugin.vm.Set("api", api)

	if _, err := plugin.vm.RunScript(absEntry, string(source)); err != nil {
		return nil, fmt.Errorf("script: %v", err)
	}
	if setup, ok := goja.AssertFunction(plugin.vm.Get("setup")); ok {
		if _, err := setup(goja.Undefined(), api); err != nil {
			return nil, fmt.Errorf("setup: %v", err)
		}
	}
	for _, kind := range []string{"request", "response", "gateway"} {
		name := map[string]string{"request": "onRequest", "response": "onResponse", "gateway": "onGateway"}[kind]
		if fn, ok := goja.AssertFunction(plugin.vm.Get(name)); ok && plugin.permissions[kind] {
			plugin.hooks[kind] = append(plugin.hooks[kind], fn)
		}
	}
	return plugin, nil
}

func pluginConfigCopy(cfg map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range cfg {
		out[k] = v
	}
	return out
}

type semver [3]int

func versionTuple(value string) semver {
	parts := reVersion.FindAllString(value, -1)
	var out semver
	for i := 0; i < len(parts) && i < 3; i++ {
		fmt.Sscanf(parts[i], "%d", &out[i])
	}
	return out
}

func (v semver) less(other semver) bool {
	for i := 0; i < 3; i++ {
		if v[i] != other[i] {
			return v[i] < other[i]
		}
	}
	return false
}

func (m *ExternalManager) log(id, message string) {
	path := filepath.Join(m.agent.dataDir, "external-plugins.log")
	if info, err := os.Stat(path); err == nil && info.Size() > 512*1024 {
		_ = os.Rename(path, path+".old")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s [%s] %s\n", time.Now().Format("2006-01-02 15:04:05"), id, message)
}

func (m *ExternalManager) fail(plugin *ExternalPlugin, err error) {
	plugin.failures++
	plugin.errMsg = err.Error()
	if plugin.failures >= 3 {
		plugin.status = "disabled"
	} else {
		plugin.status = "error"
	}
	m.log(plugin.id, plugin.errMsg)
}

func (m *ExternalManager) enabled(plugin *ExternalPlugin) bool {
	return boolCfg(m.agent.cfg.Plugin(plugin.id)["enabled"])
}

func (p *ExternalPlugin) callLocked(kind string, args ...goja.Value) (goja.Value, error) {
	var last goja.Value
	for _, fn := range p.hooks[kind] {
		value, err := fn(goja.Undefined(), args...)
		if err != nil {
			return nil, err
		}
		last = value
	}
	return last, nil
}

func (m *ExternalManager) RunRequest(req *http.Request, body []byte) []byte {
	for _, plugin := range m.Items() {
		if plugin.status != "loaded" && plugin.status != "error" {
			continue
		}
		if !m.enabled(plugin) || len(plugin.hooks["request"]) == 0 || plugin.failures >= 3 {
			continue
		}
		body = m.runRequest(plugin, req, body)
	}
	return body
}

func (m *ExternalManager) runRequest(plugin *ExternalPlugin, req *http.Request, body []byte) []byte {
	plugin.mu.Lock()
	defer plugin.mu.Unlock()
	obj := plugin.vm.NewObject()
	_ = obj.Set("method", req.Method)
	_ = obj.Set("host", req.Host)
	_ = obj.Set("path", req.URL.Path)
	_ = obj.Set("query", req.URL.RawQuery)
	_ = obj.Set("body", string(body))
	headers := plugin.vm.NewObject()
	for key, values := range req.Header {
		_ = headers.Set(key, strings.Join(values, ", "))
	}
	_ = obj.Set("headers", headers)
	if _, err := plugin.callLocked("request", obj); err != nil {
		m.fail(plugin, err)
		return body
	}
	if value := obj.Get("body"); value != nil && !goja.IsUndefined(value) {
		body = []byte(value.String())
	}
	if value := obj.Get("path"); value != nil && !goja.IsUndefined(value) {
		if path := value.String(); path != "" {
			req.URL.Path = path
		}
	}
	exported := headers.Export()
	if mapHeaders, ok := exported.(map[string]any); ok {
		for key, raw := range mapHeaders {
			if text, ok := raw.(string); ok {
				req.Header.Set(key, text)
			}
		}
	}
	return body
}

func (m *ExternalManager) RunResponse(req *http.Request, resp *http.Response, data any) {
	for _, plugin := range m.Items() {
		if plugin.status != "loaded" && plugin.status != "error" {
			continue
		}
		if !m.enabled(plugin) || len(plugin.hooks["response"]) == 0 || plugin.failures >= 3 {
			continue
		}
		m.runResponse(plugin, req, resp, data)
	}
}

func (m *ExternalManager) runResponse(plugin *ExternalPlugin, req *http.Request, resp *http.Response, data any) {
	plugin.mu.Lock()
	defer plugin.mu.Unlock()
	obj := plugin.vm.NewObject()
	_ = obj.Set("status", resp.StatusCode)
	_ = obj.Set("method", req.Method)
	_ = obj.Set("path", req.URL.Path)
	_ = obj.Set("json", data)
	if _, err := plugin.callLocked("response", obj); err != nil {
		m.fail(plugin, err)
	}
}

func (m *ExternalManager) RunGateway(payload map[string]any) {
	for _, plugin := range m.Items() {
		if plugin.status != "loaded" && plugin.status != "error" {
			continue
		}
		if !m.enabled(plugin) || len(plugin.hooks["gateway"]) == 0 || plugin.failures >= 3 {
			continue
		}
		m.runGateway(plugin, payload)
	}
}

func (m *ExternalManager) runGateway(plugin *ExternalPlugin, payload map[string]any) {
	plugin.mu.Lock()
	defer plugin.mu.Unlock()
	if _, err := plugin.callLocked("gateway", plugin.vm.ToValue(payload)); err != nil {
		m.fail(plugin, err)
	}
}

func (m *ExternalManager) ManifestEntries() []map[string]any {
	var out []map[string]any
	for _, plugin := range m.Items() {
		meta := plugin.meta
		title := asString(meta["name"])
		if title == "" {
			title = asString(meta["title"])
		}
		if title == "" {
			title = plugin.id
		}
		desc := asString(meta["description"])
		descEn := asString(meta["description_en"])
		if descEn == "" {
			descEn = desc
		}
		note := plugin.errMsg
		if note == "" {
			note = asString(meta["note"])
		}
		entry := map[string]any{
			"id":       plugin.id,
			"title":    title,
			"desc":     desc,
			"desc_en":  descEn,
			"group":    "external",
			"origin":   "external",
			"external": true,
			"version":  asString(meta["version"]),
			"status":   plugin.status,
		}
		if note != "" {
			entry["note"] = note
			entry["note_en"] = note
		}
		out = append(out, entry)
	}
	return out
}
