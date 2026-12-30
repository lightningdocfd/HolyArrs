<script lang="ts">
	import BrandMark from '#lib/ui/BrandMark.svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import IconButton from '#lib/ui/IconButton.svelte';
	import SidebarItem from './SidebarItem.svelte';
	import Icon from '#lib/ui/Icon.svelte';
	import { readShutSections, sectionNews, writeShutSections, type NavItem, type NavSection } from './nav.ts';
	import { untrack, type Snippet } from 'svelte';
	import { reducedMotion } from '#lib/core/motion.ts';
	import { warmCancel, warmHover, warmNow } from '#lib/discover/index.ts';

	// The sidebar: brand, sections and account footer. One selected fill slides between rows.
	let {
		id = 'sidebar',
		sections,
		collapsed,
		overlay = false,
		currentHref,
		link,
		brandHref,
		markSrc,
		ontoggle,
		onpick,
		toggle = $bindable(),
		footer,
		dotPanel,
		accordion = false
	}: {
		id?: string;
		sections: NavSection[];
		/** Icons only (72px). */
		collapsed: boolean;
		/** Shown over the content (tablet). */
		overlay?: boolean;
		currentHref: string | null;
		/** Turns an app path into a link (base path). */
		link: (href: string) => string;
		brandHref: string;
		markSrc: string;
		ontoggle: () => void;
		onpick?: () => void;
		toggle?: HTMLElement;
		footer?: Snippet;
		/** The list a row's red dot opens. */
		dotPanel?: Snippet<[() => void]>;
		/** Settings: a heading per section that folds its pages away. */
		accordion?: boolean;
	} = $props();

	let list = $state<HTMLElement>();
	let pill = $state<{ top: number; height: number; on: boolean; still: boolean }>({ top: 0, height: 0, on: false, still: true });

	// Each section heading folds its section away. What you press is kept between visits; arriving on a page opens its section for
	// this visit only. The icons-only menu shows every row because it has no headings to unfold them with, and a section without
	// a heading never folds.
	const store = (): Storage | undefined => {
		try {
			return localStorage;
		} catch {
			return undefined;
		}
	};
	let shut = $state<string[]>(typeof window === 'undefined' ? [] : readShutSections(store()));
	const isOpen = (s: NavSection) => !s.label || collapsed || !shut.includes(s.id);
	function flip(sid: string) {
		const set = (ids: string[], fold: boolean) => [...ids.filter((x) => x !== sid), ...(fold ? [sid] : [])];
		const fold = !shut.includes(sid);
		shut = set(shut, fold);
		writeShutSections(store(), set(readShutSections(store()), fold));
	}
	// The section's id, not the section: the menu is built anew at every count, and that must not open what you just folded.
	const home = $derived(sections.find((s) => s.href === currentHref || s.items.some((i) => i.href === currentHref))?.id);
	$effect(() => {
		void currentHref;
		if (home) shut = untrack(() => shut).filter((x) => x !== home);
	});

	// Move the selected fill to the current row after each change. While the menu folds or opens, the section headings ease to their
	// new height and the rows glide with them, so the fill rides along frame by frame (no slide of its own) until the fold settles.
	// A section folding or opening moves the rows under it the same way, so the fill rides along then too.
	let wasCollapsed: boolean | undefined;
	let wasShut: string | undefined;
	let rideUntil = 0;
	$effect(() => {
		void currentHref;
		void sections;
		const shutNow = shut.join();
		if (!list) return;
		const widthMoved = wasCollapsed !== undefined && wasCollapsed !== collapsed;
		const sectionMoved = wasShut !== undefined && wasShut !== shutNow;
		const folding = widthMoved || sectionMoved;
		wasCollapsed = collapsed;
		wasShut = shutNow;
		const ms = widthMoved && aside ? (parseFloat(getComputedStyle(aside).transitionDuration) || 0) * 1000 : sectionMoved ? 600 : 0;
		// Kept outside this run: the menu can be built anew halfway a fold, and the fill still has to ride to the end.
		if (folding) rideUntil = performance.now() + ms + 120;
		let raf = 0;
		const place = () => {
			const row = list?.querySelector<HTMLElement>('[aria-current="page"]');
			// No fill for a row folded away, nor for a section heading while the icons-only menu hides the headings.
			if (!row || !list || row.closest('.fold.shut') || (collapsed && row.closest('.acc-row'))) return void (pill = { ...pill, on: false });
			const first = !pill.on, riding = performance.now() < rideUntil;
			// Measure against the list: the row's own offsetTop is relative to its positioned <li>, which is always 0.
			const top = row.getBoundingClientRect().top - list.getBoundingClientRect().top;
			pill = { top, height: row.offsetHeight, on: true, still: first || riding };
			if (riding) raf = requestAnimationFrame(place);
		};
		raf = requestAnimationFrame(place);
		return () => cancelAnimationFrame(raf);
	});
	// Pieces that change place between the two widths (the bell beside or under your picture) glide from where they were.
	let aside = $state<HTMLElement>();
	let glideFrom = new Map<Element, DOMRect>();
	$effect.pre(() => {
		void collapsed;
		if (!aside) return;
		glideFrom = new Map([...aside.querySelectorAll('[data-glide]')].map((el) => [el, el.getBoundingClientRect()]));
	});
	$effect(() => {
		void collapsed;
		if (!aside) return;
		const css = getComputedStyle(aside);
		const ms = (parseFloat(css.transitionDuration) || 0) * 1000;
		for (const el of aside.querySelectorAll<HTMLElement>('[data-glide]')) {
			const from = glideFrom.get(el);
			el.getAnimations().forEach((a) => a.id === 'glide' && a.cancel());
			if (!from || ms <= 1 || reducedMotion()) continue;
			const to = el.getBoundingClientRect();
			const dx = from.left - to.left, dy = from.top - to.top;
			if (Math.abs(dx) + Math.abs(dy) < 1) continue;
			el.animate([{ translate: `${dx}px ${dy}px` }, { translate: '0 0' }], { duration: ms, easing: css.transitionTimingFunction.split(/,(?![^(]*\))/)[0].trim() || 'ease-out', id: 'glide' });
		}
	});
	// Fade the bottom edge while more rows sit below, so a row never looks cut in half.
	let scroller = $state<HTMLElement>();
	let more = $state(false);
	const edge = () => { if (scroller) more = scroller.scrollHeight - scroller.scrollTop - scroller.clientHeight > 1; };
	$effect(() => {
		if (!scroller || !list) return;
		const ro = new ResizeObserver(edge);
		ro.observe(scroller);
		ro.observe(list);
		return () => ro.disconnect();
	});
	const key = (s: NavSection, i: NavItem) => `${s.id}:${i.href}:${i.label}`;
