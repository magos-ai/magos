# 0003 Control protocol v1: one JSON object a line, cursors and command ids

- Status: accepted
- Date: 2026-11-28

## Updates

- 2026-12-02 #16: Consequences. Was: "The core folds its whole log at each start, and a client with no cursor reads the whole log. #16 measures when that gets slow."
- 2026-12-03 #8: Decision. Was: "A client sends `dispatch`, `send`, `answer`, `cancel` and `fetch`, each with an id that the client makes. Each command gets one `result`, with one of these outcomes:", "`alreadyDone`: the log holds the id. A dispatch gets its session again." and "`done`: the core stored the entry of the command, with its id, or a fetch got its last part. It does not say that the Servo has the command.", before the commands of ADR 0009.
- 2026-12-04 #10: Consequences. Was: "#13 keeps the socket of the live core out of a session in the checkout of Magos."
- 2026-12-18 #37: Decision, *The command ids and their outcomes*. Was: "`addWorkspace`, `addProject`, `addGrant` and `removeGrant`."
- 2026-12-18 #37: Decision, *The parts*. Was: "A file or the harness log of a session goes by request. The client sends `fetch`, and the core forwards it to the Servo."
- 2026-12-18 #94: Decision. Was: "and the commands of ADR 0009: `addWorkspace`, `addProject`, `addGrant`, `removeGrant` and `changeGrant`." and "`unavailable`: a fetch did not get all its bytes (below)."
- 2026-12-18 #14: Decision, *The numbers and the acks*. Was: "The Servo numbers its events from the `stored` of the first welcome of its process."
- 2026-12-18 #14: Consequences. Was: "The queue of the Servo is in memory. A stop of the Servo loses the events that have no ack, and its live sessions are lost (#14)."
- 2026-12-18 #14: Confirmation. Was: "The core stops at the four points of `MAGOS_TEST_STOP` and by SIGKILL twice, and the Servo stops by SIGKILL once."
- 2026-12-18 #14: Options considered. One option added: the numbers from the `stored` of the first welcome alone.
- 2026-12-18 #14: Decision, *`hello` and `welcome`*. Two sentences added: the Servo keeps the id of the core of its welcome, and a welcome of another core makes it drop its runs and its queue.
- 2026-12-18 #14: Decision, *The replay*. One sentence added: the forwards go in turns, and a new send, reply or stop of a client goes after them.
- 2026-12-18 #94: Decision, *Items stay in v1*. Was: "`Hello.extensions`, the `extensions` of `Workspace`, `Project`, `Dispatched` and `Start`, and the messages `addExtension`, `removeExtension`, `inspect` and `inspected` are new optional fields and kinds, which an older peer skips."
- 2026-12-25 #151: Decision, *The log and the cursors*, *The command ids and their outcomes* and *The forwards*. Was: no entry, command or forward of a pause, no `readTask` and no `changeSettings`; "The core forwards each command that it stored to the Servo of its session: `start`, `send`, `reply` or `stop`, with the id of the command." and "A send, a reply or a stop waits in the core until its taken".
- 2026-12-29 #41: Decision, *`hello` and `welcome`*. One item added: the role `session`.
- 2026-12-29 #41: Decision, *The log and the cursors*. Was: "and for a pause `taskPaused`, `taskContinued`, `paused` and `continued` (ADR 0019)."
- 2026-12-29 #41: Decision, *The command ids and their outcomes*. Two sentences added: the commands of a session, and `unavailable` for its dispatch.
- 2026-12-29 #41: Decision, *The forwards*. Was: no word on a command that goes to no Servo.

## Context

