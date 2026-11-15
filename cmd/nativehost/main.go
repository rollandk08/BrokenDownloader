// Native Messaging host: stdout is reserved for framed protocol messages.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/brokendownloader/flux/internal/browser"
	"github.com/brokendownloader/flux/internal/ipc"
	"github.com/brokendownloader/flux/internal/native"
	"github.com/brokendownloader/flux/internal/platform"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

func run() error {
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	exe, e = filepath.Abs(exe)
	if e != nil {
		return e
	}
	service, e := browser.NewService(platform.DataDir(), exe)
	if e != nil {
		return e
	}
	extension, browsers, e := service.Authenticate(os.Args[1:])
	if e != nil {
		return e
	}
	identity := native.Identity{ExtensionID: extension, BrowserIDs: browsers}
	if len(browsers) == 1 {
		identity.BrowserID = browsers[0]
	}
	return native.Serve(context.Background(), os.Stdin, os.Stdout, identity, func(ctx context.Context, op string, p any) (json.RawMessage, error) {
		if op == "open" || op == "open.progress" {
			var args []string
			if op == "open.progress" {
				args = append(args, "--background")
			}
			cmd := exec.Command(filepath.Join(filepath.Dir(exe), "BrokenDownloader.exe"), args...)
			if err := cmd.Start(); err != nil {
				return nil, fmt.Errorf("could not open BrokenDownloader")
			}
			_ = cmd.Process.Release()
			return json.RawMessage(`{"opened":true}`), nil
		}
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		return ipc.Call(ctx, op, p)
	})
}
func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, "BrokenDownloader bridge:", e)
		os.Exit(1)
	}
}
