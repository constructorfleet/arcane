import { expect, test, type Page } from '@playwright/test';

import { installResourcePageAPI, resourcePage } from './fixtures/api.js';
import { contractProject } from './fixtures/node-projects.js';
import { stackSource, stackSummary } from './fixtures/swarm.js';

test.use({ baseURL: process.env.HIVEMIND_ACCEPTANCE_URL || 'http://127.0.0.1:4176' });

const repository = {
	id: 'fixture-repo',
	name: 'Fixture repository',
	url: 'https://git.example.test/repo',
	authType: 'none',
	enabled: true
};
const revision = 'a'.repeat(40);
const inventory = {
	backend: 'git',
	directory: '/data/bundles',
	stackDirectory: '/data/bundles/stacks',
	serviceDirectory: '/data/bundles/services',
	branch: 'main',
	repositoryId: repository.id,
	stacks: ['existing'],
	services: []
};
const bundle = {
	...stackSource,
	name: 'existing',
	files: [
		{
			relativePath: 'files/settings.txt',
			content: Buffer.from('fixture settings').toString('base64')
		},
		{ relativePath: 'secrets/test', needsSopsKey: true }
	]
};

test('repository discovery imports selected stacks from a single revision without deploying', async ({
	page
}) => {
	const api = await installResourcePageAPI(page, {
		responses: {
			'/gitops/repositories/fixture-repo': { success: true, data: repository },
			'/gitops/repositories/fixture-repo/branches': {
				success: true,
				data: { branches: [{ name: 'main', isDefault: true }] }
			},
			'/gitops/repositories/fixture-repo/files': {
				success: true,
				data: {
					revision,
					files: [
						{ name: 'compose.yaml', path: 'existing/compose/compose.yaml', type: 'file' },
						{ name: 'compose.yml', path: 'worker/compose.yml', type: 'file' },
						{ name: 'compose.yml', path: 'batch/compose.yml', type: 'file' }
					]
				}
			},
			'/swarm/managed-storage': { success: true, data: { ...inventory, repositoryId: '' } },
			'/swarm/stacks/new-web': {
				success: true,
				data: {
					...stackSummary,
					id: 'new-web',
					name: 'new-web',
					namespace: 'new-web',
					services: 0,
					runningTasks: 0,
					desiredTasks: 0,
					savedOnly: true
				}
			}
		}
	});
	const imported: unknown[] = [];
	const reviewRevision = 'a'.repeat(64);
	await page.route('**/api/agents/*/gitops/stack-source/review', (route) =>
		route.fulfill({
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
		})
	);
	await page.route('**/api/agents/*/gitops/stack-source', async (route) => {
		const request = route.request().postDataJSON();
		imported.push(request);
		await route.fulfill({ json: { success: true, data: { ...bundle, name: request.stackName } } });
	});

	await page.route('**/api/agents/manager-a/swarm/stacks/new-web/source', async (route) => {
		expect(route.request().method()).toBe('GET');
		expect(imported).toContainEqual(expect.objectContaining({ stackName: 'new-web' }));
		await route.fulfill({ json: { success: true, data: { ...bundle, name: 'new-web' } } });
	});
	await page.goto('/gitops/repositories/fixture-repo/stacks?env=manager-a');
	await page
		.getByRole('row')
		.filter({ hasText: 'existing/compose/compose.yaml' })
		.getByRole('textbox', { name: 'Stack name' })
		.fill('worker');
	await expect(
		page.getByText('Choose a unique name that is available in the destination.').first()
	).toBeVisible();
	const selectAll = page.getByRole('checkbox', { name: 'Select all', exact: true });
	await selectAll.check();
	await expect(
		page.getByRole('row').filter({ hasText: 'worker/compose.yml' }).getByRole('checkbox')
	).toBeDisabled();
	await expect(
		page.getByRole('row').filter({ hasText: 'batch/compose.yml' }).getByRole('checkbox')
	).toBeChecked();
	await selectAll.uncheck();
	await page
		.getByRole('row')
		.filter({ hasText: 'existing/compose/compose.yaml' })
		.getByRole('textbox', { name: 'Stack name' })
		.fill('new-web');
	await expect(selectAll).toBeVisible();
	await page
		.getByRole('row')
		.filter({ hasText: 'existing/compose/compose.yaml' })
		.getByRole('checkbox')
		.check();
	await page.getByRole('button', { name: 'Review stacks', exact: true }).click();
	expect(imported).toHaveLength(0);
	await page.getByRole('button', { name: 'Save stacks', exact: true }).click();
	await expect(page.getByRole('link', { name: 'Imported · new-web' })).toBeVisible();
	await page.getByRole('button', { name: 'Actions for worker' }).click();
	await page.getByRole('menuitem', { name: 'Import', exact: true }).click();
	await page.getByRole('button', { name: 'Save stacks', exact: true }).click();
	await expect(page.getByRole('link', { name: 'Imported · worker' })).toBeVisible();
	await selectAll.check();
	await page.getByRole('button', { name: 'Review stacks', exact: true }).click();
	await expect(page.getByRole('dialog')).toHaveCount(0);
	await expect(page.getByRole('tab', { name: 'Review stacks' })).toBeVisible();
	expect(imported).toHaveLength(2);
	await page.getByRole('button', { name: 'Save stacks', exact: true }).click();
	await expect(page.getByRole('link', { name: 'Imported · batch' })).toBeVisible();
	await page.getByRole('link', { name: 'Imported · new-web' }).click();
	await expect(page).toHaveURL(/\/swarm\/stacks\/new-web\?env=manager-a&tab=compose/);
	await page.reload();
	await expect(page.getByRole('heading', { name: 'new-web', exact: true })).toBeVisible();
	await expect(
		page.getByText('registry.example.test/observability/prometheus:3.0', { exact: false }).first()
	).toBeVisible();
	expect(imported).toEqual([
		{
			repositoryId: repository.id,
			branch: 'main',
			revision,
			reviewRevision,
			composePath: 'existing/compose/compose.yaml',
			stackName: 'new-web'
		},
		{
			repositoryId: repository.id,
			branch: 'main',
			revision,
			reviewRevision,
			composePath: 'worker/compose.yml',
			stackName: 'worker'
		},
		{
			repositoryId: repository.id,
			branch: 'main',
			revision,
			reviewRevision,
			composePath: 'batch/compose.yml',
			stackName: 'batch'
		}
	]);
	expect(api.mutations).toEqual([]);
});

