<script lang="ts">
	import Words from '#lib/ui/Words.svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { SkSettings } from '#lib/ui/sk/index.ts';
	import PageHeader from '#lib/ui/PageHeader.svelte';
	import SettingsCard from '#lib/ui/SettingsCard.svelte';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import LoadError from '#lib/ui/LoadError.svelte';
	import Button from '#lib/ui/Button.svelte';
	import FormActions from '#lib/ui/FormActions.svelte';
	import Menu from '#lib/ui/Menu.svelte';
	import SegmentedControl from '#lib/ui/SegmentedControl.svelte';
	import Sheet from '#lib/ui/Sheet.svelte';
	import { formOpenings } from '#lib/ui/sheet-form.ts';
	import { OwnTraits } from '#lib/downloads/index.ts';
	import { NameCheck } from '#lib/mediafiles/index.ts';
	import { kindChoices, usedWords } from '#lib/downloads/index.ts';
	import type { PickRulesUse } from '#lib/downloads/index.ts';
	import { onMount } from 'svelte';
	import { api, ApiError } from '#lib/core/api.ts';
	import { plainMessage as message } from '#lib/core/settings.ts';
	import { to } from '#lib/core/paths.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import { session } from '#lib/core/session.svelte.ts';
	import type { PickRulesView } from '#lib/core/types.ts';

	// People without the settings permission see the rules but cannot change them.
	const mayEdit = $derived(session.can('settings'));
	let rules = $state<PickRulesView[] | null>(null);
	let error = $state('');
	let loading = $state(false);
	// One tab per media type; a rule set for every type shows on each tab.
	let tab = $state('all');
	const shownRules = $derived((rules ?? []).filter((r) => tab === 'all' || !r.kinds.length || r.kinds.includes(tab as never)));
	const kinds = (r: PickRulesView) => (r.kinds.length ? r.kinds.map((k) => kindChoices.find(([c]) => c === k)?.[1] ?? k).join(', ') : t('settings.pickRules.everyKind'));

	// Remove asks first; the server refuses rules that something still uses.
	let removing = $state<PickRulesView | null>(null);
	let removeOpen = $state(false);
	let removeBusy = $state(false);
	let removeError = $state('');
	let removeUse = $state('');

	async function load() {
		loading = true;
		try {
			rules = (await api.get<{ pick_rules: PickRulesView[] }>('/pick-rules')).pick_rules;
			error = '';
		} catch (e) {
			error = message(e);
		} finally {
			loading = false;
		}
	}
	onMount(load);

	const removals = formOpenings(() => removeOpen);
	function askRemove(r: PickRulesView) {
		removals.opened();
		removeBusy = false;
		removing = r;
		removeError = '';
		removeUse = '';
		removeOpen = true;
	}

	async function remove(e: SubmitEvent) {
		e.preventDefault();
		if (!removing) return;
		const r = removing;
		const sent = removals.sent();
		removeBusy = true;
		removeError = '';
		removeUse = '';
		try {
			await api.del(`/pick-rules/${r.id}`);
			rules = (rules ?? []).filter((x) => x.id !== r.id);
			if (sent.shown()) removeOpen = false;
			toasts.push(t('settings.pickRules.removed', { name: r.name }), 'ok');
		} catch (err) {
			if (!sent.shown()) return void toasts.push(t('ui.form.removeFailed', { name: r.name }), 'fail', { body: message(err) });
			removeError = message(err);
			if (err instanceof ApiError && err.status === 409) {
				const use = err.body.in_use;
				removeUse = typeof use === 'number' || (use && typeof use === 'object') ? usedWords(use as PickRulesUse | number) : '';
			}
		} finally {
			if (sent.latest()) removeBusy = false;
		}
	}
</script>

<svelte:head><title>{t('core.settings.pickRules.label')} · HolyArrs</title></svelte:head>

