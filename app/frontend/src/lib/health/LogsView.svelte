<script lang="ts">
	// The Status page's Logs tab: what gets written, and the lines to read or download.
	import { appLocale, t } from '#lib/core/i18n/i18n.svelte.ts';
	import { SkSettings } from '#lib/ui/sk/index.ts';
	import Field from '#lib/ui/Field.svelte';
	import '#lib/ui/plate.css';
	import '#lib/ui/sections.css';
	import SegmentedControl from '#lib/ui/SegmentedControl.svelte';
	import Button from '#lib/ui/Button.svelte';
	import Menu, { type MenuItem } from '#lib/ui/Menu.svelte';
	import Popover from '#lib/ui/Popover.svelte';
	import LoadError from '#lib/ui/LoadError.svelte';
	import { emptyFilter, levelTone, levelWord, logQuery, pageWords, type LogFilter, type LogLevel, type LogPage } from './logs.ts';
	import { onMount, untrack } from 'svelte';
	import { to } from '#lib/core/paths.ts';
	import { api } from '#lib/core/api.ts';
	import { plainMessage as message } from '#lib/core/settings.ts';
	import { dateTime } from '#lib/core/format.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import { session } from '#lib/core/session.svelte.ts';

	const PAGE = 30;
	let filter = $state<LogFilter>(emptyFilter(PAGE));
	let result = $state<LogPage | null>(null);
	let error = $state('');
	let busy = $state(false);
	// The filter the shown lines answer; a quick second change (Level right after Show) must not let an older answer land on top of a newer one.
	let shown = $state('');
	let seq = 0;

	let flying = false;
	function load() {
		return fetchLines(false);
	}
	// quiet is a timed refresh: it must not flash the busy state or lock the paging buttons.
	async function fetchLines(quiet: boolean) {
		const mine = ++seq;
		const q = logQuery(filter);
		if (!quiet) busy = true;
		flying = true;
		try {
			// A timed refresh asks the server itself; the shared client would answer a 1 second rate from its kept copy.
			const page = quiet ? await api.alone<LogPage>('/logs?' + q, new AbortController().signal) : await api.get<LogPage>('/logs?' + q);
			if (mine !== seq) return;
			result = page;
			shown = q;
			error = '';
		} catch (e) {
			if (mine === seq) error = message(e);
		} finally {
			if (mine === seq) { busy = false; flying = false; }
		}
	}

	function apply(e?: SubmitEvent) {
		e?.preventDefault();
		filter.offset = 0;
		void load();
	}

	function clear() {
		filter = emptyFilter(PAGE);
		void load();
	}

	function move(by: number) {
		filter.offset = Math.max(0, filter.offset + by);
		void load();
	}

	// What gets written to the log (not what the viewer shows): error, warn, info or verbose.
	let writeLevel = $state('info');
	let saved = 'info';
	let levelBusy = $state(false);
	const isOwner = $derived(session.s.role === 'owner');

	async function loadLevel() {
		try {
			writeLevel = saved = (await api.get<{ log_level?: string }>('/settings/ui')).log_level ?? 'info';
		} catch {
			/* the select keeps Info; the lines below still load */
		}
	}

	async function saveLevel(value: string) {
		const was = saved;
		levelBusy = true;
		try {
			writeLevel = saved = (await api.put<{ log_level: string }>('/settings/ui', { log_level: value })).log_level;
			toasts.push(t('settings.logs.saved'), 'ok');
		} catch (e) {
			writeLevel = was;
			toasts.push(t('settings.thisApp.couldntSave'), 'fail', { body: message(e) });
		} finally {
			levelBusy = false;
		}
	}

	// The lines list: filters that need no new request (level chips, area, repeats) work on the page already loaded.
	type Row = { i: number; at: string; level: LogLevel; text: string; area: string; n: number; times: string[] };
	const LEVELS: LogLevel[] = ['error', 'warning', 'info'];
	const abbr: Record<LogLevel, string> = { error: 'ERR', warning: 'WRN', info: 'INF' };
	let on = $state<Record<LogLevel, boolean>>({ error: true, warning: true, info: true });
	let area = $state('');
	let repeats = $state(false);
	let opened = $state<Record<string, boolean>>({});
	let wrap = $state(typeof localStorage !== 'undefined' && localStorage.getItem('holyarrs.logs.wrap') === '1');
	function toggleWrap() {
		wrap = !wrap;
		try { localStorage.setItem('holyarrs.logs.wrap', wrap ? '1' : '0'); } catch { /* not saved; the choice still works for now */ }
	}
	let copied = $state('');
	let timer: ReturnType<typeof setTimeout> | undefined;

	// Auto-refresh: re-reads the newest page on a timer. It waits while the tab is hidden, while an older page is open or a line is expanded, and while a request is still out.
	const RATES = [0, 1, 5, 10, 30];
	const RATE_KEY = 'holyarrs.logs.refresh';
	const RATE_DEFAULT = 5;
	function readRate(): number {
		try {
			const v = localStorage.getItem(RATE_KEY);
			if (v !== null && RATES.includes(Number(v))) return Number(v);
		} catch { /* no saved choice */ }
		return RATE_DEFAULT;
	}
	let rate = $state(readRate());
	function setRate(n: number) {
		rate = n;
		try { localStorage.setItem(RATE_KEY, String(n)); } catch { /* not saved; the choice still works for now */ }
	}
	const rateWord = (n: number) => (n === 0 ? t('settings.logs.refreshOff') : n === 1 ? t('settings.logs.refreshSec1') : t('settings.logs.refreshSecN', { n }));
	const rateItems = $derived<MenuItem[]>([
		{ kind: 'heading', label: t('settings.logs.refreshEvery') },
		...RATES.map((n) => ({ label: rateWord(n), checked: rate === n, onselect: () => setRate(n) }))
	]);
	$effect(() => {
		const n = rate;
		if (!n) return;
		const tick = () => {
			if (document.hidden || busy || flying || filter.offset !== 0 || Object.values(opened).some(Boolean)) return;
			void fetchLines(true);
		};
		const id = setInterval(tick, n * 1000);
		const seen = () => { if (!document.hidden) tick(); };
		document.addEventListener('visibilitychange', seen);
		return () => {
			clearInterval(id);
			document.removeEventListener('visibilitychange', seen);
		};
	});

	// Every line gets one area tag: the module prefix ("accounts: theme save failed"), a plugin line, or a downloader or indexer by name; anything else is "app".
	const AREA_RULES: [string, RegExp][] = [
		['plugins', /^plugins?\b/],
		['accounts', /^(accounts?|auth)\b/],
		['mediaservers', /^(media ?servers?|plex|jellyfin|emby)\b/],
		['downloaders', /\b(downloaders?|queue|dlsync|qbittorrent|sabnzbd|nzbget|transmission|deluge|rtorrent|stranded|slots left|remove rejected)\b/],
		['indexers', /\b(indexers?|torznab|newznab|prowlarr|jackett|feed failed|site cards?)\b/],
		['downloads', /^(downloads?|search after a failed download|queue grab)\b/],
		['sources', /^sources?\b/],
		['importer', /^(import(er)?|rename|renames|moves|watched folder|old-app api import)\b/],
		['library', /^(library|storage groups?|parts|own traits|clean-up rules)\b/],
		['metadata', /^(metadata|metaslow|artwork|look up|key lookup)\b/],
		['trailers', /^trailers?\b/],
		['subtitles', /^subtitles?\b/],
		['updates', /^updates?\b/],
		['backups', /^backups?\b/],
		['health', /^health\b/],
		['alerts', /^alerts?\b/],
		['requests', /^requests?\b/],
		['discover', /^(discover|explore)\b/],
		['music', /^music\b/],
		['migrate', /^migrate\b/],
		['api', /^(api|arrapi|old-app api)\b/],
		['store', /^(store|database)\b/],
		['startup', /^(holyarrs|config file|setup|safe mode|supervisor|process|secrets|network|proxy|outside)\b/],
		['jobs', /^jobs?\b/]
	];
	function areaOf(text: string): string {
		const head = (/^([^:]{1,48}):\s/.exec(text)?.[1] ?? text.slice(0, 48)).toLowerCase();
		for (const [name, re] of AREA_RULES) if (re.test(head)) return name;
		for (const [name, re] of AREA_RULES) if (name !== 'plugins' && re.test(head.replace(/^[a-z0-9]+ /, ''))) return name;
		return 'app';
	}
	// The prefix is dropped from the message only when it is the tag word itself.
	function bodyOf(r: { text: string; area: string }): string {
		const m = /^([a-z][a-z0-9_-]*):\s+/i.exec(r.text);
		return m && m[1].toLowerCase() === r.area ? r.text.slice(m[0].length) : r.text;
	}
	const AREA_COLORS = ['#8b8bf5', '#7bc47f', '#e08a5b', '#b48bd0', '#4fb3c4', '#c79b4a', '#d977a8', '#8fb1d6'];
	function areaColor(a: string): string {
		let h = 0;
		for (const c of a) h = (h * 31 + c.charCodeAt(0)) >>> 0;
		return AREA_COLORS[h % AREA_COLORS.length];
	}
	let h12 = $state(
		(() => {
			try { const v = localStorage.getItem('holyarrs.logs.h12'); if (v === '1' || v === '0') return v === '1'; } catch { /* no saved choice */ }
			try { return new Intl.DateTimeFormat(undefined, { hour: 'numeric' }).resolvedOptions().hourCycle?.startsWith('h12') ?? false; } catch { return false; }
		})()
	);
	function setH12(v: boolean) {
		h12 = v;
		try { localStorage.setItem('holyarrs.logs.h12', v ? '1' : '0'); } catch { /* not saved; the choice still works for now */ }
	}
	const stampFmt = $derived(new Intl.DateTimeFormat(appLocale(), { year: 'numeric', month: 'short', day: 'numeric', hour: h12 ? 'numeric' : '2-digit', minute: '2-digit', second: '2-digit', hourCycle: h12 ? 'h12' : 'h23', timeZoneName: 'short' }));
	function clock(at: string): string {
		const d = new Date(at);
		return Number.isNaN(d.getTime()) ? '' : stampFmt.format(d).replace(/(\d{4}),/, '$1');
	}

	// Column widths (px) for Time, Level and Area; Message takes the rest. Each fits its widest content unless dragged; a dragged width is kept in this browser, and a double-click on its handle fits it again.
	type Col = 't' | 'l' | 'a';
	const COL_DEF: Record<Col, number> = { t: 212, l: 56, a: 110 };
	const COL_MIN: Record<Col, number> = { t: 120, l: 52, a: 80 };
	const COL_KEY = 'holyarrs.logs.cols.manual';
	const clampCol = (c: Col, v: number) => Math.min(600, Math.max(COL_MIN[c], Math.round(v)));
	let manual = $state<Partial<Record<Col, number>>>(
		(() => {
			const c: Partial<Record<Col, number>> = {};
			try {
				const v = JSON.parse(localStorage.getItem(COL_KEY) ?? '{}');
				for (const k of ['t', 'l', 'a'] as Col[]) if (typeof v?.[k] === 'number' && Number.isFinite(v[k])) c[k] = clampCol(k, v[k]);
			} catch { /* no saved widths */ }
			return c;
		})()
	);
	let auto = $state<Record<Col, number>>({ ...COL_DEF });
	const cols = $derived<Record<Col, number>>({ t: manual.t ?? auto.t, l: manual.l ?? auto.l, a: manual.a ?? auto.a });
	function saveCols() {
		try { localStorage.setItem(COL_KEY, JSON.stringify(manual)); } catch { /* not saved; the widths still work for now */ }
	}
	const colName: Record<Col, () => string> = { t: () => t('settings.logs.colTime'), l: () => t('settings.logs.colLevel'), a: () => t('settings.logs.colArea') };
	let drag: { c: Col; x: number; w: number; dir: number } | null = null;
	function dragStart(e: PointerEvent, c: Col) {
		if (e.button !== 0) return;
		const el = e.currentTarget as HTMLElement;
		el.setPointerCapture(e.pointerId);
		drag = { c, x: e.clientX, w: cols[c], dir: getComputedStyle(el).direction === 'rtl' ? -1 : 1 };
		e.preventDefault();
	}
	function dragMove(e: PointerEvent) {
		if (drag) manual[drag.c] = clampCol(drag.c, drag.w + (e.clientX - drag.x) * drag.dir);
	}
	function dragEnd(e: PointerEvent) {
		if (!drag) return;
		drag = null;
		(e.currentTarget as HTMLElement).releasePointerCapture?.(e.pointerId);
		saveCols();
	}
	function colKey(e: KeyboardEvent, c: Col) {
		const dir = getComputedStyle(e.currentTarget as HTMLElement).direction === 'rtl' ? -1 : 1;
		const by = e.key === 'ArrowRight' ? 8 * dir : e.key === 'ArrowLeft' ? -8 * dir : 0;
		if (!by) return;
		e.preventDefault();
		manual[c] = clampCol(c, cols[c] + by);
		saveCols();
	}
	function colReset(c: Col) {
		delete manual[c];
		saveCols();
	}
	// Auto-fit (the drag floors do not apply: content plus one pixel is the width): the widest of the header label and every cell's own text, plus one pixel for rounding.
	let mn: HTMLElement | undefined = $state();
	function textW(el: Element | null): number {
		if (!el) return 0;
		const r = document.createRange();
		r.selectNodeContents(el);
		return r.getBoundingClientRect().width;
	}
	function measure() {
		if (!mn) return;
		const w: Record<Col, number> = { t: 0, l: 0, a: 0 };
		const head = mn.querySelector('.hd');
		for (const c of ['t', 'l', 'a'] as Col[]) {
			const h = head?.querySelector(`.hc-${c}`);
			if (h?.firstChild) {
				const r = document.createRange();
				r.selectNode(h.firstChild);
				w[c] = r.getBoundingClientRect().width;
			}
		}
		for (const row of mn.querySelectorAll('.rw')) {
			w.t = Math.max(w.t, textW(row.querySelector('time')));
			w.l = Math.max(w.l, textW(row.querySelector('.lt3')));
			const a = row.querySelector<HTMLElement>('.ar');
			if (a) w.a = Math.max(w.a, a.scrollWidth);
		}
		for (const c of ['t', 'l', 'a'] as Col[]) {
			const v = Math.ceil(w[c]) + 1;
			if (w[c] > 0 && untrack(() => auto[c]) !== v) auto[c] = v;
		}
	}

	const all = $derived<Row[]>((result?.lines ?? []).map((l, i) => ({ i: filter.offset + i, at: l.at, level: l.level, text: l.text, area: areaOf(l.text), n: 1, times: [] })));
	const areas = $derived([...new Set(all.map((r) => r.area).filter(Boolean))].sort());
	const areaN = $derived(all.reduce((c, r) => ({ ...c, [r.area]: (c[r.area] ?? 0) + 1 }), {} as Record<string, number>));
	const counts = $derived(
		LEVELS.reduce((c, l) => ({ ...c, [l]: all.filter((r) => (!area || r.area === area) && r.level === l).length }), {} as Record<LogLevel, number>)
	);
	const rows = $derived.by(() => {
		const f = all.filter((r) => on[r.level] && (!area || r.area === area));
		if (!repeats) return f;
		const by = new Map<string, Row>();
		for (const r of f) {
			const k = r.level + '|' + r.text;
			const g = by.get(k);
			if (g) { g.n++; g.times.push(clock(r.at)); } else by.set(k, { ...r, times: [clock(r.at)] });
		}
		return [...by.values()];
	});
	function onSearch() {
		clearTimeout(timer);
		timer = setTimeout(() => apply(), 300);
	}
	function toggle(l: LogLevel) {
		on[l] = !on[l];
	}
	// Phone: error and warning pills show only when they have lines; every other level pill lives in the ⋯ menu.
	const hasPills = $derived(counts.error > 0 || counts.warning > 0);
	const menuLevels = $derived(LEVELS.filter((l) => l === 'info' || counts[l] === 0));
	const h12Default = (() => {
		try { return new Intl.DateTimeFormat(undefined, { hour: 'numeric' }).resolvedOptions().hourCycle?.startsWith('h12') ?? false; } catch { return false; }
	})();
	const changed = $derived(repeats || wrap || h12 !== h12Default || rate !== RATE_DEFAULT || !(on.error && on.warning && on.info));
	let moreOpen = $state(false);
	let phone = $state(false);
	$effect(() => {
		const m = matchMedia('(max-width: 600px)');
		phone = m.matches;
		const f = () => (phone = m.matches);
		m.addEventListener('change', f);
		return () => m.removeEventListener('change', f);
	});
	function reset() {
		on = { error: true, warning: true, info: true };
		area = '';
		clear();
	}
	async function copy(r: Row) {
		const full = `${r.at} ${r.level.toUpperCase()} ${r.text}`;
		try {
			await navigator.clipboard.writeText(full);
			copied = String(r.i);
			setTimeout(() => (copied = ''), 1300);
		} catch {
			/* no clipboard here; the text stays selectable */
		}
	}

	let tb: HTMLElement | undefined = $state();
	function fit() {
		if (!tb) return;
		if (matchMedia('(max-width: 600px)').matches) { tb.dataset.c = '0'; return; }
		for (const c of ['0', '1', '2', '3', '4', '5']) {
			tb.dataset.c = c;
			if (matchMedia('(max-width: 600px)').matches || tb.scrollWidth <= tb.clientWidth + 1) return;
		}
	}
	$effect(() => {
		if (!tb) return;
		void counts; void h12;
		fit();
		const ro = new ResizeObserver(fit);
		ro.observe(tb);
		return () => ro.disconnect();
	});

	$effect(() => {
		if (!mn) return;
		void rows; void h12; void wrap; void colName.t(); void colName.l(); void colName.a();
		measure();
		const again = () => measure();
		void document.fonts?.ready.then(again);
		document.fonts?.addEventListener?.('loadingdone', again);
		return () => document.fonts?.removeEventListener?.('loadingdone', again);
	});

	onMount(() => {
		filter.q = new URLSearchParams(location.search).get('q') ?? '';
		void loadLevel();
		void load();
	});