test('managed storage browses saved files in the existing read-only editor', async ({ page }) => {
	const api = await installResourcePageAPI(page, {
		responses: {
			'/gitops/repositories/fixture-repo': { success: true, data: repository },
			'/swarm/managed-storage': { success: true, data: inventory },
			'/projects': resourcePage([]),
			'/projects/directories': { success: true, data: [] },
			'/swarm/stacks/existing/source': { success: true, data: bundle }
		}
	});
	await page.goto('/system/managed-storage?env=manager-a');
	await page.getByRole('button', { name: 'Actions for Stacks', exact: true }).click();
	await page.getByRole('menuitem', { name: 'Browse', exact: true }).click();
	await expect(page.getByRole('link', { name: 'Fixture repository', exact: true })).toBeVisible();
	await page.getByText('existing', { exact: true }).click();
	await expect(page.getByText('secrets/test', { exact: true })).toHaveCount(0);
	await page.getByText('files', { exact: true }).click();
	await page.getByText('settings.txt', { exact: true }).click();
	await expect(page).toHaveURL(/\/system\/managed-storage\?.*file=/);
	await expect(page.locator('[data-path="files/settings.txt"]')).toBeVisible();
	const editor = page.locator('.cm-content:visible');
	await expect(editor).toContainText('fixture settings');
	await expect(editor).not.toBeEditable();
	expect(api.mutations).toEqual([]);
});

test('a linked Swarm stack list keeps the managed storage scope', async ({ page }) => {
	const api = await installResourcePageAPI(page, {
		responses: { '/swarm/stacks': resourcePage([]) }
	});
	await page.goto('/swarm/stacks?env=manager-a');
	await expect(page.getByRole('heading', { name: 'Stacks', exact: true })).toBeVisible();
	expect(
		api.requests.filter((request) => request.path === '/swarm/stacks').map(({ scope }) => scope)
	).toEqual(['manager-a']);
});

const repositoryRoleResponses = {
	'/gitops/repositories': resourcePage([
		{ ...repository, authType: 'none' },
		{ ...repository, id: 'source-only', name: 'Unassigned repository' },
		{ ...repository, id: 'backup-only', name: 'Backup only' },
		{ ...repository, id: 'disabled-source', name: 'Disabled source', enabled: false }
	]),
	'/gitops/repositories/fixture-repo': { success: true, data: repository },
	'/gitops/repositories/source-only': {
		success: true,
		data: { ...repository, id: 'source-only', name: 'Unassigned repository' }
	},
	'/gitops/repositories/source-only/branches': {
		success: true,
		data: { branches: [{ name: 'main', isDefault: true }] }
	},
	'/gitops/repositories/fixture-repo/branches': {
		success: true,
		data: { branches: [{ name: 'main', isDefault: true }] }
	},
	'/swarm/managed-storage': { success: true, data: inventory },
	'/gitops/syncs': resourcePage([
		{
			id: 'backup-1',
			name: 'Fixture backup',
			mode: 'backup',
			environmentId: 'manager-a',
			repositoryId: repository.id,
			repository,
			branch: 'backups',
			projectId: 'fixture-project',
			projectName: 'Fixture project',
			autoSync: true,
			syncInterval: 5,
			enabled: true
		},
		{
			id: 'backup-2',
			name: 'Other backup',
			mode: 'backup',
			repositoryId: 'backup-only',
			branch: 'main',
			enabled: true
		}
	])
};

test('repository roles reflect configured saved storage and backup jobs', async ({ page }) => {
	await installResourcePageAPI(page, { responses: repositoryRoleResponses });
	await page.goto('/gitops/repositories');
	await expect(page.getByRole('heading', { name: 'Git Repositories' })).toBeVisible();
	await expect(page.getByText('Import source', { exact: true })).toHaveCount(0);
	await expect(page.getByText('Backup destination', { exact: true })).toHaveCount(2);
	await expect(page.getByRole('main').getByText('Managed Storage', { exact: true })).toBeVisible();
	await page.getByRole('button', { name: 'Actions for Fixture repository' }).click();
	await expect(page.getByRole('menuitem', { name: 'Browse Stacks' })).toHaveCount(0);
	await expect(page.getByRole('menuitem', { name: 'Related Resources' })).toBeVisible();
});

