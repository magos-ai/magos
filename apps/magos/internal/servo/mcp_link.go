package servo

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"time"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// coreLink sends the commands of the agent of a task to the core. Each command
// goes on a connection of its own, so the link holds no state between two.
type coreLink struct {
	core    string        // the socket of the core
	session uuid.UUID     // the session of the agent
	uid     int           // the user that must run the core
	limit   time.Duration // how long a command waits for the core and for its Servo
	pause   time.Duration // the wait between two tries
}

func newCoreLink(cfg MCPConfig) coreLink {
	return coreLink{core: cfg.Core, session: cfg.Session, uid: os.Getuid(), limit: 30 * time.Second, pause: 250 * time.Millisecond}
}

// stopError is an error that no other try can change.
type stopError struct{ error }

// errNoAnswer is the error of a command whose result did not come.
var errNoAnswer = errors.New("the core does not answer. It can still have taken the command, and a second call can do the same thing twice")

// do sends the command m, whose id is id, and gives its result. It sends the
// same message again after a link that broke and while the Servo is not there:
// the core runs a command once, and gives a second one with its id the first
// result. The error of a refused command is the reason of the core.
func (l coreLink) do(ctx context.Context, id uuid.UUID, m protocol.Message) (protocol.CommandResult, error) {
	line, err := protocol.Marshal(m)
	if err != nil {
		return protocol.CommandResult{}, fmt.Errorf("write the command: %w", err)
	}
	if len(line) > protocol.MaxMessageBytes {
		return protocol.CommandResult{}, errors.New("the message is too long")
	}
	ctx, cancel := context.WithTimeout(ctx, l.limit)
	defer cancel()
	last := errors.New("the core does not answer")
	for {
		r, err := l.try(ctx, id, m)
		var stop stopError
		switch {
		case errors.As(err, &stop):
			return r, stop.error
		case errors.Is(err, errNoAnswer):
			last = err
		case err != nil:
			// The core is away.
		case r.Outcome == protocol.OutcomeDone || r.Outcome == protocol.OutcomeAlreadyDone:
			return r, nil
		case r.Outcome == protocol.OutcomeUnavailable:
			last = reason(r)
		default:
			return r, reason(r)
		}
		select {
		case <-ctx.Done():
			return protocol.CommandResult{}, last
		case <-time.After(l.pause):
		}
	}
}

// reason gives the reason of a result as an error.
func reason(r protocol.CommandResult) error {
	if r.Reason == nil {
		return fmt.Errorf("the core answered %s", r.Outcome)
	}
	return errors.New(*r.Reason)
}

// try sends the command once, on a new connection, and waits for its result
// until ctx ends.
func (l coreLink) try(ctx context.Context, id uuid.UUID, m protocol.Message) (protocol.CommandResult, error) {
	var (
		none protocol.CommandResult
		d    net.Dialer
	)
	nc, err := d.DialContext(ctx, "unix", l.core)
	if err != nil {
		return none, fmt.Errorf("dial the core: %w", err)
	}
	defer nc.Close()
	defer context.AfterFunc(ctx, func() { nc.Close() })()
	if err = checkCore(nc, l.core, l.uid); err != nil {
		return none, stopError{err}
	}
	r, w := protocol.NewReader(nc), protocol.NewWriter(nc)
	err = w.Write(protocol.Hello{Role: protocol.RoleSession, Version: protocol.Version, Session: &l.session})
	if err != nil {
		return none, fmt.Errorf("greet the core: %w", err)
	}
	sent := false
	for {
		got, err := r.Read()
		if err != nil && sent {
			return none, errNoAnswer
		}
		if err != nil {
			return none, fmt.Errorf("read the core: %w", err)
		}
		switch got := got.(type) {
		case protocol.VersionMismatch:
			return none, stopError{fmt.Errorf("the core speaks version %d, and the tools %d", got.Version, protocol.Version)}
		case protocol.Welcome:
			if err := w.Write(m); err != nil {
				return none, fmt.Errorf("send the command: %w", err)
			}
			sent = true
		case protocol.CommandResult:
			if got.ID == id {
				return got, nil
			}
		}
	}
}
