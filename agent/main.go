// Aviary - network plugin platform for the Phoenix Discord client.
// Copyright (C) 2026 xeraze
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type Agent struct {
	root      string
	dataDir   string
	cfg       *ConfigStore
	settings  *SettingsStore
	store     *Store
	ca        *CA
	hits      *Hits
	notices   *Notices
	external  *ExternalManager
	proxyPort int
	uiPort    int

	voiceMu sync.Mutex
	inVoice bool
	selfID  string
}

var (
	logMu   sync.Mutex
	logFile string
)

func initLog(root string) {
	logFile = filepath.Join(root, "data", "agent.log")
	_ = os.MkdirAll(filepath.Dir(logFile), 0o755)
}

func agentLog(format string, args ...any) {
	logMu.Lock()
	defer logMu.Unlock()
	if logFile == "" {
		return
	}
	if info, err := os.Stat(logFile); err == nil && info.Size() > 1024*1024 {
		_ = os.Rename(logFile, logFile+".old")
	}
	f, err := os.OpenFile(logFile, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = fmt.Fprintf(f, "%s %s\n", time.Now().Format("2006-01-02 15:04:05"), fmt.Sprintf(format, args...))
}

func findRoot() string {
	if env := strings.TrimSpace(os.Getenv("AVIARY_ROOT")); env != "" {
		return env
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		if strings.EqualFold(filepath.Base(dir), "core") {
			return filepath.Dir(dir)
		}
		if _, err := os.Stat(filepath.Join(dir, "plugins")); err == nil {
			return dir
		}
	}
	if cwd, err := os.Getwd(); err == nil {
		for dir := cwd; ; dir = filepath.Dir(dir) {
			if _, err := os.Stat(filepath.Join(dir, "plugins")); err == nil {
				return dir
			}
			if filepath.Dir(dir) == dir {
				break
			}
		}
	}
	if exe, err := os.Executable(); err == nil {
		return filepath.Dir(exe)
	}
	return "."
}

func envPort(name string, fallback int) int {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return fallback
	}
	port := 0
	_, _ = fmt.Sscanf(value, "%d", &port)
	if port <= 0 || port > 65535 {
		return fallback
	}
	return port
}

func hasArg(name string) bool {
	for _, arg := range os.Args[1:] {
		if strings.EqualFold(arg, name) {
			return true
		}
	}
	return false
}

func main() {
	root := findRoot()
	initLog(root)
	dataDir := filepath.Join(root, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return
	}

	agent := &Agent{
		root:      root,
		dataDir:   dataDir,
		proxyPort: envPort("AVIARY_PROXY_PORT", 8899),
		uiPort:    envPort("AVIARY_UI_PORT", 8123),
		hits:      NewHits(),
		notices:   NewNotices(),
	}
	agent.cfg = NewConfigStore(filepath.Join(dataDir, "config.json"))
	agent.settings = NewSettingsStore(filepath.Join(dataDir, "settings.json"))
	if _, err := os.Stat(filepath.Join(dataDir, "config.json")); err != nil {
		agent.cfg.Save(defaultConfig)
	}
	if _, err := os.Stat(filepath.Join(dataDir, "settings.json")); err != nil {
		agent.settings.Save(map[string]any{})
	}

	store, err := NewStore(filepath.Join(dataDir, "netmod.sqlite3"))
	if err != nil {
		agentLog("database: %v", err)
		return
	}
	agent.store = store
	defer store.Close()

	ca, err := loadOrCreateCA(filepath.Join(dataDir, "certs"))
	if err != nil {
		agentLog("certificate authority: %v", err)
		return
	}
	agent.ca = ca
	if ca.ensureTrusted() {
		saveCertThumbprint(ca.Thumbprint())
		agentLog("certificate %s trusted", ca.Thumbprint())
	} else {
		agentLog("certificate %s is NOT trusted; Phoenix will not accept the proxy", ca.Thumbprint())
	}

	agent.external = NewExternalManager(agent)
	agent.external.Reload()

	proxyAddr := fmt.Sprintf("127.0.0.1:%d", agent.proxyPort)
	if _, err := agent.startProxy(proxyAddr); err != nil {
		agentLog("proxy: %v", err)
		return
	}
	uiAddr := fmt.Sprintf("127.0.0.1:%d", agent.uiPort)
	if _, err := agent.startAPI(uiAddr); err != nil {
		agentLog("ui: %v", err)
		return
	}

	agent.startCacheSync()
	agentLog("%s %s started (root=%s, proxy=%s, ui=%s)", AppName, AppVersion, root, proxyAddr, uiAddr)

	if hasArg("--phoenix") {
		go func() {
			time.Sleep(500 * time.Millisecond)
			result := agent.startPhoenix(false)
			agentLog("phoenix start: %v", result)
		}()
	}

	select {}
}
