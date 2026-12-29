<script lang="ts">
	// The last lines of one channel, what each rule picked out of them and what became of them.
	import { onMount } from 'svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { api } from '#lib/core/api.ts';
	import { plainMessage as message } from '#lib/core/settings.ts';
	import { ago, bytes } from '#lib/core/format.ts';
	import { logDetail, logParts, logTone, logWord, partWord } from './irc.ts';
	import type { IrcLogLine } from './irc-types.ts';

	let { networkId, channelId, name, id }: { networkId: number; channelId: number; name: string; id: string } = $props();

	let lines = $state<IrcLogLine[] | null>(null);
	let error = $state('');

	async function load() {
		try {
			lines = (await api.get<{ lines: IrcLogLine[] }>(`/irc/networks/${networkId}/channels/${channelId}/log`)).lines ?? [];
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
	<!-- Each part has its own line style as well as its color. -->
	<p class="legend" data-testid="irc-log-legend">
		{#each logParts as part (part)}<mark class={part}>{partWord(part)}</mark>{/each}
	</p>
	{#if error}<p class="form-error" role="alert">{error}</p>{/if}
	{#if lines && lines.length === 0}
		<p class="empty">{t('irc.log.none')}</p>
	{:else if lines}
		<!-- Channel text is other people's, so it is only ever put on the page as text. -->
		<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
		<ol class="lines" tabindex="0" aria-label={t('irc.log.titleOf', { name })}>
			{#each lines as l, i (i)}
				<li class={logTone(l)} data-testid="irc-log-line">
					<p class="meta"><span>{ago(l.at)}</span> · <span class="mono">{l.nick}</span></p>
					<p class="mono text" dir="auto">{#if l.parts?.length}{#each l.parts as p, n (n)}{#if p.part}<mark class={p.part} title={partWord(p.part)}><span class="sr-only">{partWord(p.part)}: </span>{p.text}</mark>{:else}{p.text}{/if}{/each}{:else}{l.text}{/if}</p>
					<p class="what"><i aria-hidden="true"></i><b>{logWord(l)}</b>{l.rule ? ` · ${l.rule}` : ''}{logDetail(l) ? ` · ${logDetail(l)}` : ''}{l.size ? ` · ${bytes(l.size)}` : ''}</p>
				</li>
			{/each}
		</ol>
	{/if}
</div>

<style>
	.log { flex-basis: 100%; min-width: 0; }
	.lines { list-style: none; margin: 6px 0 0; padding: 0; max-height: 360px; overflow-y: auto; }
	li { padding: 8px 0 8px 10px; border-inline-start: 3px solid var(--line-strong); }
	li.ok { border-inline-start-color: var(--ok); }
	li.wait { border-inline-start-color: var(--wait); }
	li.fail { border-inline-start-color: var(--fail); }
	li + li { margin-top: 6px; }
	p { margin: 0; overflow-wrap: anywhere; }
	.meta { color: var(--text-muted); font: 400 12px/1.4 var(--font-ui); }
	.text { font-size: 13px; line-height: 1.8; white-space: pre-wrap; }
	.what { font: 400 13px/1.4 var(--font-ui); }
	.what i { display: inline-block; margin-inline-end: 5px; width: 7px; height: 7px; border-radius: 50%; background: var(--text-faint); }
	.ok .what i { background: var(--ok); }
	.wait .what i { background: var(--wait); }
	.fail .what i { background: var(--fail); }
	.legend { display: flex; flex-wrap: wrap; gap: 6px 12px; margin-top: 6px; font: 400 12px/1.6 var(--font-ui); }
	/* A light tint keeps the text's own contrast. */
	mark { --mark: var(--accent); color: var(--text); background: color-mix(in srgb, var(--mark) 16%, transparent); border-bottom: 2px solid var(--mark); border-radius: 2px; padding: 0 2px; }
	mark.category { --mark: var(--info); border-bottom-style: dashed; }
	mark.size { --mark: var(--ok); border-bottom-style: dotted; border-bottom-width: 3px; }
	mark.freeleech { --mark: var(--wait); border-bottom-style: double; border-bottom-width: 4px; }
	mark.address { --mark: var(--text-muted); text-decoration: underline wavy var(--mark); text-underline-offset: 3px; border-bottom: 0; }
	.empty { color: var(--text-muted); }
</style>
