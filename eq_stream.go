package main

import (
	"errors"
	"io"
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo/audio"
)

func (p *playback) setEQ(s eqSettings) {
	s.Preamp = eqDB(s.Preamp)
	for i := range s.Bands {
		s.Bands[i] = eqDB(s.Bands[i])
	}
	p.settings.Store(&s)
}

func (p *playback) snapshot() eqSettings {
	if s := p.settings.Load(); s != nil {
		return *s
	}
	return eqSettings{}
}

// As in OpenStream, a decoder may close its own input. Share one close.
type eqInput struct {
	io.ReadSeekCloser
	once sync.Once
}

func (r *eqInput) Close() (err error) {
	r.once.Do(func() { err = r.ReadSeekCloser.Close() })
	return err
}

func (p *playback) openEQ(f io.ReadSeekCloser) (*eqDecoder, error) {
	return p.openEQSegment(f, 0, 0)
}

func (p *playback) openEQSegment(f io.ReadSeekCloser, start, end time.Duration) (*eqDecoder, error) {
	first, err := openSegment(f, start, end)
	if err != nil {
		return nil, err
	}
	chain := &trackChain{current: first, rate: first.SampleRate(), channels: first.Channels()}
	return &eqDecoder{trackChain: chain, settings: p.snapshot}, nil
}

// All offsets and boundaries are source frames, not interleaved samples.
type segmentDecoder struct {
	audio.Decoder
	input              io.Closer
	start, length, pos int64
	bounded            bool
}

func sourceFrame(t time.Duration, rate int) int64 {
	return int64(math.Round(t.Seconds() * float64(rate)))
}

func openSegment(f io.ReadSeekCloser, start, end time.Duration) (*segmentDecoder, error) {
	r := &eqInput{ReadSeekCloser: f}
	var input io.ReadSeeker = r
	if at, ok := f.(io.ReaderAt); ok {
		input = struct {
			*eqInput
			io.ReaderAt
		}{r, at}
	}
	d, format, err := audio.NewDecoder(input)
	if err != nil {
		return nil, errors.Join(err, r.Close())
	}
	s := &segmentDecoder{Decoder: d, input: r, start: sourceFrame(start, d.SampleRate()), length: d.Len()}
	// A known FLAC STREAMINFO sample count is exact. Reading past it can
	// parse trailing tags as another frame and poison MyGo's stream Err.
	// Don't truncate formats such as MP3 whose Len may be an estimate.
	s.bounded = end != 0 || format == "flac" && s.length >= 0
	if end != 0 {
		stop := sourceFrame(end, d.SampleRate())
		if s.length < 0 || stop < s.length {
			s.length = stop
		}
	}
	if start < 0 || end < 0 || s.length >= 0 && s.start >= s.length {
		return nil, errors.Join(errors.New("invalid audio segment"), s.Close())
	}
	if s.length >= 0 {
		s.length -= s.start
	}
	if s.start > 0 {
		if err := d.SetPosition(s.start); err != nil {
			return nil, errors.Join(err, s.Close())
		}
	}
	return s, nil
}

func (d *segmentDecoder) read(buf []float32) (int, error) {
	if d.bounded {
		left := d.length - d.pos
		if left <= 0 {
			return 0, io.EOF
		}
		if left < int64(len(buf)/d.Channels()) {
			buf = buf[:int(left)*d.Channels()]
		}
	}
	n, err := d.Decoder.Read(buf)
	d.pos += int64(n / d.Channels())
	if err == nil && d.bounded && d.pos == d.length {
		err = io.EOF
	}
	return n, err
}

func (d *segmentDecoder) Close() error {
	if c, ok := d.Decoder.(io.Closer); ok {
		return errors.Join(c.Close(), d.input.Close())
	}
	return d.input.Close()
}

// MyGo caches Len at construction. Keep one unbounded clock for the ring
// and EQ gate; expose only the audible track's window to the transport.
// Never call Player or wait on the gate with mu held.
type trackChain struct {
	mu             sync.Mutex
	rate, channels int
	current, next  *segmentDecoder
	base           int64
	inNext, eof    bool
}

func (c *trackChain) SampleRate() int { return c.rate }
func (c *trackChain) Channels() int   { return c.channels }
func (c *trackChain) Len() int64      { return -1 }

func (c *trackChain) enqueue(next *segmentDecoder) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.eof || c.next != nil || next.SampleRate() != c.rate || next.Channels() != c.channels {
		return errors.Join(errors.New("cannot join stream: ended, already queued or incompatible PCM"), next.Close())
	}
	c.next = next
	return nil
}

func (c *trackChain) cancel() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.next == nil {
		return false
	}
	flush := c.inNext
	c.next.Close()
	c.next, c.inNext = nil, false
	return flush
}

func (c *trackChain) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	err := c.current.Close()
	if c.next != nil {
		err = errors.Join(err, c.next.Close())
	}
	return err
}

