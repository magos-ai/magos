package core

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"net/url"
	"slices"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// servoConn is the connection of one Servo after its hello. Its fields
// change under c.mu.
type servoConn struct {
	*conn
	id uuid.UUID
	// live holds the live sessions of the hello, and noted the sessions of
	// this Servo that the overview held at the hello.
	live, noted []uuid.UUID
	// last is the last number of the hello: the replay ends when the core
	// has acked it.
	last int64
	// harnesses holds the harnesses that the hello says can take skills and
	// plugins, nil for a build that says none.
	harnesses *[]string
	// tasks is true when the hello says that the Servo makes one folder for a
	// task, and can pause a session.
	tasks bool
	// replayed is true once the replay after the hello has ended.
	replayed bool
	// drained is true once the forwards that waited at the replay have all
	// gone (drain).
	drained bool
}

// serveServo runs the connection of a Servo after its hello.
func (c *core) serveServo(ctx context.Context, k *conn, r *protocol.Reader, h protocol.Hello) {
	if h.Servo == nil {
		log.Printf("[WARN] closed: a connection: the hello of a Servo has no servo")
		return
	}
	sc := &servoConn{conn: k, id: *h.Servo, live: h.Live, harnesses: h.Extensions, tasks: h.Tasks != nil && *h.Tasks}
	k.who = "Servo " + sc.id.String()
	c.wg.Go(k.write)
	defer c.servoGone(ctx, sc)
	if err := c.helloServo(sc, h); err != nil {
		k.logClose(err)
		return
	}
	for {
		m, err := r.Read()
		if err != nil {
			k.readFailed(err)
			return
		}
		switch m := m.(type) {
		case protocol.Event:
			if err := c.event(sc, m); err != nil {
				k.logClose(err)
				return
			}
		case protocol.Part:
			c.part(sc, m)
		case protocol.Inspected:
			c.inspected(sc, m)
		default:
			log.Printf("[WARN] skipped: %s sent the message %s", k.who, protocol.Name(m))
		}
	}
}

// helloServo answers the hello of a Servo, and starts its replay: the Servo
// sends again each event past stored. A connection with the id of a
// connected Servo closes the older one.
func (c *core) helloServo(sc *servoConn, h protocol.Hello) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	stored, err := c.store.servoAcked(sc.id)
	if err != nil {
		return err
	}
	settings, err := c.store.settings()
	if err != nil {
		return err
	}
	if old := c.servos[sc.id]; old != nil {
		log.Printf("[INFO] closed: %s: a new connection of it came", old.who)
		old.close()
	}
	c.servos[sc.id] = sc
	welcome := protocol.Welcome{Version: protocol.Version, Core: c.store.coreID(), Stored: stored, Settings: &settings}
	if sc.tasks {
		sessions, tasks := c.pausedOf(sc.id)
		welcome.PausedSessions, welcome.PausedTasks = &sessions, &tasks
	}
	sc.send(welcome)
	v := sc.id
	if _, _, err := c.addEntry(protocol.LogEntry{At: now(), Servo: &v, Body: protocol.ServoConnected{Live: h.Live}}); err != nil {
		return err
	}
	for _, s := range c.fold.Sessions() {
		if s.Servo == sc.id {
			sc.noted = append(sc.noted, s.ID)
		}
	}
	if h.Last == nil || *h.Last <= stored {
		c.finishReplay(sc.id)
	} else {
		sc.last = *h.Last
	}
	return nil
}

// event takes one event of a Servo and acks it. It returns an error when the
// connection must close.
func (c *core) event(sc *servoConn, ev protocol.Event) error {
	c.stopAt("beforeStore")
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.servos[sc.id] != sc {
		return errors.New("a new connection of this Servo took its place")
	}
	if err := c.take(sc, ev); err != nil {
		return err
	}
	sc.send(protocol.Ack{Seq: ev.Seq})
	if !sc.replayed && ev.Seq >= sc.last {
		c.finishReplay(sc.id)
	}
	return nil
}

// take stores an event once, or refuses or skips it. The core acks a refused
// or a skipped event too, so it marks its number as acked. The caller holds
// c.mu.
func (c *core) take(sc *servoConn, ev protocol.Event) error {
	what := fmt.Sprintf("event %d of %s", ev.Seq, sc.who)
	if ev.Seq < 1 {
		// The store keeps a number of 0 or less as no number, with no guard
		// against a copy.
		log.Printf("[WARN] refused: %s: its number is below 1", what)
		return nil
	}
	if u, ok := ev.Body.(protocol.UnknownEventBody); ok {
		log.Printf("[WARN] skipped: %s: the core does not know the kind %q", what, u.Tag)
		return c.store.markAcked(sc.id, ev.Seq)
	}
	why := c.refusal(sc.id, ev)
	if why == "" {
		v, s := sc.id, ev.Session
		report, err := c.report(s, ev.Body)
		if err != nil {
			return err
		}
		es, err := c.addEvent(protocol.LogEntry{At: ev.At, Servo: &v, Session: &s, Body: ev.Body}, ev.Seq, report)
		switch {
		case err == nil && len(es) > 0:
			c.stopAt("afterStore")
			for _, e := range es[1:] {
				c.forward(e)
			}
			return nil
		case err == nil:
			log.Printf("[INFO] copy: %s is stored already", what)
			return nil
		case !errors.Is(err, errTooLong) && !errors.Is(err, errUnreadable):
			return err
		}
		why = err.Error()
	}
	log.Printf("[WARN] refused: %s: %s", what, why)
	return c.store.markAcked(sc.id, ev.Seq)
}

