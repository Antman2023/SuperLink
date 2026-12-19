package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

var errSourceChanged = errors.New("source changed during migration")

type sourceEntry struct {
	attributes uint32
	created    syscall.Filetime
	modified   syscall.Filetime
	changed    int64
	size       uint64
	fileID     uint64
}

type sourceSnapshot map[string]sourceEntry

func (snapshot sourceSnapshot) copyDirectory(ctx context.Context, source, destination, relative string, paths pathCheck, onCopied func(uint64)) error {
	info, err := checkDirectory(source)
	if err != nil {
		return err
	}
	data := info.Sys().(*syscall.Win32FileAttributeData)
	snapshot[relative] = directoryEntry(data)
	if err := os.Mkdir(destination, 0755); err != nil {
		return err
	}
	entries, err := os.ReadDir(source)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		from := filepath.Join(source, entry.Name())
		// Also guard entries created after the preflight scan.
		if err := paths.check(from, entry.Name()); err != nil {
			return err
		}
		if !isWin32Name(entry.Name()) {
			return fmt.Errorf("unsupported path component: %q", from)
		}
		to := filepath.Join(destination, entry.Name())
		child := filepath.Join(relative, entry.Name())
		entryInfo, err := entry.Info()
		if err != nil {
			return err
		}
		switch {
		case attributes(entryInfo)&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0:
			return fmt.Errorf("reparse points are unsupported: %q", from)
		case entryInfo.IsDir():
			if err := snapshot.copyDirectory(ctx, from, to, child, paths, onCopied); err != nil {
				return err
			}
		case entryInfo.Mode().IsRegular():
			state, err := inspectSourceFile(ctx, from, to)
			if err != nil {
				return err
			}
			snapshot[child] = state
			if onCopied != nil {
				onCopied(state.size)
			}
		default:
			return fmt.Errorf("unsupported file type: %q", from)
		}
	}
	return setDirectoryTimes(destination, data)
}

func (snapshot sourceSnapshot) verify(root string) error {
	visited := 0
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		expected, exists := snapshot[relative]
		if !exists {
			return fmt.Errorf("%w: added %q", errSourceChanged, relative)
		}

		var current sourceEntry
		if entry.IsDir() {
			info, err := entry.Info()
			if err != nil {
				return err
			}
			current = directoryEntry(info.Sys().(*syscall.Win32FileAttributeData))
		} else {
			current, err = inspectSourceFile(context.Background(), path, "")
			if err != nil {
				return err
			}
		}
		if current != expected {
			return fmt.Errorf("%w: %q", errSourceChanged, relative)
		}
		visited++
		return nil
	})
	if err != nil {
		return err
	}
	if visited != len(snapshot) {
		return fmt.Errorf("%w: entries disappeared", errSourceChanged)
	}
	return nil
}

func directoryEntry(data *syscall.Win32FileAttributeData) sourceEntry {
	return sourceEntry{attributes: data.FileAttributes, created: data.CreationTime, modified: data.LastWriteTime}
}

// inspectSourceFile denies write and delete sharing while reading the file's
// identity and timestamps. When destination is set, it also holds the handle
// through the copy so the file cannot change between inspection and copying.
func inspectSourceFile(ctx context.Context, path, destination string) (sourceEntry, error) {
	name, err := nativePath(path)
	if err != nil {
		return sourceEntry{}, err
	}
	handle, err := syscall.CreateFile(name, syscall.GENERIC_READ, syscall.FILE_SHARE_READ, nil,
		syscall.OPEN_EXISTING, syscall.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return sourceEntry{}, &os.PathError{Op: "open source for stable read", Path: path, Err: err}
	}
	defer syscall.CloseHandle(handle)

	var info syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(handle, &info); err != nil {
		return sourceEntry{}, &os.PathError{Op: "read source information", Path: path, Err: err}
	}
	if info.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return sourceEntry{}, fmt.Errorf("reparse points are unsupported: %q", path)
	}

	changed, err := fileChangeTime(handle)
	if err != nil {
		return sourceEntry{}, &os.PathError{Op: "read source change time", Path: path, Err: err}
	}
	state := sourceEntry{
		attributes: info.FileAttributes,
		created:    info.CreationTime,
		modified:   info.LastWriteTime,
		changed:    changed,
		size:       uint64(info.FileSizeHigh)<<32 | uint64(info.FileSizeLow),
		fileID:     uint64(info.FileIndexHigh)<<32 | uint64(info.FileIndexLow),
	}
	if destination != "" {
		if err := copyWindowsFile(ctx, path, destination); err != nil {
			return sourceEntry{}, err
		}
	}
	return state, nil
}

func fileChangeTime(handle syscall.Handle) (int64, error) {
	const fileBasicInfo = 0
	// FILE_BASIC_INFO contains four LARGE_INTEGER timestamps and a DWORD
	// attribute field. Padding keeps the buffer at the Windows ABI size.
	var info struct {
		created    int64
		accessed   int64
		written    int64
		changed    int64
		attributes uint32
		_          uint32
	}
	success, _, err := getFileInformationByHandleEx.Call(uintptr(handle), fileBasicInfo,
		uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info))
	if success == 0 {
		return 0, err
	}
	return info.changed, nil
}
