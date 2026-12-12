// The panel on the right, which shows one of four things: a card, the
// history, the archive, or what is wrong. And the notice at the bottom of
// the page.

import { html, cls, useEffect, useRef, useState } from "./preact.js";
import { t, ago, size, month, lasting, moment, LOCALE } from "./texts.js";
import { render as markdown } from "./md.js";
import { state, refresh, visibleBoards, people, me, isMe, isAgent, personOf, personName, colourOf, fileURL, pictureOn } from "./state.js";
import { act, attach, openCard, openArchive } from "./api.js";
import { Icon, Dot, Who, code } from "./parts.js";
import { hasFiles } from "./board.js";
import { Fields, isEditing, startEditing, textOf, TitleInput, FormButtons } from "./fields.js";

// Panel is the frame the four share: a bar along the top that says where
// one is and holds the button that closes it, the heading, and the content
// in sections that run across the whole panel.
// foot, if given, is a footer that stays at the bottom of the panel.
// onFiles, if given, takes files dropped onto the panel.
function Panel({ kind = "", label, where, title, foot = null, onClose, onFiles = null, children }) {
  const [over, setOver] = useState(false);
  // Asked once, when the panel is put on the page: it keeps the answer, so
  // it comes in once and does not move again while it is open.
  const [entering] = useState(() => state.entering);
  const dragOver = (e) => {
    if (!onFiles || !hasFiles(e)) return;
    e.preventDefault(); // this is what allows the drop
    e.dataTransfer.dropEffect = "copy";
    setOver(true);
  };
  const dragLeave = (e) => { if (!e.currentTarget.contains(e.relatedTarget)) setOver(false); };
  const drop = (e) => {
    if (!onFiles || !hasFiles(e)) return;
    e.preventDefault();
    setOver(false);
    onFiles(e.dataTransfer.files);
  };
  return html`<aside class=${cls("panel", kind, entering && "is-entering", over && "is-drop")} aria-label=${label}
    onDragOver=${dragOver} onDragLeave=${dragLeave} onDrop=${drop}>
    <div class="panel-bar">
      <div class="panel-where">${where}</div>
      <button class="panel-close" type="button" aria-label=${t.close} title=${t.close} onClick=${onClose}>×</button>
    </div>
    <div class="panel-head"><h1 class="panel-title">${title}</h1></div>
    ${children}
    ${foot && html`<div class="panel-foot">${foot}</div>`}
  </aside>`;
}

// Notice says what went wrong, and offers to do a refused action anyway.
// With ask, it is a question before something is done: retry is then that
// thing, and label names it.
export function Notice() {
  const { text, retry, label = t.anyway, ask = false } = state.notice;
  const close = () => { state.notice = null; refresh(); };
  return html`<div class=${cls("notice", ask && "is-ask")} role=${ask ? "alertdialog" : "alert"}>
    <span class="notice-text">${text}</span>
    ${retry && html`<button type="button" class="notice-button is-primary" onClick=${retry}>${label}</button>`}
    <button type="button" class="notice-button" onClick=${close}>${retry ? t.cancel : t.dismiss}</button>
  </div>`;
}

// Problems is the one place that says what is wrong: boards that cannot be
// shown, cards that break a rule, exceeded limits. A card in the list opens
// that card.
export function Problems() {
  const close = () => { state.problems = false; refresh(); };
  const groups = visibleBoards().map((board) => {
    const rows = [];
    if (board.error) rows.push(html`<p class="issues-row"><strong>${t.unusable}</strong><span>${board.error}</span></p>`);
    for (const p of board.problems) {
      rows.push(html`<p class="issues-row"><strong>${p.path}</strong><span>${`${p.code} ${p.message}`}</span></p>`);
    }
    for (const card of board.cards) {
      const found = card.problems ?? [];
      if (found.length === 0) continue;
      rows.push(html`<button type="button" class="issues-row" onClick=${() => openCard(board, card)}>
        <strong>${code(card.title)}</strong>${found.map((p) => html`<span>${`${p.code} ${p.message}`}</span>`)}
      </button>`);
    }
    return rows.length ? html`<h2 class="issues-group"><${Dot} colour=${colourOf(board)} />${board.name}</h2>${rows}` : null;
  }).filter(Boolean);

  return html`<${Panel} kind="issues" label=${t.problems} title=${t.problems} onClose=${close}>
    ${groups.length ? groups : html`<p class="panel-note">${t.allGood}</p>`}
  <//>`;
}

