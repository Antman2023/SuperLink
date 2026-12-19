package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

type migration struct {
	source      string
	destination string
	sourceInfo  os.FileInfo
}

type migrationStage string

const (
	stageCopying   migrationStage = "copying"
	stageSwitching migrationStage = "switching"
	stageCleaning  migrationStage = "cleaning"
)

type migrationProgress struct {
	Stage       migrationStage `json:"stage"`
	Backup      string         `json:"backup,omitempty"`
	FilesCopied uint64         `json:"filesCopied"`
	BytesCopied uint64         `json:"bytesCopied"`
}

func planMigration(input, destinationRoot string) (migration, error) {
	if input == "" {
		return migration{}, errors.New("source folder is required")
	}
	if err := checkRootLength("source path", input); err != nil {
		return migration{}, err
	}
	if err := checkRootLength("destination path", destinationRoot); err != nil {
		return migration{}, err
	}
	source, err := filepath.Abs(input)
	if err != nil {
		return migration{}, fmt.Errorf("resolve source: %w", err)
	}
	drive := filepath.VolumeName(source)
	if !isDrivePath(source) || filepath.Dir(source) == source {
		return migration{}, fmt.Errorf("choose a data folder on a local drive: %q", source)
	}
	destinationRoot, err = filepath.Abs(destinationRoot)
	if err != nil {
		return migration{}, fmt.Errorf("resolve destination root: %w", err)
	}
	if !isDrivePath(destinationRoot) {
		return migration{}, fmt.Errorf("choose a destination folder on a local drive: %q", destinationRoot)
	}
	if err := checkRootLength("source path", source); err != nil {
		return migration{}, err
	}
	if err := checkAncestors(filepath.Dir(source), nil); err != nil {
		return migration{}, fmt.Errorf("check source path: %w", err)
	}
	sourceInfo, err := checkDirectory(source)
	if err != nil {
		return migration{}, fmt.Errorf("check source: %w", err)
	}
	if attributes(sourceInfo)&(syscall.FILE_ATTRIBUTE_HIDDEN|syscall.FILE_ATTRIBUTE_SYSTEM) != 0 {
		return migration{}, fmt.Errorf("source is a hidden or system folder: %q", source)
	}
	// FileInfo returned by Lstat loads its file identity lazily on Windows.
	if !os.SameFile(sourceInfo, sourceInfo) {
		return migration{}, fmt.Errorf("could not identify source directory: %q", source)
	}

	destination := filepath.Join(destinationRoot, drive[:1], source[len(drive)+1:])
	if n := units(destination); n > maxJunctionUnits {
		return migration{}, lengthError("junction target path", destination, n, maxJunctionUnits)
	}
	if err := checkAncestors(filepath.Dir(destination), sourceInfo); err != nil {
		return migration{}, fmt.Errorf("check destination path: %w", err)
	}
	if err := checkDestinationAvailable(destination); err != nil {
		return migration{}, err
	}
	plan := migration{source: source, destination: destination, sourceInfo: sourceInfo}
	if err := plan.paths().scan(context.Background()); err != nil {
		return migration{}, err
	}
	return plan, nil
}

func checkDestinationAvailable(path string) error {
	if _, err := os.Lstat(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("check destination: %w", err)
	}
	return fmt.Errorf("destination already exists: %q", path)
}

func isDrivePath(path string) bool {
	drive := filepath.VolumeName(path)
	if len(drive) != 2 || drive[1] != ':' || !filepath.IsAbs(path) {
		return false
	}
	for _, part := range strings.Split(path[3:], "\\") {
		if !isWin32Name(part) {
			return false
		}
	}
	return true
}

func isWin32Name(name string) bool {
	// Win32 strips these suffixes, while extended-length paths preserve them.
	return !strings.HasSuffix(name, ".") && !strings.HasSuffix(name, " ")
}

func attributes(info os.FileInfo) uint32 {
	return info.Sys().(*syscall.Win32FileAttributeData).FileAttributes
}

func checkDirectory(path string) (os.FileInfo, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if attributes(info)&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return nil, fmt.Errorf("reparse points are unsupported: %q", path)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("expected a directory: %q", path)
	}
	return info, nil
}

func checkAncestors(path string, source os.FileInfo) error {
	for {
		info, err := checkDirectory(path)
		switch {
		case errors.Is(err, os.ErrNotExist):
		case err != nil:
			return err
		case source != nil && os.SameFile(info, source):
			return fmt.Errorf("destination is inside the source directory: %q", path)
		}
		parent := filepath.Dir(path)
		if parent == path {
			return nil
		}
		path = parent
	}
}

