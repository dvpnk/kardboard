// Package server is the local web server behind `kard ui`. It shows the boards
// as they are on disk and changes cards through the same actions as the
// command line.
package server

import (
	"context"
	"crypto/sha1"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dvpnk/kardboard/internal/board"
	"github.com/dvpnk/kardboard/internal/gitlog"
	"github.com/dvpnk/kardboard/internal/gitsync"
	"github.com/dvpnk/kardboard/internal/people"
	"github.com/dvpnk/kardboard/internal/registry"
	"github.com/dvpnk/kardboard/internal/userconfig"
)

//go:embed web
var webFS embed.FS

const (
	// rescanEvery is how often the directories under `scan` are searched
	// again for new boards. Searching walks whole directory trees, so it
	// runs far less often than the check for changed cards.
	rescanEvery = 30 * time.Second
	// DefaultPoll is how often the known boards are checked for changes.
	DefaultPoll = time.Second
	// fetchEvery is how often boards with sync: push ask their remote what
	// is new.
	fetchEvery = time.Minute
	// fetchPause is how long an answer of the remotes stays good enough
	// when a page asks to look again: coming back to the window several
	// times in a row asks the remotes once.
	fetchPause = 10 * time.Second
	// authorsFor is how long the authors read from a board's history are
	// kept before Git is asked again.
	authorsFor = 30 * time.Second
)

// Server serves the boards known on this machine.
type Server struct {
	// Version is the version of kard, as the page shows it.
	Version string

	// here is the board of the directory kard was started in, or "".
	here string

	mu      sync.Mutex
	entries []registry.Entry
	scanned time.Time
	cfgMod  time.Time

	subMu sync.Mutex
	subs  map[chan struct{}]struct{}

	// writeMu lets one change happen at a time. Fetching holds it too, so
	// Git never runs twice in one repository.
	writeMu sync.Mutex

	// unreachable holds, per board directory, why the last fetch failed.
	remoteMu    sync.Mutex
	unreachable map[string]string

	// fetchMu lets one round of asking the remotes run at a time. fetched
	// is when the last one ended.
	fetchMu sync.Mutex
	fetched time.Time

	// ages holds, per board directory, when each card came to its column,
	// see arrivals.
	ageMu sync.Mutex
	ages  map[string]cardAges

	// authors holds, per board directory, who committed to it, see
	// authorsFor.
	authorsMu sync.Mutex
	authors   map[string]authorsEntry
}

type authorsEntry struct {
	at   time.Time
	list []people.Person
}

// authorsOf returns who committed to the board in dir, read again from
// Git when the last reading is old.
func (s *Server) authorsOf(ctx context.Context, dir string) []people.Person {
	s.authorsMu.Lock()
	e, ok := s.authors[dir]
	s.authorsMu.Unlock()
	if ok && time.Since(e.at) < authorsFor {
		return e.list
	}
	list := people.Authors(ctx, dir)
	s.authorsMu.Lock()
	s.authors[dir] = authorsEntry{at: time.Now(), list: list}
	s.authorsMu.Unlock()
	return list
}

// knownPeople returns the people of a board, see people.Known.
func (s *Server) knownPeople(ctx context.Context, b *board.Board) []people.Person {
	return people.With(b, s.authorsOf(ctx, b.Root))
}

// New creates a server. here, if not empty, is a board directory that is
// shown even if the user never added it.
func New(here string) *Server {
	return &Server{here: here, subs: map[chan struct{}]struct{}{}, unreachable: map[string]string{}, authors: map[string]authorsEntry{}}
}

// known returns the board directories, searching the scan directories again
// if the last search is old, the settings changed, or force is set.
func (s *Server) known(force bool) []registry.Entry {
	s.mu.Lock()
	defer s.mu.Unlock()

	var mod time.Time
	if path, err := userconfig.Path(); err == nil {
		if info, err := os.Stat(path); err == nil {
			mod = info.ModTime()
		}
	}
	if force || s.entries == nil || time.Since(s.scanned) > rescanEvery || !mod.Equal(s.cfgMod) {
		cfg, err := userconfig.Load()
		if err != nil {
			cfg = &userconfig.Config{} // a broken settings file must not take the boards down
		}
		s.entries = registry.Entries(cfg, s.here)
		if s.entries == nil {
			s.entries = []registry.Entry{}
		}
		s.scanned, s.cfgMod = time.Now(), mod
	}
	return s.entries
}

// ── JSON ────────────────────────────────────────────────────────────────────

type stateJSON struct {
	// Version is the version of kard that serves the page.
	Version string `json:"version,omitempty"`
	// Hidden lists the ids of boards the settings hide by default.
	Hidden []string    `json:"hidden"`
	Boards []boardJSON `json:"boards"`
}

