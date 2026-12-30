// Plain words for health check kinds, results and stage states.
import { t } from '#lib/core/i18n/i18n.svelte.ts';
import { protocolWord } from '../core/format.ts';
import { serverWords } from '#lib/core/i18n/server-words.ts';
import type { HealthCheck } from '../core/types.ts';
import type { StageState } from './types.ts';

// Server kind to the label users see.
// Getters, so each word follows the language picked when it is read.
const kinds: Record<string, string> = {
	get library_folder() { return t('health.kind.libraryFolder'); },
	get disk_space() { return t('health.kind.diskSpace'); },
	get source() { return t('health.kind.source'); },
	get downloader() { return t('health.kind.downloader'); },
	get backups() { return t('health.kind.backups'); },
	get update() { return t('health.kind.update'); },
	get config_disk() { return t('health.kind.configDisk'); },
	get config_folder() { return t('health.kind.configFolder'); },
	get waiting_downloads() { return t('health.kind.waitingDownloads'); },
	get clear_waiting() { return t('health.kind.clearWaiting'); },
	get save_folder() { return t('health.kind.saveFolder'); },
	get same_downloader() { return t('health.kind.sameDownloader'); },
	get unconfirmed_send() { return t('health.kind.unconfirmedSend'); },
	get trailers() { return t('health.kind.trailers'); },
	get people_check() { return t('health.kind.peopleCheck'); },
	get plugin_import_check() { return t('health.kind.pluginImportCheck'); }
};

// Stage or linked app kind to its label.
const linkKinds: Record<StageState['kind'] | 'outside_call', string> = {
	get stage() { return t('health.link.stage'); },
	get part() { return t('health.link.part'); },
	get source() { return t('health.link.source'); },
	get downloader() { return t('health.link.downloader'); },
	get subtitle_site() { return t('health.link.subtitleSite'); },
	get media_server() { return t('health.link.mediaServer'); },
	get outside_call() { return t('health.link.outsideCall'); }
};

export function checkLabel(kind: string): string {
	return kinds[kind as HealthCheck['kind']] ?? kind;
}

// Avoids reading "Backups Backups" when subject and label overlap.
export function checkName(kind: string, subject: string): { label: string; subject: string } {
	// The subject is only the protocol: the row is that protocol's Downloader.
	if (kind === 'no_downloader') {
		if (subject === 'usenet' || subject === 'torrent') return { label: t(subject === 'usenet' ? 'health.check.usenetDl' : 'health.check.torrentDl'), subject: '' };
		return { label: checkLabel('downloader'), subject: protocolWord(subject) };
	}
	const label = checkLabel(kind);
	// These subjects are fixed words that only repeat the label.
	if (kind === 'backups' || kind === 'config_folder' || kind === 'config_disk' || kind === 'waiting_downloads' || kind === 'clear_waiting') return { label, subject: '' };
	let s = (subject ?? '').trim();
	// The server's own words; a Source, Downloader or folder name is shown as typed.
	if (kind === 'trailers' || (kind === 'source' && s === 'Sources')) s = serverWords(s);
	if (s && s.toLowerCase().startsWith(label.toLowerCase())) return { label: s, subject: '' };
	if (s && label.toLowerCase().startsWith(s.toLowerCase())) return { label, subject: '' };
	return { label, subject: s };
}

export function stateWord(state: string): string {
	return state === 'ok' ? t('health.state.fine') : state === 'warning' ? t('health.state.warning') : state === 'error' ? t('health.state.broken') : state;
}

// The server already sends the worst checks first, so order is kept.
export function problems(cs: HealthCheck[] | null | undefined): HealthCheck[] {
	return (cs ?? []).filter((c) => c.state !== 'ok');
}

export function linkLabel(kind: string): string {
	return linkKinds[kind as StageState['kind']] ?? kind;
}

// A stuck stage reads Stuck whatever its state says.
export function runWord(s: Pick<StageState, 'state' | 'stuck'>): string {
	if (s.stuck) return t('health.run.stuck');
	const words: Record<string, string> = { off: t('health.run.off'), starting: t('health.run.starting'), running: t('health.run.running'), retrying: t('health.run.retrying'), failed: t('health.run.failed') };
	return words[s.state] ?? s.state;
}

export function runTone(state: StageState['state']): string {
	return state === 'running' ? 'ok' : state === 'failed' ? 'fail' : state === 'off' ? '' : 'wait';
}

// Parts are left out here; they belong to the controls screen.
export function splitStates(ss: StageState[] | null | undefined): { stages: StageState[]; links: StageState[] } {
	const all = ss ?? [];
	return { stages: all.filter((s) => s.kind === 'stage'), links: all.filter((s) => s.kind !== 'stage' && s.kind !== 'part') };
}
