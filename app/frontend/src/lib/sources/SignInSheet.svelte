<!-- What a site asks of the person before it signs in: a picture to read, a two-step code, or both. -->
<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { serverWords } from '#lib/core/i18n/server-words.ts';
	import { firstField } from '#lib/ui/sheet-form.ts';
	import Field from '#lib/ui/Field.svelte';
	import FormActions from '#lib/ui/FormActions.svelte';
	import Sheet from '#lib/ui/Sheet.svelte';
	import type { SignInAsk } from './types.ts';

	let {
		name,
		ask,
		failed = '',
		busy = false,
		onanswer,
		onagain,
		onclose
	}: {
		name: string;
		/** Null once the step was used: then only starting again is left. */
		ask: SignInAsk | null;
		failed?: string;
		busy?: boolean;
		onanswer: (step: string, answer: string, code: string) => void;
		onagain: () => void;
		onclose: () => void;
	} = $props();

	let open = $state(true);
	let answer = $state('');
	let code = $state('');

	// A new picture needs a new answer.
	$effect(() => {
		void ask?.step;
		answer = code = '';
	});

	// The sheet focuses the first box when it opens; a step after that has to ask for it.
	function ready(node: HTMLElement) {
		firstField(node);
		queueMicrotask(() => node.querySelector<HTMLElement>('input, button[type=submit]')?.focus());
	}

	function submit(e: SubmitEvent) {
		e.preventDefault();
		if (busy) return;
		if (ask) onanswer(ask.step, answer, code);
		else onagain();
	}
</script>

<Sheet bind:open title={t('settings.sources.signInTitle', { name })} placement="center" size="sm" {onclose}>
	{#key ask?.step}
		<form class="sign" use:ready onsubmit={submit} data-testid="source-sign-in">
			{#if failed}<p class="form-error" role="alert">{serverWords(failed)}</p>{/if}
			{#if ask?.picture}
				<img src={ask.picture} alt={t('settings.sources.signInPicture')} data-testid="sign-in-picture" />
				<Field id="si-answer" label={t('settings.sources.signInAnswer')}>
					<input id="si-answer" class="input mono" bind:value={answer} required maxlength="100" autocomplete="off" autocapitalize="off" spellcheck="false" />
				</Field>
			{/if}
			{#if ask?.code}
				<Field id="si-code" label={t('settings.sources.signInCode')} hint={t('settings.sources.signInCodeHint')}>
					<input id="si-code" class="input mono" bind:value={code} maxlength="20" autocomplete="one-time-code" spellcheck="false" aria-describedby="si-code-hint" />
				</Field>
			{/if}
			<FormActions save={ask ? t('settings.sources.signInGo') : t('settings.sources.signInAgain')} {busy} oncancel={() => (open = false)} cancelLabel={t('settings.sources.cancel')} />
		</form>
	{/key}
</Sheet>

<style>
	.sign { display: grid; gap: var(--s-4); }
	/* Pictures come in any size and are made for a white page. */
	img { max-width: 100%; min-height: 48px; justify-self: start; padding: var(--s-2); border-radius: var(--r-btn); background: #fff; }
</style>
