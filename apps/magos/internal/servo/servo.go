// Package servo is the Servo of Magos, the role of `magos servo`. It runs the
// harness sessions and works with files (docs/adr/0001). Its harnesses are
// Claude Code and Codex (docs/adr/0012), and the script of the tests. It talks
// to the core only through the control protocol, so it imports no package of
// the core.
package servo

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// maxSocketPath is the longest socket path of macOS: sun_path has 104 bytes,
// with the NUL at its end. It is a copy of the limit of internal/core.
const maxSocketPath = 103

// Config is what main gives to Run.
type Config struct {
	// Dir is the data folder of the Servo, with no symbolic link in its path.
	// It exists, only this user can open it, and main holds its lock.
	Dir string
	// Core is the path of the socket of the core.
	Core string
	// Script is true when MAGOS_SCRIPT_HARNESS is "1", a hook of the tests.
	Script bool
}

// servo is the state of a running Servo. mu guards the fields below it.
type servo struct {
	cfg Config
	// uid is the user that the core must run as: the user of this process.
	uid int
	id  uuid.UUID
	// wake gets a signal when the queue can hold an event to send.
	wake chan struct{}
	// running counts the goroutines of the sessions: run waits for them.
	running sync.WaitGroup
	// start starts the process of a harness session.
	start starter
	// git runs git, for the sources of skills and plugins.
	git *gitRunner
	// stopWait is the longest wait for a harness process to end at a stop,
	// before the Servo stops its group.
	stopWait time.Duration
	// termWait is the wait between the SIGTERM and the SIGKILL of the
	// process group of a harness.
	termWait time.Duration
	// signalWait is the longest wait for the stop of the Servo after a signal
	// that the Servo did not send can have stopped a harness process:
	// quitWait.
	signalWait time.Duration
	// self is the path of this program, which serves the tools of an agent.
	self string
	// goneWait is the pause between two checks that the old group of a run
	// is gone: 10 ms.
	goneWait time.Duration
	// shell is the login shell, whose PATH usePath sets once, in pathOnce.
	shell    string
	pathOnce sync.Once
	// gitProtocols is GIT_ALLOW_PROTOCOL of a clone: "https"; the tests add
	// file.
	gitProtocols string
	// listWait is the longest run of the list command of a connector: 60 s.
	listWait time.Duration
	// gitLimit is the longest run of one git in a clone or in the folder of a
	// task: 2 minutes.
	gitLimit time.Duration
	// locksMu guards locks: the lock of each mirror, clone and folder of a
	// task by its key, a channel of one place, which lockKey gives.
	locksMu sync.Mutex
	locks   map[string]chan struct{}
	// inspections has a place for each inspection that runs: one past its
	// size waits.
	inspections chan struct{}
	// treeEntries is the most entries of a tree, folders too: maxTreeEntries,
	// lower in the tests.
	treeEntries int
	// sweepEvery is the time between two looks for the folders of finished
	// tasks: 1 hour. sweepNow gets a signal when the sweeper must look now.
	sweepEvery time.Duration
	sweepNow   chan struct{}

	mu sync.Mutex
	// end ends the context of run with a cause: fail calls it.
	end context.CancelCauseFunc
	// failed is true once a write to servo.db failed: no write follows, so
	// servo.db stays at its last commit while the Servo stops.
	failed bool
	// store is servo.db: each change of next, last, core, queue and the run
	// of a session is in it first.
	store *servoStore
	// next is the number of the next event: 0 until the first welcome, which
	// sets it. last is the highest number given, and 0 while none is.
	next, last int64
	// factSeq is the last seq that the Servo gave a fact, and 0 while it gave
	// none.
	factSeq int64
	// core is the id of the core whose welcome the Servo took last, and
	// uuid.Nil() before the first welcome of servo.db.
	core uuid.UUID
	// queue holds each event that the core has not acked, in the order of
	// their numbers.
	queue []protocol.Event
	// conn is the connection after its welcome, and nil while there is none.
	// Only the tests read it, to wait until the Servo takes a welcome.
	conn *conn
	// keepDays is the setting of the core, how many days the folder of a
	// finished task stays: 0 for always, and nil, which removes nothing too,
	// until a core sends it.
	keepDays *int64
	// pausedTasks holds the tasks that the core says are paused.
	pausedTasks []uuid.UUID
	// sessions holds the sessions of this process by their ids.
	sessions map[uuid.UUID]*session
	// loaded holds the sessions of the runs of servo.db until the first
	// welcome resumes them.
	loaded []*session
	// seen holds the id of each forward that this process has read.
	// ponytail: it grows by one id for each forward while the process runs;
	// drop an id once the core acks its taken, as the core sends a forward
	// again only while it holds no taken of it.
	seen map[uuid.UUID]bool
}

// Run runs the Servo until ctx is done: it keeps its link to the core and
// runs its sessions. It returns nil when ctx ends, and an error when the path
// of the core is too long, when it cannot read its id, make its folders or
// open servo.db, when the core speaks another version, or when a write to
// servo.db fails.
func Run(ctx context.Context, cfg Config) error {
	// A harness starts the tools of its agent in another folder. The path stays
	// as given: filepath.Abs drops a link before "..", which names another file.
	if !filepath.IsAbs(cfg.Core) {
		dir, err := os.Getwd()
		if err != nil {
			return fmt.Errorf("find the socket %s: %w", cfg.Core, err)
		}
		cfg.Core = dir + "/" + cfg.Core
	}
	if n := len(cfg.Core); n > maxSocketPath {
		return fmt.Errorf("the socket path %s of the core is %d bytes, and macOS allows %d: give a shorter --core",
			cfg.Core, n, maxSocketPath)
	}
	s, err := newServo(cfg)
	if err != nil {
		return err
	}
	return s.run(ctx)
}

