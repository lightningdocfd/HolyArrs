package discover

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// Title pages, Explore cards and Library lists show names and synopses in
// the language the page is shown in (metadata.TextLanguage), from the texts
// kept with each title's details. Nothing here asks outside; the Library
// record stays English for matching and file names.

// textKept says whether the title's texts were kept with its details; a
// provider without texts counts as kept (English only).
func textKept(ctx context.Context, p metadata.Provider, kind, id string) bool {
	x, ok := metadata.TexterFor(ctx, p)
	if !ok {
		return true
	}
	_, kept := x.KeptText(ctx, kind, id, "en")
	return kept
}

// keptText is the title's text in lang; ok is false while its details were
// not read with texts. English is the record itself.
func keptText(ctx context.Context, p metadata.Provider, kind, id, lang string) (metadata.TitleText, bool) {
	if lang == "en" {
		return metadata.TitleText{}, true
	}
	x, ok := metadata.TexterFor(ctx, p)
	if !ok {
		return metadata.TitleText{}, true
	}
	return x.KeptText(ctx, kind, id, lang)
}

// FillText puts each card's name and synopsis in the asking page's
// language; a card without kept text, or of a Library show whose TMDB id is
// copied, keeps English.
func FillText(r *http.Request, p metadata.Provider, items []ItemView) {
	lang := metadata.TextLanguage(r)
	if lang == "en" || p == nil {
		return
	}
	for i := range items {
		if v := &items[i]; metadata.OnTMDB(v.Kind, v.TMDBID) {
			if x, ok := keptText(r.Context(), p, v.Kind, v.TMDBID, lang); ok {
				x.Apply(&v.DiscoverItem)
			}
		}
	}
}

func applyTitleText(v *TitleView, x metadata.TitleText) {
	// The user's own title stays in every language.
	if x.Name != "" && !v.CustomName {
		v.Name = x.Name
	}
	if x.Overview != "" {
		o := x.Overview
		v.Overview = &o
	}
}

// ApplyLibraryCardArt puts a picked card logo on a Library title view, and a
// picked backdrop only when the title has none: the Library's own picture
// (one copied from the media server too) always wins, as on Home,
// Explore and the Library page. A titled backdrop is skipped so the logo does not repeat the title
// text, and a custom-named title keeps its own logo choice.
func ApplyLibraryCardArt(v *TitleView, p metadata.CardArt) {
	if v == nil || (v.Kind != "movie" && v.Kind != "show") {
		return
	}
	if p.Logo != "" && !v.CustomName {
		v.Logo = p.Logo
	}
	if v.Backdrop == "" && p.Art != "" && !p.HasTitle {
		v.Backdrop = p.Art
	}
}

// LibraryViewFiller readies a list of Library titles for the asking page's
// language once: each view gets its name, synopsis and card logo. In English
// the stored logo and backdrop are right already, so only a missing one is
// looked for.
func LibraryViewFiller(r *http.Request, p metadata.Provider, cards *CardArt, ts []mediafiles.Title) func(*TitleView, mediafiles.Title) {
	fillText := TitleTextFiller(r, p, ts)
	english := metadata.TextLanguage(r) == "en"
	if english {
		ts = slices.DeleteFunc(slices.Clone(ts), func(t mediafiles.Title) bool { return t.Logo != "" && t.Backdrop != "" })
	}
	var art map[string]metadata.CardArt
	if cards != nil && len(ts) > 0 {
		art = cards.Library(r, ts)
	}
	return func(v *TitleView, t mediafiles.Title) {
		id := t.TrustedTMDB()
		fillText(v, id)
		pick, ok := art[t.Kind+":"+id]
		if !ok {
			return
		}
		if english && v.Logo != "" {
			pick.Logo = ""
		}
		ApplyLibraryCardArt(v, pick)
	}
}

