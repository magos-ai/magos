package servo

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// namePattern is the form of the name of a plugin or a lone skill.
var namePattern = regexp.MustCompile(`^[a-z0-9-]{1,64}$`)

const (
	manifestFile = ".claude-plugin/plugin.json"
	skillFile    = "SKILL.md"
	// maxFrontmatter is the part of a SKILL.md that holds its frontmatter,
	// in bytes.
	maxFrontmatter = 64 << 10
	// maxManifest is the largest JSON file of a plugin, in bytes.
	maxManifest = 1 << 20
)

// treeReadBudget is the most bytes that the read of a tree takes in all, from
// its files and the names of its folders: 32 MiB. Links in a tree can make
// the read take one file many times. A variable, so that a test can lower
// it.
var treeReadBudget int64 = 32 << 20

// treeTimeLimit is the longest time that the read of a tree takes, and the
// check of its links: 2 minutes, as a run of git. A variable, so that a test
// can lower it.
var treeTimeLimit = 2 * time.Minute

// opCost is the least part of treeReadBudget that one operation of the file
// system takes, as a Stat, an entry of a folder or an open, in bytes: the
// budget allows about 131,000 of them. It does not bound their time: a Stat
// through a chain of links can cost 8 ms, so treeTimeLimit does.
const opCost = 256

// metadataKeys are the manifest keys that load and run nothing.
var metadataKeys = []string{
	"name", "version", "description", "author", "homepage", "repository",
	"license", "keywords", "$schema",
}

// handledKeys are the manifest keys that the reader lists as parts.
var handledKeys = []string{"commands", "agents", "skills", "hooks", "mcpServers", "lspServers"}

// readTree lists the parts of the plugin or the lone skill in the tree at
// root. The tree is untrusted: it is read through an os.Root, so that no path
// or link leaves it, and the read takes at most treeReadBudget bytes and
// treeTimeLimit. The end of ctx ends it between two reads. It leaves ID,
// Commit, Files and Diff unset.
func readTree(ctx context.Context, root string) (protocol.Inspected, error) {
	ctx, cancel := limitTree(ctx)
	defer cancel()
	rt, err := os.OpenRoot(root)
	if err != nil {
		return protocol.Inspected{}, fmt.Errorf("open tree %s: %w", root, err)
	}
	defer rt.Close()
	t := &treeFiles{fsys: rt.FS(), left: treeReadBudget}
	if _, err := fs.Stat(t.fsys, manifestFile); err == nil {
		return readPlugin(ctx, t)
	}
	if _, err := fs.Stat(t.fsys, skillFile); err == nil {
		return readLoneSkill(ctx, t)
	}
	return protocol.Inspected{}, errors.New("the tree has neither .claude-plugin/plugin.json nor SKILL.md")
}

// limitTree gives ctx with treeTimeLimit, and an error that names the limit
// as its cause.
func limitTree(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeoutCause(ctx, treeTimeLimit, fmt.Errorf("it ran longer than %v", treeTimeLimit))
}

// treeFiles is the files of a tree that a read takes, and the bytes that it
// can still take.
type treeFiles struct {
	fsys fs.FS
	left int64 // the bytes left of treeReadBudget
}

// take counts one operation of the file system that reads n bytes against
// the budget of the tree, at least opCost, after a check of ctx: a stop ends
// the read between two operations.
func (t *treeFiles) take(ctx context.Context, n int64) error {
	if ctx.Err() != nil {
		return fmt.Errorf("read the tree: %w", context.Cause(ctx))
	}
	n = max(n, opCost)
	if n > t.left {
		return errors.New("the tree has more than 32 MiB to read")
	}
	t.left -= n
	return nil
}

func readLoneSkill(ctx context.Context, t *treeFiles) (protocol.Inspected, error) {
	sk, err := t.readSkill(ctx, skillFile, "")
	if err != nil {
		return protocol.Inspected{}, err
	}
	if sk.Name == "" {
		return protocol.Inspected{}, errors.New("SKILL.md has no name in its frontmatter")
	}
	if err := checkName(sk.Name); err != nil {
		return protocol.Inspected{}, err
	}
	return protocol.Inspected{
		Kind:        new("skill"),
		Name:        &sk.Name,
		Description: &sk.Description,
		Skills:      &[]protocol.Skill{sk},
	}, nil
}

func checkName(name string) error {
	if !namePattern.MatchString(name) {
		return fmt.Errorf("the name %q is not lower-case letters, digits and hyphens, at most 64", shortName(name))
	}
	return nil
}

