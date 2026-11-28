import { expect, test } from '@playwright/test';

test('actual release notes upgrades every sanitized Markdown and nested table without losing document semantics', async ({
	page
}) => {
	await page.goto('/?scenario=release-notes');
	const notes = page.locator('.release-notes');
	const tables = notes.locator('table');
	await expect(tables).toHaveCount(4);
	await expect(notes.locator('table:not([data-table-contract])')).toHaveCount(0);
	for (const table of await tables.all()) {
		await expect(table).toHaveAttribute('data-table-contract', 'release-notes-metadata');
		await expect(table).toHaveAttribute('data-table-kind', 'metadata');
		await expect(table).toHaveAttribute('data-slot', 'table');
	}
	await expect(notes.getByRole('link', { name: 'reference', exact: true })).toHaveAttribute(
		'href',
		'https://example.test/docs'
	);
	const first = tables.first();
	await expect(first.getByRole('columnheader', { name: 'Name', exact: true })).toHaveCSS(
		'text-align',
		'left'
	);
	await expect(first.getByRole('columnheader', { name: 'Count', exact: true })).toHaveCSS(
		'text-align',
		'right'
	);
	await expect(first.getByRole('cell', { name: '7', exact: true })).toHaveCSS(
		'text-align',
		'right'
	);
	const alert = notes.locator('.markdown-alert');
	await expect(alert.getByRole('cell', { name: 'alert record', exact: true })).toBeVisible();
	await expect(
		notes.getByRole('table', { name: 'Raw outer', exact: true }).locator('caption')
	).toHaveText('Raw caption');
	await expect(notes.getByRole('rowheader', { name: 'Outer row', exact: true })).toHaveAttribute(
		'scope',
		'row'
	);
	await expect(
		notes
			.getByRole('table', { name: 'Raw inner', exact: true })
			.getByRole('cell', { name: 'Inner record', exact: true })
	).toBeVisible();
	const text = (await notes.textContent()) ?? '';
	const fragments = [
		'Before content.',
		'reference',
		'After first table.',
		'alert record',
		'After alert.',
		'Inner record',
		'After nested table.'
	];
	const positions = fragments.map((fragment) => text.indexOf(fragment));
	expect(positions.every((position) => position >= 0)).toBe(true);
	expect(positions).toEqual([...positions].sort((a, b) => a - b));
	await expect(notes.locator('script,[onclick],[onerror],a[href^="javascript:"]')).toHaveCount(0);
	expect(await page.evaluate(() => Reflect.get(globalThis, 'releaseNotesUnsafe'))).toBeUndefined();
});

test('release notes replaces and unmounts attached table components without stale DOM', async ({
	page
}) => {
	await page.goto('/?scenario=release-notes');
	await expect(page.locator('table')).toHaveCount(4);
	await page.getByRole('button', { name: 'Replace markdown', exact: true }).click();
	await expect(page.locator('table')).toHaveCount(1);
	await expect(page.getByRole('cell', { name: 'Replacement record', exact: true })).toBeVisible();
	await expect(page.getByText('Inner record', { exact: true })).toHaveCount(0);
	await page.getByRole('button', { name: 'Unmount notes', exact: true }).click();
	await expect(page.locator('table')).toHaveCount(0);
	await page.getByRole('button', { name: 'Mount notes', exact: true }).click();
	await expect(page.locator('table')).toHaveCount(1);
	await expect(page.getByRole('cell', { name: 'Replacement record', exact: true })).toBeVisible();
	await expect(
		page.locator('table:not([data-table-contract="release-notes-metadata"])')
	).toHaveCount(0);
});
