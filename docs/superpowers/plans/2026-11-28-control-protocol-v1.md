# Control protocol v1 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The core and the Servo run as two processes that talk protocol
v1 over the core's socket. The core keeps its log in SQLite, and clients
read it from their cursors. The Go types, the Swift types and the fold
come from one schema and give the same state.

**Architecture:** `packages/protocol/schema.json` is the one source of
the messages. A generator in `apps/magos/internal/protocol/gen` writes
`protocol.go` and `Protocol.swift`, and a Go test proves that the
committed files match the schema. The core (`internal/core`) numbers its
log, runs each command once by its id and forwards it to the Servo. The
Servo (`internal/servo`) numbers its events, sends them again until
their ack, and runs scripted sessions. The fold, entries in and the
overview out, is written by hand in Go and in Swift and checked on
shared cases.

**Tech Stack:** Go 1.27.4 (`encoding/json/v2`, `encoding/json/jsontext`,
`uuid`, `database/sql`), modernc.org/sqlite v1.63.0, Swift 6.4 and Swift
Testing on the Xcode toolchain.

**Spec:** `docs/superpowers/specs/2026-11-28-control-protocol-v1-design.md`,
approved on 2026-11-28. Read it before each task: this plan gives the
names and the tests, and the spec gives the reasons.

## Global Constraints

- Go 1.27.4 and its standard library. `modernc.org/sqlite` v1.63.0 is
  the only direct dependency of `apps/magos`; it needs
  `modernc.org/libc v1.80.1`, and `go.mod` keeps that version.
  `CGO_ENABLED=0` builds for darwin/arm64, linux/arm64 and linux/amd64.
- Swift 6.4, `platforms: [.macOS(.v27)]`, Swift Testing. `swift test`
  runs on the Xcode toolchain.
- I-1 and I-2: `internal/core` and `internal/servo` import no package of
  each other. Both import `internal/protocol`, which imports neither.
- I-3: each role keeps its own data folder. The socket
  `<core folder>/magos.sock` is the one file that both open.
- The protocol version is `1`, and the two sides must have equal
  versions. `maxMessageBytes` is `16777216` (16 MiB), for one line
  without its `\n`.
- Ids are UUIDs as strings. Magos makes them with `uuid.NewV7()`. Times
  are milliseconds since the Unix epoch, by the clock of the process
  that makes the event.
- A side skips a field, a message kind or a body kind that it does not
  know. It logs each kind that it skips. A field is skipped with no log
  line: a log of it needs a fallback field (`jsontext.Value` with
  `json:",embed"`) in each generated Go struct, and a decoder of its
  own for each Swift struct, and in v1 equal versions send no unknown
  field.
- Each entry must fit in one line. So a body is at most
  `protocol.MaxBodyBytes` as JSON: `MaxMessageBytes` less 256 bytes for
  the fields of an `entry` around it (Task 3).
- The repository is public: no code of the private spike of #3 goes in.
- Code and comments are in English. The docs keep the plain technical
  prose of the repository.
- Each task ends with a passing `make check` and one commit in the form
  of `craft:github`: `type: sentence`, at most five bullets, and no
  `Co-Authored-By`.

## Review Focus

1. A client that stops reading, as a window that hangs, must not stop
   the core, the Servo or another client. Task 7:
   `TestSlowClientDoesNotStopTheCore`.
2. A Servo goes away in the middle of a fetch. The client gets
   `unavailable` within a second, and does not wait forever. Task 9:
   `TestFetchServoGoesAwayMidway`.
3. Two clients answer one question at the same moment. Exactly one
   answer is `done`. Task 8: `TestConcurrentAnswers`.
4. A core starts after a crash. It finds a stale socket file, and a
   Servo that its log shows as connected. It listens again, and it
   writes `servoLost`. Task 7: `TestStaleSocketIsReplaced` and
   `TestServoShownConnectedAtStartIsLost`.
5. A client dispatches while a Servo that just connected sends its
   replay, as after the Mac wakes. The new session is not in the `live`
   of that Servo's `hello`, and it must not get `sessionLost`. Task 8:
   `TestDispatchDuringReplayIsNotLost`.

---

## The files

```
packages/protocol/
  schema.json                 the schema, by hand (Tasks 1, 2)
  samples.jsonl               one line for each kind of message and body (Tasks 1, 2)
  cases/hand-*.json           fold cases made by hand (Task 4)
  cases/two-processes.json    recorded by the test of two processes (Task 12)
  Package.swift               the Swift package MagosProtocol (Task 1)
  Sources/MagosProtocol/Protocol.swift   generated (Task 1)
  Sources/MagosProtocol/Fold.swift       the fold, by hand (Task 4)
  Tests/MagosProtocolTests/SamplesTests.swift  (Task 1)
  Tests/MagosProtocolTests/CasesTests.swift    (Task 4)
apps/magos/internal/protocol/
  generate.go                 //go:generate go run ./gen (Task 1)
  protocol.go                 generated (Task 1)
  line.go                     one message a line (Task 3)
  fold.go                     the fold, by hand (Task 4)
  gen/main.go, gen/gen_test.go  the generator and its check (Task 1)
apps/magos/internal/core/
  store.go, migrations/0001_log.sql   the database (Task 5)
  core.go                     Config, Run, the start, the listener (Tasks 6, 7)
  conn.go                     one connection, its queue and its writer (Task 7)
  servos.go                   Servo connections, events, the replay (Tasks 7, 8)
  clients.go                  client connections, cursors, entries (Task 7)
  commands.go                 commands, checks, results, forwards (Task 8)
  fetch.go                    fetch and parts (Task 9)
apps/magos/internal/servo/
  servo.go                    Config, Run, the Servo's id (Tasks 6, 10)
  link.go                     the link to the core, numbers, queue (Task 10)
  sessions.go                 forwards and sessions (Task 11)
  script.go                   the harness `script` and Step (Task 11)
  files.go                    copies of files, harness logs, fetch (Task 11)
apps/magos/main.go            flags, folders, locks (Task 6)
apps/magos/main_test.go       the test of two processes (Task 12)
```

The tests of each package sit next to its code, as `*_test.go`.

---

### Task 1: The generator, on the three hardest messages

This is the cheapest test of the product report: the schema and the
generated code of a question, a tool call and `hello`, before the rest.

**Files:**
- Create: `packages/protocol/schema.json`, `packages/protocol/samples.jsonl`,
  `packages/protocol/Package.swift`,
  `packages/protocol/Sources/MagosProtocol/Protocol.swift` (generated),
  `packages/protocol/Tests/MagosProtocolTests/SamplesTests.swift`
- Create: `apps/magos/internal/protocol/generate.go`, `protocol.go`
  (generated), `protocol_test.go`, `gen/main.go`, `gen/gen_test.go`
- Create: `docs/adr/0004-protocol-types-from-one-schema.md`
- Modify: `Makefile`, `docs/ARCHITECTURE.md`,
  `docs/adr/0002-one-repository-for-the-core-and-the-apps.md`, `CLAUDE.md`

**Interfaces:**
- Produces: the schema format and the naming rules below;
  `protocol.Marshal(v any) ([]byte, error)`;
  `protocol.Unmarshal(data []byte, v any) error`;
  `protocol.Version` and `protocol.MaxMessageBytes`; in package `main`
  of `gen`: `func generate(schema []byte) (goSrc, swiftSrc []byte, err error)`.

**The schema format.** One JSON object with `version`, `constants`,
`enums`, `types` and `unions`:

```json
{
  "version": 1,
  "constants": {"maxMessageBytes": 16777216},
  "enums": {"Role": ["servo", "app"]},
  "types": {"Cursor": {"core": "uuid", "seq": "int"}},
  "unions": {"Message": {"tag": "t", "cases": {"hello": "Hello"}}}
}
```

- A field type is `string`, `bool`, `int` (64 bits), `uuid`, `bytes`
  (base64 on the wire, for the bytes of a `part`), the name of an enum,
  a type or a union, `[T]`, or `T?` for an optional field. `bytes` is
  new against the list of the spec, as the bytes of a file need it.
- A union maps each tag to the name of a type, and that type's fields
  are the case's fields, next to the tag, on the wire. A type can be a
  case of more than one union only with the same tag field and the same
  tag: `FileRef` is the case `file` of `EventBody` and of `Attachment`.
- The generator reads the schema with `jsontext.Decoder`, token by
  token, so the output keeps the order of the schema. It fails with the
  name of an unknown type, of a field type that is not in the list, and
  of a type that two unions use with different tags.

**Generated Go**, `protocol.go`, formatted with `go/format`, first line
`// Code generated by gen; DO NOT EDIT.`:

- An enum is `type Role string` with `const RoleServo Role = "servo"`.
- A type is a struct. A field name is the wire name with its first
  letter in upper case, and `id`, `url` and `sha256` as a word in upper
  case: `callId` → `CallID`, `url` → `URL`. A `uuid` is `uuid.UUID`,
  `bytes` is `[]byte`, `int` is `int64`, and `T?` is `*T` with
  `json:"name,omitzero"`.
- A union is `type Message interface{ isMessage() }`. Each case type
  gets the marker method and a `MarshalJSONTo` that writes the tag
  first, with a local `type plain T` and a field tagged
  `json:",embed"` (in Go 1.27.4 the option is `embed`; checked on
  2026-11-28). `Unknown<Union>{Tag string}` holds a tag that the side
  does not know; its `MarshalJSONTo` returns an error.
