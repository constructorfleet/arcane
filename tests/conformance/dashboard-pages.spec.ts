import { expect, test } from '@playwright/test';

import { installResourcePageAPI, resourceEnvironment } from './fixtures/api.js';

test.use({ baseURL: process.env.HIVEMIND_ACCEPTANCE_URL || 'http://127.0.0.1:4176' });

for (const reducedMotion of ['no-preference', 'reduce'] as const) {
	test(`HiveMind startup and sidebar branding with reduced motion ${reducedMotion}`, async ({
		page,
		isMobile
	}) => {
		await page.emulateMedia({ reducedMotion });
		await installResourcePageAPI(page, { responses: {} });
		let continueBootstrap: () => void = () => undefined;
		const bootstrap = new Promise<void>((resolve) => {
			continueBootstrap = resolve;
		});
		await page.route('**/api/auth/bootstrap', async (route) => {
			await bootstrap;
			await route.fallback();
		});
		const splash = page.locator('#startup-splash');
		try {
			await page.goto('/dashboard', { waitUntil: 'domcontentloaded' });
			await expect(splash).toBeVisible();
			const expectedFile =
				reducedMotion === 'reduce' ? 'barnabee-static.webp' : 'barnabee-flapping.webp';
			await expect
				.poll(() => splash.locator('img').evaluate((img: HTMLImageElement) => img.currentSrc))
				.toContain(expectedFile);
		} finally {
			continueBootstrap();
		}
		await expect(splash).toHaveCount(0);
		if (!isMobile) {
			const banner = page.locator('[data-sidebar="header"]').getByRole('img', { name: 'HiveMind' });
			await expect(banner).toBeVisible();
			await expect(banner).toHaveAttribute('src', /\/branding\/hivemind-full\.png$/);
			await expect.poll(async () => (await banner.boundingBox())?.width ?? 0).toBeGreaterThan(220);
		}
	});
}

test('dashboard agent table follows shared table and navigation contracts', async ({
	page,
	isMobile
}) => {
	test.skip(isMobile, 'The dashboard uses cards on mobile.');
	const api = await installResourcePageAPI(page, {
		environments: [resourceEnvironment],
		permissions: [
			'dashboard:read',
			'environments:read',
			'containers:list',
			'images:list',
			'projects:list'
		],
		responses: {
			'/containers/counts': {
				success: true,
				data: { runningContainers: 4, totalContainers: 7, updatesAvailable: 0 }
			},
			'/images/counts': {
				success: true,
				data: { totalImages: 9, imagesInuse: 5, imagesUnused: 4, totalImageSize: 0 }
			},
			'/projects/counts': { success: true, data: { updatesAvailable: 0 } },
			'/version': { data: { currentVersion: 'v3.0.1-cf.contract', updateAvailable: false } }
		}
	});
	await page.goto('/dashboard');
	await page.getByRole('button', { name: 'Table view', exact: true }).click();
	const table = page.locator('main [data-slot="table"]');
	await expect(table).toBeVisible();
	await expect(table.locator('thead th').first()).toHaveAttribute('data-pinned', 'true');
	const row = table.locator('tbody tr').filter({ hasText: resourceEnvironment.name });
	const name = row
		.locator('[data-resource-name-link]')
		.filter({ hasText: resourceEnvironment.name });
	await expect(name).toHaveAttribute('href', `/agents/${resourceEnvironment.id}`);
	await expect(name).toHaveAttribute('data-hit-area', 'cell');
	await expect(name).toHaveCSS('text-decoration-line', 'none');
	await name.hover();
	await expect(name).toHaveCSS('text-decoration-line', 'underline');
	await expect(row.getByText('4/7', { exact: true })).toBeVisible();
	const statusCell = row.getByText('Online', { exact: true }).locator('xpath=ancestor::td');
	await expect(statusCell).toHaveCSS('cursor', 'auto');
	const menu = row.getByRole('button', {
		name: `Actions for ${resourceEnvironment.name}`,
		exact: true
	});
	await expect(menu.locator('[data-slot="row-action-icon"]')).toBeVisible();
	await menu.click();
	await expect(page.getByRole('menuitem', { name: 'View Details', exact: true })).toBeVisible();
	await expect(page.getByRole('menuitem', { name: 'Prune System', exact: true })).toHaveCount(0);
	await page.getByRole('menuitem', { name: 'View Details', exact: true }).click();
	await expect(page).toHaveURL(`/agents/${resourceEnvironment.id}?tab=connection`);

	await page.goto('/dashboard');
	await expect(name).toBeVisible();
	const nameCell = name.locator('xpath=ancestor::td');
	const bounds = await nameCell.boundingBox();
	expect(bounds).not.toBeNull();
	await nameCell.click({ position: { x: bounds!.width - 4, y: bounds!.height / 2 } });
	await expect(page).toHaveURL(`/agents/${resourceEnvironment.id}?tab=connection`);
	expect(api.mutations).toEqual([]);
});
