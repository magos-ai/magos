package core

import (
	"fmt"
	"io/fs"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// commitPattern is a full commit id of git, SHA-1 or SHA-256, in lower case.
var commitPattern = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

// scpPattern is the scp form of a git source, user@host:path.
var scpPattern = regexp.MustCompile(`^[A-Za-z0-9._-]+@[A-Za-z0-9.-]+:.+$`)

// isControl tells whether r is a control character.
func isControl(r rune) bool { return r < ' ' || r == 0x7f }

// checkSource gives the reason to refuse a git source, or "". The core reads
// no login: git uses the credentials of the person.
func checkSource(s string) string {
	const notGit = "the source is not a git URL of https or ssh, or user@host:path"
	if utf8.RuneCountInString(s) > 2048 {
		return "the source is longer than 2048 characters"
	}
	if s == "" || s[0] == '-' || strings.ContainsFunc(s, func(r rune) bool { return r == ' ' || isControl(r) }) {
		return notGit
	}
	switch {
	case strings.HasPrefix(s, "https://"), strings.HasPrefix(s, "ssh://"):
		u, err := url.Parse(s)
		if err != nil || u.Hostname() == "" || u.Hostname()[0] == '-' {
			return notGit
		}
		if u.User != nil {
			_, hasPassword := u.User.Password()
			// A user of https is a token; a user of ssh is the account.
			if hasPassword || u.Scheme == "https" {
				return "the source holds a login"
			}
		}
		return ""
	case scpPattern.MatchString(s):
		if strings.HasPrefix(s[strings.Index(s, "@")+1:], "-") {
			return notGit
		}
		return ""
	}
	return notGit
}

// checkTreePath gives the path of a folder inside a repository, "" for none,
// and the reason to refuse it, or "". A .git part names no folder of the
// repository: the Servo refuses it too.
func checkTreePath(p *string) (string, string) {
	if p == nil || *p == "" {
		return "", ""
	}
	if !fs.ValidPath(*p) || *p == "." || strings.ContainsFunc(*p, isControl) || slices.ContainsFunc(strings.Split(*p, "/"), dotGit) {
		return "", "the path is not a folder inside the repository"
	}
	return *p, ""
}

// dotGit reports whether part is .git to the file system of a Mac: in any
// case, and with no code point that HFS+ drops, as is_hfs_dotgit of git lists
// them. It is a copy of the check of the Servo, which the core does not
// import.
func dotGit(part string) bool {
	part = strings.Map(func(r rune) rune {
		switch {
		case r >= '\u200c' && r <= '\u200f', r >= '\u202a' && r <= '\u202e', r >= '\u206a' && r <= '\u206f', r == '\ufeff':
			return -1
		}
		return r
	}, part)
	return strings.EqualFold(part, ".git")
}

// addExtension pins a skill or a plugin to a workspace or a project, unless
// an extension has the id of m. It replaces the live item of the same place,
// source and path.
func (c *core) addExtension(m protocol.AddExtension) (protocol.Outcome, string, error) {
	found, _, err := c.store.extensionState(m.ID)
	if err != nil {
		return "", "", err
	}
	if found {
		return protocol.OutcomeAlreadyDone, "", nil
	}
	if (m.Workspace == nil) == (m.Project == nil) {
		return refuse("an extension names one workspace or one project")
	}
	why, err := c.missingOwner(m.Workspace, m.Project)
	if err != nil {
		return "", "", err
	}
	if why != "" {
		return refuse(why)
	}
	e, why := extensionOf(m)
	if why != "" {
		return refuse(why)
	}
	place, other, err := c.store.clash(e, m.Workspace, m.Project)
	if err != nil {
		return "", "", err
	}
	if place != "" {
		return refuse(fmt.Sprintf("%s has a %s named %s from %s: remove it first.", place, *e.Kind, e.Name, sourceLine(other)))
	}
	if err := c.store.putExtension(e, m.Workspace, m.Project); err != nil {
		return "", "", err
	}
	return protocol.OutcomeDone, "", nil
}

// extensionOf gives the item that m adds, or the reason to refuse m: a
// source, a path, a commit, a name, a ref and a kind that the core does not
// take.
func extensionOf(m protocol.AddExtension) (protocol.Extension, string) {
	if why := checkSource(m.Source); why != "" {
		return protocol.Extension{}, why
	}
	path, why := checkTreePath(m.Path)
	if why != "" {
		return protocol.Extension{}, why
	}
	if !commitPattern.MatchString(m.Commit) {
		return protocol.Extension{}, "the commit is not a full commit id"
	}
	name, why := cleanName(m.Name)
	if why != "" {
		return protocol.Extension{}, why
	}
	if why = checkRef(m.Ref); why != "" {
		return protocol.Extension{}, why
	}
	if m.Ref != nil && !strings.HasPrefix(*m.Ref, "refs/heads/") && !strings.HasPrefix(*m.Ref, "refs/tags/") {
		return protocol.Extension{}, "the ref is not the full name of a branch or a tag"
	}
	// The rule of one name in a place counts on the kind of the Servo; an
	// empty kind is none.
	kind := m.Kind
	if kind != nil && *kind == "" {
		kind = nil
	}
	if kind != nil && *kind != "plugin" && *kind != "skill" {
		return protocol.Extension{}, "the kind is not plugin or skill"
	}
	e := protocol.Extension{ID: m.ID, Source: m.Source, Commit: m.Commit, Name: name, Ref: m.Ref, Kind: kind}
	if path != "" {
		e.Path = &path
	}
	return e, ""
}

// sourceLine gives a source as a person reads it: no scheme, no user, no
// port and no .git, as the app shows it.
func sourceLine(source string) string {
	line := source
	if u, err := url.Parse(source); err == nil && u.Host != "" {
		line = u.Hostname() + u.Path
	} else if _, rest, ok := strings.Cut(source, "@"); ok {
		line = rest
	}
	return strings.TrimSuffix(line, ".git")
}

// removeExtension removes an extension. One that is removed already is
// already done.
func (c *core) removeExtension(m protocol.RemoveExtension) (protocol.Outcome, string, error) {
	found, removed, err := c.store.extensionState(m.Extension)
	if err != nil {
		return "", "", err
	}
	if !found {
		return refuse("the extension does not exist")
	}
	if removed {
		return protocol.OutcomeAlreadyDone, "", nil
	}
	if err := c.store.removeExtension(m.Extension); err != nil {
		return "", "", err
	}
	return protocol.OutcomeDone, "", nil
}

// sessionExtensions gives the items of the place of d for a session of harness
// on servo, nil for none, or the reason to refuse the dispatch. A Servo that
// says no harness list cannot take items. The caller holds c.mu.
func (c *core) sessionExtensions(d protocol.Dispatch, servo uuid.UUID, harness string) (*[]protocol.Extension, string, error) {
	if d.Workspace == nil {
		return nil, "", nil
	}
	items, err := c.store.placeExtensions(*d.Workspace, d.Project)
	if err != nil || len(items) == 0 {
		return nil, "", err
	}
	named := c.servos[servo].harnesses
	switch {
	case named == nil:
		return nil, "the Servo cannot give the skills and plugins of this place: update it", nil
	case !slices.Contains(*named, harness):
		return nil, "", nil
	}
	return &items, "", nil
}