// describe says in words what a commit did to one card.
function describe(change, board) {
  const column = (id) => board.columns.find((c) => c.id === id)?.title ?? id;
  const also = change.edited ? t.hAlsoEdited : "";
  switch (change.kind) {
    case "moved": return t.hMoved(column(change.from), column(change.to)) + also;
    case "added": return t.hAdded(column(change.to));
    case "removed": return t.hRemoved(column(change.from));
    case "archived": return t.hArchived(column(change.from));
    case "restored": return t.hRestored(column(change.to)) + also;
    case "renamed": return t.hRenamed(change.was) + also;
    case "ranked": return t.hRanked(column(change.to));
    default: return t.hEdited;
  }
}

// HistoryRow draws one commit. If it changed exactly one card, the row is
// about that card and a click opens it; otherwise it shows the commit's own
// subject. inCard is true in a card's own history, where the card need not
// be named again.
function HistoryRow({ board, entry, inCard = false, project = false }) {
  // Cards that only got a rank for the card placed or moved are not
  // news of their own; the subject of such a commit names that card.
  const all = entry.changes.filter((c) => c.kind !== "other");
  const placed = /^rank ([^:\s]+):/.exec(entry.subject)?.[1];
  const cards = all.some((c) => c.kind !== "ranked") ? all.filter((c) => c.kind !== "ranked") : all.filter((c) => !placed || c.card === placed);
  const one = cards.length === 1 ? cards[0] : null;
  const card = one && board.cards.find((c) => c.id === one.card);

  // A card that moved, appeared or went away is the news itself: the row
  // names the card and says where it went. A commit that changed a card's
  // text says more in its own subject, so that leads and the card follows.
  const placeChanged = one && ["moved", "added", "removed", "archived", "restored", "ranked"].includes(one.kind);
  let headline = entry.subject;
  let what;
  if (inCard && one) { headline = describe(one, board); what = entry.subject; }
  else if (placeChanged) { headline = card?.title ?? one.card; what = describe(one, board); }
  else if (one) what = card?.title ?? one.card;
  else if (cards.length > 1) what = t.hCards(cards.length);
  else what = entry.changes.map((c) => c.path).slice(0, 3).join(", ");

  const content = html`
    <${Icon} name=${placeChanged ? one.kind : "commit"} />
    <span class="hist-headline">${project && html`<${Dot} colour=${colourOf(board)} />`}${code(headline)}</span>
    <time class="hist-time" datetime=${entry.date} title=${new Date(entry.date).toLocaleString(LOCALE)}>${ago(entry.date)}</time>
    <span class="hist-what">${[what, entry.author, entry.short].filter(Boolean).join(" · ")}</span>`;
  const title = `${entry.subject}\n${entry.author} · ${entry.short}`;
  if (card && !inCard) {
    return html`<li><button type="button" class="hist" title=${title} onClick=${() => openCard(board, card)}>${content}</button></li>`;
  }
  return html`<li><div class="hist" title=${title}>${content}</div></li>`;
}

export function History() {
  const { rows, missing, branch } = state.history;
  const several = visibleBoards().length > 1;
  const close = () => { state.history = null; refresh(); };
  return html`<${Panel} kind="history" label=${t.history} where=${branch || ""} title=${t.history} onClose=${close}>
    ${missing.map((b) => html`<p class="panel-note">${t.noGit(b.name)}</p>`)}
    ${rows.length === 0 && missing.length === 0 && html`<p class="panel-note">${t.noCommits}</p>`}
    <ul class="hist-list">${rows.map((row) => html`<${HistoryRow} board=${row.board} entry=${row.entry} project=${several} />`)}</ul>
  <//>`;
}

