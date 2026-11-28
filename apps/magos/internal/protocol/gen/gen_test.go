package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The committed protocol.go and Protocol.swift are the output of the
// generator on the committed schema. The test runs in gen, one folder below
// internal/protocol, from where the paths of main go.
func TestGeneratedFilesMatchSchema(t *testing.T) {
	schema, err := os.ReadFile(filepath.Join("..", schemaPath))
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
		{filepath.Join("..", goPath), goSrc},
		{filepath.Join("..", swiftPath), swiftSrc},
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
