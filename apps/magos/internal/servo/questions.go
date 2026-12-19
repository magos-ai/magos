package servo

import (
	"log"
	"slices"
	"strings"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// recommendedSuffix ends the label of an option that the harness recommends.
const recommendedSuffix = " (Recommended)"

// askedQuestion is a question that a harness asked, with its options as the
// harness gave them. Its JSON is a question of AskUserQuestion of Claude
// Code.
type askedQuestion struct {
	Header   string        `json:"header"`
	Text     string        `json:"question"`
	Options  []askedOption `json:"options"`
	Multiple bool          `json:"multiSelect"`
}

// askedOption is an option of a question, with its label as the harness gave
// it.
type askedOption struct {
	Label       string `json:"label"`
	Description string `json:"description"`
}

// questionCall holds the questions of one call of a harness, their ids and
// their replies.
type questionCall struct {
	questions []askedQuestion
	ids       []uuid.UUID
	replies   map[uuid.UUID]protocol.Reply
	order     int // at a resume, the order number of its last reply
}

// newQuestionCall gives the call of qs and their events, in order, with the
// call callID. The suffix recommendedSuffix of a label becomes the mark of its
// option.
func newQuestionCall(callID string, qs []askedQuestion) (*questionCall, []protocol.Question) {
	c := &questionCall{questions: qs, replies: map[uuid.UUID]protocol.Reply{}}
	evs := make([]protocol.Question, 0, len(qs))
	for _, q := range qs {
		ev := protocol.Question{ID: uuid.NewV7(), Header: q.Header, Text: q.Text, Form: protocol.FreeText{}, CallID: &callID}
		if len(q.Options) > 0 {
			choice := protocol.Choice{Multiple: q.Multiple, FreeText: true}
			for _, o := range q.Options {
				label, recommended := strings.CutSuffix(o.Label, recommendedSuffix)
				choice.Options = append(choice.Options, protocol.Option{Label: label, Description: o.Description, Recommended: recommended})
			}
			ev.Form = choice
		}
		c.ids = append(c.ids, ev.ID)
		evs = append(evs, ev)
	}
	return c, evs
}

// askedOfQuestion gives the question q as its harness asked it: the full
// label of an option is its label, with recommendedSuffix when it has the mark.
func askedOfQuestion(q protocol.Question) askedQuestion {
	aq := askedQuestion{Header: q.Header, Text: q.Text}
	if choice, ok := q.Form.(protocol.Choice); ok {
		aq.Multiple = choice.Multiple
		for _, o := range choice.Options {
			label := o.Label
			if o.Recommended {
				label += recommendedSuffix
			}
			aq.Options = append(aq.Options, askedOption{Label: label, Description: o.Description})
		}
	}
	return aq
}

// answer keeps r, a reply to a question of c, and reports whether each
// question of c has its reply. A reply to another question changes nothing.
// An index out of the options of its question is logged, and the answer
// skips it.
func (c *questionCall) answer(r protocol.Reply) bool {
	i := slices.Index(c.ids, r.Question)
	if i < 0 {
		return false
	}
	q := c.questions[i]
	for _, o := range r.Options {
		if o < 0 || o >= int64(len(q.Options)) {
			log.Printf("[WARN] the reply to %s names the option %d, which it does not have", q.Text, o)
		}
	}
	c.replies[r.Question] = r
	return len(c.replies) == len(c.ids)
}

// answerOf gives the answer to the question i and its note. The answer is the
// full labels of the chosen options, joined with ", ", or with no option the
// text of the reply. The note is the text of a reply that has options too,
// else "".
func (c *questionCall) answerOf(i int) (answer, note string) {
	q := c.questions[i]
	r := c.replies[c.ids[i]]
	var labels []string
	for _, o := range r.Options {
		if o >= 0 && o < int64(len(q.Options)) {
			labels = append(labels, q.Options[o].Label)
		}
	}
	text := ""
	if r.Text != nil {
		text = *r.Text
	}
	if len(labels) == 0 {
		return text, ""
	}
	return strings.Join(labels, ", "), text
}

// answerText gives the user message that answers c: for each question a line
// "<title>: <answer>", and after it "Note: <note>" when it has a note.
func answerText(c *questionCall) string {
	var lines []string
	for i, q := range c.questions {
		answer, note := c.answerOf(i)
		lines = append(lines, q.Text+": "+answer)
		if note != "" {
			lines = append(lines, "Note: "+note)
		}
	}
	return strings.Join(lines, "\n")
}
