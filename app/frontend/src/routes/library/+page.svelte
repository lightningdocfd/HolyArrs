<script lang="ts">
	import { emptySearchKey } from '#lib/discover/index.ts'; import { startWidth } from '#lib/ui/box-width.ts';
	import { innerWidth } from 'svelte/reactivity/window';
	import { LibraryDialogs, LibraryRelinkDialog, LibraryRemoveDialog, LibraryList, LibrarySavedFilters, LibrarySelectBar, LibraryTagsDialog, LibraryFolderRow, LibrarySortFilter, LibraryToolbar, folderChoicesFor, anchorOf, grow, lander, linkedPeople, listWaits, createLibraryMarks, rememberMine, remembersMine, noFilter, partOff, placeGate, placeTop, reading, shrink, untilSettled, type Anchor, type View } from '#lib/mediafiles/index.ts';
		import Icon from '#lib/ui/Icon.svelte';
	import Chip from '#lib/ui/Chip.svelte';
	import Button from '#lib/ui/Button.svelte';
	import { QuickAsk } from '#lib/requests/index.ts';
	import { type ExploreCard } from '#lib/ui/title-cards.ts';
	import IconButton from '#lib/ui/IconButton.svelte';
	import type { MenuItem } from '#lib/ui/Menu.svelte';
	import Sheet from '#lib/ui/Sheet.svelte';
	import { audienceOf } from '#lib/ui/title-status.ts';
	import { densityLabels, loadDensity, loadPosterSize, posterLabels, saveDensity, savePosterSize, type Density, type PosterSize } from '#lib/ui/library-art.ts';
	import { MoviePages, movieGridQuery, LibrarySelection, libraryIndexedSearch, settledSearch, gridWho, keptGrid, libraryGrid, libraryGridPath, createReloader, filters, matchesTitleQuery, ofKind, titleQuery, type Kind, readFilter, activeCount, filterCounts, loadColumns, loadSaved, saveSort, passes, saveColumns, saveSaved, sortTitles, sortsFor, startDir, chosenColumns, columnsFor, defaultSort, type Column, type FilterContext, type FilterState, type LibKind, type SavedFilter, type SortDir, type SortKey, detailLabels, loadPosterDetail, savePosterDetail, loadPosterDates, savePosterDates, type PosterDetail, rememberLibraryKind, partsNow, codecLabel, resolutionLabel, type CopySearchPreview, type CopySearchResult, statusCount, bulkSearchBody, folderFor, type BulkRemove, type RelinkResult, collectionTmdb, loadMissing, type MissingParts } from '#lib/mediafiles/index.ts';
	import { episodeLabel, showProgress } from '#lib/shows/index.ts';
	import { artistProgress, artistHref, UnmatchedMusicNote } from '#lib/music/index.ts';
	import { DlFind, searchShortcut, dlTop } from '#lib/downloads/index.ts';
	import type { MovieCollection } from '#lib/mediafiles/index.ts';
	import { onMount, tick, untrack } from 'svelte';
	import { page } from '$app/state';
	import { beforeNavigate, goto } from '$app/navigation';
	import { to } from '#lib/core/paths.ts';
	import { api, message } from '#lib/core/api.ts';
	import { live } from '#lib/core/live.svelte.ts';
	import { bytes, date } from '#lib/core/format.ts';
	import { reducedMotion } from '#lib/core/motion.ts';
	import { DUR, EASE } from '#lib/core/transitions.ts';
	import { bareNames, plainReason } from '#lib/core/plain.ts';
	import { session } from '#lib/core/session.svelte.ts';
	import { views as savedViews } from '#lib/core/views.svelte.ts';
	import type { TitleView } from '#lib/core/types.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import { appLocale, t as tr } from '#lib/core/i18n/i18n.svelte.ts';
	import { shelfKinds, readKind, readLibrarySort, readLibraryView, readMissing, libraryAddress, glidePosters, readCollections, missingToAdd, eachTitle, bulkReport as report, refreshTitle, relinkReport } from '#lib/mediafiles/index.ts';
	const movies = new MoviePages(id => list?.topOf(id));
	let otherTitles = $state.raw<TitleView[]>([]);
	let loaded = $state(false);
	let error = $state('');
	let mounted = $state(false);
	let loadRevision = $state(0);
	let restoreScroll = $state.raw<ReturnType<typeof placeGate<{ x: number; y: number; w?: number; a?: Anchor }>> | null>(null);
	let stopRestore = () => {};
	let lastOpenedId = $state<number | null>(null);
	let list = $state<ReturnType<typeof LibraryList>>();
	let myId = $state<number | undefined>();
	function params() {
		return (page.shallow?.url ?? page.url).searchParams;
	}
	const readSort = (p: Pick<URLSearchParams, 'get'>, k: Kind) => readLibrarySort(p, k, session.s?.id);
	let kind = $state<Kind>(readKind(page.url.searchParams.get('kind')));
	const titles = $derived(kind === 'movie' ? movies.titles : otherTitles);
	let filter = $state<FilterState>(readFilter(page.url.searchParams));
	let sort = $state(readSort(page.url.searchParams, readKind(page.url.searchParams.get('kind'))));
	let q = $state(page.url.searchParams.get('q')?.slice(0, 256) ?? '');
	let groupSets = $state(page.url.searchParams.get('group') === 'series');
	let missingMode = $state(readMissing(page.url.searchParams.get('missing')));
	$effect(() => {
		const p = params();
		kind = readKind(p.get('kind'));
		filter = ((r) => ({ ...r, mine: r.mine || untrack(() => remembersMine(p, session.s?.id)), folder: folderFor(r.folder, kind, folders, canManage) }))(readFilter(p));
		sort = readSort(p, kind);
		q = p.get('q')?.slice(0, 256) ?? '';
		groupSets = p.get('group') === 'series';
		missingMode = readMissing(p.get('missing'));
	});
	function syncUrl() {
		void goto(libraryAddress(page.shallow?.url ?? page.url, { kind, filter, q, sort, groupSets, missingMode }), { replace: true, shallow: true, reset: false });
	}
	const libKind = $derived<LibKind>(kind === 'all' ? 'movie' : (kind as LibKind));
	const query = $derived(titleQuery(q));
	const movieScope = $derived(gridWho() + '|' + ['movies', 'shows', 'music', 'subtitles'].map(id => { const part = partsNow.answer?.parts.find(p => p.part === id); return part?.on !== false && !part?.hidden_for_you; }).join(','));
	const who = $derived(audienceOf((p) => session.can(p)));
	const canManage = $derived(session.can('manage_library') && !session.kid);
	const moviesOn = $derived(partsNow.answer?.parts.find((part) => part.part === 'movies')?.on !== false);
	const kindLabel: Record<string, string> = { movie: 'Movie', show: 'Show', artist: 'Artist' };
	const kindTitle = $derived(kind === 'movie' ? tr('mediafiles.kinds.movie') : kind === 'show' ? tr('mediafiles.kinds.show') : kind === 'artist' ? tr('mediafiles.kinds.artist') : tr('library.page.library'));

	const readView = (k: Kind, fromUrl = false): View => readLibraryView(fromUrl ? page.url.searchParams.get('layout') : null, () => savedViews.get(`library.view.${k}`));
	let view = $state<View>(untrack(() => readView(kind, true)));
	let viewKind = untrack(() => kind);
	$effect(() => {
		if (kind !== viewKind) {
			viewKind = kind;
			view = readView(kind);
		}
	});
	function setView(v: View) {
		if (v === view) return;
		view = v;
		// The new view fades up in one piece, like a Downloads tab; the posters' own rise still plays.
		void tick().then(() => {
			const el = view === 'posters' ? gridEl : listEl;
			if (el && !reducedMotion()) el.animate([{ opacity: 0, transform: 'translateY(4px)' }, { opacity: 1, transform: 'none' }], { duration: DUR.base, easing: EASE.out });
		});
		// Movies, shows and both together share one view, so a switch on one holds on the others; music keeps its own.
		for (const k of kind === 'artist' ? (['artist'] as const) : (['all', 'movie', 'show'] as const)) savedViews.set(`library.view.${k}`, v);
	}

	// Sorted by name, the letter rail takes its strip beside the list from the first frame.
	let listWidth = $state(startWidth(dlTop.collapsed) - untrack(() => (sort.key === 'name' && !groupSets ? 38 : 0)));
	let columns = $state<Column[]>(columnsFor('movie'));
	let cutIds = $state<string[]>([]);
	$effect(() => {
		const k = libKind;
		const me = myId;
		columns = loadColumns(me, k);
	});
	const chosenCols = $derived(chosenColumns(columns, sort.key));
	// Columns that do not fit the width wait until the window is wider (the banner and the title always stay); the header says how many wait. The art is the hero of each row, so the banner column takes its share of the width.
	let density = $state<Density>('large');
	let posterSize = $state<PosterSize>('m');
	let posterDetail = $state<PosterDetail>('status');
	let posterDates = $state(false);
	$effect(() => {
		const me = myId;
		density = loadDensity(me);
		posterSize = loadPosterSize(me);
		posterDetail = loadPosterDetail(me);
		posterDates = loadPosterDates(me);
	});
	function setDensity(d: Density) {
		density = d;
		saveDensity(myId, d);
	}
	let gridEl = $state<HTMLElement>();
	function setPosterSize(z: PosterSize) {
		void glidePosters(gridEl, () => (posterSize = z));
		savePosterSize(myId, z);
	}
	function setPosterDetail(d: PosterDetail) {
		posterDetail = d;
		savePosterDetail(myId, d);
	}
	function togglePosterDates() {
		posterDates = !posterDates;
		savePosterDates(myId, posterDates);
	}
	const phone = $derived(listWidth < 640);
	// With the tab bar at the bottom (up to 767 px) the top row is the phone one, so it stays one row.
	const phoneBar = $derived(phone || (innerWidth.current ?? 1024) < 768);
	let listEl = $state<HTMLElement | null>(null);
	const sizeItems = $derived<MenuItem[]>(
		view === 'posters'
			? [
					{ kind: 'heading', label: tr('library.page.posterSize') }, ...(['s', 'm', 'l'] as const).map((z) => ({ label: posterLabels[z], checked: posterSize === z, onselect: () => setPosterSize(z) })),
					{ kind: 'separator' }, { kind: 'heading', label: tr('library.page.posterDetails') }, ...(['title', 'status', 'full'] as const).map((d) => ({ label: detailLabels[d], checked: posterDetail === d, onselect: () => setPosterDetail(d) })),
					{ kind: 'separator' }, { label: tr('library.page.fullDates'), checked: posterDates, onselect: togglePosterDates }
				] as MenuItem[]
			: [{ kind: 'heading', label: tr('library.page.bannerSize') }, ...(['large', 'comfortable', 'compact'] as const).map((d) => ({ label: densityLabels[d], checked: density === d, onselect: () => setDensity(d) }))]
	);
	function setColumns(c: Column[]) {
		columns = c;
		saveColumns(myId, libKind, c);
	}

	let series = $state<MovieCollection[]>([]);
	let seriesOfTitle = $state<Map<number, number>>(new Map());
	let seriesLoaded = false;
	// A read still on its way that the list may need (series here, subtitles below): a saved place waits for it.
	let waiting = $state({ subs: false, sets: false });
	async function loadSets() {
		if (seriesLoaded || !moviesOn) return;
		seriesLoaded = true;
		await reading(waiting, 'sets', readCollections(api.get).then((r) => ((series = r.list), (seriesOfTitle = r.of)))).catch(() => (seriesLoaded = false));
	}
	$effect(() => {
		if (mounted && (kind === 'movie' || kind === 'all')) void loadSets();
	});
	const seriesName = (id: number) => series.find((s) => s.id === id)?.name ?? tr('library.page.collection');

	// Missing movies per collection (#1203), read once the switch is on; the server keeps each collection's movies a day.
	let missingByTmdb = $state<Map<string, MissingParts>>(new Map());
	let missingRead = '';
	$effect(() => {
		if (!grouped || missingMode === 'off' || !series.length) return;
		const ids = series.map(collectionTmdb).filter(Boolean);
		const key = ids.join(',');
		if (key === missingRead) return;
		missingRead = key;
		void loadMissing(api.get, ids, (m) => (missingByTmdb = m)).then((m) => (missingByTmdb = m));
	});
	const missingOfSet = (id: number) => {
		const c = series.find((s) => s.id === id);
		return c ? missingByTmdb.get(collectionTmdb(c)) : undefined;
	};
	const movieSearch = settledSearch(() => query);
	const movieQuery = $derived.by(() => {
		const grouped = groupSets && view !== 'posters';
		const complete = grouped && missingMode === 'only' ? series.filter(c => {
			const info = missingOfSet(c.id);
			return info && !info.unread && info.parts.length === 0;
		}).map(c => c.id) : [];
		return movieGridQuery({ kind: 'movie', filter, q: movieSearch.words, sort, groupSets: grouped, missingMode }, complete);
	});
	const keepOf = (id: number) => series.find((s) => s.id === id)?.keep_complete ?? false;
	async function setKeepSet(id: number, on: boolean) {
		try {
			await api.put(`/collections/${id}/keep`, { keep_complete: on });
			series = series.map((s) => (s.id === id ? { ...s, keep_complete: on } : s));
			toasts.push(tr(on ? 'mediafiles.missing.keepOn' : 'mediafiles.missing.keepOff', { name: seriesName(id) }), 'ok');
		} catch (e) {
			toasts.push(message(e), 'fail');
		}
	}
	let flow: ReturnType<typeof QuickAsk> | undefined = $state();
	// Every missing movie that can still be added or requested, once each, for Add all missing.
	const allMissing = $derived.by(() => (!grouped || missingMode === 'off' || !flow ? ([] as ExploreCard[]) : missingToAdd(series, missingByTmdb, flow)));
	// Titles with subtitles still wanted (movies and TV shows), from the same list the subtitles search uses.
	let subsTitles = $state<Set<number> | null>(null);
	const seesAnyone = $derived(session.can('users') && !session.kid);
	const marks = createLibraryMarks(() => seesAnyone);
	const ctx = $derived<FilterContext>({ askers: (t) => linkedPeople(t).map((p) => p.id), me: myId, seriesOf: (t) => seriesOfTitle.get(t.id), subsMissing: (t) => !!subsTitles?.has(t.id), mine: marks.mine, watchedAnyone: marks.anyone ? (t) => marks.anyone!.has(t.id) : undefined });
	const indexed = libraryIndexedSearch(() => ({ query: movieSearch.words, kind, mounted, revision: loadRevision }));
	const searchError = $derived(kind === 'movie' ? movies.facetError : indexed.error);
	const ofThisKind = $derived(kind === 'movie' ? [] : titles.filter((t) => ofKind(t, kind) && matchesTitleQuery(t, movieSearch.words, indexed.ids)));
	const counts = $derived(kind === 'movie' && movies.facets ? movies.facets.counts : filterCounts(ofThisKind, filter, ctx));
	const shown = $derived(kind === 'movie' ? movies.titles : sortTitles(ofThisKind.filter((t) => passes(t, filter, ctx)), sort.key, sort.dir));
	const matched = $derived(kind === 'movie' ? movies.page?.matched_titles ?? 0 : shown.length);
	const askers = $derived(kind === 'movie' ? movies.facets?.askers ?? [] : [...new Map(ofThisKind.flatMap((t) => linkedPeople(t)).map((p) => [p.id, p])).values()].sort((a, b) => bareNames(a.name).localeCompare(bareNames(b.name))));
	const filtersOn = $derived(activeCount(filter));
	const kindTotal = $derived(kind === 'movie' ? movies.page?.kind_total ?? 0 : titles.filter((t) => ofKind(t, kind)).length);
	const countText = $derived.by(() => {
		const k = ['movie', 'show', 'artist'].includes(kind) ? kind : 'all';
		if (filtersOn || q) return tr(`library.count.${k}.${kindTotal === 1 ? 'ofOne' : 'ofOther'}`, { n: matched.toLocaleString(appLocale()), total: kindTotal.toLocaleString(appLocale()) });
		return tr(`library.count.${k}.${matched === 1 ? 'one' : 'other'}`, { n: matched.toLocaleString(appLocale()) });
	});
	// The Library has no top bar: its own row carries the search (as on Downloads). Ctrl K and "/" focus it.
	const findWords = $derived(kind === 'movie' ? tr('library.page.findMovies') : kind === 'show' ? tr('library.page.findShows') : kind === 'artist' ? tr('library.page.findMusic') : tr('library.page.findLibrary'));
	function setQ(v: string) {
		movieSearch.typed();
		q = v.slice(0, 256);
		syncUrl();
	}
	function findKey(e: KeyboardEvent) {
		const t = e.target as HTMLElement | null;
		const inField = !!t && (t.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(t.tagName));
		const box = '[role="dialog"], dialog, [popover]:popover-open';
		const inDialog = !!t?.closest?.(box) || !!document.querySelector('dialog[open]');
		if (!searchShortcut(e, inField, inDialog)) return;
		e.preventDefault();
		e.stopImmediatePropagation();
		if (phone) {
			findOpen = true;
			void tick().then(() => document.getElementById('find')?.focus());
		} else {
			const f = document.querySelector<HTMLInputElement>('.library [data-dl-search]');
			f?.focus();
			f?.select();
		}
	}
	$effect(() => {
		window.addEventListener('keydown', findKey, true);
		return () => window.removeEventListener('keydown', findKey, true);
	});
	// A plain /library link opens the kind used last (+page.ts).
	$effect(() => rememberLibraryKind(kind));
	const kinds = $derived(shelfKinds((part) => !partOff(part), !!session.kid));
	let findOpen = $state(false);
	let sortOpen = $state(false);
	function setFilter(patch: Partial<FilterState>) {
		filter = { ...filter, ...patch };
		if ('mine' in patch) rememberMine(session.s?.id, !!patch.mine);
		syncUrl();
	}
	function clearSearch() {
		q = '';
		findOpen = false;
		syncUrl();
	}
	function clearFilters() {
		filter = { ...noFilter };
		rememberMine(session.s?.id, false);
		clearSearch();
	}
	function setSort(key: SortKey, dir?: SortDir) {
		sort = { key, dir: dir ?? (sort.key === key ? (sort.dir === 'asc' ? 'desc' : 'asc') : startDir(key)) };
		saveSort(myId ?? session.s?.id, kind, sort);
		syncUrl();
	}
	// Saved filters, per member and library.
	let saved = $state<SavedFilter[]>([]);
	$effect(() => {
		saved = loadSaved(myId, kind);
	});
	let saveDialog = $state<HTMLDialogElement | null>(null);
	let saveName = $state('');
	function saveCurrent() {
		const name = saveName.trim().slice(0, 60);
		if (!name) return;
		saved = [...saved.filter((s) => s.name !== name), { name, filter: { ...filter }, sort: { ...sort } }];
		saveSaved(myId, kind, saved);
		saveDialog?.close();
		toasts.push(tr('mediafiles.title.saved', { name }), 'ok');
	}
	// A saved filter brings its sort back with it; older saves have none and leave the sort as it is.
	function applySaved(sv: SavedFilter) {
		if (sv.sort && sortsFor(kind === 'all' ? 'all' : kind).includes(sv.sort.key)) {
			sort = { ...sv.sort };
			saveSort(myId ?? session.s?.id, kind, sort);
		}
		setFilter({ mine: false, ...sv.filter });
	}
	function forget(name: string) {
		saved = saved.filter((s) => s.name !== name);
		saveSaved(myId, kind, saved);
	}
	// Counts stay blank until the Library has loaded, so a 0 only ever means 0.
	const countHint = (n: number) => (loaded ? String(n) : undefined);
	// Add only adds. Everything that looks after the Library is in Tools (people are found by the search, movie series by Group by series, and held files are on Downloads).
	const addItems = $derived<MenuItem[]>([
		...(!partOff('movies') ? ([{ label: tr('library.page.addMovie'), icon: 'film', href: to('/search?kind=movie') }] as MenuItem[]) : []),
		...(!partOff('shows') ? ([{ label: tr('library.page.addShow'), icon: 'tv', href: to('/search?kind=show') }] as MenuItem[]) : []),
		...(!partOff('music') ? ([{ label: tr('library.page.addArtist'), icon: 'music', href: to('/search?kind=music') }] as MenuItem[]) : []),
		...(canManage ? ([{ label: tr('library.page.importFromFolder'), icon: 'folder', href: to('/library/import') }, { label: tr('library.byHand.title'), icon: 'folderMove', href: to('/library/import-files') }] as MenuItem[]) : [])
	]);
	// Recently deleted sits in the top row with its count (a database count, no disk scan); read on open and again when Sort & filter opens, at most once a minute.
	let deletedCount = $state<number | null>(null);
	let deletedAt = 0;
	$effect(() => {
		void sortOpen;
		if (!canManage || Date.now() - deletedAt < 60_000) return;
		deletedAt = Date.now();
		void api.get<{ count: number }>('/holding?count=1').then((r) => (deletedCount = r.count ?? 0), () => {});
	});
	// Leaving soon sits beside it for everyone, shown only when clean-up rules picked something.
	let leavingCount = $state(0);
	$effect(() => {
		void api.get<{ titles: unknown[] }>('/library/leaving-soon').then((r) => (leavingCount = r.titles?.length ?? 0), () => {});
	});
	const grouped = $derived(groupSets && kind === 'movie');
	const selection = new LibrarySelection();
	const selecting = $derived(selection.active), picked = $derived(selection.ids);
	let busy = $state(false);
	let deleteIds = $state<number[]>([]);
	let removeDialog = $state<{ open: (ids: number[]) => void; isOpen: () => boolean } | null>(null);
	let relinkDialog = $state<{ open: (ids: number[]) => void } | null>(null);
	let rules = $state<{ id: number; name: string; kinds: string[] }[]>([]);
	let folders = $state<{ id: number; path: string; kind: string; label: string }[]>([]);
	function loadFolders() { return api.get<{ library_folders: typeof folders }>('/library-folders').then((r) => (folders = r.library_folders)).catch(() => {}); }
	const pickedShown = $derived(selection.rows(shown, kind === 'movie'));
	const allPicked = $derived(matched > 0 && pickedShown.length === matched);
	const deleteWord = $derived(deleteIds.length === 1 ? (titles.find((t) => t.id === deleteIds[0])?.name ?? tr('library.page.oneTitle')) : tr('library.page.nTitles', { n: deleteIds.length.toLocaleString(appLocale()) }));
	function togglePick(id: number) { selection.toggle(id, movies.titles); }
	function startSelecting(id?: number) {
		selection.clear(true);
		if (id !== undefined) togglePick(id);
		if (!folders.length) void loadFolders();
		if (!rules.length) void api.get<{ pick_rules: { id: number; name: string; kinds: string[] }[] }>('/pick-rules').then((r) => (rules = r.pick_rules)).catch(() => {});
	}
	function stopSelecting() { selection.clear(); }
	async function pickAll() {
		if (allPicked) { selection.clear(true); return; }
		busy = true;
		try { await selection.all(shown, kind === 'movie' ? movies : undefined); }
		catch (e) { toasts.push(message(e), 'fail'); } finally { busy = false; }
	}
	async function setKeep(ids: number[], keep: boolean) {
		busy = true;
		const failed = await eachTitle(ids, (id) => api.put(`/titles/${id}`, { keep_up_to_date: keep }));
		busy = false;
		report(keep ? 'keep' : 'unkeep', failed, ids.length);
		await load();
	}
	// Download now (#1527): titles added for later start being kept up to date and are searched for at once.
	async function downloadNow(ids: number[]) {
		busy = true;
		const failed = await eachTitle(ids, async (id) => {
			await api.put(`/titles/${id}`, { keep_up_to_date: true });
			await api.post(`/titles/${id}/search`, {});
		});
		busy = false;
		report('searching', failed, ids.length);
		await load();
	}
	const laterIds = $derived(pickedShown.filter(t => t.later).map((t) => t.id));
	async function setRules(ids: number[], rule: { id: number; name: string }) {
		busy = true;
		const failed = await eachTitle(ids, (id) => api.put(`/titles/${id}`, { pick_rules_id: rule.id }));
		busy = false;
		report('setTo', failed, ids.length, undefined, { rule: rule.name });
		await load();
	}
	// Shows: their own season folder choice; files move only when they are renamed.
	async function setSeasonFolders(ids: number[], v: '' | 'on' | 'off') {
		busy = true;
		const failed = await eachTitle(ids, (id) => api.put(`/titles/${id}`, { season_folders: v }));
		busy = false;
		report('seasonFolders', failed, ids.length);
		await load();
	}
	// Music: the picked artists get the saved music defaults; monitor false includes the albums the new kinds bring in without wanting them.
	async function musicDefaults(ids: number[], monitor: boolean) {
		busy = true;
		try {
			const r = await api.post<{ artists: number }>('/settings/music/apply', { title_ids: ids, monitor });
			toasts.push(r.artists === 1 ? tr('settings.music.appliedOne') : tr('settings.music.applied', { n: r.artists }), 'ok');
		} catch (e) {
			toasts.push(message(e), 'fail');
		} finally {
			busy = false;
		}
		await load();
	}
	async function searchTitles(ids: number[]) {
		busy = true;
		// A show that is off, or has nothing to look for, starts nothing: it is not counted as searching.
		const none: string[] = [];
		const failed = await eachTitle(ids, async (id) => {
			const key = emptySearchKey(await api.post(`/titles/${id}/search`, {}), titles.find((x) => x.id === id));
			if (key) none.push(key);
		});
		busy = false;
		if (none.length === ids.length) toasts.push(tr(ids.length === 1 ? none[0] : 'shows.page.nothingToSearch'), 'info');
		else report('searching', failed, ids.length - none.length);
	}
	// Find another copy (movies): the selected movies' main files, searched again at their Quality after a review. Protected files are left out.
	const copyPicks = $derived(pickedShown.flatMap((t) => (t.copy ? [{ file_id: t.copy.file_id, version_id: t.copy.version_id }] : [])));
	let copyDialog = $state<HTMLDialogElement | null>(null);
	let copyPreview = $state<CopySearchPreview | null>(null);
	async function reviewCopies() {
		busy = true;
		try {
			copyPreview = await api.post<CopySearchPreview>('/library/copies/search/preview', { selections: copyPicks });
			copyDialog?.showModal();
		} catch (e) {
			toasts.push(tr('library.page.checkFailed'), 'fail', { body: plainReason(message(e)).text });
		} finally {
			busy = false;
		}
	}
	async function findCopies() {
		if (!copyPreview) return;
		busy = true;
		try {
			const r = await api.post<CopySearchResult>('/library/copies/search', { selections: copyPicks, review_token: copyPreview.review_token });
			toasts.push(tr(r.job_ids.length === 1 ? 'library.page.searchingCopyOne' : 'library.page.searchingCopyMany', { n: r.job_ids.length }), 'info');
			copyDialog?.close();
		} catch (e) {
			toasts.push(tr('mediafiles.title.startFailed'), 'fail', { body: plainReason(message(e)).text });
		} finally {
			busy = false;
		}
	}
	// Subtitles: which titles still want some (read at most once a minute); the search covers the shown kind.
	let subsAt = 0;
	let subsSearching = $state(false);
	$effect(() => {
		if (!canManage || kind !== 'show' || !!partOff('subtitles')) return;
		if (Date.now() - subsAt < 60_000) return;
		subsAt = Date.now();
		void reading(waiting, 'subs', api.get<{ title_ids: number[] }>('/subtitles/missing?kind=episode&ids_only=1')).then((r) => (subsTitles = new Set(r.title_ids ?? [])), () => {});
	});
	async function searchMissingSubs() {
		subsSearching = true;
		try {
			const r = await api.post<{ queued: number }>('/subtitles/missing/search', { kind: kind === 'movie' ? 'movie' : 'episode' });
			toasts.push(tr('shows.sheet.searchingSubs'), 'info', { body: tr('mediafiles.unit.file.' + (r.queued === 1 ? 'one' : 'other'), { n: r.queued }) });
		} catch (e) {
			toasts.push(tr('mediafiles.title.startFailed'), 'fail', { body: plainReason(message(e)).text });
		} finally {
			subsSearching = false;
		}
	}
	// Missing list: one search for every missing title of this kind, after a confirm.
	let missingDialog = $state<HTMLDialogElement | null>(null);
	let searchingAll = $state(false);
	const missingCount = $derived(kind === 'movie' ? movies.facets?.missing_count ?? 0 : statusCount(titles, kind, 'missing', ctx, filter.folder));
	const missingWhat = $derived(tr(`library.page.searchAllMissing.${kind}`));
	// Better copy list: one search for every title of this kind below Good enough.
	const betterCount = $derived(kind === 'movie' ? movies.facets?.better_count ?? 0 : statusCount(titles, kind, 'better', ctx, filter.folder));
	// One search for the Missing or Better copy list, whichever is shown.
	async function searchAll() {
		const better = filter.status === 'better', n = better ? betterCount : missingCount;
		const key = better ? (n === 1 ? 'library.page.searchingCopyOne' : 'library.page.searchingCopyMany') : n === 1 ? 'library.page.searchingMissingOne' : 'library.page.searchingMissingMany';
		searchingAll = true;
		try {
			await api.post(better ? '/search/better' : '/search/missing', bulkSearchBody(kind, filter.folder));
			toasts.push(tr(key, { n: n.toLocaleString(appLocale()) }), 'info');
			missingDialog?.close();
		} catch (e) {
			toasts.push(tr('mediafiles.title.startFailed'), 'fail', { body: plainReason(message(e)).text });
		} finally {
			searchingAll = false;
		}
	}
	// Rename files for the ticked titles: a preview in a dialog, like Find another copy.
	let renameDialog = $state<HTMLDialogElement | null>(null);
	let renameIds = $state<number[]>([]);
	function renameTitles(ids: number[]) {
		renameIds = ids;
		renameDialog?.showModal();
	}
	async function renamed() {
		renameDialog?.close();
		stopSelecting();
		await load();
	}
	function askDelete(ids: number[]) {
		if (!ids.length) return;
		deleteIds = ids;
		removeDialog?.open(ids);
	}
	// The server removed what it could; a title it left (a protected copy, a file that would not move) is named.
	async function removed(r: BulkRemove | null, ids: number[], files: boolean) {
		if (!r) report('removed', ids.length, ids.length);
		else {
			const left = [...r.protected, ...r.failed.map((f) => f.name || `#${f.title_id}`)];
			const note = files && !r.hands_off ? tr('mediafiles.bulk.doneFiles', { n: r.files.toLocaleString(appLocale()), size: bytes(r.bytes) }) : tr('mediafiles.delete.stay');
			if (left.length) toasts.push(tr(`library.report.removed.${ids.length === 1 ? 'partOne' : 'partMany'}`, { ok: r.applied, total: ids.length }), 'info', { body: tr('mediafiles.bulk.failed', { names: left.join(', ') }) });
			else report('removed', 0, r.applied, note);
		}
		stopSelecting();
		await load();
	}
	function relinkTitles(ids: number[]) {
		if (ids.length) relinkDialog?.open(ids);
	}
	async function relinked(rs: RelinkResult[] | null) {
		relinkReport(rs);
		stopSelecting();
		await load();
	}
	// Move the selected titles' files to another folder of their kind; mixed kinds get no choice.
	async function moveTitles(ids: number[], folder: { id: number; label: string; path: string }) {
		busy = true;
		const failed = await eachTitle(ids, (id) => api.post(`/titles/${id}/move`, { library_folder_id: folder.id, apply: true }));
		busy = false;
		report('moving', failed, ids.length, folder.label || folder.path);
		stopSelecting();
		await load();
	}
	const moveItems = $derived.by<MenuItem[]>(() => {
		const kinds = new Set(pickedShown.map((t) => t.kind));
		if (kinds.size !== 1) return [];
		// An artist lives in a music folder.
		const k = [...kinds][0] === 'artist' ? 'music' : [...kinds][0];
		return folders.filter((f) => f.kind === k).map((f): MenuItem => ({ label: f.label || f.path, disabled: busy || !pickedShown.length, onselect: () => moveTitles(pickedShown.map((t) => t.id), f) }));
	});
	// Audio languages: the main copy of each ticked movie or show then needs them; artists are left out.
	let audioDialog = $state<HTMLDialogElement | null>(null);
	let audioCodes = $state('');
	const audioIds = $derived(pickedShown.filter((t) => t.kind === 'movie' || t.kind === 'show').map((t) => t.id));
	function askAudio() {
		audioCodes = '';
		audioDialog?.showModal();
	}
	async function setAudio() {
		const ids = audioIds;
		const codes = audioCodes.split(/[\s,;]+/).map((c) => c.trim().toLowerCase()).filter(Boolean);
		busy = true;
		let why = '';
		const failed = await eachTitle(ids, (id) => api.put(`/titles/${id}/versions/main`, { audio_languages: codes }).catch((e) => {
			why = message(e);
			throw e;
		}));
		busy = false;
		audioDialog?.close();
		// A bad code fails every title the same way; say why instead of only a count.
		if (failed && why) toasts.push(tr(`library.report.audio.${ids.length === 1 ? 'partOne' : 'partMany'}`, { ok: ids.length - failed, total: ids.length }), 'info', { body: why });
		else report('audio', failed, ids.length);
		await load();
	}
	// Tags on every ticked title at once (LibraryTagsDialog saves them; each title keeps its other tags).
	let tagsDialog = $state<{ open: (mode: 'add' | 'remove' | 'replace') => void } | null>(null);
	const tagsItems = $derived<MenuItem[]>((['add', 'remove', 'replace'] as const).map((m) => ({ label: tr(`mediafiles.select.${m}Tags`), icon: ({ add: 'plus', remove: 'x', replace: 'refresh' } as const)[m], disabled: busy || !pickedShown.length, onselect: () => tagsDialog?.open(m) })));
	const audioItem = $derived<MenuItem>({ label: tr('mediafiles.select.audio'), icon: 'globe', disabled: busy || !audioIds.length, onselect: askAudio });
	// Only rules that fit every ticked title (Music rules say "music", artist titles "artist").
	const rulesItems = $derived.by<MenuItem[]>(() => {
		const need = new Set((pickedShown.length ? pickedShown.map((t) => t.kind) : kind === 'all' ? [] : [kind]).map((k) => (k === 'artist' ? 'music' : k)));
		return rules.filter((r) => !r.kinds.length || [...need].every((k) => r.kinds.includes(k))).map((r): MenuItem => ({ label: r.name, disabled: busy || !pickedShown.length, onselect: () => setRules(pickedShown.map((t) => t.id), r) }));
	});
	// The bar's Quality menu: Pick rules, then audio languages.
	const qualityItems = $derived<MenuItem[]>(rulesItems.length && kind !== 'artist' ? [...rulesItems, { kind: 'separator' }, audioItem] : rulesItems);
	const musicItems = $derived<MenuItem[]>(
		kind === 'artist'
			? [
					{ label: tr('mediafiles.select.musicApply'), disabled: busy || !pickedShown.length, onselect: () => musicDefaults(pickedShown.map((t) => t.id), false) },
					{ label: tr('mediafiles.select.musicApplyWant'), disabled: busy || !pickedShown.length, onselect: () => musicDefaults(pickedShown.map((t) => t.id), true) }
				]
			: []
	);
	const folderItems = $derived<MenuItem[]>(
		kind === 'show'
			? (['', 'on', 'off'] as const).map((v): MenuItem => ({ label: tr(v === '' ? 'shows.page.seasonFoldersFollow' : v === 'on' ? 'shows.page.seasonFoldersOn' : 'shows.page.seasonFoldersOff'), disabled: busy || !pickedShown.length, onselect: () => setSeasonFolders(pickedShown.map((t) => t.id), v) }))
			: []
	);
	// Phones get the bar's actions as one menu (Downloads does the same).
	const phoneActs = $derived<MenuItem[]>([
		{ label: allPicked ? tr('mediafiles.select.none') : tr('mediafiles.select.all', { n: matched.toLocaleString(appLocale()) }), icon: 'check', onselect: pickAll },
		{ kind: 'separator' },
		...(laterIds.length ? ([{ label: tr('mediafiles.select.downloadNow', { n: laterIds.length }), icon: 'download', disabled: busy, onselect: () => downloadNow(laterIds) }] as MenuItem[]) : []),
		{ label: tr('mediafiles.select.keep'), icon: 'bellOn', disabled: busy || !pickedShown.length, onselect: () => setKeep(pickedShown.map((t) => t.id), true) },
		{ label: tr('mediafiles.select.stopKeeping'), icon: 'bell', disabled: busy || !pickedShown.length, onselect: () => setKeep(pickedShown.map((t) => t.id), false) },
		{ label: tr('mediafiles.select.searchNow'), icon: 'search', disabled: busy || !pickedShown.length, onselect: () => searchTitles(pickedShown.map((t) => t.id)) },
		...musicItems,
		...(kind === 'movie' ? ([{ label: tr('mediafiles.select.findCopy'), icon: 'copy', disabled: busy || !copyPicks.length, onselect: reviewCopies }] as MenuItem[]) : []),
		...(kind === 'artist' ? [] : [audioItem]),
		{ label: tr('library.rename.title'), icon: 'pencil', disabled: busy || !pickedShown.length, onselect: () => renameTitles(pickedShown.map((t) => t.id)) },
		...(session.s.handsOff ? [] : ([{ label: tr('mediafiles.bulk.relink'), icon: 'folder', disabled: busy || !pickedShown.length, onselect: () => relinkTitles(pickedShown.map((t) => t.id)) }] as MenuItem[])),
		...(rulesItems.length ? ([{ kind: 'separator' }, { kind: 'heading', label: tr('mediafiles.select.quality') }, ...rulesItems] as MenuItem[]) : []),
		...(folderItems.length ? ([{ kind: 'separator' }, { kind: 'heading', label: tr('shows.page.seasonFolders') }, ...folderItems] as MenuItem[]) : []),
		{ kind: 'separator' }, { kind: 'heading', label: tr('mediafiles.select.tags') }, ...tagsItems,
		...(moveItems.length > 1 ? ([{ kind: 'separator' }, { kind: 'heading', label: tr('library.page.moveTo') }, ...moveItems] as MenuItem[]) : [])
	]);
	function selectKey(e: KeyboardEvent) {
		if (selecting && e.key === 'Escape' && !removeDialog?.isOpen()) stopSelecting();
	}
	function progressText(t: TitleView): string {
		if (t.kind === 'show') return showProgress(t.show);
		if (t.kind === 'artist') return artistProgress(t.artist);
		return '';
	}
	function scrollKey() {
		const url = page.shallow?.url ?? page.url;
		return `${url.pathname}${url.search}|${view}`;
	}
	beforeNavigate(({ to: target }) => {
		if (!target || target.url.pathname === page.url.pathname) return;
		try {
			const suffix = target.url.pathname.slice(page.url.pathname.length + 1);
			const opened = target.url.pathname.startsWith(`${page.url.pathname}/`) && /^\d+$/.test(suffix) ? Number(suffix) : null;
			// Kept with the place: the list's width (it sets the columns) and a title on screen, to come back by at another width.
			const here = { x: window.scrollX, y: window.scrollY, w: listWidth, a: anchorOf([...document.querySelectorAll('.library [data-title-id]')], window.innerHeight, opened) ?? undefined };
			if (kind === 'movie' && here.a) here.a.offset = movies.offsetOf(here.a.id);
			// A place still waiting for the list is the place: leaving again before it is put back keeps it, not the top.
			const saved = { key: scrollKey(), ...(restoreScroll?.peek() ?? here), titleId: opened ?? lastOpenedId };
			sessionStorage.setItem('holyarrs.preview.library-scroll', JSON.stringify(saved));
			const url = page.shallow?.url ?? page.url;
			const views = JSON.parse(sessionStorage.getItem('holyarrs.preview.library-views') ?? '{}');
			views[kind] = { ...saved, href: url.pathname + url.search };
			sessionStorage.setItem('holyarrs.preview.library-views', JSON.stringify(views));
		} catch { /* Scroll memory is optional when storage is unavailable. */ }
	});
	$effect(() => {
		const position = restoreScroll?.take(scrollKey(), !loaded || indexed.pending || listWaits(filter, grouped, view, waiting), loaded);
		if (!position) return;
		// The list may need a frame or two to reach its full length: keep the place until it lands (at most 4 s), and let go at the first scroll, tap or key.
		const at = lander(position.y);
		const step = () => {
			const fallback = position.a?.offset !== undefined && kind === 'movie' ? movies.titleAt(position.a.offset) : undefined;
			const y = placeTop(position, listWidth, (id) => list?.topOf(id) ?? (fallback && list?.topOf(fallback)), window.innerHeight, kind === 'movie');
			window.scrollTo({ left: position.x, top: y, behavior: 'instant' });
			return at(window.scrollY, document.documentElement.scrollHeight - window.innerHeight, y);
		};
		void tick().then(() => {
			if (mounted) stopRestore = untilSettled(step, 4000);
		});
	});
	let loadedKind: Kind | '' = '', loadSeq = 0;
	// Puts the kept list for a kind on screen; true when it needs no new read.
	function showKept(k: Kind, onlyFresh = false): boolean {
		if (k === 'movie') return false;
		const kept = keptGrid(api, k, gridWho());
		if (!kept || (onlyFresh && !kept.fresh)) return false;
		otherTitles = kept.titles; myId = session.s.id; error = ''; loaded = true; loadRevision++;
		if (kept.fresh) loadedKind = k, loadSeq++;
		return kept.fresh;
	}
	async function load(forKind = kind): Promise<boolean> {
		loadedKind = forKind;
		const seq = ++loadSeq;
		try {
			if (forKind === 'movie') {
				const changed = !movies.matches(movieQuery, movieScope);
				if (changed) { movies.reset(movieQuery, movieScope); stopSelecting(); loaded = false; }
				const anchor = restoreScroll?.peek()?.a?.id ?? (changed ? undefined : anchorOf([...document.querySelectorAll('.library [data-title-id]')], window.innerHeight, null)?.id);
				const ok = await movies.read(restoreScroll?.peek()?.a?.offset ?? (changed ? 0 : movies.start), anchor, !changed);
				if (seq === loadSeq && mounted && ok) { myId = session.s.id; error = ''; loadRevision++; }
				return ok;
			}
			const next = await libraryGrid(api, forKind, gridWho());
			if (seq !== loadSeq || !mounted) return true;
			otherTitles = next; myId = session.s.id; error = ''; loadRevision++;
			return true;
		} catch (e) {
			if (seq !== loadSeq || !mounted) return false;
			error = message(e); return false;
		} finally {
			if (seq === loadSeq && mounted) loaded = true;
		}
	}
	const reloader = createReloader(() => load(kind)), reload = () => reloader.trigger();
	async function retryLoad() { reloader.reset(); loaded = false; await load(kind); }
	$effect(() => {
		const k = kind;
		const query = k === 'movie' ? movieQuery : '', scope = k === 'movie' ? movieScope : '';
		if (!mounted || (k === loadedKind && (k !== 'movie' || movies.matches(query, scope)))) return;
		reloader.reset();
		if (k === 'movie' || (!keptGrid(api, k, gridWho()) && !api.has(libraryGridPath(k)))) loaded = false;
		untrack(() => showKept(k) || void load(k));
	});
	$effect(() => {
		if (kind !== 'movie' || !movies.view || !(sortOpen || folderChoicesFor(folders, 'movie').length > 1 || filter.status === 'missing' || filter.status === 'better')) return;
		const revision = movies.revision;
		untrack(() => void movies.loadFacets(revision));
	});
	async function loadMovieOffset(offset: number, locate?: number) {
		try { await movies.read(offset, locate); } catch (e) { error = message(e); }
	}
	onMount(() => {
		mounted = true;
		if (canManage) void loadFolders();
		try {
			const views = JSON.parse(sessionStorage.getItem('holyarrs.preview.library-views') ?? '{}');
			const saved = views[kind] ?? JSON.parse(sessionStorage.getItem('holyarrs.preview.library-scroll') ?? 'null');
			if (saved?.key === scrollKey() && Number.isFinite(saved.x) && Number.isFinite(saved.y) && saved.x >= 0 && saved.y >= 0) {
				// Until it is put back, the first scroll, tap or key drops it, as does another list (filter, kind or view).
				const a = Number.isSafeInteger(saved.a?.id) && Number.isFinite(saved.a?.top) ? { id: saved.a.id, top: saved.a.top, offset: Number.isSafeInteger(saved.a.offset) ? saved.a.offset : undefined } : undefined;
				restoreScroll = placeGate({ x: saved.x, y: saved.y, w: Number.isFinite(saved.w) ? saved.w : undefined, a }, saved.key);
				lastOpenedId = Number.isSafeInteger(saved.titleId) && saved.titleId > 0 ? saved.titleId : null;
			}
		} catch { /* Start normally if a saved position is unavailable. */ }
		if (!showKept(kind, true)) void load(kind);
		const offs = [live.on('title', reload), live.on('slot', reload), live.on('resync', reload)];
		return () => {
			offs.forEach((off) => off());
			reloader.stop(); restoreScroll?.stop(); stopRestore();
			mounted = false; movies.reset();
		};
	});
