// Package core is the core of Magos, the role of `magos serve`. It will keep
// the workspaces, the projects, the grants, the threads and the runs
// (docs/adr/0001). It talks to the Servo only through the control protocol,
// so it imports no package of the Servo.
package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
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

const (
	// maxSocketPath is the longest socket path of macOS: sun_path has 104
	// bytes, with the NUL at its end.
	maxSocketPath = 103
	// pageSize is the count of entries that one read of the log gives.
	pageSize = 500
)

// core is the state of a running core. mu guards the fields below it, and
// keeps the writes to the log in one order.
type core struct {
	cfg   Config
	log   *log.Logger
	store *store
	wg    sync.WaitGroup

	mu       sync.Mutex
	overview protocol.Overview
	servos   map[uuid.UUID]*servoConn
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

// Run runs the core until ctx is done: it listens on <Dir>/magos.sock and
// serves the Servos and the clients there. It returns nil when ctx ends, and
// the error that stops its start.
func Run(ctx context.Context, cfg Config) error {
	sock := filepath.Join(cfg.Dir, "magos.sock")
	if n := len(sock); n > maxSocketPath {
		return fmt.Errorf("the socket path %s is %d bytes, and macOS allows %d: give a shorter data folder",
			sock, n, maxSocketPath)
	}
	st, err := openStore(cfg.Dir)
	if err != nil {
		return err
	}
	defer st.close()
	c := &core{
		cfg: cfg, log: log.New(cfg.Log, "", 0), store: st,
		servos: map[uuid.UUID]*servoConn{}, clients: map[*conn]chan struct{}{},
		pending: map[uuid.UUID]protocol.LogEntry{},
		files:   map[uuid.UUID]uuid.UUID{}, fetches: map[uuid.UUID]*fetch{},
	}
	if err := c.load(); err != nil {
		return err
	}

	// The lock of main keeps a second core from this folder, so a socket
	// file here is left by a core that stopped.
	if err := os.Remove(sock); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	ln, err := net.Listen("unix", sock)
	if err != nil {
		return err
	}
	defer ln.Close()
	if err := os.Chmod(sock, 0o600); err != nil {
		return err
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
			return err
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
			c.overview = protocol.Fold(c.overview, e)
			c.track(e)
			seq = e.Seq
		}
		if len(page) < pageSize {
			break
		}
	}
	var lost []uuid.UUID
	for _, s := range c.overview.Sessions {
		if s.Connected && !slices.Contains(lost, s.Servo) {
			lost = append(lost, s.Servo)
		}
	}
	for _, v := range lost {
		if _, _, err := c.addEntry(protocol.LogEntry{At: now(), Servo: &v, Body: protocol.ServoLost{}}, 0); err != nil {
			return err
		}
	}
	return nil
}

// addEntry stores e, folds it into the overview, pending and files, and wakes
// the entry streams of the clients. servoSeq is the Servo's number of an
// event, and 0 for an entry of the core. It returns false, with no error,
// when a unique index of the log drops the entry: a copy of an event, or a
// second entry of a command or of an answer. It returns errTooLong or
// errUnreadable, and stores nothing, for a body that the log could not give
// back (store.add). The caller holds c.mu.
func (c *core) addEntry(e protocol.LogEntry, servoSeq int64) (protocol.LogEntry, bool, error) {
	e, added, err := c.store.add(e, servoSeq)
	if err != nil || !added {
		return e, added, err
	}
	c.overview = protocol.Fold(c.overview, e)
	c.track(e)
	for _, wake := range c.clients {
		select {
		case wake <- struct{}{}:
		default:
		}
	}
	return e, true, nil
}

// session finds a session in the overview. The caller holds c.mu.
func (c *core) session(id uuid.UUID) (protocol.Session, bool) {
	i := slices.IndexFunc(c.overview.Sessions, func(s protocol.Session) bool { return s.ID == id })
	if i < 0 {
		return protocol.Session{}, false
	}
	return c.overview.Sessions[i], true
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
		c.log.Printf("stop: %s", point)
		os.Exit(3)
	}
}

// now is the time of an entry that the core makes, in milliseconds since the
// Unix epoch.
func now() int64 { return time.Now().UnixMilli() }
