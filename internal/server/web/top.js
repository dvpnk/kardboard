// The top bar holds the few things that are always needed: which projects,
// the filter, and a menu for the rest.

import { html, cls, useEffect, useRef } from "./preact.js";
import { t } from "./texts.js";
import {
  state, refresh, store, applyTheme, visibleBoards, isHidden, colourOf, people, isLate,
  matches, activeFilters, countProblems, remoteState, setMine, setWaiting, openFilters, knowsMe, isMine, waitsForMe,
} from "./state.js";
import { load, openHistory, openArchive, syncBoard, syncWaiting } from "./api.js";
import { Icon, Dot, Brand, code } from "./parts.js";

// From left to right: what is shown, from coarse to fine (which projects,
// which of their cards), then the menu. Nothing is said while all is well;
// only a lost connection shows up, quietly, and the menu explains it, and a
// board that is not level with its remote says what waits.
export function TopBar() {
  return html`<header class="top">
    <${Brand} />
    <${ProjectMenu} />
    <${FilterMenu} />
    <span class="top-spacer"></span>
    ${!state.live && html`<span class="top-offline" title=${t.liveOff.replaceAll("`", "")}>${t.offline}</span>`}
    <${RemoteHint} />
    <${SettingsMenu} />
  </header>`;
}

// RemoteHint says in the bar how much there is to pull and to push, summed
// over the shown boards with sync: push, and brings them level on a click.
// While they are level there is nothing to say, and nothing is shown; the
// menu lists the boards one by one.
function RemoteHint() {
  const remotes = visibleBoards().filter((b) => b.sync === "push" && b.git && !b.git.error);
  const behind = remotes.reduce((n, b) => n + b.git.behind, 0);
  const ahead = remotes.reduce((n, b) => n + b.git.ahead, 0);
  if (behind === 0 && ahead === 0) return null;
  const label = [behind > 0 && t.toPull(behind), ahead > 0 && t.toPush(ahead)].filter(Boolean).join(" · ");
  return html`<button type="button" class="top-remote" title=${t.syncNow}
    disabled=${state.syncing !== null} onClick=${syncWaiting}>
    <${Icon} name="remote" /><span>${state.syncing !== null ? "…" : label}</span>
  </button>`;
}

// Menu draws a button that opens a panel below it. Only one menu is open at
// a time; a click elsewhere or Escape closes it. square makes a button that
// shows only an icon.
function Menu({ name, label, title, content, square = false }) {
  const open = state.menu === name;
  return html`<div class="menu-wrap">
    <button type="button" class=${cls("menu-button", square && "menu-square", open && "is-open")}
      aria-haspopup="true" aria-expanded=${String(open)} title=${title}
      onClick=${() => { state.cardMenu = null; state.menu = open ? null : name; refresh(); }}>${label}</button>
    ${open && html`<div class=${"menu-panel " + name + "-panel"}>${content()}</div>`}
  </div>`;
}

// The usual shortcut for "find something here": Cmd+K on a Mac, Ctrl+K
// elsewhere. "/" works as well.
const IS_MAC = /Mac|iPhone|iPad/.test(navigator.platform || navigator.userAgent);
const SEARCH_KEY = IS_MAC ? "⌘K" : "Ctrl+K";
const SEARCH_KEYS = IS_MAC ? ["⌘", "K"] : ["Ctrl", "K"];

