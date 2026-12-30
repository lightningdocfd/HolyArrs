<script lang="ts">
	import { changed, firstField, formOpenings } from '#lib/ui/sheet-form.ts';
	import { ask } from '#lib/ui/ask.svelte.ts';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { SkSettings } from '#lib/ui/sk/index.ts';
	import Field from '#lib/ui/Field.svelte';
	import SettingsCard from '#lib/ui/SettingsCard.svelte';
	import PageHeader from '#lib/ui/PageHeader.svelte';
	import Button from '#lib/ui/Button.svelte';
	import FormActions from '#lib/ui/FormActions.svelte';
	import { AppTiles } from '#lib/downloads/index.ts';
	import Sheet from '#lib/ui/Sheet.svelte';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import LoadError from '#lib/ui/LoadError.svelte';
	import Icon from '#lib/ui/Icon.svelte';
	import TestTag from '#lib/ui/TestTag.svelte';
	import { alertForm, alertMissing, missingWords, switchKind } from '#lib/alerts/index.ts';
	import { askMoments, libraryMoments, momentWords } from '#lib/requests/index.ts';
	import { onMount } from 'svelte';
	import { api } from '#lib/core/api.ts';
	import { plainMessage as message } from '#lib/core/settings.ts';
	import { ago } from '#lib/core/format.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import type { AlertView, Moment } from '#lib/core/types.ts';

	type Kind = 'discord' | 'email' | 'webhook' | 'telegram' | 'ntfy' | 'gotify' | 'pushover';
	const allMoments: Moment[] = [...askMoments, ...libraryMoments];
	// A new Alert starts with every moment but cover art changes, which a refresh can bring many of.
	const startMoments: Moment[] = allMoments.filter((m) => m !== 'artwork' && m !== 'daily_summary');
	const momentGroups = $derived<{ id: string; label: string; hint: string; moments: readonly Moment[] }[]>([
		{ id: 'requests', label: t('settings.alerts.groupRequests'), hint: t('settings.alerts.groupRequestsHint'), moments: askMoments },
		{ id: 'library', label: t('settings.alerts.groupLibrary'), hint: t('settings.alerts.groupLibraryHint'), moments: libraryMoments }
	]);
	const kindWord = $derived<Record<Kind, string>>({ discord: 'Discord', email: t('settings.alerts.email'), webhook: 'Webhook', telegram: 'Telegram', ntfy: 'ntfy', gotify: 'Gotify', pushover: 'Pushover' });
	// The same page serves Notifications › Email: only email places, and a new one starts as email.
	let { emailOnly = false }: { emailOnly?: boolean } = $props();
	let all = $state<AlertView[]>([]);
	const alerts = $derived(emailOnly ? all.filter((a) => a.kind === 'email') : all);
	let loaded = $state(false);
	let hasData = $state(false);
	let error = $state('');

	// The add or change form.
	let editing = $state<AlertView | null>(null);
	let formOpen = $state(false); // `editing` is let go only once the sheet has closed
	const forms = formOpenings(() => formOpen, () => form);
	let isNew = $state(false);
	let form = $state({
		name: '',
		kind: 'discord' as Kind,
		enabled: true,
		moments: [...startMoments] as Moment[],
		url: '',
		smtp_host: '',
		smtp_port: 587,
		smtp_security: 'starttls' as 'starttls' | 'tls' | 'none',
		smtp_from: '',
		smtp_user: '',
		smtp_pass: '',
		staff_to: '',
		secret: '',
		webhook_auth: 'sign' as 'sign' | 'bearer' | 'none',
		bot_token: '',
		chat_id: '',
		thread_id: '',
		server_url: '',
		topic: '',
		user_key: '',
		app_token: '',
		clear_app_token: false,
		allow_local_network: false
	});
	let busy = $state(false);
	let formError = $state('');
	let testing = $state(0);
	// The last test of each Alert, shown as a tag on its card.
	let results = $state<Record<number, { ok: boolean; text: string }>>({});

	// How a pack of several episodes is told. Null until the stored value is loaded, so no made-up default shows.
	let pack = $state<'one' | 'each' | null>(null);
	let packBusy = $state(false);
	let packError = $state('');

	async function loadPack() {
		packBusy = true;
		packError = '';
		try {
			pack = (await api.get<{ pack_alerts: 'one' | 'each' }>('/settings/alerts')).pack_alerts;
		} catch (e) {
			packError = message(e);
		} finally {
			packBusy = false;
		}
	}

	async function savePack(v: 'one' | 'each') {
		packBusy = true;
		try {
			pack = (await api.put<{ pack_alerts: 'one' | 'each' }>('/settings/alerts', { pack_alerts: v })).pack_alerts;
			toasts.push(t('settings.alerts.packSaved'), 'ok', { body: v === 'one' ? t('settings.alerts.perPack') : t('settings.alerts.perEpisode') });
		} catch (e) {
			toasts.push(t('settings.alerts.couldntSave'), 'fail', { body: message(e) });
		} finally {
			packBusy = false;
		}
	}

	async function load() {
		try {
			all = (await api.get<{ alerts: AlertView[] }>('/alerts')).alerts;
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
		if (!emailOnly) void loadPack();
	});

	let kindChosen = $state(false);
	const kindGroups = $derived([
		{ id: 'apps', title: t('settings.alerts.kind'), tiles: [
			{ value: 'discord' as const, name: 'Discord', badge: 'Dc', hue: 235 },
			{ value: 'telegram' as const, name: 'Telegram', badge: 'Tg', hue: 200 },
			{ value: 'ntfy' as const, name: 'ntfy', badge: 'nt', hue: 150 },
			{ value: 'gotify' as const, name: 'Gotify', badge: 'Go', hue: 190 },
			{ value: 'pushover' as const, name: 'Pushover', badge: 'Po', hue: 210 },
			{ value: 'email' as const, name: t('settings.alerts.email'), badge: '@', hue: 25 },
			{ value: 'webhook' as const, name: t('settings.alerts.webhookJson'), badge: '{}', hue: 280 }
		] }
	]);
	function pickKind(k: Kind) {
		form = switchKind(form, k);
		kindChosen = true;
	}

	function startAdd() {
		forms.opened();
		busy = false;
		isNew = formOpen = true;
		const kind: Kind = emailOnly ? 'email' : 'discord';
		kindChosen = emailOnly;
		editing = { id: 0, name: '', kind, enabled: true, moments: [...startMoments] };
		form = { name: '', kind, enabled: true, moments: [...startMoments], url: '', smtp_host: '', smtp_port: 587, smtp_security: 'starttls', smtp_from: '', smtp_user: '', smtp_pass: '', staff_to: '', secret: '', webhook_auth: 'sign', bot_token: '', chat_id: '', thread_id: '', server_url: '', topic: '', user_key: '', app_token: '', clear_app_token: false, allow_local_network: false };
		formError = '';
	}

	function startChange(a: AlertView) {
		forms.opened();
		busy = false;
		isNew = false;
		editing = a;
		form = alertForm(a);
		formError = '';
		formOpen = true;
	}

	function toggle(m: Moment, on: boolean) {
		form.moments = on ? [...new Set([...form.moments, m])] : form.moments.filter((x) => x !== m);
	}

	function toggleGroup(ms: readonly Moment[], on: boolean) {
		form.moments = on ? [...new Set([...form.moments, ...ms])] : form.moments.filter((x) => !ms.includes(x));
	}

	async function save(e: SubmitEvent) {
		e.preventDefault();
		if (!formOpen) return;
		busy = true;
		formError = '';
		const sent = forms.sent();
		const name = form.name;
		const id = editing?.id;
		try {
			const body = { ...form, smtp_port: Number(form.smtp_port) };
			if (isNew) await api.post('/alerts', body);
			else await api.put(`/alerts/${editing!.id}`, body);
			toasts.push(t('settings.alerts.saved', { name }), 'ok');
			if (sent.shown()) formOpen = false;
			await load();
			// The same one opened again before the answer: show what was saved, not what was there before.
			const now = all.find((a) => a.id === id);
			if (now && !busy && editing?.id === now.id && sent.reopened()) startChange(now);
		} catch (err) {
			if (sent.shown()) formError = message(err);
			else toasts.push(t('ui.form.saveFailed', { name }), 'fail', { body: message(err) });
		} finally {
			if (sent.latest()) busy = false;
		}
	}

	async function test(a: AlertView) {
		// An Alert still waiting for its token cannot send: say so here instead of a server error.
		if (alertMissing(a)) {
			results = { ...results, [a.id]: { ok: false, text: t('settings.alerts.typeFirst') } };
			return;
		}
		testing = a.id;
		try {
			await api.post(`/alerts/${a.id}/test`);
			results = { ...results, [a.id]: { ok: true, text: t('settings.alerts.testSent', { name: a.name }) } };
		} catch (err) {
			results = { ...results, [a.id]: { ok: false, text: message(err) } };
		} finally {
			testing = 0;
			await load();
		}
	}

	async function remove(a: AlertView) {
		if (!(await ask(t('settings.alerts.confirmRemove', { name: a.name }), { yes: t('ui.ask.remove'), danger: true }))) return;
		try {
			await api.del(`/alerts/${a.id}`);
			toasts.push(t('settings.alerts.removed', { name: a.name }), 'ok');
			await load();
		} catch (err) {
			toasts.push(t('settings.alerts.removeFailed'), 'fail', { body: message(err) });
		}
	}
