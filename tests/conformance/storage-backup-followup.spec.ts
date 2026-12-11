import { expect, test } from '@playwright/test';

import { installResourcePageAPI, resourceEnvironment, resourcePage } from './fixtures/api.js';
import { volume } from './fixtures/docker.js';
import { contractProject } from './fixtures/node-projects.js';
import { stackSource, stackSummary } from './fixtures/swarm.js';

test.use({ baseURL: process.env.HIVEMIND_ACCEPTANCE_URL || 'http://127.0.0.1:4176' });

const source = {
	id: 'source',
	name: 'Import repo',
	url: 'https://git.example.test/source.git',
	enabled: true,
	authType: 'none',
	uses: ['import']
};
const target = { ...source, id: 'destination', name: 'Backup repo', uses: ['backup'] };
const store = { ...source, id: 'storage', name: 'Managed storage repo', uses: ['storage'] };
const policy = {
	id: 'nightly',
	enabled: true,
	schedule: '0 3 * * *',
	retentionCount: 7,
	localEnabled: true,
	s3Enabled: false
};
const job = {
	id: 'backup-1',
	name: 'Fixture resource backup',
	mode: 'backup',
	enabled: true,
	repositoryId: target.id,
	repository: target,
	branch: 'main',
	backupDirectory: 'fixture-backups'
};

test('a declared repository use is saved and displayed before it is referenced', async ({
	page
}) => {
	await installResourcePageAPI(page, { responses: {} });
	let repositories = [source, target, store];
	await page.route('**/api/gitops/repositories?**', (route) =>
		route.fulfill({ json: resourcePage(repositories) })
	);
	await page.route('**/api/gitops/repositories', async (route) => {
		const fields = route.request().postDataJSON();
		expect(fields.uses).toEqual(['import']);
		const added = { ...source, ...fields, id: 'new-source' };
		repositories = [...repositories, added];
		await route.fulfill({ json: { success: true, data: added } });
	});
	await page.goto('/gitops/repositories');
	await page.getByRole('button', { name: 'Add Repository', exact: true }).click();
	await expect(page).toHaveURL(/\/gitops\/repositories\/new/);
	const config = page.getByRole('main');
	await config.getByRole('textbox', { name: 'Repository Name' }).fill('New source');
	await config
		.getByRole('textbox', { name: 'Repository URL' })
		.fill('https://git.example.test/new.git');
	await config.getByText('Import source', { exact: true }).click();
	await config
		.locator('[data-slot="resource-header-row"]')
		.filter({ has: page.getByRole('heading', { name: 'Add Git Repository', exact: true }) })
		.getByRole('button', { name: 'Add Repository', exact: true })
		.click();
	await expect(page).toHaveURL(/\/gitops\/repositories$/);
	await page.reload();
	await expect(
		page.getByRole('button', { name: 'Actions for New source', exact: true })
	).toBeVisible();
	await expect(page.getByText('Import source', { exact: true })).toHaveCount(2);
	await expect(page.getByText('Backup destination', { exact: true })).toBeVisible();
});

test('old service import links return to Services without offering standalone creation', async ({
	page
}) => {
	const api = await installResourcePageAPI(page, {
		responses: { '/swarm/services': resourcePage([]) }
	});
	await page.goto('/gitops/repositories/import?kind=service&repository=source&env=manager-a');
	await expect(page).toHaveURL(/\/swarm\/services\?env=manager-a/);
	await expect(page.getByRole('button', { name: 'New Service', exact: true })).toHaveCount(0);
	expect(
		api.requests.filter(({ path }) => path.startsWith('/gitops/repositories/source'))
	).toHaveLength(0);
});

