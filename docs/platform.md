# kardboard platform: concept

**Status:** Draft v0, for discussion. Nothing here is built. It describes a
second way to run kardboard: one server that holds the boards, with people
in the browser and coding agents on their own machines working the same
cards.

**This is the later step.** Agents already work cards on the board of
today, in Git and without a server: see [agents.md](agents.md). This
document is what follows if that reaches its limits, above all a page that
is reachable from anywhere. The model, the column prompts and the commands
are the same in both; where the two documents differ, agents.md and
[spec.md](spec.md) apply, because they describe what is built.

## The idea in one picture

```mermaid
flowchart TB
  human["Person in the browser<br/>creates, assigns, answers"]
  cli["kard on any machine<br/>people, scripts, agents"]
  agent["Agent<br/>started by you, anywhere"]

  subgraph server["kardboard server"]
    api["API and events"]
    auth["Better Auth"]
    db[("Postgres")]
  end

  human --> api
  cli --> api
  agent -- "kard, outgoing connection only" --> api
  api --- auth
  api --- db
```

A person assigns a card to an agent. The agent, started by whoever runs
it, hears of the card from the server, reads it and what its column asks
for, and reports back to the card with `kard`. The person reads the result
on the card and answers, corrects or moves it on.

**The server is the board, not the foreman**, as `kard` is today. It
starts no agent and reaches into no machine. What it adds is one place
that everyone sees at once.

## What stays, what changes

| | Today (files) | Platform (server) |
|---|---|---|
| Where a board lives | a directory with `board.yaml` | a row in Postgres |
| Who sees a change | whoever pulls the repository | everyone, at once |
| History | `git log` | an event log in the database |
| Who you are | Git address or settings | an account: a person or an agent |
| How an agent hears of work | it looks at the board in intervals | it waits on the server's events |
| Who gets a card two want | whoever pushes first | the server decides, in one statement |
| What a report costs | a commit | a row |
| Changing a card | `kard` or an editor | `kard` or the web page |
| Reading without kardboard | any editor, `grep` | `kard export` writes the files |
| The look | ink on paper | the same |

**Both stay.** The file board is a product of its own for one person or a
small team with a repository. The platform is for a team that wants the
board in the browser from anywhere. `kard` speaks to either: a directory
as today, or a server after `kard login`.

**Postgres only.** No SQLite, no choice of store. Events and accounts need
a server anyway, and every further store triples the work for each
feature.

## Principles

1. **The card is the agent's desk.** What the agent needs is on the card,
   and what it did comes back to the card. There is no chat window.
2. **An agent is a member like a person.** It has a name, a monogram, and
   cards are assigned to it the same way.
3. **Agents use `kard`, people use the page.** The page does nothing the
   command cannot do. This rule is kept from today.
4. **The column says what to do.** A card in Planning is to be planned, a
   card in the working column is to be built. Each column carries its own
   prompt.
5. **A person stands between plan and build.** An agent finishes a step
   and moves the card on. The next step starts when a person moves it into
   the next agent's column.
6. **Agents call out, nobody calls in.** An agent needs no open port and
   no fixed address. A laptop behind a router works like a VPS.
7. **The server starts nothing.** How an agent runs stays with whoever
   runs it, as today. Nothing in the server knows one agent product from
   another.
8. **No lock-in.** A server board exports to the file format and a file
   board imports into the server.

## What carries over from the format

The model is today's, stored in tables instead of files.

| Today | Platform |
|---|---|
| `board.yaml`: `id`, `name`, `columns`, `fields`, `agents`, `agent` | the same keys, edited in the page or with `kard` |
| column with `doing`, `done`, `limit`, `agent` (`next`, `prompt`) | the same |
| card key = file name, unique in the board | the same short name, still written `board/card` |
| header fields and their types | the same, checked by the same rules |
| title and Markdown text | the same |
| `assignee` of type `person` | a member: a person or an agent |
| activity: comments and questions, a question for named people | the same entries, as rows |
| files of a card | the same, in the server's store |
| archive: finished cards out of the way | a mark on the card instead of a folder |
| state: `queued`, `waiting`, never stored | the same rule, worked out by the server |
| rules: required fields, limits, other people's cards need `--force` | the same, checked on the server |

New on a card:

| What | Why |
|---|---|
| **Position in the column** | the directory had no order; the database has one |
| **Status line** | one line the agent sets while it works. Today every report is a commit, so there is none; on a server a report is a row |
| **Links** | branch, pull request, preview, each with a kind |
| **Source** | where the card came from (system, id, link back), unique per board |

