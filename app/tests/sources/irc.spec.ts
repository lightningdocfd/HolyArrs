import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';
import { owner, signIn } from '../helpers/helpers.ts';
import { indexerPort, ircControlPort, ircPort } from '../fakes/index.mjs';

// IRC announce against the fake IRC network in fakes/irc.mjs: a network, a channel and a rule are added in the page, the
// network joins, an announce said by the fake is read, and the page shows each step. Nothing reaches a real IRC server.
test.describe.configure({ mode: 'serial' });

let page: Page;
const control = `http://127.0.0.1:${ircControlPort}`;
const passwordWord = ['lab', 'server', 'secret'].join('-');
const passkeyWord = ['lab', 'pass', 'key', '1234'].join('-');

async function fake<T = unknown>(method: 'GET' | 'POST', path: string, data?: unknown): Promise<T> {
	const r = await page.request.fetch(`${control}${path}`, { method, data });
	return (await r.json()) as T;
}
const handled = async () => Number((await page.getByTestId('irc-handled').first().textContent()) ?? '0');

test.beforeAll(async ({ browser }) => {
	page = await (await browser.newContext()).newPage();
	await signIn(page, owner());
	await fake('POST', '/reset');
});

test('an empty page invites the first network, and a bad address is refused in plain words', async () => {
	await page.goto('/settings/irc');
	await expect(page.getByRole('heading', { level: 1, name: 'IRC announce' })).toBeVisible();
	await expect(page.getByRole('heading', { name: 'No IRC networks yet' })).toBeVisible();
	await page.getByRole('button', { name: 'Add an IRC network' }).click();
	await page.getByLabel('Name', { exact: true }).fill('Lab IRC');
	await page.getByLabel('Server', { exact: true }).fill('irc://not-a-server');
	await page.getByLabel('Nick', { exact: true }).fill('holylab');
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByTestId('irc-form-error')).toContainText('The server must look like');
	await expect(page.getByRole('heading', { name: 'No IRC networks yet' })).toHaveCount(0);
});

test('a network is added, shows its state and joins; its password is never shown back', async () => {
	// The same form, now with a good address. TLS is on until it is turned off for the plain fake.
	const tls = page.getByLabel('Use TLS');
	await expect(tls).toBeChecked();
	await tls.uncheck();
	await page.getByLabel('Server', { exact: true }).fill(`127.0.0.1:${ircPort}`);
	await page.getByLabel('Server password', { exact: true }).fill(passwordWord);
	// Without TLS the form says a password travels as plain text.
	await expect(page.getByTestId('irc-plain-hint')).toContainText('Without TLS');
	await page.getByText('Reach the local network', { exact: true }).click();
	await page.getByRole('button', { name: 'Save', exact: true }).click();

	const net = page.getByTestId('irc-network').filter({ hasText: 'Lab IRC' });
	await expect(net).toBeVisible();
	await expect(net.getByTestId('irc-state')).toHaveText('Connected', { timeout: 30_000 });
	await expect(net).not.toContainText(passwordWord);
	await expect(net.getByTestId('irc-no-channels')).toBeVisible();

	// Changing it says a password is set and offers to remove it, without showing it.
	await net.getByRole('button', { name: 'Change Lab IRC' }).click();
	await expect(page.getByTestId('irc-server-pass-state')).toHaveText('A value is set');
	await expect(page.getByLabel('Server password', { exact: true })).toHaveValue('');
	await expect(page.getByLabel('Remove the saved Server password')).not.toBeChecked();
	expect(await page.content()).not.toContain(passwordWord);
	await page.getByRole('button', { name: 'Cancel' }).click();
	await expect(net).toBeVisible();
});

