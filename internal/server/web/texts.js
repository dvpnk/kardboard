// Texts of the page in English and German, and how dates are written. The
// page speaks the browser's language if it is German, English otherwise.

const TEXTS = {
  en: {
    filter: "Filter cards", projects: "Projects", only: "show only this project", all: "show all projects",
    allProjects: (n) => `All projects (${n})`, someProjects: (n, of) => `${n} of ${of} projects`, noProjects: "No project",
    pickHint: "Tick to show or hide. Click a name to see that project alone.",
    onBranch: (b) => b.detached
      ? `Commit ${b.name} is checked out, not a branch. This board shows that commit's state; ${b.main} does not see changes made here.`
      : `Branch ${b.name} is checked out. This board shows that branch's state; ${b.main} sees changes made here once the branch is merged.`,
    settings: "Settings", theme: "Appearance", system: "System", light: "Light", dark: "Dark",
    you: (name) => `You are ${name}`, youOn: (name, board) => `${board}: you are ${name}`,
    source: {
      env: "from `KARDBOARD_USER`", project: "from `.kard/config.yaml`", user: "from `~/.config/kardboard/config.yaml`",
      git: "from `git config user.email`", account: "from the account name of this computer",
    },
    fromAccount: "The name comes from the account name of this computer. `git config user.email` or `kard whoami --set <name>` gives a better one.",
    mineOff: "show everyone's cards again",
    overdue: (date) => `Overdue since ${date}`,
    cardMenu: "Actions for this card", handOver: "Hand over …", to: (column) => `To ${column}`,
    allGood: "Nothing is wrong.", search: "Search cards", menuTitle: "Menu",
    filters: "Filter", overdueOnly: "Overdue", tags: "Tags", clearFilters: "Clear",
    showing: (n, of) => `${n} of ${of} cards`,
    liveOn: "Connected. The page follows changes to the files.",
    liveOff: "Not connected: `kard ui` is not running. What you see may be out of date.",
    history: "History", noGit: (name) => `${name} is not in a Git repository, so it has no history.`, noCommits: "No commits yet.",
    hMoved: (a, b) => `${a} → ${b}`, hAdded: (col) => `new in ${col}`, hEdited: "edited", hAlsoEdited: ", edited",
    hRenamed: (id) => `renamed from ${id}`, hRanked: (col) => `reordered in ${col}`, hRemoved: (col) => `removed from ${col}`, hCards: (n) => `${n} cards`, problems: "What is wrong", unusable: "This board cannot be shown",
    mine: "Only mine", mineHint: "kard does not know who you are. Set `git config user.email`, or run `kard whoami --set <name>`.",
    open: "Open", doing: "In progress", done: "Done", none: "nothing here",
    boards: (n) => `${n} ${n === 1 ? "board" : "boards"}`, cards: (n) => `${n} ${n === 1 ? "card" : "cards"}`,
    errors: (n) => `${n} ${n === 1 ? "error" : "errors"}`, warnings: (n) => `${n} ${n === 1 ? "warning" : "warnings"}`,
    live: "live", offline: "offline", rescan: "look for new boards", close: "Close",
    noBoardsTitle: "No boards yet",
    noBoards: "Add the board of a project with `kard add <dir>`, or let kardboard find all boards below a directory with `kard scan <dir>`.",
    allHidden: "All projects are hidden. Tick one on the left.",
    noMatch: "No card matches.", column: "column", board: "board", limit: (n, max) => `${n} of ${max}`,
    take: "Take", finish: "Finish", moveTo: "Move to", addPerson: "add person", removePerson: (n) => `take ${n} off the card`,
    findPerson: "find a person", assignNew: (n) => `assign "${n}" as a new person`, knownPeople: "people of this board", nobodyKnown: "Type a short name or an e-mail address.",
    anyway: "Do it anyway", cancel: "Cancel", dismiss: "Dismiss",
    readOnly: (why) => `This board cannot be changed here: ${why}.`,
    remote: "Remote", upToDate: "up to date", toPull: (n) => `${n} to pull`, toPush: (n) => `${n} to push`, unreachable: "not reachable",
    syncNow: "Pull what is new and push what is waiting",
    notCommitted: "This card has changes that are not committed. Commit them first, then it can be changed here.",
    listHint: "a, b, c", clearValue: "Click again to remove", edit: "Edit card", editShort: "Edit", save: "Save", title: "Title", text: "Text", write: "Write", preview: "Preview", noText: "No text yet", file: "file",
    dates: "Dates", since: (d) => `since ${d}`,
    // The fields kard knows without board.yaml, when the board gives them no title.
    fieldNames: { assignee: "People", tags: "Tags", due: "Due", depends_on: "Depends on", created: "Created" },
    agent: "agent", waitingMe: "Waiting for me",
    lastingToday: "since today", lastingYesterday: "since yesterday",
    lastingDays: (n) => `for ${n} days`, lastingMonths: (n) => `for ${n} months`, lastingYears: (n) => `for ${n} years`,
    inColumnSince: (date) => `in this column since ${date}`,
    queued: (agents) => `Queued: it is ${agents || "an agent"}'s turn`,
    waiting: (who) => (who ? `Waiting: a question for ${who}` : "Waiting: a question for whoever sees it"),
    activity: "Activity", files: "Files", comment: "Comment", question: "Question", postComment: "Post comment", askQuestion: "Ask question",
    commentHint: "Write a comment … (Markdown)", questionHint: "Ask a question … (Markdown)",
    askTo: "for whom (optional)", openQuestion: "open question",
    attach: "Attach", attachHint: "Drop files here or pick them", dropHere: "Drop to attach",
    detach: (name) => `take ${name} off the card`,
    archive: "Archive", archiveAll: "Archive all finished cards of this column",
    archiveAsk: (n, column) => `Archive ${n === 1 ? "the card" : `all ${n} cards`} in ${column}? ${n === 1 ? "It leaves" : "They leave"} the board; Restore brings ${n === 1 ? "it" : "each"} back.`,
    nothingToArchive: "Nothing to archive: no card is in a column with done.",
    archiveNote: "The cards that were archived, newest month first. They are off the board; open one to read it or bring it back.",
    archiveEmpty: "The archive is empty. Archive on a finished card, or `kard archive`, moves cards here.",
    archivedOn: (month) => `Archived in ${month}. The card is off the board and cannot be changed; Restore brings it back with its activity and files.`,
    restore: "Restore", restoreTo: "Restore to",
    newIn: (column) => `New card in ${column}`, newTitle: "Title of the new card …",
    hArchived: (col) => `archived from ${col}`, hRestored: (col) => `restored to ${col}`,
  },
  de: {
    filter: "Karten filtern", projects: "Projekte", only: "nur dieses Projekt zeigen", all: "alle Projekte zeigen",
    allProjects: (n) => `Alle Projekte (${n})`, someProjects: (n, of) => `${n} von ${of} Projekten`, noProjects: "Kein Projekt",
    pickHint: "Haken blendet ein oder aus. Ein Klick auf den Namen zeigt das Projekt allein.",
    onBranch: (b) => b.detached
      ? `Ausgecheckt ist Commit ${b.name}, kein Branch. Das Board zeigt den Stand dieses Commits; ${b.main} sieht Änderungen von hier nicht.`
      : `Ausgecheckt ist Branch ${b.name}. Das Board zeigt den Stand dieses Branches; ${b.main} sieht Änderungen von hier erst nach dem Merge.`,
    settings: "Einstellungen", theme: "Darstellung", system: "System", light: "Hell", dark: "Dunkel",
    you: (name) => `Du bist ${name}`, youOn: (name, board) => `${board}: du bist ${name}`,
    source: {
      env: "aus `KARDBOARD_USER`", project: "aus `.kard/config.yaml`", user: "aus `~/.config/kardboard/config.yaml`",
      git: "aus `git config user.email`", account: "vom Kontonamen dieses Rechners",
    },
    fromAccount: "Der Name kommt vom Kontonamen dieses Rechners. `git config user.email` oder `kard whoami --set <name>` gibt einen besseren.",
    mineOff: "wieder die Karten aller zeigen",
    overdue: (date) => `Überfällig seit ${date}`,
    cardMenu: "Aktionen für diese Karte", handOver: "Übergeben …", to: (column) => `Nach ${column}`,
    allGood: "Alles in Ordnung.", search: "Karten suchen", menuTitle: "Menü",
    filters: "Filter", overdueOnly: "Überfällig", tags: "Schlagworte", clearFilters: "Zurücksetzen",
    showing: (n, of) => `${n} von ${of} Karten`,
    liveOn: "Verbunden. Die Seite folgt Änderungen an den Dateien.",
    liveOff: "Nicht verbunden: `kard ui` läuft nicht. Der Stand kann veraltet sein.",
    history: "Verlauf", noGit: (name) => `${name} liegt nicht in einem Git-Repository und hat deshalb keinen Verlauf.`, noCommits: "Noch keine Commits.",
    hMoved: (a, b) => `${a} → ${b}`, hAdded: (col) => `neu in ${col}`, hEdited: "geändert", hAlsoEdited: ", geändert",
    hRenamed: (id) => `umbenannt von ${id}`, hRanked: (col) => `umsortiert in ${col}`, hRemoved: (col) => `entfernt aus ${col}`, hCards: (n) => `${n} Karten`, problems: "Was nicht stimmt", unusable: "Dieses Board kann nicht gezeigt werden",
    mine: "Nur meine", mineHint: "kard weiß nicht, wer du bist. Setz `git config user.email` oder ruf `kard whoami --set <name>` auf.",
    open: "Offen", doing: "In Arbeit", done: "Erledigt", none: "nichts hier",
    boards: (n) => `${n} ${n === 1 ? "Board" : "Boards"}`, cards: (n) => `${n} ${n === 1 ? "Karte" : "Karten"}`,
    errors: (n) => `${n} Fehler`, warnings: (n) => `${n} ${n === 1 ? "Warnung" : "Warnungen"}`,
    live: "live", offline: "getrennt", rescan: "nach neuen Boards suchen", close: "Schließen",
    noBoardsTitle: "Noch keine Boards",
    noBoards: "Melde das Board eines Projekts mit `kard add <ordner>` an, oder lass kardboard mit `kard scan <ordner>` alle Boards unter einem Ordner finden.",
    allHidden: "Alle Projekte sind ausgeblendet. Hake links eines an.",
    noMatch: "Keine Karte passt.", column: "Spalte", board: "Board", limit: (n, max) => `${n} von ${max}`,
    take: "Nehmen", finish: "Abschließen", moveTo: "Verschieben nach", addPerson: "Person hinzufügen", removePerson: (n) => `${n} von der Karte nehmen`,
    findPerson: "Person suchen", assignNew: (n) => `„${n}“ als neue Person zuweisen`, knownPeople: "Personen dieses Boards", nobodyKnown: "Tippe einen Kurznamen oder eine E-Mail-Adresse.",
    anyway: "Trotzdem ausführen", cancel: "Abbrechen", dismiss: "Schließen",
    readOnly: (why) => `Dieses Board lässt sich hier nicht ändern: ${why}.`,
    remote: "Remote", upToDate: "aktuell", toPull: (n) => `${n} zu holen`, toPush: (n) => `${n} zu senden`, unreachable: "nicht erreichbar",
    syncNow: "Neues holen und Wartendes senden",
    notCommitted: "Diese Karte hat Änderungen ohne Commit. Erst committen, dann lässt sie sich hier ändern.",
    listHint: "a, b, c", clearValue: "Noch einmal klicken zum Entfernen", edit: "Karte bearbeiten", editShort: "Bearbeiten", save: "Speichern", title: "Titel", text: "Text", write: "Schreiben", preview: "Vorschau", noText: "Noch kein Text", file: "Datei",
    dates: "Zeitraum", since: (d) => `seit ${d}`,
    // The fields kard knows without board.yaml, when the board gives them no title.
    fieldNames: { assignee: "Personen", tags: "Tags", due: "Fällig", depends_on: "Hängt ab von", created: "Angelegt" },
    agent: "Agent", waitingMe: "Wartet auf mich",
    lastingToday: "seit heute", lastingYesterday: "seit gestern",
    lastingDays: (n) => `seit ${n} Tagen`, lastingMonths: (n) => `seit ${n} Monaten`, lastingYears: (n) => `seit ${n} Jahren`,
    inColumnSince: (date) => `in dieser Spalte seit ${date}`,
    queued: (agents) => `In der Schlange: ${agents || "ein Agent"} ist dran`,
    waiting: (who) => (who ? `Wartet: eine Frage an ${who}` : "Wartet: eine Frage an alle, die sie sehen"),
    activity: "Aktivität", files: "Dateien", comment: "Kommentar", question: "Frage", postComment: "Kommentar senden", askQuestion: "Frage stellen",
    commentHint: "Kommentar schreiben … (Markdown)", questionHint: "Frage stellen … (Markdown)",
    askTo: "an wen (optional)", openQuestion: "offene Frage",
    attach: "Anhängen", attachHint: "Dateien hierher ziehen oder auswählen", dropHere: "Loslassen zum Anhängen",
    detach: (name) => `${name} von der Karte nehmen`,
    archive: "Archivieren", archiveAll: "Alle erledigten Karten dieser Spalte archivieren",
    archiveAsk: (n, column) => `${n === 1 ? "Die Karte" : `Alle ${n} Karten`} in ${column} archivieren? ${n === 1 ? "Sie verlässt" : "Sie verlassen"} das Board; Wiederherstellen holt ${n === 1 ? "sie" : "jede"} zurück.`,
    nothingToArchive: "Nichts zu archivieren: keine Karte liegt in einer Spalte mit done.",
    archiveNote: "Die archivierten Karten, der neueste Monat zuerst. Sie sind nicht mehr auf dem Board; eine öffnen, um sie zu lesen oder zurückzuholen.",
    archiveEmpty: "Das Archiv ist leer. Archivieren an einer erledigten Karte, oder `kard archive`, bringt Karten hierher.",
    archivedOn: (month) => `Archiviert im ${month}. Die Karte ist nicht mehr auf dem Board und lässt sich nicht ändern; Wiederherstellen holt sie mit Aktivität und Dateien zurück.`,
    restore: "Wiederherstellen", restoreTo: "Wiederherstellen nach",
    newIn: (column) => `Neue Karte in ${column}`, newTitle: "Titel der neuen Karte …",
    hArchived: (col) => `archiviert aus ${col}`, hRestored: (col) => `wiederhergestellt nach ${col}`,
  },
};
export const lang = (navigator.language || "en").toLowerCase().startsWith("de") ? "de" : "en";
export const t = TEXTS[lang];
document.documentElement.lang = lang;

