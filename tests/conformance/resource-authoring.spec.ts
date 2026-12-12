import { expect, test } from '@playwright/test';

import { installResourcePageAPI, resourceEnvironment, resourcePage } from './fixtures/api.js';
import { containerInspect, containerSummary } from './fixtures/docker.js';

import { contractNode, contractProject, contractTasks } from './fixtures/node-projects.js';

test.use({ baseURL: process.env.HIVEMIND_ACCEPTANCE_URL || 'http://127.0.0.1:4176' });

test('Project workspace can add project.env as an ordinary file', async ({ page, isMobile }) => {
	test.skip(isMobile, 'The desktop file tree exposes New File next to the workspace');
	await installResourcePageAPI(page, { responses: {} });
	await page.goto('/projects/new?env=manager-a');
	await page.getByLabel('New File', { exact: true }).click();
	const dialog = page.getByRole('dialog', { name: 'Create File' });
	await dialog.getByPlaceholder('config.yaml').fill('project.env');
	await dialog.getByRole('button', { name: 'Create', exact: true }).click();
	await expect(dialog).toHaveCount(0);
	await expect(page.getByText('project.env', { exact: true }).first()).toBeVisible();
});

test('Project import saves to the selected host without requesting a deploy', async ({ page }) => {
	const api = await installResourcePageAPI(page, {
		environments: [
			resourceEnvironment,
			{ ...resourceEnvironment, id: 'worker-b', name: 'Worker B' }
		],
		responses: {
			'/projects': resourcePage([]),
			'/projects/tags': { success: true, data: [] },
			'/projects/counts': {
				success: true,
				data: { runningProjects: 0, stoppedProjects: 0, totalProjects: 0, archivedProjects: 0 }
			},
			[`/projects/${contractProject.id}`]: { success: true, data: contractProject },
			'/gitops/repositories': resourcePage([
				{ id: 'fixture-repo', name: 'Fixture repository', enabled: true }
			]),
			'/gitops/repositories/fixture-repo/files': {
				success: true,
				data: {
					files: [
						{ name: 'compose.yml', path: 'copy/compose.yaml', type: 'file' },
						{ name: 'compose.yml', path: 'other/compose.yml', type: 'file' }
					]
				}
			},
			'/gitops/repositories/fixture-repo/branches': {
				success: true,
				data: {
					branches: [
						{ name: 'main', isDefault: true },
						{ name: 'stable', isDefault: false }
					]
				}
			}
		}
	});
	const reviewRevision = 'a'.repeat(64);
	await page.route('**/api/agents/worker-b/gitops/compose-source/review', (route) =>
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
	let submitted: unknown;
	await page.route('**/api/agents/worker-b/gitops/compose-source', async (route) => {
		submitted = route.request().postDataJSON();
		return route.fulfill({
			json: { success: true, data: { id: contractProject.id, name: 'copy' } }
		});
	});
	await page.goto('/projects');
	await expect(page.getByRole('heading', { name: 'Projects', exact: true })).toBeVisible();
	await page.getByRole('button', { name: 'New Project', exact: true }).click();
	await page.getByRole('menuitem', { name: 'Import from Repository', exact: true }).click();
	await expect(page).toHaveURL(/\/gitops\/repositories\/import/);
	const header = page
		.locator('[data-slot="resource-detail-titlebar"]')
		.filter({ has: page.getByRole('heading', { name: 'Import projects', exact: true }) });
	await expect(
		header.getByText('Select repository resources to save as managed sources.', { exact: true })
	).toBeVisible();
	await expect(header.getByText('Total', { exact: true })).toBeVisible();
	await expect(header.getByText('Selected', { exact: true })).toBeVisible();
	await expect(header.getByText('Imported', { exact: true })).toBeVisible();
	await page.getByRole('combobox', { name: 'Git Repository' }).click();
	await page.getByRole('option', { name: 'Fixture repository' }).click();
	const repository = page.getByRole('combobox', { name: 'Git Repository', exact: true });
	const branch = page.getByRole('combobox', { name: 'Branch', exact: true });
	await expect(branch).toBeVisible();
	const [repositoryBounds, branchBounds] = await Promise.all([
		repository.boundingBox(),
		branch.boundingBox()
	]);
	expect(repositoryBounds).not.toBeNull();
	expect(branchBounds).not.toBeNull();
	expect(branchBounds!.y).toBeCloseTo(repositoryBounds!.y, 0);
	expect(branchBounds!.x).toBeGreaterThanOrEqual(repositoryBounds!.x + repositoryBounds!.width);
	await page.getByRole('combobox', { name: 'Deploy host' }).click();
	await page.getByRole('option', { name: 'Worker B', exact: true }).click();

	const search = page
		.locator('[data-table-contract="repository-import-candidates"]')
		.getByRole('textbox', { name: 'Search…', exact: true });
	await expect(page.getByRole('button', { name: 'Actions for other', exact: true })).toBeVisible();
	await search.fill('copy/compose');
	await expect(page.getByRole('button', { name: 'Actions for other', exact: true })).toHaveCount(0);
	await expect(page.getByRole('textbox', { name: 'Project name' })).toHaveValue('copy');
	await page.getByRole('button', { name: 'Actions for copy', exact: true }).click();
	await page.getByRole('menuitem', { name: 'Import', exact: true }).click();
	await expect(page.getByRole('tab', { name: 'Review projects', exact: true })).toHaveAttribute(
		'aria-selected',
		'true'
	);
	expect(submitted).toBeUndefined();
	await page.getByRole('button', { name: 'Save projects', exact: true }).click();
	await page.getByRole('link', { name: 'Imported · copy', exact: true }).click();
	await expect(page).toHaveURL(new RegExp(`/projects/${contractProject.id}/edit.*env=worker-b`));
	expect(submitted).toEqual({
		repositoryId: 'fixture-repo',
		branch: 'main',
		composePath: 'copy/compose.yaml',
		projectName: 'copy',
		reviewRevision
	});
	expect(api.mutations).toEqual([]);
});

test('a generated container draft stays unsaved until its Compose project is created', async ({
	page
}) => {
	const draft = 'services:\n  example:\n    image: busybox:1.37\n';
	const api = await installResourcePageAPI(page, {
		responses: {
			'/projects': resourcePage([]),
			'/containers': resourcePage([]),
			'/projects/directories': { success: true, data: [] },
			'/projects/tags': { success: true, data: [] },
			[`/projects/${contractProject.id}`]: {
				success: true,
				data: { ...contractProject, composeContent: draft }
			}
		}
	});
	let submitted: string | null = null;
	await page.route('**/api/agents/manager-a/projects', async (route) => {
		if (route.request().method() !== 'POST') return route.fallback();
		submitted = route.request().postData();
		await route.fulfill({ status: 201, json: { success: true, data: contractProject } });
	});
	await page.route('**/api/agents/manager-a/containers/compose', (route) =>
		route.fulfill({ json: { success: true, data: { composeContent: draft } } })
	);
	await page.goto(
		'/projects/new?fromContainers=container-contract&fromEnv=manager-a&prev=%2Fcontainers'
	);
	await expect(page.getByRole('status').filter({ hasText: 'Unsaved changes' })).toBeVisible();
	await expect(
		page.getByRole('button', { name: 'Save Compose source', exact: true })
	).toBeEnabled();
	await expect(page.getByRole('button', { name: 'Save as template', exact: true })).toHaveCount(0);
	await expect(page.locator('.cm-content:visible')).not.toBeEditable();
	await page.getByRole('button', { name: 'Save Compose source', exact: true }).click();
	await expect(page).toHaveURL(/\/containers$/);
	expect(submitted).toContain('busybox:1.37');
	expect(api.mutations).toEqual([]);
});

test('task details can retry container inspection after verification failed', async ({ page }) => {
	const responses: Record<string, unknown> = {
		'/swarm/nodes': resourcePage([contractNode]),
		'/swarm/nodes/node-contract': { success: true, data: contractNode },
		'/swarm/tasks': resourcePage([contractTasks[0]!])
	};
	await installResourcePageAPI(page, { responses });
	let available = false;
	await page.route('**/containers/container-contract', async (route) => {
		if (!route.request().url().includes('/api/')) return route.fallback();
		return available
			? route.fulfill({
					json: {
						success: true,
						data: {
							id: 'container-contract',
							name: '/contract_web.1',
							labels: { 'com.docker.swarm.task.id': 'task-running' },
							state: { running: true, status: 'running' }
						}
					}
				})
			: route.fulfill({ status: 404, json: { message: 'Container temporarily unavailable' } });
	});
	await page.goto('/swarm/tasks');
	await expect(
		page.getByRole('status').filter({ hasText: 'Container temporarily unavailable' })
	).toBeVisible();
	available = true;
	await page.getByRole('button', { name: 'Actions for contract_web.1', exact: true }).click();
	await page.getByRole('menuitem', { name: 'View Details', exact: true }).click({ timeout: 2500 });
	await expect(page).toHaveURL(/\/containers\/container-contract\?.*tab=overview/);
});

test('editing a service offers no template action', async ({ page }) => {
	const compose = [
		'services:',
		'  web:',
		'    image: nginx:alpine',
		'  sibling:',
		'    image: busybox:1.37',
		'x-hivemind:',
		'  adopted-service: original-service',
		''
	].join('\n');
	const config = { relativePath: 'files/sample.conf', content: 'Zml4dHVyZQ==' };
	const api = await installResourcePageAPI(page, {
		responses: {
			'/swarm/stacks/sample/source': {
				success: true,
				data: {
					name: 'sample',
					composePath: 'compose/compose.yaml',
					composeContent: compose,
					overrideContent:
						'services:\n  web:\n    ports: !reset []\n  sibling:\n    restart: always\n',
					files: [config]
				}
			}
		}
	});
	await page.goto('/swarm/stacks/new?fromStack=sample&env=manager-a&service=web');
	await expect(page.getByRole('button', { name: 'Save stack source', exact: true })).toBeDisabled();
	await expect(page.getByRole('button', { name: 'Save as template', exact: true })).toHaveCount(0);
	expect(api.mutations).toEqual([]);
});

for (const kind of ['compose', 'stack'] as const) {
	test(`viewing, editing and deploying a ${kind} template use dedicated workflows`, async ({
		page,
		isMobile
	}) => {
		const kindLabel = {
			compose: 'Project',
			stack: 'Swarm stack'
		}[kind];
		const template = {
			id: 'fixture-template',
			name: 'Reusable sample',
			description: '',
			kind,
			isCustom: true,
			isRemote: false,
			content: 'services:\n  web:\n    image: nginx:alpine\n',
			bundle: {
				composePath: kind === 'compose' ? undefined : 'compose/compose.yaml',
				files: [{ relativePath: 'files/sample.conf', content: 'Zml4dHVyZQ==' }]
			}
		};
		const api = await installResourcePageAPI(page, {
			responses: {
				'/templates': resourcePage([template]),
				'/templates/fixture-template/content': {
					success: true,
					data: {
						template,
						content: template.content,
						envContent: '',
						services: ['web'],
						envVariables: []
					}
				}
			}
		});
		const listTab = { compose: 'Projects', stack: 'Stacks' }[kind];
		await page.goto('/projects/templates');
		await expect(page.getByRole('tab', { name: 'Manage Registries', exact: true })).toHaveCount(0);
		await expect(page.getByRole('tab', { name: 'Services', exact: true })).toHaveCount(0);
		await page.getByRole('tab', { name: listTab, exact: true }).click();
		await expect
			.poll(() =>
				api.requests.some(
					(request) => request.path === '/templates' && request.search.kind === kind
				)
			)
			.toBe(true);
		await page
			.getByRole('link', { name: /^Reusable sample/ })
			.first()
			.click();
		await expect(page.getByText(kindLabel, { exact: true }).first()).toBeVisible();
		await expect(page.getByRole('tab', { name: 'compose.yaml', exact: true })).toHaveCount(0);
		const source = page.locator('.cm-content:visible').first();
		await expect(source).toContainText('image: nginx:alpine');
		await expect(source).toHaveAttribute('aria-readonly', 'true');
		await expect(page.getByRole('button', { name: 'Form', exact: true })).toHaveCount(0);
		if (isMobile) {
			await page.getByRole('button', { name: 'More actions', exact: true }).click();
			await page.getByRole('menuitem', { name: 'Edit', exact: true }).click();
		} else {
			await page.getByRole('button', { name: 'Edit', exact: true }).click();
		}
		await expect(page).toHaveURL(/\/projects\/templates\/fixture-template\/edit/);
		await expect(page.getByRole('button', { name: 'Save', exact: true })).toBeDisabled();
		await page
			.locator('.cm-content:visible')
			.first()
			.fill('services:\n  web:\n    image: busybox:1.37\n');
		await expect(page.getByRole('button', { name: 'Save', exact: true })).toBeEnabled();
		await page.getByRole('button', { name: 'Cancel', exact: true }).click();
		await expect(page.locator('.cm-content:visible').first()).toContainText('image: nginx:alpine');
		await page.getByRole('button', { name: 'Use Template', exact: true }).click();
		const route =
			kind === 'compose'
				? '/projects/new?templateId=fixture-template'
				: '/swarm/stacks/new?templateId=fixture-template';
		await expect(page).toHaveURL(new RegExp(route.replace('?', '\\?')));
		await expect(page.locator('.cm-content:visible').first()).toContainText('image: nginx:alpine');
		await expect(page.getByRole('status').filter({ hasText: 'Unsaved changes' })).toBeVisible();
		expect(api.mutations).toEqual([]);

		const editor = kind === 'stack' ? '/swarm/stacks/new' : '/projects/new';
		await page.goto(editor + '?env=manager-a');
		await page.getByRole('link', { name: 'Use Template', exact: true }).click();
		await page
			.getByRole('link', { name: /^Reusable sample/ })
			.first()
			.click();
		await expect(page).toHaveURL(new RegExp(editor + '\\?'));
		expect(new URL(page.url()).searchParams.get('templateId')).toBe(template.id);
		expect(new URL(page.url()).searchParams.get('env')).toBe('manager-a');
		const draft = page.locator('.cm-content[contenteditable="true"]:visible').first();
		await expect(draft).toContainText('image: nginx:alpine');
		await draft.fill('services:\n  web:\n    image: busybox:1.37\n');
		await expect(draft).toContainText('busybox:1.37');
		expect(api.mutations).toEqual([]);
	});
}

for (const [kind, url] of [
	['compose', '/projects/new'],
	['stack', '/swarm/stacks/new?env=manager-a']
] as const) {
	test(`saving a new ${kind} template leaves the draft and Docker untouched`, async ({ page }) => {
		const api = await installResourcePageAPI(page, { responses: {} });
		const saved: unknown[] = [];
		await page.route('**/api/templates', async (route) => {
			if (route.request().method() !== 'POST') return route.fallback();
			const request = route.request().postDataJSON();
			saved.push(request);
			return route.fulfill({
				status: 201,
				json: { success: true, data: { ...request, id: 'created-fixture' } }
			});
		});
		await page.goto(url);
		await page
			.locator('.cm-content:visible')
			.first()
			.fill('services:\n  web:\n    image: nginx:alpine\n');
		await page.getByRole('button', { name: 'Save as template', exact: true }).click();
		const dialog = page.getByRole('dialog', { name: 'Save as template' });
		await dialog.getByRole('textbox', { name: 'Name', exact: true }).fill('Reusable sample');
		await dialog.getByRole('button', { name: 'Save', exact: true }).click();
		await expect(dialog).toHaveCount(0);
		expect(saved).toEqual([
			expect.objectContaining({
				kind,
				name: 'Reusable sample',
				content: expect.stringContaining('nginx:alpine')
			})
		]);
		await expect(page.getByRole('status').filter({ hasText: 'Unsaved changes' })).toBeVisible();
		expect(api.mutations).toEqual([]);
	});
}

test('the Containers list can restart an existing container on a linked node with multiple visible hosts', async ({
	page
}) => {
	const container = { ...containerSummary, names: ['existing-container'], labels: {} };
	const api = await installResourcePageAPI(page, {
		environments: [
			resourceEnvironment,
			{ ...resourceEnvironment, id: 'worker-b', name: 'Worker B' }
		],
		responses: { '/containers': resourcePage([container]) }
	});
	let restarts = 0;
	await page.route(
		'**/api/agents/manager-a/containers/container-1?action=restart',
		async (route) => {
			expect(route.request().method()).toBe('POST');
			restarts += 1;
			await route.fulfill({ json: { success: true, data: {} } });
		}
	);
	await page.goto('/containers?env=manager-a');
	await page.getByRole('button', { name: 'Actions for existing-container', exact: true }).click();
	await page.getByRole('menuitem', { name: 'Restart', exact: true }).click();
	await expect.poll(() => restarts).toBe(1);
	await expect(page.getByRole('button', { name: /^create container$/i })).toHaveCount(0);
	expect(api.mutations).toEqual([]);
});

test('an adopted container opens its saved Compose editor from list and details', async ({
	page
}) => {
	const container = {
		...containerSummary,
		names: ['existing-container'],
		labels: {},
		adoptedSource: {
			projectId: contractProject.id,
			projectName: contractProject.name,
			serviceName: 'web'
		}
	};
	const project = { success: true, data: contractProject };
	const api = await installResourcePageAPI(page, {
		responses: {
			'/containers': {
				...resourcePage([container]),
				counts: {
					runningContainers: 1,
					stoppedContainers: 0,
					totalContainers: 1,
					unhealthyContainers: 0,
					updatesAvailable: 0
				}
			},
			'/containers/container-1': {
				success: true,
				data: {
					...containerInspect,
					name: 'existing-container',
					labels: {},
					adoptedSource: container.adoptedSource
				}
			},
			[`/projects/${contractProject.id}`]: project,
			[`/projects/${contractProject.id}/compose`]: project,
			[`/projects/${contractProject.id}/runtime`]: project,
			[`/projects/${contractProject.id}/updates`]: project
		}
	});
	await page.goto('/containers?env=manager-a');
	await page.getByRole('button', { name: 'Actions for existing-container', exact: true }).click();
	await expect(page.getByRole('menuitem', { name: 'Onboard Project…', exact: true })).toHaveCount(
		0
	);
	await page.getByRole('menuitem', { name: 'Edit Project', exact: true }).click();
	await expect(page).toHaveURL(/\/projects\/project-contract\/edit\?/);
	await expect(page.getByText('All changes saved', { exact: true })).toBeVisible();

	await page.goto('/containers/container-1?env=manager-a');
	await expect(page.getByRole('tab', { name: 'Compose', exact: true })).toBeVisible();
	await expect(page.getByRole('link', { name: contractProject.name, exact: true })).toBeVisible();
	await page.getByRole('button', { name: 'More actions' }).click();
	await page.getByRole('menuitem', { name: 'Edit Project', exact: true }).click();
	await expect(page).toHaveURL(/\/projects\/project-contract\/edit\?/);
	expect(api.mutations).toEqual([]);
});

test('container and stack onboarding keep the same toolbar action order', async ({ page }) => {
	const longNodeName = 'Container deploy node ' + 'long-node-name-'.repeat(16);
	const composeContent = 'services:\n  web:\n    image: busybox\n';
	await installResourcePageAPI(page, {
		environments: [
			{ ...resourceEnvironment, name: longNodeName },
			{ ...resourceEnvironment, id: 'worker-b', name: 'Secondary QA node' }
		],
		responses: {
			'/swarm/stacks/fixture/observed-compose': { success: true, data: { composeContent } },
			'/version': { success: true, data: { updateAvailable: false } }
		}
	});
	await page.route('**/api/agents/manager-a/containers/compose', (route) =>
		route.fulfill({ json: { success: true, data: { composeContent } } })
	);
	for (const [url, save] of [
		['/projects/new?fromContainers=container-1&fromEnv=manager-a', 'Save Compose source'],
		['/swarm/stacks/new?env=manager-a&adoptStack=fixture', 'Save stack source']
	] as const) {
		await page.goto(url);
		const toolbar = page.locator('[data-source-editor-actions]');
		const actions = toolbar.getByRole('button');
		await expect(actions).toHaveCount(2);
		await expect(actions.nth(0)).toHaveAccessibleName('Cancel');
		await expect(actions.nth(1)).toHaveAccessibleName(save);
		await expect(page.locator('[data-source-editor-titlebar]')).not.toContainText(longNodeName);
		const target = page.locator('[data-compose-deploy-target]');
		if (url.startsWith('/projects/')) {
			const label = target.getByText(longNodeName, { exact: true });
			await expect(label).toBeVisible();
			expect(await label.evaluate((element) => element.scrollWidth > element.clientWidth)).toBe(
				true
			);
		} else {
			await expect(target).toHaveCount(0);
		}
	}
	await page.goto('/projects/new');
	const target = page.getByRole('combobox', { name: 'Deploy to', exact: true });
	await expect(target).toBeVisible();
	expect((await target.boundingBox())!.width).toBeLessThanOrEqual(160);
	await target.click();
	await page.getByRole('option', { name: 'Secondary QA node', exact: true }).click();
	await expect(target).toHaveText('Secondary QA node');
	await expect(page.locator('[data-source-editor-titlebar]')).not.toContainText(
		'Secondary QA node'
	);
});

test('a new Compose template can switch between Form and Advanced YAML with a single draft', async ({
	page
}) => {
	await installResourcePageAPI(page, { responses: {} });
	await page.goto('/projects/templates/create');
	const files = page.getByRole('region', { name: 'Files', exact: true });
	await expect(files.getByRole('button', { name: 'compose.yaml', exact: true })).toBeVisible();
	await expect(files.getByRole('button', { name: '.env', exact: true })).toBeVisible();
	await files.getByRole('button', { name: '.env', exact: true }).click();
	await page.locator('.cm-content:visible').fill('QA_MODE=enabled');
	await files.getByRole('button', { name: 'compose.yaml', exact: true }).click();
	const editor = page.locator('.cm-content:visible').first();
	await editor.fill('services:\n  web:\n    image: nginx:alpine\n');
	await page.getByRole('button', { name: 'Form', exact: true }).click();
	const form = page.getByRole('region', { name: 'Compose form' });
	await form.getByRole('combobox', { name: 'Compose file', exact: true }).click();
	await page.getByRole('option', { name: 'web', exact: true }).click();
	await expect(form.getByText('image', { exact: true }).first()).toBeVisible();
	await page.getByRole('button', { name: 'Advanced YAML', exact: true }).click();
	await expect(editor).toContainText('image: nginx:alpine');
	await files.getByRole('button', { name: '.env', exact: true }).click();
	await expect(page.locator('.cm-content:visible')).toContainText('QA_MODE=enabled');
});

test('the build context uses the shared folder browser and keeps the selected directory', async ({
	page
}) => {
	const folders = ['apps', 'apps/web'];
	const api = await installResourcePageAPI(page, {
		responses: {
			'/builds/workspace': {
				success: true,
				data: {
					files: folders.map((path) => ({
						name: path.split('/').at(-1),
						path,
						relativePath: path,
						isDirectory: true,
						editable: true,
						isSymlink: false,
						size: 0,
						modTime: ''
					}))
				}
			}
		}
	});
	await page.goto('/images/builds?env=manager-a');
	await page.getByRole('button', { name: 'Choose folder', exact: true }).click();
	await expect(page.getByRole('dialog')).toHaveCount(0);
	await page.getByText('apps', { exact: true }).click();
	await page.getByText('web', { exact: true }).click();
	await page.getByRole('button', { name: 'Use as build context', exact: true }).click();
	await expect(page.getByRole('textbox', { name: 'Build context', exact: true })).toHaveValue(
		'/builds/apps/web'
	);
	expect(api.mutations).toEqual([]);
});

test('paused Containers offer Unpause and Kill on list and details, with Start, Stop, and Restart hidden', async ({
	page
}) => {
	const paused = { ...containerSummary, names: ['paused-container'], state: 'paused' };
	await installResourcePageAPI(page, {
		responses: {
			'/containers': resourcePage([paused]),
			'/containers/container-1': {
				success: true,
				data: {
					...containerInspect,
					state: { ...containerInspect.state, status: 'paused', running: true, paused: true }
				}
			}
		}
	});
	for (const [url, menu] of [
		['/containers?env=manager-a', 'Actions for paused-container'],
		['/containers/container-1?env=manager-a', 'More actions']
	]) {
		await page.goto(url);
		await page.getByRole('button', { name: menu, exact: true }).click();
		await expect(page.getByRole('menuitem', { name: 'Unpause', exact: true })).toBeVisible();
		await expect(page.getByRole('menuitem', { name: 'Kill', exact: true })).toBeVisible();
		await expect(page.getByRole('menuitem', { name: /^(Start|Stop|Restart|Pause)$/ })).toHaveCount(
			0
		);
		await expect(page.getByRole('button', { name: /^(Start|Stop|Restart|Pause)$/ })).toHaveCount(0);
	}
});
