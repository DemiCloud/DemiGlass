// Package audio plays queued PCM through the default output device using
// github.com/ebitengine/oto/v3 (pure Go, no cgo).
package audio

import (
	"errors"
	"sync"
	"time"

	"github.com/ebitengine/oto/v3"
)

// Format is the sample format of queued audio.
type Format int

const (
	// S16 is interleaved little-endian signed 16-bit samples.
	S16 Format = iota
)

const latency = 60 * time.Millisecond

// oto allows one Context per process, so it is shared. The first successful
// Open fixes the device rate and channel count; later Opens with a different
// rate are resampled to that rate, and a different channel count is an error.
var (
	ctxMu       sync.Mutex
	ctx         *oto.Context
	ctxRate     int
	ctxChannels int
)

// Device is an audio output with a queue in front of it. A nil *Device is
// safe to use and does nothing.
type Device struct {
	q       *pcmQueue
	player  *oto.Player
	devRate int
	once    sync.Once
}

// Open opens the default output device for audio of the given rate and
// channel count. An error means there is no usable audio device (or the
// arguments are invalid).
func Open(rate, channels int, f Format) (*Device, error) {
	if f != S16 || rate <= 0 || channels < 1 || channels > 2 {
		return nil, errors.New("audio: invalid format")
	}
	ctxMu.Lock()
	defer ctxMu.Unlock()
	if ctx == nil {
		c, ready, err := oto.NewContext(&oto.NewContextOptions{
			SampleRate:   rate,
			ChannelCount: channels,
			Format:       oto.FormatSignedInt16LE,
			BufferSize:   latency,
		})
		if err != nil {
			return nil, err
		}
		<-ready
		ctx, ctxRate, ctxChannels = c, rate, channels
	}
	if channels != ctxChannels {
		return nil, errors.New("audio: device already open with a different channel count")
	}
	d := &Device{q: newPCMQueue(rate, ctxRate, channels), devRate: ctxRate}
	d.player = ctx.NewPlayer(d.q)
	d.player.SetBufferSize(ctxRate * channels * 2 * int(latency/time.Millisecond) / 1000)
	d.player.Play()
	return d, nil
}

// Queue appends p, truncated to whole frames, and returns the bytes accepted,
// in the caller's format. Excess is dropped once the queue holds the maximum
// (default 0.5 s, see SetMaxQueued).
func (d *Device) Queue(p []byte) int {
	if d == nil {
		return 0
	}
	return d.q.Write(p)
}

// Queued returns the bytes not yet played, in the caller's format: bytes at
// the rate passed to Open, even if the device runs at another rate and the
// audio is resampled internally.
func (d *Device) Queued() int {
	if d == nil {
		return 0
	}
	return d.q.Queued()
}

// Clear discards all queued audio.
func (d *Device) Clear() {
	if d != nil {
		d.q.Clear()
	}
}

// Pause stops (true) or resumes (false) playback. Queued audio is kept;
// silence is played meanwhile.
func (d *Device) Pause(p bool) {
	if d != nil {
		d.q.SetPaused(p)
	}
}

// SetMaxQueued sets the queue limit in caller-format bytes.
func (d *Device) SetMaxQueued(bytes int) {
	if d != nil {
		d.q.SetMax(bytes)
	}
}

// Rate returns the device sample rate in use, which may differ from the rate
// passed to Open.
func (d *Device) Rate() int {
	if d == nil {
		return 0
	}
	return d.devRate
}

// Close stops playback. It is safe to call more than once.
func (d *Device) Close() {
	if d == nil {
		return
	}
	d.once.Do(func() {
		d.q.SetPaused(true)
		d.player.Close()
	})
}
