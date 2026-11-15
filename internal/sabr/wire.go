// Package sabr implements bounded SABR/UMP VOD transfer from an explicitly
// shared browser playback request. It neither generates nor bypasses tokens.
package sabr

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
)

type field struct {
	key   uint64
	value uint64
	data  []byte
}
type message []field

func decode(b []byte) (message, error) {
	var m message
	for len(b) > 0 {
		k, n := binary.Uvarint(b)
		if n <= 0 || k>>3 == 0 {
			return nil, errors.New("protobuf inválido")
		}
		b = b[n:]
		f := field{key: k}
		switch k & 7 {
		case 0:
			v, n := binary.Uvarint(b)
			if n <= 0 {
				return nil, io.ErrUnexpectedEOF
			}
			f.value = v
			b = b[n:]
		case 1, 5:
			n := 8
			if k&7 == 5 {
				n = 4
			}
			if len(b) < n {
				return nil, io.ErrUnexpectedEOF
			}
			f.data = b[:n]
			b = b[n:]
		case 2:
			v, n := binary.Uvarint(b)
			if n <= 0 || v > uint64(len(b)-n) {
				return nil, io.ErrUnexpectedEOF
			}
			b = b[n:]
			f.data = b[:v]
			b = b[v:]
		default:
			return nil, errors.New("wire type no compatible")
		}
		m = append(m, f)
		if len(m) > 8192 {
			return nil, errors.New("demasiados campos")
		}
	}
	return m, nil
}
func (m message) encode() []byte {
	var b []byte
	for _, f := range m {
		b = binary.AppendUvarint(b, f.key)
		switch f.key & 7 {
		case 0:
			b = binary.AppendUvarint(b, f.value)
		case 2:
			b = binary.AppendUvarint(b, uint64(len(f.data)))
			b = append(b, f.data...)
		default:
			b = append(b, f.data...)
		}
	}
	return b
}
func (m message) num(n int) uint64 {
	for _, f := range m {
		if f.key == uint64(n<<3) {
			return f.value
		}
	}
	return 0
}
func (m message) bytes(n int) []byte {
	for _, f := range m {
		if f.key == uint64(n<<3|2) {
			return f.data
		}
	}
	return nil
}
func (m message) without(ns ...int) message {
	out := message{}
	for _, f := range m {
		keep := true
		for _, n := range ns {
			if f.key>>3 == uint64(n) {
				keep = false
			}
		}
		if keep {
			out = append(out, f)
		}
	}
	return out
}
func (m message) number(n int, v uint64) message {
	return append(m.without(n), field{key: uint64(n << 3), value: v})
}
func (m message) blob(n int, b []byte) message {
	return append(m, field{key: uint64(n<<3 | 2), data: b})
}
func umpInt(r *bufio.Reader) (uint32, error) {
	b, e := r.ReadByte()
	if e != nil {
		return 0, e
	}
	if b < 128 {
		return uint32(b), nil
	}
	n, mask := 1, byte(63)
	if b >= 192 {
		n, mask = 2, 31
	}
	if b >= 224 {
		n, mask = 3, 15
	}
	if b >= 240 {
		n, mask = 4, 0
	}
	v := uint32(b & mask)
	shift := uint(7 - n)
	if n == 4 {
		shift = 0
	}
	for i := 0; i < n; i++ {
		x, e := r.ReadByte()
		if e != nil {
			return 0, io.ErrUnexpectedEOF
		}
		v |= uint32(x) << shift
		shift += 8
	}
	return v, nil
}
