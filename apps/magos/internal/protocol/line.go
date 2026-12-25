package protocol

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"sync"
)

// MaxBodyBytes is the largest JSON of an event body. An entry adds fewer
// than 170 bytes of fields around its body (the tag, a seq and an at of
// 19 digits, two ids), and a TaskEntry fewer than 75 around its entry. 256
// leaves room for them, so each entry fits in one line of MaxMessageBytes.
const MaxBodyBytes = MaxMessageBytes - 256

// MarshalBody encodes b, and decodes the result back, as the reader of the
// core does. It returns the encoding of a body that the core can read, and
// an error of either step for a body that it cannot.
func MarshalBody(b EventBody) ([]byte, error) {
	raw, err := Marshal(b)
	if err != nil {
		return nil, err
	}
	var back EventBody
	if err := Unmarshal(raw, &back); err != nil {
		return nil, err
	}
	return raw, nil
}

// errTooLong means that a message is longer than MaxMessageBytes. A
// caller closes the connection on it.
var errTooLong = errors.New("protocol: the message is longer than MaxMessageBytes")

// Reader reads one message a line.
type Reader struct {
	r *bufio.Reader
}

func NewReader(r io.Reader) *Reader {
	return &Reader{r: bufio.NewReader(r)}
}

// Read reads the next line and decodes it. It returns io.EOF when no
// byte is left, errTooLong for a line longer than MaxMessageBytes, and a
// decode error for a line that is not a message. After a decode error the
// next call reads the next line. After errTooLong the stream is not
// usable. A last line with no \n is a line.
func (r *Reader) Read() (Message, error) {
	var line []byte
	for {
		part, err := r.r.ReadSlice('\n')
		line = append(line, part...)
		if err == nil {
			line = line[:len(line)-1]
			break
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			if len(line) > MaxMessageBytes {
				return nil, errTooLong
			}
			continue
		}
		// io.EOF stays as it is, the end of the stream, as io.Reader gives it.
		if errors.Is(err, io.EOF) {
			if len(line) > 0 {
				break
			}
			return nil, io.EOF
		}
		return nil, fmt.Errorf("read a message: %w", err)
	}
	if len(line) > MaxMessageBytes {
		return nil, errTooLong
	}
	var m Message
	if err := Unmarshal(line, &m); err != nil {
		return nil, err
	}
	return m, nil
}

// Writer writes one message a line. It is safe for concurrent use.
type Writer struct {
	mu sync.Mutex
	w  io.Writer
}

func NewWriter(w io.Writer) *Writer {
	return &Writer{w: w}
}

// Write writes m and its \n in one call. It writes nothing and returns
// errTooLong when the encoding is longer than MaxMessageBytes.
func (w *Writer) Write(m Message) error {
	line, err := Marshal(m)
	if err != nil {
		return err
	}
	if len(line) > MaxMessageBytes {
		return errTooLong
	}
	line = append(line, '\n')
	w.mu.Lock()
	defer w.mu.Unlock()
	if _, err = w.w.Write(line); err != nil {
		return fmt.Errorf("write a message: %w", err)
	}
	return nil
}
