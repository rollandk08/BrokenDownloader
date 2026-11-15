package sabr

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"io"
	"testing"
)

func TestUMPIntegerBoundaries(t *testing.T) {
	for _, n := range []uint32{0, 127, 128, 16383, 16384, 2097151, 2097152, 268435455, 268435456, 4294967295} {
		var encoded []byte
		switch {
		case n < 128:
			encoded = []byte{byte(n)}
		case n < 16384:
			encoded = []byte{128 | byte(n&63), byte(n >> 6)}
		case n < 2097152:
			encoded = []byte{192 | byte(n&31), byte(n >> 5), byte(n >> 13)}
		case n < 268435456:
			encoded = []byte{224 | byte(n&15), byte(n >> 4), byte(n >> 12), byte(n >> 20)}
		default:
			encoded = binary.LittleEndian.AppendUint32([]byte{240}, n)
		}
		got, e := umpInt(bufio.NewReader(bytes.NewReader(encoded)))
		if e != nil || got != n {
			t.Fatalf("%d: %d %v", n, got, e)
		}
		if len(encoded) > 1 {
			_, e = umpInt(bufio.NewReader(bytes.NewReader(encoded[:len(encoded)-1])))
			if e != io.ErrUnexpectedEOF {
				t.Fatal("truncated integer accepted")
			}
		}
	}
}
func TestProtobufMalformed(t *testing.T) {
	for _, b := range [][]byte{{0}, {0x80}, {0x0a, 0xff, 0x7f}, {0x0d, 1}, {0x0b}, {0x08, 0x80}} {
		if _, e := decode(b); e == nil {
			t.Fatalf("accepted %x", b)
		}
	}
	original := message{}.number(1, 123).blob(19, message{}.blob(2, []byte("sensitive")).encode())
	m, e := decode(original.encode())
	if e != nil || m.num(1) != 123 {
		t.Fatal(e)
	}
	if !bytes.Equal(original.encode(), m.encode()) {
		t.Fatal("unknown fields changed")
	}
}
func TestCaptureRejectsUntrustedOrigins(t *testing.T) {
	for _, raw := range []string{"http://r1.googlevideo.com/videoplayback?sabr=1", "https://googlevideo.com.evil.test/videoplayback?sabr=1", "https://r1.googlevideo.com:444/videoplayback?sabr=1", "https://u:p@r1.googlevideo.com/videoplayback?sabr=1", "https://r1.googlevideo.com/other?sabr=1"} {
		if ValidURL(raw) {
			t.Fatal(raw)
		}
	}
	if !ValidURL("https://r1.googlevideo.com/videoplayback?sabr=1") {
		t.Fatal("valid host rejected")
	}
}
