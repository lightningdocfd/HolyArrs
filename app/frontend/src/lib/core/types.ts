// Shapes of the API answers the frontend reads.

export interface CopyFile {
	ID: number; VersionID: number; RelativePath: string; Size: number; AddedAt: string; State?: string; Origin?: string; Protected?: boolean; MediaInfo?: Record<string, unknown> | null; ReleaseName?: string | null; Quality?: Record<string, unknown> | null;
}

export interface SlotView {
	id: number;
	version: string;
	version_id: number;
	state: string;
	state_label: string;
	reason?: string;
	/** The file plays far from the movie's runtime, in the server's words. */
	length_off?: string;
	active_download_id?: number;
	download?: DownloadView;
	file?: Omit<CopyFile, "ID" | "VersionID"> & Partial<Pick<CopyFile, "ID" | "VersionID">> | null;
}

export interface TitleView {
	id: number;
	kind: string;
	name: string;
	/** The details source's name; custom_name says name is the user's own title. */
	provider_name?: string;
	custom_name?: boolean; search_words?: string[];
	year?: number;
	overview?: string;
	original_language?: string;
	other_names?: string[];
	ids: Record<string, string> | null;
	keep_up_to_date: boolean;
	why_added: string;
	tags?: string[];
	release_gate: string;
	gate_delay_days: number;
	gate_opens_at?: string;
	cinema_date?: string;
	digital_date?: string;
	physical_date?: string;
	refreshed_at?: string;
	stage: string;
	gate_open: boolean;
	gate_reason: string;
	/** The protocol wanted copies could not be sent for: no Downloader takes it. */
	no_downloader?: 'usenet' | 'torrent';
	library_folder_id?: number;
	folder_path?: string;
	pick_rules_id?: number;
	pick_rules_name?: string;
	artwork: string[];
	backdrop?: string;
	logo?: string;
	genres?: string[];
	runtime_minutes?: number;
	rating?: string;
	// Members' average out of 10 and its vote count (not the age rating); missing when not known.
	score?: number;
	votes?: number;
	// IMDb's score and votes, the Rotten Tomatoes critics percent and the Metascore, from OMDb; missing when not known.
	imdb_rating?: number;
	imdb_votes?: number;
	rotten_tomatoes?: number;
	metacritic?: number;
	// Trakt's rating out of 10 and its votes, read with the Trakt client id; missing when not known.
	trakt_rating?: number;
	trakt_votes?: number;
	added_at?: string;
	size_bytes?: number;
	copy?: TitleCopy;
	last_activity?: string;
	versions: VersionView[];
	slots: SlotView[];
	// Resolutions a show's episode files are at (Library list only).
	resolutions?: number[];
	// Extra copies of the title found on disk (Library list only).
	extra_copies?: number;
	// How many of a show's versions have a present episode file (Library list only).
	file_versions?: number;
	asks?: Ask[];
	show?: ShowInfo;
	// The different qualities among a show's files (title page only).
	show_files?: { Quality?: Record<string, unknown> | null; MediaInfo?: Record<string, unknown> | null }[];
	artist?: ArtistInfo;
}

export interface ArtistInfo {
	mbid: string;
	type?: string;
	disambiguation?: string;
	status: string;
	album_choice?: string;
	new_albums: string;
	album_types: string[];
	secondary_types: string[];
	release_statuses: string[];
	albums: number;
	included: number;
	tracks: number;
	in_library: number; file_missing?: number; // tracks whose file is recorded as missing
	missing: number;
	not_out_yet: number;
	better_wanted: number;
	downloading?: number;
	failed?: number;
	next_release?: string;
	last_release?: string;
	bio?: string;
}

export interface AlbumSummary {
	id: number;
	mbid: string;
	name: string;
	type: string;
	secondary_types: string[];
	disambiguation?: string;
	release_date?: string;
	included: boolean;
	edition?: boolean; // an extra edition kept as its own album
	keep_up_to_date: boolean;
	dropped?: boolean;
	pressings: number;
	pressing?: string;
	pressing_id?: number;
	tracks: number;
	in_library: number; file_missing?: number; file_missing_kept?: number; // file_missing: recorded as missing; _kept: those a search looks for
	missing: number;
	better_wanted: number;
	not_out_yet: number;
	state: string;
}

