package native

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"testing"
)

type oneByte struct{ io.Reader }

func (r oneByte) Read(b []byte) (int, error) {
	if len(b) > 1 {
		b = b[:1]
	}
	return r.Reader.Read(b)
}
func TestFramingPartialReadsAndUnicode(t *testing.T) {
	var b bytes.Buffer
	if e := WriteFrame(&b, map[string]string{"name": "canción"}); e != nil {
		t.Fatal(e)
	}
	v, e := ReadFrame(oneByte{&b})
	if e != nil || !json.Valid(v) {
		t.Fatalf("%s %v", v, e)
	}
}
func TestFrameBoundsAndTruncation(t *testing.T) {
	for _, n := range []uint32{0, MaxMessage + 1, ^uint32(0)} {
		var h [4]byte
		binary.LittleEndian.PutUint32(h[:], n)
		if _, e := ReadFrame(bytes.NewReader(h[:])); e == nil {
			t.Fatal("accepted oversized frame")
		}
	}
	if _, e := ReadFrame(bytes.NewReader([]byte{3, 0, 0, 0, 'x'})); !errors.Is(e, io.ErrUnexpectedEOF) {
		t.Fatal(e)
	}
}
func TestValidationStopsIPC(t *testing.T) {
	for _, s := range []string{
		`{"version":2,"id":"1","operation":"health"}`,
		`{"version":1,"id":"1","operation":"add","payload":{"urls":["file:///C:/secret"]}}`,
		`{"version":1,"id":"1","operation":"add","payload":{"urls":["https://user:password@example.com/"]}}`,
		`{"version":1,"id":"1","operation":"add","payload":{"urls":["https://example.com/"],"headers":{"Cookie":"secret"}}}`,
		`{"version":1,"id":"1","operation":"add","payload":{"urls":["https://example.com/"],"filename":"../x"}}`,
		`{"version":1,"id":"1","operation":"browsers.register","payload":{}}`,
		`{"version":1,"id":"1","operation":"browser.heartbeat","payload":{"browserId":"edge","extensionId":"x","version":"1"}}`,
		`{"version":1,"id":"1","operation":"health"} {}`,
	} {
		r := Dispatch(context.Background(), []byte(s), Identity{BrowserID: "chrome", ExtensionID: "x"}, func(context.Context, string, any) (json.RawMessage, error) {
			t.Fatal("unexpected IPC")
			return nil, nil
		})
		if r.OK || r.Error == "" {
			t.Fatal(s)
		}
	}
}
func TestForwardOwnIdentityAndAction(t *testing.T) {
	r := Dispatch(context.Background(), []byte(`{"version":1,"id":"abc","operation":"add","payload":{"urls":["https://example.com/a"]}}`), Identity{BrowserID: "edge", ExtensionID: "x"}, func(_ context.Context, op string, p any) (json.RawMessage, error) {
		a := p.(AddPayload)
		if op != "add" || a.Browser != "edge" || a.Source != "browser" {
			t.Fatal(a)
		}
		return json.RawMessage(`{"accepted":true}`), nil
	})
	if !r.OK || r.ID != "abc" {
		t.Fatal(r)
	}
}
