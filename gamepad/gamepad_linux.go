//go:build linux

package gamepad

import (
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

const (
	evSyn = 0x00
	evKey = 0x01
	evAbs = 0x03

	synDropped = 3

	keyMax   = 0x2ff
	absMax   = 0x3f
	absHat0X = 0x10
	absHat3Y = 0x17
	btnJoy   = 0x120 // BTN_JOYSTICK
	btnGamep = 0x130 // BTN_GAMEPAD

	scanInterval = time.Second
)

// ioctl request numbers (generic _IOC layout: dir<<30 | size<<16 | type<<8 | nr).
func ioc(dir, size, nr uintptr) uintptr { return dir<<30 | size<<16 | 'E'<<8 | nr }

func ioctl(fd int, req uintptr, p unsafe.Pointer) error {
	_, _, e := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), req, uintptr(p))
	if e != 0 {
		return e
	}
	return nil
}

type absInfo struct {
	Value, Min, Max, Fuzz, Flat, Res int32
}

func bit(b []byte, n int) bool { return n>>3 < len(b) && b[n>>3]&(1<<(n&7)) != 0 }

func ioBits(fd, ev, n int) []byte {
	buf := make([]byte, n)
	if ioctl(fd, ioc(2, uintptr(n), 0x20+uintptr(ev)), unsafe.Pointer(&buf[0])) != nil {
		return nil
	}
	return buf
}

// sdlGUID builds the SDL joystick GUID from evdev's input_id.
func sdlGUID(bus, vendor, product, version uint16) string {
	var g [16]byte
	le := binary.LittleEndian
	le.PutUint16(g[0:], bus)
	le.PutUint16(g[4:], vendor)
	le.PutUint16(g[8:], product)
	le.PutUint16(g[12:], version)
	return hex.EncodeToString(g[:])
}

// linuxPad is one open evdev device.
type linuxPad struct {
	m    *Manager
	f    *os.File
	id   ID
	btn  []uint16 // key code per raw button index
	axis []uint16 // ABS code per raw axis index
	abs  []absInfo
	hats int
	bidx map[uint16]int
	aidx map[uint16]int
	hat  [4][2]int // current hat X/Y per hat
}

// openPad probes path and, if it is a gamepad, registers it. It returns
// (nil, nil) for devices that are not gamepads.
func openPad(m *Manager, path string) (*linuxPad, error) {
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	keys := ioBits(fd, evKey, keyMax/8+1)
	abs := ioBits(fd, evAbs, absMax/8+1)
	isPad := false
	for c := btnJoy; c <= 0x13f; c++ {
		if bit(keys, c) {
			isPad = true
			break
		}
	}
	if !isPad || abs == nil {
		_ = unix.Close(fd)
		return nil, nil
	}
	p := &linuxPad{m: m, bidx: map[uint16]int{}, aidx: map[uint16]int{}}
	// SDL order: BTN_JOYSTICK upward, then the codes below it.
	for c := btnJoy; c <= keyMax; c++ {
		if bit(keys, c) {
			p.btn = append(p.btn, uint16(c))
		}
	}
	for c := 0; c < btnJoy; c++ {
		if bit(keys, c) {
			p.btn = append(p.btn, uint16(c))
		}
	}
	for i, c := range p.btn {
		p.bidx[c] = i
	}
	for c := 0; c <= absMax; c++ {
		if !bit(abs, c) {
			continue
		}
		if c >= absHat0X && c <= absHat3Y {
			if h := (c-absHat0X)/2 + 1; h > p.hats {
				p.hats = h
			}
			continue
		}
		var ai absInfo
		if ioctl(fd, ioc(2, 24, 0x40+uintptr(c)), unsafe.Pointer(&ai)) != nil || ai.Max <= ai.Min {
			continue
		}
		p.aidx[uint16(c)] = len(p.axis)
		p.axis = append(p.axis, uint16(c))
		p.abs = append(p.abs, ai)
	}
	if len(p.axis) == 0 && p.hats == 0 {
		_ = unix.Close(fd)
		return nil, nil
	}

	name := make([]byte, 256)
	if ioctl(fd, ioc(2, 256, 0x06), unsafe.Pointer(&name[0])) == nil {
		for i, c := range name {
			if c == 0 {
				name = name[:i]
				break
			}
		}
	} else {
		name = nil
	}
	var id [4]uint16
	_ = ioctl(fd, ioc(2, 8, 0x02), unsafe.Pointer(&id[0]))
	guid := sdlGUID(id[0], id[1], id[2], id[3])

	mp := lookupMapping(guid)
	if mp == nil {
		mp = guessMapping(p.btn, p.axis, p.hats)
	}
	p.f = os.NewFile(uintptr(fd), path)
	p.id = m.addPad(string(name), guid, mp, len(p.btn), len(p.axis), p.hats)
	p.resync(fd)
	m.announce(p.id)
	return p, nil
}

