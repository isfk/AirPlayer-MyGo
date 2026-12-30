package main

import (
	"time"

	"github.com/egoist/mygo"
)

type nowKey struct {
	revision   uint64
	state      playState
	prev, next bool
	art        int
}

type nowPublisher struct {
	published *nowKey
	artGen    int
	artBytes  []byte
}

func (a *app) mediaState() mygo.PlaybackState {
	switch a.state {
	case stPlaying:
		return mygo.PlaybackPlaying
	case stEnded:
		return mygo.PlaybackStopped
	default:
		return mygo.PlaybackPaused
	}
}

func (a *app) installMedia() {
	mygo.NowPlaying.OnCommand(func(cmd mygo.MediaCommand, pos time.Duration) {
		mygo.RunOnMain(func() {
			if a.quit || a.state == stEmpty || a.state == stFailed {
				return
			}
			switch cmd {
			case mygo.MediaPlay:
				if a.state != stPlaying {
					a.toggle()
				}
			case mygo.MediaPause:
				if a.state == stPlaying {
					a.toggle()
				}
			case mygo.MediaNext:
				if a.hasNext() {
					a.next()
				}
			case mygo.MediaPrevious:
				if a.hasPrev() {
					a.previous()
				}
			case mygo.MediaSeek:
				if d := a.duration(); d > 0 {
					a.seekAt(pos)
				}
			}
			a.sState.Set(a.state)
			a.sElapsed.Set(a.elapsed())
			a.publishNowPlaying()
		})
	})
	mygo.App.OnQuit(func() {
		mygo.NowPlaying.Clear()
	})
	a.publishNowPlaying()
}

func (a *app) seekAt(at time.Duration) {
	d := a.duration()
	if d <= 0 {
		return
	}
	if at < 0 {
		at = 0
	}
	if limit := d - time.Millisecond; at > limit {
		at = max(0, limit)
	}
	a.revision++
	a.engine.seek(at)
	if a.state == stEnded {
		a.state = stPaused
		a.sState.Set(a.state)
	}
	a.sElapsed.Set(at)
	a.publishNowPlaying()
}

func (a *app) publishNowPlaying() {
	if a.quit || a.win == nil {
		return
	}
	if a.state == stEmpty || a.state == stFailed {
		if a.now.published != nil {
			mygo.NowPlaying.Clear()
			a.now.published = nil
		}
		return
	}
	key := nowKey{a.revision, a.state, a.hasPrev(), a.hasNext(), a.now.artGen}
	if a.now.published != nil && *a.now.published == key {
		return
	}
	a.now.published = &key
	commands := mygo.MediaPlay | mygo.MediaPause | mygo.MediaNext | mygo.MediaPrevious
	if a.duration() > 0 {
		commands |= mygo.MediaSeek
	}
	info := mygo.NowPlayingInfo{
		Title:    a.title(),
		Artwork:  a.now.artBytes,
		Duration: a.duration(),
		Position: a.elapsed(),
		State:    a.mediaState(),
		Commands: commands,
	}
	mygo.NowPlaying.Set(info)
}

func (a *app) syncMediaPosition() {
	if a.now.published != nil && !a.quit && a.win != nil {
		mygo.NowPlaying.SetPlayback(a.mediaState(), a.elapsed())
	}
}
