<script lang="ts">
	// A write-only secret: it is never shown back, only said to be set, with a way to type a new one or remove it.
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import Field from '#lib/ui/Field.svelte';

	let {
		id,
		label,
		isSet,
		value = $bindable(''),
		clear = $bindable(false),
		hint,
		placeholder = '',
		maxlength
	}: { id: string; label: string; isSet: boolean; value?: string; clear?: boolean; hint?: string; placeholder?: string; maxlength?: number } = $props();
</script>

<Field {id} {label} {hint}>
	<div class="secret">
		<input {id} class="input mono" type="password" bind:value autocomplete="new-password" spellcheck="false" disabled={clear} {maxlength} placeholder={isSet ? t('irc.secret.keepPlaceholder') : placeholder} aria-describedby={hint ? `${id}-hint ${id}-state` : `${id}-state`} />
		<span id="{id}-state" class="state" data-testid="{id}-state">{isSet && !clear ? t('irc.secret.isSet') : clear ? t('irc.secret.willClear') : t('irc.secret.notSet')}</span>
	</div>
	{#if isSet}
		<label class="checkline"><input type="checkbox" bind:checked={clear} onchange={() => { if (clear) value = ''; }} /><span>{t('irc.secret.clear', { label })}</span></label>
	{/if}
</Field>

<style>
	.secret { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 12px; }
	.secret .input { flex: 1 1 200px; min-width: 0; }
	.state { color: var(--text-muted); font: var(--t-footnote); white-space: nowrap; }
</style>
