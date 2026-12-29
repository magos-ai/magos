package core

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// manage runs a command that adds a workspace, a project, a grant or an
// extension, removes a grant or an extension, or changes a grant or the
// settings. It reports
// false for any other message. Like command, it runs under c.mu and sends the
// client one result.
func (c *core) manage(k *conn, m protocol.Message) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	var (
		id      uuid.UUID
		outcome protocol.Outcome
		reason  string
		err     error
	)
	switch m := m.(type) {
	case protocol.AddWorkspace:
		id = m.ID
		outcome, reason, err = c.addWorkspace(m)
	case protocol.AddProject:
		id = m.ID
		outcome, reason, err = c.addProject(m)
	case protocol.AddGrant:
		id = m.ID
		outcome, reason, err = c.addGrant(m)
	case protocol.RemoveGrant:
		id = m.ID
		outcome, reason, err = c.removeGrant(m)
	case protocol.ChangeGrant:
		id = m.ID
		outcome, reason, err = c.changeGrant(m)
	case protocol.AddExtension:
		id = m.ID
		outcome, reason, err = c.addExtension(m)
	case protocol.RemoveExtension:
		id = m.ID
		outcome, reason, err = c.removeExtension(m)
	case protocol.ChangeSettings:
		id = m.ID
		outcome, reason, err = c.changeSettings(m)
	default:
		return false
	}
	if err != nil {
		// The client sends the command again when it connects again.
		k.logClose(fmt.Errorf("run the command %v: %w", id, err))
		k.close()
		return true
	}
	r := protocol.CommandResult{ID: id, Outcome: outcome}
	if reason != "" {
		r.Reason = &reason
	}
	k.send(r)
	return true
}

// refuse gives the outcome of a refused command.
func refuse(reason string) (protocol.Outcome, string, error) {
	return protocol.OutcomeRefused, reason, nil
}

// cleanText trims s, and gives the reason when the result has more than limit
// characters. what names the text in the reason.
func cleanText(s string, limit int, what string) (string, string) {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > limit {
		return s, "the " + what + " is longer than " + strconv.Itoa(limit) + " characters"
	}
	return s, ""
}

// oneLine puts each run of white space in s as one space: a name stands in a
// menu item, a notification and a row, where a line break breaks the line.
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// cleanName is cleanText for a name, which is one line and may not be empty.
func cleanName(s string) (string, string) {
	name, why := cleanText(oneLine(s), 100, "name")
	if why == "" && name == "" {
		why = "the name is empty"
	}
	return name, why
}

// cleanLook is cleanText for a key of the look, as a color, a glyph or a
// detail, of 32 characters at most: it
// gives nil for none or for an empty one.
func cleanLook(s *string, what string) (*string, string) {
	if s == nil {
		return nil, ""
	}
	v, why := cleanText(*s, 32, what)
	if why != "" || v == "" {
		return nil, why
	}
	return &v, ""
}

// scope checks the workspace, the project, and the connector and the
// repository of a dispatch. It gives d with its workspace (the project's, when
// it names a project) and its repository in lower case, and the reason to
// refuse the dispatch, or "".
// The caller holds c.mu.
func (c *core) scope(d protocol.Dispatch) (protocol.Dispatch, string, error) {
	switch {
	case d.Project != nil:
		w, found, err := c.store.projectWorkspace(*d.Project)
		if err != nil {
			return d, "", err
		}
		if !found {
			return d, "the project does not exist", nil
		}
		if d.Workspace != nil && *d.Workspace != w {
			return d, "the project is in another workspace", nil
		}
		d.Workspace = &w
	case d.Workspace != nil:
		found, err := c.store.workspaceExists(*d.Workspace)
		if err != nil {
			return d, "", err
		}
		if !found {
			return d, "the workspace does not exist", nil
		}
	}
	// The log keeps a connector for good: it is one that the core knows.
	if d.Connector != nil {
		if _, ok := builtIn.byID[*d.Connector]; !ok {
			return d, "the core does not know the connector", nil
		}
	}
	if d.Repository == nil {
		return d, "", nil
	}
	if d.Connector == nil {
		return d, "a repository needs its connector", nil
	}
	if builtIn.byID[*d.Connector].Clone == "" {
		return d, "the connector has no clone address", nil
	}
	repository, why := cleanPath(*d.Repository)
	if why != "" {
		return d, "the repository is not a path: " + why, nil
	}
	if d.Workspace != nil {
		covered, err := c.store.covers(*d.Workspace, d.Project, *d.Connector, repository)
		if err != nil {
			return d, "", err
		}
		if covered {
			d.Repository = &repository
			return d, "", nil
		}
	}
	return d, "no grant of the project or of its workspace covers " + repository, nil
}

// addWorkspace makes a workspace, unless one has the id of m.
func (c *core) addWorkspace(m protocol.AddWorkspace) (protocol.Outcome, string, error) {
	found, err := c.store.workspaceExists(m.ID)
	if err != nil {
		return "", "", err
	}
	if found {
		return protocol.OutcomeAlreadyDone, "", nil
	}
	// A main agent has the id of its place, so a place of another kind with
	// this id would need a second agent with it.
	inUse, err := c.store.agentExists(m.ID)
	if err != nil {
		return "", "", err
	}
	if inUse {
		return refuse("the id is in use")
	}
	name, why := cleanName(m.Name)
	if why != "" {
		return refuse(why)
	}
	color, why := cleanLook(m.Color, "color")
	if why != "" {
		return refuse(why)
	}
	glyph, why := cleanLook(m.Glyph, "glyph")
	if why != "" {
		return refuse(why)
	}
	if err := c.store.insertWorkspace(protocol.AddWorkspace{ID: m.ID, Name: name, Color: color, Glyph: glyph}); err != nil {
		return "", "", err
	}
	return protocol.OutcomeDone, "", nil
}

