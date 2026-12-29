package ai

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/webserver"
)

// listPage is how many items one answer of a list tool holds.
const listPage = 200

var (
	pageProp    = intProp("Which page, from 1 (default 1). The answer says how many pages there are.")
	missingProp = map[string]any{"type": "boolean", "description": "Also list what is not in the Library yet. Default false: only what the person has."}
)

// listTools list what is in the Library, one level at a time.
func listTools() []toolSpec {
	return []toolSpec{
		{name: "list_library", title: "List the Library", about: "List every movie, show or music artist in the Library, with their ids. Use list_albums, list_tracks and list_episodes to look inside one.",
			schema: object(map[string]any{"kind": map[string]any{"type": "string", "enum": []string{"movie", "show", "music"}}, "missing": missingProp, "page": pageProp}, "kind"),
			off:    mediaOff, run: toolListLibrary, long: true},
		{name: "list_albums", title: "List an artist's albums", about: "List the albums of one artist. The id comes from list_library with kind music.",
			schema: object(map[string]any{"artist_id": intProp("The artist's id."), "missing": missingProp, "page": pageProp}, "artist_id"),
			off:    partOff(parts.Music, "Music is off"), run: toolListAlbums, long: true},
		{name: "list_tracks", title: "List an album's tracks", about: "List the tracks of one album. The id comes from list_albums.",
			schema: object(map[string]any{"album_id": intProp("The album's id."), "missing": missingProp, "page": pageProp}, "album_id"),
			off:    partOff(parts.Music, "Music is off"), run: toolListTracks, long: true},
		{name: "list_episodes", title: "List a show's episodes", about: "List the episodes of one show, of every season or just one. The id comes from list_library with kind show.",
			schema: object(map[string]any{"show_id": intProp("The show's id."), "season": intProp("Only this season; 0 is specials."), "missing": missingProp, "page": pageProp}, "show_id"),
			off:    partOff(parts.Shows, "TV shows is off"), run: toolListEpisodes, long: true},
	}
}

func partOff(p parts.Part, why string) func(*Handlers, webserver.Caller) string {
	return func(h *Handlers, _ webserver.Caller) string {
		if h.partOn(p) {
			return ""
		}
		return why
	}
}

func toolListLibrary(h *Handlers, r *http.Request, who webserver.Caller, args map[string]any) (any, error) {
	kind := map[string]string{"movie": "movie", "show": "show", "music": "artist"}[str(args, "kind")]
	if kind == "" {
		return nil, failure{"send kind: movie, show or music"}
	}
	v, err := h.read(r, who, "/api/v1/titles?grid=1&kind="+kind)
	if err != nil {
		return nil, err
	}
	out := []any{}
	for _, t := range rows(v, "titles") {
		if t["kind"] != kind {
			continue
		}
		item := pick(t, "id", "name", "year")
		have := hasFile(t)
		if kind != "movie" {
			sum, _ := t[kind].(map[string]any)
			for k, n := range pick(sum, "albums", "tracks", "episodes", "in_library") {
				item[k] = n
			}
			n, _ := sum["in_library"].(float64)
			have = n > 0
		}
		out = addItem(out, item, have, args)
	}
	return paged(out, args), nil
}

func toolListAlbums(h *Handlers, r *http.Request, who webserver.Caller, args map[string]any) (any, error) {
	v, err := h.read(r, who, fmt.Sprintf("/api/v1/titles/%d/albums", num(args, "artist_id")))
	if err != nil {
		return nil, err
	}
	out := []any{}
	for _, a := range rows(v, "albums") {
		n, _ := a["in_library"].(float64)
		out = addItem(out, pick(a, "id", "name", "type", "release_date", "tracks", "in_library"), n > 0, args)
	}
	return paged(out, args), nil
}

func toolListTracks(h *Handlers, r *http.Request, who webserver.Caller, args map[string]any) (any, error) {
	v, err := h.read(r, who, fmt.Sprintf("/api/v1/albums/%d/tracks", num(args, "album_id")))
	if err != nil {
		return nil, err
	}
	out := []any{}
	for _, t := range rows(v, "tracks") {
		out = addItem(out, pick(t, "disc", "number", "name", "length_ms"), hasFile(t), args)
	}
	return paged(out, args), nil
}

func toolListEpisodes(h *Handlers, r *http.Request, who webserver.Caller, args map[string]any) (any, error) {
	path := fmt.Sprintf("/api/v1/titles/%d/episodes", num(args, "show_id"))
	if s := str(args, "season"); s != "" {
		path += "?season=" + url.QueryEscape(s)
	}
	v, err := h.read(r, who, path)
	if err != nil {
		return nil, err
	}
	out := []any{}
	for _, e := range rows(v, "episodes") {
		out = addItem(out, pick(e, "season", "episode", "name", "air_date"), hasFile(e), args)
	}
	return paged(out, args), nil
}

// rows is the list called key in a route's answer.
func rows(v any, key string) []map[string]any {
	m, _ := v.(map[string]any)
	list, _ := m[key].([]any)
	out := make([]map[string]any, 0, len(list))
	for _, x := range list {
		if row, ok := x.(map[string]any); ok {
			out = append(out, row)
		}
	}
	return out
}

func pick(m map[string]any, keys ...string) map[string]any {
	out := map[string]any{}
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil && v != "" {
			out[k] = v
		}
	}
	return out
}

// hasFile says one of the row's slots has its file in the Library.
func hasFile(row map[string]any) bool {
	for _, s := range rows(row, "slots") {
		// A file the disk check found gone is not there.
		f, _ := s["file"].(map[string]any)
		if s["file_missing"] == true || f["State"] == "missing" {
			continue
		}
		// A better copy on its way leaves the old file in place.
		if s["state"] == "in_library" || s["state"] == "better_wanted" || s["file"] != nil || s["file_id"] != nil {
			return true
		}
	}
	return false
}

// addItem adds what the person has, and with missing also the rest, marked.
func addItem(out []any, item map[string]any, have bool, args map[string]any) []any {
	if missing, _ := args["missing"].(bool); missing {
		item["have"] = have
	} else if !have {
		return out
	}
	return append(out, item)
}

func paged(all []any, args map[string]any) map[string]any { return pagedBy(all, args, listPage) }

func pagedBy(all []any, args map[string]any, size int) map[string]any {
	pages := max(1, (len(all)+size-1)/size)
	// Atoi parses straight to int: a number past int's range gives its largest value (the last page), never a wrapped one.
	page, _ := strconv.Atoi(str(args, "page"))
	page = min(max(1, page), pages)
	from := (page - 1) * size
	return map[string]any{"items": all[from:min(len(all), from+size)], "total": len(all), "page": page, "pages": pages}
}
