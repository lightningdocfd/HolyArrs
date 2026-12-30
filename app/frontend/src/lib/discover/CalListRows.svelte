<script lang="ts">
	import { t, appLocale } from '#lib/core/i18n/i18n.svelte.ts';
	import { serverWords } from '#lib/core/i18n/server-words.ts';
	import Badge from '#lib/ui/Badge.svelte';
	import IconButton from '#lib/ui/IconButton.svelte';
	import { entryHref, itemDot, type Follows } from './calendar.ts';
	import { groupDates, type CalGroup } from './calendar-groups.ts';
	import { rowWords, episodeWords, channelShown, seasonCount, type CaptionLook } from './calendar-captions.ts';
	import FollowWho from './FollowWho.svelte';
	import CalThumb from './CalThumb.svelte';
	import CalWindow from './CalWindow.svelte';
	import type { CalendarEntry } from '#lib/core/types.ts';
	import { to } from '#lib/core/paths.ts';
	import { SvelteSet } from 'svelte/reactivity';
	import { onDestroy } from 'svelte';

	// The List view in three compact layouts (1 Agenda, 2 Two columns, 3 Table). Every row has one height; several dates of one show on a day are one row ("Episodes 194-196"). A click opens the same details window the Cards view uses.
	let {
		days,
		layout,
		today,
		look,
		follows,
		flipping = null,
		ahead = '',
		onfollow
	}: {
		days: { day: string; items: CalendarEntry[] }[];
		layout: 1 | 2 | 3;
		today: string;
		look: CaptionLook;
		follows: Follows;
		flipping?: number | null;
		/** A closing line under the list ("Nothing from today on"), kept to the list's width. */ ahead?: string;
		onfollow: (e: CalendarEntry, on: boolean) => void;
	} = $props();

	const dotWord = $derived({ have: t('discover.calListRows.inTheLibrary'), missing: t('discover.calListRows.missing'), getting: t('discover.calListRows.downloading'), problem: t('discover.calListRows.needsAttention'), upcoming: t('discover.calListRows.comingUp'), notkept: t('discover.titleLibrary.notKeptUpToDate') });
	const locale = $derived(appLocale());
	// Reuse date formatters across all days so large libraries avoid rebuilding Intl objects per row.
	const fmt = $derived({
		monthYear: new Intl.DateTimeFormat(locale, { month: 'long', year: 'numeric' }),
		weekday: new Intl.DateTimeFormat(locale, { weekday: 'short' }),
		monthShort: new Intl.DateTimeFormat(locale, { month: 'short' }),
		fullDate: new Intl.DateTimeFormat(locale, { day: 'numeric', month: 'short', year: 'numeric' })
	});
	const rows = $derived(days.map((d, i) => {
		const when = at(d.day);
		const newMonth = i === 0 || d.day.slice(0, 7) !== days[i - 1].day.slice(0, 7);
		return {
			day: d.day,
			groups: groupDates(d.items),
			newMonth,
			monthLabel: newMonth ? fmt.monthYear.format(when) : '',
			dow: fmt.weekday.format(when),
			mon: fmt.monthShort.format(when),
			dayNum: when.getDate(),
			fullDate: fmt.fullDate.format(when)
		};
	}));
	let sel = $state<CalGroup | null>(null);
	let open = $state(false);

	function pick(ev: MouseEvent, g: CalGroup) {
		if (ev.metaKey || ev.ctrlKey || ev.shiftKey || ev.button !== 0) return;
		ev.preventDefault();
		sel = g;
		open = true;
	}
	const cells = (g: CalGroup) => {
		const w = rowWords(g, look, today);
		const e = g.lead;
		const ep = e.kind === 'episode';
		const epw = ep ? episodeWords(g.entries) : '';
		// A caption never says again what the lead word already says ("New album" then "Album · 12 songs").
		const lead = w.when.toLowerCase();
		const clean = (s: string) => s.split(' · ').filter((p) => { const x = p.trim().toLowerCase(); return x !== lead && x !== 'new ' + lead && lead !== 'new ' + x; }).join(' · ');
		const parts = ep ? [w.lines.find((l) => l === epw) ?? '', w.lines.find((l) => l !== e.network && l !== epw) ?? ''] : w.lines.map(clean).filter(Boolean).slice(0, 2);
		const [a, b] = parts.filter(Boolean).concat(['', '']);
		const sub = [a, b].filter(Boolean).join(' · ');
		const chip = ep ? (channelShown(e.network, look) ? (e.network ?? '') : '') : e.kind === 'album' ? '' : serverWords(e.genres?.[0] ?? '');
		// Narrow rows say "S36 E9" in place of "Season 36, Episode 9", so the episode number is never cut off.
		const eps = ep ? [...g.entries].sort((x, y) => (x.season ?? 0) - (y.season ?? 0) || (x.episode ?? 0) - (y.episode ?? 0)) : [];
		const last = eps.at(-1);
		const short = ep && a === epw && eps[0] ? `S${eps[0].season ?? 0} E${eps[0].episode ?? 0}${last && last !== eps[0] ? (last.season === eps[0].season ? `–${last.episode ?? 0}` : `–S${last.season ?? 0} E${last.episode ?? 0}`) : ''}` : '';
		return { w, sub, a, b, chip, short, season: seasonCount(g), dot: itemDot(e, today) };
	};
	const at = (day: string) => new Date(day + 'T00:00:00');

	// Only days near the screen mount real rows; off-screen days keep a single same-height placeholder so scrolling does not jump while large libraries stay cheap.
	const drawn = new SvelteSet<string>();
	const io = typeof IntersectionObserver === 'undefined' ? null : new IntersectionObserver(
		(es) => {
			for (const e of es) if (e.isIntersecting) {
				const d = (e.target as HTMLElement).dataset.day;
				if (d) drawn.add(d);
				io?.unobserve(e.target);
			}
		},
		{ rootMargin: '1200px 0px' }
	);
	function near(node: HTMLElement) {
		if (!io) return void (node.dataset.day && drawn.add(node.dataset.day));
		io.observe(node);
		return { destroy: () => io.unobserve(node) };
	}
	onDestroy(() => io?.disconnect());
