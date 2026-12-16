// Settings page map, who may open each section, and small text helpers.
import { message } from './api.ts';
import type { IconName } from '#lib/ui/Icon.svelte';
import { t } from '#lib/core/i18n/i18n.svelte.ts';
import { serverWords } from '#lib/core/i18n/server-words.ts';

export type GroupId = 'libraries' | 'downloads' | 'quality' | 'access' | 'apps' | 'notifications' | 'system' | 'profile';

export type Tint = 'gray' | 'blue' | 'indigo' | 'purple' | 'pink' | 'red' | 'orange' | 'amber' | 'green' | 'teal' | 'graphite';

export interface Section {
	href: string;
	label: string;
	icon: IconName;
	about: string;
	group: GroupId;
	tint: Tint;
	need?: 'users' | 'self' | 'library' | 'owner';
	feature?: string;
	// Pages reached through another page can stay out of the section list and navigation.
	hidden?: boolean;
}

export interface Group {
	id: GroupId;
	label: string;
	icon: IconName;
	line: string;
	about: string;
}

type Can = (p: 'settings' | 'users' | 'manage_library' | 'owner') => boolean;

// Set by the session, so this module can ask about held features without importing it.
let heldNow: (feature: string) => boolean = () => false;

// Order here is the order shown on the settings page. Profile is reached from the sidebar's own card, not the Settings home.
export const groups: Group[] = [
	{ id: 'libraries', get label() { return t('core.settings.sec.libraries.label'); }, icon: 'library', get line() { return t('core.settings.sec.libraries.line'); }, get about() { return t('core.settings.sec.libraries.about'); } },
	{ id: 'downloads', get label() { return t('core.settings.sec.downloads.label'); }, icon: 'download', get line() { return t('core.settings.sec.downloads.line'); }, get about() { return t('core.settings.sec.downloads.about'); } },
	{ id: 'quality', get label() { return t('core.settings.sec.quality.label'); }, icon: 'star', get line() { return t('core.settings.sec.quality.line'); }, get about() { return t('core.settings.sec.quality.about'); } },
	{ id: 'access', get label() { return t('core.settings.sec.access.label'); }, icon: 'people', get line() { return t('core.settings.sec.access.line'); }, get about() { return t('core.settings.sec.access.about'); } },
	{ id: 'apps', get label() { return t('core.settings.sec.apps.label'); }, icon: 'plug', get line() { return t('core.settings.sec.apps.line'); }, get about() { return t('core.settings.sec.apps.about'); } },
	{ id: 'notifications', get label() { return t('core.settings.sec.notifications.label'); }, icon: 'bell', get line() { return t('core.settings.sec.notifications.line'); }, get about() { return t('core.settings.sec.notifications.about'); } },
	{ id: 'system', get label() { return t('core.settings.sec.system.label'); }, icon: 'settings', get line() { return t('core.settings.sec.system.line'); }, get about() { return t('core.settings.sec.system.about'); } },
	{ id: 'profile', get label() { return t('core.settings.sec.profile.label'); }, icon: 'user', get line() { return t('core.settings.sec.profile.line'); }, get about() { return t('core.settings.sec.profile.about'); } }
];

