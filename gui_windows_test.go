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
	switching, proceed, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	app := &App{
		started: make(chan struct{}),
		report: func(update migrationProgress) {
			if update.Stage == stageSwitching {
				close(switching)
				<-proceed
			}
		},
	}
	close(app.started)

	plan, err := app.Preview(source, destination)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		_, err := app.Migrate(plan.ID)
		done <- err
	}()

	select {
	case err := <-done:
		t.Fatalf("migration ended before switching: %v", err)
	case <-switching:
	}

	if !app.beforeClose(context.Background()) {
		t.Error("the app allows closing during a migration")
	}
	if _, err := app.Migrate(plan.ID); err == nil {
		t.Error("the app accepted a concurrent migration")
	}

	if app.CancelMigration(plan.ID) {
		t.Error("the app accepted cancellation during the junction switch")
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
