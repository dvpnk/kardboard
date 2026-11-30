package board

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// The files of a card are what is attached to it: screenshots, logs,
// anything. They lie in files/<card>/ next to the columns. Whatever is in
// that folder belongs to the card; nothing in the card has to name it.

const (
	// FilesDir is the directory, next to the columns, that holds a folder
	// of files for each card that has some. It cannot be a column.
	FilesDir = "files"
	// MaxFileSize is how large a file may be to be attached without Force.
	// A board is a Git repository, and Git keeps every version of a file.
	MaxFileSize = 5 << 20
	maxFileName = 120
)

// File is one file of a card.
type File struct {
	Name string `json:"name"`
	// Path is relative to the board root and uses forward slashes.
	Path string `json:"path"`
	// Link is the path as a Markdown link in the card's text or in its
	// activity writes it: ../files/<card>/<name>, the same in every column.
	Link string `json:"link"`
	Size int64  `json:"size"`
}

// FilesPath returns the folder of a card's files, relative to the board
// root.
func FilesPath(id string) string { return FilesDir + "/" + id }

func fileOf(id, name string, size int64) File {
	return File{
		Name: name,
		Path: FilesPath(id) + "/" + name,
		Link: "../" + FilesDir + "/" + id + "/" + url.PathEscape(name),
		Size: size,
	}
}

// scanFiles reads the folders under files/. Hidden files and folders in a
// card's folder are left out. A folder with files whose card does not
// exist is reported (E14).
func (b *Board) scanFiles() error {
	b.files = map[string][]File{}
	dirs, err := os.ReadDir(filepath.Join(b.Root, FilesDir))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	for _, d := range dirs {
		if !d.IsDir() || strings.HasPrefix(d.Name(), ".") {
			continue
		}
		id := d.Name()
		entries, err := os.ReadDir(filepath.Join(b.Root, FilesDir, id))
		if err != nil {
			return err
		}
		var list []File
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), ".") || !e.Type().IsRegular() {
				continue
			}
			info, err := e.Info()
			if err != nil {
				return err
			}
			list = append(list, fileOf(id, e.Name(), info.Size()))
		}
		if len(list) == 0 {
			continue
		}
		b.files[id] = list
		if _, ok := b.Card(id); !ok {
			b.problems = append(b.problems, Problem{Code: "E14", Severity: SeverityError, Path: FilesPath(id),
				Message: fmt.Sprintf("files of card %q, which is not on the board", id)})
		}
	}
	return nil
}

// Files returns the files of a card, sorted by name.
func (b *Board) Files(id string) []File {
	return b.files[strings.TrimSuffix(id, ".md")]
}

// HasFiles reports whether a card has files.
func (b *Board) HasFiles(id string) bool { return len(b.Files(id)) > 0 }

