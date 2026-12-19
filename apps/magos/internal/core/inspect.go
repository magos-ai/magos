package core

import (
	"log"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// checkRef gives the reason to refuse a ref, or "". A ref is a branch, a tag
// or a commit: it cannot start like a flag of git.
func checkRef(ref *string) string {
	if ref == nil {
		return ""
	}
	r := *ref
	if r == "" || r[0] == '-' || utf8.RuneCountInString(r) > 256 ||
		strings.ContainsFunc(r, func(c rune) bool { return c == ' ' || isControl(c) }) {
		return "the ref is not a branch, a tag or a commit"
	}
	return ""
}

// startInspect forwards the inspection of a git link to a Servo, as a fetch
// goes. The Servo answers with one inspected, and the core ends the
// inspection with it. A refused or an unavailable inspection gets its result
// at once.
func (c *core) startInspect(k *conn, m protocol.Inspect) {
	c.mu.Lock()
	defer c.mu.Unlock()
	send := func(o protocol.Outcome, why string) {
		k.send(protocol.CommandResult{ID: m.ID, Outcome: o, Reason: &why})
	}
	why := checkSource(m.Source)
	if why == "" {
		_, why = checkTreePath(m.Path)
	}
	if why == "" {
		why = checkRef(m.Ref)
	}
	if why == "" && m.From != nil && !commitPattern.MatchString(*m.From) {
		why = "from is not a full commit id"
	}
	if why != "" {
		send(protocol.OutcomeRefused, why)
		return
	}
	var servo uuid.UUID
	if m.Servo == nil && len(c.servos) > 0 {
		// pick refuses when two are connected: an inspection takes the
		// first that can inspect, as the list of a connector takes the
		// first.
		servo = c.firstServo()
		for _, id := range slices.SortedFunc(maps.Keys(c.servos), uuid.UUID.Compare) {
			if c.servos[id].harnesses != nil {
				servo = id
				break
			}
		}
	} else {
		servo, why = c.pick(m.Servo)
	}
	if why != "" {
		send(protocol.OutcomeUnavailable, why)
		return
	}
	sc := c.servos[servo]
	if sc.harnesses == nil {
		send(protocol.OutcomeUnavailable, "the Servo cannot inspect a link: update it")
		return
	}
	id := uuid.NewV7()
	c.fetches[id] = &fetch{client: k, clientID: m.ID, servo: sc, inspect: true}
	sc.send(protocol.Inspect{ID: id, Source: m.Source, Path: m.Path, Ref: m.Ref, From: m.From})
}

// inspected passes the answer of the Servo sc to the client of its inspection
// and ends it. An answer with an id that the core does not wait for on this
// connection is dropped.
func (c *core) inspected(sc *servoConn, m protocol.Inspected) {
	c.mu.Lock()
	defer c.mu.Unlock()
	f := c.fetches[m.ID]
	if f == nil || f.servo != sc || !f.inspect {
		log.Printf("[WARN] skipped: %s sent an inspected that the core does not wait for", sc.who)
		return
	}
	delete(c.fetches, m.ID)
	why := m.Error
	m.ID = f.clientID
	f.client.send(m)
	r := protocol.CommandResult{ID: f.clientID, Outcome: protocol.OutcomeDone}
	if why != nil {
		r.Outcome, r.Reason = protocol.OutcomeUnavailable, why
	}
	f.client.send(r)
}