func (m migration) relocate(ctx context.Context, report func(migrationProgress)) (result error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	if report == nil {
		report = func(migrationProgress) {}
	}
	if err := checkAncestors(filepath.Dir(m.source), nil); err != nil {
		return fmt.Errorf("check source path: %w", err)
	}
	if err := m.checkSource(m.source); err != nil {
		return err
	}

	// The tree may have changed while the user reviewed the preview.
	paths := m.paths()
	if err := paths.scan(ctx); err != nil {
		return err
	}

	destinationParent := filepath.Dir(m.destination)
	if err := checkAncestors(destinationParent, m.sourceInfo); err != nil {
		return fmt.Errorf("check destination path: %w", err)
	}
	if err := checkDestinationAvailable(m.destination); err != nil {
		return err
	}
	if err := os.MkdirAll(destinationParent, 0755); err != nil {
		return fmt.Errorf("create destination parent: %w", err)
	}
	staging, err := os.MkdirTemp(destinationParent, copyPrefix)
	if err != nil {
		return fmt.Errorf("create staging directory: %w", err)
	}
	defer func() {
		if err := os.RemoveAll(staging); err != nil {
			result = errors.Join(result, fmt.Errorf("remove temporary copy %q: %w", staging, err))
		}
	}()

	backupDir, err := os.MkdirTemp(filepath.Dir(m.source), backupPrefix)
	if err != nil {
		return fmt.Errorf("reserve backup directory: %w", err)
	}
	defer os.Remove(backupDir)
	backup := filepath.Join(backupDir, "original")
	link := filepath.Join(backupDir, "junction")
	defer os.Remove(link)
	if err := createJunction(link, m.destination); err != nil {
		return fmt.Errorf("prepare directory junction: %w", err)
	}

	stagedData := filepath.Join(staging, "data")
	snapshot := make(sourceSnapshot)
	progress := migrationProgress{Stage: stageCopying}
	report(progress)
	var nextUpdate time.Time
	onCopied := func(size uint64) {
		progress.FilesCopied++
		progress.BytesCopied += size
		now := time.Now()
		if !now.Before(nextUpdate) {
			report(progress)
			nextUpdate = now.Add(200 * time.Millisecond)
		}
	}
	if err := snapshot.copyDirectory(ctx, m.source, stagedData, ".", paths, onCopied); err != nil {
		if errors.Is(err, context.Canceled) {
			return context.Canceled
		}
		return fmt.Errorf("copy source: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := m.checkSource(m.source); err != nil {
		return err
	}

	progress.Stage, progress.Backup = stageSwitching, backup
	report(progress)
	// The GUI disables cancellation synchronously when switching is reported.
	// Honor any cancellation accepted before that transition.
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := m.installJunction(backup, link, stagedData, snapshot); err != nil {
		return fmt.Errorf("install directory junction: %w", err)
	}
	if err := verifyJunction(m.source, m.destination); err != nil {
		return fmt.Errorf("verify installed junction (source backup remains at %q): %w", backup, err)
	}
	progress.Stage = stageCleaning
	report(progress)
	if err := os.RemoveAll(backup); err != nil {
		return fmt.Errorf("migration completed, but backup cleanup failed at %q: %w", backup, err)
	}
	return nil
}

func (m migration) checkSource(path string) error {
	info, err := checkDirectory(path)
	if err != nil {
		return fmt.Errorf("check original directory: %w", err)
	}
	if !os.SameFile(m.sourceInfo, info) {
		return fmt.Errorf("original directory was replaced: %q", path)
	}
	return nil
}

func (m migration) installJunction(backup, link, stagedData string, snapshot sourceSnapshot) error {
	if err := moveWithoutReplacing(m.source, backup); err != nil {
		return fmt.Errorf("back up source: %w", err)
	}

	if err := m.publishJunction(backup, link, stagedData, snapshot); err != nil {
		if restoreErr := moveWithoutReplacing(backup, m.source); restoreErr != nil {
			return errors.Join(err, fmt.Errorf("restore source from %q: %w", backup, restoreErr))
		}
		return fmt.Errorf("original path restored: %w", err)
	}
	return nil
}

func (m migration) publishJunction(backup, link, stagedData string, snapshot sourceSnapshot) error {
	if err := m.checkSource(backup); err != nil {
		return err
	}
	// Check the original after detaching its old path so applications using that
	// path cannot reopen its files between validation and the junction swap.
	if err := snapshot.verify(backup); err != nil {
		return fmt.Errorf("verify source copy: %w", err)
	}
	if err := moveWithoutReplacing(stagedData, m.destination); err != nil {
		return fmt.Errorf("publish destination: %w", err)
	}
	if err := verifyJunction(link, m.destination); err != nil {
		return fmt.Errorf("verify prepared junction (copy remains at %q): %w", m.destination, err)
	}
	if err := moveWithoutReplacing(link, m.source); err != nil {
		return fmt.Errorf("activate junction (copy remains at %q): %w", m.destination, err)
	}
	return nil
}

func verifyJunction(link, destination string) error {
	linkInfo, err := os.Lstat(link)
	if err != nil {
		return err
	}
	if attributes(linkInfo)&syscall.FILE_ATTRIBUTE_REPARSE_POINT == 0 {
		return fmt.Errorf("expected a directory junction at %q", link)
	}
	actual, err := os.Stat(link)
	if err != nil {
		return err
	}
	expected, err := checkDirectory(destination)
	if err != nil {
		return err
	}
	if !os.SameFile(actual, expected) {
		return fmt.Errorf("junction %q does not point to %q", link, destination)
	}
	return nil
}
