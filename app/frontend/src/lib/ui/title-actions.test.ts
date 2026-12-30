import { describe, expect, it } from 'vitest';
import { titleActions, withPluginActions, withTitle } from './plugin-cards.ts';

const pages = [
	{ plugin: 'art', id: 'main', title: 'Art' },
	{ plugin: 'art', plugin_name: 'Postarr', id: 'pick', title: 'Choose poster', on_titles: ['movie' as const] }
];

describe('plugin actions on a title', () => {
	it('offers only pages that asked for this kind of title', () => {
		expect(titleActions(pages, 'movie', 12)).toEqual([{ plugin: 'Postarr', label: 'Choose poster', path: '/add-ons/art/pick?title_id=12&kind=movie' }]);
		expect(titleActions(pages, 'show', 12)).toEqual([]);
	});
	it("puts an episode's pages in its own menu, with its files", () => {
		const eps = [...pages, { plugin: 'subs', id: 'check', title: 'Check subtitles', on_titles: ['show' as const, 'episode' as const] }];
		const path = (files: number[]) => titleActions(eps, 'episode', 12, { id: 345, files }).map((a) => a.path);
		expect(path([])).toEqual(['/add-ons/subs/check?title_id=12&kind=episode&episode_id=345']);
		expect(path([8])).toEqual(['/add-ons/subs/check?title_id=12&kind=episode&episode_id=345&file_id=8']);
		expect(path([8, 9, 8])).toEqual(['/add-ons/subs/check?title_id=12&kind=episode&episode_id=345&file_id=8&file_id=9']);
		expect(path(Array.from({ length: 30 }, (_, i) => i + 1))[0]?.match(/file_id/g)).toHaveLength(20);
		expect(titleActions(eps, 'episode', 12)).toEqual([]);
		expect(titleActions(eps, 'show', 12).map((a) => a.path)).toEqual(['/add-ons/subs/check?title_id=12&kind=show']);
		const own = [{ label: 'History' }];
		expect(withPluginActions(own, pages, 'episode', 12, { id: 345, files: [] })).toEqual(own);
		expect(withPluginActions(own, eps, 'episode', 12, { id: 345, files: [] })).toHaveLength(3);
	});
	it('passes an episode on whole or not at all', () => {
		const page = (q: string) => withTitle('/f/check.html', new URLSearchParams(q));
		expect(page('title_id=12&kind=episode&episode_id=345&file_id=8&file_id=x&file_id=9&x=1')).toBe('/f/check.html?title_id=12&kind=episode&episode_id=345&file_id=8&file_id=9');
		expect(page('title_id=12&kind=episode&episode_id=345')).toBe('/f/check.html?title_id=12&kind=episode&episode_id=345');
		for (const q of ['title_id=12&kind=episode', 'title_id=12&kind=episode&episode_id=0', 'title_id=12&kind=episode&episode_id=3%26x', 'kind=episode&episode_id=345']) expect(page(q)).toBe('/f/check.html');
		// Only an episode's address has those.
		expect(page('title_id=12&kind=show&episode_id=345&file_id=8')).toBe('/f/check.html?title_id=12&kind=show');
	});
	it('passes the title on to the page file, and nothing else', () => {
		expect(withTitle('/f/pick.html?theme=dark', new URLSearchParams('title_id=12&kind=show&x=1'))).toBe('/f/pick.html?theme=dark&title_id=12&kind=show');
		expect(withTitle('/f/pick.html', new URLSearchParams('title_id=12&kind=movie'))).toBe('/f/pick.html?title_id=12&kind=movie');
		for (const q of ['', 'title_id=0&kind=movie', 'title_id=1%26x&kind=movie', 'title_id=1&kind=album']) {
			expect(withTitle('/f/pick.html', new URLSearchParams(q))).toBe('/f/pick.html');
		}
	});
});
