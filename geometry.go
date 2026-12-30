package main

import (
	"github.com/egoist/mygo"
)

type rect struct {
	x, y, w, h int
}

func (r rect) right() int  { return r.x + r.w }
func (r rect) bottom() int { return r.y + r.h }

func fromMygo(r mygo.Rectangle) rect {
	return rect{r.X, r.Y, r.Width, r.Height}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// displayWorkAreas returns the work area of every display. Outside a real
// window (tests) it answers a single synthetic display so view logic that
// consults the screen never blocks on the app loop.
func (a *app) displayWorkAreas() []rect {
	if a.win == nil {
		return []rect{{0, 0, 1470, 956}}
	}
	var out []rect
	for _, d := range mygo.Screen.Displays() {
		out = append(out, fromMygo(d.WorkArea))
	}
	return out
}

// workAreaFor returns the work area of the display that holds the largest
// part of the frame, as AppKit's screen does.
func (a *app) workAreaFor(frame rect) rect {
	displays := a.displayWorkAreas()
	best := -1
	var bestArea rect
	for _, area := range displays {
		ix := max(0, min(frame.right(), area.right())-max(frame.x, area.x))
		iy := max(0, min(frame.bottom(), area.bottom())-max(frame.y, area.y))
		if overlap := ix * iy; overlap > best {
			best = overlap
			bestArea = area
		}
	}
	if best >= 0 {
		return bestArea
	}
	if len(displays) > 0 {
		return displays[0]
	}
	return rect{0, 0, 1470, 956}
}

// snapTarget mirrors CornerSnap.target in top-left screen coordinates.
func snapTarget(frame, area rect) (int, int, bool) {
	if area.w <= 0 || area.h <= 0 {
		return 0, 0, false
	}
	axis := func(low, high, start, end, size int) (int, bool) {
		a := absInt(low - start)
		b := absInt(high - end)
		if min(a, b) > 32 {
			return 0, false
		}
		room := (end - start) - size
		margin := min(cornerInset, max(0, room/2))
		if a <= b || room < 0 {
			return start + margin, true
		}
		return start + room - margin, true
	}
	x, okX := axis(frame.x, frame.right(), area.x, area.right(), frame.w)
	y, okY := axis(frame.y, frame.bottom(), area.y, area.bottom(), frame.h)
	if !okX || !okY {
		return 0, 0, false
	}
	if frame.h > area.h {
		y = area.bottom() - frame.h
	}
	return x, y, true
}

func anchoredBelow(frame, area rect) bool {
	tx, ty, ok := snapTarget(frame, area)
	return ok && tx == frame.x && ty == frame.y && area.bottom()-frame.bottom() <= cornerInset
}

// snapAfterDrag pulls the window to the nearest screen corner when a drag
// ends close enough to one.
func (a *app) snapAfterDrag() {
	if a.win == nil {
		return
	}
	x, y := a.win.Position()
	w, h := a.win.Size()
	frame := rect{x, y, w, h}
	area := a.workAreaFor(frame)
	if tx, ty, ok := snapTarget(frame, area); ok && (tx != x || ty != y) {
		a.win.SetPosition(tx, ty)
	}
}
