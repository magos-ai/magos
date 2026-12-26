#!/bin/sh
# Installs the agent skills for Swift work: three that Apple ships in Xcode,
# and three from GitHub at the commits that were read before they were
# pinned. Run it in a checkout. The skills go into ~/.agents/magos-skills,
# which no harness reads, and the checkout gets links to them, which git
# ignores through info/exclude:
# - in .claude/skills/ of each Swift folder, as one with a Package.swift or an
#   .xcodeproj, so that Claude Code loads them when it first reads or edits a
#   file in that folder;
# - in .agents/skills/ at the root, where Codex reads them.
# With --if-changed, it installs nothing when this script and the build of
# Xcode are the same as at the last install, and only makes the links that
# are missing: skills-hook.sh runs it so.
set -eu

agents="$HOME/.agents"
cache="$agents/magos-skills"
names="swiftui-specialist swiftui-whats-new-27 xctrace swiftui-expert-skill swift-concurrency apple-design"

developer="$(xcode-select -p 2>/dev/null)" || developer=/Library/Developer/CommandLineTools
if [ "$developer" = /Library/Developer/CommandLineTools ]; then
  developer=/Applications/Xcode.app/Contents/Developer
fi
xcode="${developer%/Contents/Developer}"
plugins="$xcode/Contents/PlugIns"
if [ ! -d "$plugins/IDEIntelligenceChat.framework" ]; then
  # A Mac with no Xcode, as one that only runs agents, gets no hook error.
  [ "${1:-}" = --if-changed ] && exit 0
  echo "skills.sh needs Xcode: $plugins/IDEIntelligenceChat.framework is missing" >&2
  exit 1
fi
checkout="$(git rev-parse --show-toplevel)"
# A run by hand links the checkout of the current folder, so it must be one of
# magos. The hook checks that itself, also for a branch from before this script.
[ "${1:-}" = --if-changed ] || [ -f "$checkout/apps/mac/skills.sh" ] || {
  echo "skills.sh links the checkout of the current folder: run it in a checkout of magos" >&2
  exit 1
}

# One run at a time: a second run waits, and then finds the skills current.
# With -k, lockf keeps the lock file, so each run locks the same file.
if [ -z "${MAGOS_SKILLS_LOCKED:-}" ]; then
  mkdir -p "$agents"
  MAGOS_SKILLS_LOCKED=1 exec lockf -k "$agents/.magos-skills.lock" sh "$0" "$@"
fi

# link FOLDER: links each skill of the cache into FOLDER, in place of anything
# of the same name that is not the link to the cache. A skill that is not in
# the cache, as before its first install, gets no link. FOLDER gets no links
# when a link or a file holds the place of one of its folders below the
# checkout: a link, as one that a branch commits, could lead out of the
# checkout or into a folder that git tracks.
link() {
  dir="$1"
  while [ "$dir" != "$checkout" ] && [ "$dir" != / ]; do
    if [ -L "$dir" ] || { [ -e "$dir" ] && [ ! -d "$dir" ]; }; then
      echo "skills.sh: $dir is a link or a file, so $1 gets no skills" >&2
      return
    fi
    dir="$(dirname "$dir")"
  done
  mkdir -p "$1"
  for name in $names; do
    [ -d "$cache/$name" ] || continue
    if [ "$(readlink "$1/$name" || true)" != "$cache/$name" ]; then
      rm -rf "${1:?}/$name"
      ln -s "$cache/$name" "$1/$name"
    fi
  done
}

# link_all: links the skills into .agents/skills/ at the root and into
# .claude/skills/ of each Swift folder, also of one not committed yet. A git
# failure stops the run.
link_all() {
  link "$checkout/.agents/skills"
  files="$(git -C "$checkout" -c core.quotePath=false ls-files --cached --others --exclude-standard -- \
    Package.swift '*/Package.swift' '*.xcodeproj/project.pbxproj')"
  printf '%s\n' "$files" |
    sed -e '/^$/d' -e 's|\.xcodeproj/project\.pbxproj$|.xcodeproj|' -e 's|^[^/]*$|./&|' -e 's|/[^/]*$||' |
    sort -u |
    while IFS= read -r folder; do
      [ ! -d "$checkout/$folder" ] || link "$checkout/$folder/.claude/skills"
    done
}

