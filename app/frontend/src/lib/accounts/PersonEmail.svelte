<script lang="ts">
	// The email of a person in their People sheet, with what is wrong with it and whether anything is sent there.
	import Field from '#lib/ui/Field.svelte';
	import { api } from '#lib/core/api.ts';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { session } from '#lib/core/session.svelte.ts';
	import { onMount } from 'svelte';

	let { value = $bindable(''), error = $bindable('') }: { value: string; error: string } = $props();

	// Stays true for admins who may not read Alerts.
	let ready = $state(true);
	onMount(() => {
		if (session.can('settings'))
			api
				.get<{ alerts: { kind: string; enabled?: boolean }[] }>('/alerts')
				.then((r) => (ready = r.alerts.some((a) => a.kind === 'email' && a.enabled !== false)))
				.catch(() => {});
	});
</script>

<Field id="edit-email" label={t('settings.users.email')} hint={ready ? t('settings.users.emailHint') : t('settings.users.emailNotReady')} error={error || undefined}>
	<input
		id="edit-email"
		class="input"
		type="text"
		inputmode="email"
		autocapitalize="none"
		spellcheck="false"
		autocomplete="off"
		placeholder="person@example.com"
		bind:value
		oninput={() => (error = '')}
		aria-invalid={error ? 'true' : undefined}
		aria-describedby={error ? 'edit-email-hint edit-email-error' : 'edit-email-hint'}
	/>
</Field>