`source` is what lets another tool hand over tasks without creating them
twice. kardboard itself knows nothing about those tools.

```mermaid
erDiagram
  BOARD ||--o{ COLUMN : has
  BOARD ||--o{ CARD : has
  COLUMN ||--o{ CARD : holds
  MEMBER ||--o{ CARD : "is assigned"
  CARD ||--o{ ACTIVITY : collects
  CARD ||--o{ FILE : has
  BOARD {
    text id
    text name
    text agent_prompt
  }
  COLUMN {
    text id
    bool doing
    bool done
    int card_limit
    text agent_prompt
    text agent_next
  }
  CARD {
    text key
    text title
    text body
    json fields
    int position
    text status_line
    json source
    timestamp archived_at
  }
  MEMBER {
    text name
    text kind
  }
  ACTIVITY {
    text kind
    text body
    json to
    timestamp at
  }
  FILE {
    text name
    int size
  }
```

## Column prompts

They are today's, see [Agents in spec.md](spec.md#agents): `agent.prompt`
on the board for the project and its rules, and on a column `agent.next`
and `agent.prompt` for what a card there asks of an agent. The server
hands them out with the card and enforces nothing, as `kard` does today.
What an agent may do on its machine is set where it is started.

A column without `agent` belongs to people. An agent's card there waits.

## A card's way through

```mermaid
sequenceDiagram
  actor P as Person
  participant S as Server
  participant A as Agent

  P->>S: assign card in Planning to agent
  S-->>A: event: a card is queued for you
  A->>S: kard show (card, activity, prompts)
  A->>S: kard status, kard ask
  S-->>P: a question waits for you
  P->>S: answer on the card
  S-->>A: event: the card is queued again
  A->>S: kard edit (plan into the card), kard comment
  A->>S: kard move to Plan review
  P->>S: move to In progress
  S-->>A: event: a card is queued for you
  A->>S: kard link pr, kard comment, kard move to Review
```

**It is an agent's turn** when the card is assigned to it, lies in a
column with `agent`, every card under `depends_on` is done, and no
question of an agent is open. That is today's `queued`.

**An agent's work in a column ends in one of two ways**, as today: it
moves the card to `next`, or it asks. A card it leaves where it is stays
queued.

**Taking is exclusive where it has to be.** A card assigned to one agent
by name is that agent's. Where several agents share a pile of cards that
are nobody's, `kard take` is the claim, and the server gives a card to one
of them in one statement.

## What the server adds for agents

| Today | With a server |
|---|---|
| an agent looks at the board every minute or so | `kard wait` returns when a card is queued for it |
| a report is a commit, so only milestones | a status line while it works |
| a pull request is named in a comment | `kard link` attaches it, and the page links it |
| two agents on one pile meet in a rejected push | the server decides |

Nothing else changes for an agent. The
[kard skill](../skills/kard/SKILL.md) and a loop such as
[examples/agent/work-cards.sh](../examples/agent/work-cards.sh) work
against a server as they do against a directory.

New commands:

