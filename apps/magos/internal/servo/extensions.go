package servo

import (
	"bufio"
	"bytes"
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
	"strconv"
	"strings"
	"uuid"

	"github.com/magos-ai/magos/apps/magos/internal/protocol"
)

// The modes of the entries of a tree, as ls-tree gives them.
const (
	modeFolder    = "040000"
	modeFile      = "100644"
	modeExec      = "100755"
	modeLink      = "120000"
	modeSubmodule = "160000"
)

// maxLink is the longest target of a link in a tree, in bytes: PATH_MAX of
// Linux, which no link can pass.
const maxLink = 4096

// extTree is the tree of an item of a session, in the folder dir, with the
// kind, plugin or skill, and the name that its files give.
type extTree struct {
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

// sessionTree writes a new tree of item into the new folder dir, and reads
// its kind and its name.
func (s *servo) sessionTree(ctx context.Context, dir string, item protocol.Extension) (extTree, error) {
	err := s.fetchTree(ctx, item, dir)
	if err != nil {
		return extTree{}, err
	}
	got, err := readTree(dir)
	if err != nil {
		return extTree{}, err
	}
	return extTree{dir: dir, kind: *got.Kind, name: *got.Name}, nil
}

// fetchTree writes the tree of item into the new folder dir, under the lock
// of its source.
func (s *servo) fetchTree(ctx context.Context, item protocol.Extension, dir string) error {
	unlock, err := s.lockSource(ctx, item.Source)
	if err != nil {
		return err
	}
	defer unlock()
	mirror, err := s.commitIn(ctx, item.Source, item.Commit)
	if err != nil {
		return err
	}
	return s.writeTree(ctx, mirror, item, dir)
}

// lockSource takes the lock of source, and gives the function that gives it
// back. A caller holds it across all its runs of git on the mirror of
// source, so two runs of git on one mirror never overlap. The wait for the
// lock ends with ctx, with its error.
func (s *servo) lockSource(ctx context.Context, source string) (func(), error) {
	s.mirrorMu.Lock()
	lock := s.mirrorLocks[source]
	if lock == nil {
		lock = make(chan struct{}, 1)
		s.mirrorLocks[source] = lock
	}
	s.mirrorMu.Unlock()
	select {
	case lock <- struct{}{}:
		return func() { <-lock }, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("wait for the mirror of %s: %w", source, context.Cause(ctx))
	}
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
		err = s.git.run(ctx, "", gitIO{}, "clone", "--mirror", "--config", "gc.auto=0", "--", source, path)
		if err != nil {
			// The error of the clone is the one to give: a part of a mirror
			// that stays fills at the next fetch.
			_ = os.RemoveAll(path)
			return "", err
		}
	case err != nil:
		return "", fmt.Errorf("find the mirror of %s: %w", source, err)
	case fetch:
		if err := s.git.run(ctx, path, gitIO{}, "fetch", "origin"); err != nil {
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
	err := s.fillTree(ctx, mirror, tree, dir)
	if err != nil {
		// The error to give is the one of the tree: a part of a tree that
		// stays is never used, as each tree is new.
		_ = os.RemoveAll(dir)
	}
	return err
}

// fillTree writes the tree of mirror into the empty folder dir: the blobs of
// git byte for byte, from ls-tree and cat-file. Git archive would apply the
// attributes of the tree and of the person, as export-subst, export-ignore,
// eol and filters, and git 2.39 has no way to turn them off.
func (s *servo) fillTree(ctx context.Context, mirror, tree, dir string) error {
	var list bytes.Buffer
	err := s.git.run(ctx, mirror, gitIO{out: &list}, "ls-tree", "-r", "-t", "-z", "--end-of-options", tree)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open the tree %s: %w", dir, err)
	}
	defer root.Close()
	blobs, err := makeFolders(root, list.String())
	if err != nil || len(blobs) == 0 {
		return err
	}
	var ids strings.Builder
	for _, b := range blobs {
		ids.WriteString(b.id + "\n")
	}
	pr, pw := io.Pipe()
	done := make(chan error, 1)
	go func() {
		werr := writeBlobs(root, blobs, pr)
		// After an error, a write of git fails at once, and git ends.
		pr.CloseWithError(werr)
		done <- werr
	}()
	runErr := s.git.run(ctx, mirror, gitIO{in: strings.NewReader(ids.String()), out: pw}, "cat-file", "--batch")
	// With no error, writeBlobs has read each blob.
	pw.CloseWithError(runErr)
	err = <-done
	// An error of writeBlobs that is not the one of git came first: git
	// failed only as writeBlobs stopped its read.
	if runErr != nil && (err == nil || errors.Is(err, runErr)) {
		err = runErr
	}
	return err
}

// treeEntry is a file or a link of a tree: its mode, its blob and its path.
type treeEntry struct {
	mode, id, name string
}

// makeFolders makes in root each folder of list, the output of ls-tree -r
// -t -z, 0700, and a submodule as an empty folder, as git archive does. It
// gives the files and the links of list in order. An entry goes only into a
// folder that list made before it, never through a link. A name out of root
// and an entry of another mode are errors.
func makeFolders(root *os.Root, list string) ([]treeEntry, error) {
	dirs := map[string]bool{".": true}
	var blobs []treeEntry
	for line := range strings.SplitSeq(strings.TrimSuffix(list, "\x00"), "\x00") {
		if line == "" {
			continue // the list of an empty tree
		}
		meta, name, ok := strings.Cut(line, "\t")
		f := strings.Fields(meta)
		if !ok || len(f) != 3 {
			return nil, fmt.Errorf("read the entry %q of the tree", line)
		}
		clean := filepath.Clean(name)
		switch {
		case !filepath.IsLocal(clean):
			return nil, fmt.Errorf("the name %s leaves the tree", name)
		case !dirs[filepath.Dir(clean)]:
			return nil, fmt.Errorf("%s is in no folder of the tree", clean)
		}
		var err error
		switch f[0] {
		case modeFolder:
			dirs[clean] = true
			err = root.Mkdir(clean, 0o700)
		case modeSubmodule:
			err = root.Mkdir(clean, 0o700)
		case modeFile, modeExec, modeLink:
			blobs = append(blobs, treeEntry{mode: f[0], id: f[2], name: clean})
		default:
			return nil, fmt.Errorf("%s is no file, folder or link", clean)
		}
		if err != nil {
			return nil, fmt.Errorf("write %s: %w", clean, err)
		}
	}
	return blobs, nil
}

// writeBlobs writes blobs into root from r, the output of cat-file --batch
// for their ids in order: a file 0600, or 0700 when its mode is executable,
// and a symbolic link whose target stays in root.
func writeBlobs(root *os.Root, blobs []treeEntry, r io.Reader) error {
	br := bufio.NewReader(r)
	var links []string
	for _, b := range blobs {
		size, err := blobSize(br, b)
		if err != nil {
			return err
		}
		switch {
		case b.mode == modeLink && size > maxLink:
			return fmt.Errorf("the link %s is longer than %d bytes", b.name, maxLink)
		case b.mode == modeLink:
			target := make([]byte, size)
			if _, err = io.ReadFull(br, target); err == nil && !linkStays(b.name, string(target)) {
				return fmt.Errorf("the link %s leaves the tree", b.name)
			}
			if err == nil {
				links = append(links, b.name)
				err = root.Symlink(string(target), b.name)
			}
		default:
			perm := os.FileMode(0o600)
			if b.mode == modeExec {
				perm = 0o700
			}
			var f *os.File
			if f, err = root.OpenFile(b.name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm); err == nil {
				_, err = io.CopyN(f, br, size)
				err = errors.Join(err, f.Close())
			}
		}
		if err != nil {
			return fmt.Errorf("write %s: %w", b.name, err)
		}
		if c, err := br.ReadByte(); err != nil || c != '\n' {
			return fmt.Errorf("read the blob of %s: no newline after it", b.name)
		}
	}
	return checkLinks(root, links)
}

// blobSize reads the line of cat-file --batch before the blob of b, and
// gives the size of the blob.
func blobSize(br *bufio.Reader, b treeEntry) (int64, error) {
	line, err := br.ReadString('\n')
	if err != nil {
		return 0, fmt.Errorf("read the blob of %s: %w", b.name, err)
	}
	f := strings.Fields(line)
	if len(f) == 3 && f[0] == b.id && f[1] == "blob" {
		if size, err := strconv.ParseInt(f[2], 10, 64); err == nil && size >= 0 {
			return size, nil
		}
	}
	return 0, fmt.Errorf("read the blob of %s: git gave %q", b.name, strings.TrimSpace(line))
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
