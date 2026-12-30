import { describe, expect, it } from 'vitest';
import { render } from 'svelte/server';
import { lang } from '#lib/core/i18n/i18n.svelte.ts';
import serverLines from '#lib/core/i18n/messages/en/server-lines.json';
import DecisionPanel from './DecisionPanel.svelte';
import type { Decision } from '../core/types.ts';

const base: Decision = { slot_id: 1, title_id: 2, title: 'The Dark Knight', year: 2008, kind: 'movie', version: 'Main', versions: 1, why: 'conflict', reason: 'The new edition differs from the copy in place.', has_copy: true, since: new Date().toISOString() } as Decision;

// #1938: a card that waits on arrived files shows both sides in one glance.
describe('Needs a decision compares the copies', () => {
	it('shows the copy on disk beside the download', () => {
		const d = {
			...base,
			copy: { name: 'The.Dark.Knight.2008.IMAX.mkv', size: 35561900680, runtime: 152, read: { resolution: 2160, source: 'bluray', hdr: ['dv'], channels: '5.1', edition: ['IMAX'], group: 'E' } },
			incoming: { name: 'The.Dark.Knight.2008.1080p.WEB-DL-GRP', size: 8e9, read: { resolution: 1080, source: 'web_dl', group: 'GRP' } }
		};
		const { body } = render(DecisionPanel, { props: { items: [d] } });
		expect(body).toContain('data-testid="decision-compare"');
		expect(body).toContain('On disk');
		expect(body).toContain('Downloaded');
		expect(body).toMatch(/33 GB · 4K · BluRay · Dolby Vision · 5\.1 · IMAX · 152m · -E/);
		expect(body).toMatch(/7\.5 GB · 1080p · WEB-DL · -GRP/);
		expect(body).not.toMatch(/cmp-meta[^>]*>\s*·/); // no line starts with a dot
	});
	it('shows nothing to compare when nothing arrived', () => {
		const { body } = render(DecisionPanel, { props: { items: [{ ...base, why: 'ran_out', has_copy: false }] } });
		expect(body).not.toContain('decision-compare');
	});
	it('shows only the download when there is no copy', () => {
		const { body } = render(DecisionPanel, { props: { items: [{ ...base, has_copy: false, incoming: { name: 'x', size: 1024 } }] } });
		expect(body).toContain('Downloaded');
		expect(body).not.toContain('On disk');
	});
});

describe('Why a Release was not sent', () => {
	const paused = 'This earlier torrent is still paused in qBittorrent. Resume it there and try again, or choose another Release.';
	function panel(reason: string) {
		const { body } = render(DecisionPanel, { props: { items: [{ ...base, why: 'not_sent', reason, has_copy: false }] } });
		return { body, why: body.split('data-testid="decision-why-box"')[1]?.split('</div>')[0] };
	}
	it('explains a paused retry without blaming tags or exhausted Releases', () => {
		const { body, why } = panel(paused);
		expect(why).toContain(paused);
		expect(body).not.toContain('check the tags');
		expect(body).not.toContain('ran out of Releases');
	});
	it('keeps translated tag guidance when only the pause has a translated detail', () => {
		const { value, words } = lang;
		try {
			lang.value = 'de';
			lang.words = { ...words, 'downloads.why.notSent': 'Tags prüfen.', 'server.downloads.this-earlier-torrent-is-still-paused': 'Torrent pausiert.' };
			expect(panel(paused).why).toContain('Torrent pausiert.');
			const reason = "Not sent: No Downloader takes the title's tags.";
			const { body, why } = panel(reason);
			expect(body).toContain(reason);
			expect(why).toContain('Tags prüfen.');
			expect(panel('').why).toContain('Tags prüfen.');
		} finally {
			lang.value = value;
			lang.words = words;
		}
	});
});

