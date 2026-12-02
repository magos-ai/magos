#!/bin/sh
# Installs the agent skills for work on the Mac app, for Claude Code and
# Codex: three that Apple ships in Xcode, and three from GitHub at the
# commits that were read before they were pinned. Each skill goes into
# ~/.agents/skills, where Codex reads it, with a link in ~/.claude/skills.
set -eu

skills="$HOME/.agents/skills"
claude="$HOME/.claude/skills"
mkdir -p "$skills" "$claude"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

link() {
  ln -sfn "../../.agents/skills/$1" "$claude/$1"
  echo "installed $1"
}

# Apple's text: the copies stay on this computer.
developer="$(xcode-select -p)"
resources="${developer%/Contents/Developer}/Contents/PlugIns/IDEIntelligenceChat.framework/Versions/A/Resources"
for name in swiftui-specialist swiftui-whats-new-27 xctrace; do
  rm -rf "${skills:?}/$name"
  mkdir -p "$skills/$name/references"
  cp "$resources/$name.idechatprompttemplate" "$skills/$name/SKILL.md"
  for ref in "$resources/$name"-ref-*.md.packaged; do
    topic="${ref##*/"$name"-ref-}"
    cp "$ref" "$skills/$name/references/${topic%.packaged}"
  done
  link "$name"
done

# github NAME REPOSITORY COMMIT FOLDER
github() {
  git init -q "$tmp/$1"
  git -C "$tmp/$1" fetch -q --depth 1 "https://github.com/$2.git" "$3"
  git -C "$tmp/$1" checkout -q FETCH_HEAD
  rm -rf "$tmp/$1/.git" "${skills:?}/$1"
  cp -R "$tmp/$1/$4" "$skills/$1"
  link "$1"
}
github swiftui-expert-skill AvdLee/SwiftUI-Agent-Skill 62bd760f005093d1e2e4de5db156e456a5f96400 skills/swiftui-expert-skill
github swift-concurrency AvdLee/Swift-Concurrency-Agent-Skill 3b1580d8398e0b5408b3bf0bada0e941a1cfc642 skills/swift-concurrency
github apple-design dickwu/apple-design-skill ab027f02f51572fcf494cbc182dd26b888a1d2bd .