</script>

<div class="lr lay{layout}" data-testid="cal-list" data-layout={layout}>
	{#each rows as d (d.day)}
		{#if d.newMonth}<h3 class="mh">{d.monthLabel}</h3>{/if}
		<section class="day" use:near class:today={d.day === today} data-day={d.day}>
			<header class="dh">
				<p class="sr-only">{d.fullDate}{d.day === today ? `, ${t('discover.calListRows.today2')}` : ''}</p>
				<span class="dow" aria-hidden="true">{d.dow}</span>
				<b aria-hidden="true">{d.dayNum}</b>
				<span class="mon" aria-hidden="true">{d.mon}</span>
				{#if d.day === today}<span class="tag"><Badge label={t('discover.calListRows.today')} /></span>{/if}
				{#if d.groups.length > 1}<span class="n" aria-hidden="true">{d.groups.length}</span>{/if}
			</header>
			<ul class="rws">
				{#if !io || drawn.has(d.day)}
					{#each d.groups as g (g.key)}
						{@const c = cells(g)}
						{@const e = g.lead}
						<li class="rw k-{e.kind}" data-testid="cal-item">
							<a class="hit" href={to(entryHref(e))} onclick={(ev) => pick(ev, g)} aria-haspopup="dialog" aria-label="{e.name}, {c.w.when}{c.sub ? ', ' + c.sub : ''}{c.season ? ', ' + c.season.words : ''}"></a>
							<span class="time" class:quiet={c.w.quiet} data-testid="cal-when">{c.w.when}</span>
							<span class="pic"><CalThumb {e} w={layout === 3 ? 80 : 160} /></span>
							<span class="main">
								<span class="ttl">{c.w.title}</span>
								<span class="sub" data-testid="cal-cap"><span class="s1"><span class="sd {c.dot}" title={dotWord[c.dot]} aria-hidden="true"></span><span class="sr-only">{dotWord[c.dot]}. </span>{#if layout !== 3}<span class="tp" class:quiet={c.w.quiet}>{c.w.when}{#if c.a}&nbsp;·&nbsp;{/if}</span>{/if}{#if c.short}<span class="ep-long">{c.a}</span><span class="ep-short" aria-hidden="true">{c.short}</span>{:else}{c.a}{/if}</span>{#if c.b}<span class="sep">&nbsp;·&nbsp;</span><span class="s2">{c.b}</span>{/if}{#if follows === 'everyone'}<span class="who"><FollowWho {e} size={14} /></span>{/if}</span>
								{#if c.season}<span class="season" class:full={c.season.full} data-testid="cal-season">{c.season.words}</span>{/if}
							</span>
							<span class="net">{#if c.chip}<span>{c.chip}</span>{/if}</span>
							<span class="bell" class:on={e.following}>
								<IconButton icon={e.following ? 'bellOn' : 'bell'} size="sm" tipSide="below-end" label={e.following ? t('discover.calListRows.unfollow', { name: e.name }) : t('discover.calListRows.follow', { name: e.name })} aria-pressed={!!e.following} disabled={flipping === e.title_id} onclick={() => onfollow(e, !e.following)} data-testid="cal-follow" />
							</span>
						</li>
					{/each}
				{:else}
					<li class="ph" aria-hidden="true" style="--n: {d.groups.length}; --half: {Math.ceil(d.groups.length / 2)}"></li>
				{/if}
			</ul>
		</section>
	{/each}
	{#if ahead}<p class="none" data-testid="cal-nothing-ahead"><i aria-hidden="true"></i>{ahead}</p>{/if}
</div>

{#if sel}<CalWindow bind:open g={sel} {today} {look} />{/if}

<style>
	.lr { --rh: 68px; --stick: var(--topbar); container-type: inline-size; display: flex; flex-direction: column; gap: 14px; }
	:global(.cal-body.barred) .lr { --stick: calc(var(--topbar) + 56px); }
	/* When the top bar slides away the slim bar goes with it, so day headers follow to avoid rows showing through the gap. Phones keep their bars. */
	@media (min-width: 641px) {
		:global(html.bar-hidden) .lr { --stick: 0px; }
		:global(html.bar-hidden .cal-body.barred) .lr { --stick: 53px; }
		.dh { transition: top var(--bar-glide); }
	}
	.day { min-width: 0; }
	.rws { list-style: none; margin: 0; padding: 0; }
	.ph { height: calc(var(--n) * var(--rh)); }
	/* Day header, shared by all three layouts. */
	.dh { position: sticky; top: var(--stick); z-index: 5; display: flex; align-items: center; gap: 8px; height: 32px; padding: 0 14px; background: var(--bg); color: var(--text-muted); font: var(--t-footnote); }
	.dh .dow { color: var(--accent-text); font-weight: 600; min-width: 3ch; }
	.dh b { color: var(--text); font: var(--t-headline); font-variant-numeric: tabular-nums; }
	.dh .tag { display: inline-flex; }
	.dh .n { margin-left: auto; font-variant-numeric: tabular-nums; }
	.rw { position: relative; display: grid; align-items: center; height: var(--rh); min-width: 0; }
	.hit { position: absolute; inset: 0; z-index: 1; border-radius: inherit; }
	.hit:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	.bell { position: relative; z-index: 2; justify-self: center; }
	.bell :global(.ui-ibtn) { color: var(--text-faint); transition: color var(--dur-fast) var(--ease-out); }
	.rw:hover .bell :global(.ui-ibtn), .bell :global(.ui-ibtn:focus-visible) { color: var(--text-muted); }
	.bell.on :global(.ui-ibtn) { color: var(--text); }
	.time { font: var(--t-subhead); font-weight: 600; font-variant-numeric: tabular-nums; color: var(--text); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
	.time.quiet { color: var(--text-muted); font-weight: 500; }
	.main { display: flex; flex-direction: column; justify-content: center; gap: 1px; min-width: 0; }
	.ttl { font: var(--t-headline); font-size: 14px; line-height: 20px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; color: var(--text); }
	.sub { display: block; color: var(--text-muted); font: var(--t-footnote); line-height: 18px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
	.sd { display: inline-block; width: 6px; height: 6px; margin-right: 6px; border-radius: 50%; vertical-align: 1px; background: var(--text-faint); }
	.sd.have { background: var(--ok); }
	.sd.missing { background: var(--fail); }
	.sd.getting { background: var(--wait); }
	/* Stuck: a red ring, so it reads apart from plain missing. */
	.sd.problem { background: transparent; box-shadow: inset 0 0 0 1.5px var(--fail); }
	.sd.upcoming { background: var(--info); }
	.season { display: block; color: var(--text-muted); font: var(--t-caption); line-height: 16px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
	.season.full { color: var(--ok-text, var(--ok)); }
	.who { margin-left: 8px; }
	.tp { display: none; font-weight: 600; color: var(--text); }
	.tp { white-space: nowrap; }
	.tp.quiet { color: var(--text-muted); font-weight: 500; }
	.mh, .none { display: none; }
	.net { min-width: 0; text-align: right; }
	.net > span { display: inline-block; max-width: 100%; padding: 2px 9px; border-radius: var(--r-pill); background: var(--surface-2); color: var(--text-muted); font: var(--t-caption); line-height: 16px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; vertical-align: middle; }
	.pic { display: block; overflow: hidden; }
	.rw:hover .ttl { text-decoration: underline; text-underline-offset: 3px; }

	/* Agenda: the date is a small block on the left, the day's rows are one card that is only as wide as its content (never past 720px), and each bell sits in its own column right after the text. */
	.lr.lay1 { --rh: auto; max-width: 798px; gap: 18px; }
	.lay1 .mh { display: flex; align-items: center; gap: 14px; margin: 4px 0 -6px; font: var(--t-title2); color: var(--text); }
	.lay1 .mh::after { content: ''; flex: 1; height: 1px; background: var(--line); }
	.lay1 .day { display: grid; grid-template-columns: 64px minmax(0, 1fr); column-gap: 14px; align-items: start; }
	.lay1 .dh { position: static; flex-direction: column; align-items: flex-start; justify-content: flex-start; gap: 2px; height: auto; padding: 10px 0 0 4px; background: none; }
	.lay1 .dh .dow { min-width: 0; font-size: 11px; line-height: 1; letter-spacing: 0.06em; text-transform: uppercase; }
	.lay1 .dh b { font: var(--t-title2); line-height: 1.15; }
	.lay1 .dh .mon, .lay1 .dh .n { display: none; }
	.lay1 .dh .tag { margin-top: 3px; }
	.lay1 .rws { grid-column: 2; display: grid; grid-template-columns: 12px 128px 16px minmax(0, 1fr) 16px 36px 8px; width: 100%; max-width: 720px; border-radius: var(--r-panel); background: var(--surface-1); outline: 1px solid var(--line); box-shadow: var(--shadow-card); }
	.lay1 .rw { grid-column: 1 / -1; grid-template-columns: subgrid; height: auto; min-height: 88px; padding: 8px 0; }
	.lay1 .pic { grid-column: 2; }
	.lay1 .main { grid-column: 4; }
	.lay1 .bell { grid-column: 6; }
	.lay1 .rw + .rw { border-top: 1px solid var(--line); }
	.lay1 .rw:first-child { border-radius: var(--r-panel) var(--r-panel) 0 0; }
	.lay1 .rw:last-child { border-radius: 0 0 var(--r-panel) var(--r-panel); }
	.lay1 .rw:only-child { border-radius: var(--r-panel); }
	.lay1 .rw:hover { background: var(--surface-2); }
	.lay1 .pic { width: 128px; height: 72px; border-radius: calc(10px * var(--radius-scale, 1)); }
	.lay1 .time, .lay1 .net { display: none; }
	.lay1 .tp { display: inline; }
	.lay1 .none { display: block; margin: -6px 0 0 78px; color: var(--text-muted); font: var(--t-footnote); }
	.lay1 .none i { display: inline-block; width: 6px; height: 6px; margin-right: 8px; border-radius: 50%; background: var(--surface-3); vertical-align: 1px; }
	.lay1 .ph { grid-column: 1 / -1; height: calc(var(--n) * 89px - 1px); }

	.lr.lay2 { --rh: 64px; gap: 18px; }
	.lay2 .day { display: grid; grid-template-columns: 64px minmax(0, 1fr); column-gap: 14px; align-items: start; }
	.lay2 .dh { grid-column: 1; flex-direction: column; justify-content: flex-start; gap: 0; height: auto; padding: 8px 0; align-self: start; background: transparent; }
	.lay2 .dh .dow { min-width: 0; }
	.lay2 .dh b { font: var(--t-title2); line-height: 1.1; }
	.lay2 .dh .mon { font: var(--t-caption); }
	.lay2 .dh .tag { margin-top: 6px; }
	.lay2 .dh .n { display: none; }
	.lay2 .rws { grid-column: 2; display: grid; grid-template-columns: minmax(0, 1fr); gap: 8px; }
	.lay2 .rw { grid-template-columns: 96px minmax(0, 1fr) 64px 40px; gap: 12px; padding: 0 4px 0 0; border-radius: var(--r-card); background: var(--surface-1); outline: 1px solid var(--line); box-shadow: var(--shadow-card); }
	.lay2 .rw:hover { background: var(--surface-2); }
	.lay2 .pic { grid-column: 1; grid-row: 1; width: 96px; height: 100%; border-radius: var(--r-card) 0 0 var(--r-card); }
	.lay2 .main { grid-column: 2; grid-row: 1; }
	.lay2 .time { grid-column: 3; grid-row: 1; text-align: right; font-size: 13px; }
	.lay2 .net { display: none; }
	.lay2 .bell { grid-column: 4; grid-row: 1; }
	.lay2 .ph { grid-column: 1 / -1; height: calc(var(--n) * (var(--rh) + 8px) - 8px); }
	@container (min-width: 900px) { .lay2 .rws { grid-template-columns: repeat(2, minmax(0, 1fr)); } .lay2 .ph { height: calc(var(--half) * (var(--rh) + 8px) - 8px); } }

	.lr.lay3 { --rh: 46px; gap: 6px; }
	.lay3 .dh { border-bottom: 1px solid var(--line); padding: 0 8px; }
	.lay3 .dh .dow { color: var(--text-muted); }
	.lay3 .rw { grid-template-columns: 76px 36px minmax(0, 1.1fr) minmax(0, 1fr) minmax(0, 1.4fr) 128px 40px; gap: 14px; padding: 0 0 0 8px; border-radius: calc(8px * var(--radius-scale, 1)); }
	.lay3 .rw:hover { background: var(--surface-1); }
	.lay3 .pic { width: 36px; height: 20px; border-radius: calc(4px * var(--radius-scale, 1)); }
	.lay3 .main { display: contents; }
	.lay3 .ttl { grid-column: 3; }
	.lay3 .time { grid-column: 1; }
	.lay3 .pic { grid-column: 2; }
	.lay3 .net { grid-column: 6; }
	.lay3 .bell { grid-column: 7; }
	.lay3 .sub { display: contents; }
	.lay3 .s1, .lay3 .s2 { display: block; min-width: 0; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; color: var(--text-muted); font: var(--t-footnote); }
	.lay3 .s1 { grid-column: 4; }
	.lay3 .s2 { grid-column: 5; }
	.lay3 .sep { display: none; }

	@container (max-width: 640px) {
		.lay1 .day { grid-template-columns: minmax(0, 1fr); }
		.lay1 .dh { flex-direction: row; align-items: baseline; gap: 6px; padding: 0 0 8px 4px; }
		.lay1 .dh b { font: var(--t-headline); }
		.lay1 .dh .tag { margin: 0 0 0 2px; }
		.lay1 .rws { grid-column: 1; grid-template-columns: 10px 96px 12px minmax(0, 1fr) 12px 36px 4px; }
		.lay1 .rw { min-height: 76px; }
		.lay1 .ph { height: calc(var(--n) * 76px); }
		.lay1 .pic { width: 96px; height: 54px; border-radius: calc(8px * var(--radius-scale, 1)); }
		.lay1 .sub { white-space: normal; display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; }
		.lay1 .none { margin-left: 4px; }
		.lay3 .net { display: none; }
		.lay3 .dh { padding: 0 10px; }
		.lay2 .day { grid-template-columns: 44px minmax(0, 1fr); column-gap: 8px; }
		.lay2 .rw { grid-template-columns: 76px minmax(0, 1fr) 36px; gap: 10px; }
		.lay2 .pic { width: 76px; }
		.lay2 .time { display: none; }
		.lay2 .tp { display: inline; }
		.lay2 .bell { grid-column: 3; }
		.lr.lay3 { --rh: 52px; }
		.lay3 .rw { grid-template-columns: 56px minmax(0, 1fr) 36px; gap: 10px; padding-left: 4px; }
		.lay3 .pic { display: none; }
		.lay3 .main { display: flex; grid-column: 2; }
		.lay3 .ttl { grid-column: auto; }
		.lay3 .time, .lay3 .net { grid-column: auto; }
		.lay3 .bell { grid-column: 3; }
		.lay3 .sub { display: block; }
		.lay3 .s1, .lay3 .s2 { display: inline; }
		.lay3 .sep { display: inline; }
		.lay3 .bell { grid-column: 3; }
	}
	.ep-short { display: none; }
	/* Very small phones (320px): no poster, so the show name and episode get the room and rows can be told apart. */
	@container (max-width: 360px) {
		.lay2 .rw { grid-template-columns: minmax(0, 1fr) 36px; padding-left: 12px; }
		.lay2 .pic { display: none; }
		.lay2 .main { grid-column: 1; }
		.lay2 .bell { grid-column: 2; }
		.lay1 .ttl, .lay2 .ttl, .lay3 .ttl { white-space: normal; display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; line-height: 18px; }
		.lr.lay1, .lr.lay2, .lr.lay3 { --rh: auto; }
		.lr .rw { min-height: 56px; padding-block: 6px; }
		.lr .ph { height: calc(var(--n) * 56px); }
		/* Agenda rows keep one height here too (room for two lines), so a day not drawn yet holds exactly its place. */
		.lay1 .rw { height: 68px; min-height: 0; }
		.lay1 .ph { height: calc(var(--n) * 68px); }
		.lay2 .ph { height: calc(var(--n) * 64px - 8px); }
		.ep-long { display: none; }
		.ep-short { display: inline; }
		.bell :global(.ui-ibtn) { min-width: 36px; min-height: 36px; }
	}
	/* Smallest phones (320px): no poster in the agenda either. */
	@container (max-width: 320px) {
		.lay1 .rws { grid-template-columns: 12px 0 0 minmax(0, 1fr) 8px 36px 4px; }
		.lay1 .pic { display: none; }
	}
	@media (prefers-reduced-motion: reduce) { .bell :global(.ui-ibtn) { transition: none; } }
</style>