// list returns a pointer to a sorted copy of v, or nil when v is empty.
func list[T any](v []T, c func(a, b T) int) *[]T {
	if len(v) == 0 {
		return nil
	}
	slices.SortFunc(v, c)
	v = slices.CompactFunc(v, func(a, b T) bool { return c(a, b) == 0 })
	return &v
}

// plugin holds the state of the read of one plugin.
type plugin struct {
	*treeFiles
	manifest map[string]jsontext.Value
	other    []string
}

func readPlugin(ctx context.Context, t *treeFiles) (protocol.Inspected, error) {
	data, err := t.readJSON(ctx, manifestFile)
	if err != nil {
		return protocol.Inspected{}, err
	}
	p := &plugin{treeFiles: t}
	if err = json.Unmarshal(data, &p.manifest); err != nil {
		return protocol.Inspected{}, fmt.Errorf("parse %s: %w", manifestFile, err)
	}
	// A null value is an absent key.
	maps.DeleteFunc(p.manifest, func(_ string, v jsontext.Value) bool { return string(bytes.TrimSpace(v)) == "null" })
	name := p.str("name")
	if nameErr := checkName(name); nameErr != nil {
		return protocol.Inspected{}, nameErr
	}
	out := protocol.Inspected{Kind: new("plugin"), Name: &name}
	if v := p.str("version"); v != "" {
		out.Version = &v
	}
	if v := p.str("description"); v != "" {
		out.Description = &v
	}

	skills, err := p.skills(ctx)
	if err != nil {
		return out, err
	}
	commands, err := p.markdown(ctx, "commands")
	if err != nil {
		return out, err
	}
	agents, err := p.markdown(ctx, "agents")
	if err != nil {
		return out, err
	}
	hooks, err := p.hooks(ctx)
	if err != nil {
		return out, err
	}
	servers, err := p.servers(ctx, "mcpServers", ".mcp.json")
	if err != nil {
		return out, err
	}
	lsp, err := p.servers(ctx, "lspServers", ".lsp.json")
	if err != nil {
		return out, err
	}
	for k := range p.manifest {
		if !slices.Contains(metadataKeys, k) && !slices.Contains(handledKeys, k) {
			p.other = append(p.other, k)
		}
	}
	out.Skills = list(skills, func(a, b protocol.Skill) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Description, b.Description),
			slices.Compare(derefTools(a.Tools), derefTools(b.Tools)))
	})
	out.Commands = list(commands, cmp.Compare)
	out.Agents = list(agents, cmp.Compare)
	out.Hooks = list(hooks, func(a, b protocol.Hook) int {
		return cmp.Or(cmp.Compare(a.Event, b.Event), cmp.Compare(a.Type, b.Type), cmp.Compare(a.Run, b.Run))
	})
	out.Servers = list(servers, compareServers)
	out.Lsp = list(lsp, compareServers)
	out.Other = list(p.other, cmp.Compare)
	return out, nil
}

func derefTools(t *[]string) []string {
	if t == nil {
		return nil
	}
	return *t
}

func compareServers(a, b protocol.Server) int {
	return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Run, b.Run))
}

// str is a string value of the manifest, or "" when it has another form.
func (p *plugin) str(key string) string {
	var s string
	_ = json.Unmarshal(p.manifest[key], &s) // another form or no key: no value
	return s
}

// paths returns the paths of key, with def added, and the value of key when
// it is an object. The key goes into Other when its value is neither, nor a
// list of paths.
func (p *plugin) paths(key, def string) ([]string, jsontext.Value, error) {
	var out []string
	var inline jsontext.Value
	raw, has := p.manifest[key]
	if has {
		var one string
		switch {
		case json.Unmarshal(raw, &one) == nil:
			out = []string{one}
		case json.Unmarshal(raw, &out) == nil:
		case bytes.HasPrefix(bytes.TrimSpace(raw), []byte("{")) && slices.Contains([]string{"hooks", "mcpServers", "lspServers"}, key):
			inline = raw
		default:
			// A list that failed can hold the paths before its error.
			out = nil
			p.other = append(p.other, key)
		}
	}
	if def != "" {
		out = append(out, def)
	}
	for i, v := range out {
		c, err := cleanPath(v)
		if err != nil {
			return nil, nil, err
		}
		out[i] = c
	}
	slices.Sort(out)
	return slices.Compact(out), inline, nil
}

// cleanPath makes a manifest path local to the tree, or refuses it.
func cleanPath(v string) (string, error) {
	c := cmp.Or(strings.TrimPrefix(v, "./"), ".") // "./" names the root
	if !filepath.IsLocal(c) {
		return "", fmt.Errorf("the manifest path %q leaves the tree", shortName(v))
	}
	return path.Clean(filepath.ToSlash(c)), nil
}

