package servo

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// writeTree writes the files of a tree, each by its path under root.
func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		p := filepath.Join(root, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o700))
		require.NoError(t, os.WriteFile(p, []byte(body), 0o600))
	}
	return root
}

func TestReadPluginDefaults(t *testing.T) {
	root := writeTree(t, map[string]string{
		".claude-plugin/plugin.json": `{"name":"demo","version":"1.2.0","description":"d","author":{"name":"x"}}`,
		"skills/one/SKILL.md":        "---\nname: one\ndescription: first\nallowed-tools: Read, Bash(git add:*)\n---\nbody\n",
		"commands/go.md":             "go",
		"agents/helper.md":           "helper",
		"hooks/hooks.json":           `{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"echo hi"}]}]}}`,
		".mcp.json":                  `{"mcpServers":{"db":{"command":"node","args":["server.js"]}}}`,
		".lsp.json":                  `{"go":{"command":"gopls"}}`,
	})
	got, err := readTree(t.Context(), root)
	require.NoError(t, err)
	assert.Equal(t, "plugin", *got.Kind)
	assert.Equal(t, "demo", *got.Name)
	assert.Equal(t, "1.2.0", *got.Version)
	assert.Equal(t, "d", *got.Description)
	assert.Equal(t, []protocol.Skill{{Name: "one", Description: "first", Tools: &[]string{"Read", "Bash(git add:*)"}}}, *got.Skills)
	assert.Equal(t, []string{"go"}, derefTools(got.Commands))
	assert.Equal(t, []string{"helper"}, derefTools(got.Agents))
	assert.Equal(t, []protocol.Hook{{Event: "SessionStart", Type: "command", Run: "echo hi"}}, *got.Hooks)
	assert.Equal(t, []protocol.Server{{Name: "db", Run: "node server.js"}}, *got.Servers)
	assert.Equal(t, []protocol.Server{{Name: "go", Run: "gopls"}}, *got.Lsp)
	assert.Nil(t, got.Other)
}

func TestReadPluginManifestPaths(t *testing.T) {
	root := writeTree(t, map[string]string{
		".claude-plugin/plugin.json": `{"name":"demo","commands":"./cmds","skills":["./more"],
			"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"http","url":"https://h"}]}]},
			"mcpServers":"./servers.json","outputStyles":"./styles","userConfig":{},"agents":{"x":1}}`,
		"cmds/run.md":             "run",
		"more/two/SKILL.md":       "---\nname: two\ndescription: second\n---\n",
		"servers.json":            `{"api":{"url":"https://m"}}`,
		"commands/ignored-ok.txt": "x",
	})
	got, err := readTree(t.Context(), root)
	require.NoError(t, err)
	assert.Equal(t, []string{"run"}, derefTools(got.Commands))
	require.NotNil(t, got.Skills)
	assert.Equal(t, "two", (*got.Skills)[0].Name)
	assert.Equal(t, []protocol.Hook{{Event: "PreToolUse", Type: "http", Run: "https://h"}}, *got.Hooks)
	assert.Equal(t, []protocol.Server{{Name: "api", Run: "https://m"}}, *got.Servers)
	assert.Equal(t, []string{"agents", "outputStyles", "userConfig"}, derefTools(got.Other))
}

func TestReadSkill(t *testing.T) {
	root := writeTree(t, map[string]string{
		"SKILL.md": "---\nname: sketch\ndescription: >\n  draws a\n  thing\nallowed-tools:\n  - Read\n  - Write\n---\nbody\n",
	})
	got, err := readTree(t.Context(), root)
	require.NoError(t, err)
	assert.Equal(t, "skill", *got.Kind)
	assert.Equal(t, "sketch", *got.Name)
	assert.Equal(t, []protocol.Skill{{Name: "sketch", Description: "draws a thing", Tools: &[]string{"Read", "Write"}}}, *got.Skills)
}

