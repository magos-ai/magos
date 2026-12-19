package core

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// withConnectors makes the connectors of the JSON list the core's for the
// test. No test of the package runs in parallel.
func withConnectors(t *testing.T, list string) {
	t.Helper()
	cs, err := loadConnectors([]byte(list))
	require.NoError(t, err)
	old := builtIn
	builtIn = cs
	t.Cleanup(func() { builtIn = old })
}

func TestConnectorsFile(t *testing.T) {
	require.NoError(t, builtInErr)
	cs, err := loadConnectors(connectorsFile)
	require.NoError(t, err)
	require.Len(t, cs.list, 1)
	c := cs.list[0]
	assert.Equal(t, "github", c.ID)
	assert.Equal(t, "GitHub", c.Title)
	require.NotNil(t, c.List)
	assert.True(t, *c.List)
	require.NotNil(t, c.Web)
	assert.Equal(t, "https://github.com/{path}", *c.Web)
	require.NotNil(t, c.WebCommit)
	assert.Equal(t, "https://github.com/{path}/commit/{commit}", *c.WebCommit)
	require.NotNil(t, c.WebTag)
	assert.Equal(t, "https://github.com/{path}/releases/tag/{tag}", *c.WebTag)
	e, ok := cs.byID["github"]
	require.True(t, ok)
	assert.Equal(t, "https://github.com/{path}.git", e.Clone)
	assert.Equal(t, []string{"gh", "api", "--paginate", "user/repos?per_page=100", "--jq", ".[].full_name"}, e.List)

	address, ok := cs.cloneAddress("github", "acme/shop")
	require.True(t, ok)
	assert.Equal(t, "https://github.com/acme/shop.git", address)
	address, ok = cs.cloneAddress("github", "a b/c#d")
	require.True(t, ok)
	assert.Equal(t, "https://github.com/a%20b/c%23d.git", address)
	_, ok = cs.cloneAddress("no-such", "acme/shop")
	assert.False(t, ok, "an unknown connector")
}

func TestLoadConnectorsRefuses(t *testing.T) {
	cases := []struct{ name, list string }{
		{"not a list", `{}`},
		{"an unknown field", `[{"id":"a","title":"A","color":"red"}]`},
		{"an id with a capital", `[{"id":"Git","title":"A"}]`},
		{"an id with a dot", `[{"id":"a.b","title":"A"}]`},
		{"an empty id", `[{"id":"","title":"A"}]`},
		{"an id of 41 characters", `[{"id":"` + strings.Repeat("a", 41) + `","title":"A"}]`},
		{"an empty title", `[{"id":"a","title":" "}]`},
		{"a repeated id", `[{"id":"a","title":"A"},{"id":"a","title":"B"}]`},
		{"a clone address that is not https", `[{"id":"a","title":"A","clone":"ssh://h/{path}.git"}]`},
		{"a clone address with no path", `[{"id":"a","title":"A","clone":"https://h/x.git"}]`},
		{"an empty list command", `[{"id":"a","title":"A","list":[]}]`},
		{"a web address that is not https", `[{"id":"a","title":"A","web":"http://h/{path}"}]`},
		{"a web address with no path", `[{"id":"a","title":"A","web":"https://h/"}]`},
		{"a commit address that is not https", `[{"id":"a","title":"A","webCommit":"http://h/{path}/c/{commit}"}]`},
		{"a commit address with no commit", `[{"id":"a","title":"A","webCommit":"https://h/{path}/c"}]`},
		{"a commit address with no path", `[{"id":"a","title":"A","webCommit":"https://h/c/{commit}"}]`},
		{"a tag address that is not https", `[{"id":"a","title":"A","webTag":"http://h/{path}/t/{tag}"}]`},
		{"a tag address with no tag", `[{"id":"a","title":"A","webTag":"https://h/{path}/t"}]`},
		{"a tag address with no path", `[{"id":"a","title":"A","webTag":"https://h/t/{tag}"}]`},
		{"a key in another case", `[{"id":"a","title":"A","Clone":"https://h/{path}.git"}]`},
		{"a key twice", `[{"id":"a","title":"A","title":"B"}]`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := loadConnectors([]byte(tc.list))
			require.Error(t, err)
		})
	}
	cs, err := loadConnectors([]byte(`[{"id":"plain","title":"Plain"}]`))
	require.NoError(t, err)
	assert.Nil(t, cs.list[0].List, "a connector with no list command")
	assert.Nil(t, cs.list[0].Web, "a connector with no web address")
	_, ok := cs.cloneAddress("plain", "a")
	assert.False(t, ok, "a connector with no clone address")
}

func TestCleanPath(t *testing.T) {
	const (
		empty = "it is empty"
		part  = "a part is empty"
		dots  = "a part is . or .."
		char  = "it holds a \\, a space or a character that does not print"
		long  = "it is longer than 400 characters"
	)
	cases := []struct{ name, in, want, why string }{
		{"trims and lowers", " Acme/Shop ", "acme/shop", ""},
		{"a path of three parts", "gitlab-group/sub/proj", "gitlab-group/sub/proj", ""},
		{"one part", "acme", "acme", ""},
		{"empty", "  ", "", empty},
		{"a double slash", "a//b", "", part},
		{"a slash first", "/a", "", part},
		{"a slash last", "a/", "", part},
		{"two dots", "a/..", "", dots},
		{"one dot", "./a", "", dots},
		{"a space", "a b", "", char},
		{"a backslash", `a\b`, "", char},
		{"a zero width space", "a\u200bb", "", char},
		{"a bidi override", "a\u202eb", "", char},
		{"a tab", "a\tb", "", char},
		{"401 characters", strings.Repeat("a", 401), "", long},
		{"400 characters", strings.Repeat("я", 400), strings.Repeat("я", 400), ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, why := cleanPath(tc.in)
			assert.Equal(t, tc.why, why)
			if tc.why == "" {
				assert.Equal(t, tc.want, got)
			}
		})
	}
}

func TestParents(t *testing.T) {
	assert.Equal(t, []string{"a"}, parents("a"))
	assert.Equal(t, []string{"a", "a/b", "a/b/c"}, parents("a/b/c"))
}