// skills reads the skill folders, or the folders of skill folders. Each
// path and each name of a folder counts against the budget of the tree.
func (p *plugin) skills(ctx context.Context) ([]protocol.Skill, error) {
	dirs, _, err := p.paths("skills", "skills")
	if err != nil {
		return nil, err
	}
	var out []protocol.Skill
	for _, d := range dirs {
		// Two operations: the Stat of its SKILL.md and the list of the
		// folder.
		err = p.take(ctx, int64(len(d))+opCost)
		if err != nil {
			return nil, err
		}
		if sk, ok, err := p.skillAt(ctx, d); err != nil {
			return nil, err
		} else if ok {
			out = append(out, sk)
			continue
		}
		entries, err := fs.ReadDir(p.fsys, d)
		if errors.Is(err, fs.ErrNotExist) {
			continue // a missing path lists nothing
		}
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", shortName(d), err)
		}
		for _, e := range entries {
			dir := path.Join(d, e.Name())
			err = p.take(ctx, int64(len(dir)))
			if err != nil {
				return nil, err
			}
			if sk, ok, err := p.skillAt(ctx, dir); err != nil {
				return nil, err
			} else if ok {
				out = append(out, sk)
			}
		}
	}
	return out, nil
}

func (p *plugin) skillAt(ctx context.Context, dir string) (protocol.Skill, bool, error) {
	file := path.Join(dir, skillFile)
	if _, err := fs.Stat(p.fsys, file); errors.Is(err, fs.ErrNotExist) {
		return protocol.Skill{}, false, nil // no skill here
	} else if err != nil {
		return protocol.Skill{}, false, fmt.Errorf("stat %s: %w", shortName(file), err)
	}
	sk, err := p.readSkill(ctx, file, path.Base(dir))
	return sk, err == nil, err
}

// markdown reads the .md files of key, as names under their folder. Each
// path and each name of a folder counts against the budget of the tree.
func (p *plugin) markdown(ctx context.Context, key string) ([]string, error) {
	paths, _, err := p.paths(key, key)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, v := range paths {
		err = p.take(ctx, int64(len(v)))
		if err != nil {
			return nil, err
		}
		info, err := fs.Stat(p.fsys, v)
		if errors.Is(err, fs.ErrNotExist) {
			continue // a missing path lists nothing
		}
		if err != nil {
			return nil, fmt.Errorf("stat %s: %w", shortName(v), err)
		}
		if !info.IsDir() {
			if strings.HasSuffix(v, ".md") {
				out = append(out, strings.TrimSuffix(path.Base(v), ".md"))
			}
			continue
		}
		err = fs.WalkDir(p.fsys, v, func(f string, d fs.DirEntry, err error) error {
			if err == nil {
				err = p.take(ctx, int64(len(f)))
			}
			if err == nil && !d.IsDir() && strings.HasSuffix(f, ".md") {
				rel, _ := filepath.Rel(v, f) // f is under v
				out = append(out, strings.TrimSuffix(filepath.ToSlash(rel), ".md"))
			}
			return err
		})
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", shortName(v), err)
		}
	}
	return out, nil
}

// source is a JSON object of the tree, with the path of its file, or the
// manifest for an inline one, for the errors.
type source struct {
	label string
	obj   map[string]jsontext.Value
}

// objects reads each JSON file of paths as an object. A missing file is
// skipped.
func (p *plugin) objects(ctx context.Context, paths []string, inline jsontext.Value) ([]source, error) {
	var out []source
	if inline != nil {
		var m map[string]jsontext.Value
		if err := json.Unmarshal(inline, &m); err != nil {
			return nil, fmt.Errorf("parse %s: %w", manifestFile, err)
		}
		out = append(out, source{manifestFile, m})
	}
	for _, v := range paths {
		data, err := p.readJSON(ctx, v)
		if errors.Is(err, fs.ErrNotExist) {
			continue // a missing path lists nothing
		}
		if err != nil {
			return nil, err
		}
		var m map[string]jsontext.Value
		if err := json.Unmarshal(data, &m); err != nil {
			return nil, fmt.Errorf("parse %s: %w", shortName(v), err)
		}
		out = append(out, source{v, m})
	}
	return out, nil
}

// unwrap returns the object under key when there is one, else the object
// itself.
func (s source) unwrap(key string) (map[string]jsontext.Value, error) {
	raw, ok := s.obj[key]
	if !ok {
		return s.obj, nil
	}
	var inner map[string]jsontext.Value
	if err := json.Unmarshal(raw, &inner); err != nil {
		return nil, fmt.Errorf("parse %s of %s: %w", key, shortName(s.label), err)
	}
	return inner, nil
}

