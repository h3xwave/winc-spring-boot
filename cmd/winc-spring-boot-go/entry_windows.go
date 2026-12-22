package main

import (
	"context"
	"os"
)

// Closing the launcher's last Job handle already tears down its children.
func platformEntry(ctx context.Context, args []string) int {
	return reportExit(runCLI(ctx, args, os.Stdout, os.Stderr))
}
