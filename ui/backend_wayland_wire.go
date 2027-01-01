//go:build linux

package ui

// The Wayland wire protocol over a unix socket: messages are a 32-bit object
// id, a 32-bit word of size (high half) and opcode (low half), then the
// arguments, all in host byte order (little-endian on every Go target here).
// File descriptors travel as SCM_RIGHTS ancillary data beside the bytes.

import (
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

// Argument types for wlConn.send beyond uint32, int32, string and []byte.
type (
	// wlFixed is a signed 24.8 fixed-point number.
	wlFixed int32
	// wlFD is a file descriptor, sent as ancillary data.
	wlFD int
	// wlNewID is an untyped new_id: wl_registry.bind names the interface.
	wlNewID struct {
		iface   string
		version uint32
		id      uint32
	}
)

func (f wlFixed) float() float64 { return float64(f) / 256 }

func pad4(n int) int { return (n + 3) &^ 3 }

// wlEncode builds one message. It returns the descriptors the message carries.
func wlEncode(obj uint32, op uint16, args ...any) (msg []byte, fds []int) {
	msg = make([]byte, 8, 32)
	le := binary.LittleEndian
	for _, a := range args {
		switch v := a.(type) {
		case uint32:
			msg = le.AppendUint32(msg, v)
		case int32:
			msg = le.AppendUint32(msg, uint32(v))
		case wlFixed:
			msg = le.AppendUint32(msg, uint32(v))
		case string:
			msg = appendWlBytes(msg, []byte(v), true)
		case []byte:
			msg = appendWlBytes(msg, v, false)
		case wlNewID:
			msg = appendWlBytes(msg, []byte(v.iface), true)
			msg = le.AppendUint32(msg, v.version)
			msg = le.AppendUint32(msg, v.id)
		case wlFD:
			fds = append(fds, int(v))
		default:
			panic("ui: unsupported Wayland argument type")
		}
	}
	le.PutUint32(msg, obj)
	le.PutUint32(msg[4:], uint32(len(msg))<<16|uint32(op))
	return msg, fds
}

// appendWlBytes appends a string (with its NUL) or an array: the length, the
// bytes, then zeros up to a multiple of four.
func appendWlBytes(msg, b []byte, str bool) []byte {
	n := len(b)
	if str {
		n++
	}
	msg = binary.LittleEndian.AppendUint32(msg, uint32(n))
	msg = append(msg, b...)
	if str {
		msg = append(msg, 0)
	}
	for len(msg)%4 != 0 {
		msg = append(msg, 0)
	}
	return msg
}

// wlDecoder reads the arguments of one message; a short or malformed message
// sets bad and makes every later read return zero.
type wlDecoder struct {
	b   []byte
	fds *[]int // the connection's received descriptors
	bad bool
}

func (d *wlDecoder) u32() uint32 {
	if len(d.b) < 4 {
		d.bad, d.b = true, nil
		return 0
	}
	v := binary.LittleEndian.Uint32(d.b)
	d.b = d.b[4:]
	return v
}

func (d *wlDecoder) i32() int32        { return int32(d.u32()) }
func (d *wlDecoder) fixed() wlFixed    { return wlFixed(d.u32()) }
func (d *wlDecoder) object() uint32    { return d.u32() }
func (d *wlDecoder) newObject() uint32 { return d.u32() }

// array reads a length-prefixed byte array.
func (d *wlDecoder) array() []byte {
	n := int(d.u32())
	if d.bad || n > len(d.b) || pad4(n) > len(d.b) {
		d.bad, d.b = true, nil
		return nil
	}
	v := d.b[:n:n]
	d.b = d.b[pad4(n):]
	return v
}

// str reads a string, without its NUL.
func (d *wlDecoder) str() string {
	return strings.TrimSuffix(string(d.array()), "\x00")
}

// fd takes the next received descriptor, or -1 if there is none.
func (d *wlDecoder) fd() int {
	if d.fds == nil || len(*d.fds) == 0 {
		d.bad = true
		return -1
	}
	fd := (*d.fds)[0]
	*d.fds = (*d.fds)[1:]
	return fd
}

// wlHandler receives one event of an object: its opcode and arguments.
type wlHandler func(op uint16, d *wlDecoder)

// wlConn is the socket, the output queue, and the table that maps object ids
// to their event handlers. Not safe for concurrent use.
type wlConn struct {
	fd   int
	rbuf []byte
	rfds []int
	wbuf []byte
	objs map[uint32]wlHandler
	next uint32 // the next client object id
	err  error  // the first read or write failure
}

func newWlConn(fd int) *wlConn {
	return &wlConn{fd: fd, objs: map[uint32]wlHandler{}, next: 2}
}

// wlSocketPath is the compositor's socket: WAYLAND_DISPLAY, relative to
// XDG_RUNTIME_DIR unless absolute.
func wlSocketPath() (string, error) {
	d := os.Getenv("WAYLAND_DISPLAY")
	if d == "" {
		return "", errors.New("ui: WAYLAND_DISPLAY is not set")
	}
	if filepath.IsAbs(d) {
		return d, nil
	}
	rt := os.Getenv("XDG_RUNTIME_DIR")
	if rt == "" {
		return "", errors.New("ui: XDG_RUNTIME_DIR is not set")
	}
	return filepath.Join(rt, d), nil
}

// wlDial connects to the compositor.
func wlDial() (*wlConn, error) {
	path, err := wlSocketPath()
	if err != nil {
		return nil, err
	}
	fd, err := unix.Socket(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	if err := unix.Connect(fd, &unix.SockaddrUnix{Name: path}); err != nil {
		_ = unix.Close(fd)
		return nil, errors.New("ui: cannot connect to the Wayland compositor: " + err.Error())
	}
	return newWlConn(fd), nil
}

// newID allocates an object id whose events go to h (nil to ignore them).
func (c *wlConn) newID(h wlHandler) uint32 {
	id := c.next
	c.next++
	if h != nil {
		c.objs[id] = h
	}
	return id
}

// send queues a request. A request with descriptors goes out at once (after
// everything queued before it) so they are not delayed.
func (c *wlConn) send(obj uint32, op uint16, args ...any) {
	msg, fds := wlEncode(obj, op, args...)
	if len(fds) == 0 {
		c.wbuf = append(c.wbuf, msg...)
		return
	}
	c.flush()
	if c.err != nil {
		return
	}
	oob := unix.UnixRights(fds...)
	for len(msg) > 0 {
		n, err := unix.SendmsgN(c.fd, msg, oob, nil, unix.MSG_NOSIGNAL)
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			c.err = err
			return
		}
		msg, oob = msg[n:], nil
	}
}

// flush writes the queued requests.
func (c *wlConn) flush() {
	for len(c.wbuf) > 0 && c.err == nil {
		n, err := unix.SendmsgN(c.fd, c.wbuf, nil, nil, unix.MSG_NOSIGNAL)
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			c.err = err
			return
		}
		c.wbuf = c.wbuf[n:]
	}
	c.wbuf = c.wbuf[:0]
}