</script>

<div class="settings-content logs-view" data-testid="status-logs">

<section class="sx-sec wl" aria-labelledby="lg-write-t">
	<div class="sx-h"><h2 id="lg-write-t">{t('settings.logs.writeTitle')}</h2></div>
	<div class="sx-card">
		<div class="sx-row wrap">
			<div class="sx-tx"><b id="lg-write-l">{t('settings.logs.writeLevel')}</b>{#if !isOwner}<small>{t('settings.logs.ownerOnly')}</small>{/if}</div>
			<div class="sx-ac">
				<SegmentedControl
					size="sm"
					label={t('settings.logs.writeLevel')}
					bind:value={writeLevel}
					options={[
						{ value: 'error', label: t('settings.logs.lvError'), disabled: levelBusy || !isOwner },
						{ value: 'warn', label: t('settings.logs.lvWarn'), disabled: levelBusy || !isOwner },
						{ value: 'info', label: t('settings.logs.lvInfo'), disabled: levelBusy || !isOwner },
						{ value: 'verbose', label: t('settings.logs.lvVerbose'), disabled: levelBusy || !isOwner }
					]}
					testid="log-level"
					onchange={(v) => saveLevel(v)}
				/>
			</div>
		</div>
	</div>
</section>

{#snippet liveFace()}
	<i class="lv" class:off={!rate}></i><span class="lw">{#if rate}<span class="w">{t('settings.logs.live')} </span>{t('settings.logs.refreshShort', { n: rate })}{:else}{t('settings.logs.refreshOff')}{/if}</span>
	<svg class="cv" width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M6 9l6 6 6-6" /></svg>
{/snippet}

{#snippet extras()}
	<div class="grp" role="group" aria-label={t('settings.logs.view')}>
		<button type="button" class="gb" aria-pressed={repeats} aria-label={t('settings.logs.repeats')} title={t('settings.logs.repeats')} onclick={() => (repeats = !repeats)}><svg class="ic" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M17 2l4 4-4 4" /><path d="M3 11V9a3 3 0 0 1 3-3h15" /><path d="M7 22l-4-4 4-4" /><path d="M21 13v2a3 3 0 0 1-3 3H3" /></svg><span class="lb">{t('settings.logs.repeats')}</span></button>
		<button type="button" class="gb" aria-pressed={wrap} aria-label={t('settings.logs.wrap')} title={t('settings.logs.wrap')} onclick={toggleWrap}><svg class="ic" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M3 6h18" /><path d="M3 12h15a3 3 0 0 1 0 6h-4" /><path d="M16 15l-2 3 2 3" /><path d="M3 18h7" /></svg><span class="lb">{t('settings.logs.wrap')}</span></button>
		<i class="dv" aria-hidden="true"></i>
		<span class="rf"><Menu label={t('settings.logs.refreshNow', { rate: rateWord(rate) })} items={rateItems} width={200} align="end" trigger={liveFace} /></span>
	</div>
	<SegmentedControl size="sm" label={t('settings.logs.timeFormat')} value={h12 ? '12h' : '24h'} options={[{ value: '12h', label: '12h' }, { value: '24h', label: '24h' }]} onchange={(v) => setH12(v === '12h')} />
	<Button size="sm" class="tg one" type="button" aria-label={t('settings.logs.timeFormat')} title={t('settings.logs.timeFormat')} onclick={() => setH12(!h12)}>{h12 ? '12h' : '24h'}</Button>
{/snippet}

<section class="sx-sec lg" aria-labelledby="lg-lines-t" data-testid="log-lines" aria-busy={busy} data-query={shown}>
	<div class="sx-h"><h2 id="lg-lines-t">{t('settings.logs.lines')}</h2><span class="hr">{#if result}<span class="sx-nt" data-testid="log-total">{result.total}</span>{/if}<a class="sx-b q" href={to(`/api/v1/logs/download`)} download>{t('settings.logs.download')}</a></span></div>
	<div class="tb" class:hp={hasPills} bind:this={tb} data-c="0">
		<form class="t1" role="search" onsubmit={apply}>
			<label class="sr">
				<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><circle cx="11" cy="11" r="7" /><path d="M20 20l-3.5-3.5" /></svg>
				<input class="input" type="search" bind:value={filter.q} oninput={onSearch} onkeydown={(e) => { if (e.key === 'Escape') { filter.q = ''; onSearch(); (e.currentTarget as HTMLInputElement).blur(); } }} placeholder={t('settings.logs.search')} aria-label={t('settings.logs.search')} autocomplete="off" spellcheck="false" />
			</label>
			<select class="input as" bind:value={area} aria-label={t('settings.logs.area')}>
				<option value="">{phone && hasPills ? t('settings.logs.allShort') : t('settings.logs.allAreas')}</option>
				{#each areas as a (a)}<option value={a}>{a} ({areaN[a]})</option>{/each}
			</select>
		</form>
		<div class="t2">
			<div class="lvs" role="group" aria-label={t('settings.logs.level')}>
				{#each LEVELS as l (l)}
					<button type="button" class="lvb l-{l}" class:zero={counts[l] === 0} aria-pressed={on[l]} aria-label="{levelWord[l]} {counts[l]}" title={levelWord[l]} data-level={l} onclick={() => toggle(l)}>
						<i class="dt"></i><span class="nm">{levelWord[l]}</span><b>{counts[l]}</b>
					</button>
				{/each}
			</div>
			<span class="dsk">{@render extras()}</span>
			<span class="pl"><Menu label={t('settings.logs.refreshNow', { rate: rateWord(rate) })} items={rateItems} width={200} align="end" trigger={liveFace} /></span>
			<span class="pm">
				<Popover label={t('settings.logs.moreOptions')} width={288} align="end" portal bind:open={moreOpen}>
					{#snippet trigger()}
						<svg width="18" height="18" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><circle cx="5" cy="12" r="1.8" /><circle cx="12" cy="12" r="1.8" /><circle cx="19" cy="12" r="1.8" /></svg>{#if changed}<i class="cd" data-testid="log-more-changed"></i>{/if}
					{/snippet}
					{#snippet children()}
						<div class="mp">
							{#if menuLevels.length}
								<p class="mh">{t('settings.logs.level')}</p>
								<div class="mlv">
									{#each menuLevels as l (l)}
										<button type="button" class="lvb l-{l}" aria-pressed={on[l]} data-level={l} onclick={() => toggle(l)}><i class="dt"></i><span>{levelWord[l]}</span><b>{counts[l]}</b></button>
									{/each}
								</div>
							{/if}
							<p class="mh">{t('settings.logs.view')}</p>
							<button type="button" class="mr" role="switch" aria-checked={repeats} onclick={() => (repeats = !repeats)}><span>{t('settings.logs.repeats')}</span><i class="sw"></i></button>
							<button type="button" class="mr" role="switch" aria-checked={wrap} onclick={toggleWrap}><span>{t('settings.logs.wrap')}</span><i class="sw"></i></button>
							<div class="mr"><span>{t('settings.logs.timeFormat')}</span><SegmentedControl size="sm" label={t('settings.logs.timeFormat')} value={h12 ? '12h' : '24h'} options={[{ value: '12h', label: '12h' }, { value: '24h', label: '24h' }]} onchange={(v) => setH12(v === '12h')} /></div>
							<p class="mh">{t('settings.logs.refreshEvery')}</p>
							<SegmentedControl size="sm" label={t('settings.logs.refreshEvery')} value={String(rate)} options={RATES.map((n) => ({ value: String(n), label: n === 0 ? t('settings.logs.refreshOff') : t('settings.logs.refreshShort', { n }) }))} onchange={(v) => setRate(Number(v))} />
						</div>
					{/snippet}
				</Popover>
			</span>
		</div>
	</div>
	{#if !result}
		{#if error}
			<LoadError hasData={false} message={error} onretry={load} {busy} />
		{:else}
			<SkSettings rows={3} />
		{/if}
	{:else}
		{#if error}<LoadError hasData={true} message={error} onretry={load} {busy} />{/if}
		<div class="mn" class:wrap bind:this={mn} style="--w-t:{cols.t}px;--w-l:{cols.l}px;--w-a:{cols.a}px">
			<div class="hd" data-testid="log-head">
				{#each ['t', 'l', 'a'] as const as c (c)}
					<span class="hc hc-{c}">{colName[c]()}<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions --><span class="gh" role="separator" aria-orientation="vertical" tabindex="0" aria-label={t('settings.logs.resizeCol', { col: colName[c]() })} aria-valuemin={COL_MIN[c]} aria-valuemax={600} aria-valuenow={cols[c]} aria-valuetext={manual[c] === undefined ? undefined : `${cols[c]}px`} data-col={c} onpointerdown={(e) => dragStart(e, c)} onpointermove={dragMove} onpointerup={dragEnd} onpointercancel={dragEnd} onkeydown={(e) => colKey(e, c)} ondblclick={() => colReset(c)}></span></span>
				{/each}
				<span class="hc hc-m">{t('settings.logs.colMessage')}</span>
			</div>
			{#each rows as r (r.i)}
				<div class="it l-{r.level}" class:open={opened[r.i]} data-testid="log-line" data-level={r.level}>
					<button type="button" class="rw" aria-expanded={!!opened[r.i]} onclick={() => (opened[r.i] = !opened[r.i])}>
						{#if r.at}<time datetime={r.at}>{clock(r.at)}</time>{:else}<time></time>{/if}
						<span class="lt3">{abbr[r.level]}</span>
						<span class="ar" style="--c:{areaColor(r.area)}">{r.area}</span>
						<span class="ms">{bodyOf(r)}</span>
						{#if r.n > 1}<span class="n" title={r.times.join(', ')}>×{r.n}</span>{/if}
					</button>
					{#if opened[r.i]}
						<div class="xd">
							<div class="xl"><code>{r.at ? dateTime(r.at) + ' · ' : ''}{r.text}</code><Button size="sm" type="button" onclick={() => copy(r)}>{copied === String(r.i) ? t('settings.logs.copied') : t('settings.logs.copy')}</Button></div>
							{#if r.n > 1}<p class="rp">{t('settings.logs.seen', { n: r.n })}: {r.times.join(', ')}</p>{/if}
						</div>
					{/if}
				</div>
			{:else}
				<div class="em"><span>{t('health.log.noMatch')}</span>{#if on.error && on.warning && on.info && !area && !filter.q && !filter.from && !filter.to}{:else}<Button size="sm" type="button" onclick={reset}>{t('settings.logs.clear')}</Button>{/if}</div>
			{/each}
		</div>
		<div class="sb">
			<span class="lcount" role="status">{pageWords(result, result.lines.length)}</span>
			<span class="sp1"></span>
			<Button size="sm" variant="secondary" type="button" disabled={filter.offset === 0 || busy} onclick={() => move(-filter.limit)}>{t('settings.logs.newer')}</Button>
			<Button size="sm" variant="secondary" type="button" disabled={filter.offset + result.lines.length >= result.total || busy} onclick={() => move(filter.limit)}>{t('settings.logs.older')}</Button>
		</div>
	{/if}
</section>
</div>

<style>
	.logs-view { display: grid; grid-template-columns: minmax(0, 1fr); gap: 28px; }
	/* The lines card: the same SettingsCard, input, chip, button and segmented parts as the rest of the app. The toolbar is ONE row everywhere; it squeezes (search, then chip names, then button names) instead of wrapping. */
	.lg { --er: var(--wait); --wn: color-mix(in srgb, var(--wait) 60%, var(--text-muted)); --in: var(--text-muted); }
	.hr { margin-inline-start: auto; display: inline-flex; align-items: center; gap: 12px; }
	.hr .sx-nt { margin: 0; }
	.lg :global(*) { box-sizing: border-box; }
	.l-error { --c: var(--er); } .l-warning { --c: var(--wn); } .l-info { --c: var(--in); }
	.tb { display: flex; flex-direction: row; align-items: center; gap: 8px; }
	.t1, .t2 { display: flex; gap: 8px; align-items: center; min-width: 0; }
	.t1 { flex: 1 1 auto; min-width: min-content; }
	.t2 { flex: none; flex-wrap: nowrap; }
	.sr { position: relative; flex: 1 1 160px; min-width: 160px; display: flex; align-items: center; color: var(--text-muted); }
	.sr svg { position: absolute; inset-inline-start: 10px; pointer-events: none; }
	.lg :global(.input) { min-height: 32px; height: 32px; padding-block: 0; font: var(--t-subhead); }
	.sr :global(.input) { padding-inline-start: 32px; }
	.as { width: auto; max-width: 150px; padding-inline: 8px; }
	/* Level filters wear the shared chip look (lib/ui/Chip.svelte). */
	.lvs { display: flex; gap: 8px; }
	.lvb { display: inline-flex; align-items: center; gap: 6px; min-height: 32px; height: 32px; padding: 0 12px; border: 0; border-radius: calc(8px * var(--radius-scale, 1)); background: var(--surface-2); color: var(--text-muted); font: var(--t-subhead); font-weight: 600; white-space: nowrap; cursor: pointer; transition: background var(--dur-fast) var(--ease-out); }
	.lvb:hover { background: var(--surface-3); }
	.lvb[aria-pressed='true'] { background: var(--seg-thumb); color: var(--text); }
	.lvb:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	.lvb .dt { width: 8px; height: 8px; border-radius: 50%; background: var(--c); flex: none; }
	.lvb[aria-pressed='false'] .dt { background: transparent; box-shadow: inset 0 0 0 1.5px var(--c); }
	.lvb b { font-weight: 500; opacity: 0.95; font-variant-numeric: tabular-nums; }
	/* Toggles are the shared small secondary button; pressed takes the chip's picked look. */
	.lg :global(.tg[aria-pressed='true']) { background: var(--seg-thumb); color: var(--text); }
	.lg :global(.tg[aria-pressed='true']:hover:not(:disabled)) { background: var(--seg-thumb); }
	.in { display: inline-flex; align-items: center; gap: 8px; }
	.ic { display: none; }
	.lg :global(.ui-seg) { padding: 2px; }
	.lg :global(.ui-seg button) { min-height: 28px; padding-block: 0; }
	.lg :global(.tg.one) { display: none; }
	.lg :global(.tb:is([data-c='1'],[data-c='2'],[data-c='3'],[data-c='4'],[data-c='5']) .sr) { min-width: 120px; flex-basis: 120px; }
	.lg :global(.tb:is([data-c='2'],[data-c='3'],[data-c='4'],[data-c='5']) .as) { max-width: 110px; width: 110px; }
	.lg :global(.tb:is([data-c='3'],[data-c='4'],[data-c='5']) .lvb .nm) { display: none; }
	.lg :global(.tb:is([data-c='3'],[data-c='4'],[data-c='5']) .lvb) { padding: 0 10px; }
	.lg :global(.tb:is([data-c='4'],[data-c='5']) .gb .lb), .lg :global(.tb:is([data-c='4'],[data-c='5']) .lw .w) { display: none; }
	.lg :global(.tb:is([data-c='4'],[data-c='5']) .gb .ic) { display: block; }
	.lg :global(.tb[data-c='5'] .ui-seg) { display: none; }
	.lg :global(.tb[data-c='5'] .tg.one) { display: inline-flex; }
	.lg :global(.tb[data-c='5']), .lg :global(.tb[data-c='5'] :is(.t1, .t2, .dsk, .lvs)) { gap: 6px; }
	.lg :global(.tb[data-c='5'] .tg), .lg :global(.tb[data-c='5'] .gb), .lg :global(.tb[data-c='5'] .rf .ui-pop > .trigger) { padding-inline: 10px; }
	.dsk { display: inline-flex; align-items: center; gap: 8px; }
	.pl, .pm { display: none; }
	/* One merged track like the 12h | 24h switch: Repeats, Wrap, then the refresh rate (its menu is the shared Menu). */
	.grp { display: inline-flex; align-items: center; gap: 2px; padding: 2px; border-radius: var(--r-btn); background: var(--surface-2); flex: none; }
	.gb, .lg :global(.rf .ui-pop > .trigger) { display: inline-flex; align-items: center; justify-content: center; gap: 6px; min-height: 28px; height: 28px; width: auto; padding: 0 12px; border: 0; border-radius: calc(8px * var(--radius-scale, 1)); background: none; color: var(--text-muted); font: var(--t-subhead); font-weight: 600; line-height: 1.15; white-space: nowrap; cursor: pointer; transition: color var(--dur-fast) var(--ease-out), background var(--dur-fast) var(--ease-out); }
	.gb[aria-pressed='true'], .lg :global(.rf .ui-pop > .trigger[aria-expanded='true']) { background: var(--seg-thumb); color: var(--text); }
	@media (hover: hover) { .gb:hover, .lg :global(.rf .ui-pop > .trigger:hover) { color: var(--text); background: none; } .gb[aria-pressed='true']:hover, .lg :global(.rf .ui-pop > .trigger[aria-expanded='true']:hover) { background: var(--seg-thumb); } }
	.gb:focus-visible, .lg :global(.rf .ui-pop > .trigger:focus-visible) { outline: none; box-shadow: var(--focus-ring); }
	.dv { width: 1px; height: 14px; margin-inline: 2px; background: var(--line-strong, var(--line)); flex: none; }
	.lw { display: inline-flex; gap: 4px; }
	.lv { width: 8px; height: 8px; border-radius: 50%; background: var(--ok); flex: none; animation: lvp 1.6s ease-in-out infinite; }
	.lv.off { background: var(--text-muted); opacity: 0.6; animation: none; }
	@keyframes lvp { 50% { box-shadow: 0 0 0 4px color-mix(in srgb, var(--ok) 25%, transparent); } }
	.cv { opacity: 0.7; flex: none; }
	@media (prefers-reduced-motion: reduce) { .lv { animation: none; } }
	/* The ⋯ sheet: it sits at the page's top level, so it carries its own colours. */
	.mp { --er: var(--wait); --wn: color-mix(in srgb, var(--wait) 60%, var(--text-muted)); --in: var(--text-muted); display: flex; flex-direction: column; gap: 4px; padding: 6px 8px 10px; }
	.mh { margin: 8px 0 2px; color: var(--text-muted); font: 600 11px/1.3 var(--font-ui); letter-spacing: 0.04em; text-transform: uppercase; }
	.mh:first-child { margin-top: 2px; }
	.mlv { display: flex; flex-wrap: wrap; gap: 8px; }
	.mp .lvb { height: 36px; min-height: 36px; padding: 0 12px; }
	.mr { all: unset; box-sizing: border-box; display: flex; align-items: center; justify-content: space-between; gap: 12px; min-height: 40px; color: var(--text); font: 400 14px/1.25 var(--font-ui); cursor: pointer; }
	div.mr { cursor: default; }
	.mr:focus-visible { box-shadow: var(--focus-ring); border-radius: 6px; }
	.sw { position: relative; flex: none; width: 36px; height: 22px; border-radius: 11px; background: var(--surface-3); transition: background var(--dur-fast) var(--ease-out); }
	.sw::after { content: ''; position: absolute; top: 3px; inset-inline-start: 3px; width: 16px; height: 16px; border-radius: 50%; background: var(--text); opacity: 0.8; transition: transform var(--dur-fast) var(--ease-out); }
	.mr[aria-checked='true'] .sw { background: var(--ok); }
	.mr[aria-checked='true'] .sw::after { transform: translateX(14px); background: #fff; opacity: 1; }
	.mr[aria-checked='true'] .sw:dir(rtl)::after { transform: translateX(-14px); }
	.sb { display: flex; gap: 8px; align-items: center; flex-wrap: wrap; color: var(--text-muted); font: var(--t-callout); }
	.sp1 { flex: 1; }
	/* The list is a table like the others: muted header with a hairline, no column dividers, hairline rows, quiet hover. */
	.mn { position: relative; border-radius: var(--r-panel); background: var(--surface-1); box-shadow: 0 0 0 1px var(--line); overflow: clip; container-type: inline-size; }
	.hd { position: sticky; top: var(--topbar, 56px); z-index: 4; display: grid; grid-template-columns: var(--w-t, 212px) var(--w-l, 56px) var(--w-a, 110px) minmax(0, 1fr) auto; column-gap: 12px; padding: 0 20px; height: 32px; align-items: center; background: var(--surface-1); border-bottom: 1px solid var(--line); color: var(--text-muted); font: var(--t-footnote); font-weight: 600; }
	.hc { position: relative; min-width: 0; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
	.hc:has(.gh) { overflow: visible; }
	.gh { position: absolute; top: -6px; bottom: -6px; inset-inline-end: -8px; width: 10px; cursor: col-resize; touch-action: none; outline: none; }
	.gh::after { content: ''; position: absolute; top: 8px; bottom: 8px; inset-inline-start: 4px; width: 2px; border-radius: 1px; background: var(--text-muted); opacity: 0; transition: opacity 0.12s; }
	.gh:hover::after, .gh:focus-visible::after { opacity: 0.8; }
	.it { border-bottom: 1px solid var(--line); position: relative; }
	.mn.wrap .it { content-visibility: auto; contain-intrinsic-size: auto 37px; }
	.it:last-child { border-bottom: 0; }
	.rw { all: unset; box-sizing: border-box; width: 100%; display: grid; grid-template-columns: var(--w-t, 212px) var(--w-l, 56px) var(--w-a, 110px) minmax(0, 1fr) auto; grid-template-areas: 't l a m n'; align-items: baseline; column-gap: 12px; padding: 10px 20px; font-size: 12px; line-height: 16px; cursor: pointer; }
	.rw:hover { background: var(--surface-2); }
	.rw:focus-visible { box-shadow: inset 0 0 0 2px var(--line-strong); }
	.it.open > .rw { background: var(--surface-2); }
	.it.l-error::before, .it.l-warning::before { content: ''; position: absolute; inset-inline-start: 0; top: 4px; bottom: 4px; width: 3px; border-start-end-radius: 3px; border-end-end-radius: 3px; background: var(--c); z-index: 1; }
	.rw time { grid-area: t; font: 12px var(--font-mono, ui-monospace, Consolas, monospace); color: var(--text-muted); white-space: nowrap; font-variant-numeric: tabular-nums; }
	.lt3 { grid-area: l; font: 600 12px var(--font-mono, ui-monospace, Consolas, monospace); color: var(--c); min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
	.ar { display: inline-block; box-sizing: border-box; grid-area: a; color: var(--text); background: color-mix(in srgb, var(--c) 14%, transparent); white-space: nowrap; justify-self: start; max-width: 100%; overflow: hidden; text-overflow: ellipsis; height: var(--tag-h); padding: var(--tag-pad); border-radius: var(--tag-r); font: var(--tag-font); line-height: var(--tag-h); }
	.ms { grid-area: m; font: 12px/16px var(--font-mono, ui-monospace, Consolas, monospace); min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--text); }
	.mn:not(.wrap) { overflow-x: auto; overflow-y: hidden; display: grid; grid-template-columns: minmax(max-content, 1fr); scrollbar-width: thin; scrollbar-color: var(--line-strong) transparent; }
	.mn:not(.wrap) .hd { position: static; }
	.mn:not(.wrap) .ms { overflow: visible; text-overflow: clip; white-space: pre; }
	.mn:not(.wrap) .rw time, .mn:not(.wrap) .hc-t { position: sticky; inset-inline-start: 0; z-index: 2; margin-inline-start: -20px; padding-inline-start: 20px; background: color-mix(in srgb, var(--surface-1) 55%, var(--bg)); }
	.mn:not(.wrap) .hc-t { background: var(--surface-1); }
	.mn:not(.wrap) .rw:hover time, .mn:not(.wrap) .it.open > .rw time { background: color-mix(in srgb, var(--surface-2) 55%, color-mix(in srgb, var(--surface-1) 55%, var(--bg))); }
	.wrap .ms { overflow-wrap: anywhere; white-space: pre-wrap; overflow: visible; }
	.n { display: inline-flex; align-items: center; justify-content: center; grid-area: n; background: var(--surface-3); color: var(--text); white-space: nowrap; justify-self: end; min-width: var(--count-h); height: var(--count-h); padding: var(--count-pad); border-radius: var(--count-r); font: var(--count-font); }
	.xd { position: sticky; inset-inline-start: 0; width: 100%; max-width: 100cqi; box-sizing: border-box; background: var(--surface-2); padding: 8px 20px 16px; display: flex; flex-direction: column; gap: 8px; }
	.xl { display: flex; gap: 8px; align-items: flex-start; }
	.xl code { flex: 1; min-width: 0; font: 12px/16px var(--font-mono, ui-monospace, Consolas, monospace); border: 1px solid var(--line); border-radius: var(--r-btn); padding: 8px; overflow-wrap: anywhere; white-space: pre-wrap; background: none; color: var(--text); }
	.rp { margin: 0; color: var(--text-muted); font: var(--t-footnote); }
	.em { padding: 32px 16px; text-align: center; color: var(--text-muted); display: flex; flex-direction: column; gap: 8px; align-items: center; }
	@media (max-width: 767px) { .mn:not(.wrap) .rw time, .mn:not(.wrap) .hc-t { margin-inline-start: -14px; padding-inline-start: 14px; } }
	@media (max-width: 767px) { .rw { padding-inline: 14px !important; } .xd { padding-inline: 14px !important; } }
	@media (max-width: 600px) {
		/* One row: Search fills it, then Areas, error and warning counts (only when above 0), Live and ⋯; the rest is in the ⋯ sheet. */
		.tb { gap: 6px; position: relative; }
		.t1 { flex: 1 1 0; min-width: 0; gap: 6px; }
		.t2 { flex: none; flex-wrap: nowrap; gap: 6px; }
		.sr { flex: 1 1 0; min-width: 0; }
		.sr :global(.input) { min-width: 0; width: 100%; }
		.hp .sr :global(.input) { padding-inline-end: 0; }
		.as { flex: none; width: 78px; padding-inline: 6px; text-overflow: ellipsis; }
		.hp .as { width: 58px; }
		.hp .sr:focus-within, .hp .sr:has(:global(input:not(:placeholder-shown))) { position: absolute; z-index: 3; inset-inline: 0; top: 0; }
		.lvs { gap: 6px; }
		.lvb { padding: 0 8px; gap: 5px; }
		.lvs .lvb .nm, .dsk, .lvs .lvb.zero, .lvs .lvb.l-info { display: none !important; }
		.pl, .pm { display: inline-flex; }
		.lg :global(.pl .ui-pop > .trigger) { display: inline-flex; align-items: center; gap: 6px; height: 32px; min-height: 32px; padding: 0 9px; border-radius: calc(8px * var(--radius-scale, 1)); background: var(--surface-2); color: var(--text-muted); font: var(--t-subhead); font-weight: 600; white-space: nowrap; }
		.lg :global(.pl .ui-pop > .trigger[aria-expanded='true']) { background: var(--seg-thumb); color: var(--text); }
		.lg :global(.pl .ui-pop > .trigger:focus-visible), .lg :global(.pm .ui-pop > .trigger:focus-visible) { outline: none; box-shadow: var(--focus-ring); }
		.pl .w, .pl .cv { display: none; }
		.hp .pl .lw { display: none; }
		.hp .pl :global(.ui-pop > .trigger) { padding: 0 11px; }
		.lg :global(.pm .ui-pop > .trigger) { position: relative; display: inline-flex; align-items: center; justify-content: center; gap: 4px; width: auto; min-width: 32px; height: 32px; padding: 0 7px; border-radius: calc(8px * var(--radius-scale, 1)); background: var(--surface-2); color: var(--text-muted); }
		.lg :global(.pm .ui-pop > .trigger[aria-expanded='true']) { background: var(--seg-thumb); color: var(--text); }
		.cd { width: 6px; height: 6px; border-radius: 50%; background: var(--text); flex: none; }
		.hd { display: none; }
		.rw { grid-template-columns: 212px 34px minmax(0, 1fr) auto; grid-template-areas: 't l a n' 'm m m m'; row-gap: 0; padding: 4px 20px; }
		.xd { padding-inline: 20px; }
	}
</style>
