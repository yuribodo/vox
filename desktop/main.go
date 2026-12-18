//go:build gtk3

// Command vox-desktop is the Vox desktop app: the main window and the
// recording overlay, both rendering desktop/frontend on top of the bridge.
//
// It builds only with -tags gtk3, Wails on GTK 3 and WebKitGTK 4.1 (see
// `make desktop`), so `go test ./...` here needs neither the toolkit nor a
// built frontend.
package main

import (
	"context"
	"embed"
	"io/fs"
	"log"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/yuribodo/vox/desktop/bridge"
)

//go:embed all:frontend/dist
var dist embed.FS

//go:embed icon.png
var icon []byte

// App is what the frontend can call (src/vox/engine.ts, by name).
type App struct {
	b   *bridge.Bridge
	win *application.WebviewWindow // the main window
	ov  *overlay
}

func (a *App) Snapshot() bridge.Snapshot { return a.b.Snapshot() }

// Toggle starts or stops a dictation from a button in the app. Only setup's
// practice pastes into the app on purpose (here); otherwise the main window
// hides first so the text goes to the window that was active before it.
func (a *App) Toggle(here bool) error {
	if here {
		return a.b.Toggle()
	}
	hidden := false
	err := a.b.ToggleAway(func() { hidden = true; a.win.Hide() })
	if err != nil && hidden {
		a.win.Show() // no take started: don't leave the user without the window
	}
	return err
}

// PasteAgain pastes a history entry into the window that was active before
// the app's, hiding the main window first like Toggle.
func (a *App) PasteAgain(id string) error {
	hidden := false
	err := a.b.PasteAgain(id, func() { hidden = true; a.win.Hide() })
	if err != nil && hidden {
		a.win.Show()
	}
	return err
}

// FitOverlay sizes the overlay window to its card (src/overlay/main.tsx).
func (a *App) FitOverlay(height int) { a.ov.fit(height) }

func (a *App) Cancel() error                                      { return a.b.Cancel() }
func (a *App) SetMic(id string) error                             { return a.b.SetMic(id) }
func (a *App) DeleteHistory(ctx context.Context, id string) error { return a.b.DeleteHistory(ctx, id) }
func (a *App) ClearHistory(ctx context.Context) error             { return a.b.ClearHistory(ctx) }
func (a *App) SetConfig(key, value string) error                  { return a.b.SetConfig(key, value) }
func (a *App) UnsetConfig(key string) error                       { return a.b.UnsetConfig(key) }
func (a *App) AddWord(word string) error                          { return a.b.AddWord(word) }
func (a *App) RemoveWord(word string) error                       { return a.b.RemoveWord(word) }
func (a *App) AddReplacement(heard, wanted string) error          { return a.b.AddReplacement(heard, wanted) }
func (a *App) RemoveReplacement(heard string) error               { return a.b.RemoveReplacement(heard) }

func main() {
	// The binary lives in the checkout, next to the scripts the shortcuts run.
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil {
		log.Fatal(err)
	}
	scripts := filepath.Join(filepath.Dir(exe), "scripts")
	if _, err := os.Stat(filepath.Join(scripts, "vox-desktop-toggle.sh")); err != nil {
		log.Fatalf("vox-desktop must stay in the Vox checkout, next to scripts/: %v", err)
	}
	assets, err := fs.Sub(dist, "frontend/dist")
	if err != nil {
		log.Fatal(err)
	}
	b := bridge.New(scripts)
	api := &App{b: b}

	var win *application.WebviewWindow
	open := func() {
		win.Show()
		win.Focus()
	}
	app := application.New(application.Options{
		Name:        "Vox",
		Description: "Private, local dictation",
		Icon:        icon,
		Services:    []application.Service{application.NewService(api)},
		Assets:      application.AssetOptions{Handler: application.BundledAssetFileServer(assets)},
		Linux:       application.LinuxOptions{DisableQuitOnLastWindowClosed: true, ProgramName: "vox-desktop"},
		// Starting it again (a launcher or a keyboard shortcut) reopens the window.
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID:               "io.github.yuribodo.vox",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) { open() },
		},
	})

	win = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:      "main",
		Title:     "Vox",
		URL:       "/",
		Width:     1100,
		Height:    720,
		MinWidth:  820,
		MinHeight: 560,
		Linux:     application.LinuxWindow{Icon: icon},
	})
	api.win = win
	// Closing only hides it: the app and the overlay keep running.
	win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		win.Hide()
		e.Cancel()
	})

	ov := newOverlay(app)
	api.ov = ov
	esc := &escGrab{}
	escPressed = func() {
		if err := b.Cancel(); err != nil {
			log.Printf("vox-desktop: Esc: %v", err)
		}
	}
	follow := func() {
		state := overlayState(b.Snapshot())
		ov.update(state)
		esc.set(state == bridge.Listening)
	}

	menu := app.NewMenu()
	menu.Add("Open Vox").OnClick(func(*application.Context) { open() })
	menu.AddSeparator()
	menu.Add("Quit Vox").OnClick(func(*application.Context) { app.Quit() })
	app.SystemTray.New().SetIcon(icon).SetMenu(menu).OnClick(open)

	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		follow() // Run emits only changes
		// Tells the controller to leave the Flow Bar to this overlay (VOX_UI=app).
		go func() {
			if err := b.Announce(); err != nil {
				log.Printf("vox-desktop: the Flow Bar stays on: %v", err)
			}
		}()
		go b.Run(app.Context(), func(e bridge.Event) {
			app.Event.Emit(e.Name, e.Data)
			if e.Name == bridge.EventState || e.Name == bridge.EventConfig {
				follow()
			}
		})
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

// overlayState is the state the overlay shows: idle unless VOX_UI=app, the
// setting that makes the controller leave the Flow Bar to this overlay; with
// both on screen the user would see two overlays for one dictation. As in
// load_vox_env, a variable already in the environment wins over the file.
func overlayState(s bridge.Snapshot) bridge.State {
	ui, set := os.LookupEnv("VOX_UI")
	if !set {
		ui = s.Config["VOX_UI"]
	}
	if ui != "app" {
		return bridge.Idle
	}
	return s.State
}
