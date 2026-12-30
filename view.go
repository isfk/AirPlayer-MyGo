package main

import (
	"math"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	accent     = s.Hex("#A8D4F7")
	accentDark = s.Hex("#1C1C1C")
	secondary  = s.RGBA(255, 255, 255, 0.78)
	rim        = s.RGBA(255, 255, 255, 0.2)
	white      = s.Hex("#FFFFFF")
	trackFill  = s.RGBA(255, 255, 255, 0.23)
	rowAccent  = s.RGBA(168, 212, 247, 0.12)
	rowSelect  = s.RGBA(255, 255, 255, 0.16)
)

type box struct{ x, y, w, h float32 }

func lerp(a, b, t float32) float32 { return a + (b-a)*t }

func lerpBox(a, b box, tx, ty, tw, th float32) box {
	return box{lerp(a.x, b.x, tx), lerp(a.y, b.y, ty), lerp(a.w, b.w, tw), lerp(a.h, b.h, th)}
}

type barGeom struct {
	p, rowH, detail, slide, rise, reveal, controls, lyricProg, offset float32
	cover, name, back, play, forward, pin, close                      box
	lyric                                                             box
	hasLyric                                                          bool
}

func (a *app) geom() barGeom {
	g := barGeom{p: a.animMini.Get(), reveal: a.animReveal.Get()}
	p := g.p
	g.rowH = compactHeight - 46*p
	g.detail = clampf(1-p/detailFadeEnd, 0, 1)
	g.slide = clampf((p-detailFadeEnd)/(0.6-detailFadeEnd), 0, 1)
	g.rise = clampf((p-0.6)/0.4, 0, 1)
	g.controls = max(0, g.reveal)
	g.lyricProg = clampf(-g.reveal/0.6, 0, 1)
	g.cover = lerpBox(box{11, 10, 42, 42}, box{9, 9, 38, 38}, g.slide, p, p, p)
	g.name = lerpBox(box{61, 12, 165, 19}, box{55, 18, 105, 20}, g.slide, p, g.slide, p)
	g.back = lerpBox(box{229, 17, 28, 28}, box{164, 14, 28, 28}, g.slide, p, g.slide, p)
	g.play = lerpBox(box{260, 15, 32, 32}, box{195, 12, 32, 32}, g.slide, p, g.slide, p)
	g.forward = lerpBox(box{295, 17, 28, 28}, box{230, 14, 28, 28}, g.slide, p, g.slide, p)
	g.pin = lerpBox(box{356, 21, 26, 20}, box{330, 18, 26, 20}, g.slide, p, g.slide, p)
	g.close = lerpBox(box{356, 77, 26, 20}, box{356, 18, 26, 20}, g.slide, p, g.slide, p)
	g.offset = (windowWidth - g.back.x) * (1 - g.reveal)
	for _, b := range []*box{&g.back, &g.play, &g.forward, &g.pin, &g.close} {
		b.x += g.offset
	}
	if p == 1 || g.offset > 0 {
		right := min(float32(windowWidth-10), g.back.x-4)
		g.name.w = max(0, right-g.name.x)
	}
	if p == 1 && a.miniIdx >= 0 && g.lyricProg > 0 {
		right := g.name.x + g.name.w
		g.name.w -= max(0, g.name.w-150) * g.lyricProg
		left := min(right, g.name.x+g.name.w+10*g.lyricProg)
		g.lyric = box{left, g.name.y + g.name.h/2 - 22, right - left, 44}
		g.hasLyric = true
	}
	return g
}

func absBox(b func() box) []s.Attr {
	return []s.Attr{
		s.Position(s.Absolute),
		s.Left(func() float32 { return b().x }),
		s.Top(func() float32 { return b().y }),
		s.Width(func() float32 { return b().w }),
		s.Height(func() float32 { return b().h }),
	}
}