- Decoding: for each union, a `json.UnmarshalFromFunc` for `*<Union>`
  reads the value, reads its tag, and decodes it into the case type.
  They join into one package `json.Options`, set in `init()`, which
  `Unmarshal` passes. `Marshal` needs no options.
- `const Version = 1` and `const MaxMessageBytes = 16777216`.

**Generated Swift**, `Protocol.swift`, first lines
`// Code generated by gen; DO NOT EDIT.` and `// swift-format-ignore-file`:

- An enum is `public enum Role: String, Codable, Sendable`.
- A type is `public struct` with `Codable, Sendable, Equatable`, `public
  var` fields with the wire names, and a `public init` with each field.
  `uuid` is `UUID`, `bytes` is `Data`, `int` is `Int`, `T?` is `T?`.
- A union is `public enum EventBody: Codable, Sendable, Equatable` with
  `case <tag>(<Type>)` and `case unknown(String)`. Its `init(from:)`
  reads the tag first, and then decodes the case type from the same
  decoder. Its `encode(to:)` writes the tag and the case's fields.
- `public enum Constants { public static let version = 1; public
  static let maxMessageBytes = 16_777_216 }`.

**The schema of this task** has only the types of these three
messages, with the fields of Task 2: the enum `Role`; the types
`Hello`, `Cursor`, `LogEntry`, `ToolCall`, `Question`, `Option`,
`Choice`, `FreeText`, `FileRef` and `LinkRef`; and the unions
`Message` (`hello`, `entry`), `EventBody` (`toolCall`, `question`),
`QuestionForm` (`choice`, `text`) and `Attachment` (`file`, `link`).

From `gen/`, the root of the repository is five folders up
(`../../../../../`); from `internal/protocol`, four.

- [ ] **Step 1: Write the three lines of `packages/protocol/samples.jsonl`**

```
{"t":"hello","role":"servo","version":1,"servo":"019ac6a0-0000-7000-8000-000000000001","live":["019ac6a0-0000-7000-8000-000000000010","019ac6a0-0000-7000-8000-000000000011"],"last":7}
{"t":"entry","seq":12,"at":1795873033738,"servo":"019ac6a0-0000-7000-8000-000000000001","session":"019ac6a0-0000-7000-8000-000000000010","body":{"kind":"toolCall","callId":"toolu_01","name":"Bash","arg":"ls -la","input":"{\"command\":\"ls -la\"}"}}
{"t":"entry","seq":13,"at":1795873033740,"servo":"019ac6a0-0000-7000-8000-000000000001","session":"019ac6a0-0000-7000-8000-000000000010","body":{"kind":"question","id":"019ac6a0-0000-7000-8000-000000000020","header":"Greeting","text":"Which greeting should I write?","form":{"kind":"choice","options":[{"label":"hello","description":"The standard greeting.","recommended":true},{"label":"hi","description":"A shorter one.","recommended":false}],"multiple":false,"freeText":true},"secret":false,"attachments":[{"kind":"file","id":"019ac6a0-0000-7000-8000-000000000030","name":"mockup.png","mediaType":"image/png","size":48213,"sha256":"b5bb9d8014a0f9b1d61e21e796d78dccdf1352f23cd32812f4850b878ae4944c"},{"kind":"link","id":"019ac6a0-0000-7000-8000-000000000031","url":"https://example.com/pull/1","title":"The pull request"}],"callId":"toolu_02"}}
```

- [ ] **Step 2: Write the failing Go tests**

In `gen/gen_test.go` (package `main`):
- `TestGeneratedFilesMatchSchema`: runs `generate` on
  `../../../../../packages/protocol/schema.json` and compares its output
  with `../protocol.go` and
  `../../../../../packages/protocol/Sources/MagosProtocol/Protocol.swift`.
  On a difference: `t.Errorf("%s differs from the schema: run go -C apps/magos generate ./...", path)`.
- `TestSchemaErrors`: a field of type `Nope` gives an error that names
  `Nope`; a union case that names a missing type gives an error that
  names it.

In `protocol_test.go` (package `protocol`):
- `TestSamplesRoundTrip`: for each line of
  `../../../../packages/protocol/samples.jsonl`: `Unmarshal` into a
  `Message`, no `Unknown*` value anywhere in it, `Marshal` gives a line
  that starts with `{"t":`, and `Unmarshal` of that line gives a value
  equal by `reflect.DeepEqual`.
- `TestThreeHardestMessages`: line 1 is a `Hello` with 2 ids in `Live`
  and `*Last == 7`; line 2 is a `LogEntry` whose `Body` is a `ToolCall`
  with `Input == "{\"command\":\"ls -la\"}"`; line 3 is a `LogEntry`
  whose `Body` is a `Question` with a `Choice` of 2 options,
  `Options[0].Recommended == true`, `FreeText == true`, and the
  attachments `FileRef` and then `LinkRef`.
- `TestUnknownTags`: `{"t":"later"}` gives `UnknownMessage{Tag: "later"}`;
  an entry with the body `{"kind":"later"}` gives a `LogEntry` with
  `UnknownEventBody{Tag: "later"}`.

- [ ] **Step 3: Run them**

Run: `go -C apps/magos test -count=1 ./internal/protocol/...`
Expected: FAIL: the package `protocol` and `generate` do not exist.

- [ ] **Step 4: Write the schema of this task, the generator and `generate.go`**

`gen/main.go`: `func main()` reads `../../../../packages/protocol/schema.json`
from its working folder, which is `internal/protocol` under
`go generate`, and writes `protocol.go` and the Swift file there.
`generate.go` holds `package protocol` and `//go:generate go run ./gen`.

- [ ] **Step 5: Generate and run the Go tests**

Run: `go -C apps/magos generate ./...` and then
`go -C apps/magos test -count=1 ./internal/protocol/...`
Expected: PASS.

- [ ] **Step 6: Write the Swift package and its tests**

`Package.swift`: `swift-tools-version: 6.4`, name `MagosProtocol`,
`platforms: [.macOS(.v27)]`, the library product `MagosProtocol`, the
target `MagosProtocol`, and the test target `MagosProtocolTests`.

`SamplesTests.swift` reads `samples.jsonl` through `#filePath`
(`../../samples.jsonl` from the folder of the test file):
- `@Test func samplesRoundTrip()`: each line decodes as a `Message`
  with no `.unknown` in it; it encodes, decodes again, and
  `#expect(again == message)`.
- `@Test func threeHardestMessages()`: the same checks as
  `TestThreeHardestMessages`.

- [ ] **Step 7: Run the Swift tests ten times from a clean build**

Run, ten times: `rm -rf packages/protocol/.build && DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer swift test --package-path packages/protocol`
Expected: 10 runs of 10 pass. With a failure, stop the task and tell
the person: the choice of Swift Testing through Xcode rests on this.

- [ ] **Step 8: Join the checks in the `Makefile`**

- `check-magos`: `go -C apps/magos test -count=1 ./...`, as the schema,
  the Swift file and the samples are outside the Go module.
- `check-mac`: the lint also gets `packages/protocol/Package.swift`,
  `packages/protocol/Sources` and `packages/protocol/Tests`; then:

```make
	@if [ "$$(xcode-select -p)" = /Library/Developer/CommandLineTools ]; then \
	  if [ ! -d /Applications/Xcode.app ]; then \
	    echo "swift test needs Xcode. Install Xcode, and run make check again."; exit 1; fi; \
	  DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer swift test --package-path packages/protocol; \
	else swift test --package-path packages/protocol; fi
```

- [ ] **Step 9: Write the docs of this task**

- ADR 0004 "The protocol types come from one schema of our own, through
  a generator in Go": the options of the spec's table (protobuf,
  JSON Schema with quicktype, JTD) with their costs; the decision; the
  check `TestGeneratedFilesMatchSchema`.
- `docs/ARCHITECTURE.md`: the codemap gets `packages/protocol`,
  `internal/protocol` and `docs/superpowers/`; *Modules* gets "**The
  protocol:** `apps/magos/internal/protocol` and `packages/protocol`";
  a new invariant **I-8** "`internal/protocol` imports neither the core
  nor the Servo", with `ADR: 0004.` and this line, in the syntax of
  `invariants.sh`:

  ```
  Check: grep `magos/apps/magos/internal/(core|servo)` in `apps/magos/internal/protocol`.
  ```

  The `Makefile` line says that it checks `apps/` and `packages/`; the
  index gets ADR 0004.
- ADR 0002: the sentence "One `Makefile` at the root runs the check of
  each directory in `apps/`" also names `packages/`, with a line under
  `## Updates` that gives the old words.
- `CLAUDE.md`: `make check-mac` also runs `swift test` of
  `packages/protocol` on Xcode; `go -C apps/magos generate ./...` after
  a change of the schema; Xcode is needed for `swift test`.

- [ ] **Step 10: Run `make check` and commit**

Run: `make check`. Expected: it passes.
Commit: `feat: generate the protocol types of Go and Swift from one schema`.

---

### Task 2: All the messages of v1

**Files:**
- Modify: `packages/protocol/schema.json`, `packages/protocol/samples.jsonl`,
  `apps/magos/internal/protocol/gen/gen_test.go`
