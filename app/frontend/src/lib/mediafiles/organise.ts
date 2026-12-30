// Types and helpers for naming, adopting and removing files in the Library.
import { appLocale, t } from '../core/i18n/i18n.svelte.ts';
import { serverWords } from '../core/i18n/server-words.ts';

/** A counted noun in the person's language, like "3 files". */
export function unit(name: 'track' | 'album' | 'file' | 'episode' | 'download' | 'day', n: number): string {
	return t(`mediafiles.unit.${name}.${n === 1 ? 'one' : 'other'}`, { n: n.toLocaleString(appLocale()) });
}

// A [value, label] choice whose label reads its words when used, so it follows the language.
function pair(value: string, key: string): [string, string] {
	const row = [value, ''] as [string, string];
	Object.defineProperty(row, 1, { get: () => t(key), enumerable: true });
	return row;
}

export interface RenameStep {
	file_id: number;
	title_id: number;
	title_name: string;
	origin: string;
	from: string;
	to?: string;
	skip?: string;
	album_id?: number;
	subtitles?: { from: string; to?: string; skip?: string; sound?: boolean }[];
	// Why a movie folder keeps its old name while its file is renamed (#1502).
	folder_kept?: string;
	// The show folder this file's show moves from and to (show folders on).
	folder_from?: string;
	folder_to?: string;
}

// A background job as the server reports it.
export interface JobView {
	ID: number;
	State: 'queued' | 'running' | 'done' | 'failed' | 'cancelled';
	Progress: number;
	ProgressNote?: string | null;
	Result?: Record<string, unknown> | null;
	Error?: { code: string; message: string } | null;
}

// One possible title for a folder.
export interface AdoptMatch {
	id?: string;
	tmdb_id: string;
	name: string;
	year: number;
	score: number;
	poster?: string;
	/** The Library title this one is, when the scan is not sure of it. */
	title_id?: number;
	/** MusicBrainz's note that tells same-name artists apart. */
	disambiguation?: string;
}

// not_looked_up: the metadata server did not answer for this folder, so it is not known whether it matches.
export type AdoptStatus = 'matched' | 'unsure' | 'unmatched' | 'not_looked_up' | 'no_video' | 'in_library' | 'version' | 'never_add';

export interface AdoptCandidate {
	folder: string;
	/** The row is a video file right in the Library folder, not a folder. */
	loose?: boolean;
	parsed_name: string;
	parsed_year?: number;
	videos: { path: string; size: number }[];
	main?: string;
	match?: AdoptMatch;
	others: AdoptMatch[];
	status: AdoptStatus;
	why: string;
	title_id?: number;
	version?: string; // the label a version folder's Version gets
	files?: AdoptEpisodeFile[];
	episodes?: number;
	unknown?: number;
	albums?: AdoptAlbum[];
	tracks?: number;
	cut?: boolean;
}

export interface AdoptTrackFile {
	path: string;
	size: number;
	track?: string;
	why?: string;
}

export interface AdoptAlbum {
	folder: string;
	parsed_name: string;
	parsed_year?: number;
	match?: AdoptMatch;
	pressing?: string;
	tracks?: number;
	files: AdoptTrackFile[];
	matched: number;
	unknown: number;
	cut?: boolean;
	status: 'matched' | 'unsure' | 'unmatched' | 'not_included';
	why: string;
}

export interface AdoptEpisodeFile {
	path: string;
	size: number;
	episodes: string[];
	why?: string;
}

export interface AdoptPlan {
	kind?: 'movie' | 'show' | 'music';
	warning?: string;
	library_folder_id: number;
	path: string;
	folders: AdoptCandidate[];
	counts: Record<string, number>;
	limit: number;
	more: boolean;
	next?: string;
	partial?: boolean;
	/** Folders in the Library folder in all, and how many sort before this part. */
	total?: number;
	offset?: number;
	/** Movies sitting as loose files (genre folder or the Library folder itself) that were left out. */
	loose_movies?: number;
	loose_folders?: string[];
	/** The folder keeps movies as files right in it; suggest_flat: it is not set so but looks that way. */
	flat?: boolean;
	suggest_flat?: boolean;
	/** Movies that are files right in a folder that is not flat: offered as they are, Tidy optional. */
	loose_top?: number;
}

