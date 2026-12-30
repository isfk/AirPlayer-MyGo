//go:build darwin

package main

import (
	"unsafe"

	"github.com/ebitengine/purego/objc"
)

// pickOpenPanel shows a native open panel that accepts both audio files and
// folders, several at a time, and returns the chosen paths.
func pickOpenPanel() []string {
	sel := objc.RegisterName
	cls := objc.GetClass("NSOpenPanel")
	if cls == 0 {
		return nil
	}
	panel := objc.ID(cls).Send(sel("openPanel"))
	if panel == 0 {
		return nil
	}
	panel.Send(sel("retain"))
	defer panel.Send(sel("release"))
	panel.Send(sel("setCanChooseFiles:"), true)
	panel.Send(sel("setCanChooseDirectories:"), true)
	panel.Send(sel("setAllowsMultipleSelection:"), true)
	panel.Send(sel("setResolvesAliases:"), false)
	const modalResponseOK = 1
	if panel.Send(sel("runModal")) != modalResponseOK {
		return nil
	}
	urls := panel.Send(sel("URLs"))
	if urls == 0 {
		return nil
	}
	count := int(urls.Send(sel("count")))
	paths := make([]string, 0, count)
	for i := 0; i < count; i++ {
		url := objc.ID(urls).Send(sel("objectAtIndex:"), uintptr(i))
		if url == 0 {
			continue
		}
		nsPath := url.Send(sel("path"))
		if nsPath == 0 {
			continue
		}
		if s := nsString(nsPath); s != "" {
			paths = append(paths, s)
		}
	}
	return paths
}

func nsString(id objc.ID) string {
	ptr := objc.Send[*byte](id, objc.RegisterName("UTF8String"))
	if ptr == nil {
		return ""
	}
	n := objc.Send[uintptr](id, objc.RegisterName("lengthOfBytesUsingEncoding:"), uintptr(4))
	if n == 0 {
		return ""
	}
	return string(unsafe.Slice(ptr, n))
}
