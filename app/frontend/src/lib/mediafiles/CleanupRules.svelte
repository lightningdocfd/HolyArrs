<!-- Settings: clean-up rules. A rule is saved in Preview; its preview lists every title it would pick and why, and only a rule previewed in the last day can be turned on. Picked titles wait on Leaving soon before they go to Recently deleted. -->
<script lang="ts">
	import { firstField, formOpenings } from '#lib/ui/sheet-form.ts';
	import { onMount } from 'svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { api, message } from '#lib/core/api.ts';
	import { bytes } from '#lib/core/format.ts';
	import { to } from '#lib/core/paths.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import Button from '#lib/ui/Button.svelte';
	import Sheet from '#lib/ui/Sheet.svelte';
	import { ask } from '#lib/ui/ask.svelte.ts';
	import { draftOf, draftReady, emptyDraft, mayTurnOn, ruleBody, ruleLine, skipWords, whyWords, type CleanupPreview, type CleanupRule, type RuleDraft, type RuleList, type RuleState } from './cleanup-rules.ts';

	let { folders = [] }: { folders?: { id: number; kind: string; label: string; path: string }[] } = $props();

	let list = $state<RuleList | null>(null);
	let users = $state<{ id: number; name: string }[]>([]);
	let error = $state('');
	let editing = $state<CleanupRule | null>(null);
	let draft = $state<RuleDraft>(emptyDraft());
	let editOpen = $state(false);
	let saving = $state(false);
	const forms = formOpenings(() => editOpen, () => draft);
	let preview = $state<CleanupPreview | null>(null);
	let previewOf = $state('');
	let previewOpen = $state(false);
	const previews = formOpenings(() => previewOpen);
	const kindFolders = $derived(folders.filter((f) => f.kind === draft.kind));

	onMount(() => {
		void load();
		void api.get<{ users: { id: number; name: string }[] }>('/users').then((r) => (users = r.users ?? []), () => {});
	});

	async function load() {
		try {
			list = await api.get<RuleList>('/library/cleanup-rules');
			error = '';
		} catch (e) {
			error = message(e);
		}
	}

	function openNew() {
		forms.opened();
		saving = false;
		editing = null;
		// Without watch history the Finished condition can't be unticked, so it starts off.
		draft = { ...emptyDraft(), finished: !!list?.watch_history };
		editOpen = true;
	}

	function openEdit(r: CleanupRule) {
		forms.opened();
		saving = false;
		editing = r;
		draft = draftOf(r);
		editOpen = true;
	}

	async function save() {
		saving = true;
		const sent = forms.sent();
		const id = editing?.id;
		try {
			if (editing) await api.put(`/library/cleanup-rules/${editing.id}`, ruleBody(draft));
			else await api.post('/library/cleanup-rules', ruleBody(draft));
			if (sent.shown()) editOpen = false;
			toasts.push(t('mediafiles.cleanup.saved'), 'ok');
			await load();
			// The same one opened again before the answer: show what was saved, not what was there before.
			const now = list?.rules.find((r) => r.id === id);
			if (now && !saving && editing?.id === now.id && sent.reopened()) openEdit(now);
		} catch (e) {
			toasts.push(t('mediafiles.cleanup.saveFailed'), 'fail', { body: message(e) });
		} finally {
			if (sent.latest()) saving = false;
		}
	}

	async function setState(r: CleanupRule, state: RuleState) {
		try {
			await api.put(`/library/cleanup-rules/${r.id}`, { ...ruleBody(draftOf(r)), state });
			await load();
		} catch (e) {
			toasts.push(t('mediafiles.cleanup.saveFailed'), 'fail', { body: message(e) });
		}
	}

	async function remove(r: CleanupRule) {
		if (!(await ask(t('mediafiles.cleanup.removeAsk', { name: r.name }), { yes: t('mediafiles.cleanup.remove'), danger: true }))) return;
		try {
			await api.del(`/library/cleanup-rules/${r.id}`);
			await load();
		} catch (e) {
			toasts.push(t('mediafiles.cleanup.saveFailed'), 'fail', { body: message(e) });
		}
	}

	async function showPreview(r: CleanupRule | null) {
		preview = null;
		previewOf = r?.name ?? draft.name;
		previewOpen = true;
		previews.opened();
		// A slow preview must not fill or close the window of a rule previewed since: its titles would show under the wrong name.
		const sent = previews.sent();
		try {
			const found = r ? await api.get<CleanupPreview>(`/library/cleanup-rules/${r.id}/preview`) : await api.post<CleanupPreview>('/library/cleanup-rules/preview', ruleBody(draft));
			if (sent.shown()) preview = found;
			if (r) {
				// A preview is a read that changes the rule, so the list read just before it is out of date.
				api.forget();
				await load();
			}
		} catch (e) {
			if (sent.shown()) previewOpen = false;
			toasts.push(t('mediafiles.cleanup.previewFailed'), 'fail', { body: message(e) });
		}
	}

	async function keep(id: number) {
		try {
			await api.put(`/titles/${id}/keep`, { keep: true });
			if (preview) {
				const gone = preview.matches.find((m) => m.title_id === id)?.bytes ?? 0;
				preview = { ...preview, matches: preview.matches.filter((m) => m.title_id !== id), bytes: Math.max(0, preview.bytes - gone) };
			}
			toasts.push(t('mediafiles.cleanup.kept'), 'ok');
		} catch (e) {
			toasts.push(t('mediafiles.cleanup.saveFailed'), 'fail', { body: message(e) });
		}
	}

	const stateWord = (s: RuleState) => t(`mediafiles.cleanup.state.${s}`);
	const numberOrNull = (v: string) => (v.trim() === '' ? null : Math.max(0, Math.min(3650, Math.round(Number(v)) || 0)));
