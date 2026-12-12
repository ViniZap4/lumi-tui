package main

// Projects v2 book settings (docs/SPEC-PROJECTS-V2.md §4, §7, §9).
//
// A local book keeps them in <root>/.lumi/book.yaml:
//
//	projects:
//	  model: 2                  # 1 (default) or 2
//	  overview: true
//	  folders: {issues: Issues, projects: Projetos, cycles: Ciclos, releases: Releases}
//	issues:
//	  prefix: LUMI
//	  seq: 41                   # key high-water mark, never lowered
//	issue_statuses: [{id, name, category, default, icon, tone}]
//	issue_types:    [{id, name, level, default, icon, tone}]
//
// A bound book keeps them on the server (GET /api/vaults/:vault/settings)
// and the executor fills ctx itself; the CLI only reads projects.model to
// choose between the v1 and the v2 verbs.

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/ViniZap4/lumi-spec/go/ops"
	"gopkg.in/yaml.v3"
)

type yamlIssueStatus struct {
	ID       string `yaml:"id"`
	Name     string `yaml:"name"`
	Category string `yaml:"category"`
	Default  bool   `yaml:"default"`
	Icon     string `yaml:"icon"`
	Tone     string `yaml:"tone"`
	// Step and To are the flow keys (SPEC-QUADRO-VIVO §2.1).
	Step *int      `yaml:"step"`
	To   *[]string `yaml:"to"`
}

type yamlIssueType struct {
	ID      string `yaml:"id"`
	Name    string `yaml:"name"`
	Level   int    `yaml:"level"`
	Default bool   `yaml:"default"`
	Icon    string `yaml:"icon"`
	Tone    string `yaml:"tone"`
}

type yamlProjects struct {
	Projects struct {
		Model    int  `yaml:"model"`
		Overview bool `yaml:"overview"`
		Folders  struct {
			Projects string `yaml:"projects"`
			Issues   string `yaml:"issues"`
			Cycles   string `yaml:"cycles"`
			Releases string `yaml:"releases"`
		} `yaml:"folders"`
	} `yaml:"projects"`
	Issues struct {
		Prefix string `yaml:"prefix"`
		Seq    int    `yaml:"seq"`
		Labels []struct {
			ID    string `yaml:"id"`
			Color string `yaml:"color"`
		} `yaml:"labels"`
		// Quadro vivo (SPEC-QUADRO-VIVO §2.1, §5.2, §8.1).
		FlowPolicy string `yaml:"flow_policy"`
		Follow     any    `yaml:"follow"`
		Trail      *bool  `yaml:"trail"`
	} `yaml:"issues"`
	Comments struct {
		Heading string `yaml:"heading"`
	} `yaml:"comments"`
	Timezone      string            `yaml:"timezone"`
	IssueStatuses []yamlIssueStatus `yaml:"issue_statuses"`
	IssueTypes    []yamlIssueType   `yaml:"issue_types"`
}

// projectsSettings is what the planners need from the book settings.
type projectsSettings struct {
	Cfg      ops.ProjectsConfig
	Statuses []ops.IssueStatus
	Types    []ops.IssueType
	// Labels is the optional tag registry (issues.labels, §4.3) and TZ the
	// book timezone (shard folders, relocate).
	Labels []ops.IssueLabel
	TZ     string
	// Quadro vivo: issues.flow_policy, issues.follow (nil = the default
	// rule), issues.trail and comments.heading.
	FlowPolicy      string
	Follow          *ops.FollowRule
	Trail           *bool
	CommentsHeading string
}

func bookYAMLPath(root string) string { return filepath.Join(root, ".lumi", "book.yaml") }

