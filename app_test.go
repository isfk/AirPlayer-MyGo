package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
)

func writeWAV(t *testing.T, path string, seconds float64) {
	t.Helper()
	var b bytes.Buffer
	rate := 8000
	frames := int(float64(rate) * seconds)
	if err := audio.NewSound(rate, 1, make([]float32, frames)).WriteWAV(&b); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

func writePNG(t *testing.T, path string) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.Set(x, y, color.NRGBA{200, 100, 50, 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestImportOrderingAndMessages(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	writeWAV(t, filepath.Join(dir, "track10.wav"), 0.2)
	writeWAV(t, filepath.Join(dir, "track2.wav"), 0.2)
	writeWAV(t, filepath.Join(sub, "1.wav"), 0.2)
	writeWAV(t, filepath.Join(dir, ".hidden.wav"), 0.2)
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("hi"), 0o600); err != nil {
		t.Fatal(err)
	}

	files, errs := scanSelection([]string{dir})
	if errs {
		t.Fatal("unexpected read error")
	}
	var names []string
	for _, f := range files {
		names = append(names, filepath.Join(filepath.Base(filepath.Dir(f.path)), filepath.Base(f.path)))
	}
	want := []string{"sub/1.wav", filepath.Join(filepath.Base(dir), "track2.wav"), filepath.Join(filepath.Base(dir), "track10.wav")}
	if len(names) != 3 || names[0] != "sub/1.wav" || filepath.Base(names[1]) != "track2.wav" || filepath.Base(names[2]) != "track10.wav" {
		t.Fatalf("scan order = %v (want %v)", names, want)
	}

	// Explicit selection keeps order and duplicates.
	a := filepath.Join(dir, "track2.wav")
	b := filepath.Join(dir, "track10.wav")
	sel, _ := scanSelection([]string{b, a, b})
	if len(sel) != 3 || sel[0].path != b || sel[1].path != a || sel[2].path != b {
		t.Fatalf("selection order = %+v", sel)
	}

	a2, tt := newTestApp(t)
	a2.importPaths([]string{filepath.Join(dir, "notes.txt")})
	if a2.sNote.Peek() != "未找到支持的音频" || !tt.HasText("未找到支持的音频") {
		t.Fatalf("note = %q", a2.sNote.Peek())
	}
	a2.importPaths([]string{filepath.Join(dir, "missing-dir")})
	if a2.sNote.Peek() != "无法读取文件或文件夹" {
		t.Fatalf("note = %q", a2.sNote.Peek())
	}
}

func TestTransportFlow(t *testing.T) {
	dir := t.TempDir()
	var paths []string
	for _, name := range []string{"a.wav", "b.wav", "c.wav"} {
		p := filepath.Join(dir, name)
		writeWAV(t, p, 2)
		paths = append(paths, p)
	}
	a, tt := newTestApp(t)
	a.sVolume.Set(0)
	a.engine.setVolume(0)
	a.importPaths([]string{paths[0]})
	tt.Frame()
	if a.state != stPaused || a.index != 0 || a.duration() <= 0 {
		t.Fatalf("after import: state=%v index=%d dur=%v", a.state, a.index, a.duration())
	}
	if !tt.HasText("a") && !tt.HasText("a.wav") {
		t.Fatalf("title missing: %q", tt.Texts())
	}
	if !tt.HasText("已暂停  ·  1/1") {
		t.Fatalf("status = %q", tt.Texts())
	}

	// Appending later files keeps the current selection.
	a.importPaths([]string{paths[1], paths[2]})
	if len(a.queue) != 3 || a.index != 0 || a.state != stPaused {
		t.Fatalf("append: queue=%d index=%d state=%v", len(a.queue), a.index, a.state)
	}

	// Default shuffle mode: cycling goes sequential, loop, repeatOne, shuffle.
	wantModes := []playMode{modeSequential, modeLoop, modeRepeatOne, modeShuffle}
	for _, want := range wantModes {
		a.cycleMode()
		if a.mode != want {
			t.Fatalf("mode = %v want %v", a.mode, want)
		}
	}

	// Sequential end stops at the last track.
	a.mode = modeSequential
	a.sMode.Set(a.mode)
	a.index = 2
	a.sIndex.Set(2)
	if a.hasNext() || !a.hasPrev() {
		t.Fatal("sequential bounds wrong at last track")
	}
	a.finished()
	if a.state != stEnded {
		t.Fatalf("sequential end state = %v", a.state)
	}
	if a.elapsed() != a.duration() {
		t.Fatalf("ended elapsed = %v duration = %v", a.elapsed(), a.duration())
	}

	// Repeat-one reloads the same track.
	a.mode = modeRepeatOne
	a.sMode.Set(a.mode)
	a.load(0, false)
	a.finished()
	if a.index != 0 || a.state != stPlaying {
		t.Fatalf("repeat one: index=%d state=%v", a.index, a.state)
	}
	a.toggle() // pause

	// Loop wraps neighbors.
	a.mode = modeLoop
	a.sMode.Set(a.mode)
	a.load(0, false)
	a.previous()
	if a.index != 2 {
		t.Fatalf("loop previous from 0 = %d", a.index)
	}
	a.next()
	if a.index != 0 {
		t.Fatalf("loop next from 2 = %d", a.index)
	}

	// Seek updates elapsed.
	a.seekFraction(0.5)
	if got := a.sElapsed.Peek().Seconds(); got < 0.9 || got > 1.1 {
		t.Fatalf("seek half gave elapsed %v", got)
	}
}

func TestSessionRoundTrip(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.wav")
	b := filepath.Join(dir, "b.wav")
	writeWAV(t, a, 2)
	writeWAV(t, b, 2)

	s := &sessionStore{file: filepath.Join(dir, "state", "session.json")}
	app1 := newApp()
	app1.session = s
	app1.importPaths([]string{a, b})
	app1.load(1, false)
	app1.seekFraction(0.25)
	s.checkpoint(app1, true)
	app1.engine.close()

	app2 := newApp()
	s2 := &sessionStore{file: s.file}
	app2.session = s2
	s2.restore(app2)
	if len(app2.queue) != 2 || app2.index != 1 || app2.state != stPaused {
		t.Fatalf("restored: queue=%d index=%d state=%v", len(app2.queue), app2.index, app2.state)
	}
	if got := app2.sElapsed.Peek().Seconds(); got < 0.3 || got > 0.7 {
		t.Fatalf("restored elapsed = %v", got)
	}
	app2.engine.close()

	// Missing file is skipped while keeping the saved selection if possible.
	if err := os.Remove(b); err != nil {
		t.Fatal(err)
	}
	app3 := newApp()
	app3.session = s2
	(&sessionStore{file: s.file}).restore(app3)
	if len(app3.queue) != 1 || app3.index != 0 || app3.state != stPaused {
		t.Fatalf("restore missing: queue=%d index=%d state=%v", len(app3.queue), app3.index, app3.state)
	}
	app3.engine.close()
}

func TestLyricsAndCoverSidecars(t *testing.T) {
	dir := t.TempDir()
	song := filepath.Join(dir, "song.wav")
	writeWAV(t, song, 3)
	writePNG(t, filepath.Join(dir, "song.png"))
	lrc := "[00:00.00]first\n[00:01.00]second\n[00:02.50]third\n"
	if err := os.WriteFile(filepath.Join(dir, "song.lrc"), []byte(lrc), 0o600); err != nil {
		t.Fatal(err)
	}
	a, tt := newTestApp(t)
	a.importPaths([]string{song})
	if !lyricTimed(a.lines) || len(a.lines) != 3 {
		t.Fatalf("lines = %#v", a.lines)
	}
	if a.sArt.Peek() == nil {
		t.Fatal("sidecar cover not loaded")
	}
	if a.activeLyricIndexAt(0) != 0 || a.activeLyricIndexAt(1500*time.Millisecond) != 1 || a.activeLyricIndexAt(3*time.Second) != 2 {
		t.Fatal("active lyric index wrong")
	}
	if err := tt.Click("歌词"); err != nil {
		t.Fatal(err)
	}
	settle(tt, 300*time.Millisecond)
	if !tt.HasText("second") && !tt.HasText("third") && !tt.HasText("first") {
		t.Fatalf("lyrics not shown: %q", tt.Texts())
	}
}

func TestPlaylistInteraction(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "alpha.wav")
	b := filepath.Join(dir, "beta.wav")
	writeWAV(t, a, 1)
	writeWAV(t, b, 1)
	app, tt := newTestApp(t)
	app.sVolume.Set(0)
	app.engine.setVolume(0)
	app.importPaths([]string{a, b})
	if err := tt.Click("播放列表"); err != nil {
		t.Fatal(err)
	}
	settle(tt, 300*time.Millisecond)
	tt.Resize(windowWidth, compactHeight+defaultBody)
	if !tt.HasText("beta.wav") {
		t.Fatalf("rows missing: %q", tt.Texts())
	}
	rect, ok := tt.Find("beta.wav")
	if !ok {
		t.Fatal("beta row not found")
	}
	center := ui.Point{X: rect.X + rect.W/2, Y: rect.Y + rect.H/2}
	// Single click selects without switching the loaded track.
	tt.PressButton(center, 0, 1)
	tt.ReleaseButton(center, 0)
	if app.index != 0 || app.sRowSel.Peek() != 1 {
		t.Fatalf("single click: index=%d sel=%d", app.index, app.sRowSel.Peek())
	}
	// Double click plays that row.
	tt.PressButton(center, 0, 2)
	tt.ReleaseButton(center, 0)
	if app.index != 1 {
		t.Fatalf("double click index = %d", app.index)
	}
	app.engine.close()
}

func TestMiniLyricLane(t *testing.T) {
	dir := t.TempDir()
	song := filepath.Join(dir, "song.wav")
	writeWAV(t, song, 4)
	lrc := "[00:00.00]one\n[00:01.00]two\n[00:02.00]three\n"
	if err := os.WriteFile(filepath.Join(dir, "song.lrc"), []byte(lrc), 0o600); err != nil {
		t.Fatal(err)
	}
	a, tt := newTestApp(t)
	a.importPaths([]string{song})
	a.seekFraction(0.5) // 2s -> third line
	if err := tt.Click("迷你模式"); err != nil {
		t.Fatal(err)
	}
	settle(tt, 500*time.Millisecond)
	if !a.sMini.Peek() || a.animMini.Peek() < 0.99 {
		t.Fatalf("mini not settled: %v %v", a.sMini.Peek(), a.animMini.Peek())
	}
	a.refreshMiniLine()
	if a.sMiniIdx.Peek() != 2 {
		t.Fatalf("mini line index = %d", a.sMiniIdx.Peek())
	}
	if a.animReveal.Peek() > -0.59 {
		t.Fatalf("reveal = %v, want hidden behind lyric lane", a.animReveal.Peek())
	}
	g := a.geom()
	if !g.hasLyric || g.name.w > 151 {
		t.Fatalf("lyric lane geometry: hasLyric=%v name.w=%v", g.hasLyric, g.name.w)
	}
	if a.currentHeight() < 55.5 || a.currentHeight() > 56.5 {
		t.Fatalf("mini height = %v", a.currentHeight())
	}
	// Hovering brings the controls back.
	tt.MoveTo(ui.Point{X: 100, Y: 28})
	settle(tt, 300*time.Millisecond)
	if a.animReveal.Peek() < 0.99 {
		t.Fatalf("hover reveal = %v", a.animReveal.Peek())
	}
	if a.geom().hasLyric {
		t.Fatal("lyric lane should yield to controls while hovered")
	}
	a.engine.close()
}

func TestPlaylistActiveWindowSelectionNotBright(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "alpha.wav")
	b := filepath.Join(dir, "beta.wav")
	writeWAV(t, a, 1)
	writeWAV(t, b, 1)
	app, tt := newTestApp(t)
	app.importPaths([]string{a, b})
	if err := tt.Click("播放列表"); err != nil {
		t.Fatal(err)
	}
	settle(tt, 300*time.Millisecond)
	tt.Resize(windowWidth, compactHeight+defaultBody)
	tt.SetFocused(true)
	tt.Frame()
	img := tt.Image()
	// A point in the selected row's background, clear of the title text.
	x, y := img.Rect.Dx()-14, 106+15
	c := img.RGBAAt(x, y)
	lum := (float32(c.R) + float32(c.G) + float32(c.B)) / 3 / 255
	if c.A > 200 && lum > 0.6 {
		t.Fatalf("active selection background is too bright: rgba=%v lum=%.2f", c, lum)
	}
}