- Regenerate: `protocol.go`, `Protocol.swift`

**Interfaces:**
- Produces: every type below, under these names in Go and in Swift.
  The names avoid `Text`, `Link`, `State`, `Form`, `Result` and `Entry`,
  which SwiftUI and the Swift library already use, and `Body`, the
  associated type of a SwiftUI view. The wire names stay as the spec
  gives them: `body`, `form`, `text`. Swift Testing also has a type
  `Attachment`: a Swift test that names the type writes
  `MagosProtocol.Attachment`.

```
enums
  Role      servo app
  Outcome   done alreadyDone alreadyAnswered refused unavailable
  Status    starting working waiting done failed cancelled lost
  Ending    done failed cancelled

Message, tag t
  hello            Hello            role Role, version int, servo uuid?, live [uuid], last int?, cursor Cursor?
  welcome          Welcome          version int, core uuid, stored int, reset bool
  versionMismatch  VersionMismatch  version int, theirs int
  event            Event            seq int, session uuid, at int, body EventBody
  ack              Ack              seq int
  entry            LogEntry         seq int, at int, servo uuid?, session uuid?, body EventBody
  dispatch         Dispatch         id uuid, harness string, prompt string, servo uuid?
  send             Send             id uuid, session uuid, text string
  answer           Answer           id uuid, question uuid, options [int], text string?
  cancel           Cancel           id uuid, session uuid
  fetch            Fetch            id uuid, file uuid?, session uuid?
  result           CommandResult    id uuid, outcome Outcome, reason string?, session uuid?
  start            Start            id uuid, session uuid, harness string, prompt string
  reply            Reply            id uuid, session uuid, question uuid, options [int], text string?
  stop             Stop             id uuid, session uuid
  part             Part             id uuid, data bytes, last bool, error string?

EventBody, tag kind
  started          Started          harness string, model string
  text             AgentText        text string
  toolCall         ToolCall         callId string, name string, arg string, input string
  toolResult       ToolResult       callId string, output string, isError bool
  file             FileRef          id uuid, name string, mediaType string, size int, sha256 string, callId string?
  link             LinkRef          id uuid, url string, title string, callId string?
  question         Question         id uuid, header string, text string, form QuestionForm, secret bool, attachments [Attachment], callId string?
  taken            Taken            command uuid
  turnEnded        TurnEnded        no fields
  ended            Ended            outcome Ending, text string
  dispatched       Dispatched       command uuid, servo uuid, harness string, prompt string
  sent             Sent             command uuid, text string
  answered         Answered         command uuid, question uuid, options [int], text string?
  cancelRequested  CancelRequested  command uuid
  servoConnected   ServoConnected   live [uuid]
  servoLost        ServoLost        no fields
  sessionLost      SessionLost      no fields

QuestionForm, tag kind:  choice Choice (options [Option], multiple bool, freeText bool); text FreeText (no fields)
Attachment, tag kind:    file FileRef; link LinkRef

Cursor    core uuid, seq int
Option    label string, description string, recommended bool
Session   id uuid, servo uuid, harness string, status Status, connected bool, questions [Question], lastStep string?
Overview  sessions [Session]
```

`send` and `fetch` go from a client to the core, and as forwards from
the core to the Servo. `part` goes from the
Servo to the core, and the same message from the core to the client.
`welcome.stored` is 0 for a client, and `welcome.reset` is false for a
Servo. A client's `hello` has an empty `live`.

- [ ] **Step 1: Write the failing test `TestSamplesCoverEveryCase`** in
  `gen/gen_test.go`: it reads the schema and `samples.jsonl`, and walks
  each line along the schema, from the union `Message`: at each object
  of a union it takes the pair of that union and the object's tag, and
  goes on into each field whose type is a union or a list of one. It
  fails with each pair of the schema that no line has. So the `text` of
  `EventBody` and the `text` of `QuestionForm` count apart.
- [ ] **Step 2: Run it.** Run: `go -C apps/magos test -count=1 ./internal/protocol/gen/`
  Expected: FAIL, naming the tags of Task 2.
- [ ] **Step 3: Write the full schema, and a line in `samples.jsonl`
  for each message kind and each body kind**, with `event` and `entry`
  lines that carry the body kinds.
- [ ] **Step 4: Generate and run the Go and Swift tests.**
  Run: `go -C apps/magos generate ./...`, then `make check`.
  Expected: PASS; the round trips of Task 1 now cover each line.
- [ ] **Step 5: Commit:** `feat: describe all the messages of protocol v1 in the schema`.

---

### Task 3: One message a line, with the size limit

**Files:**
- Create: `apps/magos/internal/protocol/line.go`, `line_test.go`

**Interfaces:**
- Produces:
  - `var ErrTooLong = errors.New("protocol: the message is longer than MaxMessageBytes")`
  - `func NewReader(r io.Reader) *Reader` and
    `func (r *Reader) Read() (Message, error)`: one line, with no
    `\n`, of at most `MaxMessageBytes`. It returns `io.EOF` at the end,
    `ErrTooLong` for a longer line, and a decode error for malformed
    JSON. A tag that it does not know is an `Unknown*` value, not an
    error.
  - `func NewWriter(w io.Writer) *Writer` and
    `func (w *Writer) Write(m Message) error`: one line and its `\n`.
    It writes nothing and returns `ErrTooLong` when the encoding is
    longer than `MaxMessageBytes`. It is safe for concurrent use.
  - `const MaxBodyBytes = MaxMessageBytes - 256`, by hand: an `entry`
    adds fewer than 200 bytes of fields around its body (`t`, a `seq`
    and an `at` of 19 digits, two ids).

- [ ] **Step 1: Write the failing tests**
  - `TestReadsALineAtTheLimit`: a `Send` whose `Text` makes its line
    exactly `MaxMessageBytes` long (encode it with an empty text,
    then fill the text with the bytes that are left) is read back
    equal.
  - `TestRefusesALinePastTheLimit`: the same line with one more byte
    gives `ErrTooLong`.
  - `TestWriterRefusesALinePastTheLimit`: `Write` of that message
    returns `ErrTooLong`, and the writer's buffer stays empty.
  - `TestReadsUnknownAndMalformed`: `{"t":"later"}\n` gives
    `UnknownMessage{Tag: "later"}`; `{"t":\n` gives an error that is not
    `ErrTooLong`; the next line after it is still read.
  - `TestConcurrentWritesStayWhole`: 8 goroutines write 100 messages
    each through one `Writer`; a `Reader` reads 800 whole messages.
  - `TestEntryOfTheLargestBodyFits`: a `LogEntry` with `seq` and `at`
    of `math.MaxInt64`, a Servo, a session, and an `AgentText` whose
    JSON is `MaxBodyBytes` long, is written with no error.
- [ ] **Step 2: Run them.** Run: `go -C apps/magos test -count=1 -run 'Read|Writ' ./internal/protocol/`
  Expected: FAIL: `NewReader` is not defined.
- [ ] **Step 3: Implement `Reader` and `Writer`** with `bufio`. The
  reader reads in parts and stops at `MaxMessageBytes`, so a long line
  needs no buffer of 16 MiB in advance. The writer holds a mutex.
- [ ] **Step 4: Run them.** Expected: PASS.
- [ ] **Step 5: Commit:** `feat: read and write one protocol message a line, with a size limit`.

---

### Task 4: The fold, in Go and in Swift

**Files:**
- Create: `apps/magos/internal/protocol/fold.go`, `fold_test.go`
- Create: `packages/protocol/Sources/MagosProtocol/Fold.swift`,
  `packages/protocol/Tests/MagosProtocolTests/CasesTests.swift`
- Create: `packages/protocol/cases/hand-choice-and-comment.json`,
  `hand-turn-and-message.json`, `hand-message-while-asked.json`,
  `hand-servo-lost-and-back.json`, `hand-unknown-kind.json`

**Interfaces:**
- Consumes: `Overview`, `Session`, `LogEntry` and the bodies (Task 2).
- Produces: Go `func Fold(o Overview, e LogEntry) Overview`; Swift
  `public func fold(_ overview: Overview, _ entry: LogEntry) -> Overview`.
  A case file is `{"entries": [LogEntry…], "overview": Overview}`.

The rules, the same in both languages:
- `dispatched`: a new `Session` at the end of the list: `id` = the
  entry's `session`, `servo` and `harness` from the body, `starting`,
  `connected: true`, no questions, no `lastStep`.
- `started`: `working`.
- `text`: `lastStep` = its text. `toolCall`: `lastStep` = its name, or
  its name, a space and its `arg` when `arg` is not empty.
- `question`: it joins the open questions; `waiting`.
- `answered`: the question with that id leaves the open ones; with none
  left, `working`.
- `turnEnded`: `waiting`.
- `sent`: with no open question, `working`.
- `ended`: `done`, `failed` or `cancelled`, from its `outcome`.
- `servoLost`: each session of the entry's `servo`: `connected: false`.
- `servoConnected`: each session of the entry's `servo`, also one that
  has ended: `connected: true`. (Changed in the review of #9: at first
  only the sessions in `live`.)
- `sessionLost`: `lost`; its open questions stay.
- Any other kind, an unknown kind, and an entry for a session that the
  overview does not hold: no change.

