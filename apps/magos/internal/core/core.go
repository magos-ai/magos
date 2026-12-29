// Package core is the core of Magos, the role of `magos serve`. It keeps the
// workspaces, the projects and the grants, and the log of the sessions
// (docs/adr/0001, docs/adr/0009). It talks to the Servo only through the
// control protocol, so it imports no package of the Servo.
package core

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// Config is what main gives to Run.
type Config struct {
	// Dir is the data folder of the core, with no symbolic link in its path.
	// It exists, only this user can open it, and main holds its lock.
	Dir string
	// TestStop is the value of MAGOS_TEST_STOP, a hook of the tests: one of
	// testStops, or "" for none.
	TestStop string
}

const (
	// maxSocketPath is the longest socket path of macOS: sun_path has 104
	// bytes, with the NUL at its end.
	maxSocketPath = 103
	// pageSize is the count of entries that one read of the log gives.
	pageSize = 500
)

// testStops are the points where MAGOS_TEST_STOP can stop the core.
var testStops = []string{"afterDispatch", "afterAnswer", "beforeStore", "afterStore"}

// core is the state of a running core. mu guards the fields below it, and
// keeps the writes to the log in one order.
type core struct {
	cfg   Config
	store *store
	wg    sync.WaitGroup

	mu     sync.Mutex
	fold   protocol.Folder
	servos map[uuid.UUID]*servoConn
	// clients holds the wake channel of the entry stream of each client.
	clients map[*conn]chan struct{}
	// pending holds the entry of each send, answer and cancel whose forward
	// has no taken yet, by its command id. The entry gives the Servo, the
	// session and the place in the log (track).
	pending map[uuid.UUID]protocol.LogEntry
	// files holds the Servo of each file that the log names (trackFiles).
	files map[uuid.UUID]uuid.UUID
	// fetches holds the fetches that wait for parts, by the id that the core
	// sent the Servo.
	fetches map[uuid.UUID]*fetch
}

// newCore gives a core of cfg on the store st, with its maps made.
func newCore(cfg Config, st *store) *core {
	return &core{
		cfg: cfg, store: st,
		servos: map[uuid.UUID]*servoConn{}, clients: map[*conn]chan struct{}{},
		pending: map[uuid.UUID]protocol.LogEntry{},
		files:   map[uuid.UUID]uuid.UUID{}, fetches: map[uuid.UUID]*fetch{},
	}
}

// Run runs the core until ctx is done: it listens on <Dir>/magos.sock and
// serves the Servos and the clients there. It returns nil when ctx ends, and
// the error that stops its start.
func Run(ctx context.Context, cfg Config) error {
	if cfg.TestStop != "" && !slices.Contains(testStops, cfg.TestStop) {
		return fmt.Errorf("MAGOS_TEST_STOP is %q: give one of %s", cfg.TestStop, strings.Join(testStops, ", "))
	}
	if builtInErr != nil {
		return builtInErr
	}
	sock := filepath.Join(cfg.Dir, "magos.sock")
	if n := len(sock); n > maxSocketPath {
		return fmt.Errorf("the socket path %s is %d bytes, and macOS allows %d: give a shorter data folder",
			sock, n, maxSocketPath)
	}
	st, err := openStore(cfg.Dir)
	if err != nil {
		return err
	}
	defer st.Close()
	c := newCore(cfg, st)
	err = c.load()
	if err != nil {
		return err
	}

	// The lock of main keeps a second core from this folder, so a socket
	// file here is left by a core that stopped.
	if err = os.Remove(sock); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove the old socket: %w", err)
	}
	ln, err := new(net.ListenConfig).Listen(ctx, "unix", sock)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	defer ln.Close()
	if err = os.Chmod(sock, 0o600); err != nil {
		return fmt.Errorf("make the socket private: %w", err)
	}

	// The connections close when ctx ends, and also after an error of
	// Accept.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	context.AfterFunc(ctx, func() { ln.Close() })
	for {
		nc, err := ln.Accept()
		if err != nil {
			stopped := ctx.Err() != nil
			cancel()
			c.wg.Wait()
			if stopped {
				return nil
			}
			return fmt.Errorf("accept: %w", err)
		}
		c.wg.Go(func() { c.serve(ctx, nc) })
	}
}

