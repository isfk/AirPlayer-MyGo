package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// glassSettings remembers the transparency and blur sliders.
type glassSettings struct {
	Opacity float64 `json:"opacity"`
	Blur    float64 `json:"blur"`
}

// glassPathOverride lets tests redirect the settings file.
var glassPathOverride string

func glassFile() string {
	if glassPathOverride != "" {
		return glassPathOverride
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "Application Support", "airplayer", "glass.json")
}

func loadGlassSettings(a *app) {
	data, err := os.ReadFile(glassFile())
	if err != nil {
		return
	}
	var g glassSettings
	if json.Unmarshal(data, &g) != nil {
		return
	}
	a.sGlassOpacity.Set(clamp01(g.Opacity))
	a.sGlassBlur.Set(clamp01(g.Blur))
}

func saveGlassSettings(a *app) {
	g := glassSettings{Opacity: a.sGlassOpacity.Peek(), Blur: a.sGlassBlur.Peek()}
	data, err := json.Marshal(g)
	if err != nil {
		return
	}
	path := glassFile()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	tmp := path + ".tmp"
	if os.WriteFile(tmp, data, 0o644) == nil {
		os.Rename(tmp, path)
	}
}

func clamp01(v float64) float64 {
	if v != v {
		return 0
	}
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// applyGlass pushes the blur strength to the native HUD backdrop view.
func (a *app) applyGlass() {
	a.applyNativeBlur(a.sGlassBlur.Peek())
}
