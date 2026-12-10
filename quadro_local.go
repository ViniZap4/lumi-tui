package main

// Quadro vivo on local books (docs/SPEC-QUADRO-VIVO.md §8.1, §10.2): the
// planners need the issue's resolved follow rule and the comment author;
// the executor fills both on bound books.

import (
	"os"
	"os/user"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ViniZap4/lumi-spec/go/ops"
	"github.com/vinizap/lumi/tui-client/config"
)

// localIssueFollow resolves the follow rule of the note rel: on a
// `lumi: issue` note, the first entry of its `projects` that resolves and
// declares rules.follow is merged over the book rule; anything else keeps
// the book rule.
func localIssueFollow(root, rel, text string, book *ops.FollowRule) *ops.FollowRule {
	meta := ops.ReadFrontmatter(text)
	if s, _ := meta["lumi"].(string); s != "issue" {
		return book
	}
	var refs []string
	switch v := meta["projects"].(type) {
	case string:
		refs = []string{v}
	case []any:
		for _, x := range v {
			if s, ok := x.(string); ok {
				refs = append(refs, s)
			}
		}
	}
	for _, raw := range refs {
		p := resolveLocalRef(root, rel, raw)
		if p == "" {
			continue
		}
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(p)))
		if err != nil {
			continue
		}
		pm := ops.ReadFrontmatter(string(b))
		rules, _ := pm["rules"].(map[string]any)
		fv, ok := rules["follow"]
		if !ok {
			continue
		}
		raw, _ := fv.(map[string]any)
		return mergeFollow(book, followRuleOf(fv), raw)
	}
	return book
}

var reRefLink = regexp.MustCompile(`^\[\[([^\]|#]+)(?:[#|][^\]]*)?\]\]$|^\[[^\]]*\]\(<?([^)>#]+)(?:#[^)>]*)?>?\)$`)

// resolveLocalRef finds the note a frontmatter reference names: a
// book-relative path (SPEC-PROJECTS-V2 §3.4), a legacy wikilink or
// markdown link, or a bare name (searched by file name).
func resolveLocalRef(root, from, raw string) string {
	v := strings.TrimSpace(raw)
	if m := reRefLink.FindStringSubmatch(v); m != nil {
		v = m[1] + m[2]
		if m[2] != "" && !strings.HasPrefix(v, "/") {
			v = path.Join(path.Dir(from), v)
		}
	}
	v = strings.TrimLeft(strings.TrimPrefix(v, "./"), "/")
	if v == "" || strings.Contains(v, "..") {
		return ""
	}
	if !strings.HasSuffix(strings.ToLower(v), ".md") {
		v += ".md"
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(v))); err == nil {
		return v
	}
	if strings.Contains(v, "/") {
		return ""
	}
	found := ""
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || found != "" {
			return nil
		}
		if d.IsDir() && strings.HasPrefix(d.Name(), ".") && p != root {
			return filepath.SkipDir
		}
		if !d.IsDir() && strings.EqualFold(d.Name(), v) {
			if r, err := filepath.Rel(root, p); err == nil {
				found = filepath.ToSlash(r)
			}
		}
		return nil
	})
	return found
}

var reUsernameBad = regexp.MustCompile(`[^A-Za-z0-9._-]`)

// localCommentAuthor is the author of comments written on local books:
// config comments.author, else the OS login name, sanitised to the
// username grammar ([A-Za-z0-9._-]{1,64}); "eu" when nothing is left.
func localCommentAuthor() string {
	name := config.Load().CommentsAuthor
	if name == "" {
		if u, err := user.Current(); err == nil {
			name = u.Username
		}
	}
	return sanitizeUsername(name)
}

func sanitizeUsername(name string) string {
	if i := strings.LastIndexAny(name, `\/`); i >= 0 {
		name = name[i+1:] // DOMAIN\\user on Windows
	}
	name = reUsernameBad.ReplaceAllString(name, "")
	if len(name) > 64 {
		name = name[:64]
	}
	if name == "" {
		return "eu"
	}
	return name
}
