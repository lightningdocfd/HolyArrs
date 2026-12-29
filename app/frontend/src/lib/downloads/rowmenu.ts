import { t } from '#lib/core/i18n/i18n.svelte.ts';
import { controllable, pausable, retryable } from './usenet.ts';
import { protocolOf } from './size.ts';

/** One entry in a row's ⋯ menu; the page maps each key to its handler. */
export type RowItem = 'pause' | 'resume' | 'retry' | 'up' | 'down' | 'top' | 'bottom' | 'priority' | 'import' | 'byhand' | 'library' | 'remove';

export type Priority = (typeof PRIORITIES)[number]['key'];

type RowBits = Parameters<typeof retryable>[0] & {
	can_act?: boolean;
	client_locked?: boolean;
	hide_only?: boolean;
	downloader_gone?: boolean;
	can_import?: boolean;
	import_folder?: string;
	state?: string;
	protocol?: string;

	downloader_kind?: string;
	downloader_id?: number;
	hash?: string;
	client_item?: boolean;
	title_id?: number;
	linked?: boolean;
	outside?: boolean;
};

/** What the details pane's ⋯ adds beyond the row's list. */
export type PaneExtra = 'recheck' | 'reannounce' | 'force' | 'steer' | 'fail';

/** The Usenet priorities the server takes, in menu order. */
export const PRIORITIES = [
	{ key: 'low', get label() { return t('downloads.priority.low'); } },
	{ key: 'normal', get label() { return t('downloads.priority.normal'); } },
	{ key: 'high', get label() { return t('downloads.priority.high'); } },
	{ key: 'force', get label() { return t('downloads.priority.force'); } }
] as const;

// A Usenet job still in a SABnzbd or NZBGet queue takes order and priority.
const QUEUED = new Set(['waiting', 'downloading', 'paused', 'stalled']);

/** Whether a row is a Usenet job still in its client's queue. */
export function usenetQueued(r: { protocol?: string; downloader_kind?: string; phase?: string; downloader_id?: number; hash?: string }): boolean {
	return r.protocol === 'usenet' && (r.downloader_kind === 'sabnzbd' || r.downloader_kind === 'nzbget') && !!r.downloader_id && !!r.hash && QUEUED.has(r.phase ?? '');
}

/** Lists what a row's ⋯ menu offers, in order. A read-only row (can_act false) gets only Open in Library. Queue moves are qBittorrent torrents (the client bulk call) and SABnzbd or NZBGet jobs. */
/** HolyArrs may change this row in its Downloader, not only its own records. */
export const clientOk = (r: { can_act?: boolean; client_locked?: boolean }) => !!r.can_act && !r.client_locked;

/** Whether Remove is offered. On a locked row only when it ends just HolyArrs' own record (its Downloader is gone, or the download failed): or the job ended (hide_only: Remove then only hides it). A running one would go to the read-only Downloader, which refuses it. */
export const mayRemove = (r: { can_act?: boolean; client_locked?: boolean; downloader_gone?: boolean; state?: string; hide_only?: boolean }) => !!r.hide_only || (!!r.can_act && (!r.client_locked || !!r.downloader_gone || r.state === 'failed'));

/** Whether Remove only hides the row: its read-only Downloader keeps the job (#2547). */
export const hidesOnly = (r: { hide_only?: boolean; downloader_gone?: boolean }) => !!r.hide_only && !r.downloader_gone;

type HideRow = { client_item?: boolean; hide_only?: boolean; downloader_gone?: boolean; downloader_id?: number; hash?: string };

/** Hides the ended jobs of read-only Downloaders among rows (all client jobs when leave: they stay in their Downloader), 1000 to a call. skipped counts jobs the server left alone (gone from the Downloader, or running again), running those that run again. */
export async function hideJobs<T extends HideRow>(rows: T[], send: (downloader: number, hashes: string[]) => Promise<{ count?: number; running?: number } | undefined>, leave = false): Promise<{ skipped: number; running: number; failed: T[]; errors: unknown[] }> {
	const out = { skipped: 0, running: 0, failed: [] as T[], errors: [] as unknown[] };
	const by = new Map<number, T[]>();
	for (const r of rows) {
		if (!r.client_item || !(leave || hidesOnly(r)) || !r.downloader_id || !r.hash) continue;
		const mine = by.get(r.downloader_id);
		if (mine) mine.push(r);
		else by.set(r.downloader_id, [r]);
	}
	for (const [id, mine] of by) {
		for (let i = 0; i < mine.length; i += 1000) {
			const part = mine.slice(i, i + 1000);
			try {
				const res = await send(id, part.map((r) => r.hash!));
				out.skipped += part.length - (res?.count ?? part.length);
				out.running += res?.running ?? 0;
			} catch (err) {
				out.errors.push(err);
				out.failed.push(...part);
			}
		}
	}
	return out;
}

