package servo

import (
	"archive/tar"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// lockSource takes the lock of source, and gives the function that gives it
// back. A caller holds it across all its runs of git on the mirror of
// source, so two runs of git on one mirror never overlap.
func (s *servo) lockSource(source string) func() {
	s.mirrorMu.Lock()
	mu := s.mirrorLocks[source]
	if mu == nil {
		mu = new(sync.Mutex)
		s.mirrorLocks[source] = mu
	}
	s.mirrorMu.Unlock()
	mu.Lock()
	return mu.Unlock
}

// extensionsPath gives the path of parts in the folder extensions of the
// data folder.
func (s *servo) extensionsPath(parts ...string) string {
	return filepath.Join(append([]string{s.cfg.Dir, "extensions"}, parts...)...)
}

// mirror gives the bare mirror of source, sources/<key>.git, with key the
// SHA-256 of source in hex. A missing mirror is cloned, with gc.auto 0, so a
// pinned commit that a force push left with no ref stays. With fetch, a
// mirror that exists fetches. The caller holds lockSource of source.
func (s *servo) mirror(ctx context.Context, source string, fetch bool) (string, error) {
	key := sha256.Sum256([]byte(source))
	path := s.extensionsPath("sources", hex.EncodeToString(key[:])+".git")
	_, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		err = s.git.run(ctx, "", nil, "clone", "--mirror", "--config", "gc.auto=0", "--", source, path)
		if err != nil {
			// The error of the clone is the one to give: a part of a mirror
			// that stays fills at the next fetch.
			_ = os.RemoveAll(path)
			return "", err
		}
	case err != nil:
		return "", fmt.Errorf("find the mirror of %s: %w", source, err)
	case fetch:
		if err := s.git.run(ctx, path, nil, "fetch", "origin"); err != nil {
			return "", err
		}
	}
	return path, nil
}

// commitIn gives the mirror of source that holds commit, after one fetch
// when the mirror lacks it. The caller holds lockSource of source.
func (s *servo) commitIn(ctx context.Context, source, commit string) (string, error) {
	m, err := s.mirror(ctx, source, false)
	if err != nil {
		return "", err
	}
	ok, err := s.hasCommit(ctx, m, commit)
	if err == nil && !ok {
		_, err = s.mirror(ctx, source, true)
		if err != nil {
			return "", err
		}
		ok, err = s.hasCommit(ctx, m, commit)
	}
	if err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("the source has no commit %s", commit)
	}
	return m, nil
}

// hasCommit reports whether mirror holds the commit id. An id of another
// object, as a tree, is an error.
func (s *servo) hasCommit(ctx context.Context, mirror, id string) (bool, error) {
	kind, err := s.git.output(ctx, mirror, "cat-file", "-t", "--end-of-options", id)
	if err == nil && kind != "commit" {
		return false, fmt.Errorf("%s is not a commit", id)
	}
	// cat-file fails for an id that the mirror does not hold.
	return err == nil, nil
}

// writeTree writes the folder of item, its Path in its Commit in mirror, or
// the whole commit with no Path, into the new folder dir, as its root. Each
// error removes dir. The caller holds lockSource of the source of mirror.
func (s *servo) writeTree(ctx context.Context, mirror string, item protocol.Extension, dir string) error {
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		return fmt.Errorf("make the folder of the tree %s: %w", dir, err)
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		return fmt.Errorf("make the tree %s: %w", dir, err)
	}
	tree, path := item.Commit, ""
	if item.Path != nil && *item.Path != "" {
		path = *item.Path
		tree += ":" + path
	}
	pr, pw := io.Pipe()
	done := make(chan error, 1)
	go func() {
		err := untar(pr, dir)
		if err == nil {
			// Git pads the archive with zeros after its end.
			_, err = io.Copy(io.Discard, pr)
		}
		// After an error, a write of git fails at once, and git ends.
		pr.CloseWithError(err)
		done <- err
	}()
	runErr := s.git.run(ctx, mirror, pw, "archive", "--format=tar", "--end-of-options", tree)
	// With no error, untar reads the end of the archive.
	pw.CloseWithError(runErr)
	err := <-done
	// An error of untar that is not the one of git came first: git failed
	// only as untar stopped its read.
	if runErr != nil && (err == nil || errors.Is(err, runErr)) {
		err = runErr
		if path != "" {
			err = fmt.Errorf("the commit has no folder %s", path)
		}
	}
	if err != nil {
		// The error to give is the one of the tree: a part of a tree that
		// stays is never used, as each tree is new.
		_ = os.RemoveAll(dir)
	}
	return err
}

// untar writes the tar archive r into the folder dir: a folder 0700, a file
// 0600, or 0700 when the archive marks it executable, and a symbolic link
// whose target stays in dir. An entry goes only into a folder that the
// archive made before it, never through a link. A name out of dir, a link
// out of it and an entry of another kind are errors. It skips the pax header
// of git, which holds the commit id.
func untar(r io.Reader, dir string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open the tree %s: %w", dir, err)
	}
	defer root.Close()
	dirs := map[string]bool{".": true}
	tr := tar.NewReader(r)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read the archive: %w", err)
		}
		if h.Typeflag == tar.TypeXGlobalHeader {
			continue
		}
		name := filepath.Clean(h.Name)
		switch {
		case !filepath.IsLocal(name):
			return fmt.Errorf("the name %s leaves the tree", h.Name)
		case !dirs[filepath.Dir(name)]:
			return fmt.Errorf("%s is in no folder of the tree", name)
		}
		switch h.Typeflag {
		case tar.TypeDir:
			dirs[name] = true
			err = root.Mkdir(name, 0o700)
		case tar.TypeReg:
			perm := os.FileMode(0o600)
			if h.Mode&0o111 != 0 {
				perm = 0o700
			}
			var f *os.File
			if f, err = root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm); err == nil {
				_, err = io.CopyN(f, tr, h.Size)
				err = errors.Join(err, f.Close())
			}
		case tar.TypeSymlink:
			if filepath.IsAbs(h.Linkname) || !filepath.IsLocal(filepath.Join(filepath.Dir(name), h.Linkname)) {
				return fmt.Errorf("the link %s leaves the tree", name)
			}
			err = root.Symlink(h.Linkname, name)
		default:
			return fmt.Errorf("%s is no file, folder or link", name)
		}
		if err != nil {
			return fmt.Errorf("write %s: %w", name, err)
		}
	}
}