# Git ignores the links in each checkout of this clone, also on a branch from
# before them: the rules go into info/exclude, which no branch holds. A last
# line with no newline gets one first, so that no rule joins it.
exclude="$(git -C "$checkout" rev-parse --path-format=absolute --git-common-dir)/info/exclude"
mkdir -p "$(dirname "$exclude")"
[ ! -s "$exclude" ] || [ -z "$(tail -c 1 "$exclude")" ] || echo >>"$exclude"
for name in $names; do
  for rule in "/.agents/skills/$name" "**/.claude/skills/$name"; do
    grep -qxF "$rule" "$exclude" 2>/dev/null || echo "$rule" >>"$exclude"
  done
done
# The links come before the install too, so that a failed install below
# leaves each checkout linked to the install before it, when there is one.
link_all

stamp="$(cat "$0" "$xcode/Contents/version.plist" | shasum -a 256)"
current() {
  [ "$(cat "$agents/.magos-skills" 2>/dev/null)" = "$stamp" ] || return 1
  for name in $names; do
    [ -f "$cache/$name/SKILL.md" ] || return 1
  done
}

if [ "${1:-}" != --if-changed ] || ! current; then
  # A failed install leaves no stamp, so the next run installs again, also
  # after a failed run of the pins of a branch.
  rm -f "$agents/.magos-skills"
  mkdir -p "$cache"
  tmp="$(mktemp -d)"
  # At the exit, also after a failed download, each skill that the cache holds
  # gets its links.
  trap 'rm -rf "$tmp"; link_all' EXIT

  # The new copy is complete in $tmp before the old one goes, so a failed
  # download, or a file missing from Xcode, leaves the installed skill as it was.
  put() {
    rm -rf "${cache:?}/$1"
    mv "$tmp/$1" "$cache/$1"
    echo "installed $1"
  }

  # Apple's text: the copies stay on this computer. The framework that holds a
  # skill changes between versions of Xcode: 27.3 moved xctrace out of
  # IDEIntelligenceChat into IDEPerformanceToolsSkill.
  for name in swiftui-specialist swiftui-whats-new-27 xctrace; do
    # The first match, or with none the pattern itself, which cp then names.
    for template in "$plugins"/*.framework/Versions/A/Resources/"$name.idechatprompttemplate"; do break; done
    mkdir -p "$tmp/$name/references"
    cp "$template" "$tmp/$name/SKILL.md"
    for ref in "${template%.idechatprompttemplate}"-ref-*.md.packaged; do
      topic="${ref##*/"$name"-ref-}"
      cp "$ref" "$tmp/$name/references/${topic%.packaged}"
    done
    put "$name"
  done

  # github NAME REPOSITORY COMMIT FOLDER
  github() {
    curl -fsSL --connect-timeout 10 --max-time 30 -o "$tmp/$1.tar.gz" "https://github.com/$2/archive/$3.tar.gz"
    tar -xzf "$tmp/$1.tar.gz" -C "$tmp"
    cp -R "$tmp/${2#*/}-$3/$4" "$tmp/$1"
    put "$1"
  }
  github swiftui-expert-skill AvdLee/SwiftUI-Agent-Skill 62bd760f005093d1e2e4de5db156e456a5f96400 skills/swiftui-expert-skill
  github swift-concurrency AvdLee/Swift-Concurrency-Agent-Skill 3b1580d8398e0b5408b3bf0bada0e941a1cfc642 skills/swift-concurrency
  github apple-design dickwu/apple-design-skill ab027f02f51572fcf494cbc182dd26b888a1d2bd .

  echo "$stamp" >"$agents/.magos-skills"
fi

