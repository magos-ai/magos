#!/usr/bin/env bash
# The test of apps/mac/skills.sh and apps/mac/skills-hook.sh: it runs them in a
# temporary home and a fixture repository, with a fake Xcode and a curl that
# serves fake GitHub archives.
# Run it from the root of the repository: bash apps/mac/skills-test.sh
set -euo pipefail
# The fixture repository below must not reach the repository that runs the test.
# shellcheck disable=SC2046
unset $(git rev-parse --local-env-vars)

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
# xcode-select -p: the fake Xcode, or $SKILLS_TEST_DEVELOPER.
# shellcheck disable=SC2016
printf '#!/bin/sh\necho "${SKILLS_TEST_DEVELOPER:-%s/Xcode.app/Contents/Developer}"\n' "$tmp" >"$tmp/bin/xcode-select"

# curl ... -o FILE URL: an archive of github.com/OWNER/REPO/archive/SHA.tar.gz,
# with a SKILL.md at its root and in each folder that the script names. A
# URL that contains $SKILLS_TEST_FAIL fails as a 404 does.
cat >"$tmp/bin/curl" <<'EOF'
#!/bin/sh
while [ $# -gt 1 ]; do
	[ "$1" = -o ] && out=$2
	shift
done
url=$1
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
# Its Swift folders are apps/mac, packages/p, apps/ios, tool and, not committed,
# packages/q; apps/magos and apps/mac/Sources are not ones.
repo="$tmp/repo"
mkdir -p "$repo/apps/mac/Sources" "$repo/packages/p" "$repo/apps/ios/App.xcodeproj" "$repo/apps/magos" "$repo/tool"
cp "$script" "$(dirname "$script")/skills-hook.sh" "$repo/apps/mac/"
# Its .gitignore has no rule for the links, as on a branch from before them.
cp "$(dirname "$script")/../../.gitignore" "$repo/"
touch "$repo/apps/mac/Package.swift" "$repo/packages/p/Package.swift" "$repo/apps/ios/App.xcodeproj/project.pbxproj" \
	"$repo/tool/Package.swift" "$repo/apps/mac/Sources/MyPackage.swift" "$repo/apps/magos/go.mod"
# Its first commit, HEAD~1, is a main from before the merge of skills.sh.
commit() {
	git -C "$repo" -c user.name=test -c user.email=test@example.com -c commit.gpgsign=false -c core.hooksPath=/dev/null commit -q "$@"
}
git -C "$repo" init -q
commit --allow-empty -m "before the merge"
git -C "$repo" add .
commit -m main
git -C "$repo" update-ref refs/remotes/origin/main HEAD
echo 'exit 3' >"$repo/apps/mac/skills.sh"
# A rule of the person's own, on a last line with no newline.
printf '*.own' >>"$repo/.git/info/exclude"
mkdir -p "$repo/packages/q"
touch "$repo/packages/q/Package.swift"
folders=".agents/skills apps/mac/.claude/skills packages/p/.claude/skills apps/ios/.claude/skills tool/.claude/skills packages/q/.claude/skills"

# run HOME_NAME [ARGUMENT]: runs the script in $repo with the home
# $tmp/HOME_NAME, with the fakes first on PATH.
run() {
	(cd "$repo" && HOME="$tmp/$1" PATH="$tmp/bin:$PATH" sh "$script" "${@:2}" >/dev/null)
}

# run_hook HOME_NAME [DIRECTORY]: runs the hook of $repo with the home
# $tmp/HOME_NAME.
run_hook() {
	HOME="$tmp/$1" PATH="$tmp/bin:$PATH" TMPDIR="$tmp" sh "$repo/apps/mac/skills-hook.sh" "${@:2}" >/dev/null 2> >(grep -v '^installed ' >&2)
}

# linked HOME_NAME CASE [CHECKOUT]: each folder of $folders in CHECKOUT, $repo
# when none is given, links each skill to the cache of $tmp/HOME_NAME, and no
# other folder has links.
linked() {
	local cache="$tmp/$1/.agents/magos-skills" checkout="${3:-$repo}"
	for folder in $folders; do
		for name in $names; do
			[ "$(readlink "$checkout/$folder/$name")" = "$cache/$name" ] || fail "$2: $folder/$name is not a link to the cache"
		done
	done
	[ ! -e "$checkout/.claude/skills" ] || fail "$2: links at the root for Claude Code"
	[ ! -e "$checkout/apps/magos/.claude" ] || fail "$2: links in a folder with no Swift"
	[ ! -e "$checkout/apps/mac/Sources/.claude" ] || fail "$2: links for a file whose name only ends in Package.swift"
	[ ! -e "$tmp/$1/.claude" ] && [ ! -e "$tmp/$1/.agents/skills" ] || fail "$2: links in the home"
	[ -z "$(git -C "$checkout" status --porcelain --untracked-files=all -- '*skills/*')" ] || fail "$2: git does not ignore the links"
}

case_install() {
	local cache="$tmp/install/.agents/magos-skills"
	mkdir -p "$repo/apps/mac/.claude/skills/xctrace"
	echo old >"$repo/apps/mac/.claude/skills/xctrace/SKILL.md"
	run install || fail "install: the script failed"
	linked install install
	for name in $names; do
		grep -q '^new ' "$cache/$name/SKILL.md" || fail "install: $name has no new SKILL.md"
	done
	for name in swiftui-specialist swiftui-whats-new-27 xctrace; do
		[ -f "$cache/$name/references/x.md" ] || fail "install: $name has no references/x.md"
	done
	grep -qxF '*.own' "$repo/.git/info/exclude" || fail "install: it broke the last rule of info/exclude"
	mkdir -p "$repo/docs/skills/xctrace"
	touch "$repo/docs/skills/xctrace/x"
	[ -n "$(git -C "$repo" status --porcelain -- docs)" ] || fail "install: git ignores a skills folder that is not a link"
	rm -r "$repo/docs"
}

# After case_install: --if-changed installs again only after an Xcode update, a
# change of the script, or when a skill is missing, and makes a missing link
# with no install. The update moves xctrace to another framework, as Xcode 27.3
# did.
case_if_changed() {
	local marker="$tmp/install/.agents/magos-skills/apple-design/marker"
	touch "$marker"
	run install --if-changed || fail "if-changed: the script failed"
	[ -f "$marker" ] || fail "if-changed: it installed again with no change"
	rm "$repo/packages/p/.claude/skills/xctrace"
	run install --if-changed || fail "if-changed: the script failed with a link missing"
	linked install "if-changed with a link missing"
	[ -f "$marker" ] || fail "if-changed: it installed again for a missing link"
	echo 27B1 >"$tmp/Xcode.app/Contents/version.plist"
	local moved="$tmp/Xcode.app/Contents/PlugIns/IDEPerformanceToolsSkill.framework/Versions/A/Resources"
	mkdir -p "$moved"
	rm "$resources"/xctrace*
	echo "new xctrace, moved" >"$moved/xctrace.idechatprompttemplate"
	echo "moved ref" >"$moved/xctrace-ref-x.md.packaged"
	run install --if-changed || fail "if-changed: the script failed after the Xcode update"
	grep -qx 'new xctrace, moved' "$tmp/install/.agents/magos-skills/xctrace/SKILL.md" || fail "if-changed: it did not install xctrace from its new framework"
	grep -qx 'moved ref' "$tmp/install/.agents/magos-skills/xctrace/references/x.md" || fail "if-changed: no reference of xctrace from its new framework"
	[ ! -f "$marker" ] || fail "if-changed: it did not install again after the Xcode update"
	rm -r "$tmp/install/.agents/magos-skills/xctrace"
	run install --if-changed || fail "if-changed: the script failed with a skill missing"
	[ -f "$tmp/install/.agents/magos-skills/xctrace/SKILL.md" ] || fail "if-changed: it did not install a missing skill"
	touch "$marker"
	{ cat "$script"; echo "# changed"; } >"$tmp/changed.sh"
	(cd "$repo" && HOME="$tmp/install" PATH="$tmp/bin:$PATH" sh "$tmp/changed.sh" --if-changed >/dev/null) || fail "if-changed: the changed script failed"
	[ ! -f "$marker" ] || fail "if-changed: it did not install again after a change of the script"
}

# Before skills.sh is on origin/main, the hook installs nothing and succeeds.
# With no origin/main, it fails.
case_hook_before_merge() {
	git -C "$repo" update-ref refs/remotes/origin/main HEAD~1
	run_hook before || fail "hook before merge: the hook failed"
	[ ! -e "$tmp/before/.agents" ] || fail "hook before merge: it installed skills"
	git -C "$repo" update-ref -d refs/remotes/origin/main
	if run_hook before 2>/dev/null; then fail "hook with no origin/main: the hook succeeded"; fi
	git -C "$repo" update-ref refs/remotes/origin/main HEAD
}

# The hook runs the script of origin/main: the script of the branch exits 3.
# Two sessions that start at the same time both succeed, with no nested copy.
case_hook() {
	run_hook hook & local first=$!
	run_hook hook || fail "hook: the second run failed"
	wait "$first" || fail "hook: the first run failed"
	linked hook hook
	for name in $names; do
		[ ! -e "$tmp/hook/.agents/magos-skills/$name/$name" ] || fail "hook: a nested copy of $name"
	done
}

# The hook after a change of the working directory: a worktree of the
# repository gets its links, also on a branch from before the script, and
# another repository gets none.
case_hook_directory() {
	git -C "$repo" worktree add -q --detach "$tmp/worktree" HEAD
	mkdir -p "$tmp/worktree/packages/q"
	touch "$tmp/worktree/packages/q/Package.swift"
	run_hook moved "$tmp/worktree/apps/magos" || fail "hook in a worktree: the hook failed"
	linked moved "hook in a worktree" "$tmp/worktree"
	git -C "$repo" worktree add -q --detach "$tmp/old" HEAD~1
	mkdir -p "$tmp/old/apps/mac"
	touch "$tmp/old/apps/mac/Package.swift"
	run_hook moved "$tmp/old" || fail "hook in a branch from before the script: the hook failed"
	[ "$(readlink "$tmp/old/apps/mac/.claude/skills/xctrace")" = "$tmp/moved/.agents/magos-skills/xctrace" ] || fail "hook in a branch from before the script: no links"
	git -C "$tmp" init -q other
	mkdir -p "$tmp/other/apps/mac"
	touch "$tmp/other/apps/mac/Package.swift"
	run_hook moved "$repo/.git" || fail "hook in .git: the hook failed"
	run_hook moved "$tmp/other" || fail "hook in another repository: the hook failed"
	[ ! -e "$tmp/other/.agents" ] && [ ! -e "$tmp/other/apps/mac/.claude" ] || fail "hook in another repository: it made links there"
}

# A run by hand outside a checkout of magos fails and makes no links.
case_other_checkout() {
	if (cd "$tmp/other" && HOME="$tmp/install" PATH="$tmp/bin:$PATH" sh "$script" 2>/dev/null); then fail "other checkout: the script succeeded"; fi
	[ ! -e "$tmp/other/.agents" ] || fail "other checkout: it made links there"
}

# With no Xcode, a run by hand fails, and the hook mode does nothing.
case_no_xcode() {
	export SKILLS_TEST_DEVELOPER="$tmp/none/Contents/Developer"
	if run noxcode 2>/dev/null; then fail "no Xcode: the script succeeded"; fi
	run noxcode --if-changed || fail "no Xcode: --if-changed failed"
	[ ! -e "$tmp/noxcode/.agents" ] || fail "no Xcode: --if-changed wrote into ~/.agents"
	unset SKILLS_TEST_DEVELOPER
}

case_failed_download_keeps_the_skill() {
	local home="$tmp/failed"
	mkdir -p "$home/.agents/magos-skills/apple-design"
	echo old >"$home/.agents/magos-skills/apple-design/SKILL.md"
	echo old >"$home/.agents/.magos-skills"
	if SKILLS_TEST_FAIL=dickwu run failed 2>/dev/null; then fail "failed download: the script succeeded"; fi
	grep -qx old "$home/.agents/magos-skills/apple-design/SKILL.md" || fail "failed download: the installed skill is gone"
	[ ! -e "$home/.agents/.magos-skills" ] || fail "failed download: a stamp stays, so the next run would not install again"
	[ "$(readlink "$repo/.agents/skills/apple-design")" = "$home/.agents/magos-skills/apple-design" ] || fail "failed download: no link to the installed skill"
}

# Links on the path of a link folder: a branch commits .claude or
# .agents/skills as a link out of the checkout, into another folder of the
# checkout or to nowhere, or a Swift folder is a link. The folders there keep
# what they hold and get no links. A .claude that is a file stays, and the
# other Swift folders get their links.
case_link_out_of_the_checkout() {
	mkdir -p "$tmp/outside/xctrace" "$tmp/outside/skills/xctrace" "$repo/evil" "$repo/plain" "$tmp/outside-ios/.claude/skills/xctrace" \
		"$repo/near" "$repo/docs/skills/xctrace"
	touch "$tmp/outside/xctrace/keep" "$tmp/outside/skills/xctrace/keep" "$tmp/outside-ios/.claude/skills/xctrace/keep" \
		"$repo/evil/Package.swift" "$repo/plain/Package.swift" "$repo/near/Package.swift" "$repo/docs/skills/xctrace/keep"
	ln -s "$tmp/outside" "$repo/evil/.claude"
	ln -s ../docs "$repo/near/.claude"
	mkdir -p "$repo/dangling"
	touch "$repo/dangling/Package.swift"
	ln -s "$tmp/nowhere" "$repo/dangling/.claude"
	printf x >"$repo/plain/.claude"
	rm -r "$repo/.agents/skills"
	ln -s "$tmp/outside" "$repo/.agents/skills"
	mv "$repo/apps/ios" "$tmp/ios"
	cp -R "$tmp/ios/App.xcodeproj" "$tmp/outside-ios/"
	ln -s "$tmp/outside-ios" "$repo/apps/ios"
	run install 2>/dev/null || fail "link out of the checkout: the script failed"
	for keep in "$tmp/outside/xctrace" "$tmp/outside/skills/xctrace" "$tmp/outside-ios/.claude/skills/xctrace" "$repo/docs/skills/xctrace"; do
		[ -f "$keep/keep" ] || fail "link out of the checkout: it deleted $keep"
	done
	[ -z "$(find "$tmp/outside" "$tmp/outside-ios" "$repo/docs" -type l)" ] || fail "link out of the checkout: it made links behind a link"
	[ "$(cat "$repo/plain/.claude")" = x ] || fail "link out of the checkout: it changed a .claude that is a file"
	[ ! -e "$tmp/nowhere" ] || fail "link out of the checkout: it made the folder of a broken link"
	for folder in apps/mac packages/p tool packages/q; do
		[ "$(readlink "$repo/$folder/.claude/skills/xctrace")" = "$tmp/install/.agents/magos-skills/xctrace" ] || fail "link out of the checkout: $folder got no links"
	done
	rm -r "$repo/evil" "$repo/plain" "$repo/near" "$repo/docs" "$repo/dangling" "$repo/.agents/skills" "$repo/apps/ios"
	mv "$tmp/ios" "$repo/apps/ios"
}

# A tag named origin/main or refs/remotes/origin/main, as a fetch from a fork
# can bring, does not take the place of the remote-tracking ref: the hook runs
# the script of origin/main, and with no origin/main, it runs none.
case_hook_ignores_a_tag() {
	git -C "$repo" add apps/mac/skills.sh
	local tagged
	tagged="$(git -C "$repo" -c user.name=test -c user.email=test@example.com -c commit.gpgsign=false commit-tree -p HEAD -m tag "$(git -C "$repo" write-tree)")"
	git -C "$repo" reset -q -- apps/mac/skills.sh
	git -C "$repo" -c tag.gpgSign=false tag origin/main "$tagged"
	git -C "$repo" -c tag.gpgSign=false tag refs/remotes/origin/main "$tagged"
	run_hook tag 2>/dev/null || fail "hook with a tag origin/main: it ran the script of the tag"
	linked tag "hook with a tag origin/main"
	git -C "$repo" update-ref -d refs/remotes/origin/main
	local out
	if out="$(run_hook tag 2>&1)"; then fail "hook with only a tag refs/remotes/origin/main: the hook succeeded"; fi
	case "$out" in
		*"needs origin/main"*) ;;
		*) fail "hook with only a tag refs/remotes/origin/main: it ran the script of the tag" ;;
	esac
	git -C "$repo" tag -d origin/main refs/remotes/origin/main >/dev/null
	git -C "$repo" update-ref refs/remotes/origin/main HEAD
}

# A failed first install links each skill that it installed, and makes no
# link to a skill that is not in the cache.
case_failed_first_install() {
	if SKILLS_TEST_FAIL=dickwu run first 2>/dev/null; then fail "failed first install: the script succeeded"; fi
	[ "$(readlink "$repo/.agents/skills/xctrace")" = "$tmp/first/.agents/magos-skills/xctrace" ] || fail "failed first install: no link to an installed skill"
	for name in $names; do
		[ ! -L "$repo/.agents/skills/$name" ] || [ -e "$repo/.agents/skills/$name" ] || fail "failed first install: a link to $name, which is not in the cache"
	done
}

case_install
case_if_changed
case_hook_before_merge
case_hook
case_hook_directory
case_other_checkout
case_no_xcode
case_failed_download_keeps_the_skill
case_failed_first_install
case_link_out_of_the_checkout
case_hook_ignores_a_tag
echo "ok: apps/mac/skills.sh and apps/mac/skills-hook.sh"
