package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

type migration struct {
	source      string
	destination string
	sourceInfo  os.FileInfo
}

func planMigration(input, executableDir string) (migration, error) {
	if input == "" {
		return migration{}, errors.New("source folder is required")
	}
	source, err := filepath.Abs(input)
	if err != nil {
		return migration{}, fmt.Errorf("resolve source: %w", err)
	}
	drive := filepath.VolumeName(source)
	if !isDrivePath(source) || filepath.Dir(source) == source {
		return migration{}, fmt.Errorf("choose a data folder on a local drive: %q", source)
	}
	executableDir, err = filepath.Abs(executableDir)
	if err != nil {
		return migration{}, fmt.Errorf("resolve executable directory: %w", err)
	}
	if !isDrivePath(executableDir) {
		return migration{}, fmt.Errorf("place SuperLink on a local drive: %q", executableDir)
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

	destination := filepath.Join(executableDir, drive[:1], source[len(drive)+1:])
	if err := checkAncestors(filepath.Dir(destination), sourceInfo); err != nil {
		return migration{}, fmt.Errorf("check destination path: %w", err)
	}
	if _, err := os.Lstat(destination); !errors.Is(err, os.ErrNotExist) {
		if err != nil {
			return migration{}, fmt.Errorf("check destination: %w", err)
		}
		return migration{}, fmt.Errorf("destination already exists: %q", destination)
	}
	return migration{source: source, destination: destination, sourceInfo: sourceInfo}, nil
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

func (m migration) relocate(progress io.Writer) error {
	if err := checkAncestors(filepath.Dir(m.source), nil); err != nil {
		return fmt.Errorf("check source path: %w", err)
	}
	if err := m.checkSource(m.source); err != nil {
		return err
	}

	destinationParent := filepath.Dir(m.destination)
	if err := checkAncestors(destinationParent, m.sourceInfo); err != nil {
		return fmt.Errorf("check destination path: %w", err)
	}
	if err := os.MkdirAll(destinationParent, 0755); err != nil {
		return fmt.Errorf("create destination parent: %w", err)
	}
	staging, err := os.MkdirTemp(destinationParent, ".superlink-copy-")
	if err != nil {
		return fmt.Errorf("create staging directory: %w", err)
	}
	defer os.RemoveAll(staging)

	backupDir, err := os.MkdirTemp(filepath.Dir(m.source), ".superlink-backup-")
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
	fmt.Fprintln(progress, "Copying directory...")
	if err := copyDirectory(m.source, stagedData); err != nil {
		return fmt.Errorf("copy source: %w", err)
	}

	if err := m.checkSource(m.source); err != nil {
		return err
	}

	if err := moveWithoutReplacing(stagedData, m.destination); err != nil {
		return fmt.Errorf("publish destination: %w", err)
	}
	if err := verifyJunction(link, m.destination); err != nil {
		return fmt.Errorf("verify prepared junction (copy remains at %q): %w", m.destination, err)
	}
	fmt.Fprintf(progress, "Temporary source backup: %s\n", backup)
	if err := m.installJunction(backup, link); err != nil {
		return fmt.Errorf("install directory junction (copy remains at %q): %w", m.destination, err)
	}
	if err := verifyJunction(m.source, m.destination); err != nil {
		return fmt.Errorf("verify installed junction (source backup remains at %q): %w", backup, err)
	}
	if err := os.RemoveAll(backup); err != nil {
		return fmt.Errorf("migration completed, but backup cleanup failed at %q: %w", backup, err)
	}
	return nil
}

func copyDirectory(source, destination string) error {
	info, err := checkDirectory(source)
	if err != nil {
		return err
	}
	if err := os.Mkdir(destination, 0755); err != nil {
		return err
	}
	entries, err := os.ReadDir(source)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		from := filepath.Join(source, entry.Name())
		if !isWin32Name(entry.Name()) {
			return fmt.Errorf("unsupported path component: %q", from)
		}
		to := filepath.Join(destination, entry.Name())
		entryInfo, err := entry.Info()
		if err != nil {
			return err
		}
		switch {
		case attributes(entryInfo)&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0:
			return fmt.Errorf("reparse points are unsupported: %q", from)
		case entryInfo.IsDir():
			err = copyDirectory(from, to)
		case entryInfo.Mode().IsRegular():
			err = copyWindowsFile(from, to)
		default:
			return fmt.Errorf("unsupported file type: %q", from)
		}
		if err != nil {
			return err
		}
	}
	data := info.Sys().(*syscall.Win32FileAttributeData)
	return setDirectoryTimes(destination, data)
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

func (m migration) installJunction(backup, link string) error {
	if err := moveWithoutReplacing(m.source, backup); err != nil {
		return fmt.Errorf("back up source: %w", err)
	}

	installErr := m.checkSource(backup)
	if installErr == nil {
		installErr = moveWithoutReplacing(link, m.source)
	}
	if installErr == nil {
		return nil
	}
	if restoreErr := moveWithoutReplacing(backup, m.source); restoreErr != nil {
		return errors.Join(installErr, fmt.Errorf("restore source from %q: %w", backup, restoreErr))
	}
	return fmt.Errorf("original path restored: %w", installErr)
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
