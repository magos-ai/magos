package servo

import (
	"bufio"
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

// The limits of a tree from a source of anybody. Past one, the Servo
// refuses the tree and ends git before it writes a file: a few KB of a pack
// can hold trees that share subtrees, with 10^10 paths.
const (
	// maxLink is the longest target of a link, in bytes: PATH_MAX of Linux,
	// which no link can pass.
	maxLink = 4096
	// maxEntry is the longest entry of ls-tree, in bytes: a path as long as
	// maxLink, after its mode, type, id and size.
	maxEntry = maxLink + 128
	// maxPath is the longest path of an entry, in bytes: PATH_MAX of macOS.
	maxPath = 1024
	// maxDepth is the most parts of the path of an entry: each write and
	// each removal of an entry walks each folder above it.
	maxDepth       = 64
	maxTreeEntries = 100000   // the most entries of a tree, folders too
	maxTreeBytes   = 1 << 30  // the most bytes of all the blobs of a tree: 1 GiB
	maxTreeNames   = 16 << 20 // the most bytes of all the paths of a tree: 16 MiB
	// maxQuote is the most characters of a name of a tree that an error
	// quotes.
	maxQuote = 64
)

// The names that make a folder a repository to git, a bit each: a HEAD that
// is not a folder, with objects and refs, or with commondir, which names the
// folder of objects and refs. Objects and refs count in any kind: git takes
// each one that it can enter, as a link or an executable file.
const (
	markHead uint8 = 1 << iota
	markObjects
	markRefs
	markCommondir
)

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
	got, err := readTree(ctx, dir)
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

// lockSource is lockKey for the mirror of source. A caller holds it across all
// its runs of git on that mirror, so two runs of git on it never overlap.
func (s *servo) lockSource(ctx context.Context, source string) (func(), error) {
	return s.lockKey(ctx, "mirror:"+source)
}

// lockKey takes the lock of key, and gives the function that gives it back. The
// wait for the lock ends with ctx, with its error.
// ponytail: the map keeps the lock of each key, about 100 bytes for each task
// that a step used since the start; count the holders when that grows.
func (s *servo) lockKey(ctx context.Context, key string) (func(), error) {
	s.locksMu.Lock()
	lock := s.locks[key]
	if lock == nil {
		lock = make(chan struct{}, 1)
		s.locks[key] = lock
	}
	s.locksMu.Unlock()
	select {
	case lock <- struct{}{}:
		return func() { <-lock }, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("wait for the lock %s: %w", key, context.Cause(ctx))
	}
}

// extensionsPath gives the path of parts in the folder extensions of the
// data folder.
func (s *servo) extensionsPath(parts ...string) string {
	return filepath.Join(append([]string{s.cfg.Dir, "extensions"}, parts...)...)
}

// mirror gives the bare mirror of source, sources/<key>.git, with key the
// SHA-256 of source in hex. A missing mirror is cloned, with gc.auto 0, so a
// pinned commit that a force push left with no ref stays. The clone asks for
// no blobs: fetchBlobs brings the ones of a tree at its first read. A source
// that knows no filter gives them all. The remote is origin, whatever
// clone.defaultRemoteName of the person says. Git clones into a new folder
// of sources, whose name starts with tempPrefix, and the clone moves to its
// place when git ends, so a mirror is always a whole clone: a folder that a
// Servo killed in a clone leaves goes at its next start. With fetch, a
// mirror that exists fetches. The caller holds lockSource of source.
func (s *servo) mirror(ctx context.Context, source string, fetch bool) (string, error) {
	key := sha256.Sum256([]byte(source))
	path := s.extensionsPath("sources", hex.EncodeToString(key[:])+".git")
	_, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		temp := s.extensionsPath("sources", tempPrefix+uuid.NewV7().String())
		err = s.git.run(ctx, "", gitIO{},
			"clone", "--mirror", "--origin", "origin", "--filter=blob:none", "--config", "gc.auto=0", "--", source, temp)
		if err == nil {
			if rerr := os.Rename(temp, path); rerr != nil {
				err = fmt.Errorf("move the mirror of %s: %w", source, rerr)
			}
		}
		if err != nil {
			// The error of the clone is the one to give: a folder that stays
			// goes at the next start of the Servo.
			_ = os.RemoveAll(temp)
			return "", err
		}
	case err != nil:
		return "", fmt.Errorf("find the mirror of %s: %w", source, err)
	case fetch:
		if err := s.fetchMirror(ctx, path); err != nil {
			return "", err
		}
	}
	return path, nil
}

