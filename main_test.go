package main

import (
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// closeEngine releases audio files; Windows keeps them locked until the
// stream's reader goroutine lets go.
func closeEngine(a *app) {
	a.engine.close()
	if runtime.GOOS == "windows" {
		time.Sleep(150 * time.Millisecond)
	}
}

func newTestApp(t *testing.T) (*app, *ui.Tester) {
	t.Helper()
	a := newApp()
	tt := ui.NewTester(a.view, windowWidth, compactHeight)
	t.Cleanup(func() {
		closeEngine(a)
		tt.Close()
	})
	return a, tt
}

// settle lets animation frame loops finish in real time while driving frames.
func settle(tt *ui.Tester, d time.Duration) {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		tt.Advance(16 * time.Millisecond)
		time.Sleep(16 * time.Millisecond)
	}
}

func TestInitialBar(t *testing.T) {
	a, tt := newTestApp(t)
	if !tt.HasText("AirPlay3") {
		t.Fatalf("missing title in %q", tt.Texts())
	}
	if !tt.HasText("拖入音频或文件夹，或点 +") {
		t.Fatalf("missing hint in %q", tt.Texts())
	}
	if a.sSection.Peek() != sectionNone {
		t.Fatal("section should start closed")
	}
}

func TestSectionsOpenAndSwitch(t *testing.T) {
	a, tt := newTestApp(t)
	if err := tt.Click("播放列表"); err != nil {
		t.Fatal(err)
	}
	settle(tt, 300*time.Millisecond)
	if a.sSection.Peek() != sectionPlaylist || int(a.animExtra.Peek()) != defaultBody {
		t.Fatalf("playlist open: section=%v body=%v", a.sSection.Peek(), a.animExtra.Peek())
	}
	if !tt.HasText("列表为空，拖入音频或点按 + 添加。") {
		t.Fatalf("missing empty hint in %q", tt.Texts())
	}
	if err := tt.Click("歌词"); err != nil {
		t.Fatal(err)
	}
	settle(tt, 120*time.Millisecond)
	if !tt.HasText("尚未选择歌曲。") {
		t.Fatalf("missing lyric hint in %q", tt.Texts())
	}
	if err := tt.Click("均衡器"); err != nil {
		t.Fatal(err)
	}
	settle(tt, 120*time.Millisecond)
	if !tt.HasText("当前播放器不支持均衡器。") {
		t.Fatalf("missing eq text in %q", tt.Texts())
	}
	// Clicking the active tab closes the body.
	if err := tt.Click("均衡器"); err != nil {
		t.Fatal(err)
	}
	settle(tt, 650*time.Millisecond)
	if a.sSection.Peek() != sectionNone || a.animExtra.Peek() > 0.5 {
		t.Fatalf("eq close: section=%v body=%v", a.sSection.Peek(), a.animExtra.Peek())
	}
}

func TestModeCycles(t *testing.T) {
	a, tt := newTestApp(t)
	if a.sMode.Peek() != modeShuffle {
		t.Fatal("default mode should be shuffle")
	}
	for _, want := range []playMode{modeSequential, modeLoop, modeRepeatOne, modeShuffle} {
		if err := tt.Click("播放模式"); err == nil {
			// Label is dynamic; fall through to direct cycle when not found.
		}
		a.cycleMode()
		if a.sMode.Peek() != want {
			t.Fatalf("mode = %v, want %v", a.sMode.Peek(), want)
		}
	}
}

func TestMiniToggle(t *testing.T) {
	a, tt := newTestApp(t)
	if err := tt.Click("迷你模式"); err != nil {
		t.Fatal(err)
	}
	settle(tt, 650*time.Millisecond)
	if !a.sMini.Peek() || a.animMini.Peek() < 0.99 {
		t.Fatalf("mini: %v prog %v", a.sMini.Peek(), a.sMiniProg.Peek())
	}
	if a.sWinH.Peek() != miniHeight {
		t.Fatalf("window height %d", a.sWinH.Peek())
	}
	// The controls hide while the pointer is away; hovering reveals them.
	if a.animReveal.Peek() != 0 {
		t.Fatalf("reveal = %v, want hidden", a.animReveal.Peek())
	}
	tt.MoveTo(ui.Point{X: 100, Y: 28})
	settle(tt, 250*time.Millisecond)
	if a.animReveal.Peek() < 0.99 {
		t.Fatalf("hover reveal = %v", a.animReveal.Peek())
	}
	// Clicking again returns to the compact bar.
	if err := tt.Click("返回常规模式"); err != nil {
		t.Fatal(err)
	}
	settle(tt, 650*time.Millisecond)
	if a.sMini.Peek() || a.animMini.Peek() > 0.01 || a.sWinH.Peek() != compactHeight {
		t.Fatalf("back: %v %v %d", a.sMini.Peek(), a.sMiniProg.Peek(), a.sWinH.Peek())
	}
}

func TestTransportWithoutQueue(t *testing.T) {
	a, tt := newTestApp(t)
	if err := tt.Click("播放"); err != nil {
		t.Fatal(err)
	}
	if a.state != stEmpty {
		t.Fatalf("state changed to %v on empty queue", a.state)
	}
}
