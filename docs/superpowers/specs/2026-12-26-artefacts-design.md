# Artefacts: mockups, sites and images with versions and notes (#50)

- Date: 2026-12-26
- Issue: #50 Research: make artefacts a strength of Magos: mockups, images
  and sites with versions and notes
- Status: approved by the owner on 2026-12-26

This is the result of a research. It names the kinds of artefacts, says
what Magos gives for each, and sets their order. Each part is built by an
issue of its own, with its own design where this one leaves a question.

## The start of the feature

**Problem:** The result of a design step is a file or a page outside
Magos. The person cannot compare its versions, mark a place in it or say
which version is approved, and the next step of the task does not know.

**Touches:**

- `apps/magos/internal/servo/script.go:145-149`: the only code that emits
  a `file` or a `link` event is the scripted harness of the tests. A real
  session cannot hand over a file.
- `apps/magos/internal/servo/files.go:29` `filePath` and `:76` `fetch`:
  the copy of a file on the Servo, and its bytes by request.
- `packages/protocol/schema.json`: `FileRef`, `LinkRef`, `Question`,
  `Option`, `Attachment`.
- `apps/magos/internal/core/connectors.json`: the connectors as data;
  GitHub is the only one.
- `apps/magos/internal/servo/claude.go:20` `claudeArgs`: what keeps the
  person's own setup out of a session (ADR 0012).