type boardJSON struct {
	// Key identifies the board in this response even if it has no usable id.
	Key  string `json:"key"`
	ID   string `json:"id"`
	Name string `json:"name"`
	// Color is the board's own colour from board.yaml, if it has one.
	Color  string `json:"color,omitempty"`
	Root   string `json:"root"`
	Source string `json:"source"`
	// Error says why the board cannot be shown. Columns and cards are
	// empty then.
	Error string `json:"error,omitempty"`
	Sync  string `json:"sync,omitempty"`
	// Writable says whether cards can be changed here. A board that wants
	// Git commits but is not in a repository cannot; Git.Error says why.
	Writable bool `json:"writable"`
	// Git is set for boards with sync: commit or push.
	Git *gitJSON `json:"git,omitempty"`
	// Branch is set when a board with sync: none is seen on a branch other
	// than its repository's main one: what it shows is that branch's state.
	Branch *gitsync.Branch `json:"branch,omitempty"`
	// User is who the user is on this board, or nil if kard does not know.
	// UserError then says why.
	User      *people.Identity `json:"user"`
	UserError string           `json:"userError,omitempty"`
	// Me lists every name that means the user on this board: their own and
	// the addresses the .mailmap joins with it.
	Me []string `json:"me"`
	// People are the people the board knows, for choosing whom to assign.
	People []people.Person `json:"people"`
	// Agents are the names under agents in board.yaml.
	Agents   []string        `json:"agents"`
	Columns  []columnJSON    `json:"columns"`
	Fields   []fieldJSON     `json:"fields"`
	Cards    []stateCard     `json:"cards"`
	Problems []board.Problem `json:"problems"`
	Errors   int             `json:"errors"`
	Warnings int             `json:"warnings"`
}

// gitJSON says how a board's repository stands against its remote.
type gitJSON struct {
	gitsync.Status
	// Unreachable is true if the last attempt to ask the remote failed.
	// Ahead and Behind are then as old as the last attempt that worked.
	Unreachable bool `json:"unreachable,omitempty"`
	// Error says why the board's sync mode cannot work here.
	Error string `json:"error,omitempty"`
}

type columnJSON struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Doing bool   `json:"doing,omitempty"`
	Done  bool   `json:"done,omitempty"`
	Limit int    `json:"limit,omitempty"`
}

type fieldJSON struct {
	Name   string   `json:"name"`
	Title  string   `json:"title"`
	Type   string   `json:"type"`
	Values []string `json:"values,omitempty"`
	// Warn and Alert are the values the board says need attention.
	Warn  []string `json:"warn,omitempty"`
	Alert []string `json:"alert,omitempty"`
}

// stateCard is a card together with its state, which is never stored but
// follows from the card, its column and its activity (see board.State).
type stateCard struct {
	*board.Card
	// State is queued, waiting or empty.
	State string `json:"state,omitempty"`
	// WaitingFor names whom an open question is for.
	WaitingFor []string `json:"waiting_for,omitempty"`
	// Since is when the card came to the column it is in, as the commits
	// say, in RFC 3339. Left out where they do not say.
	Since string `json:"since,omitempty"`
}

func withState(b *board.Board, c *board.Card) stateCard {
	st := b.State(c)
	return stateCard{Card: c, State: st.State, WaitingFor: st.WaitingFor}
}

// since adds to a card when it came to its column, if the commits say so
// for the column it is in now. A card moved without a commit has no such
// day yet.
func since(c stateCard, arrivals map[string]gitlog.Arrival) stateCard {
	if a, ok := arrivals[c.ID]; ok && a.Column == c.Column {
		c.Since = a.When.UTC().Format(time.RFC3339)
	}
	return c
}

// arrivals returns when each card of a board came to its column. Reading
// that takes the whole history, so the answer is kept until the repository
// has a new commit.
func (s *Server) arrivals(ctx context.Context, b *board.Board) map[string]gitlog.Arrival {
	head := gitlog.Head(ctx, b.Root)
	if head == "" {
		return nil
	}
	s.ageMu.Lock()
	defer s.ageMu.Unlock()
	if kept, ok := s.ages[b.Root]; ok && kept.head == head {
		return kept.arrivals
	}
	columns := make([]string, len(b.Config.Columns))
	for i, c := range b.Config.Columns {
		columns[i] = c.ID
	}
	arrivals := gitlog.Arrivals(ctx, b.Root, columns)
	if s.ages == nil {
		s.ages = map[string]cardAges{}
	}
	s.ages[b.Root] = cardAges{head: head, arrivals: arrivals}
	return arrivals
}

// cardAges is what arrivals keeps for one board.
type cardAges struct {
	head     string
	arrivals map[string]gitlog.Arrival
}

// cardJSON is one card as the panel shows it, like kard show --json.
type cardJSON struct {
	Board string `json:"board"`
	stateCard
	Body string `json:"body"`
	// Activity is what was said about the card, oldest first.
	Activity []board.Entry `json:"activity"`
	// Files are the files attached to the card.
	Files []board.File `json:"files"`
	// Archived is the month a card in the archive was archived in, as
	// YYYY-MM. Such a card is off the board and cannot be changed.
	Archived string `json:"archived,omitempty"`
}

// archivedJSON is a card in the archive as the list of the archive shows
// it, like kard list --archived --json.
type archivedJSON struct {
	board.Archived
	Title string `json:"title"`
}

