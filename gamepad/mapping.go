package gamepad

import (
	_ "embed"
	"errors"
	"strconv"
	"strings"
	"sync"
)

//go:embed mappings.txt
var embeddedDB string

type srcKind uint8

const (
	srcNone srcKind = iota
	srcButton
	srcAxis
	srcHat
)

// binding is where one standard control reads from.
type binding struct {
	kind   srcKind
	index  int
	mask   uint8 // srcHat
	half   int8  // srcAxis: +1 upper half only, -1 lower half only, 0 full
	invert bool  // srcAxis
}

// Mapping translates a pad's raw buttons, axes and hats (numbered the SDL
// way) to the standard layout.
type Mapping struct {
	GUID    string
	Name    string
	buttons [numButtons]binding
	axes    [numAxes]binding
}

var buttonNames = map[string]Button{
	"a": ButtonA, "b": ButtonB, "x": ButtonX, "y": ButtonY,
	"back": ButtonBack, "guide": ButtonGuide, "start": ButtonStart,
	"leftstick": ButtonLeftStick, "rightstick": ButtonRightStick,
	"leftshoulder": ButtonLeftShoulder, "rightshoulder": ButtonRightShoulder,
	"dpup": ButtonDPadUp, "dpdown": ButtonDPadDown,
	"dpleft": ButtonDPadLeft, "dpright": ButtonDPadRight,
}

var axisNames = map[string]Axis{
	"leftx": AxisLeftX, "lefty": AxisLeftY,
	"rightx": AxisRightX, "righty": AxisRightY,
	"lefttrigger": AxisLeftTrigger, "righttrigger": AxisRightTrigger,
}

// parseBinding parses the value side of an SDL mapping: b3, a1, +a2, -a2,
// a0~, h0.4.
func parseBinding(s string) (binding, error) {
	var b binding
	if s == "" {
		return b, errors.New("empty binding")
	}
	if s[0] == '+' {
		b.half = 1
		s = s[1:]
	} else if s[0] == '-' {
		b.half = -1
		s = s[1:]
	}
	if strings.HasSuffix(s, "~") {
		b.invert = true
		s = s[:len(s)-1]
	}
	if s == "" {
		return b, errors.New("bad binding")
	}
	switch s[0] {
	case 'b':
		n, err := strconv.Atoi(s[1:])
		if err != nil || n < 0 {
			return b, errors.New("bad button " + s)
		}
		b.kind, b.index = srcButton, n
	case 'a':
		n, err := strconv.Atoi(s[1:])
		if err != nil || n < 0 {
			return b, errors.New("bad axis " + s)
		}
		b.kind, b.index = srcAxis, n
	case 'h':
		dot := strings.IndexByte(s, '.')
		if dot < 0 {
			return b, errors.New("bad hat " + s)
		}
		n, err1 := strconv.Atoi(s[1:dot])
		mk, err2 := strconv.Atoi(s[dot+1:])
		if err1 != nil || err2 != nil || n < 0 || mk < 1 || mk > 15 {
			return b, errors.New("bad hat " + s)
		}
		b.kind, b.index, b.mask = srcHat, n, uint8(mk)
	default:
		return b, errors.New("bad binding " + s)
	}
	return b, nil
}

// ParseMapping parses one SDL_GameControllerDB line:
// guid,name,a:b0,leftx:a0,dpup:h0.1,... Unknown keys (platform, crc, misc1,
// paddles and so on) are ignored.
func ParseMapping(line string) (*Mapping, error) {
	f := strings.Split(strings.TrimSpace(line), ",")
	if len(f) < 2 || len(f[0]) != 32 {
		return nil, errors.New("gamepad: bad mapping line")
	}
	mp := &Mapping{GUID: strings.ToLower(f[0]), Name: f[1]}
	for _, kv := range f[2:] {
		k, v, ok := strings.Cut(strings.TrimSpace(kv), ":")
		if !ok || v == "" {
			continue
		}
		bi, isBtn := buttonNames[k]
		ai, isAx := axisNames[k]
		if !isBtn && !isAx {
			continue
		}
		b, err := parseBinding(v)
		if err != nil {
			return nil, err
		}
		if isBtn {
			mp.buttons[bi] = b
		} else {
			mp.axes[ai] = b
		}
	}
	return mp, nil
}

// parseDB parses a whole database, skipping blank lines, comments and lines
// that fail to parse.
func parseDB(text string) map[string]*Mapping {
	db := map[string]*Mapping{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' {
			continue
		}
		if mp, err := ParseMapping(line); err == nil {
			db[mp.GUID] = mp
		}
	}
	return db
}

var (
	dbOnce sync.Once
	db     map[string]*Mapping
)

// lookupMapping finds a mapping by GUID, retrying with the version field
// (bytes 12-13) zeroed.
func lookupMapping(guid string) *Mapping {
	dbOnce.Do(func() { db = parseDB(embeddedDB) })
	guid = strings.ToLower(guid)
	if mp := db[guid]; mp != nil {
		return mp
	}
	if len(guid) == 32 {
		return db[guid[:24]+"0000"+guid[28:]]
	}
	return nil
}