// fetchMirror fetches the mirror from its source. It drops each ref that the
// source dropped, as gc.auto 0 keeps each object for the pins, and points
// HEAD at the branch of the HEAD of the source: a fetch of git before 2.48,
// or with fetch.followRemoteHEAD never, leaves HEAD as the clone set it. The
// caller holds lockSource of the source.
func (s *servo) fetchMirror(ctx context.Context, mirror string) error {
	// The HEAD of the source comes before the fetch, so that the fetch brings
	// its branch.
	heads, err := s.git.output(ctx, mirror, "ls-remote", "--symref", "origin", "HEAD")
	if err != nil {
		return err
	}
	err = s.git.run(ctx, mirror, gitIO{}, "fetch", "--prune", "origin")
	if err != nil {
		return err
	}
	for line := range strings.Lines(heads) {
		ref, isRef := strings.CutPrefix(strings.TrimSpace(line), "ref: ")
		ref, isHead := strings.CutSuffix(ref, "\tHEAD")
		if isRef && isHead && strings.HasPrefix(ref, "refs/") {
			return s.git.run(ctx, mirror, gitIO{}, "symbolic-ref", "HEAD", ref)
		}
	}
	// A source whose HEAD is no branch names none: HEAD stays.
	return nil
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
// object, as a tree, is an error, and so is a git that did not answer.
func (s *servo) hasCommit(ctx context.Context, mirror, id string) (bool, error) {
	kind, err := s.git.output(ctx, mirror, "cat-file", "-t", "--end-of-options", id)
	if err == nil && kind != "commit" {
		return false, fmt.Errorf("%s is not a commit", id)
	}
	if _, answered := errors.AsType[*gitError](err); answered {
		// cat-file fails for an id that the mirror does not hold.
		return false, nil
	}
	return err == nil, err
}

// folderTrees gives the id of the tree of the folder path, the root for "",
// in each of commits, names of commits in mirror, and "" for a commit that
// is none or has no such folder. One cat-file reads them all, and no blob: a
// name with a / at its end is a folder or nothing.
func (s *servo) folderTrees(ctx context.Context, mirror, path string, commits ...string) ([]string, error) {
	if path != "" {
		path += "/"
	}
	var in, out strings.Builder
	for _, c := range commits {
		in.WriteString(c + ":" + path + "\n")
	}
	err := s.git.run(ctx, mirror, gitIO{in: strings.NewReader(in.String()), out: &out},
		"cat-file", "--batch-check=%(objecttype) %(objectname)")
	if err != nil {
		return nil, err
	}
	trees := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	if len(trees) != len(commits) {
		return nil, fmt.Errorf("git cat-file gave %d answers for %d commits", len(trees), len(commits))
	}
	for i, t := range trees {
		// The other answers are "<name> missing", and the type and the id of
		// an object that is no tree: the entry of a folder can name a commit,
		// and a walk of it would go through its whole history.
		id, isTree := strings.CutPrefix(t, "tree ")
		if !isTree || !commitPattern.MatchString(id) {
			id = ""
		}
		trees[i] = id
	}
	return trees, nil
}

// writeTree writes the folder of item, its Path in its Commit in mirror, or
// the whole commit with no Path, into the new folder dir, as its root. Each
// error removes dir. The caller holds lockSource of the source of mirror.
func (s *servo) writeTree(ctx context.Context, mirror string, item protocol.Extension, dir string) error {
	path := ""
	if item.Path != nil {
		path = *item.Path
	}
	if slices.ContainsFunc(strings.Split(path, "/"), dotGit) {
		return fmt.Errorf("the tree holds .git at %s", shortName(path))
	}
	trees, err := s.folderTrees(ctx, mirror, path, item.Commit)
	if err != nil {
		return err
	}
	if trees[0] == "" {
		return fmt.Errorf("the commit has no folder %s", shortName(path))
	}
	if err = os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		return fmt.Errorf("make the folder of the tree %s: %w", dir, err)
	}
	if err = os.Mkdir(dir, 0o700); err != nil {
		return fmt.Errorf("make the tree %s: %w", dir, err)
	}
	err = s.fillTree(ctx, mirror, trees[0], dir)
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
// eol and filters, and git 2.39 has no way to turn them off. The whole list
// passes listTree twice: with no sizes before a blob is fetched, as git
// reads each blob for its size, and with them before a file is written.
func (s *servo) fillTree(ctx context.Context, mirror, tree, dir string) error {
	var entries []treeEntry
	list := func(r io.Reader) error {
		var err error
		entries, err = listTree(r, s.treeEntries)
		return err
	}
	err := s.git.run(ctx, mirror, gitIO{read: list}, "ls-tree", "-r", "-t", "-z", "--end-of-options", tree)
	if err == nil {
		err = s.fetchBlobs(ctx, mirror, tree)
	}
	if err == nil {
		err = s.git.run(ctx, mirror, gitIO{read: list}, "ls-tree", "-r", "-t", "-z", "--long", "--end-of-options", tree)
	}
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open the tree %s: %w", dir, err)
	}
	defer root.Close()
	blobs, err := makeFolders(ctx, root, entries)
	if err != nil || len(blobs) == 0 {
		return err
	}
	var ids strings.Builder
	for _, b := range blobs {
		ids.WriteString(b.id + "\n")
	}
	write := func(r io.Reader) error { return writeBlobs(ctx, root, blobs, r) }
	return s.git.run(ctx, mirror, gitIO{in: strings.NewReader(ids.String()), read: write}, "cat-file", "--batch")
}

