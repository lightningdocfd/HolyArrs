<script lang="ts">
	import { changed, firstField, formOpenings } from '#lib/ui/sheet-form.ts';
	import { ask } from '#lib/ui/ask.svelte.ts';
	import { appLocale, t } from '#lib/core/i18n/i18n.svelte.ts';
	import { serverWords } from '#lib/core/i18n/server-words.ts';
	import { SkSettings } from '#lib/ui/sk/index.ts';
	import Field from '#lib/ui/Field.svelte';
	import ConnectHelp from '#lib/ui/ConnectHelp.svelte';
	import SettingsCard from '#lib/ui/SettingsCard.svelte';
	import PageHeader from '#lib/ui/PageHeader.svelte';
	import Button from '#lib/ui/Button.svelte';
	import FormActions from '#lib/ui/FormActions.svelte';
	import { AppTiles } from '#lib/downloads/index.ts';
	import Sheet from '#lib/ui/Sheet.svelte';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import LoadError from '#lib/ui/LoadError.svelte';
	import Icon from '#lib/ui/Icon.svelte';
	import IconButton from '#lib/ui/IconButton.svelte';
	import TestTag from '#lib/ui/TestTag.svelte';
	import { OwnedLibraries, PlexServerPick, ReadLibraries, TautulliImport, monitorsPlayback, ownsKind, setPlaybackSources, serverKindGroups, blankServer, type MediaServerPath, type MediaServerView } from '#lib/mediaservers/index.ts';
	import { to } from '#lib/core/paths.ts';
	import { onMount, tick } from 'svelte';
	import { api } from '#lib/core/api.ts';
	import { recheckSettingsStatus } from '#lib/alerts/index.ts';
	import { plainMessage as message } from '#lib/core/settings.ts';
	import { ago } from '#lib/core/format.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import { session } from '#lib/core/session.svelte.ts';
	import { langChoices } from '#lib/subtitles/index.ts';
	import { servesAs, type Plugin, type PluginOverview } from '#lib/plugins/index.ts';

	type Kind = MediaServerView['kind'];
	const kindWord: Record<Kind, string> = { plex: 'Plex', jellyfin: 'Jellyfin', emby: 'Emby', subsonic: 'Navidrome / Subsonic', kodi: 'Kodi', silo: 'Silo', plugin: '' };
	// A plugin's server reads "From a plugin" in the page's language.
	const kindName = (k: Kind) => (k === 'plugin' ? t('plugins.fromPlugin') : kindWord[k]);
	const portHint: Record<Kind, string> = { plex: 'http://192.168.1.10:32400', jellyfin: 'http://192.168.1.10:8096', emby: 'http://192.168.1.10:8096', subsonic: 'http://192.168.1.10:4533', kodi: 'http://192.168.1.10:8080', silo: 'http://192.168.1.10:8090', plugin: '' };

	let servers = $state<MediaServerView[]>([]);
	let loaded = $state(false);
	let hasData = $state(false);
	let error = $state('');
	let editing = $state<MediaServerView | null>(null);
	let formOpen = $state(false); // `editing` is let go only once the sheet has closed
	const forms = formOpenings(() => formOpen, () => [form, paths]);
	// Counts saved changes: the library lists on the cards close, so they are read again from the server as it is now.
	let changes = $state(0);
	let isNew = $state(false);
	let kindChosen = $state(false);
	const kindGroups = $derived(serverKindGroups());
	function pickKind(k: Kind) {
		form.kind = k;
		kindChosen = true;
	}
	let form = $state(blankServer());
	let busy = $state(false);
	let formError = $state('');
	let testing = $state(0);
	// The last Test of each server, shown as a tag on its card.
	let results = $state<Record<number, { ok: boolean; text: string; extra?: string; hover?: string }>>({});

	async function load() {
		try {
			servers = (await api.get<{ media_servers: MediaServerView[] }>('/media-servers')).media_servers;
			if (isOwner) setPlaybackSources(servers);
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
		if (isOwner) {
			void loadWatch();
			void loadLabels();
			void loadArtwork();
			void loadTracks();
		}
	});

	// Default tracks: owner only, shown once a Plex, Jellyfin or Emby server is linked.
	type TrackSettings = { enabled: boolean; audio: string[]; subtitles: string[] };
	type Lang = { code: string; name: string };
	let tracks = $state<TrackSettings | null>(null);
	let trackForm = $state<TrackSettings>({ enabled: false, audio: [], subtitles: [] });
	let trackLangs = $state<Lang[]>([]);
	let trackBusy = $state(false);
	const MAX_TRACK_LANGS = 5;
	const hasTrackServer = $derived(servers.some((m) => m.kind === 'plex' || m.kind === 'jellyfin' || m.kind === 'emby'));
	const tracksChanged = $derived(!!tracks && JSON.stringify(tracks) !== JSON.stringify(trackForm));
	function langWord(code: string): string {
		if (code === 'off') return t('settings.mediaServers.tracksOff');
		const fallback = trackLangs.find((l) => l.code === code)?.name ?? code;
		try {
			return new Intl.DisplayNames([appLocale() ?? 'en'], { type: 'language' }).of(code === 'zh-yue' ? 'yue' : code) ?? fallback;
		} catch {
			return fallback;
		}
	}
	async function loadTracks() {
		try {
			const [s, l] = await Promise.all([api.get<TrackSettings>('/settings/default-tracks'), api.get<{ languages: Lang[] }>('/subtitles/languages')]);
			trackLangs = langChoices(l.languages);
			tracks = s;
			trackForm = { enabled: s.enabled, audio: [...s.audio], subtitles: [...s.subtitles] };
		} catch {
			tracks = null;
		}
	}
	// The next language not in the list yet, so Add never repeats one.
	function addTrackLang(which: 'audio' | 'subtitles') {
		const list = trackForm[which];
		const page = (document.documentElement.lang || 'en').split('-')[0];
		const next = [page, 'en', 'es', 'fr', 'de', 'it', 'pt', 'ja', 'ko', 'zh', ...trackLangs.map((l) => l.code)].find((c) => trackLangs.some((l) => l.code === c) && !list.includes(c));
		if (next) trackForm[which] = [...list, next];
	}
	function moveTrackLang(which: 'audio' | 'subtitles', i: number, by: number) {
		const list = [...trackForm[which]];
		const j = i + by;
		if (j < 0 || j >= list.length) return;
		[list[i], list[j]] = [list[j], list[i]];
		trackForm[which] = list;
	}
	async function saveTracks(e: SubmitEvent) {
		e.preventDefault();
		trackBusy = true;
		try {
			const s = await api.put<TrackSettings>('/settings/default-tracks', trackForm);
			tracks = s;
			trackForm = { enabled: s.enabled, audio: [...s.audio], subtitles: [...s.subtitles] };
			toasts.push(t('settings.mediaServers.tracksSaved'), 'ok', s.enabled ? { body: t('settings.mediaServers.tracksSavedBody') } : undefined);
		} catch (err) {
			toasts.push(t('settings.mediaServers.tracksFailed'), 'fail', { body: message(err) });
		} finally {
			trackBusy = false;
		}
	}

	// Plex labels: owner only, shown once a Plex server is linked.
	type LabelSettings = { enabled: boolean; label: string; askers: boolean };
	let labels = $state<LabelSettings | null>(null);
	let labelForm = $state<LabelSettings>({ enabled: false, label: 'holyarrs', askers: false });
	let labelBusy = $state(false);
	let labelRunBusy = $state(false);
	const hasPlex = $derived(servers.some((m) => m.kind === 'plex'));
	const labelsChanged = $derived(!!labels && (labels.enabled !== labelForm.enabled || labels.label !== labelForm.label.trim() || labels.askers !== labelForm.askers));
	async function loadLabels() {
		try {
			labels = await api.get<LabelSettings>('/settings/plex-labels');
			labelForm = { ...labels };
		} catch {
			labels = null;
		}
	}
	async function saveLabels(e: SubmitEvent) {
		e.preventDefault();
		labelBusy = true;
		try {
			labels = await api.put<LabelSettings>('/settings/plex-labels', { ...labelForm, label: labelForm.label.trim() });
			labelForm = { ...labels };
			toasts.push(t('settings.mediaServers.labelSaved'), 'ok');
		} catch (err) {
			toasts.push(t('settings.mediaServers.labelFailed'), 'fail', { body: message(err) });
		} finally {
			labelBusy = false;
		}
	}
	async function runLabels() {
		labelRunBusy = true;
		try {
			await api.post('/settings/plex-labels/run');
			toasts.push(t('settings.mediaServers.labelExistingStarted'), 'ok');
		} catch (err) {
			toasts.push(t('settings.mediaServers.labelExistingFailed'), 'fail', { body: message(err) });
		} finally {
			labelRunBusy = false;
		}
	}

	// Posters and artwork: owner only, shown once a Plex server is linked.
	type ArtworkMode = 'off' | 'from_plex' | 'to_plex';
	let artwork = $state<ArtworkMode | null>(null);
	let artworkPick = $state<ArtworkMode>('off');
	let artworkBusy = $state(false);
	async function loadArtwork() {
		try {
			artwork = (await api.get<{ mode: ArtworkMode }>('/settings/plex-artwork')).mode;
			artworkPick = artwork;
		} catch {
			artwork = null;
		}
	}
	async function saveArtwork(e: SubmitEvent) {
		e.preventDefault();
		// Sending to Plex replaces pictures there, so it asks first.
		if (artworkPick === 'to_plex' && !(await ask(t('settings.mediaServers.artworkConfirm'), { yes: t('settings.mediaServers.artworkConfirmYes'), danger: true }))) return;
		artworkBusy = true;
		try {
			artwork = (await api.put<{ mode: ArtworkMode }>('/settings/plex-artwork', { mode: artworkPick })).mode;
			toasts.push(t('settings.mediaServers.artworkSaved'), 'ok', artwork === 'off' ? undefined : { body: t('settings.mediaServers.artworkSavedBody') });
		} catch (err) {
			toasts.push(t('settings.mediaServers.artworkFailed'), 'fail', { body: message(err) });
		} finally {
			artworkBusy = false;
		}
	}

	// Read watch history: owner only. Turning it off deletes what was read, so it asks first.
	const isOwner = $derived(session.s.role === 'owner');
	const playbackServers = $derived(servers.filter((m) => monitorsPlayback(m.kind)));
	let playbackBusy = $state<number | null>(null);

	async function setPlayback(m: MediaServerView, e: Event) {
		const box = e.currentTarget;
		if (!(box instanceof HTMLInputElement)) return;
		const enabled = box.checked;
		playbackBusy = m.id;
		try {
			await api.put(`/media-servers/${m.id}/playback`, { enabled });
			servers = servers.map((server) => server.id === m.id ? { ...server, monitor_playback: enabled } : server);
			setPlaybackSources(servers);
		} catch (err) {
			box.checked = !enabled;
			toasts.push(message(err), 'fail');
		} finally {
			playbackBusy = null;
		}
	}

	async function clearPlayback(m: MediaServerView) {
		const label = t('settings.mediaServers.playback.clear');
		const confirmed = await ask(t('settings.mediaServers.playback.clearConfirm'), { yes: label, danger: true });
		if (!confirmed) return;
		playbackBusy = m.id;
		try {
			await api.del(`/media-servers/${m.id}/playback`);
		} catch (err) {
			toasts.push(message(err), 'fail');
		} finally {
			playbackBusy = null;
		}
	}
	let watchOn = $state<boolean | null>(null);
	let watchBusy = $state(false);
	async function loadWatch() {
		try {
			watchOn = (await api.get<{ enabled: boolean }>('/settings/watch-history')).enabled;
		} catch {
			watchOn = null;
		}
	}
	async function setWatch(e: Event) {
		const box = e.currentTarget as HTMLInputElement;
		const want = box.checked;
		if (!want && !(await ask(t('settings.mediaServers.watchConfirmOff'), { yes: t('ui.ask.turnOff'), danger: true }))) {
			box.checked = true;
			return;
		}
		watchBusy = true;
		try {
			await api.put('/settings/watch-history', { enabled: want });
			watchOn = want;
			toasts.push(want ? t('settings.mediaServers.watchTurnedOn') : t('settings.mediaServers.watchTurnedOff'), 'ok');
		} catch (err) {
			box.checked = !want;
			toasts.push(t('settings.mediaServers.watchFailed'), 'fail', { body: message(err) });
		} finally {
			watchBusy = false;
		}
	}

	// From a plugin: the installed plugins allowed to act as a media server, loaded when that kind is picked.
	let providers = $state<Plugin[] | null>(null);
	let pluginPick = $state('');
	$effect(() => {
		if (isNew && form.kind === 'plugin' && providers === null) {
			providers = [];
			void api.get<PluginOverview>('/plugins').then(
				(ov) => (providers = (ov.plugins ?? []).filter((p) => servesAs(p, 'mediaserver'))),
				() => (providers = [])
			);
		}
	});
	function pickPlugin() {
		const p = providers?.find((x) => x.id === pluginPick);
		form.url = p ? `plugin://${p.id}` : '';
		if (p && !form.name.trim()) form.name = p.name ?? p.id;
	}

	const emptyPath = (): MediaServerPath => ({ path_from: '', path_to: '' });
	let paths = $state([emptyPath()]);

	function serverPaths(m: MediaServerView): MediaServerPath[] {
		const first = m.path_from ? [{ path_from: m.path_from, path_to: m.path_to }] : [];
		return [...first, ...(m.extra_path_mappings ?? [])];
	}

	async function changePaths(remove?: number) {
		if (remove === undefined) paths.push(emptyPath());
		else paths.splice(remove, 1);
		if (!paths.length) paths.push(emptyPath());
		await tick();
		const focus = Math.min(remove ?? paths.length - 1, paths.length - 1);
		document.getElementById(`ms-from-${focus}`)?.focus();
	}

	function startAdd() {
		forms.opened();
		busy = false;
		isNew = formOpen = true;
		kindChosen = false;
		editing = { ...blankServer(), ...emptyPath(), id: 0 } as MediaServerView;
		form = blankServer();
		paths = [emptyPath()];
		pluginPick = '';
		providers = null;
		formError = '';
	}

	function startChange(m: MediaServerView) {
		forms.opened();
		busy = false;
		isNew = false;
		editing = m;
		paths = serverPaths(m).map((pair) => ({ ...pair }));
		if (!paths.length) paths.push(emptyPath());
		const { monitor_playback: _monitor, ...server } = m;
		form = { ...server, token: '', username: '', use_plex_sign_in: false }; // Empty keeps the stored token.
		formError = '';
		formOpen = true;
	}

	async function save(e: SubmitEvent) {
		e.preventDefault();
		if (!formOpen) return;
		busy = true;
		formError = '';
		const saved = editing?.id;
		const sent = forms.sent();
		const name = form.name;
		try {
			const rows = paths.filter((p) => p.path_from.trim() || p.path_to.trim()); // a blank row counts as none
			const [first = emptyPath(), ...extra_path_mappings] = isNew && form.kind === 'subsonic' ? [] : rows;
			const data = { ...form, ...first, extra_path_mappings };
			// The Plex sign-in stands in for the token only for a picked Plex server.
			if (isNew) await api.post('/media-servers', { ...data, use_plex_sign_in: form.kind === 'plex' && form.use_plex_sign_in });
			else {
				await api.put(`/media-servers/${editing!.id}`, data);
				results = Object.fromEntries(Object.entries(results).filter(([k]) => Number(k) !== saved));
				changes++;
			}
			toasts.push(t('settings.mediaServers.saved', { name }), 'ok');
			if (sent.shown()) formOpen = false;
			await load();
			// The same one opened again before the answer: show what was saved, not what was there before.
			const now = servers.find((m) => m.id === saved);
			if (now && !busy && editing?.id === now.id && sent.reopened()) startChange(now);
			// The error on the card is from before this change: look again.
			const failing = servers.find((m) => m.id === saved && m.enabled && m.last_error);
			if (failing) void test(failing);
			void recheckSettingsStatus();
		} catch (err) {
			if (sent.shown()) formError = message(err);
			else toasts.push(t('ui.form.saveFailed', { name }), 'fail', { body: message(err) });
		} finally {
			if (sent.latest()) busy = false;
		}
	}

	async function test(m: MediaServerView) {
		testing = m.id;
		try {
			const r = await api.post<{ found: string }>(`/media-servers/${m.id}/test`);
			// Plex names its libraries instead of a version: the tag counts them.
			const libs = /^Libraries:/i.test(r.found ?? '') ? r.found.slice(10).split(',').filter((x) => x.trim()).length : 0;
			// Jellyfin and Emby answer "<server name> <version>": only the last word is read for the version (a name like "HTPC 2.0" is not).
			results = { ...results, [m.id]: { ok: true, text: libs ? '' : (r.found ?? '').trim().split(/\s+/).pop() ?? '', hover: r.found ?? '', extra: libs ? t(libs === 1 ? 'settings.mediaServers.libraryOne' : 'settings.mediaServers.libraryOther', { n: libs }) : '' } };
		} catch (err) {
			results = { ...results, [m.id]: { ok: false, text: message(err) } };
		} finally {
			testing = 0;
			await load();
			// Its state is read live: one fresh read clears the menu dot at once.
			void recheckSettingsStatus();
		}
	}

	async function remove(m: MediaServerView) {
		if (!(await ask(t('settings.mediaServers.confirmRemove', { name: m.name }), { yes: t('ui.ask.remove'), danger: true }))) return;
		try {
			await api.del(`/media-servers/${m.id}`);
			await load();
			void recheckSettingsStatus();
		} catch (err) {
			toasts.push(t('settings.mediaServers.couldntRemove'), 'fail', { body: message(err) });
		}
	}

	function moments(m: MediaServerView): string {
		const on = [m.on_import && t('settings.mediaServers.imports'), m.on_rename && t('settings.mediaServers.renames'), m.on_delete && t('settings.mediaServers.deletes')].filter(Boolean);
		return on.length ? t('settings.mediaServers.toldAbout', { list: on.join(', ') }) : t('settings.mediaServers.toldNothing');
	}
