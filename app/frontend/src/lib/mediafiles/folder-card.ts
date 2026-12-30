// The folder cards and a folder's settings share these: the kind's word and icon, and the free room split for display.
import { t } from '#lib/core/i18n/i18n.svelte.ts';
import { bytes } from '#lib/core/format.ts';

export const kindWord = (k: string) => (k === 'show' ? t('settings.libraryFolders.shows') : k === 'music' ? t('settings.libraryFolders.music') : t('settings.libraryFolders.movies'));
export const kindIcon = (k: string) => (k === 'show' ? 'tv' : k === 'music' ? 'music' : 'film') as 'tv' | 'music' | 'film';
// The number and its unit apart, so the number can stand out as on the Home storage tile.
export const sizeParts = (n: number) => {
	const [num, unit = ''] = bytes(n).split(' ');
	return { num, unit };
};
// A folder never checked holds "unknown" too: only a checked one could not test its hardlinks.
type Checked = { health: string; health_checked_at?: string };
export const shownHealth = (f: Checked) => (f.health === 'unknown' && !f.health_checked_at ? '' : f.health);
// Imports into it are copied, or may be, so "Copying is expected" can be said of it.
export const mayCopy = (f: Checked) => shownHealth(f) === 'no_hardlink' || shownHealth(f) === 'unknown';
// The size sits inside the translated line, so each language keeps its own word order ("16 TB free", "свободно 16 ТБ").
export const freeParts = (n: number) => t('settings.libraryFolders.free', { unit: '' }).split('');
