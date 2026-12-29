<script lang="ts">
	import { FromPlugin } from '#lib/plugins/index.ts';
	import { changed, firstField } from '#lib/ui/sheet-form.ts';
	import { ask } from '#lib/ui/ask.svelte.ts';
	import { serverWords } from '#lib/core/i18n/server-words.ts';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { SkSettings } from '#lib/ui/sk/index.ts';
	import Field from '#lib/ui/Field.svelte';
	import SegmentedControl from '#lib/ui/SegmentedControl.svelte';
	import TagInput from '#lib/ui/TagInput.svelte';
	import { forgetTags } from '#lib/ui/tags.ts';
	import SettingsCard from '#lib/ui/SettingsCard.svelte';
	import SettingGroup from '#lib/ui/SettingGroup.svelte';
	import PageHeader from '#lib/ui/PageHeader.svelte';
	import Button from '#lib/ui/Button.svelte';
	import FormActions from '#lib/ui/FormActions.svelte';
	import Sheet from '#lib/ui/Sheet.svelte';
	import SaveBar from '#lib/ui/SaveBar.svelte';
	import Icon from '#lib/ui/Icon.svelte';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import LoadError from '#lib/ui/LoadError.svelte';
	import TestTag from '#lib/ui/TestTag.svelte';
	import ConnectHelp from '#lib/ui/ConnectHelp.svelte';
	import { UnpackSpace, AppTiles, FailedNothingField, StallFields, KindCategories, ImportedCategories, MissingCategory, emptyForm, samePathPair, formBody, formFrom, testBody, healthLabel, healthTone, kindWords, pendingAttempts, clearsAfterImport, seedingFields, handlingKinds, completedOf, withCompleted, type Completed, deadRuleOn, addressPlaceholder, categoryHint, type DownloaderAttempt, type DownloaderForm, type DownloaderHealth, type DownloaderSettings, type DownloaderView } from '#lib/downloads/index.ts';
	import { onMount } from 'svelte';
	import { api } from '#lib/core/api.ts';
	import { fetchSabKey } from '#lib/downloads/index.ts';
	import { recheckSettingsStatus } from '#lib/alerts/index.ts';
	import { plainMessage as message } from '#lib/core/settings.ts';
	import { ago } from '#lib/core/format.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import { live } from '#lib/core/live.svelte.ts';

	// The same page also serves Downloads › Download Handling, showing only the "when it finishes or fails" settings.
	let { handling = false }: { handling?: boolean } = $props();

	let list = $state<DownloaderView[]>([]);
	let loaded = $state(false);
	let listOk = $state(false);
	let error = $state('');

	let editing = $state<DownloaderView | null>(null);
	let formOpen = $state(false); // `editing` is let go only once the sheet has closed
	let isNew = $state(false);
	let form = $state<DownloaderForm>(emptyForm());
	// A new Downloader shows only the app tiles until one is picked.
	let kindChosen = $state(false);
	let busy = $state(false);
	let formError = $state('');
	let testing = $state(0);
	let results = $state<Record<number, { ok: boolean; text: string; category?: string; can_make?: boolean; make_off?: boolean }>>({});
	let attempts = $state<Record<number, DownloaderAttempt[]>>({});
	let attemptErrors = $state<Record<number, string>>({});
	let abandoning = $state(0);

	let settings = $state<DownloaderSettings>({
		stalled_after_hours: 6,
		stalled_act_hours: 24,
		remove_failed: true,
		remove_stalled: true,
		fail_dangerous: true,
		replace_vanished: true,
		grab_spacing_seconds: 2,
		try_next_downloader: true,
		remove_delete_files: true,
		remove_turn_down: false,
		remove_search_again: true,
		remove_in_client: 'remove',
		remove_release: 'search',
		prefer_kind: 'either',
		wait_other_minutes: 0,
		downloads_auto_add: false,
		downloads_auto_import: false,
		downloads_sab_outside: true,
		auto_downloads: true
	});
	// The dead torrent rule shows its numbers only while on; off saves zeros.
	// Kept open while on, so typing a 0 into one box does not hide the boxes mid-edit.
	let deadOpen = $state(false);
	const deadOn = $derived(deadOpen || deadRuleOn(settings));
	function setDead(on: boolean) {
		deadOpen = on;
		settings.dead_metadata_minutes = on ? 30 : 0;
		settings.crawl_kbps = on ? 10 : 0;
		settings.crawl_hours = on ? 6 : 0;
	}
	let setBusy = $state(false);
	let saved = $state('');
	// Settings for a Downloader kind nobody added are left out (saved values stay); without the list, all show.
	const kinds = $derived(listOk ? handlingKinds(list, saved ? (JSON.parse(saved) as DownloaderSettings).prefer_kind : undefined) : { torrent: true, usenet: true, pack: true, wait: true });
	const dirty = $derived(!!saved && JSON.stringify(settings) !== saved);
	let setError = $state('');
	let stallFields = $state<ReturnType<typeof StallFields>>();
	let setLoadError = $state('');
	let setLoading = $state(false);

	async function loadSettings() {
		setLoading = true;
		setLoadError = '';
		try {
			const s = await api.get<DownloaderSettings>('/settings/downloaders');
			settings = s;
			saved = JSON.stringify(s);
		} catch (e) {
			setLoadError = message(e);
		} finally {
			setLoading = false;
		}
	}

	async function load() {
		try {
			const next = (await api.get<{ downloaders: DownloaderView[] }>('/downloaders')).downloaders;
			list = next;
			listOk = true;
			error = '';
			// Show the list now; uncertain sends fill in when they arrive.
			loaded = true;
			await Promise.all(next.map(loadAttempts));
		} catch (e) {
			error = message(e);
		} finally {
			loaded = true;
		}
	}

	async function loadAttempts(d: DownloaderView) {
		try {
			attempts[d.id] = (await api.get<{ attempts: DownloaderAttempt[] }>(`/downloaders/${d.id}/attempts`)).attempts;
			attemptErrors[d.id] = '';
		} catch (err) {
			attemptErrors[d.id] = message(err);
		}
	}
	onMount(() => {
		void load();
		void loadSettings();
		const off = live.on('downloader', () => load());
		return off;
	});

	function startAdd() {
		isNew = formOpen = true;
		editing = { id: 0, name: '' } as DownloaderView;
		form = emptyForm();
		formError = '';
		kindChosen = false;
	}
	// HOLYARRS_READONLY_DOWNLOADERS keeps a Downloader read only; its switch shows locked.
	const writableLocked = $derived(!isNew && !!editing?.writable_locked);
	function startChange(d: DownloaderView) {
		isNew = false;
		editing = d;
		form = formFrom(d);
		qbitWay = d.username ? 'login' : 'key';
		formError = '';
		formOpen = true;
	}
	// qBittorrent signs in with an API key (5.2 or newer) or a user name and password.
	let qbitWay = $state<'key' | 'login'>('key');
	function pickWay(w: 'key' | 'login') {
		qbitWay = w;
		form.secret = '';
		if (w === 'key') form.username = '';
	}
	const kindGroups = $derived([
		{ id: 'torrents', title: t('settings.downloaders.torrentsHead'), tiles: [
			{ value: 'qbittorrent' as const, name: 'qBittorrent', badge: 'qB', hue: 210, hint: t('settings.downloaders.mostUsed') },
			{ value: 'transmission' as const, name: 'Transmission', badge: 'Tr', hue: 0 },
			{ value: 'deluge' as const, name: 'Deluge', badge: 'De', hue: 195 },
			{ value: 'rtorrent' as const, name: 'rTorrent', badge: 'rT', hue: 270 },
			{ value: 'aria2' as const, name: 'aria2', badge: 'a2', hue: 30 }
		] },
		{ id: 'usenet', title: t('settings.downloaders.usenetHead'), tiles: [
			{ value: 'sabnzbd' as const, name: 'SABnzbd', badge: 'SB', hue: 45, hint: t('settings.downloaders.mostUsed') },
			{ value: 'nzbget' as const, name: 'NZBGet', badge: 'NG', hue: 140 }
		] },
		{ id: 'builtin', title: t('settings.downloaders.builtInHead'), tiles: [
			{ value: 'holyarrs-torrent' as const, name: 'HolyArrs Torrent', badge: 'HT', hue: 160 },
			{ value: 'holyarrs-usenet' as const, name: 'HolyArrs Usenet', badge: 'HU', hue: 160 },
			{ value: 'holyarrs-soulseek' as const, name: 'HolyArrs Soulseek', badge: 'HS', hue: 160 },
			{ value: 'holyarrs-direct' as const, name: 'HolyArrs Direct', badge: 'HD', hue: 160 }
		] }
	]);

	function pickKind(k: DownloaderForm['kind']) {
		const fresh = emptyForm(k);
		form = { ...fresh, url: form.url !== 'http://' ? form.url : fresh.url, allow_local_network: form.allow_local_network, writable: form.writable };
		qbitWay = 'key';
		kindChosen = true;
	}

	function hasUsername(kind: DownloaderForm['kind']): boolean {
		return kind === 'transmission' || kind === 'nzbget' || kind === 'rtorrent' || (kind === 'qbittorrent' && qbitWay === 'login');
	}

	// "Show jobs other apps sent" is one choice for every Usenet Downloader; its panel shows and saves it.
	let outsideJobs = $state(true);
	let loadedOutside = $state<boolean | null>(null);
	$effect(() => {
		if (editing || isNew) {
			loadedOutside = saved ? ((JSON.parse(saved) as DownloaderSettings).downloads_sab_outside ?? true) : null;
			outsideJobs = loadedOutside ?? true;
		}
	});
	async function saveOutsideJobs() {
		if (loadedOutside === null || outsideJobs === loadedOutside || (form.kind !== 'sabnzbd' && form.kind !== 'nzbget')) return;
		const next = await api.put<DownloaderSettings>('/settings/downloaders', { ...(JSON.parse(saved) as DownloaderSettings), downloads_sab_outside: outsideJobs });
		settings = { ...settings, downloads_sab_outside: next.downloads_sab_outside };
		saved = JSON.stringify(next);
	}
	async function save(e?: SubmitEvent) {
		e?.preventDefault();
		if (!formOpen) return;
		busy = true;
		formError = '';
		try {
			await saveOutsideJobs();
			const body = formBody(form);
			const saved = isNew ? await api.post<DownloaderView>('/downloaders', body) : await api.put<DownloaderView>(`/downloaders/${editing!.id}`, body);
			toasts.push(t('settings.downloaders.saved', { name: saved.name }), 'ok');
			forgetTags();
			formOpen = false;
			await load();
			await test(saved);
		} catch (err) {
			formError = message(err);
		} finally {
			busy = false;
		}
	}

	// typed: the Change form's values, tested without saving them.
	async function test(d: DownloaderView, typed?: Record<string, unknown>) {
		testing = d.id;
		try {
			const r = await api.post<{ ok: boolean; text: string; health: DownloaderHealth; category?: string; can_make?: boolean; make_off?: boolean }>(`/downloaders/${d.id}/test`, typed);
			results[d.id] = { ok: r.ok, text: r.text, category: r.category, can_make: r.can_make, make_off: r.make_off };
		} catch (err) {
			results[d.id] = { ok: false, text: message(err) };
		} finally {
			testing = 0;
			await load();
			// A test that works clears its warning and the menu dot at once.
			void recheckSettingsStatus('downloader');
		}
	}

	async function setPaused(d: DownloaderView, paused: boolean) {
		try {
			await api.post(`/downloaders/${d.id}/${paused ? 'pause' : 'resume'}`);
			await load();
		} catch (err) {
			toasts.push(paused ? t('settings.downloaders.couldntPause') : t('settings.downloaders.couldntResume'), 'fail', { body: message(err) });
		}
	}

	async function remove(d: DownloaderView) {
		if (!(await ask(t('settings.downloaders.confirmRemove', { name: d.name }), { yes: t('ui.ask.remove'), danger: true }))) return;
		try {
			await api.del(`/downloaders/${d.id}`);
			await load();
			void recheckSettingsStatus('downloader');
		} catch (err) {
			toasts.push(t('settings.downloaders.removeFailed'), 'fail', { body: message(err) });
		}
	}

	async function abandonAttempt(d: DownloaderView, attempt: DownloaderAttempt) {
		if (
			!(await ask(
				t('settings.downloaders.confirmSend', { release: attempt.release_name || t('settings.downloaders.releaseNumber', { id: attempt.release_id }), name: d.name, app: kindWords[d.kind] }), { yes: t('ui.ask.stop') }))
		)
			return;
		abandoning = attempt.id;
		try {
			await api.post(`/downloaders/${d.id}/attempts/${attempt.id}/abandon`);
			toasts.push(t('settings.downloaders.abandoned'), 'ok', { body: t('settings.downloaders.checkFirst') });
			await loadAttempts(d);
			void recheckSettingsStatus('downloader');
		} catch (err) {
			toasts.push(t('settings.downloaders.abandonFailed'), 'fail', { body: message(err) });
		} finally {
			abandoning = 0;
		}
	}

	async function saveSettings(e: SubmitEvent) {
		e.preventDefault();
		setError = '';
		const body = {
			...settings,
			stalled_after_hours: Number(settings.stalled_after_hours),
			stalled_act_hours: Number(settings.stalled_act_hours),
			grab_spacing_seconds: Number(settings.grab_spacing_seconds),
			dead_metadata_minutes: Number(settings.dead_metadata_minutes) || 0,
			crawl_kbps: Number(settings.crawl_kbps) || 0,
			crawl_hours: Number(settings.crawl_hours) || 0
		};
		if (body.stalled_act_hours < body.stalled_after_hours) {
			await stallFields?.refuse(t('settings.downloaders.actSooner'));
			return;
		}
		setBusy = true;
		try {
			settings = await api.put<DownloaderSettings>('/settings/downloaders', body);
			saved = JSON.stringify(settings);
			toasts.push(t('settings.downloaders.settingsSaved'), 'ok');
		} catch (err) {
			setError = message(err);
		} finally {
			setBusy = false;
		}
	}
	/** Keeps the address short: host and port, no scheme. */
	function hostOf(url: string): string {
		try {
			return new URL(url).host || url;
		} catch {
			return url;
		}
	}
	// SABnzbd: Fetch key reads it from SABnzbd's General settings page (works when SABnzbd has no login).
	let fetching = $state(false), keyNote = $state(''), sabPass = $state('');
	let sabUser = $state<string | null>(null);
	async function sabFetch() {
		fetching = true;
		const r = await fetchSabKey(form.url, form.allow_local_network, sabUser, sabPass);
		if (r.key) (form.secret = r.key), (sabUser = null), (sabPass = '');
		else if (r.needLogin) sabUser ??= '';
		keyNote = { keyFetched: t('settings.downloaders.keyFetched'), keyNeedsLogin: t('settings.downloaders.keyNeedsLogin'), keyWrongLogin: t('settings.downloaders.keyWrongLogin'), keyNotFound: t('settings.downloaders.keyNotFound') }[r.note];
		fetching = false;
	}
