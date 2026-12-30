package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

func skipPackage(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".app", ".bundle", ".framework", ".plugin", ".appex", ".pkg", ".photoslibrary",
		".musiclibrary", ".rtfd", ".garageband", ".band", ".logicx":
		return true
	}
	return false
}

func audioFormat(path string) string {
	format := strings.ToUpper(strings.TrimPrefix(filepath.Ext(path), "."))
	switch format {
	case "MP3", "FLAC", "WAV", "AIFF", "AIF", "OGG", "M4A":
		return format
	}
	return ""
}

// inspect mirrors the Swift URLResourceValues checks: no symlinks, hidden
// files or packages. Reports whether the entry is readable.
func inspect(path string) (info os.FileInfo, hidden bool, ok bool, readErr bool) {
	if strings.HasPrefix(filepath.Base(path), ".") {
		return nil, true, false, false
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, false, false, true
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return info, false, false, false
	}
	if skipPackage(path) {
		return info, false, false, false
	}
	if info.IsDir() {
		return info, false, true, false
	}
	if !info.Mode().IsRegular() {
		return info, false, false, false
	}
	f, err := os.Open(path)
	if err != nil {
		return info, true, false, true
	}
	f.Close()
	return info, false, true, false
}

// naturalCompare implements a numeric, case-insensitive path comparison
// equivalent to NSString.compare(options: [.numeric, .caseInsensitive]).
func naturalCompare(a, b string) int {
	ai, bi := []rune(strings.ToLower(a)), []rune(strings.ToLower(b))
	i, j := 0, 0
	for i < len(ai) && j < len(bi) {
		ca, cb := ai[i], bi[j]
		if unicode.IsDigit(ca) && unicode.IsDigit(cb) {
			si, sj := i, j
			for i < len(ai) && unicode.IsDigit(ai[i]) {
				i++
			}
			for j < len(bi) && unicode.IsDigit(bi[j]) {
				j++
			}
			na := strings.TrimLeft(string(ai[si:i]), "0")
			nb := strings.TrimLeft(string(bi[sj:j]), "0")
			if len(na) != len(nb) {
				if len(na) < len(nb) {
					return -1
				}
				return 1
			}
			if na != nb {
				if na < nb {
					return -1
				}
				return 1
			}
			continue
		}
		if ca != cb {
			if ca < cb {
				return -1
			}
			return 1
		}
		i++
		j++
	}
	if i != len(ai) || j != len(bi) {
		if i == len(ai) {
			return -1
		}
		return 1
	}
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

// scanSelection mirrors Swift AudioImport: it preserves selection order and
// duplicates, and sorts only within each folder.
func scanSelection(selection []string) (files []track, hadReadError bool) {
	for _, root := range selection {
		if root == "" {
			continue
		}
		abs, err := filepath.Abs(root)
		if err != nil {
			hadReadError = true
			continue
		}
		info, hidden, ok, readErr := inspect(abs)
		if readErr {
			hadReadError = true
			continue
		}
		if !ok || hidden || info == nil {
			continue
		}
		if info.IsDir() {
			tracks, failed := scanFolder(abs)
			if failed {
				hadReadError = true
			}
			files = append(files, tracks...)
		} else if audioFormat(abs) != "" {
			files = append(files, track{path: abs, title: baseTitle(abs)})
		}
	}
	return files, hadReadError
}

func scanFolder(root string) (tracks []track, failed bool) {
	var paths []string
	var walk func(dir string)
	walk = func(dir string) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			failed = true
			return
		}
		for _, entry := range entries {
			name := entry.Name()
			if strings.HasPrefix(name, ".") {
				continue
			}
			path := filepath.Join(dir, name)
			if entry.Type()&os.ModeSymlink != 0 {
				continue
			}
			if skipPackage(path) {
				continue
			}
			if entry.IsDir() {
				walk(path)
				continue
			}
			if !entry.Type().IsRegular() {
				continue
			}
			if audioFormat(path) != "" {
				paths = append(paths, path)
			}
		}
	}
	walk(root)
	sort.SliceStable(paths, func(i, j int) bool {
		c := naturalCompare(paths[i], paths[j])
		if c == 0 {
			return paths[i] < paths[j]
		}
		return c < 0
	})
	for _, p := range paths {
		tracks = append(tracks, track{path: p, title: baseTitle(p)})
	}
	return tracks, failed
}