</script>

<aside bind:this={aside} {id} class="ui-sidebar" class:collapsed class:overlay aria-label={t('frame.sidebar.label')}>
	<div class="top">
		<a class="brand" href={brandHref} aria-label={t('frame.sidebar.home')} onclick={onpick}>
			<BrandMark size={28} at="sidebar" /><span class="word">HolyArrs</span>
		</a>
		<span class="tog">
			<IconButton bind:node={toggle} icon="sidebar" label={collapsed ? t('frame.sidebar.show') : t('frame.sidebar.hide')} aria-expanded={!collapsed} aria-controls={id} tipSide={collapsed ? 'right' : 'below'} onclick={ontoggle} />
		</span>
	</div>
	<nav aria-label={t('frame.tabs.main')} class="scroll" class:more bind:this={scroller} onscroll={edge}>
		<div class="list" bind:this={list}>
			<span class="pill" class:on={pill.on} class:still={pill.still} style="transform: translateY({pill.top}px); height: {pill.height}px" aria-hidden="true"></span>
			{#each sections as s (s.id)}
				{@const open = isOpen(s)}
				{@const news = sectionNews(s.items)}
				{@const told = open ? '' : news.words}
				<div class="section" class:acc={accordion}>
					{#if accordion}
						<!-- The name opens the section's own page; the chevron beside it folds the section. -->
						<div class="acc-row" class:shut={!open} title={collapsed ? (s.label ?? undefined) : undefined} data-testid="settings-menu-section">
							{#if s.href}<a class="t" id="{id}-sec-{s.id}" href={link(s.href)} aria-current={currentHref === s.href ? 'page' : undefined} tabindex={collapsed ? -1 : undefined} onclick={onpick}>{s.label}</a>{:else}<span class="t" id="{id}-sec-{s.id}">{s.label}</span>{/if}
							{#if news.dot}<span class="flag" class:bad={news.dot === 'bad'} aria-hidden="true"></span>{/if}
							<button type="button" class="acc-fold" aria-expanded={open} aria-controls="{id}-list-{s.id}" aria-label={t('frame.sidebar.sectionPages', { name: s.label ?? '' }) + told} tabindex={collapsed ? -1 : undefined} onclick={() => flip(s.id)}>
								<span class="chev" aria-hidden="true"><Icon name="chevronDown" size={14} stroke={2} /></span>
							</button>
						</div>
					{:else if s.label}
						<button type="button" class="sec" class:shut={!open} id="{id}-sec-{s.id}" aria-expanded={open} aria-controls="{id}-list-{s.id}" aria-label={told ? s.label + told : undefined} disabled={collapsed} onclick={() => flip(s.id)}>
							<span class="t">{s.label}</span>
							{#if told && news.dot}<span class="flag" class:bad={news.dot === 'bad'} aria-hidden="true"></span>{/if}
							{#if told && news.count}<b class="count" aria-hidden="true">{news.count > 99 ? '99+' : news.count}</b>{/if}
							<span class="chev" aria-hidden="true"><Icon name="chevronDown" size={14} stroke={2} /></span>
							<span class="div" aria-hidden="true"></span>
						</button>
					{/if}
					<div class="fold" class:shut={!open} inert={!open}>
						<ul id="{id}-list-{s.id}" aria-labelledby={s.label ? `${id}-sec-${s.id}` : undefined}>
							{#each s.items as item (key(s, item))}
								<li onpointerenter={() => warmHover(item.href)} onpointerleave={warmCancel} onpointerdown={() => warmNow(item.href)}>
									<SidebarItem href={link(item.href)} label={item.label} icon={item.icon} current={currentHref === item.href} {collapsed} badge={item.badge} badgeLabel={item.badgeLabel} ring={item.ring} dot={item.dot} {dotPanel} badgeTestid={item.href === '/downloads' ? 'nav-decide' : undefined} onclick={onpick} />
								</li>
							{/each}
						</ul>
					</div>
				</div>
			{/each}
		</div>
	</nav>
	{#if footer}<div class="foot">{@render footer()}</div>{/if}
</aside>

<style>
	.ui-sidebar {
		--w: var(--sidebar-expanded);
		position: fixed; z-index: 40; inset-block: 0; inset-inline: 0 auto; width: var(--w); display: flex; flex-direction: column;
		padding: 10px 10px 10px; background: var(--sidebar-bg); border-inline-end: 1px solid var(--line);
		-webkit-backdrop-filter: saturate(180%) blur(20px); backdrop-filter: saturate(180%) blur(20px);
		/* Folding and opening is one move: the width, the content beside it (AppShell) and the section headings all
		   start on the same frame with the same duration and curve. Icons and the logo stay put at the left; only words fade.
		   Opening: the words fade in a beat later, once there is room for them. Folding: they fade out quickly, at once. */
		transition: width var(--dur-fold, var(--dur)) var(--ease-fold, var(--ease-out)), box-shadow var(--dur-fold, var(--dur)) var(--ease-fold, var(--ease-out));
		--label-delay: calc(var(--dur-fold, var(--dur)) * 0.3);
		--label-dur: var(--dur-fast);
	}
	.ui-sidebar.collapsed {
		--w: var(--sidebar-collapsed);
		--label-delay: 0ms;
		--label-dur: calc(var(--dur-fold, var(--dur)) * 0.4);
	}
	@supports not (backdrop-filter: blur(1px)) { .ui-sidebar { background: var(--sidebar-solid); } }
	.overlay { box-shadow: var(--shadow-modal); background: var(--sidebar-solid); }
	/* The logo sits where the row icons line up (centre 34px) in both widths, so it never moves; the toggle rides the right edge. */
	.top { position: relative; display: flex; align-items: center; gap: 6px; min-height: 44px; padding: 0 2px 0 10px; margin-bottom: 6px; }
	.brand { display: flex; align-items: center; gap: 10px; min-width: 0; height: 40px; border-radius: calc(8px * var(--radius-scale, 1)); font: var(--t-headline); font-size: 17px; letter-spacing: -0.02em; white-space: nowrap; overflow: hidden; }
	.brand :global(.brand-mark) { flex: none; }
	.brand:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	.word { transition: opacity var(--label-dur) var(--ease-out) var(--label-delay); }
	.collapsed .word { opacity: 0; }
	.tog :global(.ui-ibtn.ui-ibtn) { border-radius: var(--r-btn); }
	.tog { position: absolute; inset-inline-end: 2px; top: 50%; translate: 0 -50%; transition: opacity var(--label-dur) var(--ease-out) var(--label-delay), visibility 0s linear 0s; }
	/* Folded: the top bar has its own toggle; this one fades out and stops taking clicks once it is gone. */
	.collapsed .tog { opacity: 0; visibility: hidden; transition: opacity var(--label-dur) var(--ease-out), visibility 0s linear var(--label-dur); }
	.scroll { flex: 1; min-height: 0; overflow-y: auto; overflow-x: hidden; margin: 0 -4px; padding: 0 4px; scrollbar-width: thin; }
	.list { position: relative; }
	.pill { position: absolute; z-index: 0; left: 0; right: 0; top: 0; border-radius: calc(9px * var(--radius-scale, 1)); background: var(--surface-3); opacity: 0; transition: transform var(--dur) var(--ease-spring), height var(--dur) var(--ease-spring), opacity var(--dur-fast) var(--ease-out); }
	.pill.on { opacity: 1; }
	.pill.still { transition: opacity var(--dur-fast) var(--ease-out); }
	.section + .section { margin-top: 12px; }
	.sec { display: flex; align-items: center; gap: 8px; width: 100%; height: 28px; padding: 4px 10px 0 12px; border: 0; border-radius: calc(7px * var(--radius-scale, 1)); background: none; color: var(--text-muted); font: 600 12px/1.3 var(--font-ui); text-align: start; white-space: nowrap; overflow: hidden; position: relative; cursor: pointer; transition: height var(--dur-fold, var(--dur)) var(--ease-fold, var(--ease-out)), padding-top var(--dur-fold, var(--dur)) var(--ease-fold, var(--ease-out)), color var(--dur-fast) var(--ease-out); }
	.section + .section { transition: margin-top var(--dur-fold, var(--dur)) var(--ease-fold, var(--ease-out)); }
	.sec .t { display: block; flex: 1; min-width: 0; padding-top: .2em; margin-top: -.2em; overflow: hidden; text-overflow: ellipsis; transition: opacity var(--label-dur) var(--ease-out) var(--label-delay); }
	.collapsed .sec .t { opacity: 0; }
	.div { position: absolute; left: 14px; right: 14px; top: 13px; height: 1px; background: var(--line-strong); opacity: 0; transition: opacity var(--label-dur) var(--ease-out), top var(--dur-fold, var(--dur)) var(--ease-fold, var(--ease-out)); }
	.collapsed .div { opacity: 1; }
	.collapsed .section + .section { margin-top: 2px; }
	/* Icons only: a thin divider instead of a heading, so every row fits on a laptop screen. */
	.collapsed .sec { height: 14px; padding-top: 0; }
	.collapsed .div { top: 7px; }
	.scroll.more { -webkit-mask-image: linear-gradient(to bottom, #000 calc(100% - 56px), transparent); mask-image: linear-gradient(to bottom, #000 calc(100% - 56px), transparent); scrollbar-width: thin; scrollbar-color: var(--text-muted) transparent; }
	ul { display: flex; flex-direction: column; gap: 2px; }
	li { position: relative; }
	/* Settings: the heading carries the section's name as a link, its status flag and a fold button, with the same height, spacing and rows as the main menu, so moving between them does not shift. */
	.acc + .acc { margin-top: 12px; transition: margin-top var(--dur-fold, var(--dur)) var(--ease-fold, var(--ease-out)), padding-top var(--dur-fold, var(--dur)) var(--ease-fold, var(--ease-out)); }
	.acc-row { position: relative; display: flex; align-items: center; gap: 8px; height: 28px; padding: 4px 10px 0 12px; color: var(--text-muted); font: 600 12px/1.3 var(--font-ui); white-space: nowrap; transition: height var(--dur-fold, var(--dur)) var(--ease-fold, var(--ease-out)), padding-top var(--dur-fold, var(--dur)) var(--ease-fold, var(--ease-out)); }
	.sec:hover { color: var(--text); }
	.sec:disabled { cursor: default; opacity: 1; }
	.sec:focus-visible, .acc-row a.t:focus-visible, .acc-fold:focus-visible { outline: none; box-shadow: inset 0 0 0 2px color-mix(in srgb, var(--text, #fff) 35%, transparent); }
	.chev { flex: none; display: grid; place-items: center; transition: rotate var(--dur) var(--ease-out); }
	/* Open points down at the rows; folded points at the heading's end, as in the list of files on Downloads. */
	.shut .chev { rotate: -90deg; }
	:global([dir='rtl']) .shut .chev { rotate: 90deg; }
	.collapsed .chev, .collapsed .acc-fold { display: none; }
	/* Settings heading: the name is a link to the section's page and sits above the selected fill when that page is open.
	   The link and the fold button are 24px tall, the least a pointer target may be. */
	.acc-row > * { position: relative; z-index: 1; }
	.acc-row a.t { display: block; line-height: 24px; border-radius: calc(7px * var(--radius-scale, 1)); color: inherit; text-decoration: none; transition: color var(--dur-fast) var(--ease-out), opacity var(--label-dur) var(--ease-out) var(--label-delay); }
	.acc-row a.t:hover, .acc-row a.t[aria-current='page'] { color: var(--text); }
	/* The fold button: its own small hover so the two targets read apart; on touch it reaches 44px. */
	.acc-fold { flex: none; display: grid; place-items: center; width: 24px; height: 24px; margin-inline-end: -5px; padding: 0; border: 0; border-radius: calc(6px * var(--radius-scale, 1)); background: none; color: inherit; cursor: pointer; transition: background var(--dur-fast) var(--ease-out), color var(--dur-fast) var(--ease-out); }
	.acc-fold:hover { background: color-mix(in srgb, var(--surface-3) 70%, transparent); color: var(--text); }
	/* The rows fold to nothing from their real height; the slim inline margin keeps a row's dot button from being clipped. */
	.fold { display: grid; grid-template-rows: 1fr; transition: grid-template-rows var(--dur) var(--ease-out); }
	.fold.shut { grid-template-rows: 0fr; }
	.fold > ul { min-height: 0; overflow: hidden; margin-inline: -4px; padding-inline: 4px; }
	/* Open: room for a keyboard outline drawn outside the first and last row. */
	.fold:not(.shut) > ul { overflow: clip; overflow-clip-margin: 4px; }
	@media (prefers-reduced-motion: reduce) { .fold, .chev { transition: none; } }
	.acc-row .t { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; transition: opacity var(--label-dur) var(--ease-out) var(--label-delay); }
	.flag { flex: none; width: 7px; height: 7px; border-radius: 50%; background: var(--wait); }
	.flag.bad { background: var(--fail); }
	.count { display: grid; place-items: center; flex: none; box-shadow: inset 0 0 0 1px var(--line); background: var(--surface-3); color: var(--text); min-width: var(--count-h); height: var(--count-h); padding: var(--count-pad); border-radius: var(--count-r); font: var(--count-font); font-variant-numeric: tabular-nums; }
	/* Folded: the group name row takes no room, so each line sits halfway between its two groups. */
	.collapsed .acc-row { justify-content: center; padding: 0; height: 0; overflow: hidden; }
	/* Folded: the heading word leaves the row (so the flag centres) but stays where it was while it fades. */
	.collapsed .acc-row .t { position: absolute; inset-inline: 12px 0; opacity: 0; text-overflow: clip; }
	.collapsed .acc + .acc { margin-top: 11px; border-top: 1px solid var(--line-strong); padding-top: 6px; }
	.foot { margin-top: 8px; padding-top: 8px; border-top: 1px solid var(--line); }
	/* Short windows (1366x768 and below, phones sideways): tighter rows so more of the menu shows above the account bar. */
	@media (max-height: 800px) {
		.ui-sidebar { padding-block: 6px; }
		.top { margin-bottom: 2px; }
		.section + .section { margin-top: 6px; }
		.sec, .acc-row { height: 24px; padding-top: 0; }
		ul { gap: 0; }
	}
	/* Touch: headings are as tall as the rows, in short windows as well. */
	@media (pointer: coarse) {
		.sec, .acc-row { height: 44px; padding-top: 0; }
		.acc-row a.t { line-height: 44px; }
		.acc-fold::before { content: ''; position: absolute; inset: -12px -10px; }
	}
	@media (max-width: 767px) { .ui-sidebar { display: none; } }
</style>
