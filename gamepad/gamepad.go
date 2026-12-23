// Package gamepad reads game controllers in pure Go (no cgo).
//
// Every pad is presented with the same SDL-style standard layout: fourteen
// buttons (A, B, X, Y, Back, Guide, Start, both stick clicks, both shoulders
// and the d-pad) and six axes (two sticks and two triggers). Pads are mapped
// through an embedded SDL_GameControllerDB-format database keyed by GUID;
// pads missing from it fall back to a guess based on Linux evdev codes.
//
// Backends: Linux reads /dev/input/event* (evdev) and polls for hotplug,
// Windows uses XInput (four slots). On other systems Open returns a Manager
// that never reports a pad. Rumble is not supported.
//
//	m := gamepad.Open()
//	defer m.Close()
//	for ev := range m.Events() {
//		if ev.Kind == gamepad.EventButton && ev.Pressed {
//			fmt.Println("pad", ev.ID, "pressed", ev.Button)
//		}
//	}
package gamepad

import "sync"

// Button is a button of the standard layout.
type Button uint8

// Standard buttons.
const (
	ButtonA Button = iota
	ButtonB
	ButtonX
	ButtonY
	ButtonBack
	ButtonGuide
	ButtonStart
	ButtonLeftStick
	ButtonRightStick
	ButtonLeftShoulder
	ButtonRightShoulder
	ButtonDPadUp
	ButtonDPadDown
	ButtonDPadLeft
	ButtonDPadRight
	numButtons
)

// Axis is an axis of the standard layout. Sticks span -32767..32767 with
// down and right positive; triggers span 0..32767.
type Axis uint8

// Standard axes.
const (
	AxisLeftX Axis = iota
	AxisLeftY
	AxisRightX
	AxisRightY
	AxisLeftTrigger
	AxisRightTrigger
	numAxes
)

// Kind is the type of an Event.
type Kind uint8

// Event kinds.
const (
	EventConnected Kind = iota
	EventDisconnected
	EventButton
	EventAxis
)

// ID identifies one connection of a pad. It is unique for the life of the
// Manager: a pad that is unplugged and replugged gets a new ID.
type ID uint32

// Event is a change reported by Manager.Events.
type Event struct {
	Kind    Kind
	ID      ID
	Button  Button // EventButton
	Axis    Axis   // EventAxis
	Value   int16  // EventAxis: the new value
	Pressed bool   // EventButton: the new state
}

// PadInfo describes a connected pad.
type PadInfo struct {
	ID   ID
	Name string
	GUID string // SDL-style 32 hex digits; empty for XInput pads
}

const eventBuffer = 256

type pad struct {
	info      PadInfo
	mp        *Mapping
	announced bool
	btn       [numButtons]bool
	ax        [numAxes]int16

	rawB []bool
	rawA []int16 // normalized to -32768..32767
	rawH []uint8 // SDL hat masks: up 1, right 2, down 4, left 8
}

// Manager owns the pads and their state. All methods are safe for use from
// multiple goroutines.
type Manager struct {
	mu       sync.Mutex
	pads     map[ID]*pad
	order    []ID
	next     ID
	deadzone int
	ch       chan Event
	closed   bool
	stop     func()
}

func newManager() *Manager {
	return &Manager{
		pads: map[ID]*pad{},
		ch:   make(chan Event, eventBuffer),
	}
}

// Open starts a Manager. It never fails: when there are no pads, no
// permission to read them, or no backend for the OS, the Manager is simply
// empty.
func Open() *Manager {
	m := newManager()
	m.stop = startBackend(m)
	return m
}

// Events returns the event channel. It is buffered; if the consumer falls
// behind, the oldest events are dropped so the Manager never blocks. The
// channel is closed by Close.
func (m *Manager) Events() <-chan Event { return m.ch }

// Close stops the backend and closes the Events channel. It is safe to call
// more than once.
func (m *Manager) Close() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	close(m.ch)
	stop := m.stop
	m.mu.Unlock()
	if stop != nil {
		stop()
	}
}

// SetDeadzone sets the stick deadzone: stick values whose magnitude is below
// dz read as 0. The default is 0 (none). Triggers are not affected. dz is
// clamped to 0..32767.
func (m *Manager) SetDeadzone(dz int16) {
	if dz < 0 {
		dz = 0
	}
	m.mu.Lock()
	m.deadzone = int(dz)
	for _, id := range m.order {
		m.recompute(m.pads[id])
	}
	m.mu.Unlock()
}

// Pads lists the connected pads in connection order.
func (m *Manager) Pads() []PadInfo {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]PadInfo, 0, len(m.order))
	for _, id := range m.order {
		out = append(out, m.pads[id].info)
	}
	return out
}

