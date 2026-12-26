# Control protocol v1: one local working slice (#9)

- Date: 2026-11-28
- Issue: #9 Define control protocol v1 between core, Servo and app
- Status: approved by the owner on 2026-11-28

## The start of the feature

**Problem:** The owner cannot start a harness session from Magos.app
and cannot see what it does, because the core, the Servo and the app
are not connected yet. 11 open issues of M1 · Tasks run through Magos
wait on this, directly or through other issues.

**Touches:**

- `apps/magos/internal/core/core.go:10` and
  `apps/magos/internal/servo/servo.go:10`: `Run` is a stub that waits
  for a signal.
- `apps/magos/main.go:37`: the role switch.
- `apps/mac/Sources/Magos/MagosApp.swift:7`: one window, with no
  connection.
- `Makefile:8` and `Makefile:13`: the checks that the check of the
  generated code joins.
- The protocol of the spike #3 (hello, welcome, numbering, ack). Its
  code is outside the repository; its result is in a comment on #3.

## The product report

The full depth: two readers, Fable and Codex, each with a web search,
merged in the main session on 2026-11-28.

**Verdict:** do it another way

**Why:** Both readers were for doing #9 now, but in the scope of M1
and with explicit guarantees for recovery.

- The task is needed. 11 issues wait on #9, and I-3 stays "review
  only" until the test of #9 (`docs/ARCHITECTURE.md:66`).
