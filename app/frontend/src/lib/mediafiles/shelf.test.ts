import { describe, expect, it } from 'vitest';
import { shelfKinds } from './shelf.ts';

describe('shelfKinds', () => {
	it('lists Movies, TV shows and Music', () => {
		expect(shelfKinds(() => true, false)).toEqual(['movie', 'show', 'artist']);
	});
	it('drops parts that are off and Music for a Kid', () => {
		expect(shelfKinds((p) => p !== 'shows', false)).toEqual(['movie', 'artist']);
		expect(shelfKinds((p) => p !== 'shows', true)).toEqual(['movie']);
		expect(shelfKinds(() => false, false)).toEqual([]);
	});
});