</script>

<svelte:head><title>{t('core.settings.mediaServers.label')} · HolyArrs</title></svelte:head>

<PageHeader title={t('core.settings.mediaServers.label')}>
	{#snippet actions()}
		{#if servers.length}<Button icon="plus" variant="primary" type="button" onclick={startAdd}>{t('settings.mediaServers.add')}</Button>{/if}
	{/snippet}
</PageHeader>

<Sheet bind:open={formOpen} keepTyped title={isNew || !editing ? t('settings.mediaServers.add') : t('settings.mediaServers.change', { name: editing.name })} placement="center" size="lg" onclose={() => (editing = null)}>
{#if editing}
	<form class="sc-form" use:firstField onsubmit={save} aria-label={isNew ? t('settings.mediaServers.add') : t('settings.mediaServers.change', { name: editing.name })}>
		<SettingsCard title={isNew ? t('settings.mediaServers.add') : t('settings.mediaServers.change', { name: editing.name })}>
			{#if isNew}
				<!-- Picked from tiles, as a downloader is: the rest of the form follows the server chosen. -->
				<AppTiles name="ms-kind" groups={kindGroups} value={kindChosen ? form.kind : undefined} onpick={pickKind} />
			{/if}
			{#if !isNew || kindChosen}
			<Field id="ms-name" label={t('settings.mediaServers.name')}>
				<input id="ms-name" class="input" bind:value={form.name} maxlength="80" required />
			</Field>
			{#if isNew && form.kind === 'plugin'}
				{#if providers?.length}
					<Field id="ms-plugin" label={t('settings.mediaServers.pluginLabel')}>
						<select id="ms-plugin" class="input" bind:value={pluginPick} onchange={pickPlugin} required data-testid="ms-plugin">
							<option value="">{t('settings.mediaServers.pluginPick')}</option>
							{#each providers as p (p.id)}<option value={p.id}>{p.name ?? p.id}</option>{/each}
						</select>
						<span class="hint">{t('settings.mediaServers.pluginHint')}</span>
					</Field>
				{:else if providers}
					<p class="hint" data-testid="ms-plugin-none">{t('settings.mediaServers.pluginNone')}</p>
					<div class="row"><Button href={to('/add-ons')} icon="plug">{t('plugins.remoteOpenPlugins')}</Button></div>
				{/if}
			{/if}
			{#if isNew && isOwner && form.kind === 'plex'}
				<PlexServerPick bind:url={form.url} bind:name={form.name} bind:usePlex={form.use_plex_sign_in} />
			{/if}
			{#if form.kind !== 'plugin'}
			<Field id="ms-url" label={t('settings.mediaServers.address')}>
				<input id="ms-url" class="input mono" bind:value={form.url} autocomplete="off" spellcheck="false" placeholder={portHint[form.kind]} />
			</Field>
			{/if}
			{#if form.kind === 'subsonic' || form.kind === 'kodi'}
				<Field id="ms-user" label={t('settings.mediaServers.userLabel')}>
					<input id="ms-user" class="input" bind:value={form.username} autocomplete="off" spellcheck="false" />
				</Field>
			{/if}
			{#if !(form.kind === 'plex' && form.use_plex_sign_in) && form.kind !== 'plugin'}
			<Field
				id="ms-token"
				label={form.kind === 'plex' ? t('settings.mediaServers.plexTokenLabel') : form.kind === 'subsonic' || form.kind === 'kodi' ? t('settings.mediaServers.passwordLabel') : t('settings.mediaServers.apiKeyLabel')}
			>
				<input id="ms-token" class="input mono" type="password" bind:value={form.token} autocomplete="new-password" />
				<span class="hint">
					{form.kind === 'plex'
						? t('settings.mediaServers.plexTokenHint')
						: form.kind === 'subsonic'
							? t('settings.mediaServers.subsonicHint')
							: form.kind === 'kodi'
								? t('settings.mediaServers.kodiHint')
								: form.kind === 'silo'
									? t('settings.mediaServers.siloHint')
									: t('settings.mediaServers.apiKeyHint')}
				</span>
			</Field>
			{/if}
			{#if form.kind === 'subsonic'}
				<label class="checkline">
					<input type="checkbox" bind:checked={form.plain_password} />
					<span><b>{t('settings.mediaServers.plain')}</b><br /><span class="hint">{t('settings.mediaServers.plainHint')}</span></span>
				</label>
			{/if}
			{#if form.kind !== 'plex' && form.kind !== 'subsonic' && form.kind !== 'kodi' && form.kind !== 'plugin'}
				<Field id="ms-web" label={t('settings.mediaServers.webUrl')}>
					<input id="ms-web" class="input mono" type="url" bind:value={form.web_url} autocomplete="off" spellcheck="false" placeholder="https://jellyfin.example.com" />
					<span class="hint">{t('settings.mediaServers.webUrlHint')}</span>
				</Field>
			{/if}
			<fieldset class="when">
				<legend class="label">{t('settings.mediaServers.after')}</legend>
				<label class="checkline"><input type="checkbox" bind:checked={form.on_import} /><span><b>{t('settings.mediaServers.anImport')}</b></span></label>
				<label class="checkline"><input type="checkbox" bind:checked={form.on_rename} /><span><b>{t('settings.mediaServers.aRename')}</b></span></label>
				<label class="checkline"><input type="checkbox" bind:checked={form.on_delete} /><span><b>{t('settings.mediaServers.aDelete')}</b><br /><span class="hint">{t('settings.mediaServers.aDeleteHint')}</span></span></label>
			</fieldset>
			{#if form.kind !== 'subsonic'}
				{#each paths as pair, i (pair)}
					<div class="mapping" role="group" aria-label={t('settings.mediaServers.pathPair', { n: i + 1 })}>
						<div class="two">
							<Field id={`ms-from-${i}`} label={t('settings.mediaServers.pathFrom')}>
								<input id={`ms-from-${i}`} class="input mono" bind:value={pair.path_from} required={!!pair.path_to.trim()} placeholder="/data/movies" autocomplete="off" />
							</Field>
							<Field id={`ms-to-${i}`} label={t('settings.mediaServers.pathTo')}>
								<input id={`ms-to-${i}`} class="input mono" bind:value={pair.path_to} required={!!pair.path_from.trim()} placeholder="/movies" autocomplete="off" />
							</Field>
						</div>
						<IconButton icon="x" tipSide="below-end" label={t('settings.mediaServers.removePath', { n: i + 1 })} disabled={paths.length === 1 && !pair.path_from && !pair.path_to} onclick={(e: MouseEvent) => (void changePaths(i), changed(e.target))} />
					</div>
				{/each}
				<p class="hint">{t('settings.mediaServers.pathHint')}</p>
				<div class="add-pair"><Button type="button" variant="secondary" size="sm" icon="plus" onclick={() => changePaths()}>{t('settings.downloaders.addPair')}</Button></div>
			{/if}
			{#if form.kind !== 'plugin'}
			<label class="checkline">
				<input type="checkbox" bind:checked={form.allow_local_network} />
				<span><b>{t('settings.mediaServers.local')}</b></span>
			</label>
			{/if}
			<label class="checkline">
				<input type="checkbox" bind:checked={form.enabled} />
				<span><b>{t('settings.mediaServers.send')}</b></span>
			</label>
			{/if}
			{#if formError}<p class="form-error" role="alert">{formError}</p>{/if}
			<FormActions save={t('settings.mediaServers.save')} disabled={!form.name.trim() || (isNew && form.kind === 'plugin' && !form.url)} {busy} oncancel={() => (formOpen = false)} cancelLabel={t('settings.mediaServers.cancel')} />
		</SettingsCard>
	</form>
{/if}
</Sheet>

{#if !loaded}
	<SkSettings rows={2} />
{:else if !hasData}
	<LoadError hasData={false} message={error} onretry={load} />
{:else if servers.length === 0}
	{#if error}<LoadError hasData={true} message={error} onretry={load} />{/if}
	<EmptyState icon="tv" title={t('settings.mediaServers.none')} text={t('settings.mediaServers.noneText')} action={{ label: t('settings.mediaServers.add'), onclick: startAdd, icon: 'plus' }} />
{:else}
	{#if error}<LoadError hasData={true} message={error} onretry={load} />{/if}
	<ul class="list item-cards">
		{#each servers as m (m.id)}
			<li class="card item-card" data-testid="media-server">
				<div class="head">
					<h2 class="h3">{m.name}</h2>
					<span class="chip">{kindName(m.kind)}</span>
					{#if !m.enabled}<span class="chip">{t('settings.mediaServers.off')}</span>{/if}
					{#if results[m.id] && !results[m.id].text.startsWith('Not found on the server: ')}<TestTag ok={results[m.id].ok} text={results[m.id].text} hover={results[m.id].hover} app={kindName(m.kind)} extra={results[m.id].extra} testid="media-test" />{/if}
				</div>
				<p class="small muted mono addr">{m.url}</p>
				<p class="small muted">{moments(m)}</p>
				{#each serverPaths(m) as pair (pair.path_from)}
					<p class="small muted addr">{t('settings.mediaServers.pathMap', { from: pair.path_from, to: pair.path_to })}</p>
				{/each}
				{#if results[m.id] && !results[m.id].ok}
					<p class="small bad-text" data-testid="media-result">{serverWords(results[m.id].text)}<ConnectHelp text={results[m.id].text} /></p>
				{:else if m.last_error}
					<p class="small bad-text" data-testid="media-result">{t('settings.mediaServers.lastFailed', { error: serverWords(m.last_error) })}</p>
				{:else if m.last_ok_at}
					<p class="small muted" data-testid="media-result">{t('settings.mediaServers.lastChecked', { ago: ago(m.last_ok_at) })}</p>
				{/if}
				{#key changes}
					{#if ownsKind(m.kind) && m.token}<OwnedLibraries server={m} />{/if}
					{#if m.kind === 'plex' && m.token}<ReadLibraries server={m} />{/if}
				{/key}
				<div class="row actions item-acts">
					<Button type="button" disabled={testing === m.id} aria-busy={testing === m.id} onclick={() => test(m)}>{t('settings.mediaServers.test')}</Button>
					{#if isOwner && monitorsPlayback(m.kind) && m.monitor_playback}
						<Button href={to(`/activity/playback?server=${m.id}`)}>{t('settings.mediaServers.playback.title')}</Button>
					{/if}
					<Button variant="secondary" type="button" onclick={() => startChange(m)}>{t('settings.mediaServers.changeButton')}</Button>
					<Button variant="secondary" type="button" onclick={() => remove(m)} aria-label={t('settings.mediaServers.removeName', { name: m.name })}>{t('settings.mediaServers.remove')}</Button>
				</div>
			</li>
		{/each}
	</ul>
{/if}

{#if loaded && isOwner && playbackServers.length}
	<section class="card watch" id="playback-monitoring" data-testid="playback-monitoring">
		<h2 class="h3">{t('settings.mediaServers.playback.monitor')}</h2>
		<p class="hint">{t('settings.mediaServers.playback.monitorHint')}</p>
		{#each playbackServers as m (m.id)}
			<div class="row playback-setting">
				<label class="checkline">
					<input type="checkbox" checked={!!m.monitor_playback} disabled={playbackBusy !== null} onchange={(e) => setPlayback(m, e)} />
					<span><b>{m.name}</b></span>
				</label>
				<Button size="sm" type="button" variant="secondary" disabled={playbackBusy !== null} onclick={() => clearPlayback(m)}>{t('settings.mediaServers.playback.clear')}</Button>
			</div>
			{#if m.kind === 'plex' && m.monitor_playback}<TautulliImport server={m.id} />{/if}
		{/each}
	</section>
{/if}

{#if loaded && isOwner && watchOn !== null}
	<section class="card watch" data-testid="watch-history">
		<h2 class="h3">{t('settings.mediaServers.watchTitle')}</h2>
		<label class="checkline">
			<input type="checkbox" checked={watchOn} disabled={watchBusy} aria-busy={watchBusy} onchange={setWatch} data-testid="watch-history-switch" />
			<span><b>{t('settings.mediaServers.watchRead')}</b><br /><span class="hint">{t('settings.mediaServers.watchHint')}</span></span>
		</label>
	</section>
{/if}

{#if loaded && isOwner && hasPlex && labels}
	<form class="card watch" data-testid="plex-labels" onsubmit={saveLabels} aria-label={t('settings.mediaServers.labelTitle')}>
		<h2 class="h3">{t('settings.mediaServers.labelTitle')}</h2>
		<label class="checkline">
			<input type="checkbox" bind:checked={labelForm.enabled} data-testid="plex-labels-switch" />
			<span><b>{t('settings.mediaServers.labelSwitch')}</b><br /><span class="hint">{t('settings.mediaServers.labelHint')}</span></span>
		</label>
		{#if labelForm.enabled}
			<Field id="ms-label" label={t('settings.mediaServers.labelText')}>
				<input id="ms-label" class="input" bind:value={labelForm.label} maxlength="64" required autocomplete="off" spellcheck="false" />
			</Field>
			<label class="checkline">
				<input type="checkbox" bind:checked={labelForm.askers} />
				<span><b>{t('settings.mediaServers.labelAskers')}</b></span>
			</label>
		{/if}
		<div class="row actions">
			<Button variant="primary" type="submit" disabled={labelBusy || !labelsChanged || (labelForm.enabled && !labelForm.label.trim())} aria-busy={labelBusy}>{t('settings.mediaServers.save')}</Button>
			{#if labels.enabled}
				<Button type="button" disabled={labelRunBusy} aria-busy={labelRunBusy} onclick={runLabels} data-testid="plex-labels-run">{t('settings.mediaServers.labelExisting')}</Button>
			{/if}
		</div>
	</form>
{/if}

{#if loaded && isOwner && hasPlex && artwork}
	<form class="card watch" data-testid="plex-artwork" onsubmit={saveArtwork} aria-label={t('settings.mediaServers.artworkTitle')}>
		<h2 class="h3">{t('settings.mediaServers.artworkTitle')}</h2>
		<Field id="ms-artwork" label={t('settings.mediaServers.artworkPick')}>
			<select id="ms-artwork" class="input" bind:value={artworkPick} data-testid="plex-artwork-mode">
				<option value="off">{t('settings.mediaServers.artworkOff')}</option>
				<option value="from_plex">{t('settings.mediaServers.artworkFromPlex')}</option>
				<option value="to_plex">{t('settings.mediaServers.artworkToPlex')}</option>
			</select>
		</Field>
		<p class="hint">{t('settings.mediaServers.artworkHint')}</p>
		<div class="row actions">
			<Button variant="primary" type="submit" disabled={artworkBusy || artworkPick === artwork} aria-busy={artworkBusy}>{t('settings.mediaServers.save')}</Button>
		</div>
	</form>
{/if}

{#if loaded && isOwner && hasTrackServer && tracks}
	<form class="card watch" data-testid="default-tracks" onsubmit={saveTracks} aria-label={t('settings.mediaServers.tracksTitle')}>
		<h2 class="h3">{t('settings.mediaServers.tracksTitle')}</h2>
		<label class="checkline">
			<input type="checkbox" bind:checked={trackForm.enabled} data-testid="default-tracks-switch" />
			<span><b>{t('settings.mediaServers.tracksSwitch')}</b><br /><span class="hint">{t('settings.mediaServers.tracksHint')}</span></span>
		</label>
		{#if trackForm.enabled}
			{#each ['audio', 'subtitles'] as const as which (which)}
				<div class="field tracks">
					<span class="label" id="tracks-{which}">{which === 'audio' ? t('settings.mediaServers.tracksAudio') : t('settings.mediaServers.tracksSubs')}</span>
					<ol class="langs" aria-labelledby="tracks-{which}">
						{#each trackForm[which] as code, i (code)}
							<li>
								<span class="nth">{i + 1}</span>
								<select class="input" aria-label={t('settings.mediaServers.tracksPick', { n: i + 1 })} value={code} onchange={(e) => { const v = (e.currentTarget as HTMLSelectElement).value; trackForm[which] = v === 'off' ? [...trackForm[which].slice(0, i), 'off'] : trackForm[which].map((c, k) => (k === i ? v : c)); }} data-testid="tracks-{which}-{i}">
									{#if which === 'subtitles'}<option value="off">{langWord('off')}</option>{/if}
									{#each trackLangs.filter((l) => l.code === code || !trackForm[which].includes(l.code)) as l (l.code)}<option value={l.code}>{langWord(l.code)}</option>{/each}
								</select>
								<span class="move">
									<IconButton icon="chevronUp" size="sm" tooltip={false} label={t('settings.mediaServers.tracksUp', { name: langWord(code) })} disabled={i === 0} onclick={() => moveTrackLang(which, i, -1)} />
									<IconButton icon="chevronDown" size="sm" tooltip={false} label={t('settings.mediaServers.tracksDown', { name: langWord(code) })} disabled={i === trackForm[which].length - 1 || trackForm[which][i + 1] === 'off' || code === 'off'} onclick={() => moveTrackLang(which, i, 1)} />
									<IconButton icon="x" size="sm" tooltip={false} label={t('settings.mediaServers.tracksRemove', { name: langWord(code) })} onclick={() => (trackForm[which] = trackForm[which].filter((_, k) => k !== i))} />
								</span>
							</li>
						{/each}
					</ol>
					{#if trackForm[which].length < MAX_TRACK_LANGS && !trackForm[which].includes('off')}
						<div><Button variant="secondary" size="sm" icon="plus" type="button" onclick={() => addTrackLang(which)} data-testid="tracks-{which}-add">{t('settings.mediaServers.tracksAdd')}</Button></div>
					{/if}
				</div>
			{/each}
			<p class="hint">{t('settings.mediaServers.tracksJellyHint')}</p>
		{/if}
		<div class="row actions">
			<Button variant="primary" type="submit" disabled={trackBusy || !tracksChanged || (trackForm.enabled && !trackForm.audio.length && !trackForm.subtitles.length)} aria-busy={trackBusy}>{t('settings.mediaServers.save')}</Button>
		</div>
	</form>
{/if}

<style>
	.list {
		display: flex;
		flex-direction: column;
		gap: var(--s-3);
		margin-top: var(--s-4);
	}
	.list .card + .card {
		margin-top: 0;
	}
	.head {
		display: flex;
		align-items: center;
		gap: var(--s-3);
		flex-wrap: wrap;
	}
	.addr {
		overflow-wrap: anywhere;
	}
	.actions {
		margin-top: var(--s-3);
		flex-wrap: wrap;
	}
	.when {
		border: 0;
		padding: 0;
		margin: var(--s-5) 0 0;
	}
	/* No wider than a path box and its label, so the remove button stands beside the pair. */
	.mapping {
		display: grid;
		grid-template-columns: minmax(0, calc(var(--l-w) + var(--c-gap) + var(--c-wide))) auto;
		justify-content: start;
		align-items: end;
		gap: var(--s-2);
	}
	/* The space a settings row keeps under its box. */
	.mapping > :global(button) {
		margin-bottom: 8px;
	}
	.add-pair {
		margin-block: var(--s-2);
	}
	@container settings (min-width: 600px) {
		.add-pair {
			margin-inline-start: calc(var(--l-w) + var(--c-gap));
		}
	}
	.two {
		display: grid;
		grid-template-columns: repeat(2, minmax(0, 1fr));
		gap: var(--s-3);
		margin-top: var(--s-4);
	}
	.two :global(.field + .field) {
		margin-top: 0;
	}
	.watch {
		margin-top: var(--s-4);
	}
	.playback-setting { justify-content: space-between; align-items: center; padding-block: var(--s-2); }
	#playback-monitoring { scroll-margin-top: var(--s-5); }
	.tracks {
		margin-top: var(--s-4);
	}
	.langs {
		display: flex;
		flex-direction: column;
		gap: var(--s-2);
		margin: var(--s-2) 0;
		padding: 0;
		list-style: none;
	}
	.langs li {
		display: flex;
		align-items: center;
		gap: var(--s-2);
	}
	.langs select {
		flex: 1;
		min-width: 0;
		max-width: 320px;
	}
	.nth {
		width: 1.5em;
		flex: none;
		text-align: end;
		color: var(--text-muted);
		font: var(--t-footnote);
	}
	.move {
		display: flex;
		gap: 2px;
		flex: none;
	}
	.bad-text {
		color: var(--fail-text);
	}
	@media (max-width: 600px) {
		.two {
			grid-template-columns: minmax(0, 1fr);
		}
	}
</style>