// FilterMenu holds everything that narrows down which cards are shown: the
// search on top, then the filters. Each filter says how many cards it would
// leave, so one can tell before switching it on. The button is dark while
// something narrows the view, and says what: the search text and how many
// filters.
function FilterMenu() {
  const known = knowsMe();
  const on = activeFilters();
  const text = state.filter.trim();
  const all = visibleBoards().flatMap((board) => board.cards.map((card) => ({ card, board })));
  const count = (test) => all.filter(test).length;
  const tagCounts = new Map();
  for (const { card } of all) for (const tag of card.fields.tags ?? []) tagCounts.set(tag, (tagCounts.get(tag) ?? 0) + 1);
  const tags = [...tagCounts.keys()].sort();
  // Tags that no visible card has any more cannot be switched off by hand.
  state.tags = state.tags.filter((tag) => tagCounts.has(tag));
  const toggleTag = (tag) => {
    state.tags = state.tags.includes(tag) ? state.tags.filter((x) => x !== tag) : [...state.tags, tag];
    refresh();
  };
  // The enum fields of the visible boards, such as size and milestone, by
  // name: each lists the values the visible cards have, in the order the
  // board gives them, and how many cards have each.
  const choices = new Map();
  for (const board of visibleBoards()) {
    for (const field of board.fields.filter((f) => f.type === "enum")) {
      if (!choices.has(field.name)) choices.set(field.name, { field, counts: new Map() });
    }
  }
  for (const { card } of all) {
    for (const [name, { counts }] of choices) {
      const v = card.fields[name];
      if (v != null) counts.set(v, (counts.get(v) ?? 0) + 1);
    }
  }
  for (const [name, choice] of choices) {
    const order = choice.field.values ?? [];
    choice.values = [...choice.counts.keys()].sort((a, b) => order.indexOf(a) - order.indexOf(b));
    // As with tags: a value no visible card has cannot be switched off.
    state.values[name] = (state.values[name] ?? []).filter((v) => choice.counts.has(v));
    if (!choice.values.length) choices.delete(name);
  }
  const toggleValue = (name, v) => {
    const now = state.values[name] ?? [];
    state.values[name] = now.includes(v) ? now.filter((x) => x !== v) : [...now, v];
    refresh();
  };
  const clear = () => { state.filter = ""; state.overdue = false; state.tags = []; state.values = {}; setWaiting(false); setMine(false); };
  const open = state.menu === "filters";

  return html`<div class="menu-wrap">
    <button type="button" class=${cls("menu-button", "menu-square", (on > 0 || text) && "is-active", open && "is-open")}
      aria-haspopup="true" aria-expanded=${String(open)} title=${`${t.filters} (${SEARCH_KEY})`} aria-label=${t.filters}
      onClick=${() => { if (open) { state.menu = null; refresh(); } else openFilters(); }}>
      <${Icon} name="filter" />
      ${text && html`<span class="filter-term">${text}</span>`}
      ${on > 0 && html`<span class="filter-n">${String(on)}</span>`}
    </button>
    ${open && html`<div class="menu-panel filter-panel">
      <${SearchBox} />
      <div class="filter-rows">
        <${FilterRow} icon="person" label=${t.mine} n=${known ? count(({ card, board }) => isMine(card, board)) : 0}
          checked=${state.mine && known} disabled=${!known} onChange=${(e) => setMine(e.target.checked)} />
        <${FilterRow} icon="waiting" label=${t.waitingMe} n=${known ? count(({ card, board }) => waitsForMe(card, board)) : 0}
          checked=${state.waiting && known} disabled=${!known} onChange=${(e) => setWaiting(e.target.checked)} />
        <${FilterRow} icon="clock" label=${t.overdueOnly} n=${count(({ card, board }) => isLate(card, board))}
          checked=${state.overdue} onChange=${(e) => { state.overdue = e.target.checked; refresh(); }} />
      </div>
      ${!known && html`<p class="menu-hint">${code(t.mineHint)}</p>`}
      ${[...choices].map(([name, { field, counts, values }]) => html`
        <h2 key=${"h-" + name} class="menu-heading">${field.title}</h2>
        <div key=${"v-" + name} class="filter-tags">${values.map((v) => {
          const on = (state.values[name] ?? []).includes(v);
          return html`<button key=${v} type="button" class=${cls("filter-tag", "is-value", on && "is-on")}
            aria-pressed=${String(on)} onClick=${() => toggleValue(name, v)}>
            ${v}<span class="filter-count">${String(counts.get(v))}</span>
          </button>`;
        })}</div>`)}
      ${tags.length > 0 && html`
        <h2 class="menu-heading">${t.tags}</h2>
        <div class="filter-tags">${tags.map((tag) => html`
          <button key=${tag} type="button" class=${cls("filter-tag", state.tags.includes(tag) && "is-on")}
            aria-pressed=${String(state.tags.includes(tag))} onClick=${() => toggleTag(tag)}>
            ${"#" + tag}<span class="filter-count">${String(tagCounts.get(tag))}</span>
          </button>`)}
        </div>`}
      <div class="filter-foot">
        <span>${t.showing(count(({ card, board }) => matches(card, board)), all.length)}</span>
        ${(on > 0 || text) && html`<button type="button" onClick=${clear}>${t.clearFilters}</button>`}
      </div>
    </div>`}
  </div>`;
}

