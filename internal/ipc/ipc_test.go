package ipc

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestIPCAuthenticationAndMutationOnce(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FLUX_DATA_DIR", dir)
	var calls atomic.Int32
	close, e := Serve(context.Background(), func(_ context.Context, op string, _ json.RawMessage) (any, error) {
		if op == "health" {
			return map[string]string{"status": "online"}, nil
		}
		calls.Add(1)
		return nil, errors.New("expected business error")
	})
	if e != nil {
		t.Fatal(e)
	}
	defer close()
	if _, e = Call(context.Background(), "mutate", nil); e == nil {
		t.Fatal("business failure swallowed")
	}
	if calls.Load() != 1 {
		t.Fatalf("mutation repeated %d times", calls.Load())
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "engine-endpoint.json"))
	var ep Endpoint
	json.Unmarshal(raw, &ep)
	for _, tc := range []struct {
		token, origin, body string
		status              int
	}{{"", "", `{}`, 403}, {ep.Token, "https://evil.example", `{}`, 403}, {ep.Token, "", `{"version":1,"operation":"health","x":1}`, 400}, {ep.Token, "", `{"version":1,"operation":"health"} {}`, 400}} {
		req, _ := http.NewRequest("POST", "http://"+ep.Address+"/v1/command", strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+tc.token)
		req.Header.Set("Origin", tc.origin)
		res, e := http.DefaultClient.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		io.Copy(io.Discard, res.Body)
		res.Body.Close()
		if res.StatusCode != tc.status {
			t.Fatalf("HTTP %d != %d", res.StatusCode, tc.status)
		}
	}
}