// revealTargetValue computes where the mini controls sit: fully revealed
// while hovered or in compact mode, and slid away behind the lyric lane
// otherwise.
func (a *app) revealTargetValue() float32 {
	if !a.sMini.Get() {
		return 1
	}
	idx := a.sMiniIdx.Get()
	if a.sHover.Get() {
		return 1
	}
	if idx >= 0 {
		return lyricEnd
	}
	return 0
}

// currentHeight is the animated window height: the compact bar folds to the
// mini bar while an open body expands beneath it.
func (a *app) currentHeight() float32 {
	mini := a.animMini.Get()
	extra := a.animExtra.Get()
	return compactHeight - 46*mini + extra*(1-mini)
}

// applyHeight resizes the window to h, keeping a bottom-anchored window's
// bottom edge fixed and holding the top edge otherwise.
func (a *app) applyHeight(h int) {
	if a.win == nil {
		a.sWinH.Set(h)
		a.lastWinH = h
		return
	}
	f := a.frame()
	if f.h == h {
		if a.sWinH.Peek() != h {
			a.sWinH.Set(h)
		}
		a.lastWinH = h
		return
	}
	d := a.displayFor(f)
	area := d.area
	bottom := anchoredBelow(f, d)
	ny := f.y
	if bottom {
		ny = f.y + f.h - h
	}
	if ny < area.y {
		ny = area.y
	}
	if ny+h > area.bottom() {
		ny = area.bottom() - h
	}
	a.win.SetBounds(mygo.Rectangle{X: f.x, Y: ny, Width: windowWidth, Height: h})
	a.sWinH.Set(h)
	a.lastWinH = h
}

func (a *app) view() {
	// Tooltips follow the dark glass: a small dark bubble instead of the
	// light theme's white box.
	ui.Current().SetTooltipStyle(s.Of(
		s.Radius(5),
		s.Background(s.RGBA(14, 24, 36, 0.96)),
		s.TextColor(white),
		s.FontSize(11),
		s.FontWeight(s.Regular),
		s.PaddingX(6), s.PaddingY(2),
		s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.22)),
	))
	// The window is always transparent: the shell below draws its own glass,
	// and the theme's opaque root would show as a white backing behind the
	// rounded corners and whenever the glass alpha is lowered.
	ui.Current().Root().Style(s.Background(s.Transparent))
	anim := func(d time.Duration) ui.Animation {
		return ui.Animation{Duration: d, Ease: ui.EaseInOut}
	}
	a.animMini = ui.AnimateTo(func() float32 {
		if a.sMini.Get() {
			return 1
		}
		return 0
	}, anim(200*time.Millisecond))
	a.animExtra = ui.AnimateTo(func() float32 {
		if a.sSection.Get() != sectionNone {
			return float32(a.sBodyH.Get())
		}
		return 0
	}, anim(180*time.Millisecond))
	a.animReveal = ui.AnimateTo(a.revealTargetValue, anim(160*time.Millisecond))
	a.animLyric = ui.AnimateTo(func() float32 {
		a.sLyricRev.Get()
		idx := a.activeLyricIndexAt(a.sElapsed.Get())
		return a.lyricScrollTarget(idx)
	}, anim(220*time.Millisecond))
	a.animMiniPos = ui.AnimateTo(func() float32 {
		if idx := a.sMiniIdx.Get(); idx >= 0 {
			return float32(idx)
		}
		return a.cueLast
	}, anim(300*time.Millisecond))

	root := ui.Column().Style(
		s.Width(windowWidth),
		s.Height(func() float32 { return a.currentHeight() }),
		s.Position(s.Relative),
		s.Overflow(s.Clip),
		s.Radius(13),
		s.Dynamic(func() s.Attr {
			o := float32(a.sGlassOpacity.Get())
			if o <= 0 {
				return s.Background(s.Transparent)
			}
			return ui.GradientFill(ui.LinearGradient{
				Angle: 180,
				From:  s.RGBA(16, 32, 51, o),
				To:    s.RGBA(75, 93, 115, o*0.94),
			})
		}),
		s.BorderWidth(1),
		s.BorderColor(rim),
	)
	root.OnPointer(a.dragHandler())
	root.OnHover(func(in bool) { a.setHover(in) })
	root.Children(func() {
		ui.Effect(func() {
			h := int(math.Round(float64(a.currentHeight())))
			a.applyHeight(h)
		})
		ui.Effect(func() {
			a.animExtra.Get()
			if a.sSection.Get() == sectionNone && a.animExtra.Get() < 0.5 && a.sShownSection.Peek() != sectionNone {
				a.sShownSection.Set(sectionNone)
			}
		})
		ui.Effect(func() {
			if a.sMini.Get() && a.animMini.Get() >= 0.999 {
				a.refreshMiniLine()
			}
		})
		ui.Effect(func() {
			a.sGlassBlur.Get()
			a.applyNativeBlur(a.sGlassBlur.Peek())
		})
		a.viewMiniTint()
		a.viewBar()
		a.viewBody()
	})
}

