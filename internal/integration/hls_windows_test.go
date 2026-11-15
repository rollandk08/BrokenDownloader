package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/brokendownloader/flux/internal/browser"
	"github.com/brokendownloader/flux/internal/ipc"
	"github.com/brokendownloader/flux/internal/model"
	"github.com/brokendownloader/flux/internal/native"
)

// Exercises the release binaries without writing registry entries or touching an installed product.
func TestHLSReleaseNativeBridge(t *testing.T) {
	engine := os.Getenv("FLUX_ENGINE_TEST_BINARY")
	if engine == "" {
		t.Skip("set FLUX_ENGINE_TEST_BINARY to the staged engine binary")
	}
	root := t.TempDir()
	data := filepath.Join(root, "data")
	t.Setenv("FLUX_DATA_DIR", data)
	if err := os.Mkdir(data, 0700); err != nil {
		t.Fatal(err)
	}
	const extension = "hkgddpcmchkhhplpacmlhoadbcioppli"
	config, err := json.Marshal(browser.Config{Version: 1, Registrations: map[string]browser.Registration{
		"brave": {
			BrowserID: "brave", ExtensionID: extension,
			Manifest:    filepath.Join(data, "native-hosts", "chromium.json"),
			RegistryKey: `HKCU\Software\Google\Chrome\NativeMessagingHosts\` + browser.HostName,
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(browser.ConfigPath(data), config, 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	proc := hiddenCommand(engine)
	if err = proc.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = proc.Process.Kill(); _ = proc.Wait() }()
	var settings model.Settings
	for {
		if raw, err := ipc.CallExisting(ctx, "settings.get", nil); err == nil {
			if err = json.Unmarshal(raw, &settings); err != nil {
				t.Fatal(err)
			}
			break
		}
		if ctx.Err() != nil {
			t.Fatal(ctx.Err())
		}
		time.Sleep(50 * time.Millisecond)
	}
	settings.DownloadDirectory = filepath.Join(root, "downloads")
	if _, err = ipc.CallExisting(ctx, "settings.update", settings); err != nil {
		t.Fatal(err)
	}
	packet := append([]byte{0x47}, make([]byte, 187)...)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/bridge.m3u8":
			fmt.Fprint(w, "#EXTM3U\n#EXTINF:2,\nsegment.ts\n#EXTINF:2,\nsegment.ts\n#EXT-X-ENDLIST\n")
		case "/segment.ts":
			_, _ = w.Write(packet)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	host := filepath.Join(filepath.Dir(engine), "BrokenDownloader.NativeHost.exe")
	manifest := srv.URL + "/bridge.m3u8"
	probe := callNativeHost(t, host, extension, fmt.Appendf(nil, `{"version":1,"id":"probe","operation":"hls.inspect","payload":{"url":%q}}`, manifest))
	var choices []struct{ Stream string }
	if err = json.Unmarshal(probe.Result, &choices); err != nil || len(choices) != 1 || choices[0].Stream != "hls-ts" {
		t.Fatalf("unexpected HLS probe: %s %v", probe.Result, err)
	}
	added := callNativeHost(t, host, extension, fmt.Appendf(nil, `{"version":1,"id":"stream","operation":"add","payload":{"urls":[%q],"stream":"hls-ts","browser":"brave"}}`, manifest))
	var streams []model.Download
	if err = json.Unmarshal(added.Result, &streams); err != nil || len(streams) != 1 || streams[0].Directory != filepath.Join(settings.DownloadDirectory, "Videos") || streams[0].Filename != "bridge.ts" {
		t.Fatalf("unexpected HLS queue reply: %s %v", added.Result, err)
	}
	path := filepath.Join(settings.DownloadDirectory, "Videos", "bridge.ts")
	for ctx.Err() == nil {
		if _, err := os.Stat(path); err == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	assertContents(t, path, bytes.Repeat(packet, 2))
	t.Log("Staged Native Messaging host inspected and queued HLS; engine assembled the expected bytes")
}

func callNativeHost(t *testing.T, host, extension string, msg []byte) native.Response {
	t.Helper()
	var input bytes.Buffer
	if err := native.WriteFrame(&input, json.RawMessage(msg)); err != nil {
		t.Fatal(err)
	}
	cmd := hiddenCommand(host, "chrome-extension://"+extension+"/", "0")
	cmd.Stdin = &input
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	response, err := native.ReadFrame(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	var reply native.Response
	if json.Unmarshal(response, &reply) != nil || !reply.OK {
		t.Fatalf("native host reply %s", response)
	}
	return reply
}