// Dates are written the way the browser's language writes them: 20.10.2026
// in German, Oct 20, 2026 in American English. The texts of the page only
// come in two languages, but dates follow the browser exactly.
export const LOCALE = navigator.language || "en";
const MONTH = new Intl.DateTimeFormat(LOCALE, { month: "long", year: "numeric" });
const FULL_DATE = new Intl.DateTimeFormat(LOCALE, { dateStyle: "medium" });
const SHORT_DATE = new Intl.DateTimeFormat(LOCALE, { day: "numeric", month: "short" });

// day formats a date written as YYYY-MM-DD. With compact, a date in the
// current year is shown without the year, to fit on a card.
export function day(iso, compact = false) {
  const [y, m, d] = String(iso).split("-").map(Number);
  const date = new Date(y, m - 1, d); // local time: no shift across midnight
  if (!y || !m || !d || Number.isNaN(date.getTime())) return String(iso);
  return compact && y === new Date().getFullYear() ? SHORT_DATE.format(date) : FULL_DATE.format(date);
}

const relative = new Intl.RelativeTimeFormat(lang, { numeric: "always", style: "short" });
const relativeDay = new Intl.RelativeTimeFormat(lang, { numeric: "auto" });

// month writes the month of the archive, given as YYYY-MM: "November 2026".
export function month(ym) {
  const [y, m] = String(ym).split("-").map(Number);
  return y && m ? MONTH.format(new Date(y, m - 1, 1)) : String(ym);
}

