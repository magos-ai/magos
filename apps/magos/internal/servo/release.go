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
// or "" for none. One cat-file reads every tag. git's own order of versions
// puts v1.9.0-rc1 and v1.9.0 above 1.10.0.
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
	folder := ":"
	if path != "" {
		folder = ":" + path + "/"
	}
	var in, answer strings.Builder
	for _, tag := range tags {
		for _, file := range []string{manifestFile, skillFile} {
			in.WriteString("refs/tags/" + tag + "^{commit}" + folder + file + "\n")
		}
	}
	// Each line of the answer is the type of the object, or "<object>
	// missing" for a tag of no commit or a commit with no such file.
	err = s.git.run(ctx, mirror, gitIO{in: strings.NewReader(in.String()), out: &answer},
		"cat-file", "--batch-check=%(objecttype)")
	if err != nil {
		return "", err
	}
	for i, line := range strings.Split(answer.String(), "\n") {
		if i < 2*len(tags) && line == "blob" {
			return tags[i/2], nil
		}
	}
	return "", nil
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
