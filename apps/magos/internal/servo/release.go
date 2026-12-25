package servo

import (
	"cmp"
	"context"
	"regexp"
	"slices"
	"strings"
)

// releaseTag is the form of the name of a release: v or none, then numbers
// joined by dots, none with a leading zero, and nothing after them.
var releaseTag = regexp.MustCompile(`^v?(0|[1-9]\d*)(\.(0|[1-9]\d*))*$`)

// releaseNumbers gives the numbers of the name of a release, as text, and
// false for a tag that names no release, as v1.9.0-rc1 or nightly.
func releaseNumbers(tag string) ([]string, bool) {
	if !releaseTag.MatchString(tag) {
		return nil, false
	}
	return strings.Split(strings.TrimPrefix(tag, "v"), "."), true
}

// compareTags orders two names of releases by their numbers, each as a
// number of any length: a tag of a source may hold one past an int. With
// the same numbers, more of them win; then the name decides.
func compareTags(a, b string) int {
	na, _ := releaseNumbers(a)
	nb, _ := releaseNumbers(b)
	for i := range min(len(na), len(nb)) {
		if c := cmp.Or(cmp.Compare(len(na[i]), len(nb[i])), strings.Compare(na[i], nb[i])); c != 0 {
			return c
		}
	}
	return cmp.Or(cmp.Compare(len(na), len(nb)), strings.Compare(a, b))
}

// lastRelease gives the greatest release tag of mirror that names a commit
// whose tree holds a plugin or a skill at the folder path, the root for "",
// or "" for none. Each run of git reads every tag. git's own order of
// versions puts v1.9.0-rc1 and v1.9.0 above 1.10.0.
func (s *servo) lastRelease(ctx context.Context, mirror, path string) (string, error) {
	out, err := s.git.output(ctx, mirror, "for-each-ref", "--format=%(refname:strip=2)", "refs/tags")
	if err != nil {
		return "", err
	}
	var tags []string
	for tag := range strings.Lines(out) {
		tag = strings.TrimSpace(tag)
		if _, ok := releaseNumbers(tag); ok {
			tags = append(tags, tag)
		}
	}
	if len(tags) == 0 {
		return "", nil
	}
	slices.SortFunc(tags, func(a, b string) int { return compareTags(b, a) })
	commits := make([]string, len(tags))
	for i, tag := range tags {
		commits[i] = "refs/tags/" + tag + "^{commit}"
	}
	// A plugin has its manifest in a folder of its own. Each file is looked
	// for in its folder alone: a list that goes into folders has no end for a
	// tree of a hostile source.
	manifestDir, manifest, _ := strings.Cut(manifestFile, "/")
	first := len(tags)
	for _, item := range []struct{ dir, file string }{{path, skillFile}, {strings.TrimPrefix(path+"/"+manifestDir, "/"), manifest}} {
		trees, err := s.folderTrees(ctx, mirror, item.dir, commits...)
		if err != nil {
			return "", err
		}
		has, err := s.treesWith(ctx, mirror, item.file, trees)
		if err != nil {
			return "", err
		}
		if i := slices.IndexFunc(trees, func(tree string) bool { return has[tree] }); i >= 0 {
			first = min(first, i)
		}
	}
	if first == len(tags) {
		return "", nil
	}
	return tags[first], nil
}

// treesWith gives the ones of trees, ids of trees in mirror or "", that hold
// a file or a link of the name file at their root. One diff-tree reads them
// all, each against the empty tree: it reads no blob, which the mirror can
// lack.
func (s *servo) treesWith(ctx context.Context, mirror, file string, trees []string) (map[string]bool, error) {
	var in, out strings.Builder
	for _, tree := range trees {
		switch len(tree) {
		case len(emptyTree):
			in.WriteString(emptyTree + " " + tree + "\n")
		case len(emptyTree256):
			in.WriteString(emptyTree256 + " " + tree + "\n")
		}
	}
	err := s.git.run(ctx, mirror, gitIO{in: strings.NewReader(in.String()), out: &out}, "diff-tree", "--stdin", "--raw", "--", file)
	if err != nil {
		return nil, err
	}
	// The answer for each line of in is that line, and then the entry of the
	// name, if any: ":000000 <mode> <no id> <id> A\t<name>".
	has := map[string]bool{}
	tree := ""
	for line := range strings.Lines(out.String()) {
		f := strings.Fields(line)
		switch {
		case len(f) == 2:
			tree = f[1]
		case len(f) > 2 && f[1] != modeFolder && f[1] != modeSubmodule:
			has[tree] = true
		}
	}
	return has, nil
}

// refName gives the full name of ref in mirror when it is a branch or a
// tag, and "" for a commit id, a detached HEAD or any other ref, as one of a
// pull request that a mirror brings.
func (s *servo) refName(ctx context.Context, mirror, ref string) (string, error) {
	name, err := s.git.output(ctx, mirror, "rev-parse", "--verify", "--symbolic-full-name", "--end-of-options", ref)
	if err != nil || strings.HasPrefix(name, "refs/heads/") || strings.HasPrefix(name, "refs/tags/") {
		return name, err
	}
	return "", nil
}

// isAhead reports whether commit comes after from: from is its ancestor and
// differs from it. merge-base --is-ancestor answers by its exit code, which a
// gitError does not hold.
func (s *servo) isAhead(ctx context.Context, mirror, commit, from string) (bool, error) {
	if commit == from {
		return false, nil
	}
	n, err := s.git.output(ctx, mirror, "rev-list", "--count", commit+".."+from)
	return n == "0", err
}
