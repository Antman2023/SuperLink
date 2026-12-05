package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"os"
	"sync/atomic"
	"syscall"
	"unsafe"
)

const (
	fsctlSetReparsePoint = 0x000900A4
	mountPointTag        = 0xA0000003
	maxReparseBufferSize = 16 * 1024
)

var (
	kernel32                     = syscall.NewLazyDLL("kernel32.dll")
	copyFileExW                  = kernel32.NewProc("CopyFileExW")
	getConsoleProcessList        = kernel32.NewProc("GetConsoleProcessList")
	getFileInformationByHandleEx = kernel32.NewProc("GetFileInformationByHandleEx")
)

func ownsConsole() bool {
	var processID uint32
	count, _, _ := getConsoleProcessList.Call(uintptr(unsafe.Pointer(&processID)), 1)
	return count == 1
}

// These helpers receive absolute drive paths. The prefix enables long Windows paths.
func nativePath(path string) (*uint16, error) {
	return syscall.UTF16PtrFromString("\\\\?\\" + path)
}

func moveWithoutReplacing(from, to string) error {
	source, err := nativePath(from)
	if err != nil {
		return err
	}
	destination, err := nativePath(to)
	if err != nil {
		return err
	}
	if err := syscall.MoveFile(source, destination); err != nil {
		return &os.LinkError{Op: "move", Old: from, New: to, Err: err}
	}
	return nil
}

func copyWindowsFile(ctx context.Context, from, to string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	source, err := nativePath(from)
	if err != nil {
		return err
	}
	destination, err := nativePath(to)
	if err != nil {
		return err
	}
	const (
		copyFileFailIfExists = 1
		errorRequestAborted  = syscall.Errno(1235)
	)
	var cancel int32
	stop := context.AfterFunc(ctx, func() { atomic.StoreInt32(&cancel, 1) })
	defer stop()
	copied, _, callErr := copyFileExW.Call(uintptr(unsafe.Pointer(source)), uintptr(unsafe.Pointer(destination)),
		0, 0, uintptr(unsafe.Pointer(&cancel)), copyFileFailIfExists)
	if copied == 0 {
		if callErr == errorRequestAborted && ctx.Err() != nil {
			return ctx.Err()
		}
		return &os.LinkError{Op: "copy", Old: from, New: to, Err: callErr}
	}
	return nil
}

func setDirectoryTimes(path string, info *syscall.Win32FileAttributeData) error {
	name, err := nativePath(path)
	if err != nil {
		return err
	}
	handle, err := syscall.CreateFile(name, syscall.FILE_WRITE_ATTRIBUTES, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE,
		nil, syscall.OPEN_EXISTING, syscall.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return &os.PathError{Op: "open for timestamps", Path: path, Err: err}
	}
	defer syscall.CloseHandle(handle)
	if err := syscall.SetFileTime(handle, &info.CreationTime, &info.LastAccessTime, &info.LastWriteTime); err != nil {
		return &os.PathError{Op: "set timestamps", Path: path, Err: err}
	}
	return nil
}

func createJunction(path, target string) error {
	name, err := nativePath(path)
	if err != nil {
		return err
	}
	data, err := junctionData(target)
	if err != nil {
		return err
	}
	if err := os.Mkdir(path, 0755); err != nil {
		return err
	}

	handle, err := syscall.CreateFile(name, syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_EXISTING,
		syscall.FILE_FLAG_OPEN_REPARSE_POINT|syscall.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return &os.PathError{Op: "open for junction", Path: path, Err: err}
	}
	defer syscall.CloseHandle(handle)

	var bytesReturned uint32
	if err := syscall.DeviceIoControl(handle, fsctlSetReparsePoint, &data[0], uint32(len(data)),
		nil, 0, &bytesReturned, nil); err != nil {
		return &os.PathError{Op: "set junction", Path: path, Err: err}
	}
	return nil
}

func junctionData(target string) ([]byte, error) {
	substitute, err := syscall.UTF16FromString("\\??\\" + target)
	if err != nil {
		return nil, err
	}
	display, err := syscall.UTF16FromString(target)
	if err != nil {
		return nil, err
	}
	// A mount point stores two null-terminated UTF-16 paths after a 16-byte header.
	// Path lengths omit the terminators and offsets are relative to the path buffer.
	data := make([]byte, 16+2*(len(substitute)+len(display)))
	if len(data) > maxReparseBufferSize {
		return nil, fmt.Errorf("junction target path is too long: %q", target)
	}
	binary.LittleEndian.PutUint32(data[0:], mountPointTag)
	binary.LittleEndian.PutUint16(data[4:], uint16(len(data)-8))
	binary.LittleEndian.PutUint16(data[10:], uint16(2*(len(substitute)-1)))
	binary.LittleEndian.PutUint16(data[12:], uint16(2*len(substitute)))
	binary.LittleEndian.PutUint16(data[14:], uint16(2*(len(display)-1)))
	offset := 16
	for _, path := range [][]uint16{substitute, display} {
		for _, char := range path {
			binary.LittleEndian.PutUint16(data[offset:], char)
			offset += 2
		}
	}
	return data, nil
}