for (const kind of ['stack', 'compose'] as const) {
	test(`${kind} create menu discovers named resources from the repository automatically`, async ({
		page
	}) => {
		// This flow covers two routes, branch recovery, selection, review, and save.
		if (process.env.CI) test.slow();
		const api = await installResourcePageAPI(page, {
			responses: {
				'/gitops/repositories': resourcePage([source, target, store]),
				'/swarm/stacks': resourcePage([]),
				'/swarm/services': resourcePage([]),
				'/gitops/repositories/source/branches': {
					success: true,
					data: {
						branches: [
							{ name: 'main', isDefault: true },
							{ name: 'alternate', isDefault: false }
						]
					}
				},
				'/gitops/repositories/source/files': {
					success: true,
					data: {
						revision: 'a'.repeat(40),
						files: [
							{ name: 'compose.yml', path: 'demo/compose.yml', type: 'file' },
							{ name: 'compose.yml', path: 'other/compose.yml', type: 'file' },
							{ name: 'compose.yml', path: 'stacks/stack-only/compose.yml', type: 'file' },
							{
								name: 'compose.yml',
								path: 'services/service-only/compose.yml',
								type: 'file',
								composeServiceCount: 1
							},
							{ name: 'compose.yml', path: 'projects/project-only/compose.yml', type: 'file' },
							{
								name: 'compose.yml',
								path: 'multi/compose.yml',
								type: 'file',
								composeServiceCount: 2
							},
							{ name: 'compose.yml', path: 'compose.yml', type: 'file', composeServiceCount: 1 }
						]
					}
				},
				'/projects': resourcePage([contractProject]),
				'/projects/tags': { success: true, data: [] },
				'/projects/counts': {
					success: true,
					data: { runningProjects: 0, stoppedProjects: 0, totalProjects: 1, archivedProjects: 0 }
				},
				[`/projects/${contractProject.id}`]: { success: true, data: contractProject },
				'/swarm/stacks/demo': {
					success: true,
					data: { ...stackSummary, name: 'demo', savedOnly: true }
				},
				'/swarm/stacks/demo/source': { success: true, data: { ...stackSource, name: 'demo' } }
			}
		});
		let requestedKind: string | null = null;
		let alternateRequests = 0;
		await page.route('**/api/gitops/repositories/source/files?**', async (route) => {
			const params = new URL(route.request().url()).searchParams;
			requestedKind = params.get('importKind');
			if (params.get('branch') !== 'alternate') return route.fallback();
			alternateRequests++;
			if (alternateRequests === 1) {
				return route.fulfill({ status: 502, json: { message: 'Unable to read the branch' } });
			}
			return route.fulfill({
				json: { success: true, data: { revision: 'c'.repeat(40), files: [] } }
			});
		});
		const reviews: unknown[] = [];
		const saves: unknown[] = [];
		const reviewRevision = 'b'.repeat(64);
		await page.route('**/api/agents/*/gitops/*-source/review', async (route) => {
			expect(route.request().method()).toBe('POST');
			reviews.push(route.request().postDataJSON());
			await route.fulfill({
				json: {
					success: true,
					data: {
						revision: reviewRevision,
						match: 'new',
						observed: false,
						differences: [],
						outstanding: []
					}
				}
			});
		});
		await page.route('**/api/agents/*/gitops/*-source', async (route) => {
			expect(route.request().method()).toBe('POST');
			saves.push(route.request().postDataJSON());
			await route.fulfill({
				json: { success: true, data: { ...stackSource, id: contractProject.id, name: 'demo' } }
			});
		});
		const list = kind === 'compose' ? '/projects' : `/swarm/${kind}s?env=manager-a`;
		const resource = { stack: 'Stack', compose: 'Project' }[kind];
		const create = `New ${resource}`;
		const importLabel = 'Import from Repository';
		const scratch = kind === 'compose' ? '/projects/new' : '/swarm/stacks/new';
		await page.goto(list);
		await page.getByRole('button', { name: create, exact: true }).click();
		await page.getByRole('menuitem', { name: 'Create from Scratch', exact: true }).click();
		await expect(page).toHaveURL(new RegExp(scratch));
		await page.getByRole('button', { name: `My New ${resource}`, exact: true }).click();
		await expect(page.getByPlaceholder(`My New ${resource}`)).toBeVisible();
		await expect(
			page.getByRole('link', { name: 'Import Compose from Git', exact: true })
		).toHaveCount(0);
		await page.goto(list);
		await page.getByRole('button', { name: create, exact: true }).click();
		await page.getByRole('menuitem', { name: importLabel, exact: true }).click();
		await expect(page).toHaveURL(/\/gitops\/repositories\/import/);
		await expect(page.getByRole('dialog')).toHaveCount(0);
		await page.getByRole('combobox', { name: 'Git Repository' }).click();
		await expect(page.getByRole('option', { name: 'Backup repo' })).toHaveCount(0);
		await expect(page.getByRole('option', { name: 'Managed storage repo' })).toHaveCount(0);
		await page.getByRole('option', { name: 'Import repo' }).click();
		await expect(
			page.getByRole('heading', {
				name: `Import ${{ stack: 'stacks', compose: 'projects' }[kind]}`,
				exact: true
			})
		).toBeVisible();
		const identities = { stack: 'stack-only', service: 'service-only', compose: 'project-only' };
		for (const candidate of Object.keys(identities) as (keyof typeof identities)[]) {
			await expect(
				page.getByRole('button', { name: `Actions for ${identities[candidate]}`, exact: true })
			).toHaveCount(candidate === kind ? 1 : 0);
		}
		await expect(page.getByRole('button', { name: 'Actions for multi', exact: true })).toHaveCount(
			1
		);
		await expect(
			page.getByRole('button', { name: 'Actions for Import repo', exact: true })
		).toHaveCount(kind === 'stack' ? 0 : 1);
		await expect(page.getByText('other/compose.yml', { exact: true })).toBeVisible();
		expect(requestedKind).toBe(kind === 'compose' ? 'project' : kind);
		if (kind === 'stack') {
			await page.getByRole('combobox', { name: 'Branch', exact: true }).click();
			await page.getByRole('option', { name: 'alternate', exact: true }).click();
			await expect(page.getByRole('alert')).toContainText('Unable to read the branch');
			await expect(page.getByRole('button', { name: 'Actions for demo', exact: true })).toHaveCount(
				0
			);
			await page.getByRole('button', { name: 'Retry', exact: true }).click();
			await expect(
				page.getByText('No stacks found on this branch.', { exact: true })
			).toBeVisible();
			await page.getByRole('combobox', { name: 'Branch', exact: true }).click();
			await page.getByRole('option', { name: 'main', exact: true }).click();
			await expect(page.getByText('demo/compose.yml', { exact: true })).toBeVisible();
		}

		const row = page.getByRole('row').filter({ hasText: 'demo/compose.yml' });
		const name = kind === 'stack' ? 'Stack name' : 'Project name';
		await expect(row.getByRole('textbox', { name, exact: true })).toHaveValue('demo');
		const importButton = page.getByRole('button', {
			name: kind === 'compose' ? 'Review projects' : 'Review stacks',
			exact: true
		});
		const selectAll = page.getByRole('checkbox', { name: 'Select all', exact: true });
		await expect(importButton).toBeDisabled();
		await selectAll.check();
		await expect(selectAll).toBeChecked();
		await selectAll.uncheck();
		await expect(importButton).toBeDisabled();
		await row.getByRole('checkbox', { name: 'Select row' }).check();
		await page
			.getByRole('row')
			.filter({ hasText: 'other/compose.yml' })
			.getByRole('checkbox', { name: 'Select row' })
			.check();
		await importButton.click();
		await expect(
			page.getByRole('tab', { name: kind === 'compose' ? 'Review projects' : 'Review stacks' })
		).toHaveAttribute('aria-selected', 'true');
		expect(saves).toHaveLength(0);
		const nameField = kind === 'compose' ? 'projectName' : 'stackName';
		expect(reviews).toEqual([
			expect.objectContaining({
				repositoryId: 'source',
				branch: 'main',
				composePath: 'demo/compose.yml',
				revision: 'a'.repeat(40),
				[nameField]: 'demo'
			}),
			expect.objectContaining({ [nameField]: 'other', composePath: 'other/compose.yml' })
		]);
		await page
			.getByRole('button', {
				name: kind === 'compose' ? 'Save projects' : 'Save stacks',
				exact: true
			})
			.click();
		await row.getByRole('link', { name: /Imported.*demo/ }).click();
		await expect(page).toHaveURL(
			kind === 'compose' ? /\/projects\/project-contract/ : /\/swarm\/stacks\/demo/
		);
		expect(saves).toEqual([
			expect.objectContaining({
				repositoryId: 'source',
				branch: 'main',
				composePath: 'demo/compose.yml',
				revision: 'a'.repeat(40),
				reviewRevision,
				...(kind === 'compose' ? { projectName: 'demo' } : { stackName: 'demo' })
			}),
			expect.objectContaining({ composePath: 'other/compose.yml' })
		]);
		expect(api.mutations).toEqual([]);
	});
}

