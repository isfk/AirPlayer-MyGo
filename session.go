package main

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type sessionSnapshot struct {
	Version int      `json:"version"`
	Queue   []string `json:"queue"`
	Index   int      `json:"index"`
	Seconds float64  `json:"seconds"`
}

type sessionKey struct {
	revision uint64
	count    int
	state    playState
}

type sessionStore struct {
	file      string
	lastKey   *sessionKey
	lastWrite time.Time
	entries   []string
	slots     []int
	hasState  bool
}

func newSessionStore() *sessionStore {
	home, _ := os.UserHomeDir()
	return &sessionStore{file: filepath.Join(home, "Library", "Application Support", "airplayer", "session.json")}
}

func fileURLString(path string) string {
	p := filepath.ToSlash(path)
	if runtime.GOOS == "windows" && !strings.HasPrefix(p, "/") {
		p = "/" + p // file:///C:/...
	}
	u := url.URL{Scheme: "file", Path: p}
	return u.String()
}

// urlPath decodes a saved file URL, rejecting anything that is not a local
// absolute file URL.
func urlPath(entry string) (string, bool) {
	u, err := url.Parse(entry)
	if err != nil || u.Scheme != "file" {
		return "", false
	}
	if u.Host != "" && u.Host != "localhost" {
		return "", false
	}
	path := u.Path
	if !strings.HasPrefix(path, "/") || strings.ContainsRune(path, 0) {
		return "", false
	}
	if runtime.GOOS == "windows" {
		if len(path) >= 3 && path[0] == '/' && path[2] == ':' {
			path = path[1:]
		}
		path = filepath.FromSlash(path)
	}
	return path, true
}

func acceptsAudio(path string) bool {
	if strings.ContainsRune(path, 0) || audioFormat(path) == "" {
		return false
	}
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular()
}

// restore loads the saved queue and selects the saved track, paused.
func (s *sessionStore) restore(a *app) {
	if len(a.queue) > 0 || len(s.entries) > 0 {
		return
	}
	data, err := os.ReadFile(s.file)
	if err != nil {
		return
	}
	var saved sessionSnapshot
	if json.Unmarshal(data, &saved) != nil || saved.Version != 1 {
		return
	}
	var files []track
	preferred := -1
	for i, entry := range saved.Queue {
		path, ok := urlPath(entry)
		if !ok {
			continue
		}
		if acceptsAudio(path) {
			if i == saved.Index {
				preferred = len(files)
			}
			s.slots = append(s.slots, len(s.entries))
			files = append(files, track{path: path, title: baseTitle(path)})
		}
		s.entries = append(s.entries, entry)
	}
	a.queue = files
	a.sQueue.Set(a.queue)
	if len(files) == 0 {
		return
	}
	if preferred >= 0 && preferred < len(files) {
		a.load(preferred, false)
		if a.state == stPaused {
			if saved.Seconds > 0 {
				if d := a.engine.duration(); d > 0 {
					at := time.Duration(saved.Seconds * float64(time.Second))
					if limit := d - time.Millisecond; at > limit {
						at = max(0, limit)
					}
					a.engine.seek(at)
					a.sElapsed.Set(at)
				}
			}
			s.mark(a)
			return
		}
	}
	for i := range files {
		if i == preferred {
			continue
		}
		a.load(i, false)
		if a.state == stPaused {
			break
		}
	}
	s.mark(a)
}

func (s *sessionStore) mark(a *app) {
	s.lastKey = &sessionKey{a.revision, len(a.queue), a.state}
	s.hasState = true
}

func (s *sessionStore) checkpoint(a *app, terminating bool) {
	if len(a.queue) == 0 {
		return
	}
	key := sessionKey{a.revision, len(a.queue), a.state}
	changed := !s.hasState || s.lastKey == nil || *s.lastKey != key
	if !changed {
		if !(a.state == stPlaying && (terminating || time.Since(s.lastWrite) >= 5*time.Second)) {
			return
		}
	}
	for i := len(s.slots); i < len(a.queue); i++ {
		s.slots = append(s.slots, len(s.entries))
		s.entries = append(s.entries, fileURLString(a.queue[i].path))
	}
	index := 0
	if a.index >= 0 && a.index < len(s.slots) {
		index = s.slots[a.index]
	}
	seconds := a.elapsed().Seconds()
	if seconds < 0 || seconds != seconds {
		seconds = 0
	}
	snap := sessionSnapshot{Version: 1, Queue: s.entries, Index: index, Seconds: seconds}
	data, err := json.Marshal(snap)
	if err != nil {
		return
	}
	dir := filepath.Dir(s.file)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	tmp := filepath.Join(dir, ".session.tmp")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return
	}
	if err := os.Rename(tmp, s.file); err != nil {
		os.Remove(tmp)
		return
	}
	s.lastKey = &key
	s.hasState = true
	s.lastWrite = time.Now()
}
