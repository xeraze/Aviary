// Aviary - network plugin platform for the Phoenix Discord client.
// Copyright (C) 2026 xeraze
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	reChannelMessages = regexp.MustCompile(`^/api/v\d+/channels/\d+/messages$`)
	reTyping          = regexp.MustCompile(`^/api/v\d+/channels/\d+/typing$`)
	reUpload          = regexp.MustCompile(`^/api/v\d+/channels/\d+/(messages|attachments)$`)
	reTrack           = regexp.MustCompile(`^/api/v9/(science|track|metrics)`)
	reChannelList     = regexp.MustCompile(`/channels/(\d+)/(?:messages|pins)`)
	reMessagePayload  = regexp.MustCompile(`/(messages|pins|search)(\?|$)`)
	reFilename        = regexp.MustCompile(`filename="([^"]{1,200})"`)
	reVersion         = regexp.MustCompile(`\d+`)
)

func isMitmHost(host string) bool {
	for _, h := range mitmHosts {
		if host == h || strings.HasSuffix(host, "."+h) {
			return true
		}
	}
	return false
}

func (a *Agent) startProxy(addr string) (net.Listener, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go a.handleConn(conn)
		}
	}()
	return ln, nil
}

func (a *Agent) handleConn(conn net.Conn) {
	br := bufio.NewReader(conn)
	req, err := http.ReadRequest(br)
	if err != nil {
		_ = conn.Close()
		return
	}
	if req.Method != http.MethodConnect {
		_, _ = io.WriteString(conn, "HTTP/1.1 400 Bad Request\r\nContent-Length: 0\r\n\r\n")
		_ = conn.Close()
		return
	}
	host := req.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if !isMitmHost(host) {
		a.tunnel(conn, host)
		return
	}

	cert, err := a.ca.leaf(host)
	if err != nil {
		_ = conn.Close()
		return
	}
	_, _ = io.WriteString(conn, "HTTP/1.1 200 Connection Established\r\n\r\n")
	tlsConn := tls.Server(conn, &tls.Config{
		Certificates: []tls.Certificate{cert},
		NextProtos:   []string{"http/1.1"},
		MinVersion:   tls.VersionTLS12,
	})
	_ = tlsConn.SetDeadline(time.Now().Add(30 * time.Second))
	if err := tlsConn.Handshake(); err != nil {
		_ = conn.Close()
		return
	}
	_ = tlsConn.SetDeadline(time.Time{})
	a.serveTLS(tlsConn, host)
}

func (a *Agent) tunnel(conn net.Conn, host string) {
	if _, _, err := net.SplitHostPort(host); err != nil {
		host = net.JoinHostPort(host, "443")
	}
	target, err := net.DialTimeout("tcp", host, 15*time.Second)
	if err != nil {
		_ = conn.Close()
		return
	}
	_, _ = io.WriteString(conn, "HTTP/1.1 200 Connection Established\r\n\r\n")
	go func() {
		_, _ = io.Copy(target, conn)
		_ = target.Close()
	}()
	_, _ = io.Copy(conn, target)
	_ = conn.Close()
	_ = target.Close()
}

type upstream struct {
	conn *tls.Conn
	br   *bufio.Reader
}

func (u *upstream) close() {
	if u != nil && u.conn != nil {
		_ = u.conn.Close()
	}
}

func dialUpstream(host string) (*upstream, error) {
	addr := host
	if _, _, err := net.SplitHostPort(addr); err != nil {
		addr = net.JoinHostPort(host, "443")
	}
	raw, err := net.DialTimeout("tcp", addr, 15*time.Second)
	if err != nil {
		return nil, err
	}
	tlsConn := tls.Client(raw, &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12})
	_ = tlsConn.SetDeadline(time.Now().Add(15 * time.Second))
	if err := tlsConn.Handshake(); err != nil {
		_ = raw.Close()
		return nil, err
	}
	_ = tlsConn.SetDeadline(time.Time{})
	return &upstream{conn: tlsConn, br: bufio.NewReader(tlsConn)}, nil
}

