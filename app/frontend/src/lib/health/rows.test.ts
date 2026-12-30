import { describe, expect, it } from 'vitest';
import { lang } from '../core/i18n/i18n.svelte.ts';
import { realTime, buildRows, groupRows, headline, jobTone, linkId, everyKind, needsAttention, mergeCopies } from './rows.ts';
import { lastRan, nextRun, type ScheduleRow } from './schedules.ts';
import type { StageState } from './types.ts';
import type { HealthCheck } from '../core/types.ts';

const link = (kind: StageState['kind'], id: number, state: StageState['state'], name = `${kind} ${id}`): StageState => ({
	key: `link:${kind}:${id}`, kind, name, state, reason: state === 'failed' ? "Can't reach it" : '', since: '2026-11-02T09:00:00Z', stuck: false, restarts: 0
});
const job = (o: Partial<ScheduleRow>): ScheduleRow => ({
	kind: 'refresh', label: 'Refresh titles', about: '', every_s: 3600, min_s: 60, max_s: 86400, step_s: 60, enabled: true, state: 'waiting', part: '', ...o
});
const NOW = Date.parse('2026-11-02T10:00:00Z');

describe('status rows', () => {
	it('shows a Downloader warning check on its row (#443)', () => {
		const msg = 'Downloader qBittorrent answers, but every download on it stopped at the same time.';
		const rows = buildRows({ states: [link('downloader', 1, 'running')], checks: [{ key: 'downloader:1', kind: 'downloader', subject: 'qBittorrent', state: 'warning', message: msg } as never] });
		const r = rows.find((x) => x.key === 'link:downloader:1');
		expect(r?.tone).toBe('wait');
		expect(r?.reason).toContain('stopped at the same time');
		expect(needsAttention(rows).length).toBe(1);
	});

	it('reads ids from link keys', () => {
		expect(linkId('link:source:3')).toBe(3);
		expect(linkId('stage:x')).toBeNull();
	});

	it('groups in the fixed order and leaves stages and parts out', () => {
		const rows = buildRows({
			states: [link('downloader', 1, 'running'), link('source', 2, 'failed'), { ...link('stage', 9, 'running'), key: 'stage:x' }],
			metadataUp: true,
			schedules: [job({ last_run: '2026-11-02T09:30:00Z', last_job: 'done', next_run: '2026-11-02T10:30:00Z' })],
			now: NOW
		});
		expect(groupRows(rows).map((g) => g.id)).toEqual(['sources', 'downloaders', 'metadata', 'jobs']);
		expect(rows.find((r) => r.group === 'sources')?.check).toEqual({ kind: 'source', id: 2 });
	});

	it('puts broken first, then warnings, never off', () => {
		const rows = buildRows({ states: [link('source', 1, 'retrying'), link('source', 2, 'off'), link('downloader', 3, 'failed')] });
		expect(needsAttention(rows).map((r) => r.key)).toEqual(['link:downloader:3', 'link:source:1']);
	});

	it('says job results plainly', () => {
		expect(jobTone(job({ last_job: 'failed', last_job_error: 'timed out' }), NOW)).toMatchObject({ word: 'Failed', reason: 'timed out' });
		expect(jobTone(job({}), NOW).word).toBe('Not run yet');
		// A run by hand leaves last_run alone but ends a Job.
		expect(jobTone(job({ last_job: 'done', last_job_ended: '2026-11-02T09:59:00Z' }), NOW).word).toBe('OK');
		expect(buildRows({ schedules: [job({ last_job: 'done', last_job_ended: '2026-11-02T09:59:00Z' })] })[0].lastRun).toBe('2026-11-02T09:59:00Z');
		expect(lastRan({ last_run: '2026-11-02T10:00:00Z', last_job_ended: '2026-11-02T09:00:00Z' })).toBe('2026-11-02T10:00:00Z');
		expect(jobTone(job({ last_run: '2026-11-02T08:00:00Z', next_run: '2026-11-02T09:00:00Z' }), NOW).word).toBe('Late');
		expect(jobTone(job({ enabled: false }), NOW)).toMatchObject({ tone: 'idle', word: 'Turned off' });
		expect(jobTone(job({ state: 'part_off' }), NOW).word).toBe('Part is off');
		expect(jobTone(job({ state: 'safe_mode' }), NOW).word).toBe('Safe mode');
		// A check that found nothing to do counts as seen, with its reason.
		expect(jobTone(job({ kind: 'sync_plex_watchlists', last_checked: '2026-11-02T09:59:00Z', last_skip: 'setting_off' }), NOW)).toMatchObject({ tone: 'ok', word: 'OK', reason: 'Off: turn on Request from Plex watchlists in Requests' });
		expect(buildRows({ schedules: [job({ last_checked: '2026-11-02T09:59:00Z', last_skip: 'nothing' })] })[0].lastRun).toBe('2026-11-02T09:59:00Z');
	});

	it('builds list and alert rows from their last error', () => {
		const rows = buildRows({
			lists: [{ id: 1, name: 'Top', enabled: true, last_error: 'not found', last_result: '' } as never],
			alerts: [{ id: 2, name: 'Discord', enabled: true, last_sent_at: '2026-11-02T09:00:00Z' } as never, { id: 3, name: 'Mail', enabled: true } as never]
		});
		expect(rows.map((r) => [r.key, r.word, r.tone])).toEqual([['list:1', 'Broken', 'fail'], ['alert:2', 'Working', 'ok'], ['alert:3', 'Not sent yet', 'idle']]);
		expect(buildRows({ metadataUp: false })[0].word).toBe('Broken');
		// Down, but movie and show lookups go on with the owner's own TMDB key.
		const own = buildRows({ metadataUp: false, metadataOwnKey: true })[0];
		expect([own.tone, own.reason]).toEqual(['wait', 'Movie and show lookups use your own TMDB key until it answers again.']);
	});

	it('names health checks once and keeps updates out of Storage', () => {
		const chk = (kind: string, subject: string) => ({ key: kind, kind, subject, state: 'error', message: 'x' }) as never;
		const rows = buildRows({ checks: [chk('backups', 'Backups'), chk('update', 'HolyArrs 1.2.3'), chk('disk_space', 'Movies')] });
		expect(rows.map((r) => [r.name, r.group])).toEqual([['Backups', 'library'], ['HolyArrs 1.2.3', 'app'], ['Free space Movies', 'library']]);
		expect(groupRows(rows).map((g) => g.label)).toEqual(['Storage', 'Updates']);
	});

	it('lists free space on the config disk, so a member sent here from Home sees it', () => {
		const rows = buildRows({ checks: [{ key: 'config_disk', kind: 'config_disk', subject: 'Config folder', state: 'error', message: 'Only 100 MB are free' } as never] });
		expect(rows.map((r) => [r.name, r.group, r.tone, r.reason])).toEqual([['Config folder space', 'library', 'fail', 'Only 100 MB are free']]);
	});

	it('shows the /config mapping error and waiting downloads, and counts them', () => {
		const rows = buildRows({
			checks: [
				{ key: 'config_folder', kind: 'config_folder', subject: 'Config folder', state: 'error', message: '/config is not mapped' } as never,
				{ key: 'waiting_downloads', kind: 'waiting_downloads', subject: 'Downloads', state: 'warning', message: '2 downloads wait' } as never
			]
		});
		expect(rows.map((r) => [r.name, r.group, r.tone, r.reason])).toEqual([
			['Config folder mapping', 'library', 'fail', 'Make a backup first and download it. Then map /config to a folder in your container settings, start HolyArrs and restore the backup.'],
			['Downloads waiting for files', 'library', 'wait', '2 downloads wait']
		]);
		expect(rows[0].fix).toBe('/settings/backups');
		expect(rows[1].fix).toBe('/downloads?show=waiting.paused');
		expect(headline(rows)).toBe('2 checks need attention');
	});

	it('shows imported downloads waiting to be cleared, fixed on Downloads', () => {
		const rows = buildRows({
			checks: [{ key: 'clear_waiting', kind: 'clear_waiting', subject: 'Downloads', state: 'warning', message: '1 imported download is still waiting to be cleared' } as never]
		});
		expect(rows.map((r) => [r.name, r.group, r.tone, r.reason, r.fix])).toEqual([
			['Imported downloads still in a Downloader', 'library', 'wait', '1 imported download is still waiting to be cleared', '/downloads']
		]);
	});

	it('names the Downloader with no save folder, fixed in Settings > Downloaders', () => {
		const rows = buildRows({
			checks: [{ key: 'save_folder:2', kind: 'save_folder', subject: 'SABnzbd', state: 'warning', message: 'SABnzbd has no save folder set' } as never]
		});
		expect(rows.map((r) => [r.name, r.group, r.tone, r.reason, r.fix])).toEqual([
			['Save folder for SABnzbd', 'downloaders', 'wait', "SABnzbd has no save folder set, so HolyArrs can't import its finished downloads. Add a path pair in Settings › Downloaders.", '/settings/downloaders']
		]);
	});

	it('warns when the Indexers find downloads no Downloader can take', () => {
		const rows = buildRows({
			checks: [
				{ key: 'no_downloader:usenet', kind: 'no_downloader', subject: 'usenet', state: 'warning', message: 'x' } as never,
				{ key: 'no_downloader:torrent', kind: 'no_downloader', subject: 'torrent', state: 'ok', message: '' } as never
			]
		});
		expect(rows.map((r) => [r.name, r.group, r.tone, r.reason, r.fix])).toEqual([
			['Usenet Downloader', 'downloaders', 'wait', 'Your Indexers find Usenet downloads, but no Usenet Downloader is set up, so none can be sent. Add one in Settings › Downloaders.', '/settings/downloaders']
		]);
	});

	it('names the network a plugin brings when its Downloader is missing', () => {
		const rows = buildRows({
			checks: [{ key: 'no_downloader:soulseek', kind: 'no_downloader', subject: 'soulseek', state: 'warning', message: 'Sources find soulseek downloads, but no soulseek Downloader is set up, so none can be sent' } as never]
		});
		expect(rows.map((r) => r.name)).toEqual(['Downloader Soulseek']);
		expect(rows[0].reason).toContain('no soulseek Downloader is set up');
	});

	it('shows no Downloader-group check row when it passes, so it never looks like a Downloader (#413)', () => {
		const rows = buildRows({
			states: [link('downloader', 1, 'running')],
			checks: [
				{ key: 'no_downloader:torrent', kind: 'no_downloader', subject: 'torrent', state: 'ok', message: '' } as never,
				{ key: 'save_folder:1', kind: 'save_folder', subject: 'qBittorrent', state: 'ok', message: '' } as never,
				{ key: 'same_downloader:1', kind: 'same_downloader', subject: 'qBittorrent', state: 'ok', message: '' } as never,
				{ key: 'save_folder:2', kind: 'save_folder', subject: 'SABnzbd', state: 'warning', message: '' } as never
			]
		});
		expect(rows.filter((r) => r.group === 'downloaders').map((r) => r.key)).toEqual(['link:downloader:1', 'save_folder:2']);
	});

	it('names a Downloader added twice, fixed in Settings > Downloaders', () => {
		const rows = buildRows({
			checks: [{ key: 'same_downloader:2', kind: 'same_downloader', subject: 'SABnzbd (moved)', state: 'warning', message: 'SABnzbd (moved) reaches the same app as SABnzbd' } as never]
		});
		expect(rows.map((r) => [r.name, r.group, r.tone, r.reason, r.fix])).toEqual([
			['Added twice: SABnzbd (moved)', 'downloaders', 'wait', 'SABnzbd (moved) reaches the same download app as another Downloader, so its downloads can show twice. Remove one in Settings › Downloaders.', '/settings/downloaders']
		]);
	});

	it('names the category two fenced Downloaders share instead of saying to remove one (#952)', () => {
		const rows = buildRows({
			checks: [{ key: 'same_downloader:2', kind: 'same_downloader', subject: 'qBittorrent - Anime', state: 'warning', message: 'qBittorrent - Anime and qBittorrent both use the category "music", so downloads in it can show twice. Give qBittorrent - Anime its own category in Settings > Downloaders' } as never]
		});
		expect(rows.map((r) => r.reason)).toEqual(['qBittorrent - Anime and another Downloader both use the category "music", so downloads in it can show twice. Give qBittorrent - Anime its own category in Settings › Downloaders.']);
	});

	it('shows an unconfirmed send on its Downloader, fixed in Settings > Downloaders', () => {
		const message = `HolyArrs can't tell whether Lab got 1 download. Look in Lab, then press Give up on it in Settings > Downloaders. A download already there stays`;
		const rows = buildRows({ checks: [{ key: 'unconfirmed_send:1', kind: 'unconfirmed_send', subject: 'Lab', state: 'warning', message } as never] });
		expect(rows.map((r) => [r.name, r.group, r.tone, r.reason, r.fix])).toEqual([['Not confirmed: Lab', 'downloaders', 'wait', message, '/settings/downloaders']]);
	});

	it('does not count a starting part as a problem', () => {
		expect(needsAttention(buildRows({ states: [link('source', 1, 'starting')] }))).toEqual([]);
	});

	it('writes the summary lines', () => {
		const rows = buildRows({ states: [link('source', 1, 'running'), link('source', 2, 'running'), link('source', 3, 'failed'), link('source', 4, 'off')] });
		expect(headline(rows)).toBe('1 check needs attention');
		expect(headline(buildRows({ states: [link('source', 1, 'running')] }))).toBe('Everything is working');
		expect(headline([])).toBe('No sources or downloaders added yet');
		expect(headline([], false)).toBe('No problems found');
	});

	it('says how late an overdue job is', () => {
		expect(nextRun('2026-11-02T09:35:00Z', NOW)).toBe('due 25 min ago');
		expect(nextRun('2026-11-02T09:59:40Z', NOW)).toBe('now');
		expect(nextRun('2026-11-02T10:30:00Z', NOW)).toBe('in 30 min');
	});

	it('drops empty server times', () => {
		expect(realTime('0001-01-01T00:00:00Z')).toBeUndefined();
		expect(realTime('2026-11-02T09:00:00Z')).toBe('2026-11-02T09:00:00Z');
	});

	it('keeps every kind of part, empty ones included', () => {
		const ks = everyKind([{ id: 'downloaders', label: 'Downloaders', rows: [] }]);
		expect(ks.map((k) => k.label)).toEqual(['Indexers', 'Downloaders', 'Media servers', 'Subtitle sites', 'Outside lists', 'Alerts', 'Metadata server']);
		expect(ks.map((k) => k.id)).toEqual(['sources', 'downloaders', 'media', 'subtitles', 'lists', 'alerts', 'metadata']);
		expect(ks.every((k) => Array.isArray(k.rows))).toBe(true);
	});
});

