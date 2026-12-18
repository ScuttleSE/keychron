// Package via talks to a keyboard over the VIA raw HID protocol.
package via

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Keychron's USB vendor ID.
const VendorID = 0x3434

// VIA raw HID usage page 0xFF60, usage 0x61, as found in report descriptors.
var rawUsage = []byte{0x06, 0x60, 0xFF, 0x09, 0x61}

const reportSize = 32

// Command IDs from quantum/via.h.
const (
	cmdGetProtocolVersion = 0x01
	cmdSetKeycode         = 0x05
	cmdMacroGetCount      = 0x0C
	cmdMacroGetBufferSize = 0x0D
	cmdMacroGetBuffer     = 0x0E
	cmdMacroSetBuffer     = 0x0F
	cmdGetLayerCount      = 0x11
	cmdGetBuffer          = 0x12
	cmdGetEncoder         = 0x14
	cmdSetEncoder         = 0x15
	cmdUnhandled          = 0xFF
)

// Device is an open VIA raw HID interface.
type Device struct {
	Path      string
	ProductID uint16
	f         *os.File
	Timeout   time.Duration
}

// Find returns the hidraw path and product ID of the first Keychron device
// with a VIA raw HID interface.
func Find() (string, uint16, error) {
	return find("/sys/class/hidraw")
}

func find(sysDir string) (string, uint16, error) {
	entries, err := os.ReadDir(sysDir)
	if err != nil {
		return "", 0, err
	}
	sawKeychron := false
	for _, e := range entries {
		dir := filepath.Join(sysDir, e.Name(), "device")
		uevent, err := os.ReadFile(filepath.Join(dir, "uevent"))
		if err != nil {
			continue
		}
		var bus, vid, pid uint32
		for _, line := range strings.Split(string(uevent), "\n") {
			if v, ok := strings.CutPrefix(line, "HID_ID="); ok {
				fmt.Sscanf(v, "%x:%x:%x", &bus, &vid, &pid)
			}
		}
		if vid != VendorID {
			continue
		}
		sawKeychron = true
		desc, err := os.ReadFile(filepath.Join(dir, "report_descriptor"))
		if err != nil || !bytes.Contains(desc, rawUsage) {
			continue
		}
		return filepath.Join("/dev", e.Name()), uint16(pid), nil
	}
	if sawKeychron {
		return "", 0, errors.New("keyboard found, but it has no VIA interface (firmware without VIA_ENABLE?)")
	}
	return "", 0, errors.New("no Keychron keyboard found")
}

// Open finds and opens the keyboard.
func Open() (*Device, error) {
	path, pid, err := Find()
	if err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			return nil, fmt.Errorf("%w (add the udev rule from the README)", err)
		}
		return nil, err
	}
	return &Device{Path: path, ProductID: pid, f: f, Timeout: time.Second}, nil
}

// Close closes the device.
func (d *Device) Close() error { return d.f.Close() }

// call sends a command and returns the 32-byte response.
func (d *Device) call(args ...byte) ([]byte, error) {
	req := make([]byte, reportSize+1) // leading report ID 0
	copy(req[1:], args)
	if _, err := d.f.Write(req); err != nil {
		return nil, fmt.Errorf("write: %w", err)
	}
	resp := make([]byte, reportSize)
	deadline := time.Now().Add(d.Timeout)
	for {
		_ = d.f.SetReadDeadline(deadline)
		n, err := d.f.Read(resp)
		if err != nil {
			return nil, fmt.Errorf("read: %w", err)
		}
		if n > 0 && resp[0] == args[0] {
			return resp, nil
		}
		if n > 0 && resp[0] == cmdUnhandled {
			return nil, fmt.Errorf("command 0x%02X not supported by firmware", args[0])
		}
		// Skip stray reports (other commands' responses).
	}
}

// ProtocolVersion returns the VIA protocol version.
func (d *Device) ProtocolVersion() (uint16, error) {
	r, err := d.call(cmdGetProtocolVersion)
	if err != nil {
		return 0, err
	}
	return uint16(r[1])<<8 | uint16(r[2]), nil
}

// encoderProtocol is the first VIA protocol version with the encoder
// commands (0x14, 0x15).
const encoderProtocol = 12

// HasEncoders reports whether the firmware can read and write encoder
// (knob) keycodes, and returns the VIA protocol version.
func (d *Device) HasEncoders() (bool, uint16, error) {
	v, err := d.ProtocolVersion()
	return v >= encoderProtocol, v, err
}

// LayerCount returns the number of dynamic keymap layers.
func (d *Device) LayerCount() (int, error) {
	r, err := d.call(cmdGetLayerCount)
	if err != nil {
		return 0, err
	}
	return int(r[1]), nil
}