func (a *Agent) serveTLS(client net.Conn, host string) {
	defer client.Close()
	br := bufio.NewReader(client)
	var up *upstream
	defer func() { up.close() }()

	for {
		req, err := http.ReadRequest(br)
		if err != nil {
			return
		}
		req.RequestURI = ""

		if isWebSocket(req) {
			up.close()
			up = nil
			a.handleWebSocket(client, br, host, req)
			return
		}

		if strings.Contains(strings.ToLower(req.Header.Get("Expect")), "100-continue") {
			_, _ = io.WriteString(client, "HTTP/1.1 100 Continue\r\n\r\n")
			req.Header.Del("Expect")
		}

		hasBody := req.ContentLength != 0 || len(req.TransferEncoding) > 0
		var body []byte
		streamBody := false
		if hasBody {
			if req.ContentLength > 16<<20 && !a.needsFullBody(req) {
				streamBody = true
			} else {
				body, err = io.ReadAll(io.LimitReader(req.Body, 512<<20))
				_ = req.Body.Close()
				if err != nil {
					return
				}
			}
		}

		if synthetic, newBody := a.processRequest(req, body); synthetic != nil {
			synthetic.Status = fmt.Sprintf("%d %s", synthetic.StatusCode, http.StatusText(synthetic.StatusCode))
			synthetic.Proto = "HTTP/1.1"
			synthetic.ProtoMajor, synthetic.ProtoMinor = 1, 1
			_ = synthetic.Write(client)
			_ = req.Body.Close()
			continue
		} else if newBody != nil {
			body = newBody
		}

		if up == nil {
			up, err = dialUpstream(host)
			if err != nil {
				writeBadGateway(client)
				return
			}
		}

		req.URL.Scheme = "https"
		req.URL.Host = host
		req.Header.Del("Proxy-Connection")
		req.Header.Del("Accept-Encoding")
		req.Header.Del("TE")
		req.Header.Del("Proxy-Authorization")
		if streamBody {
			if req.ContentLength >= 0 {
				req.Header.Set("Content-Length", strconv.FormatInt(req.ContentLength, 10))
			}
		} else {
			if body == nil {
				body = []byte{}
			}
			req.ContentLength = int64(len(body))
			req.TransferEncoding = nil
			req.Header.Set("Content-Length", strconv.Itoa(len(body)))
		}

		resp, err := a.exchange(&up, host, req, body, streamBody)
		if err != nil {
			writeBadGateway(client)
			return
		}

		contentType := strings.ToLower(resp.Header.Get("Content-Type"))
		isJSON := strings.Contains(contentType, "json") && resp.StatusCode == 200
		if isJSON {
			raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 128<<20))
			_ = resp.Body.Close()
			if readErr != nil {
				writeBadGateway(client)
				return
			}
			raw = decodeBody(resp, raw)
			raw = a.processResponse(req, resp, raw)
			resp.Body = io.NopCloser(bytes.NewReader(raw))
			resp.ContentLength = int64(len(raw))
			resp.TransferEncoding = nil
			resp.Header.Del("Transfer-Encoding")
			resp.Header.Set("Content-Length", strconv.Itoa(len(raw)))
			resp.Header.Del("Content-Encoding")
			_ = resp.Write(client)
			_ = resp.Body.Close()
		} else {
			_ = resp.Write(client)
			_ = resp.Body.Close()
		}
		if resp.Close || up == nil {
			up.close()
			up = nil
		}
	}
}

func (a *Agent) exchange(up **upstream, host string, req *http.Request, body []byte, streamBody bool) (*http.Response, error) {
	attempts := 1
	if req.Method == http.MethodGet || req.Method == http.MethodHead {
		attempts = 2
	}
	var lastErr error
	for i := 0; i < attempts; i++ {
		if *up == nil {
			dialed, err := dialUpstream(host)
			if err != nil {
				lastErr = err
				continue
			}
			*up = dialed
		}
		if streamBody {
			req.Body = io.NopCloser(req.Body)
		} else {
			req.Body = io.NopCloser(bytes.NewReader(body))
			req.ContentLength = int64(len(body))
		}
		if err := req.Write((*up).conn); err != nil {
			lastErr = err
			(*up).close()
			*up = nil
			continue
		}
		resp, err := http.ReadResponse((*up).br, req)
		if err != nil {
			lastErr = err
			(*up).close()
			*up = nil
			continue
		}
		return resp, nil
	}
	return nil, lastErr
}

