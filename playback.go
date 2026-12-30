package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"sync/atomic"
	"time"

	_ "github.com/egoist/mygo/audio/aac" // also registers MP4 (including ALAC)
	_ "github.com/egoist/mygo/audio/aiff"
	_ "github.com/egoist/mygo/audio/flac"
	_ "github.com/egoist/mygo/audio/mp3"
	_ "github.com/egoist/mygo/audio/vorbis"
)

type streamPlayer interface {
	Play()
	Pause()
	Seek(time.Duration)
	Position() time.Duration
	Duration() time.Duration
	Playing() bool
	Err() error
	Close()
}

type playback struct {
	mu       sync.Mutex
	player   streamPlayer
	settings atomic.Pointer[eqSettings]
	// Only Play sets this. A stopped player with play requested reached
	// EOF or failed; no asynchronous OnEnd callback can outlive a swap.
	requested bool
	volume    float64
	volumeSet bool
}

func (p *playback) setVolume(v float64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.volume, p.volumeSet = min(1, max(0, v)), true
	if s, ok := p.player.(*eqStream); ok {
		s.setVolume(p.volume)
	}
}

// Queue exactly one successor. On failure use the normal ended/load path.
func (p *playback) queueNext(path string, start, end time.Duration) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	s, ok := p.player.(*eqStream)
	if !ok {
		return errors.New("queue: no stream")
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	next, err := openSegment(f, start, end)
	if err != nil {
		return err
	}
	return s.chain.enqueue(next)
}

func (p *playback) clearNext() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if s, ok := p.player.(*eqStream); ok && s.chain.cancel() {
		// Flush already buffered samples from the cancelled successor.
		s.Seek(s.Position())
	}
}

// Poll before reading position/duration or handling terminal EOF. True means
// update selection without loading a new player, then queue the next track.
func (p *playback) takeAdvance() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	s, ok := p.player.(*eqStream)
	return ok && s.chain.advance(s.streamPlayer.Position())
}

func (p *playback) load(path string) error {
	return p.loadSegment(path, 0, 0)
}

func (p *playback) loadSegment(path string, start, end time.Duration) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	return p.replaceSegment(path, f, start, end)
}

// Called with mu held; takes ownership even on failure.
func (p *playback) replace(path string, f io.ReadSeekCloser) error {
	return p.replaceSegment(path, f, 0, 0)
}

func (p *playback) replaceSegment(path string, f io.ReadSeekCloser, start, end time.Duration) error {
	d, err := p.openEQSegment(f, start, end)
	if err != nil {
		return fmt.Errorf("open stream %q: %w", path, err)
	}
	next := newEQStream(d)
	if p.volumeSet {
		next.setVolume(p.volume)
	}
	if p.player != nil {
		p.player.Close()
	}
	p.player, p.requested = next, false
	return nil
}

func (p *playback) play() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.player != nil {
		// MyGo's automatic replay seeks to absolute frame zero. After a
		// join, restart at the current track's base instead.
		if p.requested && !p.player.Playing() && p.player.Err() == nil {
			p.player.Seek(0)
		}
		p.player.Play()
		p.requested = true
	}
}

func (p *playback) pause() {
	p.mu.Lock()
	defer p.mu.Unlock()
	// Pause can arrive after the mixer stops but before the next UI tick.
	p.requested = false
	if p.player != nil {
		p.player.Pause()
	}
}

// eqStream clamps within the active track. MyGo reports asynchronous errors via Err.
func (p *playback) seek(at time.Duration) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.player == nil {
		return errors.New("seek: no track loaded")
	}
	p.requested = p.player.Playing()
	p.player.Seek(at)
	return nil
}

func (p *playback) position() time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.player == nil {
		return 0
	}
	return p.player.Position()
}

func (p *playback) duration() time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.player == nil {
		return 0
	}
	return p.player.Duration()
}

func (p *playback) playing() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.player != nil && p.player.Playing()
}

func (p *playback) close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.player != nil {
		p.player.Close()
		p.player, p.requested = nil, false
	}
}

func (p *playback) err() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.player == nil {
		return nil
	}
	return p.player.Err()
}

func (p *playback) ended() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.requested || p.player.Playing() || p.player.Err() != nil {
		return false
	}
	s, ok := p.player.(*eqStream)
	return !ok || !s.chain.pendingAdvance()
}
