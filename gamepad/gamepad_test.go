package gamepad

import (
	"testing"
	"time"
)

const xboxLine = "030000005e0400008e02000000000000,Test Pad,a:b0,b:b1,leftx:a0,lefty:a1,lefttrigger:a2,dpup:h0.1,dpright:h0.2,dpdown:h0.4,dpleft:h0.8,platform:Linux,crc:1234,"

func TestParseMapping(t *testing.T) {
	tests := []struct {
		name string
		in   string
		ok   bool
		chk  func(*Mapping) bool
	}{
		{"basic", xboxLine, true, func(m *Mapping) bool {
			return m.Name == "Test Pad" && m.buttons[ButtonA] == binding{kind: srcButton} &&
				m.buttons[ButtonB].index == 1 && m.axes[AxisLeftTrigger].index == 2 &&
				m.buttons[ButtonDPadLeft] == binding{kind: srcHat, mask: 8}
		}},
		{"half and invert", "03000000000000000000000000000000,P,dpup:-a1,dpdown:+a1,lefty:a3~,", true, func(m *Mapping) bool {
			return m.buttons[ButtonDPadUp].half == -1 && m.buttons[ButtonDPadDown].half == 1 &&
				m.axes[AxisLeftY].invert && m.axes[AxisLeftY].index == 3
		}},
		{"upper guid", "0300000000000000000000000000ABCD,P,a:b1", true, func(m *Mapping) bool { return m.GUID == "0300000000000000000000000000abcd" }},
		{"short guid", "0300,P,a:b1", false, nil},
		{"bad binding", "03000000000000000000000000000000,P,a:q1", false, nil},
		{"bad hat", "03000000000000000000000000000000,P,a:h0", false, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m, err := ParseMapping(tc.in)
			if (err == nil) != tc.ok {
				t.Fatalf("err = %v, want ok=%v", err, tc.ok)
			}
			if tc.ok && !tc.chk(m) {
				t.Errorf("unexpected mapping %+v", m)
			}
		})
	}
}

func TestEmbeddedDB(t *testing.T) {
	d := parseDB(embeddedDB)
	if len(d) < 10 {
		t.Fatalf("only %d mappings parsed", len(d))
	}
	if lookupMapping("030000005E0400008E02000000000000") == nil {
		t.Error("xbox 360 not found (case-insensitive)")
	}
	if lookupMapping("030000005e0400008e02000001000000") == nil {
		t.Error("version-zeroed fallback failed")
	}
	if lookupMapping("03000000aaaaaaaaaaaaaaaaaaaaaaaa") != nil {
		t.Error("unexpected mapping")
	}
}

// newTestPad registers a pad with the mapping from line, silent until announced.
func newTestPad(t *testing.T, line string, nb, na, nh int) (*Manager, ID) {
	t.Helper()
	mp, err := ParseMapping(line)
	if err != nil {
		t.Fatal(err)
	}
	m := newManager()
	id := m.addPad("Test Pad", mp.GUID, mp, nb, na, nh)
	m.announce(id)
	return m, id
}

func drain(m *Manager) []Event {
	var out []Event
	for {
		select {
		case ev := <-m.ch:
			out = append(out, ev)
		default:
			return out
		}
	}
}

func TestHatDPad(t *testing.T) {
	m, id := newTestPad(t, xboxLine, 2, 3, 1)
	drain(m)
	tests := []struct {
		mask                  uint8
		up, right, down, left bool
	}{
		{1, true, false, false, false},
		{3, true, true, false, false},
		{4, false, false, true, false},
		{8, false, false, false, true},
		{0, false, false, false, false},
	}
	for _, tc := range tests {
		m.setHat(id, 0, tc.mask)
		got := [4]bool{m.Button(id, ButtonDPadUp), m.Button(id, ButtonDPadRight), m.Button(id, ButtonDPadDown), m.Button(id, ButtonDPadLeft)}
		want := [4]bool{tc.up, tc.right, tc.down, tc.left}
		if got != want {
			t.Errorf("mask %d: got %v want %v", tc.mask, got, want)
		}
	}
}