// SearchBox is the search field on top of the filter menu. It takes the
// cursor when the menu opens. The keys that bring one here make way for
// the text.
function SearchBox() {
  const input = useRef(null);
  useEffect(() => { input.current?.focus(); }, []);
  return html`<label class="filter-search">
    <${Icon} name="search" />
    <input id="filter" ref=${input} class="filter-input" type="search" placeholder=${t.search} value=${state.filter}
      aria-label=${t.search} onInput=${(e) => { state.filter = e.target.value; refresh(); }} />
    ${!state.filter && html`<span class="filter-keys" aria-hidden="true">${SEARCH_KEYS.map((k) => html`<kbd>${k}</kbd>`)}</span>`}
  </label>`;
}

// FilterRow is one filter: a mark, its name, how many cards it leaves, and
// a switch.
function FilterRow({ icon, label, n, checked, onChange, disabled = false }) {
  return html`<label class=${cls("filter-row", disabled && "is-off")}>
    <${Icon} name=${icon} />
    <span class="filter-name">${label}</span>
    <span class="filter-count">${String(n)}</span>
    <input type="checkbox" class="filter-switch" role="switch" checked=${checked} disabled=${disabled} onChange=${onChange} />
  </label>`;
}

function ProjectMenu() {
  const all = state.data.boards;
  const visible = visibleBoards();
  const setHidden = (keys) => { state.hidden = keys; store("hidden", keys); refresh(); };
  const toggle = (board) => {
    const hidden = new Set(all.filter(isHidden).map((b) => b.key));
    hidden.has(board.key) ? hidden.delete(board.key) : hidden.add(board.key);
    setHidden([...hidden]);
  };
  const alone = (board) => {
    const isAlone = visible.length === 1 && visible[0] === board;
    setHidden(isAlone ? [] : all.filter((b) => b !== board).map((b) => b.key));
  };

  let name;
  if (visible.length === 0) name = t.noProjects;
  else if (visible.length === 1) name = visible[0].name;
  else if (visible.length === all.length) name = t.allProjects(all.length);
  else name = t.someProjects(visible.length, all.length);
  const label = html`
    ${visible.length === 1 && html`<${Dot} colour=${colourOf(visible[0])} />`}
    <span class="menu-label">${name}</span>
    ${visible.length === 1 && html`<${BranchTag} board=${visible[0]} />`}
    <span class="menu-caret" aria-hidden="true">▾</span>`;

  return html`<${Menu} name="projects" label=${label} title=${t.projects} content=${() => html`
    ${all.map((b) => {
      const isAlone = visible.length === 1 && visible[0] === b;
      return html`<div key=${b.key} class=${cls("proj-row", isHidden(b) && "is-off")}>
        <input type="checkbox" class="proj-check" checked=${!isHidden(b)} aria-label=${b.name} onChange=${() => toggle(b)} />
        <button type="button" class="proj-pick" title=${(isAlone ? t.all : t.only) + "\n" + b.root} onClick=${() => alone(b)}>
          <${Dot} colour=${colourOf(b)} />
          <span class="proj-name">${b.name}</span>
          <${BranchTag} board=${b} />
          <span class="proj-count">${b.error ? "!" : String(b.cards.length)}</span>
        </button>
      </div>`;
    })}
    <p class="menu-hint">${t.pickHint}</p>
    <button class="proj-rescan" type="button" onClick=${() => load(true)}>${t.rescan}</button>`} />`;
}

// BranchTag names the branch a board in a code repository is seen on, when
// it is not the main one: the board then shows that branch's state, and
// changes made here stay on it until it is merged. On the main branch it
// says nothing.
function BranchTag({ board }) {
  const b = board.branch;
  if (!b) return null;
  return html`<span class="branch-tag" title=${t.onBranch(b)}><${Icon} name="branch" /><span class="branch-name">${b.name}</span></span>`;
}

