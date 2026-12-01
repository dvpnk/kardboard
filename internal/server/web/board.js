// The board itself. There is one view and no switch. What it shows follows
// from the ticked projects: a single one appears with its own columns,
// several in three shared ones.

import { html, cls, useState, useEffect, useLayoutEffect, useRef } from "./preact.js";
import { t, day, lasting, moment } from "./texts.js";
import { state, refresh, visibleBoards, people, me, isMe, isAgent, levelOf, personOf, personName, isLate, matches, activeFilters, colourOf } from "./state.js";
import { act, attach, openCard } from "./api.js";
import { Icon, Dot, Who, code } from "./parts.js";
import { startEditing } from "./fields.js";

export function Main() {
  if (state.error) return html`<main class="shell-main"><div class="main-error">${state.error}</div></main>`;
  if (state.data.boards.length === 0) {
    return html`<main class="shell-main"><div class="main-empty"><h2>${t.noBoardsTitle}</h2><p>${code(t.noBoards)}</p></div></main>`;
  }
  const boards = visibleBoards();
  if (boards.length === 0) return html`<main class="shell-main"><div class="main-empty"><p>${t.allHidden}</p></div></main>`;
  return html`<main class="shell-main">${boards.length === 1 ? html`<${Lane} board=${boards[0]} />` : html`<${Overview} boards=${boards} />`}</main>`;
}

// Lane draws one board with its own columns. It has no heading: the top bar
// already names the project, and the menu says what is wrong with it.
function Lane({ board }) {
  if (board.error) return html`<div class="main-empty"><h2>${t.unusable}</h2><p>${board.error}</p></div>`;
  return html`<section class="lane"><div class="cols">${board.columns.map((col) => {
    const all = board.cards.filter((c) => c.column === col.id);
    const shown = all.filter((c) => matches(c, board));
    const over = col.limit > 0 && all.length > col.limit;
    const count = col.limit > 0
      ? html`<span class=${over ? "col-over" : ""}>${t.limit(all.length, col.limit)}</span>`
      : String(shown.length);
    const key = `${board.key}/${col.id}`;
    // A column of finished cards can be cleared into the archive, after
    // asking: all its cards, also those the filter hides, like kard
    // archive with their names.
    const ask = () => {
      state.notice = {
        text: t.archiveAsk(all.length, col.title), label: t.archive, ask: true,
        retry: () => act(board, "", "archive", { cards: all.map((c) => c.id) }, false,
          (answer) => { if (!answer.cards?.length) state.notice = { text: t.nothingToArchive, retry: null }; }),
      };
      refresh();
    };
    const tool = col.done && board.writable && all.length > 0 && html`<button type="button" class="col-tool"
      aria-label=${t.archiveAll} title=${t.archiveAll} onClick=${ask}><${Icon} name="archived" /></button>`;
    // A new card starts in this column, like kard new -c. It opens at once
    // in the panel, as a form, for its fields and text.
    const create = board.writable && ((title, done) => act(board, "", "new", { title, column: col.id }, false, (answer) => {
      done();
      openCard(board, answer.card).then(() => { if (state.open?.detail) startEditing(board, state.open.detail); });
    }));
    return html`<${Column} key=${key} title=${col.title} count=${count} doing=${col.doing} tool=${tool} create=${create}
      placing=${board.writable && !col.done}
      cards=${shown.map((c) => html`<${Card} key=${c.id} card=${c} board=${board} done=${col.done} doing=${col.doing} />`)}
      target=${() => (state.drag?.board.key === board.key ? col : null)} />`;
  })}</div></section>`;
}

// Overview puts the cards of several boards into three shared columns:
// open, in progress and done.
function Overview({ boards }) {
  const groups = { open: [], doing: [], done: [] };
  for (const board of boards) {
    if (board.error) continue;
    const kind = new Map(board.columns.map((c) => [c.id, c.done ? "done" : c.doing ? "doing" : "open"]));
    for (const card of board.cards) {
      if (matches(card, board)) groups[kind.get(card.column)].push({ card, board });
    }
  }
  // The shared columns stand for the dragged card's own columns. "Open" may
  // be several of them, so a card cannot be dropped there.
  const target = (kind) => () =>
    kind === "open" ? null : state.drag?.board.columns.find((c) => (kind === "done" ? c.done : c.doing)) ?? null;
  return html`<div class="cols">${Object.entries(groups).map(([kind, entries]) => html`
    <${Column} key=${kind} title=${t[kind]} count=${String(entries.length)} doing=${kind === "doing"}
      cards=${entries.map(({ card, board }) => html`<${Card} key=${board.key + "/" + card.id} card=${card} board=${board} done=${kind === "done"} doing=${kind === "doing"} project />`)}
      target=${target(kind)} />`)}</div>`;
}