export interface AskAlbum {
	mbid: string;
	name: string;
	year?: number;
	songs?: string[];
}

// A name releases give a season; first is its first episode's number after it, when not 1.
export type SeasonName = { name: string; first?: number };
export interface SeasonSummary {
	number: number;
	name: string;
	other_names?: SeasonName[]; // given by a person
	keep_up_to_date: boolean;
	episodes: number;
	aired: number;
	in_library: number; file_missing?: number; file_missing_kept?: number; // episodes whose file is recorded as missing; _kept: those a search looks for
	missing: number;
	not_out_yet: number;
	better_wanted: number;
	// Episodes whose own Keep up to date switch is on.
	kept?: number;
	// Episodes without a file whose own switch is off.
	off?: number;
	downloading?: number;
	failed?: number;
	next_air_date?: string;
	next_air_day?: string;
	dropped?: boolean;
	// Each Version's own counts by Version id; only on one show's page, for a show with more than one.
	by_version?: Record<string, Pick<SeasonSummary, 'in_library' | 'file_missing' | 'file_missing_kept' | 'missing' | 'better_wanted' | 'downloading' | 'failed'>>;
}

export interface ShowInfo {
 issues?: { state: string; reason: string }[];
	details_source: string;
	episode_order: string;
	episode_group?: { id: string; name: string; type: number } | null;
	season_choice?: string;
	new_seasons: string;
	// Episodes ahead a season pack fetches; 0 or missing gets the whole season.
	pack_window?: number;
	// The show's own season folder choice ('' follows the naming setting), that setting, and season 1's folder name.
	season_folders?: '' | 'on' | 'off';
	naming_season_folders?: boolean;
	season_folder_name?: string;
	status: string;
	network?: string;
	air_time?: string;
	time_zone?: string;
	seasons: SeasonSummary[];
	episodes: number;
	missing: number;
	// Aired episodes with no file, kept up to date or not.
	gaps?: number;
	not_out_yet: number;
	in_library: number; file_missing?: number; // episodes whose file is recorded as missing
	better_wanted: number;
	downloading?: number;
	failed?: number;
	next_air_date?: string;
	season_count?: number;
	last_air_date?: string;
}

export interface EpisodeSlot {
	id: number;
	version: string;
	version_id: number;
	state: string;
	state_label: string;
	reason?: string;
	file_id?: number;
	file_missing?: boolean; // the disk check recorded that file as missing
	good_enough?: boolean;
	keep_up_to_date?: boolean; // This Version's own choice; absent when it follows the episode and the Version.
	points?: number; // set when the list is asked for with points=1
	good_enough_points?: number;
}

export interface EpisodeView {
	id: number;
	season: number;
	episode: number;
	absolute?: number;
	name?: string;
	air_date?: string;
	air_day?: string;
	runtime?: number;
	runtime_minutes?: number;
	still?: string;
	keep_up_to_date: boolean;
	dropped?: boolean;
	ids: Record<string, string>;
	slots: EpisodeSlot[];
}

export interface VersionView {
	edition?: string;
	audio_languages?: string[];
	id: number;
	label: string;
	main: boolean;
	pick_rules_id: number;
	pick_rules_name: string;
	library_folder_id: number;
	folder_path: string;
	/** A pinned Downloader for this Version; missing means automatic selection. */
	downloader_id?: number;
	/** This Version's own Downloader category; missing uses the Downloader's. */
	category?: string;
	keep_up_to_date: boolean;
	/** What this Version wants of a show's episodes listed later: follow the episode and the Version, want them, or skip them. */
	new_episodes: 'follow' | 'want' | 'skip';
	/** The Version's Library folder is look-only: HolyArrs never changes or deletes its files. */
	look_only?: boolean;
	/** On the main Version of one title: the Version that becomes main when this one is removed. Missing while main can't be removed. */
	hands_main_to?: number;
}