// Archive lists the archived cards of the shown boards, board by board,
// the newest month first, like kard list --archived. A card opens to be
// read, and brought back from there.
export function Archive() {
  const { lists } = state.archive;
  const several = lists.length > 1;
  const close = () => { state.archive = null; refresh(); };
  const empty = lists.every((l) => l.cards.length === 0);
  return html`<${Panel} kind="archive" label=${t.archive} title=${t.archive} onClose=${close}>
    <p class="panel-note">${code(empty ? t.archiveEmpty : t.archiveNote)}</p>
    ${lists.filter((l) => l.cards.length > 0).map(({ board, cards }) => {
      const months = [...new Set(cards.map((c) => c.month))];
      return html`
        ${several && html`<h2 key=${board.key} class="issues-group"><${Dot} colour=${colourOf(board)} />${board.name}</h2>`}
        ${months.map((m) => {
          const inMonth = cards.filter((c) => c.month === m);
          return html`<h2 key=${board.key + "/" + m} class="panel-section"><span>${month(m)}</span><span class="panel-count">${String(inMonth.length)}</span></h2>
            ${inMonth.map((c) => html`<button key=${board.key + "/" + c.id} type="button" class="arch-row" onClick=${() => openCard(board, c)}>
              <strong>${code(c.title)}</strong><span>${c.id}</span>
            </button>`)}`;
        })}`;
    })}
  <//>`;
}

// Archived shows what can be done with an archived card: nothing but
// bringing it back, to the column it came from or to another, like
// kard restore.
function Archived({ board, card }) {
  const to = (e) => { if (e.target.value) act(board, card.id, "restore", { column: e.target.value }); };
  return html`<div class="act">
    <p class="panel-note">${t.archivedOn(month(card.archived))}</p>
    ${board.writable && html`<div class="act-row">
      <button type="button" class="act-button is-primary" onClick=${() => act(board, card.id, "restore")}>${t.restore}</button>
      <span class="act-pick"><select class="act-select" aria-label=${t.restoreTo} value="" onChange=${to}>
        <option value="">${t.restoreTo + " …"}</option>
        ${board.columns.map((c) => html`<option key=${c.id} value=${c.id}>${c.title}</option>`)}
      </select></span>
    </div>`}
  </div>`;
}

// Detail shows the open card: where it lies, what can be done with it, its
// fields (see fields.js), what is wrong with it, its text and its own
// history. A card in the archive is shown the same way, but cannot be
// changed: it can only be brought back.
export function Detail() {
  const card = state.open.detail;
  const live = state.data.boards.find((b) => b.id === card.board);
  // For an archived card the board is read only: no field, file or
  // comment can change, as kard refuses to change it.
  const board = live && card.archived ? { ...live, writable: false } : live;
  const column = board?.columns.find((c) => c.id === card.column);
  const close = () => { state.open = null; state.edit = null; refresh(); };

  // The title is shown as the panel's heading, so leave it out of the text.
  // md.js escapes everything it is given, so its markup is safe to insert.
  // While the card is edited, the heading is a field and the text is in
  // the form.
  const editing = !!board && isEditing(board, card);
  const body = textOf(card);
  const place = card.archived
    ? html`<button type="button" class="panel-back" onClick=${openArchive}>${t.archive}</button><span aria-hidden="true">·</span><span>${month(card.archived)}</span>`
    : html`<span>${column?.title ?? card.column}</span>${card.since && html`<span aria-hidden="true">·</span><span class="panel-age" title=${t.inColumnSince(moment(card.since))}>${lasting(card.since)}</span>`}`;
  const where = html`${board && html`<span class="panel-project"><${Dot} colour=${colourOf(board)} />${board.name}</span><span aria-hidden="true">·</span>`}${place}`;
  // Who the card belongs to is the first row of the fields, and can be
  // changed there at once, while kard may change the card.
  const changeable = !!board?.writable && !board.git?.dirty?.includes(card.id);
  const who = changeable && html`<${People} key=${board.key + "/" + card.id} board=${board} card=${card} />`;
  const log = state.open.log;
  // Pictures in the text and in comments are the board's own files.
  const picture = board && pictureOn(board);

  // The panel lies over the board. If it covers the card that was opened,
  // the columns get room behind the last one (see .is-room) and the board
  // area scrolls them aside. Without a covered card there is no such
  // room, and so no scrollbar that leads nowhere.
  useEffect(() => {
    const el = document.querySelector(".card.is-open");
    const panel = document.querySelector(".panel");
    if (!el || !panel) return;
    const covered = el.getBoundingClientRect().right + 16 - panel.getBoundingClientRect().left;
    if (covered <= 0) return;
    if (!state.room) { state.room = true; refresh(); }
    requestAnimationFrame(() => el.closest(".shell-main")?.scrollBy({ left: covered, behavior: "smooth" }));
  }, [card.board, card.id]);

  return html`<${Panel} kind=${editing ? "is-editing" : ""} label=${card.title} where=${where} foot=${html`<span class="panel-file" title=${card.path}>${card.path}</span>${editing && html`<${FormButtons} />`}`} title=${editing ? html`<${TitleInput} card=${card} />` : code(card.title)} onClose=${close}
    onFiles=${board?.writable && !editing ? (files) => attach(board, card.id, files) : null}>
    ${board && (card.archived
      ? html`<${Archived} board=${live} card=${card} />`
      : html`<${Actions} key=${board.key + "/" + card.id} board=${board} card=${card} column=${column} />`)}
    ${board && html`<${Fields} board=${board} card=${card} people=${who || null} />`}
    ${(card.problems ?? []).length > 0 && html`<ul class="detail-problems">${card.problems.map((p) => html`<li>${`${p.code} ${p.message}`}</li>`)}</ul>`}
    ${!editing && html`<div class="md" dangerouslySetInnerHTML=${{ __html: markdown(body, picture) }}></div>`}
    ${!editing && board && html`<${Files} board=${board} card=${card} />`}
    ${!editing && board && html`<${Activity} key=${board.key + "/" + card.id} board=${board} card=${card} picture=${picture} />`}
    ${!editing && board && log?.available && log.entries.length > 0 && html`
      <h2 class="panel-section">${t.history}</h2>
      <ul class="hist-list">${log.entries.map((entry) => html`<${HistoryRow} board=${board} entry=${entry} inCard />`)}</ul>`}
  <//>`;
}

