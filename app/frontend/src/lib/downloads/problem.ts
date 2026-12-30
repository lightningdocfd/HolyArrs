// Picks the few words the Status cell shows after the status word when a download is at risk; the tooltip keeps the full line.
import { protocolOf } from './size.ts';
import { partialPack, stageOf } from './status-tabs.ts';
import type { DownloadRow } from '../core/types.ts';

/** `said` is the full reason, shown in place of the words `text` stands for. */
export type Problem = { text: string; tone: 'fail' | 'wait'; said?: string };

type Bits = Pick<DownloadRow, 'phase' | 'state' | 'progress' | 'text'> &
	Partial<Pick<DownloadRow, 'protocol' | 'downloader_kind' | 'tracker_problem' | 'availability' | 'seeds' | 'peers' | 'client_hint' | 'replaced' | 'pack' | 'reviewWhy'>>;

/** The message key that shows each problem's words in the picked language. */
export const PROBLEM_KEY: Record<string, string> = {
	'waiting for files': 'downloads.problem.waitingForFiles',
	'import blocked': 'downloads.problem.importBlocked',
	'missing articles': 'downloads.problem.missingArticles',
	'no full copy': 'downloads.problem.noFullCopy',
	'no peers': 'downloads.problem.noPeers',
	'downloader stopped': 'downloads.problem.downloaderStopped',
	'repair needed': 'downloads.problem.repairNeeded',
	repairing: 'downloads.step.repairing',
	'tracker error': 'downloads.tracker.error',
	'tracker warning': 'downloads.tracker.warning',
	'no tracker reply': 'downloads.tracker.announce'
};

/** A finished download whose files are still on their way: the server holds its decision while the importer tries again on its own. */
export function waitingForFiles(r: Pick<DownloadRow, 'phase' | 'text'>): boolean {
	return r.phase === 'waiting_to_import' && !!r.text?.startsWith('Waiting for the files to arrive;');
}

/** The row's visible reason, or null when nothing is wrong. A row in Review says why it waits, before what the Downloader last wrote; `text` keeps that for the tooltip. */
export function problem(r: Bits): Problem | null {
	const p = found(r);
	return r.reviewWhy && stageOf(r) === 'decide' ? { text: p?.text ?? 'import blocked', tone: 'fail', said: r.reviewWhy } : p;
}

function found(r: Bits): Problem | null {
	const stage = stageOf(r);
	if (stage === 'done' || stage === 'paused') return null;
	// The importer retries automatically while a finished download's files arrive.
	if (waitingForFiles(r)) return { text: 'waiting for files', tone: 'wait' };
	const failed = stage === 'failed';
	if (protocolOf(r) === 'usenet') {
		// SABnzbd and NZBGet fail or warning lines, already in plain words.
		const t = r.text ?? '';
		if (/article|missing|incomplete/i.test(t)) return { text: 'missing articles', tone: failed ? 'fail' : 'wait' };
		// A healthy job also says Verifying or Repairing; only a failed or failing line counts.
		if ((failed || /fail|error|need|unable|cannot/i.test(t)) && /repair|par2?\b|verif/i.test(t)) return { text: 'repair needed', tone: failed ? 'fail' : 'wait' };
		if (r.client_hint === 'repairing') return { text: 'repairing', tone: 'wait' };
	}
	if (r.phase === 'import_refused' || stage === 'decide') return { text: 'import blocked', tone: 'fail' };
	if (r.tracker_problem === 'error') return { text: 'tracker error', tone: 'fail' };
	if (r.tracker_problem === 'announce') return { text: 'no tracker reply', tone: 'wait' };
	// Every download on the Downloader stopped together: its connection, not this Release.
	if (stage === 'stalled' && /^every download on this downloader stopped/i.test(r.text ?? '')) return { text: 'downloader stopped', tone: 'wait' };
	// A season pack taken a few episodes at a time leaves the other files unwanted on purpose, so copies and peers say nothing.
	const getting = (stage === 'downloading' || stage === 'stalled') && !partialPack(r);
	if (getting && typeof r.availability === 'number' && r.availability < 1) return { text: 'no full copy', tone: stage === 'stalled' ? 'fail' : 'wait' };
	if (stage === 'stalled' && !partialPack(r) && protocolOf(r) === 'torrent' && !(r.seeds ?? 0) && !(r.peers ?? 0)) return { text: 'no peers', tone: 'wait' };
	if (r.tracker_problem === 'warning') return { text: 'tracker warning', tone: 'wait' };
	return null;
}
