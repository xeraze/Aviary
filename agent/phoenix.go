// Aviary - network plugin platform for the Phoenix Discord client.
// Copyright (C) 2026 xeraze
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows/registry"
)

func phoenixRunning() bool {
	cmd := exec.Command("tasklist", "/FI", "IMAGENAME eq DiscordDevelopment.exe", "/NH")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	out, err := cmd.Output()
	if err != nil {
		return false
	}
	return strings.Contains(strings.ToLower(string(out)), "discorddevelopment.exe")
}

func (a *Agent) findPhoenixExe() string {
	candidates := []string{}
	if env := strings.TrimSpace(os.Getenv("PHOENIX_EXE")); env != "" {
		candidates = append(candidates, env)
	}
	if pref := strings.TrimSpace(a.settings.Load().PhoenixExe); pref != "" {
		candidates = append(candidates, pref)
	}
	if key, err := registry.OpenKey(registry.CURRENT_USER, AppKey, registry.QUERY_VALUE); err == nil {
		if value, _, err := key.GetStringValue("PhoenixExe"); err == nil && value != "" {
			candidates = append(candidates, value)
		}
		key.Close()
	}

	local := os.Getenv("LOCALAPPDATA")
	programFiles := os.Getenv("ProgramFiles")
	candidates = append(candidates,
		filepath.Join(a.root, "DiscordDevelopment.exe"),
		filepath.Join(filepath.Dir(a.root), "Phoenix", "DiscordDevelopment.exe"),
		filepath.Join(local, "DiscordPhoenix", "DiscordDevelopment.exe"),
		filepath.Join(local, "Programs", "Phoenix", "DiscordDevelopment.exe"),
		filepath.Join(programFiles, "Phoenix", "DiscordDevelopment.exe"),
	)
	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	if len(candidates) > 0 {
		return candidates[0]
	}
	return "DiscordDevelopment.exe"
}

func (a *Agent) inVoiceNow() bool {
	a.voiceMu.Lock()
	defer a.voiceMu.Unlock()
	return a.inVoice
}

func (a *Agent) startPhoenix(restart bool) map[string]any {
	exe := a.findPhoenixExe()
	running := phoenixRunning()
	if running && !restart {
		return map[string]any{"ok": true, "running": true, "started": false, "exe": exe}
	}
	if running && restart {
		if a.inVoiceNow() {
			return map[string]any{"ok": false, "error": "You are in a voice channel. Leave it before restarting Phoenix."}
		}
		kill := exec.Command("taskkill", "/IM", "DiscordDevelopment.exe", "/F")
		kill.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
		_ = kill.Run()
		time.Sleep(2 * time.Second)
	}
	if info, err := os.Stat(exe); err != nil || info.IsDir() {
		return map[string]any{"ok": false, "error": "DiscordDevelopment.exe was not found. Set its path in Settings."}
	}
	proxy := "http://127.0.0.1:" + itoa(a.proxyPort)
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(),
		"HTTP_PROXY="+proxy, "HTTPS_PROXY="+proxy, "ALL_PROXY="+proxy,
		"http_proxy="+proxy, "https_proxy="+proxy, "all_proxy="+proxy,
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x00000008, HideWindow: true}
	if err := cmd.Start(); err != nil {
		return map[string]any{"ok": false, "error": err.Error()}
	}
	_ = cmd.Process.Release()
	return map[string]any{"ok": true, "running": true, "started": true, "exe": exe}
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	digits := ""
	for value > 0 {
		digits = string(rune('0'+value%10)) + digits
		value /= 10
	}
	return digits
}
