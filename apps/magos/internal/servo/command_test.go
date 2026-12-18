package servo

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunCommand(t *testing.T) {
	out, errOut, err := runCommand(t.Context(), t.TempDir(), []string{"sh", "-c", "echo out; echo err >&2; exit 3"}, nil)
	var exit *exec.ExitError
	require.ErrorAs(t, err, &exit)
	assert.Equal(t, 3, exit.ExitCode())
	assert.Equal(t, "out\n", string(out))
	assert.Equal(t, "err\n", string(errOut))

	_, _, err = runCommand(t.Context(), t.TempDir(), []string{"no-such-bin-37"}, nil)
	require.ErrorIs(t, err, exec.ErrNotFound)

	out, errOut, err = runCommand(t.Context(), t.TempDir(), []string{"sh", "-c", "echo $PWD; echo $A"}, []string{"A=b"})
	require.NoError(t, err, "stderr: %s", errOut)
	assert.True(t, strings.HasSuffix(string(out), "\nb\n"), "the folder and the environment: %q", out)
}

// The end of ctx ends the command and each process of its group.
func TestRunCommandEnd(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())
	go cancelAtFile(ctx, cancel, filepath.Join(dir, "ready"))
	start := time.Now()
	out, _, err := runCommand(ctx, dir, []string{"sh", "-c", "sleep 30 & echo $!; touch ready; wait"}, nil)
	require.Error(t, err)
	assert.Less(t, time.Since(start), 3*time.Second, "the wait")
	pid, err := strconv.Atoi(strings.TrimSpace(string(out)))
	require.NoError(t, err, "the pid of sleep: %q", out)
	require.Eventually(t, func() bool { return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) },
		3*time.Second, 20*time.Millisecond, "sleep %d still runs", pid)
}

// cancelAtFile calls cancel once the file path exists. The end of ctx, as at
// the end of the test, ends the wait.
func cancelAtFile(ctx context.Context, cancel context.CancelFunc, path string) {
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		if _, err := os.Stat(path); err == nil {
			cancel()
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func TestLines(t *testing.T) {
	b := []byte("\n  first \nsecond\n\n  last  \n\n")
	assert.Equal(t, "first", firstLine(b))
	assert.Equal(t, "last", lastLine(b))
	assert.Empty(t, firstLine([]byte(" \n")))
	assert.Empty(t, lastLine(nil))
}
