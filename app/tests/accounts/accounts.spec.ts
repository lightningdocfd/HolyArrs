import { expect, test, type Browser, type Locator, type Page } from '@playwright/test';
import { createHmac } from 'node:crypto';
import { openAdvanced, owner, plainForm, signIn, signOut } from '../helpers/helpers.ts';
import { embyUser, jellyfinPort, mediaUser } from '../fakes/index.mjs';

test.describe.configure({ mode: 'serial' });

const memberPw = `e2e-${Math.random().toString(36).slice(2)}-member`;

/** totp is the six-digit code for a base32 secret, like an authenticator app. */
function totp(secret: string, at = Date.now()): string {
	const alpha = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567';
	let bits = '';
	for (const ch of secret.replace(/\s/g, '')) bits += alpha.indexOf(ch).toString(2).padStart(5, '0');
	const key = Buffer.from(bits.match(/.{8}/g)!.map((b) => parseInt(b, 2)));
	const msg = Buffer.alloc(8);
	msg.writeBigUInt64BE(BigInt(Math.floor(at / 1000 / 30)));
	const h = createHmac('sha1', key).update(msg).digest();
	const off = h[h.length - 1] & 15;
	return String((h.readUInt32BE(off) & 0x7fffffff) % 1_000_000).padStart(6, '0');
}

// One media-server sign-in click. Every sign-in from 127.0.0.1 shares one address limit, and earlier
// specs' deliberate wrong passwords count toward it; when the server says wait (429), wait as long as it
// says and try again, as a person would.
async function mediaSignIn(p: Page, kind: 'Jellyfin' | 'Emby', password: string) {
	for (let i = 0; i < 6; i++) {
		const answer = p.waitForResponse((r) => /\/api\/v1\/auth\/media-server\/[a-z]+$/.test(new URL(r.url()).pathname) && r.request().method() === 'POST');
		// A refused try clears the password field; type it again each time.
		await p.getByLabel('Password', { exact: true }).fill(password);
		await p.getByRole('button', { name: `Sign in with ${kind}` }).click();
		const r = await answer;
		if (r.status() !== 429) return;
		await p.waitForTimeout((Number(r.headers()['retry-after'] ?? '1') + 0.5) * 1000);
	}
	throw new Error(`${kind} sign-in stayed rate limited`);
}

async function fresh(browser: Browser): Promise<Page> {
	return (await browser.newContext()).newPage();
}

let own: Page;
let ana: Page;
let backup: string[] = [];

test.beforeAll(async ({ browser }) => {
	own = await fresh(browser);
	await signIn(own, owner());
});

test('the owner invites a member with a one-time link', async ({ browser }) => {
	await own.goto('/settings/users');
	await own.getByRole('button', { name: 'Invite someone' }).click();
	await expect(own.getByRole('heading', { level: 1, name: 'People' })).toBeVisible();
	await own.getByLabel('Note for yourself').fill('Ana');
	await own.getByRole('button', { name: 'Make an invite link' }).click();
	const link = (await own.locator('.fresh code').textContent())!.trim();
	expect(link).toContain('/invite/');

	// Opened while signed in: it says who, and offers Home instead of a second account.
	const mine = await own.context().newPage();
	await mine.goto(new URL(link).pathname);
	await expect(mine.getByTestId('invite-signed-in')).toContainText("You're signed in as");
	await expect(mine.getByRole('link', { name: 'Go home' })).toBeVisible();
	await expect(mine.getByRole('button', { name: 'Sign out and join' })).toBeVisible();
	await mine.close();

	ana = await fresh(browser);
	await ana.goto(new URL(link).pathname);
	await expect(ana.getByRole('heading', { name: 'Join HolyArrs' })).toBeVisible();
	await ana.getByLabel('Name').fill('ana');
	await ana.getByLabel('Password', { exact: true }).fill(memberPw);
	await ana.getByLabel('Confirm password').fill(memberPw);
	await ana.getByRole('button', { name: 'Join and sign in' }).click();
	await expect(ana).toHaveURL(/\/$/);

	// The link works once.
	const again = await fresh(browser);
	await again.goto(new URL(link).pathname);
	await expect(again.getByRole('alert')).toContainText('used up');
	await own.reload();
	await expect(own.getByText('Used by ana')).toBeVisible();
});

test('a member links their Plex account from My account for the watchlist, and unlinks it', async () => {
	await ana.goto('/settings/account');
	const row = ana.locator('#linked-me');
	await row.getByTestId('link-sign-in').click();
	const box = row.getByTestId('confirm-sign-in');
	if (await box.isVisible().catch(() => false)) {
		await box.getByLabel('HolyArrs password').fill(memberPw);
		await box.getByRole('button', { name: 'Confirm' }).click();
	}
	// Plex sign-in is off here: linking works anyway, and the Plex page opens in its own window.
	const popup = ana.waitForEvent('popup');
	await row.getByRole('button', { name: 'Plex', exact: true }).click();
	await (await popup).waitForLoadState().catch(() => {});
	await expect(ana.getByText('Plex plexkid linked')).toBeVisible({ timeout: 15_000 });
	const mine = row.getByTestId('my-plex-link');
	await expect(mine).toContainText('Plex, as plexkid');
	await mine.getByRole('button', { name: 'Unlink Plex' }).click();
	const again = mine.getByTestId('confirm-sign-in');
	if (await again.isVisible().catch(() => false)) {
		await again.getByLabel('HolyArrs password').fill(memberPw);
		await again.getByRole('button', { name: 'Confirm' }).click();
	}
	await mine.getByRole('button', { name: 'Unlink', exact: true }).click();
	await expect(ana.getByText('Plex unlinked', { exact: false })).toBeVisible();
	await expect(mine).toHaveCount(0);
});

