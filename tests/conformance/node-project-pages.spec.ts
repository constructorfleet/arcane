import { expect, test, type Page, type TestInfo } from '@playwright/test';

import { installResourcePageAPI, resourcePage } from './fixtures/api.js';
import { containerSummary, imageSummary, networkSummary, volume } from './fixtures/docker.js';
import { expectIdentityRows, expectResourceNameIconSize } from './fixtures/icons.js';
import {
	contractNode,
	contractProject,
	contractTasks,
	contractTemplateContents,
	contractTemplateRegistry,
	contractTemplates
} from './fixtures/node-projects.js';

test.use({ baseURL: process.env.HIVEMIND_ACCEPTANCE_URL || 'http://127.0.0.1:4176' });

function responses(): Record<string, unknown> {
	return {
		'/swarm/stacks/contract-stack/source': {
			success: true,
			data: {
				name: 'contract-stack',
				composeContent: 'services:\n  contract_web:\n    image: busybox:1.37\n',
				envContent: ''
			}
		},
		'/swarm/nodes': resourcePage([contractNode]),
		'/swarm/nodes/node-contract': { success: true, data: contractNode },
		'/containers/container-contract': {
			success: true,
			data: {
				id: 'container-contract',
				name: '/contract_web.1',
				labels: { 'com.docker.swarm.task.id': 'task-running' },
				state: { running: true, status: 'running' }
			}
		},
		'/swarm/nodes/node-contract/tasks': resourcePage(contractTasks),
		'/swarm/tasks': resourcePage(
			contractTasks.filter(
				(task) => task.currentState !== 'shutdown' || task.desiredState !== 'shutdown'
			)
		),
		'/projects': resourcePage([contractProject]),
		'/projects/counts': {
			success: true,
			data: {
				runningProjects: 1,
				stoppedProjects: 0,
				totalProjects: 1,
				archivedProjects: 0,
				updatesAvailable: 0
			}
		},
		'/projects/tags': { success: true, data: contractProject.tags },
		'/projects/project-contract': { success: true, data: contractProject },
		'/projects/project-contract/compose': { success: true, data: contractProject },
		'/projects/project-contract/runtime': { success: true, data: contractProject },
		'/projects/project-contract/updates': { success: true, data: contractProject },
		'/projects/project-contract/workspace': {
			success: true,
			data: { files: [], fileTreeRevision: 'fixture', fileTreeTruncated: false }
		},
		'/templates': resourcePage(contractTemplates),
		'/templates/all': { success: true, data: contractTemplates },
		'/templates/registries': { success: true, data: [contractTemplateRegistry] },
		...Object.fromEntries(
			contractTemplateContents.map((content) => [
				`/templates/${content.template.id}/content`,
				{ success: true, data: content }
			])
		)
	};
}

async function capture(page: Page, testInfo: TestInfo, name: string) {
	if (!['desktop-light', 'mobile-dark'].includes(testInfo.project.name)) return;
	const geometry = await page.evaluate(() => ({
		width: document.documentElement.clientWidth,
		scroll: document.documentElement.scrollWidth
	}));
	expect(geometry.scroll).toBeLessThanOrEqual(geometry.width + 1);
	const path = testInfo.outputPath(name + '.png');
	await page.screenshot({ path, fullPage: true, animations: 'disabled' });
	await testInfo.attach(name, { path, contentType: 'image/png' });
}

async function expectUsableMobileHeader(page: Page, isMobile: boolean) {
	if (!isMobile) return;
	const geometry = await page
		.locator('[data-slot="resource-header-row"]')
		.first()
		.evaluate((header) => {
			const information = header.querySelector('[data-slot="resource-header-information"]');
			const actions = header.lastElementChild;
			return {
				viewport: document.documentElement.clientWidth,
				identityWidth: information?.getBoundingClientRect().width ?? 0,
				titleWidth: information?.querySelector('h1')?.getBoundingClientRect().width ?? 0,
				actionsRight: actions?.getBoundingClientRect().right ?? 0
			};
		});
	expect(geometry.identityWidth).toBeGreaterThanOrEqual(geometry.viewport * 0.7);
	expect(geometry.titleWidth).toBeGreaterThanOrEqual(96);
	expect(geometry.actionsRight).toBeLessThanOrEqual(geometry.viewport);
}

async function openRelated(page: Page) {
	const related = page.getByRole('menuitem', { name: 'Related Resources', exact: true });
	await related.hover();
	await related.focus();
	await page.keyboard.press('ArrowRight');
}

