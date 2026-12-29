# Magos

> [!WARNING]
> Magos is in active development. It does not do real work yet, and
> it has no release. The control protocol, the stored data and the
> apps can change at any time. Do not use it for work that you need.

Magos is an open-source orchestrator of AI agents on your own
computers. Its first job is development: the Development agent takes a
task from a GitHub issue to a pull request, with coding agents such as
Claude Code and Codex on your own subscriptions. The same orchestrator
runs agents for each other area of one person's work and life: family
and home, personal projects, career. Each area is a workspace with its
own agents, connectors and memory. Nothing goes from one workspace
into another.

When it is ready, you talk to Magos in a chat or by voice, in native
apps for Mac and iPhone. *Features* below tells what works now.

![Sketches of the planned Mac app: the main agent of the workspace Work, the agents of its project Shop as tabs, the settings of the agent Landings, and the main agent of the workspace Personal](docs/images/magos-flow.gif)

Sketches of the planned app, not screenshots:
[#103](https://github.com/magos-ai/magos/issues/103),
[#105](https://github.com/magos-ai/magos/issues/105),
[#115](https://github.com/magos-ai/magos/issues/115).

## Features

Magos starts again here, from zero. The code is written here anew,
piece by piece; an earlier private prototype is its reference.

### Works now

- One Go program, `magos`, runs as the core and as the Servo. The two
  talk through control protocol v1.
- The core keeps workspaces, projects, grants and the log of each
  session in SQLite. It refuses a dispatch whose repository no grant
  covers.
- The Servo runs Claude Code and Codex sessions as the steps of a task.
  The steps share one folder, a git worktree when the task has a
  repository, and no other task uses it. A task can be paused, and goes
  on later in the same sessions. A Claude
  Code session runs the person's own `claude`, with none of the
  person's plugins, skills or MCP servers: it gets the skills and
  plugins of its workspace and project from Magos's library, each from
  a git link at a pinned commit. A Codex session runs the
  person's own `codex app-server`, with the person's own setup of Codex
  and its memories off.
- The Servo keeps its runs in SQLite and resumes each one after a
  restart, a reboot or a crash.
- The Mac app holds `magos` and registers the core and the Servo as
  two LaunchAgents, so launchd keeps them running.
- The app's window has three levels: a switcher of workspaces on top
  of a rail, the main agent and the projects of the open workspace on
  the rail, and the agents of a project as tabs. The tasks of the open
  agent are in an inspector, the finished ones for the days of a
  setting, and a page lists all of them and filters them by name. The
  menu bar shows the open tasks, and each question of an agent gives a
  notification.
- A message to a main agent in the app starts a task on Claude Code: in
  the repository of its project or workspace when that connects exactly
  one, else in an empty folder. The page of the task shows the talk live, and takes
  messages, the answers to the agent's questions, a pause and the finish.
- The agent of a task starts steps on Claude Code or on Codex, with the
  model that it picks, as a review on the other harness. Each step is one
  line in the talk, and a click opens what it did. The agent can also give
  the task a name.
- The settings page of a main agent connects repositories and
  organizations to its workspace or project, with suggestions from the
  person's own `gh`. It also adds a skill or a plugin from its git link,
  shows what is inside before the add, shows the diff of a new version
  before an update, and removes an item.
- The app plays the agents' Rive characters of the built-in theme on
  the rail, the tabs and in the centre of the window, or shows the
  agents' initials by a setting. Themes that you install and remove
  come later (#93).

### Next: M1 · Tasks run through Magos

The goal of M1: the development of Magos runs through Magos.app on one
Mac, from `#N` in a chat to a merged pull request, with three
sessions at once and nothing lost after a reboot.

- The skills and plugins of a Codex session.
- The cost of each step, and the way on when a limit runs out.

The issues are in the
[M1 milestone](https://github.com/magos-ai/magos/milestone/1).

### After M1

- M2 · Magos suggests: what to take next, and a clean tracker on a
  schedule.
- M3 · Second computer and harnesses: two Macs, the core on a VPS, and
  more harnesses than Claude Code and Codex.
- M4 · Apps as agents and skills: one main chat that routes each
  message to the right workspace.
- M5 · Health: a Health agent.
- M6 · Automations and accounts: automations, connectors and access
  per resource, made in Magos itself.

The direction, the order of the milestones and what Magos will not do
are in [`docs/PRODUCT.md`](docs/PRODUCT.md).

## Platforms

| Platform                        | What runs                           | State                                     |
| ------------------------------- | ----------------------------------- | ----------------------------------------- |
| macOS 27, Apple silicon         | The Mac app, the core and the Servo | In development                            |
| Linux                           | The core and the Servo, with no app | Builds and passes the tests; not used yet |
| iPhone and iPad                 | The app                             | After the Mac, no milestone yet           |
| Windows, Android, Linux desktop | Apps                                | Not planned                               |

## Contributing

Code from outside is not taken yet. Ideas and bugs are welcome in
[issues](https://github.com/magos-ai/magos/issues).

## Licence

Copyright 2026 Ivan Kalinichenko.

Everything in this repository is under the Apache License 2.0; see
[`LICENSE`](LICENSE). This repository is the open core: everything
that one person needs on their own computers. Functions for a team and
for a hosted cloud can come later as separate add-ons.
