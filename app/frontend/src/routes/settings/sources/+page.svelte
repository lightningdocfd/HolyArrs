<script lang="ts">
	import { FromPlugin } from '#lib/plugins/index.ts';
	import { firstField, formOpenings } from '#lib/ui/sheet-form.ts';
	import { ask } from '#lib/ui/ask.svelte.ts';
	import { ltr, t } from '#lib/core/i18n/i18n.svelte.ts';
	import { serverWords } from '#lib/core/i18n/server-words.ts';
	import { SkSettings } from '#lib/ui/sk/index.ts';
	import Field from '#lib/ui/Field.svelte';
	import TagInput from '#lib/ui/TagInput.svelte';
	import { forgetTags } from '#lib/ui/tags.ts';
	import SettingsCard from '#lib/ui/SettingsCard.svelte';
	import SettingGroup from '#lib/ui/SettingGroup.svelte';
	import PageHeader from '#lib/ui/PageHeader.svelte';
	import Button from '#lib/ui/Button.svelte';
	import FormActions from '#lib/ui/FormActions.svelte';
	import Sheet from '#lib/ui/Sheet.svelte';
	import Icon from '#lib/ui/Icon.svelte';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import LoadError from '#lib/ui/LoadError.svelte';
	import TestTag from '#lib/ui/TestTag.svelte';
	import ConnectHelp from '#lib/ui/ConnectHelp.svelte';
	import { ConnectBridge } from '#lib/sources/index.ts';
	import { partOff } from '#lib/mediafiles/index.ts';
	import { healthTone, healthWord, pausedUntil, SourceCheck, emptyForm, formBody, formFrom, ms, uses, asksUser, noSiteList, allSites, userLabel, cookieSite, passwordSite, tokenSite, SignInSheet, feedOnly, followSites, loadSites, pickSite, siteByID, siteList, keySiteOf, siteProtocol, switchFormat, freeleechKnown, sendToChoices, type SourceForm } from '#lib/sources/index.ts';
	import type { SignInAsk, SourceHealth, SourceView } from '#lib/sources/index.ts';
	import { onMount, tick } from 'svelte';
	import { page } from '$app/state';
	import { live } from '#lib/core/live.svelte.ts';
	import { to } from '#lib/core/paths.ts';
	import { api } from '#lib/core/api.ts';
	import { recheckSettingsStatus } from '#lib/alerts/index.ts';
	import { isHeld, plainMessage as message } from '#lib/core/settings.ts';
	import { ago, protocolWord, words } from '#lib/core/format.ts';
	import { testCount } from '#lib/core/test-tag.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';

	let sources = $state<SourceView[]>([]);
	let loaded = $state(false);
	let error = $state('');

	let editing = $state<SourceView | null>(null);
	let formOpen = $state(false); // `editing` is let go only once the sheet has closed
	const forms = formOpenings(() => formOpen, () => form);
	let isNew = $state(false);
	let form = $state<SourceForm>(emptyForm());
	let busy = $state(false);
	let formError = $state('');
	let testing = $state(0);
	let downloaders = $state<{ id: number; name: string; protocol: string }[] | null>(null);
	let sendGone = $state(false);
	let results = $state<Record<number, { ok: boolean; text: string; extra?: string; hover?: string }>>({});

	// Limits: Usenet age and retention, and the largest release, 0 for none.
	type Limits = { minimum_age_minutes: number; retention_days: number; maximum_size_mb: number };
	let limits = $state<Limits | null>(null);
	let limitsSaved = $state('');
	let limitsBusy = $state(false);
	let limitsError = $state('');
	const limitsDirty = $derived(limits !== null && JSON.stringify(limits) !== limitsSaved);
	function limitsOf(st: Limits): Limits {
		return { minimum_age_minutes: st.minimum_age_minutes ?? 0, retention_days: st.retention_days ?? 0, maximum_size_mb: st.maximum_size_mb ?? 0 };
	}
	async function loadLimits() {
		try {
			limits = limitsOf(await api.get<Limits>('/settings/search'));
			limitsSaved = JSON.stringify(limits);
		} catch {
			limits = null;
		}
	}
	async function saveLimits(e: SubmitEvent) {
		e.preventDefault();
		if (!limits) return;
		limitsBusy = true;
		limitsError = '';
		try {
			const body = { minimum_age_minutes: Number(limits.minimum_age_minutes) || 0, retention_days: Number(limits.retention_days) || 0, maximum_size_mb: Number(limits.maximum_size_mb) || 0 };
			limits = limitsOf(await api.put<Limits>('/settings/search', body));
			limitsSaved = JSON.stringify(limits);
			toasts.push(t('settings.sources.limitsSaved'), 'ok');
		} catch (err) {
			limitsError = message(err);
		} finally {
			limitsBusy = false;
		}
	}

	async function load() {
		try {
			sources = (await api.get<{ sources: SourceView[] }>('/sources')).sources;
			error = '';
		} catch (e) {
			error = message(e);
		} finally {
			loaded = true;
		}
	}
	// Not every account may list Downloaders; then the choice stays hidden.
	async function loadDownloaders() {
		try {
			downloaders = (await api.get<{ downloaders: { id: number; name: string; protocol: string }[] }>('/downloaders')).downloaders ?? [];
		} catch {
			downloaders = null;
		}
	}
	onMount(() => {
		// Add-ons › Indexers links here for a site that asks for an account: its form opens filled in.
		const site = page.url.searchParams.get('add');
		// Its + button opens an empty form.
		if (site === 'own') startAdd();
		else wanted = site ?? '';
		void readSites().then(() => {
			// Without the list the form opens too, and says what went wrong.
			if (wanted && !editing && (siteByID(wanted) || sitesError)) {
				startAdd();
				setFormat('site');
			}
		});
		load();
		void loadLimits();
		loadDownloaders();
		// A Source that pauses or answers again updates its row without a reload.
		const unfollow = followSites();
		const off = live.on('source', (d) => {
			const v = d as { id?: number; health?: SourceHealth };
			if (!v?.id || !v.health) return;
			const health = v.health;
			if (health.state === 'working' && !results[v.id]?.ok) delete results[v.id];
			sources = sources.map((x) => x.id === v.id ? { ...x, health, state: health.state === 'working' ? 'enabled' : x.state } : x);
		});
		return () => {
			unfollow();
			off();
		};
	});

	// The built-in sites for the form and the Type column. A failed read is told only in the form, which needs them.
	let sitesError = $state('');
	async function readSites() {
		try {
			await loadSites();
			sitesError = '';
		} catch (e) {
			sitesError = message(e);
		}
		firstSite();
	}
	// Refresh while the list is missing.
	let fetching = $state(false);
	let fetchError = $state('');
	async function fetchSites() {
		fetching = true;
		fetchError = '';
		try {
			await loadSites(true);
			// The form stood on the only type there was; go to a site now.
			if (!noSiteList() && form.site === 'unit3d' && !form.url && !form.api_key) pickSite(form, allSites()[0].id);
		} catch (e) {
			fetchError = message(e);
		} finally {
			fetching = false;
			// The busy button lost the focus, and is gone once the list is here. Focus that moved on stays.
			await tick();
			if (!document.activeElement || document.activeElement === document.body) document.querySelector<HTMLElement>(noSiteList() ? '[data-testid=so-no-list] button' : '#so-site')?.focus();
		}
	}
	// The site a link from Add-ons asked for.
	let wanted = '';
	function firstSite() {
		if (!isNew || !editing || form.format !== 'site' || form.site || !siteList.sites?.length) return;
		pickSite(form, siteByID(wanted)?.id ?? allSites()[0].id); // a suggested site first
		wanted = '';
	}

	function startAdd() {
		// A new site can have come since this page was opened.
		void readSites();
		forms.opened();
		busy = false;
		isNew = formOpen = true;
		editing = { id: 0, name: '' } as SourceView;
		form = emptyForm();
		sendGone = false;
		formError = '';
	}

	function startChange(s: SourceView) {
		forms.opened();
		busy = false;
		isNew = false;
		editing = s;
		form = formFrom(s);
		sendGone = false;
		formError = '';
		formOpen = true;
	}

	const sendProto = $derived(form.format === 'site' ? siteProtocol(form.site) : form.protocol);
	const sendTo = $derived(sendToChoices(downloaders ?? [], sendProto, form.downloader_id));
	// A chosen Downloader that is not on the list (removed, or of the other
	// kind after a switch) means any Downloader. Only a removed one is worth a
	// warning.
	$effect(() => {
		if (!downloaders || !sendTo.missing) return;
		sendGone = !!editing && sendProto === editing.protocol && form.downloader_id === (editing.downloader_id ?? 0);
		form.downloader_id = 0;
	});
	const siteNeedsKey = $derived((siteByID(form.site)?.sign_in ?? 'none') !== 'none');
	const siteToken = $derived(form.site === 'unit3d' || siteByID(form.site)?.uses === 'unit3d');
	// keySite is the list's entry for this Source: its own words for the key.
	const keySite = $derived(keySiteOf(form));
	const siteNeedsUser = $derived(asksUser(form.site));
	// A cookie site signs in only with the browser cookie, as a password site also can.
	const sitePassword = $derived(passwordSite(form.site));
	const siteTrades = $derived(tokenSite(form.site));
	const siteCookie = $derived(cookieSite(form.site) || (sitePassword && form.site_login === 'cookie'));
	// The other way to sign in needs its own secret, so the saved one doesn't stand in for it.
	function changeLogin(v: string) {
		form.site_login = v === 'cookie' ? 'cookie' : 'passkey';
		form.api_key = '';
	}

	function setFormat(v: string) {
		switchFormat(form, v as SourceForm['format']);
		firstSite();
	}

	function toggleKind(k: string, on: boolean) {
		form.kinds = on ? [...new Set([...form.kinds, k])] : form.kinds.filter((x) => x !== k);
	}

	async function save(e: SubmitEvent) {
		e.preventDefault();
		if (!formOpen) return;
		busy = true;
		formError = '';
		const sent = forms.sent();
		const name = form.name.trim();
		try {
			const body = formBody(form);
			const saved = isNew ? await api.post<SourceView>('/sources', body) : await api.put<SourceView>(`/sources/${editing!.id}`, body);
			toasts.push(t('settings.sources.saved', { name: saved.name }), 'ok');
			forgetTags();
			if (sent.shown()) formOpen = false;
			await load();
			// The same one opened again before the answer: show what was saved, not what was there before.
			const now = sources.find((s) => s.id === saved.id);
			if (now && !busy && editing?.id === now.id && sent.reopened()) startChange(now);
			// A changed Source is tested again, so its state never rests on an old test.
			await test(saved);
		} catch (err) {
			if (sent.shown()) formError = message(err);
			else toasts.push(t('ui.form.saveFailed', { name }), 'fail', { body: message(err) });
		} finally {
			if (sent.latest()) busy = false;
		}
	}

	// A site that wants something only a person can give, such as the words in a picture.
	let signIn = $state<{ source: SourceView; ask: SignInAsk | null; failed: string } | null>(null);

	async function test(s: SourceView, how: 'test' | 'try' = 'test', said?: { step: string; answer: string; code: string }) {
		testing = s.id;
		// The window follows one Source: another one's test leaves it alone, and once closed it stays closed.
		const inWindow = signIn?.source.id === s.id;
		const windowIsMine = () => signIn?.source.id === s.id;
		try {
			const r = await api.post<{ ok: boolean; text: string; ms: number; health: SourceHealth; sign_in?: SignInAsk }>(`/sources/${s.id}/${how}`, said ? { sign_in: said } : undefined);
			if (r.sign_in && (windowIsMine() || (!inWindow && !signIn))) signIn = { source: s, ask: r.sign_in, failed: '' };
			else if (windowIsMine()) signIn = r.ok ? null : { source: s, ask: null, failed: r.text };
			results[s.id] = { ok: r.ok, text: r.text, hover: r.ok ? `${r.text} (${ms(r.ms)})` : '', extra: r.ok ? testCount(r.text) : '' };
		} catch (err) {
			results[s.id] = { ok: false, text: message(err) };
			if (windowIsMine()) signIn = { source: s, ask: null, failed: message(err) };
		} finally {
			testing = 0;
			await load();
			// A test that works clears its warning and the menu dot at once.
			void recheckSettingsStatus('source');
		}
	}

	// A suggested site was added and tested: the list, the tags and the menu dot follow.
	async function added() {
		forgetTags();
		await load();
		void recheckSettingsStatus('source');
	}

	async function setPaused(s: SourceView, paused: boolean) {
		try {
			await api.post(`/sources/${s.id}/${paused ? 'pause' : 'resume'}`);
			await load();
			void recheckSettingsStatus('source');
		} catch (err) {
			toasts.push(paused ? t('settings.sources.couldntPause') : t('settings.sources.couldntResume'), 'fail', { body: message(err) });
		}
	}

	async function remove(s: SourceView) {
		if (!(await ask(t('settings.sources.confirmRemove', { name: s.name }), { yes: t('ui.ask.remove'), danger: true }))) return;
		try {
			await api.del(`/sources/${s.id}`);
			await load();
			void recheckSettingsStatus('source');
		} catch (err) {
			toasts.push(t('settings.sources.removeFailed'), 'fail', { body: message(err) });
		}
	}

	function until(h: SourceHealth): string {
		const when = pausedUntil(h);
		return when ? ` ${when}.` : '';
	}
