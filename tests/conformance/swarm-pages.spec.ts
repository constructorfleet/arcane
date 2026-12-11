import AxeBuilder from '@axe-core/playwright';
import { expect, test } from '@playwright/test';

import { installResourcePageAPI, resourcePage } from './fixtures/api.js';
import { expectIdentityRows, expectResourceNameIconSize } from './fixtures/icons.js';
import { containerInspect, containerSummary, networkSummary, volume } from './fixtures/docker.js';
import { contractNode } from './fixtures/node-projects.js';
import {
	config,
	runtimeTask,
	secret,
	serviceInspect,
	serviceSummary,
	stackInspect,
	stackSource,
	stackSummary
} from './fixtures/swarm.js';

test.use({ baseURL: process.env.HIVEMIND_ACCEPTANCE_URL || 'http://127.0.0.1:4176' });

function responses(): Record<string, unknown> {
	return {
		'/swarm/status': {
			success: true,
			data: { enabled: true, clusterId: 'cluster-1', controlAvailable: true }
		},
		'/swarm/tasks': resourcePage([runtimeTask]),
		'/containers/container-1': { success: true, data: containerInspect },
		'/swarm/stacks': resourcePage([stackSummary]),
		'/swarm/stacks/observability': { success: true, data: stackInspect },
		'/swarm/stacks/observability/source': { success: true, data: stackSource },
		'/swarm/stacks/observability/continuous-deployment': {
			success: true,
			data: { configured: false, enabled: false, intervalMinutes: 1, resolveImage: 'always' }
		},
		'/swarm/stacks/observability/services': resourcePage([serviceSummary]),
		'/swarm/stacks/observability/tasks': resourcePage([runtimeTask]),
		'/swarm/services': resourcePage([serviceSummary]),
		'/swarm/services/service-1': { success: true, data: serviceInspect },
		'/swarm/services/service-1/tasks': resourcePage([runtimeTask]),
		'/swarm/secrets': resourcePage([secret]),
		'/swarm/secrets/secret-1': { success: true, data: secret },
		'/swarm/configs': resourcePage([config]),
		'/swarm/configs/config-1': { success: true, data: config },
		'/networks': resourcePage([networkSummary]),
		'/volumes': resourcePage([volume]),
		'/swarm/nodes': resourcePage([
			{
				...contractNode,
				id: 'node-1',
				hostname: 'QA node',
				agent: { ...contractNode.agent, reportedNodeId: 'node-1' }
			}
		]),
		'/swarm/nodes/node-1': {
			success: true,
			data: {
				...contractNode,
				id: 'node-1',
				hostname: 'QA node',
				agent: { ...contractNode.agent, reportedNodeId: 'node-1' }
			}
		}
	};
}

async function assertReadableLinks(page: import('@playwright/test').Page) {
	const results = await new AxeBuilder({ page })
		.include('main a')
		.withRules(['color-contrast'])
		.analyze();
	expect(results.violations).toEqual([]);
	for (const heading of await page.getByRole('columnheader').all()) {
		const bounds = await heading.boundingBox();
		if (bounds) {
			expect(bounds.x).toBeGreaterThanOrEqual(0);
			expect(bounds.x + bounds.width).toBeLessThanOrEqual(page.viewportSize()!.width + 1);
		}
	}
}

test('a failed detail module offers to reopen the same resource in a fresh tab', async ({
	page
}) => {
	await installResourcePageAPI(page, { responses: responses() });
	await page.goto('/swarm/stacks/observability?env=manager-a&tab=secrets');
	const link = page.getByRole('link', { name: secret.spec.Name, exact: true }).first();
	await expect(link).toBeVisible();
	const destination = await link.getAttribute('href');
	await page.route('**/_app/immutable/nodes/*.js', (route) => route.abort('failed'));
	await link.click();
	const reopen = page.getByRole('link', { name: 'Open this page in a new tab', exact: true });
	await expect(reopen).toBeVisible();
	await expect(reopen).toHaveAttribute('target', '_blank');
	await expect(reopen).toHaveAttribute('href', new URL(destination!, page.url()).href);
});

test('actual Stack opens an accessible Overview with every resource tab', async ({ page }) => {
	const api = await installResourcePageAPI(page, { responses: responses() });
	await page.goto('/swarm/stacks/observability?env=manager-a');
	await expect(page.getByRole('tab', { name: 'Overview', exact: true })).toHaveAttribute(
		'aria-selected',
		'true'
	);
	for (const name of ['Deploy', 'Services', 'Tasks', 'Networks', 'Volumes', 'Secrets', 'Configs']) {
		await expect(page.getByRole('tab', { name, exact: true })).toBeVisible();
	}
	await test.info().attach('Stack Overview', {
		body: await page.screenshot({ animations: 'disabled' }),
		contentType: 'image/png'
	});
	await assertReadableLinks(page);
	const header = page.getByRole('region', { name: 'Resource information', exact: true });
	await expect(header).toBeVisible();
	const viewport = page.viewportSize()!;
	const bounds = await header.boundingBox();
	expect(bounds).not.toBeNull();
	expect(bounds!.x).toBeGreaterThanOrEqual(0);
	expect(bounds!.x + bounds!.width).toBeLessThanOrEqual(viewport.width + 1);
	expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(
		viewport.width
	);
	await expect(header.getByText('Namespace', { exact: true })).toHaveCount(0);
	expect(api.unknownGET).toEqual([]);
	expect(api.mutations).toEqual([]);
});

for (const [tab, name, glyph, path, id] of [
	['Services', 'prometheus', 'fa-cubes', null, null],
	['Tasks', runtimeTask.name, 'md-clipboard-play', null, null],
	['Networks', networkSummary.name, 'md-graph', '/networks', null],
	['Volumes', volume.name, 'md-harddisk', '/volumes', null],
	['Secrets', secret.spec.Name, 'md-file-lock', '/swarm/secrets', 'secret-1'],
	['Configs', config.spec.Name, 'md-file-cog', '/swarm/configs', 'config-1']
] as const) {
	test(`actual Stack ${tab} lists only scoped resources using the shared rows`, async ({
		page
	}) => {
		const api = await installResourcePageAPI(page, { responses: responses() });
		await page.goto('/swarm/stacks/observability?env=manager-a');
		await page.getByRole('tab', { name: tab, exact: true }).click();
		await expect(
			page.getByText(name, { exact: true }).filter({ visible: true }).first()
		).toBeVisible();
		await expectIdentityRows(page, { names: [name], glyph, linked: true });
		if (path) {
			await assertReadableLinks(page);
			expect(api.requests.some((request) => request.path === path)).toBe(true);
		}
		if (id) {
			expect(
				api.requests.some(
					(request) =>
						request.path === path &&
						request.search['ids'] === id &&
						request.search['stackName'] === 'observability'
				)
			).toBe(true);
		}
		expect(api.unknownGET).toEqual([]);
		expect(api.mutations).toEqual([]);
	});
}

test('actual Service Overview links its owning Stack and scopes Secrets and Configs by exact reference IDs', async ({
	page
}) => {
	const api = await installResourcePageAPI(page, { responses: responses() });
	await page.goto('/swarm/services/service-1?env=manager-a');
	await expect(page.getByRole('tab', { name: 'Overview', exact: true })).toHaveAttribute(
		'aria-selected',
		'true'
	);
	await expect(
		page.getByRole('link', { name: 'observability', exact: true }).first()
	).toHaveAttribute('href', /swarm\/stacks\/observability/);
	for (const [tab, path, id, name] of [
		['Secrets', '/swarm/secrets', secret.id, secret.spec.Name],
		['Configs', '/swarm/configs', config.id, config.spec.Name]
	]) {
		await page.getByRole('tab', { name: tab, exact: true }).click();
		await expect(page.getByRole('link', { name, exact: true }).first()).toBeVisible();
		expect(
			api.requests.some((request) => request.path === path && request.search['ids'] === id)
		).toBe(true);
	}
	expect(api.unknownGET).toEqual([]);
	expect(api.mutations).toEqual([]);
});

for (const [kind, item, filter] of [
	['secrets', secret, 'secretId'],
	['configs', config, 'configId']
] as const) {
	test(`actual ${kind} lists omit labels and detail Overview exposes metadata with exact used-by Services`, async ({
		page,
		isMobile
	}) => {
		const api = await installResourcePageAPI(page, { responses: responses() });
		await page.goto(`/swarm/${kind}`);
		await expect(
			page.getByRole('link', { name: item.spec.Name, exact: true }).first()
		).toBeVisible();
		await expectResourceNameIconSize(page);
		if (!isMobile)
			await expect(page.getByRole('columnheader', { name: 'Labels', exact: true })).toHaveCount(0);
		await expect(page.getByText('automation-label-value-0', { exact: true })).toHaveCount(0);
		await page.getByRole('link', { name: item.spec.Name, exact: true }).first().click();
		await expect(page.getByRole('tab', { name: 'Overview', exact: true })).toHaveAttribute(
			'aria-selected',
			'true'
		);
		await expect(
			page.getByText(item.id, { exact: true }).filter({ visible: true }).first()
		).toBeVisible();
		await page.getByRole('tab', { name: 'Services', exact: true }).click();
		await expect(
			page.getByText('prometheus', { exact: true }).filter({ visible: true }).first()
		).toBeVisible();
		await expectIdentityRows(page, { names: ['prometheus'], glyph: 'fa-cubes', linked: true });
		expect(
			api.requests.some(
				(request) => request.path === '/swarm/services' && request.search[filter] === item.id
			)
		).toBe(true);
		expect(api.unknownGET).toEqual([]);
		expect(api.mutations).toEqual([]);
	});
}

test('actual Stack Overview preserves unavailable task counts instead of inventing zero', async ({
	page
}) => {
	const mocked = responses();
	mocked['/swarm/stacks/observability'] = {
		success: true,
		data: { ...stackInspect, runningTasks: null, desiredTasks: null }
	};
	const api = await installResourcePageAPI(page, { responses: mocked });
	await page.goto('/swarm/stacks/observability?env=manager-a');
	await expect(page.getByRole('tab', { name: 'Overview', exact: true })).toHaveAttribute(
		'aria-selected',
		'true'
	);
	await expect(page.getByRole('link', { name: /Unavailable/, exact: false })).toBeVisible();
	await expect(page.getByRole('link', { name: '0 / 0', exact: true })).toHaveCount(0);
	expect(api.mutations).toEqual([]);
});

test('actual Stack metadata scopes warn when older service summaries omit reference observations', async ({
	page
}) => {
	const mocked = responses();
	const { secrets: _secrets, configs: _configs, ...unobserved } = serviceSummary;
	mocked['/swarm/stacks/observability/services'] = resourcePage([unobserved]);
	const api = await installResourcePageAPI(page, { responses: mocked });
	await page.goto('/swarm/stacks/observability?env=manager-a&tab=secrets');
	await expect(page.getByRole('tab', { name: 'Secrets', exact: true })).toHaveAttribute(
		'aria-selected',
		'true'
	);
	await expect(page.getByRole('alert').filter({ hasText: 'Unavailable' })).toBeVisible();
	expect(api.mutations).toEqual([]);
});

for (const path of ['/swarm/services', '/swarm/stacks']) {
	test(`actual ${path} list uses the shared resource name icon size`, async ({ page }) => {
		await installResourcePageAPI(page, { responses: responses() });
		await page.goto(path);
		await expectResourceNameIconSize(page);
	});
}

for (const [tab, name, glyph, linked] of [
	['tasks', runtimeTask.name, 'md-clipboard-play', true],
	['network', networkSummary.name, 'md-graph', true],
	['storage', volume.name, 'md-harddisk', true],
	['secrets', secret.spec.Name, 'md-file-lock', true],
	['configs', config.spec.Name, 'md-file-cog', true]
] as const) {
	test(`Service ${tab} tab enforces every name row icon and shared navigation`, async ({
		page
	}) => {
		await installResourcePageAPI(page, { responses: responses() });
		await page.goto('/swarm/services/service-1?env=manager-a&tab=' + tab);
		await expectIdentityRows(page, { names: [name], glyph, linked });
	});
}

