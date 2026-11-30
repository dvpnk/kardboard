package server

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
)

// agentBoard is a copy of the example in which vps-1 and vps-2 are agents
// and the planning column is theirs. offline-mode belongs to vps-1.
func agentBoard(t *testing.T, mode string) string {
	t.Helper()
	root := syncBoard(t, mode)
	yaml := readFile(t, root, "board.yaml")
	yaml = strings.Replace(yaml, "sync: "+mode+"\n", "sync: "+mode+"\nagents: [vps-1, vps-2]\n", 1)
	yaml = strings.Replace(yaml, "    title: Planning\n", "    title: Planning\n    agent:\n      next: backlog\n", 1)
	writeFile(t, filepath.Join(root, "board.yaml"), yaml)
	writeFile(t, filepath.Join(root, "planning", "offline-mode.md"), "---\nassignee: vps-1\n---\n\n"+readFile(t, root, "planning/offline-mode.md"))
	writeFile(t, filepath.Join(root, "planning", "sync-later.md"), "---\nassignee: vps-2\n---\n\n# Sync later\n")
	return root
}

type stateOfCard struct {
	ID, State  string
	WaitingFor []string `json:"waiting_for"`
}

func cardStates(t *testing.T, s *Server) map[string]stateOfCard {
	t.Helper()
	rec := get(t, s, "/api/state")
	var st struct {
		Boards []struct {
			Agents []string
			Cards  []stateOfCard
		}
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatalf("%v\n%s", err, rec.Body)
	}
	if got := strings.Join(st.Boards[0].Agents, ","); got != "vps-1,vps-2" {
		t.Errorf("agents = %q", got)
	}
	out := map[string]stateOfCard{}
	for _, c := range st.Boards[0].Cards {
		out[c.ID] = c
	}
	return out
}

type cardView struct {
	State      string
	WaitingFor []string `json:"waiting_for"`
	Activity   []struct {
		Author, Kind, Text string
		To                 []string
	}
	Files []struct {
		Name, Path, Link string
		Size             int64
	}
}

func viewCard(t *testing.T, s *Server, id string) cardView {
	t.Helper()
	rec := get(t, s, "/api/card?board=demo&id="+id)
	var v cardView
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("%v\n%s", err, rec.Body)
	}
	return v
}

func TestStateAndActivity(t *testing.T) {
	settings(t, "user: sly\n")
	root := agentBoard(t, "none")
	s := New(root)

	if st := cardStates(t, s); st["offline-mode"].State != "queued" || st["export-as-pdf"].State != "" {
		t.Errorf("states = %+v", st)
	}
	// An empty card view has lists, not null, so the page need not check.
	if rec := get(t, s, "/api/card?board=demo&id=export-as-pdf"); !strings.Contains(rec.Body.String(), `"activity":[]`) ||
		!strings.Contains(rec.Body.String(), `"files":[]`) {
		t.Errorf("card = %s", rec.Body)
	}

	// The agent asks, as kard ask would write it.
	writeFile(t, filepath.Join(root, "activity", "offline-mode.md"),
		"## 2026-11-27T14:15:09Z · vps-1 · question to sly\nRead only, or write too?\n")
	if st := cardStates(t, s)["offline-mode"]; st.State != "waiting" || strings.Join(st.WaitingFor, ",") != "sly" {
		t.Errorf("after the question: %+v", st)
	}
	if v := viewCard(t, s, "offline-mode"); v.State != "waiting" || len(v.Activity) != 1 || v.Activity[0].Kind != "question" {
		t.Errorf("card = %+v", v)
	}

	steps := []struct {
		body   string
		status int
		want   string
	}{
		{`{"board":"demo","card":"offline-mode","action":"comment","message":"Read only."}`, 200, `"kind":"comment"`},
		{`{"board":"demo","card":"offline-mode","action":"comment","message":"  "}`, 400, "the comment is empty"},
		{`{"board":"demo","card":"offline-mode","action":"comment","message":"x","to":["arnold"]}`, 400, "only a question"},
		{`{"board":"demo","card":"offline-mode","action":"ask","message":"Which branch?","to":["arn"]}`, 200, `"to":["arnold"]`},
		// "vps" fits both agents: the answer names them
		{`{"board":"demo","card":"offline-mode","action":"ask","message":"Who?","to":["vps"]}`, 400, `"candidates":[`},
		{`{"board":"demo","card":"offline-mode","action":"ask","message":"Anyone?"}`, 200, `"kind":"question"`},
		{`{"board":"demo","card":"nope","action":"comment","message":"x"}`, 400, "no card"},
	}
	for _, st := range steps {
		rec := post(t, s, st.body, nil)
		if rec.Code != st.status || !strings.Contains(rec.Body.String(), st.want) {
			t.Fatalf("%s\n  status %d, want %d\n  body %s  want it to contain %s", st.body, rec.Code, st.status, rec.Body, st.want)
		}
	}

	// A person wrote, so the card is the agent's turn again. A person's
	// question does not make it wait.
	if st := cardStates(t, s)["offline-mode"]; st.State != "queued" {
		t.Errorf("after the answer: %+v", st)
	}
	v := viewCard(t, s, "offline-mode")
	if len(v.Activity) != 4 || v.Activity[1].Author != "sly" || v.Activity[1].Text != "Read only." {
		t.Errorf("activity = %+v", v.Activity)
	}
	if got := readFile(t, root, "activity/offline-mode.md"); !strings.Contains(got, " · sly · question to arnold\nWhich branch?\n") {
		t.Errorf("file = %q", got)
	}
	// The card's own file stays untouched.
	if got := readFile(t, root, "planning/offline-mode.md"); strings.Contains(got, "Read only.") {
		t.Errorf("card = %q", got)
	}
}