// fetchBlobs fetches the blobs of tree, the id of a tree, that mirror lacks,
// all in one fetch, and runs no fetch with none missing. The list of tree
// has passed the limits of listTree. The caller holds lockSource of the
// source of mirror.
func (s *servo) fetchBlobs(ctx context.Context, mirror, tree string) error {
	// With --missing=print, rev-list fetches nothing, gives each object once,
	// and gives a missing one as ?<id>. It passes over a submodule.
	out, err := s.git.output(ctx, mirror, "rev-list", "--objects", "--no-object-names", "--missing=print", "--end-of-options", tree)
	if err != nil {
		return err
	}
	var ids strings.Builder
	for line := range strings.Lines(out) {
		id, missing := strings.CutPrefix(strings.TrimSpace(line), "?")
		if !missing {
			continue
		}
		if !commitPattern.MatchString(id) {
			return fmt.Errorf("git rev-list gave the id %q", shortName(id))
		}
		ids.WriteString(id + "\n")
	}
	if ids.Len() == 0 {
		return nil
	}
	// The flags are the ones of the fetch that git itself runs for a missing
	// object. The negotiation must be noop: else git names the commits of the
	// mirror to the source, and a server with a bitmap of its pack, as the
	// ones of git hosts, takes their blobs for sent and leaves them out, so
	// the fetch fails with "did not send all necessary objects". No ref, tag
	// or submodule comes with the ids, whatever the person's config says.
	return s.git.run(ctx, mirror, gitIO{in: strings.NewReader(ids.String())},
		"-c", "fetch.negotiationAlgorithm=noop", "fetch", "--no-tags", "--no-write-fetch-head",
		"--recurse-submodules=no", "--filter=blob:none", "--stdin", "origin")
}

// treeEntry is an entry of a tree: its mode, its object and its path.
type treeEntry struct {
	mode, id, name string
}

