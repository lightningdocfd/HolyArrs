import type { LookupShow, TitleView } from '../core/types.ts';

// A show whose TMDB id is the same number as its TVDB or TVmaze id had that number copied into the wrong
// field: on TMDB it names another show (the server's TrustedTMDB). Movies keep theirs.
export function trustedIds(kind: string, ids: Record<string, string> | null | undefined): Record<string, string> {
	const out = { ...(ids ?? {}) };
	if (kind === 'show' && out.tmdb && (out.tmdb === out.tvdb || out.tmdb === out.tvmaze)) delete out.tmdb;
	return out;
}

/** A Library show as a looked-up one, to ask for more of it: by an id that names this show. */
export function lookupShowOf(title: TitleView): LookupShow {
	const ids = trustedIds('show', title.ids);
	return {
		source: ['tmdb', 'tvdb', 'tvmaze', 'imdb'].find((k) => ids[k]) ?? 'tmdb',
		name: title.name,
		year: title.year || undefined,
		status: title.show?.status ?? '',
		ids,
		seasons: (title.show?.seasons ?? []).map((x) => ({ number: x.number, name: x.name })),
		title_id: title.id
	};
}
