package ui

// Project folders in the explorer (SPEC-PROJECTS-V2 §3.5, settings
// registry v3 `books.explorer.show-project-folders`): at a model 2
// book's root the explorer hides Issues/, Ciclos/ and Releases/
// (projects.folders) so thousands of issue files never flood navigation.
// Hidden is not unreachable: links, gf, quick open, search and the
// project views still reach them. The device setting shows them.

import (
	"sync"
)

// projFolderCache is the last answer per book root, so drawing the parent
// column never blocks; the listing command refreshes it.
var projFolderCache sync.Map

func (m Model) projFolderKey() string { return m.activeBookID + "\x00" + m.rootDir }

// projectFoldersFor asks the book's model (off the update loop: it may
// read the server settings once) and caches the answer.
func (m Model) projectFoldersFor() []string {
	if Services.ProjectFolders == nil || m.rootDir == "" {
		return nil
	}
	names := Services.ProjectFolders(m.activeBookID, m.rootDir)
	projFolderCache.Store(m.projFolderKey(), names)
	return names
}

// cachedProjectFolders is the cached answer (nil until the first listing).
func (m Model) cachedProjectFolders() []string {
	if v, ok := projFolderCache.Load(m.projFolderKey()); ok {
		return v.([]string)
	}
	return nil
}

// withoutProjectFolders drops the hidden project folders from a listing
// of dir (the book root only). It never mutates items (cached slices).
func (m Model) withoutProjectFolders(dir string, items []Item, names []string) []Item {
	if m.showProjectFolders || len(names) == 0 || !sameRoot(dir, m.rootDir) {
		return items
	}
	out := make([]Item, 0, len(items))
	for _, it := range items {
		if it.IsFolder && hasStr(names, it.Name) {
			continue
		}
		out = append(out, it)
	}
	return out
}
