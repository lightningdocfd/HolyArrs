package plugins

import "path/filepath"

// FolderOf names the folder id was given that holds file (a real path, links
// followed) and the path inside it with forward slashes, as the plugin
// finds it under HOLYARRS_PLUGIN_FOLDER_<NAME>. ok is false when no folder
// of id holds it, or its approval does not cover what it asks for.
func (e *Engine) FolderOf(id, file string) (name, rel string, ok bool) {
	return folderIn(e.grantsOf(id), file)
}

// WritableFolderOf is FolderOf for a folder id may also write in.
func (e *Engine) WritableFolderOf(id, file string) (name, rel string, ok bool) {
	var grants []GrantedFolder
	for _, g := range e.grantsOf(id) {
		if g.Mode == FolderReadWrite {
			grants = append(grants, g)
		}
	}
	return folderIn(grants, file)
}

// FoldersOf is FolderOf for many files of one plugin, nil when it was given
// no folder: then there is no need to look for the files at all.
func (e *Engine) FoldersOf(id string) func(file string) (name, rel string, ok bool) {
	grants := e.grantsOf(id)
	if len(grants) == 0 {
		return nil
	}
	return func(file string) (string, string, bool) { return folderIn(grants, file) }
}

func (e *Engine) grantsOf(id string) []GrantedFolder {
	if len(e.GrantedScopes(id)) == 0 {
		return nil
	}
	p, err := e.installed(id)
	if err != nil {
		return nil
	}
	m := e.readManifest(id)
	return grantsFor(m, approvalFor(p, m))
}

// folderIn compares paths only and never looks at the disk, where a network
// share that is away would hang it. A grant is saved with its links followed
// (checkFolder), and no plugin starts with one that became a link (openFolder).
func folderIn(grants []GrantedFolder, file string) (name, rel string, ok bool) {
	for _, g := range grants {
		if r, err := filepath.Rel(filepath.Clean(g.Path), file); err == nil && filepath.IsLocal(r) {
			return g.Name, filepath.ToSlash(r), true
		}
	}
	return "", "", false
}

// AnyTurnedOnWith says whether an installed, turned-on plugin was granted
// scope (covers decides what a grant includes). A plugin that is only
// restarting still counts.
func (e *Engine) AnyTurnedOnWith(scope string, covers func(held []string, need string) bool) bool {
	if e.init() != nil {
		return false
	}
	st, err := e.store.Load()
	if err != nil {
		return false
	}
	for id, p := range st.Plugins {
		if p.Enabled && covers(e.GrantedScopes(id), scope) {
			return true
		}
	}
	return false
}
