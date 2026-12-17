package main

import (
	"bytes"
	json "encoding/json/v2"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// from is internal/protocol, where the paths of main go from, seen from
// cmd/protocolgen, where the tests run.
var from = filepath.Join("..", "..", "internal", "protocol")

// The committed protocol.go and Protocol.swift are the output of the
// generator on the committed schema.
func TestGeneratedFilesMatchSchema(t *testing.T) {
	schema, err := os.ReadFile(filepath.Join(from, schemaPath))
	require.NoError(t, err)
	goSrc, swiftSrc, err := generate(schema)
	require.NoError(t, err)
	for _, file := range []struct {
		path string
		want []byte
	}{
		{filepath.Join(from, goPath), goSrc},
		{filepath.Join(from, swiftPath), swiftSrc},
	} {
		got, err := os.ReadFile(file.path)
		require.NoError(t, err)
		assert.True(t, bytes.Equal(got, file.want), "%s differs from the schema: run go -C apps/magos generate ./...", file.path)
	}
}

// A schema that names a type that it does not have, that gives one type two
// tags, that gives a union no tag, or that gives two things one name, fails
// with an error that names the type.
func TestSchemaErrors(t *testing.T) {
	for _, tc := range []struct{ name, schema, want string }{
		{"a field of a type that is not there", `{"version": 1, "types": {"A": {"b": "Nope"}}}`, "Nope"},
		{"a case of a type that is not there", `{"version": 1, "unions": {"U": {"tag": "kind", "cases": {"a": "Missing"}}}}`, "Missing"},
		{"a type with two tags", `{"version": 1, "types": {"Shared": {}}, "unions": {
			"U": {"tag": "kind", "cases": {"a": "Shared"}},
			"V": {"tag": "kind", "cases": {"b": "Shared"}}}}`, "Shared"},
		{"a union with no tag", `{"version": 1, "types": {"A": {}}, "unions": {"NoTag": {"tag": "", "cases": {"a": "A"}}}}`, "NoTag"},
		{"an enum and a type of one name", `{"version": 1, "enums": {"Twice": ["x"]}, "types": {"Twice": {}}}`, "Twice"},
		{"a type with the name of a primitive", `{"version": 1, "types": {"string": {}}}`, "string"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := generate([]byte(tc.schema))
			assert.ErrorContains(t, err, tc.want, "generate must name the type")
		})
	}
}

// Each case of each union of the schema is in a line of samples.jsonl. The
// walk starts at the union Message, and goes into each field whose type is a
// union, a list of one, or an optional one. The pair of a union and a tag is
// the unit: the text of EventBody and the text of QuestionForm count apart.
func TestSamplesCoverEveryCase(t *testing.T) {
	schemaFile := filepath.Join(from, schemaPath)
	data, err := os.ReadFile(schemaFile)
	require.NoError(t, err)
	var s schema
	require.NoError(t, json.Unmarshal(data, &s))
	unions := map[string]union{}
	for _, u := range s.Unions {
		unions[u.Name] = u.Value
	}
	types := map[string]ordered[string]{}
	for _, ty := range s.Types {
		types[ty.Name] = ty.Value
	}

	seen := map[string]bool{}
	var walk func(unionName string, v any)
	walk = func(unionName string, v any) {
		switch v := v.(type) {
		case []any:
			for _, item := range v {
				walk(unionName, item)
			}
		case map[string]any:
			u := unions[unionName]
			tag, _ := v[u.Tag].(string)
			seen[unionName+" "+tag] = true
			var typeName string
			for _, c := range u.Cases {
				if c.Name == tag {
					typeName = c.Value
				}
			}
			for _, f := range types[typeName] {
				if _, isUnion := unions[base(f.Value)]; isUnion {
					walk(base(f.Value), v[f.Name])
				}
			}
		}
	}

	lines, err := os.ReadFile(filepath.Join(filepath.Dir(schemaFile), "samples.jsonl"))
	require.NoError(t, err)
	for line := range bytes.Lines(lines) {
		var v any
		require.NoError(t, json.Unmarshal(line, &v))
		walk("Message", v)
	}
	for _, u := range s.Unions {
		for _, c := range u.Value.Cases {
			assert.True(t, seen[u.Name+" "+c.Name], "no line of samples.jsonl has the tag %s of %s", c.Name, u.Name)
		}
	}
}