test('repository details link to their managed storage and backup schedules', async ({ page }) => {
	const api = await installResourcePageAPI(page, { responses: repositoryRoleResponses });
	await page.goto('/gitops/repositories');
	await page.getByRole('button', { name: 'Actions for Fixture repository' }).click();
	await page.getByRole('menuitem', { name: 'View Details', exact: true }).click();
	await expect(page).toHaveURL(/\/gitops\/repositories\/fixture-repo/);
	await expect(page.getByRole('heading', { name: repository.name, exact: true })).toBeVisible();
	await expect(
		page.getByRole('main').getByRole('link', { name: 'Managed Storage', exact: true })
	).toBeVisible();
	await expect(
		page.getByRole('main').getByRole('link', { name: 'Backups', exact: true })
	).toBeVisible();
	await page.getByRole('main').getByRole('link', { name: 'Managed Storage', exact: true }).click();
	await expect(page).toHaveURL(/\/system\/managed-storage\?repository=fixture-repo/);
	await expect(page.getByRole('heading', { name: 'Managed Storage', exact: true })).toBeVisible();
	await expect(page.getByRole('button', { name: 'Actions for Stacks' }).first()).toBeVisible();
	await page.goBack();
	await page.getByRole('main').getByRole('link', { name: 'Backups', exact: true }).click();
	await expect(page).toHaveURL(/\/system\/backups\?source=resources&repository=fixture-repo/);
	await expect(page.getByText('Fixture backup', { exact: true }).first()).toBeVisible();
	await expect
		.poll(() =>
			api.requests.some(
				({ path, search }) => path === '/gitops/syncs' && search.repositoryId === 'fixture-repo'
			)
		)
		.toBe(true);
	await page.goBack();
	await page.getByRole('link', { name: /^Back(?: to .+)?$/ }).click();
	await expect(page).toHaveURL(/\/gitops\/repositories$/);
});

test('only eligible repositories offer import and browsing actions', async ({ page }) => {
	await installResourcePageAPI(page, { responses: repositoryRoleResponses });
	await page.goto('/gitops/repositories');
	for (const name of ['Backup only', 'Disabled source']) {
		await page.getByRole('button', { name: 'Actions for ' + name, exact: true }).click();
		await expect(page.getByRole('menuitem', { name: 'Browse Stacks' })).toHaveCount(0);
		await page.keyboard.press('Escape');
	}
	await page.getByRole('button', { name: 'Actions for Unassigned repository' }).click();
	await page.getByRole('menuitem', { name: 'Browse Stacks' }).click();
	await expect(page).toHaveURL(/\/gitops\/repositories\/source-only\/stacks/);
	await expect(page.getByRole('button', { name: 'Review stacks', exact: true })).toBeVisible();
	await page.goto('/gitops/repositories/fixture-repo/stacks');
	await expect(page.getByRole('button', { name: 'Managed Storage' })).toBeVisible();
	await expect(page.getByRole('button', { name: 'Backups' })).toBeVisible();
	await expect(page.getByRole('button', { name: 'Import', exact: true })).toHaveCount(0);
});

test('legacy Git sync routes open resource backup schedules', async ({ page }) => {
	await installResourcePageAPI(page, { responses: repositoryRoleResponses });
	await page.goto('/gitops');
	await expect(page).toHaveURL(/\/system\/backups\?source=resources/);
	await expect(page.getByRole('link', { name: 'Resources', exact: true })).toHaveAttribute(
		'aria-current',
		'page'
	);
	await expect(page.getByRole('heading', { name: 'Backup schedules', exact: true })).toBeVisible();
	await expect(page.getByText('Fixture backup', { exact: true }).first()).toBeVisible();
	await expect(page.getByText('Every 5 min', { exact: true }).first()).toBeVisible();
	await expect(page.getByRole('main').locator('a[href*="/projects/"]')).toHaveCount(0);
	await page.getByRole('button', { name: 'Actions for Fixture backup' }).click();
	await expect(page.getByRole('menuitem', { name: 'Configure schedule' })).toBeEnabled();
	await expect(page.getByRole('menuitem', { name: 'View Details' })).toHaveCount(0);
	await page.getByRole('menuitem', { name: 'Configure schedule' }).click();
	const schedule = page.getByRole('dialog', { name: 'Configure schedule' });
	await expect(schedule).toBeVisible();
	await expect(schedule.getByRole('button', { name: 'Save', exact: true })).toBeVisible();
	await expect(schedule.getByRole('button', { name: /deploy/i })).toHaveCount(0);
	await page.goto('/projects/fixture-project?from=gitops&env=manager-a&tab=compose');
	await expect(page).toHaveURL(/\/system\/backups\?source=resources/);
	await expect(page.getByText('Fixture backup', { exact: true }).first()).toBeVisible();
	await page.goto('/gitops?action=create&mode=bidirectional');
	await expect(page).toHaveURL(/\/system\/backups\?source=resources$/);
	await expect(page.getByRole('dialog')).toHaveCount(0);
});

