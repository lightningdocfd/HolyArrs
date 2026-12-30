<script lang="ts">
		import { ask } from '#lib/ui/ask.svelte.ts';
	import { serverWords } from '#lib/core/i18n/server-words.ts';
	import { t, appLocale } from '#lib/core/i18n/i18n.svelte.ts';
	import TitleSection from '#lib/ui/TitleSection.svelte';
	import Icon from '#lib/ui/Icon.svelte';
	import Menu, { type MenuItem } from '#lib/ui/Menu.svelte';
	import Sheet from '#lib/ui/Sheet.svelte';
	import TitleTags from './TitleTags.svelte';
	import { KeepSwitch } from '#lib/mediafiles/index.ts';
	import StatusCard from '#lib/ui/StatusCard.svelte';
	import StatusLabel from '#lib/ui/StatusLabel.svelte';
	import PillButton from '#lib/ui/PillButton.svelte';
	import FilterChips from '#lib/ui/FilterChips.svelte';
	import LibraryRow, { type RowAction } from '#lib/ui/LibraryRow.svelte';
	import KeepTick from '#lib/ui/KeepTick.svelte';
	import RowIcon from '#lib/ui/RowIcon.svelte';
	import ChoiceBar from '#lib/ui/ChoiceBar.svelte';
	import { HistoryTimeline } from '#lib/downloads/index.ts';
	import SettingsGroup from '#lib/ui/SettingsGroup.svelte';
	import SettingRow from '#lib/ui/SettingRow.svelte';
	import SettingPick from '#lib/ui/SettingPick.svelte';
	import type { OwnedTitle } from './title-owned.svelte.ts';
	import { addedOn, airWords, finaleEpisode, epFile, fileLangs as langs, pathEnd, titleFacts, anyMissing, epQuality, epTone, getAllMissingShown, emptySearchKey, showOffHint, qOrder, qHints, subsCodes } from './title-library-words.ts'; import SeasonPacksRow from './SeasonPacksRow.svelte'; import DetailsSourceRow from './DetailsSourceRow.svelte'; import OwnTitleRow from './OwnTitleRow.svelte'; import SearchWordsRow from './SearchWordsRow.svelte'; import SeasonFoldersRow from './SeasonFoldersRow.svelte'; import TitleLeftovers from './TitleLeftovers.svelte'; import { SeasonLists } from './season-lists.svelte.ts';
	import { ShowVersions, SeasonToolsSheet, EpisodeSheet, chosenWhy, type SheetEpisode } from '#lib/shows/index.ts';
	import { downloadTone, FilePoints, editedLine } from '#lib/downloads/index.ts';
	import { followJob, ticksKey, ticksMoved, leftInDownloader, fileDetails, fileGone, fileHere, qualityBadges, readTags, saveHref, saveClick, seasonLook, ShowDeleteDialog, splitSteps, standInFolder, TitleHeldCopies, type JobView, type RenameStep } from '#lib/mediafiles/index.ts';
	import { copyBadges, MovieVersions } from '#lib/movies/index.ts';
	import { SubtitlePanel, SubtitleChips, subtitleChips, type TitleSubtitles } from '#lib/subtitles/index.ts';
	import { page } from '$app/state';
	import { to } from '#lib/core/paths.ts';
	import { episodeWords } from '#lib/core/episodes.ts';
	import { api, message } from '#lib/core/api.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import { session } from '#lib/core/session.svelte.ts';
	import type { LibraryFolder, PickRulesView, SeasonSummary, TitleView } from '#lib/core/types.ts';
	import { bytes, ago, date } from '#lib/core/format.ts';
	import { orderLabel, splitOutside } from './episode-groups.ts';
	import { EpisodeOrder } from './episode-order.svelte.ts';
	import { belowGoodEnough, onlyVersion, pointsOf, seasonOf, versionRows, versionScope } from './episode-points.ts';
	import { deriveSeasonPick, type SeasonPick } from './season-pick.ts';
	let { own, folders, rules }: { own: OwnedTitle; folders: LibraryFolder[]; rules: PickRulesView[] } = $props();
	const manage = $derived(own.manage);
	const owned = $derived(own.owned); let ticks = ''; $effect(() => { const now = ticksKey(owned), was = ticks; ticks = now; if (owned && ticksMoved(now, was)) for (const n of Object.keys(sl.eps)) void sl.load(owned.id, Number(n)); }); // loaded episode ticks follow the show's (show-keep.ts)
	const ownTab = $derived(own.ownTab);
	const ownedEvents = $derived(own.ownedEvents);
	const busyAction = $derived(own.busyAction);
	const ownState = $derived(own.ownState);
	const ownFiles = $derived(own.ownFiles);
	const ownBadges = $derived(own.ownBadges);
	const ownDownload = $derived(own.ownDownload);
	let epOpen = $state(false);
	// Shows only episodes held below good enough, in every open season.
	let belowOnly = $state(false);
	let epPicked = $state<SheetEpisode | null>(null);
	// With more than one Version, the episode rows and sheet show one at a time: the main one until another is picked.
	let verPick = $state(0);
	const ver = $derived((owned?.versions?.length ?? 0) > 1 ? (owned!.versions.find((v) => v.id === verPick) ?? owned!.versions.find((v) => v.main) ?? owned!.versions[0]).id : 0);
	// The episode with every Version's copy, so the open sheet follows a later switch.
	const rawEp = (e: SheetEpisode) => Object.values(sl.eps).flat().find((x) => x.id === e.id) ?? e;
	const verLabel = $derived(owned?.versions?.find((v) => v.id === ver)?.label ?? '');
	const sl = new SeasonLists(() => ({ id: owned?.id, seasons: owned?.show?.seasons, rev: own.episodesRev, manage }));
	const below = $derived(manage ? Object.values(sl.eps).flat().map((x) => onlyVersion(x, ver)).filter(belowGoodEnough).length : 0);

	function toggleAll(o: TitleView) {
		if (sl.open.size) return sl.open.clear();
		for (const se of o.show?.seasons ?? []) sl.toggle(o.id, se.number);
	}

	async function keepSeason(id: number, n: number, keep: boolean) {
		own.busyAction = `k${n}`;
		try {
			await api.put(`/titles/${id}/seasons/${n}`, { keep_up_to_date: keep });
			await own.loadOwned(id);
			if (sl.eps[n]) await sl.load(id, n);
		} catch (e) {
			toasts.push(t('discover.titleLibrary.couldntUpdateSeason'), 'fail', { body: message(e) });
		} finally {
			own.busyAction = '';
		}
	}

	async function keepEpisode(e: SheetEpisode, n: number) {
		const keep = e.keep_up_to_date === false;
		try {
			await api.put(`/episodes/${e.id}`, { keep_up_to_date: keep });
			sl.eps = { ...sl.eps, [n]: (sl.eps[n] ?? []).map((x) => (x.id === e.id ? { ...x, keep_up_to_date: keep } : x)) }; const oid = own.owned?.id; if (oid) await own.loadOwned(oid);
		} catch (err) {
			toasts.push(t('discover.titleLibrary.couldntUpdateEpisode'), 'fail', { body: message(err) });
		}
	}

	// One season's files, rename and history, and the title's Edit panel.
	let toolsOpen = $state(false);
	let toolsSeason = $state(0);
	let showDeleter: ReturnType<typeof ShowDeleteDialog> | undefined = $state();
	let toolsMode = $state<'files' | 'rename' | 'history'>('files');

	function openTools(id: number, n: number) {
		toolsSeason = n;
		toolsMode = 'files';
		toolsOpen = true;
		if (!sl.eps[n]) void sl.load(id, n);
	}

	// Look for one episode, or a whole season's missing ones.
	// The toast opens the show on the searched season, from wherever it is read later (the alerts list).
	async function epSearch(body: Record<string, unknown>, key: string, done: string, more: { body?: string; season?: number } = {}) {
		const o = owned;
		if (!o) return;
		own.busyAction = key;
		try {
			const res = await api.post(`/titles/${o.id}/search`, body);
			const none = emptySearchKey(res, o);
			if (none) toasts.push(t(none), 'info'); else toasts.push(done, 'info', { body: more.body, href: `/library/${o.id}${more.season != null ? `?season=${more.season}` : ''}` });
		} catch (e) {
			toasts.push(t('discover.titleLibrary.couldntStartSearch'), 'fail', { body: message(e) });
		} finally {
			own.busyAction = '';
		}
	}

	const qKind = $derived(rules.filter((r) => r.kinds.includes(owned?.kind ?? '')));
	const qPresets = $derived(qKind.filter((r) => r.preset && r.name !== '4K').sort((a, b) => (qOrder.indexOf(a.name) + 1 || 99) - (qOrder.indexOf(b.name) + 1 || 99)));
	const qOthers = $derived(qKind.filter((r) => !qPresets.includes(r)));
	const qCustom = $derived(qOthers.find((r) => r.id === owned?.pick_rules_id));
	const qSet = $derived(rules.find((r) => r.id === owned?.pick_rules_id));
	const qHint = $derived(qSet ? (editedLine(qSet) ?? qHints()[qSet.name] ?? (qSet.preset ? '' : t('discover.titleLibrary.yourSet'))) : '');
	const qMenu = $derived<MenuItem[]>([
		...(qOthers.length ? [{ kind: 'heading' as const, label: t('discover.titleLibrary.moreSets') }, ...qOthers.map((r) => ({ label: r.name, checked: r.id === owned?.pick_rules_id, onselect: () => void setRules(r.id) }))] : []),
		...(qOthers.length ? [{ kind: 'separator' as const }] : []),
		{ label: t('discover.titleLibrary.newSet'), icon: 'plus', href: to('/settings/pick-rules/new') },
		{ label: t('discover.titleLibrary.editSets'), icon: 'tools', href: to(qCustom && !qCustom.preset ? `/settings/pick-rules/${qCustom.id}` : '/settings/pick-rules') }
	]);

	async function setRules(id: number) {
		const o = owned;
		if (!o || id === o.pick_rules_id) return;
		own.busyAction = 'rules';
		try {
			const r = await api.put<{ title: TitleView }>(`/titles/${o.id}`, { pick_rules_id: id });
			own.owned = r.title;
		} catch (e) {
			toasts.push(t('discover.titleLibrary.couldntChangePickRules'), 'fail', { body: message(e) });
		} finally {
			own.busyAction = '';
		}
	}

	// Settings rows that save on the spot: folder (after a short check, files move), and for shows which seasons to keep, new seasons and episode order.
	async function putTitle(body: Record<string, unknown>, busy: string, done?: string) {
		const o = owned;
		if (!o) return;
		own.busyAction = busy;
		try {
			const r = await api.put<{ title: TitleView; rename_suggested?: boolean }>(`/titles/${o.id}`, body);
			own.owned = r.title;
			if (done) toasts.push(done, 'ok');
			if ('episode_group_id' in body) afterGroupChange(o.id, r.rename_suggested === true);
			if ('details_source' in body) afterSourceChange(o.id);
		} catch (e) {
			toasts.push(t('discover.titleLibrary.couldntSave'), 'fail', { body: message(e) });
		} finally {
			own.busyAction = '';
		}
	}

	// The icons of a season row (one menu on a phone): look for what is missing, choose a release, the season's tools.
	function seasonActions(o: TitleView, se: SeasonSummary): RowAction[] {
		const name = se.number === 0 ? t('discover.titleLibrary.specials') : t('discover.titleLibrary.seasonN', { n: se.number });
		return [
			{ key: 'search', icon: 'search', title: t('discover.titleLibrary.getTheMissingEpisodes'), label: t('discover.titleLibrary.getTheMissingEpisodes2', { number: se.number }), disabled: !anyMissing(se, !!o.keep_up_to_date) || busyAction === `s${se.number}`, onclick: () => epSearch({ season: se.number }, `s${se.number}`, t('discover.titleOwned.searchingFor', { name: o.name }), { body: t('discover.titleLibrary.seasonN', { n: se.number }), season: se.number }) },
			{ key: 'pick', icon: 'grid', title: t('discover.titleLibrary.chooseAReleaseFor'), label: t('discover.titleLibrary.chooseAReleaseFor2', { number: se.number }), onclick: () => own.openPick({ label: [name, verLabel].filter(Boolean).join(' · '), query: `season=${se.number}${ver ? `&version_id=${ver}` : ''}`, body: versionScope({ season: se.number }, ver) }) },
			{ key: 'tools', icon: 'more', title: t('discover.titleLibrary.seasonTools'), label: t('discover.titleLibrary.seasonTools2', { number: se.number }), onclick: () => openTools(o.id, se.number) }
		];
	}

	const kindFolders = $derived(folders.filter((f) => f.kind === owned?.kind));
	const curFolder = $derived(folders.find((f) => f.id === owned?.library_folder_id));
	let moveTo = $state<LibraryFolder | null>(null);

	async function moveFolder() {
		const o = owned, f = moveTo;
		if (!o || !f) return;
		own.busyAction = 'move';
		try {
			const r = await api.post<{ job_id: number }>(`/titles/${o.id}/move`, { library_folder_id: f.id, apply: true });
			toasts.push(t('discover.titleLibrary.movingFilesTo', { label: f.label }), 'info');
			moveTo = null;
			// Wait for the move itself, so a failure is shown and the page shows the new folder.
			const end = await followJob((id) => api.get<JobView>(`/jobs/${id}`), r.job_id, () => {});
			void own.loadOwned(o.id, true);
			if (end.State !== 'done') throw new Error(end.Error?.message || t('discover.titleLibrary.couldntMoveFiles'));
		} catch (e) {
			toasts.push(t('discover.titleLibrary.couldntMoveFiles'), 'fail', { body: message(e) });
		} finally {
			own.busyAction = '';
		}
	}

	const folderName = (f: LibraryFolder) => (kindFolders.filter((x) => x.label === f.label).length > 1 ? pathEnd(f.path) : f.label);

	const folderMenu = $derived<MenuItem[]>(kindFolders.map((f) => ({ label: folderName(f), checked: f.id === owned?.library_folder_id, onselect: () => { if (f.id !== owned?.library_folder_id) moveTo = f; } })));

	// One choice sets every season and new seasons together; a mix made season by season reads Custom.
	const realSeasons = $derived((owned?.show?.seasons ?? []).filter((x) => x.number > 0));

	const latestSeason = $derived(Math.max(0, ...realSeasons.map((x) => x.number)));

	const seasonPick = $derived(deriveSeasonPick(owned?.show?.seasons ?? [], owned?.show?.new_seasons, owned?.show?.season_choice));

	const seasonPickWords = $derived<Record<SeasonPick | 'custom', string>>({ all: t('discover.titleLibrary.pickAll'), future: t('shows.seasonChoice.future'), latest: t('discover.titleLibrary.pickLatest'), none: t('discover.titleLibrary.pickNone'), custom: t('discover.titleLibrary.pickCustom') });

	async function setSeasons(pick: SeasonPick) {
		const o = owned;
		if (!o) return;
		own.busyAction = 'seasons';
		try {
			if (pick === 'future') {
				await api.put(`/titles/${o.id}`, { season_choice: 'future' });
			} else {
				for (const x of realSeasons) {
					const want = pick === 'all' || (pick === 'latest' && x.number === latestSeason);
					if (want !== x.keep_up_to_date) await api.put(`/titles/${o.id}/seasons/${x.number}`, { keep_up_to_date: want });
				}
				const newSeasons = pick === 'none' ? 'none' : 'all';
				const patch: Record<string, string> = {};
				if (o.show?.new_seasons !== newSeasons) patch.new_seasons = newSeasons;
				if (o.show?.season_choice !== pick) patch.season_choice = pick;
				if (Object.keys(patch).length) await api.put(`/titles/${o.id}`, patch);
			}
			sl.eps = {};
			sl.open.clear();
			await own.loadOwned(o.id);
		} catch (e) {
			toasts.push(t('discover.titleLibrary.couldntSaveSeasons'), 'fail', { body: message(e) });
		} finally {
			own.busyAction = '';
		}
	}

	const seasonMenu = $derived<MenuItem[]>(([['all', t('discover.titleLibrary.allSeasons')], ['future', t('shows.seasonChoice.future')], ['latest', t('discover.titleLibrary.latestSeason')], ['none', t('discover.titleLibrary.pickNone')]] as [SeasonPick, string][]).map(([v, l]) => ({ label: l, checked: seasonPick === v, onselect: () => void setSeasons(v) })));

	const orders = $derived<[string, string][]>([['aired', t('discover.titleLibrary.orderAired')], ['daily', t('discover.titleLibrary.orderDaily')], ['absolute', t('discover.titleLibrary.orderAbsolute')]]);

	const chosenGroup = $derived(owned?.show?.episode_group ?? null);
	const eo = new EpisodeOrder(() => ({ id: owned?.id, show: !!owned?.show, manage, order: owned?.show?.episode_order ?? 'aired', chosen: chosenGroup, orders }), (body) => void putTitle(body, 'order'));

	// A new order renumbers the seasons, so loaded episodes are dropped; the rename preview is offered, never run.
	function afterGroupChange(id: number, rename: boolean) {
		sl.eps = {};
		eo.reload();
		for (const n of sl.open) void sl.load(id, n);
		if (rename) toasts.push(t('discover.titleLibrary.orderChanged'), 'ok', { body: t('discover.titleLibrary.orderChangedBody'), action: { label: t('discover.titleLibrary.previewRename'), run: () => (own.renameOpen = true) } });
	}

	// Another source brings its own episodes, names and episode orders; files may now be named differently.
	function afterSourceChange(id: number) {
		sl.eps = {};
		eo.reload(true);
		for (const n of sl.open) void sl.load(id, n);
		sourceChanges++;
	}

	// An active download can be marked failed from the Library tab.
	let failing = $state(0);

	async function markFailed(downloadID: number) {
		if (!(await ask(t('discover.titleLibrary.confirmMarkFailed'), { yes: t('ui.ask.markFailed') }))) return;
		failing = downloadID;
		try {
			await api.post(`/downloads/${downloadID}/mark-failed`);
			toasts.push(t('discover.titleLibrary.markedFailed'), 'ok', { body: t('discover.titleLibrary.searchingNextRelease') });
			if (owned) await own.loadOwned(owned.id);
		} catch (e) {
			toasts.push(t('discover.titleLibrary.couldntMarkFailed'), 'fail', { body: message(e) });
		} finally {
			failing = 0;
		}
	}

	const lengthOff = $derived(owned && !owned.show ? (owned.slots ?? []).find((x) => x.length_off)?.length_off : undefined); // a movie file far from its runtime (#1968), in the server's words
	const activeDownloads = $derived((owned?.slots ?? []).filter((x) => x.download?.active));

	// One status card, the files as cards, recent activity, then settings with delete last.
	const libHead = $derived.by(() => {
		const o = owned;
		if (!o) return null;
		const k = ownState.kind;
		const pct = !o.show && ownDownload?.download ? Math.round(Math.min(Math.max(ownDownload.download.progress, 0), 1) * 100) : null;
		// Hands-off: nothing comes into the Library; a finished download stays in the Downloader.
		const handsOff = session.s.handsOff || standInFolder(o.folder_path), leftThere = !o.show && !ownFiles.length && (o.slots ?? []).some(leftInDownloader);
		const sub =
			leftThere ? t('discover.titleLibrary.leftInDownloader')
			: k === 'downloading' && handsOff ? t('discover.titleLibrary.onItsWayDownloader')
			: (k === 'have' && o.show) || ownState.gone || (k === 'missing' && o.show?.file_missing && !o.show.missing) ? ''
			: k === 'have' ? ownBadges.join(' · ')
			: k === 'downloading' ? t('discover.titleLibrary.onItsWay')
			: k === 'failed' ? (ownState.reason ?? t('discover.titleLibrary.lastTryFailed'))
			: ownState.reason ? ownState.reason
			: o.keep_up_to_date ? t('discover.titleLibrary.downloadsWhenGood') : t('discover.titleLibrary.notKeptNothing');
		const action = !manage ? null : k === 'failed' ? { label: t('discover.titleLibrary.tryAgain'), icon: 'refresh' as const } : ownState.gone && !ownState.guarded ? { label: t('discover.titleLibrary.lookForItNow'), icon: 'search' as const } : null;
		return { kind: k, title: k === 'have' ? (o.show || leftThere ? ownState.label : t('discover.titleLibrary.inYourLibrary')) : ownState.label, sub, pct, action };
	});

	// Folder (none for the stand-in folder of a hands-off title), size, quality, keep, status, network and language.
	// The pick rules show in the Versions row; the card keeps them only when there is no Versions section.
	const libFacts = $derived(owned ? titleFacts(owned, qSet).filter((f) => f.k !== 'rules' || !manage || !owned.versions?.length) : []);

	const libFiles = $derived((owned?.kind === 'show' ? ownFiles : (owned?.slots ?? [])).map((x) => {
		const f = x.file as Record<string, any>;
		const m = (f?.MediaInfo ?? {}) as Record<string, any>;
		const name = String(f?.RelativePath ?? '').split(/[\\/]/).pop() ?? '';
		return { res: String(m.resolution ?? (f?.Quality?.resolution ? `${f.Quality.resolution}p` : (readTags({ read: { source: f?.Quality?.source } })[0] ?? ''))), addedOn: addedOn(f?.AddedAt), id: x.id, save: fileHere(x) ? saveHref(owned?.id, f?.ID) : '', versionId: x.version_id, has: !!x.file, gone: fileGone(x), left: leftInDownloader(x), state: x.state_label, label: x.version && x.version !== 'Main' ? x.version : t('discover.titleLibrary.mainCopy'), badges: copyBadges(qualityBadges([f]), m.edition ? String(m.edition) : '', f?.Protected ? t('mediafiles.copy.protectedBadge') : ''), details: fileDetails(f).join(' · '), size: f?.Size ? bytes(f.Size) : '', name, added: f?.AddedAt ? ago(f.AddedAt) : '', audio: langs(m.audio_languages), subs: subtitleChips(m) };
	}));

	let subsOpen = $state(false);
	// Subtitles work like Quality: Default (the default languages), Off, or the title's own languages under Custom, whose menu also opens the full window and starts a search.
	let subsData = $state<TitleSubtitles | null>(null);

	async function loadSubs(id: number) {
		try {
			subsData = await api.get<TitleSubtitles>(`/titles/${id}/subtitles`);
		} catch {
			subsData = null;
		}
	}

	$effect(() => {
		const id = owned?.id;
		if (id && manage && ownTab === 'settings' && !subsOpen) void loadSubs(id);
	});

	const subsOwn = $derived(subsData?.wishes.find((w) => !w.item_id && !w.version_id));

	const subsMode = $derived<'default' | 'off' | 'custom'>(!subsOwn ? 'default' : subsOwn.languages.length ? 'custom' : 'off');

	const subsHint = $derived.by(() => {
		if (subsMode === 'off') return t('discover.titleLibrary.noSubtitles');
		if (subsMode === 'custom') return subsCodes(subsOwn?.languages ?? []);
		const d = subsData?.files[0]?.wish?.languages ?? [];
		return d.length ? t('discover.titleLibrary.defaultCodes', { codes: subsCodes(d) }) : t('discover.titleLibrary.defaultNone');
	});

	async function setSubs(mode: 'default' | 'off') {
		const o = owned;
		if (!o || mode === subsMode) return;
		own.busyAction = 'subs';
		try {
			await api.put(`/titles/${o.id}/subtitle-wish`, mode === 'default' ? { inherit: true } : { languages: [] });
			await loadSubs(o.id);
		} catch (e) {
			toasts.push(t('discover.titleLibrary.couldntSaveSubtitles'), 'fail', { body: message(e) });
		} finally {
			own.busyAction = '';
		}
	}

	async function searchSubs() {
		const o = owned;
		if (!o) return;
		try {
			const r = await api.post<{ queued: number }>('/subtitles/search', { title_id: o.id });
			toasts.push(r.queued ? t('discover.titleLibrary.searchingSubtitles') : t('discover.titleLibrary.noFileToSearch'), r.queued ? 'info' : 'ok');
		} catch (e) {
			toasts.push(t('discover.titleLibrary.couldntSearchSubtitles'), 'fail', { body: message(e) });
		}
	}

	const subsMenu = $derived<MenuItem[]>([
		{ label: t('discover.titleLibrary.chooseLanguages'), icon: 'tools', onselect: () => (subsOpen = true) },
		{ label: t('discover.titleLibrary.lookForSubtitles'), icon: 'search', onselect: () => void searchSubs() },
		...(owned?.kind !== 'show' ? [{ label: t('discover.titleLibrary.subtitleFiles'), icon: 'copy' as const, onselect: () => (subsOpen = true) }] : [])
	]);

	// The Rename row says up front how many files would get a new name, from the same read the preview uses.
	let renameCount = $state<number | null>(null);
	let sourceChanges = $state(0);

	$effect(() => {
		const id = owned?.id, files = owned?.slots?.length ?? 0;
		if (!id || !manage || ownTab !== 'settings' || own.renameOpen) return;
		void files;
		void sourceChanges;
		void api.get<{ steps: RenameStep[] }>(`/titles/${id}/rename`).then((r) => (renameCount = splitSteps(r.steps).change.length), () => (renameCount = null));
	});