test('actual Nodes route shows colored elected roles and curated node-scoped Tasks', async ({
	page,
	isMobile
}, testInfo) => {
	const api = await installResourcePageAPI(page, { responses: responses() });
	await page.goto('/swarm/nodes');
	await expect(
		page.getByRole('link', { name: contractNode.hostname, exact: true }).first()
	).toBeVisible();
	if (!isMobile)
		await expect(
			page.locator('[data-resource-icon="node"]').filter({ visible: true }).first()
		).toBeVisible();
	await expect(
		page.getByText('Leader', { exact: true }).filter({ visible: true }).first()
	).toBeVisible();
	await expect(
		page.getByText('Leader', { exact: true }).filter({ visible: true }).first()
	).toHaveClass(/bg-mint/);
	await expect(
		page.getByText('Manager', { exact: true }).filter({ visible: true }).first()
	).toHaveClass(/bg-purple/);
	if (!isMobile) {
		await expect(page.getByRole('columnheader', { name: /Scheduling/ })).toBeVisible();
		await expect(page.getByRole('columnheader', { name: /Engine/ })).toHaveCount(0);
	}
	await expectResourceNameIconSize(page);
	await capture(page, testInfo, 'nodes-list');
	await expect(page.getByText('automation-label-value-0', { exact: true })).toHaveCount(0);
	await page
		.getByRole('button', { name: `Actions for ${contractNode.hostname}`, exact: true })
		.click();
	await expect(page.getByRole('menuitem', { name: 'View Details', exact: true })).toHaveAttribute(
		'href',
		/tab=overview/
	);
	await openRelated(page);
	await expect(page.getByRole('menuitem', { name: 'Tasks', exact: true })).toHaveAttribute(
		'href',
		/tab=tasks/
	);
	await page.getByRole('menuitem', { name: 'Tasks', exact: true }).click();
	await expect(page.getByRole('tab', { name: 'Tasks', exact: true })).toHaveAttribute(
		'aria-selected',
		'true'
	);
	await expect
		.poll(() => api.requests.some((request) => request.path === '/swarm/nodes/node-contract/tasks'))
		.toBe(true);
	await expectIdentityRows(page, {
		names: contractTasks.map((task) => task.name),
		glyph: 'md-clipboard-play'
	});
	expect(api.unknownGET).toEqual([]);
	expect(api.mutations).toEqual([]);
});

test('node row Edit labels opens its Labels tab and saves to that node', async ({ page }) => {
	await installResourcePageAPI(page, { responses: responses() });
	const key = 'automation.managed.rule.0';
	const changed = 'edited-label-value';
	let labels = { ...contractNode.labels };
	await page.route('**/api/agents/*/swarm/nodes/node-contract', async (route) => {
		if (route.request().method() === 'PATCH') {
			labels = route.request().postDataJSON().labels;
		}
		await route.fulfill({ json: { success: true, data: { ...contractNode, labels } } });
	});

	await page.goto('/swarm/nodes?env=manager-a');
	await page
		.getByRole('button', { name: `Actions for ${contractNode.hostname}`, exact: true })
		.click();
	const editLabels = page.getByRole('menuitem', { name: 'Edit Labels', exact: true });
	await expect(editLabels).toHaveAttribute('href', /tab=labels.*env=manager-a/);
	await editLabels.click();
	await expect(page.getByRole('tab', { name: 'Labels', exact: true })).toHaveAttribute(
		'aria-selected',
		'true'
	);
	await expect(page.getByText(`${key}=automation-label-value-0`, { exact: true })).toBeVisible();
	await page.getByRole('button', { name: `Edit ${key}`, exact: true }).click();
	const dialog = page.getByRole('dialog', { name: 'Edit label', exact: true });
	await dialog.getByRole('textbox', { name: 'Value', exact: true }).fill(changed);
	await dialog.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByText(`${key}=${changed}`, { exact: true })).toBeVisible();
	expect(labels).toEqual({ ...contractNode.labels, [key]: changed });
	await page.getByRole('tab', { name: 'Overview', exact: true }).click();
	await expect(page.getByText(`${key}=${changed}`, { exact: true })).toBeHidden();
});

test('node readers can view labels without editing them', async ({ page }) => {
	await installResourcePageAPI(page, {
		responses: responses(),
		permissions: ['swarm:read', 'swarm-nodes:list', 'swarm-nodes:read']
	});
	await page.goto('/swarm/nodes?env=manager-a');
	await page
		.getByRole('button', { name: `Actions for ${contractNode.hostname}`, exact: true })
		.click();
	await expect(page.getByRole('menuitem', { name: 'Edit Labels', exact: true })).toHaveCount(0);
	await page.getByRole('menuitem', { name: 'View Details', exact: true }).click();
	await page.getByRole('tab', { name: 'Labels', exact: true }).click();
	await expect(page.getByText(/automation-label-value-0$/)).toBeVisible();
	await expect(page.getByRole('button', { name: 'Add Label', exact: true })).toHaveCount(0);
	await expect(
		page.getByRole('button', { name: 'Edit automation.managed.rule.0', exact: true })
	).toHaveCount(0);
});

