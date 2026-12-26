# 0030 Artefacts belong to a task, and Magos keeps their versions, notes and approval

- Status: accepted
- Level: project
- Date: 2026-12-26

## Decision

- An artefact is a result of a task that the person looks at: a mockup, a
  site or an image. The page of its task shows it, and the person talks
  about it beside it (#15).
- An agent hands over each version of a mockup or an image in one way,
  whatever tool made it. A version of a site is the pictures of its page
  when the person sends notes. A version never changes. Magos keeps the
  versions, the person's notes with their places, and which version of a
  mockup or an image is approved. A site has no approval of its own. The
  next step of the task reads them, also on another harness.
- Each design tool, as Figma or Paper, comes through a connector and a
  skill, and no code of Magos names one (PDR 0027). Each is connected,
  chosen and handed over in the same way. Until a connector can be added
  as data, a tool comes as a plugin of the library, with no grant, so it
  goes around PDR 0009 until then. Their abilities differ, and the skill
  says what its tool cannot do.
- Magos has a tool of its own: a review of HTML mockups with notes and
  export. It is not an editor of drawings. HTML needs no connector.
- When no tool is chosen, the agent asks at the first mockup, in the chat:
  Magos's own review, or a tool to connect. The answer becomes the
  preference. Once a service can be connected with its sign-in, that is a
  card in the chat, and the settings of the workspace and of the project
  show the same.
- The person's preference is a rule in the person's words, for the
  workspace or the project (PDR 0013). The words in a task come first,
  then the project, then the workspace. When the preferred tool is missing
  or fails, the agent asks, and never changes the tool silently. The rule
  is text for the agent: Magos does not enforce it.
- The order: the hand-over, mockups, Figma as the first outside tool, the
  connection of a service with its sign-in, sites in a browser inside
  Magos, then images. Images wait for a task that makes them.
- Magos runs no service for files.

## Rests on

- The owner's choices on 2026-12-26 (#50): the tools as equals through
  connectors, the preference, a tool of our own, a browser later, and
  Figma as the first outside tool.
- The research of #50 on 2026-12-26, by two readers: none of the skills
  and tools that they found joins versions, pinned notes and a task.
- An assumption with no test yet: an HTML file with notes is enough for
  the owner's design steps.

## Revisit when

Five tasks with a design step ran through the review of mockups (the
measure is in the spec), or the sign-in to Figma does not hold in a
session of Magos.

## Options considered

- An adapter in Magos for each service: dropped, because each is code that
  names a service (PDR 0027).
- One set of drawing commands for all tools: dropped, because only what
  all of them can do would stay.
- Outside tools only, with no review of our own: dropped, because the
  versions, the notes and the approval would stay in each service.
- pen.dev or Paper as the first outside tool: dropped on 2026-12-26 for
  Figma, the owner's choice.

## Links

PDR 0009, PDR 0011, PDR 0013, PDR 0026, PDR 0027, ADR 0012, ADR 0020, #15,
#21, #41, #50, #109, #115, #133, #170, #171, #172, #173, #174, #175, [the
spec](../superpowers/specs/2026-12-26-artefacts-design.md)