- The base is checked. After a `kill -9` of the core, the new core got
  each of the 83 events on the Mac and each of the 80 on Linux exactly
  once (the result of #3).
- The generated types are the most costly part, and the least checked
  one. The spike wrote its types by hand. The ready generators need a
  tool outside Go and Swift: swift-protobuf needs `protoc`, and
  quicktype needs Node.
- A repeated command is dangerous. A dispatch that comes twice must not
  start a second paid session, so each command needs an id and the
  answer "already done".
- A message has no size limit. In the spike, one line of JSON had no
  limit. `bufio.Scanner` stops at 64 KiB by default, and tool output
  and the images of PDR 0018 can be larger. An explicit limit and its
  test are needed.
- The Swift tests do not run: `check-mac` does not call them. On the
  owner's Mac, Swift Testing on the Command Line Tools failed in 5 of
  10 clean runs ("plugin for module 'TestingMacros' not found"), the
  Command Line Tools have no XCTest, and the Xcode toolchain passed 4
  runs of 4.
- A sentence in #9 was false. It said that a remote core needs only a
  new address, but ADR 0001 names pairing and HTTPS for a remote core.
  The issue now says that the transport changes and the messages stay.

**Options:**

1. (recommended, chosen) One local working slice in M1: the protocol
   of the spike with the points of 2026-11-28; the schema in
   `packages/`, with the Go and Swift types committed; the shared
   recorded cases on both sides; the core's event log in SQLite with
   reads from a cursor; command ids and one answer to a question; an
   exact version check and an explicit size limit; the test of two
   processes. Cost: two languages and a generator; nobody measured the
   hours.
2. The contract first: the schema and the shared cases, with the
   working slice later, with #8 and #14. Cost: the border of the
   processes (I-3) stays unchecked.
3. Do nothing, and work in the terminal. Cost: M1 cannot close, as the
   border of the processes is in its *Done when*.

**Rests on:** the messages of v1 are flat structs and one union by the
field of their kind. Cheapest test: describe the three hardest
messages in the schema, and generate their Swift code before the rest
of the work: a question with its options and the Recommended mark, a
tool call, and `hello` with its list of sessions.

The test of acceptance, from Codex: three sessions and two clients;
breaks at three points (before the core stores an event, after it
stores an event and before the ack, after it takes an answer and
before it replies); no lost event, no second start, exactly one taken
answer, and the same state in Go and in Swift.

**Touches decisions:**

- ADR 0001 holds. #9 closes two of the four parts that the spike did
  not check: the types from one schema, and the test of I-3.
- PDR 0018 holds. On one Mac in M1, its two paths to the harness log
  become one. With no Servo, the answer is an explicit "unavailable",
  and the thread from the core still opens.
- PDR 0016: the list of modules comes with the first add-on (#29). In
  v1 the rule "a side skips a field that it does not know" is enough.
- PDR 0001, 0010, 0014, 0015 and ADR 0002 hold.

**Questions,** with their answers of 2026-11-28:

- Person: does the harness log have one path in M1, through the Servo,
  on request? Yes. This was my proposal, and the owner did not correct
  it.
- Person: where is the case "the core stored an event and stopped
  before the ack" checked? In #9: it is a guarantee of the protocol.
  The Servo's queue on disk stays in #14, and a new connection of the
  MCP pipe of a session goes to #10.
- Person: what does the core do with a cursor that its log does not
  hold? The client reads again from the first event: in M1 the core
  keeps every event.
- Lawyer, open: do the terms of the providers allow a copy of the
  harness log, or serving it through the core (Q-1)? Which duties of
  the GDPR come when the logs reach a shared mode (Art. 5 and Art. 25)?

**Could not assess:** the hours of work. The access of other processes
of the same user to the socket is no new risk in M1: a session already
sees all that the macOS user sees. For a remote core, it is a question
of #21.

**Sources:**

- The result of #3:
  https://github.com/magos-ai/magos/issues/3#issuecomment-7225365114
- quicktype on Snyk: https://security.snyk.io/package/npm/quicktype
- The SwiftPM plugin of swift-protobuf:
  https://github.com/apple/swift-protobuf/blob/main/Sources/protoc-gen-swift/Docs.docc/spm-plugin.md
- Safe retries:
  https://aws.amazon.com/builders-library/making-retries-safe-with-idempotent-APIs/
- `bufio`: https://pkg.go.dev/bufio#pkg-constants

## Intent

The core, the Servo and the apps talk through one versioned protocol.
#9 makes the first version of it work end to end on one Mac: the core
and the Servo as two processes, over a real socket, with the core's
event log in SQLite, and clients that read that log from their own
cursors. A crash of the core at a bad moment loses no event, runs no
command twice and takes no second answer. The Go side and the Swift
side get their types from one schema and give the same state for the
same events. Later the iPhone app (#26) and a remote core (#21) change
the transport, not the messages.

## Goals

1. The schema in `packages/protocol/`, and a generator that writes the
   Go types and the Swift types from it. `make check` proves that the
   committed code matches the schema.
2. The core listens on a socket in its data folder, keeps its event log
   in SQLite, serves each client from its cursor, runs each command
   once by its id, takes one answer to a question, and asks a Servo for
   a file or a harness log.
3. The Servo connects to the core, numbers its events, sends again each
   event with no ack after a `welcome`, and runs scripted sessions for
   the tests.
4. The shared recorded cases: entries in, state out, in Go and in
   Swift.
5. The test of two processes: three sessions, two clients, four stops
   of the core and one restart of the Servo.

## Non-goals

- The harness adapters: Claude Code (#10) and Codex (#11).
- The Servo's queue on disk, and the resume of a run (#14).
- The app's connection and its views (#15, #16). The Mac app does not
  use the Swift package yet.
- MCP on the socket. The issues of the app's MCP tools and of the MCP
  pipe of a session (#10) decide whether MCP goes as a message of the
  protocol or over a connection of its own: MCP is JSON-RPC, not a
  union by `t`.
- How the apps show questions: their cards (#15), the sessions that
  wait for the person (#16), and one feed of the decisions of all
  sessions (#63).
- How the thread reads the stream of swift-ai-sdk (#15). The events of
  #9 let the app adapt them; #15 decides.
- Workspaces, projects and grants (#8).
- A remote core, pairing and HTTPS (#21); the iPhone app (#26); teams
  (#29).
- A copy of the harness log in the core (Q-1).
- Images in the person's message, and the core's store of files that
  they need (#15).
- Access control on the local socket past its file mode. In M1 any
  process of the macOS user can connect to it, a session too: in M1
  "a session sees all that the macOS user sees" (ADR 0001). #13 keeps
  the live core's socket out of a session in Magos's own checkout, and
  the pairing of #21 comes later.
- The filter that takes the logins of harnesses out of the text of a
  thread before it leaves the Mac (#61).

## Anti-goals

The work fails, even when it runs, if any of these happens:

- A dispatch that comes twice starts a second paid session.
- After a crash, an event is lost or stored twice.
- The core takes two answers to one question.
- Go and Swift give different states for the same entries.
- The core and the Servo share a file other than the socket (I-3).
- The iPhone app or a remote core will need other messages than these.

## Constraints

- Go 1.27.4 and its standard library, and modernc.org/sqlite as the
  only direct dependency of the Go module. `CGO_ENABLED=0` builds for
  darwin/arm64, linux/arm64 and linux/amd64 (ADR 0001).
- Swift 6.4 and macOS 27. The Swift tests use Swift Testing through the
  Xcode toolchain.
- The generated Go code is in `apps/magos`: `packages/` is outside the
  Go module, and a Go module of its own there would need tags of its
  own (#9).
- I-1 and I-2: the core and the Servo import no package of each other.
  Both import `internal/protocol`, which imports neither.
- I-3: each one keeps its own data folder. The socket is in the core's
  data folder, and the Servo gets its path as an argument. So the
  socket is the one file that the two share. ADR 0003 amends the text
  of I-3 to name it, as the Confirmation of ADR 0001 already says that
  they "share nothing but the protocol".
- I-4: the core keeps each tool output as it is (PDR 0018), so its log
  can hold a login that a session printed. The owner decided to keep
  it so in M1: the core and the session are on one Mac, and the
  harness log there holds the same text. ADR 0006 records this
  exception and amends the text of I-4. #61 takes the logins out
  before the text of a thread leaves the Mac.
- The repository is public: no code of the private spike goes in.

## Approaches

**The scope,** chosen by the owner from the product report: one local
working slice in M1. The contract alone was rejected, as it leaves I-3
unchecked; doing nothing was rejected, as M1 cannot close.

**The technologies.** The owner chose to pick them together, from
options with their costs. The light product report of this fork:

- **Verdict:** do it.
- **Why:** each choice can change later with no harm to the users. All
  clients are the project's own and ship with the core: the apps are
  for Apple devices only, and apps for Windows, for Linux on a desktop
  and for Android are not planned (`docs/pdr/0015-clients.md:14`). So
  a generator for many languages gives nothing now.
- **Touches decisions:** ADR 0001: its size of `magos`, 7.3 MiB, and
  its build with no cgo for three platforms were measured with
  modernc.org/sqlite.
- **Could not assess:** the licences of the dependencies. The file
  LICENSE of the chosen one is checked when it is added (I-7).

| Decision | Chosen | Rejected, and why |
| --- | --- | --- |
| The schema and the generator | A small JSON schema of our own, and a generator in Go with the standard library only | Protobuf: `protoc` and its plugins on each machine and in CI, two libraries, int64 as strings in its JSON. JSON Schema with quicktype: Node on each machine and in CI, and its open pull request 3012 says that the object variants of a `oneOf` merge into one type, while our messages are such a union |
| The Swift tests | Swift Testing through the Xcode toolchain | A check program of our own on the Command Line Tools: a runner to keep, with no report for each test; the iPhone app needs Xcode anyway, as the Command Line Tools have no SDK for iOS |
| The SQLite driver | modernc.org/sqlite | ncruces/go-sqlite3: no cgo either, but not measured by the spike. mattn/go-sqlite3 was not offered: it needs cgo, and the numbers of ADR 0001 come from a build with no cgo |

JSON Type Definition (RFC 8927) has the shape of our own format, but
it has no 64-bit integer ("JTD does not support 64-bit integers"), and
its generator, jtd-codegen, has no target for Swift. ADR 0004 lists it
with the others.

Sources of the fork: quicktype pull request 3012,
https://github.com/glideapps/quicktype/pull/3012; ncruces/go-sqlite3,
https://github.com/ncruces/go-sqlite3; RFC 8927, section 2.2.3,
https://www.rfc-editor.org/rfc/rfc8927; the targets of jtd-codegen,
https://docs.rs/crate/jtd-codegen/latest/source/src/target/.

## The design

### The layout

```
packages/protocol/
  schema.json                    the schema, by hand
  cases/*.json                   the recorded cases: entries in, state out
  Package.swift                  the Swift package MagosProtocol
  Sources/MagosProtocol/
    Protocol.swift               generated
    Fold.swift                   the fold, by hand
  Tests/MagosProtocolTests/      Swift Testing: runs cases/*.json
apps/magos/internal/protocol/
  protocol.go                    generated: types, enums, unions, constants
  fold.go                        the fold, by hand
  line.go                        one message a line, with the size limit
  gen/                           the generator, package main
apps/magos/internal/core/        the socket, the log in SQLite, commands
apps/magos/internal/servo/       the connection to the core, the queue,
                                 the scripted sessions
apps/magos/main_test.go          the test of two processes joins it
```

The names of the files are a proposal; the builder may change them.

### The schema and the generator

The schema is one JSON file with five parts:

- `version`: the protocol version, 1.
- `constants`: as `maxMessageBytes`.
- `enums`: named lists of strings, as `"Role": ["servo", "app"]`.
- `types`: named objects, with a type for each field.
- `unions`: named unions, each with its tag field and its cases. Each
  case is an object with its fields. `Message` has the tag `t`, and
  `Body`, the body of an event, has the tag `kind`.

A field type is `string`, `bool`, `int` (64 bits), `uuid` (a string on
the wire), the name of an enum, a type or a union, `[T]` for an array,
or `T?` for an optional field. A union inside a message is a nested
object: `{"t":"entry","seq":5,"body":{"kind":"question",…}}`. A field
name on the wire is lowerCamelCase.

The generator is `apps/magos/internal/protocol/gen`, a `main` package
with the standard library only. It writes `protocol.go`, formatted by
`go/format`, and `Protocol.swift`. It keeps the order of the schema,
so its output is the same on each run. Each generated file starts with
`// Code generated by gen; DO NOT EDIT.`, and the Swift file also with
`// swift-format-ignore-file`.

- Go: an enum is a `string` type with its constants. A `uuid` is the
  standard library's `uuid.UUID`, which is a text marshaler. An
  optional field is a pointer with `omitzero`. A union is an interface
  with one struct for each case, a decoder that reads the tag first,
  and an encoder that writes the tag first. The JSON is
  `encoding/json/v2`: it is in the standard library of Go 1.27.4, it
  matches field names by their exact case, and it skips a member that
  it does not know (checked on 2026-11-28).
- Swift: an enum is a `String` enum. A type is a `Codable`,
  `Sendable`, `Equatable` struct. A union is an enum with one case for
  each kind, with a payload struct, and a `Codable` that reads the tag
  first.

In both languages, a union reads a tag that it does not know into an
unknown case, and the receiver skips that case.

`go -C apps/magos generate ./...` runs the generator. A Go test in the
generator's package runs it in memory and fails when a committed file
differs. So `go test ./...` in `make check-magos` proves the match, on
Linux too, for the Go file and for the Swift file. The schema, the
Swift file and the cases are outside the Go module, and the Go test
cache does not see a change to a file there (`go help test`). So
`make check-magos` runs `go test -count=1`.

The first step of the plan is the cheapest test of the product report:
the schema and the generated Swift code of the three hardest messages,
before the rest of the work. The hardest is a question now: its form is
a union inside its body, which is a union inside a message. A tool call
needs no raw JSON type: its input is JSON text in a string. If #10 or
#11 needs raw JSON, the generator gets a type for it then.

### One message a line, and the rules of v1

- One JSON object a line, ended by `\n`, over a Unix socket. The
  remote core of #21 brings a second transport, HTTPS, with the same
  messages.
- `maxMessageBytes` is 16 MiB, for the line without its `\n`. A line
  at the limit is read; a longer line makes the receiver close the
  connection, with the reason in its log. A sender never sends a longer
  message. The Servo cuts the longest text of an event that does not
  fit, as a tool output, with a mark that gives the count of bytes it
  cut. The ids, the options and the other fields stay, so a question
  can still get its answer. The full content stays in the harness log.
- The limit is for one message, not for a file. A file never goes
  inside an event and is never cut: the event names it, and its bytes
  go in parts (*Files and the harness log*, below).
- On connect, the versions must be equal: v1 talks only to v1. A
  change that an older peer would read wrong raises the version; an
  optional field that an older peer can skip does not. A newer version
  still reads the entries of the older ones in its log, or a migration
  of the database rewrites them. The rule of equal versions is looked
  at again when a client updates apart from the core: the iPhone app
  (#26) or a remote core (#21).
- A side skips a field, a message kind or a body kind that it does not
  know, and logs it. So an add-on can add fields later (PDR 0016).
- Ids are UUIDs, as strings. The core makes UUIDv7. A client makes the
  ids of its commands, and the Servo the ids of the files, links and
  questions that it sends.
- Times are milliseconds since the Unix epoch, by the clock of the
  process that made the event.

### Connect: `hello` and `welcome`

The side that connects sends `hello` first: its role (`servo` or
`app`), its version, and:

- a Servo: its id, which it keeps in its data folder, the list of its
  live sessions, and `last`, the last number that it gave an event,
  when it gave one;
- a client: its cursor, if it has one: the core's id and the number of
  the last entry that it has.

The core answers `welcome`: its version and its id, and:

- to a Servo: `stored`, the last number of that Servo that the core
  stored;
- to a client: `reset: true` when its cursor names another core, or a
  number past the end of the log. Then the client drops its state and
  reads from the first entry.

With another version, the core answers `versionMismatch`, with both
versions, and closes the connection. A `hello` with the id of a Servo
that is still connected is a reconnect: the core closes the older
connection.

### The Servo's events

- The Servo sends `event`: its number, the session, the time and the
  body. The core stores it, once for each Servo and number, and
  answers `ack` with that number. An ack covers each number up to it,
  so the Servo drops all of them.
- After the first `welcome` of its process, the Servo numbers each
  event when it makes it, from `stored` on. It has no event before
  that `welcome`, as a session starts only with a `start` from the
  core. So a Servo that starts again, with an empty queue, never
  reuses a number that the core holds.
- After each `welcome`, the Servo drops each event up to `stored`, and
  sends the rest in order. The core stores with `INSERT OR IGNORE` as a
  second guard.
- In #9 the queue is in memory, as in the spike; a disk for it is for
  #14.

The kinds that a Servo sends:

- `started`: the harness and the model;
- `text`: the agent's text;
- `toolCall`: the id of the call, the tool's name, its main argument,
  and its input as JSON text;
- `toolResult`: the id of the call, its output as text, and whether it
  is an error;
- `file`: a file that the session made, or that the output of a tool
  holds, as a screenshot: its id, its name, its media type, its size,
  its SHA-256, and the id of the tool call when there is one;
- `link`: a link that the session gives as a result, as the page of a
  site that it runs or a file in a service: its id, its URL, its
  title, and the id of the tool call when there is one;
- `question`: its id, its header, its text, its form, whether its
  free text is a secret, its attachments, and the id of the tool call
  when there is one (*Questions*, below);
- `taken`: the id of a command that the Servo took;
- `turnEnded`: a turn ended, and the session waits for the person's
  next message: the `result` of Claude Code, `turn/completed` of
  Codex;
- `ended`: done, failed or cancelled, with a text.

`text`, `toolCall` and `toolResult` are the full text of the thread
that the core keeps (PDR 0018). #9 defines them, `file`, `link` and
`turnEnded`, so that #10 and #11 share them; each adapter can add
kinds of its own.
Which files and links become an event is for the adapters; which kinds
of artefacts come is PDR 0030 (#50).

The core refuses an event of a kind that only the core makes, and a
`link` whose URL is not `http` or `https`. It does not store a refused
event: it logs the reason and acks the event, so that the Servo drops
it. A client opens no link of another scheme either.

### Questions

The owner wants a session to ask in more than one form, as a free text
or a choice from a list, with more forms later, and a question to
carry the artefacts that it is about (2026-11-28). The research of #4
found how the two harnesses ask and take an answer: its result, and
its comment on #9. So:

- The form of a question is a union by `kind`, and a new form is a new
  case of the schema. v1 has two:
  - `choice`: its options, each with its label, its description and
    the Recommended mark; whether the person may choose more than one
    (`multiSelect` of Claude Code); and whether a free text is allowed,
    in the place of the options or with them (Claude Code: always;
    Codex: `isOther`);
  - `text`: a free text only, for a question with no options.
- Each question has its header, a short label that both harnesses
  give, and its text, outside its form. So a client that does not know
  a form still shows the question, and says that it cannot answer it.
- A question can mark its free text as a secret (`isSecret` of Codex).
  The client hides the field and the answer. The core keeps the answer
  on the Mac, as the rest of the thread, and #61 drops it before the
  text leaves the Mac.
- The Recommended mark is text in both harnesses: the label of the
  first option ends with ` (Recommended)`. The adapter takes the suffix
  off the label and marks the option. So each client reads one field,
  and a harness of M3 can mark it in another way (#22).
- The answer is the chosen options, the free text, or both, as the
  form allows: the person can add a comment to a choice (2026-11-28).
  It names its options by their places in the list, from 0. The
  adapter gives the harness the full label, with its suffix, and the
  comment as text. Claude Code has a field for a note to a choice,
  `annotations.notes` of AskUserQuestion, which the research of #4 did
  not record: #10 checks it.
- The Servo makes the id of each question, and keeps the harness's key
  for it: the id of Codex, or the text of the question, by which
  Claude Code keys its answers.
- One call can ask several questions: 1 to 4 in Claude Code, 1 to 3 in
  Codex. Each is a `question` of its own, with the id of that call, and
  each gets one answer. A client shows them as one card (#15). The
  adapter answers the harness when each of them has an answer.
- An approval of Codex, as of a command that it wants to run, is a
  `choice` of its `availableDecisions` (#11). An MCP elicitation, a
  form of typed fields, is a later form.
- The questions of the harnesses carry no attachments. A question
  through Magos's own MCP tools can carry files and links, with the
  fields of the `file` and `link` events: a mockup, a log, a video, a
  pull request, a site (#10, #11). The bytes of a file go by `fetch`.
- Neither harness marks a question in plain text at the end of a turn
  (#4). That turn ends as any other, with `turnEnded`, and the session
  waits for the person's message.
- Neither harness asks an open question again after a crash (#4). So
  only an answer closes a question. A question stays open when its
  session is lost; in #9 an answer to it is refused, and when #14
  resumes the session, the adapter gives the answer as the next
  message (#10, #11).
- Fields past the text come later as optional fields, which an older
  side skips:
  - what happened, what the agent proposes and what is at stake (#63);
  - a picture of an option, so that the person chooses a mockup by a
    tap on it, and a note pinned to a place in an attachment (#50);
  - the `preview` of an option in Claude Code, a mockup or code in
    text (#10);
  - an answer with an image.

### The core's log and the clients' cursors

The core numbers its own log. It holds the Servo's events and the
entries that the core makes itself:

- `dispatched` (with the session's id, which the core makes, and the
  prompt), `sent` (with the person's text), `answered` and
  `cancelRequested`, one for each command, with the command's id;
- `servoConnected`, with the Servo's live sessions, and `servoLost`.
  The fold does not read the list of live sessions: it is the record
  of what the Servo held at its hello;
- `sessionLost`, for a session of that Servo that it does not list as
  live and that has no `ended`, when the core has stored each event up
  to the Servo's `last`. So the `ended` of a session that ended while
  the core was away comes first, and the session is not lost.

The core sends `entry` messages to each client: the number, the time,
the Servo, the session and the body, from the client's cursor on, and
then each new entry as it comes. A client that connects again gives
its cursor and gets each entry after it, with no gap and no copy. In
M1 the core keeps every entry (PDR 0018).

### Commands

Each command of a client carries its id and gets one `result`: its
outcome (`done`, `alreadyDone`, `alreadyAnswered`, `refused` or
`unavailable`), a reason when it is not done, and the session for a
dispatch.

- `dispatch`: the harness, the prompt, and the Servo. In M1 the Servo
  may be left out: then the only connected Servo takes it.
- `send`: a message from the person to a running session.
- `answer`: the question, and its answer: the chosen options, the free
  text, or both, as its form allows.
- `cancel`: the session.
- `fetch`: a file, or the harness log of a session (below).

The core checks a command before it stores it. A command that it
cannot take now gets `refused`, with the reason, and is not stored, so
the same id can succeed later:

- a dispatch to a Servo that is not connected, or with no Servo named
  when no Servo or more than one is connected;
- a `send`, an `answer` or a `cancel` for a session that does not
  exist or has ended (done, failed, cancelled or lost);
- an answer to a question that the session never asked;
- an answer that its form does not allow: no option and no text, an
  option that the question does not have, more than one option where
  one is allowed, or a text where none is allowed;
- a `fetch` of a file or a session that the log does not hold.

The core stores the entry of a command that it takes, with the
command's id, before it does anything else, and the id is unique in
the log. So a command with an id that the log holds is not run again:
it gets `alreadyDone`, with the same session for a dispatch. An answer
to a question that has an answer gets `alreadyAnswered`; a unique
index on the question guards it. The core runs the commands one at a
time, so the first answer wins.

`done` means that the core took and stored the command, not that the
Servo has it: the Servo's `taken` in the log shows that. A command for
a session whose Servo is away waits for that Servo. A client sends
again each command that has no result, with the same id, after it
connects again.

### Forwarding to the Servo, and what is sent again

The core forwards each command to the Servo of its session: `start`,
`send`, `reply` and `stop`, each with the client's command id. The
Servo takes it, sends `taken` with that id, and skips an id that it
has seen since its process started.

When the core has stored each event of a Servo up to its `last`,
after a `welcome`, it sends again each forward of that Servo's live
sessions that has no `taken`, and writes `sessionLost` as above. It
never sends `start` again: a session that never started gets
`sessionLost`, and the person can dispatch again, with a new command.
So a dispatch that comes twice never starts a second paid session,
also when the core stops between storing a dispatch and sending its
`start`.

### Files and the harness log

A file and the harness log of a session go the same way, by request
and in parts:

1. A client sends `fetch`, with its id, and a file or a session.
2. The core forwards the `fetch` to the Servo that holds the file or
   ran the session.
3. The Servo sends the bytes in `part` messages, each under the size
   limit, with the request's id and the last one marked. A `part` is a
   message of its own, not an event: it has no number, no ack and no
   place in the log.
4. The core passes each part to the client, and stores none.
5. The `result` comes after the last part, as `done`, and the client
   checks a file against the SHA-256 of its event. When that Servo is
   not connected, or goes away before the last part, the outcome is
   `unavailable`, and the thread that the core keeps still opens.

When the Servo sends a `file` event, it has put a copy of the file in
its data folder already. So a later change of the worktree does not
change the file, and the bytes match the SHA-256 of the event. The
Servo keeps each copy, as the core keeps each entry in M1.

The core keeps no copy of a file in #9. Whether it keeps one, so that
a file opens while the computer of its session is off, is for #50,
which decides where artefacts are kept, and for a core on a VPS
(#21). Then the core sends the same `fetch` itself, right after the
event: no new message is needed. A file that a client on another
computer fetches leaves the Mac, as the text of #61 does.

A `link` carries no bytes: the client opens its URL itself, and the
core and the Servo hold nothing for it. A link to `localhost` opens
only on the Mac of its session. Magos runs no service of its own for
files in #9: on one Mac the bytes go through the protocol, and a
second server would be a second way in, with a login of its own.
Whether Magos runs one is for #50; a core on a VPS brings HTTPS (#21).

The core does not store a `fetch`: a read is safe to run again, so a
repeated id runs again, as after a stop of the core. The core copies
no harness log in M1 (Q-1).

### The state: the fold and the recorded cases

The state that the clients show is in the schema too, so both sides
get the same types. For each session: its Servo, its harness, its
status (`starting`, `working`, `waiting`, `done`, `failed`,
`cancelled` or `lost`), whether its Servo is connected, its open
questions, and its last step.

The fold is by hand in each language: the state, and one entry, give
the next state:

- `dispatched`: a new session, `starting`.
- `started`: `working`.
- `text` and `toolCall`: the last step.
- `question`: `waiting`, and the question joins the open ones.
- `answered`: the question leaves the open ones; with none left,
  `working`.
- `turnEnded`: `waiting`: the session waits for the person's message.
- `sent`: with no open question, `working`.
- `ended`: `done`, `failed` or `cancelled`.
- `servoLost`: the sessions of that Servo are not connected.
- `servoConnected`: the sessions of that Servo are connected again,
  also the ones that have ended: `connected` tells whether the Servo of
  the session is connected now.
- `sessionLost`: `lost`.

A kind that changes no status, as one that an adapter adds later,
needs no change of the fold: the fold skips it. A client with no
cursor reads the whole log, as the Mac app at each start, and the core
folds the whole log at its own start. When that read gets slow, a
snapshot at connect comes: #16 measures it, and the iPhone app (#26)
may need it.

Each case in `packages/protocol/cases/` is a list of entries and the
state after them. The Go test and the Swift test fold the entries of
each case and compare the result with its state, as values, not as
bytes. The cases are recorded from the test of two
processes, with a flag that writes them again; a case for a state that
the test does not reach is made by hand, and its file name says so.

### The core's database

- `<core data folder>/core.db`, through modernc.org/sqlite, in WAL
  mode.
- The tables change through numbered SQL files, embedded in the
  binary, and `PRAGMA user_version`. There is no library for it. #8
  adds its tables in the same way. A test checks that the numbers of
  the files run from 1 with no gap and no copy, so two branches that
  add the same number fail before the merge. A database with a higher
  `user_version` than the binary knows stops the core with an error.
- The driver asks for the exact version of `modernc.org/libc` that it
  was built with, so `go.mod` keeps that version, and the two update
  together. `database/sql` opens connections with no limit, so the core
  sets its limit (the driver's `doc.go`). The driver's licence is BSD
  3-clause, and its build for darwin/arm64 has FTS5, which the search
  of PDR 0008 needs.
- #9 needs two tables: one for the core's id, made with the database,
  and the log. The log has a unique pair of the Servo and its number,
  a unique command id, and one `answered` entry for each question.
- The core derives the rest from the log on its start: the live
  sessions, the open questions and the forwards with no `taken`.
- The code that opens the database and runs the SQL files is in
  `internal/core`. When the Servo needs SQLite too (#14), that code
  moves to a package of its own, as I-2 keeps the Servo from importing
  the core.

### The processes

- `magos serve --data <folder>`: the core; its socket is
  `<folder>/magos.sock`, with the mode 0600, made again at each start.
- `magos servo --data <folder> --core <socket>`: the Servo. It
  connects again after a break, with a short back-off.
- The default folders are `Magos/core` and `Magos/servo` under
  `os.UserConfigDir()`, until #21 sets the places on Linux. The plist
  of a LaunchAgent in the app's bundle is the same for each person, so
  the helpers of #12 start with no `--data`.
- Each role takes a lock on its data folder. A second core or a second
  Servo on the same folder stops with an error. So a role that a
  session starts in a checkout of Magos cannot take the place of a
  live one (#13), and two Servos never share an id, which would make
  the core drop the events of one of them as copies. The run commands
  of `CLAUDE.md` give folders of their own.
- On macOS a socket path has a limit of about 104 bytes. A longer path
  stops the core with an error that says so. The temporary folders of
  the tests are long, so the test of two processes makes its folders
  with short names.

### The Servo in #9: scripted sessions

#9 has no real harness: #10 and #11 add them. The Servo has one
harness, `script`, that only exists when `MAGOS_SCRIPT_HARNESS=1` is
set. Its prompt names the steps of the session: some text, a tool
call with its result, a file of a given size, a link, a question in
each form, which waits for its reply, the end of a turn, which waits
for a message of the person, and the end. Its harness log is the text
of its steps.

### The test of two processes

The test runs the binary of the test as `magos serve` and as
`magos servo`, as `TestRoleRunsUntilSignal` does now, with separate
data folders, and two clients in the test itself. The core stops at a
named point when `MAGOS_TEST_STOP` names it: a hook for tests only.

- Three sessions run to their end, two of them with a question: a
  `choice` with an attachment, answered with an option and a comment,
  and a `text`. Both clients answer the same question. Two more
  sessions are lost on purpose, below.
- A session makes a file of 20 MiB, past the limit of a message. A
  client fetches it and gets each byte, with the SHA-256 of its event.
  While the Servo is stopped, a fetch gets `unavailable`.
- `beforeStore`: the core stops when an event comes, before it stores
  it. The new core gets the event again from the Servo, and stores it
  once.
- `afterStore`: the core stops after it stores an event, before the
  ack. The `welcome` names that event, and the Servo does not send it
  again.
- `afterAnswer`: the core stops after it stores an answer, before the
  result and before the `reply`. The client sends its answer again
  with the same id and gets `alreadyDone`; the other client gets
  `alreadyAnswered`; the new core sends the `reply` again, and the
  Servo takes it once.
- `afterDispatch`: the core stops after it stores a dispatch, before
  it sends `start`. The client sends the dispatch again with the same
  id and gets `alreadyDone`. The Servo does not list that session, so
  it gets `sessionLost`, and no `start` goes to the Servo twice.
- A session ends a turn and waits. A client sends it a message, and
  it goes on.
- A client goes away and connects again with its cursor, and gets each
  entry after it once.
- The Servo stops in the middle of a session and starts again. That
  session gets `sessionLost`. The new Servo numbers its events from
  `stored` on, and the core keeps each of them: none is dropped as a
  copy.
- At the end:
  - each event of the Servo is in the log once, with no gap in its
    numbers;
  - each of the three sessions is `done`, and the two others are
    `lost`;
  - each question of the three sessions has one answer, and each
    forward to a live session has its `taken`, so no command is lost;
  - no `start` goes to the Servo twice;
  - the folds of both clients and of the core are equal;
  - the core's folder holds only the core's files and its socket, and
    the Servo's folder only the Servo's files (I-3).

### The checks

- `make check-magos` runs `go test -count=1`, and adds a build with
  `CGO_ENABLED=0` for linux/arm64, so a dependency on cgo fails the
  check (ADR 0001).
- `make check-mac` adds `swift format lint --strict` of the Swift
  package, and `swift test --package-path packages/protocol`. When
  `xcode-select -p` points to the Command Line Tools, `swift test` runs
  with `DEVELOPER_DIR` of `/Applications/Xcode.app`. With no Xcode, it
  fails and says to install Xcode. The plan runs the Swift tests ten
  times from a clean build on that toolchain before it relies on it:
  four runs of four is a small sample.
- CI: the Go cache key moves from `go.mod` to `go.sum`.

### Docs and records in the same pull request

- ADRs, written in the pull request:
  - 0003 Control protocol v1: one JSON object a line, cursors and
    command ids; it amends the text of I-3
  - 0004 The protocol types come from one schema of our own, through a
    generator in Go
  - 0005 The core keeps its data in SQLite through modernc.org/sqlite
  - 0006 The core keeps the text of a thread as it is, on the Mac of
    its session; it amends the text of I-4
- `docs/ARCHITECTURE.md`: the bird's-eye view, the codemap (with
  `packages/protocol`, `internal/protocol` and `docs/superpowers/`),
  the protocol as a module, "the data layer comes with SQLite (#9)",
  the rules of the protocol as a cross-cutting concern, the text of
  I-3 with the socket and its check by the test, the text of I-4 with
  its exception, a new invariant that `internal/protocol` imports
  neither the core nor the Servo, the line that says that the
  `Makefile` checks each directory of `apps/`, and the index of the
  ADRs.
- ADR 0001: its Confirmation says that I-3 is review only until the
  test of #9; that sentence is corrected, with a line under
  `## Updates`.
- ADR 0002: its sentence that the `Makefile` runs the check of each
  directory in `apps/` is corrected, with a line under `## Updates`.
- `CLAUDE.md`: Xcode for `swift test`, `go generate`, and the run
  commands with their folders.
- PDR 0018 and PDR 0016 each get a line under *Checked*; Q-1 in
  `docs/PRODUCT.md` also asks about a copy of the harness log.
- On GitHub, when this design is approved: #9 gets the fourth stop,
  the restart of the Servo, the `file` and `link` events with the file
  of the test, the forms of a question, the comment with a choice and
  `turnEnded`; #11 gets the comment with a choice; #15 gets the
  Recommended mark that the adapter sets and the comment with a
  choice; #50 gets the `file` and `link` events; and #61 gets the
  files that a client on another computer fetches and the secret
  answers.

## The owner's decisions

- The scope: one local working slice in M1 (option 1).
- The technologies: the schema of our own with the generator in Go,
  Swift Testing through Xcode, and modernc.org/sqlite.
- The answers to the questions of the product report, from my
  proposals, which the owner did not correct: one path to the harness
  log in M1; the case "stored, not acked" in #9; a cursor that the log
  does not hold reads from the first entry.
- I-4: in M1 the core keeps the text of a thread as it is, also a login
  that a session printed. A filter takes the logins out before the text
  leaves the Mac (#61).
- A session asks in more than one form, as a free text or a choice
  from a list, with more forms later, and a question carries the
  artefacts that it is about.
- An answer can carry a comment with the chosen options. A picture of
  an option, to choose a mockup by a tap, and a note pinned to a place
  in an attachment come with #50, as optional fields of an option and
  of an answer.

## My calls, for the owner to check

- A size limit of 16 MiB. The Servo cuts the longest text of a longer
  event, with a mark, and the full content stays in the harness log.
- A side skips unknown message kinds and body kinds too, not only
  unknown fields.
- The Servo numbers its events from the `stored` of its first
  `welcome`, and its `hello` gives its `last`, so the core writes
  `sessionLost` only after the replay.
- The core never sends `start` again. A session that is lost before it
  starts gets `sessionLost`, and the person dispatches again.
- A command that the core cannot take now is refused and not stored.
  A dispatch with no connected Servo is refused, not kept for later:
  a late start of a paid session would surprise the person. This is
  looked at again when the routines of PDR 0010 come.
- `done` means that the core took the command, not that the Servo has
  it.
- #9 defines the bodies `text`, `toolCall` and `toolResult`, so that
  #10 and #11 share them. Images come with #15.
- A file goes by reference and in parts, the same way as the harness
  log, and a `part` is a message of its own, outside the log. The
  Servo keeps a copy of each file from its event on; the core keeps
  none in #9, until #50 and #21 decide.
- A link is a kind of its own, `link`, with an `http` or `https` URL,
  and Magos runs no service for files in #9.
- The core acks a refused event and does not store it.
- The form of a question is a union with `choice` and `text` in v1,
  and its header and text are outside the form. The questions of one
  call are separate questions, and an answer names its options by
  their places.
- The adapter takes the ` (Recommended)` suffix off a label and marks
  the option, and no client reads labels for it. #15 says now that the
  card finds the suffix: it is corrected when this design is approved.
- A secret answer stays on the Mac, as the rest of the thread, and #61
  drops it before the text leaves the Mac.
- The end of a turn is an event, `turnEnded`, and the session waits.
- The `script` harness, and the stop hook of the test, exist only with
  their environment variables.
- The default data folders under `os.UserConfigDir()`, until #21.
- One union of bodies for the kinds of the Servo and of the core.
- Each role takes a lock on its data folder, and a second connection
  of a Servo closes its first one.
- The socket stays in the core's data folder, and ADR 0003 amends the
  text of I-3 to name it. A socket in a third folder would still be a
  file that both open.
- The exception to I-4 gets an ADR of its own, 0006, not a part of
  0003: one decision for each file.
- The test adds a fourth stop of the core, after a dispatch, and a
  restart of the Servo, past the three stops of the product report.
- In M1 any process of the macOS user can connect to the socket.

## Left to the builder

The Go and Swift APIs, the names of the files inside the packages, the
exact keys of the schema, the SQL, how the core runs one command at a
time (a mutex or one goroutine), the times of the back-off, the size
of a part, and the buffer sizes.