// viewMiniTint draws the translucent playback progress wash shown in mini mode.
func (a *app) viewMiniTint() {
	ui.Show(func() bool {
		return a.animMini.Get() > 0 && a.playFraction() > 0
	}, func() {
		ui.Box().Style(
			s.Position(s.Absolute), s.Left(0), s.Top(0),
			s.Width(func() float32 { return windowWidth * a.playFraction() }),
			s.Height(func() float32 { return a.currentHeight() }),
			s.Background(func() s.Color { return s.RGBA(168, 212, 247, 0.18*a.animMini.Get()) }),
		)
	})
}

func (a *app) playFraction() float32 {
	d := a.sDuration.Get()
	if d <= 0 {
		return 0
	}
	e := a.sElapsed.Get()
	return clampf(float32(e)/float32(d), 0, 1)
}

func (a *app) viewBar() {
	bar := ui.Box().Style(
		s.Position(s.Absolute), s.Left(0), s.Top(0),
		s.Width(windowWidth),
		s.Height(func() float32 { return a.geom().rowH }),
	)
	bar.Children(func() {
		a.viewCover()
		// The mini bar is only 56 tall: in-window tooltips would cover its
		// controls, so the shared controls are built without any there.
		ui.DynamicOn(func() bool { return a.sMini.Get() }, func(mini bool) {
			a.viewLabels(mini)
			a.viewTransportControls(mini)
			a.viewSharedControls(mini)
		})
		a.viewDetails()
		a.viewMiniLyric()
	})
}

func (a *app) viewCover() {
	boxFn := func() box { return a.geom().cover }
	ui.Box().Style(append(absBox(boxFn),
		s.Radius(6),
		s.Overflow(s.Clip),
		s.Background(s.RGBA(255, 255, 255, 0.1)),
		s.Align(s.Center), s.Justify(s.Center),
	)...).Children(func() {
		ui.Show(func() bool { return a.sArt.Get() != nil }, func() {
			ui.Image(func() ui.ImageSource {
				if b := a.sArt.Get(); b != nil {
					return b
				}
				return iconNote
			}).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
		}, func() {
			ui.Icon(iconNote).Style(s.Width(18), s.Height(18), s.TextColor(secondary))
		})
	})
}

