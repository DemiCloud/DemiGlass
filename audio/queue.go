package audio

import "sync"

// pcmQueue is a mutex-protected FIFO of interleaved little-endian s16 frames
// in the caller's format. Read produces frames at the device rate, resampling
// linearly when the rates differ. It has no device dependency.
type pcmQueue struct {
	mu         sync.Mutex
	paused     bool
	max        int // caller bytes
	buf        []byte
	callerRate int
	devRate    int
	frame      int     // bytes per frame
	pos        float64 // fractional position inside buf, in caller frames
}

func newPCMQueue(callerRate, devRate, channels int) *pcmQueue {
	return &pcmQueue{
		max:        callerRate * channels * 2 / 2,
		callerRate: callerRate,
		devRate:    devRate,
		frame:      channels * 2,
	}
}

// Write appends whole frames of p, up to the free room under max, and returns
// the number of bytes accepted.
func (q *pcmQueue) Write(p []byte) int {
	q.mu.Lock()
	defer q.mu.Unlock()
	n := len(p) / q.frame * q.frame
	room := q.max - len(q.buf)
	if room <= 0 {
		return 0
	}
	if n > room {
		n = room / q.frame * q.frame
	}
	q.buf = append(q.buf, p[:n]...)
	return n
}

// Queued returns caller-format bytes not yet played.
func (q *pcmQueue) Queued() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.buf)
}

func (q *pcmQueue) Clear() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.buf = q.buf[:0]
	q.pos = 0
}

func (q *pcmQueue) SetPaused(v bool) {
	q.mu.Lock()
	q.paused = v
	q.mu.Unlock()
}

func (q *pcmQueue) SetMax(n int) {
	q.mu.Lock()
	q.max = n
	q.mu.Unlock()
}

// Read returns only whole frames that are actually queued, and 0 bytes on
// underrun or while paused. It never blocks and never fails. It must not pad
// with silence: oto reads ahead into its own buffer whenever it has room, so
// padding bakes gaps into the stream and the audio chops.
func (q *pcmQueue) Read(p []byte) (int, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	clear(p)
	if q.paused || len(q.buf) == 0 {
		return 0, nil
	}
	fs := q.frame
	ch := fs / 2
	out := len(p) / fs
	have := len(q.buf) / fs

	if q.callerRate == q.devRate {
		n := min(out, have)
		copy(p, q.buf[:n*fs])
		q.consume(n)
		return n * fs, nil
	}

	step := float64(q.callerRate) / float64(q.devRate)
	pos := q.pos
	i := 0
	for ; i < out; i++ {
		i0 := int(pos)
		if i0+1 >= have {
			break // need the next frame to interpolate; wait for more data
		}
		frac := pos - float64(i0)
		a := q.buf[i0*fs:]
		b := q.buf[(i0+1)*fs:]
		for c := 0; c < ch; c++ {
			x := float64(int16(uint16(a[c*2]) | uint16(a[c*2+1])<<8))
			y := float64(int16(uint16(b[c*2]) | uint16(b[c*2+1])<<8))
			v := int16(x + (y-x)*frac)
			o := i*fs + c*2
			p[o] = byte(uint16(v))
			p[o+1] = byte(uint16(v) >> 8)
		}
		pos += step
	}
	used := int(pos)
	q.pos = pos - float64(used)
	q.consume(used)
	return i * fs, nil
}

// consume drops n frames from the front. Caller holds the lock.
func (q *pcmQueue) consume(n int) {
	n *= q.frame
	if n >= len(q.buf) {
		q.buf = q.buf[:0]
		return
	}
	q.buf = q.buf[:copy(q.buf, q.buf[n:])]
}
