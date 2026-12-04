# 0019 Memory at three levels, which the system fills by itself

- Status: accepted
- Level: project
- Date: 2026-11-27

## Updates

- 2026-12-04 #34: Decision, and the title. Was: "Memory at three levels", and "Agents need memory at three levels: one shared memory about the person, one per workspace, and maybe one per project. Its form is chosen by research (#34): Q-4 in `PRODUCT.md`."

## Decision

- Memory has three levels, and each one is required: one for the
  whole of Magos, one per workspace and one per project. A run of a
  harness gets the part of it that its task needs, in the form that
  this harness takes (#30).
- The system decides what it remembers and at which level. A model
  proposes a fact and its level, and code decides: the core sets the
  scope of a run, and code weighs the source of a fact. Text that a
  session meets on its own, as a web page or a mail, never becomes a
  fact. A fact can come from what the person sends, as a post, and
  what the person asks to remember is written at once.
- Facts come from the person's words, from an agent's call to
  remember during a run, and from a collection after each finished
  run: a short run of a cheap model with one tool that proposes a
  fact, with no tool that reaches the network, and under a daily
  limit. The collection is part of Magos, not a routine of PDR 0010.
- The person does not confirm each fact. A feed "Magos remembered…"
  shows each record with its level and its source, and the person can
  undo a record or move it to another level. For one key on one
  level, a new fact replaces the old one when its source has no lower
  trust, and the old fact stays, struck through. A question comes only
  when two facts of equal trust disagree and neither is newer, as two
  from one run.
- The level of the whole of Magos holds no data of a workspace. It
  holds facts about the person, as the language, the form of address,
  the style of answers, the time zone and the devices, and lessons
  about harnesses and models: keys from a closed list, of which at
  most about 1,500 characters go into the summary that a run gets. A
  lesson about a harness goes only to that harness. Code moves a fact
  up to this level when the person says that it holds everywhere, or
  when two workspaces learn the same fact, the same key with the same
  value, on their own. From a workspace with a narrow list of model
  providers (PDR 0020), a fact moves up only after the person's yes,
  since the providers of every workspace then see it. Sessions only
  read this level.
- The memory of a project holds only what the project's documents do
  not: the state of the work, what was tried, fresh lessons and links.
  A harness reads the documents of a repository itself. For a project
  with no repository, memory is the only place.
- An old fact goes to the archive: after its date, after 90 days
  unused when it did not come from the person, or when the person
  says "forget". Search still finds it there. Only "erase forever"
  deletes its text, and the journal keeps a line without the text.
- Memory is not a set of files loaded into the context. Sessions reach
  it through MCP tools, and its search uses vectors beside full-text
  search. The vectors come from the embedding model that the person
  picks for this role (#101): a provider's, as through OpenRouter, or
  one that the person runs, as through Ollama. Magos ships no model of
  its own.
- Its store, and the embedding model that Magos recommends, are
  chosen by research (#34): Q-4 in `PRODUCT.md`. That work starts when
  the entities of Magos are settled, the agent last (#39). Until then,
  the own memory of each harness stays off in a Magos session: Claude
  Code's since #10 (PDR 0005), Codex's with #11.

## Rests on

- The owner's choice on 2026-11-26 (#40) and on 2026-12-04 (#34,
  #101).
- In a test in a private project of the owner, in July 2026, keyword
  search with no Russian stemming found none of seven Russian
  paraphrases, and vectors found five.
- Magos ships no model of its own, and an embedding from a provider
  costs little: on 2026-12-04, OpenRouter listed 43 embedding models,
  and a million tokens cost $0.01 with Qwen3 Embedding 8B or bge-m3,
  and $0.20 with Gemini Embedding 2
  ([its list](https://openrouter.ai/api/v1/embeddings/models)).

## Revisit when

The research of #34 gives its recommendation.

## Options considered

- A project level as "maybe", and a top level only about the person:
  dropped on 2026-12-04, when the owner made all three levels required
  and the top level the whole of Magos.
- Consent before each fact that an agent proposes ("Remember: …?"):
  dropped by the owner on 2026-12-04 for the feed with undo, which
  asks the person nothing.
- A top level for any fact that looks general: dropped, because then a
  model, not code, holds the wall between workspaces.
- A fact deleted after its date: dropped, because the archive keeps
  the history and the yearly rhythms (#99).
- A collection once a day: dropped, because the facts of a day would
  come a day late.
- qmd, a search over markdown files with models that it downloads and
  runs itself: dropped for now by the owner, because Magos ships no
  model of its own.

## Links

PDR 0003, PDR 0005, PDR 0008, PDR 0010, PDR 0020, #30, #34, #39, #99, #101
