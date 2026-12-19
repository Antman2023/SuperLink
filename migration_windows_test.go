package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRelocateUsesJunction(t *testing.T) {
	source, tools := migrationDirs(t)
	relativeFile := filepath.Join("nested & files", "数据 %TEMP%.txt")
	putFile(t, filepath.Join(source, relativeFile), "original data")
	stamp := time.Date(2023, time.September, 12, 10, 30, 0, 0, time.UTC)
	if err := os.Chtimes(source, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	plan := makePlan(t, source, tools)

	if err := plan.relocate(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(source) })
	if err := verifyJunction(source, plan.destination); err != nil {
		t.Fatal(err)
	}

	assertFile(t, filepath.Join(plan.destination, relativeFile), "original data")
	info, err := os.Stat(plan.destination)
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(stamp) {
		t.Fatalf("destination timestamp %v, want %v", info.ModTime(), stamp)
	}
	putFile(t, filepath.Join(source, "through-junction.txt"), "new data")
	assertFile(t, filepath.Join(plan.destination, "through-junction.txt"), "new data")
	backups, err := filepath.Glob(filepath.Join(filepath.Dir(source), ".superlink-backup-*"))
	if err != nil || len(backups) != 0 {
		t.Fatalf("backup was not cleaned up: %v (%v)", backups, err)
	}
}

func TestRelocateAcrossVolumes(t *testing.T) {
	destinationRoot := os.Getenv("SUPERLINK_TEST_DESTINATION_ROOT")
	if destinationRoot == "" {
		t.Skip("set SUPERLINK_TEST_DESTINATION_ROOT to a writable directory on another volume")
	}
	source := t.TempDir()
	if strings.EqualFold(filepath.VolumeName(source), filepath.VolumeName(destinationRoot)) {
		t.Fatal("cross-volume test requires two different drives")
	}
	tools, err := os.MkdirTemp(destinationRoot, "superlink-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(tools) })
	t.Cleanup(func() { os.Remove(source) })

	putFile(t, filepath.Join(source, "data.txt"), "cross-volume data")
	plan := makePlan(t, source, tools)
	if err := plan.relocate(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if err := verifyJunction(source, plan.destination); err != nil {
		t.Fatal(err)
	}
	assertFile(t, filepath.Join(source, "data.txt"), "cross-volume data")
	assertFile(t, filepath.Join(plan.destination, "data.txt"), "cross-volume data")
}

func TestRelocateDoesNotReplaceDestination(t *testing.T) {
	source, tools := migrationDirs(t)
	putFile(t, filepath.Join(source, "data.txt"), "source data")
	plan := makePlan(t, source, tools)
	progress := func(update migrationProgress) {
		if update.Stage == stageSwitching {
			// Another process can create the destination just before publication.
			putFile(t, filepath.Join(plan.destination, "data.txt"), "existing data")
		}
	}

	if err := plan.relocate(context.Background(), progress); err == nil {
		t.Fatal("relocation succeeded with an existing destination")
	}
	assertFile(t, filepath.Join(source, "data.txt"), "source data")
	assertFile(t, filepath.Join(plan.destination, "data.txt"), "existing data")
	if _, err := planMigration(source, tools); err == nil {
		t.Fatal("planning accepted an existing destination")
	}
}

func TestRelocateRejectsNestedJunction(t *testing.T) {
	source, tools := migrationDirs(t)
	plan := makePlan(t, source, tools)
	outside := t.TempDir()
	putFile(t, filepath.Join(outside, "data.txt"), "outside data")
	link := filepath.Join(source, "junction")
	if err := createJunction(link, outside); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(link) })
	if _, err := planMigration(source, tools); err == nil || !strings.Contains(err.Error(), "reparse points") {
		t.Fatalf("preview returned %v", err)
	}

	if err := plan.relocate(context.Background(), nil); err == nil || !strings.Contains(err.Error(), "reparse points") {
		t.Fatalf("relocation returned %v", err)
	}
	assertFile(t, filepath.Join(link, "data.txt"), "outside data")
	if _, err := os.Lstat(plan.destination); !os.IsNotExist(err) {
		t.Fatalf("destination exists after failed copy: %v", err)
	}
}

