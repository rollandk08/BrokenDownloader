package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/brokendownloader/flux/internal/browser"
	"github.com/brokendownloader/flux/internal/engine"
	"github.com/brokendownloader/flux/internal/ipc"
	"github.com/brokendownloader/flux/internal/platform"
	"github.com/brokendownloader/flux/internal/service"
	"github.com/brokendownloader/flux/internal/store"
	"os"
	"os/signal"
	"path/filepath"
)

func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, "Flux engine:", e)
		os.Exit(1)
	}
}
func run() error {
	if e := platform.Prepare(); e != nil {
		return e
	}
	unlock, e := platform.Lock()
	if e != nil {
		return e
	}
	defer unlock()
	s, e := store.Open(filepath.Join(platform.DataDir(), "brokendownloader.sqlite"))
	if e != nil {
		return e
	}
	defer s.Close()
	eng, e := engine.New(s, filepath.Join(platform.DataDir(), "partials"))
	if e != nil {
		return e
	}
	defer eng.Close()
	exe, _ := os.Executable()
	b, e := browser.NewService(platform.DataDir(), filepath.Join(filepath.Dir(exe), "BrokenDownloader.NativeHost.exe"))
	if e != nil {
		return e
	}
	if e = b.SetPersistence(func() ([]byte, error) {
		var raw string
		err := s.DB().QueryRow("SELECT value FROM app_settings WHERE key='browser_config'").Scan(&raw)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, os.ErrNotExist
		}
		return []byte(raw), err
	}, func(raw []byte) error {
		_, err := s.DB().Exec("INSERT INTO app_settings(key,value) VALUES('browser_config',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", string(raw))
		return err
	}); e != nil {
		return e
	}
	svc := service.New(s, eng, b)
	if _, e = svc.Check(); e != nil {
		return e
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	closeIPC, e := ipc.Serve(ctx, func(request context.Context, operation string, payload json.RawMessage) (any, error) {
		if operation == "engine.shutdown" {
			cancel()
			return map[string]bool{"stopping": true}, nil
		}
		return svc.Handle(request, operation, payload)
	})
	if e != nil {
		return e
	}
	defer closeIPC()
	go svc.Run(ctx)
	<-ctx.Done()
	return nil
}
