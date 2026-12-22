// tui-client/domain/note.go
package domain

import "time"

type Note struct {
	ID        string    `yaml:"id,omitempty"`
	Title     string    `yaml:"title"`
	CreatedAt time.Time `yaml:"created_at,omitempty"`
	UpdatedAt time.Time `yaml:"updated_at,omitempty"`
	Tags      []string  `yaml:"tags"`
	Path      string    `yaml:"-"`
	Content   string    `yaml:"-"`

	// HadFrontmatter records whether the on-disk file already had a YAML
	// frontmatter block at the time of the last read. Writers consult this
	// to decide whether to (re)emit frontmatter (sticky for lumi-managed
	// notes) or preserve the file as plain markdown (non-invasive for
	// notes the user authored elsewhere). yaml:"-" so the flag itself
	// never round-trips into a frontmatter value.
	HadFrontmatter bool `yaml:"-"`

	// Head is the header as read: both `---` lines, everything between
	// them and the blank lines after. Writers keep these bytes and edit
	// only the lines of a field that changed.
	Head string `yaml:"-"`

	// RawFrontmatter holds the YAML bytes when the header could not be
	// parsed into this struct (its fields then come from the file). Set by
	// ReadNote; such a header is never edited through this struct.
	RawFrontmatter []byte `yaml:"-"`
}

type Folder struct {
	Name     string
	Path     string
	Parent   *Folder
	Children []*Folder
}