func (a *app) viewLabels(mini bool) {
	// Track title.
	title := ui.Text(func() string { return a.title() }).Style(
		s.Position(s.Absolute),
		s.Left(func() float32 { return a.geom().name.x }),
		s.Top(func() float32 { return a.geom().name.y }),
		s.Width(func() float32 { return a.geom().name.w }),
		s.Height(func() float32 { return a.geom().name.h }),
		s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(white),
		s.SingleLine(true), s.Ellipsis("…"),
	)
	if !mini {
		title.Tooltip(func() string { return a.title() })
	}
	// Status line.
	ui.Text(func() string { return a.statusText() }).Style(
		s.Position(s.Absolute),
		s.Left(61),
		s.Top(func() float32 { return a.geom().rowH - 67 }),
		s.Width(func() float32 { return min(float32(165), max(float32(60), a.geom().name.w)) }),
		s.Height(16),
		s.FontSize(11), s.TextColor(secondary),
		s.SingleLine(true), s.Ellipsis("…"),
		s.Opacity(func() float32 { return a.geom().detail }),
	)
	// Elapsed and duration clocks.
	ui.Text(func() string {
		return clock(a.sElapsed.Get().Seconds())
	}).Style(
		s.Position(s.Absolute), s.Left(10),
		s.Top(func() float32 { return a.geom().rowH - 45 }),
		s.Width(47), s.Height(16), s.FontSize(11), s.TextColor(secondary),
		s.SingleLine(true),
		s.Opacity(func() float32 { return a.geom().detail }),
	)
	ui.Text(func() string { return clock(a.sDuration.Get().Seconds()) }).Style(
		s.Position(s.Absolute), s.Left(335),
		s.Top(func() float32 { return a.geom().rowH - 45 }),
		s.Width(47), s.Height(16), s.FontSize(11), s.TextColor(secondary),
		s.SingleLine(true), s.TextAlign(s.End),
		s.Opacity(func() float32 { return a.geom().detail }),
	)
}

// viewDetails holds the compact-only controls that fade out first when the
// window folds into its mini form.
func (a *app) viewDetails() {
	ui.Show(func() bool { return a.geom().detail > 0 }, func() {
		// Progress rail.
		a.viewProgress()
		// Add button: macOS opens one panel that takes files and folders;
		// elsewhere the system dialog takes only one kind, so it opens a
		// small menu to choose.
		add := ui.Box().Style(
			s.Position(s.Absolute), s.Left(329),
			s.Top(func() float32 { return a.geom().rowH - 84 }),
			s.Width(26), s.Height(26), s.Radius(6),
			s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
			s.Opacity(func() float32 { return a.geom().detail }),
		).Tooltip("添加音频文件或文件夹").Label("添加音频文件或文件夹")
		if runtime.GOOS == "darwin" {
			add.OnClick(func() { a.pickFiles() })
		} else {
			add.Menu(func(m *ui.Menu) {
				m.Item("添加文件…").OnClick(func() { a.pickFilesDialog(false) })
				m.Item("添加文件夹…").OnClick(func() { a.pickFilesDialog(true) })
			})
		}
		add.Children(func() {
			ui.Icon(iconPlus).Style(s.Width(16), s.Height(16), s.TextColor(white))
		})
		// Minimize to tray.
		ui.Box().Style(
			s.Position(s.Absolute), s.Left(330),
			s.Top(func() float32 { return a.geom().rowH - 25 }),
			s.Width(26), s.Height(20), s.Radius(6),
			s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
			s.Opacity(func() float32 { return a.geom().detail }),
		).OnClick(func() { a.win.Hide() }).Tooltip("收起到菜单栏").Label("收起到菜单栏").Children(func() {
			ui.Icon(iconMinus).Style(s.Width(16), s.Height(16), s.TextColor(white))
		})
		// Section tabs.
		a.viewTabs()
		// Settings: transparency and blur.
		ui.Box().Style(
			s.Position(s.Absolute), s.Left(232),
			s.Top(func() float32 { return a.geom().rowH - 27 }),
			s.Width(26), s.Height(24), s.Radius(6),
			s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
			s.Opacity(func() float32 { return a.geom().detail }),
		).OnClick(func() { a.selectSection(sectionSettings) }).
			Tooltip("透明度与模糊").Label("透明度与模糊").Children(func() {
			ui.Icon(iconGear).Style(s.Width(16), s.Height(16), s.TextColor(func() s.Color {
				if a.sSection.Get() == sectionSettings {
					return accent
				}
				return secondary
			}))
		})
		// Volume.
		a.viewVolume()
	})
}

