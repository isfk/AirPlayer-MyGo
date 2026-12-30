package main

import (
	"bytes"
	"image/png"
	"log"
	"math"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.WhenReady(start)
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func start() {
	a := newApp()
	a.session = newSessionStore()
	loadGlassSettings(a)

	area := fromMygo(mygo.Screen.PrimaryDisplay().WorkArea)
	x := area.x + (area.w-windowWidth)/2
	y := area.y + (area.h-compactHeight)/2

	// macOS uses the system HUD material; Windows draws its acrylic backdrop
	// through the window attribute (see hover_windows.go).
	vibrancy := mygo.VibrancyNone
	if runtime.GOOS == "darwin" {
		vibrancy = mygo.VibrancyHUD
	}
	w := mygo.NewWindow(mygo.WindowOptions{
		Title:           "AirPlayer",
		Width:           windowWidth,
		Height:          compactHeight,
		Position:        &mygo.Point{X: x, Y: y},
		Hidden:          true,
		DisableResize:   true,
		DisableMaximize: true,
		Frameless:       true,
		Transparent:     true,
		Vibrancy:        vibrancy,
		CornerRadius:    13,
		Content:         ui.View(a.view),
	})
	a.win = w
	w.OnReadyToShow(func() { a.setupNative() })
	w.OnClosed(func() { mygo.App.Quit() })
	w.OnFileDrop(func(e *mygo.FileDropEvent) { a.importPaths(e.Paths) })

	a.session.restore(a)
	a.installMedia()
	a.installTray()
	a.refresh()

	mygo.App.OnQuit(func() {
		a.quit = true
		a.session.checkpoint(a, true)
		a.engine.close()
		mygo.NowPlaying.Clear()
	})

	go a.tickLoop()
	w.ShowInactive()
}

func (a *app) tickLoop() {
	t := time.NewTicker(120 * time.Millisecond)
	defer t.Stop()
	for range t.C {
		if a.quit {
			return
		}
		mygo.RunOnMain(func() {
			if a.quit {
				return
			}
			a.tick()
			a.session.checkpoint(a, false)
		})
	}
}

func (a *app) installTray() {
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:             "airplayer",
		Icon:           trayPNG,
		IconIsTemplate: true,
		ToolTip:        "AirPlayer",
	})
	if err != nil {
		log.Printf("tray: %v", err)
		return
	}
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{ID: "show", Label: "显示 AirPlayer", Click: func(*mygo.MenuItem, *mygo.Window) { a.showWindow() }},
		mygo.Separator(),
		{ID: "quit", Label: "退出 AirPlayer", Accelerator: "Cmd+Q", Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
	})
	tray.SetMenu(menu)
	a.tray = tray
}

func (a *app) showWindow() {
	if a.win == nil {
		return
	}
	a.win.Show()
	a.win.Focus()
}

// refresh runs after transport changes.
func (a *app) refresh() {
	if a.quit {
		return
	}
	a.sState.Set(a.state)
	a.sIndex.Set(a.index)
	if a.state != stEmpty && a.state != stFailed {
		d := a.duration()
		a.sDuration.Set(d)
		el := a.elapsed()
		if el > d && d > 0 {
			el = d
		}
		a.sElapsed.Set(el)
	} else {
		a.sDuration.Set(0)
		a.sElapsed.Set(0)
	}
	a.publishNowPlaying()
	if a.session != nil {
		a.session.checkpoint(a, false)
	}
	a.lyricActive = a.activeLyricIndexAt(a.elapsed())
	a.refreshMiniLine()
}

// present loads cover and lyrics for the selected track.
func (a *app) present() {
	a.metaGen++
	gen := a.metaGen
	a.lines = nil
	a.lyricRows = nil
	a.lyricTotal = 0
	a.sArt.Set(nil)
	a.sLyric.Set("")
	a.now.artBytes = nil
	a.now.artGen++
	a.lyricActive = -1
	a.miniIdx = -1
	a.sMiniIdx.Set(-1)
	a.sLyricRev.Set(a.sLyricRev.Peek() + 1)
	a.sRowSel.Set(a.index)
	if a.state == stFailed {
		a.refresh()
		return
	}
	t, ok := a.current()
	if !ok {
		a.refresh()
		return
	}
	path := t.path
	read := func() (trackMetadata, *ui.Bitmap, []byte) {
		meta := loadMetadata(path)
		var bitmap *ui.Bitmap
		var artBytes []byte
		if meta.cover != nil {
			bitmap = ui.NewBitmap(meta.cover)
			var buf bytes.Buffer
			if png.Encode(&buf, meta.cover) == nil {
				artBytes = buf.Bytes()
			}
		}
		return meta, bitmap, artBytes
	}
	apply := func(meta trackMetadata, bitmap *ui.Bitmap, artBytes []byte) {
		if gen != a.metaGen || a.quit {
			return
		}
		a.lines = meta.lines
		a.buildLyricRows()
		a.now.artBytes = artBytes
		a.now.artGen++
		a.sArt.Set(bitmap)
		if len(meta.lines) > 0 && meta.lines[0].plain {
			a.sLyric.Set(meta.lines[0].text)
		} else {
			a.sLyric.Set("")
		}
		a.sLyricRev.Set(a.sLyricRev.Peek() + 1)
		a.publishNowPlaying()
		a.lyricActive = a.activeLyricIndexAt(a.elapsed())
		a.refreshMiniLine()
		a.refresh()
	}
	if a.win == nil {
		// Headless tests have no event loop to hop onto; read inline.
		meta, bitmap, artBytes := read()
		apply(meta, bitmap, artBytes)
		return
	}
	go func() {
		meta, bitmap, artBytes := read()
		mygo.RunOnMain(func() { apply(meta, bitmap, artBytes) })
	}()
}