func TestReadTreeRefuses(t *testing.T) {
	// big is the white space that takes a JSON file past 1 MiB, after the
	// manifest named.
	big, named := strings.Repeat(" ", 1<<20), `{"name":"a"}`
	for name, tc := range map[string]struct {
		files map[string]string
		want  string
	}{
		"empty": {map[string]string{"x": "y"}, "the tree has neither .claude-plugin/plugin.json nor SKILL.md"},
		"badname": {
			map[string]string{".claude-plugin/plugin.json": `{"name":"Bad Name"}`},
			`the name "Bad Name" is not lower-case letters, digits and hyphens, at most 64`,
		},
		"noname": {map[string]string{"SKILL.md": "---\ndescription: d\n---\n"}, "SKILL.md has no name in its frontmatter"},
		"escape": {
			map[string]string{".claude-plugin/plugin.json": `{"name":"a","commands":"../x"}`},
			`the manifest path "../x" leaves the tree`,
		},
		"badjson":  {map[string]string{".claude-plugin/plugin.json": `{`}, ".claude-plugin/plugin.json"},
		"badyaml":  {map[string]string{"SKILL.md": "---\nname: [\n---\n"}, "SKILL.md"},
		"badmcp":   {map[string]string{".claude-plugin/plugin.json": `{"name":"a"}`, ".mcp.json": `{`}, ".mcp.json"},
		"abs path": {map[string]string{".claude-plugin/plugin.json": `{"name":"a","skills":"/etc"}`}, `the manifest path "/etc" leaves the tree`},
		"long frontmatter": {
			map[string]string{"SKILL.md": "---\nname: long\n" + strings.Repeat("#\n", 40000) + "---\n"},
			"SKILL.md has no frontmatter in its first 64 KiB",
		},
		"big manifest": {map[string]string{manifestFile: named + big}, manifestFile + " is larger than 1 MiB"},
		"big hooks":    {map[string]string{manifestFile: named, "hooks/hooks.json": "{}" + big}, "hooks/hooks.json is larger than 1 MiB"},
		"big mcp":      {map[string]string{manifestFile: named, ".mcp.json": "{}" + big}, ".mcp.json is larger than 1 MiB"},
		"big lsp":      {map[string]string{manifestFile: named, ".lsp.json": "{}" + big}, ".lsp.json is larger than 1 MiB"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := readTree(t.Context(), writeTree(t, tc.files))
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.want)
		})
	}
}

// A SKILL.md gives its frontmatter from its first 64 KiB: a longer body
// stops nothing.
func TestReadSkillWithALongBody(t *testing.T) {
	got, err := readTree(t.Context(), writeTree(t, map[string]string{"SKILL.md": "---\nname: long\n---\n" + strings.Repeat("body\n", 1<<18)}))
	require.NoError(t, err)
	assert.Equal(t, "long", *got.Name)
}

// A frontmatter that would make the YAML library build an error or a value
// past its size ends at once: a repeated key is refused in a short error, and
// an alias gives the value that it names, one level only.
func TestReadSkillYAMLBombs(t *testing.T) {
	_, err := readTree(t.Context(), writeTree(t, map[string]string{"SKILL.md": "---\nname: a\n" + strings.Repeat("x: 1\n", 2000) + "---\n"}))
	require.EqualError(t, err, "SKILL.md repeats the key x")

	var bomb strings.Builder
	bomb.WriteString("---\nname: bomb\na0: &a0 [" + strings.Repeat("lol, ", 9) + "lol]\n")
	for i := 1; i < 10; i++ {
		fmt.Fprintf(&bomb, "a%d: &a%d [%s*a%d]\n", i, i, strings.Repeat(fmt.Sprintf("*a%d, ", i-1), 9), i-1)
	}
	bomb.WriteString("allowed-tools: *a9\n---\n")
	got, err := readTree(t.Context(), writeTree(t, map[string]string{"SKILL.md": bomb.String()}))
	require.NoError(t, err)
	assert.Equal(t, []protocol.Skill{{Name: "bomb"}}, *got.Skills)

	aliased := "---\nname: &n sketch\ntools: &t [Read, Write]\nallowed-tools: *t\n---\n"
	got, err = readTree(t.Context(), writeTree(t, map[string]string{"SKILL.md": aliased}))
	require.NoError(t, err)
	assert.Equal(t, []protocol.Skill{{Name: "sketch", Tools: &[]string{"Read", "Write"}}}, *got.Skills)
}

