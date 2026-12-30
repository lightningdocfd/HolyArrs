import { t } from '#lib/core/i18n/i18n.svelte.ts';

/** The app tiles of a new Downloader. */
export function downloaderKindGroups() {
	return [
		{ id: 'torrents', title: t('settings.downloaders.torrentsHead'), tiles: [
			{ value: 'qbittorrent' as const, name: 'qBittorrent', badge: 'qB', hue: 210, hint: t('settings.downloaders.mostUsed') },
			{ value: 'transmission' as const, name: 'Transmission', badge: 'Tr', hue: 0 },
			{ value: 'deluge' as const, name: 'Deluge', badge: 'De', hue: 195 },
			{ value: 'rtorrent' as const, name: 'rTorrent', badge: 'rT', hue: 270 },
			{ value: 'aria2' as const, name: 'aria2', badge: 'a2', hue: 30 }
		] },
		{ id: 'usenet', title: t('settings.downloaders.usenetHead'), tiles: [
			{ value: 'sabnzbd' as const, name: 'SABnzbd', badge: 'SB', hue: 45, hint: t('settings.downloaders.mostUsed') },
			{ value: 'nzbget' as const, name: 'NZBGet', badge: 'NG', hue: 140 }
		] },
		{ id: 'builtin', title: t('settings.downloaders.builtInHead'), tiles: [
			{ value: 'holyarrs-torrent' as const, name: 'HolyArrs Torrent', badge: 'HT', hue: 160 },
			{ value: 'holyarrs-usenet' as const, name: 'HolyArrs Usenet', badge: 'HU', hue: 160 },
			{ value: 'holyarrs-soulseek' as const, name: 'HolyArrs Soulseek', badge: 'HS', hue: 160 },
			{ value: 'holyarrs-direct' as const, name: 'HolyArrs Direct', badge: 'HD', hue: 160 }
		] }
	];
}
