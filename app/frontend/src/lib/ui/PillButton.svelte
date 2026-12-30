<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { HTMLButtonAttributes } from 'svelte/elements';
	// The pill button of a Library tab (Search now, Choose a release, Get all missing, Add a version, Move files): primary or plain, regular or small.
	import Icon, { type IconName } from './Icon.svelte';

	type Props = Omit<HTMLButtonAttributes, 'children'> & {
		primary?: boolean;
		small?: boolean;
		icon?: IconName;
		href?: string;
		download?: boolean;
		children: Snippet;
	};
	let { primary = false, small = false, icon, href, download, type = 'button', children, ...rest }: Props = $props();
</script>

{#if href}
	<a class="pill" class:primary class:small {href} {download} onclick={rest.onclick as ((e: MouseEvent) => void) | undefined} data-testid={rest['data-testid' as keyof typeof rest] as string | undefined}>{#if icon}<Icon name={icon} size={small ? 15 : 16} />{/if}{@render children()}</a>
{:else}
	<button class="pill" class:primary class:small {type} {...rest}>{#if icon}<Icon name={icon} size={small ? 15 : 16} />{/if}{@render children()}</button>
{/if}

<style>
	.pill { display: inline-flex; align-items: center; justify-content: center; gap: 8px; height: 36px; padding: 0 18px; border: 0; border-radius: var(--r-btn); background: color-mix(in srgb, var(--text) 8%, transparent); color: var(--text); font: 600 14px/1 var(--font-ui); white-space: nowrap; text-decoration: none; cursor: pointer; }
	.pill.primary { background: var(--text); color: var(--bg); }
	.pill.small { padding: 0 14px; font-size: 13px; }
	.pill:hover:not(:disabled) { filter: brightness(1.08); }
	.pill:disabled { opacity: .5; cursor: default; }
	.pill:focus-visible { outline: none; box-shadow: var(--focus-ring); }
	@media (pointer: coarse) { .pill { height: 40px; } }
</style>