// lowBudget sets treeReadBudget to n for the test.
func lowBudget(t *testing.T, n int64) {
	t.Helper()
	old := treeReadBudget
	treeReadBudget = n
	t.Cleanup(func() { treeReadBudget = old })
}

// numbered gives n names, each with its number in format.
func numbered(n int, format string) []string {
	names := make([]string, n)
	for i := range names {
		names[i] = fmt.Sprintf(format, i)
	}
	return names
}

// linkTree writes files, and a link to target at each path of links.
func linkTree(t *testing.T, files map[string]string, target string, links []string) string {
	t.Helper()
	root := writeTree(t, files)
	for _, l := range links {
		link := filepath.Join(root, l)
		require.NoError(t, os.MkdirAll(filepath.Dir(link), 0o700))
		require.NoError(t, os.Symlink(target, link))
	}
	return root
}

// The read of a tree takes at most treeReadBudget bytes in all, across its
// files and the names of its folders: links make it read one file many
// times, each within its own cap.
func TestReadTreeBudget(t *testing.T) {
	lowBudget(t, 100<<10)
	// listed gives the JSON list of the paths of names.
	listed := func(names []string) string {
		return `["./` + strings.Join(names, `","./`) + `"]`
	}
	pad := strings.Repeat(" ", 10<<10)
	// folders lists 50 links to the folder f of 50 folders with no SKILL.md
	// as skills: few bytes, and a Stat for each folder of each link.
	folders := map[string]string{manifestFile: `{"name":"a","skills":` + listed(numbered(50, "a%d")) + `}`}
	for _, name := range numbered(50, "f/e%d/x") {
		folders[name] = ""
	}
	for _, tc := range []struct {
		name string
		root string
	}{
		{"a hooks file by many links", linkTree(t, map[string]string{
			manifestFile: `{"name":"a","hooks":` + listed(numbered(20, "h%d.json")) + `}`,
			"one.json":   `{"hooks":{}}` + pad,
		}, "one.json", numbered(20, "h%d.json"))},
		{"a SKILL.md by many links", linkTree(t, map[string]string{
			manifestFile:   `{"name":"a"}`,
			"one/SKILL.md": "---\nname: one\ndescription: d" + pad + "\n---\n",
		}, "../one", numbered(20, "skills/s%d"))},
		{"a folder of folders with no skill by many links", linkTree(t, folders, "f", numbered(50, "a%d"))},
		{"a folder of commands by many links", linkTree(t, map[string]string{
			manifestFile: `{"name":"a","commands":` + listed(numbered(600, "c%d")) + `}`,
			"one/" + strings.Repeat("c", 200) + ".md": "x",
			"one/" + strings.Repeat("d", 200) + ".md": "x",
		}, "one", numbered(600, "c%d"))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := readTree(t.Context(), tc.root)
			require.ErrorContains(t, err, "the tree has more than 32 MiB to read")
		})
	}
}

// A stop ends the read of a tree.
func TestReadTreeEndsWithItsContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := readTree(ctx, writeTree(t, map[string]string{"SKILL.md": demoSkill}))
	require.ErrorIs(t, err, context.Canceled)
}

// The read of a tree and the check of its links end at treeTimeLimit, and the
// error names the limit: each step through a chain of 8 links, each of which
// climbs to the root and comes down 62 folders, takes some ms.
func TestTreeTimeLimit(t *testing.T) {
	old := treeTimeLimit
	treeTimeLimit = 10 * time.Millisecond
	t.Cleanup(func() { treeTimeLimit = old })
	deep := strings.Repeat("d/", 62)
	paths := numbered(500, "./"+deep+"l8/x%d")
	dir := writeTree(t, map[string]string{
		manifestFile:      `{"name":"a","skills":["` + strings.Join(paths, `","`) + `"]}`,
		deep + "l0/a.txt": "",
	})
	for i := range 8 {
		target := strings.Repeat("../", 62) + deep + fmt.Sprintf("l%d", i)
		require.NoError(t, os.Symlink(target, filepath.Join(dir, deep, fmt.Sprintf("l%d", i+1))))
	}
	t.Run("the read", func(t *testing.T) {
		_, err := readTree(t.Context(), dir)
		require.ErrorContains(t, err, "ran longer than 10ms")
	})
	t.Run("the check of the links", func(t *testing.T) {
		root, err := os.OpenRoot(dir)
		require.NoError(t, err)
		defer root.Close()
		err = checkLinks(t.Context(), root, slices.Repeat([]string{deep + "l8"}, 500))
		require.ErrorContains(t, err, "ran longer than 10ms")
	})
}