test('standalone service onboarding saves Compose without updating the running service', async ({
	page
}) => {
	const name = 'standalone';
	const id = 'service-1';
	const constraint = 'node.labels.media.has-gpu == true';
	const fixture = structuredClone(serviceInspect);
	fixture.spec['Name'] = name;
	fixture.spec['Labels'] = {};
	const taskTemplate = fixture.spec['TaskTemplate'] as Record<string, unknown>;
	taskTemplate['Placement'] = { Constraints: [constraint] };
	(taskTemplate['ContainerSpec'] as Record<string, unknown>)['Env'] = [
		'DB_PASSWORD=fixture-secret'
	];

	const api = await installResourcePageAPI(page, {
		responses: { ...responses(), '/swarm/services/service-1': { success: true, data: fixture } }
	});
	let saved: typeof stackSource | undefined;
	await page.route(
		/\/api\/agents\/manager-a\/swarm\/stacks\/standalone\/source(?:\?.*)?$/,
		async (route) => {
			if (route.request().method() === 'POST') {
				expect(new URL(route.request().url()).searchParams.get('serviceSource')).toBe('true');
				saved = { name, serviceSource: true, ...route.request().postDataJSON() };
			}
			return saved
				? route.fulfill({ json: { success: true, data: saved } })
				: route.fulfill({ status: 404, json: { message: 'No saved Compose source' } });
		}
	);
	await page.route(
		'**/api/agents/manager-a/swarm/stacks/standalone/observed-compose?*',
		async (route) => {
			expect(new URL(route.request().url()).searchParams.get('serviceId')).toBe(id);
			const composeContent = [
				'services:',
				'  standalone:',
				'    image: busybox:1.37',
				'    deploy:',
				'      placement:',
				'        constraints:',
				'          - ' + constraint,
				'x-hivemind:',
				'  adopted-service: ' + id,
				''
			].join('\n');
			await route.fulfill({ json: { success: true, data: { composeContent } } });
		}
	);
	await page.route('**/api/agents/manager-a/swarm/stacks/standalone', (route) =>
		route.fulfill({
			json: { success: true, data: { ...stackInspect, name, id: name, hasSource: true } }
		})
	);
	await page.goto('/swarm/services/service-1?env=manager-a&tab=inspect');
	const inspect = page.getByRole('tabpanel', { name: 'Inspect' });
	const code = inspect.locator('.cm-content');
	await expect(code).toBeVisible();
	await expect(code).not.toBeEditable();
	await page.context().grantPermissions(['clipboard-read', 'clipboard-write']);
	const copy = inspect.getByRole('button', { name: /Copy JSON/ });
	await copy.click();
	const clipboard = () => page.evaluate(() => navigator.clipboard.readText());
	await expect.poll(clipboard).toContain(constraint);
	await expect.poll(clipboard).toContain('DB_PASSWORD=********');
	await expect.poll(clipboard).not.toContain('fixture-secret');
	await inspect.getByRole('button', { name: 'Show', exact: true }).click();
	await copy.click();
	await expect.poll(clipboard).toContain('DB_PASSWORD=fixture-secret');
	await inspect.getByRole('button', { name: 'Hide', exact: true }).click();
	await page.getByRole('button', { name: 'Onboard Service…', exact: true }).click();
	await expect(page).toHaveURL(/fromService=service-1/);
	await expect(page.locator('.cm-content:visible')).toContainText('image: busybox:1.37');
	await expect(page.getByRole('dialog')).toHaveCount(0);
	await page.getByRole('button', { name: 'Save Compose source', exact: true }).last().click();
	await expect(page).toHaveURL(/swarm\/services\/service-1.*tab=inspect/);
	expect(saved?.composeContent).toContain('adopted-service: service-1');
	expect(saved?.composeContent).toContain(constraint);
	expect(api.mutations).toEqual([]);

	await page.goto('/swarm/services/service-1?env=manager-a');
	await page.getByRole('button', { name: 'Edit Service', exact: true }).click();
	await expect(page).toHaveURL(/fromStack=standalone/);
	await expect(page.locator('.cm-content:visible')).toContainText('image: busybox:1.37');
});

test('Compose editor opens service list actions on the first try for discovered and saved stacks', async ({
	page,
	isMobile
}) => {
	test.skip(isMobile, 'This covers the desktop service table action sequence');
	const discovered = {
		...serviceSummary,
		id: 'service-2',
		name: 'discovered_demo',
		stackName: 'discovered'
	};
	await installResourcePageAPI(page, {
		responses: {
			...responses(),
			'/swarm/services': resourcePage([serviceSummary, discovered]),
			'/swarm/services/service-2': {
				success: true,
				data: {
					...serviceInspect,
					id: discovered.id,
					name: discovered.name,
					spec: {
						...serviceInspect.spec,
						Name: discovered.name,
						Labels: { 'com.docker.stack.namespace': discovered.stackName }
					}
				}
			},
			'/swarm/stacks/discovered/observed-compose': {
				success: true,
				data: { composeContent: 'services:\n  demo:\n    image: busybox:1.37\n' }
			}
		}
	});
	await page.route('**/api/agents/manager-a/swarm/stacks/discovered/source', (route) =>
		route.fulfill({ status: 404, json: { message: 'No saved Compose source' } })
	);
	await page.goto('/swarm/services?env=manager-a');
	await page.getByRole('button', { name: 'Actions for discovered_demo', exact: true }).click();
	await page.getByRole('menuitem', { name: 'Onboard Stack…', exact: true }).click();
	await expect(page).toHaveURL(/adoptStack=discovered/);
	await expect(page).not.toHaveURL(/[?&]service=/);
	await expect(page.locator('.cm-content:visible')).not.toBeEditable();
	await expect(page.locator('.cm-content:visible')).toContainText('image: busybox:1.37');
	await expect(page.locator('a[href="/swarm/services"][data-active="true"]')).toBeVisible();
	await page.getByRole('link', { name: /^Back(?: to .+)?$/ }).click();
	await expect(page).toHaveURL(/\/swarm\/services\?env=manager-a/);
	await page
		.getByRole('button', { name: 'Actions for observability_prometheus', exact: true })
		.click();
	await page.getByRole('menuitem', { name: 'Edit Service', exact: true }).click();
	await expect(page).toHaveURL(/fromStack=observability/);
	await expect(page.locator('.cm-content:visible')).toContainText(
		'registry.example.test/observability/prometheus:3.0'
	);
});

test('a Swarm task opens onboarding for its stack and only edits the owning service after save', async ({
	page
}) => {
	const observedCompose =
		'services:\n  prometheus:\n    image: busybox:1.37\n  sidecar:\n    image: busybox:1.37\n';
	await installResourcePageAPI(page, {
		responses: {
			...responses(),
			'/containers': resourcePage([containerSummary]),
			'/swarm/stacks/observability/observed-compose': {
				success: true,
				data: { composeContent: observedCompose }
			}
		}
	});
	let saved = false;
	await page.route('**/swarm/stacks/observability/source', async (route) => {
		if (route.request().method() === 'POST') {
			expect(route.request().postDataJSON().composeContent).toBe(observedCompose);
			saved = true;
		}
		return saved
			? route.fulfill({
					json: { success: true, data: { ...stackSource, composeContent: observedCompose } }
				})
			: route.fulfill({ status: 404, json: { detail: 'Source not found' } });
	});

	const detail = '/containers/container-1?env=manager-a';
	await page.goto('/swarm/tasks?env=manager-a');
	await page.getByRole('button', { name: `Actions for ${runtimeTask.name}`, exact: true }).click();
	await expect(page.getByRole('menuitem', { name: 'Onboard Stack…', exact: true })).toBeVisible();

	await page.goto(detail);
	await page.getByRole('button', { name: 'More actions' }).click();
	await expect(
		page.getByRole('menuitem', { name: 'Edit Owning Service', exact: true })
	).toHaveCount(0);
	await expect(page.getByRole('menuitem', { name: 'Onboard Stack…', exact: true })).toBeVisible();
	await page.goto('/containers/container-1/edit?env=manager-a');
	await expect(page).toHaveURL(/adoptStack=observability/);
	await expect(page).not.toHaveURL(/[?&]service=/);
	await expect(page.locator('.cm-content:visible')).toContainText('sidecar:');
	await expect(page.locator('.cm-content:visible')).not.toBeEditable();
	await page.getByRole('button', { name: 'Save stack source', exact: true }).click();
	await expect(page).toHaveURL(/\/containers\/container-1\?env=manager-a/);
	await page.getByRole('button', { name: 'More actions' }).click();
	await page.getByRole('menuitem', { name: 'Edit Owning Service', exact: true }).click();
	await expect(page).toHaveURL(/fromStack=observability.*service=prometheus/);
	await expect(page.locator('.cm-content:visible')).toBeEditable();
});