func (s *Server) describe(ctx context.Context, l *registry.Loaded) boardJSON {
	out := boardJSON{
		Key:      l.Root,
		Name:     filepath.Base(l.Root),
		Root:     userconfig.Abbrev(l.Root),
		Source:   string(l.Source),
		Columns:  []columnJSON{},
		Fields:   []fieldJSON{},
		Cards:    []stateCard{},
		Problems: []board.Problem{},
		Me:       []string{},
		People:   []people.Person{},
		Agents:   []string{},
	}
	if id, err := people.Me(l.Root); err != nil {
		out.UserError = err.Error()
	} else {
		out.User = &id
	}
	if l.Board == nil {
		out.Error = l.Err
		return out
	}
	b := l.Board
	if b.Config == nil {
		var msgs []string
		for _, p := range b.BoardProblems() {
			msgs = append(msgs, p.Message)
		}
		out.Error = "board.yaml: " + strings.Join(msgs, "; ")
		return out
	}
	out.ID, out.Sync = b.Config.ID, b.Config.Sync
	out.Writable = true
	if b.Config.Sync != gitsync.ModeNone {
		st, err := gitsync.ReadStatus(ctx, b)
		out.Git = &gitJSON{Status: st}
		if err != nil {
			out.Git.Error, out.Writable = err.Error(), false
		}
		s.remoteMu.Lock()
		out.Git.Unreachable = s.unreachable[b.Root] != ""
		s.remoteMu.Unlock()
	}
	out.Branch = gitsync.SideBranch(ctx, b)
	if b.Config.Name != "" {
		out.Name = b.Config.Name
	} else {
		out.Name = b.Config.ID
	}
	out.Color = b.Config.Color
	if l.Err != "" {
		out.Error = l.Err
		return out
	}
	for _, c := range b.Config.Columns {
		out.Columns = append(out.Columns, columnJSON{ID: c.ID, Title: c.Label(), Doing: c.Doing, Done: c.Done, Limit: c.Limit})
	}
	for _, f := range b.Config.AllFields() {
		out.Fields = append(out.Fields, fieldJSON{Name: f.Name, Title: f.Label(), Type: string(f.Type), Values: f.Values, Warn: f.Warn, Alert: f.Alert})
	}
	arrivals := s.arrivals(ctx, b)
	b.Sort(gitlog.Arrived(arrivals, b.Cards))
	for _, c := range b.Cards {
		out.Cards = append(out.Cards, since(withState(b, c), arrivals))
	}
	out.Agents = append(out.Agents, b.Config.Agents...)
	out.People = s.knownPeople(ctx, b)
	if out.User != nil {
		out.Me = b.Aliases(out.User.Name)
	}
	tracked := people.TrackedProject(ctx, b)
	out.Problems = append(out.Problems, b.BoardProblems()...)
	out.Problems = append(out.Problems, tracked...)
	for _, p := range append(b.Problems(), tracked...) {
		if p.Severity == board.SeverityError {
			out.Errors++
		} else {
			out.Warnings++
		}
	}
	return out
}

// ── Handlers ────────────────────────────────────────────────────────────────

// Handler returns the HTTP handler: the API under /api/ and the web UI
// everywhere else.
func (s *Server) Handler() http.Handler {
	web, err := fs.Sub(webFS, "web")
	if err != nil {
		panic(err) // the directory is embedded at build time
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/state", s.handleState)
	mux.HandleFunc("GET /api/card", s.handleCard)
	mux.HandleFunc("GET /api/history", s.handleHistory)
	mux.HandleFunc("GET /api/archive", s.handleArchive)
	mux.HandleFunc("GET /api/file", s.handleFile)
	mux.HandleFunc("GET /api/events", s.handleEvents)
	mux.HandleFunc("POST /api/action", s.handleAction)
	mux.HandleFunc("POST /api/attach", s.handleAttach)
	mux.HandleFunc("POST /api/sync", s.handleSync)
	mux.HandleFunc("POST /api/fetch", s.handleFetch)
	mux.Handle("GET /", typed(http.FileServerFS(web)))
	return guard(mux)
}

// pageTypes are the content types of the page's own files. Go's file
// server would ask the system for them, and on Windows that is the
// registry: if another program has registered .mjs or .js as text/plain
// there, the browser refuses the scripts, since the page says nosniff,
// and the page stays empty. So kard names them itself. The registry is
// neither read for them nor changed.
var pageTypes = map[string]string{
	".html":  "text/html; charset=utf-8",
	".js":    "text/javascript; charset=utf-8",
	".mjs":   "text/javascript; charset=utf-8",
	".css":   "text/css; charset=utf-8",
	".svg":   "image/svg+xml",
	".png":   "image/png",
	".woff2": "font/woff2",
	".md":    "text/plain; charset=utf-8",
	".txt":   "text/plain; charset=utf-8",
}

// typed gives every file of the page its type from pageTypes before h
// serves it. "/" is index.html.
func typed(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := r.URL.Path
		if strings.HasSuffix(name, "/") {
			name += "index.html"
		}
		if t, ok := pageTypes[path.Ext(name)]; ok {
			w.Header().Set("Content-Type", t)
		}
		h.ServeHTTP(w, r)
	})
}

// ActionHeader must be present on every changing request, see guard.
const ActionHeader = "X-Kardboard"

func isLoopback(host string) bool {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	switch strings.Trim(host, "[]") {
	case "127.0.0.1", "localhost", "::1":
		return true
	}
	return false
}

