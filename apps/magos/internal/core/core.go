// Package core is the core of Magos, the role of `magos serve`. It will keep
// the workspaces, the projects, the grants, the threads and the runs
// (docs/adr/0001). It talks to the Servo only through the control protocol,
// so it imports no package of the Servo.
package core

import (
	"context"
	"io"
)

// Config is what main gives to Run.
type Config struct {
	// Dir is the data folder of the core. It exists, and main holds its lock.
	Dir string
	// Log receives the log lines of the core.
	Log io.Writer
	// TestStop is the value of MAGOS_TEST_STOP, a hook of the tests.
	TestStop string
}

// Run runs the core until ctx is done. It waits for ctx and returns nil for
// now.
func Run(ctx context.Context, cfg Config) error {
	<-ctx.Done()
	return nil
}