func TestAxisDPad(t *testing.T) {
	line := "03000000000000000000000000000000,P,dpup:-a1,dpdown:+a1,dpleft:-a0,dpright:+a0,"
	m, id := newTestPad(t, line, 0, 2, 0)
	tests := []struct {
		x, y                  int32
		up, down, left, right bool
	}{
		{0, 0, false, false, false, false},
		{0, 0 - 255, true, false, false, false},
		{255, 255, false, true, false, true},
		{-255, 100, false, false, true, false}, // 100 is below the half threshold
	}
	for _, tc := range tests {
		m.setAxis(id, 0, tc.x+0, -255, 255)
		m.setAxis(id, 1, tc.y, -255, 255)
		got := [4]bool{m.Button(id, ButtonDPadUp), m.Button(id, ButtonDPadDown), m.Button(id, ButtonDPadLeft), m.Button(id, ButtonDPadRight)}
		want := [4]bool{tc.up, tc.down, tc.left, tc.right}
		if got != want {
			t.Errorf("x=%d y=%d: got %v want %v", tc.x, tc.y, got, want)
		}
	}
}

func TestStickClampAndTriggers(t *testing.T) {
	line := "03000000000000000000000000000000,P,leftx:a0,lefty:a1~,lefttrigger:a2,righttrigger:+a3,"
	m, id := newTestPad(t, line, 0, 4, 0)
	m.setAxis(id, 0, -32768, -32768, 32767)
	if v := m.Axis(id, AxisLeftX); v != -32767 {
		t.Errorf("min stick = %d, want -32767", v)
	}
	m.setAxis(id, 0, 32767, -32768, 32767)
	if v := m.Axis(id, AxisLeftX); v != 32767 {
		t.Errorf("max stick = %d", v)
	}
	m.setAxis(id, 1, 32767, -32768, 32767)
	if v := m.Axis(id, AxisLeftY); v != -32767 {
		t.Errorf("inverted stick = %d, want -32767", v)
	}
	// Full-range trigger axis: rest at min reads 0, full reads 32767.
	m.setAxis(id, 2, 0, 0, 255)
	if v := m.Axis(id, AxisLeftTrigger); v != 0 {
		t.Errorf("trigger rest = %d", v)
	}
	m.setAxis(id, 2, 255, 0, 255)
	if v := m.Axis(id, AxisLeftTrigger); v != 32767 {
		t.Errorf("trigger full = %d", v)
	}
	m.setAxis(id, 2, 128, 0, 255)
	if v := m.Axis(id, AxisLeftTrigger); v < 16000 || v > 17000 {
		t.Errorf("trigger mid = %d", v)
	}
	// Half-axis trigger: only the positive half counts.
	m.setAxis(id, 3, -32768, -32768, 32767)
	if v := m.Axis(id, AxisRightTrigger); v != 0 {
		t.Errorf("half trigger negative = %d", v)
	}
	m.setAxis(id, 3, 32767, -32768, 32767)
	if v := m.Axis(id, AxisRightTrigger); v != 32767 {
		t.Errorf("half trigger full = %d", v)
	}
}

func TestDeadzone(t *testing.T) {
	line := "03000000000000000000000000000000,P,leftx:a0,lefttrigger:a1,"
	m, id := newTestPad(t, line, 0, 2, 0)
	if m.deadzone != 0 {
		t.Fatal("default deadzone must be 0")
	}
	m.setAxis(id, 0, 3000, -32768, 32767)
	m.setAxis(id, 1, 3000, -32768, 32767)
	trig := m.Axis(id, AxisLeftTrigger)
	if v := m.Axis(id, AxisLeftX); v < 2900 {
		t.Errorf("no deadzone: %d", v)
	}
	m.SetDeadzone(8000)
	if v := m.Axis(id, AxisLeftX); v != 0 {
		t.Errorf("inside deadzone = %d", v)
	}
	if v := m.Axis(id, AxisLeftTrigger); v != trig {
		t.Errorf("trigger changed by deadzone: %d vs %d", v, trig)
	}
	m.setAxis(id, 0, 20000, -32768, 32767)
	if v := m.Axis(id, AxisLeftX); v < 19000 {
		t.Errorf("outside deadzone = %d", v)
	}
}

func TestEvents(t *testing.T) {
	m, id := newTestPad(t, xboxLine, 2, 3, 1)
	if evs := drain(m); len(evs) != 1 || evs[0].Kind != EventConnected || evs[0].ID != id {
		t.Fatalf("connect events = %+v", evs)
	}
	m.setAxis(id, 2, 0, 0, 255) // trigger to rest (raw state starts at mid-scale)
	drain(m)
	m.setButton(id, 0, true)
	m.setButton(id, 0, true) // no change, no event
	m.setAxis(id, 0, 32767, -32768, 32767)
	m.setButton(id, 0, false)
	m.removePad(id)
	evs := drain(m)
	want := []Event{
		{Kind: EventButton, ID: id, Button: ButtonA, Pressed: true},
		{Kind: EventAxis, ID: id, Axis: AxisLeftX, Value: 32767},
		{Kind: EventButton, ID: id, Button: ButtonA},
		{Kind: EventDisconnected, ID: id},
	}
	if len(evs) != len(want) {
		t.Fatalf("events = %+v", evs)
	}
	for i := range want {
		if evs[i] != want[i] {
			t.Errorf("event %d = %+v, want %+v", i, evs[i], want[i])
		}
	}
	if len(m.Pads()) != 0 {
		t.Error("pad still listed")
	}
}

