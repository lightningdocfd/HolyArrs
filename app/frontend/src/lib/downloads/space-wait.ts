import { t } from '#lib/core/i18n/i18n.svelte.ts';
import { serverWords } from '#lib/core/i18n/server-words.ts';
import { bytes } from '#lib/core/format.ts';

export type SpaceWait = { download_id?: number; name: string; behind?: string; short?: number; unknown?: boolean; unsupported?: boolean; why?: string };

/** The plain line that says why a download waits: for disk space, or why the server says. */
export function spaceLine(w: SpaceWait) {
	if (w.why) return serverWords(w.why);
	return [
		t(w.unsupported ? 'downloads.space.control' : w.unknown ? 'downloads.space.unknown' : 'downloads.space.wait'),
		w.behind ? t('downloads.space.behind', { name: w.behind }) : '',
		w.short ? t('downloads.space.short', { size: bytes(w.short) }) : ''
	].filter(Boolean).join(' ');
}