// localProjectsSettings reads a local book's projects v2 settings. A
// missing or unreadable file is model 1; an invalid registry reads as the
// defaults (the vectors' rule for unknown entries).
func localProjectsSettings(root string) projectsSettings {
	var out projectsSettings
	if root == "" {
		return out
	}
	b, err := os.ReadFile(bookYAMLPath(root))
	if err != nil {
		return out
	}
	var y yamlProjects
	if yaml.Unmarshal(b, &y) != nil {
		return out
	}
	out.TZ = y.Timezone
	if len(y.Issues.Labels) > 0 {
		ll := make([]ops.IssueLabel, len(y.Issues.Labels))
		for i, l := range y.Issues.Labels {
			ll[i] = ops.IssueLabel{ID: l.ID, Color: l.Color}
		}
		if ops.ValidateIssueLabels(ll) == "" {
			out.Labels = ll
		}
	}
	out.Cfg = ops.ProjectsConfig{Model: y.Projects.Model, Overview: y.Projects.Overview, Prefix: y.Issues.Prefix, Seq: y.Issues.Seq}
	if f := y.Projects.Folders; f.Projects != "" || f.Issues != "" || f.Cycles != "" || f.Releases != "" {
		out.Cfg.Folders = &ops.ProjectFolders{Projects: f.Projects, Issues: f.Issues, Cycles: f.Cycles, Releases: f.Releases}
	}
	if out.Cfg.Model != 2 {
		out.Cfg.Model = 1
	}
	if len(y.IssueStatuses) > 0 {
		st := make([]ops.IssueStatus, len(y.IssueStatuses))
		for i, s := range y.IssueStatuses {
			st[i] = ops.IssueStatus(s)
		}
		switch {
		case ops.ValidateIssueStatuses(st) == "":
			out.Statuses = st
		default:
			// a flow that fails reads as the registry without step/to,
			// never as the default registry (SPEC-QUADRO-VIVO §2.1)
			for i := range st {
				st[i].Step, st[i].To = nil, nil
			}
			if ops.ValidateIssueStatuses(st) == "" {
				out.Statuses = st
			}
		}
	}
	switch y.Issues.FlowPolicy {
	case "free", "confirm", "block":
		out.FlowPolicy = y.Issues.FlowPolicy
	}
	out.Follow = followRuleOf(y.Issues.Follow)
	out.Trail = y.Issues.Trail
	out.CommentsHeading = y.Comments.Heading
	if len(y.IssueTypes) > 0 {
		ty := make([]ops.IssueType, len(y.IssueTypes))
		for i, s := range y.IssueTypes {
			ty[i] = ops.IssueType(s)
		}
		if ops.ValidateIssueTypes(ty) == "" {
			out.Types = ty
		}
	}
	return out
}

// fillProjectsCtx sets the v2 planning context of a local book. Only
// projects.model 2 selects the v2 planners (ctx.model2), so model 1 books
// keep the v1 behaviour.
func fillProjectsCtx(root string, ctx *ops.Ctx) {
	s := localProjectsSettings(root)
	cfg := s.Cfg
	if cfg.Model == 0 {
		cfg.Model = 1
	}
	// kept for model 1 too: the migration reads prefix, seq and folders
	ctx.Projects = &cfg
	ctx.IssueStatuses, ctx.IssueTypes = s.Statuses, s.Types
	ctx.IssueLabels, ctx.TZ = s.Labels, s.TZ
	ctx.FlowPolicy, ctx.Follow, ctx.Trail, ctx.CommentsHeading = s.FlowPolicy, s.Follow, s.Trail, s.CommentsHeading
}