func TestCommentNeedsTheUser(t *testing.T) {
	settings(t, "")
	s := New(agentBoard(t, "none"))
	rec := post(t, s, `{"board":"demo","card":"offline-mode","action":"comment","message":"Hi"}`, nil)
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "kard must know who writes") {
		t.Errorf("status %d, body %s", rec.Code, rec.Body)
	}
}

func attachBody(card string, force bool, files ...string) string {
	type file struct {
		Name string `json:"name"`
		Data string `json:"data"`
	}
	var list []file
	for i := 0; i < len(files); i += 2 {
		list = append(list, file{files[i], base64.StdEncoding.EncodeToString([]byte(files[i+1]))})
	}
	body, _ := json.Marshal(map[string]any{"board": "demo", "card": card, "files": list, "force": force})
	return string(body)
}

func TestFiles(t *testing.T) {
	settings(t, "user: sly\n")
	root := agentBoard(t, "none")
	s := New(root)

	rec := postTo(t, s, "/api/attach", attachBody("export-as-pdf", false, "shot.png", "\x89PNG\r\n\x1a\nfake", "console log.txt", "line 1\n"), nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"link":"../files/export-as-pdf/console%20log.txt"`) {
		t.Fatalf("attach: status %d, body %s", rec.Code, rec.Body)
	}
	if got := readFile(t, root, "files/export-as-pdf/console log.txt"); got != "line 1\n" {
		t.Errorf("file = %q", got)
	}
	if v := viewCard(t, s, "export-as-pdf"); len(v.Files) != 2 || v.Files[0].Name != "console log.txt" || v.Files[1].Size != 12 {
		t.Errorf("files = %+v", v.Files)
	}

	serve := func(card, name string) *http.Response {
		return get(t, s, "/api/file?board=demo&card="+url.QueryEscape(card)+"&name="+url.QueryEscape(name)).Result()
	}
	res := serve("export-as-pdf", "shot.png")
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/png" ||
		!strings.Contains(res.Header.Get("Content-Security-Policy"), "sandbox") {
		t.Errorf("shot.png: status %d, headers %v", res.StatusCode, res.Header)
	}
	// Only what kard lists as a card's file is served.
	writeFile(t, filepath.Join(root, "files", "export-as-pdf", ".secret"), "x")
	for _, bad := range [][2]string{
		{"export-as-pdf", "../../board.yaml"},
		{"export-as-pdf", "../backlog/export-as-pdf.md"},
		{"export-as-pdf", ".secret"},
		{"export-as-pdf", ""},
		{"../backlog", "export-as-pdf.md"},
		{"offline-mode", "shot.png"},
		{"nope", "shot.png"},
	} {
		if res := serve(bad[0], bad[1]); res.StatusCode != http.StatusNotFound {
			t.Errorf("%s / %s: status %d", bad[0], bad[1], res.StatusCode)
		}
	}
	if res := get(t, s, "/api/file?board=nope&card=export-as-pdf&name=shot.png"); res.Code != http.StatusNotFound {
		t.Errorf("another board: status %d", res.Code)
	}

	steps := []struct {
		target, body string
		status       int
		want         string
	}{
		{"/api/attach", attachBody("export-as-pdf", false, "shot.png", "again"), 400, "already has a file"},
		{"/api/attach", attachBody("export-as-pdf", false, "../evil.txt", "x"), 400, "not a plain file name"},
		{"/api/attach", attachBody("export-as-pdf", false, `..\evil.txt`, "x"), 400, "not a plain file name"},
		{"/api/attach", attachBody("export-as-pdf", false, ".hidden", "x"), 400, "starts with a dot"},
		{"/api/attach", attachBody("export-as-pdf", false, "a.txt", "1", "a.txt", "2"), 400, "named twice"},
		{"/api/attach", attachBody("export-as-pdf", false), 400, "no file named"},
		{"/api/attach", attachBody("nope", false, "a.txt", "1"), 400, "no card"},
		{"/api/attach", attachBody("export-as-pdf", false, "big.bin", strings.Repeat("x", 5<<20+1)), 409, `"refused":true`},
		{"/api/attach", attachBody("export-as-pdf", true, "big.bin", strings.Repeat("x", 5<<20+1)), 200, `"name":"big.bin"`},
		// export-as-pdf is sly's own card, offline-mode is vps-1's
		{"/api/action", `{"board":"demo","card":"export-as-pdf","action":"detach","files":["big.bin"]}`, 200, `"name":"big.bin"`},
		{"/api/action", `{"board":"demo","card":"export-as-pdf","action":"detach","files":["nope.png"]}`, 400, "has no file"},
		{"/api/attach", attachBody("offline-mode", false, "plan.txt", "1"), 200, `"name":"plan.txt"`},
		{"/api/action", `{"board":"demo","card":"offline-mode","action":"detach","files":["plan.txt"]}`, 409, `"refused":true`},
		{"/api/action", `{"board":"demo","card":"offline-mode","action":"detach","files":["plan.txt"],"force":true}`, 200, `"name":"plan.txt"`},
	}
	for _, st := range steps {
		rec := postTo(t, s, st.target, st.body, nil)
		if rec.Code != st.status || !strings.Contains(rec.Body.String(), st.want) {
			t.Fatalf("%s %.120s\n  status %d, want %d\n  body %s  want it to contain %s", st.target, st.body, rec.Code, st.status, rec.Body, st.want)
		}
	}
	if isFile(root, "files/export-as-pdf/big.bin") || isFile(root, "files/offline-mode/plan.txt") || isFile(root, "evil.txt") {
		t.Error("a file is still there, or one landed outside")
	}
	if st := getState(t, s, ""); st.Boards[0].Errors != 0 {
		t.Errorf("the board has %d errors", st.Boards[0].Errors)
	}
}

func TestFilesAndCommentsAreCommits(t *testing.T) {
	settings(t, "")
	root := agentBoard(t, "commit")
	commitAll(t, root)
	s := New(root)

	for _, st := range []struct{ target, body, subject string }{
		{"/api/action", `{"board":"demo","card":"offline-mode","action":"comment","message":"Read only."}`, "comment offline-mode"},
		{"/api/action", `{"board":"demo","card":"offline-mode","action":"ask","message":"Sure?","to":["sly"]}`, "ask offline-mode"},
		{"/api/attach", attachBody("export-as-pdf", false, "shot.png", "png"), "attach export-as-pdf: shot.png"},
		{"/api/action", `{"board":"demo","card":"export-as-pdf","action":"detach","files":["shot.png"],"force":true}`, "detach export-as-pdf: shot.png"},
	} {
		rec := postTo(t, s, st.target, st.body, nil)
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
}

func TestAttachNeedsTheOwnPage(t *testing.T) {
	settings(t, "user: sly\n")
	root := agentBoard(t, "none")
	s := New(root)
	body := attachBody("export-as-pdf", false, "shot.png", "png")
	for name, attack := range map[string]func(*http.Request){
		"another site":     func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") },
		"no header":        func(r *http.Request) { r.Header.Del(ActionHeader) },
		"a form upload":    func(r *http.Request) { r.Header.Set("Content-Type", "multipart/form-data; boundary=x") },
		"no origin at all": func(r *http.Request) { r.Header.Del("Origin") },
	} {
		if rec := postTo(t, s, "/api/attach", body, attack); rec.Code != http.StatusForbidden {
			t.Errorf("%s: status %d", name, rec.Code)
		}
	}
	if isFile(root, "files/export-as-pdf/shot.png") {
		t.Error("an attack attached a file")
	}
	if rec := postTo(t, s, "/api/attach", "{"+strings.Repeat(" ", maxUpload)+"}", nil); rec.Code != 400 ||
		!strings.Contains(rec.Body.String(), "cannot read the request") {
		t.Errorf("too large: status %d, body %.200s", rec.Code, rec.Body)
	}
}
