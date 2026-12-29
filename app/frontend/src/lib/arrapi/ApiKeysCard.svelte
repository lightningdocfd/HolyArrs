<script lang="ts">
	import { ask } from '#lib/ui/ask.svelte.ts';
	import { copyText } from '#lib/ui/clipboard.ts';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import Button from '#lib/ui/Button.svelte';
	import Confirm from '#lib/ui/Confirm.svelte';
	import Words from '#lib/ui/Words.svelte';
	import { to } from '#lib/core/paths.ts';
	import { outsideWay } from '#lib/ui/sensitive.ts';
	import { session } from '#lib/core/session.svelte.ts';
	import { api, ApiError } from '#lib/core/api.ts';
	import { mayOpen, plainMessage as message, sectionFor, sections } from '#lib/core/settings.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import { ago, date } from '#lib/core/format.ts';
	import type { ApiKey } from '#lib/core/types.ts';

	// API keys for other apps as Settings rows inside the page's card: make one (shown once), see when each was last used, revoke.
	// mine is My account: only the caller's own keys.
	let { mine = false }: { mine?: boolean } = $props();
	const listPath = $derived(mine ? '/auth/keys?mine=1' : '/auth/keys');
	// What a new key may do; the person's own permissions still cap it.
	const scopeChoices = [
		{ value: ['read', 'write'], label: 'arrapi.keys.scopeReadWrite' },
		{ value: ['read'], label: 'arrapi.keys.scopeRead' },
		{ value: ['all'], label: 'arrapi.keys.scopeAll' }
	];
	// Settings > API is the owner's place for scripts, which keep the full key they always got.
	// svelte-ignore state_referenced_locally
	let scope = $state<string[]>(scopeChoices[mine ? 0 : 2].value);
	let keys = $state<ApiKey[]>([]);
	let keysNote = $state('');
	let label = $state('');
	let making = $state(false);
	let fresh = $state<{ id: number; key: string; label: string } | null>(null);

	function strongNote(e: unknown): string {
		// A stale confirm asks to sign in again; other refusals say their own reason.
		return e instanceof ApiError && e.status === 403 && e.body?.code === 'reauth' ? t('arrapi.keys.signInAgain') : message(e);
	}

	// On My account the confirm box stands in for the keys until confirmed. Someone with no way to
	// confirm (no password, in by a trusted proxy) still sees their keys, with what would let them change them.
	const viaKey = $derived(mine && session.s.via === 'api_key');
	const askHere = $derived(mine && !viaKey && (session.s.localRecent || session.s.hasPassword !== false || outsideWay(session.s) !== '' || session.s.via === 'local_network'));
	const cannotConfirm = $derived(mine && !askHere);
	// Only the owner can give a password to someone in by a trusted proxy; the owner sets their own with a reset code.
	const proxyMember = $derived(session.s.authMethod === 'forward_auth' && session.s.role !== 'owner');
	// AI keys (scope mcp) belong to Settings > AI; someone who may no longer open it still revokes theirs here.
	const aiPage = sectionFor(sections, '/settings/ai');
	const shown = $derived(aiPage && mayOpen(aiPage, session.can) ? keys.filter((k) => !k.scopes?.includes('mcp')) : keys);

	function keyName(k: ApiKey) {
		const owner = k.owner ? ' · ' + t('arrapi.keys.of', { owner: k.owner }) : '';
		return `${k.label} ${k.hint}${owner}`;
	}
	// Loads again once a confirm lands, so the keys appear without a reload. Listing needs no fresh confirm.
	$effect(() => {
		if (viaKey || (askHere && !session.s.localRecent)) return;
		void (async () => {
			try {
				keys = (await api.get<{ keys: ApiKey[] }>(listPath)).keys;
				keysNote = '';
			} catch (e) {
				keysNote = strongNote(e);
			}
		})();
	});

	async function makeKey(e: SubmitEvent) {
		e.preventDefault();
		if (!label.trim()) return;
		making = true;
		try {
			const r = await api.post<{ id: number; label: string; key: string }>('/auth/keys', { label: label.trim(), scopes: scope });
			fresh = { id: r.id, key: r.key, label: r.label };
			label = '';
		} catch (err) {
			toasts.push(t('arrapi.keys.makeFail'), 'fail', { body: strongNote(err) });
			return;
		} finally {
			making = false;
		}
		// The key is made and shown; a failed reload only leaves the list a step behind.
		keys = await api.get<{ keys: ApiKey[] }>(listPath).then((r) => r.keys, () => keys);
	}

	async function revoke(k: ApiKey) {
		const prompt = t('arrapi.keys.revokeConfirm', { label: keyName(k) });
		if (!(await ask(prompt, { yes: t('ui.ask.revoke'), danger: true }))) return;
		try {
			await api.del(`/auth/keys/${k.id}`);
			keys = keys.filter((x) => x.id !== k.id);
			// A key revoked right after it was made must not stay on show as if it worked.
			if (fresh?.id === k.id) fresh = null;
			toasts.push(t('arrapi.keys.revoked'), 'ok');
		} catch (e) {
			toasts.push(t('arrapi.keys.revokeFail'), 'fail', { body: strongNote(e) });
		}
	}

	async function copy() {
		if (!fresh) return;
		try {
			if (!(await copyText(fresh.key))) throw new Error('copy');
			toasts.push(t('arrapi.keys.copied'), 'ok');
		} catch {
			toasts.push(t('arrapi.keys.copyFail'), 'fail', { body: t('arrapi.keys.copyFailBody') });
		}
	}
