// Aviary - network plugin platform for the Phoenix Discord client.
// Copyright (C) 2026 xeraze
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/windows/registry"
)

const (
	AppName    = "Aviary"
	AppVersion = "1.0.0"
	PluginAPI  = 2

	DefaultUpdateURL = "https://api.github.com/repos/xeraze/Aviary/releases/latest"
	ChangelogURL     = "https://api.github.com/repos/xeraze/Aviary/releases?per_page=10"

	AutostartName = "Aviary"
	RunKey        = `Software\Microsoft\Windows\CurrentVersion\Run`
	AppKey        = `Software\Aviary`
)

var mitmHosts = []string{"discord.com", "discord.gg", "media.discordapp.net"}

var defaultConfig = map[string]any{
	"plugins": map[string]any{
		"messageLogger":       map[string]any{"enabled": true, "logDeletes": true, "logEdits": true},
		"noTrack":             map[string]any{"enabled": true},
		"cacheSync":           map[string]any{"enabled": true},
		"fixImages":           map[string]any{"enabled": true},
		"silentTyping":        map[string]any{"enabled": false},
		"noReplyMention":      map[string]any{"enabled": false},
		"disableImageProxy":   map[string]any{"enabled": false},
		"suppressEmbeds":      map[string]any{"enabled": false},
		"noReferrer":          map[string]any{"enabled": true},
		"anonymiseFiles":      map[string]any{"enabled": false},
		"noEmbeds":            map[string]any{"enabled": false},
		"fixYoutubeEmbeds":    map[string]any{"enabled": false},
		"relationshipNotifier": map[string]any{"enabled": false},
	},
}

func deepCopy(v any) any {
	raw, _ := json.Marshal(v)
	var out any
	_ = json.Unmarshal(raw, &out)
	return out
}

func normalizeConfig(raw any) map[string]any {
	base := deepCopy(defaultConfig).(map[string]any)
	plugins := base["plugins"].(map[string]any)
	src, ok := raw.(map[string]any)
	if !ok {
		return base
	}
	userPlugins, ok := src["plugins"].(map[string]any)
	if !ok {
		return base
	}
	for name, values := range userPlugins {
		vm, ok := values.(map[string]any)
		if !ok {
			continue
		}
		target, ok := plugins[name].(map[string]any)
		if !ok {
			target = map[string]any{}
			plugins[name] = target
		}
		for key, value := range vm {
			if b, ok := value.(bool); ok {
				target[key] = b
			}
		}
	}
	return base
}

// ConfigStore keeps config.json cached until its modification time changes.
type ConfigStore struct {
	mu    sync.Mutex
	path  string
	mtime time.Time
	data  map[string]any
}

func NewConfigStore(path string) *ConfigStore {
	return &ConfigStore{path: path}
}

func (c *ConfigStore) Load() map[string]any {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.data != nil {
		if info, err := os.Stat(c.path); err == nil && info.ModTime().Equal(c.mtime) {
			return c.data
		}
	}
	var raw any
	if blob, err := os.ReadFile(c.path); err == nil {
		_ = json.Unmarshal(blob, &raw)
	}
	c.data = normalizeConfig(raw)
	if info, err := os.Stat(c.path); err == nil {
		c.mtime = info.ModTime()
	}
	return c.data
}

func (c *ConfigStore) Plugin(name string) map[string]any {
	cfg := c.Load()
	if plugins, ok := cfg["plugins"].(map[string]any); ok {
		if out, ok := plugins[name].(map[string]any); ok {
			return out
		}
	}
	return map[string]any{}
}

func (c *ConfigStore) Save(raw any) map[string]any {
	cfg := normalizeConfig(raw)
	tmp := c.path + ".tmp"
	if blob, err := json.MarshalIndent(cfg, "", "    "); err == nil {
		blob = append(blob, '\n')
		if err := os.WriteFile(tmp, blob, 0o644); err == nil {
			_ = os.Rename(tmp, c.path)
		}
	}
	c.mu.Lock()
	c.data = cfg
	if info, err := os.Stat(c.path); err == nil {
		c.mtime = info.ModTime()
	}
	c.mu.Unlock()
	return cfg
}

type Settings struct {
	StartMinimized bool   `json:"startMinimized"`
	Notifications  bool   `json:"notifications"`
	NotifyDeletes  bool   `json:"notifyDeletes"`
	NotifyEdits    bool   `json:"notifyEdits"`
	Language       string `json:"language"`
	AutoUpdate     bool   `json:"autoUpdate"`
	PhoenixExe     string `json:"phoenixExe"`
}

