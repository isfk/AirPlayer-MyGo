package main

import (
	"io"
	"math"
	"slices"
	"testing"
	"time"
)

func eqTone(rate, hz int) []float32 {
	x := make([]float32, rate)
	for i := range x {
		x[i] = float32(.125 * math.Sin(2*math.Pi*float64(i*hz)/float64(rate)))
	}
	return x
}

func readPCM(t *testing.T, d *eqDecoder, n int) []float32 {
	t.Helper()
	x := make([]float32, n)
	for i := 0; i < n; {
		k, err := d.Read(x[i:min(n, i+314)])
		if k == 0 || err != nil && err != io.EOF {
			t.Fatalf("read at %d: %d %v", i, k, err)
		}
		i += k
	}
	return x
}

func openPCM(t *testing.T, p *playback, rate, ch int, x []float32) *eqDecoder {
	t.Helper()
	d, err := p.openEQ(wavPCM(t, rate, ch, x))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := d.Close(); err != nil {
			t.Error(err)
		}
	})
	return d
}

func TestEQDecodedResponse(t *testing.T) {
	for _, tc := range []struct {
		rate, hz  int
		pre, want float64
	}{{48000, 1000, 0, 6}, {48000, 100, 0, 0}, {48000, 1000, -3, 3}, {8000, 1000, 0, 6}} {
		var p playback
		x := eqTone(tc.rate, tc.hz)
		stereo := make([]float32, 2*len(x))
		for i, v := range x {
			stereo[2*i] = v
		}
		d := openPCM(t, &p, tc.rate, 2, stereo)
		dry := readPCM(t, d, len(stereo))
		p.setEQ(eqSettings{Enabled: true, Preamp: tc.pre, Bands: [10]float64{5: 6}})
		if err := d.SetPosition(0); err != nil {
			t.Fatal(err)
		}
		wet := readPCM(t, d, len(stereo))
		var a, b float64
		for i, v := range wet {
			if i%2 == 1 && v != 0 {
				t.Fatalf("right leakage %g", v)
			}
			if i >= len(wet)/2 {
				a += float64(v) * float64(v)
				b += float64(dry[i]) * float64(dry[i])
			}
		}
		gain := 10 * math.Log10(a/b)
		t.Logf("%d Hz @ %d, pre %.1f: %.4f dB", tc.hz, tc.rate, tc.pre, gain)
		if !(math.Abs(gain-tc.want) < .05) {
			t.Fatalf("expected %.2f dB", tc.want)
		}
	}
}

func TestEQBypassAndNyquist(t *testing.T) {
	var e equalizer
	e.reset(8000, 1, eqSettings{})
	dry := append(eqTone(8000, 700), math.Float32frombits(1<<31), 1.25, math.Float32frombits(1))
	for _, s := range []eqSettings{{}, {Enabled: true}, {Enabled: true, Bands: [10]float64{7: 12, 8: -12, 9: 6}}, {Preamp: 12}} {
		x := slices.Clone(dry)
		e.process(x, s)
		for i, v := range x {
			if math.Float32bits(v) != math.Float32bits(dry[i]) {
				t.Fatalf("changed sample %d", i)
			}
		}
	}
}

func TestEQFadeAndRange(t *testing.T) {
	var p playback
	var e equalizer
	e.reset(48000, 1, p.snapshot())
	p.setEQ(eqSettings{Enabled: true, Preamp: 100})
	x := make([]float32, 1920)
	for i := range x {
		x[i] = .125
	}
	e.process(x[:960], p.snapshot())
	p.setEQ(eqSettings{})
	e.process(x[960:], p.snapshot())
	if math.Abs(float64(x[959])-.125*math.Pow(10, .6)) > 1e-6 || x[1919] != .125 {
		t.Fatal("wrong endpoints")
	}
	last := float32(.125)
	for _, v := range x {
		if math.Abs(float64(v-last)) > .0004 {
			t.Fatal("step")
		}
		last = v
	}
	s := eqSettings{Enabled: true, Preamp: 12}
	e.reset(48000, 1, s)
	y := []float32{.8, -.8}
	e.process(y, s)
	if y[0] != 1 || y[1] != -1 {
		t.Fatal(y)
	}
}

func TestEQSeekAndTrackIsolation(t *testing.T) {
	var p playback
	p.setEQ(eqSettings{Enabled: true, Bands: [10]float64{0: 12, 5: 6}})
	x := eqTone(48000, 1000)
	d := openPCM(t, &p, 48000, 1, x)
	first := readPCM(t, d, 1003)
	second := openPCM(t, &p, 48000, 1, x)
	if !slices.Equal(first, readPCM(t, second, 1003)) {
		t.Fatal("track history")
	}
	if err := d.SetPosition(0); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(first, readPCM(t, d, 1003)) {
		t.Fatal("seek history")
	}
	p.setEQ(eqSettings{})
	readPCM(t, d, 960)
	got := readPCM(t, d, 1000)
	dry := openPCM(t, &p, 48000, 1, x)
	if err := dry.SetPosition(1963); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, readPCM(t, dry, 1000)) {
		t.Fatal("bypass after fade")
	}
}

// A stationary audible clock should stall decoding well before the one-second ring fills.
func TestEQReadAhead(t *testing.T) {
	var p playback
	d := openPCM(t, &p, 48000, 1, eqTone(48000, 1000))
	s := &eqStream{streamPlayer: &testStream{active: true}, ready: make(chan struct{}), wake: make(chan struct{}, 1), done: make(chan struct{})}
	close(s.ready)
	d.gate = s
	buf := make([]float32, 2048)
	for range 10 {
		if n, err := d.Read(buf); err != nil || n != 480 {
			t.Fatalf("read %d: %v", n, err)
		}
	}
	result := make(chan int, 1)
	go func() { n, _ := d.Read(buf); result <- n }()
	select {
	case n := <-result:
		t.Fatalf("read %d beyond 100 ms", n)
	case <-time.After(20 * time.Millisecond):
	}
	s.notify()
	select {
	case n := <-result:
		if n != 480 {
			t.Fatal(n)
		}
	case <-time.After(time.Second):
		t.Fatal("seek wake blocked")
	}
}

func TestEQPausedClose(t *testing.T) {
	var p playback
	w := wavPCM(t, 48000, 1, eqTone(48000, 1000))
	if err := p.replace("memory", w); err != nil {
		t.Fatal(err)
	}
	for i := range 100 {
		p.setEQ(eqSettings{Enabled: true, Preamp: float64(i % 12)})
		if err := p.seek(time.Duration(i) * time.Millisecond); err != nil {
			t.Fatal(err)
		}
	}
	p.close()
	select {
	case <-w.closed:
	case <-time.After(time.Second):
		t.Fatal("blocked decoder close")
	}
}
