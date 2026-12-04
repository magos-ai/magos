// Package protocol holds the messages of the control protocol between the
// core, the Servo and the apps (docs/adr/0004). The program cmd/protocolgen
// writes protocol.go from packages/protocol/schema.json, so a change of a
// message goes into the schema. The package imports neither the core nor the
// Servo (I-8).
package protocol

//go:generate go run ../../cmd/protocolgen