/** One file Tidy my folders moves, as paths inside the Library folder. */
export interface TidyFile {
	from: string;
	to: string;
}
export interface TidyMove extends TidyFile {
	name: string;
	year: number;
	files: TidyFile[];
	problem?: string;
	/** exists, two, has_movie or no_movie (an extra whose movie is not a loose file there), and the file or folder it is about. */
	why?: 'exists' | 'two' | 'has_movie' | 'no_movie';
	path?: string;
}
export interface TidyPlan {
	library_folder_id: number;
	moves: TidyMove[];
	blocked: TidyMove[];
	unmatched: string[];
	hash: string;
	undo_files: number;
}
export interface TidyResult {
	moved: number;
	failed: { from: string; why: string }[];
}

/** The files a tidy or an undo left where they are, together under each reason: a movie and its subtitles share one. */
export function tidyReasons(failed: TidyResult['failed']): { why: string; files: string[] }[] {
	const by = new Map<string, string[]>();
	for (const f of failed) by.set(f.why, [...(by.get(f.why) ?? []), f.from]);
	return [...by].map(([why, files]) => ({ why, files }));
}

export interface AdoptResult {
	folder: string;
	title_id?: number;
	file?: string;
	error?: string;
	/** The folder's videos were recorded as extra copies of a title already in the Library. */
	extra_copies?: boolean;
	episodes?: number;
	unknown?: string[];
}

export interface RemoveFile {
	file_id: number;
	deleted?: boolean;
	origin: string;
	path: string;
	to?: string;
	why: string;
	episodes?: string[];
}

export interface RemovePlan {
	title_id: number;
	name: string;
	scope?: 'title' | 'season' | 'episodes' | 'album' | 'tracks';
	season?: number;
	episodes?: string[];
	album_id?: number;
	album?: string;
	tracks?: string[];
	choice: { delete_files: boolean; never_add: boolean };
	applied: boolean;
	held: RemoveFile[];
	kept: RemoveFile[];
	holding_days: number;
	delete_at_once?: boolean;
	active_downloads: number;
}

export interface NamingSettings {
	file_pattern: string;
	folder_pattern: string;
	colon: string;
	illegal: string;
	rename_on_import: boolean;
	/** Movie folders go in a folder of their first genre: Drama/Heat (1995)/ (off by default). */
	group_by_genre?: boolean;
	/** Movie folders go in a folder of their first letter: H/Heat (1995)/ (off by default). */
	group_by_letter?: boolean;
	/** Show folders go in a folder of their first letter: O/The Office (2005)/ (off by default). */
	show_group_by_letter?: boolean;
	/** Letter folders use the name as written (T/The Matrix), not the sort title (M/The Matrix). */
	letter_keep_articles?: boolean;
	// Shows and music keep their own rename, colon and character rules.
	show_rename_on_import?: boolean;
	show_colon?: string;
	show_illegal?: string;
	music_rename_on_import?: boolean;
	music_colon?: string;
	music_illegal?: string;
	// App language whose name new movie and show names use; '' keeps English.
	title_language?: string;
	adopt_scan_limit: number;
	music_adopt_scan_limit?: number;
	show_folder_pattern?: string;
	season_folders?: boolean;
	season_folder_pattern?: string;
	specials_folder?: string;
	episode_pattern?: string;
	daily_pattern?: string;
	anime_pattern?: string;
	multi_episode_style?: string;
	air_date_style?: string;
	absolute_digits?: number;
	artist_folder_pattern?: string;
	album_folder_pattern?: string;
	track_pattern?: string;
	multi_disc_track_pattern?: string;
	disc_folders?: boolean;
	disc_folder_pattern?: string;
	music_read_tags?: boolean;
}

export interface MusicExamples {
	artist_folder?: string;
	album_folder?: string;
	track?: string;
	multi_disc?: string;
	various?: string;
}

export interface EpisodeExamples {
	show_folder?: string;
	episode?: string;
	multi?: string;
	daily?: string;
	anime?: string;
	special?: string;
}

export interface NamingView {
	naming: NamingSettings;
	words: Record<string, string>;
	example: string;
	example_folder: string;
	example_episodes?: EpisodeExamples;
	example_music?: MusicExamples;
}