test('a channel is added and joined, a bad name is refused, a locked one says why', async () => {
	const net = page.getByTestId('irc-network').filter({ hasText: 'Lab IRC' });
	await net.getByRole('button', { name: 'Add a channel' }).click();
	await page.getByLabel('Channel', { exact: true }).fill('announce');
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByTestId('irc-channel-error')).toContainText('A channel name starts with');

	await page.getByLabel('Channel', { exact: true }).fill('#announce');
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	const chan = net.getByTestId('irc-channel').filter({ hasText: '#announce' });
	await expect(chan.getByTestId('irc-channel-state')).toHaveText('Joined', { timeout: 20_000 });
	await expect(net.getByTestId('irc-counts')).toContainText('1 of 1 channels joined');

	await fake('POST', '/lock', { channel: '#locked', reason: '473' });
	await net.getByRole('button', { name: 'Add a channel' }).click();
	await page.getByLabel('Channel', { exact: true }).fill('#locked');
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	const locked = net.getByTestId('irc-channel').filter({ hasText: '#locked' });
	await expect(locked.getByTestId('irc-channel-state')).toContainText('Not joined', { timeout: 20_000 });

	// An invite command may carry a tracker key, so it is typed like a password and never shown back.
	const inviteWord = ['invite', 'key', '5678'].join('-');
	await locked.getByRole('button', { name: 'Change channel #locked' }).click();
	await expect(page.getByLabel('Invite command', { exact: true })).toHaveAttribute('type', 'password');
	await page.getByLabel('Invite command', { exact: true }).fill(`Bot !invite ${inviteWord}`);
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByTestId('irc-channel-form')).toHaveCount(0);
	await locked.getByRole('button', { name: 'Change channel #locked' }).click();
	await expect(page.locator('[data-testid$="-invite-state"]')).toHaveText('A value is set');
	await expect(page.getByLabel('Invite command', { exact: true })).toHaveValue('');
	expect(await page.content()).not.toContain(inviteWord);
	await page.getByRole('button', { name: 'Cancel' }).click();
	await locked.getByRole('button', { name: 'Remove channel #locked' }).click();
	await page.getByRole('dialog').getByRole('button', { name: 'Remove', exact: true }).click();
	await expect(locked).toHaveCount(0);
});

test('a rule is added, its passkey stays secret, and an announce is read', async () => {
	const net = page.getByTestId('irc-network').filter({ hasText: 'Lab IRC' });
	await net.getByRole('button', { name: 'Add an announce rule' }).click();
	await expect(page.getByTestId('irc-rule-help')).toContainText('title, size, url, freeleech');
	await page.getByLabel('Name', { exact: true }).fill('Lab announces');
	await page.getByRole('checkbox', { name: '#announce', exact: true }).check();
	await page.getByLabel('Announcer nicks').fill('AnnounceBot');
	await page.getByLabel('Pattern for line 1').fill('^New: (?P<title>.+) \\| (?P<size>[0-9.]+ [KMGT]B) \\| (?P<hash>[0-9a-f]+)$');
	await expect(page.getByTestId('irc-rule-groups')).toContainText('title, size, hash');
	await page.getByLabel('Torrent address', { exact: true }).fill(`http://127.0.0.1:${indexerPort}/dl/{hash}.torrent?passkey={passkey}`);
	await page.getByText('Reach the local network', { exact: true }).click();

	// The address needs the passkey; saying so is the server's plain answer.
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByTestId('irc-rule-error')).toContainText('give the passkey');
	await page.getByLabel('Passkey', { exact: true }).fill(passkeyWord);
	await page.getByRole('button', { name: 'Save', exact: true }).click();

	const rule = net.getByTestId('irc-rule').filter({ hasText: 'Lab announces' });
	await expect(rule).toBeVisible();
	await expect(rule).toContainText('No announce yet');
	expect(await page.content()).not.toContain(passkeyWord);

	const before = await handled();
	await fake('POST', '/announce', { channel: '#announce', nick: 'AnnounceBot', text: 'New: Lab.Movie.2024.1080p.WEB.H264-HOLYARRS | 1.4 GB | 0123456789abcdef0123456789abcdef01234567' });
	await expect.poll(handled, { timeout: 30_000 }).toBeGreaterThan(before);
	await expect(net.getByTestId('irc-counts')).toContainText('announces read');
	await expect(rule).toContainText('Last announce', { timeout: 15_000 });

	// Changing the rule says a passkey is set and shows nothing of it.
	await rule.getByRole('button', { name: 'Change rule Lab announces' }).click();
	await expect(page.locator('[data-testid$="-passkey-state"]')).toHaveText('A value is set');
	await expect(page.getByLabel('Passkey', { exact: true })).toHaveValue('');
	await page.getByRole('button', { name: 'Cancel' }).click();
});

