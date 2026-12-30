<script lang="ts">
	import { serverWords } from '#lib/core/i18n/server-words.ts';
	// The Status page body: tabs of sections (Status, Jobs, Logs, Updates, Support, About).
	import '#lib/ui/sections.css';
	import Skeleton from '#lib/ui/Skeleton.svelte';
	import Icon from '#lib/ui/Icon.svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import PartsRail from './PartsRail.svelte';
	import IpCard from './IpCard.svelte';
	import RunsTimeline from './RunsTimeline.svelte';
	import WhyNote from './WhyNote.svelte';
	import LogsView from './LogsView.svelte';
	import { supportLinks } from './support-links.ts';
	import { nextRun, until } from './schedules.ts';
	import type { Health } from './types.ts';
	import { everyKind, mergeCopies, needsAttention, nothingLinked, stopped, type StatusGroup, type StatusRow } from './rows.ts';
	import { api } from '../core/api.ts';
	import { ago, bytes, date, dateTime } from '../core/format.ts';
	import { to } from '../core/paths.ts';
	import { session } from '../core/session.svelte.ts';
	import { toasts } from '../core/toasts.svelte.ts';
	import type { HealthCheck, UpdateInfo } from '../core/types.ts';
	import { onMount, untrack } from 'svelte';
	import type { Snippet } from 'svelte';

	// A version as people read it: no leading v.
	const plainVersion = (v: string) => v.trim().replace(/^v/i, '');

	type Disk = { path: string; kind: string; label: string; free_bytes: number; total_bytes: number; full_on?: string };
	type Update = UpdateInfo & { notes?: string };
	type About = { version: string; go: string; os: string; docker: boolean; sqlite: string; migration: number; config_dir: string; start_dir: string; uptime_s: number; started_at: string };

	// Library kind to the plural shown beside each disk.
	const kindWord = (k: string): string => (k === 'movie' ? t('health.sections.movies') : k === 'show' ? t('health.sections.shows') : k === 'music' ? t('health.sections.music') : '');
	const tabs = $derived([
		{ id: 'parts', label: t('health.sections.tabStatus') },
		{ id: 'jobs', label: t('health.sections.tabJobs') },
		...(session.can('users') ? [{ id: 'logs', label: t('health.sections.tabLogs') }] : []),
		{ id: 'updates', label: t('health.sections.tabUpdates') },
		{ id: 'support', label: t('health.sections.tabSupport') },
		{ id: 'about', label: t('health.sections.tabAbout') }
	]);
	// Names of reads an account may not do, mapped to the kind they remove.
	const hiddenKind: Record<string, string> = { 'outside lists': 'lists', alerts: 'alerts' };

	let {
		groups,
		tab,
		ontab,
		canAct,
		busy,
		oncheck,
		oncopies,
		reader,
		failed = [],
		hidden = [],
		checkRuns = 0,
		oncheckall,
		onupdate,
		updates
	}: {
		groups: StatusGroup[];
		tab: string;
		ontab: (t: string) => void;
		canAct: boolean;
		busy: (key: string) => boolean;
		oncheck: (r: StatusRow) => void;
		oncopies: (r: StatusRow) => void;
		reader: HealthCheck | undefined;
		failed?: string[];
		// Reads this account may not do; their kinds are left out.
		hidden?: string[];
		// Goes up after every check, so Storage reloads its disks.
		checkRuns?: number;
		// The summary card's Check again; busy('all') says it is running.
		oncheckall: () => void;
		// The Update button of the row that says a new version is out.
		onupdate: (latest: string) => void;
		// The page draws the Updates tab, so health does not depend on updates.
		updates: Snippet<[{ upd: Update | null; docker: boolean | null; reader: HealthCheck | undefined; checksKnown: boolean; canAct: boolean; onupd: (u: Update) => void }]>;
	} = $props();

	let allJobs = $state(false);
	let disks = $state<Disk[] | null>(null);
	let disksFailed = $state(false);
	let disksBusy = $state(false);
	let upd = $state<Update | null>(null);
	let updFailed = $state(false);
	let srv = $state<Health | null>(null);
	let about = $state<About | null>(null);
	let aboutAt = $state(0);
	let aboutFailed = $state(false);
	let aboutDenied = $state(false);
	// One clock for every relative time, so "in 5 min" keeps counting.
	let now = $state(Date.now());
	let why = $state<ReturnType<typeof WhyNote>>();
	let tablist = $state<HTMLElement>();
	// Tab changes go through the page address and drop focus; this puts it back after a key press.
	let refocus = false;
	let disksAt = 0;
	let disksFor = '';

	const parts = $derived(groups.filter((g) => g.id !== 'jobs'));
	const kinds = $derived(everyKind(parts).filter((k) => !hidden.some((h) => hiddenKind[h] === k.id)));
	// Library rows are folder and disk checks, so they show in Storage beside each disk.
	const libRows = $derived(parts.find((g) => g.id === 'library')?.rows ?? []);
	const backups = $derived(libRows.find((r) => r.key.startsWith('backups')));
	// The key kit's calm recommendation rides on the Backups line; a real warning is a problem row of its own.
	const keyKitNote = $derived(libRows.find((r) => r.key === 'backups:key' && r.tone === 'ok' && r.reason)?.reason);
	const jobs = $derived(groups.find((g) => g.id === 'jobs')?.rows ?? []);
	const allRows = $derived(groups.flatMap((g) => g.rows));
	const problems = $derived(needsAttention(allRows));
	// A connection that is trying again by itself is not asking anything of you.
	const isRetry = (r: StatusRow) => r.word === t('health.run.retrying');
	const newer = $derived(!!upd?.newer);
	const retryRows = $derived(problems.filter(isRetry));
	const dot = ' \u00b7 ';
	// The Update row below says it once, so the health check for it stays out.
	const needItems = $derived(mergeCopies(problems.filter((r) => !isRetry(r) && !(newer && r.group === 'app'))));
	const needCount = $derived(needItems.length + (newer ? 1 : 0));
	const firstFix = $derived(needItems.map((i) => i.row.fix).find(Boolean));
	// The newest time any check ran, said once per section.
	const checkedAt = $derived(allRows.map((r) => r.at).filter((x): x is string => !!x).sort().at(-1));
	const checkedWord = $derived(checkedAt ? t('health.sx.checked', { when: ago(checkedAt, now) }) : '');
	// A fresh install has nothing to check yet, so say that instead of "no problems".
	const empty = $derived(!failed.includes('parts') && nothingLinked(allRows));
	const sumTitle = $derived(needCount ? t(needCount === 1 ? 'health.sx.needOne' : 'health.sx.needMany', { count: needCount }) : failed.includes('parts') ? t('health.headline.none') : empty ? t('health.sections.nothingToCheck') : t('health.headline.fine'));
	const sumSub = $derived([retryRows.length ? t(retryRows.length === 1 ? 'health.sx.retryOne' : 'health.sx.retryMany', { count: retryRows.length }) : '', checkedWord].filter(Boolean).join(' \u00b7 '));
	const upcoming = $derived(jobs.filter((j) => j.nextRun && !stopped(j)).sort((a, b) => Date.parse(a.nextRun!) - Date.parse(b.nextRun!)));
	const recent = $derived(jobs.filter((j) => j.lastRun).sort((a, b) => Date.parse(b.lastRun!) - Date.parse(a.lastRun!)));

	// Reads disks only on the Status tab; groups is read so a live push counts as a change.
	$effect(() => {
		void groups;
		const why = `${tab}:${checkRuns}`;
		if (tab === 'parts') untrack(() => loadDisks(why));
		else disksFor = '';
	});

	// Keeps keyboard focus on the picked tab after the address changes.
	$effect(() => {
		const t = tab;
		if (!refocus) return;
		refocus = false;
		requestAnimationFrame(() => tablist?.querySelector<HTMLElement>(`#st-tab-${t}`)?.focus());
	});

	function tabKey(e: KeyboardEvent) {
		const i = tabs.findIndex((tb) => tb.id === tab);
		const n = e.key === 'ArrowRight' ? i + 1 : e.key === 'ArrowLeft' ? i - 1 : e.key === 'Home' ? 0 : e.key === 'End' ? tabs.length - 1 : -1;
		if (n < 0 || n >= tabs.length || n === i) return;
		e.preventDefault();
		refocus = true;
		tablist?.querySelector<HTMLElement>(`#st-tab-${tabs[n].id}`)?.focus();
		ontab(tabs[n].id);
	}

	// Free space hardly changes: reload on entering Storage and after a check, at most once a minute on live pushes.
	function loadDisks(why: string, pressed = false) {
		if (why === disksFor && Date.now() - disksAt < 60_000) return;
		disksFor = why;
		disksAt = Date.now();
		disksBusy = true;
		api.get<{ disks: Disk[] }>('/health/disks').then(
			(d) => { disks = d.disks; disksFailed = false; },
			() => { disksFailed = true; disks ??= []; if (pressed) toasts.push(t('health.sections.disksFailed'), 'fail'); }
		).finally(() => (disksBusy = false));
	}
	// A press always asks again; the failed line stays until there is an answer, so it never reads "no folders" meanwhile.
	function retryDisks() {
		if (disksBusy) return;
		disksAt = 0;
		loadDisks(disksFor, true);
	}
	function loadUpdate() {
		updFailed = false;
		api.get<Update>('/app/update').then((u) => (upd = u), () => (updFailed = !upd));
	}
	// /health holds the live server numbers; /app/about needs Settings, so a 403 means version only.
	function loadAbout() {
		aboutFailed = false;
		api.get<Health>('/health').then((h) => (srv = h), () => {});
		api.get<About>('/app/about').then(
			(a) => {
				about = a;
				aboutAt = Date.now();
			},
			(e: unknown) => {
				if ((e as { status?: number })?.status === 403) aboutDenied = true;
				else aboutFailed = !about;
			}
		);
	}

	onMount(() => {
		loadUpdate();
		loadAbout();
		const t = setInterval(() => (now = Date.now()), 1000);
		return () => clearInterval(t);
	});

	// Running clock like "0d 00:27:14".
	function uptime(s: number): string {
		const t = Math.floor(Math.max(0, s));
		const two = (n: number) => String(n).padStart(2, '0');
		return `${Math.floor(t / 86400)}d ${two(Math.floor(t / 3600) % 24)}:${two(Math.floor(t / 60) % 60)}:${two(t % 60)}`;
	}
	// Null when the disk size is unknown.
	const usedPct = (d: Disk) => (d.total_bytes > 0 && d.free_bytes >= 0 ? Math.round(((d.total_bytes - d.free_bytes) / d.total_bytes) * 100) : null);
	// A run that should have started already says how late it is.
	function nextWord(j: StatusRow): string {
		if (!j.nextRun || stopped(j) || Number.isNaN(Date.parse(j.nextRun))) return t('health.sections.notPlanned');
		return j.word === t('health.job.running') ? until(j.nextRun, now) : nextRun(j.nextRun, now);
	}
