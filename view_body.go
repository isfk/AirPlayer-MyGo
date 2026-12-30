package main

import (
	"math"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) viewBody() {
	ui.Show(func() bool {
		return a.animExtra.Get() > 0.5 && a.sShownSection.Get() != sectionNone && a.animMini.Get() < 1
	}, func() {
		ui.Box().Style(
			s.Position(s.Absolute), s.Left(12),
			s.Top(106),
			s.Width(windowWidth-24),
			s.Height(func() float32 { return float32(a.sBodyH.Get() - 10) }),
			s.Opacity(func() float32 { return 1 - a.animMini.Get() }),
		).Children(func() {
			ui.Show(func() bool { return a.sShownSection.Get() == sectionPlaylist }, func() {
				a.viewPlaylist()
			})
			ui.Show(func() bool { return a.sShownSection.Get() == sectionLyrics }, func() {
				a.viewLyrics()
			})
			ui.Show(func() bool { return a.sShownSection.Get() == sectionEqualizer }, func() {
				a.viewEqualizer()
			})
			ui.Show(func() bool { return a.sShownSection.Get() == sectionSettings }, func() {
				a.viewSettings()
			})
		})
	})
}

func (a *app) viewPlaylist() {
	// The scroll area is 6 points wider on each side than the body.
	ui.Box().Style(
		s.Position(s.Absolute), s.Left(-6), s.Top(0),
		s.Width(windowWidth-24+12),
		s.Height(s.Fill),
	).Children(func() {
		ui.Show(func() bool { return len(a.sQueue.Get()) == 0 }, func() {
			ui.Text("列表为空，拖入音频或点按 + 添加。").Style(
				s.Position(s.Absolute), s.Left(6), s.Top(4), s.Width(344),
				s.FontSize(15), s.TextColor(white), s.FixedLineHeight(24),
			)
		}, func() {
			indices := ui.NewMemoFunc(func() []int {
				q := a.sQueue.Get()
				out := make([]int, len(q))
				for i := range out {
					out[i] = i
				}
				return out
			}, slices.Equal[[]int])
			var list *ui.ListElement[int, int]
			le := ui.List(indices.Get, func(i int) int { return i }, func(i int, _ ui.ListRow) {
				a.playlistRow(list, i)
			}).RowHeight(31).Label("播放列表").Style(s.Width(s.Fill), s.Height(s.Fill)).
				// The rows paint their own highlight; the list's built-in
				// selection fill would cover them with a light block when
				// the window is active.
				SelectionColor(s.Transparent).
				Select(a.sRowSel).OnActivate(func(i int) { a.playTrackAt(i) })
			le.Tooltip("双击播放")
			list = le
			ui.Watch(func() int { return a.rowScrollKey() }, func(_ int, _ int) {
				if list != nil {
					idx := a.sIndex.Get()
					if idx >= 0 && idx < len(a.sQueue.Get()) {
						list.ScrollTo(idx, 0, ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseInOut})
					}
				}
			})
		})
	})
}

func (a *app) rowScrollKey() int {
	return a.sIndex.Get()*4096 + a.sRowFlip.Get()
}

func (a *app) playlistRow(list *ui.ListElement[int, int], i int) {
	row := i
	el := ui.Box().Style(
		s.Width(s.Fill), s.Height(31), s.Position(s.Relative),
		s.Cursor(s.CursorPointer),
	)
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		q := a.sQueue.Get()
		if row >= len(q) {
			return
		}
		sel := a.sRowSel.Get()
		if row == a.sIndex.Get() {
			p.Fill(ui.Rect{X: 3, Y: 1, W: max(0, r.W-6), H: r.H - 2}, rowAccent, 6)
		}
		if row == sel {
			p.Fill(ui.Rect{X: 3, Y: 1, W: max(0, r.W-6), H: r.H - 2}, rowSelect, 6)
		}
	})
	ui.Effect(func() {
		a.sIndex.Get()
		a.sRowSel.Get()
		el.Repaint()
	})
	el.Children(func() {
		ui.Text(func() string {
			if row == a.sIndex.Get() {
				return "●"
			}
			n := row + 1
			digits := len(itoa(len(a.sQueue.Get())))
			width := max(2, max(4, digits))
			_ = width
			s := itoa(n)
			for len(s) < 2 {
				s = "0" + s
			}
			return s
		}).Style(
			s.Position(s.Absolute), s.Left(0), s.Top(7), s.Width(44), s.Height(18),
			s.FontSize(12), s.TextAlign(s.Center), s.SingleLine(true),
			s.TextColor(func() s.Color {
				if row == a.sIndex.Get() {
					return accent
				}
				return secondary
			}),
		)
		ui.Text(func() string {
			q := a.sQueue.Get()
			if row < 0 || row >= len(q) {
				return ""
			}
			return filepath.Base(q[row].path)
		}).TruncateMiddle().Style(
			s.Position(s.Absolute), s.Left(52), s.Top(6),
			s.Width(windowWidth-24+12-52-8), s.Height(19),
			s.FontSize(13), s.SingleLine(true), s.Ellipsis("…"),
			s.TextColor(func() s.Color {
				if row == a.sIndex.Get() {
					return accent
				}
				return white
			}),
		)
	})
}

