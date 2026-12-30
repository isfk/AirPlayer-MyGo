//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

var (
	user32                            = syscall.NewLazyDLL("user32.dll")
	procSetWindowCompositionAttribute = user32.NewProc("SetWindowCompositionAttribute")
)

const (
	wcaAccentPolicy     = 19
	accentDisabled      = 0
	accentEnableAcrylic = 4
)

// accentPolicy is ACCENT_POLICY from uxtheme.h.
type accentPolicy struct {
	AccentState   uint32
	AccentFlags   uint32
	GradientColor uint32 // AABBGGRR
	AnimationID   uint32
}

// winCompositionAttribData is WINDOWCOMPOSITIONATTRIBDATA.
type winCompositionAttribData struct {
	Attrib uint32
	Data   uintptr
	Size   uintptr
}

// applyNativeBlur controls the Windows acrylic backdrop behind the window:
// 0 turns it off (sharp desktop), up to 1 for the full frosted look. The
// blur radius is fixed by the system; the tint alpha over it follows the
// slider so its strength is visible.
func (a *app) applyNativeBlur(v float64) {
	if a.win == nil {
		return
	}
	hwnd := uintptr(a.win.NativeHandle())
	if hwnd == 0 {
		return
	}
	if v < 0 {
		v = 0
	}
	if v > 1 {
		v = 1
	}
	policy := accentPolicy{}
	if v > 0.02 {
		policy.AccentState = accentEnableAcrylic
		policy.AccentFlags = 2         // draw all borders
		alpha := uint32(0x30 + v*0x60) // 19%..56% dark blue wash over the blur
		policy.GradientColor = alpha<<24 | 0x22180F
	} else {
		policy.AccentState = accentDisabled
	}
	data := winCompositionAttribData{
		Attrib: wcaAccentPolicy,
		Data:   uintptr(unsafe.Pointer(&policy)),
		Size:   unsafe.Sizeof(policy),
	}
	procSetWindowCompositionAttribute.Call(hwnd, uintptr(unsafe.Pointer(&data)))
}

func (a *app) setupNative() {
	a.applyNativeBlur(a.sGlassBlur.Peek())
}
