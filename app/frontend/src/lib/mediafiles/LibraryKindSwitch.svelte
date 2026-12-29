<!-- Movies / TV shows / Music as icons in the Library's top row, where the tab bar replaces the side menu (#3182). -->
<script lang="ts">
	import { goto } from '$app/navigation';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { to } from '#lib/core/paths.ts';
	import type { Kind } from './library.ts';
	import type { ShelfKind } from './last-kind.ts';
	import LibraryViewSwitch from './LibraryViewSwitch.svelte';
	import { partsNow } from './parts.svelte.ts';

	let { kind, kinds }: { kind: Kind; kinds: ShelfKind[] } = $props();
	const icons = { movie: 'film', show: 'tv', artist: 'music' } as const;
	const options = $derived(kinds.map((k) => ({ value: k as Kind, label: t(`mediafiles.kinds.${k}`), icon: icons[k] })));
</script>

<!-- reset: false keeps the focus on the switch, so the arrow keys go on working. -->
<div class:wait={!partsNow.answer && !partsNow.failed}>
	<LibraryViewSwitch {options} value={kind} label={t('mediafiles.libraryCards.types')} testid="library-kind" onchange={(k) => void goto(to(`/library?kind=${k}`), { reset: false })} />
</div>

<style>
	/* Until the app knows which parts are on, the switch only holds its place: no choice shows that may not be there. */
	.wait { visibility: hidden; }
</style>