// PICTURE says which files the panel shows as pictures, by their ending.
const PICTURE = /\.(png|jpe?g|gif|webp|avif|svg|bmp)$/i;

// Files shows what is attached to the card: pictures as pictures, other
// files as a line each. Each can be taken off, like kard detach; files
// dropped onto the panel or picked here are attached, like kard attach.
function Files({ board, card }) {
  const pick = useRef(null);
  const files = card.files ?? [];
  if (!board.writable && files.length === 0) return null;
  const url = (f) => fileURL(board, card.id, f.name);
  const detach = (f) => html`<button type="button" class="file-detach" aria-label=${t.detach(f.name)} title=${t.detach(f.name)}
    onClick=${() => act(board, card.id, "detach", { files: [f.name] })}>×</button>`;
  const pictures = files.filter((f) => PICTURE.test(f.name));
  const others = files.filter((f) => !PICTURE.test(f.name));
  const chosen = (e) => { attach(board, card.id, e.target.files); e.target.value = ""; };

  return html`
    <h2 class="panel-section">
      <span>${t.files}</span>${files.length > 0 && html`<span class="panel-count">${String(files.length)}</span>`}
      ${board.writable && html`<button type="button" class="file-pick" title=${t.attachHint} onClick=${() => pick.current?.click()}>
        <${Icon} name="clip" /><span>${t.attach}</span></button>
        <input ref=${pick} type="file" multiple hidden onChange=${chosen} />`}
    </h2>
    ${files.length === 0 && html`<p class="file-hint">${t.attachHint}</p>`}
    ${pictures.length > 0 && html`<div class="file-pictures">${pictures.map((f) => html`<figure key=${f.name} class="file-picture">
      <a href=${url(f)} target="_blank" rel="noopener"><img src=${url(f)} alt=${f.name} loading="lazy" /></a>
      <figcaption class="file-line"><span class="file-name" title=${f.path}>${f.name}</span><span class="file-size">${size(f.size)}</span>${board.writable && detach(f)}</figcaption>
    </figure>`)}</div>`}
    ${others.length > 0 && html`<ul class="file-list">${others.map((f) => html`<li key=${f.name} class="file-line">
      <${Icon} name="file" />
      <a class="file-name" href=${url(f)} target="_blank" rel="noopener" title=${f.path}>${f.name}</a>
      <span class="file-size">${size(f.size)}</span>${board.writable && detach(f)}
    </li>`)}</ul>`}`;
}

// openQuestion returns the index of the question the card waits on: the
// last one an agent asked, while the card is waiting.
function openQuestion(board, card) {
  if (card.state !== "waiting") return -1;
  const entries = card.activity ?? [];
  for (let i = entries.length - 1; i >= 0; i--) {
    if (entries[i].kind === "question" && isAgent(board, entries[i].author)) return i;
  }
  return -1;
}