// readBuffer reads n bytes from a buffer command (keymap or macro).
func (d *Device) readBuffer(cmd byte, n int) ([]byte, error) {
	out := make([]byte, 0, n)
	for off := 0; off < n; off += 28 {
		size := min(28, n-off)
		r, err := d.call(cmd, byte(off>>8), byte(off), byte(size))
		if err != nil {
			return nil, err
		}
		out = append(out, r[4:4+size]...)
	}
	return out, nil
}

// Keymap returns keycodes indexed [layer][row][col].
func (d *Device) Keymap(layers, rows, cols int) ([][][]uint16, error) {
	buf, err := d.readBuffer(cmdGetBuffer, layers*rows*cols*2)
	if err != nil {
		return nil, err
	}
	km := make([][][]uint16, layers)
	for l := range km {
		km[l] = make([][]uint16, rows)
		for r := range km[l] {
			km[l][r] = make([]uint16, cols)
			for c := range km[l][r] {
				i := ((l*rows+r)*cols + c) * 2
				km[l][r][c] = uint16(buf[i])<<8 | uint16(buf[i+1])
			}
		}
	}
	return km, nil
}

// Encoder returns the keycode for an encoder direction on a layer.
func (d *Device) Encoder(layer, id int, clockwise bool) (uint16, error) {
	cw := byte(0)
	if clockwise {
		cw = 1
	}
	r, err := d.call(cmdGetEncoder, byte(layer), byte(id), cw)
	if err != nil {
		return 0, err
	}
	return uint16(r[4])<<8 | uint16(r[5]), nil
}

// SetKeycode writes one key in the dynamic keymap (stored in EEPROM).
func (d *Device) SetKeycode(layer, row, col int, code uint16) error {
	_, err := d.call(cmdSetKeycode, byte(layer), byte(row), byte(col), byte(code>>8), byte(code))
	return err
}

// SetEncoder writes one encoder direction in the dynamic keymap.
func (d *Device) SetEncoder(layer, id int, clockwise bool, code uint16) error {
	cw := byte(0)
	if clockwise {
		cw = 1
	}
	_, err := d.call(cmdSetEncoder, byte(layer), byte(id), cw, byte(code>>8), byte(code))
	return err
}

// MacroCount returns the number of dynamic macro slots.
func (d *Device) MacroCount() (int, error) {
	r, err := d.call(cmdMacroGetCount)
	if err != nil {
		return 0, err
	}
	return int(r[1]), nil
}

// MacroBufferSize returns the size of the dynamic macro buffer in bytes.
func (d *Device) MacroBufferSize() (int, error) {
	r, err := d.call(cmdMacroGetBufferSize)
	if err != nil {
		return 0, err
	}
	return int(r[1])<<8 | int(r[2]), nil
}

// MacroBuffer reads the whole dynamic macro buffer.
func (d *Device) MacroBuffer() ([]byte, error) {
	size, err := d.MacroBufferSize()
	if err != nil {
		return nil, err
	}
	return d.readBuffer(cmdMacroGetBuffer, size)
}

// SetMacroBuffer writes data to the start of the macro buffer and zeroes
// the rest, so the buffer ends with NUL as QMK requires.
func (d *Device) SetMacroBuffer(data []byte) error {
	size, err := d.MacroBufferSize()
	if err != nil {
		return err
	}
	if len(data) >= size {
		return fmt.Errorf("macros need %d bytes, the keyboard has %d", len(data)+1, size)
	}
	buf := make([]byte, size)
	copy(buf, data)
	for off := 0; off < size; off += 28 {
		n := min(28, size-off)
		args := append([]byte{cmdMacroSetBuffer, byte(off >> 8), byte(off), byte(n)}, buf[off:off+n]...)
		if _, err := d.call(args...); err != nil {
			return err
		}
	}
	return nil
}

// Macros returns the macros as raw byte strings, one per slot.
func (d *Device) Macros() ([][]byte, error) {
	count, err := d.MacroCount()
	if err != nil {
		return nil, err
	}
	buf, err := d.MacroBuffer()
	if err != nil {
		return nil, err
	}
	return SplitMacros(buf, count), nil
}

// SplitMacros splits a macro buffer into count NUL-terminated macros.
func SplitMacros(buf []byte, count int) [][]byte {
	out := make([][]byte, 0, count)
	for len(out) < count {
		i := bytes.IndexByte(buf, 0)
		if i < 0 {
			out = append(out, append([]byte(nil), buf...))
			buf = nil
			continue
		}
		out = append(out, append([]byte(nil), buf[:i]...))
		buf = buf[i+1:]
	}
	return out
}
