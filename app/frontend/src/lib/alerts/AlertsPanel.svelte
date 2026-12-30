<script lang="ts">
	import { serverWords } from '#lib/core/i18n/server-words.ts';
	import { onMount, tick, untrack } from 'svelte';
	import Icon from '#lib/ui/Icon.svelte';
	import AlertSymbol from './AlertSymbol.svelte';
	import Sheet from '#lib/ui/Sheet.svelte';
	import Menu, { type MenuItem } from '#lib/ui/Menu.svelte';
	import { alertsPanel, toasts } from '../core/toasts.svelte.ts';
	import { alertFixes, alertItems, type PinnedAlert } from './attention-alerts.ts';
	import { sections } from '../core/settings.ts';
	import { settingsNow } from './settings-status.svelte.ts';
	import { session } from '../core/session.svelte.ts';
	import { to } from '../core/paths.ts';
	import { appLocale, t, tn } from '#lib/core/i18n/i18n.svelte.ts';

	let { before = [], after = [] }: { before?: PinnedAlert[]; after?: PinnedAlert[] } = $props();

	let phone = $state(false);
	let left = $state(272);
	let now = $state(Date.now());
	let box = $state<HTMLElement>();
	let wasOpen = false;

	const fixes = $derived(alertFixes(alertItems(settingsNow.answer, session.can('settings')), sections, before, after));

	onMount(() => {
		const mq = matchMedia('(max-width: 767px)');
		const set = () => (phone = mq.matches);
		set();
		mq.addEventListener('change', set);
		return () => mq.removeEventListener('change', set);
	});

	// untrack: alerts that arrive while open must keep their "new" ring.
	$effect(() => {
		if (alertsPanel.open) untrack(() => toasts.seeAll());
	});

	// Place the panel beside the side menu, then move focus in on open and back to the bell on close.
	$effect(() => {
		const open = alertsPanel.open && !phone;
		if (open && !wasOpen) {
			const menu = document.querySelector('.ui-sidebar');
			left = Math.round((menu?.getBoundingClientRect().right ?? 260) + 12);
			void tick().then(() => box?.focus());
		} else if (!open && wasOpen) {
			(document.querySelector('.alerts-bell') as HTMLElement | null)?.focus();
		}
		wasOpen = open;
	});

	$effect(() => {
		if (!alertsPanel.open) return;
		now = Date.now();
		const t = setInterval(() => (now = Date.now()), 30_000);
		return () => clearInterval(t);
	});

	function close() {
		alertsPanel.open = false;
	}
	function outside(e: PointerEvent) {
		const el = e.target as Element;
		if (box && !box.contains(el) && !el.closest('[data-alerts-open], [role="menu"]')) close();
	}
	function key(e: KeyboardEvent) {
		if (e.key !== 'Escape' || !alertsPanel.open || phone) return;
		e.stopPropagation();
		close();
	}
	// AH7: a timeline of clock times, grouped by day.
	function clock(at: number) {
		const d = new Date(at);
		// A phone drops AM/PM (the rows are already in day order), as the design does, to leave the title room.
		if (phone) return d.toLocaleTimeString(appLocale(), { hour: 'numeric', minute: '2-digit' }).replace(/\s?[AaPp]\.?[Mm]\.?$/, '');
		return d.toLocaleTimeString(appLocale(), { hour: 'numeric', minute: '2-digit' });
	}
	function dayLabel(at: number) {
		const d = new Date(at).setHours(0, 0, 0, 0);
		const today = new Date(now).setHours(0, 0, 0, 0);
		if (d === today) return t('alerts.panel.today');
		if (d === today - 86400000) return t('alerts.panel.yesterday');
		return new Date(at).toLocaleDateString(appLocale(), { month: 'short', day: 'numeric' });
	}
	const days = $derived.by(() => {
		const out: { label: string; rows: typeof toasts.past }[] = [];
		for (const p of toasts.past) {
			const label = dayLabel(p.at);
			const last = out[out.length - 1];
			if (last && last.label === label) last.rows.push(p);
			else out.push({ label, rows: [p] });
		}
		return out;
	});

	// The one summary row: how many need attention and what kind. Tap it to list them.
	let listOpen = $state(false);
	const tally = $derived.by(() => {
		const n = (tone: string) => fixes.filter((f) => f.tone === tone).length;
		return [n('fail') ? tn('alerts.panel.failing', n('fail')) : '', n('warn') ? tn('alerts.panel.warnings', n('warn')) : '', n('info') ? tn('alerts.panel.notes', n('info')) : ''].filter(Boolean).join(', ');
	});
	const worst = $derived<'fail' | 'warn' | 'info'>(fixes.some((f) => f.tone === 'fail') ? 'fail' : fixes.some((f) => f.tone === 'warn') ? 'warn' : 'info');

	// Near-identical pinned rows (the same text for different folders) fold into one row that opens.
	const generic = (s: string) => s.replace(/(^|\s)\/\S+/g, '$1\u2026');
	type Entry = { one: PinnedAlert } | { key: string; title: string; tone: PinnedAlert['tone']; items: PinnedAlert[] };
	const entries = $derived.by<Entry[]>(() => {
		const by = new Map<string, PinnedAlert[]>();
		for (const f of fixes) {
			const g = generic(f.title);
			if (g === f.title) continue;
			const k = `${g}|${f.href}`;
			by.set(k, [...(by.get(k) ?? []), f]);
		}
		const out: Entry[] = [];
		const done = new Set<string>();
		for (const f of fixes) {
			const k = `${generic(f.title)}|${f.href}`;
			const g = by.get(k);
			if (!g || g.length < 2) out.push({ one: f });
			else if (!done.has(k)) {
				done.add(k);
				const text = generic(f.title).replace(/^\u2026\s*/, '');
				out.push({ key: k, title: text.charAt(0).toUpperCase() + text.slice(1), tone: g.some((x) => x.tone === 'fail') ? 'fail' : 'warn', items: g });
			}
		}
		return out;
	});
	let openGroups = $state<Record<string, boolean>>({});

	const live = (p: { action?: unknown; until?: number }) => !!p.action && (!p.until || now <= p.until);

	// A pinned fix that runs in place (Clear now): one try at a time.
	let running = $state('');
	async function runPin(f: PinnedAlert) {
		if (!f.run || running) return;
		running = f.key;
		try {
			await f.run.go();
		} finally {
			running = '';
		}
	}
