// Package booktpl reads a book's templates folder and folder rules
// (docs/SPEC-TEMPLATES.md §3): `<book>/.lumi/book.yaml` for local books,
// the server's `GET /api/vaults/:vault/settings` (cached per book in the
// user cache dir) for bound ones. Both are normalised by the shared spec
// code, so the explorer, the CLI and the server agree on what a rule
// means.
package booktpl

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/ViniZap4/lumi-spec/go/ops"
	"gopkg.in/yaml.v3"
)

// Settings is a book's templates setting and folder rules, normalised.
type Settings struct {
	Folder string           `json:"folder,omitempty"` // "" = the default (Modelos)
	Rules  []ops.FolderRule `json:"rules,omitempty"`
}

// Ctx fills the planning context fields of the settings.
func (s Settings) Ctx(c *ops.Ctx) {
	if s.Folder != "" {
		c.Templates = &ops.TemplatesConfig{Folder: s.Folder}
	}
	c.Rules = s.Rules
}

type yamlRule struct {
	Folder        string `yaml:"folder"`
	Template      string `yaml:"template,omitempty"`
	Name          string `yaml:"name,omitempty"`
	Kind          string `yaml:"kind,omitempty"`
	PromoteTarget bool   `yaml:"promote_target,omitempty"`
}

type yamlFile struct {
	Templates *struct {
		Folder string `yaml:"folder"`
	} `yaml:"templates,omitempty"`
	Rules []yamlRule `yaml:"rules,omitempty"`
}

// Normalize validates settings with the shared spec code.
func Normalize(folder string, rules []ops.FolderRule) (Settings, error) {
	f, rs, err := ops.NormalizeTemplateSettings(folder, rules)
	if err != nil {
		return Settings{}, err
	}
	if len(rs) == 0 {
		rs = nil
	}
	return Settings{Folder: f, Rules: rs}, nil
}

// Local reads <root>/.lumi/book.yaml. A missing file is the defaults; an
// invalid templates/rules section is an error (callers show it and fall
// back to no rules).
func Local(root string) (Settings, error) {
	if root == "" {
		return Settings{}, nil
	}
	b, err := os.ReadFile(filepath.Join(root, ".lumi", "book.yaml"))
	if err != nil {
		return Settings{}, nil
	}
	var y yamlFile
	if err := yaml.Unmarshal(b, &y); err != nil {
		return Settings{}, err
	}
	folder := ""
	if y.Templates != nil {
		folder = y.Templates.Folder
	}
	rules := make([]ops.FolderRule, len(y.Rules))
	for i, r := range y.Rules {
		rules[i] = ops.FolderRule(r)
	}
	return Normalize(folder, rules)
}

func cachePath(bookID string) (string, error) {
	d, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "lumi", "books", bookID+".settings.json"), nil
}

// Cached is the last server settings seen for a bound book.
func Cached(bookID string) (Settings, bool) {
	p, err := cachePath(bookID)
	if err != nil || bookID == "" {
		return Settings{}, false
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return Settings{}, false
	}
	var s Settings
	if json.Unmarshal(b, &s) != nil {
		return Settings{}, false
	}
	if n, err := Normalize(s.Folder, s.Rules); err == nil {
		return n, true
	}
	return Settings{}, false
}

// SaveCache stores a bound book's server settings (0600: rules can name
// private folders).
func SaveCache(bookID string, s Settings) error {
	p, err := cachePath(bookID)
	if err != nil || bookID == "" {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	b, _ := json.Marshal(s)
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// Getter is the server call (account.Client.GetBookSettings).
type Getter interface {
	GetBookSettings(ctx context.Context, vaultID string) (folder string, rules []ops.FolderRule, err error)
}

// Refresh fetches a bound book's settings and caches them.
func Refresh(ctx context.Context, g Getter, bookID, vaultID string) (Settings, error) {
	folder, rules, err := g.GetBookSettings(ctx, vaultID)
	if err != nil {
		return Settings{}, err
	}
	s, err := Normalize(folder, rules)
	if err != nil {
		return Settings{}, err
	}
	_ = SaveCache(bookID, s)
	return s, nil
}