<PageHeader title={t('core.settings.pickRules.label')}>
	{#snippet actions()}
		{#if mayEdit}<Button variant="primary" icon="plus" href={to('/settings/pick-rules/new')}>{t('settings.pickRules.add')}</Button>{/if}
	{/snippet}
</PageHeader>

{#if error && !rules}
	<LoadError hasData={false} message={error} onretry={load} busy={loading} />
{:else if !rules}
	<SkSettings rows={3} />
{:else}
	{#if error}<LoadError hasData message={error} onretry={load} busy={loading} />{/if}
	<SettingsCard id="pick-rules-card" title={t('settings.pickRules.yours')} description={t('settings.pickRules.yoursDesc')}>
		{#if rules.length === 0}
			<EmptyState icon="star" title={t('settings.pickRules.none')} text={t('settings.pickRules.noneText')} action={mayEdit ? { label: t('settings.pickRules.add'), href: to('/settings/pick-rules/new'), icon: 'plus' } : undefined} />
		{:else}
			<div class="tabs"><SegmentedControl fit options={[{ value: 'all' as typeof tab, label: t('settings.pickRules.allTypes') }, ...kindChoices.map(([k, word]) => ({ value: k as typeof tab, label: word }))]} bind:value={tab} label={t('settings.pickRules.types')} /></div>
			<ul class="rows" data-testid="pick-rules">
				{#each shownRules as r (r.id)}
					<li data-testid="pick-rule">
						<span class="grow">
							<b>{r.name}</b>
							<span class="xs muted meta">{[kinds(r), usedWords(r.in_use)].filter(Boolean).join(' · ')}</span>
						</span>
						{#if r.preset && rules.some((x) => !x.preset)}<span class="chip">{t('settings.pickRules.readyMade')}</span>{/if}
						<span class="acts">
							<Button variant="secondary" size="sm" href={to(`/settings/pick-rules/${r.id}`)}>{mayEdit ? t('settings.pickRules.change') : t('settings.pickRules.open')}</Button>
							{#if mayEdit}<Menu
								label={t('settings.pickRules.moreFor', { name: r.name })}
								items={[
									{ label: t('settings.pickRules.copy'), icon: 'copy', href: to(`/settings/pick-rules/new?from=${r.id}`) },
									...(r.preset ? [] : [{ label: t('settings.pickRules.remove'), icon: 'trash' as const, destructive: true, onselect: () => askRemove(r) }])
								]}
							/>{/if}
						</span>
					</li>
				{/each}
			</ul>
			{#if mayEdit}<p class="hint">{t('settings.pickRules.hint')}</p>{/if}
		{/if}
	</SettingsCard>

	<OwnTraits {mayEdit} />

	<NameCheck {rules} />

	<SettingsCard id="pick-rules-where" title={t('settings.pickRules.where')}>
		<ul class="where">
			<li><Words key="settings.pickRules.whereFolders" links={{ a: to('/settings/library-folders') }} /></li>
			<li><Words key="settings.pickRules.whereDefaults" links={{ a: to('/settings/title-defaults') }} /></li>
			<li><Words key="settings.pickRules.whereRequests" links={{ a: to('/settings/requests#ask-rules') }} /></li>
			<li><Words key="settings.pickRules.whereLists" links={{ a: to('/settings/outside-lists') }} /></li>
			<li>{t('settings.pickRules.whereTitle')}</li>
		</ul>
		{#if !mayEdit}<p class="hint" data-testid="read-only">{t('settings.pickRules.readOnly')}</p>{/if}
	</SettingsCard>

	<SettingsCard id="default-sizes" title={t('settings.pickRules.sizes')} description={t('settings.pickRules.sizesDesc')}>
		<label class="checkline" aria-disabled="true">
			<input type="checkbox" disabled />
			<span><b>{t('settings.pickRules.sizesUse')}</b><br /><span class="hint" data-testid="not-yet">{t('settings.pickRules.notYet')}</span></span>
		</label>
	</SettingsCard>
{/if}

<Sheet bind:open={removeOpen} title={t('settings.pickRules.removeTitle')} description={removing?.name} size="sm">
	<form id="remove-rules" onsubmit={remove}>
		<p class="small">{t('settings.pickRules.removeNote')}</p>
		{#if removing?.in_use}<p class="small muted">{t('settings.pickRules.removeUsed', { used: usedWords(removing.in_use) })}</p>{/if}
		{#if removeError}
			<p class="form-error" role="alert" data-testid="remove-error">{removeError}{#if removeUse}<br /><span class="muted">{t('settings.pickRules.sentence', { text: removeUse })}</span>{/if}</p>
		{/if}
	</form>
	{#snippet footer()}
		<FormActions save={t('settings.pickRules.remove')} danger form="remove-rules" busy={removeBusy} oncancel={() => (removeOpen = false)} cancelLabel={t('settings.pickRules.cancel')} />
	{/snippet}
</Sheet>

<style>
	.tabs { margin: 4px 0 10px; }
	.where { display: flex; flex-direction: column; gap: 8px; font: var(--t-callout); }
	.where :global(a) { color: var(--accent-text); font-weight: 600; }
	.meta { display: block; }
	.acts { display: flex; align-items: center; gap: 4px; flex: none; }
	/* Phones: Ready-made goes under the name, so the name keeps the width. */
	@media (max-width: 520px) {
		.rows > li { display: grid; grid-template-columns: minmax(0, 1fr) auto; row-gap: 4px; }
		.rows > li > .chip { grid-column: 1; justify-self: start; }
		.rows > li > .acts { grid-column: 2; grid-row: 1 / span 2; }
	}
</style>