// listTree reads r, the output of ls-tree -r -t -z, as it comes, and
// gives its entries in order, each checked as readEntry does. More than
// maxEntries entries, more than maxTreeBytes in all of its blobs, which only
// a list with --long shows, more than maxTreeNames in all of its paths, and
// a folder that git takes for a repository, are errors at once.
func listTree(r io.Reader, maxEntries int) ([]treeEntry, error) {
	br := bufio.NewReaderSize(r, maxEntry)
	dirs := map[string]bool{".": true}
	marks := map[string]uint8{}
	var entries []treeEntry
	var size int64
	names := 0
	for {
		line, err := br.ReadSlice(0)
		switch {
		case errors.Is(err, io.EOF) && len(line) == 0:
			return entries, nil
		case errors.Is(err, bufio.ErrBufferFull):
			return nil, fmt.Errorf("an entry of the tree is longer than %d bytes", maxEntry)
		case err != nil:
			return nil, fmt.Errorf("read the list of the tree: %w", err)
		case len(entries) == maxEntries:
			return nil, fmt.Errorf("the tree has more than %d entries", maxEntries)
		}
		e, n, err := readEntry(string(line[:len(line)-1]), dirs)
		if err != nil {
			return nil, err
		}
		if n > maxTreeBytes-size {
			return nil, errors.New("the tree has more than 1 GiB of files")
		}
		if names += len(e.name); names > maxTreeNames {
			return nil, errors.New("the tree has more than 16 MiB of names")
		}
		if dir, ok := repoAt(marks, e); ok {
			return nil, fmt.Errorf("the tree holds a git repository at %s", shortName(dir))
		}
		size += n
		entries = append(entries, e)
	}
}

// readEntry reads line, an entry of ls-tree -r -t -z, and gives it and the
// size of its blob, 0 for a folder and in a list with no --long. The entry
// holds copies of its parts, not line. A folder goes into dirs, the folders
// of the entries before it. An entry goes only into a folder of dirs, never
// through a link. A path past maxPath or maxDepth, a name out of the tree, a
// .git in it and an entry of another mode are errors.
func readEntry(line string, dirs map[string]bool) (treeEntry, int64, error) {
	meta, name, ok := strings.Cut(line, "\t")
	f := strings.Fields(meta)
	if !ok || len(f) != 3 && len(f) != 4 {
		return treeEntry{}, 0, fmt.Errorf("read the entry %q of the tree", shortName(line))
	}
	e := treeEntry{mode: strings.Clone(f[0]), id: strings.Clone(f[2]), name: strings.Clone(filepath.Clean(name))}
	switch {
	case len(e.name) > maxPath:
		return treeEntry{}, 0, fmt.Errorf("the tree has a path longer than %d bytes", maxPath)
	case strings.Count(e.name, "/") >= maxDepth:
		return treeEntry{}, 0, fmt.Errorf("the tree has a path deeper than %d folders", maxDepth)
	case !filepath.IsLocal(e.name):
		return treeEntry{}, 0, fmt.Errorf("the name %s leaves the tree", shortName(name))
	case slices.ContainsFunc(strings.Split(e.name, "/"), dotGit):
		return treeEntry{}, 0, fmt.Errorf("the tree holds .git at %s", shortName(e.name))
	case !dirs[filepath.Dir(e.name)]:
		return treeEntry{}, 0, fmt.Errorf("%s is in no folder of the tree", shortName(e.name))
	}
	switch e.mode {
	case modeFolder:
		dirs[e.name] = true
	case modeSubmodule:
		// an empty folder, as git archive writes it
	case modeFile, modeExec, modeLink:
		if len(f) == 3 {
			return e, 0, nil
		}
		size, err := strconv.ParseInt(f[3], 10, 64)
		if err != nil || size < 0 {
			return treeEntry{}, 0, fmt.Errorf("read the entry %q of the tree", shortName(line))
		}
		return e, size, nil
	default:
		return treeEntry{}, 0, fmt.Errorf("%s is no file, folder or link", shortName(e.name))
	}
	return e, 0, nil
}

// repoAt adds e to marks, the names of each folder that make it a repository
// to git, and gives the folder of e and whether git takes it for one now.
func repoAt(marks map[string]uint8, e treeEntry) (string, bool) {
	var mark uint8
	base := hfsName(filepath.Base(e.name))
	switch {
	case strings.EqualFold(base, "HEAD"):
		if e.mode == modeFolder || e.mode == modeSubmodule {
			return "", false
		}
		mark = markHead
	case strings.EqualFold(base, "objects"):
		mark = markObjects
	case strings.EqualFold(base, "refs"):
		mark = markRefs
	case strings.EqualFold(base, "commondir"):
		mark = markCommondir
	default:
		return "", false
	}
	dir := filepath.Dir(e.name)
	marks[dir] |= mark
	m := marks[dir]
	return dir, m&markHead != 0 && (m&markCommondir != 0 || m&(markObjects|markRefs) == markObjects|markRefs)
}