func writeBadGateway(client net.Conn) {
	_, _ = io.WriteString(client, "HTTP/1.1 502 Bad Gateway\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
}

func decodeBody(resp *http.Response, raw []byte) []byte {
	switch strings.ToLower(strings.TrimSpace(resp.Header.Get("Content-Encoding"))) {
	case "gzip":
		zr, err := gzip.NewReader(bytes.NewReader(raw))
		if err == nil {
			if out, err := io.ReadAll(zr); err == nil {
				_ = zr.Close()
				return out
			}
			_ = zr.Close()
		}
	}
	return raw
}

func isWebSocket(req *http.Request) bool {
	return strings.EqualFold(req.Header.Get("Upgrade"), "websocket") &&
		strings.Contains(strings.ToLower(req.Header.Get("Connection")), "upgrade")
}

func (a *Agent) needsFullBody(req *http.Request) bool {
	ct := strings.ToLower(req.Header.Get("Content-Type"))
	if strings.Contains(ct, "multipart/form-data") {
		return boolCfg(a.cfg.Plugin("anonymiseFiles")["enabled"])
	}
	return true
}

func boolCfg(v any) bool {
	b, _ := v.(bool)
	return b
}

func (a *Agent) processRequest(req *http.Request, body []byte) (*http.Response, []byte) {
	host := req.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	path := req.URL.Path

	body = a.external.RunRequest(req, body)

	if host == "discord.com" && boolCfg(a.cfg.Plugin("noTrack")["enabled"]) && reTrack.MatchString(path) {
		a.hit("noTrack")
		return noContent(), nil
	}
	if req.Method == http.MethodPost && boolCfg(a.cfg.Plugin("silentTyping")["enabled"]) && reTyping.MatchString(path) {
		a.hit("silentTyping")
		return noContent(), nil
	}
	if boolCfg(a.cfg.Plugin("noReferrer")["enabled"]) && req.Header.Get("Referer") != "" {
		req.Header.Del("Referer")
		a.hit("noReferrer")
	}

	if req.Method == http.MethodPost && boolCfg(a.cfg.Plugin("anonymiseFiles")["enabled"]) && reUpload.MatchString(path) {
		ct := strings.ToLower(req.Header.Get("Content-Type"))
		if strings.Contains(ct, "multipart/form-data") {
			renamed := reFilename.ReplaceAllFunc(body, anonymiseFilename)
			if !bytes.Equal(renamed, body) {
				a.hit("anonymiseFiles")
				body = renamed
			}
		}
	}

	if req.Method == http.MethodPost && boolCfg(a.cfg.Plugin("suppressEmbeds")["enabled"]) && reChannelMessages.MatchString(path) {
		if obj, ok := decodeJSONObject(body); ok {
			flags := 0
			if n, ok := obj["flags"].(float64); ok {
				flags = int(n)
			}
			obj["flags"] = flags | 4
			body = encodeJSON(obj)
			a.hit("suppressEmbeds")
		}
	}

	if boolCfg(a.cfg.Plugin("fixImages")["enabled"]) && (host == "media.discordapp.net" || strings.HasSuffix(host, ".discordapp.net")) {
		if stripResize(req.URL) {
			a.hit("fixImages")
		}
	}

	if req.Method == http.MethodPost && boolCfg(a.cfg.Plugin("noReplyMention")["enabled"]) && reChannelMessages.MatchString(path) {
		if obj, ok := decodeJSONObject(body); ok {
			if _, has := obj["message_reference"]; has {
				mentions, _ := obj["allowed_mentions"].(map[string]any)
				if mentions == nil {
					mentions = map[string]any{}
				}
				mentions["replied_user"] = false
				obj["allowed_mentions"] = mentions
				body = encodeJSON(obj)
				a.hit("noReplyMention")
			}
		}
	}
	return nil, body
}

func noContent() *http.Response {
	return &http.Response{
		StatusCode:    204,
		Status:        "204 No Content",
		Proto:         "HTTP/1.1",
		ProtoMajor:    1,
		ProtoMinor:    1,
		Header:        http.Header{},
		Body:          http.NoBody,
		ContentLength: 0,
		Close:         false,
	}
}

func decodeJSONObject(body []byte) (map[string]any, bool) {
	var obj map[string]any
	if len(body) == 0 || json.Unmarshal(body, &obj) != nil || obj == nil {
		return nil, false
	}
	return obj, true
}

func encodeJSON(obj any) []byte {
	blob, err := json.Marshal(obj)
	if err != nil {
		return nil
	}
	return blob
}

func anonymiseFilename(match []byte) []byte {
	sub := reFilename.FindSubmatch(match)
	name := ""
	if len(sub) > 1 {
		name = string(sub[1])
	}
	ext := ""
	for i := len(name) - 1; i >= 0; i-- {
		if name[i] == '.' {
			candidate := strings.ToLower(name[i:])
			if len(candidate) <= 8 && len(candidate) > 1 && isAlnum(candidate[1:]) {
				ext = candidate
			}
			break
		}
		if name[i] == '/' || name[i] == '\\' {
			break
		}
	}
	const alphabet = "abcdefghijklmnopqrstuvwxyz0123456789"
	var suffix strings.Builder
	for i := 0; i < 10; i++ {
		suffix.WriteByte(alphabet[rand.Intn(len(alphabet))])
	}
	return []byte(`filename="` + suffix.String() + ext + `"`)
}

func isAlnum(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'a' && c <= 'z') && !(c >= 'A' && c <= 'Z') && !(c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}

func stripResize(u *url.URL) bool {
	values, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return false
	}
	changed := false
	for _, key := range []string{"width", "height", "size"} {
		if _, ok := values[key]; ok {
			values.Del(key)
			changed = true
		}
	}
	if changed {
		u.RawQuery = values.Encode()
	}
	return changed
}