func (a *app) viewProgress() {
	var dragging bool
	var el ui.Element
	enabled := func() bool { return a.sDuration.Get() > 0 }
	fractionAt := func(x, w float32) float64 {
		if w <= 8 {
			return 0
		}
		return float64(clampf((x-4)/(w-8), 0, 1))
	}
	rail := ui.Box().Style(
		s.Position(s.Absolute), s.Left(57),
		s.Top(func() float32 { return a.geom().rowH - 49 }),
		s.Width(278), s.Height(22),
		s.Cursor(s.CursorPointer),
		s.Opacity(func() float32 { return a.geom().detail }),
	)
	rail.OnPointer(func(e ui.PointerEvent) {
		w := rail.Bounds().W
		if !enabled() || w <= 0 {
			return
		}
		switch e.Kind {
		case ui.PointerPress:
			if e.Button == 0 {
				dragging = true
				a.seekFraction(fractionAt(e.X, w))
			}
		case ui.PointerMove:
			if dragging {
				a.seekFraction(fractionAt(e.X, w))
			}
		case ui.PointerRelease:
			if dragging && e.Button == 0 {
				a.seekFraction(fractionAt(e.X, w))
				dragging = false
			}
		case ui.PointerCancel:
			dragging = false
		}
	})
	el = rail
	rail.Draw(func(p *ui.Painter, r ui.Rect) {
		if r.W <= 0 {
			return
		}
		const trackH = float32(3)
		const knobR = float32(4)
		top := r.Y + r.H/2 - trackH/2
		p.Fill(ui.Rect{X: r.X, Y: top, W: r.W, H: trackH}, trackFill, 1.5)
		if !enabled() {
			return
		}
		v := a.playFraction()
		knobX := r.X + knobR + (r.W-2*knobR)*v
		p.Fill(ui.Rect{X: r.X, Y: top, W: max(0, knobX-r.X), H: trackH}, accent, 1.5)
		p.Fill(ui.Rect{X: knobX - knobR, Y: r.Y + r.H/2 - knobR, W: 2 * knobR, H: 2 * knobR}, white, knobR)
	})
	ui.Effect(func() {
		a.sElapsed.Get()
		a.sDuration.Get()
		el.Repaint()
	})
}

// viewTransportControls draws back, play and forward; they slide and follow
// the reveal state in mini mode.
func (a *app) viewTransportControls(mini bool) {
	backBox := func() box { return a.geom().back }
	back := ui.Box().Style(append(absBox(backBox),
		s.Radius(6), s.Align(s.Center), s.Justify(s.Center),
		s.Cursor(s.CursorPointer),
		s.Opacity(func() float32 {
			c := a.geom().controls
			if !a.hasPrev() {
				return c * 0.4
			}
			return c
		}),
	)...).OnClick(func() {
		if a.hasPrev() {
			a.sNote.Set("")
			a.previous()
			a.refresh()
		}
	}).Label("上一首").Children(func() {
		ui.Icon(iconBack).Style(s.Width(16), s.Height(16), s.TextColor(white))
	})
	if !mini {
		back.Tooltip("上一首")
	}

	playBox := func() box { return a.geom().play }
	play := ui.Box().Style(append(absBox(playBox),
		s.Radius(16), s.Align(s.Center), s.Justify(s.Center),
		s.Cursor(s.CursorPointer),
		s.Background(func() s.Color {
			if len(a.sQueue.Get()) == 0 {
				return s.RGBA(168, 212, 247, 0.45)
			}
			return accent
		}),
		s.Opacity(func() float32 { return a.geom().controls }),
	)...).OnClick(func() {
		if len(a.queue) == 0 {
			return
		}
		a.sNote.Set("")
		a.toggle()
		a.refresh()
	}).Label(func() string {
		if a.sState.Get() == stPlaying {
			return "暂停"
		}
		return "播放"
	}).Children(func() {
		ui.Icon(func() *ui.SVG {
			if a.sState.Get() == stPlaying {
				return iconPause
			}
			return iconPlay
		}).Style(s.Width(18), s.Height(18), s.TextColor(accentDark))
	})
	if !mini {
		play.Tooltip(func() string {
			if a.sState.Peek() == stPlaying {
				return "暂停"
			}
			return "播放"
		})
	}

	forwardBox := func() box { return a.geom().forward }
	forward := ui.Box().Style(append(absBox(forwardBox),
		s.Radius(6), s.Align(s.Center), s.Justify(s.Center),
		s.Cursor(s.CursorPointer),
		s.Opacity(func() float32 {
			c := a.geom().controls
			if !a.hasNext() {
				return c * 0.4
			}
			return c
		}),
	)...).OnClick(func() {
		if a.hasNext() {
			a.sNote.Set("")
			a.next()
			a.refresh()
		}
	}).Label("下一首").Children(func() {
		ui.Icon(iconForward).Style(s.Width(16), s.Height(16), s.TextColor(white))
	})
	if !mini {
		forward.Tooltip("下一首")
	}
}