// guard keeps other websites away from the boards. The server listens on
// the loopback interface only, but every page in the user's browser can
// still send requests to it, so three things are checked.
//
// Reading: the request must name the loopback host. That stops a page that
// reaches the port under a made-up host name (DNS rebinding).
//
// Changing: the request must also come from kardboard's own page (same
// origin) and carry a header that browsers only let a page send to its own
// origin. A form or script on another site can do neither.
func guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isLoopback(r.Host) {
			http.Error(w, "kardboard answers only on localhost", http.StatusForbidden)
			return
		}
		switch r.Method {
		case http.MethodGet, http.MethodHead:
		case http.MethodPost:
			origin := r.Header.Get("Origin")
			if origin != "http://"+r.Host || r.Header.Get(ActionHeader) != "1" ||
				!strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
				http.Error(w, "changes are only accepted from kardboard's own page", http.StatusForbidden)
				return
			}
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	state := stateJSON{Version: s.Version, Hidden: []string{}, Boards: []boardJSON{}}
	if cfg, err := userconfig.Load(); err == nil && cfg.Hidden != nil {
		state.Hidden = cfg.Hidden
	}
	for _, l := range registry.Load(s.known(r.URL.Query().Has("rescan"))) {
		state.Boards = append(state.Boards, s.describe(r.Context(), l))
	}
	writeJSON(w, state)
}

// handleCard returns one card, like kard show --json: a card on the board,
// or else one in the archive.
func (s *Server) handleCard(w http.ResponseWriter, r *http.Request) {
	boardID, cardID := r.URL.Query().Get("board"), r.URL.Query().Get("id")
	l, ok := registry.Find(registry.Load(s.known(false)), boardID)
	if !ok || l.Board == nil {
		http.Error(w, fmt.Sprintf("no board %q", boardID), http.StatusNotFound)
		return
	}
	var out cardJSON
	if c, ok := l.Board.Card(cardID); ok {
		out = cardJSON{Board: boardID, stateCard: since(withState(l.Board, c), s.arrivals(r.Context(), l.Board)), Body: c.Body,
			Activity: l.Board.Activity(c.ID), Files: l.Board.Files(c.ID)}
	} else if a, ok := l.Board.Archived(cardID); ok {
		c, entries, files, err := l.Board.ReadArchived(a.ID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		out = cardJSON{Board: boardID, stateCard: stateCard{Card: c}, Body: c.Body,
			Activity: entries, Files: files, Archived: a.Month}
	} else {
		http.Error(w, fmt.Sprintf("no card %q on board %s", cardID, boardID), http.StatusNotFound)
		return
	}
	if out.Activity == nil {
		out.Activity = []board.Entry{}
	}
	if out.Files == nil {
		out.Files = []board.File{}
	}
	writeJSON(w, out)
}

// filesOf returns the files of a card on the board, or else of one in the
// archive, and the card's id.
func filesOf(b *board.Board, id string) ([]board.File, string, bool) {
	if c, ok := b.Card(id); ok {
		return b.Files(c.ID), c.ID, true
	}
	if a, ok := b.Archived(id); ok {
		if _, _, files, err := b.ReadArchived(a.ID); err == nil {
			return files, a.ID, true
		}
	}
	return nil, "", false
}

// handleFile serves one file of a card, on the board or in the archive.
// Only a name that kard lists among the card's files is served, so no path
// can lead elsewhere. What the file holds is the board's, not the page's:
// it is shown in a sandbox where no script runs.
func (s *Server) handleFile(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	l, ok := registry.Find(registry.Load(s.known(false)), q.Get("board"))
	if !ok || l.Board == nil {
		http.Error(w, fmt.Sprintf("no board %q", q.Get("board")), http.StatusNotFound)
		return
	}
	files, id, ok := filesOf(l.Board, q.Get("card"))
	if !ok {
		http.Error(w, fmt.Sprintf("no card %q on board %s", q.Get("card"), q.Get("board")), http.StatusNotFound)
		return
	}
	i := slices.IndexFunc(files, func(f board.File) bool { return f.Name == q.Get("name") })
	if i < 0 {
		http.Error(w, fmt.Sprintf("card %s has no file %q", id, q.Get("name")), http.StatusNotFound)
		return
	}
	f := files[i]
	path := filepath.Join(l.Board.Root, filepath.FromSlash(f.Path))
	// A link put there since the board was read is not followed.
	if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() {
		http.Error(w, fmt.Sprintf("card %s has no file %q", id, f.Name), http.StatusNotFound)
		return
	}
	file, err := os.Open(path)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	h := w.Header()
	h.Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; style-src 'unsafe-inline'; sandbox")
	h.Set("Content-Disposition", "inline; filename*=UTF-8''"+url.PathEscape(f.Name))
	http.ServeContent(w, r, f.Name, info.ModTime(), file)
}

// handleHistory returns the Git history of a board, or of one of its cards.
// A board outside a Git repository has none; the answer then says so.
func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	l, ok := registry.Find(registry.Load(s.known(false)), q.Get("board"))
	if !ok {
		http.Error(w, fmt.Sprintf("no board %q", q.Get("board")), http.StatusNotFound)
		return
	}
	limit := 60
	if n, err := strconv.Atoi(q.Get("limit")); err == nil {
		limit = min(max(n, 1), 200)
	}
	cardPath := ""
	if id := q.Get("card"); id != "" {
		// A card in the archive has its history too: it is followed back
		// from where it lies now.
		if c, ok := l.Board.Card(id); ok {
			cardPath = c.Path
		} else if c, _, _, err := l.Board.ReadArchived(id); err == nil {
			cardPath = c.Path
		} else {
			http.Error(w, fmt.Sprintf("no card %q on board %s", id, q.Get("board")), http.StatusNotFound)
			return
		}
	}
	columns := make([]string, len(l.Board.Config.Columns))
	for i, c := range l.Board.Config.Columns {
		columns[i] = c.ID
	}
	writeJSON(w, gitlog.Read(r.Context(), l.Board.Root, columns, cardPath, limit))
}