</script>

<svelte:head><title>{kindTitle} · HolyArrs</title></svelte:head>
<svelte:window onkeydown={selectKey} />

<div class="library" class:selecting>
	<h1 class="sr-only">{kindTitle}</h1>
	<LibraryToolbar phone={phoneBar} wide={!phone} {kind} {loaded} {error} {countText} {kinds} sidebarCollapsed={dlTop.collapsed} {sortFilter} {view} {setView} {sizeItems} {posterSize} {density} {listWidth} {filtersOn} bind:sortOpen bind:findOpen {findWords} bind:q={() => q, (v) => { movieSearch.typed(); q = v; }} {syncUrl} {columns} {cutIds} {libKind} {setColumns} {canManage} shownCount={matched} {selecting} {startSelecting} {stopSelecting} {addItems} {musicFix} {leavingCount} deletedCount={!partOff('movies') || !partOff('shows') || !partOff('music') ? deletedCount : null}>
		{#snippet sidebarButton()}<IconButton icon="sidebar" label={tr('library.page.showSidebar')} onclick={() => dlTop.toggle()} data-testid="library-side-btn" />{/snippet}
		{#snippet find()}<DlFind bind:term={() => q, setQ} shown={matched} total={kindTotal} searchKey={dlTop.searchKey} placeholder={findWords} note={loaded && !error ? countText : ''} testid="library-find" />{/snippet}
	</LibraryToolbar>
	{#if phoneBar}
		<Sheet bind:open={sortOpen} title={tr('library.page.sortAndFilter')} placement="bottom">{@render sortFilter()}{#snippet footer()}{@render savedFilters(true)}{/snippet}</Sheet>
	{/if}

	{#if filtersOn || q || grouped}
		<div class="chips" role="group" aria-label={tr('library.page.activeFilters')} in:grow out:shrink>
			{#if filter.folder && !(canManage && kind !== 'all' && folderChoicesFor(folders, kind).length > 1)}<Chip label={folders.find((f) => f.id === filter.folder)?.label || folders.find((f) => f.id === filter.folder)?.path || tr('mediafiles.sortFilter.folderId', { id: filter.folder })} selected onclick={() => setFilter({ folder: 0 })} onremove={() => setFilter({ folder: 0 })} />{/if}
			{#if filter.status !== 'all'}<Chip label={filters.find(([f]) => f === filter.status)?.[1] ?? ''} selected onclick={() => setFilter({ status: 'all' })} onremove={() => setFilter({ status: 'all' })} />{/if}
			{#if filter.kept !== 'any'}<Chip label={filter.kept === 'on' ? tr('mediafiles.sortFilter.kept') : filter.kept === 'later' ? tr('mediafiles.state.forLater') : tr('mediafiles.state.notKept')} selected onclick={() => setFilter({ kept: 'any' })} onremove={() => setFilter({ kept: 'any' })} />{/if}
			{#if filter.asker !== 'anyone'}<Chip label={filter.asker === 'me' ? tr('library.page.askedByMe') : tr('library.page.askedBy', { name: askers.find((p) => String(p.id) === filter.asker)?.name ?? tr('library.page.someone') })} selected onclick={() => setFilter({ asker: 'anyone' })} onremove={() => setFilter({ asker: 'anyone' })} />{/if}
			{#if filter.series}<Chip label={tr('library.page.collectionChip', { name: seriesName(filter.series) })} selected onclick={() => setFilter({ series: 0 })} onremove={() => setFilter({ series: 0 })} />{/if}
			{#if filter.codec}<Chip label={codecLabel(filter.codec)} selected onclick={() => setFilter({ codec: '' })} onremove={() => setFilter({ codec: '' })} />{/if}
			{#if filter.resolution}<Chip label={resolutionLabel(filter.resolution)} selected onclick={() => setFilter({ resolution: 0 })} onremove={() => setFilter({ resolution: 0 })} />{/if}
			{#if filter.subs}<Chip label={tr('library.page.missingSubs')} selected onclick={() => setFilter({ subs: false })} onremove={() => setFilter({ subs: false })} />{/if}
			{#if filter.mine}<Chip label={tr('mediafiles.myStuff')} selected onclick={() => setFilter({ mine: false })} onremove={() => setFilter({ mine: false })} />{/if}
			{#if filter.watched}<Chip label={tr('mediafiles.watched.byAnyone')} selected onclick={() => setFilter({ watched: false })} onremove={() => setFilter({ watched: false })} />{/if}
			{#if filter.copies}<Chip label={tr('mediafiles.copies.moreThanOne')} selected onclick={() => setFilter({ copies: false })} onremove={() => setFilter({ copies: false })} />{/if}
			{#if filter.length}<Chip label={tr('mediafiles.sortFilter.lengthOff')} selected onclick={() => setFilter({ length: false })} onremove={() => setFilter({ length: false })} />{/if}
			{#if q}<Chip label={tr('library.page.searchChip', { q })} selected onclick={clearSearch} onremove={clearSearch} />{/if}
			{#if grouped}<Chip label={tr('library.page.grouped')} selected onclick={() => { groupSets = false; syncUrl(); }} onremove={() => { groupSets = false; syncUrl(); }} />{/if}
			{#if grouped && missingMode !== 'off'}<Chip label={tr(missingMode === 'only' ? 'mediafiles.sortFilter.onlyMissing' : 'mediafiles.sortFilter.showMissing')} selected onclick={() => { missingMode = 'off'; syncUrl(); }} onremove={() => { missingMode = 'off'; syncUrl(); }} />{/if}
			{#if allMissing.length >= 2}<Button size="sm" icon="plus" onclick={() => flow?.askAll(tr('mediafiles.missing.allCollections'), allMissing)} data-testid="add-all-missing">{tr(allMissing.some((c) => flow?.action(c) === 'add') ? 'mediafiles.missing.addAll' : 'mediafiles.missing.askAll', { n: allMissing.length })}</Button>{/if}
			<Button variant="plain" size="md" onclick={clearFilters}>{tr('library.page.clear')}</Button>
			{#if canManage && filter.subs && matched}<span class="t-miss"><Button size="md" icon="search" busy={subsSearching} onclick={searchMissingSubs} data-testid="search-missing-subtitles">{tr('library.page.searchSubs')}</Button></span>{/if}
			{#if canManage && filter.status === 'missing' && missingCount}<span class="t-miss"><Button size="md" icon="search" disabled={searchingAll} onclick={() => missingDialog?.showModal()} data-testid="search-all-missing">{missingWhat}</Button></span>{/if}
			{#if canManage && filter.status === 'better' && betterCount}<span class="t-miss"><Button size="md" icon="search" disabled={searchingAll} onclick={() => missingDialog?.showModal()} data-testid="search-all-better">{tr(`library.page.searchAllBetter.${kind}`)}</Button></span>{/if}
		</div>
	{/if}
	{#if canManage}<LibraryFolderRow {kind} {folders} chosen={filter.folder} count={(id) => (loaded && (kind!=='movie' || movies.facets) ? (counts.folders.get(id) ?? 0) : undefined)} choose={(id) => setFilter({ folder: id })} />{/if}{#if searchError && !error}<p class="search-error" role="alert"><Icon name="alert" size={16} />{plainReason(searchError).text}</p>{/if}
	<LibraryList pages={kind==='movie'?movies:undefined} {loadMovieOffset} bind:this={list} {titles} {shown} {loaded} {error} {view} {kind} {libKind} {filter} {sort} {grouped} missing={grouped ? missingMode : 'off'} {missingOfSet} {keepOf} setKeepSet={canManage ? setKeepSet : undefined} {flow} {kindTitle} q={movieSearch.words} {filtersOn} {who} {canManage} {selecting} {picked} {lastOpenedId} {chosenCols} {density} {posterSize} {posterDetail} {posterDates} {seriesOfTitle} {seriesName} {phone} bind:listWidth bind:cutIds bind:gridEl bind:listEl {progressText} {artistHref} {episodeLabel} {retryLoad} {clearFilters} {togglePick} {startSelecting} {setSort} {searchTitles} {setKeep} {refreshTitle} />
	<LibrarySelectBar {selecting} {phone} {kind} {busy} pickedCount={pickedShown.length} pickedIds={pickedShown.map((t) => t.id)} shownCount={matched} {allPicked} copyPicksCount={copyPicks.length} {phoneActs} {moveItems} {musicItems} {folderItems} {tagsItems} rulesItems={qualityItems} {pickAll} {setKeep} {searchTitles} {laterIds} {downloadNow} {reviewCopies} {renameTitles} {relinkTitles} relinkOn={!session.s.handsOff} {askDelete} {stopSelecting} />
</div>

{#if grouped && missingMode !== 'off'}<QuickAsk bind:this={flow} onadded={() => void load()} />{/if}
<LibraryTagsDialog bind:this={tagsDialog} titles={pickedShown} bind:busy ondone={(_m, failed, total) => { report('tags', failed, total); void load(); }} />
<LibraryRemoveDialog bind:this={removeDialog} word={deleteWord} bind:busy ondone={removed} />
<LibraryRelinkDialog bind:this={relinkDialog} bind:busy ondone={relinked} />
<LibraryDialogs bind:copyDialog bind:missingDialog bind:saveDialog bind:copyPreview bind:saveName {busy} better={filter.status === 'better'} missingCount={filter.status === 'better' ? betterCount : missingCount} {searchingAll} {findCopies} searchAllMissing={searchAll} {saveCurrent} bind:renameDialog bind:renameIds {renamed} bind:audioDialog bind:audioCodes audioCount={audioIds.length} {setAudio} />

{#snippet musicFix()}{#if canManage && (kind === 'artist' || kind === 'all') && !partOff('music')}<UnmatchedMusicNote unmatched betterCount={kind === 'artist' ? betterCount : 0} searching={searchingAll} onfind={() => (setFilter({ status: 'better' }), missingDialog?.showModal())} />{/if}{/snippet}

{#snippet sortFilter()}
	<LibrarySortFilter {kind} {sort} {filter} {counts} {askers} {series} {folders} subsTitles={kind==='movie'?canManage && !partOff('subtitles'):!!subsTitles} anyoneWatched={!!marks.anyone} loaded={loaded && (kind!=='movie' || !!movies.facets)} {myId} {canManage} anyPart={!partOff('movies') || !partOff('shows') || !partOff('music')} {deletedCount} bind:groupSets bind:missingMode phone={phoneBar} wide={!phone} {view} {sizeItems} foot={panelFoot} {setSort} {setFilter} {syncUrl} onclose={() => (sortOpen = false)} />
{/snippet}

{#snippet panelFoot()}{@render savedFilters(false)}{/snippet}

{#snippet savedFilters(sheet: boolean)}
	<LibrarySavedFilters {sheet} {saved} {filter} {filtersOn} canSave={filtersOn > 0 || sort.key !== defaultSort(kind === 'all' ? 'all' : kind).key || sort.dir !== defaultSort(kind === 'all' ? 'all' : kind).dir} {applySaved} {forget} {clearFilters} openSave={() => { sortOpen = false; saveName = ''; saveDialog?.showModal(); }} />
{/snippet}

<style>
	.library { display: flex; flex-direction: column; gap: 14px; padding-bottom: 48px; min-width: 0;
		/* The sheet Home's tiles and the Requests cards are made of: lit from above, a hairline, one long soft shadow. */
		--sheet-a: var(--theme-sheet-a, light-dark(#ffffff, #212126)); --sheet-b: var(--theme-sheet-b, light-dark(#f6f7fa, #17171a));
		--edge: inset 0 1px 0 light-dark(rgb(255 255 255 / 95%), rgb(255 255 255 / 10%)), inset 0 0 0 1px light-dark(rgb(30 36 58 / 9%), rgb(255 255 255 / 6%));
		--drop: 0 1px 2px light-dark(rgb(20 24 40 / 5%), rgb(0 0 0 / 40%)), 0 18px 32px -20px light-dark(rgb(20 24 40 / 30%), rgb(0 0 0 / 85%)); }
	.library.selecting { padding-bottom: 112px; }
	.chips .t-miss { display: inline-flex; margin-left: auto; }
	.chips { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; min-width: 0; }
	.search-error { display: flex; align-items: center; gap: 8px; margin: 0; padding: 10px 12px; border-radius: var(--r-btn); background: var(--surface-2); color: var(--fail); font: var(--t-callout); }
	@media (max-width: 639px) {
		.chips .t-miss { flex-basis: 100%; }
		.chips .t-miss :global(button) { width: 100%; }
	}
</style>