// viewSharedControls draws controls shared between compact and mini bars:
// pin, close, play mode and the mini toggle.
func (a *app) viewSharedControls(mini bool) {
	// Pin.
	pin := ui.Box().Style(append(absBox(func() box { return a.geom().pin }),
		s.Radius(6), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
		s.Opacity(func() float32 { return a.geom().controls }),
	)...).OnClick(func() { a.togglePin() }).Label(func() string {
		if a.sPinned.Get() {
			return "取消窗口置顶"
		}
		return "窗口置顶"
	}).Children(func() {
		ui.Icon(func() *ui.SVG {
			if a.sPinned.Get() {
				return iconPinFill
			}
			return iconPin
		}).Style(s.Width(16), s.Height(16), s.TextColor(func() s.Color {
			if a.sPinned.Get() {
				return accent
			}
			return white
		}))
	})
	if !mini {
		pin.Tooltip(func() string {
			if a.sPinned.Peek() {
				return "取消窗口置顶"
			}
			return "窗口置顶"
		})
	}

	// Quit.
	quitBtn := ui.Box().Style(append(absBox(func() box { return a.geom().close }),
		s.Radius(6), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
		s.Opacity(func() float32 { return a.geom().controls }),
	)...).OnClick(func() { mygo.App.Quit() }).Label("退出 AirPlayer").Children(func() {
		ui.Icon(iconClose).Style(s.Width(16), s.Height(16), s.TextColor(white))
	})
	if !mini {
		quitBtn.Tooltip("退出 AirPlayer")
	}

	// Play mode.
	modeBox := func() box {
		g := a.geom()
		w := 44 - 9*g.slide
		return box{144 + 115*g.slide + g.offset, g.rowH - 3 - 11*g.rise - (24 + 4*g.rise), w, 24 + 4*g.rise}
	}
	modeBtn := ui.Box().Style(append(absBox(modeBox),
		s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
		s.Opacity(func() float32 { return a.geom().controls }),
	)...).OnClick(func() { a.cycleMode() }).
		Label(func() string { return "播放模式：" + a.sMode.Get().label() }).
		Children(func() {
			ui.Icon(func() *ui.SVG {
				switch a.sMode.Get() {
				case modeSequential:
					return iconSeq
				case modeLoop:
					return iconRepeat
				case modeRepeatOne:
					return iconRepOne
				default:
					return iconShuffle
				}
			}).Style(s.Width(16), s.Height(16), s.TextColor(secondary))
		})
	if !mini {
		modeBtn.Tooltip(func() string { return "播放模式：" + a.sMode.Peek().label() })
	}

	// Mini toggle.
	miniBox := func() box {
		g := a.geom()
		m := modeBox()
		w := 44 - 9*g.slide
		return box{m.x + w, m.y, w, m.h}
	}
	miniBtn := ui.Box().Style(append(absBox(miniBox),
		s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
		s.Opacity(func() float32 { return a.geom().controls }),
	)...).OnClick(func() { a.toggleMini() }).
		Label(func() string {
			if a.sMini.Get() {
				return "返回常规模式"
			}
			return "迷你模式"
		}).Children(func() {
		ui.Icon(func() *ui.SVG {
			if a.sMini.Get() {
				return iconMiniOn
			}
			return iconMiniOff
		}).Style(s.Width(16), s.Height(16), s.TextColor(secondary))
	})
	if !mini {
		miniBtn.Tooltip(func() string {
			if a.sMini.Peek() {
				return "返回常规模式"
			}
			return "迷你模式"
		})
	}
}

