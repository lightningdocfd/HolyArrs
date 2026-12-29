<script lang="ts">
	import { onMount } from 'svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { api } from '#lib/core/api.ts';
	import { plainMessage as message } from '#lib/core/settings.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import PageHeader from '#lib/ui/PageHeader.svelte';
	import Button from '#lib/ui/Button.svelte';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import LoadError from '#lib/ui/LoadError.svelte';
	import { SkSettings } from '#lib/ui/sk/index.ts';
	import { IrcNetworkCard, IrcNetworkForm, IrcPresetForm, type IrcNetwork, type IrcPreset, type IrcRule } from '#lib/sources/index.ts';

	let networks = $state<IrcNetwork[]>([]);
	let loaded = $state(false);
	let error = $state('');
	// 'new' opens the add form; a network opens its change form.
	let editing = $state<IrcNetwork | 'new' | null>(null);

	// The sites the announce list can set up; without any, only the forms by hand show.
	let presets = $state<IrcPreset[]>([]);
	let picking = $state(false);
	// Changes after a setup, so the cards read their rules again.
	let setups = $state(0);

	async function loadPresets() {
		try {
			presets = (await api.get<{ presets: IrcPreset[] }>('/irc/presets')).presets ?? [];
		} catch {
			presets = [];
		}
	}

	async function load() {
		try {
			networks = (await api.get<{ networks: IrcNetwork[] }>('/irc/networks')).networks ?? [];
			error = '';
		} catch (e) {
			error = message(e);
		} finally {
			loaded = true;
		}
	}
	onMount(() => {
		void load();
		void loadPresets();
	});

	async function setUp(r: IrcRule) {
		picking = false;
		toasts.push(t('irc.preset.saved', { name: r.name }), 'ok');
		await Promise.all([load(), loadPresets()]);
		setups++;
	}

	function startPicking() {
		editing = null;
		picking = true;
		void loadPresets();
	}

	async function saved(n: IrcNetwork) {
		editing = null;
		toasts.push(t('irc.network.saved', { name: n.name }), 'ok');
		await load();
	}
</script>

<svelte:head><title>{t('irc.title')} · HolyArrs</title></svelte:head>

<PageHeader title={t('irc.title')}>
	{#snippet actions()}
		{#if !editing && !picking && presets.length}<Button variant="secondary" onclick={startPicking}>{t('irc.preset.add')}</Button>{/if}
		{#if !editing && !picking && networks.length}<Button icon="plus" variant="primary" onclick={() => (editing = 'new')}>{t('irc.network.add')}</Button>{/if}
	{/snippet}
</PageHeader>

<p class="small muted lead">{t('irc.lead')}</p>

{#if picking}
	<IrcPresetForm {presets} onsaved={setUp} oncancel={() => (picking = false)} />
{/if}

{#if editing}
	{#key editing === 'new' ? 0 : editing.id}
		<IrcNetworkForm network={editing === 'new' ? null : editing} onsaved={saved} oncancel={() => (editing = null)} />
	{/key}
{/if}

{#if !loaded}
	<SkSettings rows={1} />
{:else if error && !networks.length}
	<LoadError hasData={false} message={error} onretry={load} />
{:else if networks.length === 0 && !editing && !picking}
	<EmptyState icon="source" title={t('irc.none')} text={t('irc.noneText')} action={{ label: t('irc.network.add'), onclick: () => (editing = 'new'), icon: 'plus' }} />
{:else}
	{#if error}<LoadError hasData message={error} onretry={load} />{/if}
	{#each networks as n (`${n.id}-${setups}`)}
		{#if editing !== n}<IrcNetworkCard network={n} onedit={() => (editing = n)} onchanged={load} />{/if}
	{/each}
{/if}

<style>
	.lead { margin-bottom: var(--s-4); }
</style>
