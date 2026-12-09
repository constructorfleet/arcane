import { expect, test } from '@playwright/test';

import { installResourcePageAPI, resourcePage } from './fixtures/api.js';
import { stackInspect, stackSource } from './fixtures/swarm.js';

test.use({ baseURL: process.env.HIVEMIND_ACCEPTANCE_URL ?? 'http://127.0.0.1:4176' });

test('saved stack inputs distinguish shared edits from a local override', async ({ page }) => {
	let binding = { stack: 'observability', path: 'files/shared.conf', overridden: false };
	let value = 'original';
	const payload = () => ({
		success: true,
		data: [
			{
				key: 'settings',
				content: value,
				secret: false,
				bindings: [binding, { stack: 'second-stack', path: 'files/settings', overridden: false }]
			}
		]
	});
	await installResourcePageAPI(page, {
		responses: {
			'/swarm/stacks/observability': { success: true, data: stackInspect },
			'/swarm/stacks/observability/source': { success: true, data: stackSource },
			'/swarm/stacks/observability/services': resourcePage([]),
			'/swarm/stacks/observability/tasks': resourcePage([])
		}
	});
	await page.route('**/api/agents/manager-a/swarm/stack-inputs', async (route) => {
		if (route.request().method() === 'PUT') {
			const data = route.request().postDataJSON();
			expect(data).toEqual({ key: 'settings', content: 'shared update', secret: false });
			value = data.content;
		}
		await route.fulfill({ json: payload() });
	});
	await page.route(
		'**/api/agents/manager-a/swarm/stacks/observability/source/input?**',
		async (route) => {
			const data = route.request().postDataJSON();
			expect(data).toMatchObject({ key: 'settings', path: 'files/shared.conf' });
			if (data.override !== undefined) expect(data.override).toBe('local update');
			binding = { ...binding, overridden: data.override !== undefined };
			await route.fulfill({ json: { success: true, data: { message: 'Saved' } } });
		}
	);
	await page.goto('/swarm/stacks/observability?env=manager-a');
	await page.getByRole('tab', { name: 'Reusable values' }).click();
	await expect(
		page.getByText(/Share a config or secret value across saved bundles\./)
	).toBeVisible();
	await expect(
		page.getByText(/Deployment still uses the external Swarm object by name\./)
	).toBeVisible();
	await expect(page.getByText('second-stack', { exact: true })).toBeVisible();
	await page.getByLabel('Shared value').fill('shared update');
	await page.getByRole('button', { name: 'Save shared input' }).click();
	await expect(page.getByLabel('Shared value')).toHaveValue('shared update');
	await page.getByLabel('Backing file').fill('files/shared.conf');
	await page.getByLabel('Local override').fill('local update');
	await page.getByRole('button', { name: 'Save local override' }).click();
	await expect(page.getByText('Local override active', { exact: true })).toBeVisible();
	await page.getByRole('button', { name: 'Use shared value' }).click();
	await expect(page.getByText('Local override active', { exact: true })).toHaveCount(0);
});
