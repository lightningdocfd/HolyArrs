import { describe, expect, it, vi } from 'vitest';
import { render } from 'svelte/server';

vi.mock('$app/state', () => ({ page: { url: new URL('http://localhost/downloads') } }));
import DlTabsView from './DlTabsView.svelte';
import type { PaneDetail } from './pane-detail.svelte.ts';
import type { PaneTab } from './pane-facts.ts';
import type { DownloadRow } from '../core/types.ts';

const file = (index: number, name: string, priority: number) => ({ index, name, size: 100, progress: 0.5, priority });
const tracker = { url: 'https://tracker.example', tier: 0, status: 'working', message: '', seeds: 4, peers: 1, next_check: 60, ref: 'r1' };

function tab(name: PaneTab, kind: string, files = [file(0, 'Show/a.mkv', 1), file(1, 'Show/b.mkv', 0)], trackers: object[] = [tracker]): string {
	const r = { id: 7, protocol: 'torrent', downloader_kind: kind, downloader_id: 2, hash: 'a'.repeat(40), progress: 0.5, state: 'downloading' } as unknown as DownloadRow;
	const pane = { det: { id: 7, files, trackers, peers: [] }, fq: '', fsel: new Set(['Show/a.mkv']), sel: {}, closed: {}, filesBusy: false, trBusy: false, trAdd: '', prioWait: null } as unknown as PaneDetail;
	return render(DlTabsView, { props: { r, tab: name, pane, importOf: new Map(), watch: false, mayEdit: () => true } }).body;
}
const controls = (body: string) => body.match(/<(?:select|input type="checkbox")[^>]*>/g) ?? [];

describe('the Files and Trackers tabs', () => {
	it('lets qBittorrent and a plugin choose files and edit trackers', () => {
		for (const kind of ['qbittorrent', 'plugin-torrent', 'holyarrs-torrent']) {
			const body = tab('Files', kind);
			expect(controls(body).length).toBeGreaterThan(3);
			expect(controls(body).filter((c) => c.includes('disabled'))).toEqual([]);
			expect(body).toContain('data-testid="dl-files-prio-0"');
			expect(tab('Trackers', kind)).toContain('data-testid="dl-tracker-edit"');
		}
	});
	it('shows Transmission files and trackers without offering a change it refuses', () => {
		const body = tab('Files', 'transmission');
		expect(body).toContain('b.mkv');
		expect(controls(body).length).toBeGreaterThan(3);
		expect(controls(body).filter((c) => !c.includes('disabled'))).toEqual([]);
		expect(body).not.toContain('data-testid="dl-files-prio-0"');
		const one = controls(tab('Files', 'transmission', [file(0, 'film.mkv', 1)]));
		expect(one.length).toBe(1);
		expect(one[0]).toContain('disabled');
		const trackers = tab('Trackers', 'transmission');
		expect(trackers).toContain('https://tracker.example');
		expect(trackers).not.toContain('data-testid="dl-tracker-edit"');
	});
	it('shows a file Transmission holds at low priority as Low, and offers Low nowhere else', () => {
		expect(tab('Files', 'transmission', [file(0, 'film.mkv', -1)])).toMatch(/<option value="-1" selected[^>]*>Low</);
		expect(tab('Files', 'qbittorrent')).not.toContain('value="-1"');
	});
	it('shows a dash for a count the tracker has not said, and keeps a real zero', () => {
		const silent = { ...tracker, seeds: -1, peers: -1 };
		expect(tab('Trackers', 'transmission', [], [silent]).match(/<td class="c-num[^"]*">–<\/td>/g)?.length).toBe(2);
		expect(tab('Trackers', 'transmission', [], [{ ...tracker, seeds: 0 }])).toMatch(/<td class="c-num[^"]*">0<\/td>/);
	});
});
