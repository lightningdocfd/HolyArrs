<!-- Segmented view picker with an optional art size menu. Its width never changes with the view, so the toolbar around it stays put. -->
<script lang="ts" generics="T extends string">
	import Icon, { type IconName } from '#lib/ui/Icon.svelte';
	import Menu, { type MenuItem } from '#lib/ui/Menu.svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	let {
		options,
		value,
		onchange,
		sizeItems,
		sizeLabel = '',
		label = t('mediafiles.view.label'),
		testid = 'library-view'
	}: {
		options: { value: T; label: string; icon: IconName }[];
		value: T;
		onchange: (v: T) => void;
		/** null keeps the menu's place in a view that has no art size. */
		sizeItems?: MenuItem[] | null;
		sizeLabel?: string;
		label?: string;
		testid?: string;
	} = $props();
	let buttons: HTMLButtonElement[] = $state([]);

	// Arrows wrap around and move focus with the selection, like a radio group.
	function key(e: KeyboardEvent, i: number) {
		const step = e.key === 'ArrowRight' || e.key === 'ArrowDown' ? 1 : e.key === 'ArrowLeft' || e.key === 'ArrowUp' ? -1 : 0;
		if (!step) return;
		e.preventDefault();
		const to = (i + step + options.length) % options.length;
		onchange(options[to].value);
		buttons[to]?.focus();
	}
</script>

<div class="vs" role="radiogroup" aria-label={label} data-testid={testid}>
	{#each options as o, i (o.value)}
		{@const on = o.value === value}
		<div class="seg" class:on>
			<button bind:this={buttons[i]} type="button" role="radio" aria-checked={on} aria-label={o.label} title={o.label} tabindex={on || (i === 0 && !options.some((x) => x.value === value)) ? 0 : -1} onclick={() => !on && onchange(o.value)} onkeydown={(e) => key(e, i)}>
				<Icon name={o.icon} size={16} />
			</button>
		</div>
	{/each}
	{#if sizeItems !== undefined}
		<span class="size" class:off={!sizeItems?.length} inert={!sizeItems?.length}><Menu label={t('mediafiles.view.artSize', { size: sizeLabel })} variant="icon" icon="chevronDown" items={sizeItems ?? []} width={200} align="start" /></span>
	{/if}
</div>

<style>
	.vs { flex: none; display: inline-flex; align-items: stretch; gap: 2px; padding: 2px; border-radius: var(--r-btn); background: var(--vs-bg, var(--surface-2)); }
	.seg { display: inline-flex; align-items: center; border-radius: calc(8px * var(--radius-scale, 1)); transition: background var(--dur-fast) var(--ease-out), box-shadow var(--dur-fast) var(--ease-out); }
	.seg.on { background: var(--seg-thumb); box-shadow: 0 1px 2px color-mix(in srgb, var(--shade, #000) 12%, transparent), 0 0 0 .5px color-mix(in srgb, var(--shade, #000) 4%, transparent); }
	button { display: inline-flex; align-items: center; justify-content: center; min-width: 36px; min-height: 32px; padding: 0 10px; border-radius: calc(8px * var(--radius-scale, 1)); color: var(--text-muted); font: var(--t-subhead); font-size: 14px; white-space: nowrap; transition: color var(--dur-fast) var(--ease-out); }
	button:hover { color: var(--text); }
	.on button { color: var(--text); }
	button:focus-visible { outline: none; box-shadow: var(--focus-ring); }

	.size { display: inline-flex; align-items: center; transition: opacity var(--dur-fast) var(--ease-out); }
	.size.off { opacity: .35; }
	.size :global(.trigger.icon) { width: 30px; height: 30px; border-radius: calc(8px * var(--radius-scale, 1)); }
	.size :global(.trigger.icon svg) { width: 15px; height: 15px; }
	@media (prefers-reduced-motion: reduce) { .seg, .size { transition: none; } }
	@media (pointer: coarse) { button { min-height: 40px; min-width: 44px; } .size :global(.trigger.icon) { width: 36px; height: 40px; } }
</style>
