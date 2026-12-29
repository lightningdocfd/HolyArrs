import type { PickRulesStep } from '../core/types.ts';

export interface ImportRecord {
	ID: number;
	State: string;
	/** The download it imported; none for a by-hand import of a folder. */
	DownloadID?: number | null;
	CreatedAt: string;
	Plan?: { source_file: string; target_path?: string; confidence?: number }[] | null;
	Result?: { source_file: string; outcome: string; placed_by?: string; error?: string }[] | null;
}

/** Bounds a Release's size in bytes; with per_minute, per minute of runtime. */
export interface PickRulesSize {
	min: number;
	max: number;
	/** The size a tie goes toward; absent for none. */
	preferred?: number;
	per_minute: boolean;
}

/** What a set of Pick rules takes. */
export interface PickRulesBody {
	steps: PickRulesStep[];
	good_enough_at: string;
	traits: { trait: string; points: number }[];
	must_have: string[];
	never: string[];
	/** Traits a replacement may not lose from the current file. */
	keep?: string[];
	/** Release groups never picked, matched by whole name in any case. */
	blocked_groups?: string[];
	/** Device families played on: formats they can't play directly cost points. */
	devices?: string[];
	min_points: number;
	good_enough_points?: number;
	/** By step; "*" is every step. */
	size_limits: Record<string, PickRulesSize>;
	protocol: { prefer: 'torrent' | 'usenet' | 'either'; wait_minutes_torrent: number; wait_minutes_usenet: number; skip_wait_at_good_enough: boolean; first?: boolean };
	language: { wanted: string[]; original_ok: boolean; wait_days?: number; french_versions?: string[]; spanish_versions?: string[] };
	order: 'quality_then_points' | 'points_then_quality';
	upgrade_min_points: number;
	/** Counts a file below its step's smallest size as worth replacing. */
	replace_under_min?: boolean;
	/** Groups of steps that rank as one, so points decide between them. */
	equal_steps?: string[][];
	proper_policy: { mode: 'take_any' | 'same_group_only' | 'prefer_only' | 'ignore'; max_age_days?: number };
	/** With any, a search asks only the Sources sharing one of these tags. */
	tags?: string[];
	/** Set when a TRaSH Guides profile was applied. */
	synced?: SyncedProfile;
}

/** One of your own traits: a test on the Release name or release group, named by key in Pick rules (own:<id>). */
export interface OwnTrait {
	id: number;
	key: string;
	name: string;
	match: 'name' | 'group' | 'size' | 'specs';
	/** Plain words (any case) or /pattern/. */
	terms: string[];
	/** "trash" for a trait synced from TRaSH Guides, "import" for one brought from an old app, "arrapi" for one an app sent through the arr API: it tests specs, which only a sync or an import changes. */
	source?: string;
	/** For an imported trait, the old app it came from (sonarr, radarr). */
	app?: string;
	specs?: OwnSpec[];
}

/** One test (condition) of a trait: synced, imported or built by hand. */
export interface OwnSpec {
	name: string;
	kind: 'name' | 'group' | 'edition' | 'language' | 'source' | 'modifier' | 'resolution' | 'size' | 'release_type' | 'year' | 'indexer_flag';
	value: string;
	negate?: boolean;
	required?: boolean;
}

/** The TRaSH Guides profile last applied to a set of Pick rules. */
export interface SyncedProfile {
	from: 'trash' | 'import' | 'arrapi';
	app: 'sonarr' | 'radarr';
	profile_id: string;
	name: string;
	at: string;
}

/** A TRaSH Guides profile to pick from. */
export interface TrashProfile {
	id: string;
	app: 'sonarr' | 'radarr';
	name: string;
	description: string;
	url: string;
	min_points: number;
	good_enough_points: number;
	upgrade_min_points: number;
}

/** What applying a TRaSH Guides profile did. */
export interface TrashResult {
	pick_rules: PickRulesDetail;
	added: number;
	updated: number;
	scored: { key: string; name: string; points: number }[];
	skipped: { name: string; kinds?: string[]; reason: string }[];
}

/** Counts what uses one set of Pick rules. */
export interface PickRulesUse {
	versions: number;
	library_folders: number;
	outside_lists: number;
	wishlist: number;
	title_defaults: number;
}

/** One set of Pick rules with its body and where it is used. */
export interface PickRulesDetail {
	id: number;
	name: string;
	kinds: string[];
	preset: boolean;
	revision: number;
	body: PickRulesBody;
	in_use: PickRulesUse;
	movie_folder_id: number;
	show_folder_id: number;
}