- [ ] **Step 1: Write the five hand cases.** Each one has the entries
  and the overview after them:
  - choice and comment: one call asks two `choice` questions with the
    same `callId`; the first answer, with an option and a text, leaves
    the session `waiting`; the second makes it `working`; `ended` done.
  - turn and message: `text` "hi" (`lastStep` "hi"), `toolCall` Bash
    "ls" (`lastStep` "Bash ls"), `turnEnded` (`waiting`), `sent`
    (`working`), `ended` failed.
  - message while asked: `question`, `sent` (still `waiting`),
    `answered` (`working`).
  - Servo lost and back: three sessions of Servo 1, one of them ended,
    and one of Servo 2; `servoLost` of both Servos (none connected);
    `servoConnected` of Servo 1 with one of its sessions (each session
    of Servo 1 is connected again, and the session of Servo 2 is not);
    `sessionLost` of the session that asks, which keeps its open
    question.
  - unknown kind: an entry with `{"kind":"later"}` and a
    `cancelRequested` change nothing; `ended` cancelled.
- [ ] **Step 2: Write the failing tests**
  - Go `TestCases`: for each `../../../../packages/protocol/cases/*.json`,
    fold the entries from an empty `Overview`; `Marshal` of the result
    equals `Marshal` of the case's overview. The two values compare
    through their encodings, so a nil list equals an empty one; the
    bytes of the case file are not compared.
  - Swift `@Test(arguments: caseFiles()) func foldGivesTheOverview(_ file: URL)`:
    the folded overview `==` the case's overview.
- [ ] **Step 3: Run them.** Run: `go -C apps/magos test -count=1 -run TestCases ./internal/protocol/`
  Expected: FAIL: `Fold` is not defined.
- [ ] **Step 4: Implement `Fold` and `fold`.**
- [ ] **Step 5: Run `make check`.** Expected: PASS, in Go and in Swift.
- [ ] **Step 6: Commit:** `feat: fold the log into the overview of the sessions, in Go and Swift`.

---

### Task 5: The core's database

**Files:**
- Create: `apps/magos/internal/core/store.go`, `store_test.go`,
  `apps/magos/internal/core/migrations/0001_log.sql`
- Create: `docs/adr/0005-sqlite-through-modernc.md`
- Modify: `apps/magos/go.mod`, `apps/magos/go.sum`, `Makefile`,
  `.github/workflows/check.yml`, `docs/ARCHITECTURE.md`

**Interfaces:**
- Consumes: `protocol.LogEntry`, `protocol.Marshal`, `protocol.Unmarshal`.
- Produces, in package `core`:
  - `func openStore(dir string) (*store, error)`: `<dir>/core.db` in
    WAL mode with `busy_timeout`, `db.SetMaxOpenConns(1)`, the
    migrations, and the core's id, made with `uuid.NewV7()` with the
    database.
  - `func (s *store) close() error`, `func (s *store) coreID() uuid.UUID`
  - `func (s *store) add(e protocol.LogEntry, servoSeq int64) (protocol.LogEntry, bool, error)`:
    stores the entry with a new `seq` and returns it. `servoSeq` is
    the Servo's number of an event, and 0 for an entry of the core,
    which `servo_seq` then holds as NULL: the core's own entries of one
    Servo must not collide in the unique index. It
    returns false, with no error, when a unique index drops the entry:
    a copy of an event, a command id that the log holds, or a second
    `answered` for a question.
  - `func (s *store) after(seq int64, limit int) ([]protocol.LogEntry, error)`
  - `func (s *store) last() (int64, error)`: 0 for an empty log.
  - `func (s *store) markAcked(servo uuid.UUID, seq int64) error`: for
    an event that the core refuses or skips, and so does not store.
  - `func (s *store) servoAcked(servo uuid.UUID) (int64, error)`: the
    highest number of that Servo that the core stored, refused or
    skipped; 0 for none. The core gives it as `welcome.stored`. A
    refused event that is not counted would keep `stored` below the
    Servo's `last` for good, as the Servo dropped it at its ack, and
    the replay would never end.
  - `func (s *store) byCommand(id uuid.UUID) (protocol.LogEntry, bool, error)`
  - `func (s *store) answered(question uuid.UUID) (bool, error)`

`0001_log.sql` makes the table `core (id TEXT NOT NULL)`, the table
`servos (id TEXT PRIMARY KEY, acked INTEGER NOT NULL)`, and the table
`log (seq INTEGER PRIMARY KEY, at INTEGER NOT NULL, servo TEXT, session
TEXT, kind TEXT NOT NULL, body TEXT NOT NULL, servo_seq INTEGER, command
TEXT, question TEXT)`, with the unique indexes `(servo, servo_seq)`,
`(command)` and `(question)`. `body` is the JSON of the body. `add`
sets `command` only for `dispatched`, `sent`, `answered` and
`cancelRequested`, and `question` only for `answered`. It inserts with
`INSERT OR IGNORE`, and, for an event of a Servo, raises `acked` of
that Servo in the same transaction.

The migrations: the embedded files `migrations/NNNN_name.sql` run from
`0001` with no gap and no copy (`func checkNumbers(names []string) error`).
Each file with a number past `PRAGMA user_version` runs in a
transaction that sets `user_version` to its number. A database with a
higher `user_version` than the count of files stops `openStore` with
`core.db is version N, and this magos knows M: run a newer magos`.

- [ ] **Step 1: Add the driver.** Run: `go -C apps/magos get modernc.org/sqlite@v1.63.0`.
  Expected: `go.mod` requires `modernc.org/sqlite v1.63.0` and
  `modernc.org/libc v1.80.1`. Read the `LICENSE` of the driver: BSD
  3-clause (I-7 allows it as a dependency).
- [ ] **Step 2: Write the failing tests**
  - `TestMigrationsAreNumbered`: `checkNumbers` of the embedded names
    passes; of `0001_a.sql`, `0003_b.sql` it fails, naming `0002`; of
    two `0001` files it fails.
  - `TestNewerDatabaseStops`: a `core.db` with `user_version` 99 makes
    `openStore` fail with an error that holds `version 99`.
  - `TestCoreIDStays`: open, close and open give the same `coreID`.
  - `TestEventCopyIsDropped`: two `add` calls with the same Servo and
    `servoSeq` 4: the second returns false, and `after(0, 10)` has one
    entry.
  - `TestAckedCountsRefused`: `markAcked(V, 7)` gives `servoAcked(V)`
    7 and no entry; then `add` of event 9 of V gives 9, and `markAcked(V,
    8)` leaves 9.
  - `TestCommandAndAnswerAreUnique`: a second `dispatched` with the
    same command id, and a second `answered` for the same question with
    another command id, each return false.
  - `TestAfterReadsInOrder`: 1200 entries; `after(0, 500)` gives
    numbers 1 to 500, `after(1000, 500)` gives 1001 to 1200, and each
    body decodes to the body that `add` got.
- [ ] **Step 3: Run them.** Run: `go -C apps/magos test -count=1 ./internal/core/`
  Expected: FAIL: `openStore` is not defined.
- [ ] **Step 4: Implement `store.go` and `0001_log.sql`.**
- [ ] **Step 5: Run them.** Expected: PASS.
- [ ] **Step 6: The checks.** `check-magos` adds
  `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go -C apps/magos build -o /dev/null .`.
  In `check.yml`, `cache-dependency-path` becomes `apps/magos/go.sum`.