// The menu behind the three dots holds everything that is not needed all
// the time: the history, the archive, what is wrong, the remotes, the appearance, and
// whether the page is connected. Its button carries a small mark while
// something is wrong or waiting.
function SettingsMenu() {
  // Who the user is and where kard got the name from, like kard whoami:
  // once if it is the same on every board, else board by board. The path
  // of the file or the board shows in the title.
  const known = visibleBoards().filter((b) => b.user);
  const same = new Set(known.map((b) => b.user.name + "\n" + b.user.source)).size === 1;
  const you = (same ? known.slice(0, 1) : known).map((b) => ({
    key: b.key, line: same ? t.you(b.user.name) : t.youOn(b.user.name, b.name),
    source: t.source[b.user.source] ?? "", where: b.user.where ?? "",
  }));
  const fromAccount = known.some((b) => b.user.source === "account");
  const { errors, warnings } = countProblems();
  const setTheme = (theme) => { state.theme = theme; store("theme", theme); applyTheme(); refresh(); };
  const go = (fn) => () => { state.menu = null; fn(); };
  const showProblems = () => { state.open = null; state.edit = null; state.history = null; state.archive = null; state.problems = true; refresh(); };
  // Boards that push to a remote. Each gets an entry that says how it
  // stands and brings it level on a click.
  const remotes = visibleBoards().filter((b) => b.sync === "push" && b.git && !b.git.error);
  const waiting = remotes.some((b) => b.git.behind > 0 || b.git.ahead > 0 || b.git.unreachable);
  const pip = errors > 0 ? "is-bad" : warnings > 0 ? "is-warn" : waiting ? "is-news" : "";
  const label = html`<span aria-hidden="true">⋯</span>${pip && html`<span class=${"menu-pip " + pip}></span>`}`;
  const count = [errors > 0 && t.errors(errors), warnings > 0 && t.warnings(warnings)].filter(Boolean).join(" · ");

  return html`<${Menu} name="settings" label=${label} title=${t.menuTitle} square content=${() => html`
    <button type="button" class="menu-item" onClick=${go(openHistory)}><${Icon} name="history" /><span>${t.history}</span></button>
    <button type="button" class="menu-item" onClick=${go(openArchive)}><${Icon} name="archived" /><span>${t.archive}</span></button>
    <button type="button" class="menu-item" onClick=${go(showProblems)}>
      <${Icon} name="bug" /><span>${t.problems}</span>
      ${count && html`<span class=${cls("menu-count", errors > 0 ? "is-bad" : "is-warn")}>${count}</span>`}
    </button>
    ${remotes.length > 0 && html`
      <h2 class="menu-heading">${t.remote}</h2>
      ${remotes.map((b) => html`<button key=${b.key} type="button" class="menu-item" title=${t.syncNow}
        disabled=${state.syncing !== null} onClick=${() => syncBoard(b)}>
        <${Icon} name="remote" /><span class="menu-item-name">${b.name}</span>
        <span class=${cls("menu-count", b.git.unreachable && "is-warn")}>${state.syncing === b.key ? "…" : remoteState(b)}</span>
      </button>`)}`}
    <h2 class="menu-heading">${t.theme}</h2>
    <div class="settings-segments" role="group" aria-label=${t.theme}>
      ${["system", "light", "dark"].map((theme) => html`<button key=${theme} type="button"
        class=${state.theme === theme ? "is-on" : ""} aria-pressed=${String(state.theme === theme)}
        onClick=${() => setTheme(theme)}>${t[theme]}</button>`)}
    </div>
    <hr class="menu-rule" />
    <p class="menu-hint settings-status"><span class=${cls("settings-live", state.live && "is-on")}></span><span>${code(state.live ? t.liveOn : t.liveOff)}</span></p>
    ${you.map((y) => html`<p key=${y.key} class="menu-hint menu-you">
      <span>${y.line}</span><span class="menu-source" title=${y.where || undefined}>${code(y.source)}</span></p>`)}
    ${fromAccount && html`<p class="menu-hint">${code(t.fromAccount)}</p>`}
    ${state.data?.version && html`<p class="menu-hint menu-version">${"kardboard " + state.data.version}</p>`}`} />`;
}
