import { hideDropsImport } from './downloaders.ts';
import { hideJobs, hidesOnly, mayRemove, paneKeys, removedWords, rowItems, skippedWords } from './rowmenu.ts';
import { describe, expect, it } from 'vitest';

const tor = { can_act: true, protocol: 'torrent', downloader_kind: 'qbittorrent', downloader_id: 1, hash: 'h', phase: 'downloading', state: 'downloading' };

describe('row actions menu', () => {
	it('gives a live torrent pause, queue moves and remove', () => {
		expect(rowItems(tor)).toEqual(['pause', 'up', 'down', 'top', 'bottom', 'remove']);
	});
	it('offers Resume on a paused row', () => {
		expect(rowItems({ ...tor, state: 'paused' })[0]).toBe('resume');
	});
	it('adds Open in Library for matched rows only', () => {
		expect(rowItems({ ...tor, title_id: 4 })).toContain('library');
		expect(rowItems({ ...tor, title_id: 4, outside: true })).not.toContain('library');
		expect(rowItems({ ...tor, title_id: 4, outside: true, linked: true })).toContain('library');
	});
	it('gives a failed Usenet job Try again but no pause or queue moves', () => {
		const job = { can_act: true, protocol: 'usenet', downloader_kind: 'sabnzbd', downloader_id: 2, hash: 'n', client_item: true, outside: true, phase: 'failed' };
		expect(rowItems(job)).toEqual(['retry', 'remove']);
	});
	it('gives a live SABnzbd or NZBGet job pause, queue moves, priority and remove', () => {
		for (const kind of ['sabnzbd', 'nzbget'])
			expect(rowItems({ can_act: true, protocol: 'usenet', downloader_kind: kind, downloader_id: 2, hash: 'n', phase: 'downloading' })).toEqual(['pause', 'up', 'down', 'top', 'bottom', 'priority', 'remove']);
		expect(rowItems({ can_act: true, protocol: 'usenet', downloader_kind: 'nzbget', downloader_id: 2, hash: 'nzbid-4', phase: 'paused', state: 'paused' })[0]).toBe('resume');
	});
	it('keeps queue moves and priority off finished Usenet jobs', () => {
		expect(rowItems({ can_act: true, protocol: 'usenet', downloader_kind: 'nzbget', downloader_id: 2, hash: 'n', phase: 'done' })).toEqual(['remove']);
		expect(rowItems({ can_act: false, protocol: 'usenet', downloader_kind: 'sabnzbd', downloader_id: 2, hash: 'n', phase: 'downloading' })).toEqual([]);
	});
	it('keeps Transmission rows to remove', () => {
		expect(rowItems({ ...tor, downloader_kind: 'transmission' })).toEqual(['remove']);
	});
	it('gives rTorrent rows pause or resume and remove only', () => {
		expect(rowItems({ ...tor, downloader_kind: 'rtorrent' })).toEqual(['pause', 'remove']);
		expect(rowItems({ ...tor, downloader_kind: 'rtorrent', state: 'paused' })).toEqual(['resume', 'remove']);
		expect(rowItems({ ...tor, downloader_kind: 'rtorrent', can_act: false })).toEqual([]);
	});
	it('gives aria2 rows pause or resume and remove only', () => {
		expect(rowItems({ ...tor, downloader_kind: 'aria2' })).toEqual(['pause', 'remove']);
		expect(rowItems({ ...tor, downloader_kind: 'aria2', state: 'paused' })).toEqual(['resume', 'remove']);
		expect(rowItems({ ...tor, downloader_kind: 'aria2', can_act: false })).toEqual([]);
	});
	it('offers Import files by hand on a refused import whose folder is known', () => {
		expect(rowItems({ ...tor, can_act: false, title_id: 4, phase: 'import_refused', import_folder: '/data/Salt.Choir' })).toEqual(['byhand', 'library']);
		expect(rowItems({ ...tor, can_act: false, title_id: 4, phase: 'import_refused' })).toEqual(['library']);
	});
	it('never offers a client change on a read-only row', () => {
		expect(rowItems({ ...tor, can_act: false, title_id: 4 })).toEqual(['library']);
		expect(rowItems({ ...tor, can_act: false })).toEqual([]);
	});
});

describe('pane menu keys', () => {
	it('leaves Remove to the pane button for the open row', () => {
		expect(paneKeys(tor)).not.toContain('remove');
	});
	it('keeps Remove in a copy menu in the Trackers list', () => {
		expect(paneKeys(tor, true)).toContain('remove');
	});
	it('gives a copy no Remove where the row may not be removed', () => {
		expect(paneKeys({ ...tor, client_locked: true }, true)).not.toContain('remove');
		expect(paneKeys({ ...tor, can_act: false }, true)).not.toContain('remove');
	});
});