export interface FileRules {
	holding_days: number;
	delete_at_once?: boolean;
	min_free_mb: number;
	skip_free_space_check: boolean;
	unkeep_deleted_movies: boolean;
	unkeep_deleted_episodes: boolean;
	look_again_deleted_movies: boolean;
	look_again_deleted_episodes: boolean;
	unkeep_deleted_tracks: boolean;
	look_again_deleted_tracks: boolean;
	/** Which ID files each show and movie folder gets, so a media server matches it by id. */
	id_files: 'off' | 'plex' | 'nfo' | 'both';
}

export interface DeleteScope {
	season?: number;
	episodeIds?: number[];
	albumId?: number;
	trackIds?: number[];
	label?: string;
}

export const musicWords = ['artist', 'artist_sort', 'album', 'album_type', 'disc', 'track', 'track_title', 'track_artist', 'format', 'medium_format'];

export const showWords = ['season', 'season_padded', 'episode', 'episode_title', 'air_date', 'absolute'];

export const colonChoices: [string, string][] = [
	pair('smart', 'mediafiles.naming.colonSmart'),
	pair('dash', 'mediafiles.naming.colonDash'),
	pair('space_dash', 'mediafiles.naming.colonSpaceDash'),
	pair('space_dash_space', 'mediafiles.naming.colonDashSpaces'),
	pair('remove', 'mediafiles.naming.colonRemove')
];

export const multiEpisodeChoices: [string, string][] = [
	pair('range', 'mediafiles.naming.multiRange'),
	pair('short_range', 'mediafiles.naming.multiShort'),
	pair('each', 'mediafiles.naming.multiEach'),
	pair('each_dash', 'mediafiles.naming.multiEachDash')
];

export const airDateChoices: [string, string][] = [
	pair('dash', 'mediafiles.naming.dateDash'),
	pair('dot', 'mediafiles.naming.dateDot'),
	pair('space', 'mediafiles.naming.dateSpace')
];

export const illegalChoices: [string, string][] = [
	pair('replace', 'mediafiles.naming.illegalReplace'),
	pair('remove', 'mediafiles.naming.illegalRemove')
];

/** What a rescan does with a movie, an episode or a track whose file is gone from disk. */
export type DeletedChoice = 'leave' | 'stop' | 'look_again';

export const deletedChoices: [string, string][] = [
	pair('leave', 'settings.naming.deletedLeave'),
	pair('stop', 'settings.naming.deletedStop'),
	pair('look_again', 'settings.naming.deletedLookAgain')
];

// The server keeps the choice as two switches per kind, never both on.
export function deletedChoice(fr: FileRules, kind: 'movies' | 'episodes' | 'tracks'): DeletedChoice {
	if (fr[`unkeep_deleted_${kind}`]) return 'stop';
	return fr[`look_again_deleted_${kind}`] ? 'look_again' : 'leave';
}

export function withDeletedChoice(fr: FileRules, kind: 'movies' | 'episodes' | 'tracks', choice: DeletedChoice): FileRules {
	return { ...fr, [`unkeep_deleted_${kind}`]: choice === 'stop', [`look_again_deleted_${kind}`]: choice === 'look_again' };
}

// Display order of adopt groups: the status, its label and a line explaining it ({word} is the shelf kind).
const groupOrder: [AdoptStatus, string, string][] = [
	['matched', 'mediafiles.adopt.matched', 'mediafiles.adopt.matchedAbout'],
	['unsure', 'mediafiles.adopt.unsure', 'mediafiles.adopt.unsureAbout'],
	['unmatched', 'mediafiles.adopt.unmatched', 'mediafiles.adopt.unmatchedAbout'],
	['in_library', 'mediafiles.adopt.inLibrary', 'mediafiles.adopt.leftAsTheyAre'],
	['never_add', 'mediafiles.adopt.neverAdd', 'mediafiles.adopt.leftAsTheyAre'],
	['no_video', 'mediafiles.adopt.noVideo', 'mediafiles.adopt.noVideoAbout']
];