func TestRelocateRestoresSourceChangedAfterCopy(t *testing.T) {
	source, tools := migrationDirs(t)
	path := filepath.Join(source, "data.txt")
	putFile(t, path, "before")
	stamp := time.Date(2023, time.September, 12, 10, 30, 0, 0, time.UTC)
	if err := os.Chtimes(path, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	plan := makePlan(t, source, tools)
	edited := false
	progress := func(update migrationProgress) {
		if update.Stage == stageSwitching {
			// Keep the size and visible modification time identical. NTFS
			// records the write in the file's change time.
			time.Sleep(30 * time.Millisecond)
			putFile(t, path, "after!")
			if err := os.Chtimes(path, stamp, stamp); err != nil {
				t.Fatal(err)
			}
			edited = true
		}
	}

	err := plan.relocate(context.Background(), progress)
	if !edited || !errors.Is(err, errSourceChanged) {
		t.Fatalf("expected rollback after the file was edited, got %v", err)
	}
	assertFile(t, path, "after!")
	if _, err := os.Lstat(plan.destination); !os.IsNotExist(err) {
		t.Fatalf("destination exists after source edit: %v", err)
	}
}

func TestRelocateRejectsOpenWriter(t *testing.T) {
	source, tools := migrationDirs(t)
	path := filepath.Join(source, "data.txt")
	putFile(t, path, "original data")
	writer, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	plan := makePlan(t, source, tools)

	err = plan.relocate(context.Background(), nil)
	var pathErr *os.PathError
	if !errors.As(err, &pathErr) || pathErr.Op != "open source for stable read" || pathErr.Path != path {
		t.Fatalf("expected source writer to block copying, got %v", err)
	}
	writer.Close()
	assertFile(t, path, "original data")
	if _, err := os.Lstat(plan.destination); !os.IsNotExist(err) {
		t.Fatalf("destination exists after failed copy: %v", err)
	}
}

func TestInstallJunctionRestoresSourceOnFailure(t *testing.T) {
	source, tools := migrationDirs(t)
	putFile(t, filepath.Join(source, "data.txt"), "keep me")
	plan := makePlan(t, source, tools)
	backupDir := t.TempDir()
	backup := filepath.Join(backupDir, "original")
	staged := filepath.Join(t.TempDir(), "data")
	if err := os.MkdirAll(filepath.Dir(plan.destination), 0755); err != nil {
		t.Fatal(err)
	}
	snapshot := make(sourceSnapshot)
	if err := snapshot.copyDirectory(context.Background(), source, staged, ".", plan.paths(), nil); err != nil {
		t.Fatal(err)
	}

	if err := plan.installJunction(backup, filepath.Join(backupDir, "missing-junction"), staged, snapshot); err == nil {
		t.Fatal("installation succeeded with a missing junction")
	}
	assertFile(t, filepath.Join(source, "data.txt"), "keep me")
	assertFile(t, filepath.Join(plan.destination, "data.txt"), "keep me")
	if _, err := os.Lstat(backup); !os.IsNotExist(err) {
		t.Fatalf("backup was not restored: %v", err)
	}
}

func TestPlanRejectsUnsafePaths(t *testing.T) {
	source, tools := migrationDirs(t)
	child := filepath.Join(source, "tools")
	if err := os.Mkdir(child, 0755); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ source, tools string }{
		{"", tools},
		{filepath.VolumeName(source) + "\\", tools},
		{source, child},
	} {
		if _, err := planMigration(test.source, test.tools); err == nil {
			t.Errorf("planning accepted source %q with executable in %q", test.source, test.tools)
		}
	}
}

func migrationDirs(t *testing.T) (source, tools string) {
	t.Helper()
	parent := t.TempDir()
	source = filepath.Join(parent, "original data")
	tools = filepath.Join(parent, "tools")
	for _, dir := range []string{source, tools} {
		if err := os.Mkdir(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	return source, tools
}

func makePlan(t *testing.T, source, tools string) migration {
	t.Helper()
	plan, err := planMigration(source, tools)
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func putFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
}

func assertFile(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil || string(data) != want {
		t.Fatalf("read %q: got %q (%v), want %q", path, data, err, want)
	}
}