test('actual Tasks route keeps node plain, verifies visible containers and routes through curated actions', async ({
	page,
	isMobile
}) => {
	const mocked = responses();
	const api = await installResourcePageAPI(page, { responses: mocked });
	await page.goto('/swarm/tasks');
	await expect(
		page.getByText('contract_web.1', { exact: true }).filter({ visible: true }).first()
	).toBeVisible();
	await expectResourceNameIconSize(page);
	await expect(page.getByRole('link', { name: contractNode.hostname, exact: true })).toHaveCount(0);
	await expect(
		page
			.getByText('Container exited with status 1', { exact: true })
			.filter({ visible: true })
			.first()
	).toBeVisible();
	await expect(page.getByRole('link', { name: 'contract_web.1', exact: true })).toHaveAttribute(
		'href',
		/containers\/container-contract/
	);
	await expect(
		page.getByText('contract_web.1', { exact: true }).filter({ visible: true }).first()
	).toBeVisible();
	await expect(page.getByRole('link', { name: 'contract_web.1', exact: true })).toHaveClass(
		/text-primary-text/
	);
	await expect(page.getByRole('columnheader', { name: 'Container', exact: true })).toHaveCount(0);
	await expect(page.getByRole('button', { name: 'Verify container', exact: true })).toHaveCount(0);
	const taskLink = page.getByRole('link', { name: 'contract_web.1', exact: true });
	expect(await taskLink.evaluate((element) => getComputedStyle(element).cursor)).toBe('pointer');
	const taskRow = taskLink.locator('xpath=ancestor::tr[1]');
	if (await taskRow.count()) {
		const nodeCell = taskRow.getByRole('cell').filter({ hasText: contractNode.hostname });
		expect(['auto', 'default']).toContain(
			await nodeCell.evaluate((element) => getComputedStyle(element).cursor)
		);
	}
	if (!isMobile) {
		await expect(
			page.getByRole('columnheader', { name: 'Desired State', exact: true })
		).toHaveCount(0);
	}
	await page.getByRole('button', { name: 'Actions for contract_web.1', exact: true }).click();
	await openRelated(page);
	await expect(page.getByRole('menuitem', { name: 'View Service', exact: true })).toHaveAttribute(
		'href',
		/service-contract/
	);
	await expect(page.getByRole('menuitem', { name: 'Stack', exact: true })).toHaveAttribute(
		'href',
		/contract-stack/
	);
	await expect(page.getByRole('menuitem', { name: 'View Details', exact: true })).toHaveAttribute(
		'href',
		/containers\/container-contract/
	);
	await page.keyboard.press('Escape');
	await page.keyboard.press('Escape');
	mocked['/swarm/tasks'] = resourcePage(contractTasks);
	await page.getByRole('switch', { name: 'Show shutdown history', exact: true }).click();
	await expect
		.poll(() =>
			api.requests.some(
				(request) => request.path === '/swarm/tasks' && request.search['history'] === 'all'
			)
		)
		.toBe(true);
	await expect(
		page.getByText('contract_web.1.old', { exact: true }).filter({ visible: true }).first()
	).toBeVisible();
	expect(api.unknownGET).toEqual([]);
	expect(api.mutations).toEqual([]);
});

test('Deploy and Configuration group their respective links on desktop and mobile', async ({
	page,
	isMobile
}) => {
	const api = await installResourcePageAPI(page, { responses: responses() });
	await page.goto('/projects');
	await expect(page.getByRole('heading', { name: 'Projects', exact: true })).toBeVisible();
	if (isMobile) await page.getByRole('button', { name: 'Mobile navigation', exact: true }).click();

	const groups = isMobile
		? page.getByRole('dialog').locator('section')
		: page.locator('[data-sidebar="group"]');
	const deploy = groups.filter({ has: page.getByText('Deploy', { exact: true }) });
	const configuration = groups.filter({ has: page.getByText('Configuration', { exact: true }) });
	const swarm = groups.filter({ has: page.getByText('Swarm', { exact: true }) });
	for (const [name, path] of [
		['Projects', '/projects'],
		['Templates', '/projects/templates'],
		['Variables', '/projects/variables']
	]) {
		const link = deploy.getByRole('link', { name, exact: true });
		await expect(link).toBeVisible();
		await expect(link).toHaveAttribute('href', path);
		await expect(configuration.getByRole('link', { name, exact: true })).toHaveCount(0);
	}
	const repositories = configuration.getByRole('link', { name: 'Git Repositories', exact: true });
	await expect(repositories).toBeVisible();
	await expect(repositories).toHaveAttribute('href', '/gitops/repositories');
	await expect(deploy.getByRole('link', { name: 'Git Repositories', exact: true })).toHaveCount(0);
	if (await swarm.count()) {
		for (const name of ['Stacks', 'Services']) {
			await expect(swarm.getByRole('link', { name, exact: true })).toBeVisible();
		}
	}
	expect(api.mutations).toEqual([]);
});