export interface Movie {
	name: string;
	year: number;
	overview: string;
	original_language: string;
	runtime?: number;
	ids: Record<string, string>;
	poster?: string;
	backdrop?: string;
	logo?: string;
	cinema_date?: string;
	digital_date?: string;
	physical_date?: string;
}

export interface LookupMovie extends Movie, ServerOwned {
	/** Picked wide card art and logo, as Explore's cards have. */
	card?: { card_art?: string; card_logo?: string; art_has_title?: boolean };
	title_id?: number;
	never_add: boolean;
	ask?: AskBrief;
	ask_4k?: AskBrief;
	has_4k?: boolean;
	hidden?: boolean; // hidden from browsing; managers still find it to add it
}

export type AskState = 'asked' | 'approved' | 'turned_down' | 'available';

/** owned_on: the media servers holding it in a library counted as owned. */ export type ServerOwned = { owned_on?: string[] };
export interface AskBrief {
	id: number;
	state: AskState;
	state_label: string;
	mine: boolean;
	people: number;
	seasons?: number[];
}

export interface Who {
	id: number;
	name: string;
	display_name?: string;
}

export interface AskStep {
	kind: 'searching' | 'downloading' | 'importing' | 'waiting_on_admin' | 'waiting' | 'not_out' | 'not_kept';
	text?: string;
	searched_at?: string;
	next_search?: string;
	/** Every missing part was downloaded and failed; it is looked for again (waiting only). */
	failed?: boolean;
	/** When something not out yet comes out (not_out only). */
	out_at?: string;
}

export interface Ask extends ServerOwned {
	id: number;
	kind: string;
	tmdb_id: string;
	ref?: string;
	seasons?: number[];
	season_words?: string;
	episodes?: { season: number; episodes: number[] }[];
	future_only?: boolean;
	four_k?: boolean;
	/** The line of what people can ask for that was picked (standard, 4k), and the owner's name for it now ('' is the built-in name). */
	quality?: string;
	quality_name?: string;
	albums?: AskAlbum[];
	album_words?: string;
	artist_id?: string;
	name: string;
	year?: number;
	poster?: string;
	state: AskState;
	state_label: string;
	title_id?: number;
	// via_plugin is the plugin that made the request for the person.
	via_plugin?: string;
	// library_folder_id is the Library folder chosen when asking, used when approved unless the approver picks another.
	library_folder_id?: number;
	asked_by: Who;
	asked_at: string;
	people: (Who & { asked_at: string; from_watchlist?: boolean })[];
	decided_by?: Who;
	also_declined?: Who[];
	step?: AskStep;
	decided_at?: string;
	note?: string;
	auto_approved: boolean;
	available_at?: string;
	problem?: string;
	/** Approved a moment ago and its title is still being added: not Failed yet. */
	adding?: boolean;
	mine: boolean;
}

export interface AppMessage {
	id: number;
	created_at: string;
	kind: 'approved' | 'turned_down' | 'ready' | 'fixed';
	text: string;
	ask_id?: number;
	title_id?: number;
	read_at?: string;
	report_id?: number;
}

export type Moment =
	| 'ask_waiting'
	| 'ask_approved'
	| 'ask_turned_down'
	| 'ask_ready'
	| 'new_episodes'
	| 'new_albums'
	| 'report_made'
	| 'report_fixed'
	| 'grab'
	| 'downloaded'
	| 'download_failed'
	| 'import'
	| 'rename'
	| 'add'
	| 'delete'
	| 'artwork'
	| 'health'
	| 'needs_decision'
	| 'plugin_message'
	| 'daily_summary';

