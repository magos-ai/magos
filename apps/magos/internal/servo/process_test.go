package servo

import (
	"context"
	"io"
	"os"
	"path/filepath"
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
		body, want string
	}{
		{"echo profile noise; printf '__MAGOS_PATH__/usr/bin:/opt/x bin/bin\\n__MAGOS_PATH__'", "/usr/bin:/opt/x bin/bin"},
		{"printf '__MAGOS_PATH__/usr/bin::/bin:__MAGOS_PATH__'", "/usr/bin:/bin"},
		{"printf '__MAGOS_PATH__/usr/bin:bin__MAGOS_PATH__'", ""},
		{"printf '__MAGOS_PATH____MAGOS_PATH__'", ""},
		{"printf 'no marks'", ""},
		// A child of the profile holds stdout open after the shell ends.
		{"sleep 30 & printf '__MAGOS_PATH__/usr/bin__MAGOS_PATH__'", "/usr/bin"},
	} {
		start := time.Now()
		got, err := loginPath(context.Background(), fakeShell(t, tc.body))
		assert.Less(t, time.Since(start), 5*time.Second, tc.body)
		if tc.want == "" {
			require.Error(t, err, "shell %q gives %q", tc.body, got)
			continue
		}
		require.NoError(t, err, tc.body)
		assert.Equal(t, tc.want, got, tc.body)
	}
}

// A login shell that hangs ends at the end of its ctx.
func TestLoginPathHangs(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := loginPath(ctx, fakeShell(t, "sleep 30"))
	require.Error(t, err)
	assert.Less(t, time.Since(start), 5*time.Second, "the wait for a login shell that hangs")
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
	got := harnessEnv([]string{"PATH=/a", "CLAUDECODE=1", "CLAUDE_CODE_SESSION_ID=x", "MAGOS_SESSION=old", "HOME=/h"}, sid)
	assert.Equal(t, []string{"PATH=/a", "HOME=/h", "MAGOS_SESSION=" + sid.String()}, got)
}

// A line longer than the limit is skipped with a log line, and the next line
// comes; a last line with no newline is a line.
func TestReadLines(t *testing.T) {
	logs := captureLog(t)
	var got []string
	err := readLines(strings.NewReader("ab\n"+strings.Repeat("x", 20)+"\ncd"), 8, "the test", func(line []byte) {
		got = append(got, string(line))
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"ab", "cd"}, got)
	assert.Equal(t, 1, logs.count("[WARN] the test: skipped a line of 20 bytes, over 8"), "lines in the log")
}

// Each line is a slice of its own: a caller can keep it after the next one
// comes.
func TestReadLinesGivesNewSlices(t *testing.T) {
	var got [][]byte
	require.NoError(t, readLines(strings.NewReader("ab\ncd\n"), 8, "the test", func(line []byte) {
		got = append(got, line)
	}))
	assert.Equal(t, [][]byte{[]byte("ab"), []byte("cd")}, got)
}