// Activity is what was said about the card, oldest first, and below it a
// field to say something: a comment, or a question, like kard comment and
// kard ask. The question the card waits on carries the highlighter.
function Activity({ board, card, picture }) {
  const entries = card.activity ?? [];
  const open = openQuestion(board, card);
  const who = (id) => html`<${Who} person=${personOf(board, id)} mine=${isMe(board, id)} agent=${isAgent(board, id)} />`;
  if (!board.writable && entries.length === 0) return null;

  return html`
    <h2 class="panel-section"><span>${t.activity}</span>${entries.length > 0 && html`<span class="panel-count">${String(entries.length)}</span>`}</h2>
    ${entries.length > 0 && html`<ol class="talk-list">${entries.map((e, i) => html`<li key=${i} class=${cls("talk", i === open && "is-open")}>
      <div class="talk-head">
        <${Who} person=${personOf(board, e.author)} mine=${isMe(board, e.author)} agent=${isAgent(board, e.author)} named />
        ${e.kind === "question" && html`<span class="talk-kind" title=${i === open ? t.openQuestion : undefined}>${t.question}</span>`}
        ${(e.to ?? []).length > 0 && html`<span class="talk-to"><span aria-hidden="true">→</span>${e.to.map(who)}</span>`}
        <time class="talk-time" datetime=${e.time} title=${new Date(e.time).toLocaleString(LOCALE)}>${ago(e.time)}</time>
      </div>
      <div class="md talk-text" dangerouslySetInnerHTML=${{ __html: markdown(e.text, picture) }}></div>
    </li>`)}</ol>`}
    ${board.writable && html`<${Say} board=${board} card=${card} />`}`;
}

// Say is the field below the activity. A comment changes nothing about the
// card; a question is for whom "for whom" names, or for whoever sees it.
// Cmd or Ctrl and Enter sends. What was typed stays until it is sent.
function Say({ board, card }) {
  const [text, setText] = useState("");
  const [asking, setAsking] = useState(false);
  const [to, setTo] = useState("");
  const list = "talk-people-" + state.data.boards.indexOf(board);
  const send = (e) => {
    e.preventDefault();
    if (!text.trim()) return;
    const extra = { message: text };
    if (asking) extra.to = to.split(",").map((n) => n.trim()).filter(Boolean);
    act(board, card.id, asking ? "ask" : "comment", extra, false, () => { setText(""); setTo(""); setAsking(false); });
  };
  const keyDown = (e) => {
    if (e.key === "Enter" && (e.metaKey || e.ctrlKey)) { e.preventDefault(); e.target.form.requestSubmit(); }
    if (e.key === "Escape") { e.stopPropagation(); e.target.blur(); }
  };
  const tab = (on, icon, label, click) => html`<button type="button" class=${on ? "is-on" : ""} aria-pressed=${String(on)} onClick=${click}><${Icon} name=${icon} /><span>${label}</span></button>`;

  return html`<form class="talk-form" onSubmit=${send}>
    ${!me(board) && html`<p class="panel-note">${code(t.mineHint)}</p>`}
    <textarea class="field-textarea talk-input" rows="3" value=${text} spellcheck="true"
      placeholder=${asking ? t.questionHint : t.commentHint} aria-label=${asking ? t.question : t.comment}
      onInput=${(e) => setText(e.target.value)} onKeyDown=${keyDown}></textarea>
    <div class="talk-row">
      <div class="field-segments" role="group" aria-label=${t.activity}>
        ${tab(!asking, "comment", t.comment, () => setAsking(false))}${tab(asking, "waiting", t.question, () => setAsking(true))}
      </div>
      ${asking && html`<input class="act-input" type="text" value=${to} placeholder=${t.askTo} aria-label=${t.askTo}
        list=${list} autocomplete="off" onInput=${(e) => setTo(e.target.value)} />
        <datalist id=${list}>${board.people.map((p) => html`<option key=${p.id} value=${p.id} label=${p.name || undefined}></option>`)}</datalist>`}
      <button type="submit" class="act-button is-primary talk-send" disabled=${!text.trim()}>${asking ? t.askQuestion : t.postComment}</button>
    </div>
  </form>`;
}

