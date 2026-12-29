import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Page } from '@playwright/test';
import { noSidewaysScroll, owner, signIn, addFromSearch } from '../helpers/helpers.ts';

// Settings: My account on top, then the six groups, setting search with a deep link that scrolls to
// and highlights the field, the save bar and its leave guard, Advanced
// disclosures that stay as each person left them, and Movies and TV defaults
// that the add dialog starts from.
test.describe.configure({ mode: 'serial' });

let page: Page;
test.beforeAll(async ({ browser }) => {
	page = await (await browser.newContext()).newPage();
	await signIn(page, owner());
});
test.afterAll(async () => {
	await page.context().close();
});

test('Settings home: the section cards; a card opens its section, a page shows its siblings, Back returns', async () => {
	await page.goto('/settings');
	await expect(page.getByRole('heading', { name: 'Settings', level: 1 })).toBeVisible();
	await expect(page.getByTestId('settings-group').getByRole('heading', { level: 2 })).toHaveText([
		'Libraries', 'Downloads', 'Media Quality', 'Users & Access', 'Connected Apps', 'Notifications', 'System'
	]);
	const downloads = page.getByTestId('settings-group').filter({ hasText: 'Downloads' });
	await expect(downloads).toContainText('Sites to search and apps that download');
	await downloads.click();
	await expect(page).toHaveURL(/\/settings\/downloads$/);
	await expect(page.getByTestId('settings-group-name')).toHaveText('Downloads');
	await page.locator('main').getByRole('link', { name: /Indexers/ }).first().click();
	await expect(page).toHaveURL(/\/settings\/sources$/);
	// From 768px the sidebar lists the pages and the top bar goes back; the back link and the page tabs are the phone's way round.
	await page.setViewportSize({ width: 390, height: 844 });
	const nav = page.getByRole('navigation', { name: 'Settings sections' });
	await expect(nav.getByRole('link', { name: 'Downloaders', exact: true })).toBeVisible();
	await expect(nav.getByRole('link', { name: 'Folders', exact: true })).toHaveCount(0);
	await page.getByTestId('settings-back').click();
	await expect(page).toHaveURL(/\/settings\/downloads$/);
	await page.getByTestId('settings-back').click();
	await expect(page).toHaveURL(/\/settings$/);
	await expect(page.locator('.sx-ghost')).toHaveCount(0);
	await page.setViewportSize({ width: 1280, height: 720 });
});

test('the owner can open Folders from Libraries and Storage from System', async () => {
	await page.goto('/settings');
	for (const [group, label, path, content] of [
		['Libraries', 'Folders', '/settings/library-folders', 'Storage groups'],
		['System', 'Storage', '/settings/storage', 'What is using space']
	]) {
		await page.getByTestId('settings-group').filter({ has: page.getByRole('heading', { name: group, exact: true }) }).click();
		await page.getByTestId('section-pages').getByRole('link', { name: new RegExp('^' + label) }).click();
		await expect(page).toHaveURL(path);
		await expect(page.getByRole('heading', { name: content, exact: true })).toBeVisible();
		// Wide screens: the Settings menu on the side marks the page you are on.
		await expect(page.getByRole('link', { name: label, exact: true }).and(page.locator('[aria-current="page"]'))).toBeVisible();
		await page.goto('/settings');
	}
});

test('Storage has one home: search opens its own page, Maintenance keeps only the jobs', async () => {
	await page.goto('/settings');
	await page.getByTestId('search-box').fill('disk space');
	await page.getByRole('link', { name: 'Storage System · page' }).click();
	await expect(page).toHaveURL('/settings/storage');
	await expect(page.getByRole('heading', { name: 'What is using space', exact: true })).toBeVisible();
	await page.goto('/settings/health');
	await expect(page.locator('#jobs')).toBeAttached();
	await expect(page.locator('#storage')).toHaveCount(0);
});

test('leaving Profile for Settings shows the cards, with no sheet left over the page', async () => {
	// Profile is not one of the home's cards, so the sheet that covers the page for the move back has nothing to shrink into.
	// From 768px the sidebar lists the pages and the top bar goes back; the back link and the page tabs are the phone's way round.
	await page.setViewportSize({ width: 390, height: 844 });
	await page.goto('/settings/account');
	await expect(page.locator('#profile-me')).toBeVisible();
	await page.getByTestId('settings-back').click();
	await expect(page).toHaveURL(/\/settings\/profile$/);
	await page.getByTestId('settings-back').click();
	await expect(page).toHaveURL(/\/settings$/);
	await expect(page.getByTestId('settings-group')).toHaveCount(7);
	await expect(page.locator('.sx-ghost')).toHaveCount(0);
	await page.setViewportSize({ width: 1280, height: 720 });
});