// followRuleOf reads a `follow` value (book issues.follow or a project's
// rules.follow): the rule object, `false` (off) or nothing (nil).
func followRuleOf(v any) *ops.FollowRule {
	if v == nil {
		return nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var r ops.FollowRule
	if json.Unmarshal(b, &r) != nil {
		return nil
	}
	return &r
}

// mergeFollow lays a project's rules.follow over the book rule, key by
// key (SPEC-QUADRO-VIVO §8.1); `follow: false` turns it off.
func mergeFollow(book, proj *ops.FollowRule, projRaw map[string]any) *ops.FollowRule {
	if proj == nil {
		return book
	}
	if proj.Off {
		return proj
	}
	base := ops.DefaultFollowRule()
	if book != nil {
		if book.Off {
			base = &ops.FollowRule{}
		} else {
			c := *book
			base = &c
		}
	}
	for k, dst := range map[string]**string{"started": &base.Started, "all_done": &base.AllDone, "reopened": &base.Reopened} {
		if v, ok := projRaw[k]; ok {
			if s, ok := v.(string); ok {
				*dst = &s
			} else {
				*dst = nil
			}
		}
	}
	return base
}

// bookProjectsModel is the projects.model of a target's book: 1 or 2. A
// bound book asks the server; a failed or older server reads as model 1
// (the v1 verbs), and the executor still answers unsupported_model for
// anything the book cannot take.
func bookProjectsModel(t *opTarget) int {
	if t == nil {
		return 1
	}
	if !t.remote() {
		return localProjectsSettings(t.root).Cfg.Model
	}
	key := t.book.ID + "|" + t.book.VaultID
	if m, ok := modelCache.Load(key); ok {
		return m.(int)
	}
	st := remoteProjectsSettings(t)
	if st == nil {
		return 1 // not cached: the next call asks again
	}
	modelCache.Store(key, st.Cfg.Model)
	return st.Cfg.Model
}

// projectFolderNames are the root folders the explorer hides in a model 2
// book (projects.folders issues/cycles/releases, defaults Issues, Ciclos,
// Releases; SPEC-PROJECTS-V2 §3.5); nil for model 1 or an unreachable
// bound book (nothing hidden until the settings arrive).
func projectFolderNames(bookID, root string) []string {
	t, err := itemTarget(bookID, root, "", "")
	if err != nil {
		return nil
	}
	var cfg ops.ProjectsConfig
	if !t.remote() {
		cfg = localProjectsSettings(t.root).Cfg
	} else {
		key := "F|" + t.book.ID + "|" + t.book.VaultID
		if v, ok := modelCache.Load(key); ok {
			return v.([]string)
		}
		st := remoteProjectsSettings(t)
		if st == nil {
			return nil
		}
		names := projectFolderList(st.Cfg)
		modelCache.Store(key, names)
		return names
	}
	return projectFolderList(cfg)
}

func projectFolderList(cfg ops.ProjectsConfig) []string {
	if cfg.Model != 2 {
		return []string{}
	}
	names := []string{"Issues", "Ciclos", "Releases"}
	if f := cfg.Folders; f != nil {
		for i, v := range []string{f.Issues, f.Cycles, f.Releases} {
			if v = strings.Trim(v, "/"); v != "" {
				names[i] = v
			}
		}
	}
	return names
}

// modelCache keeps a bound book's model for the life of the process.
var modelCache sync.Map

// remoteProjectsSettings reads a bound book's settings; nil when the
// server cannot be reached or does not know projects v2.
func remoteProjectsSettings(t *opTarget) *projectsSettings {
	s, cerr := bookSession(t.book, "", nil)
	if cerr != nil {
		return nil
	}
	status, _, data, cerr := s.do(http.MethodGet, "/api/vaults/"+url.PathEscape(t.book.VaultID)+"/settings", nil)
	if cerr != nil || status != http.StatusOK {
		return nil
	}
	var v struct {
		Projects struct {
			Model   int                 `json:"model"`
			Folders *ops.ProjectFolders `json:"folders"`
		} `json:"projects"`
		Flat   int `json:"projects.model"`
		Issues struct {
			FlowPolicy string `json:"flow_policy"`
		} `json:"issues"`
		Comments struct {
			Heading string `json:"heading"`
		} `json:"comments"`
		IssueStatuses []ops.IssueStatus `json:"issue_statuses"`
		IssueTypes    []ops.IssueType   `json:"issue_types"`
	}
	if json.Unmarshal(data, &v) != nil {
		return nil
	}
	m := v.Projects.Model
	if m == 0 {
		m = v.Flat
	}
	out := &projectsSettings{FlowPolicy: v.Issues.FlowPolicy, CommentsHeading: v.Comments.Heading}
	out.Cfg.Model = 1
	if m == 2 {
		out.Cfg.Model = 2
	}
	out.Cfg.Folders = v.Projects.Folders
	if len(v.IssueStatuses) > 0 && ops.ValidateIssueStatuses(v.IssueStatuses) == "" {
		out.Statuses = v.IssueStatuses
	}
	if len(v.IssueTypes) > 0 && ops.ValidateIssueTypes(v.IssueTypes) == "" {
		out.Types = v.IssueTypes
	}
	return out
}

// writeBookYAML applies fn to the book.yaml mapping and writes it back
// (keeping every other key) through a temp file and a rename.
func writeBookYAML(root string, fn func(m *yaml.Node)) error {
	p := bookYAMLPath(root)
	var doc yaml.Node
	if b, err := os.ReadFile(p); err == nil {
		if err := yaml.Unmarshal(b, &doc); err != nil {
			return err
		}
	}
	if doc.Kind == 0 || len(doc.Content) == 0 {
		doc = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{{Kind: yaml.MappingNode, Tag: "!!map"}}}
	}
	fn(doc.Content[0])
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return err
	}
	_ = enc.Close()
	out := buf.Bytes()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, out, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// yamlMap finds (or adds) the mapping under key in m.