type hookGroup struct {
	Hooks []struct {
		Type    string `json:"type"`
		Command string `json:"command"`
		URL     string `json:"url"`
		Prompt  string `json:"prompt"`
	} `json:"hooks"`
}

func (p *plugin) hooks(ctx context.Context) ([]protocol.Hook, error) {
	paths, inline, err := p.paths("hooks", "hooks/hooks.json")
	if err != nil {
		return nil, err
	}
	objs, err := p.objects(ctx, paths, inline)
	if err != nil {
		return nil, err
	}
	var out []protocol.Hook
	for _, o := range objs {
		events, err := o.unwrap("hooks")
		if err != nil {
			return nil, err
		}
		for event, raw := range events {
			var groups []hookGroup
			if err := json.Unmarshal(raw, &groups); err != nil {
				return nil, fmt.Errorf("parse hooks of %s in %s: %w", shortName(event), shortName(o.label), err)
			}
			for _, g := range groups {
				for _, h := range g.Hooks {
					out = append(out, protocol.Hook{Event: event, Type: h.Type, Run: cmp.Or(h.Command, h.URL, h.Prompt)})
				}
			}
		}
	}
	return out, nil
}

func (p *plugin) servers(ctx context.Context, key, def string) ([]protocol.Server, error) {
	paths, inline, err := p.paths(key, def)
	if err != nil {
		return nil, err
	}
	var out []protocol.Server
	var files []string
	for _, v := range paths {
		if path.Ext(v) == ".json" {
			files = append(files, v)
		} else {
			out = append(out, protocol.Server{Name: v, Run: v}) // a bare path names a server
		}
	}
	objs, err := p.objects(ctx, files, inline)
	if err != nil {
		return nil, err
	}
	for _, o := range objs {
		servers, err := o.unwrap(key)
		if err != nil {
			return nil, err
		}
		for name, raw := range servers {
			var s struct {
				Command string   `json:"command"`
				Args    []string `json:"args"`
				URL     string   `json:"url"`
			}
			if err := json.Unmarshal(raw, &s); err != nil {
				return nil, fmt.Errorf("parse server %s in %s: %w", shortName(name), shortName(o.label), err)
			}
			run := s.URL
			if s.Command != "" {
				run = strings.Join(append([]string{s.Command}, s.Args...), " ")
			}
			out = append(out, protocol.Server{Name: name, Run: run})
		}
	}
	return out, nil
}

// readSkill reads the frontmatter of the SKILL.md at file, from its first
// maxFrontmatter bytes, which count against the budget of the tree. A skill
// with no name takes fallback.
func (t *treeFiles) readSkill(ctx context.Context, file, fallback string) (protocol.Skill, error) {
	f, err := t.fsys.Open(file)
	if err != nil {
		return protocol.Skill{}, fmt.Errorf("read %s: %w", shortName(file), err)
	}
	var data []byte
	info, err := f.Stat()
	if err == nil {
		err = t.take(ctx, min(info.Size(), maxFrontmatter+1))
	}
	if err == nil {
		data, err = io.ReadAll(io.LimitReader(f, maxFrontmatter+1))
	}
	err = errors.Join(err, f.Close())
	if err != nil {
		return protocol.Skill{}, fmt.Errorf("read %s: %w", shortName(file), err)
	}
	var sk protocol.Skill
	block, opened, closed := frontmatter(string(data[:min(len(data), maxFrontmatter)]))
	switch {
	case opened && !closed && len(data) > maxFrontmatter:
		return protocol.Skill{}, fmt.Errorf("%s has no frontmatter in its first 64 KiB", shortName(file))
	case closed:
		if sk, err = skillFields(block, file); err != nil {
			return protocol.Skill{}, err
		}
	}
	sk.Name = cmp.Or(sk.Name, fallback)
	return sk, nil
}

