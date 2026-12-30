<script lang="ts">
	import { ask } from '#lib/ui/ask.svelte.ts';
	import { copyText } from '#lib/ui/clipboard.ts';
	import PersonText from '#lib/ui/PersonText.svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { SkSettings } from '#lib/ui/sk/index.ts';
	import Field from '#lib/ui/Field.svelte';
	import SettingsCard from '#lib/ui/SettingsCard.svelte';
	import PageHeader from '#lib/ui/PageHeader.svelte';
	import Button from '#lib/ui/Button.svelte';
	import FormActions from '#lib/ui/FormActions.svelte';
	import Icon from '#lib/ui/Icon.svelte';
	import SegmentedControl from '#lib/ui/SegmentedControl.svelte';
	import Avatar from '#lib/ui/Avatar.svelte';
	import LoadError from '#lib/ui/LoadError.svelte';
	import Sheet from '#lib/ui/Sheet.svelte';
	import { formOpenings } from '#lib/ui/sheet-form.ts';
	import MoreOptions from '#lib/ui/MoreOptions.svelte';
	import { choosePreset, presetOf, presetOptions, tickPerm, type Mix, Sessions, AppTokens, UserMediaLink, DeletePersonAsk, focusAfterAsk, InviteLinks, InviteMediaPicker, NewPeopleCard, PermLine, PersonEmail, type NewPeople, type Invite, kidLabel, ratingChoices, defaults, issuerHost, type User } from '#lib/accounts/index.ts';
	import type { AskSettings, LimitKind, LimitRow, PersonQualities, QualityLine } from '#lib/requests/index.ts';
	import { PersonFolders, QualityPicker, kindAsks, limitBody } from '#lib/requests/index.ts';
	import { onMount } from 'svelte';
	import { afterNavigate } from '$app/navigation';
	import { to } from '#lib/core/paths.ts';
	import { api, ApiError } from '#lib/core/api.ts';
	import { plainMessage as message } from '#lib/core/settings.ts';
	import { partOff } from '#lib/mediafiles/index.ts';
	import { session, type Perm } from '#lib/core/session.svelte.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import { shownPerson } from '#lib/core/plain.ts';
	import { ago } from '#lib/core/format.ts';
	import { HiddenCard } from '#lib/discover/index.ts';

	const permWord = $derived<Record<Perm, string>>({
		ask: t('settings.users.permAsk'),
		ask_four_k: t('settings.users.permAsk4k'),
		auto_approve: t('settings.users.permAutoMovies'),
		auto_approve_shows: t('settings.users.permAutoShows'),
		auto_approve_four_k: t('settings.users.permAuto4k'),
		approve: t('settings.users.permApprove'),
		manage_library: t('settings.users.permLibrary'),
		settings: t('settings.users.permSettings'),
		save_files: t('settings.users.permSaveFiles')
	});
	// What new people start with, set in the New people card; the invite form opens with it.
	let newPeople = $state<NewPeople>({ perms: [...defaults.member], options: ['ask', 'ask_four_k', 'auto_approve', 'auto_approve_shows', 'auto_approve_four_k'], to_change: 0 });
	const memberDefaults = $derived(newPeople.perms.filter((p) => session.can(p)));
	const roleWord = $derived<Record<string, string>>({ owner: t('settings.users.owner'), admin: t('settings.users.admin'), member: t('settings.users.member') });
	const providerWord: Record<string, string> = { plex: 'Plex', jellyfin: 'Jellyfin', emby: 'Emby', silo: 'Silo' };

	// Weekly ask limits, one per kind, from Request rules (absent when it is off).
	const limitFields = $derived([
		{ kind: 'movies', key: 'movies_per_week', label: t('settings.users.movieReq') },
		{ kind: 'shows', key: 'shows_per_week', label: t('settings.users.showReq') },
		{ kind: 'music', key: 'music_per_week', label: t('settings.users.musicReq') }
	] as const);
	let limits = $state<Record<number, LimitRow>>({});
	// Every line of what people can ask for, and the edited person's own choice of them.
	let qualityLines = $state<{ movie: QualityLine[]; show: QualityLine[] } | null>(null);
	let editQualities = $state<PersonQualities>({ movie: null, show: null });
	let editFolders = $state({ movie: 0, show: 0, music: 0 });
	let defaultsPerWeek = $state<Partial<Record<LimitKind, number>>>({});
	let editLimits = $state<Record<LimitKind, string>>({ movies: '', shows: '', music: '' });

	function limitWords(l: LimitRow | undefined): string {
		if (!l) return '';
		if (l.no_limit) return t('settings.users.noRequestLimit');
		return limitFields
			.map((f) => {
				const own = l[f.key];
				const per = own ?? defaultsPerWeek[f.kind];
				const used = l.used?.[f.kind] ?? 0;
				if (per === 0) return t('settings.users.noLimitFor', { what: f.label.toLowerCase() });
				return t('settings.users.limitOf', { asks: kindAsks(f.kind, used), per: per ?? t('settings.users.theDefault') }) + (own === null ? '' : ' ' + t('settings.users.own'));
			})
			.join(' · ');
	}

	let users = $state<User[]>([]);
	let invites = $state<Invite[]>([]);
	let allPerms = $state<Perm[]>(['ask', 'ask_four_k', 'auto_approve', 'auto_approve_shows', 'auto_approve_four_k', 'approve', 'manage_library', 'settings', 'save_files']);
	let loaded = $state(false);
	let error = $state('');
	let hasData = $state(false);

	let role = $state<'admin' | 'member'>('member'); // new invite
	let perms = $state<Perm[]>([...defaults.member]);
	let maxRating = $state('');
	let inviteHidden = $state<string[]>([]); // Library parts the new people never see
	let note = $state('');
	let days = $state(7);
	// A link takes one person and ends unless asked otherwise: 0 days is no end date, 0 people no limit. An admin link always takes one and ends.
	let uses = $state(1);
	let making = $state(false);
	let link = $state('');
	// Whether the link just made takes one person only, for the line above it.
	let linkOnce = $state(true);
	let mediaPick = $state<{ media_server: number; media_libraries?: string[] } | null>(null), mediaBlocked = $state(false); // owner only: the Jellyfin or Emby account a member link makes (null: none)
	// Only the owner may make a link with no end date or no limit; an admin's member links are counted and end.
	const standing = $derived(role === 'member' && session.can('owner'));

	// The person's own switches, kept per picker so choosing Custom again brings them back.
	const mixes = $state<Record<string, Mix | null>>({});
	// What a screen reader hears when a switch turns a picker to Custom: said once, as it happens.
	const said = $state<Record<string, string>>({});
	function switched(name: string, before: Perm[], after: Perm[], max: string) {
		if (presetOf(after, grantable, max) !== 'custom') said[name] = '';
		else if (presetOf(before, grantable, max) !== 'custom') said[name] = t('settings.users.custom');
	}

	// Editing one user.
	let editing = $state<User | null>(null);
	let editRole = $state<'admin' | 'member'>('member');
	let editPerms = $state<Perm[]>([]);
	let editMax = $state('');
	let editHidden = $state<string[]>([]);
	let editPersonal = $state(false);
	let editEmail = $state('');
	let emailError = $state('');
	let saving = $state(false);
	let editOpen = $state(false);
	const edits = formOpenings(() => editOpen, () => [editRole, editPerms, editMax, editHidden, editPersonal, editLimits, editQualities, editFolders, editEmail]);

	const isOwner = $derived(session.s.role === 'owner');
	// Only the owner may invite another admin.
	const roleOptions = $derived<{ value: 'admin' | 'member'; label: string }[]>([{ value: 'member', label: t('settings.users.member') }, ...(isOwner ? [{ value: 'admin' as const, label: t('settings.users.admin') }] : [])]);
	const names = $derived(new Map(users.map((u) => [u.id, u.name])));
	// Admins hand out only what they hold.
	// With Requests turned off in Features, the request parts (switches, weekly limits) hide; what people hold is kept.
	const requestsOff = $derived(partOff('wishlist'));
	const grantable = $derived(allPerms.filter((p) => session.can(p) && !(requestsOff && /^(ask|auto_approve|approve)/.test(p))));

	async function load() {
		try {
			// Limits load alongside, so each person's weekly line is there when the rows first show.
			const [u, i] = await Promise.all([api.get<{ users: User[]; perms: Perm[]; new_people?: NewPeople }>('/users'), api.get<{ invites: Invite[] }>('/users/invites'), loadLimits()]);
			users = u.users;
			allPerms = u.perms;
			if (u.new_people) {
				newPeople = u.new_people;
				// A member invite not yet touched opens with the new defaults.
				if (role === 'member' && !inviteOpen && !link) perms = [...memberDefaults];
			}
			invites = i.invites;
			hasData = true;
			error = '';
		} catch (e) {
			error = message(e);
		} finally {
			loaded = true;
		}
	}
	// Settings search links to #inv-note: open the invite sheet so the layout can find and focus that field. The sheet moves focus to its first button when it opens, so put it on the note field once the dialog is showing.
	function openInviteAtNote() {
		openInvite();
		let tries = 0;
		const put = () => {
			const el = document.getElementById('inv-note');
			if (el && el.closest('dialog')?.open) {
				if (document.activeElement !== el) el.focus();
				if (tries > 3) return;
			}
			if (tries++ < 20) setTimeout(put, 100);
		};
		setTimeout(put, 50);
	}
	afterNavigate(({ to: dest }) => {
		if (dest?.url.hash === '#inv-note') openInviteAtNote();
	});
	onMount(() => {
		if (location.hash === '#inv-note') openInviteAtNote();
		void load();
	});

	function loadLimits() {
		if (session.can('settings')) api
			.get<AskSettings>('/settings/asks')
			.then((s) => (defaultsPerWeek = { movies: s.movies_per_week, shows: s.shows_per_week, music: s.music_per_week }))
			.catch(() => {});
		return api
			.get<{ limits: LimitRow[]; lines?: { movie: QualityLine[]; show: QualityLine[] } }>('/ask-limits')
			.then((r) => {
				limits = Object.fromEntries(r.limits.map((l) => [l.user_id, l]));
				qualityLines = r.lines ?? null;
			})
			.catch(() => {}); // what was read before stays: an open sheet saves from it
	}

	function pickRole(r: 'admin' | 'member') {
		role = r;
		if (r === 'admin') {
			uses = 1;
			if (days < 1) days = 7;
		}
		mixes['invite-preset'] = null;
		maxRating = '';
		perms = (r === 'member' ? memberDefaults : defaults[r].filter((p) => session.can(p))).slice();
	}

	function savedNewPeople(next: NewPeople) {
		newPeople = next;
		if (role === 'member' && !inviteOpen && !link) perms = [...memberDefaults];
	}

	// The invite form opens as a sheet from the header; People come first.
	let inviteOpen = $state(false);
	const invitations = formOpenings(() => inviteOpen);
	function openInvite() {
		invitations.opened();
		making = false;
		inviteOpen = true;
	}

	async function makeInvite(e: SubmitEvent) {
		e.preventDefault();
		making = true;
		const sent = invitations.sent();
		try {
			const r = await api.post<{ path: string; max_uses: number }>('/users/invites', { role, perms, note: note.trim(), days, max_uses: uses, max_rating: maxRating, rating_country: 'US', hidden_parts: inviteHidden, ...(role === 'member' && mediaPick ? mediaPick : {}) });
			link = location.origin + to(r.path);
			linkOnce = r.max_uses === 1;
			if (sent.latest()) note = '';
			if (sent.shown()) inviteOpen = false;
			await load();
		} catch (err) {
			toasts.push(t('settings.users.inviteFailed'), 'fail', { body: message(err) });
		} finally {
			if (sent.latest()) making = false;
		}
	}

	async function copyLink() {
		try {
			if (!(await copyText(link))) throw new Error('copy');
			toasts.push(t('settings.users.linkCopied'), 'ok');
		} catch {
			toasts.push(t('settings.users.copyFailed'), 'fail', { body: t('settings.users.selectInstead') });
		}
	}

	// Signed-in devices: the owner sees everyone's, an admin members' (their own are in My account).
	let devicesOf = $state<User | null>(null);
	let devOpen = $state(false);
	function maySeeDevices(u: User): boolean {
		if (u.name === session.s.name) return false;
		return isOwner || u.role === 'member';
	}
	function openDevices(u: User) {
		devicesOf = u;
		devOpen = true;
	}

	let pwFor = $state<User | null>(null);
	let pwNew = $state('');
	let pwOpen = $state(false);
	const passwords = formOpenings(() => pwOpen);
	function openPassword(u: User) {
		passwords.opened();
		pwFor = u;
		pwNew = '';
		pwOpen = true;
	}
	async function savePassword(e: SubmitEvent) {
		e.preventDefault();
		const u = pwFor;
		if (!u) return;
		const sent = passwords.sent();
		try {
			await api.post(`/users/${u.id}/password`, { password: pwNew });
			toasts.push(t('settings.users.passwordSet', { name: u.name }), 'ok', { body: t('settings.users.signedOutEverywhere') });
			if (sent.shown()) pwOpen = false;
		} catch (err) {
			toasts.push(t('settings.users.passwordFailed'), 'fail', { body: message(err) });
		}
	}

	function mayChange(u: User): boolean {
		if (u.role === 'owner' || u.name === session.s.name) return false;
		return isOwner || u.role === 'member';
	}

	function openEdit(u: User) {
		edits.opened();
		saving = false;
		editing = u;
		mixes['edit-preset'] = null;
		said['edit-preset'] = '';
		editRole = u.role === 'admin' ? 'admin' : 'member';
		editPerms = [...u.perms];
		editMax = u.max_rating ?? '';
		editHidden = [...(u.hidden_parts ?? [])];
		editPersonal = !!u.personal_view;
		editEmail = u.email ?? '';
		emailError = '';
		const l = limits[u.id];
		editLimits = {
			movies: l?.movies_per_week == null ? '' : String(l.movies_per_week),
			shows: l?.shows_per_week == null ? '' : String(l.shows_per_week),
			music: l?.music_per_week == null ? '' : String(l.music_per_week)
		};
		const q = l?.qualities;
		editQualities = { movie: q?.movie ?? null, show: q?.show ?? null, movie_both: !!q?.movie_both, show_both: !!q?.show_both };
		editFolders = { movie: l?.folders?.movie ?? 0, show: l?.folders?.show ?? 0, music: l?.folders?.music ?? 0 };
		editOpen = true;
	}

	async function put(u: User, body: Record<string, unknown>, done: string, latest = () => true) {
		if (latest()) saving = true;
		try {
			await api.put(`/users/${u.id}`, body);
			toasts.push(done, 'ok');
			await load();
		} catch (e) {
			toasts.push(t('settings.users.couldntSave'), 'fail', { body: message(e) });
		} finally {
			if (latest()) saving = false;
		}
	}

	async function saveEdit(e: SubmitEvent) {
		e.preventDefault();
		if (!editing) return;
		const body: Record<string, unknown> = $state.snapshot({ perms: editPerms, max_rating: editRole === 'admin' ? '' : editMax, rating_country: 'US', hidden_parts: editHidden, personal_view: editPersonal });
		if (isOwner) body.role = editRole;
		const u = editing;
		// Only when it was changed here: they may have saved another one meanwhile.
		if (editEmail.trim() !== (u.email ?? '')) body.email = editEmail.trim();
		const sent = edits.sent();
		const row = limits[u.id];
		const own = row ? $state.snapshot(limitBody(row, editLimits, editQualities, editFolders)) : null;
		if (own === undefined) {
			toasts.push(t('settings.users.limitInvalid'), 'fail', { body: t('settings.users.limitInvalidBody') });
			return;
		}
		saving = true;
		emailError = '';
		try { // The person first: a wrong email is refused before anything is saved.
			await api.put(`/users/${u.id}`, body);
			if (u.email !== undefined && 'email' in body) u.email = String(body.email); // stored now, also when the next line fails
			if (own) await api.put(`/ask-limits/${u.id}`, own);
			toasts.push(t('settings.users.saved', { name: u.name }), 'ok');
			await load();
		} catch (err) {
			if (err instanceof ApiError && err.body.code === 'email' && sent.shown()) {
				emailError = message(err);
				document.getElementById('edit-email')?.focus();
				return;
			}
			toasts.push(t('settings.users.couldntSave'), 'fail', { body: message(err) });
			void load(); // the person may be saved already
			return;
		} finally {
			if (sent.latest()) saving = false;
		}
		if (sent.shown()) editOpen = false;
		// The same person opened again before the answer: show what was saved, not what was there before.
		const now = users.find((x) => x.id === u.id);
		if (now && !saving && editing?.id === now.id && sent.reopened()) openEdit(now);
	}

	async function setState(u: User, state: 'active' | 'disabled') {
		if (state === 'disabled' && !(await ask(t('settings.users.confirmOff', { name: u.name }), { yes: t('ui.ask.turnOff') }))) return;
		await put(u, { state }, state === 'disabled' ? t('settings.users.turnedOff', { name: u.name }) : t('settings.users.turnedOn', { name: u.name }));
	}

	// The person whose Delete was pressed; the row asks before anything goes.
	let deleting = $state<number | null>(null);
	async function deletePerson(u: User, mediaOff: boolean) {
		saving = true;
		try {
			const r = await api.del<{ media_failed?: string[] } | undefined>(`/users/${u.id}${mediaOff ? '?media=off' : ''}`);
			if (r?.media_failed?.length) toasts.push(t('settings.users.mediaOffFailed', { servers: r.media_failed.join(', ') }), 'fail');
			toasts.push(t('settings.users.deleted', { name: u.name }), 'ok');
			deleting = null;
			await load();
			focusAfterAsk(document, u.id, true);
		} catch (e) {
			toasts.push(t('settings.users.couldntDelete'), 'fail', { body: message(e) });
		} finally {
			saving = false;
		}
	}

	async function resetTwoFactor(u: User) {
		if (!(await ask(t('settings.users.confirmReset', { name: u.name }), { yes: t('ui.ask.reset') }))) return;
		try {
			await api.post(`/users/${u.id}/two-factor/reset`);
			toasts.push(t('settings.users.resetDone', { name: u.name }), 'ok');
			await load();
		} catch (e) {
			toasts.push(t('settings.users.resetFailed'), 'fail', { body: message(e) });
		}
	}

	// The owner unlinks someone's single sign-on or trusted proxy identity; the sessions it made end with it.
	const ssoWord = (k: string) => (k === 'oidc' ? t('settings.users.sso') : t('settings.users.proxy'));
	async function unlinkSSO(u: User, l: { kind: string; issuer: string }) {
		if (!(await ask(t('settings.users.confirmUnlink', { name: u.name, kind: ssoWord(l.kind) }), { yes: t('ui.ask.unlink'), danger: true }))) return;
		const body: Record<string, unknown> = { kind: l.kind, issuer: l.issuer };
		try {
			try {
				await api.post(`/users/${u.id}/sso/unlink`, body);
			} catch (e) {
				if (!(e instanceof ApiError && e.body.code === 'no_way_in')) throw e;
				if (!(await ask(t('settings.users.confirmLockout', { name: u.name }), { yes: t('ui.ask.unlink'), danger: true }))) return;
				await api.post(`/users/${u.id}/sso/unlink`, { ...body, confirm_no_way_in: true });
			}
			toasts.push(t('settings.users.unlinked', { name: u.name }), 'ok', { body: ssoWord(l.kind) });
			await load();
		} catch (e) {
			toasts.push(t('settings.users.unlinkFailed'), 'fail', { body: e instanceof ApiError && e.body.code === 'reauth' ? t('settings.users.confirmPasswordAccount') : message(e) });
		}
	}

