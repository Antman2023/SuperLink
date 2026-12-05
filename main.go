//go:build !gui

package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	input := bufio.NewReader(os.Stdin)
	exitCode := run(os.Args[1:], input)
	if info, err := os.Stdin.Stat(); err == nil && info.Mode()&os.ModeCharDevice != 0 && ownsConsole() {
		fmt.Print("Press Enter to exit...")
		input.ReadString('\n')
	}
	os.Exit(exitCode)
}

func run(args []string, input *bufio.Reader) int {
	fmt.Printf("SuperLink %s\n", version)
	if len(args) != 1 || args[0] == "--help" || args[0] == "-h" {
		fmt.Println("Drag a data folder onto SuperLink, or run: superlink.exe <folder>")
		if len(args) > 1 {
			return 2
		}
		return 0
	}

	executable, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, "Find executable:", err)
		return 1
	}
	plan, err := planMigration(args[0], filepath.Dir(executable))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}

	fmt.Printf("Source:      %s\nDestination: %s\n", plan.source, plan.destination)
	fmt.Print("Close apps using this folder, then continue? [y/N] ")
	choice, _ := input.ReadString('\n')
	if !strings.EqualFold(strings.TrimSpace(choice), "y") {
		fmt.Println("Cancelled.")
		return 0
	}

	if err := plan.relocate(context.Background(), printProgress); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Println("Migration complete. The original path now points to the destination.")
	return 0
}

func printProgress(progress migrationProgress) {
	switch progress.Stage {
	case stageCopying:
		if progress.FilesCopied == 0 {
			fmt.Println("Copying directory...")
		}
	case stageSwitching:
		fmt.Printf("Temporary source backup: %s\n", progress.Backup)
	case stageCleaning:
		fmt.Println("Cleaning up the source backup...")
	}
}
