<!-- How far an import is, kept at the bottom of the screen wherever the page is scrolled (placed like the save bar). -->
<script lang="ts">
	import { appLocale, t } from '#lib/core/i18n/i18n.svelte.ts';
	import ProgressBar from '#lib/ui/ProgressBar.svelte';

	let {
		done,
		total,
		handed = false,
		waiting = null,
		silent = false
	}: { done: number; total: number; handed?: boolean; waiting?: { left: number; min: number } | null; silent?: boolean } = $props();
	const n = (v: number) => v.toLocaleString(appLocale());
</script>

<div class="import-progress">
	<div aria-live="polite" data-testid="adopt-progress">
		<ProgressBar value={total ? (done / total) * 100 : 0} label={t('library.import.progress')} />
		<p class="xs muted">{t('library.import.adoptCount', { done: n(done), total: n(total) })} {t(handed ? 'library.import.closeOk' : 'library.import.keepOpen')}</p>
		{#if waiting}<p class="xs muted" role="status" data-testid="adopt-waiting">{t('library.import.waiting', { left: n(waiting.left), min: n(waiting.min) })}</p>{/if}
	</div>
	{#if silent}<p class="xs silent" role="status" data-testid="not-answering">{t('library.import.stillTrying')}</p>{/if}
</div>

<style>
	.import-progress {
		position: sticky;
		bottom: 16px;
		z-index: 20;
		padding: 14px 18px;
		border-radius: var(--r-panel);
		/* The folders scroll underneath: solid, also in the see-through themes. */
		background: var(--surface-1-solid, var(--surface-1));
		box-shadow: 0 0 0 1px var(--line-strong), var(--shadow-lift);
		animation: rise var(--dur) var(--ease-out);
	}
	p { margin: 8px 0 0; font-variant-numeric: tabular-nums; }
	.silent { color: var(--fail); }
	@keyframes rise { from { opacity: 0; transform: translateY(12px); } }
	/* Sit above the mobile tab bar. */
	@media (max-width: 767px) { .import-progress { bottom: calc(var(--tabbar, 60px) + env(safe-area-inset-bottom, 0px) + 8px); } }
	@media (prefers-reduced-motion: reduce) { .import-progress { animation: none; } }
</style>
