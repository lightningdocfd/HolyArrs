<script lang="ts">
	// Add or change one announce rule: who announces, in which channels, how a line reads, and where the torrent address comes from.
	import { onMount } from 'svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { api } from '#lib/core/api.ts';
	import { plainMessage as message } from '#lib/core/settings.ts';
	import Field from '#lib/ui/Field.svelte';
	import SettingsCard from '#lib/ui/SettingsCard.svelte';
	import TagInput from '#lib/ui/TagInput.svelte';
	import Button from '#lib/ui/Button.svelte';
	import IrcSecretField from './IrcSecretField.svelte';
	import { emptyRuleForm, groupsOf, ruleBody, ruleFormFrom } from './irc.ts';
	import { sendToChoices } from './api.ts';
	import type { IrcNetwork, IrcRule } from './irc-types.ts';

	let { network, rule = null, onsaved, oncancel }: { network: IrcNetwork; rule?: IrcRule | null; onsaved: () => void; oncancel: () => void } = $props();

	// svelte-ignore state_referenced_locally
	let form = $state(rule ? ruleFormFrom(rule) : emptyRuleForm());
	let busy = $state(false);
	let error = $state('');
	let downloaders = $state<{ id: number; name: string; protocol: string }[] | null>(null);
	const uid = $derived(`irc-rule-${rule?.id ?? 'new'}`);
	const sendTo = $derived(sendToChoices(downloaders ?? [], 'torrent', form.downloader_id));
	const groups = $derived([...new Set(form.lines.flatMap((l) => groupsOf(l.pattern)))]);

	// Not every account may list Downloaders; then the choice stays hidden.
	onMount(async () => {
		try {
			downloaders = (await api.get<{ downloaders: { id: number; name: string; protocol: string }[] }>('/downloaders')).downloaders ?? [];
		} catch {
			downloaders = null;
		}
	});

	function toggle(list: 'channels' | 'kinds', name: string, on: boolean) {
		form[list] = on ? [...new Set([...form[list], name])] : form[list].filter((x) => x !== name);
	}
	function addLine() {
		form.lines = [...form.lines, { pattern: '', optional: false }];
	}
	function dropLine(i: number) {
		form.lines = form.lines.filter((_, at) => at !== i);
	}

	async function save(e: SubmitEvent) {
		e.preventDefault();
		busy = true;
		error = '';
		try {
			const body = ruleBody(form, rule ?? undefined);
			if (rule) await api.put(`/irc/networks/${network.id}/rules/${rule.id}`, body);
			else await api.post(`/irc/networks/${network.id}/rules`, body);
			onsaved();
		} catch (err) {
			error = message(err);
		} finally {
			busy = false;
		}
	}
</script>

