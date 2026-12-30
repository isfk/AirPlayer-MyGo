package main

import (
	"math/rand/v2"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type track struct {
	path  string
	title string // base name without extension
}

type playState int

const (
	stEmpty playState = iota
	stPaused
	stPlaying
	stEnded
	stFailed
)

type playMode int

const (
	modeSequential playMode = iota
	modeLoop
	modeRepeatOne
	modeShuffle
)

func (m playMode) label() string {
	switch m {
	case modeSequential:
		return "顺序"
	case modeLoop:
		return "列表循环"
	case modeRepeatOne:
		return "单曲循环"
	default:
		return "随机"
	}
}

type sectionKind int

const (
	sectionNone sectionKind = iota
	sectionPlaylist
	sectionLyrics
	sectionEqualizer
	sectionSettings
)

const (
	windowWidth   = 392
	compactHeight = 102
	miniHeight    = 56
	defaultBody   = 220
	cornerInset   = 8
	detailFadeEnd = 0.07
	lyricEnd      = -0.6
)

// app holds every piece of shared state. Fields prefixed with "s" are the
// reactive signals the view binds to.
type app struct {
	engine   playback
	mu       sync.Mutex // guards transport state touched from goroutines
	queue    []track
	index    int
	state    playState
	revision uint64
	mode     playMode
	volume   float64

	win      *mygo.Window
	tray     *mygo.Tray
	vibrancy uintptr // native HUD backdrop view (darwin)
	quit     bool

	// reactive state
	sQueue        *ui.Signal[[]track]
	sIndex        *ui.Signal[int]
	sState        *ui.Signal[playState]
	sMode         *ui.Signal[playMode]
	sElapsed      *ui.Signal[time.Duration]
	sDuration     *ui.Signal[time.Duration]
	sArt          *ui.Signal[*ui.Bitmap]
	sLyric        *ui.Signal[string]
	sLyricRev     *ui.Signal[int]
	sSection      *ui.Signal[sectionKind]
	sShownSection *ui.Signal[sectionKind]
	sMini         *ui.Signal[bool]
	sMiniProg     *ui.Signal[float32]
	sWinH         *ui.Signal[int]
	sBodyCur      *ui.Signal[int]
	sBodyH        *ui.Signal[int]
	sReveal       *ui.Signal[float32]
	sHover        *ui.Signal[bool]
	sPinned       *ui.Signal[bool]
	sNote         *ui.Signal[string]
	sPending      *ui.Signal[int]
	sVolume       *ui.Signal[float64]
	sVolBubble    *ui.Signal[bool]
	sGlassOpacity *ui.Signal[float64]
	sGlassBlur    *ui.Signal[float64]
	sRowSel       *ui.Signal[int]
	sRowFlip      *ui.Signal[int]
	sMiniIdx      *ui.Signal[int]
	lines         []lyricLine
	lyricRows     []lyricRow
	lyricTotal    float32
	metaGen       int
	session       *sessionStore
	now           nowPublisher
	lyricActive   int
	volHideGen    int
	miniIdx       int
	cueLast       float32
	lastWinH      int

	// Engine-driven animated values, created when the view is built.
	animMini    *ui.Animated
	animExtra   *ui.Animated
	animReveal  *ui.Animated
	animLyric   *ui.Animated
	animMiniPos *ui.Animated
}

type lyricRow struct {
	top, height float32
	text        string
	at          time.Duration
	idx         int
}

func newApp() *app {
	a := &app{
		volume:        0.7,
		mode:          modeShuffle,
		index:         0,
		sQueue:        ui.NewSignalFunc([]track(nil), slices.Equal[[]track]),
		sIndex:        ui.NewSignal(0),
		sState:        ui.NewSignal(stEmpty),
		sMode:         ui.NewSignal(modeShuffle),
		sElapsed:      ui.NewSignal(time.Duration(0)),
		sDuration:     ui.NewSignal(time.Duration(0)),
		sArt:          ui.NewSignal[*ui.Bitmap](nil),
		sLyric:        ui.NewSignal(""),
		sLyricRev:     ui.NewSignal(0),
		sSection:      ui.NewSignal(sectionNone),
		sShownSection: ui.NewSignal(sectionNone),
		sMini:         ui.NewSignal(false),
		sMiniProg:     ui.NewSignal[float32](0),
		sWinH:         ui.NewSignal(compactHeight),
		sBodyH:        ui.NewSignal(defaultBody),
		sHover:        ui.NewSignal(false),
		sPinned:       ui.NewSignal(false),
		sNote:         ui.NewSignal(""),
		sPending:      ui.NewSignal(0),
		sVolume:       ui.NewSignal(0.7),
		sVolBubble:    ui.NewSignal(false),
		sGlassOpacity: ui.NewSignal(0.70),
		sGlassBlur:    ui.NewSignal(1.0),
		sRowSel:       ui.NewSignal(-1),
		sRowFlip:      ui.NewSignal(0),
		sMiniIdx:      ui.NewSignal(-1),
		miniIdx:       -1,
		lyricActive:   -1,
	}
	return a
}

func (a *app) current() (track, bool) {
	if a.index < 0 || a.index >= len(a.queue) {
		return track{}, false
	}
	return a.queue[a.index], true
}

func (a *app) hasPrev() bool {
	return a.index > 0 || a.canWrap()
}

func (a *app) hasNext() bool {
	return a.index+1 < len(a.queue) || a.canWrap()
}

func (a *app) canWrap() bool {
	return len(a.queue) > 1 && (a.mode == modeLoop || a.mode == modeShuffle)
}

func (a *app) neighbor(step int) int {
	n := len(a.queue)
	if n == 0 {
		return 0
	}
	if a.mode == modeShuffle {
		current := a.queue[a.index].path
		var others []int
		for i, t := range a.queue {
			if t.path != current {
				others = append(others, i)
			}
		}
		if len(others) > 0 {
			return others[rand.IntN(len(others))]
		}
	}
	return ((a.index+step)%n + n) % n
}

func (a *app) cycleMode() {
	a.mode = (a.mode + 1) % 4
	a.sMode.Set(a.mode)
	a.refresh()
}

// load opens queue[position] without starting playback; autoplay starts it.
func (a *app) load(position int, autoplay bool) {
	if position < 0 || position >= len(a.queue) {
		return
	}
	a.revision++
	a.index = position
	if err := a.engine.load(a.queue[position].path); err != nil {
		a.state = stFailed
	} else {
		a.engine.setVolume(a.volume)
		a.state = stPaused
		if autoplay {
			a.toggle()
		}
	}
	a.sIndex.Set(a.index)
	a.present()
}

func (a *app) toggle() {
	if len(a.queue) == 0 {
		return
	}
	if a.state == stFailed {
		a.load(a.index, false)
	}
	switch a.state {
	case stPlaying:
		a.engine.pause()
		a.state = stPaused
	default:
		if a.state == stEnded {
			a.engine.seek(0)
		}
		a.engine.play()
		if a.engine.playing() {
			a.state = stPlaying
		} else {
			a.state = stFailed
		}
	}
	a.sState.Set(a.state)
}

func (a *app) playTrackAt(pos int) {
	a.sNote.Set("")
	a.load(pos, true)
	a.refresh()
}

func (a *app) previous() {
	if a.hasPrev() {
		a.load(a.neighbor(-1), a.state == stPlaying)
	}
}

func (a *app) next() {
	if a.hasNext() {
		a.load(a.neighbor(1), a.state == stPlaying)
	}
}

func (a *app) seekFraction(fraction float64) {
	d := a.engine.duration()
	if d <= 0 || fraction != fraction {
		return
	}
	if fraction < 0 {
		fraction = 0
	}
	if fraction > 1 {
		fraction = 1
	}
	a.revision++
	limit := d - time.Millisecond
	if limit < 0 {
		limit = 0
	}
	at := time.Duration(float64(d) * fraction)
	if at > limit {
		at = limit
	}
	a.engine.seek(at)
	if a.state == stEnded {
		a.state = stPaused
	}
	a.refresh()
}

func (a *app) finished() {
	switch {
	case a.mode == modeSequential && !a.hasNext():
		a.state = stEnded
		a.sState.Set(a.state)
	case a.mode == modeRepeatOne:
		a.load(a.index, true)
	default:
		a.load(a.neighbor(1), true)
	}
}

// tick polls the audio engine and publishes playback position.
func (a *app) tick() {
	if a.state == stEmpty {
		return
	}
	if err := a.engine.err(); err != nil && a.state != stFailed {
		a.state = stFailed
		a.sState.Set(a.state)
		a.refresh()
		return
	}
	if a.state == stPlaying && a.engine.ended() {
		a.finished()
		a.refresh()
		return
	}
	a.sElapsed.Set(a.elapsed())
	a.lyricActive = a.activeLyricIndexAt(a.elapsed())
	a.refreshMiniLine()
}

func (a *app) elapsed() time.Duration {
	if a.state == stEnded {
		return a.engine.duration()
	}
	return a.engine.position()
}

func (a *app) duration() time.Duration {
	if a.state == stEmpty || a.state == stFailed {
		return 0
	}
	d := a.engine.duration()
	if d < 0 {
		return 0
	}
	return d
}

// appendTracks adds accepted tracks to the queue. It reports how many were
// added, and whether the operation succeeded at all.
func (a *app) appendTracks(files []track) bool {
	if len(files) == 0 {
		return false
	}
	start := len(a.queue)
	a.queue = append(a.queue, files...)
	a.sQueue.Set(a.queue)
	if start == 0 || (a.state == stEnded && a.index+1 == start) {
		a.load(start, false)
	}
	return true
}

func (a *app) title() string {
	q := a.sQueue.Get()
	idx := a.sIndex.Get()
	if len(q) == 0 || idx < 0 || idx >= len(q) {
		return "AirPlay3"
	}
	return q[idx].title
}

func (a *app) statusText() string {
	q := a.sQueue.Get()
	idx := a.sIndex.Get()
	st := a.sState.Get()
	if a.sPending.Get() > 0 {
		return "正在查找音频…"
	}
	if note := a.sNote.Get(); note != "" {
		return note
	}
	var state string
	switch st {
	case stEmpty:
		state = "拖入音频或文件夹，或点 +"
	case stPaused:
		state = "已暂停"
	case stPlaying:
		state = "播放中"
	case stEnded:
		state = "已结束"
	case stFailed:
		state = "无法播放"
	}
	if len(q) == 0 {
		return state
	}
	return state + "  ·  " + itoa(idx+1) + "/" + itoa(len(q))
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func clock(seconds float64) string {
	if seconds < 0 || seconds != seconds {
		seconds = 0
	}
	n := int(seconds)
	return itoa(n/60) + ":" + pad2(n%60)
}

func pad2(n int) string {
	if n < 10 {
		return "0" + itoa(n)
	}
	return itoa(n)
}

func (a *app) trackTitleAt(i int) string {
	if i < 0 || i >= len(a.queue) {
		return ""
	}
	return a.queue[i].title
}

func baseTitle(path string) string {
	return strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
}

// setHover records whether the pointer is inside the window; it drives the
// mini bar's controls reveal.
func (a *app) setHover(in bool) {
	if a.sHover.Get() == in {
		return
	}
	a.sHover.Set(in)
}
