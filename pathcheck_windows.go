package main

import (
	"context"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf16"
)

const (
	// Reserve the extended path prefix and terminating NUL.
	maxPathUnits = 32767 - len(`\\?\`) - 1
	maxNameUnits = 255
	// junctionData writes a 16-byte header, two copies of the target,
	// a four-unit NT prefix and two terminating NULs.
	maxJunctionUnits = (maxReparseBufferSize - 16 - 2*(4+2)) / 4

	copyPrefix   = ".superlink-copy-"
	backupPrefix = ".superlink-backup-"
	// os.MkdirTemp appends a decimal uint32. Budget for its longest form.
	tempSuffix = "4294967295"
)

func units(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

func lengthError(kind, path string, length, limit int) error {
	return fmt.Errorf("%s too long (%d > %d UTF-16 units): %s\n%s", kind, length, limit, filepath.Base(path), path)
}

func checkRootLength(kind, path string) error {
	if n := units(path); n > maxPathUnits {
		return lengthError(kind, path, n, maxPathUnits)
	}
	path = filepath.FromSlash(path)
	end := 0
	for _, part := range strings.Split(path, `\`) {
		end += len(part)
		if n := units(part); n > maxNameUnits {
			return lengthError("path component", path[:end], n, maxNameUnits)
		}
		end++
	}
	return nil
}

type projectedRoot struct {
	kind, path string
	length     int
}

type pathCheck struct {
	source string
	roots  []projectedRoot
}

func (m migration) paths() pathCheck {
	staging := filepath.Join(filepath.Dir(m.destination), copyPrefix+tempSuffix, "data")
	backup := filepath.Join(filepath.Dir(m.source), backupPrefix+tempSuffix, "original")
	// The prepared "junction" is a sibling of "original" of equal length.
	return pathCheck{m.source, []projectedRoot{
		{"source path", m.source, units(m.source)},
		{"destination path", m.destination, units(m.destination)},
		{"temporary copy path", staging, units(staging)},
		{"backup path", backup, units(backup)},
	}}
}

// suffix includes its leading separator. Only build projected paths on failure.
func (p pathCheck) check(path, name string) error {
	if n := units(name); n > maxNameUnits {
		return lengthError("path component", path, n, maxNameUnits)
	}
	suffix := path[len(p.source):]
	extra := units(suffix)
	for _, root := range p.roots {
		if n := root.length + extra; n > maxPathUnits {
			err := lengthError(root.kind, root.path+suffix, n, maxPathUnits)
			if root.path != p.source {
				return fmt.Errorf("%w\nSource: %s", err, path)
			}
			return err
		}
	}
	return nil
}

func (p pathCheck) scan(ctx context.Context) error {
	return filepath.WalkDir(p.source, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := p.check(path, entry.Name()); err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if attributes(info)&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
			return fmt.Errorf("reparse points are unsupported: %q", path)
		}
		return nil
	})
}