test('a member makes and revokes their own API key from My account, and the owner sees it named', async () => {
	// Ana's password sign-in is still fresh; make it look stale so the card must ask first.
	const me = /\/api\/v1\/auth\/me(\?|$)/;
	let stale = true;
	await ana.route(me, async (r) => {
		const res = await r.fetch();
		await r.fulfill(stale ? { response: res, json: { ...(await res.json()), recent_proof: false } } : { response: res });
	});
	await ana.goto('/settings/account');
	const card = ana.locator('#keys-me');
	await card.locator('summary').click();
	const box = card.getByTestId('confirm-sign-in');
	await expect(box).toBeVisible();
	await expect(card.getByLabel('Key name')).toHaveCount(0);
	stale = false;
	await box.getByLabel('HolyArrs password').fill(memberPw);
	await box.getByRole('button', { name: 'Confirm' }).click();
	await ana.unroute(me);
	await card.getByLabel('Key name').fill('ana phone');
	// My account starts on Look and change.
	await expect(card.getByLabel('What it may do')).toHaveValue('read,write');
	await card.getByRole('button', { name: 'Make a key' }).click();
	await expect(card.locator('code.key')).toContainText('hak_');

	await own.goto('/settings/api');
	const row = own.getByTestId('api-key').filter({ hasText: 'ana phone' });
	await expect(row).toContainText("ana's key");
	const hint = await row.locator('.mono').innerText();
	await row.getByRole('button', { name: 'Revoke' }).click();
	await expect(own.getByTestId('ask-text')).toContainText("ana's key");
	await expect(own.getByTestId('ask-text')).toContainText(hint);
	await own.getByTestId('ask-no').click();

	await card.getByRole('button', { name: 'Revoke' }).click();
	await ana.getByTestId('ask-yes').click();
	await expect(card.getByText('No API keys')).toBeVisible();
});

test('the owner types a member\'s email in People, and the member sees it in My account', async () => {
	// Her page is open since before: saving something else there leaves the email alone.
	await ana.goto('/settings/my-alerts');
	await openAdvanced(ana);
	await expect(ana.locator('#tg-email')).toHaveValue('');
	await own.goto('/settings/users');
	await own.getByRole('button', { name: 'Change ana' }).click();
	const sheet = own.getByRole('dialog');
	await expect(sheet.getByLabel('Email')).toHaveValue('');
	// No email Alert here yet, so it says that nothing is sent.
	await expect(sheet.getByLabel('Email')).toHaveAccessibleDescription(/Nothing is sent yet/);

	// A wrong one is said at the field, and nothing of that save is kept.
	await sheet.getByLabel('Email').fill('ana@');
	await sheet.locator('#limit-movies').fill('7');
	await sheet.getByRole('button', { name: 'Save' }).click();
	await expect(sheet.getByLabel('Email')).toHaveAttribute('aria-invalid', 'true');
	await expect(sheet.getByLabel('Email')).toHaveAccessibleDescription(/does not look right/);
	await expect(sheet.getByLabel('Email')).toBeFocused();
	await sheet.screenshot({ path: test.info().outputPath('person-email-wrong.png') });
	const { limits } = await (await own.request.get('/api/v1/ask-limits')).json();
	expect(limits.filter((l: { movies_per_week: number | null }) => l.movies_per_week === 7)).toEqual([]);
	await sheet.locator('#limit-movies').fill('');

	await sheet.getByLabel('Email').fill('ana@example.org');
	await expect(sheet.getByLabel('Email')).not.toHaveAttribute('aria-invalid');
	await sheet.screenshot({ path: test.info().outputPath('person-email.png') });
	await sheet.getByRole('button', { name: 'Save' }).click();
	await expect(sheet).toHaveCount(0);
	await ana.locator('#tg-pushover').fill('a'.repeat(30));
	await ana.locator('#tg-pushover').press('Enter');
	await expect(ana.locator('#tg-email')).toHaveValue('ana@example.org');

	// What My account takes, the owner can save beside: the browser has no say in it.
	await ana.locator('#tg-email').fill('jörg@example.org');
	await ana.locator('#tg-email').press('Enter');
	await expect(ana.getByTestId('savebar')).toHaveCount(0);
	await own.reload();
	await own.getByRole('button', { name: 'Change ana' }).click();
	await expect(sheet.getByLabel('Email')).toHaveValue('jörg@example.org');
	await sheet.getByRole('button', { name: 'Save' }).click();
	await expect(sheet).toHaveCount(0);

	// Emptied, it's gone.
	await own.getByRole('button', { name: 'Change ana' }).click();
	await sheet.getByLabel('Email').fill('');
	await sheet.getByRole('button', { name: 'Save' }).click();
	await expect(sheet).toHaveCount(0);
	await ana.reload();
	await expect(ana.locator('#tg-pushover')).toHaveValue('a'.repeat(30)); // loaded
	await expect(ana.locator('#tg-email')).toHaveValue('');

	// The email is saved and the limits are not: the sheet keeps both, so saving again finishes it.
	const weekly = async () => (await (await own.request.get('/api/v1/ask-limits')).json()).limits.map((l: { movies_per_week: number | null }) => l.movies_per_week);
	await own.getByRole('button', { name: 'Change ana' }).click();
	await sheet.getByLabel('Email').fill('typo@example.org');
	await sheet.locator('#limit-movies').fill('7');
	await own.route(/\/api\/v1\/ask-limits/, (r) => r.fulfill({ status: 500, json: { error: 'no' } }));
	const reread = own.waitForResponse((r) => r.url().endsWith('/ask-limits') && r.request().method() === 'GET');
	await sheet.getByRole('button', { name: 'Save' }).click();
	await reread;
	await expect(sheet.locator('#limit-movies')).toHaveValue('7');
	await own.unroute(/\/api\/v1\/ask-limits/);
	await sheet.getByLabel('Email').fill('');
	await sheet.getByRole('button', { name: 'Save' }).click();
	await expect(sheet).toHaveCount(0);
	expect(await weekly()).toContain(7);
	await ana.reload();
	await expect(ana.locator('#tg-pushover')).toHaveValue('a'.repeat(30)); // loaded
	await expect(ana.locator('#tg-email')).toHaveValue('');
	await own.getByRole('button', { name: 'Change ana' }).click();
	await sheet.locator('#limit-movies').fill('');
	await sheet.getByRole('button', { name: 'Save' }).click();
	await expect(sheet).toHaveCount(0);
});