// Actions shows what can be done with the open card: on its way through
// the columns (take, done, move, each an action of the command line) and,
// apart at the right, "Edit", which turns the whole card into a form.
function Actions({ board, card, column }) {
  if (!board.writable) return html`<p class="panel-note">${t.readOnly(board.git?.error ?? board.sync)}</p>`;
  // A card with changes that are not committed cannot be changed through
  // kard on a board that commits: say so before the action is refused.
  const unsaved = board.git?.dirty?.includes(card.id);
  const who = people(card);
  const doing = board.columns.find((c) => c.doing);
  const done = board.columns.find((c) => c.done);
  const mineAlone = who.length === 1 && isMe(board, who[0]);
  const canTake = me(board) && !(mineAlone && (!doing || card.column === doing.id));
  // The picker always shows "…": it is a list of actions, not a value.
  const move = (e) => { if (e.target.value) act(board, card.id, "move", { column: e.target.value }); };

  return html`<div class="act">
    ${unsaved && html`<p class="panel-note">${t.notCommitted}</p>`}
    <div class="act-row">
      ${canTake && html`<button type="button" class="act-button is-primary" onClick=${() => act(board, card.id, "take")}>${t.take}</button>`}
      ${done && !column?.done && html`<button type="button" class="act-button" onClick=${() => act(board, card.id, "done")}>${t.finish}</button>`}
      ${column?.done && html`<button type="button" class="act-button" onClick=${() => act(board, card.id, "archive")}>${t.archive}</button>`}
      <span class="act-pick"><select class="act-select" aria-label=${t.moveTo} value="" onChange=${move}>
        <option value="">${t.moveTo + " …"}</option>
        ${board.columns.filter((c) => c.id !== card.column).map((c) => html`<option key=${c.id} value=${c.id}>${c.title}</option>`)}
      </select></span>
      ${!unsaved && !isEditing(board, card) && html`<button type="button" class="act-button act-edit" title=${t.edit}
        onClick=${() => startEditing(board, card)}><${Icon} name="pencil" /><span>${t.editShort}</span></button>`}
    </div>
  </div>`;
}

// People shows who the card belongs to, each with a button that takes the
// person off, and "+" that opens the people of the board: assign and
// unassign of the command line, done at once. It is drawn anew for each
// card, so a search typed for one card does not stay for the next.
function People({ board, card }) {
  const plus = useRef(null);
  const [open, setOpen] = useState(false);
  const [left, setLeft] = useState(0);
  // "+" opens the list, and so does "Hand over …" in the card menu.
  const show = () => {
    const button = plus.current, row = button?.parentElement;
    // Below "+", but never past the right edge of the row.
    if (button && row) setLeft(Math.max(0, Math.min(button.offsetLeft, row.clientWidth - 300)));
    setOpen(true);
  };
  useEffect(() => {
    if (state.focusPerson) { state.focusPerson = false; show(); }
  });
  const on = people(card);

  return html`<div class="act-people">
    ${on.map((id) => {
      const who = personOf(board, id);
      return html`<span key=${id} class="act-person"><${Who} person=${who} mine=${isMe(board, id)} agent=${isAgent(board, id)} named /><button
        type="button" class="act-remove" aria-label=${t.removePerson(personName(who))} title=${t.removePerson(personName(who))}
        onClick=${() => act(board, card.id, "unassign", { people: [id] })}>×</button></span>`;
    })}
    <button ref=${plus} type="button" class=${cls("act-button act-add", open && "is-open")} aria-label=${t.addPerson} title=${t.addPerson}
      aria-haspopup="dialog" aria-expanded=${String(open)} onClick=${() => (open ? setOpen(false) : show())}>+</button>
    ${open && html`<${PeoplePicker} board=${board} card=${card} left=${left} plus=${plus} onClose=${() => setOpen(false)} />`}
  </div>`;
}

