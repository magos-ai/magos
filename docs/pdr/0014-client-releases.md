# 0014 A feature reaches every client at once

- Status: accepted
- Level: project
- Date: 2026-11-27

## Updates

- 2026-12-25 #20: Rests on. Was: "Assumption: every client draws the cards and the dashboards in one view language (PDR 0011, #20)."
- 2026-12-25 #20: Revisit when. Was: "The research of #20 chooses a view language that a client cannot draw."

## Decision

A feature reaches every client at once, so no client waits for the
slowest one.

## Rests on

- The owner's choice in an earlier session, recorded in #2 and #40.
- Assumption: every app draws the cards and the dashboards in one view
  language, A2UI. A test app drew one board on the Mac and in the
  simulator of an iPhone (ADR 0020). A messenger gets a picture or text.

## Revisit when

A client cannot draw the view language (ADR 0020).

## Links

ADR 0020, PDR 0011, PDR 0015, #20
