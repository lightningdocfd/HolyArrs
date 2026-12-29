<script lang="ts">
	import { ask } from '#lib/ui/ask.svelte.ts';
	import { t, tn } from '#lib/core/i18n/i18n.svelte.ts';
	import { titleArtOf } from '#lib/mediafiles/index.ts';
	import { decisionName, manyWords, mergeRest, removeBody, removeFilesWords, removeDeletesFiles, removeTitle, doneLine, doneInLibrary, hideDropsImport, finishedOwn, removeStart, releaseOf, withRelease, type ReleaseChoice, rowName, rowPath, type DownloaderSettings, type DownloaderView, type RemoveChoice, applyPatch, fromAnswer, isDl, mergeClient, wentStale, type Sync, dlPush, decisions, refreshDecisions, DlSections, ConfirmMatch, byDownload, AddTorrents, SteerSheet, BULK_DONE, byClient, oneByOne, type BulkAction, showsReview, mayRemove, hideJobs, hidesOnly, removedWords, skippedWords, expand, groupRows, spaceLine, type SpaceWait, SpaceWaits } from '#lib/downloads/index.ts';
	import { onMount } from 'svelte';
	import { page } from '$app/state';
	import { to } from '#lib/core/paths.ts';
	import { dlScope } from '#lib/core/search-field.svelte.ts';
	import { api, message } from '#lib/core/api.ts';
	import { serverWords } from '#lib/core/i18n/server-words.ts';
	import { live } from '#lib/core/live.svelte.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import { type Decision, type DownloadRow } from '#lib/core/types.ts';
	type ClientHealth = { id: number; name: string; health: 'ok' | 'slow' | 'offline' | 'waiting' | 'checking' | 'degraded' | (string & {}); stale?: boolean; seen_at?: string };
	let spaceWaits = $state<SpaceWait[]>([]);
	type ViewAnswer = { space_waits?: SpaceWait[]; downloads: DownloadRow[]; totals?: { speed: number; up_speed: number }; clients?: ClientHealth[]; outside_total?: number; outside_rest?: Rest; own_rest?: Rest; next_cursor?: string; boot?: string; revs?: Record<string, number> };
	import { session } from '#lib/core/session.svelte.ts';
	import Button from '#lib/ui/Button.svelte';
	import Sheet from '#lib/ui/Sheet.svelte';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import LoadError from '#lib/ui/LoadError.svelte';
	import type { ImportRecord, Rest, SteerMode } from '#lib/downloads/index.ts';
	
	// Someone who may not manage the Library only watches the downloads for what they asked for.
	const watch = $derived(!session.can('manage_library'));
	// Raw: rows are only ever replaced (patches and reads build new arrays), so 2,000 rows are not wrapped in proxies on every patch.
	let rows = $state.raw<DownloadRow[]>([]);
	let imports = $state<ImportRecord[]>([]);
	let loaded = $state(false);
	// Counts the list reads, so the Confirm match banner reads again with them.
	let reads = $state(0);
	// Posters by title id, for the rows here only, never the whole Library; until they arrive the rows show plain poster tiles (no initials).
	let art = $state.raw<Map<number, string>>(new Map());
	let titlesReady = $state(false);
	let error = $state('');
	// Calm notes for side reads that failed (posters, remove defaults, the Downloader list) and for torrent clients that are slow or down.
	let sideNotes = $state<Record<string, string>>({});
	let clientHealth = $state<ClientHealth[]>([]);
	let upTotal = $state<number | undefined>(undefined);
	// Outside torrents come 2,000 at a time; the list asks for the next 2,000 as it scrolls near its end.
	let outsideLimit = $state(2000);
	let moreOutside = $state(false);
	// Torrents HolyArrs did not add that this page has not loaded, per Downloader and stage: the tabs count them too.
	let outsideRest = $state<Rest>({});
	// The most torrents the server sends that it did not add (outsideMax in routes_downloads.go); the tabs still count the rest.
	const outsideMax = 5000;
	// HolyArrs' own finished history comes 100 rows at first, more as the list scrolls (ViewMax in routes_downloads.go); every download still in a Downloader comes whatever its age.
	const ownMax = 5000;
	let ownLimit = $state(100);
	// HolyArrs' own older downloads this page has not loaded, per Downloader and stage: the tabs count them too.
	let ownRest = $state<Rest>({});
	const ownLeft = $derived(Object.values(ownRest).some((e) => Object.values(e.stages ?? {}).some((n) => (n ?? 0) > 0)));
	const viewQuery = (client = 0) => `/downloads/view?limit=${ownLimit}${client ? `&client=${client}` : ''}${outsideLimit > 200 ? `&outside_limit=${outsideLimit}` : ''}`;
	const clientNotes = $derived(clientHealth.filter((c) => c.health !== 'ok').map((c) => t(c.health === 'waiting' ? 'downloads.page.waiting' : c.stale ? 'downloads.page.stale' : 'downloads.page.notAnswering', { name: c.name })));
	const notes = $derived([...Object.values(sideNotes), ...clientNotes]);
	function note(key: string, text: string) {
		sideNotes = { ...sideNotes, [key]: text };
	}
	function clearNote(key: string) {
		if (!(key in sideNotes)) return;
		const { [key]: _, ...rest } = sideNotes;
		sideNotes = rest;
	}
	let settings = $state<DownloaderSettings | null>(null);
	let openId = $state(0);
	// A torrent Downloader brings the Seeding sub-tab under Done.
	let torrent = $state(false);
	// The torrent Downloaders a manager can add torrents to by hand.
	let torrentClients = $state<{ id: number; name: string; category: string }[]>([]);
	let addOpen = $state(false);
	// Imports belong to their download's row.
	const importOf = $derived(byDownload(imports));

	// Needs a decision lives on the rows: a download whose Slots wait for a person sits in the Queue and its details hold the choices. A decision with no download in the list (HolyArrs ran out of Releases before any download) gets a row of its own.
	const rowIds = $derived(new Set(rows.map((r) => r.id)));
	const decisionsByDownload = $derived.by(() => {
		const m = new Map<number, Decision[]>();
		for (const d of decisions.items) {
			if (!d.download_id || !rowIds.has(d.download_id)) continue;
			let list = m.get(d.download_id);
			if (!list) {
				list = [];
				m.set(d.download_id, list);
			}
			list.push(d);
		}
		return m;
	});
	function decisionRow(d: Decision): DownloadRow {
		return {
			id: -d.slot_id,
			phase: 'needs_a_decision',
			state: '',
			label: t('downloads.status.review'),
			text: '',
			progress: 0,
			speed: 0,
			active: false,
			name: d.release_name ?? decisionName(d),
			title: d.title,
			title_id: d.title_id,
			year: d.year,
			version: d.version,
			downloader: '',
			size: 0,
			updated_at: d.since,
			can_act: false,
			kind: d.kind,
			album: d.album,
			covers: d.episode ? `${d.episode.label}${d.episode.name ? ` ${d.episode.name}` : ''}` : undefined,
			artwork: d.artwork
		};
	}
	// Search again on a decision row of its own: the decision leaves the list while the search runs and comes back if nothing passes. Its row is held meanwhile (at most a minute) so the open details stay open.
	let held = $state<DownloadRow | null>(null);
	let heldTimer: ReturnType<typeof setTimeout> | undefined;
	function holdSearch(slotID: number) {
		const r = openId === -slotID ? decisions.items.find((d) => d.slot_id === slotID) : undefined;
		if (!r) return;
		held = decisionRow(r);
		heldLeft = false;
		clearTimeout(heldTimer);
		heldTimer = setTimeout(() => (held = null), 60_000);
	}
	const pendingSpace = $derived(spaceWaits.filter((w) => !w.download_id || !rowIds.has(w.download_id)));
	// Desktop shows these in the status popover, once each: two waits can read the same.
	const popNotes = $derived([...notes, ...(watch ? [] : new Set(pendingSpace.map((w) => `${w.name} · ${spaceLine(w)}`)))]);
	const spaceById = $derived(new Map(spaceWaits.map((w) => [w.download_id, w])));
	const baseRows = $derived([
		...groupRows(rows).map((r) => (spaceById.has(r.id) ? { ...r, spaceNote: spaceLine(spaceById.get(r.id)!) } : r)).map((r) => (showsReview(r, decisionsByDownload.has(r.id)) ? { ...r, phase: 'needs_a_decision', label: t('downloads.status.review') } : r)),
		...decisions.items.filter((d) => !(d.download_id && rowIds.has(d.download_id))).map(decisionRow)
	]);
	const allRows = $derived(held && openId === held.id && !baseRows.some((r) => r.id === held!.id) ? [...baseRows, held] : baseRows);
	// Text, so a row that only moves on (progress, speed) does not ask again.
	const artIds = $derived([...new Set(allRows.flatMap((r) => (!r.artwork && r.title_id ? [r.title_id] : [])))].sort((a, b) => a - b).join(','));
	let artAsk = 0;
	$effect(() => {
		if (!loaded) return;
		const ask = ++artAsk;
		let failed = false;
		void titleArtOf(artIds.split(',').map(Number), () => (failed = true)).then((m) => {
			if (ask !== artAsk) return;
			[art, titlesReady] = [m, true];
			if (failed) note('titles', t('downloads.page.noPosters')); else clearNote('titles');
		});
	});
	// The decision left and came back, or the details closed: the held row is done.
	let heldLeft = false;
	$effect(() => {
		if (!held) return;
		const there = decisions.items.some((d) => d.slot_id === -held!.id);
		if (!there) heldLeft = true;
		if (openId !== held.id || (there && heldLeft)) {
			held = null;
			heldLeft = false;
		}
	});
	function decisionsOf(r: DownloadRow): Decision[] {
		if (r.client_item) return [];
		return r.id < 0 ? decisions.items.filter((d) => d.slot_id === -r.id) : (decisionsByDownload.get(r.id) ?? []);
	}

	// When the open row goes away (its decision was settled), its details close.
	$effect(() => {
		if (loaded && openId && !allRows.some((r) => r.id === openId)) openId = 0;
	});

	// &open=<download id> or &slot=<slot id> (Home's Needs attention, the alerts list) opens that row's details once per navigation (page.url is a new object each time, so the same pin followed again reopens its row): a second link followed while already on Downloads opens its own row.
	let handled: typeof page.url | null = null;
	$effect(() => {
		const link = page.url;
		if (handled === link || !loaded) return;
		const q = page.url.searchParams;
		const dl = Number(q.get('open'));
		const slot = Number(q.get('slot'));
		if (!dl && !slot) {
			handled = link;
			return;
		}
		const d = slot ? decisions.items.find((x) => x.slot_id === slot) : undefined;
		// The decisions are still loading. A watcher has none to wait for: the link opens only a row already in the list.
		if (slot && !d && decisions.items.length === 0 && !watch) return;
		handled = link;
		const id = dl || (d?.download_id && rowIds.has(d.download_id) ? d.download_id : -slot);
		if (allRows.some((r) => r.id === id)) openId = id;
	});

	// A client item (a torrent HolyArrs did not send, or one older than the list) has no download id: it gets a stable stand-in id for this visit, below every decision row's.
	const clientIds = new Map<string, number>();
	let nextClientId = -1_000_000_000;
	function withId(r: DownloadRow): DownloadRow {
		if (!r.client_item || !r.hash) return r;
		const key = `${r.downloader_id}:${r.hash}`;
		let id = clientIds.get(key);
		if (id === undefined) clientIds.set(key, (id = nextClientId--));
		return { ...r, id };
	}

	// Push updates: the view answer carries each client's rev, and patches on /live keep the rows current between reads. No revs means the background reader is not running (safe mode), so the page reads every 10 s instead.
	let sync: Sync | null = null;
	const pushHealthy = () => sync !== null && live.status.state === 'live';
	function interest() {
		if (sync && document.visibilityState === 'visible') live.interest('downloads');
	}

	function onDl(data: unknown) {
		if (!sync || !isDl(data)) return;
		if (data.kind === 'health') {
			const h: ClientHealth = { id: data.client, name: data.name ?? '', health: data.health, stale: data.stale, seen_at: data.seen_at };
			if (wentStale(clientHealth.find((c) => c.id === h.id), data)) soon();
			clientHealth = clientHealth.some((c) => c.id === h.id) ? clientHealth.map((c) => (c.id === h.id ? { ...h, name: h.name || c.name } : c)) : [...clientHealth, h];
			return;
		}
		const out = applyPatch(rows, sync, data, withId);
		if (out.kind === 'reread') {
			if (out.client === undefined) soon();
			else rereadClient(out.client);
		}
		else if (out.kind === 'applied') {
			rows = out.rows;
			sync = out.sync;
			if (out.upTotal !== undefined) upTotal = out.upTotal;
		}
	}

	let moreBusy = false;
	// all: a tab is empty only because its torrents are not loaded yet, so load every one left at once.
	async function showMore(all = false) {
		const ownMore = ownLeft && ownLimit < ownMax;
		const outsideMore = moreOutside && outsideLimit < outsideMax;
		if (moreBusy || (!ownMore && !outsideMore)) return;
		moreBusy = true;
		if (ownMore) ownLimit = all ? ownMax : Math.min(ownLimit + 500, ownMax);
		if (outsideMore) outsideLimit = all ? outsideMax : Math.min(outsideLimit + 2000, outsideMax);
		await load();
		moreBusy = false;
	}

	// Reads can overlap (a timed read, then a Remove's own read): only the newest one is applied, so an older answer never brings a removed row back.
	let loadSeq = 0;
	async function load() {
		const seq = ++loadSeq;
		try {
			const [d, i] = await Promise.all([
				api.get<ViewAnswer>(viewQuery()),
				watch ? Promise.resolve({ imports: [] as ImportRecord[] }) : api.get<{ imports: ImportRecord[] }>('/imports?limit=100')
			]);
			if (seq !== loadSeq) return;
			rows = d.downloads.map(withId);
			clientHealth = d.clients ?? [];
			spaceWaits = d.space_waits ?? [];
			upTotal = d.totals?.up_speed;
			moreOutside = !!d.next_cursor;
			outsideRest = d.outside_rest ?? {};
			ownRest = d.own_rest ?? {};
			const was = sync;
			sync = fromAnswer(d);
			dlPush.on = sync !== null;
			if (sync && !was) interest();
			imports = i.imports;
			reads++;
			error = '';
		} catch (e) {
			if (seq === loadSeq) error = message(e);
		} finally {
			loaded = true;
		}
	}

	// A gap on one client rereads that client's page only (its rows and rev); the other clients keep their rows and keep applying patches.
	const rereading = new Set<number>();
	function rereadClient(id: number) {
		if (rereading.has(id)) return;
		rereading.add(id);
		api
			.get<ViewAnswer>(viewQuery(id))
			.then((d) => {
				if (!sync) return;
				if (d.boot && sync.boot && d.boot !== sync.boot) return soon();
				const out = mergeClient(rows, sync, id, d.downloads.map(withId), d.revs);
				rows = out.rows;
				sync = out.sync;
				// That client has more torrents than this page holds: offer them.
				if (d.next_cursor) moreOutside = true;
				// Only that client's left-out torrents changed.
				if (d.outside_rest) outsideRest = { ...outsideRest, [String(id)]: d.outside_rest[String(id)] ?? {} };
				if (d.own_rest) ownRest = { ...ownRest, [String(id)]: d.own_rest[String(id)] ?? {} };
			})
			.catch(() => soon())
			.finally(() => rereading.delete(id));
	}

	// Live news comes often while something downloads: read again at most once every 400 ms.
	let timer: ReturnType<typeof setTimeout> | undefined;
	function soon() {
		if (timer) return;
		timer = setTimeout(() => {
			timer = undefined;
			void load();
		}, 400);
	}

	onMount(() => {
		void load();
		// The remove defaults are a settings read; without that permission the server's own defaults stand (no 403 in the console).
		if (session.can('settings')) api
				.get<DownloaderSettings>('/settings/downloaders')
				.then((s) => (settings = s))
				.catch(() => note('settings', t('downloads.page.noDefaults')));
		if (session.can('manage_library'))
			api
				.get<{ downloaders: DownloaderView[] }>('/downloaders')
				.then((r) => {
					// Add offers only Downloaders that take writes; a read-only one would refuse the add.
					torrentClients = r.downloaders.filter((d) => d.protocol === 'torrent' && d.kind === 'qbittorrent' && d.writable).map((d) => ({ id: d.id, name: d.name, category: d.category }));
					torrent = torrentClients.length > 0;
				})
				.catch(() => note('downloaders', t('downloads.page.noDownloaders')));
		if (!watch) void refreshDecisions();
		// Library and download news on /live is for managers; a watcher receives only dl patches (push mode).
		const offs = watch ? [] : ['download', 'slot', 'import', 'resync'].map((t) => live.on(t, soon));
		const decOffs = watch ? [] : ['slot', 'releases', 'resync'].map((t) => live.on(t, () => void refreshDecisions()));
		const offDl = live.on('dl', onDl);
		// Without a healthy stream (no reader, or the stream failed) the page reads again every 10 s while visible.
		const watchPoll = setInterval(() => {
			if (document.visibilityState === 'visible' && !pushHealthy()) soon();
		}, 10_000);
		// With push: a slow safety read, and the server is told someone watches (faster client reads).
		const safety = setInterval(() => {
			if (pushHealthy() && document.visibilityState === 'visible') soon();
		}, 30_000);
		const interestPoll = setInterval(interest, 30_000);
		// Back on the tab: read at once instead of waiting for the next tick.
		const back = () => {
			if (document.visibilityState === 'visible') void load();
		};
		document.addEventListener('visibilitychange', back);
		return () => {
			document.removeEventListener('visibilitychange', back);
			offs.forEach((off) => off());
			decOffs.forEach((off) => off());
			offDl();
			dlPush.on = false;
			clearTimeout(timer);
			clearInterval(watchPoll);
			clearInterval(safety);
			clearInterval(interestPoll);
		};
	});

	function who(r: DownloadRow) {
		const n = rowName(r);
		return manyWords(r.kind) && r.covers ? `${n} ${r.covers}` : n;
	}

	let busy = $state(0);
	async function markFailed(r: DownloadRow) {
		if (!(await ask(t('downloads.page.markFailedAsk', { name: who(r) }), { yes: t('ui.ask.markFailed') }))) return;
		busy = r.id;
		try {
			await api.post(`/downloads/${r.id}/mark-failed`);
			toasts.push(t('downloads.page.markedFailed'), 'ok', { body: t('downloads.page.nextRelease') });
			await load();
		} catch (e) {
			toasts.push(t('downloads.page.markFailedFailed'), 'fail', { body: message(e) });
		} finally {
			busy = 0;
		}
	}

	// The Remove dialog: one download, or a selection. Delete files is off unless asked for (Shift+Delete), except a HolyArrs download follows the remove defaults in Settings.
	let removeOpen = $state(false);
	let targets = $state<DownloadRow[]>([]);
	const target = $derived(targets.length === 1 ? targets[0] : null);
	let choice = $state<RemoveChoice>(removeStart(null));
	let removeError = $state('');
	const releaseChoices: { value: ReleaseChoice; label: string }[] = $derived([
		{ value: 'search', label: t('downloads.rm.blockSearch') },
		{ value: 'block', label: t('downloads.rm.blockOnly') },
		{ value: 'keep', label: t('downloads.rm.noBlock') }
	]);
	let removeBusy = $state(false);
	// Torrents HolyArrs did not send are removed only by someone with the settings permission.
	const blocked = $derived(session.can('settings') ? [] : targets.filter((r) => r.outside));
	function askRemove(r: DownloadRow, withFiles = false) {
		askRemoveMany([r], withFiles);
	}
	function askRemoveMany(picked: DownloadRow[], withFiles = false) {
		const asked = expand(picked);
		const ok = asked.filter(mayRemove);
		const skip = skippedWords(asked, ok);
		if (!ok.length) {
			toasts.push(t('downloads.page.cantRemove'), 'info', { body: skip || t('downloads.list.notFromHere') });
			return;
		}
		if (skip) toasts.push(t('downloads.page.removeSkipped', { count: asked.length - ok.length }), 'info', { body: skip });
		targets = ok;
		const own = ok.length === 1 && !ok[0].client_item;
		const start = removeStart(settings);
		// HolyArrs' own downloads answer two questions; other apps' items keep the delete-files tick.
		choice = own ? start : { delete_files: false, turn_down: false, search_again: false, in_client: ok.some((r) => !r.client_item) ? start.in_client : undefined };
		// A finished outside item is often still seeding from files something else uses: delete files starts off.
		if (ok.some(finishedOwn)) choice.delete_files = false;
		if (withFiles) {
			choice.delete_files = true;
			if (choice.in_client) choice.in_client = 'remove';
		}
		// A removed Downloader's rows: no Downloader is left to delete files from. A read-only one's ended jobs are only hidden: it keeps them and their files.
		if (ok.every((r) => r.downloader_gone || hidesOnly(r))) choice = { ...choice, delete_files: false, in_client: ok.every(hidesOnly) ? undefined : choice.in_client };
		removeError = '';
		removeOpen = true;
	}
	// Cross-seeds of the targets that stay: their files stay while they still use them.
	const twinsLeft = $derived.by(() => {
		const keys = new Set(targets.filter((r) => r.group && r.downloader_id).map((r) => `${r.downloader_id}|${r.group}`));
		const ids = new Set(targets.map((r) => r.id));
		return keys.size ? rows.filter((r) => r.group && keys.has(`${r.downloader_id}|${r.group}`) && !ids.has(r.id) && mayRemove(r)) : [];
	});
	const blockedSet = $derived(new Set(blocked));
	const removableTargets = $derived(targets.filter((r) => !blockedSet.has(r)));
	// One copy whose files other copies still use: Remove keeps the files.
	const shared = $derived(targets.length === 1 && twinsLeft.length > 0);
	function removeAllCopies() {
		targets = [...targets, ...twinsLeft];
	}
	async function remove(e: SubmitEvent) {
		e.preventDefault();
		const list = targets.filter((r) => !blockedSet.has(r));
		if (!list.length) return;
		removeBusy = true;
		busy = list.length === 1 ? list[0].id : busy;
		const bad: string[] = [];
		// Rows whose remove failed: a second press of Remove sends only these, never the ones already gone.
		const failed = new Set<DownloadRow>();
		// Removed in HolyArrs, but the Downloader refused: said at once, and HolyArrs asks it again.
		const notes: string[] = [];
		const left = (choice.in_client ? choice.in_client === 'remove' : choice.delete_files) ? twinsLeft.length : 0;
		let kept = 0, stay = 0;
		try {
			// Client items go in one call per qBittorrent; HolyArrs' own each through HolyArrs.
			const leave = choice.in_client === 'leave';
			const toHide = (r: DownloadRow) => !!r.client_item && (leave || hidesOnly(r));
			const outsideRows = list.filter((r) => r.client_item && !toHide(r));
			// Jobs left in the Downloader, or ended ones of a read-only Downloader, are hidden here and the Downloader keeps them.
			const hide = await hideJobs(list, (id, hashes) => api.post(`/downloaders/${id}/bulk`, { action: 'hide', hashes }), leave);
			bad.push(...hide.errors.map(message));
			hide.failed.forEach((r) => failed.add(r));
			for (const [id, rows] of byClient(outsideRows)) {
				try {
					const res = await api.post<{ files_kept?: unknown[] }>(`/downloaders/${id}/bulk`, { action: 'remove', hashes: rows.map((r) => r.hash), delete_files: choice.delete_files });
					kept += res?.files_kept?.length ?? 0;
				} catch (err) {
					bad.push(message(err));
					rows.forEach((r) => failed.add(r));
				}
			}
			// Every other kind (Usenet, plugins, Transmission and so on) has no call for many: one each.
			for (const r of oneByOne(outsideRows)) {
				try {
					const res = await api.post<{ files_kept?: unknown[] }>(`/downloaders/${r.downloader_id}/items/${encodeURIComponent(r.hash!)}/remove`, { delete_files: choice.delete_files });
					kept += res?.files_kept?.length ?? 0;
				} catch (err) {
					bad.push(`${who(r)}: ${message(err)}`);
					failed.add(r);
				}
			}
			for (const r of list.filter((x) => !x.client_item)) {
				try {
					const res = await api.post<{ client_note?: string; left?: boolean }>(`/downloads/${r.id}/remove`, removeBody(list.length === 1 && !doneInLibrary(r) ? choice : { delete_files: choice.delete_files, turn_down: false, search_again: false, in_client: choice.in_client }));
					if (res?.left) stay++; if (res?.client_note) notes.push(`${who(r)}: ${serverWords(res.client_note)}`);
				} catch (err) {
					bad.push(`${who(r)}: ${message(err)}`);
					failed.add(r);
				}
			}
			if (bad.length) {
				removeError = bad.join(' · ');
				targets = targets.filter((r) => failed.has(r) || blockedSet.has(r));
			} else {
				removeOpen = false;
				const one = list.length === 1 && !list[0].client_item;
				const searching = one && !doneInLibrary(list[0]) && choice.turn_down && choice.search_again;
				const leave = choice.in_client === 'leave';
				const hid = stay + list.filter((r) => r.client_item && (leave || hidesOnly(r))).length - hide.skipped;
				const removed = list.length - hide.skipped - hid;
				for (const said of removedWords(removed, hid)) toasts.push(said, 'ok', searching ? { body: t('downloads.page.nextRelease') } : leave && !removed ? { body: t('downloads.hl.leftThere') } : {});
				if (hide.running) toasts.push(t('downloads.page.removeSkipped', { count: hide.running }), 'info', { body: t('downloads.page.removeLocked', { count: hide.running }) });
				if (notes.length) toasts.push(t('downloads.rm.clientRefused'), 'fail', { body: notes.join(' · ') });
				if (kept || left) toasts.push(t('downloads.rm.filesKept'), 'info', { body: tn('downloads.rm.filesKeptBody', left || kept) });
			}
			await load();
		} finally {
			removeBusy = false;
			busy = 0;
		}
	}
	// Client actions: the Downloader does the work; the row's new state is read back from it.
	const DONE: Record<string, string> = {
		get pause() { return t('downloads.page.done.pause'); },
		get resume() { return t('downloads.page.done.resume'); },
		get top() { return t('downloads.act.movedTop'); },
		get recheck() { return t('downloads.page.done.recheck'); },
		get reannounce() { return t('downloads.page.done.reannounce'); },
		get retry() { return t('downloads.page.done.retry'); }
	};
	async function act(r: DownloadRow, action: 'pause' | 'resume' | 'top' | 'recheck' | 'reannounce' | 'retry') {
		busy = r.id;
		try {
			await api.post(`${rowPath(r)}/${action}`);
			toasts.push(DONE[action], 'ok');
			await load();
		} catch (e) {
			toasts.push(t('downloads.act.updateFailed'), 'fail', { body: message(e) });
		} finally {
			busy = 0;
		}
	}
	// Try again for many failed Usenet jobs: one call each. One batch at a time: a second click while a selection action, Download again or Pause all is still on its way is dropped, so nothing is sent twice.
	let batchBusy = $state(false);
	async function batch(run: () => Promise<void>) {
		if (batchBusy) return;
		batchBusy = true;
		try {
			await run();
		} finally {
			batchBusy = false;
		}
	}
	async function retryMany(list: DownloadRow[]) {
		const bad: string[] = [];
		for (const r of list) {
			try {
				await api.post(`${rowPath(r)}/retry`);
			} catch (e) {
				bad.push(`${r.name || t('downloads.page.download')}: ${message(e)}`);
			}
		}
		if (bad.length) toasts.push(t('downloads.page.cantSendBack'), 'fail', { body: bad.join(' · ') });
		else toasts.push(list.length === 1 ? t('downloads.page.done.retry') : t('downloads.page.nSentBack', { count: list.length }), 'ok');
		await load();
	}
	// The steering sheet: seeding rules and more for one or many torrents.
	let steerOpen = $state(false);
	let steerMode = $state<SteerMode>('seed');
	let steerRows = $state<DownloadRow[]>([]);
	function steer(picked: DownloadRow[], mode: SteerMode) {
		steerRows = expand(picked);
		steerMode = mode;
		steerOpen = true;
	}
	// A selection action: one call per torrent Downloader for every row it holds.
	async function bulk(picked: DownloadRow[], action: BulkAction) {
		const list = expand(picked);
		const groups = byClient(list);
		const left = list.length - [...groups.values()].reduce((n, g) => n + g.length, 0);
		if (!groups.size) {
			toasts.push(t('downloads.page.cantHere'), 'info', { body: t('downloads.page.notForThese') });
			return;
		}
		const bad: string[] = [];
		for (const [id, rows] of groups) {
			try {
				await api.post(`/downloaders/${id}/bulk`, { action, hashes: rows.map((r) => r.hash) });
			} catch (e) {
				bad.push(`${rows[0].downloader || t('downloads.page.downloader')}: ${message(e)}`);
			}
		}
		const n = list.length - left;
		if (bad.length) toasts.push(t('downloads.page.cantUpdateMany'), 'fail', { body: bad.join(' · ') });
		else toasts.push(t(n === 1 ? 'downloads.page.bulkDone.one' : 'downloads.page.bulkDone.other', { n, what: BULK_DONE[action] }), 'ok', left ? { body: t('downloads.page.skipped', { left }) } : {});
		await load();
	}
	type ClientStatus = { paused: boolean; speed_limit: number; up_limit: number };
	type ClientView = { id: number; name: string; protocol: string; controls: boolean; status?: ClientStatus; error?: string };
	async function all(pause: boolean) {
		try {
			const r = await api.post<{ clients: ClientView[] }>(pause ? '/downloads/pause-all' : '/downloads/resume-all');
			const bad = r.clients.filter((c) => c.controls && c.error);
			if (bad.length) toasts.push(bad.length === 1 ? t(pause ? 'downloads.page.cantPauseOne' : 'downloads.page.cantStartOne', { name: bad[0].name }) : t(pause ? 'downloads.page.cantPauseMany' : 'downloads.page.cantStartMany', { count: bad.length }), 'fail', { body: bad[0].error });
			else toasts.push(pause ? t('downloads.page.allPaused') : t('downloads.page.allStarted'), 'ok');
			await load();
		} catch (e) {
			toasts.push(t(pause ? 'downloads.page.cantPauseAll' : 'downloads.page.cantStartAll'), 'fail', { body: message(e) });
		}
	}

	// Reads every Downloader now, also one waiting out a slow retry. The server answers once those reads are done, so the next load shows them.
	let refreshing = $state(false);
	async function refreshNow() {
		if (refreshing) return;
		refreshing = true;
		try {
			await api.post('/downloads/refresh');
			await load();
		} catch (e) {
			toasts.push(t('library.page.refreshFailed'), 'fail', { body: message(e) });
		} finally {
			refreshing = false;
		}
	}

	// The speed limit: one cap per Downloader, in MB/s (0 is none), read from the client.
	let limitOpen = $state(false);
	let clients = $state<ClientView[]>([]);
	let limits = $state<Record<number, { down: number; up: number }>>({});
	let limitsWere: Record<number, { down: number; up: number }> = {};
	let limitError = $state('');
	let limitBusy = $state(false);
	const MB = 1_000_000;
	async function openLimit() {
		limitError = '';
		limitOpen = true;
		try {
			const r = await api.get<{ clients: ClientView[] }>('/downloads/clients');
			// Only Downloaders whose limits were read: one that did not answer would otherwise start at 0 and lose its cap on save.
			clients = r.clients.filter((c) => c.controls && !!c.status);
			limits = Object.fromEntries(clients.map((c) => [c.id, { down: +((c.status?.speed_limit ?? 0) / MB).toFixed(1), up: +((c.status?.up_limit ?? 0) / MB).toFixed(1) }]));
			limitsWere = $state.snapshot(limits);
		} catch (e) {
			limitError = message(e);
		}
	}
	async function saveLimit(e: SubmitEvent) {
		e.preventDefault();
		limitBusy = true;
		let failing = '';
		try {
			for (const c of clients) {
				const l = limits[c.id];
				// Only what was changed is sent, so an untouched Downloader (a read-only one, say) is left alone.
				const was = limitsWere[c.id];
				if (was && was.down === l.down && was.up === l.up) continue;
				failing = c.name;
				await api.put(`/downloaders/${c.id}/speed-limit`, { down: Math.round(Math.max(0, l.down || 0) * MB), up: Math.round(Math.max(0, l.up || 0) * MB) });
			}
			failing = '';
			limitOpen = false;
			toasts.push(t('downloads.page.limitSaved'), 'ok');
		} catch (err) {
			limitError = failing ? `${failing}: ${message(err)}` : message(err);
		} finally {
			limitBusy = false;
		}
	}

	// The Downloads search field (DlFind) filters this page while it is open.
	$effect(() => {
		dlScope.on = true;
		dlScope.off = false;
		dlScope.term = '';
		return () => {
			dlScope.on = false;
			dlScope.off = false;
			dlScope.term = '';
		};
	});