// skillFields reads the name, the description and the allowed-tools of the
// frontmatter block of the SKILL.md at file from its YAML nodes. The YAML
// library decodes no key: its error for a repeated key grows with the square
// of their count, and its decode expands each alias. An alias at a field
// gives the value that it names, one level only. A repeated key is an
// error, as it was in the library.
func skillFields(block, file string) (protocol.Skill, error) {
	// A Node takes the document as it is: no check of keys, no alias
	// expanded.
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(block), &doc); err != nil {
		return protocol.Skill{}, fmt.Errorf("parse %s: %w", shortName(file), err)
	}
	var sk protocol.Skill
	if len(doc.Content) == 0 {
		return sk, nil // an empty frontmatter
	}
	fields := doc.Content[0]
	if fields.Kind != yaml.MappingNode {
		return sk, fmt.Errorf("parse %s: the frontmatter is not a map", shortName(file))
	}
	seen := map[string]bool{}
	for i := 0; i+1 < len(fields.Content); i += 2 {
		key, value := fields.Content[i], unalias(fields.Content[i+1])
		if key.Kind != yaml.ScalarNode {
			continue // a key of another kind names no field
		}
		if seen[key.Value] {
			return sk, fmt.Errorf("%s repeats the key %s", shortName(file), shortName(key.Value))
		}
		seen[key.Value] = true
		switch key.Value {
		case "name":
			sk.Name = scalarText(value)
		case "description":
			sk.Description = strings.TrimSpace(scalarText(value))
		case "allowed-tools":
			sk.Tools = toolsOf(value)
		}
	}
	return sk, nil
}

// unalias gives the node that the alias n names, or n. The node of an
// anchor is never an alias, so one level ends it.
func unalias(n *yaml.Node) *yaml.Node {
	if n.Kind == yaml.AliasNode && n.Alias != nil {
		return n.Alias
	}
	return n
}

// scalarText gives the text of the scalar n, and "" for a null or a node of
// another kind.
func scalarText(n *yaml.Node) string {
	if n.Kind != yaml.ScalarNode || n.ShortTag() == "!!null" {
		return ""
	}
	return n.Value
}

// toolsOf gives the allowed-tools of n, nil for none: a string split at its
// commas, or the strings of a list, each an alias of one level at most.
func toolsOf(n *yaml.Node) *[]string {
	var tools []string
	switch n.Kind {
	case yaml.ScalarNode:
		if n.ShortTag() != "!!str" {
			break
		}
		for t := range strings.SplitSeq(n.Value, ",") {
			if t = strings.TrimSpace(t); t != "" {
				tools = append(tools, t)
			}
		}
	case yaml.SequenceNode:
		for _, item := range n.Content {
			if item = unalias(item); item.Kind == yaml.ScalarNode && item.ShortTag() == "!!str" {
				tools = append(tools, strings.TrimSpace(item.Value))
			}
		}
	default:
		// a map or another kind names no tool
	}
	if len(tools) == 0 {
		return nil
	}
	return &tools
}

// frontmatter returns the text between a first line "---" and the next one,
// and reports whether text opens a frontmatter and whether it closes it.
func frontmatter(text string) (string, bool, bool) {
	rest, opened := strings.CutPrefix(strings.ReplaceAll(text, "\r\n", "\n"), "---\n")
	if !opened {
		return "", false, false
	}
	block, _, closed := strings.Cut(rest, "\n---")
	return block, true, closed
}

// readJSON reads the JSON file name of the tree, which is at most
// maxManifest bytes: its size comes before the read. Its path and its bytes
// count against the budget of the tree. An error names the file, and a
// missing file gives fs.ErrNotExist.
func (t *treeFiles) readJSON(ctx context.Context, name string) ([]byte, error) {
	err := t.take(ctx, int64(len(name)))
	if err != nil {
		return nil, err
	}
	info, err := fs.Stat(t.fsys, name)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", shortName(name), err)
	}
	if info.Size() > maxManifest {
		return nil, fmt.Errorf("%s is larger than 1 MiB", shortName(name))
	}
	err = t.take(ctx, info.Size())
	if err != nil {
		return nil, err
	}
	data, err := fs.ReadFile(t.fsys, name)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", shortName(name), err)
	}
	return data, nil
}

// listFiles lists the files of the tree at root in path order, up to limit,
// and reports whether there are more. It does not follow links.
func listFiles(root string, limit int) ([]protocol.ExtensionFile, bool, error) {
	var files []protocol.ExtensionFile
	cut := false
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if len(files) == limit {
			cut = true
			return fs.SkipAll
		}
		info, err := d.Info()
		if err != nil {
			return fmt.Errorf("stat %s: %w", p, err)
		}
		rel, _ := filepath.Rel(root, p) // p is under root
		f := protocol.ExtensionFile{Path: filepath.ToSlash(rel), Size: info.Size(), Executable: info.Mode().IsRegular() && info.Mode()&0o111 != 0}
		if d.Type()&fs.ModeSymlink != 0 {
			target, err := os.Readlink(p)
			if err != nil {
				return fmt.Errorf("read link %s: %w", p, err)
			}
			f.Link = &target
		}
		files = append(files, f)
		return nil
	})
	if err != nil {
		return nil, false, fmt.Errorf("list files of %s: %w", root, err)
	}
	return files, cut, nil
}