</script>

<svelte:head><title>{emailOnly ? t('core.settings.email.label') : t('core.settings.alerts.label')} · HolyArrs</title></svelte:head>

<PageHeader title={emailOnly ? t('core.settings.email.label') : t('core.settings.alerts.label')}>
	{#snippet actions()}
		{#if alerts.length}<Button icon="plus" variant="primary" type="button" onclick={startAdd}>{t('settings.alerts.add')}</Button>{/if}
	{/snippet}
</PageHeader>

<p class="small muted lead">
	{emailOnly ? t('settings.alerts.emailLead') : t('settings.alerts.lead')}
</p>

<Sheet bind:open={formOpen} keepTyped title={isNew || !editing ? t('settings.alerts.add') : t('settings.alerts.change', { name: editing.name })} placement="center" size="lg" onclose={() => (editing = null)}>
{#if editing}
	<form class="sc-form" use:firstField onsubmit={save} aria-label={isNew ? t('settings.alerts.add') : t('settings.alerts.change', { name: editing.name })}>
		<SettingsCard title={isNew ? t('settings.alerts.add') : t('settings.alerts.change', { name: editing.name })}>
			{#if isNew}
				<!-- Picked from tiles, as a media server is: the rest of the form follows the kind chosen. -->
				<AppTiles name="al-kind" groups={kindGroups} value={kindChosen ? form.kind : undefined} onpick={pickKind} />
			{/if}
			{#if !isNew || kindChosen}
			<Field id="al-name" label={t('settings.alerts.name')}>
				<input id="al-name" class="input" bind:value={form.name} maxlength="80" required />
			</Field>
			{#if form.kind === 'webhook'}
				<Field id="al-hook" label={t('settings.alerts.hookLink')} hint={t('settings.alerts.hookLinkHint')}>
					<input id="al-hook" class="input mono" bind:value={form.url} autocomplete="off" spellcheck="false" placeholder="https://example.com/holyarrs" />
				</Field>
				<Field id="al-secret" label={t('settings.alerts.secretLabel')} hint={t('settings.alerts.secretHint')}>
					<input id="al-secret" class="input mono" type="password" bind:value={form.secret} autocomplete="new-password" />
				</Field>
				<Field id="al-auth" label={t('settings.alerts.secretDoes')}>
					<select id="al-auth" class="input" bind:value={form.webhook_auth}>
						<option value="sign">{t('settings.alerts.authSign')}</option>
						<option value="bearer">{t('settings.alerts.authBearer')}</option>
						<option value="none">{t('settings.alerts.authNone')}</option>
					</select>
				</Field>
			{:else if form.kind === 'telegram'}
				<Field id="al-tg-token" label={t('settings.alerts.botTokenLabel')} hint={isNew ? t('settings.alerts.botTokenNew') : t('settings.alerts.keptKeep')}>
					<input id="al-tg-token" class="input mono" type="password" bind:value={form.bot_token} autocomplete="new-password" spellcheck="false" placeholder={isNew ? '123456789:AAH…' : editing?.bot_token ? t('settings.alerts.stored') : t('settings.alerts.pasteBot')} />
				</Field>
				<Field id="al-tg-chat" label={t('settings.alerts.chatId')} hint={t('settings.alerts.chatIdHint')}>
					<input id="al-tg-chat" class="input mono" bind:value={form.chat_id} autocomplete="off" spellcheck="false" placeholder={t('settings.alerts.chatIdExample')} />
				</Field>
				<Field id="al-tg-thread" label={t('settings.alerts.threadId')} hint={t('settings.alerts.threadIdHint')}>
					<input id="al-tg-thread" class="input mono" bind:value={form.thread_id} inputmode="numeric" autocomplete="off" spellcheck="false" />
				</Field>
			{:else if form.kind === 'ntfy'}
				<Field id="al-ntfy-server" label={t('settings.alerts.serverAddress')} hint={t('settings.alerts.ntfyServerHint')}>
					<input id="al-ntfy-server" class="input mono" bind:value={form.server_url} autocomplete="off" spellcheck="false" placeholder="https://ntfy.sh" />
				</Field>
				<Field id="al-ntfy-topic" label={t('settings.alerts.topic')} hint={t('settings.alerts.topicHint')}>
					<input id="al-ntfy-topic" class="input mono" bind:value={form.topic} maxlength="64" autocomplete="off" spellcheck="false" placeholder="holyarrs-alerts" />
				</Field>
				<Field id="al-ntfy-token" label={t('settings.alerts.accessTokenLabel')} hint={isNew || !editing?.app_token ? t('settings.alerts.accessTokenNew') : t('settings.alerts.keptKeepServer')}>
					<input id="al-ntfy-token" class="input mono" type="password" bind:value={form.app_token} disabled={form.clear_app_token} autocomplete="new-password" spellcheck="false" placeholder={isNew || !editing?.app_token ? 'tk_…' : t('settings.alerts.stored')} />
				</Field>
				{#if !isNew && editing?.app_token}
					<label class="checkline">
						<input id="al-ntfy-clear" type="checkbox" bind:checked={form.clear_app_token} onchange={() => (form.app_token = '')} />
						<span><b>{t('settings.alerts.removeTokenLabel')}</b><br /><span class="hint">{t('settings.alerts.removeTokenHint')}</span></span>
					</label>
				{/if}
			{:else if form.kind === 'gotify'}
				<Field id="al-gotify-server" label={t('settings.alerts.serverAddress')} hint={t('settings.alerts.gotifyServerHint')}>
					<input id="al-gotify-server" class="input mono" bind:value={form.server_url} autocomplete="off" spellcheck="false" placeholder="https://gotify.example.com" />
				</Field>
				<Field id="al-gotify-token" label={t('settings.alerts.appTokenLabel')} hint={isNew ? t('settings.alerts.gotifyTokenNew') : t('settings.alerts.keptKeepServer')}>
					<input id="al-gotify-token" class="input mono" type="password" bind:value={form.app_token} autocomplete="new-password" spellcheck="false" placeholder={isNew ? '' : editing?.app_token ? t('settings.alerts.stored') : t('settings.alerts.pasteApp')} />
				</Field>
			{:else if form.kind === 'pushover'}
				<Field id="al-push-user" label={t('settings.alerts.userKey')} hint={t('settings.alerts.userKeyHint')}>
					<input id="al-push-user" class="input mono" bind:value={form.user_key} autocomplete="off" spellcheck="false" />
				</Field>
				<Field id="al-push-token" label={t('settings.alerts.appTokenLabel')} hint={isNew ? t('settings.alerts.pushoverTokenNew') : t('settings.alerts.keptKeep')}>
					<input id="al-push-token" class="input mono" type="password" bind:value={form.app_token} autocomplete="new-password" spellcheck="false" placeholder={isNew ? '' : editing?.app_token ? t('settings.alerts.stored') : t('settings.alerts.pasteApp')} />
				</Field>
			{:else if form.kind === 'discord'}
				<Field id="al-url" label={t('settings.alerts.discordLink')} hint={t('settings.alerts.discordLinkHint')}>
					<input id="al-url" class="input mono" bind:value={form.url} autocomplete="off" spellcheck="false" placeholder="https://discord.com/api/webhooks/…" />
				</Field>
			{:else}
				<Field id="al-host" label={t('settings.alerts.mailServer')}>
					<input id="al-host" class="input" dir="ltr" bind:value={form.smtp_host} placeholder="smtp.example.com" autocomplete="off" />
				</Field>
				<div class="two">
					<Field id="al-port" label={t('settings.alerts.port')}>
						<input id="al-port" class="input" type="number" min="1" max="65535" bind:value={form.smtp_port} />
					</Field>
					<Field id="al-sec" label={t('settings.alerts.security')}>
						<select id="al-sec" class="input" bind:value={form.smtp_security}>
							<option value="starttls">{t('settings.alerts.secPort', { name: 'STARTTLS', port: 587 })}</option>
							<option value="tls">{t('settings.alerts.secPort', { name: 'TLS', port: 465 })}</option>
							<option value="none">{t('settings.alerts.secNone')}</option>
						</select>
					</Field>
				</div>
				<Field id="al-from" label={t('settings.alerts.fromAddress')}>
					<input id="al-from" class="input" type="email" bind:value={form.smtp_from} autocomplete="off" />
				</Field>
				<Field id="al-user" label={t('settings.alerts.mailUser')}>
					<input id="al-user" class="input" bind:value={form.smtp_user} autocomplete="off" />
				</Field>
				<Field id="al-pw" label={t('settings.alerts.mailPass')}>
					<input id="al-pw" class="input" type="password" bind:value={form.smtp_pass} autocomplete="new-password" />
				</Field>
				<Field id="al-staff" label={t('settings.alerts.staff')} hint={t('settings.alerts.staffHint')}>
					<input id="al-staff" class="input" bind:value={form.staff_to} placeholder="you@example.com, other@example.com" autocomplete="off" />
				</Field>
			{/if}
			{#each momentGroups as g (g.id)}
				{@const all = g.moments.every((m) => form.moments.includes(m))}
				<fieldset class="moments" data-testid="moments-{g.id}">
					<legend class="label">{t('settings.alerts.whenToSend', { group: g.label })}</legend>
					<p class="hint">{g.hint}</p>
					<div class="moment-toggle"><Button variant="secondary" size="sm" type="button" onclick={(e: MouseEvent) => (toggleGroup(g.moments, !all), changed(e.target))}>{all ? t('settings.alerts.none') : t('settings.alerts.all')}</Button></div>
					{#each g.moments as m (m)}
						<label class="checkline">
							<input type="checkbox" checked={form.moments.includes(m)} onchange={(e) => toggle(m, e.currentTarget.checked)} />
							<span><b>{momentWords[m][0]}</b><br /><span class="hint">{momentWords[m][1]}</span></span>
						</label>
					{/each}
				</fieldset>
			{/each}
			<label class="checkline">
				<input type="checkbox" bind:checked={form.allow_local_network} />
				<span><b>{t('settings.alerts.local')}</b><br /><span class="hint">{t('settings.alerts.localHint')}</span></span>
			</label>
			<label class="checkline">
				<input type="checkbox" bind:checked={form.enabled} />
				<span><b>{t('settings.alerts.send')}</b></span>
			</label>
			{/if}
			{#if formError}<p class="form-error" role="alert">{formError}</p>{/if}
			<FormActions save={t('settings.alerts.save')} disabled={!form.name.trim()} {busy} oncancel={() => (formOpen = false)} cancelLabel={t('settings.alerts.cancel')} />
		</SettingsCard>
	</form>
{/if}
</Sheet>

{#if !loaded}
	<SkSettings rows={4} />
{:else if !hasData}
	<LoadError hasData={false} message={error} onretry={() => { load(); if (packError) loadPack(); }} />
{:else if alerts.length === 0}
	{#if error}<LoadError hasData={true} message={error} onretry={load} />{/if}
	<EmptyState icon="bell" title={t('settings.alerts.none2')} text={t('settings.alerts.noneText')} action={{ label: t('settings.alerts.add'), onclick: startAdd, icon: 'plus' }} />
{:else}
	{#if error}<LoadError hasData={true} message={error} onretry={load} />{/if}
	<ul class="list">
		{#each alerts as a (a.id)}
			{@const missing = alertMissing(a)}
			<li class="card" data-testid="alert">
				<div class="head">
					<h2 class="h3">{a.name}</h2>
					<span class="chip">{kindWord[a.kind] ?? a.kind}</span>
					{#if !a.enabled}<span class="chip">{t('settings.alerts.off')}</span>{/if}
					{#if results[a.id]}<TestTag ok={results[a.id].ok} text={results[a.id].text} app={kindWord[a.kind] ?? a.kind} testid="alert-test" />{/if}
				</div>
				{#if missing}<p class="small" data-testid="alert-needs">{t('settings.alerts.stillNeeds', { what: missingWords(missing) })}</p>{/if}
				<p class="small muted">{a.moments.length ? a.moments.map((m) => momentWords[m]?.[0] ?? m).join(' · ') : t('settings.alerts.noMoments')}</p>
				{#if results[a.id] && !results[a.id].ok}
					<p class="small bad-text" data-testid="alert-result">{results[a.id].text}</p>
				{:else if a.last_error}
					<p class="small bad-text" data-testid="alert-result">{t('settings.alerts.lastFailed', { error: a.last_error })}</p>
				{:else if a.last_sent_at}
					<p class="small muted" data-testid="alert-result">{t('settings.alerts.lastSent', { ago: ago(a.last_sent_at) })}</p>
				{/if}
				<div class="row actions">
					<Button type="button" disabled={testing === a.id} aria-busy={testing === a.id} onclick={() => test(a)}>{t('settings.alerts.sendTest')}</Button>
					<Button variant="secondary" type="button" onclick={() => startChange(a)}>{t('settings.alerts.changeButton')}</Button>
					<Button variant="secondary" type="button" onclick={() => remove(a)} aria-label={t('settings.alerts.removeName', { name: a.name })}>{t('settings.alerts.remove')}</Button>
				</div>
			</li>
		{/each}
	</ul>
{/if}

<!-- when both loads fail, the one error above retries both -->
{#if !emailOnly && !(loaded && !hasData && packError)}
<h2 class="every" id="every-place">{t('settings.alerts.everyPlace')}</h2>
<div class="packs" data-testid="pack-alerts">
<SettingsCard id="pack-alerts" title={t('settings.alerts.packs')} description={t('settings.alerts.packsNote')}>
	{#if pack === null}
		{#if packError}
			<LoadError hasData={false} message={packError} onretry={loadPack} busy={packBusy} />
		{:else}
			<SkSettings rows={1} />
		{/if}
	{:else}
	<fieldset class="pack-choice" disabled={packBusy}>
		<legend class="sr-only">{t('settings.alerts.packLegend')}</legend>
		<label class="checkline">
			<input type="radio" name="pack" value="one" checked={pack === 'one'} onchange={() => savePack('one')} />
			<span><b>{t('settings.alerts.onePack')}</b><br /><span class="hint">{t('settings.alerts.onePackHint')}</span></span>
		</label>
		<label class="checkline">
			<input type="radio" name="pack" value="each" checked={pack === 'each'} onchange={() => savePack('each')} />
			<span><b>{t('settings.alerts.perEpisode')}</b></span>
		</label>
	</fieldset>
	{/if}
</SettingsCard>
</div>
{/if}

<style>
	.every { margin: 32px 0 12px; font: var(--t-headline); }
	/* One gap between the intro, the list and the Season packs card. */
	.packs {
		margin-top: var(--s-4);
	}
	.pack-choice {
		border: 0;
		padding: 0;
		margin: 0;
	}
	.lead {
		margin-bottom: 0;
	}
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
	.actions {
		margin-top: var(--s-3);
		flex-wrap: wrap;
	}
	.two {
		display: grid;
		grid-template-columns: 1fr 1fr;
		gap: var(--s-3);
		margin-top: var(--s-4);
	}
	.two :global(.field + .field) {
		margin-top: 0;
	}
	.moments {
		border: 0;
		padding: 0;
		margin: var(--s-5) 0 0;
	}
	.moment-toggle {
		margin: var(--s-2) 0;
	}
	.bad-text {
		color: var(--fail-text);
	}
	@media (max-width: 600px) {
		.two {
			grid-template-columns: 1fr;
		}
	}
</style>