test('managed storage opens a bundle directory and an individual file without navigating to its workload', async ({
	page
}) => {
	await installResourcePageAPI(page, {
		responses: {
			'/swarm/managed-storage': {
				success: true,
				data: {
					backend: 'filesystem',
					directory: '/data',
					stackDirectory: '/data/stacks',
					serviceDirectory: '/data/services',
					stacks: ['demo'],
					services: []
				}
			},
			'/swarm/stacks/demo/source': {
				success: true,
				data: {
					...stackSource,
					name: 'demo',
					files: [{ relativePath: 'files/settings.txt', content: 'c2V0dGluZ3M=' }]
				}
			},
			'/projects': resourcePage([]),
			'/projects/directories': { success: true, data: [] }
		}
	});
	await page.goto('/system/managed-storage?env=manager-a');
	await page.getByRole('button', { name: 'Actions for Stacks', exact: true }).click();
	await page.getByRole('menuitem', { name: 'Browse', exact: true }).click();
	await page.getByText('demo', { exact: true }).click();
	await expect(page).toHaveURL(/\/system\/managed-storage/);
	await page.getByRole('button', { name: 'Expand files', exact: true }).click();
	await expect(page.getByText('settings.txt', { exact: true })).toBeVisible();
	await expect(page.getByText('compose.yaml', { exact: true })).toBeVisible();
	await expect(page.locator('[data-path="files/settings.txt"]')).toBeVisible();
	await page.getByText('settings.txt', { exact: true }).click();
	await expect(page).toHaveURL(/\/system\/managed-storage\?.*file=files%2Fsettings.txt/);
	await expect(page.locator('.cm-content:visible')).toContainText('settings');
});