func (a *app) viewTabs() {
	tabs := []struct {
		section sectionKind
		icon    *ui.SVG
		label   string
		x, w    float32
	}{
		{sectionPlaylist, iconPlaylist, "播放列表", 4, 52},
		{sectionLyrics, iconLyrics, "歌词", 56, 38},
		{sectionEqualizer, iconEQ, "均衡器", 94, 50},
	}
	for _, tab := range tabs {
		t := tab
		active := func() bool { return a.sSection.Get() == t.section }
		ui.Box().Style(
			s.Position(s.Absolute), s.Left(t.x),
			s.Top(func() float32 { return a.geom().rowH - 27 }),
			s.Width(t.w), s.Height(24),
			s.Cursor(s.CursorPointer),
			s.Opacity(func() float32 { return a.geom().detail }),
		).OnClick(func() { a.selectSection(t.section) }).Tooltip(t.label).Label(t.label).
			Expanded(func() bool { return active() }).
			Children(func() {
				ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(t.w), s.Height(24), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Icon(t.icon).Style(s.Width(16), s.Height(16), s.TextColor(func() s.Color {
						if active() {
							return accent
						}
						return secondary
					}))
				})
			})
	}
}

func (a *app) viewVolume() {
	ui.Icon(iconSpeaker).Style(
		s.Position(s.Absolute), s.Left(260),
		s.Top(func() float32 { return a.geom().rowH - 24 }),
		s.Width(16), s.Height(16), s.TextColor(secondary),
		s.Opacity(func() float32 { return a.geom().detail }),
	)
	var dragging bool
	var el ui.Element
	vol := ui.Box().Style(
		s.Position(s.Absolute), s.Left(281),
		s.Top(func() float32 { return a.geom().rowH - 26 }),
		s.Width(45), s.Height(22), s.Cursor(s.CursorPointer),
		s.Opacity(func() float32 { return a.geom().detail }),
	)
	setAt := func(x, w float32) {
		if w <= 8 {
			return
		}
		v := float64(clampf((x-4)/(w-8), 0, 1))
		a.sVolume.Set(v)
		a.volume = v
		a.engine.setVolume(v)
	}
	hideBubbleAfter := a.hideVolBubbleAfter
	vol.OnPointer(func(e ui.PointerEvent) {
		w := vol.Bounds().W
		switch e.Kind {
		case ui.PointerPress:
			if e.Button == 0 {
				dragging = true
				a.volHideGen++
				a.sVolBubble.Set(true)
				setAt(e.X, w)
			}
		case ui.PointerMove:
			if dragging {
				setAt(e.X, w)
			}
		case ui.PointerRelease:
			if dragging && e.Button == 0 {
				setAt(e.X, w)
				dragging = false
				hideBubbleAfter(650 * time.Millisecond)
			}
		case ui.PointerCancel:
			dragging = false
			hideBubbleAfter(650 * time.Millisecond)
		}
	})
	el = vol
	vol.Draw(func(p *ui.Painter, r ui.Rect) {
		if r.W <= 0 {
			return
		}
		const trackH = float32(3)
		const knobR = float32(4)
		top := r.Y + r.H/2 - trackH/2
		p.Fill(ui.Rect{X: r.X, Y: top, W: r.W, H: trackH}, trackFill, 1.5)
		v := float32(a.sVolume.Get())
		knobX := r.X + knobR + (r.W-2*knobR)*v
		p.Fill(ui.Rect{X: r.X, Y: top, W: max(0, knobX-r.X), H: trackH}, accent, 1.5)
		p.Fill(ui.Rect{X: knobX - knobR, Y: r.Y + r.H/2 - knobR, W: 2 * knobR, H: 2 * knobR}, white, knobR)
	})
	ui.Effect(func() {
		a.sVolume.Get()
		el.Repaint()
	})
	// Volume readout shown while dragging the slider.
	ui.Show(func() bool { return a.sVolBubble.Get() }, func() {
		ui.Box().Style(
			s.Position(s.Absolute), s.Left(283),
			s.Top(func() float32 { return a.geom().rowH - 50 }),
			s.Width(40), s.Height(20), s.Radius(5),
			s.Background(s.RGBA(14, 24, 36, 0.95)),
			s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.22)),
			s.Align(s.Center), s.Justify(s.Center),
		).Children(func() {
			ui.Text(func() string {
				return itoa(int(math.Round(a.sVolume.Get()*100))) + "%"
			}).Style(s.FontSize(11), s.TextColor(white), s.SingleLine(true))
		})
	})
}

