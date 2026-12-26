# 0008 Only the router, Home, search and the memory of the whole of Magos stand above the workspaces

- Status: accepted
- Level: project
- Date: 2026-11-27

## Updates

- 2026-12-26 #106: Decision, the search inside one workspace. Was: "finds the topics, tasks and screens that the agent holds, by name and by text, and passes a question in words to that agent (PDR 0026, #106)."
- 2026-12-04 #34: Decision, a new line for the memory of the whole of Magos, and the title. Was: no line, and the title "Only the router, Home and search stand above the workspaces".
- 2026-12-06 #106: Decision, a new line for the search inside one workspace. Was: no line.
- 2026-12-06 #104: Decision, a new line for Q-9. Was: no line.
- 2026-12-06 #104: Decision, the names. Was: "hands the message to the default agent of the workspace that fits. The default agent answers, or hands the task to another agent of its own workspace", "The router is the main agent of the main chat", "beside the main agent and Home" and "The main agent turns the person's words into a query".

## Decision

- Only one agent stands above the workspaces: the router. It sees the
  message and the agents' descriptions, never a workspace's data, and
  hands the message to the main agent of the workspace that fits (PDR
  0024). The main agent answers, or hands the task to a project agent
  of its own workspace. When the router is not sure which workspace fits, it
  asks the person.
- The router is the agent of the main chat. It reads no data of a
  workspace itself, and it acts only through the agents of the
  workspaces. A link to a film goes to the agent of the personal
  workspace, which adds it to the list; a question about a work
  project goes to the agent of the work workspace; the answer shows in
  the main chat. A question about everything at once is answered from
  the summaries that the workspaces publish for Home.
- Home, and a morning brief across all areas, are built from short
  summaries that the agent of each workspace publishes for Home. Each
  workspace decides what it publishes.
- The routing model is chosen by a comparison test of small models on
  labelled real messages: accuracy, latency and cost (M4).
- Search over threads and memory is an activity above the workspaces,
  beside the router and Home: a dialogue in the main chat, not a
  screen of its own. The router turns the person's words into a
  query; the core searches the threads of every workspace with the
  full-text search of SQLite, and shows the threads it found to the
  person as cards, by workspace. No model reads the text of another
  workspace: a question about a found thread goes to the agent of its
  workspace (M4).
- Inside one workspace, the list page of an agent finds the topics,
  tasks and screens that the agent holds, by name (#106) and by text
  (#180), and passes a question in words to that agent (PDR 0026,
  #181). It reads no other workspace, so it is no search above the
  workspaces.
- The memory of the whole of Magos stands above the workspaces
  (PDR 0019). It holds no data of a workspace: only facts about the
  person and lessons about harnesses and models, as keys from a closed
  list. Code moves a fact up into it by the rules of PDR 0019, and
  sessions only read it.

Which model provider the router may use is open: Q-2 in `PRODUCT.md`.
Whether the router is needed at all, or the person always picks the
workspace, is open: Q-9 in `PRODUCT.md`.

## Rests on

- The owner's choice on 2026-11-26 and 2026-11-27 (#40, #53), and on
  2026-12-04 for the memory of the whole of Magos (#34).
- A link from the web is untrusted input. One agent that holds the
  data of every workspace and can act would join all three things that
  the security model keeps apart: untrusted input, private data and
  outside effects (#35).

## Revisit when

The security model of #35 is settled, or the comparison test of
routing models runs (M4).

## Options considered

- Only the router, Home and search above the workspaces: dropped on
  2026-12-04, when the owner made the memory of the whole of Magos one
  of three required levels (PDR 0019).

## Links

PDR 0003, PDR 0019, PDR 0020, PDR 0024, PDR 0026, #34, #35, #53, #104,
#106