// dropAction says what dropping the dragged card on a board column does, or
// null if it cannot be dropped there. Dropping an unassigned card on the
// column for work in progress takes it; everything else is a plain move.
// place puts it before or after a card of that column, like kard move
// --before; within its own column only a place moves it, and only to where
// it is not already. Columns are compared by id: the boards may have been
// reloaded meanwhile.
function dropAction(target, place = null) {
  const drag = state.drag;
  if (!drag || !target) return null;
  const extra = place ? { place } : {};
  if (drag.card.column === target.id) {
    if (!place) return null;
    const cards = drag.board.cards.filter((c) => c.column === target.id);
    const others = cards.filter((c) => c.id !== drag.card.id);
    const i = others.findIndex((c) => c.id === (place.before ?? place.after)) + (place.after ? 1 : 0);
    if (cards.findIndex((c) => c.id === drag.card.id) === i) return null;
    return { action: "move", extra };
  }
  const firstDoing = drag.board.columns.find((c) => c.doing);
  if (target.id === firstDoing?.id && people(drag.card).length === 0 && me(drag.board)) return { action: "take", extra };
  return { action: "move", extra: { column: target.id, ...extra } };
}

// placeAt says where in a column the pointer puts the dragged card: before
// or after the card under it, by the half it is over. Over free space, or
// over the dragged card itself, it is no place.
function placeAt(e) {
  const el = e.target.closest?.(".card[data-id]");
  if (!el || el.dataset.id === state.drag?.card.id) return null;
  const box = el.getBoundingClientRect();
  return e.clientY < box.top + box.height / 2 ? { before: el.dataset.id } : { after: el.dataset.id };
}

// setMark shows where the card would go, and redraws only if that changed:
// dragover comes many times a second.
function setMark(place) {
  const mark = place && { id: place.before ?? place.after, before: !!place.before };
  if (mark?.id === state.mark?.id && mark?.before === state.mark?.before) return;
  state.mark = mark;
  refresh();
}

function endDrag() {
  state.drag = null;
  state.mark = null;
  refresh();
}

// Column draws one column. target returns the board column that a card
// dropped here goes to, for the card being dragged right now.
function Column({ title, count, cards, target, doing = false, tool = null, create = null, placing = false }) {
  const [over, setOver] = useState(false);
  const [adding, setAdding] = useState(false);
  useEffect(() => { if (!state.drag) setOver(false); }, [state.drag]);

  const dragOver = (e) => {
    const place = placing ? placeAt(e) : null;
    const what = dropAction(target(), place);
    setMark(what && place);
    if (!what) return;
    e.preventDefault(); // this is what allows the drop
    e.dataTransfer.dropEffect = "move";
    setOver(true);
  };
  const dragLeave = (e) => {
    if (e.currentTarget.contains(e.relatedTarget)) return;
    setOver(false);
    setMark(null);
  };
  const drop = (e) => {
    const what = dropAction(target(), placing ? placeAt(e) : null);
    if (!what) return;
    e.preventDefault();
    const { board, card } = state.drag;
    endDrag();
    act(board, card.id, what.action, what.extra);
  };

  return html`<div class=${cls("col", doing && "is-doing", over && state.drag && "is-drop")}
    onDragOver=${dragOver} onDragLeave=${dragLeave} onDrop=${drop}>
    <div class="col-head"><span>${title}</span>
      ${create && html`<button type="button" class=${cls("col-tool", adding && "is-open")} aria-label=${t.newIn(title)} title=${t.newIn(title)}
        aria-expanded=${String(adding)} onClick=${() => setAdding(!adding)}><${Icon} name="added" /></button>`}
      ${tool}<span>${count}</span></div>
    <div class="col-body">
      ${adding && html`<${NewCard} column=${title} create=${create} close=${() => setAdding(false)} />`}
      ${cards.length === 0 && !adding && html`<p class="col-none">${state.filter || activeFilters() > 0 ? t.noMatch : t.none}</p>`}
      ${cards}
    </div>
  </div>`;
}

