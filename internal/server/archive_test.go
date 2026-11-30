package server

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type archiveList struct {
	Board string
	Cards []struct{ ID, Month, Path, Title string }
}

func readArchive(t *testing.T, s *Server) archiveList {
	t.Helper()
	rec := get(t, s, "/api/archive?board=demo")
	var a archiveList
	if err := json.Unmarshal(rec.Body.Bytes(), &a); err != nil || rec.Code != 200 {
		t.Fatalf("archive: %d %v\n%s", rec.Code, err, rec.Body)
	}
	return a
}

func TestArchive(t *testing.T) {
	settings(t, "user: sly\n")
	root := agentBoard(t, "none")
	s := New(root)
	month := time.Now().Format("2006-01")

	if a := readArchive(t, s); a.Board != "demo" || a.Cards == nil || len(a.Cards) != 0 {
		t.Errorf("empty archive = %+v", a)
	}
	if rec := get(t, s, "/api/archive?board=nope"); rec.Code != http.StatusNotFound {
		t.Errorf("another board: status %d", rec.Code)
	}

	// The finished card has a comment and a picture, which go with it.
	steps := []struct {
		target, body string
		status       int
		want         string
	}{
		{"/api/action", `{"board":"demo","card":"set-up-project","action":"comment","message":"![shot](../files/set-up-project/shot.png)"}`, 200, `"kind":"comment"`},
		{"/api/attach", attachBody("set-up-project", false, "shot.png", "\x89PNG\r\n\x1a\nfake"), 200, `"name":"shot.png"`},
		// only finished cards, and no card twice
		{"/api/action", `{"board":"demo","card":"export-as-pdf","action":"archive"}`, 400, "only finished cards are archived"},
		{"/api/action", `{"board":"demo","card":"set-up-project","cards":["set-up-project"],"action":"archive"}`, 400, "named twice"},
		{"/api/action", `{"board":"demo","card":"set-up-project","action":"archive"}`, 200, `"path":"archive/` + month + `/set-up-project"`},
		// nothing else is finished: archiving everything archives nothing
		{"/api/action", `{"board":"demo","action":"archive"}`, 200, `"cards":[]`},
		// an archived card cannot be changed
		{"/api/action", `{"board":"demo","card":"set-up-project","action":"comment","message":"x"}`, 400, "is in the archive"},
		{"/api/attach", attachBody("set-up-project", false, "more.txt", "x"), 400, "is in the archive"},
	}
	for _, st := range steps {
		rec := postTo(t, s, st.target, st.body, nil)
		if rec.Code != st.status || !strings.Contains(rec.Body.String(), st.want) {
			t.Fatalf("%s %.120s\n  status %d, want %d\n  body %s  want it to contain %s", st.target, st.body, rec.Code, st.status, rec.Body, st.want)
		}
	}
	dir := "archive/" + month + "/set-up-project/"
	for _, rel := range []string{dir + "card.md", dir + "activity.md", dir + "files/shot.png"} {
		if !isFile(root, rel) {
			t.Errorf("%s is missing", rel)
		}
	}

	// The archive lists it, the board does not.
	if a := readArchive(t, s); len(a.Cards) != 1 || a.Cards[0].ID != "set-up-project" || a.Cards[0].Month != month ||
		a.Cards[0].Title != "Set up the project" {
		t.Errorf("archive = %+v", a)
	}
	if _, on := cardStates(t, s)["set-up-project"]; on {
		t.Error("the archived card is still on the board")
	}

	// It can still be read, with its activity and its files.
	rec := get(t, s, "/api/card?board=demo&id=set-up-project")
	var v struct {
		ID, Archived, Column, Body string
		Activity                   []struct{ Text string }
		Files                      []struct{ Name, Path string }
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("%v\n%s", err, rec.Body)
	}
	if v.Archived != month || v.Column != "" || len(v.Activity) != 1 || len(v.Files) != 1 || v.Files[0].Path != dir+"files/shot.png" {
		t.Errorf("archived card = %+v", v)
	}

	// Its files are served from the archive, and only those.
	serve := func(card, name string) *http.Response {
		return get(t, s, "/api/file?board=demo&card="+url.QueryEscape(card)+"&name="+url.QueryEscape(name)).Result()
	}
	if res := serve("set-up-project", "shot.png"); res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/png" ||
		!strings.Contains(res.Header.Get("Content-Security-Policy"), "sandbox") {
		t.Errorf("archived shot.png: status %d, headers %v", res.StatusCode, res.Header)
	}
	writeFile(t, filepath.Join(root, filepath.FromSlash(dir), "files", ".secret"), "x")
	if err := os.Symlink(filepath.Join(root, "board.yaml"), filepath.Join(root, filepath.FromSlash(dir), "files", "link.txt")); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][2]string{
		{"set-up-project", "../card.md"},
		{"set-up-project", "../activity.md"},
		{"set-up-project", "card.md"},
		{"set-up-project", ".secret"},
		{"set-up-project", "link.txt"},
		{"archive/" + month + "/set-up-project", "shot.png"},
		{"../archive", "shot.png"},
	} {
		if res := serve(bad[0], bad[1]); res.StatusCode != http.StatusNotFound {
			t.Errorf("%s / %s: status %d", bad[0], bad[1], res.StatusCode)
		}
	}
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(dir), "files", "link.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(dir), "files", ".secret")); err != nil {
		t.Fatal(err)
	}

	// Restore brings it back, here to the backlog, with what belongs to it.
	for _, st := range []struct {
		body   string
		status int
		want   string
	}{
		{`{"board":"demo","card":"nope","action":"restore"}`, 400, "no card"},
		{`{"board":"demo","card":"export-as-pdf","action":"restore"}`, 400, "is on the board"},
		{`{"board":"demo","card":"set-up-project","action":"restore","column":"nope"}`, 400, "nope"},
		{`{"board":"demo","card":"set-up-project","action":"restore","column":"backlog"}`, 200, `"column":"backlog"`},
	} {
		rec := post(t, s, st.body, nil)
		if rec.Code != st.status || !strings.Contains(rec.Body.String(), st.want) {
			t.Fatalf("%s\n  status %d, want %d\n  body %s  want it to contain %s", st.body, rec.Code, st.status, rec.Body, st.want)
		}
	}
	if !isFile(root, "backlog/set-up-project.md") || !isFile(root, "activity/set-up-project.md") ||
		!isFile(root, "files/set-up-project/shot.png") || isFile(root, dir+"card.md") {
		t.Error("the card did not come back with its activity and files")
	}
	if a := readArchive(t, s); len(a.Cards) != 0 {
		t.Errorf("archive after restore = %+v", a)
	}
}

