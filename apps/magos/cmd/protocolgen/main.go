// Command protocolgen writes the types of the control protocol, in Go and in
// Swift, from one schema: packages/protocol/schema.json (docs/adr/0004). go
// generate runs it in internal/protocol. It uses the standard library only.
package main

import (
	"bytes"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"go/format"
	"os"
	"strconv"
	"strings"
	"unicode"
)

// The paths from internal/protocol, the working folder of go generate.
const (
	schemaPath = "../../../../packages/protocol/schema.json"
	goPath     = "protocol.go"
	swiftPath  = "../../../../packages/protocol/Sources/MagosProtocol/Protocol.swift"
)

func main() {
	if err := write(); err != nil {
		fmt.Fprintf(os.Stderr, "protocolgen: %v\n", err)
		os.Exit(1)
	}
}

// write writes protocol.go and Protocol.swift from the schema.
func write() error {
	schema, err := os.ReadFile(schemaPath)
	if err != nil {
		return fmt.Errorf("read the schema: %w", err)
	}
	goSrc, swiftSrc, err := generate(schema)
	if err != nil {
		return err
	}
	if err := os.WriteFile(goPath, goSrc, 0o644); err != nil {
		return fmt.Errorf("write the Go types: %w", err)
	}
	if err := os.WriteFile(swiftPath, swiftSrc, 0o644); err != nil {
		return fmt.Errorf("write the Swift types: %w", err)
	}
	return nil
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

// primitives gives the Go type and the Swift type of each field type that
// is not a name of the schema.
var primitives = map[string]struct{ inGo, inSwift string }{
	"string": {"string", "String"},
	"bool":   {"bool", "Bool"},
	"int":    {"int64", "Int"},
	"uuid":   {"uuid.UUID", "UUID"},
	"bytes":  {"[]byte", "Data"},
}

// caseOf is a union that has a type as a case, with the tag of that case.
type caseOf struct{ union, tagField, tag string }

// generate gives the Go code and the Swift code of a schema.
func generate(data []byte) (goSrc, swiftSrc []byte, err error) {
	var s schema
	if err = json.Unmarshal(data, &s, json.RejectUnknownMembers(true)); err != nil {
		return nil, nil, fmt.Errorf("read the schema: %w", err)
	}
	cases, err := check(s)
	if err != nil {
		return nil, nil, err
	}
	goSrc, err = format.Source(writeGo(s, cases))
	if err != nil {
		return nil, nil, fmt.Errorf("format the Go code: %w", err)
	}
	return goSrc, writeSwift(s), nil
}

// check fails on a field type that is not in the schema, on a case that is
// not in its types, and on a type with two tags. It gives the unions of
// each type that is a case of one.
func check(s schema) (map[string][]caseOf, error) {
	known := map[string]bool{}
	for name := range primitives {
		known[name] = true
	}
	for _, e := range s.Enums {
		known[e.Name] = true
	}
	for _, u := range s.Unions {
		known[u.Name] = true
	}
	types := map[string]bool{}
	for _, t := range s.Types {
		known[t.Name], types[t.Name] = true, true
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

// goType gives the Go type of the field type t: *T for T?, and []T for [T].
func goType(t string) string {
	switch {
	case strings.HasSuffix(t, "?"):
		return "*" + goType(t[:len(t)-1])
	case strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]"):
		return "[]" + goType(t[1:len(t)-1])
	}
	if p, ok := primitives[t]; ok {
		return p.inGo
	}
	return t
}

// swiftType gives the Swift type of the field type t. Swift writes T? and
// [T] as the schema does, so only the name in it changes.
func swiftType(t string) string {
	name := base(t)
	if p, ok := primitives[name]; ok {
		return strings.Replace(t, name, p.inSwift, 1)
	}
	return t
}

// goName gives the Go name of a name of the schema: its first letter in
// upper case, and id, url and sha256 as a word in upper case. So callId
// gives CallID.
func goName(name string) string {
	var b strings.Builder
	for name != "" {
		end := len(name)
		if i := strings.IndexFunc(name[1:], unicode.IsUpper); i >= 0 {
			end = 1 + i
		}
		switch word := name[:end]; strings.ToLower(word) {
		case "id", "url", "sha256":
			b.WriteString(strings.ToUpper(word))
		default:
			b.WriteString(strings.ToUpper(word[:1]) + word[1:])
		}
		name = name[end:]
	}
	return b.String()
}

// swiftInt writes n as Swift writes a long number, with an underscore
// between groups of three digits: 16_777_216.
func swiftInt(n int64) string {
	s := strconv.FormatInt(n, 10)
	for i := len(s) - 3; i > 0 && s[i-1] != '-'; i -= 3 {
		s = s[:i] + "_" + s[i:]
	}
	return s
}

// writeGo gives the Go code of the schema, before go/format.
func writeGo(s schema, cases map[string][]caseOf) []byte {
	var b bytes.Buffer
	p := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }
	tag := func(name string) string { return "`json:\"" + name + "\"`" }

	usesUUID := false
	for _, t := range s.Types {
		for _, f := range t.Value {
			usesUUID = usesUUID || base(f.Value) == "uuid"
		}
	}
	p("// Code generated by gen; DO NOT EDIT.\n\npackage protocol\n\nimport (\n\tjson \"encoding/json/v2\"\n")
	if len(s.Unions) > 0 {
		p("\t\"encoding/json/jsontext\"\n\t\"errors\"\n\t\"fmt\"\n")
	}
	if usesUUID {
		p("\t\"uuid\"\n")
	}
	p(")\n\n// Version is the version of the protocol. The two sides of a connection\n")
	p("// must have equal versions.\nconst Version = %d\n", s.Version)
	for _, c := range s.Constants {
		p("\nconst %s = %d\n", goName(c.Name), c.Value)
	}

	for _, e := range s.Enums {
		p("\ntype %s string\n\nconst (\n", e.Name)
		for _, v := range e.Value {
			p("\t%s%s %s = %q\n", e.Name, goName(v), e.Name, v)
		}
		p(")\n")
	}

	for _, t := range s.Types {
		if len(t.Value) == 0 {
			p("\ntype %s struct{}\n", t.Name)
		} else {
			p("\ntype %s struct {\n", t.Name)
			for _, f := range t.Value {
				name := f.Name
				if strings.HasSuffix(f.Value, "?") {
					name += ",omitzero"
				}
				p("\t%s %s %s\n", goName(f.Name), goType(f.Value), tag(name))
			}
			p("}\n")
		}
		cs := cases[t.Name]
		for _, c := range cs {
			p("\nfunc (%s) is%s() {}\n", t.Name, c.union)
		}
		if cs != nil {
			p(goMarshal, t.Name, tag(cs[0].tagField), tag(",embed"), cs[0].tag)
		}
	}

	for _, u := range s.Unions {
		p(goUnion, u.Name, tag(u.Value.Tag), fmt.Sprintf("protocol: the %s has no %q", u.Name, u.Value.Tag))
		for _, c := range u.Value.Cases {
			p("\tcase %q:\n\t\tvar c %s\n\t\terr = json.Unmarshal(val, &c, options)\n\t\t*v = c\n", c.Name, c.Value)
		}
		p("\tdefault:\n\t\t*v = Unknown%s{Tag: *head.Tag}\n\t}\n\treturn err\n}\n", u.Name)
	}

	p("\n// options decode the unions. init sets them, as the decoder of a union\n")
	p("// uses them too, for the unions inside it.\nvar options json.Options\n\n")
	p("func init() {\n\toptions = json.WithUnmarshalers(json.JoinUnmarshalers(\n")
	for _, u := range s.Unions {
		p("\t\tjson.UnmarshalFromFunc(unmarshal%s),\n", u.Name)
	}
	p("\t))\n}\n")
	b.WriteString(goCodec)
	return b.Bytes()
}

// goMarshal is the MarshalJSONTo of a type that is a case of a union.
const goMarshal = `
// MarshalJSONTo writes the tag of %[1]s first, and then its fields.
func (v %[1]s) MarshalJSONTo(enc *jsontext.Encoder) error {
	type plain %[1]s
	return json.MarshalEncode(enc, struct {
		Tag string %[2]s
		V   plain  %[3]s
	}{%[4]q, plain(v)})
}
`

// goUnion is a union, up to the cases of its decoder.
const goUnion = `
// %[1]s is a union by its tag.
type %[1]s interface{ is%[1]s() }

// Unknown%[1]s holds a tag of %[1]s that this side does not know.
type Unknown%[1]s struct{ Tag string }

func (Unknown%[1]s) is%[1]s() {}

// MarshalJSONTo fails: a side sends no tag that it does not know.
func (v Unknown%[1]s) MarshalJSONTo(*jsontext.Encoder) error {
	return fmt.Errorf("protocol: the %[1]s %%q is unknown, so it is not encoded", v.Tag)
}

// unmarshal%[1]s reads the tag first, and then decodes the value into
// the type of that tag.
func unmarshal%[1]s(dec *jsontext.Decoder, v *%[1]s) error {
	val, err := dec.ReadValue()
	if err != nil {
		return err
	}
	var head struct {
		Tag *string %[2]s
	}
	if err := json.Unmarshal(val, &head); err != nil {
		return err
	}
	if head.Tag == nil {
		return errors.New(%[3]q)
	}
	switch *head.Tag {
`

// goCodec is the end of the Go file: Marshal and Unmarshal.
const goCodec = `
// Marshal encodes v as JSON. A case of a union writes its tag first.
func Marshal(v any) ([]byte, error) {
	return json.Marshal(v)
}

// Unmarshal decodes the JSON data into v. A union reads its tag first, and
// a tag that this side does not know gives the Unknown type of the union.
func Unmarshal(data []byte, v any) error {
	return json.Unmarshal(data, v, options)
}
`

// writeSwift gives the Swift code of the schema.
func writeSwift(s schema) []byte {
	var b bytes.Buffer
	p := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }

	p("// Code generated by gen; DO NOT EDIT.\n// swift-format-ignore-file\n\nimport Foundation\n")
	p("\npublic enum Constants {\n  public static let version = %s\n", swiftInt(s.Version))
	for _, c := range s.Constants {
		p("  public static let %s = %s\n", c.Name, swiftInt(c.Value))
	}
	p("}\n")

	for _, e := range s.Enums {
		p("\npublic enum %s: String, Codable, Sendable {\n", e.Name)
		for _, v := range e.Value {
			p("  case %s\n", v)
		}
		p("}\n")
	}

	for _, t := range s.Types {
		p("\npublic struct %s: Codable, Sendable, Equatable {\n", t.Name)
		if len(t.Value) == 0 {
			p("  public init() {}\n}\n")
			continue
		}
		params := make([]string, len(t.Value))
		for i, f := range t.Value {
			params[i] = f.Name + ": " + swiftType(f.Value)
			p("  public var %s\n", params[i])
		}
		p("\n  public init(%s) {\n", strings.Join(params, ", "))
		for _, f := range t.Value {
			p("    self.%[1]s = %[1]s\n", f.Name)
		}
		p("  }\n}\n")
	}

	for _, u := range s.Unions {
		p("\npublic enum %s: Codable, Sendable, Equatable {\n", u.Name)
		for _, c := range u.Value.Cases {
			p("  case %s(%s)\n", c.Name, c.Value)
		}
		p(swiftDecode, u.Value.Tag)
		for _, c := range u.Value.Cases {
			p("    case %q: self = try .%s(%s(from: decoder))\n", c.Name, c.Name, c.Value)
		}
		p(swiftEncode)
		for _, c := range u.Value.Cases {
			p("    case .%[1]s(let value):\n      try container.encode(%[1]q, forKey: .tag)\n      try value.encode(to: encoder)\n", c.Name)
		}
		p(swiftEnd, u.Name)
	}
	return b.Bytes()
}

// swiftDecode is the case unknown of a union, and its decoder up to the
// cases.
const swiftDecode = `  /// A tag that this side does not know.
  case unknown(String)

  private enum TagKey: String, CodingKey {
    case tag = %q
  }

  /// Reads the tag first, and then the type of that tag, from the same
  /// decoder.
  public init(from decoder: any Decoder) throws {
    let tag = try decoder.container(keyedBy: TagKey.self).decode(String.self, forKey: .tag)
    switch tag {
`

// swiftEncode is the end of the decoder of a union, and its encoder up to
// the cases.
const swiftEncode = `    default: self = .unknown(tag)
    }
  }

  /// Writes the tag, and then the fields of the case.
  public func encode(to encoder: any Encoder) throws {
    var container = encoder.container(keyedBy: TagKey.self)
    switch self {
`

// swiftEnd is the end of a union.
const swiftEnd = `    case .unknown(let tag):
      throw EncodingError.invalidValue(
        tag,
        EncodingError.Context(
          codingPath: encoder.codingPath,
          debugDescription: "The %s \(tag) is unknown, so it is not encoded."))
    }
  }
}
`
