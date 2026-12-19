//go:build gui

package main

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"golang.org/x/sys/windows"
)

//go:embed frontend
var frontend embed.FS

func main() {
	app := newApp()
	if err := wails.Run(desktopOptions(app)); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
}

func newApp() *App {
	app := &App{started: make(chan struct{})}
	app.report = func(progress migrationProgress) {
		runtime.EventsEmit(app.ctx, "superlink:progress", progress)
	}
	return app
}

func desktopOptions(app *App) *options.App {
	// The embedded frontend directory is part of every GUI build.
	assets, _ := fs.Sub(frontend, "frontend")
	return &options.App{
		Title:            "SuperLink",
		Width:            820,
		Height:           630,
		MinWidth:         620,
		MinHeight:        510,
		BackgroundColour: options.NewRGB(246, 248, 246),
		AssetServer:      &assetserver.Options{Assets: assets},
		OnStartup:        app.startup,
		OnBeforeClose:    app.beforeClose,
		DragAndDrop:      &options.DragAndDrop{EnableFileDrop: true},
		Bind:             []interface{}{app},
	}
}

type GUISettings struct {
	Version         string `json:"version"`
	Source          string `json:"source"`
	DestinationRoot string `json:"destinationRoot"`
}

type GUIPlan struct {
	ID          uint64 `json:"id"`
	Source      string `json:"source"`
	Destination string `json:"destination"`
}

type GUIResult struct {
	Canceled bool `json:"canceled"`
}

type App struct {
	ctx     context.Context
	started chan struct{}
	report  func(migrationProgress)

	mu      sync.Mutex
	plan    *migration
	planID  uint64
	running bool
	closing bool
	cancel  context.CancelFunc
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	close(a.started)
}

func (a *App) beforeClose(_ context.Context) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.running {
		return true
	}
	a.closing = true
	return false
}

func (a *App) Settings() (GUISettings, error) {
	executable, err := os.Executable()
	if err != nil {
		return GUISettings{}, fmt.Errorf("find executable: %w", err)
	}
	settings := GUISettings{Version: version, DestinationRoot: filepath.Dir(executable)}
	if len(os.Args) == 2 && filepath.IsAbs(os.Args[1]) {
		settings.Source = os.Args[1]
	}
	return settings, nil
}

func (a *App) SystemLanguage() string {
	languages, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	if err != nil || len(languages) == 0 {
		return ""
	}
	return languages[0]
}

func (a *App) ChooseFolder(kind, current, language string) (string, error) {
	dialog := runtime.OpenDialogOptions{}
	switch kind {
	case "source":
		dialog.Title = "Choose source folder"
		if language == "zh" {
			dialog.Title = "选择源目录"
		}
	case "destination":
		dialog.Title = "Choose destination"
		if language == "zh" {
			dialog.Title = "选择保存位置"
		}
		dialog.CanCreateDirectories = true
	default:
		return "", errors.New("Unknown folder type")
	}

	if isDrivePath(current) {
		if info, err := os.Stat(current); err == nil && info.IsDir() {
			dialog.DefaultDirectory = current
		}
	}
	<-a.started
	return runtime.OpenDirectoryDialog(a.ctx, dialog)
}

func (a *App) Preview(source, destinationRoot string) (GUIPlan, error) {
	a.mu.Lock()
	if a.running || a.closing {
		a.mu.Unlock()
		return GUIPlan{}, errors.New("Cannot check paths right now")
	}
	// Don't block window close on a potentially long directory scan.
	a.plan = nil
	a.planID++
	id := a.planID
	a.mu.Unlock()
	if !isDrivePath(source) || !isDrivePath(destinationRoot) {
		return GUIPlan{}, errors.New("Choose a full local path with a drive letter, e.g. C:\\Data")
	}
	plan, err := planMigration(source, destinationRoot)
	if err != nil {
		return GUIPlan{}, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closing || id != a.planID {
		return GUIPlan{}, errors.New("The preview expired. Check the paths again.")
	}
	a.plan = &plan
	return GUIPlan{ID: a.planID, Source: plan.source, Destination: plan.destination}, nil
}

func (a *App) Migrate(id uint64) (GUIResult, error) {
	a.mu.Lock()
	if a.running || a.closing {
		a.mu.Unlock()
		return GUIResult{}, errors.New("Cannot start a move right now")
	}
	if a.plan == nil || a.planID != id {
		a.mu.Unlock()
		return GUIResult{}, errors.New("The preview expired. Check the paths again.")
	}

	ctx, cancel := context.WithCancel(context.Background())
	plan := *a.plan
	a.cancel = cancel
	a.plan = nil
	a.running = true
	a.mu.Unlock()
	defer func() {
		cancel()
		a.mu.Lock()
		a.running = false
		a.cancel = nil
		a.mu.Unlock()
	}()

	<-a.started
	err := plan.relocate(ctx, func(update migrationProgress) {
		if update.Stage == stageSwitching {
			a.mu.Lock()
			a.cancel = nil
			a.mu.Unlock()
		}
		if a.report != nil {
			a.report(update)
		}
	})
	if err == context.Canceled {
		return GUIResult{Canceled: true}, nil
	}
	return GUIResult{}, err
}

func (a *App) CancelMigration(id uint64) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancel == nil || a.planID != id {
		return false
	}
	a.cancel()
	a.cancel = nil
	return true
}
