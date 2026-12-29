<script lang="ts">
	// One IRC network: its state, channels and announce rules, with the buttons to change them.
	import { onMount } from 'svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { api } from '#lib/core/api.ts';
	import { plainMessage as message } from '#lib/core/settings.ts';
	import { ago } from '#lib/core/format.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import { to } from '#lib/core/paths.ts';
	import { ask } from '#lib/ui/ask.svelte.ts';
	import Button from '#lib/ui/Button.svelte';
	import Icon from '#lib/ui/Icon.svelte';
	import { serverWords } from '#lib/core/i18n/server-words.ts';
	import IrcChannelForm from './IrcChannelForm.svelte';
	import IrcLog from './IrcLog.svelte';
	import IrcRuleForm from './IrcRuleForm.svelte';
	import { channelTone, channelWord, countsLine, stateTone, stateWord } from './irc.ts';
	import type { IrcChannel, IrcNetwork, IrcRule, IrcStatus } from './irc-types.ts';

	let { network, onedit, onchanged }: { network: IrcNetwork; onedit: () => void; onchanged: () => void } = $props();

	let status = $state<IrcStatus | null>(null);
	let rules = $state<IrcRule[]>([]);
	let rulesError = $state('');
	let restarting = $state(false);
	let logOf = $state<number | null>(null);
	let switching = $state<number | null>(null);
	let channelForm = $state<IrcChannel | 'new' | null>(null);
	let ruleForm = $state<IrcRule | 'new' | null>(null);

	const base = $derived(`/irc/networks/${network.id}`);
	const netState = $derived(status?.state ?? network.state);
	const lastError = $derived(status ? status.last_error : network.last_error);
	// The status answers what each channel did; until it does, the network's own list is shown.
	const reasons = $derived(new Map((status?.channels ?? []).map((c) => [c.id, c])));
	const ruleState = $derived(new Map((status?.rules ?? []).map((r) => [r.id, r])));

	async function refresh() {
		try {
			status = await api.get<IrcStatus>(`${base}/status`);
		} catch {
			// The list answered a moment ago; a status that does not come keeps the last one.
		}
	}
	async function loadRules() {
		try {
			rules = (await api.get<{ rules: IrcRule[] }>(`${base}/rules`)).rules ?? [];
			rulesError = '';
		} catch (e) {
			rulesError = message(e);
		}
	}
	async function reload() {
		await Promise.all([refresh(), loadRules()]);
		onchanged();
	}
	onMount(() => {
		void refresh();
		void loadRules();
		// State and counts move without a click, so the card follows them.
		const timer = setInterval(() => void refresh(), 2500);
		return () => clearInterval(timer);
	});

	async function restart() {
		restarting = true;
		try {
			await api.post(`${base}/restart`);
			toasts.push(t('irc.network.restarted', { name: network.name }), 'ok');
			await refresh();
		} catch (e) {
			toasts.push(t('irc.network.couldntRestart'), 'fail', { body: message(e) });
		} finally {
			restarting = false;
		}
	}
	async function removeNetwork() {
		if (!(await ask(t('irc.network.confirmRemove', { name: network.name }), { yes: t('irc.remove'), danger: true }))) return;
		try {
			await api.del(base);
			onchanged();
		} catch (e) {
			toasts.push(t('irc.network.couldntRemove'), 'fail', { body: message(e) });
		}
	}
	async function removeChannel(c: IrcChannel) {
		if (!(await ask(t('irc.channel.confirmRemove', { name: c.name }), { yes: t('irc.remove'), danger: true }))) return;
		try {
			await api.del(`${base}/channels/${c.id}`);
			await reload();
		} catch (e) {
			toasts.push(t('irc.channel.couldntRemove'), 'fail', { body: message(e) });
		}
	}
	async function setChannel(c: IrcChannel, box: HTMLInputElement) {
		switching = c.id;
		try {
			await api.put(`${base}/channels/${c.id}`, { enabled: box.checked });
			await reload();
		} catch (e) {
			box.checked = c.enabled;
			toasts.push(t('irc.channel.couldntSwitch', { name: c.name }), 'fail', { body: message(e) });
		} finally {
			switching = null;
		}
	}
	async function removeRule(r: IrcRule) {
		if (!(await ask(t('irc.rule.confirmRemove', { name: r.name }), { yes: t('irc.remove'), danger: true }))) return;
		try {
			await api.del(`${base}/rules/${r.id}`);
			await reload();
		} catch (e) {
			toasts.push(t('irc.rule.couldntRemove'), 'fail', { body: message(e) });
		}
	}
	async function saved(what: 'channel' | 'rule') {
		if (what === 'channel') channelForm = null;
		else ruleForm = null;
		await reload();
	}
</script>