describe('Remove with some rows left out', () => {
	const mine = { can_act: true, client_locked: false };
	const locked = { can_act: true, client_locked: true };
	it('says nothing when every row can go', () => {
		expect(skippedWords([mine, mine], [mine, mine])).toBe('');
	});
	it('names a read-only Downloader when that is why rows were left out', () => {
		expect(skippedWords([mine, locked, locked], [mine])).toContain('read-only');
	});
	it('falls back to a plain reason for other rows', () => {
		const other = { can_act: false };
		expect(skippedWords([mine, other], [mine])).toContain("can't be removed");
	});
});

describe('Remove on a read-only Downloader (#2547)', () => {
	const done = { can_act: false, client_locked: true, hide_only: true, state: 'done', phase: 'done' };
	const running = { can_act: false, client_locked: true, hide_only: false, state: 'downloading', phase: 'downloading' };
	it('offers Remove on an ended job, which only hides it', () => {
		expect(mayRemove(done)).toBe(true);
		expect(hidesOnly(done)).toBe(true);
		expect(rowItems(done)).toContain('remove');
	});
	it('still refuses a running job', () => {
		expect(mayRemove(running)).toBe(false);
		expect(hidesOnly(running)).toBe(false);
	});
	it('a removed Downloader clears the record, not a hide', () => {
		expect(hidesOnly({ ...done, downloader_gone: true })).toBe(false);
	});
	it('keeps Remove, and nothing else, in a copy menu in the Trackers list', () => {
		expect(paneKeys({ ...done, title_id: 4, can_import: true }, true)).toEqual(['remove']);
		expect(paneKeys({ ...done, title_id: 4, can_import: true })).toEqual([]);
		expect(paneKeys(running, true)).toEqual([]);
	});
	it('hides 4100 jobs in calls of 1000, and one refused call keeps only its own rows', async () => {
		const jobs = Array.from({ length: 4100 }, (_, i) => ({ ...done, client_item: true, downloader_id: 2, hash: `h${i}` }));
		const sizes: number[] = [];
		const res = await hideJobs([...jobs, { ...running, client_item: true, downloader_id: 2, hash: 'run' }, { ...done, downloader_id: 2, hash: 'own' }], async (_, h) => {
			sizes.push(h.length);
			if (sizes.length === 2) throw new Error('no');
			return sizes.length === 1 ? { count: 998, running: 1 } : { count: h.length };
		});
		expect(sizes).toEqual([1000, 1000, 1000, 1000, 100]);
		expect(res.skipped).toBe(2);
		expect(res.running).toBe(1);
		expect(res.failed).toEqual(jobs.slice(1000, 2000));
		expect(res.errors).toHaveLength(1);
	});
	it('asks each Downloader for its own jobs', async () => {
		const asked: [number, string[]][] = [];
		const job = (downloader_id: number, hash: string) => ({ ...done, client_item: true, downloader_id, hash });
		await hideJobs([job(2, 'a'), job(3, 'b'), job(2, 'c')], async (id, h) => (asked.push([id, h]), undefined));
		expect(asked).toEqual([[2, ['a', 'c']], [3, ['b']]]);
	});
	it('warns only when hiding ends an import that has not happened', () => {
		const own = { ...done, state: 'finished', phase: 'waiting_to_import', client_item: false, protocol: 'torrent', downloader: 'Q' } as Parameters<typeof hideDropsImport>[0];
		expect(hideDropsImport(own)).toBe(true);
		expect(hideDropsImport({ ...own, phase: 'done' })).toBe(false);
		expect(hideDropsImport({ ...own, client_item: true })).toBe(false);
		expect(hideDropsImport({ ...own, state: 'failed', phase: 'failed' })).toBe(false);
		expect(hideDropsImport({ ...own, hide_only: false })).toBe(false);
	});
	it('never calls a hidden job removed', () => {
		expect(removedWords(100, 4000)).toEqual(['100 downloads removed', '4000 downloads hidden']);
		expect(removedWords(0, 3)).toEqual(['3 downloads hidden']);
		expect(removedWords(2, 0)).toEqual(['2 downloads removed']);
		expect(removedWords(1, 0)).toHaveLength(1);
		expect(removedWords(0, 1)).toHaveLength(1);
		expect(removedWords(0, 0)).toEqual([]);
	});
	it('names the running ones left out of a select-all', () => {
		expect(skippedWords([done, running], [done])).toContain('still running');
	});
});
