// API keys, the update check, hides and health checks (split from types.ts for its size cap).

export interface ApiKey {
	id: number;
	label: string;
	hint: string;
	created_at: string;
	last_used_at?: string;
	scopes?: string[];
	mcp_groups?: string[];
	// The key's person, when it is not the caller's own (the owner's full list).
	owner?: string;
}

export interface UpdateInfo {
	on: boolean;
	feed: string;
	checked_at?: string;
	latest?: string;
	newer: boolean;
	link?: string;
	no_release?: boolean;
	problem?: string;
	/** HOLYARRS_OFFLINE is on: no update check, whatever the setting. */
	offline?: boolean;
	/** What calls HolyArrs's own servers now: on, off, or offline (off because of offline mode). */
	outside?: { offline: boolean; metadata: OutsideState; addon_updates: OutsideState; update_check: OutsideState };
	version: string;
}

export type OutsideState = 'on' | 'off' | 'offline';

/** One hide from GET /api/v1/hidden: a title (tmdb_id, name) or a genre, for everyone (user_id 0) or one person. */
export interface Hide {
	id: number;
	kind: 'movie' | 'show';
	tmdb_id?: string;
	genre?: string;
	name?: string;
	user_id: number;
	created_at: string;
}

export interface HealthCheck {
	id: number;
	key: string;
	kind: 'library_folder' | 'disk_space' | 'source' | 'downloader' | 'backups' | 'update' | 'config_disk' | 'config_folder' | 'waiting_downloads' | 'clear_waiting' | 'save_folder' | 'no_downloader' | 'same_downloader' | 'unconfirmed_send' | 'people_check' | 'plugin_import_check';
	subject: string;
	state: 'ok' | 'warning' | 'error';
	message: string;
	since: string;
	checked_at: string;
	confirmed?: 'ok' | 'warning' | 'error';
}

// Calendar answers.
export interface CalendarEntry {
	title_id: number;
	name: string;
	year?: number;
	kind: 'cinema' | 'digital' | 'physical' | 'episode' | 'album';
	date: string;
	part_id?: number;
	album?: string;
	album_type?: string;
	tracks?: number;
	have?: number;
	item_id?: number;
	season?: number;
	episode?: number;
	episode_name?: string;
	tmdb?: string;
	air_day?: string;
	timed?: boolean;
	runtime?: number;
	network?: string;
	/** An episode: the episodes its season lists, and how many are in the Library. */
	season_total?: number;
	season_have?: number;
	season_last?: number;
	state?: string;
	keep_up_to_date?: boolean;
	versions?: { label: string; state: string }[];
	poster?: string;
	backdrop?: string;
	still?: string;
	genres?: string[];
	directors?: string[];
	cast?: string[];
	collection?: string;
	studio?: string;
	cinema_date?: string;
	digital_date?: string;
	physical_date?: string;
	home_date?: string;
	length_min?: number;
	nth?: number;
	following?: boolean;
	followers?: CalendarFollower[];
	followers_hidden?: number;
}

export interface CalendarFollower {
	id: number;
	name: string;
	avatar?: string;
	me?: boolean;
}

export interface LastSearch {
	at?: string;
	failed: boolean;
	found: number;
	dropped: number;
	dropped_sources?: string[];
}