- [ ] **Step 7: The docs.** ADR 0005 "The core keeps its data in SQLite
  through modernc.org/sqlite": the options of the spec (ncruces,
  mattn); the pinned `libc`; the limit of one connection; FTS5 for
  PDR 0008. In `docs/ARCHITECTURE.md`, *Layers*: "The data layer comes
  with SQLite (#9)" in place of #8, and the index gets ADR 0005.
- [ ] **Step 8: Run `make check` and commit:** `feat: keep the core's log in SQLite`.

---

### Task 6: `magos serve` and `magos servo`: flags, folders and locks

This task comes before the core and the Servo, so that each later task
compiles: they change only the body of `Run`.

**Files:**
- Modify: `apps/magos/main.go`, `apps/magos/main_test.go`, `CLAUDE.md`,
  `apps/magos/internal/core/core.go`, `apps/magos/internal/servo/servo.go`

**Interfaces:**
- Produces:
  - `type Config struct { Dir string; Log io.Writer; TestStop string }`
    and `func Run(ctx context.Context, cfg Config) error` in `core`;
  - `type Config struct { Dir string; Core string; Log io.Writer; Script bool }`
    and `func Run(ctx context.Context, cfg Config) error` in `servo`.
  - In this task each `Run` waits for `ctx` and returns nil, as now.
    `Dir` exists, and `main.go` holds its lock. Tasks 7 and 10 fill
    them.
  - `magos serve [--data <folder>]` and
    `magos servo [--data <folder>] [--core <socket>]`.

The behaviour:
- The usage, exactly:

```
Usage: magos <command> [flags]

Commands:
  serve  Run the core.
  servo  Run the Servo.
  help   Show this help.

Flags:
  serve --data <folder>
  servo --data <folder> --core <socket>
```

- The default of `--data` is `Magos/core` or `Magos/servo` under
  `os.UserConfigDir()`, and the default of `--core` is
  `Magos/core/magos.sock` there.
- A flag that the role does not take, or an argument after the flags,
  exits with 2 and `"magos serve" takes only --data <folder>.\nRun "magos help" for the flags.\n`;
  for the Servo, `"magos servo" takes only --data <folder> and --core <socket>.\n…`.
- The role makes its folder with the mode 0700, and takes a lock on
  `<folder>/lock` with `syscall.Flock` and `LOCK_EX|LOCK_NB`. When
  another process holds it, it exits with 1 and
  `Another core runs on <folder>.\nStop it, or give another --data.\n`
  (`Another Servo runs on …` for the Servo).
- `core.Config.TestStop` is `MAGOS_TEST_STOP`; `servo.Config.Script` is
  `MAGOS_SCRIPT_HARNESS == "1"`; `Log` is stderr.
- The lines "The core runs." and "Stop it with Ctrl-C." stay. When `Run`
  returns an error, the last line is `The core stopped: <error>.` and
  the exit code is 1.

- [ ] **Step 1: Write the failing tests**
  - `TestRoleRunsUntilSignal`: as now, with `--data` in a short folder
    from `os.MkdirTemp("/tmp", "mg")`, and for the Servo also `--core`
    to a socket that does not exist, so the Servo waits for the core.
  - `TestCallsWithoutARole`: the table with the new usage and the new
    messages of a wrong flag and of an argument after the flags.
  - `TestSecondRoleOnTheSameFolderStops`: a second `magos serve
    --data D` exits with 1 and `Another core runs on D.`; the same for
    `magos servo`.
  - `TestDefaultDataFolder`: with `HOME` (and `XDG_CONFIG_HOME` on
    Linux) set to a short temporary folder, `magos serve` makes
    `<os.UserConfigDir()>/Magos/core/lock`, and `magos servo` makes
    `<os.UserConfigDir()>/Magos/servo/lock`.
- [ ] **Step 2: Run them.** Run: `go -C apps/magos test -count=1 -run 'Role|Calls|Second|Default' .`
  Expected: FAIL.
- [ ] **Step 3: Implement the flags, the folders and the lock in
  `main.go`, and the two `Config` types with the new signature of
  `Run`.**
- [ ] **Step 4: Run them.** Expected: PASS.
- [ ] **Step 5: `CLAUDE.md`.** The run commands get their folders:
  `go -C apps/magos run . serve --data /tmp/magos/core` and
  `go -C apps/magos run . servo --data /tmp/magos/servo --core /tmp/magos/core/magos.sock`.
- [ ] **Step 6: Run `make check` and commit:** `feat: give the core and the Servo a data folder each, with a lock`.

---

### Task 7: The core: the socket, Servo events and client cursors

**Files:**
- Create: `apps/magos/internal/core/conn.go`, `servos.go`, `clients.go`,
  `core_test.go`
- Modify: `apps/magos/internal/core/core.go`, `apps/magos/main_test.go`
- Create: `docs/adr/0006-the-core-keeps-the-thread-as-it-is.md`
- Modify: `docs/ARCHITECTURE.md`

**Interfaces:**
- Consumes: `store` (Task 5), `protocol.NewReader`, `protocol.NewWriter`,
  `protocol.Fold`, and `Config` and `Run` of `core` (Task 6).
- Produces:
  - The body of `Run`: it returns nil when `ctx` ends, and the error
    that stops its start, as a socket path past the limit.
  - In the package, for Tasks 8 and 9: the type `core` with `mu
    sync.Mutex`, `overview protocol.Overview`, `servos
    map[uuid.UUID]*servoConn`, `func (c *core) addEntry(e
    protocol.LogEntry, servoSeq int64) (protocol.LogEntry, bool,
    error)`, which stores the entry, folds it into `overview` and wakes
    the client streams, and `func (c *core) finishReplay(servo
    uuid.UUID)`; and the type `conn` with `func (k *conn) send(m
    protocol.Message) bool`, which never blocks. `addEntry` returns
    `errTooLong` and stores nothing when the body is longer than
    `protocol.MaxBodyBytes` as JSON, so that each entry fits in a line;
    its callers refuse the event or the command.
  - Test helpers in `core_test.go`, for Tasks 7 to 9: `shortDir(t)
    string`, a folder from `os.MkdirTemp("/tmp", "mg")` that the test
    removes at its end, as a socket in `t.TempDir()` on macOS can pass
    103 bytes; `startCore(t, cfg) string`, which runs `Run` on
    `cfg.Dir`, a `shortDir`, and returns the socket path; and `dial(t,
    sock) *peer`, with `send(m)`, `next() protocol.Message` (5 s at
    most) and `closed() bool`. A test seeds the log before the core
    starts with `openStore`, `add` and `close`.
  - The log lines that Task 12 reads: `copy: event N of Servo <id> is
    stored already` and `stop: <point>`.

The behaviour:
- At the start, the core opens the store, folds the whole log into
  `overview`, and writes `servoLost` for each Servo that has a
  connected session in the overview. It removes `<Dir>/magos.sock`, listens there, and
  sets the mode to 0600. A path longer than 103 bytes stops `Run` with
  `the socket path <path> is N bytes, and macOS allows 103: give a shorter data folder`.
- Each connection writes through its own goroutine and a queue of 64
  messages. `send` closes the connection and logs it when the queue is
  full, so a slow client stops nobody else. The entry stream of a
  client waits for room in its own queue.
- The first message must be a `hello`, within 5 s. Another version
  gets `versionMismatch{version: 1, theirs: N}`, and the connection
  closes. A malformed line or a line past the limit closes only that
  connection, with a line in the log. Another unknown message is
  skipped, with a line in the log.
- A Servo's `hello` needs `servo`. A connection with the id of a
  connected Servo closes the older one. A connection writes
  `servoLost` only while it is the current connection of its Servo, so
  the older one writes none. The core answers `welcome{version, core,
  stored: servoAcked(id)}`, adds `servoConnected{live}`, and notes the
  sessions of that Servo that the overview holds at that moment. When
  `servoAcked(id)` reaches `last`, or at once when `last` is absent or
  not past `stored`, it calls `finishReplay`. When the connection
  closes, the core adds `servoLost`. The spec calls `stored` the last
  number that the core stored; here it also counts the events that the
  core refused or skipped (Task 5).
- `finishReplay` adds `sessionLost` for each session that it noted at
  the `hello`, that is not in its `live`, and that is not `done`,
  `failed`, `cancelled` or `lost`. A session dispatched after the
  `hello` is not in that `live`, and is not lost (Task 8). This narrows
  the rule of the spec, which a dispatch during the replay breaks.
  Task 8 adds the forwards to it.
- An `event`: `stopAt("beforeStore")`. It is refused, acked and not
  stored, with a line `refused: …` in the log, when its kind is one
  that only the core makes (`dispatched`, `sent`, `answered`,
  `cancelRequested`, `servoConnected`, `servoLost`, `sessionLost`),
  when a `LinkRef`, also an attachment, has a URL that is not `http`
  or `https`, when its session is not a session of this Servo, or when
  `addEntry` returns `errTooLong`. An `UnknownEventBody` is acked and
  skipped. A refused or skipped event gets `markAcked` before its ack.
  Else `addEntry` with `servo` and `session` set and `servoSeq` =
  `seq`. A copy logs the `copy:` line. After a new entry,
  `stopAt("afterStore")`. Then `ack{seq}`. The refusal of an event of
  a session of another Servo, or of no session, is past the two
  refusals of the spec: a Servo speaks only for its own sessions.
- `stopAt(point)`: when `cfg.TestStop == point`, it writes `stop:
  <point>` to the log, and calls `os.Exit(3)`. Task 12 tests it.
- A client's `hello`: `welcome{version, core, stored: 0, reset}`.
  `reset` is true when its cursor names another core or a number past
  `last()`. Then, or with no cursor, the stream starts at 1; else after
  the cursor. The stream reads pages of 500 from the store, and then
  waits for new entries.

- [ ] **Step 1: Write the failing tests**
  - `TestHelloOfAnotherVersion`: `hello{version: 2}` gets
    `VersionMismatch{Version: 1, Theirs: 2}`, and then the connection
    closes.
  - `TestSocketMode`: the socket has the mode 0600.
  - `TestSocketPathTooLong`: with a `Dir` that makes the path 104
    bytes, `Run` returns an error that holds `103`.
  - `TestStaleSocketIsReplaced`: a file at `magos.sock` before the
    start; a client still connects.
  - `TestEventIsStoredOnceAndAcked`: seed a `dispatched` of session S
    of Servo V. V sends event 1 of S, and gets `ack{1}`; a client gets
    the entry. V sends event 1 again: `ack{1}`, no second entry, and
    one `copy:` line in the log.
  - `TestRefusedEventsAreAckedNotStored`: a `dispatched` body, a
    `LinkRef` with `file:///etc/passwd`, a `Question` with such a link
    as its attachment, an event of a session of another Servo, an
    `AgentText` whose body is one byte past `MaxBodyBytes`, and a body
    `{"kind":"later"}`: each is acked, and none is in the log.
  - `TestWelcomeGivesStored`: after events 1 to 3 of V, a second
    connection of V gets `welcome{stored: 3}`, the first one closes, and
    the log has no `servoLost` between the two `servoConnected`.
  - `TestServoConnectedAndLost`: V's `hello{live: [S]}` adds
    `servoConnected{live: [S]}`; its close adds `servoLost`.
  - `TestServoShownConnectedAtStartIsLost`: seed a `dispatched` of S of
    V, with no `servoLost`; after the start, the log ends with
    `servoLost` of V, and S is not connected in the overview.
  - `TestSessionLostAfterReplay`: seed `dispatched` of S1, S2 and S3 of
    V, and V's events 1 to 3. V sends `hello{live: [S1], last: 5}` and
    gets `welcome{stored: 3}`; the log has no `sessionLost`. V sends
    event 4, a `text` of S1, and event 5, the `ended` of S2, which
    ended while the core was away. Then S3 gets `sessionLost`, and S1
    and S2 get none.
  - `TestReplayEndsAfterARefusedEvent`: seed `dispatched` of S1 and S2
    of V. V sends `hello{live: [S1, S2]}`, then event 1, a `LinkRef`
    of S1 with `file:///x`, which is acked and not stored, and closes.
    V sends `hello{live: [S1], last: 1}`, and gets `welcome{stored:
    1}`; S2 gets `sessionLost` with no event of V after the `hello`.
  - `TestCoreErrorStopsMagos`, in `apps/magos/main_test.go`: `magos
    serve --data D`, where `D/magos.sock` is 104 bytes, exits with 1,
    and its last line starts with `The core stopped: the socket path`.
  - `TestClientCursor`: with no cursor, the entries come from 1; a
    reconnect with `cursor{core, seq: 2}` gets them from 3, each once;
    a cursor with another core id, or with a number past the end, gets
    `reset: true` and the entries from 1.
  - `TestSlowClientDoesNotStopTheCore`: a client that never reads; V
    sends 2000 events of 1 KiB of text each; each one is acked within
    10 s, and another client gets all 2000 entries.
  - `TestBadLineClosesOnlyThatConnection`: one connection sends
    `{"t":` and another a line past the limit: both close, and a client
    still gets the next entries.
- [ ] **Step 2: Run them.** Run: `go -C apps/magos test -count=1 ./internal/core/`
  Expected: FAIL: `Config` is not defined.
- [ ] **Step 3: Implement `core.go`, `conn.go`, `servos.go` and `clients.go`.**
- [ ] **Step 4: Run them.** Expected: PASS.
- [ ] **Step 5: The docs.** ADR 0006 "The core keeps the text of a
  thread as it is, on the Mac of its session": the exception to I-4,
  the person's decision of 2026-11-28, and #61. In
  `docs/ARCHITECTURE.md`, I-4 gets its new text with the exception and
  `ADR: 0001, 0006.`, and the index gets ADR 0006.
- [ ] **Step 6: Run `make check` and commit:** `feat: let the core store Servo events and serve clients from their cursors`.

---

### Task 8: The core: commands and forwards

**Files:**
- Create: `apps/magos/internal/core/commands.go`, `commands_test.go`
- Modify: `apps/magos/internal/core/servos.go`, `core.go`

**Interfaces:**
- Consumes: the `core` and `conn` of Task 7, the `store` of Task 5.
- Produces: the outcomes and forwards below; `pending
  map[uuid.UUID]protocol.Message` in `core`: the `send`, `reply` and
  `stop` forwards that have no `taken` yet.

The behaviour, for `dispatch`, `send`, `answer` and `cancel`, each
under `c.mu`:
1. A command id that the log holds: `alreadyDone`, with its session for
   a dispatch.
2. An answer to a question that has an `answered`: `alreadyAnswered`.
3. The checks. Each failure is `refused`, with a reason, and nothing is
   stored:
   - a dispatch to a Servo that is not connected; with no Servo named,
     when no Servo or more than one is connected;
   - a send, an answer or a cancel for a session that does not exist,
     or that is `done`, `failed`, `cancelled` or `lost`;
   - an answer to a question that is not open in its session;
   - for a `Choice`: no option and no text; an option out of the list;
     more than one option when `multiple` is false; a text when
     `freeText` is false. For a `FreeText`: an option, or no text. An
     empty text counts as no text.
4. `addEntry` of `dispatched` (a new session id from `uuid.NewV7()`),
   `sent`, `answered` or `cancelRequested`, with `servo` and `session`
   set. `errTooLong` gives `refused`, with the reason `the message is
   too long`, and nothing is stored. Then `stopAt("afterDispatch")` or
   `stopAt("afterAnswer")`.
5. `result{done}`, with the session for a dispatch.
6. The forward: `start` goes at once. `send`, `reply` and `stop` join
   `pending`, and go at once when the Servo is connected and its
   replay is done.

A `taken` event takes its command out of `pending`. At the start, the
core fills `pending` from the log: each `sent`, `answered` and
`cancelRequested` with no `taken`. It never puts a `start` there.
`finishReplay` sends each pending forward of that Servo's live
sessions, in the order of the log.

- [ ] **Step 1: Write the failing tests**, with a fake Servo and two
  clients:
  - `TestDispatchStartsOnce`: dispatch D gets `done` with session S,
    and the Servo gets `start{D, S}`; D again gets `alreadyDone` with S,
    and no second `start`.
  - `TestDispatchRefused`: with no Servo, D gets `refused`, and the log
    holds no `dispatched`; once the Servo connects, the same D gets
    `done`. With two Servos and none named: `refused`. With a Servo
    named that is not connected: `refused`.
  - `TestCommandsAreForwarded`: after the Servo's `taken` and a
    `question`: `send` → `send`, `answer` → `reply` with the question,
    the options and the text, `cancel` → `stop`; each gets `done`, and
    the log has `sent`, `answered` and `cancelRequested`.
  - `TestAnswerChecks`: a table of the refusals of step 3, and a
    `Choice` with `freeText` that takes one option and a text together:
    `done`.
  - `TestSecondAnswer`: answer A1 `done`; A2 to the same question
    `alreadyAnswered`; A1 again `alreadyDone`.
  - `TestConcurrentAnswers`: 20 answers with 20 ids to one question,
    sent at the same moment over two connections: one `done`, 19
    `alreadyAnswered`, and one `answered` in the log.
  - `TestForwardsWaitForTheServo`: with the Servo away, a `send` gets
    `done` and no forward. The Servo connects with `last` past
    `stored`: the `send` comes after its events up to `last` are
    stored, and a forward with a `taken` in the log does not come
    again.
  - `TestStartIsNeverSentAgain`: seed a `dispatched` with no `taken`;
    the Servo connects without that session; the session gets
    `sessionLost`, and the Servo gets no `start`.
  - `TestAnswerToALostSession`: the session's `sessionLost` comes; an
    answer is `refused`, and the question is still open in the
    overview.
  - `TestDispatchDuringReplayIsNotLost`: seed `dispatched` of S0 and S9
    of V, and V's events 1 to 3 of S0. V sends `hello{live: [S0],
    last: 5}`. Before V sends events 4 and 5, both of S0, a client
    dispatches S to V: `done`, and V gets `start{S}`. After events 4
    and 5, S9 gets `sessionLost`, so the replay ended, and S gets none.
  - `TestTooLongIsRefused`: a `send` whose text makes its body one
    byte longer than `MaxBodyBytes`: `refused`, and the log holds no
    `sent`.
- [ ] **Step 2: Run them.** Run: `go -C apps/magos test -count=1 ./internal/core/`
  Expected: FAIL.
- [ ] **Step 3: Implement `commands.go`, and the forwards in `finishReplay`.**
- [ ] **Step 4: Run them.** Expected: PASS.
- [ ] **Step 5: Run `make check` and commit:** `feat: run each command of a client once, and forward it to the Servo`.

---

### Task 9: The core: fetch and parts

**Files:**
- Create: `apps/magos/internal/core/fetch.go`, `fetch_test.go`
- Modify: `apps/magos/internal/core/servos.go`, `clients.go`

**Interfaces:**
- Consumes: the `core`, `conn` and `servoConn` of Task 7.
- Produces: in `core`, `files map[uuid.UUID]uuid.UUID`, from the id of
  a file to its Servo, filled at the start and at each stored `FileRef`
  or `Question` with a file; and `fetches map[uuid.UUID]*fetch`.

The behaviour:
- A `fetch` is not stored, so a repeated id runs again.
- Its file must be in `files`, or its session in the overview; else
  `refused`. When the Servo of the file or the session is not
  connected: `unavailable`.
- Else the core sends that Servo a `fetch` with an id of its own, from
  `uuid.NewV7()`, and the same file or session. Each `part` with that
  id goes to the client with `send`, with the client's id in it. A
  part with an id that the core does not wait for is dropped. So the
  parts of a fetch that ended, as when its client went away and sent
  the same fetch again, never mix with the parts of the new one. After
  the part with `last`, the client gets `result{done}`, or
  `result{unavailable}` with the part's `error` as the reason.
- When that Servo goes away first, the client gets
  `result{unavailable, reason: "the Servo went away"}` at once. When the
  client goes away, its fetches end.
- A part goes through `send`, so a client that reads more slowly than
  the Servo sends fills its queue of 64 messages and is closed. Mark it
  in the code: `// ponytail: a fetch of more than 64 parts can close a
  slow client; flow control in the protocol when large files come
  (#50).`

- [ ] **Step 1: Write the failing tests**
  - `TestFetchPassesParts`: a seeded `FileRef` F of Servo V; a fetch of
    F reaches V; V sends two parts, the second with `last`; the client
    gets both, in order, and then `result{done}`.
  - `TestFetchHarnessLog`: a fetch of session S reaches V as `fetch{session: S}`.
  - `TestFetchRefusedAndUnavailable`: a file that the log does not
    hold: `refused`; F while V is away: `unavailable`.
  - `TestFetchServoGoesAwayMidway`: V sends one part and closes; the
    client gets `unavailable` within 1 s.
  - `TestFetchErrorOfTheServo`: V answers `part{last: true, error: "no
    such file"}`; the client gets `unavailable` with that reason.
  - `TestFetchAgainAfterAReconnect`: V sends one part of fetch F and
    waits; the client goes away, connects again, and sends F with the
    same id. V gets a second `fetch` with another id. V sends a part
    with the first id, and then the parts of the second: the client
    gets only the parts of the second, and `result{done}`.
- [ ] **Step 2: Run them.** Expected: FAIL.
- [ ] **Step 3: Implement `fetch.go`.**
- [ ] **Step 4: Run them.** Expected: PASS.
- [ ] **Step 5: Run `make check` and commit:** `feat: pass the bytes of a file or a harness log from the Servo to a client`.

---

### Task 10: The Servo: its link to the core

**Files:**
- Create: `apps/magos/internal/servo/link.go`, `servo_test.go`
- Modify: `apps/magos/internal/servo/servo.go`

**Interfaces:**
- Consumes: `protocol.NewReader`, `protocol.NewWriter`, the messages,
  and `Config` and `Run` of `servo` (Task 6).
- Produces:
  - The body of `Run`. `Core` is the path of the core's socket.
    `Script` is true when `MAGOS_SCRIPT_HARNESS=1`.
  - In the package, for Task 11 and the tests: `func newServo(cfg
    Config) (*servo, error)`, `func (s *servo) run(ctx
    context.Context) error`, `func (s *servo) emit(session uuid.UUID,
    body protocol.EventBody) bool` (true; false only in Task 11, when a
    body does not fit), `sessions map[uuid.UUID]*session`, and
    `func (s *servo) write(m protocol.Message) error`, for the parts of
    Task 11.

The behaviour:
- The id of the Servo is in `<Dir>/id`; the first start makes it with
  `uuid.NewV7()`.
- The link dials `Core`, and after a failure waits 100 ms, doubled up
  to 2 s, until `ctx` ends. On connect it sends `hello{role: servo,
  version: 1, servo: id, live: the ids of its sessions that have not
  ended, last}`.
  `last` is absent before its first number.
- The first `welcome` of the process sets the next number to `stored`
  + 1. After each `welcome`, the Servo drops the queued events up to
  `stored`, and sends the rest in order. It sends no event on a
  connection before its `welcome`. A `versionMismatch` makes `run`
  return `the core speaks version N, and this Servo 1`.
- `emit` gives the event the next number, puts it in the queue, and
  sends it when the link is up. An `ack` drops each event up to its
  number. No session, and so no event, exists before the first
  `welcome`, as a session starts only with a `start`.
- An unknown message is skipped, with a line in the log. A malformed
  line or a line past the limit from the core closes the connection,
  with a line in the log, and the link dials again.

- [ ] **Step 1: Write the failing tests**, with a fake core on a socket
  in a `shortDir(t)`, a copy of the helper of Task 7: a test package of
  their own for five lines is not worth it.
  - `TestBadLineFromTheCore`: the fake core answers the `hello` with
    `{"t":`; the Servo closes the connection, and a new `hello` comes.
  - `TestIDStays`: two Servos on one folder, one after the other, send
    the same `servo` id in their `hello`.
  - `TestNumbersStartAfterStored`: `welcome{stored: 41}`; three `emit`
    calls send events 42, 43 and 44.
  - `TestResendAfterWelcome`: events 1 to 3 with no ack; the fake core
    closes; a new one answers `welcome{stored: 2}` and gets only event
    3, and the `hello` before it had `last: 3`.
  - `TestAckDropsUpToIt`: `ack{2}` after events 1 to 3; at the next
    connect with `welcome{stored: 0}`, only event 3 comes again.
  - `TestConnectsWhenTheCoreComes`: no socket at first; the fake core
    listens after 300 ms; its `hello` comes within 2.5 s.
  - `TestVersionMismatchStops`: `run` returns an error that holds
    `version 2`.
- [ ] **Step 2: Run them.** Run: `go -C apps/magos test -count=1 ./internal/servo/`
  Expected: FAIL.
- [ ] **Step 3: Implement `servo.go` and `link.go`.**
- [ ] **Step 4: Run them.** Expected: PASS.
- [ ] **Step 5: Run `make check` and commit:** `feat: let the Servo number its events and send them again until their ack`.

---

### Task 11: The Servo: scripted sessions, files and fetch

**Files:**
- Create: `apps/magos/internal/servo/sessions.go`, `script.go`,
  `files.go`, `sessions_test.go`
- Modify: `apps/magos/internal/servo/link.go`

**Interfaces:**
- Consumes: `emit`, `write` and `sessions` of Task 10.
- Produces, for Task 12:

```go
// Step is one step of a scripted session. The prompt of a session of
// the harness "script" is a JSON array of steps.
type Step struct {
	Step    string           `json:"step"`             // text, tool, file, link, question, turn, end
	Text    string           `json:"text,omitzero"`    // text, question, end
	Name    string           `json:"name,omitzero"`    // tool
	Arg     string           `json:"arg,omitzero"`     // tool
	Output  string           `json:"output,omitzero"`  // tool
	Size    int64            `json:"size,omitzero"`    // file
	URL     string           `json:"url,omitzero"`     // link
	Title   string           `json:"title,omitzero"`   // link
	Header  string           `json:"header,omitzero"`  // question
	Choice  *protocol.Choice `json:"choice,omitzero"`  // question; absent for a text question
	Attach  bool             `json:"attach,omitzero"`  // question: attach the last file of the session
	Outcome protocol.Ending  `json:"outcome,omitzero"` // end
}
```

The behaviour:
- Each forward (`start`, `send`, `reply`, `stop`) first logs
  `got <kind> <id>`. An id that the process has seen is skipped. Else
  the Servo emits `taken{id}` for the session of the forward, and then
  acts on it. A forward for a session that the Servo does not hold is
  skipped, with a line in the log. A `send` or a `reply` that the
  script does not wait for is taken, logged, and changes nothing.
- `start` makes the session and runs its harness in a goroutine. With
  `Script` false, or a harness other than `script`, the session emits
  `ended{failed, "this Servo has no harness \"<name>\""}`. A prompt
  that is not a JSON array of steps gives `ended{failed, "the prompt is
  not a script: <error>"}`.
- The script emits `started{script, script}`, and then, step by step:
  - `text`: `AgentText`;
  - `tool`: `ToolCall{callId: "call-N", name, arg, input: "{}"}` and
    `ToolResult{callId, output, isError: false}`;
  - `file`: writes `<Dir>/files/<id>` of `size` bytes, byte i being
    `i % 251`, and emits `FileRef{id, name: "file-N.bin", mediaType:
    "application/octet-stream", size, sha256}` after the file is
    written;
  - `link`: `LinkRef{id, url, title}`;
  - `question`: `Question{id: uuid.NewV7(), header, text, form: the
    Choice, or FreeText with no choice, secret: false, attachments: the
    last FileRef of the session when attach is true, callId: "call-N"}`,
    and it waits for its `reply`;
  - `turn`: `TurnEnded`, and it waits for a `send`;
  - `end`: `Ended{outcome, text}`, and the session ends. Steps that end
    with no `end` give `Ended{done}`.
  A `stop` gives `Ended{cancelled, "stopped"}` at any step. Each step
  also goes as one line to `<Dir>/logs/<session>.txt`, the harness log.
- A `fetch` of a file reads `<Dir>/files/<id>`, and of a session reads
  `<Dir>/logs/<session>.txt`. The Servo sends parts of at most 1 MiB of
  data, the last one with `last: true`, also for an empty file. A file
  that it does not hold gives `part{last: true, error: "no such file"}`.
  A fetch is served on the connection that brought it: when that
  connection closes, the Servo stops sending its parts.
- `func fit(b protocol.EventBody) (protocol.EventBody, bool)`, which
  `emit` calls before it gives a number: when the body is longer than
  `MaxBodyBytes` as JSON, it cuts the longest of `AgentText.Text`,
  `ToolCall.Arg`, `ToolCall.Input`, `ToolResult.Output`,
  `Question.Text` and `Ended.Text`, then the next one, until the body
  fits. Each cut is at a UTF-8 border and ends with
  `\n[magos: cut N bytes]`, where N is the count of bytes that it cut.
  The ids, the options and the other fields stay. When no cut makes
  the body fit, fit returns false: `emit` logs the event, emits
  `Ended{failed, "an event of N bytes does not fit in a message"}` in
  its place, and returns false, and the script stops. So a session does
  not wait for a reply to a question that nobody sees. `emit` is then
  `func (s *servo) emit(session uuid.UUID, body protocol.EventBody) bool`.

- [ ] **Step 1: Write the failing tests**, with the fake core of Task 10:
  - `TestScriptRunsItsSteps`: `start` with `[text, tool, end done]`
    gives `taken`, `started`, `AgentText`, `ToolCall`, `ToolResult` and
    `Ended{done}`, in order, and the harness log has a line for each
    step.
  - `TestForwardIsTakenOnce`: the same `start` twice gives one `taken`
    and one session, and two `got start` lines.
  - `TestQuestionWaitsForItsReply`: `[question with a choice, end]`
    gives a `Question`, then nothing for 200 ms; `reply{options: [0],
    text: "c"}` gives `taken` and then `Ended`.
  - `TestTurnWaitsForAMessage`: `[turn, text "after", end]` gives
    `TurnEnded`; `send` gives `taken`, `AgentText{"after"}`, `Ended`.
  - `TestStopCancels`: `[turn]` and then `stop` give `taken` and
    `Ended{cancelled}`.
  - `TestNoScriptHarness`: with `Script` false, `start` gives `taken`
    and `Ended{failed}`.
  - `TestFileIsCopiedAndFetched`: `[file 3145728, question with attach,
    …]`: the `FileRef` has size 3145728 and the SHA-256 of
    `<Dir>/files/<id>`; the question's attachment is that `FileRef`; a
    fetch gives parts of at most 1 MiB of data each, only the last one
    with `last`, whose bytes have that SHA-256; a fetch of another id
    gives `part{last: true, error: "no such file"}`.
  - `TestFetchHarnessLog`: a fetch of the session gives its log text.
  - `TestHelloListsLiveSessions`: while a session waits at a `turn`, a
    new connection's `hello` lists it in `live`; after its `end`, the
    next `hello` does not.
  - `TestFitCutsTheLongestText`: a `ToolResult` of 17 MiB: the fitted
    body is at most `MaxBodyBytes` as JSON, `CallID` is the same, and
    the output ends with `[magos: cut N bytes]` with the right N. A
    `Question` with a text of 17 MiB keeps its id, its options and its
    `CallID`, and its text is cut. A `Question` whose options are 17
    MiB does not fit: fit returns false.
- [ ] **Step 2: Run them.** Run: `go -C apps/magos test -count=1 ./internal/servo/`
  Expected: FAIL.
- [ ] **Step 3: Implement `sessions.go`, `script.go` and `files.go`.**
- [ ] **Step 4: Run them.** Expected: PASS.
- [ ] **Step 5: Run `make check` and commit:** `feat: run scripted sessions in the Servo, with files and fetch`.

---

### Task 12: The test of two processes

**Files:**
- Modify: `apps/magos/main_test.go`
- Create: `packages/protocol/cases/two-processes.json` (recorded)
- Create: `docs/adr/0003-control-protocol-v1.md`
- Modify: `docs/ARCHITECTURE.md`, `docs/adr/0001-one-go-program-and-native-apps.md`,
  `docs/pdr/0016-commercial-version.md`, `docs/pdr/0018-thread.md`,
  `docs/PRODUCT.md`, `README.md`

**Interfaces:**
- Consumes: the binary of the test as `magos serve` and `magos servo`
  (`MAGOS_RUN_MAIN=1`, as `TestRoleRunsUntilSignal`), `servo.Step`,
  `protocol.Fold`, the log lines `copy:`, `stop:` and `got start`, and
  the exit code 3 of `stopAt`.
- Produces: `TestTwoProcesses`, and the flag `-record-cases`, which
  writes `packages/protocol/cases/two-processes.json`.

The test keeps the folders short: `os.MkdirTemp("/tmp", "mg")`, with
`core` and `servo` in it. Its client type connects, keeps its cursor and
its entries, fails on an entry whose number is not the one after its
last, connects again with its cursor when the core goes away, and sends
again each command that has no result, with the same id. Each wait
lasts at most 10 s. At each stop, the test checks the exit code 3 and
the line `stop: <point>` in the core's output. Before each dispatch, it
waits for the `servoConnected` of the core and the Servo that run now,
as a dispatch with no Servo is refused.

The scenario, in this order:
1. Start the core with `MAGOS_TEST_STOP=beforeStore`, and the Servo with
   `MAGOS_SCRIPT_HARNESS=1`. Clients A and B connect.
2. A dispatches S1: `text`, `tool`, `file` of 1024 bytes, `question`
   with a choice of two options, the first recommended, `freeText`
   true, and `attach`, then `end` done. The core exits with 3 when the
   Servo's first event comes.
3. Start the core with `MAGOS_TEST_STOP=afterStore`. It exits with 3
   after it stores the first event that the Servo sends again.
4. Start the core with no stop. A and B connect again. S1 waits at its
   question.
5. Kill the core with SIGKILL, and start it with
   `MAGOS_TEST_STOP=afterAnswer`. A answers with option 0 and the text
   "a comment", with id X. The core exits with 3.
6. Start the core with no stop. A sends X again: `alreadyDone`. B
   answers with id Y: `alreadyAnswered`. S1 ends `done`.
7. Kill the core with SIGKILL, and start it with
   `MAGOS_TEST_STOP=afterDispatch`. A dispatches S4, `[end]`, with id
   D. The core exits with 3.
8. Start the core with no stop. A sends D again: `alreadyDone`, with
   S4. S4 gets `sessionLost`.
9. A dispatches S2: `file` of 20971520 bytes, a text `question`,
   `turn`, `end` done. A fetches the file: the parts hold 20971520
   bytes with the SHA-256 of its event, and the result is `done`. A
   answers the question with the text "the Magos team". At the turn S2
   is `waiting`; A sends "go on", and S2 ends `done`.
10. A dispatches S5: `text`, `turn`. While S5 waits at its turn, kill
    the Servo with SIGKILL, and wait for its `servoLost`. A fetches the
    file of S2: `unavailable`. Start the Servo again on its folder. S5
    gets `sessionLost`.
11. A dispatches S3: `text`, `tool`, `end` done. While S3 runs, B
    closes its connection and connects again with its cursor. S3 ends
    `done`.
12. A client C connects with no cursor, and reads the whole log.
13. Stop the core and the Servo with SIGTERM.

At the end:
- In `core.db`, opened by the test after the stop, the Servo's numbers
  run from 1 to N, each once.
- The output of the cores has no `copy:` line, and the output of the
  Servos has each `got start <id>` line at most once.
- S1, S2 and S3 are `done`, and S4 and S5 are `lost`.
- Each question of S1 and S2 has one `answered`. Each `dispatched`,
  `sent`, `answered` and `cancelRequested` of S1, S2 and S3 has
  exactly one `taken` with its command id.
- The overviews of A, B and C, and the fold of the log in `core.db`,
  are equal, by `protocol.Marshal`.
- The core's folder holds only `core.db`, `core.db-wal`, `core.db-shm`,
  `magos.sock` and `lock`, or fewer of them; the Servo's folder holds
  only `id`, `lock`, `files` and `logs` (I-3).
- With `-record-cases`, C's entries and its overview go to
  `packages/protocol/cases/two-processes.json`.

- [ ] **Step 1: Write `TestTwoProcesses`.**
- [ ] **Step 2: Run it.** Run: `go -C apps/magos test -count=1 -run TestTwoProcesses .`
  Expected: PASS. A failure here is a defect of Tasks 6 to 11: fix it
  there, with its own test, and run this test again.
- [ ] **Step 3: Record the case.** Run:
  `go -C apps/magos test -count=1 -run TestTwoProcesses . -record-cases`
  Expected: `packages/protocol/cases/two-processes.json` exists, and
  `make check` passes, so Go and Swift give its overview.
- [ ] **Step 4: The docs.**
  - ADR 0003 "Control protocol v1: one JSON object a line, cursors and
    command ids": the rules of v1, `hello` and `welcome`, the numbers
    and the acks, the cursors, the command ids and their outcomes, the
    forwards, the parts; it amends the text of I-3.
  - `docs/ARCHITECTURE.md`: the bird's-eye view says that the core and
    the Servo talk through protocol v1; *Cross-cutting concerns* gets
    the rules of the protocol (the size limit, equal versions, skip
    what is unknown, ids and times); I-3 names the socket as the one
    shared file, gets `ADR: 0001, 0003.`, and its "Review only, until
    the test of #9." becomes "Its test: `TestTwoProcesses` in
    `apps/magos/main_test.go`." That is no `Check:` line, as
    `invariants.sh` runs only `grep`, `lines` and `files`. The index
    gets ADR 0003.
  - ADR 0001: the Confirmation sentence "I-3 is review only until the
    test of #9 …" now names `TestTwoProcesses`, with a line under
    `## Updates` that gives the old words.
  - PDR 0018 and PDR 0016 each get `## Checked` with one line,
    `- 2026-11-28 #9: <what the check showed>`: for 0018, the one path
    to the harness log in M1, the thread that opens with no Servo, and
    a comment with the chosen options; for 0016, the rule that a side
    skips what it does not know.
  - Q-1 in `docs/PRODUCT.md` also asks whether the core may copy the
    harness log of a session, or serve it through the core.
  - `README.md`: the status says that the core and the Servo talk
    through protocol v1, and that the Mac app opens one window.
- [ ] **Step 5: Run `make check` and commit:** `test: run the core and the Servo as two processes through four stops and a restart`.

---

## After the last task

- `make check` on the branch.
- `craft:review-loop` on the whole branch, then the pull request with
  `--assignee @me` and `Closes #9`, as `craft:github` says.
