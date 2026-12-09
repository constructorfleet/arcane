import { expect, test } from '@playwright/test';

import type { User } from '../../frontend/src/lib/types/user.js';

import { installResourcePageAPI, resourcePage } from './fixtures/api.js';
import { containerInspect } from './fixtures/docker.js';
import { contractProject } from './fixtures/node-projects.js';
import { serviceInspect, stackSource } from './fixtures/swarm.js';

test.use({ baseURL: process.env.HIVEMIND_ACCEPTANCE_URL || 'http://127.0.0.1:4176' });

test('log playback preference is discoverable, enabled by default, and rolls back a failed save', async ({
	page
}) => {
	await installResourcePageAPI(page, { responses: {} });
	await page.route('**/api/auth/me/profile', (route) =>
		route.fulfill({
			status: 500,
			json: {
				title: 'Preference save failed',
				detail: 'Unable to save log playback preference',
				status: 500
			}
		})
	);
	await page.goto('/account?tab=preferences');
	await expect(page.locator('#account-icon-catalog')).toHaveCount(0);
	await expect(page.getByLabel('Icon Catalog', { exact: true })).toHaveCount(0);
	const autoplay = page.getByRole('switch', {
		name: 'Automatically start log playback',
		exact: true
	});
	await expect(autoplay).toBeVisible();
	await expect(autoplay).toBeChecked();
	const update = page.waitForRequest('**/api/auth/me/profile');
	await autoplay.click();
	expect((await update).postDataJSON()).toEqual({ preferences: { autoStartLogs: false } });
	await expect(
		page.getByText('Unable to save log playback preference', { exact: true })
	).toBeVisible();
	await expect(autoplay).toBeChecked();
});

test('account log playback opt-out is visible after loading persisted preferences', async ({
	page
}) => {
	await installResourcePageAPI(page, { responses: {}, preferences: { autoStartLogs: false } });
	await page.goto('/account?tab=preferences');
	await expect(
		page.getByRole('switch', { name: 'Automatically start log playback', exact: true })
	).not.toBeChecked();
});

test('account and log Display controls save the same preference across reloads', async ({
	page
}) => {
	// The CI runner can take most of the default test budget to load and hydrate four pages.
	test.setTimeout(60_000);
	const responses: Record<string, unknown> = {
		'/containers/container-1': { success: true, data: containerInspect }
	};
	await installResourcePageAPI(page, { responses });
	const bootstrapResponse = page.waitForResponse('**/api/auth/bootstrap');
	await page.goto('/account?tab=preferences');
	const bootstrap = (await (await bootstrapResponse).json()) as { data: { user: User } };
	const patches: unknown[] = [];
	await page.route('**/api/auth/me/profile', async (route) => {
		const patch = route.request().postDataJSON() as { preferences: { autoStartLogs: boolean } };
		patches.push(patch);
		bootstrap.data.user.preferences = { ...bootstrap.data.user.preferences, ...patch.preferences };
		responses['/auth/bootstrap'] = bootstrap;
		responses['/auth/user'] = { success: true, data: bootstrap.data.user };
		await route.fulfill({ json: { success: true, data: bootstrap.data.user } });
	});
	const autoplay = page.getByRole('switch', {
		name: 'Automatically start log playback',
		exact: true
	});
	await expect(autoplay).toBeChecked();
	await autoplay.click();
	await expect.poll(() => patches).toEqual([{ preferences: { autoStartLogs: false } }]);
	await page.reload();
	await expect(autoplay).not.toBeChecked();
	await page.goto('/containers/container-1?tab=logs&env=manager-a');
	await expect(page.getByRole('log')).toHaveAttribute('data-is-streaming', 'false');
	await page.getByRole('button', { name: 'Display', exact: true }).click();
	const displayAutoplay = page.getByRole('menuitemcheckbox', { name: /^Auto-start\b/ });
	await expect(displayAutoplay).not.toBeChecked();
	await displayAutoplay.click();
	await expect
		.poll(() => patches)
		.toEqual([{ preferences: { autoStartLogs: false } }, { preferences: { autoStartLogs: true } }]);
	await page.goto('/account?tab=preferences');
	await expect(autoplay).toBeChecked();
});