test('a member sees Home, the Library, Search, Requests and My account only', async () => {
	// Inside Settings the menu lists the Settings pages, so start from Home.
	await ana.goto('/');
	const nav = ana.getByRole('navigation', { name: 'Main' }).first();
	for (const label of ['Home', 'Explore', 'Movies', 'Requests']) await expect(nav.getByRole('link', { name: label, exact: true })).toBeVisible();
	await expect(ana.getByTestId('search-box')).toBeVisible();
	// A member follows the downloads and dates of what they asked for, but not the manager pages.
	for (const label of ['Downloads', 'Calendar']) await expect(nav.getByRole('link', { name: label, exact: true })).toBeVisible();
	for (const label of ['History', 'Library tools', 'Status']) await expect(nav.getByRole('link', { name: label })).toHaveCount(0);
	await expect(ana.getByRole('link', { name: 'Settings' })).toHaveCount(0);
	await ana.getByRole('button', { name: 'Account and appearance' }).click();
	await expect(ana.getByRole('menuitem', { name: 'Account', exact: true })).toBeVisible();
	await ana.keyboard.press('Escape');
	// Manager pages send a member to their own Home; a Settings page they may not open says so in place.
	await ana.goto('/settings/backups');
	await expect(ana.locator('#settings-blocked')).toContainText("You can't change this");
	for (const p of ['/settings', '/downloads/history', '/']) {
		await ana.goto(p);
		await expect(ana).toHaveURL(/\/$/);
	}
	await expect(ana.getByRole('heading', { level: 1, name: 'Home' })).toBeVisible();
	await ana.goto('/requests');
	await expect(ana.getByRole('heading', { name: 'No requests yet' })).toBeVisible();
	await ana.goto('/search?q=Dune');
	await expect(ana.getByRole('heading', { level: 2 }).first()).toBeVisible();
	await expect(ana.getByRole('button', { name: 'Add' })).toHaveCount(0);
});

test('a member turns on two-factor sign-in and needs a code to sign in', async () => {
	await ana.goto('/account');
	await ana.getByTestId('two-factor-open').click();
	// A code to scan, drawn square, next to the key to type.
	const qr = ana.getByRole('img', { name: 'QR code for your authenticator app' });
	await expect(qr).toBeVisible();
	const box = (await qr.boundingBox())!;
	expect(Math.abs(box.width - box.height)).toBeLessThan(2);
	const secret = (await ana.locator('code.key').textContent())!.replace(/\s/g, '');
	await ana.getByLabel('Six-digit code').fill(totp(secret));
	await ana.getByRole('button', { name: 'Turn on' }).click();
	await expect(ana.getByText('Backup codes.')).toBeVisible();
	backup = (await ana.locator('ul.codes li').allTextContents()).map((s) => s.trim());
	expect(backup).toHaveLength(10);
	await ana.getByRole('button', { name: 'Close', exact: true }).click();
	await expect(ana.locator('.chip.ok', { hasText: 'On' })).toBeVisible();

	await signOut(ana);
	await expect(ana).toHaveURL(/\/login/);
	await ana.getByLabel('Name').fill('ana');
	await ana.getByLabel('Password', { exact: true }).fill(memberPw);
	await ana.getByRole('button', { name: 'Sign in', exact: true }).click();
	await expect(ana.getByRole('heading', { name: 'Two-step check' })).toBeVisible();
	// Six digits in the first box spread over all six and send at once.
	await ana.getByLabel('Digit 1').fill('000000');
	await expect(ana.getByRole('alert')).toContainText(/wrong code/i);
	// The app code was just used to turn it on, so sign in with a backup code.
	await ana.getByRole('button', { name: 'Use a backup code' }).click();
	await ana.getByLabel('Backup code').fill(backup[0]);
	await ana.getByRole('button', { name: 'Sign in', exact: true }).click();
	await expect(ana).toHaveURL(/\/account$/); // back where they were
});

test('the owner changes what a member may do, and can turn them off', async () => {
	await own.goto('/settings/users');
	await own.getByRole('button', { name: 'Change ana' }).click();
	const dlg = own.getByRole('dialog');
	await dlg.getByLabel('Run the Library').check();
	await dlg.getByRole('button', { name: 'Save' }).click();
	await expect(own.getByText('ana saved')).toBeVisible();
	await ana.goto('/');
	await expect(ana.getByRole('navigation', { name: 'Main' }).first().getByRole('link', { name: 'Downloads' })).toBeVisible();

	await own.getByRole('button', { name: 'Reset two-factor sign-in for ana' }).click({ trial: true });
	await own.getByRole('button', { name: 'Turn off ana' }).click();
	await own.getByTestId('ask-yes').click();
	await expect(own.getByText('ana turned off')).toBeVisible();
	await ana.goto('/library');
	await expect(ana).toHaveURL(/\/login/);
	await own.getByRole('button', { name: 'Turn on ana' }).click();
	await expect(own.getByText('ana turned on')).toBeVisible();
});