</script>

{#if viaKey}
	<div class="srow"><p class="notice below">{t('arrapi.keys.browserSignIn')}</p></div>
{:else if cannotConfirm}
	<div class="srow" data-testid="keys-cannot-confirm">
		<p class="notice warn below">{#if proxyMember}{t('arrapi.keys.askOwner')}{:else}<Words key="arrapi.keys.setPassword" links={{ a: to('/settings/account#profile-me') }} />{/if}</p>
	</div>
	{#if keysNote}<div class="srow"><p class="notice warn below">{keysNote}</p></div>{:else}{@render list(false)}{/if}
{:else if askHere}
	<Confirm action="link" reveal={false}>{@render keysBody()}</Confirm>
{:else}
	{@render keysBody()}
{/if}

{#snippet keysBody()}
	{#if keysNote}
		<div class="srow"><p class="notice warn below">{keysNote}</p></div>
	{:else}
		<form onsubmit={makeKey}>
			<div class="srow">
				<div class="txt"><label for="key-label">{t('arrapi.keys.name')}</label><span class="hint">{t('settings.api.nameHint')}</span></div>
				<div class="ctl"><input id="key-label" class="input" bind:value={label} placeholder={t('arrapi.keys.placeholder')} maxlength="64" autocomplete="off" /></div>
			</div>
			<div class="srow">
				<div class="txt"><label for="key-scope">{t('arrapi.keys.scope')}</label></div>
				<div class="ctl pick">
					<select id="key-scope" class="input" bind:value={scope}>
						{#each scopeChoices as c (c.label)}<option value={c.value}>{t(c.label)}</option>{/each}
					</select>
					<Button icon="key" variant="primary" type="submit" disabled={making || !label.trim()} aria-busy={making}>{t('arrapi.keys.make')}</Button>
				</div>
			</div>
		</form>
		{#if fresh}
			<div class="srow">
				<div class="fresh" role="status">
					<p class="small"><b>{fresh.label}</b>{t('arrapi.keys.freshBody')}</p>
					<code class="key mono">{fresh.key}</code>
					<div class="row acts">
						<Button icon="copy" type="button" onclick={copy}>{t('arrapi.keys.copy')}</Button>
						<Button variant="plain" type="button" onclick={() => (fresh = null)}>{t('arrapi.keys.close')}</Button>
					</div>
				</div>
			</div>
		{/if}
		{@render list(true)}
	{/if}
{/snippet}

{#snippet list(canRevoke: boolean)}
	{#each shown as k (k.id)}
		<div class="srow" data-testid="api-key">
			<div class="txt">
				<span class="label">
					{k.label} <span class="mono xs muted">{k.hint}</span>
					{#if k.scopes?.includes('mcp')}<span class="xs muted"> · {t('arrapi.keys.ai')}</span>{/if}
					{#if k.owner}<span class="xs muted"> · {t('arrapi.keys.of', { owner: k.owner })}</span>{/if}
				</span>
				<span class="hint">{k.last_used_at ? t('arrapi.keys.madeUsed', { made: date(k.created_at), ago: ago(k.last_used_at) }) : t('arrapi.keys.madeNever', { made: date(k.created_at) })}</span>
			</div>
			{#if canRevoke}
				<div class="ctl">
					<Button type="button" onclick={() => revoke(k)} aria-label={t('arrapi.keys.revokeName', { label: keyName(k) })}>{t('arrapi.keys.revoke')}</Button>
				</div>
			{/if}
		</div>
	{:else}
		<div class="srow">
			<div class="txt"><span class="label">{mine ? t('settings.api.yourKeys') : t('arrapi.keys.everyone')}</span></div>
			<div class="ctl"><span class="hint">{t('arrapi.keys.none')}</span></div>
		</div>
	{/each}
{/snippet}

<style>
	/* A key just made: shown once, so it stands out until closed. */
	.fresh {
		grid-column: 1 / -1;
		display: flex;
		flex-direction: column;
		gap: var(--s-2);
		padding: var(--s-4);
		border: 1px solid var(--ha-red);
		background: var(--ha-red-soft);
		border-radius: var(--r-btn);
	}
	/* On a phone the button goes under the menu, whose words would be cut off beside it. */
	.pick { flex-wrap: wrap; }
	.pick select { flex: 1 1 14rem; }
	.key { word-break: break-all; font-size: 14px; }
	.acts { gap: var(--s-2); }
</style>
