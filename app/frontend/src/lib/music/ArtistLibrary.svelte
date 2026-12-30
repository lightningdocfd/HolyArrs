<script lang="ts">
	import { serverWords } from '#lib/core/i18n/server-words.ts';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import Icon from '#lib/ui/Icon.svelte';
	import TitleSection from '#lib/ui/TitleSection.svelte';
	import { ask } from '#lib/ui/ask.svelte.ts';
	import { live } from '#lib/core/live.svelte.ts';
	import StatusCard from '#lib/ui/StatusCard.svelte';
	import StatusLabel from '#lib/ui/StatusLabel.svelte';
	import PillButton from '#lib/ui/PillButton.svelte';
	import FilterChips from '#lib/ui/FilterChips.svelte';
	import LibraryRow, { type RowAction } from '#lib/ui/LibraryRow.svelte';
	import KeepTick from '#lib/ui/KeepTick.svelte';
	import RowIcon from '#lib/ui/RowIcon.svelte';
	import ChoiceBar from '#lib/ui/ChoiceBar.svelte';
	import { HistoryTimeline } from '#lib/downloads/index.ts';
	import { fileGone, KeepSwitch } from '#lib/mediafiles/index.ts';
	import SettingsGroup from '#lib/ui/SettingsGroup.svelte';
	import SettingRow from '#lib/ui/SettingRow.svelte';
	import SettingPick from '#lib/ui/SettingPick.svelte';
	import Sheet from '#lib/ui/Sheet.svelte';
	import Menu, { type MenuItem } from '#lib/ui/Menu.svelte';
	import Button from '#lib/ui/Button.svelte';
	import type { TrackView } from './types.ts';
	import { albumCover, albumStateOf, betterCopies, cardAlbums, countedAlbums, listedTracks, extraKinds, mainKinds, newAlbumChoices, pressingStatuses, toggle as toggleKind } from './labels.ts';
	import { ReleaseSheet, DeleteSheet, ShowDeleteDialog, splitSteps, type RenameStep, RenamePreview, followJob, type JobView } from '#lib/mediafiles/index.ts';
	import { NoDownloaderNote, editedName, downloadTone } from '#lib/downloads/index.ts';
	import { SvelteSet } from 'svelte/reactivity';
	import { api, message } from '#lib/core/api.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import { ago, bytes } from '#lib/core/format.ts';
	import type { AlbumSummary, DownloadRow, EventRecord, LibraryFolder, PickRulesView, TitleView } from '#lib/core/types.ts';
	import { to } from '#lib/core/paths.ts';
	import ArtistUnmatched from './ArtistUnmatched.svelte';
	import AlbumFolderLink from './AlbumFolderLink.svelte';
	import { refreshArtist } from './refresh.ts';
	import { setLine, setWord } from './rules-words.ts';

	// This sits on the artist page's dark panel in both themes, so status text uses the *-on-art colours.

	// An artist's Library tab: what you have, the albums grouped by kind (closed until opened, with their tracks and a link to the album page), keep up to date, search and pick per album and track, activity, and settings (album kinds, quality, folder, delete).
	let { titleId, manage = false, stamp = 0, tab = 'library', ondeleted }: { titleId: number; manage?: boolean; stamp?: number; /** Which part shows: the other parts stay mounted, hidden. */ tab?: 'library' | 'history' | 'settings'; ondeleted?: () => void } = $props();

	let title = $state<TitleView | null>(null);
	let albums = $state<AlbumSummary[]>([]);
	let events = $state<EventRecord[]>([]);
	let busy = $state('');
	let show = $state<'included' | 'left_out' | 'all'>('included');
	const open = new SvelteSet<number>();
	let tracks = $state<Record<number, TrackView[]>>({});
	let albumDeleter: ReturnType<typeof ShowDeleteDialog> | undefined = $state();
	async function afterAlbumDelete() {
		tracks = {};
		open.clear();
		await load();
	}

	async function load() {
		try {
			const [t, a, e] = await Promise.all([
				api.get<TitleView>(`/titles/${titleId}`),
				api.get<{ albums: AlbumSummary[] }>(`/titles/${titleId}/albums`),
				api.get<{ events?: typeof events }>(`/events?title=${titleId}&limit=20`).catch(() => ({ events: [] }))
			]);
			title = t;
			albums = a.albums ?? [];
			events = e.events ?? [];
		} catch (err) {
			toasts.push(t('music.couldnTLoadArtist'), 'fail', { body: message(err) });
		}
	}
	$effect(() => {
		void titleId;
		void stamp;
		void load();
	});

	// Active downloads of this artist, as on a movie or a show: progress, and Mark failed. Read again when a download or a slot changes.
	let nowDl = $state<DownloadRow[]>([]);
	let failing = $state(0);
	async function loadDl() {
		try {
			const r = await api.get<{ downloads: DownloadRow[] }>('/downloads/view?limit=100&rest=0');
			nowDl = r.downloads.filter((d) => d.title_id === titleId && d.active);
		} catch {
			// Keep what is shown.
		}
	}
	$effect(() => {
		if (!manage) return;
		void titleId;
		void stamp;
		void loadDl();
	});
	$effect(() => {
		if (!manage) return;
		let timer: ReturnType<typeof setTimeout> | undefined;
		const soon = () => {
			clearTimeout(timer);
			timer = setTimeout(() => void loadDl(), 600);
		};
		const offs = [live.on('download', soon), live.on('slot', soon), live.on('resync', soon)];
		return () => {
			clearTimeout(timer);
			offs.forEach((off) => off());
		};
	});
	async function markFailed(downloadID: number) {
		if (!(await ask(t('discover.titleLibrary.confirmMarkFailed'), { yes: t('ui.ask.markFailed') }))) return;
		failing = downloadID;
		try {
			await api.post(`/downloads/${downloadID}/mark-failed`);
			toasts.push(t('discover.titleLibrary.markedFailed'), 'ok', { body: t('discover.titleLibrary.searchingNextRelease') });
			await Promise.all([load(), loadDl()]);
		} catch (e) {
			toasts.push(t('discover.titleLibrary.couldntMarkFailed'), 'fail', { body: message(e) });
		} finally {
			failing = 0;
		}
	}

	async function loadTracks(id: number) {
		try {
			const r = await api.get<{ tracks: TrackView[] }>(`/albums/${id}/tracks`);
			tracks = { ...tracks, [id]: r.tracks ?? [] };
		} catch {
			tracks = { ...tracks, [id]: [] };
		}
	}
	function toggle(id: number) {
		if (open.has(id)) return void open.delete(id);
		open.add(id);
		if (!tracks[id]) void loadTracks(id);
	}

	// Groups in this order; anything else falls under Other.
	const KINDS = (): [string, string][] => [['album', t('music.albums')], ['ep', t('music.eps')], ['single', t('music.singles')], ['live', t('music.live')], ['compilation', t('music.compilations')], ['other', t('music.other')]];
	const kindOf = (a: AlbumSummary) => (a.secondary_types?.includes('live') ? 'live' : a.secondary_types?.includes('compilation') ? 'compilation' : ['album', 'ep', 'single'].includes(a.type) ? a.type : 'other');
	const kept = $derived(albums.filter((a) => a.included));
	const leftOut = $derived(albums.length - kept.length);
	const shown = $derived(show === 'all' ? albums : show === 'included' ? kept : albums.filter((a) => !a.included));
	const groups = $derived(
		KINDS().map(([k, label]) => ({ k, label, list: shown.filter((a) => kindOf(a) === k).sort((x, y) => (y.release_date ?? '').localeCompare(x.release_date ?? '')) })).filter((g) => g.list.length)
	);
	// The card's counts leave out a release MusicBrainz no longer lists, though its row stays.
	const counted = $derived(cardAlbums(albums));
	const have = $derived(counted.reduce((n, a) => n + a.in_library, 0));
	const total = $derived(counted.reduce((n, a) => n + a.tracks, 0));
	// Only what the artist search looks for: it skips a release no longer listed.
	const missing = $derived(countedAlbums(albums).reduce((n, a) => n + a.missing + (a.file_missing_kept ?? 0), 0));
	// Tracks below Good enough that the artist search looks for (included, kept up to date albums).
	const better = $derived(betterCopies(albums));
	const fullAlbums = $derived(counted.filter((a) => a.tracks > 0 && a.in_library >= a.tracks).length);
	// The card's chips, the same as a movie's: size, quality set, when it was added.
	const facts = $derived.by(() => {
		const ti = title;
		if (!ti) return [];
		const out: { k: string; icon: 'archive' | 'star' | 'clock'; v: string }[] = [];
		if (ti.size_bytes) out.push({ k: 'size', icon: 'archive', v: bytes(ti.size_bytes) });
		if (ti.pick_rules_name) {
			const r = rules.find((x) => x.id === ti.pick_rules_id);
			out.push({ k: 'rules', icon: 'star', v: r ? editedName(r) : ti.pick_rules_name });
		}
		if (ti.added_at) out.push({ k: 'added', icon: 'clock', v: t('discover.titleLibrary.addedAgo', { when: ago(ti.added_at) }) });
		return out;
	});
	// The same four states as a movie or a show: downloading, failed, have, missing.
	const libKind = $derived<'have' | 'downloading' | 'failed' | 'missing'>(counted.some((a) => a.state === 'downloading') ? 'downloading' : counted.some((a) => a.state === 'failed') ? 'failed' : have > 0 ? 'have' : 'missing');
	const libSub = $derived(libKind === 'downloading' ? t('discover.titleLibrary.onItsWay') : libKind === 'failed' ? t('discover.titleLibrary.lastTryFailed') : counted.length && counted.every((a) => a.dropped) ? t('library.album.noLongerListed') : title?.gate_reason || (libKind === 'missing' && !counted.some((a) => a.file_missing) ? (title?.keep_up_to_date ? t('discover.titleLibrary.downloadsWhenGood') : t('discover.titleLibrary.notKeptNothing')) : undefined));

	const year = (iso?: string) => (iso ? iso.slice(0, 4) : '');
	const len = (ms?: number) => {
		if (!ms) return '';
		const sec = Math.round(ms / 1000);
		return `${Math.floor(sec / 60)}:${String(sec % 60).padStart(2, '0')}`;
	};
	const tone = (st = '') => (['have', 'imported', 'in_library', 'kept'].includes(st) ? 'have' : ['downloading', 'importing', 'searching'].includes(st) ? 'downloading' : st === 'failed' ? 'failed' : 'missing');

	async function run(key: string, fn: () => Promise<unknown>, done?: string) {
		busy = key;
		try {
			await fn();
			if (done) toasts.push(done, 'ok');
		} catch (e) {
			toasts.push(t('music.couldnTSave'), 'fail', { body: message(e) });
		} finally {
			busy = '';
		}
	}
	const search = (body: Record<string, unknown>, key: string, done: string) => run(key, () => api.post(`/titles/${titleId}/search`, body), done);
	const keepAlbum = (a: AlbumSummary) =>
		run(
			`k${a.id}`,
			async () => {
				await api.put(`/albums/${a.id}`, { keep_up_to_date: !a.keep_up_to_date });
				await load();
			},
			a.keep_up_to_date ? t('music.stoppedUpdating', { name: a.name }) : t('music.keepingUpToDate', { name: a.name })
		);
	const includeAlbum = (a: AlbumSummary) => run(`i${a.id}`, async () => {
		await api.put(`/albums/${a.id}`, { include: true });
		await load();
	});
	const keepTitle = () =>
		run(
			'keep',
			async () => {
				if (!title) return;
				await api.put(`/titles/${titleId}`, { keep_up_to_date: !title.keep_up_to_date });
				await load();
			},
			title?.keep_up_to_date ? t('music.stoppedUpdatingArtist') : t('music.keepingArtistUpTo')
		);
	const refresh = () => run('refresh', async () => {
		await refreshArtist(titleId);
		tracks = {};
		open.clear();
		await load();
	});
	// The icons of an album row (one menu on a phone).
	const albumActions = (a: AlbumSummary): RowAction[] => [
		...(!a.included ? [{ key: 'include', icon: 'plus' as const, label: `${t('music.include')} ${a.name}`, title: t('music.include'), disabled: busy === `i${a.id}`, testid: 'album-include', onclick: () => includeAlbum(a) }] : []),
		...(!a.tracks && a.included ? [{ key: 'refresh', icon: 'refresh' as const, label: t('library.page.refreshing', { name: a.name }), title: t('music.refreshDetails'), disabled: busy === 'refresh', testid: 'album-refresh', onclick: refresh }] : []),
		...(a.included ? [!a.missing && !a.file_missing_kept && a.better_wanted
			? { key: 'search', icon: 'search' as const, label: t('requests.reports.findBetter', { name: a.name }), title: t('shows.search.better'), disabled: busy === `a${a.id}`, testid: 'album-find-better', onclick: () => search({ album_id: a.id }, `a${a.id}`, t('music.searchingFor', { name: a.name })) }
			: { key: 'search', icon: 'search' as const, label: t('music.getTheMissingTracks2', { name: a.name }), title: t('music.getTheMissingTracks'), disabled: !(a.missing || a.file_missing_kept) || busy === `a${a.id}`, onclick: () => search({ album_id: a.id }, `a${a.id}`, t('music.searchingFor', { name: a.name })) }] : []),
		{ key: 'pick', icon: 'grid', label: t('music.chooseAReleaseFor', { name: a.name }), title: t('music.chooseARelease'), onclick: () => pick({ label: a.name, query: `album_id=${a.id}`, body: { album_id: a.id } }) },
		{ key: 'link', icon: 'folder', label: t('music.linkAFolderFor', { name: a.name }), title: t('music.linkAFolder'), testid: 'album-link-folder', onclick: () => (linkAlbum = { id: a.id, name: a.name }) },
		{ key: 'delete', icon: 'trash', label: t('mediafiles.showDelete.deleteLabel', { what: a.name }), title: t('library.album.deleteAlbum'), testid: 'album-delete', onclick: () => albumDeleter?.open({ albumId: a.id, label: a.name }) }
	];
	const albumPage = (a: AlbumSummary) => to(`/library/${titleId}/albums/${a.id}`);

	// Album kinds: what counts for this artist, and what happens to albums MusicBrainz lists later. Saving brings the newly included albums in.
	let kindsOpen = $state(false);
	let eNew = $state('all');
	let eTypes = $state<string[]>([]);
	let eExtras = $state<string[]>([]);
	let eStatuses = $state<string[]>([]);
	let kindsError = $state('');
	let saving = $state(false);
	type KindPick = 'albums' | 'eps' | 'singles';
	const kindSets: Record<KindPick, string[]> = { albums: ['album'], eps: ['album', 'ep'], singles: ['album', 'ep', 'single'] };
	const kindWords = (): Record<KindPick | 'custom', string> => ({ albums: t('music.albums'), eps: t('music.albumsAndEps'), singles: t('music.albumsEpsAndSingles'), custom: t('music.yourOwnMix') });
	const same = (a: string[] = [], b: string[] = []) => a.length === b.length && a.every((x) => b.includes(x));
	const kindPick = $derived.by((): KindPick | 'custom' => {
		const ar = title?.artist;
		if (!ar || !same(ar.secondary_types, ['studio']) || !same(ar.release_statuses, ['official'])) return 'custom';
		return (Object.keys(kindSets) as KindPick[]).find((k) => same(ar.album_types, kindSets[k])) ?? 'custom';
	});
	const newWords = (): Record<string, string> => ({ all: t('music.newOnesKept'), new: t('music.onlyNewerOnesKept'), none: t('music.newOnesLeftOff') });
	const kindHint = $derived(`${kindWords()[kindPick]} · ${newWords()[title?.artist?.new_albums ?? 'all'] ?? ''}`);
	const setKinds = (k: KindPick) => {
		if (k === kindPick) return;
		return run('kinds', async () => {
			await api.put(`/titles/${titleId}/artist`, { new_albums: title?.artist?.new_albums ?? 'all', album_types: kindSets[k], secondary_types: ['studio'], release_statuses: ['official'] });
			await load();
		}, t('music.albumKindsSaved'));
	};
	const kindMenu = $derived<MenuItem[]>([{ label: t('music.chooseKinds'), icon: 'tools', onselect: openKinds }]);
	let moreKinds = $state(false);
	function openKinds() {
		moreKinds = false;
		const ar = title?.artist;
		kindsError = '';
		eNew = ar?.new_albums ?? 'all';
		eTypes = [...(ar?.album_types ?? [])];
		eExtras = [...(ar?.secondary_types ?? [])];
		eStatuses = [...(ar?.release_statuses ?? [])];
		kindsOpen = true;
	}
	async function saveKinds(e: SubmitEvent) {
		e.preventDefault();
		saving = true;
		kindsError = '';
		try {
			await api.put(`/titles/${titleId}/artist`, { new_albums: eNew, album_types: eTypes, secondary_types: eExtras, release_statuses: eStatuses });
			kindsOpen = false;
			toasts.push(t('music.albumKindsSaved'), 'ok', { body: t('music.refreshToAddAlbums') });
			await load();
		} catch (err) {
			kindsError = message(err);
		} finally {
			saving = false;
		}
	}

	let pickOpen = $state(false);
	let linkAlbum = $state<{ id: number; name: string } | null>(null);
	let pickScope = $state<{ label: string; query: string; body: Record<string, unknown> } | null>(null);
	const pick = (s: typeof pickScope) => ((pickScope = s), (pickOpen = true));
	let deleteOpen = $state(false);
	let renameOpen = $state(false);

	// Settings like a movie's: choices on the row, a row only when it can do something.
	let rules = $state<PickRulesView[]>([]);
	let folders = $state<LibraryFolder[]>([]);
	let renameCount = $state(0);
	$effect(() => {
		if (!manage) return;
		void api.get<{ pick_rules: PickRulesView[] }>('/pick-rules').then((r) => (rules = r.pick_rules.filter((x) => x.kinds.includes('artist') || x.kinds.includes('music'))), () => {});
		void api.get<{ library_folders: LibraryFolder[] }>('/library-folders').then((r) => (folders = r.library_folders.filter((f) => f.kind === 'music')), () => {});
	});
	$effect(() => {
		if (!manage || renameOpen) return;
		void title?.id;
		void api.get<{ steps: RenameStep[] }>(`/titles/${titleId}/rename`).then((r) => (renameCount = splitSteps(r.steps).change.length), () => (renameCount = 0));
	});
	// The three ready-made music sets, low to high, with short names on the control.
	const qOrder = ['Any music', 'Lossy 320 or V0', 'Lossless first'];
	const qPresets = $derived(rules.filter((r) => r.preset && qOrder.includes(r.name)).sort((a, b) => qOrder.indexOf(a.name) - qOrder.indexOf(b.name)));
	const qOthers = $derived(rules.filter((r) => !qPresets.includes(r)));
	const qCustom = $derived(qOthers.find((r) => r.id === title?.pick_rules_id));
	const qCurrent = $derived(qPresets.find((r) => r.id === title?.pick_rules_id));
	const qHint = $derived(qCurrent ? setLine(qCurrent) : qCustom ? t('music.yourSet') : '');
	const setRules = (id: number) => {
		if (id === title?.pick_rules_id) return;
		return run('rules', async () => {
			await api.put(`/titles/${titleId}`, { pick_rules_id: id });
			await load();
		}, '');
	};
	const qMenu = $derived<MenuItem[]>([
		...(qOthers.length ? [{ kind: 'heading' as const, label: t('music.moreSets') }, ...qOthers.map((r) => ({ label: r.name, checked: r.id === title?.pick_rules_id, onselect: () => void setRules(r.id) })), { kind: 'separator' as const }] : []),
		{ label: t('music.newSet'), icon: 'plus', href: to('/settings/pick-rules/new') },
		{ label: t('music.editSets'), icon: 'tools', href: to(qCustom && !qCustom.preset ? `/settings/pick-rules/${qCustom.id}` : '/settings/pick-rules') }
	]);
	// Only with another music folder to move to; moving asks first.
	let moveTo = $state<LibraryFolder | null>(null);
	const folderMenu = $derived<MenuItem[]>(folders.map((f) => ({ label: f.label, checked: f.id === title?.library_folder_id, onselect: () => { if (f.id !== title?.library_folder_id) moveTo = f; } })));
	const curFolder = $derived(folders.find((f) => f.id === title?.library_folder_id));
	async function moveFolder() {
		const f = moveTo;
		if (!f) return;
		await run('move', async () => {
			const r = await api.post<{ job_id: number }>(`/titles/${titleId}/move`, { library_folder_id: f.id, apply: true });
			moveTo = null;
			// Wait for the move itself, so a failure is shown and the page shows the new folder.
			const end = await followJob((id) => api.get<JobView>(`/jobs/${id}`), r.job_id, () => {});
			await load();
			if (end.State !== 'done') throw new Error(end.Error?.message || '');
		}, t('music.movingFilesTo', { name: f.label }));
	}
