package core

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// githubPattern is a GitHub owner or owner/name, in ASCII. A managed user of
// GitHub Enterprise has an underscore in its name, as octocat_acme.
var githubPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,39}(/[A-Za-z0-9._-]{1,100})?$`)

// manage runs a command that keeps workspaces, projects, grants or extensions: an add of
// one of the three, or a remove of a grant, or an add or a remove of an extension. It reports false for a message
// that is none of them. Like command, it runs under c.mu and sends the client
// one result.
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
	case protocol.AddExtension:
		id = m.ID
		outcome, reason, err = c.addExtension(m)
	case protocol.RemoveExtension:
		id = m.ID
		outcome, reason, err = c.removeExtension(m)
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

// cleanName is cleanText for a name, which may not be empty.
func cleanName(s string) (string, string) {
	name, why := cleanText(s, 100, "name")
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

// githubResource gives r in lower case, and whether it is a GitHub owner or
// owner/name. It checks r before it lowers it: ToLower makes the Kelvin sign
// an ASCII k.
func githubResource(r string) (string, bool) {
	if !githubPattern.MatchString(r) {
		return r, false
	}
	r = strings.ToLower(r)
	_, name, _ := strings.Cut(r, "/")
	return r, name != "." && name != ".."
}

// scope checks the workspace, the project and the repository of a dispatch.
// It gives d with its workspace (the project's, when it names a project) and
// its repository in lower case, and the reason to refuse the dispatch, or "".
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
	if d.Repository == nil {
		return d, "", nil
	}
	repository, ok := githubResource(*d.Repository)
	if !ok || !strings.Contains(repository, "/") {
		return d, "the repository is not owner/name", nil
	}
	if d.Workspace != nil {
		covered, err := c.store.covers(*d.Workspace, d.Project, repository)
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

// addGrant gives a workspace or a project access to a GitHub resource, unless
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
	if m.Connector != "github" {
		// The reason does not echo the connector: a long one would make the
		// result longer than MaxMessageBytes.
		return refuse("the core does not know the connector")
	}
	resource, ok := githubResource(m.Resource)
	if !ok {
		return refuse("the resource is not a GitHub owner or owner/name")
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
