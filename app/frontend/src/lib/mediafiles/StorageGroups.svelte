<!-- Settings: storage groups, turned on here (off at the start: nothing below shows). Library folders put together so a new title with no folder of its own lands in the first group, by priority, that has room, picked by the group's strategy. A pick by hand always wins; titles already in the Library stay where they are. -->
<script lang="ts">
	import { onMount } from 'svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { api, message } from '#lib/core/api.ts';
	import { bytes } from '#lib/core/format.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import Badge from '#lib/ui/Badge.svelte';
	import Button from '#lib/ui/Button.svelte';
	import Field from '#lib/ui/Field.svelte';
	import Icon, { type IconName } from '#lib/ui/Icon.svelte';
	import IconButton from '#lib/ui/IconButton.svelte';
	import SegmentedControl from '#lib/ui/SegmentedControl.svelte';
	import Sheet from '#lib/ui/Sheet.svelte';
	import { formOpenings } from '#lib/ui/sheet-form.ts';
	import { ask } from '#lib/ui/ask.svelte.ts';
	import { kindIcon, kindWord } from './folder-card.ts';
	import { draftOfGroup, emptyGroup, groupBody, moveId, moveWithin, openTab, kindTabs, otherGroupOf, strategies, strategyHint, strategyWord, type GroupDraft, type PlaceView, type StorageGroup, type StorageGroupList } from './storage-groups.ts';

	type Folder = { id: number; kind: string; label: string; path: string; look_only?: boolean };
	let { folders = [], canEdit = false }: { folders?: Folder[]; canEdit?: boolean } = $props();

	let groups = $state<StorageGroup[] | null>(null);
	// Storage groups are turned on; off, only the switch shows.
	let on = $state(false);
	let switching = $state(false);
	let moving = $state(false);
	let places = $state<Record<string, PlaceView>>({});
	let error = $state('');
	let editing = $state<StorageGroup | null>(null);
	let draft = $state<GroupDraft>(emptyGroup());
	let open = $state(false);
	let saving = $state(false);
	const forms = formOpenings(() => open, () => draft);
	// The kind whose folders the editor shows; each kind gets its own tab so a long list of drives stays short.
	let picked = $state('movie');

	const byID = $derived(new Map(folders.map((f) => [f.id, f])));
	// Look-only folders never take a new title, so they cannot join a group.
	const choosable = $derived(folders.filter((f) => !f.look_only));
	const kinds = $derived(['movie', 'show', 'music'].filter((k) => folders.some((f) => f.kind === k && !f.look_only)));
	const kindOf = (id: number) => byID.get(id)?.kind ?? '';
	const tabs = $derived(kindTabs(kinds, draft.folders, kindOf, kindWord));
	// A tab whose last folder went away (removed in another window) falls back to one that still has folders.
	const tab = $derived(openTab(kinds, draft.folders, kindOf, picked));
	const tabFolders = $derived(choosable.filter((f) => f.kind === tab));
	const tabOrder = $derived(draft.folders.filter((id) => kindOf(id) === tab));
	// One mark per way of picking: the drive with the most room, the fullest gauge, taking turns, or a person choosing.
	const strategyIcon = (s: string): IconName => (s === 'most_free_percent' ? 'gauge' : s === 'round_robin' ? 'replay' : s === 'manual' ? 'user' : 'drive');
	const folderName = (id: number) => { const f = byID.get(id); return f ? f.label || f.path : `#${id}`; };

	onMount(() => void load());

	async function load() {
		try {
			show(await api.get<StorageGroupList>('/storage-groups'));
			error = '';
			if (on) await loadPlaces();
		} catch (e) {
			error = message(e);
		}
	}

	function show(l: StorageGroupList) {
		on = l.on;
		groups = l.storage_groups;
	}

	async function flip(next: boolean) {
		switching = true;
		try {
			show(await api.put<StorageGroupList>('/storage-groups', { on: next }));
			if (on) await loadPlaces();
		} catch (e) {
			toasts.push(t('mediafiles.storage.saveFailed'), 'fail', { body: message(e) });
		} finally {
			switching = false;
		}
	}

	// Moves a group one place up or down in the order the groups are tried in.
	async function move(g: StorageGroup, by: -1 | 1) {
		if (!groups) return;
		moving = true;
		try {
			show(await api.put<StorageGroupList>('/storage-groups', { order: moveId(groups.map((x) => x.id), g.id, by) }));
			await loadPlaces();
		} catch (e) {
			toasts.push(t('mediafiles.storage.saveFailed'), 'fail', { body: message(e) });
		} finally {
			moving = false;
		}
	}

	// Where a new title of each kind would go now; a kind that cannot be read is left out.
	async function loadPlaces() {
		const out: Record<string, PlaceView> = {};
		await Promise.all(kinds.map(async (k) => {
			try {
				out[k] = await api.get<PlaceView>(`/storage-groups/place?kind=${k}`);
			} catch {
				// The groups still show without the line.
			}
		}));
		places = out;
	}

	function openNew() {
		forms.opened();
		saving = false;
		editing = null;
		draft = emptyGroup();
		picked = openTab(kinds, [], kindOf);
		open = true;
	}

	function openEdit(g: StorageGroup) {
		forms.opened();
		saving = false;
		editing = g;
		draft = draftOfGroup(g);
		picked = openTab(kinds, draft.folders, kindOf);
		open = true;
	}

	function toggleFolder(id: number, on: boolean) {
		draft.folders = on ? [...draft.folders, id] : draft.folders.filter((x) => x !== id);
	}

	async function save() {
		saving = true;
		const sent = forms.sent();
		const id = editing?.id;
		try {
			if (editing) await api.put(`/storage-groups/${editing.id}`, groupBody(draft));
			else await api.post('/storage-groups', groupBody(draft));
			if (sent.shown()) open = false;
			toasts.push(t('mediafiles.storage.saved'), 'ok');
			await load();
			// The same one opened again before the answer: show what was saved, not what was there before.
			const now = groups?.find((g) => g.id === id);
			if (now && !saving && editing?.id === now.id && sent.reopened()) openEdit(now);
		} catch (e) {
			toasts.push(t('mediafiles.storage.saveFailed'), 'fail', { body: message(e) });
		} finally {
			if (sent.latest()) saving = false;
		}
	}

	async function setOn(g: StorageGroup, enabled: boolean) {
		try {
			await api.put(`/storage-groups/${g.id}`, { enabled });
			await load();
		} catch (e) {
			toasts.push(t('mediafiles.storage.saveFailed'), 'fail', { body: message(e) });
		}
	}

	async function remove(g: StorageGroup) {
		if (!(await ask(t('mediafiles.storage.removeAsk', { name: g.name }), { yes: t('mediafiles.storage.remove'), danger: true }))) return;
		try {
			await api.del(`/storage-groups/${g.id}`);
			await load();
		} catch (e) {
			toasts.push(t('mediafiles.storage.saveFailed'), 'fail', { body: message(e) });
		}
	}

	function placeLine(p: PlaceView): string {
		if (!p.grouped) return t('mediafiles.storage.placeFirst');
		if (p.library_folder) return t('mediafiles.storage.placeFolder', { folder: p.library_folder.label || p.library_folder.path, group: p.group ?? '' });
		if (p.choices.length) return t('mediafiles.storage.placePick', { group: p.group ?? '' });
		return t('mediafiles.storage.placeNone');
	}
