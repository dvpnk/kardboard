---
name: kard
description: Read and change a kardboard board, a board of Markdown cards in a project, with the kard command. Use when a project has a board.yaml or mentions kard or kardboard, or when asked to plan work, pick up or finish a task, look at or change cards, tickets or the board, comment or ask a question on a card, or work the cards that are queued for you as an agent.
---

# Working with a kardboard board

A kardboard board is a folder with a `board.yaml` and one folder per
column. Each card is a Markdown file: a YAML header, then the title as the
first line `# …`, then the text. The folder a card is in is its column; the
file name without `.md` is its id.

## Rules

- **Change cards only with `kard`**, never by writing, moving or deleting
  their files yourself. kard checks the board's rules (required fields,
  limits, who a card belongs to) and, on boards with `sync: commit` or
  `push`, makes exactly one commit per change and syncs it.
- **Read with `--json`.** Every command prints JSON with it, errors too.
- **Do not use `--force` on your own.** It overrides a rule, such as a card
  that belongs to someone else. Ask the person first.
- **Do not guess a person or a column.** If kard says a name is ambiguous,
  ask which of the `candidates` is meant.

## Which board

kard finds the board from the current folder upwards. Elsewhere, pick it
by id with `-b <id>` or by folder with `-C <dir>`. `kard boards` lists the
boards known on this machine; the project's `AGENTS.md` or `CLAUDE.md`
often says which one belongs to it.

## Reading

```bash
kard list --json                 # all cards, with column, title, fields, sum
kard list working_on --json      # one column
kard list --mine --json          # cards of the current person
kard show <card> --json          # one card: text (body), sum, state, activity, files
kard list --state waiting --json # cards with a question that is open
kard schema                      # which fields and values the board allows
kard log <card>                  # the card's history, on boards in Git
kard whoami --json               # who kard thinks you are
```

## Changing

```bash
kard new "Title" -c backlog --set size=M --set tags=feature,ui
echo "What needs doing." | kard new "Title" --text -
kard take <card>                 # assign to the current person, move to the doing column
kard move <card> <column>
kard move <card> --before <other>    # or --after, --top, --bottom: its place in the column
kard done <card>
kard assign <card> <person>      # --add keeps the others on it
kard unassign <card>
kard set <card> size=L due=2026-12-01    # field= removes a field
kard rename <card> <new-id>      # also updates references to it
```

To change a card's title or text, read it, write the whole new file and
pass the sum you read, so nothing someone else changed meanwhile is
overwritten:

```bash
kard show <card> --json          # note "sum"
kard edit <card> --file new.md --base <sum>
```

`new.md` holds the complete card: header, `# Title`, text. Never run
`kard edit` without `--file`; it would open an editor and wait.

## Talking on a card

What is said about a card is its activity, kept next to the card and shown
by `kard show`. It does not change the card, so anyone may write on any
card.

```bash
kard comment <card> "The pull request is #42."
kard comment <card> --text notes.md      # or --text - for stdin
kard ask <card> "Keep the old CSV columns?" --to <person>
```

- **A comment** is for what people should know: what you did, what you
  found, where the result is.
- **A question** is for what you cannot decide yourself. `--to` names who
  can; take the name or address as it stands in the card's `assignee` or
  in its activity. Without `--to` the question is for whoever sees it.
- **What belongs to the card goes into the card**, with `kard edit`: a
  plan, a changed description. The activity is the conversation about it.

## Files of a card

A card can have files: screenshots, logs, anything. They lie in
`files/<card>/` on the board.

```bash
kard attach <card> screenshot.png console.log
kard detach <card> console.log
kard show <card> --json          # "files": name, path, link, size
```

- **To look at a file**, open it at `board.root` + `/` + its `path`. Look
  at a card's screenshots before you work on it: they often say what the
  text leaves out.
- **To show a file in a text**, in the card or in a comment, write its
  `link` as it stands: `![What it shows](../files/<card>/screenshot.png)`.
- **Attach what you made** if it helps the person who reads the card: a
  screenshot of the result, the failing output. Not what is in the
  project's repository anyway.
- A file over 5 MB is refused. Do not force it; say so in a comment.

## The archive

Finished cards can be moved out of the way, into `archive/<year-month>/`
on the board. An archived card is not listed and cannot be changed, but it
can still be read, and cards that depend on it still see it as done.

```bash
kard list --archived --json      # what is in the archive, by month
kard show <card> --json          # works for an archived card too: "archived"
kard archive                     # every card in a column with done
kard archive <card>
kard restore <card>              # back to the board
```

- **Archive only when a person asks for it.** It is their board to tidy.
- If kard says a card "is in the archive", do not restore it on your own
  to change it. Say so and ask.
- Never delete anything under `archive/`. Throwing old months away is for
  people.

## Working cards as an agent

A board may name agents in `board.yaml`. If you were started as one of
them (`KARDBOARD_USER` is your name, `kard whoami` confirms it), the cards
that are your turn have the state `queued`.

```bash
kard list --state queued --mine --json   # the cards that are your turn
kard show <card> --json                  # what to do with one
```

`kard list` gives the cards in the board's order: the topmost one is the
next. Take them from the top. A card's `rank` field is its place in that
order; change it with `kard move --before`, never with `kard set`.

In the card's JSON, read all of these before you start:

| Field | What it tells you |
|---|---|
| `title`, `fields`, `body` | the task |
| `files` | what is attached, screenshots above all |
| `activity` | what was said so far, answers to earlier questions included |
| `agent.prompt` | the project and its rules, for every card |
| `agent.column_prompt` | what this column asks of you |
| `agent.next` | the column the card goes to when you are done here |

Follow both prompts. They come from the people who run the board and say
what you may change: in a planning column, for example, often only the
card and nothing in the project.

**Your work on a card ends in exactly one of two ways:**

```bash
kard move <card> <next>          # done: the column from agent.next
```

```bash
kard ask <card> "…" --to <person>        # stuck: then leave the card alone
```

- **Never leave a card without one of the two.** A card you neither move
  nor ask about stays queued, and you would get it again.
- **Report before you move it:** one comment that says what you did and
  what is left open.
- **After asking, stop working on that card.** Its state is `waiting`
  until a person writes. Then it is queued again, and the answer is in
  its activity.
- **Ask rather than guess** when something decides the approach. A wrong
  guess costs more than a question.
- **If you cannot do the work at all**, say why in a question. Do not move
  the card on as if it were done.
- **Take one card at a time**, and work each one from what its JSON says,
  not from what you remember of another card.
- **Do not assign cards**, to yourself or to another agent, unless the
  prompts say so. People decide whose card it is.

## Results and errors

- Exit code `0`: done. `1`: a rule refused. `2`: a wrong call, such as an
  unknown card or column.
- With `--json`, an error is an object on stderr with `error` (the reason),
  `kind` and, where it would help, `"force": true`.
- After a change on a side branch of the code repository, kard says that
  main gets it only when the branch is merged. Pass this on to the person.

`kard <command> --help` explains every command with examples.
