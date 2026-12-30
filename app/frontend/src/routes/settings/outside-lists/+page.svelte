<script lang="ts">
	import { rulesFolder } from '#lib/mediafiles/index.ts';
	import { firstField, formOpenings } from '#lib/ui/sheet-form.ts';
	import { ask } from '#lib/ui/ask.svelte.ts';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { SkSettings } from '#lib/ui/sk/index.ts';
	import Field from '#lib/ui/Field.svelte';
	import SettingsCard from '#lib/ui/SettingsCard.svelte';
	import PageHeader from '#lib/ui/PageHeader.svelte';
	import Button from '#lib/ui/Button.svelte';
	import FormActions from '#lib/ui/FormActions.svelte';
	import Sheet from '#lib/ui/Sheet.svelte';
	import Words from '#lib/ui/Words.svelte';
	import Icon from '#lib/ui/Icon.svelte';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import LoadError from '#lib/ui/LoadError.svelte';
	import { every, listKindsWith, listLink, listSeasons, pluginListLabel, SimklKeyCard, titleKinds } from '#lib/requests/index.ts';
	import type { NeverAddEntry, OutsideList, PluginList } from '#lib/requests/index.ts';
	import { onDestroy, onMount } from 'svelte';
	import { session } from '#lib/core/session.svelte.ts';
	import { api, ApiError } from '#lib/core/api.ts';
	import { plainMessage as message } from '#lib/core/settings.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import { live } from '#lib/core/live.svelte.ts';
	import { dateTime } from '#lib/core/format.ts';
	import type { LibraryFolder, PickRulesView } from '#lib/core/types.ts';

	let lists = $state<OutsideList[]>([]);
	let folders = $state<LibraryFolder[]>([]);
	let rules = $state<PickRulesView[]>([]);
	let never = $state<NeverAddEntry[]>([]);
	// Lists running plugins offer, while lists from plugins are turned on.
	const pluginListsOn = $derived(!session.held('plugin_lists'));
	let pluginLists = $state<PluginList[]>([]);
	let loaded = $state(false);
	let hasData = $state(false);
	let error = $state('');
	let busyId = $state<number | null>(null);

	// The list form, for a new list (editId null) or a change.
	let formOpen = $state(false);
	const forms = formOpenings(() => formOpen, () => [name, kind, titleKind, ref, folderId, rulesId, keep, searchOnAdd, makeRequests, fourK, fourKFolder, fourKRules, seasons, newSeasons, enabled, hours]);
	// The form keeps its words while the sheet closes.
	let shown = $state(false);
	const savedName = $derived(lists.find((l) => l.id === editId)?.name ?? '');
	let editId = $state<number | null>(null);
	let name = $state('');
	let kind = $state('tmdb_list');
	let titleKind = $state<'movie' | 'show'>('movie');
	let ref = $state('');
	let folderId = $state(0);
	let rulesId = $state(0);
	let keep = $state(true);
	let searchOnAdd = $state(false);
	let makeRequests = $state(false);
	let fourK = $state<'' | 'on' | 'off'>('');
	let fourKFolder = $state(0);
	let fourKRules = $state(0);
	let seasons = $state('all');
	let newSeasons = $state('all');
	let enabled = $state(true);
	let hours = $state(12);
	let formError = $state('');
	let saving = $state(false);

	let traktMasked = $state('');
	let traktKey = $state('');
	let traktError = $state('');
	let traktSaving = $state(false);
	// Trakt sign-in (owner only): reads private lists and the watch history.
	type TraktStatus = { client_id: boolean; client_secret: boolean; signed_in: boolean; username?: string; waiting: boolean; problem?: string };
	let trakt = $state<TraktStatus | null>(null);
	let traktSecretInput = $state('');
	let traktDevice = $state<{ user_code: string; verification_url: string; interval: number } | null>(null);
	let traktBusy = $state(false);
	let traktSignError = $state('');
	let traktPoll: ReturnType<typeof setTimeout> | undefined;
	const isOwner = $derived(session.s.role === 'owner');
	// MDBList: optional. With the key, lists are read through the MDBList API; without it, by their public link.
	let mdblistMasked = $state('');
	let mdblistKey = $state('');
	let mdblistError = $state('');
	let mdblistSaving = $state(false);

	let naKind = $state<'movie' | 'show'>('movie');
	let naId = $state('');
	let naName = $state('');
	let naReason = $state('');
	let naError = $state('');

	// The folders and Pick rules that fit what the list adds.
	const kindFolders = $derived(folders.filter((f) => f.kind === titleKind));
	const kindRules = $derived(rules.filter((r) => !r.kinds.length || r.kinds.includes(titleKind)));
	const hasTrakt = $derived(lists.some((l) => l.kind === 'trakt_list'));
	const formKinds = $derived(listKindsWith(pluginListsOn, kind));
	// A saved plugin list whose plugin offers nothing now still shows, by its ref.
	const pluginChoices = $derived(ref && kind === 'plugin_list' && !pluginLists.some((p) => p.ref === ref) ? [...pluginLists, { plugin: '', plugin_name: '', ref, name: ref, title_kind: titleKind }] : pluginLists);

	async function loadPluginLists() {
		if (!pluginListsOn) return;
		pluginLists = (await api.get<{ lists: PluginList[] }>('/outside-lists/plugin-lists').catch(() => ({ lists: [] }))).lists;
	}

	/** Picking a plugin's list takes its movies-or-shows kind too. */
	function pickPluginList() {
		const l = pluginLists.find((p) => p.ref === ref);
		if (l && l.title_kind !== titleKind) {
			titleKind = l.title_kind;
			pickTitleKind();
		}
	}

	async function loadLists() {
		lists = (await api.get<{ outside_lists: OutsideList[] }>('/outside-lists')).outside_lists;
	}

	async function load() {
		try {
			await loadLists();
			const [f, r, n] = await Promise.all([
				api.get<{ library_folders: LibraryFolder[] }>('/library-folders'),
				api.get<{ pick_rules: PickRulesView[] }>('/pick-rules'),
				api.get<{ never_add: NeverAddEntry[] }>('/never-add')
			]);
			folders = f.library_folders;
			rules = r.pick_rules;
			never = n.never_add;
			// The key read needs a recent password check; without one the lists still show.
			traktMasked = (await api.get<{ key: string }>('/settings/trakt-key').catch(() => ({ key: '' }))).key;
			mdblistMasked = (await api.get<{ key: string }>('/settings/mdblist-key').catch(() => ({ key: '' }))).key;
			trakt = await api.get<TraktStatus>('/settings/trakt-signin').catch(() => null);
			void loadPluginLists(); // a slow plugin must not hold the page
			hasData = true;
			error = '';
		} catch (e) {
			error = message(e);
		} finally {
			loaded = true;
		}
	}

	onMount(() => {
		void load();
		const offs = [live.on('outside_list', () => loadLists().catch(() => {})), live.on('resync', () => load())];
		return () => offs.forEach((off) => off());
	});

	function openForm(l?: OutsideList) {
		forms.opened();
		saving = false;
		formError = '';
		editId = l?.id ?? null;
		name = l?.name ?? '';
		kind = l?.kind ?? 'tmdb_list';
		titleKind = l?.title_kind ?? 'movie';
		ref = l?.ref ?? '';
		folderId = l?.library_folder_id ?? folders.find((f) => f.kind === titleKind)?.id ?? 0;
		rulesId = l?.pick_rules_id ?? 0;
		keep = l?.keep_up_to_date ?? true;
		searchOnAdd = l?.search_on_add ?? false;
		makeRequests = l?.make_requests ?? false;
		fourK = l?.four_k ?? '';
		fourKFolder = l?.four_k_library_folder_id ?? 0;
		fourKRules = l?.four_k_pick_rules_id ?? 0;
		seasons = l?.seasons || 'all';
		newSeasons = l?.new_seasons || 'all';
		enabled = l?.enabled ?? true;
		hours = l?.sync_every_hours ?? 12;
		formOpen = shown = true;
	}

	/** Switches between a movie and a show list; folder and Pick rules start over. */
	function pickTitleKind() {
		folderId = folders.find((f) => f.kind === titleKind)?.id ?? 0;
		rulesId = 0;
		fourKFolder = 0;
		fourKRules = 0;
	}

	async function save(e: SubmitEvent) {
		e.preventDefault();
		if (!formOpen) return;
		formError = '';
		saving = true;
		const sent = forms.sent();
		const id = editId;
		const body = {
			name: name.trim(),
			kind,
			title_kind: titleKind,
			ref: ref.trim(),
			library_folder_id: folderId,
			pick_rules_id: rulesId,
			keep_up_to_date: keep,
			search_on_add: searchOnAdd,
			make_requests: makeRequests,
			four_k: fourK,
			four_k_library_folder_id: fourKFolder,
			four_k_pick_rules_id: fourKRules,
			...(titleKind === 'show' ? { seasons, new_seasons: seasons === 'future' ? 'all' : newSeasons } : {}),
			enabled,
			sync_every_hours: Number(hours) || 12
		};
		try {
			if (editId === null) await api.post<OutsideList>('/outside-lists', body);
			else await api.put<OutsideList>(`/outside-lists/${editId}`, body);
			if (sent.shown()) formOpen = false;
			toasts.push(t('settings.outsideLists.saved'), 'ok', { body: enabled ? t('settings.outsideLists.readingNow') : t('settings.outsideLists.listOff') });
			// The list is saved by now, so a failed read of the lists is not a failed save.
			await loadLists().catch((err) => (error = message(err)));
			// The same one opened again before the answer: show what was saved, not what was there before.
			const now = lists.find((l) => l.id === id);
			if (now && !saving && editId === now.id && sent.reopened()) openForm(now);
		} catch (err) {
			if (sent.shown()) formError = message(err);
			else toasts.push(t('ui.form.saveFailed', { name: body.name }), 'fail', { body: message(err) });
		} finally {
			if (sent.latest()) saving = false;
		}
	}

	async function syncNow(l: OutsideList) {
		busyId = l.id;
		try {
			await api.post(`/outside-lists/${l.id}/sync`);
			toasts.push(t('settings.outsideLists.reading', { name: l.name }), 'info');
		} catch (err) {
			toasts.push(t('settings.outsideLists.readFailed'), 'fail', { body: message(err) });
		} finally {
			busyId = null;
		}
	}

	async function remove(l: OutsideList) {
		if (!(await ask(l.title_kind === 'show' ? t('settings.outsideLists.confirmRemoveShows', { name: l.name }) : t('settings.outsideLists.confirmRemoveMovies', { name: l.name }), { yes: t('ui.ask.remove'), danger: true }))) return;
		busyId = l.id;
		try {
			await api.del(`/outside-lists/${l.id}`);
			lists = lists.filter((x) => x.id !== l.id);
			toasts.push(t('settings.outsideLists.removed'), 'ok');
		} catch (err) {
			toasts.push(t('settings.outsideLists.removeFailed'), 'fail', { body: message(err) });
		} finally {
			busyId = null;
		}
	}

	async function saveTrakt(e: SubmitEvent) {
		e.preventDefault();
		traktError = '';
		if (!traktKey.trim() && !traktSecretInput.trim()) {
			traktError = t('settings.outsideLists.pasteId');
			return;
		}
		traktSaving = true;
		try {
			if (traktKey.trim()) traktMasked = (await api.put<{ key: string }>('/settings/trakt-key', { key: traktKey.trim() })).key;
			if (traktSecretInput.trim()) trakt = await api.put<TraktStatus>('/settings/trakt-secret', { secret: traktSecretInput.trim() });
			else if (traktKey.trim()) trakt = await api.get<TraktStatus>('/settings/trakt-signin').catch(() => trakt);
			toasts.push(t('settings.outsideLists.traktKeySaved'), 'ok');
			traktKey = '';
			traktSecretInput = '';
		} catch (err) {
			traktError = err instanceof ApiError && err.status === 403 ? t('settings.outsideLists.signInToChange') : message(err);
		} finally {
			traktSaving = false;
		}
	}

	function stopTraktPoll() {
		clearTimeout(traktPoll);
		traktPoll = undefined;
	}

	function traktFailed(err: unknown) {
		traktSignError = err instanceof ApiError && err.status === 403 ? t('settings.outsideLists.signInToChange') : message(err);
	}

	/** The device sign-in: shows a code to enter at Trakt and asks the server at Trakt's pace until it is approved. */
	async function startTraktDevice() {
		stopTraktPoll();
		traktSignError = '';
		traktBusy = true;
		try {
			traktDevice = await api.post<{ user_code: string; verification_url: string; interval: number }>('/settings/trakt-signin', {});
			pollTrakt();
		} catch (err) {
			traktFailed(err);
		} finally {
			traktBusy = false;
		}
	}

	/** Where to type the code: Trakt's own address when it sends one, else trakt.tv/activate. */
	function activateURL(url: string): string {
		return /^https:\/\/([a-z0-9-]+\.)*trakt\.tv(\/|$)/i.test(url) ? url : 'https://trakt.tv/activate';
	}

	/** The address as people read it, without https://. */
	function activateLabel(url: string): string {
		return activateURL(url).replace(/^https:\/\//, '');
	}

	function pollTrakt() {
		const wait = Math.max(traktDevice?.interval ?? 5, 1) * 1000;
		traktPoll = setTimeout(async () => {
			if (!traktDevice) return;
			try {
				const r = await api.post<{ state: string; status: TraktStatus }>('/settings/trakt-signin/check', {});
				trakt = r.status;
				if (r.state === 'waiting') return pollTrakt();
				traktDevice = null;
				if (r.state === 'signed_in') toasts.push(t('settings.outsideLists.traktSignedIn'), 'ok');
				else traktSignError = r.state === 'denied' ? t('settings.outsideLists.traktDenied') : t('settings.outsideLists.traktExpired');
			} catch (err) {
				traktDevice = null;
				traktFailed(err);
			}
		}, wait);
	}

	async function signOutTrakt() {
		stopTraktPoll();
		traktSignError = '';
		traktBusy = true;
		try {
			trakt = await api.del<TraktStatus>('/settings/trakt-signin');
			traktDevice = null;
			toasts.push(t('settings.outsideLists.traktSignedOut'), 'ok');
		} catch (err) {
			traktFailed(err);
		} finally {
			traktBusy = false;
		}
	}

	onDestroy(stopTraktPoll);

	/** Saves the MDBList key, or removes it when remove is set, so lists go back to the public link. */
	async function saveMDBList(e: SubmitEvent | null, remove = false) {
		e?.preventDefault();
		mdblistError = '';
		if (!remove && !mdblistKey.trim()) {
			mdblistError = t('settings.outsideLists.pasteMdblistKey');
			return;
		}
		mdblistSaving = true;
		try {
			mdblistMasked = (await api.put<{ key: string }>('/settings/mdblist-key', { key: remove ? '' : mdblistKey.trim() })).key;
			toasts.push(remove ? t('settings.outsideLists.mdblistKeyRemoved') : t('settings.outsideLists.mdblistKeySaved'), 'ok');
			mdblistKey = '';
		} catch (err) {
			mdblistError = err instanceof ApiError && err.status === 403 ? t('settings.outsideLists.signInToChange') : message(err);
		} finally {
			mdblistSaving = false;
		}
	}

	async function addNever(e: SubmitEvent) {
		e.preventDefault();
		naError = '';
		const id = naId.trim().replace(/^tmdb:/i, '');
		if (!/^\d+$/.test(id) || !naName.trim()) {
			naError = t('settings.outsideLists.giveNumber');
			return;
		}
		try {
			const n = await api.post<NeverAddEntry>('/never-add', { kind: naKind, tmdb_id: id, name: naName.trim(), reason: naReason.trim() });
			never = [n, ...never.filter((x) => x.id !== n.id)];
			naId = naName = naReason = '';
		} catch (err) {
			naError = message(err);
		}
	}

	async function removeNever(n: NeverAddEntry) {
		try {
			await api.del(`/never-add/${n.id}`);
			never = never.filter((x) => x.id !== n.id);
			toasts.push(t('settings.outsideLists.allowedAgain', { name: n.name }), 'ok');
		} catch (err) {
			toasts.push(t('settings.outsideLists.updateFailed'), 'fail', { body: message(err) });
		}
	}
</script>

<svelte:head><title>{t('core.settings.outsideLists.label')} · HolyArrs</title></svelte:head>

<PageHeader title={t('core.settings.outsideLists.label')}>
	{#snippet actions()}
		{#if loaded && hasData && lists.length}<Button icon="plus" variant="primary" type="button" onclick={() => openForm()}>{t('settings.outsideLists.add')}</Button>{/if}
	{/snippet}
</PageHeader>

<Sheet bind:open={formOpen} keepTyped title={editId === null ? t('settings.outsideLists.add') : t('settings.outsideLists.change', { name: savedName })} placement="center" size="lg" onclose={() => (shown = false)}>
{#if shown}
	<form class="sc-form" use:firstField onsubmit={save} aria-label={editId === null ? t('settings.outsideLists.add') : t('settings.outsideLists.change', { name: savedName })}>
		<SettingsCard title={editId === null ? t('settings.outsideLists.add') : t('settings.outsideLists.change', { name: savedName })}>
			<Field id="ol-name" label={t('settings.outsideLists.name')}>
				<input id="ol-name" class="input" bind:value={name} maxlength="80" required placeholder={t('settings.outsideLists.nameExample')} />
			</Field>
			<Field id="ol-kind" label={t('settings.outsideLists.kind')}>
				<select id="ol-kind" class="input" bind:value={kind} onchange={() => (ref = '')}>
					{#each formKinds as [k, label] (k)}<option value={k}>{label}</option>{/each}
				</select>
			</Field>
			<Field id="ol-holds" label={t('settings.outsideLists.adds')}>
				<select id="ol-holds" class="input" bind:value={titleKind} onchange={pickTitleKind}>
					{#each titleKinds as [k, label] (k)}<option value={k}>{label}</option>{/each}
				</select>
			</Field>
			<Field id="ol-ref" label={t('settings.outsideLists.which')}>
				{#if kind === 'plugin_list'}
					<select id="ol-ref" class="input" bind:value={ref} required onchange={pickPluginList}>
						<option value="" disabled>{t('settings.outsideLists.pickPluginList')}</option>
						{#each pluginChoices as p (p.ref)}<option value={p.ref}>{p.plugin_name ? `${p.plugin_name}: ${p.name}` : p.name}</option>{/each}
					</select>
					{#if pluginLists.length === 0}<span class="hint">{t('settings.outsideLists.noPluginLists')}</span>{/if}
				{:else}
					<input id="ol-ref" class="input mono" bind:value={ref} required autocomplete="off" spellcheck="false" />
				{/if}
				<span class="hint">{formKinds.find(([k]) => k === kind)?.[2]}</span>
			</Field>
			<label class="checkline">
				<input type="checkbox" bind:checked={makeRequests} />
				<span><b>{t('settings.outsideLists.makeRequests')}</b><br /><span class="hint">{t('settings.outsideLists.makeRequestsHint')}</span></span>
			</label>
			{#if !makeRequests}
			<Field id="ol-folder" label={t('settings.outsideLists.folder')}>
				<select id="ol-folder" class="input" bind:value={folderId}>
					{#each kindFolders as f (f.id)}<option value={f.id}>{f.label || f.path} ({f.path})</option>{/each}
				</select>
				{#if kindFolders.length === 0}<span class="hint">{titleKind === 'show' ? t('settings.outsideLists.needShowFolder') : t('settings.outsideLists.needMovieFolder')}</span>{/if}
			</Field>
			<Field id="ol-rules" label={t('settings.outsideLists.quality')}>
				<select id="ol-rules" class="input" bind:value={rulesId} onchange={() => (folderId = rulesFolder(rules, rulesId ?? 0, folders.filter((f) => f.kind === titleKind), titleKind) || folderId)}>
					<option value={0}>{t('settings.outsideLists.folderOwn')}</option>
					{#each kindRules as r (r.id)}<option value={r.id}>{r.name}</option>{/each}
				</select>
			</Field>
			<Field id="ol-4k" label={t('settings.outsideLists.fourK')}>
				<select id="ol-4k" class="input" bind:value={fourK}>
					<option value="">{t('settings.outsideLists.fourKDefault')}</option>
					<option value="on">{t('settings.outsideLists.fourKOn')}</option>
					<option value="off">{t('settings.outsideLists.fourKOff')}</option>
				</select>
			</Field>
			{#if fourK === 'on'}
				<Field id="ol-4k-folder" label={t('settings.outsideLists.fourKFolder')}>
					<select id="ol-4k-folder" class="input" bind:value={fourKFolder}>
						<option value={0}>{t('settings.outsideLists.fourKSame')}</option>
						{#each kindFolders as f (f.id)}<option value={f.id}>{f.label || f.path} ({f.path})</option>{/each}
					</select>
				</Field>
				<Field id="ol-4k-rules" label={t('settings.outsideLists.fourKQuality')}>
					<select id="ol-4k-rules" class="input" bind:value={fourKRules}>
						<option value={0}>{t('settings.outsideLists.fourKSame')}</option>
						{#each kindRules as r (r.id)}<option value={r.id}>{r.name}</option>{/each}
					</select>
				</Field>
			{/if}
			{#if titleKind === 'show'}
				<Field id="ol-seasons" label={t('settings.outsideLists.seasons')}>
					<select id="ol-seasons" class="input" bind:value={seasons} aria-describedby="ol-seasons-hint">
						{#each listSeasons as [v, l] (v)}<option value={v}>{l}</option>{/each}
					</select>
					<span class="hint" id="ol-seasons-hint">{listSeasons.find(([v]) => v === seasons)?.[2]}</span>
				</Field>
				<Field id="ol-new" label={t('settings.outsideLists.newSeasons')}>
					<select id="ol-new" class="input" bind:value={newSeasons} disabled={seasons === 'future'} aria-describedby="ol-new-hint">
						<option value="all">{t('settings.outsideLists.newAll')}</option>
						<option value="none">{t('settings.outsideLists.newNone')}</option>
					</select>
					<span class="hint" id="ol-new-hint">{seasons === 'future' ? t('settings.outsideLists.futureHint') : t('settings.outsideLists.laterHint')}</span>
				</Field>
			{/if}
			{/if}
			<Field id="ol-hours" label={t('settings.outsideLists.hours')} hint={t('settings.outsideLists.hoursHint')} unit={t('health.unit.hours')}>
				<input id="ol-hours" class="input" type="number" min="6" max="168" bind:value={hours} />
			</Field>
			{#if !makeRequests}
				<label class="checkline">
					<input type="checkbox" bind:checked={keep} />
					<span><b>{t('settings.outsideLists.keep')}</b><br /><span class="hint">{titleKind === 'show' ? t('settings.outsideLists.keepShows') : t('settings.outsideLists.keepMovies')}</span></span>
				</label>
				<label class="checkline">
					<input type="checkbox" bind:checked={searchOnAdd} />
					<span><b>{t('settings.outsideLists.search')}</b><br /><span class="hint">{titleKind === 'show' ? t('settings.outsideLists.searchShows') : t('settings.outsideLists.searchMovies')}</span></span>
				</label>
			{/if}
			<label class="checkline">
				<input type="checkbox" bind:checked={enabled} />
				<span><b>{t('settings.outsideLists.readThis')}</b></span>
			</label>
			{#if kind === 'trakt_list' && !traktMasked}<p class="notice warn">{t('settings.outsideLists.needKey')}</p>{/if}
			{#if formError}<p class="form-error" role="alert">{formError}</p>{/if}
			<FormActions save={t('settings.outsideLists.save')} disabled={kindFolders.length === 0} busy={saving} oncancel={() => (formOpen = false)} cancelLabel={t('settings.outsideLists.cancel')} />
		</SettingsCard>
	</form>
{/if}
</Sheet>

{#if !loaded}
	<SkSettings rows={2} />
{:else if !hasData}
	<LoadError hasData={false} message={error} onretry={load} />
{:else}
	{#if error}<LoadError hasData={true} message={error} onretry={load} />{/if}
	{#if lists.length === 0}
		<EmptyState icon="inbox" title={t('settings.outsideLists.none')} text={t('settings.outsideLists.noneText')} action={{ label: t('settings.outsideLists.add'), onclick: () => openForm(), icon: 'plus' }} />
	{:else if lists.length}
		<ul class="rows lists-card item-cards" aria-label={t('settings.outsideLists.title')}>
			{#each lists as l (l.id)}
				<li class="list item-card" data-testid="outside-list">
					<div class="grow">
						<div class="row" style="gap: var(--s-2)">
							<b>{l.name}</b>
							<span class="chip">{listKindsWith(true).find(([k]) => k === l.kind)?.[1]}</span>
							<span class="chip">{l.title_kind === 'show' ? t('settings.outsideLists.shows') : t('settings.outsideLists.movies')}</span>
							{#if l.make_requests}<span class="chip">{t('frame.nav.requests')}</span>{/if}
							{#if !l.enabled}<span class="chip">{t('settings.outsideLists.off')}</span>{/if}
							{#if l.last_error}<span class="chip fail">{t('settings.outsideLists.problem')}</span>{/if}
						</div>
						<div class="xs muted">
							{#if listLink(l.kind, l.ref, l.title_kind)}<a class="ul" href={listLink(l.kind, l.ref, l.title_kind)} target="_blank" rel="noreferrer noopener">{l.ref}</a>{:else if l.kind === 'plugin_list'}{pluginListLabel(l.ref, pluginLists)}{:else}{l.ref}{/if}
							· {t('settings.outsideLists.readEvery', { every: every(l.sync_every_hours) })}
						</div>
						{#if l.last_synced_at}
							<p class="small" data-testid="list-result">{t('settings.outsideLists.lastRead', { when: dateTime(l.last_synced_at), result: l.last_result })}</p>
						{:else}
							<p class="small muted">{t('settings.outsideLists.notRead')}</p>
						{/if}
						{#if l.last_error}<p class="small bad-text" role="status">{l.last_error}</p>{/if}
					</div>
					<div class="row acts item-acts">
						<Button icon="refresh" type="button" onclick={() => syncNow(l)} disabled={busyId === l.id || !l.enabled} aria-busy={busyId === l.id}>{t('settings.outsideLists.readNow')}</Button>
						<Button type="button" onclick={() => openForm(l)}>{t('settings.outsideLists.changeButton')}</Button>
						<Button type="button" onclick={() => remove(l)} disabled={busyId === l.id}>{t('settings.outsideLists.remove')}</Button>
					</div>
				</li>
			{/each}
		</ul>
	{/if}

	<SettingsCard folds id="trakt-card" title={t('settings.outsideLists.traktKey')} description={traktMasked ? t('settings.outsideLists.keySaved') : t('settings.outsideLists.notSet')}>
		<p class="small muted">
			{t('settings.outsideLists.traktInfo')}{hasTrakt && !traktMasked ? ' ' + t('settings.outsideLists.traktCannotRead') : ''}
		</p>
		<form onsubmit={saveTrakt}>
			<Field id="trakt" label={traktMasked ? t('settings.outsideLists.replaceKey') : t('settings.outsideLists.pasteKey')}>
				<input id="trakt" class="input mono" type="password" bind:value={traktKey} autocomplete="off" spellcheck="false" />
			</Field>
			{#if session.s.role === 'owner'}
				<Field id="trakt-secret" label={t('settings.outsideLists.traktClientSecretLabel')}>
					<input id="trakt-secret" class="input mono" type="password" bind:value={traktSecretInput} autocomplete="off" spellcheck="false" />
				</Field>
			{/if}
			{#if traktError}<p class="form-error" role="alert">{traktError}</p>{/if}
			<div class="row"><Button type="submit" disabled={traktSaving} aria-busy={traktSaving}>{t('settings.outsideLists.save')}</Button></div>
		</form>
		{#if trakt && traktMasked}
			<section class="trakt-signin" data-testid="trakt-signin">
				<h3>{t('settings.outsideLists.traktSignInTitle')}</h3>
				<p class="small muted">{t('settings.outsideLists.traktSignInInfo')}</p>
				<p class="small muted" data-testid="trakt-vip-note">{t('settings.outsideLists.traktSignInVip')}</p>
				<p class="small">
					{trakt.signed_in ? t('settings.outsideLists.traktSignedInAs', { name: trakt.username || 'Trakt' }) : t('settings.outsideLists.traktNotSignedIn')}
				</p>
				{#if trakt.problem && !trakt.signed_in}<p class="notice warn">{trakt.problem}</p>{/if}
				{#if isOwner}
					{#if trakt.signed_in}
						<div class="row"><Button type="button" disabled={traktBusy} onclick={signOutTrakt}>{t('settings.outsideLists.traktSignOut')}</Button></div>
					{:else}
						<div class="row">
							<Button
								type="button"
								variant="primary"
								disabled={traktBusy || !!traktDevice}
								aria-busy={traktBusy || !!traktDevice}
								onclick={startTraktDevice}
								>{t('settings.outsideLists.traktSignIn')}</Button
							>
						</div>
						{#if traktDevice}
							<p class="small" data-testid="trakt-device" role="status">
								<Words
									key="settings.outsideLists.traktDeviceSteps"
									vars={{ url: activateLabel(traktDevice.verification_url), code: traktDevice.user_code }}
									links={{ a: activateURL(traktDevice.verification_url) }}
									codeClass="trakt-code"
									external
								/>
							</p>
						{/if}
					{/if}
					{#if traktSignError}<p class="form-error" role="alert">{traktSignError}</p>{/if}
				{:else}
					<p class="small muted" data-testid="trakt-owner-only"><Words key="settings.outsideLists.traktOwnerOnly" links={{ a: '/settings/account#trakt-me' }} /></p>
				{/if}
			</section>
		{/if}
	</SettingsCard>

	<SettingsCard folds id="mdblist-card" title={t('settings.outsideLists.mdblistKey')} description={mdblistMasked ? t('settings.outsideLists.keySaved') : t('settings.outsideLists.notSet')}>
		<p class="xs muted hint-block">{t('settings.outsideLists.mdblistInfo')}</p>
		<form onsubmit={(e) => saveMDBList(e)}>
			<Field id="mdblist" label={mdblistMasked ? t('settings.outsideLists.replaceMdblistKey') : t('settings.outsideLists.pasteMdblistKey')}>
				<input id="mdblist" class="input mono" type="password" bind:value={mdblistKey} autocomplete="off" spellcheck="false" />
			</Field>
			{#if mdblistError}<p class="form-error" role="alert">{mdblistError}</p>{/if}
			<div class="row">
				<Button type="submit" disabled={mdblistSaving} aria-busy={mdblistSaving}>{t('settings.outsideLists.save')}</Button>
				{#if mdblistMasked}<Button type="button" variant="plain" disabled={mdblistSaving} onclick={() => saveMDBList(null, true)}>{t('settings.outsideLists.removeMdblistKey')}</Button>{/if}
			</div>
		</form>
	</SettingsCard>

	<SimklKeyCard />

	<SettingsCard id="never-card" title={t('settings.outsideLists.never')} description={t('settings.outsideLists.neverDesc')}>
		<form class="never-form" onsubmit={addNever}>
			<Field id="na-kind" label={t('settings.outsideLists.movieOrShow')}>
				<select id="na-kind" class="input" bind:value={naKind}>
					<option value="movie">{t('settings.outsideLists.movie')}</option>
					<option value="show">{t('settings.outsideLists.show')}</option>
				</select>
			</Field>
			<Field id="na-id" label={t('settings.outsideLists.tmdb')}>
				<input id="na-id" class="input mono" bind:value={naId} inputmode="numeric" autocomplete="off" />
			</Field>
			<Field id="na-name" label={t('settings.outsideLists.name')}>
				<input id="na-name" class="input" bind:value={naName} maxlength="200" />
			</Field>
			<div class="field">
				<label for="na-reason">{t('settings.outsideLists.reason')} <span class="muted">{t('settings.outsideLists.optional')}</span></label>
				<input id="na-reason" class="input" bind:value={naReason} maxlength="200" />
			</div>
			<div class="row"><Button type="submit">{t('settings.outsideLists.addNever')}</Button></div>
		</form>
		{#if naError}<p class="form-error" role="alert">{naError}</p>{/if}
		{#if never.length}
			<ul class="never" aria-label={t('settings.outsideLists.never')}>
				{#each never as n (n.id)}
					<li data-testid="never-add">
						<span class="grow never-name"><b>{n.name}</b> <span class="xs muted mono">{n.kind === 'show' ? t('settings.outsideLists.showDot') + ' ' : ''}tmdb:{n.ids.tmdb}</span>{#if n.reason}<span class="xs muted"> · {n.reason}</span>{/if}</span>
						<Button type="button" aria-label={t('settings.outsideLists.takeOff', { name: n.name })} onclick={() => removeNever(n)}>{t('settings.outsideLists.remove')}</Button>
					</li>
				{/each}
			</ul>
		{:else}
			<p class="empty-row">{t('settings.outsideLists.empty')}</p>
		{/if}
	</SettingsCard>
{/if}

<style>
	/* Same inner padding as the Never-add card: the card gives the side space, each row only its top and bottom. */
	.lists-card {
		padding-block: var(--s-1);
	}
	.list {
		display: flex;
		gap: var(--s-4);
		align-items: flex-start;
		padding: var(--s-4) 0;
	}
	.list + .list {
		border-top: 1px solid var(--line);
	}
	.acts {
		flex: none;
		gap: var(--s-2);
	}
	.ul {
		text-decoration: underline;
	}
	.bad-text {
		color: var(--fail-text);
	}
	.never li {
		display: flex;
		gap: var(--s-3);
		align-items: center;
		padding: var(--s-2) 0;
	}
	.never-name {
		min-width: 0;
		overflow-wrap: anywhere;
	}
	.never li :global(.ui-btn) {
		flex: none;
	}
	.never li + li {
		border-top: 1px solid var(--line);
	}
	@media (max-width: 700px) {
		.list {
			flex-direction: column;
		}
		.acts {
			flex-wrap: wrap;
		}
	}
	/* Buttons keep their full label; the row wraps instead. */
	.acts :global(.ui-btn) {
		flex: none;
	}
	/* The code to type at Trakt: big enough to read across the room. */
	.trakt-signin :global(.trakt-code) {
		font-size: 1.4em;
		font-weight: 700;
		letter-spacing: 0.12em;
		user-select: all;
	}
</style>
