package core

import (
	_ "embed"
	json "encoding/json/v2"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// maxPath is the most characters of a resource or a repository.
const maxPath = 400

//go:embed connectors.json
var connectorsFile []byte

// builtIn holds the connectors of connectors.json. Run does not start when
// builtInErr is not nil.
var builtIn, builtInErr = loadConnectors(connectorsFile)

// connectorID is the form of the id of a connector.
var connectorID = regexp.MustCompile(`^[a-z0-9-]{1,40}$`)

// connectorEntry is an entry of connectors.json. A service is data: no code
// of Magos names one.
type connectorEntry struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Resource  *string  `json:"resource"`  // the label of the resource field of the app
	Example   *string  `json:"example"`   // the placeholder of that field
	Help      *string  `json:"help"`      // the line under that field
	Many      *string  `json:"many"`      // the kind of a resource that holds others
	One       *string  `json:"one"`       // the kind of a resource that holds none
	Web       *string  `json:"web"`       // the address of the page of a path, with {path}
	WebCommit *string  `json:"webCommit"` // the page of a commit of a repository, with {path} and {commit}
	WebTag    *string  `json:"webTag"`    // the page of a tag of a repository, with {path} and {tag}
	Clone     string   `json:"clone"`     // the clone address, with {path}; "" for none
	List      []string `json:"list"`      // the command that lists the resources; nil for none
}

// connectors are the connectors that the core knows: by id, and as the list
// that a welcome gives, with no clone address and no command.
type connectors struct {
	byID map[string]connectorEntry
	list []protocol.Connector
}

// loadConnectors reads a JSON list of connector entries, and refuses a bad
// entry.
func loadConnectors(data []byte) (connectors, error) {
	var entries []connectorEntry
	if err := json.Unmarshal(data, &entries, json.RejectUnknownMembers(true)); err != nil {
		return connectors{}, fmt.Errorf("read the connectors: %w", err)
	}
	cs := connectors{byID: map[string]connectorEntry{}, list: []protocol.Connector{}}
	for i, e := range entries {
		why := e.validate()
		if _, twice := cs.byID[e.ID]; twice {
			why = "the id is in the list twice"
		}
		if why != "" {
			return connectors{}, fmt.Errorf("connector %d of the list: %s", i+1, why)
		}
		cs.byID[e.ID] = e
		c := protocol.Connector{ID: e.ID, Title: e.Title, Resource: e.Resource, Example: e.Example,
			Help: e.Help, Many: e.Many, One: e.One, Web: e.Web, WebCommit: e.WebCommit, WebTag: e.WebTag}
		if e.List != nil {
			c.List = new(true)
		}
		cs.list = append(cs.list, c)
	}
	return cs, nil
}

// cloneAddress gives the clone address of the path in the connector: each
// part of the path escaped. It is false for an unknown connector and for one
// with no clone address.
func (cs connectors) cloneAddress(id, path string) (string, bool) {
	e, ok := cs.byID[id]
	if !ok || e.Clone == "" {
		return "", false
	}
	parts := strings.Split(path, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return strings.ReplaceAll(e.Clone, "{path}", strings.Join(parts, "/")), true
}

// validate gives the reason why the entry is bad, or "".
func (e connectorEntry) validate() string {
	switch {
	case !connectorID.MatchString(e.ID):
		return "the id is not 1 to 40 of a-z, 0-9 and -"
	case strings.TrimSpace(e.Title) == "":
		return "the title is empty"
	case e.Clone != "" && (!strings.HasPrefix(e.Clone, "https://") || !strings.Contains(e.Clone, "{path}")):
		return "the clone address does not start with https:// or has no {path}"
	case e.Web != nil && !isPage(*e.Web):
		return "the web address does not start with https:// or has no {path}"
	case e.WebCommit != nil && (!isPage(*e.WebCommit) || !strings.Contains(*e.WebCommit, "{commit}")):
		return "the commit address does not start with https:// or has no {path} or {commit}"
	case e.WebTag != nil && (!isPage(*e.WebTag) || !strings.Contains(*e.WebTag, "{tag}")):
		return "the tag address does not start with https:// or has no {path} or {tag}"
	case e.List != nil && len(e.List) == 0:
		return "the list command is empty"
	}
	return ""
}

// isPage reports whether address is an https address with {path}.
func isPage(address string) bool {
	return strings.HasPrefix(address, "https://") && strings.Contains(address, "{path}")
}

// cleanPath gives s trimmed and in lower case, and the reason when it is not
// a path: parts that are not empty, . or .., split by /.
func cleanPath(s string) (string, string) {
	s = strings.ToLower(strings.TrimSpace(s))
	switch {
	case s == "":
		return "", "it is empty"
	case utf8.RuneCountInString(s) > maxPath:
		return "", "it is longer than " + strconv.Itoa(maxPath) + " characters"
	case strings.ContainsFunc(s, func(r rune) bool { return r == '\\' || r == ' ' || !unicode.IsPrint(r) }):
		return "", `it holds a \, a space or a character that does not print`
	}
	for p := range strings.SplitSeq(s, "/") {
		switch p {
		case "":
			return "", "a part is empty"
		case ".", "..":
			return "", "a part is . or .."
		}
	}
	return s, ""
}

// parents gives the path and each path above it, as a, a/b and a/b/c for
// a/b/c.
func parents(path string) []string {
	var out []string
	for i, r := range path {
		if r == '/' {
			out = append(out, path[:i])
		}
	}
	return append(out, path)
}
