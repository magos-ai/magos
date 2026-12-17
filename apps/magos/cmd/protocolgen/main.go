// Command protocolgen writes the types of the control protocol, in Go and in
// Swift, from one schema: packages/protocol/schema.json (docs/adr/0004). go
// generate runs it in internal/protocol. It uses the standard library only.
package main

import (
	json "encoding/json/v2"
	"fmt"
	"go/format"
	"os"
)

// The paths from internal/protocol, the working folder of go generate.
const (
	schemaPath = "../../../../packages/protocol/schema.json"
	goPath     = "protocol.go"
	swiftPath  = "../../../../packages/protocol/Sources/MagosProtocol/Protocol.swift"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

// run writes protocol.go and Protocol.swift from the schema.
func run() error {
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