/** What a Remove did, removed and hidden each with their own number: a hidden job is still in its Downloader. Nothing when neither happened. */
export function removedWords(removed: number, hidden: number): string[] {
	const out: string[] = [];
	if (removed > 0) out.push(removed > 1 ? t('downloads.page.nRemoved', { count: removed }) : t('downloads.page.removed'));
	if (hidden > 0) out.push(hidden > 1 ? t('downloads.page.nHidden', { count: hidden }) : t('downloads.page.hidden'));
	return out;
}

/** Why some ticked rows are left out of a Remove: '' when none are. A Downloader HolyArrs may not change is named, so a person knows to turn managing on (Select all would otherwise look like it only took some). */
export function skippedWords(asked: { can_act?: boolean; client_locked?: boolean; downloader_gone?: boolean; state?: string; hide_only?: boolean }[], ok: unknown[]): string {
	const kept = new Set(ok);
	const left = asked.filter((r) => !kept.has(r));
	if (!left.length) return '';
	return left.every((r) => r.client_locked) ? t('downloads.page.removeLocked', { count: left.length }) : t('downloads.page.removeNotFromHere', { count: left.length });
}

/** Whether the ⋯ menu opens with "HolyArrs cannot change this one": nothing in it changes the row's Downloader (read only, or no import or by-hand way on), so say why Pause and Remove are missing. */
export const saysCannotChange = (r: { can_act?: boolean; client_locked?: boolean; can_import?: boolean; import_folder?: string }) => (!r.can_act || !!r.client_locked) && !r.can_import && !r.import_folder;

/** Whether a locked row offers "Open Downloaders": the Downloader is still there and the person may change settings, where the "HolyArrs can change this Downloader" switch lives. */
export const opensDownloaders = (r: { client_locked?: boolean; downloader_gone?: boolean }, settings: boolean) => settings && !!r.client_locked && !r.downloader_gone;

export function rowItems(r: RowBits): RowItem[] {
	const out: RowItem[] = [];
	const lib = !!r.title_id && (!!r.linked || !r.outside);
	if (clientOk(r)) {
		if (pausable(r)) out.push(r.state === 'paused' ? 'resume' : 'pause');
		if (retryable(r)) out.push('retry');
		if (!!r.downloader_id && !!r.hash && r.protocol === 'torrent' && (!r.downloader_kind || r.downloader_kind === 'qbittorrent')) out.push('up', 'down', 'top', 'bottom');
		else if (usenetQueued(r)) out.push('up', 'down', 'top', 'bottom', 'priority');
	}
	// A finished download whose import never ran.
	if (r.can_import) out.push('import');
	// A refused import: the person can import its files by hand.
	if (r.import_folder) out.push('byhand');
	if (lib) out.push('library');
	if (mayRemove(r)) out.push('remove');
	return out;
}

/** Row items the pane shows as buttons, so its ⋯ menu leaves them out. */
export const PANE_BUTTONS = new Set<RowItem>(['pause', 'resume', 'retry', 'byhand', 'library', 'remove']);

/** The pane's ⋯ menu keys. A copy in the Trackers list has no Remove button of its own, so its menu keeps Remove, also when that only hides it (#2547). Any other row HolyArrs cannot act on gets none. */
export const paneKeys = (r: RowBits, copy = false) => rowItems(r).filter((k) => (copy && k === 'remove') || (!!r.can_act && !PANE_BUTTONS.has(k)));

/** Import files by hand, opened on a download's folder (as Review does). */
export const byHandPath = (folder: string) => `/library/import-files?path=${encodeURIComponent(folder)}`;

/** A torrent's checks (Check again, Ask trackers again), force start and its sheets when the page can steer it, and Mark failed when the page allows it. A read-only row gets none. */
export function paneExtras(r: RowBits, opts: { steer: boolean; fail: boolean }): PaneExtra[] {
	if (!r.can_act) return [];
	const out: PaneExtra[] = [];
	const torrent = protocolOf(r) === 'torrent';
	const client = clientOk(r);
	if (client && torrent && controllable(r.downloader_kind)) out.push('recheck', 'reannounce');
	// Force start and the sheets are qBittorrent calls; Transmission, Deluge, rTorrent and aria2 refuse them.
	if (client && torrent && controllable(r.downloader_kind) && opts.steer && !!r.downloader_id && !!r.hash) out.push('force', 'steer');
	if (opts.fail) out.push('fail');
	return out;
}