// refusal gives the reason to refuse an event, or "" to take it. A Servo
// speaks only for its own sessions, and never makes a kind of the core. The
// caller holds c.mu.
func (c *core) refusal(servo uuid.UUID, ev protocol.Event) string {
	switch b := ev.Body.(type) {
	case protocol.Dispatched, protocol.Sent, protocol.Answered, protocol.CancelRequested,
		protocol.TaskPaused, protocol.TaskContinued, protocol.Paused, protocol.Continued,
		protocol.TaskNamed, protocol.ServoConnected, protocol.ServoLost, protocol.SessionLost:
		return "only the core makes a " + protocol.Name(b)
	case protocol.Ended:
		// The fold makes the outcome the status of the session, and an app
		// that does not know the status cannot read the overview.
		if !slices.Contains([]protocol.Ending{protocol.EndingDone, protocol.EndingFailed, protocol.EndingCancelled}, b.Outcome) {
			return "its outcome is not done, failed or cancelled"
		}
	case protocol.LinkRef:
		if !web(b.URL) {
			return "its link is not http or https"
		}
	case protocol.Question:
		for _, a := range b.Attachments {
			if l, ok := a.(protocol.LinkRef); ok && !web(l.URL) {
				return "the link of an attachment is not http or https"
			}
		}
	}
	if s, ok := c.fold.Session(ev.Session); !ok || s.Servo != servo {
		return "its session is not a session of this Servo"
	}
	return ""
}

// web reports whether raw is an http or an https URL.
func web(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https")
}

// finishReplay ends the replay of a Servo after its hello: the core has
// stored, refused or skipped each event of it up to the last of the hello.
// Each session that the core noted at the hello, that the Servo does not
// list as live, and that has not ended, is lost, and the agent of its task gets
// a report. A session dispatched after
// the hello is not noted, so it is not lost. Then drain gives the Servo each
// forward in pending for a session that it holds. The caller holds c.mu.
func (c *core) finishReplay(servo uuid.UUID) {
	sc := c.servos[servo]
	sc.replayed = true
	for _, id := range sc.noted {
		if s, _ := c.fold.Session(id); slices.Contains(sc.live, id) || ended(s.Status) {
			continue
		}
		v, s := servo, id
		lost := protocol.LogEntry{At: now(), Servo: &v, Session: &s, Body: protocol.SessionLost{}}
		report, err := c.report(s, lost.Body)
		if err == nil {
			_, err = c.addEvent(lost, 0, report)
		}
		if err != nil {
			sc.logClose(err)
			sc.close()
			return
		}
	}
	waiting := c.waitingFor(sc, 0)
	c.wg.Go(func() { c.drain(sc, waiting) })
}

// drain puts each forward of waiting in the queue of sc, in the order of the
// log. put waits for room, so drain runs outside c.mu. A forward that a client
// adds meanwhile waits in pending, and drain puts it next. drain sets drained
// when no forward is left. It ends when the connection closes, or when a new
// connection of the Servo takes its place.
func (c *core) drain(sc *servoConn, waiting []protocol.LogEntry) {
	var last int64
	for {
		for _, e := range waiting {
			if !sc.put(forwardOf(e)) {
				return
			}
			last = e.Seq
		}
		c.mu.Lock()
		if c.servos[sc.id] != sc {
			c.mu.Unlock()
			return
		}
		waiting = c.waitingFor(sc, last)
		sc.drained = len(waiting) == 0
		c.mu.Unlock()
		if len(waiting) == 0 {
			return
		}
	}
}

// waitingFor gives each forward in pending for a session that sc holds, past
// the entry after, in the order of the log. The caller holds c.mu.
func (c *core) waitingFor(sc *servoConn, after int64) []protocol.LogEntry {
	var es []protocol.LogEntry
	for _, e := range c.pending {
		if *e.Servo == sc.id && e.Seq > after && sc.holds(*e.Session) {
			es = append(es, e)
		}
	}
	slices.SortFunc(es, func(a, b protocol.LogEntry) int { return cmp.Compare(a.Seq, b.Seq) })
	return es
}

// holds reports whether the Servo holds s, a session of it: its hello lists
// s as live, or this connection started s. A session that the core did not
// note at the hello was dispatched after it, so its start went to this
// connection.
func (sc *servoConn) holds(s uuid.UUID) bool {
	return slices.Contains(sc.live, s) || !slices.Contains(sc.noted, s)
}

// servoGone runs when the connection of a Servo ends. It ends the fetches that
// went on that connection, and tells their clients. Only the current
// connection of the Servo adds servoLost: an older one that a new connection
// closed adds none. When the core stops, no connection adds one, and the
// next start adds it.
func (c *core) servoGone(ctx context.Context, sc *servoConn) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.servoFetchesGone(sc)
	if c.servos[sc.id] != sc {
		return
	}
	delete(c.servos, sc.id)
	if ctx.Err() != nil {
		return
	}
	v := sc.id
	if _, _, err := c.addEntry(protocol.LogEntry{At: now(), Servo: &v, Body: protocol.ServoLost{}}); err != nil {
		log.Printf("[ERROR] %s: its servoLost is not stored: %v", sc.who, err)
	}
}