test('Project details show its shared Containers table, Compose and separate Logs', async ({
	page,
	isMobile
}, testInfo) => {
	const api = await installResourcePageAPI(page, { responses: responses() });
	await page.route('**/api/agents/manager-a/containers?**', async (route) => {
		const scoped =
			new URL(route.request().url()).searchParams.get('projectId') === 'project-contract';
		const owned = {
			...containerSummary,
			id: 'compose-container',
			names: ['contract-web-1'],
			labels: {
				'com.docker.compose.project': 'contract-runtime-name',
				'com.docker.compose.service': 'web'
			}
		};
		await route.fulfill({ json: resourcePage(scoped ? [owned] : [owned, containerSummary]) });
	});
	await page.goto('/projects/project-contract?env=manager-a');
	await expect(page.getByRole('tab', { name: 'Overview', exact: true })).toHaveAttribute(
		'aria-selected',
		'true'
	);
	await expect(
		page.getByText('/srv/projects/contract-project', { exact: true }).first()
	).toBeVisible();
	await expectUsableMobileHeader(page, isMobile);
	await capture(page, testInfo, 'project-overview');
	await expect(page.getByRole('tab', { name: 'Git Backup', exact: true })).toHaveCount(0);
	await expect(page.getByRole('tab', { name: 'Configuration', exact: true })).toHaveCount(0);
	await expect(page.getByRole('tab', { name: 'Logs', exact: true })).toBeVisible();
	for (const name of ['Networks', 'Volumes', 'Configs', 'Secrets']) {
		await expect(page.getByRole('tab', { name, exact: true })).toBeVisible();
	}
	await expect(page.getByText('Configuration source', { exact: true })).toHaveCount(0);
	await page.getByRole('tab', { name: 'Deploy', exact: true }).click();
	await expect(page).toHaveURL(/tab=deploy/);
	await page.getByRole('tab', { name: 'Containers', exact: true }).click();
	await expect(page).toHaveURL(/tab=containers/);
	const row = page.getByRole('link', { name: 'contract-web-1', exact: true }).first();
	await expect(row).toHaveAttribute('href', /containers\/compose-container\?env=manager-a.*prev=/);
	await expect(page.getByRole('button', { name: 'Actions for contract-web-1' })).toBeVisible();
	await expect(
		page.getByRole('tabpanel', { name: 'Containers' }).getByText('web', { exact: true })
	).toBeVisible();
	await expect(page.getByText('observability_prometheus.1.task-1', { exact: true })).toHaveCount(0);
	await expect(page.getByRole('log')).toHaveCount(0);
	await page.goto('/projects/project-contract?env=manager-a&tab=services');
	await expect(page).toHaveURL(/tab=containers/);
	await page.goto('/projects/project-contract?env=manager-a&tab=backup');
	await expect(page).toHaveURL(/tab=overview/);
	expect(api.mutations).toEqual([]);
	expect(api.unknownGET).toEqual([]);
});

test('Project configs and secrets expose metadata and open the backing file in Compose', async ({
	page
}) => {
	const fixture = responses();
	const config = {
		name: 'settings',
		status: 'available',
		path: 'files/settings.conf',
		uses: [{ service: 'web', target: '/etc/settings.conf' }]
	};
	const secret = {
		name: 'access-token',
		status: 'available',
		path: 'secrets/token.txt',
		uses: [{ service: 'web', target: '/run/secrets/token' }]
	};
	const model = { ...contractProject, fileResources: { configs: [config], secrets: [secret] } };
	fixture['/projects/project-contract/compose'] = { success: true, data: model };
	fixture['/projects/project-contract/workspace/file'] = {
		success: true,
		data: { relativePath: secret.path, name: 'token.txt', editable: true, protected: true }
	};
	await installResourcePageAPI(page, { responses: fixture });
	await page.route('**/api/agents/manager-a/projects/project-contract/workspace?**', (route) => {
		const folder = new URL(route.request().url()).searchParams.get('path');
		const relativePath = folder ? secret.path : 'secrets';
		return route.fulfill({
			json: {
				success: true,
				data: {
					files: [
						{
							path: relativePath,
							relativePath,
							isDirectory: !folder,
							name: folder ? 'token.txt' : 'secrets',
							editable: !!folder
						}
					],
					fileTreeRevision: 'fixture',
					fileTreeTruncated: false
				}
			}
		});
	});
	await page.goto('/projects/project-contract?env=manager-a&tab=configs');
	await expect(page.getByText('/etc/settings.conf', { exact: true })).toBeVisible();
	await expect(page.getByText('files/settings.conf', { exact: true })).toBeVisible();
	await page.getByRole('tab', { name: 'Secrets', exact: true }).click();
	await expect(page.getByText('/run/secrets/token', { exact: true })).toBeVisible();
	await page.getByRole('button', { name: 'Actions for access-token', exact: true }).click();
	await page.getByRole('menuitem', { name: 'Edit', exact: true }).click();
	await expect(page).toHaveURL(/project-contract\/edit\?.*workspaceFile=secrets%2Ftoken.txt/);
	await expect(page.getByRole('button', { name: 'Reveal value', exact: true })).toBeVisible();
	await expect(page.getByRole('region', { name: 'Files', exact: true })).toHaveCount(0);
	await page.reload();
	await expect(page.getByRole('button', { name: 'Reveal value', exact: true })).toBeVisible();
});

