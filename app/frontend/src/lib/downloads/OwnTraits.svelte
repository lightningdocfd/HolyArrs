<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	// Your own traits: words or release groups you name once, then give points, make a must-have or put in Never in any Pick rules. A sheet makes or changes one; removing one also takes it out of every Pick rule.
	import SettingsCard from '#lib/ui/SettingsCard.svelte';
	import LoadError from '#lib/ui/LoadError.svelte';
	import Button from '#lib/ui/Button.svelte';
	import IconButton from '#lib/ui/IconButton.svelte';
	import Menu from '#lib/ui/Menu.svelte';
	import Sheet from '#lib/ui/Sheet.svelte';
	import { formOpenings } from '#lib/ui/sheet-form.ts';
	import Field from '#lib/ui/Field.svelte';
	import SegmentedControl from '#lib/ui/SegmentedControl.svelte';
	import { blankSpec, checkOwnTrait, checkSizeTrait, checkSpecs, indexerFlags, languages, maxConditions, ownTerms, releaseTypes, sizeParts, sizeTerm, specKinds, specLanguageExtras, specOf, specResolutions, specRow, specSources, type SpecKind, type SpecRow } from './pick-rules.ts';
	import type { OwnTrait } from './types.ts';
	import { onMount } from 'svelte';
	import { api, ApiError } from '#lib/core/api.ts';
	import { plainMessage as message } from '#lib/core/settings.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';

	let { mayEdit }: { mayEdit: boolean } = $props();

	let list = $state<OwnTrait[] | null>(null);
	let error = $state('');
	let loading = $state(false);

	async function load() {
		loading = true;
		try {
			list = (await api.get<{ own_traits: OwnTrait[] }>('/own-traits')).own_traits;
			error = '';
		} catch (e) {
			error = message(e);
		} finally {
			loading = false;
		}
	}
	onMount(load);

	const matchChoices = $derived<{ value: OwnTrait['match']; label: string }[]>([
		{ value: 'name', label: t('downloads.ot.words') },
		{ value: 'group', label: t('downloads.ot.group') },
		{ value: 'size', label: t('downloads.ot.size') },
		{ value: 'specs', label: t('downloads.ot.conditions') }
	]);
	const kindWord = (k: string) => t(`downloads.ot.k.${k === 'modifier' ? 'source' : k}`);
	const langWord = (v: string) => (specLanguageExtras as readonly string[]).includes(v) ? t(`downloads.ot.lang.${v}`) : v === 'any' ? t('downloads.ot.lang.any') : (languages.find(([c]) => c === v)?.[1] ?? v);
	// What a condition fits, in words: "Language: not Latino", "Source: WEB-DL".
	function valueWord(kind: string, value: string): string {
		switch (kind) {
			case 'language': {
				const [, ex, v] = /^(!?)(.*)$/.exec(value) ?? ['', '', value];
				return ex ? t('downloads.ot.allBut', { what: langWord(v) }) : langWord(v);
			}
			case 'source':
			case 'modifier':
				return value.split(',').map((s) => t(`downloads.ot.src.${s}`)).join(', ');
			case 'resolution':
				return `${value}p`;
			case 'release_type':
				return t(`downloads.ot.rt.${value}`);
			case 'indexer_flag':
				return t(`downloads.ot.flag.${value}`);
			case 'size':
				return sizeWords(value);
		}
		return value;
	}
	const specLine = (s: { kind: string; value: string; negate?: boolean; required?: boolean }) =>
		`${kindWord(s.kind)}: ${s.negate ? t('downloads.ot.notWord', { what: valueWord(s.kind, s.value) }) : valueWord(s.kind, s.value)}${s.required ? ` (${t('downloads.ot.must')})` : ''}`;
	// Traits synced from TRaSH Guides sit apart: there can be dozens, and only a sync changes them.
	const handMade = $derived((list ?? []).filter((o) => !o.source));
	const synced = $derived((list ?? []).filter((o) => o.source === 'trash'));
	const imported = $derived((list ?? []).filter((o) => o.source === 'import' || o.source === 'arrapi'));
	const appWord = (o: OwnTrait) => ({ sonarr: 'Sonarr', radarr: 'Radarr' })[o.app ?? ''] ?? '';
	const specWord = (k: string) =>
		({ name: t('downloads.ot.kindName'), group: t('downloads.ot.kindGroup'), source: t('downloads.ot.kindSource'), modifier: t('downloads.ot.kindSource'), resolution: t('downloads.ot.kindResolution'), size: t('downloads.ot.kindSize'), edition: t('downloads.ot.kindEdition'), language: t('downloads.ot.kindLanguage'), release_type: t('downloads.ot.kindReleaseType'), year: t('downloads.ot.kindYear'), indexer_flag: t('downloads.ot.kindIndexerFlag') })[k] ?? k;
	const specSummary = (o: OwnTrait) => (o.specs ?? []).map((s) => t(s.negate ? 'downloads.ot.specNot' : 'downloads.ot.spec', { name: s.name, kind: specWord(s.kind) })).join(', ');
	const sizeWords = (term: string) => {
		const { over, upTo } = sizeParts(term);
		return [over && t('downloads.ot.sizeOver', { n: over }), upTo && t('downloads.ot.sizeUpTo', { n: upTo })].filter(Boolean).join(', ');
	};
	const summary = (o: OwnTrait) => (o.match === 'specs' ? (o.specs ?? []).map(specLine).join(' · ') : o.match === 'size' ? t('downloads.ot.sumSize', { range: sizeWords(o.terms[0] ?? '') }) : t(o.match === 'group' ? 'downloads.ot.sumGroup' : 'downloads.ot.sumName', { terms: o.terms.join(', ') }));

	// The sheet that makes or changes one trait.
	let editing = $state<OwnTrait | null>(null);
	let open = $state(false);
	const forms = formOpenings(() => open, () => [name, match, termsText, over, upTo, rows]);
	let name = $state('');
	let match = $state<OwnTrait['match']>('name');
	let termsText = $state('');
	let over = $state('');
	let upTo = $state('');
	let rows = $state<SpecRow[]>([blankSpec()]);
	let tried = $state(false);
	let busy = $state(false);
	let serverErrors = $state<Record<string, string>>({});
	let formError = $state('');
	const specsBad = $derived(match === 'specs' ? checkSpecs(rows) : null);
	const checked = $derived<Record<string, string>>(
		match === 'size' ? checkSizeTrait(name, over, upTo) : match === 'specs' ? { ...checkOwnTrait(name, ['x']), ...(specsBad ? { specs: specsBad.text } : {}) } : checkOwnTrait(name, ownTerms(termsText))
	);
	const errors = $derived<Record<string, string>>({ ...(tried ? checked : {}), ...serverErrors });

	function openSheet(o: OwnTrait | null) {
		forms.opened();
		busy = false;
		editing = o;
		name = o?.name ?? '';
		match = o?.match ?? 'name';
		termsText = o?.match === 'size' ? '' : (o?.terms.join('\n') ?? '');
		({ over, upTo } = sizeParts(o?.match === 'size' ? o.terms[0] : ''));
		rows = o?.match === 'specs' && o.specs?.length ? o.specs.map(specRow) : [blankSpec()];
		tried = false;
		serverErrors = {};
		formError = '';
		open = true;
	}

	async function save(e: SubmitEvent) {
		e.preventDefault();
		tried = true;
		serverErrors = {};
		formError = '';
		if (Object.keys(checked).length) {
			document.getElementById(checked.name ? 'ot-name' : match === 'size' ? 'ot-over' : match === 'specs' ? `ot-c${Math.max(specsBad?.at ?? 0, 0)}-kind` : 'ot-terms')?.focus();
			return;
		}
		busy = true;
		const sent = forms.sent();
		const was = editing;
		const body =
			match === 'specs'
				? { name: name.trim(), match, terms: [], specs: rows.map(specOf) }
				: { name: name.trim(), match, terms: match === 'size' ? [sizeTerm(over, upTo)] : ownTerms(termsText) };
		try {
			const saved = was ? await api.put<OwnTrait>(`/own-traits/${was.id}`, body) : await api.post<OwnTrait>('/own-traits', body);
			const rest = (list ?? []).filter((x) => x.id !== saved.id);
			list = [...rest, saved].sort((a, b) => a.name.localeCompare(b.name, undefined, { sensitivity: 'base' }));
			if (sent.shown()) open = false;
			// The same one opened again before the answer: show what was saved, not what was there before.
			else if (was && !busy && editing?.id === saved.id && sent.reopened()) openSheet(saved);
			toasts.push(was ? t('downloads.ot.saved', { name: saved.name }) : t('downloads.ot.made', { name: saved.name }), 'ok', was ? undefined : { body: t('downloads.ot.ready') });
		} catch (err) {
			const field = err instanceof ApiError && typeof err.body.field === 'string' ? err.body.field : '';
			if (!sent.shown()) toasts.push(t('ui.form.saveFailed', { name: body.name }), 'fail', { body: message(err) });
			else if (field === 'name' || field === 'terms' || field === 'match' || field === 'specs') serverErrors = { [field]: message(err) };
			else formError = message(err);
		} finally {
			if (sent.latest()) busy = false;
		}
	}

	// An old app's trait keeps its tests; only its name is yours to change.
	let renaming = $state<OwnTrait | null>(null);
	let renameOpen = $state(false);
	const renames = formOpenings(() => renameOpen, () => name);
	let renameBusy = $state(false);
	let renameError = $state('');

	function openRename(o: OwnTrait) {
		renames.opened();
		renameBusy = false;
		renaming = o;
		name = o.name;
		renameError = '';
		renameOpen = true;
	}

	async function rename(e: SubmitEvent) {
		e.preventDefault();
		if (!renaming) return;
		renameError = checkOwnTrait(name, ['x']).name ?? '';
		if (renameError) return;
		renameBusy = true;
		const sent = renames.sent();
		const was = renaming.name;
		try {
			const saved = await api.put<OwnTrait>(`/own-traits/${renaming.id}/name`, { name: name.trim() });
			list = [...(list ?? []).filter((x) => x.id !== saved.id), saved].sort((a, b) => a.name.localeCompare(b.name, undefined, { sensitivity: 'base' }));
			if (sent.shown()) renameOpen = false;
			else if (!renameBusy && renaming?.id === saved.id && sent.reopened()) openRename(saved);
			toasts.push(t('downloads.ot.saved', { name: saved.name }), 'ok');
		} catch (err) {
			if (sent.shown()) renameError = message(err);
			else toasts.push(t('ui.form.saveFailed', { name: was }), 'fail', { body: message(err) });
		} finally {
			if (sent.latest()) renameBusy = false;
		}
	}

	// Remove asks first and says what happens to Pick rules that use it.
	let removing = $state<OwnTrait | null>(null);
	let removeOpen = $state(false);
	let removeBusy = $state(false);
	let removeError = $state('');
	const removals = formOpenings(() => removeOpen);

	function openRemove(o: OwnTrait) {
		removals.opened();
		removeBusy = false;
		removing = o;
		removeError = '';
		removeOpen = true;
	}

	async function remove(e: SubmitEvent) {
		e.preventDefault();
		if (!removing) return;
		const gone = removing;
		const sent = removals.sent();
		removeBusy = true;
		removeError = '';
		try {
			const r = await api.del<{ pick_rules_changed: number }>(`/own-traits/${gone.id}`);
			list = (list ?? []).filter((x) => x.id !== gone.id);
			if (sent.shown()) removeOpen = false;
			const n = r?.pick_rules_changed ?? 0;
			toasts.push(t('downloads.ot.removed', { name: gone.name }), 'ok', n ? { body: n === 1 ? t('downloads.ot.outOfOne') : t('downloads.ot.outOfMany', { n }) } : undefined);
		} catch (err) {
			if (sent.shown()) removeError = message(err);
			else toasts.push(t('ui.form.removeFailed', { name: gone.name }), 'fail', { body: message(err) });
		} finally {
			if (sent.latest()) removeBusy = false;
		}
	}
