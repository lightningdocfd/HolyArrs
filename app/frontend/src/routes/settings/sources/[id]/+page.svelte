<script lang="ts">
	import { t, appLocale } from '#lib/core/i18n/i18n.svelte.ts';
	import { serverWords } from '#lib/core/i18n/server-words.ts';
	import { SkSettings } from '#lib/ui/sk/index.ts';
	import SettingsCard from '#lib/ui/SettingsCard.svelte';
	import PageHeader from '#lib/ui/PageHeader.svelte';
	import Button from '#lib/ui/Button.svelte';
	import LoadError from '#lib/ui/LoadError.svelte';
	import TestTag from '#lib/ui/TestTag.svelte';
	import ConnectHelp from '#lib/ui/ConnectHelp.svelte';
	import { barHeight, ms, opWords, uses, healthTone, healthWord, pausedUntil, SignInSheet } from '#lib/sources/index.ts';
	import type { SignInAsk, SourceCall, SourceDay, SourceHealth, SourceView } from '#lib/sources/index.ts';
	import { recheckSettingsStatus } from '#lib/alerts/index.ts';
	import { live } from '#lib/core/live.svelte.ts';
	import { onMount } from 'svelte';
	import { page } from '$app/state';
	import { to } from '#lib/core/paths.ts';
	import { api } from '#lib/core/api.ts';
	import { plainMessage as message } from '#lib/core/settings.ts';
	import { ago, protocolWord, words } from '#lib/core/format.ts';
	import { testCount } from '#lib/core/test-tag.ts';

	let src = $state<SourceView | null>(null);
	let days = $state<SourceDay[]>([]);
	let recent = $state<SourceCall[]>([]);
	let span = $state(14);
	let error = $state('');
	let trying = $state(false);
	let tried = $state<{ ok: boolean; text: string; extra?: string; hover?: string } | null>(null);

	// What the site asks of the person before it signs in, as on the list of Indexers.
	let signIn = $state<{ ask: SignInAsk | null; failed: string } | null>(null);

	async function tryNow(said?: { step: string; answer: string; code: string }) {
		if (!src) return;
		trying = true;
		const inWindow = !!signIn;
		try {
			const r = await api.post<{ ok: boolean; text: string; ms: number; sign_in?: SignInAsk }>(`/sources/${src.id}/${said ? 'test' : 'try'}`, said ? { sign_in: said } : undefined);
			// Once closed, the window stays closed.
			if (r.sign_in && !!signIn === inWindow) signIn = { ask: r.sign_in, failed: '' };
			else if (signIn) signIn = r.ok ? null : { ask: null, failed: r.text };
			tried = { ok: r.ok, text: r.text, hover: r.ok ? `${r.text} (${ms(r.ms)})` : '', extra: r.ok ? testCount(r.text) : '' };
		} catch (e) {
			tried = { ok: false, text: message(e) };
			if (signIn) signIn = { ask: null, failed: message(e) };
		} finally {
			trying = false;
			await load();
			void recheckSettingsStatus('source');
		}
	}

	async function load() {
		try {
			const r = await api.get<{ source: SourceView; days: SourceDay[]; recent: SourceCall[] }>(`/sources/${page.params.id}/stats?days=${span}`);
			src = r.source;
			days = r.days;
			recent = r.recent;
			error = '';
		} catch (e) {
			error = message(e);
		}
	}
	$effect(() => {
		void span;
		load();
	});

	onMount(() => live.on('source', (data) => {
		const event = data as { id?: number; health?: SourceHealth };
		if (!trying && src && event?.id === src.id) {
			if (event.health?.state === 'working' && tried && !tried.ok) tried = null;
			void load();
		}
	}));

	const most = $derived(Math.max(0, ...days.map((d) => d.calls)));
	const slowest = $derived(Math.max(0, ...days.map((d) => d.avg_ms)));
	const totals = $derived({
		calls: days.reduce((n, d) => n + d.calls, 0),
		failures: days.reduce((n, d) => n + d.failures, 0),
		grabs: days.reduce((n, d) => n + d.grabs, 0)
	});
	const dayLabel = (d: string) => new Date(d + 'T12:00:00Z').toLocaleDateString(appLocale(), { month: 'short', day: 'numeric' });
	// A failed call's kind (sources/client.go Kind*), in the app's language; an unknown kind reads as the server wrote it.
	const kindKeys: Record<string, string> = { down: 'down', rate_limited: 'rateLimited', login_refused: 'loginRefused', broken_definition: 'brokenDefinition', blocked: 'blocked', failed: 'failed' };
	const kindWord = (k: string) => (kindKeys[k] ? t(`settings.sourceDetail.kind.${kindKeys[k]}`) : words(k));
</script>