test('a 4K choice that needs Request 4K is greyed out in place, with what it needs', async () => {
	await own.goto('/settings/users');
	await own.getByRole('button', { name: 'Change ana' }).click();
	const dlg = own.getByRole('dialog');
	const ask4k = dlg.getByRole('checkbox', { name: 'Request 4K', exact: true });
	const auto = dlg.getByRole('checkbox', { name: 'Movie requests approved without waiting', exact: true });
	const auto4k = dlg.getByRole('checkbox', { name: '4K requests approved without waiting', exact: true });
	const movie4k = dlg.getByTestId('pq-movie-4k');
	await expect(ask4k).not.toBeChecked();
	await expect(auto4k).toBeDisabled();
	await expect(auto4k).toHaveAccessibleDescription('Needs Request 4K and Movie requests approved without waiting or Show requests approved without waiting');
	await expect(movie4k).toBeDisabled();
	await expect(movie4k).toHaveAttribute('aria-pressed', 'false');
	await expect(movie4k).toContainText('Needs Request 4K');

	await ask4k.check();
	await expect(movie4k).toBeEnabled();
	await expect(movie4k).toHaveAttribute('aria-pressed', 'true');
	await expect(auto4k).toHaveAccessibleDescription('Needs Movie requests approved without waiting or Show requests approved without waiting');
	await auto.check();
	await expect(auto4k).toBeEnabled();
	await auto4k.check();
	// Turning Request 4K off again greys both out; 4K auto-approve goes off with it.
	await ask4k.uncheck();
	await expect(auto4k).toBeDisabled();
	await expect(auto4k).not.toBeChecked();
	await expect(movie4k).toBeDisabled();
	await dlg.getByRole('button', { name: 'Cancel' }).click();
});

test('the owner sets a forgotten password, and ana switches account on a shared screen', async () => {
	const newPw = `${memberPw}-new`;
	await own.goto('/settings/users');
	await own.getByRole('button', { name: 'Set a new password for ana' }).click();
	const dlg = own.getByRole('dialog', { name: 'New password for ana' });
	await dlg.getByLabel('New password').fill(newPw);
	await dlg.getByRole('button', { name: 'Set password' }).click();
	await expect(own.getByRole('status').filter({ hasText: 'Password set for ana' })).toBeVisible();
	await ana.goto('/library');
	await expect(ana).toHaveURL(/\/login/);
	// ana signed in here before: the page opens on her own step, password only.
	await expect(ana.getByTestId('signin-person')).toContainText('ana');
	await ana.getByLabel('Password', { exact: true }).fill(newPw);
	await ana.getByRole('button', { name: 'Sign in', exact: true }).click();
	await ana.getByRole('button', { name: 'Use a backup code' }).click();
	await ana.getByLabel('Backup code').fill(backup[1]);
	await ana.getByRole('button', { name: 'Sign in', exact: true }).click();
	await expect(ana.getByRole('heading', { name: 'Two-step check' })).toHaveCount(0);
	await expect(ana).not.toHaveURL(/\/login/);

	// Switch account: signs out, and ana is one tap away on this device.
	await ana.getByRole('button', { name: 'Account and appearance' }).click();
	await ana.getByRole('menuitem', { name: 'Switch account' }).click();
	await expect(ana).toHaveURL(/\/login/);
	await expect(ana.getByTestId('signin-person')).toContainText('ana');
	await ana.getByRole('button', { name: 'Switch account' }).click();
	const people = ana.getByTestId('recent-people');
	await expect(people.getByRole('button', { name: /^ana/ })).toBeVisible();
	await ana.getByRole('button', { name: 'Edit list' }).click();
	await people.getByRole('button', { name: 'Forget ana on this device' }).click();
	await expect(people).toHaveCount(0);
	await expect(ana.getByLabel('Name')).toBeVisible();
});

test('sign in with Jellyfin makes a member', async ({ browser }) => {
	await own.goto('/settings/sign-in');
	const card = own.locator('section', { has: own.getByRole('heading', { name: 'Sign in with Jellyfin' }) });
	await card.getByText('Show the Jellyfin button on the sign-in page').click();
	await card.getByLabel('Jellyfin server address').fill(`http://127.0.0.1:${jellyfinPort}`);
	await card.getByLabel('Who may join the first time').selectOption('everyone');
	await card.getByRole('button', { name: 'Save' }).click();
	// Letting everyone join asks once before it is saved.
	await own.getByRole('button', { name: 'Let everyone join' }).click();
	await expect(own.getByText('Jellyfin sign-in saved')).toBeVisible();

	const mum = await fresh(browser);
	await mum.goto('/login');
	await mum.getByRole('button', { name: 'Continue with Jellyfin' }).click();
	await mum.getByLabel('Name').fill(mediaUser.name);
	await mediaSignIn(mum, 'Jellyfin', 'not it');
	await expect(mum.getByRole('alert')).toContainText(/wrong name or password/i);
	await mediaSignIn(mum, 'Jellyfin', mediaUser.password);
	await expect(mum).toHaveURL(/\/$/);
	await expect(mum.getByRole('button', { name: 'Account and appearance' })).toBeVisible();

	// A first HolyArrs password, for when Jellyfin is down.
	const first = `${mediaUser.password}-holyarrs`;
	await mum.goto('/settings/account');
	const keys = mum.locator('#keys-me');
	await keys.locator('summary').click();
	await keys.getByLabel('Key name').fill('Before password');
	await keys.getByRole('button', { name: 'Make a key' }).click();
	await expect(keys.locator('code.key')).toBeVisible();
	await expect(keys.getByTestId('api-key')).toHaveCount(1);
	await mum.getByRole('button', { name: 'Set a password' }).click();
	await expect(mum.getByLabel('Current password')).toHaveCount(0);
	await mum.getByLabel('New password', { exact: true }).fill(first);
	await mum.getByLabel('Confirm new password').fill(first);
	await mum.getByRole('button', { name: 'Set password' }).click();
	await expect(mum.getByText('Password set', { exact: false })).toBeVisible();
	await expect(keys.locator('code.key')).toHaveCount(0);
	await expect(keys.getByTestId('api-key')).toHaveCount(0);
	const back = await fresh(browser);
	await back.goto('/login');
	await back.getByLabel('Name').fill('Mum');
	await back.getByLabel('Password', { exact: true }).fill(first);
	await back.getByRole('button', { name: 'Sign in', exact: true }).click();
	await expect(back).toHaveURL(/\/$/);
});

