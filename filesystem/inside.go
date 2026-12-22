package filesystem

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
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

// lstat and readlink are what resolve asks the system (tests turn links
// into junctions with them).
var (
	lstat    = os.Lstat
	readlink = os.Readlink
)

// resolve follows every link of path, whose last parts may not exist yet. ok
// is false for a link that leads nowhere, or in circles.
//
// It is not filepath.EvalSymlinks because of Windows junctions: Go reports
// one as an irregular file, and EvalSymlinks fails on any path through it,
// so a book under a junction would be outside of itself. os.Readlink does
// read them. Other irregular files (OneDrive's) have no target: they stay.
func resolve(path string) (string, bool) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", false
	}
	cur, todo := splitPath(abs)
	mine := len(todo) // the last parts of todo that are path's, not a link's
	for links := 0; len(todo) > 0; {
		part, ofLink := todo[0], len(todo) > mine
		todo = todo[1:]
		mine = min(mine, len(todo))
		if part == "" || part == "." {
			continue
		}
		if part == ".." {
			cur = filepath.Dir(cur)
			continue
		}
		next := filepath.Join(cur, part)
		info, err := lstat(next)
		if os.IsNotExist(err) && !ofLink {
			return filepath.Join(append([]string{oneName(cur), part}, todo...)...), true
		}
		if err != nil {
			return "", false
		}
		link := info.Mode()&os.ModeSymlink != 0
		if !link && info.Mode()&os.ModeIrregular == 0 {
			cur = next
			continue
		}
		to, err := readlink(next)
		if err != nil {
			if link {
				return "", false
			}
			cur = next
			continue
		}
		if links++; links > 255 {
			return "", false
		}
		if !filepath.IsAbs(to) && to != "" && os.IsPathSeparator(to[0]) { // Windows: from the root of the drive
			to = filepath.VolumeName(cur) + to
		}
		root, parts := splitPath(to)
		if root != "" {
			cur = root
		}
		todo = append(parts, todo...)
	}
	return oneName(cur), true
}

// oneName is a path without links as Windows spells it: the same folder has
// a long and a short name (C:\Users\RUNNER~1), in any case.
func oneName(path string) string {
	if runtime.GOOS == "windows" {
		if p, err := filepath.EvalSymlinks(path); err == nil {
			return p
		}
	}
	return path
}

// splitPath is the root of path ("" for a relative one) and its parts.
func splitPath(path string) (root string, parts []string) {
	n := len(filepath.VolumeName(path))
	if n < len(path) && os.IsPathSeparator(path[n]) {
		n++
	}
	return path[:n], strings.FieldsFunc(path[n:], func(r rune) bool { return r < 0x80 && os.IsPathSeparator(uint8(r)) })
}

// WalkDir is filepath.WalkDir over a root that may itself be a link: that one
// is followed, the ones below are not.
func WalkDir(root string, fn fs.WalkDirFunc) error {
	at := root + string(filepath.Separator)
	return filepath.WalkDir(at, func(p string, d fs.DirEntry, err error) error {
		if p == at {
			p = root
		}
		return fn(p, d, err)
	})
}