// NewCard asks for the title of a new card at the top of its column. Enter
// creates it, Escape or leaving it empty puts the field away. If a rule of
// the board refuses, the title stays, and the notice offers to do it anyway.
function NewCard({ column, create, close }) {
  const [title, setTitle] = useState("");
  const [busy, setBusy] = useState(false);
  const input = useRef(null);
  // Focus as soon as the field is there, not a frame later: what is typed
  // right after the click belongs in it, and Enter must not reach the +.
  useLayoutEffect(() => { input.current?.focus(); }, []);

  const submit = async (e) => {
    e.preventDefault();
    if (!title.trim() || busy) return;
    setBusy(true);
    await create(title.trim(), close);
    setBusy(false);
    input.current?.focus();
  };
  const keyDown = (e) => {
    if (e.key !== "Escape") return;
    e.stopPropagation(); // the page would close the panel too
    close();
  };
  return html`<form class="newcard" onSubmit=${submit}>
    <input ref=${input} class="newcard-input" type="text" autocomplete="off" aria-label=${t.newIn(column)}
      placeholder=${t.newTitle} value=${title} readOnly=${busy}
      onInput=${(e) => setTitle(e.target.value)} onKeyDown=${keyDown}
      onBlur=${() => { if (!title.trim() && !busy) close(); }} />
  </form>`;
}

// How many names a card shows before it sums up the rest as "+2".
const MAX_NAMES = 2;

// StateMark is the state of a card as one mark: queued, it is an agent's
// turn; waiting, an agent asked and waits for an answer. Waiting is the one
// thing to look at, so it carries the highlighter.
export function StateMark({ card, board }) {
  const names = (ids) => ids.map((id) => personName(personOf(board, id))).join(", ");
  if (card.state === "queued") {
    return html`<span class="card-state"><${Icon} name="queued" label=${t.queued(names(people(card).filter((id) => isAgent(board, id))))} /></span>`;
  }
  if (card.state === "waiting") {
    return html`<span class="card-state is-waiting"><${Icon} name="waiting" label=${t.waiting(names(card.waiting_for ?? []))} /></span>`;
  }
  return null;
}

// hasFiles says whether something dragged over the page carries files from
// outside, not a card.
export const hasFiles = (e) => !state.drag && [...(e.dataTransfer?.types ?? [])].includes("Files");