// Button reports whether button b of pad id is pressed. Unknown pads read as
// not pressed.
func (m *Manager) Button(id ID, b Button) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if p := m.pads[id]; p != nil && b < numButtons {
		return p.btn[b]
	}
	return false
}

// Axis returns the value of axis a of pad id. Unknown pads read as 0.
func (m *Manager) Axis(id ID, a Axis) int16 {
	m.mu.Lock()
	defer m.mu.Unlock()
	if p := m.pads[id]; p != nil && a < numAxes {
		return p.ax[a]
	}
	return 0
}

// emit queues an event, dropping the oldest when the buffer is full.
// m.mu must be held.
func (m *Manager) emit(ev Event) {
	if m.closed {
		return
	}
	for {
		select {
		case m.ch <- ev:
			return
		default:
		}
		select {
		case <-m.ch:
		default:
		}
	}
}

// addPad registers a pad with nb raw buttons, na raw axes and nh hats. A nil
// mapping means the backend feeds standard values through setDirect. The pad
// is silent until announce.
func (m *Manager) addPad(name, guid string, mp *Mapping, nb, na, nh int) ID {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.next++
	p := &pad{
		info: PadInfo{ID: m.next, Name: name, GUID: guid},
		mp:   mp,
		rawB: make([]bool, nb),
		rawA: make([]int16, na),
		rawH: make([]uint8, nh),
	}
	m.pads[p.info.ID] = p
	m.order = append(m.order, p.info.ID)
	return p.info.ID
}

// announce emits EventConnected; changes before it produce no events.
func (m *Manager) announce(id ID) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if p := m.pads[id]; p != nil && !p.announced {
		p.announced = true
		m.emit(Event{Kind: EventConnected, ID: id})
	}
}

// removePad forgets a pad and emits EventDisconnected.
func (m *Manager) removePad(id ID) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.pads[id]
	if p == nil {
		return
	}
	delete(m.pads, id)
	for i, o := range m.order {
		if o == id {
			m.order = append(m.order[:i], m.order[i+1:]...)
			break
		}
	}
	if p.announced {
		m.emit(Event{Kind: EventDisconnected, ID: id})
	}
}

func (m *Manager) setButton(id ID, idx int, down bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if p := m.pads[id]; p != nil && idx >= 0 && idx < len(p.rawB) {
		p.rawB[idx] = down
		m.recompute(p)
	}
}

// setAxis stores a raw axis value, normalizing min..max to -32768..32767.
func (m *Manager) setAxis(id ID, idx int, v, min, max int32) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if p := m.pads[id]; p != nil && idx >= 0 && idx < len(p.rawA) {
		p.rawA[idx] = normalize(v, min, max)
		m.recompute(p)
	}
}

func (m *Manager) setHat(id ID, idx int, mask uint8) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if p := m.pads[id]; p != nil && idx >= 0 && idx < len(p.rawH) {
		p.rawH[idx] = mask
		m.recompute(p)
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

func normalize(v, min, max int32) int16 {
	if max <= min {
		return 0
	}
	if v < min {
		v = min
	}
	if v > max {
		v = max
	}
	n := (int64(v)-int64(min))*65535/(int64(max)-int64(min)) - 32768
	return int16(n)
}

// recompute derives the standard state from the raw state. m.mu held.
func (m *Manager) recompute(p *pad) {
	if p.mp == nil {
		return
	}
	var btn [numButtons]bool
	var ax [numAxes]int16
	for i := range btn {
		btn[i] = p.mp.buttons[i].pressed(p)
	}
	for i := range ax {
		ax[i] = p.mp.axes[i].value(p, Axis(i) >= AxisLeftTrigger)
	}
	m.apply(p, btn, ax)
}

// apply clamps, applies the deadzone and emits the differences. m.mu held.
func (m *Manager) apply(p *pad, btn [numButtons]bool, ax [numAxes]int16) {
	for i := range ax {
		v := int(ax[i])
		if Axis(i) >= AxisLeftTrigger {
			if v < 0 {
				v = 0
			}
		} else {
			if v < -32767 {
				v = -32767
			}
			if v > -m.deadzone && v < m.deadzone {
				v = 0
			}
		}
		ax[i] = int16(v)
	}
	for i := range btn {
		if btn[i] != p.btn[i] {
			p.btn[i] = btn[i]
			if p.announced {
				m.emit(Event{Kind: EventButton, ID: p.info.ID, Button: Button(i), Pressed: btn[i]})
			}
		}
	}
	for i := range ax {
		if ax[i] != p.ax[i] {
			p.ax[i] = ax[i]
			if p.announced {
				m.emit(Event{Kind: EventAxis, ID: p.info.ID, Axis: Axis(i), Value: ax[i]})
			}
		}
	}
}
