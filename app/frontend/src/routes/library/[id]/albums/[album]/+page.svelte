<script lang="ts">
	import { serverWords } from '#lib/core/i18n/server-words.ts';
	import '#lib/ui/title-page.css';
	import PageLoader from '#lib/ui/PageLoader.svelte';
	import Button from '#lib/ui/Button.svelte';
	import IconButton from '#lib/ui/IconButton.svelte';
	import { TitleEmpty as EmptyState } from '#lib/mediafiles/index.ts';
	import TitleHero from '#lib/ui/TitleHero.svelte';
	import ActionButton from '#lib/ui/ActionButton.svelte';
	import ActionMenu from '#lib/ui/ActionMenu.svelte';
	import type { MenuItem } from '#lib/ui/Menu.svelte';
	import TitleSection from '#lib/ui/TitleSection.svelte';
	import Sheet from '#lib/ui/Sheet.svelte';
	import Menu from '#lib/ui/Menu.svelte';
	import StatusCard from '#lib/ui/StatusCard.svelte';
	import StatusLabel from '#lib/ui/StatusLabel.svelte';
	import PillButton from '#lib/ui/PillButton.svelte';
	import RowIcon from '#lib/ui/RowIcon.svelte';
	import TitleTabs from '#lib/ui/TitleTabs.svelte';
	import { HistoryTimeline } from '#lib/downloads/index.ts';
	import SettingsGroup from '#lib/ui/SettingsGroup.svelte';
	import SettingRow from '#lib/ui/SettingRow.svelte';
	import { pickTab, readTab, type TitleTab, type TitleTabItem } from '#lib/ui/title-tabs.ts';
	import Icon from '#lib/ui/Icon.svelte';
	import Shelf from '#lib/ui/Shelf.svelte';
	import WideCard from '#lib/ui/WideCard.svelte';
	import { audienceStatus } from '#lib/ui/title-status.ts';
	import { SkTrackRow } from '#lib/ui/sk/index.ts';
	import { HistoryLine as CompactRow, isRoutine, groupDownloads } from '#lib/downloads/index.ts';
	import { crumbFor, fileGone, RenamePreview, ShowDeleteDialog, ShowReleases } from '#lib/mediafiles/index.ts';
	import { albumCover, albumKind, albumStateOf, albumYear, listedTracks, pressingLabel, trackLength, noSongsLine, TRACK_REASK_MS, sleep, trackListView } from '#lib/music/index.ts';
	import type { PressingView, TrackView } from '#lib/music/index.ts';
	import { ReportSheet, hasFile } from '#lib/requests/index.ts';
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import { tick } from 'svelte';
	import { to } from '#lib/core/paths.ts';
	import { api, message } from '#lib/core/api.ts';
	import { tone } from '#lib/core/format.ts';
	import { scrollToStart } from '#lib/core/motion.ts';
	import { session } from '#lib/core/session.svelte.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import type { AlbumSummary, EventPage, EventRecord, TitleView } from '#lib/core/types.ts';
	import { t as tr } from '#lib/core/i18n/i18n.svelte.ts';
	import { refreshArtist } from '#lib/music/index.ts';

	// One album: its tracks with their state, every Pressing MusicBrainz lists, its History, and for the staff Keep up to date, which Pressing is used, Rename files for the album and Delete for the album or a track.

	const titleId = $derived(Number(page.params.id));
	const albumId = $derived(Number(page.params.album));
	const staff = $derived(session.can('manage_library'));
	let album = $state<AlbumSummary | null>(null);
	let pressings = $state<PressingView[]>([]);
	let allTracks = $state<TrackView[] | null>(null);
	// The songs shown and added up are the ones the album's count covers, as on the artist's Library tab.
	const tracks = $derived(album && allTracks ? listedTracks(album, allTracks) : allTracks);
	// Songs the edition no longer has but that still hold a file: staff see them last, uncounted, so the file can be deleted here.
	const unlisted = $derived(staff ? (allTracks ?? []).filter((x) => !tracks?.includes(x)) : []);
	let artist = $state<TitleView | null>(null);
	let error = $state('');
	let notFound = $state(false);
	let chosen = $state(0);
	let busy = $state('');
	async function include() {
		busy = 'include';
		try {
			await api.put(`/albums/${albumId}`, { include: true });
			await load();
		} catch (e) {
			toasts.push(tr('library.album.updateFailed'), 'fail', { body: message(e) });
		} finally {
			busy = '';
		}
	}
	async function refresh() {
		busy = 'refresh';
		try {
			await refreshArtist(titleId);
			await load();
			if (!tracks?.length) throw new Error(noSongsLine());
		} catch (e) {
			toasts.push(tr('library.page.refreshFailed'), 'fail', { body: message(e) });
		} finally {
			busy = '';
		}
	}

	const discs = $derived(new Set((allTracks ?? []).map((t) => t.disc)).size);
	const current = $derived(pressings.find((p) => p.chosen));

	// History of this album: its tracks' Events and those naming the album.
	let history = $state<EventRecord[]>([]);
	let historyTotal = $state(0);
	async function loadHistory() {
		if (!staff) return;
		try {
			const h = await api.get<EventPage>(`/events?album=${albumId}&limit=30`);
			history = h.events;
			historyTotal = h.total;
		} catch {
			// History is a side card; the page works without it.
		}
	}

	// Rename files of this album, and delete the album or one track.
	let renameOpen = $state(false);
	let deleter: ReturnType<typeof ShowDeleteDialog> | undefined = $state();
	function openRename() {
		renameOpen = true;
	}
	function trackLabel(t: TrackView): string {
		const n = String(t.number).padStart(2, '0');
		return `${discs > 1 ? tr('library.album.discTrack', { disc: t.disc, n }) : tr('library.album.track', { n })}${t.name ? ` ${t.name}` : ''}`;
	}
	async function afterDelete() {
		// A kept edition with no files left is gone after a delete: back to the artist.
		if (album?.edition) return goto(to(`/library/${titleId}`));
		await load();
		void loadHistory();
	}

	// No songs yet: ask again quietly with growing pauses, about a minute, then show a neutral line.
	let askingSongs = $state(false);
	let songsStop: AbortController | null = null;
	async function askSongs(id: number) {
		songsStop?.abort();
		const stop = (songsStop = new AbortController());
		askingSongs = true;
		try {
			for (const ms of TRACK_REASK_MS) {
				await sleep(ms, stop.signal);
				try {
					const got = (await api.get<{ tracks: TrackView[] }>(`/albums/${id}/tracks`)).tracks;
					if (id !== albumId || stop.signal.aborted) return;
					if (got.length) {
						allTracks = got;
						return;
					}
				} catch {
					/* Keep what is shown and try again. */
				}
			}
		} catch {
			return;
		} finally {
			if (songsStop === stop) askingSongs = false;
		}
	}

	async function load() {
		try {
			const r = await api.get<{ album: AlbumSummary; title_id: number; pressings: PressingView[] }>(`/albums/${albumId}`);
			album = r.album;
			pressings = r.pressings;
			chosen = r.pressings.find((p) => p.chosen)?.id ?? 0;
			allTracks = (await api.get<{ tracks: TrackView[] }>(`/albums/${albumId}/tracks`)).tracks;
			artist = await api.get<TitleView>(`/titles/${r.title_id}`);
			error = '';
			if (!allTracks.length && r.album.included) void askSongs(albumId);
		} catch (e) {
			const m = message(e);
			if (/no such album/i.test(m)) notFound = true;
			else error = m;
		}
	}

	$effect(() => {
		void albumId;
		askingSongs = false;
		void load();
		void loadHistory();
		return () => songsStop?.abort();
	});

	// The other albums of the artist (More by the artist), newest first.
	let siblings = $state<AlbumSummary[]>([]);
	$effect(() => {
		const t = titleId;
		const a = albumId;
		let live = true;
		api.get<{ albums: AlbumSummary[] }>(`/titles/${t}/albums`)
			.then((r) => live && (siblings = (r.albums ?? []).filter((x) => x.id !== a)))
			.catch(() => {
				/* An extra row: the page works without it. */
			});
		return () => (live = false);
	});
	const more = $derived([...siblings].sort((x, y) => (y.release_date ?? '').localeCompare(x.release_date ?? '')).slice(0, 18));
	// The cover, once known to load; else the artist's picture fills the frame.
	let coverOk = $state(false);
	$effect(() => {
		const id = album?.id;
		coverOk = false;
		if (!id || typeof Image === 'undefined') return;
		const img = new Image();
		img.onload = () => album?.id === id && (coverOk = true);
		img.src = albumCover(id);
	});
	const totalLength = $derived.by(() => {
		const ms = (tracks ?? []).reduce((n, t) => n + (t.length_ms ?? 0), 0);
		if (!ms) return '';
		const m = Math.round(ms / 60000);
		return m >= 60 ? tr('library.album.hrMin', { h: Math.floor(m / 60), m: m % 60 }) : tr('shows.sheet.minutes', { n: m });
	});
	const audience = $derived(audienceStatus(album && album.in_library > 0 && !album.missing ? 'in_library' : 'missing', staff ? 'staff' : 'member', { tracked: true, titleKind: 'artist' }));
	const heroItems = $derived<MenuItem[]>([
		{ label: tr('mediafiles.releaseSheet.choose'), icon: 'list', onselect: () => search(false), disabled: busy === 'list' || !album?.included },
		{ kind: 'separator' },
		{ label: tr('shows.page.renameFiles'), icon: 'copy', onselect: openRename },
		{ kind: 'separator' },
		{ label: album?.keep_up_to_date ? tr('discover.titleOwned.stopKeeping') : tr('discover.titleOwned.keepUpToDate'), icon: 'check', disabled: busy === 'keep' || !album?.included, onselect: () => album && setKeep(!album.keep_up_to_date) },
		{ label: tr('music.refreshDetails'), icon: 'refresh', onselect: refresh, disabled: busy === 'refresh' || !album?.included },
		{ label: tr('discover.titleOwned.allHistory'), icon: 'clock', href: to(`/downloads/history?title=${titleId}`) },
		{ label: tr('library.album.deleteAlbum'), icon: 'trash', destructive: true, onselect: () => deleter?.open({ albumId, label: album?.name ?? tr('library.album.album') }) }
	]);
	// Report a problem: anyone, once a track of the album has a file; members get it as their only More item.
	let reportOpen = $state(false);
	const mayReport = $derived(!!artist && (tracks ?? []).some(hasFile));
	const moreItems = $derived<MenuItem[]>([...(staff ? heroItems : []), ...(mayReport ? [...(staff ? [{ kind: 'separator' as const }] : []), { label: tr('library.title.report'), icon: 'alert' as const, onselect: () => (reportOpen = true) }] : [])]);
	// The same tabs as the artist, a movie and a show, for people who manage the library: Library (status card and tracks), History and Settings.
	let albumTab = $state<TitleTab>(typeof location !== 'undefined' ? (readTab(location.search) ?? 'library') : 'library');
	const tabNow = $derived(pickTab(albumTab, staff ? ['library', 'history', 'settings'] : ['library'], 'library'));
	const albumTabs = $derived<TitleTabItem[]>([{ v: 'library', label: tr('music.library') }, { v: 'history', label: tr('music.history') }, { v: 'settings', label: tr('music.settings') }]);
	function toLibrary() {
		albumTab = 'library';
		void tick().then(() => scrollToStart(document.getElementById('album-library')));
	}
	// The four states of the status card, as on a movie or an artist.
	const libKind = $derived<'have' | 'downloading' | 'failed' | 'missing'>(album?.state === 'downloading' ? 'downloading' : album?.state === 'failed' ? 'failed' : album && album.in_library > 0 ? 'have' : 'missing');
	const labelTone = (s = '') => (['have', 'imported', 'in_library', 'kept'].includes(s) ? 'have' : ['downloading', 'importing', 'searching'].includes(s) ? 'downloading' : s === 'failed' ? 'failed' : 'missing');

	// Search now lets HolyArrs pick; Choose a release lists every Release.
	let listing = $state(false);
	let listJobs = $state<number[]>([]);
	const scope = $derived({ label: `${artist?.name ?? tr('mediafiles.kindCap.artist')} – ${album?.name ?? tr('library.album.album')}`, query: `album_id=${albumId}` });

	async function search(choose: boolean) {
		busy = choose ? 'search' : 'list';
		try {
			const r = await api.post<{ job_ids: number[] }>(`/titles/${titleId}/search`, choose ? { album_id: albumId } : { album_id: albumId, choose: false });
			if (choose) toasts.push(tr('mediafiles.showReleases.searchingFor', { name: album?.name ?? '' }), 'info');
			else {
				listJobs = r.job_ids;
				listing = true;
			}
		} catch (e) {
			toasts.push(tr('mediafiles.title.startFailed'), 'fail', { body: message(e) });
		} finally {
			busy = '';
		}
	}

	async function setKeep(keep: boolean) {
		busy = 'keep';
		try {
			album = await api.put<AlbumSummary>(`/albums/${albumId}`, { keep_up_to_date: keep });
			toasts.push(tr(keep ? 'library.album.kept' : 'library.album.notKept'), 'ok');
			await load();
		} catch (e) {
			toasts.push(tr('library.album.updateFailed'), 'fail', { body: message(e) });
		} finally {
			busy = '';
		}
	}

	// History as compact rows like the movie and artist pages; Edition as a menu that asks before it changes.
	const histRows = $derived(groupDownloads(history.filter((e) => !isRoutine(e.Kind))));
	const histTitles = $derived(new Map(artist ? [[artist.id, artist]] : []));
	let editionOpen = $state(false);
	const editionMenu = $derived<MenuItem[]>(pressings.map((p) => ({ label: pressingLabel(p), checked: !!p.chosen, onselect: () => { if (!p.chosen) { chosen = p.id; editionOpen = true; } } })));
	async function usePressing(e?: Event) {
		e?.preventDefault();
		editionOpen = false;
		busy = 'pressing';
		try {
			album = await api.put<AlbumSummary>(`/albums/${albumId}`, { pressing_id: chosen });
			toasts.push(tr('library.album.pressingChanged'), 'ok', { body: pressings.find((p) => p.id === chosen)?.name ?? tr('library.album.tracksFollow') });
			await load();
		} catch (err) {
			toasts.push(tr('library.album.pressingFailed'), 'fail', { body: message(err) });
		} finally {
			busy = '';
		}
	}
	// Keep both: the picked edition becomes its own album, with its own tracks and folder; this album stays as it is.
	async function keepBoth() {
		editionOpen = false;
		busy = 'pressing';
		try {
			const e = await api.put<AlbumSummary>(`/albums/${albumId}`, { keep_edition: chosen });
			toasts.push(tr('library.album.editionKept'), 'ok', { body: e.name });
			await goto(to(`/library/${titleId}/albums/${e.id}`));
		} catch (err) {
			toasts.push(tr('library.album.editionKeepFailed'), 'fail', { body: message(err) });
		} finally {
			busy = '';
		}
	}
	let atOnce = $state(false);
	$effect(() => void api.get<{ delete_at_once: boolean }>('/settings/files').then((r) => (atOnce = r.delete_at_once), () => {}));
