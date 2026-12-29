<script lang="ts">
	// Request Apps: outside request apps hand their requests to HolyArrs through its old-app API; who may request and approvals stay in Users & Access.
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import PageHeader from '#lib/ui/PageHeader.svelte';
	import SettingsCard from '#lib/ui/SettingsCard.svelte';
	import { to } from '#lib/core/paths.ts';
</script>

<svelte:head><title>{t('core.settings.requestApps.label')} · HolyArrs</title></svelte:head>

<PageHeader title={t('core.settings.requestApps.label')} />

<p class="intro" data-testid="request-apps-intro">
	{t('settings.requestApps.intro')}
	<a href={to('/settings/requests')}>{t('settings.requestApps.whoLink')}</a>
</p>

<SettingsCard id="request-apps-how" title={t('settings.requestApps.howTitle')} icon="wish">
	<p class="small muted">{t('settings.requestApps.how')}</p>
	<div class="row"><a href={to('/settings/api#seerr-card')}>{t('settings.requestApps.keyLink')}</a></div>
</SettingsCard>

<style>
	.intro { margin: 0; color: var(--text-muted); font: var(--t-subhead); }
	.intro a { color: var(--accent-text); font-weight: 500; }
	.row a { color: var(--accent-text); font-weight: 500; }
</style>