export interface AlertView {
	id: number;
	name: string;
	kind: 'discord' | 'email' | 'webhook' | 'telegram' | 'ntfy' | 'gotify' | 'pushover';
	enabled: boolean;
	moments: Moment[];
	secret?: string;
	bot_token?: string;
	chat_id?: string; thread_id?: string;
	server_url?: string;
	topic?: string;
	user_key?: string;
	app_token?: string;
	webhook_auth?: 'sign' | 'bearer' | 'none';
	url?: string;
	smtp_host?: string;
	smtp_port?: number;
	smtp_security?: 'starttls' | 'tls' | 'none';
	smtp_from?: string;
	smtp_user?: string;
	smtp_pass?: string;
	staff_to?: string;
	allow_local_network?: boolean;
	last_sent_at?: string;
	last_error?: string;
}

export interface LibraryFolder {
	id: number;
	path: string;
	kind: string;
	// The turned-on storage group the folder is in; empty or missing for none.
	storage_group?: string;
	label: string;
	default_pick_rules_id: number | null;
	free_space: number;
	health: string;
	health_reason: string;
	health_checked_at?: string;
	copies_expected?: boolean;
	new_title_tags?: string[];
	only_tagged_sources?: boolean;
	// new_title_audio: audio languages the main copy of each new movie or show here needs.
	new_title_audio?: string[];
	look_only?: boolean;
	/** The drive at the path does not look like the one used before; an edit with this_drive says it is right. */
	other_drive?: boolean;
	/** Movies sit as files right in this folder, no folder each. */
	flat?: boolean;
	/** What a plugin changes in each new file after import (held back). */
	process_recipe?: ProcessRecipe;
}

/** What a plugin changes in a new file after import. */
export interface ProcessRecipe {
	/** Two-letter language of the audio track players start with. */
	default_audio?: string;
	/** Drop the audio tracks outside the folder's audio for new titles. */
	keep_audio?: boolean;
}

export interface Reason {
	code: string;
	effect: string;
	text: string;
}

// What the server read from a Release name: the same reading the judge used.
export interface ReleaseRead {
	resolution?: number;
	source?: string;
	codec?: string;
	hdr?: string[];
	audio?: string;
	channels?: string;
	atmos?: boolean;
	languages?: string[];
	edition?: string[];
	group?: string;
	proper?: boolean;
	format?: string;
	bitrate?: number;
	bit_depth?: number;
	lossless?: boolean;
}

export interface ReleaseView {
	id: number;
	name: string;
	size: number;
	seeders?: number;
	peers?: number;
	protocol: string;
	state: string;
	found_by: string;
	source_id: number;
	source_name: string;
	info_url?: string;
	freeleech?: boolean;
	double_upload?: boolean;
	// Estimated from the size and the runtime, in bits per second.
	est_bitrate?: number;
	category?: string;
	slot_id?: number;
	version?: string;
	title_id?: number;
	title_name?: string;
	published_at?: string;
	hold_until?: string;
	outcome: string;
	passed: boolean;
	rank: number;
	points: number;
	step?: string;
	good_enough: boolean;
	needs_force: boolean;
	gate_skipped: boolean;
	reasons: Reason[];
	read?: ReleaseRead;
	created_at: string;
	episode?: string;
	slot_ids?: number[];
	turned_down_for?: string;
	album?: string;
}

export interface ReleasePage {
	releases: ReleaseView[];
	total: number;
	limit: number;
	offset: number;
	running_job_ids?: number[];
	sources?: { id: number; name: string }[];
	// The Pick rules changed after the listed search, so its verdicts may be out of date.
	rules_changed?: boolean;
	// Only with no releases: the newest finished search and what came of it.
	last_search?: LastSearch;
}

export interface Choice {
	release_id: number;
	slot_id: number;
	slot_ids?: number[];
	forced: boolean;
	warnings: string[];
	/** Why the Downloader did not get the Release. */
	not_sent?: string;
	/** The send had not ended when the answer went out. */
	sending?: boolean;
}

export interface Download {
	ID: number;
	DownloaderID: number;
	ExternalID: string;
	Progress: number;
	Speed: number;
	ETA: number | null;
	State: string;
	StateReason: string | null;
	FilesSeen: { name?: string; size?: number }[] | null;
	SavePath: string;
	StartedAt: string | null;
	FinishedAt: string | null;
}

