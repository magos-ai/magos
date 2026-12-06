# 0003 A workspace for each area of life, and nothing crosses between them

- Status: accepted
- Level: project
- Date: 2026-11-27

## Updates

- 2026-12-03 #81: Decision. Added "A workspace has a name, a colour and a glyph, which the person picks. With none, the app makes "Personal" on its first run." Was: the Decision did not say what a workspace has.
- 2026-12-04 #34: Decision. Was: "Above them stand only the router, Home and the search over threads (PDR 0008)."
- 2026-12-06 #104: Decision. Was: "A project lives inside a workspace."

## Decision

Each area of one person's life is a workspace: work, family and home,
personal projects, career. A workspace has its own agents, connectors,
memory and data. Nothing goes from one workspace into another, and no
agent sees across workspaces. Above them stand only the router, Home,
the search over threads and memory (PDR 0008), and the memory of the
whole of Magos, which holds no data of a workspace (PDR 0019).

A workspace has a name, a colour and a glyph, which the person picks.
With none, the app makes "Personal" on its first run.

A project lives inside a workspace, as one of its agents (PDR 0024).

In M1 the wall between workspaces is in Magos's data only: a session
sees all that the macOS user sees, and the app says so. The session
sandbox comes in M3 (#24).

## Rests on

- The owner's choice on 2026-11-26 (#40), on 2026-12-04 (#34) and on
  2026-12-06 (PDR 0024).

## Revisit when

A task of the person needs the data of two workspaces at once, and the
summaries for Home (PDR 0008) do not cover it.

## Options considered

- Only the router, Home and the search over threads above the
  workspaces: dropped on 2026-12-04, when the owner made the memory of
  the whole of Magos one of three required levels (PDR 0019).

## Links

PDR 0008, PDR 0009, PDR 0019, PDR 0024, #24, #34, #35