func (a *Agent) processResponse(req *http.Request, resp *http.Response, body []byte) []byte {
	var data any
	if err := json.Unmarshal(body, &data); err != nil {
		return body
	}

	if match := reChannelList.FindStringSubmatch(req.URL.Path); match != nil && req.URL.Path != "" {
		if list, ok := data.([]any); ok {
			for _, item := range list {
				if obj, ok := item.(map[string]any); ok {
					if _, has := obj["channel_id"]; !has {
						obj["channel_id"] = match[1]
					}
				}
			}
		}
	}

	changed := false
	if boolCfg(a.cfg.Plugin("disableImageProxy")["enabled"]) {
		if rewriteMedia(data) {
			changed = true
			a.hit("disableImageProxy")
		}
	}

	messagePayload := reMessagePayload.MatchString(req.URL.Path + "?" + req.URL.RawQuery)
	if messagePayload && boolCfg(a.cfg.Plugin("noEmbeds")["enabled"]) {
		if stripEmbeds(data) {
			changed = true
			a.hit("noEmbeds")
		}
	}
	if messagePayload && boolCfg(a.cfg.Plugin("fixYoutubeEmbeds")["enabled"]) {
		if fixYoutube(data) {
			changed = true
			a.hit("fixYoutubeEmbeds")
		}
	}

	a.external.RunResponse(req, resp, data)

	if changed {
		if blob := encodeJSON(data); blob != nil {
			body = blob
		}
	}
	if resp.StatusCode == 200 {
		func() {
			defer func() { _ = recover() }()
			a.store.ingestRestJSON(data)
		}()
	}
	return body
}

func directMedia(value string) string {
	if !strings.HasPrefix(value, "https://media.discordapp.net/") {
		return value
	}
	u, err := url.Parse(value)
	if err != nil {
		return value
	}
	values, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return value
	}
	for _, key := range []string{"width", "height", "size"} {
		values.Del(key)
	}
	u.Host = "cdn.discordapp.com"
	u.RawQuery = values.Encode()
	return u.String()
}

