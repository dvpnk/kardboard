# Agents on a board: concept

**Status:** Draft v0, for discussion. Everything in
[the order of building](#order-of-building) is built. It describes how
coding agents work cards on a board of today: Markdown files in Git, no
server, no database, no accounts.

This document explains the idea and the reasons. What exactly the files
look like and what each command does is in [spec.md](spec.md), and where
the two differ, spec.md applies. What a server would add later is in
[platform.md](platform.md).

## The idea in one picture

```mermaid
flowchart LR
  person["Person<br/>kard or kard ui"]
  repo[("Board repository")]
  agent["Agent<br/>started by you, anywhere"]

  person -- "assign, comment, move" --> repo
  agent -- "kard list: what is queued for me?" --> repo
  agent -- "kard show: card and prompts" --> repo
  agent -- "comment, ask, move on" --> repo
```

A person assigns a card to an agent. The agent looks at the board, reads
the card and what its column asks for, does the work, and moves the card
on or asks.

**kard is the board, not the foreman.** It starts no agent and watches
none. How an agent runs is yours to decide: Claude Code in a loop on a VPS,
a cron job, another tool, a script. All it needs is `kard` and the Git
access the machine has anyway.

**Nothing new to learn.** There are no runs and no claims. An agent works
with what the board already has: a card is assigned to it, lies in a
column, and is moved on when the work there is done. Only talking on a
card is added.

## What is added

| Part | What it is |
|---|---|
| `agents` and `agent` in `board.yaml` | which names are agents, and what each column asks of them |
| `activity/<card>.md` | what was said about a card, one file next to the columns |
| `kard comment`, `kard ask` | writing to the activity |
| `files/<card>/`, `kard attach`, `kard detach` | screenshots and other files of a card |
| `archive/<month>/<card>/`, `kard archive`, `kard restore` | finished cards, out of the way |
| the state of a card | `queued` or `waiting`, worked out from the files |
| `kard list --state`, `kard show --json` | an agent finds its cards and reads what to do |
| the page | shows state and activity, takes comments |

Agents on several machines need a board with `sync: push`. On one machine
every sync mode works.

## `board.yaml`

```yaml
agents: [vps-1, laptop]

agent:
  prompt: |
    This project is the customer portal. Read CLAUDE.md first.
    Never push to main.

columns:
  - id: planning
    title: Planning
    agent:
      next: plan_review
      prompt: |
        Cards here are not fully defined. Read the code the card is about
        and write a plan into the card: what changes, in which files, what
        is open. Change nothing in the project. Ask if something decides
        the approach.
  - id: plan_review
    title: Plan review
  - id: working_on
    title: In progress
    doing: true
    agent:
      next: review
      prompt: |
        Build what the card's plan says, on a branch of its own. Run the
        tests. Open a pull request and name it in a comment.
  - id: review
    title: Review
  - id: done
    title: Done
    done: true
```

| Key | Required | Meaning |
|---|---|---|
| `agents` | no | the names that are agents, written like any `person` |
| `agent.prompt` on the board | no | for every card an agent works: the project and its rules |
| `agent` on a column | no | agents work cards in this column |
| `agent.next` | yes, with `agent` | the column the agent moves the card to when it is done here |
| `agent.prompt` on a column | no | what a card in this column asks of the agent |

A column without `agent` belongs to people. A card of an agent waits there
until a person moves it.

**kard hands the prompts out and enforces nothing.** An agent reads them
with `kard show --json`. Whether they reach it as a system prompt or as a
message, and what the agent is allowed to do on its machine, is set where
the agent is started. So "change nothing in the project" is a sentence in
the prompt, not a mode of `kard`.

## Activity

What is said about a card is in `activity/<card>.md`, a file of its own in
a directory that is not a column:

```markdown
## 2026-11-27T14:15:09Z · vps-1 · question to arnold@example.com
Should the export keep the old CSV columns?

## 2026-11-27T14:31:40Z · arnold@example.com · comment
Yes, keep them.

## 2026-11-27T14:52:03Z · vps-1 · comment
The plan is in the card. Open: how large an export may get.
```

- **Entries are only added, never changed**, and only by `kard`. Each one
  is a commit of its own: `comment export-as-pdf`, `ask export-as-pdf`.
- **The card's file stays untouched by them.** A person editing the text
  and an agent reporting at the same moment do not get in each other's way.
- **Nothing gets lost.** If two write to the same activity at the same
  moment, the second entry is added again below the first.
- **The head** is `## <time> · <person> · <kind>`, the time in UTC to the
  second. What follows is free Markdown. A line of it that would read as a
  head is written with a backslash in front.
- **Kinds:** `comment` and `question`.
- **A question may be for someone:** `question to <person>, <person>`.
  `kard ask --to` looks names up as `kard assign` does and writes the full
  address, so the file always says exactly who is meant. Without `--to` the
  question is for whoever sees it.
- **Anyone may comment on any card.** A comment changes nothing about the
  card, so it needs no `--force`.
- **The file follows the card.** `kard rename` renames it too. `kard lint`
  reports an activity file without a card (E12) and one that breaks this
  format (E13). `activity` cannot be the name of a column.

## Files of a card

A card can have files: screenshots, logs, anything. They are for people as
much as for agents, and they are here because an agent that is to change
what a screenshot shows has to see it.

```
board/
  backlog/
    login-button-misaligned.md
  activity/
    login-button-misaligned.md
  files/
    login-button-misaligned/
      screenshot.png
      console.log
```

- **Whatever lies in `files/<card>/` belongs to the card.** Nothing in the
  card has to name it. Hidden files and folders inside it are ignored.
- **`kard attach <card> <file>…`** copies files there, as one commit
  `attach <card>: <names>`. The card's file stays untouched, and anyone
  may attach to any card. A file never replaces one of the same name.
- **`kard detach <card> <file>…`** removes files, as one commit
  `detach <card>: <names>`. Git still has them. Taking something off
  someone else's card needs `--force`, as any change of it does.
- **`kard show`** lists a card's files, with `--json` under `files`: `name`,
  `path` from the board, `size`, and `link`.
- **`link` is the path for a Markdown link**, in the card's text or in a
  comment: `![The button](../files/login-button-misaligned/screenshot.png)`.
  It is the same in every column, because every column is one level deep,
  so a card that moves keeps its pictures. Any Markdown viewer shows them,
  without kardboard.
- **A board is a Git repository**, which keeps every version of every
  file. So a file over 5 MB needs `--force`.
- **The folder follows the card.** `kard rename` renames it too; links in
  texts are not rewritten. `kard lint` reports a folder of files without a
  card (E14). `files` cannot be the name of a column.

## The archive

A board that is used fills its last column. Finished cards can be moved out
of the way, each with everything that belongs to it:

```
board/
  done/
  archive/
    2026-11/
      export-as-pdf/
        card.md          the card
        activity.md      what was said about it
        files/           what was attached to it
          screenshot.png
```

- **Nothing is archived by itself.** `kard archive` takes every card in a
  column with `done`, `kard archive <card>…` only those named. It is one
  commit: `archive <card>`, or `archive 3 cards` with the names below.
- **The month is the one you archive in.** What is archived later in the
  same month goes into the same folder. The day is in the commit.
- **Only finished cards**, whoever they belong to. Archiving changes
  nothing about a card and takes it from nobody, so it needs no `--force`.
- **An archived card is off the board.** `kard list` and the page do not
  show it, `kard lint` does not check it, and no command changes it:
  `kard restore` first.
- **Its name stays taken**, and a card that names it under `depends_on`
  still finds it, as done. Both hold for as long as its folder is there.
- **It can still be read.** `kard show <card>` shows it with `archived`,
  and `kard list --archived` lists the archive by month. Every file is
  still Markdown, for `grep` and an editor.
- **`kard restore <card> [column]`** brings it back with its activity and
  its files, to the first column with `done` or the one named.
- **Throwing away is done by hand:** delete the folder of a month and
  commit. `kard lint` then reports the cards that still depend on what is
  gone. `kard` has no command for it, on purpose.
- **Pictures linked in a card's text** point to `../files/<card>/`, where
  they no longer are. In the archive they lie in `files/` next to
  `card.md`; the text is not rewritten, so the links work again after
  `kard restore`.
- `archive` cannot be the name of a column. A name in the archive and on
  the board, or in the archive twice, is an error (E09).

**What an archive does not do:** make the repository smaller. Git keeps
every version of every file, deleted ones too. If the size of pictures in
the repository matters, they belong in Git LFS, which `kard` works with
unchanged.

## The state of a card

Nothing stores a state. It follows from the files, so everyone who reads
the board sees the same. The first row that fits applies:

| State | When |
|---|---|
| `waiting` | an agent asked a question, and no person has written since |
| `queued` | the card belongs to an agent, its column has `agent`, and every card under `depends_on` is done or in the archive |
| none | anything else |

`queued` says: it is the agent's turn.

- **A person** is anyone who is not under `agents`.
- **Any person's entry ends the waiting**, not only one by those the
  question was for. `--to` says whom it concerns, not who may answer.
- **`waiting_for`** goes with `waiting` when the question named someone.
  Nobody is guessed: without `--to` the card just waits.
- **A card on another board** under `depends_on` does not hold a card
  back; one that does not exist does.

`kard list --json` and `kard show --json` carry `state` and `waiting_for`.
`kard list --state queued` lists only the cards in that state, in the order
of the board: the topmost card is the next, see [Order in a
column](spec.md#order-in-a-column).

## A card's way through

```mermaid
sequenceDiagram
  actor P as Person
  participant G as Board repository
  participant A as Agent

  P->>G: assign card in Planning to vps-1
  A->>G: kard list --state queued --mine
  A->>G: kard show (card, activity, prompts)
  A->>G: kard ask
  P->>G: kard comment (the answer)
  A->>G: kard edit (plan into the card), kard comment
  A->>G: kard move to Plan review
  P->>G: kard move to In progress
  A->>G: kard list --state queued --mine
  A->>G: kard comment (pull request), kard move to Review
```

**An agent's work in a column ends in one of two ways: it moves the card
on, or it asks.**

- **Moving on** is `kard move <card> <next>`. The card leaves the agent's
  column, or arrives in the next one that has `agent`.
- **Asking** is `kard ask`. The card waits until a person writes, and is
  then the agent's again, with the answer in its activity.
- **A card the agent leaves where it is stays `queued`.** The agent finds
  it again the next time it looks, together with what it wrote itself.
  That is why every agent's column names a `next`.
- **Taking back.** A person who wants a card back unassigns the agent or
  moves the card to a column of people. There is nothing to stop.

## What an agent does

```bash
export KARDBOARD_USER=vps-1 KARD_BOARD=~/Repos/portal-board

kard list --state queued --mine --json     # what is my turn?
kard show export-as-pdf --json             # card, activity, prompts, next

export KARD_CARD=export-as-pdf
kard comment "The plan is in the card."
kard move export-as-pdf plan_review        # done here
```

| Step | Command | What it gives or does |
|---|---|---|
| Look | `kard list --state queued --mine` | the cards whose turn is the agent's |
| Read | `kard show <card> --json` | title, fields, text, the files, the activity, and under `agent` the board's `prompt`, the column's `column_prompt` and `next` |
| Report | `kard comment`, `kard edit` | what people should know, and the plan into the card |
| Ask | `kard ask [--to person]` | for what decides the approach; then the agent leaves the card alone |
| End | `kard move <card> <next>` | the work in this column is done |

**Names come from the environment.** `KARDBOARD_USER` says which agent
this is and `KARD_BOARD` names the board directory, as `-C` does.
`KARD_CARD` names the card for `kard comment` and `kard ask`.

**Who takes what.** A person assigns a card to an agent by name, so one
name stands for one agent. Two processes under the same name would both
find the same card. Where several agents share a pile of cards that are
nobody's, `kard take` is the claim: it assigns and moves in one commit,
and Git lets only one push through.

What is left to whoever starts the agent: looking at the board in
intervals, a fresh session per card, a Git worktree per card in the
project, and what a session costs.
[examples/agent/work-cards.sh](../examples/agent/work-cards.sh) is the
smallest such thing: it looks, starts one session per card, and asks in the
agent's name if a session left its card as it was. How to work a card is
in the [kard skill](../skills/kard/SKILL.md).

## New commands

| Command | Effect |
|---|---|
| `kard comment [card] [text] [--text file]` | adds a comment, with `-` from stdin |
| `kard ask [card] [question] [--to person] [--text file]` | asks a question, for someone or for whoever sees it |
| `kard list --state <state>` | only the cards that are `queued` or `waiting` |
| `kard attach <card> <file>… [--force]` | attaches files to a card |
| `kard detach <card> <file>… [--force]` | removes files from a card |
| `kard archive [card…]` | moves finished cards into the archive |
| `kard restore <card> [column]` | brings an archived card back |
| `kard list --archived` | lists the archive by month |

`kard show` shows the activity below the card, and with `--json` what the
card's column asks of an agent. `kard log` stays what it is: the commits.

## The page

The look and its rules stay as they are.

| Where | What |
|---|---|
| Card in the column | the state as one mark |
| `waiting` | the highlighter: by the look's own rule it marks the one thing to look at |
| Card panel | Activity below the text, with a field to comment |
| Card panel | the card's files, pictures shown, and dropping a file onto the card attaches it |
| Text and comments | pictures linked from `files/` are shown |
| Monogram | agents are told apart from people at a glance |
| Top bar | "Waiting for me": the cards whose question names you, next to "Only mine" |

There is no chat. Whoever wants to talk to an agent's session directly
opens it on the agent's machine.

## Order of building

| Step | What | Done when |
|---|---|---|
| 1 | `agents` and `agent` in `board.yaml`, the activity file, `kard comment` and `kard ask`, the state in `--json`, lint | a person and a script can hold a conversation on a card. **Built** |
| 2 | `kard list --state`, the prompts in `kard show --json` | a script that plays an agent finds its card, reads what to do and moves it on. **Built** |
| 3 | the page: state, activity, comment, files | all of it works without a terminal. **Built** |
| 4 | the [kard skill](../skills/kard/SKILL.md) and [an example of an agent's loop](../examples/agent/work-cards.sh) | an agent that has never seen a board reports correctly. **Built** |
| 5 | spec.md, the README and INSTALL-AGENT.md | the format and the commands are described where the rest is. **Built** |

Each step is a change of its own that can be merged alone.

## What this does not do

| Limit | What it means |
|---|---|
| kard starts nothing | no agent runs because a card is queued. Something of yours has to look at the board |
| No mark for "being worked on" | a queued card does not say whether the agent has it yet. An agent that comments when it starts says so |
| No guard against repeating | an agent that neither moves its card on nor asks finds it again |
| No cost | what a session used is counted where the agent runs, not on the board |
| The archive is read only | `kard ui` shows archived cards and restores them, but an archived card cannot be changed or commented on until it is back on the board |
| Prompts are not enforced | what an agent may do is set where it is started, not in `board.yaml` |
| No page from outside | `kard ui` needs a clone on the machine. On a phone there is only the repository |
| Seconds of delay | an agent sees a card when it looks next |
| Few writers | one person and a few agents push without trouble; a large team with many agents would retry often |

When one of these hurts, [platform.md](platform.md) is the next step.
platform.md still describes a runner of its own, runs and their cost;
where it differs from this document, this one applies.

## Open decisions

| Question | Proposal |
|---|---|
| May agents assign cards to agents? | Not at first. Agents create cards, a person assigns them |
| Does a pull request belong in a field of the card? | Not yet. A comment names it; a field comes when the page should link it |
| Should `kard show` print the prompts without `--json` too? | Not at first. They are for agents, and agents read JSON |

Decided:

| Question | Decision |
|---|---|
| Activity in a file of its own or as a section of the card? | A file of its own. Otherwise every report changes the card while someone edits its text |
| A runner in `kard`? | No. kard is the board agents and people work through; agents are started by whoever runs them |
| Runs, with entries for start and end? | No. The column is the state: an agent takes a card that is assigned to it and moves it on. With the runs go their cost, `kard stop` and `kard retry` |
| Who is a question for? | Whom `--to` names, else whoever sees it. Nobody is guessed |
| `mode` and `max_turns` in `board.yaml`? | No. kard cannot enforce either; the prompt says what a column allows |
