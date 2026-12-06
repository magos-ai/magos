# 0025 An agent's talk splits into topics, by the agent's own rule

- Status: accepted
- Level: project
- Date: 2026-12-06

## Updates

- 2026-12-06 #104: Decision. Was: "written in words in its settings chat (PDR 0013)".
- 2026-12-06 #104: Decision. Was: "where the settings chat of an agent opens in the window".
- 2026-12-06 #104: Decision. Was: "the main agent of a workspace that runs one product".

## Decision

- The person talks to one agent, and the talk splits into topics. A
  topic is a separate talk with the same agent about one thing. It
  shares the agent's memory (PDR 0019) and has its own context.
- A task is a topic with steps and a result.
- The chat of each agent routes each message into a topic. The person
  writes about anything; the message goes into a new topic or into one
  that exists, and the person goes into it. A one-line link stays in
  the agent's chat. A short question gets its answer in place. Move and
  Undo fix a wrong route. This routing works inside one agent: it is
  not the router of PDR 0008, which picks a workspace.
- "+ New topic" in the field, and New Topic in the menu bar, send the
  next message into a new topic.
- A setting, global in Magos and for each agent, turns the automatic
  routing on or off.
- Each agent has its own rule for a new topic, written in words on its
  settings page (PDR 0013) and shown beside the Topics heading of its
  panel. The owner's examples: the main agent of a project that runs
  one product starts one on a change of subject, as from the prices to
  the target audience; a Health agent that logs food starts one each
  day. A rule by time needs no model. "+ New topic" works under any
  rule.
- A closed topic or task stays on the agent's list page, under Closed
  (PDR 0026).
- A topic is not the thread of PDR 0018: the thread stays the
  technical log of a harness session, one level down.

Open in #105: who closes a topic, and when; how a topic maps to
harness sessions; and the model that routes. The settings page of an
agent opens in its tab (PDR 0013).

## Rests on

- The owner's choice on 2026-12-06: the owner wanted one agent with
  separate topics, took the automatic topics, and asked for a rule of
  each agent, with the two examples above.
- The owner: the quality of the routes depends on the implementation
  and on the model, so a button that starts a new topic, and a setting,
  stand beside the automatic routing.

## Revisit when

The model that routes topics is picked (#105, #101), or the person
turns the automatic routing off in most agents.

## Options considered

- One chat with each agent, and no topics: dropped, because talks about
  different things mix.
- Topics that only the person starts: kept as "+ New topic" and the
  setting, beside the automatic routing.

## Links

PDR 0008, PDR 0013, PDR 0018, PDR 0019, PDR 0024, PDR 0026, #15, #101,
#105
