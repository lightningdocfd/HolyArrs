<script lang="ts">
	// Every built-in site, the added ones marked: one press adds a site, and one that asks for an account opens the add form with it filled in.
	import { onMount, tick } from 'svelte';
	import type { Component } from 'svelte';
	// The add-on hub, add sheet and flags belong to plugins, a higher module, so the page hands them in.
	let { Hub, Sheet, flagSvg }: { Hub: Component<any, any, any>; Sheet: Component<any, any, any>; flagSvg: (code: string) => string } = $props();
	let addOpen = $state(false);
	import Icon from '../ui/Icon.svelte';
	import Button from '../ui/Button.svelte';
	import ExperimentalBadge from './ExperimentalBadge.svelte';
	import LoadError from '../ui/LoadError.svelte';
	import { SkSettings } from '../ui/sk/index.ts';
	import { api } from '../core/api.ts';
	import { appLocale, t } from '../core/i18n/i18n.svelte.ts';
	import { serverWords } from '../core/i18n/server-words.ts';
	import { to } from '../core/paths.ts';
	import { plainMessage } from '../core/settings.ts';
	import { toasts } from '../core/toasts.svelte.ts';
	import { addSite, siteFacts } from './add-site.ts';
	import { allSites, noSiteList, siteProtocol, siteTaken, type SiteChoice } from './api.ts';
	import { followSites, loadSites, siteList, type SiteCheck } from './site-list.svelte.ts';
	import type { SourceView } from './types.ts';

	// null until the Sources are read, so an added site never shows Add first.
	let have = $state<SourceView[] | null>(null);
	let error = $state('');
	let adding = $state('');
	const sites = $derived(allSites());
	// What the indexers website shows beside each site: its line, its languages and its last check there.
	const facts = $derived(siteList.facts);
	const checks = $derived(siteList.checks);
	const flagOf = (c: string) => flagSvg(c === 'zh' ? 'zh-cn' : c);
	const kinds = $derived([
		{ id: 'movie', icon: 'film', label: t('settings.sources.movies') },
		{ id: 'tv', icon: 'tv', label: t('settings.sources.tvShows') },
		{ id: 'music', icon: 'music', label: t('settings.sources.music') },
		{ id: 'book', icon: 'book', label: t('sources.sites.books') },
		{ id: 'game', icon: 'gamepad', label: t('sources.sites.games') }
	] as const);
	// As on the website: a site that turned the check away (401, 403, 429) is up but limited.
	type Now = 'up' | 'limited' | 'down' | 'unknown';
	const nowOf = (c?: SiteCheck): Now => (!c ? 'unknown' : !c.ok ? 'down' : [401, 403, 429].includes(c.code) ? 'limited' : 'up');
	const nowWord = (n: Now) => t(`sources.sites.now.${n}`);
	const accessOf = (s: SiteChoice) => (s.key ? 'private' : 'open');
	const langsOf = (id: string) => facts[id]?.languages ?? ['en'];
	const langName = (c: string) => { try { return new Intl.DisplayNames([appLocale() ?? 'en'], { type: 'language' }).of(c) ?? c.toUpperCase(); } catch { return c.toUpperCase(); } };
	const has = (s: SiteChoice, k: string) => s.kinds.includes(k);
	// Click a heading to sort by it, again to turn the order round; the Sort menu's Name and first order still work.
	let sortBy = $state('name');
	let dir = $state(1);
	const items = $derived.by(() => {
		const out = sites.map((s) => {
			const mine = have ? siteTaken(s, have) : undefined;
			return { key: s.id, name: s.name, about: serverWords(facts[s.id]?.about) || siteFacts(s), mark: s.name.replace(/[^\p{L}\p{N}]/gu, '').slice(0, 2).toUpperCase(), group: t(mine ? 'migrate.added' : 'sources.suggest.notAdded'), fact: host(s.url), installed: !!mine, site: s, mine, note: facts[s.id]?.experimental ? `${t('sources.sites.experimental')}. ${t('sources.sites.experimentalTip')}` : '', now: nowOf(checks[s.id]), check: checks[s.id] };
		});
		const order: Record<string, number> = { up: 0, limited: 1, unknown: 2, down: 3, open: 0, signup: 1, private: 2 };
		const val = (i: (typeof out)[number]): string | number =>
			sortBy === 'has' ? kinds.map((k) => (has(i.site, k.id) ? '0' : '1')).join('') : sortBy === 'lang' ? langsOf(i.key).join(' ') : sortBy === 'proto' ? siteProtocol(i.key) : sortBy === 'access' ? order[accessOf(i.site)] : sortBy === 'now' ? order[i.now] : i.name.toLowerCase();
		return out.sort((a, b) => { const x = val(a), y = val(b); return (x > y ? 1 : x < y ? -1 : a.name.localeCompare(b.name)) * dir; });
	});
	function sortOn(k: string) {
		dir = sortBy === k ? -dir : 1;
		sortBy = k;
	}
	const cols = $derived([
		{ id: 'name', label: t('sources.sites.site') },
		{ id: 'has', label: t('sources.sites.category') },
		{ id: 'lang', label: t('sources.sites.languages') },
		{ id: 'proto', label: t('sources.sites.protocol') },
		{ id: 'access', label: t('sources.sites.access') },
		{ id: 'now', label: t('sources.sites.status') }
	]);
	// The website's fields and choices: Category, Language, Protocol, Access, Status.
	const drops = $derived([
		{ id: 'cat', label: t('sources.sites.category'), pill: true, icon: 'grid' as const, options: kinds.map((k) => ({ id: k.id, label: k.label, icon: k.icon })) },
		{ id: 'lang', label: t('sources.sites.language'), pill: true, few: 4, icon: 'globe' as const, options: [...new Set(sites.flatMap((s) => langsOf(s.id)))].map((c) => ({ id: c, label: langName(c), flag: flagOf(c), n: sites.filter((s) => langsOf(s.id).includes(c)).length })).sort((a, b) => b.n - a.n || a.label.localeCompare(b.label)) },
		{ id: 'proto', label: t('sources.sites.protocol'), pill: true, icon: 'source' as const, options: (['torrent', 'usenet', 'direct'] as const).map((k) => ({ id: k, label: t(`sources.sites.proto.${k}`), ...(k === 'torrent' ? { path: MAGNET } : { icon: k === 'usenet' ? ('mail' as const) : ('download' as const) }) })) },
		{ id: 'access', label: t('sources.sites.access'), pill: true, icon: 'key' as const, options: [{ id: 'open', label: t('sources.sites.open'), icon: 'globe' as const }, { id: 'signup', label: t('sources.sites.signup'), icon: 'user' as const }, { id: 'private', label: t('sources.sites.private'), icon: 'key' as const }] },
		{ id: 'now', label: t('sources.sites.status'), pill: true, icon: 'gauge' as const, options: (['up', 'limited', 'down', 'unknown'] as const).map((k) => ({ id: k, label: nowWord(k), sq: k })) }
	]);
	const MAGNET = '<path d="M5 4h4v8a3 3 0 0 0 6 0V4h4v8a7 7 0 0 1-14 0z" /><path d="M5 8h4M15 8h4" />';
	// The language picked in the filter, so a long row keeps it among its first flags.
	let pickedLang = '';
	const firstLangs = (all: string[]) => (all.length <= 4 ? all : pickedLang && all.indexOf(pickedLang) > 2 ? [...all.slice(0, 2), pickedLang] : all.slice(0, 3));
	function dropFits(i: (typeof items)[number], p: Record<string, string>) {
		const on = (k: string) => (p[k] ?? 'all') === 'all';
		pickedLang = on('lang') ? '' : p.lang;
		return (on('cat') || has(i.site, p.cat)) && (on('lang') || langsOf(i.key).includes(p.lang)) && (on('proto') || p.proto === siteProtocol(i.key)) && (on('access') || accessOf(i.site) === p.access) && (on('now') || i.now === p.now);
	}
	function checkTip(i: (typeof items)[number]) {
		const c = i.check;
		if (!c) return nowWord('unknown');
		const h = Math.floor((Date.now() - Date.parse(c.at)) / 36e5);
		const when = h < 1 ? t('sources.sites.checkedRecently') : h === 1 ? t('sources.sites.checkedHour') : t('sources.sites.checked', { n: h });
		return `${nowWord(i.now)} · ${c.code || t('sources.sites.noAnswer')}\n${when}`;
	}
	function host(url: string) {
		return url ? new URL(url).hostname.replace(/^www\d*\./, '') : '';
	}
	const seen = () => JSON.stringify([have, siteList]);
	let refreshing = $state(false);
	async function refresh() {
		const before = seen();
		refreshing = true;
		await load(true);
		refreshing = false;
		if (error) return void toasts.push(error, 'fail');
		const changed = seen() !== before;
		toasts.push(t(changed ? 'plugins.listUpdated' : 'plugins.listSame'), changed ? 'ok' : 'info');
	}

	async function load(look = false) {
		try {
			const [mine] = await Promise.all([api.get<{ sources: SourceView[] }>('/sources'), loadSites(look)]);
			have = mine.sources;
			error = '';
		} catch (err) {
			error = plainMessage(err);
		}
	}
	onMount(() => {
		void load();
		return followSites();
	});

	async function add(id: string) {
		if (adding) return;
		adding = id;
		const saved = await addSite(id);
		if (saved) have = [...(have ?? []), saved];
		adding = '';
		// The pressed button is replaced; focus stays on the same site.
		await tick();
		document.querySelector<HTMLElement>(`[data-testid="site-row"][data-id="${id}"] .st :is(a, button)`)?.focus();
	}