test('Compose form edits existing fields and appends newly activated schema fields to the same YAML', async ({
	page
}) => {
	const pageErrors: string[] = [];
	page.on('pageerror', (error) => pageErrors.push(error.message));
	await installResourcePageAPI(page, {
		responses: {
			...responses(),
			'/swarm/stacks/observability/source': {
				success: true,
				data: {
					...stackSource,
					composeContent:
						'# keep this comment\nservices:\n  prometheus:\n    init: false\n    image: busybox:1.37\n    command: [sleep, "100"]\n'
				}
			}
		}
	});

	let savedCompose = '';
	await page.route('**/api/agents/manager-a/swarm/stacks/observability/source', async (route) => {
		if (route.request().method() !== 'PATCH') return route.fallback();
		const payload = route.request().postDataJSON() as { composeContent: string };
		savedCompose = payload.composeContent;
		await route.fulfill({
			json: { success: true, data: { ...stackSource, composeContent: savedCompose } }
		});
	});

	await page.goto('/swarm/services/service-1?env=manager-a&tab=inspect');
	await expect(page.getByRole('tabpanel', { name: 'Inspect' })).toBeVisible();
	await page.getByRole('button', { name: 'Edit Service', exact: true }).click();

	await page.getByRole('button', { name: 'Form', exact: true }).click();
	const form = page.getByRole('region', { name: 'Compose form' });
	const saveSource = page
		.getByRole('button', { name: 'Save stack source', exact: true })
		.and(page.locator('button'));
	await expect(saveSource).toBeDisabled();
	await expect(form.getByRole('textbox', { name: 'image', exact: true })).toHaveValue(
		'busybox:1.37'
	);
	await expect(form.getByRole('checkbox', { name: 'init', exact: true })).not.toBeChecked();
	await expect(form.locator(':scope > div > details > summary')).toHaveText([
		'command',
		'image',
		'init'
	]);
	await form.getByRole('combobox', { name: 'Compose file', exact: true }).click();
	await page.getByRole('option', { name: 'Compose file', exact: true }).click();
	const services = form
		.locator('details')
		.filter({ has: page.locator('summary').filter({ hasText: /^services$/ }) })
		.first();
	await services.locator(':scope > summary').click();
	const service = services.locator(':scope > div > div > details');
	await service.locator(':scope > summary').click();
	await expect(services).toHaveJSProperty('open', true);
	await expect(service).toHaveJSProperty('open', true);
	await service.getByRole('textbox', { name: 'image', exact: true }).fill('busybox:1.37.0');
	await service.getByRole('combobox', { name: 'Add field', exact: true }).click();
	await page.getByRole('option', { name: 'deploy', exact: true }).click();
	await expect(services).toHaveJSProperty('open', true);
	await expect(service).toHaveJSProperty('open', true);
	await expect(service.locator(':scope > div > div > details > summary')).toHaveText([
		'command',
		'image',
		'init',
		'deploy'
	]);
	const deploy = service
		.locator('summary')
		.filter({ hasText: /^deploy$/ })
		.locator('..');
	await deploy.getByRole('combobox', { name: 'Add field', exact: true }).click();
	const longField = page.getByRole('option', { name: 'rollback_config', exact: true });
	await expect(longField).toBeVisible();
	expect(
		await longField
			.locator('[title="rollback_config"]')
			.evaluate((label) => label.scrollWidth <= label.clientWidth + 1)
	).toBe(true);
	const menuBounds = await longField.boundingBox();
	expect(menuBounds).not.toBeNull();
	expect(menuBounds!.x).toBeGreaterThanOrEqual(0);
	expect(menuBounds!.x + menuBounds!.width).toBeLessThanOrEqual(page.viewportSize()!.width + 1);
	await page.getByRole('option', { name: 'replicas', exact: true }).click();
	await form.getByRole('spinbutton', { name: 'replicas' }).fill('3');
	await deploy.getByRole('combobox', { name: 'Add field', exact: true }).click();
	await page.getByRole('option', { name: 'labels', exact: true }).click();
	const labels = form
		.locator('summary')
		.filter({ hasText: /^labels$/ })
		.locator('..');
	await expect(labels.getByRole('textbox', { name: 'Field name' })).toBeVisible();
	await labels.getByRole('combobox', { name: 'Change value type' }).click();
	await page.getByRole('option', { name: 'array', exact: true }).click();
	await labels.getByRole('button', { name: 'Add item', exact: true }).click();
	await labels.getByRole('textbox', { name: 'labels 1' }).fill('qa.label=left=right');
	await labels.getByRole('combobox', { name: 'Change value type' }).click();
	await page.getByRole('option', { name: 'object', exact: true }).click();
	await expect(labels.getByRole('textbox', { name: 'qa.label', exact: true })).toHaveValue(
		'left=right'
	);
	await labels.locator(':scope > div > [role="combobox"]').click();
	await page.getByRole('option', { name: 'array', exact: true }).click();
	await expect(labels.getByRole('textbox', { name: 'labels 1' })).toHaveValue(
		'qa.label=left=right'
	);
	expect(pageErrors).toEqual([]);

	await page.getByRole('button', { name: 'Advanced YAML', exact: true }).click();
	const yaml = page.locator('.cm-content:visible').first();
	await expect(yaml).toContainText('# keep this comment');
	await expect(yaml).toContainText('image: busybox:1.37.0');
	await expect(yaml).toContainText('replicas: 3');
	await expect(yaml).toContainText('qa.label=left=right');
	await expect(yaml).toContainText(/command: \[\s*sleep,\s*"100"\s*\]/);
	await expect(saveSource).toBeEnabled();
	await saveSource.click();
	await expect.poll(() => savedCompose).toContain('replicas: 3');
	expect(savedCompose).toContain('# keep this comment');
});

test('stack Compose displays the saved YAML as read-only source', async ({ page }) => {
	await installResourcePageAPI(page, { responses: responses() });
	await page.goto('/swarm/stacks/observability?env=manager-a&tab=config');
	await expect(page.getByRole('tab', { name: 'Deploy', exact: true })).toHaveAttribute(
		'aria-selected',
		'true'
	);
	const tab = page.getByRole('tabpanel', { name: 'Deploy' });
	await expect(tab.getByRole('button', { name: 'Form', exact: true })).toHaveCount(0);
	const editor = tab.locator('.cm-content');
	await expect(editor).toContainText('prometheus');
	await expect(editor).not.toBeEditable();
});

test('config detail edits and saves the contents of an owned file', async ({ page }) => {
	const relativePath = 'files/settings';
	const content = '{"hello":true}';
	const changed = '{"hello":false}';
	const bundle = {
		...stackSource,
		composePath: 'compose/compose.yml',
		composeContent:
			stackSource.composeContent +
			'configs:\n  prometheus:\n    name: prometheus-config\n    file: ../files/settings\n',
		files: [{ relativePath, content: Buffer.from(content).toString('base64') }]
	};
	const api = await installResourcePageAPI(page, { responses: responses() });
	let savedFiles: typeof bundle.files | undefined;
	await page.route('**/api/agents/manager-a/swarm/stacks/observability/source', async (route) => {
		if (route.request().method() === 'PATCH') savedFiles = route.request().postDataJSON().files;
		await route.fulfill({
			json: { success: true, data: { ...bundle, files: savedFiles ?? bundle.files } }
		});
	});
	await page.goto('/swarm/configs/config-1?env=manager-a&tab=services');
	const originalUrl = page.url();
	await expect(page.getByRole('tab', { name: 'Configuration' })).toHaveCount(0);

	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await expect(page).toHaveURL(/workspaceFile=/);
	await expect(page.getByRole('button', { name: 'Save as template', exact: true })).toHaveCount(0);
	await expect(page.getByRole('heading', { name: config.spec.Name, exact: true })).toBeVisible();
	await expect(page.getByRole('region', { name: 'Files', exact: true })).toHaveCount(0);
	await page.reload();
	await page.getByRole('link', { name: /^Back(?: to .+)?$/ }).click();
	await expect(page).toHaveURL(originalUrl);
	await expect(page.getByRole('tab', { name: 'Services', exact: true })).toHaveAttribute(
		'aria-selected',
		'true'
	);
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	const editor = page.locator('.cm-content[contenteditable="true"]:visible');
	await expect(editor).toContainText(content);
	await editor.fill(changed);
	await page.getByRole('button', { name: 'Save stack source', exact: true }).last().click();
	await expect(page).toHaveURL(/\/swarm\/stacks\/observability\?.*tab=compose/);
	expect(savedFiles).toEqual([{ relativePath, content: Buffer.from(changed).toString('base64') }]);
	expect(api.mutations).toEqual([]);
});

test('Compose editor opens the actual file when editing a managed secret', async ({ page }) => {
	const relativePath = 'secrets/password';
	await installResourcePageAPI(page, {
		responses: {
			...responses(),
			'/swarm/stacks/observability/source': {
				success: true,
				data: {
					...stackSource,
					composePath: 'compose/compose.yml',
					composeContent:
						stackSource.composeContent +
						'secrets:\n  app:\n    name: api-key\n    file: ../secrets/password\n',
					files: [{ relativePath, content: 'RU5DW2ZpeHR1cmVd' }]
				}
			}
		}
	});
	await page.route('**/api/agents/manager-a/swarm/stacks/observability/source/secret?*', (route) =>
		route.fulfill({ json: { success: true, data: { relativePath, content: 'c3ludGhldGlj' } } })
	);
	await page.goto('/swarm/secrets/secret-1?env=manager-a');
	await expect(page.getByRole('tab', { name: 'Configuration' })).toHaveCount(0);
	await expect(page.getByText('synthetic', { exact: true })).toHaveCount(0);
	await page.getByRole('button', { name: 'Edit', exact: true }).click();
	await expect(page).toHaveURL(/workspaceFile=/);
	await expect(page.getByRole('region', { name: 'Files', exact: true })).toHaveCount(0);
	await expect(page.getByRole('button', { name: 'Reveal value', exact: true })).toBeVisible();
	await expect(page.getByRole('textbox', { name: 'Secret value', exact: true })).toHaveCount(0);
	await page.getByRole('button', { name: 'Reveal value', exact: true }).click();
	await expect(page.getByRole('textbox', { name: 'Secret value', exact: true })).toContainText(
		'synthetic'
	);
});

test('external configs show read-only contents and external secrets explain why their value is unavailable', async ({
	page
}) => {
	const content = 'fixture text';
	await installResourcePageAPI(page, {
		responses: {
			...responses(),
			'/swarm/configs/config-1': {
				success: true,
				data: { ...config, spec: { ...config.spec, Data: Buffer.from(content).toString('base64') } }
			},
			'/swarm/stacks/observability/source': {
				success: true,
				data: {
					...stackSource,
					composeContent:
						stackSource.composeContent +
						'configs:\n  prometheus-config:\n    external: true\nsecrets:\n  api-key:\n    external: true\n'
				}
			}
		}
	});
	await page.goto('/swarm/configs/config-1?env=manager-a');
	const contentEditor = page.locator('.cm-content:visible');
	await expect(contentEditor).toContainText(content);
	await expect(contentEditor).not.toBeEditable();
	await expect(page.getByRole('button', { name: 'Edit', exact: true })).toHaveCount(0);
	await page.getByRole('tab', { name: 'Inspect' }).click();
	await expect(page.getByRole('heading', { name: 'Raw Inspect' })).toBeVisible();
	await expect(
		page.getByText(Buffer.from(content).toString('base64'), { exact: false })
	).toHaveCount(0);

	await page.goto('/swarm/secrets/secret-1?env=manager-a');
	await expect(
		page.getByText('Docker does not return deployed secret values.', { exact: false })
	).toBeVisible();
	await expect(page.getByRole('button', { name: 'Reveal value', exact: true })).toHaveCount(0);
	await expect(page.getByRole('button', { name: 'Edit', exact: true })).toBeVisible();
	await page.getByRole('tab', { name: 'Inspect' }).click();
	await expect(page.getByRole('heading', { name: 'Raw Inspect' })).toBeVisible();
});

for (const managed of [false, true]) {
	test(`discovered secret replacement uses the ${managed ? 'saved' : 'observed'} bundle without deploying`, async ({
		page
	}) => {
		const composeContent =
			'services:\n  prometheus:\n    image: busybox\n    secrets: [api-key]\nsecrets:\n  api-key:\n    external: true\n';
		const bundle = {
			...stackSource,
			composePath: 'compose/compose.yml',
			composeContent,
			files: []
		};
		await installResourcePageAPI(page, { responses: responses() });
		let persisted:
			| { composeContent?: string; files?: { relativePath: string; content: string }[] }
			| undefined;
		const operations: string[] = [];
		await page.route('**/swarm/stacks/observability/observed-compose?*', (route) =>
			route.fulfill({ json: { success: true, data: { composeContent } } })
		);
		await page.route('**/swarm/stacks/observability/source', async (route) => {
			if (route.request().method() === 'GET') {
				return managed || persisted
					? route.fulfill({ json: { success: true, data: { ...bundle, ...persisted } } })
					: route.fulfill({ status: 404, json: { detail: 'Source not found' } });
			}
			operations.push(route.request().method());
			persisted = { ...persisted, ...route.request().postDataJSON() };
			return route.fulfill({ json: { success: true, data: { ...bundle, ...persisted } } });
		});
		await page.route('**/swarm/stacks/observability/up', async (route) => {
			operations.push('deploy');
			return route.fulfill({ json: { success: true } });
		});
		await page.goto('/swarm/secrets/secret-1?env=manager-a');
		if (!managed) {
			await expect(page.getByRole('button', { name: 'Edit', exact: true })).toHaveCount(0);
			await page.getByRole('button', { name: 'Onboard Stack…', exact: true }).click();
			await expect(page).toHaveURL(/adoptStack=observability/);
			await expect(page).not.toHaveURL(/replaceSecret=/);
			await expect(page.locator('.cm-content:visible')).not.toBeEditable();
			await page.getByRole('button', { name: 'Save stack source', exact: true }).click();
			await expect(page).toHaveURL(/swarm\/secrets\/secret-1/);
			expect(persisted?.composeContent).toContain('file: ../secrets/api-key');
			expect(persisted?.files).toEqual([]);
		}
		await page.getByRole('button', { name: 'Edit', exact: true }).click();
		await expect(page).toHaveURL(
			managed ? /replaceSecret=api-key/ : /workspaceFile=secrets%2Fapi-key/
		);
		const save = page.getByRole('button', { name: 'Save stack source', exact: true });
		await expect(save).toBeDisabled();
		await expect(page.getByRole('button', { name: 'Reveal value', exact: true })).toHaveCount(0);
		await page.getByRole('button', { name: 'Enter replacement', exact: true }).click();
		await page
			.getByRole('textbox', { name: 'Secret value', exact: true })
			.fill('synthetic replacement');
		await save.click();
		await expect(page).toHaveURL(/\/swarm\/stacks\/observability\?.*tab=compose/);
		expect(operations).toEqual(managed ? ['PATCH'] : ['POST', 'PATCH']);
		expect(persisted?.composeContent).toContain('file: ../secrets/api-key');
		expect(persisted?.composeContent).not.toContain('external: true');
		expect(persisted?.files).toEqual([
			{
				relativePath: 'secrets/api-key',
				content: Buffer.from('synthetic replacement').toString('base64')
			}
		]);
	});
}

