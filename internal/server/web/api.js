// Talking to `kard ui`: loading the boards, a card and the history, following
// changes, and asking for the actions the command line has.

import { state, refresh, visibleBoards } from "./state.js";

export async function load(rescan = false) {
  try {
    const res = await fetch("/api/state" + (rescan ? "?rescan" : ""));
    if (!res.ok) throw new Error(await res.text());
    state.data = await res.json();
    state.error = "";
  } catch (err) {
    state.error = String(err.message || err);
  }
  if (state.open) await loadDetail();
  if (state.history) await loadHistory();
  if (state.archive) await loadArchive();
  refresh();
}

const getJSON = async (url) => {
  const res = await fetch(url);
  return res.ok ? res.json() : null;
};

async function loadDetail() {
  const { board, id } = state.open;
  const where = `board=${encodeURIComponent(board)}&id=${encodeURIComponent(id)}`;
  try {
    const [detail, log] = await Promise.all([
      getJSON("/api/card?" + where),
      getJSON(`/api/history?board=${encodeURIComponent(board)}&card=${encodeURIComponent(id)}&limit=30`),
    ]);
    state.open = detail ? { board, id, detail, log } : null; // the card is gone
  } catch {
    state.open = null;
  }
}

export async function openCard(board, card) {
  state.history = null;
  state.problems = false;
  state.archive = null;
  state.open = { board: board.id, id: card.id, detail: null };
  state.edit = null;
  await loadDetail();
  refresh();
}

// loadHistory reads the Git history of every visible board and merges it
// into one list, newest first. Boards outside a Git repository are named
// instead.
async function loadHistory() {
  const boards = visibleBoards().filter((b) => b.id && !b.error);
  const logs = await Promise.all(boards.map((b) =>
    getJSON(`/api/history?board=${encodeURIComponent(b.id)}&limit=60`).catch(() => null)));
  const rows = [];
  const missing = [];
  logs.forEach((log, i) => {
    if (!log?.available) { missing.push(boards[i]); return; }
    for (const entry of log.entries) rows.push({ board: boards[i], entry });
  });
  // Compare moments, not texts: commits come from machines in different
  // time zones, so their dates do not sort as strings.
  rows.sort((a, b) => Date.parse(b.entry.date) - Date.parse(a.entry.date));
  state.history = { rows: rows.slice(0, 120), missing, branch: boards.length === 1 ? logs[0]?.branch : "" };
}

export async function openHistory() {
  state.open = null;
  state.edit = null;
  state.problems = false;
  state.archive = null;
  state.history = { rows: [], missing: [], branch: "" };
  await loadHistory();
  refresh();
}

// loadArchive reads the archive of every visible board: its cards, the
// newest month first, like kard list --archived.
async function loadArchive() {
  const boards = visibleBoards().filter((b) => b.id && !b.error);
  const lists = await Promise.all(boards.map((b) =>
    getJSON(`/api/archive?board=${encodeURIComponent(b.id)}`).catch(() => null)));
  state.archive = { lists: boards.map((board, i) => ({ board, cards: lists[i]?.cards ?? [] })) };
}

export async function openArchive() {
  state.open = null;
  state.edit = null;
  state.problems = false;
  state.history = null;
  state.archive = { lists: [] };
  await loadArchive();
  refresh();
}

const post = (url, body) => fetch(url, {
  method: "POST",
  headers: { "Content-Type": "application/json", "X-Kardboard": "1" },
  body: JSON.stringify(body),
});

// settle reads the answer to a change. If a rule of the board refused it,
// the notice offers to do it anyway, which is retry. done is called with
// the answer once the change has happened.
async function settle(res, retry, done) {
  if (!res.ok) {
    const problem = await res.json().catch(() => ({ error: res.statusText }));
    state.notice = { text: problem.error, retry: problem.refused && retry ? retry : null };
    return;
  }
  // The change happened, but may not have reached the remote.
  const answer = await res.json().catch(() => ({}));
  if (answer.warning) state.notice = { text: answer.warning, retry: null };
  done?.(answer);
}

// act asks the server for one action on one card. The actions are those of
// the command line. If a rule of the board refuses, the user may repeat the
// action with force, like --force. done is called once the action has
// happened, also if that took the second try.
export async function act(board, cardId, action, extra = {}, force = false, done = null) {
  state.notice = null;
  try {
    const res = await post("/api/action", { board: board.id, card: cardId, action, ...extra, force });
    await settle(res, !force && (() => act(board, cardId, action, extra, true, done)), done);
  } catch (err) {
    state.notice = { text: String(err.message || err), retry: null };
  }
  await load();
}

// base64 writes the bytes of a file as base64, a piece at a time: a whole
// file at once would be too many arguments for one call.
function base64(buffer) {
  const bytes = new Uint8Array(buffer);
  let text = "";
  for (let i = 0; i < bytes.length; i += 0x8000) text += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
  return btoa(text);
}

// attach sends files to a card, like kard attach. They travel as base64
// inside JSON, so the request meets the same checks as every other change.
// A file over 5 MB is refused at first and can be attached anyway.
export async function attach(board, cardId, files, force = false) {
  files = [...files];
  if (!files.length) return;
  state.notice = null;
  try {
    const list = await Promise.all(files.map(async (f) => ({ name: f.name, data: base64(await f.arrayBuffer()) })));
    const res = await post("/api/attach", { board: board.id, card: cardId, files: list, force });
    await settle(res, !force && (() => attach(board, cardId, files, true)));
  } catch (err) {
    state.notice = { text: String(err.message || err), retry: null };
  }
  await load();
}

// syncBoard pulls and pushes one board with sync: push, like `kard sync`.
export async function syncBoard(board) {
  if (state.syncing) return;
  state.notice = null;
  state.syncing = board.key;
  refresh();
  try {
    const res = await post("/api/sync", { board: board.id });
    const answer = await res.json().catch(() => ({ error: res.statusText }));
    // Success needs no words: the entry in the menu then says "up to date".
    if (!res.ok) state.notice = { text: answer.error, retry: null };
  } catch (err) {
    state.notice = { text: String(err.message || err), retry: null };
  }
  state.syncing = null;
  await load();
}

// syncWaiting brings every shown board level that is not: the ones with
// something to pull or to push.
export async function syncWaiting() {
  const waiting = visibleBoards().filter((b) => b.sync === "push" && b.git && !b.git.error && (b.git.behind > 0 || b.git.ahead > 0));
  for (const board of waiting) await syncBoard(board);
}

// lookAtRemotes has the server ask the remotes now. It does so by itself
// every minute; whoever comes back to the page should not have to wait for
// that. If something is new, the server says so as for any change.
function lookAtRemotes() {
  if (!state.data || !visibleBoards().some((b) => b.sync === "push")) return;
  post("/api/fetch", {}).catch(() => {});
}

// follow listens for changes the server sees on disk, and looks at the
// remotes when the user comes back to the page.
export function follow() {
  const events = new EventSource("/api/events");
  events.onopen = () => { state.live = true; refresh(); };
  events.onerror = () => { state.live = false; refresh(); };
  events.addEventListener("change", () => load());
  window.addEventListener("focus", lookAtRemotes);
  document.addEventListener("visibilitychange", () => { if (document.visibilityState === "visible") lookAtRemotes(); });
}