describe('Why a decision waits when Releases did not run out', () => {
	const box = (reason: string, why: Decision['why'] = 'ran_out') => {
		const { body } = render(DecisionPanel, { props: { items: [{ ...base, why, reason, has_copy: false }] } });
		return body.split('data-testid="decision-why-box"')[1]?.split('</div>')[0];
	};
	const outside = "The Downloader already has this torrent outside HolyArrs, and Show only HolyArrs items is on: move it to HolyArrs's category there, or turn that setting off.";
	const own: [Decision['why'], string][] = [
		['not_sent', 'No Usenet Downloader is set up.'],
		['not_sent', 'No torrent Downloader is set up.'],
		['not_sent', 'Automatic downloads are off.'],
		['not_sent', outside],
		['other', 'Send abandoned; inspect the Downloader before choosing another Release.'],
		['other', 'The search stopped before it finished.'],
		['not_sent', 'This earlier torrent is still paused in qBittorrent. Resume it there and try again, or choose another Release.'],
		['other', 'A reason no one sorted yet.']
	];
	it.each(own)('%s: says %s', (why, reason) => {
		expect(box(reason, why)).toContain(reason);
		expect(box(reason, why)).not.toContain('ran out of Releases');
		expect(box(reason, why)).not.toContain('check the tags');
	});
	it.each(['The download failed and no other Release passed the Pick rules (3 found, 3 refused).', 'Searched again and no Release passed the Pick rules (0 found, 0 refused).', ''])('still says HolyArrs ran out for "%s"', (reason) => {
		expect(box(reason)).toContain('ran out of Releases');
	});
	it('names every reason of a pack whose episodes wait for different ones, each once', () => {
		const ep = (slot_id: number, why: Decision['why'], reason: string) => ({ ...base, slot_id, kind: 'show', why, reason, has_copy: false, download_id: 7, pack_slot_ids: [1, 2, 3] }) as Decision;
		const ranOut = 'Searched again and no Release passed the Pick rules (0 found, 0 refused).';
		const { body } = render(DecisionPanel, { props: { items: [ep(1, 'other', 'The search stopped before it finished.'), ep(2, 'ran_out', ranOut), ep(3, 'ran_out', ranOut)] } });
		const pack = body.split('data-testid="decision-why-box"')[1]?.split('</div>')[0] ?? '';
		expect(pack).toContain('The search stopped before it finished.');
		expect(pack.split('HolyArrs ran out of Releases')).toHaveLength(2);
	});
	it('says these reasons in the picked language', () => {
		const { value, words } = lang;
		const keys = own.slice(0, 7).map(([why, reason]) => {
			const bare = reason.slice(0, -1).toLowerCase();
			return { why, reason, key: Object.entries(serverLines).find(([, line]) => line.toLowerCase() === bare)?.[0] ?? '' };
		});
		try {
			lang.value = 'de';
			lang.words = { ...words, ...Object.fromEntries(keys.map(({ key }, i) => [key, `Grund ${i}`])) };
			keys.forEach(({ why, reason }, i) => expect(box(reason, why)).toContain(`Grund ${i}`));
		} finally {
			lang.value = value;
			lang.words = words;
		}
	});
});

describe('A download a plugin held', () => {
	const held = (o: Partial<Decision>) => ({ ...base, download_id: 7, has_copy: false, reason: 'Held for review by a plugin: checker: look at this.', ...o }) as Decision;
	const first = (html: string) => /class="ui-btn primary[^>]*>([\s\S]*?)<\/button>/.exec(html)?.[1]?.replace(/<[^>]*>/g, '').trim();
	it('leads with Import anyway on an episode and on a whole album', () => {
		expect(first(render(DecisionPanel, { props: { items: [held({ kind: 'show' })] } }).body)).toBe('Import anyway');
		const track = held({ kind: 'artist', album: 'First Light', pack_slot_ids: [1, 2] });
		expect(first(render(DecisionPanel, { props: { items: [track, { ...track, slot_id: 2 }] } }).body)).toBe('Import anyway');
	});
	it('keeps Import this file first on a movie with one video, with Import anyway beside it', () => {
		const { body } = render(DecisionPanel, { props: { items: [held({ import_file: 'a.mkv' })] } });
		expect(first(body)).toBe('Import this file');
		expect(body).toContain('Import anyway');
		expect(body).not.toContain('Import again');
	});
});

// #3103: the path pair is added in Settings first, so that link leads on a movie, an episode and an album.
describe('A download in a folder HolyArrs does not read', () => {
	const reason = "HolyArrs doesn't read the folder this download is saved in: /data/media/music; add a path pair for it or for a folder above it in Settings › Downloaders, or press Test there, then import again.";
	const buttons = (html: string) => [...html.matchAll(/<(a|button)[^>]*class="ui-btn (primary|secondary)[^>]*>([\s\S]*?)<\/\1>/g)].map((m) => `${m[2]}: ${m[3].replace(/<[^>]*>/g, '').trim()}`);
	it('names the folder and leads to the Downloaders, with Import again beside it', () => {
		const { body } = render(DecisionPanel, { props: { items: [{ ...base, download_id: 7, reason, has_copy: false }] } });
		expect(body.split('data-testid="decision-reason"')[1]).toContain('/data/media/music');
		expect(body).toMatch(/href="[^"]*\/settings\/downloaders"/);
		expect(buttons(body)).toEqual(['primary: Open Downloaders', 'secondary: Import again']);
	});
	it('does the same on the card of a whole album', () => {
		const track = { ...base, kind: 'artist', album: 'First Light', download_id: 7, reason, has_copy: false, pack_slot_ids: [1, 2] } as Decision;
		const { body } = render(DecisionPanel, { props: { items: [track, { ...track, slot_id: 2 }] } });
		const head = body.split('data-testid="decision-pack"')[1]?.split('class="subs')[0] ?? '';
		expect(buttons(head)).toEqual(['primary: Open Downloaders', 'secondary: Import again']);
	});
});
