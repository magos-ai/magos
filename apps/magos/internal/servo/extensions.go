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
	"slices"
	"strings"
	"sync"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// extTree is the tree of an item of a session, in the folder dir, with the
// kind, plugin or skill, and the name that its files give.
type extTree struct {
	item            protocol.Extension
	dir, kind, name string
}

// sessionItems are the trees of the items of a session, in the folder dir of
// the session: extensions/sessions/<sid>.
type sessionItems struct {
	dir   string
	trees []extTree
}

// sessionTrees writes a new tree of each of items, in order, into
// extensions/sessions/<sid>/<item id>, and reads its kind and its name. An
// error names its item. Two plugins or two skills of one name are an error
// too. Each error removes the folder of the session.
func (s *servo) sessionTrees(ctx context.Context, sid uuid.UUID, items []protocol.Extension) (_ sessionItems, err error) {
	got := sessionItems{dir: s.extensionsPath("sessions", sid.String())}
	defer func() {
		if err != nil {
			// The error to give is the one of the items: a folder that
			// stays goes at the next start of the Servo.
			_ = removeTree(got.dir)
		}
	}()
	names := map[string]bool{}
	for _, item := range items {
		var t extTree
		if t, err = s.sessionTree(ctx, filepath.Join(got.dir, item.ID.String()), item); err != nil {
			return sessionItems{}, fmt.Errorf("the extension %s: %w", item.Name, err)
		}
		key := t.kind + " " + t.name
		if names[key] {
			return sessionItems{}, fmt.Errorf("two %ss are named %s", t.kind, t.name)
		}
		names[key] = true
		got.trees = append(got.trees, t)
	}
	return got, nil
}

// sessionTree writes a new tree of item into dir, after it removes what an
// earlier run left there, and reads its kind and its name.
func (s *servo) sessionTree(ctx context.Context, dir string, item protocol.Extension) (extTree, error) {
	if err := removeTree(dir); err != nil {
		return extTree{}, err
	}
	err := s.fetchTree(ctx, item, dir)
	if err != nil {
		return extTree{}, err
	}
	got, err := readTree(dir)
	if err != nil {
		return extTree{}, err
	}
	return extTree{item: item, dir: dir, kind: *got.Kind, name: *got.Name}, nil
}

// fetchTree writes the tree of item into the new folder dir, under the lock
// of its source.
func (s *servo) fetchTree(ctx context.Context, item protocol.Extension, dir string) error {
	defer s.lockSource(item.Source)()
	mirror, err := s.commitIn(ctx, item.Source, item.Commit)
	if err != nil {
		return err
	}
	return s.writeTree(ctx, mirror, item, dir)
}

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
	tree := item.Commit
	if item.Path != nil && *item.Path != "" {
		tree += ":" + *item.Path
		// Only the answer of git says that the folder is missing: a stop of
		// cat-file gives its own error.
		kind, err := s.git.output(ctx, mirror, "cat-file", "-t", "--end-of-options", tree)
		_, answered := errors.AsType[*gitError](err)
		switch {
		case answered || (err == nil && kind != "tree"):
			return fmt.Errorf("the commit has no folder %s", *item.Path)
		case err != nil:
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		return fmt.Errorf("make the folder of the tree %s: %w", dir, err)
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		return fmt.Errorf("make the tree %s: %w", dir, err)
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
	var links []string
	tr := tar.NewReader(r)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return checkLinks(root, links)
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
			if !linkStays(name, h.Linkname) {
				return fmt.Errorf("the link %s leaves the tree", name)
			}
			links = append(links, name)
			err = root.Symlink(h.Linkname, name)
		default:
			return fmt.Errorf("%s is no file, folder or link", name)
		}
		if err != nil {
			return fmt.Errorf("write %s: %w", name, err)
		}
	}
}

// linkStays reports whether the link name with target stays in the tree by
// the text of target: target is relative, goes up with .. only at its start,
// and not above the tree. A .. after another part could leave the tree
// through a link in that part.
func linkStays(name, target string) bool {
	parts := strings.Split(target, "/")
	up := 0
	for up < len(parts) && parts[up] == ".." {
		up++
	}
	return !filepath.IsAbs(target) && !slices.Contains(parts[up:], "..") &&
		filepath.IsLocal(filepath.Join(filepath.Dir(name), target))
}

// checkLinks gives an error for each of links that leaves root as the kernel
// resolves it, now that each target is in place: os.Root refuses such a path.
// A link to nothing is no error.
func checkLinks(root *os.Root, links []string) error {
	for _, l := range links {
		if _, err := root.Stat(l); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("the link %s leaves the tree", l)
		}
	}
	return nil
}

// removeTree removes dir and all that it holds, also a folder in it that the
// person cannot write, as a session can leave. A link at dir goes alone.
func removeTree(dir string) error {
	// The walk gives each folder write access before RemoveAll empties it,
	// through an os.Root: a link that a session puts in place of a folder
	// carries no chmod out of dir. os.OpenRoot follows a link at dir itself,
	// so the walk runs only on a folder. RemoveAll names what it still cannot
	// remove, so the errors of the walk go.
	if info, statErr := os.Lstat(dir); statErr == nil && info.IsDir() {
		if root, err := os.OpenRoot(dir); err == nil {
			_ = fs.WalkDir(root.FS(), ".", func(path string, d fs.DirEntry, err error) error {
				if err == nil && d.IsDir() {
					_ = root.Chmod(path, 0o700)
				}
				return nil
			})
			root.Close()
		}
	}
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("remove %s: %w", dir, err)
	}
	return nil
}
