# Start a task from an agent's chat, and show its live talk (#15)

**Problem:** the owner cannot run a task in Magos: the app has no field to
write in, its page of a task shows five facts and no talk, and a question
of the agent can be read but not answered.

**Touches:** `apps/mac/Sources/Magos/Window/AgentPane.swift:7` the centre
of an agent, and `:55` the stand-in for the page of a task;
`apps/mac/Sources/Magos/Window/MainView.swift:187` the view of each page,
and `:214` the centre; `apps/mac/Sources/Magos/Helper/CoreLink.swift:49`
`send`, and `:204` the messages of the core, which drops a `taskEntry`
today; `apps/mac/Sources/Magos/Sessions/SessionStore.swift:74` `take`, which
folds each entry; `apps/mac/Sources/Magos/Sessions/SessionDisplay.swift:10`
the state words; `apps/mac/Sources/Magos/Workspaces/ResourceList.swift:23`
`kind`, which tells one repository from an organization;
`packages/protocol/schema.json:17` `Dispatch`, `Send`, `Answer`, `Cancel`,
and `ReadTask` with `TaskEntry`, which are all there.

**Verdict:** do it, in a smaller form. Both readers of `craft:product`
(Opus and Codex, on 2026-12-26, each with a web search) said that the page
is worth building now. On 2026-12-27 the owner cut it to what unblocks the
work.

- The gain: today no task runs in Magos at all, and #41, #17, #63, #90 and
  #185 wait for this page.
- The measure: in the owner's 29 terminal sessions that started with only an
  issue number, the medians are 4 messages of the person, 3 question cards,
  31 texts of the agent and 169 tool calls. The page must ask for no more
  than those 4 messages and 3 answers.
