<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import Field from '#lib/ui/Field.svelte';
	import SettingGroup from '#lib/ui/SettingGroup.svelte';
	import { clearsAfterImport, completedOf, kindWords, seedingFields, withCompleted, type Completed, type DownloaderForm } from './downloaders.ts';

	// What a Downloader form does with a download once it is imported or done seeding.
	let { form = $bindable() }: { form: DownloaderForm } = $props();
</script>

{#if seedingFields(form.kind) !== 'none'}
	{@const goals = seedingFields(form.kind) === 'goals'}
	{@const app = kindWords[form.kind]}
	<div data-testid="dl-after-seeding">
		<Field id="dl-completed" label={t('settings.downloaders.completed')} hint={!form.writable ? t('settings.downloaders.seedNeedsWritable') : completedOf(form) === 'remove' ? (goals ? t('settings.downloaders.seedRemoveHintGoal', { app }) : t('settings.downloaders.seedRemoveHint', { app })) : undefined}>
			<select id="dl-completed" class="input" value={completedOf(form)} disabled={!form.writable} onchange={(e) => (form = withCompleted(form, e.currentTarget.value as Completed))} data-testid="dl-completed">
				<option value="remove">{t('settings.downloaders.completedRemove')}</option>
				{#if form.kind === 'qbittorrent'}<option value="hide">{t('settings.downloaders.completedHide')}</option>{/if}
				<option value="keep">{t('settings.downloaders.completedKeep')}</option>
			</select>
		</Field>
		{#if form.seed_remove && form.writable}
			{#if goals}
					<Field id="dl-seed-ratio" label={t('settings.downloaders.seedRatio')} hint={t('settings.downloaders.seedRatioHint', { app })}>
							<input id="dl-seed-ratio" class="input" type="number" min="0" step="any" inputmode="decimal" bind:value={form.seed_ratio} />
						</Field>
						<Field id="dl-seed-hours" label={t('settings.downloaders.seedHours')} hint={t('settings.downloaders.seedHoursHint')} unit={t('health.unit.hours')}>
							<input id="dl-seed-hours" class="input" type="number" min="0" step="any" inputmode="decimal" bind:value={form.seed_hours} />
						</Field>
				{/if}
				<label class="checkline">
					<input type="checkbox" bind:checked={form.seed_delete_files} data-testid="dl-seed-delete" />
					<span><b>{t('settings.downloaders.seedDelete')}</b><br /><span class="hint">{t('settings.downloaders.seedDeleteHint')}</span></span>
				</label>
		{/if}
	</div>
{:else if clearsAfterImport(form.kind)}
	<SettingGroup label={t('settings.downloaders.afterImport')} testid="dl-after-import">
		<label class="checkline" class:off={!form.writable}>
			<input type="checkbox" bind:checked={form.clear_finished} disabled={!form.writable} data-testid="dl-clear-finished" />
			<span><b>{t('settings.downloaders.clearFinished')}</b><br /><span class="hint">{!form.writable ? t('settings.downloaders.seedNeedsWritable') : t('settings.downloaders.clearFinishedHint', { app: kindWords[form.kind] })}</span></span>
		</label>
	</SettingGroup>
{/if}