// Skips examples the server did not send.
export function musicExampleRows(ex: MusicExamples | undefined): [string, string][] {
	if (!ex) return [];
	const order: [keyof MusicExamples, string][] = [
		['track', t('mediafiles.examples.track')],
		['multi_disc', t('mediafiles.examples.multiDisc')],
		['various', t('mediafiles.examples.various')]
	];
	return order.filter(([k]) => !!ex[k]).map(([k, label]) => [label, ex[k] as string]);
}

export function albumSteps(steps: RenameStep[], albumId: number | undefined): RenameStep[] {
	return albumId === undefined ? steps : steps.filter((s) => s.album_id === albumId);
}

export function musicFolderLine(c: Pick<AdoptCandidate, 'tracks' | 'unknown' | 'albums'>): string {
	const tracks = c.tracks ?? 0;
	const a = (c.albums ?? []).filter((x) => !!x.match).length;
	const left = c.unknown ?? 0;
	const parts = [t('mediafiles.organise.tracksInAlbums', { tracks: unit('track', tracks), albums: unit('album', a) })];
	if (left) parts.push(t('mediafiles.organise.filesLeftAlone', { files: unit('file', left) }));
	return parts.join('; ');
}

// Says how well the album matches and how many files hold its tracks.
export function albumFolderLine(a: AdoptAlbum): string {
	const n = a.cut ? a.matched + a.unknown : a.files.length;
	if (!a.match) return t('mediafiles.organise.noAlbumFits', { files: unit('file', n) });
	const name = `${a.match.name}${a.match.year ? ` (${a.match.year})` : ''} · ${score(a.match.score)}`;
	if (!a.pressing) return `${name} · ${serverWords(a.why)}`;
	return `${name} · ${t('mediafiles.organise.holdTrack', { matched: a.matched, files: unit('file', n), pressing: a.pressing })}`;
}

// The server lists only some files; this says how many are hidden.
export function cutFilesLine(a: AdoptAlbum): string {
	const more = a.matched + a.unknown - a.files.length;
	return a.cut && more > 0 ? t(more === 1 ? 'mediafiles.organise.moreFilesOne' : 'mediafiles.organise.moreFilesOther', { n: more }) : '';
}

export function trackFileLine(f: AdoptTrackFile): string {
	return f.track ? f.track : t('mediafiles.organise.leftAlone', { why: serverWords(f.why) ?? t('mediafiles.organise.noTrack') });
}

export function episodeExampleRows(ex: EpisodeExamples | undefined): [string, string][] {
	if (!ex) return [];
	const order: [keyof EpisodeExamples, string][] = [
		['episode', t('mediafiles.examples.episode')],
		['multi', t('mediafiles.examples.multi')],
		['special', t('mediafiles.examples.special')],
		['daily', t('mediafiles.examples.daily')],
		['anime', t('mediafiles.examples.anime')]
	];
	return order.filter(([k]) => !!ex[k]).map(([k, label]) => [label, ex[k] as string]);
}

// Separates real renames from skipped files and ones already named right.
export function splitSteps(steps: RenameStep[]): { change: RenameStep[]; skipped: RenameStep[]; same: number } {
	const change: RenameStep[] = [];
	const skipped: RenameStep[] = [];
	let same = 0;
	for (const s of steps) {
		if (s.skip) skipped.push(s);
		else if (s.to && s.to !== s.from) change.push(s);
		else same++;
	}
	return { change, skipped, same };
}

// Drops the shared folder so only the name that changed is shown.
export function renamePair(s: Pick<RenameStep, 'from' | 'to'>): [string, string] {
	const to = s.to ?? '';
	const dir = (p: string) => p.slice(0, Math.max(0, p.lastIndexOf('/'), p.lastIndexOf('\\')));
	return dir(s.from) === dir(to) ? [fileName(s.from), fileName(to)] : [s.from, to];
}

export function fileName(p: string): string {
	const i = Math.max(p.lastIndexOf('/'), p.lastIndexOf('\\'));
	return i < 0 ? p : p.slice(i + 1);
}

// Swaps the word movie for the shelf kind and drops empty groups.
export function groupPlan(
	folders: AdoptCandidate[],
	word = 'movie'
): { status: AdoptStatus; label: string; about: string; folders: AdoptCandidate[] }[] {
	const kindKey = `mediafiles.kind.${word}`;
	const named = t(kindKey) === kindKey ? word : t(kindKey);
	return groupOrder
		.map(([status, label, about]) => ({
			status,
			label: status === 'no_video' && word === 'artist' ? t('mediafiles.adopt.noAudio') : t(label),
			about: t(about, { word: named }),
			folders: folders.filter((f) => f.status === status)
		}))
		.filter((g) => g.folders.length > 0);
}