test('Compose editor reveals a saved secret only on request', async ({ page }) => {
	const relativePath = 'secrets/password';
	const savedBundle = {
		...stackSource,
		files: [{ relativePath, content: 'RU5DW2ZpeHR1cmVd' }]
	};
	await installResourcePageAPI(page, {
		responses: {
			...responses(),
			'/swarm/stacks/observability/source': { success: true, data: savedBundle }
		}
	});
	let revealRequests = 0;
	await page.route(
		'**/api/agents/manager-a/swarm/stacks/observability/source/secret?*',
		async (route) => {
			revealRequests += 1;
			expect(new URL(route.request().url()).searchParams.get('file')).toBe(relativePath);
			await route.fulfill({
				json: { success: true, data: { relativePath, content: 'c3ludGhldGlj' } }
			});
		}
	);
	await page.goto('/swarm/stacks/new?env=manager-a&fromStack=observability');
	await page.getByRole('button', { name: 'Expand secrets', exact: true }).click();
	await page.getByRole('button', { name: 'password', exact: true }).first().click();
	const input = page.getByRole('textbox', { name: 'Secret value', exact: true });
	await expect(input).toHaveCount(0);
	expect(revealRequests).toBe(0);
	await page.getByRole('button', { name: 'Reveal value', exact: true }).click();
	await expect(input).toContainText('synthetic');
	expect(revealRequests).toBe(1);
	await page.getByRole('button', { name: 'Hide value', exact: true }).click();
	await expect(input).toHaveCount(0);
});

test('Compose editor saves a new stack under its name without deploying', async ({ page }) => {
	const api = await installResourcePageAPI(page, { responses: responses() });
	let created: { composeContent: string; composePath: string } | undefined;
	await page.route('**/api/agents/manager-a/swarm/stacks/observability/source', async (route) => {
		if (route.request().method() !== 'POST') return route.fallback();
		created = route.request().postDataJSON() as { composeContent: string; composePath: string };
		await route.fulfill({ json: { success: true, data: { ...stackSource, ...created } } });
	});
	await page.goto('/swarm/stacks/new?env=manager-a');
	const save = page.getByRole('button', { name: 'Save stack', exact: true }).last();
	await expect(save).toBeDisabled();
	await page.getByRole('button', { name: 'My New Stack', exact: true }).click();
	const name = page.getByPlaceholder('My New Stack');
	await name.fill('observability');
	await name.press('Enter');
	const yaml = page.locator('.cm-content:visible').first();
	await yaml.fill('services:\n  web:\n    image: nginx:alpine\n');
	await expect(save).toBeEnabled();
	await save.click();
	await expect(page).toHaveURL(/\/swarm\/stacks\/observability\?.*tab=compose/);
	expect(created?.composeContent).toContain('image: nginx:alpine');
	expect(created?.composePath).toBe('compose/compose.yml');
	expect(api.mutations).toEqual([]);
});

test('shared review onboards observed secrets without deploying the discovered stack', async ({
	page
}) => {
	const composeContent =
		'services:\n  prometheus:\n    image: busybox:1.37\nconfigs:\n  owned:\n    file: ../files/owned\n  shared:\n    external: true\nsecrets:\n  deployment-token:\n    external: true\n  cache-token:\n    external: true\n  report-token:\n    external: true\n';
	const file = {
		relativePath: 'files/owned',
		content: Buffer.from('fixture bytes').toString('base64')
	};
	const api = await installResourcePageAPI(page, {
		responses: {
			...responses(),
			'/swarm/stacks/observability/observed-compose': {
				success: true,
				data: { composeContent, ownedConfigs: { owned: file } }
			}
		}
	});
	let created: { composeContent: string; composePath: string; files: (typeof file)[] } | undefined;
	await page.route('**/api/agents/manager-a/swarm/stacks/observability/source', async (route) => {
		if (route.request().method() === 'POST') {
			created = route.request().postDataJSON();
		}
		if (!created) {
			return route.fulfill({ status: 404, json: { message: 'Swarm stack source not found' } });
		}
		await route.fulfill({ json: { success: true, data: { ...stackSource, ...created } } });
	});
	await page.goto('/swarm/stacks/observability?env=manager-a&tab=source');
	await expect(page.getByRole('heading', { name: 'Observed Compose', exact: true })).toBeVisible();
	await expect(page).toHaveURL(/[?&]tab=compose/);
	await expect(page.getByRole('tab', { name: 'Source', exact: true })).toHaveCount(0);
	await expect(page.getByRole('link', { name: 'Adopt local Compose' })).toHaveCount(0);
	await expect(
		page.getByRole('button', { name: 'Import Compose from Git', exact: true })
	).toHaveCount(0);
	await page.getByRole('button', { name: 'Onboard Stack…', exact: true }).click();
	await expect(page.locator('.cm-content:visible').first()).toContainText('image: busybox:1.37');
	await expect(page.getByText('Secrets to supply before deployment')).toHaveCount(0);
	await expect(page.getByRole('button', { name: 'Form', exact: true })).toHaveCount(0);
	const keepAll = page.getByRole('checkbox', { name: 'Keep all existing secrets' });
	const cache = page.getByRole('checkbox', {
		name: 'Keep existing secret secrets/cache-token',
		exact: true
	});
	const deployment = page.getByRole('checkbox', {
		name: 'Keep existing secret secrets/deployment-token',
		exact: true
	});
	const report = page.getByRole('checkbox', {
		name: 'Keep existing secret secrets/report-token',
		exact: true
	});
	await keepAll.check();
	for (const checkbox of [cache, deployment, report]) await expect(checkbox).toBeChecked();
	await deployment.uncheck();
	await expect(keepAll).toHaveAttribute('aria-checked', 'mixed');
	await page
		.locator('input[type=password][aria-label*="secrets/deployment-token"]')
		.fill('disposable-replacement');
	await expect(page.locator('.cm-content:visible').first()).toContainText(
		'file: ../secrets/deployment-token'
	);
	const save = page.getByRole('button', { name: 'Save stack source', exact: true }).last();
	await expect(save).toBeEnabled();
	await save.click();
	await expect(page).toHaveURL(/\/swarm\/stacks\/observability\?.*tab=compose/);
	await page.getByRole('button', { name: 'Edit Stack', exact: true }).click();
	await expect(page.locator('.cm-content:visible').first()).toContainText('image: busybox:1.37');
	expect(created).toMatchObject({
		composeContent: expect.stringContaining('file: ../secrets/deployment-token'),
		composePath: 'compose/compose.yml',
		files: [
			file,
			{
				relativePath: 'secrets/deployment-token',
				content: Buffer.from('disposable-replacement').toString('base64')
			}
		]
	});
	expect(created?.composeContent).toContain('cache-token:\n    external: true');
	expect(created?.composeContent).toContain('report-token:\n    external: true');
	expect(api.mutations).toEqual([]);
});

test('an existing stack can onboard owned config files without touching shared references or running services', async ({
	page
}) => {
	const relativePath = 'files/prometheus-config';
	const file = { relativePath, content: Buffer.from('fixture bytes').toString('base64') };
	const bundle = {
		...stackSource,
		composePath: 'compose/compose.yml',
		composeContent:
			'# preserve this comment\n' +
			stackSource.composeContent +
			'configs:\n  local_alias:\n    external: true\n    name: prometheus-config\n  shared:\n    external: true\n'
	};
	const api = await installResourcePageAPI(page, {
		responses: {
			...responses(),
			'/swarm/stacks/observability/observed-compose': {
				success: true,
				data: {
					composeContent: stackSource.composeContent,
					ownedConfigs: { 'prometheus-config': file }
				}
			}
		}
	});
	let saved: { composeContent: string; files: (typeof file)[] } | undefined;
	await page.route('**/api/agents/manager-a/swarm/stacks/observability/source', async (route) => {
		if (route.request().method() === 'PATCH') saved = route.request().postDataJSON();
		await route.fulfill({ json: { success: true, data: { ...bundle, ...saved } } });
	});

	await page.goto('/swarm/stacks/new?fromStack=observability&env=manager-a&onboardConfigs=1');
	const editor = page.locator('.cm-content[contenteditable="true"]:visible');
	await expect(editor).toContainText('fixture bytes');
	await editor.fill('changed fixture bytes');
	await page.getByRole('button', { name: 'Save stack source', exact: true }).last().click();
	await expect(page).toHaveURL(/\/swarm\/stacks\/observability\?.*tab=compose/);
	expect(saved?.composeContent).toContain('# preserve this comment');
	expect(saved?.composeContent).toContain('name: prometheus-config');
	expect(saved?.composeContent).toContain('file: ../files/prometheus-config');
	expect(saved?.composeContent).toContain('shared:\n    external: true');
	expect(saved?.files).toEqual([
		{ relativePath, content: Buffer.from('changed fixture bytes').toString('base64') }
	]);
	expect(api.mutations).toEqual([]);
});

