// Package servo is the Servo of Magos, the role of `magos servo`. It will run
// the harness sessions and work with files (docs/adr/0001). It talks to the
// core only through the control protocol, so it imports no package of the
// core.
package servo

import (
	"context"
	"io"
)

// Config is what main gives to Run.
type Config struct {
	// Dir is the data folder of the Servo. It exists, and main holds its lock.
	Dir string
	// Core is the path of the socket of the core.
	Core string
	// Log receives the log lines of the Servo.
	Log io.Writer
	// Script is true when MAGOS_SCRIPT_HARNESS is "1", a hook of the tests.
	Script bool
}

// Run runs the Servo until ctx is done. It waits for ctx and returns nil for
// now.
func Run(ctx context.Context, cfg Config) error {
	<-ctx.Done()
	return nil
}
