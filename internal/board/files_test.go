package board

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// source writes a file outside the board, to be attached.
func source(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func names(files []File) string {
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = f.Name
	}
	return strings.Join(out, ",")
}

func TestAttachAndDetach(t *testing.T) {
	b := load(t, map[string]string{"planning/a.md": "# A\n", "planning/b.md": "---\nreviewer: sly\nassignee: arnold\n---\n\n# B\n"})
	shot, log := source(t, "Screen Shot 1.png", "png"), source(t, "console.log", "line\n")

	files, err := b.Attach("a", []string{shot, log}, AttachOptions{})
	if err != nil {
		t.Fatal(err)
	}
	want := []File{
		{Name: "Screen Shot 1.png", Path: "files/a/Screen Shot 1.png", Link: "../files/a/Screen%20Shot%201.png", Size: 3},
		{Name: "console.log", Path: "files/a/console.log", Link: "../files/a/console.log", Size: 5},
	}
	if !slices.Equal(files, want) {
		t.Errorf("attached %+v, want %+v", files, want)
	}
	if read(t, b, "files/a/console.log") != "line\n" || read(t, b, "planning/a.md") != "# A\n" {
		t.Error("the file is not there, or the card changed")
	}
	// The source stays where it was: attaching copies.
	if _, err := os.Stat(shot); err != nil {
		t.Error(err)
	}
	fresh, err := Load(b.Root)
	if err != nil {
		t.Fatal(err)
	}
	if got := names(fresh.Files("a")); got != "Screen Shot 1.png,console.log" || len(fresh.Problems()) > 0 {
		t.Errorf("read back %q, problems %+v", got, fresh.Problems())
	}
	if !slices.Equal(fresh.Files("a"), b.Files("a")) {
		t.Errorf("read back %+v\nkept %+v", fresh.Files("a"), b.Files("a"))
	}

	// A file never replaces one that is there, and all are attached or none.
	other := source(t, "other.txt", "x")
	if _, err := b.Attach("a", []string{other, log}, AttachOptions{}); err == nil || !strings.Contains(err.Error(), `already has a file "console.log"`) {
		t.Errorf("err = %v", err)
	}
	if has(t, b, "files/a/other.txt") {
		t.Error("one of two was attached")
	}

	removed, err := b.Detach("a", []string{"files/a/console.log"}, DetachOptions{})
	if err != nil || names(removed) != "console.log" || has(t, b, "files/a/console.log") {
		t.Fatalf("detached %+v, err %v", removed, err)
	}
	if _, err := b.Detach("a", []string{"Screen Shot 1.png", "nope.png"}, DetachOptions{}); err == nil || !strings.Contains(err.Error(), `no file "nope.png"`) {
		t.Errorf("err = %v", err)
	}
	if !has(t, b, "files/a/Screen Shot 1.png") {
		t.Error("a file went although the call was refused")
	}
	// With the last file the folders go too.
	if _, err := b.Detach("a", []string{"Screen Shot 1.png"}, DetachOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(b.Root, "files")); !errors.Is(err, os.ErrNotExist) || b.HasFiles("a") {
		t.Errorf("files/ is still there: %v", err)
	}

	// Anyone may attach to someone's card; taking away follows the rule
	// for other people's cards.
	if _, err := b.Attach("b", []string{log}, AttachOptions{}); err != nil {
		t.Fatal(err)
	}
	var refused *RefusedError
	if _, err := b.Detach("b", []string{"console.log"}, DetachOptions{User: "sly"}); !errors.As(err, &refused) {
		t.Errorf("err = %v", err)
	}
	if _, err := b.Detach("b", []string{"console.log"}, DetachOptions{}); !errors.Is(err, ErrNeedUser) {
		t.Errorf("err = %v", err)
	}
	if _, err := b.Detach("b", []string{"console.log"}, DetachOptions{User: "arnold"}); err != nil {
		t.Error(err)
	}
}

