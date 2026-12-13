package rejoin

import (
	"os"
	"testing"
)

// pending skips a model-level test until the task that implements it lifts
// the mark; RUN_PENDING=1 runs it anyway.
func pending(t *testing.T) {
	t.Helper()
	if os.Getenv("RUN_PENDING") != "1" {
		t.Skip("pending")
	}
}