// newServo reads the id of the Servo in <Dir>/id, and the first start makes
// the file, with a new id. Then it opens servo.db, and reads last, the id of
// the core, the queue and the runs in it. It kills the harness that a killed
// Servo left for each run, and makes a session of each run, which the first
// welcome resumes. Only then does it make the folders, as makeDataFolders
// says: an old harness can write into its tree until it stops. The Servo
// closes servo.db at the end of run.
func newServo(cfg Config) (*servo, error) {
	id, err := readID(filepath.Join(cfg.Dir, "id"))
	if err != nil {
		return nil, err
	}
	store, err := openServoStore(cfg.Dir)
	if err != nil {
		return nil, err
	}
	sv, err := store.load()
	if err != nil {
		store.Close()
		return nil, err
	}
	s := &servo{
		store: store, last: sv.last, core: sv.core, queue: sv.queue, factSeq: sv.factSeq,
		cfg: cfg, id: id, uid: os.Getuid(), wake: make(chan struct{}, 1),
		stopWait: 10 * time.Second, termWait: time.Second, signalWait: quitWait, goneWait: 10 * time.Millisecond, listWait: time.Minute,
		gitLimit: 2 * time.Minute, shell: cmp.Or(os.Getenv("SHELL"), "/bin/zsh"), gitProtocols: "https",
		locks: map[string]chan struct{}{}, inspections: make(chan struct{}, maxInspections), treeEntries: maxTreeEntries,
		sweepEvery: time.Hour, sweepNow: make(chan struct{}, 1),
		sessions: map[uuid.UUID]*session{}, seen: map[uuid.UUID]bool{},
	}
	if s.self, err = os.Executable(); err != nil {
		store.Close()
		return nil, fmt.Errorf("read the path of this program: %w", err)
	}
	s.start = &execStarter{usePath: s.usePath}
	s.git = &gitRunner{usePath: s.usePath, allow: "https:ssh", limit: 2 * time.Minute}
	// ponytail: each session with old processes adds up to 2 × termWait to
	// the start, termWait to the SIGKILL and termWait after it; kill them at
	// once when a Servo holds many runs.
	for _, r := range sv.runs {
		s.killOld(r)
		ses := newSession(r)
		s.sessions[r.start.Session] = ses
		s.loaded = append(s.loaded, ses)
	}
	if err = makeDataFolders(cfg.Dir); err != nil {
		store.Close()
		return nil, err
	}
	return s, nil
}

// makeDataFolders makes the folders files, logs, repos and sessions of dir: the
// copies of the files of the sessions, their harness logs, the clones of the
// repositories, and the folders of the tasks. In the
// folder extensions it makes sources, the mirrors of the sources of skills
// and plugins, and sessions and inspect, the trees of the sessions and of the
// inspections, which each start empties first: a Servo that was killed left
// them. It removes the clones and the worktrees that did not end, in repos, in
// sources and in sessions.
func makeDataFolders(dir string) error {
	for _, sub := range []string{"extensions/sessions", "extensions/inspect"} {
		if err := removeTree(filepath.Join(dir, sub)); err != nil {
			// A tree that stays stops no start: each session and each
			// inspection writes a new folder, named by its own id.
			log.Printf("[WARN] empty the folder %s: %v", sub, err)
		}
	}
	for _, sub := range []string{"files", "logs", "repos", "sessions", "extensions/sources", "extensions/sessions", "extensions/inspect"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o700); err != nil {
			return fmt.Errorf("make the folder %s: %w", sub, err)
		}
	}
	for _, sub := range []string{"repos", "sessions", "extensions/sources"} {
		if err := removeClones(filepath.Join(dir, sub)); err != nil {
			return err
		}
	}
	return nil
}

// readID reads the id in path, and makes the file with a new id when there
// is none. A file that holds no id is an error, and stays as it is: the core
// knows the old id, and a new one would make each session of it lost.
func readID(path string) (uuid.UUID, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		id := uuid.NewV7()
		err = os.WriteFile(path, []byte(id.String()+"\n"), 0o600)
		if err != nil {
			return id, fmt.Errorf("write the id: %w", err)
		}
		return id, nil
	}
	if err != nil {
		return uuid.UUID{}, fmt.Errorf("read the id: %w", err)
	}
	id, err := uuid.Parse(strings.TrimSpace(string(b)))
	if err != nil {
		return uuid.UUID{}, fmt.Errorf("the file %s holds no id: put the id of this Servo back in it, or delete it for a new id", path)
	}
	return id, nil
}

// removeClones removes each clone and each worktree in dir that did not end: a
// folder whose name starts with tempPrefix.
func removeClones(dir string) error {
	// Not a glob: the data folder can hold the characters of a pattern.
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("find the clones that did not end: %w", err)
	}
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), tempPrefix) {
			continue
		}
		err = removeTree(filepath.Join(dir, e.Name()))
		if err != nil {
			// It has a name that nothing uses, so it stops no start.
			log.Printf("[WARN] a clone that did not end stays: %v", err)
		}
	}
	return nil
}