func TestAttachRules(t *testing.T) {
	b := load(t, map[string]string{"planning/a.md": "# A\n"})
	big := source(t, "big.bin", strings.Repeat("x", MaxFileSize+1))
	dir := t.TempDir()
	cases := []struct {
		id, src, want string
	}{
		{"a", filepath.Join(dir, "missing.png"), "no such file"},
		{"a", dir, "is not a file"},
		{"a", source(t, ".env", "x"), "starts with a dot"},
		{"a", big, "more than the 5.0 MB"},
		{"nope", source(t, "x.png", "x"), `no card "nope"`},
	}
	for _, c := range cases {
		if _, err := b.Attach(c.id, []string{c.src}, AttachOptions{}); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err %v, want %q", c.src, err, c.want)
		}
	}
	if _, err := os.Stat(filepath.Join(b.Root, "files")); !errors.Is(err, os.ErrNotExist) {
		t.Error("a refused file left a folder")
	}
	var refused *RefusedError
	if _, err := b.Attach("a", []string{big}, AttachOptions{}); !errors.As(err, &refused) {
		t.Errorf("a large file: err %v, want one --force gets past", err)
	}
	if files, err := b.Attach("a", []string{big}, AttachOptions{Force: true}); err != nil || files[0].Size != MaxFileSize+1 {
		t.Errorf("forced: %+v, %v", files, err)
	}
}

func TestFilesLintAndReservedName(t *testing.T) {
	b := load(t, map[string]string{
		"planning/a.md":        "# A\n",
		"files/a/shot.png":     "png",
		"files/a/.DS_Store":    "x",
		"files/a/sub/deep.png": "ignored",
		"files/gone/shot.png":  "png",
		"files/stray.txt":      "not in a card's folder",
		"files/empty/.gitkeep": "",
	})
	var got []string
	for _, p := range b.Problems() {
		got = append(got, p.Code+" "+p.Path+" "+p.Message)
	}
	if want := []string{`E14 files/gone files of card "gone", which is not on the board`}; !slices.Equal(got, want) {
		t.Errorf("problems %q, want %q", got, want)
	}
	if names(b.Files("a")) != "shot.png" {
		t.Errorf("files of a = %+v", b.Files("a"))
	}

	_, msgs := ParseConfig([]byte("kardboard: 1\nid: test\ncolumns:\n  - id: files\n"))
	if len(msgs) != 1 || !strings.Contains(msgs[0], `id "files" is reserved`) {
		t.Errorf("problems %q", msgs)
	}
}

func TestRenameTakesTheFilesAlong(t *testing.T) {
	b := load(t, map[string]string{
		ConfigFile: agentConfig, "planning/a.md": "# A\n",
		"files/a/shot.png": "png",
		"activity/a.md":    "## 2026-11-27T14:02:31Z · arnold · comment\nHi.\n",
	})
	res, err := b.Rename("a", "alpha", RenameOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Files != "files/a" || res.NewFiles != "files/alpha" || res.NewActivity != "activity/alpha.md" {
		t.Errorf("result = %+v", res)
	}
	if has(t, b, "files/a/shot.png") || read(t, b, "files/alpha/shot.png") != "png" {
		t.Error("the files did not follow the card")
	}
	if f := b.Files("alpha"); len(f) != 1 || f[0].Path != "files/alpha/shot.png" || f[0].Link != "../files/alpha/shot.png" || b.HasFiles("a") {
		t.Errorf("files = %+v", f)
	}

	// A folder in the way stops the rename before anything moves.
	b2 := load(t, map[string]string{
		ConfigFile: agentConfig, "planning/a.md": "# A\n",
		"files/a/shot.png": "png", "files/b/old.png": "png",
		"activity/a.md": "## 2026-11-27T14:02:31Z · arnold · comment\nHi.\n",
	})
	if _, err := b2.Rename("a", "b", RenameOptions{}); err == nil || !strings.Contains(err.Error(), "files/b already exists") {
		t.Errorf("err = %v", err)
	}
	if !has(t, b2, "planning/a.md") || !has(t, b2, "activity/a.md") || !has(t, b2, "files/a/shot.png") {
		t.Error("something moved")
	}
}
