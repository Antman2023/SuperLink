//go:build gui

package main

import (
	"context"
	"path/filepath"
	"testing"
)

func TestGUIBlocksCloseAndSecondMigration(t *testing.T) {
	source, destination := migrationDirs(t)
	putFile(t, filepath.Join(source, "data.txt"), "test data")
	copying, proceed, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	app := &App{
		started: make(chan struct{}),
		report: func(update migrationProgress) {
			if update.Stage == stageCopying {
				close(copying)
				<-proceed
			}
		},
	}
	close(app.started)

	plan, err := app.Preview(source, destination)
	if err != nil {
		t.Fatal(err)
	}
	go func() { done <- app.Migrate(plan.ID) }()

	select {
	case err := <-done:
		t.Fatalf("migration ended before copying: %v", err)
	case <-copying:
	}

	if !app.beforeClose(context.Background()) {
		t.Error("the app allows closing during a migration")
	}
	if err := app.Migrate(plan.ID); err == nil {
		t.Error("the app accepted a concurrent migration")
	}

	close(proceed)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if app.beforeClose(context.Background()) {
		t.Error("the app still blocks closing after migration")
	}
	assertFile(t, filepath.Join(plan.Destination, "data.txt"), "test data")
}