</script>

{#snippet action(i: (typeof items)[number])}
	{#if i.mine}<a class="get step" href={to(`/settings/sources/${i.mine.id}`)} aria-label="{i.name}: {t('migrate.added')}"><Icon name="check" size={14} />{t('migrate.added')}</a>
	{:else if i.site.key}<a class="get" href={to(`/settings/sources?add=${i.key}`)} aria-label="{t('plugins.add')} {i.name}"><Icon name="plus" size={14} />{t('plugins.add')}</a>
	{:else}<button type="button" class="get" aria-disabled={!!adding} onclick={() => add(i.key)} aria-label="{t('plugins.add')} {i.name}">{#if adding === i.key}<span class="spin" aria-hidden="true"></span>{:else}<Icon name="plus" size={14} />{/if}{t('plugins.add')}</button>{/if}
{/snippet}

{#snippet list(shown: typeof items, show: (i: (typeof items)[number]) => void)}
	<div class="sites" data-testid="indexers-list">
		<div class="cols head">{#each cols as c (c.id)}<button type="button" class={c.id === 'name' ? 'own' : 'c'} class:on={sortBy === c.id} aria-pressed={sortBy === c.id} onclick={() => sortOn(c.id)}>{c.label}<span class="arrow" aria-hidden="true">{sortBy === c.id ? (dir > 0 ? '\u2191' : '\u2193') : '\u2195'}</span></button>{/each}<span></span></div>
		<ul>
			{#each shown as i (i.key)}{@const all = langsOf(i.key)}{@const few = firstLangs(all)}
				<!-- The cells with a tooltip sit above the .open button, so a press on them opens the window here; keyboards use the button. -->
				<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
				<li class="cols" data-testid="site-row" data-id={i.key} onclick={(e) => { if (!(e.target as Element).closest('.st, .open')) show(i); }}>
					<button type="button" class="open" aria-label={t('plugins.openDetails', { name: i.name })} onclick={() => show(i)}></button>
					<span class="own"><span class="nm"><b>{i.name}</b>{#if i.note}<ExperimentalBadge />{/if}</span><span class="about" title={i.about}>{i.about}</span></span>
					<span class="c kinds">{#each kinds as k (k.id)}{@const on = has(i.site, k.id)}<span class:off={!on} aria-hidden="true" title={k.label}><Icon name={k.icon} size={16} /></span>{#if on}<span class="sr">{k.label}</span>{/if}{/each}</span>
					<span class="c langs">{#each few as c (c)}<span class="lg" title={langName(c)}><svg viewBox="0 0 30 20" aria-hidden="true">{@html flagOf(c)}</svg>{c.toUpperCase()}</span>{:else}<span class="lg">{t('sources.sites.anyLanguage')}</span>{/each}{#if all.length > few.length}{@const rest = all.filter((c) => !few.includes(c)).map(langName).join(', ')}<span class="lg more" title={rest} aria-label={rest}>+{all.length - few.length}</span>{/if}</span>
					{#if siteProtocol(i.key) === 'usenet'}<span class="c mid" title={t('sources.sites.proto.usenet')}><Icon name="mail" size={16} /><span class="sr">{t('sources.sites.proto.usenet')}</span></span>{:else}<span class="c mid" title={t('sources.sites.proto.torrent')}><svg class="pi" viewBox="0 0 24 24" aria-hidden="true"><path d="M5 4h4v8a3 3 0 0 0 6 0V4h4v8a7 7 0 0 1-14 0z" /><path d="M5 8h4M15 8h4" /></svg><span class="sr">{t('sources.sites.proto.torrent')}</span></span>{/if}
					<span class="c mid" title={t(i.site.key ? 'sources.sites.private' : 'sources.sites.open')}><Icon name={i.site.key ? 'key' : 'globe'} size={16} /><span class="sr">{t(i.site.key ? 'sources.sites.private' : 'sources.sites.open')}</span></span>
					<span class="c mid" title={checkTip(i)}><span class="sq {i.now}" aria-hidden="true"></span><span class="sr">{nowWord(i.now)}</span></span>
					<span class="st">{@render action(i)}</span>
				</li>
			{/each}
		</ul>
	</div>
{/snippet}

{#if have}
	{#if noSiteList()}<p class="notice warn no-list" role="status" data-testid="indexers-no-list">{t('sources.sites.noList')} <Button size="sm" variant="secondary" type="button" busy={refreshing} onclick={refresh}>{t('sources.sites.noListRefresh')}</Button></p>{/if}
	<Hub
		{items}
		{action}
		{list}
		chips={[]}
		fits={() => true}
		{drops}
		{dropFits}
		bind:sortBy
		presorted
		fields={{ count: (n: number, all: number) => (n === all ? t('sources.sites.count', { n: all }) : t('sources.sites.countOf', { n, all })) }}
		match={(i: (typeof items)[number], term: string) => `${i.name} ${i.about} ${i.site.url}`.toLowerCase().includes(term.toLowerCase())}
		groupLabel={t('downloads.fact.status')}
		factLabel={t('settings.sources.address')}
		search={t('plugins.searchIndexers')}
		rowid="site-row"
		testid="indexers"
		onrefresh={refresh}
		add={{ label: t('plugins.addIxTitle'), onclick: () => (addOpen = true) }}
	/>
<Sheet bind:open={addOpen} kind="indexer" />
{:else if error}
	<LoadError hasData={false} message={error} onretry={() => load()} />
{:else}
	<SkSettings rows={2} />
{/if}

<style>
	.no-list { margin-bottom: var(--s-3); }
	.sites { border: 1px solid var(--line); border-radius: var(--r-card, 12px); background: var(--surface-1); overflow: hidden; }
	ul { margin: 0; padding: 0; list-style: none; }
	.cols { display: grid; grid-template-columns: minmax(0, 1fr) 128px 128px 72px 60px 56px 96px; align-items: center; gap: var(--s-3); padding: 10px 16px; }
	.head { padding-block: 12px; color: var(--text-muted); font: 600 11px/1.2 var(--font-ui); letter-spacing: 0.06em; text-transform: uppercase; }
	.head button { display: inline-flex; gap: 6px; align-items: center; padding: 0; border: 0; background: none; color: inherit; font: inherit; letter-spacing: inherit; text-transform: inherit; cursor: pointer; white-space: nowrap; }
	/* Every column but Name is centred: heading and values on one axis; the arrow hangs outside the label. */
	.head button.c { justify-self: center; position: relative; }
	.head button.c .arrow { position: absolute; left: 100%; padding-left: 3px; }
	.head button:hover, .head button.on { color: var(--text); }
	.head button:focus-visible { outline: 2px solid color-mix(in srgb, var(--text, #fff) 35%, transparent); outline-offset: 3px; border-radius: 2px; }
	/* A finger needs 44px each way: the buttons take the row's padding, and a narrow label gets a centred 44px hit area (the arrow stays on top). */
	@media (pointer: coarse) {
		.head { padding-block: 0; }
		.head button { position: relative; min-height: 44px; }
		.head button::after { content: ''; position: absolute; inset-block: 0; left: 50%; width: max(100%, 44px); transform: translateX(-50%); }
		.head .arrow { z-index: 1; }
	}
	.arrow { opacity: 0.4; }
	.on .arrow { opacity: 1; }
	li { position: relative; min-height: 56px; border-top: 1px solid var(--line); }
	li:hover { background: var(--surface-2); }
	li:has(.open:focus-visible) { outline: 2px solid color-mix(in srgb, var(--text, #fff) 35%, transparent); outline-offset: -2px; }
	.open { position: absolute; inset: 0; border: 0; background: none; cursor: pointer; outline: none; }
	li > :not(.open) { position: relative; pointer-events: none; }
	li > .st, li > .mid, li > .langs { pointer-events: auto; }
	li > .st { display: inline-flex; justify-content: flex-end; }
	.own { min-width: 0; }
	.nm { display: flex; flex-wrap: wrap; align-items: center; gap: 2px 8px; min-width: 0; }
	.nm :global(.ui-badge) { flex: none; pointer-events: auto; }
	.own b { display: block; max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font: var(--t-headline); font-size: 15px; }
	.about { display: block; overflow: hidden; margin-top: 2px; color: var(--text-muted); font-size: 12px; text-overflow: ellipsis; white-space: nowrap; }
	.kinds { display: flex; justify-content: center; gap: 8px; }
	.kinds .off { opacity: 0.2; }
	.langs { display: flex; justify-content: center; gap: 6px; min-width: 0; overflow: hidden; }
	.lg { display: inline-flex; align-items: center; gap: 4px; flex: none; border: 1px solid var(--line-strong); height: var(--tag-h); padding: var(--tag-pad); border-radius: var(--tag-r); font: var(--tag-font); }
	.lg svg { width: 18px; height: 12px; border-radius: 2px; }
	.mid { display: flex; justify-content: center; color: var(--text-muted); }
	.pi { width: 16px; height: 16px; fill: none; stroke: currentColor; stroke-width: 1.7; stroke-linecap: round; stroke-linejoin: round; }
	.sq { width: 12px; height: 12px; border-radius: 2px; background: #b7b0a2; }
	.sq.up { background: #2fbf71; }
	.sq.limited { background: #e0a91b; }
	.sq.down { background: var(--red, #d22f25); }
	.sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
	/* A phone, as on the website: the name across, then category, languages and the marks below. */
	@container (max-width: 760px) {
		.head { display: flex; flex-wrap: wrap; gap: 8px 16px; }
		/* On touch the wrapped lines touch: each is a 44px button row already. */
		@media (pointer: coarse) { .head { row-gap: 0; } }
		.head > span { display: none; }
		/* Website order: name (Add beside it here), then categories | protocol | access, then languages | status on the right. */
		li.cols { grid-template-columns: minmax(0, 1fr) auto auto; gap: 6px 12px; padding: 14px 16px; }
		li .own { grid-column: 1; grid-row: 1; }
		li .st { grid-column: 2 / -1; grid-row: 1; align-self: start; }
		li .kinds, li .langs { grid-column: 1; justify-content: flex-start; }
		li .kinds { grid-row: 2; }
		li .langs { grid-row: 3; }
		li > .mid:nth-child(5) { grid-area: 2 / 2; }
		li > .mid:nth-child(6) { grid-area: 2 / 3; }
		li > .mid:nth-child(7) { grid-area: 3 / 2 / auto / -1; justify-content: flex-end; }
	}
</style>