</script>

<svelte:head><title>{t('core.settings.users.label')} · HolyArrs</title></svelte:head>

<PageHeader title={t('core.settings.users.label')}>
	{#snippet actions()}
		{#if loaded && hasData}<Button icon="plus" variant="primary" type="button" onclick={openInvite}>{t('settings.users.invite')}</Button>{/if}
	{/snippet}
</PageHeader>

{#if !loaded}
	<SkSettings rows={3} />
{:else if !hasData}
	<LoadError hasData={false} message={error} onretry={load} />
{:else}
	{#if error}<LoadError hasData={true} message={error} onretry={load} />{/if}
	{#if link}
		<div class="fresh" role="status">
			<p class="small"><b>{t('settings.users.inviteLink')}</b> {linkOnce ? t('settings.users.worksOnce') : t('settings.users.copyNow')}</p>
			<div class="row">
				<code class="key grow">{link}</code>
				<Button icon="copy" type="button" onclick={copyLink}>{t('settings.users.copy')}</Button>
				<Button variant="plain" type="button" onclick={() => (link = '')}>{t('settings.users.close')}</Button>
			</div>
		</div>
	{/if}

	<SettingsCard id="people-card" title={t('settings.users.people')}>
		<ul class="rows">
			{#each users as u (u.id)}
				<li class="person">
					<Avatar name={u.name} src={u.avatar} size={40} />
					<div class="grow">
						<div class="name">
							{u.name}
							<span class="chip {u.role === 'member' ? '' : 'red'}">{roleWord[u.role]}</span>
							{#if u.state !== 'active'}<span class="chip fail">{t('settings.users.off')}</span>{/if}
							{#if u.two_factor}<span class="chip ok">{t('settings.users.twoFactor')}</span>{/if}
							{#if u.max_rating}<span class="chip" data-testid="kid-label">{kidLabel(u.max_rating)}</span>{/if}
						</div>
						<div class="xs muted">
							{#if u.links.length}{u.links.map((l) => `${providerWord[l.provider] ?? l.provider}: ${l.name}`).join(' · ')}{' · '}
							{/if}{u.role === 'owner' ? t('settings.users.everything') : u.perms.map((p) => permWord[p]).join(', ') || t('settings.users.nothingYet')} ·
							{u.last_seen_at ? t('settings.users.seen', { ago: ago(u.last_seen_at) }) : t('settings.users.notSeen')}
						</div>
						{#if u.state === 'disabled' && u.off_reason}
							<div class="xs muted" data-testid="off-reason">{t('settings.users.removedOnServer', { word: providerWord[u.off_reason] ?? u.off_reason })}</div>
						{/if}
						{#if u.sso_links?.length}
							<ul class="sso-links" data-testid="user-sso-links">
								{#each u.sso_links as l (l.kind + l.issuer)}
									<li class="xs muted">
										<span>{l.kind === 'oidc' ? t('settings.users.ssoCap') : t('settings.users.proxyCap')}: <span class="mono">{issuerHost(l.issuer)}</span>{#if l.name}, {l.name}{/if}</span>
										{#if isOwner}
											<Button variant="secondary" type="button" onclick={() => unlinkSSO(u, l)} aria-label={t('settings.users.unlinkLabel', { kind: ssoWord(l.kind), name: u.name })}>{t('settings.users.unlink')}</Button>
										{/if}
									</li>
								{/each}
							</ul>
						{/if}
						{#if limits[u.id] && u.role !== 'owner'}
							{#if !requestsOff}<div class="xs muted" data-testid="user-limits">{t('settings.users.thisWeek', { limits: limitWords(limits[u.id]) })}</div>{/if}
						{/if}
					</div>
					{#if mayChange(u) || maySeeDevices(u) || isOwner}
						<div class="row acts">
							{#if maySeeDevices(u)}
								<Button variant="secondary" type="button" onclick={() => openDevices(u)} aria-label={t('settings.users.devicesOf', { name: u.name })}>{t('settings.users.devices')}</Button>
							{/if}
						{#if mayChange(u)}
							<Button type="button" onclick={() => openEdit(u)} aria-label={t('settings.users.changeName', { name: u.name })}>{t('settings.users.change')}</Button>
							<Button variant="secondary" type="button" onclick={() => openPassword(u)} aria-label={t('settings.users.setPasswordFor', { name: u.name })}>{t('settings.users.setPasswordLabel')}</Button>
							{#if u.two_factor}
								<Button variant="secondary" type="button" onclick={() => resetTwoFactor(u)} aria-label={t('settings.users.resetFor', { name: u.name })}
									>{t('settings.users.resetTwoFactor')}</Button>
							{/if}
							{#if u.state === 'active'}
								<Button variant="secondary" type="button" onclick={() => setState(u, 'disabled')} disabled={saving} aria-label={t('settings.users.turnOffName', { name: u.name })}
									>{t('settings.users.turnOff')}</Button>
							{:else}
								<Button type="button" onclick={() => setState(u, 'active')} disabled={saving} aria-label={t('settings.users.turnOnName', { name: u.name })}
									>{t('settings.users.turnOn')}</Button>
							{/if}
							<Button variant="plain" type="button" onclick={() => (deleting = u.id)} disabled={saving} aria-label={t('settings.users.deleteName', { name: u.name })}
								data-testid="user-delete" data-user={u.id}>{t('settings.users.delete')}</Button>
						{/if}
						{#if isOwner}<UserMediaLink user={u} links={u.links} onchange={load} />{/if}
						</div>
					{/if}
					{#if deleting === u.id}
						<DeletePersonAsk name={u.name} userId={u.id} {isOwner} busy={saving} onyes={(off) => deletePerson(u, off)} onno={() => ((deleting = null), queueMicrotask(() => focusAfterAsk(document, u.id, false)))} />
					{/if}
				</li>
			{/each}
		</ul>
	</SettingsCard>

	<NewPeopleCard people={newPeople} {permWord} {isOwner} onsaved={savedNewPeople} onapplied={load} />

	{#if hasData}<HiddenCard people={names} />{/if}
	<InviteLinks {isOwner} {invites} {roleWord} onchange={load} />
{/if}

<!-- Library access (#1346): a part turned off here is never shown to the person. Never offered for the owner. -->
{#snippet libraryAccess(hidden: string[], set: (next: string[]) => void, name: string)}
	<fieldset class="field" aria-describedby="{name}-hint">
		<legend class="label">{t('settings.users.libraryAccess')}</legend>
		{#each [['movies', t('settings.users.accessMovies')], ['shows', t('settings.users.accessShows')], ['music', t('settings.users.accessMusic')]] as [part, label] (part)}
			<label class="checkline"><input type="checkbox" data-testid="{name}-{part}" checked={!hidden.includes(part)} onchange={(e) => set(e.currentTarget.checked ? hidden.filter((x) => x !== part) : [...hidden, part])} /><span>{label}</span></label>
		{/each}
		<span id="{name}-hint" class="hint">{t('settings.users.libraryAccessHint')}</span>
	</fieldset>
{/snippet}

{#snippet presetPicker(list: Perm[], set: (next: Perm[]) => void, name: string, max: string, setMax: (m: string) => void)}
	{@const current = presetOf(list, grantable, max)}
	<div class="field">
		<span class="label" aria-hidden="true">{t('settings.users.preset')}</span>
		<SegmentedControl
			label={t('settings.users.preset')}
			testid={name}
			wrap
			options={presetOptions(grantable, t('settings.users.custom'), current === 'custom' || !!mixes[name])}
			value={current}
			onchange={(v) => {
				said[name] = '';
				const r = choosePreset(v, grantable, { perms: list, max }, mixes[name] ?? null);
				mixes[name] = r.saved;
				if (r.mix) {
					set(r.mix.perms);
					setMax(r.mix.max);
				}
			}}
		/>
		<span class="hint mix" class:unseen={current !== 'custom'} aria-hidden={current !== 'custom'}>{t('settings.users.customHint')}</span>
		<span class="sr-only" aria-live="polite" data-testid="{name}-said">{current === 'custom' ? (said[name] ?? '') : ''}</span>
	</div>
	{#if max}
		<div class="field">
			<span class="label" aria-hidden="true">{t('settings.users.ageRating')}</span>
			<SegmentedControl
				label={t('settings.users.ageRating')}
				testid="{name}-rating"
				options={ratingChoices.map((c) => ({ value: c.value, label: c.value }))}
				value={max}
				onchange={(v) => setMax(v)}
			/>
			<span class="hint" aria-live="polite">{ratingChoices.find((c) => c.value === max)?.hint ?? ''}</span>
		</div>
	{/if}
{/snippet}

<Sheet bind:open={devOpen} title={devicesOf ? t('settings.users.devicesOf', { name: devicesOf.name }) : ''} placement="center" size="lg" onclose={() => (devicesOf = null)}>
	{#if devicesOf}
		<Sessions path="/users/{devicesOf.id}/sessions" name={devicesOf.name} />
		<AppTokens path="/users/{devicesOf.id}/app-tokens" />
	{/if}
	{#snippet footer()}<FormActions oncancel={() => (devOpen = false)} cancelLabel={t('settings.users.close')} />{/snippet}
</Sheet>

<Sheet bind:open={pwOpen} title={pwFor ? t('settings.users.newPasswordFor', { name: pwFor.name }) : ''} description={pwFor ? t('settings.users.passwordNote', { name: pwFor.name }) : undefined} size="sm" onclose={() => { pwFor = null; pwNew = ''; }}>
	{#if pwFor}
		<form id="user-password" onsubmit={savePassword}>
			<Field id="pw-new" label={t('settings.users.newPasswordLabel')}>
				<input id="pw-new" class="input" type="password" autocomplete="new-password" bind:value={pwNew} required />
			</Field>
		</form>
	{/if}
	{#snippet footer()}<FormActions save={t('settings.users.setPasswordLabel')} form="user-password" disabled={!pwNew} oncancel={() => (pwOpen = false)} cancelLabel={t('settings.users.cancel')} />{/snippet}
</Sheet>

<Sheet bind:open={editOpen} title={editing ? t('settings.users.change2', { name: editing.name }) : ''} placement="center" size="lg" onclose={() => (editing = null)}>
	{#if editing}
		<form id="user-edit" onsubmit={saveEdit}>
			{#if isOwner}
				<div class="field">
					<span class="label" aria-hidden="true">{t('settings.users.role')}</span>
					<SegmentedControl
						label={t('settings.users.role')}
						testid="edit-role"
						options={[{ value: 'member', label: t('settings.users.member') }, { value: 'admin', label: t('settings.users.admin') }]}
						bind:value={editRole}
						onchange={(r) => { mixes['edit-preset'] = null; editPerms = [...defaults[r]]; editMax = ''; }}
					/>
				</div>
			{/if}
			{#if editRole === 'member'}
				{@render presetPicker(editPerms, (next) => (editPerms = next), 'edit-preset', editMax, (m) => (editMax = m))}
			{/if}
			<fieldset class="field">
				<legend class="label">{t('settings.users.may')}</legend>
				{#each grantable as p (p)}
					<PermLine perms={editPerms} {p} {permWord} onchange={(on) => { const next = tickPerm(editPerms, p, on); switched('edit-preset', editPerms, next, editMax); editPerms = next; }} />
				{/each}
			</fieldset>
			{@render libraryAccess(editHidden, (next) => (editHidden = next), 'edit-access')}
			{#if editRole === 'member'}
				<fieldset class="field">
					<legend class="label">{t('settings.users.personalView')}</legend>
					<label class="checkline"><input type="checkbox" data-testid="edit-personal-view" bind:checked={editPersonal} /><span>{t('settings.users.personalViewText')}</span></label>
				</fieldset>
			{/if}
			{#if editing.email !== undefined}
				<PersonEmail bind:value={editEmail} bind:error={emailError} />
			{/if}
			{#if !requestsOff && limits[editing.id] && !limits[editing.id].no_limit}
				<fieldset class="field" aria-describedby="limits-hint">
					<legend class="label">{t('settings.users.weeklyLimit')}</legend>
					<div class="limit-row">
						{#each limitFields as f (f.kind)}
							<Field id="limit-{f.kind}" label={f.label}>
								<input
									id="limit-{f.kind}"
									class="input"
									type="number"
									min="0"
									max="1000"
									inputmode="numeric"
									placeholder={t('settings.users.defaultN', { n: defaultsPerWeek[f.kind] ?? '?' })}
									bind:value={editLimits[f.kind]}
								/>
							</Field>
						{/each}
					</div>
					<span id="limits-hint" class="hint">{t('settings.users.limitsHint')}</span>
				</fieldset>
			{:else if limits[editing.id]?.no_limit}
				<p class="hint">{t('settings.users.noWeeklyLimit', { name: editing.name })}</p>
			{/if}
			{#if limits[editing.id]}
				<PersonFolders bind:value={editFolders} />
				{#if qualityLines}<QualityPicker lines={qualityLines} bind:value={editQualities} noFourK={!editPerms.includes('ask_four_k')} needs={t('settings.users.needs', { what: permWord.ask_four_k })} />{/if}
			{/if}
			<HiddenCard people={names} userId={editing.id} />
		</form>
	{/if}
	{#snippet footer()}<FormActions save={t('settings.users.save')} form="user-edit" busy={saving} oncancel={() => (editOpen = false)} cancelLabel={t('settings.users.cancel')} />{/snippet}
</Sheet>

<Sheet bind:open={inviteOpen} title={t('settings.users.invite')} placement="center" size="lg">
	<div id="invite-card">
		{#if uses === 1 && days !== 0}<p class="small muted" style="margin-bottom: var(--s-4)">{t('settings.users.oneTime')}</p>{/if}
		<form class="invite" id="invite-form" onsubmit={makeInvite}>
			<div class="field">
				{#if roleOptions.length > 1}
					<span class="label" aria-hidden="true">{t('settings.users.role')}</span>
					<SegmentedControl label={t('settings.users.role')} testid="invite-role" options={roleOptions} value={role} onchange={pickRole} />
				{:else}
					<!-- Only one role to give: a plain value, not a bar with nothing to pick. -->
					<span class="label">{t('settings.users.role')}</span>
					<span class="value" data-testid="invite-role">{roleOptions[0].label}</span>
				{/if}
			</div>
			{@render presetPicker(perms, (next) => (perms = next), 'invite-preset', maxRating, (m) => (maxRating = m))}
			<fieldset class="field">
				<legend class="label">{t('settings.users.may')}</legend>
				{#each grantable as p (p)}
					<PermLine {perms} {p} {permWord} onchange={(on) => { const next = tickPerm(perms, p, on); switched('invite-preset', perms, next, maxRating); perms = next; }} />
				{/each}
			</fieldset>
			{@render libraryAccess(inviteHidden, (next) => (inviteHidden = next), 'invite-access')}
			<div class="row">
				<div class="field grow">
					<label for="inv-note">{t('settings.users.note')}</label>
					<input id="inv-note" class="input" bind:value={note} maxlength="100" placeholder={t('settings.users.noteExample')} />
				</div>
				<!-- 0 days is a link with no end date; an admin link always has one. -->
				<Field id="inv-days" label={t('settings.users.days')} hint={standing ? t('settings.users.zeroNoLimit') : undefined}>
					<input id="inv-days" class="input" type="number" min={standing ? 0 : 1} max="30" bind:value={days} aria-describedby={standing ? 'inv-days-hint' : undefined} style="max-width: 120px" />
				</Field>
			</div>
			{#if role === 'member'}
				<!-- A link that stays valid or takes several people only ever makes members. Folded away, so the plain one-time invite stays as short as it was. -->
				<MoreOptions id="inv-more">
					<Field id="inv-uses" label={t('settings.users.uses')} hint={standing ? t('settings.users.zeroNoLimit') : undefined}>
						<input id="inv-uses" class="input" type="number" min={standing ? 0 : 1} max="1000" bind:value={uses} aria-describedby={standing ? 'inv-uses-hint' : undefined} style="max-width: 120px" />
					</Field>
					{#if isOwner}<InviteMediaPicker bind:pick={mediaPick} bind:blocked={mediaBlocked} />{/if}
				</MoreOptions>
			{/if}
		</form>
	</div>
	<!-- In the footer, so the main button stays on screen however long the form grows. -->
	{#snippet footer()}<Button icon="plus" variant="primary" type="submit" form="invite-form" disabled={making || (role === 'member' && mediaBlocked)} aria-busy={making}>{t('settings.users.makeInvite')}</Button>{/snippet}
</Sheet>

<style>
	.sso-links { list-style: none; margin: 4px 0 0; padding: 0; display: grid; gap: 2px; }
	.sso-links li { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 8px; min-width: 0; }
	.sso-links .mono { overflow-wrap: anywhere; }
	.name {
		font-weight: var(--weight-semibold);
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--s-2);
	}
	.fresh {
		padding: var(--s-4);
		border: 1px solid var(--ha-red);
		background: var(--ha-red-soft);
		border-radius: var(--r-btn);
		margin-bottom: var(--s-4);
	}
	.key {
		padding: 10px var(--s-3);
		background: var(--surface-2);
		border-radius: var(--r-sm);
		overflow-wrap: anywhere;
		font-size: var(--text-sm);
		font-family: var(--font-mono);
	}
	fieldset {
		border: 0;
		padding: 0;
		margin: 0 0 var(--s-3);
	}
	/* A legend starts where the plain labels of the bars above it start. */
	legend {
		padding: 0;
	}
	/* The fold starts beside the hint under the days box, not below it, so the main button stays on a phone's screen. */
	.invite :global(.more-options) {
		margin-top: -8px;
	}
	/* A shorter fold line, the height the details lines on a title page have. */
	.invite :global(.more-options summary) {
		min-height: 32px;
	}
	/* A legend is not a flex child of the column, so float it to keep the label gap other rows have. */
	.invite fieldset.field > legend {
		float: left;
	}
	.value {
		font: var(--t-callout);
		font-weight: 400;
		color: var(--text);
	}
	/* The Custom hint always holds its lines, so the switches under it stay put when it shows. */
	.unseen {
		visibility: hidden;
	}
	/* A phone has no room to hold those lines: there the hint is only read out. */
	@media (max-width: 767px) {
		.mix {
			position: absolute;
			width: 1px;
			height: 1px;
			overflow: hidden;
			clip-path: inset(50%);
			white-space: nowrap;
		}
	}
	/* Two lines per person: who they are and what they may do, then their buttons under the name, so a long row of buttons never squeezes the words. */
	li.person {
		display: grid;
		grid-template-columns: 40px minmax(0, 1fr);
		gap: var(--s-3);
		align-items: start;
	}
	li.person > :not(:first-child) {
		grid-column: 2;
	}
	li.person > .acts {
		flex-wrap: wrap;
		justify-content: flex-start;
		margin: 0;
	}
	@media (max-width: 600px) { li.person > .acts { grid-column: 1 / -1; } }
	.limit-row {
		display: grid;
		grid-template-columns: repeat(3, minmax(0, 1fr));
		align-items: end;
		gap: var(--s-2);
		margin-bottom: var(--s-2);
	}
	/* The three boxes line up: no stacked-field gap between them. */
	.limit-row > :global(.field) {
		margin: 0;
	}
	@media (max-width: 600px) {
		.limit-row {
			grid-template-columns: 1fr;
		}
	}
</style>
