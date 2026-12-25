# 0020 Agents describe screens and cards in A2UI, with a catalog of Magos

- Status: accepted
- Date: 2026-12-25

## Context

An agent assembles its dashboards from primitives, and the same language
draws a card in a chat (PDR 0011). A feature reaches every client at once
(PDR 0014), so one text must draw on the Mac and on the iPhone (#26). A
rebuild must also be cheap: a test on 2026-11-25, with a language of our
own, spent 6 to 14 minutes and 100 to 175 thousand tokens for each
dashboard on Opus (#20).

#20 compared the ways on one task board: the numbers, the main path, the
lanes, the new bugs, the running sessions and a chart. Haiku 5.5 wrote
the board from the same words and data, in one answer with no tools. A
SwiftUI test app checked the JSON of the first three ways. It drew one
board of A2UI with each catalog and one of HTML, on macOS 27 and in the
simulator of an iPhone 17 with iOS 27.2. The time and the tokens are
medians:

| Way | Runs | Time | Output tokens | Valid at once | Valid after one repair |
| --- | --- | --- | --- | --- | --- |
| A2UI, a catalog of Magos | 15 | 15 s | 3,578 | 11 | 15 |
| A2UI, its basic catalog | 5 | 31 s | 7,202 | 4 | 5 |
| Our own language, nested JSON | 15 | 8 s | 1,940 | 3 | 3 |
| HTML, as in an MCP App | 5 | 42 s | 11,074 | not checked | not checked |

A repair sends the error of the check back to the model once. Each of the
four errors with the catalog of Magos was a wrong form of the call that
joins texts. Valid is not yet right: one of the 15 valid boards showed
the words "title" and "note" in place of the data, which no schema
finds. In our own language, ten of the twelve errors were wrong brackets
of the nested JSON, and two were a list in place of a node. A first run
of it, with a gap in our prompt, had none of 15 valid at once, and is
not in the table. The runs are few, one board is not every screen, and no
card in a chat and no tap was tested.

## Options considered

- A2UI 1.0 with a catalog of Magos: chosen. It is an open standard under
  Apache-2.0, and its own repository has a Swift renderer for iOS 17 and
  macOS 14 or later. A component of the catalog is a SwiftUI view of
  ours.
- A2UI with its basic catalog only: dropped. It has no chart, no row
  with a state and no section, so the board was text and links, and it
  took twice the tokens.
- Our own view language: dropped. The nested form is the shortest, but
  the cheap model fails at its brackets. A flat list, as A2UI has, would
  answer that, and would then be A2UI again, with the reader, the check,
  the binding of data and the rules for the agent ours to write.
- HTML in a web view, as in an MCP App: dropped for screens and cards.
  It drew the richest board, on both devices, but each screen is a web
  page with a look of its own, it took the most tokens, and nothing
  checks it before it shows. Whether an artefact shows as HTML is for
  #50.

## Decision

We will describe each screen and each card in A2UI 1.0.

- **The catalog.** Magos has a catalog of its own: a few components of
  the basic catalog for text and layout, and components of Magos for
  what its screens show, as a section, a row with a state, a number and
  a chart. The agent names a state, and the component picks the icon
  and the colour. The catalog is one JSON file, which the prompt of an
  agent and the apps read. It has only the functions that a screen
  needs. A component is drawn on the Mac and in the simulator of an
  iPhone before the catalog has it, also while there is no iPhone app
  (#26).
- **The data.** A screen binds to its data and holds no copy of it, so
  new data needs no new screen. What Magos knows by itself comes with no
  model; who brings the data of a service is open (PDR 0010, Q-10 in
  `PRODUCT.md`).
- **A change in words.** The agent sends only the components that
  change. In the test, four of four such changes were valid once merged,
  in 2 to 3 seconds and 280 to 602 output tokens.
- **The check.** A screen is checked against the catalog before it
  shows, and the error goes back to the agent.
- **The screenshot** for the agent's own check comes from an app. The
  core gets no renderer.

The work that builds the first screen (#109) decides the rest, before it
adds a dependency:

- Who checks a screen: the core, which runs with the app closed but has
  no A2UI code in Go, or the app.
- What draws it: the Swift renderer of A2UI at an exact version, as
  ADR 0013 pins rive-ios, or a reader of ours for the part of A2UI that
  the catalog uses. A check in Go is half of that reader.
- Where the core keeps a screen and its versions, and how the control
  protocol carries it. A2UI is a stream of messages, not a document.
- What an app shows for a component that it does not have, once the
  apps can have different versions (ADR 0003).

## Consequences

Good:

- One text draws on the Mac and on the iPhone, in the look of the app.
- A new look of a component changes every screen, with no rebuild.
- A2UI 1.0 has renderers for the web and Flutter too. The one for
  Jetpack Compose is at 0.9.1.

Bad:

- A screen can show only what the catalog has. A new kind of view is a
  release of the apps.
- A valid screen can still be wrong, so the agent looks at the
  screenshot. That needs a Mac app: the core opens it when it is closed
  (ADR 0001, #68), but not on a computer with no Mac app.
- A messenger draws no A2UI: it gets a picture or text.
- The Swift renderer, if #109 takes it, is young: 0.14.0, with 11
  breaking changes in five versions, the last four between 2026-11-17
  and 2026-12-21. A newer version can refuse a screen that the core
  keeps. The test ran a commit 18 after 0.14.0.
- SwiftPM fetches the whole repository of A2UI for it. One fetch took 18
  minutes, with 798 MB in the cache of SwiftPM and 1.4 GB in the build
  folder with the other packages. The renderer brings
  swift-json-schema, swift-collections and swift-syntax.

## Invariants

None.

## Confirmation

Review only, until #109 brings the catalog and its tests.
