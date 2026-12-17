// Aviary - network plugin platform for the Phoenix Discord client.
// Copyright (C) 2026 xeraze
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func (a *Agent) startCacheSync() {
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			if boolCfg(a.cfg.Plugin("cacheSync")["enabled"]) {
				func() {
					defer func() { _ = recover() }()
					a.syncCache()
				}()
			}
			<-ticker.C
		}
	}()
}

func (a *Agent) cacheRoot() string {
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		return ""
	}
	return filepath.Join(local, "DiscordPhoenix", "store")
}

func (a *Agent) syncCache() {
	root := a.cacheRoot()
	if root == "" {
		return
	}
	matches, _ := filepath.Glob(filepath.Join(root, "*", "cache.sqlite"))
	synced := false
	for _, path := range matches {
		if err := a.syncCacheDB(path); err != nil {
			agentLog("cache sync %s: %v", path, err)
			continue
		}
		synced = true
	}
	if synced {
		a.hit("cacheSync")
	}
}

func (a *Agent) syncCacheDB(path string) error {
	tmp, err := os.MkdirTemp("", "aviary-cache-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)

	for _, suffix := range []string{"", "-wal", "-shm"} {
		src := path + suffix
		if _, err := os.Stat(src); err != nil {
			continue
		}
		blob, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(tmp, "cache.sqlite"+suffix), blob, 0o600); err != nil {
			return err
		}
	}

	db, err := sql.Open("sqlite", filepath.Join(tmp, "cache.sqlite"))
	if err != nil {
		return err
	}
	defer db.Close()

	var guilds [][4]any
	var channels [][4]any
	var messages [][10]any
	seenAt := nowISO()

	if rows, err := db.Query("SELECT v FROM guilds"); err == nil {
		for rows.Next() {
			var blob []byte
			if rows.Scan(&blob) != nil {
				continue
			}
			var d map[string]any
			if json.Unmarshal(blob, &d) != nil {
				continue
			}
			props := d
			if nested, ok := d["properties"].(map[string]any); ok {
				props = nested
			}
			gid := asString(props["id"])
			name := asString(props["name"])
			if gid != "" && name != "" {
				guilds = append(guilds, [4]any{gid, name, props["icon"], nil})
			}
		}
		_ = rows.Close()
	}

	if rows, err := db.Query("SELECT k, v FROM channels"); err == nil {
		for rows.Next() {
			var key string
			var blob []byte
			if rows.Scan(&key, &blob) != nil {
				continue
			}
			var d map[string]any
			if json.Unmarshal(blob, &d) != nil {
				continue
			}
			cid := asString(d["id"])
			if cid == "" {
				continue
			}
			guild := asString(d["guild_id"])
			if guild == "" && strings.Contains(key, ":") {
				guild = strings.SplitN(key, ":", 2)[0]
			}
			var guildArg any
			if strings.Trim(guild, "0") != "" {
				guildArg = guild
			}
			channels = append(channels, [4]any{cid, guildArg, d["name"], asInt(d["type"])})
		}
		_ = rows.Close()
	}

	if rows, err := db.Query("SELECT k, v FROM messages"); err == nil {
		for rows.Next() {
			var key string
			var blob []byte
			if rows.Scan(&key, &blob) != nil {
				continue
			}
			var d map[string]any
			if json.Unmarshal(blob, &d) != nil {
				continue
			}
			mid := asString(d["id"])
			if mid == "" {
				continue
			}
			if _, ok := d["timestamp"]; !ok {
				continue
			}
			channel := asString(d["channel_id"])
			if channel == "" && strings.Contains(key, ":") {
				parts := strings.SplitN(key, ":", 3)
				if len(parts) > 1 {
					channel = parts[1]
				}
			}
			messages = append(messages, [10]any{
				mid, channel, d["guild_id"], asString(asMap(d["author"])["id"]),
				authorName(d), asString(d["content"]), attachmentsJSON(d),
				d["timestamp"], d["edited_timestamp"], seenAt,
			})
		}
		_ = rows.Close()
	}

	a.store.bulkUpsertNames(guilds, channels)
	a.store.bulkUpsertMessages(messages)
	return nil
}