test('sign in with Emby makes a member, next to Jellyfin', async ({ browser }) => {
	await own.goto('/settings/sign-in');
	const card = own.locator('section', { has: own.getByRole('heading', { name: 'Sign in with Emby' }) });
	await card.getByText('Show the Emby button on the sign-in page').click();
	await card.getByLabel('Emby server address').fill(`http://127.0.0.1:${jellyfinPort}/emby`);
	await card.getByLabel('Who may join the first time').selectOption('everyone');
	await card.getByRole('button', { name: 'Save' }).click();
	await own.getByRole('button', { name: 'Let everyone join' }).click();
	await expect(own.getByText('Emby sign-in saved')).toBeVisible();

	const gran = await fresh(browser);
	await gran.goto('/login');
	// With two server ways on, each is a tile of its own.
	await expect(gran.getByRole('button', { name: 'Jellyfin', exact: true })).toBeVisible();
	await gran.getByRole('button', { name: 'Emby', exact: true }).click();
	await gran.getByLabel('Name').fill(embyUser.name);
	// Mum's Jellyfin password is not an Emby password.
	await mediaSignIn(gran, 'Emby', mediaUser.password);
	await expect(gran.getByRole('alert')).toContainText(/wrong name or password/i);
	await mediaSignIn(gran, 'Emby', embyUser.password);
	await expect(gran).toHaveURL(/\/$/);
	await expect(gran.getByRole('button', { name: 'Account and appearance' })).toBeVisible();
});