<form class="rule-form" onsubmit={save} aria-label={rule ? t('irc.rule.change', { name: rule.name }) : t('irc.rule.add')} data-testid="irc-rule-form">
	<SettingsCard title={rule ? t('irc.rule.change', { name: rule.name }) : t('irc.rule.add')}>
		<p class="small muted help" data-testid="irc-rule-help">{t('irc.rule.help', { groups: 'title, size, url, freeleech' })}</p>
		<Field id="{uid}-name" label={t('irc.rule.name')}>
			<input id="{uid}-name" class="input" bind:value={form.name} maxlength="70" required autocomplete="off" />
		</Field>
		<fieldset class="group">
			<legend class="label">{t('irc.rule.channels')}</legend>
			{#each network.channels as c (c.id)}
				<label class="checkline"><input type="checkbox" checked={form.channels.includes(c.name)} onchange={(e) => toggle('channels', c.name, e.currentTarget.checked)} /><span class="mono">{c.name}</span></label>
			{:else}
				<p class="hint">{t('irc.rule.noChannels')}</p>
			{/each}
		</fieldset>
		<Field id="{uid}-announcers" label={t('irc.rule.announcers')} hint={t('irc.rule.announcersHint')}>
			<textarea id="{uid}-announcers" class="input mono" rows="2" bind:value={form.announcers} spellcheck="false" autocomplete="off" aria-describedby="{uid}-announcers-hint"></textarea>
		</Field>
		<fieldset class="group">
			<legend class="label">{t('irc.rule.lines')}</legend>
			<p class="hint">{t('irc.rule.linesHint')}</p>
			{#each form.lines as line, i (i)}
				<div class="line">
					<input class="input mono" bind:value={line.pattern} spellcheck="false" autocomplete="off" aria-label={t('irc.rule.linePattern', { n: i + 1 })} data-testid="irc-rule-line" />
					<label class="checkline"><input type="checkbox" bind:checked={line.optional} /><span>{t('irc.rule.optional')}</span></label>
					{#if form.lines.length > 1}<Button variant="secondary" size="sm" type="button" onclick={() => dropLine(i)} aria-label={t('irc.rule.removeLine', { n: i + 1 })}>{t('irc.remove')}</Button>{/if}
				</div>
			{/each}
			<Button variant="secondary" size="sm" type="button" icon="plus" onclick={addLine}>{t('irc.rule.addLine')}</Button>
			{#if groups.length}<p class="hint" data-testid="irc-rule-groups">{t('irc.rule.groupsFound', { groups: groups.join(', ') })}</p>{/if}
		</fieldset>
		<Field id="{uid}-url" label={t('irc.rule.url')} hint={t('irc.rule.urlHint', { passkey: '{passkey}', group: '{url}' })}>
			<input id="{uid}-url" class="input mono" bind:value={form.url} spellcheck="false" autocomplete="off" required placeholder={'https://tracker.example/download/{id}?passkey={passkey}'} aria-describedby="{uid}-url-hint" />
		</Field>
		<IrcSecretField id="{uid}-passkey" label={t('irc.rule.passkey')} isSet={rule?.has_passkey ?? false} bind:value={form.passkey} bind:clear={form.clear_passkey} hint={t('irc.rule.passkeyHint')} />
		<div class="two">
			<Field id="{uid}-multi" label={t('irc.rule.multiline')} hint={t('irc.rule.multilineHint')}>
				<input id="{uid}-multi" class="input" type="number" min="0" max="600" step="0.5" bind:value={form.multiline_seconds} aria-describedby="{uid}-multi-hint" />
			</Field>
			<Field id="{uid}-prio" label={t('irc.rule.priority')} hint={t('irc.rule.priorityHint')}>
				<input id="{uid}-prio" class="input" type="number" min="1" max="50" bind:value={form.priority} aria-describedby="{uid}-prio-hint" />
			</Field>
		</div>
		<label class="checkline"><input type="checkbox" bind:checked={form.accept_notice} /><span><b>{t('irc.rule.notice')}</b><br /><span class="hint">{t('irc.rule.noticeHint')}</span></span></label>
		<fieldset class="group" data-testid="irc-rule-filters">
			<legend class="label">{t('irc.rule.filters')}</legend>
			<p class="hint">{t('irc.rule.filtersHint')}</p>
			<Field id="{uid}-freeleech" label={t('irc.rule.freeleech')} hint={t('irc.rule.freeleechHint')}>
				<select id="{uid}-freeleech" class="input" bind:value={form.freeleech} aria-describedby="{uid}-freeleech-hint">
					<option value="any">{t('irc.rule.freeleechAny')}</option>
					<option value="only">{t('irc.rule.freeleechOnly')}</option>
				</select>
			</Field>
			<Field id="{uid}-free-words" label={t('irc.rule.freeWords')} hint={t('irc.rule.freeWordsHint')}>
				<textarea id="{uid}-free-words" class="input mono" rows="2" bind:value={form.free_words} spellcheck="false" autocomplete="off" aria-describedby="{uid}-free-words-hint"></textarea>
			</Field>
			<Field id="{uid}-cats" label={t('irc.rule.categories')} hint={t('irc.rule.categoriesHint')}>
				<textarea id="{uid}-cats" class="input mono" rows="2" bind:value={form.categories} spellcheck="false" autocomplete="off" aria-describedby="{uid}-cats-hint"></textarea>
			</Field>
			<Field id="{uid}-xcats" label={t('irc.rule.excludeCategories')} hint={t('irc.rule.excludeCategoriesHint')}>
				<textarea id="{uid}-xcats" class="input mono" rows="2" bind:value={form.exclude_categories} spellcheck="false" autocomplete="off" aria-describedby="{uid}-xcats-hint"></textarea>
			</Field>
		</fieldset>
		<fieldset class="group">
			<legend class="label">{t('irc.rule.media')}</legend>
			{#each [['movie', t('irc.rule.movies')], ['tv', t('irc.rule.tvShows')], ['music', t('irc.rule.music')]] as [k, label] (k)}
				<label class="checkline"><input type="checkbox" checked={form.kinds.includes(k)} onchange={(e) => toggle('kinds', k, e.currentTarget.checked)} /><span>{label}</span></label>
			{/each}
		</fieldset>
		<Field id="{uid}-tags" label={t('irc.rule.tags')} hint={t('irc.rule.tagsHint')}>
			<TagInput id="{uid}-tags" bind:value={form.tags} describedby="{uid}-tags-hint" />
		</Field>
		{#if downloaders}
			<Field id="{uid}-send" label={t('irc.rule.sendTo')}>
				<select id="{uid}-send" class="input" bind:value={form.downloader_id}>
					<option value={0}>{t('irc.rule.sendToAny')}</option>
					{#each sendTo.choices as d (d.id)}<option value={d.id}>{d.name}</option>{/each}
				</select>
			</Field>
		{/if}
		<label class="checkline"><input type="checkbox" bind:checked={form.enabled} /><span><b>{t('irc.rule.enabled')}</b></span></label>
		<label class="checkline"><input type="checkbox" bind:checked={form.allow_local_network} /><span><b>{t('irc.rule.local')}</b><br /><span class="hint">{t('irc.rule.localHint')}</span></span></label>
		{#if error}<p class="form-error" role="alert" data-testid="irc-rule-error">{error}</p>{/if}
		<div class="row" style="margin-top: var(--s-5)">
			<Button variant="primary" type="submit" disabled={busy || !form.name.trim() || !form.url.trim()} aria-busy={busy}>{t('irc.save')}</Button>
			<Button variant="secondary" type="button" onclick={oncancel}>{t('irc.cancel')}</Button>
		</div>
	</SettingsCard>
</form>

<style>
	.rule-form { margin: 12px 0; }
	.help { margin-top: var(--s-3); }
	.group { border: 0; padding: 0; margin: var(--s-5) 0 0; }
	.two { display: grid; grid-template-columns: 1fr 1fr; gap: var(--s-3); margin-top: var(--s-4); }
	.two :global(.field + .field) { margin-top: 0; }
	.line { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 12px; margin-bottom: 8px; }
	.line .input { flex: 1 1 260px; min-width: 0; }
	textarea.input { resize: vertical; }
	@media (max-width: 600px) { .two { grid-template-columns: 1fr; } }
</style>
