# 0005 Standard extensions, and themes as data, added at runtime

- Status: accepted
- Level: project
- Date: 2026-11-27

## Updates

- 2026-12-04 #10: Decision, a new line for Claude Code in M1. Was: no line.
- 2026-11-28 #18: Decision. Was: "There are two kinds of extension only: Agent Skills with harness plugins, and MCP servers. Magos has no format of its own for them, and it knows no skill by name."
- 2026-12-04 #19: Decision, themes. Was: "the built-in theme stays (#19, PDR 0023)."
- 2026-12-18 #37: Decision. Was: "Tools and connectors are MCP servers. They are added at runtime, with no rebuild of the app, and a person can write them inside Magos."
- 2026-12-18 #94: Decision, a new line: Magos manages what each harness session gets. Was: no line.
- 2026-12-18 #94: Decision, Claude Code. Was: "Each Servo reports what is on its computer, and Magos gives a session what it picks from that; in M1 the pick is what is on in the person's own settings of Claude Code on that computer (#94). When Magos gets a library of its own (#38), the skills of the computer stay a source (#10)."
- 2026-12-18 #94: Decision, Codex. Was: "In M1, on Codex: craft, a set of Agent Skills for the flow of development, reaches a session as the person's own install." and "Every Codex session on that computer gets craft, and Magos does not pin it until #38. The other ways are in #5 (#11)."
- 2026-12-18 #94: Decision, the link of a skill. Was: "says yes (#38)."
- 2026-12-18 #94: Rests on. Was: "Claude Code drops the person's own setup for one session with `--setting-sources project --strict-mcp-config` and `--settings {\"autoMemoryEnabled\":false}` (ADR 0012)."
- 2026-12-18 #94: Checked. Was: "under `--setting-sources project --strict-mcp-config`, a plugin of `--plugin-dir` loads with its skills and its hooks, and `--strict-mcp-config` drops the MCP servers of that plugin."
- 2026-12-18 #94: Decision, the version of a link. Was: "A skill or a plugin comes from a link. Magos shows what is inside, and after a yes pins it at the commit it was taken from. A newer version upstream comes in only after the person sees its diff and says yes (#94)."

## Decision

- There are three kinds of extension: Agent Skills with harness
  plugins, MCP servers, and themes. Magos has no format of its own for
  skills and tools, and it knows no skill by name.
