<script lang="ts">
	import { tick, type Snippet } from 'svelte';
	import Button from '#lib/ui/Button.svelte';
	import Icon from '#lib/ui/Icon.svelte';
	import IconButton from '#lib/ui/IconButton.svelte';
	import { to } from '#lib/core/paths.ts';
	import Menu, { type MenuItem } from '#lib/ui/Menu.svelte';
	import Popover from '#lib/ui/Popover.svelte';
	import { densityLabels, posterLabels, type Density, type PosterSize } from '#lib/ui/library-art.ts';
	import ColumnChooser from './ColumnChooser.svelte';
	import LibraryKindSwitch from './LibraryKindSwitch.svelte';
	import type { ShelfKind } from './last-kind.ts';
	import LibraryViewSwitch from './LibraryViewSwitch.svelte';
	import type { Kind } from './library.ts';
	import { columnsFor, type Column, type LibKind } from './table.ts';
	import type { View } from './library-view.ts';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { registerPageTopbar } from '#lib/core/top-crumbs.svelte.ts';

	type Props = {
		phone: boolean;
		/** The list has room for full columns, also under the phone toolbar. */
		wide: boolean;
		kind: Kind;
		loaded: boolean;
		error: string;
		countText: string;
		/** What this person can switch between; shown where there is no side menu. */
		kinds: ShelfKind[];
		sidebarCollapsed: boolean;
		sidebarButton: Snippet;
		find: Snippet;
		sortFilter: Snippet;
		view: View;
		setView: (v: View) => void;
		sizeItems: MenuItem[];
		posterSize: PosterSize;
		density: Density;
		listWidth: number;
		filtersOn: number;
		sortOpen: boolean;
		findOpen: boolean;
		findWords: string;
		q: string;
		syncUrl: () => void;
		columns: Column[];
		cutIds?: string[];
		libKind: LibKind;
		setColumns: (c: Column[]) => void;
		canManage: boolean;
		shownCount: number;
		selecting: boolean;
		startSelecting: () => void;
		stopSelecting: () => void;
		addItems: MenuItem[];
		/** The amber music pair (warning and find better copies); draws nothing when there is nothing to fix. */
		musicFix?: Snippet;
		/** Files in Recently deleted; null: not counted (or not allowed). */
		deletedCount?: number | null;
		leavingCount?: number;
	};
	let { phone, wide, kind, loaded, error, countText, kinds, sidebarCollapsed, sidebarButton, find, sortFilter, view, setView, sizeItems, posterSize, density, listWidth, filtersOn, sortOpen = $bindable(), findOpen = $bindable(), findWords, q = $bindable(), syncUrl, columns, cutIds = [], libKind, setColumns, canManage, shownCount, selecting, startSelecting, stopSelecting, addItems, musicFix, deletedCount = null, leavingCount = 0 }: Props = $props();

	const viewOptions = $derived([{ value: 'rows', label: t('mediafiles.toolbar.rows'), icon: 'menu' }, { value: 'table', label: t('mediafiles.toolbar.banners'), icon: 'image' }, { value: 'posters', label: t('mediafiles.toolbar.posters'), icon: 'grid' }, { value: 'overview', label: t('mediafiles.toolbar.overview'), icon: 'info' }] as { value: View; label: string; icon: 'menu' | 'image' | 'grid' | 'info' }[]);
	// Phones: the views, Columns, Leaving soon, Recently deleted and Add sit behind one ⋯, and the search is an icon that opens over the row, so the toolbar keeps to one row.
	let columnsOpen = $state(false);
	const phoneMore = $derived<MenuItem[]>([
		...(kinds.length > 1 && loaded && !error ? [{ kind: 'heading', label: countText } as const, { kind: 'separator' } as const] : []),
		{ kind: 'heading', label: t('mediafiles.view.label') },
		...viewOptions.map((o) => ({ label: o.label, icon: o.icon, checked: o.value === view, onselect: () => setView(o.value) })),
		...(kind !== 'all' ? [{ kind: 'separator' } as const, { label: t('mediafiles.columns.title'), icon: 'eye' as const, disabled: view === 'posters', onselect: () => (columnsOpen = true) }] : []),
		...(canManage && addItems.length ? [{ kind: 'separator' } as const, { kind: 'heading', label: t('mediafiles.toolbar.addTo') } as const] : []),
		...(canManage ? addItems : []),
		...(canManage && (leavingCount || deletedCount !== null) ? [{ kind: 'separator' } as const] : []),
		...(leavingCount ? [{ label: t('mediafiles.cleanup.leavingN', { n: leavingCount }), icon: 'clock' as const, href: to('/library/leaving-soon') }] : []),
		...(canManage && deletedCount !== null ? [{ label: deletedCount ? t('mediafiles.toolbar.deletedN', { n: deletedCount }) : t('mediafiles.sortFilter.recentlyDeleted'), icon: 'trash' as const, href: to('/library/deleted') }] : [])
	]);
	let toolbarEl = $state<HTMLElement>();
	let stuck = $state(false);
	function checkStuck() {
		if (!toolbarEl) return;
		const bar = parseFloat(getComputedStyle(toolbarEl).top) || 0;
		stuck = window.scrollY > 0 && getComputedStyle(toolbarEl).position === 'sticky' && toolbarEl.getBoundingClientRect().top <= bar + 0.5;
	}
