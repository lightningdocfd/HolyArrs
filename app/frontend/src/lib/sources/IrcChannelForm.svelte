<script lang="ts">
	// Add or change one channel of a network: its name, a key if it has one, and an invite command to ask a bot for entry.
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { api } from '#lib/core/api.ts';
	import { plainMessage as message } from '#lib/core/settings.ts';
	import Field from '#lib/ui/Field.svelte';
	import Button from '#lib/ui/Button.svelte';
	import IrcSecretField from './IrcSecretField.svelte';
	import { channelBody, channelFormFrom, emptyChannelForm, inviteLimit } from './irc.ts';
	import type { IrcChannel } from './irc-types.ts';

	let { networkId, channel = null, onsaved, oncancel }: { networkId: number; channel?: IrcChannel | null; onsaved: () => void; oncancel: () => void } = $props();

	// svelte-ignore state_referenced_locally
	let form = $state(channel ? channelFormFrom(channel) : emptyChannelForm());
	let busy = $state(false);
	let error = $state('');
	const uid = $derived(`irc-ch-${networkId}-${channel?.id ?? 'new'}`);

	async function save(e: SubmitEvent) {
		e.preventDefault();
		busy = true;
		error = '';
		try {
			const body = channelBody(form);
			if (channel) await api.put(`/irc/networks/${networkId}/channels/${channel.id}`, body);
			else await api.post(`/irc/networks/${networkId}/channels`, body);
			onsaved();
		} catch (err) {
			error = message(err);
		} finally {
			busy = false;
		}
	}
</script>

<form class="chan-form" onsubmit={save} aria-label={channel ? t('irc.channel.change', { name: channel.name }) : t('irc.channel.add')} data-testid="irc-channel-form">
	<div class="two">
		<Field id="{uid}-name" label={t('irc.channel.name')} hint={t('irc.channel.nameHint')}>
			<input id="{uid}-name" class="input mono" bind:value={form.name} required maxlength="200" readonly={!!channel} autocomplete="off" spellcheck="false" placeholder="#announce" aria-describedby="{uid}-name-hint" />
		</Field>
		<IrcSecretField id="{uid}-key" label={t('irc.channel.key')} isSet={channel?.has_key ?? false} bind:value={form.key} bind:clear={form.clear_key} />
	</div>
	<!-- A tracker's invite command often carries a personal key, so it is typed like a password and never shown back. -->
	<IrcSecretField id="{uid}-invite" label={t('irc.channel.invite')} isSet={channel?.has_invite_command ?? false} bind:value={form.invite_command} bind:clear={form.clear_invite_command} maxlength={inviteLimit} placeholder={t('irc.channel.invitePlaceholder', { nick: '{nick}', channel: '{channel}' })} hint={t('irc.channel.inviteHint', { nick: '{nick}', channel: '{channel}', limit: inviteLimit })} />
	<label class="checkline"><input type="checkbox" bind:checked={form.enabled} /><span>{t('irc.channel.enabled')}</span></label>
	{#if error}<p class="form-error" role="alert" data-testid="irc-channel-error">{error}</p>{/if}
	<div class="row">
		<Button variant="primary" size="sm" type="submit" disabled={busy || !form.name.trim()} aria-busy={busy}>{t('irc.save')}</Button>
		<Button variant="secondary" size="sm" type="button" onclick={oncancel}>{t('irc.cancel')}</Button>
	</div>
</form>

<style>
	.chan-form { margin: 10px 0 4px; padding: 12px; border-radius: var(--r-btn); background: var(--surface-2); }
	.two { display: grid; grid-template-columns: 1fr 1fr; gap: var(--s-3); }
	.two :global(.field + .field) { margin-top: 0; }
	@media (max-width: 600px) { .two { grid-template-columns: 1fr; } }
</style>
