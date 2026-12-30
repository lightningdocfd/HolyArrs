package sources

import (
	"context"
	"fmt"
	"log"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/releasename"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
	"github.com/HolyArrs/holyarrs/app/backend/internal/metadata"
)

// filmLookup is one lookup of a name, kept for the length of one search or feed check.
type filmLookup struct {
	films []metadata.Movie
	err   error
}

// filmsCalled looks up the films a name may mean, once for each name in seen.
func (s *Searcher) filmsCalled(ctx context.Context, seen map[string]filmLookup, name string) filmLookup {
	key := releasename.WholeName(name)
	got, ok := seen[key]
	if !ok {
		// No year in the lookup: the metadata server answers name-only
		// searches itself; the caller checks the year.
		got.films, got.err = s.SearchMovies(ctx, name, 0)
		seen[key] = got
		if got.err != nil {
			log.Printf("look up films called %q: %v", name, got.err)
		}
	}
	return got
}

// sameNameFilm checks a movie match whose release name is not the movie's
// name as written ("Beast" for "The Beast"). The Source's id decides when it
// gives one. Without one, a different film of that exact name and year leaves
// the release for a person to pick.
func (s *Searcher) sameNameFilm(ctx context.Context, seen map[string]filmLookup, ti mediafiles.Title, it Item, p releasename.Result, m mediafiles.Match) mediafiles.Match {
	whole, name := releasename.WholeName(p.Title.Value), ti.SearchName()
	if sameMovieID(ti, it) {
		return m
	}
	for _, n := range append([]string{name}, ti.SearchAliases()...) {
		if releasename.WholeName(n) == whole {
			return m // written exactly as one of the movie's names
		}
	}
	if otherMovieID(ti, it) {
		return mediafiles.Match{Conf: releasename.Unknown, Detail: "the Source's id for it is another movie's"}
	}
	if s.SearchMovies == nil || ti.SourceIDs["tmdb"] == "" || p.Year.Value == 0 {
		return m
	}
	got := s.filmsCalled(ctx, seen, p.Title.Value)
	// Without an answer, only a different leading article is doubt enough to wait.
	if got.err != nil && releasename.Article(p.Title.Value) != releasename.Article(name) {
		m.Conf, m.Detail = releasename.Guess, fmt.Sprintf("the name drops or adds a word of %q, and other films could not be looked up", name)
		return m
	}
	for _, f := range got.films {
		if id := f.IDs["tmdb"]; id != "" && id != ti.SourceIDs["tmdb"] && f.Year == p.Year.Value && releasename.WholeName(f.Name) == whole {
			m.Conf, m.Detail = releasename.Guess, fmt.Sprintf("another film is called %q (%d), not %q", f.Name, f.Year, name)
			return m
		}
	}
	return m
}
