package mediafiles

import (
	"context"
	"net/http"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// TextRefs gives the kind and TMDB id of the movies and shows among ids
// whose name the user has not set. A show whose TMDB id is a copy of its TVDB
// or TVmaze id is left out (TrustedTMDB): it would get another show's name.
func TextRefs(ctx context.Context, q database.Lister, ids []int64) (map[int64][2]string, error) {
	out := map[int64][2]string{}
	for len(ids) > 0 {
		chunk := ids[:min(len(ids), 500)]
		ids = ids[len(chunk):]
		args := make([]any, len(chunk))
		for i, id := range chunk {
			args[i] = id
		}
		rows, err := q.QueryContext(ctx, `SELECT id, kind, COALESCE(CAST(json_extract(source_ids, '$.tmdb') AS TEXT), ''),
			COALESCE(CAST(json_extract(source_ids, '$.tvdb') AS TEXT), ''), COALESCE(CAST(json_extract(source_ids, '$.tvmaze') AS TEXT), '') FROM titles
			WHERE custom_name IS NULL AND kind IN ('movie', 'show') AND id IN (?`+strings.Repeat(", ?", len(chunk)-1)+`)`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id int64
			var kind, tmdb, tvdb, tvmaze string
			if rows.Scan(&id, &kind, &tmdb, &tvdb, &tvmaze) != nil {
				continue
			}
			if ref := TrustedTMDB(kind, tmdb, tvdb, tvmaze); ref != "" {
				out[id] = [2]string{kind, ref}
			}
		}
		_ = rows.Close()
	}
	return out, nil
}

// LocalNames gives Library movies' and shows' names in the asking page's
// language from their kept texts (no outside call), for lists that read names
// straight from the titles table. A title with the user's own name, or without
// kept text, is left out and keeps its name.
func LocalNames(r *http.Request, p metadata.Provider, q database.Lister, ids []int64) map[int64]string {
	lang := metadata.TextLanguage(r)
	if lang == "en" || p == nil || len(ids) == 0 {
		return nil
	}
	refOf, err := TextRefs(r.Context(), q, ids)
	if err != nil {
		return nil
	}
	refs := make([][2]string, 0, len(refOf))
	for _, ref := range refOf {
		refs = append(refs, ref)
	}
	texts := metadata.KeptNames(r.Context(), p, refs, lang)
	out := map[int64]string{}
	for id, ref := range refOf {
		if n := texts[ref]; n != "" {
			out[id] = n
		}
	}
	return out
}

// ShowTMDBIDs is the shows' TMDB ids. Unlike TextRefs it keeps shows
// the user renamed: their episode names are still TMDB's. A copied id is left
// out (TrustedTMDB).
func ShowTMDBIDs(ctx context.Context, q database.Lister, ids []int64) map[int64]string {
	out := map[int64]string{}
	if len(ids) == 0 {
		return out
	}
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	rows, err := q.QueryContext(ctx, `SELECT id, COALESCE(CAST(json_extract(source_ids, '$.tmdb') AS TEXT), ''),
		COALESCE(CAST(json_extract(source_ids, '$.tvdb') AS TEXT), ''), COALESCE(CAST(json_extract(source_ids, '$.tvmaze') AS TEXT), '') FROM titles
		WHERE kind = 'show' AND id IN (?`+strings.Repeat(", ?", len(ids)-1)+`)`, args...)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var tmdb, tvdb, tvmaze string
		if rows.Scan(&id, &tmdb, &tvdb, &tvmaze) != nil {
			continue
		}
		if ref := TrustedTMDB("show", tmdb, tvdb, tvmaze); ref != "" {
			out[id] = ref
		}
	}
	return out
}