// fromToday says how far a day ("2026-12-01") is from today: "tomorrow",
// "in 19 days", "3 days ago".
export function fromToday(iso) {
  const [y, m, d] = String(iso).split("-").map(Number);
  if (!y || !m || !d) return "";
  const now = new Date();
  const days = Math.round((new Date(y, m - 1, d) - new Date(now.getFullYear(), now.getMonth(), now.getDate())) / 86400000);
  return relativeDay.format(days, "day");
}
// size writes a number of bytes the way kard does: 812 B, 34 KB, 1.2 MB.
const DECIMAL = new Intl.NumberFormat(LOCALE, { maximumFractionDigits: 1, minimumFractionDigits: 1 });
export function size(n) {
  if (n >= 1 << 20) return `${DECIMAL.format(n / (1 << 20))} MB`;
  if (n >= 1 << 10) return `${Math.round(n / 1024)} KB`;
  return `${n} B`;
}

// lasting says for how long something has been so, from the moment it
// began: "since today", "for 3 days", "for 4 months", "for 2 years". Days
// up to 59, then months, then years, so the number stays small however
// long a card lies.
export function lasting(date) {
  // Days of the calendar, not spans of 24 hours: what began last night
  // began yesterday.
  const then = new Date(date), now = new Date();
  const days = Math.round((new Date(now.getFullYear(), now.getMonth(), now.getDate()) - new Date(then.getFullYear(), then.getMonth(), then.getDate())) / 86400000);
  if (!(days >= 0)) return "";
  if (days === 0) return t.lastingToday;
  if (days === 1) return t.lastingYesterday;
  if (days < 60) return t.lastingDays(days);
  const months = Math.round(days / 30);
  return months < 24 ? t.lastingMonths(months) : t.lastingYears(Math.round(days / 365));
}

// moment writes a point in time as a day, for a title: "27 Nov 2026".
export const moment = (date) => new Date(date).toLocaleDateString(LOCALE, { day: "numeric", month: "short", year: "numeric" });

export function ago(date) {
  const seconds = (new Date(date).getTime() - Date.now()) / 1000;
  for (const [unit, size] of [["year", 31536000], ["month", 2592000], ["day", 86400], ["hour", 3600], ["minute", 60]]) {
    if (Math.abs(seconds) >= size) return relative.format(Math.round(seconds / size), unit);
  }
  return relative.format(Math.round(seconds / 60), "minute");
}