// handleArchive lists the cards in the archive of a board, the newest month
// first, like kard list --archived.
func (s *Server) handleArchive(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("board")
	l, ok := registry.Find(registry.Load(s.known(false)), id)
	if !ok || l.Board == nil || l.Board.Config == nil {
		http.Error(w, fmt.Sprintf("no board %q", id), http.StatusNotFound)
		return
	}
	out := struct {
		Board string         `json:"board"`
		Cards []archivedJSON `json:"cards"`
	}{Board: id, Cards: []archivedJSON{}}
	for _, a := range l.Board.ArchivedCards() {
		row := archivedJSON{Archived: a, Title: a.ID}
		if c, _, _, err := l.Board.ReadArchived(a.ID); err == nil {
			row.Title = c.Title
		}
		out.Cards = append(out.Cards, row)
	}
	writeJSON(w, out)
}

// ── Changing ────────────────────────────────────────────────────────────────

// actionRequest names one action on one card. The actions are those of the
// command line and do the same.
type actionRequest struct {
	Board string `json:"board"`
	Card  string `json:"card"`
	// Action is new, move, take, done, assign, unassign, set, comment,
	// ask, detach, archive or restore.
	Action string `json:"action"`
	// Title is the title of a card made with new. Card is then the file
	// name, empty to derive it from the title, like --id.
	Title string `json:"title"`
	// Cards are more cards for archive. Without Card and Cards, archive
	// takes every finished card, like kard archive.
	Cards []string `json:"cards"`
	// Column is the target of move, the column of new and of restore if
	// set; for new, empty means the first column.
	Column string `json:"column"`
	// Place puts the card at a place in its column, like kard move
	// --before; mostly with move and take.
	Place *board.Place `json:"place"`
	// People are the names for assign and unassign.
	People []string `json:"people"`
	// Add makes take and assign keep the people already on the card.
	Add bool `json:"add"`
	// Set holds "field=value" for set and new.
	Set []string `json:"set"`
	// Text is a new title and text for set, Base the card's sum when it
	// was read: if the file changed since, nothing is saved.
	Text *board.Text `json:"text"`
	Base string      `json:"base"`
	// Message is the text of a comment or a question.
	Message string `json:"message"`
	// To names whom a question is for, looked up as for assign.
	To []string `json:"to"`
	// Files names the files to detach.
	Files []string `json:"files"`
	// Force overrides the rules that protect other people's cards and
	// required fields, like --force.
	Force bool `json:"force"`
}

type actionError struct {
	Error string `json:"error"`
	// Refused is true if a rule of the board forbids the action and Force
	// would do it anyway.
	Refused bool `json:"refused,omitempty"`
	// Candidates are the people a name fits when it fits more than one.
	Candidates []people.Person `json:"candidates,omitempty"`
}