export const sections: Section[] = [
	{ href: '/settings/naming', group: 'libraries', tint: 'teal', get label() { return t('core.settings.naming.label'); }, icon: 'film', get about() { return t('core.settings.naming.about'); } },
	{ href: '/settings/tmdb', group: 'libraries', tint: 'purple', get label() { return t('core.settings.tmdb.label'); }, icon: 'image', get about() { return t('core.settings.tmdb.about'); } },
	{ href: '/settings/subtitles', group: 'libraries', tint: 'amber', get label() { return t('core.settings.subtitles.label'); }, icon: 'subtitle', get about() { return t('core.settings.subtitles.about'); } },
	{ href: '/settings/cleanup', group: 'libraries', tint: 'red', get label() { return t('core.settings.cleanup.label'); }, icon: 'trash', get about() { return t('core.settings.cleanup.about'); }, need: 'users' },
	{ href: '/settings/library-folders', group: 'libraries', tint: 'blue', get label() { return t('core.settings.libraryFolders.label'); }, icon: 'folder', get about() { return t('core.settings.libraryFolders.about'); } },
	{ href: '/settings/title-defaults', group: 'libraries', hidden: true, tint: 'orange', get label() { return t('core.settings.titleDefaults.label'); }, icon: 'sliders', get about() { return t('core.settings.titleDefaults.about'); }, need: 'library' },
	{ href: '/settings/music', group: 'libraries', hidden: true, tint: 'pink', get label() { return t('core.settings.music.label'); }, icon: 'music', get about() { return t('core.settings.music.about'); } },

	{ href: '/settings/sources', group: 'downloads', tint: 'blue', get label() { return t('core.settings.sources.label'); }, icon: 'source', get about() { return t('core.settings.sources.about'); } },
	{ href: '/settings/downloaders', group: 'downloads', tint: 'green', get label() { return t('core.settings.downloaders.label'); }, icon: 'downloader', get about() { return t('core.settings.downloaders.about'); } },
	{ href: '/settings/download-handling', group: 'downloads', tint: 'orange', get label() { return t('core.settings.downloadHandling.label'); }, icon: 'folderMove', get about() { return t('core.settings.downloadHandling.about'); } },
	{ href: '/settings/irc', group: 'downloads', tint: 'teal', get label() { return t('core.settings.irc.label'); }, icon: 'source', get about() { return t('core.settings.irc.about'); }, feature: 'irc_announce' },

	{ href: '/settings/pick-rules', group: 'quality', tint: 'amber', get label() { return t('core.settings.pickRules.label'); }, icon: 'tag', get about() { return t('core.settings.pickRules.about'); }, need: 'library' },
	{ href: '/settings/search', group: 'quality', tint: 'indigo', get label() { return t('core.settings.search.label'); }, icon: 'search', get about() { return t('core.settings.search.about'); } },

	{ href: '/settings/users', group: 'access', tint: 'blue', get label() { return t('core.settings.users.label'); }, icon: 'people', get about() { return t('core.settings.users.about'); }, need: 'users' },
	{ href: '/settings/requests', group: 'access', tint: 'pink', get label() { return t('core.settings.requests.label'); }, icon: 'wish', get about() { return t('core.settings.requests.about'); } },
	{ href: '/settings/sign-in', group: 'access', tint: 'graphite', get label() { return t('core.settings.signIn.label'); }, icon: 'shield', get about() { return t('core.settings.signIn.about'); } },
	{ href: '/settings/remote-access', group: 'access', tint: 'blue', get label() { return t('core.settings.remoteAccess.label'); }, icon: 'globe', get about() { return t('core.settings.remoteAccess.about'); }, need: 'owner' },

	{ href: '/settings/media-servers', group: 'apps', tint: 'purple', get label() { return t('core.settings.mediaServers.label'); }, icon: 'tv', get about() { return t('core.settings.mediaServers.about'); } },
	{ href: '/settings/outside-lists', group: 'apps', tint: 'teal', get label() { return t('core.settings.outsideLists.label'); }, icon: 'list', get about() { return t('core.settings.outsideLists.about'); } },
	{ href: '/settings/request-apps', group: 'apps', tint: 'pink', get label() { return t('core.settings.requestApps.label'); }, icon: 'requests', get about() { return t('core.settings.requestApps.about'); } },
	{ href: '/settings/move', group: 'apps', tint: 'teal', get label() { return t('core.settings.move.label'); }, icon: 'upload', get about() { return t('core.settings.move.about'); }, need: 'users' },
	{ href: '/settings/api', group: 'apps', tint: 'gray', get label() { return t('core.settings.api.label'); }, icon: 'key', get about() { return t('core.settings.api.about'); } },
	{ href: '/settings/ai', group: 'apps', tint: 'indigo', get label() { return t('core.settings.ai.label'); }, icon: 'sparkle', get about() { return t('core.settings.ai.about'); }, feature: 'ai_apps' },
	{ href: '/settings/download-apps', group: 'apps', tint: 'green', get label() { return t('core.settings.downloadApps.label'); }, icon: 'torrent', get about() { return t('core.settings.downloadApps.about'); } },

	{ href: '/settings/alerts', group: 'notifications', tint: 'red', get label() { return t('core.settings.alerts.label'); }, icon: 'bell', get about() { return t('core.settings.alerts.about'); } },
	{ href: '/settings/email', group: 'notifications', tint: 'blue', get label() { return t('core.settings.email.label'); }, icon: 'mail', get about() { return t('core.settings.email.about'); } },

	{ href: '/settings/parts', group: 'system', tint: 'graphite', get label() { return t('core.settings.parts.label'); }, icon: 'grid', get about() { return t('core.settings.parts.about'); }, need: 'users' },
	{ href: '/settings/backups', group: 'system', tint: 'blue', get label() { return t('core.settings.backups.label'); }, icon: 'archive', get about() { return t('core.settings.backups.about'); } },
	{ href: '/settings/danger', group: 'system', tint: 'red', get label() { return t('core.settings.danger.label'); }, icon: 'refresh', get about() { return t('core.settings.danger.about'); }, need: 'users' },
	{ href: '/settings/this-app', group: 'system', tint: 'gray', get label() { return t('core.settings.thisApp.label'); }, icon: 'info', get about() { return t('core.settings.thisApp.about'); } },
	{ href: '/settings/health', group: 'system', tint: 'green', get label() { return t('core.settings.health.label'); }, icon: 'tools', get about() { return t('core.settings.health.about'); } },
	{ href: '/settings/schedules', group: 'system', hidden: true, tint: 'orange', get label() { return t('core.settings.schedules.label'); }, icon: 'clock', get about() { return t('core.settings.schedules.about'); } },
	{ href: '/settings/storage', group: 'system', tint: 'blue', get label() { return t('core.settings.storage.label'); }, icon: 'gauge', get about() { return t('core.settings.storage.about'); }, need: 'owner' },

	{ href: '/settings/account', group: 'profile', tint: 'gray', get label() { return t('core.settings.account.label'); }, icon: 'user', get about() { return t('core.settings.account.about'); }, need: 'self' },
	{ href: '/settings/security', group: 'profile', hidden: true, tint: 'graphite', get label() { return t('core.settings.security.label'); }, icon: 'eyeOff', get about() { return t('core.settings.security.about'); }, need: 'self' },
	{ href: '/settings/appearance', group: 'profile', tint: 'indigo', get label() { return t('core.settings.appearance.label'); }, icon: 'appearance', get about() { return t('core.settings.appearance.about'); }, need: 'self' },
	{ href: '/settings/home-explore', group: 'profile', tint: 'orange', get label() { return t('core.settings.homeExplore.label'); }, icon: 'compass', get about() { return t('core.settings.homeExplore.about'); }, need: 'self' },
	{ href: '/settings/my-alerts', group: 'profile', tint: 'red', get label() { return t('core.settings.myAlerts.label'); }, icon: 'bellOn', get about() { return t('core.settings.myAlerts.about'); }, need: 'self' }
];

