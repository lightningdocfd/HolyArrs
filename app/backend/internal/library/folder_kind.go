package library

// FolderKind is the Library folder kind a Title kind lives in: an artist's
// is a music folder.
func FolderKind(titleKind string) string {
	kind, _ := folderKindOf(titleKind)
	return kind
}
