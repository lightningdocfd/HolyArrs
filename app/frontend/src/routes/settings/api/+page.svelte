<script lang="ts">
	import { copyText } from '#lib/ui/clipboard.ts';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { SkSettings } from '#lib/ui/sk/index.ts';
	import Field from '#lib/ui/Field.svelte';
	import SettingsCard from '#lib/ui/SettingsCard.svelte';
	import PageHeader from '#lib/ui/PageHeader.svelte';
	import AdminLinkButton from '#lib/ui/AdminLinkButton.svelte';
	import Button from '#lib/ui/Button.svelte';
	import LoadError from '#lib/ui/LoadError.svelte';
	import Icon from '#lib/ui/Icon.svelte';
	import MoreOptions from '#lib/ui/MoreOptions.svelte';
	import { ApiKeysCard, SeerrCard } from '#lib/arrapi/index.ts';
	import Words from '#lib/ui/Words.svelte';
	import { curl, filterOps, groups, operations, type ApiOp, type Spec } from '#lib/arrapi/index.ts';
	import { onMount } from 'svelte';
	import { to } from '#lib/core/paths.ts';
	import { api } from '#lib/core/api.ts';
	import { plainMessage as message } from '#lib/core/settings.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import { session } from '#lib/core/session.svelte.ts';

	let spec = $state<Spec | null>(null);
	let ops = $state<ApiOp[]>([]);
	let q = $state('');
	let error = $state('');
	let loading = $state(false);
	let open = $state<string | null>(null);
	const shown = $derived(groups(filterOps(ops, q)));
	const base = $derived(typeof location === 'undefined' ? to('/api/v1') : `${location.origin}${to('/api/v1')}`);
	const examples = $derived([
		{ what: t('settings.api.exHealth'), cmd: curl(base, 'GET', '/health') },
		{ what: t('settings.api.exTitles'), cmd: curl(base, 'GET', '/titles') },
		{ what: t('settings.api.exDownloads'), cmd: curl(base, 'GET', '/downloads/view') },
		{ what: t('settings.api.exFeed'), cmd: curl(base, 'POST', '/schedules/feed_check/run') }
	]);

	async function copy(text: string, done = t('settings.api.copied')) {
		try {
			if (!(await copyText(text))) throw new Error('copy');
			toasts.push(done, 'ok');
		} catch {
			toasts.push(t('settings.api.copyFailed'), 'fail', { body: t('settings.api.copyFailedBody') });
		}
	}


	async function load() {
		loading = true;
		error = '';
		try {
			spec = await api.get<Spec>('/openapi.json');
			ops = operations(spec);
		} catch (e) {
			error = message(e);
		} finally {
			loading = false;
		}
	}

	onMount(() => {
		void load();
	});
</script>

<svelte:head><title>{t('core.settings.api.label')} · HolyArrs</title></svelte:head>

<PageHeader title={t('core.settings.api.label')} />