// fill reads what the socket has without blocking, keeping bytes and
// descriptors. It reports whether anything arrived.
func (c *wlConn) fill() bool {
	if c.err != nil {
		return false
	}
	var buf [65536]byte
	oob := make([]byte, unix.CmsgSpace(4*28))
	for {
		n, oobn, _, _, err := unix.Recvmsg(c.fd, buf[:], oob, unix.MSG_DONTWAIT|unix.MSG_CMSG_CLOEXEC)
		switch {
		case err == unix.EINTR:
			continue
		case err == unix.EAGAIN:
			return false
		case err != nil:
			c.err = err
			return false
		case n == 0:
			c.err = io.EOF
			return false
		}
		if oobn > 0 {
			if msgs, err := unix.ParseSocketControlMessage(oob[:oobn]); err == nil {
				for i := range msgs {
					if fds, err := unix.ParseUnixRights(&msgs[i]); err == nil {
						c.rfds = append(c.rfds, fds...)
					}
				}
			}
		}
		c.rbuf = append(c.rbuf, buf[:n]...)
		return true
	}
}

// dispatch hands every complete message read so far to its object's handler.
func (c *wlConn) dispatch() {
	for len(c.rbuf) >= 8 {
		obj := binary.LittleEndian.Uint32(c.rbuf)
		w := binary.LittleEndian.Uint32(c.rbuf[4:])
		size, op := int(w>>16), uint16(w)
		if size < 8 {
			c.err = errors.New("ui: malformed Wayland message")
			return
		}
		if len(c.rbuf) < size {
			return
		}
		body := c.rbuf[8:size]
		c.rbuf = c.rbuf[size:]
		if h := c.objs[obj]; h != nil {
			h(op, &wlDecoder{b: body, fds: &c.rfds})
		}
	}
	if len(c.rbuf) == 0 {
		c.rbuf = nil
	}
}

// close closes the socket and any descriptors never taken.
func (c *wlConn) close() {
	for _, fd := range c.rfds {
		_ = unix.Close(fd)
	}
	c.rfds = nil
	if c.fd >= 0 {
		_ = unix.Close(c.fd)
		c.fd = -1
	}
	if c.err == nil {
		c.err = io.ErrClosedPipe
	}
}