func TestVolumeDragShowsValue(t *testing.T) {
	a, tt := newTestApp(t)
	if tt.HasText("70%") {
		t.Fatal("volume bubble should be hidden at rest")
	}
	percent := func() string {
		return itoa(int(math.Round(a.sVolume.Peek()*100))) + "%"
	}
	// Slider spans x 281..326, knob travel is 285..322.
	tt.PressButton(ui.Point{X: 285 + 37*0.25, Y: 87}, 0, 1)
	first := percent()
	if !a.sVolBubble.Peek() || !tt.HasText(first) {
		t.Fatalf("press: bubble=%v vol=%v texts=%q", a.sVolBubble.Peek(), a.sVolume.Peek(), tt.Texts())
	}
	tt.MoveTo(ui.Point{X: 285 + 37*0.8, Y: 87})
	second := percent()
	if a.sVolume.Peek() < 0.7 || second == first || !tt.HasText(second) {
		t.Fatalf("drag: vol=%v texts=%q", a.sVolume.Peek(), tt.Texts())
	}
	tt.ReleaseButton(ui.Point{X: 285 + 37*0.8, Y: 87}, 0)
	tt.Frame()
	if !a.sVolBubble.Peek() || !tt.HasText(second) {
		t.Fatalf("release keeps readout briefly: %v %q", a.sVolBubble.Peek(), tt.Texts())
	}
	time.Sleep(750 * time.Millisecond)
	tt.Frame()
	if a.sVolBubble.Peek() || tt.HasText(second) {
		t.Fatalf("readout should hide after release: %v %q", a.sVolBubble.Peek(), tt.Texts())
	}
}