// Each section may be hidden by a held feature; this is how the session says which.
export function setHeld(fn: (feature: string) => boolean): void {
	heldNow = fn;
}
export function isHeld(feature: string | undefined): boolean {
	return !!feature && heldNow(feature);
}

// Rule: held feature hides it, then the section's own need picks the permission.
export function mayOpen(s: Section, can: Can): boolean {
	if (isHeld(s.feature)) return false;
	if (s.need === 'self') return true;
	if (s.need === 'users') return can('users');
	if (s.need === 'owner') return can('owner');
	if (s.need === 'library') return can('settings') || can('manage_library');
	return can('settings');
}

export function visible(all: Section[], can: Can): Section[] {
	return all.filter((s) => mayOpen(s, can));
}

export function sectionFor(all: Section[], path: string): Section | undefined {
	return all.find((s) => s.href === path || path.startsWith(s.href + '/'));
}

export function grouped(all: Section[]): { group: Group; items: Section[] }[] {
	return groups.map((group) => ({ group, items: all.filter((s) => s.group === group.id && !s.hidden) })).filter((g) => g.items.length > 0);
}

export function groupOf(id: GroupId | undefined): Group | undefined {
	return groups.find((g) => g.id === id);
}

/** reachWords turns any "couldn't connect" answer into one plain line; other answers pass through. */
export function reachWords(text: string): string {
	// https typed for an app that only speaks http: say so, it is the usual slip.
	if (/answers on http, not https|HTTP response to HTTPS client|does not look like a TLS handshake/i.test(text)) return t('core.settings.tryHttp');
	return /connection (was )?refused|does not answer|refused to connect|no such host|timed? ?out|unreachable|dial tcp|no route|connection reset|could not (connect|reach)|couldn.t (connect|reach)|can.t connect|EOF/i.test(text)
		? t('core.settings.cantReach')
		: serverWords(text);
}

// Turns any error into a short sentence with a capital and an end mark.
export function plainMessage(e: unknown): string {
	const text = message(e).trim();
	if (!text) return t('core.api.wentWrong');
	const s = text.charAt(0).toUpperCase() + text.slice(1);
	return /[.!?)]$/.test(s) ? s : s + '.';
}

/** The address of a section's own page, which lists its pages. */
export function groupPath(id: GroupId): string {
	return `/settings/${id}`;
}

/** The section whose own page is this address, if any. */
export function groupAt(path: string): Group | undefined {
	return groups.find((g) => groupPath(g.id) === path);
}