test('Create stack imports from Git and opens the saved bundle', async ({ page }) => {
	const imported = {
		...stackSource,
		composePath: 'compose/compose.yml',
		composeContent: 'services:\n  prometheus:\n    image: nginx:alpine\n',
		files: [
			{ relativePath: 'files/settings', content: 'RU5DW2NvbmZpZ10=' },
			{ relativePath: 'files/binary.dat', content: '//4A' },
			{ relativePath: 'secrets/password', content: 'RU5DW3NlY3JldF0=' }
		]
	};
	const api = await installResourcePageAPI(page, {
		responses: {
			...responses(),
			'/gitops/repositories': resourcePage([
				{ id: 'fixture-repo', name: 'Fixture repository', enabled: true }
			]),
			'/gitops/repositories/fixture-repo/files': {
				success: true,
				data: {
					files: [{ name: 'compose.yml', path: 'observability/compose/compose.yml', type: 'file' }]
				}
			},
			'/gitops/repositories/fixture-repo/branches': {
				success: true,
				data: { branches: [{ name: 'main', isDefault: true }] }
			},
			'/swarm/stacks/observability/observed-compose': {
				success: true,
				data: { composeContent: 'services:\n  prometheus:\n    image: busybox:1.37\n' }
			}
		}
	});
	let requestedImport: unknown;
	await page.route('**/api/agents/manager-a/gitops/stack-source/review', (route) =>
		route.fulfill({
			json: {
				success: true,
				data: {
					revision: 'reviewed-fixture',
					match: 'observed',
					differences: ['prometheus: image'],
					outstanding: ['secrets/password']
				}
			}
		})
	);
	let savedFiles: typeof imported.files | undefined;
	await page.route('**/api/agents/manager-a/swarm/stacks/observability/source', async (route) => {
		if (route.request().method() === 'PATCH') {
			savedFiles = route.request().postDataJSON().files;
		}
		if (!requestedImport) {
			await route.fulfill({ status: 404, json: { message: 'Swarm stack source not found' } });
			return;
		}
		await route.fulfill({ json: { success: true, data: imported } });
	});
	await page.route('**/api/agents/manager-a/gitops/stack-source', async (route) => {
		requestedImport = route.request().postDataJSON();
		await route.fulfill({ json: { success: true, data: imported } });
	});
	await page.goto('/swarm/stacks?env=manager-a');
	await page.getByRole('button', { name: 'Actions for observability', exact: true }).click();
	await page.getByRole('menuitem', { name: 'More Views', exact: true }).focus();
	await page.keyboard.press('ArrowRight');
	await expect(page.getByRole('menuitem', { name: 'Source', exact: true })).toHaveCount(0);
	await expect(page.getByRole('menuitem', { name: 'Deploy', exact: true })).toHaveAttribute(
		'href',
		/tab=compose/
	);
	await page.keyboard.press('Escape');
	await page.keyboard.press('Escape');
	await page.getByRole('button', { name: 'New Stack', exact: true }).click();
	await page.getByRole('menuitem', { name: 'Import from Repository', exact: true }).click();
	await expect(page).toHaveURL(/\/gitops\/repositories\/import/);
	await page.getByRole('combobox', { name: 'Git Repository' }).click();
	await page.getByRole('option', { name: 'Fixture repository' }).click();
	await expect(page.getByRole('textbox', { name: 'Stack name' })).toHaveValue('observability');
	await page.getByRole('button', { name: 'Actions for observability', exact: true }).click();
	await page.getByRole('menuitem', { name: 'Import', exact: true }).click();
	await expect(page.getByText('Matches a running stack', { exact: true })).toBeVisible();
	await expect(page.getByText('prometheus: image', { exact: true })).toHaveCount(0);
	await expect(page.getByText('secrets/password', { exact: true })).toBeVisible();
	await expect(page.getByText(/Supply a replacement value or use an age key/)).toBeVisible();
	expect(requestedImport).toBeUndefined();
	await page.getByLabel('Replacement for secrets/password', { exact: true }).fill('qa-replacement');
	await page.getByRole('button', { name: 'Save stacks', exact: true }).click();
	await expect
		.poll(() => requestedImport)
		.toMatchObject({ secretReplacements: { 'secrets/password': 'qa-replacement' } });
	const savedStack = page.getByRole('link', { name: 'Imported · observability', exact: true });
	await expect(savedStack).toBeVisible();
	await savedStack.click();
	await expect(page).toHaveURL(/\/swarm\/stacks\/observability\?.*tab=compose/);
	await expect(page.getByRole('tab', { name: 'Source', exact: true })).toHaveCount(0);
	await expect(page.getByRole('button', { name: 'Edit Stack', exact: true })).toBeVisible();
	await page.getByRole('button', { name: 'Edit Stack', exact: true }).click();
	await expect(page).toHaveURL(/fromStack=observability/);
	await expect(page.locator('.cm-content:visible').first()).toContainText('image: nginx:alpine');
	await page.getByRole('button', { name: 'Expand files', exact: true }).click();
	await page.getByRole('button', { name: 'binary.dat', exact: true }).first().click();
	await expect(page.getByText('Binary files cannot be edited in the workspace.')).toBeVisible();
	await page.getByRole('button', { name: 'settings', exact: true }).first().click();
	await page.locator('.cm-content:visible').first().fill('changed config');
	await page.getByRole('button', { name: 'Save stack source', exact: true }).last().click();
	await expect(page).toHaveURL(/\/swarm\/stacks\/observability\?.*tab=compose/);
	expect(savedFiles).toEqual(
		expect.arrayContaining([
			{ relativePath: 'files/settings', content: 'Y2hhbmdlZCBjb25maWc=' },
			{ relativePath: 'files/binary.dat', content: '//4A' },
			{ relativePath: 'secrets/password', content: 'RU5DW3NlY3JldF0=' }
		])
	);
	expect(requestedImport).toEqual({
		repositoryId: 'fixture-repo',
		branch: 'main',
		composePath: 'observability/compose/compose.yml',
		stackName: 'observability',
		reviewRevision: 'reviewed-fixture',
		secretReplacements: { 'secrets/password': 'qa-replacement' }
	});
	expect(api.mutations).toEqual([]);
});

test('Compose editor explains when the backend cannot save a new stack', async ({ page }) => {
	const api = await installResourcePageAPI(page, { responses: responses() });
	await page.route('**/api/agents/manager-a/swarm/stacks/qa-stack/source', async (route) => {
		if (route.request().method() !== 'POST') return route.fallback();
		await route.fulfill({
			status: 403,
			json: { message: "You don't have permission to perform this action on this environment" }
		});
	});
	await page.route('**/api/openapi.json', (route) =>
		route.fulfill({
			json: { paths: { '/agents/{id}/swarm/stacks/{name}/source': { get: {}, patch: {} } } }
		})
	);
	await page.goto('/swarm/stacks/new?env=manager-a');
	await page.getByRole('button', { name: 'My New Stack', exact: true }).click();
	const name = page.getByPlaceholder('My New Stack');
	await name.fill('qa-stack');
	await name.press('Enter');
	const yaml = page.locator('.cm-content:visible').first();
	await yaml.fill('services:\n  web:\n    image: nginx:alpine\n');
	await page.getByRole('button', { name: 'Save stack', exact: true }).last().click();
	await expect(
		page.getByText(
			'This backend needs an update before it can save a new stack without deploying it.'
		)
	).toBeVisible();
	await expect(yaml).toContainText('image: nginx:alpine');
	expect(api.mutations).toEqual([]);
});

test('Compose editor Cancel discards both the unsaved edits and the recovery draft', async ({
	page
}) => {
	const api = await installResourcePageAPI(page, { responses: responses() });
	const editPath = '/swarm/stacks/new?fromStack=observability&env=manager-a';
	await page.goto(editPath);
	const yaml = page.locator('.cm-content:visible').first();
	await yaml.fill('services:\n  web:\n    image: discard-me:latest\n');
	await expect(
		page.getByText('Unsaved changes · Compose recovery draft saved in this tab', { exact: true })
	).toBeVisible();
	await page.getByRole('button', { name: 'Cancel', exact: true }).click();
	await expect(page).toHaveURL(/\/swarm\/stacks\/observability/);
	await page.goto(editPath);
	await expect(yaml).not.toContainText('discard-me:latest');
	await expect(
		page.getByRole('button', { name: 'Save stack source', exact: true }).and(page.locator('button'))
	).toBeDisabled();
	expect(api.mutations).toEqual([]);
});

test('Compose form shows and edits boolean fields added in new stack YAML', async ({ page }) => {
	const pageErrors: string[] = [];
	page.on('pageerror', (error) => pageErrors.push(error.message));
	await installResourcePageAPI(page, { responses: responses() });
	await page.goto('/swarm/stacks/new?env=manager-a');
	const yaml = page.locator('.cm-content:visible').first();
	await yaml.fill(
		'services:\n  web:\n    image: nginx:alpine\n    init: true\n    read_only: false\n'
	);
	await expect(yaml).toContainText('read_only: false');
	await page.getByRole('button', { name: 'Form', exact: true }).click();
	const form = page.getByRole('region', { name: 'Compose form' });
	await form.getByRole('combobox', { name: 'Compose file', exact: true }).click();
	await page.getByRole('option', { name: 'web', exact: true }).click();
	const init = form.getByRole('checkbox', { name: 'init', exact: true });
	const readOnly = form.getByRole('checkbox', { name: 'read_only', exact: true });
	await expect(init).toBeChecked();
	await expect(readOnly).not.toBeChecked();
	await init.click();
	await readOnly.click();
	await page.getByRole('button', { name: 'Advanced YAML', exact: true }).click();
	await expect(yaml).toContainText('init: false');
	await expect(yaml).toContainText('read_only: true');
	expect(pageErrors).toEqual([]);
});