</script>

<svelte:window onscroll={checkStuck} onresize={checkStuck} />

<div class="toolbar" class:stuck class:topbar={!phone} role="toolbar" aria-label={t('mediafiles.toolbar.label')} bind:this={toolbarEl} use:registerPageTopbar={!phone}>
	{#if phone}
		<p class="count" class:quiet={kinds.length > 1} aria-live="polite">{#if loaded && !error}{countText}{/if}</p>
	{:else}
		{#if sidebarCollapsed}<span class="cap">{@render sidebarButton()}</span>{/if}
		{@render find()}
	{/if}
	{#if kinds.length > 1}<span class="t-kinds cap"><LibraryKindSwitch {kind} {kinds} /></span>{/if}
	{#if !phone}<span class="t-view cap"><LibraryViewSwitch value={view} options={viewOptions} onchange={(v) => setView(v)} sizeItems={(view === 'table' || view === 'posters') ? sizeItems : null} sizeLabel={view === 'posters' ? posterLabels[posterSize] : densityLabels[density]} /></span>{/if}
	<span class="filter-btn cap" class:on={filtersOn > 0}>
		{#if phone}
			<IconButton icon="sliders" variant="tinted" label={filtersOn ? t('mediafiles.toolbar.sortFilterN', { n: filtersOn }) : t('mediafiles.toolbar.sortFilter')} aria-haspopup="dialog" onclick={() => (sortOpen = true)} data-testid="library-sort-filter" />{#if filtersOn}<b class="fn" aria-hidden="true">{filtersOn}</b>{/if}
		{:else}
			<Popover label={t('mediafiles.toolbar.sortAndFilter')} variant="button" icon="sliders" text={filtersOn ? t('mediafiles.toolbar.sortFilterN', { n: filtersOn }) : t('mediafiles.toolbar.sortFilter')} width={620} panelClass="sf-pop" bind:open={sortOpen}>
				{#snippet children()}{@render sortFilter()}{/snippet}
			</Popover>
		{/if}
	</span>
	{#if phone}
		<span class="t-find"><IconButton icon="search" variant="tinted" tipSide="below-end" label={findWords} aria-pressed={findOpen || !!q} onclick={() => { findOpen = true; void tick().then(() => document.getElementById('find')?.focus()); }} /></span>
	{/if}
	<span class="tool-gap"></span>
	<span class="t-tools cap">
	{#if kind !== 'all' && !phone}<span class="t-cols" class:off={view === 'posters'} inert={view === 'posters'}><ColumnChooser {columns} cut={cutIds} onchange={setColumns} onreset={() => setColumns(columnsFor(libKind))} /></span>{/if}
	{#if canManage && shownCount}<span class="t-sel">{#if phone}<IconButton icon="check" variant={selecting ? 'filled' : 'tinted'} label={selecting ? t('mediafiles.toolbar.done') : t('mediafiles.toolbar.select')} onclick={() => (selecting ? stopSelecting() : startSelecting())} data-testid="library-select" />{:else}<Button variant={selecting ? 'primary' : 'secondary'} size="md" icon="check" onclick={() => (selecting ? stopSelecting() : startSelecting())} data-testid="library-select">{selecting ? t('mediafiles.toolbar.done') : t('mediafiles.toolbar.select')}</Button>{/if}</span>{/if}
	{#if phone}
		{#if phoneMore.length}<span class="t-add"><Menu label={t('discover.titlePage.moreActions')} variant="icon" icon="more" items={phoneMore} width={220} align="end" /></span>{/if}
	{:else}
	{#if leavingCount}
		<span class="t-del"><IconButton icon="clock" href={to('/library/leaving-soon')} badge={leavingCount} label={t('mediafiles.cleanup.leavingN', { n: leavingCount })} tipSide="below-end" data-testid="library-leaving-top" /></span>
	{/if}
	{#if canManage && deletedCount !== null}
		<span class="t-del"><IconButton icon="trash" href={to('/library/deleted')} badge={deletedCount} label={deletedCount ? t('mediafiles.toolbar.deletedN', { n: deletedCount }) : t('mediafiles.sortFilter.recentlyDeleted')} tipSide="below-end" data-testid="library-deleted-top" /></span>
	{/if}
	{#if canManage}
		<span class="t-add"><Menu label={t('mediafiles.toolbar.addTo')} variant="button" text={t('mediafiles.toolbar.add')} icon="plus" items={addItems} width={190} align="end" /></span>
	{/if}
	{/if}
	{#if canManage && musicFix}<span class="t-fix">{@render musicFix()}</span>{/if}
	</span>
	{#if phone && findOpen}
		<div class="find-box rise">
			<span class="find-ic" aria-hidden="true"><Icon name="search" size={16} /></span>
			<label class="sr-only" for="find">{findWords}</label>
			<input id="find" class="input find" type="search" bind:value={q} oninput={(event) => { q = event.currentTarget.value; syncUrl(); }} onblur={() => (findOpen = false)} onkeydown={(e) => e.key === 'Escape' && (findOpen = false)} placeholder={findWords} autocomplete="off" maxlength="256" />
			<span class="find-x"><IconButton icon="x" size="sm" label={t('library.page.clear')} onpointerdown={(e) => e.preventDefault()} onclick={() => { q = ''; syncUrl(); findOpen = false; }} /></span>
		</div>
	{/if}
</div>

{#if phone && kind !== 'all'}<ColumnChooser {columns} cut={cutIds} sheet note={!wide} bind:open={columnsOpen} onchange={setColumns} onreset={() => setColumns(columnsFor(libKind))} />{/if}

<style>
	/* Sort and filter is two tall columns: give it the room the window has, so the Sort column never scrolls under the saved-filter footer. */
	:global(.panel.panel.sf-pop) { max-height: min(calc(100dvh - 96px), 760px); }
	/* One row, and the page has no top bar above it (as on Downloads): search, view and size, sort and filter, columns, select, add. Each group sits in the same glass capsule the Downloads row uses. Pinned, it is one solid band. */
	.toolbar { position: sticky; top: 0; z-index: 6; display: flex; align-items: center; gap: 8px; flex-wrap: wrap; margin: calc(-1 * var(--s-6, 24px)) calc(-1 * var(--gutter, 0px)) 0; padding: 10px var(--gutter, 0px); background: var(--sidebar-bg); border-bottom: 1px solid var(--line); }
	/* Same glass as the app top bar: the blur sits on a layer behind, so the capsules' own glass still sees the page. */
	.toolbar::before { content: ''; position: absolute; inset: 0; z-index: -1; pointer-events: none; -webkit-backdrop-filter: saturate(180%) blur(20px); backdrop-filter: saturate(180%) blur(20px); }
	/* On the desktop the pinned band is the sidebar's colour, flush at the top, and its row centres on the logo row (32px). */
	.toolbar.topbar { padding-block: 4px; min-height: var(--topbar); box-sizing: border-box; }
	.toolbar.topbar .cap { display: flex; flex: none; align-items: center; gap: 2px; height: var(--topbar-ctl); box-sizing: border-box; padding: 3px; border: 1px solid var(--line); border-radius: calc(14px * var(--radius-scale, 1)); background: color-mix(in srgb, var(--surface-1) 72%, transparent); -webkit-backdrop-filter: blur(18px) saturate(1.4); backdrop-filter: blur(18px) saturate(1.4); box-shadow: inset 0 1px 0 rgb(255 255 255 / 0.06), 0 6px 20px -10px color-mix(in srgb, var(--shade, #000) 35%, transparent); }
	/* Over the poster wall the bar is the same light glass as the app's top bar. */
	:global(html:has([data-poster-wall])) .toolbar { background-color: color-mix(in srgb, var(--bg) 62%, transparent); border-bottom-color: color-mix(in srgb, var(--text) 8%, transparent); }
	.toolbar.topbar .cap:empty { display: none; }
	.toolbar.topbar .tool-gap { display: none; }
	/* Inside a capsule every control is flat and 44px tall; the capsule is its frame. */
	.toolbar.topbar .cap :global(.ui-btn.secondary), .toolbar.topbar .cap :global(.trigger.button) { height: var(--topbar-in); min-height: var(--topbar-in); padding-inline: 12px; border-radius: var(--r-btn); background: none; box-shadow: none; }
	.toolbar.topbar .cap :global(.ui-btn.primary) { height: var(--topbar-in); min-height: var(--topbar-in); border-radius: var(--r-btn); }
	.toolbar.topbar .cap :global(.ui-btn.secondary:hover), .toolbar.topbar .cap :global(.trigger.button:hover), .toolbar.topbar .cap :global(.trigger.button[aria-expanded='true']) { background: color-mix(in srgb, var(--text) 7%, transparent); }
	.toolbar.topbar .cap :global(.ui-ibtn) { width: var(--topbar-in); height: var(--topbar-in); border-radius: var(--r-btn); }
	.toolbar.topbar .t-view { --vs-bg: transparent; }
	.toolbar.topbar .t-view :global(.vs) { padding: 0; gap: 2px; }
	.toolbar.topbar .t-view :global(.vs button[role='radio']) { min-height: var(--topbar-in); min-width: var(--topbar-in); border-radius: var(--r-btn); }
	.toolbar.topbar .t-view :global(.vs .seg) { border-radius: var(--r-btn); }
	.toolbar.topbar .filter-btn.on :global(.trigger.button) { box-shadow: inset 0 0 0 1.5px color-mix(in srgb, var(--text) 35%, transparent); color: var(--text); }
	.t-tools, .t-sel, .t-add, .t-cols, .t-del, .t-fix { display: contents; }
	/* Posters have no columns: the button dims in place, so the row keeps its layout in every view. */
	.t-cols.off > :global(*) { opacity: .35; }
	.toolbar.topbar .t-tools { display: flex; margin-left: auto; }
	/* A narrower page keeps the one row: first Columns and Select fold to their icons, then Tools and Add too. A folded name is only hidden from the eye, so the button keeps its name for screen readers. */
	.toolbar.topbar { container-type: inline-size; }
	.toolbar.topbar :global(.dlfind) { flex-basis: 200px; min-width: 180px; }
	@container (max-width: 1000px) {
		.toolbar.topbar .t-cols :global(.trigger.button > span), .toolbar.topbar .t-cols :global(.trigger.button > svg:last-child) { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
		.toolbar.topbar .t-sel :global(.ui-btn) { font-size: 0; gap: 0; }
		.toolbar.topbar .t-sel :global(.ui-btn), .toolbar.topbar .t-cols :global(.trigger.button) { width: var(--topbar-in); padding-inline: 0; justify-content: center; }
	}
	@container (max-width: 780px) {
		.toolbar.topbar :global(.dlfind) { flex-basis: 150px; min-width: 150px; }
		.toolbar.topbar :global(.dlfind .kb) { display: none; }
		/* No room to hold the place of a control this view does not have: it would push the row onto two lines. */
		.t-view :global(.size.off), .t-cols.off { display: none; }
	}
	@container (max-width: 1000px) {
		.toolbar.topbar .t-tools :global(.trigger.button > span), .toolbar.topbar .t-tools :global(.trigger.button > svg:last-child), .toolbar.topbar .filter-btn :global(.trigger.button > span), .toolbar.topbar .filter-btn :global(.trigger.button > svg:last-child) { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
		.toolbar.topbar .t-tools :global(.trigger.button), .toolbar.topbar .filter-btn :global(.trigger.button) { width: var(--topbar-in); padding-inline: 0; justify-content: center; }
	}
	.toolbar .count { margin: 0 8px 0 0; min-width: 0; font: var(--t-headline); font-weight: 650; color: var(--text); white-space: nowrap; font-variant-numeric: tabular-nums; }
	.toolbar .count:empty { display: none; }
	.find-box { position: relative; flex: 1 1 220px; max-width: 360px; min-width: 0; }
	.find-ic { position: absolute; left: 11px; top: 50%; translate: 0 -50%; color: var(--text-muted); display: grid; pointer-events: none; }
	.find { width: 100%; min-height: 40px; padding-left: 34px; border-radius: var(--r-btn); background: var(--surface-2); border-color: transparent; }
	/* Touch phones get the full 44px tap height; desktop keeps the slimmer field. */
	@media (pointer: coarse) and (max-width: 767px) { .find { min-height: 44px; } }
	.tool-gap { flex: 1 1 auto; }
	.filter-btn:has(.fn) { display: inline-flex; align-items: center; }
	.fn { margin: 0 12px 0 -6px; font: 600 14px/1 var(--font-ui); font-variant-numeric: tabular-nums; color: var(--text); }
	.filter-btn.on :global(button[aria-haspopup]) { box-shadow: inset 0 0 0 1.5px color-mix(in srgb, var(--text) 35%, transparent); color: var(--text); }
	/* The side menu has the three from here up. */
	@media (min-width: 768px) { .toolbar .t-kinds.t-kinds { display: none; } }
	.toolbar.topbar .t-view { order: 2; }
	.toolbar.topbar .filter-btn { order: 3; }
	.toolbar.topbar .tool-gap { order: 4; }
	.toolbar.topbar .t-tools { order: 5; }
	/* Phone: the whole toolbar is one row. Movies, TV shows and Music, then sort and filter, search, select, more and the amber pair; the search opens over the row. */
	@media (max-width: 767px) {
		/* Buttons are a full tap wide; with the amber pair on a narrow phone they get narrower, never lower. */
		.toolbar { --kb: 40px; --tb: min(var(--tap), calc((100vw - 160px) / 4)); position: relative; flex-wrap: nowrap; gap: 2px; margin: 0 -8px; padding: 8px; }
		.toolbar:has(.t-fix > :global(*)) { --kb: 32px; --tb: min(var(--tap), calc((100vw - 224px) / 4)); }
		.t-kinds { order: 0; flex: none; margin-inline-end: auto; }
		.t-kinds :global(button) { min-width: var(--kb); min-height: calc(var(--tap) - 4px); padding: 0; }
		.t-sel, .t-add, .filter-btn, .t-fix { display: inline-flex; }
		.t-del { display: inline-flex; }
		/* Nothing amber to show: no empty slot, so the last button sits at the edge. */
		.t-fix:not(:has(> :global(*))) { display: none; }
		.toolbar .count { order: 0; flex: 1 1 0; min-width: 0; margin: 0; overflow: hidden; text-overflow: ellipsis; }
		/* The switch says which kind this is, so the count is read out here and shown in the ⋯ menu. */
		.toolbar .count.quiet { position: absolute; width: 1px; height: 1px; clip-path: inset(50%); }
		.filter-btn { order: 2; position: relative; }
		.t-find { order: 3; }
		.t-sel { order: 5; }
		.t-del { order: 6; }
		.t-add { order: 7; }
		.t-fix { order: 8; }
		.tool-gap { display: none; }
		.toolbar :global(.ui-ibtn), .toolbar :global(.trigger.icon) { flex: none; width: var(--tb); height: var(--tap); min-height: var(--tap); padding: 0; justify-content: center; border-radius: var(--r-btn); background: var(--surface-2); }
		/* The number sits on the button's corner and takes no room in the row. */
		.fn { position: absolute; top: 4px; inset-inline-end: 5px; margin: 0; font-size: 11px; pointer-events: none; }
		.toolbar :global(.ui-ibtn.filled) { background: var(--accent-fill); }
		.toolbar .find-box :global(.ui-ibtn) { background: none; }
		.find-box { position: absolute; inset: 6px 8px; z-index: 2; flex: none; max-width: none; display: flex; align-items: center; background: var(--bg); box-shadow: 0 0 0 8px var(--bg); }
		.find-box .find { height: 100%; min-height: 0; padding-right: 40px; }
		.find-x { position: absolute; right: 4px; top: 50%; translate: 0 -50%; display: inline-flex; }
	}
</style>