func fail(w http.ResponseWriter, status int, err error, refused bool) {
	out := actionError{Error: err.Error(), Refused: refused}
	var ambiguous *people.AmbiguousError
	if errors.As(err, &ambiguous) {
		out.Candidates = ambiguous.Candidates
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(out)
}

// prepare reads the board afresh, so a change sees the files as they are
// now. With sync: push it also pulls, so the change is built from what the
// others have done meanwhile. It answers the request itself if it fails.
func (s *Server) prepare(w http.ResponseWriter, r *http.Request, id string) (*board.Board, bool) {
	l, ok := registry.Find(registry.Load(s.known(false)), id)
	if !ok {
		fail(w, http.StatusNotFound, fmt.Errorf("no board %q", id), false)
		return nil, false
	}
	b, err := gitsync.Prepare(r.Context(), l.Board)
	if err != nil {
		s.broadcast() // pulling may have changed files even though it failed later
		fail(w, http.StatusBadRequest, err, false)
		return nil, false
	}
	return b, true
}

func (s *Server) handleAction(w http.ResponseWriter, r *http.Request) {
	var req actionRequest
	// A card's text may be long; a megabyte is far more than any card.
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		fail(w, http.StatusBadRequest, fmt.Errorf("cannot read the request: %w", err), false)
		return
	}

	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	b, ok := s.prepare(w, r, req.Board)
	if !ok {
		return
	}
	ctx := r.Context()
	me, userErr := people.Me(b.Root)
	user := me.Name

	switch req.Action {
	case "new":
		set, err := people.ResolveSet(b.Config, req.Set, s.knownPeople(ctx, b))
		if err != nil {
			fail(w, http.StatusBadRequest, err, false)
			return
		}
		opt := board.NewOptions{ID: req.Card, Column: req.Column, Set: set, Today: time.Now().Format("2006-01-02"), Force: req.Force}
		c, done, err := gitsync.New(ctx, b, req.Title, opt)
		if c != nil {
			s.answer(w, newResult{Card: c, Outcome: done, Warning: warning(err)})
			return
		}
		s.refuse(w, err, userErr)
		return
	case "comment", "ask":
		if userErr != nil {
			fail(w, http.StatusBadRequest, fmt.Errorf("kard must know who writes: %w", userErr), false)
			return
		}
		e := board.Entry{Kind: board.KindComment, Text: req.Message, Author: user, Time: time.Now()}
		if req.Action == "ask" {
			e.Kind = board.KindQuestion
			names, err := people.ResolveAll(req.To, s.knownPeople(ctx, b))
			if err != nil {
				fail(w, http.StatusBadRequest, err, false)
				return
			}
			for _, n := range names {
				if !b.HasPerson(e.To, n) {
					e.To = append(e.To, n)
				}
			}
		} else if len(req.To) > 0 {
			fail(w, http.StatusBadRequest, errors.New("only a question is for someone"), false)
			return
		}
		res, err := gitsync.AddEntry(ctx, b, req.Card, e)
		if res != nil {
			s.answer(w, entryResult{EntryResult: res, Warning: warning(err)})
			return
		}
		s.refuse(w, err, userErr)
		return
	case "detach":
		res, err := gitsync.Detach(ctx, b, req.Card, req.Files, board.DetachOptions{User: user, Force: req.Force})
		if res != nil {
			s.answer(w, filesResult{FilesResult: res, Warning: warning(err)})
			return
		}
		s.refuse(w, err, userErr)
		return
	case "archive", "restore":
		var res *gitsync.ArchiveOutcome
		var err error
		if req.Action == "archive" {
			var ids []string
			if req.Card != "" {
				ids = append(ids, req.Card)
			}
			ids = append(ids, req.Cards...)
			res, err = gitsync.Archive(ctx, b, ids, time.Now().Format("2006-01"))
		} else {
			res, err = gitsync.Restore(ctx, b, req.Card, req.Column)
		}
		if res != nil {
			if res.Cards == nil {
				res.Cards = []board.ArchiveResult{}
			}
			s.answer(w, archiveResult{ArchiveOutcome: res, Warning: warning(err)})
			return
		}
		s.refuse(w, err, userErr)
		return
	}

	var ch board.Change
	var err error
	switch req.Action {
	case "move":
		if req.Column == "" && req.Place == nil {
			err = errors.New("move needs a column or a place")
		}
		ch = board.Change{Column: req.Column}
	case "take":
		if userErr != nil {
			err = userErr
		} else {
			ch = b.TakeChange(req.Card, user, req.Add)
		}
	case "done":
		ch, err = b.DoneChange()
	case "assign":
		var names []string
		if names, err = people.ResolveAll(req.People, s.knownPeople(ctx, b)); err == nil {
			ch, err = b.AssignChange(req.Card, names, req.Add)
		}
	case "unassign":
		var names []string
		if names, err = people.ResolveAll(req.People, s.knownPeople(ctx, b)); err == nil {
			ch = b.UnassignChange(req.Card, names)
		}
	case "set":
		if len(req.Set) == 0 && req.Text == nil {
			err = errors.New("set needs at least one field=value or a text")
		}
		set := req.Set
		if err == nil {
			set, err = people.ResolveSet(b.Config, req.Set, s.knownPeople(ctx, b))
		}
		ch = board.Change{Set: set, Text: req.Text, Base: req.Base}
	default:
		err = fmt.Errorf("unknown action %q", req.Action)
	}
	if err != nil {
		fail(w, http.StatusBadRequest, err, false)
		return
	}
	ch.User, ch.Force = user, req.Force
	ch.Place = req.Place

	res, err := gitsync.Change(ctx, b, req.Card, ch)
	if res != nil {
		s.answer(w, actionResult{Result: res, Warning: warning(err)})
		return
	}
	s.refuse(w, err, userErr)
}

// warning is what the answer to an action that happened says about err: a
// change that is committed but could not be pushed.
func warning(err error) string {
	if err != nil {
		return err.Error()
	}
	return ""
}

// answer tells the page that the action happened, and the other open pages
// that something changed.
func (s *Server) answer(w http.ResponseWriter, out any) {
	s.broadcast()
	writeJSON(w, out)
}

// refuse says why an action did not happen. userErr is why kard does not
// know the user, if it does not.
func (s *Server) refuse(w http.ResponseWriter, err, userErr error) {
	var refused *board.RefusedError
	var conflict *gitsync.ConflictError
	var stale *board.StaleError
	switch {
	case errors.As(err, &conflict):
		s.broadcast() // the card is now where the others put it
		fail(w, http.StatusConflict, err, false)
	case errors.As(err, &refused):
		fail(w, http.StatusConflict, err, true)
	case errors.As(err, &stale):
		// Not to be forced: it would overwrite what someone else wrote.
		fail(w, http.StatusConflict, err, false)
	case errors.Is(err, board.ErrNeedUser):
		if userErr == nil {
			userErr = err
		}
		fail(w, http.StatusBadRequest, fmt.Errorf("the card is assigned to someone, so kard must know who you are: %w", userErr), false)
	default:
		fail(w, http.StatusBadRequest, err, false)
	}
}

// actionResult is the answer to an action that happened.
type actionResult struct {
	*gitsync.Result
	// Warning is set if the change is committed but could not be pushed.
	Warning string `json:"warning,omitempty"`
}

// newResult is the answer to a card that was made, as by kard new.
type newResult struct {
	Card *board.Card `json:"card"`
	gitsync.Outcome
	Warning string `json:"warning,omitempty"`
}

