package servo

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// listOn sends the fetch of the command argv to a new Servo, whose login
// shell gives the PATH of the test, and gives the Servo, the fetch and the
// core's side.
func listOn(t *testing.T, argv ...string) (*servo, protocol.Fetch, *peer) {
	t.Helper()
	s, _, p := connected(t, Config{}, loginOn(t, os.Getenv("PATH")))
	m := protocol.Fetch{ID: uuid.NewV7(), Command: &argv}
	p.send(m)
	return s, m, p
}

func TestListOnePart(t *testing.T) {
	_, m, p := listOn(t, "printf", `Acme/Shop\nacme/x\n`)
	same(t, p.next(), protocol.Part{ID: m.ID, Data: []byte("Acme/Shop\nacme/x\n"), Last: true})
}

func TestListFailure(t *testing.T) {
	for _, tc := range []struct {
		name string
		argv []string
		want string
	}{
		{"the first line of stderr", []string{"sh", "-c", `echo "To get started, please run:  tool auth login" >&2; ` +
			`echo "Alternatively, populate the GH_TOKEN environment variable" >&2; exit 4`},
			"To get started, please run:  tool auth login"},
		{"no stderr", []string{"sh", "-c", "exit 4"}, "run sh: exit status 4"},
		{"too long", []string{"head", "-c", strconv.Itoa(partBytes + 1), "/dev/zero"}, "the list is longer than 1 MiB"},
		{"no binary", []string{"no-such-bin-37"}, "no-such-bin-37 is not on the PATH of the login shell"},
		{"an empty command", []string{}, "the core sent no command"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, m, p := listOn(t, tc.argv...)
			same(t, p.next(), protocol.Part{ID: m.ID, Last: true, Error: &tc.want})
		})
	}
}

// A command that runs past the limit ends, and its part gives the limit.
func TestListTimeLimit(t *testing.T) {
	_, _, p := connected(t, Config{}, loginOn(t, os.Getenv("PATH")), func(s *servo) { s.listWait = time.Second })
	argv := []string{"sleep", "30"}
	m := protocol.Fetch{ID: uuid.NewV7(), Command: &argv}
	p.send(m)
	want := "the list took longer than 1 s"
	same(t, p.next(), protocol.Part{ID: m.ID, Last: true, Error: &want})
}

// When the connection closes, the command ends.
func TestListEndsWithItsConnection(t *testing.T) {
	s, _, p := listOn(t, "sh", "-c", "echo $$ > pid; exec sleep 30")
	file := filepath.Join(s.cfg.Dir, "pid")
	var pid int
	require.Eventually(t, func() bool {
		b, err := os.ReadFile(file)
		if err != nil || !strings.HasSuffix(string(b), "\n") {
			return false
		}
		pid, err = strconv.Atoi(strings.TrimSpace(string(b)))
		return err == nil
	}, waitLimit, 20*time.Millisecond, "the command writes its pid")
	require.NoError(t, p.conn.Close())
	require.Eventually(t, func() bool { return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) },
		3*time.Second, 20*time.Millisecond, "sleep %d still runs", pid)
}