test('filesystem Project files open read-only in the project workspace', async ({ page }) => {
	const project = { success: true, data: contractProject };
	const entry = {
		name: 'settings.txt',
		relativePath: 'settings.txt',
		path: '/projects/settings.txt',
		isDirectory: false,
		isSymlink: false,
		editable: true,
		size: 15
	};
	const api = await installResourcePageAPI(page, {
		responses: {
			'/swarm/managed-storage': {
				success: true,
				data: { ...inventory, backend: 'filesystem', branch: '', repositoryId: '', stacks: [] }
			},
			'/projects': resourcePage([contractProject]),
			'/projects/directories': {
				success: true,
				data: [{ containerPath: '/srv/projects', enabled: true }]
			},
			'/projects/project-contract': project,
			'/projects/project-contract/compose': project,
			'/projects/project-contract/runtime': project,
			'/projects/project-contract/updates': project,
			'/projects/project-contract/workspace': {
				success: true,
				data: { files: [entry], fileTreeRevision: 'fixture', fileTreeTruncated: false }
			},
			'/projects/project-contract/workspace/file': {
				success: true,
				data: { ...entry, mimeType: 'text/plain', content: 'local file data' }
			}
		}
	});
	await page.goto('/system/managed-storage?env=manager-a');
	await expect(page.getByText('Filesystem', { exact: true }).first()).toBeVisible();
	await page.getByRole('button', { name: 'Actions for Projects', exact: false }).first().click();
	await page.getByRole('menuitem', { name: 'Browse', exact: true }).click();
	await page.getByText(contractProject.name, { exact: true }).click();
	await page.getByText('settings.txt', { exact: true }).click();
	await expect(page).toHaveURL(/\/system\/managed-storage\?.*file=/);
	const editor = page.locator('.cm-content:visible');
	await expect(editor).toContainText('local file data');
	await expect(editor).not.toBeEditable();
	expect(api.mutations).toEqual([]);
});

test('backup source tabs keep the summary and tab bar aligned', async ({ page }) => {
	await installResourcePageAPI(page, {
		responses: {
			'/backups/history': resourcePage([]),
			'/backups/policies': { success: true, data: { policies: [], recoveryKeyStored: true } },
			'/backups/volumes/config': { success: true, data: { policies: [] } },
			'/backups/s3/options': { success: true, data: [] }
		}
	});
	await page.goto('/system/backups');
	const tabs = page.getByRole('navigation', { name: 'Backup source' });
	let baseline: number | undefined;
	for (const source of ['System', 'Volumes', 'Resources']) {
		await tabs.getByRole('link', { name: source, exact: true }).click();
		await expect(tabs.getByRole('link', { name: source, exact: true })).toHaveAttribute(
			'aria-current',
			'page'
		);
		const summary = page.locator('main [data-slot="settings-header-summary"]');
		await expect(summary.getByText('Total', { exact: true })).toBeVisible();
		await expect(summary.getByText('Active', { exact: true })).toBeVisible();
		await expect(summary.getByText('Successful', { exact: true })).toBeVisible();
		const box = await tabs.boundingBox();
		expect(box).not.toBeNull();
		baseline ??= box!.y;
		expect(Math.abs(box!.y - baseline)).toBeLessThanOrEqual(1);
	}
});

test('a saved standalone service can deploy directly from the Services table', async ({ page }) => {
	const api = await installResourcePageAPI(page, { responses: {} });
	const saved = {
		id: 'saved:example-service',
		name: 'example-service',
		savedOnly: true,
		mode: '',
		image: '',
		replicas: 0,
		runningReplicas: 0,
		createdAt: '2026-12-04T12:00:00Z',
		updatedAt: '2026-12-04T12:00:00Z',
		labels: {},
		ports: [],
		nodes: [],
		networks: [],
		mounts: []
	};
	let deployed = false;
	const requests: string[] = [];
	await page.route('**/api/agents/*/swarm/services?**', async (route) => {
		requests.push(new URL(route.request().url()).searchParams.get('includeSaved') ?? '');
		await route.fulfill({
			json: resourcePage([
				deployed
					? {
							...saved,
							savedOnly: false,
							id: 'docker-service-id',
							mode: 'replicated',
							image: 'busybox:1.37',
							statusObserved: true
						}
					: saved
			])
		});
	});
	await page.route('**/api/agents/manager-a/swarm/stacks/example-service/up?**', async (route) => {
		expect(route.request().method()).toBe('POST');
		expect(new URL(route.request().url()).searchParams.get('serviceSource')).toBe('true');
		deployed = true;
		await route.fulfill({ json: { success: true, data: { message: 'Deployed' } } });
	});
	await page.goto('/swarm/services');
	const sourceLink = page.getByRole('link', { name: /example-service/ });
	await expect(sourceLink).toHaveAttribute(
		'href',
		/\/swarm\/services\/source\?env=manager-a&fromStack=example-service/
	);
	await expect(page.getByText('Not deployed', { exact: true })).toBeVisible();
	await page.getByRole('button', { name: 'Actions for example-service' }).click();
	await expect(page.getByRole('menuitem', { name: 'Scale', exact: true })).toHaveCount(0);
	await page.getByRole('menuitem', { name: 'Deploy Saved Source', exact: true }).click();
	await expect(sourceLink).toHaveAttribute('href', /\/swarm\/services\/docker-service-id\?/);
	await expect(sourceLink).toHaveCount(1);
	await expect(page.getByText('Not deployed', { exact: true })).toHaveCount(0);
	expect(requests).toEqual(['true', 'true']);
	expect(api.mutations).toEqual([]);
});