</script>

<svelte:window onpointerdown={alertsPanel.open && !phone ? outside : undefined} onkeydown={key} />

{#snippet ellipsis(items: MenuItem[], label: string)}
	<span class="mo">
		{#if items.length}
			<Menu {label} {items} width={200} align="end" panelClass="alerts-menu">
				{#snippet trigger()}<Icon name="more" size={16} stroke={2.6} />{/snippet}
			</Menu>
		{/if}
	</span>
{/snippet}

{#snippet pinRow(f: PinnedAlert, sub: boolean)}
	{@const open = { label: t('alerts.panel.openPage', { page: f.label }), icon: 'arrow' as const, href: to(f.href), onselect: () => (alertsPanel.open = false) }}
	<li class="tr pr" class:sub>
		<AlertSymbol tone={f.tone} size={sub ? 14 : 16} />
		<span class="tx">
			<span class="t" class:mono={sub} title={serverWords(f.title)}>{sub ? (f.title.match(/\/\S+/)?.[0] ?? serverWords(f.title)) : serverWords(f.title)}</span>
			{#if f.body && !sub}<span class="b" title={serverWords(f.body)}>{serverWords(f.body)}</span>{/if}
		</span>
		{#if f.run}
			<button type="button" class="ab" disabled={running === f.key} aria-busy={running === f.key} onclick={() => runPin(f)} data-testid="pin-run">{f.run.label}</button>
		{:else}
			<a class="ab" href={to(f.href)} onclick={() => (alertsPanel.open = false)}>{f.label}</a>
		{/if}
		{@render ellipsis(f.run?.beside ? [open] : [], t('alerts.panel.more', { text: serverWords(f.title) }))}
	</li>
{/snippet}

{#snippet rows()}
	{#if fixes.length}
		<button type="button" class="summary" aria-expanded={listOpen} aria-controls="alerts-attention" onclick={() => (listOpen = !listOpen)} data-testid="alerts-summary">
			<AlertSymbol tone={worst} size={18} />
			<b>{tn('alerts.dot.count', fixes.length)}</b>
			<span class="sp"></span>
			<span class="pl">{tally}</span>
			<span class="chev" class:open={listOpen}><Icon name="chevronRight" size={12} stroke={2.4} /></span>
		</button>
		{#if listOpen}
			<ul class="grp" id="alerts-attention">
				{#each entries as e ('one' in e ? e.one.key : e.key)}
					{#if 'one' in e}
						{@render pinRow(e.one, false)}
					{:else}
						<li class="tr pr">
							<AlertSymbol tone={e.tone} size={16} />
							<span class="tx">
								<span class="t" title={e.title}>{e.title}</span>
								<span class="b">{t('alerts.panel.similar', { n: e.items.length })}</span>
							</span>
							<button type="button" class="ab" aria-expanded={!!openGroups[e.key]} onclick={() => (openGroups[e.key] = !openGroups[e.key])} data-testid="alerts-group">{t(openGroups[e.key] ? 'alerts.panel.hide' : 'alerts.panel.show')}</button>
							<span class="mo"></span>
						</li>
						{#if openGroups[e.key]}
							{#each e.items as f (f.key)}{@render pinRow(f, true)}{/each}
						{/if}
					{/if}
				{/each}
			</ul>
		{/if}
	{/if}
	{#if toasts.past.length}
		<ul class="tlist">
			{#each days as d (d.label + d.rows[0].id)}
				<li class="lb">{d.label}</li>
				{#each d.rows as p (p.id)}
					<!-- One pattern for every row: time | symbol | text column | the one action | ⋯ with the rest. -->
					<li class="tr" class:fresh={p.fresh}>
						<time datetime={new Date(p.at).toISOString()}>{clock(p.at)}</time>
						<AlertSymbol tone={p.tone} size={14} />
						<span class="tx">
							<span class="t" title={p.text}>{p.text}</span>
							{#if p.body}<span class="b" title={p.body}>{p.body}</span>{/if}
						</span>
						{#if live(p)}
							<button type="button" class="ab" onclick={() => toasts.runPast(p.id)}>{p.action?.label}</button>
						{:else if p.href}
							<a class="ab" href={to(p.href)} data-testid="alert-open" onclick={() => (alertsPanel.open = false)}>{t('frame.feeds.open')}</a>
						{/if}
						{@render ellipsis(
							[...(live(p) && p.href ? [{ label: t('frame.feeds.open'), icon: 'arrow' as const, href: to(p.href), onselect: () => (alertsPanel.open = false) }] : []), { label: t('alerts.panel.dismiss'), icon: 'x' as const, destructive: true, onselect: () => toasts.forget(p.id) }],
							t('alerts.panel.more', { text: p.text })
						)}
					</li>
				{/each}
			{/each}
		</ul>
	{:else if !fixes.length}
		<p class="empty">{t('alerts.panel.empty')}</p>
	{/if}
{/snippet}

{#if phone}
	<Sheet bind:open={alertsPanel.open} title={t('alerts.panel.title')} size="sm">
		<div class="sheet-body">
			{#if alertsPanel.open && toasts.past.length}<div class="tools"><button type="button" class="clear" onclick={() => toasts.clearAll()}>{t('alerts.panel.clearAll')}</button></div>{/if}
			<!-- Rows only while open, so a closed sheet adds no second copy of each alert's text. -->
			{#if alertsPanel.open}{@render rows()}{/if}
		</div>
	</Sheet>
{:else if alertsPanel.open}
	<div class="panel" role="dialog" aria-label={t('alerts.panel.title')} tabindex="-1" style:left="{left}px" bind:this={box}>
		<div class="head">
			<strong>{t('alerts.panel.title')}</strong>
			{#if toasts.past.length}<button type="button" class="clear" onclick={() => toasts.clearAll()}>{t('alerts.panel.clearAll')}</button>{/if}
		</div>
		<!-- One scroll area for Needs attention and Recent: many pinned rows would otherwise push the panel past its height and be cut off. -->
		<div class="scroll">{@render rows()}</div>
	</div>
{/if}

<style>
	.panel:focus { outline: none; }
	.panel {
		position: fixed;
		z-index: 91;
		bottom: calc(12px + env(safe-area-inset-bottom, 0px));
		width: min(460px, calc(100vw - 32px));
		/* vh first: a browser that does not know dvh drops only the line below, so the
		   cap still holds there. Without a cap the panel grows past the window and the
		   last pinned rows are cut off at the bottom of the screen, out of reach. */
		max-height: min(560px, calc(100vh - 32px));
		max-height: min(560px, calc(100dvh - 32px));
		display: flex;
		flex-direction: column;
		padding: 6px;
		border-radius: calc(18px * var(--radius-scale, 1));
		color: var(--text);
		background: color-mix(in srgb, var(--surface-1) 88%, transparent);
		-webkit-backdrop-filter: blur(40px) saturate(180%);
		backdrop-filter: blur(40px) saturate(180%);
		box-shadow: var(--shadow-modal), inset 0 0 0 0.5px var(--line);
		animation: rise var(--dur, 0.3s) var(--ease-spring, cubic-bezier(0.32, 1.28, 0.5, 1)) both;
	}
	@keyframes rise { from { opacity: 0; transform: translateY(8px) scale(0.98); } }
	@media (prefers-reduced-motion: reduce) { .panel { animation: none; } }
	.head { display: flex; align-items: center; justify-content: space-between; padding: 6px 8px 10px; font: var(--t-callout); font-weight: 600; }
	.clear { font: var(--t-footnote); font-weight: 600; color: var(--text-muted); padding: 4px 8px; border-radius: var(--r-btn); }
	.clear:hover { color: var(--text); background: var(--surface-2); }
	.scroll { flex: 1 1 auto; min-height: 0; overflow-y: auto; overscroll-behavior: contain; padding: 0 2px; }
	.sp { flex: 1; }
	ul { margin: 0; padding: 0; list-style: none; }
	/* AH7: one summary row, then a plain timeline. */
	.summary { flex: none; width: calc(100% - 8px); display: flex; align-items: center; gap: 10px; margin: 2px 4px 6px; padding: 0 12px; height: 44px; border-radius: 12px; background: color-mix(in srgb, var(--text) 5%, transparent); font: var(--t-subhead); text-align: start; color: var(--text); }
	.summary:hover { background: color-mix(in srgb, var(--text) 8%, transparent); }
	.summary:focus-visible, .ab:focus-visible, .clear:focus-visible, .mo :global(.trigger:focus-visible) { outline: none; box-shadow: var(--focus-ring); }
	.summary b { font-weight: 600; }
	.pl { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font: var(--t-footnote); color: var(--text-muted); }
	.summary b { white-space: nowrap; }
	.chev { display: grid; color: var(--text-muted); transition: transform var(--dur-fast, 0.15s) var(--ease-out, ease); }
	.chev.open { transform: rotate(90deg); }
	.grp { flex: none; margin: 0 4px 6px; padding: 2px 0 4px; border-radius: 12px; background: color-mix(in srgb, var(--text) 3.5%, transparent); }
	.grp .tr { border-top: 0; }
	.tr.sub { padding-inline-start: 34px; }
	.mono { font-family: ui-monospace, Consolas, monospace; font-weight: 400; color: var(--text-muted); font-size: 12px; }
	.tlist { display: flex; flex-direction: column; padding: 0 2px; }
	.lb { padding: 12px 10px 4px; font: var(--t-footnote); font-size: 11px; font-weight: 600; letter-spacing: 0.02em; color: var(--text-muted); }
	.tr { flex: none; display: flex; align-items: center; gap: 10px; min-height: 42px; padding-block: 7px; padding-inline: 10px 4px; border-top: 1px solid color-mix(in srgb, var(--text) 5%, transparent); border-radius: 0; }
	.lb + .tr { border-top: 0; }
	.tr:hover { background: color-mix(in srgb, var(--text) 4%, transparent); }
	.tr.pr { gap: 10px; }
	time { flex: none; width: 52px; text-align: start; font: var(--t-footnote); color: var(--text-muted); font-variant-numeric: tabular-nums; white-space: nowrap; }
	.tx { flex: 1; min-width: 0; display: flex; flex-direction: column; }
	.t { font: var(--t-subhead); font-weight: 550; overflow-wrap: anywhere; }
	.fresh .t::before { content: ''; display: inline-block; width: 6px; height: 6px; margin-inline-end: 6px; border-radius: 50%; background: var(--info, #0071e3); vertical-align: middle; }
	.b { font: var(--t-footnote); color: var(--text-muted); overflow-wrap: anywhere; }
	.tr :global(.ui-alert-sym) { flex: none; --sym: var(--info); }
	.tr :global(.ui-alert-sym.ok), .summary :global(.ui-alert-sym.ok) { --sym: var(--ok); }
	.tr :global(.ui-alert-sym.fail), .summary :global(.ui-alert-sym.fail) { --sym: var(--fail); }
	.tr :global(.ui-alert-sym.warn), .summary :global(.ui-alert-sym.warn) { --sym: var(--wait); }
	.summary :global(.ui-alert-sym) { --sym: var(--info); }
	.ab { flex: none; display: inline-flex; align-items: center; height: 26px; padding: 0 10px; border-radius: 8px; font: var(--t-footnote); font-weight: 600; white-space: nowrap; color: var(--text); text-decoration: none; background: color-mix(in srgb, var(--text) 7%, transparent); box-shadow: inset 0 0 0 0.5px var(--line); }
	.ab:hover { background: color-mix(in srgb, var(--text) 12%, transparent); }
	.ab:disabled { opacity: 0.6; cursor: default; }
	/* The ⋯ keeps its slot so buttons line up; it shows on hover, focus or an open menu (always on touch). */
	.mo { flex: none; width: 24px; height: 24px; display: grid; place-items: center; }
	.mo :global(.ui-pop) { display: grid; }
	.mo :global(.trigger) { width: 24px; height: 24px; opacity: 0; transition: opacity var(--dur-fast, 0.15s) var(--ease-out, ease); }
	.tr:hover .mo :global(.trigger), .tr:focus-within .mo :global(.trigger), .mo :global(.trigger[aria-expanded='true']) { opacity: 1; }
	@media (pointer: coarse) { .mo :global(.trigger) { opacity: 1; } }
	.empty { margin: 2px; padding: 14px 12px; border-radius: var(--r-panel); background: var(--surface-2); box-shadow: inset 0 0 0 0.5px var(--line); text-align: center; color: var(--text-muted); font: var(--t-subhead); }
	/* The menu lives at the page's top level; it must sit above this panel (91). */
	:global(div.panel.alerts-menu) { z-index: 95; }
	.sheet-body { display: flex; flex-direction: column; gap: 4px; }
	.sheet-body .tools { display: flex; justify-content: flex-end; }
	.sheet-body .tr { min-height: 48px; }
	.sheet-body .ab { height: 30px; }
	.sheet-body .mo, .sheet-body .mo :global(.trigger) { width: 28px; height: 28px; }
	.sheet-body time { width: 38px; }
</style>
