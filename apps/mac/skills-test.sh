#!/usr/bin/env bash
# The test of apps/mac/skills.sh and apps/mac/skills-hook.sh: it runs them in a
# temporary home, with a fake Xcode and a curl that serves fake GitHub archives.
# Run it from the root of the repository: bash apps/mac/skills-test.sh
set -euo pipefail
# The fixture repository below must not reach the repository that runs the test.
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE

script="$(cd "$(dirname "$0")" && pwd)/skills.sh"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
names="swiftui-specialist swiftui-whats-new-27 xctrace swiftui-expert-skill swift-concurrency apple-design"

fail() {
	echo "FAIL: $*" >&2
	exit 1
}

mkdir -p "$tmp/bin"
resources="$tmp/Xcode.app/Contents/PlugIns/IDEIntelligenceChat.framework/Versions/A/Resources"
mkdir -p "$resources"
for name in swiftui-specialist swiftui-whats-new-27 xctrace; do
	echo "new $name" >"$resources/$name.idechatprompttemplate"
	echo "ref" >"$resources/$name-ref-x.md.packaged"
done
echo 27A1 >"$tmp/Xcode.app/Contents/version.plist"
printf '#!/bin/sh\necho "%s/Xcode.app/Contents/Developer"\n' "$tmp" >"$tmp/bin/xcode-select"

# curl -fsSL -o FILE URL: an archive of github.com/OWNER/REPO/archive/SHA.tar.gz,
# with a SKILL.md at its root and in each folder that the script names. A
# URL that contains $SKILLS_TEST_FAIL fails as a 404 does.
cat >"$tmp/bin/curl" <<'EOF'
#!/bin/sh
out=$3 url=$4
repo=${url#https://github.com/*/}
repo=${repo%%/*}
sha=${url##*/}
sha=${sha%.tar.gz}
if [ -n "${SKILLS_TEST_FAIL:-}" ]; then
	case "$url" in *"$SKILLS_TEST_FAIL"*) exit 22 ;; esac
fi
top="$(dirname "$out")/src/$repo-$sha"
for dir in . skills/swiftui-expert-skill skills/swift-concurrency; do
	mkdir -p "$top/$dir"
	echo "new $repo" >"$top/$dir/SKILL.md"
done
tar -czf "$out" -C "$top/.." "$repo-$sha"
EOF
chmod +x "$tmp/bin/xcode-select" "$tmp/bin/curl"

# A repository whose origin/main has the script, on a branch whose script fails.
repo="$tmp/repo"
mkdir -p "$repo/apps/mac"
cp "$script" "$(dirname "$script")/skills-hook.sh" "$repo/apps/mac/"
git -C "$repo" init -q
git -C "$repo" add .
git -C "$repo" -c user.name=test -c user.email=test@example.com -c commit.gpgsign=false -c core.hooksPath=/dev/null commit -qm main
git -C "$repo" update-ref refs/remotes/origin/main HEAD
echo 'exit 3' >"$repo/apps/mac/skills.sh"

# run HOME_NAME [ARGUMENT]: runs the script in $tmp/HOME_NAME, with the fakes
# first on PATH.
run() {
	HOME="$tmp/$1" PATH="$tmp/bin:$PATH" sh "$script" "${@:2}" >/dev/null
}

# run_hook HOME_NAME: runs the hook of $repo in $tmp/HOME_NAME.
run_hook() {
	HOME="$tmp/$1" PATH="$tmp/bin:$PATH" TMPDIR="$tmp" sh "$repo/apps/mac/skills-hook.sh" >/dev/null
}

case_install() {
	local home="$tmp/install"
	mkdir -p "$home/.claude/skills/xctrace"
	echo old >"$home/.claude/skills/xctrace/SKILL.md"
	run install || fail "install: the script failed"
	for name in $names; do
		[ -L "$home/.claude/skills/$name" ] || fail "install: no link for $name"
		grep -q '^new ' "$home/.claude/skills/$name/SKILL.md" || fail "install: $name has no new SKILL.md"
	done
	for name in swiftui-specialist swiftui-whats-new-27 xctrace; do
		[ -f "$home/.agents/skills/$name/references/x.md" ] || fail "install: $name has no references/x.md"
	done
}

# After case_install: --if-changed installs again only after an Xcode update, a
# change of the script, or when a skill is missing.
case_if_changed() {
	local marker="$tmp/install/.agents/skills/apple-design/marker"
	touch "$marker"
	run install --if-changed || fail "if-changed: the script failed"
	[ -f "$marker" ] || fail "if-changed: it installed again with no change"
	echo 27B1 >"$tmp/Xcode.app/Contents/version.plist"
	run install --if-changed || fail "if-changed: the script failed after the Xcode update"
	[ ! -f "$marker" ] || fail "if-changed: it did not install again after the Xcode update"
	rm "$tmp/install/.claude/skills/xctrace"
	run install --if-changed || fail "if-changed: the script failed with a skill missing"
	[ -L "$tmp/install/.claude/skills/xctrace" ] || fail "if-changed: it did not install a missing skill"
	touch "$marker"
	{ cat "$script"; echo "# changed"; } >"$tmp/changed.sh"
	HOME="$tmp/install" PATH="$tmp/bin:$PATH" sh "$tmp/changed.sh" --if-changed >/dev/null || fail "if-changed: the changed script failed"
	[ ! -f "$marker" ] || fail "if-changed: it did not install again after a change of the script"
}

# Before skills.sh is on origin/main, the hook installs nothing and succeeds.
case_hook_before_merge() {
	git -C "$repo" update-ref -d refs/remotes/origin/main
	run_hook before || fail "hook before merge: the hook failed"
	[ ! -e "$tmp/before/.claude/skills" ] || fail "hook before merge: it installed skills"
	git -C "$repo" update-ref refs/remotes/origin/main HEAD
}

# The hook runs the script of origin/main: the script of the branch exits 3.
# Two sessions that start at the same time both succeed, with no nested copy.
case_hook() {
	run_hook hook & local first=$!
	run_hook hook || fail "hook: the second run failed"
	wait "$first" || fail "hook: the first run failed"
	for name in $names; do
		[ -L "$tmp/hook/.claude/skills/$name" ] || fail "hook: no link for $name"
		[ ! -e "$tmp/hook/.agents/skills/$name/$name" ] || fail "hook: a nested copy of $name"
	done
}

case_failed_download_keeps_the_skill() {
	local home="$tmp/failed"
	mkdir -p "$home/.agents/skills/apple-design"
	echo old >"$home/.agents/skills/apple-design/SKILL.md"
	echo old >"$home/.agents/skills/.magos-mac-skills"
	if SKILLS_TEST_FAIL=dickwu run failed; then fail "failed download: the script succeeded"; fi
	grep -qx old "$home/.agents/skills/apple-design/SKILL.md" || fail "failed download: the installed skill is gone"
	grep -qx old "$home/.agents/skills/.magos-mac-skills" || fail "failed download: the stamp changed"
}

case_install
case_if_changed
case_hook_before_merge
case_hook
case_failed_download_keeps_the_skill
echo "ok: apps/mac/skills.sh and apps/mac/skills-hook.sh"