func TestGlassSettingsPanel(t *testing.T) {
	glassPathOverride = filepath.Join(t.TempDir(), "glass.json")
	t.Cleanup(func() { glassPathOverride = "" })
	app, tt := newTestApp(t)
	if err := tt.Click("透明度与模糊"); err != nil {
		t.Fatal(err)
	}
	settle(tt, 300*time.Millisecond)
	tt.Resize(windowWidth, compactHeight+defaultBody)
	if !tt.HasText("透明度") || !tt.HasText("模糊") || !tt.HasText("70%") || !tt.HasText("100%") {
		t.Fatalf("settings texts = %q", tt.Texts())
	}
	// Opacity slider: body left 12 + row left 76, top 106 + 18, width 210.
	y1 := float32(compactHeight + 18 + 11)
	tt.PressButton(ui.Point{X: 12 + 76 + 4, Y: y1}, 0, 1)
	if app.sGlassOpacity.Peek() > 0.02 {
		t.Fatalf("opacity at left = %v", app.sGlassOpacity.Peek())
	}
	tt.MoveTo(ui.Point{X: 12 + 76 + 4 + 202*0.9, Y: y1})
	tt.ReleaseButton(ui.Point{X: 12 + 76 + 4 + 202*0.9, Y: y1}, 0)
	op := app.sGlassOpacity.Peek()
	if op < 0.85 || op > 0.95 {
		t.Fatalf("opacity after drag = %v", op)
	}
	if !tt.HasText(itoa(int(math.Round(op*100))) + "%") {
		t.Fatalf("opacity label missing: %q", tt.Texts())
	}
	// Blur slider row: top 106 + 60.
	y2 := float32(compactHeight + 60 + 11)
	tt.PressButton(ui.Point{X: 12 + 76 + 4 + 202*0.5, Y: y2}, 0, 1)
	tt.ReleaseButton(ui.Point{X: 12 + 76 + 4 + 202*0.5, Y: y2}, 0)
	bl := app.sGlassBlur.Peek()
	if bl < 0.45 || bl > 0.55 {
		t.Fatalf("blur after drag = %v", bl)
	}
	if !tt.HasText(itoa(int(math.Round(bl*100))) + "%") {
		t.Fatalf("blur label missing: %q", tt.Texts())
	}
	// Saved for the next launch.
	app2 := newApp()
	loadGlassSettings(app2)
	if math.Abs(app2.sGlassOpacity.Peek()-op) > 0.001 || math.Abs(app2.sGlassBlur.Peek()-bl) > 0.001 {
		t.Fatalf("reloaded %v %v, want %v %v", app2.sGlassOpacity.Peek(), app2.sGlassBlur.Peek(), op, bl)
	}
	// Clicking the gear again closes the panel.
	if err := tt.Click("透明度与模糊"); err != nil {
		t.Fatal(err)
	}
	settle(tt, 300*time.Millisecond)
	if app.sSection.Peek() != sectionNone || app.animExtra.Peek() > 0.5 {
		t.Fatalf("settings did not close: %v %v", app.sSection.Peek(), app.animExtra.Peek())
	}
}