export interface EventRecord {
	ID: number;
	At: string;
	Kind: string;
	Summary: string;
	TitleID: number | null;
	SlotID?: number | null;
	DownloadID?: number | null;
	Data?: Record<string, unknown>;
	Actor?: { kind: string; id?: number };
	actor_name?: string;
	// ViaPlugin is the plugin the change came through, if any.
	ViaPlugin?: string | null;
	// asked_names are the askers' current names by saved id (marked when deleted).
	asked_names?: string[];
	title_name?: string;
	// The English name, when title_name is in another language.
	title_original?: string;
	episode?: string;
	version?: string;
	artwork?: string;
}

export interface EventPage {
	events: EventRecord[];
	episode?: string;
	total: number;
	limit: number;
	offset: number;
}

export interface PickRulesView {
	id: number;
	name: string;
	kinds: string[];
	preset: boolean;
	in_use?: number;
	/** The steps the set may pick, lowest first, and where it stops looking for better. */
	allowed?: string[];
	stops_at?: string;
	/** A ready-made set that no longer picks the steps it shipped with. */
	steps_edited?: boolean;
	/** The Library folders new titles on these rules go to; 0 is none. */
	movie_folder_id?: number;
	show_folder_id?: number;
}

export interface PickRulesStep {
	quality: string;
	allowed: boolean;
}

export interface TitleCopy {
	file_id: number;
	version_id: number;
	codec: string;
	container: string;
	audio_languages: string[];
	protected: boolean;
}

export interface DownloadView {
	id: number;
	state: string;
	label: string;
	text: string;
	progress: number;
	speed: number;
	up_speed?: number;
	seeds?: number;
	peers?: number;
	seeds_total?: number;
	peers_total?: number;
	eta?: number;
	active: boolean;
	/** A finished torrent still shared in its Downloader. */
	seeding?: boolean;
}

export interface DownloadRow extends DownloadView {
	spaceNote?: string;
	reviewWhy?: string; // Why the row waits in Review, filled on the page from its open decisions.
	phase: string;
	name: string;
	title_id?: number;
	title: string;
	year?: number;
	version: string;
	downloader: string;
	path?: string;
	downloader_kind?: string;
	protocol?: string;
	size: number;
	started_at?: string;
	finished_at?: string;
	updated_at: string;
	slot_state?: string;
	/** Imported, but its clear from the Downloader failed; HolyArrs tries again at next_try. */
	clear_waiting?: { next_try: string; tries: number; reason?: string };
	can_act: boolean;
	client_locked?: boolean;
	/** An ended job on a read-only Downloader: Remove only hides it here, and the Downloader keeps it. */
	hide_only?: boolean;
	/** Its Downloader was removed and no other one holds it: Remove clears HolyArrs' own record only. */
	downloader_gone?: boolean;
	/** Finished and still waiting for its import: Import again asks for it. */
	can_import?: boolean;
	/** A plugin is working on the files before the import, and what it says it is doing. */
	processing?: boolean;
	processing_note?: string;
	/** A refused import: why (the importer's words) and the folder Import files by hand opens on. */
	refused_why?: string;
	/** Episodes a partly done import still waits for; remove after seeding holds the torrent until they are in. */
	cleanup_wait?: string[];
	import_folder?: string;
	replaced?: boolean;
	kind?: 'movie' | 'show' | 'artist';
	episodes?: EpisodeLine[];
	covers?: string;
	album?: string;
	artwork?: string;
	ratio?: number;
	queue_pos?: number;
	tracker?: string;
	requested_by?: string;
	source_name?: string;
	source_id?: number;
	posted_at?: string;
	tracker_problem?: 'error' | 'warning' | 'announce';
	availability?: number;
	limit_down?: number;
	limit_up?: number;
	client_hint?: 'checking' | 'moving' | 'errored' | 'missing' | 'idle_seed' | 'verifying' | 'repairing' | 'unpacking' | 'finishing' | 'script';
	limits?: { ratio: number; seeding_minutes: number; inactive_minutes: number; action: '' | 'stop' | 'remove' | 'remove_files' | 'super_seed' };
	client_item?: boolean;
	/** Remove keeps this finished download's files: they are in or around a Library folder. */
	files_stay?: boolean;
	outside?: boolean;
	linked?: boolean;
	downloader_id?: number;
	hash?: string;
	category?: string;
	tags?: string[];
	/** HolyArrs started this download itself. */
	automatic?: boolean;
	live_key?: string;
	/** Torrents of one Downloader seeding the same data (cross-seeds) share a group. */
	group?: string;
	/** A grouped row: every torrent in its group, this one included. */
	members?: DownloadRow[];
	// A season pack taken a few episodes at a time: the episodes switched on and how many of the pack's episodes that is.
	pack?: { from: number; to: number; taken: number; total: number };
}