func TestReadTreeLinkOutside(t *testing.T) {
	outside := writeTree(t, map[string]string{"x.md": "x", "one/SKILL.md": "---\nname: one\n---\n"})
	for _, key := range []string{"commands", "skills", "agents"} {
		root := writeTree(t, map[string]string{".claude-plugin/plugin.json": `{"name":"a","` + key + `":"./out"}`})
		require.NoError(t, os.Symlink(outside, filepath.Join(root, "out")))
		_, err := readTree(t.Context(), root)
		require.Error(t, err, key)
		assert.Contains(t, err.Error(), "out", key)
	}
	root := writeTree(t, map[string]string{".claude-plugin/plugin.json": `{"name":"a"}`})
	require.NoError(t, os.Symlink(outside, filepath.Join(root, "skills")))
	_, err := readTree(t.Context(), root)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "skills")
}

func TestReadTreeWrongShapes(t *testing.T) {
	for name, tc := range map[string]struct {
		files map[string]string
		want  string
	}{
		"hooks file": {map[string]string{"hooks/hooks.json": `{"hooks":{"Start":"x"}}`}, "hooks/hooks.json"},
		"mcp file":   {map[string]string{".mcp.json": `{"mcpServers":{"db":"x"}}`}, ".mcp.json"},
	} {
		t.Run(name, func(t *testing.T) {
			tc.files[".claude-plugin/plugin.json"] = `{"name":"a"}`
			_, err := readTree(t.Context(), writeTree(t, tc.files))
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.want)
		})
	}
}

func TestReadTreeRootPathAndNull(t *testing.T) {
	root := writeTree(t, map[string]string{
		".claude-plugin/plugin.json": `{"name":"a","skills":"./","commands":null}`,
		"one/SKILL.md":               "---\nname: one\n---\n",
	})
	got, err := readTree(t.Context(), root)
	require.NoError(t, err)
	require.NotNil(t, got.Skills)
	assert.Equal(t, "one", (*got.Skills)[0].Name)
	assert.Nil(t, got.Commands)
	assert.Nil(t, got.Other)
}

func TestReadSkillsSameName(t *testing.T) {
	root := writeTree(t, map[string]string{
		".claude-plugin/plugin.json": `{"name":"a"}`,
		"skills/a/SKILL.md":          "---\nname: same\ndescription: one\n---\n",
		"skills/b/SKILL.md":          "---\nname: same\ndescription: two\n---\n",
	})
	got, err := readTree(t.Context(), root)
	require.NoError(t, err)
	assert.Len(t, *got.Skills, 2)
}

func TestListFiles(t *testing.T) {
	root := writeTree(t, map[string]string{"a": "abc"})
	require.NoError(t, os.WriteFile(filepath.Join(root, "x"), []byte("#!"), 0o700))
	require.NoError(t, os.Symlink("a", filepath.Join(root, "l")))

	files, cut, err := listFiles(root, 10)
	require.NoError(t, err)
	assert.False(t, cut)
	link := "a"
	assert.Equal(t, protocol.ExtensionFile{Path: "a", Size: 3}, files[0])
	assert.Equal(t, link, *files[1].Link)
	assert.False(t, files[1].Executable)
	assert.Equal(t, "l", files[1].Path)
	assert.Equal(t, protocol.ExtensionFile{Path: "x", Size: 2, Executable: true}, files[2])

	files, cut, err = listFiles(root, 2)
	require.NoError(t, err)
	assert.Len(t, files, 2)
	assert.True(t, cut)
}
