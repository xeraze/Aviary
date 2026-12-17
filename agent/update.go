// Aviary - network plugin platform for the Phoenix Discord client.
// Copyright (C) 2026 xeraze
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func httpClient(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout}
}

func (a *Agent) checkUpdate() map[string]any {
	result := map[string]any{
		"current": AppVersion, "latest": "", "available": false,
		"url": "", "sha256": "", "notes": "", "page": "", "error": "",
	}
	req, err := http.NewRequest(http.MethodGet, DefaultUpdateURL, nil)
	if err != nil {
		result["error"] = err.Error()
		return result
	}
	req.Header.Set("User-Agent", AppName+"/"+AppVersion)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := httpClient(10 * time.Second).Do(req)
	if err != nil {
		result["error"] = err.Error()
		return result
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if err != nil {
		result["error"] = err.Error()
		return result
	}
	var data map[string]any
	if err := json.Unmarshal(raw, &data); err != nil {
		result["error"] = err.Error()
		return result
	}
	if _, ok := data["tag_name"]; ok || data["assets"] != nil {
		data = githubRelease(data)
	}
	latest := strings.TrimSpace(asString(data["version"]))
	result["latest"] = latest
	result["url"] = strings.TrimSpace(asString(data["url"]))
	result["sha256"] = strings.ToLower(strings.TrimSpace(asString(data["sha256"])))
	result["notes"] = truncate(strings.TrimSpace(asString(data["notes"])), 4000)
	result["page"] = strings.TrimSpace(asString(data["page"]))
	if latest != "" && result["url"] != "" {
		result["available"] = versionTuple(AppVersion).less(versionTuple(latest))
	}
	return result
}

func githubRelease(data map[string]any) map[string]any {
	tag := strings.TrimSpace(asString(data["tag_name"]))
	version := strings.TrimLeft(tag, "vV")
	var asset map[string]any
	if assets, ok := data["assets"].([]any); ok {
		for _, raw := range assets {
			item, _ := raw.(map[string]any)
			if item == nil {
				continue
			}
			name := strings.ToLower(asString(item["name"]))
			if !strings.HasSuffix(name, ".exe") {
				continue
			}
			if strings.Contains(name, "setup") {
				asset = item
				break
			}
			if asset == nil {
				asset = item
			}
		}
	}
	result := map[string]any{
		"version": version,
		"url":     strings.TrimSpace(asString(asset["browser_download_url"])),
		"sha256":  "",
		"notes":   truncate(strings.TrimSpace(asString(data["body"])), 500),
		"page":    strings.TrimSpace(asString(data["html_url"])),
	}
	digest := strings.ToLower(strings.TrimSpace(asString(asset["digest"])))
	if strings.HasPrefix(digest, "sha256:") {
		result["sha256"] = digest[7:]
	}
	return result
}

func (a *Agent) listReleases() map[string]any {
	result := map[string]any{"releases": []any{}, "error": ""}
	req, err := http.NewRequest(http.MethodGet, ChangelogURL, nil)
	if err != nil {
		result["error"] = err.Error()
		return result
	}
	req.Header.Set("User-Agent", AppName+"/"+AppVersion)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := httpClient(10 * time.Second).Do(req)
	if err != nil {
		result["error"] = err.Error()
		return result
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
	if err != nil {
		result["error"] = err.Error()
		return result
	}
	var data []any
	if err := json.Unmarshal(raw, &data); err != nil {
		result["error"] = err.Error()
		return result
	}
	releases := []any{}
	for i, raw := range data {
		if i >= 10 {
			break
		}
		item, _ := raw.(map[string]any)
		if item == nil || boolCfg(item["draft"]) {
			continue
		}
		tag := strings.TrimSpace(asString(item["tag_name"]))
		version := strings.TrimLeft(tag, "vV")
		name := strings.TrimSpace(asString(item["name"]))
		if name == "" {
			name = version
		}
		date := asString(item["published_at"])
		if date == "" {
			date = asString(item["created_at"])
		}
		if len(date) > 10 {
			date = date[:10]
		}
		releases = append(releases, map[string]any{
			"version":    version,
			"name":       name,
			"date":       date,
			"notes":      truncate(strings.TrimSpace(asString(item["body"])), 8000),
			"url":        strings.TrimSpace(asString(item["html_url"])),
			"prerelease": boolCfg(item["prerelease"]),
		})
	}
	result["releases"] = releases
	return result
}

func (a *Agent) installUpdate() map[string]any {
	if a.inVoiceNow() {
		return map[string]any{"ok": false, "error": "You are in a voice channel. Leave it before installing the update."}
	}
	info := a.checkUpdate()
	if !boolCfg(info["available"]) {
		message := asString(info["error"])
		if message == "" {
			message = "no update available"
		}
		return map[string]any{"ok": false, "error": message}
	}
	version := asString(info["latest"])
	folder := filepath.Join(a.dataDir, "update")
	_ = os.MkdirAll(folder, 0o755)
	target := filepath.Join(folder, "Aviary-Setup-"+version+".exe")

	resp, err := httpClient(120 * time.Second).Get(asString(info["url"]))
	if err != nil {
		return map[string]any{"ok": false, "error": err.Error()}
	}
	defer resp.Body.Close()
	out, err := os.Create(target)
	if err != nil {
		return map[string]any{"ok": false, "error": err.Error()}
	}
	hasher := sha256.New()
	_, copyErr := io.Copy(io.MultiWriter(out, hasher), resp.Body)
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(target)
		return map[string]any{"ok": false, "error": copyErr.Error()}
	}
	if closeErr != nil {
		_ = os.Remove(target)
		return map[string]any{"ok": false, "error": closeErr.Error()}
	}
	expected := asString(info["sha256"])
	actual := hex.EncodeToString(hasher.Sum(nil))
	if expected != "" && !strings.EqualFold(expected, actual) {
		_ = os.Remove(target)
		return map[string]any{"ok": false, "error": "sha256 mismatch"}
	}
	if expected == "" {
		a.external.log("update", "feed has no sha256; downloaded over HTTPS from "+asString(info["url"]))
	}

	go func() {
		time.Sleep(time.Second)
		cmd := exec.Command(target, "/S")
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x00000008, HideWindow: true}
		if err := cmd.Start(); err != nil {
			agentLog("update launch failed: %v", err)
		} else {
			_ = cmd.Process.Release()
		}
	}()
	return map[string]any{"ok": true, "version": version}
}

func truncate(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	return text[:limit]
}

func (a *Agent) readManifest() map[string]any {
	raw := map[string]any{"groups": []any{}, "plugins": []any{}}
	path := filepath.Join(a.root, "plugins", "manifest.json")
	if blob, err := os.ReadFile(path); err == nil {
		var loaded map[string]any
		if json.Unmarshal(blob, &loaded) == nil {
			raw = loaded
		}
	}
	if _, ok := raw["groups"].([]any); !ok {
		raw["groups"] = []any{}
	}
	if _, ok := raw["plugins"].([]any); !ok {
		raw["plugins"] = []any{}
	}
	external := a.external.ManifestEntries()
	if len(external) > 0 {
		groups, _ := raw["groups"].([]any)
		found := false
		for _, g := range groups {
			if gm, ok := g.(map[string]any); ok && asString(gm["id"]) == "external" {
				found = true
			}
		}
		if !found {
			groups = append(groups, map[string]any{"id": "external", "title": "Сторонние", "title_en": "External"})
			raw["groups"] = groups
		}
		plugins, _ := raw["plugins"].([]any)
		for _, item := range external {
			plugins = append(plugins, item)
		}
		raw["plugins"] = plugins
	}
	return raw
}