<div class="sc-form">
<SettingsCard id="keys-card" title={t('settings.api.keysTitle')} description={t('settings.api.keysHint')}>
	<!-- Everyone keeps their own keys in My account; here the owner sees everyone's. -->
	{#if session.s.role === 'owner'}
		<ApiKeysCard />
	{:else}
		<div class="srow"><p class="hint below"><Words key="settings.api.keysMine" links={{ a: to('/settings/account#keys-me') }} /></p></div>
	{/if}
	<div class="srow base" id="api-start">
		<div class="txt"><span class="label">{t('settings.api.baseTitle')}</span><span class="hint">{t('settings.api.baseHint')}</span></div>
		<div class="ctl">
			<div class="cmd address">
				<code data-testid="api-base">{base}</code>
				<Button variant="plain" type="button" onclick={() => copy(base)} aria-label={t('settings.api.copyBase')}><Icon name="copy" size={16} /></Button>
			</div>
		</div>
	</div>
</SettingsCard>

<SeerrCard />
</div>

<div class="ref">
<MoreOptions label={t('settings.api.reference')}>
	<SettingsCard title={t('settings.api.openapi')}>
		<div class="srow">
			<div class="txt"><span class="label mono">openapi.json</span><span class="hint">{t('settings.api.openapiHint')}</span></div>
			<div class="ctl"><AdminLinkButton href={to(`/api/v1/openapi.json`)} target="_blank" rel="noopener">{t('settings.api.openFile')}</AdminLinkButton></div>
		</div>
	</SettingsCard>

	{#if spec?.['x-holyarrs-scopes']}
		<div data-testid="api-scopes">
			<SettingsCard title={t('settings.api.scopes')}>
				{#each Object.entries(spec['x-holyarrs-scopes']) as [name, note] (name)}
					<div class="srow scope">
						<div class="txt"><span class="label mono">{name}</span></div>
						<p class="hint scope-note">{note}</p>
					</div>
				{/each}
			</SettingsCard>
		</div>
	{/if}

	<SettingsCard title={t('settings.api.examples')} description={t('settings.api.exampleHint')}>
		{#each examples as e (e.cmd)}
			<div class="srow">
				<div class="txt"><span class="label">{e.what}</span></div>
				<div class="below">
					<div class="cmd">
						<code class="mono xs">{e.cmd}</code>
						<Button variant="plain" type="button" onclick={() => copy(e.cmd)} aria-label={t('settings.api.copyWhat', { what: e.what })}><Icon name="copy" size={16} /></Button>
					</div>
				</div>
			</div>
		{/each}
	</SettingsCard>

	<div data-testid="api-routes">
		<SettingsCard id="api-routes" title={t('settings.api.routes')}>
			{#if error}
				<LoadError hasData={false} message={error} onretry={load} busy={loading} />
			{:else if !spec}
				<SkSettings rows={2} />
			{:else}
				<Field id="api-q" label={t('settings.api.find')}>
					<input id="api-q" class="input" type="search" bind:value={q} placeholder={t('settings.api.findExample')} autocomplete="off" />
				</Field>
				<p class="xs muted" role="status">{t('settings.api.count', { shown: filterOps(ops, q).length, total: ops.length })}</p>
				{#each shown as g (g.tag)}
					<h3>{g.tag}</h3>
					<ul class="ops">
						{#each g.ops as o (o.method + o.path)}
							{@const id = o.method + ' ' + o.path}
							<li data-testid="api-op">
								<button class="op" type="button" aria-expanded={open === id} onclick={() => (open = open === id ? null : id)}>
									<span class="m m-{o.method.toLowerCase()}">{o.method}</span>
									<code class="p">{o.path}</code>
									<span class="s small">{o.summary}</span>
								</button>
								{#if open === id}
									<div class="more small">
										<p>{o.description}</p>
										<p class="xs muted">{t('settings.api.scope')} <code>{o.scope}</code> · {t('settings.api.needs')} <code>{o.permission}</code></p>
									</div>
								{/if}
							</li>
						{/each}
					</ul>
				{/each}
			{/if}
		</SettingsCard>
	</div>
</MoreOptions>
</div>

<style>
	/* The reference fold keeps the page's own gap (the cards above) and the same left edge. */
	.ref :global(.more-options) { margin-top: 0; }
	.ref :global(.more-options > summary) { padding-inline: 0; }
	.ref :global(.more-body) { gap: 22px; padding-top: 0; }
	/* Addresses and commands are mono text with a copy button; Settings draws no box behind them. */
	.cmd {
		display: flex;
		align-items: center;
		gap: var(--s-2);
		min-height: 40px;
	}
	.cmd code {
		flex: 1;
		min-width: 0;
		overflow-wrap: anywhere;
		white-space: pre-wrap;
		padding-block: var(--s-2);
	}
	.cmd :global(button) { flex: none; min-width: var(--tap); min-height: var(--tap); }
	.base .cmd { max-width: 100%; }
	.scope { align-items: start; }
	.scope-note { margin: 0; overflow-wrap: anywhere; }
	.ops {
		list-style: none;
		padding: 0;
		margin: 0;
	}
	.ops li {
		border-top: 1px solid var(--line);
	}
	.op {
		display: flex;
		flex-wrap: wrap;
		gap: var(--s-2);
		align-items: baseline;
		width: 100%;
		text-align: start;
		background: none;
		border: 0;
		color: var(--text);
		padding: var(--s-2) 0;
		cursor: pointer;
		font: inherit;
	}
	.m {
		font-family: var(--font-mono);
		font-size: 0.75rem;
		font-weight: 600;
		min-width: 4.5em;
	}
	.p {
		font-family: var(--font-mono);
		font-size: 0.8125rem;
		overflow-wrap: anywhere;
		min-width: 0;
	}
	.s {
		color: var(--text-muted, var(--text));
	}
	.more {
		padding: 0 0 var(--s-3);
		overflow-wrap: anywhere;
	}
	code {
		font-family: var(--font-mono);
	}
	@media (max-width: 600px) {
		/* The address takes the row's width under its words, so the long URL wraps instead of squeezing them. */
		.srow.base { grid-template-columns: minmax(0, 1fr); row-gap: 8px; padding-block: 10px; }
		.srow.base > .ctl { justify-self: stretch; }
		.base .cmd { flex: 1; }
	}
	@media (max-width: 767px) and (pointer: coarse) {
		.op { min-height: 44px; }
	}
</style>
