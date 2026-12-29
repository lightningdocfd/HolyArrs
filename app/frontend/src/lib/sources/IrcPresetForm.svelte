<script lang="ts">
	// Set up a site from the announce list: the list brings the server, channel and line format, so only what is the person's own is asked.
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { api } from '#lib/core/api.ts';
	import { plainMessage as message } from '#lib/core/settings.ts';
	import Field from '#lib/ui/Field.svelte';
	import SettingsCard from '#lib/ui/SettingsCard.svelte';
	import Button from '#lib/ui/Button.svelte';
	import IrcSecretField from './IrcSecretField.svelte';
	import { emptyPresetForm, presetBody, presetReady } from './irc.ts';
	import type { IrcPreset, IrcRule } from './irc-types.ts';

	let { presets, onsaved, oncancel }: { presets: IrcPreset[]; onsaved: (r: IrcRule) => void; oncancel: () => void } = $props();

	let id = $state('');
	let form = $state(emptyPresetForm());
	let busy = $state(false);
	let error = $state('');
	const preset = $derived(presets.find((p) => p.id === id) ?? null);

	// What was typed for one site is not carried to another.
	function pick() {
		form = emptyPresetForm();
		error = '';
	}

	async function save(e: SubmitEvent) {
		e.preventDefault();
		if (!preset) return;
		busy = true;
		error = '';
		try {
			onsaved(await api.post<IrcRule>(`/irc/presets/${preset.id}/setup`, presetBody(preset, form)));
		} catch (err) {
			error = message(err);
		} finally {
			busy = false;
		}
	}
</script>

<form class="preset-form" onsubmit={save} aria-label={t('irc.preset.add')} data-testid="irc-preset-form">
	<SettingsCard title={t('irc.preset.add')}>
		<Field id="irc-preset-site" label={t('irc.preset.site')}>
			<select id="irc-preset-site" class="input" bind:value={id} onchange={pick}>
				<option value="">{t('irc.preset.choose')}</option>
				{#each presets as p (p.id)}<option value={p.id}>{p.name}</option>{/each}
			</select>
		</Field>
		{#if preset}
			<p class="small muted" data-testid="irc-preset-about">{preset.about}</p>
			<p class="small muted mono">{preset.server} · {preset.channel}</p>
			<p class="small" data-testid="irc-preset-host">{t(preset.passkey ? 'irc.preset.passkeyGoes' : 'irc.preset.downloads', { host: preset.download_host })}</p>
			{#if preset.invite_bot && !preset.channel_added}
				<p class="small" data-testid="irc-preset-command">{t('irc.preset.command', { bot: preset.invite_bot, command: preset.invite_text })}</p>
			{/if}
			{#if preset.network_off}<p class="notice warn" role="status" data-testid="irc-preset-off">{t('irc.preset.networkOff')}</p>{/if}
			{#if preset.network_added}
				<p class="small muted" data-testid="irc-preset-added">{t('irc.preset.networkAdded')}</p>
			{:else}
				<Field id="irc-preset-nick" label={t('irc.network.nick')}>
					<input id="irc-preset-nick" class="input mono" bind:value={form.nick} required maxlength="30" autocomplete="off" spellcheck="false" />
				</Field>
				{#if preset.sign_in !== 'none'}
					<IrcSecretField id="irc-preset-password" label={t('irc.preset.password')} isSet={false} bind:value={form.password} hint={t('irc.preset.passwordHint')} />
				{/if}
				{#if preset.sign_in === 'sasl'}
					<Field id="irc-preset-account" label={t('irc.network.saslAccount')} hint={t('irc.preset.accountHint')}>
						<input id="irc-preset-account" class="input mono" bind:value={form.account} autocomplete="off" spellcheck="false" aria-describedby="irc-preset-account-hint" />
					</Field>
				{/if}
			{/if}
			{#if preset.passkey}
				<IrcSecretField id="irc-preset-passkey" label={t('irc.rule.passkey')} isSet={false} bind:value={form.passkey} hint={t('irc.rule.passkeyHint')} />
			{/if}
			{#if preset.invite_key && !preset.channel_added}
				<IrcSecretField id="irc-preset-invite" label={t('irc.preset.inviteKey')} isSet={false} bind:value={form.invite_key} hint={t('irc.preset.inviteKeyHint')} />
			{/if}
			{#if preset.channel_key && !preset.channel_added}
				<IrcSecretField id="irc-preset-channel-key" label={t('irc.channel.key')} isSet={false} bind:value={form.channel_key} />
			{/if}
		{/if}
		{#if error}<p class="form-error" role="alert" data-testid="irc-preset-error">{error}</p>{/if}
		<div class="row" style="margin-top: var(--s-5)">
			<Button variant="primary" type="submit" disabled={busy || !presetReady(preset, form)} aria-busy={busy}>{t('irc.save')}</Button>
			<Button variant="secondary" type="button" onclick={oncancel}>{t('irc.cancel')}</Button>
		</div>
	</SettingsCard>
</form>

<style>
	.preset-form { margin-bottom: var(--s-4); }
</style>