<section class="net" data-testid="irc-network" aria-label={network.name}>
	<div class="head">
		<span class="ic"><Icon name="source" size={22} /></span>
		<div class="grow">
			<h2 class="name">{network.name}</h2>
			<div class="sub mono">{network.server}{network.tls ? '' : ` · ${t('irc.network.plain')}`}</div>
		</div>
		<span class="st {stateTone(netState, network.enabled)}"><i></i><span data-testid="irc-state">{stateWord(netState, network.enabled)}</span></span>
	</div>
	{#if lastError && netState !== 'connected'}<p class="note bad-text" role="status" data-testid="irc-last-error">{serverWords(lastError)}</p>{/if}
	{#if status}
		<p class="facts" data-testid="irc-counts">
			{countsLine(status.counts)}
			· {status.last_announce_at ? t('irc.lastAnnounce', { ago: ago(status.last_announce_at) }) : t('irc.noAnnounceYet')}
		</p>
		<p class="sr-only">
			<span data-testid="irc-handled">{status.counts.announces_handled}</span>
		</p>
	{/if}
	<div class="acts">
		<Button variant="secondary" size="sm" disabled={restarting || !network.enabled} aria-busy={restarting} onclick={restart} data-testid="irc-restart" aria-label={t('irc.network.restartName', { name: network.name })}>{t('irc.network.restart')}</Button>
		<Button variant="secondary" size="sm" onclick={onedit} aria-label={t('irc.network.changeName', { name: network.name })}>{t('irc.change')}</Button>
		<Button variant="secondary" size="sm" onclick={removeNetwork} aria-label={t('irc.network.removeName', { name: network.name })}>{t('irc.remove')}</Button>
	</div>

	<h3 class="sec">{t('irc.channel.title')}</h3>
	{#if channelForm}
		<IrcChannelForm networkId={network.id} channel={channelForm === 'new' ? null : channelForm} onsaved={() => saved('channel')} oncancel={() => (channelForm = null)} />
	{/if}
	{#if network.channels.length === 0 && !channelForm}
		<p class="empty" data-testid="irc-no-channels">{t('irc.channel.none')}</p>
	{:else}
		<ul class="rows" aria-label={t('irc.channel.title')}>
			{#each network.channels as c (c.id)}
				{@const live = reasons.get(c.id)}
				{@const reason = live?.reason ?? c.last_error}
				{@const joined = live ? live.joined : c.joined}
				<li class="row-item" data-testid="irc-channel">
					<label class="switch"><input type="checkbox" role="switch" checked={c.enabled} disabled={switching === c.id} onchange={(e) => setChannel(c, e.currentTarget)} aria-label={t('irc.channel.switchName', { name: c.name })} data-testid="irc-channel-switch" /><span class="sw" aria-hidden="true"></span></label>
					<span class="mono cname">{c.name}</span>
					<span class="st {channelTone({ enabled: c.enabled, joined }, reason)}"><i></i><span data-testid="irc-channel-state">{channelWord({ enabled: c.enabled, joined }, reason, netState)}</span></span>
					{#if c.has_key}<span class="tag">{t('irc.channel.hasKey')}</span>{/if}
					<span class="acts inline">
						<Button variant="secondary" size="sm" onclick={() => (logOf = logOf === c.id ? null : c.id)} aria-expanded={logOf === c.id} aria-controls="irc-log-{c.id}" aria-label={t('irc.log.openName', { name: c.name })}>{t('irc.log.button')}</Button>
						<Button variant="secondary" size="sm" onclick={() => (channelForm = c)} aria-label={t('irc.channel.changeName', { name: c.name })}>{t('irc.change')}</Button>
						<Button variant="secondary" size="sm" onclick={() => removeChannel(c)} aria-label={t('irc.channel.removeName', { name: c.name })}>{t('irc.remove')}</Button>
					</span>
					{#if logOf === c.id}<IrcLog networkId={network.id} channelId={c.id} name={c.name} id="irc-log-{c.id}" />{/if}
				</li>
			{/each}
		</ul>
	{/if}
	{#if !channelForm}<Button variant="secondary" size="sm" icon="plus" onclick={() => (channelForm = 'new')}>{t('irc.channel.add')}</Button>{/if}

	<h3 class="sec">{t('irc.rule.title')}</h3>
	{#if rulesError}<p class="form-error" role="alert">{rulesError}</p>{/if}
	{#if ruleForm}
		<IrcRuleForm {network} rule={ruleForm === 'new' ? null : ruleForm} onsaved={() => saved('rule')} oncancel={() => (ruleForm = null)} />
	{/if}
	{#if rules.length === 0 && !ruleForm}
		<p class="empty" data-testid="irc-no-rules">{t('irc.rule.none')}</p>
	{:else}
		<ul class="rows" aria-label={t('irc.rule.title')}>
			{#each rules as r (r.id)}
				{@const live = ruleState.get(r.id)}
				{@const last = live ? live.last_announce_at : r.last_announce_at}
				{@const why = live ? live.last_error : r.last_error}
				<li class="row-item" data-testid="irc-rule">
					<span class="cname">{r.name}</span>
					<span class="sub">{r.enabled ? (last ? t('irc.lastAnnounce', { ago: ago(last) }) : t('irc.noAnnounceYet')) : t('irc.rule.off')}</span>
					{#if r.preset}<span class="sub" data-testid="irc-rule-from-list">{t('irc.rule.fromList')}</span>{/if}
					{#if r.list_removed}<p class="note bad-text" role="status" data-testid="irc-rule-list-removed">{t('irc.rule.listRemoved')}</p>{/if}
					{#if r.list_changed}<p class="note bad-text" role="status" data-testid="irc-rule-list-changed">{t('irc.rule.listChanged')}</p>{/if}
					<span class="acts inline">
						<Button variant="secondary" size="sm" href={to('/settings/sources')} aria-label={t('irc.rule.sourceName', { name: r.name })}>{t('irc.rule.source')}</Button>
						<Button variant="secondary" size="sm" onclick={() => (ruleForm = r)} aria-label={t('irc.rule.changeName', { name: r.name })}>{t('irc.change')}</Button>
						<Button variant="secondary" size="sm" onclick={() => removeRule(r)} aria-label={t('irc.rule.removeName', { name: r.name })}>{t('irc.remove')}</Button>
					</span>
					{#if why}<p class="note bad-text" role="status">{serverWords(why)}</p>{/if}
				</li>
			{/each}
		</ul>
	{/if}
	{#if !ruleForm}<Button variant="secondary" size="sm" icon="plus" onclick={() => (ruleForm = 'new')} disabled={network.channels.length === 0} data-testid="irc-add-rule">{t('irc.rule.add')}</Button>{/if}
	{#if network.channels.length === 0 && !ruleForm}<p class="hint">{t('irc.rule.needChannel')}</p>{/if}
</section>

<style>
	.net { padding: 16px 18px; border: var(--sheet-edge); border-radius: var(--sheet-r); background: var(--sheet-bg); box-shadow: var(--sheet-shadow); margin-bottom: var(--s-4); }
	.head { display: flex; align-items: center; gap: 14px; }
	.ic { flex: none; color: color-mix(in srgb, var(--text) 55%, transparent); }
	.grow { flex: 1; min-width: 0; }
	.name { font: 600 17px/1.3 var(--font-ui); letter-spacing: -0.01em; overflow-wrap: anywhere; }
	.sub { color: var(--text-muted); font: 400 13px/1.3 var(--font-ui); overflow-wrap: anywhere; }
	.facts { margin: 8px 0 0; color: var(--text-muted); font: 400 13px/1.4 var(--font-ui); }
	.note { margin: 8px 0 0; font: 400 13px/1.35 var(--font-ui); }
	.bad-text { color: var(--fail-text); }
	.acts { display: flex; flex-wrap: wrap; gap: 6px; margin-top: 10px; }
	.acts.inline { margin-top: 0; margin-left: auto; }
	.sec { margin: 18px 0 6px; font: var(--t-headline); }
	.rows { list-style: none; margin: 0 0 8px; padding: 0; }
	.row-item { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 14px; padding: 8px 0; }
	.row-item + .row-item { box-shadow: inset 0 1px 0 var(--line); }
	.row-item .note { flex-basis: 100%; margin: 0; }
	.row-item .st { white-space: normal; }
	.cname { font-weight: 600; overflow-wrap: anywhere; min-width: 0; }
	.tag { padding: 1px 8px; border-radius: var(--r-pill); background: var(--surface-3); color: var(--text-muted); font: 500 12px/1.6 var(--font-ui); }
	.empty { color: var(--text-muted); margin: 4px 0 10px; }
	.st { display: inline-flex; align-items: center; gap: 6px; color: var(--text-muted); font: 500 13px/1 var(--font-ui); white-space: nowrap; }
	.st i { width: 7px; height: 7px; border-radius: 50%; background: var(--text-faint); }
	.st.ok i { background: var(--ok); box-shadow: 0 0 0 3px color-mix(in srgb, var(--ok) 18%, transparent); }
	.st.wait i { background: var(--wait); box-shadow: 0 0 0 3px color-mix(in srgb, var(--wait) 22%, transparent); }
	.st.fail i { background: var(--fail); box-shadow: 0 0 0 3px color-mix(in srgb, var(--fail) 22%, transparent); }
	@media (max-width: 760px) {
		.head { flex-wrap: wrap; }
		.acts.inline { margin-left: 0; flex-basis: 100%; }
		.acts > :global(.ui-btn) { flex: 1 1 auto; }
	}
</style>