test('the filters leave out announces, show how many, and can be turned off again', async () => {
	const net = page.getByTestId('irc-network').filter({ hasText: 'Lab IRC' });
	const rule = net.getByTestId('irc-rule').filter({ hasText: 'Lab announces' });
	const announce = (title: string) => fake('POST', '/announce', { channel: '#announce', nick: 'AnnounceBot', text: `New: ${title} | 1.4 GB | 0123456789abcdef0123456789abcdef01234567` });

	// Only freeleech: this rule's lines say nothing about freeleech, so the announce is left out, not stored and not counted as read.
	await rule.getByRole('button', { name: 'Change rule Lab announces' }).click();
	const filters = page.getByTestId('irc-rule-filters');
	await expect(filters.getByLabel('Freeleech')).toHaveValue('any');
	await filters.getByLabel('Freeleech').selectOption('only');
	await filters.getByLabel('Only these categories').fill(' Movies* \nTV/HD');
	await filters.getByLabel('Never these categories').fill('*XXX*');
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByTestId('irc-rule-form')).toHaveCount(0);

	const before = await handled();
	await announce('Lab.Movie.2024.2160p.WEB.H265-FILTERED');
	await expect(net.getByTestId('irc-counts')).toContainText('1 left out by filters', { timeout: 30_000 });
	expect(await handled()).toBe(before);

	// The saved values come back as typed, trimmed.
	await rule.getByRole('button', { name: 'Change rule Lab announces' }).click();
	await expect(filters.getByLabel('Freeleech')).toHaveValue('only');
	await expect(filters.getByLabel('Only these categories')).toHaveValue('Movies*\nTV/HD');
	await expect(filters.getByLabel('Never these categories')).toHaveValue('*XXX*');

	// A pattern the server refuses is said in plain words.
	await filters.getByLabel('Never these categories').fill('x'.repeat(101));
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByTestId('irc-rule-error')).toContainText('A category is 1 to 100 characters');

	// Back to every announce.
	await filters.getByLabel('Freeleech').selectOption('any');
	await filters.getByLabel('Only these categories').fill('');
	await filters.getByLabel('Never these categories').fill('');
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByTestId('irc-rule-form')).toHaveCount(0);
	const again = await handled();
	await announce('Lab.Movie.2024.720p.WEB.H264-KEPT');
	await expect.poll(handled, { timeout: 30_000 }).toBeGreaterThan(again);

	// The channel's log shows what became of each line, newest first, with the parts the rule read marked.
	await net.getByRole('button', { name: 'Log of #announce' }).click();
	const lines = net.getByTestId('irc-log-line');
	await expect(lines.first()).toContainText('Lab.Movie.2024.720p.WEB.H264-KEPT');
	await expect(lines.first()).toContainText('Read');
	await expect(lines.filter({ hasText: 'FILTERED' }).first()).toContainText('Left out by filters');
	await expect(lines.first().locator('mark.title')).toContainText('Lab.Movie.2024.720p.WEB.H264-KEPT');
	await expect(lines.first().locator('mark.size')).toContainText('1.4 GB');
	const seen = await new AxeBuilder({ page }).include('[data-testid="irc-log"]').withTags(['wcag2a', 'wcag2aa', 'wcag21aa']).analyze();
	expect(seen.violations.filter((v) => v.impact === 'serious' || v.impact === 'critical').map((v) => v.id)).toEqual([]);
	await net.getByRole('button', { name: 'Log of #announce' }).click();
	await expect(net.getByTestId('irc-log')).toHaveCount(0);
});