var defaultSettings = Settings{
	StartMinimized: false,
	Notifications:  true,
	NotifyDeletes:  true,
	NotifyEdits:    true,
	Language:       "en",
	AutoUpdate:     false,
	PhoenixExe:     "",
}

type SettingsStore struct {
	mu   sync.Mutex
	path string
}

func NewSettingsStore(path string) *SettingsStore { return &SettingsStore{path: path} }

func (s *SettingsStore) Load() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := defaultSettings
	blob, err := os.ReadFile(s.path)
	if err != nil {
		return out
	}
	var raw struct {
		StartMinimized *bool   `json:"startMinimized"`
		Notifications  *bool   `json:"notifications"`
		NotifyDeletes  *bool   `json:"notifyDeletes"`
		NotifyEdits    *bool   `json:"notifyEdits"`
		Language       *string `json:"language"`
		AutoUpdate     *bool   `json:"autoUpdate"`
		PhoenixExe     *string `json:"phoenixExe"`
	}
	if json.Unmarshal(blob, &raw) != nil {
		return out
	}
	if raw.StartMinimized != nil {
		out.StartMinimized = *raw.StartMinimized
	}
	if raw.Notifications != nil {
		out.Notifications = *raw.Notifications
	}
	if raw.NotifyDeletes != nil {
		out.NotifyDeletes = *raw.NotifyDeletes
	}
	if raw.NotifyEdits != nil {
		out.NotifyEdits = *raw.NotifyEdits
	}
	if raw.Language != nil && len(*raw.Language) <= 16 {
		out.Language = *raw.Language
	}
	if raw.AutoUpdate != nil {
		out.AutoUpdate = *raw.AutoUpdate
	}
	if raw.PhoenixExe != nil && len(*raw.PhoenixExe) <= 1024 {
		out.PhoenixExe = *raw.PhoenixExe
	}
	return out
}

func (s *SettingsStore) Save(changes map[string]any) Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := defaultSettings
	if blob, err := os.ReadFile(s.path); err == nil {
		_ = json.Unmarshal(blob, &out)
	}
	if b, ok := changes["startMinimized"].(bool); ok {
		out.StartMinimized = b
	}
	if b, ok := changes["notifications"].(bool); ok {
		out.Notifications = b
	}
	if b, ok := changes["notifyDeletes"].(bool); ok {
		out.NotifyDeletes = b
	}
	if b, ok := changes["notifyEdits"].(bool); ok {
		out.NotifyEdits = b
	}
	if v, ok := changes["language"].(string); ok && len(v) <= 16 {
		out.Language = v
	}
	if b, ok := changes["autoUpdate"].(bool); ok {
		out.AutoUpdate = b
	}
	if v, ok := changes["phoenixExe"].(string); ok && len(v) <= 1024 {
		out.PhoenixExe = v
	}
	tmp := s.path + ".tmp"
	if blob, err := json.MarshalIndent(out, "", "    "); err == nil {
		blob = append(blob, '\n')
		if os.WriteFile(tmp, blob, 0o644) == nil {
			_ = os.Rename(tmp, s.path)
		}
	}
	return out
}

func (s *SettingsStore) Text(en, ru string) string {
	if s.Load().Language == "ru" {
		return ru
	}
	return en
}

func autostartCommand(root string) string {
	return `"` + filepath.Join(root, AppName+".exe") + `" --minimized`
}

func autostartEnabled(root string) bool {
	key, err := registry.OpenKey(registry.CURRENT_USER, RunKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()
	value, _, err := key.GetStringValue(AutostartName)
	if err != nil {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(value), strings.TrimSpace(autostartCommand(root)))
}

func setAutostart(root string, enabled bool) bool {
	if enabled {
		if info, err := os.Stat(filepath.Join(root, AppName+".exe")); err != nil || info.IsDir() {
			return false
		}
	}
	key, err := registry.OpenKey(registry.CURRENT_USER, RunKey, registry.SET_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()
	if enabled {
		_ = key.SetStringValue(AutostartName, autostartCommand(root))
	} else {
		_ = key.DeleteValue(AutostartName)
	}
	return autostartEnabled(root)
}

func saveCertThumbprint(thumb string) {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, AppKey, registry.SET_VALUE)
	if err != nil {
		return
	}
	defer key.Close()
	_ = key.SetStringValue("CertThumbprint", thumb)
}

func readCertThumbprint() string {
	key, err := registry.OpenKey(registry.CURRENT_USER, AppKey, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer key.Close()
	value, _, err := key.GetStringValue("CertThumbprint")
	if err != nil {
		return ""
	}
	return value
}
