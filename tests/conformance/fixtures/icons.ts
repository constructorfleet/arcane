import { readFileSync } from 'node:fs';
import { expect, type Page } from '@playwright/test';
import { tableContracts } from '../../../frontend/src/lib/components/arcane-table/table-contracts.js';

export async function expectResourceNameIconSize(page: Page) {
	const icons = page.locator('main .resource-name-icon').filter({ visible: true });
	await expect(icons.first()).toBeVisible();
	const rootSize = await page
		.locator('html')
		.evaluate((element) => parseFloat(getComputedStyle(element).fontSize));
	for (const icon of await icons.all()) {
		await expect(icon).toHaveCSS('width', `${rootSize * 1.5}px`);
		await expect(icon).toHaveCSS('height', `${rootSize * 1.5}px`);
	}
}

export async function expectIdentityRows(
	page: Page,
	options: {
		names: string[];
		glyph: string;
		linked?: boolean;
		scope?: import('@playwright/test').Locator;
	}
) {
	const scope = options.scope ?? page.locator('main');
	expect(options.names.length, 'the fixture must contain identity rows').toBeGreaterThan(0);
	await expect(
		scope.getByText(options.names[0]!, { exact: true }).filter({ visible: true }).first()
	).toBeVisible();
	const cards = scope.locator('[data-slot="resource-card"]').filter({ visible: true });
	const mobile = (await cards.count()) > 0;
	const rows = mobile
		? cards
		: scope.locator('tr[data-entry-kind="row"]').filter({ visible: true });
	await expect(
		rows,
		'every expected record renders through the shared row/card primitive'
	).toHaveCount(options.names.length);
	const catalog = JSON.parse(
		readFileSync(
			new URL('../../../frontend/src/lib/icons/nerd-fonts.json', import.meta.url),
			'utf8'
		)
	) as {
		icons: Record<string, { body: string }>;
	};
	const expectedPath = catalog.icons[options.glyph].body.match(/\sd="([^"]+)"/)?.[1];
	expect(expectedPath, options.glyph).toBeDefined();
	const rootSize = await page
		.locator('html')
		.evaluate((element) => parseFloat(getComputedStyle(element).fontSize));
	for (const name of options.names) {
		const title = page.getByText(name, { exact: true });
		const row = rows.filter({ has: title });
		await expect(row, name).toHaveCount(1);
		const nameCell = mobile
			? row.locator('header').first()
			: row.getByRole('cell').filter({ has: title }).first();
		const contractId = await row.evaluate((element) =>
			element.closest('[data-table-contract]')?.getAttribute('data-table-contract')
		);
		expect(contractId, name + ': row must belong to a registered table schema').toBeTruthy();
		const schema = tableContracts[contractId as keyof typeof tableContracts];
		expect(schema?.identity, name + ': identity schema required').toBeTruthy();
		await expect(
			nameCell.locator('[data-table-identity]'),
			name + ': shared identity cell required'
		).toHaveCount(1);
		let aliases: readonly string[] = [];
		if (schema.identity)
			aliases =
				typeof schema.identity.icon === 'string' ? [schema.identity.icon] : schema.identity.icon;
		const exports = readFileSync(
			new URL('../../../frontend/src/lib/icons/index.ts', import.meta.url),
			'utf8'
		);
		const allowedGlyphs = aliases.map(
			(alias) =>
				exports.match(
					new RegExp('default as ' + alias + " } from 'virtual:icons/nerd/([^']+)'")
				)?.[1]
		);
		expect(allowedGlyphs, name + ': glyph must match schema').toContain(options.glyph);
		const icon = nameCell.locator('svg.resource-name-icon');
		await expect(icon, `${name} must have its own resource icon`).toHaveCount(1);
		await expect(icon).toHaveCSS('width', `${rootSize * 1.5}px`);
		await expect(icon).toHaveCSS('height', `${rootSize * 1.5}px`);
		await expect(icon.locator('path')).toHaveAttribute('d', expectedPath!);
		const holder = nameCell.locator('[data-identity-icon]');
		await expect(holder).toHaveCount(1);
		await expect(holder).toHaveCSS('width', `${rootSize * 2.25}px`);
		await expect(holder).toHaveCSS('height', `${rootSize * 2.25}px`);
		await expect(holder).toHaveCSS('border-top-style', 'solid');
		const centering = await holder.evaluate((element) => {
			const box = element.getBoundingClientRect();
			const glyph = element.querySelector('.resource-name-icon')!.getBoundingClientRect();
			return [
				Math.abs(glyph.left - box.left - (box.right - glyph.right)),
				Math.abs(glyph.top - box.top - (box.bottom - glyph.bottom))
			];
		});
		expect(centering[0]).toBeLessThan(1);
		expect(centering[1]).toBeLessThan(1);
		if (options.linked === undefined) continue;
		const link = nameCell.getByRole('link').filter({ hasText: name }).first();
		if (options.linked) {
			await expect(link).toHaveAttribute('href', /.+/);
			await expect(link).toHaveCSS('cursor', 'pointer');
			if (!mobile) await expect(link).toHaveAttribute('data-resource-name-link', '');
		} else {
			await expect(link).toHaveCount(0);
			await expect(nameCell.getByText(name, { exact: true })).not.toHaveCSS('cursor', 'pointer');
		}
	}
}
