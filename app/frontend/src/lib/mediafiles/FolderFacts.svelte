<script lang="ts">
	// A Library folder's free space, full path and state: the same words on its card and at the top of its settings.
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import type { LibraryFolder } from '#lib/core/types.ts';
	import { freeParts, shownHealth, sizeParts } from './folder-card.ts';

	let { folder: f, tone, health, whyDoc = '' }: { folder: LibraryFolder; tone: string; health: string; /** Where the "Why?" beside a state that is not fine goes; the card is one button, so it leaves the link out. */ whyDoc?: string } = $props();
	const size = $derived(sizeParts(f.free_space));
	const words = $derived(freeParts(f.free_space).map((w) => w.trim()));
</script>

<!-- Only these states come with a measured number: for a folder that is missing or cannot be written to, the server has none and sends 0. -->
{#if f.health === 'ok' || f.health === 'no_hardlink' || shownHealth(f) === 'unknown'}<span class="free">{#if words[0]}<span class="fw">{words[0]}</span>{/if}<b>{size.num}</b><small>{size.unit}</small>{#if words[1]}<span class="fw">{words[1]}</span>{/if}</span>{/if}
<span class="where"><bdi dir="ltr">{f.path}</bdi></span>
<span class="st {tone}"><i></i><span>{health}{#if whyDoc && tone !== 'ok' && !f.other_drive}{' '}<a class="why-link" href={whyDoc} target="_blank" rel="noopener noreferrer">{t('settings.libraryFolders.whyCopies')}</a>{/if}</span></span>
<!-- Why the hardlink test could not run, in the server's words. -->
{#if shownHealth(f) === 'unknown' && !f.other_drive}<span class="where">{f.health_reason}</span>{/if}

<style>
	/* Free room: the number large, the unit small beside it, as on the Home storage tile. */
	.free { display: flex; align-items: baseline; flex-wrap: wrap; gap: 0 6px; font-variant-numeric: tabular-nums; }
	.free b { font: 800 34px/1 var(--font-display); letter-spacing: -0.04em; color: var(--text); }
	.free small, .free .fw { font: 500 13px/1.2 var(--font-ui); color: var(--text-muted); }
	.free small { margin-inline-start: -2px; }
	/* The whole path, wrapped at any character so a long one never runs out of the card. */
	.where { display: block; color: var(--text-muted); font: 400 13px/1.45 var(--font-ui); overflow-wrap: anywhere; }
	/* The state is a quiet pill; a long state in any language wraps inside it. */
	.st { align-self: flex-start; flex: 0 1 auto; display: inline-flex; gap: 6px; max-width: 100%; min-width: 0; padding: 4px 10px; border-radius: min(var(--r-pill), 12px); background: var(--surface-2); color: var(--text-muted); font: 500 12px/1.3 var(--font-ui); }
	.st i { flex: none; width: 7px; height: 7px; margin-top: 4px; border-radius: 50%; background: var(--ok); box-shadow: 0 0 0 3px color-mix(in srgb, var(--ok) 18%, transparent); }
	.st.wait { color: var(--wait-text, var(--text)); background: color-mix(in srgb, var(--wait) 14%, transparent); }
	.st.fail { color: var(--fail-text, var(--text)); background: color-mix(in srgb, var(--fail) 12%, transparent); }
	.st.wait i { background: var(--wait); box-shadow: 0 0 0 3px color-mix(in srgb, var(--wait) 22%, transparent); }
	.st.fail i { background: var(--fail); box-shadow: 0 0 0 3px color-mix(in srgb, var(--fail) 22%, transparent); }
	.st .why-link { color: inherit; text-decoration: underline; text-underline-offset: 2px; }
	@container settings (max-width: 600px) {
		.free b { font-size: 30px; }
	}
</style>