export function canAdopt(f: AdoptCandidate): boolean {
	return f.status === 'matched' || f.status === 'version' || f.status === 'unsure' || f.status === 'unmatched';
}

export function matchKey(m: AdoptMatch): string {
	return m.id || m.tmdb_id;
}

// The poster of the picked match, from the scan itself.
export function pickedPoster(f: AdoptCandidate, id: string | undefined): string {
	if (!id) return '';
	return [f.match, ...f.others].find((x) => x && matchKey(x) === id)?.poster ?? '';
}

// Only sure matches start picked.
export function startPicks(folders: AdoptCandidate[]): Record<string, string> {
	const out: Record<string, string> = {};
	// Another Version is ticked when it is the 4K one.
	for (const f of folders) if ((f.status === 'matched' || (f.status === 'version' && f.version === '4K')) && f.match) out[f.folder] = matchKey(f.match);
	return out;
}

export function choices(
	picks: Record<string, string>,
	kind: 'movie' | 'show' | 'music' = 'movie'
): ({ folder: string; tmdb_id: string } | { folder: string; id: string })[] {
	return Object.entries(picks)
		.filter(([, id]) => !!id)
		.map(([folder, id]) => (kind === 'movie' ? { folder, tmdb_id: id } : { folder, id }));
}

// Prefers the show source id, then the usual id types.
export function showIdOf(s: { source: string; ids: Record<string, string> }): string {
	for (const k of [s.source, 'tmdb', 'tvdb', 'tvmaze', 'imdb']) if (s.ids[k]) return `${k}:${s.ids[k]}`;
	return '';
}

export function episodeFileLine(f: AdoptEpisodeFile): string {
	return f.episodes.length ? f.episodes.join(', ') : t('mediafiles.organise.leftAlone', { why: serverWords(f.why) ?? t('mediafiles.organise.noEpisode') });
}

export function showFolderLine(c: Pick<AdoptCandidate, 'episodes' | 'unknown' | 'files'>): string {
	const eps = c.episodes ?? 0;
	const files = c.files?.length ?? 0;
	const left = c.unknown ?? 0;
	const parts = [t('mediafiles.organise.episodesInFiles', { episodes: unit('episode', eps), files: unit('file', files - left) })];
	if (left) parts.push(t('mediafiles.organise.noEpisodeLeftAlone', { files: unit('file', left) }));
	return parts.join('; ');
}

// Turns a 0 to 1 score into a percent.
// The server's sure mark (library MatchSure): an Unsure match at or above it is unsure only because another title fits as well,
// so its pill leaves the percent out instead of reading "Unsure · 100%"; the reason line names both titles.
export const MATCH_SURE = 0.9;
export const sureName = (f: Pick<AdoptCandidate, 'match'>): boolean => !!f.match && f.match.score >= MATCH_SURE;

export function score(s: number): string {
	return `${Math.round(Math.max(0, Math.min(1, s)) * 100)}%`;
}

// What happened to the files a delete took.
export function deletedFilesNote(p: RemovePlan): string {
	if (!p.held.length) return t('mediafiles.delete.stay');
	if (p.delete_at_once) return t('mediafiles.delete.goneForGood');
	return p.holding_days ? t('mediafiles.delete.keptDays', { n: p.holding_days }) : t('mediafiles.delete.keptFolder');
}