</script>

<svelte:head><title>{album?.name ?? tr('library.album.album')} · HolyArrs</title></svelte:head>

{#if notFound}
	<h1 class="sr-only">{tr('library.album.album')}</h1>
	<EmptyState icon="music" title={tr('library.album.notInLibrary')}>
		<p>{tr('library.album.noLonger')}</p>
		{#snippet actions()}<Button href={to(`/library/${titleId}`)}>{tr('library.album.backArtist')}</Button>{/snippet}
	</EmptyState>
{:else if error}
	<p class="notice bad" role="alert">{error}</p>
{:else}
<PageLoader loading={!album} label={tr('library.album.loading')}>
{#if album}
	{@const st = albumStateOf(album)}
	<div class="tp">
		<TitleHero
			title={album.name}
			cover={coverOk ? albumCover(album.id) : null}
			poster={coverOk ? null : artist?.artwork[0]}
			square
			crumbIcon="music"
			breadcrumb={[{ href: to(crumbFor('artist').path), label: crumbFor('artist').label }, { href: to(`/library/${titleId}`), label: artist?.name ?? tr('mediafiles.kindCap.artist') }, { href: to(`/library/${titleId}/albums/${albumId}`), label: album.name }]}
			meta={[albumYear(album.release_date), albumKind(album), tracks?.length ? tr('mediafiles.unit.track.' + (tracks.length === 1 ? 'one' : 'other'), { n: tracks.length }) : '', totalLength].filter(Boolean)}
			status={audience.kind}
			statusLabel={staff ? st.label : audience.label}
			description={album.disambiguation}
		>
			{#snippet byline()}
				{#if artist}<a class="artist-link" href={to(`/library/${titleId}`)}>{artist.name}</a>{/if}
				{#if album!.dropped}<span>{tr('library.album.noLongerListed')}</span>{/if}
			{/snippet}
			{#snippet actions()}
				{#if staff}
					<!-- Like a movie or an artist: Get missing while tracks are missing, Include for a left-out album, a quiet In Library when there is nothing to do. -->
					{#if !album!.included}
						<ActionButton icon="plus" label={tr('music.include')} caption={tr('music.include')} primary disabled={busy === 'include'} onclick={include} data-testid="hero-library" />
					{:else if album!.missing > 0 || album!.file_missing_kept || album!.state === 'better_wanted'}
						<ActionButton icon="search" label={st.label} caption={album!.state === 'better_wanted' && !album!.missing && !album!.file_missing_kept ? tr('shows.search.better') : tr('discover.titlePage.getMissing')} primary disabled={busy === 'search'} onclick={() => search(true)} data-testid="hero-library" />
					{:else}
						<ActionButton icon="check" label={tr('shows.page.goLibrary')} caption={tr('shows.page.inLibraryCaption')} onclick={toLibrary} data-testid="hero-library" />
					{/if}
					<ActionMenu label={tr('shows.page.moreActions')} caption={tr('shows.page.more')} icon="more" items={moreItems} />
				{:else if mayReport}
					<ActionMenu label={tr('shows.page.moreActions')} caption={tr('shows.page.more')} icon="more" items={moreItems} />
				{/if}
			{/snippet}
		</TitleHero>

		{#if staff}<TitleTabs tabs={albumTabs} value={tabNow} onchange={(v) => (albumTab = v)} fallback="library" testid="album-tabs" />{/if}
		<div class="alb">
		{#if tabNow === 'library'}
		{#if staff}
			<div id="album-library">
			<StatusCard kind={libKind} title={tr('library.album.haveOf', { have: album.in_library, total: album.tracks })} sub={libKind === 'have' ? undefined : st.label}>
				<span class="sr-only" data-testid="album-state">{st.label}</span>
				{#snippet actions()}
					{#if !album!.included}<PillButton primary icon="plus" disabled={busy === 'include'} onclick={include} data-testid="album-include">{tr('music.include')}</PillButton>
					{:else}<PillButton icon="grid" disabled={busy === 'list'} onclick={() => search(false)} data-testid="album-choose">{tr('mediafiles.releaseSheet.choose')}</PillButton>{/if}
				{/snippet}
			</StatusCard>
			</div>
		{/if}
		<TitleSection id="h-tracks" title={tr('library.album.tracks')} primary>
			{#if !tracks?.length && album.included && trackListView(0, askingSongs || tracks === null) === 'skeleton'}
				<ol class="tracks" aria-busy="true" aria-label={tr('library.album.loadingTracks')}>{#each Array.from({ length: 8 }, (_, i) => i) as i (i)}<li><SkTrackRow height={52} /></li>{/each}</ol>
			{:else if !tracks?.length}
				<p class="small muted">{album.included ? noSongsLine() : tr('library.album.leftOut')}</p>
				{#if staff && album.included}<Button icon="refresh" busy={busy === 'refresh'} disabled={busy === 'refresh'} onclick={refresh} data-testid="album-refresh">{tr('music.refreshDetails')}</Button>{/if}
			{:else}
				{@const allOk = tracks.every((x) => x.slots.length > 0 && x.slots.every((sl) => tone(sl.state) === 'ok' && !fileGone(sl)))}
				<ol class="tracks">
					{#each [...tracks, ...unlisted] as t (t.id)}
						{@const offList = unlisted.includes(t)}
						{@const here = t.slots.some((sl) => tone(sl.state) === 'ok' && !fileGone(sl))}
						<li class="trk" data-testid="track">
							<span class="trk-n" aria-hidden="true">{discs > 1 ? `${t.disc}-` : ''}{t.number}</span>
							<span class="trk-name">{t.name || tr('shows.page.nameUnknown')}</span>
							<span class="trk-len">{trackLength(t.length_ms)}</span>
							{#if staff}
								<span class="trk-st">
									{#if offList}<span data-testid="track-unlisted"><StatusLabel tone="wait">{tr('library.album.noLongerListed')}</StatusLabel></span>{/if}
									{#each allOk || offList ? [] : t.slots as sl (sl.id)}
										<span data-testid="track-state"><StatusLabel tone={fileGone(sl) ? 'missing' : labelTone(sl.state)}>{t.slots.length > 1 ? `${sl.version}: ` : ''}{fileGone(sl) ? tr('mediafiles.state.missingFile') : serverWords(sl.state_label)}</StatusLabel></span>
									{/each}
								</span>
								<RowIcon icon="trash" label={tr('mediafiles.showDelete.deleteLabel', { what: trackLabel(t) })} onclick={() => deleter?.open({ trackIds: [t.id], label: trackLabel(t) })} data-testid="delete-track" />
							{:else}
								<span class="mark" class:here data-testid="track-state">{here ? tr('shows.list.inLibrary') : tr('library.album.notHere')}</span>
							{/if}
						</li>
					{/each}
				</ol>
			{/if}
		</TitleSection>
		{:else if tabNow === 'history' && artist}
			<div data-testid="album-history"><HistoryTimeline events={history} title={artist} /></div>
		{:else if tabNow === 'settings'}
			<div class="settings" data-testid="settings-pane">
				<SettingsGroup title={tr('ui.settingsGroups.downloads')}>
					<SettingRow label={tr('shows.sheet.keep')} tip={album.included ? tr('library.album.keepHint') : tr('library.album.keepOut')} tipWrap disabled={busy === 'keep' || !album.included} onclick={() => setKeep(!album!.keep_up_to_date)}>
						<span class="alb-switch" class:on={album.keep_up_to_date} role="switch" aria-checked={album.keep_up_to_date} aria-label={tr('shows.sheet.keep')}></span>
					</SettingRow>
					{#if album.edition && current}
						<SettingRow label={tr('library.album.edition')} tip={tr('library.album.keptEdition')} tipWrap testid="kept-edition"><span class="alb-pick"><i>{pressingLabel(current).replace(album.name + ' · ', '')}</i></span></SettingRow>
					{:else if pressings.length > 1 && current}
						<SettingRow label={tr('library.album.edition')} tip={current.chosen_by === 'person' ? tr('library.album.byHand') : tr('library.album.byRule')} tipWrap testid="chosen-pressing">
							<div class="alb-pick"><Menu label={tr('library.album.edition')} variant="button" width={340} items={editionMenu}>{#snippet trigger()}<i>{pressingLabel(current!).replace(album!.name + ' · ', '')}</i><Icon name="chevronDown" size={14} />{/snippet}</Menu></div>
						</SettingRow>
					{/if}
				</SettingsGroup>
				<SettingsGroup title={tr('ui.settingsGroups.metadata')}>
					<SettingRow label={tr('music.refreshDetails')} disabled={busy === 'refresh' || !album.included} onclick={refresh}><span style="color: var(--accent-text); font: 600 14px/1 var(--font-ui)">{tr('music.refreshButton')}</span></SettingRow>
				</SettingsGroup>
				<SettingsGroup danger>
					<SettingRow danger label={tr('library.album.deleteAlbum')} onclick={() => deleter?.open({ albumId, label: album?.name ?? tr('library.album.album') })}><Icon name="trash" size={16} /></SettingRow>
				</SettingsGroup>
			</div>
		{/if}
		</div>

		{#if more.length}
			<Shelf title={tr('library.album.moreBy', { name: artist?.name ?? tr('library.album.theArtist') })} item="var(--title-item)" anchor="title-similar" placeholder="wide" lines={1}>
				{#each more as a (a.id)}
					<WideCard title={a.name} href={to(`/library/${titleId}/albums/${a.id}`)} image={albumCover(a.id)} needsArt kind="artist" subtitle={[albumYear(a.release_date), albumKind(a)].filter(Boolean).join(' · ')} owned={a.in_library > 0 ? { state: a.missing ? 'partial' : 'available', label: a.missing ? tr('library.album.tracksHere', { have: a.in_library, total: a.tracks }) : tr('shows.list.inLibrary') } : null} />
				{/each}
			</Shelf>
		{/if}

		{#if staff}
			<Sheet bind:open={listing} title={tr('mediafiles.releaseSheet.choose')} description={scope.label} size="lg">
				{#if listing}<ShowReleases titleId={artist?.id ?? titleId} {scope} jobs={listJobs} music bare onclose={() => (listing = false)} onchange={load} />{/if}
			</Sheet>
			<Sheet bind:open={editionOpen} title={tr('library.album.followEdition')} description={pressings.find((p) => p.id === chosen) ? pressingLabel(pressings.find((p) => p.id === chosen)!) : ''} size="sm">
				<p class="small muted">{tr(atOnce ? 'library.album.followForGood' : 'library.album.followNote')}</p>
				<p class="small muted">{tr('library.album.keepBothNote')}</p>
				<div class="row modal-actions">
					<Button variant="plain" onclick={() => (editionOpen = false)}>{tr('mediafiles.dialogs.cancel')}</Button>
					<Button variant="secondary" disabled={busy === 'pressing'} onclick={() => keepBoth()}>{tr('library.album.keepBoth')}</Button>
					<Button variant="primary" disabled={busy === 'pressing'} busy={busy === 'pressing'} onclick={() => usePressing()}>{tr('library.album.useEdition')}</Button>
				</div>
			</Sheet>

			<ShowDeleteDialog bind:this={deleter} titleId={titleId} name={artist?.name ?? tr('mediafiles.kindCap.artist')} kind="artist" ondone={afterDelete} />

			<Sheet bind:open={renameOpen} title={tr('shows.page.renameFiles')} description={album.name} size="md">
				{#if renameOpen}<RenamePreview {titleId} {albumId} onDone={() => { renameOpen = false; void load(); void loadHistory(); }} />{/if}
			</Sheet>
		{/if}
		<!-- Last in the page, never right after the hero: title-page.css gives the hero's next sibling its top margin, which would pull the sheet up. -->
		{#if artist && mayReport}<ReportSheet bind:open={reportOpen} title={artist} album={{ id: album.id, name: album.name, tracks: tracks ?? [] }} />{/if}
	</div>
{/if}
</PageLoader>
{/if}

<style>
	.artist-link { color: var(--text); font-weight: 600; }
	.artist-link:hover { text-decoration: underline; text-underline-offset: 3px; }
	#album-library { margin-bottom: 28px; }
	.alb :global(#h-tracks) { font: 700 20px/1.2 var(--font-ui); letter-spacing: -.01em; margin-bottom: 12px; }
	.tracks { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; }
	.trk { display: grid; grid-template-columns: 34px minmax(0, 1fr) auto auto 32px; align-items: center; gap: 12px; min-height: 46px; padding: 0 8px; border-radius: calc(8px * var(--radius-scale, 1)); font: 500 14px/1.2 var(--font-ui); }
	.trk:hover { background: color-mix(in srgb, var(--text) 5%, transparent); }
	.trk-n { color: var(--text-muted); font-variant-numeric: tabular-nums; text-align: end; }
	.trk-name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.trk-len { color: var(--text-muted); font-variant-numeric: tabular-nums; }
	.trk-st { display: flex; gap: 6px; justify-content: flex-end; }
	.settings { display: grid; gap: 28px; }
	.mark { grid-column: 4 / 6; justify-self: end; font: var(--t-footnote); color: var(--text-muted); }
	.mark.here { color: var(--ok, var(--text)); font-weight: 600; }
	@media (max-width: 600px) { .trk { grid-template-columns: 26px minmax(0, 1fr) auto 32px; } .trk-len { display: none; } }
	.alb-switch { position: relative; flex: none; width: 44px; height: 26px; border-radius: calc(99px * var(--radius-scale, 1)); background: color-mix(in srgb, var(--text) 18%, transparent); }
	.alb-switch::after { content: ''; position: absolute; top: 3px; left: 3px; width: 20px; height: 20px; border-radius: calc(99px * var(--radius-scale, 1)); background: #fff; transition: transform var(--dur-fast) var(--ease-out); }
	.alb-switch.on { background: var(--ok); }
	.alb-switch.on::after { transform: translateX(18px); }
	.alb-pick { flex: none; max-width: 60%; min-width: 0; }
	.alb-pick :global(.ui-pop) { display: flex; max-width: 100%; }
	.alb-pick :global(.trigger) { max-width: 100%; min-width: 0; overflow: hidden; height: 34px; padding: 0 10px; border-radius: calc(9px * var(--radius-scale, 1)); color: var(--text-muted); font: 500 14px/1 var(--font-ui); }
	.alb-pick i { font-style: normal; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.modal-actions { justify-content: flex-end; margin-top: var(--s-6); }
</style>