</script>

<div class="cleanup" data-testid="cleanup-rules">
	{#if error}<p class="form-error" role="alert">{error}</p>{/if}
	{#if list && !list.watch_history}<p class="hint">{t('mediafiles.cleanup.watchOffHint')}</p>{/if}
	{#if list}
		{#if list.rules.length}
			<ul class="rules">
				{#each list.rules as r (r.id)}
					<li class="rule" data-testid="cleanup-rule">
						<div class="head">
							<b class="name">{r.name}</b>
							<span class="chip {r.state === 'on' ? 'ok' : ''}">{stateWord(r.state)}</span>
						</div>
						<p class="xs muted">{ruleLine(r)}</p>
						<div class="acts">
							<Button size="sm" icon="eye" onclick={() => showPreview(r)}>{t('mediafiles.cleanup.preview')}</Button>
							{#if r.state === 'on'}
								<Button size="sm" onclick={() => setState(r, 'off')}>{t('mediafiles.cleanup.turnOff')}</Button>
							{:else}
								<Button size="sm" variant="primary" disabled={!mayTurnOn(r)} title={mayTurnOn(r) ? undefined : t('mediafiles.cleanup.previewFirst')} onclick={() => setState(r, 'on')}>{t('mediafiles.cleanup.turnOn')}</Button>
							{/if}
							<Button size="sm" icon="pencil" onclick={() => openEdit(r)}>{t('mediafiles.cleanup.edit')}</Button>
							<Button size="sm" icon="trash" variant="destructive" onclick={() => remove(r)}>{t('mediafiles.cleanup.remove')}</Button>
						</div>
						{#if r.state !== 'on' && !mayTurnOn(r)}<p class="xs muted">{t('mediafiles.cleanup.previewFirst')}</p>{/if}
					</li>
				{/each}
			</ul>
		{:else}
			<p class="hint">{t('mediafiles.cleanup.none')}</p>
		{/if}
		<div><Button icon="plus" onclick={openNew} data-testid="cleanup-add">{t('mediafiles.cleanup.add')}</Button> <Button href={to('/library/leaving-soon')} icon="clock">{t('mediafiles.cleanup.leavingSoon')}</Button></div>
	{/if}
</div>

<Sheet bind:open={editOpen} keepTyped title={editing ? t('mediafiles.cleanup.edit') : t('mediafiles.cleanup.add')} placement="center" size="lg">
	<form class="editor" use:firstField onsubmit={(e) => { e.preventDefault(); void save(); }}>
		<label class="row-f">{t('mediafiles.cleanup.name')}<input class="input" bind:value={draft.name} maxlength="100" required data-testid="cleanup-name" /></label>
		<div class="pair">
			<label class="row-f">{t('mediafiles.cleanup.kind')}
				<select class="input" bind:value={draft.kind} onchange={() => (draft.folder = null)}>
					<option value="movie">{t('mediafiles.cleanup.movies')}</option>
					<option value="show">{t('mediafiles.cleanup.shows')}</option>
				</select>
			</label>
			<label class="row-f">{t('mediafiles.cleanup.folder')}
				<select class="input" value={draft.folder === null ? '' : String(draft.folder)} onchange={(e) => (draft.folder = e.currentTarget.value ? Number(e.currentTarget.value) : null)}>
					<option value="">{t('mediafiles.cleanup.allFolders')}</option>
					{#each kindFolders as f (f.id)}<option value={String(f.id)}>{f.label || f.path}</option>{/each}
				</select>
			</label>
		</div>
		<fieldset class="block" aria-describedby="cleanup-all-must">
			<legend>{t('mediafiles.cleanup.when')}</legend>
			<p class="lead" id="cleanup-all-must">{t('mediafiles.cleanup.allMust')}</p>
			<div class="conds">
				<div class="cond-row">
					<label class="cond">
						<span class="words"><input type="checkbox" bind:checked={draft.finished} disabled={!list?.watch_history} /> <span>{t('mediafiles.cleanup.finished')}</span></span>
						<span class="days"><input class="input num" type="number" min="0" max="3650" inputmode="numeric" bind:value={draft.finishedDays} disabled={!draft.finished} aria-label={t('mediafiles.cleanup.days')} /> <span class="unit">{t('mediafiles.cleanup.daysAgo')}</span></span>
					</label>
					{#if draft.finished && list?.people.length}
						<div class="people" role="group" aria-labelledby="cleanup-who">
							<span class="sub" id="cleanup-who">{t('mediafiles.cleanup.who')}</span>
							<div class="chips">
								{#each list.people as p (p.key)}
									<label class="who"><input type="checkbox" checked={draft.people.includes(p.key)} onchange={(e) => (draft.people = e.currentTarget.checked ? [...draft.people, p.key] : draft.people.filter((k) => k !== p.key))} /> {p.name} <span class="server">{p.server}</span></label>
								{/each}
								{#each draft.people.filter((k) => !list?.people.some((p) => p.key === k)) as k (k)}
									<label class="who"><input type="checkbox" checked onchange={() => (draft.people = draft.people.filter((x) => x !== k))} /> {t('mediafiles.cleanup.goneWho')}</label>
								{/each}
							</div>
						</div>
					{/if}
				</div>
				<div class="cond-row">
					<label class="cond">
						<span class="words">{t('mediafiles.cleanup.lastWatched')}</span>
						<span class="days"><input class="input num" type="number" min="0" max="3650" inputmode="numeric" disabled={!list?.watch_history} value={draft.lastWatched ?? ''} oninput={(e) => (draft.lastWatched = numberOrNull(e.currentTarget.value))} aria-label={t('mediafiles.cleanup.days')} /> <span class="unit">{t('mediafiles.cleanup.daysAgo')}</span></span>
					</label>
				</div>
				<div class="cond-row">
					<label class="cond">
						<span class="words">{t('mediafiles.cleanup.addedUnwatched')}</span>
						<span class="days"><input class="input num" type="number" min="0" max="3650" inputmode="numeric" disabled={!list?.watch_history} value={draft.addedUnwatched ?? ''} oninput={(e) => (draft.addedUnwatched = numberOrNull(e.currentTarget.value))} aria-label={t('mediafiles.cleanup.days')} /> <span class="unit">{t('mediafiles.cleanup.daysAgo')}</span></span>
					</label>
				</div>
				{#if users.length}
					<div class="cond-row">
						<div class="people" role="group" aria-labelledby="cleanup-asked">
							<span class="words" id="cleanup-asked">{t('mediafiles.cleanup.askedBy')}</span>
							<div class="chips">
								{#each users as u (u.id)}
									<label class="who"><input type="checkbox" checked={draft.askedBy.includes(u.id)} onchange={(e) => (draft.askedBy = e.currentTarget.checked ? [...draft.askedBy, u.id] : draft.askedBy.filter((k) => k !== u.id))} /> {u.name}</label>
								{/each}
							</div>
						</div>
					</div>
				{/if}
				<div class="cond-row">
					<label class="row-f">
						<span class="words">{t('mediafiles.cleanup.inCollection')}</span>
						<input class="input" bind:value={draft.collection} maxlength="100" placeholder={t('mediafiles.cleanup.collectionExample')} data-testid="cleanup-collection" aria-describedby="cleanup-collection-hint" />
					</label>
					<p class="sub" id="cleanup-collection-hint">{t('mediafiles.cleanup.collectionHint')}</p>
				</div>
			</div>
		</fieldset>
		<div class="block">
			<div class="conds">
				<div class="cond-row">
					<label class="cond">
						<span class="words">{t('mediafiles.cleanup.grace')}</span>
						<span class="days"><input class="input num" type="number" min="0" max="365" inputmode="numeric" bind:value={draft.grace} required /></span>
					</label>
				</div>
				<div class="cond-row">
					<label class="tick"><input type="checkbox" bind:checked={draft.neverAdd} /> <span>{t('mediafiles.cleanup.neverAdd')}</span></label>
				</div>
				<div class="cond-row">
					<label class="tick"><input type="checkbox" bind:checked={draft.plexLabel} /> <span>{t('mediafiles.cleanup.serverMark')}</span></label>
				</div>
			</div>
			<p class="sub safety">{t('mediafiles.cleanup.safety')}</p>
		</div>
		<div class="acts">
			<Button variant="primary" type="submit" disabled={!draftReady(draft) || saving} busy={saving}>{t('mediafiles.cleanup.save')}</Button>
			<Button icon="eye" disabled={!draftReady(draft)} onclick={() => showPreview(null)}>{t('mediafiles.cleanup.preview')}</Button>
		</div>
	</form>
</Sheet>

<Sheet bind:open={previewOpen} title={t('mediafiles.cleanup.previewOf', { name: previewOf })} placement="center" size="lg">
	{#if !preview}
		<p class="hint">{t('mediafiles.cleanup.loading')}</p>
	{:else}
		<p class="hint" data-testid="cleanup-preview-line">{t('mediafiles.cleanup.previewLine', { n: preview.matches.length, size: bytes(preview.bytes), total: preview.folder_titles })}</p>
		{#if preview.unread}<p class="form-error" role="alert">{t('mediafiles.cleanup.unread')}</p>{/if}
		{#if preview.too_wide}<p class="form-error" role="alert">{t('mediafiles.cleanup.tooWide')}</p>{/if}
		{#if !preview.unread && !preview.matches.length && !preview.skipped.length}<p class="hint">{t('mediafiles.cleanup.nothing')}</p>{/if}
		<ul class="found">
			{#each preview.matches as m (m.title_id)}
				<li data-testid="cleanup-match">
					<span class="what"><a href={to(`/library/${m.title_id}`)}><b>{m.name}</b></a>{#if m.year}<span class="muted">{` (${m.year})`}</span>{/if}<br /><span class="xs muted">{whyWords(m.why)} · {bytes(m.bytes)}</span></span>
					<Button size="sm" onclick={() => keep(m.title_id)}>{t('mediafiles.cleanup.keep')}</Button>
				</li>
			{/each}
			{#each preview.skipped as m (m.title_id)}
				<li class="skipped" data-testid="cleanup-skipped">
					<span class="what"><b>{m.name}</b>{#if m.year}<span class="muted">{` (${m.year})`}</span>{/if}<br /><span class="xs muted">{skipWords(m.skip)}</span></span>
				</li>
			{/each}
		</ul>
	{/if}
</Sheet>

<style>
	/* Settings cards give their rows side padding only; the top line would touch the card's edge. */
	.cleanup { display: grid; gap: var(--s-3); min-width: 0; padding-block: 14px; }
	.rules, .found { margin: 0; padding: 0; list-style: none; display: grid; gap: var(--s-2); min-width: 0; }
	.rule { border: 1px solid var(--line); border-radius: var(--r-2, 10px); padding: var(--s-3); display: grid; gap: var(--s-2); min-width: 0; }
	.head { display: flex; align-items: center; justify-content: space-between; gap: var(--s-2); min-width: 0; }
	.name { overflow-wrap: anywhere; min-width: 0; }
	.chip { flex: none; }
	.acts { display: flex; flex-wrap: wrap; gap: var(--s-2); }
	/* The rule editor reads top to bottom: what the rule is, the conditions a title must meet, then what happens to the titles it picks. */
	.editor { display: grid; gap: var(--s-5); min-width: 0; container-type: inline-size; }
	.row-f { display: grid; gap: 6px; min-width: 0; font-weight: 500; }
	.pair { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--s-3); }
	@container (min-width: 560px) { .pair { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
	.block { display: grid; gap: var(--s-2); min-width: 0; margin: 0; padding: 0; border: 0; }
	legend { float: left; width: 100%; padding: 0; margin: 0; font: 600 15px/1.35 var(--font-ui); }
	.lead { clear: both; margin: 0 0 var(--s-1); color: var(--text-muted); font: var(--t-footnote); }
	/* One grouped list, a row per condition: the words lead, the number and its unit sit at the row's end so every number lines up. */
	.conds { display: grid; min-width: 0; border: 1px solid var(--line); border-radius: var(--r-card, 12px); background: var(--surface-2); }
	.cond-row { display: grid; gap: var(--s-2); min-width: 0; padding: 12px 14px; }
	.cond-row + .cond-row { border-top: 1px solid var(--line); }
	.cond { display: grid; grid-template-columns: minmax(0, 1fr) auto; align-items: center; gap: var(--s-2) var(--s-4); min-width: 0; }
	.words { display: flex; align-items: flex-start; gap: 10px; min-width: 0; overflow-wrap: anywhere; font: 500 14px/1.4 var(--font-ui); }
	.words > input { flex: none; margin-top: 2px; }
	.days { display: inline-flex; align-items: center; gap: 8px; justify-self: end; white-space: nowrap; }
	/* Wins over the Settings-wide number box width (up to 160px), which would push the unit past the row's end. */
	.editor .days > input.input.num[type='number'] { width: 5.5em; max-width: none; flex: none; text-align: end; font-variant-numeric: tabular-nums; }
	.unit { color: var(--text-muted); font: var(--t-footnote); }
	.sub { margin: 0; color: var(--text-muted); font: var(--t-footnote); overflow-wrap: anywhere; }
	.safety { margin-top: var(--s-1); }
	/* Who a condition is about: small toggles under it, on the row's start edge like every other row. */
	.people { display: grid; gap: 8px; min-width: 0; }
	.chips { display: flex; flex-wrap: wrap; gap: 6px; min-width: 0; }
	.who { display: inline-flex; align-items: center; gap: 6px; min-height: 32px; padding: 0 12px 0 10px; border: 1px solid var(--line); border-radius: 999px; background: var(--surface-1); font: 500 13px/1.2 var(--font-ui); overflow-wrap: anywhere; cursor: pointer; transition: border-color var(--dur-fast, 0.15s), background var(--dur-fast, 0.15s); }
	.who:hover { border-color: var(--line-strong); }
	.who:has(input:checked) { border-color: color-mix(in srgb, var(--accent) 55%, var(--line)); background: color-mix(in srgb, var(--accent) 12%, var(--surface-1)); }
	.who:has(input:focus-visible) { box-shadow: var(--focus-ring); }
	.server { color: var(--text-muted); font-size: 12px; }
	.tick { display: flex; align-items: flex-start; gap: 10px; min-width: 0; font: 500 14px/1.4 var(--font-ui); overflow-wrap: anywhere; cursor: pointer; }
	.tick input { flex: none; margin-top: 2px; }
	/* A narrow sheet stacks each row: the words, then the number under them. */
	@container (max-width: 520px) {
		.cond { grid-template-columns: minmax(0, 1fr); }
		.days { justify-self: start; }
	}
	.found li { display: flex; align-items: center; justify-content: space-between; gap: var(--s-3); padding: 8px 0; border-top: 1px solid var(--line); min-width: 0; }
	.found li:first-child { border-top: 0; }
	.what { min-width: 0; overflow-wrap: anywhere; }
	.skipped { opacity: 0.7; }
</style>