// makeFolders makes in root each folder of entries, 0700, and a submodule
// as an empty folder, as git archive does, and gives the files and the
// links of entries in order. The end of ctx ends it, with its cause.
func makeFolders(ctx context.Context, root *os.Root, entries []treeEntry) ([]treeEntry, error) {
	var blobs []treeEntry
	for _, e := range entries {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("write the tree: %w", context.Cause(ctx))
		}
		switch e.mode {
		case modeFolder, modeSubmodule:
			if err := root.Mkdir(e.name, 0o700); err != nil {
				return nil, fmt.Errorf("write %s: %w", shortName(e.name), err)
			}
		default:
			blobs = append(blobs, e)
		}
	}
	return blobs, nil
}

// writeBlobs writes blobs into root from r, the output of cat-file --batch
// for their ids in order: a file 0600, or 0700 when its mode is executable,
// and a symbolic link whose target stays in root. The end of ctx ends the
// check of the links.
func writeBlobs(ctx context.Context, root *os.Root, blobs []treeEntry, r io.Reader) error {
	br := bufio.NewReader(r)
	var links []string
	for _, b := range blobs {
		size, err := blobSize(br, b)
		if err != nil {
			return err
		}
		switch {
		case b.mode == modeLink && size > maxLink:
			return fmt.Errorf("the link %s is longer than %d bytes", shortName(b.name), maxLink)
		case b.mode == modeLink:
			target := make([]byte, size)
			if _, err = io.ReadFull(br, target); err == nil && !linkStays(b.name, string(target)) {
				return fmt.Errorf("the link %s leaves the tree", shortName(b.name))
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
			return fmt.Errorf("write %s: %w", shortName(b.name), err)
		}
		if c, err := br.ReadByte(); err != nil || c != '\n' {
			return fmt.Errorf("read the blob of %s: no newline after it", shortName(b.name))
		}
	}
	return checkLinks(ctx, root, links)
}

// blobSize reads the line of cat-file --batch before the blob of b, and
// gives the size of the blob.
func blobSize(br *bufio.Reader, b treeEntry) (int64, error) {
	line, err := br.ReadString('\n')
	if err != nil {
		return 0, fmt.Errorf("read the blob of %s: %w", shortName(b.name), err)
	}
	f := strings.Fields(line)
	if len(f) == 3 && f[0] == b.id && f[1] == "blob" {
		if size, err := strconv.ParseInt(f[2], 10, 64); err == nil && size >= 0 {
			return size, nil
		}
	}
	return 0, fmt.Errorf("read the blob of %s: git gave %q", shortName(b.name), shortName(strings.TrimSpace(line)))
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

// dotGit reports whether part is .git to the file system of a Mac: in any
// case, and with no code point that HFS+ drops.
func dotGit(part string) bool {
	return strings.EqualFold(hfsName(part), ".git")
}

// hfsName gives part with no code point that HFS+ drops, as is_hfs_dotgit of
// git lists them.
func hfsName(part string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= '\u200c' && r <= '\u200f', r >= '\u202a' && r <= '\u202e', r >= '\u206a' && r <= '\u206f', r == '\ufeff':
			return -1
		}
		return r
	}, part)
}

// shortName gives name for an error: its first maxQuote characters, and …
// when it has more.
func shortName(name string) string {
	n := 0
	for i := range name {
		if n == maxQuote {
			return name[:i] + "…"
		}
		n++
	}
	return name
}

// checkLinks gives an error for each of links that leaves root as the kernel
// resolves it, now that each target is in place: os.Root refuses such a path.
// A link to nothing is no error. The end of ctx or treeTimeLimit ends it,
// with its cause.
func checkLinks(ctx context.Context, root *os.Root, links []string) error {
	ctx, cancel := limitTree(ctx)
	defer cancel()
	for _, l := range links {
		if ctx.Err() != nil {
			return fmt.Errorf("check the links of the tree: %w", context.Cause(ctx))
		}
		if _, err := root.Stat(l); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("the link %s leaves the tree", shortName(l))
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
