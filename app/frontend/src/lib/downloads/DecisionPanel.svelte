<script lang="ts">
	import { ask as askSure } from '#lib/ui/ask.svelte.ts';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	// Choices for a download that needs a decision: one reason, one primary fix, the rest under More, and the plan behind Why. A season pack or album gets the same shape for the whole pack.
	import Button from '#lib/ui/Button.svelte';
	import Menu, { type MenuItem } from '#lib/ui/Menu.svelte';
	import { decisionName, groupDecisions, manyWords, whyWords, type DecisionGroup } from './downloaders.ts';
	import { againLabel, importAgainBeside, retryMinutes, decisionFix, packImportAgain, reasonKind, reasonWords, type Fix } from './decision-fix.ts';
	import { packWaits, reasonLine } from './decision-reason.ts';
	import { refreshDecisions } from './decisions.svelte.ts';
	import { editionDecisionBody, readTags } from '../mediafiles/index.ts';
		import { to } from '../core/paths.ts';
	import { api, message } from '../core/api.ts';
	import { toasts } from '../core/toasts.svelte.ts';
	import { ago, bytes } from '../core/format.ts';
	import { type Decision, type DecisionCopy } from '../core/types.ts';
	import { session } from '../core/session.svelte.ts';
	import { plainReason } from '../core/plain.ts';

	// `compact` hides the title, which the Download details header already shows.
	// `onsearch` hears a slot's new search before its decision leaves the list, so its details can stay open meanwhile.
	let { items, ondone, onsearch, compact = false }: { items: Decision[]; ondone?: () => void; onsearch?: (slotID: number) => void; compact?: boolean } = $props();
	const groups = $derived(groupDecisions(items));
	const admin = $derived(session.can('settings'));
	// What is on disk beside what arrived, each as one line of facts.
	const sides = (d: Decision) => [['downloads.dp.onDisk', d.copy], ['downloads.dp.incoming', d.incoming]] as const;
	const facts = (x: DecisionCopy) =>
		[
			x.size ? bytes(x.size) : '',
			...readTags(x),
			...(x.read?.edition ?? []),
			x.runtime ? t('mediafiles.releaseSheet.minutes', { n: x.runtime }) : '',
			x.read?.group ? `-${x.read.group}` : ''
		]
			.filter(Boolean)
			.join(' · ');

	type Action = 'search' | 'turn_down' | 'stop';
	let busy = $state('');
	// The clock the Trying again line counts down on, moved each half minute.
	let now = $state(Date.now());
	$effect(() => {
		const id = setInterval(() => (now = Date.now()), 30_000);
		return () => clearInterval(id);
	});
	async function act(d: Decision, action: Action, pack = false, key = `slot-${d.slot_id}`) {
		const name = decisionName(d);
		const w = manyWords(d.kind);
		const whole = d.kind === 'artist' ? t('downloads.dp.artist') : t('downloads.noun.show');
		const episodes = pack ? t('downloads.dp.these', { many: w?.many ?? '' }) : w ? name : d.title;
		const ask = {
			search: '',
			turn_down: pack
				? t('downloads.dp.askPack', { release: d.release_name ?? t('downloads.dp.thePack', { pack: w?.pack ?? '' }), one: w?.one ?? '', many: w?.many ?? '' })
				: w
					? t('downloads.dp.askOne', { release: d.release_name ?? t('downloads.dp.lastRelease'), name, many: w.many })
					: t('downloads.dp.askPlain', { release: d.release_name ?? t('downloads.dp.lastRelease') }),
			stop: w
				? t('downloads.dp.stopMany', { episodes, each: pack ? t('downloads.dp.eachOfThem') : t('downloads.dp.thisOne', { one: w.one }), whole })
				: t('downloads.dp.stopPlain', { name, version: d.version })
		}[action];
		if (ask && !(await askSure(ask, action === 'stop' ? { yes: t('ui.ask.stop') } : {}))) return;
		busy = key;
		try {
			await api.post(`/needs-decision/${d.slot_id}/decide`, pack ? { action, pack: true } : { action });
			if (action !== 'stop') onsearch?.(d.slot_id);
			toasts.push({ search: t('downloads.dp.searchingAgain', { episodes }), turn_down: t('downloads.dp.searchingAgain', { episodes }), stop: t('downloads.dp.stopped', { episodes }) }[action], 'ok', action === 'turn_down' ? { body: t('downloads.dp.turnedDown') } : {});
			await refreshDecisions();
			ondone?.();
		} catch (e) {
			toasts.push(t('downloads.dp.saveFailed'), 'fail', { body: message(e) });
		} finally {
			busy = '';
		}
	}

	// Import this file: the person says the download's one video is this movie. A movie with a file swaps it; the old one goes to Recently deleted, or is deleted for good when Delete files at once is on.
	async function importFile(d: Decision, key: string) {
		const atOnce = d.has_copy && (await api.get<{ delete_at_once: boolean }>('/settings/files').then((r) => r.delete_at_once, () => false));
		const ask = d.has_copy ? (atOnce ? 'downloads.dp.askImportReplaceForGood' : 'downloads.dp.askImportReplace') : 'downloads.dp.askImport';
		if (!(await askSure(t(ask, { file: d.import_file ?? '', name: decisionName(d) }), { yes: t('ui.ask.import') }))) return;
		busy = key;
		try {
			await api.post(`/needs-decision/${d.slot_id}/decide`, { action: 'import', replace: d.has_copy });
			toasts.push(t('downloads.dp.imported', { name: decisionName(d) }), 'ok');
			await refreshDecisions();
			ondone?.();
		} catch (e) {
			toasts.push(t('downloads.dp.importFailed'), 'fail', { body: reasonWords(plainReason(message(e)).text) });
			await refreshDecisions();
		} finally {
			busy = '';
		}
	}

	// Replace it: the file HolyArrs did not place goes to Recently deleted and the download takes its place; it comes back if the import fails.
	// Keep the one there: a rescan links that file to the movie or episode, and nothing on disk changes.
	async function inTheWay(d: Decision, key: string, action: 'replace_in_the_way' | 'keep_in_the_way') {
		const replace = action === 'replace_in_the_way';
		if (replace && !(await askSure(t('downloads.dp.askReplaceInTheWay', { name: decisionName(d) }), { yes: t('downloads.dp.replaceIt') }))) return;
		busy = key;
		try {
			await api.post(`/needs-decision/${d.slot_id}/decide`, { action });
			toasts.push(t(replace ? 'downloads.dp.replacedInTheWay' : 'downloads.dp.keptInTheWay', { name: decisionName(d) }), 'ok');
			await refreshDecisions();
			ondone?.();
		} catch (e) {
			toasts.push(t('downloads.dp.importFailed'), 'fail', { body: reasonWords(plainReason(message(e)).text) });
			await refreshDecisions();
		} finally {
			busy = '';
		}
	}

	// Import again: the folder, the mount or the permission the reason names is fixed, so the same download is imported once more.
	async function importAgain(d: Decision, key: string) {
		busy = key;
		try {
			await api.post(`/downloads/${d.download_id}/import`);
			toasts.push(t('downloads.act.importQueued'), 'ok');
			await refreshDecisions();
			ondone?.();
		} catch (e) {
			toasts.push(t('downloads.dp.importFailed'), 'fail', { body: reasonWords(plainReason(message(e)).text) });
			await refreshDecisions();
		} finally {
			busy = '';
		}
	}

	const primary = (d: Decision): Fix => decisionFix(d);
	// Import files by hand, opened on the download's folder so its files can be matched.
	const byHandHref = (d: Decision) => to(`/library/import-files?path=${encodeURIComponent(d.import_folder ?? '')}`);
	const versionLabel = (d: Decision) => (d.versions > 1 ? t('downloads.dp.anotherVersion') : t('downloads.dp.addVersion'));
	// The general line of a way it waits, or the reason itself when that line would be wrong: a reason the server does not sort, or a Release that was not sent for something else than the title's tags.
	const whyLine = (d: Decision) => (d.reason && (d.why === 'other' || (d.why === 'not_sent' && !/^\s*not sent:/i.test(d.reason))) ? reasonLine(d) : whyWords(d));
	function more(d: Decision, key: string, fix: Fix): MenuItem[] {
		const out: MenuItem[] = [];
				if (d.import_file && fix !== 'import') out.push({ label: t('downloads.dp.importFile'), onselect: () => importFile(d, key) });
		if (d.import_folder && fix !== 'match') out.push({ label: t('downloads.dp.importByHand'), href: byHandHref(d) });
		if (fix !== 'search') out.push({ label: t('downloads.dp.searchAgain'), onselect: () => act(d, 'search', false, key) });
		if (fix !== 'hand') out.push({ label: t('downloads.dp.byHand'), href: to(`/library/${d.title_id}?tab=library&pick=1#h-rel`) });
		if (!manyWords(d.kind) && fix !== 'version') out.push({ label: versionLabel(d), href: to(`/library/${d.title_id}?tab=library#h-versions`) });
		if (d.release_id) out.push({ label: t('downloads.dp.addTurnedDown'), onselect: () => act(d, 'turn_down', false, key) });
		out.push({ label: t('downloads.dp.stopLooking'), destructive: true, onselect: () => act(d, 'stop', false, key) });
		out.push({ kind: 'separator' }, { label: t('downloads.dp.openTitle'), href: to(`/library/${d.title_id}`) });
		return out;
	}
	// When Import again leads, Search again for these stays here.
	function packMore(d: Decision, key: string, again = false): MenuItem[] {
		const w = manyWords(d.kind);
		return [
			...(again ? [{ label: t('downloads.dp.searchThese', { many: w?.many ?? '' }), onselect: () => act(d, 'search', true, key) }] : []),
			...(d.release_id ? [{ label: t('downloads.dp.addPackTurnedDown', { kind: w?.pack === w?.pack && d.kind === 'artist' ? t('downloads.dp.albumWord') : t('downloads.dp.pack') }), onselect: () => act(d, 'turn_down', true, key) }] : []),
			{ label: t('downloads.dp.stopThese', { many: w?.many ?? '' }), destructive: true, onselect: () => act(d, 'stop', true, key) },
			{ kind: 'separator' },
			{ label: t('downloads.dp.openTitle'), href: to(`/library/${d.title_id}`) }
		];
	}

	let whyOpen = $state<Record<string, boolean>>({});
	let editOpen = $state<Record<string, boolean>>({});
	let edition = $state<Record<string, string>>({});
	let edError = $state<Record<string, string>>({});
	let done = $state<Record<string, string>>({});
	// The server has no undo for an edition, so the status line is the only confirmation.
	async function saveEdition(e: SubmitEvent, d: Decision, key: string) {
		e.preventDefault();
		const v = edition[key]?.trim();
		if (!v || !d.download_id) return;
		busy = key;
		edError[key] = '';
		try {
			await api.put(`/downloads/${d.download_id}/edition`, editionDecisionBody(v));
			done[key] = t('downloads.dp.editionSet');
			await refreshDecisions();
			ondone?.();
		} catch (err) {
			edError[key] = plainReason(message(err)).text;
		} finally {
			busy = '';
		}
	}