// Card draws one card. Every fact has its own fixed place, so cards with
// more or fewer facts look alike and nothing jumps from one to the next:
//
//   title ......................... marks (state, overdue, broken)
//   size, tags ............................. due date
//   project, how long it lies here .......... people
//
// How long a card lies in its column is said where work is in progress:
// there it shows what hangs. A value the board marks as needing attention
// has its mark in that tone.
// The second and third line appear only if the card has something for them.
// Neither wraps; what does not fit is cut off and stays in the card's panel.
// Files dropped onto a card are attached to it.
function Card({ card, board, done = false, doing = false, project = false }) {
  const [fileOver, setFileOver] = useState(false);
  const problems = (card.problems ?? []).filter((p) => p.severity === "error");
  const isOpen = state.open?.board === board.id && state.open?.id === card.id;
  const due = card.fields.due;
  const late = isLate(card, board);
  const dragged = state.drag?.board.key === board.key && state.drag?.card.id === card.id;
  const mark = state.drag?.board.key === board.key && state.mark?.id === card.id ? (state.mark.before ? "is-mark-before" : "is-mark-after") : "";

  const facts = [];
  for (const field of board.fields) {
    const value = card.fields[field.name];
    if (value == null) continue;
    if (field.type === "enum") facts.push(html`<span class=${cls("card-chip", levelOf(field, value))} title=${field.title}>${String(value)}</span>`);
    else if (field.name === "tags") facts.push(...value.map((tag) => html`<span class=${cls("card-tag", levelOf(field, tag))}>${"#" + tag}</span>`));
  }
  const age = doing && card.since ? lasting(card.since) : "";
  const who = people(card);
  const names = who.slice(0, MAX_NAMES).map((id) =>
    html`<${Who} key=${id} person=${personOf(board, id)} mine=${isMe(board, id)} agent=${isAgent(board, id)} />`);
  if (who.length > MAX_NAMES) names.push(html`<span class="card-who">${"+" + (who.length - MAX_NAMES)}</span>`);

  const menuOpen = state.cardMenu?.board === board && state.cardMenu?.card.id === card.id;
  const toggleMenu = (e) => {
    e.stopPropagation();
    const box = e.currentTarget.getBoundingClientRect();
    state.menu = null;
    state.cardMenu = menuOpen ? null : { board, card, top: box.bottom + 4, right: window.innerWidth - box.right };
    refresh();
  };
  const keyDown = (e) => {
    if (e.target === e.currentTarget && (e.key === "Enter" || e.key === " ")) { e.preventDefault(); openCard(board, card); }
  };
  const dragStart = (e) => {
    // The browser takes its picture of the card when this handler is done;
    // for that moment the card gets its ground and frame back.
    const el = e.currentTarget;
    el.classList.add("is-lifted");
    requestAnimationFrame(() => el.classList.remove("is-lifted"));
    state.drag = { board, card };
    e.dataTransfer.effectAllowed = "move";
    e.dataTransfer.setData("text/plain", card.id);
    refresh();
  };
  const fileOverCard = (e) => {
    if (!hasFiles(e)) return;
    e.preventDefault(); // this is what allows the drop
    e.dataTransfer.dropEffect = "copy";
    setFileOver(true);
  };
  const fileLeave = (e) => { if (!e.currentTarget.contains(e.relatedTarget)) setFileOver(false); };
  const fileDrop = (e) => {
    if (!hasFiles(e)) return;
    e.preventDefault();
    setFileOver(false);
    attach(board, card.id, e.dataTransfer.files);
  };

  return html`<div class=${cls("card", done && "is-done", isOpen && "is-open", dragged && "is-dragging", fileOver && "is-drop", mark)}
    role="button" tabindex="0" data-id=${card.id} title=${fileOver ? t.dropHere : card.path} draggable=${board.writable ? true : undefined}
    onClick=${() => openCard(board, card)} onKeyDown=${keyDown}
    onDragStart=${board.writable ? dragStart : undefined} onDragEnd=${board.writable ? endDrag : undefined}
    onDragOver=${board.writable ? fileOverCard : undefined} onDragLeave=${board.writable ? fileLeave : undefined}
    onDrop=${board.writable ? fileDrop : undefined}>
    <span class="card-head">
      <span class="card-title">${code(card.title)}</span>
      <span class=${cls("card-marks", menuOpen && "is-aside")}>
        <${StateMark} card=${card} board=${board} />
        ${late && html`<${Icon} name="clock" label=${t.overdue(day(due))} />`}
        ${problems.length > 0 && html`<${Icon} name="bug" label=${problems.map((p) => `${p.code} ${p.message}`).join("\n")} />`}
      </span>
      ${board.writable && html`<button type="button" class=${cls("card-dots", menuOpen && "is-open")}
        aria-label=${t.cardMenu} title=${t.cardMenu} aria-haspopup="true" aria-expanded=${String(menuOpen)}
        onClick=${toggleMenu}>⋯</button>`}
    </span>
    ${(facts.length > 0 || due) && html`<span class="card-line">
      <span class="card-facts">${facts}</span>
      ${due && html`<span class="card-due" title=${day(due)}>${"→ " + day(due, true)}</span>`}
    </span>`}
    ${(project || who.length > 0 || age) && html`<span class="card-line">
      <span class="card-where">
        ${project && html`<span class="card-project"><${Dot} colour=${colourOf(board)} /><span class="card-project-name">${board.name}</span></span>`}
        ${age && html`<span class="card-age" title=${t.inColumnSince(moment(card.since))}>${age}</span>`}
      </span>
      ${who.length > 0 && html`<span class="card-people">${names}</span>`}
    </span>`}
  </div>`;
}

// CardMenu is the menu of one card: what can be done with it without
// opening it. Each entry is an action of the command line. The entries for
// moving are the other columns of the card's own board, so this also works
// in the shared view, where "open" stands for several columns.
export function CardMenu() {
  const { board, card, top, right } = state.cardMenu;
  const who = people(card);
  const doing = board.columns.find((c) => c.doing);
  const done = board.columns.find((c) => c.done);
  const mineAlone = who.length === 1 && isMe(board, who[0]);
  const run = (action, extra) => { state.cardMenu = null; act(board, card.id, action, extra); };
  const handOver = () => { state.cardMenu = null; state.focusPerson = true; openCard(board, card); };
  const item = (label, onClick) => html`<button type="button" role="menuitem" onClick=${onClick}>${label}</button>`;

  return html`<div class="menu-panel cmenu" role="menu" aria-label=${t.cardMenu} style=${{ top: top + "px", right: right + "px" }}>
    ${me(board) && !(mineAlone && (!doing || card.column === doing.id)) && item(t.take, () => run("take"))}
    ${item(t.handOver, handOver)}
    ${done && card.column !== done.id && item(t.finish, () => run("done"))}
    <hr class="cmenu-rule" />
    ${board.columns.filter((c) => c.id !== card.column && c !== done).map((c) => item(t.to(c.title), () => run("move", { column: c.id })))}
  </div>`;
}
