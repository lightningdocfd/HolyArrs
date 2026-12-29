// Phones have no side menu: the Library page itself switches between Movies, TV shows and Music.
import type { ShelfKind } from './last-kind.ts';

/** The kinds this person can open: parts that are off are left out, and Music for a Kid. */
export function shelfKinds(on: (part: 'movies' | 'shows' | 'music') => boolean, kid: boolean): ShelfKind[] {
	const all = [['movie', 'movies'], ['show', 'shows'], ['artist', 'music']] as const;
	return all.filter(([kind, part]) => on(part) && !(kind === 'artist' && kid)).map(([kind]) => kind);
}
