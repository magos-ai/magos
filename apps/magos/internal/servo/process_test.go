package servo

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeShell writes a shell script with body, which takes the place of the
// login shell: it skips its arguments.
func fakeShell(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "shell")
	require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o700))
	return path
}

// The PATH comes from between the two marks, as a profile can print to
// stdout too. Empty entries go, and a PATH with an entry that is not
// absolute is no PATH.
func TestLoginPath(t *testing.T) {
	for _, tc := range []struct {
		name, body, want string
	}{
		{"profile noise goes", "echo profile noise; printf '__MAGOS_PATH__/usr/bin:/opt/x bin/bin\\n__MAGOS_PATH__'", "/usr/bin:/opt/x bin/bin"},
		{"empty entries go", "printf '__MAGOS_PATH__/usr/bin::/bin:__MAGOS_PATH__'", "/usr/bin:/bin"},
		{"an entry that is not absolute is no path", "printf '__MAGOS_PATH__/usr/bin:bin__MAGOS_PATH__'", ""},
		{"an empty path is no path", "printf '__MAGOS_PATH____MAGOS_PATH__'", ""},
		{"no marks is no path", "printf 'no marks'", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := loginPath(t.Context(), fakeShell(t, tc.body))
			if tc.want == "" {
				require.Error(t, err, "shell %q gives %q", tc.body, got)
				return
			}
			require.NoError(t, err, tc.body)
			assert.Equal(t, tc.want, got, tc.body)
		})
	}
}

// A child of the profile that holds stdout open after the shell ends stops
// no read of the PATH, and ends with it.
func TestLoginPathEndsAChildOfTheProfile(t *testing.T) {
	pid := filepath.Join(t.TempDir(), "pid")
	start := time.Now()
	got, err := loginPath(t.Context(), fakeShell(t, childOfProfile(pid)+"; printf '__MAGOS_PATH__/usr/bin__MAGOS_PATH__'"))
	require.NoError(t, err)
	assert.Equal(t, "/usr/bin", got)
	assert.Less(t, time.Since(start), 5*time.Second, "the wait for a child that holds stdout open")
	ended(t, pidIn(t, pid))
}

// A login shell that hangs ends at the end of its ctx, with its children.
func TestLoginPathHangs(t *testing.T) {
	pid := filepath.Join(t.TempDir(), "pid")
	ctx, cancel := context.WithCancel(t.Context())
	shell := fakeShell(t, childOfProfile(pid)+"; wait")
	done := make(chan error, 1)
	go func() {
		_, err := loginPath(ctx, shell)
		done <- err
	}()
	require.Eventually(t, func() bool { _, err := os.Stat(pid); return err == nil }, waitLimit, 10*time.Millisecond, "the pid")
	cancel()
	select {
	case err := <-done:
		require.Error(t, err)
	case <-time.After(waitLimit):
		require.FailNow(t, "the login shell that hangs does not end with its ctx")
	}
	ended(t, pidIn(t, pid))
}

// childOfProfile gives the shell text that starts a child that sleeps longer
// than a test waits, and writes its pid, whole, to the file path.
func childOfProfile(path string) string {
	return "sleep 600 & echo $! > '" + path + ".part' && mv '" + path + ".part' '" + path + "'"
}

// pidIn reads the pid that a fake shell wrote to the file path.
func pidIn(t *testing.T, path string) int {
	t.Helper()
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	require.NoError(t, err)
	return pid
}

// A write to the harness log that fails, as on a full disk, stops no read of
// the harness: it is logged once.
func TestHarnessLogFails(t *testing.T) {
	logs := captureLog(t)
	closed, err := os.CreateTemp(t.TempDir(), "log")
	require.NoError(t, err)
	require.NoError(t, closed.Close())
	got, err := io.ReadAll(io.TeeReader(strings.NewReader("a\nb\n"), &harnessLog{f: closed, what: "the log"}))
	require.NoError(t, err)
	assert.Equal(t, "a\nb\n", string(got))
	assert.Equal(t, 1, logs.count("[WARN] write the log:"), "lines in the log")
}

func TestHarnessEnv(t *testing.T) {
	sid := uuid.NewV7()
	got := harnessEnv([]string{
		"PATH=/a", "CLAUDECODE=1", "CLAUDE_CODE_SESSION_ID=x", "MAGOS_SESSION=old", "__CFBundleIdentifier=terminal", "HOME=/h",
	}, sid)
	assert.Equal(t, []string{"PATH=/a", "HOME=/h", "MAGOS_SESSION=" + sid.String(), "__CFBundleIdentifier=magos.session." + sid.String()}, got)
}

// A line longer than maxLine is skipped with a log line, and the next line
// comes; a last line with no newline is a line.
func TestReadLines(t *testing.T) {
	logs := captureLog(t)
	var got []string
	long := io.LimitReader(xs{}, maxLine+1)
	err := readLines(io.MultiReader(strings.NewReader("ab\n"), long, strings.NewReader("\ncd")), "the test", func(line []byte) {
		got = append(got, string(line))
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"ab", "cd"}, got)
	line := fmt.Sprintf("[WARN] the test: skipped a line of %d bytes, over %d", maxLine+1, maxLine)
	assert.Equal(t, 1, logs.count(line), "lines in the log")
}

// xs reads as an endless run of x, which a test cuts with io.LimitReader.
type xs struct{}

func (xs) Read(b []byte) (int, error) {
	for i := range b {
		b[i] = 'x'
	}
	return len(b), nil
}

// Each line is a slice of its own: a caller can keep it after the next one
// comes.
func TestReadLinesGivesNewSlices(t *testing.T) {
	var got [][]byte
	require.NoError(t, readLines(strings.NewReader("ab\ncd\n"), "the test", func(line []byte) {
		got = append(got, line)
	}))
	assert.Equal(t, [][]byte{[]byte("ab"), []byte("cd")}, got)
}
