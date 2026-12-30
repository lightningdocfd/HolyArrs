<script lang="ts">
	// What an installed plugin may reach that the owner chooses: a real folder for each folder it asks for, hosts of the owner's own
	// (Tailscale: a self-hosted Headscale; a bot-check plugin: their FlareSolverr; a subtitle site plugin: their Whisper server), and the OK for an update
	// that asks for more. Nothing is granted until saved.
	import { untrack } from 'svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import Button from '#lib/ui/Button.svelte';
	import Icon from '#lib/ui/Icon.svelte';
	import { api } from '#lib/core/api.ts';
	import { plainMessage as message } from '#lib/core/settings.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import { approveSnapshot, folderChoices, folderLabel, needLabel, scopeWarnings, takesOwnerHosts } from './view.ts';
	import type { Plugin, PluginResources } from './types.ts';

	let { p, reload }: { p: Plugin; reload: () => Promise<void> } = $props();
	// Older lists sent plain names; a plain name is a read-only folder.
	const folders = $derived((p.access?.folders ?? []).map((f) => (typeof f === 'string' ? { name: f, mode: 'read' as const } : f)));
	const needs = $derived(p.needs_approval ?? []);
	const warns = $derived(scopeWarnings(p.scope_groups));
	const ownHosts = $derived(takesOwnerHosts(p));
	// An import-check plugin: the owner chooses what happens when it cannot answer.
	const checksImports = $derived(!!p.access?.actions?.includes('sources.import-check'));
	let hold = $state(false);
	// The select's answer for each folder: a Library path, an empty choice, or the typed path; the typed boxes live apart.
	const other = '#other';
	let picks = $state<Record<string, string>>({});
	let typed = $state<Record<string, string>>({});
	// Folders the plugin may want but does not need stay folded away until the owner adds one.
	let added = $state<Record<string, boolean>>({});
	let library = $state<{ label?: string; path: string }[]>([]);
	let hosts = $state('');
	let busy = $state(false);
	// What was loaded or last saved, so Save turns red only once something changed, as on the pages with a save bar.
	let saved = $state('');
	// The owner's caps for this plugin; an empty box keeps what it asks for, shown in grey as far as the server has it.
	const limitKeys = [['memory_mib', 'plugins.limitMemory'], ['cpus', 'plugins.limitCpus'], ['processes', 'plugins.limitProcesses'], ['open_files', 'plugins.limitOpenFiles']] as const;
	let limits = $state<Record<string, string>>({});
	// The Library's folders are the ones worth offering; if the list cannot be read, every box stays free text.
	$effect(() => {
		let live = true;
		api.get<{ library_folders: { label?: string; path: string }[] }>('/library-folders').then(
			(r) => {
				if (live) library = r.library_folders ?? [];
			},
			() => {}
		);
		return () => {
			live = false;
		};
	});
	// The plugin list is read again while this form is open: only another saved answer refills it, so choices not saved yet stay.
	const stored = $derived(JSON.stringify([p.id, folders.map((f) => [f.name, p.grants?.[f.name]?.path]), p.owner_hosts, p.import_check_hold, p.owner_limits, library]));
	// With the Library's folders in hand the owner picks one, and a grant already saved shows as the path it is; without them every box stays free text.
	$effect(() => {
		void stored;
		untrack(fill);
	});
	function fill() {
		const next: Record<string, string> = {};
		const boxes: Record<string, string> = {};
		for (const f of folders) {
			const granted = p.grants?.[f.name]?.path ?? '';
			next[f.name] = library.length ? granted : '';
			boxes[f.name] = library.length ? '' : granted;
		}
		picks = next;
		typed = boxes;
		hosts = (p.owner_hosts ?? []).join(', ');
		hold = !!p.import_check_hold;
		limits = Object.fromEntries(limitKeys.map(([k]) => [k, String(p.owner_limits?.[k] ?? '')]));
		saved = snapshot();
	}
	const value = (name: string) => (picks[name] === other ? (typed[name] ?? '') : (picks[name] ?? ''));
	const snapshot = () => approveSnapshot(folders.map((f) => value(f.name)), ownHosts ? hosts : '', checksImports && hold, limitKeys.map(([k]) => limits[k] ?? ''));
	const dirty = $derived(saved !== '' && snapshot() !== saved);
	const missing = $derived(folders.some((f) => f.required && !value(f.name).trim()));
	// Required folders and folders that already have a grant stay on screen; optional ones wait behind Add folder.
	const open = $derived(folders.filter((f) => f.required || p.grants?.[f.name]?.path || added[f.name]));
	const spare = $derived(folders.filter((f) => !f.required && !p.grants?.[f.name]?.path && !added[f.name]));
	function addAll() {
		added = Object.fromEntries(folders.map((f) => [f.name, true]));
	}
	const shown = $derived(!!p.installed);

	async function save() {
		if (busy || missing) return;
		busy = true;
		// What this save sends; a box changed while it is on the way stays unsaved.
		const sent = snapshot();
		const was = p;
		let ok = false;
		try {
			// Every folder is sent, so a cleared one is cleared on the server rather than left as it was.
			const chosen = Object.fromEntries(folders.map((f) => [f.name, value(f.name)]));
			const body: { folders: Record<string, string>; owner_hosts?: string[]; limits?: PluginResources; import_check_hold?: boolean } = { folders: chosen };
			if (checksImports) body.import_check_hold = hold;
			if (ownHosts) body.owner_hosts = hosts.split(/[\s,]+/).filter(Boolean);
			const own: PluginResources = {};
			for (const [k] of limitKeys) {
				const n = Number.parseInt(limits[k] ?? '', 10);
				if (n > 0) own[k] = n;
			}
			body.limits = own;
			await api.post(`/plugins/${encodeURIComponent(p.id)}/approve`, body);
			saved = sent;
			ok = true;
			toasts.push(t('plugins.accessSaved'), 'ok');
		} catch (e) {
			toasts.push(t('plugins.accessFailed'), 'fail', { body: message(e) });
		} finally {
			await reload();
			// The boxes show what the server kept (it tidies hosts and drops a limit of 0), unless the list could not be read.
			if (ok && p !== was && snapshot() === sent) fill();
			busy = false;
		}
	}