test('actual Projects list hides path, created and user tags by default and links names to Overview', async ({
	page,
	isMobile
}) => {
	const api = await installResourcePageAPI(page, { responses: responses() });
	await page.goto('/projects');
	const name = page.getByRole('link', { name: 'contract-project', exact: true }).first();
	await expect(name).toBeVisible();
	await expectResourceNameIconSize(page);
	await expect(name).toHaveAttribute('href', /tab=overview/);
	if (!isMobile) {
		for (const title of ['Tags', 'Working Directory', 'Created']) {
			await expect(page.getByRole('columnheader', { name: title, exact: true })).toHaveCount(0);
		}
		await expect(
			page.getByRole('columnheader', { name: 'Configuration source', exact: true })
		).toHaveCount(0);
	}
	await expect(page.getByText('category-11', { exact: true })).toHaveCount(0);
	await expect(page.getByText('automation-label-value-0', { exact: true })).toHaveCount(0);
	expect(api.mutations).toEqual([]);
	expect(api.unknownGET).toEqual([]);
});

test('a discovered Project opens Overview and offers onboarding on its deploy host', async ({
	page
}) => {
	const discovered = {
		...contractProject,
		id: 'compose:camera',
		name: 'camera',
		path: '/opt/camera',
		composeContent: '',
		isDiscovered: true,
		runtimeServices: [{ name: 'camera', containerId: 'camera-container', status: 'running' }]
	};
	const api = await installResourcePageAPI(page, {
		responses: {
			...responses(),
			'/projects': resourcePage([discovered]),
			'/projects/compose:camera': { success: true, data: discovered },
			'/projects/compose:camera/compose': { success: true, data: discovered },
			'/projects/compose:camera/runtime': { success: true, data: discovered },
			'/projects/compose:camera/updates': { success: true, data: {} }
		}
	});
	await page.route('**/api/agents/manager-a/containers/compose', async (route) => {
		expect(route.request().postDataJSON()).toMatchObject({ containerIds: ['camera-container'] });
		await route.fulfill({
			json: {
				success: true,
				data: { composeContent: 'name: camera\nservices:\n  camera:\n    image: busybox\n' }
			}
		});
	});
	await page.goto('/projects');
	await page.getByRole('button', { name: 'Actions for camera', exact: true }).click();
	const menu = page.getByRole('menu');
	await expect(menu.getByRole('menuitem', { name: 'Onboard Project…', exact: true })).toBeVisible();
	await expect(menu.getByRole('menuitem', { name: 'Edit', exact: true })).toHaveCount(0);
	await expect(
		menu.getByRole('menuitem', { name: 'Deploy Saved Source', exact: true })
	).toHaveCount(0);
	await page.keyboard.press('Escape');
	await page.getByRole('link', { name: 'camera', exact: true }).click();
	await expect(page.getByRole('tab', { name: 'Overview', exact: true })).toHaveAttribute(
		'aria-selected',
		'true'
	);
	await expect(page.getByText('/opt/camera', { exact: true })).toBeVisible();
	await expect(page.getByRole('tab', { name: 'Containers', exact: true })).toBeVisible();
	await expect(page.getByRole('tab', { name: 'Deploy', exact: true })).toBeVisible();
	await page.getByRole('link', { name: 'Onboard Project…', exact: true }).click();
	await expect(page).toHaveURL(/\/projects\/new\?.*fromEnv=manager-a/);
	await expect(
		page.getByRole('button', { name: 'Save Compose source', exact: true })
	).toBeVisible();
	expect(api.mutations).toEqual([]);
});

for (const template of contractTemplates) {
	test(`actual ${template.isRemote ? 'remote' : 'local'} Template shows its overview and workspace on one read-only page`, async ({
		page,
		isMobile
	}, testInfo) => {
		const api = await installResourcePageAPI(page, { responses: responses() });
		await page.goto(`/projects/templates/${template.id}`);
		await expect(page.getByRole('region', { name: 'Overview' })).toBeVisible();
		await expect(page.getByRole('tab', { name: 'compose.yaml', exact: true })).toHaveCount(0);
		await expect(page.locator('.cm-content:visible').first()).toHaveAttribute(
			'aria-readonly',
			'true'
		);
		await expect(page.getByText(template.description, { exact: true }).first()).toBeVisible();
		await expectUsableMobileHeader(page, isMobile);
		await expect(page.getByText('Source', { exact: true }).first()).toBeVisible();
		await capture(
			page,
			testInfo,
			template.isRemote ? 'remote-template-overview' : 'local-template-overview'
		);
		expect(api.mutations).toEqual([]);
		expect(api.unknownGET).toEqual([]);
	});
}

