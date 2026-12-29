import { expect, test } from '@playwright/test';
import { api } from '../helpers/api.ts';
import { owner, signIn } from '../helpers/helpers.ts';

// A clean-up rule can be turned on once it was previewed, also when it is
// previewed right after it was saved.
const name = 'Previewed at once';

test('a rule previewed right after saving can be turned on without a reload', async ({ page }) => {
	await signIn(page, owner());
	const call = await api(page);
	await page.goto('/settings/cleanup');
	await page.getByTestId('cleanup-add').click();
	const form = page.getByRole('dialog').filter({ has: page.getByTestId('cleanup-name') });
	await form.getByTestId('cleanup-name').fill(name);
	await form.getByRole('checkbox', { name: 'luis' }).check();
	await form.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(form).toBeHidden();
	try {
		const rule = page.getByTestId('cleanup-rule').filter({ hasText: name });
		const turnOn = rule.getByRole('button', { name: 'Turn on', exact: true });
		await expect(turnOn).toBeDisabled();
		await rule.getByRole('button', { name: 'Preview', exact: true }).click();
		await expect(turnOn).toBeEnabled();
	} finally {
		const { rules } = (await (await call('GET', '/library/cleanup-rules')).json()) as { rules: { id: number; name: string }[] };
		for (const r of rules.filter((x) => x.name === name)) await call('DELETE', `/library/cleanup-rules/${r.id}`);
	}
});

// A preview may take a while. Closing it and opening another rule's must never
// end with the first rule's titles, or its error, under the second rule's name.
for (const late of ['answer', 'error'] as const) {
	test(`a late ${late} of a closed preview leaves the next preview alone`, async ({ page }) => {
		await signIn(page, owner());
		const call = await api(page);
		const made: number[] = [];
		const add = async (name: string) => {
			const res = await call('POST', '/library/cleanup-rules', { name, kind: 'movie', grace_days: 14, conditions: { asked_by: [1] } });
			made.push(((await res.json()) as { id: number }).id);
		};
		const answer = (id: number, name: string) => ({ matches: [{ title_id: id, name, year: 2001, bytes: 1, why: ['asked_by'] }], skipped: [], bytes: 1, folder_titles: 9, unread: false, too_wide: false });
		try {
			await add('Slow rule');
			await add('Quick rule');
			let release = () => {};
			const wait = new Promise<void>((go) => (release = go));
			await page.route(`**/cleanup-rules/${made[0]}/preview`, async (r) => {
				await wait;
				await (late === 'answer' ? r.fulfill({ json: answer(1, 'Title of the slow rule') }) : r.fulfill({ status: 500, json: { error: 'broke' } }));
			});
			await page.route(`**/cleanup-rules/${made[1]}/preview`, (r) => r.fulfill({ json: answer(2, 'Title of the quick rule') }));
			await page.goto('/settings/cleanup');
			const press = (name: string) => page.getByTestId('cleanup-rule').filter({ hasText: name }).getByRole('button', { name: 'Preview', exact: true }).click();
			await press('Slow rule');
			await expect(page.getByRole('dialog', { name: /Slow rule/ })).toBeVisible();
			await page.keyboard.press('Escape');
			await expect(page.getByRole('dialog')).toHaveCount(0);
			await press('Quick rule');
			const sheet = page.getByRole('dialog', { name: /Quick rule/ });
			await expect(sheet.getByTestId('cleanup-match')).toContainText('Title of the quick rule');
			const landed = page.waitForResponse((r) => r.url().endsWith(`/cleanup-rules/${made[0]}/preview`));
			release();
			await (await landed).finished();
			await page.waitForTimeout(500);
			await expect(sheet.getByTestId('cleanup-match')).toHaveText(/Title of the quick rule/);
		} finally {
			for (const id of made) await call('DELETE', `/library/cleanup-rules/${id}`);
		}
	});
}
