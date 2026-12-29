<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { Account } from '#lib/accounts/index.ts';
	import { ApiKeysCard } from '#lib/arrapi/index.ts';
</script>

<svelte:head><title>{t('core.settings.security.label')} · HolyArrs</title></svelte:head>

{#snippet keys()}<ApiKeysCard mine />{/snippet}
<div class="account-view"><Account part="security" {keys} /></div>

<style>
	.account-view {
		width: 100%;
	}
</style>