</script>

<svelte:head><title>{handling ? t('core.settings.downloadHandling.label') : t('core.settings.downloaders.label')} · HolyArrs</title></svelte:head>

{#if handling}
<PageHeader title={t('core.settings.downloadHandling.label')} />
<p class="small muted lead">{t('settings.downloaders.handlingLead')}</p>
{:else}
<PageHeader title={t('settings.downloaders.title')}>
	{#snippet actions()}
		{#if list.length}<Button icon="plus" variant="primary" type="button" onclick={startAdd}>{t('settings.downloaders.add')}</Button>{/if}
	{/snippet}
</PageHeader>

<p class="small muted lead" id="downloaders-card" tabindex="-1">
	{t('settings.downloaders.lead')}
</p>
{#if saved && settings.auto_downloads === false}<p class="notice warn" role="status" data-testid="dl-auto-off"><Icon name="info" size={18} /><span>{t('settings.downloaders.downloadingOff')}</span></p>{/if}
<FromPlugin kind="downloader" taken={list.map((d) => d.url)} onadded={load} />
{/if}

{#snippet moreFields()}
{#if form.kind !== 'plugin'}<Field id="dl-cat" label={t('settings.downloaders.category')}>
		<input id="dl-cat" class="input" bind:value={form.category} maxlength="64" required />
		<span class="hint">{categoryHint(form.kind)} {t('settings.downloaders.onlyFollows')}</span>
	</Field>{/if}
	<Field id="dl-prio" label={t('settings.downloaders.priority')} hint={t('settings.downloaders.priorityHint')}>
		<input id="dl-prio" class="input" type="number" min="1" max="50" bind:value={form.priority} />
	</Field>
{#if form.kind !== 'plugin'}<KindCategories id={isNew ? 0 : (editing?.id ?? 0)} main={form.category} ownOnly={form.own_only} bind:movies={form.category_movies} bind:shows={form.category_shows} bind:music={form.category_music} />{/if}
<Field id="dl-tags" label={t('settings.downloaders.tags')} hint={t('settings.downloaders.tagsHint')}>
	<TagInput id="dl-tags" bind:value={form.tags} describedby="dl-tags-hint" testid="dl-tags" />
</Field>
{#if form.kind === 'qbittorrent'}
	<ImportedCategories id={isNew ? 0 : (editing?.id ?? 0)} bind:form />
{/if}
{#if form.kind !== 'sabnzbd' && form.kind !== 'nzbget'}
	<label class="checkline">
		<input type="checkbox" bind:checked={form.own_only} data-testid="dl-own-only" />
		<span><b>{t('settings.downloaders.ownOnly')}</b><br /><span class="hint">{t('settings.downloaders.ownOnlyHint')}</span></span>
	</label>
{:else if loadedOutside !== null}
	<label class="checkline">
		<input id="sab-outside" type="checkbox" bind:checked={outsideJobs} data-testid="dl-outside-jobs" />
		<span><b>{t('settings.downloaders.outsideJobs')}</b><br /><span class="hint">{t('settings.downloaders.sabOutsideHint')}</span></span>
	</label>
{/if}
<details class="more" open={form.path_map.length > 0}>
	<summary>{t('settings.downloaders.folderPaths')}</summary>
	<p class="hint">{t('settings.downloaders.folderNamesHint')}</p>
	{#if form.path_map.length}
	<div class="pm-wrap">
		<table class="pm" data-testid="dl-path-table">
			<thead><tr><th scope="col">{t('settings.downloaders.colTheirs', { app: kindWords[form.kind] })}</th><th scope="col">{t('settings.downloaders.colOurs')}</th><th scope="col"><span class="sr-only">{t('settings.downloaders.remove')}</span></th></tr></thead>
			<tbody>
			{#each form.path_map as p, i (i)}
				<tr>
					<td data-label={t('settings.downloaders.colTheirs', { app: kindWords[form.kind] })}><input id="pm-theirs-{i}" class="input mono" bind:value={p.theirs} placeholder="/data/downloads" aria-label={t('settings.downloaders.colTheirs', { app: kindWords[form.kind] })} /></td>
					<td data-label={t('settings.downloaders.colOurs')}>
						<input id="pm-ours-{i}" class="input mono" bind:value={p.ours} placeholder="/downloads" aria-label={t('settings.downloaders.colOurs')} />
						<label class="checkline pm-link">
							<input type="checkbox" bind:checked={p.link} data-testid="pm-link-{i}" />
							<span><b>{t('settings.downloaders.linkPair')}</b><br /><span class="hint">{t('settings.downloaders.linkPairHint')}</span></span>
						</label>
						{#if samePathPair(p)}<p class="hint" data-testid="pm-same-{i}">{t('settings.downloaders.samePair')}</p>{/if}
					</td>
					<td class="pm-x"><Button variant="plain" size="sm" type="button" onclick={(e: MouseEvent) => (form.path_map.splice(i, 1), changed(e.target))} data-testid="pm-remove-{i}">{t('settings.downloaders.remove')}</Button></td>
				</tr>
			{/each}
			</tbody>
		</table>
	</div>
	{/if}
	<Button variant="plain" type="button" onclick={() => form.path_map.push({ theirs: '', ours: '' })}>{t('settings.downloaders.addPair')}</Button>
</details>
{/snippet}

<Sheet bind:open={formOpen} keepTyped title={isNew || !editing ? t('settings.downloaders.add') : t('settings.downloaders.change', { name: editing.name })} placement="center" size="lg" onclose={() => (editing = null)}>
{#if editing}
	<form class="sc-form" use:firstField onsubmit={save} aria-label={isNew ? t('settings.downloaders.add') : t('settings.downloaders.change', { name: editing.name })}>
		<SettingsCard title={isNew ? t('settings.downloaders.add') : t('settings.downloaders.change', { name: editing.name })}>
			{#if isNew}
				<SettingGroup label={t('settings.downloaders.whichApp')}>
					<AppTiles name="kind" groups={kindGroups} value={kindChosen ? form.kind : undefined} onpick={pickKind} />
				</SettingGroup>
			{/if}
			{#if !isNew || kindChosen}
			<Field id="dl-name" label={t('settings.downloaders.name')}>
				<input id="dl-name" class="input" bind:value={form.name} maxlength="80" required />
			</Field>
			<Field id="dl-url" label={t('settings.downloaders.address')} hint={t('settings.downloaders.addressHint')}>
				<input id="dl-url" class="input mono" bind:value={form.url} autocomplete="off" spellcheck="false" required placeholder={addressPlaceholder(form.kind)} />
			</Field>
			{#if form.kind === 'qbittorrent'}
				<Field id="dl-qbit-way" label={t('settings.downloaders.signInWith')}><span data-testid="dl-qbit-way"><SegmentedControl label={t('settings.downloaders.signInWith')} value={qbitWay} onchange={(v: 'key' | 'login') => pickWay(v)} options={[{ value: 'key', label: t('settings.downloaders.apiKeyLabel') }, { value: 'login', label: t('settings.downloaders.userPass') }]} /></span></Field>
			{/if}
			{#if hasUsername(form.kind)}
				{@const qbit = form.kind === 'qbittorrent'}
				<div class="two">
					<Field id="dl-user" label={t('settings.downloaders.username')}>
						<input id="dl-user" class="input" bind:value={form.username} autocomplete="off" required={qbit} data-testid="dl-user" />
						<span class="hint">{qbit ? t('settings.downloaders.qbitUser') : t('settings.downloaders.leaveEmpty', { app: kindWords[form.kind] })}</span>
					</Field>
					<Field id="dl-secret" label={t('settings.downloaders.passwordLabel')}>
						<input id="dl-secret" class="input" type="password" bind:value={form.secret} autocomplete="new-password" required={qbit && isNew} data-testid="dl-secret" />
					</Field>
				</div>
			{:else}
				{@const key = form.kind === 'sabnzbd' || form.kind === 'qbittorrent' || form.kind.startsWith('holyarrs-')}
				<Field id="dl-secret" label={form.kind === 'aria2' || form.kind.startsWith('holyarrs-') ? t('settings.downloaders.secretTokenLabel') : key ? t('settings.downloaders.apiKeyLabel') : t('settings.downloaders.passwordLabel')}>
					<span class="keybox"><input id="dl-secret" class="input" class:mono={key} type="password" bind:value={form.secret} autocomplete="new-password" spellcheck="false" required={isNew && form.kind !== 'aria2' && form.kind !== 'qbittorrent'} data-testid="dl-secret" />{#if form.kind === 'sabnzbd' && /^https?:\/\/[^/]/.test(form.url.trim())}<span class="key-acts"><button type="button" class="key-fetch" onclick={sabFetch} disabled={fetching} aria-busy={fetching} data-testid="dl-key-fetch">{t('welcome.link.fetchKey')}</button><a class="key-get" href={form.url.trim().replace(/\/+$/, '') + '/config/general/'} target="_blank" rel="noopener noreferrer" data-testid="dl-key-page">{t('welcome.link.getKey')}<Icon name="arrowUpRight" size={14} /></a></span>{/if}</span>{#if sabUser !== null}<span class="sablogin"><input class="input" bind:value={sabUser} placeholder={t('settings.downloaders.sabUser')} aria-label={t('settings.downloaders.sabUser')} autocomplete="off" data-testid="dl-sab-user" /><input class="input" type="password" bind:value={sabPass} placeholder={t('settings.downloaders.sabPass')} aria-label={t('settings.downloaders.sabPass')} autocomplete="off" data-testid="dl-sab-pass" /></span>{/if}{#if keyNote}<span class="hint" role="status">{keyNote}</span>{/if}
					<span class="hint">{form.kind.startsWith('holyarrs-') ? 'HOLYARRS_ENGINE_TOKEN' : form.kind === 'sabnzbd' ? t('settings.downloaders.secretSab') : form.kind === 'qbittorrent' ? t('settings.downloaders.secretQbit') : form.kind === 'aria2' ? t('settings.downloaders.secretAria2') : t('settings.downloaders.secretDeluge')} {t('settings.downloaders.secretKept')}</span>
				</Field>
			{/if}
			{#if form.kind === 'deluge'}
				<p class="notice">{t('settings.downloaders.delugeNote')}</p>
			{:else if form.kind === 'rtorrent'}
				<p class="notice">{t('settings.downloaders.rtorrentNote')}</p>
			{:else if form.kind === 'aria2'}
				<p class="notice">{t('settings.downloaders.aria2Note')}</p>
			{/if}
			{#if form.kind === 'qbittorrent'}
				<details class="more"><summary>{t('settings.downloaders.moreOptions')}</summary>{@render moreFields()}</details>
			{:else}
				{@render moreFields()}
			{/if}
			<label class="checkline">
				<input type="checkbox" bind:checked={form.allow_local_network} />
				<span><b>{t('settings.downloaders.local')}</b><br /><span class="hint">{t('settings.downloaders.localHint')}</span></span>
			</label>
			<label class="checkline" class:off={writableLocked}>
				<input type="checkbox" bind:checked={form.writable} disabled={writableLocked} data-testid="dl-form-writable" />
				<span><b>{t('settings.downloaders.writable')}</b><br /><span class="hint">{writableLocked ? t('settings.downloaders.writableLocked') : t('settings.downloaders.writableOff')}</span></span>
			</label>
			{#if seedingFields(form.kind) !== 'none'}
				{@const goals = seedingFields(form.kind) === 'goals'}
				{@const app = kindWords[form.kind]}
				<div data-testid="dl-after-seeding">
					<Field id="dl-completed" label={t('settings.downloaders.completed')} hint={!form.writable ? t('settings.downloaders.seedNeedsWritable') : completedOf(form) === 'remove' ? (goals ? t('settings.downloaders.seedRemoveHintGoal', { app }) : t('settings.downloaders.seedRemoveHint', { app })) : undefined}>
						<select id="dl-completed" class="input" value={completedOf(form)} disabled={!form.writable} onchange={(e) => (form = withCompleted(form, e.currentTarget.value as Completed))} data-testid="dl-completed">
							<option value="remove">{t('settings.downloaders.completedRemove')}</option>
							{#if form.kind === 'qbittorrent'}<option value="hide">{t('settings.downloaders.completedHide')}</option>{/if}
							<option value="keep">{t('settings.downloaders.completedKeep')}</option>
						</select>
					</Field>
					{#if form.seed_remove && form.writable}
						{#if goals}
								<Field id="dl-seed-ratio" label={t('settings.downloaders.seedRatio')} hint={t('settings.downloaders.seedRatioHint', { app })}>
										<input id="dl-seed-ratio" class="input" type="number" min="0" step="any" inputmode="decimal" bind:value={form.seed_ratio} />
									</Field>
									<Field id="dl-seed-hours" label={t('settings.downloaders.seedHours')} hint={t('settings.downloaders.seedHoursHint')} unit={t('health.unit.hours')}>
										<input id="dl-seed-hours" class="input" type="number" min="0" step="any" inputmode="decimal" bind:value={form.seed_hours} />
									</Field>
							{/if}
							<label class="checkline">
								<input type="checkbox" bind:checked={form.seed_delete_files} data-testid="dl-seed-delete" />
								<span><b>{t('settings.downloaders.seedDelete')}</b><br /><span class="hint">{t('settings.downloaders.seedDeleteHint')}</span></span>
							</label>
					{/if}
				</div>
			{:else if clearsAfterImport(form.kind)}
				<SettingGroup label={t('settings.downloaders.afterImport')} testid="dl-after-import">
					<label class="checkline" class:off={!form.writable}>
						<input type="checkbox" bind:checked={form.clear_finished} disabled={!form.writable} data-testid="dl-clear-finished" />
						<span><b>{t('settings.downloaders.clearFinished')}</b><br /><span class="hint">{!form.writable ? t('settings.downloaders.seedNeedsWritable') : t('settings.downloaders.clearFinishedHint', { app: kindWords[form.kind] })}</span></span>
					</label>
				</SettingGroup>
			{/if}
			{/if}
			{#if formError}<p class="form-error" role="alert">{formError}</p>{/if}
			<FormActions save={!isNew || kindChosen ? t('settings.downloaders.save') : undefined} disabled={!form.name.trim() || !form.url.trim()} {busy} oncancel={() => (formOpen = false)} cancelLabel={t('settings.downloaders.cancel')}>
				{#snippet start()}
					{#if !isNew && editing}{@const cur = editing}<Button variant="secondary" type="button" disabled={testing === cur.id} aria-busy={testing === cur.id} onclick={() => test(cur, testBody(form, cur))} data-testid="dl-form-test">{t('settings.downloaders.test')}</Button>{/if}
					{#if !isNew && editing && results[editing.id]}{@const r = results[editing.id]}<TestTag ok={r.ok} text={r.text} app={kindWords[editing.kind]} />{#if !r.ok}<span class="small bad-text">{r.text}</span>{/if}{/if}
				{/snippet}
			</FormActions>
		</SettingsCard>
	</form>
{/if}
</Sheet>

{#if !handling}
{#if !loaded}
	<SkSettings rows={1} />
{:else if error && !listOk}
	<LoadError hasData={false} message={error} onretry={() => { load(); if (setLoadError) loadSettings(); }} />
{:else if list.length === 0}
	<EmptyState icon="downloader" title={t('settings.downloaders.none')} text={t('settings.downloaders.noneText')} action={{ label: t('settings.downloaders.add'), onclick: startAdd, icon: 'plus' }} />
{:else}
	{#if error}<LoadError hasData={true} message={error} onretry={load} />{/if}
	<ul class="fl item-cards">
		{#each list as d (d.id)}
			<li class="dl item-card" data-testid="downloader">
				<div class="main" title={t('settings.downloaders.rowTitle', { host: hostOf(d.url), priority: d.priority, category: d.category })}>
					<span class="ic"><Icon name={d.protocol === 'usenet' ? 'usenet' : d.protocol === 'torrent' ? 'torrent' : 'plug'} size={20} /></span>
					<div class="grow">
						<div class="top">
							<span class="name">{d.name}</span>
							{#if results[d.id]}<TestTag ok={results[d.id].ok} text={results[d.id].text} app={kindWords[d.kind]} testid="downloader-version" />{/if}
						</div>
						<div class="sub">{kindWords[d.kind]} · {d.protocol === 'direct' ? 'HTTP / HTTPS' : d.protocol === 'soulseek' ? 'Soulseek' : d.protocol === 'usenet' ? t('settings.downloaders.usenetWord') : d.protocol === 'torrent' ? t('settings.downloaders.torrentsWord') : d.protocol}</div>
						<div class="sr-only">{hostOf(d.url)} · 
							{t('settings.downloaders.priorityCategory', { priority: d.priority, category: d.category })}
							{#if d.tags?.length}{' · '}<span data-testid="downloader-tags">{t('settings.downloaders.tagsList', { tags: d.tags.join(', ') })}</span>{/if}
							{#if d.allow_local_network}{' · '}{t('settings.downloaders.mayReach')}{/if}
							· {d.writable && !d.writable_locked ? t('settings.downloaders.canChange') : d.writable_locked ? t('settings.downloaders.readOnly') : t('settings.downloaders.handsOff')}
						</div>
					</div>
					<div class="num" title={d.checked_at ? t('settings.downloaders.checked', { ago: ago(d.checked_at) }) : undefined}>{#if d.active_downloads > 0}<b>{d.active_downloads}</b><small>{t('settings.downloaders.active')}</small>{/if}</div>
					{#if d.health.state === 'working'}<span class="st"><span class="sr-only" data-testid="downloader-state">{healthLabel(d.health)}</span></span>{:else}<span class="st {healthTone(d.health.state)}"><i></i><span data-testid="downloader-state">{healthLabel(d.health)}</span></span>{/if}
				</div>
				{#if d.health.text && !(results[d.id] && !results[d.id].ok)}<p class="note" class:bad-text={d.health.state !== 'working' && d.health.state !== 'paused'} data-testid="downloader-text">{serverWords(d.health.text)}</p>{/if}
				{#if results[d.id] && !results[d.id].ok}
					<p class="note bad-text" role="status" data-testid="downloader-test">{serverWords(results[d.id].text)}<ConnectHelp text={results[d.id].text} /></p>
					{#if results[d.id].category}<MissingCategory id={d.id} name={results[d.id].category!} app={kindWords[d.kind]} canMake={!!results[d.id].can_make} makeOff={!!results[d.id].make_off} onmade={() => test(d)} />{/if}
				{/if}
				{#if pendingAttempts(attempts[d.id]).length > 0}
					<section class="notice bad attempt-review" aria-label={t('settings.downloaders.needsDecision')} data-testid="downloader-attempts">
						<h3 class="h3">{t('settings.downloaders.checkArrived')}</h3>
						<p class="small">{t('settings.downloaders.couldNotConfirm', { app: kindWords[d.kind] })}</p>
						{#each pendingAttempts(attempts[d.id]) as attempt (attempt.id)}
							<div class="attempt-row">
								<p class="small">{t('settings.downloaders.sendLine', { release: attempt.release_name || t('settings.downloaders.releaseNumber', { id: attempt.release_id }), ago: ago(attempt.created_at) })}</p>
								<Button variant="plain" type="button" disabled={abandoning === attempt.id} aria-busy={abandoning === attempt.id} onclick={() => abandonAttempt(d, attempt)}>{t('settings.downloaders.giveUp')}</Button>
							</div>
						{/each}
						<p class="xs muted">{t('settings.downloaders.wontRetry', { app: kindWords[d.kind] })}</p>
					</section>
				{:else if attemptErrors[d.id]}
					<p class="note bad-text" role="status">{t('settings.downloaders.couldNotCheck', { error: attemptErrors[d.id] })}</p>
				{/if}
				<div class="acts item-acts">
					<Button variant="secondary" size="sm" type="button" disabled={testing === d.id} aria-busy={testing === d.id} onclick={() => test(d)}>{t('settings.downloaders.test')}</Button>
					{#if d.health.state === 'paused'}
						<Button variant="secondary" size="sm" type="button" onclick={() => setPaused(d, false)}>{t('settings.downloaders.resume')}</Button>
					{:else}
						<Button variant="secondary" size="sm" type="button" onclick={() => setPaused(d, true)}>{t('settings.downloaders.pause')}</Button>
					{/if}
					<Button variant="secondary" size="sm" type="button" onclick={() => startChange(d)}>{t('settings.downloaders.changeButton')}</Button>
					<Button variant="secondary" size="sm" type="button" onclick={() => remove(d)} aria-label={t('settings.downloaders.removeName', { name: d.name })}>{t('settings.downloaders.remove')}</Button>
				</div>
			</li>
		{/each}
	</ul>
{/if}
{/if}

{#if handling}
{#if !saved || !loaded}
	{#if setLoadError && error && !listOk}
		<!-- the list's error above already offers one retry for both -->
	{:else if setLoadError}
		<div class="settings"><LoadError hasData={false} message={setLoadError} onretry={loadSettings} busy={setLoading} /></div>
	{:else}
		<div class="settings"><SkSettings rows={2} /></div>
	{/if}
{:else}
<form class="sc-form settings" id="wrong-form" onsubmit={saveSettings} aria-labelledby="h-wrong">
	<span id="h-wrong" class="sr-only">{t('settings.downloaders.wrong')}</span>
	<SettingsCard id="auto-card" title={t('settings.downloaders.auto')}>
		<label class="checkline">
			<input id="auto-downloads" type="checkbox" bind:checked={settings.auto_downloads} />
			<span><b>{t('settings.downloaders.autoGrab')}</b><br /><span class="hint">{t('settings.downloaders.autoGrabHint')}</span></span>
		</label>
		{#if kinds.pack}
			<label class="checkline">
				<input id="pack-episodes" type="checkbox" bind:checked={settings.pack_episodes} />
				<span><b>{t('settings.downloaders.packEpisodes')}</b><br /><span class="hint">{t('settings.downloaders.packEpisodesHint')}</span></span>
			</label>
		{/if}
	</SettingsCard>
	<SettingsCard id="wrong-card" title={t('settings.downloaders.wrong')} advancedName={t('settings.downloaders.wrongAdvanced')}>
		<label class="checkline">
			<input id="remove-failed" type="checkbox" bind:checked={settings.remove_failed} />
			<span><b>{t('settings.downloaders.removeFailedDl')}</b><br /><span class="hint">{t('settings.downloaders.removeFailedHint')}</span></span>
		</label>
		{#if settings.remove_failed && kinds.torrent}
			<label class="checkline">
				<input id="remove-stalled" type="checkbox" bind:checked={settings.remove_stalled} />
				<span><b>{t('settings.downloaders.removeStalled')}</b><br /><span class="hint">{t('settings.downloaders.removeStalledHint')}</span></span>
			</label>
		{/if}
		<FailedNothingField bind:value={settings.failed_nothing_passes} />
		<label class="checkline">
			<input id="auto-add" type="checkbox" bind:checked={settings.downloads_auto_add} />
			<span><b>{t('settings.downloaders.autoAdd')}</b><br /><span class="hint">{t('settings.downloaders.autoAddHint')}</span></span>
		</label>
		<label class="checkline">
			<input id="auto-import" type="checkbox" bind:checked={settings.downloads_auto_import} />
			<span><b>{t('settings.downloaders.autoImport')}</b><br /><span class="hint">{t('settings.downloaders.autoImportHint')}</span></span>
		</label>
		<SettingGroup label={t('settings.downloaders.whenRemove')} id="remove-defaults">
			<Field id="st-rm-client" label={t('downloads.rm.inClient')}>
				<select id="st-rm-client" class="input" bind:value={settings.remove_in_client}>
					<option value="remove">{t('downloads.rm.removeIt')}</option>
					<option value="leave">{t('downloads.rm.leaveIt')}</option>
				</select>
			</Field>
			<Field id="st-rm-release" label={t('downloads.rm.thisRelease')}>
				<select id="st-rm-release" class="input" bind:value={settings.remove_release}>
					<option value="search">{t('downloads.rm.blockSearch')}</option>
					<option value="block">{t('downloads.rm.blockOnly')}</option>
					<option value="keep">{t('downloads.rm.noBlock')}</option>
				</select>
			</Field>
		</SettingGroup>
		{#if kinds.wait}
		<SettingGroup label={t('settings.downloaders.waitTitle')} id="wait-rule">
			<Field id="st-prefer" label={t('settings.downloaders.prefer')}>
				<select id="st-prefer" class="input" bind:value={settings.prefer_kind}>
					<option value="either">{t('settings.downloaders.preferNone')}</option>
					<option value="usenet">{t('settings.downloaders.preferUsenet')}</option>
					<option value="torrent">{t('settings.downloaders.preferTorrent')}</option>
				</select>
			</Field>
			<Field id="st-wait-other" label={t('settings.downloaders.waitOther')} hint={t('settings.downloaders.waitOtherHint')} unit={t('health.unit.minutes')}>
				<input id="st-wait-other" class="input" type="number" min="0" max="10080" step="1" bind:value={settings.wait_other_minutes} disabled={settings.prefer_kind === 'either'} aria-describedby="st-wait-other-hint" />
			</Field>
		</SettingGroup>
		{/if}
		{#snippet advanced()}
			<StallFields bind:this={stallFields} bind:after={settings.stalled_after_hours} bind:act={settings.stalled_act_hours} savedAct={saved ? (JSON.parse(saved) as DownloaderSettings).stalled_act_hours : undefined} />
			{#if kinds.torrent}
			<label class="checkline">
				<input id="dead-rule" type="checkbox" checked={deadOn} onchange={(e) => setDead(e.currentTarget.checked)} />
				<span><b>{t('settings.downloaders.deadRule')}</b><br /><span class="hint">{t('settings.downloaders.deadRuleHint')}</span></span>
			</label>
			{#if deadOn}
					<Field id="st-dead-min" label={t('settings.downloaders.deadMinutes')} hint={t('settings.downloaders.deadMinutesHint')} unit={t('health.unit.minutes')}>
						<input id="st-dead-min" class="input" type="number" min="0" max="1440" step="1" bind:value={settings.dead_metadata_minutes} aria-describedby="st-dead-min-hint" />
					</Field>
						<Field id="st-crawl-kbps" label={t('settings.downloaders.crawlKbps')} unit={t('settings.downloaders.unitKbps')}>
							<input id="st-crawl-kbps" class="input" type="number" min="0" max="100000" step="1" bind:value={settings.crawl_kbps} />
						</Field>
						<Field id="st-crawl-hours" label={t('settings.downloaders.crawlHours')} unit={t('health.unit.hours')}>
							<input id="st-crawl-hours" class="input" type="number" min="0" max="168" step="1" bind:value={settings.crawl_hours} />
						</Field>
					<p class="hint">{t('settings.downloaders.crawlHint')}</p>
			{/if}
			{/if}
			<label class="checkline">
				<input id="replace-removed" type="checkbox" bind:checked={settings.replace_vanished} />
				<span><b>{t('settings.downloaders.replace')}</b><br /><span class="hint">{t('settings.downloaders.replaceHint')}</span></span>
			</label>
			<label class="checkline">
				<input id="try-next-dl" type="checkbox" bind:checked={settings.try_next_downloader} />
				<span><b>{t('settings.downloaders.tryNextDl')}</b><br /><span class="hint">{t('settings.downloaders.tryNextDlHint')}</span></span>
			</label>
		{/snippet}
	</SettingsCard>
	{#if settings.unpack_space && list.length}<UnpackSpace bind:space={settings.unpack_space} {list} />{/if}
	{#if setError}<p class="form-error" role="alert">{setError}</p>{/if}
</form>
<SaveBar {dirty} form="wrong-form" saving={setBusy} ondiscard={() => ((settings = JSON.parse(saved)), stallFields?.clear())} />
{/if}
{/if}

<style>
	.list {
		display: flex;
		flex-direction: column;
		gap: var(--s-3);
		margin-top: var(--s-4);
	}
	.pm-wrap { overflow-x: auto; margin-top: var(--s-3); border-radius: var(--r-card); box-shadow: 0 0 0 1px var(--line); }
	.pm { width: 100%; border-collapse: separate; border-spacing: 0; font: var(--t-callout); }
	.pm th { padding: 9px 12px; color: var(--text-muted); font: var(--t-footnote); font-weight: 600; text-align: start; border-bottom: 1px solid var(--line); white-space: nowrap; }
	.pm td { padding: 8px 12px; border-bottom: 1px solid var(--line); vertical-align: top; }
	.pm tbody tr:last-child td { border-bottom: 0; }
	.pm .pm-x { width: 1%; text-align: end; }
	.pm .pm-link { margin-top: 8px; }
	@media (max-width: 600px) {
		.pm thead { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); }
		.pm, .pm tbody, .pm tr, .pm td { display: block; width: 100%; box-sizing: border-box; }
		.pm tr { padding: 10px 12px; border-bottom: 1px solid var(--line); }
		.pm tbody tr:last-child { border-bottom: 0; }
		.pm td { border: 0; padding: 4px 0; }
		.pm td[data-label]::before { content: attr(data-label); display: block; margin-bottom: 4px; color: var(--text-muted); font: var(--t-footnote); }
		.pm .pm-x { width: auto; text-align: start; }
	}
	.head {
		display: flex;
		align-items: center;
		gap: var(--s-3);
	}
	.ic {
		width: 40px;
		height: 40px;
		display: grid;
		place-items: center;
		border-radius: var(--r-btn);
		background: var(--surface-3);
		flex: none;
	}
	.grow {
		min-width: 0;
		flex: 1;
	}
	.actions {
		margin-top: var(--s-3);
		flex-wrap: wrap;
	}
	.attempt-review {
		display: block;
		margin-top: var(--s-3);
	}
	.attempt-row {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: var(--s-3);
		margin-top: var(--s-2);
	}
	.kinds {
		flex-wrap: wrap;
		gap: var(--s-4);
	}
	.bad-text {
		color: var(--fail-text);
	}
	.ok-text {
		color: var(--ok-text, inherit);
	}
	@media (max-width: 600px) {
		.attempt-row {
			align-items: stretch;
			flex-direction: column;
		}
	}

	/* The list: one glass sheet, one row per Downloader (the Library folders pattern). */
	.fl { list-style: none; margin: 0; padding: 0; border: var(--sheet-edge); border-radius: var(--sheet-r); background: var(--sheet-bg);  box-shadow: var(--sheet-shadow); overflow: hidden; }
				/* A card's head: the kind's mark, the name with what it is under it, then its state at the end; the active count on a line of its own. */
	.main { display: grid; grid-template-columns: 34px minmax(0, 1fr) auto; grid-template-areas: 'ic grow st' 'num num num'; align-items: center; column-gap: 12px; row-gap: 6px; }
	.main > .ic { grid-area: ic; } .main > .grow { grid-area: grow; } .main > .st { grid-area: st; } .main > .num { grid-area: num; justify-self: start; }
	.main > .num:empty { display: none; }
	/* A neutral tile: the app's accent is red, which would read as a warning here. */
	.dl .ic { width: 34px; height: 34px; display: grid; place-items: center; border-radius: calc(10px * var(--radius-scale, 1)); background: var(--surface-2); color: var(--text); }
	.top { display: flex; align-items: center; gap: 8px; min-width: 0; }
	.name { font: 600 15px/1.3 var(--font-ui); letter-spacing: -0.01em; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.sub { margin-top: 3px; color: var(--text-muted); font: 400 13px/1.3 var(--font-ui); min-width: 0; overflow: clip visible; text-overflow: ellipsis; white-space: nowrap; }
	.facts { margin-top: 2px; color: var(--text-muted); font: 400 12px/1.35 var(--font-ui); }
	.num { display: flex; justify-content: flex-start; min-width: 0; align-items: baseline; gap: 4px; white-space: nowrap; font-variant-numeric: tabular-nums; }
	.num b { font: 600 15px/1 var(--font-ui); } .num small { color: var(--text-muted); font: 400 12px/1 var(--font-ui); }
	.st { display: inline-flex; align-items: center; gap: 6px; color: var(--text-muted); font: 500 12px/1 var(--font-ui); white-space: nowrap; }
	.st i { width: 7px; height: 7px; border-radius: 50%; background: var(--text-faint); }
	.st.ok i { background: var(--ok); box-shadow: 0 0 0 3px color-mix(in srgb, var(--ok) 18%, transparent); }
	.st.wait i { background: var(--wait); box-shadow: 0 0 0 3px color-mix(in srgb, var(--wait) 22%, transparent); }
	.st.fail i, .st.bad i { background: var(--fail); box-shadow: 0 0 0 3px color-mix(in srgb, var(--fail) 22%, transparent); }
	/* Always shown: on a narrow sheet the buttons wrap instead of running past its clipped edge. */
	.acts { display: flex; flex-wrap: wrap; justify-content: flex-end; align-items: center; gap: 6px; min-width: 0; }
	@media (hover: hover) and (min-width: 761px) {
		.dl { position: relative; }
	}
	.note { margin: 0; font: 400 13px/1.35 var(--font-ui); color: var(--text-muted); }
	.dl .attempt-review { margin: 2px 0 0; }
	@media (max-width: 760px) {
		.top { flex-wrap: wrap; row-gap: 4px; } .name { white-space: normal; overflow-wrap: anywhere; }
	}
	.keybox { position: relative; display: block; width: 100%; }
	.keybox .input { width: 100%; box-sizing: border-box; }
	.sablogin { display: grid; grid-template-columns: 1fr 1fr; gap: 8px; margin-top: 8px; }
	.keybox:has(.key-acts) .input { padding-inline-end: 200px; }
	.key-acts { position: absolute; inset-inline-end: 6px; top: 5px; bottom: 5px; display: flex; gap: 6px; }
	.key-fetch, .key-get { display: inline-flex; align-items: center; gap: 4px; padding: 0 12px; border-radius: var(--r-btn); font: 600 13px/1 var(--font-ui); white-space: nowrap; }
	.key-fetch { border: 1px solid var(--line); background: var(--surface-2); color: inherit; cursor: pointer; } .key-get { background: var(--accent); color: var(--on-accent, #fff); text-decoration: none; }
</style>
