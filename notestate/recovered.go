package notestate

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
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
			if !f.IsDir() && !strings.HasSuffix(f.Name(), ".tmp") {
				n++
			}
		}
		if n > had {
			dirs = append(dirs, filepath.Dir(dir))
		}
	}
	return n, dirs
}

// SweepRecovered deletes the recovered texts older than RecoveredFor and says
// how many are left, and under which folder.
func SweepRecovered(now time.Time) (dir string, left int) {
	mu.Lock()
	defer mu.Unlock()
	base, err := RecoveredDir()
	if err != nil || base == "" {
		return "", 0
	}
	var dirs []string
	_ = filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			dirs = append(dirs, p)
		} else if info, err := d.Info(); err == nil && now.Sub(info.ModTime()) > RecoveredFor {
			_ = os.Remove(p)
		} else {
			left++
		}
		return nil
	})
	for _, dir := range slices.Backward(dirs) {
		_ = os.Remove(dir) // only an empty one goes
	}
	return base, left
}
