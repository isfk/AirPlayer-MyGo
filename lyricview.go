package main

import (
	"sort"
	"time"
	"unicode"
)

const (
	lyricFontSize  = 15
	lyricLineH     = 24 // 15pt line height + 6pt line spacing
	lyricPadTop    = 4
	lyricPadX      = 6
	lyricViewW     = windowWidth - 24 - 12
	lyricViewH     = defaultBody - 10
	miniLyricPitch = 14
)

func lyricTimed(lines []lyricLine) bool {
	return len(lines) > 0 && !lines[0].plain
}

func runeAdvance(r rune) float32 {
	switch {
	case r >= 0x2E80:
		return 15
	case unicode.IsSpace(r):
		return 4.5
	case r < 128:
		if r >= '0' && r <= '9' {
			return 8.6
		}
		return 7.6
	default:
		return 13
	}
}

// lyricRowHeight estimates how many wrapped lines the text needs at the lyric
// font size inside the content width.
func lyricRowHeight(text string, width float32) float32 {
	lines := 1
	var x float32
	for _, r := range text {
		w := runeAdvance(r)
		if x+w > width {
			lines++
			x = w
		} else {
			x += w
		}
	}
	return float32(lines * lyricLineH)
}

func (a *app) buildLyricRows() {
	a.lyricRows = nil
	a.lyricTotal = 0
	if !lyricTimed(a.lines) {
		return
	}
	var y float32
	for i, line := range a.lines {
		h := lyricRowHeight(line.text, lyricViewW-lyricPadX*2)
		a.lyricRows = append(a.lyricRows, lyricRow{top: y, height: h, text: line.text, at: line.at, idx: i})
		y += h
	}
	a.lyricTotal = y
}

// activeLyricIndex returns the index into a.lines of the line playing at the
// given position, or -1 before the first line.
func (a *app) activeLyricIndexAt(at time.Duration) int {
	if !lyricTimed(a.lines) {
		return -1
	}
	lines := a.lines
	i := sort.Search(len(lines), func(i int) bool { return lines[i].at > at })
	if i == 0 {
		return -1
	}
	return i - 1
}

func clampf(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func (a *app) lyricScrollTarget(idx int) float32 {
	if idx < 0 || idx >= len(a.lyricRows) {
		return 0
	}
	row := a.lyricRows[idx]
	inset := float32((lyricViewH + 1) / 2)
	center := inset + row.top + row.height/2
	target := center - lyricViewH/2
	total := inset*2 + a.lyricTotal
	maxScroll := max(0, total-lyricViewH)
	if target < 0 {
		target = 0
	}
	if target > maxScroll {
		target = maxScroll
	}
	return target
}

// miniLine returns the timed line index to show in the mini lyric lane, or
// -1 when there is no text for the current position.
func (a *app) miniLine() int {
	if !lyricTimed(a.lines) {
		return -1
	}
	idx := a.activeLyricIndexAt(a.elapsed())
	if idx >= 0 && idx < len(a.lines) && a.lines[idx].text != "" {
		return idx
	}
	return -1
}

// refreshMiniLine updates the mini lyric lane selection. The lane itself
// animates through an engine-driven Animated value bound in the view.
func (a *app) refreshMiniLine() {
	if !a.sMini.Get() {
		return
	}
	line := a.miniLine()
	if line == a.miniIdx {
		return
	}
	if line >= 0 {
		if a.miniIdx < 0 {
			// First line appears without scrolling, as the lane fades in.
			a.cueLast = float32(line)
			if a.animMiniPos != nil {
				a.animMiniPos.Jump(float32(line))
			}
		}
		a.cueLast = float32(line)
	}
	a.miniIdx = line
	a.sMiniIdx.Set(line)
}