async function installRepositoryAdministration(page: Page, populated = false) {
	await installResourcePageAPI(page, { responses: {} });
	let saved = populated
		? {
				...repository,
				id: 'qa-source',
				name: 'QA source',
				url: 'https://git.example.test/qa-source.git',
				authType: 'http',
				hasToken: true
			}
		: undefined;
	const actions: string[] = [];
	await page.route('**/api/gitops/repositories**', async (route) => {
		const request = route.request();
		const { pathname, searchParams } = new URL(request.url());
		if (pathname === '/api/gitops/repositories') {
			if (request.method() === 'GET') {
				await route.fulfill({ json: resourcePage(saved ? [repository, saved] : [repository]) });
				return;
			}
			expect(request.method()).toBe('POST');
			const fields = request.postDataJSON();
			expect(fields).toMatchObject({
				name: 'QA source',
				url: 'https://git.example.test/qa-source.git',
				uses: ['import']
			});
			saved = { ...repository, ...fields, id: 'qa-source' };
			actions.push('add');
		} else if (pathname === '/api/gitops/repositories/qa-source') {
			switch (request.method()) {
				case 'GET':
					break;
				case 'POST':
					expect(searchParams.get('action')).toBe('test');
					actions.push('test');
					break;
				case 'PATCH':
					expect(request.postDataJSON()).toEqual({ name: 'QA renamed source' });
					saved = { ...saved!, ...request.postDataJSON() };
					actions.push('edit');
					break;
				case 'DELETE':
					saved = undefined;
					actions.push('remove');
					break;
				default:
					await route.fallback();
					return;
			}
		} else {
			await route.fallback();
			return;
		}
		await route.fulfill({ json: { success: true, data: saved ?? {} } });
	});
	return actions;
}

test('operator adds a repository and its use from the configuration page', async ({ page }) => {
	const actions = await installRepositoryAdministration(page);
	await page.goto('/gitops/repositories');
	await page.getByRole('button', { name: 'Add Repository', exact: true }).click();
	await expect(page).toHaveURL(/\/gitops\/repositories\/new/);
	const add = page.getByRole('main');
	await expect(add.getByRole('heading', { name: 'Add Git Repository', exact: true })).toBeVisible();
	await expect(page.getByRole('dialog')).toHaveCount(0);
	await add.getByRole('textbox', { name: 'Repository Name' }).fill('QA source');
	await add
		.getByRole('textbox', { name: 'Repository URL' })
		.fill('https://git.example.test/qa-source.git');
	await add.getByText('Import source', { exact: true }).click();
	await add
		.locator('[data-slot="resource-header-row"]')
		.filter({ has: page.getByRole('heading', { name: 'Add Git Repository', exact: true }) })
		.getByRole('button', { name: 'Add Repository', exact: true })
		.click();
	await expect(page).toHaveURL(/\/gitops\/repositories$/);
	await expect(page.getByRole('link', { name: 'QA source', exact: true })).toBeVisible();
	await expect(page.getByText('Import source', { exact: true })).toBeVisible();
	expect(actions).toEqual(['add']);
});

test('repository row opens configuration and saves only changed fields', async ({ page }) => {
	const actions = await installRepositoryAdministration(page, true);
	await page.goto('/gitops/repositories');
	await page.getByRole('button', { name: 'Actions for QA source', exact: true }).click();
	await page.getByRole('menuitem', { name: 'Edit', exact: true }).click();
	await expect(page).toHaveURL(/\/gitops\/repositories\/qa-source\/edit/);
	const edit = page.getByRole('main');
	await expect(page.getByRole('dialog')).toHaveCount(0);
	await expect(edit.getByRole('textbox', { name: 'Repository URL' })).toHaveValue(
		'https://git.example.test/qa-source.git'
	);
	const save = edit.getByRole('button', { name: 'Save Changes', exact: true });
	await expect(save).toBeDisabled();
	await edit.getByRole('textbox', { name: 'Repository Name' }).fill('QA renamed source');
	await save.click();
	await expect(page).toHaveURL(/\/gitops\/repositories$/);
	await expect(page.getByRole('link', { name: 'QA renamed source', exact: true })).toBeVisible();
	expect(actions).toEqual(['edit']);
});

test('operator tests and removes a saved repository from the list', async ({ page }) => {
	const actions = await installRepositoryAdministration(page, true);
	await page.goto('/gitops/repositories');
	const menu = page.getByRole('button', { name: 'Actions for QA source', exact: true });
	await menu.click();
	await page.getByRole('menuitem', { name: 'Test Connection', exact: true }).click();
	await expect(page.getByText('Test passed: QA source', { exact: true })).toBeVisible();
	await menu.click();
	await page.getByRole('menuitem', { name: 'Remove', exact: true }).click();
	await page
		.getByRole('dialog', { name: 'Remove Git Repository' })
		.getByRole('button', { name: 'Remove', exact: true })
		.click();
	await expect(menu).toHaveCount(0);
	await page.reload();
	await expect(page.getByRole('link', { name: repository.name, exact: true })).toBeVisible();
	await expect(menu).toHaveCount(0);
	expect(actions).toEqual(['test', 'remove']);
});

test('repository details link to configuration and Back preserves the details page', async ({
	page,
	isMobile
}) => {
	const api = await installResourcePageAPI(page, {
		responses: {
			'/gitops/repositories/fixture-repo': { success: true, data: repository }
		}
	});
	await page.goto('/gitops/repositories/fixture-repo');
	if (isMobile) {
		await page.getByRole('button', { name: 'More actions', exact: true }).click();
		await page.getByRole('menuitem', { name: 'Edit', exact: true }).click();
	} else {
		await page.getByRole('link', { name: 'Edit', exact: true }).click();
	}
	await expect(page).toHaveURL(/\/gitops\/repositories\/fixture-repo\/edit/);
	await expect(page.getByRole('textbox', { name: 'Repository Name' })).toHaveValue(repository.name);
	await page.getByRole('textbox', { name: 'Repository Name' }).fill('Unsaved name');
	await page.getByRole('link', { name: /^Back(?: to .+)?$/ }).click();
	await expect(page).toHaveURL(/\/gitops\/repositories\/fixture-repo$/);
	await expect(page.getByRole('heading', { name: repository.name, exact: true })).toBeVisible();
	expect(api.mutations).toEqual([]);
});

