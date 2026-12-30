//go:build darwin

package main

import (
	"log"

	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
)

// activateBackdrop keeps the HUD vibrancy view in its active state even
// while the accessory app is in the background, and returns it so its
// alpha can follow the blur slider.
func activateBackdrop(view objc.ID) objc.ID {
	const behindWindow, stateActive = 0, 1
	sel := objc.RegisterName
	effect := objc.GetClass("NSVisualEffectView")
	children := view.Send(sel("subviews"))
	count := children.Send(sel("count"))
	for i := objc.ID(0); i < count; i++ {
		child := children.Send(sel("objectAtIndex:"), i)
		if objc.Send[bool](child, sel("isKindOfClass:"), effect) && child.Send(sel("blendingMode")) == behindWindow {
			child.Send(sel("setState:"), uintptr(stateActive))
			return child
		}
	}
	return 0
}

// applyNativeBlur sets the HUD backdrop's alpha: 1 is the full blur, 0
// removes the material.
func (a *app) applyNativeBlur(v float64) {
	if a.vibrancy == 0 {
		return
	}
	if v < 0 {
		v = 0
	}
	if v > 1 {
		v = 1
	}
	objc.ID(a.vibrancy).Send(objc.RegisterName("setAlphaValue:"), v)
}

// setupNative performs the macOS-only window adjustments: it activates the
// HUD backdrop and adds a tracking area owner so mouse enter/exit events
// reach the mini bar even while another application is active.
func (a *app) setupNative() {
	if a.win == nil {
		return
	}
	sel := objc.RegisterName
	handle := objc.ID(a.win.NativeHandle())
	view := handle.Send(sel("contentView"))
	if view == 0 {
		return
	}
	// The HUD material is dark; force the dark appearance so the glass is the
	// deep blue HUD of the reference design even when the system is light.
	name := objc.ID(objc.GetClass("NSString")).Send(sel("stringWithUTF8String:"), "NSAppearanceNameDarkAqua\x00")
	appearance := objc.ID(objc.GetClass("NSAppearance")).Send(sel("appearanceNamed:"), name)
	handle.Send(sel("setAppearance:"), appearance)
	view.Send(sel("setAppearance:"), appearance)
	a.vibrancy = uintptr(activateBackdrop(view))
	a.applyGlass()

	app := a
	update := func(in bool) func(objc.ID, objc.SEL, objc.ID) {
		return func(objc.ID, objc.SEL, objc.ID) {
			app.setHover(in)
		}
	}
	class, err := objc.RegisterClass("AirPlayerBarTrackingOwner", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
		{Cmd: sel("mouseEntered:"), Fn: update(true)},
		{Cmd: sel("mouseExited:"), Fn: update(false)},
	})
	if err != nil {
		log.Printf("bar tracking: %v", err)
		return
	}
	owner := objc.ID(class).Send(sel("new"))
	const enteredExited, activeAlways, inVisibleRect = 0x01, 0x80, 0x200
	type rect struct{ x, y, width, height float64 }
	area := objc.ID(objc.GetClass("NSTrackingArea")).Send(sel("alloc")).Send(
		sel("initWithRect:options:owner:userInfo:"), rect{}, uint(enteredExited|activeAlways|inVisibleRect), owner, objc.ID(0))
	view.Send(sel("retain"))
	view.Send(sel("addTrackingArea:"), area)
	a.win.OnClosed(func() {
		view.Send(sel("removeTrackingArea:"), area)
		area.Send(sel("release"))
		owner.Send(sel("release"))
		view.Send(sel("release"))
	})
}

var _ = mygo.App
