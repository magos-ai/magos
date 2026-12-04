package servo

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"uuid"
)

// sessionDir gives the folder of the session sid. With no repository it is
// <Dir>/sessions/<sid>, made with the mode 0700; else it is the checkout of
// the repository in the file <Dir>/checkouts.
func (s *servo) sessionDir(sid uuid.UUID, repository *string) (string, error) {
	if repository != nil && *repository != "" {
		return checkout(filepath.Join(s.cfg.Dir, "checkouts"), *repository)
	}
	dir := filepath.Join(s.cfg.Dir, "sessions", sid.String())
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("make the folder of the session: %w", err)
	}
	return dir, nil
}

// checkout gives the folder of repository in the file path, whose lines are
// "owner/name /absolute/path". A line that starts with # and an empty line
// are skipped. The name of a line compares in lower case with repository.
func checkout(path, repository string) (string, error) {
	missing := fmt.Errorf("this Servo has no checkout of %s: add the line `%s /path/to/checkout` to `%s`", repository, repository, path)
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", missing
	}
	if err != nil {
		return "", fmt.Errorf("read the checkouts: %w", err)
	}
	for line := range strings.Lines(string(b)) {
		line = strings.TrimSpace(line)
		i := strings.IndexAny(line, " \t")
		if i < 0 || strings.HasPrefix(line, "#") || strings.ToLower(line[:i]) != repository {
			continue
		}
		dir := strings.TrimSpace(line[i+1:])
		if info, err := os.Stat(dir); !filepath.IsAbs(dir) || err != nil || !info.IsDir() {
			return "", fmt.Errorf("the checkout of %s in %s is %s: give the absolute path of a folder", repository, path, dir)
		}
		return dir, nil
	}
	return "", missing
}