test('a channel is switched off and on again without being removed', async () => {
	await page.goto('/settings/irc');
	const row = page.getByTestId('irc-channel').filter({ hasText: '#announce' });
	const join = row.getByRole('switch', { name: 'Join #announce' });
	await expect(join).toBeChecked();
	await join.click();
	await expect(join).not.toBeChecked();
	await expect(row.getByTestId('irc-channel-state')).toHaveText('Off', { timeout: 30_000 });
	await join.click();
	await expect(join).toBeChecked();
	await expect(row.getByTestId('irc-channel-state')).toHaveText('Joined', { timeout: 30_000 });
});

test('the Indexers page sends the rule\'s Indexer back to IRC announce', async () => {
	await page.goto('/settings/sources');
	const row = page.getByTestId('source').filter({ hasText: 'Lab announces' });
	await expect(row.getByRole('link', { name: 'Open in IRC announce' })).toHaveAttribute('href', /\/settings\/irc$/);
	await expect(row.getByRole('button', { name: 'Remove' })).toHaveCount(0);
});

test('Restart reconnects the network', async () => {
	await page.goto('/settings/irc');
	const net = page.getByTestId('irc-network').filter({ hasText: 'Lab IRC' });
	await expect(net.getByTestId('irc-state')).toHaveText('Connected');
	const before = (await fake<{ connections: number }>('GET', '/state')).connections;
	await net.getByTestId('irc-restart').click();
	await expect(page.getByText('Lab IRC is restarting')).toBeVisible();
	await expect.poll(async () => (await fake<{ connections: number }>('GET', '/state')).connections, { timeout: 30_000 }).toBeGreaterThan(before);
	await expect(net.getByTestId('irc-state')).toHaveText('Connected', { timeout: 30_000 });
	await expect(net.getByTestId('irc-channel').filter({ hasText: '#announce' }).getByTestId('irc-channel-state')).toHaveText('Joined', { timeout: 20_000 });
});

