package main

import (
	"bytes"
	"encoding/binary"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	maxMetadata   = 32 << 20
	maxPicture    = 8 << 20
	maxLyrics     = 1 << 20
	maxLyricLines = 16384
	maxBlocks     = 4096
)

type trackMetadata struct {
	lines    []lyricLine
	cover    image.Image
	front    bool
	attempts int
}

func loadMetadata(path string) trackMetadata {
	var m trackMetadata
	if path == "" {
		return m
	}
	if f, err := os.Open(path); err == nil {
		if stat, err := f.Stat(); err == nil && stat.Mode().IsRegular() {
			m.scan(f, stat.Size())
		}
		f.Close()
	}
	if len(m.lines) == 0 {
		m.lines = loadLyrics(path)
	}
	if m.cover == nil {
		base := strings.TrimSuffix(path, filepath.Ext(path))
		for _, ext := range sidecarExts(".jpg", ".jpeg", ".png") {
			if m.cover = decodeCover(readSidecar(base+ext, maxPicture)); m.cover != nil {
				break
			}
		}
	}
	return m
}

// Enumerate only the short known extensions, never the directory contents.
func sidecarExts(names ...string) []string {
	var out []string
	for _, name := range names {
		variants := []string{"."}
		for _, c := range name[1:] {
			n := len(variants)
			for i := range n {
				variants = append(variants, variants[i]+strings.ToUpper(string(c)))
				variants[i] += string(c)
			}
		}
		out = append(out, variants...)
	}
	return out
}

func readSidecar(path string, limit int64) []byte {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil
	}
	return data
}

func decodeCover(data []byte) image.Image {
	if len(data) == 0 || len(data) > maxPicture {
		return nil
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png") || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 2048 || cfg.Height > 2048 {
		return nil
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	return img
}

func (m *trackMetadata) picture(kind uint32, data []byte) {
	// Bound repeated attempts to decompress malformed pictures.
	if m.front || m.cover != nil && kind != 3 || m.attempts >= 16 || len(data) > maxPicture {
		return
	}
	m.attempts++
	if img := decodeCover(data); img != nil {
		m.cover = img
		m.front = kind == 3
	}
}

// Read only chunk headers and relevant payloads. In particular a RIFF data
// chunk, even preceding the ID3 tag, costs one header read regardless of size.
func (m *trackMetadata) scan(r io.ReaderAt, size int64) {
	var h [12]byte
	if _, err := r.ReadAt(h[:], 0); err != nil {
		return
	}
	budget := int64(maxMetadata)
	if string(h[:3]) == "ID3" {
		m.id3(r, size)
		// A FLAC stream may follow a single ID3 prefix (including a v2.4 footer).
		n := syncSafe(h[6:10])
		if n < 0 {
			return
		}
		prefix := 10 + int64(n)
		if h[3] == 4 && h[5]&16 != 0 {
			prefix += 10
		}
		if prefix+12 > size {
			return
		}
		if n <= maxMetadata {
			budget -= int64(n)
		}
		size -= prefix
		r = io.NewSectionReader(r, prefix, size)
		if _, err := r.ReadAt(h[:], 0); err != nil || string(h[:4]) != "fLaC" {
			return
		}
	}
	wav := string(h[:4]) == "RIFF" && string(h[8:]) == "WAVE"
	off, header := int64(4), int64(4)
	if wav {
		off, header = 12, 8
		size = min(size, 8+int64(binary.LittleEndian.Uint32(h[4:8])))
	} else if string(h[:4]) != "fLaC" {
		return
	}
	for range maxBlocks {
		if off+header > size {
			return
		}
		if _, err := r.ReadAt(h[:header], off); err != nil {
			return
		}
		off += header
		n := int64(binary.BigEndian.Uint32(h[:4]) & 0xffffff)
		kind := h[0] & 127
		if wav {
			n = int64(binary.LittleEndian.Uint32(h[4:8]))
		}
		if n > size-off {
			return
		}
		if n <= budget {
			if wav && strings.EqualFold(string(h[:4]), "id3 ") {
				budget -= n
				m.id3(io.NewSectionReader(r, off, n), n)
			} else if !wav && (kind == 4 || kind == 6) {
				budget -= n
				data := make([]byte, n)
				if _, err := r.ReadAt(data, off); err != nil {
					return
				}
				if kind == 4 {
					m.comments(data)
				} else {
					m.flacPicture(data)
				}
			}
		}
		off += n
		if wav {
			off += n % 2
		} else if h[0]&128 != 0 {
			return
		}
	}
}

// Vorbis strings are little-endian; PICTURE fields are big-endian.
func sizedField(p []byte, order binary.ByteOrder) (field, rest []byte, ok bool) {
	if len(p) < 4 {
		return nil, nil, false
	}
	n := order.Uint32(p)
	p = p[4:]
	if uint64(n) > uint64(len(p)) {
		return nil, nil, false
	}
	return p[:n], p[n:], true
}

func (m *trackMetadata) flacPicture(p []byte) {
	if len(p) < 4 {
		return
	}
	kind := binary.BigEndian.Uint32(p)
	mime, p, ok := sizedField(p[4:], binary.BigEndian)
	if !ok || string(mime) == "-->" {
		return
	}
	_, p, ok = sizedField(p, binary.BigEndian)
	if !ok || len(p) < 16 {
		return
	}
	if data, _, ok := sizedField(p[16:], binary.BigEndian); ok {
		m.picture(kind, data)
	}
}

// Prefer timed embedded lyrics regardless of frame/comment order.
func (m *trackMetadata) hasTimedLyrics() bool { return len(m.lines) > 0 && !m.lines[0].plain }

func (m *trackMetadata) considerLyrics(lines []lyricLine) {
	if len(lines) > 0 && (len(m.lines) == 0 || !lines[0].plain && !m.hasTimedLyrics()) {
		m.lines = lines
	}
}

func (m *trackMetadata) comments(p []byte) {
	_, p, ok := sizedField(p, binary.LittleEndian)
	if !ok || len(p) < 4 {
		return
	}
	count := binary.LittleEndian.Uint32(p)
	p = p[4:]
	for range min(count, maxBlocks) {
		if m.hasTimedLyrics() {
			return
		}
		var field []byte
		field, p, ok = sizedField(p, binary.LittleEndian)
		if !ok {
			return
		}
		key, value, ok := bytes.Cut(field, []byte("="))
		if !ok || len(key) > 64 || len(value) > maxLyrics {
			continue
		}
		switch strings.ToUpper(string(key)) {
		case "LYRICS", "UNSYNCEDLYRICS", "UNSYNCED LYRICS", "UNSYNCED_LYRICS", "SYNCEDLYRICS", "SYNCHRONIZEDLYRICS":
			m.considerLyrics(parseLyrics(string(value)))
		}
	}
}
