package main

import "math"

type eqSettings struct {
	Enabled bool
	Preamp  float64
	Bands   [10]float64
}

func eqDB(db float64) float64 {
	if math.IsNaN(db) {
		return 0
	}
	return min(12, max(-12, db))
}

// Each cascade owns its delays. Never interpolate recursive coefficients:
// run both stable filters during a 20 ms linear output crossfade instead.
type equalizer struct {
	rate, channels  int
	current, next   eqBank
	remaining, fade int
}

type eqBank struct {
	settings eqSettings
	gain     float64
	stages   []peak
}

type peak struct {
	b0, b1, b2, a2 float64 // a1 == b1
	z              []struct{ first, second float64 }
}

func newBank(s eqSettings, rate, channels int) eqBank {
	b := eqBank{settings: s, gain: 1}
	if !s.Enabled {
		return b
	}
	b.gain = math.Pow(10, eqDB(s.Preamp)/20)
	for i, hz := range [...]int{32, 64, 125, 250, 500, 1000, 2000, 4000, 8000, 16000} {
		db := eqDB(s.Bands[i])
		if 2*hz >= rate || db == 0 {
			continue
		}
		// RBJ peaking EQ, Q=sqrt(2) for octave-spaced centers.
		sin, cos := math.Sincos(2 * math.Pi * float64(hz) / float64(rate))
		alpha, a := sin/(2*math.Sqrt2), math.Pow(10, db/40)
		a0 := 1 + alpha/a
		b.stages = append(b.stages, peak{
			b0: (1 + alpha*a) / a0, b1: -2 * cos / a0, b2: (1 - alpha*a) / a0, a2: (1 - alpha/a) / a0,
			z: make([]struct{ first, second float64 }, channels),
		})
	}
	return b
}

func (b *eqBank) flat() bool { return b.gain == 1 && len(b.stages) == 0 }

func (b *eqBank) sample(x float64, c int) float64 {
	x *= b.gain
	for i := range b.stages {
		p := &b.stages[i]
		z := &p.z[c]
		y := p.b0*x + z.first
		z.first = p.b1*(x-y) + z.second
		z.second = p.b2*x - p.a2*y
		x = y
	}
	// Hard sample-peak protection after the full cascade, not automatic
	// normalization or a true-peak limiter. Flat/bypass skips this entirely.
	if b.flat() {
		return x
	}
	return max(-1, min(1, x))
}

func (e *equalizer) reset(rate, channels int, s eqSettings) {
	*e = equalizer{rate: rate, channels: channels, fade: max(1, rate/50), current: newBank(s, rate, channels)}
}

func (e *equalizer) process(buf []float32, target eqSettings) {
	for len(buf) >= e.channels {
		if e.remaining == 0 {
			// Coalesce rapid edits until the previous fade has completed.
			if target != e.current.settings {
				e.next = newBank(target, e.rate, e.channels)
				e.remaining = e.fade
			} else if e.current.flat() {
				return
			}
		}
		for c, x := range buf[:e.channels] {
			y := e.current.sample(float64(x), c)
			if e.remaining > 0 {
				mix := float64(e.fade-e.remaining+1) / float64(e.fade)
				y = (1-mix)*y + mix*e.next.sample(float64(x), c)
			}
			buf[c] = float32(y)
		}
		if e.remaining > 0 {
			e.remaining--
			if e.remaining == 0 {
				e.current, e.next = e.next, eqBank{}
			}
		}
		buf = buf[e.channels:]
	}
}
