package main

import (
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"syscall"
)

// refusal is why a role does not take a data folder, and the next step.
type refusal struct{ problem, next string }

// privateFolder checks the data folder dir, as MkdirAll left it, and gives
// its path with no symbolic link, which the role then uses: a link that the
// check did not read cannot point to another folder later. The folder must
// belong to the user uid, and no other user may open it. Each folder above it
// must belong to that user or to root, and no other user may write it. The
// sticky bit, as on /tmp, does not help: it stops a user from replacing the
// entry of another, not from adding a file, and a harness reads files in the
// folders above its own, as the .mcp.json whose servers Claude Code starts.
// ponytail: mode bits only; an ACL that lets another user write a folder is
// not read. Read the ACL when Magos runs in folders that others manage.
func privateFolder(dir string, uid int) (string, *refusal) {
	path, err := filepath.Abs(dir)
	if err == nil {
		path, err = filepath.EvalSymlinks(path)
	}
	if err != nil {
		return "", &refusal{fmt.Sprintf("Magos cannot check the folder %s: %v", dir, err), "Give another --data."}
	}
	for p := path; ; p = filepath.Dir(p) {
		info, err := os.Lstat(p)
		if err != nil {
			return "", &refusal{fmt.Sprintf("Magos cannot check the folder %s: %v", p, err), "Give another --data."}
		}
		owner, mode := int(info.Sys().(*syscall.Stat_t).Uid), info.Mode()
		var problem string
		switch {
		case p == path && owner != uid:
			problem = fmt.Sprintf("The folder %s belongs to the user %s, who can read and change the data of Magos", p, userName(owner))
		case p == path && mode.Perm()&0o022 != 0:
			// Others could put a file or a link in it, and chmod keeps them.
			problem = fmt.Sprintf("Other users can write the folder %s (mode %#o)", p, mode.Perm())
		case p == path && mode.Perm()&0o077 != 0:
			return "", &refusal{
				fmt.Sprintf("Other users can open the folder %s (mode %#o)", p, mode.Perm()),
				fmt.Sprintf("Run chmod 700 %q, or give another --data.", p),
			}
		case p != path && owner != uid && owner != 0:
			problem = fmt.Sprintf("The folder %s belongs to the user %s, who can replace the folder %s in it", p, userName(owner), path)
		case p != path && mode.Perm()&0o022 != 0:
			problem = fmt.Sprintf("Other users can write the folder %s, so they can replace the folder %s or put files above it", p, path)
		}
		if problem != "" {
			return "", &refusal{problem, "Give another --data, in a folder of your own."}
		}
		if p == filepath.Dir(p) {
			return path, nil
		}
	}
}

// userName gives the login of the user uid, or the number when there is none.
func userName(uid int) string {
	id := strconv.Itoa(uid)
	if u, err := user.LookupId(id); err == nil {
		return u.Username
	}
	return id
}
