package servo

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"unicode/utf8"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// markBytes is the length of the longest mark of a cut as JSON: its \n takes
// two bytes there, and its count has at most the digits of math.MaxInt.
var markBytes = len(mark(math.MaxInt)) + 1

// mark ends a text that a cut of n bytes made.
func mark(n int) string { return fmt.Sprintf("\n[magos: cut %d bytes]", n) }

// fit makes body fit in a message. When body is longer than
// protocol.MaxBodyBytes as JSON, which the core measures in the same way, fit
// cuts the longest of its texts, then the next one, until it fits: the text
// of AgentText, the arg and the input of ToolCall, the output of ToolResult,
// and the text of Question and of Ended. The ids, the options and the other
// fields stay. fit reports false when no cut makes the body fit, and gives the
// error of a body that does not encode, as a text that is not UTF-8, or does
// not decode again.
func fit(body protocol.EventBody) (protocol.EventBody, bool, error) {
	switch b := body.(type) {
	case protocol.AgentText:
		return fitTexts(&b, &b.Text)
	case protocol.ToolCall:
		return fitTexts(&b, &b.Arg, &b.Input)
	case protocol.ToolResult:
		return fitTexts(&b, &b.Output)
	case protocol.Question:
		return fitTexts(&b, &b.Text)
	case protocol.Ended:
		return fitTexts(&b, &b.Text)
	}
	return fitTexts(&body)
}

// fitTexts cuts texts, which are fields of *body, the longest first, until
// *body fits.
func fitTexts[T protocol.EventBody](body *T, texts ...*string) (protocol.EventBody, bool, error) {
	slices.SortStableFunc(texts, func(a, b *string) int { return cmp.Compare(len(*b), len(*a)) })
	for i := 0; ; i++ {
		raw, err := protocol.MarshalBody(*body)
		if err != nil {
			return *body, false, fmt.Errorf("encode and decode the event %s: %w", protocol.Name(*body), err)
		}
		over := len(raw) - protocol.MaxBodyBytes
		if over <= 0 {
			return *body, true, nil
		}
		if i == len(texts) {
			return *body, false, nil
		}
		*texts[i] = cut(*texts[i], over)
	}
}

// cut cuts the end of s at a UTF-8 border, so that s with its mark is at least
// over bytes shorter as JSON: each byte that it cuts is a byte of JSON or
// more, and the mark is at most markBytes.
func cut(s string, over int) string {
	k := max(len(s)-over-markBytes, 0)
	for k > 0 && !utf8.RuneStart(s[k]) {
		k--
	}
	return s[:k] + mark(len(s)-k)
}
