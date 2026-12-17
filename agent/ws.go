// Aviary - network plugin platform for the Phoenix Discord client.
// Copyright (C) 2026 xeraze
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"

	"github.com/klauspost/compress/zstd"
)

var errFrameTooLarge = errors.New("websocket frame too large")

// readFrame reads one complete WebSocket frame and returns its opcode, payload
// and the exact bytes that were read (so they can be forwarded untouched).
func readFrame(br *bufio.Reader) (byte, []byte, []byte, error) {
	head := make([]byte, 2)
	if _, err := io.ReadFull(br, head); err != nil {
		return 0, nil, nil, err
	}
	opcode := head[0] & 0x0f
	masked := head[1]&0x80 != 0
	length := int64(head[1] & 0x7f)
	var ext []byte
	switch length {
	case 126:
		ext = make([]byte, 2)
		if _, err := io.ReadFull(br, ext); err != nil {
			return 0, nil, nil, err
		}
		length = int64(binary.BigEndian.Uint16(ext))
	case 127:
		ext = make([]byte, 8)
		if _, err := io.ReadFull(br, ext); err != nil {
			return 0, nil, nil, err
		}
		length = int64(binary.BigEndian.Uint64(ext))
	}
	if length < 0 || length > 64<<20 {
		return 0, nil, nil, errFrameTooLarge
	}
	var maskKey [4]byte
	if masked {
		if _, err := io.ReadFull(br, maskKey[:]); err != nil {
			return 0, nil, nil, err
		}
	}
	payload := make([]byte, length)
	if _, err := io.ReadFull(br, payload); err != nil {
		return 0, nil, nil, err
	}
	if masked {
		for i := range payload {
			payload[i] ^= maskKey[i%4]
		}
	}
	raw := make([]byte, 0, 2+len(ext)+4+len(payload))
	raw = append(raw, head...)
	raw = append(raw, ext...)
	if masked {
		raw = append(raw, maskKey[:]...)
	}
	raw = append(raw, payload...)
	return opcode, payload, raw, nil
}

type zstdStream struct {
	pw  *io.PipeWriter
	dec *zstd.Decoder
}

func newZstdStream(handler func(map[string]any)) *zstdStream {
	pr, pw := io.Pipe()
	dec, err := zstd.NewReader(pr)
	if err != nil {
		return nil
	}
	z := &zstdStream{pw: pw, dec: dec}
	go func() {
		defer dec.Close()
		jd := json.NewDecoder(dec)
		for {
			var payload map[string]any
			if err := jd.Decode(&payload); err != nil {
				return
			}
			if payload != nil {
				handler(payload)
			}
		}
	}()
	return z
}

func (z *zstdStream) feed(data []byte) {
	if z == nil {
		return
	}
	_, _ = z.pw.Write(data)
}

func (z *zstdStream) Close() {
	if z == nil {
		return
	}
	_ = z.pw.Close()
}