func TestArchiveIsACommit(t *testing.T) {
	settings(t, "")
	root := agentBoard(t, "commit")
	writeFile(t, filepath.Join(root, "done", "second.md"), "# Second\n")
	commitAll(t, root)
	s := New(root)

	for _, st := range []struct{ body, subject string }{
		{`{"board":"demo","card":"set-up-project","cards":["second"],"action":"archive"}`, "archive 2 cards"},
		{`{"board":"demo","card":"second","action":"restore"}`, "restore second"},
		{`{"board":"demo","action":"archive"}`, "archive second"},
	} {
		rec := post(t, s, st.body, nil)
		var res struct{ Commit, Warning string }
		if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil || rec.Code != 200 || res.Commit == "" || res.Warning != "" {
			t.Fatalf("%s: status %d, body %s", st.body, rec.Code, rec.Body)
		}
		if got := git(t, root, "log", "-1", "--format=%s"); got != st.subject {
			t.Errorf("subject = %q, want %q", got, st.subject)
		}
		if got := git(t, root, "status", "--porcelain"); got != "" {
			t.Errorf("after %s: left %q", st.subject, got)
		}
	}

	// The history names the cards as archived and restored, and the
	// history of an archived card follows it into the archive.
	rec := get(t, s, "/api/history?board=demo&card=second")
	var h struct {
		Entries []struct {
			Subject string
			Changes []struct{ Kind, Card, From, To string }
		}
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &h); err != nil || rec.Code != 200 {
		t.Fatalf("history: %d %v\n%s", rec.Code, err, rec.Body)
	}
	var kinds []string
	for _, e := range h.Entries {
		for _, c := range e.Changes {
			kinds = append(kinds, c.Kind+" "+c.From+">"+c.To)
		}
	}
	if got := strings.Join(kinds, ", "); got != "archived done>, restored >done, archived done>, added >done" {
		t.Errorf("history of second = %s", got)
	}
}

func TestArchiveNeedsTheOwnPage(t *testing.T) {
	settings(t, "")
	root := agentBoard(t, "none")
	s := New(root)
	for name, attack := range map[string]func(*http.Request){
		"another site": func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") },
		"no header":    func(r *http.Request) { r.Header.Del(ActionHeader) },
	} {
		if rec := post(t, s, `{"board":"demo","action":"archive"}`, attack); rec.Code != http.StatusForbidden {
			t.Errorf("%s: status %d", name, rec.Code)
		}
	}
	if !isFile(root, "done/set-up-project.md") {
		t.Error("an attack archived a card")
	}
}

func TestFingerprintFollowsTheArchive(t *testing.T) {
	settings(t, "")
	root := copyOfExample(t)
	s := New(root)
	before := s.fingerprint()
	writeFile(t, filepath.Join(root, "archive", "2026-11", "old", "card.md"), "# Old\n")
	after := s.fingerprint()
	if after == before {
		t.Error("an archived card did not change the fingerprint")
	}
	if err := os.RemoveAll(filepath.Join(root, "archive", "2026-11")); err != nil {
		t.Fatal(err)
	}
	if s.fingerprint() == after {
		t.Error("a month thrown away did not change the fingerprint")
	}
}