// load folds the whole log into the overview, pending and files. A Servo that
// the log shows connected lost its connection when the last core stopped, so
// load adds its servoLost.
func (c *core) load() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	var seq int64
	for {
		page, err := c.store.after(seq, pageSize)
		if err != nil {
			return err
		}
		for _, e := range page {
			c.fold.Add(e)
			c.track(e)
			seq = e.Seq
		}
		if len(page) < pageSize {
			break
		}
	}
	var lost []uuid.UUID
	for _, s := range c.fold.Sessions() {
		if s.Connected && !slices.Contains(lost, s.Servo) {
			lost = append(lost, s.Servo)
		}
	}
	for _, v := range lost {
		if _, _, err := c.addEntry(protocol.LogEntry{At: now(), Servo: &v, Body: protocol.ServoLost{}}); err != nil {
			return err
		}
	}
	return nil
}

// addEntry stores e, an entry of the core, and notes it (noteEntries). It returns
// false, with no error, when a unique index of the log drops the entry: a second
// entry of a command or of an answer. It returns errTooLong or errUnreadable, and
// stores nothing, for a body that the log could not give back (store.addEvent).
// The caller holds c.mu.
func (c *core) addEntry(e protocol.LogEntry) (protocol.LogEntry, bool, error) {
	es, err := c.addEvent(e, 0, nil)
	if err != nil || len(es) == 0 {
		return e, false, err
	}
	return es[0], true, nil
}

// addEvent is addEntry for an event, with the report of the core on it, if there
// is one: the log takes both or neither. servoSeq is the Servo's number of the
// event, and 0 for an event that the core makes. It returns the entries, none when a
// unique index drops the event. The caller holds c.mu.
func (c *core) addEvent(e protocol.LogEntry, servoSeq int64, report []protocol.LogEntry) ([]protocol.LogEntry, error) {
	es, err := c.store.addEvent(e, servoSeq, report)
	if err != nil {
		return nil, err
	}
	if len(es) > 0 {
		c.noteEntries(es...)
	}
	return es, nil
}

// addEntries is addEntry for the entries of one command of the core: the log
// takes all of them or none. The caller holds c.mu.
func (c *core) addEntries(es []protocol.LogEntry) ([]protocol.LogEntry, error) {
	es, err := c.store.addAll(es)
	if err != nil {
		return nil, err
	}
	c.noteEntries(es...)
	return es, nil
}

// noteEntries folds stored entries into the overview, pending and files, and
// wakes the entry streams of the clients. The caller holds c.mu.
func (c *core) noteEntries(es ...protocol.LogEntry) {
	for _, e := range es {
		c.fold.Add(e)
		c.track(e)
	}
	for _, wake := range c.clients {
		select {
		case wake <- struct{}{}:
		default:
			// A wake waits already: the stream reads each new entry at it.
		}
	}
}

// ended reports whether a session with this status has ended.
func ended(s protocol.Status) bool {
	return slices.Contains([]protocol.Status{
		protocol.StatusDone, protocol.StatusFailed, protocol.StatusCancelled, protocol.StatusLost,
	}, s)
}

// stopAt stops the process at a named point when MAGOS_TEST_STOP names it:
// the test of two processes stops the core there.
func (c *core) stopAt(point string) {
	if c.cfg.TestStop == point {
		log.Printf("[INFO] stop: %s", point)
		os.Exit(3)
	}
}

// now is the time of an entry that the core makes, in milliseconds since the
// Unix epoch.
func now() int64 { return time.Now().UnixMilli() }
