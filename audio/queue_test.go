package audio

import (
	"bytes"
	"testing"
	"time"
)

func frames(n, fill int) []byte {
	b := make([]byte, n*4)
	for i := range b {
		b[i] = byte(fill)
	}
	return b
}

func TestDefaultMaxAndDrop(t *testing.T) {
	q := newPCMQueue(8000, 8000, 2)
	if q.max != 8000*2*2/2 {
		t.Fatalf("max = %d", q.max)
	}
	if n := q.Write(make([]byte, 20000)); n != 16000 {
		t.Fatalf("accepted %d", n)
	}
	if n := q.Write(make([]byte, 4)); n != 0 {
		t.Fatalf("accepted %d at limit", n)
	}
	if q.Queued() != 16000 {
		t.Fatalf("queued %d", q.Queued())
	}
	q.SetMax(16008)
	if n := q.Write(make([]byte, 100)); n != 8 {
		t.Fatalf("accepted %d", n)
	}
}

func TestWholeFrames(t *testing.T) {
	q := newPCMQueue(8000, 8000, 2)
	if n := q.Write(make([]byte, 7)); n != 4 {
		t.Fatalf("got %d", n)
	}
	if n := q.Write(make([]byte, 3)); n != 0 {
		t.Fatalf("got %d", n)
	}
}

func TestPartialReadAccounting(t *testing.T) {
	q := newPCMQueue(8000, 8000, 2)
	in := make([]byte, 40)
	for i := range in {
		in[i] = byte(i + 1)
	}
	q.Write(in)
	p := make([]byte, 12)
	n, err := q.Read(p)
	if n != 12 || err != nil || !bytes.Equal(p, in[:12]) {
		t.Fatal(n, err, p)
	}
	if q.Queued() != 28 {
		t.Fatalf("queued %d", q.Queued())
	}
	p = make([]byte, 50)
	if n, _ := q.Read(p); n != 28 {
		t.Fatal("short read should return only queued bytes", n)
	}
	if !bytes.Equal(p[:28], in[12:]) || !bytes.Equal(p[28:], make([]byte, 22)) {
		t.Fatal("tail/silence wrong")
	}
	if q.Queued() != 0 {
		t.Fatal(q.Queued())
	}
}

func TestClear(t *testing.T) {
	q := newPCMQueue(8000, 8000, 2)
	q.Write(frames(10, 1))
	q.Clear()
	if q.Queued() != 0 {
		t.Fatal(q.Queued())
	}
}

func TestPausedSilence(t *testing.T) {
	q := newPCMQueue(8000, 8000, 2)
	q.Write(frames(10, 0x55))
	q.SetPaused(true)
	p := frames(5, 0xff)
	_, _ = q.Read(p)
	if !bytes.Equal(p, make([]byte, len(p))) {
		t.Fatal("not silent")
	}
	if q.Queued() != 40 {
		t.Fatal(q.Queued())
	}
	q.SetPaused(false)
	_, _ = q.Read(p)
	if p[0] != 0x55 {
		t.Fatal("no audio after resume")
	}
}

func TestUnderrunDoesNotBlock(t *testing.T) {
	q := newPCMQueue(8000, 8000, 2)
	done := make(chan struct{})
	go func() {
		p := frames(100, 0xff)
		n, err := q.Read(p)
		if n != 0 || err != nil || !bytes.Equal(p, make([]byte, len(p))) {
			t.Error("bad underrun read", n, err)
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Read blocked")
	}
}

func TestNilDevice(t *testing.T) {
	var d *Device
	if d.Queue([]byte{1, 2, 3, 4}) != 0 || d.Queued() != 0 || d.Rate() != 0 {
		t.Fatal("nonzero")
	}
	d.Clear()
	d.Pause(true)
	d.SetMaxQueued(1)
	d.Close()
	d.Close()
}

func TestResample(t *testing.T) {
	q := newPCMQueue(44100, 48000, 2)
	const in = 4410 // 0.1 s
	q.SetMax(1 << 20)
	if n := q.Write(frames(in, 0)); n != in*4 {
		t.Fatal(n)
	}
	p := make([]byte, 4800*4)
	_, _ = q.Read(p)
	// 4800 device frames at 44100/48000 consume 4410 caller frames, minus the
	// final frame kept for interpolation.
	got := q.Queued()
	if got < 0 || got > 2*4 {
		t.Fatalf("queued after full read = %d", got)
	}
	if got%4 != 0 {
		t.Fatal("not frame aligned")
	}

	// Half the device frames consume half the caller frames.
	q = newPCMQueue(44100, 48000, 2)
	q.SetMax(1 << 20)
	q.Write(frames(in, 0))
	_, _ = q.Read(make([]byte, 2400*4))
	want := (in - 2205) * 4
	if g := q.Queued(); g < want-8 || g > want+8 {
		t.Fatalf("queued %d want ~%d", g, want)
	}
}

func TestResampleInterpolates(t *testing.T) {
	q := newPCMQueue(1, 2, 1) // upsample x2
	q.SetMax(100)
	q.Write([]byte{0, 0, 100, 0, 200, 0}) // 0, 100, 200
	p := make([]byte, 4*2)
	_, _ = q.Read(p)
	want := []byte{0, 0, 50, 0, 100, 0, 150, 0}
	if !bytes.Equal(p, want) {
		t.Fatalf("got %v want %v", p, want)
	}
}