test('managed storage browses the cluster bundle through one of its agents', async ({ page }) => {
	const inventory = {
		backend: 'filesystem',
		directory: '/data',
		stackDirectory: '/data/stacks',
		serviceDirectory: '/data/services',
		services: []
	};
	const otherManager = { ...resourceEnvironment, id: 'manager-b', name: 'Second manager' };
	const swarmStatus = { enabled: true, clusterId: 'shared-swarm', controlAvailable: true };
	const api = await installResourcePageAPI(page, {
		environments: [resourceEnvironment, otherManager],
		responses: {
			'/swarm/status': {
				success: true,
				data: swarmStatus,
				environments: [resourceEnvironment, otherManager].map((environment) => ({
					environment,
					data: swarmStatus
				}))
			},
			'/agents/manager-a/swarm/managed-storage': {
				success: true,
				data: { ...inventory, stacks: ['homepage'] }
			},
			'/agents/manager-b/swarm/managed-storage': {
				success: true,
				data: { ...inventory, stacks: ['homepage'] }
			},
			'/agents/manager-a/swarm/stacks/homepage/source': {
				success: true,
				data: {
					...stackSource,
					name: 'homepage',
					files: [{ relativePath: 'files/config.yml', content: 'Y29uZmln' }]
				}
			},
			'/projects': resourcePage([]),
			'/projects/directories': { success: true, data: [] }
		}
	});
	await page.goto('/system/managed-storage');
	const actions = page.getByRole('button', { name: 'Actions for Stacks', exact: true });
	await expect(actions).toHaveCount(1);
	await actions.click();
	await page.getByRole('menuitem', { name: 'Browse', exact: true }).click();
	await page.getByText('homepage', { exact: true }).click();
	await page.getByRole('button', { name: 'Expand files', exact: true }).click();
	await page.getByText('config.yml', { exact: true }).click();
	await expect(page.locator('.cm-content:visible')).toContainText('config');
	expect(
		api.requests.some(
			({ scope, path }) => scope === 'manager-a' && path.endsWith('/homepage/source')
		)
	).toBe(true);
	expect(
		api.requests.some(
			({ scope, path }) => scope === 'manager-b' && path.endsWith('/managed-storage')
		)
	).toBe(false);
});

for (const populated of [false, true]) {
	test(`all three backup tabs share the ${populated ? 'populated' : 'empty'} schedule layout`, async ({
		page,
		isMobile
	}) => {
		await installResourcePageAPI(page, {
			responses: {
				'/backups/history': resourcePage([]),
				'/backups/s3/options': { success: true, data: [] },
				'/backups/policies': {
					success: true,
					data: { policies: populated ? [policy] : [], recoveryKeyStored: true }
				},
				'/backups/volumes/config': {
					success: true,
					data: {
						policies: populated ? [{ ...policy, selectionMode: 'all', volumeNames: [] }] : []
					}
				},
				'/gitops/syncs': resourcePage(populated ? [job] : [])
			}
		});
		for (const source of ['system', 'volume', 'resources']) {
			await page.goto('/system/backups?source=' + source);
			const section = page.getByRole('region', { name: 'Backup schedules', exact: true });
			await expect(section).toBeVisible();
			if (!isMobile) {
				for (const column of ['Scope', 'Backup destination', 'Schedule', 'Last run', 'Status']) {
					await expect(
						section.getByRole('columnheader', { name: column, exact: true })
					).toBeVisible();
				}
			}
			if (populated) {
				const scopeName = {
					system: 'System',
					volume: 'Volumes',
					resources: 'Fixture resource backup'
				}[source]!;
				const schedule = source === 'resources' ? 'Manual' : policy.schedule;
				await expect(section.getByText(scopeName, { exact: true })).toBeVisible();
				await expect(section.getByText(schedule, { exact: true })).toBeVisible();
				await section
					.getByRole('button', { name: /^Actions for / })
					.first()
					.click();
				for (const action of ['Configure schedule', 'Run now']) {
					await expect(page.getByRole('menuitem', { name: action, exact: true })).toBeEnabled();
				}
				await page.keyboard.press('Escape');
			} else {
				await expect(section.getByText('No backup schedules configured yet.')).toBeVisible();
				await expect(section.getByRole('button', { name: /^Actions for / })).toHaveCount(0);
			}
			await expect(
				page.getByRole('heading', { name: 'Backup history', exact: true })
			).toBeVisible();
		}
	});
}

test('resource backup destination browses read-only files scoped to the selected backup', async ({
	page
}) => {
	const api = await installResourcePageAPI(page, {
		responses: {
			'/gitops/syncs': resourcePage([job]),
			'/gitops/syncs/backup-1': { success: true, data: job },
			'/gitops/syncs/backup-1/files': {
				success: true,
				data: {
					path: 'fixture-backups',
					files: [
						{ name: 'compose.yml', path: 'fixture-backups/compose.yml', type: 'file' },
						{ name: 'configs', path: 'fixture-backups/configs', type: 'directory' }
					]
				}
			}
		}
	});
	await page.route('**/api/agents/*/gitops/syncs/backup-1/files?**', (route) => {
		const target = new URL(route.request().url()).searchParams.get('path');
		if (target !== 'fixture-backups/configs') return route.fallback();
		return route.fulfill({
			json: {
				success: true,
				data: {
					path: target,
					files: [{ name: 'settings.conf', path: target + '/settings.conf', type: 'file' }]
				}
			}
		});
	});
	await page.goto('/system/backups?source=resources&env=manager-a');
	await page.getByRole('button', { name: 'Browse Backup Files', exact: true }).click();
	await expect(page).toHaveURL(/browse=backup-1/);
	await expect(
		page.getByRole('heading', { name: 'Browse Backup Files', exact: true })
	).toBeVisible();
	await expect(page.getByRole('dialog')).toHaveCount(0);
	await expect(page.getByText('compose.yml', { exact: true })).toBeVisible();
	await expect(page.getByRole('button', { name: /restore/i })).toHaveCount(0);
	const disclosure = page.getByRole('button', { name: 'Expand configs', exact: true });
	await disclosure.click();
	await expect(page.getByText('settings.conf', { exact: true })).toBeVisible();
	await expect(page.getByText('compose.yml', { exact: true })).toBeVisible();
	await expect(page).not.toHaveURL(/backupFolder=/);
	await page.getByRole('button', { name: 'Collapse configs', exact: true }).click();
	await expect(page.getByText('settings.conf', { exact: true })).toHaveCount(0);
	await page.getByText('configs', { exact: true }).click();
	await expect(page).toHaveURL(/backupFolder=configs/);
	await expect(page.getByText('settings.conf', { exact: true })).toBeVisible();
	await page.reload();
	await expect(page.getByText('settings.conf', { exact: true })).toBeVisible();
	await page.getByRole('link', { name: 'Back to Backups', exact: true }).click();
	await expect(page.getByRole('region', { name: 'Backup schedules' })).toBeVisible();
	expect(api.requests).toContainEqual(
		expect.objectContaining({
			path: '/gitops/syncs/backup-1/files',
			scope: 'manager-a',
			search: expect.objectContaining({ path: 'fixture-backups' })
		})
	);
	expect(api.mutations).toEqual([]);
});

