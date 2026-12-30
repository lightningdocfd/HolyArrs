import { t } from '#lib/core/i18n/i18n.svelte.ts';
import type { MediaServerView } from './types.ts';

/** The server tiles of a new media server. */
export function serverKindGroups() {
	return [
		{ id: 'servers', title: t('settings.mediaServers.kind'), tiles: [
			{ value: 'plex' as const, name: 'Plex', badge: 'Px', hue: 40 },
			{ value: 'jellyfin' as const, name: 'Jellyfin', badge: 'Jf', hue: 275 },
			{ value: 'emby' as const, name: 'Emby', badge: 'Em', hue: 135 },
			{ value: 'subsonic' as const, name: 'Navidrome / Subsonic', badge: 'Nd', hue: 210 },
			{ value: 'kodi' as const, name: 'Kodi', badge: 'Ko', hue: 195 },
			{ value: 'silo' as const, name: 'Silo', badge: 'Si', hue: 0 },
			{ value: 'plugin' as const, name: t('plugins.fromPlugin'), badge: '+', hue: 230 }
		] }
	];
}

/** Starts a new media server. */
export function blankServer() {
	return {
		name: '',
		kind: 'jellyfin' as MediaServerView['kind'],
		url: '',
		token: '',
		username: '',
		enabled: true,
		on_import: true,
		on_rename: true,
		on_delete: true,
		allow_local_network: true,
		web_url: '',
		plain_password: false,
		use_plex_sign_in: false
	};
}