</script>

{#snippet whyBtn(key: string)}
	<button class="whyb" type="button" aria-expanded={!!whyOpen[key]} aria-controls="why-{key}" onclick={() => (whyOpen[key] = !whyOpen[key])} data-testid="decision-why">{t('downloads.dp.why')}</button>
{/snippet}

{#snippet why(d: Decision, key: string, all: Decision[] = [d])}
	{@const r = d.reason ? plainReason(d.reason) : null}
	<div class="raw" id="why-{key}" hidden={!whyOpen[key]} data-testid="decision-why-box">
		{#each new Set(all.map(whyLine)) as line (line)}<p>{line}</p>{/each}
		{#if r && reasonKind(d) !== 'plain'}<p>{reasonWords(r.text)}</p>{/if}
		{#if d.has_copy}<p>{t('downloads.dp.hasCopy')}</p>{/if}
		{#if admin && d.release_name}<p class="mono">{t('downloads.dp.releaseColon', { name: d.release_name })}</p>{/if}
		{#if admin && r?.detail}<p class="mono">{r.detail}</p>{/if}
	</div>
{/snippet}

{#snippet one(d: Decision, key: string, showName: boolean)}
	{@const fix = primary(d)}
	{@const mins = retryMinutes(d.retry_at, now)}
	<div class="dec" data-testid="decision">
		<p class="line">
			{#if showName}<span class="one">{decisionName(d)}</span>{/if}
			<span class="why" data-testid="decision-reason">{reasonLine(d)}</span>
			<span class="sub">· {d.version} · {ago(d.since)}</span>
			{#if mins !== null}<span class="sub" data-testid="decision-retry">· {t('downloads.dp.retryIn', { count: mins })}</span>{/if}
		</p>
		{#if d.copy || d.incoming}
			<dl class="cmp" data-testid="decision-compare">
				{#each sides(d) as [label, side] (label)}
					{#if side}
						<div class="cmp-row">
							<dt>{t(label)}</dt>
							<dd>
								<span class="cmp-meta">{facts(side)}</span>
								{#if side.name}<span class="cmp-name mono">{side.name}</span>{/if}
							</dd>
						</div>
					{/if}
				{/each}
			</dl>
		{/if}
		{#if done[key]}
			<p class="state" role="status" data-testid="decision-done">{done[key]}</p>
		{:else}
			<div class="acts">
				{#if fix === 'edition'}
					<Button size="sm" variant="primary" aria-expanded={!!editOpen[key]} aria-controls="ed-form-{key}" onclick={() => (editOpen[key] = !editOpen[key])} data-testid="decision-fix">{t('downloads.dp.setEdition')}</Button>
				{:else if fix === 'version'}
					<Button size="sm" variant="primary" href={to(`/library/${d.title_id}?tab=library#h-versions`)} data-testid="decision-fix">{versionLabel(d)}</Button>
				{:else if fix === 'folder'}
					<Button size="sm" variant="primary" href={to('/settings/downloaders')} data-testid="decision-fix">{t('downloads.dp.openDownloaders')}</Button>
				{:else if fix === 'import'}
					<Button size="sm" variant="primary" onclick={() => importFile(d, key)} disabled={busy === key} busy={busy === key} data-testid="decision-fix">{t('downloads.dp.importFile')}</Button>
				{:else if fix === 'replace'}
					<Button size="sm" variant="primary" onclick={() => inTheWay(d, key, 'replace_in_the_way')} disabled={busy === key} busy={busy === key} data-testid="decision-fix">{t('downloads.dp.replaceIt')}</Button>
					<Button size="sm" onclick={() => inTheWay(d, key, 'keep_in_the_way')} disabled={busy === key} data-testid="decision-keep-there">{t('downloads.dp.keepThere')}</Button>
				{:else if fix === 'again'}
					<Button size="sm" variant="primary" onclick={() => importAgain(d, key)} disabled={busy === key || !!d.reading} busy={busy === key} data-testid="decision-fix">{againLabel(d)}</Button>
				{:else if fix === 'match'}
					<Button size="sm" variant="primary" href={byHandHref(d)} data-testid="decision-fix">{t('downloads.dp.importByHand')}</Button>
				{:else if fix === 'hand'}
					<Button size="sm" variant="primary" href={to(`/library/${d.title_id}?tab=library&pick=1#h-rel`)} data-testid="decision-fix">{t('downloads.dp.byHand')}</Button>
				{:else}
					<Button size="sm" variant="primary" onclick={() => act(d, 'search', false, key)} disabled={busy === key} busy={busy === key} data-testid="decision-fix">{t('downloads.dp.searchAgain')}</Button>
				{/if}
				{#if importAgainBeside(d, fix)}
					<Button size="sm" onclick={() => importAgain(d, key)} disabled={busy === key || !!d.reading} busy={busy === key} data-testid="decision-again">{againLabel(d)}</Button>
				{/if}
				<Menu label={t('downloads.dp.moreChoices')} variant="button" text={t('downloads.dp.more')} icon="chevronDown" items={more(d, key, fix)} width={240} align="start" />
				{@render whyBtn(key)}
			</div>
			{#if fix === 'edition' && editOpen[key]}
				<form class="ed" id="ed-form-{key}" onsubmit={(e) => saveEdition(e, d, key)} data-testid="edition-decision">
					<label class="sr-only" for="ed-{key}">{t('downloads.dp.edition')}</label>
					<input id="ed-{key}" class="input" bind:value={edition[key]} maxlength="80" required placeholder={t('downloads.dp.editionPh')} />
					<Button size="sm" variant="primary" type="submit" disabled={!edition[key]?.trim() || busy === key} busy={busy === key}>{t('downloads.dp.saveTry')}</Button>
				</form>
				{#if edError[key]}<p class="err" role="alert">{edError[key]}</p>{/if}
			{/if}
		{/if}
		{@render why(d, key)}
	</div>
{/snippet}

<section class="decide" class:compact aria-label={t('downloads.status.review')} data-testid="decision-panel">
	{#each groups as g (g.key)}
		{@const d = g.lead}
		{#if g.pack}
			{@const w = manyWords(d.kind)}
			{@const again = packImportAgain(g.items)}
			{@const pair = again && decisionFix(d) === 'folder'}
			<div class="dec" data-testid="decision-pack">
				<p class="line"><span class="why">{packWaits(g.items)}.</span> <span class="sub">· {d.kind === 'artist' ? t('downloads.hp.album') : t('downloads.dp.seasonPack')} · {ago(d.since)}</span></p>
				<div class="acts">
					{#if pair}<Button size="sm" variant="primary" href={to('/settings/downloaders')}>{t('downloads.dp.openDownloaders')}</Button>{/if}
					{#if again}
						<Button size="sm" variant={pair ? undefined : 'primary'} onclick={() => importAgain(d, g.key)} disabled={busy === g.key || g.items.some((x) => x.reading)} busy={busy === g.key} data-testid="decision-pack-fix">{againLabel(d)}</Button>
					{:else}
						<Button size="sm" variant="primary" onclick={() => act(d, 'search', true, g.key)} disabled={busy === g.key} busy={busy === g.key} data-testid="decision-pack-fix">{t('downloads.dp.searchThese', { many: w?.many ?? '' })}</Button>
					{/if}
					<Menu label={t('downloads.dp.moreChoices')} variant="button" text={t('downloads.dp.more')} icon="chevronDown" items={packMore(d, g.key, again)} width={260} align="start" />
					{@render whyBtn(g.key)}
				</div>
				{@render why(d, g.key, g.items)}
				<ul class="subs">
					{#each g.items as x (x.slot_id)}<li>{@render one(x, `slot-${x.slot_id}`, true)}</li>{/each}
				</ul>
			</div>
		{:else}
			{@render one(d, g.key, !compact)}
		{/if}
	{/each}
</section>

<style>
	.decide { display: flex; flex-direction: column; gap: 12px; padding-top: 12px; border-top: 1px solid var(--line); }
	.compact { gap: 10px; padding-top: 0; border-top: 0; }
	.dec { display: flex; flex-direction: column; gap: 6px; min-width: 0; padding-left: 10px; box-shadow: inset 3px 0 0 var(--wait); }
	.line { font: var(--t-subhead); overflow-wrap: anywhere; }
	.one { font-weight: 600; margin-right: 6px; }
	.sub { color: var(--text-muted); }
	.acts { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
	.whyb { min-height: 32px; padding: 0 8px; border: 0; background: none; color: var(--text-muted); font: var(--t-footnote); cursor: pointer; border-radius: var(--r-sm); }
	.whyb:hover, .whyb[aria-expanded='true'] { color: var(--text); }
	.whyb:hover { text-decoration: underline; text-underline-offset: 3px; }
	.whyb:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	.raw { display: grid; gap: 4px; padding: 8px 10px; border-radius: var(--r-btn); background: var(--surface-2); color: var(--text-muted); font: var(--t-footnote); overflow-wrap: anywhere; }
	.raw[hidden] { display: none; }
	.mono { font-family: var(--font-mono); }
	.cmp { display: grid; gap: 4px; margin: 0; padding: 8px 10px; border-radius: var(--r-btn); background: var(--surface-2); font: var(--t-footnote); }
	.cmp-row { display: grid; grid-template-columns: 84px minmax(0, 1fr); gap: 8px; align-items: baseline; }
	.cmp-row dt { color: var(--text-muted); font-weight: 600; }
	.cmp-row dd { margin: 0; display: grid; gap: 2px; min-width: 0; }
	.cmp-meta { color: var(--text); font-weight: 500; }
	.cmp-name { color: var(--text-muted); overflow-wrap: anywhere; }
	.ed { display: flex; flex-wrap: wrap; gap: 6px; align-items: center; }
	.ed .input { flex: 1 1 180px; min-width: 0; height: 32px; }
	.err { color: var(--fail-text); font: var(--t-footnote); }
	.state { color: var(--text-muted); font: var(--t-subhead); font-weight: 600; }
	.sr-only { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }
	.subs { list-style: none; padding: 0; margin: 0; display: grid; gap: 10px; }
	.subs > li { padding-top: 10px; border-top: 1px solid var(--line); min-width: 0; }
	.subs .dec { box-shadow: none; padding-left: 0; }
</style>
