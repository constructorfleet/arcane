import { expect, test } from '@playwright/test';

import { installResourcePageAPI, resourcePage } from './fixtures/api.js';
import { containerSummary } from './fixtures/docker.js';

test.use({ baseURL: process.env.HIVEMIND_ACCEPTANCE_URL || 'http://127.0.0.1:4176' });

test('container action error separates the named subject from the failure reason', async ({
	page
}) => {
	await installResourcePageAPI(page, {
		responses: {
			'/containers': resourcePage([{ ...containerSummary, names: ['qa-web'], labels: {} }])
		}
	});
	await page.route('**/api/agents/manager-a/containers/container-1?action=restart', (route) =>
		route.fulfill({ status: 409, json: { detail: 'The Docker daemon is busy.' } })
	);
	await page.goto('/containers');
	await page.getByRole('button', { name: 'Actions for qa-web', exact: true }).click();
	await page.getByRole('menuitem', { name: 'Restart', exact: true }).click();
	const notification = page.locator('[data-sonner-toast][data-type="error"]');
	await expect(notification.locator('[data-title]')).toHaveText(
		'Failed to restart container “qa-web”'
	);
	await expect(notification.locator('[data-description]')).toHaveText('The Docker daemon is busy.');
});

test('a resource load failure shows the page subject and keeps the way back', async ({ page }) => {
	await installResourcePageAPI(page, { responses: { '/containers': resourcePage([]) } });
	await page.route('**/api/agents/manager-a/containers/container-1', (route) =>
		route.fulfill({ status: 409, json: { detail: 'Docker is rebuilding its container index.' } })
	);
	await page.goto('/containers/container-1?env=manager-a');
	await expect(
		page.getByRole('heading', { name: 'Failed to load container details', exact: true })
	).toBeVisible();
	await expect(
		page.getByText('Docker is rebuilding its container index.', { exact: true })
	).toBeVisible();
	await page.getByRole('button', { name: 'Back to Containers', exact: true }).click();
	await expect(page).toHaveURL(/\/containers$/);
});

test('repository listing failure names the repository and can be retried inline', async ({
	page
}) => {
	await installResourcePageAPI(page, {
		responses: {
			'/gitops/repositories/qa-source': {
				success: true,
				data: { id: 'qa-source', name: 'QA import repository', enabled: true, uses: ['import'] }
			},
			'/gitops/repositories/qa-source/branches': {
				success: true,
				data: { branches: [{ name: 'main', isDefault: true }] }
			}
		}
	});
	let recovered = false;
	await page.route('**/api/gitops/repositories/qa-source/files?**', (route) =>
		recovered
			? route.fulfill({ json: { success: true, data: { files: [], revision: 'a'.repeat(40) } } })
			: route.fulfill({ status: 409, json: { detail: 'The Git server refused the connection.' } })
	);
	await page.goto('/gitops/repositories/qa-source?browse=files');
	const alert = page
		.getByRole('alert')
		.filter({ hasText: 'The Git server refused the connection.' });
	await expect(
		alert.getByRole('heading', {
			name: 'Failed to load files from QA import repository',
			exact: true
		})
	).toBeVisible();
	recovered = true;
	await alert.getByRole('button', { name: 'Retry', exact: true }).click();
	await expect(alert).toHaveCount(0);
});