- A theme changes how the agents look and some of the words that the
  app uses. It is data only, on Magos's own format (ADR 0007): a
  manifest, the characters and string overrides, with no script. The
  person installs a theme from a folder or a link and removes it in the
  settings; the built-in theme stays (#93, PDR 0023).
- Magos manages what each harness session gets: its prompts, its
  memory, its skills, its plugins and its MCP servers. Nothing that the
  person installed in a harness on the computer reaches a session of
  Magos. A session gets skills and plugins only from Magos's library:
  the core keeps it, with what each workspace and project connects, and
  the Servo fetches the pinned commit and gives it to the harness (#94).
- A skill or a plugin comes from a link, at the branch, the tag or the
  commit that the person names, or else at its last release, or with
  no release at the last commit of its default branch. Magos shows
  what is inside, and after a yes pins it at the commit it was taken
  from. Magos looks for a newer version each time the person opens the
  page of the workspace or the project, and it comes in only after the
  person sees its diff and says yes. Each release number and commit id
  that Magos shows is a link to its page on the host, where a connector
  names that page (#94).
- The tools that Magos adds are MCP servers. They are added at
  runtime, with no rebuild of the app, and a person can write them
  inside Magos. A tool can also be a CLI on the computer, as `gh`, or a
  tool of the harness itself: Magos adds neither. A connector is a tool
  with an account, its resources and a level (PDR 0027). An agent in
  Magos writes skills with their scripts too (PDR 0027).
- Magos's own contract is its versioned MCP tools: sessions, Servos, a
  question to the person, a dashboard card, a proposed task.
- Until #133, on Codex: craft, a set of Agent Skills for the flow of
  development, reaches a session as the person's own install, with the
  rest of the person's Codex setup. Until then,
  where every workspace holds development work, the person installs
  craft in Codex and trusts its hooks, and trusts them again after
  each release of craft, as craft's README says. Before a
  Codex session starts, Magos checks with `hooks/list` that each
  enabled hook of the session is trusted, and stops with a message
  when one is not. Every Codex session on that computer gets craft,
  and Magos does not pin it (#11). #133 runs a Codex session apart from
  the person's own setup, with Magos's library.
- On Claude Code: a session is isolated. It gets none of the
  person's own plugins, skills, rules, hooks, MCP servers or
  auto-memory. A session in a checkout gets what the repository gives
  any agent in it: its `CLAUDE.md`, its skills and its hooks. It gets
  the skills and the plugins of Magos's library that its workspace or
  its project connects (#10, #94).

## Rests on

- The owner's choice on 2026-11-26 (#40), for Codex in M1 on
  2026-11-27 (#11, #54), for themes on 2026-11-28 (#18), and for Claude
  Code in M1 on 2026-12-04 (#10, #94).
- The owner's choice on 2026-12-18, in the take-in of #94: what the
  person installed in a harness on the computer must not reach a
  harness of Magos; Magos manages each harness, and its skills and
  plugins come from a link.
- The owner's choice on 2026-12-18, in the design of the screens of
  #94: a link takes its last release, else the last commit of its
  default branch, as a release is the version that its authors call
  ready; and each release number and commit id leads to the host.
- Claude Code drops the person's own setup for one session with
  `--setting-sources project` and `--settings` that turn off the
  auto-memory, the connectors of the claude.ai account and the plugins
  that the checkout's settings turn on (ADR 0012).
- No standard format covers a set of animated characters with the words
  around them, so a theme needs a format of Magos's own.
- Codex loads a plugin only when it is installed in `CODEX_HOME`. Its
  hooks run only when they are trusted, or when a thread skips the
  trust check, which skips it for every other hook of the person too
  (#5).

## Revisit when

Codex can load a plugin for one session (#5), or a harness that Magos
drives takes neither Agent Skills nor MCP servers.

## Options considered

- Two kinds of extension only, with no format of Magos's own: dropped
  on 2026-11-28, because a theme needs a format that no standard covers
  (#18).
- A theme as a plugin with code: dropped, because a theme from outside
  would run its code inside the app (#18).
- Tools and connectors as MCP servers only: dropped on 2026-12-18,
  because a coding harness needs `git` and `gh`, and neither is an MCP
  server (PDR 0027).
- Each Servo reports what is installed on its computer, and Magos
  picks from that, in M1 what is on in the person's own settings of
  the harness: the line of M1 for Claude Code from 2026-12-04 to
  2026-12-18, dropped because what the person installed locally must
  not reach a harness (#94).
- The person's own setup of Claude Code as it is, as a Codex session
  has it until #133: dropped on 2026-12-18, for the same reason (#94).
- The Servo gives the plugins that the person's own settings turn on,
  through `--settings`: dropped on 2026-12-18, for the same reason
  (#94).
- `--strict-mcp-config` to keep the connectors of the claude.ai account
  out of a session: dropped on 2026-12-18, as it also drops the MCP
  servers of a plugin of the library (ADR 0012, #94).
- An import of what is installed on the computer into the library:
  dropped on 2026-12-18, as the owner chose the link (#94).
- A link with no version named takes the head of its default branch:
  the rule of the core of #94 until the screens, dropped on 2026-12-18,
  as a branch head may be in the middle of work and a release is what
  its authors call ready (#94).

## Links

ADR 0007, ADR 0012, ADR 0017, PDR 0004, PDR 0023, PDR 0027, #5, #10, #11, #18, #19, #38, #54, #93, #94, #133, #144, #145

## Checked

- 2026-12-17 #11: before the first turn of a Codex session, the Servo
  asks `hooks/list`. Each enabled hook that is neither trusted nor
  managed ends the session as failed, with the paths of those hooks and
  the way to trust them in `codex`. craft 2.14.0 of the person's install
  was trusted. `disabledPluginIds` of `turn/start` exists on Codex
  0.178.0, but the response of `thread/start` says that it "does not yet
  filter plugin capabilities", so *Revisit when* has not come.
  `TestCodexCases` shows the check.
- 2026-12-18 #94: on Claude Code 2.1.352, under
  `--setting-sources project`, a plugin of `--plugin-dir` loads with its
  skills and its hooks. `--strict-mcp-config` drops the MCP servers of
  that plugin, so ADR 0012 gives `disableClaudeAiConnectors` in
  `--settings` instead: the servers of the plugin load, and no
  connector of the claude.ai account does.