var lrcStrip = regexp.MustCompile(`\[\d+:\d{2}(?:[.:]\d+)?\]`)

func (a *app) viewLyrics() {
	ui.Show(func() bool {
		a.sLyricRev.Get()
		return lyricTimed(a.lines)
	}, func() {
		ui.DynamicOn(func() int { return a.sLyricRev.Get() }, func(_ int) {
			rows := a.lyricRows
			lines := a.lines
			if len(rows) == 0 {
				return
			}
			inset := float32((lyricViewH + 1) / 2)
			ui.Box().Style(
				s.Position(s.Absolute), s.Left(0), s.Top(0),
				s.Width(windowWidth-24), s.Height(s.Fill),
				s.Overflow(s.Clip),
			).Children(func() {
				for _, row := range rows {
					row := row
					ui.Text(row.text).Style(
						s.Position(s.Absolute), s.Left(lyricPadX),
						s.Top(func() float32 {
							return inset + row.top + lyricPadTop - a.animLyric.Get()
						}),
						s.Width(lyricViewW-lyricPadX*2),
						s.Height(row.height),
						s.FontSize(lyricFontSize), s.FixedLineHeight(lyricLineH),
						s.TextColor(func() s.Color {
							if a.activeLyricIndexAt(a.sElapsed.Get()) == row.idx {
								return accent
							}
							return secondary
						}),
						s.Opacity(func() float32 {
							// Keep rows that stray far outside the viewport cheap.
							top := inset + row.top - a.animLyric.Get()
							if top > float32(lyricViewH)+lyricLineH || top+row.height < -lyricLineH {
								return 0
							}
							return 1
						}),
					)
				}
			})
			_ = lines
		})
	}, func() {
		a.viewPlainText(func() string {
			if len(a.sQueue.Get()) == 0 {
				return "尚未选择歌曲。"
			}
			text := strings.TrimSpace(lrcStrip.ReplaceAllString(a.sLyric.Get(), ""))
			if text == "" {
				return "未找到歌词。请将同名 UTF-8 格式的 .lrc 或 .txt 文件放在音频旁。"
			}
			return text
		})
	})
}

func (a *app) viewEqualizer() {
	a.viewPlainText(func() string { return "当前播放器不支持均衡器。" })
}

func (a *app) viewPlainText(text func() string) {
	ui.Box().Style(
		s.Position(s.Absolute), s.Left(0), s.Top(0),
		s.Width(windowWidth-24), s.Height(s.Fill),
		s.Overflow(s.Clip),
	).Children(func() {
		ui.Text(text).Style(
			s.Position(s.Absolute), s.Left(lyricPadX), s.Top(lyricPadTop),
			s.Width(lyricViewW-lyricPadX*2),
			s.FontSize(lyricFontSize), s.FixedLineHeight(lyricLineH), s.TextColor(white),
		)
	})
}

// viewSettings shows the transparency and blur sliders.
func (a *app) viewSettings() {
	row := func(label string, top float32, sig *ui.Signal[float64]) {
		ui.Text(label).Style(
			s.Position(s.Absolute), s.Left(6), s.Top(top+3),
			s.Width(62), s.Height(18), s.FontSize(12), s.TextColor(secondary),
			s.SingleLine(true),
		)
		var dragging bool
		var el ui.Element
		rail := ui.Box().Style(
			s.Position(s.Absolute), s.Left(76), s.Top(top),
			s.Width(210), s.Height(22), s.Cursor(s.CursorPointer),
		).Label(label)
		setAt := func(x, w float32) {
			if w <= 8 {
				return
			}
			sig.Set(float64(clampf((x-4)/(w-8), 0, 1)))
		}
		rail.OnPointer(func(e ui.PointerEvent) {
			w := rail.Bounds().W
			switch e.Kind {
			case ui.PointerPress:
				if e.Button == 0 {
					dragging = true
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
					saveGlassSettings(a)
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
			mid := r.Y + r.H/2
			p.Fill(ui.Rect{X: r.X, Y: mid - trackH/2, W: r.W, H: trackH}, trackFill, 1.5)
			knobX := r.X + knobR + (r.W-2*knobR)*float32(sig.Get())
			p.Fill(ui.Rect{X: r.X, Y: mid - trackH/2, W: max(0, knobX-r.X), H: trackH}, accent, 1.5)
			p.Fill(ui.Rect{X: knobX - knobR, Y: mid - knobR, W: 2 * knobR, H: 2 * knobR}, white, knobR)
		})
		ui.Effect(func() {
			sig.Get()
			el.Repaint()
		})
		ui.Text(func() string {
			return itoa(int(math.Round(sig.Get()*100))) + "%"
		}).Style(
			s.Position(s.Absolute), s.Left(294), s.Top(top+3),
			s.Width(56), s.Height(18), s.FontSize(12), s.TextColor(white),
			s.SingleLine(true), s.TextAlign(s.End),
		)
	}
	row("透明度", 18, a.sGlassOpacity)
	row("模糊", 60, a.sGlassBlur)
}
