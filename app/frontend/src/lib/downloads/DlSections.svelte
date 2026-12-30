<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { registerPageTopbar } from '#lib/core/top-crumbs.svelte.ts';
	// Downloads page body: a header strip with speed and time left, status tabs with sub-options, the list, the detail pane and the selection bars.
	import Poster from '#lib/ui/Poster.svelte';
	import Icon from '#lib/ui/Icon.svelte';
	import Menu, { type MenuItem } from '#lib/ui/Menu.svelte';
	import { COL, MAX_W, MIN_W, move, sortRows, visible } from './columns.ts';
	import { PRIORITIES, byHandPath, clientOk, mayRemove, paneExtras, paneKeys, rowItems, opensDownloaders, saysCannotChange, usenetQueued, type Priority, type RowItem } from './rowmenu.ts';
	import DlBar from './DlBar.svelte';
	import Chip from '#lib/ui/Chip.svelte';
	import DlStatus from './DlStatus.svelte';
	import DlMorePop from './DlMorePop.svelte';
	import { createColumns } from './columns-grid.svelte.ts';
	import { sortKey } from './sort-key.ts';
	import { grow, xIn, xOut } from './dl-transitions.ts';
	import DlColumnPicker from './DlColumnPicker.svelte';
	import DlSelBars from './DlSelBars.svelte';
	import DlRow from './DlRow.svelte';
	import DlHead from './DlHead.svelte';
	import DlPane from './DlPane.svelte';
	import { Downloaders } from './clients.svelte.ts';
	import { PaneDetail } from './pane-detail.svelte.ts';
	import { tabsOf, type PaneTab } from './pane-facts.ts';
	import DlEmpty from './DlEmpty.svelte';
	import { reviewCount, reviewWord } from './status-views.ts';
	import { listEsc, reviewShown, searchShortcut } from './keys.ts';
	import { overlayScroll } from './overlay-scroll.ts';
	import { dlTop } from './dl-top.svelte.ts';
	import { size as bytes, freeSize, networksOf, protocolOf, type KindKey } from './size.ts';
	import { kindOf } from './downloaders.ts';
	import type { ImportRecord } from './types.ts';
	import { ALL, counts, emptyOf, moreOf, pick, showOf, stageCounts, subCounts, tabsFor, withRest, type Rest } from './status-tabs.ts';
	import { controllable, pausable } from './usenet.ts';
	import { poster, who } from './row-art.ts';
	import { NO_LABELS, byClient, byLabels, byTracker, countLabel, flipLabel, labelOptions, liveKeys, labelsFrom, labelsInto, pickRange, toolbarTargets, trackerOptions, type BulkAction, type LabelKind, type LabelPick, type SteerMode } from './manage.ts';
	import { problem } from './problem.ts';
	import { historyTotals, inHistory, matches, moving, totals } from './sections.ts';
	import { tick, untrack } from 'svelte';
	import { page } from '$app/state';
	import { goto, replaceState } from '$app/navigation';
	import { to } from '../core/paths.ts';
	import { dlScope } from '../core/search-field.svelte.ts';
	import { toasts } from '../core/toasts.svelte.ts';
	import { api, message } from '../core/api.ts';
	import { duration } from '../core/format.ts';
	import { session } from '../core/session.svelte.ts';
	import { type Decision, type DownloadRow } from '../core/types.ts';
	type ClientAction = 'pause' | 'resume' | 'top' | 'recheck' | 'reannounce' | 'retry';
	let {
		rows: everyRow,
		notes = [],
		importOf,
		titles,
		titlesReady = true,
		busy,
		torrent = false,
		decisionsOf,
		openId = $bindable(0),
		onfail,
		onremove,
		ondone, onsearch,
		onact,
		onall, onlimit, onrefresh, refreshing = false,
		onadd,
		onremovemany,
		onretry,
		onbulk,
		onsteer,
		changeOutside = true,
		batchBusy = false,
		watch = false,
		loading = false,
		upTotal,
		outside = { rest: {}, canMore: false, capMax: 0 }
	}: {
		rows: DownloadRow[];
		/** Notes from the page, such as a Downloader not answering, shown in the status popover. */
		notes?: string[];
		importOf: Map<number, ImportRecord>;
		titles: Map<number, string>;
		/** False while the posters are still loading, so posters show a plain tile. */
		titlesReady?: boolean;
		busy: number;
		/** A torrent Downloader adds the Seeding sub-tab under Done. */
		torrent?: boolean;
		decisionsOf: (r: DownloadRow) => Decision[];
		/** Row whose details are open (0 for none). */
		openId?: number;
		onfail: (r: DownloadRow) => void;
		onremove: (r: DownloadRow, withFiles?: boolean) => void;
		ondone: () => void; onsearch?: (slotID: number) => void;
		onact?: (r: DownloadRow, action: ClientAction) => void;
		onall?: (pause: boolean) => void;
		onlimit?: () => void; onrefresh?: () => void; refreshing?: boolean;
		onadd?: () => void;
		onremovemany?: (rows: DownloadRow[], withFiles?: boolean) => void;
		onretry?: (rows: DownloadRow[]) => void;
		onbulk?: (rows: DownloadRow[], action: BulkAction) => void;
		onsteer?: (rows: DownloadRow[], mode: SteerMode) => void;
		/** Changes to torrents HolyArrs did not send need the settings permission; the server refuses them otherwise. */
		changeOutside?: boolean;
		/** A selection action is in flight; the selection bars wait for it. */
		batchBusy?: boolean;
		/** Someone who may not manage the Library sees only their own downloads, with no actions. */
		watch?: boolean;
		loading?: boolean; // the first read is on its way: the bar, tabs and column heads stay, the list shows the page loader
		/** Upload speed summed by the server over every sending row; falls back to the rows on hand. */
		upTotal?: number;
		outside?: { rest: Rest; canMore: boolean; capMax: number; onmore?: (all?: boolean) => void }; // torrents left out of this page (tabs count them too), whether more can load, and how
	} = $props();
	let kindOn = $state<KindKey>('');
	const typed = $derived(kindOn ? everyRow.filter((r) => kindOf(r) === kindOn) : everyRow);
	// The Downloads search narrows every tab, so the tab counts follow it.
	const q = $derived(dlScope.term);
	const searched = $derived(q.trim() ? typed.filter((r) => matches(r, q)) : typed);
	let srcOn = $state('');
	const bySource = $derived(srcOn ? searched.filter((r) => protocolOf(r) === srcOn) : searched);
	let trackOn = $state('');
	const trackOpts = $derived(trackerOptions(bySource));
	const trackHosts = $derived(trackOpts.filter((o) => o.key.startsWith('host:')));
	const trackProblems = $derived(bySource.filter((r) => r.tracker_problem).length);
	const trackBad = $derived.by(() => {
		const m = new Map<string, { host: string; reason: string; count: number }>();
		for (const r of bySource) {
			if (!r.tracker_problem) continue;
			const host = r.tracker || '';
			const k = `${host}|${r.tracker_problem}`;
			const e = m.get(k) ?? { host, reason: t(`downloads.tracker.${r.tracker_problem}`), count: 0 };
			e.count++;
			m.set(k, e);
		}
		return [...m.values()];
	});
	const trackKey = $derived(trackOn === 'p:any' ? (trackProblems ? trackOn : '') : trackOpts.some((o) => o.key === trackOn) ? trackOn : '');
	const byTrack = $derived(trackKey ? bySource.filter((r) => byTracker(r, trackKey)) : bySource);
	let labelOn = $state<LabelPick>(labelsFrom(page.url.searchParams));
	const labelOpts = $derived({ who: labelOptions(bySource, 'who'), category: labelOptions(bySource, 'category'), tag: labelOptions(bySource, 'tag') });
	// A pick whose rows have all gone stops narrowing the list.
	const labelKey = $derived.by(() => {
		const live = (k: LabelKind) => liveKeys(labelOn[k], labelOpts[k]);
		return { who: live('who'), category: live('category'), tag: live('tag') };
	});
	const labelled = $derived(!!(labelKey.who.length || labelKey.category.length || labelKey.tag.length));
	// What each pick is called, for its chip above the list.
	const labelChips = $derived((['who', 'category', 'tag'] as LabelKind[]).flatMap((k) =>
		labelOpts[k].filter((o) => labelKey[k].includes(o.key)).map((o) => ({ k, key: o.key, label: o.label }))
	));
	// Changing a filter drops its hidden picks, so what the sheet shows is all that applies.
	const dropLabel = (k: LabelKind, key: string) => (labelOn = flipLabel({ ...labelOn, [k]: labelKey[k] }, k, key));
	// The picks live in the address next to the tab, like the Library's filters.
	$effect(() => {
		const pick = labelOn;
		untrack(() => {
			try {
				const u = new URL(location.href);
				labelsInto(u.searchParams, pick);
				if (u.href !== location.href) replaceState(u, page.state);
			} catch { /* The router is not ready yet; the next pick writes the address. */ }
		});
	});
	const rows = $derived(labelled ? byTrack.filter((r) => byLabels(r, labelKey)) : byTrack);
	const kindCount = (k: string) => everyRow.filter((r) => kindOf(r) === k).length;
	const srcCount = (k: string) => everyRow.filter((r) => protocolOf(r) === k).length;
	// The picked tab and sub-tab live in the address as show=tab or tab.sub.
	const dls = new Downloaders(() => watch);
	// Every Downloader's network is listed, idle or not. A picked network stays listed after its last row goes, so it can be seen and cleared.
	const sources = $derived(networksOf([srcOn, ...dls.clients.map((c) => c.protocol), ...everyRow.map(protocolOf), ...Object.values(outside.rest).map((e) => e.protocol)]));
	const tabNow = (r: DownloadRow): PaneTab => (tabsOf(r).includes(tabOf(r.id)) ? tabOf(r.id) : 'Info');
	let xtabOn = $state<Record<number, PaneTab>>({});
	const tabOf = (id: number) => xtabOn[id] ?? 'Info';
	const start = showOf(page.url.searchParams.get('show'));
	let show = $state(start.show);
	let sub = $state(start.sub);
	// A link followed while the page is open (a pin in the alerts list) picks its tab too; the address this page writes itself (replaceState) leaves page.url as it was, so it is not read back.
	let linkUrl = page.url;
	$effect(() => {
		if (page.url !== linkUrl) ({ show, sub } = showOf((linkUrl = page.url).searchParams.get('show')));
	});
	function remember() {
		try {
			const u = new URL(location.href);
			if (show === ALL) u.searchParams.delete('show');
			else u.searchParams.set('show', sub ? `${show}.${sub}` : show);
			if (u.href !== location.href) replaceState(u, page.state);
		} catch { /* The router is not ready yet; the next pick writes the address. */ }
	}
	const tabs = $derived(tabsFor(rows, torrent));
	const filtered = $derived(!!(kindOn || q.trim() || trackKey || labelled)); // Unloaded torrents count on their tabs too (Torrent or Usenet filter included); other filters check loaded rows only.
	const mo = $derived(moreOf({ rest: outside.rest, src: srcOn, partial: filtered, loaded: everyRow.filter((r) => r.client_item && (!srcOn || protocolOf(r) === srcOn)).length, canMore: outside.canMore }));
	const byStage = $derived(stageCounts(rows));
	const tally = $derived(withRest(counts(rows, tabs, byStage), tabs, mo.extra));
	const on = $derived(tabs.some((c) => c.key === show) ? show : ALL);
	const onTab = $derived(tabs.find((c) => c.key === on));
	const subs = $derived(withRest(subCounts(rows, onTab, byStage), onTab?.subs ?? [], mo.extra));
	const subOn = $derived(subs.some((x) => x.key === sub) ? sub : '');
	const shown = $derived(pick(rows, tabs, on, subOn));
	// Near the end of the list (or a list too short to scroll), the next torrents load by themselves.
	let scrolled = $state(false);
	const nearEnd = () => { const b = cols.listEl; if (mo.more && b && b.scrollTop + b.clientHeight > b.scrollHeight - 800) outside.onmore?.(!list.length && restHere > 0); };
	$effect(() => { void list.length; void mo.more; nearEnd(); });
	const restHere = $derived((onTab?.subs.find((x) => x.key === subOn)?.stages ?? onTab?.stages ?? []).reduce((a, s) => a + (mo.extra[s] ?? 0), 0)); // not loaded yet, on this tab
	function choose(k: string) {
		show = k;
		sub = '';
		remember();
		setTimeout(() => document.querySelectorAll('.pw.on, .tabs .subin').forEach((el) => el.scrollIntoView({ block: 'nearest', inline: 'nearest' })), 220);
	}
	function chooseSub(k: string) {
		sub = sub === k ? '' : k;
		remember();
	}
	const allQueue = $derived(typed.filter((r) => !inHistory(r)));
	const isDone = $derived(on === 'done');
	const newest = (a: DownloadRow, b: DownloadRow) => {
		const tb = b.finished_at || b.updated_at || '';
		const ta = a.finished_at || a.updated_at || '';
		return tb < ta ? -1 : tb > ta ? 1 : 0;
	};
	const tabOrder = $derived(isDone ? [...shown].sort(newest) : shown);
	// A sorted column overrides the tab's own order.
	const list = $derived.by(() => {
		const so = cols.layout.sort;
		return so && cols.vis.includes(so.id) ? sortRows(tabOrder, (r) => sortKey(r, so.id, so.facet ?? 'seeds'), so.desc) : tabOrder;
	});
	const sum = $derived(totals(allQueue));
	// Falls back to the Downloaders' own reports, which cover seeding with no downloading row.
	const upSum = $derived(dls.reporting.length ? dls.sumOf('up_speed') : (upTotal ?? sum.up));
	const openRow = $derived(everyRow.find((r) => r.id === openId));
	// The tightest cap names the Speed limit button.
	const capNow = $derived(Math.min(...dls.reporting.map((c) => c.status?.speed_limit ?? 0).filter((n) => n > 0)));
	const toReview = $derived(reviewCount(allQueue));
	const etaAll = $derived(Math.max(sum.eta || 0, ...dls.clients.map((c) => (c.error ? 0 : (c.status?.time_left ?? 0)))));
	const etaWords = $derived(etaAll ? duration(etaAll) : '');
	// Usenet has no upload, so the Up pill goes when only Usenet Downloaders exist.
	const noUp = $derived(dls.loaded && dls.clients.length > 0 && !dls.clients.some((c) => c.protocol === 'torrent'));
	function openReview() {
		choose('problems');
		sub = 'decide';
		remember();
	}
	const done = $derived(historyTotals(typed.filter(inHistory)));
	function toggle(id: number) {
		openId = id;
		paneOpen = true;
	}
	// Ctrl or Cmd click toggles a row, Shift click picks a range, Ctrl+A picks every row.
	let picked = $state<Set<number>>(new Set());
	let selecting = $state(false);
	/** The selection toolbar's height on a wide screen; the column headers stick below it. */
	let selH = $state(0);
	const choosing = $derived(picked.size > 0 || selecting);
	let anchor = 0;
	const pickedRows = $derived(list.filter((r) => picked.has(r.id)));
	const selShown = $derived(!!(pickedRows.length || selecting) && !watch);
	// Toolbar actions apply to the ticked rows, else the open row. Start and Pause follow pausable, as the pane's own button does (NZBGet takes only those two).
	const able = (r: DownloadRow) => pausable(r) && !r.client_locked && busy !== r.id;
	const startT = $derived(toolbarTargets(pickedRows, openRow, 'paused', able));
	const pauseT = $derived(toolbarTargets(pickedRows, openRow, 'running', able));
	const removeT = $derived(toolbarTargets(pickedRows, openRow, 'any', (r) => busy !== r.id));
	$effect(() => {
		const ids = new Set(list.map((r) => r.id));
		if ([...picked].some((id) => !ids.has(id))) picked = new Set([...picked].filter((id) => ids.has(id)));
	});
	function pickOne(id: number, on?: boolean) {
		const n = new Set(picked);
		if (on ?? !n.has(id)) n.add(id);
		else n.delete(id);
		picked = n;
		anchor = id;
	}
	function pickTo(id: number) {
		picked = new Set([...picked, ...pickRange(list.map((r) => r.id), anchor || id, id)]);
	}
	const clearPicked = () => {
		picked = new Set();
		selecting = false;
	};
	// Torrents a torrent Downloader can steer by hash. Getters, so each word follows the language picked when it is read.
	const ROW_WORD: Record<RowItem, string> = {
		get pause() { return t('downloads.act.pause'); },
		get resume() { return t('downloads.act.start'); },
		get retry() { return t('downloads.act.again'); },
		get up() { return t('downloads.act.up'); },
		get down() { return t('downloads.act.down'); },
		get top() { return t('downloads.act.top'); },
		get bottom() { return t('downloads.act.bottom'); },
		get priority() { return t('downloads.act.priority'); },
		get import() { return t('downloads.act.importAgain'); },
		get library() { return t('downloads.act.library'); }, get byhand() { return t('downloads.dp.importByHand'); },
		get remove() { return t('downloads.act.remove'); }
	};
	// Usenet jobs move and take a priority one at a time; there is no bulk call.
	const usenetItem = (r: DownloadRow) => `/downloaders/${r.downloader_id}/items/${encodeURIComponent(r.hash ?? '')}`;
	const MOVED: Record<string, string> = { get up() { return t('downloads.act.movedUp'); }, get down() { return t('downloads.act.movedDown'); },
		get top() { return t('downloads.act.movedTop'); }, get bottom() { return t('downloads.act.movedBottom'); } };
	let queueBusy = $state(0);
	async function usenetCall(r: DownloadRow, run: () => Promise<unknown>, done: string) {
		queueBusy = r.id;
		try {
			await run();
			toasts.push(done, 'ok');
		} catch (e) {
			toasts.push(t('downloads.act.updateFailed'), 'fail', { body: message(e) });
		} finally {
			if (queueBusy === r.id) queueBusy = 0;
		}
	}
	const usenetMove = (r: DownloadRow, k: string) => usenetCall(r, () => api.post(`${usenetItem(r)}/${k}`), MOVED[k] ?? t('downloads.act.moved'));
	const usenetPriority = (r: DownloadRow, p: Priority, label: string) => usenetCall(r, () => api.post(`${usenetItem(r)}/priority`, { priority: p }), t('downloads.act.prioritySet', { label }));
	const importAgain = (r: DownloadRow) => usenetCall(r, () => api.post(`/downloads/${r.id}/import`), t('downloads.act.importQueued'));
	// Shared by the row menu and the pane menu.
	function menuItems(r: DownloadRow, keys: RowItem[]): MenuItem[] {
		const off = busy === r.id || queueBusy === r.id;
		return keys.flatMap((k): MenuItem | MenuItem[] => {
			const label = ROW_WORD[k];
			if (k === 'priority') return [{ kind: 'heading', label }, ...PRIORITIES.map((p): MenuItem => ({ label: p.label, disabled: off, onselect: () => void usenetPriority(r, p.key, p.label) }))];
			if ((k === 'up' || k === 'down' || k === 'top' || k === 'bottom') && usenetQueued(r)) return { label, disabled: off, onselect: () => void usenetMove(r, k) };
			if (k === 'library' || k === 'byhand') return { label, icon: k === 'library' ? 'film' : 'folder', href: to(k === 'library' ? `/library/${r.title_id}` : byHandPath(r.import_folder ?? '')) };
			if (k === 'remove') return { label, icon: 'trash', destructive: true, disabled: off, onselect: () => onremove(r) };
			if (k === 'import') return { label, icon: 'refresh', disabled: off, onselect: () => void importAgain(r) };
			if (k === 'pause' || k === 'resume') return { label, icon: k === 'pause' ? 'pause' : 'play', disabled: off, onselect: () => onact?.(r, k) };
			if (k === 'retry') return { label, icon: 'refresh', disabled: off, onselect: () => (onretry ? onretry([r]) : onact?.(r, 'retry')) };
			return { label, disabled: off, onselect: () => onbulk?.([r], k) };
		});
	}
	function rowMenu(r: DownloadRow): MenuItem[] {
		const items = menuItems(r, rowItems(r).filter((k) => k !== 'retry' || mayEdit(r)));
		if (saysCannotChange(r)) items.unshift({ kind: 'heading', label: t('downloads.act.cannotChange') });
		if (opensDownloaders(r, changeOutside)) items.push({ label: t('downloads.dp.openDownloaders'), icon: 'settings', href: to('/settings/downloaders') });
		return items;
	}
	// The pane menu is the row's list minus what the pane shows as buttons, plus a torrent's checks, force start, sheets and Mark failed.
	function paneMenu(r: DownloadRow, copy = false): MenuItem[] {
		const off = busy === r.id || queueBusy === r.id;
		const items = menuItems(r, paneKeys(r, copy));
		const extra = new Set(paneExtras(r, { steer: !!onsteer && mayEdit(r), fail: !watch && !inHistory(r) && !r.client_item }));
		if (extra.has('recheck')) items.push({ label: t('downloads.act.checkAgain'), disabled: off, onselect: () => onact?.(r, 'recheck') }, { label: t('downloads.act.askTrackers'), disabled: off, onselect: () => onact?.(r, 'reannounce') });
		if (extra.has('force')) items.push({ label: t('downloads.act.forceStart'), disabled: off, onselect: () => onbulk?.([r], 'force') });
		if (extra.has('steer')) {
			items.push({ kind: 'separator' });
			for (const m of STEER) items.push({ label: m.label, disabled: off, onselect: () => onsteer?.([r], m.mode) });
		}
		if (extra.has('fail')) {
			if (items.length) items.push({ kind: 'separator' });
			items.push({ label: t('downloads.act.markFailed'), destructive: true, disabled: off, onselect: () => onfail(r) });
		}
		return items;
	}
	// Only qBittorrent takes location, speed and seeding changes.
	const steerable = (r: DownloadRow) => !!onsteer && mayEdit(r) && !!r.downloader_id && !!r.hash && protocolOf(r) === 'torrent' && controllable(r.downloader_kind);
	// Location, speed and seeding sheets, file priority, tracker edits and Download again on a torrent HolyArrs did not send need the settings permission, as on the server.
	const mayEdit = (r: DownloadRow) => clientOk(r) && (!r.outside || changeOutside);
	// Bulk calls skip read-only rows so one of them cannot fail the rest.
	const actable = (rows: DownloadRow[]) => rows.filter(clientOk);
	const bulkRows = $derived(actable(pickedRows).filter((r) => protocolOf(r) === 'torrent' && controllable(r.downloader_kind) && !!r.downloader_id && !!r.hash));
	const STEER: { mode: SteerMode; label: string; short: string }[] = [
		{ mode: 'location', get label() { return t('downloads.steer.locationMenu'); }, get short() { return t('downloads.steer.location'); } },
		{ mode: 'speed', get label() { return t('downloads.steer.speedMenu'); }, get short() { return t('downloads.steer.speed'); } },
		{ mode: 'seed', get label() { return t('downloads.steer.seedMenu'); }, get short() { return t('downloads.steer.seed'); } }
	];
	const allItems = $derived(watch ? [] : [{ label: t('downloads.all.select'), onselect: () => (selecting = true) }, { label: t('downloads.all.startAll'), onselect: () => onall?.(false) }, { label: t('downloads.all.pauseAll'), onselect: () => onall?.(true) }, { label: t('downloads.all.speedLimit'), onselect: () => onlimit?.() }, ...(onrefresh ? [{ label: t('downloads.act.checkAgain'), onselect: () => onrefresh() }] : []), { label: t('downloads.all.held'), onselect: () => void goto(to('/library/held')) }]);
	let paneOpen = $state(true);
	const openTab = $derived(openRow ? tabNow(openRow) : '');
	const pane = new PaneDetail({ openId: () => openId, openTab: () => openTab, paneOpen: () => paneOpen, rows: () => everyRow, watch: () => watch });
	let colEl = $state<HTMLElement>();
	const maxPane = () => Math.max(160, (colEl?.clientHeight ?? 600) - 140);
	let psOpen = $state(false);
	// From 768px the status tabs and the speed sit in the bar row; DlBar sends them back below it only when the row cannot hold them.
	let deskBar = $state(typeof window !== 'undefined' && matchMedia('(min-width: 768px)').matches);
	$effect(() => {
		const mq = matchMedia('(min-width: 768px)');
		const set = () => (deskBar = mq.matches);
		set();
		mq.addEventListener('change', set);
		return () => mq.removeEventListener('change', set);
	});
	let psEl = $state<HTMLInputElement>();
	// Several qBittorrent torrents use one bulk call; a single one and every other row (which the bulk call cannot address) use their own call, so none is dropped.
	const runOn = (t: { rows: DownloadRow[] }, one: 'resume' | 'pause', many: BulkAction) => {
		const tor = [...byClient(t.rows).values()].flat();
		if (tor.length > 1) onbulk?.(tor, many);
		const torSet = tor.length > 1 ? new Set(tor) : null;
		for (const r of t.rows) if (!torSet || !torSet.has(r)) onact?.(r, one);
	};
	const barActs = $derived([
		...(onadd ? [{ key: 'add', icon: 'plus' as const, label: t('downloads.bar.add'), hint: t('downloads.act.addHint'), disabled: false, run: () => onadd?.() }] : []),
		{ key: 'start', icon: 'play' as const, label: countLabel(t('downloads.act.start'), startT.rows.length), hint: startT.why ? t('downloads.act.withWhy', { label: t('downloads.act.start'), why: startT.why }) : countLabel(t('downloads.act.start'), startT.rows.length), disabled: !startT.rows.length, run: () => runOn(startT, 'resume', 'start'), more: [{ label: t('downloads.all.startAll'), onselect: () => onall?.(false) }] },
		{ key: 'pause', icon: 'pause' as const, label: countLabel(t('downloads.act.pause'), pauseT.rows.length), hint: pauseT.why ? t('downloads.act.withWhy', { label: t('downloads.act.pause'), why: pauseT.why }) : countLabel(t('downloads.act.pause'), pauseT.rows.length), disabled: !pauseT.rows.length, run: () => runOn(pauseT, 'pause', 'pause'), more: [{ label: t('downloads.all.pauseAll'), onselect: () => onall?.(true) }] },
		{ key: 'remove', icon: 'trash' as const, label: countLabel(t('downloads.act.remove'), removeT.rows.length), hint: removeT.why ? t('downloads.act.withWhy', { label: t('downloads.act.remove'), why: removeT.why }) : countLabel(t('downloads.act.remove'), removeT.rows.length), disabled: !removeT.rows.length, run: () => (removeT.rows.length === 1 && pickedRows.length <= 1 ? onremove(removeT.rows[0]) : onremovemany?.(pickedRows.length ? pickedRows : removeT.rows)) },
		...(onrefresh ? [{ key: 'refresh', icon: 'refresh' as const, label: t('downloads.act.checkAgain'), hint: t('downloads.act.checkAgain'), disabled: false, busy: refreshing, run: () => onrefresh?.() }] : []),
	]);
	const focusedRow = () => {
		const el = (document.activeElement as HTMLElement | null)?.closest<HTMLElement>('[data-dl-id]');
		return el ? everyRow.find((r) => r.id === Number(el.dataset.dlId)) : undefined;
	};
	let rowFocus = $state(0);
	/** One Tab stop for the list: the last focused row, else the open one, else the first. */
	const tabRow = $derived(list.some((r) => r.id === rowFocus) ? rowFocus : list.some((r) => r.id === openId) ? openId : (list[0]?.id ?? 0));
	function navKey(e: KeyboardEvent) {
		if (e.key === 'Escape' && subOn) {
			e.preventDefault();
			chooseSub(subOn);
			colEl?.querySelector<HTMLElement>('.pw.on .tab')?.focus();
			return;
		}
		if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return;
		// Only the pills take the arrows; the Review button and status popover keep theirs.
		const from = (e.target as HTMLElement | null)?.closest('[data-nav]');
		if (!from) return;
		const root = e.currentTarget as HTMLElement;
		// The tabs and the picked tab's steps are two groups: the arrows stay in theirs, Tab goes from one to the other.
		const list = [...root.querySelectorAll<HTMLElement>(from.matches('.stab') ? '.stab' : '.tab')];
		let i = list.indexOf(document.activeElement as HTMLElement);
		if (i < 0) i = list.findIndex((el) => el.matches('[role="tab"][aria-selected="true"]'));
		const ahead = getComputedStyle(root).direction === 'rtl' ? 'ArrowLeft' : 'ArrowRight';
		const next = list[i + (e.key === ahead ? 1 : -1)];
		if (!next) return;
		e.preventDefault();
		next.focus();
		next.click();
	}
	function slashKey(e: KeyboardEvent) {
		const t = e.target as HTMLElement | null;
		const inField = !t || !!t.closest('input, textarea, select, [contenteditable="true"]');
		// Do not steal focus from a dialog, sheet or open popover.
		const box = '[role="dialog"], dialog, [popover]:popover-open';
		const inDialog = !!t?.closest?.(box) || !!(document.activeElement as HTMLElement | null)?.closest?.(box) || !!document.querySelector('dialog[open]');
		if (!searchShortcut(e, inField, inDialog)) return;
		e.preventDefault();
		e.stopImmediatePropagation();
		if (matchMedia('(max-width: 640px)').matches) {
			psOpen = true;
			tick().then(() => psEl?.focus());
		} else {
			const f = document.querySelector<HTMLInputElement>('[data-dl-search]');
			f?.focus();
			f?.select();
		}
	}
	$effect(() => {
		window.addEventListener('keydown', slashKey, true);
		return () => window.removeEventListener('keydown', slashKey, true);
	});
	function listKey(e: KeyboardEvent) {
		// A menu or sheet already handled this key.
		if (e.defaultPrevented) return;
		// Ctrl+F jumps to the files filter only inside the pane; elsewhere the browser's Find stays.
		if ((e.ctrlKey || e.metaKey) && (e.key === 'f' || e.key === 'F') && pane.fqEl && openRow && paneOpen && tabNow(openRow) === 'Files' && (e.target as HTMLElement | null)?.closest('.dpane')) {
			e.preventDefault();
			pane.fqEl.focus();
			pane.fqEl.select();
			return;
		}
		if (!watch && (e.ctrlKey || e.metaKey) && (e.key === 'a' || e.key === 'A')) {
			const el = e.target as HTMLElement | null;
			if (el?.closest('[data-dl-id], .dlrows, [data-testid="dl-listbox"]') && !el.closest('input, textarea, select, [contenteditable="true"]')) {
				e.preventDefault();
				picked = new Set(list.map((r) => r.id));
			}
			return;
		}
		if (e.key === 'Escape' && listEsc(choosing ? Math.max(1, picked.size) : 0, !!openId) === 'clear' && !(e.target as HTMLElement | null)?.closest('input, select, textarea, dialog, [role="dialog"], [role="menu"], [popover]')) {
			e.preventDefault();
			clearPicked();
			return;
		}
		if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp' && e.key !== 'Escape' && e.key !== 'Delete') return;
		const el = e.target as HTMLElement | null;
		if (!el || el.closest('input, select, textarea, [contenteditable="true"], [role="tab"], [role="separator"], dialog, [role="dialog"], [role="menu"], [popover]')) return;
		if (e.key === 'Escape') {
			if (listEsc(picked.size, !!openId) === 'close') {
				// Focus goes back to the pane's row, never to nowhere.
				const line = el.closest('.dpane') ? cols.listEl?.querySelector<HTMLElement>(`[data-dl-id="${openId}"] .dline`) : null;
				openId = 0;
				e.preventDefault();
				line?.focus();
			}
			return;
		}
		if (e.key === 'Delete') {
			if (el.closest('button, a')) return;
			if (pickedRows.length && onremovemany) {
				e.preventDefault();
				onremovemany(pickedRows, e.shiftKey);
				return;
			}
			const target = focusedRow();
			if (!target) return;
			e.preventDefault();
			if (mayRemove(target)) onremove(target, e.shiftKey);
			else toasts.push(t('downloads.list.cantRemove'), 'info', { body: t('downloads.list.notFromHere') });
			return;
		}
		if (!list.length) return;
		e.preventDefault();
		const from = focusedRow()?.id ?? openId;
		const i = list.findIndex((r) => r.id === from);
		const n = i < 0 ? 0 : Math.max(0, Math.min(list.length - 1, i + (e.key === 'ArrowDown' ? 1 : -1)));
		const r = list[n];
		openId = r.id;
		rowFocus = r.id;
		cols.reveal(n);
		tick().then(() => {
			const row = cols.grid?.querySelector<HTMLElement>(`[data-dl-id="${r.id}"] > .dline`);
			row?.focus({ preventScroll: true });
			row?.scrollIntoView({ block: 'nearest' });
		});
	}
	const small = (id: number) => () => cols.grid?.querySelector(`[data-dl-id="${id}"] > .dline .post`);
	const cols = createColumns({ isDone: () => isDone, list: () => list });
	// Select mode ends when the screen leaves phone width or watch mode starts.
	let wasPhone = false;
	$effect(() => {
		const p = cols.phone;
		if ((wasPhone && !p) || watch) untrack(() => (selecting = false));
		wasPhone = p;
	});
	// A click on a row toggles its details, except on the bin, a link, a control, or while selecting text.
	function rowClick(e: MouseEvent, id: number) {
		const t = e.target as HTMLElement;
		if (t.closest('button, a, input, label, .grip, [data-col="bin"]')) return;
		if (!watch && (e.ctrlKey || e.metaKey)) {
			e.preventDefault();
			pickOne(id);
			return;
		}
		if (!watch && e.shiftKey) {
			e.preventDefault();
			getSelection()?.removeAllRanges();
			pickTo(id);
			return;
		}
		if (!watch && cols.phone && choosing) {
			pickOne(id);
			return;
		}
		if ((getSelection()?.toString() ?? '').length > 0) return;
		anchor = id;
		toggle(id);
	}
	function rowKey(e: KeyboardEvent, id: number) {
		if (e.target !== e.currentTarget) return;
		if (e.key === ' ') {
			e.preventDefault();
			if (watch) return;
			if (e.shiftKey) pickTo(id);
			else pickOne(id);
			return;
		}
		if (e.key !== 'Enter') return;
		e.preventDefault();
		toggle(id);
		tick().then(() => document.querySelector<HTMLElement>('.dpane [role="tab"][aria-selected="true"]')?.focus());
	}
