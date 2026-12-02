#!/bin/sh
# The SessionStart hook of Claude Code, in .claude/settings.json: it runs
# skills.sh --if-changed. It takes skills.sh from origin/main, not from the
# branch: a branch that moves a pin installs nothing before its merge, and
# worktrees on other branches do not install other pins in turn. The lock
# makes a second session wait for the install of the first.
set -eu
[ "$(uname -s)" = Darwin ] || exit 0
script="$(mktemp)"
trap 'rm -f "$script"' EXIT
git -C "$(dirname "$0")" show origin/main:apps/mac/skills.sh >"$script"
lockf "${TMPDIR:-/tmp}/magos-mac-skills.lock" sh "$script" --if-changed
