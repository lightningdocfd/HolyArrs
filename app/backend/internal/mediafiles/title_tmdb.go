package mediafiles

import (
	"maps"

	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// TrustedTMDB is the Title's TMDB id for asking TMDB about it. For a show
// whose TMDB id is the same number as its own TVDB or TVmaze id it is "":
// that number was copied into the wrong field and on TMDB names another
// show, so its pictures, cast and episode orders would be that show's. A
// refresh looks the real id up.
func (t Title) TrustedTMDB() string {
	v := t.SourceIDs["tmdb"]
	if t.Kind == "show" && v != "" && (v == t.SourceIDs["tvdb"] || v == t.SourceIDs["tvmaze"]) {
		return ""
	}
	return v
}

// TrustedIDs is the Title's ids without a copied TMDB id, for matching it to a
// folder on disk or a title on a media server.
func (t Title) TrustedIDs() map[string]string {
	if t.TrustedTMDB() == t.SourceIDs["tmdb"] {
		return t.SourceIDs
	}
	ids := maps.Clone(t.SourceIDs)
	delete(ids, "tmdb")
	return ids
}

// TrustedTMDB is Title.TrustedTMDB for callers that hold only the ids.
func TrustedTMDB(kind, tmdb, tvdb, tvmaze string) string {
	return Title{Kind: kind, SourceIDs: map[string]string{"tmdb": tmdb, "tvdb": tvdb, "tvmaze": tvmaze}}.TrustedTMDB()
}

// TrustedTMDBSQL is TrustedTMDB as a where clause on titles, for finding the
// Library title that is the one with a TMDB id.
const TrustedTMDBSQL = `NOT (kind = 'show' AND json_extract(source_ids, '$.tmdb')
	IN (COALESCE(json_extract(source_ids, '$.tvdb'), ''), COALESCE(json_extract(source_ids, '$.tvmaze'), '')))`

// CopiedTMDB is the SQL condition for a show whose TMDB id is copied
// (TrustedTMDB). table is "" or the table's alias with its dot.
func CopiedTMDB(table string) string {
	id := func(k string) string { return "json_extract(" + table + "source_ids, '$." + k + "')" }
	return "(" + table + "kind = 'show' AND " + id("tmdb") + " IN (COALESCE(" + id("tvdb") + ", ''), COALESCE(" + id("tvmaze") + ", '')))"
}

// CardID is the SQL for a Library title's id on an Explore card: its TMDB id,
// or for a copied one the title's own (metadata.LibraryCardPrefix).
func CardID(table string) string {
	return "CASE WHEN " + CopiedTMDB(table) + " THEN '" + metadata.LibraryCardPrefix + "' || " + table + "id ELSE json_extract(" + table + "source_ids, '$.tmdb') END"
}