func rewriteMedia(node any) bool {
	changed := false
	switch v := node.(type) {
	case map[string]any:
		for key, value := range v {
			if s, ok := value.(string); ok {
				fixed := directMedia(s)
				if fixed != s {
					v[key] = fixed
					changed = true
				}
			} else if rewriteMedia(value) {
				changed = true
			}
		}
	case []any:
		for i, value := range v {
			if s, ok := value.(string); ok {
				fixed := directMedia(s)
				if fixed != s {
					v[i] = fixed
					changed = true
				}
			} else if rewriteMedia(value) {
				changed = true
			}
		}
	}
	return changed
}

func stripEmbeds(node any) bool {
	changed := false
	switch v := node.(type) {
	case map[string]any:
		if list, ok := v["embeds"].([]any); ok && len(list) > 0 {
			v["embeds"] = []any{}
			changed = true
		}
		for _, value := range v {
			if stripEmbeds(value) {
				changed = true
			}
		}
	case []any:
		for _, value := range v {
			if stripEmbeds(value) {
				changed = true
			}
		}
	}
	return changed
}

func fixYoutube(node any) bool {
	changed := false
	switch v := node.(type) {
	case map[string]any:
		for key, value := range v {
			if s, ok := value.(string); ok {
				if strings.Contains(s, "youtube-nocookie.com/") {
					v[key] = strings.ReplaceAll(s, "youtube-nocookie.com/", "youtube.com/")
					changed = true
				}
			} else if fixYoutube(value) {
				changed = true
			}
		}
	case []any:
		for i, value := range v {
			if s, ok := value.(string); ok {
				if strings.Contains(s, "youtube-nocookie.com/") {
					v[i] = strings.ReplaceAll(s, "youtube-nocookie.com/", "youtube.com/")
					changed = true
				}
			} else if fixYoutube(value) {
				changed = true
			}
		}
	}
	return changed
}

func (a *Agent) handleWebSocket(client net.Conn, clientBr *bufio.Reader, host string, req *http.Request) {
	query := req.URL.Query()
	if query.Get("encoding") != "" {
		query.Set("encoding", "json")
		req.URL.RawQuery = query.Encode()
	}
	req.Header.Del("Sec-WebSocket-Extensions")
	req.Header.Del("Proxy-Connection")

	up, err := dialUpstream(host)
	if err != nil {
		writeBadGateway(client)
		return
	}
	defer up.close()

	req.URL.Scheme = "https"
	req.URL.Host = host
	req.RequestURI = ""
	req.Host = host
	if err := req.Write(up.conn); err != nil {
		writeBadGateway(client)
		return
	}
	resp, err := http.ReadResponse(up.br, req)
	if err != nil {
		writeBadGateway(client)
		return
	}
	_, _ = fmt.Fprintf(client, "HTTP/1.1 %d %s\r\n", resp.StatusCode, http.StatusText(resp.StatusCode))
	_ = resp.Header.Write(client)
	_, _ = io.WriteString(client, "\r\n")
	if resp.StatusCode != 101 {
		_, _ = io.Copy(client, resp.Body)
		_ = resp.Body.Close()
		return
	}

	var z *zstdStream
	done := make(chan struct{}, 2)

	go func() {
		_, _ = io.Copy(up.conn, clientBr)
		done <- struct{}{}
	}()
	go func() {
		defer func() { done <- struct{}{} }()
		for {
			opcode, payload, raw, err := readFrame(up.br)
			if err != nil {
				return
			}
			if _, err := client.Write(raw); err != nil {
				return
			}
			switch opcode {
			case 0x1:
				var obj map[string]any
				if json.Unmarshal(payload, &obj) == nil && obj != nil {
					a.handleGateway(obj)
				}
			case 0x2:
				if z == nil {
					z = newZstdStream(a.handleGateway)
				}
				z.feed(payload)
			case 0x8:
				return
			}
		}
	}()

	<-done
	_ = up.conn.Close()
	_ = client.Close()
	z.Close()
}

