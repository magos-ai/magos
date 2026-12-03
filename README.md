# Magos

Magos is an open-source platform of AI agents for every area of one
person's life: work, family and home, personal projects, career. Each
area is a workspace with its own agents, connectors and memory.
Nothing goes from one workspace into another.

You talk to Magos in a chat or by voice, in native apps for Mac and
iPhone. One of its agents, Development, takes a task from a GitHub
issue to a pull request, with the coding agents on your own computers.
Apps for Windows, Linux and Android are not planned yet.

## Status

Magos starts again here, from zero. The code is written here anew,
piece by piece; an earlier private prototype is its reference. So far
the Go program `magos` runs as the core and as the Servo, and the two
talk through control protocol v1: the core keeps the log of the
sessions, and the Servo runs scripted sessions for the tests. The Mac
app holds `magos` and registers the core and the Servo as two
LaunchAgents, so launchd keeps them running. It connects to the core,
shows the workspaces and their sessions in its window and the
running ones in the menu bar, and gives a notification for each
question. The agents' characters are drawn too, as a Rive theme that no app shows yet. Code
from outside is not taken yet; ideas and bugs are welcome in issues.

## Licence

Copyright 2026 Ivan Kalinichenko.

Everything in this repository is under the Apache License 2.0; see
[`LICENSE`](LICENSE). This repository is the open core: everything
that one person needs on their own computers. Functions for a team and
for a hosted cloud can come later as separate add-ons.
