<script lang="ts">
	import PageLoader from '#lib/ui/PageLoader.svelte';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import LoadError from '#lib/ui/LoadError.svelte';
	import SegmentedControl from '#lib/ui/SegmentedControl.svelte';
	import type { IconName } from '#lib/ui/Icon.svelte';
	import Sheet from '#lib/ui/Sheet.svelte';
	import Button from '#lib/ui/Button.svelte';
	import IconButton from '#lib/ui/IconButton.svelte';
	import Popover from '#lib/ui/Popover.svelte';
	import { onMount } from 'svelte';
	// Below ~520px the mode switch uses short labels; the full label stays as the name.
	let short = $state(false);
	let modeEl: HTMLElement | undefined = $state();
	onMount(() => {
		const mq = window.matchMedia('(max-width: 519px)');
		short = mq.matches;
		const on = (e: MediaQueryListEvent) => (short = e.matches);
		mq.addEventListener('change', on);
		return () => mq.removeEventListener('change', on);
	});
	$effect(() => {
		void short;
		const full = [t('library.stats.files'), t('library.stats.watched')];
		modeEl?.querySelectorAll('button').forEach((b, i) => { b.setAttribute('aria-label', full[i]); b.title = full[i]; });
	});
	import { to } from '#lib/core/paths.ts';
	import { api, message } from '#lib/core/api.ts';
	import { bytes, ago } from '#lib/core/format.ts';
	import { plainReason } from '#lib/core/plain.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import { session } from '#lib/core/session.svelte.ts';
	import { t, tn } from '#lib/core/i18n/i18n.svelte.ts';
	import Avatar from '#lib/ui/Avatar.svelte';
	import { LibraryToolPage, WatchedCleanup, statFacts as factOrder, statValue as valueLabel, statUnit as unitWord, type KindStats, type Watched } from '#lib/mediafiles/index.ts';

	// Library stats: what the files are (Your files) and who watched what on the media servers.

	type Tab = 'files' | 'watched';
	let tab = $state<Tab>('files');

	let kinds = $state<KindStats[]>([]);
	let kind = $state('');
	let loaded = $state(false);
	let error = $state('');
	const shown = $derived(kinds.find((k) => k.kind === kind) ?? kinds[0]);
	// A card whose only bar is "unreadable" or "not checked" says nothing new; show it once, not on every card.
	const shownFacts = $derived.by(() => {
		if (!shown) return [];
		const all = factOrder.filter((f) => shown.facts[f]?.length);
		const real = all.filter((f) => shown.facts[f].some((b) => b.value !== 'unknown' && b.value !== 'unchecked' && b.value !== 'unsupported'));
		// Keep a way into each problem list even when the other facts have real values.
		for (const value of ['unknown', 'unchecked']) {
			if (!real.some((f) => shown.facts[f].some((b) => b.value === value))) {
				const fact = all.find((f) => shown.facts[f].some((b) => b.value === value));
				if (fact) real.push(fact);
			}
		}
		return real.length ? real : all.slice(0, 1);
	});
	type StatFile = { id: number; title_id: number; title: string; path: string; size: number };
	const uncheckedFact = $derived(shown?.facts.resolution?.some((b) => b.value === 'unchecked') ? 'resolution' : 'container');
	const unchecked = $derived(shown?.facts[uncheckedFact]?.find((b) => b.value === 'unchecked')?.files ?? 0);

	let filesOpen = $state(false);
	let fileFilter = $state.raw<{ kind: string; fact: string; bucket: string }>();
	let fileTotal = $state(0);
	let fileRows = $state<StatFile[]>([]);
	let nextFile = $state(0);
	let filesPending = $state(false);
	let filesError = $state('');

	function openFiles(kind: string, fact: string, bucket: string, total: number) {
		fileFilter = { kind, fact, bucket };
		fileTotal = total;
		fileRows = [];
		results = [];
		nextFile = 0;
		filesOpen = true;
		void loadFiles();
	}

	async function loadFiles() {
		const filter = fileFilter;
		if (!filter) return;
		filesPending = true;
		filesError = '';
		try {
			const query = new URLSearchParams({ ...filter, after: String(nextFile) });
			const page = await api.get<{ files: StatFile[]; next?: number }>(`/library/stats?${query}`);
			if (filter !== fileFilter) return;
			fileRows = [...fileRows, ...page.files];
			nextFile = page.next ?? 0;
		} catch (e) {
			if (filter === fileFilter) filesError = message(e);
		} finally {
			if (filter === fileFilter) filesPending = false;
		}
	}

	type Checked = StatFile & { result: 'read' | 'unsupported' | 'failed' | 'missing'; facts: string[]; reason?: string };
	let checking = $state(false);
	let results = $state.raw<Checked[]>([]);
	// Problems first, so what still needs a look is at the top.
	const groups = $derived(
		(['failed', 'missing', 'unsupported', 'read'] as const).map((result) => ({ result, files: results.filter((r) => r.result === result) })).filter((g) => g.files.length)
	);
	const groupName = { failed: 'library.stats.value.unknown', missing: 'mediafiles.filter.fileMissing', unsupported: 'library.stats.value.unsupported', read: 'health.at.checked' };

	// Reads every file on the list again, a few at a time; closing the list stops it.
	async function checkFiles() {
		const filter = fileFilter;
		if (!filter || checking) return;
		const going = () => filesOpen && filter === fileFilter;
		checking = true;
		results = [];
		try {
			let after = 0;
			do {
				const query = new URLSearchParams({ ...filter, after: String(after) });
				const page = await api.get<{ files: StatFile[]; next?: number }>(`/library/stats?${query}`);
				for (let i = 0; i < page.files.length && going(); i += 10) {
					const r = await api.post<{ files: Checked[] }>('/library/stats/check', { file_ids: page.files.slice(i, i + 10).map((f) => f.id) });
					if (going()) results = [...results, ...r.files];
				}
				after = page.next ?? 0;
			} while (after && going());
		} catch (e) {
			toasts.push(message(e), 'fail');
		} finally {
			checking = false;
			void load();
		}
	}

	async function load() {
		try {
			kinds = (await api.get<{ kinds: KindStats[] }>('/library/stats')).kinds ?? [];
			if (!kinds.some((k) => k.kind === kind)) kind = kinds[0]?.kind ?? '';
			error = '';
		} catch (e) {
			error = message(e);
		} finally {
			loaded = true;
		}
	}

	let watched = $state<Watched | null>(null);
	let wError = $state('');
	async function loadWatched() {
		try {
			watched = await api.get<Watched>('/library/stats/watched');
			wError = '';
		} catch (e) {
			wError = message(e);
		}
	}
	onMount(() => {
		if (new URLSearchParams(location.search).get('tab') === 'watched') tab = 'watched';
		void load();
		void loadWatched();
	});
	function pickTab(v: Tab) {
		tab = v;
		const u = new URL(location.href);
		if (v === 'watched') u.searchParams.set('tab', 'watched');
		else u.searchParams.delete('tab');
		history.replaceState(history.state, '', u);
	}
	const isOwner = $derived(session.s.role === 'owner');