- The page of a task (#15), the screens of an agent (#109), the settings
  page (#115).

## The product report

The full depth: two readers, Fable and Codex, each with a web search and
neither with the other's answer.

**Verdict:** do it another way (Fable and Codex)

**Why:**

- The strength is a contract and a review of Magos, not an integration
  with each tool. PDR 0027 keeps the name of a service out of the code.
- A chat with a preview beside it is no advantage: Claude has canvases,
  comments and exports. What stays open is the way of an approved version
  and its notes across harnesses, tools and steps (Codex). None of the
  skills and tools that the readers found joins versions, pinned notes and
  a task (Fable).
- The demand that the repository shows is small and real: 3 of the 20
  design specs before this one link a canvas on claude.ai, and 3 sketch
  files are HTML. None links Figma, Paper or pen.dev. This counts the
  owner only.

**Options:**

1. (recommended) The hand-over, the review of HTML mockups, one outside
   tool as a test, then sites, then images.
2. One outside tool first, with no review of our own. Dropped: a real
   session has no way to hand its result over.
3. Nothing until M1 closes. This spec costs M1 no code, and its issues
   wait in M2 or later.

**Readers disagree:**

- The first outside tool: Fable took pen.dev, as it runs with no open app;
  Codex took Paper. The owner chose Figma.
- The licence terms: Codex named the clauses against a competing service
  as a conflict. The owner does not see one: the agent does in the tool
  what the person does by hand, under the person's account. The question
  joins Q-1: it stops the first release for other people, and no work
  before it.

**Rests on:** an HTML file with notes is enough for the owner's design
steps. Cheapest test: the next mockup with a sketch skill and Plannotator
in a plain session, and a count of the notes that needed a canvas.

**Could not assess:** whether the sign-in to a remote MCP server holds in
an isolated session of Magos. The issue of Figma tests it first.

## The owner's decisions

On 2026-12-26:

1. Magos does not care which design tool is used. Each one is connected
   through a connector and is a first-class citizen.
2. Magos remembers the preference: "use this tool when it is there", "we
   do not use Figma", "only HTML".
3. Magos perhaps also gets a tool of its own: HTML mockups with comments
   on them, and their export. With the yes to this design, it does.
4. A browser inside Magos comes later: the person clicks a place on the
   running page and says what is wrong.
5. A few tools come first, and the rest wait. The first outside tool is
   Figma.
6. Each action works in the chat. When the person asks for a mockup and no
   tool is chosen, the agent asks the first time: it offers the tools that
   can be connected and Magos's own, and the sign-in when the tool needs
   one, as cards in the chat. The same settings also have a place in the
   app, for the workspace and for the project.

Before that, in #15 and #9: the person talks about an artefact beside it;
the page of a task shows its artefacts; a picture of an option, and a note
of an answer that is pinned to a place in an attachment, come as optional
fields of protocol v1. Part 2 adds both. That note has the same form as a
note on a version.

## Goals

- An agent on any harness hands over a mockup or an image in one way,
  whatever tool made it.
- The person compares versions, pins notes and approves one version, in
  Magos.
- A later step of the task, on another harness, reads the approved version
  and its notes with no copy by hand.
- A new design tool is a skill and a connection, with no release of Magos.

## Non-goals

- An editor of drawings: the agent draws, or the outside tool does.
- One set of drawing commands for all tools.
- Comments by several people. A service for files.
- The change of a mockup into code by Magos itself: a step of the task
  does it.
- The versions of the documents that a session writes: #49.

## Anti-goals

- A second canvas that competes with Figma.
- An approval that points to something that can change.
- A tool that Magos changes silently when the preferred one fails.

## Approaches

1. **A thin contract, and a skill for each tool** (chosen). Magos has a
   few MCP tools for the result. A skill says how a service does the work.
   A new service needs no code; its quality rests on its skill.
2. **An adapter in Magos for each service.** Each one is reliable, but
   each is code that names a service, against PDR 0027, and each change of
   a service is a release.
3. **No contract: the agent uses each MCP server as it comes.** It costs
   nothing, but versions, notes and the approval stay in each service, and
   the next step cannot find them.

## The contract

The same for each tool. A site differs in who makes its versions (*Site*).
What the person asks, and who does what:

| The person says | The same for all | Each tool's own |
| --- | --- | --- |
| "Make a mockup" | The agent hands over a version | How to draw it |
| "Collect the comments" | A list of notes: text, place, version | Where the comments are |
| "Build it from the mockup" | The approved version and its notes | How to read the details |

### An artefact and its versions

- An **artefact** belongs to a task. It has an id, a kind (`mockup`,
  `site` or `image`), a title, and its versions.
- A **version** never changes. It has a number, its items and, when the
  source is a service, a link to it. A new hand-over with the id of an
  artefact adds a version.
- An **item** is one artboard, one state or one variant: a title, a file
  and the width that it is made for. The file is an HTML file with all its
  parts inside, or a picture.
- A version from a service holds a picture or an HTML export of each item,
  made at the hand-over, so that a later change in the service does not
  change what the person saw. A mockup or an image with only a link is
  allowed: its version has no item. It shows that it has no comparison, no
  pinned notes and no approval.
- A version from a service also keeps the id of each item in the service
  and, when the service gives one, the id of its revision. They place the
  comments that come later.
- The agent makes the versions of a mockup and an image. Those of a site
  come in another way (*Site*).

### Notes

- A **note** belongs to one version. It has a text and a place, or no
  place when it is on the whole version.
- The place on a picture is a point or a rectangle, as shares of its width
  and height. The place in HTML also has the selector of the element, its
  visible text and the width of the view.
- The person writes several notes, then sends them together, as one
  message to the agent that started the task: the person writes to no
  session of a step (#15). #41 brings that agent, so the notes need #41.
  While the task is paused, it still answers and no step runs. When the
  steps are ended, it decides whether a new step is needed.
- Notes stay on the version where they were made. A new version starts
  with none, and the earlier version keeps its own beside it.
- A comment made in a service comes in as a note, with the mark of its
  source. Magos writes no note back to the service. The note goes to the
  newest version that was handed over before the comment was made, or to
  the first version when the comment is older than all, on the item with
  the same id in the service. Figma gives a place only where it has one;
  with none, the note is on the item or on the whole version. When the
  item changed there after the hand-over, or the skill cannot tell, the
  note says so. When no item matches, the note is on the whole version,
  with the link to the comment. A comment comes in once.

### The approval

The person approves one version of a mockup or an image. A site has no
approval: the merge question of its task is that, or, in a task with no
repository, the person's words in the talk. An approval names the version,
never the artefact alone, and the item too when the items are variants. A
later approval replaces it. A new version does not take the approval over.
A tap on an option with a picture (#9) answers a question; it approves
nothing.

### Magos's MCP tools

- Hand over a version: the artefact or a new one, the kind, the title, the
  items, the link. The Servo copies the files before the event goes out,
  as for each `file` event.
- Read the notes of a version, and add the notes that come from a service.
- Read the approved version, with its files, its notes and the chosen
  variant.

A session reaches only the artefacts of its own task. The Servo runs the
server of these tools for each session, as it starts the harness. A
hand-over and a note from a service go to the core as events, so they wait
for the core as each event does. A read needs a new request from the Servo
to the core, which protocol v1 does not have; with no core, it fails with
a plain text to the agent. The names of the tools and their fields are for
the issue that builds them. #41 brings the first MCP tool of Magos into a
session; the one that comes first builds the server, and the other extends
it.

## The kinds

### 1. Mockup

- **What Magos gives:** the artboards of a version side by side, or one at
  full size; two versions side by side; links between the items of a
  version, for a flow that can be clicked; pinned notes; the approval; the
  export, as the files of a version saved to a folder.
- **Who draws:** an agent with any skill, as HTML. Magos recommends no
  skill in its code. `asabirov/sketch-skill` (Apache-2.0) is a good first
  item of the library: it draws layout and behaviour, and collects no
  notes.
- **What an approval means:** the version is the reference for the next
  step. Whether it settles the layout or the look is for the title or a
  note: a sketch settles no colour.
- **Unlike a chat app's artifacts:** the mockup belongs to the task. Its
  approved version and notes go to the step that writes the code, also on
  another harness.

### 2. Site

- **What Magos gives:** the running page of a task in a browser inside
  Magos, at the width of a desktop and of a phone. The person clicks an
  element and writes what is wrong.
- **What a note carries:** the address, the selector, the HTML and the
  computed CSS of the element, a picture of it, and its source line when
  the page has a source map.
- **Who makes a version:** the agent hands over the site once, as its
  address, when the page runs. The artefact then has no version yet. When
  the person sends notes, the app makes a version from the pictures of the
  page at that moment, by a command to the core. The pictures are the
  record. The commit of the folder is a hint beside them, with a mark when
  the folder has changes with no commit. With the Servo away, the app
  keeps the notes unsent and says why.
- **How the pictures reach the Servo:** in parts, from the app through the
  core, as a fetch goes the other way. The core passes them on and stores
  none. Protocol v1 has no such message. The first of #90 and this kind
  that needs it builds it.
- **Unlike a chat app's artifacts:** it is the real page from the folder
  of the task, not a copy. Orca marks elements in this way too; its docs
  name no tie to a version.
- **Limits:** a page on `localhost` opens only on the computer of its
  session until M3 (#21).

### 3. Image

- **What Magos gives:** the variants side by side, and a note on a
  rectangle for a change to one region.
- **Who draws:** a tool of the harness, or a connected one. The built-in
  tool of Codex works with no API key. Its skill sends an exact mask to
  the mode that needs a key, so in the first version a region is words and
  a rectangle, not a promise that the rest stays the same.
- **Unlike a chat app's artifacts:** the chosen variant goes into the
  repository by a step of the same task.

## Where the person sees it

- The page of a task lists its artefacts (#15). A hand-over also shows as
  a card in the talk of the task: a picture, the title, the number of the
  version. The card of a site has its title and its address until its
  first version.
- An artefact opens as a page inside the agent's tab, as a screen does
  (#109, PDR 0026). ‹ goes back.
- The talk is the talk of the task, for each of the three kinds. Its field
  stands under the artefact, and the agent's last answer above the field,
  as under a screen (#109). A message from there names the version that is
  open, or the address of a site.
- With the source in a service, the page has a button that opens it there.

**The view language of #20.** An artefact is not A2UI: a mockup must show
any design, not only the catalog. They share the card: a component of the
catalog shows an artefact by its id. #109 can use the same list of
versions for a screen.

**HTML of an agent is not trusted.** The app shows it in WebKit
(`WebPage`, macOS 26), from a scheme of its own, with a store that keeps
nothing, no network and no way to call the app. The SDK has a handler of
URL schemes, a call of JavaScript for the element under a click, and a
picture of the page. The browser of the kind Site needs the network, so it
is a view with other rules, and shares only the notes. The issue of the
mockups writes the ADR.

## Where artefacts are kept

- The Servo keeps the files, as it keeps each file of an event today. The
  removal of a task's folder does not touch them.
- The core keeps the artefact, its versions, notes and approval, in its
  log: they are what each client must see the same.
- Bytes come to the Servo in two ways: from a session at a hand-over, and
  from the app for a site.
- The core keeps no copy of the bytes in M2. The core and its one Servo
  are on the same Mac, so a copy gives nothing. With a second computer or
  a core on a VPS, a copy lets a file open while that computer is off:
  that is for #21.
- Magos runs no service for files.
- Versions grow with no limit. As a scale: 10 artefacts a day with 5
  versions of 2 MB give about 36 GB in a year. The issue of the hand-over
  sets a limit for one version, and the size is measured before a rule for
  removal comes.

## The connection of a design tool

- In the words of PDR 0027, Figma's MCP server is a tool. With the
  person's account and the granted files it is a connector. A skill says
  how to use it for the contract above.
- **How it reaches a session:** as a plugin of Magos's library, with the
  MCP server and the skill inside, added from a link (ADR 0017). That is
  the one way today to connect a tool in Magos with no release: a
  connector is an entry of `connectors.json`, which the core embeds, and
  its fields are those of a git host. Such a plugin has no grant: the
  agent reaches each file that the person's account reaches, and the app
  says so. This goes around PDR 0009, "access is granted per resource,
  never to a whole app", until part 4.
- **The connector**, with an account and granted files, is an issue of its
  own (part 4), as it serves mail or a calendar as much as Figma.
- First-class means the same place to connect it, the same way to choose
  it and the same hand-over. It does not mean the same abilities. The
  skill says plainly what its service cannot do.
- HTML needs no connector and is always there.

What Magos has for a connection today, and what it lacks:

| | Has | Lacks |
| --- | --- | --- |
| The core | Grants of a path for any connector (ADR 0009); the library of skills and plugins (ADR 0017) | A connector that is not a git host; a connector added with no release |
| The settings page of a workspace and a project | Two groups: repositories (#37), skills and plugins (#94) | Other services, and the state of a sign-in |
| The sign-in | Nothing: `gh` and the harnesses have their own | A way to start the sign-in of an MCP server from the app, with the login kept by the harness (I-4) |
| The chat | Cards of questions, in work (#15) | A card that connects a tool, and a tool of Magos for the agent to offer it. #115 plans both for a skill, a plugin and a repository |

What the readers found on 2026-12-26, from the vendors' docs, with no test
in a session of Magos:

| Tool | Reads and writes | With no person present | Comments |
| --- | --- | --- | --- |
| [Figma](https://developers.figma.com/docs/figma-mcp-server/) | Both, by its remote server. A write outside drafts needs a Full seat | After a sign-in in a browser; approved clients only, Claude Code and Codex among them | Read, with a place where Figma has one |
| [Paper](https://paper.design/docs/mcp) | Both | The remote server, in early access, after a sign-in | In the app; a read by MCP is not documented |
| [pen.dev](https://docs.pencil.dev/for-developers/pen-cli) | Both | Yes, by its CLI with a key | A tool reads them, as both readers said; the check of this design found no such tool in the docs |
| [Penpot](https://help.penpot.app/mcp/) | Both | No: a tab with the file stays open | In its plugin API |
| [Google Stitch](https://github.com/google-labs-code/stitch-sdk) | Makes and edits screens | With an API key; failures are reported | None found |
| [Claude's canvas](https://code.claude.com/docs/en/artifacts) | Both, from Claude Code | Not from a session of Magos as it starts today (ADR 0012) | In its page |

### Figma as the test of the contract

Figma's server lets in approved clients only. Magos starts the unmodified
CLI of each harness (I-5), so the client is Claude Code or Codex.

The test passes when, in a session that Magos started:

1. the sign-in that the person made once for that harness still holds,
   also after a restart of the Mac;
2. the agent makes a frame in a file of the person and hands over a
   picture of it with its link;
3. a comment made in Figma comes in as a note, with its place where Figma
   gives one;
4. a step on the other harness builds from the approved version;
5. no code of Magos names Figma.

Point 1 comes first, as it can stop the rest. Until part 4, the person
signs in outside the app, in a terminal, as with `claude mcp login`.
Whether a sign-in made there reaches the server of a plugin in a session
of Magos is what point 1 finds out. Magos never reads or keeps the login
(I-4): the harness keeps it. A Codex session gets items of the library
only after #133.

## The preference

- It is a rule in the person's words, on the settings page of the
  workspace or of the project (PDR 0013, #115). It is no grant (PDR 0009)
  and no memory (#34).
- It is text that the agent reads. Magos delivers it and does not enforce
  it, as Magos knows no tool by name. A tool that must not be used at all
  is not connected. Two ways in stay open: the `.mcp.json` of the
  checkout, and, until #133, the person's own Codex setup (ADR 0012).
- The order: the words in the task, then the project, then the workspace.
- "Only HTML" forbids the others. "Paper when it is there" allows another
  one after a question.
- With no rule, the agent asks at the first mockup, with HTML first as the
  choice that needs no connection. The answer becomes the rule. In part 3
  this is a question as any other (#15). The card that connects a tool
  with its sign-in comes with part 4.
- The agent checks before the work that the tool answers. When it is
  missing or fails, the agent asks, with HTML as one option. The last
  version stays as it is.
- Until #115: a line in the instruction file of the repository, which a
  session in its checkout reads. The agent writes it with the person's
  yes, as a change of the task, so the person sees it in the diff. A task
  with no repository has only the words in the task, so the agent asks
  again there. With #115, the rule stands on the page, with Undo.

## The order, and the issues

| | Issue | Work | Needs | Milestone |
| --- | --- | --- | --- | --- |
| 1 | #170 | The hand-over: an artefact with versions, from a real session of Claude Code and of Codex, shown on the page of its task | #15; shares the MCP server with #41 | M2 |
| 2 | #171 | Mockups: compare, click through, pin notes, approve, export; a picture of an option and a pinned note of an answer | 1, #41 | M2 |
| 3 | #172 | Figma through the contract, as a plugin of the library, and the preference as a rule | 2; #133 for Codex; #115 for the page | M2 |
| 4 | #173 | Connect a service with its sign-in: on the settings page, and from a card in the chat | 3; #115 for the page and the card | M2 |
| 5 | #174 | Sites: the browser in Magos | 2 | M2 |
| 6 | #175 | Images: variants and a region | 2, and a real task that makes images | Later |

Put off, each with what brings it back:

- Paper, pen.dev, Penpot, Stitch: a person asks for it. Then it is a skill
  and a connection.
- Claude's canvas: a session of Magos may load it (ADR 0012).
- The copy of the bytes in the core: #21.

## How we know it works

Five real tasks with a design step, after part 2. Each has two versions,
three pinned notes and one approved version, and its code is written by
the other harness. It works when all 15 notes reach the right version, and
at least four of the five tasks need no note typed again. When fewer than
three are better than an HTML file with Plannotator, parts 5 and 6 wait.

## Docs

- PDR 0030, new: "Artefacts belong to a task, and Magos keeps their
  versions, notes and approval", with the kinds and their order.
- PDR 0026: the page of an artefact in the agent's tab. PDR 0009: a line
  in *Got in the way*.
- PDR 0011, the line on artefacts. `PRODUCT.md`: Q-7 gets its answer, and
  Q-1 the terms of the design tools.
- `ARCHITECTURE.md`: none, as no code changes.

## Settled in the check of this design

Two readers, Fable and Codex, read the draft with no view of the talk.
These are the author's calls on their questions, not the owner's words:
where a comment of a service goes, who gets the notes, that a site has no
approval and who makes its versions, where the MCP server of Magos runs,
that a design tool comes first as a plugin of the library with no grant,
and that Magos does not enforce the preference.

## Left to the builder

The names and the fields of the messages and the tools, the layout inside
the page of an artefact, and the split into files. The look of each page
is for a mockup in its issue.