// addProject makes a project in a workspace, unless one has the id of m.
func (c *core) addProject(m protocol.AddProject) (protocol.Outcome, string, error) {
	_, found, err := c.store.projectWorkspace(m.ID)
	if err != nil {
		return "", "", err
	}
	if found {
		return protocol.OutcomeAlreadyDone, "", nil
	}
	// A main agent has the id of its place, so a place of another kind with
	// this id would need a second agent with it.
	inUse, err := c.store.agentExists(m.ID)
	if err != nil {
		return "", "", err
	}
	if inUse {
		return refuse("the id is in use")
	}
	exists, err := c.store.workspaceExists(m.Workspace)
	if err != nil {
		return "", "", err
	}
	if !exists {
		return refuse("the workspace does not exist")
	}
	name, why := cleanName(m.Name)
	if why != "" {
		return refuse(why)
	}
	color, why := cleanLook(m.Color, "color")
	if why != "" {
		return refuse(why)
	}
	detail, why := cleanLook(m.Detail, "detail")
	if why != "" {
		return refuse(why)
	}
	m.Name, m.Color, m.Detail = name, color, detail
	if err := c.store.insertProject(m); err != nil {
		return "", "", err
	}
	return protocol.OutcomeDone, "", nil
}

// addGrant gives a workspace or a project access to a resource of a connector, unless
// a grant has the id of m.
func (c *core) addGrant(m protocol.AddGrant) (protocol.Outcome, string, error) {
	found, _, err := c.store.grantState(m.ID)
	if err != nil {
		return "", "", err
	}
	if found {
		return protocol.OutcomeAlreadyDone, "", nil
	}
	if (m.Workspace == nil) == (m.Project == nil) {
		return refuse("a grant names one workspace or one project")
	}
	why, err := c.missingOwner(m.Workspace, m.Project)
	if err != nil {
		return "", "", err
	}
	if why != "" {
		return refuse(why)
	}
	if _, ok := builtIn.byID[m.Connector]; !ok {
		// The reason does not echo the connector: a long one would make the
		// result longer than MaxMessageBytes.
		return refuse("the core does not know the connector")
	}
	resource, why := cleanPath(m.Resource)
	if why != "" {
		return refuse("the resource is not a path: " + why)
	}
	hint, why := cleanText(m.Hint, 1000, "hint")
	if why != "" {
		return refuse(why)
	}
	g := protocol.Grant{ID: m.ID, Connector: m.Connector, Resource: resource, Hint: hint}
	live, err := c.store.liveGrant(g, m.Workspace, m.Project)
	if err != nil {
		return "", "", err
	}
	if live {
		return refuse("the workspace or the project has a grant of this resource already")
	}
	err = c.store.insertGrant(g, m.Workspace, m.Project)
	if err != nil {
		return "", "", err
	}
	return protocol.OutcomeDone, "", nil
}

// missingOwner gives the reason to refuse a grant whose workspace or project
// does not exist, or "". One of the two is not nil.
func (c *core) missingOwner(workspace, project *uuid.UUID) (string, error) {
	if workspace != nil {
		exists, err := c.store.workspaceExists(*workspace)
		if err != nil || exists {
			return "", err
		}
		return "the workspace does not exist", nil
	}
	_, exists, err := c.store.projectWorkspace(*project)
	if err != nil || exists {
		return "", err
	}
	return "the project does not exist", nil
}

// removeGrant removes a grant. A grant that is removed already is already done.
func (c *core) removeGrant(m protocol.RemoveGrant) (protocol.Outcome, string, error) {
	found, removed, err := c.store.grantState(m.Grant)
	if err != nil {
		return "", "", err
	}
	if !found {
		return refuse("the grant does not exist")
	}
	if removed {
		return protocol.OutcomeAlreadyDone, "", nil
	}
	if err := c.store.removeGrant(m.Grant); err != nil {
		return "", "", err
	}
	return protocol.OutcomeDone, "", nil
}

// changeGrant sets the hint of a grant. A grant whose hint is that hint
// already, as at a resend, is already done.
func (c *core) changeGrant(m protocol.ChangeGrant) (protocol.Outcome, string, error) {
	found, removed, err := c.store.grantState(m.Grant)
	if err != nil {
		return "", "", err
	}
	switch {
	case !found:
		return refuse("the grant does not exist")
	case removed:
		return refuse("the grant is removed")
	}
	hint, why := cleanText(m.Hint, 1000, "hint")
	if why != "" {
		return refuse(why)
	}
	changed, err := c.store.changeHint(m.Grant, hint)
	if err != nil {
		return "", "", err
	}
	if !changed {
		return protocol.OutcomeAlreadyDone, "", nil
	}
	return protocol.OutcomeDone, "", nil
}
