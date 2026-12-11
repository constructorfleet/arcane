import { expect, test } from '@playwright/test';

import { installResourcePageAPI, resourceEnvironment, resourcePage } from './fixtures/api.js';
import { contractProject } from './fixtures/node-projects.js';
import { stackInspect, stackSource, stackSummary } from './fixtures/swarm.js';

test.use({ baseURL: process.env.HIVEMIND_ACCEPTANCE_URL || 'http://127.0.0.1:4176' });

const stackPath = '/swarm/stacks/observability';
const projectPath = `/projects/${contractProject.id}`;
const rulesPath = '/swarm/continuous-deployments';
const observer = {
	...contractProject,
	id: 'compose:other',
	name: 'other',
	isDiscovered: true,
	runtimeServices: [{ name: 'other', containerId: 'other-container', status: 'running' }]
};
const envelope = (data: unknown) => ({ success: true, data });

function responses() {
	const project = envelope(contractProject);
	return {
		'/swarm/status': envelope({ enabled: true, clusterId: 'cluster-1', controlAvailable: true }),
		'/swarm/stacks': resourcePage([stackSummary]),
		[stackPath]: envelope(stackInspect),
		[`${stackPath}/source`]: envelope(stackSource),
		[`${stackPath}/services`]: resourcePage([]),
		[`${stackPath}/continuous-deployment`]: envelope({
			configured: true,
			intervalMinutes: 5,
			enabled: true,
			resolveImage: 'always'
		}),
		[rulesPath]: envelope([]),
		'/projects': resourcePage([contractProject, observer]),
		'/projects/tags': envelope([]),
		'/projects/counts': envelope({ running: 2, total: 2 }),
		[projectPath]: project,
		[`${projectPath}/compose`]: project,
		[`${projectPath}/runtime`]: project,
		[`${projectPath}/updates`]: project
	};
}

test('Stack Deploy shows saved Compose and its Stack-only rule above the document', async ({
	page
}) => {
	await installResourcePageAPI(page, { responses: responses() });
	await page.goto(`${stackPath}?env=manager-a`);
	await page.getByRole('tab', { name: 'Deploy', exact: true }).click();
	const rule = page.getByRole('link', { name: 'Edit Rule', exact: true });
	await expect(rule).toBeVisible();
	await expect(page.getByText('Saved Compose', { exact: true }).first()).toBeVisible();
	await rule.click();
	await expect(page.getByRole('heading', { name: 'Edit deployment rule' })).toBeVisible();
	await expect(page.getByRole('combobox', { name: 'Stack', exact: true })).toHaveCount(0);
	await expect(page.getByText('observability', { exact: true }).first()).toBeVisible();
	await page.getByRole('link', { name: 'Cancel', exact: true }).click();
	await expect(page.getByRole('tab', { name: 'Deploy', exact: true })).toHaveAttribute(
		'data-state',
		'active'
	);
	await expect(page.getByText('Saved Compose', { exact: true }).first()).toBeVisible();
});

test('Stack Deploy loads the saved Compose when navigating directly between stacks', async ({
	page
}) => {
	const nextName = 'next-stack';
	const nextPath = `/swarm/stacks/${nextName}`;
	await installResourcePageAPI(page, {
		responses: {
			...responses(),
			[nextPath]: envelope({ ...stackInspect, name: nextName }),
			[`${nextPath}/source`]: envelope({
				...stackSource,
				name: nextName,
				composeContent: 'services: { other: { image: nginx } }'
			})
		}
	});
	await page.goto(`${stackPath}?env=manager-a&tab=deploy`);
	await expect(page.getByText('Saved Compose', { exact: true }).first()).toBeVisible();
	// Exercise client navigation that reuses the Stack detail route.
	await page.evaluate((href) => {
		const link = document.createElement('a');
		link.href = href;
		link.textContent = 'Open next stack';
		document.body.appendChild(link);
	}, `${nextPath}?env=manager-a&tab=deploy`);
	await page.getByRole('link', { name: 'Open next stack' }).click();
	await expect(page).toHaveURL(new RegExp(nextPath));
	await expect(page.getByText('Saved Compose', { exact: true }).first()).toBeVisible();
	await expect(page.getByText('Loading saved source...')).toHaveCount(0);
});

