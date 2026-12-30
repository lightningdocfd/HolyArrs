import { describe, expect, it } from 'vitest';
import type { TitleView } from '../core/types.ts';
import { stubTitle } from '../mediafiles/owned.ts';
import { cardTmdb, matchOwned, ownedIndex, ownedTitle, type ExploreCard } from './title-cards.ts';
import { lookupShowOf, trustedIds } from './trusted-ids.ts';

const title = (kind: string, ids: Record<string, string>) => ({ id: 7, kind, name: 'Kept', ids, slots: [], asks: [] }) as unknown as TitleView;
const card = (kind: 'movie' | 'show', tmdb: string) => ({ key: 'k', kind, name: 'Other', ref: `tmdb:${tmdb}`, badges: [] }) as ExploreCard;

describe('a show with a copied TMDB id', () => {
	it.each(['tvdb', 'tvmaze'])('does not mark the other show’s card (copied from %s)', (from) => {
		const idx = ownedIndex([title('show', { tmdb: '501', [from]: '501' })]);
		expect(ownedTitle(card('show', '501'), idx)).toBeUndefined();
		expect(matchOwned(card('show', '501'), idx).titleId).toBeUndefined();
	});

	it('still marks its own card by the Library title id', () => {
		const own = { kind: 'show' as const, ref: 'tmdb:library-7', titleId: 7 };
		expect(ownedTitle(own, ownedIndex([title('show', { tmdb: '501', tvdb: '501' })]))?.id).toBe(7);
		// The light list leaves the copied id out.
		expect(ownedTitle(own, ownedIndex([stubTitle({ id: 7, kind: 'show' })]))?.id).toBe(7);
	});

	it('leaves real ids matching, and a movie’s whatever they equal', () => {
		expect(ownedTitle(card('show', '503'), ownedIndex([title('show', { tmdb: '503', tvdb: '9503' })]))?.id).toBe(7);
		expect(ownedTitle(card('movie', '504'), ownedIndex([title('movie', { tmdb: '504', tvdb: '504' })]))?.id).toBe(7);
		expect(trustedIds('show', null)).toEqual({});
	});

	it('gives its own card no TMDB id to ask by', () => {
		expect(cardTmdb({ kind: 'show', ref: 'tmdb:library-7' })).toBe('');
	});

	it('is asked for by its own TVDB or TVmaze id', () => {
		const copied = lookupShowOf(title('show', { tmdb: '501', tvdb: '501' }));
		expect(copied).toMatchObject({ source: 'tvdb', title_id: 7 });
		expect(copied.ids).toEqual({ tvdb: '501' });
		// The server lists ids by name, so IMDb comes first; TVDB is the id every show source knows.
		expect(lookupShowOf(title('show', { imdb: 'tt1', tmdb: '501', tvdb: '501' })).source).toBe('tvdb');
		expect(lookupShowOf(title('show', { tmdb: '503', tvdb: '9503' }))).toMatchObject({ source: 'tmdb', ids: { tmdb: '503', tvdb: '9503' } });
	});
});
