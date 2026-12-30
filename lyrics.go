package main

import (
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

type lyricLine struct {
	at    time.Duration
	text  string
	plain bool
}

var (
	lrcTime   = regexp.MustCompile(`^\[([0-9]{1,6}):([0-5]?[0-9])(?:[.:]([0-9]{1,3}))?\]`)
	lrcOffset = regexp.MustCompile(`(?i)^\[offset:\s*([+-]?[0-9]{1,9})\]$`)
)

func loadLyrics(audioPath string) []lyricLine {
	if audioPath == "" {
		return nil
	}
	base := strings.TrimSuffix(audioPath, filepath.Ext(audioPath))
	for _, ext := range sidecarExts(".lrc") {
		if lines := parseLyrics(string(readSidecar(base+ext, maxLyrics))); len(lines) > 0 {
			return lines
		}
	}
	// Swift also reads plain .txt sidecars, UTF-8 or UTF-16 with a BOM.
	for _, ext := range sidecarExts(".txt") {
		raw := readSidecar(base+ext, maxLyrics)
		if len(raw) == 0 {
			continue
		}
		text := ""
		if len(raw) >= 2 && (raw[0] == 0xff && raw[1] == 0xfe || raw[0] == 0xfe && raw[1] == 0xff) {
			if decoded, ok := decodeUTF16(raw); ok {
				text = decoded
			}
		} else if utf8.Valid(raw) {
			text = string(raw)
		}
		if text != "" {
			if lines := parseLyrics(text); len(lines) > 0 {
				return lines
			}
		}
	}
	return nil
}

func decodeUTF16(raw []byte) (string, bool) {
	big := raw[0] == 0xfe
	if len(raw)%2 != 0 {
		return "", false
	}
	units := make([]uint16, 0, (len(raw)-2)/2)
	for i := 2; i+1 < len(raw); i += 2 {
		if big {
			units = append(units, uint16(raw[i])<<8|uint16(raw[i+1]))
		} else {
			units = append(units, uint16(raw[i+1])<<8|uint16(raw[i]))
		}
	}
	return string(utf16.Decode(units)), true
}

var lrcLike = regexp.MustCompile(`^\[(?:[0-9]+:|[a-zA-Z]+:)`)

func parseLyrics(data string) []lyricLine {
	data = strings.TrimSpace(strings.TrimPrefix(strings.TrimRight(data, "\x00"), "\ufeff"))
	if data == "" || !utf8.ValidString(data) || strings.ContainsAny(data, "\x00\ufffd") {
		return nil
	}
	data = strings.ReplaceAll(strings.ReplaceAll(data, "\r\n", "\n"), "\r", "\n")
	var plain, nonempty bool
	var lines []lyricLine
	var offset time.Duration
	for raw := range strings.SplitSeq(data, "\n") {
		text := strings.TrimSpace(raw)
		if text != "" && !lrcLike.MatchString(text) {
			plain = true
		}
		// The expressions bound all integer fields to fit even on 32-bit systems.
		if tag := lrcOffset.FindStringSubmatch(text); tag != nil {
			ms, _ := strconv.Atoi(tag[1])
			offset = time.Duration(ms) * time.Millisecond
			continue
		}
		start := len(lines)
		for {
			tag := lrcTime.FindStringSubmatch(text)
			if tag == nil {
				break
			}
			minutes, _ := strconv.Atoi(tag[1])
			seconds, _ := strconv.Atoi(tag[2])
			ms, _ := strconv.Atoi((tag[3] + "000")[:3])
			at := time.Duration(minutes)*time.Minute + time.Duration(seconds)*time.Second + time.Duration(ms)*time.Millisecond
			if len(lines) >= maxLyricLines {
				return nil
			}
			lines = append(lines, lyricLine{at: at})
			text = strings.TrimSpace(text[len(tag[0]):])
		}
		if start < len(lines) && text != "" {
			nonempty = true
		}
		for i := start; i < len(lines); i++ {
			lines[i].text = text // A timed blank clears the display.
		}
	}
	if len(lines) == 0 && plain {
		return []lyricLine{{text: data, plain: true}}
	}
	if !nonempty {
		return nil
	}
	// Positive LRC offsets advance the lyrics, including tags before the offset.
	for i := range lines {
		lines[i].at -= offset
	}
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].at < lines[j].at })
	return lines
}

func lyricAt(lines []lyricLine, at time.Duration) string {
	if len(lines) > 0 && lines[0].plain {
		return lines[0].text
	}
	i := sort.Search(len(lines), func(i int) bool { return lines[i].at > at })
	if i == 0 {
		return ""
	}
	return lines[i-1].text
}