- **Readers disagree:** Codex wanted the filter over the talk now, Opus
  later. It is later, in #186. The question whether an update of the
  protocol is needed for the end of a pause is settled: not here, only with
  a second step (#41).

**Rests on:** `claude -p` on the person's own plan, which draws on the
normal limits of the plan (Anthropic's help page, read on 2026-12-27); and
craft as an item of Magos's library, as nothing that the person installed
reaches a session (PDR 0005).

**Main risk:** an agent asks in plain text, without a card. In 80 terminal
sessions, 110 of 1,012 turns ended so. *A reply waits until it is seen*
below is for this.

**Touches decisions:** PDR 0018, 0026, 0029, 0006 and 0027. See *Records*.

## What the owner decided

- The person writes to the agent of a project, as "#23". That starts a new
  task and opens its page (2026-12-24).
- The person never picks a repository, a harness or a model by hand
  (2026-12-26).
- No more work for the person than in Claude Code in a terminal, and the
  whole process is visible (2026-12-27).
- No flow is nailed into the code or the protocol. The page knows no plan,
  no kind of step, no review and no pull request (2026-12-27).
- A stop is a pause (PDR 0029). The person always talks to one agent.
- First the field, the live talk, the question cards, the pause and the
  finish. The filter and the details of the log come later (2026-12-27).

## Goals

1. A task of this repository runs in Magos from "#N" to a merged pull
   request with no terminal.
2. At any moment the page says what the agent does now, or what it waits
   for.
3. An answer takes one key when the person agrees with the recommendation.
4. After the end of the work, the person can leave: the task says
   "Replied", counts nowhere once it was seen, and stays open. Magos never
   guesses that a task is finished (PDR 0029), and Finish Task is there for
   a person who wants it closed.

## Not here

| What | Where |
| --- | --- |
| The filter, the output of a tool call, the harness's own log | #186 |
| A step on another harness, and the talk of a task with several steps | #41 |
| The repository when a project has several | #89 |
| Images in a message | #90 |
| The questions of a workspace in one feed | #63 |
| Artefacts on the page | #170 |
| The name of a task that starts from "#23" | #41 |
| A talk of the project with no task; topics | #105 |
| The process that a replied task keeps, about 350 MB for Claude Code | #128 |
| An adapted craft | #185: here craft runs as it is |

## The screens

The canvas, first row: https://claude.ai/artifact/Er3eiAS1PaWLugGKW4KKi4

### The chat of an agent

- The character stays in the centre with its state line, as now. Under it,
  at the foot of the window, stands the field "Message Shop".
- Return or ↑ sends. ⇧Return and ⌥Return make a new line. The field grows
  up to 8 lines, and then it scrolls.
- One line under the field says where the task works and what it sees:

| The grants | The line |
| --- | --- |
| One repository | Works in acme/shop. The agent sees everything that you can see on this Mac. |
| Several, or a whole organization | Starts in an empty folder: this project has more than one repository. The agent sees … |
| None | Starts in an empty folder. The agent sees … |
| One that the list does not know | Starts in an empty folder: acme/shop is not in the list of repositories. The agent sees … |
| No list came | Starts in an empty folder: the list of repositories did not come. The agent sees … |

- The grants are the project's own, or the workspace's when the project has
  none. The app takes a repository only when there is exactly one grant, and
  the list of its connector says that it is one repository
  (`ResourceList.kind`). A list that does not know the grant can mean an
  organization with no repository or a public repository of somebody else,
  so the app does not guess: the line says it before the person sends.
- The chat loads the list when it opens; today only the settings page does.
  While the first one is on its way, the line says "Looking for the
  repository…" and nothing can be sent, so no message starts in an empty
  folder by surprise. A list from before stays in use while a new one
  comes. With no Servo online the core refuses the read at once, so the chat
  loads the list again when a Servo connects.
- A sent message becomes a `dispatch` on the harness `claude`. When its
  result comes, the page of the new task opens. The field is empty
  from the send on. When the core refuses it, the text comes back into the
  field, unless the person wrote on, with the reason under it.
- "Other" has no agent, so it has no field. Nor has an agent of a project
  beside its main one: `Dispatch` cannot name it, and nothing makes one yet.
- At the main agent of a workspace, the line says "this workspace" in place
  of "this project".

### The page of a task

From the top: the title of the task in the toolbar, the talk, the state
line, the field. The column is at most 680 pt wide, in the middle.

**The talk** has six kinds of rows:

| Row | From | How it shows |
| --- | --- | --- |
| The person's message | `dispatched`, `sent` | A grey bubble at the right |
| The agent's text | `text` | In full, as Markdown |
| Actions | the `toolCall`s between two other rows | One grey line: "14 actions · 3 min". A click opens the list, one line for each call: its name and its main argument; one that failed says so |
| The live action | the `toolCall` that runs while the agent works, the last one of several | A spinner, the call, and the count: "Grep card_token · 4 actions". Before the first call, and after a pause until the next one, "Working" |
| A question with its answer | `question`, `answered` | The question in grey, the answer under it in semibold. An open question shows in the field, not here |
| A note | `ended` with a failure, `sessionLost`, `link`, `file` | The reason, a link, or the name of the file |

- The talk opens at its end. New rows keep it at the end, unless the person
  scrolled up.
- Text can be selected. A link of `http` or `https` opens in the browser,
  and no other link does anything. Nothing is loaded from the network, and
  HTML shows as code: the text of an agent can hold what somebody else
  chose. See *The Markdown library*.
- The answer to a secret question shows as "Answered".

**The state line** says the state, the time since the start, and the
repository: "Working · 12 min · acme/shop". With no repository, "no
repository". At its end, ⋯ holds Finish Task; it shows only when there is
something in it.

| State | When | At the end of the field |
| --- | --- | --- |
| Working | A turn runs | ■ Pause while the field is empty, ↑ while it has text. Esc pauses too: wherever the focus is while the field is empty, and from the field while it has text |
| Waiting for you | A question is open | Answer |
| Replied | The turn ended with no question | ↑ |
| Paused | The task is paused | Continue while the field is empty, ↑ while it has text. With an open question: Answer |
| Finishing… | After Finish Task, until the session ends | No field |
| Done, Failed, Cancelled, Lost | The session ended | No field. The last row of the talk says why it failed |

- A message during the work goes to the agent at once, as in a terminal.
- **A message to a paused task goes on with it.** The app sends the message
  first and then `continueTask`: the message wakes the session, and the
  second command takes the pause off the task. **An answer does the same:**
  the card of an open question stays during a pause, and Answer sends
  `answer` and then `continueTask`.
- **Finish Task** shows when no turn runs. It sends `cancel` for each step
  that has not ended, and then, for a paused task, `continueTask`: else the
  task stays "Paused" for good. No sheet asks again, as it is two clicks
  away. The same command joins the menus of a row on the list page. The
  Servo gives the end: Done for a task that replied, and Cancelled for one
  whose work was cut or whose question had no answer. Until that end comes,
  the page and the rows say "Finishing…" and offer no pause, as a pause
  would stay on the task after its end. `SessionStore` keeps this for the
  run of the app, as the core has no such state.
- When the computer of the session is not connected, the state line says
  "Its computer is not connected". Everything can still be sent: the core
  keeps it, and the computer gets it when it is back.
- With no link to the core, the bar over the content says so, as now, and
  the page keeps its talk. The text stays in the field, and nothing can be
  sent until the link is back.
- While the talk loads, a spinner stands in its place.

### A question

The question takes the place over the field, in the same frame, so it never
scrolls away, and the field answers it.

- Each option shows its label, its description and "Recommended".
- The recommended option is picked at the start, so Return takes it. With no
  mark, nothing is picked. A click picks another one, or takes the pick
  away. A question of several choices takes several picks.
- The text of the field goes with the pick as its comment, or alone as the
  person's own answer. With no pick and no text, Answer is disabled.
- When a question comes while the field has text, nothing is picked: the
  text was meant for the agent, so it goes alone.
- The card takes no key for its first second, so a Return that was meant
  for a message does not answer it.
- A question that takes no free text has a field that takes none. A question
  with no options has only the field. A secret one hides what is typed.
- Several open questions come one at a time, with "1 of 3".
- The core can refuse an answer or say that it was answered already: the
  first shows its reason, the second just takes the card away.
- The pick stays while the person looks at another page. The text of a
  secret answer leaves the field with its question, as the next field is a
  plain one.
- **Accepted:** Claude Code can take a question back, and the protocol has
  no event for that. The card then stays until it is answered, the agent
  does not get the answer, and the task can say "Working" until the next
  message. The page sends no message while a question is open, so the usual
  way to it is closed.

### A reply waits until it is seen

Today a task whose agent ended its turn shows "waiting for you" for ever.
Now it shows "Replied", and it counts as waiting only until the person has
seen it.

- Seen means: its page is open in the key window. The app then keeps, in
  `UserDefaults`, the number of the last entry of the task. A `turnEnded`
  with a higher number is a new reply.
- The overview does not tell a new reply from an old one, so after each
  welcome the app reads each replied or paused task that has such a mark
  from that number (`readTask`). A reply that came while the app was closed is then unseen.
- An unseen reply has the accent colour, stands among the tasks that wait,
  and counts in the tray and in the state of the agent, as today. A seen one
  is grey, stands with the working ones, and counts nowhere.
- A question counts until it has an answer. The notifications stay as they
  are: one for each question, none for a reply.

## The code

No change of the core, the Servo or the protocol.

- **`Talk/`**, a new area of the target, as `Sessions/` is one:
  - `Talk.swift`: the value of a talk. `add(_ entry:)` folds one entry into
    its rows. It skips an entry whose number is not over the last one, so a
    second read does no harm. It keeps no output of a tool. Pure, and tested
    with entries of the case files of the protocol.
  - `TalkStore.swift`: the talk of the open page. It sends `readTask` from
    the last number that it has, holds the live entries of the task until
    the result comes, and then adds them. From the moment that the link ends
    it holds them again, and reads again after the welcome: an entry added
    before the end of that read would hide the missed ones.
  - `TaskPage.swift`: the page. The stand-in in `AgentPane.swift` goes.
  - `MessageField.swift`: the field, for the chat and the page.
  - `QuestionCard.swift`, with the pure value of what is picked and what
    `Answer` it makes.
- `CoreLink` gives each `taskEntry` to the talk that waits for it, as it
  gives a `part` to its fetch.
- `SessionStore` sends the new commands, hands each live entry on, and keeps
  the marks of the seen replies.
- `MarkdownBody.swift` in `Talk/`: the only file that knows the library.
- In M1 a task of the app has one step. The talk is the one of the first
  session of the task, the agent that the person talks to. The rows of other
  steps come with #41.

**The gate:** I-10 and I-11 hold: no Swift code names a service or a skill
set; whether a grant is one repository comes from the data of the connector.
I-4 is touched: the text of a session can hold a login, and a picture or a
script that a stranger put into that text could carry it out. The cleaning
below keeps it.

### The Markdown library

MarkdownView (LiYanan2004) at the exact version 3.1.0, in its `MarkdownText`
mode. The owner chose it on 2026-12-04 over Textual, after a build with four
real texts in both. SwiftUI's `Text` draws no lists, tables or code
blocks, and with TextKit we would write the converter ourselves.

- **The text is cleaned before it is drawn.** As it comes, the library opens
  an HTML block in a web view with scripts on, loads the pictures of the
  text from the network, and lets AppKit open a link of any scheme (read in
  the source of 3.1.0 on 2026-12-27; the links were not tried). So
  a `MarkupRewriter` of swift-markdown changes the parsed document, and
  `MarkdownText` draws only that:

  | In the text | After |
  | --- | --- |
  | An HTML block, and HTML in a line | The same characters, as code |
  | A picture | Its alternative text |
  | A link that is not `http` or `https` | Its text |

  `Package.swift` names swift-markdown for it. The rewriter has tests with
  hostile texts, and the rule goes into the ADR.
- The cleaned document of a row is made once, outside `body`, with
  `Document(parsing:)`. The library gives a `MarkdownParseResult` only inside
  `MarkdownReader`, so the row sets its public `document` to the kept one.
- The fonts of the library follow the text size of the app
  (`contentFont`).
- 3.1.0 of 2026-12-22, MIT, brings swift-markdown and its swift-cmark, RichText,
  and Highlightr with highlight.js. `make app` copies the licence of each, as
  it does Rive's. The trait
  `LaTeX`, on by default, is off, so SwiftMath is not linked. Highlightr had
  its last release on 2025-06-18, so the colours of code are the part most
  likely to break: then the code blocks lose their colours, and nothing else.
- The build of 2026-12-04 is repeated on 3.1.0 before the rest is built on
  it: selection over paragraphs, Tab to the field, a change of the width
  while text is selected, and the hostile texts with the network watched.
- It needs an ADR: a new external dependency.

## Approaches

1. **The app folds the talk from the entries of the core.** Picked. The
   protocol has all of it since #151. The iPhone app (#26) will need the
   same fold: `Talk.swift` then moves to `packages/protocol`, as it imports
   nothing of the app.
2. The core folds the talk and sends rows. The iPhone app gets it for free,
   but each change of the look of the talk is a change of the protocol and
   of two programs.
3. Approach 1 in two pull requests. The owner took its first half as this
   issue, with the pause and the finish, and left the filter and the log
   to #186.

Rejected for the look: a card for each step, a plan with "Run?", and a
filter, as the first mockup had them. The owner found it unclear, as it
showed the inside of Magos. And a second field inside the question card: one
page has one field.

## Records, in the same pull request

- **PDR 0027:** a process is a skill of the library that a project or a
  workspace connects. A skill that leads the work is adapted to Magos
  (#185); an applied one goes to the harness as it is. The plan is the
  agent's own: Magos stores none. A scenario says what a process must leave
  behind, and serves to check it.
- **PDR 0006:** the agent asks for each step through a tool of Magos, and
  Magos asks no "Run?" of its own.
- **PDR 0018:** the actions as one line, the question over the field; the
  output and the log with #186.
- **PDR 0026:** the chat has the field; the state "Replied".
- **PDR 0029:** a reply waits until it is seen; Finish Task.
- **ADR 0021**, new: the Markdown library. **ADR 0013:** the character stays
  in the centre, and no message carries one.

## Tests

- The cleaning: an HTML block with a script, HTML in a line, a picture, a
  link with `file:`, `javascript:` and an app's own scheme, each also inside
  a quote, a list and a table.
- `Talk`: each kind of row; a run of calls that a text, a question or the
  end of a turn closes; a failed call, which the case files lack; two
  questions of one call; the same entries twice; an entry of another
  session.
- The answer: the recommended pick, no mark, several choices, a comment, own
  words alone, a text that was there first, a question with no free text, a
  secret one, the first second.
- The repository of a start: one, several, an organization, none, the
  project's before the workspace's, one that the list does not know, a list
  that did not come, and one that comes when a Servo connects.
- The commands: a message to a paused task gives `send` and then
  `continueTask`, and an answer gives `answer` and then `continueTask`; a
  finish gives `cancel` and, when paused, `continueTask`.
- The seen replies: seen, works again, replied again; replied while the app
  was closed; the order of the panel and the count of the tray.
- `TalkStore`: a live entry that comes before the end of the read; a link
  that breaks, with entries missed and a live one before the second read
  ends.

## Order of the work

1. The Markdown build of 2026-12-04 again, on 3.1.0.
2. The field, the talk and the question. Then one real task of this
   repository runs on the branch, with craft from the library, before
   anything else is built.
3. What that task shows, then the pause, the finish and the seen replies.

## Done when

- On the owner's Mac, "#N" of this repository goes to a merged pull request
  in Magos, with no terminal, with no more messages and answers than the
  same work takes in Claude Code.
- A question is answered with Return alone, with another pick, with a
  comment, and in own words.
- Pause, a message, and the work goes on with it. Finish Task closes a
  paused task and a replied one.
- A restart of the app, of the core and of the Servo in the middle of a task
  loses no row of the talk.
- A talk with 1,000 actions and 100 texts opens within a second on the
  owner's Mac, with 3 MB of outputs in its entries, the most in 81 sessions,
  and scrolls with no visible stop.
- A text with HTML, a script and a picture sends nothing to the network.
- `make check` passes.

## Left to the builder

- Where ⋯ stands, if the state line gets too narrow. Not in the toolbar
  before a look at the rail: a toolbar item of the outer view makes macOS 27
  draw the toolbar as a bar over it (`MainView.swift`, the inspector).
- How `MessageField` and `QuestionCard` share the frame.
- The symbols of the rows, from SF Symbols.