</script>

<SettingsCard id="own-traits" title={t('downloads.ot.title')} description={t('downloads.ot.desc')}>
	{#if error && !list}
		<LoadError hasData={false} message={error} onretry={load} busy={loading} />
	{:else if list}
		{#if error}<LoadError hasData message={error} onretry={load} busy={loading} />{/if}
		{#if handMade.length === 0}
			<div class="empty-row" data-testid="own-traits-none"><span><span class="empty-title">{t('downloads.ot.none')}</span><br /><span class="hint">{t('downloads.ot.noneText')}</span></span></div>
			{#if mayEdit}<div><Button icon="plus" onclick={() => openSheet(null)} data-testid="own-trait-add">{t('downloads.ot.make')}</Button></div>{/if}
		{:else}
			<ul class="rows" data-testid="own-traits">
				{#each handMade as o (o.id)}
					<li data-testid="own-trait">
						<span class="grow">
							<b>{o.name}</b>
							<span class="xs muted meta">{summary(o)}</span>
						</span>
						{#if mayEdit}<span class="acts">
								<Button variant="secondary" size="sm" onclick={() => openSheet(o)}>{t('sources.bridge.change')}</Button>
								<Menu label={t('downloads.ot.moreFor', { name: o.name })} items={[{ label: t('downloads.act.remove'), icon: 'trash', destructive: true, onselect: () => openRemove(o) }]} />
							</span>{/if}
					</li>
				{/each}
			</ul>
			{#if mayEdit}<div><Button icon="plus" onclick={() => openSheet(null)} data-testid="own-trait-add">{t('downloads.ot.make')}</Button></div>{/if}
		{/if}
		{#if synced.length}
			<details class="synced" data-testid="synced-traits">
				<summary>{t('downloads.ot.fromTrash', { n: synced.length })}</summary>
				<p class="xs muted">{t('downloads.ot.syncAgain')}</p>
				<ul class="rows">
					{#each synced as o (o.id)}
						<li data-testid="synced-trait">
							<span class="grow">
								<b>{o.name}</b>
								<span class="xs muted meta">{specSummary(o)}</span>
							</span>
							{#if mayEdit}<span class="acts">
									<Menu label={t('downloads.ot.moreFor', { name: o.name })} items={[{ label: t('downloads.act.remove'), icon: 'trash', destructive: true, onselect: () => openRemove(o) }]} />
								</span>{/if}
						</li>
					{/each}
				</ul>
			</details>
		{/if}
		{#if imported.length}
			<details class="synced" data-testid="imported-traits">
				<summary>{t('downloads.ot.fromOldApps', { n: imported.length })}</summary>
				<p class="xs muted">{t('downloads.ot.importAgain')}</p>
				<ul class="rows">
					{#each imported as o (o.id)}
						<li data-testid="imported-trait">
							<span class="grow">
								<b>{o.name}</b>
								<span class="xs muted meta">{[appWord(o) && t('downloads.ot.fromApp', { app: appWord(o) }), specSummary(o)].filter(Boolean).join(' · ')}</span>
							</span>
							{#if mayEdit}<span class="acts">
									<Menu label={t('downloads.ot.moreFor', { name: o.name })} items={[{ label: t('downloads.repair.rename'), icon: 'pencil', onselect: () => openRename(o) }, { label: t('downloads.act.remove'), icon: 'trash', destructive: true, onselect: () => openRemove(o) }]} />
								</span>{/if}
						</li>
					{/each}
				</ul>
			</details>
		{/if}
	{/if}
</SettingsCard>

<Sheet bind:open title={editing ? t('downloads.ot.changeTrait') : t('downloads.ot.make')} description={editing?.name} size="sm">
	<form id="own-trait-form" class="form" onsubmit={save} novalidate>
		<Field id="ot-name" label={t('downloads.fact.name')} error={errors.name}>
			<input id="ot-name" class="input" maxlength="60" autocomplete="off" bind:value={name} aria-invalid={errors.name ? 'true' : undefined} aria-describedby={errors.name ? 'ot-name-error' : 'ot-name-hint'} />
		</Field>
		<div class="field">
			<span class="label" id="ot-match-label">{t('downloads.ot.lookAt')}</span>
			<SegmentedControl options={matchChoices} bind:value={match} label={t('downloads.ot.lookAt')} wrap testid="ot-match" />
			<span class="hint">{match === 'specs' ? t('downloads.ot.hintSpecs') : match === 'size' ? t('downloads.ot.hintSize') : match === 'group' ? t('downloads.ot.hintGroup') : t('downloads.ot.hintName')}</span>
		</div>
		{#if match === 'specs'}
			<fieldset class="conds" aria-describedby={errors.specs ? 'ot-specs-error' : undefined}>
				<legend class="label">{t('downloads.ot.conditions')}</legend>
				{#each rows as r, i (i)}
					<div class="cond" data-testid="ot-condition" aria-invalid={specsBad?.at === i && tried ? 'true' : undefined}>
						<div class="cond-head">
							<label class="sr" for="ot-c{i}-kind">{t('downloads.ot.conditionN', { n: i + 1 })}</label>
							<select id="ot-c{i}-kind" class="input" value={r.kind} onchange={(e) => (rows[i] = { ...blankSpec(e.currentTarget.value as SpecKind), negate: r.negate, required: r.required })}>
								{#each specKinds as k (k)}<option value={k}>{kindWord(k)}</option>{/each}
							</select>
							<IconButton icon="trash" size="sm" tipSide="below-end" label={t('downloads.ot.removeCondition', { n: i + 1 })} disabled={rows.length === 1} onclick={() => rows.splice(i, 1)} />
						</div>
						{#if r.kind === 'language'}
							<select class="input" aria-label={t('downloads.ot.value')} bind:value={rows[i].value}>
								{#each specLanguageExtras as v (v)}<option value={v}>{t(`downloads.ot.lang.${v}`)}</option>{/each}
								{#each languages as [code, l] (code)}<option value={code}>{l}</option>{/each}
							</select>
						{:else if r.kind === 'source'}
							<select class="input" aria-label={t('downloads.ot.value')} bind:value={rows[i].value}>
								{#each specSources as s (s)}<option value={s}>{t(`downloads.ot.src.${s}`)}</option>{/each}
							</select>
						{:else if r.kind === 'resolution'}
							<select class="input" aria-label={t('downloads.ot.value')} bind:value={rows[i].value}>
								{#each specResolutions as s (s)}<option value={s}>{s}p</option>{/each}
							</select>
						{:else if r.kind === 'release_type'}
							<select class="input" aria-label={t('downloads.ot.value')} bind:value={rows[i].value}>
								{#each releaseTypes as s (s)}<option value={s}>{t(`downloads.ot.rt.${s}`)}</option>{/each}
							</select>
						{:else if r.kind === 'indexer_flag'}
							<select class="input" aria-label={t('downloads.ot.value')} bind:value={rows[i].value}>
								{#each indexerFlags as s (s)}<option value={s}>{t(`downloads.ot.flag.${s}`)}</option>{/each}
							</select>
						{:else if r.kind === 'size' || r.kind === 'year'}
							<div class="pair">
								<input class="input" inputmode={r.kind === 'size' ? 'decimal' : 'numeric'} autocomplete="off" aria-label={r.kind === 'size' ? `${t('downloads.ot.over')} (${t('health.unit.gb')})` : t('downloads.ot.from')} placeholder={r.kind === 'size' ? `${t('downloads.ot.over')} (${t('health.unit.gb')})` : t('downloads.ot.from')} bind:value={rows[i].lo} />
								<input class="input" inputmode={r.kind === 'size' ? 'decimal' : 'numeric'} autocomplete="off" aria-label={r.kind === 'size' ? `${t('downloads.ot.upTo')} (${t('health.unit.gb')})` : t('downloads.ot.to')} placeholder={r.kind === 'size' ? `${t('downloads.ot.upTo')} (${t('health.unit.gb')})` : t('downloads.ot.to')} bind:value={rows[i].hi} />
							</div>
						{:else}
							<input class="input mono" spellcheck="false" autocomplete="off" aria-label={t('downloads.ot.value')} placeholder={r.kind === 'group' ? 'HOLYARRS' : '\\bCASTELLANO\\b'} bind:value={rows[i].value} />
						{/if}
						<div class="cond-flags">
							<label class="checkline"><input type="checkbox" bind:checked={rows[i].negate} /> <span>{t('downloads.ot.not')}</span></label>
							<label class="checkline"><input type="checkbox" bind:checked={rows[i].required} /> <span>{t('downloads.ot.must')}</span></label>
						</div>
					</div>
				{/each}
				{#if rows.length < maxConditions}<div><Button variant="secondary" size="sm" icon="plus" onclick={() => rows.push(blankSpec())} data-testid="ot-add-condition">{t('downloads.ot.addCondition')}</Button></div>{/if}
				<span class="hint">{t('downloads.ot.hintMustNot')}</span>
				{#if errors.specs}<span class="field-error" id="ot-specs-error" role="alert">{errors.specs}</span>{/if}
			</fieldset>
		{:else if match === 'size'}
			<div class="pair">
				<Field id="ot-over" label={t('downloads.ot.over')} error={errors.terms} unit={t('health.unit.gb')}>
					<input id="ot-over" class="input" inputmode="decimal" autocomplete="off" bind:value={over} aria-invalid={errors.terms ? 'true' : undefined} aria-describedby={errors.terms ? 'ot-over-error' : undefined} />
				</Field>
				<Field id="ot-upto" label={t('downloads.ot.upTo')} unit={t('health.unit.gb')}>
					<input id="ot-upto" class="input" inputmode="decimal" autocomplete="off" bind:value={upTo} />
				</Field>
			</div>
		{:else}
		<Field id="ot-terms" label={match === 'group' ? t('downloads.ot.groups') : t('downloads.ot.wordsLabel')} hint={t('downloads.ot.termsHint')} error={errors.terms}>
			<textarea id="ot-terms" class="input mono" rows="4" spellcheck="false" autocomplete="off" bind:value={termsText} placeholder={match === 'group' ? 'HOLYARRS' : 'NLSubs'} aria-invalid={errors.terms ? 'true' : undefined} aria-describedby={errors.terms ? 'ot-terms-error' : 'ot-terms-hint'}></textarea>
		</Field>
		{/if}
		{#if formError}<p class="form-error" role="alert">{formError}</p>{/if}
	</form>
	{#snippet footer()}
		<Button variant="plain" onclick={() => (open = false)}>{t('downloads.sel.cancel')}</Button>
		<Button variant="primary" type="submit" form="own-trait-form" {busy}>{editing ? t('downloads.tv.save') : t('downloads.ot.makeTrait')}</Button>
	{/snippet}
</Sheet>

<Sheet bind:open={renameOpen} title={t('downloads.repair.rename')} description={renaming?.name} size="sm">
	<form id="rename-own-trait" class="form" onsubmit={rename} novalidate>
		<Field id="ot-rename" label={t('downloads.fact.name')} error={renameError}>
			<input id="ot-rename" class="input" maxlength="60" autocomplete="off" bind:value={name} aria-invalid={renameError ? 'true' : undefined} aria-describedby={renameError ? 'ot-rename-error' : undefined} />
		</Field>
	</form>
	{#snippet footer()}
		<Button variant="plain" onclick={() => (renameOpen = false)}>{t('downloads.sel.cancel')}</Button>
		<Button variant="primary" type="submit" form="rename-own-trait" busy={renameBusy}>{t('downloads.tv.save')}</Button>
	{/snippet}
</Sheet>

<Sheet bind:open={removeOpen} title={t('downloads.ot.removeTitle')} description={removing?.name} size="sm">
	<form id="remove-own-trait" onsubmit={remove}>
		<p class="small">{t('downloads.ot.removeNote')}</p>
		{#if removeError}<p class="form-error" role="alert">{removeError}</p>{/if}
	</form>
	{#snippet footer()}
		<Button variant="plain" onclick={() => (removeOpen = false)}>{t('downloads.sel.cancel')}</Button>
		<Button variant="destructive" type="submit" form="remove-own-trait" busy={removeBusy}>{t('downloads.act.remove')}</Button>
	{/snippet}
</Sheet>

<style>
	.empty-title { color: var(--text); font-weight: 600; }
	.form { display: flex; flex-direction: column; gap: 16px; }
	.pair { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; }
	.conds { border: 0; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 12px; min-width: 0; }
	.cond { display: flex; flex-direction: column; gap: 8px; padding: 12px; border: 1px solid var(--line); border-radius: var(--r-card); }
	.cond[aria-invalid='true'] { border-color: var(--red); }
	.cond-head { display: flex; gap: 8px; align-items: center; }
	.cond-head select { flex: 1; min-width: 0; }
	.cond-flags { display: flex; gap: 16px; flex-wrap: wrap; }
	.sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }
	.synced > summary { cursor: pointer; font-weight: 600; padding: 4px 0; }
	.synced > p { margin: 4px 0 8px; }
	.meta { display: block; overflow-wrap: anywhere; }
	.acts { display: flex; align-items: center; gap: 4px; flex: none; }
	@media (max-width: 520px) {
		.rows > li { flex-wrap: wrap; }
		.acts { width: 100%; justify-content: flex-end; }
	}
</style>