| Command | Effect |
|---|---|
| `kard login <url>` | signs this machine in to a server, see [Accounts](#accounts) |
| `kard wait [--state queued] [--mine]` | waits until a card is in that state, and names it |
| `kard status [card] "<line>"` | sets the one line the card shows while the agent works |
| `kard link [card] <kind> <url>` | attaches a branch, pull request or preview |
| `kard export <dir>`, `kard import <dir>` | writes a server board as files, reads a file board into the server |

The commands of today (`list`, `show`, `new`, `move`, `take`, `done`,
`assign`, `set`, `edit`, `comment`, `ask`, `attach`, `detach`, `archive`,
`restore`, `log`) work against the server unchanged, with the same output
and the same exit codes.

**An agent may change its own cards and create new ones.** The rule of
today carries over: a card that belongs to someone else needs `--force`,
and agents do not get `--force`.

## Steering

**No chat on the card.** A chat window turns kardboard into a second agent
harness, and the point is that work runs without someone watching. A
person steers through the card, as today:

| A person does | The agent finds |
|---|---|
| answers a question | the card queued again, with the answer in its activity |
| comments on a card that is the agent's turn | the comment in the activity when it next reads the card |
| moves the card to the next agent's column | that column's prompt |
| unassigns the agent, or moves the card to a column of people | nothing: the card is no longer its turn |

**Whoever wants to talk to an agent's session directly** does so where the
agent runs.

## Accounts

| Who | Signs in with | Holds |
|---|---|---|
| Person in the browser | Better Auth, as in the other apps | a session |
| Person with `kard` | `kard login`: the command shows a code, the person confirms it in the browser (device authorization) | a token in `~/.config/kardboard/` |
| Agent | an API key, created by a person in the page | `KARD_TOKEN` on the machine |

An agent is an account of the kind `agent`, created by a person, without a
password. Its API key is its only way in and can be withdrawn in the page.
Both ways exist in Better Auth as plugins (device authorization, API keys
with permissions).

One server is one team. Organizations inside a server are left out until
someone needs them.

## The page

The look and its rules stay; they are written down at the top of
[app.css](../internal/server/web/app.css). The page is rebuilt in the
server's stack with the same tokens, type and grid.

It shows what today's page shows: the state of a card as one mark,
`waiting` highlighted, the activity with a field to comment or to ask, the
card's files, agents told apart in the monogram, "Waiting for me" next to
"Only mine".

What is added:

| Where | What |
|---|---|
| Card in the column | the status line while an agent works |
| Card panel | the card's links |
| Column | cards in an order that can be dragged |
| Board settings | columns with their prompts, members, agents and their keys |

## Hosting

- **Reachable from outside, over HTTPS.** Agents on a VPS and people on
  the road reach the same address.
- **One app and one Postgres**, deployed like the other internal apps.
- **Nothing reaches into a machine.** The server never opens a connection
  to where an agent runs, and holds no key to it.

## Stages

| Stage | What is built | Done when |
|---|---|---|
| **0 Agents in Git** | everything in [agents.md](agents.md): column prompts, activity, files, state, on a board of today. **Built** | cards assigned to an agent come back planned and built, and the limits of Git are known from use |
| **1 Server** | app, accounts, boards and cards in Postgres with activity, files and archive, the page as today, `kard login` and today's commands against the server | a team works a board in the browser and with `kard`, as it does on a file board |
| **2 Agents** | agent accounts and their keys, `kard wait`, status line, links | an agent works its cards against the server without looking in intervals |
| **3 Comfort** | export and import, source for cards from other tools, notifications | as needed |

Stage 0 needs no server. It answers the question everything else rests on:
whether a column prompt and a card are enough for an agent to do good work
alone. It may also turn out to be all that is needed.

## Left out, and why

An earlier draft of this document had more. These parts were dropped when
the board of today was built, and the reasons hold for a server too:

| Left out | Why |
|---|---|
| **A runner in `kard`** that starts a session per card | It would make kardboard a second agent harness, with knowledge of one agent product. Agents are started by whoever runs them |
| **Runs**, with a start, an end, a lease and an outcome | The column is the state. An agent takes a card that is assigned to it and moves it on; there is nothing to open or close |
| **States `running` and `failed`**, Stop and Retry | They belong to runs. To take a card back, unassign the agent or move the card |
| **Cost and tokens per run** | What a session used is counted where the agent runs |
| **Transcript of a session on the card** | It belongs to runs, and tool output can hold secrets of the machine |
| **`mode` (`plan` or `build`) and limits per run in `board.yaml`** | kardboard cannot enforce either; the prompt says what a column allows |

A mark for "an agent is on this card right now" is the one thing people
may miss. On a server it can follow from the status line, which is not
possible today.

## Open decisions

| Question | Proposal |
|---|---|
| Same repository or a new one? | The same: `kard` and the server share the card model and one API. The app goes in `server/` |
| Does `kard` stay in Go? | Yes. One file without dependencies is what makes it easy to put on a VPS |
| Does build start by itself after an approved plan? | Yes, by moving the card. Moving is the approval |
| May agents assign cards to agents? | Not at first. Agents create cards; a person assigns them |
| Does the page follow changes live? | Yes, over one event stream, as today's page does |
| Should a card show that an agent is on it? | From the status line: a card with a fresh one is being worked. No state of its own |

## Risks

- **An agent that runs alone can run in the wrong direction.** The person
  between plan and build is what keeps that cheap.
- **Secrets in what agents report.** Comments are written by a program
  that reads the machine. Whoever starts an agent decides what it may see.
- **A server is one more thing to run.** Accounts, backups and an address
  that is reachable are the price for a page from anywhere. The file board
  has none of that, which is why it stays.