// axisHalfThreshold is how far an axis must move to count as a button.
const axisHalfThreshold = 16384

// raw returns the source's value as a signed axis value, and whether the
// source is digital (button or hat).
func (b binding) raw(p *pad) (v int, digital bool) {
	switch b.kind {
	case srcButton:
		if b.index < len(p.rawB) && p.rawB[b.index] {
			return 32767, true
		}
		return 0, true
	case srcHat:
		if b.index < len(p.rawH) && p.rawH[b.index]&b.mask != 0 {
			return 32767, true
		}
		return 0, true
	case srcAxis:
		if b.index >= len(p.rawA) {
			return 0, false
		}
		v = int(p.rawA[b.index])
		if b.invert {
			v = -v
		}
		return v, false
	}
	return 0, true
}

func (b binding) pressed(p *pad) bool {
	v, digital := b.raw(p)
	if b.kind == srcNone {
		return false
	}
	if digital {
		return v != 0
	}
	if b.half < 0 {
		return v < -axisHalfThreshold
	}
	return v > axisHalfThreshold
}

func (b binding) value(p *pad, trigger bool) int16 {
	if b.kind == srcNone {
		return 0
	}
	v, digital := b.raw(p)
	if digital {
		return int16(v)
	}
	switch {
	case b.half > 0:
		if v < 0 {
			v = 0
		}
	case b.half < 0:
		v = -v
		if v < 0 {
			v = 0
		}
	case trigger:
		v = (v + 32768) >> 1
	}
	if v > 32767 {
		v = 32767
	}
	if v < -32768 {
		v = -32768
	}
	return int16(v)
}

// evdev codes used for the fallback guess.
const (
	btnSouth  = 0x130
	btnEast   = 0x131
	btnNorth  = 0x133
	btnWest   = 0x134
	btnTL     = 0x136
	btnTR     = 0x137
	btnTL2    = 0x138
	btnTR2    = 0x139
	btnSelect = 0x13a
	btnStart  = 0x13b
	btnMode   = 0x13c
	btnThumbL = 0x13d
	btnThumbR = 0x13e
	btnDPadUp = 0x220 // ..0x223: up, down, left, right

	absX  = 0x00
	absY  = 0x01
	absZ  = 0x02
	absRX = 0x03
	absRY = 0x04
	absRZ = 0x05
)

// guessMapping builds an SDL-like mapping for a pad missing from the
// database. btnCodes[i] is the evdev key code of raw button i and
// axisCodes[i] the evdev ABS code of raw axis i; hats is the hat count.
func guessMapping(btnCodes, axisCodes []uint16, hats int) *Mapping {
	mp := &Mapping{}
	bidx := map[uint16]int{}
	for i, c := range btnCodes {
		bidx[c] = i
	}
	aidx := map[uint16]int{}
	for i, c := range axisCodes {
		aidx[c] = i
	}
	setBtn := func(dst Button, code uint16) {
		if i, ok := bidx[code]; ok {
			mp.buttons[dst] = binding{kind: srcButton, index: i}
		}
	}
	setBtn(ButtonA, btnSouth)
	setBtn(ButtonB, btnEast)
	setBtn(ButtonX, btnNorth)
	setBtn(ButtonY, btnWest)
	setBtn(ButtonLeftShoulder, btnTL)
	setBtn(ButtonRightShoulder, btnTR)
	setBtn(ButtonBack, btnSelect)
	setBtn(ButtonStart, btnStart)
	setBtn(ButtonGuide, btnMode)
	setBtn(ButtonLeftStick, btnThumbL)
	setBtn(ButtonRightStick, btnThumbR)
	setBtn(ButtonDPadUp, btnDPadUp)
	setBtn(ButtonDPadDown, btnDPadUp+1)
	setBtn(ButtonDPadLeft, btnDPadUp+2)
	setBtn(ButtonDPadRight, btnDPadUp+3)
	if hats > 0 && mp.buttons[ButtonDPadUp].kind == srcNone {
		mp.buttons[ButtonDPadUp] = binding{kind: srcHat, mask: 1}
		mp.buttons[ButtonDPadDown] = binding{kind: srcHat, mask: 4}
		mp.buttons[ButtonDPadLeft] = binding{kind: srcHat, mask: 8}
		mp.buttons[ButtonDPadRight] = binding{kind: srcHat, mask: 2}
	}
	setAx := func(dst Axis, code uint16) bool {
		if i, ok := aidx[code]; ok {
			mp.axes[dst] = binding{kind: srcAxis, index: i}
			return true
		}
		return false
	}
	setAx(AxisLeftX, absX)
	setAx(AxisLeftY, absY)
	setAx(AxisRightX, absRX)
	setAx(AxisRightY, absRY)
	if !setAx(AxisLeftTrigger, absZ) {
		if i, ok := bidx[btnTL2]; ok {
			mp.axes[AxisLeftTrigger] = binding{kind: srcButton, index: i}
		}
	}
	if !setAx(AxisRightTrigger, absRZ) {
		if i, ok := bidx[btnTR2]; ok {
			mp.axes[AxisRightTrigger] = binding{kind: srcButton, index: i}
		}
	}
	return mp
}
