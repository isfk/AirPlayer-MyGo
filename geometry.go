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

// disp is one display: its full bounds and its work area, in top-left
// screen coordinates.
type disp struct {
	area, bounds rect
}

// displayList returns every display. Outside a real window (tests) it answers
// a synthetic display so view logic that consults the screen never blocks on
// the app loop.
func (a *app) displayList() []disp {
	if a.win == nil {
		return []disp{{rect{0, 33, 1405, 923}, rect{0, 0, 1470, 956}}}
	}
	var out []disp
	for _, d := range mygo.Screen.Displays() {
		out = append(out, disp{fromMygo(d.WorkArea), fromMygo(d.Bounds)})
	}
	return out
}

// displayFor returns the display that holds the largest part of the frame,
// as AppKit's screen does.
func (a *app) displayFor(frame rect) disp {
	displays := a.displayList()
	best := -1
	var bestD disp
	for _, d := range displays {
		area := d.area
		ix := max(0, min(frame.right(), area.right())-max(frame.x, area.x))
		iy := max(0, min(frame.bottom(), area.bottom())-max(frame.y, area.y))
		if overlap := ix * iy; overlap > best {
			best = overlap
			bestD = d
		}
	}
	if best >= 0 {
		return bestD
	}
	if len(displays) > 0 {
		return displays[0]
	}
	return disp{rect{0, 33, 1405, 923}, rect{0, 0, 1470, 956}}
}

// snapTarget mirrors CornerSnap.target in top-left screen coordinates. The
// corner is measured against the work area, but proximity also counts when
// the window is pushed against the physical display edge: a window dragged
// hard into a screen corner ends up under the menu bar or the Dock strip,
// more than 32 points from the work area's corner.
func snapTarget(frame rect, d disp) (int, int, bool) {
	area, bounds := d.area, d.bounds
	if area.w <= 0 || area.h <= 0 {
		return 0, 0, false
	}
	axis := func(low, high, start, end, bStart, bEnd, size int) (int, bool) {
		a := absInt(low - start)
		b := absInt(high - end)
		near := min(a, b) <= 32 || absInt(low-bStart) <= 32 || absInt(high-bEnd) <= 32
		if !near {
			return 0, false
		}
		room := (end - start) - size
		margin := min(cornerInset, max(0, room/2))
		if a <= b || room < 0 {
			return start + margin, true
		}
		return start + room - margin, true
	}
	x, okX := axis(frame.x, frame.right(), area.x, area.right(), bounds.x, bounds.right(), frame.w)
	y, okY := axis(frame.y, frame.bottom(), area.y, area.bottom(), bounds.y, bounds.bottom(), frame.h)
	if !okX || !okY {
		return 0, 0, false
	}
	if frame.h > area.h {
		y = area.bottom() - frame.h
	}
	return x, y, true
}

func anchoredBelow(frame rect, d disp) bool {
	tx, ty, ok := snapTarget(frame, d)
	return ok && tx == frame.x && ty == frame.y && d.area.bottom()-frame.bottom() <= cornerInset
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
	d := a.displayFor(frame)
	if tx, ty, ok := snapTarget(frame, d); ok && (tx != x || ty != y) {
		a.win.SetPosition(tx, ty)
	}
}