test('search finds one setting, and its link scrolls to it, opens Advanced and highlights it', async () => {
	await page.goto('/settings');
	await page.getByTestId('search-box').fill('free space');
	const result = page.getByTestId('setting-result').filter({ hasText: 'Always leave this much free space' });
	await expect(result).toContainText('Libraries › Naming › Advanced');
	await result.click();
	await expect(page).toHaveURL(/\/settings\/naming#min-free$/);
	const field = page.locator('#min-free');
	await expect(field).toBeVisible();
	await expect(field).toBeInViewport();
	await expect(field).toBeFocused();
	await expect(page.locator('.flash-target')).toContainText('Always leave this much free space');
	// The Advanced it sits in is open now.
	await expect(page.locator('#where-files-go details.advanced')).toHaveAttribute('open', '');
});

test('a direct link to a field inside More options opens it, scrolls there and focuses it', async () => {
	await page.goto('/settings/sign-in#hosts-card');
	await expect(page.locator('details[data-testid="more-options"]').filter({ has: page.locator('#hosts-card') })).toHaveAttribute('open', '');
	await expect(page.locator('#hosts-card')).toBeInViewport();
	await page.goto('/settings/users#inv-note');
	await expect(page.locator('#inv-note')).toBeVisible();
	await expect(page.locator('#inv-note')).toBeFocused();
	await page.goto('/settings/account#pw-current');
	await expect(page.locator('#pw-current')).toBeVisible();
});

test('a failed trailers save puts the switch back and says why, in plain words', async () => {
	await page.goto('/settings/appearance');
	const box = page.locator('#autoplay-trailers');
	const was = await box.isChecked();
	await page.route('**/api/v1/settings/ui', (r) => (r.request().method() === 'PUT' ? r.fulfill({ status: 500, json: { error: 'disk is read-only' } }) : r.fallback()));
	await box.click();
	await expect(page.getByTestId('autoplay-error')).toHaveText('Not saved. Disk is read-only.');
	await expect(box).toBeChecked({ checked: was });
	await page.unroute('**/api/v1/settings/ui');
});

test('the minimal look is saved in this browser, lasts a reload, and Full brings the full look back', async () => {
	await page.goto('/settings/appearance');
	const looks = page.locator('#look');
	await looks.getByRole('radio', { name: 'Minimal' }).click();
	await expect(page.locator('html')).toHaveAttribute('data-look', 'minimal');
	await expect(page.getByTestId('wall-off-minimal')).toBeVisible();
	await page.reload();
	await expect(page.locator('html')).toHaveAttribute('data-look', 'minimal');
	await expect(looks.getByRole('radio', { name: 'Minimal' })).toHaveAttribute('aria-checked', 'true');
	await looks.getByRole('radio', { name: 'Full' }).click();
	await expect(page.locator('html')).not.toHaveAttribute('data-look', /./);
	await expect(page.getByTestId('wall-off-minimal')).toHaveCount(0);
});

test('search by another word, and the keyboard reaches the result', async () => {
	await page.goto('/settings');
	const box = page.getByTestId('search-box');
	await box.fill('dark mode');
	await expect(page.getByTestId('setting-result').first()).toContainText('Theme');
	await box.press('Tab');
	await expect(page.getByTestId('setting-result').first()).toBeFocused();
	await page.keyboard.press('Enter');
	await expect(page).toHaveURL(/\/settings\/appearance#theme$/);
	await expect(page.getByRole('radiogroup', { name: 'Built in' })).toBeVisible();
	await page.goto('/settings');
	await page.getByTestId('search-box').fill('zebra crossing');
	await expect(page.getByText('No matching settings')).toBeVisible();
});

test('the save bar shows only with a change; Discard puts it back', async () => {
	await page.goto('/settings/music');
	await expect(page.getByRole('heading', { name: 'New Music', level: 1 })).toBeVisible();
	const bar = page.getByTestId('savebar');
	await expect(bar).toHaveCount(0);
	const before = await page.getByLabel('New albums').inputValue();
	const other = await page.getByLabel('New albums').locator('option').evaluateAll((os, b) => (os as HTMLOptionElement[]).map((o) => o.value).find((v) => v !== b)!, before);
	await page.getByLabel('New albums').selectOption(other);
	await expect(bar).toContainText('Unsaved changes');
	await bar.getByRole('button', { name: 'Discard' }).click();
	await expect(bar).toHaveCount(0);
	await expect(page.getByLabel('New albums')).toHaveValue(before);
});

test('leaving with unsaved changes asks first; Stay keeps them, Leave goes', async () => {
	await page.goto('/settings/requests');
	await page.getByLabel('Movie requests', { exact: true }).fill('7');
	await expect(page.getByTestId('savebar')).toBeVisible();
	// Another page of the group, from the Settings menu on the side.
	await page.locator('aside').getByRole('link', { name: 'Sign-in', exact: true }).click();
	const ask = page.getByRole('dialog', { name: 'Leave without saving?' });
	await expect(ask).toBeVisible();
	await ask.getByRole('button', { name: 'Stay' }).click();
	await expect(ask).toBeHidden();
	await expect(page).toHaveURL(/\/settings\/requests$/);
	await expect(page.getByLabel('Movie requests', { exact: true })).toHaveValue('7');

	// Another page of the group, from the Settings menu on the side.
	await page.locator('aside').getByRole('link', { name: 'Sign-in', exact: true }).click();
	await page.getByRole('dialog', { name: 'Leave without saving?' }).getByRole('button', { name: 'Leave without saving' }).click();
	await expect(page.getByRole('heading', { name: 'Sign-in', level: 1 })).toBeVisible();
	await page.goto('/settings/requests');
	await expect(page.getByLabel('Movie requests', { exact: true })).not.toHaveValue('7');
});

test('Save in the bar saves through the page form, with a toast', async () => {
	await page.goto('/settings/requests');
	const field = page.getByLabel('Movie requests', { exact: true });
	const before = await field.inputValue();
	await field.fill(String(Number(before) + 1));
	await page.getByTestId('savebar').getByRole('button', { name: 'Save' }).click();
	await expect(page.getByText('Request settings saved')).toBeVisible();
	await expect(page.getByTestId('savebar')).toHaveCount(0);
	await page.reload();
	await expect(field).toHaveValue(String(Number(before) + 1));
	await field.fill(before);
	await page.getByTestId('savebar').getByRole('button', { name: 'Save' }).click();
	await expect(page.getByText('Request settings saved').first()).toBeVisible();
});

test('Approvals lists the owner with their own switch, on by default, and saves it', async () => {
	await page.goto('/settings/requests');
	const card = page.locator('#approvals');
	await expect(card.getByText('Approve requests automatically')).toBeVisible();
	await expect(card.getByText('Off = those requests wait for you. Music follows Movies. Plex watchlist titles follow the same switches.')).toBeVisible();
	const owner = card.getByRole('checkbox').first();
	await expect(owner).toBeChecked();
	await owner.uncheck();
	await page.getByTestId('savebar').getByRole('button', { name: 'Save' }).click();
	await expect(page.getByText('Request settings saved').first()).toBeVisible();
	await page.reload();
	await expect(card.getByRole('checkbox').first()).not.toBeChecked();
	expect((await (await page.request.get('/api/v1/settings/asks')).json()).owner_auto_approve).toBe(false);
	await card.getByRole('checkbox').first().check();
	await page.getByTestId('savebar').getByRole('button', { name: 'Save' }).click();
	await expect(page.getByTestId('savebar')).toHaveCount(0);
});

test('Advanced starts closed and stays as the person left it', async () => {
	await page.goto('/settings/search');
	const card = page.locator('#early-fake');
	const advanced = card.locator('details.advanced');
	await expect(advanced).not.toHaveAttribute('open', '');
	await expect(page.getByLabel('Hours a Release may be early')).toBeHidden();
	const kept = () => page.evaluate(() => Object.keys(localStorage).filter((k) => k.startsWith('holyarrs.settings.advanced.') && k.endsWith('.early-fake')).length);
	await advanced.getByText('Advanced').click();
	await expect(page.getByLabel('Hours a Release may be early')).toBeVisible();
	await expect.poll(kept).toBe(1);
	await page.reload();
	await expect(page.getByLabel('Hours a Release may be early')).toBeVisible();
	// Other cards keep their own state.
	await expect(page.locator('#season-packs details.advanced')).not.toHaveAttribute('open', '');
	await advanced.getByText('Advanced').click();
	await expect.poll(kept).toBe(0);
	await page.reload();
	await expect(page.getByLabel('Hours a Release may be early')).toBeHidden();
});

test('Movies and TV defaults: saved choices are where the add movie dialog starts', async () => {
	await page.goto('/settings/title-defaults');
	await expect(page.getByRole('heading', { name: 'New Titles', level: 1 })).toBeVisible();
	const movies = page.locator('#movie-defaults');
	const folder = movies.getByLabel('Library folder');
	await expect(folder).toHaveValue('0');
	// Search when added starts from the last add's choice, so it is not checked here.

	// A folder and Pick rules of its own, Keep up to date and Search when added off.
	const first = (await folder.locator('option').nth(1).getAttribute('value'))!;
	await folder.selectOption(first);
	await movies.getByLabel('Quality', { exact: true }).selectOption({ label: '4K' });
	await movies.getByLabel('Keep up to date').uncheck();
	await movies.getByLabel('Search when added').setChecked(false);
	const bar = page.getByTestId('savebar');
	await bar.getByRole('button', { name: 'Save' }).click();
	await expect(page.getByText('Movie and show defaults saved')).toBeVisible();
	await expect(bar).toHaveCount(0);
	await page.reload();
	await expect(movies.getByLabel('Library folder')).toHaveValue(first);
	await expect(movies.getByLabel('Quality', { exact: true }).locator('option:checked')).toHaveText('4K');
	await expect(movies.getByLabel('Keep up to date')).not.toBeChecked();
	await expect(movies.getByLabel('Search when added')).not.toBeChecked();

	// The add dialog starts from them (Salt Choir is never added by the earlier tests).
	const dialog = await addFromSearch(page, 'salt choir', 'Salt Choir');
	await expect(dialog.getByLabel('Library folder')).toHaveValue(first);
	await expect(dialog.getByLabel('Pick rules').locator('option:checked')).toHaveText('4K');
	await expect(dialog.getByLabel('Keep up to date')).not.toBeChecked();
	await expect(dialog.getByLabel('Search when added')).not.toBeChecked();
	// A folder chosen in one add is not where the next add starts.
	const values = await dialog.getByLabel('Library folder').locator('option').evaluateAll((os) => os.map((o) => (o as HTMLOptionElement).value));
	const other = values.find((v) => v !== first);
	if (other) {
		await dialog.getByLabel('Library folder').selectOption(other);
		await dialog.getByRole('button', { name: 'Cancel' }).click();
		await expect(dialog).toBeHidden();
		await page.getByRole('button', { name: 'Add Salt Choir' }).click();
		await expect(dialog.getByLabel('Library folder')).toHaveValue(first);
		await expect(dialog.getByLabel('Library folder')).not.toHaveValue(other);
	} else {
		test.info().annotations.push({ type: 'note', description: 'Only one movie folder: the second-add folder check needs two.' });
	}
	await dialog.getByRole('button', { name: 'Cancel' }).click();
	await expect(dialog).toBeHidden();

	// Back to the built-in choices for the tests after this one.
	await page.goto('/settings/title-defaults');
	await movies.getByLabel('Library folder').selectOption('0');
	await movies.getByLabel('Quality', { exact: true }).selectOption('0');
	await movies.getByLabel('Keep up to date').check();
	await movies.getByLabel('Search when added').check();
	await bar.getByRole('button', { name: 'Save' }).click();
	await expect(page.getByText('Movie and show defaults saved').first()).toBeVisible();
	await expect(bar).toHaveCount(0);
});

test('Danger zone is last, outlined, and asks before a restart', async () => {
	await page.goto('/settings/danger');
	await page.getByTestId('control-app').getByRole('button', { name: 'Restart HolyArrs' }).click();
	const box = page.getByTestId('confirm');
	await expect(box).toContainText('restart HolyArrs');
	await box.getByRole('button', { name: 'Cancel' }).click();
	await expect(box).toHaveCount(0);
});

test('a phone: Settings home is the cards, a page opens alone with a back link, no sideways scroll', async () => {
	await page.setViewportSize({ width: 320, height: 720 });
	await page.goto('/settings');
	await noSidewaysScroll(page);
	// A phone gets a plain list instead of the cards.
	await page.getByTestId('settings-list-item').first().click();
	const back = page.getByRole('link', { name: 'Back to Settings' });
	await expect(back).toBeVisible();
	await noSidewaysScroll(page);
	await back.click();
	await expect(page).toHaveURL(/\/settings$/);
	await page.setViewportSize({ width: 1280, height: 720 });
});

test('accessibility: Settings home, a search and a page with the save bar', async () => {
	await page.goto('/settings');
	// The cards fade in one after another; scan them once they are in (the poster wall behind keeps drifting, so leave endless ones out).
	await page.locator('.bento').evaluate((el) => Promise.all(el.getAnimations({ subtree: true }).filter((a) => a.effect?.getTiming().iterations !== Infinity).map((a) => a.finished)));
	expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
	await page.getByTestId('search-box').fill('password');
	expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
	await page.goto('/settings/naming');
	await page.getByLabel('Keep deleted files for').fill('8');
	await expect(page.getByTestId('savebar')).toBeVisible();
	// Scan the bar once it has finished rising in, not halfway through its fade.
	await page.getByTestId('savebar').evaluate((el) => Promise.all(el.getAnimations({ subtree: true }).map((x) => x.finished)));
	expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
	await page.getByTestId('savebar').getByRole('button', { name: 'Discard' }).click();
});

test('URL base: a saved path is cleaned, asks for a restart, and can be cleared', async () => {
	await page.goto('/settings/this-app');
	// URL base is a rare setting, so it sits under More options (closed until opened).
	await page.getByTestId('more-options').getByText('More options').click();
	const card = page.getByTestId('url-base-form');
	await expect(card).toBeVisible();
	await card.getByLabel('URL base').fill('holyarrs/');
	await card.getByRole('button', { name: 'Save' }).click();
	await expect(card.getByLabel('URL base')).toHaveValue('/holyarrs');
	await expect(card.getByRole('status')).toContainText('Needs a restart');
	// Back to none so the tests after this one start the same way.
	await card.getByLabel('URL base').fill('');
	await card.getByRole('button', { name: 'Save' }).click();
	await expect(card.getByLabel('URL base')).toHaveValue('');
	await expect(card.getByRole('status')).toHaveCount(0);
});

test('Requests from Seerr and Overseerr: switch on, make a key shown once, remove it (#85)', async () => {
	await page.goto('/settings/request-apps');
	await page.locator('#request-apps-how a').click();
	await expect(page).toHaveURL(/\/settings\/api#seerr-card$/);
	const card = page.locator('#seerr-card');
	await expect(card).toBeVisible();
	const on = card.getByTestId('seerr-on');
	await expect(on).not.toBeChecked();
	await on.check();
	await expect(on).toBeChecked();
	const shows = card.getByTestId('seerr-side-sonarr');
	await expect(shows).toContainText('/sonarr');
	await expect(card.getByTestId('seerr-side-radarr')).toContainText('/radarr');
	await expect(card.getByTestId('seerr-delete')).not.toBeChecked();

	await shows.getByRole('button', { name: 'Make key' }).click();
	const fresh = card.getByTestId('seerr-fresh');
	await expect(fresh).toContainText('shown only once');
	const key = (await fresh.locator('code').textContent())!.trim();
	expect(key).toMatch(/^[0-9a-f]{32}$/);
	await expect(card.getByTestId('seerr-key-sonarr')).toContainText(`Key ending in ${key.slice(-4)},`);
	await fresh.getByRole('button', { name: 'Close', exact: true }).click();
	await expect(fresh).toHaveCount(0);
	// Shown once: after a reload only the last four characters are left.
	await page.reload();
	await expect(card.getByTestId('seerr-key-sonarr')).toContainText(key.slice(-4));
	await expect(card).not.toContainText(key);

	await card.getByTestId('seerr-side-sonarr').getByRole('button', { name: 'Remove key' }).click();
	await page.getByTestId('ask-yes').click();
	await expect(card.getByTestId('seerr-side-sonarr')).toContainText('No key');
	await card.getByTestId('seerr-on').uncheck();
	await expect(card.getByTestId('seerr-side-sonarr')).toHaveCount(0);
});

test('Proxy: another host needs its password again, and an old sign-in asks for yours without losing the edits', async () => {
	await page.goto('/settings/this-app');
	await page.getByTestId('more-options').getByText('More options').click();
	const card = page.getByTestId('proxy-form');
	const [host, user, pass, skip] = ['#proxy-host', '#proxy-user', '#proxy-pass', '#proxy-bypass'].map((id) => card.locator(id));
	const hint = card.locator('#proxy-pass-hint');
	const problem = card.locator('.form-error');
	const button = card.getByRole('button', { name: 'Save' });
	// The answer refills the form, so wait for it before the next edit.
	const save = async () => {
		await button.click();
		await expect(button).not.toHaveAttribute('aria-busy', 'true');
	};
	await expect(card.locator('#proxy-type')).toBeEnabled();
	await card.locator('#proxy-type').selectOption('http');
	await host.fill('127.0.0.1');
	await card.locator('#proxy-port').fill('1');
	await user.fill('river');
	await expect(hint).toHaveCount(0);
	await pass.fill('proxy-word-one');
	await save();
	await expect(pass).toHaveValue('');
	await expect(hint).toHaveText('Leave empty to keep the saved password');

	await host.fill('127.0.0.2');
	await expect(hint).toHaveText('Enter the password again, because the type, host or port changed');
	await save();
	await expect(problem).toHaveText("The proxy's type, host or port changed, so enter its password again.");
	await expect(host).toHaveValue('127.0.0.2');
	await user.fill('');
	await expect(hint).toHaveCount(0);
	await user.fill('river');
	await pass.fill('proxy-word-two');
	await save();
	await expect(problem).toHaveCount(0);
	await expect(pass).toHaveValue('');
	await expect(hint).toHaveText('Leave empty to keep the saved password');

	// The page thinks the password was just typed; the server says it is too long ago.
	let fresh = false;
	const proxyRoute = '**/api/v1/settings/proxy';
	const reauthRoute = '**/api/v1/auth/reauth';
	await page.route(proxyRoute, (route) =>
		route.request().method() === 'PUT' && !fresh
			? route.fulfill({ status: 403, json: { error: 'confirm your local password again before using this route', code: 'reauth' } })
			: route.continue());
	await page.route(reauthRoute, async (route) => {
		const response = await route.fetch();
		fresh = response.ok();
		await route.fulfill({ response });
	});
	await host.fill('127.0.0.3');
	await pass.fill('proxy-word-three');
	await skip.fill('*.example.com');
	await save();
	const prompt = page.getByTestId('confirm-sign-in');
	await expect(prompt).toBeVisible();
	await expect(problem).toHaveCount(0);
	await prompt.locator('input[type=password]').fill(owner().password);
	await prompt.getByRole('button', { name: 'Confirm', exact: true }).click();
	await expect(prompt).toHaveCount(0);
	await expect(host).toHaveValue('127.0.0.3');
	await expect(pass).toHaveValue('proxy-word-three');
	await expect(skip).toHaveValue('*.example.com');
	await save();
	await expect(problem).toHaveCount(0);
	await expect(pass).toHaveValue('');
	await expect(host).toHaveValue('127.0.0.3');
	await page.unroute(proxyRoute);
	await page.unroute(reauthRoute);

	// Off again, so the tests after this one start the same way.
	await card.locator('#proxy-type').selectOption('');
	await save();
	await expect(button).toBeDisabled();
	await expect(problem).toHaveCount(0);
	await page.reload();
	await expect(card.locator('#proxy-type')).toBeEnabled();
	await expect(card.locator('#proxy-type')).toHaveValue('');
});

test('Import in the first-run steps: a saved sign-in after a while asks for the password', async () => {
	// The page thinks the password was just typed; the server says it is too long ago.
	let fresh = false;
	const lookupRoute = '**/api/v1/migrate/key-lookup';
	const reauthRoute = '**/api/v1/auth/reauth';
	await page.route(lookupRoute, (route) => {
		const { use_plex } = route.request().postDataJSON() as { use_plex?: boolean };
		if (!use_plex) return route.fulfill({ json: { key: '', need_login: true, plex_available: true } });
		return fresh
			? route.fulfill({ json: { key: '', problem: 'not_admin' } })
			: route.fulfill({ status: 403, json: { error: 'confirm your local password again', code: 'reauth' } });
	});
	await page.route(reauthRoute, async (route) => {
		const response = await route.fetch();
		fresh = response.ok();
		await route.fulfill({ response });
	});
	await page.goto('/welcome?first=1&step=parts&sub=apps-a');
	await page.getByTestId('welcome-import-seerr').click();
	await page.locator('#rs-host').fill('seerr.invalid');
	await page.locator('.key-fetch').click();
	await page.getByTestId('read-key-plex').click();
	const prompt = page.getByTestId('confirm-sign-in');
	await expect(prompt).toBeVisible();
	await expect(page.getByTestId('read-key-problem')).toHaveCount(0);
	await prompt.locator('input[type=password]').fill(owner().password);
	await prompt.getByRole('button', { name: 'Confirm', exact: true }).click();
	await expect(prompt).toHaveCount(0);
	await page.getByTestId('read-key-plex').click();
	await expect(page.getByTestId('read-key-problem')).toBeVisible();
	await page.unroute(lookupRoute);
	await page.unroute(reauthRoute);
});