test('Compose form builds a service from an empty file and adds and removes list items', async ({
	page
}) => {
	const pageErrors: string[] = [];
	page.on('pageerror', (error) => pageErrors.push(error.message));
	await installResourcePageAPI(page, { responses: responses() });
	await page.goto('/swarm/stacks/new?env=manager-a');
	const yaml = page.locator('.cm-content:visible').first();
	await yaml.fill('');
	await page.getByRole('button', { name: 'Form', exact: true }).click();
	const form = page.getByRole('region', { name: 'Compose form' });
	await form.getByRole('combobox', { name: 'Add field', exact: true }).click();
	await page.getByRole('option', { name: 'services', exact: true }).click();
	await form.getByRole('textbox', { name: 'Field name' }).fill('web');
	await form.getByRole('textbox', { name: 'Field name' }).press('Enter');
	const service = form.locator('summary').filter({ hasText: /^web$/ }).locator('..');
	const addField = service.locator(':scope > div > div > [role="combobox"]');
	await addField.click();
	await page.getByRole('option', { name: 'image', exact: true }).click();
	await service.getByRole('textbox', { name: 'image', exact: true }).fill('busybox:1.37');
	await addField.click();
	await page.getByRole('option', { name: 'command', exact: true }).click();
	const command = service
		.locator('summary')
		.filter({ hasText: /^command$/ })
		.locator('..');
	await command.getByRole('button', { name: 'Add item', exact: true }).click();
	await command.getByRole('textbox', { name: 'command 1' }).fill('date');
	await command.getByRole('button', { name: 'Add item', exact: true }).click();
	await command.getByRole('textbox', { name: 'command 2' }).fill('discard-me');
	await command.getByRole('button', { name: 'Remove', exact: true }).nth(1).click();
	await expect(command.getByRole('textbox', { name: 'command 2' })).toHaveCount(0);
	await page.getByRole('button', { name: 'Advanced YAML', exact: true }).click();
	await expect(yaml).toContainText(/image: ["']?busybox:1\.37["']?/);
	await expect(yaml).toContainText(/command:\s*(?:-\s+|\[\s*)["']?date["']?/);
	await expect(yaml).not.toContainText('discard-me');
	expect(pageErrors).toEqual([]);
});

test('Compose form converts a field value without clearing the existing value', async ({
	page
}) => {
	const pageErrors: string[] = [];
	page.on('pageerror', (error) => pageErrors.push(error.message));
	await installResourcePageAPI(page, { responses: responses() });
	await page.goto('/swarm/stacks/new?env=manager-a');
	const yaml = page.locator('.cm-content:visible').first();
	await yaml.fill(
		'services:\n  web:\n    image: nginx:alpine\n    environment:\n      RETRIES: "12"\n      MODE: stable\n'
	);
	await page.getByRole('button', { name: 'Form', exact: true }).click();
	const form = page.getByRole('region', { name: 'Compose form' });
	await form.getByRole('combobox', { name: 'Compose file', exact: true }).click();
	await page.getByRole('option', { name: 'web', exact: true }).click();
	await form.getByText('environment', { exact: true }).click();
	const retries = form
		.locator('summary')
		.filter({ hasText: /^RETRIES$/ })
		.locator('..');
	await retries.getByRole('combobox', { name: 'Change value type' }).click();
	await page.getByRole('option', { name: 'number', exact: true }).click();
	await expect(retries.getByRole('spinbutton', { name: 'RETRIES' })).toHaveValue('12');
	const mode = form
		.locator('summary')
		.filter({ hasText: /^MODE$/ })
		.locator('..');
	await mode.getByRole('combobox', { name: 'Change value type' }).click();
	await page.getByRole('option', { name: 'number', exact: true }).click();
	await expect(mode.getByRole('alert')).toBeVisible();
	await expect(mode.getByRole('textbox', { name: 'MODE' })).toHaveValue('stable');
	await page.getByRole('button', { name: 'Advanced YAML', exact: true }).click();
	await expect(yaml).toContainText('RETRIES: 12');
	await expect(yaml).toContainText('MODE: stable');
	expect(pageErrors).toEqual([]);
});

test('Compose form preserves map and list entries when changing a field type', async ({ page }) => {
	await installResourcePageAPI(page, { responses: responses() });
	await page.goto('/swarm/stacks/new?env=manager-a');
	const yaml = page.locator('.cm-content:visible').first();
	await yaml.fill(
		'services:\n  web:\n    image: nginx:alpine\n    environment:\n      MODE: left=right\n      INHERITED:\n      EMPTY: ""\n'
	);
	await page.getByRole('button', { name: 'Form', exact: true }).click();
	const form = page.getByRole('region', { name: 'Compose form' });
	await form.getByRole('combobox', { name: 'Compose file', exact: true }).click();
	await page.getByRole('option', { name: 'web', exact: true }).click();
	const environment = form
		.locator('summary')
		.filter({ hasText: /^environment$/ })
		.locator('..');
	await environment.locator(':scope > summary').click();
	const fieldType = environment.locator(':scope > div > [role="combobox"]');
	await fieldType.click();
	await page.getByRole('option', { name: 'array', exact: true }).click();
	await expect(environment.getByRole('textbox', { name: 'environment 1' })).toHaveValue(
		'MODE=left=right'
	);
	await expect(environment.getByRole('textbox', { name: 'environment 2' })).toHaveValue(
		'INHERITED'
	);
	await expect(environment.getByRole('textbox', { name: 'environment 3' })).toHaveValue('EMPTY=');
	await fieldType.click();
	await page.getByRole('option', { name: 'object', exact: true }).click();
	await expect(environment.getByRole('textbox', { name: 'MODE' })).toHaveValue('left=right');
	await page.getByRole('button', { name: 'Advanced YAML', exact: true }).click();
	await expect(yaml).toContainText('MODE: left=right');
	await expect(yaml).toContainText('INHERITED: null');
	await expect(yaml).toContainText('EMPTY: ""');
});

test('Compose form recovers from invalid YAML without replacing the draft', async ({ page }) => {
	const pageErrors: string[] = [];
	page.on('pageerror', (error) => pageErrors.push(error.message));
	await installResourcePageAPI(page, { responses: responses() });
	await page.goto('/swarm/stacks/new?env=manager-a');
	const yaml = page.locator('.cm-content:visible').first();
	await yaml.fill('services:\n  web:\n    image: [');
	await page.getByRole('button', { name: 'Form', exact: true }).click();
	const form = page.getByRole('region', { name: 'Compose form' });
	await expect(form.getByRole('status')).toContainText('Fix the YAML syntax');
	await page.getByRole('button', { name: 'Advanced YAML', exact: true }).click();
	await expect(yaml).toContainText('image: [');
	await yaml.fill('services:\n  web:\n    image: nginx:alpine\n');
	await page.getByRole('button', { name: 'Form', exact: true }).click();
	await form.getByRole('combobox', { name: 'Compose file', exact: true }).click();
	await page.getByRole('option', { name: 'web', exact: true }).click();
	await expect(form.getByRole('textbox', { name: 'image', exact: true })).toHaveValue(
		'nginx:alpine'
	);
	expect(pageErrors).toEqual([]);
});

test('Compose form opens after a YAML edit when the external schema host stalls', async ({
	page
}) => {
	await installResourcePageAPI(page, { responses: responses() });
	await page.route('https://raw.githubusercontent.com/**/compose-spec.json', () => {});
	await page.goto('/swarm/stacks/new?fromStack=observability&env=manager-a');
	const yaml = page.locator('.cm-content:visible').first();
	await yaml.fill('services:\n  prometheus:\n    image: busybox:1.37.0\n');
	await expect(yaml).toContainText('busybox:1.37.0');
	await page.getByRole('button', { name: 'Form', exact: true }).click();
	const form = page.getByRole('region', { name: 'Compose form' });
	await form.getByRole('combobox', { name: 'Compose file', exact: true }).click();
	await page.getByRole('option', { name: 'prometheus', exact: true }).click();
	await expect(form.getByRole('textbox', { name: 'image', exact: true })).toHaveValue(
		'busybox:1.37.0'
	);

	await page.reload();
	await expect(yaml).toContainText('busybox:1.37.0');
	await page.getByRole('button', { name: 'Form', exact: true }).click();
	await form.getByRole('combobox', { name: 'Compose file', exact: true }).click();
	await page.getByRole('option', { name: 'prometheus', exact: true }).click();
	await expect(form.getByRole('textbox', { name: 'image', exact: true })).toHaveValue(
		'busybox:1.37.0'
	);
});

test('stack editor deploys saved source and only deploys a dirty draft after its save succeeds', async ({
	page
}) => {
	const api = await installResourcePageAPI(page, { responses: responses() });
	const operations: string[] = [];
	let failSave = true;
	await page.route('**/api/agents/manager-a/swarm/stacks/observability/source', async (route) => {
		if (route.request().method() !== 'PATCH') return route.fallback();
		operations.push('save');
		return failSave
			? route.fulfill({ status: 409, json: { detail: 'Fixture save conflict' } })
			: route.fulfill({
					json: { success: true, data: { ...stackSource, ...route.request().postDataJSON() } }
				});
	});
	await page.route('**/api/agents/manager-a/swarm/stacks/observability/up', (route) => {
		operations.push('deploy');
		return route.fulfill({ json: { success: true, data: {} } });
	});
	await page.goto('/swarm/stacks/new?fromStack=observability&env=manager-a');
	await page.getByRole('button', { name: 'Deploy Saved Source', exact: true }).click();
	await expect.poll(() => operations).toEqual(['deploy']);
	await page
		.locator('.cm-content[contenteditable="true"]:visible')
		.first()
		.fill('services:\n  prometheus:\n    image: nginx:alpine\n');

	await page.getByRole('button', { name: 'Save & Deploy', exact: true }).click();
	await expect(page.getByText('Fixture save conflict')).toBeVisible();
	expect(operations).toEqual(['deploy', 'save']);
	await expect(page).toHaveURL(/fromStack=observability/);

	failSave = false;
	await page.getByRole('button', { name: 'Save & Deploy', exact: true }).click();
	await expect(page).toHaveURL(/\/swarm\/stacks\/observability\?.*tab=compose/);
	expect(operations).toEqual(['deploy', 'save', 'save', 'deploy']);
	expect(api.mutations).toEqual([]);
});

for (const [surface, url] of [
	['service list', '/swarm/services'],
	['stack Services tab', '/swarm/stacks/observability?env=manager-a&tab=services'],
	['service detail', '/swarm/services/service-1?env=manager-a']
] as const) {
	test(`${surface} force updates only the current Service`, async ({ page }) => {
		const api = await installResourcePageAPI(page, { responses: responses() });
		let updates = 0;
		await page.route(
			'**/api/agents/manager-a/swarm/services/service-1?action=force-update',
			async (route) => {
				expect(route.request().method()).toBe('POST');
				updates += 1;
				await route.fulfill({ json: { success: true, data: { warnings: [] } } });
			}
		);
		await page.goto(url);
		const menu =
			surface === 'service detail'
				? page.getByRole('button', { name: 'More actions', exact: true })
				: page.getByRole('button', { name: `Actions for ${serviceSummary.name}`, exact: true });
		await menu.click();
		await page.getByRole('menuitem', { name: 'Force Update', exact: true }).click();
		const dialog = page.getByRole('dialog', { name: 'Force update service' });
		await expect(dialog.getByText(/Swarm will recreate this service’s tasks/)).toBeVisible();
		expect(updates).toBe(0);
		await dialog.getByRole('button', { name: 'Cancel', exact: true }).click();
		expect(updates).toBe(0);
		await menu.click();
		await page.getByRole('menuitem', { name: 'Force Update', exact: true }).click();
		await dialog.getByRole('button', { name: 'Force Update', exact: true }).click();
		await expect.poll(() => updates).toBe(1);
		expect(api.mutations).toEqual([]);
	});

	test(`${surface} updates only the current Service image`, async ({ page }) => {
		const api = await installResourcePageAPI(page, { responses: responses() });
		let updates = 0;
		await page.route(
			'**/api/agents/manager-a/swarm/services/service-1/update-image',
			async (route) => {
				expect(route.request().method()).toBe('POST');
				updates += 1;
				await route.fulfill({
					json: { success: true, data: { updated: 1, unchanged: 0, skipped: 0 } }
				});
			}
		);
		await page.goto(url);
		const menu =
			surface === 'service detail'
				? page.getByRole('button', { name: 'More actions', exact: true })
				: page.getByRole('button', { name: `Actions for ${serviceSummary.name}`, exact: true });
		await menu.click();
		const entry = page.getByRole('menuitem', { name: 'Update Image', exact: true });
		await expect(entry).toBeVisible();
		await entry.click();
		const dialog = page.getByRole('dialog', { name: 'Update Image' });
		await expect(dialog.getByText(/same tag/)).toBeVisible();
		expect(updates).toBe(0);
		await dialog.getByRole('button', { name: 'Update Image', exact: true }).click();
		await expect.poll(() => updates).toBe(1);
		expect(api.mutations).toEqual([]);
	});

	test(`${surface} scales only the live service and offers its saved stack deployment`, async ({
		page
	}) => {
		const api = await installResourcePageAPI(page, { responses: responses() });
		const changes: unknown[] = [];
		await page.route('**/api/agents/manager-a/swarm/services/service-1', async (route) => {
			if (route.request().method() !== 'PATCH') return route.fallback();
			changes.push(route.request().postDataJSON());
			return route.fulfill({ json: { success: true, data: {} } });
		});
		await page.goto(url);
		const menu =
			surface === 'service detail'
				? page.getByRole('button', { name: 'More actions', exact: true })
				: page.getByRole('button', { name: `Actions for ${serviceSummary.name}`, exact: true });
		await menu.click();
		await expect(
			page.getByRole('menuitem', { name: 'Deploy Saved Source', exact: true })
		).toBeVisible();
		await page.getByRole('menuitem', { name: 'Scale', exact: true }).click();
		const dialog = page.getByRole('dialog', { name: 'Scale' });
		await expect(
			dialog.getByText('The replica count in saved source stays the same.', { exact: false })
		).toBeVisible();
		await dialog.getByRole('spinbutton', { name: 'Replicas' }).fill('2');
		await dialog.getByRole('button', { name: 'Scale', exact: true }).click();
		await expect(dialog).toHaveCount(0);
		expect(changes).toEqual([{ replicas: 2 }]);
		expect(api.mutations).toEqual([]);
		if (surface === 'service list') {
			await expect(page.getByRole('button', { name: /^new service$/i })).toHaveCount(0);
		}
	});
}

for (const surface of ['list', 'details'] as const) {
	test(`Stack ${surface} updates images separately from a saved-source deploy`, async ({
		page
	}) => {
		const api = await installResourcePageAPI(page, { responses: responses() });
		await page.goto(
			surface === 'list'
				? '/swarm/stacks?env=manager-a'
				: '/swarm/stacks/observability?env=manager-a'
		);
		let updates = 0;
		await page.route(
			'**/api/agents/manager-a/swarm/stacks/observability/update-images',
			async (route) => {
				expect(route.request().method()).toBe('POST');
				updates += 1;
				await route.fulfill({
					json: { success: true, data: { updated: 1, unchanged: 0, skipped: 0 } }
				});
			}
		);
		await page
			.getByRole('button', {
				name: surface === 'list' ? 'Actions for observability' : 'More actions',
				exact: true
			})
			.click();
		const entry = page.getByRole('menuitem', { name: 'Pull & Redeploy', exact: true });
		await expect(entry).toBeVisible();
		await entry.click();
		const dialog = page.getByRole('dialog', { name: 'Pull & Redeploy' });
		await expect(dialog.getByText(/same tag/)).toBeVisible();
		await dialog.getByRole('button', { name: 'Pull & Redeploy', exact: true }).click();
		await expect.poll(() => updates).toBe(1);
		expect(api.mutations).toEqual([]);
	});
}

test('read-only Service menus do not offer Force update', async ({ page }) => {
	await installResourcePageAPI(page, {
		permissions: ['swarm:read', 'swarm-services:list', 'swarm-services:read'],
		responses: responses()
	});
	await page.goto('/swarm/services?env=manager-a');
	await page
		.getByRole('button', { name: `Actions for ${serviceSummary.name}`, exact: true })
		.click();
	await expect(page.getByRole('menuitem', { name: 'View Details', exact: true })).toBeVisible();
	await expect(page.getByRole('menuitem', { name: 'Force Update', exact: true })).toHaveCount(0);
});

test('service deployment identifies the owning stack before applying its saved source', async ({
	page
}) => {
	const api = await installResourcePageAPI(page, { responses: responses() });
	let deployments = 0;
	await page.route('**/api/agents/manager-a/swarm/stacks/observability/up', (route) => {
		deployments++;
		return route.fulfill({ json: { success: true, data: {} } });
	});
	await page.goto('/swarm/services');
	const menu = page.getByRole('button', {
		name: `Actions for ${serviceSummary.name}`,
		exact: true
	});
	await menu.click();
	await page.getByRole('menuitem', { name: 'Deploy Saved Source', exact: true }).click();
	const dialog = page.getByRole('dialog', { name: 'Deploy Saved Source' });
	await expect(
		dialog.getByText('This applies to every service in the stack.', { exact: false })
	).toBeVisible();
	expect(deployments).toBe(0);
	await dialog.getByRole('button', { name: 'Deploy Saved Source', exact: true }).click();
	await expect.poll(() => deployments).toBe(1);
	expect(api.mutations).toEqual([]);
});

test('global services do not offer Scale and discovered services do not offer Deploy saved source', async ({
	page
}) => {
	const global = { ...serviceSummary, mode: 'global', stackName: undefined };
	await installResourcePageAPI(page, {
		responses: { ...responses(), '/swarm/services': resourcePage([global]) }
	});
	await page.route('**/swarm/stacks/observability_prometheus/source?*', (route) =>
		route.fulfill({ status: 404, json: { detail: 'No saved service source' } })
	);
	await page.route('**/swarm/stacks/observability_prometheus/source', (route) =>
		route.fulfill({ status: 404, json: { detail: 'No saved stack source' } })
	);
	await page.goto('/swarm/services');
	await page.getByRole('button', { name: `Actions for ${global.name}`, exact: true }).click();
	await expect(page.getByRole('menuitem', { name: 'Onboard Service…', exact: true })).toBeVisible();
	await expect(page.getByRole('menuitem', { name: 'Scale', exact: true })).toHaveCount(0);
	await expect(
		page.getByRole('menuitem', { name: 'Deploy Saved Source', exact: true })
	).toHaveCount(0);
});

for (const [surface, url] of [
	['service', '/swarm/services/service-1?env=manager-a&tab=tasks'],
	['stack', '/swarm/stacks/observability?env=manager-a&tab=tasks'],
	['node', '/swarm/nodes/node-1?env=manager-a&tab=tasks']
] as const) {
	test(`${surface} task cell opens the verified container overview`, async ({ page }) => {
		const api = await installResourcePageAPI(page, {
			responses: {
				...responses(),
				'/swarm/nodes/node-1/tasks': resourcePage([runtimeTask]),
				'/containers/container-1': {
					success: true,
					data: {
						...containerInspect,
						labels: { ...containerInspect.labels, 'com.docker.swarm.task.id': runtimeTask.id }
					}
				}
			}
		});
		await page.goto(url);
		await page.getByRole('link', { name: runtimeTask.name, exact: true }).click();
		await expect(page).toHaveURL(/\/containers\/container-1\?.*tab=overview/);
		expect(api.mutations).toEqual([]);
	});
}

test('shared resource lists align with the API Keys page top inset', async ({ page, isMobile }) => {
	await installResourcePageAPI(page, {
		responses: { ...responses(), '/apikeys': resourcePage([]) }
	});
	await page.goto('/system/api-keys');
	const reference = page.getByRole('heading', { name: 'API Keys', exact: true });
	await expect(reference).toBeVisible();
	const referenceTop = (await reference.boundingBox())!.y;
	const topInset = (element: Element) =>
		parseFloat(getComputedStyle(element.closest('.page-top-inset')!).paddingTop);
	const referenceInset = await reference.evaluate(topInset);
	expect(referenceInset).toBeGreaterThan(0);

	for (const path of ['/swarm/services', '/swarm/stacks']) {
		await page.goto(path);
		const actions = page.locator('[data-slot="resource-list-actions"]');
		const heading = page
			.locator('header')
			.filter({ has: actions })
			.getByRole('heading', { level: 1 });
		await expect(heading).toBeVisible();
		expect(await heading.evaluate(topInset)).toBe(referenceInset);
		if (!isMobile) {
			expect(Math.abs((await heading.boundingBox())!.y - referenceTop)).toBeLessThanOrEqual(2);
			const action = actions.getByRole('button').filter({ visible: true }).first();
			if (path === '/swarm/services') {
				await expect(action).toHaveCount(0);
			} else {
				await expect(action).toBeVisible();
				expect(Math.abs((await action.boundingBox())!.y - referenceTop)).toBeLessThanOrEqual(2);
			}
		}
	}
});

for (const [kind, url, title] of [
	['service', '/swarm/services/service-1?env=manager-a', serviceSummary.name],
	['stack', '/swarm/stacks/observability?env=manager-a', stackSummary.name]
] as const) {
	test(`${kind} keeps the detail title and icon when opening its editor`, async ({ page }) => {
		await installResourcePageAPI(page, { responses: responses() });
		const measure = async () => {
			const information = page
				.locator('[data-slot="resource-header-information"]')
				.filter({ visible: true });
			const heading = information.getByRole('heading', { name: title, exact: true });
			await expect(heading).toBeVisible();
			const icon = information.locator('svg').first();
			await expect(icon).toBeVisible();
			return {
				text: await heading.evaluate((element) => {
					const style = getComputedStyle(element);
					return { size: style.fontSize, height: style.lineHeight, weight: style.fontWeight };
				}),
				icon: await icon.innerHTML()
			};
		};
		await page.goto(url);
		await expect(
			page.getByRole('button', {
				name: kind === 'stack' ? 'Edit Stack' : 'Edit Service',
				exact: true
			})
		).toBeVisible();
		const original = await measure();
		const detailTitlebar = (await page
			.locator('[data-slot="resource-detail-titlebar"]')
			.boundingBox())!;
		const detailBand = (await page.locator('[data-slot="resource-header-band"]').boundingBox())!;
		await page
			.getByRole('button', { name: kind === 'stack' ? 'Edit Stack' : 'Edit Service', exact: true })
			.click();
		await expect(page).toHaveURL(/\/swarm\/stacks\/new\?.*fromStack=/);
		expect(await measure()).toEqual(original);
		const titlebar = page.locator('[data-source-editor-titlebar]');
		const status = titlebar.getByRole('status');
		await expect(status).toHaveText('No unsaved changes');
		const editorTitlebar = (await titlebar.boundingBox())!;
		const editorBand = (await titlebar
			.locator('[data-slot="resource-header-band"]')
			.boundingBox())!;
		expect(editorBand.height).toBeCloseTo(detailBand.height, 0);
		expect(editorTitlebar.y + editorTitlebar.height).toBeCloseTo(
			detailTitlebar.y + detailTitlebar.height,
			0
		);
		const hint = page.locator('[data-workspace-variable-hint]');
		await expect(hint).toContainText('${KEY}');
		expect((await hint.boundingBox())!.y).toBeGreaterThanOrEqual(
			editorTitlebar.y + editorTitlebar.height
		);
		const back = page
			.locator('[data-source-editor-titlebar]')
			.getByRole('link', { name: /^Back to / });
		await expect(back).toBeVisible();
		expect(
			await back.evaluate((element) => parseFloat(getComputedStyle(element).borderTopWidth))
		).toBeGreaterThan(0);
		await back.click();
		await expect(page).toHaveURL(new RegExp(url.replace('?', '\\?')));
	});
}

test('stack continuous deployment changes the policy without deploying the stack', async ({
	page
}) => {
	const policyPath = '/swarm/stacks/observability/continuous-deployment';
	let policy = { enabled: false, intervalMinutes: 1, resolveImage: 'always' };
	let configured = false;
	const api = await installResourcePageAPI(page, {
		responses: { ...responses(), '/swarm/continuous-deployments': { success: true, data: [] } }
	});
	await page.route(`**/api/agents/*${policyPath}`, async (route) => {
		if (route.request().method() === 'PUT') {
			policy = route.request().postDataJSON();
			configured = true;
		}
		await route.fulfill({ json: { success: true, data: { ...policy, configured } } });
	});
	await page.goto('/swarm/stacks/observability?env=manager-a&tab=compose');
	await page.getByRole('link', { name: 'Add Rule', exact: true }).click();
	await expect(
		page.getByRole('heading', { name: 'Add deployment rule', exact: true })
	).toBeVisible();
	await page.getByLabel('Enable timed redeploys').check();
	await page.getByLabel('Redeploy every', { exact: true }).fill('5');
	await page.getByRole('combobox', { name: 'Resolve image', exact: true }).selectOption('changed');
	await page.getByRole('button', { name: 'Save rule', exact: true }).click();
	await expect(page).toHaveURL(/swarm\/stacks\/observability.*tab=compose/);
	expect(policy).toEqual({ enabled: true, intervalMinutes: 5, resolveImage: 'changed' });
	await page.getByRole('link', { name: 'Edit Rule', exact: true }).click();
	await expect(page.getByLabel('Redeploy every', { exact: true })).toHaveValue('5');
	expect(api.mutations).toEqual([]);
});

test('an unreadable imported secret is clean until the user enters a replacement', async ({
	page
}) => {
	const relativePath = 'secrets/protected';
	const sourcePath = '/swarm/stacks/observability/source';
	await installResourcePageAPI(page, {
		responses: {
			...responses(),
			[sourcePath]: {
				success: true,
				data: {
					...stackSource,
					files: [{ relativePath, content: 'Y2lwaGVydGV4dA==', needsSopsKey: true }]
				}
			}
		}
	});
	let replacement: unknown;
	await page.route(`**/api/agents/*${sourcePath}*`, async (route) => {
		if (route.request().method() !== 'PATCH') return route.fallback();
		replacement = route.request().postDataJSON();
		await route.fulfill({ json: { success: true, data: stackSource } });
	});
	const params = new URLSearchParams({
		env: 'manager-a',
		fromStack: 'observability',
		workspaceFile: relativePath
	});
	await page.goto('/swarm/stacks/new?' + params);
	const save = page.getByRole('button', { name: 'Save stack source', exact: true });
	await expect(save).toBeDisabled();
	await expect(page.getByText(/encrypted with a key HiveMind cannot use/)).toBeVisible();
	const field = page.getByRole('textbox', { name: 'Secret value' });
	await expect(field).toBeHidden();
	await page.getByRole('button', { name: 'Enter replacement' }).click();
	await expect(save).toBeDisabled();
	await field.fill('replacement');
	await save.click();
	await expect
		.poll(() => replacement)
		.toEqual({ files: [{ relativePath, content: 'cmVwbGFjZW1lbnQ=' }] });
});

test('the manual stack release keeps stack actions while hiding the timer and deferred admin navigation', async ({
	page,
	isMobile
}) => {
	const settings = {
		settings: [
			{
				key: 'manualStackRelease',
				value: 'true',
				type: 'boolean',
				default: 'false',
				source: 'env',
				locked: true
			}
		],
		runtime: {},
		readOnly: false
	};
	await installResourcePageAPI(page, {
		responses: {
			...responses(),
			'/settings': settings,
			'/settings/public': settings
		}
	});
	await page.goto('/swarm/stacks/observability?env=manager-a&tab=overview');
	await expect(page.getByRole('button', { name: 'Edit Stack', exact: true })).toBeVisible();
	await expect(page.getByText('Continuous deployment', { exact: true })).toHaveCount(0);
	if (isMobile) await page.getByRole('button', { name: 'Mobile navigation', exact: true }).click();
	const navigation = isMobile ? page.getByRole('dialog') : page.locator('[data-sidebar="content"]');
	await expect(navigation.getByRole('link', { name: 'Git Repositories' })).toBeVisible();
	await expect(navigation.getByRole('link', { name: 'Automations' })).toHaveCount(0);
	await expect(navigation.getByRole('link', { name: 'Webhooks' })).toHaveCount(0);
});

for (const kind of ['configs', 'secrets'] as const) {
	test(`creates a Swarm ${kind} item from the shared code page`, async ({ page }) => {
		const secret = kind === 'secrets';
		const title = secret ? 'Create Secret' : 'Create Config';
		await installResourcePageAPI(page, { responses: responses() });
		let submitted: unknown;
		await page.route(`**/api/agents/manager-a/swarm/${kind}`, (route) => {
			if (route.request().method() !== 'POST') return route.fallback();
			submitted = route.request().postDataJSON();
			return route.fulfill({ json: { success: true, data: { id: 'fixture-created' } } });
		});
		await page.goto(`/swarm/${kind}?env=manager-a`);
		await page.getByRole('button', { name: title, exact: true }).click();
		await expect(page.getByRole('heading', { name: title, exact: true })).toBeVisible();
		await expect(page.getByRole('dialog')).toHaveCount(0);
		await page.getByRole('textbox', { name: /^Name/ }).fill('fixture.txt');
		if (secret) {
			await expect(page.locator('.cm-content:visible')).toHaveCount(0);
			await page.getByRole('button', { name: 'Enter secret value', exact: true }).click();
		}
		await page.locator('.cm-content:visible').fill('fixture contents');
		await page.getByRole('button', { name: title, exact: true }).click();
		await expect
			.poll(() => submitted)
			.toEqual({
				spec: {
					Name: 'fixture.txt',
					Labels: {},
					Data: Buffer.from('fixture contents').toString('base64')
				}
			});
		await expect(page).not.toHaveURL(/create=1/);
	});
}

test('Stack Deploy labels rule settings and removes the rule without deploying', async ({
	page
}) => {
	const api = await installResourcePageAPI(page, {
		responses: { ...responses(), '/swarm/continuous-deployments': { success: true, data: [] } }
	});
	let removed = 0;
	await page.route(
		'**/api/agents/*/swarm/stacks/observability/continuous-deployment',
		async (route) => {
			if (route.request().method() === 'DELETE') removed += 1;
			await route.fulfill({
				json: {
					success: true,
					data: {
						configured: removed === 0,
						enabled: removed === 0,
						intervalMinutes: 5,
						resolveImage: 'changed'
					}
				}
			});
		}
	);
	await page.goto('/swarm/stacks/observability?env=manager-a&tab=deploy');
	await expect(page.getByText('Status', { exact: true }).filter({ visible: true })).toBeVisible();
	await expect(page.getByText('Enabled', { exact: true })).toBeVisible();
	await expect(page.getByText('Interval', { exact: true })).toBeVisible();
	await expect(page.getByText('Every 5 minutes', { exact: true })).toBeVisible();
	await expect(page.getByText('Resolve image', { exact: true })).toBeVisible();
	await expect(page.getByText('When the image reference changes', { exact: true })).toBeVisible();
	await page.getByRole('link', { name: 'Remove Rule', exact: true }).click();
	await expect(page.getByRole('heading', { name: 'Remove Rule', exact: true })).toBeVisible();
	expect(removed).toBe(0);
	await page.getByRole('button', { name: 'Remove Rule', exact: true }).click();
	await expect(page).toHaveURL(/\/swarm\/stacks\/observability\?/);
	await expect(page.getByRole('tab', { name: 'Deploy', exact: true })).toHaveAttribute(
		'aria-selected',
		'true'
	);
	await expect(page.getByText('No deployment rules', { exact: true })).toBeVisible();
	expect(removed).toBe(1);
	expect(api.mutations).toEqual([]);
});

test('Stack Tasks service links pass text contrast', async ({ page }) => {
	await installResourcePageAPI(page, { responses: responses() });
	await page.goto('/swarm/stacks/observability?env=manager-a&tab=tasks');
	const serviceLink = 'main a[href*="/swarm/services/service-1"]';
	await expect(page.locator(serviceLink).filter({ visible: true })).toBeVisible();
	const result = await new AxeBuilder({ page })
		.include(serviceLink)
		.withRules(['color-contrast'])
		.analyze();
	expect(result.violations).toEqual([]);
});

test('Task list warnings highlight affected nodes and group disconnection reasons', async ({
	page
}) => {
	await installResourcePageAPI(page, { responses: responses() });
	let recovered = false;
	await page.route('**/api/agents/*/swarm/tasks?**', (route) =>
		route.fulfill({
			json: {
				...resourcePage([runtimeTask]),
				failedEnvironments: recovered
					? []
					: [
							{
								environment: { id: 'offline-a', name: 'QA Empty Storage' },
								message: 'Agent is not connected'
							},
							{
								environment: { id: 'offline-b', name: 'QA Worker' },
								message: 'agent is not connected'
							},
							{ environment: { id: 'failed-c', name: 'QA Archive' }, message: 'Request timed out' }
						]
			}
		})
	);
	await page.goto('/swarm/tasks');
	const warning = page.getByRole('alert').filter({ hasText: 'QA Empty Storage' });
	await expect(warning).toContainText(
		'These nodes could not be loaded because their agents are disconnected.'
	);
	for (const name of ['QA Empty Storage', 'QA Worker', 'QA Archive']) {
		await expect(warning.getByText(name, { exact: true })).toHaveRole('strong');
	}
	await expect(warning).toContainText('Request timed out');
	await expect(warning.getByRole('link')).toHaveCount(0);
	await expect(page.getByRole('link', { name: runtimeTask.name, exact: true })).toBeVisible();
	recovered = true;
	await warning.getByRole('button', { name: 'Retry', exact: true }).click();
	await expect(warning).toHaveCount(0);
});

for (const state of ['discovered', 'stopped'] as const) {
	test(`Stack ${state} state exposes matching saved-source actions`, async ({ page }) => {
		const saved = state === 'stopped';
		const stack = {
			...stackSummary,
			hasSource: saved,
			services: saved ? 0 : stackSummary.services
		};
		const api = await installResourcePageAPI(page, {
			responses: {
				...responses(),
				'/swarm/stacks': resourcePage([stack]),
				'/swarm/stacks/observability': { success: true, data: stack }
			}
		});
		if (!saved) {
			await page.route('**/api/agents/manager-a/swarm/stacks/observability/source', (route) =>
				route.fulfill({ status: 404, json: { detail: 'No saved source' } })
			);
		}

		async function checkLifecycle() {
			const menu = page.getByRole('menu');
			for (const name of ['Down', 'Pull & Redeploy']) {
				await expect(menu.getByRole('menuitem', { name, exact: true })).toHaveCount(0);
			}
			await expect(
				menu.getByRole('menuitem', { name: 'Deploy Saved Source', exact: true })
			).toHaveCount(saved ? 1 : 0);
		}

		await page.goto('/swarm/stacks?env=manager-a');
		await page.getByRole('button', { name: 'Actions for observability', exact: true }).click();
		await checkLifecycle();
		await page.goto('/swarm/stacks/observability?env=manager-a&tab=overview');
		await page.getByRole('button', { name: 'More actions', exact: true }).click();
		await checkLifecycle();
		expect(api.mutations).toEqual([]);
	});
}

for (const hasPreviousSpec of [true, false]) {
	test(`Service list and details agree on rollback availability (${hasPreviousSpec})`, async ({
		page
	}) => {
		const mountedService = { ...serviceSummary, hasPreviousSpec };
		await installResourcePageAPI(page, {
			responses: {
				...responses(),
				'/swarm/services': resourcePage([mountedService]),
				'/swarm/stacks/observability/services': resourcePage([mountedService]),
				'/swarm/services/service-1': { success: true, data: { ...serviceInspect, hasPreviousSpec } }
			}
		});
		let requests = 0;
		await page.route(
			'**/api/agents/manager-a/swarm/services/service-1?action=rollback',
			(route) => {
				expect(route.request().method()).toBe('POST');
				requests++;
				return route.fulfill({ json: { success: true, data: {} } });
			}
		);
		for (const [url, menu] of [
			['/swarm/services?env=manager-a', `Actions for ${serviceSummary.name}`],
			[
				'/swarm/stacks/observability?env=manager-a&tab=services',
				`Actions for ${serviceSummary.name}`
			],
			['/swarm/services/service-1?env=manager-a', 'More actions']
		]) {
			await page.goto(url);
			await page.getByRole('button', { name: menu, exact: true }).click();
			const rollback = page.getByRole('menuitem', { name: 'Rollback', exact: true });
			if (hasPreviousSpec) {
				await rollback.click();
				await page
					.getByRole('dialog')
					.getByRole('button', { name: 'Rollback', exact: true })
					.click();
			} else {
				await expect(rollback).toHaveCount(0);
			}
		}
		await expect.poll(() => requests).toBe(hasPreviousSpec ? 3 : 0);
	});
}

test('Stack prune report lists removed and retained versions from list and details', async ({
	page
}) => {
	await installResourcePageAPI(page, { responses: responses() });
	await page.route(
		'**/api/agents/manager-a/swarm/stacks/observability/prune-file-versions',
		(route) =>
			route.fulfill({
				json: {
					success: true,
					data: {
						removed: [{ kind: 'config', name: 'old-config' }],
						retained: [{ kind: 'secret', name: 'previous-secret', reasons: ['rollback', 'task'] }]
					}
				}
			})
	);
	for (const [url, menu] of [
		['/swarm/stacks?env=manager-a', 'Actions for observability'],
		['/swarm/stacks/observability?env=manager-a', 'More actions']
	]) {
		await page.goto(url);
		await page.getByRole('button', { name: menu, exact: true }).click();
		await page
			.getByRole('menuitem', { name: 'Prune unused configs and secrets', exact: true })
			.click();
		await page
			.getByRole('dialog')
			.getByRole('button', { name: 'Prune unused configs and secrets', exact: true })
			.click();
		await expect(page.getByRole('heading', { name: 'Prune report', exact: true })).toBeVisible();
		await expect(page.getByRole('row').filter({ hasText: 'old-config' })).toContainText('Removed');
		const kept = page.getByRole('row').filter({ hasText: 'previous-secret' });
		await expect(kept).toContainText('Previous service spec');
		await expect(kept).toContainText('Swarm task history');
	}
});

test('Stack prune report distinguishes an empty result from a directly opened report page', async ({
	page
}) => {
	await installResourcePageAPI(page, { responses: responses() });
	await page.goto('/swarm/stacks/observability/prune-report?env=manager-a');
	await expect(
		page.getByText('Run Prune unused configs and secrets to open a new report.')
	).toBeVisible();
	await page.route(
		'**/api/agents/manager-a/swarm/stacks/observability/prune-file-versions',
		(route) => route.fulfill({ json: { success: true, data: { removed: [], retained: [] } } })
	);
	await page.getByRole('link', { name: /^Back to (Swarm )?stack$/i }).click();
	await page.getByRole('button', { name: 'More actions', exact: true }).click();
	await page
		.getByRole('menuitem', { name: 'Prune unused configs and secrets', exact: true })
		.click();
	await page
		.getByRole('dialog')
		.getByRole('button', { name: 'Prune unused configs and secrets', exact: true })
		.click();
	await expect(page.getByText('No managed config or secret versions were found.')).toBeVisible();
});