test('Stack Deploy recovers after saved Compose fails to load', async ({ page }) => {
	await installResourcePageAPI(page, { responses: responses() });
	let fail = true;
	await page.route(`**/api/agents/*${stackPath}/source`, async (route) => {
		if (fail) {
			await route.fulfill({ status: 504, json: { detail: 'Managed storage timed out' } });
		} else {
			await route.fulfill({ json: envelope(stackSource) });
		}
	});
	await page.goto(`${stackPath}?env=manager-a&tab=deploy`);
	await expect(page.getByText('Managed storage timed out', { exact: true })).toBeVisible();
	await expect(page.getByText('Loading saved source...')).toHaveCount(0);
	fail = false;
	await page.reload();
	await expect(page.getByText('Saved Compose', { exact: true }).first()).toBeVisible();
});

for (const configured of [true, false]) {
	test(`Stack Deploy separates Compose from the rule card (configured=${configured})`, async ({
		page
	}) => {
		const details = responses();
		details[`${stackPath}/continuous-deployment`] = envelope({
			configured,
			intervalMinutes: 5,
			enabled: configured,
			resolveImage: 'always'
		});
		await installResourcePageAPI(page, { responses: details });
		await page.goto(`${stackPath}?env=manager-a&tab=deploy`);
		const panel = page.getByRole('tabpanel', { name: 'Deploy' });
		const rule = panel.getByRole('link', {
			name: configured ? 'Edit Rule' : 'Add Rule',
			exact: true
		});
		const compose = panel.getByText('Saved Compose', { exact: true }).first();
		await expect(rule).toBeVisible();
		await expect(compose).toBeVisible();
		const card = await rule.locator('xpath=ancestor::*[@data-slot="card"][1]').boundingBox();
		const document = await compose.locator('xpath=ancestor::*[@data-slot="card"][1]').boundingBox();
		expect(card).not.toBeNull();
		expect(document).not.toBeNull();
		expect(document!.y - card!.y - card!.height).toBeGreaterThanOrEqual(12);
	});
}

test('Project Deploy guards running Projects and saves a stopped Project to the chosen host', async ({
	page
}) => {
	const stopped = { ...contractProject, status: 'stopped', runningCount: 0, runtimeServices: [] };
	const details: Record<string, unknown> = responses();
	await installResourcePageAPI(page, {
		responses: details,
		environments: [
			resourceEnvironment,
			{ ...resourceEnvironment, id: 'worker-b', name: 'QA worker' }
		]
	});
	await page.goto(`${projectPath}?env=manager-a`);
	await page.getByRole('tab', { name: 'Deploy', exact: true }).click();
	await expect(page.getByRole('heading', { name: 'Deploy host', exact: true })).toBeVisible();
	await expect(page.getByText('Stop the Project to change its deploy host.')).toBeVisible();
	await expect(page.getByRole('button', { name: 'Change deploy host', exact: true })).toHaveCount(
		0
	);
	details[projectPath] = envelope(stopped);
	details[`${projectPath}/compose`] = envelope(stopped);
	details[`${projectPath}/runtime`] = envelope(stopped);
	let destination: string | undefined;
	await page.route('**/api/project-deploy-host', async (route) => {
		destination = route.request().postDataJSON().destinationId;
		await route.fulfill({ json: envelope({ id: contractProject.id, name: contractProject.name }) });
	});
	await page.reload();
	await page.getByRole('button', { name: 'Change deploy host', exact: true }).click();
	await page.getByLabel('Deploy host', { exact: true }).selectOption('worker-b');
	await page.getByRole('button', { name: 'Save host', exact: true }).click();
	await expect(page).toHaveURL(/env=worker-b.*tab=deploy/);
	expect(destination).toBe('worker-b');
	await expect(page.getByText('Saved Compose', { exact: true }).first()).toBeVisible();
	await expect(
		page.getByRole('link', { name: 'Continuous Deployment', exact: true }).filter({ visible: true })
	).toHaveCount(0);
});