test('repository reader can view details without management or import actions', async ({
	page
}) => {
	await installResourcePageAPI(page, {
		permissions: ['git-repositories:list', 'git-repositories:read'],
		responses: {
			'/gitops/repositories': resourcePage([repository]),
			'/gitops/repositories/fixture-repo': { success: true, data: repository },
			'/gitops/repositories/fixture-repo/branches': {
				success: true,
				data: { branches: [{ name: 'main', isDefault: true }] }
			}
		}
	});
	await page.goto('/gitops/repositories');
	await expect(page.getByRole('button', { name: 'Add Repository' })).toHaveCount(0);
	await page.getByRole('button', { name: 'Actions for Fixture repository' }).click();
	for (const action of ['Edit', 'Remove', 'Test Connection', 'Browse Stacks']) {
		await expect(page.getByRole('menuitem', { name: action, exact: true })).toHaveCount(0);
	}
	await page.getByRole('menuitem', { name: 'View Details', exact: true }).click();
	await expect(page.getByRole('heading', { name: repository.name, exact: true })).toBeVisible();
	await expect(page.getByRole('link', { name: 'Edit', exact: true })).toHaveCount(0);
	await page.goto('/gitops/repositories/fixture-repo/stacks');
	await expect(page.getByRole('heading', { name: /Fixture repository/ })).toBeVisible();
	await expect(page.getByRole('combobox', { name: 'Branch', exact: true })).toHaveCount(0);
	await expect(page.getByRole('button', { name: 'Import', exact: true })).toHaveCount(0);
});

for (const path of ['/gitops/repositories/new', '/gitops/repositories/fixture-repo/edit']) {
	test(`read-only users cannot open ${path}`, async ({ page }) => {
		const api = await installResourcePageAPI(page, {
			permissions: ['git-repositories:list', 'git-repositories:read'],
			responses: {}
		});
		await page.goto(path);
		await expect(page.getByRole('heading', { name: 'Access denied', exact: true })).toBeVisible();
		expect(api.mutations).toEqual([]);
	});
}

test('changing a resource backup schedule persists after reloading the page', async ({
	page,
	isMobile
}) => {
	let backup = {
		id: 'schedule-1',
		name: 'Fixture schedule',
		mode: 'backup',
		environmentId: 'manager-a',
		repositoryId: repository.id,
		repository,
		branch: 'main',
		projectId: contractProject.id,
		projectName: contractProject.name,
		backupDirectory: 'schedule-fixture',
		backupPaths: ['compose.yaml'],
		backupOnSave: true,
		autoSync: true,
		syncInterval: 5,
		enabled: true
	};
	await installResourcePageAPI(page, {
		responses: {
			'/gitops/repositories': resourcePage([repository]),
			'/gitops/repositories/fixture-repo/branches': {
				success: true,
				data: { branches: [{ name: 'main', isDefault: true }] }
			},
			'/projects': resourcePage([contractProject]),
			['/projects/' + contractProject.id + '/workspace']: {
				success: true,
				data: { files: [], fileTreeRevision: 'fixture' }
			}
		}
	});
	await page.route('**/api/agents/*/gitops/syncs**', async (route) => {
		const request = route.request();
		const path = new URL(request.url()).pathname;
		if (path.endsWith('/gitops/syncs') && request.method() === 'GET') {
			await route.fulfill({ json: resourcePage(path.includes('/manager-a/') ? [backup] : []) });
		} else if (
			path.endsWith('/manager-a/gitops/syncs/schedule-1') &&
			request.method() === 'PATCH'
		) {
			expect(request.postDataJSON()).toEqual({ syncInterval: 17 });
			backup = { ...backup, syncInterval: 17 };
			await route.fulfill({ json: { success: true, data: backup } });
		} else {
			await route.fallback();
		}
	});
	await page.goto('/system/backups?source=resources&env=manager-a');
	await expect(page.getByText('Every 5 min · On save', { exact: true }).first()).toBeVisible();
	if (!isMobile) {
		await expect(page.getByRole('columnheader', { name: 'Scope', exact: true })).toBeVisible();
		await expect(page.getByRole('columnheader', { name: /Backup destination/ })).toBeVisible();
		await expect(page.getByRole('columnheader', { name: 'Last run', exact: true })).toBeVisible();
	}
	await expect(page.getByText(/^Git · Fixture repository/)).toBeVisible();
	await page.getByRole('button', { name: 'Actions for Fixture schedule' }).click();
	await expect(page.getByRole('menuitem', { name: 'Run now', exact: true })).toBeVisible();
	await page.getByRole('menuitem', { name: 'Configure schedule' }).click();
	const schedule = page.getByRole('dialog', { name: 'Configure schedule' });
	const interval = schedule.getByRole('spinbutton');
	await expect(interval).toHaveValue('5');
	await interval.fill('17');
	await schedule.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(schedule).toBeHidden();
	await expect(page.getByText('Every 17 min · On save', { exact: true }).first()).toBeVisible();
	await page.reload();
	await expect(page.getByText('Every 17 min · On save', { exact: true }).first()).toBeVisible();
});

