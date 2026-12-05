//go:build gui && production

package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const smokeRootEnv = "SUPERLINK_WAILS_SMOKE_ROOT"

//go:embed scripts/gui-smoke.js
var smokeJS string

func TestMain(m *testing.M) {
	if root := os.Getenv(smokeRootEnv); root != "" {
		if err := runDesktopSmoke(root); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestWailsDesktop(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "测试资料")
	destinationRoot := filepath.Join(root, "destination")
	putFile(t, filepath.Join(source, "资料.txt"), "desktop data")
	if err := os.Mkdir(destinationRoot, 0755); err != nil {
		t.Fatal(err)
	}

	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, source)
	cmd.WaitDelay = 5 * time.Second
	cmd.Env = append(os.Environ(), smokeRootEnv+"="+root)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("desktop smoke test failed: %v\n%s", err, output)
	}

	plan := smokeDestination(source, destinationRoot)
	if err := verifyJunction(source, plan); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(source) })
	assertFile(t, filepath.Join(source, "资料.txt"), "desktop data")
	assertFile(t, filepath.Join(plan, "资料.txt"), "desktop data")
}

func smokeDestination(source, destinationRoot string) string {
	drive := filepath.VolumeName(source)
	return filepath.Join(destinationRoot, drive[:1], source[len(drive)+1:])
}

func runDesktopSmoke(root string) error {
	source := os.Args[1]
	destinationRoot := filepath.Join(root, "destination")
	destination := smokeDestination(source, destinationRoot)

	parameters, err := json.Marshal(map[string]string{
		"source": source, "destinationRoot": destinationRoot, "destination": destination,
	})
	if err != nil {
		return err
	}
	smoke := &DesktopSmoke{
		source: source, destination: destination, result: make(chan string, 1), resumeCopy: make(chan struct{}, 1),
	}
	app := newApp()
	report := app.report
	waited := false
	app.report = func(update migrationProgress) {
		report(update)
		if !waited && update.Stage == stageCopying && update.FilesCopied == 1 {
			waited = true
			<-smoke.resumeCopy
		}
	}
	appOptions := desktopOptions(app)
	appOptions.Windows = &windows.Options{WebviewUserDataPath: filepath.Join(root, "webview")}
	appOptions.Bind = append(appOptions.Bind, smoke)
	reported := make(chan string, 1)
	appOptions.OnDomReady = func(ctx context.Context) {
		runtime.WindowExecJS(ctx, "("+smokeJS+")("+string(parameters)+")")
		reported <- <-smoke.result
		runtime.Quit(ctx)
	}

	if err := wails.Run(appOptions); err != nil {
		return err
	}
	select {
	case message := <-reported:
		if message != "" {
			return errors.New(message)
		}
		return nil
	default:
		return errors.New("Wails closed before the desktop smoke test finished")
	}
}

type DesktopSmoke struct {
	source      string
	destination string
	result      chan string
	resumeCopy  chan struct{}
}

func (s *DesktopSmoke) CheckCancellation() error {
	if _, err := checkDirectory(s.source); err != nil {
		return fmt.Errorf("expected to keep the original directory after cancellation: %w", err)
	}
	if _, err := os.Lstat(s.destination); !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("expected the destination to be absent after cancellation, got %v", err)
	}
	temporary, err := filepath.Glob(filepath.Join(filepath.Dir(s.destination), ".superlink-copy-*"))
	if err != nil {
		return err
	}
	if len(temporary) > 0 {
		return fmt.Errorf("temporary copies still exist: %v", temporary)
	}
	return nil
}

func (s *DesktopSmoke) ResumeCopy() {
	s.resumeCopy <- struct{}{}
}

func (s *DesktopSmoke) Finish(message string) {
	s.result <- message
}