The core, the Servo and the apps talk through one versioned control
protocol (ADR 0001). In #9 the core and the Servo run as two processes
on one Mac, and the clients read the log of the core. A stop of the
core at a bad moment must lose no event, store no event twice, run no
command twice and take no second answer to a question. The iPhone app
(#26) and a remote core (#21) will change the transport, not the
messages.

The spike of #3 had `hello`, `welcome`, numbered events and acks.
After a `kill -9` of the core, the new core got each of the 83 events
on the Mac and each of the 80 on Linux exactly once. But one line of
JSON had no size limit, the versions had no rule, a client had no
cursor, and a command had no id. So a dispatch that came twice would
start a second paid session.

I-3 says that the core and the Servo share no files. The socket is in
the data folder of the core, and the Servo opens it by its path. So the
socket is a file that both open. The owner chose the scope of #9, one
local working slice in M1, on 2026-11-28.

## Options considered

- The protocol of the spike, with a size limit, equal versions, cursors
  for the clients and an id for each command: chosen.
- The protocol of the spike as it was: a dispatch that comes twice
  starts a second paid session, and a client that connects again gets
  each entry again.
- The contract only, with no core and no Servo that use it: I-3 stays
  unchecked, and M1 cannot close.
- Commands for the library of #94 as one more kind of `fetch`: dropped,
  as an item is kept and listed in the welcome, which a fetch is not.
- The socket in a third folder, outside the data folders of the core
  and of the Servo: it is still a file that both open.
- The Servo numbers its events from the `stored` of the first welcome
  of its process alone: dropped in #14. A Servo that restarts with
  events in `servo.db` that the core has not stored would give their
  numbers again to new events (ADR 0018).

## Decision

We will connect the core, the Servo and the clients through protocol
v1.

- **One JSON object a line**, ended by `\n`, over the Unix socket
  `magos.sock` in the data folder of the core, with the mode 0600. A
  line is at most `MaxMessageBytes`, 16 MiB, without its `\n`. A side
  closes the connection on a longer line, and never sends one. The
  Servo cuts the texts of an event that does not fit, the longest
  first, and marks each cut. When no cut makes the event fit, its
  session ends as failed. A file never goes inside an event: its bytes
  go in parts (below).
- **Equal versions.** The side that connects sends `hello` first, with
  its role and its version. With another version, the core answers
  `versionMismatch`, with both versions, and closes the connection. A
  change that an older side reads wrong raises the version. An
  optional field does not.
- **A side skips what it does not know:** a field, a message kind or a
  body kind (PDR 0016). The core and the Servo log each message kind and
  body kind that they skip, and skip a field with no log line, as in v1
  equal versions send no unknown field. A side does not skip an unknown
  value of an enum: Go keeps it as a string, and Swift cannot decode the
  message that holds it. In v1, equal versions send no unknown value:
  the core and the Servo send only the values of the schema. The iPhone
  app (#26) and a remote core (#21) look at this again, with the rule of
  equal versions.
- **Ids and times.** Ids are UUIDs, as strings. The core makes UUIDv7.
  A client makes the ids of its commands, and the Servo the ids of its
  files, links and questions. A time is milliseconds since the Unix
  epoch, by the clock of the process that made the event.
- **`hello` and `welcome`.** The hello of a Servo gives its id, its
  live sessions, and `last`, the last number that it gave an event. The
  welcome to it gives `stored`: the highest number of that Servo that
  the core stored, refused or skipped. The hello of a client gives its
  cursor: the id of the core and the number of its last entry. The
  welcome to it says `reset` when the cursor names another core or a
  number past the end of the log. Then the client reads from the first
  entry. A hello with the id of a connected Servo closes the older
  connection of that Servo. The Servo keeps the id of the core of its
  welcome. A welcome of another core makes it drop its runs and its
  queue (ADR 0018).
- **A session** connects with the role `session` and its id, for the tools
  of the agent of a task (ADR 0022). Its welcome holds no overview, and it
  gets no entry of the log, only the results of its commands.
- **The numbers and the acks.** The first welcome of a Servo process
  gives its next number: one past the higher of `stored` and the `last`
  that its `servo.db` keeps (ADR 0018). The core stores each
  event once for each Servo and number, and answers `ack` with its
  number. An event that the core holds already is a copy: the core acks
  it, and logs `copy: …`. An ack covers each number up to it. After
  each welcome, the Servo drops each event up to `stored` and sends the
  rest in order. The core acks an event of a kind that it does not
  know, and skips it.
  It acks and refuses an event, and logs `refused: …`, for:
  - a kind that only the core makes;
  - a link that is not `http` or `https`, also as an attachment of a
    question;
  - a session that is not a session of this Servo;
  - a number below 1;
  - a body longer than `MaxBodyBytes` as JSON;
  - a body that the core cannot read back.
- **The log and the cursors.** The core numbers its log from 1. The log
  holds the events of the Servos and the entries that the core makes:
  `dispatched`, `sent`, `answered`, `cancelRequested`,
  `servoConnected`, `servoLost` and `sessionLost`, for a pause
  `taskPaused`, `taskContinued`, `paused` and `continued` (ADR 0019),
  and `taskNamed`. The core also makes a `sent` itself, with the last text
  of a step for the agent of its task (ADR 0022).
  The core sends a
  client each entry after its cursor, and then each new entry. So a
  client that connects again gets each entry once, with no gap.
- **The command ids and their outcomes.** A client sends `dispatch`,
  `send`, `answer`, `cancel`, `fetch` and `inspect`, and the commands
  of ADR 0009 and ADR 0017: `addWorkspace`, `addProject`, `addGrant`,
  `removeGrant`, `changeGrant`, `addExtension` and `removeExtension`,
  and those of ADR 0019: `pauseTask`, `continueTask`, `readTask` and
  `changeSettings`. A session sends `dispatch`, `send` and `nameTask`. Each
  command has an id that the client makes. Each command gets one
  `result`, with one of these outcomes:
  - `alreadyDone`: the log holds the id. A dispatch gets its session
    again. For an add of ADR 0009, the table of its kind holds the id.
    For `removeGrant`, the grant is removed already. For `changeGrant`,
    the grant has that hint already. For `changeSettings`, the table of
    the settings holds the id, and another client can have changed them
    since: the client keeps the value of the welcome.
  - `alreadyAnswered`: the question has an answer.
  - `refused`: the core cannot take the command now. It stores nothing,
    and the result gives the reason. So the same id can be done later.
  - `done`: the core stored the entry of the command, with its id, or
    a fetch got its last part. It does not say that the Servo has the
    command. For an add of ADR 0009, the core stored its row. For
    `removeGrant`, the core removed the grant. For `changeGrant`, the
    core set the hint. For `changeSettings`, the core stored the settings.
    For `readTask`, the client has each entry up to the request; the core
    stores nothing, and the same id runs again.
  - `unavailable`: a fetch did not get all its bytes (below). An
    `inspect` has it too, when no Servo can answer: none connected, or
    one whose hello has no `extensions`. A `dispatch` of a session has it
    while its Servo is not connected: the core stores nothing, and the
    session sends the command again.

  An `inspect` goes to a Servo as a fetch does, with an id of the core's.
  The Servo answers `inspected`, and the core passes it to the client
  with the client's id, then sends `done`, or `unavailable` with the
  error of the Servo. A `part` for an inspection is dropped. `refused`
  is a source, a path, a ref or a `from` that the core checks and
  refuses. `inspect` is no stored command: the same id runs again.

  A client sends again each command that has no result, with the same
  id, after it connects again. The core runs one command at a time, so
  the first answer to a question wins. The core does not store a fetch:
  a fetch with the same id runs again.
- **The forwards.** The core forwards each command that it stored to
  the Servo of its session: `start`, `send`, `reply` or `stop`, with
  the id of the command. The name of a task goes to no Servo. A pause of a task gives one `pause` for each of
  its steps that has not ended, and its end one `continue`, each with an
  id that the core makes. The Servo sends `taken` with that id, and
  skips an id that its process has seen. A `start` goes once, right
  after the core stores its dispatch, and never again. A send, a
  reply, a stop, a pause or a continue waits in the core until its taken, and the replay sends it
  again (below).
- **The replay.** After a welcome, the replay of a Servo ends when the
  core has stored, refused or skipped each event up to the `last` of
  the hello. Then each session of that Servo that the log held at the
  hello, that the hello does not list as live, and that has not ended,
  gets `sessionLost`. After that, the core sends the forwards that wait
  for the sessions in the hello's `live`, and for the sessions that
  this connection started. They go in turns, as the queue of the
  connection has room, and a new send, reply or stop of a client goes
  after them (#14). A session that the replay makes lost gets none.
- **The parts.** A file or the harness log of a session goes by
  request, and so does the list of the paths of a connector (#37). The
  client sends `fetch`, and the core forwards it to the Servo. A fetch
  names one file, one session or one connector. For a connector, the
  core forwards the list command of its entry (ADR 0009) in
  `Fetch.command` to the Servo with the lowest id, and a client that
  sends a command is refused. The Servo runs it in the folder of its
  data, with the login `PATH` (ADR 0012), for at most 60 s, and sends
  its stdout in one part; an output over 1 MiB, a missing binary or a
  failed run gives a part with the reason, as the first line of its
  stderr. The Servo sends the bytes in `part` messages, each with at
  most 1 MiB of data and the id of the fetch, and marks the last one. A
  part has no number, no ack and no place in the log. The core passes
  each part to the client, and keeps none. The result comes after the
  last part: `done`, or `unavailable` when the Servo is not connected,
  goes away, or cannot read the bytes. The client checks a file against
  the SHA-256 of its event.
- **Items stay in v1.** `Hello.extensions`, the `extensions` of
  `Workspace`, `Project`, `Dispatched` and `Start`, the messages
  `addExtension`, `removeExtension`, `inspect` and `inspected`, the
  `ref` and `kind` of `Extension` and `AddExtension`, the `ref` and
  `ahead` of `Inspected`, and the `webCommit` and `webTag` of
  `Connector` are new optional fields and kinds, which an older peer
  skips. An `inspect` with no ref now reads the last release of the
  source (ADR 0017); a Servo from before #94 reads the head of the
  default branch and answers with no `ref` and no `ahead`: the app shows
  the commit that it read with no release, and offers no update. The
  core sends
  items only to a Servo that names the harness in its hello, so no older
  Servo reads them. The version stays 1 (ADR 0017).
- **I-3, amended.** The socket is the one file that the core and the
  Servo share. It is in the data folder of the core, and the Servo gets
  its path as an argument.

## Consequences

Good:

- A stop of the core at each of four points loses no event, stores no
  event twice, runs no command twice and takes no second answer.
  `TestTwoProcesses` shows it with two processes (#9).
- A dispatch that comes twice never starts a second paid session, also
  when the core stops after it stores a dispatch and before it sends
  its `start`.
- A file larger than a message goes through the same socket, in parts,
  with no second server and no second login.
- The Servo keeps its queue and its runs in `servo.db`. A stop of the
  Servo loses no event that it stored, and its live sessions resume
  (ADR 0018).
- The iPhone app (#26) and a remote core (#21) can change the transport
  and keep the messages.

Bad:

- The core folds its whole log at each start, in place, and a client
  with no cursor and no overview reads the whole log. #16 measured it:
  ADR 0008 gives the numbers and the overview at connect.
- A dispatch with no connected Servo is refused, not kept for later.
  The routines of PDR 0010 look at this again.
- The parts have no flow control. A fetch of more than 32 parts can
  close the connection of a slow client (#50).
- The versions must be equal, so a client that updates apart from the
  core cannot talk to it. The iPhone app (#26) and a remote core (#21)
  look at this rule again.
- In M1 each process of the macOS user can connect to the socket, also
  a session (ADR 0001). A session gets `MAGOS_SESSION`, and with it
  `magos` takes no default folder, so a session in the checkout of Magos
  does not reach the live core by mistake (#13, ADR 0012). A session
  that wants to reach the socket still can (#24).

## Invariants

I-3, amended.

## Confirmation

`TestTwoProcesses` in `apps/magos/main_test.go` runs the core and the
Servo as two processes. The core stops five times at the four points
of `MAGOS_TEST_STOP` and three times by SIGKILL, and the Servo stops
twice by SIGKILL. The test checks the log, the outcomes of the
commands, the overviews of three clients, and the files in the folder
of each role (I-3). `make check-magos` runs it on Linux and on macOS.
The Go test and the Swift test of the fold read the case that it
records, `packages/protocol/cases/two-processes.json`.
