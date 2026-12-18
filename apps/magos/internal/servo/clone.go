package servo

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"uuid"
)

// tempPrefix starts the name of a clone that has not ended, in repos or in
// extensions/sources.
const tempPrefix = ".clone-"

// folderName is the form of a connector, which names a folder of repos.
var folderName = regexp.MustCompile(`^[a-z0-9-]{1,40}$`)

// cloneDir gives the clone of the repository of the connector, in
// <Dir>/repos/<connector>/<repository>. A folder there that holds .git is the
// clone, as it is. Else git clones address into a new folder of repos, and
// the clone moves there. The end of ctx ends git.
func (s *servo) cloneDir(ctx context.Context, connector, repository, address string) (string, error) {
	if !folderName.MatchString(connector) {
		return "", fmt.Errorf("the connector %q is no folder name", connector)
	}
	for p := range strings.SplitSeq(repository, "/") {
		if p == "" || p == "." || p == ".." || strings.EqualFold(p, ".git") {
			return "", fmt.Errorf("the repository %q is no path of folders", repository)
		}
	}
	repos := filepath.Join(s.cfg.Dir, "repos")
	root, err := os.OpenRoot(repos)
	if err != nil {
		return "", fmt.Errorf("open the folder of the clones: %w", err)
	}
	defer root.Close()
	rel := connector + "/" + repository
	dir := filepath.Join(repos, filepath.FromSlash(rel))
	ok, err := cloned(root, rel, dir)
	if ok || err != nil {
		return dir, err
	}

	s.usePath()
	temp := tempPrefix + uuid.NewV7().String()
	// Nothing is left to remove after the move. A folder that stays goes at
	// the next start of the Servo.
	defer func() {
		if rerr := root.RemoveAll(temp); rerr != nil {
			log.Printf("[WARN] remove the clone %s: %v", temp, rerr)
		}
	}()
	env := append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_ALLOW_PROTOCOL="+s.gitProtocols)
	_, stderr, err := runCommand(ctx, repos, []string{"git", "clone", "--quiet", "--", address, temp}, env)
	switch {
	case ctx.Err() != nil:
		return "", fmt.Errorf("clone %s: %w", repository, ctx.Err())
	case errors.Is(err, exec.ErrNotFound):
		return "", errors.New("git is not on the PATH of the login shell")
	case err != nil:
		return "", errors.New(cmp.Or(lastLine(stderr), err.Error()))
	}
	err = root.MkdirAll(path.Dir(rel), 0o700)
	if err != nil {
		return "", fmt.Errorf("make the folder of the clone of %s: %w", repository, err)
	}
	err = root.Rename(temp, rel)
	if err != nil {
		// The clone of another session of the repository came first.
		if ok, _ := cloned(root, rel, dir); ok {
			return dir, nil
		}
		return "", fmt.Errorf("move the clone of %s: %w", repository, err)
	}
	return dir, nil
}

// cloned reports whether rel of root, the folder dir, holds .git. A folder
// there with no .git is an error: the Servo clones into no folder that it
// did not make, and it may hold the clones of other repositories. No part
// of rel is a link: a repository can commit a link to the clone of another
// repository, which its grant does not cover. The folders come before .git:
// a clone moves in whole, so a folder that a clone of another session moves
// in between the checks holds .git.
func cloned(root *os.Root, rel, dir string) (bool, error) {
	at := ""
	for p := range strings.SplitSeq(rel, "/") {
		at = path.Join(at, p)
		info, err := root.Lstat(at)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return false, nil
		case err != nil:
			return false, fmt.Errorf("check the clone %s: %w", dir, err)
		case info.Mode()&fs.ModeSymlink != 0:
			return false, fmt.Errorf("the folder %s is a link", filepath.Join(root.Name(), filepath.FromSlash(at)))
		}
	}
	_, err := root.Stat(rel + "/.git")
	if errors.Is(err, fs.ErrNotExist) {
		return false, fmt.Errorf("the folder %s is not a clone", dir)
	}
	if err != nil {
		return false, fmt.Errorf("check the clone %s: %w", dir, err)
	}
	return true, nil
}