test('Compose editors default to YAML and honor the saved Form preference', async ({ page }) => {
	// Saving and reopening the editor requires several full page loads.
	test.setTimeout(60_000);
	const responses: Record<string, unknown> = {
		'/swarm/stacks/observability/source': { success: true, data: stackSource }
	};
	await installResourcePageAPI(page, { responses });
	const bootstrapResponse = page.waitForResponse('**/api/auth/bootstrap');
	const editorUrl = '/swarm/stacks/new?fromStack=observability&env=manager-a&service=prometheus';
	await page.goto(editorUrl);
	const bootstrap = (await (await bootstrapResponse).json()) as { data: { user: User } };
	const yaml = page.locator('.cm-content:visible');
	const form = page.getByRole('region', { name: 'Compose form' });
	await expect(yaml).toContainText('registry.example.test/observability/prometheus:3.0');
	await expect(form).toBeHidden();

	await page.route('**/api/auth/me/profile', async (route) => {
		const patch = route.request().postDataJSON();
		expect(patch).toEqual({ preferences: { defaultComposeEditorView: 'form' } });
		bootstrap.data.user.preferences = { ...bootstrap.data.user.preferences, ...patch.preferences };
		responses['/auth/bootstrap'] = bootstrap;
		responses['/auth/user'] = { success: true, data: bootstrap.data.user };
		await route.fulfill({ json: { success: true, data: bootstrap.data.user } });
	});
	await page.goto('/account?tab=preferences');
	const preference = page.getByRole('combobox', { name: 'Default Compose editor view' });
	await expect(preference).toContainText('Advanced YAML');
	await preference.click();
	const saved = page.waitForResponse('**/api/auth/me/profile');
	await page.getByRole('option', { name: 'Form', exact: true }).click();
	expect((await saved).ok()).toBe(true);
	await page.reload();
	await expect(preference).toContainText('Form');

	await page.goto(editorUrl);
	await expect(form.getByRole('textbox', { name: 'image', exact: true })).toHaveValue(
		'registry.example.test/observability/prometheus:3.0'
	);
	await page.getByRole('button', { name: 'Advanced YAML', exact: true }).click();
	await expect(yaml).toBeVisible();
	await page.reload();
	await expect(form).toBeVisible();
});

const logPages = [
	{
		name: 'container',
		path: '/containers/container-1?tab=logs&env=manager-a',
		stream: '/ws/containers/container-1/logs'
	},
	{
		name: 'service',
		path: '/swarm/services/service-1?tab=logs&env=manager-a',
		stream: '/ws/swarm/services/service-1/logs'
	},
	{
		name: 'project',
		path: '/projects/project-contract?tab=logs&env=manager-a',
		stream: '/ws/projects/project-contract/logs'
	}
];

for (const resource of logPages) {
	for (const enabled of [true, false]) {
		test(`${resource.name} logs ${enabled ? 'autoplay by default' : 'honor the account opt-out'}`, async ({
			page
		}) => {
			const data = (data: unknown) => ({ success: true, data });
			const api = await installResourcePageAPI(page, {
				preferences: enabled ? {} : { autoStartLogs: false },
				responses: {
					'/containers/container-1': data(containerInspect),
					'/swarm/services/service-1': data(serviceInspect),
					'/swarm/stacks/observability/source': data(stackSource),
					'/swarm/services/service-1/tasks': resourcePage([]),
					'/swarm/services': resourcePage([]),
					'/swarm/nodes': resourcePage([]),
					'/networks': resourcePage([]),
					// Layout navigation can preload the Projects list while the log controls are in use.
					'/projects': resourcePage([contractProject]),
					'/projects/counts': data({
						runningProjects: 1,
						stoppedProjects: 0,
						totalProjects: 1,
						archivedProjects: 0
					}),
					'/projects/project-contract': data(contractProject),
					'/projects/project-contract/compose': data(contractProject),
					'/projects/project-contract/runtime': data(contractProject),
					'/projects/project-contract/updates': data(contractProject),
					'/projects/project-contract/workspace': data({
						files: [],
						fileTreeRevision: 'fixture',
						fileTreeTruncated: false
					}),
					'/projects/tags': data({ tags: [], categories: [] })
				}
			});
			let streams = 0;
			await page.routeWebSocket(`**${resource.stream}**`, (socket) => {
				streams++;
				socket.onMessage(() => undefined);
			});
			await page.goto(resource.path);
			const viewer = page.getByRole('log');
			const logPanel = viewer.locator('..').locator('..');
			await expect(viewer).toBeVisible({ timeout: 15000 });
			if (enabled) {
				await expect.poll(() => streams).toBe(1);
				await expect(viewer).toHaveAttribute('data-is-streaming', 'true');
				await logPanel.getByRole('button', { name: 'Stop', exact: true }).click();
				await expect(viewer).toHaveAttribute('data-is-streaming', 'false');
				await page.getByRole('button', { name: 'Display', exact: true }).click();
				await page.getByRole('menuitemcheckbox', { name: /^Timestamps\b/ }).click();
				await page.keyboard.press('Escape');
				await expect(viewer).toHaveAttribute('data-is-streaming', 'false');
				expect(
					streams,
					'Manual Stop must survive display changes without restarting playback'
				).toBe(1);
			} else {
				await expect(viewer).toHaveAttribute('data-is-streaming', 'false');
				await page.getByRole('button', { name: 'Display', exact: true }).click();
				await expect(
					page.getByRole('menuitemcheckbox', { name: /^Auto-start\b/ })
				).not.toBeChecked();
				expect(streams).toBe(0);
				await page.keyboard.press('Escape');
				await logPanel.getByRole('button', { name: 'Start', exact: true }).click();
				await expect.poll(() => streams).toBe(1);
			}
			expect(api.unknownGET).toEqual([]);
			expect(api.mutations).toEqual([]);
		});
	}
}