</script>

<div class="groups" data-testid="storage-groups">
	{#if error}<p class="form-error" role="alert">{error}</p>{/if}
	{#if groups}
		<label class="checkline">
			<input type="checkbox" checked={on} disabled={!canEdit || switching} onchange={(e) => { e.currentTarget.checked = on; void flip(!on); }} data-testid="storage-on" />
			<span><b>{t('mediafiles.storage.useLabel')}</b><br /><span class="hint">{t('mediafiles.storage.useHint')}</span></span>
		</label>
	{/if}
	{#if groups && on}
		<!-- Add sits above the groups, as Add a folder sits above the folders. -->
		{#if canEdit}<div class="add"><Button icon="plus" onclick={openNew} data-testid="storage-add">{t('mediafiles.storage.add')}</Button></div>{/if}
		{#if groups.length}
			<ul class="list">
				{#each groups as g, i (g.id)}
					<li class="group" class:off={!g.enabled} data-testid="storage-group">
						<div class="head">
							<span class="si" aria-hidden="true"><Icon name={strategyIcon(g.strategy)} size={18} /></span>
							<b class="name">{g.name}</b>
							<div class="place">
								<!-- The place in the order is a plain label; a turned-off group shows the status pill. -->
								{#if g.enabled}<Badge label={t('mediafiles.storage.priority', { n: i + 1 })} />{:else}<span class="chip">{t('mediafiles.storage.off')}</span>{/if}
								{#if canEdit && groups.length > 1}
									<IconButton icon="chevronUp" size="sm" label={t('mediafiles.storage.up')} disabled={i === 0 || moving} onclick={() => move(g, -1)} data-testid="storage-group-up" />
									<IconButton icon="chevronDown" size="sm" label={t('mediafiles.storage.down')} disabled={i === groups.length - 1 || moving} onclick={() => move(g, 1)} data-testid="storage-group-down" />
								{/if}
							</div>
						</div>
						<!-- How a folder is picked, on a line of its own so it never wraps beside the buttons. -->
						<span class="how">{strategyWord(g.strategy)}{#if g.min_free_space > 0}{' · '}{t('mediafiles.storage.keeps', { size: bytes(g.min_free_space) })}{/if}</span>
						<!-- The folders in their order, which round robin and ties follow. -->
						{#if g.library_folder_ids.length}
							<ol class="members">
								{#each g.library_folder_ids as id (id)}<li title={byID.get(id)?.path}><Icon name={kindIcon(kindOf(id))} size={14} /><span>{folderName(id)}</span></li>{/each}
							</ol>
						{:else}
							<p class="empty">{t('mediafiles.storage.noFolders')}</p>
						{/if}
						{#if canEdit}
							<div class="acts">
								<Button size="sm" icon="pencil" onclick={() => openEdit(g)}>{t('mediafiles.storage.edit')}</Button>
								<Button size="sm" variant="plain" onclick={() => setOn(g, !g.enabled)}>{g.enabled ? t('mediafiles.cleanup.turnOff') : t('mediafiles.cleanup.turnOn')}</Button>
								<span class="end"><IconButton icon="trash" size="sm" label={t('mediafiles.storage.remove')} onclick={() => remove(g)} /></span>
							</div>
						{/if}
					</li>
				{/each}
			</ul>
			{#if kinds.some((k) => places[k])}
				<!-- Where the next title of each kind lands: one line per kind, its name and icon on the start side. -->
				<div class="places" data-testid="storage-places">
					<b>{t('mediafiles.storage.placeTitle')}</b>
					<dl>
						{#each kinds as k (k)}
							{#if places[k]}
								<div class="pl" data-testid="storage-place-{k}"><dt><Icon name={kindIcon(k)} size={14} />{kindWord(k)}</dt><dd>{placeLine(places[k])}</dd></div>
							{/if}
						{/each}
					</dl>
				</div>
			{/if}
		{:else}
			<p class="hint">{t('mediafiles.storage.none')}</p>
		{/if}
	{/if}
</div>

<!-- A wrapper with no box of its own: inside a Settings card the card's spacing rules would otherwise reach the dialog and pin it to the top. -->
<div class="sheet-host">
<Sheet bind:open placement="center" size="lg" title={editing ? t('mediafiles.storage.edit') : t('mediafiles.storage.add')}>
	<form class="editor" onsubmit={(e) => { e.preventDefault(); void save(); }}>
		<label class="row-f">{t('mediafiles.storage.name')}<input class="input" bind:value={draft.name} maxlength="100" required data-testid="storage-name" /></label>
		<label class="row-f">{t('mediafiles.storage.strategyLabel')}
			<select class="input" bind:value={draft.strategy} data-testid="storage-strategy">
				{#each strategies as s (s)}<option value={s}>{strategyWord(s)}</option>{/each}
			</select>
			<span class="xs muted shint" data-testid="storage-strategy-hint"><span class="si sm" aria-hidden="true"><Icon name={strategyIcon(draft.strategy)} size={16} /></span><span>{strategyHint(draft.strategy)}</span></span>
		</label>
		<Field id="storage-min-free" label={t('mediafiles.storage.minFree')} hint={t('mediafiles.storage.minFreeHint')} unit={t('health.unit.gb')}>
			<input id="storage-min-free" class="input num" type="number" min="0" step="0.1" inputmode="decimal" bind:value={draft.minFreeGB} aria-describedby="storage-min-free-hint" data-testid="storage-min-free" />
		</Field>
		<label class="cond"><input type="checkbox" bind:checked={draft.enabled} /> {t('mediafiles.storage.enabled')}</label>
		<fieldset>
			<legend>{t('mediafiles.storage.folders')}</legend>
			{#if tabs.length > 1}<SegmentedControl options={tabs} bind:value={picked} label={t('mediafiles.storage.folders')} size="sm" testid="storage-folder-kind" />{/if}
			{#each tabFolders as f (f.id)}
				{@const other = otherGroupOf(groups ?? [], f.id, editing?.id ?? null)}
				<label class="cond" title={f.path}>
					<input type="checkbox" checked={draft.folders.includes(f.id)} disabled={!!other} onchange={(e) => toggleFolder(f.id, e.currentTarget.checked)} data-testid="storage-folder" />
					{f.label || f.path}{#if other}{' '}<span class="xs muted">{t('mediafiles.storage.inOther', { group: other.name })}</span>{/if}
				</label>
			{/each}
		</fieldset>
		{#if tabOrder.length > 1}
			<fieldset>
				<legend>{t('mediafiles.storage.order')}</legend>
				<span class="xs muted">{t('mediafiles.storage.orderHint')}</span>
				<ol class="order">
					{#each tabOrder as id, i (id)}
						<li>
							<span class="what">{folderName(id)}</span>
							<IconButton icon="chevronUp" size="sm" label={t('mediafiles.storage.up')} disabled={i === 0} onclick={() => (draft.folders = moveWithin(draft.folders, id, -1, (x) => kindOf(x) === tab))} />
							<IconButton icon="chevronDown" size="sm" label={t('mediafiles.storage.down')} disabled={i === tabOrder.length - 1} onclick={() => (draft.folders = moveWithin(draft.folders, id, 1, (x) => kindOf(x) === tab))} />
						</li>
					{/each}
				</ol>
			</fieldset>
		{/if}
		<div class="acts">
			<Button variant="primary" type="submit" disabled={!draft.name.trim() || saving} busy={saving} data-testid="storage-save">{t('mediafiles.cleanup.save')}</Button>
		</div>
	</form>
</Sheet>
</div>

<style>
	/* Settings cards give their rows side padding only; the top line would touch the card's edge. */
	.groups { display: grid; gap: var(--s-3); min-width: 0; padding-block: 14px; }
	.add { display: flex; }
	.sheet-host { display: contents; }
	/* Each group is a card in the Settings card look: the strategy's mark and the name lead, the folders follow as chips, the buttons sit quietly at the foot. */
	.list { margin: 0; padding: 0; list-style: none; display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 320px), 1fr)); gap: 12px; min-width: 0; }
	.group { display: flex; flex-direction: column; gap: 14px; min-width: 0; padding: 16px 18px; border: var(--sheet-edge, 1px solid var(--line)); border-radius: calc(16px * var(--radius-scale, 1)); background: var(--surface-1); }
	.group.off { background: transparent; }
	.group.off .si, .group.off .members { opacity: 0.6; }
	.head { display: flex; align-items: center; flex-wrap: wrap; gap: 8px 12px; min-width: 0; }
	/* A neutral tile: the app's accent is red, which would read as a warning here. */
	.si { flex: none; width: 34px; height: 34px; display: grid; place-items: center; border-radius: calc(10px * var(--radius-scale, 1)); color: var(--text); background: var(--surface-2); }
	.si.sm { width: 26px; height: 26px; border-radius: calc(8px * var(--radius-scale, 1)); }
	/* On a phone the place and its buttons go to a line of their own before the name is squeezed. */
	.name { flex: 1 1 120px; min-width: 0; font: 700 15px/1.3 var(--font-ui); overflow-wrap: anywhere; }
	.how { margin-top: -6px; color: var(--text-muted); font: 400 13px/1.4 var(--font-ui); overflow-wrap: anywhere; }
	.place { flex: none; display: flex; align-items: center; gap: 2px; margin-inline-start: auto; }
	.place .chip { margin-inline-end: 4px; }
	.members { margin: 0; padding: 0; list-style: none; display: flex; flex-wrap: wrap; gap: 6px; min-width: 0; }
	.members li { display: inline-flex; align-items: center; gap: 6px; max-width: 100%; min-width: 0; padding: 4px 10px; border-radius: var(--r-pill); background: var(--surface-2); color: var(--text); font: 500 12px/1.3 var(--font-ui); }
	.members li :global(svg) { flex: none; color: var(--text-muted); }
	.members li span { min-width: 0; overflow-wrap: anywhere; }
	.empty { margin: 0; color: var(--text-muted); font: 400 12px/1.4 var(--font-ui); }
	.acts { display: flex; align-items: center; flex-wrap: wrap; gap: 6px; margin-top: auto; padding-top: 12px; border-top: 1px solid var(--line); }
	.acts .end { margin-inline-start: auto; }
	/* Where a new title goes: a quiet panel, kind on the start side and the answer beside it. */
	.places { display: grid; gap: 8px; min-width: 0; padding: 14px 16px; border-radius: calc(14px * var(--radius-scale, 1)); background: var(--surface-2); }
	.places > b { font: 600 13px/1.3 var(--font-ui); }
	.places dl { margin: 0; display: grid; gap: 6px; }
	.pl { display: grid; grid-template-columns: minmax(0, 140px) minmax(0, 1fr); gap: 12px; align-items: baseline; font: 400 13px/1.4 var(--font-ui); }
	.pl dt { display: inline-flex; align-items: center; gap: 6px; color: var(--text-muted); }
	.pl dd { margin: 0; overflow-wrap: anywhere; }
	@container settings (max-width: 480px) { .pl { grid-template-columns: minmax(0, 1fr); gap: 2px; } }
	.shint { display: flex; align-items: flex-start; gap: 8px; }
	.shint > span:last-child { padding-top: 4px; }
	.editor { display: grid; gap: var(--s-3); min-width: 0; }
	.row-f { display: grid; gap: 4px; min-width: 0; }
	fieldset { border: 0; margin: 0; padding: 0; display: grid; gap: var(--s-2); min-width: 0; }
	legend { padding: 0; margin-bottom: var(--s-1); font-weight: 600; }
	.cond { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; overflow-wrap: anywhere; }
	.num { width: 8em; }
	.order { margin: 0; padding-left: var(--s-4); display: grid; gap: 2px; min-width: 0; }
	.order li { display: flex; align-items: center; gap: var(--s-1); min-width: 0; }
	.what { flex: 1; min-width: 0; overflow-wrap: anywhere; }
</style>