func yamlMap(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			if m.Content[i+1].Kind != yaml.MappingNode {
				m.Content[i+1] = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
			}
			return m.Content[i+1]
		}
	}
	v := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, v)
	return v
}

func yamlSetString(m *yaml.Node, key, v string) {
	val := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: v}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content[i+1] = val
			return
		}
	}
	m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, val)
}

func yamlSetInt(m *yaml.Node, key string, n int) {
	val := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.Itoa(n)}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content[i+1] = val
			return
		}
	}
	m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, val)
}

// setLocalProjectsModel writes projects.model (the finish and revert
// phases of the migration, §9).
func setLocalProjectsModel(root string, model int) error {
	return writeBookYAML(root, func(m *yaml.Node) { yamlSetInt(yamlMap(m, "projects"), "model", model) })
}

// raiseLocalIssuesSeq stores issues.seq after an issue.create so a
// deleted newest issue never gets its key back (§13). Never lowers it.
func raiseLocalIssuesSeq(root string, seq int) {
	if seq <= localProjectsSettings(root).Cfg.Seq {
		return
	}
	_ = writeBookYAML(root, func(m *yaml.Node) { yamlSetInt(yamlMap(m, "issues"), "seq", seq) })
}

// sortedKeys is the keys of a string map, sorted.
func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// afterLocalProjectsOp is the executor's side effects on a local book once
// a plan is written: issues.seq after issue.create, projects.model: 2 after
// the finish phase of project.migrate (SPEC-PROJECTS-V2 §9, §13).
func afterLocalProjectsOp(op, root string, result any) {
	switch op {
	case "issue.create":
		var r struct {
			Seq int `json:"seq"`
		}
		if reJSON(result, &r) == nil && r.Seq > 0 {
			raiseLocalIssuesSeq(root, r.Seq)
		}
	case "project.migrate":
		var s struct {
			Seq int `json:"seq"`
		}
		if reJSON(result, &s) == nil && s.Seq > 0 {
			raiseLocalIssuesSeq(root, s.Seq)
		}
		var r struct {
			DryRun bool `json:"dry_run"`
			Model  int  `json:"model"`
		}
		if reJSON(result, &r) == nil && !r.DryRun && r.Model == 2 {
			_ = setLocalProjectsModel(root, 2)
		}
	}
}