for (const source of ['system', 'volume'] as const) {
	test(`changing a ${source} backup schedule persists after reloading the page`, async ({
		page,
		isMobile
	}) => {
		const path = source === 'system' ? '/backups/policies' : '/backups/volumes/config';
		let policy = {
			id: 'nightly',
			enabled: true,
			schedule: '0 3 * * *',
			retentionCount: 7,
			localEnabled: true,
			s3Enabled: false,
			...(source === 'volume'
				? { selectionMode: 'all', volumeNames: [], stopContainers: false, ignoreAnonymous: true }
				: {})
		};
		await installResourcePageAPI(page, {
			responses: {
				'/backups/history': resourcePage([]),
				'/backups/s3/options': { success: true, data: [] },
				'/backups/policies': { success: true, data: { policies: [], recoveryKeyStored: true } },
				'/backups/volumes/options': {
					success: true,
					data: [{ name: 'fixture-volume', available: true, anonymous: false }]
				}
			}
		});
		await page.route('**/api' + path, async (route) => {
			if (route.request().method() === 'PUT') {
				const { policies } = route.request().postDataJSON();
				expect(policies).toEqual([
					expect.objectContaining({ id: policy.id, schedule: '15 4 * * *' })
				]);
				policy = { ...policy, ...policies[0] };
			} else {
				expect(route.request().method()).toBe('GET');
			}
			await route.fulfill({
				json: { success: true, data: { policies: [policy], recoveryKeyStored: true } }
			});
		});
		await page.goto('/system/backups?source=' + source);
		await expect(
			page.getByRole('heading', { name: 'Backup schedules', exact: true })
		).toBeVisible();
		if (!isMobile) {
			for (const column of ['Scope', 'Backup destination', 'Schedule', 'Last run', 'Status']) {
				await expect(page.getByRole('columnheader', { name: column, exact: true })).toBeVisible();
			}
		}
		await page.getByRole('button', { name: 'Actions for 0 3 * * *', exact: true }).click();
		await expect(page.getByRole('menuitem', { name: 'Run now', exact: true })).toBeVisible();
		await page.getByRole('menuitem', { name: 'Configure schedule', exact: true }).click();
		const dialog = page.getByRole('dialog', { name: 'Edit Schedule', exact: true });
		const schedule = dialog.getByLabel('Schedule', { exact: true });
		await expect(schedule).toHaveValue('0 3 * * *');
		await schedule.fill('15 4 * * *');
		await dialog.getByRole('button', { name: 'Save', exact: true }).click();
		await expect(dialog).toBeHidden();
		await page.reload();
		await expect(
			page.getByRole('button', { name: 'Actions for 15 4 * * *', exact: true })
		).toBeVisible();
	});
}

test('repository details open a branch-scoped file browser and a read-only preview', async ({
	page
}) => {
	const api = await installResourcePageAPI(page, {
		responses: {
			'/gitops/repositories/fixture-repo': { success: true, data: repository },
			'/gitops/repositories/fixture-repo/branches': {
				success: true,
				data: { branches: [{ name: 'main', isDefault: true }] }
			}
		}
	});
	await page.route('**/api/gitops/repositories/fixture-repo/files?**', (route) => {
		const path = new URL(route.request().url()).searchParams.get('path');
		const files =
			path === 'files'
				? [{ name: 'settings.txt', path: 'files/settings.txt', type: 'file' }]
				: [{ name: 'files', path: 'files', type: 'directory' }];
		return route.fulfill({ json: { success: true, data: { files, revision } } });
	});
	await page.route('**/api/gitops/repositories/fixture-repo/file?**', (route) => {
		const params = new URL(route.request().url()).searchParams;
		expect(params.get('path')).toBe('files/settings.txt');
		expect(params.get('revision')).toBe(revision);
		return route.fulfill({
			json: { success: true, data: { content: 'fixture settings from main' } }
		});
	});
	await page.goto('/gitops/repositories/fixture-repo');
	await page.getByRole('button', { name: 'Browse Files', exact: true }).click();
	await page.getByText('files', { exact: true }).click();
	await page.getByText('settings.txt', { exact: true }).click();
	await expect(page.locator('[data-path="files/settings.txt"]')).toBeVisible();
	const editor = page.locator('.cm-content:visible');
	await expect(editor).toContainText('fixture settings from main');
	await expect(editor).not.toBeEditable();
	await expect(page.getByRole('dialog')).toHaveCount(0);
	await page.goBack();
	await expect(editor).toHaveCount(0);
	await expect(page.getByText('settings.txt', { exact: true })).toBeVisible();
	expect(api.mutations).toEqual([]);
});