</script>

{#if shown}
	<section class="approve" data-testid="plugin-approve" aria-labelledby={`approve-${p.id}`}>
		<div class="head">
			<h3 id={`approve-${p.id}`}>{t('plugins.accessTitle')}</h3>
			{#if needs.length}
				<p class="small need" role="status"><Icon name="info" size={15} /><span>{t('plugins.accessNeeded')}</span></p>
				<ul class="nchips xs">{#each needs as n (n)}<li class="nchip" dir="auto" title={needLabel(n, p)}><Icon name="plus" size={12} /><span class="nt">{needLabel(n, p)}</span></li>{/each}</ul>
			{/if}
		</div>
		<!-- The red warnings (network.forward and the like) show where the access is approved too, not only in the details. -->
		{#each warns as w (w)}<p class="small warn" role="note" data-testid="approve-warning"><Icon name="alert" size={15} /><span>{w}</span></p>{/each}
		{#if folders.length || ownHosts}<div class="boxes">
		{#each open as f (f.name)}
			{@const paths = folderChoices(library, picks[f.name] === other ? '' : (picks[f.name] ?? ''))}
			<div class="row">
				<label class="small lab" for={`folder-${p.id}-${f.name}`}>{folderLabel(f)}</label>
				{#if f.why}<span class="xs muted why">{t('plugins.folderWhy', { why: f.why })}</span>{/if}
				{#if library.length}
					<select class="input" id={`folder-${p.id}-${f.name}`} dir="ltr" bind:value={picks[f.name]} data-testid={`plugin-folder-${f.name}`}>
						<option value="">{t('plugins.folderChoose')}</option>
						{#each paths as c (c.path)}<option value={c.path}>{c.label}</option>{/each}
						<option value={other}>{t('plugins.folderOther')}</option>
					</select>
					{#if picks[f.name] === other}
						<input class="input" type="text" dir="ltr" spellcheck="false" autocomplete="off" placeholder={`/data/${f.name}`} aria-label={t('plugins.folderOther')} bind:value={typed[f.name]} data-testid={`plugin-folder-${f.name}-path`} />
					{/if}
				{:else}
					<input class="input" type="text" dir="ltr" spellcheck="false" autocomplete="off" placeholder={`/data/${f.name}`} aria-label={folderLabel(f)} bind:value={typed[f.name]} data-testid={`plugin-folder-${f.name}`} />
				{/if}
			</div>
		{/each}
		{#if spare.length}
			<div class="row add"><Button icon="plus" onclick={addAll} data-testid="plugin-folder-add">{t('plugins.folderAdd')}</Button></div>
		{/if}
		{#if ownHosts}
			<label class="row wide">
				<span class="small lab">{t('plugins.ownerHosts')}<span class="xs muted"> · {t('plugins.ownerHostsHelp')}</span></span>
				<input class="input" type="text" dir="ltr" spellcheck="false" autocomplete="off" placeholder={p.id === 'tailscale' ? 'headscale.example.com:8080' : p.access?.actions?.includes('sources.subtitles') ? 'whisper:9000' : p.access?.actions?.includes('sources.botcheck') ? 'flaresolverr:8191' : 'server:port'} bind:value={hosts} data-testid="plugin-owner-hosts" />
			</label>
		{/if}
		</div>{/if}
		{#if checksImports}
			<label class="switch" data-testid="plugin-import-check-hold">
				<input type="checkbox" bind:checked={hold} />
				<span class="sw" aria-hidden="true"></span>
				<span class="hold"><span class="small">{t('plugins.importCheckHold')}</span><span class="xs muted">{t('plugins.importCheckHoldHelp')}</span></span>
			</label>
		{/if}
		<fieldset class="limits boxes">
			<legend class="small lab">{t('plugins.limitsTitle')}</legend>
			{#each limitKeys as [k, label] (k)}
				<label class="row lim">
					<span class="small lab">{t(label)}</span>
					<input class="input" type="number" inputmode="numeric" min="1" dir="ltr" placeholder={String(p.default_limits?.[k] ?? '')} bind:value={limits[k]} data-testid={`plugin-limit-${k}`} />
				</label>
			{/each}
			{#if p.installed}
			<div class="acts">
				<Button variant={needs.length || dirty ? 'primary' : 'secondary'} busy={busy} disabled={busy || missing} onclick={save} data-testid="plugin-approve-save">{missing ? t('plugins.chooseFolders') : needs.length ? t('plugins.accessApprove') : t('plugins.accessSave')}</Button>
			</div>
		{/if}
		</fieldset>
		{#if p.blocked_count}<p class="xs muted" data-testid="plugin-blocked">{t('plugins.blockedCount', { n: p.blocked_count })}</p>{/if}
	</section>
{/if}

<style>
	/* A card like About and Can access: chips for the new access, then one even grid of boxes (folders and limits), Approve at the end. */
	.approve { grid-column: 1 / -1; display: grid; gap: 10px; min-width: 0; }
	.approve h3 { margin: 0; font-size: 12px; font-weight: 600; color: var(--text-muted); letter-spacing: normal; }
	.need { display: flex; gap: var(--s-2); align-items: flex-start; margin: 0; color: var(--wait); }
	.need :global(svg) { flex: none; margin-top: 2px; }
	.nchips { display: flex; flex-wrap: wrap; gap: 6px; margin: 0; padding: 0; list-style: none; }
	.nchip { flex: 0 1 auto; min-width: 0; display: inline-flex; align-items: center; gap: 4px; max-width: 100%; padding: 3px 10px 3px 8px; border-radius: var(--r-pill); background: var(--surface-2); box-shadow: 0 0 0 1px var(--line); }
	.boxes { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(120px, 100%), 1fr)); gap: 8px; min-width: 0; margin: 0; padding: 0; border: 0; }
	.limits legend { grid-column: 1 / -1; padding: 0; margin-bottom: 4px; font-size: 12px; font-weight: 600; color: var(--text-muted); }
	.limits legend.lab { font-size: 12px; }
	.row { display: grid; gap: 4px; align-content: start; min-width: 0; }
	/* The whole line: one number box's column is too narrow for the button's words. */
	.add { grid-column: 1 / -1; justify-items: start; }
	/* The own-server box spans the card so its example address shows in full. */
	.wide { grid-column: 1 / -1; }
	.lab { font-size: 12px; overflow-wrap: anywhere; }
	.why { overflow-wrap: anywhere; }
	.row .input { width: 100%; min-width: 0; height: 36px; min-height: 36px; box-sizing: border-box; font-size: 13px; }
	/* Limits: four boxes and Save on one line across the card; labels wrap only between words; 2x2 when the card is narrow. */
	.approve { container-type: inline-size; }
	.limits { grid-template-columns: repeat(4, minmax(0, 1fr)); align-items: end; }
	.limits:has(.acts) { grid-template-columns: repeat(4, minmax(0, 1fr)) auto; }
	.lim .lab { overflow-wrap: normal; }
	.acts { display: flex; align-items: flex-end; justify-content: flex-end; min-width: 0; }
	@container (max-width: 460px) {
		.limits, .limits:has(.acts) { grid-template-columns: repeat(2, minmax(0, 1fr)); }
		.acts { grid-column: 1 / -1; }
	}
	/* No folders to choose: no empty row (Svelte leaves text in it, so :empty never matches). */
	.approve > .boxes:not(:has(*)) { display: none; }
	.nchip { list-style: none; }
	.nchip :global(svg) { flex: none; }
	/* Requested access is never cut short: a long host wraps instead of ending in an ellipsis. */
	.nt { min-width: 0; overflow-wrap: anywhere; }
	/* The heading, the notice and the new access share one line while they fit, then wrap. */
	.head { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 12px; min-width: 0; }
	.warn { display: flex; gap: var(--s-2); align-items: flex-start; margin: 0; color: var(--fail-text, var(--fail)); }
	.warn :global(svg) { flex: none; margin-top: 2px; }
	/* The hold switch: its name, and under it what it does. */
	.hold { display: grid; gap: 2px; min-width: 0; }
</style>
