package filesystem

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/vinizap/lumi/tui-client/i18n"
)

// ErrOutside: the path is a link, or goes through one, that leaves the book
// folder. What a server sends is never written there, nor is its text sent.
var ErrOutside error = i18n.Error(i18n.CliFeedOutside)

// Inside reports whether path, once every symlink in it is followed, is root
// or something under it. path may not exist yet: the folders that do exist
// decide. A link that leads nowhere is not inside, since a write could create
// its target. A root that is itself reached through a link is fine.
func Inside(root, path string) bool {
	if root == "" {
		return false
	}
	r, ok := resolve(root)
	if !ok {
		return false
	}
	p, ok := resolve(path)
	if !ok {
		return false
	}
	rel, err := filepath.Rel(r, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// resolve follows the links of the part of path that exists. ok is false for
// a link that cannot be followed.
func resolve(path string) (string, bool) {
	cur, err := filepath.Abs(path)
	if err != nil {
		return "", false
	}
	rest := ""
	for {
		if real, err := filepath.EvalSymlinks(cur); err == nil {
			return filepath.Join(real, rest), true
		}
		if _, err := os.Lstat(cur); !os.IsNotExist(err) {
			return "", false // there, and it cannot be followed
		}
		dir := filepath.Dir(cur)
		if dir == cur {
			return "", false
		}
		rest = filepath.Join(filepath.Base(cur), rest)
		cur = dir
	}
}
