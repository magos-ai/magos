#!/usr/bin/env bash
# The test of make signoff (ADR 0014): it posts signoff/mac only after a check
# of a clean HEAD that did not move, and make -n posts nothing. It runs the
# Makefile in a fixture repository, with stubs for uname, gh and the check, so
# it runs off a Mac too.
# Run it from the root of the repository: bash signoff-test.sh
set -euo pipefail
# The fixture repository below must not reach the repository that runs the test.
# shellcheck disable=SC2046
unset $(git rev-parse --local-env-vars)

makefile="$(cd "$(dirname "$0")" && pwd)/Makefile"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

fail() {
	echo "FAIL: $*" >&2
	exit 1
}

mkdir -p "$tmp/bin" "$tmp/repo"
printf '#!/bin/sh\necho Darwin\n' >"$tmp/bin/uname"
printf '#!/bin/sh\necho "$*" >>"%s/gh.log"\n' "$tmp" >"$tmp/bin/gh"
# The stub of $(MAKE) check. It runs $CHECK_DOES, as a commit during the check.
# shellcheck disable=SC2016
printf '#!/bin/sh\necho check >>"%s/check.log"\neval "${CHECK_DOES:-}"\n' "$tmp" >"$tmp/bin/make-stub"
chmod +x "$tmp/bin/"*
export PATH="$tmp/bin:$PATH" GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t
cd "$tmp/repo"
git init -q
git commit -q --allow-empty -m first

# signoff [make flags]: runs the target, and prints its status and the logs.
signoff() {
	rm -f "$tmp/gh.log" "$tmp/check.log"
	status=0
	make -s "$@" -f "$makefile" signoff MAKE=make-stub >/dev/null 2>&1 || status=$?
	echo "$status $(cat "$tmp/check.log" 2>/dev/null) $(cat "$tmp/gh.log" 2>/dev/null)"
}

[ "$(signoff)" = "0 check signoff mac" ] || fail "a clean HEAD: $(signoff)"
touch new
[ "$(signoff)" = "2  " ] || fail "a tree with changes: the check or gh ran"
rm new
[ "$(signoff -n)" = "0 check " ] || fail "make -n ran gh"
[ "$(CHECK_DOES='git commit -q --allow-empty -m moved' signoff)" = "2 check " ] ||
	fail "a HEAD that moved during the check: gh ran"
echo "ok: make signoff"
