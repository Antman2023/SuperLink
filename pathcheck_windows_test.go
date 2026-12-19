package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPathLimitsUTF16(t *testing.T) {
	name := strings.Repeat("资", 253) + "📁"
	if err := checkRootLength("source path", filepath.Join("C:\\", name)); err != nil {
		t.Fatal(err)
	}
	if err := checkRootLength("source path", filepath.Join("C:\\", name+"x")); err == nil || !strings.Contains(err.Error(), "256 > 255") {
		t.Fatalf("expected an overlong component, got %v", err)
	}
	target := strings.Repeat("a", maxJunctionUnits-2) + "📁"
	if _, err := junctionData(target); err != nil {
		t.Fatal(err)
	}
	if _, err := junctionData(target + "x"); err == nil {
		t.Fatal("accepted oversized junction")
	}
}

func TestProjectedPathLimits(t *testing.T) {
	source, tools := migrationDirs(t)
	plan := makePlan(t, source, tools)
	file := filepath.Join(source, "资料", "📁.txt")
	putFile(t, file, "original")
	extra := units(file[len(source):])
	for i, kind := range []string{"source path", "destination path", "temporary copy path", "backup path"} {
		t.Run(kind, func(t *testing.T) {
			paths := plan.paths()
			// Simulate a deep ancestor without requiring the test volume to
			// support creating and cleaning a 32K path.
			paths.roots[i].length = maxPathUnits - extra
			if err := paths.scan(context.Background()); err != nil {
				t.Fatalf("exact limit: %v", err)
			}
			paths.roots[i].length++
			err := paths.scan(context.Background())
			if err == nil || !strings.Contains(err.Error(), kind+" too long") ||
				!strings.Contains(err.Error(), file) || !strings.Contains(err.Error(), "32763 > 32762") {
				t.Fatalf("missing file or limit: %v", err)
			}
		})
	}
	assertFile(t, file, "original")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := plan.paths().scan(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected scan cancellation, got %v", err)
	}
}

func TestPreviewRejectsLongJunctionBeforeWriting(t *testing.T) {
	source, tools := migrationDirs(t)
	file := filepath.Join(source, "file.txt")
	putFile(t, file, "unchanged")
	deep := filepath.Join(tools, strings.Repeat(strings.Repeat("a", 200)+"\\", 21))
	_, err := planMigration(source, deep)
	if err == nil || !strings.Contains(err.Error(), "junction target path too long") || !strings.Contains(err.Error(), deep) {
		t.Fatalf("unexpected preview result: %v", err)
	}
	assertFile(t, file, "unchanged")
	if items, err := os.ReadDir(tools); err != nil || len(items) != 0 {
		t.Fatalf("unexpected destination changes: %v %v", items, err)
	}
}

func TestRelocateBeyondLegacyPathLimit(t *testing.T) {
	source, tools := migrationDirs(t)
	relative := filepath.Join(strings.Repeat("a", 150), strings.Repeat("b", 140), "资料📁.txt")
	putFile(t, filepath.Join(source, relative), "long path")
	plan := makePlan(t, source, tools)
	if err := plan.relocate(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(source) })
	assertFile(t, filepath.Join(plan.destination, relative), "long path")
	assertFile(t, filepath.Join(source, relative), "long path")
}