test('opening a standalone service Compose file stays inside Managed Storage', async ({ page }) => {
	const source = {
		...bundle,
		name: 'qa-file-service',
		composePath: 'compose/compose.yml',
		serviceSource: true
	};
	const api = await installResourcePageAPI(page, {
		responses: {
			'/swarm/managed-storage': { success: true, data: { ...inventory, services: [source.name] } },
			'/swarm/stacks/qa-file-service/source': { success: true, data: source }
		}
	});
	await page.goto('/system/managed-storage?env=manager-a');
	await page.getByRole('button', { name: 'Actions for Services', exact: true }).click();
	await page.getByRole('menuitem', { name: 'Browse', exact: true }).click();
	await page.getByRole('button', { name: source.name, exact: true }).click();
	await page.getByRole('button', { name: 'compose', exact: true }).click();
	await page.getByRole('button', { name: 'compose.yml', exact: true }).click();
	await expect(page).toHaveURL(/\/system\/managed-storage\?.*file=compose%2Fcompose.yml/);
	await page.reload();
	const editor = page.locator('.cm-content:visible');
	await expect(editor).toContainText('prometheus');
	await expect(editor).not.toBeEditable();
	await expect(page.getByRole('button', { name: 'Form', exact: true })).toHaveCount(0);
	await page.getByRole('link', { name: /^Back(?: to .+)?$/ }).click();
	await expect(page).toHaveURL(/\/system\/managed-storage\?env=manager-a$/);
	await expect(
		page.getByRole('button', { name: 'Actions for Services', exact: true })
	).toBeVisible();
	expect(api.mutations).toEqual([]);
});

for (const [kind, label, apiPath] of [
	['stack', 'stacks', 'stack-source'],
	['compose', 'projects', 'compose-source']
] as const) {
	test(`import review for ${label} shows partial and complete secret resolution`, async ({
		page
	}) => {
		await installResourcePageAPI(page, {
			responses: {
				'/gitops/repositories': resourcePage([{ ...repository, uses: ['import'] }]),
				'/gitops/repositories/fixture-repo/branches': {
					success: true,
					data: { branches: [{ name: 'main', isDefault: true }] }
				},
				'/gitops/repositories/fixture-repo/files': {
					success: true,
					data: {
						revision,
						files: [{ name: 'compose.yml', type: 'file', path: `${label}/demo/compose.yml` }]
					}
				},
				'/swarm/managed-storage': { success: true, data: { ...inventory, repositoryId: '' } },
				'/projects': resourcePage([])
			}
		});
		await page.route(`**/api/agents/*/gitops/${apiPath}/review`, async (route) => {
			const body = route.request().postDataJSON();
			const keys: string[] = (body.sopsAgeIdentity ?? '').split('\n');
			const blocked = kind === 'stack' && keys.includes('source-only-key');
			const files = ['first', 'second']
				.filter((name) => !keys.includes(name + '-key'))
				.map((name) => 'secrets/' + name);
			await route.fulfill({
				json: {
					success: true,
					data: {
						revision: 'b'.repeat(64),
						match: 'new',
						observed: false,
						differences: [],
						outstanding: files,
						needsDeploymentKey: blocked ? ['secrets/first'] : []
					}
				}
			});
		});
		const saves: unknown[] = [];
		await page.route(`**/api/agents/*/gitops/${apiPath}`, async (route) => {
			saves.push(route.request().postDataJSON());
			await route.fulfill({
				json: { success: true, data: { ...bundle, id: 'saved-demo', name: 'demo', files: [] } }
			});
		});
		await page.goto(
			`/gitops/repositories/import?kind=${kind}&env=manager-a&repository=fixture-repo`
		);
		await page.getByRole('checkbox', { name: 'Select all', exact: true }).check();
		await page.getByRole('button', { name: `Review ${label}`, exact: true }).click();
		await expect(page.getByRole('tab', { name: `Review ${label}` })).toHaveAttribute(
			'aria-selected',
			'true'
		);
		await expect(page.getByText('2 secrets need attention', { exact: true })).toBeVisible();
		if (kind === 'stack') {
			await page.getByLabel('Private age key (SOPS)', { exact: true }).fill('source-only-key');
			await page.getByRole('button', { name: 'Check key', exact: true }).click();
			await expect(
				page.getByText(
					'Repository key accepted. Configure a cluster deployment key to save this secret for deployment.',
					{ exact: true }
				)
			).toBeVisible();
			await expect(page.getByLabel('Replacement for secrets/first')).toHaveCount(0);
			await expect(page.getByText('2 secrets need attention', { exact: true })).toBeVisible();
			await page.reload();
			await page.getByRole('checkbox', { name: 'Select all', exact: true }).check();
			await page.getByRole('button', { name: 'Review stacks', exact: true }).click();
		}
		await page.getByLabel('Private age key (SOPS)', { exact: true }).fill('first-key');
		await page.getByRole('button', { name: 'Check key', exact: true }).click();
		await expect(page.getByText('1 secret needs attention', { exact: true })).toBeVisible();
		await expect(page.getByLabel('Replacement for secrets/first')).toHaveCount(0);
		await page.getByLabel('Replacement for secrets/second').fill('replacement-fixture');
		await expect(page.getByText('No action needed', { exact: true })).toBeVisible();
		await page.getByLabel('Replacement for secrets/second').clear();
		await page.getByLabel('Private age key (SOPS)', { exact: true }).fill('second-key');
		await page.getByRole('button', { name: 'Check key', exact: true }).click();
		await expect(page.getByText('No action needed', { exact: true })).toBeVisible();
		await expect(page.getByLabel('Replacement for secrets/second')).toHaveCount(0);
		expect(saves).toHaveLength(0);
		await page.getByRole('button', { name: `Save ${label}`, exact: true }).click();
		await expect
			.poll(() => saves)
			.toEqual([expect.objectContaining({ sopsAgeIdentity: 'first-key\nsecond-key' })]);
	});
}
