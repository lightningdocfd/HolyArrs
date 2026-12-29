<script lang="ts">
	// The last channel lines of one network and what each rule made of them.
	import { onMount } from 'svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { api } from '#lib/core/api.ts';
	import { plainMessage as message } from '#lib/core/settings.ts';
	import { ago, bytes } from '#lib/core/format.ts';
	import { logDetail, logWord } from './irc.ts';
	import type { IrcLogLine } from './irc-types.ts';

	let { networkId, id }: { networkId: number; id: string } = $props();

	let lines = $state<IrcLogLine[] | null>(null);
	let error = $state('');

	async function load() {
		try {
			lines = (await api.get<{ lines: IrcLogLine[] }>(`/irc/networks/${networkId}/log`)).lines ?? [];
			error = '';
		} catch (e) {
			error = message(e);
		}
	}
	onMount(() => {
		void load();
		const timer = setInterval(() => void load(), 2500);
		return () => clearInterval(timer);
	});
</script>

<div class="log" {id} data-testid="irc-log">
	<p class="hint">{t('irc.log.about')}</p>
	{#if error}<p class="form-error" role="alert">{error}</p>{/if}
	{#if lines && lines.length === 0}
		<p class="empty">{t('irc.log.none')}</p>
	{:else if lines}
		<!-- Channel text is other people's, so it is only ever put on the page as text. -->
		<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
		<ol class="lines" tabindex="0" aria-label={t('irc.log.title')}>
			{#each lines as l, i (i)}
				<li data-testid="irc-log-line">
					<p class="meta"><span>{ago(l.at)}</span> · <span class="mono">{l.channel}</span> · <span class="mono">{l.nick}</span></p>
					<p class="mono text" dir="auto">{l.text}</p>
					<p class="what"><b>{logWord(l)}</b>{l.rule ? ` · ${l.rule}` : ''}{logDetail(l) ? ` · ${logDetail(l)}` : ''}{l.size ? ` · ${bytes(l.size)}` : ''}</p>
				</li>
			{/each}
		</ol>
	{/if}
</div>

<style>
	.log { margin-top: 10px; }
	.lines { list-style: none; margin: 6px 0 0; padding: 0; max-height: 360px; overflow-y: auto; }
	li { padding: 8px 0; }
	li + li { box-shadow: inset 0 1px 0 var(--line); }
	p { margin: 0; overflow-wrap: anywhere; }
	.meta { color: var(--text-muted); font: 400 12px/1.4 var(--font-ui); }
	.text { font-size: 13px; line-height: 1.4; }
	.what { font: 400 13px/1.4 var(--font-ui); }
	.empty { color: var(--text-muted); }
</style>