</script>

<svelte:head><title>{t('downloads.page.title')}</title></svelte:head>

<!-- One heading in every state (loading, error, empty, list), for screen readers and the menu check. -->
<h1 class="sr">{t('downloads.page.heading')}</h1>
<!-- While the first read is on its way the bar and tabs stay drawn and only the list waits (the page loader inside DlSections). -->
{#if !watch && pendingSpace.length}<SpaceWaits waits={pendingSpace} />{/if}
{#if loaded && error && allRows.length === 0}
	<div class="pad"><LoadError hasData={false} message={t('downloads.page.couldNotLoad')} onretry={load} /></div>
{:else if loaded && allRows.length === 0 && !spaceWaits.length}
	<div class="pad">
	{#if watch}
	<EmptyState icon="download" title={t('downloads.page.nothingOnWay')} text={t('downloads.page.watchText')} />
	{:else}
	<EmptyState icon="download" title={t('downloads.page.noDownloads')} text={t('downloads.page.liveText')} />
	{/if}
	{#if !watch}<div class="aside-link"><Button variant="primary" icon="search" href={to('/search')}>{t('downloads.page.addMedia')}</Button><Button href={to('/settings/downloaders')}>{t('downloads.page.downloaders')}</Button>{#if torrentClients.length}<Button onclick={() => (addOpen = true)} data-testid="dl-add-empty">{t('downloads.page.addTorrent')}</Button>{/if}<Button icon="refresh" busy={refreshing} onclick={refreshNow} data-testid="dl-refresh-empty">{t('downloads.act.checkAgain')}</Button><Button href={to('/library/held')}>{t('downloads.all.held')}</Button></div>{/if}
	</div>
{:else}
	{#if error}<div class="pad"><LoadError hasData message={t('downloads.page.couldNotLoad')} onretry={load} /></div>{/if}
	{#if notes.length}<ul class="notes" aria-live="polite" data-testid="dl-notes">{#each notes as n (n)}<li>{n}</li>{/each}</ul>{/if}
	{#if !watch && loaded}<div class="matchpad"><ConfirmMatch refresh={reads} onchange={() => void load()} /></div>{/if}
	<DlSections loading={!loaded} changeOutside={session.can('settings')} rows={allRows} {importOf} titles={art} {titlesReady} {busy} {torrent} {decisionsOf} onsearch={holdSearch} bind:openId onfail={markFailed} onremove={askRemove} ondone={() => void load()} onact={act} onall={(p) => batch(() => all(p))} onlimit={openLimit} onrefresh={refreshNow} {refreshing} onadd={torrentClients.length ? () => (addOpen = true) : undefined} onbulk={(l, a) => batch(() => bulk(l, a))} onsteer={steer} onremovemany={askRemoveMany} onretry={(l) => batch(() => retryMany(l))} {batchBusy} {watch} {upTotal} notes={popNotes} outside={{ rest: mergeRest(outsideRest, ownRest), canMore: (moreOutside && outsideLimit < outsideMax) || (ownLeft && ownLimit < ownMax), capMax: outsideMax, onmore: showMore }} />
{/if}

<SteerSheet bind:open={steerOpen} mode={steerMode} rows={steerRows} ondone={() => void load()} />
<AddTorrents bind:open={addOpen} clients={torrentClients} ondone={() => void load()} />

<Sheet bind:open={removeOpen} title={removeTitle(targets, shared)} size="sm">
	{#if targets.length}
		<form id="remove-form" onsubmit={remove} data-testid="dl-remove-form">
			{#if target}
				<p class="who">{who(target)}</p>
				<details class="raw"><summary>{t('downloads.page.details')}</summary><p>{target.name}</p></details>
				{#if doneLine(target) && !hidesOnly(target)}<p class="hint done-line" data-testid="dl-remove-done">{doneLine(target)}</p>{/if}
			{:else}
				<ul class="many" data-testid="dl-remove-list">{#each targets.slice(0, 6) as r (r.id)}<li>{who(r)}</li>{/each}{#if targets.length > 6}<li class="hint">{t('downloads.page.andMore', { count: targets.length - 6 })}</li>{/if}</ul>
			{/if}
			{#if targets.some(hidesOnly)}
			{@const names = [...new Set(targets.filter(hidesOnly).map((r) => r.downloader).filter(Boolean))]}
			<p class="hint" data-testid="dl-remove-hide-only">{t(names.length > 1 ? 'downloads.rm.hideOnlyMany' : targets.filter(hidesOnly).length === 1 ? 'downloads.rm.hideOnlyOne' : 'downloads.rm.hideOnly', { name: names[0] ?? '' })}</p>
			{#if targets.some(hideDropsImport)}<p class="hint" data-testid="dl-remove-hide-not-imported">{t('downloads.rm.hideNotImported')}</p>{/if}
			{/if}
			{#if !targets.every((r) => r.downloader_gone || hidesOnly(r))}
			{#if choice.in_client}
			<fieldset class="ask" data-testid="dl-remove-in-client">
				<legend>{t('downloads.rm.inClient')}</legend>
				<label class="checkline"><input type="radio" name="in-client" value="remove" bind:group={choice.in_client} /><span><b>{t('downloads.rm.removeIt')}</b><br /><span class="hint">{shared ? '' : removeFilesWords(targets) + (targets.some((r) => doneInLibrary(r)) ? ' ' + t('downloads.rm.libraryStays') : '')}</span></span></label>
				<label class="checkline"><input type="radio" name="in-client" value="leave" bind:group={choice.in_client} /><span><b>{t('downloads.rm.leaveIt')}</b><br /><span class="hint">{t('downloads.rm.leaveItHint', { name: target?.downloader || t('downloads.rm.theDownloader') })}</span></span></label>
			</fieldset>
			{/if}
			{#if targets.some((r) => r.client_item) && choice.in_client !== 'leave'}
			<label class="checkline">
				<input type="checkbox" bind:checked={choice.delete_files} data-testid="dl-remove-files" />
				<span><b>{t('downloads.page.alsoDelete')}</b><br /><span class="hint" data-testid="dl-remove-files-hint">{choice.delete_files ? (shared ? '' : removeFilesWords(targets)) : t('downloads.page.offKeeps', { name: target?.downloader || t('downloads.rm.theDownloader') })}</span></span>
			</label>
			{/if}
			{/if}
			{#if (choice.in_client ? choice.in_client === 'remove' : choice.delete_files) && twinsLeft.length}
			<p class="hint" data-testid="dl-remove-twins">{tn('downloads.rm.twinsStay', twinsLeft.length)}</p>
			<div><Button onclick={removeAllCopies} data-testid="dl-remove-all-copies">{t('downloads.rm.removeAllCopies', { n: twinsLeft.length + targets.length })}</Button></div>
			{/if}
			{#if target && !target.client_item && !doneInLibrary(target)}
			<fieldset class="ask" data-testid="dl-remove-release">
				<legend>{t('downloads.rm.thisRelease')}</legend>
				{#each releaseChoices as c (c.value)}
				<label class="checkline"><input type="radio" name="release" value={c.value} checked={releaseOf(choice) === c.value} onchange={() => (choice = withRelease(choice, c.value))} /><span><b>{c.label}</b></span></label>
				{/each}
			</fieldset>
			{/if}
			{#if blocked.length}<p class="hint" data-testid="dl-remove-blocked">{blocked.length === targets.length ? t('downloads.page.blockedAll') : t('downloads.page.blockedSome', { count: blocked.length })}</p>{/if}
			{#if removeError}<p class="form-error" role="alert">{removeError}</p>{/if}
		</form>
	{/if}
	{#snippet footer()}
		{@const n = targets.length - blocked.length}
		<Button variant="plain" onclick={() => (removeOpen = false)}>{t('downloads.sel.cancel')}</Button>
		<Button variant="destructive" type="submit" form="remove-form" busy={removeBusy} disabled={removeBusy || n === 0} data-testid="dl-remove-confirm">{targets.every(hidesOnly) ? (n > 1 ? t('downloads.page.hideCount', { count: n }) : t('downloads.act.hide')) : n > 1 ? t('downloads.page.removeCount', { count: n }) : t('downloads.act.remove')}{removeDeletesFiles(choice.in_client ? choice.in_client === 'remove' : choice.delete_files, removableTargets, shared) ? t('downloads.page.andDeleteFiles') : ''}</Button>
	{/snippet}
</Sheet>

<Sheet bind:open={limitOpen} title={t('downloads.page.speedLimit')} size="sm">
	<form id="limit-form" onsubmit={saveLimit}>
		<p class="hint">{t('downloads.page.mbHint')}</p>
		{#each clients as c (c.id)}
			{#if limits[c.id]}
				<fieldset class="lim" data-testid="dl-limit-{c.id}">
					<legend>{c.name}</legend>
					<label>{t('downloads.ss.download')}<input type="number" min="0" step="0.1" inputmode="decimal" bind:value={limits[c.id].down} /></label>
					{#if c.protocol === 'torrent'}<label>{t('downloads.ss.upload')}<input type="number" min="0" step="0.1" inputmode="decimal" bind:value={limits[c.id].up} /></label>{/if}
				</fieldset>
			{/if}
		{:else}
			{#if !limitError}<p class="hint">{t('downloads.page.reading')}</p>{/if}
		{/each}
		{#if limitError}<p class="form-error" role="alert">{limitError}</p>{/if}
	</form>
	{#snippet footer()}
		<Button variant="plain" onclick={() => (limitOpen = false)}>{t('downloads.sel.cancel')}</Button>
		<Button type="submit" form="limit-form" busy={limitBusy} disabled={limitBusy || clients.length === 0}>{t('downloads.tv.save')}</Button>
	{/snippet}
</Sheet>

<style>
	.sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }
	.lim { border: 0; padding: 0; margin: 0; display: flex; flex-wrap: wrap; gap: 12px; min-width: 0; }
	.lim legend { font: var(--t-headline); margin-bottom: 6px; padding: 0; }
	.lim label { display: flex; flex-direction: column; gap: 4px; font: var(--t-subhead); color: var(--text-muted); flex: 1 1 120px; min-width: 0; }
	.lim input { min-height: 44px; padding: 0 12px; border-radius: var(--r-btn); border: 1px solid var(--line-strong); background: var(--surface-2); color: var(--text); font: var(--t-callout); width: 100%; box-sizing: border-box; }
	.pad { padding: var(--s-6) var(--gutter); }
	.matchpad { padding: 0 var(--gutter); }
	.notes { list-style: none; margin: 0; padding: var(--s-2) var(--gutter) 0; display: grid; gap: 2px; color: var(--text-muted); font: var(--t-footnote); }
	/* On desktop the notes live in the status popover (DlSections), behind a dot; the bare list is for narrower screens. */
	@media (min-width: 768px) { .notes { display: none; } }
	.matchpad:empty { display: none; }
	.aside-link { display: flex; justify-content: center; flex-wrap: wrap; gap: 8px; margin-top: -20px; }
	/* Phones: one column at one width, so an odd count never leaves a short last row. */
	@media (max-width: 480px) { .aside-link { flex-direction: column; align-items: stretch; width: min(100%, 280px); margin-inline: auto; } }
	.raw { color: var(--text-muted); font: var(--t-footnote); }
	.raw summary { width: max-content; min-height: 24px; cursor: pointer; border-radius: var(--r-sm); }
	.raw summary:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	.raw p { margin-top: 4px; font-family: var(--font-mono); overflow-wrap: anywhere; }
	.many { margin: 0; padding-left: 18px; font: var(--t-callout); display: grid; gap: 2px; }
	.who { font: var(--t-headline); margin-bottom: 4px; }
	form { display: flex; flex-direction: column; gap: 14px; }
	.ask { border: 0; padding: 0; margin: 0; display: flex; flex-direction: column; gap: 10px; }
	.ask > legend { padding: 0 0 6px; color: var(--text-muted); font: 600 11px/1.2 var(--font-ui); letter-spacing: 0.08em; text-transform: uppercase; }
	.checkline { display: flex; gap: 12px; align-items: flex-start; font: var(--t-callout); cursor: pointer; }
	.checkline input { width: 20px; height: 20px; margin-top: 1px; flex: none; accent-color: var(--accent); }
	.hint { color: var(--text-muted); font: var(--t-subhead); font-weight: 400; }
	.form-error { color: var(--fail); font: var(--t-callout); }
</style>