test('actual Templates use resource tabs and keep categories bounded', async ({ page }) => {
	const api = await installResourcePageAPI(page, { responses: responses() });
	await page.goto('/projects/templates?tab=compose');
	await expect(page.getByRole('tab', { name: 'Projects', exact: true })).toHaveAttribute(
		'aria-selected',
		'true'
	);
	await expect(page.getByRole('tab', { name: 'Manage Registries', exact: true })).toHaveCount(0);
	await expect(page.getByText('Local contract template', { exact: true }).first()).toBeVisible();
	await expect(page.getByText('category-11', { exact: true })).toHaveCount(0);
	await page
		.getByRole('button', { name: 'Actions for Local contract template', exact: true })
		.click();
	await expect(page.getByRole('menuitem', { name: 'View Details', exact: true })).toHaveAttribute(
		'href',
		/\/projects\/templates\//
	);
	await page.keyboard.press('Escape');
	await page.getByRole('tab', { name: 'Stacks', exact: true }).click();
	await expect
		.poll(() => api.requests.some((r) => r.path === '/templates' && r.search.kind === 'stack'))
		.toBe(true);
	await page.getByRole('button', { name: 'New Template', exact: true }).click();
	await expect(page).toHaveURL(/\/templates\/create\?kind=stack/);
	await expect(page.getByRole('combobox', { name: 'Template type', exact: true })).toHaveValue(
		'stack'
	);
	expect(api.mutations).toEqual([]);
});

test('actual task container navigation requires observation and rechecks a stopped target without leaving context', async ({
	page,
	isMobile
}) => {
	const mocked = responses();
	mocked['/containers/container-contract'] = {
		success: true,
		data: {
			id: 'container-contract',
			labels: { 'com.docker.swarm.task.id': 'task-running' },
			state: { running: true, status: 'running' }
		}
	};
	const api = await installResourcePageAPI(page, { responses: mocked });
	await page.goto('/swarm/tasks');
	await expect(page.getByRole('link', { name: 'contract_web.1', exact: true })).toBeVisible();
	expect(
		api.requests.filter((request) => request.path === '/containers/container-contract')
	).toHaveLength(1);
	await page.getByRole('button', { name: 'Actions for contract_web.1', exact: true }).click();
	await expect(page.getByRole('menuitem', { name: 'View Details', exact: true })).toBeVisible();
	mocked['/containers/container-contract'] = {
		success: true,
		data: {
			id: 'container-contract',
			labels: { 'com.docker.swarm.task.id': 'task-running' },
			state: { running: false, status: 'exited' }
		}
	};
	await page.getByRole('menuitem', { name: 'View Details', exact: true }).click();
	await expect(
		page
			.getByRole('status')
			.filter({ hasText: 'Container is not running or is no longer available' })
			.filter({ visible: true })
	).toBeVisible();
	await expect(page.getByRole('link', { name: 'contract_web.1', exact: true })).toHaveCount(0);
	const unavailableRow = isMobile
		? page.locator('[data-slot="resource-card"]').filter({ hasText: 'contract_web.1' }).first()
		: page.getByRole('row').filter({ hasText: 'contract_web.1' }).first();
	await expect(unavailableRow.locator('[data-table-identity]')).toHaveCount(1);
	await expect(unavailableRow.locator('svg.resource-name-icon')).toHaveCount(1);
	await expect(unavailableRow.locator('[title="contract_web.1"]')).toHaveClass(/text-warning\/75/);
	await expect(
		unavailableRow.locator('[data-resource-icon="task"] [data-identity-status]')
	).toHaveAttribute('data-identity-status', 'green');

	expect(
		api.requests.filter((request) => request.path === '/containers/container-contract').length
	).toBeGreaterThanOrEqual(2);
	await expect(page).toHaveURL(/\/swarm\/tasks$/);
	await expect(page.getByRole('button', { name: 'View Container', exact: true })).toHaveCount(0);
	expect(api.unknownGET).toEqual([]);
	expect(api.mutations).toEqual([]);
});

