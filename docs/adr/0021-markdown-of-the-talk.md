# 0021 The talk draws the Markdown of an agent with MarkdownView, from a cleaned document

- Status: accepted
- Date: 2026-12-28

## Updates

- 2026-12-29 #41: Decision. Was: no word on the messages to a step.

## Context

The page of a task shows the texts of an agent (#15). They are Markdown,
with lists, tables and code. SwiftUI draws the marks inside a line, but
no list, table or code block. The person selects a text and copies it.

An agent repeats what it read: an issue, a web page, a file. So a text
can hold what a stranger wrote, and it must do nothing by itself.

## Options considered

- MarkdownView 3.1.0, its `MarkdownText`: chosen. One text is one native
  text view, so a selection goes over paragraphs, lists and code, and a
  copy holds the code too.
- MarkdownView as it comes, with no cleaning: dropped. On 2026-12-28 five
  hostile texts sent three requests to a local server: a script ran, a
  frame loaded and a picture loaded.
- Our own view over swift-markdown: dropped, because tables, code colors
  and a selection over blocks are the work that the library has done.
- `AttributedString(markdown:)` of the platform: dropped, because
  `Text` draws no list, table or code block of it.
- A web view: dropped, because it runs HTML, which is the risk here.

## Decision

We will draw a text of an agent with `MarkdownText`, from a document that
`cleaned(_:)` made.

The messages that an agent sends to a step (ADR 0022) stay plain text, as
those of the person: the page of the step shows what the step was told, and
Markdown would join its lines and drop the target of a link to a file.

- **No text of an agent reaches the renderer before `cleaned`.** It parses
  the text with swift-markdown and rewrites the document: HTML becomes
  code, a picture becomes its words, and a link that is not `http` or
  `https` becomes its text. Nothing is thrown away in silence, except a
  picture with no words.
- `MarkdownBody` is the one view that knows the library. The library
  makes a result only from a text, so `MarkdownBody` lets it parse an
  empty one and puts the cleaned document in.
- `Package.swift` pins MarkdownView at `exact: "3.1.0"` with `traits: []`:
  its trait `LaTeX`, on by default, would bring SwiftMath. To move the pin,
  read how the new version draws HTML, pictures and links, and count the
  requests of the hostile texts on a local server again.

## Consequences

Good: lists, tables, colored code and a native selection with no code of
ours. A new kind of hostile text has one place to stop.

Bad: five more packages: MarkdownView, RichText, Highlightr, swift-markdown
and swift-cmark. Code inside a line has a grey plate but no fixed-width
font, as the library has no setting for it. Tab goes through each text
before it reaches the field under them. The person does not see a picture
in the talk.

## Invariants

None.

## Confirmation

`MarkdownCleanerTests`: each hostile text in a paragraph, a quote, a list
and a table leaves no HTML, no picture and no foreign link. That only
`MarkdownBody.swift` imports MarkdownView: review only.