// resync reads the current key and axis state (initial state, SYN_DROPPED).
func (p *linuxPad) resync(fd int) {
	keys := make([]byte, keyMax/8+1)
	if ioctl(fd, ioc(2, uintptr(len(keys)), 0x18), unsafe.Pointer(&keys[0])) == nil {
		for i, c := range p.btn {
			p.m.setButton(p.id, i, bit(keys, int(c)))
		}
	}
	for i, c := range p.axis {
		var ai absInfo
		if ioctl(fd, ioc(2, 24, 0x40+uintptr(c)), unsafe.Pointer(&ai)) == nil {
			p.m.setAxis(p.id, i, ai.Value, p.abs[i].Min, p.abs[i].Max)
		}
	}
	for h := 0; h < p.hats; h++ {
		for xy := 0; xy < 2; xy++ {
			var ai absInfo
			if ioctl(fd, ioc(2, 24, 0x40+uintptr(absHat0X+h*2+xy)), unsafe.Pointer(&ai)) == nil {
				p.hat[h][xy] = int(ai.Value)
			}
		}
		p.sendHat(h)
	}
}

func (p *linuxPad) sendHat(h int) {
	var mask uint8
	switch {
	case p.hat[h][0] < 0:
		mask |= 8
	case p.hat[h][0] > 0:
		mask |= 2
	}
	switch {
	case p.hat[h][1] < 0:
		mask |= 1
	case p.hat[h][1] > 0:
		mask |= 4
	}
	p.m.setHat(p.id, h, mask)
}

// run reads events until the device goes away or is closed.
func (p *linuxPad) run() {
	evSize := int(unsafe.Sizeof(unix.Timeval{})) + 8
	buf := make([]byte, evSize*64)
	for {
		n, err := p.f.Read(buf)
		if err != nil || n == 0 {
			return
		}
		for off := 0; off+evSize <= n; off += evSize {
			e := buf[off+evSize-8:]
			typ := binary.NativeEndian.Uint16(e[0:])
			code := binary.NativeEndian.Uint16(e[2:])
			val := int32(binary.NativeEndian.Uint32(e[4:]))
			switch typ {
			case evKey:
				if i, ok := p.bidx[code]; ok && val != 2 {
					p.m.setButton(p.id, i, val != 0)
				}
			case evAbs:
				if code >= absHat0X && code <= absHat3Y {
					h, xy := int(code-absHat0X)/2, int(code-absHat0X)%2
					p.hat[h][xy] = int(val)
					p.sendHat(h)
				} else if i, ok := p.aidx[code]; ok {
					p.m.setAxis(p.id, i, val, p.abs[i].Min, p.abs[i].Max)
				}
			case evSyn:
				if code == synDropped {
					if sc, err := p.f.SyscallConn(); err == nil {
						_ = sc.Control(func(fd uintptr) { p.resync(int(fd)) })
					}
				}
			}
		}
	}
}

// startBackend scans /dev/input once a second for gamepads.
func startBackend(m *Manager) func() {
	quit := make(chan struct{})
	var wg, scanWG sync.WaitGroup
	var mu sync.Mutex
	open := map[string]*linuxPad{} // paths with a running reader
	skip := map[string]bool{}      // paths probed and found not to be pads

	scan := func() {
		paths, _ := filepath.Glob("/dev/input/event*")
		present := map[string]bool{}
		for _, path := range paths {
			present[path] = true
			mu.Lock()
			_, known := open[path]
			known = known || skip[path]
			mu.Unlock()
			if known {
				continue
			}
			p, err := openPad(m, path)
			if err != nil {
				continue // no permission yet or vanished; retry next scan
			}
			mu.Lock()
			if p == nil {
				skip[path] = true
				mu.Unlock()
				continue
			}
			open[path] = p
			mu.Unlock()
			wg.Add(1)
			go func() {
				defer wg.Done()
				p.run()
				_ = p.f.Close()
				m.removePad(p.id)
				mu.Lock()
				delete(open, path)
				mu.Unlock()
			}()
		}
		mu.Lock()
		for path := range skip {
			if !present[path] {
				delete(skip, path)
			}
		}
		mu.Unlock()
	}

	scanWG.Add(1)
	go func() {
		defer scanWG.Done()
		t := time.NewTicker(scanInterval)
		defer t.Stop()
		scan()
		for {
			select {
			case <-quit:
				return
			case <-t.C:
				scan()
			}
		}
	}()

	var once sync.Once
	return func() {
		once.Do(func() {
			close(quit)
			scanWG.Wait()
			mu.Lock()
			for _, p := range open {
				_ = p.f.Close() // unblocks the reader
			}
			mu.Unlock()
			wg.Wait()
		})
	}
}