func TestIDsNotReused(t *testing.T) {
	m := newManager()
	a := m.addPad("a", "", nil, 0, 0, 0)
	m.removePad(a)
	b := m.addPad("b", "", nil, 0, 0, 0)
	if a == b || a == 0 {
		t.Errorf("ids %d %d", a, b)
	}
	if got := m.Pads(); len(got) != 1 || got[0].ID != b || got[0].Name != "b" {
		t.Errorf("pads = %+v", got)
	}
}

func TestDropOldest(t *testing.T) {
	m, id := newTestPad(t, xboxLine, 2, 3, 1)
	drain(m)
	n := eventBuffer + 50
	done := make(chan struct{})
	go func() {
		for i := 0; i < n; i++ { // would block forever if emit did not drop
			m.setButton(id, 0, i%2 == 0)
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("manager blocked on a full channel")
	}
	evs := drain(m)
	if len(evs) != eventBuffer {
		t.Fatalf("got %d events, want %d", len(evs), eventBuffer)
	}
	// The newest event (index n-1, odd i -> released) must have survived.
	if last := evs[len(evs)-1]; last.Pressed != ((n-1)%2 == 0) {
		t.Errorf("last event %+v", last)
	}
}

func TestEmptyOpenAndClose(t *testing.T) {
	m := Open()
	if m == nil {
		t.Fatal("nil manager")
	}
	if m.Button(1, ButtonA) || m.Axis(1, AxisLeftX) != 0 {
		t.Error("unknown pad should read zero")
	}
	m.Close()
	m.Close() // idempotent
	select {
	case _, ok := <-m.Events():
		if ok {
			// A real pad on the test machine may have queued an event; drain.
			for range m.Events() {
			}
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Events not closed by Close")
	}
	m.setButton(1, 0, true) // must not panic after Close
	m.removePad(1)
}

func TestGuessMapping(t *testing.T) {
	btn := []uint16{btnSouth, btnEast, btnNorth, btnWest, btnTL, btnTR, btnSelect, btnStart, btnMode, btnThumbL, btnThumbR}
	axes := []uint16{absX, absY, absZ, absRX, absRY, absRZ}
	mp := guessMapping(btn, axes, 1)
	m := newManager()
	id := m.addPad("g", "", mp, len(btn), len(axes), 1)
	m.announce(id)
	m.setButton(id, 2, true) // BTN_NORTH is X
	if !m.Button(id, ButtonX) || m.Button(id, ButtonY) {
		t.Error("north should be X")
	}
	m.setHat(id, 0, 1)
	if !m.Button(id, ButtonDPadUp) {
		t.Error("hat up")
	}
	m.setAxis(id, 3, 32767, -32768, 32767) // ABS_RX
	if m.Axis(id, AxisRightX) != 32767 {
		t.Error("right x")
	}
	m.setAxis(id, 5, 255, 0, 255) // ABS_RZ
	if m.Axis(id, AxisRightTrigger) != 32767 {
		t.Error("right trigger")
	}
	// Pads with TL2/TR2 buttons and no Z axes get button triggers.
	mp = guessMapping([]uint16{btnTL2, btnTR2}, []uint16{absX}, 0)
	m = newManager()
	id = m.addPad("g", "", mp, 2, 1, 0)
	m.setButton(id, 1, true)
	if m.Axis(id, AxisRightTrigger) != 32767 {
		t.Error("button trigger")
	}
}

func TestConcurrentAccess(t *testing.T) {
	m, id := newTestPad(t, xboxLine, 2, 3, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 2000; i++ {
			m.setButton(id, 0, i%2 == 0)
			m.setAxis(id, 0, int32(i), 0, 2000)
		}
	}()
	for i := 0; i < 2000; i++ {
		m.Button(id, ButtonA)
		m.Axis(id, AxisLeftX)
		m.Pads()
		m.SetDeadzone(int16(i % 100))
	}
	<-done
}
