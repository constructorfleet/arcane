import { expect, test } from '@playwright/test';

import { installResourcePageAPI, resourceEnvironment, resourcePage } from './fixtures/api.js';

test.use({ baseURL: process.env.HIVEMIND_ACCEPTANCE_URL || 'http://127.0.0.1:4176' });

const values = [
	['projectsDirectory', '/data/projects', 'text'],
	['projectsDirectories', '[{"path":"/opt/extra","enabled":true}]', 'json'],
	['templatesDirectory', '/data/templates', 'text'],
	['swarmStackSourcesDirectory', '/data/sources', 'text'],
	['swarmSopsAgeRecipients', '', 'text'],
	['diskUsagePath', '/data', 'text'],
	['followProjectSymlinks', 'true', 'boolean'],
	['maxImageUploadSize', '500', 'integer'],
	['gitSyncMaxFiles', '500', 'integer'],
	['gitSyncMaxTotalSizeMb', '50', 'integer'],
	['gitSyncMaxBinarySizeMb', '10', 'integer'],
	['unmanagedBackupRetentionDays', '7', 'integer']
];
const settings = {
	settings: values.map(([key, value, type]) => ({
		key,
		value,
		type,
		default: value,
		source: 'database',
		locked: false,
		scope: 'environment'
	})),
	runtime: {},
	readOnly: false
};
const responses = {
	'/settings': settings,
	'/settings/public': settings,
	'/settings/categories': [
		{
			id: 'limits',
			title: 'Limits',
			description: 'Configure limits',
			icon: 'settings',
			url: '/system/limits'
		}
	],
	'/projects/directories': { success: true, data: [] },
	'/backups/policies': { success: true, data: { policies: [], recoveryKeyStored: true } },
	'/backups/history': resourcePage([]),
	'/backups/s3/options': { success: true, data: [] },
	'/backups/volumes/config': { success: true, data: { policies: [] } }
};

test('the old Storage & Limits bookmark opens the managed storage settings and preserves its target', async ({
	page
}) => {
	await installResourcePageAPI(page, { responses });
	await page.goto('/settings/storage?env=manager-a');
	await expect(page).toHaveURL(/\/system\/managed-storage\/settings\?env=manager-a$/);
	await expect(page.getByRole('heading', { name: 'Managed storage settings' })).toBeVisible();
	await expect(page.locator('#projects-directory')).toHaveValue('/data/projects');
	await expect(page.locator('#templates-directory')).toHaveValue('/data/templates');
	await expect(page.locator('#swarm-stack-sources-directory')).toHaveValue('/data/sources');
	await expect(page.locator('#swarm-sops-age-recipients')).toBeVisible();
	await expect(
		page.locator(
			'#disk-usage-path, #max-upload-size, #unmanaged-backup-retention-days, #git-sync-max-files'
		)
	).toHaveCount(0);
});

for (const { path, title, field, input, key } of [
	{
		path: '/swarm/cluster/hosts',
		title: 'Host storage settings',
		field: '#disk-usage-path',
		input: '/mnt/data',
		key: 'diskUsagePath'
	},
	{
		path: '/system/limits',
		title: 'Limits',
		field: '#max-upload-size',
		input: '600',
		key: 'maxImageUploadSize'
	},
	{
		path: '/system/limits',
		title: 'Limits',
		field: '#git-sync-max-files',
		input: '550',
		key: 'gitSyncMaxFiles'
	},
	{
		path: '/system/backups/retention',
		title: 'Backup retention',
		field: '#unmanaged-backup-retention-days',
		input: '10',
		key: 'unmanagedBackupRetentionDays'
	},
	{
		path: '/system/managed-storage/settings',
		title: 'Managed storage settings',
		field: '#swarm-stack-sources-directory',
		input: '/data/shared',
		key: 'swarmStackSourcesDirectory'
	}
]) {
	test(`${title} saves ${key} as its changed setting to the selected target`, async ({ page }) => {
		await installResourcePageAPI(page, {
			responses,
			environments: [
				resourceEnvironment,
				{ ...resourceEnvironment, id: 'manager-b', name: 'Other QA node' }
			]
		});
		const writes: { path: string; body: unknown }[] = [];
		await page.route('**/api/agents/*/settings', async (route) => {
			if (route.request().method() === 'GET') return route.fallback();
			writes.push({
				path: new URL(route.request().url()).pathname,
				body: route.request().postDataJSON()
			});
			await route.fulfill({ json: settings });
		});
		await page.goto(path + '?env=manager-a');
		await expect(page.getByRole('heading', { name: title, exact: true })).toBeVisible();
		if (path === '/system/limits')
			await expect(page.getByText('Repository import limits', { exact: true })).toBeVisible();
		await page.locator(field).fill(input);
		await page.getByRole('button', { name: 'Save', exact: true }).click();
		await expect
			.poll(() => writes)
			.toEqual([{ path: '/api/agents/manager-a/settings', body: { [key]: input } }]);
	});
}

test('each split setting is reached through its owner page', async ({ page, isMobile }) => {
	await installResourcePageAPI(page, { responses });
	for (const [parent, name, target] of [
		['/system/managed-storage', 'Storage settings', '/system/managed-storage/settings'],
		['/swarm/cluster', 'Host storage settings', '/swarm/cluster/hosts'],
		['/system/backups', 'Backup retention', '/system/backups/retention'],
		['/system', 'Limits', '/system/limits']
	]) {
		await page.goto(parent);
		const main = page.locator('main');
		if (isMobile && (parent === '/system/managed-storage' || parent === '/swarm/cluster')) {
			await main.getByRole('button', { name: 'More actions', exact: true }).click();
			await page.getByRole('menuitem', { name, exact: true }).click();
		} else {
			const link = main.getByRole('link', { name, exact: parent !== '/system' }).first();
			await expect(link).toHaveAttribute('href', target);
			await link.click();
		}
		await expect(page).toHaveURL(new RegExp(target + '$'));
	}
});
