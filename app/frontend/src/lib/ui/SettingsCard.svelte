<!-- Titled settings panel with optional collapsible Advanced section. -->
<script lang="ts" module>
	// Storage key prefix for the open state of each Advanced section.
	const PREFIX = 'holyarrs.settings.advanced.';
	export function advancedKey(person: string, card: string): string {
		return `${PREFIX}${person || 'someone'}.${card}`;
	}
	// Storage can be blocked, so fail to closed.
	function readOpen(key: string): boolean {
		try {
			return localStorage.getItem(key) === '1';
		} catch {
			return false;
		}
	}
	function writeOpen(key: string, open: boolean) {
		try {
			if (open) localStorage.setItem(key, '1');
			else localStorage.removeItem(key);
		} catch {
			// Remembering the state is optional.
		}
	}
</script>

<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import type { Snippet } from 'svelte';
	import Icon, { type IconName } from './Icon.svelte';
	import { session } from '../core/session.svelte.ts';

	let {
		title,
		description,
		icon,
		id,
		tone,
		children,
		advanced,
		advancedId,
		advancedName,
		footer,
		actions,
		folds = false
	}: {
		title: string;
		description?: string;
		icon?: IconName;
		id?: string;
		tone?: 'danger';
		children?: Snippet;
		advanced?: Snippet;
		advancedId?: string;
		// Says what is inside, as in "Advanced: search timing".
		advancedName?: string;
		footer?: Snippet;
		/** Buttons on the right of the title row. */
		actions?: Snippet;
		/** Starts folded to its title and status; people open the ones they need (remembered per person). */
		folds?: boolean;
	} = $props();
	const uid = $props.id();

	let open = $state(false);

	// Per person, so each user keeps their own choice.
	const storeKey = $derived(advancedKey(session.s.name, advancedId ?? id ?? title));

	$effect(() => {
		open = readOpen(storeKey);
	});
	let shown = $state(false);
	const cardKey = $derived(storeKey + ':card');
	$effect(() => { if (folds) shown = readOpen(cardKey); });
	function flip() { shown = !shown; writeOpen(cardKey, shown); }
	const shut = $derived(folds && !shown);
	function toggled(e: Event) {
		open = (e.currentTarget as HTMLDetailsElement).open;
		writeOpen(storeKey, open);
	}
</script>

<section class="ui-settings" class:danger={tone === 'danger'} {id} aria-labelledby={title ? `${uid}-t` : undefined} tabindex="-1">
	<header class:fold={folds}>
		{#if icon}<span class="ic"><Icon name={icon} size={18} /></span>{/if}
		<div>
			{#if title}<h2 id="{uid}-t">{#if folds}<button type="button" class="fold-btn" aria-expanded={shown} aria-controls="{uid}-b" onclick={flip} data-testid="card-fold">{title}</button>{:else}{title}{/if}</h2>{/if}
			{#if description}<p>{description}</p>{/if}
		</div>
		{#if actions}<div class="act">{@render actions()}</div>{/if}
		{#if folds}<span class="chev" class:up={shown} aria-hidden="true"><Icon name="chevronDown" size={16} /></span>{/if}
	</header>
	{#if children && !shut}<div class="body" id="{uid}-b">{@render children()}</div>{/if}
	{#if advanced && !shut}
		<details class="advanced" {open} ontoggle={toggled} data-testid="advanced">
			<summary><Icon name="chevronRight" size={15} /><span>{advancedName ? t('ui.settingsCard.advancedNamed', { name: advancedName }) : t('ui.settingsCard.advanced')}</span></summary>
			<div class="adv-body">{@render advanced()}</div>
		</details>
	{/if}
	{#if footer && !shut}<footer>{@render footer()}</footer>{/if}
</section>

<style>
	.ui-settings { border-radius: var(--r-panel); background: var(--surface-1); box-shadow: var(--theme-card, 0 0 0 1px var(--line)); overflow: hidden; scroll-margin-top: calc(var(--topbar, 56px) + 16px); }
	.ui-settings:focus { outline: none; }
	.ui-settings:focus-visible { box-shadow: var(--focus-ring); }
	/* Red ring marks destructive cards. */
	.danger { box-shadow: 0 0 0 1.5px var(--fail); }
	.danger h2 { color: var(--fail-text); }
	.danger .ic { background: rgb(215 0 21 / 10%); color: var(--fail-text); }
	header { display: flex; gap: 12px; align-items: flex-start; padding: 18px 20px 6px; }
	.ic { width: 32px; height: 32px; flex: none; display: grid; place-items: center; border-radius: calc(8px * var(--radius-scale, 1)); background: var(--accent-soft); color: var(--accent-text); }
	h2 { font: var(--t-headline); font-size: 17px; }
	p { margin-top: 2px; color: var(--text-muted); font: var(--t-callout); }
	.body { padding: 10px 20px 18px; display: flex; flex-direction: column; gap: 12px; }
	.advanced { border-top: 1px solid var(--line); }
	summary {
		display: flex;
		align-items: center;
		gap: 6px;
		min-height: 44px;
		padding: 0 20px;
		cursor: pointer;
		list-style: none;
		color: var(--text-muted);
		font: var(--t-callout);
		font-weight: 600;
	}
	summary::-webkit-details-marker { display: none; }
	summary:hover { color: var(--text); }
	summary :global(.icon) { transition: transform var(--dur-fast) var(--ease-out); }
	.advanced[open] summary :global(.icon) { transform: rotate(90deg); }
	.adv-body { padding: 0 20px 18px; display: flex; flex-direction: column; gap: 12px; }
	footer { display: flex; justify-content: flex-end; flex-wrap: wrap; gap: 8px; padding: 12px 20px; background: var(--surface-2); border-top: 1px solid var(--line); }
	/* Folding card: the whole title row opens it; the button's hit area covers the row. */
	header.fold { position: relative; display: flex !important; flex-direction: row !important; flex-wrap: nowrap !important; align-items: center !important; gap: 12px; cursor: pointer; }
	header.fold > div { flex: 1 1 0 !important; min-width: 0; width: auto !important; display: block !important; }
	header.fold h2 { white-space: nowrap; }
	.fold-btn { all: unset; cursor: pointer; }
	.fold-btn::after { content: ''; position: absolute; inset: 0; }
	.fold-btn:focus-visible { outline: none; }
	header.fold:has(.fold-btn:focus-visible) { box-shadow: var(--focus-ring); border-radius: var(--r-sm); }
	.act { margin-inline-start: auto; flex: none; align-self: flex-start; margin-top: -5px; display: flex; gap: 8px; }
	.chev { flex: none; display: grid; place-items: center; width: 32px; height: 32px; color: var(--text-muted); transition: transform var(--dur) var(--ease-out); }
	.chev.up { transform: rotate(180deg); }
	@media (prefers-reduced-motion: reduce) { .chev { transition: none; } }
</style>