// Lists, in plain words, what a delete will do.
export function deleteSummary(p: RemovePlan, kind: 'movie' | 'show' | 'artist' = 'movie'): string[] {
	const out: string[] = [];
	if (p.scope === 'album' || p.scope === 'tracks') {
		const n = p.tracks?.length ?? 0;
		out.push(p.scope === 'album' ? t('mediafiles.delete.albumStop', { album: p.album ?? '', tracks: unit('track', n) }) : t('mediafiles.delete.noLonger', { list: (p.tracks ?? []).join(', ') }));
	} else if (p.scope === 'season' || p.scope === 'episodes') {
		const n = p.episodes?.length ?? 0;
		out.push(p.scope === 'season' ? t('mediafiles.delete.seasonStop', { season: p.season ?? '', episodes: unit('episode', n) }) : t('mediafiles.delete.noLonger', { list: (p.episodes ?? []).join(', ') }));
	} else {
		out.push(t('mediafiles.delete.leaves'));
	}
	if (p.held.length) {
		const n = p.held.length;
		out.push(p.delete_at_once ? t('mediafiles.delete.forGood', { files: unit('file', n) }) : p.holding_days > 0 ? t('mediafiles.delete.heldDays', { files: unit('file', n), days: unit('day', p.holding_days) }) : t('mediafiles.delete.held', { files: unit('file', n) }));
	}
	if (p.kept.length) out.push(t(p.kept.length === 1 ? 'mediafiles.delete.keptOne' : 'mediafiles.delete.keptOther', { n: p.kept.length }));
	if (!p.held.length && !p.kept.length) out.push(t('mediafiles.delete.noFiles'));
	if (p.choice.never_add) out.push(t('mediafiles.delete.neverAgain'));
	if (p.active_downloads) out.push(t('mediafiles.delete.downloadsRun', { downloads: unit('download', p.active_downloads) }));
	return out;
}

export function finished(j: Pick<JobView, 'State'>): boolean {
	return j.State === 'done' || j.State === 'failed' || j.State === 'cancelled';
}

/** A scan's progress note ("1200/3000"): folders read and folders this scan reads. */
export function scanCount(note: string | null | undefined): { done: number; total: number } | null {
	const m = /^(\d+)\/(\d+)(?: wait \d+ \d+)?$/.exec(note ?? '');
	return m ? { done: Number(m[1]), total: Number(m[2]) } : null;
}

/** An import part waiting on the metadata server: whole minutes to the next try (at least 1) and the folders left. */
export function waitOf(note: string | null | undefined): { min: number; left: number } | null {
	const m = /^\d+\/\d+ wait (\d+) (\d+)$/.exec(note ?? '');
	return m && Number(m[2]) > 0 ? { min: Math.max(1, Math.ceil(Number(m[1]) / 60)), left: Number(m[2]) } : null;
}

export async function followJob(
	get: (id: number) => Promise<JobView>,
	id: number,
	tick: (j: JobView) => void,
	opts: { every?: number; poke?: (wake: () => void) => () => void; timeout?: number } = {}
): Promise<JobView> {
	const every = opts.every ?? 700;
	// The wait gives up only when the Job has not moved for the whole of
	// it, so a long scan that keeps going is waited for.
	const wait = opts.timeout ?? 10 * 60_000;
	let until = Date.now() + wait;
	let moved = '';
	let wake: (() => void) | null = null;
	const off = opts.poke?.(() => wake?.());
	try {
		for (;;) {
			const j = await get(id);
			tick(j);
			if (finished(j)) return j;
			const now = `${j.State} ${j.Progress} ${j.ProgressNote ?? ''}`;
			if (now !== moved) {
				moved = now;
				until = Date.now() + wait;
			}
			if (Date.now() > until) throw new Error(t('mediafiles.organise.slow'));
			await new Promise<void>((res) => {
				const timer = setTimeout(res, every);
				wake = () => {
					clearTimeout(timer);
					res();
				};
			});
			wake = null;
		}
	} finally {
		off?.();
	}
}

// Picks the narrowest scope given; a whole title also carries the never-add choice.
export function deleteBody(scope: DeleteScope, files: boolean, never: boolean, apply: boolean): Record<string, unknown> {
	const b: Record<string, unknown> = { delete_files: files, apply };
	if (scope.albumId !== undefined) b.album_id = scope.albumId;
	else if (scope.trackIds?.length) b.track_ids = scope.trackIds;
	else if (scope.season !== undefined) b.season = scope.season;
	else if (scope.episodeIds?.length) b.episode_ids = scope.episodeIds;
	else b.never_add = never;
	return b;
}

// True when no season, episode, album or track limits the delete.
export function wholeScope(s: DeleteScope): boolean {
	return s.season === undefined && !s.episodeIds?.length && s.albumId === undefined && !s.trackIds?.length;
}