// PeoplePicker is the list "+" opens: a search on top, below it the people
// the board knows, those on the card first and ticked. A click, or the
// arrow keys and Enter, puts a person on the card or takes them off, and
// the list stays open for the next. Typing searches the list; when nobody
// fits, it offers what was typed as a new person, and Enter alone takes
// it too, also the beginning of a name, like the command. Escape or a
// click elsewhere closes it.
function PeoplePicker({ board, card, left, plus, onClose }) {
  const box = useRef(null);
  const search = useRef(null);
  const list = useRef(null);
  const [typed, setTyped] = useState("");
  const [active, setActive] = useState(-1);
  useEffect(() => { search.current?.focus(); }, []);
  useEffect(() => { list.current?.children[active]?.scrollIntoView({ block: "nearest" }); }, [active]);
  useEffect(() => {
    const away = (e) => { if (!box.current?.contains(e.target) && !plus.current?.contains(e.target)) onClose(); };
    document.addEventListener("pointerdown", away, true);
    return () => document.removeEventListener("pointerdown", away, true);
  }, []);

  const on = people(card);
  // Those on the card first, as they were when the list opened: a click
  // does not move a line away from under the pointer.
  const [first] = useState(() => [...on, ...board.people.map((p) => p.id).filter((id) => !on.includes(id))]);
  const order = [...first, ...on.filter((id) => !first.includes(id))];
  const key = typed.trim();
  const known = order.map((id) => personOf(board, id));
  const found = known.filter((p) => fits(p, key));
  const options = found.length || !key ? found.map((p) => ({ person: p })) : [{ name: key }];
  const chosen = options[active];
  const id = "person-list-" + state.data.boards.indexOf(board);

  const pick = (o) => {
    const name = o.person ? o.person.id : o.name;
    const taken = on.includes(name);
    act(board, card.id, taken ? "unassign" : "assign", taken ? { people: [name] } : { people: [name], add: true });
    setTyped("");
    setActive(-1);
    search.current?.focus();
  };
  const submit = (e) => {
    e.preventDefault();
    if (chosen) pick(chosen);
    else if (key) pick({ name: key });
  };
  const input = (e) => {
    setTyped(e.target.value);
    // What is typed picks the first that fits; with nothing typed, nobody.
    setActive(e.target.value.trim() ? 0 : -1);
  };
  const keyDown = (e) => {
    const n = options.length;
    if (e.key === "ArrowDown" && n) { e.preventDefault(); setActive((i) => Math.min(i + 1, n - 1)); }
    if (e.key === "ArrowUp" && n) { e.preventDefault(); setActive((i) => Math.max(i - 1, 0)); }
    if (e.key === "Escape") { e.stopPropagation(); onClose(); plus.current?.focus(); }
    if (e.key === "Tab") onClose();
  };
  const option = (o, i) => {
    const ticked = !!o.person && on.includes(o.person.id);
    return html`<li key=${o.person ? o.person.id : "new"} id=${id + "-" + i} role="option" aria-selected=${String(ticked)}
      class=${cls("act-option", i === active && "is-active", ticked && "is-on")}
      onMouseDown=${(e) => e.preventDefault()} onMouseMove=${() => i !== active && setActive(i)} onClick=${() => pick(o)}>
      <span class="act-tick" aria-hidden="true">${ticked && html`<${Icon} name="ok" />`}</span>
      ${o.person
        ? html`<${Who} person=${o.person} mine=${isMe(board, o.person.id)} agent=${isAgent(board, o.person.id)} named />${o.person.name && html`<span class="act-option-id">${o.person.id}</span>`}`
        : html`<span class="act-option-new">${t.assignNew(o.name)}</span>`}
    </li>`;
  };

  return html`<form ref=${box} class="menu-panel act-picker" style=${{ left: left + "px" }} role="dialog" aria-label=${t.addPerson} onSubmit=${submit}>
    <input ref=${search} class="act-input act-search" type="text" placeholder=${t.findPerson} aria-label=${t.findPerson}
      value=${typed} autocomplete="off" role="combobox" aria-autocomplete="list" aria-controls=${id} aria-expanded="true"
      aria-activedescendant=${chosen ? id + "-" + active : undefined} onInput=${input} onKeyDown=${keyDown} />
    ${options.length > 0
      ? html`<ul ref=${list} id=${id} class="act-list" role="listbox" aria-multiselectable="true" aria-label=${t.knownPeople}>${options.map(option)}</ul>`
      : html`<p class="act-empty">${t.nobodyKnown}</p>`}
  </form>`;
}

// fits says whether a person fits what was typed: the beginning of the
// short name or address, of the name in Git, or of a word of either, so
// "bot" finds alpha-bot and "terbeek" laura.terbeek@…, ignoring case and
// accents. Picking from the list sends the whole id, so it may find more
// than kard would from the beginning alone.
function fits(person, typed) {
  const key = fold(typed);
  if (!key) return true;
  const words = (s) => [s, ...s.split(/[\s._@+-]+/)];
  return [...words(fold(person.id)), ...words(fold(person.name || ""))].some((w) => w && w.startsWith(key));
}
const fold = (s) => s.trim().toLowerCase().replace(/ß/g, "ss").normalize("NFD").replace(/\p{M}/gu, "");
