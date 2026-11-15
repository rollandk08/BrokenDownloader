package main

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"slices"
	"sync/atomic"
	"time"

	"github.com/brokendownloader/flux/internal/ipc"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed assets
var frontend embed.FS

type DesktopService struct {
	app           *application.App
	window        *application.WebviewWindow
	progress      *application.WebviewWindow
	activeRequest atomic.Uint32
}

func (s *DesktopService) OpenActiveDownloads() {
	s.activeRequest.Add(1)
	s.window.UnMinimise()
	s.window.Show()
	s.window.Maximise()
	if s.progress != nil {
		s.progress.UnMaximise()
		s.progress.Hide()
	}
	s.window.Focus()
	s.app.Event.Emit("ui:show-active")
}

func (s *DesktopService) ActiveDownloadsRequest() uint32 {
	return s.activeRequest.Load()
}

func (s *DesktopService) Snapshot() (json.RawMessage, error) {
	return s.Command("snapshot", "{}")
}

func (s *DesktopService) Command(operation, payload string) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	return ipc.Call(ctx, operation, json.RawMessage(payload))
}

func (s *DesktopService) ChooseDirectory() (string, error) {
	return s.app.Dialog.OpenFile().AttachToWindow(s.window).SetTitle("Carpeta de descargas").
		CanChooseFiles(false).CanChooseDirectories(true).CanCreateDirectories(true).PromptForSingleSelection()
}

func (s *DesktopService) ChooseExecutable() (string, error) {
	return s.app.Dialog.OpenFile().AttachToWindow(s.window).SetTitle("Ejecutable del navegador").
		AddFilter("Aplicación de Windows", "*.exe").PromptForSingleSelection()
}

func (s *DesktopService) OpenExtensionPage(id string) error {
	data, err := s.Command("browsers.list", "{}")
	if err != nil {
		return err
	}
	var browsers []struct{ ID, Family, Executable string }
	if err = json.Unmarshal(data, &browsers); err != nil {
		return err
	}
	for _, b := range browsers {
		if b.ID != id || b.Executable == "" {
			continue
		}
		page := "chrome://extensions/"
		switch {
		case b.Family == "firefox":
			page = "about:debugging#/runtime/this-firefox"
		case b.ID == "edge":
			page = "edge://extensions/"
		case b.ID == "opera" || b.ID == "opera-gx":
			page = "opera://extensions/"
		case b.Family != "chromium":
			return errors.New("browser integration is unavailable")
		}
		cmd := exec.Command(b.Executable, page)
		if err = cmd.Start(); err != nil {
			return err
		}
		return cmd.Process.Release()
	}
	return errors.New("browser executable is unavailable")
}

func brokenDownloaderIcon() []byte {
	canvas := image.NewRGBA(image.Rect(0, 0, 64, 64))
	draw.Draw(canvas, canvas.Bounds(), image.NewUniform(color.RGBA{R: 0, G: 122, B: 204, A: 255}), image.Point{}, draw.Src)
	white := image.NewUniform(color.White)
	draw.Draw(canvas, image.Rect(28, 13, 36, 38), white, image.Point{}, draw.Src)
	for i := range 13 {
		draw.Draw(canvas, image.Rect(19+i, 31+i, 45-i, 32+i), white, image.Point{}, draw.Src)
	}
	draw.Draw(canvas, image.Rect(16, 47, 48, 52), white, image.Point{}, draw.Src)
	var buffer bytes.Buffer
	_ = png.Encode(&buffer, canvas)
	return buffer.Bytes()
}

func main() {
	assets, err := fs.Sub(frontend, "assets")
	if err != nil {
		log.Fatal(err)
	}
	service := &DesktopService{}
	icon := brokenDownloaderIcon()
	var minimizeToTray atomic.Bool
	var exiting atomic.Bool
	app := application.New(application.Options{
		Name:        "BrokenDownloader",
		Description: "Gestor de descargas para Windows",
		Icon:        icon,
		Assets:      application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		Services:    []application.Service{application.NewService(service)},
		SingleInstance: &application.SingleInstanceOptions{UniqueID: "com.brokendownloader.desktop", OnSecondInstanceLaunch: func(data application.SecondInstanceData) {
			if slices.Contains(data.Args, "--background") {
				return
			}
			if service.window != nil {
				service.window.UnMinimise()
				service.window.Show()
				service.window.Focus()
			}
		}},
	})
	service.app = app
	background := len(os.Args) > 1 && os.Args[1] == "--background"
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "main", Title: "BrokenDownloader", Width: 1280, Height: 800,
		MinWidth: 660, MinHeight: 490, Hidden: background,
		BackgroundColour: application.NewRGB(30, 30, 30),
	})
	service.window = window
	progress := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "download-progress", Title: "BrokenDownloader · Descarga", URL: "/?view=progress",
		Width: 390, Height: 230, MinWidth: 340, MinHeight: 195, Hidden: true, AlwaysOnTop: true,
		BackgroundColour: application.NewRGB(30, 30, 30),
	})
	service.progress = progress
	progress.OnWindowEvent(events.Common.WindowMaximise, func(*application.WindowEvent) {
		service.OpenActiveDownloads()
	})
	progress.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if !exiting.Load() {
			e.Cancel()
			progress.Hide()
		}
	})
	show := func() { window.UnMinimise(); window.Show(); window.Focus() }
	tray := app.SystemTray.New().SetIcon(icon).OnClick(show)
	tray.SetTooltip("BrokenDownloader")
	menu := app.Menu.New()
	menu.Add("Mostrar BrokenDownloader").OnClick(func(*application.Context) { show() })
	menu.Add("Cerrar ventana y mantener el motor").OnClick(func(*application.Context) { exiting.Store(true); app.Quit() })
	menu.Add("Detener motor y salir").OnClick(func(*application.Context) {
		go func() {
			if _, err := service.Command("engine.shutdown", "{}"); err != nil {
				app.Event.Emit("engine:error", err.Error())
				return
			}
			exiting.Store(true)
			app.Quit()
		}()
	})
	tray.SetMenu(menu)
	window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if !exiting.Load() && minimizeToTray.Load() {
			e.Cancel()
			window.Hide()
		}
	})
	window.OnWindowEvent(events.Common.WindowMinimise, func(*application.WindowEvent) {
		if minimizeToTray.Load() {
			window.Hide()
		}
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		go publishSnapshots(ctx, app, progress, &minimizeToTray)
	})
	if err = app.Run(); err != nil {
		log.Fatal(err)
	}
}

func publishSnapshots(ctx context.Context, app *application.App, progress *application.WebviewWindow, minimize *atomic.Bool) {
	ticker := time.NewTicker(850 * time.Millisecond)
	defer ticker.Stop()
	var previous []byte
	var previousError string
	var downloads progressVisibility
	for {
		req, cancel := context.WithTimeout(ctx, 8*time.Second)
		data, err := ipc.Call(req, "snapshot", nil)
		cancel()
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			if err.Error() != previousError {
				previousError = err.Error()
				app.Event.Emit("engine:error", previousError)
			}
		} else {
			downloads.update(progress, data, time.Now())
			if previousError != "" || !bytes.Equal(previous, data) {
				var settings struct {
					Settings struct {
						MinimizeToTray bool `json:"minimizeToTray"`
					} `json:"settings"`
				}
				if json.Unmarshal(data, &settings) == nil {
					minimize.Store(settings.Settings.MinimizeToTray)
				}
				app.Event.Emit("engine:snapshot", string(data))
				previous = data
			}
			previousError = ""
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