for (const source of ['system', 'volume'] as const) {
	test(`${source} backup history previews an archived file in the read-only editor`, async ({
		page
	}) => {
		const resourceName = source === 'system' ? 'HiveMind' : 'Fixture volume';
		const files = resourcePage([
			{ name: 'fixture.conf', path: 'fixture.conf', isDirectory: false }
		]);
		await installResourcePageAPI(page, {
			responses: {
				'/backups/s3/options': { success: true, data: [] },
				'/backups/history': resourcePage([
					{
						id: 'fixture-backup',
						resourceName,
						resourceType: source,
						status: 'succeeded',
						destination: 'local',
						createdAt: '2026-12-01T00:00:00Z',
						size: 1200
					}
				]),
				'/backups/policies': { success: true, data: { policies: [], recoveryKeyStored: true } },
				'/backups/volumes/config': { success: true, data: { policies: [] } },
				'/volumes/backups/fixture-backup/files/browse': files
			}
		});
		await page.route('**/api/agents/*/backups/fixture-backup/files/browse?**', (route) =>
			route.fulfill({ json: files })
		);
		await page.route('**/api/agents/*/**/fixture-backup/files/preview?**', async (route) => {
			expect(route.request().method()).toBe(source === 'system' ? 'POST' : 'GET');
			expect(new URL(route.request().url()).searchParams.get('path')).toBe('fixture.conf');
			await route.fulfill({ json: { success: true, data: { content: 'archived_setting=true' } } });
		});
		await page.goto('/system/backups?source=' + source);
		await page.getByRole('button', { name: new RegExp('^Actions for ' + resourceName) }).click();
		await page.getByRole('menuitem', { name: 'Browse Backup Files', exact: true }).click();
		await expect(page).toHaveURL(/browse=fixture-backup/);
		await expect(
			page.getByRole('heading', { name: 'Browse Backup Files', exact: true })
		).toBeVisible();
		await expect(page.getByRole('dialog')).toHaveCount(0);
		await page.getByRole('button', { name: 'fixture.conf', exact: true }).click();
		await expect(page).toHaveURL(/backupFile=fixture.conf/);
		const editor = page.locator('.cm-content:visible');
		await expect(editor).toContainText('archived_setting=true');
		await expect(editor).not.toBeEditable();
		await expect(page.getByRole('button', { name: 'Form', exact: true })).toHaveCount(0);
		await page.goBack();
		await expect(editor).toHaveCount(0);
		await page.goBack();
		await expect(page.getByRole('heading', { name: 'Backup history', exact: true })).toBeVisible();
	});
}

for (const source of ['system', 'volume', 'resources']) {
	test(`${source} uses the shared backup actions and searchable history`, async ({ page }) => {
		await installResourcePageAPI(page, {
			responses: {
				'/backups/history': resourcePage([]),
				'/backups/s3/options': { success: true, data: [] },
				'/backups/policies': { success: true, data: { policies: [], recoveryKeyStored: true } },
				'/backups/volumes/config': { success: true, data: { policies: [] } },
				'/gitops/syncs': resourcePage([{ ...job, lastBackupAt: '2026-12-01T00:00:00Z' }]),
				'/gitops/syncs/backup-1/backup/history': {
					success: true,
					data: {
						entries: [
							{ commit: 'abc', date: '2026-12-01T00:00:00Z', message: 'Nightly export' },
							{ commit: 'def', date: '2026-12-02T00:00:00Z', message: 'Manual export' }
						]
					}
				}
			}
		});
		await page.goto('/system/backups?source=' + source);
		const history = page
			.locator('section')
			.filter({ has: page.getByRole('heading', { name: 'Backup history', exact: true }) })
			.last();
		const search = history.getByPlaceholder('Search…');
		await expect(search).toBeVisible();
		if (source === 'resources') {
			await expect(history.getByText('Nightly export')).toBeVisible();
			await search.fill('Nightly');
			await expect(history.getByText('Manual export')).toHaveCount(0);
			await expect(history.getByText('Nightly export')).toBeVisible();
		}
		await expect(page.getByRole('button', { name: 'Back up to Git', exact: true })).toHaveCount(0);
		await expect(page.getByRole('button', { name: 'Git Repositories', exact: true })).toHaveCount(
			0
		);
		await page.getByRole('button', { name: 'Create', exact: true }).first().click();
		await page.getByRole('menuitem', { name: 'Create backup', exact: true }).click();
		await expect(page.getByRole('dialog', { name: /^create backup$/i })).toBeVisible();
		await page.keyboard.press('Escape');
		await page.getByRole('button', { name: 'Create', exact: true }).first().click();
		await page.getByRole('menuitem', { name: 'Create schedule', exact: true }).click();
		await expect(page.getByRole('dialog', { name: 'Create schedule', exact: true })).toBeVisible();
	});
}

