<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	// History: every step from the ask to the media server, newest first, with a search bar and one Filter. Routine work is left out.
	import { libraryBrief } from '#lib/mediafiles/index.ts';
	import { HistoryPage as SearchLook } from '#lib/downloads/index.ts';
	import { FollowedGroups } from '#lib/sources/index.ts';
	import SegmentedControl from '#lib/ui/SegmentedControl.svelte';
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import { onMount } from 'svelte';
	import { api } from '#lib/core/api.ts';
	import { session } from '#lib/core/session.svelte.ts';
	import type { TitleView } from '#lib/core/types.ts';

	// The Library titles and member names, for search, posters and "who".
	let titles = $state<TitleView[]>([]);
	const titleById = $derived(new Map(titles.map((t) => [t.id, t])));
	let people = $state<Map<number, string>>(new Map());
	let me = $state<number | undefined>();
	// The feed tab shows only when at least one release group is followed.
	let followed = $state(0);
	const tab = $derived(followed > 0 && page.url.searchParams.get('tab') === 'groups' ? 'groups' : 'history');
	function pick(v: string) {
		void goto(page.url.pathname + (v === 'groups' ? '?tab=groups' : ''), { replaceState: true, reset: false });
	}
	onMount(() => {
		if (session.can('settings'))
			void api
				.get<unknown[]>('/followed-groups')
				.then((r) => (followed = r.length))
				.catch(() => {});
		me = session.s.id;
		void libraryBrief()
			.then((r) => (titles = r))
			.catch(() => {});
		void api
			.get<{ users: { id: number; name: string }[] }>('/users')
			.then((r) => (people = new Map(r.users.map((u) => [u.id, u.name]))))
			.catch(() => {});
	});
</script>

<svelte:head><title>{t('downloads.page.historyTitle')}</title></svelte:head>

<!-- One heading in both tabs, so a screen reader says which page this is. -->
<h1 class="sr-only">{t('downloads.hpage.history')}</h1>
{#if followed > 0}
	<div class="tabs"><SegmentedControl fit label={t('downloads.hpage.view')} value={tab} onchange={pick} options={[{ value: 'history', label: t('downloads.hpage.history') }, { value: 'groups', label: t('downloads.hpage.groups') }]} testid="history-tabs" /></div>
{/if}
{#if tab === 'groups'}
	<FollowedGroups part="feed" />
{:else}
	<div class="hist"><SearchLook {titleById} {people} {me} /></div>
{/if}

<style>
	/* The details panel pins 16px under the top of the window. */
	.hist { --topbar: 16px; }
	.tabs { margin: 4px 0 12px; display: flex; }
</style>
