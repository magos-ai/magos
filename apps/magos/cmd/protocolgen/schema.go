package main

import (
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"strings"
)

// primitives gives the Go type and the Swift type of each field type that
// is not a name of the schema.
var primitives = map[string]struct{ inGo, inSwift string }{
	"string": {"string", "String"},
	"bool":   {"bool", "Bool"},
	"int":    {"int64", "Int"},
	"uuid":   {"uuid.UUID", "UUID"},
	"bytes":  {"[]byte", "Data"},
}

// schema is the schema of the protocol, in the order of its file.
type schema struct {
	Version   int64                    `json:"version"`
	Constants ordered[int64]           `json:"constants"`
	Enums     ordered[[]string]        `json:"enums"`
	Types     ordered[ordered[string]] `json:"types"`
	Unions    ordered[union]           `json:"unions"`
}

// union is a union of the schema: the name of its tag field, and the type
// of each tag.
type union struct {
	Tag   string          `json:"tag"`
	Cases ordered[string] `json:"cases"`
}

// ordered is a JSON object whose members keep the order of the file.
type ordered[T any] []member[T]

type member[T any] struct {
	Name  string
	Value T
}

// UnmarshalJSONFrom reads the object token by token, so that its members
// keep their order.
func (o *ordered[T]) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	tok, err := dec.ReadToken()
	if err != nil {
		return fmt.Errorf("read an object: %w", err)
	}
	if tok.Kind() != '{' {
		return fmt.Errorf("%s is not an object", dec.StackPointer())
	}
	for dec.PeekKind() != '}' {
		var name jsontext.Token
		if name, err = dec.ReadToken(); err != nil {
			return fmt.Errorf("read a name of %s: %w", dec.StackPointer(), err)
		}
		m := member[T]{Name: name.String()}
		if err = json.UnmarshalDecode(dec, &m.Value); err != nil {
			return fmt.Errorf("read %s: %w", m.Name, err)
		}
		*o = append(*o, m)
	}
	if _, err = dec.ReadToken(); err != nil {
		return fmt.Errorf("read the end of %s: %w", dec.StackPointer(), err)
	}
	return nil
}

// caseOf is a union that has a type as a case, with the tag of that case.
type caseOf struct{ union, tagField, tag string }

// check fails on a name that two enums, unions, types or primitives share, on
// a union with no tag, on a field type that is not in the schema, on a case
// that is not in its types, and on a type with two tags. It gives the unions
// of each type that is a case of one.
func check(s schema) (map[string][]caseOf, error) {
	var names []string
	for _, e := range s.Enums {
		names = append(names, e.Name)
	}
	for _, u := range s.Unions {
		if u.Value.Tag == "" {
			return nil, fmt.Errorf("the union %s has no tag", u.Name)
		}
		names = append(names, u.Name)
	}
	types := map[string]bool{}
	for _, t := range s.Types {
		names, types[t.Name] = append(names, t.Name), true
	}
	known := map[string]bool{}
	for name := range primitives {
		known[name] = true
	}
	for _, name := range names {
		if known[name] {
			return nil, fmt.Errorf("the name %s is given twice: give each primitive, enum, union and type its own", name)
		}
		known[name] = true
	}
	for _, t := range s.Types {
		for _, f := range t.Value {
			if name := base(f.Value); !known[name] {
				return nil, fmt.Errorf("the field %s of %s: the type %s is not in the schema", f.Name, t.Name, name)
			}
		}
	}
	cases := map[string][]caseOf{}
	for _, u := range s.Unions {
		for _, c := range u.Value.Cases {
			if !types[c.Value] {
				return nil, fmt.Errorf("the case %s of %s: %s is not in types", c.Name, u.Name, c.Value)
			}
			this := caseOf{u.Name, u.Value.Tag, c.Name}
			if prev := cases[c.Value]; len(prev) > 0 && (prev[0].tagField != this.tagField || prev[0].tag != this.tag) {
				return nil, fmt.Errorf("the type %s has the tag %s %q in %s and %s %q in %s: a type has one tag in all its unions",
					c.Value, prev[0].tagField, prev[0].tag, prev[0].union, this.tagField, this.tag, this.union)
			}
			cases[c.Value] = append(cases[c.Value], this)
		}
	}
	return cases, nil
}

// base gives the name in the field type t, with no list brackets and no
// question mark: base("[Option]?") is "Option".
func base(t string) string {
	for {
		switch {
		case strings.HasSuffix(t, "?"):
			t = t[:len(t)-1]
		case strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]"):
			t = t[1 : len(t)-1]
		default:
			return t
		}
	}
}