for (const workload of [
	{ label: 'Stack', target: 'swarm_stack', name: 'saved-stack', directory: 'stacks/saved-stack' },
	{
		label: 'Standalone service',
		target: 'swarm_service',
		name: 'saved-service',
		directory: 'services/saved-service'
	}
]) {
	test(`creates a scheduled Git backup for a saved ${workload.label}`, async ({ page }) => {
		await installResourcePageAPI(page, {
			responses: {
				'/gitops/repositories': resourcePage([source, target, store]),
				'/gitops/repositories/destination/branches': {
					success: true,
					data: { branches: [{ name: 'main', isDefault: true }] }
				},
				'/gitops/syncs': resourcePage([]),
				'/swarm/managed-storage': {
					success: true,
					data: { stacks: ['saved-stack'], services: ['saved-service'] }
				}
			}
		});
		let submitted: unknown;
		await page.route('**/api/agents/*/gitops/syncs', async (route) => {
			if (route.request().method() !== 'POST') return route.fallback();
			submitted = route.request().postDataJSON();
			await route.fulfill({ json: { success: true, data: job } });
		});
		await page.goto('/system/backups?source=resources');
		await page.getByRole('button', { name: 'Create', exact: true }).click();
		await page.getByRole('menuitem', { name: 'Create schedule', exact: true }).click();
		const dialog = page.getByRole('dialog', { name: 'Create schedule', exact: true });
		await dialog.getByRole('combobox', { name: 'Workload type' }).click();
		await page.getByRole('option', { name: workload.label, exact: true }).click();
		await dialog.getByRole('combobox', { name: 'Backup source' }).click();
		await page.getByRole('option', { name: workload.name, exact: true }).click();
		await dialog.getByRole('combobox', { name: 'Git Repository', exact: true }).click();
		await expect(page.getByRole('option', { name: 'Import repo', exact: true })).toHaveCount(0);
		await page.getByRole('option', { name: 'Backup repo', exact: true }).click();
		await dialog.getByRole('button', { name: 'Save', exact: true }).click();
		await expect
			.poll(() => submitted)
			.toMatchObject({
				mode: 'backup',
				projectName: workload.name,
				targetType: workload.target,
				repositoryId: target.id,
				backupDirectory: workload.directory,
				runOnCreate: false,
				autoSync: true
			});
		await expect(dialog).not.toBeVisible();
	});
}