for (const [resource, name, glyph] of [
	['containers', containerSummary.names[0]!.replace(/^\//, ''), 'oct-container'],
	['networks', networkSummary.name, 'md-graph'],
	['images', imageSummary.repoTags![0]!, 'md-cube-scan'],
	['volumes', volume.name, 'md-harddisk']
] as const) {
	test(`Node local ${resource} validates every scoped resource name row`, async ({ page }) => {
		const mocked = responses();
		mocked['/containers'] = resourcePage([containerSummary]);
		mocked['/images'] = resourcePage([imageSummary]);
		mocked['/networks'] = resourcePage([{ ...networkSummary, nodeId: contractNode.id }]);
		mocked['/volumes'] = resourcePage([{ ...volume, nodeId: contractNode.id }]);
		await installResourcePageAPI(page, { responses: mocked });
		await page.goto('/swarm/nodes/node-contract?env=manager-a&tab=resources&resource=' + resource);
		await expectIdentityRows(page, { names: [name], glyph, linked: true });
	});
}

test('a saved Project has one clear deploy action in its editor', async ({ page }) => {
	const api = await installResourcePageAPI(page, { responses: responses() });
	const operations: string[] = [];
	let failSave = true;
	await page.route('**/api/agents/manager-a/projects/project-contract', async (route) => {
		if (route.request().method() !== 'PATCH') return route.fallback();
		operations.push('save');
		return failSave
			? route.fulfill({ status: 409, json: { detail: 'Workload save conflict' } })
			: route.fulfill({
					json: { success: true, data: { ...contractProject, ...route.request().postDataJSON() } }
				});
	});
	await page.route(
		'**/api/agents/manager-a/projects/project-contract/deploy?action=up',
		(route) => {
			operations.push('deploy');
			return route.fulfill({ contentType: 'application/x-ndjson', body: '{"done":true}\n' });
		}
	);
	await page.goto('/projects/project-contract/edit?env=manager-a');
	const deploy = page.getByRole('button', { name: 'Deploy Saved Source', exact: true });
	await expect(deploy).toBeEnabled();
	for (const name of ['Up', 'Redeploy', 'More actions']) {
		await expect(page.getByRole('button', { name, exact: true })).toHaveCount(0);
	}
	await expect(page.getByText('All changes saved', { exact: true })).toBeVisible();
	await deploy.click();
	await expect.poll(() => operations).toEqual(['deploy']);

	await page
		.locator('.cm-content[contenteditable="true"]:visible')
		.first()
		.fill('services:\n  web:\n    image: nginx:alpine\n');
	const saveAndDeploy = page
		.locator('button[data-action=deploy]')
		.and(page.getByRole('button', { name: 'Save & Deploy', exact: true }));
	await saveAndDeploy.click();
	await page
		.getByRole('dialog')
		.getByRole('button', { name: 'Save & Deploy', exact: true })
		.click();
	await expect(page.getByText('Workload save conflict')).toBeVisible();
	expect(operations).toEqual(['deploy', 'save']);

	failSave = false;
	await saveAndDeploy.click();
	await page
		.getByRole('dialog')
		.getByRole('button', { name: 'Save & Deploy', exact: true })
		.click();
	await expect.poll(() => operations).toEqual(['deploy', 'save', 'save', 'deploy']);
	expect(api.mutations).toEqual([]);
});

test('main desktop shortcuts advertise and open the Swarm destinations', async ({
	page,
	isMobile
}) => {
	test.skip(isMobile, 'Navigation shortcuts are desktop-only');
	await installResourcePageAPI(page, {
		responses: {
			...responses(),
			'/swarm/stacks': resourcePage([]),
			'/swarm/services': resourcePage([])
		}
	});
	await page.goto('/projects');
	for (const [name, key, path] of [
		['Stacks', 'S', '/swarm/stacks'],
		['Services', 'V', '/swarm/services']
	]) {
		await page.getByRole('link', { name, exact: true }).hover();
		await expect(
			page.locator('[data-slot="tooltip-content"]').getByText(key, { exact: true })
		).toBeVisible();
		await page.keyboard.press(`Alt+Shift+${key}`);
		await expect(page).toHaveURL(new RegExp(`${path}$`));
	}
});

for (const returningBrowser of [false, true]) {
	test(`mobile dock pins the five operational links (returning browser: ${returningBrowser})`, async ({
		page,
		isMobile
	}) => {
		test.skip(!isMobile, 'The dock is mobile-only');
		await page.setViewportSize({ width: 320, height: 740 });
		if (returningBrowser) {
			await page.addInitScript(() =>
				localStorage.setItem(
					'mobile-nav-settings',
					JSON.stringify({
						pinnedItems: ['/dashboard', '/projects', '/containers', '/images'],
						showLabels: true
					})
				)
			);
		}
		await installResourcePageAPI(page, {
			responses: { ...responses(), '/swarm/stacks': resourcePage([]) }
		});
		await page.goto('/projects');
		const dock = page.getByTestId('mobile-floating-nav');
		await expect(dock.getByRole('link')).toHaveText([
			'Dashboard',
			'Stacks',
			'Services',
			'Projects',
			'Containers'
		]);
		await expect(dock.getByTestId('mobile-nav-open')).toHaveCount(1);
		for (const item of await dock.getByRole('link').all()) {
			await expect(item).toBeInViewport({ ratio: 1 });
			expect(
				await item.locator('span').evaluate((label) => label.scrollWidth <= label.clientWidth + 1)
			).toBe(true);
		}
		await dock.getByRole('link', { name: 'Stacks', exact: true }).click();
		await expect(page).toHaveURL(/\/swarm\/stacks$/);
		await expect(dock.getByRole('link', { name: 'Stacks', exact: true })).toHaveAttribute(
			'aria-current',
			'page'
		);
	});
}

test('verified resource inventories omit Refresh and Updates keeps its explicit check', async ({
	page,
	isMobile
}) => {
	await installResourcePageAPI(page, {
		responses: {
			...responses(),
			'/containers': resourcePage([]),
			'/networks': resourcePage([]),
			'/volumes': resourcePage([]),
			'/swarm/stacks': resourcePage([]),
			'/swarm/services': resourcePage([])
		}
	});
	for (const path of ['/containers', '/networks', '/volumes', '/swarm/stacks', '/swarm/services']) {
		await page.goto(path);
		await expect(page.getByRole('main').getByRole('heading', { level: 1 })).toBeVisible();
		await expect(page.getByRole('button', { name: 'Refresh', exact: true })).toHaveCount(0);
	}
	await page.goto('/updates');
	if (isMobile) {
		await page.getByRole('main').getByRole('button', { name: 'More actions', exact: true }).click();
		await expect(page.getByRole('menuitem', { name: 'Check Updates', exact: true })).toBeVisible();
	} else {
		await expect(page.getByRole('button', { name: 'Check Updates', exact: true })).toBeVisible();
	}
});

for (const status of ['running', 'stopped'] as const) {
	test(`saved ${status} Project has matching lifecycle actions on list and details`, async ({
		page
	}) => {
		const project = { ...contractProject, status };
		const api = await installResourcePageAPI(page, {
			responses: {
				...responses(),
				'/projects': resourcePage([project]),
				'/projects/project-contract': { success: true, data: project },
				'/projects/project-contract/compose': { success: true, data: project },
				'/projects/project-contract/runtime': { success: true, data: project }
			}
		});
		await page.goto('/projects?env=manager-a');
		await page.getByRole('button', { name: 'Actions for contract-project', exact: true }).click();
		const menu = page.getByRole('menu');
		await expect(menu.getByRole('menuitem', { name: 'Edit Project', exact: true })).toBeVisible();

		async function expectLifecycle() {
			await expect(
				menu.getByRole('menuitem', { name: 'Deploy Saved Source', exact: true })
			).toBeVisible();
			await expect(menu.getByRole('menuitem', { name: 'Delete', exact: true })).toBeVisible();
			for (const name of ['Down', 'Pull & Redeploy']) {
				await expect(menu.getByRole('menuitem', { name, exact: true })).toHaveCount(
					status === 'running' ? 1 : 0
				);
			}
			await expect(
				menu.getByRole('menuitem', { name: /^(Restart|Archive|Build|Destroy)$/ })
			).toHaveCount(0);
		}

		await expectLifecycle();
		await page.goto('/projects/project-contract?env=manager-a&tab=overview');
		await expect(page.getByRole('link', { name: 'Edit Project', exact: true })).toBeVisible();
		await page.getByRole('button', { name: 'More actions', exact: true }).click();
		await expectLifecycle();
		expect(api.mutations).toEqual([]);
	});
}

test('Edit Project opens the saved workspace immediately and Back returns to the previous detail tab', async ({
	page
}) => {
	const api = await installResourcePageAPI(page, { responses: responses() });
	await page.goto('/projects/project-contract?env=manager-a&tab=deploy');
	await expect(page.getByRole('tab', { name: 'Compose', exact: true })).toHaveCount(0);
	await page.getByRole('link', { name: 'Edit Project', exact: true }).click();
	await expect(page).toHaveURL(/\/projects\/project-contract\/edit\?/);
	await expect(page.getByRole('tab', { name: 'Overview', exact: true })).toHaveCount(0);
	await expect(page.locator('.cm-content[contenteditable="true"]:visible').first()).toContainText(
		'image: nginx:alpine'
	);
	await expect(page.getByRole('button', { name: 'Save', exact: true })).toBeDisabled();
	await page.getByRole('link', { name: 'Back to Project', exact: true }).click();
	await expect(page.getByRole('tab', { name: 'Deploy', exact: true })).toHaveAttribute(
		'aria-selected',
		'true'
	);
	await expect(page.getByRole('tab', { name: 'Compose', exact: true })).toHaveCount(0);
	expect(api.mutations).toEqual([]);
});