</script>

<svelte:head><title>{t('core.settings.sources.label')} · HolyArrs</title></svelte:head>

<PageHeader title={t('core.settings.sources.label')}>
	{#snippet actions()}
		{#if sources.length}<Button icon="plus" variant="primary" type="button" onclick={startAdd}>{t('settings.sources.add')}</Button>{/if}
	{/snippet}
</PageHeader>

<p class="small muted lead">
	{t('settings.sources.lead')}
</p>

<FromPlugin kind="source" taken={sources.map((x) => x.url)} onadded={load} />

<Sheet bind:open={formOpen} keepTyped title={isNew || !editing ? t('settings.sources.add') : t('settings.sources.change', { name: editing.name })} placement="center" size="lg" onclose={() => (editing = null)}>
{#if editing && isNew && !partOff('sources')}
	<!-- A form someone has started typing in stays open. -->
	<a class="sites-link" href={to('/add-ons/indexers')} data-testid="sources-builtin-link">{t('settings.sources.browseBuiltIn')} ›</a>
{/if}

{#if editing}
	<form class="sc-form" use:firstField onsubmit={save} aria-label={isNew ? t('settings.sources.add') : t('settings.sources.change', { name: editing.name })}>
		<SettingsCard title={isNew ? t('settings.sources.add') : t('settings.sources.change', { name: editing.name })}>
			<Field id="so-name" label={t('settings.sources.name')}>
				<input id="so-name" class="input" bind:value={form.name} maxlength="80" required />
			</Field>
				<Field id="so-format" label={t('settings.sources.feedKind')}>
					<select id="so-format" class="input" value={form.format} disabled={!isNew && form.format === 'site'} onchange={(e) => setFormat(e.currentTarget.value)}>
						<option value="torznab">{t('settings.sources.torznab')}</option>
						<option value="newznab">{t('settings.sources.newznab')}</option>
						<option value="rss">{t('settings.sources.rss')}</option>
						{#if isNew || form.format === 'site'}<option value="site">{t('settings.sources.site')}</option>{/if}
					</select>
				</Field>
				{#if form.format === 'site'}
					<Field id="so-site" label={t('settings.sources.siteLabel')}>
						<select id="so-site" class="input" aria-describedby={siteList.facts[form.site]?.experimental ? 'so-site-hint' : undefined} value={form.site} disabled={!isNew} onchange={(e) => pickSite(form, e.currentTarget.value)}>
							{#each siteList.sites ?? [] as s (s.id)}<option value={s.id}>{s.name}{#if siteList.facts[s.id]?.experimental}{` (${t('sources.sites.experimental')})`}{/if}</option>{/each}
							<!-- A site that left the list keeps its place in a form that uses it. -->
							{#if form.site && !siteByID(form.site)}<option value={form.site}>{form.site}</option>{/if}
						</select>
						{#if siteList.facts[form.site]?.experimental}<span class="hint" id="so-site-hint" data-testid="so-experimental">{t('sources.sites.experimentalTip')}</span>{/if}
						{#if isNew && noSiteList()}
							<!-- No list yet: say so, and let the person ask for it now. -->
							<div class="no-list" data-testid="so-no-list">
								<p class="hint" role="status">{t('sources.sites.noList')}</p>
								<Button size="sm" variant="secondary" type="button" busy={fetching} onclick={fetchSites}>{t('sources.sites.noListRefresh')}</Button>
							</div>
							{#if fetchError}<p class="form-error" role="alert">{fetchError}</p>{/if}
						{/if}
						{#if sitesError && !siteList.sites}<p class="form-error" role="alert">{sitesError} <Button size="sm" variant="secondary" type="button" onclick={readSites}>{t('ui.loadError.tryAgain')}</Button></p>{/if}
					</Field>
				{:else}
					<Field id="so-proto" label={t('settings.sources.downloads')}>
						<select id="so-proto" class="input" bind:value={form.protocol}>
							<option value="torrent">{t('settings.sources.torrents')}</option>
							<option value="usenet">{t('settings.sources.usenet')}</option>
						</select>
					</Field>
				{/if}
			<Field id="so-url" label={t('settings.sources.address')}>
				<input id="so-url" class="input mono" bind:value={form.url} autocomplete="off" spellcheck="false" required placeholder={form.format === 'rss' ? 'https://example.org/rss?passkey=…' : 'https://example.org/api'} />
				<span class="hint">
					{#if form.format === 'rss'}{t('settings.sources.addressRss')}{:else if form.format === 'site'}{form.site === 'unit3d' ? t('settings.sources.addressTracker') : t('settings.sources.addressSite')}{:else}{t('settings.sources.addressFeed')}{/if}
				</span>
			</Field>
			{#if form.format === 'site'}
				{#if sitePassword && !siteTrades}
					<Field id="so-login" label={t('settings.sources.siteLoginLabel')}>
						<select id="so-login" class="input" value={form.site_login} onchange={(e) => changeLogin(e.currentTarget.value)} data-testid="so-login">
							<option value="passkey">{t('settings.sources.siteLoginPassword')}</option>
							<option value="cookie">{t('settings.sources.siteLoginCookie')}</option>
						</select>
					</Field>
				{/if}
				{#if siteCookie}
					<Field id="so-key" label={t('settings.sources.siteCookieLabel')} hint={t('settings.sources.siteCookieHint')}>
						<input id="so-key" class="input mono" type="password" bind:value={form.api_key} autocomplete="new-password" spellcheck="false" />
					</Field>
					<Field id="so-agent" label={t('settings.sources.siteAgentLabel')} hint={t('settings.sources.siteAgentHint')}>
						<input id="so-agent" class="input mono" bind:value={form.site_agent} maxlength="500" autocomplete="off" spellcheck="false" />
					</Field>
				{:else if sitePassword}
					<Field id="so-user" label={keySite?.key_name || t('settings.sources.siteNameLabel')} hint={siteTrades ? undefined : keySite?.key_where}>
						<input id="so-user" class="input" bind:value={form.site_user} maxlength="200" autocomplete="off" autocapitalize="off" spellcheck="false" />
					</Field>
					<Field id="so-key" label={t('settings.sources.sitePasswordLabel')} hint={t('settings.sources.sitePasswordHint')}>
						<input id="so-key" class="input" type="password" bind:value={form.api_key} autocomplete="new-password" aria-describedby="so-key-hint" />
					</Field>
					{#if keySite?.second_name}
						<Field id="so-second" label={keySite.second_name} hint={(siteTrades && keySite.key_where) || t('settings.sources.siteSecondHint')}>
							<input id="so-second" class="input" type="password" bind:value={form.site_secret} autocomplete="new-password" aria-describedby="so-second-hint" />
						</Field>
					{/if}
				{:else if siteNeedsUser}
					<Field id="so-user" label={userLabel(form.site)} hint={t('settings.sources.siteUserHint')}>
						<input id="so-user" class="input mono" bind:value={form.site_user} inputmode="numeric" pattern="[0-9]*" autocomplete="off" spellcheck="false" />
					</Field>
				{/if}
				{#if siteNeedsKey && !siteCookie && !sitePassword}
					<Field id="so-key" label={keySite?.key_name || (siteToken ? t('settings.sources.tokenLabel') : keySite?.sign_in === 'key' ? t('settings.sources.apiKeyLabel') : t('settings.sources.siteKeyLabel'))} hint={keySite?.key_where || (siteToken ? t('settings.sources.tokenHint') : t('settings.sources.siteKeyHint'))}>
						<input id="so-key" class="input mono" type="password" bind:value={form.api_key} autocomplete="new-password" spellcheck="false" />
					</Field>
				{/if}
			{:else if form.format !== 'rss' || keySite?.sign_in === 'key'}
				<Field id="so-key" label={keySite?.key_name || t('settings.sources.apiKeyLabel')} hint={keySite?.key_where || t('settings.sources.apiKeyHint')}>
					<input id="so-key" class="input mono" type="password" bind:value={form.api_key} autocomplete="new-password" spellcheck="false" />
				</Field>
			{/if}
			<SettingGroup label={t('settings.sources.useFor')}>
				<label class="checkline"><input type="checkbox" bind:checked={form.feed} /><span><b>{t('settings.sources.newest')}</b><br /><span class="hint">{t('settings.sources.newestHint')}</span></span></label>
				{#if !feedOnly(form)}
					<label class="checkline"><input type="checkbox" bind:checked={form.auto_search} /><span><b>{t('settings.sources.auto')}</b><br /><span class="hint">{t('settings.sources.autoHint')}</span></span></label>
					<label class="checkline"><input type="checkbox" bind:checked={form.hand_search} /><span><b>{t('settings.sources.hand')}</b></span></label>
					<label class="checkline"><input type="checkbox" bind:checked={form.only_if_empty} data-testid="so-only-if-empty" /><span><b>{t('settings.sources.onlyIfEmpty')}</b><br /><span class="hint">{t('settings.sources.onlyIfEmptyHint')}</span></span></label>
				{/if}
			</SettingGroup>
			<SettingGroup label={t('settings.sources.media')}>
				{#each [['movie', t('settings.sources.movies')], ['tv', t('settings.sources.tvShows')], ['music', t('settings.sources.music')]] as [k, label] (k)}
					<label class="checkline"><input type="checkbox" checked={form.kinds.includes(k)} onchange={(e) => toggleKind(k, e.currentTarget.checked)} /><span>{label}</span></label>
				{/each}
			</SettingGroup>
				<Field id="so-prio" label={t('settings.sources.priority')} hint={t('settings.sources.priorityHint')}>
					<input id="so-prio" class="input" type="number" min="1" max="50" bind:value={form.priority} />
				</Field>
				{#if form.protocol === 'torrent'}
					<Field id="so-seed" label={t('settings.sources.seeders')}>
						<input id="so-seed" class="input" type="number" min="0" bind:value={form.min_seeders} />
					</Field>
				{/if}
			{#if freeleechKnown(form)}
				<label class="checkline"><input type="checkbox" bind:checked={form.freeleech_only} data-testid="so-freeleech" /><span><b>{t('settings.sources.freeleech')}</b><br /><span class="hint">{t('settings.sources.freeleechHint')}</span></span></label>
			{/if}
			<Field id="so-tags" label={t('settings.sources.tags')} hint={t('settings.sources.tagsHint')}>
				<TagInput id="so-tags" bind:value={form.tags} describedby="so-tags-hint" testid="so-tags" />
			</Field>
			{#if downloaders}
				<Field id="so-send" label={t('settings.sources.sendTo')} hint={t('settings.sources.sendToHint')}>
					<select id="so-send" class="input" bind:value={form.downloader_id} aria-describedby="so-send-hint" data-testid="so-send">
						<option value={0}>{t('settings.sources.sendToAny')}</option>
						{#each sendTo.choices as d (d.id)}<option value={d.id}>{d.name}</option>{/each}
					</select>
				</Field>
				{#if sendGone}<p class="notice warn" role="status" data-testid="so-send-gone">{t('settings.sources.sendToGone')}</p>{/if}
			{/if}
			<Field id="so-multi" label={t('settings.sources.multiLanguages')} hint={t('settings.sources.multiLanguagesHint')}>
				<input id="so-multi" class="input mono" bind:value={form.multi_languages} placeholder="fr, en" aria-describedby="so-multi-hint" spellcheck="false" data-testid="so-multi" />
			</Field>
			<Field id="so-nolang" label={t('settings.sources.noLanguage')} hint={t('settings.sources.noLanguageHint')}>
				<input id="so-nolang" class="input mono" bind:value={form.no_language_languages} placeholder="uk" aria-describedby="so-nolang-hint" spellcheck="false" data-testid="so-nolang" />
			</Field>
			<details class="more">
				<summary>{t('settings.sources.limits')}</summary>
					<Field id="so-cap" label={t('settings.sources.cap')} hint={t('settings.sources.capHint')}>
						<input id="so-cap" class="input" type="number" min="0" bind:value={form.searches_per_window} />
					</Field>
					<Field id="so-win" label={t('settings.sources.window')} unit={t('health.unit.hours')}>
						<input id="so-win" class="input" type="number" min="0" step="0.5" bind:value={form.window_hours} />
					</Field>
					<Field id="so-gap" label={t('settings.sources.gap')} unit={t('health.unit.ms')}>
						<input id="so-gap" class="input" type="number" min="0" bind:value={form.gap_ms} />
					</Field>
					<Field id="so-timeout" label={t('settings.sources.timeout')} unit={t('health.unit.seconds')}>
						<input id="so-timeout" class="input" type="number" min="1" max="300" bind:value={form.timeout_s} />
					</Field>
			</details>
			{#if form.protocol === 'torrent' || (form.format === 'site' && siteProtocol(form.site) === 'torrent')}
				<details class="more" open={!!(form.seed_ratio || form.seed_hours || form.pack_hours || form.pack_ratio)} data-testid="so-seed-goal">
					<summary>{t('settings.sources.seedGoal')}</summary>
					<p class="hint">{t('settings.sources.seedGoalHint')}{#if Math.max(Number(form.seed_ratio), Number(form.pack_ratio)) >= 1000 || Math.max(Number(form.seed_hours), Number(form.pack_hours)) >= 8760}{' '}{t('settings.sources.seedNoLimit')}{/if}</p>
						<Field id="so-seed-ratio" label={t('settings.sources.seedRatio')}>
							<input id="so-seed-ratio" class="input" type="number" min="0" max="1000" step="any" bind:value={form.seed_ratio} data-testid="so-seed-ratio" />
						</Field>
						<Field id="so-seed-hours" label={t('settings.sources.seedHours')} unit={t('health.unit.hours')}>
							<input id="so-seed-hours" class="input" type="number" min="0" max="8760" step="any" bind:value={form.seed_hours} data-testid="so-seed-hours" />
						</Field>
						<Field id="so-pack-ratio" label={t('settings.sources.packRatio')}>
							<input id="so-pack-ratio" class="input" type="number" min="0" max="1000" step="any" bind:value={form.pack_ratio} data-testid="so-pack-ratio" />
						</Field>
						<Field id="so-pack-hours" label={t('settings.sources.packHours')} unit={t('health.unit.hours')}>
							<input id="so-pack-hours" class="input" type="number" min="0" max="8760" step="any" bind:value={form.pack_hours} data-testid="so-pack-hours" />
						</Field>
				</details>
			{/if}
			<details class="more" open={!!form.proxy}>
				<summary>{t('settings.sources.proxy')}</summary>
				<Field id="so-proxy" label={t('settings.sources.proxyAddress')}>
					<input id="so-proxy" class="input mono" bind:value={form.proxy} autocomplete="off" spellcheck="false" placeholder={t('settings.sources.proxyExample')} />
				</Field>
				<Field id="so-proxy-pw" label={t('settings.sources.proxyPass')}>
					<input id="so-proxy-pw" class="input" type="password" bind:value={form.proxy_password} autocomplete="new-password" />
				</Field>
				<label class="checkline">
					<input type="checkbox" bind:checked={form.proxy_allow_local_network} />
					<span><b>{t('settings.sources.proxyLocal')}</b></span>
				</label>
			</details>
			<label class="checkline">
				<input type="checkbox" bind:checked={form.allow_local_network} />
				<span><b>{t('settings.sources.local')}</b><br /><span class="hint">{t('settings.sources.localHint')}</span></span>
			</label>
			{#if formError}<p class="form-error" role="alert">{formError}</p>{/if}
			<FormActions save={t('settings.sources.save')} disabled={!form.name.trim() || !form.url.trim()} {busy} oncancel={() => (formOpen = false)} cancelLabel={t('settings.sources.cancel')} />
		</SettingsCard>
	</form>
{/if}
</Sheet>

{#if signIn}
	{@const s = signIn.source}
	<SignInSheet name={s.name} ask={signIn.ask} failed={signIn.failed} busy={testing === s.id} onanswer={(step, answer, code) => test(s, 'test', { step, answer, code })} onagain={() => test(s)} onclose={() => (signIn = null)} />
{/if}

{#if !loaded}
	<SkSettings rows={1} />
{:else if error && !sources.length}
	<LoadError hasData={false} message={error} onretry={load} />
{:else if partOff('sources') && sources.length === 0}
	<EmptyState icon="source" title={t('settings.sources.off')} text={t('settings.sources.offText')} action={{ label: t('settings.sources.openParts'), href: to('/settings/parts') }} />
{:else if sources.length === 0}
	<EmptyState
		icon="source"
		title={t('settings.sources.none')}
		text={t('settings.sources.noneText')}
		action={{ label: t('settings.sources.add'), onclick: startAdd, icon: 'plus' }}
	/>
	<p class="sites-link-row"><a class="sites-link" href={to('/add-ons/indexers')} data-testid="sources-builtin-link">{t('settings.sources.browseBuiltIn')} ›</a></p>
	<ConnectBridge onchange={load} />
{:else}
	{#if error}<LoadError hasData message={error} onretry={load} />{/if}
	{#if partOff('sources')}<EmptyState compact icon="source" title={t('settings.sources.off')} text={t('settings.sources.offText')} action={{ label: t('settings.sources.openParts'), href: to('/settings/parts') }} />{/if}
	<ul class="ix item-cards" aria-label={t('core.settings.sources.label')}>
		{#each sources as s (s.id)}
			<li class="item-card" data-testid="source" title={t('settings.sources.rowTitle', { url: s.url, priority: s.priority, uses: uses(s) })}>
				<div class="head">
					<div class="top"><a class="name" href={to(`/settings/sources/${s.id}`)}>{s.name}</a>{#if s.via}<span class="chip" data-testid="source-via">{s.via === 'jackett' ? t('settings.sources.badgeJackett') : t('settings.sources.badgeProwlarr')}</span>{:else if s.format === 'site'}<span class="chip" data-testid="source-via">{t('settings.sources.badgeBuiltIn')}</span>{/if}{#if results[s.id]}<span data-testid={results[s.id].ok ? 'source-test' : undefined}><TestTag ok={results[s.id].ok} text={results[s.id].text} hover={results[s.id].hover} extra={results[s.id].extra} /></span>{/if}</div>
					{#if healthTone(s.health) === 'ok'}<span class="st"><span class="sr-only" data-testid="source-state">{healthWord(s.health)}</span></span>{:else}<span class="st {healthTone(s.health)}"><i></i><span data-testid="source-state">{healthWord(s.health)}</span></span>{/if}
				</div>
				<div class="sr-only">{s.url}{#if s.format === 'rss' && s.api_key}?{s.api_key}{/if} ·
							{t('settings.sources.priorityUses', { priority: s.priority, uses: uses(s) })}
							{#if s.api_key && s.format !== 'rss'}{' · '}{t('settings.sources.keyIs', { key: s.api_key })}{/if}
							{#if s.proxy}{' · '}{t('settings.sources.through', { proxy: s.proxy })}{/if}
							{#if s.allow_local_network}{' · '}{t('settings.sources.mayReach')}{/if}
							{#if s.tags?.length}{' · '}<span data-testid="source-tags">{t('settings.sources.tagsList', { tags: s.tags.join(', ') })}</span>{/if}
						</div>
				<dl class="facts">
					<div><dt>{t('settings.sources.colType')}</dt><dd>{s.format === 'rss' ? 'RSS' : s.format === 'irc' ? 'IRC' : s.format === 'site' ? (siteByID(s.site ?? '')?.name ?? t('settings.sources.site')) : words(s.format)} · {protocolWord(s.protocol)}</dd></div>
					<div><dt>{t('settings.sources.colPriority')}</dt><dd>{s.priority}</dd></div>
					<div><dt>{t('settings.sources.colSpeed')}</dt><dd>{#if s.summary.calls_24h > 0 && s.summary.avg_ms_24h}<span title={t('settings.sources.lastAnswer', { ago: s.summary.last_success ? ago(s.summary.last_success) : t('settings.sources.never'), failed: s.summary.failures_24h, calls: s.summary.calls_24h })}>{ms(s.summary.avg_ms_24h)}</span>{:else}<span class="muted">–</span>{/if}</dd></div>
					<div><dt>{t('settings.sources.colPicks')}</dt><dd><span data-testid="source-picked" title={t('settings.sources.pickedTitle', { n: s.summary.grabs_30d ?? 0, pick: s.summary.last_grab ? ago(s.summary.last_grab) : t('settings.sources.never'), result: s.summary.last_result ? ago(s.summary.last_result) : t('settings.sources.never') })}>{s.summary.grabs_30d ?? 0}</span></dd></div>
				</dl>
				<p class="note" class:bad-text={s.health.state !== 'working' && s.health.state !== 'disabled'} class:sr-only={s.health.state === 'working' || s.health.state === 'disabled' || (results[s.id]?.ok === false && results[s.id].text === s.health.text)} data-testid="source-text">{serverWords(s.health.text)}{until(s.health)}</p>
				{#if s.health.block === 'bot_check' || results[s.id]?.text.includes("site's bot check")}<p class="note"><a href="#connect-bridge" data-testid="source-bridge-link">{t('settings.sources.bridge')}</a></p>{/if}
				{#if results[s.id]}
					{#if !results[s.id].ok}<p class="note bad-text" role="status" data-testid="source-test">{serverWords(results[s.id].text)}<ConnectHelp text={results[s.id].text} /></p>{/if}
				{/if}
				<div class="acts item-acts">
					{#if s.format === 'irc' && !isHeld('irc_announce')}
						<!-- A Source made by an IRC rule is changed, paused and removed with its rule. -->
						<Button variant="secondary" size="sm" href={to('/settings/irc')}>{t('irc.sourceLink')}</Button>
					{:else if s.format === 'irc'}
						<!-- With IRC announce off its page is gone, so the Source can still be paused, resumed or removed here. -->
						{#if s.state === 'disabled'}
							<Button variant="secondary" size="sm" type="button" onclick={() => setPaused(s, false)}>{t('settings.sources.resume')}</Button>
						{:else}
							<Button variant="secondary" size="sm" type="button" onclick={() => setPaused(s, true)}>{t('settings.sources.pause')}</Button>
						{/if}
						<Button variant="secondary" size="sm" type="button" onclick={() => remove(s)} aria-label={t('settings.sources.removeName', { name: s.name })}>{t('settings.sources.remove')}</Button>
					{:else}
						<Button variant="secondary" size="sm" type="button" disabled={testing === s.id} aria-busy={testing === s.id} onclick={() => test(s)}>{t('settings.sources.test')}</Button>
						{#if s.state === 'disabled'}
							<Button variant="secondary" size="sm" type="button" onclick={() => setPaused(s, false)}>{t('settings.sources.resume')}</Button>
						{:else}
							<Button variant="secondary" size="sm" type="button" onclick={() => setPaused(s, true)}>{t('settings.sources.pause')}</Button>
							{#if s.state === 'paused'}<Button variant="secondary" size="sm" type="button" disabled={testing === s.id} aria-busy={testing === s.id} onclick={() => test(s, 'try')} data-testid="source-try">{t('settings.sources.tryNow')}</Button>{/if}
						{/if}
						<Button variant="secondary" size="sm" href={to(`/settings/sources/${s.id}`)}>{t('settings.sources.health')}</Button>
						<Button variant="secondary" size="sm" type="button" onclick={() => startChange(s)}>{t('settings.sources.changeButton')}</Button>
						<Button variant="secondary" size="sm" type="button" onclick={() => remove(s)} aria-label={t('settings.sources.removeName', { name: s.name })}>{t('settings.sources.remove')}</Button>
					{/if}
				</div>
			</li>
		{/each}
	</ul>
	{#if !partOff('sources')}
		<ConnectBridge onchange={load} />
		{#if sources.length}<SourceCheck />{/if}
	{/if}
{/if}

{#if loaded && limits && !partOff('sources')}
	<form class="sc-form limits" onsubmit={saveLimits} data-testid="source-limits">
		<SettingsCard id="limits-card" title={t('settings.sources.limits')}>
			<Field id="lim-age" label={t('settings.sources.minAge')} hint={t('settings.sources.minAgeHint')}>
				<input id="lim-age" class="input" type="number" min="0" max="1440" step="1" placeholder={t('settings.sources.noLimit')} bind:value={limits.minimum_age_minutes} aria-describedby="lim-age-hint" />
			</Field>
			<Field id="lim-ret" label={t('settings.sources.retention')} hint={t('settings.sources.retentionHint')}>
				<input id="lim-ret" class="input" type="number" min="0" max="36500" step="1" placeholder={t('settings.sources.noLimit')} bind:value={limits.retention_days} aria-describedby="lim-ret-hint" />
			</Field>
			<Field id="lim-size" label={t('settings.sources.maxSize')} hint={limits.maximum_size_mb ? t('settings.sources.maxSizeHint') : t('settings.sources.noLimit')}>
				<input id="lim-size" class="input" type="number" min="0" max="10000000" step="1" placeholder={t('settings.sources.noLimit')} bind:value={limits.maximum_size_mb} aria-describedby="lim-size-hint" />
			</Field>
			{#if limitsError}<p class="form-error" role="alert">{limitsError}</p>{/if}
			{#if limitsDirty}<FormActions save={t('settings.sources.save')} busy={limitsBusy} oncancel={() => (limits = JSON.parse(limitsSaved))} cancelLabel={t('settings.sources.cancel')} />{/if}
		</SettingsCard>
	</form>
{/if}

<style>
	.no-list { display: grid; justify-items: start; gap: var(--s-2); }
	.no-list p { margin: 0; }
	.testline { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 10px; }
	.list {
		display: flex;
		flex-direction: column;
		gap: var(--s-3);
		margin-top: var(--s-4);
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
	.bad-text {
		color: var(--fail-text);
	}
	.ok-text {
		color: var(--ok-text, inherit);
	}
	@media (max-width: 767px) and (pointer: coarse) {
		.name { display: inline-flex; align-items: center; min-height: 44px; }
	}

	/* The list: one glass sheet, one row per Source (the Library folders pattern). */
	/* Each indexer is a card: its name and state, then what it is and how it has done, then its buttons. */
	.head { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; }
	.head .top { flex-wrap: wrap; row-gap: 4px; }
	.head .name { overflow-wrap: anywhere; }
	.head .st { flex: none; }
	.facts { display: flex; flex-wrap: wrap; gap: 6px 20px; margin: 0; font: var(--t-callout); font-variant-numeric: tabular-nums; }
	.facts > div { display: flex; flex-direction: column; gap: 1px; min-width: 0; }
	.facts dt { color: var(--text-muted); font: var(--t-footnote); font-weight: 600; }
	.facts dd { margin: 0; }
	.top { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 8px; min-width: 0; }
	.name { font: 600 15px/1.3 var(--font-ui); letter-spacing: -0.01em; overflow-wrap: anywhere; }
	.st { display: inline-flex; align-items: center; gap: 6px; color: var(--text-muted); font: 500 12px/1 var(--font-ui); white-space: nowrap; }
	.st i { width: 7px; height: 7px; border-radius: 50%; background: var(--text-faint); }
	.st.ok i { background: var(--ok); box-shadow: 0 0 0 3px color-mix(in srgb, var(--ok) 18%, transparent); }
	.st.wait i { background: var(--wait); box-shadow: 0 0 0 3px color-mix(in srgb, var(--wait) 22%, transparent); }
	.st.fail i, .st.bad i { background: var(--fail); box-shadow: 0 0 0 3px color-mix(in srgb, var(--fail) 22%, transparent); }
	.acts { display: flex; flex-wrap: wrap; justify-content: flex-end; align-items: center; gap: 6px; min-width: 0; }
	.note { margin: 6px 0 0; font: 400 13px/1.35 var(--font-ui); color: var(--text-muted); }
	.name { color: inherit; text-decoration: none; } .name:hover { text-decoration: underline; }
	/* The built-in sites live in Add-ons › Indexers; here one link points there. */
	.sites-link { color: var(--accent-text); font: var(--t-callout); font-weight: 600; text-decoration: none; }
	.sites-link:hover { text-decoration: underline; }
	.sites-link-row { margin: -28px 0 24px; text-align: center; }
</style>