test('resource backup history browses and restores the selected revision without deploying', async ({
	page
}) => {
	const commit = 'a'.repeat(40);
	const api = await installResourcePageAPI(page, {
		responses: {
			'/gitops/syncs': resourcePage([{ ...job, lastBackupAt: '2026-12-01T00:00:00Z' }]),
			'/gitops/syncs/backup-1': { success: true, data: { ...job, targetType: 'swarm_stack' } },
			'/swarm/stacks/restored': {
				success: true,
				data: { ...stackSummary, name: 'restored', savedOnly: true }
			},
			'/swarm/stacks/restored/source': {
				success: true,
				data: { ...stackSource, name: 'restored' }
			},
			'/gitops/syncs/backup-1/backup/history': {
				success: true,
				data: { entries: [{ commit, date: '2026-12-01T00:00:00Z', message: 'Nightly export' }] }
			},
			'/gitops/syncs/backup-1/files': {
				success: true,
				data: { path: 'fixture-backups', files: [{ name: 'older.yml', type: 'file' }] }
			}
		}
	});
	await page.route(`**/api/agents/*/gitops/syncs/backup-1/backup/history/${commit}`, (route) =>
		route.fulfill({
			json: {
				success: true,
				data: { diffs: [{ path: 'older.yml', patch: '-previous\n+retained\n' }] }
			}
		})
	);
	await page.goto('/system/backups?source=resources');
	const history = page.getByRole('region', { name: 'Backup history', exact: true });
	await history.getByRole('button', { name: /Actions for Fixture resource backup/ }).click();
	await expect(page.getByRole('menuitem', { name: 'View Changes', exact: true })).toBeVisible();
	await page.getByRole('menuitem', { name: 'View Changes', exact: true }).click();
	const diff = page.locator('.cm-content:visible');
	await expect(diff).toContainText('+retained');
	await expect(diff).not.toBeEditable();
	await expect(page.getByRole('dialog')).toHaveCount(0);
	await page.goBack();
	await history.getByRole('button', { name: /Actions for Fixture resource backup/ }).click();
	await page.getByRole('menuitem', { name: 'Browse Backup Files', exact: true }).click();
	await expect(page).toHaveURL(new RegExp('revision=' + commit));
	await expect(page.getByText('older.yml', { exact: true })).toBeVisible();
	expect(api.requests).toContainEqual(
		expect.objectContaining({
			path: '/gitops/syncs/backup-1/files',
			search: expect.objectContaining({ revision: commit, path: 'fixture-backups' })
		})
	);
	let restored: unknown;
	await page.route('**/api/agents/*/gitops/syncs/backup-1/backup/restore', async (route) => {
		expect(route.request().method()).toBe('POST');
		restored = route.request().postDataJSON();
		await route.fulfill({ json: { success: true, data: { name: 'restored', kind: 'stack' } } });
	});
	await page.route('**/api/agents/*/gitops/syncs/backup-1/file?**', (route) => {
		const query = new URL(route.request().url()).searchParams;
		expect(query.get('path')).toBe('older.yml');
		expect(query.get('revision')).toBe(commit);
		return route.fulfill({ json: { success: true, data: { content: 'retained: old revision' } } });
	});
	await expect(page.locator('[data-path="older.yml"]')).toBeVisible();
	await page.getByText('older.yml', { exact: true }).click();
	const code = page.locator('.cm-content:visible');
	await expect(code).toContainText('retained: old revision');
	await expect(code).not.toBeEditable();
	await page.getByRole('button', { name: 'Restore as copy', exact: true }).click();
	await expect(
		page.getByRole('button', { name: 'Restore saved copy', exact: true })
	).toBeDisabled();
	await page.getByRole('textbox', { name: 'Restore as name', exact: true }).fill('restored');
	await page.getByRole('button', { name: 'Restore saved copy', exact: true }).click();
	await expect(page).toHaveURL(/\/swarm\/stacks\/restored\?/);
	expect(restored).toEqual({ name: 'restored', revision: commit });
	expect(api.mutations).toHaveLength(0);
});

test('system file restore opens a dedicated browser and supports cancelling', async ({ page }) => {
	const api = await installResourcePageAPI(page, {
		responses: {
			'/backups/s3/options': { success: true, data: [] },
			'/backups/history': resourcePage([
				{
					id: 'fixture-backup',
					resourceName: 'HiveMind',
					resourceType: 'system',
					status: 'succeeded',
					destination: 'local',
					createdAt: '2026-12-01T00:00:00Z',
					size: 1200
				}
			]),
			'/backups/policies': { success: true, data: { policies: [], recoveryKeyStored: true } }
		}
	});
	await page.route('**/api/agents/*/backups/fixture-backup/files/browse?**', (route) =>
		route.fulfill({
			json: resourcePage([{ name: 'fixture.conf', path: 'fixture.conf', isDirectory: false }])
		})
	);
	let submitted: unknown;
	await page.route('**/api/agents/*/backups/fixture-backup?action=restorefiles', (route) => {
		submitted = route.request().postDataJSON();
		return route.fulfill({ json: { success: true, data: { message: 'Restored project files' } } });
	});
	await page.goto('/system/backups?source=system');
	await page.getByRole('button', { name: /^Actions for HiveMind/ }).click();
	await page.getByRole('menuitem', { name: 'Restore Files', exact: true }).click();
	await expect(page.getByRole('heading', { name: 'Restore Files', exact: true })).toBeVisible();
	await expect(page.getByRole('dialog')).toHaveCount(0);
	await page.getByRole('checkbox', { name: /fixture.conf/ }).check();
	await page.getByRole('button', { name: 'Cancel', exact: true }).click();
	await expect(page.getByRole('heading', { name: 'Backup history', exact: true })).toBeVisible();
	expect(submitted).toBeUndefined();
	await page.getByRole('button', { name: /^Actions for HiveMind/ }).click();
	await page.getByRole('menuitem', { name: 'Restore Files', exact: true }).click();
	await page.getByRole('checkbox', { name: 'Select fixture.conf', exact: true }).check();
	await page.getByRole('button', { name: 'Restore Files', exact: true }).click();
	await expect
		.poll(() => submitted)
		.toEqual({
			recoveryKey: '',
			paths: ['fixture.conf'],
			selectAll: false
		});
	await expect(page).not.toHaveURL(/restoreFiles=/);
	expect(api.mutations).toEqual([]);
});