</script>

<div class="secs" data-testid="status-sections">
	<div class="seg" role="tablist" aria-label={t('health.sections.view')} tabindex="-1" bind:this={tablist} onkeydown={tabKey}>
		{#each tabs as tb (tb.id)}
			<button type="button" role="tab" id="st-tab-{tb.id}" aria-selected={tab === tb.id} aria-controls={tab === tb.id ? `st-panel-${tb.id}` : undefined} tabindex={tab === tb.id ? 0 : -1} onclick={() => ontab(tb.id)}>{tb.label}</button>
		{/each}
	</div>

	<div class="panel sx" role="tabpanel" id="st-panel-{tab}" aria-labelledby="st-tab-{tab}">
	{#if tab === 'parts'}
		<section class="sx-sec" aria-label={t('health.sections.tabStatus')}>
			<div class="sx-card sx-sum" data-testid="status-summary">
				<i class="sx-wi big" class:ok={!needCount} aria-hidden="true">{needCount ? '!' : '✓'}</i>
				<div class="sx-tx"><b>{sumTitle}</b>{#if sumSub}<small>{sumSub}</small>{/if}</div>
				{#if canAct}
					<div class="sx-ac">
						<button type="button" class="sx-b" disabled={busy('all')} aria-busy={busy('all')} onclick={oncheckall} data-testid="status-check-all">{t('health.page.checkAgain')}</button>
						{#if needCount > 1 && firstFix}<a class="sx-b p" href={to(firstFix)}>{t('health.sx.fixAll')}</a>{/if}
					</div>
				{/if}
			</div>
		</section>

		{#if needItems.length || newer}
			{#snippet act(x: StatusRow, merged: StatusRow[] | undefined)}
				{#if canAct}
					<span class="sx-ac">
						{#if x.fix}<a class="sx-b p" href={to(x.fix)}>{t('health.rows.fix')}</a>
						{:else if merged}<button type="button" class="sx-b p" disabled={merged.some((m) => busy(m.key))} onclick={() => merged.forEach((m) => oncopies(m))}>{t('settings.libraryFolders.copiesExpected')}</button>
						{:else if x.check}<button type="button" class="sx-b p" disabled={busy(x.key)} aria-busy={busy(x.key)} onclick={() => oncheck(x)}>{x.group === 'jobs' ? t('health.sections.runNow') : t('health.rows.check')}</button>
						{:else if x.copies !== undefined}<button type="button" class="sx-b p" disabled={busy(x.key)} onclick={() => oncopies(x)}>{t('settings.libraryFolders.copiesExpected')}</button>{/if}
					</span>
				{/if}
			{/snippet}
			<section class="sx-sec" aria-labelledby="s-need" data-testid="status-attention">
				<div class="sx-h"><h2 id="s-need">{t('health.sx.needs')}</h2></div>
				<div class="sx-card">
					{#each needItems as it (it.row.key)}
						{@const r = it.row}
						<div class="sx-row" data-key={r.key} data-tone={r.tone}>
							<i class="sx-dot" aria-hidden="true"></i>
							<div class="sx-tx">
								<b>{it.merged ? t('health.sx.foldersCopy', { count: it.merged.length }) : r.name}</b>
								{#if it.merged}<small class="am">{t('health.sx.foldersCopyWhy')}</small>{:else if r.reason}<small class="am">{serverWords(r.reason)}</small>{/if}
							</div>
							{@render act(r, it.merged)}
						</div>
					{/each}
					{#if newer && upd}
						<div class="sx-row" data-testid="status-update-row">
							<i class="sx-dot" aria-hidden="true"></i>
							<div class="sx-tx">
								<b>{t('health.sx.updateOut', { version: plainVersion(upd.latest ?? '') })}</b>
								<small class="am">{t('health.sx.youHave', { version: plainVersion(upd.version) })}</small>
							</div>
							{#if canAct}<span class="sx-ac"><button type="button" class="sx-b p" onclick={() => onupdate(upd?.latest ?? '')}>{t('health.sx.update')}</button></span>{/if}
						</div>
					{/if}
				</div>
			</section>
		{/if}

		{#if retryRows.length}
			<section class="sx-sec" aria-labelledby="s-retry">
				<div class="sx-h"><h2 id="s-retry">{t('health.sx.retrying')}</h2></div>
				<div class="sx-card">
					{#each retryRows as r (r.key)}
						<div class="sx-row" data-key={r.key} data-tone={r.tone}>
							<i class="sx-dot" aria-hidden="true"></i>
							<div class="sx-tx"><b>{r.name}</b>{#if r.reason}<small class="am">{serverWords(r.reason)}</small>{/if}</div>
							{#if canAct && r.check}<span class="sx-ac"><button type="button" class="sx-b" disabled={busy(r.key)} aria-busy={busy(r.key)} onclick={() => oncheck(r)}>{t('health.rows.check')}</button></span>{/if}
						</div>
					{/each}
				</div>
			</section>
		{/if}

		<PartsRail {kinds} {canAct} />

		<section class="sx-sec" aria-labelledby="s-disk">
			<div class="sx-h"><h2 id="s-disk">{t('health.groups.library')}</h2>{#if backups}<span class="sx-nt">{[`${t('health.kind.backups')} ${backups.word.toLowerCase()}`, backups.at ? t('health.sx.checked', { when: ago(backups.at, now) }) : ''].filter(Boolean).join(dot)}</span>{/if}</div>
			<div class="sx-card">
				{#if disks === null}
					<div class="sx-row" role="status"><span class="sx-sr">{t('health.sections.loadingStorage')}</span><Skeleton lines={2} /></div>
				{:else if disksFailed && !disks.length}
					<div class="sx-row"><div class="sx-tx"><small>{t('health.sections.disksFailed')}</small></div><span class="sx-ac"><button type="button" class="sx-b" aria-busy={disksBusy} onclick={retryDisks}>{t('health.sections.tryAgain')}</button></span></div>
				{:else if !disks.length}
					<div class="sx-row"><div class="sx-tx"><small>{t('health.sections.noFolders')}</small></div></div>
				{:else}
					{#each disks as d (d.path)}
						{@const p = usedPct(d)}
						<div class="sx-row sx-disk">
							<div class="sx-tx">
								<b>{d.label || kindWord(d.kind) || t('health.sections.library')}</b>
								<small title={d.path}>{[d.path, p !== null ? t('health.sections.pctUsed', { pct: p }) : ''].filter(Boolean).join(dot)}</small>
								{#if d.full_on}<small data-testid="disk-full-on">{t('health.sections.fullOn', { date: date(d.full_on) })}</small>{/if}
							</div>
							<div class="sx-ac">
								<div class="sx-dsk">
									<b>{[d.free_bytes >= 0 ? `${bytes(d.free_bytes)} ${t('health.sections.free')}` : '', d.total_bytes > 0 ? `${t('health.sections.of')} ${bytes(d.total_bytes)}` : ''].filter(Boolean).join(' ')}</b>
									{#if p !== null}
										<i class="sx-bar" class:warn={p >= 85} role="meter" aria-valuemin={0} aria-valuemax={100} aria-valuenow={p} aria-label={t('health.sections.used', { name: d.label || d.path })}><i style:width="{p}%"></i></i>
									{:else}
										<i class="sx-bar" aria-hidden="true"><i style:width="0%"></i></i>
									{/if}
								</div>
							</div>
						</div>
					{/each}
				{/if}
			</div>
			{#if keyKitNote}<p class="sx-note" style="padding:0" data-testid="key-kit-note">{keyKitNote}</p>{/if}
		</section>

		{#if canAct}<IpCard />{/if}
	{:else if tab === 'jobs'}
		<RunsTimeline {upcoming} {recent} {now} {canAct} {busy} {oncheck} />

		{#if !jobs.length}
			<section class="sx-sec" aria-labelledby="s-jobs">
				<div class="sx-h"><h2 id="s-jobs">{t('health.sections.allJobs')}</h2></div>
				<div class="sx-card"><div class="sx-row"><div class="sx-tx"><small>{failed.includes('jobs') ? t('health.sections.jobsFailed') : t('health.sections.noJobs')}</small></div></div></div>
			</section>
		{:else}
			{#if allJobs}
				<section class="sx-sec" aria-labelledby="s-jobs">
					<div class="sx-h"><h2 id="s-jobs">{t('health.sections.allJobs')}</h2></div>
					<div class="sx-card">
						<div class="sx-th" aria-hidden="true"><span>{t('health.sections.name')}</span><span>{t('health.sections.lastRun')}</span><span>{t('health.sections.nextRun')}</span>{#if canAct}<span class="sx-tha"></span>{/if}</div>
						{#each jobs as r (r.key)}
							<div class="sx-row sx-job" class:act={canAct} data-testid="status-row" data-tone={r.tone} data-key={r.key}>
								<div class="sx-tx"><b>{r.name}</b>{#if r.tone !== 'ok'}<small class="am">{r.tone === 'fail' && r.reason ? r.word + dot + serverWords(r.reason) : r.word}</small>{/if}</div>
								<div class="sx-cl"><span class="sx-k">{t('health.sections.lastRun')}</span>{#if r.lastRun}<time datetime={r.lastRun} title={dateTime(r.lastRun)}>{ago(r.lastRun, now)}</time>{:else}{t('health.sections.notYet')}{/if}</div>
								<div class="sx-cl"><span class="sx-k">{t('health.sections.nextRun')}</span>{nextWord(r)}</div>
								{#if canAct}<span class="sx-ac"><button type="button" class="sx-b q" disabled={busy(r.key)} aria-busy={busy(r.key)} onclick={() => oncheck(r)}>{t('health.sections.runNow')}</button></span>{/if}
							</div>
						{/each}
					</div>
				</section>
			{/if}
			{#if jobs.length > 5 || allJobs}<div class="sx-more"><button type="button" class="sx-b q" aria-expanded={allJobs} onclick={() => (allJobs = !allJobs)}>{allJobs ? t('health.sx.showFewer') : t('health.sx.showAll', { count: jobs.length })}</button></div>{/if}
		{/if}
	{:else if tab === 'logs'}
		<LogsView />
	{:else if tab === 'updates'}
		{#if updFailed && !upd}
			<section class="sx-sec" aria-labelledby="s-upd">
				<div class="sx-h"><h2 id="s-upd">{t('health.groups.app')}</h2></div>
				<div class="sx-card"><div class="sx-row"><div class="sx-tx"><b>{t('health.sections.updFailed')}</b></div><span class="sx-ac"><button type="button" class="sx-b" onclick={loadUpdate}>{t('health.sections.tryAgain')}</button></span></div></div>
			</section>
		{:else}
			{@render updates({ upd, docker: about ? about.docker : null, reader, checksKnown: !failed.includes('health checks'), canAct, onupd: (u) => (upd = u) })}
		{/if}
	{:else if tab === 'support'}
		<div class="sx" data-testid="status-support">
			<section class="sx-sec" aria-labelledby="s-give">
				<div class="sx-h"><h2 id="s-give">{t('health.support.heading')}</h2></div>
				<p class="sx-para">{t('health.support.p1')}</p>
				<p class="sx-para">{t('health.support.p2')}</p>
			</section>
			<section class="sx-sec" aria-labelledby="s-ways">
				<div class="sx-h"><h2 id="s-ways">{t('health.sx.waysToHelp')}</h2></div>
				<div class="sx-card">
					{#each supportLinks as l (l.id)}
						<a class="sx-row" href={l.href} target={l.newTab ? '_blank' : undefined} rel={l.newTab ? 'noopener' : undefined}>
							<span class="sx-ri" aria-hidden="true"><Icon name={l.icon} size={18} /></span>
							<span class="sx-tx"><b>{t(`health.support.${l.id}`)}</b><small>{t(`health.sx.${l.id}Sub`)}</small></span>
							<span class="sx-cv" aria-hidden="true"><svg viewBox="0 0 24 24"><path d="M9 6l6 6-6 6" /></svg></span>
						</a>
					{/each}
				</div>
			</section>
			<section class="sx-sec" aria-labelledby="s-does">
				<div class="sx-h"><h2 id="s-does">{t('health.support.doesHeading')}</h2></div>
				<ul class="sx-card sx-ul">
					<li class="sx-row sx-fund"><i class="sx-dot ok" aria-hidden="true"></i><div class="sx-tx"><b>{t('health.support.does1')}</b></div></li>
					<li class="sx-row sx-fund"><i class="sx-dot ok" aria-hidden="true"></i><div class="sx-tx"><b>{t('health.support.does2')}</b></div></li>
					<li class="sx-row sx-fund"><i class="sx-dot ok" aria-hidden="true"></i><div class="sx-tx"><b>{t('health.support.does3')}</b></div></li>
				</ul>
				<p class="sx-para"><strong>{t('health.support.p3Lead')}</strong> {t('health.support.p3')} {t('health.support.p4')}</p>
			</section>
		</div>
	{:else}
		<section class="sx-sec" aria-labelledby="s-about">
			<div class="sx-h"><h2 id="s-about">{t('health.sections.version')}</h2></div>
			<div class="sx-card">
				{#if aboutFailed && !about}
					<div class="sx-row"><div class="sx-tx"><b>{t('health.sections.aboutFailed')}</b></div><span class="sx-ac"><button type="button" class="sx-b" onclick={loadAbout}>{t('health.sections.tryAgain')}</button></span></div>
				{/if}
				<div class="sx-row">
					<div class="sx-tx">
						<b>{t('health.sections.version')} {about?.version ?? upd?.version ?? (aboutFailed || aboutDenied ? '-' : '…')}</b>
						{#if about}<small><time class="clock" datetime={about.started_at} title={t('health.sections.started', { when: dateTime(about.started_at) })}>{t('health.sections.uptime')} {uptime(about.uptime_s + Math.max(0, now - aboutAt) / 1000)}</time>{dot}{about.docker ? 'Docker' : about.os}</small>{/if}
					</div>
				</div>
			</div>
		</section>

		{#if about}
			<section class="sx-sec" aria-labelledby="s-details">
				<div class="sx-h"><h2 id="s-details">{t('health.sx.details')}</h2></div>
				<div class="sx-card">
					<details class="sx-acc" open>
						<summary class="sx-row"><div class="sx-tx"><b>{t('health.sections.system')}</b><small>{t('health.sx.sysSub')}</small></div><span class="sx-cv" aria-hidden="true"><svg viewBox="0 0 24 24"><path d="M6 9l6 6 6-6" /></svg></span></summary>
						<div class="sx-accb">
							<div class="sx-row sx-kv"><div class="sx-tx"><b>{t('health.sections.uptime')}</b></div><div class="sx-kvv">{uptime(about.uptime_s + Math.max(0, now - aboutAt) / 1000)}</div></div>
							<div class="sx-row sx-kv"><div class="sx-tx"><b>{t('health.sections.system')}</b></div><div class="sx-kvv">{about.os}</div></div>
							<div class="sx-row sx-kv"><div class="sx-tx"><b>{t('health.sections.container')}</b></div><div class="sx-kvv">{about.docker ? t('health.sections.yes') : t('health.sections.no')}</div></div>
							<div class="sx-row sx-kv"><div class="sx-tx"><b>Go</b></div><div class="sx-kvv">{about.go.replace(/^go/, '')}</div></div>
						</div>
					</details>
					<details class="sx-acc">
						<summary class="sx-row"><div class="sx-tx"><b>{t('health.sections.database')}</b><small>{t('health.sx.dbSub')}</small></div><span class="sx-cv" aria-hidden="true"><svg viewBox="0 0 24 24"><path d="M6 9l6 6 6-6" /></svg></span></summary>
						<div class="sx-accb">
							<div class="sx-row sx-kv"><div class="sx-tx"><b>{t('health.sx.engine')}</b></div><div class="sx-kvv">SQLite {about.sqlite}</div></div>
							<div class="sx-row sx-kv"><div class="sx-tx"><b>{t('health.sections.migration')}</b></div><div class="sx-kvv">{about.migration}</div></div>
							{#if srv}<div class="sx-row sx-kv"><div class="sx-tx"><b>{t('health.sections.writes')}</b></div><div class="sx-kvv">{t('health.sections.writesValue', { count: srv.writes, ms: srv.write_wait_p95_ms })}</div></div>{/if}
						</div>
					</details>
					<details class="sx-acc">
						<summary class="sx-row"><div class="sx-tx"><b>{t('health.sx.folders')}</b><small>{t('health.sx.foldersSub')}</small></div><span class="sx-cv" aria-hidden="true"><svg viewBox="0 0 24 24"><path d="M6 9l6 6 6-6" /></svg></span></summary>
						<div class="sx-accb">
							<div class="sx-row sx-kv"><div class="sx-tx"><b>{t('health.sections.configFolder')}</b></div><div class="sx-ac"><span class="sx-kvv"><code>{about.config_dir}</code></span><button type="button" class="sx-b q" onclick={() => navigator.clipboard?.writeText(about?.config_dir ?? '')}>{t('health.sx.copy')}</button></div></div>
							<div class="sx-row sx-kv"><div class="sx-tx"><b>{t('health.sections.startFolder')}</b></div><div class="sx-ac"><span class="sx-kvv"><code>{about.start_dir}</code></span><button type="button" class="sx-b q" onclick={() => navigator.clipboard?.writeText(about?.start_dir ?? '')}>{t('health.sx.copy')}</button></div></div>
						</div>
					</details>
					{#if srv}
						<details class="sx-acc">
							<summary class="sx-row"><div class="sx-tx"><b>{t('health.sx.app')}</b><small>{t('health.sx.appSub')}</small></div><span class="sx-cv" aria-hidden="true"><svg viewBox="0 0 24 24"><path d="M6 9l6 6 6-6" /></svg></span></summary>
							<div class="sx-accb">
								<div class="sx-row sx-kv"><div class="sx-tx"><b>{t('health.sections.urlBase')}</b></div><div class="sx-kvv" data-testid="url-base">{srv.url_base || t('health.sections.urlNone')}</div></div>
								<div class="sx-row sx-kv"><div class="sx-tx"><b>{t('health.sections.liveTabs')}</b></div><div class="sx-kvv">{srv.live_clients}</div></div>
							</div>
						</details>
					{/if}
				</div>
			</section>
		{/if}

		{#if about || session.can('users')}
			<section class="sx-sec" aria-labelledby="s-help">
				<div class="sx-h"><h2 id="s-help">{t('health.sections.help')}</h2></div>
				<div class="sx-card">
					{#if session.can('users')}
						<div class="sx-row wrap">
							<div class="sx-tx"><b>{t('health.sections.bundle')}</b><small>{t('health.sections.helpText')}</small></div>
							<span class="sx-ac"><a class="sx-b q" href={to('/api/v1/support/bundle')} download data-testid="status-support-bundle">{t('settings.logs.download')}</a></span>
						</div>
					{/if}
					{#if about}
						<div class="sx-row">
							<div class="sx-tx"><b>{t('health.sx.copyAll')}</b><small>{t('health.sx.copyAllSub')}</small></div>
							<span class="sx-ac"><button type="button" class="sx-b q" onclick={() => navigator.clipboard?.writeText([`Version: ${about?.version ?? ''}`, `Go: ${about?.go.replace(/^go/, '')}`, `System: ${about?.os}`, `Container: ${about?.docker ? 'yes' : 'no'}`, `Database: SQLite ${about?.sqlite}`, `Database migration: ${about?.migration}`, `Config folder: ${about?.config_dir}`, `Start folder: ${about?.start_dir}`, srv ? `URL base: ${srv.url_base || 'none'}` : '', srv ? `Live update tabs: ${srv.live_clients}` : ''].filter(Boolean).join('\n'))}>{t('health.sx.copy')}</button></span>
						</div>
					{/if}
				</div>
			</section>
		{/if}

		<section class="why-row" aria-labelledby="s-story">
			<div><h2 id="s-story">{t('health.why.title')}</h2><small>{t('health.sections.note')}</small></div>
			<button class="why-btn" type="button" aria-haspopup="dialog" onclick={() => why?.open()} data-testid="why-open"><span class="px" aria-hidden="true">&gt;_</span>{t('health.sections.readNote')}</button>
		</section>
	{/if}
	</div>
	<WhyNote bind:this={why} />
</div>

<style>
	.secs, .panel { display: flex; flex-direction: column; min-width: 0; }
	.secs { gap: 22px; }
	/* Same pill track as the Downloads page. */
	.seg { display: inline-flex; align-self: flex-start; max-width: 100%; overflow-x: auto; scrollbar-width: none; gap: 2px; padding: 3px; border-radius: calc(14px * var(--radius-scale, 1)); background: var(--surface-1); box-shadow: 0 0 0 1px var(--line); }
	.seg:focus { outline: none; }
	.seg::-webkit-scrollbar { display: none; }
	.seg button { position: relative; display: inline-flex; align-items: center; justify-content: center; flex: none; height: 32px; padding: 0 14px; border: 0; border-radius: calc(10px * var(--radius-scale, 1)); background: none; color: var(--text-muted); font: 600 13px/1 var(--font-ui); white-space: nowrap; cursor: pointer; }
	.seg button:hover { color: var(--text); }
	.seg button[aria-selected='true'] { background: var(--seg-thumb); color: var(--text); }
	.seg button:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	@media (pointer: coarse) { .seg button { height: 40px; } }
	@media (max-width: 767px) { .seg { align-self: stretch; gap: 0; } .seg button { flex: 1 1 auto; padding: 0 5px; } }
	.sx-ul { list-style: none; margin: 0; padding: 0; }
	.sx-fund { min-height: 66px; }
	.sx-fund .sx-tx b { font-weight: 500; font-size: 14px; }
	.sx-para { margin: 0; font: 500 14px/1.55 var(--font-ui); color: var(--text-muted); max-width: 62ch; }
	.sx-para strong { color: var(--text); font-weight: 600; }
	.clock { font-family: var(--font-mono, ui-monospace, monospace); font-variant-numeric: tabular-nums; }
	.sx-k { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }
	/* The jobs list: name, last run, next run and Run now in one line; on a phone the times go under the name with their labels. */
	.sx-th { display: grid; grid-template-columns: minmax(0, 1fr) 130px 150px; gap: 14px; align-items: center; height: 40px; padding: 0 16px 0 20px; font: 600 13px/1 var(--font-ui); color: var(--text-muted); border-bottom: 1px solid var(--line); }
	.sx-th:has(.sx-tha) { grid-template-columns: minmax(0, 1fr) 130px 150px 96px; }
	.sx-job { display: grid; grid-template-columns: minmax(0, 1fr) 130px 150px; gap: 14px; }
	.sx-job.act { grid-template-columns: minmax(0, 1fr) 130px 150px 96px; }
	.sx-job + .sx-job { border-top: 1px solid var(--line); }
	.sx-th + .sx-job { border-top: 0; }
	.sx-cl { font: 500 13px/1.3 var(--font-ui); color: var(--text-muted); min-width: 0; }
	.sx-job .sx-ac { justify-content: flex-end; }
	@media (max-width: 767px) {
		.sx-th { display: none; }
		.sx-job, .sx-job.act { grid-template-columns: minmax(0, 1fr) auto; gap: 2px 12px; align-content: center; padding-block: 10px; }
		.sx-job .sx-tx { grid-column: 1; grid-row: 1; }
		.sx-job .sx-cl { grid-column: 1; }
		.sx-job .sx-ac { grid-column: 2; grid-row: 1 / span 3; align-self: center; }
		.sx-k { position: static; width: auto; height: auto; overflow: visible; clip: auto; margin-inline-end: 6px; color: var(--text-muted); opacity: .8; }
	}
	/* Colours match the website's dark and light themes. */
	.why-row { position: relative; display: flex; align-items: center; justify-content: space-between; gap: 16px; padding: 16px 18px; background: var(--surface-1); border: 1px solid var(--line); border-radius: var(--r-md, 12px); }
	.why-row h2 { margin: 0; font-size: 15px; font-weight: 600; color: var(--text); }
	.why-row small { display: block; margin-top: 4px; color: var(--text-muted); font-size: 13px; }
	.why-btn { all: unset; cursor: pointer; flex: none; display: inline-flex; align-items: center; gap: 8px; height: 40px; padding: 0 16px; border-radius: var(--r-btn); background: var(--surface-2, var(--surface-1)); color: var(--text); box-shadow: 0 0 0 1px var(--line); font-size: 13px; font-weight: 500; }
	.why-btn .px { color: var(--text-muted); }
	.why-btn:hover { box-shadow: 0 0 0 1px var(--text-muted); }
	.why-btn:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	@media (pointer: coarse) { .why-btn { height: 44px; } }
	@media (max-width: 520px) { .why-row { flex-direction: column; align-items: flex-start; } }
</style>
