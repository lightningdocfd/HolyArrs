<script lang="ts">
	// Add or change one IRC network: where to connect, who to be, and the optional passwords.
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { api } from '#lib/core/api.ts';
	import { plainMessage as message } from '#lib/core/settings.ts';
	import Field from '#lib/ui/Field.svelte';
	import SettingsCard from '#lib/ui/SettingsCard.svelte';
	import Button from '#lib/ui/Button.svelte';
	import IrcSecretField from './IrcSecretField.svelte';
	import { channelSecrets, emptyNetworkForm, hasPassword, networkBody, networkFormFrom, secretsExposed } from './irc.ts';
	import type { IrcNetwork } from './irc-types.ts';

	let { network = null, onsaved, oncancel }: { network?: IrcNetwork | null; onsaved: (n: IrcNetwork) => void; oncancel: () => void } = $props();

	// The form starts from the network it was opened for; it is not reopened for another one.
	// svelte-ignore state_referenced_locally
	let form = $state(network ? networkFormFrom(network) : emptyNetworkForm());
	let busy = $state(false);
	let error = $state('');

	async function save(e: SubmitEvent) {
		e.preventDefault();
		busy = true;
		error = '';
		try {
			const body = networkBody({ ...form, clear_channel_secrets: dropChannelSecrets });
			onsaved(network ? await api.put<IrcNetwork>(`/irc/networks/${network.id}`, body) : await api.post<IrcNetwork>('/irc/networks', body));
		} catch (err) {
			error = message(err);
		} finally {
			busy = false;
		}
	}

	// Without TLS a password travels in plain text; the server sends a saved one that way only once it is typed again.
	const plainPasswords = $derived(!form.tls && hasPassword(network, form));
	// The network form cannot take the channel keys and invite commands typed again, so a new host or TLS turned off removes them.
	const dropChannelSecrets = $derived(secretsExposed(network, form) && channelSecrets(network));
	const title = $derived(network ? t('irc.network.change', { name: network.name }) : t('irc.network.add'));
</script>

<form class="irc-form" onsubmit={save} aria-label={title} data-testid="irc-network-form">
	<SettingsCard {title}>
		<div class="two">
			<Field id="irc-name" label={t('irc.network.name')}>
				<input id="irc-name" class="input" bind:value={form.name} maxlength="70" required autocomplete="off" />
			</Field>
			<Field id="irc-server" label={t('irc.network.server')} hint={t('irc.network.serverHint')}>
				<input id="irc-server" class="input mono" bind:value={form.server} required autocomplete="off" spellcheck="false" placeholder="irc.example.org:6697" aria-describedby="irc-server-hint" />
			</Field>
		</div>
		<label class="checkline">
			<input type="checkbox" bind:checked={form.tls} />
			<span><b>{t('irc.network.tls')}</b><br /><span class="hint">{t('irc.network.tlsHint')}</span></span>
		</label>
		{#if plainPasswords}<p class="notice warn" role="status" data-testid="irc-plain-hint">{t('irc.network.plainPasswords')}</p>{/if}
		{#if dropChannelSecrets}<p class="notice warn" role="status" data-testid="irc-channel-secrets-hint">{t('irc.network.channelSecretsGo')}</p>{/if}
		<div class="two">
			<Field id="irc-nick" label={t('irc.network.nick')}>
				<input id="irc-nick" class="input mono" bind:value={form.nick} required maxlength="30" autocomplete="off" spellcheck="false" />
			</Field>
			<Field id="irc-user" label={t('irc.network.user')} hint={t('irc.network.userHint')}>
				<input id="irc-user" class="input mono" bind:value={form.username} maxlength="30" autocomplete="off" spellcheck="false" aria-describedby="irc-user-hint" />
			</Field>
			<Field id="irc-real" label={t('irc.network.realName')}>
				<input id="irc-real" class="input" bind:value={form.real_name} maxlength="100" autocomplete="off" />
			</Field>
		</div>
		<IrcSecretField id="irc-server-pass" label={t('irc.network.serverPassword')} isSet={network?.has_server_password ?? false} bind:value={form.server_password} bind:clear={form.clear_server_password} hint={t('irc.network.serverPasswordHint')} />
		<fieldset class="group">
			<legend class="label">{t('irc.network.sasl')}</legend>
			<div class="two">
				<Field id="irc-sasl-account" label={t('irc.network.saslAccount')}>
					<input id="irc-sasl-account" class="input mono" bind:value={form.sasl_account} autocomplete="off" spellcheck="false" disabled={form.clear_sasl} />
				</Field>
				<IrcSecretField id="irc-sasl-pass" label={t('irc.network.saslPassword')} isSet={network?.has_sasl_password ?? false} bind:value={form.sasl_password} bind:clear={form.clear_sasl} />
			</div>
		</fieldset>
		<IrcSecretField id="irc-nickserv-pass" label={t('irc.network.nickservPassword')} isSet={network?.has_nickserv_password ?? false} bind:value={form.nickserv_password} bind:clear={form.clear_nickserv_password} hint={t('irc.network.nickservHint')} />
		<label class="checkline">
			<input type="checkbox" bind:checked={form.enabled} />
			<span><b>{t('irc.network.enabled')}</b></span>
		</label>
		<label class="checkline">
			<input type="checkbox" bind:checked={form.allow_local_network} />
			<span><b>{t('irc.network.local')}</b><br /><span class="hint">{t('irc.network.localHint')}</span></span>
		</label>
		{#if error}<p class="form-error" role="alert" data-testid="irc-form-error">{error}</p>{/if}
		<div class="row" style="margin-top: var(--s-5)">
			<Button variant="primary" type="submit" disabled={busy || !form.name.trim() || !form.server.trim() || !form.nick.trim()} aria-busy={busy}>{t('irc.save')}</Button>
			<Button variant="secondary" type="button" onclick={oncancel}>{t('irc.cancel')}</Button>
		</div>
	</SettingsCard>
</form>

<style>
	.two { display: grid; grid-template-columns: 1fr 1fr; gap: var(--s-3); margin-top: var(--s-4); }
	.two :global(.field + .field) { margin-top: 0; }
	.group { border: 0; padding: 0; margin: var(--s-5) 0 0; }
	@media (max-width: 600px) { .two { grid-template-columns: 1fr; } }
</style>