test('the page fits a phone and passes the accessibility check', async () => {
	// With Indexers needing attention, the menu puts a button on its row, just under the section's own.
	await page.route('**/api/v1/settings/status', async (route) => {
		const res = await route.fetch();
		const status = await res.json();
		const item = { group: 'copies', page: '/settings/sources', text: 'An Indexer is not answering', severity: 'error' };
		await route.fulfill({ response: res, json: { ...status, items: [...(status.items ?? []), item] } });
	});
	await page.goto('/settings/irc');
	await expect(page.getByRole('button', { name: 'Show what needs attention' })).toBeVisible();
	const net = page.getByTestId('irc-network').filter({ hasText: 'Lab IRC' });
	await net.getByRole('button', { name: 'Add an announce rule' }).click();
	await expect(page.getByTestId('irc-rule-form')).toBeVisible();
	await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
	const r = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa']).analyze();
	const bad = r.violations.filter((v) => v.impact === 'serious' || v.impact === 'critical');
	expect(bad.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(' ')).slice(0, 3).join(', ')}`)).toEqual([]);
	await page.setViewportSize({ width: 390, height: 844 });
	await expect(page.getByTestId('irc-rule-form')).toBeVisible();
	expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)).toBeLessThanOrEqual(0);
	await page.getByRole('button', { name: 'Cancel' }).click();
	await expect(net.getByTestId('irc-restart')).toBeVisible();
	expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)).toBeLessThanOrEqual(0);
	await page.setViewportSize({ width: 1280, height: 800 });
	await page.unroute('**/api/v1/settings/status');
});

test('with the feature held back the page and its link are not there', async () => {
	await page.route('**/api/v1/auth/me', async (route) => {
		const res = await route.fetch();
		const me = await res.json();
		await route.fulfill({ response: res, json: { ...me, held: [...(me.held ?? []), 'irc_announce'] } });
	});
	// The section tabs show only on a phone; from 768 px the sidebar lists the pages.
	await page.setViewportSize({ width: 390, height: 844 });
	await page.goto('/settings/sources');
	await expect(page.getByTestId('settings-nav')).toBeVisible();
	await expect(page.getByTestId('settings-nav').getByRole('link', { name: 'IRC announce' })).toHaveCount(0);
	// The rule's Indexer does not point at the missing page, and it can still be paused or removed here.
	const row = page.getByTestId('source').filter({ hasText: 'Lab announces' });
	await expect(row.getByRole('link', { name: 'Open in IRC announce' })).toHaveCount(0);
	await expect(row.getByRole('button', { name: 'Pause' })).toBeVisible();
	await expect(row.getByRole('button', { name: 'Remove Lab announces (IRC)' })).toBeVisible();
	await expect(row.getByRole('button', { name: 'Change' })).toHaveCount(0);
	await page.goto('/settings/irc');
	await expect(page.getByRole('heading', { name: 'Not found' })).toBeVisible();
	await expect(page.getByText("This page doesn't exist.")).toBeVisible();
	await page.unroute('**/api/v1/auth/me');
	await page.goto('/settings/sources');
	await expect(page.getByTestId('settings-nav').getByRole('link', { name: 'IRC announce' })).toBeVisible();
	await page.setViewportSize({ width: 1280, height: 800 });
});

test('a rule and a network are removed, and the empty page comes back', async () => {
	await page.goto('/settings/irc');
	const net = page.getByTestId('irc-network').filter({ hasText: 'Lab IRC' });
	await net.getByRole('button', { name: 'Remove rule Lab announces' }).click();
	await page.getByRole('dialog').getByRole('button', { name: 'Remove', exact: true }).click();
	await expect(net.getByTestId('irc-no-rules')).toBeVisible();
	await net.getByRole('button', { name: 'Remove Lab IRC', exact: true }).click();
	await page.getByRole('dialog').getByRole('button', { name: 'Remove', exact: true }).click();
	await expect(page.getByTestId('irc-network')).toHaveCount(0);
	await expect(page.getByRole('heading', { name: 'No IRC networks yet' })).toBeVisible();
});

// The list's sites are served by the page's own routes here: a real entry needs TLS to a public host, which the fake is not.
test('a site from the list asks only for what is the person\'s own', async () => {
	const preset = {
		id: 'example', name: 'Example Tracker', about: 'A made-up tracker.', kinds: ['movie'], network: 'ExampleNet', server: 'irc.example.org:6697',
		channel: '#announce', sign_in: 'sasl', passkey: true, invite_key: true, channel_key: false, network_added: false, channel_added: false,
		network_off: false, download_host: 'tracker.example.org', invite_bot: 'ExampleBot', invite_text: 'letmein {invite_key} {nick}'
	};
	let sent: unknown;
	await page.route('**/api/v1/irc/presets', (route) => route.fulfill({ json: { presets: [preset] } }));
	await page.route('**/api/v1/irc/presets/example/setup', async (route) => {
		sent = route.request().postDataJSON();
		await route.fulfill({ status: 201, json: { name: 'Example Tracker' } });
	});
	await page.goto('/settings/irc');
	await page.getByRole('button', { name: 'Add a site from the list' }).click();
	const form = page.getByTestId('irc-preset-form');
	await form.getByLabel('Site', { exact: true }).selectOption('example');
	await expect(form.getByLabel('Server', { exact: true })).toHaveCount(0);
	await expect(form.getByRole('button', { name: 'Save' })).toBeDisabled();
	await expect(form.getByTestId('irc-preset-host')).toHaveText('Your passkey is sent to tracker.example.org.');
	await expect(form.getByTestId('irc-preset-command')).toHaveText('To join, a private message is sent to ExampleBot: letmein {invite_key} {nick}');
	await form.getByLabel('Nick', { exact: true }).fill('holylab');
	await form.getByLabel('IRC password', { exact: true }).fill(passwordWord);
	await form.getByLabel('Passkey', { exact: true }).fill(passkeyWord);
	await form.getByLabel('Invite key', { exact: true }).fill('lab-invite');
	const r = await new AxeBuilder({ page }).include('[data-testid="irc-preset-form"]').withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa']).analyze();
	expect(r.violations.filter((v) => v.impact === 'serious' || v.impact === 'critical').map((v) => v.id)).toEqual([]);
	await form.getByRole('button', { name: 'Save' }).click();
	await expect(form).toHaveCount(0);
	expect(sent).toEqual({ nick: 'holylab', password: passwordWord, passkey: passkeyWord, invite_key: 'lab-invite' });
	await page.unrouteAll();
});