// --- window height ---

func (a *app) frame() rect {
	if a.win == nil {
		// A headless test has no window; give the view a plausible frame.
		return rect{100, 0, windowWidth, 500}
	}
	x, y := a.win.Position()
	w, h := a.win.Size()
	return rect{x, y, w, h}
}

func (a *app) availableBody() int {
	f := a.frame()
	d := a.displayFor(f)
	area := d.area
	var avail int
	if anchoredBelow(f, d) {
		avail = area.h - 2*cornerInset - compactHeight
	} else {
		avail = f.bottom() - area.y - compactHeight
	}
	return min(defaultBody, max(0, avail))
}

// selectSection opens, switches or closes the expandable body.
func (a *app) selectSection(item sectionKind) {
	if a.sMini.Get() || a.animMini.Get() > 0.001 {
		return
	}
	cur := a.sSection.Get()
	wasOpen := cur != sectionNone
	if cur == item {
		cur = sectionNone
	} else {
		cur = item
	}
	a.sSection.Set(cur)
	if cur != sectionNone {
		if !wasOpen {
			a.sBodyH.Set(a.availableBody())
		}
		a.sShownSection.Set(cur)
		a.sRowSel.Set(a.index)
		if cur == sectionPlaylist {
			a.sRowFlip.Set(a.sRowFlip.Get() + 1)
		}
	}
}

// toggleMini switches between the compact bar and the mini bar.
func (a *app) toggleMini() {
	if a.quit {
		return
	}
	mini := !a.sMini.Get()
	a.sMini.Set(mini)
	if !mini {
		a.miniIdx = -1
		a.sMiniIdx.Set(-1)
	}
}

func (a *app) togglePin() {
	if a.win == nil {
		return
	}
	pinned := !a.sPinned.Get()
	a.win.SetAlwaysOnTop(pinned)
	a.sPinned.Set(pinned)
}

// --- import ---

// pickFiles opens the macOS panel that accepts both audio files and folders.
func (a *app) pickFiles() {
	paths := pickOpenPanel()
	if len(paths) > 0 {
		a.importPaths(paths)
	}
}

// pickFilesDialog opens the system picker for files or, with folder set,
// for folders. Windows dialog only handles one kind at a time.
func (a *app) pickFilesDialog(folder bool) {
	opts := mygo.OpenDialogOptions{
		Parent:      a.win,
		ButtonLabel: "选择",
		Multiple:    true,
		Directory:   folder,
	}
	if folder {
		opts.Title = "添加文件夹"
	} else {
		opts.Title = "添加音频文件"
		opts.ButtonLabel = "打开"
		opts.Filters = []mygo.FileFilter{{
			Name:       "音频文件",
			Extensions: []string{"mp3", "flac", "wav", "m4a", "aif", "aiff", "ogg"},
		}}
	}
	go func() {
		paths, err := mygo.Dialog.Open(opts)
		mygo.RunOnMain(func() {
			if err != nil || a.quit || paths == nil {
				return
			}
			a.importPaths(paths)
		})
	}()
}

func (a *app) importPaths(paths []string) {
	if len(paths) == 0 {
		return
	}
	apply := func(files []track, hadReadError bool) {
		if a.quit {
			return
		}
		a.sPending.Set(max(0, a.sPending.Get()-1))
		switch {
		case len(files) == 0:
			if hadReadError {
				a.sNote.Set("无法读取文件或文件夹")
			} else {
				a.sNote.Set("未找到支持的音频")
			}
		case a.appendTracks(files):
			if hadReadError {
				a.sNote.Set("已添加，部分项目无法读取")
			} else {
				a.sNote.Set("")
			}
			a.refresh()
		default:
			a.sNote.Set("无法添加音频")
		}
	}
	a.sPending.Set(a.sPending.Get() + 1)
	if a.win == nil {
		apply(scanSelection(paths))
		return
	}
	go func() {
		files, hadReadError := scanSelection(paths)
		mygo.RunOnMain(func() { apply(files, hadReadError) })
	}()
}

// --- drag ---

type windowDrag struct {
	active bool
	startX int
	startY int
	pressX int
	pressY int
}

// dragHandler moves the window with the pointer. Event coordinates are
// relative to the window, which itself moves while dragging, so every step
// is first converted to screen coordinates (current window origin + event)
// and the displacement is measured against the press position. Comparing
// window-relative coordinates directly would feed the window's own motion
// back into the next step and make it jitter.
func (a *app) dragHandler() func(ui.PointerEvent) {
	var d windowDrag
	return func(e ui.PointerEvent) {
		if e.Button != 0 || a.win == nil {
			return
		}
		switch e.Kind {
		case ui.PointerPress:
			x, y := a.win.Position()
			d = windowDrag{
				active: true, startX: x, startY: y,
				pressX: x + int(math.Round(float64(e.Window.X))),
				pressY: y + int(math.Round(float64(e.Window.Y))),
			}
		case ui.PointerMove, ui.PointerRelease:
			if !d.active {
				return
			}
			wx, wy := a.win.Position()
			curX := wx + int(math.Round(float64(e.Window.X)))
			curY := wy + int(math.Round(float64(e.Window.Y)))
			a.win.SetPosition(d.startX+curX-d.pressX, d.startY+curY-d.pressY)
			if e.Kind == ui.PointerRelease {
				d.active = false
				a.snapAfterDrag()
			}
		case ui.PointerCancel:
			d.active = false
		}
	}
}
