package notestate

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/vinizap/lumi/tui-client/i18n"
)

// RecoveredDir holds the texts Recover keeps (tests point it elsewhere).
var RecoveredDir = func() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "lumi", "state", recovered), nil
}

// RecoveredFor is how long a recovered text is kept.
const RecoveredFor = 30 * 24 * time.Hour

func recoveredDir(server, account string) string {
	base, err := RecoveredDir()
	if err != nil || base == "" {
		return ""
	}
	if server == "" && account == "" {
		return filepath.Join(base, "local")
	}
	return filepath.Join(base, hash(server+"\x00"+account))
}

// Recover keeps a text of note k that could not be saved and returns its file.
// gen is Gen when k was noted: after a wipe that covered k nothing is kept.
func Recover(k Key, gen int, text string, now time.Time) (file string, err error) {
	mu.Lock()
	defer mu.Unlock()
	if wipedSince(k, gen) {
		return "", i18n.Error(i18n.EntNoteUnsynced)
	}
	dir := recoveredDir(k.Server, k.Account)
	if dir == "" {
		return "", errors.New("no home folder")
	}
	dir = filepath.Join(dir, hash(k.Book))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	name := path.Base(k.Note)
	if len(name) > 100 { // room for the rest of the file name
		name = strings.ToValidUTF8(name[len(name)-100:], "")
	}
	name = strings.ReplaceAll(name, "*", "_")
	f, err := os.CreateTemp(dir, now.Format("2006-01-02-150405")+"-*-"+name) // 0600
	if err != nil {
		return "", err
	}
	_, err = f.WriteString(text)
	err = errors.Join(err, f.Sync(), f.Close())
	if err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

// Unsent counts the comment drafts and recovered texts of a book, which
// WipeBook deletes, and names the folders they are under.
func Unsent(server, account, book string) (n int, dirs []string) {
	mu.Lock()
	defer mu.Unlock()
	for _, kind := range []string{recovered, drafts} {
		dir := accountDir(kind, server, account)
		if dir == "" {
			continue
		}
		had := n
		files, _ := os.ReadDir(filepath.Join(dir, hash(book)))
		for _, f := range files {
			if !f.IsDir() && (kind == drafts && strings.HasSuffix(f.Name(), ".json") || kind == recovered && ownName.MatchString(f.Name())) {
				n++
			}
		}
		if n > had {
			dirs = append(dirs, filepath.Dir(dir))
		}
	}
	return n, dirs
}

// ExpireLost deletes the comment drafts of a lost book that have not changed
// for RecoveredFor, and its read markers, and says how many drafts went. The
// loss must be as old too: nothing goes before.
func ExpireLost(server, account, book string, now time.Time) (n int) {
	since, ok := readTime(lostFile(server, account, book))
	if !ok || now.Sub(since) <= RecoveredFor {
		return 0
	}
	mu.Lock()
	defer mu.Unlock()
	dir := accountDir(drafts, server, account)
	if dir == "" {
		return 0
	}
	dir = filepath.Join(dir, hash(book))
	files, _ := os.ReadDir(dir)
	for _, f := range files {
		info, err := f.Info()
		if err != nil || !info.Mode().IsRegular() || !strings.HasSuffix(f.Name(), ".json") || now.Sub(info.ModTime()) <= RecoveredFor {
			continue
		}
		file := filepath.Join(dir, f.Name())
		if os.Remove(file) == nil {
			delete(mem, file)
			n++
		}
	}
	markers := filepath.Join(accountDir(seen, server, account), hash(book))
	_ = os.RemoveAll(markers)
	for file := range mem {
		if filepath.Dir(file) == markers {
			delete(mem, file)
		}
	}
	return n
}

// ownName is how Recover names its files; the folder may hold others.
var ownName = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}-\d{6}-\d+-`)

// told is as old as the last notice about recovered texts.
const told = ".told"

// RecoveredTold notes that the user was told about the texts up to now.
func RecoveredTold(now time.Time) {
	mu.Lock()
	defer mu.Unlock()
	base, err := RecoveredDir()
	if err != nil || base == "" {
		return
	}
	file := filepath.Join(base, told)
	if os.WriteFile(file, nil, 0o600) == nil {
		_ = os.Chtimes(file, now, now)
	}
}

// lastDays is how long before a recovered text goes it is told once more.
const lastDays = 3 * 24 * time.Hour

// SweepRecovered deletes the recovered texts older than RecoveredFor and says
// how many of the others are to be told, and under which folder: those that
// came, or got to their last days, after the last notice.
func SweepRecovered(now time.Time) (dir string, fresh int) {
	mu.Lock()
	defer mu.Unlock()
	base, err := RecoveredDir()
	if err != nil || base == "" {
		return "", 0
	}
	var last time.Time
	if info, err := os.Stat(filepath.Join(base, told)); err == nil {
		last = info.ModTime()
	}
	var dirs []string
	_ = filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			dirs = append(dirs, p)
			return nil
		}
		info, err := d.Info()
		if err != nil || !ownName.MatchString(d.Name()) {
			return nil
		}
		came := info.ModTime()
		ends := came.Add(RecoveredFor - lastDays)
		switch {
		case now.Sub(came) > RecoveredFor:
			_ = os.Remove(p)
		case came.After(last), now.After(ends) && ends.After(last):
			fresh++
		}
		return nil
	})
	for _, dir := range slices.Backward(dirs) {
		_ = os.Remove(dir) // only an empty one goes
	}
	return base, fresh
}