// #2053: the server's check lines, and no "Copias Backups".
describe('checks in the picked language', () => {
	it('translates the key kit line and says Backups once', () => {
		const start = { value: lang.value, words: lang.words };
		lang.value = 'es';
		lang.words = { ...start.words, 'health.check.backups': 'Copias', 'server.health.download-your-key-kit-backups-don': 'Descarga tu kit de claves' };
		const [r] = buildRows({ checks: [{ key: 'backups:key', kind: 'backups', subject: 'Backups', state: 'warning', message: "Download your key kit: Backups don't include the master key" } as HealthCheck] });
		Object.assign(lang, start);
		expect([r.name, r.reason]).toEqual(['Copias', 'Descarga tu kit de claves']);
	});
});

describe('library folders that copy', () => {
	const check = (id: number, message: string) => ({ key: `library_folder:${id}`, kind: 'library_folder', subject: `/m${id}`, state: 'warning', message }) as never;
	const failed = (id: number) => check(id, `Library folder /m${id} is on another disk or mount than the downloads, so imports are copied, not hardlinked`);
	const untested = (id: number) => check(id, `Library folder /m${id}: hardlinks from downloads could not be tested, so imports may be copied (cannot write in /dl)`);
	const items = (...checks: never[]) => mergeCopies(needsAttention(buildRows({ checks })));

	it('keeps untested folders as their own lines', () => {
		const out = items(failed(1), untested(2), untested(3));
		expect(out.map((i) => i.row.key)).toEqual(['library_folder:1', 'library_folder:2', 'library_folder:3']);
		expect(out.every((i) => !i.merged)).toBe(true);
		expect(out.map((i) => i.row.copies)).toEqual([1, 2, 3]);
	});

	it('merges only the folders whose link failed', () => {
		const out = items(failed(1), untested(2), failed(3));
		expect(out.map((i) => i.merged?.map((r) => r.copies))).toEqual([[1, 3], undefined]);
		expect(out[1].row.key).toBe('library_folder:2');
	});
});
