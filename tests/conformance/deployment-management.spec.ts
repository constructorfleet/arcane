import { expect, test } from '@playwright/test';

import { installResourcePageAPI, resourceEnvironment, resourcePage } from './fixtures/api.js';
import { contractProject } from './fixtures/node-projects.js';
import { stackInspect, stackSource, stackSummary } from './fixtures/swarm.js';

test.use({ baseURL: process.env.HIVEMIND_ACCEPTANCE_URL || 'http://127.0.0.1:4176' });

const stackPath = '/swarm/stacks/observability';
const projectPath = `/projects/${contractProject.id}`;
const rulesPath = '/swarm/continuous-deployments';
const observer = { ...contractProject, id: 'compose:other', name: 'other', isDiscovered: true };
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
	const rule = page.getByRole('link', { name: 'Edit rule', exact: true });
	await expect(rule).toBeVisible();
	await expect(page.getByText('Saved Compose', { exact: true }).first()).toBeVisible();
	await rule.click();
	await expect(page.getByRole('heading', { name: 'Edit deployment rule' })).toBeVisible();
	await expect(page.getByRole('combobox', { name: 'Stack', exact: true })).toHaveCount(0);
	await expect(page.getByText('observability', { exact: true }).first()).toBeVisible();
});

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
	await page.getByRole('link', { name: 'Add rule' }).click();
	await page.getByRole('combobox', { name: 'Stack', exact: true }).selectOption('observability');
	await page.getByLabel('Redeploy every', { exact: true }).fill('2');
	await page.getByLabel('Interval unit', { exact: true }).selectOption('hours');
	await page.getByRole('button', { name: 'Save rule', exact: true }).click();
	await expect(page.getByText('Every 2 hours', { exact: true })).toBeVisible();
	expect(rule?.intervalMinutes).toBe(120);
	await page.getByRole('button', { name: 'Actions for observability', exact: true }).click();
	await page.getByRole('menuitem', { name: 'Edit rule', exact: true }).click();
	await expect(page.getByRole('combobox', { name: 'Stack', exact: true })).toHaveCount(0);
	await expect(page.getByLabel('Redeploy every', { exact: true })).toHaveValue('2');
	await page.getByLabel('Redeploy every', { exact: true }).fill('3');
	await page.getByRole('button', { name: 'Save rule', exact: true }).click();
	await expect(page.getByText('Every 3 hours', { exact: true })).toBeVisible();
	await page.getByRole('button', { name: 'Actions for observability', exact: true }).click();
	await page.getByRole('menuitem', { name: 'Remove rule', exact: true }).click();
	await page.getByRole('button', { name: 'Remove rule', exact: true }).click();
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
