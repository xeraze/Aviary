// Aviary - network plugin platform for the Phoenix Discord client.
// Copyright (C) 2026 xeraze
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS guilds (
    id TEXT PRIMARY KEY,
    name TEXT,
    icon TEXT
);
CREATE TABLE IF NOT EXISTS channels (
    id TEXT PRIMARY KEY,
    guild_id TEXT,
    name TEXT,
    type INTEGER
);
CREATE TABLE IF NOT EXISTS messages (
    id TEXT PRIMARY KEY,
    channel_id TEXT,
    guild_id TEXT,
    author_id TEXT,
    author_name TEXT,
    content TEXT,
    attachments TEXT,
    timestamp TEXT,
    edited_timestamp TEXT,
    deleted_at TEXT,
    seen_at TEXT
);
CREATE TABLE IF NOT EXISTS edits (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    message_id TEXT,
    old_content TEXT,
    new_content TEXT,
    at TEXT
);
CREATE INDEX IF NOT EXISTS idx_messages_deleted ON messages(deleted_at);
CREATE INDEX IF NOT EXISTS idx_messages_edited ON messages(edited_timestamp);
CREATE INDEX IF NOT EXISTS idx_messages_channel ON messages(channel_id);
`

func nowISO() string {
	return time.Now().UTC().Format("2006-01-02T15:04:05+00:00")
}

type Store struct {
	db *sql.DB
}

func NewStore(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("PRAGMA journal_mode=WAL"); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() { _ = s.db.Close() }

func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func asString(v any) string {
	if v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	case json.Number:
		return t.String()
	case float64:
		return fmt.Sprintf("%.0f", t)
	default:
		return fmt.Sprint(t)
	}
}

func asInt(v any) int {
	switch t := v.(type) {
	case float64:
		return int(t)
	case int:
		return t
	case json.Number:
		i, _ := t.Int64()
		return int(i)
	}
	return 0
}

func attachmentsJSON(d map[string]any) string {
	out := []map[string]any{}
	if list, ok := d["attachments"].([]any); ok {
		for _, raw := range list {
			a := asMap(raw)
			if a == nil {
				continue
			}
			out = append(out, map[string]any{
				"filename":     a["filename"],
				"url":          a["url"],
				"content_type": a["content_type"],
				"size":         a["size"],
			})
		}
	}
	blob, _ := json.Marshal(out)
	return string(blob)
}

func authorName(d map[string]any) string {
	author := asMap(d["author"])
	if author == nil {
		return ""
	}
	if name := asString(author["global_name"]); name != "" {
		return name
	}
	return asString(author["username"])
}

func (s *Store) ingestReady(d map[string]any) {
	guilds, _ := d["guilds"].([]any)
	for _, raw := range guilds {
		g := asMap(raw)
		if g == nil {
			continue
		}
		gid := asString(g["id"])
		if gid == "" {
			continue
		}
		_, _ = s.db.Exec(
			"INSERT INTO guilds(id, name, icon) VALUES(?,?,?) "+
				"ON CONFLICT(id) DO UPDATE SET name=excluded.name, icon=excluded.icon",
			gid, g["name"], g["icon"])
		channels, _ := g["channels"].([]any)
		for _, craw := range channels {
			c := asMap(craw)
			if c == nil {
				continue
			}
			_, _ = s.db.Exec(
				"INSERT INTO channels(id, guild_id, name, type) VALUES(?,?,?,?) "+
					"ON CONFLICT(id) DO UPDATE SET name=excluded.name, type=excluded.type",
				asString(c["id"]), gid, c["name"], asInt(c["type"]))
		}
	}
}

func (s *Store) ingestGuildCreate(d map[string]any) {
	s.ingestReady(map[string]any{"guilds": []any{d}})
}

func (s *Store) ingestChannel(d map[string]any) {
	_, _ = s.db.Exec(
		"INSERT INTO channels(id, guild_id, name, type) VALUES(?,?,?,?) "+
			"ON CONFLICT(id) DO UPDATE SET name=excluded.name, type=excluded.type",
		asString(d["id"]), d["guild_id"], d["name"], asInt(d["type"]))
}

func (s *Store) onMessageCreate(d map[string]any) {
	_, _ = s.db.Exec(
		"INSERT INTO messages(id, channel_id, guild_id, author_id, author_name, content,"+
			" attachments, timestamp, edited_timestamp, seen_at)"+
			" VALUES(?,?,?,?,?,?,?,?,?,?)"+
			" ON CONFLICT(id) DO UPDATE SET content=excluded.content,"+
			" attachments=excluded.attachments, edited_timestamp=excluded.edited_timestamp",
		asString(d["id"]), d["channel_id"], d["guild_id"], asString(asMap(d["author"])["id"]),
		authorName(d), asString(d["content"]), attachmentsJSON(d), d["timestamp"],
		d["edited_timestamp"], nowISO())
}

func (s *Store) onMessageUpdate(d map[string]any) {
	mid := asString(d["id"])
	if mid == "" {
		return
	}
	newContent := asString(d["content"])
	editedTS := d["edited_timestamp"]
	var old sql.NullString
	err := s.db.QueryRow("SELECT content FROM messages WHERE id=?", mid).Scan(&old)
	if err == sql.ErrNoRows {
		_, _ = s.db.Exec(
			"INSERT INTO messages(id, channel_id, guild_id, author_id, author_name, content,"+
				" attachments, timestamp, edited_timestamp, seen_at)"+
				" VALUES(?,?,?,?,?,?,?,?,?,?)",
			mid, d["channel_id"], d["guild_id"], asString(asMap(d["author"])["id"]), authorName(d),
			newContent, "[]", d["timestamp"], editedTS, nowISO())
		return
	}
	if err != nil {
		return
	}
	if old.Valid && old.String != newContent {
		_, _ = s.db.Exec(
			"INSERT INTO edits(message_id, old_content, new_content, at) VALUES(?,?,?,?)",
			mid, old.String, newContent, nowISO())
		_, _ = s.db.Exec("UPDATE messages SET content=?, edited_timestamp=? WHERE id=?",
			newContent, editedTS, mid)
	}
}

func (s *Store) onMessageDelete(d map[string]any) {
	mid := asString(d["id"])
	if mid == "" {
		return
	}
	res, err := s.db.Exec("UPDATE messages SET deleted_at=? WHERE id=?", nowISO(), mid)
	if err != nil {
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		_, _ = s.db.Exec(
			"INSERT INTO messages(id, channel_id, guild_id, content, deleted_at, seen_at)"+
				" VALUES(?,?,?,?,?,?)",
			mid, d["channel_id"], d["guild_id"], "", nowISO(), nowISO())
	}
}

func (s *Store) onBulkDelete(d map[string]any) {
	ids, _ := d["ids"].([]any)
	ts := nowISO()
	for _, raw := range ids {
		mid := asString(raw)
		res, err := s.db.Exec("UPDATE messages SET deleted_at=? WHERE id=?", ts, mid)
		if err != nil {
			continue
		}
		if n, _ := res.RowsAffected(); n == 0 {
			_, _ = s.db.Exec(
				"INSERT INTO messages(id, channel_id, content, deleted_at, seen_at) VALUES(?,?,?,?,?)",
				mid, d["channel_id"], "", ts, ts)
		}
	}
}

func looksLikeMessage(n map[string]any) bool {
	if _, ok := n["id"].(string); !ok {
		return false
	}
	if _, ok := n["author"].(map[string]any); !ok {
		return false
	}
	if _, ok := n["timestamp"].(string); !ok {
		return false
	}
	_, ok := n["content"]
	return ok
}

func (s *Store) ingestMessageDict(d map[string]any, channelID string) {
	mid := asString(d["id"])
	if mid == "" {
		return
	}
	ch := asString(d["channel_id"])
	if ch == "" {
		ch = channelID
	}
	var old sql.NullString
	err := s.db.QueryRow("SELECT content FROM messages WHERE id=?", mid).Scan(&old)
	if err == sql.ErrNoRows {
		_, _ = s.db.Exec(
			"INSERT INTO messages(id, channel_id, guild_id, author_id, author_name, content,"+
				" attachments, timestamp, edited_timestamp, seen_at)"+
				" VALUES(?,?,?,?,?,?,?,?,?,?)",
			mid, ch, d["guild_id"], asString(asMap(d["author"])["id"]), authorName(d),
			asString(d["content"]), attachmentsJSON(d), d["timestamp"], d["edited_timestamp"], nowISO())
		return
	}
	if err == nil && (!old.Valid || old.String == "") && asString(d["content"]) != "" {
		_, _ = s.db.Exec(
			"UPDATE messages SET content=?, attachments=?, author_id=?, author_name=? WHERE id=?",
			asString(d["content"]), attachmentsJSON(d), asString(asMap(d["author"])["id"]),
			authorName(d), mid)
	}
}

func (s *Store) ingestRestJSON(payload any) {
	stack := []any{payload}
	seen := 0
	for len(stack) > 0 && seen < 8000 {
		node := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		seen++
		switch v := node.(type) {
		case []any:
			stack = append(stack, v...)
		case map[string]any:
			if looksLikeMessage(v) {
				s.ingestMessageDict(v, "")
				continue
			}
			gid, gidOK := v["id"].(string)
			name, nameOK := v["name"].(string)
			if gidOK && nameOK {
				_, hasType := v["type"]
				_, hasPosition := v["position"]
				_, hasParent := v["parent_id"]
				if hasType || hasPosition || hasParent {
					guild := asString(v["guild_id"])
					if guild == "" {
						guild = asString(v["parent_id"])
					}
					_, _ = s.db.Exec(
						"INSERT INTO channels(id, guild_id, name, type) VALUES(?,?,?,?) "+
							"ON CONFLICT(id) DO UPDATE SET name=excluded.name, "+
							"guild_id=COALESCE(excluded.guild_id, channels.guild_id)",
						gid, nullIfEmpty(guild), name, asInt(v["type"]))
				} else {
					_, hasIcon := v["icon"]
					_, hasOwner := v["owner_id"]
					_, hasRoles := v["roles"]
					if hasIcon || hasOwner || hasRoles {
						_, _ = s.db.Exec(
							"INSERT INTO guilds(id, name, icon) VALUES(?,?,?) "+
								"ON CONFLICT(id) DO UPDATE SET name=excluded.name, icon=excluded.icon",
							gid, name, v["icon"])
					}
				}
			}
			for _, child := range v {
				stack = append(stack, child)
			}
		}
	}
}

func nullIfEmpty(v string) any {
	if v == "" {
		return nil
	}
	return v
}

func (s *Store) bulkUpsertNames(guilds, channels [][4]any) {
	tx, err := s.db.Begin()
	if err != nil {
		return
	}
	if len(guilds) > 0 {
		stmt, err := tx.Prepare(
			"INSERT INTO guilds(id, name, icon) VALUES(?,?,?) " +
				"ON CONFLICT(id) DO UPDATE SET name=excluded.name, icon=excluded.icon")
		if err == nil {
			for _, row := range guilds {
				_, _ = stmt.Exec(row[0], row[1], row[2])
			}
			stmt.Close()
		}
	}
	if len(channels) > 0 {
		stmt, err := tx.Prepare(
			"INSERT INTO channels(id, guild_id, name, type) VALUES(?,?,?,?) " +
				"ON CONFLICT(id) DO UPDATE SET name=excluded.name, " +
				"guild_id=COALESCE(excluded.guild_id, channels.guild_id)")
		if err == nil {
			for _, row := range channels {
				_, _ = stmt.Exec(row[0], row[1], row[2], row[3])
			}
			stmt.Close()
		}
	}
	_ = tx.Commit()
}

func (s *Store) bulkUpsertMessages(rows [][10]any) {
	if len(rows) == 0 {
		return
	}
	tx, err := s.db.Begin()
	if err != nil {
		return
	}
	stmt, err := tx.Prepare(
		"INSERT INTO messages(id, channel_id, guild_id, author_id, author_name, content," +
			" attachments, timestamp, edited_timestamp, seen_at)" +
			" VALUES(?,?,?,?,?,?,?,?,?,?)" +
			" ON CONFLICT(id) DO UPDATE SET" +
			" content=CASE WHEN messages.content IS NULL OR messages.content=''" +
			"              THEN excluded.content ELSE messages.content END," +
			" attachments=CASE WHEN messages.attachments IN (NULL,'','[]')" +
			"              THEN excluded.attachments ELSE messages.attachments END," +
			" author_name=COALESCE(NULLIF(messages.author_name,''), excluded.author_name)")
	if err != nil {
		_ = tx.Rollback()
		return
	}
	for _, row := range rows {
		_, _ = stmt.Exec(row[0], row[1], row[2], row[3], row[4], row[5], row[6], row[7], row[8], row[9])
	}
	stmt.Close()
	_ = tx.Commit()
}

func searchTerms(q string) []string {
	fields := strings.Fields(q)
	if len(fields) > 8 {
		fields = fields[:8]
	}
	return fields
}

func dateBound(value string, end bool) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	var t time.Time
	var err error
	if len(value) == 10 {
		t, err = time.ParseInLocation("2006-01-02", value, time.Local)
		if err == nil && end {
			t = time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 59, 0, time.Local)
		}
	} else {
		for _, layout := range []string{"2006-01-02T15:04", "2006-01-02T15:04:05", time.RFC3339} {
			t, err = time.ParseInLocation(layout, value, time.Local)
			if err == nil {
				break
			}
		}
	}
	if err != nil {
		return ""
	}
	return t.UTC().Format("2006-01-02T15:04:05+00:00")
}

func (s *Store) queryComments(kind, q string, limit int, author, guild, channel, from, to string) []map[string]any {
	var where []string
	var args []any
	switch kind {
	case "deleted":
		where = append(where, "m.deleted_at IS NOT NULL")
	case "edited":
		where = append(where, "m.edited_timestamp IS NOT NULL")
	}
	for _, term := range searchTerms(q) {
		where = append(where, "(m.content LIKE ? OR m.author_name LIKE ? OR c.name LIKE ? OR g.name LIKE ?)")
		like := "%" + term + "%"
		args = append(args, like, like, like, like)
	}
	if author != "" {
		where = append(where, "m.author_name LIKE ?")
		args = append(args, "%"+author+"%")
	}
	if guild != "" {
		where = append(where, "g.name LIKE ?")
		args = append(args, "%"+guild+"%")
	}
	if channel != "" {
		where = append(where, "c.name LIKE ?")
		args = append(args, "%"+channel+"%")
	}
	if since := dateBound(from, false); since != "" {
		where = append(where, "COALESCE(m.deleted_at, m.edited_timestamp, m.timestamp) >= ?")
		args = append(args, since)
	}
	if until := dateBound(to, true); until != "" {
		where = append(where, "COALESCE(m.deleted_at, m.edited_timestamp, m.timestamp) <= ?")
		args = append(args, until)
	}
	sqlText := "SELECT m.*, c.name AS channel_name, c.guild_id AS channel_guild_id," +
		" g.name AS guild_name" +
		" FROM messages m LEFT JOIN channels c ON c.id = m.channel_id" +
		" LEFT JOIN guilds g ON g.id = COALESCE(m.guild_id, c.guild_id)"
	if len(where) > 0 {
		sqlText += " WHERE " + strings.Join(where, " AND ")
	}
	sqlText += " ORDER BY COALESCE(m.deleted_at, m.edited_timestamp, m.seen_at) DESC LIMIT ?"
	args = append(args, limit)
	return s.rowsToMaps(sqlText, args, true)
}

func (s *Store) queryEdits(q string, limit int, author, guild, channel, from, to string) []map[string]any {
	sqlText := "SELECT e.*, m.author_name, m.channel_id, c.name AS channel_name," +
		" g.name AS guild_name" +
		" FROM edits e" +
		" LEFT JOIN messages m ON m.id = e.message_id" +
		" LEFT JOIN channels c ON c.id = m.channel_id" +
		" LEFT JOIN guilds g ON g.id = COALESCE(m.guild_id, c.guild_id)"
	var where []string
	var args []any
	terms := searchTerms(q)
	if len(terms) > 0 {
		parts := make([]string, 0, len(terms))
		for _, term := range terms {
			parts = append(parts, "(e.old_content LIKE ? OR e.new_content LIKE ? OR m.author_name LIKE ?"+
				" OR c.name LIKE ? OR g.name LIKE ?)")
			like := "%" + term + "%"
			args = append(args, like, like, like, like, like)
		}
		where = append(where, "("+strings.Join(parts, " AND ")+")")
	}
	if author != "" {
		where = append(where, "m.author_name LIKE ?")
		args = append(args, "%"+author+"%")
	}
	if guild != "" {
		where = append(where, "g.name LIKE ?")
		args = append(args, "%"+guild+"%")
	}
	if channel != "" {
		where = append(where, "c.name LIKE ?")
		args = append(args, "%"+channel+"%")
	}
	if since := dateBound(from, false); since != "" {
		where = append(where, "e.at >= ?")
		args = append(args, since)
	}
	if until := dateBound(to, true); until != "" {
		where = append(where, "e.at <= ?")
		args = append(args, until)
	}
	if len(where) > 0 {
		sqlText += " WHERE " + strings.Join(where, " AND ")
	}
	sqlText += " ORDER BY e.id DESC LIMIT ?"
	args = append(args, limit)
	return s.rowsToMaps(sqlText, args, false)
}

func (s *Store) rowsToMaps(query string, args []any, parseAttachments bool) []map[string]any {
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return []map[string]any{}
	}
	defer rows.Close()
	cols, _ := rows.Columns()
	out := []map[string]any{}
	for rows.Next() {
		values := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range values {
			ptrs[i] = &values[i]
		}
		if rows.Scan(ptrs...) != nil {
			continue
		}
		row := make(map[string]any, len(cols))
		for i, col := range cols {
			switch v := values[i].(type) {
			case []byte:
				row[col] = string(v)
			default:
				row[col] = v
			}
		}
		if parseAttachments {
			text, _ := row["attachments"].(string)
			var list any = []any{}
			if text != "" {
				_ = json.Unmarshal([]byte(text), &list)
			}
			row["attachments"] = list
		}
		out = append(out, row)
	}
	return out
}

func (s *Store) stats() map[string]int {
	out := map[string]int{"messages": 0, "deleted": 0, "edited": 0, "channels": 0, "guilds": 0, "since": 0}
	queries := map[string]string{
		"messages": "SELECT COUNT(*) FROM messages",
		"deleted":  "SELECT COUNT(*) FROM messages WHERE deleted_at IS NOT NULL",
		"edited":   "SELECT COUNT(DISTINCT message_id) FROM edits",
		"channels": "SELECT COUNT(*) FROM channels",
		"guilds":   "SELECT COUNT(*) FROM guilds",
	}
	for key, q := range queries {
		var n int
		if err := s.db.QueryRow(q).Scan(&n); err == nil {
			out[key] = n
		}
	}
	return out
}
