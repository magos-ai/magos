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
SwiftUI test app checked it and drew it on macOS 27 and in the simulator
of an iPhone 17 with iOS 27.2. The medians:

| Way | Runs | Time | Output tokens | Valid at once | Valid after one repair |
| --- | --- | --- | --- | --- | --- |
| A2UI, a catalog of Magos | 15 | 15 s | 3,578 | 11 | 15 |
| A2UI, its basic catalog | 5 | 31 s | 7,202 | 4 | 5 |
| Our own nested JSON | 15 | 8 s | 1,970 | 0 | 5 |
| HTML, as in an MCP App | 5 | 42 s | 11,074 | not checked | not checked |

A repair sends the error of the check back to the model once. The four
errors with the catalog of Magos were of one kind: a call of a function
in the wrong wrapper. Of the 15 errors of our own JSON, seven were wrong
brackets, seven were a node in place of a text, which a softer reader
could take, and one was a list without its key. Our own language was
written anew for this test, as the files of the first test were not at
hand. The runs are few, and one board is not every screen.

## Options considered

- A2UI 1.0 with a catalog of Magos, through its Swift renderer: chosen.
  It is an open standard under Apache-2.0, and the renderer is part of
  its own repository, for iOS 17 and macOS 14 or later. A component of
  the catalog is a SwiftUI view of ours.
- A2UI with its basic catalog only: dropped. It has no chart, no row
  with a state and no section, so the board was text and links, and it
  took twice the tokens.
- Our own view language: dropped. It needs no dependency and is the
  shortest, but the reader, the check, the binding of data and the
  change of one part would be ours to write, and the cheap model made
  the most errors in it.
- HTML in a web view, as in an MCP App: dropped for screens and cards.
  It drew the richest board, on both devices, but each screen is a web
  page with a look of its own, it took the most tokens, and nothing
  checks it before it shows. On the iPhone the page was still blank
  after 5 seconds, at the first start of the web view. Whether an
  artefact shows as HTML is for #50.

## Decision

We will describe each screen and each card in A2UI 1.0.

- **The catalog.** Magos has a catalog of its own: a few components of
  the basic catalog for text and layout, and components of Magos for
  what its screens show, as a section, a row with a state, a number and
  a chart. The agent names a state, and the component picks the icon
  and the colour. The catalog is one JSON file, which the prompt of an
  agent and the apps read. Each component draws on the Mac and on the
  iPhone before the catalog has it.
- **The data.** A screen binds to its data and holds no copy of it. A
  refresh sends new data, with no model.
- **A change in words.** The agent sends only the components that
  change. In the test, four of four such changes were valid, in 2 to 3
  seconds and 280 to 602 output tokens.
- **The check.** A screen is checked against the catalog before it
  shows, and the error goes back to the agent.
- **The screenshot** for the agent's own check comes from an app, which
  draws the screen outside its window. The core gets no second renderer.
- **The pin.** The apps pin the renderer at an exact version, as
  ADR 0013 does for rive-ios.

The work that builds the first screen decides where the core keeps a
screen, its versions, and how the control protocol carries it (#109).

## Consequences

Good:

- One text draws on the Mac and on the iPhone, in the look of the app.
- A new look of a component changes every screen, with no rebuild.
- The format has renderers for other platforms too, as Jetpack Compose
  and the web, when a client for them comes (PDR 0015).

Bad:

- The Swift renderer is at 0.14.0. Its changelog has 11 breaking changes
  in five versions, and the last four came between 2026-11-17 and
  2026-12-21. Each move of the pin reads the changelog and draws the
  screens again.
- It brings three more packages: swift-json-schema, swift-collections
  and swift-syntax. The first build of the renderer took 2.5 minutes.
  The whole test app is 4.2 MB, stripped.
- A screen can show only what the catalog has. A new kind of view is a
  release of the apps, and an older app does not have it.
- With no app running, there is no screenshot.
- A messenger draws no A2UI: it gets a picture or text.

## Invariants

None.

## Confirmation

Review only, until #109 brings the catalog and its tests.