</script>

{#if title}
	{@const ti = title}
	<div class="al" data-testid="artist-library">
		<div class="pane" data-testid="lib-pane" hidden={tab !== 'library'}>
			<StatusCard kind={libKind} title={t('music.ofTracks', { have, total })} sub={libSub} facts={facts}>
				<NoDownloaderNote kind={ti.no_downloader} {manage} />
				{#snippet actions()}
					{#if manage}
						{#if missing}<PillButton primary icon="search" disabled={busy === 'all'} onclick={() => search({}, 'all', t('music.searchingForAllMissing'))}>{t('music.getAllMissing')}</PillButton>
						{:else if better}<PillButton primary icon="search" disabled={busy === 'all'} data-testid="artist-find-better" onclick={() => search({}, 'all', t(better === 1 ? 'library.page.searchingCopyOne' : 'library.page.searchingCopyMany', { n: better }))}>{t('shows.search.better')}</PillButton>{/if}
					{/if}
				{/snippet}
			</StatusCard>
			{#if manage}<ArtistUnmatched {titleId} {albums} onchange={load} />{/if}
			{#if manage && nowDl.length}
				<div class="dls" data-testid="lib-tools">
					<TitleSection id="h-downloads" title={t('discover.titleLibrary.downloading2')}>
						<ul class="tp-list">
							{#each nowDl as d (d.id)}
								<li class="tp-row" data-testid="download">
									<div class="tp-row-main"><b>{d.album || d.name}</b><span class="xs muted">{d.text}</span></div>
									<div class="tp-row-end"><span class="chip {downloadTone(d.state)}">{Math.floor(Math.min(Math.max(d.progress, 0), 1) * 100)}%</span><PillButton small disabled={failing === d.id} onclick={() => markFailed(d.id)}>{t('discover.titleLibrary.markFailed')}</PillButton></div>
								</li>
							{/each}
						</ul>
					</TitleSection>
				</div>
			{/if}

			<div class="sect-head">
				<h3 class="section-head">{t('music.releases')}</h3>
				<FilterChips options={leftOut ? [{ value: 'included', label: t('music.included') }, { value: 'left_out', label: t('music.notIncluded2', { n: leftOut }) }, { value: 'all', label: t('music.all', { n: albums.length }) }] : []} value={show} label={t('music.releasesShown')} onchange={(v) => (show = v)}>
					{#snippet end()}<PillButton small onclick={() => (open.size ? open.clear() : shown.forEach((a) => !open.has(a.id) && toggle(a.id)))}>{open.size ? t('music.collapseAll') : t('music.expandAll')}</PillButton>{/snippet}
				</FilterChips>
			</div>

			{#each groups as g (g.k)}
				<p class="group-label">{g.label} <span>{g.list.length}</span></p>
				<div class="list">
					{#each g.list as a (a.id)}
						{@const full = a.tracks > 0 && a.in_library >= a.tracks}
						<LibraryRow testid="album" name={a.name} cover={albumCover(a.id)} open={open.has(a.id)} ontoggle={() => toggle(a.id)} dim={!a.included} count={a.included ? `${a.in_library} / ${a.tracks}` : undefined} countTone={full ? 'full' : a.in_library > 0 ? 'part' : a.missing > 0 ? 'none' : ''} pct={a.included && a.tracks ? Math.round((100 * a.in_library) / a.tracks) : null} actions={manage ? albumActions(a) : []} actionsLabel={t('music.moreFor2', { name: a.name })}>
							{#snippet lead()}
								{#if manage}<KeepTick look={a.keep_up_to_date ? 'on' : 'off'} label={t('music.keepUpToDate', { name: a.name })} title={!a.included ? t('music.notIncludedByThe') : a.keep_up_to_date ? t('music.keptUpToDate2') : t('music.notKeptUpTo2')} disabled={busy === `k${a.id}` || !a.included} onclick={() => keepAlbum(a)} />{/if}
							{/snippet}
							{#snippet note()}{[year(a.release_date), a.tracks ? t('music.tracks', { n: a.tracks }) : '', a.not_out_yet && albumStateOf(a).label !== t('music.notOutYet') ? t('music.notOutYet') : '', a.dropped ? t('music.noLongerListed') : ''].filter(Boolean).join(' · ')} · <span data-testid="album-state">{albumStateOf(a).label}</span>{/snippet}
							<!-- An album waits as one Release, so its reason is said once, not under every track. -->
							{@const waits = manage ? (tracks[a.id] ?? []).map((tr) => tr.slots[0]).find((x) => x?.state === 'held' && x.reason)?.reason : ''}
							{#if waits}<p class="muted waits" data-testid="album-waits">{serverWords(waits)}</p>{/if}
							<ol class="tracks">
								{#each listedTracks(a, tracks[a.id] ?? []) as tr (tr.id)}
									{@const st = tr.slots[0]}
									{@const gone = fileGone(st)}
									{@const tn = gone ? 'missing' : tone(st?.state)}
									<li class="trk {tn}">
										<span class="trk-n">{tr.disc > 1 ? `${tr.disc}-` : ''}{tr.number}</span>
										<span class="trk-name">{tr.name ?? t('music.track2', { n: tr.number })}</span>
										<span class="trk-len">{len(tr.length_ms)}</span>
										<StatusLabel tone={tn}>{gone ? t('mediafiles.state.missingFile') : (serverWords(st?.state_label) ?? t('music.missing'))}</StatusLabel>
										{#if manage && st}<RowIcon icon="search" title={t('music.lookForItNow')} label={t('music.lookFor', { name: tr.name ?? '' })} disabled={tn === 'have' || tn === 'downloading' || (gone && !(tr.keep_up_to_date && a.keep_up_to_date)) || busy === `t${tr.id}`} onclick={() => search({ slot_id: st.id }, `t${tr.id}`, tr.name ? t('music.searchingFor', { name: tr.name }) : t('music.searchingForTrack'))} />{/if}
									</li>
								{:else}
									{#each [0, 1, 2] as i (i)}<li class="trk skel"></li>{/each}
								{/each}
							</ol>
							<a class="open-page" href={albumPage(a)} aria-label={t('music.openTheAlbumPage2', { name: a.name })}>{t('music.openTheAlbumPage')}<Icon name="chevronRight" size={15} /></a>
						</LibraryRow>
					{/each}
				</div>
			{:else}
				<p class="muted">{show === 'left_out' ? t('music.nothingHere') : t('music.noReleasesIncludedYet')}</p>
			{/each}
		</div>

		{#if manage}
			<div class="pane" data-testid="history-pane" hidden={tab !== 'history'}><HistoryTimeline {events} title={ti} /></div>
			<div class="pane settings" data-testid="settings-pane" hidden={tab !== 'settings'}>
				<SettingsGroup title={t('ui.settingsGroups.downloads')}>
					<SettingRow label={t('music.keepUpToDate2')} tip={t('music.newAndBetterCopies')}><KeepSwitch t={ti} busy={busy === 'keep'} reload={load} guardTab={() => {}} toggle={keepTitle} /></SettingRow>
					<SettingRow label={t('music.quality')} tip={qHint || undefined} tipWrap stack testid="quality-row">
						<ChoiceBar label={t('music.quality')} options={qPresets.map((r) => ({ value: r.id, label: setWord(r), title: r.name }))} value={ti.pick_rules_id} disabled={busy === 'rules'} onpick={setRules} moreOn={!!qCustom}>
							{#snippet more()}
								<Menu label={qCustom ? t('music.qualityOtherSets', { name: qCustom.name }) : t('music.customQualitySets')} variant="button" width={230} items={qMenu}>{#snippet trigger()}<i>{qCustom?.name ?? t('music.custom')}</i><Icon name="chevronDown" size={13} />{/snippet}</Menu>
							{/snippet}
						</ChoiceBar>
					</SettingRow>
					<SettingRow label={t('music.releases')} tip={kindHint} stack testid="kinds-row">
						<ChoiceBar label={t('music.releases')} options={[{ value: 'albums', label: t('music.albums') }, { value: 'eps', label: t('music.eps2') }, { value: 'singles', label: t('music.singles2') }]} value={kindPick === 'custom' ? null : kindPick} disabled={busy === 'kinds'} onpick={setKinds} moreOn={kindPick === 'custom'}>
							{#snippet more()}
								<Menu label={t('music.releaseKinds')} variant="button" width={200} items={kindMenu}>{#snippet trigger()}<i>{t('music.custom')}</i><Icon name="chevronDown" size={13} />{/snippet}</Menu>
							{/snippet}
						</ChoiceBar>
					</SettingRow>
				</SettingsGroup>
				{#if folders.length > 1 || renameCount}
					<SettingsGroup title={t('ui.settingsGroups.naming')}>
						{#if folders.length > 1}
							<SettingRow label={t('music.folder')} testid="folder-row"><SettingPick label={t('music.folder')} text={curFolder?.label ?? t('music.folder')} items={folderMenu} width={260} /></SettingRow>
						{/if}
						{#if renameCount}
							<SettingRow label={t('music.renameFiles')} tip={renameCount === 1 ? t('music.n1FileGetsA') : t('music.filesGetANew', { n: renameCount })} onclick={() => (renameOpen = true)}><Icon name="chevronRight" size={16} /></SettingRow>
						{/if}
					</SettingsGroup>
				{/if}
				<SettingsGroup title={t('ui.settingsGroups.metadata')}>
					<SettingRow label={t('music.refreshDetails')} tip={`${t('music.newAlbumsAndTracks')}${ti.refreshed_at ? ` · ${ago(ti.refreshed_at)}` : ''}`} tipWrap disabled={busy === 'refresh'} onclick={refresh}><span style="color: var(--accent-text); font: 600 14px/1 var(--font-ui)">{t('music.refreshButton')}</span></SettingRow>
				</SettingsGroup>
				<SettingsGroup danger>
					<SettingRow danger label={t('music.deleteArtist')} onclick={() => (deleteOpen = true)}><Icon name="trash" size={16} /></SettingRow>
				</SettingsGroup>
			</div>
		{/if}
	</div>

	{#if manage}
		{#if linkAlbum}<AlbumFolderLink albumId={linkAlbum.id} name={linkAlbum.name} ondone={load} onclose={() => (linkAlbum = null)} />{/if}
		<ReleaseSheet bind:open={pickOpen} {titleId} name={ti.name} scope={pickScope} words={false} onchosen={load} />
		<Sheet open={!!moveTo} onclose={() => (moveTo = null)} title={t('music.moveTo', { name: moveTo?.label ?? '' })} description={t('music.itsFilesMoveTo')} size="sm">
			<p class="move-path">{moveTo?.path}</p>
			<div class="move-actions">
				<PillButton onclick={() => (moveTo = null)}>{t('music.cancel')}</PillButton>
				<PillButton primary disabled={busy === 'move'} onclick={moveFolder}>{t('music.moveFiles')}</PillButton>
			</div>
		</Sheet>
		<DeleteSheet bind:open={deleteOpen} {titleId} name={ti.name} kind="artist" ondone={() => ondeleted?.()} />
		<ShowDeleteDialog bind:this={albumDeleter} {titleId} name={ti.name} kind="artist" ondone={afterAlbumDelete} />
		<Sheet bind:open={renameOpen} title={t('music.renameFiles')} description={ti.name} size="md">
			{#if renameOpen}<RenamePreview {titleId} onDone={() => { renameOpen = false; void load(); }} />{/if}
		</Sheet>
		<Sheet bind:open={kindsOpen} title={t('music.albumKinds')} description={ti.name} size="md">
			<form class="kf" onsubmit={saveKinds}>
				<div class="field">
					<label for="al-new">{t('music.newAlbums')}</label>
					<select id="al-new" class="input" bind:value={eNew}>
						{#each newAlbumChoices as [v, l] (v)}<option value={v}>{l}</option>{/each}
					</select>
				</div>
				<fieldset class="kf-set">
					<legend><b>{t('music.albumKinds')}</b></legend>
					<div class="kf-boxes">
						{#each mainKinds as [v, l] (v)}<label class="kf-box"><input type="checkbox" checked={eTypes.includes(v)} onchange={(e) => (eTypes = toggleKind(eTypes, v, e.currentTarget.checked, mainKinds))} /> {l}</label>{/each}
					</div>
				</fieldset>
				<button type="button" class="kf-more" aria-expanded={moreKinds} onclick={() => (moreKinds = !moreKinds)}>{moreKinds ? t('music.fewerKinds') : t('music.liveCompilationsAndMore')}<Icon name="chevronDown" size={14} /></button>
				{#if moreKinds}
				<fieldset class="kf-set">
					<legend><b>{t('music.extraKinds')}</b></legend>
					<div class="kf-boxes">
						{#each extraKinds as [v, l] (v)}<label class="kf-box"><input type="checkbox" checked={eExtras.includes(v)} onchange={(e) => (eExtras = toggleKind(eExtras, v, e.currentTarget.checked, extraKinds))} /> {l}</label>{/each}
					</div>
				</fieldset>
				<fieldset class="kf-set">
					<legend><b>{t('music.pressingsThatCount')}</b></legend>
					<div class="kf-boxes">
						{#each pressingStatuses as [v, l] (v)}<label class="kf-box"><input type="checkbox" checked={eStatuses.includes(v)} onchange={(e) => (eStatuses = toggleKind(eStatuses, v, e.currentTarget.checked, pressingStatuses))} /> {l}</label>{/each}
					</div>
				</fieldset>
				{/if}
				{#if kindsError}<p class="form-error" role="alert">{kindsError}</p>{/if}
				<div class="kf-acts">
					<Button variant="plain" onclick={() => (kindsOpen = false)}>{t('music.cancel')}</Button>
					<Button variant="primary" type="submit" disabled={saving || !eTypes.length || !eExtras.length || !eStatuses.length} busy={saving}>{t('music.save')}</Button>
				</div>
			</form>
		</Sheet>
	{/if}
{:else}
	<div class="skel" aria-busy="true"></div>
{/if}

<style>
	.al { display: grid; margin-top: 8px; }
	.pane { display: grid; align-content: start; min-width: 0; }
	.pane[hidden] { display: none; }
	.settings { gap: 28px; }
	.skel { height: 220px; border-radius: calc(18px * var(--radius-scale, 1)); background: var(--surface-2); }
	.dls { margin-top: clamp(28px, 4vw, 44px); min-width: 0; }
	.dls :global(.tp-h2) { font: 700 20px/1.2 var(--font-ui); letter-spacing: -.01em; margin-bottom: 12px; }
	.sect-head { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 0 12px; }
	.sect-head :global(.chips) { margin-top: 16px; }
	.group-label { margin: 14px 0 8px; color: var(--text-muted); font: 700 12px/1 var(--font-ui); letter-spacing: .06em; text-transform: uppercase; }
	.group-label span { margin-inline-start: 4px; opacity: .7; }
	.list { display: grid; gap: 8px; }
	.list :global(.lrow) { content-visibility: auto; contain-intrinsic-size: auto 66px; }
	.open-page { display: flex; align-items: center; justify-content: flex-end; gap: 4px; min-height: var(--tap); padding: 0 16px; border-top: .5px solid color-mix(in srgb, var(--text) 8%, transparent); color: var(--accent-text); font: 600 14px/1 var(--font-ui); text-decoration: none; }
	.waits { margin: 0 0 8px; font: var(--t-footnote); }
	.tracks { display: grid; margin: 0; padding: 0 8px 8px; list-style: none; }
	.trk { display: grid; grid-template-columns: 34px minmax(0, 1fr) auto auto 32px; align-items: center; gap: 12px; min-height: 42px; padding: 0 8px; border-radius: calc(8px * var(--radius-scale, 1)); font: 500 14px/1.2 var(--font-ui); content-visibility: auto; contain-intrinsic-size: auto 42px; }
	.trk:hover { background: color-mix(in srgb, var(--text) 5%, transparent); }
	.trk.skel { height: 42px; background: color-mix(in srgb, var(--text) 5%, transparent); margin-top: 4px; }
	.trk-n { color: var(--text-muted); font-variant-numeric: tabular-nums; text-align: end; }
	.trk-name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.trk-len { color: var(--text-muted); font-variant-numeric: tabular-nums; }
	.kf { display: grid; gap: var(--s-4); }
	.kf-set { margin: 0; padding: 0; border: 0; }
	.kf-set legend { margin-bottom: var(--s-2); font-size: var(--text-sm); }
	.kf-boxes { display: grid; grid-template-columns: repeat(auto-fill, minmax(140px, 1fr)); gap: var(--s-2); }
	.kf-box { display: flex; align-items: center; gap: var(--s-2); min-height: var(--tap); font-size: var(--text-sm); }
	.kf-acts { position: sticky; bottom: 0; display: flex; justify-content: flex-end; gap: var(--s-2); padding: 12px 0 4px; margin-bottom: -4px; background: inherit; }
	.kf-more { justify-self: start; display: inline-flex; align-items: center; gap: 6px; padding: 0; border: 0; background: none; color: var(--text-muted); font: 600 14px/1 var(--font-ui); cursor: pointer; }
	.kf-more[aria-expanded='true'] :global(svg) { transform: rotate(180deg); }
	@media (pointer: coarse) { .kf-more { min-height: 44px; } }
	.move-path { margin: 0 0 16px; color: var(--text-muted); font: 500 13px/1.4 var(--font-mono, ui-monospace, monospace); overflow-wrap: anywhere; }
	.move-actions { display: flex; justify-content: flex-end; gap: 8px; }
	@media (max-width: 600px) { .trk { grid-template-columns: 26px minmax(0, 1fr) auto 32px; } .trk-len { display: none; } }
</style>