</script>
{#snippet header()}<DlHead {cols} {watch} {list} {picked} onall={() => (picked = new Set(list.map((r) => r.id)))} onclear={clearPicked} />{/snippet}
{#snippet pills()}
	{#each tally as c (c.key)}
		<div class="pw" class:on={on === c.key} class:leaf={on === c.key && !subOn} data-key={c.key}>
			<button type="button" role="tab" class="tab" class:zero={c.count === 0} aria-selected={on === c.key} tabindex={on === c.key ? 0 : -1} data-nav data-testid="rail-item" data-key={c.key} data-count={c.count} onclick={() => choose(c.key)}><span class="lb">{c.label}</span>{#if !loading && c.count > 0}<b class="n">{c.count}</b>{/if}</button>
		</div>
	{/each}
{/snippet}
<!-- The picked tab's own steps come after every tab (on a phone, on their own line), so opening them never moves a tab. -->
{#snippet steps()}
	{#each subs as x, i (x.key)}
		<button type="button" role="tab" class="stab" class:on={subOn === x.key} aria-selected={subOn === x.key} tabindex={(subOn ? subOn === x.key : i === 0) ? 0 : -1} data-nav onclick={() => chooseSub(x.key)} data-testid="dl-subseg-item" data-key={x.key} data-count={x.count}>{x.label}<b>{x.count}</b></button>
	{/each}
{/snippet}
<svelte:window onpointerdown={cols.outside} onkeydown={listKey} />
<div class="dlgrid" bind:this={cols.grid} style="--tpl: {cols.tpl}; --c-in: {cols.inner}px; --pi: {cols.posterW - 6}px; --lg: {cols.srcBig ? 24 : 18}px">
<div class="app" class:scrolled data-testid="dl-app" bind:this={cols.appEl} style="--app-h: {cols.appH}px">
<div class="strip hdr topbar" data-testid="dl-strip" use:registerPageTopbar>
	<div class="psearch" class:open={psOpen || !!dlScope.term} data-testid="dl-psearch">
		<button type="button" class="psb" aria-label={t('downloads.list.search')} aria-expanded={psOpen || !!dlScope.term} onclick={() => { psOpen = true; tick().then(() => psEl?.focus()); }} data-testid="dl-psearch-btn"><Icon name="search" size={16} /></button>
		{#if psOpen || dlScope.term}
			<input type="search" bind:this={psEl} bind:value={dlScope.term} placeholder={t('downloads.list.search')} aria-label={t('downloads.list.search')} onblur={() => { if (!dlScope.term) psOpen = false; }} onkeydown={(e) => { if (e.key === 'Escape') { e.preventDefault(); dlScope.term = ''; psOpen = false; } }} data-testid="dl-psearch-input" />
			{#if dlScope.term}<button type="button" class="psx" aria-label={t('downloads.list.clearSearch')} onclick={() => { dlScope.term = ''; psEl?.focus(); }}><Icon name="x" size={14} /></button>{/if}
		{/if}
	</div>
	<DlBar bind:kindOn bind:srcOn bind:trackOn bind:labelOn {labelOpts} filteredCount={rows.length} trackAll={bySource.length} trackHosts={trackHosts} {trackProblems} {trackBad} {kindCount} {srcCount} {sources} actions={barActs} {watch} bind:term={dlScope.term} shown={searched.length} total={typed.length} side={dlTop.collapsed} onside={() => dlTop.toggle()} searchKey={dlTop.searchKey} {allItems} tabsOn={deskBar} {statusSnip} />
</div>
<div class="body">
<div class="col" bind:this={colEl}>
<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="tabrow" data-testid="dl-tabrow" onkeydown={navKey}><div class="tabs" role="tablist" aria-label={t('downloads.list.status')}>{@render pills()}{#if deskBar && subs.length}<div class="subin" role="presentation" data-testid="dl-subseg">{@render steps()}</div>{/if}</div>{#if !deskBar}{@render statusEl(false, false)}{/if}</div>
{#if !deskBar && subs.length}<!-- svelte-ignore a11y_no_static_element_interactions --><div class="tabrow subrow" onkeydown={navKey}><div class="subin" role="tablist" aria-label={onTab?.label} data-testid="dl-subseg">{@render steps()}</div></div>{/if}
{#if labelChips.length}<div class="lchips" role="group" aria-label={t('downloads.bar.filters')} data-testid="dl-label-chips">{#each labelChips as c (c.k + c.key)}<Chip label={c.label} selected onclick={() => dropLabel(c.k, c.key)} onremove={() => dropLabel(c.k, c.key)} />{/each}</div>{/if}
<p class="qline" data-testid="dl-qline">{#if onlimit && !watch}<button type="button" class="qd qbtn" onclick={() => onlimit?.()} title={Number.isFinite(capNow) ? t('downloads.list.limitChange', { speed: `${bytes(capNow)}/s` }) : t('downloads.list.setLimit')} data-testid="dl-q-down"><span class="sr-only">{t('downloads.list.speedSr')} </span>↓ {bytes(sum.speed)}/s{#if Number.isFinite(capNow)}<span class="qcap"><Icon name="gauge" size={12} /><span class="sr-only">{t('downloads.list.limitSr')} </span>{bytes(capNow)}/s</span>{:else}<span class="sr-only">. {t('downloads.list.setLimit')}</span>{/if}</button>{:else}<span class="qd" data-testid="dl-q-down">↓ {bytes(sum.speed)}/s</span>{/if}{#if dls.freeAll.length}<span class="qs" aria-hidden="true">·</span><span class="qt" data-testid="dl-q-free">{t('downloads.list.free', { size: freeSize(Math.min(...dls.freeAll)) })}</span>{/if}{#if etaWords}<span class="qs" aria-hidden="true">·</span><span class="qt">{t('downloads.list.left', { time: etaWords })}</span>{/if}{#if reviewShown(watch, toReview)}<button type="button" class="qrv" onclick={openReview} data-testid="dl-q-review">{reviewWord(toReview)}</button>{/if}</p>
<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<div class="listbox" bind:this={cols.listEl} style="--selbar-h: {selShown ? selH : 0}px" onscroll={() => { nearEnd(); scrolled = (cols.listEl?.scrollTop ?? 0) > 0; }} data-testid="dl-listbox" use:overlayScroll={{ header: ".chead" }}>
{#if selShown}
	<DlSelBars bind:barH={selH} {pickedRows} {bulkRows} steer={STEER} {startT} {pauseT} {batchBusy} {steerable} {mayEdit} {runOn} {onbulk} {onsteer} {onretry} {onremovemany} onall={() => (picked = new Set(list.map((r) => r.id)))} onclear={clearPicked} />
{/if}
{#if list.length && !loading}
	<div class="tw" onscroll={cols.sync} data-testid="dl-tablebox"><div class="tin">
		{@render header()}
		<ul class="dlrows" class:vw={cols.windowed} bind:this={cols.ulEl} data-testid="dl-list" data-tab={on} data-rows={list.length} style={cols.windowed ? `padding-top: ${cols.padTop}px; padding-bottom: ${cols.padBottom}px` : undefined}>
			{#each cols.shownRows as r (r.id)}<DlRow {r} hist={inHistory(r)} {cols} {watch} {picked} {choosing} {openId} {tabRow} {importOf} {titles} {titlesReady} {rowMenu} onpickone={pickOne} onpickto={pickTo} onrowclick={rowClick} onrowkey={rowKey} onrowfocus={(id) => (rowFocus = id)} />{/each}
		</ul>
	</div></div>
{:else}
	<div class="tw" data-testid="dl-tablebox"><div class="tin">{@render header()}</div></div>
	<DlEmpty {loading} em={emptyOf(on, subOn, q, kindOn, tabs, srcOn, !rows.length && (labelled || !!trackKey))} left={restHere} onclear={() => (dlScope.term = '')} onall={() => { kindOn = ''; srcOn = ''; trackOn = ''; labelOn = { ...NO_LABELS }; }} />
{/if}
</div>
{#if openRow}
	<DlPane r={openRow} bind:paneOpen bind:openId tab={tabNow(openRow)} ontab={(id, t) => (xtabOn[id] = t)} {pane} {importOf} {titles} {titlesReady} {watch} {busy} {decisionsOf} {ondone} {onsearch} {onact} {onretry} {onremove} {mayEdit} {paneMenu} {maxPane} settings={changeOutside} />
{/if}
</div></div>
{#snippet morePop()}<DlMorePop {notes} {dls} {watch} held={deskBar && !watch ? to('/library/held') : ''} onlimit={deskBar && !watch ? onlimit : undefined} free={deskBar && dls.freeAll.length ? freeSize(Math.min(...dls.freeAll)) : ''} eta={deskBar ? etaWords : ''} />{/snippet}
{#snippet statusEl(bar: boolean, hs: boolean)}<DlStatus {bar} {hs} idle={sum.speed === 0 && upSum === 0} down="{bytes(sum.speed)}/s" up={noUp ? '' : `${bytes(upSum)}/s`} eta={etaWords} free={dls.freeAll.length ? freeSize(Math.min(...dls.freeAll)) : ''} today={dls.sumOf('day_down') ? bytes(dls.sumOf('day_down')) : ''} session={dls.sumOf('session_down') ? bytes(dls.sumOf('session_down')) : ''} review={reviewShown(watch, toReview)} onreview={openReview} more={morePop} limit={Number.isFinite(capNow) ? `${bytes(capNow)}/s` : ''} onlimit={watch ? undefined : onlimit} held={watch || bar ? '' : to('/library/held')} />{/snippet}
{#snippet statusSnip(hs: boolean)}{@render statusEl(true, hs)}{/snippet}
<div class="vh"><span data-testid="sb-health">{dls.health}</span></div>
</div>
<DlColumnPicker {cols} />
</div>
<style>
	.strip { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 22px; padding: 8px 0; margin-bottom: 10px; border-bottom: 1px solid var(--line); font: var(--t-callout); font-variant-numeric: tabular-nums; }
	.strip b { font-weight: 600; }
	.dlgrid { --gap: 6px; min-width: 0; }
	.tw { overflow-x: auto; overflow-y: hidden; max-width: 100%; }
	/* Muted text is mixed from the text colour to stay readable (4.5:1) on tinted rows. */
	.tin { min-width: var(--c-in); --text-muted: color-mix(in srgb, var(--text) 66%, var(--surface-2)); }
	.dlrows { list-style: none; margin: 0; padding: 0; border-top: 1px solid var(--line); }
	.qline { display: none; }
	:global(.chead) + .dlrows { border-top: 0; }
	.app { display: flex; flex-direction: column; height: var(--app-h, auto); min-height: 420px; min-width: 0; overflow: clip; }
	.body { display: grid; grid-template-columns: minmax(0, 1fr); grid-template-rows: minmax(0, 1fr); flex: 1 1 auto; min-height: 0; padding-top: 14px; }
	.listbox { --chead-h: 40px; min-width: 0; min-height: 0; overflow: auto; overscroll-behavior: contain; }
	.listbox .tw { overflow: visible; }
	.listbox :global(.chead) { position: sticky; top: 0; z-index: 4; background: color-mix(in srgb, var(--text) 3%, var(--surface-2)); }
	.hdr { flex: none; display: flex; flex-wrap: wrap; align-items: center; gap: 4px 12px; margin: 0; padding: 3px var(--dl-gutter); border-bottom: 1px solid transparent; background: var(--sidebar-bg); }
	.col { position: relative; display: flex; flex-direction: column; min-width: 0; min-height: 0; }
	.col > .listbox { flex: 1 1 auto; }
	.lchips { display: flex; flex-wrap: wrap; gap: 6px; padding: 6px var(--dl-gutter, 0) 6px; }
	.app { --dl-gutter: 10px; --dl-icon: 16px; --dl-icon-sm: 14px; }
	.app :global(svg.icon), .app :global(.ui-ibtn svg) { width: var(--dl-icon); height: var(--dl-icon); }
	.psearch { display: none; }
	.psb, .psx { display: grid; place-items: center; width: 32px; height: 32px; padding: 0; border: 0; border-radius: calc(8px * var(--radius-scale, 1)); background: none; color: var(--text); cursor: pointer; }
	.psb:hover, .psx:hover { background: var(--surface-3); }
	.psb:focus-visible, .psx:focus-visible, .psearch input:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	.psearch input { width: 150px; height: 30px; padding: 0 8px; border: 1px solid var(--line); border-radius: calc(8px * var(--radius-scale, 1)); background: var(--surface-2); color: var(--text); font: var(--t-footnote); }
	.tabrow { position: relative; z-index: 6; display: flex; flex: none; align-items: center; height: 44px; min-width: 0; padding: 0 var(--dl-gutter); overflow-x: auto; overflow-y: hidden; overscroll-behavior-x: contain; scrollbar-width: none; }
	.tabrow::-webkit-scrollbar { display: none; }
	.tabrow { container: tr / inline-size; }
	.vh { position: absolute; width: 1px; height: 1px; margin: -1px; padding: 0; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; border: 0; }
	.tabs { display: flex; flex: none; align-items: center; gap: 2px; width: max-content; height: 36px; box-sizing: border-box; padding: 2px; border-radius: var(--r-btn); background: var(--surface-2); box-shadow: 0 0 0 1px var(--line); }
	.pw { display: flex; align-items: center; flex: none; border-radius: calc(var(--r-btn) - 2px); background: transparent; transition: background-color 200ms var(--ease-out), box-shadow 200ms var(--ease-out); }
	.pw.on { background: var(--hl-bg); box-shadow: var(--hl-shadow, none); }
	.tab { display: inline-flex; align-items: center; flex: none; gap: 6px; height: 32px; padding: 0 12px; border: 0; border-radius: calc(var(--r-btn) - 2px); background: none; color: color-mix(in srgb, var(--text) 76%, var(--bg)); font: var(--t-footnote); white-space: nowrap; cursor: pointer; transition: color 200ms var(--ease-out); }
	.tab .n { color: inherit; font-weight: 600; font-variant-numeric: tabular-nums; }
	.tab:hover { color: var(--text); }
	.pw.on .tab { color: var(--hl-fg); }
	.tab:focus-visible, .stab:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	.subin { display: flex; align-items: center; gap: 2px; flex: none; white-space: nowrap; }
	.tabs .subin { padding-inline: 6px 2px; margin-inline-start: 4px; border-inline-start: 1px solid var(--hl-line); }
	.subrow { --hl-fg: var(--text); --hl-sub: var(--text-muted); }
	.stab { display: inline-flex; align-items: center; flex: none; gap: 6px; height: 26px; padding: 0 10px; border: 0; border-radius: calc(var(--r-btn) - 4px); background: none; color: var(--hl-sub); font: var(--t-footnote); white-space: nowrap; cursor: pointer; transition: background-color var(--dur-fast) var(--ease-out), color var(--dur-fast) var(--ease-out); }
	.stab b { color: inherit; font-weight: 600; font-variant-numeric: tabular-nums; }
	.stab:hover { color: var(--hl-fg); }
	.stab.on { background: color-mix(in srgb, var(--text) 12%, transparent); color: var(--text); }
	.pw.leaf .tab { background: none; color: var(--hl-fg); }
	.tabs { --hl-bg: var(--seg-thumb); --hl-fg: var(--text); --hl-shadow: none; --hl-line: var(--line-strong); --hl-sub: color-mix(in srgb, var(--text) 86%, var(--hl-bg)); --hl-sub-on-bg: var(--accent-soft); --hl-sub-on-fg: color-mix(in srgb, var(--accent-text) 85%, var(--text)); }
	/* Dark theme lightens the red words so they read on the grey pill. */
	:global(:root[data-theme='dark']) .tabs { --hl-sub-on-fg: color-mix(in srgb, var(--accent-text) 15%, var(--text)); }
	@media (prefers-color-scheme: dark) {
		:global(:root:not([data-theme='light'])) .tabs { --hl-sub-on-fg: color-mix(in srgb, var(--accent-text) 15%, var(--text)); }
	}
	@media (prefers-reduced-motion: reduce) {
		.pw, .tab, .stab { transition: none; }
	}
	.app { --r-poster: 4px; }
	@keyframes rowin { from { opacity: 0; transform: translateY(-4px); } }
	@keyframes tabin { from { opacity: 0; transform: translateY(4px); } }
	@keyframes fadein { from { opacity: 0; } }
	@media (max-width: 640px) {
		.dlgrid { --gap: 8px; --pi: 26px !important; }
		.tin { min-width: 0; }
	/* Phone: the status pills stay on one line and the row scrolls sideways; tighter pills fit all five at 390 px, and no label is faded or cut. */
	.tabrow { scroll-padding-inline: var(--dl-gutter); }
	.tabrow .tab { padding: 0 8px; gap: 4px; }
		.tabrow :global([data-testid='dl-stat']) { display: none; }
		.qline { display: flex; align-items: center; gap: 6px; min-height: 24px; margin: 0; padding: 2px var(--dl-gutter) 4px; color: var(--text-muted); font: 400 12px/16px var(--font-ui); font-variant-numeric: tabular-nums; white-space: nowrap; overflow: hidden; }
		.qline .qd { color: color-mix(in srgb, var(--ok) 45%, var(--text-muted)); font-weight: 600; }
		/* The speed on the phone status line opens the speed limit; the taller hit area keeps the line low. */
	.qbtn { position: relative; display: inline-flex; align-items: center; gap: 6px; min-height: 44px; margin: 0; padding: 0; border: 0; background: none; font: inherit; cursor: pointer; }
	.qbtn::after { content: ''; position: absolute; inset: 0 -8px; }
		.qline:has(.qbtn) { min-height: 48px; padding-top: 4px; padding-bottom: 0; }
		.qbtn:focus-visible { outline: none; border-radius: var(--r-sm); box-shadow: var(--focus-ring); }
		.qcap { display: inline-flex; align-items: center; gap: 3px; color: var(--text-muted); font-weight: 400; }
		.qline .qt { min-width: 0; overflow: hidden; text-overflow: ellipsis; } /* Free space and time left give way before the review pill. */
		.qrv { flex: none; margin-inline-start: auto; min-height: 24px; padding: 0 10px; border: 0; border-radius: var(--r-btn); background: color-mix(in srgb, var(--fail) 14%, transparent); color: var(--fail-text); font: 600 12px/1 var(--font-ui); } .qrv:focus-visible { outline: none; box-shadow: var(--focus-ring); }
		.listbox:has(:global(.psel)) .dlrows { padding-bottom: 140px; }
	.strip { gap: 4px 14px; }
	}
	@media (max-width: 640px) {
		.psearch { display: flex; flex: none; align-items: center; gap: 2px; }
		.hdr { grid-template-columns: minmax(0, 1fr); }
	}
	@media (min-width: 641px) {
		.tin { border: 1px solid var(--line-strong); border-radius: var(--r-card); background: var(--surface-2); box-shadow: var(--shadow-card); overflow: clip; }
		.listbox :global(.tin .chead) { background: color-mix(in srgb, var(--surface-3) 70%, var(--surface-2)); }
		/* The column headers stick below the selection toolbar, and a row scrolled into view stops below both. */
		.listbox { scroll-padding-top: calc(var(--chead-h) + var(--selbar-h, 0px)); }
		.listbox :global(.chead) { top: var(--selbar-h, 0px); }
	}
	/* Chrome drops its ::-webkit scrollbar rules once scrollbar-width or scrollbar-color is set, so those two are Firefox only. */
	@supports not selector(::-webkit-scrollbar) {
		.tw { scrollbar-width: thin; scrollbar-color: color-mix(in srgb, var(--text) 24%, transparent) transparent; }
		.tw:hover { scrollbar-color: color-mix(in srgb, var(--text) 38%, transparent) transparent; }
	}
	.tw::-webkit-scrollbar { width: 12px; height: 12px; background: transparent; }
	.tw::-webkit-scrollbar-track { margin: 4px; border: 3px solid transparent; border-radius: var(--r-card); background: color-mix(in srgb, var(--text) 6%, transparent) padding-box; }
	.tw::-webkit-scrollbar-corner { background: transparent; }
	.tw::-webkit-scrollbar-button { display: none; width: 0; height: 0; }
	.tw::-webkit-scrollbar-thumb { border: 3px solid transparent; border-radius: var(--r-card); background: color-mix(in srgb, var(--text) 26%, transparent) padding-box; }
	@media (min-width: 641px) {
		.app { --dl-gutter: 40px; }
		.hdr { padding-left: 36px; }
		/* The tabs and filter chips start at the table's edge; 1px keeps the tab group's outline. */
		.tabrow, .lchips { padding-inline: 1px; }
		.body { padding: 14px 40px 0; }
	.hdr { position: relative; z-index: 6; min-height: var(--topbar); box-sizing: border-box; padding-block: 0; border-bottom: 1px solid var(--line); }
	.hdr::before { content: ''; position: absolute; inset: 0; z-index: -1; pointer-events: none; -webkit-backdrop-filter: saturate(180%) blur(20px); backdrop-filter: saturate(180%) blur(20px); }
	.col { overflow: clip; border-radius: var(--r-card); }
		.col > .listbox { background: var(--surface-2); border-radius: var(--r-card) var(--r-card) 0 0; }
	.col .tin { border-color: transparent; box-shadow: none; }
	}
	.tw::-webkit-scrollbar-thumb:hover { background: color-mix(in srgb, var(--text) 40%, transparent) padding-box; }
	@media (max-width: 640px) {
		.tab, .stab { height: 32px; }
		.qrv { min-height: 32px; }
	}
	/* Touch phones get 44px targets; the hit area grows with an invisible ::after so nothing moves. */
	@media (max-width: 767px) and (pointer: coarse) {
		.tab, .stab { position: relative; }
		.tab::after, .stab::after { content: ''; position: absolute; inset: -10px 0; }
	}
	@media (max-width: 640px) and (pointer: coarse) {
		.tabrow { height: 45px; }
		.psb, .psx { position: relative; }
		.psb::after { content: ''; position: absolute; inset: -6px 0 -6px -6px; }
		.psearch:not(.open) .psb::after { right: -6px; }
		.psx::after { content: ''; position: absolute; inset: -6px -6px -6px 0; }
	}
</style>
