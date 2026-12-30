package main

import "testing"

func TestCornerSnapGeometry(t *testing.T) {
	area := rect{0, 33, 1405, 923}
	// Bottom-right corner anchored mini window.
	frame := rect{1005, 892, 392, 56}
	if x, y, ok := snapTarget(frame, area); !ok || x != 1005 || y != 892 {
		t.Fatalf("snap = (%d,%d,%v)", x, y, ok)
	}
	if !anchoredBelow(frame, area) {
		t.Fatal("bottom-right window should be anchored below")
	}
	// Near the corner but outside the 32pt magnet.
	near := rect{990, 890, 392, 56}
	if x, y, ok := snapTarget(near, area); !ok || x != 1005 || y != 892 {
		t.Fatalf("near snap = (%d,%d,%v)", x, y, ok)
	}
	if anchoredBelow(near, area) {
		t.Fatal("unsnapped window is not anchored")
	}
	// Middle of the screen does not snap.
	mid := rect{500, 400, 392, 102}
	if _, _, ok := snapTarget(mid, area); ok {
		t.Fatal("middle window should not snap")
	}
	// Top-left anchor.
	frame = rect{8, 41, 392, 102}
	if x, y, ok := snapTarget(frame, area); !ok || x != 8 || y != 41 {
		t.Fatalf("top-left snap = (%d,%d,%v)", x, y, ok)
	}
}