test('Continuous Deployment adds, edits and removes a Stack rule from the shared row menu', async ({
	page
}) => {
	let rule: { enabled: boolean; intervalMinutes: number; resolveImage: string } | undefined;
	const stackRule = `${stackPath}/continuous-deployment`;
	await installResourcePageAPI(page, { responses: responses() });
	await page.route(`**/api/agents/*${rulesPath}*`, async (route) => {
		await route.fulfill({ json: envelope(rule ? [{ stackName: 'observability', ...rule }] : []) });
	});
	await page.route(`**/api/agents/*${stackRule}*`, async (route) => {
		if (route.request().method() === 'PUT') rule = route.request().postDataJSON();
		if (route.request().method() === 'DELETE') rule = undefined;
		await route.fulfill({
			json: envelope(
				rule
					? { ...rule, configured: true }
					: { configured: false, intervalMinutes: 1, resolveImage: 'always', enabled: false }
			)
		});
	});
	await page.goto('/swarm/continuous-deployment?env=manager-a');
	await expect(
		page.getByRole('heading', { name: 'Continuous Deployment', exact: true })
	).toBeVisible();
	await page.getByRole('link', { name: 'Add Rule' }).click();
	await page.getByRole('combobox', { name: 'Stack', exact: true }).selectOption('observability');
	await page.getByLabel('Redeploy every', { exact: true }).fill('2');
	await page.getByLabel('Interval unit', { exact: true }).selectOption('hours');
	await page.getByRole('button', { name: 'Save rule', exact: true }).click();
	await expect(page.getByText('Every 2 hours', { exact: true })).toBeVisible();
	expect(rule?.intervalMinutes).toBe(120);
	await page.getByRole('button', { name: 'Actions for observability', exact: true }).click();
	await page.getByRole('menuitem', { name: 'Edit Rule', exact: true }).click();
	await expect(page.getByRole('combobox', { name: 'Stack', exact: true })).toHaveCount(0);
	await expect(page.getByLabel('Redeploy every', { exact: true })).toHaveValue('2');
	await page.getByLabel('Redeploy every', { exact: true }).fill('3');
	await page.getByRole('button', { name: 'Save rule', exact: true }).click();
	await expect(page.getByText('Every 3 hours', { exact: true })).toBeVisible();
	await page.getByRole('button', { name: 'Actions for observability', exact: true }).click();
	await page.getByRole('menuitem', { name: 'Remove Rule', exact: true }).click();
	await page.getByRole('button', { name: 'Remove Rule', exact: true }).click();
	await expect(
		page.getByRole('button', { name: 'Actions for observability', exact: true })
	).toHaveCount(0);
	expect(rule).toBeUndefined();
});

test('Stack and Project lists distinguish saved source from discovered resources', async ({
	page,
	isMobile
}) => {
	await installResourcePageAPI(page, { responses: responses() });
	await page.goto('/swarm/stacks?env=manager-a');
	await expect(page.getByText('Saved stack', { exact: true }).first()).toBeVisible();
	await expect(page.getByRole('columnheader', { name: 'Deployment owner' })).toHaveCount(0);
	await page.goto('/projects?env=manager-a');
	await expect(page.getByText('Saved project', { exact: true }).first()).toBeVisible();
	await expect(page.getByText('Discovered', { exact: true }).first()).toBeVisible();
	if (!isMobile)
		await expect(page.getByRole('columnheader', { name: 'Containers', exact: true })).toBeVisible();
});

test('Projects keeps deployment actions on each saved resource and omits bulk controls', async ({
	page
}) => {
	await installResourcePageAPI(page, { responses: responses() });
	const requests: string[] = [];
	await page.route(`**/api/agents/manager-a${projectPath}/deploy*`, async (route) => {
		const url = new URL(route.request().url());
		requests.push(url.pathname + url.search);
		await route.fulfill({ contentType: 'application/x-ndjson', body: '{"done":true}\n' });
	});
	await page.goto('/projects?env=manager-a');
	const savedActions = page.getByRole('button', {
		name: `Actions for ${contractProject.name}`,
		exact: true
	});
	await expect(savedActions).toBeVisible();
	await expect(page.getByRole('button', { name: 'Update Projects', exact: true })).toHaveCount(0);
	await expect(page.getByRole('checkbox', { name: /Select (all|row)/i })).toHaveCount(0);
	await savedActions.click();
	const menu = page.getByRole('menu');
	for (const action of [
		'Edit Project',
		'Down',
		'Deploy Saved Source',
		'Pull & Redeploy',
		'Delete'
	]) {
		await expect(menu.getByRole('menuitem', { name: action, exact: true })).toBeVisible();
	}
	await expect(menu.getByRole('menuitem', { name: /^(Restart|Archive)$/ })).toHaveCount(0);
	await menu.getByRole('menuitem', { name: 'Deploy Saved Source', exact: true }).click();
	await expect
		.poll(() => requests)
		.toEqual([`/api/agents/manager-a${projectPath}/deploy?action=up`]);
	await page.getByRole('button', { name: 'Actions for other', exact: true }).click();
	await expect(menu.getByRole('menuitem', { name: 'Onboard Project…', exact: true })).toBeVisible();
	await expect(
		menu.getByRole('menuitem', { name: 'Deploy Saved Source', exact: true })
	).toHaveCount(0);
});