// checkFileName says what is wrong with the name of a file to attach.
func checkFileName(name string) error {
	switch {
	case name == "" || name == "." || name == "..":
		return errors.New("a file needs a name")
	case strings.HasPrefix(name, "."):
		return fmt.Errorf("%q starts with a dot; hidden files are not shown on a board", name)
	case len(name) > maxFileName:
		return fmt.Errorf("the name %q is longer than %d characters", clip(name, 30), maxFileName)
	case strings.ContainsAny(name, `/\`):
		return fmt.Errorf("%q is not a plain file name", name)
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("%q is not a plain file name", name)
		}
	}
	return nil
}

// AttachOptions controls Attach.
type AttachOptions struct {
	// Force attaches a file larger than MaxFileSize.
	Force bool
}

// Attach copies the files at sources into the folder of a card's files and
// returns them as they are there now. The card's own file stays untouched,
// and anyone may attach to any card. A file never replaces one that is
// there: nothing gets lost. All files are attached, or none.
func (b *Board) Attach(id string, sources []string, opt AttachOptions) ([]File, error) {
	if err := b.writable(); err != nil {
		return nil, err
	}
	c, err := b.one(id)
	if err != nil {
		return nil, err
	}
	if len(sources) == 0 {
		return nil, errors.New("no file named")
	}
	dir := filepath.Join(b.Root, FilesDir, c.ID)

	// Check everything before touching the disk.
	var names []string
	for _, src := range sources {
		info, err := os.Stat(src)
		switch {
		case err != nil:
			var pathErr *fs.PathError
			if errors.As(err, &pathErr) {
				err = pathErr.Err
			}
			return nil, fmt.Errorf("cannot read %s: %w", src, err)
		case !info.Mode().IsRegular():
			return nil, fmt.Errorf("%s is not a file", src)
		}
		name := filepath.Base(src)
		if err := checkFileName(name); err != nil {
			return nil, err
		}
		if slices.Contains(names, name) {
			return nil, fmt.Errorf("%q is named twice", name)
		}
		if _, err := os.Lstat(filepath.Join(dir, name)); err == nil {
			return nil, fmt.Errorf("card %s already has a file %q; detach it first, or give the new one another name", c.ID, name)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		if info.Size() > MaxFileSize && !opt.Force {
			return nil, &RefusedError{fmt.Sprintf("%s has %s, more than the %s a board keeps well in Git", name, FormatSize(info.Size()), FormatSize(MaxFileSize))}
		}
		names = append(names, name)
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	var out []File
	undo := func() {
		for _, f := range out {
			_ = os.Remove(filepath.Join(b.Root, filepath.FromSlash(f.Path)))
		}
		// Both go only if they are empty again.
		_ = os.Remove(dir)
		_ = os.Remove(filepath.Join(b.Root, FilesDir))
	}
	for i, src := range sources {
		size, err := copyFile(src, filepath.Join(dir, names[i]))
		if err != nil {
			undo()
			return nil, fmt.Errorf("cannot attach %s, nothing was attached: %w", names[i], err)
		}
		out = append(out, fileOf(c.ID, names[i], size))
	}
	if b.files == nil {
		b.files = map[string][]File{}
	}
	b.files[c.ID] = append(b.files[c.ID], out...)
	slices.SortFunc(b.files[c.ID], func(x, y File) int { return strings.Compare(x.Name, y.Name) })
	return out, nil
}

// copyFile copies src to dst in one step: dst is there completely or not
// at all. It returns the number of bytes.
func copyFile(src, dst string) (int64, error) {
	in, err := os.Open(src)
	if err != nil {
		return 0, err
	}
	defer in.Close()
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".kb-*")
	if err != nil {
		return 0, err
	}
	defer os.Remove(tmp.Name()) // no-op after the rename
	n, err := io.Copy(tmp, in)
	if err != nil {
		tmp.Close()
		return 0, err
	}
	if err := tmp.Close(); err != nil {
		return 0, err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return 0, err
	}
	return n, os.Rename(tmp.Name(), dst)
}

// DetachOptions controls Detach.
type DetachOptions struct {
	// User is the user's own name. It may be empty as long as the card is
	// nobody's.
	User string
	// Force detaches from a card assigned to someone else.
	Force bool
}

// Detach removes files from a card and returns the ones it removed. Taking
// something away from someone else's card follows the same rule as Change.
// Nothing is removed unless every named file is there.
func (b *Board) Detach(id string, names []string, opt DetachOptions) ([]File, error) {
	if err := b.writable(); err != nil {
		return nil, err
	}
	c, err := b.one(id)
	if err != nil {
		return nil, err
	}
	if len(names) == 0 {
		return nil, errors.New("no file named")
	}
	var out []File
	for _, raw := range names {
		// A name may be given as the path kard printed.
		name := raw[strings.LastIndex(raw, "/")+1:]
		i := slices.IndexFunc(b.files[c.ID], func(f File) bool { return f.Name == name })
		if i < 0 {
			return nil, fmt.Errorf("card %s has no file %q", c.ID, name)
		}
		if slices.ContainsFunc(out, func(f File) bool { return f.Name == name }) {
			return nil, fmt.Errorf("%q is named twice", name)
		}
		out = append(out, b.files[c.ID][i])
	}
	if !opt.Force {
		if owners := c.Assignees(); len(owners) > 0 {
			if opt.User == "" {
				return nil, ErrNeedUser
			}
			if !b.HasPerson(owners, opt.User) {
				return nil, &RefusedError{fmt.Sprintf("card %s is assigned to %s", c.ID, strings.Join(owners, ", "))}
			}
		}
	}
	for _, f := range out {
		if err := os.Remove(filepath.Join(b.Root, filepath.FromSlash(f.Path))); err != nil {
			return nil, err
		}
		b.files[c.ID] = slices.DeleteFunc(b.files[c.ID], func(x File) bool { return x.Name == f.Name })
	}
	if len(b.files[c.ID]) == 0 {
		delete(b.files, c.ID)
		// Git keeps no empty folders, so neither does kard.
		_ = os.Remove(filepath.Join(b.Root, FilesDir, c.ID))
		_ = os.Remove(filepath.Join(b.Root, FilesDir))
	}
	return out, nil
}

// FormatSize writes a number of bytes the way people read it.
func FormatSize(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%d KB", (n+512)>>10)
	default:
		return fmt.Sprintf("%d B", n)
	}
}
