package protocol

import (
	"fmt"
	"strconv"
	"strings"
)

// Name gives the tag of an unknown message, and else the Go type of v, a
// message or a body, for the log.
func Name(v any) string {
	if u, ok := v.(UnknownMessage); ok {
		return strconv.Quote(u.Tag)
	}
	return strings.TrimPrefix(fmt.Sprintf("%T", v), "protocol.")
}