export interface EpisodeLine {
	slot_id: number;
	season: number;
	episode: number;
	label: string;
	name?: string;
	state: string;
	track?: boolean;
}

export type DecisionCopy = { name?: string; size?: number; read?: ReleaseRead; runtime?: number };

export interface Decision {
	slot_id: number;
	title_id: number;
	title: string;
	year?: number;
	version: string;
	versions: number;
	why: 'ran_out' | 'conflict' | 'not_replaced' | 'not_sent' | 'link_refused' | 'taken' | 'other';
	reason: string;
	release_id?: number;
	release_name?: string;
	has_copy: boolean;
	copy?: DecisionCopy;
	incoming?: DecisionCopy;
	since: string;
	// When the import is tried again on its own; absent when the card waits for a person.
	retry_at?: string;
	kind?: 'movie' | 'show' | 'artist';
	episode?: EpisodeLine;
	album?: string;
	download_id?: number;
	pack_slot_ids?: number[];
	pack?: EpisodeLine[];
	artwork?: string;
	// The one video a movie's finished download holds; Review can import it.
	import_file?: string;
	// The finished download's folder; Import files by hand opens there.
	import_folder?: string;
	/** A file HolyArrs did not place sits where this one goes: Replace it or Keep the one there. */
	in_the_way?: boolean;
	// Import again reads the download's folder right now.
	reading?: boolean;
}

export interface SearchView {
	job_id: number;
	kind: 'search_slot' | 'search_missing' | 'feed_check' | 'search_season' | 'search_album';
	state: string;
	by_hand: boolean;
	only_show: boolean;
	title_id?: number;
	title_name?: string;
	version?: string;
	episode?: string;
	album?: string;
	progress: number;
	note?: string;
	started_at?: string;
	ended_at?: string;
	found: number;
	refused: number;
	outcome?: 'chosen' | 'held' | 'shown' | 'none' | 'failed' | 'episodes' | 'album';
	picked?: string;
	error?: string;
}

export interface LookupShow extends ServerOwned {
	/** Picked wide card art and logo, as Explore's cards have. */
	card?: { card_art?: string; card_logo?: string; art_has_title?: boolean };
	source: string;
	name: string;
	year?: number;
	overview?: string;
	status: string;
	network?: string;
	runtime?: number;
	ids: Record<string, string>;
	poster?: string;
	logo?: string;
	backdrop?: string;
	seasons?: { number: number; name?: string }[];
	title_id?: number;
	never_add?: boolean;
	ask?: AskBrief;
	hidden?: boolean; // hidden from browsing; managers still find it to add it
}

// API keys, update check, hides and health checks live in types-system.ts; re-exported here so imports stay the same.
export type { ApiKey, UpdateInfo, OutsideState, Hide, HealthCheck } from './types-system.ts';
// Calendar answers live in types-system.ts too.
export type { CalendarEntry, CalendarFollower } from './types-system.ts';
// What the last search of a Slot found lives there as well.
import type { LastSearch } from './types-system.ts';
export type { LastSearch };
