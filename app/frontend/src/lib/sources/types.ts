export interface SearchSettings {
	feed_check_minutes: number;
	missing_search_count: number;
	missing_search_better: boolean;
	try_next_downloader: boolean;
	missing_search_shows: boolean;
	season_pack_upgrade: 'all' | 'any';
	season_pack_prefer: 'rank' | 'always';
	multi_season_packs: boolean;
	missing_search_music: boolean;
	music_discography_packs: boolean;
	album_track_tolerance: number;
	refuse_early_releases: boolean;
	early_release_grace_hours: number;
	refuse_tiny_releases: boolean;
	turn_down_wrong_audio: boolean;
	name_shows_audio: boolean;
	import_min_video_mb: number;
	import_min_track_kb: number;
	import_size_floors: boolean;
	hold_unknown_releases: boolean;
	episode_default_minutes: number;
}

export interface SourceHealth {
	state: 'working' | 'unreachable' | 'auth_failed' | 'disabled';
	text: string;
	until?: string;
	reason?: 'slowed' | 'down' | 'blocked' | 'key';
	block?: string;
}

export interface SourceUse {
	feed: boolean;
	auto_search: boolean;
	hand_search: boolean;
}

export interface SourceLimits {
	searches_per_window?: number;
	grabs_per_window?: number;
	window_seconds?: number;
	gap_ms?: number;
	timeout_ms?: number;
	freeleech_only?: boolean;
	// seed_goal: when a torrent from this Source has seeded enough; missing uses the Downloader's goal.
	seed_goal?: { ratio?: number; minutes?: number; pack_minutes?: number; pack_ratio?: number };
}

export interface SourceSummary {
	last_success: string | null;
	last_failure: string | null;
	calls_24h: number;
	failures_24h: number;
	avg_ms_24h: number;
	last_result?: string | null;
	last_grab?: string | null;
	grabs_30d?: number;
}

export interface SourceView {
	id: number;
	name: string;
	protocol: 'torrent' | 'usenet';
	format: 'torznab' | 'newznab' | 'rss' | 'bridge' | 'site' | 'irc';
	site?: string;
	// site_user is the person's user id on a built-in site that asks for one beside the key.
	// named_site is the site from the list this Source was added as.
	named_site?: string;
	site_user?: string;
	// site_login is 'cookie' when the Source signs in with a browser cookie.
	site_login?: string;
	site_agent?: string;
	// site_secret is masked when a second secret beside the password is saved.
	site_secret?: string;
	url: string;
	api_key: string;
	use_for: SourceUse;
	kinds: string[] | null;
	categories: Record<string, number[]> | null;
	min_seeders: number | null;
	limits: SourceLimits;
	tags?: string[];
	// only_if_empty: asked for movies and shows only when the others find nothing.
	only_if_empty?: boolean;
	// multi_languages: language codes a MULTi release carries on this Source.
	multi_languages?: string[];
	// no_language_languages: language codes a release here carries when its name shows none.
	no_language_languages?: string[];
	downloader_id?: number;
	// via: the app that made this Source (a Jackett bridge or Prowlarr's sync); absent when added here.
	via?: 'jackett' | 'prowlarr';
	state: string;
	health: SourceHealth;
	priority: number;
	allow_local_network: boolean;
	proxy: string;
	proxy_password: string;
	proxy_allow_local_network: boolean;
	summary: SourceSummary;
}

// SignInAsk is what a site asks of the person: step goes back with the answer.
export interface SignInAsk {
	step: string;
	picture?: string;
	code: boolean;
}

export interface SourceDay {
	day: string;
	calls: number;
	failures: number;
	grabs: number;
	avg_ms: number;
}

export interface SourceCall {
	at: string;
	op: 'caps' | 'search' | 'feed' | 'test';
	ok: boolean;
	ms: number;
	error_kind: string;
}
