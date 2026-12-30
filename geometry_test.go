package main

import "testing"

func TestCornerSnapGeometry(t *testing.T) {
	// Primary display: menu bar on top, Dock strip on the right.
	d := disp{area: rect{0, 33, 1405, 923}, bounds: rect{0, 0, 1470, 956}}

	// Bottom-right corner anchored mini window.
	frame := rect{1005, 892, 392, 56}
	if x, y, ok := snapTarget(frame, d); !ok || x != 1005 || y != 892 {
		t.Fatalf("snap = (%d,%d,%v)", x, y, ok)
	}
	if !anchoredBelow(frame, d) {
		t.Fatal("bottom-right window should be anchored below")
	}
	// Near the corner but outside the 32pt magnet.
	near := rect{990, 890, 392, 56}
	if x, y, ok := snapTarget(near, d); !ok || x != 1005 || y != 892 {
		t.Fatalf("near snap = (%d,%d,%v)", x, y, ok)
	}
	if anchoredBelow(near, d) {
		t.Fatal("unsnapped window is not anchored")
	}
	// Middle of the screen does not snap.
	mid := rect{500, 400, 392, 102}
	if _, _, ok := snapTarget(mid, d); ok {
		t.Fatal("middle window should not snap")
	}
	// Top-left work-area anchor.
	frame = rect{8, 41, 392, 102}
	if x, y, ok := snapTarget(frame, d); !ok || x != 8 || y != 41 {
		t.Fatalf("top-left snap = (%d,%d,%v)", x, y, ok)
	}

	// Dragged hard into the physical screen corners: the window sits under
	// the menu bar (33pt) and the Dock strip (65pt), yet still snaps to the
	// work area's inset corner.
	corners := []struct {
		frame rect
		wantX int
		wantY int
	}{
		{rect{0, 0, 392, 102}, 8, 41},
		{rect{1078, 0, 392, 102}, 1005, 41},
		{rect{1078, 854, 392, 102}, 1005, 846},
		{rect{0, 854, 392, 102}, 8, 846},
	}
	for _, c := range corners {
		x, y, ok := snapTarget(c.frame, d)
		if !ok || x != c.wantX || y != c.wantY {
			t.Fatalf("pressed corner %+v snap = (%d,%d,%v), want (%d,%d)", c.frame, x, y, ok, c.wantX, c.wantY)
		}
	}
	// Once snapped there, the bottom corners count as anchored (body grows up).
	for _, frame := range []rect{{1005, 846, 392, 102}, {8, 846, 392, 102}} {
		if !anchoredBelow(frame, d) {
			t.Fatalf("snapped %+v should be anchored below", frame)
		}
	}

	// Dragged well off the bottom edge: no snap.
	far := rect{500, 900, 392, 102}
	if _, _, ok := snapTarget(far, d); ok {
		t.Fatal("window dragged off screen should not snap")
	}
}