</script>

<svelte:head><title>{t('library.stats.title')} · HolyArrs</title></svelte:head>

<LibraryToolPage title={t('library.stats.title')}>
	{#snippet bar()}
		<span class="tp-gap"></span>
		{#if tab === 'files' && !error && loaded && kinds.length > 1 && !(shown.files === 0 && kinds.every((k) => k.files === 0))}
			<div class="sm-kind"><SegmentedControl size="sm" fit label={t('library.stats.kind')} options={kinds.map((k) => ({ value: k.kind, label: t('library.stats.kind.' + k.kind), icon: ({ movies: 'film', shows: 'tv', music: 'music' } as Record<string, IconName>)[k.kind] }))} bind:value={kind} testid="stats-kind" /></div>
		{/if}
		<div class="sm-mode" bind:this={modeEl}><SegmentedControl size="sm" label={t('library.stats.title')} options={[{ value: 'files', label: short ? t('library.stats.filesShort') : t('library.stats.files') }, { value: 'watched', label: short ? t('library.stats.watchedShort') : t('library.stats.watched') }] as { value: Tab; label: string }[]} value={tab} onchange={pickTab} testid="stats-tab" /></div>
	{/snippet}

{#if tab === 'files'}
	{#if error}
		<LoadError hasData={false} message={plainReason(error).text} onretry={load} />
	{:else}
	<PageLoader loading={!loaded} label={t('library.stats.loading')}>
	{#if !shown || shown.files === 0 && kinds.every((k) => k.files === 0)}
		<EmptyState icon="gauge" title={t('library.stats.empty')} text={t('library.stats.emptyText')} />
	{:else}
		<div class="tiles" data-testid="stats-totals">
			<div class="tp-sheet tile"><span class="lab">{t('library.stats.titles')}</span><b>{shown.titles.toLocaleString()}</b></div>
			<div class="tp-sheet tile"><span class="lab">{t('library.stats.fileCount')}</span><b>{shown.files.toLocaleString()}</b></div>
			<div class="tp-sheet tile"><span class="lab">{t('library.stats.onDisk')}</span><b>{bytes(shown.bytes)}</b></div>
			<div class="tp-sheet tile"><span class="lab">{t('library.stats.value.unchecked')}</span><span class="with-list"><b>{unchecked.toLocaleString()}</b>{#if unchecked}<IconButton icon="list" size="sm" tipSide="below-end" label={`${t('library.stats.fileCount')} · ${t('library.stats.value.unchecked')}`} onclick={() => openFiles(shown.kind, uncheckedFact, 'unchecked', unchecked)} />{/if}</span></div>
		</div>
		<div class="grid">
			{#each shownFacts as f (f)}
				<section class="tp-sheet fact" data-testid="stats-fact">
					<h2 class="fh">{t('library.stats.fact.' + f)}</h2>
					<ul>
						{#each shown.facts[f] as b (b.value)}
							<li>
								{#if b.value === 'unknown' || b.value === 'unsupported'}
									<span class="nm hinted"><span class="tx">{valueLabel(f, b.value, t)}</span><Popover label={t('library.stats.value.' + b.value)} icon="info" width={260} portal><p class="hint">{t('library.stats.value.' + b.value + 'Hint')}</p></Popover></span>
								{:else}
									<span class="nm">{valueLabel(f, b.value, t)}</span>
								{/if}
								<span class="bar" aria-hidden="true"><i style="transform: scaleX({shown.files ? b.files / shown.files : 0})"></i></span>
								<span class="num with-list">
									{b.files.toLocaleString()} · {bytes(b.bytes)}
									<IconButton icon="list" size="sm" tipSide="below-end" label={`${t('library.stats.fileCount')} · ${valueLabel(f, b.value, t)} · ${t('library.stats.fact.' + f)}`} onclick={() => openFiles(shown.kind, f, b.value, b.files)} data-testid="stats-files" />
								</span>
							</li>
						{/each}
					</ul>
				</section>
			{/each}
		</div>
	{/if}
	</PageLoader>
	{/if}
{:else}
	{#if wError && !watched}
		<LoadError hasData={false} message={plainReason(wError).text} onretry={loadWatched} />
	{:else}
	<PageLoader loading={!watched} label={t('library.stats.loading')}>
	{#if watched && !watched.enabled}
		<EmptyState icon="eye" title={t('library.stats.offTitle')} text={isOwner ? t('library.stats.offOwner') : t('library.stats.offText')} action={isOwner ? { label: t('library.stats.openMediaServers'), href: to('/settings/media-servers') } : undefined} />
	{:else if watched && !watched.read_at}
		<EmptyState icon="clock" title={t('library.stats.firstTitle')} text={t('library.stats.firstText')} />
	{:else if watched}
		<p class="help">{t('library.stats.watchedHelp')}{#if watched.people?.length} {t('library.stats.lastRead', { ago: ago(watched.read_at) })}{/if}</p>
		{#if !watched.people?.length}
			<EmptyState icon="eye" title={t('library.stats.noMatch', { ago: ago(watched.read_at) })} compact />
		{:else}
		<div class="tp-sheet">
			<ul class="tp-rows people">
				{#each watched.people as p (p.key)}
					<li class="person" data-testid="stats-person">
						<Avatar name={p.user_name || p.name} src={p.avatar} size={36} />
						<div class="who">
							<span class="name">{p.linked && p.user_name ? p.user_name : p.name}</span>
							<span class="tp-sub">{p.server}{p.linked && p.user_name && p.user_name !== p.name ? ` · ${p.name}` : ''}{#if !p.linked}{' '}<span class="chip">{t('library.stats.notLinked')}</span>{/if}</span>
						</div>
						<span class="counts">
							<span>{unitWord('movie', p.movies, t)}</span>
							<span>{unitWord('episode', p.episodes, t)}</span>
							<span>{unitWord('play', p.plays, t)}</span>
							{#if p.last_watched_at}<span class="muted">{t('library.stats.lastWatched', { ago: ago(p.last_watched_at) })}</span>{/if}
						</span>
					</li>
				{/each}
			</ul>
		</div>
		{#if isOwner || session.s.role === 'admin'}<WatchedCleanup />{/if}
		{/if}
	{/if}
	</PageLoader>
	{/if}
{/if}
</LibraryToolPage>

<Sheet bind:open={filesOpen} size="lg" title={fileFilter ? valueLabel(fileFilter.fact, fileFilter.bucket, t) : ''} description={fileFilter ? t('library.stats.kind.' + fileFilter.kind) + ' · ' + t('library.stats.fact.' + fileFilter.fact) + ' · ' + t('library.stats.fileCount') + ' ' + fileTotal.toLocaleString() : undefined}>
	{#if fileRows.length}
		<div class="check">
			<Button variant="secondary" icon="refresh" onclick={checkFiles} disabled={checking} busy={checking} data-testid="stats-check">{t('updates.band.checkNow')}</Button>
			<span role="status">{#if checking}{t('home.checking')}{' · '}{/if}{#if checking || results.length}{tn('mediafiles.unit.file', results.length)}{/if}</span>
		</div>
	{/if}
	{#if results.length}
		{#each groups as g (g.result)}
			<section class="result" data-testid="stats-result-{g.result}">
				<h3>{t(groupName[g.result])} · {g.files.length.toLocaleString()}</h3>
				{#if g.result === 'unsupported'}<p>{t('library.stats.value.unsupportedHint')}</p>{/if}
				<ul class="stat-files">
					{#each g.files as file (file.id)}
						<li><strong>{file.title}</strong>{#if file.facts.length || file.reason}<span>{[...file.facts, file.reason].filter(Boolean).join(' · ')}</span>{/if}<code dir="auto">{file.path}</code></li>
					{/each}
				</ul>
			</section>
		{/each}
	{:else if fileRows.length}
		<ul class="stat-files">
			{#each fileRows as file (file.id)}
				<li><span class="file-head"><a href={to(`/library/${file.title_id}`)}>{file.title}</a><span class="num">{bytes(file.size)}</span></span><code dir="auto">{file.path}</code></li>
			{/each}
		</ul>
	{/if}
	{#if filesError}
		<LoadError hasData={fileRows.length > 0} message={plainReason(filesError).text} onretry={loadFiles} />
	{:else if filesPending}
		<p role="status">{t('library.stats.loading')}</p>
	{:else if !fileRows.length}
		<p>{t('library.copies.nothingMatches')}</p>
	{:else if nextFile && !results.length}
		<button type="button" class="file-link" onclick={loadFiles}>{t('downloads.hf.showMore')}</button>
	{/if}
</Sheet>

<style>
	.sm-kind, .sm-mode { display: flex; flex: none; min-width: 0; max-width: 100%; }
	@media (max-width: 639px) {
		:global(.tp-bar:has(.sm-mode) .tp-name) { flex: none; margin: 0; font-size: 24px; white-space: nowrap; }
		.sm-mode { order: 2; flex: 1 1 auto; justify-content: flex-end; }
		.sm-mode :global(.ui-seg:not(.wrap) button span) { white-space: nowrap; }
		.sm-kind { order: 3; }
		:global(.tp-bar:has(.sm-mode) .tp-gap) { display: none; }
	}
	.tiles { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 12px; }
	.tile { display: flex; flex-direction: column; gap: 6px; padding: 16px 20px; }
	.lab { color: var(--text-muted); font: var(--t-footnote); }
	.tile b { align-self: flex-start; max-width: 100%; font: 600 24px/1.1 var(--font-display, var(--font-ui)); font-variant-numeric: tabular-nums; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
	.grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; }
	.fact { padding: 16px 20px; container-type: inline-size; }
	.fh { margin: 0; font: var(--t-headline); }
	.fact ul { display: grid; grid-template-columns: minmax(0, 9rem) minmax(3rem, 1fr) auto; gap: 10px 12px; margin: 12px 0 0; padding: 0; list-style: none; }
	.fact li { grid-column: 1 / -1; display: grid; grid-template-columns: subgrid; align-items: center; font: var(--t-callout); }
	@container (max-width: 440px) {
		.fact ul { grid-template-columns: minmax(0, 1fr) auto; }
		.fact li { row-gap: 6px; }
		.fact li .bar { grid-column: 1 / -1; order: 3; }
	}
	.nm { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.nm.hinted { display: flex; align-items: center; gap: 2px; overflow: visible; }
	.nm.hinted .tx { min-width: 0; overflow: hidden; text-overflow: ellipsis; }
	/* The info button keeps its full tap area but does not make its row taller than the others. */
	.nm.hinted :global(.trigger) { flex: none; margin-block: -8px; }
	@media (pointer: coarse) { .nm.hinted :global(.trigger) { margin-block: -12px; } }
	.hint { margin: 0; padding: 4px 2px; font: var(--t-callout); }
	.bar { height: 6px; border-radius: calc(3px * var(--radius-scale, 1)); background: color-mix(in srgb, var(--text) 8%, transparent); overflow: hidden; }
	.bar i { display: block; height: 100%; background: var(--accent); transform-origin: left; transition: transform var(--dur-slow) var(--ease-out); }
	:global([dir='rtl']) .bar i { transform-origin: right; }
	.num { justify-self: end; color: var(--text-muted); white-space: nowrap; font-variant-numeric: tabular-nums; }
	.num, .tile b { direction: ltr; unicode-bidi: isolate; }
	.file-link { display: block; color: var(--accent); background: none; border: 0; padding: 2px 0; font: inherit; text-align: start; text-decoration: underline; cursor: pointer; }
	.with-list { display: flex; align-items: center; gap: 4px; }
	.tile .with-list { justify-content: space-between; }
	/* The list button keeps its tap area without making its row taller. */
	.with-list :global(.ui-ibtn) { margin-block: -8px; }
	.check { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 12px; margin-bottom: 16px; color: var(--text-muted); font: var(--t-callout); }
	.result { margin-bottom: 24px; }
	.result h3 { margin: 0 0 8px; font: var(--t-headline); }
	.result p { margin: 0 0 12px; color: var(--text-muted); font: var(--t-callout); }
	.stat-files { display: grid; gap: 12px; list-style: none; padding: 0; }
	.stat-files li { display: grid; gap: 4px; overflow-wrap: anywhere; }
	.file-head { display: flex; justify-content: space-between; gap: 12px; font-weight: 600; }
	.file-head a { color: inherit; text-decoration: none; }
	.file-head a:hover { text-decoration: underline; }
	.stat-files code { color: var(--text-muted); user-select: all; }
	.help { margin: 0; color: var(--text-muted); font: var(--t-callout); max-width: 70ch; }
	.person { display: flex; align-items: center; gap: 12px; }
	.who { flex: 1; min-width: 0; display: flex; flex-direction: column; font: var(--t-callout); }
	.name { font-weight: 600; overflow-wrap: anywhere; }
	.counts { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 4px 14px; font: var(--t-footnote); font-variant-numeric: tabular-nums; white-space: nowrap; }
	.muted { color: var(--text-muted); }
	@media (prefers-reduced-motion: reduce) { .bar i { transition: none; } }
	@media (max-width: 639px) {
		.tiles { grid-template-columns: 1fr 1fr; }
		.grid { grid-template-columns: 1fr; }
		.tile { padding: 14px 16px; }
		.tile b { font-size: 20px; }
		.fact { padding: 14px 16px; }
		.person { flex-wrap: wrap; align-items: flex-start; }
		.counts { flex-basis: 100%; justify-content: flex-start; padding-inline-start: 48px; }
	}
</style>