// entryResult is the answer to a comment or a question that was written.
type entryResult struct {
	*gitsync.EntryResult
	Warning string `json:"warning,omitempty"`
}

// filesResult is the answer to files that were attached or detached.
type filesResult struct {
	*gitsync.FilesResult
	Warning string `json:"warning,omitempty"`
}

// archiveResult is the answer to cards that were archived or restored.
type archiveResult struct {
	*gitsync.ArchiveOutcome
	Warning string `json:"warning,omitempty"`
}

// maxUpload is how large a request to attach files may be. Files are sent
// as base64 inside JSON, which is a third larger than the files. A file over
// board.MaxFileSize needs force anyway.
const maxUpload = 64 << 20

// attachRequest carries files to attach to a card, like kard attach.
type attachRequest struct {
	Board string `json:"board"`
	Card  string `json:"card"`
	Files []struct {
		Name string `json:"name"`
		// Data is the content, as base64 in the JSON.
		Data []byte `json:"data"`
	} `json:"files"`
	// Force attaches a file over 5 MB, like --force.
	Force bool `json:"force"`
}

// handleAttach attaches uploaded files to a card. They are written to a
// directory of their own under their names and handed to the same function
// as kard attach, which checks the names and copies them to the card.
func (s *Server) handleAttach(w http.ResponseWriter, r *http.Request) {
	var req attachRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxUpload))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		fail(w, http.StatusBadRequest, fmt.Errorf("cannot read the request (at most %s at once): %w", board.FormatSize(maxUpload*3/4), err), false)
		return
	}
	if len(req.Files) == 0 {
		fail(w, http.StatusBadRequest, errors.New("no file named"), false)
		return
	}
	tmp, err := os.MkdirTemp("", "kard-attach-")
	if err != nil {
		fail(w, http.StatusInternalServerError, err, false)
		return
	}
	defer os.RemoveAll(tmp)
	var sources []string
	for i, f := range req.Files {
		// The name becomes the file's name on the card. It must not lead
		// out of its directory; everything else kard attach checks.
		if f.Name == "" || f.Name == "." || f.Name == ".." || strings.ContainsAny(f.Name, `/\`) || filepath.Base(f.Name) != f.Name {
			fail(w, http.StatusBadRequest, fmt.Errorf("%q is not a plain file name", f.Name), false)
			return
		}
		dir := filepath.Join(tmp, strconv.Itoa(i))
		if err := os.Mkdir(dir, 0o700); err != nil {
			fail(w, http.StatusInternalServerError, err, false)
			return
		}
		path := filepath.Join(dir, f.Name)
		if err := os.WriteFile(path, f.Data, 0o600); err != nil {
			fail(w, http.StatusBadRequest, fmt.Errorf("cannot take %q: %w", f.Name, err), false)
			return
		}
		sources = append(sources, path)
	}

	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	b, ok := s.prepare(w, r, req.Board)
	if !ok {
		return
	}
	res, err := gitsync.Attach(r.Context(), b, req.Card, sources, board.AttachOptions{Force: req.Force})
	if res != nil {
		s.answer(w, filesResult{FilesResult: res, Warning: warning(err)})
		return
	}
	s.refuse(w, err, nil)
}

// handleSync pulls and pushes one board with sync: push, like `kard sync`.
func (s *Server) handleSync(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Board string `json:"board"`
	}
	// A card's text may be long; a megabyte is far more than any card.
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		fail(w, http.StatusBadRequest, fmt.Errorf("cannot read the request: %w", err), false)
		return
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	l, ok := registry.Find(registry.Load(s.known(false)), req.Board)
	if !ok {
		fail(w, http.StatusNotFound, fmt.Errorf("no board %q", req.Board), false)
		return
	}
	res, err := gitsync.Sync(r.Context(), l.Board)
	s.setReachable(l.Board.Root, nil)
	s.broadcast()
	if err != nil {
		fail(w, http.StatusBadRequest, err, false)
		return
	}
	writeJSON(w, res)
}

func (s *Server) setReachable(root string, err error) {
	s.remoteMu.Lock()
	defer s.remoteMu.Unlock()
	if err != nil {
		s.unreachable[root] = err.Error()
	} else {
		delete(s.unreachable, root)
	}
}

// handleFetch asks the remotes now instead of at the next minute. The page
// sends this when the user comes back to it, so what others did meanwhile
// shows at once. It changes no card; an answer that is a few seconds old is
// taken as it is.
func (s *Server) handleFetch(w http.ResponseWriter, r *http.Request) {
	s.fetchMu.Lock()
	fresh := time.Since(s.fetched) < fetchPause
	s.fetchMu.Unlock()
	if !fresh {
		s.fetchAll(r.Context())
	}
	w.WriteHeader(http.StatusNoContent)
}

// fetchAll asks the remote of every board with sync: push what is new and
// tells the open pages if the answer changed anything they show.
func (s *Server) fetchAll(ctx context.Context) {
	s.fetchMu.Lock()
	defer func() {
		s.fetched = time.Now()
		s.fetchMu.Unlock()
	}()
	changed := false
	for _, l := range registry.Load(s.known(false)) {
		if ctx.Err() != nil {
			return
		}
		b := l.Board
		if b == nil || b.Config == nil || b.Config.Sync != gitsync.ModePush || gitsync.Usable(ctx, b) != nil {
			continue
		}
		s.remoteMu.Lock()
		was := s.unreachable[b.Root] != ""
		s.remoteMu.Unlock()
		before, _ := gitsync.ReadStatus(ctx, b)

		s.writeMu.Lock()
		err := gitsync.Fetch(ctx, b)
		s.writeMu.Unlock()
		s.setReachable(b.Root, err)

		after, _ := gitsync.ReadStatus(ctx, b)
		if before.Ahead != after.Ahead || before.Behind != after.Behind || was != (err != nil) {
			changed = true
		}
	}
	if changed {
		s.broadcast()
	}
}

// handleEvents keeps a connection open and sends one event whenever a board
// changed on disk. The page then asks for the state again.
func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming is not supported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	ch := make(chan struct{}, 1)
	s.subMu.Lock()
	s.subs[ch] = struct{}{}
	s.subMu.Unlock()
	defer func() {
		s.subMu.Lock()
		delete(s.subs, ch)
		s.subMu.Unlock()
	}()

	fmt.Fprint(w, ": connected\n\n")
	flusher.Flush()
	keepAlive := time.NewTicker(25 * time.Second)
	defer keepAlive.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ch:
			fmt.Fprint(w, "event: change\ndata: {}\n\n")
		case <-keepAlive.C:
			fmt.Fprint(w, ": still here\n\n")
		}
		flusher.Flush()
	}
}

func (s *Server) broadcast() {
	s.subMu.Lock()
	defer s.subMu.Unlock()
	for ch := range s.subs {
		select {
		case ch <- struct{}{}:
		default: // an event is already waiting for this page
		}
	}
}

// ── Watching ────────────────────────────────────────────────────────────────

// Watch checks the boards for changes until ctx ends and tells the open
// pages about each one. It compares names, sizes and modification times, so
// it needs no support from the operating system and works on every platform.
func (s *Server) Watch(ctx context.Context, every time.Duration) {
	last := s.fingerprint()
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	// Asking the remotes can take a while, so it runs beside the watching.
	go func() {
		fetch := time.NewTicker(fetchEvery)
		defer fetch.Stop()
		for {
			s.fetchAll(ctx)
			select {
			case <-ctx.Done():
				return
			case <-fetch.C:
			}
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if now := s.fingerprint(); now != last {
				last = now
				s.broadcast()
			}
		}
	}
}

// noteDir notes the visible files in dir, not looking deeper.
func noteDir(dir string, note func(string, fs.FileInfo)) {
	files, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, f := range files {
		if f.IsDir() || strings.HasPrefix(f.Name(), ".") {
			continue
		}
		if info, err := f.Info(); err == nil {
			note(filepath.Join(dir, f.Name()), info)
		}
	}
}

// fingerprint sums up what is on disk: which boards are known, and for each
// one its board.yaml, the files of its directories one level down, the
// files of each card in files/<card>/, and which cards are in the archive.
func (s *Server) fingerprint() string {
	h := sha1.New()
	note := func(path string, info fs.FileInfo) {
		fmt.Fprintf(h, "%s\x00%d\x00%d\n", path, info.Size(), info.ModTime().UnixNano())
	}
	if path, err := userconfig.Path(); err == nil {
		if info, err := os.Stat(path); err == nil {
			note(path, info)
		}
	}
	for _, e := range s.known(false) {
		fmt.Fprintf(h, "board %s\n", e.Root)
		top, err := os.ReadDir(e.Root)
		if err != nil {
			continue
		}
		for _, d := range top {
			if strings.HasPrefix(d.Name(), ".") {
				continue
			}
			path := filepath.Join(e.Root, d.Name())
			if !d.IsDir() {
				if info, err := d.Info(); err == nil {
					note(path, info)
				}
				continue
			}
			files, err := os.ReadDir(path)
			if err != nil {
				continue
			}
			for _, f := range files {
				if strings.HasPrefix(f.Name(), ".") {
					continue
				}
				if f.IsDir() {
					switch d.Name() {
					case board.FilesDir:
						// The files of a card lie one level deeper.
						noteDir(filepath.Join(path, f.Name()), note)
					case board.ArchiveDir:
						// An archived card does not change; it comes and
						// goes. Its name in its month is enough.
						cards, _ := os.ReadDir(filepath.Join(path, f.Name()))
						for _, c := range cards {
							fmt.Fprintf(h, "archived %s/%s\n", f.Name(), c.Name())
						}
					}
					continue
				}
				if info, err := f.Info(); err == nil {
					note(filepath.Join(path, f.Name()), info)
				}
			}
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// ── Running ─────────────────────────────────────────────────────────────────

// Run serves on the loopback interface until ctx ends. ready is called with
// the address once the server accepts connections.
func (s *Server) Run(ctx context.Context, port int, ready func(url string)) error {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return fmt.Errorf("cannot listen on port %d (is kard ui already running? try --port): %w", port, err)
	}
	srv := &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go s.Watch(ctx, DefaultPoll)
	go func() {
		<-ctx.Done()
		// Open event streams never finish on their own, so do not wait for them.
		_ = srv.Close()
	}()

	if ready != nil {
		ready(fmt.Sprintf("http://%s/", ln.Addr()))
	}
	if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
