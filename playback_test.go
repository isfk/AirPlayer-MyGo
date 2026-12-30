package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"
)

func silentWAV(t *testing.T, seconds int) string {
	t.Helper()
	var b bytes.Buffer
	if err := audio.NewSound(8000, 1, make([]float32, seconds*8000)).WriteWAV(&b); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "silent.wav")
	if err := os.WriteFile(path, b.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

type memoryWAV struct {
	*bytes.Reader
	closed chan struct{}
}

func (w *memoryWAV) Close() error { close(w.closed); return nil }
func wavPCM(t *testing.T, rate, ch int, pcm []float32) *memoryWAV {
	t.Helper()
	var b bytes.Buffer
	if err := audio.NewSound(rate, ch, pcm).WriteWAV(&b); err != nil {
		t.Fatal(err)
	}
	return &memoryWAV{bytes.NewReader(b.Bytes()), make(chan struct{})}
}
func TestPlaybackLoadSeekReplace(t *testing.T) {
	var p playback
	defer p.close()
	p.play()
	p.pause()
	if p.seek(0) == nil || p.playing() || p.ended() || p.err() != nil {
		t.Fatal("unexpected empty state")
	}
	if err := p.replace("memory", wavPCM(t, 8000, 1, make([]float32, 16000))); err != nil {
		t.Fatal(err)
	}
	if p.duration() != 2*time.Second || p.position() != 0 || p.playing() || p.ended() {
		t.Fatal("expected paused two-second stream")
	}
	for _, tc := range []struct{ at, want time.Duration }{
		{-time.Second, 0}, {3 * time.Second, 2 * time.Second}, {time.Second, time.Second},
	} {
		if err := p.seek(tc.at); err != nil || p.position() != tc.want || p.ended() {
			t.Fatalf("seek(%v): position=%v err=%v", tc.at, p.position(), err)
		}
	}
	bad := filepath.Join(t.TempDir(), "missing")
	old := p.player
	invalid := &memoryWAV{bytes.NewReader([]byte("not audio")), make(chan struct{})}
	for _, err := range []error{p.load(bad), p.replace("invalid", invalid)} {
		if err == nil || p.player != old || p.position() != time.Second || p.err() != nil {
			t.Fatal("failed load must leave stream intact")
		}
	}
	if err := p.replace("memory", wavPCM(t, 8000, 1, make([]float32, 8000))); err != nil {
		t.Fatal(err)
	}
	if p.duration() != time.Second || p.position() != 0 || p.playing() || p.ended() {
		t.Fatal("replacement not paused at start")
	}
	p.close()
	p.close()
	if p.position() != 0 || p.duration() != 0 || p.ended() || p.err() != nil {
		t.Fatal("stale state after close")
	}
}

// Exercise transport transitions without ever opening the system output.
type testStream struct {
	active, closed bool
	failure        error
}

func (s *testStream) Play()                   { s.active = true }
func (s *testStream) Pause()                  { s.active = false }
func (s *testStream) Playing() bool           { return s.active }
func (s *testStream) Close()                  { s.closed = true; s.active = false }
func (s *testStream) Err() error              { return s.failure }
func (s *testStream) Seek(time.Duration)      { s.failure = nil }
func (s *testStream) Position() time.Duration { return 0 }
func (s *testStream) Duration() time.Duration { return 0 }

func TestPlaybackEndStates(t *testing.T) {
	s := &testStream{}
	p := playback{player: s}
	defer p.close()
	p.play()
	if !p.playing() || p.ended() {
		t.Fatal("not playing")
	}
	p.pause()
	if p.playing() || p.ended() {
		t.Fatal("pause is not EOF")
	}
	p.play()
	s.active = false
	if !p.ended() || p.err() != nil {
		t.Fatal("missing natural EOF")
	}
	if err := p.seek(0); err != nil || p.ended() {
		t.Fatal("seek must clear EOF")
	}
	p.play()
	s.failure = errors.New("decoder failed")
	s.active = false
	if p.ended() || p.err() != s.failure {
		t.Fatal("decoder failure is not EOF")
	}
	if err := p.replace("memory", wavPCM(t, 8000, 1, make([]float32, 8000))); err != nil {
		t.Fatal(err)
	}
	if !s.closed || p.err() != nil || p.ended() {
		t.Fatal("old player not retired")
	}
}