// viewMiniLyric draws the mini-mode scrolling lyric lane that takes the
// place of the revealed controls.
func (a *app) viewMiniLyric() {
	ui.Show(func() bool {
		g := a.geom()
		return g.hasLyric && g.lyricProg > 0
	}, func() {
		ui.Box().Style(
			s.Position(s.Absolute),
			s.Left(func() float32 { return a.geom().lyric.x }),
			s.Top(func() float32 { return a.geom().lyric.y }),
			s.Width(func() float32 { return a.geom().lyric.w }),
			s.Height(func() float32 { return a.geom().lyric.h }),
			s.Overflow(s.Clip),
			s.Opacity(func() float32 {
				g := a.geom()
				if !g.hasLyric {
					return 0
				}
				return g.lyricProg
			}),
		).Children(func() {
			ui.Dynamic(func() {
				a.sLyricRev.Get()
				lines := a.lines
				if !lyricTimed(lines) {
					return
				}
				for i, line := range lines {
					i, line := i, line
					ui.Text(line.text).Style(
						s.Position(s.Absolute), s.Left(0),
						s.Top(func() float32 {
							pos := a.animMiniPos.Get()
							return 14 + miniLyricPitch*(float32(i)-pos)
						}),
						s.Width(func() float32 { return a.geom().lyric.w }),
						s.Height(16),
						s.FontSize(11.5), s.FontWeight(s.Medium),
						s.SingleLine(true), s.Ellipsis("…"),
						s.TextColor(func() s.Color {
							off := a.animMiniPos.Get() - float32(i)
							if off < 0 {
								off = -off
							}
							return s.RGBA(255, 255, 255, 1-0.46*min(1, off))
						}),
						s.Opacity(func() float32 {
							pos := a.animMiniPos.Get()
							base := int(math.Floor(float64(pos)))
							lo, hi := base-1, base+1
							if pos > float32(base) {
								hi++
							}
							if i < lo || i > hi {
								return 0
							}
							return 1
						}),
					)
				}
			})
		})
	})
}

// hideVolBubbleAfter hides the volume readout after d unless another drag
// started in the meantime.
func (a *app) hideVolBubbleAfter(d time.Duration) {
	a.volHideGen++
	gen := a.volHideGen
	go func() {
		time.Sleep(d)
		finish := func() {
			if !a.quit && gen == a.volHideGen {
				a.sVolBubble.Set(false)
			}
		}
		if a.win == nil {
			finish()
			return
		}
		mygo.RunOnMain(finish)
	}()
}
