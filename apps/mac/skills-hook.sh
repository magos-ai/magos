#!/bin/sh
# The SessionStart hook of Claude Code, in .claude/settings.json: it runs
# skills.sh --if-changed. It takes skills.sh from the local origin/main, not
# from the branch: a branch that moves a pin installs nothing before its
# merge, and worktrees on other branches do not install other pins in turn.
set -eu
[ "$(uname -s)" = Darwin ] || exit 0
cd "$(dirname "$0")"
git rev-parse -q --verify origin/main >/dev/null || {
  echo "skills-hook.sh needs origin/main: run git fetch origin" >&2
  exit 1
}
# Before skills.sh is on origin/main, there is nothing to install.
git cat-file -e origin/main:apps/mac/skills.sh 2>/dev/null || exit 0
script="$(mktemp)"
trap 'rm -f "$script"' EXIT
git show origin/main:apps/mac/skills.sh >"$script"
# Its output goes to stderr: the stdout of the hook goes into the session.
sh "$script" --if-changed >&2