// FillTitleView puts a Library title's name and synopsis in the asking
// page's language, like FillText for Explore cards. tmdbID is the title's
// trusted TMDB id; without one, or without kept text, the English record
// stays on the view.
func FillTitleView(r *http.Request, p metadata.Provider, v *TitleView, tmdbID string) {
	if v == nil || p == nil || tmdbID == "" || (v.Kind != "movie" && v.Kind != "show") {
		return
	}
	lang := metadata.TextLanguage(r)
	if lang == "en" {
		return
	}
	x, ok := keptText(r.Context(), p, v.Kind, tmdbID, lang)
	if !ok {
		return
	}
	applyTitleText(v, x)
}

// TitleTextFiller preloads the kept texts for ts in the asking page's
// language so a Library list resolves the language, provider and disk cache
// once instead of per title.
func TitleTextFiller(r *http.Request, p metadata.Provider, ts []mediafiles.Title) func(*TitleView, string) {
	noop := func(*TitleView, string) {}
	if p == nil || len(ts) == 0 {
		return noop
	}
	lang := metadata.TextLanguage(r)
	if lang == "en" {
		return noop
	}
	texter, ok := metadata.TexterFor(r.Context(), p)
	if !ok {
		return noop
	}
	if bt, ok := texter.(metadata.BatchTexter); ok {
		refs := make([][2]string, 0, len(ts))
		for _, t := range ts {
			if t.Kind != "movie" && t.Kind != "show" {
				continue
			}
			if id := t.TrustedTMDB(); id != "" {
				refs = append(refs, [2]string{t.Kind, id})
			}
		}
		texts := bt.KeptTexts(r.Context(), refs, lang)
		if len(texts) == 0 {
			return noop
		}
		return func(v *TitleView, tmdbID string) {
			if v == nil || tmdbID == "" || (v.Kind != "movie" && v.Kind != "show") {
				return
			}
			if x, ok := texts[[2]string{v.Kind, tmdbID}]; ok {
				applyTitleText(v, x)
			}
		}
	}
	ctx := r.Context()
	return func(v *TitleView, tmdbID string) {
		if v == nil || tmdbID == "" || (v.Kind != "movie" && v.Kind != "show") {
			return
		}
		if x, ok := texter.KeptText(ctx, v.Kind, tmdbID, lang); ok {
			applyTitleText(v, x)
		}
	}
}

// rowsText puts every row's cards in the asking page's language, for rows
// that skip CardArt.Fill (Browse grids, the New & Popular day rail).
func (h *Handlers) rowsText(r *http.Request, views []ExploreRowView) {
	for i := range views {
		FillText(r, h.Metadata, views[i].Items)
	}
}

// detailsText shows a title page in x and lang: its name, synopsis, tagline
// and logo (lang's, else the original language's, else English), and
// the original title only while it differs from the name shown.
func detailsText(d *metadata.Details, x metadata.TitleText, lang string) {
	if l := d.Logos[lang]; l != "" {
		d.Logo = l
	} else if l := d.Logos[metadata.OrigLogo]; l != "" && metadata.TMDBCode(lang) != "en" {
		d.Logo = l
	}
	d.Logos, d.LogosRead = nil, false
	if x.Name != "" && x.Name != d.Name {
		switch {
		case d.OriginalTitle == "":
			// No original title kept: it is the English name.
			d.OriginalTitle = d.Name
		case strings.EqualFold(d.OriginalTitle, x.Name):
			d.OriginalTitle = ""
		}
	}
	x.Apply(&d.DiscoverItem)
	if x.Tagline != "" {
		d.Tagline = x.Tagline
	}
}

// seasonText shows a season's episodes in texts (by episode number), on a
// copy: the cached English list is never changed.
func seasonText(eps []metadata.DetailEpisode, texts map[int]metadata.TitleText) []metadata.DetailEpisode {
	if len(texts) == 0 {
		return eps
	}
	out := append([]metadata.DetailEpisode(nil), eps...)
	for i := range out {
		x := texts[out[i].Number]
		if x.Name != "" {
			out[i].Name = x.Name
		}
		if x.Overview != "" {
			out[i].Overview = x.Overview
		}
	}
	return out
}

// localNames is mediafiles.LocalNames for the discover routes (Home, Calendar).
func (h *Handlers) localNames(r *http.Request, ids []int64) map[int64]string {
	return mediafiles.LocalNames(r, h.Metadata, h.Store.Read(), ids)
}