test('the owner sets up single sign-on in Settings, and the sign-in page offers it', async ({ browser }) => {
	await own.goto('/settings/sign-in');
	const card = own.locator('section', { has: own.getByRole('heading', { name: 'Single sign-on' }) });
	// A stale local sign-in asks for the password first.
	const confirmBox = card.getByTestId('confirm-sign-in');
	if (await confirmBox.isVisible().catch(() => false)) {
		await confirmBox.getByLabel('HolyArrs password').fill(owner().password);
		await confirmBox.getByRole('button', { name: 'Confirm' }).click();
	}
	const form = card.getByTestId('sso-form');
	await expect(form).toBeVisible();
	await expect(card.getByTestId('sso-forward')).toContainText('set only in the environment');
	const issuer = `http://127.0.0.1:${jellyfinPort}/oidc`;
	await form.getByLabel('Issuer').fill(issuer);
	await form.getByRole('button', { name: 'Test' }).click();
	await expect(form.getByTestId('sso-tested')).toHaveText('OpenID Connect');
	await form.getByText('Show the single sign-on button on the sign-in page').click();
	await form.getByLabel('Client ID').fill('holyarrs');
	await form.getByLabel('Client secret').fill(`${owner().password}-client`);
	await expect(form.getByLabel('Callback address')).toHaveValue(/\/api\/v1\/auth\/oidc\/callback$/);
	await expect(form.getByTestId('sso-ask-email')).not.toBeChecked();
	await form.getByText('Ask for the email too').click();
	// Saving needs the password with it.
	await form.getByLabel('Your HolyArrs password').fill('not it');
	await form.getByRole('button', { name: 'Save' }).click();
	await expect(form.getByRole('alert')).toContainText('password or code is wrong');
	await form.getByLabel('Your HolyArrs password').fill(owner().password);
	await form.getByRole('button', { name: 'Save' }).click();
	await expect(own.getByText('Single sign-on saved')).toBeVisible();
	await expect(form.getByLabel('Client secret')).toHaveValue('');
	// The secret typed before the wrong password was saved with the right one.
	await expect(form.getByText('A secret is saved; it is never shown.')).toBeVisible();
	await expect(form.getByTestId('sso-ask-email')).toBeChecked(); // as the server answered

	const visitor = await fresh(browser);
	await visitor.goto('/login');
	await expect(visitor.getByRole('button', { name: /single sign-on/i })).toBeVisible();
	// A provider's answer to a browser that did not start the sign-in (a home-screen app, an in-app browser) lands on the sign-in page with a plain message, not a bare error.
	await visitor.goto('/api/v1/auth/oidc/callback?state=started-elsewhere&code=unused');
	await expect(visitor).toHaveURL(/\/login\?sso=elsewhere$/);
	await expect(visitor.getByText('That sign-in was started in a different browser or took too long. Try again here.')).toBeVisible();

	// Pressed at another address than the callback's, the server names the address to go on at (here faked as this one): the page goes to its /login?sso=start, which starts the sign-in by itself, once. Told to go elsewhere again, it stops with a plain message.
	let starts = 0;
	await visitor.route('**/api/v1/auth/oidc/start', (route) => {
		starts++;
		return route.fulfill({ json: { continue_at: new URL('/login?sso=start', visitor.url()).href } });
	});
	await visitor.goto('/login');
	await visitor.getByRole('button', { name: /single sign-on/i }).click();
	await expect(visitor.getByText("Single sign-on didn't finish. Try again, or sign in another way.")).toBeVisible();
	await expect(visitor).toHaveURL(/\/login$/);
	expect(starts).toBe(2);
	// A reload does not start it again, and no other address of the sign-in page does.
	await visitor.reload();
	await visitor.goto('/login?sso=other');
	await expect(visitor.getByRole('button', { name: /single sign-on/i })).toBeVisible();
	expect(starts).toBe(2);
	// At the callback's own address, /login?sso=start goes straight to the provider.
	await visitor.unroute('**/api/v1/auth/oidc/start');
	await visitor.goto('/login?sso=start');
	await expect(visitor.getByLabel('Username')).toBeVisible();
	await expect(visitor).toHaveURL(/\/oidc\//);
	// Back from the provider is the plain sign-in page, not a second start.
	await visitor.goBack();
	await expect(visitor).toHaveURL(/\/login$/);
	await expect(visitor.getByRole('button', { name: /single sign-on/i })).toBeVisible();

	// A proof asked for at another address is one here too, and the page it was asked on is kept for the way back.
	let asked: unknown;
	await visitor.route('**/api/v1/auth/oidc/start', (route) => {
		asked = route.request().postDataJSON();
		return route.fulfill({ json: { auth_url: new URL('/login?asked=1', visitor.url()).href } });
	});
	await visitor.goto('/login?sso=start&fresh=1&next=%2Fsettings%2Fusers');
	await expect(visitor).toHaveURL(/\/login\?asked=1$/);
	expect(asked).toEqual({ fresh: true });
	expect(await visitor.evaluate(() => sessionStorage.getItem('holyarrs-sso-next'))).toBe('/settings/users');
	await visitor.evaluate(() => sessionStorage.removeItem('holyarrs-sso-next'));
	await visitor.unroute('**/api/v1/auth/oidc/start');

	// Linking from My account at another address names the address instead: the sign-in that links does not exist there.
	await own.route('**/api/v1/auth/oidc/link', (route) => route.fulfill({ json: { link_at: 'https://media.example.test' } }));
	await own.goto('/settings/account');
	await own.getByTestId('link-sign-in').click();
	await confirmIfAsked(own.locator('#linked-me'));
	await own.locator('#linked-me').getByRole('button', { name: 'Single sign-on' }).click();
	await expect(own.locator('#linked-me').getByRole('alert')).toHaveText('Single sign-on can only be linked at https://media.example.test. Open HolyArrs there, sign in and link it again.');
	await expect(own).toHaveURL(/\/settings\/account$/);
	await own.unroute('**/api/v1/auth/oidc/link');
	await own.goto('/settings/sign-in');

	// Turn it off again so later tests see the sign-in page as before.
	await form.getByText('Show the single sign-on button on the sign-in page').click();
	await form.getByLabel('Your HolyArrs password').fill(owner().password);
	await form.getByRole('button', { name: 'Save' }).click();
	await expect(own.getByText('Single sign-on saved').first()).toBeVisible();
});

// The owner's fresh-password box, where a page asks for it first.
async function confirmIfAsked(where: Locator) {
	const box = where.getByTestId('confirm-sign-in');
	if (await box.isVisible().catch(() => false)) {
		await box.getByLabel('HolyArrs password').fill(owner().password);
		await box.getByRole('button', { name: 'Confirm' }).click();
	}
}

// HOLYARRS_OIDC_REDIRECT_URL set (faked here): Settings shows that callback and says it comes from the environment (#1784).
test('single sign-on shows the callback set in the environment', async () => {
	const fromEnv = 'https://new.example/api/v1/auth/oidc/callback';
	await own.route('**/api/v1/auth/sso', async (route) => {
		if (route.request().method() !== 'GET') return route.fallback();
		const response = await route.fetch();
		return route.fulfill({ response, json: { ...(await response.json()), redirect_url: fromEnv, suggested_redirect_url: fromEnv, redirect_from_env: true } });
	});
	await own.goto('/settings/sign-in');
	const card = own.locator('section', { has: own.getByRole('heading', { name: 'Single sign-on' }) });
	await confirmIfAsked(card);
	const form = card.getByTestId('sso-form');
	await expect(form.getByLabel('Callback address')).toHaveValue(fromEnv);
	await expect(form).toContainText('Set by HOLYARRS_OIDC_REDIRECT_URL');
	await expect(form.getByTestId('sso-callback-moved')).toBeHidden();
	await own.screenshot({ path: test.info().outputPath('sso-callback-env.png'), fullPage: true });
	await own.setViewportSize({ width: 390, height: 844 });
	await form.getByLabel('Callback address').scrollIntoViewIfNeeded();
	await expect(form).toContainText('Set by HOLYARRS_OIDC_REDIRECT_URL');
	await own.screenshot({ path: test.info().outputPath('sso-callback-env-phone.png') });
	await own.setViewportSize({ width: 1280, height: 720 });
	await own.unroute('**/api/v1/auth/sso');
});

// A domain change: the saved callback is still the old address (faked here), and the owner moves it to this one.
test('single sign-on offers this address when the saved callback is another one', async () => {
	await own.route('**/api/v1/auth/sso', async (route) => {
		if (route.request().method() !== 'GET') return route.fallback();
		const response = await route.fetch();
		return route.fulfill({ response, json: { ...(await response.json()), redirect_url: 'https://old.example.com/api/v1/auth/oidc/callback' } });
	});
	await own.goto('/settings/sign-in');
	const card = own.locator('section', { has: own.getByRole('heading', { name: 'Single sign-on' }) });
	await confirmIfAsked(card);
	const form = card.getByTestId('sso-form');
	const field = form.getByLabel('Callback address');
	await expect(field).toHaveValue('https://old.example.com/api/v1/auth/oidc/callback');
	const here = new URL('/api/v1/auth/oidc/callback', own.url()).href;
	const moved = form.getByTestId('sso-callback-moved');
	await expect(moved).toContainText(here);
	await moved.getByRole('button', { name: 'Use this address' }).click();
	await expect(field).toHaveValue(here);
	await moved.getByRole('button', { name: 'Keep the saved one' }).click();
	await expect(field).toHaveValue('https://old.example.com/api/v1/auth/oidc/callback');
	await moved.getByRole('button', { name: 'Use this address' }).click();
	await form.getByLabel('Your HolyArrs password').fill(owner().password);
	const sent = own.waitForRequest((r) => r.method() === 'PUT' && r.url().endsWith('/api/v1/auth/sso'));
	await form.getByRole('button', { name: 'Save', exact: true }).click();
	expect((await sent).postDataJSON().redirect_url).toBe(here);
	await expect(moved).toBeHidden();
	await expect(field).toHaveValue(here);
	await own.unroute('**/api/v1/auth/sso');
});

test('single sign-on links are undone: the owner unlinks a person, and the owner unlinks their own', async ({ browser }) => {
	await own.goto('/settings/sign-in');
	const card = own.locator('section', { has: own.getByRole('heading', { name: 'Single sign-on' }) });
	await confirmIfAsked(card);
	const form = card.getByTestId('sso-form');
	await form.getByLabel('Show the single sign-on button on the sign-in page').check();
	await form.getByLabel(/New people the provider signs in may join/).check();
	await form.getByTestId('sso-confirm-everyone').check();
	await form.getByLabel('Your HolyArrs password').fill(owner().password);
	await form.getByRole('button', { name: 'Save' }).click();
	await expect(own.getByText('Single sign-on saved').first()).toBeVisible();

	// Pat joins through the provider and has no HolyArrs password.
	const pat = await fresh(browser);
	await pat.goto('/login');
	await pat.getByRole('button', { name: /single sign-on/i }).click();
	// The provider's page, not the sign-in page still on screen: its Username box is the one to fill.
	await pat.waitForURL(/\/oidc\/auth/);
	await pat.getByLabel('Username').fill('pat');
	await pat.getByRole('button', { name: 'Sign in' }).click();
	await expect(pat).toHaveURL(/\/$/, { timeout: 15_000 });
	await expect(pat.getByRole('button', { name: 'Account and appearance' })).toBeVisible();

	// The owner unlinks Pat from Users; the browser asks twice, since it is Pat's only way in.
	await own.goto('/settings/users');
	await own.getByRole('button', { name: 'Unlink the single sign-on sign-in of pat' }).click();
	await own.getByTestId('ask-yes').click();
	await expect(own.getByTestId('ask-text')).toContainText('has no password and will be locked out');
	await own.getByTestId('ask-yes').click();
	await expect(own.getByText('Sign-in unlinked for pat')).toBeVisible();
	await expect(own.getByRole('button', { name: 'Unlink the single sign-on sign-in of pat' })).toHaveCount(0);
	// The device that single sign-on signed in is signed out.
	await pat.reload();
	await expect(pat).toHaveURL(/\/login/);

	// The owner links their own provider account from My account, then unlinks it there.
	await own.goto('/settings/account');
	await own.getByTestId('link-sign-in').click();
	await confirmIfAsked(own.locator('#linked-me'));
	await own.locator('#linked-me').getByRole('button', { name: 'Single sign-on' }).click();
	await own.getByLabel('Username').fill('boss');
	await own.getByRole('button', { name: 'Sign in' }).click();
	await expect(own.getByText('Single sign-on linked')).toBeVisible({ timeout: 15_000 });
	const mine = own.getByTestId('my-sso-links');
	await expect(mine).toContainText('as boss');
	await mine.getByRole('button', { name: /^Unlink Single sign-on at / }).click();
	await confirmIfAsked(mine);
	await mine.getByRole('button', { name: 'Unlink', exact: true }).click();
	await expect(own.getByText('Single sign-on unlinked', { exact: false })).toBeVisible();
	await expect(mine).toHaveCount(0);
	// The owner's password session is not one single sign-on made, so it stays.
	await own.reload();
	await expect(own).toHaveURL(/\/settings\/account/);

	await own.goto('/settings/sign-in');
	await confirmIfAsked(card);
	await form.getByLabel('Show the single sign-on button on the sign-in page').uncheck();
	await form.getByLabel(/New people the provider signs in may join/).uncheck();
	await form.getByLabel('Your HolyArrs password').fill(owner().password);
	await form.getByRole('button', { name: 'Save' }).click();
	await expect(own.getByText('Single sign-on saved').first()).toBeVisible();
});

test('sign in with Plex makes a member (fake Plex)', async ({ browser }) => {
	await own.goto('/settings/sign-in');
	const card = own.locator('section', { has: own.getByRole('heading', { name: 'Sign in with Plex' }) });
	await card.getByText('Show the Plex button on the sign-in page').click();
	await card.getByText('Type the server ID').click();
	await card.getByLabel('Server ID people must share (optional)').fill('fake-server');
	await card.getByLabel('Who may join the first time').selectOption('everyone');
	await card.getByRole('button', { name: 'Save' }).click();
	await own.getByRole('button', { name: 'Let everyone join' }).click();
	await expect(own.getByText('Plex sign-in saved')).toBeVisible();

	await own.goto('/settings/appearance');
	const discreet = own.locator('#discreet-signin');
	await expect(discreet).not.toBeChecked();
	await discreet.check();
	await expect(own.getByText('Sign-in appearance saved')).toBeVisible();
	await own.reload();
	await expect(discreet).toBeChecked();

	const passwordUser = await fresh(browser);
	await signIn(passwordUser, owner());
	await expect(passwordUser.getByRole('button', { name: 'Account and appearance' })).toBeVisible();
	await signOut(passwordUser);
	await expect(passwordUser.locator('main[data-discreet-signin]')).toBeVisible();
	await expect(passwordUser.getByTestId('signin-person')).toHaveCount(0);
	await passwordUser.context().close();

	const kid = await fresh(browser);
	await kid.addInitScript(() => {
		localStorage.setItem('holyarrs.recent-people', JSON.stringify([{ name: 'Remembered viewer', way: 'password' }]));
	});
	await kid.goto('/login');
	await expect(kid.getByLabel('Password', { exact: true })).toBeVisible();
	await expect(kid.getByTestId('signin-art')).toHaveCount(0);
	await expect(kid.locator('[data-signin-panel] .brand')).toHaveCount(0);
	// Language and light or dark stay: they say nothing about the server.
	await expect(kid.locator('main[data-discreet-signin] .mode')).toBeVisible();
	await expect(kid.getByTestId('signin-person')).toHaveCount(0);
	const popup = kid.waitForEvent('popup');
	await kid.getByRole('button', { name: 'Plex', exact: true }).click();
	await (await popup).waitForLoadState().catch(() => {});
	await expect(kid).toHaveURL(/\/$/, { timeout: 15_000 });
	await expect(kid.getByRole('button', { name: 'Account and appearance' })).toBeVisible();
	// No HolyArrs password: the Plex link shows, and says a password comes first to change it.
	await kid.goto('/settings/account');
	await expect(kid.getByTestId('my-plex-link')).toContainText('Plex, as plexkid');
	await expect(kid.getByTestId('plex-needs-password')).toBeVisible();
	await expect(kid.getByRole('button', { name: 'Unlink Plex' })).toHaveCount(0);
	await expect(kid.getByTestId('link-sign-in')).toHaveCount(0);

	await own.goto('/settings/users');
	await expect(own.getByText('Jellyfin: Mum')).toBeVisible();
	await expect(own.getByText('Emby: Gran')).toBeVisible();
	await expect(own.getByText('Plex: plexkid')).toBeVisible();

	await own.goto('/settings/appearance');
	await discreet.uncheck();
	await expect(own.getByText('Sign-in appearance saved')).toBeVisible();
	const signedOut = await fresh(browser);
	await signedOut.goto('/login');
	await expect(signedOut.getByTestId('signin-art')).toBeAttached();
	await expect(signedOut.locator('[data-signin-panel] .brand')).toBeVisible();
	await signedOut.context().close();
});

test('a save on a host name HolyArrs does not know says why and where to add the name', async ({ browser, baseURL }) => {
	// *.localhost reaches this machine but is not an allowed host name, so the block stays and the message explains it.
	const page = await fresh(browser);
	const port = new URL(baseURL!).port;
	await page.goto(`http://unknown-name.localhost:${port}/login`);
	await plainForm(page);
	await page.getByLabel('Name').fill(owner().name);
	await page.getByLabel('Password', { exact: true }).fill(owner().password);
	await page.getByRole('button', { name: 'Sign in', exact: true }).click();
	await expect(page.getByText("Saving is blocked because HolyArrs doesn't know the name unknown-name.localhost.")).toBeVisible();
	await expect(page.getByText(/Settings › Sign-in › Allowed host names/).first()).toBeVisible();
	await expect(page).toHaveURL(/\/login/);
	await page.context().close();
});

test('the owner shares one link that two people join through, then takes it back', async ({ browser }) => {
	await own.goto('/settings/users');
	await own.getByRole('button', { name: 'Invite someone' }).click();
	await own.getByLabel('Note for yourself').fill('Family');
	// The options for a shared link are folded away under More options.
	await own.locator('#inv-more summary').click();
	await own.getByLabel('People who can join').fill('0');
	// 0 days is a link with no end date.
	await own.getByLabel('Days the link lasts').fill('0');
	await own.getByRole('button', { name: 'Make an invite link' }).click();
	await expect(own.locator('.fresh')).toContainText('shown only once');
	const link = (await own.locator('.fresh code').textContent())!.trim();

	for (const name of ['famone', 'famtwo']) {
		const p = await fresh(browser);
		await p.goto(new URL(link).pathname);
		await p.getByLabel('Name').fill(name);
		await p.getByLabel('Password', { exact: true }).fill(memberPw);
		await p.getByLabel('Confirm password').fill(memberPw);
		await p.getByRole('button', { name: 'Join and sign in' }).click();
		await expect(p).toHaveURL(/\/$/);
		await p.context().close();
	}

	await own.reload();
	const row = own.locator('#invites-card li', { hasText: 'Family' });
	await expect(row).toContainText('Open, no end date');
	await expect(row).toContainText('Joined: 2 (famone, famtwo)');

	// Taking it back ends the link but keeps who joined.
	await row.getByRole('button', { name: 'Revoke' }).click();
	await expect(row).toContainText('Ended');
	await expect(row).toContainText('Joined: 2 (famone, famtwo)');
	await expect(row.getByRole('button', { name: 'Revoke' })).toHaveCount(0);
	const late = await fresh(browser);
	await late.goto(new URL(link).pathname);
	await expect(late.getByRole('alert')).toContainText('used up');
	await late.context().close();
});
