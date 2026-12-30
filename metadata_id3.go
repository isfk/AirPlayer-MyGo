package main

import (
	"bytes"
	"encoding/binary"
	"io"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

func syncSafe(p []byte) int {
	n := 0
	for _, b := range p {
		if b >= 128 {
			return -1
		}
		n = n<<7 | int(b)
	}
	return n
}

// ID3v2.3 and v2.4. Unsupported frame transforms are skipped, not guessed.
func (m *trackMetadata) id3(r io.ReaderAt, size int64) {
	var h [10]byte
	if size < 10 {
		return
	}
	if _, err := r.ReadAt(h[:], 0); err != nil || string(h[:3]) != "ID3" || h[3] != 3 && h[3] != 4 {
		return
	}
	n := syncSafe(h[6:])
	if n <= 0 || n > maxMetadata || int64(n) > size-10 {
		return
	}
	p := make([]byte, n)
	if _, err := r.ReadAt(p, 10); err != nil {
		return
	}
	v4, unsync := h[3] == 4, h[5]&128 != 0
	if !v4 && unsync {
		p = undoUnsync(p)
	}
	if h[5]&64 != 0 {
		if len(p) < 4 {
			return
		}
		skip := int64(binary.BigEndian.Uint32(p)) + 4
		if v4 {
			skip = int64(syncSafe(p[:4]))
		}
		if skip < 6 || skip > int64(len(p)) {
			return
		}
		p = p[skip:]
	}
	for range maxBlocks {
		if len(p) < 10 || p[0] == 0 {
			return
		}
		name, flags := string(p[:4]), p[9]
		length := int64(binary.BigEndian.Uint32(p[4:8]))
		if v4 {
			length = int64(syncSafe(p[4:8]))
		}
		p = p[10:]
		if length < 0 || length > int64(len(p)) {
			return
		}
		frame := p[:length]
		p = p[length:]
		if v4 {
			if flags & ^byte(3) != 0 {
				continue
			}
			if unsync || flags&2 != 0 {
				frame = undoUnsync(frame)
			}
			if flags&1 != 0 {
				if len(frame) < 4 || syncSafe(frame[:4]) != len(frame)-4 {
					continue
				}
				frame = frame[4:]
			}
		} else if flags != 0 {
			continue
		}
		if len(frame) < 5 || frame[0] > 3 {
			continue
		}
		enc := frame[0]
		switch name {
		case "APIC":
			mime, rest, ok := bytes.Cut(frame[1:], []byte{0})
			if !ok || len(rest) < 2 || string(mime) == "-->" {
				continue
			}
			if _, img, ok := terminated(rest[1:], enc); ok {
				m.picture(uint32(rest[0]), img)
			}
		case "USLT", "SYLT":
			if m.hasTimedLyrics() || len(frame) > maxLyrics {
				continue
			}
			if name == "SYLT" {
				m.considerLyrics(sylt(frame))
				continue
			}
			if desc, text, ok := terminated(frame[4:], enc); ok {
				m.considerLyrics(parseLyrics(id3Text(text, enc, desc)))
			}
		}
	}
}

func undoUnsync(p []byte) []byte { return bytes.ReplaceAll(p, []byte{255, 0}, []byte{255}) }

func terminated(p []byte, enc byte) (text, rest []byte, ok bool) {
	if enc == 0 || enc == 3 {
		return bytes.Cut(p, []byte{0})
	}
	for i := 0; i+1 < len(p); i += 2 {
		if p[i] == 0 && p[i+1] == 0 {
			return p[:i], p[i+2:], true
		}
	}
	return nil, nil, false
}

func id3Text(p []byte, enc byte, desc []byte) string {
	switch enc {
	case 0:
		var s strings.Builder
		for _, b := range p {
			s.WriteRune(rune(b))
		}
		return s.String()
	case 3:
		if utf8.Valid(p) {
			return string(p)
		}
		return ""
	}
	if len(p)%2 != 0 {
		return ""
	}
	var order binary.ByteOrder = binary.BigEndian
	if enc == 1 {
		// A few writers only include a BOM on the descriptor.
		bom := desc
		if bytes.HasPrefix(p, []byte{255, 254}) || bytes.HasPrefix(p, []byte{254, 255}) {
			bom = p
			p = p[2:]
		}
		if bytes.HasPrefix(bom, []byte{255, 254}) {
			order = binary.LittleEndian
		} else if !bytes.HasPrefix(bom, []byte{254, 255}) {
			return ""
		}
	}
	u := make([]uint16, len(p)/2)
	for i := range u {
		u[i] = order.Uint16(p[i*2:])
	}
	return string(utf16.Decode(u))
}

// Only millisecond timestamps and unspecified/lyrics content. A cue can be
// a syllable rather than a whole line; do not invent missing timings.
func sylt(p []byte) []lyricLine {
	if len(p) < 7 || p[4] != 2 || p[5] > 1 {
		return nil
	}
	enc := p[0]
	desc, p, ok := terminated(p[6:], enc)
	if !ok {
		return nil
	}
	var lines []lyricLine
	nonempty := false
	for len(p) > 0 {
		text, rest, ok := terminated(p, enc)
		if !ok || len(rest) < 4 || len(lines) >= maxLyricLines {
			return nil
		}
		at := time.Duration(binary.BigEndian.Uint32(rest)) * time.Millisecond
		p = rest[4:]
		if len(lines) > 0 && at < lines[len(lines)-1].at {
			return nil
		}
		s := id3Text(text, enc, desc)
		if len(text) > 0 && s == "" || strings.ContainsRune(s, utf8.RuneError) {
			return nil
		}
		if strings.TrimSpace(s) != "" {
			nonempty = true
		}
		lines = append(lines, lyricLine{at: at, text: s})
	}
	if !nonempty {
		return nil
	}
	return lines
}