func (c *trackChain) clock(frame int64) time.Duration {
	return time.Duration(float64(frame) * float64(time.Second) / float64(c.rate))
}

func (c *trackChain) window() (time.Duration, time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.clock(c.base), c.clock(max(0, c.current.length))
}

// MyGo stops the voice when it mixes the final frame. Position can still
// be in the previous track until the output queue drains. Let advance
// consume that join before the transport handles terminal EOF.
func (c *trackChain) pendingAdvance() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.inNext && c.next.pos > 0
}

// Decode can lead output by ~100ms. Retain the previous decoder for seeks
// until the audible clock crosses the actual (not estimated) PCM boundary.
func (c *trackChain) advance(heard time.Duration) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.inNext || c.next.pos == 0 || heard < c.clock(c.base+c.current.pos) {
		return false
	}
	c.base += c.current.pos
	c.current.Close()
	c.current, c.next, c.inNext = c.next, nil, false
	return true
}

func (c *trackChain) SetPosition(frame int64) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	d := c.current
	pos := max(0, frame-c.base)
	if err := d.SetPosition(d.start + pos); err != nil {
		return err
	}
	d.pos, c.inNext, c.eof = pos, false, false
	return nil
}

func (c *trackChain) Read(buf []float32) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	if !c.inNext {
		var err error
		n, err = c.current.read(buf)
		if err != io.EOF || c.next == nil {
			c.eof = err != nil
			return n, err
		}
		// A seek back during read-ahead can leave the successor partially read.
		if c.next.pos != 0 {
			if err := c.next.SetPosition(c.next.start); err != nil {
				return n, err
			}
			c.next.pos = 0
		}
		c.inNext = true
		if n == len(buf) {
			return n, nil
		}
	}
	m, err := c.next.read(buf[n:])
	c.eof = err != nil
	return n + m, err
}

type eqDecoder struct {
	*trackChain
	settings func() eqSettings
	eq       equalizer
	frame    int64
	gate     *eqStream
}

func (d *eqDecoder) SetPosition(frame int64) error {
	if err := d.trackChain.SetPosition(frame); err != nil {
		return err
	}
	d.frame = frame
	d.eq = equalizer{}
	return nil
}

func (d *eqDecoder) Read(buf []float32) (int, error) {
	rate, ch := d.SampleRate(), d.Channels()
	if d.gate != nil {
		if !d.gate.wait(d.frame, rate) {
			return 0, io.EOF
		}
		buf = buf[:min(len(buf), max(1, rate/100)*ch)]
	}
	n, err := d.trackChain.Read(buf)
	s := d.settings()
	if d.eq.rate == 0 {
		d.eq.reset(rate, ch, s)
	}
	d.eq.process(buf[:n], s)
	d.frame += int64(n / ch)
	return n, err
}

// beta.17 has no public post-ring effect hook. Pace its single decoder
// goroutine against audible Position, not elapsed wall time. Leave room for
// Interactive's ~40 ms device queue. No playback mutex on this path.
type eqStream struct {
	streamPlayer
	chain             *trackChain
	ready, wake, done chan struct{}
}

func newEQStream(d *eqDecoder) *eqStream {
	s := &eqStream{ready: make(chan struct{}), wake: make(chan struct{}, 1), done: make(chan struct{})}
	s.chain = d.trackChain
	d.gate = s
	s.streamPlayer = audio.NewPlayer(d)
	close(s.ready)
	return s
}

func (s *eqStream) wait(frame int64, rate int) bool {
	<-s.ready
	for {
		var tick <-chan time.Time
		if s.Playing() {
			heard := sourceFrame(s.streamPlayer.Position(), rate)
			if frame-heard < int64(rate)/10 {
				return true
			}
			tick = time.After(5 * time.Millisecond)
		}
		select {
		case <-s.done:
			return false
		case <-s.wake:
			return true // allow one read; MyGo discards stale generations
		case <-tick:
		}
	}
}

func (s *eqStream) notify() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *eqStream) setVolume(v float64) { s.streamPlayer.(*audio.Player).SetVolume(v) }

func (s *eqStream) Position() time.Duration {
	base, length := s.chain.window()
	at := max(0, s.streamPlayer.Position()-base)
	if length > 0 {
		return min(at, length)
	}
	return at
}

func (s *eqStream) Duration() time.Duration {
	_, length := s.chain.window()
	return length
}

func (s *eqStream) Play() {
	s.streamPlayer.Play()
	s.notify()
}

func (s *eqStream) Seek(at time.Duration) {
	base, length := s.chain.window()
	if length > 0 {
		at = min(length, at)
	}
	s.streamPlayer.Seek(base + max(0, at))
	s.notify()
}

func (s *eqStream) Close() { s.streamPlayer.Close(); close(s.done) }
