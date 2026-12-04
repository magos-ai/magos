package main

import (
	"bytes"
	json "encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// from is internal/protocol, where the paths of main go from, seen from
// cmd/protocolgen, where the tests run.
var from = filepath.Join("..", "..", "internal", "protocol")

// The committed protocol.go and Protocol.swift are the output of the
// generator on the committed schema.
func TestGeneratedFilesMatchSchema(t *testing.T) {
	schema, err := os.ReadFile(filepath.Join(from, schemaPath))
	if err != nil {
		t.Fatal(err)
	}
	goSrc, swiftSrc, err := generate(schema)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range []struct {
		path string
		want []byte
	}{
		{filepath.Join(from, goPath), goSrc},
		{filepath.Join(from, swiftPath), swiftSrc},
	} {
		got, err := os.ReadFile(file.path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, file.want) {
			t.Errorf("%s differs from the schema: run go -C apps/magos generate ./...", file.path)
		}
	}
}

// A schema that names a type that it does not have, or that gives one type
// two tags, fails with an error that names the type.
func TestSchemaErrors(t *testing.T) {
	for _, tc := range []struct{ schema, name string }{
		{`{"version": 1, "types": {"A": {"b": "Nope"}}}`, "Nope"},
		{`{"version": 1, "unions": {"U": {"tag": "kind", "cases": {"a": "Missing"}}}}`, "Missing"},
		{`{"version": 1, "types": {"Shared": {}}, "unions": {
			"U": {"tag": "kind", "cases": {"a": "Shared"}},
			"V": {"tag": "kind", "cases": {"b": "Shared"}}}}`, "Shared"},
	} {
		if _, _, err := generate([]byte(tc.schema)); err == nil || !strings.Contains(err.Error(), tc.name) {
			t.Errorf("generate(%s): error %v, want an error that names %s", tc.schema, err, tc.name)
		}
	}
}

// Each case of each union of the schema is in a line of samples.jsonl. The
// walk starts at the union Message, and goes into each field whose type is a
// union, a list of one, or an optional one. The pair of a union and a tag is
// the unit: the text of EventBody and the text of QuestionForm count apart.
func TestSamplesCoverEveryCase(t *testing.T) {
	schemaFile := filepath.Join(from, schemaPath)
	data, err := os.ReadFile(schemaFile)
	if err != nil {
		t.Fatal(err)
	}
	var s schema
	if err = json.Unmarshal(data, &s); err != nil {
		t.Fatal(err)
	}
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
	if err != nil {
		t.Fatal(err)
	}
	for line := range bytes.Lines(lines) {
		var v any
		if err := json.Unmarshal(line, &v); err != nil {
			t.Fatal(err)
		}
		walk("Message", v)
	}
	for _, u := range s.Unions {
		for _, c := range u.Value.Cases {
			if !seen[u.Name+" "+c.Name] {
				t.Errorf("no line of samples.jsonl has the tag %s of %s", c.Name, u.Name)
			}
		}
	}
}