func (a *Agent) handleGateway(payload map[string]any) {
	if op, _ := payload["op"].(float64); op != 0 {
		return
	}
	event, _ := payload["t"].(string)
	d, _ := payload["d"].(map[string]any)
	if d == nil {
		return
	}

	a.external.RunGateway(payload)

	if event == "READY" {
		if user := asMap(d["user"]); user != nil {
			a.voiceMu.Lock()
			a.selfID = asString(user["id"])
			a.voiceMu.Unlock()
		}
	}
	if event == "VOICE_STATE_UPDATE" {
		a.voiceMu.Lock()
		if a.selfID != "" && asString(d["user_id"]) == a.selfID {
			a.inVoice = asString(d["channel_id"]) != ""
		}
		a.voiceMu.Unlock()
	}

	switch event {
	case "RELATIONSHIP_ADD", "RELATIONSHIP_REMOVE", "RELATIONSHIP_UPDATE":
		if boolCfg(a.cfg.Plugin("relationshipNotifier")["enabled"]) {
			a.relationshipNotice(event, d)
			a.hit("relationshipNotifier")
		}
		return
	case "READY":
		a.store.ingestReady(d)
	case "GUILD_CREATE":
		a.store.ingestGuildCreate(d)
		a.trackVoiceStates(d)
	case "CHANNEL_CREATE":
		a.store.ingestChannel(d)
	case "MESSAGE_CREATE", "MESSAGE_UPDATE", "MESSAGE_DELETE", "MESSAGE_DELETE_BULK":
		logger := a.cfg.Plugin("messageLogger")
		if !boolCfg(logger["enabled"]) {
			return
		}
		switch event {
		case "MESSAGE_CREATE":
			a.store.onMessageCreate(d)
		case "MESSAGE_UPDATE":
			if boolCfg(logger["logEdits"]) {
				a.store.onMessageUpdate(d)
				a.hit("messageLogger")
			}
		case "MESSAGE_DELETE":
			if boolCfg(logger["logDeletes"]) {
				a.store.onMessageDelete(d)
				a.hit("messageLogger")
			}
		case "MESSAGE_DELETE_BULK":
			if boolCfg(logger["logDeletes"]) {
				a.store.onBulkDelete(d)
				a.hit("messageLogger")
			}
		}
	}
}

func (a *Agent) trackVoiceStates(guild map[string]any) {
	a.voiceMu.Lock()
	defer a.voiceMu.Unlock()
	if a.selfID == "" {
		return
	}
	states, _ := guild["voice_states"].([]any)
	for _, raw := range states {
		state := asMap(raw)
		if state == nil || asString(state["user_id"]) != a.selfID {
			continue
		}
		a.inVoice = asString(state["channel_id"]) != ""
		return
	}
}

func (a *Agent) relationshipNotice(event string, d map[string]any) {	user, _ := d["user"].(map[string]any)
	name := ""
	if user != nil {
		if v, _ := user["global_name"].(string); v != "" {
			name = v
		} else if v, _ := user["username"].(string); v != "" {
			name = v
		}
	}
	if name == "" {
		if id, ok := d["id"]; ok {
			name = fmt.Sprint(id)
		} else {
			name = a.settings.Text("someone", "кто-то")
		}
	}
	kind := 0
	if n, ok := d["type"].(float64); ok {
		kind = int(n)
	}
	switch event {
	case "RELATIONSHIP_ADD":
		switch kind {
		case 3:
			a.pushNotice(a.settings.Text("Friend request: "+name, "Заявка в друзья: "+name))
		case 1:
			a.pushNotice(a.settings.Text("Now friends: "+name, "Теперь в друзьях: "+name))
		case 2:
			a.pushNotice(a.settings.Text("Blocked: "+name, "Заблокирован(а): "+name))
		case 4:
			a.pushNotice(a.settings.Text("Friend request sent: "+name, "Заявка отправлена: "+name))
		}
	case "RELATIONSHIP_REMOVE":
		switch kind {
		case 1:
			a.pushNotice(a.settings.Text(name+" removed you from friends", name+" удалил(а) вас из друзей"))
		case 2:
			a.pushNotice(a.settings.Text("Unblocked: "+name, "Разблокирован(а): "+name))
		default:
			a.pushNotice(a.settings.Text("Relationship removed: "+name, "Связь удалена: "+name))
		}
	case "RELATIONSHIP_UPDATE":
		if kind == 1 {
			a.pushNotice(a.settings.Text("Friend nickname changed: "+name, "Ник в друзьях изменён: "+name))
		}
	}
}
