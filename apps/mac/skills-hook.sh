#!/bin/sh
# skills-hook.sh [DIRECTORY]: runs skills.sh --if-changed in the checkout of
# DIRECTORY, by default the one of this file, when that checkout is of this
# repository: the main one or one of its worktrees. The hooks of Claude Code
# in .claude/settings.json run it with the folder of the session at its
# start, with the new folder after each change of it and after EnterWorktree,
# and with the folder of each subagent at its start, so that a worktree made
# in a session gets its links too. With Codex only, run it by hand.
# It takes skills.sh from the local origin/main, not from the branch: a branch
# that moves a pin installs nothing before its merge, and worktrees on other
# branches do not install other pins in turn.
set -eu
[ "$(uname -s)" = Darwin ] || exit 0
here="$(cd "$(dirname "$0")" && pwd)"
target="${1:-$here}"
common="$(git -C "$here" rev-parse --path-format=absolute --git-common-dir)"
[ "$(git -C "$target" rev-parse --path-format=absolute --git-common-dir 2>/dev/null || true)" = "$common" ] || exit 0
# A folder inside .git is of this repository, but in no checkout.
[ "$(git -C "$target" rev-parse --is-inside-work-tree)" = true ] || exit 0
cd "$target"
# The commit of the remote-tracking ref, by the one lookup that takes no other
# ref: a short or a full name also finds a tag or a branch of that name, as a
# fetch from a fork can bring.
main="$(git show-ref --verify --hash refs/remotes/origin/main 2>/dev/null)" || {
  echo "skills-hook.sh needs origin/main: run git fetch origin" >&2
  exit 1
}
# Before skills.sh is on origin/main, there is nothing to install.
git cat-file -e "$main:apps/mac/skills.sh" 2>/dev/null || exit 0
script="$(mktemp)"
trap 'rm -f "$script"' EXIT
git show "$main:apps/mac/skills.sh" >"$script"
# Its output goes to stderr: the stdout of the hook goes into the session.
sh "$script" --if-changed >&2
