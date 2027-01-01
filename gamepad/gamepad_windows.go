//go:build windows

package gamepad

import (
	"strconv"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The backend uses XInput only (four slots; xinput1_4 with fallback to 1_3
// and 9_1_0). DirectInput is not implemented, so non-XInput pads are not
// seen on Windows, and the Guide button (hidden ordinal 100) is not read.
// The DLL is bound with x/sys/windows, as the ui package does, rather than
// purego; both are pure Go.

const (
	xinputSlots  = 4
	pollInterval = time.Second / 120
	emptyRecheck = 120 // polls between checks of empty slots (about 1s)
)

type xinputGamepad struct {
	Buttons      uint16
	LeftTrigger  uint8
	RightTrigger uint8
	ThumbLX      int16
	ThumbLY      int16
	ThumbRX      int16
	ThumbRY      int16
}

type xinputState struct {
	PacketNumber uint32
	Gamepad      xinputGamepad
}

func loadXInput() *windows.LazyProc {
	for _, name := range []string{"xinput1_4.dll", "xinput1_3.dll", "xinput9_1_0.dll"} {
		dll := windows.NewLazySystemDLL(name)
		if dll.Load() != nil {
			continue
		}
		if p := dll.NewProc("XInputGetState"); p.Find() == nil {
			return p
		}
	}
	return nil
}

var xinputButtons = [numButtons]uint16{
	ButtonA: 0x1000, ButtonB: 0x2000, ButtonX: 0x4000, ButtonY: 0x8000,
	ButtonBack: 0x0020, ButtonStart: 0x0010,
	ButtonLeftStick: 0x0040, ButtonRightStick: 0x0080,
	ButtonLeftShoulder: 0x0100, ButtonRightShoulder: 0x0200,
	ButtonDPadUp: 0x0001, ButtonDPadDown: 0x0002,
	ButtonDPadLeft: 0x0004, ButtonDPadRight: 0x0008,
}

// flipY converts XInput's up-positive Y to the standard down-positive Y.
func flipY(v int16) int16 {
	if v <= -32767 {
		return 32767
	}
	return -v
}

func stick(v int16) int16 {
	if v < -32767 {
		return -32767
	}
	return v
}

func startBackend(m *Manager) func() {
	proc := loadXInput()
	if proc == nil {
		return nil
	}
	quit := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		var ids [xinputSlots]ID
		t := time.NewTicker(pollInterval)
		defer t.Stop()
		for tick := 0; ; tick++ {
			select {
			case <-quit:
				return
			case <-t.C:
			}
			for slot := 0; slot < xinputSlots; slot++ {
				if ids[slot] == 0 && tick%emptyRecheck != 0 {
					continue
				}
				var st xinputState
				r, _, _ := proc.Call(uintptr(slot), uintptr(unsafe.Pointer(&st)))
				if r != 0 {
					if ids[slot] != 0 {
						m.removePad(ids[slot])
						ids[slot] = 0
					}
					continue
				}
				fresh := ids[slot] == 0
				if fresh {
					ids[slot] = m.addPad("XInput Controller "+strconv.Itoa(slot+1), "", nil, 0, 0, 0)
				}
				g := st.Gamepad
				var btn [numButtons]bool
				for b, mask := range xinputButtons {
					btn[b] = g.Buttons&mask != 0
				}
				ax := [numAxes]int16{
					AxisLeftX:        stick(g.ThumbLX),
					AxisLeftY:        flipY(g.ThumbLY),
					AxisRightX:       stick(g.ThumbRX),
					AxisRightY:       flipY(g.ThumbRY),
					AxisLeftTrigger:  int16(int32(g.LeftTrigger) * 32767 / 255),
					AxisRightTrigger: int16(int32(g.RightTrigger) * 32767 / 255),
				}
				m.setDirect(ids[slot], btn, ax)
				if fresh {
					m.announce(ids[slot])
				}
			}
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() {
			close(quit)
			<-done
		})
	}
}

// setDirect applies already-standard values (XInput).
func (m *Manager) setDirect(id ID, btn [numButtons]bool, ax [numAxes]int16) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if p := m.pads[id]; p != nil {
		m.apply(p, btn, ax)
	}
}
