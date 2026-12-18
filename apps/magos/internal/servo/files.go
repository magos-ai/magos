package servo

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

const (
	// partBytes is the most data in one part. In base64 in a line, it stays
	// far under the limit of a message.
	partBytes = 1 << 20
	// chunkBytes is the size of one write of writeFile. It is a multiple of
	// 251, so each chunk of a file holds the same bytes.
	chunkBytes = 251 << 12
)

// filePath is the copy of the file id in the folder of the Servo. The Servo
// keeps each copy.
func (s *servo) filePath(id uuid.UUID) string {
	return filepath.Join(s.cfg.Dir, "files", id.String())
}

// logPath is the harness log of the session id.
func (s *servo) logPath(id uuid.UUID) string {
	return filepath.Join(s.cfg.Dir, "logs", id.String()+".txt")
}

// writeFile writes a new file of size bytes, byte i being i % 251, and gives
// its FileRef, with name. It writes in chunks, and stops at the first error
// of a write, and when ctx ends before a chunk: then it gives that error. A
// file that it does not finish is removed, as no event names it. The script
// emits the FileRef only after writeFile, so a fetch of it finds each byte.
func (s *servo) writeFile(ctx context.Context, name string, size int64) (protocol.FileRef, error) {
	ref := protocol.FileRef{ID: uuid.NewV7(), Name: name, MediaType: "application/octet-stream", Size: size}
	path := s.filePath(ref.ID)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return ref, fmt.Errorf("make the file: %w", err)
	}
	chunk := make([]byte, min(size, chunkBytes))
	for i := range chunk {
		chunk[i] = byte(i % 251)
	}
	h := sha256.New()
	w := io.MultiWriter(f, h)
	for left := size; left > 0 && err == nil; left -= chunkBytes {
		if err = ctx.Err(); err == nil {
			_, err = w.Write(chunk[:min(left, chunkBytes)])
		}
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		err = errors.Join(err, os.Remove(path))
	}
	ref.SHA256 = hex.EncodeToString(h.Sum(nil))
	return ref, err
}

// fetch sends the bytes of the file or of the harness log that m names, in
// parts of at most partBytes, or the list of a command, on c: the connection
// that brought m, as the core counts a part only from it. The last part has
// last, also for an empty file and at an error, which it holds: the core
// waits for that part. When c closes, fetch stops.
func (s *servo) fetch(c *conn, m protocol.Fetch) {
	if m.Command != nil {
		s.list(c, m)
		return
	}
	// A fetch that names neither, which the core never sends, finds no file.
	path := ""
	switch {
	case m.File != nil:
		path = s.filePath(*m.File)
	case m.Session != nil:
		path = s.logPath(*m.Session)
	}
	err := sendParts(c, m.ID, path)
	if err == nil {
		return
	}
	why := err.Error()
	if errors.Is(err, fs.ErrNotExist) {
		why = "no such file"
	}
	c.write(protocol.Part{ID: m.ID, Last: true, Error: &why})
}

// sendParts sends the bytes of path in parts of the fetch id on c. It gives
// the error of an open or a read, and nil after the last part or when a write
// fails, which closes c.
func sendParts(c *conn, id uuid.UUID, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("read the file: %w", err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return fmt.Errorf("read the file: %w", err)
	}
	// The harness log of a running session grows: the parts hold the bytes
	// that it has now.
	left := info.Size()
	buf := make([]byte, min(left, partBytes))
	for {
		n := min(left, partBytes)
		if _, err := io.ReadFull(f, buf[:n]); err != nil {
			return fmt.Errorf("read the file: %w", err)
		}
		left -= n
		if !c.write(protocol.Part{ID: id, Data: buf[:n], Last: left == 0}) || left == 0 {
			return nil
		}
	}
}