</script>

{#if ownTab !== 'overview'}
	<section class="own-pane" data-testid="own-pane">
	{#if owned && libHead}
		{@const o = owned}
		<div class="pane" data-testid="lib-pane" hidden={ownTab !== 'library'}>
			<StatusCard kind={libHead.kind} title={libHead.title} sub={libHead.sub} pct={libHead.pct} facts={libFacts} warn={lengthOff ? serverWords(lengthOff) : undefined}>
				{#snippet actions()}
					{#if libHead.action}<PillButton primary icon={libHead.action.icon} disabled={busyAction === 'search'} onclick={() => own.ownRun('search')}>{libHead.action.label}</PillButton>{/if}
					{#if manage}<PillButton icon="grid" onclick={() => own.openPick(null)}>{t('discover.titleLibrary.chooseARelease')}</PillButton>{/if}
				{/snippet}
			</StatusCard>

			{#if o.show}
				<div class="sect-head">
					<h3 class="section-head">{t('discover.titleLibrary.seasons')}</h3>
					{#if o.show.episode_group?.name}<span class="order-chip" data-testid="order-chip">{o.show.episode_group.name}</span>{/if}
					<FilterChips options={below || belowOnly ? [{ value: 'all', label: t('discover.titleLibrary.all') }, { value: 'below', label: `${t('shows.list.belowGoodEnough')} · ${below}`, testid: 'below-filter' }] : []} value={belowOnly ? 'below' : 'all'} label={t('discover.titleLibrary.seasons')} onchange={(v) => (belowOnly = v === 'below')}>
						{#snippet end()}
							{#if getAllMissingShown(manage, !!o.keep_up_to_date, o.show?.seasons ?? [])}<PillButton small icon="search" disabled={busyAction === 'all'} onclick={() => epSearch({}, 'all', t('discover.titleLibrary.searchingMissing'))}>{t('discover.titleLibrary.getAllMissing')}</PillButton>{/if}
							<PillButton small onclick={() => toggleAll(o)}>{sl.open.size ? t('discover.titleLibrary.collapseAll') : t('discover.titleLibrary.expandAll')}</PillButton>
						{/snippet}
					</FilterChips>
				</div>
				{#if manage && (showOffHint(!!o.keep_up_to_date, o.show.seasons) || (!o.keep_up_to_date && o.show.in_library < o.show.episodes - (o.show.not_out_yet ?? 0)))}<p class="off-hint" role="note" data-testid="show-off-hint"><Icon name="info" size={15} />{t('discover.titleLibrary.turnShowOnHint')}</p>{/if}
				{#if ver}<div class="vers"><ChoiceBar arrows fit testid="version-switch" label={t('discover.titleLibrary.versions')} options={o.versions.map((v) => ({ value: v.id, label: v.label }))} value={ver} onpick={(id) => (verPick = id)} /></div>{/if}
				<div class="season-rows">
					{#each [...o.show.seasons].sort((x, y) => y.number - x.number).map((x) => seasonOf(x, ver)) as se (se.number)}
						{@const isOpen = sl.open.has(se.number)}
						{@const full = se.episodes > 0 && se.in_library >= se.episodes}
						<LibraryRow testid="season" name={se.number === 0 ? t('discover.titleLibrary.specials') : t('discover.titleLibrary.seasonN', { n: se.number })} open={isOpen} ontoggle={() => sl.toggle(o.id, se.number)} count={`${se.in_library} / ${se.episodes}`} countTone={full ? 'full' : se.in_library > 0 ? 'part' : !se.in_library && se.missing > 0 && se.aired > 0 ? 'none' : ''} pct={se.episodes ? Math.round((100 * se.in_library) / se.episodes) : null} actions={manage ? seasonActions(o, se) : []} actionsLabel={t('discover.titleLibrary.seasonTools2', { number: se.number })}>
							{#snippet lead()}
								{#if manage}<KeepTick look={seasonLook(se)} label={t('discover.titleLibrary.keepSeasonUpTo', { number: se.number })} title={seasonLook(se) === 'on' ? t('discover.titleLibrary.keptUpToDate') : seasonLook(se) === 'part' ? t('mediafiles.keep.part') : t('discover.titleLibrary.notKeptUpToDate')} disabled={busyAction === `k${se.number}`} onclick={() => keepSeason(o.id, se.number, seasonLook(se) !== 'on')} />{/if}
							{/snippet}
							{#snippet notes()}
								{#if se.downloading}<span class="note dl">{t('discover.titleLibrary.downloading', { downloading: se.downloading })}</span>{/if}
								{#if se.file_missing}<span class="note fail gone">{t('mediafiles.state.missingFile')}: {se.file_missing}</span>{/if}
								{#if se.failed}<span class="note fail">{t('discover.titleLibrary.failed', { failed: se.failed })}</span>{/if}
								{#if se.next_air_date}<span class="note">{t('discover.titleLibrary.next', { v: airWords(se.next_air_day, se.next_air_date) })}</span>{/if}
							{/snippet}
							<div class="epr-list">
									{#if sl.failed.has(se.number) && !sl.eps[se.number]}<p class="form-error" role="alert">{t('discover.titleLibrary.couldnTLoadThis')} <button type="button" class="link-btn" onclick={() => sl.load(o.id, se.number)}>{t('discover.titleLibrary.retry')}</button></p>{/if}
									{#each versionRows(splitOutside(sl.eps[se.number] ?? []).inside, ver, belowOnly) as e (e.id)}
										{@const st = e.slots[0]}
										{@const pts = manage ? pointsOf(e) : null}
										{@const gone = fileGone(st)}
										{@const tone = gone ? 'missing' : epTone(st?.state ?? '', fileHere(st))}
										{@const aired = !e.air_date || Date.parse(e.air_date) <= Date.now() || !!st?.file}
										<!-- The row is not a button itself, since it holds buttons: the title button opens the episode and stretches over the row. -->
										<div class="epr {tone}" class:future={!aired}>
											{#if manage}<KeepTick small look={e.keep_up_to_date !== false ? 'on' : 'off'} label={t('discover.titleLibrary.keepEpisodeUpTo', { episode: e.episode })} title={e.keep_up_to_date !== false ? t('discover.titleLibrary.keptUpToDate') : t('discover.titleLibrary.notKeptUpToDate')} onclick={(ev) => { ev.stopPropagation(); void keepEpisode(e, se.number); }} />{/if}
											<span class="epr-still">{#if e.still}<img src={e.still.replace('/w780/', '/w300/')} alt="" loading="lazy" decoding="async" />{/if}<span class="epr-n">{e.episode}</span></span>
											<button type="button" class="epr-text" aria-label={t('discover.titleLibrary.episodeNamed', { episode: e.episode, name: e.name ?? '' })} onclick={() => { epPicked = rawEp(e); epOpen = true; }}>
												<b>{e.name ?? t('discover.titleLibrary.episodeN', { episode: e.episode })}{#if e.episode === finaleEpisode(se.number, sl.eps[se.number] ?? [])}<span class="epr-tag">{t('discover.titleLibrary.finale')}</span>{/if}</b>
												<small>{[airWords(e.air_day, e.air_date), e.runtime_minutes ? t('discover.titleLibrary.runtimeMin', { n: e.runtime_minutes }) : '', epFile(e)].filter(Boolean).join(' · ')}{#if pts?.text}<span class="epr-ptm" title={pts.label}> · {t('shows.list.points')} {pts.text}</span>{/if}</small>
												{#if manage && chosenWhy(st)}<small class="epr-why" data-testid="episode-chosen-why">{serverWords(chosenWhy(st))}</small>{/if}
											</button>
											{#if pts}<span class="epr-pts" data-testid="episode-points" title={pts.label}>{#if pts.text}<small>{t('shows.list.points')}</small>{pts.text}{/if}</span>{/if}
											<StatusLabel tone={aired ? tone : 'future'}>{gone ? t('mediafiles.state.missingFile') : aired ? epQuality(e) || (st?.state === 'not_out_yet' ? t('discover.titleLibrary.waitingAfterAir') : '') || serverWords(st?.state_label) || t('discover.titleLibrary.missing') : t('discover.titleLibrary.notOutYet')}</StatusLabel>
											{#if manage && st}
												<span class="epr-acts">
													<RowIcon icon="search" title={t('discover.titleLibrary.lookForItNow')} label={t('discover.titleLibrary.lookForEpisode', { episode: e.episode })} disabled={tone === 'downloading' || busyAction === `e${e.id}`} onclick={(ev) => { ev.stopPropagation(); void epSearch({ slot_id: st.id }, `e${e.id}`, t('discover.titleOwned.searchingFor', { name: o.name }), { body: episodeWords(se.number, e.episode, e.name), season: se.number }); }} />
													<RowIcon icon="grid" title={t('discover.titleLibrary.chooseAReleaseFor3')} label={t('discover.titleLibrary.chooseAReleaseFor4', { episode: e.episode })} onclick={(ev) => { ev.stopPropagation(); own.openPick({ label: [`S${se.number} E${e.episode}`, verLabel].filter(Boolean).join(' · '), query: ver ? `slot_id=${st.id}` : `item_id=${e.id}`, body: { slot_id: st.id } }); }} />
												</span>
											{/if}
										</div>
									{:else}
										{#each [0, 1, 2] as i (i)}<div class="epr skel"></div>{/each}
									{/each}
							</div>
						</LibraryRow>
					{/each}
					{#if eo.outside?.length}
						<LibraryRow testid="outside-order" name={t('discover.titleLibrary.notInThisOrder')} open={eo.outsideOpen} ontoggle={() => (eo.outsideOpen = !eo.outsideOpen)} count={String(eo.outside.length)}>
							{#snippet notes()}<span class="note">{t('discover.titleLibrary.notInThisOrderHint')}</span>{/snippet}
							<div class="epr-list">
								{#each eo.outside.map((x) => onlyVersion(x, ver)) as e (e.id)}
									{@const gone = fileGone(e.slots[0])}
									{@const tone = gone ? 'missing' : epTone(e.slots[0]?.state ?? '')}
										<div class="epr {tone}"><span class="epr-still">{#if e.still}<img src={e.still.replace('/w780/', '/w300/')} alt="" loading="lazy" decoding="async" />{/if}<span class="epr-n">{e.episode}</span></span><button type="button" class="epr-text" aria-label={t('discover.titleLibrary.episodeNamed', { episode: e.episode, name: e.name ?? '' })} onclick={() => { epPicked = rawEp(e); epOpen = true; }}><b>{e.name ?? t('discover.titleLibrary.episodeN', { episode: e.episode })}</b><small>{[t('discover.titleLibrary.seasonN', { n: e.season ?? 0 }), epFile(e)].filter(Boolean).join(' · ')}</small></button><StatusLabel {tone}>{gone ? t('mediafiles.state.missingFile') : epQuality(e) || serverWords(e.slots[0]?.state_label) || t('discover.titleLibrary.missing')}</StatusLabel></div>
								{/each}
							</div>
						</LibraryRow>
					{/if}
				</div>
			{:else if libFiles.some((f) => f.has)}
				<div class="sect-head">
					<h3 class="section-head">{libFiles.length > 1 ? t('discover.titleLibrary.files') : t('discover.titleLibrary.file')}</h3>
				</div>
				<div class="vfiles">
					{#each libFiles as f (f.id)}
						<article class="vfile" data-testid="version-card">
							{#if libFiles.length > 1 || f.badges.length || f.gone}<p class="vfile-top">{#if libFiles.length > 1}<b>{f.label}</b>{/if}{#if f.gone}<span class="vbadge">{t('mediafiles.state.missingFile')}</span>{/if}{#each f.badges as b (b)}<span class="vbadge">{b}</span>{/each}</p>{/if}
							{#if f.has}
								<div class="vtiles"><div><span>{t('discover.titleLibrary.quality')}</span><b>{f.res || '—'}</b></div><div><span>{t('discover.titleLibrary.size')}</span><b>{f.size || '—'}</b></div><div><span>{t('discover.titleLibrary.added')}</span><b>{f.addedOn || '—'}</b></div></div>
								{#if f.details}<p class="vfile-meta" data-testid="file-details">{f.details}</p>{/if}
							{:else}<p class="vfile-meta">{f.left ? t('discover.titleLibrary.leftInDownloaderShort') : t('discover.titleLibrary.noFileYet', { state: f.state })}</p>{/if}
							{#if manage && f.has && o.kind !== 'show'}<FilePoints titleId={o.id} slotId={f.id} />{/if}
							{#if f.audio.length || f.subs.length}
								<p class="vlangs">{#if f.audio.length}<span class="muted">{t('discover.titleLibrary.audio')}</span>{#each f.audio as l (l)}<span class="vlang">{l}</span>{/each}{/if}{#if f.subs.length}<span class="muted">{t('discover.titleLibrary.subtitles')}</span><SubtitleChips chips={f.subs} />{/if}</p>
							{/if}
							{#if f.name}<p class="vfile-name" title={f.name}><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 3h8l4 4v14H6z"/><path d="M14 3v4h4"/></svg><span>{f.name}</span></p>{/if}{#if f.save}<p class="vacts"><PillButton small icon="download" href={f.save} download onclick={saveClick} data-testid="save-to-device">{t('discover.titleLibrary.saveToDevice')}</PillButton></p>{/if}
						</article>
					{:else}
						<p class="muted">{t('discover.titleLibrary.noFileYet2')}</p>
					{/each}
				</div>
			{/if}
			{#if manage}<TitleHeldCopies titleId={o.id} />{/if}
			{#if manage}
				<!-- Active downloads and Versions (subtitles open from Settings). -->
				<div class="tools" data-testid="lib-tools">
					{#if activeDownloads.length}
						<TitleSection id="h-downloads" title={t('discover.titleLibrary.downloading2')}>
							<ul class="tp-list">
								{#each activeDownloads as x (x.id)}
									{@const dl = x.download!}
									<li class="tp-row" data-testid="download">
										<div class="tp-row-main"><b>{x.version && o.slots.length > 1 ? `${x.version}: ` : ''}{dl.label}</b><span class="xs muted">{dl.text}</span></div>
										<div class="tp-row-end"><span class="chip {downloadTone(dl.state)}">{Math.floor(Math.min(Math.max(dl.progress, 0), 1) * 100)}%</span><PillButton small disabled={failing === dl.id} onclick={() => markFailed(dl.id)}>{t('discover.titleLibrary.markFailed')}</PillButton></div>
									</li>
								{/each}
							</ul>
						</TitleSection>
					{/if}
					{#if o.kind === 'show'}<ShowVersions bind:this={own.showVersions} title={o} staff onchange={() => own.loadOwned(o.id, true)} />
					{:else}<MovieVersions bind:this={own.movieVersions} list={o.versions.length > 1 || libFiles.some((f) => f.has)} title={o} onchange={() => own.loadOwned(o.id)} />{/if}
				</div>
			{/if}
		</div>
		{#if manage}
			<div class="pane" data-testid="history-pane" hidden={ownTab !== 'history'}><HistoryTimeline events={ownedEvents} title={o} /></div>
			<div class="pane settings" data-testid="settings-pane" hidden={ownTab !== 'settings'}>
				<SettingsGroup title={t('ui.settingsGroups.downloads')}>
					<SettingRow label={t('discover.titleLibrary.keepUpToDate')} tip={t('discover.titleLibrary.newAndBetterCopies')}><KeepSwitch t={o} busy={busyAction === 'keep'} reload={() => own.loadOwned(o.id)} guardTab={own.guardTab} toggle={() => own.ownRun('keep')} /></SettingRow>
					{#if (!o.gate_open || !o.keep_up_to_date) && o.gate_reason}
						<SettingRow label={t('discover.titleLibrary.notLookingYet')} tip={o.gate_reason} tipWrap tipTestid="gate-reason">
							{#if o.gate_opens_at && !o.gate_open}<span class="val">{date(o.gate_opens_at)}</span>{/if}
						</SettingRow>
					{/if}
					<SettingRow label={t('discover.titleLibrary.quality')} tip={qHint || undefined} tipWrap={!!qSet?.steps_edited} stack testid="quality-row">
						<ChoiceBar label={t('discover.titleLibrary.quality')} options={qPresets.map((r) => ({ value: r.id, label: r.name }))} value={o.pick_rules_id} disabled={busyAction === 'rules'} onpick={setRules} moreOn={!!qCustom}>
							{#snippet more()}
								<Menu label={qCustom ? t('discover.titleLibrary.qualityOtherSets', { name: qCustom.name }) : t('discover.titleLibrary.customQualitySets')} variant="button" width={230} items={qMenu}>
									{#snippet trigger()}<i title={qCustom?.name}>{qCustom?.name ?? t('discover.titleLibrary.pickCustom')}</i><Icon name="chevronDown" size={13} />{/snippet}
								</Menu>
							{/snippet}
						</ChoiceBar>
					</SettingRow>
					{#if o.show}
						<SettingRow label={t('discover.titleLibrary.seasons')} testid="seasons-row"><SettingPick label={t('discover.titleLibrary.seasons')} text={busyAction === 'seasons' ? t('discover.titleLibrary.saving') : seasonPickWords[seasonPick]} items={seasonMenu} width={220} /></SettingRow>
						<SettingRow label={t('discover.titleLibrary.episodeOrder')} tip={eo.hint || undefined} tipWrap><SettingPick label={t('discover.titleLibrary.episodeOrder')} text={busyAction === 'order' ? t('discover.titleLibrary.saving') : orderLabel(chosenGroup, orders.find(([v]) => v === o.show?.episode_order)?.[1] ?? t('discover.titleLibrary.orderAired'), t('discover.titleLibrary.orderUnavailable'))} items={eo.menu} width={eo.groupList?.groups.length ? 300 : 200} /></SettingRow>
						<SeasonPacksRow value={o.show?.pack_window ?? 0} busy={busyAction === 'pack'} onpick={(n) => void putTitle({ pack_window: n }, 'pack')} />
					{/if}
					<SettingRow label={t('discover.titleLibrary.subtitles')} tip={subsData ? subsHint : ' '} stack testid="subtitles-row">
						<ChoiceBar label={t('discover.titleLibrary.subtitles')} options={[{ value: 'default', label: t('discover.titleLibrary.default') }, { value: 'off', label: t('discover.titleLibrary.off') }]} value={subsMode === 'custom' ? null : subsMode} disabled={busyAction === 'subs'} onpick={(m) => void setSubs(m)} moreOn={subsMode === 'custom'}>
							{#snippet more()}
								<Menu label={t('discover.titleLibrary.subtitleOptions')} variant="button" width={230} items={subsMenu}>{#snippet trigger()}<i title={subsMode === 'custom' ? subsCodes(subsOwn?.languages ?? []) : undefined}>{subsMode === 'custom' ? subsCodes(subsOwn?.languages ?? []) : t('discover.titleLibrary.pickCustom')}</i><Icon name="chevronDown" size={13} />{/snippet}</Menu>
							{/snippet}
						</ChoiceBar>
					</SettingRow>
				</SettingsGroup>
				<SettingsGroup title={t('ui.settingsGroups.naming')}>
					<!-- Only when there is another folder of this kind to move to. -->
					{#if kindFolders.length > 1}
						<SettingRow label={t('discover.titleLibrary.folder')} title={o.folder_path ?? ''} testid="folder-row"><SettingPick label={t('discover.titleLibrary.folder')} text={curFolder ? folderName(curFolder) : t('discover.titleLibrary.folderWord')} items={folderMenu} width={340} /></SettingRow>
					{/if}
					{#if o.kind === 'movie' || o.kind === 'show'}<OwnTitleRow title={o} busy={busyAction === 'name'} onsave={(n) => putTitle({ custom_name: n }, 'name')} /><SearchWordsRow title={o} busy={busyAction === 'words'} onsave={(w) => putTitle({ search_words: w }, 'words')} />{/if}
					{#if o.show}<SeasonFoldersRow show={o.show} folder={pathEnd(o.versions.find((v) => v.main)?.folder_path ?? '') || o.name} busy={busyAction === 'folders'} onpick={(v) => void putTitle({ season_folders: v }, 'folders')} />{/if}
					<TitleLeftovers {own} />
					{#if renameCount}
						<SettingRow label={t('discover.titleLibrary.renameFiles')} tip={renameCount === 1 ? t('discover.titleLibrary.renameOne') : t('discover.titleLibrary.renameOther', { n: renameCount })} onclick={() => (own.renameOpen = true)} testid="rename-row"><Icon name="chevronRight" size={16} /></SettingRow>
					{/if}
				</SettingsGroup>
				<SettingsGroup title={t('ui.settingsGroups.metadata')}>
					{#if o.show}<DetailsSourceRow value={o.show.details_source} busy={busyAction === 'source'} onpick={(v) => void putTitle({ details_source: v }, 'source')} />{/if}
					<SettingRow label={t('discover.titleLibrary.tags')} testid="tags-row"><TitleTags title={o} onchange={(x) => (own.owned = x)} /></SettingRow>
				</SettingsGroup>
				<SettingsGroup danger>
					<SettingRow danger label={o.kind === 'show' ? t('discover.titleLibrary.deleteShow') : t('discover.titleLibrary.deleteMovie')} onclick={() => (own.deleteOpen = true)}><Icon name="trash" size={16} /></SettingRow>
				</SettingsGroup>
			</div>
		{/if}
	{/if}
	</section>
{/if}

{#if owned && manage}
	{@const o = owned}
		<Sheet bind:open={subsOpen} title={t('discover.titleLibrary.subtitles')} description={o.name} size="lg">
			{#if subsOpen}<SubtitlePanel titleId={o.id} movie={o.kind !== 'show'} files={o.kind !== 'show'} bare />{/if}
		</Sheet>
		<Sheet open={!!moveTo} onclose={() => (moveTo = null)} title={t('discover.titleLibrary.moveTo', { folder: moveTo ? folderName(moveTo) : '' })} description={t('discover.titleLibrary.itsFilesMoveTo')} size="sm">
			<p class="move-path">{moveTo?.path}</p>
			<div class="move-actions">
				<PillButton onclick={() => (moveTo = null)}>{t('discover.titleLibrary.cancel')}</PillButton>
				<PillButton primary disabled={busyAction === 'move'} onclick={moveFolder}>{t('discover.titleLibrary.moveFiles')}</PillButton>
			</div>
		</Sheet>
		{#if o.show}<SeasonToolsSheet bind:open={toolsOpen} bind:mode={toolsMode} titleId={o.id} season={toolsSeason} episodes={sl.eps[toolsSeason] ?? []} packWindow={o.show.pack_window ?? 0} names={manage && !o.show.episode_group ? (o.show.seasons?.find((s) => s.number === toolsSeason)?.other_names ?? []) : undefined} onnames={() => own.loadOwned(o.id)} onchange={() => sl.load(o.id, toolsSeason)} ondelete={() => { toolsOpen = false; showDeleter?.open({ season: toolsSeason, label: toolsSeason === 0 ? t('discover.titleLibrary.specials') : t('discover.titleLibrary.seasonN', { n: toolsSeason }) }); }} />{/if}
		{#if o.show}<EpisodeSheet bind:open={epOpen} ep={epPicked && onlyVersion(epPicked, ver)} version={verLabel} titleId={o.id} tmdb={o.ids?.tmdb} {manage} show={o} ondelete={() => { const e = epPicked; if (!e) return; epOpen = false; showDeleter?.open({ episodeIds: [e.id], label: `S${String(e.season ?? 0).padStart(2, '0')}E${String(e.episode).padStart(2, '0')}` }); }} />{/if}
		<!-- One season or one episode (and its files) goes through the show's delete dialog. -->
		{#if o.show}<ShowDeleteDialog bind:this={showDeleter} titleId={o.id} name={o.name} ondone={() => { sl.eps = {}; sl.open.clear(); void own.loadOwned(o.id); }} />{/if}
{/if}

<style>
	.own-pane { display: grid; gap: 16px; padding-top: 4px; }
	.own-pane > [hidden] { display: none; }
	.pane { display: grid; align-content: start; min-width: 0; }
	.settings { gap: 28px; }
	.sect-head { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 0 12px; }
	.sect-head .section-head { flex: none; white-space: nowrap; }
	.sect-head :global(.chips) { margin-top: 16px; }
	.order-chip { display: inline-flex; align-items: center; background: var(--surface-2); color: var(--text-muted); white-space: nowrap; height: var(--pill-h); padding: var(--pill-pad); border-radius: var(--pill-r); font: var(--pill-font); }
	.off-hint { display: flex; align-items: center; gap: 8px; margin: 0 0 10px; color: var(--text-muted); font: var(--t-footnote); }
	.vers { margin-bottom: 10px; }
	.season-rows { display: grid; gap: 8px; }
	.note { color: var(--text-muted); font: 500 13px/1 var(--font-ui); white-space: nowrap; }
	.note.dl { color: var(--info-text); }
	.note.fail { color: var(--fail-text); }
	.link-btn { justify-self: start; margin-top: 6px; padding: 0; border: 0; background: none; color: var(--accent-text); font: 600 14px/1 var(--font-ui); cursor: pointer; }
	.val { flex: none; color: var(--text-muted); font: 500 14px/1.3 var(--font-ui); text-align: end; font-variant-numeric: tabular-nums; }
	/* Episodes of an open season. */
	.epr-list { display: grid; gap: 2px; margin: 0; padding: 0 6px 8px; list-style: none; }
	.epr { position: relative; display: grid; grid-template-columns: 24px 96px minmax(0, 1fr) auto auto; align-items: center; gap: 14px; padding: 6px; border-radius: var(--r-card); cursor: pointer; transition: background var(--dur-fast) var(--ease-out); content-visibility: auto; contain-intrinsic-size: auto 72px; }
	.epr:has(.epr-pts) { grid-template-columns: 24px 96px minmax(0, 1fr) auto auto auto; }
	.epr:hover, .epr:has(.epr-text:focus-visible) { background: color-mix(in srgb, var(--text) 5%, transparent); }
	.epr.future .epr-still img { filter: grayscale(.8) brightness(.55); }
	.epr.missing .epr-still img { filter: grayscale(.7) brightness(.7); }
	/* The title button covers the whole row; the row's own buttons sit above it. */
	button.epr-text { padding: 0; border: 0; background: none; color: inherit; text-align: start; font: inherit; cursor: pointer; }
	button.epr-text::after { content: ''; position: absolute; inset: 0; border-radius: inherit; }
	.epr :global(.keep), .epr-acts { position: relative; z-index: 1; }
	.epr-acts { display: flex; gap: 2px; }
	.epr.skel { height: 75px; background: var(--surface-2); animation: pulse 1.2s ease-in-out infinite alternate; }
	@keyframes pulse { to { opacity: .5; } }
	.epr-still { position: relative; display: block; aspect-ratio: 16 / 9; border-radius: var(--r-btn); overflow: hidden; background: var(--surface-2); }
	.epr-still img { width: 100%; height: 100%; object-fit: cover; display: block; }
	.epr-n { position: absolute; left: 6px; bottom: 6px; min-width: 22px; height: 22px; padding: 0 6px; display: grid; place-items: center; border-radius: var(--r-sm); background: rgb(0 0 0 / 62%); color: #fff; font: 700 12px/1 var(--font-ui); -webkit-backdrop-filter: blur(8px); backdrop-filter: blur(8px); }
	.epr-text { display: grid; gap: 4px; min-width: 0; }
	.epr-text b { font: 600 15px/1.25 var(--font-ui); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.epr-text small { color: var(--text-muted); font: 500 13px/1.2 var(--font-ui); }
	.epr-text small.epr-why { line-height: 1.35; white-space: normal; }
	.epr-pts { display: grid; justify-items: end; font: 600 13px/1.2 var(--font-ui); font-variant-numeric: tabular-nums; white-space: nowrap; }
	.epr-pts small { color: var(--text-muted); font-weight: 400; }
	.epr-ptm { display: none; }
	.epr-tag { margin-inline-start: 8px; display: inline-flex; align-items: center; background: color-mix(in srgb, var(--info) 10%, transparent); color: var(--text); text-transform: uppercase; vertical-align: middle; height: var(--tag-h); padding: var(--tag-pad); border-radius: var(--tag-r); font: var(--tag-font); }
	@media (max-width: 600px) {
		.note:not(.gone) { display: none; }
		.epr, .epr:has(.epr-pts) { grid-template-columns: 24px 84px minmax(0, 1fr) auto; }
		.epr-pts { display: none; }
		.epr-ptm { display: inline; }
		.epr :global([data-testid='status-label']) { grid-column: 3; grid-row: 2; justify-self: start; height: 22px; margin-top: -6px; }
		.epr-still { grid-row: span 2; grid-column: 2; }
		.epr-acts { grid-column: 4; grid-row: 1 / span 2; flex-direction: column; }
	}
	/* The file of a movie, one card per Version. */
	.vfiles { display: grid; grid-template-columns: repeat(auto-fit, minmax(300px, 1fr)); gap: 12px; }
	.vfile { display: grid; gap: 8px; align-content: start; padding: 18px 20px; border-radius: var(--r-panel); background: var(--surface-1); box-shadow: 0 0 0 1px var(--line); min-width: 0; content-visibility: auto; contain-intrinsic-size: auto 64px; }
	.vfile p { margin: 0; }
	.vfile-top { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; font: 700 16px/1.2 var(--font-ui); }
	.vfile-top b { margin-inline-end: 4px; font-weight: 700; }
	.vbadge, .vlang { display: inline-flex; align-items: center; border: 1px solid color-mix(in srgb, var(--text) 30%, transparent); color: var(--text-muted); height: var(--tag-h); padding: var(--tag-pad); border-radius: var(--tag-r); font: var(--tag-font); }
	.vfile-meta { color: var(--text-muted); font: 500 13px/1.4 var(--font-ui); }
	.vlangs { display: flex; flex-wrap: wrap; align-items: center; gap: 5px; font: 500 12px/1 var(--font-ui); }
	.vlangs .muted:not(:first-child) { margin-inline-start: 8px; }
	.vtiles { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 8px; }
	.vtiles > div { display: grid; gap: 2px; min-width: 0; padding: 9px 12px; border-radius: var(--r-btn); background: color-mix(in srgb, var(--text) 5%, transparent); }
	.vtiles span { color: var(--text-muted); font: 500 11.5px/1.2 var(--font-ui); }
	.vtiles b { font: 600 14px/1.3 var(--font-ui); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.vfile-name svg { flex: none; width: 15px; height: 15px; stroke: currentColor; fill: none; stroke-width: 1.8; }
	.vfile-name span { min-width: 0; overflow: hidden; text-overflow: ellipsis; }
	.vacts { display: flex; flex-wrap: wrap; gap: 8px; }
	.vfile-name { display: flex !important; align-items: center; gap: 8px; margin-top: 2px !important; padding-top: 10px; border-top: 1px solid color-mix(in srgb, var(--text) 8%, transparent); color: var(--text-muted); font: 500 12px/1.4 var(--font-mono, ui-monospace, monospace); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	/* Active downloads and Versions, below the body. */
	.tools { display: flex; flex-direction: column; gap: 28px; margin-top: 28px; min-width: 0; }
	.tools :global(.tp-h2) { font: 700 20px/1.2 var(--font-ui); letter-spacing: -.01em; margin-bottom: 12px; }
	.tools :global(.tp-vrow) { grid-template-columns: minmax(0, 1fr); gap: 8px; }
	.tools :global(.tp-vrow > li) { flex-direction: row; align-items: flex-start; justify-content: space-between; gap: 16px; padding: 14px 20px; border-radius: var(--r-panel); }
	.tools :global(.tp-vrow .tp-row-main b) { font: 600 15px/1.2 var(--font-ui); }
	.tools :global(.tp-vrow .tp-row-end) { justify-content: flex-end; }
	@media (max-width: 600px) { .tools :global(.tp-vrow > li) { flex-direction: column; padding: 12px 16px; } .tools :global(.tp-vrow .tp-row-end) { justify-content: flex-start; } .vfiles { grid-template-columns: 1fr; } }
	.move-path { margin: 0 0 16px; color: var(--text-muted); font: 500 13px/1.4 var(--font-mono, ui-monospace, monospace); overflow-wrap: anywhere; }
	.move-actions { display: flex; justify-content: flex-end; gap: 8px; }
</style>
