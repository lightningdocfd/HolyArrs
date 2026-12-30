<script lang="ts">
	import { tick, flushSync, type Snippet } from 'svelte';
	import { t, tn } from '#lib/core/i18n/i18n.svelte.ts';
	import Icon, { type IconName } from '#lib/ui/Icon.svelte';
	import Sheet from '#lib/ui/Sheet.svelte';
	import TopMenu from './TopMenu.svelte';
	import DlFind from './DlFind.svelte';
	import { tip } from './tip.ts';
	import { matchBar } from './match-bar.svelte.ts';
	import { actionName } from './action-name.ts';
	import { KIND_TABS } from './size.ts';
	import { NO_LABELS, flipLabel, liveKeys, type LabelKind, type LabelPick } from './manage.ts';

	// Download toolbar: actions on the left, Library and Sources filters on the right. On phones one compact bar replaces it.
	type Act = { key: string; icon: IconName; label: string; hint: string; disabled: boolean; busy?: boolean; run?: () => void; href?: string; more?: { label: string; onselect: () => void }[] };
	let {
		kindOn = $bindable(''),
		srcOn = $bindable(''),
		trackOn = $bindable(''),
		trackAll = 0,
		trackHosts = [],
		trackProblems = 0,
		trackBad = [],
		labelOn = $bindable({ ...NO_LABELS }),
		labelOpts = { who: [], category: [], tag: [] },
		filteredCount,
		kindCount,
		srcCount,
		sources,
		actions,
		watch = false,
		term = $bindable(''),
		shown,
		total,
		side = false,
		sideControls = 'sidebar',
		onside,
		searchKey = 'Ctrl K',
		allItems = [],
		tabsOn = false,
		statusSnip
	}: {
		kindOn?: string;
		srcOn?: string;
		trackOn?: string;
		trackAll?: number;
		trackHosts?: { key: string; label: string; count: number }[];
		trackProblems?: number;
		/** Each tracker with a problem, the plain reason and how many downloads it touches. */
		trackBad?: { host: string; reason: string; count: number }[];
		labelOn?: LabelPick;
		/** The people, categories and tags that can be picked. */
		labelOpts?: Record<LabelKind, { key: string; label: string; count: number }[]>;
		/** Rows left after every filter, for the Filters panel's Show button. */
		filteredCount?: number;
		kindCount: (k: string) => number;
		srcCount: (k: string) => number;
		/** The networks that can be picked. */
		sources: { key: string; label: string }[];
		actions: Act[];
		watch?: boolean;
		term?: string;
		shown: number;
		total: number;
		side?: boolean;
		sideControls?: string;
		onside?: () => void;
		searchKey?: string;
		/** Phone menu for the bulk actions. */
		allItems?: { label: string; onselect: () => void }[];
		/** From 768px the speed sits in this row. */
		tabsOn?: boolean;
		statusSnip?: Snippet<[boolean]>;
	} = $props();
	let allMenu = $state<TopMenu>();
	let allBtn = $state<HTMLButtonElement>();
	// One row at every desktop width: the search folds to an icon that opens over the row, then the buttons fold to icons.
	// The search field stays open and grows to fill the row. Only when the row does not fit, it collapses in steps, picked by measuring: search at its minimum, then icon buttons, then the search folded to an icon.
	let vw = $state(typeof window === 'undefined' ? 1400 : window.innerWidth);
	let rowEl = $state<HTMLElement>();
	let fi = $state(false);
	// Labels fold away one group at a time (Filters and Match first, then Network, Library, Actions), so a button keeps its text while it fits.
	let lv = $state(0);
	const ioT = $derived(lv >= 1);
	const ioA = $derived(lv >= 2);
	// Last resort once every label and the search are icons: Match and Filters, then Network, move into one ... menu.
	let ov = $state(0);
	let ovBtn = $state<HTMLButtonElement>();
	let ovMenu = $state<TopMenu>();
	const desk = $derived(vw >= 768);
	// Folds in order: speed, button labels, search to an icon, then Match and Filters into the ... menu.
	let hs = $state(false);
	const STEPS: [number, number, boolean, number][] = [[0, 0, false, 0], [1, 0, false, 0], [1, 1, false, 0], [1, 2, false, 0], [1, 2, true, 0], [1, 2, true, 1]];
	function fit() {
		if (!rowEl) return;
		if (!desk) {
			fi = false;
			lv = 0;
			ov = 0;
			hs = false;
			return;
		}
		const over = () => rowEl!.scrollWidth > rowEl!.clientWidth + 1;
		for (const [h, l, f, o] of STEPS) {
			hs = !!h;
			lv = l;
			fi = f;
			ov = o;
			flushSync();
			if (!over()) return;
		}
	}
	// The actions come as a new list with every live update; the row is fitted again only when their words change.
	const actWords = $derived(actions.map((a) => a.label).join('|'));
	$effect(() => {
		void desk;
		void actWords;
		void matchBar.count;
		void groups.length;
		void trackHosts.length;
		void trackProblems;
		void fCount;
		void tabsOn;
			void tick().then(fit);
	});
	$effect(() => {
		if (!rowEl) return;
		let w = rowEl.clientWidth;
		const ro = new ResizeObserver(() => {
			if (!rowEl || Math.abs(rowEl.clientWidth - w) < 1) return;
			w = rowEl.clientWidth;
			fit();
		});
		ro.observe(rowEl);
		return () => ro.disconnect();
	});
	// The speeds come and go with the transfers: the row is fitted again when it no longer holds them, or when a good piece of them went and there is room to unfold.
	let stsEl = $state<HTMLElement>();
	$effect(() => {
		if (!stsEl) return;
		let w = stsEl.offsetWidth;
		const ro = new ResizeObserver(() => {
			if (!stsEl || !rowEl) return;
			const less = w - stsEl.offsetWidth;
			w = stsEl.offsetWidth;
			if (less > 24 || rowEl.scrollWidth > rowEl.clientWidth + 1) fit();
		});
		ro.observe(stsEl);
		return () => ro.disconnect();
	});
	let findOpen = $state(false);
	let fw = $state<HTMLElement>();
	function openFind() {
		findOpen = true;
		void tick().then(() => fw?.querySelector('input')?.focus());
	}
	const fwOut = (e: FocusEvent) => {
		if (!fw?.contains(e.relatedTarget as Node | null)) findOpen = false;
	};

	const KIND_ICON: Record<string, IconName> = { movie: 'film', show: 'tv', artist: 'music' };
	const kinds = $derived(KIND_TABS.filter((k) => k.key).map((k) => ({ key: k.key as string, label: k.label, icon: KIND_ICON[k.key] })));

	const pickKind = (k: string) => (kindOn = kindOn === k ? '' : k);
	const pickSrc = (k: string) => (srcOn = srcOn === k ? '' : k);
	const showSide = $derived(side && !!onside);

	// Phones use one compact bar. Start, Pause and Remove act on a picked row, so they live in its details.
	let fOpen = $state(false);
	// Wider screens keep Library and Network in the bar, so their Filters panel holds only the rest.
	let phone = $state(false);
	$effect(() => {
		const mq = matchMedia('(max-width: 640px)');
		const set = () => {
			if (phone !== mq.matches) fOpen = false;
			phone = mq.matches;
		};
		phone = mq.matches;
		mq.addEventListener('change', set);
		return () => mq.removeEventListener('change', set);
	});
	const groups = $derived(
		([
			{ id: 'who', title: t('downloads.col.requested') },
			{ id: 'category', title: t('downloads.col.category') },
			{ id: 'tag', title: t('downloads.bar.tags') }
		] as { id: LabelKind; title: string }[]).filter((g) => labelOpts[g.id].length)
	);
	// A pick whose rows are hidden (another network, say) is not shown ticked, and changing that filter drops it.
	const liveOn = (k: LabelKind) => liveKeys(labelOn[k], labelOpts[k]);
	const flip = (k: LabelKind, key: string) => (labelOn = flipLabel({ ...labelOn, [k]: liveOn(k) }, k, key));
	const lCount = $derived(groups.filter((g) => liveOn(g.id).length).length);
	const fCount = $derived((kindOn ? 1 : 0) + (srcOn ? 1 : 0) + (trackOn ? 1 : 0) + lCount);
	const ovItems = $derived<{ label: string; hint?: string; checked?: boolean; key?: string; onselect: () => void }[]>([
		...(matchBar.count ? [{ label: `${t('downloads.cm.match')} (${matchBar.count})`, onselect: () => matchBar.open?.() }] : []),
		{ label: fCount ? t('downloads.bar.filtersOn', { count: fCount }) : t('downloads.bar.filters'), onselect: () => (fOpen = true) }
	]);
	// The Filters window: a rail of sections on the left (a row of tabs on a phone), one section at a time on the right.
	let sec = $state('kind');
	const hasTrk = $derived(trackHosts.length > 0 || trackProblems > 0);
	const rail = $derived<{ id: string; icon: IconName; label: string; note: string; on: boolean }[]>([
		{ id: 'kind', icon: 'film', label: t('downloads.bar.type'), note: kindOn ? (kinds.find((k) => k.key === kindOn)?.label ?? '') : '', on: !!kindOn },
		{ id: 'src', icon: 'usenet', label: t('downloads.bar.source'), note: [srcOn ? (sources.find((o) => o.key === srcOn)?.label ?? '') : '', trackOn ? t('downloads.bar.trackers') : ''].filter(Boolean).join(', '), on: !!srcOn || !!trackOn },
		...groups.map((g) => ({ id: g.id as string, icon: (g.id === 'who' ? 'user' : g.id === 'category' ? 'list' : 'tag') as IconName, label: g.title, note: liveOn(g.id).length ? String(liveOn(g.id).length) : '', on: liveOn(g.id).length > 0 }))
	]);
	$effect(() => {
		if (!rail.some((r) => r.id === sec)) sec = 'kind';
	});
	function railKeys(e: KeyboardEvent) {
		const k = e.key;
		if (!['ArrowDown', 'ArrowUp', 'ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(k)) return;
		const ids = rail.map((r) => r.id);
		const i = ids.indexOf(sec);
		const to = k === 'Home' ? 0 : k === 'End' ? ids.length - 1 : (i + (k === 'ArrowDown' || k === 'ArrowRight' ? 1 : -1) + ids.length) % ids.length;
		e.preventDefault();
		sec = ids[to];
		(e.currentTarget as HTMLElement).querySelector<HTMLElement>(`#dlf-tab-${ids[to]}`)?.focus();
	}
	const addAct = $derived(actions.find((a) => a.key === 'add'));
	const clearAll = () => {
		kindOn = '';
		srcOn = '';
		trackOn = '';
		labelOn = { ...NO_LABELS };
	};
</script>

{#snippet act(a: Act)}
	<span class="aw" data-testid="tb-{a.key}">
		<span class="tw2" use:tip={a.hint !== a.label ? a.hint : ''}>
			{#if a.href}
				<a class="it act stk" href={a.href} title={ioA && a.hint === a.label ? a.label : undefined} aria-label={actionName(a)}><span class="ic"><Icon name={a.icon} size={20} /></span><span class="lb">{a.label}</span></a>
			{:else}
				<button type="button" class="it act stk" class:busy={a.busy} title={ioA && a.hint === a.label ? a.label : undefined} disabled={a.disabled} aria-busy={a.busy || undefined} aria-label={actionName(a)} onclick={() => a.run?.()} data-testid="tb-{a.key}-btn"><span class="ic"><Icon name={a.icon} size={20} /></span><span class="lb">{a.label}</span></button>
			{/if}
		</span>
		{#if a.more}<TopMenu label={t('downloads.bar.moreActions', { key: a.label })} items={a.more} />{/if}
	</span>
{/snippet}

{#snippet acts()}
	{#if !watch}<div class="grp acts" role="toolbar" aria-label={t('downloads.bar.actionsLabel')} data-testid="dl-toolbar">{#each actions as a (a.key)}{@render act(a)}{/each}</div>{/if}
{/snippet}
{#snippet sideBtn()}
	<span class="tw2" use:tip={t('downloads.bar.showSidebar')}><button type="button" class="it side" aria-label={t('downloads.bar.showSidebar')} aria-expanded={false} aria-controls={sideControls} onclick={() => onside?.()} data-testid="dl-side-btn"><span class="ic"><Icon name="sidebar" size={20} /></span></button></span>
{/snippet}

<svelte:window bind:innerWidth={vw} />

<div class="dlbar" class:fi data-testid="dl-bar">
	<div class="row" bind:this={rowEl}>
		{#if showSide || !watch}<div class="cap" class:io={ioA} class:sidecap={watch}>{#if showSide}{@render sideBtn()}{#if !watch}<span class="vr ph" aria-hidden="true"></span>{/if}{/if}{@render acts()}</div>{/if}
		{#if fi}<div class="cap"><span class="tw2" use:tip={t('downloads.list.search')}><button type="button" class="it side" class:on={!!term.trim()} aria-label={t('downloads.list.search')} aria-pressed={findOpen || !!term.trim()} onclick={openFind} data-testid="dl-find-open"><span class="ic"><Icon name="search" size={20} /></span></button></span></div>{/if}
		<div class="fw" class:open={findOpen} bind:this={fw} onfocusin={() => (findOpen = true)} onfocusout={fwOut}><DlFind bind:term {shown} {total} {searchKey} /></div>
		{#if ov >= 1}<div class="cap tail"><span class="tw2" use:tip={t('downloads.dp.more')}><button type="button" class="it side" class:on={fCount > 0} bind:this={ovBtn} aria-haspopup="menu" aria-label={t('downloads.dp.more')} onclick={() => ovBtn && ovMenu?.show(ovBtn)} data-testid="dl-overflow-btn"><span class="ic"><Icon name="more" size={20} /></span></button></span><TopMenu bare bind:this={ovMenu} label={t('downloads.dp.more')} items={ovItems} /></div>{:else}<div class="cap tail" class:io={ioT}>{#if matchBar.count}<span class="tw2" use:tip={matchBar.words}><button type="button" class="it stk mt" aria-label={matchBar.words} onclick={() => matchBar.open?.()} data-testid="dl-match-open"><span class="ic cn"><Icon name="tag" size={20} /><b class="fq" data-testid="dl-match-count">{matchBar.count}</b></span><span class="lb"><span class="tx">{t('downloads.cm.match')}</span></span></button></span>{/if}<button type="button" class="it fl stk more" class:on={fCount > 0} title={ioT ? t('downloads.bar.filters') : undefined} aria-haspopup="dialog" aria-label={fCount ? t('downloads.bar.filtersOn', { count: fCount }) : t('downloads.bar.filters')} onclick={() => (fOpen = true)} data-testid="dl-more-filters">
				<span class="ic" class:cn={fCount > 0}><Icon name="sliders" size={20} />{#if fCount}<b class="fq" data-testid="dl-bar-filters-count">{fCount}</b>{/if}</span><span class="lb">{t('downloads.bar.filters')}</span>
			</button></div>{/if}
		{#if tabsOn && statusSnip}<div class="cap sts" bind:this={stsEl}>{@render statusSnip(hs)}</div>{/if}
	</div>
	<div class="pbar" data-testid="dl-phonebar">
		{#if addAct && !watch}<button type="button" class="pbn add" onclick={() => addAct.run?.()} aria-label={actionName(addAct)} data-testid="dl-phone-add"><Icon name="plus" size={18} /><span>{t('downloads.bar.add')}</span></button>{/if}
		<button type="button" class="pbn" class:has={fCount > 0} aria-haspopup="dialog" aria-label={fCount ? t('downloads.bar.filtersOn', { count: fCount }) : t('downloads.bar.filters')} onclick={() => (fOpen = true)} data-testid="dl-filters-btn">
			<Icon name="sliders" size={18} stroke={2} />
			<span>{t('downloads.bar.filters')}</span>{#if fCount}<b class="fc" data-testid="dl-filters-count">{fCount}</b>{/if}
		</button>
		{#if matchBar.count}<button type="button" class="pbn mt" aria-label={matchBar.words} onclick={() => matchBar.open?.()} data-testid="dl-phone-match"><Icon name="tag" size={18} /><span>{t('downloads.cm.match')}</span><b class="fc">{matchBar.count}</b></button>{/if}
		{#if allItems.length}<button type="button" class="pbn ico" bind:this={allBtn} aria-haspopup="menu" aria-label={t('downloads.bar.allDownloads')} onclick={() => allBtn && allMenu?.show(allBtn)} data-testid="dl-all-btn"><Icon name="more" size={18} /></button><TopMenu bare bind:this={allMenu} label={t('downloads.bar.allDownloads')} items={allItems} />{/if}
	</div>
</div>

{#snippet opt(on: boolean, label: string, n: number | undefined, pick: () => void, tid: string, key: string, bad = false)}
	<button type="button" class="fo" class:on class:bad aria-pressed={on} onclick={pick} data-testid={tid} data-key={key}><span class="fl2">{label}</span>{#if n !== undefined}<b>{n}</b>{/if}<span class="ck" aria-hidden="true">{#if on}<Icon name="check" size={16} />{/if}</span></button>
{/snippet}

<Sheet bind:open={fOpen} title={t('downloads.bar.filters')} size="lg" placement={phone ? 'bottom' : 'center'}>
	<div class="fs two" data-testid="dl-filters-sheet">
		<!-- svelte-ignore a11y_interactive_supports_focus -->
		<div class="rail" role="tablist" aria-orientation={phone ? 'horizontal' : 'vertical'} aria-label={t('downloads.bar.filters')} onkeydown={railKeys}>
			{#each rail as r (r.id)}
				<button type="button" class="ri" class:cur={sec === r.id} class:set={r.on} role="tab" id="dlf-tab-{r.id}" aria-selected={sec === r.id} aria-controls="dlf-pane" tabindex={sec === r.id ? 0 : -1} onclick={() => (sec = r.id)} data-testid="dl-f-tab" data-key={r.id}>
					<Icon name={r.icon} size={18} />
					<span class="rt"><b>{r.label}</b>{#if r.note}<em>{r.note}</em>{/if}</span>
					{#if r.on}<i class="dot" aria-hidden="true"></i>{/if}
				</button>
			{/each}
		</div>
		<div class="pane" id="dlf-pane" role="tabpanel" aria-labelledby="dlf-tab-{sec}" tabindex="-1">
			{#if sec === 'kind'}
				<section aria-label={t('downloads.bar.type')}><h3>{t('downloads.bar.type')}</h3><div class="fg">
					{@render opt(!kindOn, t('downloads.bar.everything'), undefined, () => (kindOn = ''), 'dl-f-kind', '')}
					{#each kinds as k (k.key)}{@render opt(kindOn === k.key, k.label, kindCount(k.key), () => (kindOn = k.key), 'dl-f-kind', k.key)}{/each}
				</div></section>
			{:else if sec === 'src'}
				<section aria-label={t('downloads.bar.source')}><h3>{t('downloads.bar.source')}</h3><div class="fg">
					{@render opt(!srcOn, t('downloads.bar.anyNetwork'), undefined, () => (srcOn = ''), 'dl-f-src', '')}
					{#each sources as s (s.key)}{@render opt(srcOn === s.key, s.label, srcCount(s.key), () => (srcOn = s.key), 'dl-f-src', s.key)}{/each}
				</div></section>
				{#if hasTrk}
					<section aria-label={t('downloads.bar.trackers')}><h3 class="th3">{t('downloads.bar.trackers')}{#if trackBad.length}<em>{tn('downloads.bar.problems', trackBad.length)}</em>{/if}</h3><div class="fg">
						{@render opt(!trackOn, t('downloads.bar.allTrackers'), trackAll, () => (trackOn = ''), 'dl-f-trk', '')}
						{#each trackHosts as o (o.key)}{@render opt(trackOn === o.key, o.label, o.count, () => (trackOn = o.key), 'dl-f-trk', o.key, trackBad.some((p) => p.host === o.label))}{/each}
					</div>{#if trackBad.length}<button type="button" class="pa2" onclick={() => { trackOn = 'p:any'; fOpen = false; }} data-testid="dl-tracker-show">{t('downloads.bar.showProblems')}</button>{/if}</section>
				{/if}
			{:else}
				{#each groups.filter((g) => g.id === sec) as g (g.id)}
					<section aria-label={g.title}><h3>{g.title}</h3><div class="fg">
						{@render opt(!liveOn(g.id).length, t('downloads.bar.everything'), undefined, () => (labelOn = { ...labelOn, [g.id]: [] }), `dl-f-${g.id}`, '')}
						{#each labelOpts[g.id] as o (o.key)}{@render opt(labelOn[g.id].includes(o.key), o.label, o.count, () => flip(g.id, o.key), `dl-f-${g.id}`, o.key)}{/each}
					</div></section>
				{/each}
			{/if}
		</div>
	</div>
	{#snippet footer()}
		<button type="button" class="fbtn" disabled={!fCount} onclick={clearAll} data-testid="dl-filters-clear">{t('downloads.bar.clear')}</button>
		<button type="button" class="fbtn pri" onclick={() => (fOpen = false)} data-testid="dl-filters-done">{t('downloads.bar.show', { count: filteredCount ?? shown })}</button>
	{/snippet}
</Sheet>

<style>
	.th3 { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
	.th3 em { font: var(--t-caption); font-style: normal; font-weight: 600; color: var(--wait-text); }
	.pa2 { justify-self: stretch; min-height: 40px; padding: 0 12px; border: 1px solid color-mix(in srgb, var(--wait) 40%, transparent); border-radius: 10px; background: color-mix(in srgb, var(--wait) 14%, transparent); color: var(--wait-text); font: 600 13px/1 var(--font-ui); cursor: pointer; }
	.fs .pa2 { width: 100%; margin-top: 8px; min-height: 44px; }
	.pa2:hover, .pa2:focus-visible { background: color-mix(in srgb, var(--wait) 24%, transparent); outline: none; }
	.dlbar { --ez: cubic-bezier(0.32, 0.72, 0, 1); flex: 1 1 0; min-width: 0; display: grid; gap: 4px; }
	.row { display: flex; flex-wrap: nowrap; align-items: center; gap: 8px; min-width: 0; padding: 4px 0; overflow-x: auto; overflow-y: hidden; overscroll-behavior-x: contain; scrollbar-width: none; }
	.row::-webkit-scrollbar { display: none; }
	.grp { display: flex; flex: none; align-items: center; gap: 2px; padding: 0; margin: 0; border: 0; background: none; }
	.aw, .tw2 { display: inline-flex; align-items: center; flex: none; }

	.cap { display: flex; flex: none; align-items: center; height: var(--topbar-ctl); box-sizing: border-box; padding: 3px; border: 1px solid var(--line); border-radius: calc(14px * var(--radius-scale, 1)); background: color-mix(in srgb, var(--surface-1) 72%, transparent); -webkit-backdrop-filter: blur(18px) saturate(1.4); backdrop-filter: blur(18px) saturate(1.4); box-shadow: inset 0 1px 0 rgb(255 255 255 / 0.06), 0 6px 20px -10px color-mix(in srgb, var(--shade, #000) 35%, transparent); }
	.cap.sts { padding: 3px 6px; }
	.cap > .grp { height: var(--topbar-in); min-height: 0; align-items: stretch; }
	.dlbar .grp > .aw { margin: 0; }

	.it { position: relative; z-index: 1; display: inline-flex; align-items: center; flex: none; gap: 6px; padding: 0 10px; border: 0; border-radius: var(--r-btn); background: none; color: var(--text); font: var(--t-footnote); white-space: nowrap; text-decoration: none; cursor: pointer; transition: background var(--dur-fast) var(--ease-out), color var(--dur-fast) var(--ease-out), transform 180ms var(--ez); }
	.it .ic { position: relative; display: grid; place-items: center; color: inherit; transition: transform 180ms var(--ez); }
	.it .lb { display: inline-flex; align-items: center; gap: 4px; }
	.dlbar .it.stk { display: grid; grid-template-rows: 18px 12px; align-content: center; justify-items: center; gap: 3px; width: auto; min-width: 68px; height: var(--topbar-in); padding: 0 8px; border-radius: var(--r-btn); }
	.dlbar .it.stk .ic { height: 18px; }
	.dlbar .it.stk .lb { font: 500 11px/1 var(--font-ui); letter-spacing: 0; color: var(--text-muted); transition: color 160ms var(--ease-out); }
	.it:hover:not(:disabled) .lb { color: var(--text); }
	.dlbar .it:hover:not(:disabled) { background: color-mix(in srgb, var(--text) 7%, transparent); }
	.dlbar .it:active:not(:disabled) { transform: scale(0.97); }
	.it:disabled { cursor: not-allowed; }
	.dlbar .it:disabled .ic, .dlbar .it:disabled .lb { color: color-mix(in srgb, var(--text) 38%, transparent); }
	.it:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	/* Busy: the icon turns until the action is done. */
	.dlbar .it.busy { cursor: progress; }
	.dlbar .it.busy .ic { animation: dlturn 0.8s linear infinite; }
	@keyframes dlturn { to { transform: rotate(1turn); } }
	.dlbar .it.on, .dlbar .it.on .lb { color: var(--text); font-weight: 500; }
	.dlbar .it.on .ic { color: var(--text); }

	.dlbar .aw { position: relative; }
	/* The corner caret keeps a 24px target (WCAG 2.2 target size); its arrow stays small. */
	.dlbar .aw :global(.caret) { position: absolute; top: -1px; right: -1px; z-index: 2; width: 24px; height: 24px; min-width: 0; margin: 0; padding: 0; border-radius: var(--r-btn); opacity: 0.55; }
	.dlbar .aw :global(.caret:hover) { opacity: 1; background: color-mix(in srgb, var(--text) 10%, transparent); }
	.dlbar .aw :global(.caret svg) { width: 11px; height: 11px; }

	.dlbar .it.side { justify-content: center; width: var(--topbar-in); height: var(--topbar-in); padding: 0; border-radius: var(--r-btn); }
	.vr { flex: none; align-self: center; width: 1px; height: 26px; margin: 0 4px; background: var(--line); }

	@media (min-width: 768px) {
		.row { overflow: visible; }
		.row > .fw { display: flex; flex: 1 1 180px; min-width: 180px; }
		.row > .fw > :global(.dlfind) { flex: 1 1 auto; min-width: 0; }
	}
	@media (max-width: 767px) {
		.row { -webkit-mask-image: linear-gradient(90deg, #000 calc(100% - 20px), transparent); mask-image: linear-gradient(90deg, #000 calc(100% - 20px), transparent); }
		.dlbar .it.stk { min-width: 58px; }
		.row > .fw, .sidecap, .dlbar .it.side, .vr.ph { display: none; }
	}
	.dlbar.fi { position: relative; }
	.dlbar.fi .fw { position: absolute; left: 0; right: 0; top: 4px; z-index: 8; min-width: 0; opacity: 0; pointer-events: none; transition: opacity 160ms var(--ease-out); }
	.dlbar.fi .fw.open { opacity: 1; pointer-events: auto; }
	.dlbar.fi .fw :global(.dlfind) { background: var(--surface-1); }
	.cap.io .it.stk { grid-template-rows: 18px; width: var(--topbar-in); min-width: var(--topbar-in); padding: 0; }
	.cap.io .it.stk .lb { display: none; }
	.cap.io .it.stk.mt, .cap.io .it.stk.more { display: inline-flex; width: auto; min-width: var(--topbar-in); padding: 0 8px; gap: 4px; justify-content: center; }
	.cap.io .it.stk.mt .lb { display: inline-flex; }
	.cap.io .it.stk.mt .tx { display: none; }
	.pbar { display: none; }
	.pbn { display: inline-flex; align-items: center; gap: 6px; height: 44px; padding: 0 14px; border: 1px solid var(--line); border-radius: calc(14px * var(--radius-scale, 1)); background: color-mix(in srgb, var(--surface-1) 72%, transparent); color: var(--text); font: 500 15px/1 var(--font-ui); cursor: pointer; -webkit-tap-highlight-color: transparent; transition: background 160ms var(--ease-out), transform 160ms var(--ez); }
	.pbn:active { transform: scale(0.97); }
	.pbn:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	.pbn.ico { justify-content: center; width: 44px; padding: 0; }
	.pbn.has { border-color: var(--line-strong); background: var(--surface-2); }
	.fc { display: inline-grid; place-items: center; box-sizing: border-box; background: var(--text); color: var(--bg); min-width: var(--count-h); height: var(--count-h); padding: var(--count-pad); border-radius: var(--count-r); font: var(--count-font); font-variant-numeric: tabular-nums; }
	.dlbar .it.mt .ic { color: var(--warn-text, #f5a524); }
	.pbn.mt { border-color: color-mix(in srgb, var(--warn-text, #f5a524) 55%, transparent); }
	.dlbar .it.more .ic.cn, .dlbar .it.mt .ic.cn { display: inline-flex; place-items: normal; align-items: center; gap: 3px; }
	.fq { font: 600 13px/1 var(--font-ui); font-variant-numeric: tabular-nums; color: var(--text); }
	.dlbar .it.mt .lb { display: inline-flex; align-items: center; gap: 4px; }
	.fs { display: grid; gap: 18px; }
	.fs section { display: grid; gap: 6px; align-content: start; }
	.two { grid-template-columns: 200px minmax(0, 1fr); gap: 20px; height: min(420px, calc(88dvh - 210px)); min-height: 0; }
	.rail { display: flex; flex-direction: column; gap: 4px; overflow: auto; min-height: 0; }
	.ri { position: relative; display: flex; align-items: center; gap: 10px; width: 100%; padding: 9px 12px; border: 0; border-radius: calc(10px * var(--radius-scale, 1)); background: transparent; color: var(--text-muted); text-align: start; cursor: pointer; transition: background-color var(--dur-fast) var(--ease-out), color var(--dur-fast) var(--ease-out); }
	.ri :global(svg) { flex: none; }
	.rt { display: flex; flex-direction: column; gap: 1px; min-width: 0; flex: 1; }
	.rt b { font: 600 14px/1.25 var(--font-ui); color: var(--text); }
	.rt em { font: var(--t-footnote); font-style: normal; color: var(--text-muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.ri.cur { background: var(--surface-2); color: var(--text); }
	.ri:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	.ri .dot { flex: none; width: 8px; height: 8px; border-radius: 50%; background: var(--text-muted); }
	@media (hover: hover) { .ri:not(.cur):hover { background: color-mix(in srgb, var(--text) 6%, transparent); color: var(--text); } }
	.pane { display: flex; flex-direction: column; gap: 16px; overflow: auto; overscroll-behavior: contain; min-width: 0; min-height: 0; padding: 2px 4px 8px 2px; scrollbar-width: thin; }
	.pane:focus { outline: none; }
	@media (max-width: 767px) {
		.two { grid-template-columns: minmax(0, 1fr); grid-template-rows: auto minmax(0, 1fr); gap: 12px; height: min(56dvh, 460px); }
		.rail { flex-direction: row; gap: 4px; overflow-x: auto; overflow-y: hidden; scrollbar-width: none; padding-bottom: 2px; }
		.ri { width: auto; flex: none; padding: 0 10px; gap: 6px; min-height: 40px; border-radius: calc(10px * var(--radius-scale, 1)); }
		.ri :global(svg), .rt em { display: none; }
		.ri .dot { width: 6px; height: 6px; }
	}
	.fs h3 { margin: 0; color: var(--text-muted); font: 600 13px/1.2 var(--font-ui); }
	.fg { display: grid; border: 1px solid var(--line); border-radius: var(--r-card); background: var(--surface-2); overflow: hidden; }
	.fo { display: flex; align-items: center; gap: 10px; min-height: 48px; padding: 0 14px; border: 0; border-top: 1px solid var(--line); background: none; color: var(--text); font: var(--t-callout); text-align: left; cursor: pointer; }
	.fo:first-child { border-top: 0; }
	.fo:focus-visible { outline: none; box-shadow: inset var(--focus-ring); }
	.fo .fl2 { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.fo b { color: var(--text-muted); font-weight: 500; font-variant-numeric: tabular-nums; }
	.fo .ck { display: grid; place-items: center; width: 18px; color: var(--accent-text, var(--text)); }
	.fo.on { font-weight: 600; }
	.fo.bad .fl2 { color: var(--fail-text); }
	.fbtn { min-height: 44px; padding: 0 18px; border: 1px solid var(--line); border-radius: var(--r-card); background: none; color: var(--text); font: 500 15px/1 var(--font-ui); cursor: pointer; }
	.fbtn:disabled { opacity: 0.45; cursor: default; }
	.fbtn.pri { flex: 1; border-color: transparent; background: var(--text); color: var(--bg); }
	.fbtn:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	@media (min-width: 641px) and (max-width: 1279px) {
		.dlbar .it.stk { min-width: 52px; }
	}
	@media (min-width: 1100px) and (max-width: 1279px) {
		.dlbar .it.stk { min-width: 48px; }
	}
	@media (max-width: 640px) {
		.dlbar { flex: 1 1 auto; }
		.row { display: none; }
		.pbar { display: flex; justify-content: flex-end; align-items: center; gap: 8px; padding: 4px 0; }
	}
	@media (prefers-reduced-motion: reduce) {
		.pbn { transition: none; }
		.it, .it .ic, .dlbar .it.stk .lb { transition: none; }
		.dlbar .it.busy .ic { animation: none; opacity: 0.55; }
		.dlbar .it:active:not(:disabled) { transform: none; }
	}
</style>