{#if signIn && src}
	<SignInSheet name={src.name} ask={signIn.ask} failed={signIn.failed} busy={trying} onanswer={(step, answer, code) => tryNow({ step, answer, code })} onagain={() => tryNow()} onclose={() => (signIn = null)} />
{/if}

<svelte:head><title>{t('settings.sourceDetail.pageTitle', { name: src?.name ?? t('settings.sourceDetail.source') })} · HolyArrs</title></svelte:head>

<PageHeader
	back={{ href: to('/settings/sources'), label: t('settings.sourceDetail.sources') }}
	title={src?.name ?? t('settings.sourceDetail.source')}
	subtitle={src ? t('settings.sourceDetail.subtitle', { format: src.format === 'rss' ? 'RSS' : src.format === 'site' ? t('settings.sources.badgeBuiltIn') : words(src.format), protocol: protocolWord(src.protocol), priority: src.priority, uses: uses(src) }) : undefined}
>
	{#snippet actions()}
		{#if src}
			{#if src.state === 'paused'}<Button type="button" disabled={trying} aria-busy={trying} onclick={() => tryNow()} data-testid="source-try">{t('settings.sourceDetail.tryNow')}</Button>{/if}
			<span class="chip {healthTone(src.health)}" data-testid="health-state">{healthWord(src.health)}</span>
		{/if}
	{/snippet}
</PageHeader>

{#if error && !src}
	<LoadError hasData={false} message={error} onretry={load} />
{:else if !src}
	<SkSettings rows={2} />
{:else}
	{#if error}<LoadError hasData message={error} onretry={load} />{/if}

	<section class="tiles" aria-label={t('settings.sourceDetail.glance')}>
		<div class="card tile">
			<span class="label">{t('settings.sourceDetail.state')}</span>
			<span class="big">{healthWord(src.health)}</span>
			<span class="xs muted" data-testid="source-text">{[serverWords(src.health.text), pausedUntil(src.health) ? `${pausedUntil(src.health)}.` : ''].filter(Boolean).join(' ')}</span>
			{#if tried}<span class="testline" data-testid="source-tried"><TestTag ok={tried.ok} text={tried.text} hover={tried.hover} extra={tried.extra} />{#if !tried.ok}<span class="xs bad-text">{serverWords(tried.text)}<ConnectHelp text={tried.text} /></span>{/if}</span>{/if}
		</div>
		<div class="card tile">
			<span class="label">{t('settings.sourceDetail.lastAnswer')}</span>
			<span class="big" data-testid="last-success">{src.summary.last_success ? ago(src.summary.last_success) : t('settings.sourceDetail.never')}</span>
			<span class="xs muted">{src.summary.last_failure ? t('settings.sourceDetail.lastFailure', { ago: ago(src.summary.last_failure) }) : t('settings.sourceDetail.noFailures')}</span>
		</div>
		<div class="card tile">
			<span class="label">{t('settings.sourceDetail.lastResult')}</span>
			<span class="big" data-testid="last-result">{src.summary.last_result ? ago(src.summary.last_result) : t('settings.sourceDetail.never')}</span>
			<span class="xs muted">{src.summary.last_grab ? t('settings.sourceDetail.lastPick', { ago: ago(src.summary.last_grab) }) : t('settings.sourceDetail.noPick')}</span>
		</div>
		<div class="card tile">
			<span class="label">{t('settings.sourceDetail.today')}</span>
			<span class="big">{src.summary.avg_ms_24h ? ms(src.summary.avg_ms_24h) : t('settings.sourceDetail.noTimes')}</span>
			{#if src.summary.avg_ms_24h}<span class="xs muted">{t('settings.sourceDetail.average')}</span>{/if}
		</div>
		<div class="card tile">
			<span class="label">{t('settings.sourceDetail.lastDays', { n: span })}</span>
			<span class="big">{t('settings.sourceDetail.calls', { n: totals.calls })}</span>
			<span class="xs muted">{t('settings.sourceDetail.failedPicked', { failed: totals.failures, picked: totals.grabs })}</span>
		</div>
	</section>

	<section class="card" aria-labelledby="h-days">
		<div class="row between">
			<h2 id="h-days" class="h2">{t('settings.sourceDetail.overTime')}</h2>
			<label class="xs">
				<span class="sr-only">{t('settings.sourceDetail.daysShown')}</span>
				<select class="input" bind:value={span}>
					<option value={7}>{t('settings.sourceDetail.days', { n: 7 })}</option>
					<option value={14}>{t('settings.sourceDetail.days', { n: 14 })}</option>
					<option value={30}>{t('settings.sourceDetail.days', { n: 30 })}</option>
					<option value={90}>{t('settings.sourceDetail.days', { n: 90 })}</option>
				</select>
			</label>
		</div>
		{#if days.length === 0}
			<p class="small muted empty-chart">{t('settings.sourceDetail.noCalls')}</p>
		{:else}
		<p class="xs muted legend"><span class="key calls"></span> {t('settings.sourceDetail.answered')} <span class="key fails"></span> {t('settings.sourceDetail.failed')} <span class="key grabs"></span> {t('settings.sourceDetail.picked')} · {t('settings.sourceDetail.utc')}</p>
		<div class="bars" role="img" aria-label={t('settings.sourceDetail.chartLabel')}>
			{#each days as d (d.day)}
				<div class="day" title={t('settings.sourceDetail.dayTitle', { day: dayLabel(d.day), calls: d.calls, failed: d.failures, picked: d.grabs, avg: ms(d.avg_ms) })}>
					<div class="stack">
						<span class="bar calls" style="height: {barHeight(d.calls - d.failures, most)}%"></span>
						<span class="bar fails" style="height: {barHeight(d.failures, most)}%"></span>
					</div>
					{#if d.grabs}<span class="dot" aria-hidden="true">{d.grabs}</span>{/if}
				</div>
			{/each}
		</div>
		<h3 class="h3" style="margin-top: var(--s-5)">{t('settings.sourceDetail.responseTime')}</h3>
		{#if slowest === 0}
			<p class="small muted empty-chart">{t('settings.sourceDetail.noTimes')}</p>
		{:else}
		<div class="bars short" role="img" aria-label={t('settings.sourceDetail.timeLabel')}>
			{#each days as d (d.day)}
				<div class="day" title={t('settings.sourceDetail.timeTitle', { day: dayLabel(d.day), avg: ms(d.avg_ms) })}><div class="stack"><span class="bar time" style="height: {barHeight(d.avg_ms, slowest)}%"></span></div></div>
			{/each}
		</div>
		<div class="ends xs muted"><span>{days.length ? dayLabel(days[0].day) : ''}</span><span>{days.length ? dayLabel(days[days.length - 1].day) : ''}</span></div>
		{/if}
		{/if}
	</section>

	<SettingsCard title={t('settings.sourceDetail.recent')}>
		{#if recent.length === 0}
			<p class="small muted">{t('settings.sourceDetail.noRecent')}</p>
		{:else}
			<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
			<div class="table-scroll" tabindex="0" role="region" aria-label={t('settings.sourceDetail.recent')}>
				<table class="calls-table">
					<thead><tr><th>{t('settings.sourceDetail.when')}</th><th>{t('settings.sourceDetail.what')}</th><th>{t('settings.sourceDetail.result')}</th><th>{t('settings.sourceDetail.time')}</th></tr></thead>
					<tbody>
						{#each recent as c, i (i)}
							<tr data-testid="call">
								<td>{ago(c.at)}</td>
								<td>{opWords[c.op] ?? c.op}</td>
								<td class:bad-text={!c.ok}>{c.ok ? t('settings.sourceDetail.answeredCell') : kindWord(c.error_kind || 'failed')}</td>
								<td>{ms(c.ms)}</td>
							</tr>
						{/each}
					</tbody>
				</table>
			</div>
		{/if}
	</SettingsCard>
{/if}

<style>
	.testline { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 8px; margin-top: 4px; }
	.tiles {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(170px, 1fr));
		gap: var(--s-3);
		margin-bottom: var(--s-4);
	}
	.tiles .card {
		margin-top: 0;
	}
	.tile {
		display: flex;
		flex-direction: column;
		gap: var(--s-1);
	}
	.big {
		font-size: 1.35rem;
		font-weight: var(--weight-semibold);
	}
	.between {
		justify-content: space-between;
		align-items: center;
	}
	.legend {
		margin-top: var(--s-2);
	}
	.empty-chart {
		margin-top: var(--s-4);
	}
	.key {
		display: inline-block;
		width: 10px;
		height: 10px;
		border-radius: calc(2px * var(--radius-scale, 1));
		margin: 0 4px 0 8px;
		vertical-align: middle;
	}
	.bars {
		display: flex;
		align-items: flex-end;
		gap: 2px;
		height: 140px;
		margin-top: var(--s-3);
	}
	.bars.short {
		height: 70px;
	}
	.day {
		flex: 1;
		height: 100%;
		display: flex;
		flex-direction: column;
		justify-content: flex-end;
		align-items: center;
		position: relative;
		min-width: 0;
	}
	.stack {
		width: 100%;
		height: 100%;
		display: flex;
		flex-direction: column-reverse;
	}
	.bar {
		display: block;
		width: 100%;
	}
	.calls,
	.bar.calls {
		background: var(--ok);
	}
	.fails,
	.bar.fails {
		background: var(--fail);
	}
	.grabs {
		background: var(--accent);
	}
	.bar.time {
		background: var(--text-muted);
		opacity: 0.6;
	}
	.dot {
		position: absolute;
		top: -2px;
		font-size: 10px;
		line-height: 14px;
		min-width: 14px;
		text-align: center;
		border-radius: var(--r-pill);
		background: var(--accent-fill);
		color: var(--text-on-red);
	}
	.ends {
		display: flex;
		justify-content: space-between;
		margin-top: var(--s-1);
	}
	.calls-table {
		width: 100%;
		border-collapse: collapse;
		font-size: 0.9rem;
	}
	.calls-table th,
	.calls-table td {
		text-align: start;
		padding: var(--s-2) var(--s-2);
		overflow-wrap: anywhere;
		border-bottom: 1px solid var(--line);
	}
	.bad-text {
		color: var(--fail-text);
	}
	.table-scroll {
		max-width: 100%;
		overflow-x: auto;
		overscroll-behavior-inline: contain;
	}
	.sr-only {
		position: absolute;
		width: 1px;
		height: 1px;
		overflow: hidden;
		clip: rect(0 0 0 0);
	}
</style>
