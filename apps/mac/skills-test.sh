#!/usr/bin/env bash
# The test of apps/mac/skills.sh: it runs the script in a temporary home,
# with a fake Xcode and a curl that serves fake GitHub archives.
# Run it from the root of the repository: bash apps/mac/skills-test.sh
set -euo pipefail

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

# run HOME_NAME [ARGUMENT]: runs the script in $tmp/HOME_NAME, with the fakes
# first on PATH.
run() {
	HOME="$tmp/$1" PATH="$tmp/bin:$PATH" sh "$script" "${@:2}" >/dev/null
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

# After case_install: --if-changed installs again only after an Xcode update,
# or when a skill is missing.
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
}

case_failed_download_keeps_the_skill() {
	local home="$tmp/failed"
	mkdir -p "$home/.agents/skills/apple-design"
	echo old >"$home/.agents/skills/apple-design/SKILL.md"
	if SKILLS_TEST_FAIL=dickwu run failed; then fail "failed download: the script succeeded"; fi
	grep -qx old "$home/.agents/skills/apple-design/SKILL.md" || fail "failed download: the installed skill is gone"
	[ ! -e "$home/.agents/skills/.magos-mac-skills" ] || fail "failed download: the stamp says that the install is complete"
}

case_install
case_if_changed
case_failed_download_keeps_the_skill
echo "ok: apps/mac/skills.sh"