test('volume restore keeps selections across folders and submits them to the selected host', async ({
	page
}) => {
	const id = 'fixture-volume-backup';
	const backup = {
		id,
		volumeName: volume.name,
		status: 'succeeded',
		destination: 'local',
		size: 1200,
		createdAt: '2026-12-01T00:00:00Z'
	};
	await installResourcePageAPI(page, {
		responses: {
			[`/volumes/${volume.name}`]: { success: true, data: volume },
			[`/volumes/${volume.name}/usage`]: { success: true, data: { usage: 1, total: 2 } },
			[`/volumes/${volume.name}/workspace/storage`]: { success: true, data: null },
			[`/volumes/${volume.name}/backups`]: resourcePage([backup])
		}
	});
	await page.route(`**/api/agents/manager-a/volumes/backups/${id}/files/browse?**`, (route) => {
		const path = new URL(route.request().url()).searchParams.get('path');
		return route.fulfill({
			json: resourcePage(
				path === 'configs'
					? [{ name: 'settings', path: 'configs/settings', isDirectory: true }]
					: [
							{ name: 'configs', path: 'configs', isDirectory: true },
							{ name: 'main.txt', path: 'main.txt', isDirectory: false }
						]
			)
		});
	});
	let submitted: unknown;
	await page.route(
		`**/api/agents/manager-a/volumes/${volume.name}/backups/${id}?action=restorefiles`,
		(route) => {
			submitted = route.request().postDataJSON();
			return route.fulfill({ json: { success: true, data: { message: 'Restored' } } });
		}
	);
	await page.goto(`/volumes/${volume.name}?env=manager-a&tab=backups`);
	await page.getByRole('button', { name: `Actions for ${id}`, exact: true }).click();
	await page.getByRole('menuitem', { name: 'Restore Files', exact: true }).click();
	await expect(page.getByRole('dialog')).toHaveCount(0);
	await page.getByRole('checkbox', { name: 'Select main.txt', exact: true }).check();
	await page.getByText('configs', { exact: true }).click();
	await page.getByRole('checkbox', { name: 'Select configs/settings', exact: true }).check();
	await page.getByRole('button', { name: 'Restore Files', exact: true }).click();
	await expect
		.poll(() => submitted)
		.toEqual({ paths: ['main.txt', 'configs/settings'], selectAll: false });
	await expect(page).not.toHaveURL(/volumeBackup=/);
});

test('a socketless control plane can create and stage a Git system backup', async ({ page }) => {
	const systemBackup = {
		id: 'system-qa',
		createdAt: '2026-12-01T00:00:00Z',
		status: 'succeeded',
		trigger: 'manual',
		destination: 'git',
		type: 'system',
		resourceType: 'system',
		resourceName: 'HiveMind',
		size: 420
	};
	await installResourcePageAPI(page, {
		responses: {
			'/backups/history': resourcePage([systemBackup]),
			'/backups/s3/options': { success: true, data: [] },
			'/backups/policies': {
				success: true,
				data: {
					policies: [],
					recoveryKeyStored: true,
					executionSupported: false,
					gitExecutionSupported: true
				}
			},
			'/gitops/repositories': resourcePage([
				source,
				target,
				store,
				{ ...target, id: 'disabled', name: 'Disabled repo', enabled: false }
			])
		}
	});
	let created = false;
	await page.route('**/api/backups', async (route) => {
		expect(route.request().postDataJSON()).toMatchObject({
			destination: 'git',
			gitRepositoryId: target.id,
			gitBranch: 'main'
		});
		created = true;
		await route.fulfill({ json: { success: true, data: systemBackup } });
	});
	await page.goto('/system/backups?source=system');
	await page.getByRole('button', { name: 'Create', exact: true }).first().click();
	await page.getByRole('menuitem', { name: 'Create backup', exact: true }).click();
	const dialog = page.getByRole('dialog', { name: 'Create backup' });
	await expect(dialog.getByText('Git repository', { exact: true })).toBeVisible();
	await dialog.getByText(target.name, { exact: true }).click();
	await expect(page.getByRole('option', { name: target.name, exact: true })).toBeVisible();
	for (const name of [source.name, store.name, 'Disabled repo']) {
		await expect(page.getByRole('option', { name, exact: true })).toHaveCount(0);
	}
	await page.keyboard.press('Escape');
	await dialog.getByRole('button', { name: 'Create backup', exact: true }).click();
	await expect.poll(() => created).toBe(true);
	await page.getByRole('button', { name: 'Actions for HiveMind', exact: true }).first().click();
	await expect(page.getByRole('menuitem', { name: 'Browse backup files' })).toHaveCount(0);
	await expect(page.getByRole('menuitem', { name: 'Restore files' })).toHaveCount(0);
	await page.getByRole('menuitem', { name: 'Restore', exact: true }).click();
	const restore = page.getByRole('dialog', { name: 'Restore HiveMind' });
	await expect(restore).toContainText('next manager restart');
	let submitted: unknown;
	await page.route('**/api/backups/system-qa/restore', async (route) => {
		submitted = route.request().postDataJSON();
		await route.fulfill({ json: { success: true, data: { message: 'Staged' } } });
	});
	await restore.getByLabel('Recovery key', { exact: true }).fill('fixture recovery key');
	await restore.getByRole('button', { name: 'Restore HiveMind', exact: true }).click();
	await expect.poll(() => submitted).toEqual({ recoveryKey: 'fixture recovery key' });
});
