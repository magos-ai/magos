# 0006 The core keeps the text of a thread as it is, on the Mac of its session

- Status: accepted
- Date: 2026-11-28

## Updates

- 2026-12-18 #14: Decision. Was: "This is the one exception to I-4."
- 2026-12-28 #15: Consequences. Was: "The thread shows each tool output as the session gave it".

## Context

I-4 says that Magos never reads, stores or passes the login of a
harness (ADR 0001, PDR 0004). The core keeps the full text of each
thread: the messages, each tool call and its output (PDR 0018). The
Servo sends that text to the core as events, and the core stores them
as they are in its log (#9). A session can print a login in that text,
as when a tool reads a configuration file or prints the environment.
Then the log of the core holds that login, which the text of I-4 does
not allow.

In M1 the core and the sessions run on one Mac, and the harness's own
log of a session on that Mac holds the same text. The owner decided
on 2026-11-28, in the design of #9, how M1 handles this.

## Options considered

- The core keeps the text as it is, on the Mac of its session, and a
  filter takes the logins out before the text leaves the Mac (#61):
  chosen.
- A filter takes the logins out before the core stores the text: not
  in M1. A filter misses some logins and can change other text, and
  its design is the work of #61.
- The core keeps no tool output: rejected. PDR 0018 asks for the full
  text of each thread.

## Decision

We will keep the text of a thread as it is in the log of the core, also
a login that a session printed in it, while the text stays on the Mac
of its session.

- This is the one exception to I-4, with the data folder of the Servo
  on the same Mac: `servo.db` and the harness logs hold the same text
  (ADR 0018). Magos still asks for no login, reads none itself, and
  gives none to a harness.
- Before the text of a thread leaves that Mac, as to a remote core
  (#21) or to the iPhone app (#26), the filter of #61 takes the logins
  out of it.

## Consequences

Good:

- The core gives each tool output as the session gave it (PDR 0018),
  and no filter can break a line in M1.
- On the Mac, the log of the core holds no text that the harness log
  does not hold already.

Bad:

- `core.db` can hold a login as clear text. A copy of `core.db`, as a
  backup or a file attached to a bug report, carries it.
- The text of a thread must not leave the Mac until #61 is done. Each
  change that sends a thread to another computer depends on #61.
- I-4 has an exception, and review must keep it in mind.

## Invariants

I-4, amended.

## Confirmation

Review only, as before. The filter of #61 brings its own test.
